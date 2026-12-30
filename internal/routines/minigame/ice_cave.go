package minigame

import (
	"container/list"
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
	iceCaveCallTimeout     = 8 * time.Second
	iceCaveWaitActCooldown = 45 * time.Minute
	iceCaveMaxHitsPerRun   = 28
	iceCaveMaxGiftsPerRun  = 20
)

func iceCaveCoord(ice int32) (col, row int) {
	return int(ice / 10), int(ice % 10)
}

func iceCaveID(col, row int) int32 {
	return int32(col*10 + row)
}

func isIceCaveCompleted(info *protocol.IceCaveInfo) bool {
	if info == nil {
		return false
	}
	if info.Location/10 >= protocol.IceCaveMaxCol {
		return true
	}
	for _, s := range info.Slots {
		if s.Ice/10 >= protocol.IceCaveMaxCol && s.State == protocol.IceCaveResultIsOpen && s.IsIron == 0 {
			return true
		}
	}
	return false
}

// selectNextIceCaveTarget 使用 0-1 BFS 从第 7 列终点反向计算每个格子到终点的最少剩余破冰数，
// 在全部当前可点击冰块 (WAIT_OPEN == 2) 中选择最优破冰目标：
//  1. 到第 7 列终点所需破冰数最少（自动绕开已暴露铁块 is_iron=1）；
//  2. 同距离优先推进更高列（更靠近终点）；
//  3. 同列优先中路行 (row 2/3) 保留上下双绕行通道。
func selectNextIceCaveTarget(info *protocol.IceCaveInfo) (int32, bool) {
	if info == nil || len(info.Slots) == 0 {
		return 0, false
	}
	tileMap := make(map[int32]protocol.IceCaveSlot, len(info.Slots))
	maxCol := protocol.IceCaveMaxCol
	maxRow := protocol.IceCaveMaxRow
	for _, s := range info.Slots {
		tileMap[s.Ice] = s
		c, r := iceCaveCoord(s.Ice)
		if c > maxCol {
			maxCol = c
		}
		if r > maxRow {
			maxRow = r
		}
	}

	const inf = 1 << 20
	dist := make(map[int32]int, len(tileMap))
	for id := range tileMap {
		dist[id] = inf
	}
	tileCost := func(s protocol.IceCaveSlot) int {
		if s.State == protocol.IceCaveResultIsOpen {
			if s.IsIron != 0 {
				return inf
			}
			return 0
		}
		return 1
	}

	dq := list.New()
	for r := 1; r <= maxRow; r++ {
		id := iceCaveID(maxCol, r)
		s, ok := tileMap[id]
		if !ok {
			continue
		}
		c := tileCost(s)
		if c < inf {
			dist[id] = c
			if c == 0 {
				dq.PushFront(id)
			} else {
				dq.PushBack(id)
			}
		}
	}

	dirs := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for dq.Len() > 0 {
		front := dq.Front()
		cur := front.Value.(int32)
		dq.Remove(front)
		curDist := dist[cur]
		cc, cr := iceCaveCoord(cur)
		for _, d := range dirs {
			nc, nr := cc+d[0], cr+d[1]
			if nc < 1 || nc > maxCol || nr < 1 || nr > maxRow {
				continue
			}
			nid := iceCaveID(nc, nr)
			ns, ok := tileMap[nid]
			if !ok {
				continue
			}
			w := tileCost(ns)
			if w >= inf {
				continue
			}
			nd := curDist + w
			if nd < dist[nid] {
				dist[nid] = nd
				if w == 0 {
					dq.PushFront(nid)
				} else {
					dq.PushBack(nid)
				}
			}
		}
	}

	rowCenterPenalty := func(row int) int {
		if row == 2 || row == 3 {
			return 0
		}
		return 1
	}

	var bestID int32
	bestFound := false
	bestDist := inf
	bestCol := -1
	bestRowPen := 99

	for _, s := range info.Slots {
		if s.State != protocol.IceCaveResultWaitOpen {
			continue
		}
		d := dist[s.Ice]
		c, r := iceCaveCoord(s.Ice)
		rp := rowCenterPenalty(r)
		if !bestFound ||
			d < bestDist ||
			(d == bestDist && c > bestCol) ||
			(d == bestDist && c == bestCol && rp < bestRowPen) ||
			(d == bestDist && c == bestCol && rp == bestRowPen && s.Ice < bestID) {
			bestFound = true
			bestID = s.Ice
			bestDist = d
			bestCol = c
			bestRowPen = rp
		}
	}
	return bestID, bestFound
}

