package daily

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

type shopCallFn func(s *client.RoleSession, pkt *protocol.Packet, act uint32) *protocol.Packet

func lookupDictItemName(repo dictionary.Repository, itemID int32) string {
	if repo != nil && itemID > 0 {
		if it, err := repo.GetItem(int(itemID)); err == nil && it != nil && it.Name != "" {
			return it.Name
		}
	}
	return fmt.Sprintf("道具 #%d", itemID)
}

func makeItemSet(items []int32) map[int32]bool {
	m := make(map[int32]bool, len(items))
	for _, id := range items {
		m[id] = true
	}
	return m
}

func hasNewStTravelTargets(items []int32) bool {
	want := makeItemSet(items)
	for _, g := range protocol.NewStTravelShopCatalog {
		if g.MoneyType != protocol.NewStTravelMoneyIngot && want[g.ItemID] {
			return true
		}
	}
	return false
}

func hasAbyssTargets(items []int32) bool {
	for _, id := range items {
		if _, ok := protocol.GetAbyssClashShopGood(id); ok {
			return true
		}
	}
	return false
}

func hasDragonAreaTargets(items []int32) bool {
	for _, id := range items {
		if _, ok := protocol.GetDragonAreaBlessingGood(id); ok {
			return true
		}
		if _, ok := protocol.GetDragonAreaLuckyDayGood(id); ok {
			return true
		}
	}
	return false
}

func hasShanhaiTargets(items []int32) bool {
	for _, id := range items {
		if _, ok := protocol.GetStShanhaiShopGood(id); ok {
			return true
		}
	}
	return false
}

func hasStArenaTargets(items []int32) bool {
	for _, id := range items {
		if _, ok := protocol.GetStArenaExploitShopGood(id); ok {
			return true
		}
	}
	return false
}

