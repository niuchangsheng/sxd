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

func buildFunctionEndPayload(entries []protocol.FunctionEndStatus) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(entries)))
	for _, e := range entries {
		w.WriteInt16(e.FunctionID)
		if e.Ended {
			w.WriteUint8(1)
		} else {
			w.WriteUint8(0)
		}
	}
	return w.Bytes()
}

func TestRoleSession_IsFunctionEnded_CachesAndInvalidatesOnLevelUpAndPush(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var queryCount atomic.Int32
	var pushSecond atomic.Bool
	go func() {
		conn, aErr := ln.Accept()
		if aErr != nil {
			return
		}
		defer conn.Close()
		for {
			pkt, rErr := protocol.ReadPacket(conn)
			if rErr != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDIsGameFunctionEnd {
				queryCount.Add(1)
				entries := []protocol.FunctionEndStatus{
					{FunctionID: int16(protocol.FunctionIDWorshipMars), Ended: true},
					{FunctionID: int16(protocol.FunctionIDRollCake), Ended: false},
				}
				if pushSecond.Load() {
					entries = append(entries, protocol.FunctionEndStatus{
						FunctionID: int16(protocol.FunctionIDBeelzebubTrials), Ended: true,
					})
				}
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDIsGameFunctionEnd,
					buildFunctionEndPayload(entries),
				))
			}
		}
	}()

	sess := NewRoleSession(SessionConfig{
		RoleID:               "fn-end-cache",
		ServerAddr:           ln.Addr().String(),
		HeartbeatInterval:    time.Hour,
		StaleProbeInterval:   -1,
		MaxReconnectAttempts: 1,
		Authenticator:        func(*RoleSession) error { return nil },
	})
	defer sess.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sess.Start(ctx)
	if err := sess.AwaitActive(ctx); err != nil {
		t.Fatalf("AwaitActive: %v", err)
	}
	sess.UpdatePlayerState(func(st *PlayerState) { st.Level = 140 })

	if _, known := sess.CachedFunctionEnded(protocol.FunctionIDWorshipMars); known {
		t.Fatal("冷启动前 CachedFunctionEnded 应返回 known=false")
	}

	ended, err := sess.IsFunctionEnded(ctx, protocol.FunctionIDWorshipMars)
	if err != nil || !ended {
		t.Fatalf("WorshipMars = (%v, %v), want (true, nil)", ended, err)
	}
	ended, err = sess.IsFunctionEnded(ctx, protocol.FunctionIDRollCake)
	if err != nil || ended {
		t.Fatalf("RollCake = (%v, %v), want (false, nil)", ended, err)
	}
	if got := queryCount.Load(); got != 1 {
		t.Fatalf("缓存期内 127/0 应仅查 1 次, got %d", got)
	}
	if cachedEnded, known := sess.CachedFunctionEnded(protocol.FunctionIDWorshipMars); !known || !cachedEnded {
		t.Fatalf("CachedFunctionEnded = (%v, %v), want (true, true)", cachedEnded, known)
	}

	// 角色升级应使 127/0 缓存自动失效并重新拉取。
	pushSecond.Store(true)
	sess.UpdatePlayerState(func(st *PlayerState) { st.Level = 141 })
	ended, err = sess.IsFunctionEnded(ctx, protocol.FunctionIDBeelzebubTrials)
	if err != nil || !ended {
		t.Fatalf("升级后 BeelzebubTrials = (%v, %v), want (true, nil)", ended, err)
	}
	if got := queryCount.Load(); got != 2 {
		t.Fatalf("升级后 127/0 应重新拉取共 2 次, got %d", got)
	}

	// 127/4 推送立即更新本地缓存并标记过期。
	w := protocol.NewWriter()
	w.WriteInt16(int16(protocol.FunctionIDWorldBoss))
	sess.applyFunctionEndNotify(w.Bytes())
	if cachedEnded, known := sess.CachedFunctionEnded(protocol.FunctionIDWorldBoss); !known || !cachedEnded {
		t.Fatalf("127/4 推送后 WorldBoss CachedFunctionEnded = (%v, %v), want (true, true)", cachedEnded, known)
	}
}

