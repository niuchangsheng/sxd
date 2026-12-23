// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「通天道场 · 突破境界」(Mod_SkyPalace_Base, Module 646)：
//   - 功能开放门控：FunctionID 243 (ShanhaiWorld)，未开放时直接标记 not_open 并跳过；
//   - 拉取 646/1 main_panel_info 获取当前境界阶/重数、修为进度、突破成功率、鸿蒙紫气与元神恢复冷却；
//   - 当 level < max_level、修为已满、无冷却且鸿蒙紫气充足时调用 646/2 break_through 突破境界；
//   - 突破失败 (BREAK_THROUGH_FAILD=2) 或面板已有 recover_time > 0 时，严格按服务端返回的冷却秒数
//     进入精准定时冷却等待，绝不调用 646/15 quick_recovery 或任何元宝消耗接口；
//   - 明确不实现渡劫 (646/3 begin_crossing)：到达本阶最高重 (level >= max_level) 时仅上报进度等待手动渡劫。
package daily

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	skyPalaceCallTimeout        = 6 * time.Second
	skyPalaceCloseTimeout       = 2 * time.Second
	skyPalaceMaxAttemptsPerRun  = 15
	skyPalaceRecoverSafetySlack = 15 * time.Second
	skyPalaceExpWaitMin         = 5 * time.Minute
	skyPalaceExpWaitMax         = 2 * time.Hour
	skyPalaceExpWaitDefault     = 1 * time.Hour
	skyPalaceConsumeWait        = 2 * time.Hour
	skyPalaceDujieWait          = 2 * time.Hour
	skyPalaceNotOpenWait        = 6 * time.Hour
	skyPalaceFallbackRecoverSec = 600
)

// skyPalaceStepDelay 连续突破或失败重查面板前的短间隔（单元测试可覆盖为 0）。
var skyPalaceStepDelay = 350 * time.Millisecond

