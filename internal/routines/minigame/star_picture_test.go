package minigame

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestStarPictureRoutine_ClaimsPendingAwardsEvenAfterDivination(t *testing.T) {
	var gainCalls, divCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStarPictureInfo:
			var awards []protocol.StarPictureAward
			if gainCalls.Load() == 0 {
				awards = []protocol.StarPictureAward{
					{ID: 1, ItemID: 6907, ItemCount: 1},
					{ID: 2, ItemID: 6909, ItemCount: 1},
				}
			}
			_ = protocol.WritePacket(conn, protocol.BuildStarPictureInfoResultPacket(protocol.StarPictureInfo{
				HasDivination:   1,
				FreeDivination:  1,
				IngotDivination: 2,
				ChipCount:       71,
				CurDeployLevel:  1,
				Awards:          awards,
			}))
		case protocol.ActionIDStarPictureGainAward:
			gainCalls.Add(1)
			w := protocol.NewWriter()
			w.WriteUint8(protocol.StarPictureResultSuccess)
			w.WriteUint16(2)
			w.WriteInt32(6907)
			w.WriteInt32(1)
			w.WriteInt32(6909)
			w.WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDStarPictureDivination:
			divCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StarPictureResultSuccess}))
		default:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		}
	})
	defer sess.Close()

	var last scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		last = p
	})
	if err := NewStarPictureRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if gainCalls.Load() != 1 {
		t.Fatalf("expected 1 gain_award call for pending awards, got %d", gainCalls.Load())
	}
	if divCalls.Load() != 0 {
		t.Fatalf("must NOT divinate when HasDivination=1 (ingot risk!), got %d", divCalls.Load())
	}
	if last.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %q", last.StatusHint)
	}
}
