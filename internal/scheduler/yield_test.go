package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
)

func TestCheckOtherReady_FiltersSystemSelfDisabledAndPriority(t *testing.T) {
	s := NewRoleScheduler("role-yield-1", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	now := time.Now()

	idle := NewBaseRoutine("xian_yi_dao_zheng", "dungeon", ScheduleCron, PhasePriority(PhaseIdle, 0), 0, nil)
	sysKeepalive := NewBaseRoutine("cross_keepalive", "system", ScheduleLoop, PhasePriority(PhaseSystem, 0), 20*time.Second, nil)
	disabledTask := NewBaseRoutine("disabled_pvp", "pvp", ScheduleCron, PriorityHigh, 0, nil)
	farTask := NewBaseRoutine("far_ladder", "pvp", ScheduleCron, PriorityNormal, 0, nil)
	peerIdle := NewBaseRoutine("other_idle", "dungeon", ScheduleCron, PhasePriority(PhaseIdle, 0), 0, nil)

	_ = s.Register(idle)
	_ = s.Register(sysKeepalive)
	_ = s.Register(disabledTask)
	_ = s.Register(farTask)
	_ = s.Register(peerIdle)

	s.itemsMu.Lock()
	for _, it := range s.items {
		switch it.routine.Name() {
		case "cross_keepalive", "other_idle", "xian_yi_dao_zheng":
			it.nextRun = now.Add(-time.Second)
		case "disabled_pvp":
			it.disabled = true
			it.nextRun = now.Add(-time.Second)
		case "far_ladder":
			it.nextRun = now.Add(10 * time.Minute)
		}
	}
	s.itemsMu.Unlock()

	if yield, _, blocker := s.checkOtherReady("xian_yi_dao_zheng", 2*time.Minute); yield {
		t.Fatalf("expected no yield for system/disabled/peer/far routines, got blocker=%s", blocker)
	}

	// 将 cross_server_ladder 设为 90s 后到期（落入 2 分钟前瞻窗）
	ladder := NewBaseRoutine("cross_server_ladder", "pvp", ScheduleCron, PriorityNormal, 0, nil)
	_ = s.Register(ladder)
	ladderAt := now.Add(90 * time.Second)
	s.itemsMu.Lock()
	for _, it := range s.items {
		if it.routine.Name() == "cross_server_ladder" {
			it.nextRun = ladderAt
		}
	}
	s.itemsMu.Unlock()

	yield, nextAt, blocker := s.checkOtherReady("xian_yi_dao_zheng", 2*time.Minute)
	if !yield || blocker != "cross_server_ladder" {
		t.Fatalf("expected yield for imminent cross_server_ladder, got yield=%v blocker=%q", yield, blocker)
	}
	if !nextAt.Equal(ladderAt) {
		t.Fatalf("expected nextAt=%v, got %v", ladderAt, nextAt)
	}

	// 再加入已就绪的 PriorityLow 与 PriorityHigh 任务，应优先报告已就绪最高优先级任务
	lowReady := NewBaseRoutine("training_room", "dungeon", ScheduleLoop, PriorityLow, 10*time.Minute, nil)
	highReady := NewBaseRoutine("world_boss", "pvp", ScheduleCron, PriorityHigh, 0, nil)
	_ = s.Register(lowReady)
	_ = s.Register(highReady)
	s.itemsMu.Lock()
	for _, it := range s.items {
		if it.routine.Name() == "training_room" || it.routine.Name() == "world_boss" {
			it.nextRun = now.Add(-5 * time.Second)
		}
	}
	s.itemsMu.Unlock()

	yield, _, blocker = s.checkOtherReady("xian_yi_dao_zheng", 2*time.Minute)
	if !yield || blocker != "world_boss" {
		t.Fatalf("expected highest-priority ready blocker world_boss, got yield=%v blocker=%q", yield, blocker)
	}
}

func TestRoleScheduler_IdleFillerYieldsAndResumesAfterHigherPriority(t *testing.T) {
	s := NewRoleScheduler("role-yield-e2e", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	var (
		mu           sync.Mutex
		events       []string
		idleRuns     int
		ladderDoneCh = make(chan struct{})
		allDoneCh    = make(chan struct{})
	)
	record := func(ev string) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}

	// 模拟阶位赛（高优 50），初始设为 120ms 后就绪
	ladder := NewBaseRoutine("cross_server_ladder", "pvp", ScheduleCron, PriorityNormal, 0,
		func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
			record("ladder_start")
			time.Sleep(30 * time.Millisecond)
			record("ladder_end")
			close(ladderDoneCh)
			return nil
		},
	)

	// 模拟仙弈空闲填充（最低优 1）：第 1 次探测到阶位赛在 2 分钟内就绪 -> 立刻让路；阶位赛结束后恢复执行
	idle := NewBaseRoutine("xian_yi_dao_zheng", "dungeon", ScheduleCron, PhasePriority(PhaseIdle, 0), 0,
		func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
			mu.Lock()
			idleRuns++
			run := idleRuns
			mu.Unlock()

			if yield, nextAt, blocker := ShouldYieldToOtherRoutine(ctx, "xian_yi_dao_zheng", 2*time.Minute); yield {
				record("idle_yield:" + blocker)
				return NewCooldownUntil(nextAt.Add(15*time.Millisecond), "yield")
			}
			record("idle_play")
			if run >= 2 {
				select {
				case <-allDoneCh:
				default:
					close(allDoneCh)
				}
			}
			return nil
		},
	)

	_ = s.Register(ladder)
	_ = s.Register(idle)
	s.itemsMu.Lock()
	for _, it := range s.items {
		if it.routine.Name() == "cross_server_ladder" {
			it.nextRun = time.Now().Add(80 * time.Millisecond)
		}
	}
	s.itemsMu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	defer s.Stop()

	select {
	case <-allDoneCh:
	case <-time.After(3 * time.Second):
		mu.Lock()
		t.Fatalf("timed out waiting for idle resume after ladder; events=%v", events)
		mu.Unlock()
	}

	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	want := []string{"idle_yield:cross_server_ladder", "ladder_start", "ladder_end", "idle_play"}
	if len(got) != len(want) {
		t.Fatalf("unexpected event sequence: got=%v want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event[%d] mismatch: got=%v want=%v", i, got, want)
		}
	}
}

