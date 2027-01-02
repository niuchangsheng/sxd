package app

import (
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/qa"
	"sxd-pie-ng/internal/routines"
	"sxd-pie-ng/internal/scheduler"
	"sxd-pie-ng/internal/web"
)

type roleRoutineState struct {
	roleID   string
	serverID string
	enabled  map[string]bool
	sched    *scheduler.RoleScheduler
	factory     *routines.RegistryFactory
	shopSig        string
	shuilingSig    string
	anniversarySig string
	threeWorldSig  string
	strategySigs   map[string]string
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

// SetInitialConfig 用启动时的初始配置为已登记角色记录商店策略指纹，
// 便于后续 YAML 热保存时仅对商店配置真正发生变更的区服触发立即补买。
func (rm *RoutineManager) SetInitialConfig(cfg *config.Config) {
	if cfg == nil {
		return
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for _, st := range rm.roles {
		eff, err := cfg.EffectiveScheduler(st.serverID)
		if err != nil {
			eff = cfg.Scheduler
		}
		st.shopSig = shopConfigSignature(eff)
		st.shuilingSig = shuilingConfigSignature(eff)
		st.anniversarySig = anniversarySignInConfigSignature(eff)
		st.threeWorldSig = threeWorldConfigSignature(eff)
		st.strategySigs = tier1StrategySignatures(eff)
	}
}

// ReloadConfig 根据保存后的最新配置热重载所有运行中角色的玩法工厂、开关与策略参数。
// 若某区服的商店配置（清单或货币开关）发生变更且 shop 处于启用态，会立即解除冷却并唤醒补买，无需重启进程。
func (rm *RoutineManager) ReloadConfig(cfg *config.Config, qaEngine qa.Engine, dictRepo dictionary.Repository) {
	if cfg == nil {
		return
	}
	canaryByRole := make(map[string]bool)
	for _, acc := range cfg.Accounts {
		for _, role := range acc.Roles {
			rid := fmt.Sprintf("%s-%s", role.ServerID, role.RoleName)
			canaryByRole[rid] = role.Canary
		}
	}

	defs := routines.GetAllDefinitions()
	baseEnabled := BuildRoutineEnabledMap(cfg.Scheduler)

	rm.mu.Lock()
	defer rm.mu.Unlock()

	rm.base = baseEnabled
	factories := make(map[string]*routines.RegistryFactory)
	for _, rid := range rm.order {
		st := rm.roles[rid]
		if st == nil {
			continue
		}
		eff, err := cfg.EffectiveScheduler(st.serverID)
		if err != nil {
			slog.Warn("热重载区服覆盖配置合并失败，回退全局调度策略",
				"role_id", st.roleID, "server_id", st.serverID, "error", err)
			eff = cfg.Scheduler
		}

		factoryKey := strings.ToLower(st.serverID)
		newFactory := factories[factoryKey]
		if newFactory == nil {
			newFactory = NewRegistryFactory(eff, qaEngine, dictRepo)
			factories[factoryKey] = newFactory
		}

		newEnabled := BuildRoutineEnabledMap(eff)
		ApplyCanaryPolicy(newEnabled, eff.CanaryRoutines, canaryByRole[st.roleID])

		newShopSig := shopConfigSignature(eff)
		shopChanged := st.shopSig == "" || st.shopSig != newShopSig
		newShuilingSig := shuilingConfigSignature(eff)
		shuilingChanged := st.shuilingSig == "" || st.shuilingSig != newShuilingSig
		newAnnivSig := anniversarySignInConfigSignature(eff)
		annivChanged := st.anniversarySig == "" || st.anniversarySig != newAnnivSig
		newThreeWorldSig := threeWorldConfigSignature(eff)
		threeWorldChanged := st.threeWorldSig == "" || st.threeWorldSig != newThreeWorldSig
		newStrategySigs := tier1StrategySignatures(eff)
		strategyChanged := make(map[string]bool, len(newStrategySigs))
		for id, sig := range newStrategySigs {
			prev, ok := st.strategySigs[id]
			strategyChanged[id] = !ok || prev != sig
		}
		st.factory = newFactory
		st.shopSig = newShopSig
		st.shuilingSig = newShuilingSig
		st.anniversarySig = newAnnivSig
		st.threeWorldSig = newThreeWorldSig
		st.strategySigs = newStrategySigs

		for _, d := range defs {
			wantEnabled := d.DefaultOn
			if v, ok := newEnabled[d.ID]; ok {
				wantEnabled = v
			}
			if st.sched != nil {
				if _, _, _, found := st.sched.GetRoutineState(d.ID); found {
					if rt := newFactory.CreateRoutine(d.ID); rt != nil {
						resetCooldown := (wantEnabled && d.ID == "shop" && shopChanged) ||
							(wantEnabled && d.ID == "shuiling_invitation" && shuilingChanged) ||
							(wantEnabled && d.ID == "anniversary_sign_in" && annivChanged) ||
							(wantEnabled && d.ID == "three_world" && threeWorldChanged) ||
							(wantEnabled && strategyChanged[d.ID])
						st.sched.ReplaceRoutine(rt, resetCooldown)
					}
				}
			}
			rm.applyToggleLocked(st, d.ID, wantEnabled)
		}
		slog.Info("已热重载调度配置到运行中角色",
			"role_id", st.roleID,
			"server_id", st.serverID,
			"shop_retriggered", shopChanged && st.enabled["shop"],
		)
	}
}

func shopConfigSignature(eff config.SchedulerConfig) string {
	var b strings.Builder
	b.WriteString(strings.ToLower(strings.TrimSpace(eff.CurrencyMode)))
	b.WriteByte('|')
	for i, c := range eff.AllowedCurrencies {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strings.ToLower(strings.TrimSpace(c)))
	}
	b.WriteByte('|')
	for i, id := range eff.Shop.Items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(int64(id), 10))
	}
	return b.String()
}

