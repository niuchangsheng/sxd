// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「辞旧迎新 · 点燃爆竹」(Mod_NewYearComingCracker_Base, Module 726 / 0x02D6)：
//   - 拉取 726/0 主面板，若未开放或无回包则优雅标记未开放；
//   - 按每日活跃度免费调用 726/2 get_act_value_award 领取全部已达标的燃红火把 (item_id=9413)；
//   - 消耗已有燃红火把循环调用 726/1 light 点燃未点燃爆竹（优先补全已揭晓/包含奖励的多格位置，再顺序探索 1..60 格）；
//   - 刷新面板后免费调用 726/3 get_score_award 领取全部已达标的积分奖励；
//   - 若当日仍有未达标的活跃度档位，自动进入 45 分钟冷却，待日常活跃度提升后再自动补领与点燃；
//   - 严守 0 元宝红线：绝不消耗元宝。
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	newYearCrackerCallTimeout     = 6 * time.Second
	newYearCrackerWaitActCooldown = 45 * time.Minute
	newYearCrackerPackCooldown    = 30 * time.Minute
	newYearCrackerRetryCooldown   = 15 * time.Minute
)

// NewNewYearComingCrackerRoutine 构造「辞旧迎新 · 点燃爆竹」自动化例程 (Mod 726)。
func NewNewYearComingCrackerRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"new_year_coming_cracker",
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

			caller := kit.NewCaller(ctx, session, newYearCrackerCallTimeout)
			fetchPanel := func() (*protocol.NewYearComingCrackerPanel, error) {
				resp, err := caller.Call(
					protocol.BuildNewYearComingCrackerMainPanelPacket(),
					protocol.ActionIDNewYearComingCrackerMainPanel,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, err
				}
				return protocol.ParseNewYearComingCrackerMainPanel(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("辞旧迎新·点燃爆竹面板查询无回包，视为暂未开放",
					"role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "辞旧迎新活动暂未开放或无回包")
				return nil
			}

			if isNewYearCrackerPanelEmpty(panel) {
				slog.Info("当前不在辞旧迎新·点燃爆竹活动窗口内", "role_id", session.RoleID())
				scheduler.ReportNotOpen(ctx, "当前不在辞旧迎新活动开放窗口内")
				return nil
			}

			slog.Info("辞旧迎新·点燃爆竹面板",
				"role_id", session.RoleID(),
				"act_value", panel.ActValue,
				"match_count", panel.MatchCount,
				"score", panel.Score,
				"lit_grids", len(panel.LitGridIDs),
				"award_items", len(panel.AwardItems),
				"act_awards", len(panel.ActAwards),
				"score_awards", len(panel.ScoreAwards),
			)

			var (
				actClaimed   int
				lightsDone   int
				scoreClaimed int
				packFull     bool
			)

			// 1. 按活跃度领取燃红火把 (726/2)
			actAwards := append([]protocol.NewYearComingCrackerActAward(nil), panel.ActAwards...)
			sort.Slice(actAwards, func(i, j int) bool { return actAwards[i].ID < actAwards[j].ID })
			for _, aw := range actAwards {
				if aw.IsGet || panel.ActValue < aw.NeedActValue {
					continue
				}
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				resp, cErr := caller.Call(
					protocol.BuildNewYearComingCrackerGetActValueAwardPacket(aw.ID),
					protocol.ActionIDNewYearComingCrackerGetActValueAward,
				)
				if cErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("领取活跃度燃红火把无回包",
						"role_id", session.RoleID(), "act_award_id", aw.ID, "error", cErr)
					break
				}
				res, pErr := protocol.ParseNewYearComingCrackerActionResult(resp.Payload)
				if pErr != nil {
					slog.Warn("领取活跃度燃红火把回包解析失败",
						"role_id", session.RoleID(), "act_award_id", aw.ID, "error", pErr)
					break
				}
				switch res.Result {
				case protocol.NewYearComingCrackerResultSuccess:
					actClaimed++
					slog.Info("已领取辞旧迎新活跃度火把奖励",
						"role_id", session.RoleID(),
						"act_award_id", aw.ID,
						"need_act_value", aw.NeedActValue,
						"awards", len(res.Awards),
					)
				case protocol.NewYearComingCrackerResultIsGet:
					continue
				case protocol.NewYearComingCrackerResultItemPackFull:
					packFull = true
					slog.Warn("背包已满，暂停领取活跃度火把奖励",
						"role_id", session.RoleID(), "act_award_id", aw.ID)
				case protocol.NewYearComingCrackerResultNoEnoughActValue:
					continue
				default:
					slog.Warn("领取活跃度火把奖励返回非预期状态",
						"role_id", session.RoleID(),
						"act_award_id", aw.ID,
						"code", res.Result,
						"desc", protocol.NewYearComingCrackerResultDesc(res.Result),
					)
				}
				if packFull {
					break
				}
			}

			// 领取活跃度火把后刷新面板，获取最新燃红火把数量
			if actClaimed > 0 {
				if updated, fErr := fetchPanel(); fErr == nil {
					panel = updated
				} else if abort := caller.AbortErr(); abort != nil {
					return abort
				}
			}

			// 2. 消耗燃红火把点燃爆竹 (726/1)
			extraLit := make(map[int8]bool)
			for !packFull && panel.MatchCount > 0 && lightsDone < protocol.NewYearComingCrackerGridCount {
				gridID, ok := selectNextNewYearCrackerGrid(panel, extraLit)
				if !ok {
					break
				}
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				resp, cErr := caller.Call(
					protocol.BuildNewYearComingCrackerLightPacket(gridID),
					protocol.ActionIDNewYearComingCrackerLight,
				)
				if cErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("点燃爆竹请求无回包",
						"role_id", session.RoleID(), "grid_id", gridID, "error", cErr)
					break
				}
				res, pErr := protocol.ParseNewYearComingCrackerActionResult(resp.Payload)
				if pErr != nil {
					slog.Warn("点燃爆竹回包解析失败",
						"role_id", session.RoleID(), "grid_id", gridID, "error", pErr)
					break
				}
				switch res.Result {
				case protocol.NewYearComingCrackerResultSuccess:
					lightsDone++
					extraLit[gridID] = true
					slog.Info("已点燃辞旧迎新爆竹",
						"role_id", session.RoleID(),
						"grid_id", gridID,
						"awards", len(res.Awards),
					)
					// 对齐官方客户端 light_call_back -> get_progress，刷新最新棋盘、火把与积分
					if updated, fErr := fetchPanel(); fErr == nil {
						panel = updated
					} else if abort := caller.AbortErr(); abort != nil {
						return abort
					} else if panel.MatchCount > 0 {
						panel.MatchCount--
					}
				case protocol.NewYearComingCrackerResultIsLight:
					extraLit[gridID] = true
					if updated, fErr := fetchPanel(); fErr == nil {
						panel = updated
					} else if abort := caller.AbortErr(); abort != nil {
						return abort
					}
				case protocol.NewYearComingCrackerResultNoEnoughMatch:
					panel.MatchCount = 0
				case protocol.NewYearComingCrackerResultItemPackFull:
					packFull = true
					slog.Warn("背包已满，暂停点燃爆竹", "role_id", session.RoleID(), "grid_id", gridID)
				default:
					slog.Warn("点燃爆竹返回非预期状态",
						"role_id", session.RoleID(),
						"grid_id", gridID,
						"code", res.Result,
						"desc", protocol.NewYearComingCrackerResultDesc(res.Result),
					)
					// 防止异常状态死循环
					extraLit[gridID] = true
				}
				if res.Result == protocol.NewYearComingCrackerResultNoEnoughMatch ||
					res.Result == protocol.NewYearComingCrackerResultFailed {
					break
				}
			}

			// 3. 按累计积分领取积分奖励 (726/3)
			if !packFull {
				scoreAwards := append([]protocol.NewYearComingCrackerScoreAward(nil), panel.ScoreAwards...)
				sort.Slice(scoreAwards, func(i, j int) bool { return scoreAwards[i].ID < scoreAwards[j].ID })
				for _, sw := range scoreAwards {
					if sw.IsGet || panel.Score < sw.NeedScore {
						continue
					}
					if jitter != nil {
						if err := jitter.Wait(ctx); err != nil {
							return err
						}
					}
					resp, cErr := caller.Call(
						protocol.BuildNewYearComingCrackerGetScoreAwardPacket(sw.ID),
						protocol.ActionIDNewYearComingCrackerGetScoreAward,
					)
					if cErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Warn("领取爆竹积分奖励无回包",
							"role_id", session.RoleID(), "score_award_id", sw.ID, "error", cErr)
						break
					}
					res, pErr := protocol.ParseNewYearComingCrackerActionResult(resp.Payload)
					if pErr != nil {
						slog.Warn("领取爆竹积分奖励回包解析失败",
							"role_id", session.RoleID(), "score_award_id", sw.ID, "error", pErr)
						break
					}
					switch res.Result {
					case protocol.NewYearComingCrackerResultSuccess:
						scoreClaimed++
						slog.Info("已领取辞旧迎新爆竹积分奖励",
							"role_id", session.RoleID(),
							"score_award_id", sw.ID,
							"need_score", sw.NeedScore,
							"awards", len(res.Awards),
						)
					case protocol.NewYearComingCrackerResultIsGet:
						continue
					case protocol.NewYearComingCrackerResultItemPackFull:
						packFull = true
						slog.Warn("背包已满，暂停领取爆竹积分奖励",
							"role_id", session.RoleID(), "score_award_id", sw.ID)
					case protocol.NewYearComingCrackerResultNoEnoughScore:
						continue
					default:
						slog.Warn("领取爆竹积分奖励返回非预期状态",
							"role_id", session.RoleID(),
							"score_award_id", sw.ID,
							"code", res.Result,
							"desc", protocol.NewYearComingCrackerResultDesc(res.Result),
						)
					}
					if packFull {
						break
					}
				}
			}

			if scoreClaimed > 0 {
				if updated, fErr := fetchPanel(); fErr == nil {
					panel = updated
				} else if abort := caller.AbortErr(); abort != nil {
					return abort
				}
			}

			// 4. 汇总进度与下轮调度策略
			actDone := 0
			for _, aw := range panel.ActAwards {
				if aw.IsGet {
					actDone++
				}
			}
			scoreDone := 0
			for _, sw := range panel.ScoreAwards {
				if sw.IsGet {
					scoreDone++
				}
			}
			litCount := countNewYearCrackerLitGrids(panel, extraLit)
			hasUnclaimedAct := actDone < len(panel.ActAwards)
			hasMoreMatches := panel.MatchCount > 0 && litCount < protocol.NewYearComingCrackerGridCount

			actStatus := "done"
			if packFull && hasUnclaimedAct {
				actStatus = "blocked"
			} else if hasUnclaimedAct {
				actStatus = "waiting"
			}
			lightStatus := "done"
			if packFull && hasMoreMatches {
				lightStatus = "blocked"
			} else if hasMoreMatches {
				lightStatus = "pending"
			}
			scoreStatus := "done"
			if packFull && scoreDone < len(panel.ScoreAwards) {
				scoreStatus = "blocked"
			} else if scoreDone < len(panel.ScoreAwards) {
				scoreStatus = "waiting"
			}

			items := []scheduler.ProgressItem{
				{
					Key:    "act_awards",
					Label:  "活跃度领燃红火把",
					Status: actStatus,
					Detail: fmt.Sprintf("已领 %d/%d 档（本次 +%d），当前活跃 %d，剩余火把 %d",
						actDone, len(panel.ActAwards), actClaimed, panel.ActValue, panel.MatchCount),
				},
				{
					Key:    "light_cracker",
					Label:  "点燃爆竹",
					Status: lightStatus,
					Detail: fmt.Sprintf("棋盘已点 %d/%d 格（本次点燃 %d 次）",
						litCount, protocol.NewYearComingCrackerGridCount, lightsDone),
				},
				{
					Key:    "score_awards",
					Label:  "爆竹积分奖励",
					Status: scoreStatus,
					Detail: fmt.Sprintf("已领 %d/%d 档（本次 +%d），当前积分 %d",
						scoreDone, len(panel.ScoreAwards), scoreClaimed, panel.Score),
				},
			}

			summary := fmt.Sprintf("活跃 %d（领火把 %d/%d），爆竹 %d/%d（本次点燃 %d），积分 %d（领奖 %d/%d）",
				panel.ActValue, actDone, len(panel.ActAwards),
				litCount, protocol.NewYearComingCrackerGridCount, lightsDone,
				panel.Score, scoreDone, len(panel.ScoreAwards))

			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "背包已满暂停：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(newYearCrackerPackCooldown, "辞旧迎新领奖或点燃爆竹时背包已满")
			}
			if hasMoreMatches {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "仍有剩余火把待继续点燃：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(newYearCrackerRetryCooldown, "辞旧迎新仍有剩余燃红火把待点燃")
			}
			if hasUnclaimedAct {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "待活跃度提升后继续领火把：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(newYearCrackerWaitActCooldown, "等待每日活跃度提升以领取剩余燃红火把")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			return nil
		},
	)
}

