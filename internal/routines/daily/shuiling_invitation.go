// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「水灵邀约 · 赠礼水灵」(Mod_ShuilingInvitation_Base, Module 676)：
//   - 功能开放门控：FunctionID 253 (ShuiLingInvitation)，205 级开放；
//   - 拉取 676/0 主面板获取阶段、当前好感度、可赠道具列表与今日剩余赠礼次数；
//   - 仅当配置允许赠送黄玉牌 (AllowYellowJade=true) 且未达好感度上限/每日次数上限/黄玉牌保留线时，
//     调用 676/2 send_favorability_item(347) 赠送黄玉牌提升水灵好感度；
//   - 严守 0 元宝红线，绝不消耗元宝或未授权的稀有道具。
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
	// AllowYellowJade 是否允许赠送黄玉牌 (item_id=347) 提升水灵好感度（可选，默认 false）。
	AllowYellowJade bool
	// MaxFavorability 好感度目标上限（<=0 按官方 4 阶上限 800 计算）。
	MaxFavorability int32
	// ReserveYellowJade 黄玉牌最低保留数量（剩余量不足以在保留后支付单次消耗则停止赠送）。
	ReserveYellowJade int64
	// DictRepo 可选只读游戏字典（用于日志与进度明细显示道具中文名）。
	DictRepo dictionary.Repository
}

// DefaultShuilingInvitationConfig 返回默认安全配置（默认不消耗黄玉牌，需显式开启）。
func DefaultShuilingInvitationConfig() ShuilingInvitationConfig {
	return ShuilingInvitationConfig{
		AllowYellowJade:   false,
		MaxFavorability:   protocol.ShuilingMaxFavorability,
		ReserveYellowJade: 0,
	}
}

func (c ShuilingInvitationConfig) effectiveMaxFavorability() int32 {
	if c.MaxFavorability > 0 {
		return c.MaxFavorability
	}
	return protocol.ShuilingMaxFavorability
}

