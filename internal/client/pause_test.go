package client

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestRoleSession_PauseAndResumeLifecycle(t *testing.T) {
	var dialCount atomic.Int32
	var refreshCount atomic.Int32

	sess := NewRoleSession(SessionConfig{
		RoleID:            "s0-pause-test",
		RoleName:          "测试角色",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: 200 * time.Millisecond,
		ReconnectInterval: 20 * time.Millisecond,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialCount.Add(1)
			c1, c2 := net.Pipe()
			go func() {
				buf := make([]byte, 256)
				for {
					if _, err := c2.Read(buf); err != nil {
						_ = c2.Close()
						return
					}
				}
			}()
			return c1, nil
		},
		RefreshCredentials: func(ctx context.Context, cfg *SessionConfig) error {
			refreshCount.Add(1)
			return nil
		},
	})
	// 使换票防抖在单测内立即满足，验证 Resume 后切入 StateReconnecting 会自动刷新已消费票据。
	sess.credRefreshMu.Lock()
	sess.lastCredRefresh = time.Now().Add(-10 * time.Minute)
	sess.credRefreshMu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sess.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer sess.Close()

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	if err := sess.AwaitActive(waitCtx); err != nil {
		t.Fatalf("expected session to reach Active, got %v", err)
	}
	if dialCount.Load() != 1 {
		t.Fatalf("expected 1 dial before pause, got %d", dialCount.Load())
	}

	// 绑定一个运行期上下文，验证 Pause 会第一时间取消它（用于立刻中断在途例程/子会话）。
	activeCtx, cancelActive := sess.ActiveContext(context.Background())
	defer cancelActive()

	sess.Pause()

	if !sess.IsPaused() {
		t.Fatalf("expected IsPaused() == true")
	}
	if st := sess.State(); st != StatePaused {
		t.Fatalf("expected StatePaused, got %s", st)
	}
	select {
	case <-activeCtx.Done():
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected ActiveContext to cancel immediately on Pause")
	}

	// 暂停期间：ReconnectNow / NotifyNetworkChanged 均不得私自唤醒重连。
	sess.ReconnectNow()
	sess.NotifyNetworkChanged()
	time.Sleep(120 * time.Millisecond)

	if dialCount.Load() != 1 {
		t.Fatalf("expected zero reconnect dials while paused, got %d", dialCount.Load())
	}
	if st := sess.State(); st != StatePaused {
		t.Fatalf("expected session to remain StatePaused, got %s", st)
	}
	if sess.Metrics().PassiveDisconnects != 0 {
		t.Fatalf("pause disconnect must not increment PassiveDisconnects, got %d", sess.Metrics().PassiveDisconnects)
	}

	// AwaitActive 在暂停期间应阻塞等待，而非误报 ErrSessionClosed。
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	err := sess.AwaitActive(shortCtx)
	shortCancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected AwaitActive to block until deadline while paused, got %v", err)
	}

	// 恢复挂机：自动刷新已消费票据并重新上线。
	sess.Resume()

	resumeWait, resumeCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer resumeCancel()
	if err := sess.AwaitActive(resumeWait); err != nil {
		t.Fatalf("expected session to return to Active after Resume, got %v", err)
	}
	if sess.IsPaused() {
		t.Fatalf("expected IsPaused() == false after Resume")
	}
	if dialCount.Load() < 2 {
		t.Fatalf("expected new dial after Resume, got %d", dialCount.Load())
	}
	if refreshCount.Load() < 1 {
		t.Fatalf("expected credential refresh on Resume after consumed ticket, got %d", refreshCount.Load())
	}
}

func TestRoleSession_PauseBreaksReconnectBackoffAndCloseExitsCleanly(t *testing.T) {
	var failDial atomic.Bool
	failDial.Store(true)
	var dialCount atomic.Int32

	sess := NewRoleSession(SessionConfig{
		RoleID:            "s1-pause-backoff",
		RoleName:          "退避角色",
		ServerAddr:        "mock-pipe",
		ReconnectInterval: 30 * time.Second, // 故意给长退避，验证 Pause 能立即打断退避睡眠
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialCount.Add(1)
			if failDial.Load() {
				return nil, errors.New("dial refused")
			}
			c1, c2 := net.Pipe()
			go func() {
				buf := make([]byte, 64)
				for {
					if _, err := c2.Read(buf); err != nil {
						_ = c2.Close()
						return
					}
				}
			}()
			return c1, nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sess.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// 等待进入 StateReconnecting 退避态
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != StateReconnecting && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sess.State() != StateReconnecting {
		t.Fatalf("expected StateReconnecting, got %s", sess.State())
	}

	// 在 30 秒退避期间点击停止挂机，再切换网络正常并点击恢复挂机，应秒级恢复而非苦等 30 秒。
	sess.Pause()
	if sess.State() != StatePaused {
		t.Fatalf("expected StatePaused, got %s", sess.State())
	}
	failDial.Store(false)
	sess.Resume()

	resumeCtx, resumeCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer resumeCancel()
	if err := sess.AwaitActive(resumeCtx); err != nil {
		t.Fatalf("expected immediate reconnect after Pause+Resume during long backoff, got %v", err)
	}

	// 再次 Pause 后直接 Close，确保 runLoop 优雅退出无协程泄漏。
	sess.Pause()
	done := make(chan struct{})
	go func() {
		sess.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close() while StatePaused timed out")
	}
	if sess.State() != StateClosed {
		t.Fatalf("expected StateClosed after Close(), got %s", sess.State())
	}
}
