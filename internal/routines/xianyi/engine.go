package xianyi

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
)

const (
	xianYiCallTimeout      = 10 * time.Second
	xianYiFightTimeout     = 25 * time.Second
	xianYiMaxRoundsPerGame = 50
)

// GameSummary 记录单局仙弈道争结算结果。
type GameSummary struct {
	DifficultyID int32
	CompName     string
	Reason       string
	Stage        int8
	Round        int8
	FinalHP      int32
	JingJie      int32
	MatchLevel   int32
	Cleared      bool // 通过 3-10 进入过关结算
	Rating       string
	FightTimeout bool // 892/14 start_challenge 无回包超时（用于识别服务端卡死死局）
	AbortErr     error
}

// PlayOneGame 驱动一整局仙弈道争（支持从任意中途状态断点续局，全程 0 元宝）。
func PlayOneGame(ctx context.Context, caller *kit.Caller, roleID string, goal RunGoal, snap *OutsideSnapshot) GameSummary {
	res := GameSummary{
		DifficultyID: goal.DifficultyID,
		Reason:       goal.Reason,
	}
	if goal.Comp != nil {
		res.CompName = goal.Comp.Name
	}

	comp := goal.Comp
	if comp == nil {
		comp = buildCoreComps()[0]
		res.CompName = comp.Name
	}

	// 1. 查询当前局内状态 892/0 get_status
	stResp, err := caller.Call(protocol.BuildXianYiGetStatusPacket(), protocol.ActionIDXianYiGetStatus)
	if err != nil || stResp == nil || len(stResp.Payload) < 1 {
		res.AbortErr = caller.AbortErr()
		return res
	}
	status := stResp.Payload[0]
	if status == protocol.XianYiFuncNotOpen || status == protocol.XianYiNotInRaceStart {
		slog.Info("仙弈道争当前不可开局", "role_id", roleID, "code", status, "reason", protocol.XianYiResultName(status))
		return res
	}

	// 2. 选难度 (SELECT_DIFFICULTY=0 或 NOT_IN_GAME=12)，遇难度未解锁自动降档重试
	if status == protocol.XianYiStatusSelectDifficulty || status == protocol.XianYiNotInGame {
		diffID := goal.DifficultyID
		if diffID <= 0 {
			diffID = 1
		}
		started := false
		for step := 0; step < 5 && diffID >= 1; step++ {
			sdResp, sdErr := caller.Call(protocol.BuildXianYiSelectDifficultyPacket(diffID), protocol.ActionIDXianYiSelectDifficulty)
			if sdErr != nil || sdResp == nil || len(sdResp.Payload) < 1 {
				res.AbortErr = caller.AbortErr()
				return res
			}
			code := sdResp.Payload[0]
			if code == protocol.XianYiSuccess || code == protocol.XianYiAlreadyInGame {
				started = true
				break
			}
			if code == protocol.XianYiDifficultyLocked && diffID > 1 {
				diffID--
				continue
			}
			slog.Info("仙弈道争选择难度未成功", "role_id", roleID, "diff_id", diffID, "code", code, "reason", protocol.XianYiResultName(code))
			return res
		}
		if !started {
			return res
		}
		res.DifficultyID = diffID
		slog.Info("仙弈道争开局成功", "role_id", roleID, "diff_id", diffID, "comp", comp.Name, "goal", goal.Reason)
		status = protocol.XianYiStatusSelectEnv
	}

	// 3. 选开局环境 (SELECT_ENV=1)
	if status == protocol.XianYiStatusSelectEnv {
		if !handleSelectEnv(ctx, caller, roleID, res.DifficultyID, goal, snap) {
			res.AbortErr = caller.AbortErr()
			return res
		}
	}

	fetchMain := func() (*protocol.XianYiMainPanel, error) {
		resp, err := caller.Call(protocol.BuildXianYiMainPanelInfoPacket(), protocol.ActionIDXianYiMainPanelInfo)
		if err != nil || resp == nil {
			slog.Warn("仙弈道争拉取主面板失败", "role_id", roleID, "err", err)
			return nil, fmt.Errorf("main_panel_info no response")
		}
		mp, pErr := protocol.ParseXianYiMainPanel(resp.Payload)
		if pErr != nil {
			slog.Warn("仙弈道争解析主面板失败", "role_id", roleID, "len", len(resp.Payload), "err", pErr)
		}
		return mp, pErr
	}

	// 4. 主循环：每回合处理 策略选择 -> 备战(开箱/经济/买牌/站位/装备) -> 开战 -> 过关结算
	pivotChecked := make(map[int]bool)
	prevHP := int32(0)
	for iter := 0; iter < xianYiMaxRoundsPerGame && ctx.Err() == nil; iter++ {
		panel, pErr := fetchMain()
		if pErr != nil {
			res.AbortErr = caller.AbortErr()
			return res
		}
		if panel.NewDifficultyID > 0 {
			res.DifficultyID = panel.NewDifficultyID
		}
		res.Stage = panel.NowStage
		res.Round = panel.NowRound
		res.FinalHP = panel.HP
		res.JingJie = panel.JingJie

		// 官方主面板逻辑：pass_hp <= 0 时调用 892/15 quit_game 完成战败结算（保留周分与经验）
		if panel.HP <= 0 && panel.GameStatus != protocol.XianYiStatusSelectDifficulty && panel.GameStatus != protocol.XianYiNotInGame {
			qResp, _ := caller.Call(protocol.BuildXianYiQuitGamePacket(), protocol.ActionIDXianYiQuitGame)
			if qResp != nil {
				if fr, err := protocol.ParseXianYiFinishResult(qResp.Payload); err == nil {
					if fr.JingJie > 0 {
						res.JingJie = fr.JingJie
					}
					res.MatchLevel = fr.MatchLevel
				}
			}
			res.Cleared = false
			res.Rating = "D"
			slog.Info("仙弈道争战败结算完成", "role_id", roleID, "diff_id", res.DifficultyID, "stage", panel.NowStage, "round", panel.NowRound, "jing_jie", res.JingJie, "comp", comp.Name, "xray", formatBoardXRay(panel))
			return res
		}

		// 首次进入回合时按官方客户端流程发送 ack_enter_round
		if panel.FirstEnterRound && panel.GameStatus == protocol.XianYiStatusPrepare {
			_, _ = caller.Call(protocol.BuildXianYiAckEnterRoundPacket(), protocol.ActionIDXianYiAckEnterRound)
		}

		switch panel.GameStatus {
		case protocol.XianYiStatusSelectDifficulty, protocol.XianYiNotInGame:
			// 对局已自然结束（如战败结算）
			res.Rating = computeRating(res.Cleared, res.FinalHP)
			return res

		case protocol.XianYiStatusSelectEnv:
			if !handleSelectEnv(ctx, caller, roleID, res.DifficultyID, goal, snap) {
				res.AbortErr = caller.AbortErr()
				return res
			}
			continue

		case protocol.XianYiStatusSelectStrategy:
			if !handleSelectStrategy(ctx, caller, roleID, res.DifficultyID, panel, goal, snap) {
				slog.Warn("仙弈道争策略选择未成功", "role_id", roleID, "stage", panel.NowStage, "round", panel.NowRound, "choices", len(panel.StrategyChoices))
				res.AbortErr = caller.AbortErr()
				return res
			}
			continue

		case protocol.XianYiStatusPassChoice:
			res.Cleared = true
			res.Rating = computeRating(true, panel.HP)
			choice := protocol.XianYiFinishSettle
			if goal.WantEndless && panel.NowStage < 4 {
				choice = protocol.XianYiFinishEndless
			}
			fResp, fErr := caller.Call(protocol.BuildXianYiFinishGamePacket(choice), protocol.ActionIDXianYiFinishGame)
			if fErr != nil || fResp == nil {
				res.AbortErr = caller.AbortErr()
				return res
			}
			if fr, err := protocol.ParseXianYiFinishResult(fResp.Payload); err == nil {
				if fr.JingJie > 0 {
					res.JingJie = fr.JingJie
				}
				res.MatchLevel = fr.MatchLevel
			}
			if choice == protocol.XianYiFinishSettle {
				slog.Info("仙弈道争通关结算完成",
					"role_id", roleID,
					"diff_id", res.DifficultyID,
					"comp", comp.Name,
					"hp", panel.HP,
					"rating", res.Rating,
					"jing_jie", res.JingJie,
				)
				return res
			}
			slog.Info("仙弈道争进入第4阶段无尽模式", "role_id", roleID, "diff_id", res.DifficultyID, "hp", panel.HP)
			continue

		case protocol.XianYiStatusPrepare:
			justLost := panel.LastHPDelta < 0 || (prevHP > 0 && panel.HP < prevHP)
			prevHP = panel.HP
			if iter == 0 || panel.NowRound == 1 || panel.NowRound == 5 || panel.NowRound == 10 || justLost {
				econDbg := ComputeEconProfile(panel)
				readyDbg := AssessCombatReadiness(panel, comp, res.DifficultyID, justLost)
				planDbg := PlanHorizonForDiff(panel, econDbg, AssessBoardQuality(panel), res.DifficultyID)
				slog.Info("仙弈道争备战状态",
					"role_id", roleID, "stage", panel.NowStage, "round", panel.NowRound,
					"hp", panel.HP, "lost_last", justLost, "rem_mon", panel.LastRemainMon,
					"coin", panel.Coin, "cap", econDbg.InterestCapGold, "lv", panel.GameLevel, "exp", panel.GameExp, "pop", panel.PopMax,
					"comp", comp.Name, "plan", planDbg.Type, "pwr", readyDbg.CurrentPower, "tgt", readyDbg.TargetPower, "beat", readyDbg.CanBeat,
					"bag", len(panel.Bag), "board", formatBoardTelemetry(panel.Units))
			}

			// 4.1 Pass 1：先开所有随机宝箱/溢出宝箱/单选项箱（第一时间拿金币吃息、随机弈子与灵材）；
			//     多选一自选箱 (XianYiBoxSelected) 延后到 4.35（搜牌、定阵、布阵之后）再根据真实缺口决定留箱还是开启！
			if len(panel.Chests) > 0 {
				if openNonChoiceChests(ctx, caller, panel, comp) {
					if next, err := fetchMain(); err == nil {
						panel = next
					}
				}
			}

			// 4.1.5 后期高费动态转阵：阶段 1 与 2 前期保持「高费拼多多」自由打工；
			// 仅在 2-6（8级来4费）与 3-1/3-2（9级大搜4/5费）按真实高费核心与弈徽定阵！
			tryPivot := func(winKey int) {
				if pivotChecked[winKey] {
					return
				}
				pivotChecked[winKey] = true
				if next := MaybePivotCompForDiff(comp, panel, res.DifficultyID); next != comp {
					slog.Info("仙弈道争自适应切换阵容", "role_id", roleID, "stage", panel.NowStage, "round", panel.NowRound, "from", comp.Name, "to", next.Name)
					comp = next
					res.CompName = comp.Name
				}
			}
			if panel.NowStage == 2 && panel.NowRound >= 6 {
				tryPivot(206)
			} else if panel.NowStage == 3 && panel.NowRound <= 2 {
				tryPivot(301)
			}

			// 4.2 经济管理 + 商店买牌 / 跨门槛买经验 / 节奏 D 牌
			if manageEconomyAndShop(ctx, caller, panel, comp, res.DifficultyID, justLost) {
				if next, err := fetchMain(); err == nil {
					panel = next
				}
				// 2-6 与 3-1 大搜牌后若刚刚刷出关键 2★ 4/5 费核心，立即二次评估转阵，当回合直接按新流派布阵穿装！
				if (panel.NowStage == 2 && panel.NowRound == 6) || (panel.NowStage == 3 && panel.NowRound == 1) {
					tryPivot(int(panel.NowStage)*100 + int(panel.NowRound) + 50)
				}
			}

			// 4.3 棋盘上阵与站位同步
			if syncBoard(ctx, caller, panel, comp) {
				if next, err := fetchMain(); err == nil {
					panel = next
				}
			}

			// 4.35 Pass 2：搜牌与布阵完成后，按当前真实羁绊/装备/升星缺口决定多选一自选箱是继续留箱还是精准开启！
			if len(panel.Chests) > 0 {
				readyPost := AssessCombatReadiness(panel, comp, res.DifficultyID, justLost)
				if openedChoice, openedChamp := openChoiceChests(ctx, caller, &panel, fetchMain, comp, res.DifficultyID, justLost, readyPost, false); openedChoice {
					if openedChamp {
						if syncBoard(ctx, caller, panel, comp) {
							if next, err := fetchMain(); err == nil {
								panel = next
							}
						}
					}
				}
			}

			// 4.4 装备合成、拆卸换装与穿戴
			if manageEquips(ctx, caller, panel, comp) {
				if next, err := fetchMain(); err == nil {
					panel = next
				}
			}

			if panel.NowStage == 3 && panel.NowRound == 10 {
				slog.Info("仙弈道争决战阵容快照", "role_id", roleID, "diff_id", res.DifficultyID, "comp", comp.Name, "hp", panel.HP, "xray", formatBoardXRay(panel))
			}

			// 4.5 再次确保主战区非空后开战 (892/14 start_challenge)
			fResp, fErr := caller.Call(protocol.BuildXianYiStartChallengePacket(), protocol.ActionIDXianYiStartChallenge, xianYiFightTimeout)
			if fErr != nil || fResp == nil || len(fResp.Payload) < 1 {
				res.AbortErr = caller.AbortErr()
				res.FightTimeout = true
				slog.Warn("仙弈道争开战无回包", "role_id", roleID, "diff_id", res.DifficultyID, "stage", panel.NowStage, "round", panel.NowRound, "hp", panel.HP, "err", fErr, "xray", formatBoardXRay(panel))
				return res
			}
			fCode := fResp.Payload[0]
			if fCode != protocol.XianYiSuccess && hasUnopenedChests(panel) {
				// 安全兜底：若服务端在特定场景要求先开完自选箱才能开战，立即全开并同步棋盘装备后重试开战一次
				readyRetry := AssessCombatReadiness(panel, comp, res.DifficultyID, justLost)
				if openAllChests(ctx, caller, panel, comp) {
					if next, err := fetchMain(); err == nil {
						panel = next
					}
				}
				if _, _ = openChoiceChests(ctx, caller, &panel, fetchMain, comp, res.DifficultyID, justLost, readyRetry, true); true {
					if syncBoard(ctx, caller, panel, comp) {
						if next, err := fetchMain(); err == nil {
							panel = next
						}
					}
					if manageEquips(ctx, caller, panel, comp) {
						if next, err := fetchMain(); err == nil {
							panel = next
						}
					}
				}
				if retryResp, rErr := caller.Call(protocol.BuildXianYiStartChallengePacket(), protocol.ActionIDXianYiStartChallenge, xianYiFightTimeout); rErr == nil && retryResp != nil && len(retryResp.Payload) > 0 {
					fResp = retryResp
					fCode = fResp.Payload[0]
				}
			}
			if fCode != protocol.XianYiSuccess {
				frontCnt, assistCnt, benchCnt := 0, 0, 0
				for _, u := range panel.Units {
					switch u.Zone {
					case protocol.XianYiZoneFront:
						frontCnt++
					case protocol.XianYiZoneAssist:
						assistCnt++
					default:
						benchCnt++
					}
				}
				slog.Info("仙弈道争开战返回非成功",
					"role_id", roleID,
					"stage", panel.NowStage,
					"round", panel.NowRound,
					"hp", panel.HP,
					"pop", panel.PopMax,
					"front", frontCnt,
					"assist", assistCnt,
					"bench", benchCnt,
					"chests", len(panel.Chests),
					"bag", len(panel.Bag),
					"code", fCode,
					"reason", protocol.XianYiResultName(fCode),
				)
				if fCode == protocol.XianYiNotInGame {
					continue
				}
				return res
			}
			// 短暂间隔避免过高频发包
			select {
			case <-ctx.Done():
				res.AbortErr = ctx.Err()
				return res
			case <-time.After(150 * time.Millisecond):
			}

		default:
			slog.Info("仙弈道争未知状态码，结束本局", "role_id", roleID, "status", panel.GameStatus)
			return res
		}
	}
	slog.Warn("仙弈道争达到回合上限退出", "role_id", roleID, "stage", res.Stage, "round", res.Round, "hp", res.FinalHP)
	return res
}

func computeRating(cleared bool, hp int32) string {
	if !cleared || hp <= 0 {
		return "D"
	}
	switch {
	case hp >= 100:
		return "S"
	case hp >= 70:
		return "A"
	case hp >= 40:
		return "B"
	default:
		return "C"
	}
}

func handleSelectEnv(ctx context.Context, caller *kit.Caller, roleID string, diffID int32, goal RunGoal, snap *OutsideSnapshot) bool {
	var collected map[int32]bool
	if snap != nil {
		collected = snap.CollectedEnvs
	}
	for try := 0; try < 3 && ctx.Err() == nil; try++ {
		resp, err := caller.Call(protocol.BuildXianYiGetEnvPacket(), protocol.ActionIDXianYiGetEnv)
		if err != nil || resp == nil {
			return false
		}
		envPanel, pErr := protocol.ParseXianYiEnv(resp.Payload)
		if pErr != nil || len(envPanel.Options) == 0 {
			return false
		}
		// 找出最高分环境（新手指南 #19 搜环境模式：未收录环境直接 +240 强优先！）
		bestID := envPanel.Options[0].EnvID
		bestScore := -1 << 30
		hasUncollected := false
		for _, opt := range envPanel.Options {
			sc := ScoreEnvForDiff(opt.EnvID, diffID, goal.PreferCollection, collected)
			if goal.HuntUncollectedEnvs && (collected == nil || !collected[opt.EnvID]) {
				sc += 240
				hasUncollected = true
			}
			if sc > bestScore {
				bestScore = sc
				bestID = opt.EnvID
			}
		}
		// 搜环境模式若全部已收录且有免费刷新，优先刷一次找新环境；常规模式若最优环境偏弱(<88)刷新一次
		wantEnvRefresh := (bestScore < 88) || (goal.HuntUncollectedEnvs && !hasUncollected)
		if wantEnvRefresh && envPanel.RefreshLeft > 0 && try == 0 {
			rResp, _ := caller.Call(protocol.BuildXianYiRefreshEnvPacket(), protocol.ActionIDXianYiRefreshEnv)
			if rResp != nil && len(rResp.Payload) > 0 && rResp.Payload[0] == protocol.XianYiSuccess {
				continue
			}
		}
		sResp, sErr := caller.Call(protocol.BuildXianYiSelectEnvPacket(bestID), protocol.ActionIDXianYiSelectEnv)
		if sErr != nil || sResp == nil || len(sResp.Payload) < 1 {
			return false
		}
		if sResp.Payload[0] == protocol.XianYiSuccess {
			if collected != nil {
				collected[bestID] = true
			}
			slog.Info("仙弈道争选定环境", "role_id", roleID, "env_id", bestID, "name", protocol.XianYiEnvs[bestID].Name, "score", bestScore)
			return true
		}
		return false
	}
	return false
}

