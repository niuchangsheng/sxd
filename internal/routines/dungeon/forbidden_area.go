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
	forbiddenAreaCallTimeout  = 10 * time.Second
	forbiddenAreaFightTimeout = 20 * time.Second
	forbiddenAreaMaxSteps     = 30
	forbiddenAreaMaxLosses    = 2
)

// NewForbiddenAreaRoutine 构造「禁地之争」推进例程 (Mod_ForbiddenArea_Base, Module 198, FunctionID=127, 0 元宝)。
// 自动推进普通层 (1~50关) 与神秘层 (1~10关)，全部通过后自动收敛为 completed，卡战力时 6 小时后重试。
func NewForbiddenAreaRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"forbidden_area",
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

			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDForbiddenArea)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				return scheduler.NewCooldown(10*time.Minute, "禁地之争功能开放状态查询失败")
			}
			if !open {
				scheduler.ReportNotOpen(ctx, "禁地之争功能尚未开放")
				return nil
			}

			caller := kit.NewCaller(ctx, session, forbiddenAreaCallTimeout)
			fetchInfo := func() (*protocol.ForbiddenAreaInfo, error) {
				resp, err := caller.Call(protocol.BuildForbiddenAreaInfoPacket(), protocol.ActionIDForbiddenAreaInfo)
				if err != nil {
					return nil, err
				}
				return protocol.ParseForbiddenAreaInfo(resp.Payload)
			}

			info, err := fetchInfo()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "禁地之争面板无回包")
			}

			if info.AllCleared() {
				scheduler.ReportCompleted(ctx, "禁地之争（普通50关 + 神秘层10关）已全部通关",
					scheduler.ProgressItem{Key: "normal", Label: "普通层", Status: "done", Detail: "50/50 关"},
					scheduler.ProgressItem{Key: "hidden", Label: "神秘层", Status: "done", Detail: "10/10 关"},
				)
				return nil
			}

			fightsDone := 0
			cleared := 0
			consecLosses := 0
			cdRetries := 0

			for step := 0; step < forbiddenAreaMaxSteps && ctx.Err() == nil && !info.AllCleared(); step++ {
				prevSeq := info.Seq
				prevHidden := info.HiddenSeq

				fResp, fErr := caller.Call(protocol.BuildForbiddenAreaFightPacket(), protocol.ActionIDForbiddenAreaFight, forbiddenAreaFightTimeout)
				if fErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("禁地之争挑战无回包", "role_id", roleID, "seq", prevSeq, "hidden_seq", prevHidden, "err", fErr)
					break
				}
				fRes, pErr := protocol.ParseForbiddenAreaFight(fResp.Payload)
				if pErr != nil {
					break
				}

				switch fRes.Result {
				case protocol.ForbiddenAreaSuccess:
					fightsDone++
					cdRetries = 0
					if err := dungeonSleep(ctx, 350*time.Millisecond); err != nil {
						return err
					}
					nextInfo, nErr := fetchInfo()
					if nErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					info = nextInfo
					if info.Seq > prevSeq || info.HiddenSeq > prevHidden {
						cleared++
						consecLosses = 0
						slog.Info("禁地之争通关推进成功",
							"role_id", roleID,
							"seq", info.Seq,
							"hidden_seq", info.HiddenSeq,
							"award_aura", fRes.AwardAura,
							"award_box", fRes.AwardBoxID,
						)
					} else {
						consecLosses++
						slog.Info("禁地之争挑战未通关",
							"role_id", roleID,
							"seq", info.Seq,
							"hidden_seq", info.HiddenSeq,
							"losses", consecLosses,
						)
						if consecLosses >= forbiddenAreaMaxLosses {
							summary := formatForbiddenAreaSummary(info, cleared) + "（当前关卡战力不足，6小时后重试）"
							scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
								StatusHint: scheduler.StatusCooling,
								Summary:    summary,
								Items:      buildForbiddenAreaItems(info),
							})
							return scheduler.NewCooldown(6*time.Hour, summary)
						}
					}
				case protocol.ForbiddenAreaCompleteAll:
					info.Seq = protocol.ForbiddenAreaNormalMaxSeq + 1
					info.HiddenSeq = protocol.ForbiddenAreaHiddenMaxSeq + 1
				case protocol.ForbiddenAreaFunctionNoOpen:
					scheduler.ReportNotOpen(ctx, "禁地之争功能尚未开放")
					return nil
				case protocol.ForbiddenAreaLevelLimit:
					summary := formatForbiddenAreaSummary(info, cleared) + "（达到等级上限）"
					scheduler.ReportCompleted(ctx, summary, buildForbiddenAreaItems(info)...)
					return nil
				case protocol.ForbiddenAreaCDTime:
					cdRetries++
					if cdRetries > 3 {
						return scheduler.NewCooldown(5*time.Minute, "禁地之争战斗冷却中")
					}
					if err := dungeonSleep(ctx, 2*time.Second); err != nil {
						return err
					}
				default:
					slog.Info("禁地之争挑战返回非成功", "role_id", roleID, "code", fRes.Result, "reason", protocol.ForbiddenAreaResultName(fRes.Result))
					step = forbiddenAreaMaxSteps
				}
			}

			summary := formatForbiddenAreaSummary(info, cleared)
			scheduler.ReportCompleted(ctx, summary, buildForbiddenAreaItems(info)...)
			slog.Info("禁地之争例程完成",
				"role_id", roleID,
				"seq", info.Seq,
				"hidden_seq", info.HiddenSeq,
				"fights", fightsDone,
				"cleared", cleared,
			)
			return nil
		},
	)
}

