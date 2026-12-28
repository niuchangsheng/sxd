package daily

import (
	"context"
	"errors"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func encodeTombPanelForTest(resNum int32, freeTimes int8, typeID int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(resNum)
	w.WriteInt8(freeTimes)
	w.WriteUint16(0) // protections
	w.WriteInt32(0)  // buy_times
	w.WriteInt32(10) // draw_times
	w.WriteInt32(typeID)
	w.WriteInt32(0)
	w.WriteInt32(0)
	return w.Bytes()
}

func TestTombArtifactsRoutine_FreeDrawZhaoLing(t *testing.T) {
	var (
		mu        sync.Mutex
		freeLeft  int8 = 1
		drawCalls int
		lastType  int32
		lastMode  uint8
	)

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDTombArtifactsGetState:
			return protocol.NewPacket(req.ActionID, []byte{1})
		case protocol.ActionIDTombArtifactsMainPanel:
			r := protocol.NewReader(req.Payload)
			tid, _ := r.ReadInt32()
			return protocol.NewPacket(req.ActionID, encodeTombPanelForTest(25, freeLeft, tid))
		case protocol.ActionIDTombArtifactsDraw:
			r := protocol.NewReader(req.Payload)
			lastType, _ = r.ReadInt32()
			lastMode, _ = r.ReadUint8()
			drawCalls++
			if freeLeft > 0 {
				freeLeft--
			}
			w := protocol.NewWriter()
			w.WriteUint8(protocol.TombArtifactsResultSuccess)
			w.WriteUint16(1)
			w.WriteInt32(101)
			w.WriteInt8(0)
			w.WriteInt8(1)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		default:
			return nil
		}
	})
	defer cleanup()

	var reported scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})

	rt := NewTombArtifactsRoutine(TombArtifactsConfig{DrawType: "zhao_ling"})
	if err := rt.Execute(ctx, sess, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if drawCalls != 1 || lastType != protocol.TombArtifactsTypeZhaoLing || lastMode != protocol.TombArtifactsDrawOne {
		t.Fatalf("expected 1 free DRAW_ONE on zhao_ling(2), got calls=%d type=%d mode=%d", drawCalls, lastType, lastMode)
	}
	if reported.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s (%s)", reported.StatusHint, reported.Summary)
	}
}

func TestTombArtifactsRoutine_PackFullAndNotOpen(t *testing.T) {
	// 1. Pack full enters cooldown
	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDTombArtifactsGetState:
			return protocol.NewPacket(req.ActionID, []byte{1})
		case protocol.ActionIDTombArtifactsMainPanel:
			return protocol.NewPacket(req.ActionID, encodeTombPanelForTest(0, 1, protocol.TombArtifactsTypeXunQi))
		case protocol.ActionIDTombArtifactsDraw:
			return protocol.NewPacket(req.ActionID, []byte{protocol.TombArtifactsResultItemPackFull})
		default:
			return nil
		}
	})
	defer cleanup()

	err := NewTombArtifactsRoutine(TombArtifactsConfig{DrawType: "xun_qi"}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError on pack full, got %v", err)
	}

	// 2. Draw returns FUNCTION_NO_OPEN reports StatusNotOpen
	sess2, cleanup2 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDTombArtifactsGetState:
			return protocol.NewPacket(req.ActionID, []byte{1})
		case protocol.ActionIDTombArtifactsMainPanel:
			return protocol.NewPacket(req.ActionID, encodeTombPanelForTest(0, 1, protocol.TombArtifactsTypeXunQi))
		case protocol.ActionIDTombArtifactsDraw:
			return protocol.NewPacket(req.ActionID, []byte{protocol.TombArtifactsResultFunctionNoOpen})
		default:
			return nil
		}
	})
	defer cleanup2()

	var reported scheduler.RoutineProgress
	ctx2 := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})
	if err := NewTombArtifactsRoutine(TombArtifactsConfig{}).Execute(ctx2, sess2, nil); err != nil {
		t.Fatalf("expected nil on closed tomb_artifacts, got %v", err)
	}
	if reported.StatusHint != scheduler.StatusNotOpen {
		t.Fatalf("expected StatusNotOpen, got %s", reported.StatusHint)
	}

	// 3. State == 0 & free_times == 0 reports StatusCompleted (already drew today)
	sess3, cleanup3 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDTombArtifactsGetState:
			return protocol.NewPacket(req.ActionID, []byte{0})
		case protocol.ActionIDTombArtifactsMainPanel:
			return protocol.NewPacket(req.ActionID, encodeTombPanelForTest(7, 0, protocol.TombArtifactsTypeXunQi))
		default:
			return nil
		}
	})
	defer cleanup3()

	var reported3 scheduler.RoutineProgress
	ctx3 := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported3 = p
	})
	if err := NewTombArtifactsRoutine(TombArtifactsConfig{}).Execute(ctx3, sess3, nil); err != nil {
		t.Fatalf("expected nil on already-used free draw, got %v", err)
	}
	if reported3.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s", reported3.StatusHint)
	}
}
