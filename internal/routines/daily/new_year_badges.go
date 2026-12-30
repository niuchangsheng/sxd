// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「新年徽章」(Mod_NewYearBadges_Base, Module 452 / 0x01C4)：
//   - 拉取 452/0 new_year_badges_info，若活动未开启（无回包或空棋盘）则优雅标记未开放；
//   - 在 5×5 徽章棋盘 (type == 0) 中，使用连线优先启发式策略选择当前可用徽章点亮的格子：
//     优先点亮可立即完成横/竖/斜连线领奖的格子，其次推进进度最高的连线，再优先中心/对角线交汇格；
//   - 循环调用 452/1 alight 点亮全部可点亮徽章格；
//   - 当全部 25 个徽章格均已点亮且终极大奖未领取时，自动调用 452/2 get_big_award 领取终极大奖；
//   - 若棋盘仍有未点亮格子且当前徽章不足，自动进入 60 分钟冷却，待活跃度/副本/竞技场掉落新徽章后自动继续点亮；
//   - 严守 0 元宝红线。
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
	newYearBadgesCallTimeout       = 6 * time.Second
	newYearBadgesWaitBadgeCooldown = 60 * time.Minute
	newYearBadgesPackCooldown      = 30 * time.Minute
	newYearBadgesMaxLightsPerRun   = 25
)

type nybPos struct {
	x, y int8
}

// selectNextNewYearBadgeGrid 从所有未点亮且徽章充足的 type==0 格子中选择最优目标：
//  1. 点亮后可立即凑齐 5 连线（横/竖/两条对角线）数量最多；
//  2. 所经连线中当前已点亮格数最高（集中推进快成形的线）；
//  3. 所经连线总数最多（中心格 4 条线 > 对角格 3 条线 > 普通格 2 条线）；
//  4. 消耗徽章数较少，再按 (pos_y, pos_x) 确定性排序。
func selectNextNewYearBadgeGrid(grids []protocol.NewYearBadgeGrid, badgeStock map[int32]int32) (int, bool) {
	lit := make(map[nybPos]bool, 25)
	minX, maxX := int8(127), int8(-128)
	minY, maxY := int8(127), int8(-128)
	for _, g := range grids {
		if g.Type != protocol.NewYearBadgesGridTypeBadge {
			continue
		}
		if g.PosX < minX {
			minX = g.PosX
		}
		if g.PosX > maxX {
			maxX = g.PosX
		}
		if g.PosY < minY {
			minY = g.PosY
		}
		if g.PosY > maxY {
			maxY = g.PosY
		}
		if g.IsAlight {
			lit[nybPos{g.PosX, g.PosY}] = true
		}
	}
	if minX > maxX || minY > maxY {
		return -1, false
	}
	spanX := int(maxX - minX + 1)
	spanY := int(maxY - minY + 1)

	evalCell := func(x, y int8) (instantLines, maxLineProgress, lineCount int) {
		// 横排 y
		rowLit := 0
		for cx := minX; cx <= maxX; cx++ {
			if lit[nybPos{cx, y}] {
				rowLit++
			}
		}
		lineCount++
		if rowLit+1 == spanX {
			instantLines++
		}
		if rowLit > maxLineProgress {
			maxLineProgress = rowLit
		}

		// 竖排 x
		colLit := 0
		for cy := minY; cy <= maxY; cy++ {
			if lit[nybPos{x, cy}] {
				colLit++
			}
		}
		lineCount++
		if colLit+1 == spanY {
			instantLines++
		}
		if colLit > maxLineProgress {
			maxLineProgress = colLit
		}

		// 若为正方形棋盘（5×5），额外计入两条对角线
		if spanX == spanY {
			dx := x - minX
			dy := y - minY
			if dx == dy {
				d1Lit := 0
				for k := int8(0); int(k) < spanX; k++ {
					if lit[nybPos{minX + k, minY + k}] {
						d1Lit++
					}
				}
				lineCount++
				if d1Lit+1 == spanX {
					instantLines++
				}
				if d1Lit > maxLineProgress {
					maxLineProgress = d1Lit
				}
			}
			if int(dx+dy) == spanX-1 {
				d2Lit := 0
				for k := int8(0); int(k) < spanX; k++ {
					if lit[nybPos{minX + k, maxY - k}] {
						d2Lit++
					}
				}
				lineCount++
				if d2Lit+1 == spanX {
					instantLines++
				}
				if d2Lit > maxLineProgress {
					maxLineProgress = d2Lit
				}
			}
		}
		return
	}

	bestIdx := -1
	bestInstant := -1
	bestProg := -1
	bestLines := -1

	for i, g := range grids {
		if g.Type != protocol.NewYearBadgesGridTypeBadge || g.IsAlight {
			continue
		}
		need := g.Num
		if need <= 0 {
			need = 1
		}
		if badgeStock[g.ItemID] < need {
			continue
		}
		inst, prog, lines := evalCell(g.PosX, g.PosY)
		better := false
		if bestIdx < 0 {
			better = true
		} else if inst != bestInstant {
			better = inst > bestInstant
		} else if prog != bestProg {
			better = prog > bestProg
		} else if lines != bestLines {
			better = lines > bestLines
		} else if g.Num != grids[bestIdx].Num {
			better = g.Num < grids[bestIdx].Num
		} else if g.PosY != grids[bestIdx].PosY {
			better = g.PosY < grids[bestIdx].PosY
		} else {
			better = g.PosX < grids[bestIdx].PosX
		}
		if better {
			bestIdx = i
			bestInstant = inst
			bestProg = prog
			bestLines = lines
		}
	}
	return bestIdx, bestIdx >= 0
}