// NewSkyPalaceBreakRoutine 构造通天道场自动突破境界任务。
//
// 仅消耗鸿蒙紫气（0 元宝），尊重突破失败后的元神恢复冷却，不执行渡劫。
func NewSkyPalaceBreakRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"sky_palace_break",
		"daily",
		scheduler.ScheduleLoop,
		// 略低于 xiudan (PriorityNormal=50)，确保每日先服完修为丹再检查境界突破。
		scheduler.PhasePriority(scheduler.PhaseStandard, -5),
		1*time.Hour,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}

			// 1. 山海九界功能开放门控（通天道场隶属 FunctionIDShanhaiWorld=243）。
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDShanhaiWorld)
			if fErr != nil {
				if errors.Is(fErr, client.ErrNotConnected) ||
					errors.Is(fErr, client.ErrSessionClosed) ||
					errors.Is(fErr, context.Canceled) {
					return fErr
				}
				slog.Info("通天道场功能开放状态查询失败，稍后重试",
					"role_id", session.RoleID(), "err", fErr)
				return scheduler.NewCooldown(10*time.Minute, "查询山海九界开放状态失败")
			}
			if !open {
				slog.Info("山海九界未开放，跳过通天道场突破",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDShanhaiWorld)
				scheduler.ReportNotOpen(ctx, "山海九界（通天道场）尚未开放")
				return scheduler.NewCooldown(skyPalaceNotOpenWait, "山海九界（通天道场）尚未开放")
			}

			caller := kit.NewCaller(ctx, session, skyPalaceCallTimeout)
			panelOpened := false
			defer func() {
				if !panelOpened || ctx.Err() != nil || caller.AbortErr() != nil {
					return
				}
				cCtx, cancel := context.WithTimeout(ctx, skyPalaceCloseTimeout)
				defer cancel()
				_, _ = session.Call(cCtx, protocol.BuildSkyPalaceClosePanelPacket(), protocol.ActionIDSkyPalaceClosePanel)
			}()

			fetchPanel := func() (*protocol.SkyPalacePanel, error) {
				resp, err := caller.Call(
					protocol.BuildSkyPalaceMainPanelPacket(),
					protocol.ActionIDSkyPalaceMainPanel,
				)
				if err != nil {
					return nil, err
				}
				return protocol.ParseSkyPalaceMainPanel(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("通天道场面板无回包，按连续丢包退避",
					"role_id", session.RoleID(), "err", err)
				return scheduler.HandleSilentDropCtx(ctx, session, "sky_palace_break", 3,
					30*time.Minute, "通天道场面板无回包")
			}
			panelOpened = true
			scheduler.ResetSilentDropsCtx(ctx, session, "sky_palace_break")

			succeeded := 0
			for attempt := 0; attempt < skyPalaceMaxAttemptsPerRun; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if panel.Stage <= 0 || panel.MaxLevel <= 0 {
					scheduler.ReportNotOpen(ctx, "通天道场尚未初始化")
					return scheduler.NewCooldown(skyPalaceNotOpenWait, "通天道场尚未开放")
				}

				stageName := protocol.SkyPalaceStageName(panel.Stage)
				stageInfo, hasStageMeta := protocol.SkyPalaceStageByID(panel.Stage)
				stageLabel := fmt.Sprintf("%s %d/%d重", stageName, panel.Level, panel.MaxLevel)

				slog.Info("通天道场面板状态",
					"role_id", session.RoleID(),
					"stage", panel.Stage,
					"stage_name", stageName,
					"level", panel.Level,
					"max_level", panel.MaxLevel,
					"practic_exp", panel.PracticExp,
					"max_practic_exp", panel.MaxPracticExp,
					"break_time", panel.BreakTime,
					"break_prob", panel.BreakProb,
					"recover_time", panel.RecoverTime,
					"now_consume", panel.NowConsume,
					"break_consume", stageInfo.BreakConsume,
				)

				// 2. 已达本阶最高重：明确不自动渡劫 (646/3)，仅提示等待手动渡劫。
				if panel.Level >= panel.MaxLevel {
					if panel.Stage >= protocol.SkyPalaceMaxStage {
						summary := fmt.Sprintf("%s · 已达当前最高境界上限", stageLabel)
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusCompleted,
							Summary:    summary,
							Items:      buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "done", "已达最高境界"),
						})
						return scheduler.NewCooldown(12*time.Hour, summary)
					}
					var summary string
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重至 %s · 已达本阶最高重，待手动渡劫（不自动渡劫）", succeeded, stageLabel)
					} else if panel.MaxPracticExp > 0 && panel.PracticExp >= panel.MaxPracticExp {
						summary = fmt.Sprintf("%s · 修为已满，待手动渡劫（不自动渡劫）", stageLabel)
					} else {
						summary = fmt.Sprintf("%s · 已达本阶最高重，待修为满后手动渡劫（不自动渡劫）", stageLabel)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: summary,
						Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "skipped", "待手动渡劫（不自动渡劫）"),
					})
					return scheduler.NewCooldown(skyPalaceDujieWait, summary)
				}

				// 3. 突破失败后的元神恢复冷却中：绝不提前发突破，绝不调用快速恢复。
				if panel.RecoverTime > 0 {
					cd := time.Duration(panel.RecoverTime)*time.Second + skyPalaceRecoverSafetySlack
					wakeAt := time.Now().Add(cd)
					remainText := formatSkyPalaceDuration(time.Duration(panel.RecoverTime) * time.Second)
					summary := fmt.Sprintf("%s · 突破冷却中（剩余 %s，预计 %s 重试，成功率 %d%%）",
						stageLabel, remainText, wakeAt.Format("15:04"), panel.BreakProb)
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重至 %s", succeeded, summary)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: summary,
						Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "blocked", fmt.Sprintf("元神恢复冷却中，剩余 %s", remainText)),
					})
					return scheduler.NewCooldownUntil(wakeAt, summary)
				}

				// 4. 修为未满（或服务端返回非法上限 <=0）：按预计满修为时间等待。
				if panel.MaxPracticExp <= 0 || panel.PracticExp < panel.MaxPracticExp {
					wait := skyPalaceExpWaitDefault
					if panel.BreakTime > 0 {
						wait = time.Duration(panel.BreakTime)*time.Second + 30*time.Second
						if wait < skyPalaceExpWaitMin {
							wait = skyPalaceExpWaitMin
						}
						if wait > skyPalaceExpWaitMax {
							wait = skyPalaceExpWaitMax
						}
					}
					expDetail := fmt.Sprintf("修为 %s/%s", formatSkyPalaceExp(panel.PracticExp), formatSkyPalaceExp(panel.MaxPracticExp))
					if panel.BreakTime > 0 {
						expDetail += fmt.Sprintf("，预计 %s 后满", formatSkyPalaceDuration(time.Duration(panel.BreakTime)*time.Second))
					}
					summary := fmt.Sprintf("%s · 修为积累中（%s）", stageLabel, expDetail)
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重至 %s · 修为积累中（%s）", succeeded, stageLabel, expDetail)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: summary,
						Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "pending", expDetail),
					})
					return scheduler.NewCooldown(wait, summary)
				}

				// 5. 检查鸿蒙紫气是否足够（仅消耗鸿蒙紫气，0 元宝）。
				if hasStageMeta && stageInfo.BreakConsume > 0 && panel.NowConsume < stageInfo.BreakConsume {
					detail := fmt.Sprintf("鸿蒙紫气不足（持有 %d / 需 %d）", panel.NowConsume, stageInfo.BreakConsume)
					summary := fmt.Sprintf("%s · %s", stageLabel, detail)
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重至 %s · %s", succeeded, stageLabel, detail)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    summary,
						Items:      buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "blocked", detail),
					})
					return scheduler.NewCooldown(skyPalaceConsumeWait, summary)
				}

				// 6. 条件全部满足：发起 646/2 突破境界！
				bResp, bErr := caller.Call(
					protocol.BuildSkyPalaceBreakThroughPacket(),
					protocol.ActionIDSkyPalaceBreakThrough,
				)
				if bErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("通天道场突破请求失败",
						"role_id", session.RoleID(), "stage", stageLabel, "err", bErr)
					return scheduler.NewCooldown(10*time.Minute, "通天道场突破请求无回包，稍后重试")
				}
				code, pErr := protocol.ParseSkyPalaceActionCode(bResp.Payload)
				if pErr != nil {
					slog.Warn("通天道场突破回包解析失败",
						"role_id", session.RoleID(), "stage", stageLabel, "err", pErr)
					return scheduler.NewCooldown(15*time.Minute, "通天道场突破回包解析失败")
				}

				switch code {
				case protocol.SkyPalaceSuccess:
					succeeded++
					slog.Info("通天道场突破境界成功",
						"role_id", session.RoleID(),
						"from_stage", panel.Stage,
						"from_stage_name", stageName,
						"from_level", panel.Level,
						"max_level", panel.MaxLevel,
						"break_prob", panel.BreakProb,
						"succeeded", succeeded,
					)
					if err := sleepSkyPalaceStep(ctx); err != nil {
						return err
					}
					nextPanel, rErr := fetchPanel()
					if rErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						summary := fmt.Sprintf("本轮突破 +%d 重（%s），刷新面板失败稍后重试", succeeded, stageLabel)
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{Summary: summary})
						return scheduler.NewCooldown(5*time.Minute, summary)
					}
					panel = nextPanel

				case protocol.SkyPalaceBreakThroughFailed:
					// 突破失败：返还一半鸿蒙紫气并进入元神恢复冷却，重新拉取面板获取服务端权威 recover_time。
					if err := sleepSkyPalaceStep(ctx); err != nil {
						return err
					}
					if nextPanel, rErr := fetchPanel(); rErr == nil && nextPanel != nil {
						panel = nextPanel
						stageName = protocol.SkyPalaceStageName(panel.Stage)
						stageInfo, _ = protocol.SkyPalaceStageByID(panel.Stage)
						stageLabel = fmt.Sprintf("%s %d/%d重", stageName, panel.Level, panel.MaxLevel)
					}
					recoverSec := panel.RecoverTime
					if recoverSec <= 0 {
						if stageInfo.BreakRecoverTime > 0 {
							recoverSec = stageInfo.BreakRecoverTime
						} else {
							recoverSec = skyPalaceFallbackRecoverSec
						}
					}
					cd := time.Duration(recoverSec)*time.Second + skyPalaceRecoverSafetySlack
					wakeAt := time.Now().Add(cd)
					remainText := formatSkyPalaceDuration(time.Duration(recoverSec) * time.Second)
					slog.Info("通天道场突破境界失败，进入元神恢复冷却",
						"role_id", session.RoleID(),
						"stage", panel.Stage,
						"stage_name", stageName,
						"level", panel.Level,
						"max_level", panel.MaxLevel,
						"recover_sec", recoverSec,
						"next_break_prob", panel.BreakProb,
						"now_consume", panel.NowConsume,
						"wake_at", wakeAt.Format(time.RFC3339),
					)
					summary := fmt.Sprintf("%s · 突破失败冷却 %s（%s 重试，下次成功率 %d%%）",
						stageLabel, remainText, wakeAt.Format("15:04"), panel.BreakProb)
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重后失败 · %s", succeeded, summary)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: summary,
						Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "blocked", fmt.Sprintf("突破失败冷却 %s，下次成功率 %d%%", remainText, panel.BreakProb)),
					})
					return scheduler.NewCooldownUntil(wakeAt, summary)

				case protocol.SkyPalaceNoEnoughConsume:
					detail := fmt.Sprintf("鸿蒙紫气不足（当前 %d）", panel.NowConsume)
					summary := fmt.Sprintf("%s · %s", stageLabel, detail)
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重至 %s · %s", succeeded, stageLabel, detail)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    summary,
						Items:      buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "blocked", detail),
					})
					return scheduler.NewCooldown(skyPalaceConsumeWait, summary)

				case protocol.SkyPalaceNoEnoughExp:
					summary := fmt.Sprintf("%s · 修为不足，等待积累", stageLabel)
					if succeeded > 0 {
						summary = fmt.Sprintf("本轮突破 +%d 重至 %s · 修为不足", succeeded, stageLabel)
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: summary,
						Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "pending", "修为不足"),
					})
					return scheduler.NewCooldown(30*time.Minute, summary)

				default:
					reason := protocol.SkyPalaceResultText(code)
					slog.Warn("通天道场突破返回非预期结果码",
						"role_id", session.RoleID(),
						"stage", stageLabel,
						"code", code,
						"reason", reason,
					)
					summary := fmt.Sprintf("%s · 突破返回：%s", stageLabel, reason)
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						Summary: summary,
						Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "failed", reason),
					})
					return scheduler.NewCooldown(30*time.Minute, summary)
				}
			}

			// 达到单轮连续突破上限，1 分钟后继续（防止单次执行长期占用调度器）
			stageName := protocol.SkyPalaceStageName(panel.Stage)
			stageInfo, _ := protocol.SkyPalaceStageByID(panel.Stage)
			summary := fmt.Sprintf("本轮已连续突破 +%d 重至 %s %d/%d重，稍后继续",
				succeeded, stageName, panel.Level, panel.MaxLevel)
			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				Summary: summary,
				Items:   buildSkyPalaceProgressItems(panel, stageName, stageInfo, succeeded, "done", "单轮连破达安全上限，1分钟后继续"),
			})
			return scheduler.NewCooldown(1*time.Minute, summary)
		},
	)
}

