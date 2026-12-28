// 本文件实现通用商店自动购买 (shop)：当前覆盖精品杂货/道缘商店 (Mod_StDaoyuanShop_Base, Module 132) 全部页签，后续可扩展接入更多商店。
//
// 覆盖全部 4 个商店页签（按角色 VIP 等级自动过滤可访问商店）：
//   - 普通道缘商店 (need_vip=0): 132/0 daoyuan_shop_item_list
//   - VIP2 商店   (need_vip=2): 132/3 daoyuan_vip_shop_item_list(tab=9)
//   - VIP5 商店   (need_vip=5): 132/3 daoyuan_vip_shop_item_list(tab=10)
//   - VIP8 商店   (need_vip=8): 132/3 daoyuan_vip_shop_item_list(tab=11)
//
// 执行原则：
//  1. 进入每个可访问商店，先列举商店全部商品及当前剩余库存；
//  2. 使用统一的 YAML 购买清单 Items（不分商店配置）逐项匹配；
//  3. 双重门禁必须同时满足才购买：
//     - 商品在 Items 清单中（未列入清单的绝不买）；
//     - 按 data/gamedata.db :: daoyuanshop[Index] 校验 ingot_price == 0（元宝红线）且为有限限购商品；
//     - 若配置为 coin_only (仅花铜钱)，即使清单中含道缘商品也不买，仅买 coin_price > 0 && daoyuan_price == 0；
//  4. 按服务端返回的当前剩余库存 RemainCount 直接发起 132/1(index, RemainCount) 全量购买；
//     若批量购买因道缘不足失败，自动降级为逐份购买，尽量买下当前可负担的数量。
package daily

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	itemShenJiaJingShi int32 = 7298 // 神甲晶石 (VIP5 id=56, 150道缘×10)
	itemTianHunPack    int32 = 7089 // 天魂自选包 (VIP5 id=47 / VIP8 id=48, 1000道缘×1)
	itemTuMoLing       int32 = 6192 // 屠魔令 (VIP5 id=50 / VIP8 id=49, 500道缘×1, 得10个)

	daoyuanShortRetryCooldown = 4 * time.Hour
)

// ShopConfig 控制通用商店 (shop) 的统一购买清单与独立可组合货币开关策略。
type ShopConfig struct {
	// Items 统一目标道具 ID 列表（不分商店页签，同时覆盖普通/VIP2/VIP5/VIP8 与限购商城），按配置顺序优先购买。
	// 为 nil 时使用默认清单 [7089, 6192, 7298] (天魂自选包/屠魔令/神甲晶石)；
	// 显式传空切片 []int32{} 表示不购买任何商品。
	Items []int32
	// 独立货币开关（均严格遵守 0 元宝红线；任意组合启停；若全部为 nil 则回退兼容旧字段 CoinOnly）。
	AllowCoin            *bool // 金币/铜钱（道缘/VIP 商店 + 云游商店）
	AllowDaoYuan         *bool // 道源/道缘（道缘/VIP 商店 + 云游商店）
	AllowYellowJade      *bool // 黄玉牌（限购商城·玉牌限购 Mod 2/124）
	AllowHonor           *bool // 仙盟功勋（仙盟攻城战功勋商店 Mod 224）
	AllowSixvsixScore    *bool // 群盟会积分（仙盟群盟会商店 Mod 258）
	AllowShengHun        *bool // 圣魂（圣域竞技场商店 Mod 384）
	AllowAbyssScore      *bool // 界渊积分（界渊之战积分商店 Mod 818）
	AllowDragonCoin      *bool // 龙域币（无尽龙域商店 Mod 534）
	AllowShanhaiStone    *bool // 山海石（山海商店 Mod 467）
	AllowArenaExploit    *bool // 仙界荣誉（仙界竞技场荣誉商店 Mod 214）
	AllowUnionContribute *bool // 仙盟/圣盟贡献（仙盟商店 Mod 193 + 圣盟商店 Mod 413）
	AllowQizhongCanxiang *bool // 器冢残香（器冢商店 Mod 801）
	// CoinOnly 兼容旧配置字段：为 true 时等价于仅开启金币/铜钱、关闭其余货币。
	CoinOnly bool
	// DictRepo 游戏静态数据字典，用于补齐普通商店 item_id 并校验 ingot_price == 0 与货币类型。
	// 为 nil 时回退至 dictionary.Default()。
	DictRepo dictionary.Repository
}

func (c ShopConfig) hasExplicitCurrencyFlags() bool {
	return c.AllowCoin != nil || c.AllowDaoYuan != nil || c.AllowYellowJade != nil ||
		c.AllowHonor != nil || c.AllowSixvsixScore != nil ||
		c.AllowShengHun != nil || c.AllowAbyssScore != nil || c.AllowDragonCoin != nil ||
		c.AllowShanhaiStone != nil || c.AllowArenaExploit != nil || c.AllowUnionContribute != nil || c.AllowQizhongCanxiang != nil
}

// AllowsCoin 返回是否允许消耗金币/铜钱购买商店商品。
func (c ShopConfig) AllowsCoin() bool {
	if c.AllowCoin != nil {
		return *c.AllowCoin
	}
	if c.hasExplicitCurrencyFlags() {
		return false
	}
	return true
}

// AllowsDaoYuan 返回是否允许消耗道源/道缘购买商店商品。
func (c ShopConfig) AllowsDaoYuan() bool {
	if c.AllowDaoYuan != nil {
		return *c.AllowDaoYuan
	}
	if c.hasExplicitCurrencyFlags() {
		return false
	}
	return !c.CoinOnly
}

// AllowsYellowJade 返回是否允许消耗黄玉牌购买限购商城商品。
func (c ShopConfig) AllowsYellowJade() bool {
	if c.AllowYellowJade != nil {
		return *c.AllowYellowJade
	}
	return false
}

// AllowsHonor 返回是否允许消耗仙盟功勋购买仙盟功勋商店商品。
func (c ShopConfig) AllowsHonor() bool {
	if c.AllowHonor != nil {
		return *c.AllowHonor
	}
	return false
}

// AllowsSixvsixScore 返回是否允许消耗群盟会积分购买仙盟群盟会商店商品。
func (c ShopConfig) AllowsSixvsixScore() bool {
	if c.AllowSixvsixScore != nil {
		return *c.AllowSixvsixScore
	}
	return false
}

func (c ShopConfig) AllowsShengHun() bool {
	if c.AllowShengHun != nil {
		return *c.AllowShengHun
	}
	return false
}

func (c ShopConfig) AllowsAbyssScore() bool {
	if c.AllowAbyssScore != nil {
		return *c.AllowAbyssScore
	}
	return false
}

func (c ShopConfig) AllowsDragonCoin() bool {
	if c.AllowDragonCoin != nil {
		return *c.AllowDragonCoin
	}
	return false
}

func (c ShopConfig) AllowsShanhaiStone() bool {
	if c.AllowShanhaiStone != nil {
		return *c.AllowShanhaiStone
	}
	return false
}

func (c ShopConfig) AllowsArenaExploit() bool {
	if c.AllowArenaExploit != nil {
		return *c.AllowArenaExploit
	}
	return false
}

