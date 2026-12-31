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
	linkFatePveCallTimeout  = 10 * time.Second
	linkFatePveFightTimeout = 20 * time.Second
	linkFatePveMaxSteps     = 25
	linkFatePveMaxLosses    = 2
)

// NewLinkFatePveRoutine 构造「缘劫之谷」推进例程 (Mod_LinkFatePve_Base, Module 233, FunctionID=141, 0 元宝)。
// 按生缘劫→尘缘劫→情缘劫→宿缘劫→心缘劫（共 25 关）顺序逐关推进未通关/未满三星的已解锁关卡，
// 遇战力卡关（连续 2 次未提升）自动休眠 6 小时，全部通关后标记完成。
func NewLinkFatePveRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"link_fate_pve",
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

			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDLinkFatePve)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				return scheduler.NewCooldown(10*time.Minute, "缘劫之谷功能开放状态查询失败")
			}
			if !open {
				scheduler.ReportNotOpen(ctx, "缘劫之谷功能尚未开放（需通关明镜城静咫镇1）")
				return nil
			}

			caller := kit.NewCaller(ctx, session, linkFatePveCallTimeout)
			fetchProgress := func() (map[int8]int8, error) {
				resp, err := caller.Call(protocol.BuildLinkFatePveGetInfoPacket(), protocol.ActionIDLinkFatePveGetInfo)
				if err != nil {
					return nil, err
				}
				list, err := protocol.ParseLinkFatePveInfo(resp.Payload)
				if err != nil {
					return nil, err
				}
				m := make(map[int8]int8, len(list))
				for _, it := range list {
					m[it.SeqID] = it.Star
				}
				return m, nil
			}

			stars, err := fetchProgress()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "缘劫之谷面板无回包")
			}

			playerLv := int32(session.GetPlayerState().Level)
			clearedCount := func(m map[int8]int8) (passed, threeStar int) {
				for _, st := range protocol.LinkFatePveStages {
					if s := m[st.SeqID]; s > 0 {
						passed++
						if s >= 3 {
							threeStar++
						}
					}
				}
				return
			}

			// 优先推进尚未通关的下一关（seq_id 顺序）；全部已通但有未满三星的关卡则尝试补星一次。
			pickNextTarget := func(m map[int8]int8, skipped map[int8]bool) (protocol.LinkFatePveStageMeta, bool, int32) {
				var levelLockedNeed int32
				for _, st := range protocol.LinkFatePveStages {
					if m[st.SeqID] > 0 {
						continue
					}
					if playerLv > 0 && playerLv < st.NeedLevel {
						if levelLockedNeed == 0 {
							levelLockedNeed = st.NeedLevel
						}
						break
					}
					if !skipped[st.SeqID] {
						return st, true, 0
					}
					break
				}
				// 未通关卡要么已全通，要么卡等级/卡战力；检查是否有已通但未满三星的关卡可补星
				for _, st := range protocol.LinkFatePveStages {
					if s := m[st.SeqID]; s > 0 && s < 3 && !skipped[st.SeqID] {
						if playerLv == 0 || playerLv >= st.NeedLevel {
							return st, true, levelLockedNeed
						}
					}
				}
				return protocol.LinkFatePveStageMeta{}, false, levelLockedNeed
			}

			fightsDone := 0
			progressed := 0
			consecLosses := 0
			skipped := make(map[int8]bool)

			for step := 0; step < linkFatePveMaxSteps && ctx.Err() == nil; step++ {
				target, ok, _ := pickNextTarget(stars, skipped)
				if !ok {
					break
				}
				prevStar := stars[target.SeqID]
				fResp, fErr := caller.Call(protocol.BuildLinkFatePveFightPacket(target.SeqID), protocol.ActionIDLinkFatePveFight, linkFatePveFightTimeout)
				if fErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("缘劫之谷挑战无回包", "role_id", roleID, "seq_id", target.SeqID, "err", fErr)
					break
				}
				fRes, pErr := protocol.ParseLinkFatePveFight(fResp.Payload)
				if pErr != nil {
					break
				}
				switch fRes.Result {
				case protocol.LinkFatePveSuccess:
					fightsDone++
					if err := dungeonSleep(ctx, 350*time.Millisecond); err != nil {
						return err
					}
					nextStars, nErr := fetchProgress()
					if nErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					stars = nextStars
					newStar := stars[target.SeqID]
					if newStar > prevStar {
						progressed++
						consecLosses = 0
						slog.Info("缘劫之谷通关推进成功",
							"role_id", roleID,
							"trial", protocol.LinkFatePveTrialName(target.TrialID),
							"seq_id", target.SeqID,
							"star_before", prevStar,
							"star_after", newStar,
						)
					} else {
						consecLosses++
						skipped[target.SeqID] = true
						slog.Info("缘劫之谷挑战未提升星级",
							"role_id", roleID,
							"trial", protocol.LinkFatePveTrialName(target.TrialID),
							"seq_id", target.SeqID,
							"star", newStar,
							"losses", consecLosses,
						)
						if consecLosses >= linkFatePveMaxLosses {
							passed, threeStar := clearedCount(stars)
							summary := fmt.Sprintf("已通关 %d/%d 关（三星 %d），第 %d 关战力不足待提升",
								passed, len(protocol.LinkFatePveStages), threeStar, target.SeqID)
							scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
								StatusHint: scheduler.StatusCooling,
								Summary:    summary,
								Items: []scheduler.ProgressItem{
									{Key: "progress", Label: "缘劫之谷进度", Status: "pending", Detail: fmt.Sprintf("%d/%d 关（三星 %d）", passed, len(protocol.LinkFatePveStages), threeStar)},
								},
							})
							return scheduler.NewCooldown(6*time.Hour, summary)
						}
					}
				case protocol.LinkFatePveCD:
					waitSec := fRes.CDTime
					if waitSec > 1000 {
						waitSec /= 1000
					}
					if waitSec > 0 && waitSec <= 5 {
						if err := dungeonSleep(ctx, time.Duration(waitSec+1)*time.Second); err != nil {
							return err
						}
						continue
					}
					cd := time.Duration(max(waitSec, 5)) * time.Second
					if cd > 30*time.Minute {
						cd = 30 * time.Minute
					}
					return scheduler.NewCooldown(cd, "缘劫之谷战斗冷却中")
				case protocol.LinkFatePveCompleteAll:
					passed, threeStar := clearedCount(stars)
					scheduler.ReportCompleted(ctx, fmt.Sprintf("缘劫之谷已全部通关（%d/%d 关，三星 %d）", passed, len(protocol.LinkFatePveStages), threeStar))
					return nil
				case protocol.LinkFatePveLevelLimit, protocol.LinkFatePveLock:
					skipped[target.SeqID] = true
					slog.Info("缘劫之谷关卡受限停止", "role_id", roleID, "seq_id", target.SeqID, "reason", protocol.LinkFatePveResultName(fRes.Result))
				default:
					slog.Info("缘劫之谷挑战返回非成功", "role_id", roleID, "seq_id", target.SeqID, "code", fRes.Result, "reason", protocol.LinkFatePveResultName(fRes.Result))
					skipped[target.SeqID] = true
				}
			}

			passed, threeStar := clearedCount(stars)
			_, _, needLv := pickNextTarget(stars, skipped)
			total := len(protocol.LinkFatePveStages)
			summary := fmt.Sprintf("缘劫之谷 %d/%d 关（三星 %d）", passed, total, threeStar)
			if progressed > 0 {
				summary += fmt.Sprintf("，本次推进 %d 关", progressed)
			} else if needLv > 0 {
				summary += fmt.Sprintf("，下一关需 Lv.%d", needLv)
			} else if passed >= total && threeStar >= total {
				summary = fmt.Sprintf("缘劫之谷 %d/%d 关已全部三星通关", passed, total)
			}
			scheduler.ReportCompleted(ctx, summary,
				scheduler.ProgressItem{
					Key: "progress", Label: "缘劫之谷进度",
					Status: map[bool]string{true: "done", false: "pending"}[passed >= total],
					Detail: fmt.Sprintf("%d/%d 关（三星 %d）", passed, total, threeStar),
				},
			)
			slog.Info("缘劫之谷例程完成",
				"role_id", roleID,
				"passed", passed,
				"three_star", threeStar,
				"fights", fightsDone,
				"progressed", progressed,
			)
			return nil
		},
	)
}

func dungeonSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
