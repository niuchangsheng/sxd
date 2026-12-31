package dungeon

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

const (
	circleWarCallTimeout  = 10 * time.Second
	circleWarFightTimeout = 20 * time.Second
	circleWarMaxSteps     = 30
	circleWarMaxLosses    = 2
)

// NewCircleWarRoutine 构造「轮回战场」推进例程 (Mod_CircleWar_Base, Module 108, 主服, 0 元宝)。
// 统一自动推进轮回战场一 (1~6重) 与轮回战场二 (7~12重)，遇战力卡关（连续 2 次失败）后 6 小时再重试。
func NewCircleWarRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"circle_war",
		"dungeon",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -4),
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
			roleID := session.RoleID()

			caller := kit.NewCaller(ctx, session, circleWarCallTimeout)
			infoResp, err := caller.Call(protocol.BuildCircleWarInfoPacket(), protocol.ActionIDCircleWarInfo)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "轮回战场面板无回包")
			}
			info, err := protocol.ParseCircleWarInfo(infoResp.Payload)
			if err != nil {
				return scheduler.NewCooldown(30*time.Minute, "轮回战场面板解析失败")
			}

			switch info.Result {
			case protocol.CircleWarNoEnoughZodiac, protocol.CircleWarNoEnoughLevel:
				scheduler.ReportNotOpen(ctx, fmt.Sprintf("轮回战场暂未开启（%s）", protocol.CircleWarResultName(info.Result)))
				return nil
			case protocol.CircleWarFullLevel, protocol.CircleWarTopLoop:
				summary := "轮回战场已全部通关（12 重全部满级）"
				detail := "12 重全部满级"
				if info.Level > 0 {
					summary = fmt.Sprintf("轮回战场已全部通关（第%d重第%d关）", info.Level, info.Barrier)
					detail = fmt.Sprintf("第%d重第%d关（已满级）", info.Level, info.Barrier)
				}
				scheduler.ReportCompleted(ctx, summary,
					scheduler.ProgressItem{Key: "progress", Label: "轮回战场进度", Status: "done", Detail: detail},
				)
				return nil
			}

			curLevel := info.Level
			curBarrier := info.Barrier
			fightsDone := 0
			cleared := 0
			consecLosses := 0
			cdRetries := 0

			for step := 0; step < circleWarMaxSteps && ctx.Err() == nil; step++ {
				cResp, cErr := caller.Call(protocol.BuildCircleWarChallengePacket(), protocol.ActionIDCircleWarChallenge, circleWarFightTimeout)
				if cErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("轮回战场挑战无回包", "role_id", roleID, "level", curLevel, "barrier", curBarrier, "err", cErr)
					break
				}
				cRes, pErr := protocol.ParseCircleWarChallenge(cResp.Payload)
				if pErr != nil {
					break
				}

				switch cRes.Result {
				case protocol.CircleWarSuccess:
					fightsDone++
					cdRetries = 0
					advanced := cRes.Level > curLevel || (cRes.Level == curLevel && cRes.Barrier > curBarrier) ||
						cRes.SoulStoneAdd > 0 || cRes.XueHunShiNum > 0 || cRes.BloodlineEssenceNum > 0
					if cRes.Level > 0 {
						curLevel = cRes.Level
						curBarrier = cRes.Barrier
					}
					if advanced {
						cleared++
						consecLosses = 0
						slog.Info("轮回战场通关推进成功",
							"role_id", roleID,
							"level", curLevel,
							"barrier", curBarrier,
							"soul_stone", cRes.SoulStoneAdd,
							"xue_hun_shi", cRes.XueHunShiNum,
						)
						if err := dungeonSleep(ctx, 350*time.Millisecond); err != nil {
							return err
						}
					} else {
						consecLosses++
						slog.Info("轮回战场挑战未通关", "role_id", roleID, "level", curLevel, "barrier", curBarrier, "losses", consecLosses)
						if consecLosses >= circleWarMaxLosses {
							summary := fmt.Sprintf("轮回战场第%d重第%d关战力不足（本次推进 %d 关），6小时后重试", curLevel, curBarrier, cleared)
							scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
								StatusHint: scheduler.StatusCooling,
								Summary:    summary,
								Items: []scheduler.ProgressItem{
									{Key: "progress", Label: "轮回战场进度", Status: "pending", Detail: fmt.Sprintf("第%d重第%d关", curLevel, curBarrier)},
								},
							})
							return scheduler.NewCooldown(6*time.Hour, summary)
						}
					}
				case protocol.CircleWarFullLevel, protocol.CircleWarTopLoop:
					if cRes.Level > 0 {
						curLevel = cRes.Level
						curBarrier = cRes.Barrier
					}
					scheduler.ReportCompleted(ctx, fmt.Sprintf("轮回战场已全部通关（第%d重第%d关，本次推进 %d 关）", curLevel, curBarrier, cleared),
						scheduler.ProgressItem{Key: "progress", Label: "轮回战场进度", Status: "done", Detail: fmt.Sprintf("第%d重第%d关（已全通）", curLevel, curBarrier)},
					)
					return nil
				case protocol.CircleWarFail:
					fightsDone++
					consecLosses++
					slog.Info("轮回战场挑战失败", "role_id", roleID, "level", curLevel, "barrier", curBarrier, "losses", consecLosses)
					if consecLosses >= circleWarMaxLosses {
						summary := fmt.Sprintf("轮回战场第%d重第%d关战力不足（本次推进 %d 关），6小时后重试", curLevel, curBarrier, cleared)
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusCooling,
							Summary:    summary,
							Items: []scheduler.ProgressItem{
								{Key: "progress", Label: "轮回战场进度", Status: "pending", Detail: fmt.Sprintf("第%d重第%d关", curLevel, curBarrier)},
							},
						})
						return scheduler.NewCooldown(6*time.Hour, summary)
					}
					if err := dungeonSleep(ctx, 350*time.Millisecond); err != nil {
						return err
					}
				case protocol.CircleWarCDTime:
					cdRetries++
					if cdRetries > 3 {
						return scheduler.NewCooldown(5*time.Minute, "轮回战场战斗冷却中")
					}
					if err := dungeonSleep(ctx, 2*time.Second); err != nil {
						return err
					}
				case protocol.CircleWarBagFull:
					return scheduler.ErrBagFull
				case protocol.CircleWarNoEnoughZodiac, protocol.CircleWarNoEnoughLevel:
					summary := fmt.Sprintf("轮回战场第%d重第%d关受限（%s，本次推进 %d 关）",
						curLevel, curBarrier, protocol.CircleWarResultName(cRes.Result), cleared)
					scheduler.ReportCompleted(ctx, summary,
						scheduler.ProgressItem{Key: "progress", Label: "轮回战场进度", Status: "pending", Detail: fmt.Sprintf("第%d重第%d关（%s）", curLevel, curBarrier, protocol.CircleWarResultName(cRes.Result))},
					)
					return nil
				default:
					slog.Info("轮回战场挑战中止", "role_id", roleID, "code", cRes.Result, "reason", protocol.CircleWarResultName(cRes.Result))
					step = circleWarMaxSteps
				}
			}

			summary := fmt.Sprintf("轮回战场：当前第%d重第%d关（本次推进 %d 关）", curLevel, curBarrier, cleared)
			scheduler.ReportCompleted(ctx, summary,
				scheduler.ProgressItem{Key: "progress", Label: "轮回战场进度", Status: "pending", Detail: fmt.Sprintf("第%d重第%d关", curLevel, curBarrier)},
			)
			slog.Info("轮回战场例程完成",
				"role_id", roleID,
				"level", curLevel,
				"barrier", curBarrier,
				"fights", fightsDone,
				"cleared", cleared,
			)
			return nil
		},
	)
}