func handleSelectStrategy(ctx context.Context, caller *kit.Caller, roleID string, diffID int32, panel *protocol.XianYiMainPanel, goal RunGoal, snap *OutsideSnapshot) bool {
	var collected map[int32]bool
	if snap != nil {
		collected = snap.CollectedStrategies
	}
	choices := panel.StrategyChoices
	if len(choices) == 0 {
		return false
	}

	scoreChoice := func(sid int32) int {
		sc := ScoreStrategyForDiff(sid, panel.NowStage, diffID, goal.PreferCollection, collected)
		// 新手指南 #20 搜策略模式（D1 低难度）：除阶段3主动扣血的「舍身待宝(92)」外，
		// 凡是尚未收录的策略一律 +260 强优先拿下（每局 D1 可稳定收录 3~6 个全新策略且不掉 S 极评！）
		if goal.HuntUncollectedStrategies && (collected == nil || !collected[sid]) {
			if !(sid == 92 && panel.NowStage >= 3) {
				sc += 260
			}
		}
		return sc
	}

	// 1. 免费刷新：搜策略模式下凡是已收录的槽位全部免费刷新搏未收录新策略；常规模式按阶段分数线刷新
	for i := 0; i < len(choices) && ctx.Err() == nil; i++ {
		c := choices[i]
		if c.IsSelected || c.RefreshLeft <= 0 {
			continue
		}
		wantRefresh := false
		if goal.HuntUncollectedStrategies {
			if collected != nil && collected[c.StrategyID] {
				wantRefresh = true // 已收录策略直接用免费刷新博新图鉴！
			} else if c.StrategyID == 92 && panel.NowStage >= 3 {
				wantRefresh = true // 阶段3避开扣血策略保 100 血极评价
			}
		} else {
			sc := ScoreStrategyForDiff(c.StrategyID, panel.NowStage, diffID, goal.PreferCollection, collected)
			refreshThreshold := 88
			if panel.NowStage == 2 {
				refreshThreshold = 96
			} else if panel.NowStage >= 3 {
				refreshThreshold = 108 // 阶段3充分利用免费刷新博取削劫/五转蓄势/阵缘共鸣/四御护主/天诛斩魁/冠冕！
			}
			wantRefresh = sc < refreshThreshold
		}
		if wantRefresh {
			rResp, rErr := caller.Call(protocol.BuildXianYiRefreshStrategyPacket(c.Index), protocol.ActionIDXianYiRefreshStrategy)
			if rErr == nil && rResp != nil {
				if code, updated, pErr := protocol.ParseXianYiRefreshStrategy(rResp.Payload); pErr == nil && code == protocol.XianYiSuccess && len(updated) > 0 {
					choices = updated
				}
			}
		}
	}

	// 2. 选择最高分策略（892/13 入参为策略槽位 index: 0/1/2；在选策略阶段全部槽位均可选）
	bestChoice := choices[0]
	bestScore := -1 << 30
	for _, c := range choices {
		sc := scoreChoice(c.StrategyID)
		if sc > bestScore {
			bestScore = sc
			bestChoice = c
		}
	}

	sResp, sErr := caller.Call(protocol.BuildXianYiSelectStrategyPacket(bestChoice.Index), protocol.ActionIDXianYiSelectStrategy)
	if sErr != nil || sResp == nil || len(sResp.Payload) < 1 {
		slog.Warn("仙弈道争选择策略无回包", "role_id", roleID, "index", bestChoice.Index, "strategy_id", bestChoice.StrategyID, "err", sErr)
		return false
	}
	if sResp.Payload[0] != protocol.XianYiSuccess {
		slog.Warn("仙弈道争选择策略返回非成功", "role_id", roleID, "index", bestChoice.Index, "strategy_id", bestChoice.StrategyID, "code", sResp.Payload[0], "reason", protocol.XianYiResultName(sResp.Payload[0]), "choices", choices)
	}
	if sResp.Payload[0] == protocol.XianYiSuccess {
		if collected != nil {
			collected[bestChoice.StrategyID] = true
		}
		slog.Info("仙弈道争选定策略",
			"role_id", roleID,
			"stage", panel.NowStage,
			"index", bestChoice.Index,
			"strategy_id", bestChoice.StrategyID,
			"name", protocol.XianYiStrategies[bestChoice.StrategyID].Name,
			"score", bestScore,
		)
		return true
	}
	return false
}

func hasUnopenedChests(panel *protocol.XianYiMainPanel) bool {
	if panel == nil {
		return false
	}
	for _, ch := range panel.Chests {
		if ch.ItemNum > 0 {
			return true
		}
	}
	return false
}

func isMultiChoiceChest(ch protocol.XianYiLootChest) bool {
	return ch.PlayerBoxID > 0 && protocol.XianYiBoxTypes[ch.ItemID] == protocol.XianYiBoxSelected && len(ch.StashItems) >= 2
}

// openNonChoiceChests Pass 1：仅开启随机箱、溢出箱与单选项箱；多选一自选箱留给 Pass 2 (布阵后按缺口开启或延迟到中后期)。
func openNonChoiceChests(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	opened := false
	for _, ch := range panel.Chests {
		if ctx.Err() != nil {
			break
		}
		if ch.ItemNum <= 0 || isMultiChoiceChest(ch) {
			continue
		}
		boxType := protocol.XianYiBoxTypes[ch.ItemID]
		for k := int32(0); k < ch.ItemNum && k < 10 && ctx.Err() == nil; k++ {
			var pkt *protocol.Packet
			if ch.PlayerBoxID > 0 && boxType == protocol.XianYiBoxSelected && len(ch.StashItems) > 0 {
				pick := ChooseChestItem(ch, comp, panel)
				pkt = protocol.BuildXianYiOpenChestPacket(ch.PlayerBoxID, 0, pick)
			} else if ch.PlayerBoxID > 0 {
				pkt = protocol.BuildXianYiOpenChestPacket(ch.PlayerBoxID, 0, 0)
			} else {
				pkt = protocol.BuildXianYiOpenChestPacket(0, ch.ItemID, 0)
			}
			resp, err := caller.Call(pkt, protocol.ActionIDXianYiOpenChest)
			if err != nil || resp == nil || len(resp.Payload) < 1 {
				break
			}
			if resp.Payload[0] == protocol.XianYiBenchFull {
				if sellWeakestBench(caller, panel, comp) {
					resp, err = caller.Call(pkt, protocol.ActionIDXianYiOpenChest)
				}
			}
			if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
				break
			}
			opened = true
		}
	}
	return opened
}

// openChoiceChests Pass 2：在搜牌与布阵后逐个评估多选一自选箱；
// 若 ShouldDeferChoiceChest 为 true 则留箱到中后期，否则按当前最新棋盘/背包缺口精准挑选并每次开箱后刷新面板（确保连开 2 个灵材箱时第 2 箱能看到第 1 箱刚拿的灵材！）。
func openChoiceChests(
	ctx context.Context,
	caller *kit.Caller,
	panelPtr **protocol.XianYiMainPanel,
	fetchMain func() (*protocol.XianYiMainPanel, error),
	comp *CompTemplate,
	diffID int32,
	justLost bool,
	ready CombatReadiness,
	forceAll bool,
) (openedAny bool, openedChamp bool) {
	for step := 0; step < 12 && ctx.Err() == nil; step++ {
		panel := *panelPtr
		if panel == nil {
			break
		}
		var chosen *protocol.XianYiLootChest
		for i := range panel.Chests {
			ch := &panel.Chests[i]
			if ch.ItemNum <= 0 || !isMultiChoiceChest(*ch) {
				continue
			}
			if !forceAll && ShouldDeferChoiceChest(*ch, panel, comp, ready, justLost, diffID) {
				continue
			}
			chosen = ch
			break
		}
		if chosen == nil {
			break
		}
		pick := ChooseChestItem(*chosen, comp, panel)
		pkt := protocol.BuildXianYiOpenChestPacket(chosen.PlayerBoxID, 0, pick)
		resp, err := caller.Call(pkt, protocol.ActionIDXianYiOpenChest)
		if err != nil || resp == nil || len(resp.Payload) < 1 {
			break
		}
		if resp.Payload[0] == protocol.XianYiBenchFull {
			if sellWeakestBench(caller, panel, comp) {
				resp, err = caller.Call(pkt, protocol.ActionIDXianYiOpenChest)
			}
		}
		if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		openedAny = true
		if _, isChamp := protocol.XianYiChampions[pick]; isChamp {
			openedChamp = true
		}
		slog.Info("仙弈道争精准开启自选箱",
			"stage", panel.NowStage, "round", panel.NowRound, "hp", panel.HP,
			"box_item_id", chosen.ItemID, "pick_id", pick, "force", forceAll)
		if next, fErr := fetchMain(); fErr == nil && next != nil {
			*panelPtr = next
		} else {
			break
		}
	}
	return openedAny, openedChamp
}

func openAllChests(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	opened := false
	for _, ch := range panel.Chests {
		if ctx.Err() != nil {
			break
		}
		// 官方客户端仅展开 item_num > 0 的有效宝箱（item_num == 0 为历史已开空槽）
		if ch.ItemNum <= 0 {
			continue
		}
		boxType := protocol.XianYiBoxTypes[ch.ItemID]
		for k := int32(0); k < ch.ItemNum && k < 10 && ctx.Err() == nil; k++ {
			var pkt *protocol.Packet
			if ch.PlayerBoxID > 0 && boxType == protocol.XianYiBoxSelected && len(ch.StashItems) > 0 {
				pick := ChooseChestItem(ch, comp, panel)
				pkt = protocol.BuildXianYiOpenChestPacket(ch.PlayerBoxID, 0, pick)
			} else if ch.PlayerBoxID > 0 {
				pkt = protocol.BuildXianYiOpenChestPacket(ch.PlayerBoxID, 0, 0)
			} else {
				pkt = protocol.BuildXianYiOpenChestPacket(0, ch.ItemID, 0)
			}
			resp, err := caller.Call(pkt, protocol.ActionIDXianYiOpenChest)
			if err != nil || resp == nil || len(resp.Payload) < 1 {
				break
			}
			if resp.Payload[0] == protocol.XianYiBenchFull {
				// 备战席满时先售出最弱备战弈子再重试开箱
				if sellWeakestBench(caller, panel, comp) {
					resp, err = caller.Call(pkt, protocol.ActionIDXianYiOpenChest)
				}
			}
			if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
				break
			}
			opened = true
		}
	}
	return opened
}

func sellWeakestBench(caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	weakIdx := -1
	weakScore := 1 << 30
	for i, u := range panel.Units {
		if u.Zone != protocol.XianYiZoneBench {
			continue
		}
		m := protocol.XianYiChampions[u.YiZiID]
		if m.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		sc := UnitBuyScore(u.YiZiID, comp, panel) + int(u.Star)*40
		if sc < weakScore {
			weakScore = sc
			weakIdx = i
		}
	}
	if weakIdx < 0 {
		return false
	}
	u := panel.Units[weakIdx]
	resp, err := caller.Call(protocol.BuildXianYiSellYiZiPacket(u.PlayerYiZiID), protocol.ActionIDXianYiSellYiZi)
	if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
		panel.Units = append(panel.Units[:weakIdx], panel.Units[weakIdx+1:]...)
		return true
	}
	return false
}

