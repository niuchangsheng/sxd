package xianyi

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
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
		if !handleSelectEnv(ctx, caller, roleID, goal, snap) {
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
			slog.Info("仙弈道争战败结算完成", "role_id", roleID, "diff_id", res.DifficultyID, "stage", panel.NowStage, "round", panel.NowRound, "jing_jie", res.JingJie)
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
			if !handleSelectEnv(ctx, caller, roleID, goal, snap) {
				res.AbortErr = caller.AbortErr()
				return res
			}
			continue

		case protocol.XianYiStatusSelectStrategy:
			if !handleSelectStrategy(ctx, caller, roleID, panel, goal, snap) {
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
				slog.Info("仙弈道争备战状态", "role_id", roleID, "stage", panel.NowStage, "round", panel.NowRound, "hp", panel.HP, "lost_last", justLost, "coin", panel.Coin, "lv", panel.GameLevel, "exp", panel.GameExp, "pop", panel.PopMax, "comp", comp.Name, "bag", len(panel.Bag), "board", formatBoardTelemetry(panel.Units))
			}

			// 4.1 先开全部宝箱（拿到弈徽/高费弈子后再做转阵评估）
			if len(panel.Chests) > 0 {
				if openAllChests(ctx, caller, panel, comp) {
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
				if next := MaybePivotComp(comp, panel); next != comp {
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
			if manageEconomyAndShop(ctx, caller, panel, comp, justLost) {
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

			// 4.4 装备合成、拆卸换装与穿戴
			if manageEquips(ctx, caller, panel, comp) {
				if next, err := fetchMain(); err == nil {
					panel = next
				}
			}

			// 4.5 再次确保主战区非空后开战 (892/14 start_challenge)
			fResp, fErr := caller.Call(protocol.BuildXianYiStartChallengePacket(), protocol.ActionIDXianYiStartChallenge, xianYiFightTimeout)
			if fErr != nil || fResp == nil || len(fResp.Payload) < 1 {
				res.AbortErr = caller.AbortErr()
				slog.Warn("仙弈道争开战无回包", "role_id", roleID, "stage", panel.NowStage, "round", panel.NowRound, "err", fErr)
				return res
			}
			fCode := fResp.Payload[0]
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

func handleSelectEnv(ctx context.Context, caller *kit.Caller, roleID string, goal RunGoal, snap *OutsideSnapshot) bool {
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
		// 找出最高分环境
		bestID := envPanel.Options[0].EnvID
		bestScore := -1
		for _, opt := range envPanel.Options {
			sc := ScoreEnv(opt.EnvID, goal.PreferCollection, collected)
			if sc > bestScore {
				bestScore = sc
				bestID = opt.EnvID
			}
		}
		// 若最优环境偏弱且还有免费刷新次数，先刷新一次
		if bestScore < 85 && envPanel.RefreshLeft > 0 && try == 0 {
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

func handleSelectStrategy(ctx context.Context, caller *kit.Caller, roleID string, panel *protocol.XianYiMainPanel, goal RunGoal, snap *OutsideSnapshot) bool {
	var collected map[int32]bool
	if snap != nil {
		collected = snap.CollectedStrategies
	}
	choices := panel.StrategyChoices
	if len(choices) == 0 {
		return false
	}

	// 1. 若有陷阱或低分策略且有独立刷新次数，逐项刷新
	for i := 0; i < len(choices) && ctx.Err() == nil; i++ {
		c := choices[i]
		if c.IsSelected || c.RefreshLeft <= 0 {
			continue
		}
		sc := ScoreStrategy(c.StrategyID, panel.NowStage, goal.PreferCollection, collected)
		if sc < 72 {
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
		sc := ScoreStrategy(c.StrategyID, panel.NowStage, goal.PreferCollection, collected)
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

func manageEconomyAndShop(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate, justLost bool) bool {
	changed := false
	coin := panel.Coin
	gameLevel := panel.GameLevel
	benchLimit := int(panel.BenchUsableNum)
	if benchLimit <= 0 {
		benchLimit = 9
	}

	isFinalBoss := panel.NowStage == 3 && panel.NowRound >= 8
	isLastTwo := panel.NowStage == 3 && panel.NowRound >= 9
	bleeding := justLost || panel.HP <= 75
	critical := panel.HP <= 52 || (panel.NowStage >= 3 && panel.HP <= 65)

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
		// 阶段 2-6+ 与阶段 3：已退场的 1~2 费备战席弈子（哪怕 2★）一律视为淘汰品，优先卖掉腾格换钱！
		if ((panel.NowStage == 2 && panel.NowRound >= 6) || panel.NowStage >= 3) && meta.Cost <= 2 && bt[meta.YiZiType] == 0 && len(u.Equips) == 0 {
			return -100 + int(meta.Cost)*5
		}
		// 阶段 3：已退场的 3 费备战席弈子同样低优先，绝不阻挡 4/5 费！
		if panel.NowStage >= 3 && meta.Cost == 3 && bt[meta.YiZiType] == 0 && len(u.Equips) == 0 {
			return -20 + int(u.Star)*10
		}
		cnt1, cnt2 := sameTypeCounts(meta.YiZiType)
		val := UnitBuyScore(u.YiZiID, comp, panel) + int(u.Star)*55
		if meta.Cost >= 4 {
			val += 60
		}
		if cnt1 >= 2 || cnt2 >= 2 {
			val += 70 // 听牌升星保护
		}
		if bt[meta.YiZiType] > 0 && meta.Cost >= 3 {
			val += 55 // 场上核心听牌保护
		}
		if len(u.Equips) > 0 {
			val += 15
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
			changed = true
			return true
		}
		return false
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

	// 0. 备战席智能清仓 + 3-9/3-10 决战全员变现
	//    - 3-9 / 3-10：卖掉所有无法在 1~2 抽内合星的备战席闲置牌（释放 20~35 金币给终局 All-in！）
	//    - 阶段 2-4+ / 阶段 3：清掉未上场的 1~2 费非听牌；满席 (>=7/9) 时清掉未上场 1★ 3 费与不搭界 1★ 4 费孤立散件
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
				// 仅保留：差 1 张就能立刻合 2★/3★ 的场上主力听牌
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
				if comp != nil {
					for _, bid := range meta.Bonds {
						if comp.PrimaryBonds[bid] > 0 {
							inComp = true
							break
						}
					}
				}
				// 阶段 2-6+ 与阶段 3：彻底清掉所有已退场的 1~2 费（包含 2★ 退役打工仔与 1★ 对子），变现冲 9 级！
				if ((panel.NowStage == 2 && panel.NowRound >= 6) || panel.NowStage >= 3) && meta.Cost <= 2 && bt[meta.YiZiType] == 0 {
					pruneIdx = i
					break
				}
				// 阶段 3：清掉所有已退场的 3 费散件（备战席 >=6 时连 2★ 退场 3 费也变现）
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
				// 防满席卡死：>=7/9 时清掉未上场、无听牌、且不搭当前流派的孤立 1★ 4 费散件，换回 4 金币 D 牌！
				if benchCount() >= benchLimit-2 && meta.Cost == 4 && u.Star == 1 && bt[meta.YiZiType] == 0 && !isPair && !inComp {
					pruneIdx = i
					break
				}
			}
			if pruneIdx < 0 || !sellBenchAt(pruneIdx) {
				break
			}
		}
	}

	// 计算当前场上质量是否已达标
	evalStabilized := func() (BoardQuality, bool, bool) {
		q := AssessBoardQuality(panel)
		stabLv8 := q.DeployedHi45 >= 4 && q.Deployed2Star >= 4 && q.Deployed2StarHi >= 2
		stabS3 := q.DeployedHi45 >= 5 && q.Deployed2Star >= 5 && q.Deployed2StarHi >= 3
		return q, stabLv8, stabS3
	}

	// 计算当前阶段的基础买牌/利息保护线
	computeFloors := func() (interestFloor int32, rollFloor int32, allowPaidRoll bool) {
		q, stabLv8, stabS3 := evalStabilized()
		if isFinalBoss {
			return 0, 0, true
		}
		switch {
		case panel.NowStage <= 1:
			// 阶段 1：绝不花钱 D 牌，吃满 50 利息，仅用免费刷新与买打工对子
			return 50, 50, false
		case panel.NowStage == 2 && panel.NowRound < 6:
			// 阶段 2 前中期：保 50 利息上 7 级；若掉血且 2★<3，降到 30 小 D 稳血
			if bleeding && q.Deployed2Star < 3 {
				return 30, 30, true
			}
			return 50, 50, false
		case panel.NowStage == 2:
			// 阶段 2 后期 (2-6~2-10)：
			//   - 血量健康 (HP>=75)：绝不在 8 级 (5费仅3%) 空耗金币 D 牌！全力速 9 级吃 40% 高费概率！
			//   - 已经掉血 (HP<75) 或已到 9 级：再开启 D 牌锁血/搜 5 费！
			if gameLevel >= 9 {
				if bleeding || !stabS3 {
					return 20, 20, true
				}
				if coin >= 54 {
					return 50, 50, true
				}
				return 50, 50, false
			}
		if panel.HP < 75 && !stabLv8 {
				return 20, 20, true
			}
			return 50, 50, false
		default:
			// 阶段 3-1 ~ 3-5：
			//   - 已到 9 级：立刻开 D (rollFloor=0~10) 用 40% 高费概率瞬间成型！
			//   - 还在 8 级但血量健康 (>=75) 且差 <=36 金就能上 9：忍 1 回合上 9 再 D；否则立刻 8 级锁血！
			if panel.NowRound <= 5 {
				if gameLevel >= 9 {
					if critical || bleeding || !stabS3 {
						return 0, 0, true
					}
					return 10, 10, true
				}
				_, gTo9 := ExpToNextLevel(gameLevel, panel.GameExp)
				if panel.HP >= 75 && !justLost && gTo9 <= 36 {
					return 30, 50, false
				}
				if critical || bleeding || !stabLv8 {
					return 0, 0, true
				}
				return 20, 50, false
			}
			// 阶段 3-6 ~ 3-7：全力冲全员 2★ 高费
			if critical || !stabS3 {
				return 0, 0, true
			}
			return 10, 10, true
		}
	}

	// 公共商店选购 helper：返回解析出的当前 shop（供后续判断是否刷新）
	buyFromShop := func(interestFloor int32, highPriOnly bool) (*protocol.XianYiShopInfo, bool) {
		sResp, sErr := caller.Call(protocol.BuildXianYiGetShopInfoPacket(), protocol.ActionIDXianYiGetShopInfo)
		if sErr != nil || sResp == nil {
			return nil, false
		}
		shop, pErr := protocol.ParseXianYiShopInfo(sResp.Payload)
		if pErr != nil || shop.Result != protocol.XianYiSuccess {
			return nil, false
		}

		type cand struct {
			slot  protocol.XianYiShopSlot
			score int
			cost  int32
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
			cands = append(cands, cand{slot: sl, score: sc, cost: meta.Cost})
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
		if highPriOnly && minBuyScore < 72 {
			minBuyScore = 72
		}

		boughtAny := false
		for _, c := range cands {
			if c.score < minBuyScore || coin < c.cost {
				continue
			}
			// 保护利息线（升星关键卡 / 核心高分卡 >=110 允许突破利息线立刻拿下）
			if c.score < 110 && panel.NowRound > 3 && coin-c.cost < interestFloor && coin >= interestFloor {
				continue
			}
			if benchCount() >= benchLimit {
				worstIdx, worstVal := findWorstBench()
				isHighCost := c.cost >= 4
				worstIsLow := worstIdx >= 0 && protocol.XianYiChampions[panel.Units[worstIdx].YiZiID].Cost <= 3
				if worstIdx < 0 || (!(isHighCost && worstIsLow && c.score >= 68) && c.score < 105 && c.score <= worstVal+12) || !sellBenchAt(worstIdx) {
					continue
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

	// 1. 先扫一遍当前免费商店里的必买核心/升星牌，避免先买经验把买 5 费核心的钱点光！
	initInterest, _, _ := computeFloors()
	firstShop, _ := buyFromShop(initInterest, false)

	// 2. 跨门槛精准拉人口 (892/23 buy_exp)：
	//    铁律：只买「本回合能立刻升级+多上 1 人」的经验，或消耗 50 金以上的溢出利息，绝不半路烧空钱！
	//    铁律：Lv.8 场上未成型前绝不裸冲 Lv.9！
	_, stabLv8, stabS3 := evalStabilized()
	targetLv := gameLevel
	lvReserve := int32(50)
	allowSurplusXP := false
	switch {
	case panel.NowStage <= 1:
		if panel.NowRound >= 4 {
			targetLv = 6
			allowSurplusXP = true
			if gameLevel < 5 && panel.NowRound <= 6 {
				lvReserve = 10 // 1-4~1-6 差 <=8 经验补 1~2 手冲 5 级保连胜
			} else {
				lvReserve = 50
			}
		}
	case panel.NowStage == 2 && panel.NowRound < 6:
		targetLv = 7
		lvReserve = 30
		allowSurplusXP = !bleeding
	case panel.NowStage == 2:
		if gameLevel < 8 {
			targetLv = 8
			lvReserve = 20
			allowSurplusXP = true
		} else if gameLevel == 8 && panel.HP >= 75 {
			// 阶段 2-6~2-10 血量健康时全力速 9（2-9/3-1 带着 40~60 金进 9 级搜 40% 高费！）
			targetLv = 9
			lvReserve = 20
			allowSurplusXP = true
		}
	default: // 阶段 3
		if gameLevel < 8 {
			targetLv = 8
			lvReserve = 0
		} else if gameLevel == 8 && (panel.HP >= 70 || stabLv8) && !critical {
			// 阶段 3 只要血量健康或 8 级已稳，且拉完 9 级还能剩 >=12 金币立刻开搜，果断拉 9！
			targetLv = 9
			lvReserve = 12
			allowSurplusXP = panel.HP >= 75
		} else if gameLevel == 9 && panel.NowRound <= 7 && stabS3 && panel.HP >= 70 && !justLost {
			targetLv = 10
			lvReserve = 20
		}
	}

	for lvStep := 0; lvStep < 22 && gameLevel < targetLv && ctx.Err() == nil; lvStep++ {
		_, goldToLevel := ExpToNextLevel(gameLevel, panel.GameExp)
		if goldToLevel <= 0 {
			break
		}
		canCrossNow := coin-goldToLevel >= lvReserve
		// 1-4~1-6 早期连胜节奏仅允许补 <=8 金跨级，防止掏空开局利息
		if panel.NowStage == 1 && lvReserve < 50 && goldToLevel > 8 {
			canCrossNow = false
		}
		canSpendSurplus := allowSurplusXP && coin >= 54
		if !canCrossNow && !canSpendSurplus {
			break
		}
		if coin < 4 {
			break
		}
		resp, err := caller.Call(protocol.BuildXianYiBuyExpPacket(), protocol.ActionIDXianYiBuyExp)
		if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		coin -= 4
		changed = true
		refreshMainPanel()
	}

	// 3. 免费刷新 + 动态节奏 D 牌循环
	maxRefreshes := 12
	if isFinalBoss {
		maxRefreshes = 24
	} else if panel.NowStage >= 3 {
		maxRefreshes = 20
	}

	curShop := firstShop
	refreshesUsed := 0
	for loop := 0; loop <= maxRefreshes && ctx.Err() == nil; loop++ {
		interestFloor, rollFloor, allowPaidRoll := computeFloors()
		if loop > 0 {
			curShop, _ = buyFromShop(interestFloor, false)
		}
		if curShop == nil {
			break
		}

		wantRefresh := false
		if curShop.FreeRefresh > 0 {
			wantRefresh = true
		} else if allowPaidRoll && refreshesUsed < maxRefreshes && coin >= rollFloor+2 {
			wantRefresh = true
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

	return changed
}

func syncBoard(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	front, assist := SelectBestLineup(panel.Units, panel.PopMax, comp)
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
	// 三排战术站位：前排主坦(1,4,7) / 中排半肉战士(2,5,8) / 后排绝伤主C(3,6,9)；同时兼容 1..5 编号
	frontTankOrder := []int8{1, 4, 7, 2, 5, 8, 3, 6, 9}
	frontMidOrder := []int8{2, 5, 8, 1, 4, 7, 3, 6, 9}
	frontBackOrder := []int8{3, 6, 9, 2, 5, 8, 1, 4, 7}
	frontSimpleOrder := []int8{1, 2, 3, 4, 5}
	assistOrder := []int8{1, 2, 3, 4, 5, 6}

	changed := false

	// 1. 先把不在目标阵容里的已上阵弈子（跳过玲珑）撤回备战席
	for _, u := range panel.Units {
		if ctx.Err() != nil {
			break
		}
		meta := protocol.XianYiChampions[u.YiZiID]
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		if (u.Zone == protocol.XianYiZoneFront && !wantFront[u.PlayerYiZiID]) ||
			(u.Zone == protocol.XianYiZoneAssist && !wantAssist[u.PlayerYiZiID]) {
			pos, ok := findFreeSlot(usedBench, benchOrder)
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
				changed = true
			}
		}
	}

	// 2. 把目标主战弈子移上 ZONE_FRONT
	for _, u := range front {
		if ctx.Err() != nil {
			break
		}
		if u.Zone == protocol.XianYiZoneFront {
			continue
		}
		meta := protocol.XianYiChampions[u.YiZiID]
		order := frontBackOrder
		if tp := tankPriority(meta); tp >= 2 {
			order = frontTankOrder
		} else if tp == 1 {
			order = frontMidOrder
		}
		placed := false
		for _, tryOrder := range [][]int8{order, frontSimpleOrder} {
			pos, ok := findFreeSlot(usedFront, tryOrder)
			if !ok {
				continue
			}
			resp, err := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneFront, pos), protocol.ActionIDXianYiMoveYiZi)
			if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
				delete(usedBench, u.Pos)
				usedFront[pos] = true
				changed = true
				placed = true
				break
			}
		}
		_ = placed
	}

	// 3. 把目标辅战弈子移上 ZONE_ASSIST
	for _, u := range assist {
		if ctx.Err() != nil {
			break
		}
		if u.Zone == protocol.XianYiZoneAssist {
			continue
		}
		pos, ok := findFreeSlot(usedAssist, assistOrder)
		if !ok {
			continue
		}
		resp, err := caller.Call(protocol.BuildXianYiMoveYiZiPacket(u.PlayerYiZiID, protocol.XianYiZoneAssist, pos), protocol.ActionIDXianYiMoveYiZi)
		if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
			delete(usedBench, u.Pos)
			usedAssist[pos] = true
			changed = true
		}
	}

	return changed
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

	// 1. 拆卸器无损换装（892/12 use_dismantle）：
	//    优先级 A：被换下到备战席却仍穿着装备的单位（绝不让任何成品装在备战席发呆！）
	//    优先级 B：阶段2/3已有高费主C/主坦有空槽时，拆下低费打工仔(<=2费，或阶段3的1星3费)身上的装备转移！
	for disTry := 0; disTry < 2 && panel.DismantleNum > 0 && len(panel.Bag) <= 7 && ctx.Err() == nil; disTry++ {
		targetID := int32(0)
		// A. 备战席带装备单位
		bestBenchEq := 0
		for _, u := range panel.Units {
			if u.Zone == protocol.XianYiZoneBench && len(u.Equips) > bestBenchEq {
				um := protocol.XianYiChampions[u.YiZiID]
				if um.YiZiType != protocol.XianYiTypeLingLong {
					bestBenchEq = len(u.Equips)
					targetID = u.PlayerYiZiID
				}
			}
		}
		// B. 场上低费打工仔 -> 转移给有空槽的 4/5 费主C 或 主坦
		if targetID == 0 && panel.NowStage >= 2 {
			carry := PickMainCarry(panel.Units, comp)
			tank := PickMainTank(panel.Units)
			needEquipHigh := (carry != nil && len(carry.Equips) < 3 && protocol.XianYiChampions[carry.YiZiID].Cost >= 4) ||
				(tank != nil && len(tank.Equips) < 3 && protocol.XianYiChampions[tank.YiZiID].Cost >= 4)
			if needEquipHigh {
				minEqToStrip := 2
				if panel.NowStage >= 3 {
					minEqToStrip = 1
				}
				bestEq := 0
				for _, u := range panel.Units {
					if len(u.Equips) < minEqToStrip {
						continue
					}
					if (carry != nil && u.PlayerYiZiID == carry.PlayerYiZiID) || (tank != nil && u.PlayerYiZiID == tank.PlayerYiZiID) {
						continue
					}
					um := protocol.XianYiChampions[u.YiZiID]
					if um.YiZiType == protocol.XianYiTypeLingLong {
						continue
					}
					if um.Cost <= 2 || (panel.NowStage >= 3 && um.Cost == 3 && u.Star == 1) {
						if len(u.Equips) > bestEq {
							bestEq = len(u.Equips)
							targetID = u.PlayerYiZiID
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
		changed = true
		refreshPanel()
	}

	// 统计团队当前已穿戴/背包中的唯一装备，避免重复合成 2 件团队唯一光环装
	teamEquipCount := func(itemID int32) int {
		n := 0
		for _, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
				continue
			}
			for _, eq := range u.Equips {
				if eq.ItemID == itemID {
					n++
				}
			}
		}
		for _, b := range panel.Bag {
			if b.ItemID == itemID {
				n++
			}
		}
		return n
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
				sc := 25
				if crafted.ID == 11298 || crafted.ID == 11299 || crafted.ID == 11300 {
					sc = 240 // 冠冕(+1人口)最高优先！
				} else if crafted.ID == 11098 && teamEquipCount(11098)+teamEquipCount(11113) == 0 {
					sc = 155 // 第一件玄黄宝塔（全队10%减伤+每回合全队盾）T0神装！
				} else if crafted.ID == 11096 || crafted.ID == 11093 || crafted.ID == 11107 || crafted.ID == 11097 {
					sc = 138 // 核心斩杀输出装（盘古幡/南明离火剑/崆峒龙印/飞龙宝杖），全力破3-10首领！
					if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) {
						sc += 18
					}
				} else if crafted.ID == 11104 && teamEquipCount(11104)+teamEquipCount(11119) == 0 {
					sc = 130 // 第一件三宝玉如意（首领易损+8%受击增伤）
				} else if crafted.ID == 11099 && teamEquipCount(11099)+teamEquipCount(11114) == 0 {
					sc = 128 // 第一件山河社稷图（主坦防秒杀）
				} else if crafted.ID == 11100 && teamEquipCount(11100)+teamEquipCount(11115) == 0 {
					sc = 115 // 第一件紫金铃（敌方虚弱-12%）
				} else if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) {
					sc = 112 // 主C官方推荐法宝
				} else if crafted.ID == 11106 || crafted.ID == 11094 || crafted.ID == 11102 {
					sc = 95
				} else if crafted.TypeID == 4 && comp != nil && comp.PrimaryBonds[crafted.BondID] > 0 {
					sc = 118 // 核心羁绊弈徽
				}
				// 惩罚重复合成团队唯一装
				if isTeamUniqueEquip(crafted.ID) && teamEquipCount(crafted.ID) > 0 {
					sc -= 60
				}
				// 惩罚合成占3槽的七宝妙树（若场上没有合适的空槽高费卡）
				if crafted.ID == 11105 {
					sc -= 30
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

	// 3. 分定位穿戴成品装备（主坦吃玄黄宝塔/山河图/八卦仙衣，主C吃南明离火剑/盘古幡/飞龙宝杖/九霄雷符/崆峒龙印，七宝妙树仅给0装备位，唯一效果不重复叠）
	failedPairs := make(map[[2]int32]bool)
	for eqTry := 0; eqTry < 16 && ctx.Err() == nil; eqTry++ {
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
		survivalMode := (panel.NowStage == 3 && panel.NowRound >= 8) || panel.HP <= 40
		for bi, bagIt := range panel.Bag {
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
				// 单体唯一效果不给已有同款装备的弈子重复穿戴
				if isSelfUniqueEquip(em.ID) {
					dup := false
					for _, worn := range u.Equips {
						if worn.ItemID == em.ID {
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

				if em.TypeID == 4 { // 弈徽：必须给本身及已穿装备均无该羁绊的弈子
					hasBond := false
					for _, b := range um.Bonds {
						if b == em.BondID {
							hasBond = true
						}
					}
					for _, worn := range u.Equips {
						if wm, wok := protocol.XianYiEquips[worn.ItemID]; wok && wm.BondID > 0 && wm.BondID == em.BondID {
							hasBond = true
						}
					}
					if hasBond {
						continue
					}
					sc += 110
					if comp != nil && comp.PrimaryBonds[em.BondID] > 0 {
						sc += comp.PrimaryBonds[em.BondID] * 8
					}
				} else {
					if em.TypeID == 3 { // 金炼法宝极高权重
						sc += 120
					} else {
						sc += 50
					}
					switch role {
					case equipRoleTank:
						// 坦装强绑定前排主坦（尤其玄黄宝塔按穿戴者最大生命比例给全队加盾！）
						if mainTank != nil && u.PlayerYiZiID == mainTank.PlayerYiZiID {
							sc += 180
						} else if u.Zone == protocol.XianYiZoneFront {
							sc += 80 + tankPriority(um)*35
						} else {
							sc -= 60 // 尽量不把纯肉装塞给辅战
						}
					case equipRoleDPS:
						// 输出装强绑定第一主C / 4~5费绝伤普攻输出位
						if mainCarry != nil && u.PlayerYiZiID == mainCarry.PlayerYiZiID {
							sc += 180
						} else if um.LocType == 2 || um.LocType == 1 {
							sc += 90
						} else if um.LocType == 3 {
							sc -= 40
						}
						if isRecommendedEquip(u.YiZiID, em.ID) {
							sc += 65
						}
					case equipRoleAura:
						// 紫金铃/三宝玉如意：给高生存单位或辅战工具人即可，不抢主C/主坦核心槽
						if u.Zone == protocol.XianYiZoneAssist {
							sc += 90
						} else {
							sc += 50
						}
					case equipRoleFill3:
						// 七宝妙树：给高费高星但尚未穿装的次核心（主C/主坦已穿装则自动跳过）
						sc += 95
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
			}
		}

		if pickedBag < 0 || pickedUnitID <= 0 {
			break
		}
		eid := panel.Bag[pickedBag].PlayerEquipID
		resp, err := caller.Call(protocol.BuildXianYiEquipItemPacket(pickedUnitID, eid), protocol.ActionIDXianYiEquipItem)
		if err != nil || resp == nil || len(resp.Payload) < 1 {
			break
		}
		if resp.Payload[0] != protocol.XianYiSuccess {
			slog.Debug("仙弈道争穿戴装备返回非成功", "unit_id", pickedUnitID, "equip_id", eid, "item_id", panel.Bag[pickedBag].ItemID, "code", resp.Payload[0], "reason", protocol.XianYiResultName(resp.Payload[0]))
			failedPairs[[2]int32{pickedUnitID, eid}] = true
			continue
		}
		changed = true
		refreshPanel()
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
