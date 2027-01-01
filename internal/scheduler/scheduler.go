// Package scheduler 提供拟人随机抖动任务调度引擎，协调各类日常活动任务的执行时机，防止风控异常。
//
// @author Ateng
// @since 2026-10-08
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
)

// sessionLostRetryInterval 例行任务执行中途会话断开后的短重试间隔。
//
// 断线并不代表玩法已完成：剩余次数需要尽快补做，而不是等下一次 Cron
// （2~4 小时）。调度器在会话非激活期间本来就不会拉起任务，因此该间隔
// 只会在会话恢复后生效。
//
// 2026-11-24 实机统计：服务端对主服会话约 225 秒强制断链，重连成功耗时
// 中位数 23 秒（主动重建）/ 76 秒（被动踢线），p90 约 111 秒。原先的 5 分钟
// 会让被打断的玩法白等 4 分钟以上；90 秒覆盖绝大多数重连窗口，且会话未
// 恢复时任务会在 BaseRoutine 前置检查处立即返回，不产生额外请求。
const sessionLostRetryInterval = 90 * time.Second

type scheduledItem struct {
	routine      ActivityRoutine
	nextRun      time.Time
	lastRun      time.Time
	coolingUntil time.Time
	// holdUntil 语义冷却/定点唤醒截止时间（CooldownError、次数耗尽、体力/背包熔断）。
	// TriggerBatch 定点批量唤醒不得在 holdUntil 之前把任务提前拉起，否则会丢弃
	// 「冷却结束再唤醒」「活动开启后再唤醒」的语义。
	holdUntil    time.Time
	runCount     int
	disabled     bool
	running      bool
	startedAt    time.Time
	lastDuration time.Duration
	lastStatus       string
	lastReason       string
	inferredFuncID   int32
	progress         *RoutineProgress
	pendingRetrigger bool
}

// RoleScheduler 为特定角色会话提供专属且隔离的任务调度器。
type RoleScheduler struct {
	roleID  string
	session *client.RoleSession
	jitter  *Jitter
	drops   *DropTracker

	items   []*scheduledItem
	itemsMu sync.RWMutex
	wakeCh  chan struct{}

	// lastContextKey/contextSwitches 记录调度层面的业务上下文切换，供观测与
	// 同优先级任务分组（减少跨模块切换）。受 itemsMu 保护。
	lastContextKey  string
	contextSwitches int

	// stateStore 可选当日运行态持久化存储；restoredLevel 记录最近已知角色等级用于升级失效 not_open 缓存。受 itemsMu 保护。
	stateStore    *DailyStateStore
	restoredLevel int

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	running bool
	stateMu sync.Mutex
}

// NewRoleScheduler 创建新的角色任务调度器。
func NewRoleScheduler(roleID string, session *client.RoleSession, jitter *Jitter) *RoleScheduler {
	if jitter == nil {
		jitter = NewJitter(JitterConfig{})
	}
	return &RoleScheduler{
		roleID:  roleID,
		session: session,
		jitter:  jitter,
		drops:   NewDropTracker(),
		items:   make([]*scheduledItem, 0),
		wakeCh:  make(chan struct{}, 1),
	}
}

// ContextSwitches 返回调度器统计的业务上下文切换次数（生命周期累计）。
func (s *RoleScheduler) ContextSwitches() int {
	s.itemsMu.RLock()
	defer s.itemsMu.RUnlock()
	return s.contextSwitches
}

// contextKeyRoutine 可选声明服务端业务上下文标识。
type contextKeyRoutine interface {
	ContextKey() string
}

func routineContextKey(r ActivityRoutine) string {
	if ck, ok := r.(contextKeyRoutine); ok {
		return ck.ContextKey()
	}
	return ""
}

// noteContextLocked 记录一次任务执行的上下文切换；调用方必须持有 itemsMu。
func (s *RoleScheduler) noteContextLocked(r ActivityRoutine) {
	key := routineContextKey(r)
	if key == "" {
		return
	}
	if s.lastContextKey != "" && key != s.lastContextKey {
		s.contextSwitches++
		slog.Debug("业务上下文切换", "role_id", s.roleID,
			"from", s.lastContextKey, "to", key, "switches", s.contextSwitches)
	}
	s.lastContextKey = key
}

// DropTracker 返回该角色调度器私有的连续静默丢包计数器。
func (s *RoleScheduler) DropTracker() *DropTracker {
	return s.drops
}