func manageEconomyAndShop(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate, diffID int32, justLost bool) bool {
	changed := false
	coin := panel.Coin
	gameLevel := panel.GameLevel
	benchLimit := int(panel.BenchUsableNum)
	if benchLimit <= 0 {
		benchLimit = 9
	}

	isLastTwo := panel.NowStage == 3 && panel.NowRound >= 9

	refreshMainPanel := func() {
		if mpResp, mErr := caller.Call(protocol.BuildXianYiMainPanelInfoPacket(), protocol.ActionIDXianYiMainPanelInfo); mErr == nil && mpResp != nil {
			if mp, pErr := protocol.ParseXianYiMainPanel(mpResp.Payload); pErr == nil {
				*panel = *mp
				coin = panel.Coin
				gameLevel = panel.GameLevel
			}
		}
	}

	benchCount := func() int {
		n := 0
		for _, u := range panel.Units {
			if u.Zone == protocol.XianYiZoneBench {
				n++
			}
		}
		return n
	}

	boardTypes := func() map[int32]int {
		m := make(map[int32]int)
		for _, u := range panel.Units {
			if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
				if meta, ok := protocol.XianYiChampions[u.YiZiID]; ok {
					m[meta.YiZiType]++
				}
			}
		}
		return m
	}

	sameTypeCounts := func(yiziType int32) (c1, c2 int) {
		for _, other := range panel.Units {
			if om, ook := protocol.XianYiChampions[other.YiZiID]; ook && om.YiZiType == yiziType {
				if other.Star == 1 {
					c1++
				} else if other.Star == 2 {
					c2++
				}
			}
		}
		return c1, c2
	}

	benchKeepVal := func(u protocol.XianYiUnit, bt map[int32]int) int {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			return 1 << 29
		}
		if comp != nil && comp.LockedGoal {
			for _, bid := range meta.Bonds {
				if comp.PrimaryBonds[bid] >= 12 {
					return 1 << 28 // 成就锁羁绊模式严禁卖出目标羁绊弈子
				}
			}
		}
		if ((panel.NowStage == 2 && panel.NowRound >= 6) || panel.NowStage >= 3) && meta.Cost <= 2 && bt[meta.YiZiType] == 0 && len(u.Equips) == 0 {
			return -100 + int(meta.Cost)*5
		}
		if panel.NowStage >= 3 && meta.Cost == 3 && bt[meta.YiZiType] == 0 && len(u.Equips) == 0 {
			return -20 + int(u.Star)*10
		}
		cnt1, cnt2 := sameTypeCounts(meta.YiZiType)
		val := UnitBuyScore(u.YiZiID, comp, panel) + int(u.Star)*55
		if meta.Cost >= 4 {
			val += 60
		}
		if cnt1 >= 2 || cnt2 >= 2 {
			val += 70
		}
		if bt[meta.YiZiType] > 0 && meta.Cost >= 3 {
			val += 55
		}
		if len(u.Equips) > 0 {
			val += 15
		}
		if chase := AnalyzeLv10FiveCostChase(panel); chase.SingleLock && meta.YiZiType == chase.LeadType {
			val += 900 // 单锁冲三星五费核心张数严禁被误卖！
		}
		return val
	}

	sellBenchAt := func(idx int) bool {
		if idx < 0 || idx >= len(panel.Units) {
			return false
		}
		target := panel.Units[idx]
		resp, err := caller.Call(protocol.BuildXianYiSellYiZiPacket(target.PlayerYiZiID), protocol.ActionIDXianYiSellYiZi)
		if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
			meta := protocol.XianYiChampions[target.YiZiID]
			refund := meta.Cost
			if target.Star == 2 && refund > 1 {
				refund = meta.Cost * 2
			}
			coin += refund
			panel.Units = append(panel.Units[:idx], panel.Units[idx+1:]...)
			panel.Coin = coin
			changed = true
			return true
		}
		return false
	}

	// sellForFiveCostChase 在「>=6 张单锁冲三星五费」时，安全变现 1 张非目标备战席卡牌换金币/腾格子：
	//   绝对红线：绝不卖场上任何弈子、绝不卖目标 5 费、绝不卖带装备卡或玲珑、绝不卖场上 1★ 核心三神(羲和/帝俊/黑无常)的升二听牌！
	sellForFiveCostChase := func(leadType int32) bool {
		if leadType <= 0 {
			return false
		}
		board1StarCore := make(map[int32]bool)
		for _, u := range panel.Units {
			if (u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist) && u.Star == 1 {
				if um, ok := protocol.XianYiChampions[u.YiZiID]; ok && (um.YiZiType == 38 || um.YiZiType == 39 || um.YiZiType == 40 || um.YiZiType == 41) {
					board1StarCore[um.YiZiType] = true
				}
			}
		}
		bestIdx := -1
		bestPrio := 1 << 30 // 越小越先卖：低费散件 < 4费 < 其他5费备战对子
		for i, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
				continue
			}
			meta, ok := protocol.XianYiChampions[u.YiZiID]
			if !ok || meta.YiZiType == protocol.XianYiTypeLingLong || meta.YiZiType == leadType {
				continue
			}
			if board1StarCore[meta.YiZiType] {
				continue // 保护场上 1★ 羲和/帝俊/黑无常的备战升二听牌
			}
			if comp != nil && comp.LockedGoal {
				locked := false
				for _, bid := range meta.Bonds {
					if comp.PrimaryBonds[bid] >= 12 {
						locked = true
						break
					}
				}
				if locked {
					continue
				}
			}
			prio := int(meta.Cost)*100 + int(u.Star)*25
			if prio < bestPrio {
				bestPrio = prio
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			return false
		}
		return sellBenchAt(bestIdx)
	}

	findWorstBench := func() (int, int) {
		bt := boardTypes()
		worstIdx := -1
		worstVal := 1 << 30
		for i, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneBench {
				continue
			}
			v := benchKeepVal(u, bt)
			if v < worstVal {
				worstVal = v
				worstIdx = i
			}
		}
		return worstIdx, worstVal
	}

	// 先读取本回合 4 大支柱全局态势
	econ := ComputeEconProfile(panel)
	q := AssessBoardQuality(panel)
	ready := AssessCombatReadiness(panel, comp, diffID, justLost)
	horizon := PlanHorizon(panel, econ, q)

	// 特殊策略保护：聚金守一(1) / 守一得机(55) —— 若本回合已经打得过、还没花过钱且非决战，
	// 保持 0 花费直接白赚满额利息 (+9金) 或 +2 免费刷新！
	if econ.ZeroSpendFreeMaxInterest && panel.RoundSpentCoin == 0 && ready.CanBeat && ((panel.NowStage == 1) || (panel.NowStage == 2 && panel.NowRound <= 5 && panel.HP >= 85)) && coin < econ.InterestCapGold {
		return false
	}

	// 0. 备战席智能清仓 + 疏席问道(38)控席 + 3-9/3-10 决战变现
	if isLastTwo {
		for prune := 0; prune < 9 && ctx.Err() == nil; prune++ {
			bt := boardTypes()
			pruneIdx := -1
			for i, u := range panel.Units {
				if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
					continue
				}
				meta, ok := protocol.XianYiChampions[u.YiZiID]
				if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
					continue
				}
				c1, c2 := sameTypeCounts(meta.YiZiType)
				keep := bt[meta.YiZiType] > 0 && ((c1 >= 2) || (c2 >= 2 && c1 >= 1))
				if !keep {
					pruneIdx = i
					break
				}
			}
			if pruneIdx < 0 || !sellBenchAt(pruneIdx) {
				break
			}
		}
	} else if econ.WantSmallBench && benchCount() > 4 {
		// 疏席问道(38)：备战席 <=4 每回合白赚 +3 经验，主动清掉非听牌散件
		for prune := 0; prune < 5 && benchCount() > 4 && ctx.Err() == nil; prune++ {
			bt := boardTypes()
			worstIdx, worstVal := -1, 1<<30
			for i, u := range panel.Units {
				if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
					continue
				}
				meta, ok := protocol.XianYiChampions[u.YiZiID]
				if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
					continue
				}
				c1, c2 := sameTypeCounts(meta.YiZiType)
				if c1 >= 2 || c2 >= 2 || meta.Cost >= 5 {
					continue
				}
				v := benchKeepVal(u, bt)
				if v < worstVal {
					worstVal = v
					worstIdx = i
				}
			}
			if worstIdx < 0 || !sellBenchAt(worstIdx) {
				break
			}
		}
	} else if (panel.NowStage == 2 && panel.NowRound >= 4) || panel.NowStage >= 3 {
		for prune := 0; prune < 6 && ctx.Err() == nil; prune++ {
			bt := boardTypes()
			pruneIdx := -1
			for i, u := range panel.Units {
				if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
					continue
				}
				meta, ok := protocol.XianYiChampions[u.YiZiID]
				if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
					continue
				}
				c1, c2 := sameTypeCounts(meta.YiZiType)
				isPair := c1 >= 2 || c2 >= 2
				inComp := false
				isLockedGoalUnit := false
				if comp != nil {
					for _, bid := range meta.Bonds {
						if comp.PrimaryBonds[bid] > 0 {
							inComp = true
						}
						if comp.LockedGoal && comp.PrimaryBonds[bid] >= 12 {
							isLockedGoalUnit = true
						}
					}
				}
				if isLockedGoalUnit {
					continue // 成就锁羁绊模式保留备战席中的目标羁绊卡
				}
				if ((panel.NowStage == 2 && panel.NowRound >= 6) || panel.NowStage >= 3) && meta.Cost <= 2 && bt[meta.YiZiType] == 0 {
					pruneIdx = i
					break
				}
				if panel.NowStage >= 3 && meta.Cost == 3 && bt[meta.YiZiType] == 0 && (u.Star == 1 || benchCount() >= 6) {
					pruneIdx = i
					break
				}
				if panel.NowStage == 2 && meta.Cost == 1 && u.Star == 1 && bt[meta.YiZiType] == 0 && !isPair {
					pruneIdx = i
					break
				}
				if benchCount() >= benchLimit-2 && meta.Cost <= 3 && u.Star == 1 && bt[meta.YiZiType] == 0 && !isPair {
					pruneIdx = i
					break
				}
				if benchCount() >= benchLimit-2 && meta.Cost == 4 && u.Star == 1 && bt[meta.YiZiType] == 0 && !isPair && !inComp {
					pruneIdx = i
					break
				}
			}
			if pruneIdx < 0 || !sellBenchAt(pruneIdx) {
				break
			}
		}
	} else if (panel.NowStage == 1 && panel.NowRound >= 5) || (panel.NowStage == 2 && panel.NowRound <= 3) {
		// 阶段 1-5 ~ 2-3 前期备战席瘦身：备战席拥挤 (>=6) 或差 1~2 金上整十利息时，清掉未上阵非对子的 1★ 低费杂卡，加速吃满 50 息！
		for prune := 0; prune < 4 && ctx.Err() == nil; prune++ {
			needEarlySnap := econ.InterestCapGold > 0 && coin < econ.InterestCapGold && (10-(coin%10)) <= 2
			if benchCount() < 6 && !needEarlySnap {
				break
			}
			bt := boardTypes()
			pruneIdx := -1
			for i, u := range panel.Units {
				if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 || u.Star > 1 {
					continue
				}
				meta, ok := protocol.XianYiChampions[u.YiZiID]
				if !ok || meta.YiZiType == protocol.XianYiTypeLingLong || bt[meta.YiZiType] > 0 {
					continue
				}
				if comp != nil && comp.LockedGoal {
					locked := false
					for _, bid := range meta.Bonds {
						if comp.PrimaryBonds[bid] >= 12 {
							locked = true
							break
						}
					}
					if locked {
						continue
					}
				}
				c1, c2 := sameTypeCounts(meta.YiZiType)
				if c1 >= 2 || c2 >= 1 {
					continue // 保留听牌对子
				}
				if meta.Cost == 1 || (benchCount() >= 7 && meta.Cost == 2) {
					pruneIdx = i
					break
				}
			}
			if pruneIdx < 0 || !sellBenchAt(pruneIdx) {
				break
			}
		}
	}

	// 动态刷新 4 支柱状态与预算底线
	evalState := func() (EconProfile, BoardQuality, CombatReadiness, HorizonPlan, int32, int32, bool) {
		e := ComputeEconProfile(panel)
		bq := AssessBoardQuality(panel)
		cr := AssessCombatReadiness(panel, comp, diffID, justLost)
		hp := PlanHorizonForDiff(panel, e, bq, diffID)

		stabLv8 := bq.DeployedHi45 >= 4 && bq.Deployed2Star >= 4 && bq.Deployed2StarHi >= 2
		stabS3 := bq.DeployedHi45 >= 5 && bq.Deployed2Star >= 5 && bq.Deployed2StarHi >= 3
		capGold := e.InterestCapGold
		// 阶段 2-6 起与阶段 3：即使拿到聚金守一(90)/聚金盈满(100)，也不再死守 90~100 金耽误拉9和D牌！
		if ((panel.NowStage == 2 && panel.NowRound >= 6) || panel.NowStage >= 3) && capGold > 50 {
			capGold = 50
		}

		// A. 3-8~3-10 决战：残值归零，全仓换即时战力！
		if hp.Type == PlanFinalBossAllIn {
			return e, bq, cr, hp, 0, 0, true
		}

		// B. 斩息问道 (cap=0)：0 利息局，绝不留闲钱！
		if capGold == 0 {
			allowRoll := panel.NowStage >= 2 && (gameLevel >= hp.TargetLevel || (!cr.CanBeat && cr.MustWinNow) || panel.NowStage >= 3)
			return e, bq, cr, hp, 0, 0, allowRoll
		}

		hasLv9Bonus := false
		for _, sid := range panel.StrategyIDs {
			if (sid == 64 || sid == 89) && gameLevel < 9 {
				hasLv9Bonus = true
				break
			}
		}

		// C. 打不过且必须赢（阶段3 / Boss / 高连胜 / 低血）：放开底线直到 CanBeat 翻正！
		if !cr.CanBeat && cr.MustWinNow {
			if panel.NowStage >= 3 {
				if gameLevel >= 9 {
					// 阶段 3 前中期 (3-1~3-7) 已在 9 级全队基本 2★ 且实盘连胜：
					// 打破「9 级无限空 D」死循环，守住 50 金满息 + 溢出买经验直冲 10 级！
					if shouldHoldLv9GoldForLv10(panel, e, hp, bq, diffID, justLost, true) {
						return e, bq, cr, hp, capGold, capGold, false
					}
					// 已到 10 级且在 3-4~3-7 健康连胜：守住 50 金吃息慢 D（用 >50 金溢出钱滚 25% 五费商店），
					// 把 65~90 金现金弹药完整保留到 3-8 决战或「单锁达到 80% 必成预算」再一口梭哈，绝不提前打干利息！
					if slowFloor, ok := shouldLv10SlowRollAboveCap(panel, e, bq, justLost, true); ok {
						return e, bq, cr, hp, slowFloor, slowFloor, true
					}
					return e, bq, cr, hp, 0, 0, true
				}
				// 阶段 3 前期 (3-1~3-6) 仍在 8 级：打破「8级死循环」！
				//   1) 血量够扛 1 波且 1 回合内可跨 9 级；
				//   2) 或已经在阶段 3 连胜 2+ 波 (!justLost && WinStreak>=2)，实盘证明 8 级已稳赢小怪 -> 立刻停 D 攒钱升 9 级打 3-10 首领！
				_, gTo9 := ExpGoldNeededForDiff(gameLevel, panel.GameExp, e.BuyExpCost, diffID)
				if gameLevel == 8 && panel.NowRound <= 6 && gTo9 > 0 {
					if (!justLost && panel.WinStreak >= 2 && bq.DeployedHi45 >= 5 && bq.Deployed2Star >= 4) ||
						(panel.NowRound <= 4 && ((hasLv9Bonus && panel.HP >= 45 && gTo9 <= coin+24) ||
							(panel.HP >= 70 && panel.NowRound <= 3 && gTo9 <= coin+28) ||
							(panel.HP >= 60 && gTo9 <= coin+16))) {
						return e, bq, cr, hp, minInt32(20, capGold), capGold, false
					}
				}
				return e, bq, cr, hp, 0, 0, true
			}
			// 阶段 2-9~2-10 已在 8 级（无论 Fast-9 还是 StabilizeLv8）：
			// 只要血量健康 (>=68)，或含九转加冠/赐金红利 (>=48血且距9级差<=32金)，或 3-1 直接跨 9 级 (>=56血且差<=22金)，
			// 绝不在 2-10 的 8 级 (3% 5费) 把上 9 的钱 D 光导致阶段 3 卡死在 8 级！
			if panel.NowStage == 2 && panel.NowRound >= 9 && gameLevel == 8 {
				_, gTo9 := ExpGoldNeededForDiff(gameLevel, panel.GameExp, e.BuyExpCost, diffID)
				if panel.HP >= 68 ||
					(hasLv9Bonus && panel.HP >= 48 && gTo9 > 0 && gTo9 <= coin+32) ||
					(panel.HP >= 56 && gTo9 > 0 && gTo9 <= coin+22) {
					return e, bq, cr, hp, minInt32(20, capGold), capGold, false
				}
			}
			// 阶段 2 打不过且必须保连胜/保血（HP<=45 进入生死线，底线直接归 0 救命，绝不捏着40金死在3-1！）
			emergFloor := minInt32(20, capGold)
			if panel.HP <= 45 {
				emergFloor = 0
			} else if panel.HP <= 58 || cr.RoundType == RoundTypeBoss {
				emergFloor = minInt32(10, capGold)
			}
			// 阶段 2 处于 6/7 级且血量 >45 时，严禁恐慌性在低概率池把钱 D 光导致 3-1 还在 7 级！
			// 必须优先攒钱升 8 级（4费概率翻 2.2 倍 + 多 1 人口），仅在 HP<=45 生死线才允许 6/7 级急 D 救命。
			allowRoll := panel.NowStage >= 2 && (gameLevel >= 8 || panel.HP <= 45)
			return e, bq, cr, hp, emergFloor, emergFloor, allowRoll
		}

		// D. 当前打得过（或阶段1/2前期低连胜不值得毁经济救6血）：
		//    守住利息上限，按 HorizonPlan 把冗余资金投向未来 3-1 / 3-10 瓶颈！
		switch hp.Type {
		case PlanEconEarly:
			return e, bq, cr, hp, capGold, capGold, false
		case PlanFast9:
			// Fast-9：不浪费金币在 7/8 级 D 牌，留钱冲 9 级；到 9 级后立刻开搜！
			// 若已在 2-10 首领前升到 9 级且高费未成型，底线直接放宽至 0 金全力提 2★（多 5 次 9 级 D 牌，赢 2-10 省 19 血+保 4 金连胜！）
			if gameLevel >= 9 {
				if !stabS3 {
					f9Floor := minInt32(20, capGold)
					if panel.NowStage == 2 && panel.NowRound >= 10 {
						f9Floor = 0
					}
					return e, bq, cr, hp, f9Floor, f9Floor, true
				}
				if coin >= capGold+4 {
					return e, bq, cr, hp, capGold, capGold, true
				}
				return e, bq, cr, hp, capGold, capGold, false
			}
			return e, bq, cr, hp, capGold, capGold, false
		case PlanStabilizeLv8:
			// 倒推预算偏紧需在 8 级稳血：
			//   - 若当前已打得过 (Branch D) 且未掉血并处于连胜(>=2)或健康血线(>=55)，严禁在 8 级(仅3%五费)盲目把钱 D 穿到 20 金，
			//     必须守住 50 满息并把溢出资金平滑买经验保 2-10 上 9 级（124 局实盘 3-1 9级胜率 71% vs 8级 33%！）；
			//   - 仅当刚输或低血未连胜 (HP<55 && WinStreak<2) 时才在 8 级保底 20 金 D 成型。
			if gameLevel >= 8 && !stabLv8 && (justLost || (panel.HP < 55 && panel.WinStreak < 2)) {
				return e, bq, cr, hp, minInt32(20, capGold), minInt32(20, capGold), true
			}
			return e, bq, cr, hp, capGold, capGold, false
		default: // PlanStage3Cap（阶段 3 已打得过当前波，继续向 3-10 首领拉满 2★ 高费或冲 10 级）
			if shouldHoldLv9GoldForLv10(panel, e, hp, bq, diffID, justLost, false) {
				return e, bq, cr, hp, capGold, capGold, false
			}
			if slowFloor, ok := shouldLv10SlowRollAboveCap(panel, e, bq, justLost, false); ok {
				return e, bq, cr, hp, slowFloor, slowFloor, true
			}
			if gameLevel >= 10 && panel.NowStage >= 3 && panel.NowRound >= 6 && AnalyzeLv10FiveCostChase(panel).SingleLock {
				return e, bq, cr, hp, 0, 0, true // 10 级单锁达到 80% 弹药线或已过慢 D 窗口，全仓冲刺 3★ 5 费！
			}
			if gameLevel >= 9 && !stabS3 {
				return e, bq, cr, hp, minInt32(10, capGold), minInt32(10, capGold), true
			}
			if gameLevel >= 9 {
				// 阶段 3 已打得过且已稳住 (stabS3)：严禁把 50 金 D 穿到 10 金毁掉利息与 3-8 决战弹药！
				// 血量 >=40 时守住 40 金吃息慢 D，低血 (<40) 时守住 20 金慢 D 补强防翻车。
				slowCap := minInt32(40, capGold)
				if panel.HP < 40 {
					slowCap = minInt32(20, capGold)
				}
				return e, bq, cr, hp, slowCap, slowCap, true
			}
			return e, bq, cr, hp, minInt32(20, capGold), capGold, false
		}
	}

	// 公共商店选购（融合静态 UnitBuyScore + 精确模拟 ΔPower/ΔGold 边际收益！）
	buyFromShop := func(interestFloor int32, curPower int, mustWin bool) (*protocol.XianYiShopInfo, bool) {
		sResp, sErr := caller.Call(protocol.BuildXianYiGetShopInfoPacket(), protocol.ActionIDXianYiGetShopInfo)
		if sErr != nil || sResp == nil {
			return nil, false
		}
		shop, pErr := protocol.ParseXianYiShopInfo(sResp.Payload)
		if pErr != nil || shop.Result != protocol.XianYiSuccess {
			return nil, false
		}

		type cand struct {
			slot   protocol.XianYiShopSlot
			score  int
			deltaP int
			cost   int32
		}
		cands := make([]cand, 0, len(shop.Slots))
		for _, sl := range shop.Slots {
			if sl.YiZiID <= 0 {
				continue
			}
			meta, ok := protocol.XianYiChampions[sl.YiZiID]
			if !ok {
				continue
			}
			sc := UnitBuyScore(sl.YiZiID, comp, panel)
			dp := 0
			if sc > 0 {
				dp = SimulateShopBuyDelta(panel, comp, sl.YiZiID, curPower)
				// 把真实的即时边际战力增量 (ΔPower / cost) 注入打分，优先买确定性提升最大的升星/羁绊卡！
				if dp > 0 && meta.Cost > 0 {
					evBoost := (dp / int(meta.Cost))
					if evBoost > 120 {
						evBoost = 120
					}
					sc += evBoost
				}
			}
			cands = append(cands, cand{slot: sl, score: sc, deltaP: dp, cost: meta.Cost})
		}
		sort.Slice(cands, func(i, j int) bool { return cands[i].score > cands[j].score })

		minBuyScore := 26
		if panel.NowStage == 1 && panel.NowRound <= 3 {
			minBuyScore = 10
		} else if panel.NowStage == 2 {
			minBuyScore = 44
		} else if panel.NowStage >= 3 {
			minBuyScore = 60
		}

		boughtAny := false
		chaseNow := AnalyzeLv10FiveCostChase(panel)
		for _, c := range cands {
			if c.score < minBuyScore {
				continue
			}
			cMeta := protocol.XianYiChampions[c.slot.YiZiID]
			isSingleLockTarget := chaseNow.SingleLock && panel.NowStage >= 3 && (gameLevel >= 10 || (panel.NowRound >= 8 && chaseNow.LeadCopies >= 7)) && cMeta.YiZiType == chaseNow.LeadType
			if isSingleLockTarget && coin < c.cost {
				for trySell := 0; trySell < 4 && coin < c.cost; trySell++ {
					if !sellForFiveCostChase(chaseNow.LeadType) {
						break
					}
				}
			}
			if coin < c.cost {
				continue
			}
			// 保护利息底线：仅当确定性即时战力提升极高 (deltaP>=220)、115+ 核心升星卡或单锁三星五费目标才破底线！
			breakThreshold := isSingleLockTarget || c.score >= 115 || c.deltaP >= 220 || (mustWin && c.deltaP >= 120)
			if !breakThreshold && panel.NowRound > 3 && coin-c.cost < interestFloor && coin >= interestFloor {
				continue
			}
			if benchCount() >= benchLimit {
				if isSingleLockTarget {
					if !sellForFiveCostChase(chaseNow.LeadType) {
						continue
					}
				} else {
					worstIdx, worstVal := findWorstBench()
					isHighCost := c.cost >= 4
					worstIsLow := worstIdx >= 0 && protocol.XianYiChampions[panel.Units[worstIdx].YiZiID].Cost <= 3
					if worstIdx < 0 || (!(isHighCost && worstIsLow && c.score >= 64) && c.score < 105 && c.deltaP < 180 && c.score <= worstVal+12) || !sellBenchAt(worstIdx) {
						continue
					}
				}
			}
			bResp, bErr := caller.Call(protocol.BuildXianYiBuyYiZiPacket(c.slot.GridID), protocol.ActionIDXianYiBuyYiZi)
			if bErr != nil || bResp == nil || len(bResp.Payload) < 1 {
				continue
			}
			if bResp.Payload[0] == protocol.XianYiSuccess {
				coin -= c.cost
				changed = true
				boughtAny = true
				refreshMainPanel()
			}
		}
		return shop, boughtAny
	}

	// 1. 先扫一遍当前免费商店里的确定性高 EV 升星/核心牌；
	//    但若在 2-10 / 3-1~3-3 处于 8 级且手里金币已经足够本回合直接跨上 9 级，锁住冲 9 资金不被 8 级商店买散件花穿！
	econ, q, ready, horizon, initInterest, _, _ := evalState()
	shopFloor := initInterest
	if gameLevel == 8 && horizon.TargetLevel >= 9 && ((panel.NowStage == 2 && panel.NowRound == 10) || (panel.NowStage == 3 && panel.NowRound <= 3)) {
		hasWindfall := false
		for _, sid := range panel.StrategyIDs {
			if sid == 64 || sid == 89 {
				hasWindfall = true
				break
			}
		}
		lv9Buf := lv9CrossReserveAt210(panel, econ, diffID, hasWindfall)
		if _, gTo9 := ExpGoldNeededForDiff(gameLevel, panel.GameExp, econ.BuyExpCost, diffID); gTo9 > 0 && coin >= gTo9+lv9Buf && gTo9+lv9Buf > shopFloor {
			shopFloor = gTo9 + lv9Buf
		}
	} else if gameLevel == 9 && horizon.TargetLevel >= 10 && panel.NowStage == 3 && panel.NowRound <= 9 {
		rollKeep := Lv10CrossRollReserve(panel, econ, diffID)
		if _, gTo10 := ExpGoldNeededForDiff(gameLevel, panel.GameExp, econ.BuyExpCost, diffID); gTo10 > 0 && coin >= gTo10+rollKeep && gTo10+rollKeep > shopFloor {
			shopFloor = gTo10 + rollKeep
		}
	}
	firstShop, _ := buyFromShop(shopFloor, ready.CurrentPower, !ready.CanBeat && ready.MustWinNow)

	// 2. 跨门槛边际 EV 买经验：对比「升级 EV」vs「D 牌 Outs EV」，按未来节点预算精准升级！
	econ, q, ready, horizon, _, _, _ = evalState()
	effCap := econ.InterestCapGold
	if ((panel.NowStage == 2 && panel.NowRound >= 6) || panel.NowStage >= 3) && effCap > 50 {
		effCap = 50
	}
	lvReserve := effCap
	allowSurplusXP := false
	hasLv9Windfall := false
	for _, sid := range panel.StrategyIDs {
		if (sid == 64 || sid == 89) && gameLevel < 9 {
			hasLv9Windfall = true
			break
		}
	}
	switch horizon.Type {
	case PlanEconEarly:
		if panel.NowRound >= 4 {
			allowSurplusXP = true
			if gameLevel < 5 && panel.NowRound <= 6 {
				lvReserve = minInt32(10, econ.InterestCapGold)
			} else if gameLevel < 6 && panel.NowRound >= 9 {
				// 1-9/1-10 必跨 Lv.6：最多放宽 1 档利息 (40金底线)，消灭卡 5 级输 1-10 首领并带 Lv.5 进 2-1 的掉血陷阱（207 局实盘 2-1 Lv.5 胜率仅 48.6%）
				lvReserve = minInt32(40, effCap)
			} else {
				lvReserve = econ.InterestCapGold
			}
		}
	case PlanFast9:
		allowSurplusXP = true
		if panel.NowRound < 6 {
			// 207 局实盘：2-1~2-4 零败胜率 87.7%(D37+ 95.0%)，3 败跌至 23.1%，4 败 0.0%！
			//   - 健康未连丢血时仍守 30 金利息雪球，绝不因 2-1/2-2 偶输 1 波毁经济；
			//   - 2-2 仍卡 6 级且刚输/HP<=80 时放宽至 20 金跨 7 级（避免 2-2 Lv.6 32% 胜率陷阱）；
			//   - 7 级血量承压 (HP<=64) 放宽至 16 金，或 2-3~2-5 刚战败且 HP<=74 放宽至 18 金提前跨 8 级止血！
			if gameLevel == 7 && panel.HP <= 64 {
				lvReserve = minInt32(16, effCap)
			} else if gameLevel == 7 && justLost && panel.NowRound >= 3 && panel.HP <= 74 {
				lvReserve = minInt32(18, effCap)
			} else if gameLevel == 6 && panel.NowRound >= 2 && (justLost || panel.HP <= 80) {
				lvReserve = minInt32(20, effCap)
			} else {
				lvReserve = minInt32(30, effCap)
			}
		} else if gameLevel == 8 && panel.NowRound >= 9 {
			// 2-10 首领跨 9 级与 shopFloor 1:1 共用 lv9CrossReserveAt210：
			// 高难血量健康且无九转红利时留 12~14 金搜牌缓冲，否则 2-10 吃满利息+自然经验，3-1 富贵跨 9！
			if hasLv9Windfall {
				lvReserve = 0
			} else if panel.NowRound == 10 {
				lvReserve = lv9CrossReserveAt210(panel, econ, diffID, hasLv9Windfall)
			} else {
				lvReserve = minInt32(8, effCap)
			}
		} else {
			lvReserve = minInt32(20, effCap)
		}
	case PlanStabilizeLv8:
		if gameLevel < 8 {
			// HP<=45 生死线或 2-6 起立刻归 0 跨上 8 级止血；2-1~2-5 且血量 >45 保留 20 金利息底线，
			// 避免 2-3 连输两波 (56血) 就把 57 金一口气砸成 5 金冲 8 级、丢掉 7 回合 35 金利息导致全程上不了 9 级！
			if panel.HP <= 45 || panel.NowRound >= 6 {
				lvReserve = 0
			} else {
				lvReserve = minInt32(20, effCap)
			}
			allowSurplusXP = true
		} else if horizon.TargetLevel >= 9 {
			// 已在 8 级稳住并开放上 9 级：用超 50 金冗余买经验；2-10 跨 9 级与 Fast-9 / shopFloor 保持统一底线！
			allowSurplusXP = true
			if hasLv9Windfall && panel.NowRound >= 9 {
				lvReserve = 0
			} else if panel.NowRound == 10 {
				lvReserve = lv9CrossReserveAt210(panel, econ, diffID, hasLv9Windfall)
			} else {
				lvReserve = minInt32(20, effCap)
			}
		} else {
			lvReserve = econ.InterestCapGold // 先在 8 级稳血
		}
	case PlanStage3Cap:
		if gameLevel < 8 {
			lvReserve = 0
		} else if gameLevel == 8 {
			// 阶段 3 仍在 8 级：无论血量高低，只要金币够跨 9 级一律归 0 直接跨上 9 级（+1 人口 + 10% 五费概率），
			// 绝不再为保 10 金 1 块利息卡在 244/248 经验差 4 点止步 8 级被团灭（D29 实盘血泪教训）！
			lvReserve = 0
			allowSurplusXP = panel.HP >= 55 || hasLv9Windfall || econ.InterestCapGold == 0 || (!justLost && panel.WinStreak >= 2)
		} else if gameLevel == 9 && horizon.TargetLevel >= 10 {
			// 概率推导动态跨 10 底线：3-1~3-6 保持 50 金满息不降息（用超 50 金溢出买经验），
			// 3-7 留 40 金（或单锁 80% 预算），确保带着充裕弹药上 10！
			allowSurplusXP = true
			lvReserve = Lv10CrossRollReserve(panel, econ, diffID)
		}
	case PlanFinalBossAllIn:
		// 3-8~3-9 按缺牌数 k 精确留足 D 牌净现金（22~44 金）；3-10 仅便宜跨级或达标才升 10！
		lvReserve = 0
		if gameLevel == 9 && horizon.TargetLevel >= 10 && panel.NowRound < 10 {
			lvReserve = Lv10CrossRollReserve(panel, econ, diffID)
		}
	}

	// 2-10 / 3-1~3-3 冲 9 级「卖闲置备战卡凑整跨级」：
	// 若距离直接跨上 9 级仅差 <=12 金（如 3-1 差 3 金），卖掉备战席非对子闲置散件当回合直接上 9 级（避免再白挨 -31 血）！
	if gameLevel == 8 && horizon.TargetLevel >= 9 && ((panel.NowStage == 2 && panel.NowRound == 10) || (panel.NowStage == 3 && panel.NowRound <= 3)) {
		_, gTo9 := ExpGoldNeededForDiff(gameLevel, panel.GameExp, econ.BuyExpCost, diffID)
		shortfall := gTo9 - coin
		if shortfall > 0 && shortfall <= 12 {
			soldForLv9 := false
			for sellTry := 0; sellTry < 4 && coin < gTo9 && ctx.Err() == nil; sellTry++ {
				bt := boardTypes()
				bestIdx := -1
				bestVal := 1 << 30
				for i, u := range panel.Units {
					if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
						continue
					}
					meta, ok := protocol.XianYiChampions[u.YiZiID]
					if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
						continue
					}
					c1, c2 := sameTypeCounts(meta.YiZiType)
					if c1 >= 2 || c2 >= 2 {
						continue // 保留听牌对子
					}
					v := benchKeepVal(u, bt)
					if v < bestVal {
						bestVal = v
						bestIdx = i
					}
				}
				if bestIdx < 0 || !sellBenchAt(bestIdx) {
					break
				}
				soldForLv9 = true
			}
			if soldForLv9 && coin >= gTo9 {
				lvReserve = 0
			}
		}
	}

	for lvStep := 0; lvStep < 22 && gameLevel < horizon.TargetLevel && ctx.Err() == nil; lvStep++ {
		lvCost, lvDelta, lvEV := EvaluateLevelUpEVForDiff(panel, comp, econ, ready.CurrentPower, diffID)
		if lvCost <= 0 || coin < econ.BuyExpCost {
			break
		}
		// 决战或阶段3急缺战力时：
		//   - 若 PlanHorizonForDiff 已通过概率+留钱门控批准冲 10 级 (gameLevel==9 && TargetLevel>=10)，直接放行跨 10，
		//     绝不再被仅算+1人口增量的旧 lvDelta<350 逻辑一票否决（该矛盾曾导致 exp=314/323 沉没 60+ 金经验在 3-8 功亏一篑）！
		//   - 其余等级 (<9) 维持原边际 EV 对比。
		if horizon.Type == PlanFinalBossAllIn {
			if coin < lvCost {
				break
			}
			if !(gameLevel == 9 && horizon.TargetLevel >= 10) {
				_, rollEV := CountRollOuts(panel, comp, econ)
				if lvDelta < 350 && lvEV < rollEV {
					break
				}
			}
		}
		canCrossNow := coin-lvCost >= lvReserve
		if horizon.Type == PlanEconEarly && panel.NowRound <= 6 && lvReserve < econ.InterestCapGold && lvCost > econ.BuyExpCost*2 {
			canCrossNow = false // 1-4~1-6 连胜节奏仅补 <=2 手经验跨级；1-9/1-10 跨 6 级不受此限
		}
		canSpendSurplus := allowSurplusXP && (econ.InterestCapGold == 0 || coin >= effCap+econ.BuyExpCost)
		if !canCrossNow && !canSpendSurplus {
			break
		}
		resp, err := caller.Call(protocol.BuildXianYiBuyExpPacket(), protocol.ActionIDXianYiBuyExp)
		if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		coin -= econ.BuyExpCost
		changed = true
		refreshMainPanel()
		econ, q, ready, horizon, _, _, _ = evalState()
	}

	// 3. 免费刷新 + 基于「Outs × ArrShop EV」与「打得过即停」的动态 D 牌循环
	maxRefreshes := 12
	if horizon.Type == PlanFinalBossAllIn {
		maxRefreshes = 24
	} else if panel.NowStage >= 3 {
		maxRefreshes = 20
	}
	if panel.NowStage >= 3 && gameLevel >= 10 && AnalyzeLv10FiveCostChase(panel).SingleLock {
		maxRefreshes = 32
	}

	curShop := firstShop
	refreshesUsed := 0
	singleLockLogged := false
	for loop := 0; loop <= maxRefreshes && ctx.Err() == nil; loop++ {
		eNow, _, rNow, hNow, interestFloor, rollFloor, allowPaidRoll := evalState()
		if loop > 0 {
			curShop, _ = buyFromShop(interestFloor, rNow.CurrentPower, !rNow.CanBeat && rNow.MustWinNow)
			if curShop != nil {
				eNow, _, rNow, hNow, interestFloor, rollFloor, allowPaidRoll = evalState()
			}
		}
		if curShop == nil {
			break
		}

		// 10 级单锁 (>=6 张 5 费，或 3-8+ 9 级已 7~8 张 5 费) 冲刺：手头现金不足 7 金 (2刷新+5买卡) 时，
		// 安全清仓非目标备战席散件/四费对子换钱续 D，绝不动场上核心战力！
		chaseRoll := AnalyzeLv10FiveCostChase(panel)
		singleLockSprint := chaseRoll.SingleLock && panel.NowStage >= 3 &&
			((gameLevel >= 10 && panel.NowRound >= 6) || (gameLevel >= 9 && panel.NowRound >= 8 && chaseRoll.LeadCopies >= 7))
		if singleLockSprint && maxRefreshes < 32 {
			maxRefreshes = 32
		}
		if singleLockSprint && allowPaidRoll && refreshesUsed < maxRefreshes && curShop.FreeRefresh == 0 && coin < 7 {
			soldCnt := 0
			for soldCnt < 3 && coin < 7 {
				if !sellForFiveCostChase(chaseRoll.LeadType) {
					break
				}
				soldCnt++
			}
			if soldCnt > 0 && !singleLockLogged {
				singleLockLogged = true
				slog.Info("仙弈道争单锁清备战冲三星五费", "stage", panel.NowStage, "round", panel.NowRound, "lv", gameLevel, "lead_type", chaseRoll.LeadType, "copies", chaseRoll.LeadCopies, "sold", soldCnt, "coin", coin)
			}
		}

		wantRefresh := false
		if curShop.FreeRefresh > 0 {
			wantRefresh = true
		} else if allowPaidRoll && refreshesUsed < maxRefreshes && coin >= rollFloor+2 {
			outs, rollEV := CountRollOuts(panel, comp, eNow)
			// 决战/必须赢/单锁冲三星五费直接 D；常规稳态/冗余资金局要求有足够听牌或高费概率 EV 才花钱 D！
			if singleLockSprint || hNow.Type == PlanFinalBossAllIn || (!rNow.CanBeat && rNow.MustWinNow) {
				wantRefresh = true
			} else if outs >= 1 || rollEV >= 24 || gameLevel >= 9 {
				wantRefresh = true
			}
		}
		if !wantRefresh {
			break
		}
		rResp, rErr := caller.Call(protocol.BuildXianYiRefreshShopPacket(), protocol.ActionIDXianYiRefreshShop)
		if rErr != nil || rResp == nil || len(rResp.Payload) < 1 || rResp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		if curShop.FreeRefresh == 0 {
			coin -= 2
		}
		refreshesUsed++
		changed = true
	}

	// 4. 回合末「模 10 凑整吃息」：当前打得过且距下一整十利息档仅差 <=4 金时，卖掉 1 张备战席闲置散件卡上利息！
	econEnd := ComputeEconProfile(panel)
	readyEnd := AssessCombatReadiness(panel, comp, diffID, justLost)
	bqEnd := AssessBoardQuality(panel)
	hpEnd := PlanHorizonForDiff(panel, econEnd, bqEnd, diffID)
	bankingForLv := !justLost && panel.WinStreak >= 2 && (panel.NowStage <= 2 || shouldHoldLv9GoldForLv10(panel, econEnd, hpEnd, bqEnd, diffID, justLost, true))
	if econEnd.InterestCapGold > 0 && coin < econEnd.InterestCapGold && (readyEnd.CanBeat || bankingForLv) && !isLastTwo {
		needSnap := 10 - (coin % 10)
		if needSnap > 0 && needSnap <= 4 {
			bt := boardTypes()
			snapIdx := -1
			for i, u := range panel.Units {
				if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
					continue
				}
				meta, ok := protocol.XianYiChampions[u.YiZiID]
				if !ok || meta.YiZiType == protocol.XianYiTypeLingLong || meta.Cost >= 5 {
					continue
				}
				c1, c2 := sameTypeCounts(meta.YiZiType)
				if bt[meta.YiZiType] > 0 || c1 >= 2 || c2 >= 2 {
					continue
				}
				refund := meta.Cost
				if u.Star == 2 && refund > 1 {
					refund = meta.Cost * 2
				}
				if refund >= needSnap && (meta.Cost <= 3 || (panel.NowStage >= 3 && benchCount() >= 5)) {
					snapIdx = i
					break
				}
			}
			if snapIdx >= 0 {
				sellBenchAt(snapIdx)
			}
		}
	}

	return changed
}

