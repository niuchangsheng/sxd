package scheduler

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestRoleScheduler_GetRoutineSnapshot_StatusesAndProgress(t *testing.T) {
	s := NewRoleScheduler("test-role", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))

	// 1. ReportProgress + StatusCompleted
	doneRoutine := NewBaseRoutine("shop", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		ReportCompleted(ctx, "本周期目标商品已全部购齐", ProgressItem{
			Key:    "vip5:100",
			Label:  "[VIP5] 天魂",
			Status: "done",
			Detail: "本次购入 2 份",
		})
		return NewCooldownUntil(NextDailyReset(time.Now()), "本周期目标商品已全部购齐")
	})
	// 2. ReportNotOpen
	notOpenRoutine := NewBaseRoutine("saint_practice", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		ReportNotOpen(ctx, "圣域功能尚未开放")
		return nil
	})
	// 3. ReportEnded
	endedRoutine := NewBaseRoutine("find_immortal", "minigame", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		ReportEnded(ctx, "喜从天降功能已终结")
		return NewCooldownUntil(NextDailyReset(time.Now()), "喜从天降功能已终结")
	})
	// 4. WaitingResource (StaminaDepleted preserving custom progress summary)
	waitingRoutine := NewBaseRoutine("dungeon_sweep", "dungeon", ScheduleLoop, PriorityNormal, 30*time.Minute, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		ReportProgress(ctx, RoutineProgress{
			StatusHint: StatusWaitingResource,
			Summary:    "本轮已扫 4 城，剩余 2 城待体力恢复",
			Items: []ProgressItem{
				{Key: "town:54", Label: "英雄副本 · 京城 (#54)", Status: "done", Detail: "本轮扫荡完成"},
				{Key: "town:43", Label: "英雄副本 · 蓬莱 (#43)", Status: "blocked", Detail: "体力不足，待恢复"},
			},
		})
		return ErrStaminaDepleted
	})

	for _, rt := range []ActivityRoutine{doneRoutine, notOpenRoutine, endedRoutine, waitingRoutine} {
		if err := s.Register(rt); err != nil {
			t.Fatalf("register %s: %v", rt.Name(), err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	defer s.Stop()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s1, _ := s.GetRoutineSnapshot("shop")
		s2, _ := s.GetRoutineSnapshot("saint_practice")
		s3, _ := s.GetRoutineSnapshot("find_immortal")
		s4, _ := s.GetRoutineSnapshot("dungeon_sweep")
		if s1.RunCount > 0 && s2.RunCount > 0 && s3.RunCount > 0 && s4.RunCount > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	if snap, ok := s.GetRoutineSnapshot("shop"); !ok || snap.Status != StatusCompleted || snap.Progress == nil || len(snap.Progress.Items) != 1 {
		t.Fatalf("shop snapshot mismatch: ok=%v snap=%+v", ok, snap)
	}
	if snap, ok := s.GetRoutineSnapshot("saint_practice"); !ok || snap.Status != StatusNotOpen {
		t.Fatalf("saint_practice snapshot mismatch: ok=%v snap=%+v", ok, snap)
	}
	if snap, ok := s.GetRoutineSnapshot("find_immortal"); !ok || snap.Status != StatusEnded {
		t.Fatalf("find_immortal snapshot mismatch: ok=%v snap=%+v", ok, snap)
	}
	if snap, ok := s.GetRoutineSnapshot("dungeon_sweep"); !ok || snap.Status != StatusWaitingResource || snap.Reason != "本轮已扫 4 城，剩余 2 城待体力恢复" || snap.Progress == nil || len(snap.Progress.Items) != 2 {
		t.Fatalf("dungeon_sweep snapshot mismatch: ok=%v snap=%+v", ok, snap)
	}

	// Disabled status check
	s.SetRoutineEnabled("shop", false)
	if snap, ok := s.GetRoutineSnapshot("shop"); !ok || snap.Status != StatusDisabled {
		t.Fatalf("expected disabled status, got ok=%v snap=%+v", ok, snap)
	}
}

func TestRoleScheduler_CompositeRoutineSubFeatureNotOpenDoesNotPoisonStatus(t *testing.T) {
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
			if pkt.ActionID == protocol.ActionIDPlayerGetFunctions {
				// 仅开放仙盟(119)，未开放圣域(165)
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDFaction}))
			}
		}
	}()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "s1-composite",
		ServerAddr:    "mock-pipe",
		Dialer:        func(context.Context, string, string) (net.Conn, error) { return c1, nil },
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	s := NewRoleScheduler("s1-composite", sess, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	shopRt := NewBaseRoutine("shop", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, rs *client.RoleSession, _ *Jitter) error {
		// 模拟 Phase 1 琳琅阁已购入，Phase 3 探测圣域(165)未开放，随后上报 completed
		open, err := rs.IsFunctionOpen(ctx, protocol.FunctionIDSaintArea)
		if err != nil || open {
			t.Errorf("expected saint area closed, open=%v err=%v", open, err)
		}
		ReportCompleted(ctx, "本次购入 2 份，本周期目标已购齐", ProgressItem{
			Key: "琳琅阁:7879:0", Label: "[琳琅阁] 神炼石", Status: "done", Detail: "购入 ×200",
		})
		return NewCooldownUntil(NextDailyReset(time.Now()), "本次购入 2 份，本周期目标已购齐")
	})
	if err := s.Register(shopRt); err != nil {
		t.Fatalf("register: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = s.Start(ctx)
	defer s.Stop()

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if snap, ok := s.GetRoutineSnapshot("shop"); ok && snap.RunCount > 0 {
			if snap.Status != StatusCompleted {
				t.Fatalf("expected composite shop status=%q, got %q (reason=%q funcID=%d)", StatusCompleted, snap.Status, snap.Reason, snap.FunctionID)
			}
			if snap.FunctionID != 0 {
				t.Fatalf("expected inferred FunctionID=0 for composite shop, got %d", snap.FunctionID)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for shop routine run")
}

func TestRoleScheduler_ReplaceRoutineHotReloadAndRetrigger(t *testing.T) {
	s := NewRoleScheduler("s1-hotreload", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	var v1Runs, v2Runs atomic.Int32

	rt1 := NewBaseRoutine("shop", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		v1Runs.Add(1)
		ReportCompleted(ctx, "v1 done")
		return NewCooldownUntil(time.Now().Add(12*time.Hour), "v1 cooling")
	})
	if err := s.Register(rt1); err != nil {
		t.Fatalf("register rt1: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = s.Start(ctx)
	defer s.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && v1Runs.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if v1Runs.Load() != 1 {
		t.Fatalf("expected v1Runs=1, got %d", v1Runs.Load())
	}

	// 热替换并立即解除冷却，验证新配置版例程立即执行
	rt2 := NewBaseRoutine("shop", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		v2Runs.Add(1)
		ReportCompleted(ctx, "v2 bought 7879")
		return NewCooldownUntil(time.Now().Add(12*time.Hour), "v2 cooling")
	})
	if ok := s.ReplaceRoutine(rt2, true); !ok {
		t.Fatalf("expected ReplaceRoutine to return true")
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && v2Runs.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if v2Runs.Load() != 1 {
		t.Fatalf("expected v2Runs=1 after hot reload, got %d", v2Runs.Load())
	}
	snap, ok := s.GetRoutineSnapshot("shop")
	if !ok || snap.RunCount < 2 || snap.Progress == nil || snap.Progress.Summary != "v2 bought 7879" {
		t.Fatalf("unexpected snapshot after replace: ok=%v snap=%+v", ok, snap)
	}
}
