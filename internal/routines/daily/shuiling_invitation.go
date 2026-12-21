// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「水灵邀约 · 赠礼水灵」(Mod_ShuilingInvitation_Base, Module 676)：
//   - 功能开放门控：FunctionID 253 (ShuiLingInvitation)，按服务端实际开放态探测（不设硬编码等级门槛）；
//   - 拉取 676/0 主面板获取阶段、当前好感度、可赠道具列表与今日剩余赠礼次数；
//   - 按用户配置的道具清单 Items（优先顺序）自动选择未触及保留线的非元宝道具调用 676/2 赠送，
//     前一项不足或触及保留线时自动顺延下一项；默认留空仅观察不消耗任何道具；
//   - 严守 0 元宝红线，绝不消耗元宝或未授权的道具。
package daily

import (
	"context"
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

// ShuilingInvitationConfig 水灵邀约赠礼策略配置。
type ShuilingInvitationConfig struct {
	// Items 允许赠送的道具 ID 列表（按顺序优先赠送；留空 [] 表示仅查询面板不赠礼）。
	Items []int32
	// MaxFavorability 好感度目标上限（<=0 按官方 4 阶上限 800 计算）。
	MaxFavorability int32
	// ReserveCount 通用最低保留数量（适用于所有配置道具，低于 保留量+单次消耗 时跳过并尝试下一项）。
	ReserveCount int64
	// ItemReserves 按道具 ID 单独指定的最低保留数量（优先级高于 ReserveCount）。
	ItemReserves map[int32]int64

	// AllowYellowJade 兼容旧版单开关配置：仅当 Items==nil 且本开关为 true 时自动映射为 [347]。
	AllowYellowJade bool
	// ReserveYellowJade 兼容旧版黄玉牌保留线：当 ItemReserves[347] 未配置时生效。
	ReserveYellowJade int64

	// DictRepo 可选只读游戏字典（用于日志与进度明细显示道具中文名与元宝防线校验）。
	DictRepo dictionary.Repository
}

// DefaultShuilingInvitationConfig 返回默认安全配置（默认道具清单为空，不消耗任何道具，需显式配置）。
func DefaultShuilingInvitationConfig() ShuilingInvitationConfig {
	return ShuilingInvitationConfig{
		Items:           nil,
		MaxFavorability: protocol.ShuilingMaxFavorability,
		ReserveCount:    0,
	}
}

func (c ShuilingInvitationConfig) effectiveMaxFavorability() int32 {
	if c.MaxFavorability > 0 {
		return c.MaxFavorability
	}
	return protocol.ShuilingMaxFavorability
}

func (c ShuilingInvitationConfig) effectiveItems() []int32 {
	if c.Items != nil {
		out := make([]int32, 0, len(c.Items))
		seen := make(map[int32]struct{}, len(c.Items))
		for _, id := range c.Items {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
		return out
	}
	if c.AllowYellowJade {
		return []int32{protocol.ItemIDYellowJade}
	}
	return nil
}

func (c ShuilingInvitationConfig) effectiveReserve(itemID int32) int64 {
	if c.ItemReserves != nil {
		if v, ok := c.ItemReserves[itemID]; ok && v >= 0 {
			return v
		}
	}
	if itemID == protocol.ItemIDYellowJade && c.ReserveYellowJade > 0 {
		return c.ReserveYellowJade
	}
	if c.ReserveCount > 0 {
		return c.ReserveCount
	}
	return 0
}

// NewShuilingInvitationRoutine 构造水灵邀约赠礼任务。
func NewShuilingInvitationRoutine(cfgs ...ShuilingInvitationConfig) scheduler.ActivityRoutine {
	const (
		callTimeout   = 6 * time.Second
		maxLoopSafety = 50
	)
	cfg := DefaultShuilingInvitationConfig()
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}

	itemName := func(id int32) string {
		if cfg.DictRepo != nil {
			if meta, err := cfg.DictRepo.GetItem(int(id)); err == nil && meta != nil && meta.Name != "" {
				return meta.Name
			}
		}
		if known := protocol.KnownShuilingGiftName(id); known != "" {
			return known
		}
		return fmt.Sprintf("道具#%d", id)
	}

	isForbidden := func(id int32) bool {
		return protocol.IsShuilingForbiddenIngotItem(id, itemName(id))
	}

	rawTargets := cfg.effectiveItems()
	targetItems := make([]int32, 0, len(rawTargets))
	targetOrder := make(map[int32]int, len(rawTargets))
	for _, id := range rawTargets {
		if isForbidden(id) {
			continue
		}
		targetOrder[id] = len(targetItems) + 1
		targetItems = append(targetItems, id)
	}

	formatTargetList := func() string {
		if len(targetItems) == 0 {
			return "无（仅查询）"
		}
		parts := make([]string, 0, len(targetItems))
		for _, id := range targetItems {
			parts = append(parts, fmt.Sprintf("%s(%d)", itemName(id), id))
		}
		return strings.Join(parts, " > ")
	}

	buildPanelProgressItems := func(
		panel *protocol.ShuilingMainPanelInfo,
		sentByItem map[int32]int,
		costByItem map[int32]int64,
		blockedByItem map[int32]string,
	) []scheduler.ProgressItem {
		items := make([]scheduler.ProgressItem, 0, len(panel.Items)+len(targetItems)+1)
		items = append(items, scheduler.ProgressItem{
			Key:    "overview",
			Label:  fmt.Sprintf("水灵阶段 %d/%d · 好感度 %d/%d", panel.Stage, panel.MaxStage, panel.Favorability, cfg.effectiveMaxFavorability()),
			Status: "done",
			Detail: fmt.Sprintf("智谋 %d · 今日已赠 %d/%d 次 · 配置顺序：%s", panel.WisdomValue, panel.SendTimes, panel.MaxSendTimes, formatTargetList()),
		})

		panelByID := make(map[int32]protocol.ShuilingFavorabilityItem, len(panel.Items))
		for _, it := range panel.Items {
			panelByID[it.ItemID] = it
		}

		// 先按配置优先级顺序展示已配置道具，便于抽屉一眼看清生效项与顺延状态
		emitted := make(map[int32]bool, len(targetItems))
		for idx, id := range targetItems {
			emitted[id] = true
			priorityTag := fmt.Sprintf("#%d ", idx+1)
			resv := cfg.effectiveReserve(id)
			it, exists := panelByID[id]
			if !exists {
				items = append(items, scheduler.ProgressItem{
					Key:    fmt.Sprintf("item_%d", id),
					Label:  fmt.Sprintf("%s%s (#%d)", priorityTag, itemName(id), id),
					Status: "skipped",
					Detail: "当前服务端可赠列表中未包含该道具",
				})
				continue
			}

			sent := sentByItem[id]
			cost := costByItem[id]
			blockReason := blockedByItem[id]
			st := "done"
			note := "已启用赠礼"
			if sent > 0 {
				note = fmt.Sprintf("本轮已赠 %d 次（耗 %d）", sent, cost)
				if blockReason != "" {
					note += " · " + blockReason
				}
			} else if blockReason != "" {
				st = "blocked"
				note = blockReason
			}
			if resv > 0 {
				note += fmt.Sprintf(" · 保留线 %d", resv)
			}
			items = append(items, scheduler.ProgressItem{
				Key:    fmt.Sprintf("item_%d", id),
				Label:  fmt.Sprintf("%s%s (#%d)", priorityTag, itemName(id), id),
				Status: st,
				Detail: fmt.Sprintf("持有 %d · 每次耗 %d (+%d好感) · %s", it.ItemNum, it.DecreaseCount, it.AddFavorability, note),
			})
		}

		// 其余面板可赠道具按服务端原序展示（供用户参考库存与好感性价比）
		for _, it := range panel.Items {
			if emitted[it.ItemID] {
				continue
			}
			items = append(items, scheduler.ProgressItem{
				Key:    fmt.Sprintf("item_%d", it.ItemID),
				Label:  fmt.Sprintf("%s (#%d)", itemName(it.ItemID), it.ItemID),
				Status: "skipped",
				Detail: fmt.Sprintf("持有 %d · 每次耗 %d (+%d好感) · 未勾选", it.ItemNum, it.DecreaseCount, it.AddFavorability),
			})
		}
		return items
	}

	return scheduler.NewBaseRoutine(
		"shuiling_invitation",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}

			caller := kit.NewCaller(ctx, session, callTimeout)
			fetchPanel := func() (*protocol.ShuilingMainPanelInfo, error) {
				resp, err := caller.Call(
					protocol.BuildShuilingMainPanelInfoPacket(),
					protocol.ActionIDShuilingMainPanelInfo,
				)
				if err != nil {
					return nil, err
				}
				return protocol.ParseShuilingMainPanelInfo(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("水灵邀约面板查询无回包，视为尚未开放或暂不可用",
					"role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "水灵邀约面板无回包（可能尚未开放）")
				return nil
			}

			// 若服务端返回全零空面板（无阶段、无道具、无次数上限），说明该角色尚未解锁水灵邀约
			if panel.Stage <= 0 && panel.MaxStage <= 0 && len(panel.Items) == 0 && panel.MaxSendTimes <= 0 {
				slog.Info("水灵邀约返回空面板，判定尚未开放", "role_id", session.RoleID())
				scheduler.ReportNotOpen(ctx, "水灵邀约尚未开放")
				return nil
			}

			maxFav := cfg.effectiveMaxFavorability()
			panelByID := make(map[int32]protocol.ShuilingFavorabilityItem, len(panel.Items))
			itemDescParts := make([]string, 0, len(panel.Items))
			for _, it := range panel.Items {
				panelByID[it.ItemID] = it
				itemDescParts = append(itemDescParts, fmt.Sprintf("%s(%d):持有%d/耗%d/+%d好感",
					itemName(it.ItemID), it.ItemID, it.ItemNum, it.DecreaseCount, it.AddFavorability))
			}

			slog.Info("水灵邀约面板",
				"role_id", session.RoleID(),
				"stage", panel.Stage,
				"max_stage", panel.MaxStage,
				"favorability", panel.Favorability,
				"target_favorability", maxFav,
				"wisdom_value", panel.WisdomValue,
				"is_invite", panel.IsInvite,
				"send_times", panel.SendTimes,
				"max_send_times", panel.MaxSendTimes,
				"configured_items", formatTargetList(),
				"reserve_count", cfg.ReserveCount,
				"items", strings.Join(itemDescParts, "; "),
			)

			// 1. 已达目标好感度上限
			if panel.Favorability >= maxFav {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("水灵好感度已达标 (%d/%d)，无需继续赠礼", panel.Favorability, maxFav),
					Items:      buildPanelProgressItems(panel, nil, nil, nil),
				})
				return nil
			}

			// 2. 今日赠送次数已达上限
			if panel.MaxSendTimes > 0 && panel.SendTimes >= panel.MaxSendTimes {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("今日水灵赠礼次数已用完 (%d/%d)，当前好感度 %d/%d", panel.SendTimes, panel.MaxSendTimes, panel.Favorability, maxFav),
					Items:      buildPanelProgressItems(panel, nil, nil, nil),
				})
				return nil
			}

			// 3. 未配置任何可赠道具（默认安全观察模式）
			if len(targetItems) == 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("未配置赠礼道具（仅查看，好感度 %d/%d · 今日 %d/%d · 可选 %d 种道具）", panel.Favorability, maxFav, panel.SendTimes, panel.MaxSendTimes, len(panel.Items)),
					Items:      buildPanelProgressItems(panel, nil, nil, nil),
				})
				return nil
			}

			// 4. 按优先级顺序循环赠送配置道具，前一项不足或触及保留线时自动顺延下一项
			remainingTimes := int(panel.MaxSendTimes - panel.SendTimes)
			if panel.MaxSendTimes <= 0 {
				remainingTimes = maxLoopSafety
			}
			if remainingTimes > maxLoopSafety {
				remainingTimes = maxLoopSafety
			}

			curFav := panel.Favorability
			curNums := make(map[int32]int64, len(panel.Items))
			for _, it := range panel.Items {
				curNums[it.ItemID] = it.ItemNum
			}
			exhausted := make(map[int32]bool, len(targetItems))
			blockedByItem := make(map[int32]string, len(targetItems))
			sentByItem := make(map[int32]int, len(targetItems))
			costByItem := make(map[int32]int64, len(targetItems))
			sentOrder := make([]int32, 0, len(targetItems))

			pickNextItem := func() (protocol.ShuilingFavorabilityItem, int64, bool) {
				for _, id := range targetItems {
					if exhausted[id] || isForbidden(id) {
						continue
					}
					entry, exists := panelByID[id]
					if !exists {
						exhausted[id] = true
						blockedByItem[id] = "当前面板未提供该道具"
						continue
					}
					cost := entry.DecreaseCount
					if cost <= 0 {
						cost = 1
					}
					resv := cfg.effectiveReserve(id)
					if curNums[id]-cost < resv {
						exhausted[id] = true
						if resv > 0 {
							blockedByItem[id] = fmt.Sprintf("触及保留线（持有 %d / 耗 %d / 保留 %d）", curNums[id], cost, resv)
						} else {
							blockedByItem[id] = fmt.Sprintf("库存不足（持有 %d / 需 %d）", curNums[id], cost)
						}
						continue
					}
					return entry, cost, true
				}
				return protocol.ShuilingFavorabilityItem{}, 0, false
			}

			sentCount := 0
			var totalFavGain int32
			stopReason := ""
			hardAbort := false

			for sentCount < remainingTimes {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if curFav >= maxFav {
					stopReason = "已达好感度目标上限"
					break
				}
				entry, costPerGift, ok := pickNextItem()
				if !ok {
					if sentCount == 0 {
						stopReason = "已配置道具库存不足或触及保留线"
					} else {
						stopReason = "其余配置道具不足或触及保留线"
					}
					break
				}
				if sentCount > 0 && jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}

				resp, callErr := caller.Call(
					protocol.BuildShuilingSendFavorabilityItemPacket(entry.ItemID),
					protocol.ActionIDShuilingSendFavorabilityItem,
				)
				if callErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					stopReason = fmt.Sprintf("第 %d 次赠送 %s 无回包", sentCount+1, itemName(entry.ItemID))
					slog.Warn("水灵赠礼无回包，终止本轮",
						"role_id", session.RoleID(), "item_id", entry.ItemID, "item_name", itemName(entry.ItemID), "sent", sentCount, "error", callErr)
					hardAbort = true
					break
				}
				code, parseErr := protocol.ParseShuilingSendFavorabilityItemResult(resp.Payload)
				if parseErr != nil {
					stopReason = "结果解析失败"
					slog.Warn("水灵赠礼回包解析失败",
						"role_id", session.RoleID(), "item_id", entry.ItemID, "sent", sentCount, "error", parseErr)
					hardAbort = true
					break
				}
				if code == protocol.ShuilingResultNotEnough {
					exhausted[entry.ItemID] = true
					blockedByItem[entry.ItemID] = "服务端返回道具数量不足"
					slog.Info("水灵赠礼道具不足，尝试顺延下一配置道具",
						"role_id", session.RoleID(), "item_id", entry.ItemID, "item_name", itemName(entry.ItemID))
					continue
				}
				if code != protocol.ShuilingResultSuccess {
					stopReason = protocol.ShuilingResultDesc(code)
					slog.Info("水灵赠礼停止",
						"role_id", session.RoleID(), "item_id", entry.ItemID, "sent", sentCount, "code", code, "reason", stopReason)
					hardAbort = true
					break
				}

				if sentByItem[entry.ItemID] == 0 {
					sentOrder = append(sentOrder, entry.ItemID)
				}
				sentCount++
				sentByItem[entry.ItemID]++
				costByItem[entry.ItemID] += costPerGift
				curNums[entry.ItemID] -= costPerGift
				curFav += entry.AddFavorability
				totalFavGain += entry.AddFavorability
			}

			// 5. 若一次都未送出且全部配置道具都因库存/保留线受阻，则进入资源等待冷却
			if sentCount == 0 && !hardAbort {
				// 区分：全部配置项都不在面板 vs 至少有一项在面板但库存/保留线不足
				anyInPanel := false
				for _, id := range targetItems {
					if _, exists := panelByID[id]; exists {
						anyInPanel = true
						break
					}
				}
				if !anyInPanel {
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusCompleted,
						Summary:    fmt.Sprintf("已配置道具（%s）均不在当前可赠列表中，好感度 %d/%d", formatTargetList(), panel.Favorability, maxFav),
						Items:      buildPanelProgressItems(panel, sentByItem, costByItem, blockedByItem),
					})
					return nil
				}
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("已配置赠礼道具不足或触及保留线（%s），好感度 %d/%d", formatTargetList(), panel.Favorability, maxFav),
					Items:      buildPanelProgressItems(panel, sentByItem, costByItem, blockedByItem),
				})
				return scheduler.NewCooldown(2*time.Hour, "水灵赠礼道具不足或触及保留线")
			}

			// 6. 尽力重拉一次面板以对齐服务端权威好感度与剩余数量
			finalPanel := panel
			if sentCount > 0 && ctx.Err() == nil {
				if refreshed, rErr := fetchPanel(); rErr == nil && refreshed != nil {
					finalPanel = refreshed
				}
			}

			detailParts := make([]string, 0, len(sentOrder))
			for _, id := range sentOrder {
				detailParts = append(detailParts, fmt.Sprintf("%s×%d(耗%d)", itemName(id), sentByItem[id], costByItem[id]))
			}
			detailSummary := strings.Join(detailParts, "、")

			slog.Info("水灵邀约赠礼完成",
				"role_id", session.RoleID(),
				"sent_count", sentCount,
				"sent_detail", detailSummary,
				"favorability_gain", totalFavGain,
				"favorability_now", finalPanel.Favorability,
				"target_favorability", maxFav,
				"send_times", finalPanel.SendTimes,
				"max_send_times", finalPanel.MaxSendTimes,
				"stop_reason", stopReason,
			)

			statusHint := scheduler.StatusCompleted
			if strings.Contains(stopReason, "保留线") || strings.Contains(stopReason, "不足") {
				statusHint = scheduler.StatusWaitingResource
			}
			summary := fmt.Sprintf("本次赠礼 %d 次（%s，好感 +%d），当前好感度 %d/%d（今日 %d/%d）",
				sentCount, detailSummary, totalFavGain, finalPanel.Favorability, maxFav, finalPanel.SendTimes, finalPanel.MaxSendTimes)
			if sentCount == 0 {
				summary = fmt.Sprintf("本次未能完成赠礼（好感度 %d/%d · 今日 %d/%d）",
					finalPanel.Favorability, maxFav, finalPanel.SendTimes, finalPanel.MaxSendTimes)
			}
			if stopReason != "" {
				summary += " · " + stopReason
			}
			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: statusHint,
				Summary:    summary,
				Items:      buildPanelProgressItems(finalPanel, sentByItem, costByItem, blockedByItem),
			})
			return nil
		},
		scheduler.WithFunctionIDBestEffort(protocol.FunctionIDShuiLingInvitation),
	)
}
