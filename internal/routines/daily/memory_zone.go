// 本文件实现「回忆之境」(Mod_MemoryZone_Base, Module 526 / 0x020E) 自动化日常玩法。
//
// 抓包基准: huiyizhijing.pcapng (2026-11-28, 主服 TCP 8200)：
//
//	0/69  check_function_open(216) -> 119 开放 / 120 未开放
//	526/1 main_panel []            -> 各分区进度 (Type 3 为三个魔神专区: 486/487/488)
//	526/2 back_panel [zoneType]    -> 伙伴碎片列表 + 今日回溯次数/免费次数/元宝消耗
//	526/4 backtrack  [roleID]      -> 对指定未拥有伙伴执行一次免费回忆
//
// 业务规则：
//   - 每天仅使用免费次数 (today_back_times < daily_free_times && cost_ingot == 0)，严禁消耗元宝；
//   - 按分区 Type 降序优先进入魔神专区 (Type=3)，跳过已拥有伙伴 (have_scrap >= need_scrap)，
//     默认选择第一个未拥有的伙伴执行回忆；
//   - 每日免费次数用尽后返回 scheduler.ErrAttemptsExhausted 熔断至次日重置。
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	memoryZoneRoutineID = "memory_zone"
	memoryZoneTimeout   = 8 * time.Second
)

func formatMemoryZoneAwards(awards []protocol.MemoryZoneAward) string {
	if len(awards) == 0 {
		return ""
	}
	parts := make([]string, 0, len(awards))
	for _, a := range awards {
		parts = append(parts, fmt.Sprintf("%d:%d", a.ItemID, a.ItemNum))
	}
	return strings.Join(parts, ",")
}

// selectMemoryZoneCategories 返回按 Type 降序排列的未集齐分区列表（对齐客户端 sortOn("type", DESCENDING)，
// 三个魔神专区 Type=3 排在最前）。
func selectMemoryZoneCategories(cats []protocol.MemoryZoneCategory) []protocol.MemoryZoneCategory {
	pending := make([]protocol.MemoryZoneCategory, 0, len(cats))
	for _, c := range cats {
		if c.MaxNum <= 0 || c.HaveNum < c.MaxNum {
			pending = append(pending, c)
		}
	}
	sort.SliceStable(pending, func(i, j int) bool {
		return pending[i].Type > pending[j].Type
	})
	return pending
}

// selectFirstUnownedPartner 从伙伴列表中选择第一个未拥有的伙伴；全部已拥有返回 false。
func selectFirstUnownedPartner(partners []protocol.MemoryZonePartner) (protocol.MemoryZonePartner, bool) {
	for _, p := range partners {
		if !p.Owned() {
			return p, true
		}
	}
	return protocol.MemoryZonePartner{}, false
}

