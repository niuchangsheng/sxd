package daily

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestEraRebirthLevelUpRoutine_UpgradesUntilNotEnoughItem(t *testing.T) {
	var mu sync.Mutex
	level := int32(100)
	exp := int64(50000)
	var upCalls int

	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEraRebirthAttrSeason:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 2}))
		case protocol.ActionIDEraRebirthAttrPanel:
			mu.Lock()
			p := protocol.EraRebirthAttrPanel{
				IsStartFunc:       true,
				Level:             level,
				SeasonExp:         exp,
				SeasonCoin:        30000,
				SeasonDan:         100,
				MissionLevel:      25,
				IsAutoUseTimeItem: true,
				PlayerLevel:       300,
			}
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.BuildEraRebirthAttrFullPanelPacket(p))
		case protocol.ActionIDEraRebirthAttrLevelUp:
			mu.Lock()
			upCalls++
			if upCalls <= 3 {
				level++
				exp -= 10000
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.BuildEraRebirthAttrLevelUpResultPacket(
					protocol.EraRebirthAttrSuccess,
					[]protocol.EraRebirthTimeItem{{ItemID: 10754, Num: 1}},
				))
			} else {
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.BuildEraRebirthAttrLevelUpResultPacket(
					protocol.EraRebirthAttrNotEnoughItem, nil,
				))
			}
		}
	})
	defer sess.Close()

	if err := NewEraRebirthLevelUpRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute err: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if level != 103 || upCalls != 4 {
		t.Fatalf("expected level=103 & 4 calls (3 success + 1 not_enough), got level=%d calls=%d", level, upCalls)
	}
}

func TestEraRebirthLevelUpRoutine_AutoStartsSeasonAndStopsOnMissionLimit(t *testing.T) {
	var started atomic.Bool
	var startCalls atomic.Int32
	var upCalls atomic.Int32

	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEraRebirthAttrSeason:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 2}))
		case protocol.ActionIDEraRebirthAttrPanel:
			_ = protocol.WritePacket(conn, protocol.BuildEraRebirthAttrFullPanelPacket(protocol.EraRebirthAttrPanel{
				IsStartFunc:  started.Load(),
				Level:        10,
				MissionLevel: 5,
			}))
		case protocol.ActionIDEraRebirthAttrStartFunc:
			startCalls.Add(1)
			started.Store(true)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EraRebirthAttrSuccess}))
		case protocol.ActionIDEraRebirthAttrLevelUp:
			upCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildEraRebirthAttrLevelUpResultPacket(
				protocol.EraRebirthAttrMissionLimit, nil,
			))
		}
	})
	defer sess.Close()

	if err := NewEraRebirthLevelUpRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute err: %v", err)
	}
	if startCalls.Load() != 1 || upCalls.Load() != 1 {
		t.Fatalf("expected start=1 up=1, got start=%d up=%d", startCalls.Load(), upCalls.Load())
	}
}
