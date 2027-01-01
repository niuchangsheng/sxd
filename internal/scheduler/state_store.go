package scheduler

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	routineStateDiskVersion  = 1
	routineStateDebounce     = 3 * time.Second
	routineStateMaxFlushWait = 10 * time.Second
)

// PersistedRoutineState 单角色单玩法的当日持久化运行态快照（按 YYYY-MM-DD 自动失效）。
type PersistedRoutineState struct {
	Status         string           `json:"status"`
	Reason         string           `json:"reason,omitempty"`
	LastRunAt      time.Time        `json:"last_run_at,omitempty"`
	LastDurationMs int64            `json:"last_duration_ms,omitempty"`
	NextRunAt      time.Time        `json:"next_run_at,omitempty"`
	CoolingUntil   time.Time        `json:"cooling_until,omitempty"`
	HoldUntil      time.Time        `json:"hold_until,omitempty"`
	RunCount       int              `json:"run_count,omitempty"`
	InferredFuncID int32            `json:"inferred_func_id,omitempty"`
	Progress       *RoutineProgress `json:"progress,omitempty"`
}

// RoleDailyStateDisk 单个角色的当日玩法状态集合。
type RoleDailyStateDisk struct {
	Level    int                              `json:"level,omitempty"`
	Routines map[string]PersistedRoutineState `json:"routines"`
}

// RoutineDailyStateDisk 节点级的当日玩法运行状态磁盘结构（按本地 YYYY-MM-DD 隔离，跨零点自动失效）。
type RoutineDailyStateDisk struct {
	Version   int                            `json:"version"`
	Date      string                         `json:"date"`
	UpdatedAt time.Time                      `json:"updated_at"`
	Roles     map[string]*RoleDailyStateDisk `json:"roles"`
}

// DailyStateStore 负责将各角色当日的玩法状态（completed / not_open / ended / cooling / waiting_next / progress / inferredFuncID）
// 轻量落盘到 data/runtime/routine_state_<node>.json，并在重启时同日恢复、跨零点自动失效。
type DailyStateStore struct {
	mu         sync.Mutex
	path       string
	nowFunc    func() time.Time
	date       string
	roles      map[string]*RoleDailyStateDisk
	schedulers map[string]*RoleScheduler

	debounceCh chan struct{}
	stopCh     chan struct{}
	doneCh     chan struct{}
	closeOnce  sync.Once
	loopActive bool
}

// NewDailyStateStore 创建按天隔离的玩法状态持久化存储，并自动加载同日磁盘缓存。
func NewDailyStateStore(path string) *DailyStateStore {
	return newDailyStateStoreWithClock(path, time.Now)
}

func newDailyStateStoreWithClock(path string, nowFn func() time.Time) *DailyStateStore {
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	s := &DailyStateStore{
		path:       strings.TrimSpace(path),
		nowFunc:    nowFn,
		date:       localDateKey(now),
		roles:      make(map[string]*RoleDailyStateDisk),
		schedulers: make(map[string]*RoleScheduler),
		debounceCh: make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
	}
	if s.path != "" {
		s.loadFromDiskLocked(now)
		s.loopActive = true
		go s.flushLoop()
	}
	return s
}

func localDateKey(t time.Time) string {
	return t.Local().Format("2006-01-02")
}

func isSameLocalDay(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return false
	}
	al, bl := a.Local(), b.Local()
	return al.Year() == bl.Year() && al.YearDay() == bl.YearDay()
}

func maxTime(ts ...time.Time) time.Time {
	var best time.Time
	for _, t := range ts {
		if t.After(best) {
			best = t
		}
	}
	return best
}

func isTransientCoolingReason(reason string) bool {
	r := strings.TrimSpace(reason)
	return r == "已停止挂机，恢复后继续" ||
		r == "等待会话重连后重试" ||
		r == "进程重启中断，重启后继续" ||
		r == "任务执行被取消，等待重试" ||
		strings.Contains(r, "context canceled")
}

