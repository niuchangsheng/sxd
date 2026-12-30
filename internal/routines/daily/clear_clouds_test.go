package daily

import (
	"context"
	"errors"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func encodeClearCloudsPanelForTest(p *protocol.ClearCloudsPanel) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(p.Result)
	if p.Result != protocol.ClearCloudsResultSuccess && p.Floor == 0 {
		return w.Bytes()
	}
	w.WriteInt32(p.Floor)
	w.WriteInt32(p.BigAwardID)
	w.WriteInt32(p.ConfirmFlag)
	w.WriteInt32(p.TokenNum)
	w.WriteInt32(p.TotalTimes)
	w.WriteUint16(uint16(len(p.AwardList)))
	for _, g := range p.AwardList {
		w.WriteInt32(g.GridID)
		w.WriteInt32(g.ItemID)
		w.WriteInt32(g.ItemNum)
		w.WriteInt32(g.BigFlag)
	}
	w.WriteUint16(uint16(len(p.ClaimedExtras)))
	for _, id := range p.ClaimedExtras {
		w.WriteInt32(id)
	}
	w.WriteUint16(uint16(len(p.LeftAwardList)))
	for _, la := range p.LeftAwardList {
		w.WriteInt32(la.ItemID)
		w.WriteInt32(la.ItemNum)
		w.WriteInt32(la.LeftNum)
	}
	w.WriteInt32(p.NowSeason)
	return w.Bytes()
}

