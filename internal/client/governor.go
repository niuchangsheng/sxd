// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件实现共享会话的「按例程治理」：静默丢包归因、上下文重建配额、
// 控制面调用配额与超限隔离，避免单个坏实现污染整条共享连接。
package client

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// routineSilentDropThreshold 同一例程在窗口内累计多少次静默丢包后隔离。
	// 单次请求 + PrevAct 重同步会算 2 次，取 6 允许 3 个失败请求后再隔离。
	routineSilentDropThreshold = 6
	routineDropWindow          = 10 * time.Minute
	routineQuarantineDuration  = 15 * time.Minute

	// routineContextResetLimit 同一例程在窗口内主动重建上下文的次数上限。
	// 重型例程单轮通常只重建 1 次；异常实现可能每几十秒拆一次。
	routineContextResetLimit  = 10
	routineContextResetWindow = 10 * time.Minute

	// routineControlCallLimit 业务例程在窗口内申请 96/0 控制面调用的上限。
	routineControlCallLimit  = 4
	routineControlCallWindow = 10 * time.Minute
)

// RoutineHealth 描述单个例程在共享会话上的健康度快照。
type RoutineHealth struct {
	RoutineID        string    `json:"routine_id"`
	SilentDrops      int       `json:"silent_drops"`
	ContextResets    int       `json:"context_resets"`
	ControlCalls     int       `json:"control_calls"`
	LastSilentDrop   time.Time `json:"last_silent_drop,omitempty"`
	QuarantinedUntil time.Time `json:"quarantined_until,omitempty"`
	QuarantineReason string    `json:"quarantine_reason,omitempty"`
}

type routineStats struct {
	dropCount    int
	dropSince    time.Time
	lastDrop     time.Time
	resetCount   int
	resetSince   time.Time
	controlCount int
	controlSince time.Time

	quarantinedUntil time.Time
	quarantineReason string
}

type sessionGovernor struct {
	mu    sync.Mutex
	stats map[string]*routineStats
}

func newSessionGovernor() *sessionGovernor {
	return &sessionGovernor{stats: make(map[string]*routineStats)}
}

func (g *sessionGovernor) get(role string) *routineStats {
	st, ok := g.stats[role]
	if !ok {
		st = &routineStats{}
		g.stats[role] = st
	}
	return st
}

func windowExpired(start time.Time, now time.Time, window time.Duration) bool {
	return start.IsZero() || now.Sub(start) > window
}

// noteSilentDrop 记录一次静默丢包。
//
// quarantined 表示该例程当前处于隔离期；newlyQuarantined 仅在本次丢包
// 刚跨过阈值、需要输出一次告警时为 true。隔离期内仍在执行中的例程可能
// 继续超时，此时不应重复刷 ERROR 日志。
func (g *sessionGovernor) noteSilentDrop(role string, now time.Time) (quarantined, newlyQuarantined bool) {
	if role == "" {
		role = "unknown"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.get(role)
	if now.Before(st.quarantinedUntil) {
		return true, false
	}
	if windowExpired(st.dropSince, now, routineDropWindow) {
		st.dropCount = 0
		st.dropSince = now
	}
	st.dropCount++
	st.lastDrop = now
	if st.dropCount >= routineSilentDropThreshold {
		st.quarantinedUntil = now.Add(routineQuarantineDuration)
		st.quarantineReason = "连续静默丢包"
		st.dropCount = 0
		return true, true
	}
	return false, false
}

// noteSuccess 清除该例程的连续丢包窗口。
func (g *sessionGovernor) noteSuccess(role string) {
	if role == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.get(role)
	st.dropCount = 0
	st.dropSince = time.Time{}
}

// noteContextReset 记录一次主动重建；返回是否超出配额。
func (g *sessionGovernor) noteContextReset(role string, now time.Time) (overBudget bool) {
	if role == "" || role == "unknown" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.get(role)
	if windowExpired(st.resetSince, now, routineContextResetWindow) {
		st.resetCount = 0
		st.resetSince = now
	}
	st.resetCount++
	if st.resetCount > routineContextResetLimit {
		st.quarantinedUntil = now.Add(routineQuarantineDuration)
		st.quarantineReason = "上下文重建过于频繁"
		return true
	}
	return false
}

// noteControlCall 记录一次控制面 96/0 调用；返回是否超出配额。
// cross_keepalive 是控制面本身，只计数不隔离。
func (g *sessionGovernor) noteControlCall(role string, now time.Time) (overBudget bool) {
	if role == "" {
		role = "unknown"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.get(role)
	if windowExpired(st.controlSince, now, routineControlCallWindow) {
		st.controlCount = 0
		st.controlSince = now
	}
	st.controlCount++
	if strings.HasPrefix(role, "system:") || role == "cross_keepalive" {
		return false
	}
	if st.controlCount > routineControlCallLimit {
		st.quarantinedUntil = now.Add(routineQuarantineDuration)
		st.quarantineReason = "控制面调用过于频繁"
		return true
	}
	return false
}

func (g *sessionGovernor) isQuarantined(role string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.get(role)
	return now.Before(st.quarantinedUntil)
}

func (g *sessionGovernor) quarantinedUntil(role string) time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.get(role).quarantinedUntil
}

func (g *sessionGovernor) snapshot() []RoutineHealth {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]RoutineHealth, 0, len(g.stats))
	now := time.Now()
	for id, st := range g.stats {
		if st.dropCount == 0 && st.resetCount == 0 && st.controlCount == 0 &&
			!now.Before(st.quarantinedUntil) {
			continue
		}
		out = append(out, RoutineHealth{
			RoutineID:        id,
			SilentDrops:      st.dropCount,
			ContextResets:    st.resetCount,
			ControlCalls:     st.controlCount,
			LastSilentDrop:   st.lastDrop,
			QuarantinedUntil: st.quarantinedUntil,
			QuarantineReason: st.quarantineReason,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RoutineID < out[j].RoutineID })
	return out
}

