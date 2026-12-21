package scheduler

import (
	"context"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestRoleScheduler_QueuedVsWaitingNextStatus(t *testing.T) {
	s := NewRoleScheduler("s0-split", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))

	var ran atomic.Int32
	loopRt := NewBaseRoutine("herb_garden", "farming", ScheduleLoop, PriorityNormal, 2*time.Hour, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		ran.Add(1)
		ReportProgress(ctx, RoutineProgress{Summary: "巡检完成，等待下次成熟"})
		return nil
	})
	if err := s.Register(loopRt); err != nil {
		t.Fatalf("register: %v", err)
	}

	// 启动前（run_count == 0）必须归类为 queued，而非 ready/waiting_next
	snapBefore, ok := s.GetRoutineSnapshot("herb_garden")
	if !ok {
		t.Fatal("expected herb_garden snapshot")
	}
	if snapBefore.Status != StatusQueued || snapBefore.RunCount != 0 {
		t.Fatalf("before first run: status=%q run_count=%d, want queued/0", snapBefore.Status, snapBefore.RunCount)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = s.Start(ctx)
	defer s.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && ran.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	// 等待 runLoop 完成解锁与状态写入
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap, _ := s.GetRoutineSnapshot("herb_garden")
		if snap.RunCount > 0 && !snap.Running {
			if snap.Status != StatusWaitingNext {
				t.Fatalf("after loop run: status=%q next_run=%v, want waiting_next", snap.Status, snap.NextRunAt)
			}
			if !snap.NextRunAt.After(time.Now().Add(time.Hour)) {
				t.Fatalf("expected NextRunAt ~2h ahead, got %v", snap.NextRunAt)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for herb_garden waiting_next snapshot")
}

func TestDailyStateStore_PersistRestoreAndCrossMidnightReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "routine_state_test.json")

	// 使用当前自然日时钟，保证测试在任意日期执行均确定性通过
	nowReal := time.Now()
	day1 := nowReal
	curNow := day1
	clock := func() time.Time { return curNow }

	store1 := newDailyStateStoreWithClock(path, clock)
	s1 := NewRoleScheduler("s1-test", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	store1.BindRole("s1-test", s1)

	var dailyRuns, notOpenRuns, endedRuns, loopRuns, sysRuns atomic.Int32
	_ = s1.Register(NewBaseRoutine("daily_sign_in", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		dailyRuns.Add(1)
		ReportCompleted(ctx, "今日已签到完成", ProgressItem{Key: "sign", Label: "每日签到", Status: "done"})
		return nil
	}))
	_ = s1.Register(NewBaseRoutine("saint_practice", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		notOpenRuns.Add(1)
		ReportNotOpen(ctx, "圣域功能尚未开放")
		return nil
	}, WithFunctionIDBestEffort(165)))
	_ = s1.Register(NewBaseRoutine("world_boss", "pvp", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		endedRuns.Add(1)
		ReportEnded(ctx, "世界Boss功能已终结")
		return nil
	}))
	_ = s1.Register(NewBaseRoutine("herb_garden", "farming", ScheduleLoop, PriorityNormal, 2*time.Hour, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		loopRuns.Add(1)
		ReportProgress(ctx, RoutineProgress{Summary: "药园巡检完毕"})
		return nil
	}))
	_ = s1.Register(NewBaseRoutine("cross_keepalive", "system", ScheduleLoop, PriorityHigh, 20*time.Second, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		sysRuns.Add(1)
		return nil
	}))

	ctx, cancel := context.WithCancel(context.Background())
	_ = s1.Start(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if dailyRuns.Load() > 0 && notOpenRuns.Load() > 0 && endedRuns.Load() > 0 && loopRuns.Load() > 0 {
			// 等待所有任务退出 running 态
			a, _ := s1.GetRoutineSnapshot("daily_sign_in")
			b, _ := s1.GetRoutineSnapshot("saint_practice")
			c, _ := s1.GetRoutineSnapshot("world_boss")
			d, _ := s1.GetRoutineSnapshot("herb_garden")
			if !a.Running && !b.Running && !c.Running && !d.Running {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	cancel()
	s1.Stop()
	// 注入 inferredFuncID 验证落盘与恢复
	s1.itemsMu.Lock()
	for _, it := range s1.items {
		if it.routine.Name() == "saint_practice" {
			it.inferredFuncID = 165
		}
		// 将 lastRun 调整为 clock 所在日，确保跨天测试可控
		if !it.lastRun.IsZero() {
			it.lastRun = day1
		}
		if it.routine.Name() == "herb_garden" {
			it.nextRun = day1.Add(2 * time.Hour)
		}
		if it.routine.Name() == "daily_sign_in" {
			it.nextRun = day1.Add(24 * time.Hour)
		}
	}
	s1.itemsMu.Unlock()

	if err := store1.Close(); err != nil {
		t.Fatalf("store1.Close: %v", err)
	}

	// 同日重启：验证 0 秒恢复 completed / not_open / ended / waiting_next / progress / inferredFuncID，且不重复空跑
	curNow = day1
	store2 := newDailyStateStoreWithClock(path, clock)
	defer store2.Close()

	s2 := NewRoleScheduler("s1-test", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	var r2Daily, r2NotOpen, r2Ended, r2Loop, r2Sys atomic.Int32
	_ = s2.Register(NewBaseRoutine("daily_sign_in", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		r2Daily.Add(1)
		return nil
	}))
	_ = s2.Register(NewBaseRoutine("saint_practice", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		r2NotOpen.Add(1)
		return nil
	}))
	_ = s2.Register(NewBaseRoutine("world_boss", "pvp", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		r2Ended.Add(1)
		return nil
	}))
	_ = s2.Register(NewBaseRoutine("herb_garden", "farming", ScheduleLoop, PriorityNormal, 2*time.Hour, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		r2Loop.Add(1)
		return nil
	}))
	_ = s2.Register(NewBaseRoutine("cross_keepalive", "system", ScheduleLoop, PriorityHigh, 20*time.Second, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		r2Sys.Add(1)
		return nil
	}))

	restored := store2.RestoreRole("s1-test", s2)
	if restored != 4 {
		t.Fatalf("expected 4 restored non-system routines, got %d", restored)
	}

	// 未启动调度器前即已 0 秒恢复准确快照
	if snap, _ := s2.GetRoutineSnapshot("daily_sign_in"); snap.Status != StatusCompleted || snap.Progress == nil || len(snap.Progress.Items) != 1 {
		t.Fatalf("restored daily_sign_in mismatch: %+v", snap)
	}
	if snap, _ := s2.GetRoutineSnapshot("saint_practice"); snap.Status != StatusNotOpen || snap.FunctionID != 165 {
		t.Fatalf("restored saint_practice mismatch: %+v", snap)
	}
	if snap, _ := s2.GetRoutineSnapshot("world_boss"); snap.Status != StatusEnded {
		t.Fatalf("restored world_boss mismatch: %+v", snap)
	}
	if snap, _ := s2.GetRoutineSnapshot("herb_garden"); snap.Status != StatusWaitingNext || snap.RunCount != 1 {
		t.Fatalf("restored herb_garden mismatch: %+v", snap)
	}

	// 启动调度器短跑 120ms：system 保活应立即执行，而当日已完成/未开放/已终结/未到期的循环任务都不应重复空跑
	ctx2, cancel2 := context.WithCancel(context.Background())
	_ = s2.Start(ctx2)
	time.Sleep(120 * time.Millisecond)
	cancel2()
	s2.Stop()

	if r2Sys.Load() == 0 {
		t.Error("expected system routine cross_keepalive to run immediately on restart")
	}
	if r2Daily.Load() != 0 || r2NotOpen.Load() != 0 || r2Ended.Load() != 0 || r2Loop.Load() != 0 {
		t.Errorf("expected 0 redundant reruns after same-day restore, got daily=%d notOpen=%d ended=%d loop=%d",
			r2Daily.Load(), r2NotOpen.Load(), r2Ended.Load(), r2Loop.Load())
	}

	// 跨零点（次日 00:05）重启：缓存自动失效，恢复数为 0，全部回到 queued 准备新一天执行
	tomorrow := nowReal.AddDate(0, 0, 1)
	curNow = time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 5, 0, 0, nowReal.Location())
	store3 := newDailyStateStoreWithClock(path, clock)
	defer store3.Close()
	s3 := NewRoleScheduler("s1-test", nil, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	_ = s3.Register(NewBaseRoutine("daily_sign_in", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		return nil
	}))
	if got := store3.RestoreRole("s1-test", s3); got != 0 {
		t.Fatalf("expected 0 restored across midnight, got %d", got)
	}
	if snap, _ := s3.GetRoutineSnapshot("daily_sign_in"); snap.Status != StatusQueued {
		t.Fatalf("expected queued after cross-midnight reset, got %q", snap.Status)
	}
}

