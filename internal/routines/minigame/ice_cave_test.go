package minigame

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func makeFullIceGridForTest(openNonIron map[int32]bool, openIron map[int32]bool) []protocol.IceCaveSlot {
	slots := make([]protocol.IceCaveSlot, 0, 28)
	dirs := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for c := 1; c <= 7; c++ {
		for r := 1; r <= 4; r++ {
			id := iceCaveID(c, r)
			if openNonIron[id] {
				slots = append(slots, protocol.IceCaveSlot{Ice: id, State: protocol.IceCaveResultIsOpen, IsIron: 0})
				continue
			}
			if openIron[id] {
				slots = append(slots, protocol.IceCaveSlot{Ice: id, State: protocol.IceCaveResultIsOpen, IsIron: 1})
				continue
			}
			waitOpen := c == 1
			if !waitOpen {
				for _, d := range dirs {
					nid := iceCaveID(c+d[0], r+d[1])
					if openNonIron[nid] {
						waitOpen = true
						break
					}
				}
			}
			st := protocol.IceCaveResultUnOpen
			if waitOpen {
				st = protocol.IceCaveResultWaitOpen
			}
			slots = append(slots, protocol.IceCaveSlot{Ice: id, State: st, IsIron: 0})
		}
	}
	return slots
}

func TestIceCavePathfindingAvoidsIronAndComputesStandLocation(t *testing.T) {
	info := &protocol.IceCaveInfo{
		Location: 32,
		Slots: makeFullIceGridForTest(
			map[int32]bool{12: true, 22: true, 32: true},
			map[int32]bool{42: true, 52: true, 53: true, 54: true},
		),
	}
	target, ok := selectNextIceCaveTarget(info)
	if !ok || target != 31 {
		t.Fatalf("expected optimal bypass target 31, got %d (ok=%v)", target, ok)
	}
	info.Location = 12
	stand := findIceCaveStandLocation(info, 31)
	if stand != 32 {
		t.Fatalf("expected stand location 32 adjacent to 31, got %d", stand)
	}
}

func TestIceCaveRoutine_ClearsStageBypassesIronAndExchangesGifts(t *testing.T) {
	var mu sync.Mutex
	openNonIron := map[int32]bool{}
	openIron := map[int32]bool{}
	ironBlocks := map[int32]bool{22: true}
	location := int32(0)
	hammers := int32(20)
	gold := int32(5)
	giftCount := int32(0)
	var hits [][2]int32
	giftCalls := 0

	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		mu.Lock()
		defer mu.Unlock()
		switch pkt.ActionID {
		case protocol.ActionIDIceCaveInfo:
			_ = protocol.WritePacket(conn, protocol.BuildIceCaveInfoResultPacket(protocol.IceCaveInfo{
				Slots:       makeFullIceGridForTest(openNonIron, openIron),
				Location:    location,
				ActiveNum:   55,
				ActiveLimit: 150,
				HammerNum:   hammers,
				HammerLimit: 10,
				HammerIngot: 20,
				GoldNum:     gold,
				GiftItem:    5001,
				GiftGold:    10,
				GiftCount:   giftCount,
				GiftLimit:   5,
			}))
		case protocol.ActionIDIceCaveHit:
			r := protocol.NewReader(pkt.Payload)
			target, _ := r.ReadInt32()
			stand, _ := r.ReadInt32()
			hits = append(hits, [2]int32{target, stand})
			hammers--
			w := protocol.NewWriter()
			w.WriteUint8(protocol.IceCaveResultSuccess)
			if ironBlocks[target] {
				openIron[target] = true
				w.WriteUint16(0)
				w.WriteUint16(0)
			} else {
				openNonIron[target] = true
				location = target
				gold += 2
				w.WriteUint16(1)
				w.WriteInt32(101)
				w.WriteInt32(2)
				if target/10 == 7 {
					w.WriteUint16(1)
					w.WriteInt32(202)
					w.WriteInt32(1)
				} else {
					w.WriteUint16(0)
				}
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDIceCaveHit, w.Bytes()))
		case protocol.ActionIDIceCaveGetGift:
			giftCalls++
			gold -= 10
			giftCount++
			_ = protocol.WritePacket(conn, protocol.BuildIceCaveGiftResultPacket(protocol.IceCaveResultSuccess))
		default:
			t.Errorf("unexpected action (must never call buy_hammer): %#x", pkt.ActionID)
		}
	})
	defer sess.Close()

	var rep scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) { rep = p })
	if err := NewIceCaveRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if location/10 != 7 {
		t.Fatalf("expected to reach column 7, got location=%d hits=%v", location, hits)
	}
	if len(hits) != 9 {
		t.Fatalf("expected 9 optimal hits bypassing iron at 22, got %d: %v", len(hits), hits)
	}
	if giftCalls != 2 || giftCount != 2 {
		t.Fatalf("expected 2 gift exchanges, got calls=%d count=%d", giftCalls, giftCount)
	}
	if rep.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s", rep.StatusHint)
	}
}

func TestIceCaveRoutine_WaitsForHammersWhenZero(t *testing.T) {
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		_ = protocol.WritePacket(conn, protocol.BuildIceCaveInfoResultPacket(protocol.IceCaveInfo{
			Slots:       makeFullIceGridForTest(map[int32]bool{12: true, 22: true}, nil),
			Location:    22,
			ActiveNum:   80,
			ActiveLimit: 150,
			HammerNum:   0,
			GiftItem:    5001,
			GiftGold:    10,
			GiftLimit:   5,
		}))
	})
	defer sess.Close()

	err := NewIceCaveRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError waiting for hammers, got %v", err)
	}
}
