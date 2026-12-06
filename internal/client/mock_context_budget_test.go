package client

import (
	"context"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// TestMockContextBudget_ModelsObservedServerBehavior 验证 Mock 预算模型
// 与线上探针一致：同模块重复安全；跨模块切换/96/0 会耗尽上下文。
func TestMockContextBudget_ModelsObservedServerBehavior(t *testing.T) {
	t.Run("same module never poisons", func(t *testing.T) {
		b := &MockContextBudget{MaxContextSwitches: 10, MaxControlCalls: 1}
		for i := 0; i < 30; i++ {
			if b.observe(protocol.MakeActionID(68, 1)) {
				t.Fatal("同模块重复请求不应被丢弃")
			}
		}
		if b.poisonedState() {
			t.Fatal("同模块重复不应耗尽上下文")
		}
	})

	t.Run("grouped traffic stays under budget", func(t *testing.T) {
		b := &MockContextBudget{MaxContextSwitches: 10, MaxControlCalls: 1}
		modules := []uint16{345, 68, 594, 665, 486, 850, 658, 701, 658, 534, 419, 314}
		for i := 0; i < 26; i++ {
			mod := modules[(i/5)%len(modules)]
			b.observe(protocol.MakeActionID(mod, 1))
		}
		if b.poisonedState() {
			t.Fatal("按模块分组 26 次请求不应耗尽上下文")
		}
	})

	t.Run("interleaved modules poison", func(t *testing.T) {
		b := &MockContextBudget{MaxContextSwitches: 10, MaxControlCalls: 1}
		modules := []uint16{345, 68, 594, 665, 486, 850, 658, 701, 658, 534, 419, 314}
		for i := 1; i <= 20; i++ {
			b.observe(protocol.MakeActionID(modules[i%len(modules)], 1))
		}
		if !b.poisonedState() {
			t.Fatal("跨模块轮换应耗尽上下文")
		}
	})

	t.Run("single 96/0 poisons business but not 0/6", func(t *testing.T) {
		b := &MockContextBudget{MaxContextSwitches: 100, MaxControlCalls: 1}
		b.observe(protocol.MakeActionID(345, 0))
		b.observe(protocol.ActionIDStcLoginGetInfo)
		if !b.poisonedState() {
			t.Fatal("单次 96/0 应耗尽上下文")
		}
		if b.observe(protocol.MakeActionID(853, 2)) != true {
			t.Fatal("上下文耗尽后业务请求应被静默丢弃")
		}
		if b.observe(protocol.ActionIDPlayerGetFunctions) {
			t.Fatal("Module 0 的 0/6 不应被丢弃")
		}
	})
}

// TestSession_MockContextBudgetExhaustion 验证在注入预算的 Mock 服务端上，
// 96/0 之后的业务请求会被静默丢弃，而 0/6 仍正常；这是线上行为的可回归模拟。
func TestSession_MockContextBudgetExhaustion(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	budget := &MockContextBudget{MaxContextSwitches: 100, MaxControlCalls: 1}
	go runMockGameServerWithBudget(serverConn, budget)
	t.Cleanup(func() { _ = serverConn.Close() })

	sess := NewRoleSession(SessionConfig{
		RoleID:            "role-mock-budget",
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

	call := func(pkt *protocol.Packet, timeout time.Duration) (*protocol.Packet, error) {
		c, ccancel := context.WithTimeout(ctx, timeout)
		defer ccancel()
		return sess.Call(c, pkt, pkt.ActionID)
	}

	// 0/6 正常。
	if _, err := call(protocol.BuildGetPlayerFunctionsPacket(0), 500*time.Millisecond); err != nil {
		t.Fatalf("0/6 应正常回包: %v", err)
	}
	// 发送一次 96/0（Mock 不处理其回包，但预算会记账并耗尽）。
	_, _ = call(protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil), 100*time.Millisecond)
	if !budget.poisonedState() {
		t.Fatal("96/0 后预算应被耗尽")
	}
	// 业务请求（Module 25）应被静默丢弃。
	if _, err := call(protocol.BuildPracticeGetStatusBarePacket(448), 150*time.Millisecond); err == nil {
		t.Fatal("上下文耗尽后业务请求应超时")
	}
	// 0/6 仍应正常。
	if _, err := call(protocol.BuildGetPlayerFunctionsPacket(0), 500*time.Millisecond); err != nil {
		t.Fatalf("上下文耗尽后 0/6 仍应正常: %v", err)
	}
}