func sleepSkyPalaceStep(ctx context.Context) error {
	if skyPalaceStepDelay <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(skyPalaceStepDelay):
		return nil
	}
}

func buildSkyPalaceProgressItems(
	panel *protocol.SkyPalacePanel,
	stageName string,
	stageInfo protocol.SkyPalaceStageInfo,
	succeeded int,
	stateStatus string,
	stateDetail string,
) []scheduler.ProgressItem {
	consumeText := fmt.Sprintf("持有 %d", panel.NowConsume)
	if stageInfo.BreakConsume > 0 {
		consumeText = fmt.Sprintf("持有 %d / 每次消耗 %d", panel.NowConsume, stageInfo.BreakConsume)
	}
	realmDetail := fmt.Sprintf("修为 %s/%s · 成功率 %d%%",
		formatSkyPalaceExp(panel.PracticExp), formatSkyPalaceExp(panel.MaxPracticExp), panel.BreakProb)
	if succeeded > 0 {
		realmDetail = fmt.Sprintf("本轮 +%d重 · %s", succeeded, realmDetail)
	}
	return []scheduler.ProgressItem{
		{
			Key:    "realm",
			Label:  fmt.Sprintf("当前境界：%s %d/%d重", stageName, panel.Level, panel.MaxLevel),
			Status: stateStatus,
			Detail: realmDetail,
		},
		{
			Key:    "consume",
			Label:  "鸿蒙紫气",
			Status: stateStatus,
			Detail: consumeText,
		},
		{
			Key:    "action",
			Label:  "突破状态",
			Status: stateStatus,
			Detail: stateDetail,
		},
	}
}

func formatSkyPalaceExp(v int64) string {
	switch {
	case v >= 100000000:
		return fmt.Sprintf("%.2f亿", float64(v)/1e8)
	case v >= 10000:
		return fmt.Sprintf("%.1f万", float64(v)/1e4)
	default:
		return fmt.Sprintf("%d", v)
	}
}

func formatSkyPalaceDuration(d time.Duration) string {
	if d <= 0 {
		return "0秒"
	}
	sec := int64(d.Seconds())
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%d小时%d分", h, m)
	case h > 0:
		return fmt.Sprintf("%d小时", h)
	case m > 0:
		return fmt.Sprintf("%d分%d秒", m, s)
	default:
		return fmt.Sprintf("%d秒", s)
	}
}