func (s *RoleScheduler) notifyWake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *RoleScheduler) setStateStore(store *DailyStateStore) {
	s.itemsMu.Lock()
	s.stateStore = store
	s.itemsMu.Unlock()
}

func (s *RoleScheduler) notifyStateDirty() {
	s.itemsMu.RLock()
	store := s.stateStore
	s.itemsMu.RUnlock()
	if store != nil {
		store.MarkDirty(s.roleID)
	}
}

// SetRoutineEnabled 动态启用或禁用特定任务。
func (s *RoleScheduler) SetRoutineEnabled(name string, enabled bool) bool {
	s.itemsMu.Lock()
	found := false
	for _, it := range s.items {
		if it.routine.Name() == name {
			it.disabled = !enabled
			found = true
			break
		}
	}
	s.itemsMu.Unlock()

	if found && enabled {
		s.notifyWake()
	}
	return found
}

// Register 注册一个日常活动任务到调度队列。
func (s *RoleScheduler) Register(routine ActivityRoutine) error {
	if routine == nil {
		return errors.New("scheduler: cannot register nil routine")
	}

	s.itemsMu.Lock()
	item := &scheduledItem{
		routine: routine,
		nextRun: time.Now(), // 注册后立即进入就绪候选
	}
	s.items = append(s.items, item)
	s.itemsMu.Unlock()

	s.notifyWake()
	return nil
}

// ReplaceRoutine 热替换已注册的同名玩法实现（保留启用状态、历史执行次数与进度快照）。
// 当 resetCooldown 为 true 且该玩法未禁用时，立即解除冷却并唤醒调度器以使新配置即时生效；
// 若该玩法此刻正在执行中，则在本次执行结束后自动补跑一轮。
func (s *RoleScheduler) ReplaceRoutine(routine ActivityRoutine, resetCooldown bool) bool {
	if routine == nil {
		return false
	}
	name := routine.Name()
	s.itemsMu.Lock()
	found := false
	wake := false
	now := time.Now()
	for _, it := range s.items {
		if it.routine.Name() == name {
			it.routine = routine
			found = true
			if resetCooldown && !it.disabled {
				if it.running {
					it.pendingRetrigger = true
				} else {
					it.coolingUntil = time.Time{}
					it.holdUntil = time.Time{}
					it.lastStatus = ""
					it.nextRun = now
					wake = true
				}
			}
			break
		}
	}
	s.itemsMu.Unlock()

	if wake {
		s.notifyWake()
		s.notifyStateDirty()
	}
	return found
}

// Start 启动调度器后台协程。
func (s *RoleScheduler) Start(parentCtx context.Context) error {
	s.stateMu.Lock()
	if s.running {
		s.stateMu.Unlock()
		return errors.New("scheduler: already running")
	}
	s.running = true
	s.ctx, s.cancel = context.WithCancel(parentCtx)
	s.stateMu.Unlock()

	s.wg.Add(1)
	go s.runLoop()

	return nil
}

// Stop 停止调度器并等待正在执行的任务结束。
func (s *RoleScheduler) Stop() {
	s.stateMu.Lock()
	if !s.running {
		s.stateMu.Unlock()
		return
	}
	s.running = false
	if s.cancel != nil {
		s.cancel()
	}
	s.stateMu.Unlock()

	s.wg.Wait()
}

