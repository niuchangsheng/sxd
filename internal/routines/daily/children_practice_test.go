package daily

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func fastChildrenPracticeTimers(t *testing.T) {
	t.Helper()
	oldPost := childrenPracticePostInfoDelay
	oldStep := childrenPracticeStepDelay
	oldSub := childrenPracticeSubTimeout
	childrenPracticePostInfoDelay = 0
	childrenPracticeStepDelay = 0
	childrenPracticeSubTimeout = 300 * time.Millisecond
	t.Cleanup(func() {
		childrenPracticePostInfoDelay = oldPost
		childrenPracticeStepDelay = oldStep
		childrenPracticeSubTimeout = oldSub
	})
}

func TestChildrenPracticeRoutine_RefinesFiveTimesZeroIngot(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var refineCalls atomic.Int32
	var remaining int8 = 5
	var growthGold int32 = 1000
	var level int32 = 10

	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDChildrenInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPanelResultPacketWithEntries(
				protocol.ChildrenResultSuccess,
				growthGold,
				[]protocol.ChildInfo{
					{
						PlayerChildID: 1812,
						PlayerID:      106732,
						GrowthStep:    protocol.ChildrenGrowthStepQingNian,
						Nickname:      "团团",
					},
				},
			))
		case protocol.ActionIDChildrenPracticePropertyInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPracticePropertyInfoResultPacket(
				protocol.ChildrenPracticePropertyInfo{
					Level:                level,
					Exp:                  50,
					RefiningTheBodyTimes: remaining,
					ChainSoulTimes:       10,
					GrowthGold:           growthGold,
				},
			))
		case protocol.ActionIDChildrenPracticePropertyRefining:
			// 严格断言 type == 0 (炼体)，绝不允许 type == 1 (炼魂/元宝)
			if len(pkt.Payload) < 5 || pkt.Payload[0] != 0 {
				t.Errorf("refine type MUST be 0 (body), got payload=%x", pkt.Payload)
			}
			childID := int32(binary.BigEndian.Uint32(pkt.Payload[1:5]))
			if childID != 1812 {
				t.Errorf("unexpected childID=%d", childID)
			}
			refineCalls.Add(1)
			remaining--
			growthGold -= protocol.ChildrenPracticeBodyRefineCost
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPracticeRefiningResultPacket(
				protocol.ChildrenPracticeRefiningResult{
					Result:               protocol.ChildrenPracticePropertyResultSuccess,
					Level:                level,
					Exp:                  50 + int32(5-remaining)*20,
					RefiningTheBodyTimes: remaining,
					GrowthGold:           growthGold,
					ExpGet:               20,
				},
			))
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.PlayerID = 106732 })

	err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if got := refineCalls.Load(); got != 5 {
		t.Fatalf("refine calls = %d, want 5", got)
	}
}

func TestChildrenPracticeRoutine_SkipsSpouseChildWithoutCalling343(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var mod343Calls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDChildrenInfo:
			// 还原线上 s0-tongchen (player_id=234797) 场景：孩子 1812 归属配偶 106732
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPanelResultPacketWithEntries(
				protocol.ChildrenResultSuccess,
				0,
				[]protocol.ChildInfo{
					{
						PlayerChildID: 1812,
						PlayerID:      106732,
						GrowthStep:    protocol.ChildrenGrowthStepQingNian,
						Nickname:      "团团",
					},
				},
			))
		case protocol.ActionIDChildrenPracticePropertyInfo,
			protocol.ActionIDChildrenPracticePropertyRefining:
			mod343Calls.Add(1)
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.PlayerID = 234797 })

	err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if got := mod343Calls.Load(); got != 0 {
		t.Fatalf("expected 0 calls to Module 343 for spouse child, got %d", got)
	}
}

func TestChildrenPracticeRoutine_SkipsNonQingNianChild(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var mod343Calls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDChildrenInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPanelResultPacketWithEntries(
				protocol.ChildrenResultSuccess,
				500,
				[]protocol.ChildInfo{
					{
						PlayerChildID: 2001,
						PlayerID:      234797,
						GrowthStep:    protocol.ChildrenGrowthStepShaoNian,
						Nickname:      "小宝",
					},
				},
			))
		case protocol.ActionIDChildrenPracticePropertyInfo,
			protocol.ActionIDChildrenPracticePropertyRefining:
			mod343Calls.Add(1)
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.PlayerID = 234797 })

	err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if got := mod343Calls.Load(); got != 0 {
		t.Fatalf("expected 0 calls to Module 343 for non-QingNian child, got %d", got)
	}
}