func (s *DailyStateStore) now() time.Time {
	if s != nil && s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

func (s *DailyStateStore) loadFromDiskLocked(now time.Time) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var disk RoutineDailyStateDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		slog.Warn("读取玩法当日状态缓存失败，将重新初始化", "path", s.path, "error", err)
		return
	}
	today := localDateKey(now)
	if disk.Version != routineStateDiskVersion || disk.Date != today {
		slog.Info("玩法状态缓存已跨日或版本不匹配，自动按新一日重置",
			"path", s.path, "cached_date", disk.Date, "today", today)
		return
	}
	if disk.Roles != nil {
		s.roles = disk.Roles
	}
	s.date = today
}

// BindRole 登记角色调度器并绑定双向通知关系。
func (s *DailyStateStore) BindRole(roleID string, sched *RoleScheduler) {
	if s == nil || sched == nil || roleID == "" {
		return
	}
	s.mu.Lock()
	s.schedulers[roleID] = sched
	s.mu.Unlock()
	sched.setStateStore(s)
}

// UnbindRole 移除已注销角色的调度器引用。
func (s *DailyStateStore) UnbindRole(roleID string) {
	if s == nil || roleID == "" {
		return
	}
	s.mu.Lock()
	delete(s.schedulers, roleID)
	s.mu.Unlock()
}

// RestoreRole 将同日磁盘缓存恢复到角色调度器中，返回成功恢复的玩法数量。
func (s *DailyStateStore) RestoreRole(roleID string, sched *RoleScheduler) int {
	if s == nil || sched == nil || roleID == "" {
		return 0
	}
	s.BindRole(roleID, sched)

	now := s.now()
	today := localDateKey(now)

	s.mu.Lock()
	if s.date != today {
		s.date = today
		s.roles = make(map[string]*RoleDailyStateDisk)
		s.mu.Unlock()
		return 0
	}
	roleDisk := cloneRoleDailyState(s.roles[roleID])
	s.mu.Unlock()

	if roleDisk == nil || len(roleDisk.Routines) == 0 {
		return 0
	}
	return sched.RestoreDailyState(roleDisk, now)
}

func cloneRoleDailyState(src *RoleDailyStateDisk) *RoleDailyStateDisk {
	if src == nil {
		return nil
	}
	cp := &RoleDailyStateDisk{
		Level:    src.Level,
		Routines: make(map[string]PersistedRoutineState, len(src.Routines)),
	}
	for k, v := range src.Routines {
		v.Progress = v.Progress.Clone()
		cp.Routines[k] = v
	}
	return cp
}

// MarkDirty 标记有角色玩法状态变更，触发异步合并落盘。
func (s *DailyStateStore) MarkDirty(_ string) {
	if s == nil || s.path == "" {
		return
	}
	select {
	case s.debounceCh <- struct{}{}:
	default:
	}
}

func (s *DailyStateStore) flushLoop() {
	defer close(s.doneCh)
	var debounceTimer *time.Timer
	var maxTimer *time.Timer
	var debounceC <-chan time.Time
	var maxC <-chan time.Time

	stopTimers := func() {
		if debounceTimer != nil {
			if !debounceTimer.Stop() {
				select {
				case <-debounceTimer.C:
				default:
				}
			}
			debounceTimer = nil
			debounceC = nil
		}
		if maxTimer != nil {
			if !maxTimer.Stop() {
				select {
				case <-maxTimer.C:
				default:
				}
			}
			maxTimer = nil
			maxC = nil
		}
	}

	for {
		select {
		case <-s.stopCh:
			stopTimers()
			return
		case <-s.debounceCh:
			if debounceTimer == nil {
				debounceTimer = time.NewTimer(routineStateDebounce)
				debounceC = debounceTimer.C
			} else {
				if !debounceTimer.Stop() {
					select {
					case <-debounceTimer.C:
					default:
					}
				}
				debounceTimer.Reset(routineStateDebounce)
			}
			if maxTimer == nil {
				maxTimer = time.NewTimer(routineStateMaxFlushWait)
				maxC = maxTimer.C
			}
		case <-debounceC:
			stopTimers()
			if err := s.Flush(); err != nil {
				slog.Warn("持久化玩法当日状态失败", "path", s.path, "error", err)
			}
		case <-maxC:
			stopTimers()
			if err := s.Flush(); err != nil {
				slog.Warn("持久化玩法当日状态失败", "path", s.path, "error", err)
			}
		}
	}
}

