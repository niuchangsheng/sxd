package client

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// newPipeSession 构造一个已完成认证、不会自动心跳的测试会话。
func newPipeSession(t *testing.T, roleID string) (*RoleSession, net.Conn) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	sess := NewRoleSession(SessionConfig{
		RoleID:            roleID,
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
	if err := sess.AwaitActive(ctx); err != nil {
		t.Fatalf("await active: %v", err)
	}
	t.Cleanup(func() {
		_ = serverConn.Close()
		sess.Close()
	})
	return sess, serverConn
}

func waitState(t *testing.T, sess *RoleSession, want SessionState) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for sess.State() != want && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if sess.State() != want {
		t.Fatalf("state = %s, want %s", sess.State(), want)
	}
}

// TestNewRoleSessionHasNoFabricatedAssets 验证会话在握手步 4 完成前不会暴露
// 伪造的资产快照（旧实现默认 Level=300/巨额铜钱，会误导业务判断）。
func TestNewRoleSessionHasNoFabricatedAssets(t *testing.T) {
	s := NewRoleSession(SessionConfig{RoleID: "zero-assets", ServerAddr: "mock"})
	ps := s.GetPlayerState()
	if ps.Level != 0 || ps.Stamina != 0 || ps.MaxStamina != 0 ||
		ps.Coins != 0 || ps.Ingots != 0 || ps.BagCapacity != 0 {
		t.Fatalf("未同步资产应为零值, got level=%d stamina=%d max=%d coins=%d ingots=%d bag=%d",
			ps.Level, ps.Stamina, ps.MaxStamina, ps.Coins, ps.Ingots, ps.BagCapacity)
	}
	if s.PlayerStateSynced() {
		t.Fatal("未握手时 PlayerStateSynced 应为 false")
	}
}

// TestClose_AfterNaturalClosedStillRunsCleanup 验证状态机已自行进入 Closed 后，
// Close 仍会执行 onAfterClose 且恰好一次。跨服城镇子会话依赖该钩子恢复父会话
// 的常驻跨服保活；跳过它会让 crossTownActive 永久为 true。
func TestClose_AfterNaturalClosedStillRunsCleanup(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()

	sess := NewRoleSession(SessionConfig{
		RoleID:            "natural-closed-cleanup",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*RoleSession) error { return nil },
	})
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sess.Start(parent); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := sess.AwaitActive(parent); err != nil {
		t.Fatalf("await active: %v", err)
	}

	var afterCalls, beforeCalls atomic.Int32
	sess.onAfterClose = func() { afterCalls.Add(1) }
	sess.onBeforeClose = func() { beforeCalls.Add(1) }

	// 模拟子会话生命周期 ctx 被取消（例如调用方超时），状态机自行 Closed。
	cancel()
	waitState(t, sess, StateClosed)

	// 自然终止后外部仍会调用 Close（例程 defer cross.Close()）。
	sess.Close()
	sess.Close() // 幂等

	if got := afterCalls.Load(); got != 1 {
		t.Fatalf("onAfterClose calls = %d, want 1", got)
	}
	if got := beforeCalls.Load(); got != 0 {
		t.Fatalf("连接已关闭时不应再发送 leave_town，onBeforeClose calls = %d", got)
	}
}