func (s *RoleScheduler) runLoop() {
	defer s.wg.Done()

	// idleLogged 保证每轮任务批次结束后只输出一次待机日志，避免静默轮询被误判为卡死。
	idleLogged := false

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		item, wait := s.pickNextReadyOrWait()
		if item == nil {
			if !idleLogged {
				idleLogged = true
				slog.Info("本轮任务已全部执行完毕，进入待机等待下一次定点唤醒",
					"role_id", s.roleID,
				)
			}
			// 事件驱动待机：按最近到期时间精准休眠，收到 Register/TriggerBatch/Enable 信号立即唤醒。
			if wait < 0 {
				select {
				case <-s.ctx.Done():
					return
				case <-s.wakeCh:
					continue
				}
			}
			timer := time.NewTimer(wait)
			select {
			case <-s.ctx.Done():
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				return
			case <-s.wakeCh:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				continue
			case <-timer.C:
				continue
			}
		}
		// system 域高频维护任务（如每 20s 的 cross_keepalive）空巡检不重置待机标记，
		// 避免每 20 秒重复刷出「本轮任务已全部执行完毕」日志。
		s.itemsMu.RLock()
		peekRoutine := item.routine
		s.itemsMu.RUnlock()
		if !isSystemRoutine(peekRoutine) {
			idleLogged = false
		}

		// 零假动作铁律：会话未处于 StateActive 激活态时严禁触发业务 Routine。
		// 使用事件驱动的 AwaitActive 阻塞等待恢复，取代 200ms 轮询，重连后零延迟拉起任务。
		if s.session != nil && s.session.State() != client.StateActive {
			if err := s.session.AwaitActive(s.ctx); err != nil {
				if errors.Is(err, client.ErrSessionClosed) {
					select {
					case <-s.ctx.Done():
						return
					case <-s.wakeCh:
						continue
					}
				}
				return
			}
			continue
		}

		// 绑定当前非暂停周期上下文：一旦用户点击「停止挂机」，立即中断抖动等待与在途例程。
		activeCtx := s.ctx
		var cancelActive context.CancelFunc
		if s.session != nil {
			activeCtx, cancelActive = s.session.ActiveContext(s.ctx)
		}

		// 动作前强制注入拟人防封抖动延迟
		if err := s.jitter.Wait(activeCtx); err != nil {
			if cancelActive != nil {
				cancelActive()
			}
			if s.ctx.Err() != nil {
				return
			}
			// 因用户停止挂机导致抖动等待取消，回到循环顶部等待会话恢复激活。
			continue
		}

		startedAt := time.Now()
		var runProgressHint string
		var runProgressSummary string
		s.itemsMu.Lock()
		routine := item.routine
		item.running = true
		item.startedAt = startedAt
		s.itemsMu.Unlock()

		routineName := routine.Name()
		slog.Debug("开始执行日常任务",
			"role_id", s.roleID,
			"routine", routineName,
			"priority", routine.Priority(),
			"context_key", routineContextKey(routine),
		)

		// 注入当前调度器隔离的 DropTracker、进度上报器与功能开放/终结探测观测器。
		var (
			probeMu         sync.Mutex
			probedFirstID   int32
			probedOpenTrue  bool
			probedNotOpenID int32
			probedEndedID   int32
		)
		execCtx := WithDropTracker(activeCtx, s.drops)
		execCtx = WithOtherReadyChecker(execCtx, s.checkOtherReady)
		execCtx = WithProgressReporter(execCtx, func(p RoutineProgress) {
			cp := p.Clone()
			s.itemsMu.Lock()
			item.progress = cp
			if cp.StatusHint != "" {
				runProgressHint = cp.StatusHint
			}
			if cp.Summary != "" {
				runProgressSummary = cp.Summary
			}
			s.itemsMu.Unlock()
		})
		execCtx = client.WithFunctionProbeObserver(execCtx, func(ev client.FunctionProbeEvent) {
			probeMu.Lock()
			defer probeMu.Unlock()
			if probedFirstID == 0 && ev.FunctionID > 0 {
				probedFirstID = ev.FunctionID
			}
			switch ev.Kind {
			case "open":
				if ev.Value {
					probedOpenTrue = true
				} else if probedNotOpenID == 0 {
					probedNotOpenID = ev.FunctionID
				}
			case "ended":
				if ev.Value && probedEndedID == 0 {
					probedEndedID = ev.FunctionID
				}
			}
		})
		execErr := routine.Execute(execCtx, s.session, s.jitter)
		if cancelActive != nil {
			cancelActive()
		}
		shuttingDown := s.ctx.Err() != nil
		pausedDuringRun := s.session != nil && s.session.IsPaused()
		// 若因进程重启/调度器停止 (SIGTERM -> s.ctx canceled) 中断正在执行的例程，
		// 绝不能把 ScheduleCron 任务的 nextRun 推迟 24 小时或写入 context canceled 冷却状态；
		// 直接将其重置为待执行态以便重启后立刻续跑。
		if shuttingDown && execErr != nil && (errors.Is(execErr, context.Canceled) || errors.Is(execErr, client.ErrNotConnected) || errors.Is(execErr, client.ErrSessionClosed)) {
			s.itemsMu.Lock()
			item.running = false
			item.lastStatus = StatusQueued
			item.lastReason = "进程重启中断，重启后继续"
			item.coolingUntil = time.Time{}
			item.holdUntil = time.Time{}
			item.nextRun = time.Now()
			s.itemsMu.Unlock()
			slog.Info("调度器停止中断在途例程，已保留就绪态待重启后继续",
				"role_id", s.roleID,
				"routine", routineName,
			)
			return
		}
		// 例程内部可能把「断线」当成普通查询失败而 return nil（例如
		// IsFunctionOpen 报 session is not active 后直接跳过），Cron 任务就会
		// 直接等到次日。这里统一兜底：返回 nil 但会话已不在激活态，按断线
		// 处理，90 秒后重连重试。
		if execErr == nil && s.session != nil && s.session.State() != client.StateActive {
			execErr = client.ErrNotConnected
		}

		now := time.Now()
		s.itemsMu.Lock()
		item.running = false
		item.lastRun = now
		item.lastDuration = now.Sub(startedAt)
		item.runCount++
		s.noteContextLocked(item.routine)

		cooldownScheduled := false
		coolingScheduled := false
		retrySoon := false
		if execErr != nil {
			var cdErr *CooldownError
			if errors.As(execErr, &cdErr) {
				// 服务端冷却/活动开启时间：按指定时间唤醒，而不是等到下一次 24h Cron。
				item.nextRun = cdErr.Until
				item.coolingUntil = time.Time{}
				item.holdUntil = cdErr.Until
				cooldownScheduled = true
				slog.Info("任务进入定时等待，将在指定时间后唤醒",
					"role_id", s.roleID,
					"routine", routineName,
					"wake_at", cdErr.Until,
					"reason", cdErr.Reason,
				)
			} else if errors.Is(execErr, ErrAttemptsExhausted) {
				// 次数耗尽：挂起至次日凌晨 00:00:10
				tomorrow := now.AddDate(0, 0, 1)
				midnight := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 0, 10, 0, tomorrow.Location())
				item.coolingUntil = midnight
				item.holdUntil = midnight
				coolingScheduled = true
				slog.Info("日常任务次数耗尽，进入智能熔断挂起",
					"role_id", s.roleID,
					"routine", routineName,
					"cooling_until", midnight,
				)
			} else if errors.Is(execErr, ErrStaminaDepleted) {
				// 体力不足：挂起 30 分钟
				item.coolingUntil = now.Add(30 * time.Minute)
				item.holdUntil = item.coolingUntil
				coolingScheduled = true
				slog.Info("体力耗尽，进入智能熔断挂起",
					"role_id", s.roleID,
					"routine", routineName,
					"cooling_until", item.coolingUntil,
				)
			} else if pausedDuringRun && (errors.Is(execErr, context.Canceled) || errors.Is(execErr, client.ErrNotConnected) || errors.Is(execErr, client.ErrSessionClosed)) {
				// 用户手动停止挂机中断了本轮例程：不计入失败或静默丢包，恢复挂机后尽快续跑。
				retrySoon = true
				slog.Info("用户停止挂机，已中断当前例程，恢复挂机后继续",
					"role_id", s.roleID,
					"routine", routineName,
				)
			} else if errors.Is(execErr, context.Canceled) {
				// 任意上下文取消均属于中断而非当日完成，绝不按 24h Cron 推迟至次日。
				retrySoon = true
				slog.Info("任务上下文被取消，将在短间隔后重试",
					"role_id", s.roleID,
					"routine", routineName,
					"retry_in", sessionLostRetryInterval,
				)
			} else if errors.Is(execErr, client.ErrNotConnected) || errors.Is(execErr, client.ErrSessionClosed) {
				// 执行中途断线：本轮确实没做完（可能还有剩余次数），
				// 90 秒后即重试；调度器在重连期间本身也不会拉起任务。
				retrySoon = true
				slog.Info("会话重连中，任务本轮跳过并稍后重试",
					"role_id", s.roleID,
					"routine", routineName,
					"retry_in", sessionLostRetryInterval,
				)
			} else if errors.Is(execErr, context.DeadlineExceeded) {
				// 会话非激活导致的超时属于网络中断而非服务端静默丢包，不计入丢包熔断。
				if s.session != nil && s.session.State() != client.StateActive {
					retrySoon = true
					slog.Info("会话断开期间任务超时，转为短重试",
						"role_id", s.roleID,
						"routine", routineName,
						"retry_in", sessionLostRetryInterval,
					)
				} else {
					threshold, retry := defaultSilentDropThreshold, defaultSilentDropRetry
					if lr, ok := item.routine.(LifecycleRoutine); ok {
						if t, r := lr.SilentDropPolicy(); t > 0 || r > 0 {
							if t > 0 {
								threshold = t
							}
							if r > 0 {
								retry = r
							}
						}
					}
					n := s.drops.Note(s.roleID, routineName)
					until, escalated := s.drops.BackoffUntil(now, n, threshold, retry)
					item.coolingUntil = until
					item.holdUntil = until
					coolingScheduled = true
					if escalated {
						slog.Info("任务连续静默丢包达到阈值，进入长熔断挂起",
							"role_id", s.roleID,
							"routine", routineName,
							"consecutive_drops", n,
							"cooling_until", until,
							"error", execErr,
						)
					} else {
						slog.Info("任务请求超时/被服务端静默丢弃，稍后短重试",
							"role_id", s.roleID,
							"routine", routineName,
							"consecutive_drops", n,
							"cooling_until", until,
							"error", execErr,
						)
					}
				}
			} else if errors.Is(execErr, ErrConditionNotMet) {
				// 等级/资源/功能条件不满足属于正常业务分支，不应记为执行异常。
				slog.Info("任务前置条件不满足，本轮跳过",
					"role_id", s.roleID,
					"routine", routineName,
					"error", execErr,
				)
			} else if errors.Is(execErr, ErrBagFull) {
				// 背包已满：挂起 10 分钟
				item.coolingUntil = now.Add(10 * time.Minute)
				item.holdUntil = item.coolingUntil
				coolingScheduled = true
				slog.Info("背包已满，日常任务休眠待命",
					"role_id", s.roleID,
					"routine", routineName,
					"cooling_until", item.coolingUntil,
				)
			} else {
				slog.Warn("日常任务执行异常",
					"role_id", s.roleID,
					"routine", routineName,
					"error", execErr,
				)
			}
		}
		probeMu.Lock()
		pFirst, pOpenTrue, pNotOpen, pEnded := probedFirstID, probedOpenTrue, probedNotOpenID, probedEndedID
		probeMu.Unlock()
		// 若玩法在探测到未开放/已终结子功能的同时仍显式上报了已完成或资源等待（如 shop 覆盖 12 座商店，
		// 仅部分圣域/仙盟子商店受功能门控），则该 FunctionID 仅为子功能而非整体门槛，不得绑定为整体 inferredFuncID。
		subFeatureOnly := (pNotOpen > 0 || pEnded > 0) &&
			(runProgressHint == StatusCompleted || runProgressHint == StatusWaitingResource)
		if subFeatureOnly {
			if item.inferredFuncID != 0 && (item.inferredFuncID == pNotOpen || item.inferredFuncID == pEnded) {
				item.inferredFuncID = 0
			}
		} else if pFirst > 0 && item.inferredFuncID == 0 {
			item.inferredFuncID = pFirst
		}
		if runProgressHint == "" {
			if pEnded > 0 {
				runProgressHint = StatusEnded
				if runProgressSummary == "" {
					runProgressSummary = fmt.Sprintf("功能 #%d 已终结（奖励转为每日终结礼包）", pEnded)
				}
			} else if pNotOpen > 0 && !pOpenTrue {
				runProgressHint = StatusNotOpen
				if runProgressSummary == "" {
					runProgressSummary = fmt.Sprintf("功能 #%d 尚未开放", pNotOpen)
				}
			}
		}

		isCron := false
		if det, ok := item.routine.(DetailedRoutine); ok && det.ScheduleType() == ScheduleCron {
			isCron = true
		}
		if execErr == nil {
			// 本次执行成功：清除语义冷却与调度器级连续丢包计数，恢复常规调度。
			item.holdUntil = time.Time{}
			item.coolingUntil = time.Time{}
			s.drops.Reset(s.roleID, routineName)
			if runProgressHint != "" {
				item.lastStatus = runProgressHint
				item.lastReason = runProgressSummary
			} else if isCron {
				item.lastStatus = StatusCompleted
				item.lastReason = runProgressSummary
				if item.lastReason == "" {
					item.lastReason = "今日已执行完成"
				}
			} else {
				item.lastStatus = StatusWaitingNext
				item.lastReason = runProgressSummary
			}
		} else {
			var cdErr *CooldownError
			switch {
			case errors.As(execErr, &cdErr):
				item.lastStatus = classifyCooldownStatus(cdErr, now)
				item.lastReason = strings.TrimSpace(cdErr.Reason)
				if runProgressHint == StatusNotOpen || runProgressHint == StatusEnded || runProgressHint == StatusCompleted || runProgressHint == StatusWaitingResource {
					item.lastStatus = runProgressHint
					if item.lastReason == "" && runProgressSummary != "" {
						item.lastReason = runProgressSummary
					}
				}
			case errors.Is(execErr, ErrAttemptsExhausted):
				item.lastStatus = StatusCompleted
				item.lastReason = runProgressSummary
				if item.lastReason == "" {
					item.lastReason = "今日次数已耗尽"
				}
			case errors.Is(execErr, ErrStaminaDepleted):
				item.lastStatus = StatusWaitingResource
				item.lastReason = runProgressSummary
				if item.lastReason == "" {
					item.lastReason = "体力不足，等待恢复"
				}
			case errors.Is(execErr, ErrBagFull):
				item.lastStatus = StatusWaitingResource
				item.lastReason = runProgressSummary
				if item.lastReason == "" {
					item.lastReason = "背包已满，等待清理"
				}
			case errors.Is(execErr, ErrConditionNotMet):
				if runProgressHint != "" {
					item.lastStatus = runProgressHint
					item.lastReason = runProgressSummary
				} else {
					item.lastStatus = StatusNotOpen
					item.lastReason = "未满足开放或前置条件"
				}
			case pausedDuringRun && (errors.Is(execErr, context.Canceled) || errors.Is(execErr, client.ErrNotConnected) || errors.Is(execErr, client.ErrSessionClosed)):
				item.lastStatus = StatusCooling
				item.lastReason = "已停止挂机，恢复后继续"
			case errors.Is(execErr, context.Canceled):
				item.lastStatus = StatusCooling
				item.lastReason = "任务执行被取消，等待重试"
			case errors.Is(execErr, client.ErrNotConnected) || errors.Is(execErr, client.ErrSessionClosed):
				item.lastStatus = StatusCooling
				item.lastReason = "等待会话重连后重试"
			case errors.Is(execErr, context.DeadlineExceeded):
				item.lastStatus = StatusCooling
				item.lastReason = "请求超时/静默丢包，等待退避重试"
			default:
				item.lastStatus = StatusCooling
				item.lastReason = execErr.Error()
			}
		}

		// 处理执行周期更新或单次任务移除
		if item.pendingRetrigger && !item.disabled {
			item.pendingRetrigger = false
			item.coolingUntil = time.Time{}
			item.holdUntil = time.Time{}
			item.nextRun = now
		} else if cooldownScheduled {
			// nextRun 已由 CooldownError.Until 指定，保留该唤醒时间。
		} else if coolingScheduled {
			// 体力/背包/次数/静默丢包熔断：冷却结束即重新就绪，而不是被 24h Cron 推迟一天。
			item.nextRun = item.coolingUntil
		} else if retrySoon {
			// 会话中途断线：本轮可能还有未消耗的次数，按短间隔重试。
			item.nextRun = now.Add(sessionLostRetryInterval)
		} else if item.routine.Interval() > 0 {
			item.nextRun = now.Add(item.routine.Interval())
		} else if isCron {
			// 定点任务等待下一次 TriggerBatch 唤醒或次日重置
			item.nextRun = now.Add(24 * time.Hour)
		} else {
			s.removeItemLocked(item)
		}
		shouldPersist := !isSystemRoutine(routine)
		s.itemsMu.Unlock()
		if shouldPersist {
			s.notifyStateDirty()
		}
	}
}