func countNewYearBadgesGridProgress(grids []protocol.NewYearBadgeGrid) (litBadges, totalBadges, litLines, totalLines int) {
	for _, g := range grids {
		if g.Type == protocol.NewYearBadgesGridTypeBadge {
			totalBadges++
			if g.IsAlight {
				litBadges++
			}
		} else {
			totalLines++
			if g.IsAlight {
				litLines++
			}
		}
	}
	return
}

// NewNewYearBadgesRoutine 构造「新年徽章」自动化例程 (Mod 452)。
func NewNewYearBadgesRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"new_year_badges",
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

			caller := kit.NewCaller(ctx, session, newYearBadgesCallTimeout)
			fetchInfo := func() (*protocol.NewYearBadgesInfo, error) {
				resp, err := caller.Call(
					protocol.BuildNewYearBadgesInfoPacket(),
					protocol.ActionIDNewYearBadgesInfo,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, err
				}
				return protocol.ParseNewYearBadgesInfo(resp.Payload)
			}

			info, err := fetchInfo()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("新年徽章面板查询无回包，视为暂未开放", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "新年徽章活动暂未开放或无回包")
				return nil
			}

			litBadges, totalBadges, litLines, totalLines := countNewYearBadgesGridProgress(info.Grids)
			if totalBadges == 0 && len(info.Badges) == 0 {
				slog.Info("当前不在新年徽章活动窗口内", "role_id", session.RoleID())
				scheduler.ReportNotOpen(ctx, "当前不在新年徽章活动开放窗口内")
				return nil
			}

			badgeStock := make(map[int32]int32, len(info.Badges))
			var totalStock int32
			for _, b := range info.Badges {
				badgeStock[b.ItemID] = b.Num
				totalStock += b.Num
			}
			slog.Info("新年徽章面板",
				"role_id", session.RoleID(),
				"lit_badges", litBadges,
				"total_badges", totalBadges,
				"lit_lines", litLines,
				"total_lines", totalLines,
				"badge_stock", badgeStock,
				"big_award_got", info.BigAwardGot,
			)

			var (
				lightsDone      int
				lineAwardsCount int
				bigAwardClaimed bool
				packFull        bool
			)

			// 1. 按连线优先策略逐格消耗已有徽章点亮棋盘 (452/1)
			for step := 0; step < newYearBadgesMaxLightsPerRun && !packFull; step++ {
				idx, ok := selectNextNewYearBadgeGrid(info.Grids, badgeStock)
				if !ok {
					break
				}
				cell := info.Grids[idx]
				resp, callErr := caller.Call(
					protocol.BuildNewYearBadgesAlightPacket(cell.PosX, cell.PosY),
					protocol.ActionIDNewYearBadgesAlight,
				)
				if callErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("新年徽章点亮请求失败",
						"role_id", session.RoleID(), "pos_x", cell.PosX, "pos_y", cell.PosY, "error", callErr)
					break
				}
				ar, parseErr := protocol.ParseNewYearBadgesAlightResult(resp.Payload)
				if parseErr != nil {
					slog.Warn("新年徽章点亮响应解析失败", "role_id", session.RoleID(), "error", parseErr)
					break
				}
				switch ar.Result {
				case protocol.NewYearBadgesResultSuccess, protocol.NewYearBadgesResultSuccessAlt:
					lightsDone++
					lineAwardsCount += len(ar.Awards)
					info.Grids[idx].IsAlight = true
					cost := cell.Num
					if cost <= 0 {
						cost = 1
					}
					if badgeStock[cell.ItemID] >= cost {
						badgeStock[cell.ItemID] -= cost
					} else {
						badgeStock[cell.ItemID] = 0
					}
					for _, aw := range ar.Awards {
						for j := range info.Grids {
							if info.Grids[j].PosX == aw.PosX && info.Grids[j].PosY == aw.PosY {
								info.Grids[j].IsAlight = true
							}
						}
					}
					slog.Info("新年徽章点亮成功",
						"role_id", session.RoleID(),
						"pos_x", cell.PosX,
						"pos_y", cell.PosY,
						"badge_item_id", cell.ItemID,
						"line_awards", len(ar.Awards),
						"lights_done", lightsDone,
					)
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(200 * time.Millisecond):
					}
				case protocol.NewYearBadgesResultItemPackFull:
					packFull = true
					slog.Warn("新年徽章点亮领奖时背包已满，延后重试",
						"role_id", session.RoleID(), "pos_x", cell.PosX, "pos_y", cell.PosY)
				case protocol.NewYearBadgesResultNoEnoughBadges:
					slog.Info("新年徽章该类库存不足，跳过此类格子",
						"role_id", session.RoleID(), "badge_item_id", cell.ItemID)
					badgeStock[cell.ItemID] = 0
				default:
					slog.Info("新年徽章点亮终止",
						"role_id", session.RoleID(),
						"pos_x", cell.PosX,
						"pos_y", cell.PosY,
						"code", ar.Result,
						"reason", protocol.NewYearBadgesResultName(ar.Result),
					)
					step = newYearBadgesMaxLightsPerRun
				}
			}

			// 若本次有点亮过，刷新一次面板以核对最终棋盘与终极大奖状态
			if lightsDone > 0 && !packFull {
				if refreshed, refErr := fetchInfo(); refErr == nil && refreshed != nil && len(refreshed.Grids) > 0 {
					info = refreshed
					badgeStock = make(map[int32]int32, len(info.Badges))
					for _, b := range info.Badges {
						badgeStock[b.ItemID] = b.Num
					}
				} else if abort := caller.AbortErr(); abort != nil {
					return abort
				}
			}

			litBadges, totalBadges, litLines, totalLines = countNewYearBadgesGridProgress(info.Grids)

			// 2. 若全部徽章格均已点亮且终极大奖未领取，自动领取终极大奖 (452/2)
			if !packFull && totalBadges > 0 && litBadges >= totalBadges && !info.BigAwardGot {
				resp, callErr := caller.Call(
					protocol.BuildNewYearBadgesGetBigAwardPacket(),
					protocol.ActionIDNewYearBadgesGetBigAward,
				)
				if callErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("新年徽章领取终极大奖失败", "role_id", session.RoleID(), "error", callErr)
				} else if code, parseErr := protocol.ParseNewYearBadgesBigAwardResult(resp.Payload); parseErr == nil {
					switch code {
					case protocol.NewYearBadgesResultSuccess, protocol.NewYearBadgesResultSuccessAlt:
						bigAwardClaimed = true
						info.BigAwardGot = true
						slog.Info("新年徽章终极大奖领取成功", "role_id", session.RoleID())
					case protocol.NewYearBadgesResultItemPackFull:
						packFull = true
						slog.Warn("新年徽章领取终极大奖时背包已满，延后重试", "role_id", session.RoleID())
					default:
						slog.Info("新年徽章终极大奖暂不可领",
							"role_id", session.RoleID(),
							"code", code,
							"reason", protocol.NewYearBadgesResultName(code),
						)
					}
				}
			}

			totalStock = 0
			for _, n := range badgeStock {
				totalStock += n
			}

			// 3. 结构化进度汇报与冷却策略
			boardDone := totalBadges > 0 && litBadges >= totalBadges
			gridStatus := "done"
			if packFull {
				gridStatus = "blocked"
			} else if !boardDone {
				gridStatus = "waiting"
			}
			giftStatus := "waiting"
			giftDetail := "点亮全部徽章后自动领取"
			if info.BigAwardGot {
				giftStatus = "done"
				if bigAwardClaimed {
					giftDetail = "终极大奖已领取（本次 +1）"
				} else {
					giftDetail = "终极大奖已领取"
				}
			} else if packFull && boardDone {
				giftStatus = "blocked"
				giftDetail = "背包已满待领取"
			}

			items := []scheduler.ProgressItem{
				{
					Key:    "badge_grid",
					Label:  "新年徽章点亮",
					Status: gridStatus,
					Detail: fmt.Sprintf("已点亮 %d/%d 格（本次 +%d），连线奖 %d/%d，剩余徽章 %d 枚",
						litBadges, totalBadges, lightsDone, litLines, totalLines, totalStock),
				},
				{
					Key:    "big_award",
					Label:  "全点亮终极大奖",
					Status: giftStatus,
					Detail: giftDetail,
				},
			}
			summary := fmt.Sprintf("徽章 %d/%d（本次点亮 %d，连线 %d/%d，余章 %d），大奖%s",
				litBadges, totalBadges, lightsDone, litLines, totalLines, totalStock,
				map[bool]string{true: "已领", false: "未领"}[info.BigAwardGot])

			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "背包已满暂停：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(newYearBadgesPackCooldown, "新年徽章领奖时背包已满")
			}

			if !boardDone || !info.BigAwardGot {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "等待掉落新徽章：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(newYearBadgesWaitBadgeCooldown, "新年徽章等待活跃度/副本/竞技场掉落更多徽章后继续点亮")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			slog.Info("新年徽章例程完成",
				"role_id", session.RoleID(),
				"lit_badges", litBadges,
				"total_badges", totalBadges,
				"lights_done", lightsDone,
				"line_awards", lineAwardsCount,
				"big_award_got", info.BigAwardGot,
			)
			return nil
		},
	)
}