func minInt32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func syncBoard(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	front, assist := SelectBestLineupAt(panel.Units, panel.PopMax, comp, panel.NowStage, panel.NowRound)
	if len(front) == 0 {
		return false
	}

	wantFront := make(map[int32]bool, len(front))
	for _, u := range front {
		wantFront[u.PlayerYiZiID] = true
	}
	wantAssist := make(map[int32]bool, len(assist))
	for _, u := range assist {
		wantAssist[u.PlayerYiZiID] = true
	}

	benchLimit := int8(panel.BenchUsableNum)
	if benchLimit <= 0 {
		benchLimit = 9
	}

	usedBench := make(map[int8]bool)
	usedFront := make(map[int8]bool)
	usedAssist := make(map[int8]bool)
	for _, u := range panel.Units {
		switch u.Zone {
		case protocol.XianYiZoneBench:
			usedBench[u.Pos] = true
		case protocol.XianYiZoneFront:
			usedFront[u.Pos] = true
		case protocol.XianYiZoneAssist:
			usedAssist[u.Pos] = true
		}
	}

	findFreeSlot := func(used map[int8]bool, order []int8) (int8, bool) {
		for _, pos := range order {
			if !used[pos] {
				return pos, true
			}
		}
		return 0, false
	}

	benchOrder := make([]int8, 0, benchLimit)
	for p := int8(1); p <= benchLimit; p++ {
		benchOrder = append(benchOrder, p)
	}
	// 官方客户端 (xian_yi_dao_zheng_main_panel.swf & tactics.swf) 真实九宫格纵向三列坐标（我方在左、面向右侧敌人）：
	//   前排最右列 (x=905): 1(上) / 2(中) / 3(下) -> 专职护卫主坦（1号位吃天元镇位）
	//   中排中间列 (x=805): 4(上) / 5(中) / 6(下) -> 半肉普攻战士
	//   后排最左列 (x=705): 7(上) / 8(中) / 9(下) -> 绝伤脆皮主C（最晚受击）
	frontSimpleOrder := []int8{1, 2, 3, 4, 5, 6, 7, 8, 9}
	assistOrder := []int8{1, 2, 3, 4, 5, 6}

	changed := false

	deployFront := func(u protocol.XianYiUnit) bool {
		meta := protocol.XianYiChampions[u.YiZiID]
		order := frontSlotOrderForTankPriority(tankPriority(meta))
		for _, tryOrder := range [][]int8{order, frontSimpleOrder} {
			pos, ok := findFreeSlot(usedFront, tryOrder)
			if !ok {
				continue
			}
			resp, err := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneFront, pos), protocol.ActionIDXianYiMoveYiZi)
			if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
				if u.Zone == protocol.XianYiZoneBench {
					delete(usedBench, u.Pos)
				} else if u.Zone == protocol.XianYiZoneAssist {
					delete(usedAssist, u.Pos)
				}
				usedFront[pos] = true
				changed = true
				return true
			}
		}
		return false
	}

	deployAssist := func(u protocol.XianYiUnit) bool {
		pos, ok := findFreeSlot(usedAssist, assistOrder)
		if !ok {
			return false
		}
		resp, err := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneAssist, pos), protocol.ActionIDXianYiMoveYiZi)
		if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
			if u.Zone == protocol.XianYiZoneBench {
				delete(usedBench, u.Pos)
			} else if u.Zone == protocol.XianYiZoneFront {
				delete(usedFront, u.Pos)
			}
			usedAssist[pos] = true
			changed = true
			return true
		}
		return false
	}

	// 统计当前已占用人口（不含0人口玲珑）与待换上/待撤下队列
	curPop := int8(0)
	withdrawList := make([]protocol.XianYiUnit, 0)
	for _, u := range panel.Units {
		meta := protocol.XianYiChampions[u.YiZiID]
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
			curPop++
			if (u.Zone == protocol.XianYiZoneFront && !wantFront[u.PlayerYiZiID]) ||
				(u.Zone == protocol.XianYiZoneAssist && !wantAssist[u.PlayerYiZiID]) {
				withdrawList = append(withdrawList, u)
			}
		}
	}

	pendingFront := make([]protocol.XianYiUnit, 0)
	for _, u := range front {
		if u.Zone != protocol.XianYiZoneFront {
			pendingFront = append(pendingFront, u)
		}
	}
	pendingAssist := make([]protocol.XianYiUnit, 0)
	for _, u := range assist {
		if u.Zone != protocol.XianYiZoneAssist {
			pendingAssist = append(pendingAssist, u)
		}
	}

	// 0. 若当前有空人口，先把待上阵的备战席目标弈子直接顶上去（顺带腾出备战席空位！）
	for len(pendingFront) > 0 && curPop < panel.PopMax && ctx.Err() == nil {
		if !deployFront(pendingFront[0]) {
			break
		}
		pendingFront = pendingFront[1:]
		curPop++
	}
	for len(pendingAssist) > 0 && curPop < panel.PopMax && ctx.Err() == nil {
		if !deployAssist(pendingAssist[0]) {
			break
		}
		pendingAssist = pendingAssist[1:]
		curPop++
	}

	// 辅助函数：当备战席满 (B9) 导致无法把弱单位撤回换上强单位时，卖掉 1 张最弱非目标备战卡打破死锁！
	soldBenchIDs := make(map[int32]bool)
	freeOneBenchSlot := func() (int8, bool) {
		if pos, ok := findFreeSlot(usedBench, benchOrder); ok {
			return pos, true
		}
		bestIdx := -1
		bestScore := 1 << 30
		for i, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneBench || soldBenchIDs[u.PlayerYiZiID] {
				continue
			}
			if wantFront[u.PlayerYiZiID] || wantAssist[u.PlayerYiZiID] {
				continue
			}
			meta := protocol.XianYiChampions[u.YiZiID]
			if meta.YiZiType == protocol.XianYiTypeLingLong {
				continue
			}
			sc := unitIndividualPower(u) + len(u.Equips)*5000
			if sc < bestScore {
				bestScore = sc
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			return 0, false
		}
		victim := panel.Units[bestIdx]
		sResp, sErr := caller.Call(protocol.BuildXianYiSellYiZiPacket(victim.PlayerYiZiID), protocol.ActionIDXianYiSellYiZi)
		if sErr == nil && sResp != nil && len(sResp.Payload) > 0 && sResp.Payload[0] == protocol.XianYiSuccess {
			soldBenchIDs[victim.PlayerYiZiID] = true
			delete(usedBench, victim.Pos)
			changed = true
			return victim.Pos, true
		}
		return 0, false
	}

	// 1+2. 交替执行「撤下1名旧阵 -> 立刻顶上1名新阵」，全程最多只需 1 个临时备战席空位！
	for _, u := range withdrawList {
		if ctx.Err() != nil {
			break
		}
		pos, ok := freeOneBenchSlot()
		if !ok {
			continue
		}
		resp, err := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneBench, pos), protocol.ActionIDXianYiMoveYiZi)
		if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
			if u.Zone == protocol.XianYiZoneFront {
				delete(usedFront, u.Pos)
			} else {
				delete(usedAssist, u.Pos)
			}
			usedBench[pos] = true
			curPop--
			changed = true
			// 立刻把 1 名待上阵目标弈子顶上去，当场腾回备战席槽位
			if len(pendingFront) > 0 && curPop < panel.PopMax {
				if deployFront(pendingFront[0]) {
					pendingFront = pendingFront[1:]
					curPop++
				}
			} else if len(pendingAssist) > 0 && curPop < panel.PopMax {
				if deployAssist(pendingAssist[0]) {
					pendingAssist = pendingAssist[1:]
					curPop++
				}
			}
		}
	}

	// 3. 补完剩余待上阵主战/辅战弈子
	for _, u := range pendingFront {
		if ctx.Err() != nil {
			break
		}
		deployFront(u)
	}
	for _, u := range pendingAssist {
		if ctx.Err() != nil {
			break
		}
		deployAssist(u)
	}

	// 4. 主战九宫格前后排重整（阶段 2/3，按官方纵向列坐标 前排=1/2/3、中排=4/5/6、后排=7/8/9）：
	//    分两趟执行：先撤离卡在前排 1/2/3 的脆皮绝伤主C (羲和/姜子牙/荆轲/唐僧 -> 7/8/9)，
	//    再把卡在中后排 4..9 的纯坦护卫 (黑无常/圣玄武/夸父) 当回合立刻顶回空闲前排 1/2/3 承伤！
	if panel.NowStage >= 2 && ctx.Err() == nil {
		// Pass 1: 脆皮绝伤输出位 (tp==0) 撤离前排 1/2/3 -> 后排 7/8/9（次选中排 4/5/6）
		for i := range front {
			u := front[i]
			if u.Zone != protocol.XianYiZoneFront || ctx.Err() != nil {
				continue
			}
			meta := protocol.XianYiChampions[u.YiZiID]
			if meta.YiZiType == protocol.XianYiTypeLingLong || tankPriority(meta) != 0 || !isFrontColumnPos(u.Pos) {
				continue
			}
			if pos, ok := findFreeSlot(usedFront, []int8{7, 8, 9, 4, 5, 6}); ok {
				mResp, mErr := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneFront, pos), protocol.ActionIDXianYiMoveYiZi)
				if mErr == nil && mResp != nil && len(mResp.Payload) > 0 && mResp.Payload[0] == protocol.XianYiSuccess {
					delete(usedFront, u.Pos)
					usedFront[pos] = true
					front[i].Pos = pos
					changed = true
				}
			}
		}
		// Pass 2: 纯坦护卫 (tp>=2) 从中/后排 4..9 前顶回空闲前排 1/2/3（前排已满且在后排 7/8/9 时至少前移至中排 4/5/6）
		for i := range front {
			u := front[i]
			if u.Zone != protocol.XianYiZoneFront || ctx.Err() != nil {
				continue
			}
			meta := protocol.XianYiChampions[u.YiZiID]
			if meta.YiZiType == protocol.XianYiTypeLingLong || tankPriority(meta) < 2 || isFrontColumnPos(u.Pos) {
				continue
			}
			candSlots := []int8{1, 2, 3}
			if isBackColumnPos(u.Pos) {
				candSlots = []int8{1, 2, 3, 4, 5, 6}
			}
			if pos, ok := findFreeSlot(usedFront, candSlots); ok {
				mResp, mErr := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneFront, pos), protocol.ActionIDXianYiMoveYiZi)
				if mErr == nil && mResp != nil && len(mResp.Payload) > 0 && mResp.Payload[0] == protocol.XianYiSuccess {
					delete(usedFront, u.Pos)
					usedFront[pos] = true
					front[i].Pos = pos
					changed = true
				}
			}
		}
	}

	// 5. 策略「天元镇位」(#58: 主战1号位 +12% 伤害 +12% 生命) 专属保底：
	//    若已选 #58 且 1 号位空置（如全员中排战士无纯坦时 423 局曾浪费 11/24=45.8%!），
	//    将场上最耐打的一名前/中排主战无损移至 1 号位吃满双 12% 加成！
	if ctx.Err() == nil && !usedFront[1] && hasStrategy(panel, 58) {
		if bestIdx := pickBestPos1Candidate(front); bestIdx >= 0 {
			u := front[bestIdx]
			mResp, mErr := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneFront, 1), protocol.ActionIDXianYiMoveYiZi)
			if mErr == nil && mResp != nil && len(mResp.Payload) > 0 && mResp.Payload[0] == protocol.XianYiSuccess {
				delete(usedFront, u.Pos)
				usedFront[1] = true
				front[bestIdx].Pos = 1
				changed = true
			}
		}
	}

	return changed
}


