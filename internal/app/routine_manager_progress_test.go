package app

import (
	"context"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/scheduler"
)

func TestRoutineManager_RichStatusAndAggregation(t *testing.T) {
	s0 := scheduler.NewRoleScheduler("s0-test", nil, scheduler.NewJitter(scheduler.JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	s1 := scheduler.NewRoleScheduler("s1-test", nil, scheduler.NewJitter(scheduler.JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))

	_ = s0.Register(scheduler.NewBaseRoutine("shop", "daily", scheduler.ScheduleCron, scheduler.PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *scheduler.Jitter) error {
		scheduler.ReportCompleted(ctx, "s0 本周期目标已购齐", scheduler.ProgressItem{
			Key: "vip5:100", Label: "[VIP5] 天魂", Status: "done", Detail: "本次购入 2 份",
		})
		return nil
	}))
	_ = s1.Register(scheduler.NewBaseRoutine("shop", "daily", scheduler.ScheduleCron, scheduler.PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *scheduler.Jitter) error {
		scheduler.ReportNotOpen(ctx, "s1 圣域未开放")
		return nil
	}))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s0.Start(ctx)
	s1.Start(ctx)
	defer s0.Stop()
	defer s1.Stop()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a, _ := s0.GetRoutineSnapshot("shop")
		b, _ := s1.GetRoutineSnapshot("shop")
		if a.RunCount > 0 && b.RunCount > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	rm := NewRoutineManager(map[string]bool{"shop": true})
	rm.RegisterRole("s0-test", "s0", s0, map[string]bool{"shop": true}, nil)
	rm.RegisterRole("s1-test", "s1", s1, map[string]bool{"shop": true}, nil)

	// Single role s1 should see not_open
	listS1 := rm.ListRoutines("s1-test")
	foundShop := false
	for _, r := range listS1 {
		if r.ID == "shop" {
			foundShop = true
			if r.Status != scheduler.StatusNotOpen || r.Reason != "s1 圣域未开放" {
				t.Fatalf("s1 shop mismatch: %+v", r)
			}
		}
	}
	if !foundShop {
		t.Fatalf("shop definition not found in ListRoutines")
	}

	// Aggregated view should rank completed (s0) over not_open (s1) and include both roles with progress
	listAll := rm.ListRoutines("")
	for _, r := range listAll {
		if r.ID == "shop" {
			if r.Status != scheduler.StatusCompleted || r.Progress == nil || len(r.Progress.Items) != 1 {
				t.Fatalf("aggregated shop mismatch: %+v", r)
			}
			if len(r.Roles) != 2 || r.Roles[0].Status != scheduler.StatusCompleted || r.Roles[1].Status != scheduler.StatusNotOpen {
				t.Fatalf("aggregated roles mismatch: %+v", r.Roles)
			}
		}
	}
}
