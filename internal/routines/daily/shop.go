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

// ShopConfig 控制通用商店 (shop) 的统一购买清单与货币过滤策略。
type ShopConfig struct {
	// Items 统一目标道具 ID 列表（不分商店页签），按配置顺序优先购买。
	// 为 nil 时使用默认清单 [7089, 6192, 7298] (天魂自选包/屠魔令/神甲晶石)；
	// 显式传空切片 []int32{} 表示不购买任何商品。
	Items []int32
	// CoinOnly 为 true 时仅允许购买纯铜钱档商品 (coin_price > 0 && daoyuan_price == 0)，
	// 即使目标列表中包含道缘商品也会跳过（必须与 Items 清单同时满足才可购买）。
	CoinOnly bool
	// DictRepo 游戏静态数据字典，用于补齐普通商店 item_id 并校验 ingot_price == 0 与货币类型。
	// 为 nil 时回退至 dictionary.Default()。
	DictRepo dictionary.Repository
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

type daoyuanShopSkippedIngot struct {
	shop       string
	index      int8
	itemID     int32
	name       string
	ingotPrice int32
}

type daoyuanShopRunState struct {
	totalBought      int
	skippedCoinOnly  int
	anyTabResponded  bool
	pendingNoDaoYuan bool
	minFailedDaoYuan int32
	deniedMinVIP     int // >0 表示该 VIP 及以上商店被服务端拒绝，跳过后续高 VIP 页签
	ingotAbort       bool
	hasNonIngot      map[int32]bool
	skippedIngot     []daoyuanShopSkippedIngot
	progressItems    []scheduler.ProgressItem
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
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			dictRepo := cfg.DictRepo
			if dictRepo == nil {
				dictRepo = dictionary.Default()
			}
			if dictRepo == nil {
				slog.Warn("道缘商店字典未就绪，为遵守元宝红线跳过购买", "role_id", session.RoleID())
				return nil
			}

			// Module 132 是圣域专属协议；圣域功能未开放时 (如低等级角色)
			// 主服同样静默丢弃，直接跳过，避免每轮空等 8 秒。
			if open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDSaintArea); fErr != nil {
				slog.Info("圣域功能开放状态查询失败，跳过道缘商店",
					"role_id", session.RoleID(), "err", fErr)
				return nil
			} else if !open {
				scheduler.ReportNotOpen(ctx, "圣域功能尚未开放（道缘/VIP 商店需先解锁圣域）")
				slog.Info("圣域功能未开放，跳过道缘商店 (132 仅圣域提供)",
					"role_id", session.RoleID(),
					"function_id", protocol.FunctionIDSaintArea)
				return nil
			}

			ps := session.GetPlayerState()
			vipKnown := session.PlayerStateSynced() || ps.Level > 0 || ps.VIP > 0

			caller := kit.NewCaller(ctx, session, callTimeout)
			call := func(s *client.RoleSession, pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.CallOn(s, pkt, act)
				if err != nil {
					slog.Info("道缘商店协议无回包", "role_id", s.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}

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
						if cfg.CoinOnly && (meta.DaoYuanPrice > 0 || meta.CoinPrice <= 0) {
							st.skippedCoinOnly++
							st.addItemProgress(spec.name, it.ItemID, meta.Name, "skipped", fmt.Sprintf("仅花铜钱模式跳过（需道源 %d）", meta.DaoYuanPrice))
							slog.Info("当前区服配置为仅花铜钱 (coin_only)，跳过道缘商品",
								"role_id", s.RoleID(), "shop", spec.name,
								"index", it.Index, "item_id", it.ItemID,
								"name", meta.Name, "daoyuan_price", meta.DaoYuanPrice)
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

			runAll := func(s *client.RoleSession) (int, error) {
				var st daoyuanShopRunState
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
							// 若某页签无回包且迄今尚无任何页签响应，提前结束以便回退或冷却；
							// 若已有其他页签正常响应，则仅跳过该无回包页签，继续后续商店。
							if !st.anyTabResponded {
								return st.totalBought, err
							}
							continue
						}
						return st.totalBought, err
					}
				}
				st.flushSkippedIngotLogs(s.RoleID())
				if !st.anyTabResponded {
					return st.totalBought, errDaoyuanShopNoResponse
				}
				if st.ingotAbort {
					return st.totalBought, cooldownUntilDailyReset("道缘商店意外触发元宝校验，停止购买")
				}
				if st.pendingNoDaoYuan {
					summary := fmt.Sprintf("本次购入 %d 份，部分商品道源不足待补买", st.totalBought)
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    summary,
						Items:      st.progressItems,
					})
					return st.totalBought, scheduler.NewCooldown(daoyuanShortRetryCooldown, summary)
				}
				summary := fmt.Sprintf("本次购入 %d 份，本周期目标已购齐", st.totalBought)
				if st.totalBought == 0 {
					if st.skippedCoinOnly > 0 {
						summary = fmt.Sprintf("符合铜钱策略的目标已购齐（跳过 %d 项道源商品）", st.skippedCoinOnly)
					} else {
						summary = "本周期目标商品已全部购齐"
					}
					slog.Info("商店全部页签符合条件的目标已购齐",
						"role_id", s.RoleID(),
						"items", cfg.Items,
						"coin_only", cfg.CoinOnly)
				}
				scheduler.ReportCompleted(ctx, summary, st.progressItems...)
				return st.totalBought, cooldownUntilDailyReset(summary)
			}

			// Module 132 是圣域专属协议，优先在圣域会话执行；圣域不可用时
			// 才回退主服（主服大概率静默丢包）。
			// 注意：凭据申请可用短超时；圣域会话本身必须绑定长生命周期 ctx，
			// 若把短超时 ctx 传给 OpenSaintAreaSession，超时后会话会被立即关闭。
			saCtx, saCancel := context.WithTimeout(ctx, 5*time.Second)
			cred, credErr := session.FetchSaintAreaCredentials(saCtx)
			saCancel()
			if credErr == nil {
				sa, openErr := session.OpenSaintAreaSessionWithInfo(ctx, cred)
				if openErr == nil {
					bought, saErr := runAll(sa)
					sa.Close()
					if !errors.Is(saErr, errDaoyuanShopNoResponse) {
						return saErr
					}
					if bought > 0 {
						return scheduler.NewCooldown(30*time.Minute, "圣域道缘商店购买中途无回包")
					}
					slog.Info("圣域道缘商店无回包，改走主服会话", "role_id", session.RoleID())
				}
			}

			_, err := runAll(session)
			if errors.Is(err, errDaoyuanShopNoResponse) {
				// 圣域不可用且主服也丢包：保留冷却，等待圣域会话恢复。
				return scheduler.NewCooldown(30*time.Minute, "道缘商店无回包")
			}
			return err
		},
	)
}
