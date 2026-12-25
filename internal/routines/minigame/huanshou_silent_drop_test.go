package minigame

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestHuanshouRoutine_AllCompletedReportsEnded(t *testing.T) {
	rounds := make([]protocol.EudemonsInvadeRound, 0, protocol.EudemonsInvadeTotalRounds)
	for i := 1; i <= protocol.EudemonsInvadeTotalRounds; i++ {
		rounds = append(rounds, protocol.EudemonsInvadeRound{RoundID: int32(i), IsGetAward: 1, IsComplete: 1})
	}
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDHuanshouInvadeInfo:
			_ = protocol.WritePacket(conn, protocol.BuildEudemonsInvadePanelResultPacket(&protocol.EudemonsInvadePanel{
				Result:     protocol.EudemonsInvadeSuccess,
				Rounds:     rounds,
				NowStageID: 15,
			}))
		default:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		}
	})
	defer sess.Close()

	var last scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		last = p
	})
	if err := NewHuanshouRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if last.StatusHint != scheduler.StatusEnded {
		t.Fatalf("expected StatusEnded for 60/60 cleared, got %q (%s)", last.StatusHint, last.Summary)
	}
}

func TestHuanshouRoutine_PanelSilentDropBacksOff(t *testing.T) {
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDHuanshouInvadeInfo:
			// 静默丢弃，模拟服务端无回包
		default:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		}
	})
	defer sess.Close()

	routine := NewHuanshouRoutine()
	var lastErr error
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		lastErr = routine.Execute(ctx, sess, nil)
		cancel()
		var cdErr *scheduler.CooldownError
		if !errors.As(lastErr, &cdErr) {
			t.Fatalf("第 %d 次静默丢包期望 CooldownError，实际: %v", i+1, lastErr)
		}
	}
}