// unitHasBond 判断弈子自身羁绊或已穿弈徽是否已拥有指定羁绊。
func unitHasBond(u protocol.XianYiUnit, um protocol.XianYiChampionMeta, bondID int32) bool {
	if bondID <= 0 {
		return false
	}
	for _, b := range um.Bonds {
		if b == bondID {
			return true
		}
	}
	for _, worn := range u.Equips {
		if wm, wok := protocol.XianYiEquips[worn.ItemID]; wok && wm.BondID > 0 && wm.BondID == bondID {
			return true
		}
	}
	return false
}

// scoreEmblemHolder 计算某上阵弈子穿戴指定弈徽的适配分：
//   - 非御剑弈徽（强身/神通/御兽/护卫/禁地/龙守/召唤/气修/修者/天将/征服）：优先给 4 费辅战工具人（嫦娥/祝融/伏羲）
//     或副前排，重罚第一主C(-240)、全部 5 费核弹主C(-160)与第一主坦(-90)，确保 5 费主C 3 槽完全留给输出神装；
//   - 若全场仅剩 5 费主C 可穿（无其他无该羁绊空槽位），保留保底分 15 兜底穿戴，绝不烂在背包里。
func scoreEmblemHolder(u protocol.XianYiUnit, um protocol.XianYiChampionMeta, em protocol.XianYiEquipMeta, comp *CompTemplate, mainCarry, mainTank *protocol.XianYiUnit) int {
	sc := 120
	if comp != nil && comp.PrimaryBonds[em.BondID] > 0 {
		sc += comp.PrimaryBonds[em.BondID] * 8
	}
	if em.BondID == 9 { // 御剑弈徽：可给次级绝伤/4费辅战或主C，轻罚主C防抢神装槽
		sc += officialUnitStatPower(um, u.Star) / 10
		if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
			sc -= 40
		} else if u.Zone == protocol.XianYiZoneAssist && um.Cost <= 4 {
			sc += 90
		} else if u.Zone == protocol.XianYiZoneFront && um.LocType == 2 {
			sc += 75
		}
	} else {
		is5CostCarry := um.Cost >= 5 && (u.Zone == protocol.XianYiZoneAssist || um.LocType == 2)
		if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
			sc -= 240
		} else if is5CostCarry {
			sc -= 160
		} else if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
			sc -= 90
		} else if u.Zone == protocol.XianYiZoneAssist && um.Cost <= 4 {
			sc += 165 // 4 费及以下辅战工具人（嫦娥/祝融/伏羲等）是弈徽最佳载体！
		} else if u.Zone == protocol.XianYiZoneFront && um.Cost <= 4 {
			sc += 95 // 副前排（非主坦非5费C）次优
		} else {
			sc += 40
		}
		sc += int(u.Star) * 12
	}
	if sc < 15 {
		sc = 15 // 兜底保证无工具人可接盘时仍能穿出羁绊，不烂在背包
	}
	return sc
}

