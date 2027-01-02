package xianyi

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	xianYiRoutineName         = "xian_yi_dao_zheng"
	defaultXianYiMaxGames     = 6
	xianYiYieldLookahead      = 0 // 仅在局间探测已就绪(readyAt<=now)任务时让路，禁止提前2分钟空转抢让
	xianYiYieldWakeBuffer     = 60 * time.Second
	xianYiMidnightPreMinutes  = 58 // 23:58 起停止开新局，避免跨零点占用城镇上下文
	xianYiMidnightResumeMin   = 20 // 00:20 零点日常重置高峰结束后自动恢复
)

// xianYiNow 可在单元测试中替换，默认使用系统当前本地时间。
var xianYiNow = time.Now

type stuckRoundKey struct {
	diffID int32
	stage  int8
	round  int8
}

var (
	stuckFightMu     sync.Mutex
	stuckFightCounts = make(map[string]struct {
		key   stuckRoundKey
		count int
	})
)

func recordFightTimeout(roleID string, diffID int32, stage, round int8) int {
	stuckFightMu.Lock()
	defer stuckFightMu.Unlock()
	k := stuckRoundKey{diffID: diffID, stage: stage, round: round}
	cur := stuckFightCounts[roleID]
	if cur.key == k {
		cur.count++
	} else {
		cur.key = k
		cur.count = 1
	}
	stuckFightCounts[roleID] = cur
	return cur.count
}

func clearFightTimeout(roleID string) {
	stuckFightMu.Lock()
	delete(stuckFightCounts, roleID)
	stuckFightMu.Unlock()
}

// midnightBlackoutUntil 判断给定时间是否处于零点重置避让窗 (23:58 ~ 00:20)。
// 若命中，返回本次避让截止时间（对应自然日 00:20:00）与 true。
func midnightBlackoutUntil(now time.Time) (time.Time, bool) {
	h, m := now.Hour(), now.Minute()
	if h == 0 && m < xianYiMidnightResumeMin {
		until := time.Date(now.Year(), now.Month(), now.Day(), 0, xianYiMidnightResumeMin, 0, 0, now.Location())
		return until, true
	}
	if h == 23 && m >= xianYiMidnightPreMinutes {
		nextDay := now.AddDate(0, 0, 1)
		until := time.Date(nextDay.Year(), nextDay.Month(), nextDay.Day(), 0, xianYiMidnightResumeMin, 0, 0, now.Location())
		return until, true
	}
	return time.Time{}, false
}

// computeYieldWakeAt 计算让路给其他更高优先级任务后的唤醒时间点。
// 若阻断任务已就绪 (nextReadyAt <= now)，小幅缓冲 15s 让调度器先执行阻断任务直至完成；
// 若阻断任务即将到期 (nextReadyAt > now)，则睡到 nextReadyAt + 15s，避免在阻断任务启动前无意义空醒。
func computeYieldWakeAt(now, nextReadyAt time.Time) time.Time {
	wakeAt := now.Add(xianYiYieldWakeBuffer)
	if nextReadyAt.After(now) {
		if candidate := nextReadyAt.Add(xianYiYieldWakeBuffer); candidate.After(wakeAt) {
			wakeAt = candidate
		}
	}
	if until, blocked := midnightBlackoutUntil(wakeAt); blocked && until.After(wakeAt) {
		return until
	}
	return wakeAt
}

// resolveXianYiPriority 解析配置项 xian_yi_dao_zheng.priority：
// 支持命名档位 idle(1)/low(10)/normal(50)/high(100)/core(300) 或 1~490 数字（严禁超过系统级 PhaseSystem=500），默认 idle(1)。
func resolveXianYiPriority(raw string) scheduler.RoutinePriority {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "idle":
		return scheduler.PhasePriority(scheduler.PhaseIdle, 0)
	case "low":
		return scheduler.PriorityLow
	case "normal", "standard":
		return scheduler.PriorityNormal
	case "high":
		return scheduler.PhasePriority(scheduler.PhaseHighPriority, 0)
	case "core":
		return scheduler.PhasePriority(scheduler.PhaseCoreLoop, 0)
	default:
		if n, err := strconv.Atoi(s); err == nil {
			if n < 1 {
				n = 1
			}
			if n > int(scheduler.PhaseSystem)-10 {
				n = int(scheduler.PhaseSystem) - 10
			}
			return scheduler.RoutinePriority(n)
		}
		slog.Warn("未知的 xian_yi_dao_zheng.priority 配置，回退为默认 idle(1)", "priority", raw)
		return scheduler.PhasePriority(scheduler.PhaseIdle, 0)
	}
}

