package scheduler

import (
	"context"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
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