func TestClearCloudsRoutine_FullFlowClaimGiftSelectAwardExploreNextFloorAndExtra(t *testing.T) {
	var mu sync.Mutex
	floor := int32(1)
	bigAwardID := int32(0)
	confirmFlag := int32(0)
	tokens := int32(0)
	totalTimes := int32(18)
	giftBought := int32(0)
	makeEmpty36 := func() []protocol.ClearCloudsOpenedGrid {
		out := make([]protocol.ClearCloudsOpenedGrid, 36)
		for i := 0; i < 36; i++ {
			out[i] = protocol.ClearCloudsOpenedGrid{GridID: int32(i + 1)}
		}
		return out
	}
	opened := makeEmpty36()
	claimedExtras := []int32{}
	selectTimes := map[int32]int32{}
	var selectedAwards []int32
	var boughtGifts []int32
	var exploredGrids []int32
	nextFloorCalls := 0
	extraCalls := 0

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDClearCloudsOpenPanel:
			return protocol.NewPacket(req.ActionID, encodeClearCloudsPanelForTest(&protocol.ClearCloudsPanel{
				Result:        protocol.ClearCloudsResultSuccess,
				Floor:         floor,
				BigAwardID:    bigAwardID,
				ConfirmFlag:   confirmFlag,
				TokenNum:      tokens,
				TotalTimes:    totalTimes,
				AwardList:     opened,
				ClaimedExtras: claimedExtras,
				NowSeason:     2,
			}))
		case protocol.ActionIDClearCloudsOpenBuyPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ClearCloudsResultSuccess)
			w.WriteInt32(750) // active_degree >= 600
			w.WriteInt32(0)
			w.WriteInt32(0)
			w.WriteUint16(1)
			w.WriteInt32(1)
			w.WriteInt32(giftBought)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDClearCloudsBuyGift:
			r := protocol.NewReader(req.Payload)
			gid, _ := r.ReadInt32()
			if gid != protocol.ClearCloudsFreeActiveGiftID {
				t.Fatalf("0-ingot violation! attempted to buy non-free gift %d", gid)
			}
			boughtGifts = append(boughtGifts, gid)
			giftBought++
			tokens += 3
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ClearCloudsResultSuccess)
			w.WriteInt32(gid)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDClearCloudsBigAwardList:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ClearCloudsResultSuccess)
			w.WriteUint16(uint16(len(selectTimes)))
			for id, cnt := range selectTimes {
				w.WriteInt32(id)
				w.WriteInt32(cnt)
			}
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDClearCloudsSelectBigAward:
			r := protocol.NewReader(req.Payload)
			aid, _ := r.ReadInt32()
			bigAwardID = aid
			selectTimes[aid]++
			selectedAwards = append(selectedAwards, aid)
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ClearCloudsResultSuccess)
			w.WriteUint16(0)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDClearCloudsStartConfirm:
			confirmFlag = 1
			return protocol.NewPacket(req.ActionID, []byte{protocol.ClearCloudsResultSuccess})
		case protocol.ActionIDClearCloudsFindTreasure:
			r := protocol.NewReader(req.Payload)
			gid, _ := r.ReadInt32()
			exploredGrids = append(exploredGrids, gid)
			tokens--
			totalTimes++
			bigFlag := int32(0)
			if floor == 1 && gid == 2 {
				bigFlag = 1 // 第 2 格中本层大奖！
			}
			aw := protocol.ClearCloudsOpenedGrid{GridID: gid, ItemID: 6499, ItemNum: 2, BigFlag: bigFlag}
			opened[gid-1] = aw
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ClearCloudsResultSuccess)
			w.WriteUint16(1)
			w.WriteInt32(aw.GridID)
			w.WriteInt32(aw.ItemID)
			w.WriteInt32(aw.ItemNum)
			w.WriteInt32(aw.BigFlag)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDClearCloudsIntoNextFloor:
			nextFloorCalls++
			floor++
			bigAwardID = 0
			confirmFlag = 0
			opened = makeEmpty36()
			return protocol.NewPacket(req.ActionID, []byte{protocol.ClearCloudsResultSuccess})
		case protocol.ActionIDClearCloudsGetExtraAward:
			r := protocol.NewReader(req.Payload)
			eid, _ := r.ReadInt32()
			extraCalls++
			claimedExtras = append(claimedExtras, eid)
			return protocol.NewPacket(req.ActionID, []byte{protocol.ClearCloudsResultSuccess})
		default:
			t.Fatalf("unexpected action: %#x", req.ActionID)
			return nil
		}
	})
	defer cleanup()

	var rep scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) { rep = p })
	if err := NewClearCloudsRoutine(DefaultClearCloudsConfig()).Execute(ctx, sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(boughtGifts) != 1 || boughtGifts[0] != 1 {
		t.Fatalf("expected free active gift 1 claimed, got %v", boughtGifts)
	}
	// Floor 1 -> picks ID 3 (星石), hits big award on grid 2 -> advances to Floor 2 -> picks ID 6 (神甲晶石), explores grid 1 with 3rd token!
	if floor != 2 || nextFloorCalls != 1 || len(selectedAwards) != 2 || selectedAwards[0] != 3 || selectedAwards[1] != 6 {
		t.Fatalf("expected floor 2 with awards [3, 6], got floor=%d next=%d awards=%v", floor, nextFloorCalls, selectedAwards)
	}
	if len(exploredGrids) != 3 {
		t.Fatalf("expected all 3 tokens spent exploring, got %v", exploredGrids)
	}
	// totalTimes reached 21 -> season 2 tier 1 (id=7, 20 times) claimed!
	if extraCalls != 1 || len(claimedExtras) != 1 || claimedExtras[0] != 7 {
		t.Fatalf("expected season 2 extra award 7 claimed at 21 times, got calls=%d ids=%v", extraCalls, claimedExtras)
	}
	if rep.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s", rep.StatusHint)
	}
}

func TestClearCloudsRoutine_WaitsForActive600(t *testing.T) {
	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDClearCloudsOpenPanel:
			return protocol.NewPacket(req.ActionID, encodeClearCloudsPanelForTest(&protocol.ClearCloudsPanel{
				Result:      protocol.ClearCloudsResultSuccess,
				Floor:       1,
				BigAwardID:  3,
				ConfirmFlag: 1,
				TokenNum:    0,
				NowSeason:   2,
			}))
		case protocol.ActionIDClearCloudsOpenBuyPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ClearCloudsResultSuccess)
			w.WriteInt32(350) // < 600
			w.WriteInt32(0)
			w.WriteInt32(0)
			w.WriteUint16(0)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		default:
			t.Fatalf("unexpected action: %#x", req.ActionID)
			return nil
		}
	})
	defer cleanup()

	err := NewClearCloudsRoutine(DefaultClearCloudsConfig()).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError waiting for 600 active degree, got %v", err)
	}
}
