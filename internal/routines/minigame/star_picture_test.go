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

func TestStarPictureRoutine_WeekendDrawsBothFreeChances(t *testing.T) {
	var hasDiv, divCalls, gainCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStarPictureInfo:
			_ = protocol.WritePacket(conn, protocol.BuildStarPictureInfoResultPacket(protocol.StarPictureInfo{
				HasDivination:   hasDiv.Load(),
				FreeDivination:  2, // 周末/幸运日 2 次免费额度
				IngotDivination: 2,
				ChipCount:       33 + hasDiv.Load(),
				CurDeployLevel:  1,
			}))
		case protocol.ActionIDStarPictureDivination:
			divCalls.Add(1)
			hasDiv.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StarPictureResultSuccess}))
		case protocol.ActionIDStarPictureGainAward:
			gainCalls.Add(1)
			w := protocol.NewWriter()
			w.WriteUint8(protocol.StarPictureResultSuccess)
			w.WriteUint16(1)
			w.WriteInt32(6908)
			w.WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		default:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		}
	})
	defer sess.Close()

	if err := NewStarPictureRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if divCalls.Load() != 2 || gainCalls.Load() != 2 {
		t.Fatalf("expected 2 free draws + 2 gain_award calls on weekend, got div=%d gain=%d", divCalls.Load(), gainCalls.Load())
	}
}

func TestStarPictureRoutine_ResumesSecondFreeChanceWhenPartial(t *testing.T) {
	var hasDiv atomic.Int32
	hasDiv.Store(1) // 已抽 1 次，还剩 1 次免费 (1 < 2)
	var divCalls, gainCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStarPictureInfo:
			_ = protocol.WritePacket(conn, protocol.BuildStarPictureInfoResultPacket(protocol.StarPictureInfo{
				HasDivination:   hasDiv.Load(),
				FreeDivination:  2,
				IngotDivination: 2,
				ChipCount:       34,
				CurDeployLevel:  1,
			}))
		case protocol.ActionIDStarPictureDivination:
			divCalls.Add(1)
			hasDiv.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StarPictureResultSuccess}))
		case protocol.ActionIDStarPictureGainAward:
			gainCalls.Add(1)
			w := protocol.NewWriter()
			w.WriteUint8(protocol.StarPictureResultSuccess)
			w.WriteUint16(1)
			w.WriteInt32(6908)
			w.WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		default:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		}
	})
	defer sess.Close()

	if err := NewStarPictureRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if divCalls.Load() != 1 || gainCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 remaining free draw + 1 gain_award, got div=%d gain=%d", divCalls.Load(), gainCalls.Load())
	}
}