func TestChildrenPracticeRoutine_LackGrowthGoldCooldown(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var refineCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDChildrenInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPanelResultPacketWithEntries(
				protocol.ChildrenResultSuccess,
				50,
				[]protocol.ChildInfo{
					{PlayerChildID: 1812, PlayerID: 106732, GrowthStep: protocol.ChildrenGrowthStepQingNian},
				},
			))
		case protocol.ActionIDChildrenPracticePropertyInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPracticePropertyInfoResultPacket(
				protocol.ChildrenPracticePropertyInfo{
					Level:                10,
					RefiningTheBodyTimes: 5,
					GrowthGold:           50,
				},
			))
		case protocol.ActionIDChildrenPracticePropertyRefining:
			refineCalls.Add(1)
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.PlayerID = 106732 })

	err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want CooldownError", err)
	}
	if got := refineCalls.Load(); got != 0 {
		t.Fatalf("expected 0 refine calls when growth_gold < 100, got %d", got)
	}
}

func TestChildrenPracticeRoutine_StopsOnNoChengSheng(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var refineCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDChildrenInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPanelResultPacketWithEntries(
				protocol.ChildrenResultSuccess,
				500,
				[]protocol.ChildInfo{
					{PlayerChildID: 1812, PlayerID: 106732, GrowthStep: protocol.ChildrenGrowthStepQingNian},
				},
			))
		case protocol.ActionIDChildrenPracticePropertyInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPracticePropertyInfoResultPacket(
				protocol.ChildrenPracticePropertyInfo{
					Level:                1,
					RefiningTheBodyTimes: 5,
					GrowthGold:           500,
				},
			))
		case protocol.ActionIDChildrenPracticePropertyRefining:
			refineCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDChildrenPracticePropertyRefining,
				[]byte{protocol.ChildrenPracticePropertyResultNoChengSheng},
			))
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.PlayerID = 106732 })

	err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want CooldownError", err)
	}
	if got := refineCalls.Load(); got != 1 {
		t.Fatalf("refine calls = %d, want 1", got)
	}
}

func TestChildrenPracticeRoutine_FunctionNotOpenSkips(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var infoCalls atomic.Int32
	sess := newDailyMockSessionWithFunctions(t, []int32{protocol.FunctionIDFaction}, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDChildrenInfo {
			infoCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if got := infoCalls.Load(); got != 0 {
		t.Fatalf("expected 0 calls when function not open, got %d", got)
	}
}

func TestChildrenPracticeRoutine_CapsAtFiveWhenServerReportsMore(t *testing.T) {
	fastChildrenPracticeTimers(t)

	var refineCalls atomic.Int32
	var remaining int8 = 8
	var growthGold int32 = 2000

	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDChildrenInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPanelResultPacketWithEntries(
				protocol.ChildrenResultSuccess,
				growthGold,
				[]protocol.ChildInfo{
					{PlayerChildID: 1812, PlayerID: 106732, GrowthStep: protocol.ChildrenGrowthStepQingNian},
				},
			))
		case protocol.ActionIDChildrenPracticePropertyInfo:
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPracticePropertyInfoResultPacket(
				protocol.ChildrenPracticePropertyInfo{
					Level:                10,
					RefiningTheBodyTimes: remaining,
					GrowthGold:           growthGold,
				},
			))
		case protocol.ActionIDChildrenPracticePropertyRefining:
			refineCalls.Add(1)
			remaining--
			growthGold -= 100
			_ = protocol.WritePacket(conn, protocol.BuildChildrenPracticeRefiningResultPacket(
				protocol.ChildrenPracticeRefiningResult{
					Result:               protocol.ChildrenPracticePropertyResultSuccess,
					Level:                10,
					RefiningTheBodyTimes: remaining,
					GrowthGold:           growthGold,
					ExpGet:               20,
				},
			))
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.PlayerID = 106732 })

	if err := NewChildrenPracticeRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if got := refineCalls.Load(); got != 5 {
		t.Fatalf("refine calls = %d, want 5 (hard capped at daily 5)", got)
	}
}