// NewXianYiDaoZhengRoutine 构造「仙弈道争」全闭环自动化例程 (Mod 892 + Mod 893, 0 元宝)。
//
// 采用「三层空闲填充（Idle-Filler）」防抢占调度策略：
//  1. 最低调度优先级 (PhaseIdle = 1 < PriorityLow = 10)：任意常规/低优/限时/PVP 任务就绪时一律先跑完再轮到仙弈；
//  2. 小切片 (默认 3 局) + 每局边界动态让路 (ShouldYieldToOtherRoutine 提前 2 分钟探测)：阶位赛/世界Boss/日常临近时当场刹车让路；
//  3. 零点重置避让窗 (23:58 ~ 00:20)：避开零点集中清日常与城镇敏感玩法，00:20 自动恢复。
func NewXianYiDaoZhengRoutine(cfg config.XianYiDaoZhengConfig) scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		xianYiRoutineName,
		"dungeon",
		scheduler.ScheduleCron,
		resolveXianYiPriority(cfg.Priority),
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
			if session.State() != client.StateActive {
				return nil
			}

			// 零点重置高峰避让：不发送任何局外/开局协议，干净挂起至 00:20。
			if until, blocked := midnightBlackoutUntil(xianYiNow()); blocked {
				msg := fmt.Sprintf("避让零点重置高峰（00:00~00:%02d），%s 自动恢复", xianYiMidnightResumeMin, until.Format("15:04"))
				slog.Info("仙弈道争避让零点重置高峰", "role_id", session.RoleID(), "resume_at", until.Format(time.RFC3339))
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCooling,
					Summary:    "仙弈道争：" + msg,
				})
				return scheduler.NewCooldownUntil(until, msg)
			}

			roleID := session.RoleID()
			caller := kit.NewCaller(ctx, session, xianYiCallTimeout)

			// 1. 局外同步：领满所有免费奖励 + 自动按优先级激活秘籍节点
			snap := SyncOutsideAndClaimAll(ctx, caller, roleID)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if !snap.StepQueried {
				msg := "仙弈道争：局外状态查询超时，2分钟后自动重试"
				slog.Warn("仙弈道争局外 893/0 查询无回包，转短冷却重试而非误判未开放", "role_id", roleID)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCooling,
					Summary:    msg,
				})
				return scheduler.NewCooldown(2*time.Minute, msg)
			}
			if !snap.SeasonActive {
				scheduler.ReportNotOpen(ctx, "仙弈道争当前不在赛季开放期或功能未开放")
				return nil
			}

			maxGames := cfg.MaxGamesPerRun
			if maxGames <= 0 {
				maxGames = defaultXianYiMaxGames
			}
			targetWeek := int32(cfg.TargetWeekScore)
			if targetWeek <= 0 {
				targetWeek = protocol.XianYiOutsideWeekScoreLimit
			}

			// 若处于 farm_week 模式且周分已满，直接结束
			if cfg.Mode == "farm_week" && snap.Main != nil && snap.Main.WeekScore >= targetWeek {
				summary := formatRoutineSummary(snap, 0, 0, "")
				scheduler.ReportCompleted(ctx, summary, buildRoutineItems(snap, 0, 0)...)
				return nil
			}

			// 拉取已解锁难度列表
			var unlockedDiffs []int32
			if dResp, dErr := caller.Call(protocol.BuildXianYiGetDifficultyInfoPacket(), protocol.ActionIDXianYiGetDifficultyInfo); dErr == nil && dResp != nil {
				if list, pErr := protocol.ParseXianYiDifficultyInfo(dResp.Payload); pErr == nil {
					unlockedDiffs = list
				}
			}

			gamesPlayed := 0
			gamesCleared := 0
			recentLosses := 0
			lastDetail := ""
			var (
				blackoutUntil time.Time
				yieldedTo     string
				yieldNextAt   time.Time
				interrupted   bool
			)

			for g := 0; g < maxGames && ctx.Err() == nil; g++ {
				// 每局开始前检查是否进入零点避让窗或有高优/定时任务临近，做到单局级快速让路
				if until, blocked := midnightBlackoutUntil(xianYiNow()); blocked {
					blackoutUntil = until
					slog.Info("仙弈道争临近零点暂停续打",
						"role_id", roleID,
						"games_played", gamesPlayed,
						"resume_at", until.Format(time.RFC3339),
					)
					break
				}
				if g > 0 {
					if yield, nextAt, blocker := scheduler.ShouldYieldToOtherRoutine(ctx, xianYiRoutineName, xianYiYieldLookahead); yield {
						yieldedTo = blocker
						yieldNextAt = nextAt
						slog.Info("仙弈道争局间让路给已就绪任务",
							"role_id", roleID,
							"blocker", blocker,
							"blocker_ready_at", nextAt.Format(time.RFC3339),
							"games_played", gamesPlayed,
						)
						break
					}
				}

				goal := PlanRunGoal(cfg, snap, unlockedDiffs, recentLosses)
				gs := PlayOneGame(ctx, caller, roleID, goal, snap)
				if gs.AbortErr != nil {
					return gs.AbortErr
				}
				if gs.Stage == 0 && gs.Round == 0 && !gs.Cleared {
					// 功能未开放或不在赛季期
					break
				}
				// 若对局中途因网络超时（如 892/14 无回包）未完成结算：
				// - 首次超时保留残局、2分钟后重试（兼容偶发网络抖动）；
				// - 同一局同一回合连续 2 次 892/14 无回包（服务端战斗引擎卡死死局）时，自动调用 892/15 quit_game 止损脱困并开启新局！
				if !gs.Cleared && gs.FinalHP > 0 && gs.Rating == "" {
					if gs.FightTimeout {
						strikes := recordFightTimeout(roleID, gs.DifficultyID, gs.Stage, gs.Round)
						if strikes >= 2 {
							slog.Warn("仙弈道争同一回合连续开战无回包，判定服务端死局并自动结算脱困",
								"role_id", roleID, "diff_id", gs.DifficultyID, "stage", gs.Stage, "round", gs.Round, "strikes", strikes)
							_, _ = caller.Call(protocol.BuildXianYiQuitGamePacket(), protocol.ActionIDXianYiQuitGame)
							clearFightTimeout(roleID)
							lastDetail = fmt.Sprintf("难度%d(%s) %d-%d卡死已止损脱困", gs.DifficultyID, gs.CompName, gs.Stage, gs.Round)
							interrupted = true
							break
						}
					}
					interrupted = true
					lastDetail = fmt.Sprintf("难度%d(%s) %d-%d中途超时 余血%d", gs.DifficultyID, gs.CompName, gs.Stage, gs.Round, gs.FinalHP)
					slog.Warn("仙弈道争对局中途超时，将在短冷却后自动续打", "role_id", roleID, "detail", lastDetail)
					break
				}
				clearFightTimeout(roleID)
				gamesPlayed++
				if gs.Cleared {
					gamesCleared++
					recentLosses = 0
				} else {
					recentLosses++
				}
				lastDetail = fmt.Sprintf("难度%d(%s) %s评级 余血%d", gs.DifficultyID, gs.CompName, gs.Rating, gs.FinalHP)

				// 局后立刻同步局外状态、领奖并自动点新解锁的秘籍天赋；若同步超时 (post.Main==nil) 严禁覆盖有效 snap！
				post := SyncOutsideAndClaimAll(ctx, caller, roleID)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if post == nil || post.Main == nil {
					interrupted = true
					slog.Warn("仙弈道争局后同步超时，保留旧快照并短冷却重试", "role_id", roleID)
					break
				}
				post.ActivatedSkillNodes += snap.ActivatedSkillNodes
				post.AwardsClaimed += snap.AwardsClaimed
				snap = post

				// 刷新难度列表（可能刚升境解锁了更高难度）
				if dResp, dErr := caller.Call(protocol.BuildXianYiGetDifficultyInfoPacket(), protocol.ActionIDXianYiGetDifficultyInfo); dErr == nil && dResp != nil {
					if list, pErr := protocol.ParseXianYiDifficultyInfo(dResp.Payload); pErr == nil {
						unlockedDiffs = list
					}
				}

				// 周积分已达目标且非冲境/成就模式则提前收敛
				if cfg.Mode == "farm_week" && snap.Main != nil && snap.Main.WeekScore >= targetWeek {
					break
				}
				// 连续失利 3 局则暂停本轮，避免无意义空转
				if recentLosses >= 3 {
					break
				}
			}

			summary := formatRoutineSummary(snap, gamesPlayed, gamesCleared, lastDetail)
			items := buildRoutineItems(snap, gamesPlayed, gamesCleared)
			slog.Info("仙弈道争本轮执行完成",
				"role_id", roleID,
				"games_played", gamesPlayed,
				"games_cleared", gamesCleared,
				"skill_nodes", snap.ActivatedSkillNodes,
				"total_skill_nodes", countActiveSkillNodes(snap),
				"awards_claimed", snap.AwardsClaimed,
				"yielded_to", yieldedTo,
				"summary", summary,
			)

			// 中途超时或主面板同步失败时，绝不可调用 ReportCompleted 挂起 24 小时，统一 2 分钟短冷却续打！
			if interrupted || snap == nil || snap.Main == nil {
				reasonTag := "（对局或同步超时，2分钟后自动续打）"
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCooling,
					Summary:    summary + reasonTag,
					Items:      items,
				})
				return scheduler.NewCooldown(2*time.Minute, summary+reasonTag)
			}

			needWeek := snap.Main != nil && snap.Main.WeekScore < targetWeek
			notMaxed := snap.Main != nil &&
				(snap.Main.MatchLevel < 100 || countActiveSkillNodes(snap) < len(protocol.XianYiSkillBookNodes))
			// 在外围等级未满 Lv.100 或秘籍节点未满 54/54 之前，非 farm_week 模式始终持续挑战；
			// 开启 ContinueAfterWeekCap 后即使满级满秘籍也可继续冲境/收割剩余挑战。
			needGrowth := cfg.Mode != "farm_week" && snap.Main != nil &&
				(notMaxed || (cfg.ContinueAfterWeekCap && (len(snap.UnfinishedChallenge) > 0 || cfg.Mode == "climb")))

			if needWeek || needGrowth {
				if !blackoutUntil.IsZero() {
					reasonTag := fmt.Sprintf("（避让零点重置高峰，%s 自动恢复）", blackoutUntil.Format("15:04"))
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusCooling,
						Summary:    summary + reasonTag,
						Items:      items,
					})
					return scheduler.NewCooldownUntil(blackoutUntil, summary+reasonTag)
				}

				if yieldedTo != "" {
					wakeAt := computeYieldWakeAt(xianYiNow(), yieldNextAt)
					reasonTag := fmt.Sprintf("（主动让路给 %s，完成后自动续打）", yieldedTo)
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusCooling,
						Summary:    summary + reasonTag,
						Items:      items,
					})
					return scheduler.NewCooldownUntil(wakeAt, summary+reasonTag)
				}

				cooldownMins := cfg.CooldownMinutes
				if cooldownMins <= 0 {
					if needWeek || notMaxed {
						cooldownMins = 5 // 最低优先级空闲填充：每轮连打后平稳休息 5 分钟，避免高频来回切换
					} else {
						cooldownMins = 15
					}
				} else if cooldownMins < 1 {
					cooldownMins = 1
				}
				// 连续失利 3 局或本轮未成功开局时仅短暂冷却重试，绝不提前标记当日完成而停打整天！
				if recentLosses >= 3 && cooldownMins < 3 {
					cooldownMins = 3
				} else if gamesPlayed == 0 && cooldownMins < 5 {
					cooldownMins = 5
				}
				cooldownDur := time.Duration(cooldownMins) * time.Minute
				now := xianYiNow()
				if until, blocked := midnightBlackoutUntil(now.Add(cooldownDur)); blocked {
					reasonTag := fmt.Sprintf("（避让零点重置高峰，%s 自动恢复）", until.Format("15:04"))
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusCooling,
						Summary:    summary + reasonTag,
						Items:      items,
					})
					return scheduler.NewCooldownUntil(until, summary+reasonTag)
				}

				reasonTag := fmt.Sprintf("（空闲填充，%d分钟后续刷周分）", cooldownMins)
				if !needWeek {
					reasonTag = fmt.Sprintf("（空闲填充，%d分钟后续刷等级/秘籍/境界与成就）", cooldownMins)
				}
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCooling,
					Summary:    summary + reasonTag,
					Items:      items,
				})
				return scheduler.NewCooldown(cooldownDur, summary)
			}

			scheduler.ReportCompleted(ctx, summary, items...)
			return nil
		},
	)
}

