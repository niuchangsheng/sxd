package app

import (
	"fmt"
	"sync"
	"time"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/routines"
	"sxd-pie-ng/internal/scheduler"
	"sxd-pie-ng/internal/web"
)

type roleRoutineState struct {
	roleID   string
	serverID string
	enabled  map[string]bool
	sched    *scheduler.RoleScheduler
	factory  *routines.RegistryFactory
}

// RoutineManager 管理按角色隔离的玩法开关、手动单次触发以及可选 YAML 持久化。
// 实现 web.RoutineProvider、web.RoutineTrigger、web.RoutinePersister 接口。
type RoutineManager struct {
	mu         sync.RWMutex
	base       map[string]bool
	roles      map[string]*roleRoutineState
	order      []string
	configPath string
}

// NewRoutineManager 创建玩法开关管理器。
func NewRoutineManager(base map[string]bool) *RoutineManager {
	rm := &RoutineManager{
		base:  make(map[string]bool, len(base)),
		roles: make(map[string]*roleRoutineState),
	}
	for k, v := range base {
		rm.base[k] = v
	}
	return rm
}

// SetConfigPath 绑定可选配置文件路径，用于 persist=true 时将开关写回 YAML。
func (rm *RoutineManager) SetConfigPath(path string) {
	rm.mu.Lock()
	rm.configPath = path
	rm.mu.Unlock()
}

// RegisterRole 登记一个已装配调度器的角色及其生效开关。
func (rm *RoutineManager) RegisterRole(
	roleID, serverID string,
	sched *scheduler.RoleScheduler,
	enabled map[string]bool,
	factory *routines.RegistryFactory,
) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	if _, exists := rm.roles[roleID]; exists {
		return
	}
	copied := make(map[string]bool, len(enabled))
	for k, v := range enabled {
		copied[k] = v
	}
	rm.roles[roleID] = &roleRoutineState{
		roleID:   roleID,
		serverID: serverID,
		enabled:  copied,
		sched:    sched,
		factory:  factory,
	}
	rm.order = append(rm.order, roleID)
}

// ListRoutines 返回玩法状态。roleID 为空时返回聚合视图，并在 Roles 中给出各角色明细。
func (rm *RoutineManager) ListRoutines(roleID string) []web.RoutineStatus {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	defs := routines.GetAllDefinitions()
	now := time.Now()
	if roleID != "" {
		st := rm.roles[roleID]
		if st == nil {
			return []web.RoutineStatus{}
		}
		res := make([]web.RoutineStatus, 0, len(defs))
		for _, d := range defs {
			enabled := routineEnabled(st, d)
			rr := buildRoleRoutineStatus(st, d.ID, enabled, now)
			res = append(res, web.RoutineStatus{
				ID:             d.ID,
				Name:           d.Name,
				Domain:         d.Domain,
				Schedule:       d.Schedule.String(),
				Description:    d.Description,
				Enabled:        enabled,
				State:          rr.State,
				Status:         rr.Status,
				Reason:         rr.Reason,
				Running:        rr.Running,
				LastRunAt:      rr.LastRunAt,
				LastDurationMs: rr.LastDurationMs,
				NextRunAt:      rr.NextRunAt,
				CoolingUntil:   rr.CoolingUntil,
				RunCount:       rr.RunCount,
				Progress:       rr.Progress,
			})
		}
		return res
	}

	res := make([]web.RoutineStatus, 0, len(defs))
	for _, d := range defs {
		enabledAny := false
		state := "Disabled"
		status := scheduler.StatusDisabled
		reason := "已停用"
		runningAny := false
		cooling := ""
		lastRun := ""
		lastDurMs := int64(0)
		nextRun := ""
		totalRuns := 0
		var bestProgress *web.RoutineProgressInfo
		bestRank := 0
		roleStates := make([]web.RoleRoutineStatus, 0, len(rm.order))

		for _, rid := range rm.order {
			st := rm.roles[rid]
			enabled := routineEnabled(st, d)
			rr := buildRoleRoutineStatus(st, d.ID, enabled, now)
			if enabled {
				enabledAny = true
			}
			if rr.Running {
				runningAny = true
			}
			totalRuns += rr.RunCount
			if rr.State == "Cooling" && cooling == "" {
				state = "Cooling"
				cooling = rr.CoolingUntil
			} else if rr.State == "Active" && state != "Cooling" {
				state = "Active"
			}
			rank := routineStatusRank(rr.Status)
			prefer := rank > bestRank || (rank == bestRank && bestProgress == nil && rr.Progress != nil)
			if prefer {
				bestRank = rank
				status = rr.Status
				reason = rr.Reason
				lastRun = rr.LastRunAt
				lastDurMs = rr.LastDurationMs
				nextRun = rr.NextRunAt
				if rr.CoolingUntil != "" {
					cooling = rr.CoolingUntil
				}
				bestProgress = rr.Progress
			}
			roleStates = append(roleStates, rr)
		}

		if len(rm.order) == 0 {
			if v, ok := rm.base[d.ID]; ok {
				enabledAny = v
			} else {
				enabledAny = d.DefaultOn
			}
			if enabledAny {
				state = "Active"
				status = scheduler.StatusReady
				reason = ""
			}
		}

		res = append(res, web.RoutineStatus{
			ID:             d.ID,
			Name:           d.Name,
			Domain:         d.Domain,
			Schedule:       d.Schedule.String(),
			Description:    d.Description,
			Enabled:        enabledAny,
			State:          state,
			Status:         status,
			Reason:         reason,
			Running:        runningAny,
			LastRunAt:      lastRun,
			LastDurationMs: lastDurMs,
			NextRunAt:      nextRun,
			CoolingUntil:   cooling,
			RunCount:       totalRuns,
			Progress:       bestProgress,
			Roles:          roleStates,
		})
	}
	return res
}

