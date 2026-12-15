package minigame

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

func faxiangFoInfoPayload(level, exp int32, awards []int32, curAward, finish int32) []byte {
	w := protocol.NewWriter().WriteInt32(level).WriteInt32(exp)
	w.WriteUint16(uint16(len(awards)))
	for _, id := range awards {
		w.WriteInt32(id)
	}
	w.WriteInt32(curAward).WriteInt32(finish)
	return w.Bytes()
}

func faxiangMoInfoPayload(level, exp, next, stunt, supernatural, pattern int32) []byte {
	return protocol.NewWriter().
		WriteInt32(level).WriteInt32(exp).WriteInt32(next).
		WriteInt32(stunt).WriteInt32(supernatural).WriteInt32(pattern).
		Bytes()
}

func faxiangPrayPayload(ids ...int32) []byte {
	w := protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess)
	w.WriteUint16(uint16(len(ids)))
	for _, id := range ids {
		w.WriteInt32(id)
	}
	return w.Bytes()
}

func TestFaxiangRoutine_ClaimsPraysAndChallenges(t *testing.T) {
	var claimCalls, prayCalls, chooseCalls, challengeCalls atomic.Int32
	var chosenAward atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			// 已有一笔炼化完成待领取。
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, nil, 14, 1780000000)))
		case protocol.ActionIDFaxiangGainPrayAward:
			claimCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FaxiangSuccess}))
		case protocol.ActionIDFaxiangExtraPray:
			prayCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, faxiangPrayPayload(5, 15, 14)))
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			chooseCalls.Add(1)
			if len(pkt.Payload) >= 4 {
				chosenAward.Store(int32(pkt.Payload[0])<<24 | int32(pkt.Payload[1])<<16 |
					int32(pkt.Payload[2])<<8 | int32(pkt.Payload[3]))
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(1780000600).Bytes()))
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			challengeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(28).Bytes()))
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want cooldown (炼化已开始，等待领取)", err)
	}
	if claimCalls.Load() != 1 || prayCalls.Load() != 1 || chooseCalls.Load() != 1 || challengeCalls.Load() != 1 {
		t.Fatalf("calls claim=%d pray=%d choose=%d challenge=%d, want 1/1/1/1",
			claimCalls.Load(), prayCalls.Load(), chooseCalls.Load(), challengeCalls.Load())
	}
	// [5,15,14] 中 id 15 的单位道缘熟练度最高 (760/100)，应被选中。
	if got := chosenAward.Load(); got != 15 {
		t.Fatalf("chosen award = %d, want 15", got)
	}
}

func TestFaxiangRoutine_RefineNotFinishedSkipsPray(t *testing.T) {
	var prayCalls, chooseCalls, challengeCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, nil, 14, 1780000000)))
		case protocol.ActionIDFaxiangGainPrayAward:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FaxiangNotPrayAward}))
		case protocol.ActionIDFaxiangExtraPray:
			prayCalls.Add(1)
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			chooseCalls.Add(1)
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			challengeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(28).Bytes()))
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want cooldown", err)
	}
	if prayCalls.Load() != 0 || chooseCalls.Load() != 0 {
		t.Fatalf("炼化未完成时不应重新祈愿/炼化, pray=%d choose=%d", prayCalls.Load(), chooseCalls.Load())
	}
	// 守护魔兽与造物佛手相互独立，仍应尝试。
	if challengeCalls.Load() != 1 {
		t.Fatalf("challenge calls = %d, want 1", challengeCalls.Load())
	}
}

func TestFaxiangRoutine_ChooseNotEnoughDaoYuan(t *testing.T) {
	var chooseCalls, challengeCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, nil, 0, 0)))
		case protocol.ActionIDFaxiangExtraPray:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, faxiangPrayPayload(5, 15, 14)))
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			chooseCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FaxiangNotEnoughDaoYuan}))
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			challengeCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want cooldown", err)
	}
	if chooseCalls.Load() != 1 {
		t.Fatalf("choose calls = %d, want 1", chooseCalls.Load())
	}
	// 佛/魔相互独立：道缘不足只暂停炼化，守护魔兽仍应尝试。
	if challengeCalls.Load() != 1 {
		t.Fatalf("challenge calls = %d, want 1", challengeCalls.Load())
	}
}

func TestFaxiangRoutine_GainPackageFull(t *testing.T) {
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, nil, 14, 1780000000)))
		case protocol.ActionIDFaxiangGainPrayAward:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FaxiangPackageFull}))
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrBagFull) {
		t.Fatalf("err = %v, want ErrBagFull", err)
	}
}

