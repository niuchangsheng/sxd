// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「琉璃宝阁 · 每日任务与积分领奖」(Mod_GlazePavilion_Base, Module 799 / 0x031F)：
//   - 拉取 799/0 get_state 与 799/1 main_panel_info，若未开放或未达万法界条件则优雅标记未开放；
//   - 拉取 799/3 daily_task_info，自动调用 799/4 get_daily_task 领取全部已完成的每日任务积分（活跃度 300/600/1000 及已达标的充值/消耗任务）；
//   - 若当期属于官方白名单 0 元宝免费礼包期数且尚未领取，免费调用 799/8 limited_buy 领取当期免费礼包（绝不碰任何元宝/充值礼包）；
//   - 刷新主面板后，循环调用 799/2 get_score_award 领取当前轮次已达标的积分奖励（100/300/600/1000/1500/2200/3000，支持跨轮次）；
//   - 若当日仍有未达标的活跃度任务 (300/600/1000)，自动进入 45 分钟冷却，待活跃度提升后自动补领；
//   - 严守 0 元宝红线，不自动消耗琉璃兑换商店物品。
package daily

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
	glazePavilionCallTimeout     = 6 * time.Second
	glazePavilionWaitActCooldown = 45 * time.Minute
	glazePavilionPackCooldown    = 30 * time.Minute
)