// NewMemoryZoneRoutine 构造「回忆之境」每日免费回忆任务。
func NewMemoryZoneRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		memoryZoneRoutineID,
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			caller := kit.NewCaller(ctx, session, memoryZoneTimeout)

			// 1. 拉取主面板，获取各分区收集进度。
			mainResp, err := caller.CallResync(
				protocol.BuildMemoryZoneMainPanelPacket(),
				protocol.ActionIDMemoryZoneMainPanel,
			)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if session.State() != client.StateActive {
					return client.ErrNotConnected
				}
				return scheduler.HandleSilentDropCtx(ctx, session, memoryZoneRoutineID, 3,
					30*time.Minute, "回忆之境主面板无回包")
			}

			mainPanel, err := protocol.ParseMemoryZoneMainPanel(mainResp.Payload)
			if err != nil {
				slog.Warn("回忆之境主面板解析失败", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(10*time.Minute, "回忆之境主面板解析失败")
			}
			if mainPanel.Result != protocol.MemoryZoneResultSuccess {
				return handleMemoryZoneResultError(ctx, session, protocol.ActionIDMemoryZoneMainPanel, mainPanel.Result, 0)
			}

			categories := selectMemoryZoneCategories(mainPanel.Categories)
			if len(categories) == 0 {
				slog.Info("回忆之境所有分区伙伴均已拥有，跳过本轮", "role_id", session.RoleID())
				return scheduler.ErrConditionNotMet
			}
			// 记录主面板结构，便于区分“服务端只返回部分分区”“伙伴已集齐”与
			// “分区面板请求被丢弃”三类情况（2026-12-04 排查 526/2 连续无回包）。
			panels := make([]string, 0, len(mainPanel.Categories))
			for _, c := range mainPanel.Categories {
				panels = append(panels, fmt.Sprintf("type%d:%d/%d", c.Type, c.HaveNum, c.MaxNum))
			}
			pending := make([]int32, 0, len(categories))
			for _, c := range categories {
				pending = append(pending, c.Type)
			}
			slog.Info("回忆之境主面板分区",
				"role_id", session.RoleID(),
				"panels", strings.Join(panels, ","),
				"pending_types", pending)

			// 2. 按分区 Type 降序遍历：每个分区（魔神伙伴/活动伙伴/活动伙伴轮）
			//    各有独立的每日免费回溯次数，应各用一次，不能只回溯第一个分区就整体结束。
			doneBacktracks := 0
			freeExhausted := true
			usableFreeLeft := false
			// recovered 保证同一轮只重建一次会话后重试，避免在服务端确实
			// 不再接受该请求时反复拆连接。
			recovered := false
			for _, cat := range categories {
				if jitter != nil {
					_ = jitter.Wait(ctx)
				}
				backResp, err := caller.CallResync(
					protocol.BuildMemoryZoneBackPanelPacket(cat.Type),
					protocol.ActionIDMemoryZoneBackPanel,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					if session.State() != client.StateActive {
						return client.ErrNotConnected
					}
					// 526/2 是带参请求：老会话上会被服务端静默丢弃，而空参的
					// 526/1 仍然正常（2026-12-04/05 实测 0/69 探测无回包时
					// 紧随其后的 526/2 必丢）。按 routine-spec「老会话发生
					// 静默丢包」的边界，重建连接后用新连接重试一次。
					if !recovered {
						recovered = true
						slog.Info("回忆之境分区面板无回包，重建会话后重试",
							"role_id", session.RoleID(), "zone_type", cat.Type)
						if rErr := session.EnsureFreshConnection(ctx, 0); rErr != nil {
							return rErr
						}
						// 新连接的服务端 PrevAct 链从零开始：先拉一次主面板，
						// 再请求该分区，避免带参请求再次因尾链不匹配被丢弃。
						// 首包锚点取握手后最近收到的网关动作（官方抓包中登录后
						// 首个请求的 PrevAct 正是最近一条推送）。
						seed := protocol.BuildMemoryZoneMainPanelPacket()
						if anchor := session.LastRxActionID(); anchor != 0 {
							seed = protocol.NewPacketWithExplicitPrevAct(
								protocol.ActionIDMemoryZoneMainPanel, nil, anchor)
						}
						if _, mErr := caller.CallResync(
							seed,
							protocol.ActionIDMemoryZoneMainPanel,
						); mErr != nil {
							slog.Info("回忆之境重建会话后主面板仍无回包",
								"role_id", session.RoleID(), "err", mErr)
						}
						backResp, err = caller.CallResync(
							protocol.BuildMemoryZoneBackPanelPacket(cat.Type),
							protocol.ActionIDMemoryZoneBackPanel,
						)
					}
					if err != nil {
						// 记录尾链与会话上下文，供区分“服务端丢包波”与“该请求需要
						// 特定 PrevAct/新鲜会话”（2026-12-04/05 526/2 zone=3 多次无回包）。
						age := time.Duration(0)
						if since := session.ConnectionSince(); !since.IsZero() {
							age = time.Since(since)
						}
						slog.Info("回忆之境分区面板请求无回包",
							"role_id", session.RoleID(), "zone_type", cat.Type, "err", err,
							"session_age", age.Round(time.Second),
							"last_sent", fmt.Sprintf("0x%08X", session.LastActionID()),
							"last_ack", fmt.Sprintf("0x%08X", session.LastAckActionID()),
							"last_rx", fmt.Sprintf("0x%08X", session.LastRxActionID()))
						return scheduler.HandleSilentDropCtx(ctx, session, memoryZoneRoutineID, 3,
							30*time.Minute, fmt.Sprintf("回忆之境分区面板无回包(zone=%d)", cat.Type))
					}
				}

				backPanel, err := protocol.ParseMemoryZoneBackPanel(backResp.Payload)
				if err != nil {
					slog.Warn("回忆之境分区面板解析失败", "role_id", session.RoleID(),
						"zone_type", cat.Type, "err", err)
					return scheduler.NewCooldown(10*time.Minute, "回忆之境分区面板解析失败")
				}
				if backPanel.Result != protocol.MemoryZoneResultSuccess {
					return handleMemoryZoneResultError(ctx, session, protocol.ActionIDMemoryZoneBackPanel, backPanel.Result, 0)
				}

				// 严格 0 元宝约束：该分区免费次数已用完或需消耗元宝时，
				// 跳过本分区，继续检查其它分区（每个分区有独立的免费次数）。
				if !backPanel.HasFreeBacktrack() {
					slog.Info("回忆之境当前分区免费次数已用尽，检查下一分区",
						"role_id", session.RoleID(),
						"zone_type", cat.Type,
						"today_back_times", backPanel.TodayBackTimes,
						"daily_free_times", backPanel.DailyFreeTimes,
						"cost_ingot", backPanel.CostIngot)
					continue
				}
				freeExhausted = false

				target, ok := selectFirstUnownedPartner(backPanel.Partners)
				if !ok {
					slog.Info("回忆之境当前分区伙伴均已拥有，检查下一分区",
						"role_id", session.RoleID(), "zone_type", cat.Type)
					continue
				}

				// 3. 对选中的第一个未拥有伙伴执行一次免费回忆。
				if jitter != nil {
					_ = jitter.Wait(ctx)
				}
				btResp, err := caller.CallResync(
					protocol.BuildMemoryZoneBacktrackPacket(target.RoleID),
					protocol.ActionIDMemoryZoneBacktrack,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					if session.State() != client.StateActive {
						return client.ErrNotConnected
					}
					return scheduler.HandleSilentDropCtx(ctx, session, memoryZoneRoutineID, 3,
						30*time.Minute, "回忆之境回溯请求无回包")
				}

				bt, err := protocol.ParseMemoryZoneBacktrack(btResp.Payload)
				if err != nil {
					slog.Warn("回忆之境回溯回包解析失败", "role_id", session.RoleID(),
						"partner_role_id", target.RoleID, "err", err)
					return scheduler.NewCooldown(10*time.Minute, "回忆之境回溯回包解析失败")
				}
				if bt.Result != protocol.MemoryZoneResultSuccess {
					return handleMemoryZoneResultError(ctx, session, protocol.ActionIDMemoryZoneBacktrack, bt.Result, target.RoleID)
				}

				// 业务成功，清零静默丢包计数并校验副作用是否生效。
				scheduler.ResetSilentDropsCtx(ctx, session, memoryZoneRoutineID)

				newHaveScrap := target.HaveScrap
				newNeedScrap := target.NeedScrap
				for _, p := range bt.Partners {
					if p.RoleID == target.RoleID {
						newHaveScrap = p.HaveScrap
						newNeedScrap = p.NeedScrap
						break
					}
				}
				progressed := bt.TodayBackTimes > backPanel.TodayBackTimes ||
					newHaveScrap > target.HaveScrap ||
					len(bt.Awards) > 0
				if !progressed {
					slog.Warn("回忆之境回溯返回成功但次数/碎片/奖励均未变化，按异常冷却",
						"role_id", session.RoleID(),
						"zone_type", cat.Type,
						"partner_role_id", target.RoleID,
						"today_back_times", bt.TodayBackTimes,
						"have_scrap", newHaveScrap)
					return scheduler.NewCooldown(30*time.Minute, "回忆之境回溯无实际生效")
				}

				slog.Info("回忆之境回溯成功",
					"role_id", session.RoleID(),
					"zone_type", cat.Type,
					"partner_role_id", target.RoleID,
					"scrap", fmt.Sprintf("%d->%d/%d", target.HaveScrap, newHaveScrap, newNeedScrap),
					"awards", formatMemoryZoneAwards(bt.Awards),
					"today_back_times", bt.TodayBackTimes,
					"next_cost_ingot", bt.CostIngot)

				// 本分区免费次数已用完（或下次需元宝）：继续处理下一个分区，
				// 不要整体熔断——魔神/活动/活动伙伴轮各自有独立免费次数。
				doneBacktracks++
				if bt.CostIngot == 0 && bt.TodayBackTimes < backPanel.DailyFreeTimes {
					usableFreeLeft = true
				}
			}

			if usableFreeLeft {
				slog.Info("回忆之境仍有可用免费回溯，下一轮继续",
					"role_id", session.RoleID(), "backtracks", doneBacktracks)
				return nil
			}
			if doneBacktracks > 0 {
				slog.Info("回忆之境本轮免费回溯完成，熔断至次日重置",
					"role_id", session.RoleID(), "backtracks", doneBacktracks)
				return scheduler.ErrAttemptsExhausted
			}
			if freeExhausted {
				slog.Info("回忆之境所有分区今日免费次数已用尽，熔断至次日重置",
					"role_id", session.RoleID())
				return scheduler.ErrAttemptsExhausted
			}
			slog.Info("回忆之境暂无可回忆的未拥有伙伴，跳过本轮", "role_id", session.RoleID())
			return scheduler.ErrConditionNotMet
		},
		// 开放判据只用 0/69 check_function_open(216)：2026-12-03 探针实测
		// s1(123 级) 返回 TRUE(119) 且 526/1 主面板正常回包。数据字典
		// functions.open_level=405 并非玩家等级门槛，按它做 WithMinLevel 会
		// 把能玩的账号全部跳过（回忆之境“没有生效”的根因）。
		//
		// 0/69 在服务端繁忙时会被间歇性静默丢弃（2026-12-03 15:20-16:20
		// 三个角色各出现多次），普通模式下会把整个玩法误判为不可用并累计
		// 6 小时熔断；本玩法的业务首包 526/1 本身就是只读面板，足以判断
		// 开放状态，因此探测失败时按尽力模式继续。
		scheduler.WithFunctionIDBestEffort(protocol.FunctionIDMemoryZone),
	)
}