func isNewYearCrackerPanelEmpty(p *protocol.NewYearComingCrackerPanel) bool {
	if p == nil {
		return true
	}
	return len(p.LitGridIDs) == 0 &&
		len(p.AwardItems) == 0 &&
		len(p.ActAwards) == 0 &&
		len(p.ScoreAwards) == 0 &&
		p.ActValue == 0 &&
		p.Score == 0 &&
		p.MatchCount == 0
}

func buildNewYearCrackerLitSet(p *protocol.NewYearComingCrackerPanel, extraLit map[int8]bool) map[int8]bool {
	lit := make(map[int8]bool, len(p.LitGridIDs)+len(extraLit))
	for _, g := range p.LitGridIDs {
		if g >= 1 && g <= protocol.NewYearComingCrackerGridCount {
			lit[g] = true
		}
	}
	for _, aw := range p.AwardItems {
		for _, g := range aw.Grids {
			if g.IsLight && g.GridID >= 1 && g.GridID <= protocol.NewYearComingCrackerGridCount {
				lit[g.GridID] = true
			}
		}
	}
	for g, ok := range extraLit {
		if ok && g >= 1 && g <= protocol.NewYearComingCrackerGridCount {
			lit[g] = true
		}
	}
	return lit
}

func countNewYearCrackerLitGrids(p *protocol.NewYearComingCrackerPanel, extraLit map[int8]bool) int {
	return len(buildNewYearCrackerLitSet(p, extraLit))
}

