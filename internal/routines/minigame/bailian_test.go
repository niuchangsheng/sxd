package minigame

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func buildBaiLianInfoPayload(two bool, res uint8, level int8, firstAward, status, oneKey uint8, completedCount int32, decPct, histMax int16) []byte {
	w := protocol.NewWriter()
	if two {
		w.WriteUint8(res)
	}
	w.WriteInt8(level)
	w.WriteUint8(firstAward)
	w.WriteUint8(status)
	w.WriteUint8(oneKey)
	w.WriteInt32(completedCount)
	w.WriteInt16(decPct)
	w.WriteInt16(histMax)
	return w.Bytes()
}

func TestBaiLianRoutine_OneKeySweepAndSkipCompleted(t *testing.T) {
	var oneKeyCalls, twoKeyCalls, oneFightCalls, twoFightCalls atomic.Int32
	var oneSwept atomic.Bool
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDBaiLianOneInfo:
			if !oneSwept.Load() {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
					buildBaiLianInfoPayload(false, 0, 1, protocol.BaiLianOneHasGet, protocol.BaiLianOneUncompleted, protocol.BaiLianOneActivate, 965, 500, 100)))
			} else {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
					buildBaiLianInfoPayload(false, 0, 100, protocol.BaiLianOneHasGet, protocol.BaiLianOneCompleted, protocol.BaiLianOneNonActivate, 965, 500, 100)))
			}
		case protocol.ActionIDBaiLianOneKey:
			oneKeyCalls.Add(1)
			oneSwept.Store(true)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneSuccess}))
		case protocol.ActionIDBaiLianOneFight:
			oneFightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneFailed}))
		case protocol.ActionIDBaiLianTwoInfo:
			// 百炼乾坤二本周已 100/100 通关，不应再发扫荡或挑战包。
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				buildBaiLianInfoPayload(true, protocol.BaiLianTwoSuccess, 100, protocol.BaiLianTwoHasGet, protocol.BaiLianTwoCompleted, protocol.BaiLianTwoNonActive, 896, 500, 100)))
		case protocol.ActionIDBaiLianTwoKey:
			twoKeyCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianTwoFailed}))
		case protocol.ActionIDBaiLianTwoFight:
			twoFightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianTwoFailed}))
		}
	})
	defer sess.Close()

	if err := NewBaiLianRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("bailian: %v", err)
	}
	if oneKeyCalls.Load() != 1 {
		t.Fatalf("百炼乾坤一已激活一键扫荡应扫荡 1 次, got %d", oneKeyCalls.Load())
	}
	if oneFightCalls.Load() != 0 {
		t.Fatalf("扫荡至 100 层全通后不应再发挑战, got %d", oneFightCalls.Load())
	}
	if twoKeyCalls.Load() != 0 || twoFightCalls.Load() != 0 {
		t.Fatalf("百炼乾坤二已全通不应再发扫荡/挑战, got key=%d fight=%d", twoKeyCalls.Load(), twoFightCalls.Load())
	}
}

func TestBaiLianRoutine_SequentialChallengeWhenOneKeyUnavailable(t *testing.T) {
	var oneKeyCalls, oneFightCalls, twoKeyCalls, twoFightCalls atomic.Int32
	var curLevel atomic.Int32
	curLevel.Store(1)
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDBaiLianOneInfo:
			lv := int8(curLevel.Load())
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				buildBaiLianInfoPayload(false, 0, lv, protocol.BaiLianOneUnGet, protocol.BaiLianOneUncompleted, protocol.BaiLianOneNonActivate, 8796, 500, int16(lv-1))))
		case protocol.ActionIDBaiLianOneKey:
			oneKeyCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneFailed}))
		case protocol.ActionIDBaiLianOneFight:
			n := oneFightCalls.Add(1)
			if n <= 2 {
				curLevel.Add(1)
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneWin}))
			} else {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneLose}))
			}
		case protocol.ActionIDBaiLianTwoInfo:
			// 新号百炼乾坤二未开放。
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				buildBaiLianInfoPayload(true, protocol.BaiLianTwoFuncUnopen, 0, 0, 0, 0, 0, 0, 0)))
		case protocol.ActionIDBaiLianTwoKey:
			twoKeyCalls.Add(1)
		case protocol.ActionIDBaiLianTwoFight:
			twoFightCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewBaiLianRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("bailian: %v", err)
	}
	if oneKeyCalls.Load() != 0 {
		t.Fatalf("一键扫荡未激活时不应调用 one_key_challenge, got %d", oneKeyCalls.Load())
	}
	if oneFightCalls.Load() != 3 {
		t.Fatalf("应连续挑战 2 胜 + 第 3 层战败停止, got %d", oneFightCalls.Load())
	}
	if curLevel.Load() != 3 {
		t.Fatalf("应推进至第 3 层, got %d", curLevel.Load())
	}
	if twoKeyCalls.Load() != 0 || twoFightCalls.Load() != 0 {
		t.Fatalf("百炼乾坤二未开放不应发起扫荡或挑战, got key=%d fight=%d", twoKeyCalls.Load(), twoFightCalls.Load())
	}
}

func TestBaiLianRoutine_PartialOneKeyThenChallengeFurther(t *testing.T) {
	var oneKeyCalls, oneFightCalls atomic.Int32
	var curLevel atomic.Int32
	curLevel.Store(1)
	var swept atomic.Bool
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDBaiLianOneInfo:
			oneKey := protocol.BaiLianOneActivate
			if swept.Load() {
				oneKey = protocol.BaiLianOneNonActivate
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				buildBaiLianInfoPayload(false, 0, int8(curLevel.Load()), protocol.BaiLianOneUnGet, protocol.BaiLianOneUncompleted, oneKey, 500, 500, 40)))
		case protocol.ActionIDBaiLianOneKey:
			oneKeyCalls.Add(1)
			swept.Store(true)
			curLevel.Store(41)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneSuccess}))
		case protocol.ActionIDBaiLianOneFight:
			n := oneFightCalls.Add(1)
			if n == 1 {
				curLevel.Add(1)
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneWin}))
			} else {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.BaiLianOneLose}))
			}
		case protocol.ActionIDBaiLianTwoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				buildBaiLianInfoPayload(true, protocol.BaiLianTwoFuncUnopen, 0, 0, 0, 0, 0, 0, 0)))
		}
	})
	defer sess.Close()

	if err := NewBaiLianRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("bailian: %v", err)
	}
	if oneKeyCalls.Load() != 1 {
		t.Fatalf("应先一键扫荡 1 次, got %d", oneKeyCalls.Load())
	}
	if oneFightCalls.Load() != 2 {
		t.Fatalf("扫荡到 41 层后应继续挑战 41(胜)+42(败), got %d", oneFightCalls.Load())
	}
	if curLevel.Load() != 42 {
		t.Fatalf("最终应停在第 42 层, got %d", curLevel.Load())
	}
}
