package daily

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

func humanWorldPracticePayload(result uint8, state int32) []byte {
	w := protocol.NewWriter().WriteUint8(result)
	vals := []int32{0, 0, 0, 0, state, 3, 40}
	for _, v := range vals {
		w.WriteInt32(v)
	}
	return w.Bytes()
}

func TestThreeWorldRoutine_IdleStartsPractice(t *testing.T) {
	var startCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			w := protocol.NewWriter().WriteUint8(protocol.ThreeWorldOpen).WriteUint8(uint8(protocol.ThreeWorldIdle))
			w.WriteInt32(0).WriteInt32(0).WriteInt32(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDHumanWorldPractice:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, humanWorldPracticePayload(0, 0)))
		case protocol.ActionIDHumanWorldStart:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess}))
		}
	})
	defer sess.Close()

	if err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("three world: %v", err)
	}
	if startCalls.Load() != 1 {
		t.Fatalf("空闲时应开始修炼, start calls = %d", startCalls.Load())
	}
}

func TestThreeWorldRoutine_CompletedStops(t *testing.T) {
	var stopCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldOpen, uint8(protocol.ThreeWorldComplete), 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldPractice:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, humanWorldPracticePayload(0, 6)))
		case protocol.ActionIDHumanWorldStop:
			stopCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess}))
		}
	})
	defer sess.Close()

	if err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("three world: %v", err)
	}
	if stopCalls.Load() != 1 {
		t.Fatalf("完成时应结算, stop calls = %d", stopCalls.Load())
	}
}

func TestThreeWorldRoutine_WaitsUntilServerOpenTime(t *testing.T) {
	openAt := time.Now().Add(3 * 24 * time.Hour).Truncate(time.Second)
	var startCalls, infoCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			// 复刻线上 s0 状态: state=0 sub=4 values=[7 <开放时间戳> 0]
			w := protocol.NewWriter().WriteUint8(0).WriteUint8(uint8(protocol.ThreeWorldIdle))
			w.WriteInt32(int32(protocol.ThreeWorldWait)).
				WriteInt32(int32(openAt.Unix())).
				WriteInt32(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDHumanWorldPractice:
			infoCalls.Add(1)
		case protocol.ActionIDHumanWorldStart:
			startCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("等待期应返回 CooldownError, got %v", err)
	}
	if delta := cd.Until.Sub(openAt); delta < -time.Second || delta > time.Second {
		t.Fatalf("应唤醒于服务端开放时间 %v, got %v", openAt, cd.Until)
	}
	if startCalls.Load() != 0 || infoCalls.Load() != 0 {
		t.Fatalf("等待期不应请求 531 面板/开始, info=%d start=%d", infoCalls.Load(), startCalls.Load())
	}
}

func TestThreeWorldWaitUntil_RejectsPastOrFarFuture(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		st   protocol.ThreeWorldStatus
		ok   bool
	}{
		{name: "等待期未来时间", st: protocol.ThreeWorldStatus{V1: 7, V2: int32(now.Add(2 * time.Hour).Unix())}, ok: true},
		{name: "非等待状态", st: protocol.ThreeWorldStatus{V1: 4, V2: int32(now.Add(2 * time.Hour).Unix())}, ok: false},
		{name: "时间戳已过", st: protocol.ThreeWorldStatus{V1: 7, V2: int32(now.Add(-time.Hour).Unix())}, ok: false},
		{name: "时间戳过远", st: protocol.ThreeWorldStatus{V1: 7, V2: int32(now.Add(60 * 24 * time.Hour).Unix())}, ok: false},
		{name: "无时间戳", st: protocol.ThreeWorldStatus{V1: 7, V2: 0}, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ok := threeWorldWaitUntil(&tc.st, now)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
		})
	}
}

func TestThreeWorldRoutine_PracticeFailedNoStart(t *testing.T) {
	var startCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldClose, 0, 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldPractice:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldFailed, 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldStart:
			startCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if err != nil && !errors.As(err, &cd) {
		t.Fatalf("three world: %v", err)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("面板失败时不应开始修炼, start calls = %d", startCalls.Load())
	}
}

func TestThreeWorldRoutine_FunctionNotOpenSkipsAndCoolsDown(t *testing.T) {
	var statusCalls, practiceCalls atomic.Int32
	sess := newDailyMockSessionWithFunctions(t, nil, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			statusCalls.Add(1)
		case protocol.ActionIDHumanWorldPractice:
			practiceCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("三界功能(219)未开放应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour+59*time.Minute {
		t.Fatalf("cooldown = %v, want ~6h", d)
	}
	if statusCalls.Load() != 0 || practiceCalls.Load() != 0 {
		t.Fatalf("功能未开放时不应发送 529/531，status=%d practice=%d", statusCalls.Load(), practiceCalls.Load())
	}
}
