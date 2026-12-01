package pvp

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func ladderTaskPanelPayload(taskID int32) []byte {
	w := protocol.NewWriter().WriteUint8(protocol.WorldPkRewardSuccess)
	w.WriteUint16(1).WriteInt32(taskID).WriteInt32(1).WriteInt32(0)
	w.WriteUint16(0)
	w.WriteUint16(0)
	w.WriteInt32(0).WriteInt32(0).WriteInt32(0).WriteInt32(0)
	w.WriteUint16(0)
	return w.Bytes()
}

func shortenWorldPkWaits(t *testing.T) {
	t.Helper()
	oldBattle, oldCD, oldMax := worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins
	worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins = 0, 0, 1
	t.Cleanup(func() {
		worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins = oldBattle, oldCD, oldMax
	})
}

func TestCrossServerLadderRoutine_ClaimsRewards(t *testing.T) {
	shortenWorldPkWaits(t)
	orig := openLadderRewardSession
	openLadderRewardSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	}
	defer func() { openLadderRewardSession = orig }()

	var awardCalls atomic.Int32
	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDWorldPkStatus:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkStatusResultPacket(protocol.WorldPkStatusOn))
		case protocol.ActionIDWorldPkJoin:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkJoinResultPacket(protocol.WorldPkResultSuccess))
		case protocol.ActionIDWorldPkSetAutoMatch:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkReceiveSpecial:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkOpenTaskPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, ladderTaskPanelPayload(7)))
		case protocol.ActionIDWorldPkTaskAward:
			awardCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkAwardPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		}
	})
	defer sess.Close()

	if err := NewCrossServerLadderRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("ladder: %v", err)
	}
	if got := awardCalls.Load(); got != 1 {
		t.Fatalf("仅应领取 1 个已完成任务, task award calls = %d", got)
	}
}

func TestCrossServerLadderRoutine_PackFull(t *testing.T) {
	shortenWorldPkWaits(t)
	orig := openLadderRewardSession
	openLadderRewardSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	}
	defer func() { openLadderRewardSession = orig }()

	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDWorldPkStatus:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkStatusResultPacket(protocol.WorldPkStatusOn))
		case protocol.ActionIDWorldPkJoin:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkJoinResultPacket(protocol.WorldPkResultSuccess))
		case protocol.ActionIDWorldPkSetAutoMatch:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkOpenTaskPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, ladderTaskPanelPayload(7)))
		case protocol.ActionIDWorldPkTaskAward:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkReceiveSpecial:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardPackFull}))
		}
	})
	defer sess.Close()

	err := NewCrossServerLadderRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrBagFull) {
		t.Fatalf("err = %v, want ErrBagFull", err)
	}
}

func TestCrossServerLadderRoutine_OffSkipsRewards(t *testing.T) {
	shortenWorldPkWaits(t)
	var claimCalls atomic.Int32
	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDWorldPkStatus:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkStatusResultPacket(protocol.WorldPkStatusOff))
		case protocol.ActionIDWorldPkReceiveSpecial, protocol.ActionIDWorldPkOpenTaskPanel:
			claimCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewCrossServerLadderRoutine().Execute(context.Background(), sess, nil)
	var cdErr *scheduler.CooldownError
	if !errors.As(err, &cdErr) {
		t.Fatalf("OFF 时应返回 CooldownError, 实际: %v", err)
	}
	if claimCalls.Load() != 0 {
		t.Fatalf("OFF 时不应领取奖励, calls = %d", claimCalls.Load())
	}
}

// TestCrossServerLadderRoutine_IdleJoinsStopEarly 验证匹配持续返回 SUCCESS 但不再产生
// 战报（跳过战斗次数用尽）时，例程不会空转到 20 分钟预算，而是 3 次无战报后等待下次开放。
func TestCrossServerLadderRoutine_IdleJoinsStopEarly(t *testing.T) {
	oldBattle, oldCD, oldMax, oldNow := worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins, worldPkNow
	worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins = 0, 0, 0
	// 固定在窗口开启 1 小时后（超出宽限），确保空闲计数逻辑生效且不随时钟漂移。
	worldPkNow = func() time.Time { return time.Date(2026, 11, 14, 13, 0, 0, 0, time.Local) }
	t.Cleanup(func() {
		worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins, worldPkNow = oldBattle, oldCD, oldMax, oldNow
	})
	orig := openLadderRewardSession
	openLadderRewardSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	}
	defer func() { openLadderRewardSession = orig }()

	var joinCalls atomic.Int32
	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDWorldPkStatus:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkStatusResultPacket(protocol.WorldPkStatusOn))
		case protocol.ActionIDWorldPkJoin:
			joinCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkJoinResultPacket(protocol.WorldPkResultSuccess))
		case protocol.ActionIDWorldPkSetAutoMatch, protocol.ActionIDWorldPkSetSkipWar:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkOpenTaskPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, ladderTaskPanelPayload(7)))
		case protocol.ActionIDWorldPkTaskAward, protocol.ActionIDWorldPkReceiveSpecial,
			protocol.ActionIDWorldPkAwardPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		}
	})
	defer sess.Close()

	err := NewCrossServerLadderRoutine().Execute(context.Background(), sess, nil)
	var cdErr *scheduler.CooldownError
	if !errors.As(err, &cdErr) {
		t.Fatalf("无战报空转时应返回 CooldownError, got %v", err)
	}
	if got := joinCalls.Load(); got != int32(worldPkIdleJoinsLimit) {
		t.Fatalf("应在 %d 次无战报匹配后停止, join calls = %d", worldPkIdleJoinsLimit, got)
	}
}

