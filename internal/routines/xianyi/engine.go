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

	// 2. 选难度 (SELECT_DIFFICULTY=0 或 NOT_IN_GAME=12)
	if status == protocol.XianYiStatusSelectDifficulty || status == protocol.XianYiNotInGame {
		diffID := goal.DifficultyID
		if diffID <= 0 {
			diffID = 1
		}
		sdResp, sdErr := caller.Call(protocol.BuildXianYiSelectDifficultyPacket(diffID), protocol.ActionIDXianYiSelectDifficulty)
		if sdErr != nil || sdResp == nil || len(sdResp.Payload) < 1 {
			res.AbortErr = caller.AbortErr()
			return res
		}
		if code := sdResp.Payload[0]; code != protocol.XianYiSuccess && code != protocol.XianYiAlreadyInGame {
			slog.Info("仙弈道争选择难度未成功", "role_id", roleID, "diff_id", diffID, "code", code, "reason", protocol.XianYiResultName(code))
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
	pivoted := false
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
			if iter == 0 || panel.NowRound == 1 || panel.NowRound == 5 || panel.NowRound == 10 {
				slog.Info("仙弈道争备战状态", "role_id", roleID, "stage", panel.NowStage, "round", panel.NowRound, "hp", panel.HP, "coin", panel.Coin, "lv", panel.GameLevel, "pop", panel.PopMax, "units", len(panel.Units), "chests", len(panel.Chests), "bag", len(panel.Bag), "worn", countWornEquips(panel.Units))
			}
			// 阶段 1 中后期自适应阵容切换
			if !pivoted && panel.NowStage == 1 && panel.NowRound >= 6 {
				if next := MaybePivotComp(comp, panel); next != comp {
					slog.Info("仙弈道争自适应切换阵容", "role_id", roleID, "from", comp.Name, "to", next.Name)
					comp = next
					res.CompName = comp.Name
				}
				pivoted = true
			}

			// 4.1 开全部宝箱
			if len(panel.Chests) > 0 {
				if openAllChests(ctx, caller, panel, comp) {
					if next, err := fetchMain(); err == nil {
						panel = next
					}
				}
			}

			// 4.2 经济管理 + 商店买牌 / 买经验 / 刷新
			if manageEconomyAndShop(ctx, caller, panel, comp) {
				if next, err := fetchMain(); err == nil {
					panel = next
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

	// 2. 选择最高分策略（892/13 入参为策略槽位 index: 0/1/2）
	bestChoice := choices[0]
	bestScore := -1 << 30
	for _, c := range choices {
		if c.IsSelected {
			continue
		}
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

func manageEconomyAndShop(ctx context.Context, caller *kit.Caller, panel *protocol.XianYiMainPanel, comp *CompTemplate) bool {
	changed := false
	coin := panel.Coin
	gameLevel := panel.GameLevel
	benchLimit := int(panel.BenchUsableNum)
	if benchLimit <= 0 {
		benchLimit = 9
	}

	// 计算当前利息保护线与搜牌意愿
	isFinalBoss := panel.NowStage == 3 && panel.NowRound >= 9
	isBoss := panel.NowRound == 10
	lowHP := panel.HP <= 75
	critHP := panel.HP <= 45

	interestFloor := int32(50)
	if isFinalBoss || critHP {
		interestFloor = 0
	} else if lowHP || panel.NowStage >= 3 || (panel.NowStage == 2 && panel.NowRound >= 8) {
		interestFloor = 20
	}

	// 统计当前备战席占位数
	benchCount := func() int {
		n := 0
		for _, u := range panel.Units {
			if u.Zone == protocol.XianYiZoneBench {
				n++
			}
		}
		return n
	}

	// 尝试卖掉最没用的备战席杂牌腾格位
	sellWorstBench := func() bool {
		worstIdx := -1
		worstVal := 1 << 30
		for i, u := range panel.Units {
			if u.Zone != protocol.XianYiZoneBench {
				continue
			}
			meta, ok := protocol.XianYiChampions[u.YiZiID]
			if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
				continue
			}
			val := UnitBuyScore(u.YiZiID, comp, panel) + int(u.Star)*40
			if val < worstVal {
				worstVal = val
				worstIdx = i
			}
		}
		if worstIdx < 0 {
			return false
		}
		target := panel.Units[worstIdx]
		resp, err := caller.Call(protocol.BuildXianYiSellYiZiPacket(target.PlayerYiZiID), protocol.ActionIDXianYiSellYiZi)
		if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
			meta := protocol.XianYiChampions[target.YiZiID]
			coin += meta.Cost
			panel.Units = append(panel.Units[:worstIdx], panel.Units[worstIdx+1:]...)
			changed = true
			return true
		}
		return false
	}

	// 1. 拉人口策略 (892/23 buy_exp): 吃满 50 息后优先用溢出金币拉到 8~9 级（高费主C概率最高）
	targetLv := int8(9)
	if panel.NowStage == 1 {
		targetLv = 6
	} else if panel.NowStage == 2 {
		targetLv = 8
	}
	for lvTry := 0; lvTry < 10 && gameLevel < targetLv && ctx.Err() == nil; lvTry++ {
		minCoin := interestFloor + 4
		// 阶段 1 中期 4→5 级提速保连胜
		if panel.NowStage == 1 && panel.NowRound >= 4 && gameLevel < 5 && coin >= 14 {
			minCoin = 10
		}
		if coin < minCoin {
			break
		}
		resp, err := caller.Call(protocol.BuildXianYiBuyExpPacket(), protocol.ActionIDXianYiBuyExp)
		if err != nil || resp == nil || len(resp.Payload) < 1 || resp.Payload[0] != protocol.XianYiSuccess {
			break
		}
		coin -= 4
		changed = true
		if mpResp, mErr := caller.Call(protocol.BuildXianYiMainPanelInfoPacket(), protocol.ActionIDXianYiMainPanelInfo); mErr == nil && mpResp != nil {
			if mp, pErr := protocol.ParseXianYiMainPanel(mpResp.Payload); pErr == nil {
				*panel = *mp
				coin = panel.Coin
				gameLevel = panel.GameLevel
			}
		}
	}

	// 2. 商店选购 + 免费刷新 + 必要 D 牌循环
	maxRefreshes := 10
	refreshesUsed := 0
	for loop := 0; loop <= maxRefreshes && ctx.Err() == nil; loop++ {
		sResp, sErr := caller.Call(protocol.BuildXianYiGetShopInfoPacket(), protocol.ActionIDXianYiGetShopInfo)
		if sErr != nil || sResp == nil {
			break
		}
		shop, pErr := protocol.ParseXianYiShopInfo(sResp.Payload)
		if pErr != nil || shop.Result != protocol.XianYiSuccess {
			break
		}

		// 给 5 个商店槽位按购买价值降序排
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
			minBuyScore = 10 // 开局前 3 回合凑战力与对子
		} else if panel.NowStage >= 2 {
			minBuyScore = 34
		}

		for _, c := range cands {
			if c.score < minBuyScore || coin < c.cost {
				continue
			}
			// 保护 50 金利息线（除非是合二星/三星关键牌或开局前3回合或满级搜牌）
			if c.score < 80 && panel.NowRound > 3 && coin-c.cost < interestFloor && coin >= interestFloor {
				continue
			}
			if benchCount() >= benchLimit {
				if c.score < 70 || !sellWorstBench() {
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
				// 刷新主面板保持 Units 与 Coin 完全同步（自动处理合星！）
				if mpResp, mErr := caller.Call(protocol.BuildXianYiMainPanelInfoPacket(), protocol.ActionIDXianYiMainPanelInfo); mErr == nil && mpResp != nil {
					if mp, pErr := protocol.ParseXianYiMainPanel(mpResp.Payload); pErr == nil {
						*panel = *mp
						coin = panel.Coin
					}
				}
			}
		}

		// 是否刷新商店：有免费刷新必刷；吃满 50 息且已达阶段目标等级时用溢出金币慢 D；低血/Boss/阶段3 主动 D 牌提质量
		wantRefresh := false
		if shop.FreeRefresh > 0 {
			wantRefresh = true
		} else if refreshesUsed < maxRefreshes && coin >= interestFloor+2 {
			if isFinalBoss || critHP || lowHP || (panel.NowStage >= 2 && isBoss) || (panel.NowStage == 3) || (gameLevel >= targetLv && coin >= 54) {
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
		if shop.FreeRefresh == 0 {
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
	// 主战首选顺序：前排护卫(1,4,7) / 中排(2,5,8) / 后排(3,6,9)；同时兼容 1..5 编号
	frontTankOrder := []int8{1, 4, 7, 2, 5, 8, 3, 6, 9}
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
		if tankPriority(meta) >= 2 {
			order = frontTankOrder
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

	// 1. 拆卸器无损换装：若低费打工仔(<=2费)身上穿着>=2件装备，且有空闲槽的 2星高费(>=4费)主C，拆下转移
	if panel.DismantleNum > 0 {
		carry := PickMainCarry(panel.Units, comp)
		if carry != nil && len(carry.Equips) < 3 {
			cm := protocol.XianYiChampions[carry.YiZiID]
			if cm.Cost >= 4 && carry.Star >= 2 {
				for _, u := range panel.Units {
					if u.PlayerYiZiID == carry.PlayerYiZiID || len(u.Equips) < 2 {
						continue
					}
					um := protocol.XianYiChampions[u.YiZiID]
					if um.YiZiType != protocol.XianYiTypeLingLong && um.Cost <= 2 {
						resp, err := caller.Call(protocol.BuildXianYiUseDismantlePacket(u.PlayerYiZiID), protocol.ActionIDXianYiUseDismantle)
						if err == nil && resp != nil && len(resp.Payload) > 0 && resp.Payload[0] == protocol.XianYiSuccess {
							changed = true
							refreshPanel()
						}
						break
					}
				}
			}
		}
	}

	// 2. 合成冠冕（仙棋 11123 / 神棋 11124）与主C推荐基础法宝 (892/24 merge_equip)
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
				sc := 20
				if crafted.ID == 11298 || crafted.ID == 11299 || crafted.ID == 11300 {
					sc = 200 // 冠冕最高优先
				} else if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) {
					sc = 100 // 主C官方推荐法宝
				} else if crafted.ID == 11093 || crafted.ID == 11096 || crafted.ID == 11105 || crafted.ID == 11107 || crafted.ID == 11099 {
					sc = 60 // 强力泛用法宝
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

	// 3. 给已上阵主C/核心装备成品（仅穿戴 TypeID 2法宝/3金炼/4弈徽/5神通；冠冕TypeID=6放背包被动+1人口，灵材1/仙神棋7留待合成）
	failedPairs := make(map[[2]int32]bool)
	for eqTry := 0; eqTry < 16 && ctx.Err() == nil; eqTry++ {
		pickedBag := -1
		pickedUnitID := int32(0)

		// 候选上阵弈子（按主C优先级排序，排除玲珑与已满3槽者）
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
		sort.Slice(deployed, func(i, j int) bool {
			return unitIndividualPower(deployed[i]) > unitIndividualPower(deployed[j])
		})

		bestScore := 0
		for bi, bagIt := range panel.Bag {
			em, ok := protocol.XianYiEquips[bagIt.ItemID]
			if !ok || em.TypeID < 2 || em.TypeID > 5 {
				continue // 灵材(1)/仙神棋(7)留待合成；冠冕(6)在背包即生效人口+1
			}
			for _, u := range deployed {
				if failedPairs[[2]int32{u.PlayerYiZiID, bagIt.PlayerEquipID}] {
					continue
				}
				um := protocol.XianYiChampions[u.YiZiID]
				sc := unitIndividualPower(u) / 10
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
					sc += 90
				} else if em.TypeID == 3 { // 金炼法宝
					sc += 110
				} else if isRecommendedEquip(u.YiZiID, em.ID) {
					sc += 80
				} else {
					sc += 40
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