// TestPacketHandlerPanicIsolated 验证单个回包回调 panic 不会终止进程，
// 同 ActionID 的其它回调以及后续回包仍能继续处理。
func TestPacketHandlerPanicIsolated(t *testing.T) {
	sess, serverConn := newPipeSession(t, "handler-panic")
	const act = uint32(0x03E70001) // 未使用的业务动作号

	var survived atomic.Int32
	sess.RegisterHandler(act, func(*protocol.Packet) { panic("boom") })
	sess.RegisterHandler(act, func(*protocol.Packet) { survived.Add(1) })

	for i := 0; i < 2; i++ {
		if err := protocol.WritePacket(serverConn, protocol.NewPacket(act, []byte{1})); err != nil {
			t.Fatalf("write packet %d: %v", i, err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for survived.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := survived.Load(); got != 2 {
		t.Fatalf("panic 后后续 handler 调用次数 = %d, want 2", got)
	}
	if got := sess.State(); got != StateActive {
		t.Fatalf("handler panic 后会话状态 = %s, want Active", got)
	}
}

// TestCloseFromPacketHandlerDoesNotDeadlock 验证在读循环回调内调用 Close 不会
// 因等待读循环自身退出而死锁。
func TestCloseFromPacketHandlerDoesNotDeadlock(t *testing.T) {
	sess, serverConn := newPipeSession(t, "close-from-handler")
	const act = uint32(0x03E70002)

	closed := make(chan struct{})
	sess.RegisterHandler(act, func(*protocol.Packet) {
		sess.Close()
		close(closed)
	})

	if err := protocol.WritePacket(serverConn, protocol.NewPacket(act, []byte{1})); err != nil {
		t.Fatalf("write packet: %v", err)
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("在读循环回调内调用 Close 发生死锁")
	}
}

// TestEnsureCrossSessionAliveDoesNotHoldLockDuringIO 验证建立常驻跨服辅助连接时
// 不再持 crossMu 做网络 I/O：建连期间的 HasCrossSession/并发保活调用必须立即返回。
func TestEnsureCrossSessionAliveDoesNotHoldLockDuringIO(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()

	sess := NewRoleSession(SessionConfig{
		RoleID: "cross-io-lock",
		// 非 mock 地址让 FetchCrossServerCredentials 使用 8s 生产超时，
		// 便于观察建连期间的锁竞争（该请求不会收到回包）。
		ServerAddr:        "127.0.0.1:1",
		HeartbeatInterval: time.Hour,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*RoleSession) error { return nil },
	})
	parent, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()
	if err := sess.Start(parent); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := sess.AwaitActive(parent); err != nil {
		t.Fatalf("await active: %v", err)
	}
	defer sess.Close()

	reqSeen := make(chan struct{}, 1)
	go func() {
		if _, err := protocol.ReadPacket(serverConn); err == nil {
			reqSeen <- struct{}{}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- sess.EnsureCrossSessionAlive(ctx) }()

	select {
	case <-reqSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("未观察到 96/0 凭据申请请求")
	}

	// 建连被 96/0 无回包卡住时，状态查询不能跟着卡 8 秒。
	start := time.Now()
	_ = sess.HasCrossSession()
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("HasCrossSession 被网络 I/O 阻塞 %v", elapsed)
	}

	// 并发保活调用看到 crossBuilding 后应立即返回，而不是排队等第一次建连。
	start = time.Now()
	if err := sess.EnsureCrossSessionAlive(context.Background()); err != nil {
		t.Fatalf("并发 EnsureCrossSessionAlive 返回错误: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("并发 EnsureCrossSessionAlive 被阻塞 %v", elapsed)
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("取消后 EnsureCrossSessionAlive 未返回")
	}
}

// TestRecordSentUnstampedKeepsBusinessAnchor 验证无尾链语义的发送只推进 lastSent。
func TestRecordSentUnstampedKeepsBusinessAnchor(t *testing.T) {
	chain := NewPrevActChain(protocol.ActionHeartbeat)
	chain.RecordSent(0x00040000)
	chain.RecordSentUnstamped(0x00040001)
	if got := chain.LastBusiness(); got != 0x00040000 {
		t.Fatalf("lastBusiness = 0x%08X, want 0x00040000", got)
	}
	if got := chain.LastSent(); got != 0x00040001 {
		t.Fatalf("lastSent = 0x%08X, want 0x00040001", got)
	}
}

// TestCtxMutexLockRespectsContext 验证可取消互斥锁不会让短超时调用方排队到 60s。
func TestCtxMutexLockRespectsContext(t *testing.T) {
	m := newCtxMutex()
	if err := m.Lock(context.Background()); err != nil {
		t.Fatalf("first lock: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := m.Lock(ctx)
	if err == nil {
		m.Unlock()
		t.Fatal("持锁期间第二次 Lock 不应成功")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Lock 未按 ctx 及时返回，耗时 %v", elapsed)
	}

	m.Unlock()
	if err := m.Lock(context.Background()); err != nil {
		t.Fatalf("unlock 后重新加锁失败: %v", err)
	}
	m.Unlock()
}
