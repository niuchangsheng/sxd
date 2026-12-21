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


func TestRoutineManager_MultiRoleAggregationWeights(t *testing.T) {
	now := time.Now()
	s0 := scheduler.NewRoleScheduler("s0-main", nil, scheduler.NewJitter(scheduler.JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	s1 := scheduler.NewRoleScheduler("s1-alt", nil, scheduler.NewJitter(scheduler.JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))

	noop := func(context.Context, *client.RoleSession, *scheduler.Jitter) error { return nil }
	for _, id := range []string{"shop", "herb_garden", "dungeon_sweep", "daily_sign_in", "saint_practice"} {
		_ = s0.Register(scheduler.NewBaseRoutine(id, "daily", scheduler.ScheduleCron, scheduler.PriorityNormal, 0, noop))
		_ = s1.Register(scheduler.NewBaseRoutine(id, "daily", scheduler.ScheduleCron, scheduler.PriorityNormal, 0, noop))
	}
	// herb_garden 作为循环任务覆盖 Interval > 0
	_ = s0.ReplaceRoutine(scheduler.NewBaseRoutine("herb_garden", "farming", scheduler.ScheduleLoop, scheduler.PriorityNormal, 2*time.Hour, noop), false)
	_ = s1.ReplaceRoutine(scheduler.NewBaseRoutine("herb_garden", "farming", scheduler.ScheduleLoop, scheduler.PriorityNormal, 2*time.Hour, noop), false)

	// 场景 1: shop -> s0=completed, s1=queued (未跑过) => 聚合必须保持 completed，不能被 s1 的 queued 覆盖
	// 场景 2: herb_garden -> s0=waiting_next, s1=queued => 聚合为 waiting_next
	// 场景 3: dungeon_sweep -> s0=completed, s1=waiting_resource => 聚合为 waiting_resource（异常/受阻优先暴露）
	// 场景 4: daily_sign_in -> s0=queued, s1=not_open => 聚合为 queued（不沉底）
	// 场景 5: saint_practice -> s0=not_open, s1=ended => 聚合为 not_open（双非活跃沉底）
	s0.RestoreDailyState(&scheduler.RoleDailyStateDisk{
		Level: 300,
		Routines: map[string]scheduler.PersistedRoutineState{
			"shop": {
				Status:    scheduler.StatusCompleted,
				Reason:    "s0 目标已购齐",
				LastRunAt: now,
				NextRunAt: now.Add(12 * time.Hour),
				RunCount:  1,
				Progress:  &scheduler.RoutineProgress{StatusHint: scheduler.StatusCompleted, Summary: "s0 目标已购齐"},
			},
			"herb_garden": {
				Status:    scheduler.StatusWaitingNext,
				Reason:    "药园巡检完毕",
				LastRunAt: now,
				NextRunAt: now.Add(2 * time.Hour),
				RunCount:  2,
			},
			"dungeon_sweep": {
				Status:    scheduler.StatusCompleted,
				Reason:    "s0 扫荡完成",
				LastRunAt: now,
				NextRunAt: now.Add(12 * time.Hour),
				RunCount:  1,
			},
			"saint_practice": {
				Status:    scheduler.StatusNotOpen,
				Reason:    "未开放",
				LastRunAt: now,
				RunCount:  1,
			},
		},
	}, now)
	s1.RestoreDailyState(&scheduler.RoleDailyStateDisk{
		Level: 150,
		Routines: map[string]scheduler.PersistedRoutineState{
			"dungeon_sweep": {
				Status:       scheduler.StatusWaitingResource,
				Reason:       "s1 体力不足",
				LastRunAt:    now,
				CoolingUntil: now.Add(30 * time.Minute),
				HoldUntil:    now.Add(30 * time.Minute),
				NextRunAt:    now.Add(30 * time.Minute),
				RunCount:     1,
			},
			"daily_sign_in": {
				Status:    scheduler.StatusNotOpen,
				Reason:    "未开放",
				LastRunAt: now,
				RunCount:  1,
			},
			"saint_practice": {
				Status:    scheduler.StatusEnded,
				Reason:    "已终结",
				LastRunAt: now,
				RunCount:  1,
			},
		},
	}, now)

	enabled := map[string]bool{
		"shop": true, "herb_garden": true, "dungeon_sweep": true, "daily_sign_in": true, "saint_practice": true,
	}
	rm := NewRoutineManager(enabled)
	rm.RegisterRole("s0-main", "s0", s0, enabled, nil)
	rm.RegisterRole("s1-alt", "s1", s1, enabled, nil)

	list := rm.ListRoutines("")
	cases := map[string]struct {
		wantStatus string
		wantReason string
	}{
		"shop":           {scheduler.StatusCompleted, "s0 目标已购齐"},
		"herb_garden":    {scheduler.StatusWaitingNext, "药园巡检完毕"},
		"dungeon_sweep":  {scheduler.StatusWaitingResource, "s1 体力不足"},
		"daily_sign_in":  {scheduler.StatusQueued, ""},
		"saint_practice": {scheduler.StatusNotOpen, "未开放"},
	}
	for id, want := range cases {
		got := findRoutine(t, list, id)
		if got.Status != want.wantStatus {
			t.Errorf("%s: aggregate status = %q, want %q (roles=%+v)", id, got.Status, want.wantStatus, got.Roles)
		}
		if want.wantReason != "" && got.Reason != want.wantReason {
			t.Errorf("%s: aggregate reason = %q, want %q", id, got.Reason, want.wantReason)
		}
	}
}