func forbiddenAreaProgressCounts(info *protocol.ForbiddenAreaInfo) (normalDone, hiddenDone int) {
	normalDone = int(info.Seq) - 1
	if normalDone < 0 {
		normalDone = 0
	}
	if normalDone > int(protocol.ForbiddenAreaNormalMaxSeq) {
		normalDone = int(protocol.ForbiddenAreaNormalMaxSeq)
	}
	hiddenDone = int(info.HiddenSeq) - 1
	if hiddenDone < 0 {
		hiddenDone = 0
	}
	if hiddenDone > int(protocol.ForbiddenAreaHiddenMaxSeq) {
		hiddenDone = int(protocol.ForbiddenAreaHiddenMaxSeq)
	}
	return normalDone, hiddenDone
}

func formatForbiddenAreaSummary(info *protocol.ForbiddenAreaInfo, cleared int) string {
	normalDone, hiddenDone := forbiddenAreaProgressCounts(info)
	if info.AllCleared() {
		return "禁地之争（普通50关 + 神秘层10关）已全部通关"
	}
	base := fmt.Sprintf("禁地之争：普通 %d/%d 关，神秘层 %d/%d 关",
		normalDone, protocol.ForbiddenAreaNormalMaxSeq, hiddenDone, protocol.ForbiddenAreaHiddenMaxSeq)
	if cleared > 0 {
		base += fmt.Sprintf("（本次推进 %d 关）", cleared)
	}
	return base
}

func buildForbiddenAreaItems(info *protocol.ForbiddenAreaInfo) []scheduler.ProgressItem {
	normalDone, hiddenDone := forbiddenAreaProgressCounts(info)
	return []scheduler.ProgressItem{
		{
			Key: "normal", Label: "普通层",
			Status: map[bool]string{true: "done", false: "pending"}[normalDone >= int(protocol.ForbiddenAreaNormalMaxSeq)],
			Detail: fmt.Sprintf("%d/%d 关", normalDone, protocol.ForbiddenAreaNormalMaxSeq),
		},
		{
			Key: "hidden", Label: "神秘层",
			Status: map[bool]string{true: "done", false: "pending"}[hiddenDone >= int(protocol.ForbiddenAreaHiddenMaxSeq)],
			Detail: fmt.Sprintf("%d/%d 关", hiddenDone, protocol.ForbiddenAreaHiddenMaxSeq),
		},
	}
}
