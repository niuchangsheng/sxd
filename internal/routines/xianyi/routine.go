package xianyi

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// NewXianYiDaoZhengRoutine 构造「仙弈道争」全闭环自动化例程 (Mod 892 + Mod 893, 0 元宝)。
func NewXianYiDaoZhengRoutine(cfg config.XianYiDaoZhengConfig) scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"xian_yi_dao_zheng",
		"dungeon",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -8),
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
			roleID := session.RoleID()
			caller := kit.NewCaller(ctx, session, xianYiCallTimeout)

			// 1. 局外同步：领满所有免费奖励 + 自动按优先级激活秘籍节点
			snap := SyncOutsideAndClaimAll(ctx, caller, roleID)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if !snap.SeasonActive {
				scheduler.ReportNotOpen(ctx, "仙弈道争当前不在赛季开放期或功能未开放")
				return nil
			}

			maxGames := cfg.MaxGamesPerRun
			if maxGames <= 0 {
				maxGames = 10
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

			for g := 0; g < maxGames && ctx.Err() == nil; g++ {
				goal := PlanRunGoal(cfg, snap, unlockedDiffs, recentLosses)
				gs := PlayOneGame(ctx, caller, roleID, goal, snap)
				if gs.AbortErr != nil {
					return gs.AbortErr
				}
				if gs.Stage == 0 && gs.Round == 0 && !gs.Cleared {
					// 功能未开放或不在赛季期
					break
				}
				gamesPlayed++
				if gs.Cleared {
					gamesCleared++
					recentLosses = 0
				} else {
					recentLosses++
				}
				lastDetail = fmt.Sprintf("难度%d(%s) %s评级 余血%d", gs.DifficultyID, gs.CompName, gs.Rating, gs.FinalHP)

				// 局后立刻同步局外状态、领奖并自动点新解锁的秘籍天赋
				post := SyncOutsideAndClaimAll(ctx, caller, roleID)
				if abort := caller.AbortErr(); abort != nil {
					return abort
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
				"summary", summary,
			)

			needWeek := snap.Main != nil && snap.Main.WeekScore < targetWeek
			notMaxed := snap.Main != nil &&
				(snap.Main.MatchLevel < 100 || countActiveSkillNodes(snap) < len(protocol.XianYiSkillBookNodes))
			// 在外围等级未满 Lv.100 或秘籍节点未满 54/54 之前，非 farm_week 模式始终持续挑战；
			// 开启 ContinueAfterWeekCap 后即使满级满秘籍也可继续冲境/收割剩余挑战。
			needGrowth := cfg.Mode != "farm_week" && snap.Main != nil &&
				(notMaxed || (cfg.ContinueAfterWeekCap && (len(snap.UnfinishedChallenge) > 0 || cfg.Mode == "climb")))

			cooldownMins := cfg.CooldownMinutes
			if cooldownMins <= 0 {
				if needWeek || notMaxed {
					cooldownMins = 1 // 未满级/未满秘籍仅短暂让出 1 分钟给其他日常任务，随后立刻续打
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

			if needWeek || needGrowth {
				reasonTag := fmt.Sprintf("（%d分钟后续刷周分）", cooldownMins)
				if !needWeek {
					reasonTag = fmt.Sprintf("（%d分钟后续刷等级/秘籍/境界与成就）", cooldownMins)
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