// selectNextNewYearCrackerGrid 选择下一个应点燃的未点燃格子 (1..60)。
// 策略：
//  1. 优先从 award_item_list 中寻找包含未点燃格子的奖励项，优先补全已部分点燃且剩余格数最少的奖励（如 2x2 大奖）；
//  2. 若当前没有已知未点燃的奖励格，则从 1..60 中按序选取第一个未点燃格子探索。
func selectNextNewYearCrackerGrid(p *protocol.NewYearComingCrackerPanel, extraLit map[int8]bool) (int8, bool) {
	lit := buildNewYearCrackerLitSet(p, extraLit)

	type candidate struct {
		gridID       int8
		partiallyLit bool
		remainUnlit  int
	}
	var best *candidate

	for _, aw := range p.AwardItems {
		var unlitGrids []int8
		litInAward := 0
		for _, g := range aw.Grids {
			if g.GridID < 1 || g.GridID > protocol.NewYearComingCrackerGridCount {
				continue
			}
			if g.IsLight || lit[g.GridID] {
				litInAward++
			} else {
				unlitGrids = append(unlitGrids, g.GridID)
			}
		}
		if len(unlitGrids) == 0 {
			continue
		}
		sort.Slice(unlitGrids, func(i, j int) bool { return unlitGrids[i] < unlitGrids[j] })
		cand := candidate{
			gridID:       unlitGrids[0],
			partiallyLit: litInAward > 0,
			remainUnlit:  len(unlitGrids),
		}
		if best == nil ||
			(cand.partiallyLit && !best.partiallyLit) ||
			(cand.partiallyLit == best.partiallyLit && cand.remainUnlit < best.remainUnlit) ||
			(cand.partiallyLit == best.partiallyLit && cand.remainUnlit == best.remainUnlit && cand.gridID < best.gridID) {
			c := cand
			best = &c
		}
	}
	if best != nil {
		return best.gridID, true
	}

	for g := int8(1); g <= protocol.NewYearComingCrackerGridCount; g++ {
		if !lit[g] {
			return g, true
		}
	}
	return 0, false
}
