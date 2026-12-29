package daily

import (
	"context"
	"errors"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func encodeGlazeState(season int32, recv int8) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(season)
	w.WriteInt8(recv)
	return w.Bytes()
}

func encodeGlazeMainPanel(season, round, score int32, claimed []int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(season)
	w.WriteInt32(round)
	w.WriteUint16(uint16(len(claimed)))
	for _, id := range claimed {
		w.WriteInt32(id)
	}
	w.WriteUint16(0) // tasks
	w.WriteInt8(1)
	w.WriteInt8(1)
	w.WriteInt32(score)
	return w.Bytes()
}

func encodeGlazeDailyTasks(rows []protocol.GlazePavilionDailyTaskProgress) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(rows)))
	for _, r := range rows {
		w.WriteInt32(r.DailyTaskID)
		w.WriteInt32(r.TaskValue)
		if r.IsGet {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	return w.Bytes()
}

func encodeGlazeLimitedInfo(buyTimes map[int32]int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(0)
	w.WriteUint16(uint16(len(buyTimes)))
	for id, cnt := range buyTimes {
		w.WriteInt32(id)
		w.WriteInt32(cnt)
	}
	return w.Bytes()
}

func TestGlazePavilionRoutine_ClaimsDailyTasksFreeGiftAndScoreAwards(t *testing.T) {
	var mu sync.Mutex
	nowScore := int32(60)
	claimedTasks := map[int32]bool{}
	claimedScores := []int32{}
	buyTimes := map[int32]int32{}
	var claimedTaskIDs, claimedScoreIDs, limitedBuyIDs []int32

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDGlazePavilionGetState:
			return protocol.NewPacket(req.ActionID, encodeGlazeState(4, 1))
		case protocol.ActionIDGlazePavilionMainPanelInfo:
			return protocol.NewPacket(req.ActionID, encodeGlazeMainPanel(4, 1, nowScore, claimedScores))
		case protocol.ActionIDGlazePavilionDailyTaskInfo:
			// Season 4: 16/17/18 active (300/600/1000), 19 charge (0/100), 20 spend (0/500)
			rows := []protocol.GlazePavilionDailyTaskProgress{
				{DailyTaskID: 16, TaskValue: 1200, IsGet: claimedTasks[16]},
				{DailyTaskID: 17, TaskValue: 1200, IsGet: claimedTasks[17]},
				{DailyTaskID: 18, TaskValue: 1200, IsGet: claimedTasks[18]},
				{DailyTaskID: 19, TaskValue: 0, IsGet: false},
				{DailyTaskID: 20, TaskValue: 0, IsGet: false},
			}
			return protocol.NewPacket(req.ActionID, encodeGlazeDailyTasks(rows))
		case protocol.ActionIDGlazePavilionGetDailyTask:
			r := protocol.NewReader(req.Payload)
			tid, _ := r.ReadInt32()
			claimedTasks[tid] = true
			claimedTaskIDs = append(claimedTaskIDs, tid)
			nowScore += 20 // 60 + 3*20 = 120 -> unlocks tier 1 (need_score=100, id=64)
			return protocol.NewPacket(req.ActionID, []byte{protocol.GlazePavilionResultSuccess})
		case protocol.ActionIDGlazePavilionLimitedBuyInfo:
			return protocol.NewPacket(req.ActionID, encodeGlazeLimitedInfo(buyTimes))
		case protocol.ActionIDGlazePavilionLimitedBuy:
			r := protocol.NewReader(req.Payload)
			lid, _ := r.ReadInt32()
			buyTimes[lid]++
			limitedBuyIDs = append(limitedBuyIDs, lid)
			return protocol.NewPacket(req.ActionID, []byte{protocol.GlazePavilionResultSuccess})
		case protocol.ActionIDGlazePavilionGetScoreAward:
			r := protocol.NewReader(req.Payload)
			aid, _ := r.ReadInt32()
			claimedScores = append(claimedScores, aid)
			claimedScoreIDs = append(claimedScoreIDs, aid)
			return protocol.NewPacket(req.ActionID, []byte{protocol.GlazePavilionResultSuccess})
		default:
			t.Fatalf("unexpected action: %#x", req.ActionID)
			return nil
		}
	})
	defer cleanup()

	var reported scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})
	if err := NewGlazePavilionRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(claimedTaskIDs) != 3 || claimedTaskIDs[0] != 16 || claimedTaskIDs[1] != 17 || claimedTaskIDs[2] != 18 {
		t.Fatalf("expected active tasks 16,17,18 claimed, got %v", claimedTaskIDs)
	}
	if len(limitedBuyIDs) != 1 || limitedBuyIDs[0] != 25 {
		t.Fatalf("expected only free gift 25 claimed, got %v", limitedBuyIDs)
	}
	if len(claimedScoreIDs) != 1 || claimedScoreIDs[0] != 64 {
		t.Fatalf("expected score tier 64 (100 score) claimed, got %v", claimedScoreIDs)
	}
	if reported.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s", reported.StatusHint)
	}
}

func TestGlazePavilionRoutine_WaitsForHigherActivityAndNotOpen(t *testing.T) {
	// Case 1: Season == 0 -> StatusNotOpen
	sess1, cleanup1 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		return protocol.NewPacket(req.ActionID, encodeGlazeState(0, 0))
	})
	defer cleanup1()
	var rep1 scheduler.RoutineProgress
	ctx1 := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) { rep1 = p })
	if err := NewGlazePavilionRoutine().Execute(ctx1, sess1, nil); err != nil {
		t.Fatalf("unexpected err on closed season: %v", err)
	}
	if rep1.StatusHint != scheduler.StatusNotOpen {
		t.Fatalf("expected StatusNotOpen, got %s", rep1.StatusHint)
	}

	// Case 2: Active value 400 -> claims 300 task (id=1), enters 45m cooldown waiting for 600 & 1000
	var mu sync.Mutex
	var claimed []int32
	sess2, cleanup2 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDGlazePavilionGetState:
			return protocol.NewPacket(req.ActionID, encodeGlazeState(1, 1))
		case protocol.ActionIDGlazePavilionMainPanelInfo:
			return protocol.NewPacket(req.ActionID, encodeGlazeMainPanel(1, 1, 20, nil))
		case protocol.ActionIDGlazePavilionDailyTaskInfo:
			return protocol.NewPacket(req.ActionID, encodeGlazeDailyTasks([]protocol.GlazePavilionDailyTaskProgress{
				{DailyTaskID: 1, TaskValue: 400, IsGet: false},
				{DailyTaskID: 2, TaskValue: 400, IsGet: false},
				{DailyTaskID: 3, TaskValue: 400, IsGet: false},
			}))
		case protocol.ActionIDGlazePavilionGetDailyTask:
			r := protocol.NewReader(req.Payload)
			tid, _ := r.ReadInt32()
			claimed = append(claimed, tid)
			return protocol.NewPacket(req.ActionID, []byte{protocol.GlazePavilionResultSuccess})
		case protocol.ActionIDGlazePavilionLimitedBuyInfo:
			return protocol.NewPacket(req.ActionID, encodeGlazeLimitedInfo(map[int32]int32{1: 1}))
		default:
			return nil
		}
	})
	defer cleanup2()

	err := NewGlazePavilionRoutine().Execute(context.Background(), sess2, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError waiting for 600/1000 activity, got %v", err)
	}
	if len(claimed) != 1 || claimed[0] != 1 {
		t.Fatalf("expected only task 1 claimed at 400 activity, got %v", claimed)
	}
}