// findIceCaveStandLocation 严格复刻官方 McIceCaveTreasure.onIceClick + AStarRoute2.getResult/reverse：
// 从当前 info.Location 经已开启非铁块格子寻找通往 targetIce 的最短路径，返回敲击 targetIce 前的前置站位格；
// 若当前位于起点 (location <= 0)、目标格直接相邻当前站位、或无连通路径，则原样返回 info.Location。
func findIceCaveStandLocation(info *protocol.IceCaveInfo, targetIce int32) int32 {
	if info == nil || info.Location <= 0 {
		return 0
	}
	if info.Location == targetIce {
		return info.Location
	}
	passable := make(map[int32]bool, len(info.Slots))
	maxCol := protocol.IceCaveMaxCol
	maxRow := protocol.IceCaveMaxRow
	for _, s := range info.Slots {
		c, r := iceCaveCoord(s.Ice)
		if c > maxCol {
			maxCol = c
		}
		if r > maxRow {
			maxRow = r
		}
		if s.State == protocol.IceCaveResultIsOpen && s.IsIron == 0 {
			passable[s.Ice] = true
		}
	}
	passable[info.Location] = true
	passable[targetIce] = true

	parent := map[int32]int32{info.Location: -1}
	queue := []int32{info.Location}
	dirs := [][2]int{{0, 1}, {0, -1}, {-1, 0}, {1, 0}}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == targetIce {
			prev := parent[targetIce]
			if prev <= 0 {
				return info.Location
			}
			return prev
		}
		cc, cr := iceCaveCoord(cur)
		for _, d := range dirs {
			nc, nr := cc+d[0], cr+d[1]
			if nc < 1 || nc > maxCol || nr < 1 || nr > maxRow {
				continue
			}
			nid := iceCaveID(nc, nr)
			if !passable[nid] {
				continue
			}
			if _, seen := parent[nid]; seen {
				continue
			}
			parent[nid] = cur
			queue = append(queue, nid)
		}
	}
	return info.Location
}