// pickNextReadyOrWait 选出最高优先级的就绪任务；若当前无就绪任务，返回距离最近
// 待唤醒任务的时间间隔（无启用的待执行任务时返回 -1）。
func (s *RoleScheduler) pickNextReadyOrWait() (*scheduledItem, time.Duration) {
	s.maybeInvalidateNotOpenOnLevelUp()
	s.itemsMu.RLock()
	defer s.itemsMu.RUnlock()

	now := time.Now()
	var candidates []*scheduledItem
	var earliest time.Time

	for _, it := range s.items {
		if it.disabled {
			continue
		}
		readyAt := it.nextRun
		if !it.coolingUntil.IsZero() && it.coolingUntil.After(readyAt) {
			readyAt = it.coolingUntil
		}
		if !now.Before(readyAt) {
			candidates = append(candidates, it)
			continue
		}
		if earliest.IsZero() || readyAt.Before(earliest) {
			earliest = readyAt
		}
	}

	if len(candidates) > 0 {
		// 按优先级从大到小稳定排序 (高优先级优先执行，同优先级保持注册顺序)
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].routine.Priority() > candidates[j].routine.Priority()
		})
		// 同优先级内优先选择与上次执行相同业务上下文的任务，减少跨模块切换。
		if s.lastContextKey != "" {
			top := candidates[0].routine.Priority()
			for _, it := range candidates {
				if it.routine.Priority() != top {
					break
				}
				if routineContextKey(it.routine) == s.lastContextKey {
					return it, 0
				}
			}
		}
		return candidates[0], 0
	}

	if earliest.IsZero() {
		return nil, -1
	}
	wait := earliest.Sub(now)
	if wait <= 0 {
		wait = time.Millisecond
	}
	return nil, wait
}

