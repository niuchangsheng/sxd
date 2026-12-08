package client

import (
	"context"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

func TestGovernor_QuarantinesRepeatedSilentDrops(t *testing.T) {
	g := newSessionGovernor()
	now := time.Now()
	for i := 0; i < routineSilentDropThreshold; i++ {
		quarantined, newly := g.noteSilentDrop("bad_routine", now.Add(time.Duration(i)*time.Second))
		wantQuarantined := i >= routineSilentDropThreshold-1
		wantNewly := i == routineSilentDropThreshold-1
		if quarantined != wantQuarantined || newly != wantNewly {
			t.Fatalf("第 %d 次丢包 = (quarantined=%v, newly=%v), want (%v, %v)",
				i+1, quarantined, newly, wantQuarantined, wantNewly)
		}
	}
	// 隔离期内仍在执行的例程继续超时：应报告仍被隔离，但不再重复告警。
	if quarantined, newly := g.noteSilentDrop("bad_routine", now.Add(time.Duration(routineSilentDropThreshold)*time.Second)); !quarantined || newly {
		t.Fatalf("隔离期内的再次丢包 = (quarantined=%v, newly=%v), want (true, false)", quarantined, newly)
	}
	if !g.isQuarantined("bad_routine", now) {
		t.Fatal("超过阈值后例程应被隔离")
	}
	if until := g.quarantinedUntil("bad_routine"); until.IsZero() {
		t.Fatal("隔离截止时间不应为零")
	}
	// 健康例程不受影响。
	if g.isQuarantined("good_routine", now) {
		t.Fatal("其它例程不应被连带隔离")
	}
	// 成功回包应清空丢包窗口。
	g.noteSuccess("bad_routine")
	if g.isQuarantined("bad_routine", now.Add(routineQuarantineDuration+10*time.Second)) {
		t.Fatal("隔离期结束后应恢复")
	}
}

func TestGovernor_ContextResetAndControlCallQuotas(t *testing.T) {
	g := newSessionGovernor()
	now := time.Now()
	for i := 0; i < routineContextResetLimit; i++ {
		if g.noteContextReset("heavy_routine", now) {
			t.Fatalf("第 %d 次重建不应超配额", i+1)
		}
	}
	if !g.noteContextReset("heavy_routine", now) {
		t.Fatal("超过重建配额应触发隔离")
	}

	// 业务例程控制面调用超限会隔离；cross_keepalive 只计数不隔离。
	for i := 0; i < routineControlCallLimit; i++ {
		if g.noteControlCall("cross_town_routine", now) {
			t.Fatalf("第 %d 次控制面调用不应超配额", i+1)
		}
	}
	if !g.noteControlCall("cross_town_routine", now) {
		t.Fatal("业务例程控制面调用超限应隔离")
	}
	for i := 0; i < routineControlCallLimit*3; i++ {
		if g.noteControlCall("cross_keepalive", now) {
			t.Fatal("cross_keepalive 是控制面本身，不应被隔离")
		}
	}
}

func TestContextLedger_TracksSwitchesAndControlCalls(t *testing.T) {
	var l contextLedger
	l.record("r1", protocol.MakeActionID(345, 0))
	l.record("r1", protocol.MakeActionID(345, 2)) // 同模块，不计切换
	l.record("r1", protocol.MakeActionID(68, 1))  // 切换 +1
	l.record("r1", protocol.MakeActionID(96, 0))  // 控制面 +1，并切换 +1
	l.record("r1", protocol.MakeActionID(0, 6))   // Module 0 不计切换
	l.record("r1", protocol.MakeActionID(68, 5))  // 从 96 切回业务 +1

	snap := l.snapshot()
	if snap.switches != 3 {
		t.Fatalf("context switches = %d, want 3", snap.switches)
	}
	if snap.controlCalls != 1 {
		t.Fatalf("control calls = %d, want 1", snap.controlCalls)
	}
	if len(snap.entries) != 6 {
		t.Fatalf("entries = %d, want 6", len(snap.entries))
	}
}

// TestSession_CallQuarantinesUnresponsiveRoutine 验证治理器在真实 Call 超时路径上
// 按例程归因并隔离，而不是让整条共享连接承担。
func TestSession_CallQuarantinesUnresponsiveRoutine(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() { _ = serverConn.Close() })

	sess := NewRoleSession(SessionConfig{
		RoleID:            "role-governor-call",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*RoleSession) error { return nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := sess.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(sess.Close)
	if err := sess.AwaitActive(ctx); err != nil {
		t.Fatalf("await active: %v", err)
	}

	// 服务端持续读取但不回包，模拟静默丢弃。
	go func() {
		for {
			if _, err := protocol.ReadPacket(serverConn); err != nil {
				return
			}
		}
	}()

	callCtx := WithRoutineID(context.Background(), "bad_routine")
	pkt := protocol.NewPacketWithAutoPrevAct(protocol.MakeActionID(999, 1), nil)
	for i := 0; i < routineSilentDropThreshold; i++ {
		c, ccancel := context.WithTimeout(callCtx, 30*time.Millisecond)
		_, err := sess.Call(c, pkt, pkt.ActionID)
		ccancel()
		if err == nil {
			t.Fatal("服务端不回包时 Call 不应成功")
		}
	}
	if !sess.IsRoutineQuarantined("bad_routine") {
		t.Fatal("连续静默丢包后例程应被隔离")
	}
	if sess.IsRoutineQuarantined("other_routine") {
		t.Fatal("其它例程不应被连带隔离")
	}
	health := sess.RoutineHealth()
	found := false
	for _, h := range health {
		if h.RoutineID == "bad_routine" && !h.QuarantinedUntil.IsZero() {
			found = true
		}
	}
	if !found {
		t.Fatalf("RoutineHealth 未包含被隔离例程: %+v", health)
	}
}

// TestRestoreCrossKeepalive_DoesNotQuarantineUnknown 回归验证：
// restoreCrossKeepalive 与未挂 routine 标签的 EnsureCrossSessionAlive 产生的
// 96/0 控制面调用应归属 cross_keepalive（豁免配额），不得累积到 unknown 导致误隔离。
func TestRestoreCrossKeepalive_DoesNotQuarantineUnknown(t *testing.T) {
	sess := NewRoleSession(SessionConfig{RoleID: "role-keepalive-quota"})
	for i := 0; i < routineControlCallLimit+5; i++ {
		sess.noteControlCall(WithRoutineID(context.Background(), "cross_keepalive"))
	}
	if sess.IsRoutineQuarantined("unknown") {
		t.Fatal("cross_keepalive 恢复调用不应导致 unknown 被隔离")
	}
	if sess.IsRoutineQuarantined("cross_keepalive") {
		t.Fatal("cross_keepalive 应豁免控制面配额隔离")
	}
}
