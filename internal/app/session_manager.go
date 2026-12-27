package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

type managedSession struct {
	sess      *client.RoleSession
	info      web.RoleInfo
	autoLogin bool
}

// SessionManager 统一管理所有角色会话的运行时观测、重连与网络切换通知。
// 实现 web.RoleProvider 与 web.RoleController 接口。
type SessionManager struct {
	mu               sync.RWMutex
	entries          []*managedSession
	byID             map[string]*managedSession
	dictRepo         dictionary.Repository
	detailHealthFn   func(roleID string) int64
	combatSyncMu     sync.Mutex
	combatSyncAt     map[string]time.Time
	combatSyncActive map[string]bool
}

// NewSessionManager 创建角色会话管理器。
func NewSessionManager() *SessionManager {
	return &SessionManager{
		byID:             make(map[string]*managedSession),
		combatSyncAt:     make(map[string]time.Time),
		combatSyncActive: make(map[string]bool),
	}
}

func (m *SessionManager) maybeRefreshCombatPower(roleID string, sess *client.RoleSession, curPower int64) {
	if sess == nil || sess.State() != client.StateActive || !sess.PlayerStateSynced() {
		return
	}
	now := time.Now()
	cooldown := 10 * time.Minute
	if curPower <= 0 {
		cooldown = 30 * time.Second
	}
	m.combatSyncMu.Lock()
	if m.combatSyncActive[roleID] {
		m.combatSyncMu.Unlock()
		return
	}
	if last, ok := m.combatSyncAt[roleID]; ok && now.Sub(last) < cooldown {
		m.combatSyncMu.Unlock()
		return
	}
	m.combatSyncActive[roleID] = true
	m.combatSyncAt[roleID] = now
	m.combatSyncMu.Unlock()

	go func() {
		defer func() {
			m.combatSyncMu.Lock()
			delete(m.combatSyncActive, roleID)
			m.combatSyncMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = sess.Call(ctx, protocol.BuildGameAssistantInfoPacket(), protocol.ActionIDGameAssistantInfo)
	}()
}

// Add 注册角色会话及其基础展示信息。
func (m *SessionManager) Add(sess *client.RoleSession, info web.RoleInfo, autoLogin bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ent := &managedSession{
		sess:      sess,
		info:      info,
		autoLogin: autoLogin,
	}
	m.entries = append(m.entries, ent)
	m.byID[info.RoleID] = ent
}

// SetDictionary 注入只读游戏字典仓储（用于城镇名等元数据解析）。
func (m *SessionManager) SetDictionary(repo dictionary.Repository) {
	m.mu.Lock()
	m.dictRepo = repo
	m.mu.Unlock()
}

// SetDetailHealthLookup 注入主角详细属性真实生命值只读查询器（供全局总览展示）。
func (m *SessionManager) SetDetailHealthLookup(fn func(roleID string) int64) {
	m.mu.Lock()
	m.detailHealthFn = fn
	m.mu.Unlock()
}

// GetSession 返回指定角色 ID 对应的活跃会话句柄。
func (m *SessionManager) GetSession(roleID string) (*client.RoleSession, bool) {
	m.mu.RLock()
	ent, ok := m.byID[roleID]
	m.mu.RUnlock()
	if !ok || ent == nil || ent.sess == nil {
		return nil, false
	}
	return ent.sess, true
}

// CloseAll 关闭所有已纳管的角色会话。
func (m *SessionManager) CloseAll() {
	m.mu.RLock()
	sessions := make([]*client.RoleSession, 0, len(m.entries))
	for _, ent := range m.entries {
		if ent.sess != nil {
			sessions = append(sessions, ent.sess)
		}
	}
	m.mu.RUnlock()
	for _, sess := range sessions {
		sess.Close()
	}
}

// ListRoles 返回包含实时连接健康度、例程健康度与角色核心资产快照的完整列表。
func (m *SessionManager) ListRoles() []web.RoleInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	res := make([]web.RoleInfo, len(m.entries))
	for i, ent := range m.entries {
		r := ent.info
		if ent.sess != nil {
			r.State = ent.sess.State().String()
			metrics := ent.sess.Metrics()
			r.Health = &web.ConnectionHealth{
				ConnGeneration:        metrics.ConnGeneration,
				ConnAgeSec:            metrics.ConnAgeSec,
				LastRxAgeSec:          metrics.LastRxAgeSec,
				PassiveDisconnects:    metrics.PassiveDisconnects,
				IntentionalReconnects: metrics.IntentionalReconnects,
				HandshakeFailures:     metrics.HandshakeFailures,
				StaleProbeTriggers:    metrics.StaleProbeTriggers,
				CrossSessionActive:    metrics.CrossSessionActive,
				PlayerStateSynced:     metrics.PlayerStateSynced,
				ContextSwitches:       metrics.ContextSwitches,
				ControlPlaneCalls:     metrics.ControlPlaneCalls,
				QuarantinedRoutines:   metrics.QuarantinedRoutines,
				LastDisconnectReason:  metrics.LastDisconnectReason,
			}

			ps := ent.sess.GetPlayerState()
			if ps.OriginNickName != "" {
				r.CharacterName = ps.OriginNickName
			}
			if metrics.PlayerStateSynced || ps.Level > 0 || ps.VIP > 0 || ps.Coins > 0 || ps.Ingots > 0 || ps.Stamina > 0 {
				townName := ""
				if ml, ok := m.dictRepo.(dictionary.MapNameLookup); ok && ml != nil {
					if ps.TownMapID > 0 {
						townName = ml.GetMapName(ps.TownMapID)
					}
					if townName == "" && ps.TownID > 0 {
						townName = ml.GetMapName(ps.TownID)
					}
				}
				var detailHealth int64
				if m.detailHealthFn != nil {
					detailHealth = m.detailHealthFn(r.RoleID)
				}
				m.maybeRefreshCombatPower(r.RoleID, ent.sess, ps.CombatPower)
				r.Assets = &web.RoleAssets{
					PlayerID:      ps.PlayerID,
					Level:         ps.Level,
					VIP:           ps.VIP,
					Coins:         ps.Coins,
					Ingots:        ps.Ingots,
					Health:        ps.Health,
					MaxHealth:     ps.MaxHealth,
					DetailHealth:  detailHealth,
					CombatPower:   ps.CombatPower,
					Stamina:       ps.Stamina,
					MaxStamina:    ps.MaxStamina,
					ExtraStamina:  ps.ExtraStamina,
					Experience:    ps.Experience,
					MaxExperience: ps.MaxExperience,
					BagCapacity:   ps.BagCapacity,
					BagUsed:       ps.BagUsed,
					BagTotal:      ps.BagTotal,
					TownID:        ps.TownID,
					TownMapID:     ps.TownMapID,
					TownName:      townName,
					StateSource:   ps.StateSource,
					IsPracticing:  ps.IsPracticing,
				}
			}

			for _, rh := range ent.sess.RoutineHealth() {
				item := web.RoutineHealth{
					RoutineID:        rh.RoutineID,
					SilentDrops:      rh.SilentDrops,
					ContextResets:    rh.ContextResets,
					ControlCalls:     rh.ControlCalls,
					QuarantineReason: rh.QuarantineReason,
				}
				if !rh.LastSilentDrop.IsZero() {
					item.LastSilentDrop = rh.LastSilentDrop.Format(time.RFC3339)
				}
				if !rh.QuarantinedUntil.IsZero() {
					item.QuarantinedUntil = rh.QuarantinedUntil.Format(time.RFC3339)
				}
				r.RoutineHealth = append(r.RoutineHealth, item)
			}
		}
		res[i] = r
	}
	return res
}