func TestNextWorldPkOpenAt(t *testing.T) {
	loc := time.Local
	before := time.Date(2026, 11, 14, 11, 30, 0, 0, loc)
	if got, want := nextWorldPkOpenAt(before), time.Date(2026, 11, 14, 12, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("开放前应唤醒当天 12:00, got %v want %v", got, want)
	}
	after := time.Date(2026, 11, 14, 22, 30, 0, 0, loc)
	if got, want := nextWorldPkOpenAt(after), time.Date(2026, 11, 15, 12, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("关闭后应唤醒次日 12:00, got %v want %v", got, want)
	}
	atOpen := time.Date(2026, 11, 14, 12, 0, 0, 0, loc)
	if got, want := nextWorldPkOpenAt(atOpen), time.Date(2026, 11, 14, 20, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("整点 12:00 应指向当晚 20:00, got %v want %v", got, want)
	}
	midevening := time.Date(2026, 11, 14, 21, 0, 0, 0, loc)
	if got, want := nextWorldPkOpenAt(midevening), time.Date(2026, 11, 15, 12, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("20:00 窗口后应指向次日 12:00, got %v want %v", got, want)
	}
	// 13:30（12 点窗口结束后）应等待当晚 20:00，而不是次日。
	middayClosed := time.Date(2026, 11, 14, 13, 30, 0, 0, loc)
	if got, want := nextWorldPkOpenAt(middayClosed), time.Date(2026, 11, 14, 20, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("午后应指向当晚 20:00, got %v want %v", got, want)
	}
}

// TestCrossServerLadderRoutine_WindowGraceIgnoresIdleJoins 验证窗口刚开启的
// 5 分钟宽限内，连续 SUCCESS 但无战报不会误判「次数用尽」而退出；
// 2026-12-01 12:00 实测开窗 9 秒开始 join，30 秒内 3 次空闲就跳过了整个窗口。
func TestCrossServerLadderRoutine_WindowGraceIgnoresIdleJoins(t *testing.T) {
	oldBattle, oldCD, oldMax, oldNow := worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins, worldPkNow
	worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins = 0, 0, 5
	worldPkNow = func() time.Time { return time.Date(2026, 11, 14, 12, 3, 0, 0, time.Local) }
	t.Cleanup(func() {
		worldPkBattleWait, worldPkCDWait, worldPkTestMaxJoins, worldPkNow = oldBattle, oldCD, oldMax, oldNow
	})
	orig := openLadderRewardSession
	openLadderRewardSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	}
	defer func() { openLadderRewardSession = orig }()

	var joinCalls atomic.Int32
	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDWorldPkStatus:
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkStatusResultPacket(protocol.WorldPkStatusOn))
		case protocol.ActionIDWorldPkJoin:
			joinCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildWorldPkJoinResultPacket(protocol.WorldPkResultSuccess))
		case protocol.ActionIDWorldPkSetAutoMatch, protocol.ActionIDWorldPkSetSkipWar:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		case protocol.ActionIDWorldPkOpenTaskPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, ladderTaskPanelPayload(7)))
		case protocol.ActionIDWorldPkTaskAward, protocol.ActionIDWorldPkReceiveSpecial,
			protocol.ActionIDWorldPkAwardPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.WorldPkRewardSuccess}))
		}
	})
	defer sess.Close()

	err := NewCrossServerLadderRoutine().Execute(context.Background(), sess, nil)
	var cdErr *scheduler.CooldownError
	if errors.As(err, &cdErr) {
		t.Fatalf("窗口宽限期内不应判定次数用尽, got %v", err)
	}
	if got := joinCalls.Load(); got != int32(worldPkTestMaxJoins) {
		t.Fatalf("宽限期内应继续匹配至测试上限, join calls = %d", got)
	}
}
