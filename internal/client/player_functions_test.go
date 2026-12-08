package client

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

func newFnTestSession(t *testing.T, handler func(conn net.Conn, pkt *protocol.Packet)) *RoleSession {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() {
		_ = c1.Close()
		_ = c2.Close()
	})
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			handler(c2, pkt)
		}
	}()
	sess := NewRoleSession(SessionConfig{
		RoleID:             "role-fn-cache-test",
		RoleName:           "功能缓存测试",
		ServerAddr:         "mock-pipe",
		HeartbeatInterval:  -1,
		StaleProbeInterval: -1,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return c1, nil
		},
		Authenticator: func(s *RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if sess.State() != StateActive {
		t.Fatalf("session not active: %s", sess.State())
	}
	return sess
}

func TestPlayerFunctions_StaleFallbackAndBackoffPreventsStampede(t *testing.T) {
	oldTTL := playerFunctionsCacheTTL
	oldStale := playerFunctionsStaleRetryBackoff
	playerFunctionsCacheTTL = 20 * time.Millisecond
	playerFunctionsStaleRetryBackoff = 5 * time.Second
	t.Cleanup(func() {
		playerFunctionsCacheTTL = oldTTL
		playerFunctionsStaleRetryBackoff = oldStale
	})

	var calls atomic.Int32
	sess := newFnTestSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID != protocol.ActionIDPlayerGetFunctions {
			return
		}
		if calls.Add(1) == 1 {
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{
				protocol.FunctionIDWuFaField,
			}))
		}
		// 后续请求静默丢弃，模拟服务端抖动超时。
	})

	// 冷态零发包读取应返回 known=false。
	if open, known := sess.CachedFunctionOpen(protocol.FunctionIDWuFaField); known || open {
		t.Fatalf("冷态 CachedFunctionOpen = (%v, %v), want (false, false)", open, known)
	}

	// 首次查询成功建立缓存。
	open, err := sess.IsFunctionOpen(context.Background(), protocol.FunctionIDWuFaField)
	if err != nil || !open {
		t.Fatalf("首次查询期望 (true, nil), got (%v, %v)", open, err)
	}
	if open, known := sess.CachedFunctionOpen(protocol.FunctionIDWuFaField); !known || !open {
		t.Fatalf("热态 CachedFunctionOpen = (%v, %v), want (true, true)", open, known)
	}

	// 超过 TTL 后刷新超时：应沿用已有缓存返回 (true, nil)，且后续调用命中退避不再发包。
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 4; i++ {
		open, err = sess.IsFunctionOpen(context.Background(), protocol.FunctionIDWuFaField)
		if err != nil || !open {
			t.Fatalf("第 %d 次刷新失败兜底期望 (true, nil), got (%v, %v)", i+1, open, err)
		}
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("退避期内不应风暴重发 0/6，期望总发包 2 次，实际 %d 次", got)
	}
}

func TestPlayerFunctions_ColdStartTimeoutBackoff(t *testing.T) {
	oldCold := playerFunctionsColdRetryBackoff
	playerFunctionsColdRetryBackoff = 5 * time.Second
	t.Cleanup(func() {
		playerFunctionsColdRetryBackoff = oldCold
	})

	var calls atomic.Int32
	sess := newFnTestSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDPlayerGetFunctions {
			calls.Add(1)
		}
	})

	// 首次冷启动超时
	_, err1 := sess.IsFunctionOpen(context.Background(), protocol.FunctionIDWuFaField)
	if !errors.Is(err1, context.DeadlineExceeded) {
		t.Fatalf("首次冷启动期望 DeadlineExceeded, got %v", err1)
	}
	// 紧随其后的调用应立刻命中冷却，不再发包等待超时
	start := time.Now()
	_, err2 := sess.IsFunctionOpen(context.Background(), protocol.FunctionIDGetPeach)
	if !errors.Is(err2, context.DeadlineExceeded) {
		t.Fatalf("退避期内期望返回 DeadlineExceeded, got %v", err2)
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("退避期调用不应阻塞等待网络超时，耗时 %v", elapsed)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("冷启动退避期内期望仅发包 1 次，实际 %d 次", got)
	}
}

func TestPlayerFunctions_LevelUpInvalidatesCache(t *testing.T) {
	var calls atomic.Int32
	sess := newFnTestSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID != protocol.ActionIDPlayerGetFunctions {
			return
		}
		if calls.Add(1) == 1 {
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{
				protocol.FunctionIDFarm,
			}))
			return
		}
		_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{
			protocol.FunctionIDFarm,
			protocol.FunctionIDFarmNew,
		}))
	})
	sess.UpdatePlayerState(func(ps *PlayerState) { ps.Level = 130 })

	open, err := sess.IsFunctionOpen(context.Background(), protocol.FunctionIDFarmNew)
	if err != nil || open {
		t.Fatalf("升级前期望 FarmNew 未开放, got (%v, %v)", open, err)
	}
	// 同等级走缓存
	_, _ = sess.IsFunctionOpen(context.Background(), protocol.FunctionIDFarmNew)
	if calls.Load() != 1 {
		t.Fatalf("同等级应命中缓存，实际发包 %d 次", calls.Load())
	}

	// 角色升级后缓存立即失效，重拉 0/6 发现新开放的功能
	sess.UpdatePlayerState(func(ps *PlayerState) { ps.Level = 131 })
	open, err = sess.IsFunctionOpen(context.Background(), protocol.FunctionIDFarmNew)
	if err != nil || !open {
		t.Fatalf("升级后期望 FarmNew 已开放, got (%v, %v)", open, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("升级后应刷新 0/6，期望发包 2 次，实际 %d 次", calls.Load())
	}
}

// TestRoleSession_IsFunctionOpen_CachesFunctionList 验证已开放功能列表只查询一次并命中缓存。
func TestRoleSession_IsFunctionOpen_CachesFunctionList(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var calls atomic.Int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if pkt.ActionID != protocol.ActionIDPlayerGetFunctions {
				continue
			}
			calls.Add(1)
			w := protocol.NewWriter()
			w.WriteUint16(2)
			w.WriteInt32(protocol.FunctionIDBeelzebubTrials)
			w.WriteUint8(1)
			w.WriteInt32(protocol.FunctionIDTreasureHouse)
			w.WriteUint8(0)
			_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerGetFunctions, w.Bytes()))
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	open, err := s.IsFunctionOpen(ctx, protocol.FunctionIDBeelzebubTrials)
	if err != nil {
		t.Fatalf("IsFunctionOpen failed: %v", err)
	}
	if !open {
		t.Fatal("魔王试炼应判定为已开放")
	}

	open, err = s.IsFunctionOpen(ctx, protocol.FunctionIDZodiac)
	if err != nil {
		t.Fatalf("IsFunctionOpen failed: %v", err)
	}
	if open {
		t.Fatal("未出现在开放列表中的功能应判定为未开放")
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("功能列表应只查询一次并命中缓存, 实际查询 %d 次", got)
	}
}