func TestRoleScheduler_ShutdownCancelDoesNotDelayCron24h(t *testing.T) {
	s := NewRoleScheduler("role-shutdown-cancel", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	started := make(chan struct{})
	xianyi := NewBaseRoutine("xian_yi_dao_zheng", "dungeon", ScheduleCron, PhasePriority(PhaseIdle, 0), 0,
		func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		},
	)
	_ = s.Register(xianyi)

	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	<-started
	cancel()
	s.Stop()

	now := time.Now()
	exported := s.ExportDailyState(now)
	if exported != nil {
		if st, ok := exported.Routines["xian_yi_dao_zheng"]; ok {
			if st.NextRunAt.After(now.Add(time.Minute)) {
				t.Fatalf("shutdown cancel poisoned NextRunAt into the future: %s (status=%s reason=%q)", st.NextRunAt, st.Status, st.Reason)
			}
			if st.Status != StatusQueued {
				t.Fatalf("expected StatusQueued after shutdown cancel, got %q (reason=%q)", st.Status, st.Reason)
			}
		}
	}

	// 恢复到新调度器后必须立刻就绪，不得推迟 24 小时
	s2 := NewRoleScheduler("role-shutdown-cancel", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	_ = s2.Register(xianyi)
	s2.RestoreDailyState(exported, now)
	s2.itemsMu.RLock()
	defer s2.itemsMu.RUnlock()
	for _, it := range s2.items {
		if it.routine.Name() == "xian_yi_dao_zheng" {
			if it.nextRun.After(now.Add(time.Second)) {
				t.Fatalf("restored xian_yi_dao_zheng should be immediately ready, got nextRun=%s", it.nextRun)
			}
		}
	}
}

func TestRestoreDailyState_SelfHealsLegacyContextCanceled(t *testing.T) {
	now := time.Now()
	s := NewRoleScheduler("role-heal", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	xianyi := NewBaseRoutine("xian_yi_dao_zheng", "dungeon", ScheduleCron, PhasePriority(PhaseIdle, 0), 0, nil)
	_ = s.Register(xianyi)

	saved := &RoleDailyStateDisk{
		Level: 300,
		Routines: map[string]PersistedRoutineState{
			"xian_yi_dao_zheng": {
				Status:    StatusCooling,
				Reason:    "context canceled",
				LastRunAt: now.Add(-10 * time.Minute),
				NextRunAt: now.Add(23*time.Hour + 50*time.Minute),
				RunCount:  72,
			},
		},
	}
	s.RestoreDailyState(saved, now)

	s.itemsMu.RLock()
	defer s.itemsMu.RUnlock()
	for _, it := range s.items {
		if it.routine.Name() == "xian_yi_dao_zheng" {
			if it.lastStatus != StatusQueued {
				t.Fatalf("expected self-healed status=%q, got %q", StatusQueued, it.lastStatus)
			}
			if it.nextRun.After(now.Add(time.Second)) {
				t.Fatalf("expected self-healed nextRun <= now, got %s", it.nextRun)
			}
		}
	}
}