func manageEquips(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	changed := false

	refreshPanel := func() {
		if mpResp, err := caller.Call(protocol.BuildXianYiMainPanelInfoPacket(), protocol.ActionIDXianYiMainPanelInfo); err == nil && mpResp != nil {
			if mp, pErr := protocol.ParseXianYiMainPanel(mpResp.Payload); pErr == nil {
				*panel = *mp
			}
		}
	}

	// 0.9 零消耗回收备战席低费打工仔身上的装备：直接出售备战席的 1~2 费（或阶段3的 1★ 3费）带装废卡，
	//     自动把成品装无损退回背包并拿回金币，省下宝贵的拆卸器留给场上 4/5 费核心换装（且即使拆卸器=0也能回收）！
	for sellEqTry := 0; sellEqTry < 3 && ctx.Err() == nil; sellEqTry++ {
		victimID := int32(0)
		for _, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneBench || len(u.Equips) == 0 {
				continue
			}
			if len(panel.Bag)+len(u.Equips) > 10 {
				continue
			}
			um, ok := protocol.XianYiChampions[u.YiZiID]
			if !ok || um.YiZiType == protocol.XianYiTypeLingLong {
				continue
			}
			if (panel.NowStage >= 2 && um.Cost <= 2) || (panel.NowStage >= 3 && um.Cost == 3 && u.Star == 1) {
				victimID = u.PlayerYiZiID
				break
			}
		}
		if victimID == 0 {
			break
		}
		sResp, sErr := caller.Call(protocol.BuildXianYiSellYiZiPacket(victimID), protocol.ActionIDXianYiSellYiZi)
		if sErr != nil || sResp == nil || len(sResp.Payload) < 1 || sResp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		changed = true
		refreshPanel()
	}


	teamEquipCount := func(itemID int32) int {
		fam := equipFamilyID(itemID)
		n := 0
		for _, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
				continue
			}
			for _, eq := range u.Equips {
				if equipFamilyID(eq.ItemID) == fam {
					n++
				}
			}
		}
		for _, b := range panel.Bag {
			if equipFamilyID(b.ItemID) == fam {
				n++
			}
		}
		return n
	}
	totalTankEquips := func() int {
		n := 0
		isTankEq := func(id int32) bool {
			return id == 11099 || id == 11114 || id == 11102 || id == 11117 || id == 11101 || id == 11116
		}
		for _, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
				continue
			}
			for _, eq := range u.Equips {
				if isTankEq(eq.ItemID) {
					n++
				}
			}
		}
		for _, b := range panel.Bag {
			if isTankEq(b.ItemID) {
				n++
			}
		}
		return n
	}

	// 1. 拆卸器全局重优换装（892/12 use_dismantle）：
	//    实盘 X 光显示每局普遍结余 8~10 个拆卸器却让 2★5费核弹主C/2★主坦裸奔或错穿光环/纯坦装！
	//    A. 备战席带装弈子；
	//    B. 持有重复团队唯一装（2+件三宝玉如意/玄黄宝塔/紫金铃）或非核心弈徽且手里有重铸器 -> 拆回背包立刻重铸！
	//    C. 主坦(4/5费)未满3装时，拆下非主坦（如后排姜子牙穿八卦仙衣、辅战穿太极符印/混元金斗）身上的纯坦装！
	//    D. 阶段3任一 2★5费核弹主C(帝俊/干将/梦瑶/羲和/姜子牙)未满3装时，拆下低优先级(<=4费或1★)弈子身上的输出神装转移！
	hasFill3Equip := func(u protocol.XianYiUnit) bool {
		for _, we := range u.Equips {
			if we.ItemID == 11105 || we.ItemID == 11120 {
				return true
			}
		}
		return false
	}

	// 1. 拆卸器精准重优换装（892/12 use_dismantle）：
	//    关键防死循环铁律：
	//      1) 严禁拆戴着「七宝妙树(11105/11120)」的弈子（其2/3号槽为系统每回合随机临时装，拆了会无限消耗拆卸器！）；
	//      2) 每回合场上重优（C+D）最多触发 1 次（且 3-1~3-7 至少保留 2 个拆卸器留给 3-8~3-10 决战），绝不把 9 个拆卸器乒乓烧光；
	//      3) 若第一主C(2★5费)被紫金铃/三宝玉如意堵死格子，允许拆一次清槽，再由 Step 3(-260) 将光环转给工具人、输出装给主C！
	maxDisTries := 2
	maxBoardReopts := 1
	if panel.NowStage == 3 && panel.NowRound >= 9 {
		maxDisTries = 4
		maxBoardReopts = 3
	}
	dismantledThisRound := make(map[int32]bool)
	boardReoptCount := 0
	for disTry := 0; disTry < maxDisTries && panel.DismantleNum > 0 && len(panel.Bag) <= 7 && ctx.Err() == nil; disTry++ {
		targetID := int32(0)
		usedBoardReopt := false
		// A. 备战席带装备单位（高费/高星未出售者）
		bestBenchEq := 0
		for _, u := range panel.Units {
			if u.Zone == protocol.XianYiZoneBench && len(u.Equips) > bestBenchEq && !dismantledThisRound[u.PlayerYiZiID] {
				um := protocol.XianYiChampions[u.YiZiID]
				if um.YiZiType != protocol.XianYiTypeLingLong {
					bestBenchEq = len(u.Equips)
					targetID = u.PlayerYiZiID
				}
			}
		}
		// B+C+D. 场上高费主坦 / 2★5费核弹主C 装备拯救与集中（每回合最多 1 次，3-8 前保留 >=2 个拆卸器）
		minKeepDis := int32(2)
		if panel.NowStage == 3 && panel.NowRound >= 8 {
			minKeepDis = 0
		}
		if targetID == 0 && panel.NowStage >= 2 && boardReoptCount < maxBoardReopts && panel.DismantleNum > minKeepDis {
			carry := PickMainCarry(panel.Units, comp)
			tank := PickMainTank(panel.Units)
			tankNeedsGear := tank != nil && len(tank.Equips) < 3 && protocol.XianYiChampions[tank.YiZiID].Cost >= 4

			// 检查 2★5费核弹主C 是否被光环(紫金铃/三宝玉如意)、玄黄宝塔(尤其重复宝塔)或前排坦/受击装堵槽
			if panel.NowStage >= 3 && carry != nil && !hasFill3Equip(*carry) && !dismantledThisRound[carry.PlayerYiZiID] {
				cm := protocol.XianYiChampions[carry.YiZiID]
				if cm.Cost >= 5 && carry.Star >= 2 {
					junkOnCarry := 0
					for _, we := range carry.Equips {
						r := classifyEquip(we.ItemID)
						if r == equipRoleAura || r == equipRoleShield || r == equipRoleTank || (carry.Zone == protocol.XianYiZoneAssist && r == equipRoleFrontOnlyDPS) {
							if hasAltNonCarryRecipient(panel.Units, carry, we.ItemID) {
								junkOnCarry++
							}
						} else if wm, wok := protocol.XianYiEquips[we.ItemID]; wok && wm.TypeID == 4 && wm.BondID != 9 {
							// 仅当场上存在无该羁绊且未满3装的非5费主C工具人可接盘时，才拆主C身上的非御剑弈徽防乒乓！
							for _, alt := range panel.Units {
								if alt.PlayerYiZiID == carry.PlayerYiZiID || len(alt.Equips) >= 3 || (alt.Zone != protocol.XianYiZoneFront && alt.Zone != protocol.XianYiZoneAssist) {
									continue
								}
								am, aok := protocol.XianYiChampions[alt.YiZiID]
								if !aok || am.YiZiType == protocol.XianYiTypeLingLong || (am.Cost >= 5 && (alt.Zone == protocol.XianYiZoneAssist || am.LocType == 2)) {
									continue
								}
								if !unitHasBond(alt, am, wm.BondID) {
									junkOnCarry++
									break
								}
							}
						}
					}
					if junkOnCarry >= 1 && len(carry.Equips) >= 2 {
						targetID = carry.PlayerYiZiID
						usedBoardReopt = true
					}
				}
			}

			if targetID == 0 {
				// 统计阶段 3 是否有未满 3 装（且未戴七宝妙树）的 2★5费核弹主C，并区分「5费辅战(540万三攻+1800暴必)」与「5费主战绝伤(351万三攻)」
				starved2Star5Carry := false
				starved2Star5Assist := false
				xiheNeedsShanHe := false
				xiheID := int32(0)
				for _, u := range panel.Units {
					if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
						continue
					}
					um := protocol.XianYiChampions[u.YiZiID]
					if um.Cost >= 5 && u.Star >= 2 && (u.Zone == protocol.XianYiZoneAssist || um.LocType == 2) && len(u.Equips) < 3 && !hasFill3Equip(u) {
						starved2Star5Carry = true
						if u.Zone == protocol.XianYiZoneAssist {
							starved2Star5Assist = true
						}
					}
					if panel.NowStage >= 3 && u.Zone == protocol.XianYiZoneFront && um.YiZiType == 38 && len(u.Equips) < 3 && !hasFill3Equip(u) {
						hasSH := false
						for _, we := range u.Equips {
							if we.ItemID == 11099 || we.ItemID == 11114 {
								hasSH = true
								break
							}
						}
						if !hasSH {
							xiheNeedsShanHe = true
							xiheID = u.PlayerYiZiID
						}
					}
				}
				carryNeedsGear := (carry != nil && len(carry.Equips) < 3 && !hasFill3Equip(*carry) && protocol.XianYiChampions[carry.YiZiID].Cost >= 4) || (panel.NowStage >= 3 && starved2Star5Carry)

				if tankNeedsGear || carryNeedsGear || xiheNeedsShanHe {
					bestScore := 0
					for _, u := range panel.Units {
						if (u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist) || len(u.Equips) == 0 || dismantledThisRound[u.PlayerYiZiID] {
							continue
						}
						if hasFill3Equip(u) {
							continue // 绝不拆七宝妙树携带者！
						}
						if (carry != nil && u.PlayerYiZiID == carry.PlayerYiZiID) || (tank != nil && u.PlayerYiZiID == tank.PlayerYiZiID) {
							continue
						}
						um := protocol.XianYiChampions[u.YiZiID]
						if um.YiZiType == protocol.XianYiTypeLingLong {
							continue
						}
						is2Star5Carry := um.Cost >= 5 && u.Star >= 2 && (u.Zone == protocol.XianYiZoneAssist || um.LocType == 2)
						if xiheID != 0 && u.PlayerYiZiID == xiheID {
							continue
						}
						hasTankEq := false
						hasShanHe := false
						hasFrontHitOnAssist := false
						dpsCnt := 0
						for _, we := range u.Equips {
							r := classifyEquip(we.ItemID)
							if we.ItemID == 11099 || we.ItemID == 11114 {
								hasShanHe = true
							}
							if r == equipRoleTank || (r == equipRoleShield && um.Cost <= 3) {
								hasTankEq = true
							}
							if u.Zone == protocol.XianYiZoneAssist && (r == equipRoleTank || we.ItemID == 11095 || we.ItemID == 11110) {
								hasFrontHitOnAssist = true
							}
							if r == equipRoleDPS && we.ItemID != 11103 && we.ItemID != 11118 {
								dpsCnt++
							}
						}
						candScore := 0
						if hasFrontHitOnAssist {
							candScore = 100 + len(u.Equips)*10
						} else if xiheNeedsShanHe && hasShanHe && um.Cost <= 4 {
							// 阶段3 羲和缺少山河社稷图时，优先拆下牡丹仙子/圣青龙/圣玄武等<=4费弈子身上的山河社稷图转交给羲和！
							candScore = 96 + len(u.Equips)*10
						} else if tankNeedsGear && hasTankEq && shouldDismantleTankFrom(u, um, tank) {
							// 非纯坦或低星/低费过渡坦（如 1★夸父占满 3 件坦克装而 2★黑无常裸奔）-> 立刻拆给第一主坦！
							candScore = 95 + len(u.Equips)*10
						} else if um.Cost <= 2 && len(u.Equips) >= 1 && (dpsCnt >= 1 || (tankNeedsGear && hasTankEq)) {
							candScore = 85 + len(u.Equips)*10
						} else if panel.NowStage >= 3 && um.Cost == 3 && (dpsCnt >= 1 || (tankNeedsGear && hasTankEq)) {
							candScore = 75 + len(u.Equips)*10
						} else if panel.NowStage >= 3 && starved2Star5Carry && !is2Star5Carry && (dpsCnt >= 2 || (panel.NowRound >= 8 && starved2Star5Assist && dpsCnt >= 1 && um.Cost <= 4)) && (um.Cost <= 4 || u.Star == 1) {
							// 3-1~3-7 需占 >=2 件输出装防乒乓；3-8~3-10 决战若 2★5费辅战核弹(帝俊/干将/梦瑶)未满 3 装，允许从 4 费身上抽调单件输出神装！
							candScore = 65 + dpsCnt*15
						} else if shouldDismantleFrontToAssistDPS(panel, u, starved2Star5Assist, dpsCnt) {
							// D29+ 决战关键：2★5费辅战(帝俊/干将/梦瑶 540万三攻+1800暴必不死)未满装时，从前排(含2★姜子牙/羲和)抽调 2+ 件通用输出装集中给5费辅战核弹；
							// 3-1~3-7 需余 >=3 拆卸器保底，3-8~3-10 决战放开至 >=1，杜绝 3-10 余 2 拆卸器却让姜子牙独吞 3 神装、帝俊仅 1 装！
							candScore = 62 + dpsCnt*12
						}
						if candScore > bestScore {
							bestScore = candScore
							targetID = u.PlayerYiZiID
							usedBoardReopt = true
						}
					}
				}
			}
		}
		if targetID == 0 {
			break
		}
		resp, err := caller.Call(protocol.BuildXianYiUseDismantlePacket(targetID), protocol.ActionIDXianYiUseDismantle)
		if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		dismantledThisRound[targetID] = true
		if usedBoardReopt {
			boardReoptCount++
		}
		changed = true
		refreshPanel()
	}

	// 2. 合成冠冕（仙棋 11123 / 神棋 11124）与核心神装 (892/24 merge_equip)
	for craftTry := 0; craftTry < 6 && ctx.Err() == nil; craftTry++ {
		if len(panel.Bag) < 2 {
			break
		}
		carry := PickMainCarry(panel.Units, comp)
		bestI, bestJ := -1, -1
		bestScore := 0

		for i := 0; i < len(panel.Bag); i++ {
			for j := i + 1; j < len(panel.Bag); j++ {
				a, b := panel.Bag[i], panel.Bag[j]
				crafted, ok := protocol.XianYiFindCraftResult(a.ItemID, b.ItemID)
				if !ok {
					continue
				}
				sc := 0
				if crafted.ID == 11298 || crafted.ID == 11299 || crafted.ID == 11300 {
					sc = 240 // 冠冕(+1人口)最高优先！
				} else if crafted.TypeID == 4 {
					// 严禁拿稀缺仙棋(11123)/神棋(11124)乱合非核心废弈徽（留着等第2颗合+1人口冠冕，或合龙守/御剑/禁地/目标羁绊核心弈徽）！
					isCoreEmblem := (comp != nil && comp.PrimaryBonds[crafted.BondID] > 0) ||
						crafted.BondID == 6 || crafted.BondID == 9 || (crafted.BondID == 7 && (panel.NowStage <= 2 || panel.NowRound <= 6))
					if comp != nil && comp.LockedGoal && comp.PrimaryBonds[crafted.BondID] >= 12 {
						sc = 200
					} else if isCoreEmblem {
						sc = 118
					} else if panel.NowStage >= 3 && panel.NowRound >= 9 {
						sc = 12 // 仅 3-9/3-10 终局凑不出冠冕时才兜底合非核心弈徽吃基础属性
					} else {
						sc = 0 // 保留仙棋/神棋！
					}
				} else if crafted.ID == 11099 && teamEquipCount(11099)+teamEquipCount(11114) < 2 {
					sc = 166 // 前 2 件山河社稷图（主坦+羲和防首领一击秒杀，实盘胜率提升 +72.9%）无条件 T0 最高优先！
				} else if crafted.ID == 11098 && teamEquipCount(11098)+teamEquipCount(11113) == 0 {
					sc = 155 // 第一件玄黄宝塔（全队10%减伤+每回合全队盾）T0神装！
				} else if crafted.ID == 11102 && totalTankEquips() < 2 {
					sc = 148 // 前排缺承伤时八卦仙衣 T0 优先（固伤减免+每回合回20%已损生命）
				} else if crafted.ID == 11096 || crafted.ID == 11093 || crafted.ID == 11107 || crafted.ID == 11097 {
					sc = 138 // 核心斩杀输出装（盘古幡/南明离火剑/崆峒龙印/飞龙宝杖），全力破3-10首领！
					if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) {
						sc += 18
					}
				} else if crafted.ID == 11099 && teamEquipCount(11099)+teamEquipCount(11114) < 3 {
					sc = 132 // 第 3 件山河社稷图给副坦/前排核心依然极强
				} else if crafted.ID == 11104 && teamEquipCount(11104)+teamEquipCount(11119) == 0 {
					sc = 130 // 第一件三宝玉如意（首领易损+8%受击增伤）
				} else if crafted.ID == 11094 {
					sc = 128 // 猎魂枪（进战直接偷敌方最高三攻三防）
				} else if crafted.ID == 11106 {
					sc = 118 // 九霄雷符（绝技叠暴击必杀，不消耗宝贵生命灵材）
				} else if crafted.ID == 11100 && teamEquipCount(11100) == 0 {
					sc = 115 // 第一件紫金铃（敌方虚弱-12%）
				} else if crafted.ID == 11102 {
					sc = 95
				} else if crafted.ID == 11099 {
					sc = 70
				} else if crafted.ID == 11103 {
					// 通天神火柱（生命+暴击）在阶段 1~3-8 严禁提前合成，且绝不重复合第 2 件污染主C槽（除非背包 >=7 溢出）！
					if (teamEquipCount(11103)+teamEquipCount(11118) == 0 && ((panel.NowStage >= 3 && panel.NowRound >= 9) || len(panel.Bag) >= 6)) || len(panel.Bag) >= 7 {
						sc = 24
					}
				} else if crafted.ID == 11105 {
					// 七宝妙树（暴击+暴击）严禁提前消耗 2 件宝贵暴击灵材（可合盘古幡+九霄雷符），仅终局/背包溢满兜底！
					if (panel.NowStage >= 3 && panel.NowRound >= 9) || len(panel.Bag) >= 6 {
						sc = 18
					}
				} else if crafted.ID == 11095 || crafted.ID == 11101 {
					// 混元金斗(三攻+生命) 与 太极符印(三防+气势) 在 3-8 前且背包不满(<5)且血量安全(>30)时暂缓合成，
					// 留生命灵材等山河/八卦、留三防灵材等山河/玄黄宝塔！
					if (panel.NowStage >= 3 && panel.NowRound >= 8) || len(panel.Bag) >= 5 || panel.HP <= 30 {
						sc = 38
					}
				} else if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) {
					sc = 105
				} else if (panel.NowStage >= 3 && panel.NowRound >= 8) || len(panel.Bag) >= 5 {
					sc = 22
				}
				// 严禁优先重复合成团队唯一装（三宝玉如意/紫金铃/玄黄宝塔）；仅 3-9/3-10 决战或背包满溢(>=6)兜底！
				if isTeamUniqueEquip(crafted.ID) && teamEquipCount(crafted.ID) > 0 {
					sc -= 180
					if sc <= 0 && ((panel.NowStage >= 3 && panel.NowRound >= 9) || len(panel.Bag) >= 6) {
						sc = 6
					}
				}
				if sc > bestScore {
					bestScore = sc
					bestI, bestJ = i, j
				}
			}
		}
		if bestI < 0 {
			break
		}
		resp, err := caller.Call(protocol.BuildXianYiMergeEquipPacket(panel.Bag[bestI].PlayerEquipID, panel.Bag[bestJ].PlayerEquipID), protocol.ActionIDXianYiMergeEquip)
		if err != nil || resp == nil || len(resp.Payload) < 1 {
			break
		}
		if resp.Payload[0] != protocol.XianYiSuccess {
			slog.Debug("仙弈道争合成装备返回非成功", "e1", panel.Bag[bestI].PlayerEquipID, "i1", panel.Bag[bestI].ItemID, "e2", panel.Bag[bestJ].PlayerEquipID, "i2", panel.Bag[bestJ].ItemID, "code", resp.Payload[0], "reason", protocol.XianYiResultName(resp.Payload[0]))
			break
		}
		changed = true
		refreshPanel()
	}

	// 3. 分定位穿戴成品装备（封装为闭包以便 Step 4 重铸产生错位装后同回合立刻拆卸重穿，彻底杜绝主C错穿坦克装！）
	failedPairs := make(map[[2]int32]bool)
	failedEquips := make(map[int32]bool)
	shentongFails := make(map[int32]int)
	wearBagEquips := func() {
		for eqTry := 0; eqTry < 24 && ctx.Err() == nil; eqTry++ {
		pickedBag := -1
		pickedUnitID := int32(0)

		deployed := make([]protocol.XianYiUnit, 0, len(panel.Units))
		for _, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
				continue
			}
			m := protocol.XianYiChampions[u.YiZiID]
			if m.YiZiType == protocol.XianYiTypeLingLong || len(u.Equips) >= 3 {
				continue
			}
			deployed = append(deployed, u)
		}
		if len(deployed) == 0 || len(panel.Bag) == 0 {
			break
		}
		mainCarry := PickMainCarry(panel.Units, comp)
		mainTank := PickMainTank(panel.Units)

		bestScore := 0
		fallbackBag := -1
		fallbackUnitID := int32(0)
		fallbackScore := -1 << 30
		// 仅在 3-9/3-10 决战、3-8 仅剩单件落单灵材或一击必死生死线(HP<=20)才穿裸灵材，避免中期阻断合成！
		bagMatCnt := 0
		for _, b := range panel.Bag {
			if bem, bok := protocol.XianYiEquips[b.ItemID]; bok && bem.TypeID == 1 {
				bagMatCnt++
			}
		}
		survivalMode := (panel.NowStage == 3 && panel.NowRound >= 9) || (panel.NowStage == 3 && panel.NowRound == 8 && bagMatCnt == 1) || panel.HP <= 20
		for bi, bagIt := range panel.Bag {
			if failedEquips[bagIt.PlayerEquipID] {
				continue
			}
			em, ok := protocol.XianYiEquips[bagIt.ItemID]
			if !ok {
				continue
			}
			// 正常回合灵材(1)留待合成；3-8~3-10 决战或残血(HP<=40)时将无法合成的残件直接穿给主C/主坦补属性！
			if em.TypeID == 1 && !survivalMode {
				continue
			}
			if em.TypeID < 1 || em.TypeID > 5 {
				continue // 仙神棋(7)留待合成；冠冕(6)在背包即生效人口+1
			}
			role := classifyEquip(em.ID)
			for _, u := range deployed {
				if failedPairs[[2]int32{u.PlayerYiZiID, bagIt.PlayerEquipID}] {
					continue
				}
				// 七宝妙树占 3 槽，只能给当前 0 装备单位！
				if role == equipRoleFill3 && len(u.Equips) > 0 {
					continue
				}
				// 单体唯一效果（含同系列金炼+基础，如金炼·紫金铃+紫金铃）绝不给同一弈子重复穿戴！
				if isSelfUniqueEquip(em.ID) {
					dup := false
					emFam := equipFamilyID(em.ID)
					for _, worn := range u.Equips {
						if worn.ItemID == em.ID || equipFamilyID(worn.ItemID) == emFam {
							dup = true
							break
						}
					}
					if dup {
						continue
					}
				}

				um := protocol.XianYiChampions[u.YiZiID]
				sc := officialUnitStatPower(um, u.Star) / 8

				if em.TypeID == 4 { // 弈徽：必须给本身及已穿装备均无该羁绊的弈子；除御剑弈徽外严禁占 5 费核弹主C输出槽！
					if unitHasBond(u, um, em.BondID) {
						continue
					}
					sc = scoreEmblemHolder(u, um, em, comp, mainCarry, mainTank)
				} else {
					if em.TypeID == 3 { // 金炼法宝极高权重
						sc += 120
					} else {
						sc += 50
					}
					switch role {
					case equipRoleTank:
						// 纯受击承伤装（山河社稷图/八卦仙衣/太极符印）：严格限定前排主战，绝不给不受击的辅战！
						// 山河社稷图单次锁血 <=30%：第 1 件给主坦，第 2 件强优先给 5 费核心羲和(38)保活持续开大与维持龙守！
						isShanHe := em.ID == 11099 || em.ID == 11114
						if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
							sc += 200
						} else if isShanHe && u.Zone == protocol.XianYiZoneFront && um.YiZiType == 38 {
							sc += 185
						} else if u.Zone == protocol.XianYiZoneFront {
							sc += 80 + tankPriority(um)*35
						} else {
							sc -= 180
						}
						if isShanHe {
							for _, worn := range u.Equips {
								if worn.ItemID == 11099 || worn.ItemID == 11114 {
									sc -= 140 // 严禁同一弈子重复叠 2 件山河社稷图，第 2 件强制让给羲和/副坦！
									break
								}
							}
						}
					case equipRoleShield:
						// 玄黄宝塔：团队唯一光环装 -> 首件优先主坦/副坦/4费工具人，绝不抢 5 费核弹主C 输出槽；重复第 2 件交低优工具人等待重铸！
						dupShield := teamEquipCount(em.ID) >= 2
						sc += scoreShieldEquipHolder(u, um, mainTank, mainCarry, dupShield)
						if !dupShield && isRecommendedEquip(u.YiZiID, em.ID) {
							sc += 45
						}
					case equipRoleFrontOnlyDPS:
						// 精确拆分混元金斗(受击叠伤)与崆峒龙印(回气势连击)：
						//   - 混元金斗必须给站在前排承伤的护卫/战士(黑无常/圣玄武/夸父/盘古/圣青龙)，严禁 3 件全堆在后排 7/8/9 的羲和身上！
						//   - 崆峒龙印强绑定前排绝伤主C(羲和/姜子牙/轩辕黄帝/唐僧/荆轲)触发绝技连击！
						isHunYuan := em.ID == 11095 || em.ID == 11110
						if u.Zone == protocol.XianYiZoneFront {
							if isHunYuan {
								if um.LocType == 3 {
									sc += 175
								} else if um.LocType == 1 {
									sc += 160
								} else {
									sc += 25 // 后排绝伤很少受击，大幅降权
								}
								// 防同一弈子堆 2~3 件混元金斗
								for _, worn := range u.Equips {
									if worn.ItemID == 11095 || worn.ItemID == 11110 {
										sc -= 95
									}
								}
							} else {
								if um.LocType == 2 {
									sc += 185
								} else if um.LocType == 1 {
									sc += 135
								} else {
									sc += 40
								}
							}
						} else {
							sc -= 140
						}
						if isRecommendedEquip(u.YiZiID, em.ID) {
							sc += 65
						}
					case equipRoleDPS:
						// 通用输出核弹装（南明离火剑/猎魂枪/盘古幡/飞龙宝杖/九霄雷符）：
						// 优先堆给第一主C（2星5费辅战帝俊/干将/梦瑶540万三攻+1800暴击 > 5费前排羲和/姜子牙 > 4费辅战/前排绝伤）！
						// 但低效兜底装通天神火柱(11103/11118)严禁抢占第一主C或5费辅战核心槽，交由副核/4费穿戴！
						if em.ID == 11103 || em.ID == 11118 {
							if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
								sc -= 140
							} else if u.Zone == protocol.XianYiZoneAssist && um.Cost >= 5 {
								sc -= 80
							} else if um.LocType == 3 {
								sc -= 30
							} else {
								sc += 55
							}
						} else if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
							sc += 210
						} else if u.Zone == protocol.XianYiZoneAssist && um.Cost >= 5 {
							sc += 165
						} else if (u.Zone == protocol.XianYiZoneFront && um.LocType == 2) || (u.Zone == protocol.XianYiZoneAssist && um.Cost == 4) {
							sc += 130
						} else if u.Zone == protocol.XianYiZoneFront && um.LocType == 1 {
							sc += 85
						} else if um.LocType == 3 {
							sc -= 60
						}
						if isRecommendedEquip(u.YiZiID, em.ID) {
							sc += 65
						}
					case equipRoleAura:
						// 紫金铃/三宝玉如意：强绑定 4 费辅战工具人（伏羲/祝融/嫦娥），重罚第一主C(-260)与全部 5 费核弹输出(帝俊/干将/梦瑶/羲和/姜子牙 -160)！
						if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
							sc -= 260
						} else if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
							sc -= 140
						} else if um.Cost >= 5 && (u.Zone == protocol.XianYiZoneAssist || um.LocType == 2) {
							sc -= 160
						} else if u.Zone == protocol.XianYiZoneAssist {
							sc += 165
						} else {
							sc += 45
						}
					case equipRoleFill3:
						// 七宝妙树占满全部 3 格随机装：严禁锁死第一主C、主坦及全部 5 费核弹(羲和/帝俊/黑无常/姜子牙/干将/梦瑶)，优先给 0 装备 4 费工具人/副坦！
						if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
							sc -= 280
						} else if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
							sc -= 240
						} else if um.Cost >= 5 {
							sc -= 180
						} else {
							sc += 120
						}
					case equipRoleShentong:
						// 神通专项定向穿戴（虎啸/灵刃/祈愿/根性/见切/本气）：排在核心 T0 成品装之后执行，避免未解锁神通抢占第 1 顺位！
						sc -= 40
						switch em.ID {
						case 11140: // 虎啸神通：出场召唤自身全属性幻象 -> 最高优先给 2★羲和(38)/黑无常(40) 复制 5 费双神！
							if u.Zone == protocol.XianYiZoneFront {
								if um.YiZiType == 38 || um.YiZiType == 40 {
									sc += 240
								} else if um.Cost >= 5 {
									sc += 170
								} else {
									sc += 110
								}
							} else {
								sc -= 100
							}
						case 11139: // 灵刃神通：阵亡召唤绝对防御镜像放战法 2 回合 -> 优先羲和/姜子牙等 5 费主战
							if u.Zone == protocol.XianYiZoneFront {
								if um.YiZiType == 38 || um.YiZiType == 37 {
									sc += 220
								} else if um.Cost >= 4 {
									sc += 150
								} else {
									sc += 90
								}
							} else {
								sc -= 90
							}
						case 11138: // 根性神通：每受击2次减伤+叠闪避格挡 -> 强绑主坦/前排
							if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
								sc += 210
							} else if u.Zone == protocol.XianYiZoneFront {
								sc += 120 + tankPriority(um)*30
							} else {
								sc -= 140
							}
						case 11137: // 祈愿神通：绝技后为下一顺位加绝对防御护盾+全属性 -> 优先高频绝技前排
							if u.Zone == protocol.XianYiZoneFront {
								if um.YiZiType == 38 || um.YiZiType == 36 || um.YiZiType == 37 || um.YiZiType == 30 {
									sc += 195
								} else {
									sc += 110
								}
							} else {
								sc += 60
							}
						case 11135: // 见切神通：普攻破防+连击 -> 优先强身者前排(姜子牙/圣青龙/盘古)
							if u.Zone == protocol.XianYiZoneFront && unitHasBond(u, um, 10) {
								sc += 190
							} else if u.Zone == protocol.XianYiZoneFront {
								sc += 120
							}
						default: // 11136 本气神通
							if u.Zone == protocol.XianYiZoneFront && um.LocType == 2 {
								sc += 150
							} else if u.Zone == protocol.XianYiZoneFront {
								sc += 95
							}
						}
						// 神通者羁绊携带神通时全属性加成翻倍(+10%/+16%/+30%)
						if unitHasBond(u, um, 4) {
							sc += 65
						}
					default:
						if isRecommendedEquip(u.YiZiID, em.ID) {
							sc += 70
						}
					}
				}

				if sc > bestScore {
					bestScore = sc
					pickedBag = bi
					pickedUnitID = u.PlayerYiZiID
				}
				// 3-9/3-10 决战兜底：若理想穿戴对象已满 3 装导致所有候选 <=0，记录最高分空槽位，杜绝成品装烂在背包！
				if panel.NowStage >= 3 && panel.NowRound >= 9 && em.TypeID >= 2 && em.TypeID <= 4 && sc > fallbackScore {
					fallbackScore = sc
					fallbackBag = bi
					fallbackUnitID = u.PlayerYiZiID
				}
			}
		}

		if pickedBag < 0 && fallbackBag >= 0 {
			pickedBag = fallbackBag
			pickedUnitID = fallbackUnitID
		}
		if pickedBag < 0 || pickedUnitID <= 0 {
			break
		}
		eid := panel.Bag[pickedBag].PlayerEquipID
		itemID := panel.Bag[pickedBag].ItemID
		resp, err := caller.Call(protocol.BuildXianYiEquipItemPacket(pickedUnitID, eid), protocol.ActionIDXianYiEquipItem)
		if err != nil || resp == nil || len(resp.Payload) < 1 {
			if ctx.Err() != nil || caller.AbortErr() != nil {
				break
			}
			slog.Warn("仙弈道争穿戴装备无回包，跳过该装备继续穿戴其余装备", "unit_id", pickedUnitID, "equip_id", eid, "item_id", itemID, "err", err)
			failedEquips[eid] = true
			continue
		}
		if resp.Payload[0] != protocol.XianYiSuccess {
			slog.Warn("仙弈道争穿戴装备返回非成功", "unit_id", pickedUnitID, "equip_id", eid, "item_id", itemID, "code", resp.Payload[0], "reason", protocol.XianYiResultName(resp.Payload[0]))
			failedPairs[[2]int32{pickedUnitID, eid}] = true
			if em, ok := protocol.XianYiEquips[itemID]; ok && em.TypeID == 5 {
				shentongFails[eid]++
				if shentongFails[eid] >= 2 {
					failedEquips[eid] = true // 未解锁或不可穿戴神通在 2 个单位失败后立即跳过，不阻塞其余成品装！
				}
			}
			continue
		}
		changed = true
		refreshPanel()
		}
	}
	wearBagEquips()

	// 4. 重铸器利用（892/11 use_reforge [Int player_yizi_id] —— 官方 SWF 实证入参为弈子 ID，对弈子身上全部装备生效！）：
	//   安全原则：仅对「身上不含任何金炼装 / T0 核弹主坦装 / 核心羁绊弈徽」的弈子使用重铸器，
	//   把非核心弈徽、重复团队唯一光环装或单件非 T0 弱基础装（如七宝妙树/太极符印/飞龙/紫金铃）重铸成更强神装，
	//   同时自动完成指南第 3 章「累计使用 3 次重铸器 (#13)」解锁第 4 章永久秘籍点 (item 11301 -> N11/N14/N15 每回合+2血)！
	hasStrat46 := false
	for _, sid := range panel.StrategyIDs {
		if sid == 46 {
			hasStrat46 = true
			break
		}
	}
	isProtectedEquip := func(itemID int32) bool {
		em, ok := protocol.XianYiEquips[itemID]
		if !ok {
			return true
		}
		if em.TypeID == 3 || em.TypeID == 5 || em.TypeID == 6 {
			return true // 保护所有金炼法宝、神通与冠冕
		}
		if em.TypeID == 4 && comp != nil && comp.PrimaryBonds[em.BondID] > 0 {
			return true // 保护核心羁绊弈徽
		}
		if em.TypeID == 1 && !hasStrat46 {
			return true // 无淬器造宝时不重铸裸灵材
		}
		switch itemID {
		case 11093, 11094, 11096, 11098, 11099, 11102, 11106: // 南明/猎魂/盘古幡/玄黄宝塔(仅保护第1件)/山河/八卦/九霄雷符 (不保护慢热神火柱，允许免费重铸)
			if isTeamUniqueEquip(itemID) && teamEquipCount(itemID) >= 2 {
				return false
			}
			return true
		}
		return false
	}
	for refTry := 0; refTry < 2 && panel.ReforgeNum > 0 && panel.NowStage >= 2 && ctx.Err() == nil; refTry++ {
		targetUnitID := int32(0)
		bestScore := 0
		for _, u := range panel.Units {
			if len(u.Equips) == 0 {
				continue
			}
			meta, ok := protocol.XianYiChampions[u.YiZiID]
			if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
				continue
			}
			hasProtected := false
			wantScore := 0
			for _, eq := range u.Equips {
				if isProtectedEquip(eq.ItemID) {
					hasProtected = true
					break
				}
				em := protocol.XianYiEquips[eq.ItemID]
				switch {
				case hasStrat46 && em.TypeID == 1:
					wantScore += 90
				case em.TypeID == 4 && (comp == nil || comp.PrimaryBonds[em.BondID] == 0):
					wantScore += 80
				case isTeamUniqueEquip(em.ID) && teamEquipCount(em.ID) >= 2:
					wantScore += 75
				case em.TypeID == 2 && len(u.Equips) == 1:
					wantScore += 45 // 单件非 T0 基础装安全重铸博 T0
				}
			}
			if !hasProtected && wantScore > bestScore {
				bestScore = wantScore
				targetUnitID = u.PlayerYiZiID
			}
		}
		if targetUnitID == 0 {
			break
		}
		rResp, rErr := caller.Call(protocol.BuildXianYiUseReforgePacket(targetUnitID), protocol.ActionIDXianYiUseReforge)
		if rErr != nil || rResp == nil || len(rResp.Payload) < 1 || rResp.Payload[0] != protocol.XianYiSuccess {
			code := byte(255)
			if rResp != nil && len(rResp.Payload) > 0 {
				code = rResp.Payload[0]
			}
			slog.Info("仙弈道争重铸装备返回非成功", "unit_id", targetUnitID, "code", code, "reason", protocol.XianYiResultName(code))
			break
		}
		slog.Info("仙弈道争重铸装备成功", "unit_id", targetUnitID, "stage", panel.NowStage, "round", panel.NowRound)
		changed = true
		refreshPanel()
		// 重铸闭环校验：若重铸把辅战/主C的装备变成了前排坦克装或光环装，且有拆卸器，同回合立刻拆下重穿（根绝 2★帝俊穿山河图）！
		if panel.DismantleNum > 0 && len(panel.Bag) <= 7 {
			carryAfter := PickMainCarry(panel.Units, comp)
			needFix := false
			for _, u := range panel.Units {
				if u.PlayerYiZiID != targetUnitID || hasFill3Equip(u) {
					continue
				}
				for _, eq := range u.Equips {
					r := classifyEquip(eq.ItemID)
					if u.Zone == protocol.XianYiZoneAssist && (r == equipRoleTank || r == equipRoleFrontOnlyDPS) {
						needFix = true
						break
					}
					if carryAfter != nil && u.PlayerYiZiID == carryAfter.PlayerYiZiID && (r == equipRoleAura || r == equipRoleTank || r == equipRoleShield) && hasAltNonCarryRecipient(panel.Units, carryAfter, eq.ItemID) {
						needFix = true
						break
					}
				}
			}
			if needFix {
				if dResp, dErr := caller.Call(protocol.BuildXianYiUseDismantlePacket(targetUnitID), protocol.ActionIDXianYiUseDismantle); dErr == nil && dResp != nil && len(dResp.Payload) > 0 && dResp.Payload[0] == protocol.XianYiSuccess {
					refreshPanel()
					wearBagEquips()
				}
			}
		}
	}

	return changed
}

