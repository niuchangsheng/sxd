package scheduler

import (
	"context"
	"time"
)

// OtherReadyChecker 查询调度器中是否存在其他更高优先级的非系统例程已就绪或即将在 within 内就绪。
// 返回值：shouldYield 是否应让路，nextReadyAt 该阻断例程的就绪时间，blockerName 阻断例程名称。
type OtherReadyChecker func(selfName string, within time.Duration) (shouldYield bool, nextReadyAt time.Time, blockerName string)

type otherReadyCheckerKey struct{}

// WithOtherReadyChecker 将调度器的让路探测回调绑定到例程执行上下文中。
func WithOtherReadyChecker(ctx context.Context, fn OtherReadyChecker) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, otherReadyCheckerKey{}, fn)
}

// ShouldYieldToOtherRoutine 供长耗时/空闲填充类例程在切片边界（例如自走棋每局之间）调用，
// 判断是否已有其他更高优先级的非系统任务处于就绪态或将在 within 窗口内到期，以便主动让出执行权。
func ShouldYieldToOtherRoutine(ctx context.Context, selfName string, within time.Duration) (bool, time.Time, string) {
	if ctx == nil {
		return false, time.Time{}, ""
	}
	fn, ok := ctx.Value(otherReadyCheckerKey{}).(OtherReadyChecker)
	if !ok || fn == nil {
		return false, time.Time{}, ""
	}
	return fn(selfName, within)
}

// checkOtherReady 检查当前角色调度器中是否存在比 selfName 优先级更高的非系统就绪/临近任务。
func (s *RoleScheduler) checkOtherReady(selfName string, within time.Duration) (bool, time.Time, string) {
	if s == nil {
		return false, time.Time{}, ""
	}
	if within < 0 {
		within = 0
	}
	now := time.Now()
	deadline := now.Add(within)

	s.itemsMu.RLock()
	defer s.itemsMu.RUnlock()

	var selfPrio RoutinePriority
	selfFound := false
	for _, it := range s.items {
		if it.routine != nil && it.routine.Name() == selfName {
			selfPrio = it.routine.Priority()
			selfFound = true
			break
		}
	}

	var (
		found       bool
		bestReadyAt time.Time
		bestPrio    RoutinePriority
		bestName    string
	)

	for _, it := range s.items {
		if it.disabled || it.routine == nil {
			continue
		}
		name := it.routine.Name()
		if name == selfName {
			continue
		}
		if isSystemRoutine(it.routine) {
			continue
		}
		prio := it.routine.Priority()
		// 仅向严格更高优先级的例程让路，防止同级空闲填充任务互相谦让活锁。
		if selfFound && prio <= selfPrio {
			continue
		}

		readyAt := it.nextRun
		if !it.coolingUntil.IsZero() && it.coolingUntil.After(readyAt) {
			readyAt = it.coolingUntil
		}
		if readyAt.After(deadline) {
			continue
		}

		if !found {
			found = true
			bestReadyAt = readyAt
			bestPrio = prio
			bestName = name
			continue
		}
		// 若两者均已就绪 (<= now)，优先报告最高优先级任务；否则优先报告最早到期的任务。
		currReadyNow := !readyAt.After(now)
		bestReadyNow := !bestReadyAt.After(now)
		if currReadyNow && !bestReadyNow {
			bestReadyAt = readyAt
			bestPrio = prio
			bestName = name
		} else if currReadyNow && bestReadyNow {
			if prio > bestPrio {
				bestReadyAt = readyAt
				bestPrio = prio
				bestName = name
			}
		} else if !currReadyNow && !bestReadyNow {
			if readyAt.Before(bestReadyAt) || (readyAt.Equal(bestReadyAt) && prio > bestPrio) {
				bestReadyAt = readyAt
				bestPrio = prio
				bestName = name
			}
		}
	}

	return found, bestReadyAt, bestName
}