// ToggleRoutine 切换玩法开关。roleID 为空时对所有角色生效。
func (rm *RoutineManager) ToggleRoutine(roleID, id string, enabled bool) error {
	if id == "" {
		return fmt.Errorf("routine id 不能为空")
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()

	if roleID != "" {
		st, ok := rm.roles[roleID]
		if !ok {
			return fmt.Errorf("未知角色 %q", roleID)
		}
		rm.applyToggleLocked(st, id, enabled)
		return nil
	}

	rm.base[id] = enabled
	for _, rid := range rm.order {
		rm.applyToggleLocked(rm.roles[rid], id, enabled)
	}
	return nil
}

// ToggleRoutineWithPersist 切换玩法开关，并在 persist=true 且已配置 configPath 时原子落盘至 YAML。
func (rm *RoutineManager) ToggleRoutineWithPersist(roleID, id string, enabled, persist bool) error {
	if err := rm.ToggleRoutine(roleID, id, enabled); err != nil {
		return err
	}
	if !persist {
		return nil
	}
	rm.mu.RLock()
	cfgPath := rm.configPath
	var serverID string
	if roleID != "" {
		if st, ok := rm.roles[roleID]; ok {
			serverID = st.serverID
		}
	}
	rm.mu.RUnlock()

	if cfgPath == "" {
		return fmt.Errorf("当前节点运行于纯内存配置模式，无法持久化写入配置文件")
	}
	return config.UpdateRoutineToggleInFile(cfgPath, serverID, id, enabled)
}

// TriggerRoutine 手动立即触发指定角色上的单个玩法（清除冷却并入队执行）。
func (rm *RoutineManager) TriggerRoutine(roleID, id string) error {
	if roleID == "" {
		return fmt.Errorf("role_id 不能为空")
	}
	if id == "" {
		return fmt.Errorf("routine id 不能为空")
	}

	rm.mu.Lock()
	st, ok := rm.roles[roleID]
	if !ok {
		rm.mu.Unlock()
		return fmt.Errorf("未知角色 %q", roleID)
	}
	sched := st.sched
	enabled := st.enabled[id]
	if sched == nil {
		rm.mu.Unlock()
		return fmt.Errorf("角色 %q 调度器未就绪", roleID)
	}
	if _, _, _, found := sched.GetRoutineState(id); !found && enabled && st.factory != nil {
		if rt := st.factory.CreateRoutine(id); rt != nil {
			if err := sched.Register(rt); err == nil {
				_ = sched.SetRoutineEnabled(id, true)
			}
		}
	}
	rm.mu.Unlock()

	if sched.TriggerRoutine(id) {
		return nil
	}
	if _, _, _, found := sched.GetRoutineState(id); !found {
		return fmt.Errorf("玩法 %q 当前未注册或未启用，请先开启开关后再触发", id)
	}
	if !enabled {
		return fmt.Errorf("玩法 %q 当前处于禁用状态，请先开启开关后再触发", id)
	}
	return fmt.Errorf("触发玩法 %q 失败", id)
}

// ApplyPreset 应用预设。roleID 为空时对所有角色生效。
func (rm *RoutineManager) ApplyPreset(roleID, preset string) error {
	defs := routines.GetAllDefinitions()

	valueFor := func(d routines.RoutineDefinition) (bool, error) {
		switch preset {
		case "all":
			return true, nil
		case "none":
			return false, nil
		case "recommended":
			return d.DefaultOn, nil
		default:
			return false, fmt.Errorf("未知预设 %q", preset)
		}
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()

	if roleID != "" {
		st, ok := rm.roles[roleID]
		if !ok {
			return fmt.Errorf("未知角色 %q", roleID)
		}
		for _, d := range defs {
			v, err := valueFor(d)
			if err != nil {
				return err
			}
			rm.applyToggleLocked(st, d.ID, v)
		}
		return nil
	}

	for _, d := range defs {
		v, err := valueFor(d)
		if err != nil {
			return err
		}
		rm.base[d.ID] = v
		for _, rid := range rm.order {
			rm.applyToggleLocked(rm.roles[rid], d.ID, v)
		}
	}
	return nil
}

func (rm *RoutineManager) applyToggleLocked(st *roleRoutineState, id string, enabled bool) {
	st.enabled[id] = enabled
	if st.sched == nil {
		return
	}
	if st.sched.SetRoutineEnabled(id, enabled) {
		return
	}
	if !enabled || st.factory == nil {
		return
	}
	rt := st.factory.CreateRoutine(id)
	if rt == nil {
		return
	}
	if err := st.sched.Register(rt); err == nil {
		_ = st.sched.SetRoutineEnabled(id, true)
	}
}

func routineEnabled(st *roleRoutineState, d routines.RoutineDefinition) bool {
	if st == nil {
		return d.DefaultOn
	}
	if v, ok := st.enabled[d.ID]; ok {
		return v
	}
	return d.DefaultOn
}

func formatRoutineClock(t time.Time, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04:05")
	}
	return t.Format("01-02 15:04")
}

func routineStatusRank(status string) int {
	switch status {
	case scheduler.StatusRunning:
		return 9
	case scheduler.StatusQuarantined:
		return 8
	case scheduler.StatusWaitingResource:
		return 7
	case scheduler.StatusCooling:
		return 6
	case scheduler.StatusReady:
		return 5
	case scheduler.StatusCompleted:
		return 4
	case scheduler.StatusNotOpen:
		return 3
	case scheduler.StatusEnded:
		return 2
	default:
		return 1
	}
}

func toWebProgress(p *scheduler.RoutineProgress, now time.Time) *web.RoutineProgressInfo {
	if p == nil {
		return nil
	}
	info := &web.RoutineProgressInfo{
		StatusHint: p.StatusHint,
		Summary:    p.Summary,
		UpdatedAt:  formatRoutineClock(p.UpdatedAt, now),
	}
	if len(p.Items) > 0 {
		info.Items = make([]web.RoutineProgressItem, len(p.Items))
		for i, it := range p.Items {
			info.Items[i] = web.RoutineProgressItem{
				Key:    it.Key,
				Label:  it.Label,
				Status: it.Status,
				Detail: it.Detail,
			}
		}
	}
	return info
}

func buildRoleRoutineStatus(st *roleRoutineState, id string, enabled bool, now time.Time) web.RoleRoutineStatus {
	rr := web.RoleRoutineStatus{
		Enabled: enabled,
	}
	if st != nil {
		rr.RoleID = st.roleID
		rr.ServerID = st.serverID
	}
	if !enabled {
		rr.State = "Disabled"
		rr.Status = scheduler.StatusDisabled
		rr.Reason = "已停用"
		return rr
	}
	rr.State = "Active"
	rr.Status = scheduler.StatusReady
	if st == nil || st.sched == nil {
		return rr
	}
	snap, found := st.sched.GetRoutineSnapshot(id)
	if !found {
		return rr
	}
	rr.Status = snap.Status
	if rr.Status == "" {
		rr.Status = scheduler.StatusReady
	}
	rr.Reason = snap.Reason
	rr.Running = snap.Running
	rr.RunCount = snap.RunCount
	rr.LastDurationMs = snap.LastDurationMs
	rr.LastRunAt = formatRoutineClock(snap.LastRunAt, now)
	rr.NextRunAt = formatRoutineClock(snap.NextRunAt, now)
	if !snap.CoolingUntil.IsZero() && snap.CoolingUntil.After(now) {
		rr.CoolingUntil = formatRoutineClock(snap.CoolingUntil, now)
		rr.State = "Cooling"
	}
	rr.Progress = toWebProgress(snap.Progress, now)
	return rr
}
