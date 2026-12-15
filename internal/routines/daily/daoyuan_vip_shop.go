// 本文件实现精品杂货 VIP5/VIP8 商店每周自动购买 (Mod_StDaoyuanShop_Base, Module 132)。
//
// 执行原则：
//  1. 进入每个 VIP 商店页签 (VIP5=10 / VIP8=11) 时，先通过 132/3 列举商店全部商品与当前剩余库存；
//  2. 逐项匹配：仅当商品同时满足「在 YAML 购买清单中」且「符合货币策略且 0 元宝」且「剩余库存 > 0」时才购买；
//     - 始终按 data/gamedata.db :: daoyuanshop 校验 ingot_price == 0（元宝红线）；
//     - 若配置为 coin_only (仅花铜钱)，即使 YAML 清单包含道缘商品也不购买，仅买 coin_price > 0 && daoyuan_price == 0 的商品；
//  3. 按服务端返回的当前剩余库存 RemainCount 直接发起 132/1(index, RemainCount) 全量购买；
//     若批量购买因道缘不足失败，自动降级为逐个购买，尽量买下当前道缘可负担的份数。
package daily

import (
	"context"
	"errors"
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

// DaoyuanVipShopConfig 控制精品杂货 VIP5/VIP8 商店的购买清单与货币过滤策略。
type DaoyuanVipShopConfig struct {
	// VIP5Items VIP5 页签 (tab=10) 目标道具 ID 列表，按配置顺序优先购买。
	// 为 nil 时使用默认清单 [7089, 6192, 7298]；显式传空切片 []int32{} 表示跳过 VIP5 页签。
	VIP5Items []int32
	// VIP8Items VIP8 页签 (tab=11) 目标道具 ID 列表，按配置顺序优先购买。
	// 为 nil 时使用默认清单 [7089, 6192]；显式传空切片 []int32{} 表示跳过 VIP8 页签。
	VIP8Items []int32
	// CoinOnly 为 true 时仅允许购买纯铜钱档商品 (coin_price > 0 && daoyuan_price == 0)，
	// 即使目标列表中配置了道缘商品也会跳过，必须与 YAML 购买列表同时满足才可购买。
	CoinOnly bool
	// DictRepo 游戏静态数据字典，用于按 Index 校验 daoyuanshop.ingot_price == 0 与货币类型。
	// 为 nil 时回退至 dictionary.Default()。
	DictRepo dictionary.Repository
}

// DefaultDaoyuanVipShopConfig 返回精品杂货 VIP 商店默认策略：
// VIP5 优先天魂自选包、屠魔令，再买神甲晶石；VIP8 购买天魂自选包、屠魔令。
func DefaultDaoyuanVipShopConfig() DaoyuanVipShopConfig {
	return DaoyuanVipShopConfig{
		VIP5Items: []int32{itemTianHunPack, itemTuMoLing, itemShenJiaJingShi},
		VIP8Items: []int32{itemTianHunPack, itemTuMoLing},
	}
}

func normalizeDaoyuanVipShopConfig(cfgs ...DaoyuanVipShopConfig) DaoyuanVipShopConfig {
	def := DefaultDaoyuanVipShopConfig()
	if len(cfgs) == 0 {
		return def
	}
	cfg := cfgs[0]
	if cfg.VIP5Items == nil {
		cfg.VIP5Items = def.VIP5Items
	} else {
		cfg.VIP5Items = dedupePositiveItemIDs(cfg.VIP5Items)
	}
	if cfg.VIP8Items == nil {
		cfg.VIP8Items = def.VIP8Items
	} else {
		cfg.VIP8Items = dedupePositiveItemIDs(cfg.VIP8Items)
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

// errVipShopNoResponse 标记 132 协议在会话上被服务端静默丢弃。
// Module 132 (Mod_StDaoyuanShop) 是圣域专属商店：主服连接对所有 132 动作
// 均不回包，必须优先改走圣域独立会话 (Mod 293)，避免每轮固定产生一次丢包。
var errVipShopNoResponse = errors.New("精品杂货协议无回包")

func cooldownUntilDailyReset(reason string) error {
	d := time.Until(scheduler.NextDailyReset(time.Now()))
	if d < time.Minute {
		d = time.Minute
	}
	return scheduler.NewCooldown(d, reason)
}

type vipShopRunState struct {
	totalBought      int
	pendingNoDaoYuan bool
	minFailedDaoYuan int32
	vipFiveDenied    bool
	vipEightDenied   bool
	ingotAbort       bool
}

// NewDaoyuanVipShopRoutine 构造精品杂货 VIP 商店每周自动购买任务。
func NewDaoyuanVipShopRoutine(cfgs ...DaoyuanVipShopConfig) scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	cfg := normalizeDaoyuanVipShopConfig(cfgs...)

	return scheduler.NewBaseRoutine(
		"daoyuan_vip_shop",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if len(cfg.VIP5Items) == 0 && len(cfg.VIP8Items) == 0 {
				slog.Info("精品杂货 VIP 商店未配置任何购买目标，跳过", "role_id", session.RoleID())
				return nil
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			// 若角色基础属性已同步，先按 VIP 等级过滤无权限的页签，避免无意义的圣域连接。
			ps := session.GetPlayerState()
			vipKnown := session.PlayerStateSynced() || ps.Level > 0 || ps.VIP > 0
			wantVIP5 := len(cfg.VIP5Items) > 0 && (!vipKnown || ps.VIP >= 5)
			wantVIP8 := len(cfg.VIP8Items) > 0 && (!vipKnown || ps.VIP >= 8)
			if !wantVIP5 && !wantVIP8 {
				slog.Info("角色 VIP 等级未达到精品杂货目标页签门槛，跳过",
					"role_id", session.RoleID(), "vip", ps.VIP, "level", ps.Level)
				return nil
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
				slog.Info("圣域功能开放状态查询失败，跳过精品杂货",
					"role_id", session.RoleID(), "err", fErr)
				return nil
			} else if !open {
				slog.Info("圣域功能未开放，跳过精品杂货 (132 仅圣域提供)",
					"role_id", session.RoleID(),
					"function_id", protocol.FunctionIDSaintArea)
				return nil
			}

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
			buyByStock := func(s *client.RoleSession, tab uint8, it protocol.DaoyuanShopItem, meta *dictionary.DaoyuanShopItem, st *vipShopRunState) error {
				remain := it.RemainCount
				if remain <= 0 {
					return nil
				}
				// 单次请求按库存全量买；若因道缘不足失败则降级为单份逐个购买。
				step := remain
				for remain > 0 {
					if step > remain {
						step = remain
					}
					if st.minFailedDaoYuan > 0 && meta.DaoYuanPrice >= st.minFailedDaoYuan {
						st.pendingNoDaoYuan = true
						return nil
					}

					resp := call(s, protocol.BuildDaoyuanShopBuyPacket(it.Index, step), protocol.ActionIDDaoyuanShopBuy)
					if resp == nil {
						return errVipShopNoResponse
					}
					code, pErr := protocol.ParseDaoyuanShopBuyResult(resp.Payload)
					if pErr != nil {
						slog.Warn("解析精品杂货购买回包失败", "role_id", s.RoleID(), "err", pErr)
						return nil
					}

					switch code {
					case protocol.DaoyuanShopResultSuccess:
						remain -= step
						st.totalBought += int(step)
						slog.Info("精品杂货购买成功",
							"role_id", s.RoleID(),
							"vip", tab,
							"index", it.Index,
							"item_id", it.ItemID,
							"name", meta.Name,
							"count", step,
							"daoyuan_price", meta.DaoYuanPrice,
							"coin_price", meta.CoinPrice,
							"remain_after", remain)
					case protocol.DaoyuanShopResultPackFull, protocol.DaoyuanShopResultLinkFatePackFul:
						slog.Warn("精品杂货购买背包已满",
							"role_id", s.RoleID(),
							"result", code,
							"result_text", protocol.DaoyuanShopResultText(code))
						return scheduler.ErrBagFull
					case protocol.DaoyuanShopResultNoDaoYuan:
						if step > 1 {
							// 批量买全额道缘不足，降级为单份购买，尽量买下可负担的数量。
							slog.Info("精品杂货按库存批量购买道缘不足，降级为逐个购买",
								"role_id", s.RoleID(), "vip", tab,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name,
								"try_count", step, "daoyuan_price", meta.DaoYuanPrice)
							step = 1
							continue
						}
						slog.Info("精品杂货道缘不足，跳过当前及更高价位道缘商品",
							"role_id", s.RoleID(), "vip", tab,
							"index", it.Index, "item_id", it.ItemID, "name", meta.Name,
							"daoyuan_price", meta.DaoYuanPrice)
						if meta.DaoYuanPrice > 0 && (st.minFailedDaoYuan == 0 || meta.DaoYuanPrice < st.minFailedDaoYuan) {
							st.minFailedDaoYuan = meta.DaoYuanPrice
						}
						st.pendingNoDaoYuan = true
						return nil
					case protocol.DaoyuanShopResultNoIngot:
						slog.Warn("精品杂货意外返回元宝不足，立即停止以遵守元宝红线",
							"role_id", s.RoleID(), "vip", tab,
							"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
						st.ingotAbort = true
						return nil
					case protocol.DaoyuanShopResultVipTwo, protocol.DaoyuanShopResultVipFive:
						slog.Info("精品杂货购买 VIP 等级不足，跳过 VIP5/VIP8 页签",
							"role_id", s.RoleID(), "vip", tab,
							"item_id", it.ItemID, "result_text", protocol.DaoyuanShopResultText(code))
						st.vipFiveDenied = true
						st.vipEightDenied = true
						return nil
					case protocol.DaoyuanShopResultVipEight:
						slog.Info("精品杂货购买 VIP8 等级不足，跳过 VIP8 页签",
							"role_id", s.RoleID(), "vip", tab,
							"item_id", it.ItemID, "result_text", protocol.DaoyuanShopResultText(code))
						st.vipEightDenied = true
						return nil
					default:
						slog.Info("精品杂货购买未成功，跳过该商品",
							"role_id", s.RoleID(), "vip", tab,
							"index", it.Index, "item_id", it.ItemID, "name", meta.Name,
							"count", step, "result", code, "result_text", protocol.DaoyuanShopResultText(code))
						return nil
					}
				}
				return nil
			}

			// runTab 进入单个 VIP 商店：先 132/3 列举该商店全部商品，再按 YAML 购买清单逐个匹配并校验货币策略后按库存购买。
			runTab := func(s *client.RoleSession, tab uint8, targetItemIDs []int32, st *vipShopRunState) error {
				listResp := call(s, protocol.BuildDaoyuanVipShopListPacket(tab), protocol.ActionIDDaoyuanVipShopList)
				if listResp == nil {
					slog.Info("精品杂货商店列表无回包", "role_id", s.RoleID(), "vip", tab)
					return errVipShopNoResponse
				}
				items, err := protocol.ParseDaoyuanVipShopList(listResp.Payload)
				if err != nil {
					slog.Warn("解析精品杂货商店列表失败", "role_id", s.RoleID(), "vip", tab, "err", err)
					return nil
				}
				slog.Info("精品杂货 VIP 商店列表",
					"role_id", s.RoleID(), "vip", tab, "total_items", len(items), "items", items)

				byItemID := make(map[int32][]protocol.DaoyuanShopItem, len(items))
				for _, it := range items {
					byItemID[it.ItemID] = append(byItemID[it.ItemID], it)
				}

				// 仅遍历 YAML 配置的目标清单（不在清单中的商店商品绝不购买），并逐个叠加货币与库存校验。
				for _, wantID := range targetItemIDs {
					if st.ingotAbort || (tab == protocol.DaoyuanVipShopTabFive && st.vipFiveDenied) ||
						(tab == protocol.DaoyuanVipShopTabEight && st.vipEightDenied) {
						break
					}
					for _, it := range byItemID[wantID] {
						meta, mErr := dictRepo.GetDaoyuanShopItem(int32(it.Index))
						if mErr != nil || meta == nil {
							slog.Warn("精品杂货商品未在字典中登记，为防止误花元宝跳过",
								"role_id", s.RoleID(), "vip", tab,
								"index", it.Index, "item_id", it.ItemID)
							continue
						}
						if meta.IngotPrice > 0 {
							slog.Warn("精品杂货商品需要消耗元宝，违反元宝红线跳过",
								"role_id", s.RoleID(), "vip", tab,
								"index", it.Index, "item_id", it.ItemID,
								"name", meta.Name, "ingot_price", meta.IngotPrice)
							continue
						}
						if meta.DaoYuanPrice <= 0 && meta.CoinPrice <= 0 {
							slog.Warn("精品杂货商品静态定价异常，跳过",
								"role_id", s.RoleID(), "vip", tab,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
							continue
						}
						if cfg.CoinOnly && (meta.DaoYuanPrice > 0 || meta.CoinPrice <= 0) {
							slog.Info("当前区服配置为仅花铜钱 (coin_only)，跳过道缘商品",
								"role_id", s.RoleID(), "vip", tab,
								"index", it.Index, "item_id", it.ItemID,
								"name", meta.Name, "daoyuan_price", meta.DaoYuanPrice)
							continue
						}
						if it.RemainCount <= 0 {
							slog.Debug("精品杂货商品本周库存已清零",
								"role_id", s.RoleID(), "vip", tab,
								"index", it.Index, "item_id", it.ItemID, "name", meta.Name)
							continue
						}
						if err := buyByStock(s, tab, it, meta, st); err != nil {
							return err
						}
						if st.ingotAbort || (tab == protocol.DaoyuanVipShopTabFive && st.vipFiveDenied) ||
							(tab == protocol.DaoyuanVipShopTabEight && st.vipEightDenied) {
							break
						}
					}
				}
				return nil
			}

			runAll := func(s *client.RoleSession) (int, error) {
				var st vipShopRunState
				if wantVIP5 {
					if err := runTab(s, protocol.DaoyuanVipShopTabFive, cfg.VIP5Items, &st); err != nil {
						return st.totalBought, err
					}
				}
				if wantVIP8 && !st.vipEightDenied && !st.ingotAbort {
					if err := runTab(s, protocol.DaoyuanVipShopTabEight, cfg.VIP8Items, &st); err != nil {
						return st.totalBought, err
					}
				}
				if st.ingotAbort {
					return st.totalBought, cooldownUntilDailyReset("精品杂货意外触发元宝校验，停止购买")
				}
				if st.pendingNoDaoYuan {
					return st.totalBought, scheduler.NewCooldown(daoyuanShortRetryCooldown, "精品杂货道缘不足，稍后补买")
				}
				if st.totalBought == 0 {
					slog.Info("精品杂货 VIP 商店本周符合条件的目标已全部购齐",
						"role_id", s.RoleID(),
						"vip5_items", cfg.VIP5Items,
						"vip8_items", cfg.VIP8Items,
						"coin_only", cfg.CoinOnly)
				}
				return st.totalBought, cooldownUntilDailyReset("精品杂货本周目标已购齐，等待次日重置核验")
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
					if !errors.Is(saErr, errVipShopNoResponse) {
						return saErr
					}
					if bought > 0 {
						return scheduler.NewCooldown(30*time.Minute, "圣域精品杂货购买中途无回包")
					}
					slog.Info("圣域精品杂货商店无回包，改走主服会话", "role_id", session.RoleID())
				}
			}

			_, err := runAll(session)
			if errors.Is(err, errVipShopNoResponse) {
				// 圣域不可用且主服也丢包：保留冷却，等待圣域会话恢复。
				return scheduler.NewCooldown(30*time.Minute, "精品杂货商店无回包")
			}
			return err
		},
	)
}
