package dungeon

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestEliteSweepStaminaCooldown(t *testing.T) {
	cases := []struct {
		stamina int
		want    time.Duration
	}{
		{stamina: 50, want: 0},
		{stamina: 80, want: 0},
		{stamina: 49, want: 30 * time.Minute}, // 6m -> clamped to 30m
		{stamina: 45, want: 30 * time.Minute}, // 30m
		{stamina: 40, want: 60 * time.Minute}, // 60m
		{stamina: 35, want: 90 * time.Minute}, // 90m
		{stamina: 30, want: 2 * time.Hour},    // 120m
		{stamina: 0, want: 2 * time.Hour},     // 300m -> clamped to 2h
		{stamina: -5, want: 2 * time.Hour},
	}
	for _, tc := range cases {
		got := eliteSweepStaminaCooldown(tc.stamina)
		if got != tc.want {
			t.Errorf("eliteSweepStaminaCooldown(%d) = %v, want %v", tc.stamina, got, tc.want)
		}
	}
}

func TestEliteSweepRoutine_WaitsUntil50StaminaWithoutPackets(t *testing.T) {
	var packetCount atomic.Int32
	sess := newScrollTestSession(t, "s0-elite-batch-test", func(conn net.Conn, pkt *protocol.Packet) {
		packetCount.Add(1)
	})
	sess.SetStamina(35)

	routine := NewEliteSweepRoutine(nil)
	if routine.Interval() != 2*time.Hour {
		t.Fatalf("dungeon_sweep base interval = %v, want 2h", routine.Interval())
	}

	before := time.Now()
	err := routine.Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError when stamina=35 (<50), got %v", err)
	}
	wait := cd.Until.Sub(before)
	if wait < 89*time.Minute || wait > 91*time.Minute {
		t.Fatalf("expected ~90m cooldown for stamina=35, got %v", wait)
	}
	if got := packetCount.Load(); got != 0 {
		t.Fatalf("expected 0 packets sent while waiting for 50 stamina, got %d", got)
	}
}