// TestFaxiangRoutine_PraysBeforeChoose 对齐官方抓包顺序：即便 518/11 面板已带
// 历史候选，也必须先发 518/13 祈愿，再发 518/15 选择；否则服务端会静默丢弃。
func TestFaxiangRoutine_PraysBeforeChoose(t *testing.T) {
	var prayCalls, chooseCalls atomic.Int32
	var chosenAward atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			// 面板里带历史候选 [4,12]，仍应先祈愿刷新。
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, []int32{4, 12}, 0, 0)))
		case protocol.ActionIDFaxiangExtraPray:
			prayCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, faxiangPrayPayload(4, 12)))
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			chooseCalls.Add(1)
			if len(pkt.Payload) >= 4 {
				chosenAward.Store(int32(pkt.Payload[0])<<24 | int32(pkt.Payload[1])<<16 |
					int32(pkt.Payload[2])<<8 | int32(pkt.Payload[3]))
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(1780000600).Bytes()))
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangHasChallenge).Bytes()))
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want cooldown (炼化中)", err)
	}
	if prayCalls.Load() != 1 {
		t.Fatalf("选择前应先祈愿一次, pray=%d", prayCalls.Load())
	}
	if chooseCalls.Load() != 1 {
		t.Fatalf("祈愿后应选择一次, choose=%d", chooseCalls.Load())
	}
	// 4: 120/400=0.30，12: 152/2000=0.076 → 应选 4。
	if got := chosenAward.Load(); got != 4 {
		t.Fatalf("chosen award = %d, want 4", got)
	}
}

// TestFaxiangRoutine_PrefersFreshPrayAwards 验证祈愿返回的新候选优先于面板历史候选。
func TestFaxiangRoutine_PrefersFreshPrayAwards(t *testing.T) {
	var chosenAward atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, []int32{4, 12}, 0, 0)))
		case protocol.ActionIDFaxiangExtraPray:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, faxiangPrayPayload(5, 15, 14)))
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			if len(pkt.Payload) >= 4 {
				chosenAward.Store(int32(pkt.Payload[0])<<24 | int32(pkt.Payload[1])<<16 |
					int32(pkt.Payload[2])<<8 | int32(pkt.Payload[3]))
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(1780000600).Bytes()))
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangHasChallenge).Bytes()))
		}
	})
	defer sess.Close()

	if err := NewFaxiangRoutine().Execute(context.Background(), sess, nil); err == nil {
		t.Fatal("选择成功后应返回炼化冷却")
	}
	if got := chosenAward.Load(); got != 15 {
		t.Fatalf("应选择新祈愿中收益最高的 15, got %d", got)
	}
}

// TestFaxiangRoutine_FallsBackToPanelAwardsWhenPrayUnavailable 验证祈愿不可用
// （CAN_NOT_PRAY）但面板仍有候选时，仍尝试用面板候选选择。
func TestFaxiangRoutine_FallsBackToPanelAwardsWhenPrayUnavailable(t *testing.T) {
	var chooseCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDFaxiangExtraFoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, []int32{4}, 0, 0)))
		case protocol.ActionIDFaxiangExtraPray:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.FaxiangCanNotPray}))
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			chooseCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(1780000600).Bytes()))
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangHasChallenge).Bytes()))
		}
	})
	defer sess.Close()

	if err := NewFaxiangRoutine().Execute(context.Background(), sess, nil); err == nil {
		t.Fatal("选择成功后应返回炼化冷却")
	}
	if chooseCalls.Load() != 1 {
		t.Fatalf("祈愿不可用时应回退面板候选并选择一次, choose=%d", chooseCalls.Load())
	}
}

func TestPickFaxiangPrayAward(t *testing.T) {
	if got := pickFaxiangPrayAward([]int32{5, 15, 14}); got != 15 {
		t.Fatalf("pick = %d, want 15", got)
	}
	if got := pickFaxiangPrayAward([]int32{4, 12}); got != 4 {
		t.Fatalf("pick = %d, want 4", got)
	}
	// 含未知奖励时仍优先已知奖励，全部未知才按原始顺序兜底。
	if got := pickFaxiangPrayAward([]int32{99, 4}); got != 4 {
		t.Fatalf("pick = %d, want 4", got)
	}
	if got := pickFaxiangPrayAward([]int32{99, 98}); got != 99 {
		t.Fatalf("全部未知应兜底首个, pick = %d, want 99", got)
	}
	// 12/16 的 cost_dao_yuan 分别为 2000/5000，均超过自动炼化上限。
	if got := pickFaxiangPrayAward([]int32{12, 16}); got != 0 {
		t.Fatalf("超出道缘上限应返回 0, pick = %d", got)
	}
	if got := pickFaxiangPrayAward(nil); got != 0 {
		t.Fatalf("empty pick = %d, want 0", got)
	}
}

// TestRunFaxiangMo_PanelSilentDropBacksOff 验证守护魔兽面板被静默丢弃时
// 返回连续丢包退避，而不是 return nil 等到下一个 cron 时段。
func TestRunFaxiangMo_PanelSilentDropBacksOff(t *testing.T) {
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		// 守护魔兽面板静默丢弃：不回包。
	})
	defer sess.Close()

	call := func(pkt *protocol.Packet, act uint32, name string) *protocol.Packet {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		resp, _ := sess.Call(ctx, pkt, act)
		return resp
	}
	err := runFaxiangMo(context.Background(), sess, call)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("面板无回包应返回 CooldownError, got %v", err)
	}
	if got := scheduler.SilentDropCount(sess, "faxiang_mo"); got < 1 {
		t.Fatalf("应记录守护魔兽静默丢包，got %d", got)
	}
}