func anniversarySignInConfigSignature(eff config.SchedulerConfig) string {
	c := eff.AnniversarySignIn
	return fmt.Sprintf("%t|%d|%d|%d|%d|%d",
		c.AutoStart, c.ScrapItemID, c.Tier1ItemID, c.Tier2ItemID, c.Tier3ItemID, c.Tier4ItemID,
	)
}

func threeWorldConfigSignature(eff config.SchedulerConfig) string {
	c := eff.ThreeWorld
	var b strings.Builder
	b.WriteString(c.EffectiveMode())
	b.WriteByte('|')
	b.WriteString(c.EffectivePreferElement())
	b.WriteByte('|')
	if c.EffectiveFallbackWhenFull() {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte('|')
	for _, tid := range c.ManualTowns {
		fmt.Fprintf(&b, "%d,", tid)
	}
	return b.String()
}

func boolPtrSig(p *bool) string {
	if p == nil {
		return "nil"
	}
	if *p {
		return "1"
	}
	return "0"
}

func tier1StrategySignatures(eff config.SchedulerConfig) map[string]string {
	// 1. 多宝山普通寻宝
	pgl := strings.ToLower(strings.TrimSpace(eff.PhantomGemLottery.Mountain))

	// 2. 粗铁淬炼池
	sp := strings.ToLower(strings.TrimSpace(eff.SpiritPool.RefineTarget))

	// 3. 天帝宝库自选
	var th strings.Builder
	th.WriteString(strings.ToLower(strings.TrimSpace(eff.TreasureHouse.SelectionMode)))
	th.WriteByte('|')
	fmt.Fprintf(&th, "%d|", eff.TreasureHouse.MaxDrawTimes)
	for _, id := range eff.TreasureHouse.PreferAwards {
		fmt.Fprintf(&th, "%d,", id)
	}
	th.WriteByte('|')
	for _, sel := range eff.TreasureHouse.ResolveSelections() {
		fmt.Fprintf(&th, "%d:%d,", sel.TierID, sel.ItemID)
	}

	// 4. 宗师修行试炼
	var mp strings.Builder
	for _, jid := range eff.MasterPractice.PracticeOrder {
		fmt.Fprintf(&mp, "%d,", jid)
	}
	fmt.Fprintf(&mp, "|%d|%d|%d|%s|%s|%s|%s",
		eff.MasterPractice.MaxStarsPerJob,
		eff.MasterPractice.MaxChallengesPerDay,
		eff.MasterPractice.MaxRetriesPerStar,
		boolPtrSig(eff.MasterPractice.AutoNormalizeDeploy),
		boolPtrSig(eff.MasterPractice.AllowSwitchStunt),
		boolPtrSig(eff.MasterPractice.AllowStepUp),
		boolPtrSig(eff.MasterPractice.SwitchJobOnFailure),
	)

	// 5. 六道轮回
	sr := fmt.Sprintf("%t|%t|%t|%d",
		eff.SixRealms.AutoReset,
		eff.SixRealms.AutoSellBlue,
		eff.SixRealms.AutoSellPurple,
		eff.SixRealms.MaxFloorRetries,
	)

	// 6. 西天取经护送
	pil := fmt.Sprintf("%s|%d|%d|%s",
		boolPtrSig(eff.Pilgrimage.AutoRob),
		eff.Pilgrimage.MaxRobAttempts,
		eff.Pilgrimage.MaxProbeTargets,
		boolPtrSig(eff.Pilgrimage.ForceSaintArea),
	)

	// 7. 周末修炼自选伙伴
	var wp strings.Builder
	wp.WriteString(boolPtrSig(eff.WeekendPractice.AutoFallback))
	wp.WriteByte('|')
	for _, id := range eff.WeekendPractice.PartnerRoleIDs {
		fmt.Fprintf(&wp, "%d,", id)
	}
	wp.WriteByte('|')
	for _, nm := range eff.WeekendPractice.PartnerNames {
		wp.WriteString(strings.TrimSpace(nm))
		wp.WriteByte(',')
	}

	// 8. 仙弈道争（自走棋）
	xy := fmt.Sprintf("%s|%d|%d|%t|%t|%d|%s",
		strings.ToLower(strings.TrimSpace(eff.XianYiDaoZheng.Mode)),
		eff.XianYiDaoZheng.MaxGamesPerRun,
		eff.XianYiDaoZheng.TargetWeekScore,
		eff.XianYiDaoZheng.PlayEndless,
		eff.XianYiDaoZheng.ContinueAfterWeekCap,
		eff.XianYiDaoZheng.CooldownMinutes,
		strings.ToLower(strings.TrimSpace(eff.XianYiDaoZheng.Priority)),
	)

	return map[string]string{
		"phantom_gem_lottery": pgl,
		"spirit_pool":         sp,
		"treasure_house":      th.String(),
		"master_practice":     mp.String(),
		"six_realms":          sr,
		"pilgrimage":          pil,
		"weekend_practice":    wp.String(),
		"xian_yi_dao_zheng":   xy,
	}
}

func shuilingConfigSignature(eff config.SchedulerConfig) string {
	var b strings.Builder
	items := eff.EffectiveShuilingItems()
	for i, id := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(int64(id), 10))
	}
	b.WriteByte('|')
	b.WriteString(strconv.FormatInt(int64(eff.ShuilingInvitation.MaxFavorability), 10))
	b.WriteByte('|')
	b.WriteString(strconv.FormatInt(eff.ShuilingInvitation.ReserveCount, 10))
	reserves := eff.EffectiveShuilingItemReserves()
	if len(reserves) > 0 {
		b.WriteByte('|')
		keys := make([]int32, 0, len(reserves))
		for k := range reserves {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.FormatInt(int64(k), 10))
			b.WriteByte('=')
			b.WriteString(strconv.FormatInt(reserves[k], 10))
		}
	}
	return b.String()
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
				Category:       d.Category,
				Cadence:        d.Cadence,
				WindowHint:     d.WindowHint,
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
		bestRunCount := -1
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
			rank := routineStatusRank(rr.Status)
			prefer := rank > bestRank ||
				(rank == bestRank && bestProgress == nil && rr.Progress != nil) ||
				(rank == bestRank && (bestProgress == nil) == (rr.Progress == nil) && rr.RunCount > bestRunCount)
			if prefer {
				bestRank = rank
				bestRunCount = rr.RunCount
				status = rr.Status
				reason = rr.Reason
				lastRun = rr.LastRunAt
				lastDurMs = rr.LastDurationMs
				nextRun = rr.NextRunAt
				cooling = rr.CoolingUntil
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
				status = scheduler.StatusQueued
				reason = ""
			}
		} else if !enabledAny {
			state = "Disabled"
		} else if cooling != "" {
			state = "Cooling"
		} else {
			state = "Active"
		}

		res = append(res, web.RoutineStatus{
			ID:             d.ID,
			Name:           d.Name,
			Domain:         d.Domain,
			Category:       d.Category,
			Cadence:        d.Cadence,
			WindowHint:     d.WindowHint,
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

// routineStatusRank 定义多角色聚合视图的状态展示优先级。
// 权重策略：执行中 / 异常 / 资源不足 > 今日已完结 > 等待下次 > 冷却等待 > 排队中 > 未开放 / 已终结 / 已停用，
// 避免某个角色尚未轮到首次执行（queued）把另一角色已经 completed 的状态和进度覆盖成「排队中」。
func routineStatusRank(status string) int {
	switch status {
	case scheduler.StatusRunning:
		return 10
	case scheduler.StatusQuarantined:
		return 9
	case scheduler.StatusWaitingResource:
		return 8
	case scheduler.StatusCompleted:
		return 7
	case scheduler.StatusWaitingNext:
		return 6
	case scheduler.StatusCooling:
		return 5
	case scheduler.StatusQueued, scheduler.StatusReady:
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
	rr.Status = scheduler.StatusQueued
	if st == nil || st.sched == nil {
		return rr
	}
	snap, found := st.sched.GetRoutineSnapshot(id)
	if !found {
		return rr
	}
	rr.Status = snap.Status
	if rr.Status == "" {
		rr.Status = scheduler.StatusQueued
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
