// Package client 提供特定区服角色的独立 TCP Socket 长连接会话、登录态维护与心跳保活状态机。
//
// 本文件提供会话连接健康度指标快照 (SessionMetrics)，用于控制台观测与断线诊断。
package client

import "time"

// SessionMetrics 描述单条角色会话的运行时连接健康指标快照。
type SessionMetrics struct {
	ConnGeneration        uint64 `json:"conn_generation"`
	ConnAgeSec            int64  `json:"conn_age_sec"`
	LastRxAgeSec          int64  `json:"last_rx_age_sec"`
	PassiveDisconnects    uint64 `json:"passive_disconnects"`
	IntentionalReconnects uint64 `json:"intentional_reconnects"`
	HandshakeFailures     uint64 `json:"handshake_failures"`
	StaleProbeTriggers    uint64 `json:"stale_probe_triggers"`
	CrossSessionActive    bool   `json:"cross_session_active"`
	PlayerStateSynced     bool   `json:"player_state_synced"`
	ContextSwitches       int    `json:"context_switches"`
	ControlPlaneCalls     int    `json:"control_plane_calls"`
	QuarantinedRoutines   int    `json:"quarantined_routines"`
	LastDisconnectReason  string `json:"last_disconnect_reason,omitempty"`
}

// Metrics 返回当前会话的连接健康度指标快照（线程安全）。
func (s *RoleSession) Metrics() SessionMetrics {
	now := time.Now()
	var connAgeSec int64
	// 连接年龄只在 Active 时有意义：断开/重连期间 connSince 仍是上一代建连时间，
	// 继续对外展示会让人误以为连接一直健康存活。
	if s.State() == StateActive {
		if since := s.ConnectionSince(); !since.IsZero() {
			connAgeSec = int64(now.Sub(since).Seconds())
			if connAgeSec < 0 {
				connAgeSec = 0
			}
		}
	}
	var lastRxAgeSec int64
	if lastRx := s.LastRxTime(); !lastRx.IsZero() {
		lastRxAgeSec = int64(now.Sub(lastRx).Seconds())
		if lastRxAgeSec < 0 {
			lastRxAgeSec = 0
		}
	}

	s.stateMu.RLock()
	lastReason := s.lastDisconnectReason
	s.stateMu.RUnlock()

	ledger := s.contextLedger.snapshot()
	quarantined := 0
	for _, rh := range s.RoutineHealth() {
		if !rh.QuarantinedUntil.IsZero() && now.Before(rh.QuarantinedUntil) {
			quarantined++
		}
	}

	return SessionMetrics{
		ConnGeneration:        s.connGeneration.Load(),
		ConnAgeSec:            connAgeSec,
		LastRxAgeSec:          lastRxAgeSec,
		PassiveDisconnects:    s.passiveDisconnects.Load(),
		IntentionalReconnects: s.intentionalReconnects.Load(),
		HandshakeFailures:     s.handshakeFailures.Load(),
		StaleProbeTriggers:    s.staleProbeTriggers.Load(),
		CrossSessionActive:    s.HasCrossSession(),
		PlayerStateSynced:     s.PlayerStateSynced(),
		ContextSwitches:       ledger.switches,
		ControlPlaneCalls:     ledger.controlCalls,
		QuarantinedRoutines:   quarantined,
		LastDisconnectReason:  lastReason,
	}
}

func (s *RoleSession) recordDisconnectReason(err error) {
	if err == nil {
		return
	}
	s.stateMu.Lock()
	s.lastDisconnectReason = err.Error()
	s.stateMu.Unlock()
}