// TestRunFaxiangMo_ChallengeCDUsesNextFightTime 验证挑战返回冷却后重新查询面板，
// 并按 next_can_fight_time 精确唤醒。
func TestRunFaxiangMo_ChallengeCDUsesNextFightTime(t *testing.T) {
	next := int32(time.Now().Add(5 * time.Minute).Unix())
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, next, 0, 282, 97)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.FaxiangHasChallenge}))
		}
	})
	defer sess.Close()

	call := func(pkt *protocol.Packet, act uint32, name string) *protocol.Packet {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		resp, _ := sess.Call(ctx, pkt, act)
		return resp
	}
	err := runFaxiangMo(context.Background(), sess, call)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("挑战冷却应返回 CooldownError, got %v", err)
	}
	want := time.Unix(int64(next), 0).Add(time.Minute)
	if d := cd.Until.Sub(want); d > 5*time.Second || d < -5*time.Second {
		t.Fatalf("唤醒时间 = %s, want %s", cd.Until, want)
	}
}

func faxiangMainPanelPayload(open, typ, foOpen, moOpen int32) []byte {
	return protocol.NewWriter().
		WriteInt32(open).WriteInt32(typ).
		WriteInt32(foOpen).WriteInt32(moOpen).
		WriteInt32(0).WriteInt32(0).
		WriteUint16(0).
		WriteInt32(0).WriteInt32(0).
		Bytes()
}

func TestFaxiangRoutine_SkipsWhenPanelReportsClosed(t *testing.T) {
	var foCalls, moCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMainPanelPayload(0, 0, 0, 0)))
		case protocol.ActionIDFaxiangExtraFoInfo:
			foCalls.Add(1)
		case protocol.ActionIDFaxiangExtraMoInfo:
			moCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("未开放法相应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour || d > 7*time.Hour {
		t.Fatalf("未开放冷却应约 6 小时, got %v", d)
	}
	if foCalls.Load() != 0 || moCalls.Load() != 0 {
		t.Fatalf("未开放时不应请求 518/11 或 518/12, fo=%d mo=%d", foCalls.Load(), moCalls.Load())
	}
}

func TestFaxiangRoutine_OnlyQueriesOpenSide(t *testing.T) {
	var foCalls, moCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMainPanelPayload(1, 2, 0, 1)))
		case protocol.ActionIDFaxiangExtraFoInfo:
			foCalls.Add(1)
		case protocol.ActionIDFaxiangExtraMoInfo:
			moCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, int32(time.Now().Add(time.Hour).Unix()), 0, 0, 0)))
		}
	})
	defer sess.Close()

	err := NewFaxiangRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("魔侧冷却应返回 CooldownError, got %v", err)
	}
	if foCalls.Load() != 0 {
		t.Fatalf("佛侧未开放不应请求 518/11, got %d", foCalls.Load())
	}
	if moCalls.Load() != 1 {
		t.Fatalf("魔侧已开放应请求 518/12 一次, got %d", moCalls.Load())
	}
}

func TestFaxiangRoutine_CoinOnlyClaimsAndChallengesWithoutRefine(t *testing.T) {
	var claimCalls, prayCalls, chooseCalls, challengeCalls atomic.Int32
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDFaxiangGetPanelInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMainPanelPayload(1, 2, 1, 1)))
		case protocol.ActionIDFaxiangExtraFoInfo:
			// 已有一笔完成的炼化待领取；领取后无进行中炼化。
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangFoInfoPayload(3, 1604, nil, 14, 1780000000)))
		case protocol.ActionIDFaxiangGainPrayAward:
			claimCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FaxiangSuccess}))
		case protocol.ActionIDFaxiangExtraPray:
			prayCalls.Add(1)
		case protocol.ActionIDFaxiangExtraChoosePrayAward:
			chooseCalls.Add(1)
		case protocol.ActionIDFaxiangExtraMoInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				faxiangMoInfoPayload(1, 0, 0, 0, 0, 0)))
		case protocol.ActionIDFaxiangExtraMoChallenge:
			challengeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				protocol.NewWriter().WriteUint8(protocol.FaxiangSuccess).WriteInt32(28).Bytes()))
		}
	})
	defer sess.Close()

	if err := NewFaxiangRoutine(FaxiangConfig{CoinOnly: true}).Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if claimCalls.Load() != 1 {
		t.Fatalf("coin_only 仍应免费领取已完成炼化奖励, claimCalls=%d", claimCalls.Load())
	}
	if prayCalls.Load() != 0 || chooseCalls.Load() != 0 {
		t.Fatalf("coin_only 禁止消耗道缘开启新炼化, pray=%d choose=%d", prayCalls.Load(), chooseCalls.Load())
	}
	if challengeCalls.Load() != 1 {
		t.Fatalf("coin_only 仍应免费挑战守护魔兽, challengeCalls=%d", challengeCalls.Load())
	}
}
