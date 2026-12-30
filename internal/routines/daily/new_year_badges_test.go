package daily

import (
	"context"
	"errors"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func encodeNewYearBadgesInfoForTest(info *protocol.NewYearBadgesInfo) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(info.Badges)))
	for _, b := range info.Badges {
		w.WriteInt32(b.ItemID)
		w.WriteInt32(b.Num)
	}
	w.WriteUint16(uint16(len(info.Grids)))
	for _, g := range info.Grids {
		w.WriteInt32(g.ItemID)
		w.WriteInt32(g.Num)
		w.WriteInt8(g.Type)
		w.WriteInt8(g.PosX)
		w.WriteInt8(g.PosY)
		if g.IsAlight {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	if info.BigAwardGot {
		w.WriteInt8(1)
	} else {
		w.WriteInt8(0)
	}
	return w.Bytes()
}

func TestSelectNextNewYearBadgeGrid_PrioritizesLineCompletion(t *testing.T) {
	// 5×5 棋盘，第 1 行 (1..4, 1) 已亮 4 格，仅差 (5,1) 凑齐 5 连线；
	// 另有 (2,2) 未亮且所需徽章充足。启发式应优先选择 (5,1) 立即完成连线领奖！
	var grids []protocol.NewYearBadgeGrid
	for y := int8(1); y <= 5; y++ {
		for x := int8(1); x <= 5; x++ {
			lit := y == 1 && x <= 4
			grids = append(grids, protocol.NewYearBadgeGrid{
				ItemID:   6001,
				Num:      1,
				Type:     0,
				PosX:     x,
				PosY:     y,
				IsAlight: lit,
			})
		}
	}
	idx, ok := selectNextNewYearBadgeGrid(grids, map[int32]int32{6001: 1})
	if !ok {
		t.Fatalf("expected candidate cell found")
	}
	if grids[idx].PosX != 5 || grids[idx].PosY != 1 {
		t.Fatalf("expected line-completing cell (5,1), got (%d,%d)", grids[idx].PosX, grids[idx].PosY)
	}
}

func TestNewYearBadgesRoutine_LightsRemainingAndClaimsBigAward(t *testing.T) {
	var mu sync.Mutex
	stock := map[int32]int32{6001: 2, 6002: 1}
	grids := []protocol.NewYearBadgeGrid{
		{ItemID: 6001, Num: 1, Type: 0, PosX: 1, PosY: 1, IsAlight: true},
		{ItemID: 6001, Num: 1, Type: 0, PosX: 2, PosY: 1, IsAlight: false},
		{ItemID: 6002, Num: 1, Type: 0, PosX: 1, PosY: 2, IsAlight: false},
		{ItemID: 1747, Num: 50000, Type: 1, PosX: 6, PosY: 1, IsAlight: false},
	}
	bigAwardGot := false
	var litCoords [][2]int8
	bigAwardCalls := 0

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDNewYearBadgesInfo:
			return protocol.NewPacket(req.ActionID, encodeNewYearBadgesInfoForTest(&protocol.NewYearBadgesInfo{
				Badges: []protocol.NewYearBadgeStock{
					{ItemID: 6001, Num: stock[6001]},
					{ItemID: 6002, Num: stock[6002]},
				},
				Grids:       grids,
				BigAwardGot: bigAwardGot,
			}))
		case protocol.ActionIDNewYearBadgesAlight:
			r := protocol.NewReader(req.Payload)
			x, _ := r.ReadInt8()
			y, _ := r.ReadInt8()
			litCoords = append(litCoords, [2]int8{x, y})
			for i := range grids {
				if grids[i].Type == 0 && grids[i].PosX == x && grids[i].PosY == y {
					grids[i].IsAlight = true
					stock[grids[i].ItemID] -= grids[i].Num
				}
			}
			w := protocol.NewWriter()
			w.WriteUint8(protocol.NewYearBadgesResultSuccess)
			if x == 2 && y == 1 {
				grids[3].IsAlight = true
				w.WriteUint16(1)
				w.WriteInt8(6)
				w.WriteInt8(1)
				w.WriteInt32(1747)
				w.WriteInt32(50000)
			} else {
				w.WriteUint16(0)
			}
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDNewYearBadgesGetBigAward:
			bigAwardCalls++
			bigAwardGot = true
			return protocol.NewPacket(req.ActionID, []byte{protocol.NewYearBadgesResultSuccess})
		default:
			t.Fatalf("unexpected action: %#x", req.ActionID)
			return nil
		}
	})
	defer cleanup()

	var rep scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) { rep = p })
	if err := NewNewYearBadgesRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(litCoords) != 2 || bigAwardCalls != 1 || !bigAwardGot {
		t.Fatalf("expected 2 lights and 1 big award claim, got lights=%v bigCalls=%d got=%v", litCoords, bigAwardCalls, bigAwardGot)
	}
	if rep.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s", rep.StatusHint)
	}
}

func TestNewYearBadgesRoutine_WaitsForMoreBadgesWhenIncomplete(t *testing.T) {
	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		return protocol.NewPacket(req.ActionID, encodeNewYearBadgesInfoForTest(&protocol.NewYearBadgesInfo{
			Badges: []protocol.NewYearBadgeStock{{ItemID: 6001, Num: 0}},
			Grids: []protocol.NewYearBadgeGrid{
				{ItemID: 6001, Num: 1, Type: 0, PosX: 1, PosY: 1, IsAlight: false},
			},
			BigAwardGot: false,
		}))
	})
	defer cleanup()

	err := NewNewYearBadgesRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError waiting for more badges, got %v", err)
	}
}