func (c ShopConfig) AllowsUnionContribute() bool {
	if c.AllowUnionContribute != nil {
		return *c.AllowUnionContribute
	}
	return false
}

func (c ShopConfig) AllowsQizhongCanxiang() bool {
	if c.AllowQizhongCanxiang != nil {
		return *c.AllowQizhongCanxiang
	}
	return false
}

// DefaultShopConfig 返回通用商店默认策略：
// 统一清单 [天魂自选包(7089), 屠魔令(6192), 神甲晶石(7298)]，遍历全部可访问商店按库存购齐。
func DefaultShopConfig() ShopConfig {
	return ShopConfig{
		Items: []int32{itemTianHunPack, itemTuMoLing, itemShenJiaJingShi},
	}
}

func normalizeShopConfig(cfgs ...ShopConfig) ShopConfig {
	def := DefaultShopConfig()
	if len(cfgs) == 0 {
		return def
	}
	cfg := cfgs[0]
	if cfg.Items == nil {
		cfg.Items = def.Items
	} else {
		cfg.Items = dedupePositiveItemIDs(cfg.Items)
	}
	return cfg
}

func dedupePositiveItemIDs(ids []int32) []int32 {
	out := make([]int32, 0, len(ids))
	seen := make(map[int32]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

type daoyuanShopTabSpec struct {
	name     string
	needVIP  int
	isNormal bool
	tabParam uint8
}

var allDaoyuanShopTabs = []daoyuanShopTabSpec{
	{name: "普通道缘商店", needVIP: 0, isNormal: true},
	{name: "VIP2商店", needVIP: 2, tabParam: protocol.DaoyuanVipShopTabTwo},
	{name: "VIP5商店", needVIP: 5, tabParam: protocol.DaoyuanVipShopTabFive},
	{name: "VIP8商店", needVIP: 8, tabParam: protocol.DaoyuanVipShopTabEight},
}

// errDaoyuanShopNoResponse 标记 132 协议在会话上被服务端静默丢弃。
// Module 132 (Mod_StDaoyuanShop) 是圣域专属商店：主服连接对所有 132 动作
// 均不回包，必须优先改走圣域独立会话 (Mod 293)，避免每轮固定产生一次丢包。
var errDaoyuanShopNoResponse = errors.New("道缘商店协议无回包")

func cooldownUntilDailyReset(reason string) error {
	d := time.Until(scheduler.NextDailyReset(time.Now()))
	if d < time.Minute {
		d = time.Minute
	}
	return scheduler.NewCooldown(d, reason)
}

func cooldownUntilShopWindow(nextRefresh time.Time, reason string) error {
	d := time.Until(scheduler.NextDailyReset(time.Now()))
	if !nextRefresh.IsZero() {
		if d2 := time.Until(nextRefresh.Add(30 * time.Second)); d2 >= 5*time.Minute && d2 < d {
			d = d2
		}
	}
	if d < time.Minute {
		d = time.Minute
	}
	return scheduler.NewCooldown(d, reason)
}

type daoyuanShopSkippedIngot struct {
	shop       string
	index      int8
	itemID     int32
	name       string
	ingotPrice int32
}

type daoyuanShopRunState struct {
	totalBought              int
	skippedByCurrency        int
	anyTabResponded          bool
	pendingNoCoin            bool
	pendingNoDaoYuan         bool
	pendingNoYellowJade      bool
	pendingNoHonor           bool
	pendingNoSixvsixScore    bool
	pendingNoShengHun        bool
	pendingNoAbyssScore      bool
	pendingNoDragonCoin      bool
	pendingNoShanhaiStone    bool
	pendingNoArenaExploit    bool
	pendingNoUnionContribute bool
	pendingNoQizhongCanxiang bool
	minFailedDaoYuan         int32
	minFailedYellowJade      int32
	deniedMinVIP             int // >0 表示该 VIP 及以上商店被服务端拒绝，跳过后续高 VIP 页签
	ingotAbort               bool
	hasNonIngot              map[int32]bool
	skippedIngot             []daoyuanShopSkippedIngot
	nextLinlangRefreshAt     time.Time
	progressItems            []scheduler.ProgressItem
}

func (st *daoyuanShopRunState) addItemProgress(shop string, itemID int32, name, status, detail string) {
	label := name
	if label == "" {
		label = fmt.Sprintf("道具 #%d", itemID)
	}
	st.progressItems = append(st.progressItems, scheduler.ProgressItem{
		Key:    fmt.Sprintf("%s:%d:%d", shop, itemID, len(st.progressItems)),
		Label:  fmt.Sprintf("[%s] %s", shop, label),
		Status: status,
		Detail: detail,
	})
}

func (st *daoyuanShopRunState) markNonIngot(itemID int32) {
	if st.hasNonIngot == nil {
		st.hasNonIngot = make(map[int32]bool)
	}
	st.hasNonIngot[itemID] = true
}

func (st *daoyuanShopRunState) recordSkippedIngot(shop string, index int8, itemID int32, name string, ingotPrice int32) {
	st.skippedIngot = append(st.skippedIngot, daoyuanShopSkippedIngot{
		shop:       shop,
		index:      index,
		itemID:     itemID,
		name:       name,
		ingotPrice: ingotPrice,
	})
}

func (st *daoyuanShopRunState) flushSkippedIngotLogs(roleID string) {
	for _, sk := range st.skippedIngot {
		if st.hasNonIngot[sk.itemID] {
			slog.Info("道缘商店同道具存在元宝副本槽位，遵守元宝红线跳过",
				"role_id", roleID, "shop", sk.shop,
				"index", sk.index, "item_id", sk.itemID,
				"name", sk.name, "ingot_price", sk.ingotPrice)
		} else {
			slog.Warn("道缘商店商品需要消耗元宝，违反元宝红线跳过",
				"role_id", roleID, "shop", sk.shop,
				"index", sk.index, "item_id", sk.itemID,
				"name", sk.name, "ingot_price", sk.ingotPrice)
		}
	}
}

func (st *daoyuanShopRunState) denyVIP(vip int) {
	if st.deniedMinVIP == 0 || vip < st.deniedMinVIP {
		st.deniedMinVIP = vip
	}
}

func (st *daoyuanShopRunState) isVIPDenied(needVIP int) bool {
	return st.deniedMinVIP > 0 && needVIP >= st.deniedMinVIP
}

func (st *daoyuanShopRunState) lackList() []string {
	var lacks []string
	if st.pendingNoCoin {
		lacks = append(lacks, "铜钱")
	}
	if st.pendingNoDaoYuan {
		lacks = append(lacks, "道源")
	}
	if st.pendingNoYellowJade {
		lacks = append(lacks, "黄玉牌")
	}
	if st.pendingNoHonor {
		lacks = append(lacks, "仙盟功勋")
	}
	if st.pendingNoSixvsixScore {
		lacks = append(lacks, "群盟会积分")
	}
	if st.pendingNoShengHun {
		lacks = append(lacks, "圣魂")
	}
	if st.pendingNoAbyssScore {
		lacks = append(lacks, "界渊积分")
	}
	if st.pendingNoDragonCoin {
		lacks = append(lacks, "龙域币")
	}
	if st.pendingNoShanhaiStone {
		lacks = append(lacks, "山海石")
	}
	if st.pendingNoArenaExploit {
		lacks = append(lacks, "仙界荣誉")
	}
	if st.pendingNoUnionContribute {
		lacks = append(lacks, "仙盟/圣盟贡献")
	}
	if st.pendingNoQizhongCanxiang {
		lacks = append(lacks, "器冢残香")
	}
	return lacks
}

// NewShopRoutine 构造通用商店自动购买任务 (shop)。
func NewShopRoutine(cfgs ...ShopConfig) scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	cfg := normalizeShopConfig(cfgs...)

	return scheduler.NewBaseRoutine(
		"shop",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if len(cfg.Items) == 0 {
				scheduler.ReportCompleted(ctx, "未配置商店购买目标清单")
				slog.Info("商店未配置任何购买目标，跳过", "role_id", session.RoleID())
				return nil
			}
			allowCoin := cfg.AllowsCoin()
			allowDaoYuan := cfg.AllowsDaoYuan()
			allowYellowJade := cfg.AllowsYellowJade()
			allowHonor := cfg.AllowsHonor()
			allowSixvsixScore := cfg.AllowsSixvsixScore()
			allowShengHun := cfg.AllowsShengHun()
			allowAbyssScore := cfg.AllowsAbyssScore()
			allowDragonCoin := cfg.AllowsDragonCoin()
			allowShanhaiStone := cfg.AllowsShanhaiStone()
			allowArenaExploit := cfg.AllowsArenaExploit()
			allowUnionContribute := cfg.AllowsUnionContribute()
			allowQizhongCanxiang := cfg.AllowsQizhongCanxiang()
			if !allowCoin && !allowDaoYuan && !allowYellowJade && !allowHonor && !allowSixvsixScore &&
				!allowShengHun && !allowAbyssScore && !allowDragonCoin && !allowShanhaiStone && !allowArenaExploit && !allowUnionContribute && !allowQizhongCanxiang {
				scheduler.ReportCompleted(ctx, "全部非元宝货币开关均已关闭，本轮跳过购买")
				slog.Info("商店所有货币开关均已关闭，跳过", "role_id", session.RoleID())
				return nil
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			caller := kit.NewCaller(ctx, session, callTimeout)
			quickCaller := kit.NewCaller(ctx, session, 2500*time.Millisecond)
			call := func(s *client.RoleSession, pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.CallOn(s, pkt, act)
				if err != nil {
					slog.Info("商店协议无回包", "role_id", s.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}
			quickCall := func(s *client.RoleSession, pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := quickCaller.CallOn(s, pkt, act)
				if err != nil {
					return nil
				}
				return resp
			}

			// Phase 1: 限购商城（玉牌限购 · Mod 2/124 -> 2/125，主服直连，不依赖圣域开放）
			var sharedState daoyuanShopRunState
			runYuPaiQuotaShop := func() error {
				var targets []protocol.YuPaiQuotaGood
				for _, wantID := range cfg.Items {
					if g, ok := protocol.GetYuPaiQuotaGood(wantID); ok {
						targets = append(targets, g)
					}
				}
				if len(targets) == 0 {
					return nil
				}
				if !allowYellowJade {
					for _, g := range targets {
						sharedState.skippedByCurrency++
						sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启黄玉牌开关跳过（需 %d 黄玉牌）", g.YellowJadePrice))
					}
					return nil
				}

				listResp := call(session, protocol.BuildGetYuPaiShopListPacket(), protocol.ActionIDItemGetYuPaiNPCList)
				if listResp == nil {
					slog.Info("限购商城(玉牌限购)列表无回包", "role_id", session.RoleID())
					return nil
				}
				quotaItems, pErr := protocol.ParseYuPaiShopList(listResp.Payload)
				if pErr != nil {
					slog.Warn("解析限购商城(玉牌限购)列表失败", "role_id", session.RoleID(), "err", pErr)
					return nil
				}
				sharedState.anyTabResponded = true
				serverQuota := make(map[int32]int16, len(quotaItems))
				for _, qi := range quotaItems {
					serverQuota[qi.ItemID] = qi.BoughtTimes
				}
				slog.Info("限购商城(玉牌限购)列表", "role_id", session.RoleID(), "total_items", len(quotaItems))

				for _, g := range targets {
					if sharedState.ingotAbort {
						break
					}
					boughtAlready, listed := serverQuota[g.ItemID]
					if !listed {
						continue
					}
					remain := int16(g.WeekLimit) - boughtAlready
					if remain <= 0 {
						sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "done", fmt.Sprintf("本周限购已买空（%d/%d）", boughtAlready, g.WeekLimit))
						continue
					}
					if sharedState.minFailedYellowJade > 0 && g.YellowJadePrice >= sharedState.minFailedYellowJade {
						sharedState.pendingNoYellowJade = true
						sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "blocked", fmt.Sprintf("黄玉牌不足（%d 黄玉牌/份，余 %d）", g.YellowJadePrice, remain))
						continue
					}

					boughtHere := int16(0)
					itemBlockedByJade := false
					step := remain
					for remain > 0 {
						if step > remain {
							step = remain
						}
						resp := call(session, protocol.BuildBuyYuPaiShopItemPacket(g.ItemID, 0, step), protocol.ActionIDItemBuyYuPaiNPC)
						if resp == nil {
							break
						}
						code, rErr := protocol.ParseBuyYuPaiShopResult(resp.Payload)
						if rErr != nil {
							break
						}
						switch code {
						case protocol.YuPaiShopResultSuccess, protocol.YuPaiShopResultActionSuccess:
							remain -= step
							boughtHere += step
							sharedState.totalBought += int(step)
							slog.Info("限购商城黄玉牌购买成功",
								"role_id", session.RoleID(), "item_id", g.ItemID, "name", g.Name,
								"count", step, "yellow_jade_price", g.YellowJadePrice, "remain_after", remain)
						case protocol.YuPaiShopResultInsufficientYuPai:
							if step > 1 {
								step = 1
								continue
							}
							if sharedState.minFailedYellowJade == 0 || g.YellowJadePrice < sharedState.minFailedYellowJade {
								sharedState.minFailedYellowJade = g.YellowJadePrice
							}
							sharedState.pendingNoYellowJade = true
							itemBlockedByJade = true
							if boughtHere > 0 {
								sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "blocked", fmt.Sprintf("已购 %d 份，余 %d 份黄玉牌不足（%d 黄玉牌/份）", boughtHere, remain, g.YellowJadePrice))
							} else {
								sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "blocked", fmt.Sprintf("黄玉牌不足（%d 黄玉牌/份，余 %d）", g.YellowJadePrice, remain))
							}
							remain = 0
						case protocol.YuPaiShopResultPackFull, protocol.YuPaiShopResultNotEnoughGrid, protocol.YuPaiShopResultNoEnoughGrid, protocol.YuPaiShopResultGridMaxLimit:
							sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "blocked", "背包已满")
							scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
								StatusHint: scheduler.StatusWaitingResource,
								Summary:    fmt.Sprintf("背包已满，限购商城购买暂停（本次已购 %d 份）", sharedState.totalBought),
								Items:      sharedState.progressItems,
							})
							return scheduler.ErrBagFull
						case protocol.YuPaiShopResultInsufficientIngot:
							slog.Warn("限购商城意外返回元宝不足，立即停止以遵守元宝红线", "role_id", session.RoleID(), "item_id", g.ItemID, "name", g.Name)
							sharedState.ingotAbort = true
							remain = 0
						case protocol.YuPaiShopResultBuyLimit, protocol.YuPaiShopResultMaxBuyCount:
							remain = 0
						default:
							slog.Info("限购商城购买未成功，跳过该商品",
								"role_id", session.RoleID(), "item_id", g.ItemID, "name", g.Name,
								"result", code, "result_text", protocol.YuPaiShopResultText(code))
							remain = 0
						}
					}
					if boughtHere > 0 && !itemBlockedByJade {
						sharedState.addItemProgress("限购商城", g.ItemID, g.Name, "done", fmt.Sprintf("本次购入 %d 份（%d 黄玉牌/份）", boughtHere, g.YellowJadePrice))
					}
				}
				return nil
			}

			if err := runYuPaiQuotaShop(); err != nil {
				return err
			}
			if sharedState.ingotAbort {
				return cooldownUntilDailyReset("限购商城意外触发元宝校验，停止购买")
			}

			// Phase 1B: 云游商店（Mod 516/0-1, 主服协议，无缝复用 coin/daoyuan，严禁元宝）
			if err := runNewStTravelShop(ctx, session, quickCall, cfg.Items, allowCoin, allowDaoYuan, &sharedState); err != nil {
				return err
			}

			// Phase 1C: 器冢商店（Mod 801/13-14, 主服协议，货币=器冢残香，0 元宝）
			if err := runTombArtifactsShop(ctx, session, quickCall, cfg.Items, allowQizhongCanxiang, &sharedState); err != nil {
				return err
			}
			if sharedState.ingotAbort {
				return cooldownUntilDailyReset("云游商店意外触发元宝校验，停止购买")
			}

			// Phase 1E: 琳琅阁（Mod 651/0-2, 主服协议，仅铜钱 cost_item_id=1747 + 免费刷新，严禁元宝）
			linlangDict := cfg.DictRepo
			if linlangDict == nil {
				linlangDict = dictionary.Default()
			}
			if err := runLinlangPavilionShop(ctx, session, call, cfg.Items, allowCoin, linlangDict, &sharedState); err != nil {
				return err
			}
			if sharedState.ingotAbort {
				return cooldownUntilDailyReset("琳琅阁意外触发元宝校验，停止购买")
			}

			// Phase 1C: 仙界竞技场荣誉商店（Mod 214/5-6，主服优先，无回包时在跨服阶段重试）
			arenaResponded, err := runStArenaShop(ctx, session, call, cfg.Items, allowArenaExploit, &sharedState)
			if err != nil {
				return err
			}

			// Phase 1D: 无尽龙域商店（Mod 534/1-4，主服优先，无回包时在圣域阶段重试）
			dragonResponded := runDragonAreaShop(session, call, cfg.Items, allowDragonCoin, &sharedState)

			finishSharedState := func(note string) error {
				sharedState.flushSkippedIngotLogs(session.RoleID())
				lacks := sharedState.lackList()
				if len(lacks) > 0 {
					summary := fmt.Sprintf("本次购入 %d 份，部分商品%s不足待补买", sharedState.totalBought, strings.Join(lacks, "、"))
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    summary,
						Items:      sharedState.progressItems,
					})
					return scheduler.NewCooldown(daoyuanShortRetryCooldown, summary)
				}
				summary := note
				if summary == "" {
					if sharedState.totalBought > 0 {
						summary = fmt.Sprintf("本次购入 %d 份，本周期目标已购齐", sharedState.totalBought)
					} else if sharedState.skippedByCurrency > 0 {
						summary = fmt.Sprintf("符合货币策略的目标已购齐（跳过 %d 项未开启货币商品）", sharedState.skippedByCurrency)
					} else if !sharedState.anyTabResponded {
						summary = "当前购买清单中未包含已开启货币对应的商店道具"
					} else {
						summary = "本周期目标商品已全部购齐"
					}
				}
				scheduler.ReportCompleted(ctx, summary, sharedState.progressItems...)
				return cooldownUntilShopWindow(sharedState.nextLinlangRefreshAt, summary)
			}

			unionOpen := true
			if allowHonor || allowSixvsixScore || allowUnionContribute {
				if open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDFaction); fErr == nil && !open {
					unionOpen = false
					slog.Info("仙盟功能未开放，跳过仙盟系列商店",
						"role_id", session.RoleID(), "function_id", protocol.FunctionIDFaction)
				}
			}

			// Phase 2: 仙界跨服商店（SOCKETSERVERTOWN=1：Mod 224 仙盟功勋 / Mod 258 群盟会 / Mod 193 仙盟商店 / Mod 818 界渊 / Mod 467 山海）
			needHonor := allowHonor && hasTargetsInCatalog(cfg.Items, true, false)
			needSixvsix := allowSixvsixScore && hasTargetsInCatalog(cfg.Items, false, true)
			needStUnion := allowUnionContribute && hasStUnionCardSoulTargets(cfg.Items)
			needAbyss := allowAbyssScore && hasAbyssTargets(cfg.Items)
			needShanhai := allowShanhaiStone && hasShanhaiTargets(cfg.Items)
			needArenaCrossRetry := allowArenaExploit && hasStArenaTargets(cfg.Items) && !arenaResponded
			needCrossServer := needHonor || needSixvsix || needStUnion || needAbyss || needShanhai || needArenaCrossRetry

			// 预先记录未开启货币的跨服商店跳过提示（不触发跨服建连）
			if !allowAbyssScore {
				_, _ = runAbyssClashShop(ctx, session, call, cfg.Items, false, &sharedState)
			}
			if !allowShanhaiStone {
				_, _ = runStShanhaiShop(ctx, session, call, cfg.Items, false, &sharedState)
			}
			if !allowUnionContribute {
				_ = runStUnionShop(session, call, cfg.Items, false, unionOpen, &sharedState)
			}

			dictRepo := cfg.DictRepo
			if dictRepo == nil {
				dictRepo = dictionary.Default()
			}

			needDaoyuanShop := allowCoin || allowDaoYuan
			if needDaoyuanShop && dictRepo == nil {
				slog.Warn("道缘商店字典未就绪，为遵守元宝红线跳过道缘/VIP 商店", "role_id", session.RoleID())
				needDaoyuanShop = false
			}
			needDragonSARetry := allowDragonCoin && hasDragonAreaTargets(cfg.Items) && !dragonResponded
			needSaintArea := needDaoyuanShop || allowShengHun || allowUnionContribute || needDragonSARetry

			ps := session.GetPlayerState()
			vipKnown := session.PlayerStateSynced() || ps.Level > 0 || ps.VIP > 0

			// buyByStock 按服务端剩余库存直接发起购买；若一次买全量返回道缘不足且库存 > 1，
			// 则自动降级为每次买 1 份，尽量买下当前道缘可负担的份数。
			buyByStock := func(s *client.RoleSession, spec daoyuanShopTabSpec, it protocol.DaoyuanShopItem, meta *dictionary.DaoyuanShopItem, st *daoyuanShopRunState) error {
				remain := it.RemainCount
				if remain <= 0 {
					return nil
				}
				boughtHere := int16(0)
				priceDesc := func() string {
					if meta.CoinPrice > 0 {
						return fmt.Sprintf("铜钱 %d/份", meta.CoinPrice)
					}
					return fmt.Sprintf("道源 %d/份", meta.DaoYuanPrice)
				}()
				step := remain
				for remain > 0 {
					if step > remain {
						step = remain
					}
					if st.minFailedDaoYuan > 0 && meta.DaoYuanPrice >= st.minFailedDaoYuan {
						st.pendingNoDaoYuan = true
						st.addItemProgress(spec.name, it.ItemID, meta.Name, "blocked", fmt.Sprintf("道源不足（%s，余 %d）", priceDesc, remain))
						return nil
					}

					resp := call(s, protocol.BuildDaoyuanShopBuyPacket(it.Index, step), protocol.ActionIDDaoyuanShopBuy)
					if resp == nil {
						return errDaoyuanShopNoResponse
					}
					code, pErr := protocol.ParseDaoyuanShopBuyResult(resp.Payload)
					if pErr != nil {
						slog.Warn("解析道缘商店购买回包失败", "role_id", s.RoleID(), "shop", spec.name, "err", pErr)
						return nil
					}

					switch code {
					case protocol.DaoyuanShopResultSuccess:
						remain -= step
						boughtHere += step
						st.totalBought += int(step)
						slog.Info("道缘商店购买成功",
							"role_id", s.RoleID(),
							"shop", spec.name,
							"index", it.Index,
							"item_id", it.ItemID,
							"name", meta.Name,
							"count", step,
							"daoyuan_price", meta.DaoYuanPrice,
							"coin_price", meta.CoinPrice,
							"remain_after", remain)
					case protocol.DaoyuanShopResultPackFull, protocol.DaoyuanShopResultLinkFatePackFul:
						st.addItemProgress(spec.name, it.ItemID, meta.Name, "blocked", "背包已满")
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusWaitingResource,
							Summary:    fmt.Sprintf("背包已满，商店购买暂停（本次已购 %d 份）", st.totalBought),
							Items:      st.progressItems,
						})
						slog.Warn("道缘商店购买背包已满",
							"role_id", s.RoleID(),
							"shop", spec.name,
							"result", code,
							"result_text", protocol.DaoyuanShopResultText(code))
						return scheduler.ErrBagFull
					case protocol.DaoyuanShopResultNoDaoYuan:
						if step > 1 {
							slog.Info("道缘商店按库存批量购买道缘不足，降级为逐份购买",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name,
								"try_count", step, "daoyuan_price", meta.DaoYuanPrice)
							step = 1
							continue
						}
						slog.Info("道缘商店道缘不足，跳过当前及更高价位道缘商品",
							"role_id", s.RoleID(), "shop", spec.name,
							"index", it.Index, "item_id", it.ItemID, "name", meta.Name,
							"daoyuan_price", meta.DaoYuanPrice)
						if meta.DaoYuanPrice > 0 && (st.minFailedDaoYuan == 0 || meta.DaoYuanPrice < st.minFailedDaoYuan) {
							st.minFailedDaoYuan = meta.DaoYuanPrice
						}
						st.pendingNoDaoYuan = true
						if boughtHere > 0 {
							st.addItemProgress(spec.name, it.ItemID, meta.Name, "blocked", fmt.Sprintf("已购 %d 份，余 %d 份道源不足（%s）", boughtHere, remain, priceDesc))
						} else {
							st.addItemProgress(spec.name, it.ItemID, meta.Name, "blocked", fmt.Sprintf("道源不足（%s，余 %d）", priceDesc, remain))
						}
						return nil
					case protocol.DaoyuanShopResultNoIngot:
						slog.Warn("道缘商店意外返回元宝不足，立即停止以遵守元宝红线",
							"role_id", s.RoleID(), "shop", spec.name,
							"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
						st.ingotAbort = true
						return nil
					case protocol.DaoyuanShopResultVipTwo:
						slog.Info("道缘商店 VIP2 等级不足，跳过 VIP2 及以上商店",
							"role_id", s.RoleID(), "shop", spec.name, "item_id", it.ItemID)
						st.denyVIP(2)
						return nil
					case protocol.DaoyuanShopResultVipFive:
						slog.Info("道缘商店 VIP5 等级不足，跳过 VIP5 及以上商店",
							"role_id", s.RoleID(), "shop", spec.name, "item_id", it.ItemID)
						st.denyVIP(5)
						return nil
					case protocol.DaoyuanShopResultVipEight:
						slog.Info("道缘商店 VIP8 等级不足，跳过 VIP8 商店",
							"role_id", s.RoleID(), "shop", spec.name, "item_id", it.ItemID)
						st.denyVIP(8)
						return nil
					default:
						slog.Info("道缘商店购买未成功，跳过该商品",
							"role_id", s.RoleID(), "shop", spec.name,
							"index", it.Index, "item_id", it.ItemID, "name", meta.Name,
							"count", step, "result", code, "result_text", protocol.DaoyuanShopResultText(code))
						return nil
					}
				}
				if boughtHere > 0 {
					st.addItemProgress(spec.name, it.ItemID, meta.Name, "done", fmt.Sprintf("本次购入 %d 份（%s）", boughtHere, priceDesc))
				}
				return nil
			}

			// runTab 进入单个商店：先列举该商店全部商品，再按统一 YAML 购买清单逐项匹配并校验货币策略后按库存购买。
			runTab := func(s *client.RoleSession, spec daoyuanShopTabSpec, st *daoyuanShopRunState) error {
				var items []protocol.DaoyuanShopItem
				if spec.isNormal {
					listResp := call(s, protocol.BuildDaoyuanShopListPacket(), protocol.ActionIDDaoyuanShopList)
					if listResp == nil {
						slog.Info("道缘商店列表无回包", "role_id", s.RoleID(), "shop", spec.name)
						return errDaoyuanShopNoResponse
					}
					st.anyTabResponded = true
					parsed, flag, err := protocol.ParseDaoyuanShopList(listResp.Payload)
					if err != nil {
						slog.Warn("解析普通道缘商店列表失败", "role_id", s.RoleID(), "shop", spec.name, "err", err)
						return nil
					}
					// 132/0 不下发 item_id，按 Index 从静态字典补齐以便统一匹配。
					for i := range parsed {
						if meta, mErr := dictRepo.GetDaoyuanShopItem(int32(parsed[i].Index)); mErr == nil && meta != nil {
							parsed[i].ItemID = meta.ItemID
						}
					}
					items = parsed
					slog.Info("道缘商店列表",
						"role_id", s.RoleID(), "shop", spec.name,
						"flag", flag, "total_items", len(items), "items", items)
				} else {
					listResp := call(s, protocol.BuildDaoyuanVipShopListPacket(spec.tabParam), protocol.ActionIDDaoyuanVipShopList)
					if listResp == nil {
						slog.Info("道缘商店列表无回包", "role_id", s.RoleID(), "shop", spec.name, "vip_tab", spec.tabParam)
						return errDaoyuanShopNoResponse
					}
					st.anyTabResponded = true
					parsed, err := protocol.ParseDaoyuanVipShopList(listResp.Payload)
					if err != nil {
						slog.Warn("解析 VIP 道缘商店列表失败", "role_id", s.RoleID(), "shop", spec.name, "err", err)
						return nil
					}
					items = parsed
					slog.Info("道缘商店列表",
						"role_id", s.RoleID(), "shop", spec.name,
						"vip_tab", spec.tabParam, "total_items", len(items), "items", items)
				}

				byItemID := make(map[int32][]protocol.DaoyuanShopItem, len(items))
				for _, it := range items {
					if it.ItemID > 0 {
						byItemID[it.ItemID] = append(byItemID[it.ItemID], it)
					}
				}

				// 仅遍历统一 YAML 清单（不在清单中的商店商品绝不购买），逐个叠加字典元数据、元宝红线与货币模式校验。
				for _, wantID := range cfg.Items {
					if st.ingotAbort || st.isVIPDenied(spec.needVIP) {
						break
					}
					for _, it := range byItemID[wantID] {
						meta, mErr := dictRepo.GetDaoyuanShopItem(int32(it.Index))
						if mErr != nil || meta == nil {
							slog.Warn("道缘商店商品未在字典中登记，为防止误花元宝跳过",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID)
							continue
						}
						if meta.IngotPrice > 0 {
							st.recordSkippedIngot(spec.name, it.Index, it.ItemID, meta.Name, meta.IngotPrice)
							continue
						}
						st.markNonIngot(it.ItemID)
						if meta.DaoYuanPrice <= 0 && meta.CoinPrice <= 0 {
							slog.Warn("道缘商店商品静态定价异常，跳过",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
							continue
						}
						if meta.DaoYuanPrice > 0 && !allowDaoYuan {
							st.skippedByCurrency++
							st.addItemProgress(spec.name, it.ItemID, meta.Name, "skipped", fmt.Sprintf("未开启道源开关跳过（需道源 %d）", meta.DaoYuanPrice))
							slog.Info("未开启道源货币开关，跳过道缘商品",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID,
								"name", meta.Name, "daoyuan_price", meta.DaoYuanPrice)
							continue
						}
						if meta.CoinPrice > 0 && meta.DaoYuanPrice == 0 && !allowCoin {
							st.skippedByCurrency++
							st.addItemProgress(spec.name, it.ItemID, meta.Name, "skipped", fmt.Sprintf("未开启金币/铜钱开关跳过（需铜钱 %d）", meta.CoinPrice))
							slog.Info("未开启金币/铜钱货币开关，跳过铜钱商品",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID,
								"name", meta.Name, "coin_price", meta.CoinPrice)
							continue
						}
						if meta.ItemNum <= 0 && meta.IsMaxLimit {
							slog.Warn("道缘商店商品无周期限购上限，为防止无限消耗跳过",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
							continue
						}
						if it.RemainCount <= 0 {
							st.addItemProgress(spec.name, it.ItemID, meta.Name, "done", "本周期库存已买空")
							slog.Debug("道缘商店商品本周期库存已清零",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
							continue
						}
						if err := buyByStock(s, spec, it, meta, st); err != nil {
							return err
						}
						if st.ingotAbort || st.isVIPDenied(spec.needVIP) {
							break
						}
					}
				}
				return nil
			}

			// 仙盟攻城战功勋商店（Mod 224/1 -> 224/0，圣域协议，纯功勋 0 元宝）
			runHonorShop := func(s *client.RoleSession, st *daoyuanShopRunState) error {
				var targets []protocol.StUnionHonorShopGood
				for _, wantID := range cfg.Items {
					if g, ok := protocol.GetStUnionHonorShopGood(wantID); ok {
						targets = append(targets, g)
					}
				}
				if len(targets) == 0 {
					return nil
				}
				if !allowHonor {
					for _, g := range targets {
						st.skippedByCurrency++
						st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启仙盟功勋开关跳过（需 %d 功勋）", g.HonorPrice))
					}
					return nil
				}
				if !unionOpen {
					for _, g := range targets {
						st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "skipped", "仙盟功能尚未开放")
					}
					return nil
				}

				listResp := call(s, protocol.BuildGetStUnionHonorShopListPacket(), protocol.ActionIDStUnionBesiegeHonorShopList)
				if listResp == nil {
					slog.Info("仙盟功勋商店列表无回包", "role_id", s.RoleID())
					return errDaoyuanShopNoResponse
				}
				list, pErr := protocol.ParseStUnionHonorShopList(listResp.Payload)
				if pErr != nil {
					slog.Warn("解析仙盟功勋商店列表失败", "role_id", s.RoleID(), "err", pErr)
					return nil
				}
				st.anyTabResponded = true
				honor := list.Honor
				slog.Info("仙盟功勋商店列表", "role_id", s.RoleID(), "honor", honor, "available", len(list.Available))

				for _, g := range targets {
					if _, canBuy := list.Available[g.ItemID]; !canBuy {
						st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "skipped", "该功勋商品暂不可购买/未解锁")
						continue
					}
					boughtAlready := int32(list.BoughtCount[g.ItemID])
					remain := g.Limit - boughtAlready
					if remain <= 0 {
						st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "done", fmt.Sprintf("限购已买空（%d/%d）", boughtAlready, g.Limit))
						continue
					}
					affordable := honor / g.HonorPrice
					if affordable <= 0 {
						st.pendingNoHonor = true
						st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "blocked", fmt.Sprintf("仙盟功勋不足（当前 %d，需 %d 功勋/份，余 %d）", honor, g.HonorPrice, remain))
						continue
					}

					want := remain
					if want > affordable {
						want = affordable
					}
					boughtHere := int32(0)
					itemBlocked := false
					shopClosed := false
					step := want
					if step > 127 {
						step = 127
					}
					for want > 0 {
						if step > want {
							step = want
						}
						resp := call(s, protocol.BuildBuyStUnionHonorShopItemPacket(g.ShopID, int8(step)), protocol.ActionIDStUnionBesiegeHonorShopBuy)
						if resp == nil {
							break
						}
						code, _, rErr := protocol.ParseBuyStUnionHonorShopResult(resp.Payload)
						if rErr != nil {
							break
						}
						switch code {
						case protocol.HonorShopResultSuccess:
							want -= step
							remain -= step
							boughtHere += step
							st.totalBought += int(step)
							honor -= step * g.HonorPrice
							slog.Info("仙盟功勋商店购买成功",
								"role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID, "name", g.Name,
								"count", step, "honor_price", g.HonorPrice, "honor_left", honor, "remain_after", remain)
						case protocol.HonorShopResultNoEnoughHonor:
							if step > 1 {
								step = 1
								continue
							}
							st.pendingNoHonor = true
							itemBlocked = true
							want = 0
						case protocol.HonorShopResultFunctionNoOpen:
							st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "skipped", "功勋商店功能未开启")
							shopClosed = true
							want = 0
						case protocol.HonorShopResultAlreadyBought:
							remain = 0
							want = 0
						default:
							slog.Info("仙盟功勋商店购买未成功，跳过该商品",
								"role_id", s.RoleID(), "item_id", g.ItemID, "name", g.Name,
								"result", code, "result_text", protocol.HonorShopResultText(code))
							want = 0
						}
					}
					if shopClosed {
						break
					}
					if remain > 0 && (itemBlocked || honor < g.HonorPrice) {
						st.pendingNoHonor = true
						if boughtHere > 0 {
							st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "blocked", fmt.Sprintf("已购 %d 份，余 %d 份功勋不足（%d 功勋/份）", boughtHere, remain, g.HonorPrice))
						} else {
							st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "blocked", fmt.Sprintf("仙盟功勋不足（%d 功勋/份，余 %d）", g.HonorPrice, remain))
						}
					} else if boughtHere > 0 {
						st.addItemProgress("仙盟功勋", g.ItemID, g.Name, "done", fmt.Sprintf("本次购入 %d 份（%d 功勋/份）", boughtHere, g.HonorPrice))
					}
				}
				return nil
			}

			// 仙盟群盟会商店（Mod 258/0 -> 258/1，圣域协议，纯群盟会积分 0 元宝）
			runSixvsixShop := func(s *client.RoleSession, st *daoyuanShopRunState) error {
				var targets []protocol.StUnionSixvsixShopGood
				for _, wantID := range cfg.Items {
					if g, ok := protocol.GetStUnionSixvsixShopGood(wantID); ok {
						targets = append(targets, g)
					}
				}
				if len(targets) == 0 {
					return nil
				}
				if !allowSixvsixScore {
					for _, g := range targets {
						st.skippedByCurrency++
						st.addItemProgress("群盟会商店", g.ItemID, g.Name, "skipped", fmt.Sprintf("未开启群盟会积分开关跳过（需 %d 积分）", g.ScorePrice))
					}
					return nil
				}
				if !unionOpen {
					for _, g := range targets {
						st.addItemProgress("群盟会商店", g.ItemID, g.Name, "skipped", "仙盟功能尚未开放")
					}
					return nil
				}

				listResp := call(s, protocol.BuildGetStUnionSixvsixShopListPacket(), protocol.ActionIDStUnionSixvsixShopList)
				if listResp == nil {
					slog.Info("仙盟群盟会商店列表无回包", "role_id", s.RoleID())
					return errDaoyuanShopNoResponse
				}
				list, pErr := protocol.ParseStUnionSixvsixShopList(listResp.Payload)
				if pErr != nil {
					slog.Warn("解析仙盟群盟会商店列表失败", "role_id", s.RoleID(), "err", pErr)
					return nil
				}
				st.anyTabResponded = true
				score := list.Score
				slog.Info("仙盟群盟会商店列表", "role_id", s.RoleID(), "score", score, "entries", len(list.Entries))

				for _, g := range targets {
					entry, listed := list.Entries[g.ShopID]
					if !listed {
						continue
					}
					remain := g.LimitCount - int32(entry.ExchangedCount)
					if remain <= 0 {
						st.addItemProgress("群盟会商店", g.ItemID, g.Name, "done", fmt.Sprintf("限购已兑空（%d/%d）", entry.ExchangedCount, g.LimitCount))
						continue
					}
					affordable := score / g.ScorePrice
					if affordable <= 0 {
						st.pendingNoSixvsixScore = true
						st.addItemProgress("群盟会商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("群盟会积分不足（当前 %d，需 %d 积分/份，余 %d）", score, g.ScorePrice, remain))
						continue
					}

					want := remain
					if want > affordable {
						want = affordable
					}
					boughtHere := int32(0)
					itemBlocked := false
					itemSkipped := false
					shopClosed := false
					step := want
					for want > 0 {
						if step > want {
							step = want
						}
						resp := call(s, protocol.BuildExchangeStUnionSixvsixShopItemPacket(g.ShopID, int16(step)), protocol.ActionIDStUnionSixvsixShopExchange)
						if resp == nil {
							break
						}
						code, rErr := protocol.ParseExchangeStUnionSixvsixShopResult(resp.Payload)
						if rErr != nil {
							break
						}
						switch code {
						case protocol.SixvsixShopResultSuccess:
							want -= step
							remain -= step
							boughtHere += step
							st.totalBought += int(step)
							score -= step * g.ScorePrice
							slog.Info("仙盟群盟会商店兑换成功",
								"role_id", s.RoleID(), "shop_id", g.ShopID, "item_id", g.ItemID, "name", g.Name,
								"count", step, "score_price", g.ScorePrice, "score_left", score, "remain_after", remain)
						case protocol.SixvsixShopResultNoEnoughScore:
							if step > 1 {
								step = 1
								continue
							}
							st.pendingNoSixvsixScore = true
							itemBlocked = true
							want = 0
						case protocol.SixvsixShopResultFunctionNoOpen:
							st.addItemProgress("群盟会商店", g.ItemID, g.Name, "skipped", "群盟会商店功能未开放")
							shopClosed = true
							want = 0
						case protocol.SixvsixShopResultItemFunctionNoOpen:
							st.addItemProgress("群盟会商店", g.ItemID, g.Name, "skipped", "物品对应功能未开放")
							itemSkipped = true
							want = 0
						case protocol.SixvsixShopResultExchangeCountLimit:
							remain = 0
							want = 0
						default:
							slog.Info("仙盟群盟会商店兑换未成功，跳过该商品",
								"role_id", s.RoleID(), "item_id", g.ItemID, "name", g.Name,
								"result", code, "result_text", protocol.SixvsixShopResultText(code))
							want = 0
						}
					}
					if shopClosed {
						break
					}
					if itemSkipped {
						continue
					}
					if remain > 0 && (itemBlocked || score < g.ScorePrice) {
						st.pendingNoSixvsixScore = true
						if boughtHere > 0 {
							st.addItemProgress("群盟会商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("已兑 %d 份，余 %d 份积分不足（%d 积分/份）", boughtHere, remain, g.ScorePrice))
						} else {
							st.addItemProgress("群盟会商店", g.ItemID, g.Name, "blocked", fmt.Sprintf("群盟会积分不足（%d 积分/份，余 %d）", g.ScorePrice, remain))
						}
					} else if boughtHere > 0 {
						st.addItemProgress("群盟会商店", g.ItemID, g.Name, "done", fmt.Sprintf("本次兑换 %d 份（%d 积分/份）", boughtHere, g.ScorePrice))
					}
				}
				return nil
			}

			// 执行 Phase 2：仙界跨服商店（SOCKETSERVERTOWN=1，按需懒建连并复用同一跨服会话）
			if needCrossServer {
				crossSess := session
				cross, cErr := session.OpenCrossServerSessionWithTimeout(ctx, 4*time.Second)
				if cErr == nil && cross != nil {
					crossSess = cross
					defer cross.Close()
				}
				if needHonor {
					if hErr := runHonorShop(crossSess, &sharedState); hErr != nil && !errors.Is(hErr, errDaoyuanShopNoResponse) {
						return hErr
					}
				}
				if needSixvsix {
					if sErr := runSixvsixShop(crossSess, &sharedState); sErr != nil && !errors.Is(sErr, errDaoyuanShopNoResponse) {
						return sErr
					}
				}
				if needStUnion {
					_ = runStUnionShop(crossSess, call, cfg.Items, true, unionOpen, &sharedState)
				}
				if needAbyss {
					if _, aErr := runAbyssClashShop(ctx, crossSess, call, cfg.Items, true, &sharedState); aErr != nil {
						return aErr
					}
				}
				if needShanhai {
					if _, shErr := runStShanhaiShop(ctx, crossSess, call, cfg.Items, true, &sharedState); shErr != nil {
						return shErr
					}
				}
				if needArenaCrossRetry && crossSess != session {
					if _, arErr := runStArenaShop(ctx, crossSess, call, cfg.Items, true, &sharedState); arErr != nil {
						return arErr
					}
				}
			} else {
				// 即使不需要建连跨服，也对未开启功勋/群盟会但清单命中的商品输出跳过明细
				if !allowHonor {
					_ = runHonorShop(session, &sharedState)
				}
				if !allowSixvsixScore {
					_ = runSixvsixShop(session, &sharedState)
				}
			}

			// 若无需执行任何圣域商店（Mod 132 / 384 / 413 / 534 重试），直接按 Phase 1+2 汇总完成。
			if !needSaintArea {
				return finishSharedState("")
			}

			// Phase 3: 圣域商店（Mod 132 道缘/VIP + Mod 384 圣域竞技场 + Mod 413 圣盟商店 + Mod 534 龙域回退）
			if open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDSaintArea); fErr != nil {
				slog.Info("圣域功能开放状态查询失败，跳过圣域商店", "role_id", session.RoleID(), "err", fErr)
				if sharedState.anyTabResponded {
					return finishSharedState("")
				}
				return nil
			} else if !open {
				slog.Info("圣域功能未开放，跳过圣域商店 (132/384/413 仅圣域提供)",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDSaintArea)
				if sharedState.anyTabResponded {
					return finishSharedState("")
				}
				scheduler.ReportNotOpen(ctx, "圣域功能尚未开放（道缘/圣域竞技场/圣盟商店需先解锁圣域）")
				return nil
			}

			runSaintAreaShops := func(s *client.RoleSession) (int, error) {
				st := sharedState
				st.anyTabResponded = false
				if len(sharedState.progressItems) > 0 {
					st.progressItems = append([]scheduler.ProgressItem(nil), sharedState.progressItems...)
				}
				if needDaoyuanShop {
					for _, spec := range allDaoyuanShopTabs {
						if st.ingotAbort {
							break
						}
						if vipKnown && ps.VIP < spec.needVIP {
							continue
						}
						if st.isVIPDenied(spec.needVIP) {
							continue
						}
						if err := runTab(s, spec, &st); err != nil {
							if errors.Is(err, errDaoyuanShopNoResponse) {
								if !st.anyTabResponded && !allowShengHun && !allowUnionContribute && !needDragonSARetry {
									return st.totalBought, err
								}
								continue
							}
							return st.totalBought, err
						}
					}
				}
				if !st.ingotAbort && allowShengHun {
					if _, ssErr := runSaSuperSportShop(ctx, s, call, cfg.Items, true, dictRepo, &st); ssErr != nil {
						return st.totalBought, ssErr
					}
				}
				if !st.ingotAbort && allowUnionContribute {
					if _, suErr := runSaUnionShop(ctx, s, call, cfg.Items, true, dictRepo, &st); suErr != nil {
						return st.totalBought, suErr
					}
				}
				if !st.ingotAbort && needDragonSARetry && s != session {
					_ = runDragonAreaShop(s, call, cfg.Items, true, &st)
				}
				st.flushSkippedIngotLogs(s.RoleID())
				if !st.anyTabResponded && !sharedState.anyTabResponded {
					return st.totalBought, errDaoyuanShopNoResponse
				}
				if st.ingotAbort {
					return st.totalBought, cooldownUntilDailyReset("商店意外触发元宝校验，停止购买")
				}
				lacks := st.lackList()
				if len(lacks) > 0 {
					summary := fmt.Sprintf("本次购入 %d 份，部分商品%s不足待补买", st.totalBought, strings.Join(lacks, "、"))
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    summary,
						Items:      st.progressItems,
					})
					return st.totalBought, scheduler.NewCooldown(daoyuanShortRetryCooldown, summary)
				}
				summary := fmt.Sprintf("本次购入 %d 份，本周期目标已购齐", st.totalBought)
				if st.totalBought == 0 {
					if st.skippedByCurrency > 0 {
						summary = fmt.Sprintf("符合货币策略的目标已购齐（跳过 %d 项未开启货币商品）", st.skippedByCurrency)
					} else {
						summary = "本周期目标商品已全部购齐"
					}
					slog.Info("商店全部页签符合条件的目标已购齐",
						"role_id", s.RoleID(), "items", cfg.Items,
						"allow_coin", allowCoin, "allow_daoyuan", allowDaoYuan,
						"allow_yellow_jade", allowYellowJade, "allow_honor", allowHonor,
						"allow_sixvsix_score", allowSixvsixScore, "allow_sheng_hun", allowShengHun,
						"allow_abyss_score", allowAbyssScore, "allow_dragon_coin", allowDragonCoin,
						"allow_shanhai_stone", allowShanhaiStone, "allow_arena_exploit", allowArenaExploit,
						"allow_union_contribute", allowUnionContribute, "allow_qizhong_canxiang", allowQizhongCanxiang)
				}
				scheduler.ReportCompleted(ctx, summary, st.progressItems...)
				return st.totalBought, cooldownUntilShopWindow(st.nextLinlangRefreshAt, summary)
			}

			// 圣域协议优先走圣域独立长连接，不可用时回退主服。
			saCtx, saCancel := context.WithTimeout(ctx, 5*time.Second)
			cred, credErr := session.FetchSaintAreaCredentials(saCtx)
			saCancel()
			if credErr == nil {
				sa, openErr := session.OpenSaintAreaSessionWithInfo(ctx, cred)
				if openErr == nil {
					bought, saErr := runSaintAreaShops(sa)
					sa.Close()
					if !errors.Is(saErr, errDaoyuanShopNoResponse) {
						return saErr
					}
					if bought > 0 {
						return scheduler.NewCooldown(30*time.Minute, "圣域商店购买中途无回包")
					}
					slog.Info("圣域商店无回包，改走主服会话", "role_id", session.RoleID())
				}
			}

			_, err = runSaintAreaShops(session)
			if errors.Is(err, errDaoyuanShopNoResponse) {
				if sharedState.anyTabResponded {
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: fmt.Sprintf("主服/跨服商店已完成（已购 %d 份），圣域商店无回包待重试", sharedState.totalBought),
						Items:   sharedState.progressItems,
					})
				}
				return scheduler.NewCooldown(30*time.Minute, "商店无回包")
			}
			return err
		},
	)
}

func hasTargetsInCatalog(items []int32, allowHonor, allowSixvsixScore bool) bool {
	for _, id := range items {
		if allowHonor {
			if _, ok := protocol.GetStUnionHonorShopGood(id); ok {
				return true
			}
		}
		if allowSixvsixScore {
			if _, ok := protocol.GetStUnionSixvsixShopGood(id); ok {
				return true
			}
		}
	}
	return false
}