func hasStUnionCardSoulTargets(items []int32) bool {
	for _, id := range items {
		if _, ok := protocol.GetStUnionShopGood(id); ok {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 1. 云游商店（Mod 516/0-1, 主服协议, 铜钱 + 道缘，严格 0 元宝红线）
// ---------------------------------------------------------------------------
func runNewStTravelShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowCoin, allowDaoYuan bool,
	st *daoyuanShopRunState,
) error {
	if !hasNewStTravelTargets(items) {
		return nil
	}
	want := makeItemSet(items)
	if !allowCoin && !allowDaoYuan {
		for _, g := range protocol.NewStTravelShopCatalog {
			if g.MoneyType != protocol.NewStTravelMoneyIngot && want[g.ItemID] {
				st.skippedByCurrency++
				st.addItemProgress("云游商店", g.ItemID, g.Name, "skipped", "未开启金币/道源开关跳过")
			}
		}
		return nil
	}

	resp := call(s, protocol.BuildNewStTravelShopPanelPacket(), protocol.ActionIDNewStTravelShopPanel)
	if resp == nil {
		slog.Debug("云游商店面板无回包（活动可能未开启）", "role_id", s.RoleID())
		return nil
	}
	panel, err := protocol.ParseNewStTravelShopPanel(resp.Payload)
	if err != nil {
		slog.Warn("解析云游商店面板失败", "role_id", s.RoleID(), "err", err)
		return nil
	}
	if len(panel.Items) == 0 {
		return nil
	}
	st.anyTabResponded = true
	slog.Info("云游商店列表", "role_id", s.RoleID(), "dao_yuan", panel.DaoYuan, "items", len(panel.Items))

	for _, entry := range panel.Items {
		if st.ingotAbort {
			break
		}
		g, ok := protocol.GetNewStTravelShopGood(entry.ShopID)
		if !ok || !want[g.ItemID] {
			continue
		}
		// 严守 0 元宝红线：money_type=3 一律硬拦截！
		if g.MoneyType == protocol.NewStTravelMoneyIngot {
			st.recordSkippedIngot("云游商店", int8(g.ShopID), g.ItemID, g.Name, g.Price)
			continue
		}
		if g.MoneyType == protocol.NewStTravelMoneyCoin && !allowCoin {
			st.skippedByCurrency++
			st.addItemProgress("云游商店", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启金币/铜钱开关跳过（需 %d 铜钱）", g.Price))
			continue
		}
		if g.MoneyType == protocol.NewStTravelMoneyDaoYuan && !allowDaoYuan {
			st.skippedByCurrency++
			st.addItemProgress("云游商店", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启道源开关跳过（需 %d 道源）", g.Price))
			continue
		}
		if entry.IsOpenFunction == 0 {
			st.addItemProgress("云游商店", g.ItemID, g.Name, "skipped", "前置功能未开放")
			continue
		}
		remain := g.LimitCount - entry.HasBuyCount
		if entry.LeftCount >= 0 && entry.LeftCount < remain {
			remain = entry.LeftCount
		}
		if remain <= 0 {
			st.addItemProgress("云游商店", g.ItemID, g.Name, "done", "限购或库存已买空")
			continue
		}

		boughtHere := int32(0)
		blocked := false
		step := remain
		for remain > 0 {
			if step > remain {
				step = remain
			}
			bResp := call(s, protocol.BuildNewStTravelShopBuyPacket(g.ShopID, step), protocol.ActionIDNewStTravelShopBuy)
			if bResp == nil {
				break
			}
			code, rErr := protocol.ParseNewStTravelShopBuyResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.NewStTravelResultSuccess:
				remain -= step
				boughtHere += step
				st.totalBought += int(step)
				slog.Info("云游商店购买成功", "role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID, "name", g.Name, "count", step, "price", g.Price)
			case protocol.NewStTravelResultNotEnoughDY:
				if step > 1 {
					step = 1
					continue
				}
				st.pendingNoDaoYuan = true
				blocked = true
				remain = 0
			case protocol.NewStTravelResultNotEnoughCoins:
				if step > 1 {
					step = 1
					continue
				}
				blocked = true
				remain = 0
			case protocol.NewStTravelResultItemPackFull, protocol.NewStTravelResultChaosPackFull:
				st.addItemProgress("云游商店", g.ItemID, g.Name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，云游商店购买暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return scheduler.ErrBagFull
			case protocol.NewStTravelResultNotEnoughIngot:
				slog.Warn("云游商店意外返回元宝不足，立即停止以遵守 0 元宝红线", "role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID)
				st.ingotAbort = true
				remain = 0
			case protocol.NewStTravelResultCountLimit, protocol.NewStTravelResultSellOut:
				remain = 0
			default:
				remain = 0
			}
		}
		if blocked {
			st.addItemProgress("云游商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("货币不足（已购 %d 份）", boughtHere))
		} else if boughtHere > 0 {
			st.addItemProgress("云游商店", g.ItemID, g.Name, "done", fmt.Sprintf("本次购入 %d 份", boughtHere))
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// 2. 圣域竞技场商店（Mod 384/4-5, 圣域协议, 动态列表, 货币=圣魂）
// ---------------------------------------------------------------------------
func runSaSuperSportShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowShengHun bool,
	dictRepo dictionary.Repository,
	st *daoyuanShopRunState,
) (bool, error) {
	if !allowShengHun {
		return false, nil
	}
	resp := call(s, protocol.BuildSaSuperSportShopInfoPacket(), protocol.ActionIDSaSuperSportShopInfo)
	if resp == nil {
		slog.Info("圣域竞技场商店列表无回包", "role_id", s.RoleID())
		return false, nil
	}
	info, err := protocol.ParseSaSuperSportShopInfo(resp.Payload)
	if err != nil {
		slog.Warn("解析圣域竞技场商店失败", "role_id", s.RoleID(), "err", err)
		return false, nil
	}
	st.anyTabResponded = true
	protocol.UpdateCachedSaSuperSportGoods(info.Items)
	want := makeItemSet(items)
	shengHun := info.ShengHun
	slog.Info("圣域竞技场商店列表", "role_id", s.RoleID(), "sheng_hun", shengHun, "items", len(info.Items))

	for _, g := range info.Items {
		if !want[g.ItemID] {
			continue
		}
		name := lookupDictItemName(dictRepo, g.ItemID)
		remain := g.TotalCount - g.UseCount
		if remain <= 0 {
			st.addItemProgress("圣域竞技场", g.ItemID, name, "done", fmt.Sprintf("限购已买空（%d/%d）", g.UseCount, g.TotalCount))
			continue
		}
		if g.NeedShengHun > 0 && shengHun < g.NeedShengHun {
			st.pendingNoShengHun = true
			st.addItemProgress("圣域竞技场", g.ItemID, name, "blocked", fmt.Sprintf("圣魂不足（当前 %d，需 %d 圣魂，余 %d）", shengHun, g.NeedShengHun, remain))
			continue
		}
		boughtHere := int32(0)
		blocked := false
		for remain > 0 && (g.NeedShengHun <= 0 || shengHun >= g.NeedShengHun) {
			bResp := call(s, protocol.BuildSaSuperSportBuyPacket(g.GoodsID), protocol.ActionIDSaSuperSportBuy)
			if bResp == nil {
				break
			}
			code, remSH, _, _, rErr := protocol.ParseSaSuperSportBuyResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.SaSuperSportResultSuccess:
				remain--
				boughtHere++
				st.totalBought++
				if remSH >= 0 {
					shengHun = remSH
				} else {
					shengHun -= g.NeedShengHun
				}
				slog.Info("圣域竞技场商店购买成功", "role_id", s.RoleID(), "goods_id", g.GoodsID, "item_id", g.ItemID, "name", name, "sheng_hun_left", shengHun)
			case protocol.SaSuperSportResultNoShengHun:
				st.pendingNoShengHun = true
				blocked = true
				remain = 0
			case protocol.SaSuperSportResultPackFull:
				st.addItemProgress("圣域竞技场", g.ItemID, name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，圣域竞技场商店暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return true, scheduler.ErrBagFull
			case protocol.SaSuperSportResultTimesLimit:
				remain = 0
			default:
				remain = 0
			}
		}
		if remain > 0 && (blocked || (g.NeedShengHun > 0 && shengHun < g.NeedShengHun)) {
			st.pendingNoShengHun = true
			st.addItemProgress("圣域竞技场", g.ItemID, name, "blocked", fmt.Sprintf("已购 %d 份，圣魂不足（余 %d）", boughtHere, remain))
		} else if boughtHere > 0 {
			st.addItemProgress("圣域竞技场", g.ItemID, name, "done", fmt.Sprintf("本次购入 %d 份（%d 圣魂/份）", boughtHere, g.NeedShengHun))
		}
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// 3. 界渊之战积分商店（Mod 818/7-8, 仙界跨服协议, 货币=界渊积分）
// ---------------------------------------------------------------------------
func runAbyssClashShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowAbyssScore bool,
	st *daoyuanShopRunState,
) (bool, error) {
	var targets []protocol.AbyssClashShopGood
	for _, id := range items {
		if g, ok := protocol.GetAbyssClashShopGood(id); ok {
			targets = append(targets, g)
		}
	}
	if len(targets) == 0 {
		return false, nil
	}
	if !allowAbyssScore {
		for _, g := range targets {
			st.skippedByCurrency++
			st.addItemProgress("界渊商店", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启界渊积分开关跳过（需 %d 积分）", g.ScorePrice))
		}
		return false, nil
	}

	resp := call(s, protocol.BuildAbyssClashScoreStorePacket(), protocol.ActionIDAbyssClashScoreStore)
	if resp == nil {
		slog.Info("界渊之战积分商店无回包", "role_id", s.RoleID())
		return false, nil
	}
	info, err := protocol.ParseAbyssClashScoreStore(resp.Payload)
	if err != nil {
		slog.Warn("解析界渊之战积分商店失败", "role_id", s.RoleID(), "err", err)
		return false, nil
	}
	st.anyTabResponded = true
	score := info.Score
	slog.Info("界渊之战积分商店列表", "role_id", s.RoleID(), "score", score, "entries", len(info.Entries))

	for _, g := range targets {
		entry := info.Entries[g.ShopID]
		if entry.IsMax == 1 {
			st.addItemProgress("界渊商店", g.ItemID, g.Name, "done", "功法/条目已满上限")
			continue
		}
		remain := g.Limit - entry.Num
		if remain <= 0 {
			st.addItemProgress("界渊商店", g.ItemID, g.Name, "done", fmt.Sprintf("限购已兑空（%d/%d）", entry.Num, g.Limit))
			continue
		}
		affordable := score / g.ScorePrice
		if affordable <= 0 {
			st.pendingNoAbyssScore = true
			st.addItemProgress("界渊商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("界渊积分不足（当前 %d，需 %d 积分/份，余 %d）", score, g.ScorePrice, remain))
			continue
		}
		want := remain
		if want > affordable {
			want = affordable
		}
		boughtHere := int32(0)
		blocked := false
		step := want
		for want > 0 {
			if step > want {
				step = want
			}
			bResp := call(s, protocol.BuildAbyssClashScoreExchangePacket(g.ShopID, step), protocol.ActionIDAbyssClashScoreExchange)
			if bResp == nil {
				break
			}
			code, rErr := protocol.ParseAbyssClashScoreExchangeResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.AbyssClashResultSuccess:
				want -= step
				remain -= step
				boughtHere += step
				st.totalBought += int(step)
				score -= step * g.ScorePrice
				slog.Info("界渊之战积分商店兑换成功", "role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID, "name", g.Name, "count", step, "score_left", score)
			case protocol.AbyssClashResultNotEnoughScore:
				if step > 1 {
					step = 1
					continue
				}
				st.pendingNoAbyssScore = true
				blocked = true
				want = 0
			case protocol.AbyssClashResultPackageFull:
				st.addItemProgress("界渊商店", g.ItemID, g.Name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，界渊商店暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return true, scheduler.ErrBagFull
			case protocol.AbyssClashResultNumLimit:
				remain = 0
				want = 0
			default:
				want = 0
			}
		}
		if remain > 0 && (blocked || score < g.ScorePrice) {
			st.pendingNoAbyssScore = true
			st.addItemProgress("界渊商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("已兑 %d 份，余 %d 份积分不足", boughtHere, remain))
		} else if boughtHere > 0 {
			st.addItemProgress("界渊商店", g.ItemID, g.Name, "done", fmt.Sprintf("本次兑换 %d 份（%d 积分/份）", boughtHere, g.ScorePrice))
		}
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// 4. 无尽龙域商店（Mod 534/1-4, 主服/圣域协议, 货币=龙域币, 祝福 + 幸运日召唤）
// ---------------------------------------------------------------------------
func runDragonAreaShop(
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowDragonCoin bool,
	st *daoyuanShopRunState,
) bool {
	var blessTargets []protocol.DragonAreaBlessingGood
	var luckyTargets []protocol.DragonAreaLuckyDayGood
	for _, id := range items {
		if g, ok := protocol.GetDragonAreaBlessingGood(id); ok {
			blessTargets = append(blessTargets, g)
		} else if g, ok := protocol.GetDragonAreaLuckyDayGood(id); ok {
			luckyTargets = append(luckyTargets, g)
		}
	}
	if len(blessTargets) == 0 && len(luckyTargets) == 0 {
		return false
	}
	if !allowDragonCoin {
		for _, g := range blessTargets {
			st.skippedByCurrency++
			st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "skipped", fmt.Sprintf("未开启龙域币开关跳过（需 %d 龙域币）", g.Cost))
		}
		for _, g := range luckyTargets {
			st.skippedByCurrency++
			st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "skipped", fmt.Sprintf("未开启龙域币开关跳过（需 %d 龙域币）", g.Cost))
		}
		return false
	}

	responded := false
	// 4A. 龙域祝福（534/1 -> 534/2）
	if len(blessTargets) > 0 {
		if resp := call(s, protocol.BuildDragonAreaBlessingPanelPacket(), protocol.ActionIDDragonAreaBlessingPanel); resp != nil {
			if panel, err := protocol.ParseDragonAreaBlessingPanel(resp.Payload); err == nil && panel.Result == protocol.DragonAreaShopResultSuccess {
				responded = true
				st.anyTabResponded = true
				coin := panel.Coin
				slog.Info("无尽龙域祝福面板", "role_id", s.RoleID(), "dragon_coin", coin)
				for _, g := range blessTargets {
					if exp := panel.ExpireByID[g.BlessingID]; exp > 0 {
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "done", "祝福生效中")
						continue
					}
					if coin < g.Cost {
						st.pendingNoDragonCoin = true
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "blocked", fmt.Sprintf("龙域币不足（当前 %d，需 %d）", coin, g.Cost))
						continue
					}
					bResp := call(s, protocol.BuildDragonAreaEnableBlessingPacket(g.BlessingID), protocol.ActionIDDragonAreaEnableBlessing)
					if bResp == nil {
						continue
					}
					code, coinLeft, _, rErr := protocol.ParseDragonAreaActionResult(bResp.Payload)
					if rErr != nil {
						continue
					}
					switch code {
					case protocol.DragonAreaShopResultSuccess:
						coin = coinLeft
						st.totalBought++
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "done", fmt.Sprintf("已激活祝福（消耗 %d 龙域币）", g.Cost))
						slog.Info("无尽龙域激活祝福成功", "role_id", s.RoleID(), "blessing_id", g.BlessingID, "name", g.Name, "coin_left", coin)
					case protocol.DragonAreaShopResultNoCoin:
						st.pendingNoDragonCoin = true
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "blocked", "龙域币不足")
					case protocol.DragonAreaShopResultIsEnable, protocol.DragonAreaShopResultDuplicate:
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "done", "祝福已生效")
					}
				}
			}
		}
	}

	// 4B. 召唤幸运日（534/3 -> 534/4）
	if len(luckyTargets) > 0 {
		if resp := call(s, protocol.BuildDragonAreaLuckyDayPanelPacket(), protocol.ActionIDDragonAreaLuckyDayPanel); resp != nil {
			if panel, err := protocol.ParseDragonAreaLuckyDayPanel(resp.Payload); err == nil && panel.Result == protocol.DragonAreaShopResultSuccess {
				responded = true
				st.anyTabResponded = true
				coin := panel.Coin
				slog.Info("无尽龙域幸运日面板", "role_id", s.RoleID(), "dragon_coin", coin)
				for _, g := range luckyTargets {
					entry, listed := panel.Entries[g.DayID]
					if !listed || entry.IsEnable == 0 {
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "skipped", "该幸运日暂不可召唤")
						continue
					}
					if entry.ExpireTime > 0 {
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "done", "幸运日生效中")
						continue
					}
					if coin < g.Cost {
						st.pendingNoDragonCoin = true
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "blocked", fmt.Sprintf("龙域币不足（当前 %d，需 %d）", coin, g.Cost))
						continue
					}
					bResp := call(s, protocol.BuildDragonAreaCallLuckyDayPacket(g.DayID), protocol.ActionIDDragonAreaCallLuckyDay)
					if bResp == nil {
						continue
					}
					code, coinLeft, _, rErr := protocol.ParseDragonAreaActionResult(bResp.Payload)
					if rErr != nil {
						continue
					}
					switch code {
					case protocol.DragonAreaShopResultSuccess:
						coin = coinLeft
						st.totalBought++
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "done", fmt.Sprintf("已召唤幸运日（消耗 %d 龙域币）", g.Cost))
						slog.Info("无尽龙域召唤幸运日成功", "role_id", s.RoleID(), "day_id", g.DayID, "name", g.Name, "coin_left", coin)
					case protocol.DragonAreaShopResultNoCoin:
						st.pendingNoDragonCoin = true
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "blocked", "龙域币不足")
					case protocol.DragonAreaShopResultIsCall, protocol.DragonAreaShopResultDuplicate:
						st.addItemProgress("无尽龙域", g.SyntheticID, g.Name, "done", "幸运日已召唤")
					}
				}
			}
		}
	}
	return responded
}

// ---------------------------------------------------------------------------
// 5. 山海商店（Mod 467/28-29, 仙界跨服协议, 货币=山海石, 逐份购买）
// ---------------------------------------------------------------------------
func runStShanhaiShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowShanhaiStone bool,
	st *daoyuanShopRunState,
) (bool, error) {
	var targets []protocol.StShanhaiShopGood
	for _, id := range items {
		if g, ok := protocol.GetStShanhaiShopGood(id); ok {
			targets = append(targets, g)
		}
	}
	if len(targets) == 0 {
		return false, nil
	}
	if !allowShanhaiStone {
		for _, g := range targets {
			st.skippedByCurrency++
			st.addItemProgress("山海商店", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启山海石开关跳过（需 %d 山海石）", g.StonePrice))
		}
		return false, nil
	}

	resp := call(s, protocol.BuildStShanhaiShopPanelPacket(), protocol.ActionIDStShanhaiShopPanel)
	if resp == nil {
		slog.Info("山海商店面板无回包", "role_id", s.RoleID())
		return false, nil
	}
	panel, err := protocol.ParseStShanhaiShopPanel(resp.Payload)
	if err != nil {
		slog.Warn("解析山海商店面板失败", "role_id", s.RoleID(), "err", err)
		return false, nil
	}
	if panel.Result != protocol.StShanhaiResultSuccess {
		slog.Info("山海商店当前未开放", "role_id", s.RoleID(), "result", panel.Result)
		return true, nil
	}
	st.anyTabResponded = true
	slog.Info("山海商店列表", "role_id", s.RoleID(), "records", len(panel.BuyTimesByID))

	minFailedStone := int32(0)
	for _, g := range targets {
		boughtAlready := panel.BuyTimesByID[g.ShopID]
		remain := g.Limit - boughtAlready
		if remain <= 0 {
			st.addItemProgress("山海商店", g.ItemID, g.Name, "done", fmt.Sprintf("限购已买空（%d/%d）", boughtAlready, g.Limit))
			continue
		}
		if minFailedStone > 0 && g.StonePrice >= minFailedStone {
			st.pendingNoShanhaiStone = true
			st.addItemProgress("山海商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("山海石不足（%d 山海石/份，余 %d）", g.StonePrice, remain))
			continue
		}
		boughtHere := int32(0)
		blocked := false
		for remain > 0 {
			bResp := call(s, protocol.BuildStShanhaiShopBuyPacket(g.ShopID), protocol.ActionIDStShanhaiShopBuy)
			if bResp == nil {
				break
			}
			code, _, rErr := protocol.ParseStShanhaiShopBuyResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.StShanhaiResultSuccess:
				remain--
				boughtHere++
				st.totalBought++
				slog.Info("山海商店购买成功", "role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID, "name", g.Name, "stone_price", g.StonePrice, "remain_after", remain)
			case protocol.StShanhaiResultNoStone:
				if minFailedStone == 0 || g.StonePrice < minFailedStone {
					minFailedStone = g.StonePrice
				}
				st.pendingNoShanhaiStone = true
				blocked = true
				remain = 0
			case protocol.StShanhaiResultItemPackFull:
				st.addItemProgress("山海商店", g.ItemID, g.Name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，山海商店暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return true, scheduler.ErrBagFull
			case protocol.StShanhaiResultMaxBuy:
				remain = 0
			default:
				remain = 0
			}
		}
		if blocked {
			st.addItemProgress("山海商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("已购 %d 份，山海石不足", boughtHere))
		} else if boughtHere > 0 {
			st.addItemProgress("山海商店", g.ItemID, g.Name, "done", fmt.Sprintf("本次购入 %d 份（%d 山海石/份）", boughtHere, g.StonePrice))
		}
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// 6. 仙界竞技场荣誉商店（Mod 214/5-6, 主服/跨服协议, 货币=仙界荣誉）
// ---------------------------------------------------------------------------
func runStArenaShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowArenaExploit bool,
	st *daoyuanShopRunState,
) (bool, error) {
	var targets []protocol.StArenaExploitShopGood
	for _, id := range items {
		if g, ok := protocol.GetStArenaExploitShopGood(id); ok {
			targets = append(targets, g)
		}
	}
	if len(targets) == 0 {
		return false, nil
	}
	if !allowArenaExploit {
		for _, g := range targets {
			st.skippedByCurrency++
			st.addItemProgress("荣誉商店", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启仙界荣誉开关跳过（需 %d 荣誉）", g.ExploitPrice))
		}
		return false, nil
	}

	resp := call(s, protocol.BuildStArenaExploitShopListPacket(), protocol.ActionIDStArenaExploitShopList)
	if resp == nil {
		slog.Info("仙界竞技场荣誉商店无回包", "role_id", s.RoleID())
		return false, nil
	}
	remainByShopID, err := protocol.ParseStArenaExploitShopList(resp.Payload)
	if err != nil {
		slog.Warn("解析仙界竞技场荣誉商店失败", "role_id", s.RoleID(), "err", err)
		return false, nil
	}
	st.anyTabResponded = true
	slog.Info("仙界竞技场荣誉商店列表", "role_id", s.RoleID(), "items", len(remainByShopID))

	minFailedExploit := int32(0)
	for _, g := range targets {
		remain, listed := remainByShopID[g.ShopID]
		if !listed {
			continue
		}
		if remain <= 0 {
			st.addItemProgress("荣誉商店", g.ItemID, g.Name, "done", "本周限购已买空")
			continue
		}
		if minFailedExploit > 0 && g.ExploitPrice >= minFailedExploit {
			st.pendingNoArenaExploit = true
			st.addItemProgress("荣誉商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("仙界荣誉不足（%d 荣誉/份，余 %d）", g.ExploitPrice, remain))
			continue
		}
		boughtHere := int16(0)
		blocked := false
		step := remain
		for remain > 0 {
			if step > remain {
				step = remain
			}
			bResp := call(s, protocol.BuildStArenaExploitShopBuyPacket(g.ShopID, step), protocol.ActionIDStArenaExploitShopBuy)
			if bResp == nil {
				break
			}
			code, rErr := protocol.ParseStArenaExploitShopBuyResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.StArenaShopResultSuccess:
				remain -= step
				boughtHere += step
				st.totalBought += int(step)
				slog.Info("荣誉商店购买成功", "role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID, "name", g.Name, "count", step, "exploit_price", g.ExploitPrice)
			case protocol.StArenaShopResultNotEnoughExploit:
				if step > 1 {
					step = 1
					continue
				}
				if minFailedExploit == 0 || g.ExploitPrice < minFailedExploit {
					minFailedExploit = g.ExploitPrice
				}
				st.pendingNoArenaExploit = true
				blocked = true
				remain = 0
			case protocol.StArenaShopResultPackFull:
				st.addItemProgress("荣誉商店", g.ItemID, g.Name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，荣誉商店暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return true, scheduler.ErrBagFull
			case protocol.StArenaShopResultNotEnoughNum, protocol.StArenaShopResultFuncEnd:
				remain = 0
			case protocol.StArenaShopResultNotEnoughFun:
				st.addItemProgress("荣誉商店", g.ItemID, g.Name, "skipped", "对应功能未开放")
				remain = 0
			default:
				remain = 0
			}
		}
		if blocked {
			st.addItemProgress("荣誉商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("已购 %d 份，仙界荣誉不足", boughtHere))
		} else if boughtHere > 0 {
			st.addItemProgress("荣誉商店", g.ItemID, g.Name, "done", fmt.Sprintf("本次购入 %d 份（%d 荣誉/份）", boughtHere, g.ExploitPrice))
		}
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// 7. 仙盟商店（Mod 193/0-1, 仙界跨服协议, 货币=仙盟贡献, 卡魂兑换）
// ---------------------------------------------------------------------------
func runStUnionShop(
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowUnionContribute bool,
	unionOpen bool,
	st *daoyuanShopRunState,
) bool {
	var targets []protocol.StUnionCardSoulGood
	for _, id := range items {
		if g, ok := protocol.GetStUnionShopGood(id); ok {
			targets = append(targets, g)
		}
	}
	if len(targets) == 0 {
		return false
	}
	if !allowUnionContribute {
		for _, g := range targets {
			st.skippedByCurrency++
			st.addItemProgress("仙盟商店", g.SyntheticID, g.Name, "skipped", fmt.Sprintf("未开启仙盟/圣盟贡献开关跳过（需 %d 贡献）", g.ContributePrice))
		}
		return false
	}
	if !unionOpen {
		for _, g := range targets {
			st.addItemProgress("仙盟商店", g.SyntheticID, g.Name, "skipped", "仙盟功能尚未开放")
		}
		return false
	}

	resp := call(s, protocol.BuildStUnionShopInfoPacket(), protocol.ActionIDStUnionShopInfo)
	if resp == nil {
		slog.Info("仙盟商店信息无回包", "role_id", s.RoleID())
		return false
	}
	info, err := protocol.ParseStUnionShopInfo(resp.Payload)
	if err != nil {
		slog.Warn("解析仙盟商店失败", "role_id", s.RoleID(), "err", err)
		return false
	}
	st.anyTabResponded = true
	contrib := info.ContributeValue
	slog.Info("仙盟商店信息", "role_id", s.RoleID(), "contribute", contrib)

	for _, g := range targets {
		remain := info.RemainByQualityID[g.QualityID]
		if remain <= 0 {
			st.addItemProgress("仙盟商店", g.SyntheticID, g.Name, "done", fmt.Sprintf("%s今日兑换次数已用尽", g.QualityName))
			continue
		}
		if contrib < g.ContributePrice {
			st.pendingNoUnionContribute = true
			st.addItemProgress("仙盟商店", g.SyntheticID, g.Name, "blocked", fmt.Sprintf("仙盟贡献不足（当前 %d，需 %d）", contrib, g.ContributePrice))
			continue
		}
		boughtHere := 0
		blocked := false
		for remain > 0 && contrib >= g.ContributePrice {
			bResp := call(s, protocol.BuildStUnionShopExchangePacket(g.CardSoulID), protocol.ActionIDStUnionShopExchange)
			if bResp == nil {
				break
			}
			code, rErr := protocol.ParseStUnionShopExchangeResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.StUnionShopResultSuccess:
				remain--
				info.RemainByQualityID[g.QualityID] = remain
				boughtHere++
				st.totalBought++
				contrib -= g.ContributePrice
				slog.Info("仙盟商店卡魂兑换成功", "role_id", s.RoleID(), "card_soul_id", g.CardSoulID, "name", g.Name, "contrib_left", contrib)
			case protocol.StUnionShopResultNoEnoughContribute:
				st.pendingNoUnionContribute = true
				blocked = true
				remain = 0
			case protocol.StUnionShopResultTotalLimit:
				info.RemainByQualityID[g.QualityID] = 0
				remain = 0
			default:
				remain = 0
			}
		}
		if blocked {
			st.addItemProgress("仙盟商店", g.SyntheticID, g.Name, "blocked", fmt.Sprintf("已兑 %d 份，仙盟贡献不足", boughtHere))
		} else if boughtHere > 0 {
			st.addItemProgress("仙盟商店", g.SyntheticID, g.Name, "done", fmt.Sprintf("本次兑换 %d 份（%d 贡献/份）", boughtHere, g.ContributePrice))
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// 8. 圣盟商店（Mod 413/26-27, 圣域协议, 动态列表, 货币=圣盟贡献）
// ---------------------------------------------------------------------------
func runSaUnionShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowUnionContribute bool,
	dictRepo dictionary.Repository,
	st *daoyuanShopRunState,
) (bool, error) {
	if !allowUnionContribute {
		return false, nil
	}
	resp := call(s, protocol.BuildSaUnionShopInfoPacket(), protocol.ActionIDSaUnionShopInfo)
	if resp == nil {
		slog.Info("圣盟商店信息无回包", "role_id", s.RoleID())
		return false, nil
	}
	info, err := protocol.ParseSaUnionShopInfo(resp.Payload)
	if err != nil {
		slog.Warn("解析圣盟商店失败", "role_id", s.RoleID(), "err", err)
		return false, nil
	}
	st.anyTabResponded = true
	protocol.UpdateCachedSaUnionShopGoods(info.Items)
	want := makeItemSet(items)
	contrib := info.ContributeValue
	slog.Info("圣盟商店列表", "role_id", s.RoleID(), "union_level", info.UnionLevel, "contribute", contrib, "items", len(info.Items))

	for _, g := range info.Items {
		if !want[g.ItemID] {
			continue
		}
		name := lookupDictItemName(dictRepo, g.ItemID)
		if info.UnionLevel < g.NeedLevel {
			st.addItemProgress("圣盟商店", g.ItemID, name, "skipped", fmt.Sprintf("圣盟等级不足（需 Lv.%d）", g.NeedLevel))
			continue
		}
		remain := int32(g.RemainNum)
		if remain <= 0 {
			st.addItemProgress("圣盟商店", g.ItemID, name, "done", "本周期兑换已达上限")
			continue
		}
		if g.Score > 0 && contrib < g.Score {
			st.pendingNoUnionContribute = true
			st.addItemProgress("圣盟商店", g.ItemID, name, "blocked", fmt.Sprintf("圣盟贡献不足（当前 %d，需 %d，余 %d）", contrib, g.Score, remain))
			continue
		}
		boughtHere := int32(0)
		blocked := false
		for remain > 0 && (g.Score <= 0 || contrib >= g.Score) {
			bResp := call(s, protocol.BuildSaUnionShopExchangePacket(g.AwardID), protocol.ActionIDSaUnionShopExchange)
			if bResp == nil {
				break
			}
			code, rErr := protocol.ParseSaUnionShopExchangeResult(bResp.Payload)
			if rErr != nil {
				break
			}
			switch code {
			case protocol.SaUnionShopResultSuccess:
				remain--
				boughtHere++
				st.totalBought++
				contrib -= g.Score
				slog.Info("圣盟商店兑换成功", "role_id", s.RoleID(), "award_id", g.AwardID, "item_id", g.ItemID, "name", name, "contrib_left", contrib)
			case protocol.SaUnionShopResultNoEnoughContribute:
				st.pendingNoUnionContribute = true
				blocked = true
				remain = 0
			case protocol.SaUnionShopResultItemPackFull, protocol.SaUnionShopResultLinkFatePackFull:
				st.addItemProgress("圣盟商店", g.ItemID, name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，圣盟商店暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return true, scheduler.ErrBagFull
			case protocol.SaUnionShopResultTotalLimit:
				remain = 0
			case protocol.SaUnionShopResultUnionLevelLimit:
				st.addItemProgress("圣盟商店", g.ItemID, name, "skipped", "圣盟等级不足")
				remain = 0
			default:
				remain = 0
			}
		}
		if remain > 0 && (blocked || (g.Score > 0 && contrib < g.Score)) {
			st.pendingNoUnionContribute = true
			st.addItemProgress("圣盟商店", g.ItemID, name, "blocked", fmt.Sprintf("已兑 %d 份，圣盟贡献不足（余 %d）", boughtHere, remain))
		} else if boughtHere > 0 {
			st.addItemProgress("圣盟商店", g.ItemID, name, "done", fmt.Sprintf("本次兑换 %d 份（%d 贡献/份）", boughtHere, g.Score))
		}
	}
	return true, nil
}

func hasLinlangCoinTargets(items []int32) bool {
	for _, id := range items {
		if protocol.LinlangCoinItemSet[id] {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 9. 琳琅阁（Mod 651/0-2，主服协议，仅铜钱 cost_item_id=1747，严禁元宝购买与元宝刷新）
// ---------------------------------------------------------------------------
func runLinlangPavilionShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowCoin bool,
	dictRepo dictionary.Repository,
	st *daoyuanShopRunState,
) error {
	if !hasLinlangCoinTargets(items) {
		return nil
	}
	want := makeItemSet(items)
	if !allowCoin {
		for _, id := range items {
			if protocol.LinlangCoinItemSet[id] {
				st.skippedByCurrency++
				st.addItemProgress("琳琅阁", id, lookupDictItemName(dictRepo, id), "skipped", "未开启金币/铜钱开关跳过")
			}
		}
		return nil
	}

	const maxRefreshRounds = 6
	matchedTargetOnShelf := false
	lastShelfCount := 0
	lastCoinShelfCount := 0
	lastLinLangLing := int32(0)
	for round := 0; round < maxRefreshRounds; round++ {
		if st.ingotAbort || st.pendingNoCoin {
			break
		}
		resp := call(s, protocol.BuildLinlangOpenPanelPacket(), protocol.ActionIDLinlangOpenPanel)
		if resp == nil {
			if round == 0 {
				slog.Debug("琳琅阁面板无回包（功能可能未开放）", "role_id", s.RoleID())
			}
			return nil
		}
		panel, err := protocol.ParseLinlangOpenPanel(resp.Payload)
		if err != nil {
			slog.Warn("解析琳琅阁面板失败", "role_id", s.RoleID(), "err", err)
			return nil
		}
		st.anyTabResponded = true

		now := time.Now()
		if panel.RefreshTime > 0 {
			var nextAt time.Time
			if panel.RefreshTime > 1_000_000_000 {
				nextAt = time.Unix(int64(panel.RefreshTime), 0)
			} else if panel.RefreshTime < 86400 {
				nextAt = now.Add(time.Duration(panel.RefreshTime) * time.Second)
			}
			if !nextAt.IsZero() && nextAt.After(now) {
				if st.nextLinlangRefreshAt.IsZero() || nextAt.Before(st.nextLinlangRefreshAt) {
					st.nextLinlangRefreshAt = nextAt
				}
			}
		}

		lastShelfCount = len(panel.Items)
		lastLinLangLing = panel.LinLangLing
		coinShelfHere := 0
		coinShelfBrief := make([]string, 0, len(panel.Items))
		for _, entry := range panel.Items {
			if r, ok := protocol.ResolveLinlangShelfItem(entry); ok && r.IsCoin {
				coinShelfHere++
				stateTag := ""
				if r.IsBuy {
					stateTag = "(已购)"
				}
				coinShelfBrief = append(coinShelfBrief, fmt.Sprintf("%d:%s%s", r.Slot.ItemID, lookupDictItemName(dictRepo, r.Slot.ItemID), stateTag))
			}
		}
		lastCoinShelfCount = coinShelfHere

		slog.Info("琳琅阁面板",
			"role_id", s.RoleID(),
			"round", round+1,
			"heaven", panel.TongTianTowerHeaven,
			"items", len(panel.Items),
			"coin_items", coinShelfBrief,
			"free_refresh", panel.FreeRefreshCount,
			"lin_lang_ling", panel.LinLangLing,
			"ingot_refresh", panel.IngotRefreshCount,
			"refresh_time", panel.RefreshTime,
			"free_expire_time", panel.FreeExpireTime)

		for _, entry := range panel.Items {
			if st.ingotAbort || st.pendingNoCoin {
				break
			}
			resolved, ok := protocol.ResolveLinlangShelfItem(entry)
			if !ok {
				continue
			}
			if !want[resolved.Slot.ItemID] {
				continue
			}
			matchedTargetOnShelf = true
			name := lookupDictItemName(dictRepo, resolved.Slot.ItemID)
			// 严守 0 元宝红线：仅允许 cost_item_id == 1747 (铜钱)，其余一律硬拦截
			if !resolved.IsCoin || resolved.IsIngot {
				st.recordSkippedIngot("琳琅阁", 0, resolved.Slot.ItemID, name, int32(resolved.ActualCost))
				continue
			}
			st.markNonIngot(resolved.Slot.ItemID)
			if resolved.IsBuy {
				st.addItemProgress("琳琅阁", resolved.Slot.ItemID, name, "done",
					fmt.Sprintf("本轮已购（%d 铜钱，%d折）", resolved.ActualCost, resolved.Discount/10))
				continue
			}

			bResp := call(s, protocol.BuildLinlangBuyItemPacket(resolved.Slot.ID), protocol.ActionIDLinlangBuyItem)
			if bResp == nil {
				break
			}
			code, rErr := protocol.ParseLinlangBuyResult(bResp.Payload)
			if rErr != nil {
				slog.Warn("解析琳琅阁购买结果失败", "role_id", s.RoleID(), "slot_id", resolved.Slot.ID, "err", rErr)
				continue
			}
			switch code {
			case protocol.LinlangResultSuccess:
				st.totalBought++
				slog.Info("琳琅阁铜钱购买成功",
					"role_id", s.RoleID(),
					"slot_id", resolved.Slot.ID,
					"item_id", resolved.Slot.ItemID,
					"name", name,
					"count", resolved.Slot.ItemNum,
					"coin_price", resolved.ActualCost,
					"discount", resolved.Discount)
				st.addItemProgress("琳琅阁", resolved.Slot.ItemID, name, "done",
					fmt.Sprintf("购入 ×%d（%d 铜钱，%d折）", resolved.Slot.ItemNum, resolved.ActualCost, resolved.Discount/10))
			case protocol.LinlangResultNotEnoughIngot:
				slog.Warn("琳琅阁意外返回元宝不足，立即停止以遵守元宝红线",
					"role_id", s.RoleID(), "slot_id", resolved.Slot.ID, "item_id", resolved.Slot.ItemID, "name", name)
				st.ingotAbort = true
			case protocol.LinlangResultNotEnoughCoin:
				st.pendingNoCoin = true
				st.addItemProgress("琳琅阁", resolved.Slot.ItemID, name, "blocked",
					fmt.Sprintf("铜钱不足（需 %d 铜钱）", resolved.ActualCost))
			case protocol.LinlangResultPackFull:
				st.addItemProgress("琳琅阁", resolved.Slot.ItemID, name, "blocked", "背包已满")
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("背包已满，琳琅阁购买暂停（本次已购 %d 份）", st.totalBought),
					Items:      st.progressItems,
				})
				return scheduler.ErrBagFull
			case protocol.LinlangResultIsBuy:
				// 已购，跳过
			default:
				slog.Info("琳琅阁购买未成功，跳过该货位",
					"role_id", s.RoleID(), "slot_id", resolved.Slot.ID, "item_id", resolved.Slot.ItemID,
					"name", name, "result", code, "result_text", protocol.LinlangResultText(code))
			}
		}

		if st.ingotAbort || st.pendingNoCoin {
			break
		}
		// 严守 0 元宝红线：仅在存在明确免费刷新次数或琳琅特权未过期(留60秒安全余量)时执行刷新；
		// 绝不消耗元宝刷新，也不擅自消耗玩家的琳琅令道具。
		hasGuaranteedFreeRefresh := panel.FreeRefreshCount > 0 ||
			(panel.FreeExpireTime > int32(now.Unix())+60 && panel.IngotRefreshCount > 0)
		if !hasGuaranteedFreeRefresh {
			break
		}
		rResp := call(s, protocol.BuildLinlangRefreshPacket(), protocol.ActionIDLinlangRefreshItem)
		if rResp == nil {
			break
		}
		rCode, rErr := protocol.ParseLinlangRefreshResult(rResp.Payload)
		if rErr != nil {
			break
		}
		if rCode == protocol.LinlangResultNotEnoughIngot {
			slog.Warn("琳琅阁刷新意外返回元宝不足，立即中止以遵守元宝红线", "role_id", s.RoleID())
			st.ingotAbort = true
			break
		}
		if rCode != protocol.LinlangResultSuccess {
			slog.Info("琳琅阁免费刷新结束", "role_id", s.RoleID(), "result", rCode, "result_text", protocol.LinlangResultText(rCode))
			break
		}
		slog.Info("琳琅阁免费刷新成功，继续巡检新货架",
			"role_id", s.RoleID(), "round", round+1, "free_refresh_before", panel.FreeRefreshCount)
	}
	if !matchedTargetOnShelf && lastShelfCount > 0 {
		st.addItemProgress("琳琅阁", 0, "本轮货架巡检", "done",
			fmt.Sprintf("共 %d 项（铜钱档 %d 项），暂未刷出清单目标（琳琅令 %d）", lastShelfCount, lastCoinShelfCount, lastLinLangLing))
	}
	return nil
}


// ---------------------------------------------------------------------------
// 8. 器冢商店（Mod 801/13-14, 主服协议, 货币=器冢残香, 0 元宝）
// ---------------------------------------------------------------------------
func runTombArtifactsShop(
	ctx context.Context,
	s *client.RoleSession,
	call shopCallFn,
	items []int32,
	allowQizhongCanxiang bool,
	st *daoyuanShopRunState,
) error {
	var targets []protocol.TombArtifactsShopGood
	for _, id := range items {
		if g, ok := protocol.GetTombArtifactsShopGoodByItemID(id); ok {
			targets = append(targets, g)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	if !allowQizhongCanxiang {
		for _, g := range targets {
			st.skippedByCurrency++
			st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "skipped",
				fmt.Sprintf("未开启器冢残香开关跳过（需 %d 器冢残香）", g.NeedRes))
		}
		return nil
	}

	resp := call(s, protocol.BuildTombArtifactsShopInfoPacket(), protocol.ActionIDTombArtifactsShopInfo)
	if resp == nil {
		slog.Info("器冢商店信息无回包", "role_id", s.RoleID())
		return nil
	}
	info, err := protocol.ParseTombArtifactsShopInfo(resp.Payload)
	if err != nil {
		slog.Warn("解析器冢商店信息失败", "role_id", s.RoleID(), "err", err)
		return nil
	}
	if info.Result != protocol.TombArtifactsResultSuccess {
		slog.Info("器冢商店暂未开放", "role_id", s.RoleID(), "result", info.Result)
		return nil
	}
	st.anyTabResponded = true
	canXiang := info.CanXiangNum
	slog.Info("器冢商店列表", "role_id", s.RoleID(), "can_xiang", canXiang, "slots", len(info.Slots))

	for _, g := range targets {
		left, ok := info.LeftByShopID[g.ShopID]
		if !ok {
			left = g.BuyLimit
		}
		if left <= 0 {
			st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "done", fmt.Sprintf("本周期限购已买空（上限 %d）", g.BuyLimit))
			continue
		}
		if g.NeedRes <= 0 {
			continue
		}
		affordable := canXiang / g.NeedRes
		if affordable <= 0 {
			st.pendingNoQizhongCanxiang = true
			st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "blocked",
				fmt.Sprintf("器冢残香不足（余 %d，需 %d/份，可购 %d）", canXiang, g.NeedRes, left))
			continue
		}
		wantBuy := left
		if affordable < wantBuy {
			wantBuy = affordable
		}

		bResp := call(s, protocol.BuildTombArtifactsBuyShopItemPacket(g.ShopID, wantBuy), protocol.ActionIDTombArtifactsBuyShopItem)
		if bResp == nil {
			continue
		}
		code, pErr := protocol.ParseTombArtifactsBuyShopItemResult(bResp.Payload)
		if pErr != nil {
			continue
		}
		switch code {
		case protocol.TombArtifactsResultSuccess:
			st.totalBought += int(wantBuy)
			canXiang -= wantBuy * g.NeedRes
			if canXiang < 0 {
				canXiang = 0
			}
			slog.Info("器冢商店兑换成功",
				"role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID,
				"name", g.ItemName, "buy_times", wantBuy, "cost", wantBuy*g.NeedRes, "left_can_xiang", canXiang)
			if wantBuy < left {
				st.pendingNoQizhongCanxiang = true
				st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "blocked",
					fmt.Sprintf("本次购入 %d 份（余 %d 份器冢残香不足）", wantBuy, left-wantBuy))
			} else {
				st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "done",
					fmt.Sprintf("本次购入 %d 份（共 %d 个，耗 %d 器冢残香）", wantBuy, wantBuy*g.ItemNum, wantBuy*g.NeedRes))
			}
		case protocol.TombArtifactsResultItemPackFull:
			st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "blocked", "背包已满")
			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusWaitingResource,
				Summary:    fmt.Sprintf("背包已满，器冢商店购买暂停（本次已购 %d 份）", st.totalBought),
				Items:      st.progressItems,
			})
			return scheduler.ErrBagFull
		case protocol.TombArtifactsResultNotEnoughResource:
			st.pendingNoQizhongCanxiang = true
			st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "blocked", "器冢残香不足")
		case protocol.TombArtifactsResultCountLimit, protocol.TombArtifactsResultTimesLimit, protocol.TombArtifactsResultLimitTimes:
			st.addItemProgress("器冢商店", g.ItemID, g.ItemName, "done", "限购次数已满")
		default:
			slog.Info("器冢商店兑换未成功",
				"role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID,
				"code", code, "desc", protocol.TombArtifactsResultDesc(code))
		}
	}
	return nil
}