func TestRoleSession_IsFunctionEnded_StaleFallbackAndColdBackoff(t *testing.T) {
	origTTL := functionEndCacheTTL
	origStale := functionEndStaleRetryBackoff
	origCold := functionEndColdRetryBackoff
	functionEndCacheTTL = 20 * time.Millisecond
	functionEndStaleRetryBackoff = time.Minute
	functionEndColdRetryBackoff = time.Minute
	defer func() {
		functionEndCacheTTL = origTTL
		functionEndStaleRetryBackoff = origStale
		functionEndColdRetryBackoff = origCold
	}()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var drop atomic.Bool
	var queries atomic.Int32
	go func() {
		conn, aErr := ln.Accept()
		if aErr != nil {
			return
		}
		defer conn.Close()
		for {
			pkt, rErr := protocol.ReadPacket(conn)
			if rErr != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDIsGameFunctionEnd {
				queries.Add(1)
				if drop.Load() {
					continue
				}
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDIsGameFunctionEnd,
					buildFunctionEndPayload([]protocol.FunctionEndStatus{
						{FunctionID: int16(protocol.FunctionIDRollCake), Ended: true},
					}),
				))
			}
		}
	}()

	sess := NewRoleSession(SessionConfig{
		RoleID:               "fn-end-stale",
		ServerAddr:           ln.Addr().String(),
		HeartbeatInterval:    time.Hour,
		StaleProbeInterval:   -1,
		MaxReconnectAttempts: 1,
		Authenticator:        func(*RoleSession) error { return nil },
	})
	defer sess.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sess.Start(ctx)
	if err := sess.AwaitActive(ctx); err != nil {
		t.Fatalf("AwaitActive: %v", err)
	}

	// 冷启动超时：进入冷退避，第二次调用直接返回 DeadlineExceeded 不再发包。
	drop.Store(true)
	shortCtx, sCancel := context.WithTimeout(ctx, 80*time.Millisecond)
	_, err = sess.IsFunctionEnded(shortCtx, protocol.FunctionIDRollCake)
	sCancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("冷启动丢包应返回 DeadlineExceeded, got %v", err)
	}
	before := queries.Load()
	_, err = sess.IsFunctionEnded(ctx, protocol.FunctionIDRollCake)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("冷退避期应快速返回 DeadlineExceeded, got %v", err)
	}
	if queries.Load() != before {
		t.Fatal("冷退避期内不应重复发送 127/0")
	}

	// 解除退避后成功加载缓存，过期后再遇丢包应沿用旧缓存且不再重复发包。
	sess.functionEndMu.Lock()
	sess.functionEndRetryAfter = time.Time{}
	sess.functionEndMu.Unlock()
	drop.Store(false)
	ended, err := sess.IsFunctionEnded(ctx, protocol.FunctionIDRollCake)
	if err != nil || !ended {
		t.Fatalf("恢复后 RollCake = (%v, %v), want (true, nil)", ended, err)
	}

	time.Sleep(30 * time.Millisecond)
	drop.Store(true)
	shortCtx2, sCancel2 := context.WithTimeout(ctx, 80*time.Millisecond)
	ended, err = sess.IsFunctionEnded(shortCtx2, protocol.FunctionIDRollCake)
	sCancel2()
	if err != nil || !ended {
		t.Fatalf("刷新超时应沿用旧缓存返回 (true, nil), got (%v, %v)", ended, err)
	}
	before2 := queries.Load()
	ended, err = sess.IsFunctionEnded(ctx, protocol.FunctionIDRollCake)
	if err != nil || !ended {
		t.Fatalf("旧缓存退避期应继续返回 (true, nil), got (%v, %v)", ended, err)
	}
	if queries.Load() != before2 {
		t.Fatal("旧缓存退避期内不应重复发送 127/0")
	}
}