// NewShuilingInvitationRoutine 构造水灵邀约赠礼任务。
func NewShuilingInvitationRoutine(cfgs ...ShuilingInvitationConfig) scheduler.ActivityRoutine {
	const (
		callTimeout     = 6 * time.Second
		minLevel        = 205
		maxLoopSafety   = 50
		yellowJadeID    = protocol.ItemIDYellowJade
	)
	cfg := DefaultShuilingInvitationConfig()
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}

	itemName := func(id int32) string {
		if id == yellowJadeID {
			return "黄玉牌"
		}
		if cfg.DictRepo != nil {
			if meta, err := cfg.DictRepo.GetItem(int(id)); err == nil && meta != nil && meta.Name != "" {
				return meta.Name
			}
		}
		return fmt.Sprintf("道具#%d", id)
	}

	buildPanelProgressItems := func(panel *protocol.ShuilingMainPanelInfo, allowYJ bool) []scheduler.ProgressItem {
		items := make([]scheduler.ProgressItem, 0, len(panel.Items)+1)
		items = append(items, scheduler.ProgressItem{
			Key:    "overview",
			Label:  fmt.Sprintf("水灵阶段 %d/%d · 好感度 %d/%d", panel.Stage, panel.MaxStage, panel.Favorability, cfg.effectiveMaxFavorability()),
			Status: "done",
			Detail: fmt.Sprintf("智谋 %d · 今日已赠 %d/%d 次", panel.WisdomValue, panel.SendTimes, panel.MaxSendTimes),
		})
		for _, it := range panel.Items {
			st := "skipped"
			note := "非黄玉牌项（仅展示）"
			if it.ItemID == yellowJadeID {
				if allowYJ {
					st = "done"
					note = "已启用赠送"
				} else {
					st = "skipped"
					note = "未开启黄玉牌赠送开关"
				}
			}
			items = append(items, scheduler.ProgressItem{
				Key:    fmt.Sprintf("item_%d", it.ItemID),
				Label:  fmt.Sprintf("%s (#%d)", itemName(it.ItemID), it.ItemID),
				Status: st,
				Detail: fmt.Sprintf("持有 %d · 每次耗 %d (+%d好感) · %s", it.ItemNum, it.DecreaseCount, it.AddFavorability, note),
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
				slog.Info("水灵邀约面板无回包或解析失败，稍后重试",
					"role_id", session.RoleID(), "error", err)
				return scheduler.NewCooldown(30*time.Minute, "水灵邀约面板查询无回包")
			}

			maxFav := cfg.effectiveMaxFavorability()
			var itemSummaries []string
			var yellowJadeEntry *protocol.ShuilingFavorabilityItem
			for i := range panel.Items {
				it := &panel.Items[i]
				itemSummaries = append(itemSummaries, fmt.Sprintf("%s(%d):持有%d/耗%d/+%d好感",
					itemName(it.ItemID), it.ItemID, it.ItemNum, it.DecreaseCount, it.AddFavorability))
				if it.ItemID == yellowJadeID {
					yellowJadeEntry = it
				}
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
				"allow_yellow_jade", cfg.AllowYellowJade,
				"reserve_yellow_jade", cfg.ReserveYellowJade,
				"items", strings.Join(itemSummaries, "; "),
			)

			// 1. 好感度已达目标上限
			if panel.Favorability >= maxFav {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("水灵好感度已达目标 %d/%d（阶段 %d/%d），无需继续赠送", panel.Favorability, maxFav, panel.Stage, panel.MaxStage),
					Items:      buildPanelProgressItems(panel, cfg.AllowYellowJade),
				})
				return nil
			}

			// 2. 今日赠送次数已达上限
			if panel.MaxSendTimes > 0 && panel.SendTimes >= panel.MaxSendTimes {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("今日水灵赠礼已达上限 %d/%d，当前好感度 %d/%d", panel.SendTimes, panel.MaxSendTimes, panel.Favorability, maxFav),
					Items:      buildPanelProgressItems(panel, cfg.AllowYellowJade),
				})
				return nil
			}

			// 3. 黄玉牌赠送开关未开启（可选开关）
			if !cfg.AllowYellowJade {
				yjHint := "面板未见黄玉牌项"
				if yellowJadeEntry != nil {
					yjHint = fmt.Sprintf("黄玉牌持有 %d（每次耗 %d，+%d好感）",
						yellowJadeEntry.ItemNum, yellowJadeEntry.DecreaseCount, yellowJadeEntry.AddFavorability)
				}
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("未开启黄玉牌赠送开关（好感度 %d/%d · 今日 %d/%d · %s）", panel.Favorability, maxFav, panel.SendTimes, panel.MaxSendTimes, yjHint),
					Items:      buildPanelProgressItems(panel, false),
				})
				return nil
			}

			// 4. 校验黄玉牌条目与余额/保留线
			if yellowJadeEntry == nil {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    fmt.Sprintf("当前可赠列表中未包含黄玉牌 (#%d)，好感度 %d/%d", yellowJadeID, panel.Favorability, maxFav),
					Items:      buildPanelProgressItems(panel, true),
				})
				return nil
			}

			costPerGift := yellowJadeEntry.DecreaseCount
			if costPerGift <= 0 {
				costPerGift = 1
			}
			reserve := cfg.ReserveYellowJade
			if reserve < 0 {
				reserve = 0
			}
			if yellowJadeEntry.ItemNum-costPerGift < reserve {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    fmt.Sprintf("黄玉牌不足或触及保留线（持有 %d / 单次耗 %d / 保留 %d），好感度 %d/%d", yellowJadeEntry.ItemNum, costPerGift, reserve, panel.Favorability, maxFav),
					Items:      buildPanelProgressItems(panel, true),
				})
				return scheduler.NewCooldown(2*time.Hour, "黄玉牌不足或触及保留线")
			}

			// 5. 循环赠送黄玉牌，直至达今日次数上限 / 好感度目标 / 余额触及保留线
			remainingTimes := int(panel.MaxSendTimes - panel.SendTimes)
			if panel.MaxSendTimes <= 0 {
				remainingTimes = maxLoopSafety
			}
			if remainingTimes > maxLoopSafety {
				remainingTimes = maxLoopSafety
			}

			curFav := panel.Favorability
			curNum := yellowJadeEntry.ItemNum
			sentCount := 0
			var totalFavGain int32
			var totalCost int64
			stopReason := ""

			for sentCount < remainingTimes {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if curFav >= maxFav {
					stopReason = "已达好感度目标上限"
					break
				}
				if curNum-costPerGift < reserve {
					stopReason = "黄玉牌触及保留线"
					break
				}
				if sentCount > 0 && jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}

				resp, callErr := caller.Call(
					protocol.BuildShuilingSendFavorabilityItemPacket(yellowJadeID),
					protocol.ActionIDShuilingSendFavorabilityItem,
				)
				if callErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					stopReason = fmt.Sprintf("第 %d 次赠送无回包", sentCount+1)
					slog.Warn("水灵赠送黄玉牌无回包，终止本轮",
						"role_id", session.RoleID(), "sent", sentCount, "error", callErr)
					break
				}
				code, parseErr := protocol.ParseShuilingSendFavorabilityItemResult(resp.Payload)
				if parseErr != nil {
					stopReason = "结果解析失败"
					slog.Warn("水灵赠送黄玉牌回包解析失败",
						"role_id", session.RoleID(), "sent", sentCount, "error", parseErr)
					break
				}
				if code != protocol.ShuilingResultSuccess {
					stopReason = protocol.ShuilingResultDesc(code)
					slog.Info("水灵赠送黄玉牌停止",
						"role_id", session.RoleID(), "sent", sentCount, "code", code, "reason", stopReason)
					break
				}

				sentCount++
				curFav += yellowJadeEntry.AddFavorability
				totalFavGain += yellowJadeEntry.AddFavorability
				curNum -= costPerGift
				totalCost += costPerGift
			}

			// 6. 尽力重拉一次面板以对齐服务端权威好感度与剩余数量
			finalPanel := panel
			if sentCount > 0 && ctx.Err() == nil {
				if refreshed, rErr := fetchPanel(); rErr == nil && refreshed != nil {
					finalPanel = refreshed
				}
			}

			slog.Info("水灵邀约赠礼完成",
				"role_id", session.RoleID(),
				"sent_count", sentCount,
				"yellow_jade_spent", totalCost,
				"favorability_gain", totalFavGain,
				"favorability_now", finalPanel.Favorability,
				"target_favorability", maxFav,
				"send_times", finalPanel.SendTimes,
				"max_send_times", finalPanel.MaxSendTimes,
				"stop_reason", stopReason,
			)

			statusHint := scheduler.StatusCompleted
			if stopReason == "黄玉牌触及保留线" || stopReason == "道具数量不足" {
				statusHint = scheduler.StatusWaitingResource
			}
			summary := fmt.Sprintf("本次赠送黄玉牌 %d 次（耗 %d，好感 +%d），当前好感度 %d/%d（今日 %d/%d）",
				sentCount, totalCost, totalFavGain, finalPanel.Favorability, maxFav, finalPanel.SendTimes, finalPanel.MaxSendTimes)
			if stopReason != "" {
				summary += " · " + stopReason
			}
			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: statusHint,
				Summary:    summary,
				Items:      buildPanelProgressItems(finalPanel, true),
			})
			return nil
		},
		scheduler.WithMinLevel(minLevel),
		scheduler.WithFunctionIDBestEffort(protocol.FunctionIDShuiLingInvitation),
	)
}