// TriggerBatch 唤醒指定调度类型的全部任务（例如定点 Cron 重置），重置其执行时钟与冷却状态。
//
// 例外：仍处于语义冷却/定点唤醒窗口（holdUntil 未到期）的任务不会被提前拉起，
// 以保证「冷却结束再唤醒」「活动开启后再唤醒」「次数耗尽等次日重置」的语义；
// 到期后自动恢复正常批量调度。
func (s *RoleScheduler) TriggerBatch(schedType ScheduleType) int {
	s.itemsMu.Lock()

	count := 0
	now := time.Now()
	for _, it := range s.items {
		matched := false
		if det, ok := it.routine.(DetailedRoutine); ok {
			if det.ScheduleType() == schedType {
				matched = true
			}
		} else if schedType == ScheduleLoop {
			matched = true
		}

		if !matched {
			continue
		}
		if !it.holdUntil.IsZero() && now.Before(it.holdUntil) {
			// 语义冷却未结束：保留原 nextRun/coolingUntil，不提前唤醒。
			continue
		}
		it.holdUntil = time.Time{}
		it.nextRun = now
		it.coolingUntil = time.Time{} // 解除冷却
		count++
	}
	s.itemsMu.Unlock()

	if count > 0 {
		s.notifyWake()
	}
	return count
}