func handleMemoryZoneResultError(
	ctx context.Context,
	session *client.RoleSession,
	actionID uint32,
	result uint8,
	partnerRoleID int32,
) error {
	switch result {
	case protocol.MemoryZoneResultMaxTimes:
		scheduler.ResetSilentDropsCtx(ctx, session, memoryZoneRoutineID)
		slog.Info("回忆之境今日回溯次数已满，熔断至次日重置",
			"routine", memoryZoneRoutineID,
			"role_id", session.RoleID(),
			"action", fmt.Sprintf("0x%08X", actionID),
			"result_code", result)
		return scheduler.ErrAttemptsExhausted
	case protocol.MemoryZoneResultNoIngot:
		scheduler.ResetSilentDropsCtx(ctx, session, memoryZoneRoutineID)
		slog.Info("回忆之境需要元宝，停止执行并等待次日免费次数重置",
			"routine", memoryZoneRoutineID,
			"role_id", session.RoleID(),
			"action", fmt.Sprintf("0x%08X", actionID),
			"result_code", result)
		return scheduler.ErrAttemptsExhausted
	default:
		slog.Warn("回忆之境业务失败",
			"routine", memoryZoneRoutineID,
			"role_id", session.RoleID(),
			"action", fmt.Sprintf("0x%08X", actionID),
			"partner_role_id", partnerRoleID,
			"result_code", result,
			"result_text", protocol.MemoryZoneResultText(result))
		return scheduler.NewCooldown(time.Hour, fmt.Sprintf("回忆之境返回失败码 %d", result))
	}
}
