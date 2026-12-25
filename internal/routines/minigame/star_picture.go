// Package minigame 提供吉星高照、仙旅奇缘答题、刮刮卡、法力星图等益智趣味活动。
//
// @author Ateng
// @since 2026-11-07
package minigame

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// NewStarPictureRoutine 构造法力星图免费占星与领奖任务 (Mod_StarPicture_Base, Module 485)。
//
// 每日活跃度任务 81「法力星图占星」每次 +10。
//
// 协议规则（对齐官方 Main.swf Mod_StarPicture_Base）：
//   - 485/0 get_info、485/1 divination、485/5 gain_award 均为空载荷请求，不携带 PrevAct；
//   - 每次占星产出 5 件法力石奖励并停留在面板 award_list 中，必须调用 485/5 gain_award 领取入包；
//   - 严守 0 元宝红线：仅当 has_divination == 0 && free_divination_count > 0 时免费占星 1 次，
//     绝不消耗元宝或道缘重置。
func NewStarPictureRoutine() scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	return scheduler.NewBaseRoutine(
		"star_picture",
		"minigame",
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
			fetchInfo := func() (*protocol.StarPictureInfo, error) {
				pkt, err := protocol.BuildStarPictureInfoPacket(0)
				if err != nil {
					return nil, err
				}
				resp, err := caller.Call(pkt, protocol.ActionIDStarPictureInfo)
				if err != nil {
					return nil, err
				}
				return protocol.ParseStarPictureInfoResult(resp.Payload)
			}

			claimPendingAwards := func(reason string) (claimedCount int, packFull bool, err error) {
				resp, cErr := caller.Call(protocol.BuildStarPictureGainAwardPacket(), protocol.ActionIDStarPictureGainAward)
				if cErr != nil {
					return 0, false, cErr
				}
				code, items, pErr := protocol.ParseStarPictureGainAwardResult(resp.Payload)
				if pErr != nil {
					return 0, false, pErr
				}
				switch code {
				case protocol.StarPictureResultSuccess:
					slog.Info("法力星图领取占星奖励成功",
						"role_id", session.RoleID(),
						"stage", reason,
						"item_count", len(items),
					)
					return len(items), false, nil
				case protocol.StarPictureResultPackFull:
					slog.Warn("法力星图领取奖励失败：背包已满", "role_id", session.RoleID(), "stage", reason)
					return 0, true, nil
				default:
					slog.Warn("法力星图领取奖励被服务端拒绝",
						"role_id", session.RoleID(), "stage", reason, "result", code)
					return 0, false, nil
				}
			}

			info, err := fetchInfo()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.HandleSilentDropCtx(ctx, session, "star_picture", 3,
					30*time.Minute, "法力星图面板无回包")
			}
			scheduler.ResetSilentDropsCtx(ctx, session, "star_picture")
			slog.Info("法力星图面板",
				"role_id", session.RoleID(),
				"has_divination", info.HasDivination,
				"free_divination", info.FreeDivination,
				"ingot_divination", info.IngotDivination,
				"chip_count", info.ChipCount,
				"pending_awards", len(info.Awards),
			)

			totalClaimed := 0
			// 1. 若上次占星有未领取的奖励，先免费领取入包，避免长期积压在星图面板上。
			if len(info.Awards) > 0 {
				claimed, packFull, cErr := claimPendingAwards("pre_existing")
				if cErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("法力星图领取历史占星奖励失败", "role_id", session.RoleID(), "err", cErr)
				} else if packFull {
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    "背包已满，无法领取法力星图待领奖励",
					})
					return scheduler.NewCooldown(1*time.Hour, "法力星图领奖背包已满")
				} else {
					totalClaimed += claimed
					if refreshed, rErr := fetchInfo(); rErr == nil && refreshed != nil {
						info = refreshed
					}
				}
			}

			// 2. 安全闸门: 只有当天尚未占星且存在免费次数时才占星一次。
			// has_divination > 0 时继续占星会被服务端按 50 元宝扣费 (实测)。
			if info.HasDivination > 0 {
				summary := fmt.Sprintf("今日已占星（碎片 %d）", info.ChipCount)
				if totalClaimed > 0 {
					summary = fmt.Sprintf("已补领 %d 件待领星图奖励，今日占星已完成（碎片 %d）", totalClaimed, info.ChipCount)
				}
				slog.Info("法力星图今日已占星，跳过以避免元宝扣费",
					"role_id", session.RoleID(), "has_divination", info.HasDivination, "claimed", totalClaimed)
				scheduler.ReportCompleted(ctx, summary)
				return nil
			}
			if info.FreeDivination <= 0 {
				slog.Info("法力星图无免费占星次数，本轮跳过", "role_id", session.RoleID())
				scheduler.ReportCompleted(ctx, fmt.Sprintf("无免费占星次数（碎片 %d）", info.ChipCount))
				return nil
			}

			pkt, err := protocol.BuildStarPictureDivinationPacket(0)
			if err != nil {
				return fmt.Errorf("构造法力星图占星封包失败: %w", err)
			}
			resp, err := caller.Call(pkt, protocol.ActionIDStarPictureDivination)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.HandleSilentDropCtx(ctx, session, "star_picture", 3,
					30*time.Minute, "法力星图占星无回包")
			}
			code, err := protocol.ParseStarPictureDivinationResult(resp.Payload)
			if err != nil {
				return fmt.Errorf("解析法力星图占星结果失败: %w", err)
			}
			if code != protocol.StarPictureResultSuccess {
				slog.Warn("法力星图占星被服务端拒绝",
					"role_id", session.RoleID(), "result", code)
				return nil
			}
			slog.Info("法力星图免费占星完成", "role_id", session.RoleID(), "draw_count", 1)

			// 3. 占星成功后立即调用 485/5 gain_award 领取本次占星产出的 5 件奖励。
			claimed, packFull, cErr := claimPendingAwards("post_divination")
			if cErr != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("法力星图占星后领奖失败，下次补领", "role_id", session.RoleID(), "err", cErr)
			} else if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "今日已占星，但背包已满暂无法领奖",
				})
				return scheduler.NewCooldown(1*time.Hour, "法力星图领奖背包已满")
			} else {
				totalClaimed += claimed
			}

			scheduler.ReportCompleted(ctx, fmt.Sprintf("今日免费占星完成并领取 %d 件奖励（碎片 %d）", totalClaimed, info.ChipCount))
			return nil
		},
	)
}