func countWornEquips(units []protocol.XianYiUnit) int {
	n := 0
	for _, u := range units {
		n += len(u.Equips)
	}
	return n
}

func formatBoardTelemetry(units []protocol.XianYiUnit) string {
	front, assist, bench, hi45, star2p, wornBoard, wornBench := 0, 0, 0, 0, 0, 0, 0
	for _, u := range units {
		m := protocol.XianYiChampions[u.YiZiID]
		if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
			if u.Zone == protocol.XianYiZoneFront {
				front++
			} else {
				assist++
			}
			if m.Cost >= 4 {
				hi45++
			}
			if u.Star >= 2 {
				star2p++
			}
			wornBoard += len(u.Equips)
		} else {
			bench++
			wornBench += len(u.Equips)
		}
	}
	return fmt.Sprintf("F%d/A%d/B%d hi45=%d 2s=%d eq=%d/%d", front, assist, bench, hi45, star2p, wornBoard, wornBench)
}

// formatBoardXRay 输出高可读单行棋盘 X 光快照（主战/辅战弈子+星级+站位+所穿装备+激活羁绊+背包/拆重计数），
// 用于 3-10 决战与战败复盘精准定位阵容与装备瓶颈。
func formatBoardXRay(panel *protocol.XianYiMainPanel) string {
	if panel == nil {
		return ""
	}
	shortEq := func(id int32) string {
		if em, ok := protocol.XianYiEquips[id]; ok {
			s := strings.TrimPrefix(em.Name, "仙弈·")
			return s
		}
		return fmt.Sprintf("%d", id)
	}
	fmtUnit := func(u protocol.XianYiUnit, withPos bool) string {
		nm := fmt.Sprintf("%d", u.YiZiID)
		if m, ok := protocol.XianYiChampions[u.YiZiID]; ok {
			nm = m.Name
			if len(nm) > 0 {
				nm = strings.TrimPrefix(nm, fmt.Sprintf("%d星", u.Star))
			}
		}
		eqs := make([]string, 0, len(u.Equips))
		for _, e := range u.Equips {
			eqs = append(eqs, shortEq(e.ItemID))
		}
		posStr := ""
		if withPos {
			posStr = fmt.Sprintf("@%d", u.Pos)
		}
		if len(eqs) > 0 {
			return fmt.Sprintf("%d★%s%s(%s)", u.Star, nm, posStr, strings.Join(eqs, ","))
		}
		return fmt.Sprintf("%d★%s%s", u.Star, nm, posStr)
	}
	var frontU, assistU []protocol.XianYiUnit
	for _, u := range panel.Units {
		if u.Zone == protocol.XianYiZoneFront {
			frontU = append(frontU, u)
		} else if u.Zone == protocol.XianYiZoneAssist {
			assistU = append(assistU, u)
		}
	}
	sort.Slice(frontU, func(i, j int) bool { return frontU[i].Pos < frontU[j].Pos })
	sort.Slice(assistU, func(i, j int) bool { return assistU[i].Pos < assistU[j].Pos })

	fStrs := make([]string, 0, len(frontU))
	for _, u := range frontU {
		fStrs = append(fStrs, fmtUnit(u, true))
	}
	aStrs := make([]string, 0, len(assistU))
	for _, u := range assistU {
		aStrs = append(aStrs, fmtUnit(u, false))
	}

	// 计算已激活羁绊
	bondTypes := make(map[int32]map[int32]bool)
	emblemCounts := make(map[int32]int)
	for _, u := range append(frontU, assistU...) {
		if m, ok := protocol.XianYiChampions[u.YiZiID]; ok && m.YiZiType != protocol.XianYiTypeLingLong {
			for _, bid := range m.Bonds {
				if bondTypes[bid] == nil {
					bondTypes[bid] = make(map[int32]bool)
				}
				bondTypes[bid][m.YiZiType] = true
			}
		}
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.TypeID == 4 && em.BondID > 0 {
				emblemCounts[em.BondID]++
			}
		}
	}
	type bPair struct {
		name string
		cnt  int
	}
	bPairs := make([]bPair, 0)
	for bid, bm := range protocol.XianYiBonds {
		cnt := len(bondTypes[bid]) + emblemCounts[bid]
		if cnt > 0 && len(bm.Thresholds) > 0 && cnt >= int(bm.Thresholds[0]) {
			bPairs = append(bPairs, bPair{name: bm.Name, cnt: cnt})
		}
	}
	sort.Slice(bPairs, func(i, j int) bool {
		if bPairs[i].cnt != bPairs[j].cnt {
			return bPairs[i].cnt > bPairs[j].cnt
		}
		return bPairs[i].name < bPairs[j].name
	})
	bStrs := make([]string, 0, len(bPairs))
	for _, bp := range bPairs {
		bStrs = append(bStrs, fmt.Sprintf("%s:%d", bp.name, bp.cnt))
	}

	bagStrs := make([]string, 0, len(panel.Bag))
	for _, b := range panel.Bag {
		bagStrs = append(bagStrs, shortEq(b.ItemID))
	}
	return fmt.Sprintf("F=[%s] A=[%s] B=[%s] bag=[%s] dis=%d ref=%d",
		strings.Join(fStrs, " "),
		strings.Join(aStrs, " "),
		strings.Join(bStrs, ","),
		strings.Join(bagStrs, ","),
		panel.DismantleNum,
		panel.ReforgeNum,
	)
}

