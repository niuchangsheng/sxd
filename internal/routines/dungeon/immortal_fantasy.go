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
	immortalFantasyCallTimeout  = 10 * time.Second
	immortalFantasyFightTimeout = 20 * time.Second
	immortalFantasyMaxSteps     = 40
	immortalFantasyMaxLosses    = 2
)

// NewImmortalFantasyPveRoutine 构造「神仙幻境」通关推进例程 (Mod_ImmortalFantasy_Base, Module 102, FunctionID=84, 0 元宝)。
// 自动按官方 6 章 59 步状态机推进：剧情动画(6/7/8) → NPC对话(5) / 拾取道具(4) / 开宝箱(2) / 猜拳(1) / 投骰子(3) / 战斗(10)，
// 全部 6 章通关后自动收敛，今日次数耗尽挂起到次日 00:05。
func NewImmortalFantasyPveRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"immortal_fantasy_pve",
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

			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDImmortalFantasy)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				return scheduler.NewCooldown(10*time.Minute, "神仙幻境功能开放状态查询失败")
			}
			if !open {
				scheduler.ReportNotOpen(ctx, "神仙幻境功能尚未开放（需通关长安城奈何桥9）")
				return nil
			}

			caller := kit.NewCaller(ctx, session, immortalFantasyCallTimeout)
			fetchInfo := func() (*protocol.ImmortalFantasyInfo, error) {
				resp, err := caller.Call(protocol.BuildImmortalFantasyInfoPacket(), protocol.ActionIDImmortalFantasyInfo)
				if err != nil {
					return nil, err
				}
				return protocol.ParseImmortalFantasyInfo(resp.Payload)
			}

			info, err := fetchInfo()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "神仙幻境面板无回包")
			}

			if info.AllComplete {
				scheduler.ReportCompleted(ctx, "神仙幻境（全部 6 章）已全部通关",
					scheduler.ProgressItem{Key: "progress", Label: "神仙幻境进度", Status: "done", Detail: "6/6 章全部通关"},
				)
				return nil
			}

			stepsDone := 0
			consecLosses := 0

			for step := 0; step < immortalFantasyMaxSteps && ctx.Err() == nil && !info.AllComplete; step++ {
				stageStep, found := protocol.LookupImmortalFantasyStep(info.MissionSeqID, info.StageID, info.Sequence)
				if !found {
					slog.Warn("神仙幻境未找到对应静态步骤",
						"role_id", roleID,
						"mission", info.MissionSeqID,
						"stage", info.StageID,
						"seq", info.Sequence,
					)
					break
				}

				// 1. 关卡入场剧情 & 步骤前置剧情（标志为 true 表示仍需播放）
				if info.NeedStageVideo && protocol.ImmortalFantasyStageHasVideo(info.MissionSeqID, info.StageID) {
					_, _ = caller.Call(protocol.BuildImmortalFantasyStageVideoPacket(info.MissionSeqID, info.StageID), protocol.ActionIDImmortalFantasyStageVideo)
				}
				if info.NeedPreVideo {
					_, _ = caller.Call(protocol.BuildImmortalFantasyPreVideoPacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyPreVideo)
				}

				// 2. 按步骤类型执行交互或挑战
				switch {
				case stageStep.IsNPC():
					resp, cErr := caller.Call(protocol.BuildImmortalFantasyTalkNPCPacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyTalkNPC)
					if cErr != nil || resp == nil || len(resp.Payload) < 1 {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						step = immortalFantasyMaxSteps
						continue
					}
					if resp.Payload[0] == protocol.FantasySuccess || resp.Payload[0] == protocol.FantasyAlreadyDo {
						stepsDone++
						consecLosses = 0
					} else {
						step = immortalFantasyMaxSteps
						continue
					}

				case stageStep.IsItem():
					resp, cErr := caller.Call(protocol.BuildImmortalFantasyPickUpItemPacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyPickUpItem)
					if cErr != nil || resp == nil || len(resp.Payload) < 1 {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						step = immortalFantasyMaxSteps
						continue
					}
					if resp.Payload[0] == protocol.FantasySuccess || resp.Payload[0] == protocol.FantasyAlreadyDo {
						stepsDone++
						consecLosses = 0
					} else {
						step = immortalFantasyMaxSteps
						continue
					}

				case stageStep.IsBox():
					resp, cErr := caller.Call(protocol.BuildImmortalFantasyOpenBoxPacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyOpenBox, immortalFantasyFightTimeout)
					if cErr != nil || resp == nil || len(resp.Payload) < 1 {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						step = immortalFantasyMaxSteps
						continue
					}
					code := resp.Payload[0]
					if code == protocol.FantasyTimesUseUp {
						summary := fmt.Sprintf("神仙幻境第%d章第%d关（本次推进 %d 步），今日挑战次数已用完", info.MissionSeqID, info.StageID, stepsDone)
						scheduler.ReportCompleted(ctx, summary)
						return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), summary)
					}
					if code == protocol.FantasyInsufficientLv || code == protocol.FantasyInsufficientKey {
						summary := fmt.Sprintf("神仙幻境第%d章第%d关受限（%s）", info.MissionSeqID, info.StageID, protocol.ImmortalFantasyResultName(code))
						scheduler.ReportCompleted(ctx, summary)
						return nil
					}
					if code == protocol.FantasySuccess || code == protocol.FantasyAlreadyDo {
						stepsDone++
						consecLosses = 0
					} else {
						step = immortalFantasyMaxSteps
						continue
					}

				case stageStep.IsMonster():
					if info.RemainChallengeTimes <= 0 {
						summary := fmt.Sprintf("神仙幻境第%d章第%d关（本次推进 %d 步），今日挑战次数已用完", info.MissionSeqID, info.StageID, stepsDone)
						scheduler.ReportCompleted(ctx, summary)
						return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), summary)
					}
					if stageStep.StageExpID == protocol.FantasyExpDragonBlood && info.RemainDragonBlood <= 0 {
						summary := fmt.Sprintf("神仙幻境第%d章第%d关龙血已耗尽，待次日重置", info.MissionSeqID, info.StageID)
						scheduler.ReportCompleted(ctx, summary)
						return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), summary)
					}
					// 猜拳前置 (stage_exp_id == 2, pps_flag == 1 表示需猜拳，平局重出)
					if stageStep.StageExpID == protocol.FantasyExpCaiQuan && info.NeedPSS {
						for try := 0; try < 10 && ctx.Err() == nil; try++ {
							throw := uint8(try % 3)
							pResp, pErr := caller.Call(protocol.BuildImmortalFantasyPSSPacket(info.MissionSeqID, info.StageID, info.Sequence, throw), protocol.ActionIDImmortalFantasyPSS)
							if pErr != nil || pResp == nil {
								break
							}
							pRes, parseErr := protocol.ParseImmortalFantasyPSS(pResp.Payload)
							if parseErr != nil || pRes.Result != protocol.FantasySuccess || pRes.Winner != protocol.FantasyNobody {
								break
							}
						}
					}
					// 投骰子前置 (stage_exp_id == 4, dice_flag == 1 表示需投骰子，平局重投)
					if stageStep.StageExpID == protocol.FantasyExpDice && info.NeedDice {
						for try := 0; try < 10 && ctx.Err() == nil; try++ {
							dResp, dErr := caller.Call(protocol.BuildImmortalFantasyThrowDicePacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyThrowDice)
							if dErr != nil || dResp == nil {
								break
							}
							dRes, parseErr := protocol.ParseImmortalFantasyDice(dResp.Payload)
							if parseErr != nil || dRes.Result != protocol.FantasySuccess || dRes.PlayerThrow != dRes.MonsterThrow {
								break
							}
						}
					}

					fResp, fErr := caller.Call(protocol.BuildImmortalFantasyFightPacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyFight, immortalFantasyFightTimeout)
					if fErr != nil || fResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						step = immortalFantasyMaxSteps
						continue
					}
					fRes, pErr := protocol.ParseImmortalFantasyFight(fResp.Payload)
					if pErr != nil {
						step = immortalFantasyMaxSteps
						continue
					}
					switch fRes.Result {
					case protocol.FantasyChallengeable, protocol.FantasySuccess:
						if fRes.StageClearFlag == protocol.FantasyStageClear {
							stepsDone++
							consecLosses = 0
							if info.NeedPostVideo {
								_, _ = caller.Call(protocol.BuildImmortalFantasyPostVideoPacket(info.MissionSeqID, info.StageID, info.Sequence), protocol.ActionIDImmortalFantasyPostVideo)
							}
							slog.Info("神仙幻境节点通关成功",
								"role_id", roleID,
								"mission", info.MissionSeqID,
								"stage", info.StageID,
								"seq", info.Sequence,
							)
						} else {
							consecLosses++
							slog.Info("神仙幻境战斗未通关",
								"role_id", roleID,
								"mission", info.MissionSeqID,
								"stage", info.StageID,
								"seq", info.Sequence,
								"losses", consecLosses,
							)
							if consecLosses >= immortalFantasyMaxLosses {
								summary := fmt.Sprintf("神仙幻境第%d章第%d关战力不足（本次推进 %d 步），6小时后重试", info.MissionSeqID, info.StageID, stepsDone)
								scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
									StatusHint: scheduler.StatusCooling,
									Summary:    summary,
								})
								return scheduler.NewCooldown(6*time.Hour, summary)
							}
						}
					case protocol.FantasyTimesUseUp, protocol.FantasyDragonHealthZero:
						summary := fmt.Sprintf("神仙幻境第%d章第%d关（本次推进 %d 步，%s）",
							info.MissionSeqID, info.StageID, stepsDone, protocol.ImmortalFantasyResultName(fRes.Result))
						scheduler.ReportCompleted(ctx, summary)
						return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), summary)
					case protocol.FantasyInsufficientLv:
						summary := fmt.Sprintf("神仙幻境第%d章第%d关需提升角色等级", info.MissionSeqID, info.StageID)
						scheduler.ReportCompleted(ctx, summary)
						return nil
					case protocol.FantasyStageComplete:
						stepsDone++
					default:
						slog.Info("神仙幻境挑战返回非成功", "role_id", roleID, "code", fRes.Result, "reason", protocol.ImmortalFantasyResultName(fRes.Result))
						step = immortalFantasyMaxSteps
						continue
					}

				default:
					step = immortalFantasyMaxSteps
					continue
				}

				if err := dungeonSleep(ctx, 250*time.Millisecond); err != nil {
					return err
				}
				nextInfo, nErr := fetchInfo()
				if nErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					break
				}
				// 防止原地死循环（若交互成功但步骤完全未推进且不是战斗重试）
				if !stageStep.IsMonster() &&
					nextInfo.MissionSeqID == info.MissionSeqID &&
					nextInfo.StageID == info.StageID &&
					nextInfo.Sequence == info.Sequence &&
					!nextInfo.AllComplete {
					slog.Warn("神仙幻境非战斗节点未推进，提前结束本轮",
						"role_id", roleID,
						"mission", info.MissionSeqID,
						"stage", info.StageID,
						"seq", info.Sequence,
					)
					info = nextInfo
					break
				}
				info = nextInfo
			}

			var summary string
			done := info.AllComplete
			if info.AllComplete {
				summary = fmt.Sprintf("神仙幻境（全部 6 章）已全部通关（本次推进 %d 步）", stepsDone)
			} else {
				summary = fmt.Sprintf("神仙幻境：第%d章第%d关（步 %d），本次推进 %d 步，余次 %d",
					info.MissionSeqID, info.StageID, info.Sequence, stepsDone, info.RemainChallengeTimes)
			}
			scheduler.ReportCompleted(ctx, summary,
				scheduler.ProgressItem{
					Key: "progress", Label: "神仙幻境进度",
					Status: map[bool]string{true: "done", false: "pending"}[done],
					Detail: map[bool]string{true: "6/6 章全部通关", false: fmt.Sprintf("第%d章第%d关（余次 %d）", info.MissionSeqID, info.StageID, info.RemainChallengeTimes)}[done],
				},
			)
			slog.Info("神仙幻境例程完成",
				"role_id", roleID,
				"mission", info.MissionSeqID,
				"stage", info.StageID,
				"seq", info.Sequence,
				"all_complete", info.AllComplete,
				"steps_done", stepsDone,
			)
			return nil
		},
	)
}