func formatRoutineSummary(snap *OutsideSnapshot, played, cleared int, lastDetail string) string {
	weekScore := int32(0)
	jjID := int32(0)
	lv := int32(0)
	if snap != nil && snap.Main != nil {
		weekScore = snap.Main.WeekScore
		jjID = snap.Main.JingJieID
		lv = snap.Main.MatchLevel
	}
	activeNodes := countActiveSkillNodes(snap)
	s := fmt.Sprintf("仙弈道争：周分 %d/%d，等级 Lv.%d，秘籍 %d/%d，境 %d", weekScore, protocol.XianYiOutsideWeekScoreLimit, lv, activeNodes, len(protocol.XianYiSkillBookNodes), jjID)
	if played > 0 {
		s += fmt.Sprintf("（本轮 %d 局胜 %d，%s）", played, cleared, lastDetail)
	}
	if snap != nil && snap.ActivatedSkillNodes > 0 {
		s += fmt.Sprintf("，点亮秘籍 %d 项", snap.ActivatedSkillNodes)
	}
	if snap != nil && snap.AwardsClaimed > 0 {
		s += fmt.Sprintf("，领奖 %d 项", snap.AwardsClaimed)
	}
	return s
}

func buildRoutineItems(snap *OutsideSnapshot, played, cleared int) []scheduler.ProgressItem {
	weekScore := int32(0)
	jjID := int32(0)
	lv := int32(0)
	if snap != nil && snap.Main != nil {
		weekScore = snap.Main.WeekScore
		jjID = snap.Main.JingJieID
		lv = snap.Main.MatchLevel
	}
	wkStatus := "pending"
	if weekScore >= protocol.XianYiOutsideWeekScoreLimit {
		wkStatus = "done"
	}
	return []scheduler.ProgressItem{
		{
			Key:    "week_score",
			Label:  "周积分进度",
			Status: wkStatus,
			Detail: fmt.Sprintf("%d / %d", weekScore, protocol.XianYiOutsideWeekScoreLimit),
		},
		{
			Key:    "rank",
			Label:  "境界与秘籍",
			Status: "done",
			Detail: fmt.Sprintf("第 %d 境 · Lv.%d/100 · 秘籍 %d/%d", jjID, lv, countActiveSkillNodes(snap), len(protocol.XianYiSkillBookNodes)),
		},
		{
			Key:    "session",
			Label:  "本轮战绩",
			Status: "done",
			Detail: fmt.Sprintf("%d 局（通关 %d）", played, cleared),
		},
	}
}

func countActiveSkillNodes(snap *OutsideSnapshot) int {
	if snap == nil || snap.SkillBook == nil {
		return 0
	}
	return len(snap.SkillBook.ActiveNodes)
}
