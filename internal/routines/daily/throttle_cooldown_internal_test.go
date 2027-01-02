package daily

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestDailyThrottledIntervals(t *testing.T) {
	if got := NewFunctionEndGiftRoutine().Interval(); got != 2*time.Hour {
		t.Fatalf("function_end_gift interval = %v, want 2h", got)
	}
	if got := NewSystemAwardsRoutine().Interval(); got != 2*time.Hour {
		t.Fatalf("system_awards interval = %v, want 2h", got)
	}
	if got := NewWeekendPracticeRoutine(config.WeekendPracticeConfig{}, nil).Interval(); got != 2*time.Hour {
		t.Fatalf("weekend_practice interval = %v, want 2h", got)
	}
}

func TestWeekendPractice_NotOpenSleepsUntilNextDailyReset(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDWeekendPracticeGetState {
				// 0 != WeekendPracticeOpen (1) -> 非周末未开放
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, []byte{0}))
			}
		}
	}()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:     "test-weekend-closed",
		RoleName:   "周末修炼测试",
		ServerAddr: "mock-pipe",
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	r := NewWeekendPracticeRoutine(config.WeekendPracticeConfig{}, nil)
	err := r.Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError when weekend_practice is not open, got %v", err)
	}
	if cd.Until.IsZero() {
		t.Fatalf("expected CooldownError.Until set to NextDailyReset, got zero")
	}
}