// --- RoleSession 对外接口 ---

// IsRoutineQuarantined 返回指定例程当前是否处于隔离期。
func (s *RoleSession) IsRoutineQuarantined(role string) bool {
	if s == nil || s.governor == nil {
		return false
	}
	return s.governor.isQuarantined(role, time.Now())
}

// RoutineQuarantinedUntil 返回指定例程的隔离截止时间；未隔离返回零值。
func (s *RoleSession) RoutineQuarantinedUntil(role string) time.Time {
	if s == nil || s.governor == nil {
		return time.Time{}
	}
	return s.governor.quarantinedUntil(role)
}

// RoutineHealth 返回当前会话按例程聚合的健康度快照。
func (s *RoleSession) RoutineHealth() []RoutineHealth {
	if s == nil || s.governor == nil {
		return nil
	}
	return s.governor.snapshot()
}

// noteContextReset 记录一次主动上下文重建；超配额时隔离该例程。
func (s *RoleSession) noteContextReset(ctx context.Context) {
	role := routineID(ctx)
	if role == "unknown" {
		return
	}
	if s.governor.noteContextReset(role, time.Now()) {
		slog.Error("例程上下文重建过于频繁，已隔离",
			"role_id", s.cfg.RoleID, "routine_id", role,
			"quarantine", s.RoutineQuarantinedUntil(role).Format(time.RFC3339))
	}
}

// noteControlCall 记录一次 96/0 控制面调用；业务例程超配额时隔离。
func (s *RoleSession) noteControlCall(ctx context.Context) {
	role := routineID(ctx)
	if s.governor.noteControlCall(role, time.Now()) {
		slog.Error("例程控制面调用过于频繁，已隔离",
			"role_id", s.cfg.RoleID, "routine_id", role,
			"quarantine", s.RoutineQuarantinedUntil(role).Format(time.RFC3339))
	}
}

// logGovernorEvents 在静默丢包/超配额时统一输出归因日志。
func (s *RoleSession) logGovernorDrop(role string, actionID uint32, quarantined, newlyQuarantined bool) {
	ledger := s.contextLedger.snapshot()
	if quarantined && newlyQuarantined {
		slog.Error("例程连续静默丢包，已隔离",
			"role_id", s.cfg.RoleID, "routine_id", role,
			"action", formatAction(actionID),
			"context_switches", ledger.switches,
			"control_calls", ledger.controlCalls,
			"recent_contexts", ledger.recentIDs(),
			"quarantine", s.RoutineQuarantinedUntil(role).Format(time.RFC3339))
		return
	}
	if quarantined {
		// 隔离期内的在途请求可能继续超时：保留归因信息，但不重复告警。
		slog.Debug("业务请求静默丢包（例程仍在隔离期）",
			"role_id", s.cfg.RoleID, "routine_id", role,
			"action", formatAction(actionID),
			"quarantine", s.RoutineQuarantinedUntil(role).Format(time.RFC3339))
		return
	}
	slog.Debug("业务请求静默丢包",
		"role_id", s.cfg.RoleID, "routine_id", role,
		"action", formatAction(actionID),
		"context_switches", ledger.switches,
		"control_calls", ledger.controlCalls)
}