// NewGlazePavilionRoutine 构造「琉璃宝阁 · 每日任务」自动化例程 (Mod 799)。
func NewGlazePavilionRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"glaze_pavilion",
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

			caller := kit.NewCaller(ctx, session, glazePavilionCallTimeout)

			// 1. 查询开启状态 (799/0)
			stResp, err := caller.Call(
				protocol.BuildGlazePavilionGetStatePacket(),
				protocol.ActionIDGlazePavilionGetState,
			)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("琉璃宝阁状态查询无回包，视为暂未开放", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "琉璃宝阁暂未开放或无回包")
				return nil
			}
			st, err := protocol.ParseGlazePavilionGetState(stResp.Payload)
			if err != nil {
				slog.Warn("琉璃宝阁状态解析失败", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "琉璃宝阁状态解析失败")
				return nil
			}
			if st.Season <= 0 {
				slog.Info("当前角色未开放琉璃宝阁", "role_id", session.RoleID(), "season", st.Season)
				scheduler.ReportNotOpen(ctx, "当前未开放琉璃宝阁（需开启万法界）")
				return nil
			}

			fetchMainPanel := func() (*protocol.GlazePavilionMainPanel, error) {
				resp, callErr := caller.Call(
					protocol.BuildGlazePavilionMainPanelInfoPacket(),
					protocol.ActionIDGlazePavilionMainPanelInfo,
				)
				if callErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, callErr
				}
				return protocol.ParseGlazePavilionMainPanelInfo(resp.Payload)
			}

			panel, err := fetchMainPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("琉璃宝阁主面板查询失败", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "琉璃宝阁主面板暂未开放或无回包")
				return nil
			}
			if panel.Season <= 0 {
				scheduler.ReportNotOpen(ctx, "当前未开放琉璃宝阁")
				return nil
			}

			season := panel.Season
			seasonName := protocol.GlazePavilionSeasonName(season)

			var (
				dailyClaimed   int
				scoreClaimed   int
				freeGiftClaim  int
				freeGiftOwned  bool
				freeGiftAvail  bool
				packFull       bool
				actNotOpen     bool
				waitingActTask bool
				actDoneCount   int
				actTotalCount  int
				maxActValue    int32
			)

			// 2. 查询并领取每日任务积分 (799/3 + 799/4)
			taskDefs := protocol.GlazePavilionDailyTasksForSeason(season)
			dtResp, dtErr := caller.Call(
				protocol.BuildGlazePavilionDailyTaskInfoPacket(),
				protocol.ActionIDGlazePavilionDailyTaskInfo,
			)
			if dtErr != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("琉璃宝阁每日任务面板查询失败", "role_id", session.RoleID(), "error", dtErr)
			} else {
				dtList, parseErr := protocol.ParseGlazePavilionDailyTaskInfo(dtResp.Payload)
				if parseErr != nil {
					slog.Warn("琉璃宝阁每日任务解析失败", "role_id", session.RoleID(), "error", parseErr)
				} else {
					progressMap := make(map[int32]protocol.GlazePavilionDailyTaskProgress, len(dtList))
					for _, item := range dtList {
						progressMap[item.DailyTaskID] = item
					}
					for _, def := range taskDefs {
						prog := progressMap[def.ID]
						if def.TaskType == protocol.GlazePavilionTaskTypeActive {
							actTotalCount++
							if prog.TaskValue > maxActValue {
								maxActValue = prog.TaskValue
							}
						}
						if prog.IsGet {
							if def.TaskType == protocol.GlazePavilionTaskTypeActive {
								actDoneCount++
							}
							continue
						}
						if prog.TaskValue < def.NeedValue {
							if def.TaskType == protocol.GlazePavilionTaskTypeActive {
								waitingActTask = true
							}
							continue
						}
						// 已完成且未领取 -> 免费领取 (0 元宝)
						claimResp, claimErr := caller.Call(
							protocol.BuildGlazePavilionGetDailyTaskPacket(def.ID),
							protocol.ActionIDGlazePavilionGetDailyTask,
						)
						if claimErr != nil {
							if abort := caller.AbortErr(); abort != nil {
								return abort
							}
							slog.Warn("琉璃宝阁每日任务领取失败",
								"role_id", session.RoleID(), "task_id", def.ID, "task", def.Name, "error", claimErr)
							continue
						}
						code, cParseErr := protocol.ParseGlazePavilionResult(claimResp.Payload)
						if cParseErr != nil {
							slog.Warn("琉璃宝阁每日任务领取响应解析失败", "role_id", session.RoleID(), "task_id", def.ID, "error", cParseErr)
							continue
						}
						switch code {
						case protocol.GlazePavilionResultSuccess:
							dailyClaimed++
							if def.TaskType == protocol.GlazePavilionTaskTypeActive {
								actDoneCount++
							}
							slog.Info("琉璃宝阁每日任务领取成功",
								"role_id", session.RoleID(),
								"season", seasonName,
								"task_id", def.ID,
								"task", def.Name,
								"score_add", def.ScoreNum,
							)
							select {
							case <-ctx.Done():
								return ctx.Err()
							case <-time.After(180 * time.Millisecond):
							}
						case protocol.GlazePavilionResultIsGet:
							if def.TaskType == protocol.GlazePavilionTaskTypeActive {
								actDoneCount++
							}
						case protocol.GlazePavilionResultActNotOpen:
							actNotOpen = true
						case protocol.GlazePavilionResultItemPackFull:
							packFull = true
							slog.Warn("琉璃宝阁领取每日任务时背包已满", "role_id", session.RoleID(), "task_id", def.ID)
						default:
							slog.Info("琉璃宝阁每日任务暂不可领",
								"role_id", session.RoleID(),
								"task_id", def.ID,
								"task", def.Name,
								"code", code,
								"reason", protocol.GlazePavilionResultName(code),
							)
						}
						if packFull || actNotOpen {
							break
						}
					}
				}
			}

			// 3. 领取当期 0 元宝免费特卖礼包（严格白名单，绝不触碰任何付费礼包）
			if actNotOpen {
				scheduler.ReportNotOpen(ctx, "琉璃宝阁未开启（未达万法界开启条件）")
				return nil
			}
			if freeID, ok := protocol.GlazePavilionFreeGiftID(season); ok && !packFull {
				freeGiftAvail = true
				limResp, limErr := caller.Call(
					protocol.BuildGlazePavilionLimitedBuyInfoPacket(),
					protocol.ActionIDGlazePavilionLimitedBuyInfo,
				)
				if limErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("琉璃宝阁免费礼包状态查询失败", "role_id", session.RoleID(), "error", limErr)
				} else if limInfo, parseErr := protocol.ParseGlazePavilionLimitedBuyInfo(limResp.Payload); parseErr == nil {
					if limInfo.BuyTimes[freeID] >= 1 {
						freeGiftOwned = true
					} else {
						buyResp, buyErr := caller.Call(
							protocol.BuildGlazePavilionLimitedBuyPacket(freeID),
							protocol.ActionIDGlazePavilionLimitedBuy,
						)
						if buyErr != nil {
							if abort := caller.AbortErr(); abort != nil {
								return abort
							}
							slog.Warn("琉璃宝阁免费礼包领取失败", "role_id", session.RoleID(), "limited_id", freeID, "error", buyErr)
						} else if code, cErr := protocol.ParseGlazePavilionResult(buyResp.Payload); cErr == nil {
							switch code {
							case protocol.GlazePavilionResultSuccess:
								freeGiftClaim = 1
								freeGiftOwned = true
								slog.Info("琉璃宝阁免费礼包领取成功",
									"role_id", session.RoleID(), "season", seasonName, "limited_id", freeID)
							case protocol.GlazePavilionResultBuyLimit, protocol.GlazePavilionResultIsGet:
								freeGiftOwned = true
							case protocol.GlazePavilionResultActNotOpen:
								actNotOpen = true
							case protocol.GlazePavilionResultItemPackFull:
								packFull = true
								slog.Warn("琉璃宝阁领取免费礼包时背包已满", "role_id", session.RoleID(), "limited_id", freeID)
							default:
								slog.Info("琉璃宝阁免费礼包暂不可领",
									"role_id", session.RoleID(), "limited_id", freeID, "code", code, "reason", protocol.GlazePavilionResultName(code))
							}
						}
					}
				}
			}

			if actNotOpen {
				slog.Info("当前角色未开启琉璃宝阁", "role_id", session.RoleID(), "season", season)
				scheduler.ReportNotOpen(ctx, "琉璃宝阁未开启（未达万法界开启条件）")
				return nil
			}

			// 4. 刷新主面板并领取已达标的累计积分奖励 (799/1 + 799/2，支持跨轮次)
			if dailyClaimed > 0 && !packFull {
				if refreshed, refErr := fetchMainPanel(); refErr == nil && refreshed != nil && refreshed.Season > 0 {
					panel = refreshed
				} else if abort := caller.AbortErr(); abort != nil {
					return abort
				}
			}

			claimedScoreSet := make(map[int32]bool, len(panel.ClaimedScoreIDs))
			for _, id := range panel.ClaimedScoreIDs {
				claimedScoreSet[id] = true
			}
			for roundPass := 0; roundPass < 3 && !packFull; roundPass++ {
				tiers := protocol.GlazePavilionScoreAwardsForRound(panel.Season, panel.Round)
				if len(tiers) == 0 {
					break
				}
				roundClaimed := 0
				for _, tier := range tiers {
					if claimedScoreSet[tier.ID] || panel.NowScore < tier.NeedScore {
						continue
					}
					resp, callErr := caller.Call(
						protocol.BuildGlazePavilionGetScoreAwardPacket(tier.ID),
						protocol.ActionIDGlazePavilionGetScoreAward,
					)
					if callErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Warn("琉璃宝阁积分奖励领取失败",
							"role_id", session.RoleID(), "award_id", tier.ID, "need_score", tier.NeedScore, "error", callErr)
						continue
					}
					code, cErr := protocol.ParseGlazePavilionResult(resp.Payload)
					if cErr != nil {
						slog.Warn("琉璃宝阁积分奖励响应解析失败", "role_id", session.RoleID(), "award_id", tier.ID, "error", cErr)
						continue
					}
					switch code {
					case protocol.GlazePavilionResultSuccess:
						scoreClaimed++
						roundClaimed++
						claimedScoreSet[tier.ID] = true
						slog.Info("琉璃宝阁积分奖励领取成功",
							"role_id", session.RoleID(),
							"season", seasonName,
							"round", panel.Round,
							"award_id", tier.ID,
							"need_score", tier.NeedScore,
							"now_score", panel.NowScore,
						)
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(180 * time.Millisecond):
						}
					case protocol.GlazePavilionResultIsGet:
						claimedScoreSet[tier.ID] = true
					case protocol.GlazePavilionResultItemPackFull:
						packFull = true
						slog.Warn("琉璃宝阁领取积分奖励时背包已满", "role_id", session.RoleID(), "award_id", tier.ID)
					default:
						slog.Info("琉璃宝阁积分奖励暂不可领",
							"role_id", session.RoleID(),
							"award_id", tier.ID,
							"code", code,
							"reason", protocol.GlazePavilionResultName(code),
						)
					}
					if packFull {
						break
					}
				}
				if roundClaimed == 0 || panel.Round >= 3 || packFull {
					break
				}
				// 检查是否已进入下一轮
				refreshed, refErr := fetchMainPanel()
				if refErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					break
				}
				if refreshed == nil || refreshed.Round == panel.Round {
					break
				}
				panel = refreshed
				claimedScoreSet = make(map[int32]bool, len(panel.ClaimedScoreIDs))
				for _, id := range panel.ClaimedScoreIDs {
					claimedScoreSet[id] = true
				}
			}

			// 5. 汇报结构化进度
			curTiers := protocol.GlazePavilionScoreAwardsForRound(panel.Season, panel.Round)
			curScoreDone := 0
			for _, t := range curTiers {
				if claimedScoreSet[t.ID] {
					curScoreDone++
				}
			}
			dailyStatus := "done"
			if packFull {
				dailyStatus = "blocked"
			} else if waitingActTask {
				dailyStatus = "waiting"
			}
			scoreStatus := "done"
			if packFull && curScoreDone < len(curTiers) {
				scoreStatus = "blocked"
			} else if curScoreDone < len(curTiers) {
				scoreStatus = "waiting"
			}
			items := []scheduler.ProgressItem{
				{
					Key:    "daily_tasks",
					Label:  "每日任务领积分",
					Status: dailyStatus,
					Detail: fmt.Sprintf("活跃度 %d，活跃档 %d/%d（本次领 %d 项）", maxActValue, actDoneCount, actTotalCount, dailyClaimed),
				},
				{
					Key:    "score_awards",
					Label:  "累计积分奖励",
					Status: scoreStatus,
					Detail: fmt.Sprintf("%s 第%d/3轮，当前积分 %d，已领 %d/%d 档（本次 +%d）", seasonName, panel.Round, panel.NowScore, curScoreDone, len(curTiers), scoreClaimed),
				},
			}
			if freeGiftAvail {
				giftStatus := "waiting"
				giftDetail := "当期免费礼包待领取"
				if freeGiftOwned {
					giftStatus = "done"
					if freeGiftClaim > 0 {
						giftDetail = "当期免费礼包已领取（本次 +1）"
					} else {
						giftDetail = "当期免费礼包已领取"
					}
				} else if packFull {
					giftStatus = "blocked"
					giftDetail = "背包已满待领取"
				}
				items = append(items, scheduler.ProgressItem{
					Key:    "free_gift",
					Label:  "当期免费礼包",
					Status: giftStatus,
					Detail: giftDetail,
				})
			}

			summary := fmt.Sprintf("%s 第%d轮 积分%d（每日活跃 %d/%d，本次领任务 %d / 积分奖 %d / 免费礼 %d）",
				seasonName, panel.Round, panel.NowScore, actDoneCount, actTotalCount, dailyClaimed, scoreClaimed, freeGiftClaim)

			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "背包已满暂停：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(glazePavilionPackCooldown, "琉璃宝阁领奖时背包已满")
			}
			if waitingActTask {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "等待活跃度补领：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(glazePavilionWaitActCooldown, "琉璃宝阁等待每日活跃度提升后补领剩余任务")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			slog.Info("琉璃宝阁每日任务例程完成",
				"role_id", session.RoleID(),
				"season", seasonName,
				"round", panel.Round,
				"now_score", panel.NowScore,
				"daily_claimed", dailyClaimed,
				"score_claimed", scoreClaimed,
				"free_gift_claimed", freeGiftClaim,
			)
			return nil
		},
	)
}