// TriggerRoutine 立即手动触发指定名称的任务（解除当前冷却与等待窗口并唤醒调度循环）。
// 若任务未注册返回 false。
func (s *RoleScheduler) TriggerRoutine(name string) bool {
	s.itemsMu.Lock()
	now := time.Now()
	triggered := false
	for _, it := range s.items {
		if it.routine.Name() != name {
			continue
		}
		it.holdUntil = time.Time{}
		it.coolingUntil = time.Time{}
		if !it.running && (it.lastStatus == StatusCompleted || it.lastStatus == StatusNotOpen || it.lastStatus == StatusCooling || it.lastStatus == StatusWaitingResource) {
			it.lastStatus = StatusQueued
		}
		it.nextRun = now
		triggered = true
		break
	}
	s.itemsMu.Unlock()

	if triggered {
		s.notifyWake()
		s.notifyStateDirty()
	}
	return triggered
}

// GetRoutineState 查询指定任务的执行状态与冷却情况。
func (s *RoleScheduler) GetRoutineState(name string) (lastRun time.Time, nextRun time.Time, coolingUntil time.Time, found bool) {
	s.itemsMu.RLock()
	defer s.itemsMu.RUnlock()

	for _, it := range s.items {
		if it.routine.Name() == name {
			cd := it.coolingUntil
			if it.holdUntil.After(cd) {
				cd = it.holdUntil
			}
			return it.lastRun, it.nextRun, cd, true
		}
	}
	return time.Time{}, time.Time{}, time.Time{}, false
}

