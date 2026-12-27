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
// 协议规则（对齐官方 Main.swf Mod_StarPicture_Base 与线上实测）：
//   - 485/0 get_info、485/1 divination、485/5 gain_award 均为空载荷请求，不携带 PrevAct；
//   - free_divination_count 为当日免费占星总额度（工作日=1，周末/幸运日=2），占星后不递减；
//   - has_divination_count 为当日已占星次数（0 → 1 → 2）；
//   - 严守 0 元宝红线：仅当 has_divination_count < free_divination_count 时执行免费占星，
//     每次占星后立即调用 485/5 gain_award 领取奖励；若仍有剩余免费额度，必须先重新拉取 485/0
//     确认 has_divination_count 确实递增且仍小于 free_divination_count、且元宝未减少后才继续，
//     绝不触碰元宝档。
func NewStarPictureRoutine() scheduler.ActivityRoutine {
	const (
		callTimeout        = 8 * time.Second
		maxFreeDrawsPerRun = 3 // 防御性硬上限（正常工作日 1 次，周末/幸运日 2 次）
	)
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
			// 1. 若上次占星有未领取的奖励，先免费领取入包，避免阻塞后续免费占星或长期积压。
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

			// 2. 安全闸门：free_divination 为当日免费总额度（工作日=1，周末/幸运日=2），
			// has_divination 为已占星次数，仅当 has_divination < free_divination 时存在免费次数。
			if info.FreeDivination <= 0 || info.HasDivination >= info.FreeDivination {
				summary := fmt.Sprintf("今日免费占星已完成（%d/%d 次，碎片 %d）", info.HasDivination, info.FreeDivination, info.ChipCount)
				if info.FreeDivination <= 0 {
					summary = fmt.Sprintf("今日无免费占星次数（碎片 %d）", info.ChipCount)
				} else if totalClaimed > 0 {
					summary = fmt.Sprintf("已补领 %d 件待领星图奖励，今日免费占星已完成（%d/%d 次，碎片 %d）", totalClaimed, info.HasDivination, info.FreeDivination, info.ChipCount)
				}
				slog.Info("法力星图今日免费额度已用尽，跳过以避免元宝扣费",
					"role_id", session.RoleID(),
					"has_divination", info.HasDivination,
					"free_divination", info.FreeDivination,
					"claimed", totalClaimed,
				)
				scheduler.ReportCompleted(ctx, summary)
				return nil
			}

			drawsDone := 0
			for drawsDone < maxFreeDrawsPerRun && info.FreeDivination > 0 && info.HasDivination < info.FreeDivination {
				prevHas := info.HasDivination
				ingotsBefore := session.GetPlayerState().Ingots

				divPkt, err := protocol.BuildStarPictureDivinationPacket(0)
				if err != nil {
					return fmt.Errorf("构造法力星图占星封包失败: %w", err)
				}
				divResp, err := caller.Call(divPkt, protocol.ActionIDStarPictureDivination)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					if drawsDone > 0 {
						break
					}
					return scheduler.HandleSilentDropCtx(ctx, session, "star_picture", 3,
						30*time.Minute, "法力星图占星无回包")
				}
				code, err := protocol.ParseStarPictureDivinationResult(divResp.Payload)
				if err != nil {
					return fmt.Errorf("解析法力星图占星结果失败: %w", err)
				}
				if code != protocol.StarPictureResultSuccess {
					slog.Warn("法力星图占星被服务端拒绝",
						"role_id", session.RoleID(), "result", code, "draws_done", drawsDone)
					break
				}
				drawsDone++
				slog.Info("法力星图免费占星完成",
					"role_id", session.RoleID(),
					"draw_count", drawsDone,
					"quota", info.FreeDivination,
				)

				// 3. 占星成功后立即调用 485/5 gain_award 领取本次占星产出的奖励。
				claimed, packFull, cErr := claimPendingAwards("post_divination")
				if cErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("法力星图占星后领奖失败，下次补领", "role_id", session.RoleID(), "err", cErr)
					break
				} else if packFull {
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    fmt.Sprintf("已免费占星 %d 次，但背包已满暂无法领奖", drawsDone),
					})
					return scheduler.NewCooldown(1*time.Hour, "法力星图领奖背包已满")
				} else {
					totalClaimed += claimed
				}

				// 0 元宝红线实时熔断：若元宝发生任何减少，立即中止后续循环
				if ingotsAfter := session.GetPlayerState().Ingots; ingotsBefore > 0 && ingotsAfter < ingotsBefore {
					slog.Error("法力星图检测到元宝减少，立即触发 0 元宝红线熔断",
						"role_id", session.RoleID(),
						"ingots_before", ingotsBefore,
						"ingots_after", ingotsAfter,
					)
					break
				}

				// 若预计已用尽当日免费额度，直接结束（无需额外查询）
				if prevHas+1 >= info.FreeDivination {
					info.HasDivination = prevHas + 1
					break
				}

				// 预计仍有剩余免费次数（如周末/幸运日 2 次）：必须重新拉取 485/0 核验真实计数
				refreshed, rErr := fetchInfo()
				if rErr != nil || refreshed == nil {
					slog.Warn("法力星图二次核验面板失败，安全结束本轮", "role_id", session.RoleID(), "err", rErr)
					break
				}
				if refreshed.HasDivination <= prevHas {
					// 若服务端未递增已占星计数，严禁盲目续抽
					slog.Warn("法力星图刷新后 has_divination 未递增，为防元宝扣费安全中止",
						"role_id", session.RoleID(),
						"prev_has", prevHas,
						"now_has", refreshed.HasDivination,
						"free_divination", refreshed.FreeDivination,
					)
					info = refreshed
					break
				}
				info = refreshed
			}

			scheduler.ReportCompleted(ctx, fmt.Sprintf("今日免费占星 %d 次并领取 %d 件奖励（%d/%d 次，碎片 %d）",
				drawsDone, totalClaimed, info.HasDivination, info.FreeDivination, info.ChipCount))
			return nil
		},
	)
}
