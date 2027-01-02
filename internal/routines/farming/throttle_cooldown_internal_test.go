package farming

import (
	"context"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestClampDuration(t *testing.T) {
	if got := clampDuration(2*time.Minute, 5*time.Minute, 6*time.Hour); got != 5*time.Minute {
		t.Fatalf("got %v, want 5m", got)
	}
	if got := clampDuration(10*time.Hour, 5*time.Minute, 6*time.Hour); got != 6*time.Hour {
		t.Fatalf("got %v, want 6h", got)
	}
	if got := clampDuration(45*time.Minute, 5*time.Minute, 6*time.Hour); got != 45*time.Minute {
		t.Fatalf("got %v, want 45m", got)
	}
}

func TestFarmingRoutineIntervals(t *testing.T) {
	if got := NewHerbGardenRoutine().Interval(); got != time.Hour {
		t.Fatalf("herb_garden interval = %v, want 1h", got)
	}
	if got := NewPartnerExpeditionRoutine().Interval(); got != time.Hour {
		t.Fatalf("partner_expedition interval = %v, want 1h", got)
	}
	if got := NewPilgrimageRoutine().Interval(); got != 45*time.Minute {
		t.Fatalf("pilgrimage interval = %v, want 45m", got)
	}
	if got := NewCrystalMineRoutine().Interval(); got != 90*time.Minute {
		t.Fatalf("crystal_mine interval = %v, want 90m", got)
	}
}

func TestCrossPilgrimageExhaustedFlags(t *testing.T) {
	sess := client.NewRoleSession(client.SessionConfig{RoleID: "test-pilgrimage"})

	// 护送次数 3/3 -> escortExhausted=true
	escortExhausted := crossPilgrimageEscortStatus(
		context.Background(),
		sess,
		func(pkt *protocol.Packet, expectedAct uint32, d time.Duration) (*protocol.Packet, error) {
			w := protocol.NewWriter()
			w.WriteUint16(0) // protection list
			w.WriteUint16(0) // protect player list
			w.WriteUint8(3)  // TakeBibleTimes = 3
			w.WriteInt8(3)   // TotalTakeBibleTimes = 3
			w.WriteInt16(0)  // RefreshPrice
			w.WriteInt8(0)   // TakeBibleStatus
			w.WriteUint8(5)  // CanProtection
			w.WriteString("")
			w.WriteInt8(0).WriteInt8(0)
			return protocol.NewPacket(expectedAct, w.Bytes()), nil
		},
		func(m uint8) uint8 { return m },
	)
	if !escortExhausted {
		t.Fatalf("expected escortExhausted=true when TakeBibleTimes=3/3")
	}

	// 打劫路况返回 CanRobTimes=0 -> robExhausted=true
	_, robExhausted := crossPilgrimageRobStatus(
		context.Background(),
		sess,
		1001,
		func(pkt *protocol.Packet, expectedAct uint32, d time.Duration) (*protocol.Packet, error) {
			if expectedAct == protocol.ActionIDStTakeBibleCrossOpen {
				return protocol.NewPacket(expectedAct, []byte{0}), nil
			}
			return protocol.NewPacket(expectedAct, nil), nil
		},
		func(m uint8) uint8 { return m },
		DefaultPilgrimageConfig(),
		func([]byte) (*protocol.StTakeBibleCrossRoadInfo, error) {
			return &protocol.StTakeBibleCrossRoadInfo{CanRobTimes: 0}, nil
		},
	)
	if !robExhausted {
		t.Fatalf("expected robExhausted=true when CanRobTimes=0")
	}
}