// GetRoutineSnapshot 返回指定玩法的完整运行快照（自动融合 0/6 开放缓存、127/0 终结缓存、等级门槛与隔离状态）。
func (s *RoleScheduler) GetRoutineSnapshot(name string) (RoutineSnapshot, bool) {
	s.maybeInvalidateNotOpenOnLevelUp()
	s.itemsMu.RLock()
	var target *scheduledItem
	for _, it := range s.items {
		if it.routine.Name() == name {
			target = it
			break
		}
	}
	if target == nil {
		s.itemsMu.RUnlock()
		return RoutineSnapshot{}, false
	}

	now := time.Now()
	cd := target.coolingUntil
	if target.holdUntil.After(cd) {
		cd = target.holdUntil
	}
	snap := RoutineSnapshot{
		Running:        target.running,
		StartedAt:      target.startedAt,
		LastRunAt:      target.lastRun,
		LastDurationMs: target.lastDuration.Milliseconds(),
		NextRunAt:      target.nextRun,
		CoolingUntil:   cd,
		RunCount:       target.runCount,
		Progress:       target.progress.Clone(),
	}
	disabled := target.disabled
	lastStatus := target.lastStatus
	lastReason := target.lastReason
	var funcID, minLv int32
	if br, ok := target.routine.(*BaseRoutine); ok {
		funcID = br.FunctionID()
		minLv = br.MinLevel()
	} else if fi, ok := target.routine.(interface{ FunctionID() int32 }); ok {
		funcID = fi.FunctionID()
	}
	if funcID == 0 {
		funcID = target.inferredFuncID
	}
	snap.FunctionID = funcID
	snap.MinLevel = minLv
	sess := s.session
	s.itemsMu.RUnlock()

	if disabled {
		snap.Status = StatusDisabled
		snap.Reason = "已停用"
		return snap, true
	}
	if snap.Running {
		snap.Status = StatusRunning
		if snap.Progress != nil && snap.Progress.Summary != "" {
			snap.Reason = snap.Progress.Summary
		} else {
			snap.Reason = "正在执行中"
		}
		return snap, true
	}

	// 零发包查询会话缓存：优先识别「已终结 (127/0)」「未开放 (等级门槛或 0/6 缓存)」「异常隔离」
	if sess != nil {
		if funcID > 0 {
			if ended, known := sess.CachedFunctionEnded(funcID); known && ended {
				snap.Status = StatusEnded
				snap.Reason = "服务端已标记功能终结（无需继续执行）"
				return snap, true
			}
		}
		if minLv > 0 {
			if lv := int32(sess.GetPlayerState().Level); lv > 0 && lv < minLv {
				snap.Status = StatusNotOpen
				snap.Reason = "角色等级未达开放门槛"
				return snap, true
			}
		}
		if funcID > 0 {
			if open, known := sess.CachedFunctionOpen(funcID); known && !open {
				snap.Status = StatusNotOpen
				snap.Reason = "功能尚未开放"
				return snap, true
			}
		}
		if qUntil := sess.RoutineQuarantinedUntil(name); !qUntil.IsZero() && qUntil.After(now) {
			snap.Status = StatusQuarantined
			snap.CoolingUntil = qUntil
			snap.Reason = "连续静默丢包，例程已被治理隔离"
			return snap, true
		}
	}

	// 若上次结果本身就是持久语义（未开放 / 已终结），在缓存未证明其状态反转前持续保留准确语义
	if lastStatus == StatusNotOpen {
		nowOpen := false
		if sess != nil && funcID > 0 {
			if open, known := sess.CachedFunctionOpen(funcID); known && open {
				nowOpen = true
			}
		}
		if !nowOpen {
			snap.Status = StatusNotOpen
			snap.Reason = lastReason
			return snap, true
		}
	}
	if lastStatus == StatusEnded {
		stillEnded := true
		if sess != nil && funcID > 0 {
			if ended, known := sess.CachedFunctionEnded(funcID); known && !ended {
				stillEnded = false
			}
		}
		if stillEnded {
			snap.Status = StatusEnded
			snap.Reason = lastReason
			return snap, true
		}
	}

	// 今日已完结：只要未跨日且仍在挂起窗或今日已跑过 Cron
	if lastStatus == StatusCompleted {
		sameDay := !snap.LastRunAt.IsZero() &&
			snap.LastRunAt.Year() == now.Year() &&
			snap.LastRunAt.YearDay() == now.YearDay()
		if sameDay || (!cd.IsZero() && cd.After(now)) {
			snap.Status = StatusCompleted
			snap.Reason = lastReason
			return snap, true
		}
	}

	// 资源不足 / 冷却等待：在冷却截止前维持对应语义
	if !cd.IsZero() && cd.After(now) {
		if lastStatus == StatusWaitingResource || lastStatus == StatusQuarantined {
			snap.Status = lastStatus
		} else {
			snap.Status = StatusCooling
		}
		snap.Reason = lastReason
		return snap, true
	}

	// 拆分「排队中」与「等待下次」：已跑过至少一轮且下一次唤醒在未来的循环/周期任务显示 waiting_next，
	// 尚未轮到首次执行（run_count == 0）或已到期在队列中排队的任务显示 queued。
	if snap.RunCount > 0 && !snap.NextRunAt.IsZero() && snap.NextRunAt.After(now) {
		snap.Status = StatusWaitingNext
	} else {
		snap.Status = StatusQueued
	}
	if lastReason != "" {
		snap.Reason = lastReason
	} else if snap.Progress != nil && snap.Progress.Summary != "" {
		snap.Reason = snap.Progress.Summary
	}
	return snap, true
}

func (s *RoleScheduler) removeItemLocked(target *scheduledItem) {
	for i, it := range s.items {
		if it == target {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return
		}
	}
}

// isSystemRoutine 判断例程是否属于 system 维护域（如高频保活 cross_keepalive）。
func isSystemRoutine(r ActivityRoutine) bool {
	if dr, ok := r.(DetailedRoutine); ok {
		return dr.Domain() == "system"
	}
	return false
}