// NewIceCaveRoutine 构造「冰窟探宝」自动化例程 (Mod_IceCaveTreasure_Base, Module 393)。
func NewIceCaveRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"ice_cave",
		"minigame",
		scheduler.ScheduleCron,
		scheduler.PriorityLow,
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

			fetchInfo := func() (*protocol.IceCaveInfo, error) {
				iCtx, iCancel := context.WithTimeout(ctx, iceCaveCallTimeout)
				resp, err := session.Call(iCtx, protocol.BuildIceCaveInfoPacket(), protocol.ActionIDIceCaveInfo)
				iCancel()
				if err != nil {
					return nil, err
				}
				return protocol.ParseIceCaveInfoResult(resp.Payload)
			}

			info, err := fetchInfo()
			if err != nil {
				if abortErr, ok := kit.IsAbortErr(err); ok {
					return abortErr
				}
				slog.Info("冰窟探宝活动未开放或无回包", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "冰窟探宝活动暂未开放或无回包")
				return nil
			}
			if len(info.Slots) == 0 && info.ActiveLimit == 0 && info.GiftItem == 0 {
				slog.Info("当前不在冰窟探宝活动开放窗口内", "role_id", session.RoleID())
				scheduler.ReportNotOpen(ctx, "当前不在冰窟探宝活动开放窗口内")
				return nil
			}

			slog.Info("冰窟探宝面板",
				"role_id", session.RoleID(),
				"slots", len(info.Slots),
				"location", info.Location,
				"hammers", info.HammerNum,
				"active_num", info.ActiveNum,
				"active_limit", info.ActiveLimit,
				"gold", info.GoldNum,
				"gift_gold", info.GiftGold,
				"gift_count", info.GiftCount,
				"gift_limit", info.GiftLimit,
			)

			var (
				hitsDone  int
				giftsDone int
				completed = isIceCaveCompleted(info)
				notOpen   bool
			)

			// 1. 消耗免费铁锤逐格破冰推进至第 7 列终点（绝不购买元宝铁锤）
			for step := 0; step < iceCaveMaxHitsPerRun && !completed && !notOpen; step++ {
				if info.HammerNum <= 0 {
					break
				}
				targetIce, ok := selectNextIceCaveTarget(info)
				if !ok {
					slog.Info("冰窟探宝当前无更多可敲击冰块", "role_id", session.RoleID(), "location", info.Location)
					break
				}
				standLoc := findIceCaveStandLocation(info, targetIce)
				hCtx, hCancel := context.WithTimeout(ctx, iceCaveCallTimeout)
				resp, cErr := session.Call(hCtx, protocol.BuildIceCaveHitPacket(targetIce, standLoc), protocol.ActionIDIceCaveHit)
				hCancel()
				if cErr != nil {
					if abortErr, ok := kit.IsAbortErr(cErr); ok {
						return abortErr
					}
					slog.Info("冰窟探宝破冰无应答，按连续丢包退避",
						"role_id", session.RoleID(), "target_ice", targetIce, "stand_loc", standLoc, "err", cErr)
					return scheduler.HandleSilentDropCtx(ctx, session, "ice_cave", 3,
						10*time.Minute, "冰窟探宝破冰无应答")
				}
				res, pErr := protocol.ParseIceCaveHitResult(resp.Payload)
				if pErr != nil {
					slog.Warn("解析冰窟探宝破冰回包失败", "role_id", session.RoleID(), "err", pErr)
					break
				}

				switch res.Result {
				case protocol.IceCaveResultSuccess:
					scheduler.ResetSilentDropsCtx(ctx, session, "ice_cave")
					hitsDone++
					slog.Info("冰窟探宝破冰成功",
						"role_id", session.RoleID(),
						"target_ice", targetIce,
						"stand_loc", standLoc,
						"awards", res.AwardItems,
						"completed_awards", res.CompletedItems,
						"hits_done", hitsDone,
					)
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(220 * time.Millisecond):
					}
					refreshed, refErr := fetchInfo()
					if refErr != nil {
						if abortErr, ok := kit.IsAbortErr(refErr); ok {
							return abortErr
						}
						slog.Warn("冰窟探宝刷新面板失败，中止后续破冰", "role_id", session.RoleID(), "err", refErr)
						step = iceCaveMaxHitsPerRun
						break
					}
					info = refreshed
					if len(res.CompletedItems) > 0 || isIceCaveCompleted(info) {
						completed = true
					}
				case protocol.IceCaveResultCompleted:
					scheduler.ResetSilentDropsCtx(ctx, session, "ice_cave")
					completed = true
					slog.Info("冰窟探宝今日已通关", "role_id", session.RoleID(), "completed_awards", res.CompletedItems)
				case protocol.IceCaveResultItemPackFull:
					return scheduler.ErrBagFull
				case protocol.IceCaveResultNotEnoughActive:
					slog.Info("冰窟探宝免费铁锤不足，暂停破冰", "role_id", session.RoleID())
					info.HammerNum = 0
				case protocol.IceCaveResultFuncNotOpen,
					protocol.IceCaveResultNonActivityTime,
					protocol.IceCaveResultNotActivityTime:
					notOpen = true
				default:
					slog.Warn("冰窟探宝破冰返回终止结果",
						"role_id", session.RoleID(),
						"target_ice", targetIce,
						"stand_loc", standLoc,
						"code", res.Result,
						"reason", protocol.IceCaveResultName(res.Result),
					)
					step = iceCaveMaxHitsPerRun
				}
			}

			if notOpen {
				scheduler.ReportNotOpen(ctx, "当前不在冰窟探宝活动开放时间内")
				return nil
			}

			// 2. 金币足够时循环兑换冰窟探宝礼包（0 元宝）
			for g := 0; g < iceCaveMaxGiftsPerRun && !notOpen; g++ {
				if info.GiftGold <= 0 || info.GoldNum < info.GiftGold || info.GiftCount >= info.GiftLimit {
					break
				}
				gCtx, gCancel := context.WithTimeout(ctx, iceCaveCallTimeout)
				gResp, gErr := session.Call(gCtx, protocol.BuildIceCaveGetGiftPacket(), protocol.ActionIDIceCaveGetGift)
				gCancel()
				if gErr != nil {
					if abortErr, ok := kit.IsAbortErr(gErr); ok {
						return abortErr
					}
					slog.Info("冰窟探宝礼包兑换无应答，按连续丢包退避", "role_id", session.RoleID(), "err", gErr)
					return scheduler.HandleSilentDropCtx(ctx, session, "ice_cave", 3,
						10*time.Minute, "冰窟探宝礼包兑换无应答")
				}
				code, pErr := protocol.ParseIceCaveGiftResult(gResp.Payload)
				if pErr != nil {
					slog.Warn("解析冰窟探宝礼包兑换回包失败", "role_id", session.RoleID(), "err", pErr)
					break
				}
				switch code {
				case protocol.IceCaveResultSuccess:
					scheduler.ResetSilentDropsCtx(ctx, session, "ice_cave")
					giftsDone++
					info.GoldNum -= info.GiftGold
					info.GiftCount++
					slog.Info("冰窟探宝金币兑换礼包成功",
						"role_id", session.RoleID(),
						"item_id", info.GiftItem,
						"gifts_done", giftsDone,
						"gift_count", info.GiftCount,
						"gift_limit", info.GiftLimit,
						"gold_left", info.GoldNum,
					)
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(180 * time.Millisecond):
					}
				case protocol.IceCaveResultItemPackFull:
					return scheduler.ErrBagFull
				case protocol.IceCaveResultFuncNotOpen,
					protocol.IceCaveResultNonActivityTime,
					protocol.IceCaveResultNotActivityTime:
					notOpen = true
				default:
					slog.Info("冰窟探宝礼包暂不可兑换",
						"role_id", session.RoleID(),
						"code", code,
						"reason", protocol.IceCaveResultName(code),
					)
					g = iceCaveMaxGiftsPerRun
				}
			}

			if notOpen {
				scheduler.ReportNotOpen(ctx, "当前不在冰窟探宝活动开放时间内")
				return nil
			}

			// 3. 结构化进度汇报
			colProgress := int(info.Location / 10)
			if completed {
				colProgress = protocol.IceCaveMaxCol
			}
			stageStatus := "done"
			if !completed {
				stageStatus = "waiting"
			}
			giftStatus := "waiting"
			if info.GiftLimit > 0 && info.GiftCount >= info.GiftLimit {
				giftStatus = "done"
			}
			items := []scheduler.ProgressItem{
				{
					Key:    "ice_progress",
					Label:  "冰窟破冰通关",
					Status: stageStatus,
					Detail: fmt.Sprintf("进度第 %d/%d 列，本次破冰 %d 次，剩余铁锤 %d（下把锤活跃 %d/%d）",
						colProgress, protocol.IceCaveMaxCol, hitsDone, info.HammerNum, info.ActiveNum, info.ActiveLimit),
				},
				{
					Key:    "gold_gift",
					Label:  "金币兑换礼包",
					Status: giftStatus,
					Detail: fmt.Sprintf("当前金币 %d（%d 金币/礼），已兑 %d/%d 次（本次 +%d）",
						info.GoldNum, info.GiftGold, info.GiftCount, info.GiftLimit, giftsDone),
				},
			}
			stageTag := fmt.Sprintf("第%d/%d列", colProgress, protocol.IceCaveMaxCol)
			if completed {
				stageTag = "今日已通关"
			}
			summary := fmt.Sprintf("%s（本次破冰 %d，剩锤 %d），金币 %d（礼包 %d/%d，本次 +%d）",
				stageTag, hitsDone, info.HammerNum, info.GoldNum, info.GiftCount, info.GiftLimit, giftsDone)

			if !completed {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "等待活跃度铁锤：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(iceCaveWaitActCooldown, "冰窟探宝等待活跃度提升获得免费铁锤后继续破冰")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			slog.Info("冰窟探宝例程完成",
				"role_id", session.RoleID(),
				"completed", completed,
				"hits_done", hitsDone,
				"hammer_left", info.HammerNum,
				"gold_num", info.GoldNum,
				"gifts_done", giftsDone,
			)
			return nil
		},
	)
}