// Flush 立即同步收集所有绑定角色调度器的当日状态并原子写入磁盘。
func (s *DailyStateStore) Flush() error {
	if s == nil || s.path == "" {
		return nil
	}
	now := s.now()
	today := localDateKey(now)

	// 先复制 scheduler 指针映射，避免在持有 s.mu 期间获取 RoleScheduler.itemsMu 造成锁序冲突。
	s.mu.Lock()
	schedCopy := make(map[string]*RoleScheduler, len(s.schedulers))
	for rid, sched := range s.schedulers {
		schedCopy[rid] = sched
	}
	s.mu.Unlock()

	exported := make(map[string]*RoleDailyStateDisk, len(schedCopy))
	for rid, sched := range schedCopy {
		if st := sched.ExportDailyState(now); st != nil && (len(st.Routines) > 0 || st.Level > 0) {
			exported[rid] = st
		}
	}

	s.mu.Lock()
	if s.date != today {
		s.date = today
		s.roles = make(map[string]*RoleDailyStateDisk)
	}
	for rid, st := range exported {
		s.roles[rid] = st
	}
	disk := RoutineDailyStateDisk{
		Version:   routineStateDiskVersion,
		Date:      today,
		UpdatedAt: now,
		Roles:     make(map[string]*RoleDailyStateDisk, len(s.roles)),
	}
	for rid, st := range s.roles {
		disk.Roles[rid] = cloneRoleDailyState(st)
	}
	s.mu.Unlock()

	if len(disk.Roles) == 0 {
		if _, statErr := os.Stat(s.path); os.IsNotExist(statErr) {
			return nil
		}
	}

	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Close 优雅停止后台合并落盘协程并执行一次最终同步落盘（幂等）。
func (s *DailyStateStore) Close() error {
	if s == nil {
		return nil
	}
	var flushErr error
	s.closeOnce.Do(func() {
		if s.loopActive {
			close(s.stopCh)
			<-s.doneCh
		}
		flushErr = s.Flush()
	})
	return flushErr
}

// ExportDailyState 导出该角色当日有持久化价值的玩法运行态（供 DailyStateStore 落盘）。
func (s *RoleScheduler) ExportDailyState(now time.Time) *RoleDailyStateDisk {
	s.itemsMu.RLock()
	level := s.restoredLevel
	sess := s.session
	if sess != nil && sess.PlayerStateSynced() {
		if lv := sess.GetPlayerState().Level; lv > 0 {
			level = lv
		}
	}

	out := &RoleDailyStateDisk{
		Level:    level,
		Routines: make(map[string]PersistedRoutineState),
	}

	for _, it := range s.items {
		if it == nil || it.routine == nil || isSystemRoutine(it.routine) {
			continue
		}
		name := it.routine.Name()
		cd := it.coolingUntil
		if it.holdUntil.After(cd) {
			cd = it.holdUntil
		}

		// 推断并标准化待落盘状态
		status := it.lastStatus
		reason := it.lastReason
		if it.running {
			// 重启后不会保留执行中状态，仅保留既有进度与计数
			status = StatusQueued
		} else if status == StatusQuarantined {
			// 断线/隔离状态随新连接自动清零，不跨重启持久化
			continue
		} else if status == StatusCooling && isTransientCoolingReason(reason) {
			// 暂停挂机 / 断线重连属于瞬态冷却，不带入下次重启
			status = StatusQueued
			reason = ""
			cd = time.Time{}
		}

		// 融合会话零发包缓存（例如从未运行但已通过等级门槛或 0/6、127/0 判定的玩法）
		if status == "" || status == StatusQueued || status == StatusReady {
			var funcID, minLv int32
			if br, ok := it.routine.(*BaseRoutine); ok {
				funcID = br.FunctionID()
				minLv = br.MinLevel()
			} else if fi, ok := it.routine.(interface{ FunctionID() int32 }); ok {
				funcID = fi.FunctionID()
			}
			if funcID == 0 {
				funcID = it.inferredFuncID
			}
			if sess != nil {
				if funcID > 0 {
					if ended, known := sess.CachedFunctionEnded(funcID); known && ended {
						status = StatusEnded
						reason = "服务端已标记功能终结（无需继续执行）"
					}
				}
				if status != StatusEnded && minLv > 0 && level > 0 && int32(level) < minLv {
					status = StatusNotOpen
					reason = "角色等级未达开放门槛"
				}
				if status != StatusEnded && status != StatusNotOpen && funcID > 0 {
					if open, known := sess.CachedFunctionOpen(funcID); known && !open {
						status = StatusNotOpen
						reason = "功能尚未开放"
					}
				}
			}
		}

		if status == "" || status == StatusReady {
			if it.runCount > 0 && !it.nextRun.IsZero() && it.nextRun.After(now) {
				status = StatusWaitingNext
			} else {
				status = StatusQueued
			}
		}

		// 判断该条目是否具有当日持久化价值
		hasDurableSemantic := status == StatusCompleted || status == StatusNotOpen || status == StatusEnded
		hasActiveWait := (!cd.IsZero() && cd.After(now)) || (it.runCount > 0 && !it.nextRun.IsZero() && it.nextRun.After(now))
		ranToday := isSameLocalDay(it.lastRun, now)
		if !hasDurableSemantic && !hasActiveWait && !ranToday && it.progress == nil && it.inferredFuncID == 0 {
			continue
		}
		// 若为昨日遗留且已无未来等待窗口，不再写入今日缓存
		if !ranToday && !hasActiveWait && status != StatusNotOpen && status != StatusEnded {
			continue
		}

		nextRunAt := it.nextRun
		if status == StatusQueued {
			nextRunAt = time.Time{}
		}
		entry := PersistedRoutineState{
			Status:         status,
			Reason:         reason,
			LastRunAt:      it.lastRun,
			LastDurationMs: it.lastDuration.Milliseconds(),
			NextRunAt:      nextRunAt,
			RunCount:       it.runCount,
			InferredFuncID: it.inferredFuncID,
			Progress:       it.progress.Clone(),
		}
		if !it.coolingUntil.IsZero() && it.coolingUntil.After(now) && !isTransientCoolingReason(it.lastReason) {
			entry.CoolingUntil = it.coolingUntil
		}
		if !it.holdUntil.IsZero() && it.holdUntil.After(now) && !isTransientCoolingReason(it.lastReason) {
			entry.HoldUntil = it.holdUntil
		}
		out.Routines[name] = entry
	}
	s.itemsMu.RUnlock()
	return out
}

// RestoreDailyState 将同日持久化的玩法状态恢复到当前调度器中。
func (s *RoleScheduler) RestoreDailyState(saved *RoleDailyStateDisk, now time.Time) int {
	if saved == nil || len(saved.Routines) == 0 {
		return 0
	}
	dailyReset := NextDailyReset(now)

	s.itemsMu.Lock()
	defer s.itemsMu.Unlock()

	if saved.Level > 0 {
		s.restoredLevel = saved.Level
	}
	restored := 0
	for _, it := range s.items {
		if it == nil || it.routine == nil || isSystemRoutine(it.routine) {
			continue
		}
		st, ok := saved.Routines[it.routine.Name()]
		if !ok {
			continue
		}
		if st.Status == StatusQuarantined {
			continue
		}

		it.lastRun = st.LastRunAt
		if st.LastDurationMs > 0 {
			it.lastDuration = time.Duration(st.LastDurationMs) * time.Millisecond
		}
		it.runCount = st.RunCount
		it.lastReason = st.Reason
		if st.InferredFuncID > 0 {
			it.inferredFuncID = st.InferredFuncID
		}
		if st.Progress != nil {
			it.progress = st.Progress.Clone()
		}

		isCron := false
		if det, ok := it.routine.(DetailedRoutine); ok && det.ScheduleType() == ScheduleCron {
			isCron = true
		}

		switch st.Status {
		case StatusCompleted:
			it.lastStatus = StatusCompleted
			if st.CoolingUntil.After(now) {
				it.coolingUntil = st.CoolingUntil
			}
			if st.HoldUntil.After(now) {
				it.holdUntil = st.HoldUntil
			}
			wake := maxTime(st.HoldUntil, st.CoolingUntil, st.NextRunAt)
			if wake.After(now) {
				it.nextRun = wake
			} else if isCron && isSameLocalDay(st.LastRunAt, now) {
				it.nextRun = dailyReset
			} else {
				it.nextRun = now
			}

		case StatusNotOpen, StatusEnded:
			it.lastStatus = st.Status
			hold := maxTime(st.HoldUntil, dailyReset)
			it.holdUntil = hold
			it.coolingUntil = maxTime(st.CoolingUntil, hold)
			it.nextRun = maxTime(st.NextRunAt, hold)

		case StatusWaitingResource, StatusCooling:
			if isTransientCoolingReason(st.Reason) {
				it.lastStatus = StatusQueued
				it.lastReason = ""
				it.coolingUntil = time.Time{}
				it.holdUntil = time.Time{}
				it.nextRun = now
			} else {
				it.lastStatus = st.Status
				if st.CoolingUntil.After(now) {
					it.coolingUntil = st.CoolingUntil
				}
				if st.HoldUntil.After(now) {
					it.holdUntil = st.HoldUntil
				}
				wake := maxTime(st.HoldUntil, st.CoolingUntil, st.NextRunAt)
				if wake.After(now) {
					it.nextRun = wake
				} else {
					it.nextRun = now
				}
			}

		case StatusWaitingNext, StatusReady:
			it.lastStatus = StatusWaitingNext
			if st.NextRunAt.After(now) && it.routine.Interval() > 0 {
				it.nextRun = st.NextRunAt
			} else {
				it.nextRun = now
			}

		default:
			it.lastStatus = StatusQueued
			it.nextRun = now
		}

		restored++
	}
	return restored
}

// maybeInvalidateNotOpenOnLevelUp 在检测到角色升级时自动失效当日缓存的 not_open 挂起，
// 确保新解锁的高等级玩法可以立刻投入调度，而不影响已终结 (ended) 玩法。
func (s *RoleScheduler) maybeInvalidateNotOpenOnLevelUp() {
	if s.session == nil || !s.session.PlayerStateSynced() {
		return
	}
	s.invalidateNotOpenForLevel(s.session.GetPlayerState().Level)
}

func (s *RoleScheduler) invalidateNotOpenForLevel(curLv int) int {
	if curLv <= 0 {
		return 0
	}

	s.itemsMu.RLock()
	prevLv := s.restoredLevel
	s.itemsMu.RUnlock()

	if prevLv > 0 && curLv <= prevLv {
		return 0
	}

	now := time.Now()
	invalidated := 0
	s.itemsMu.Lock()
	if s.restoredLevel <= 0 {
		s.restoredLevel = curLv
		s.itemsMu.Unlock()
		return 0
	}
	if curLv <= s.restoredLevel {
		s.itemsMu.Unlock()
		return 0
	}
	oldLv := s.restoredLevel
	s.restoredLevel = curLv
	for _, it := range s.items {
		if it != nil && it.lastStatus == StatusNotOpen && !it.disabled {
			it.lastStatus = ""
			it.lastReason = ""
			it.holdUntil = time.Time{}
			it.coolingUntil = time.Time{}
			it.nextRun = now
			invalidated++
		}
	}
	s.itemsMu.Unlock()

	if invalidated > 0 {
		slog.Info("检测到角色升级，已失效当日未开放玩法缓存并重新探测",
			"role_id", s.roleID, "old_level", oldLv, "new_level", curLv, "invalidated", invalidated)
		s.notifyWake()
		s.notifyStateDirty()
	}
	return invalidated
}