// shouldHoldLv9GoldForLv10 判断阶段 3 的 9 级稳血阵容是否应停付费 D 牌攒钱直冲 10 级。
// Branch C (!CanBeat) 要求实盘连胜 >=2 才停 D，Branch D (CanBeat) 仅要求未刚输；
// 绿灯经济局放宽至 HP>=46 + 4个2★高费，高难副本 (diffID>=38) 稳血连胜局放宽至 HP>=52 + 4个2★高费提前蓄水冲 10，
// 输掉任意 1 波或 HP<46 立刻撤回 9 级 D 牌保命，严防暴毙！
// shouldDismantleTankFrom 判断当第一主坦缺少承伤装时，是否应从另一名带坦装的弈子 u 上拆卸转移：
//   - 辅战位或非护卫 (LocType != 3) 错穿纯坦装：一律拆给主坦；
//   - 若第一主坦已是 2★ 5费核坦（如 2★黑无常），允许从低费或 1★ 过渡坦（如 1★夸父/2★金吒）回收坦克装；
//   - 若第一主坦已是 2★ 4费护卫，允许从同费/更低费的 1★ 坦回收。
func shouldDismantleTankFrom(u protocol.XianYiUnit, um protocol.XianYiChampionMeta, mainTank *protocol.XianYiUnit) bool {
	if mainTank == nil || u.PlayerYiZiID == mainTank.PlayerYiZiID {
		return false
	}
	if u.Zone == protocol.XianYiZoneAssist || um.LocType != 3 {
		return true
	}
	tm, ok := protocol.XianYiChampions[mainTank.YiZiID]
	if !ok {
		return false
	}
	if tm.Cost >= 5 && mainTank.Star >= 2 && (um.Cost < tm.Cost || u.Star < mainTank.Star) {
		return true
	}
	return mainTank.Star >= 2 && u.Star == 1 && um.Cost <= tm.Cost
}

// frontSlotOrderForTankPriority 按官方客户端真实九宫格纵向三列坐标返回优先落位顺序：
//   前排最右列 (1,2,3, x=905) -> 专职护卫主坦 (tp>=2)，1号位兼吃天元镇位；
//   中排中间列 (4,5,6, x=805) -> 半肉普攻战士 (tp==1)；
//   后排最左列 (7,8,9, x=705) -> 脆皮绝伤主C (tp==0)。
func frontSlotOrderForTankPriority(tp int) []int8 {
	switch {
	case tp >= 2:
		return []int8{1, 2, 3, 4, 5, 6, 7, 8, 9}
	case tp == 1:
		return []int8{4, 5, 6, 1, 2, 3, 7, 8, 9}
	default:
		return []int8{7, 8, 9, 4, 5, 6, 1, 2, 3}
	}
}

func isFrontColumnPos(pos int8) bool { return pos >= 1 && pos <= 3 }

func hasStrategy(panel *protocol.XianYiMainPanel, strategyID int32) bool {
	if panel == nil {
		return false
	}
	for _, sid := range panel.StrategyIDs {
		if sid == strategyID {
			return true
		}
	}
	return false
}

// pickBestPos1Candidate 为「天元镇位 (#58)」从主战区挑选最适合补位 1 号位的弈子：
// 优先纯坦 (tp>=2) > 中排战士 (tp==1) > 后排核 (仅无前/中排时)，同档按星级 > 费用排序，绝不选玲珑(51)。
func pickBestPos1Candidate(front []protocol.XianYiUnit) int {
	bestIdx := -1
	bestScore := -1
	for i, u := range front {
		if u.Zone != protocol.XianYiZoneFront || u.Pos == 1 || u.Pos == 51 {
			continue
		}
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		sc := tankPriority(meta)*1000 + int(u.Star)*100 + int(meta.Cost)*10
		if sc > bestScore {
			bestScore = sc
			bestIdx = i
		}
	}
	return bestIdx
}
func isBackColumnPos(pos int8) bool  { return pos >= 7 && pos <= 9 }

// lv9CrossReserveAt210 返回 2-10 首领前在 8 级跨 9 级时需保留的搜牌余钱缓冲（shopFloor / PlanFast9 / PlanStabilizeLv8 统一口径）：
//   - 含九转赐金(64)/九转加冠(89)：返回 0（升 9 立返 40 金或白嫖冠冕，无脑直接跨 9）；
//   - 高难 D38+ 且血量健康 (>=76)：至少留 14 金再在 2-10 跨 9；
//   - 高难 D34~37 且血量健康 (>=78)：至少留 12 金再在 2-10 跨 9（消除 3-1 穷鬼 9 级 <=14g 仅 44.4% 胜率陷阱）；
//   - 其余（低血需 2-10 抢 9 保命 / 低难 D1~33）：返回 0 直接跨 9。
func lv9CrossReserveAt210(panel *protocol.XianYiMainPanel, econ EconProfile, diffID int32, hasLv9Windfall bool) int32 {
	if panel == nil || hasLv9Windfall || panel.NowStage != 2 || panel.NowRound != 10 {
		return 0
	}
	effCap := econ.InterestCapGold
	if effCap > 50 {
		effCap = 50
	}
	if diffID >= 38 && panel.HP >= 76 {
		return minInt32(14, effCap)
	}
	if diffID >= 34 && panel.HP >= 78 {
		return minInt32(12, effCap)
	}
	return 0
}

func shouldHoldLv9GoldForLv10(panel *protocol.XianYiMainPanel, econ EconProfile, hp HorizonPlan, bq BoardQuality, diffID int32, justLost bool, requireWinStreak bool) bool {
	if panel == nil || panel.GameLevel != 9 || hp.TargetLevel < 10 || panel.NowStage < 3 || panel.NowRound > 7 || justLost {
		return false
	}
	if requireWinStreak && panel.WinStreak < 2 {
		return false
	}
	// 消除 9 级/冠冕满编高费(9~11人口)被 Deployed1StarHi<=2 误杀的结构性 BUG：
	// 已有 6+ 个 2★ 高费且 HP>=46 时场上主力已彻底成型，不论余槽/冠冕带了多少 1★ 5费一律蓄水冲 10！
	if panel.HP >= 46 && bq.Deployed2StarHi >= 6 {
		return true
	}
	if (panel.HP >= 50 && bq.Deployed2StarHi >= 5 && bq.Deployed1StarHi <= 4) ||
		(panel.HP >= 62 && bq.Deployed2StarHi >= 4 && bq.Deployed1StarHi <= 3) {
		return true
	}
	if diffID >= 38 && panel.HP >= 52 && bq.Deployed2StarHi >= 4 && bq.Deployed1StarHi <= 3 {
		return true
	}
	return HasLv10EconGreenLight(panel, econ) && panel.HP >= 46 && bq.Deployed2StarHi >= 4 && bq.Deployed1StarHi <= 3
}

// shouldLv10SlowRollAboveCap 判断 10 级在 3-4~3-7 是否应「守住 50 金满息慢 D」积蓄 3-8 核弹弹药：
//   - 仅在健康连胜 (!justLost, HP>=48, 5+个2★高费) 且有满息机制 (capGold>=50) 时触发；
//   - 兼容 10~12 人口全高费/冠冕阵容：6+个2★高费不受 1★ 数量限制，5个2★允许 <=4 个 1★ 高费；
//   - 若已触发 SingleLock (>=6 张) 且「手头现金 + 备战席可变现 >= 80% 必成预算 Lv10FiveCostRollBudget(k)」，
//     立刻返回 false 解除 50 金锁，当回合全仓梭哈直接锁定三星五费！
//   - 若刚输掉任意一波或 HP<48，立刻返回 false 破息 D 牌防暴毙！
func shouldLv10SlowRollAboveCap(panel *protocol.XianYiMainPanel, econ EconProfile, bq BoardQuality, justLost bool, requireWinStreak bool) (int32, bool) {
	if panel == nil || panel.GameLevel < 10 || panel.NowStage != 3 || panel.NowRound > 7 || justLost {
		return 0, false
	}
	if econ.InterestCapGold < 50 || panel.HP < 48 || bq.Deployed2StarHi < 5 || (bq.Deployed2StarHi < 6 && bq.Deployed1StarHi > 4) {
		return 0, false
	}
	if requireWinStreak && panel.WinStreak < 2 {
		return 0, false
	}
	chase := AnalyzeLv10FiveCostChase(panel)
	if chase.SingleLock {
		k := 9 - chase.LeadCopies
		ammo := panel.Coin + EstimateBenchLiquidationGold(panel, chase.LeadType)
		if ammo >= Lv10FiveCostRollBudget(k) {
			return 0, false // 已有 >=80% 成功率弹药，立刻破息全仓终结比赛！
		}
	}
	slowFloor := int32(50)
	if econ.InterestCapGold < slowFloor {
		slowFloor = econ.InterestCapGold
	}
	return slowFloor, true
}


// scoreShieldEquipHolder 为玄黄宝塔 (11098/11113，团队唯一) 计算穿戴优先级：
//   - 首件：主坦 (+225) > 其他护卫副坦 (+160) > 战士 (+105) > 4费辅战工具人 (+95)，严禁挤占第一主C (-200) 与 5 费辅战核弹 (-120) 输出槽；
//   - 重复第 2+ 件 (dupShield=true)：彻底避开主C (-280)/5费辅战 (-220)/主坦 (-180)，优先给 0 装工具人 (+160) 便于 Step 4 无损重铸！
func scoreShieldEquipHolder(u protocol.XianYiUnit, um protocol.XianYiChampionMeta, mainTank, mainCarry *protocol.XianYiUnit, dupShield bool) int {
	if dupShield {
		if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
			return -280
		}
		if um.Cost >= 5 && u.Zone == protocol.XianYiZoneAssist {
			return -220
		}
		if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
			return -180
		}
		if len(u.Equips) == 0 && um.Cost <= 4 {
			return 160
		}
		if um.Cost <= 4 {
			return 90
		}
		return 40
	}
	if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
		return 225
	}
	if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
		return -200
	}
	if um.Cost >= 5 && u.Zone == protocol.XianYiZoneAssist {
		return -120
	}
	if u.Zone == protocol.XianYiZoneFront && um.LocType == 3 {
		return 160
	}
	if u.Zone == protocol.XianYiZoneFront && um.LocType == 1 {
		return 105
	}
	if u.Zone == protocol.XianYiZoneAssist && um.Cost <= 4 {
		return 95
	}
	if u.Zone == protocol.XianYiZoneFront {
		return 55 + tankPriority(um)*25
	}
	return 35
}

// shouldDismantleFrontToAssistDPS 判断是否应从前排单位抽调 2+ 件通用输出装给未满装的 2★ 5 费辅战核弹（帝俊/干将/梦瑶）。
// 3-1~3-7 需保留 >=3 拆卸器，3-8~3-10 决战放开至 >=1，避免 3-10 手握 1~2 拆卸器却让 2★ 帝俊仅 1 装作战。
func shouldDismantleFrontToAssistDPS(panel *protocol.XianYiMainPanel, u protocol.XianYiUnit, starved2Star5Assist bool, dpsCnt int) bool {
	if panel == nil || panel.NowStage < 3 || !starved2Star5Assist || u.Zone != protocol.XianYiZoneFront || dpsCnt < 2 {
		return false
	}
	if panel.NowRound >= 8 {
		return panel.DismantleNum >= 1
	}
	return panel.DismantleNum >= 3
}

// hasAltNonCarryRecipient 判断场上是否存在未满 3 装、非 5 费辅战核弹且无单体唯一冲突的合理接盘弈子，
// 确保拆卸主C身上的光环/玄黄宝塔/前排坦装后能单向转移、绝不乒乓回弹。
func hasAltNonCarryRecipient(units []protocol.XianYiUnit, carry *protocol.XianYiUnit, itemID int32) bool {
	if carry == nil {
		return false
	}
	role := classifyEquip(itemID)
	fam := equipFamilyID(itemID)
	selfUnique := isSelfUniqueEquip(itemID)
	for _, alt := range units {
		if alt.PlayerYiZiID == carry.PlayerYiZiID || len(alt.Equips) >= 3 || (alt.Zone != protocol.XianYiZoneFront && alt.Zone != protocol.XianYiZoneAssist) {
			continue
		}
		am, aok := protocol.XianYiChampions[alt.YiZiID]
		if !aok || am.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		// 严禁把拆下来的光环/玄黄宝塔/坦装转嫁给另一名 5 费辅战核弹或戴七宝妙树单位
		if am.Cost >= 5 && alt.Zone == protocol.XianYiZoneAssist {
			continue
		}
		hasFill3 := false
		conflict := false
		for _, eq := range alt.Equips {
			if eq.ItemID == 11105 || eq.ItemID == 11120 {
				hasFill3 = true
				break
			}
			if selfUnique && (eq.ItemID == itemID || equipFamilyID(eq.ItemID) == fam) {
				conflict = true
				break
			}
		}
		if hasFill3 || conflict {
			continue
		}
		if (role == equipRoleTank || role == equipRoleFrontOnlyDPS) && alt.Zone != protocol.XianYiZoneFront {
			continue
		}
		return true
	}
	return false
}

// equipFamilyID 返回同系列基础 (11093..11107) 与金炼 (11108..11122) 法宝的统一家族 ID（偏移量恒为 15），
// 既用于全队唯一光环去重（玄黄宝塔/紫金铃/三宝玉如意），也杜绝同一弈子同时穿基础+金炼同款单体唯一装。
func equipFamilyID(itemID int32) int32 {
	if itemID >= 11108 && itemID <= 11122 {
		return itemID - 15
	}
	return itemID
}
