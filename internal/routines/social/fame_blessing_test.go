package social

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

func TestFameBlessingRoutine_InfoSilentDropCooldown(t *testing.T) {
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDWorshipMars}))
		case protocol.ActionIDIsGameFunctionEnd:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0}))
		}
		// 膜拜信息与剩余次数均模拟静默丢包。
	})
	defer sess.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	err := NewFameBlessingRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("膜拜信息无回包应返回 CooldownError, 实际: %v", err)
	}
}

func TestFameBlessingRoutine_DirectIncenseSuccessWithoutPrematureTownReset(t *testing.T) {
	var townCalls, incenseCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDWorshipMars}))
		case protocol.ActionIDIsGameFunctionEnd:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0}))
		case protocol.ActionIDWorshipMarsInfo:
			_ = protocol.WritePacket(conn, protocol.BuildWorshipMarsInfoResultPacket(protocol.WorshipMarsInfo{
				MarsLevel: 3, IncenseCount: 0, TotalCount: 1,
			}))
		case protocol.ActionIDWorshipMarsRemain:
			_ = protocol.WritePacket(conn, protocol.BuildWorshipMarsRemainResultPacket(1))
		case protocol.ActionIDTownEnter:
			townCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDWorshipMarsIncense:
			incenseCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildWorshipMarsIncenseResultPacket(protocol.WorshipMarsResultSuccess))
		}
	})
	defer sess.Close()

	if err := NewFameBlessingRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("直接上香应成功, got %v", err)
	}
	if incenseCalls.Load() != 1 {
		t.Fatalf("incenseCalls = %d, want 1", incenseCalls.Load())
	}
	if townCalls.Load() != 0 {
		t.Fatalf("正常上香前不应提前发送 ReturnToTown, townCalls = %d", townCalls.Load())
	}
}

func TestFameBlessingRoutine_IncenseDropProbesTownAndBacksOff(t *testing.T) {
	var townCalls, incenseCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDWorshipMars}))
		case protocol.ActionIDIsGameFunctionEnd:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0}))
		case protocol.ActionIDWorshipMarsInfo:
			_ = protocol.WritePacket(conn, protocol.BuildWorshipMarsInfoResultPacket(protocol.WorshipMarsInfo{
				MarsLevel: 3, IncenseCount: 0, TotalCount: 1,
			}))
		case protocol.ActionIDWorshipMarsRemain:
			_ = protocol.WritePacket(conn, protocol.BuildWorshipMarsRemainResultPacket(1))
		case protocol.ActionIDTownEnter:
			townCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDWorshipMarsIncense:
			incenseCalls.Add(1)
			// 模拟 41/1 静默丢包
		}
	})
	defer sess.Close()

	ctx := kit.WithTimeoutOverride(context.Background(), 60*time.Millisecond)
	err := NewFameBlessingRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("上香丢包应返回 CooldownError, got %v", err)
	}
	if townCalls.Load() != 1 {
		t.Fatalf("首次上香无回包后应探活复位城镇 1 次, got %d", townCalls.Load())
	}
	if incenseCalls.Load() != 2 {
		t.Fatalf("复位城镇后应单次重试上香（共 2 次）, got %d", incenseCalls.Load())
	}
	if d := time.Until(cd.Until); d < 25*time.Minute {
		t.Fatalf("应走 HandleSilentDropCtx 至少 30m 冷却, 实际 %v", d)
	}
}

func TestFameBlessingRoutine_FunctionEndedSkips(t *testing.T) {
	var marsCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDWorshipMars}))
		case protocol.ActionIDIsGameFunctionEnd:
			w := protocol.NewWriter()
			w.WriteUint16(1)
			w.WriteInt16(int16(protocol.FunctionIDWorshipMars))
			w.WriteUint8(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDWorshipMarsInfo, protocol.ActionIDWorshipMarsRemain, protocol.ActionIDWorshipMarsIncense:
			marsCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewFameBlessingRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("拜关公已终结应返回 CooldownError, got %v", err)
	}
	if got := marsCalls.Load(); got != 0 {
		t.Fatalf("拜关公已终结不应发送 41/x 请求, got %d", got)
	}
}