// ReconnectRole 主动触发指定角色会话重连。
func (m *SessionManager) ReconnectRole(roleID string) error {
	m.mu.RLock()
	ent, ok := m.byID[roleID]
	m.mu.RUnlock()
	if !ok || ent == nil || ent.sess == nil {
		return fmt.Errorf("未知角色 %q", roleID)
	}
	if ent.sess.IsPaused() {
		return fmt.Errorf("角色 %q 当前已停止挂机，请先点击「恢复挂机」", roleID)
	}
	ent.sess.ReconnectNow()
	return nil
}

// PauseRole 主动停止指定角色挂机并断开游戏连接（不再自动重连）。
func (m *SessionManager) PauseRole(roleID string) error {
	m.mu.RLock()
	ent, ok := m.byID[roleID]
	m.mu.RUnlock()
	if !ok || ent == nil || ent.sess == nil {
		return fmt.Errorf("未知角色 %q", roleID)
	}
	ent.sess.Pause()
	return nil
}

// ResumeRole 恢复指定角色挂机并重新上线。
func (m *SessionManager) ResumeRole(roleID string) error {
	m.mu.RLock()
	ent, ok := m.byID[roleID]
	m.mu.RUnlock()
	if !ok || ent == nil || ent.sess == nil {
		return fmt.Errorf("未知角色 %q", roleID)
	}
	ent.sess.Resume()
	return nil
}

// PauseAllRoles 停止当前节点下所有已纳管角色的挂机并断开游戏连接，返回受影响角色数。
func (m *SessionManager) PauseAllRoles() int {
	m.mu.RLock()
	sessions := make([]*client.RoleSession, 0, len(m.entries))
	for _, ent := range m.entries {
		if ent.sess != nil {
			sessions = append(sessions, ent.sess)
		}
	}
	m.mu.RUnlock()
	count := 0
	for _, sess := range sessions {
		if sess.State() == client.StateClosed {
			continue
		}
		sess.Pause()
		count++
	}
	return count
}

// ResumeAllRoles 恢复当前节点下所有处于停止挂机状态的角色，返回恢复的角色数。
func (m *SessionManager) ResumeAllRoles() int {
	m.mu.RLock()
	sessions := make([]*client.RoleSession, 0, len(m.entries))
	for _, ent := range m.entries {
		if ent.sess != nil {
			sessions = append(sessions, ent.sess)
		}
	}
	m.mu.RUnlock()
	count := 0
	for _, sess := range sessions {
		if sess.IsPaused() {
			sess.Resume()
			count++
		}
	}
	return count
}

// NotifyNetworkChanged 向所有活跃角色会话广播底层网络切换事件。
func (m *SessionManager) NotifyNetworkChanged() {
	m.mu.RLock()
	sessions := make([]*client.RoleSession, 0, len(m.entries))
	for _, ent := range m.entries {
		if ent.sess != nil {
			sessions = append(sessions, ent.sess)
		}
	}
	m.mu.RUnlock()
	for _, sess := range sessions {
		sess.NotifyNetworkChanged()
	}
}

func (m *SessionManager) accountSessionsSnapshot(accountIndex int) []*managedSession {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []*managedSession
	for _, ent := range m.entries {
		if ent.info.AccountIndex == accountIndex {
			out = append(out, ent)
		}
	}
	return out
}