func TestDailyStateStore_LevelUpInvalidatesNotOpenOnly(t *testing.T) {
	c1, c2 := net.Pipe()
	t.Cleanup(func() {
		_ = c1.Close()
		_ = c2.Close()
	})
	go func() {
		for {
			if _, err := protocol.ReadPacket(c2); err != nil {
				return
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "s1-lvup",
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

	// 模拟已同步等级为 151（高于缓存时的 150）
	sess.UpdatePlayerState(func(ps *client.PlayerState) {
		ps.Level = 151
	})
	// 通过握手标记同步完成：若无公开 setter，验证未 synced 不误触发，synced 通过 RestoreDailyState 直接测试升级前/后逻辑
	now := time.Now()
	s := NewRoleScheduler("s1-lvup", sess, NewJitter(JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	_ = s.Register(NewBaseRoutine("saint_practice", "daily", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		return nil
	}))
	_ = s.Register(NewBaseRoutine("world_boss", "pvp", ScheduleCron, PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *Jitter) error {
		return nil
	}))

	restored := s.RestoreDailyState(&RoleDailyStateDisk{
		Level: 150,
		Routines: map[string]PersistedRoutineState{
			"saint_practice": {Status: StatusNotOpen, Reason: "功能未开放", LastRunAt: now, RunCount: 1},
			"world_boss":     {Status: StatusEnded, Reason: "功能已终结", LastRunAt: now, RunCount: 1},
		},
	}, now)
	if restored != 2 {
		t.Fatalf("expected 2 restored, got %d", restored)
	}
	if snap, _ := s.GetRoutineSnapshot("saint_practice"); snap.Status != StatusNotOpen {
		t.Fatalf("before sync expected not_open, got %q", snap.Status)
	}
	if snap, _ := s.GetRoutineSnapshot("world_boss"); snap.Status != StatusEnded {
		t.Fatalf("expected ended, got %q", snap.Status)
	}
	// 角色等级从 150 升至 151：仅 not_open 应失效重探（转为 queued），ended 保持不变
	if inv := s.invalidateNotOpenForLevel(151); inv != 1 {
		t.Fatalf("expected 1 invalidated not_open routine on level up, got %d", inv)
	}
	if snap, _ := s.GetRoutineSnapshot("saint_practice"); snap.Status != StatusQueued {
		t.Fatalf("after level up expected saint_practice queued, got %q", snap.Status)
	}
	if snap, _ := s.GetRoutineSnapshot("world_boss"); snap.Status != StatusEnded {
		t.Fatalf("after level up expected world_boss still ended, got %q", snap.Status)
	}
}
