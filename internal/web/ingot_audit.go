package web

import (
	"sync"
	"time"
)

// IngotRecord 单笔元宝余额变动审计记录（0 元宝红线守卫核心数据）。
type IngotRecord struct {
	Time   string `json:"time"`
	RoleID string `json:"role_id"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	Alert  bool   `json:"alert"`
}

// IngotAuditSummary 元宝红线审计汇总视图。
type IngotAuditSummary struct {
	AlertCount int              `json:"alert_count"`
	TodayDate  string           `json:"today_date"`
	TodayDelta map[string]int64 `json:"today_delta"`
	Records    []IngotRecord    `json:"records"`
}

// IngotAuditLog 线程安全的元宝变动环形审计日志，检测到负变动 (delta < 0) 立即触发告警。
type IngotAuditLog struct {
	mu         sync.RWMutex
	maxRecords int
	records    []IngotRecord
	alertCount int
	todayDate  string
	todayDelta map[string]int64
	broker     *EventBroker
	nowFn      func() time.Time
}

// NewIngotAuditLog 创建元宝红线审计记录器。
func NewIngotAuditLog(maxRecords int, broker *EventBroker) *IngotAuditLog {
	if maxRecords <= 0 {
		maxRecords = 500
	}
	now := time.Now()
	return &IngotAuditLog{
		maxRecords: maxRecords,
		records:    make([]IngotRecord, 0, maxRecords),
		todayDate:  now.Format("2006-01-02"),
		todayDelta: make(map[string]int64),
		broker:     broker,
		nowFn:      time.Now,
	}
}

// SetBroker 动态绑定事件总线，用于推送 ingot_change / ingot_alert 实时事件。
func (l *IngotAuditLog) SetBroker(broker *EventBroker) {
	l.mu.Lock()
	l.broker = broker
	l.mu.Unlock()
}

// Record 记录一笔元宝余额变动；当 after < before 时自动标记 Alert=true 并广播红线告警事件。
func (l *IngotAuditLog) Record(roleID string, before, after int64) IngotRecord {
	now := l.nowFn()
	day := now.Format("2006-01-02")
	delta := after - before
	rec := IngotRecord{
		Time:   now.Format(time.RFC3339),
		RoleID: roleID,
		Before: before,
		After:  after,
		Delta:  delta,
		Alert:  delta < 0,
	}

	l.mu.Lock()
	if l.todayDate != day {
		l.todayDate = day
		l.todayDelta = make(map[string]int64)
	}
	l.todayDelta[roleID] += delta
	if rec.Alert {
		l.alertCount++
	}
	if len(l.records) >= l.maxRecords {
		l.records = append(l.records[1:], rec)
	} else {
		l.records = append(l.records, rec)
	}
	broker := l.broker
	l.mu.Unlock()

	if broker != nil {
		broker.Publish("ingot_change", roleID, rec)
		if rec.Alert {
			broker.Publish("ingot_alert", roleID, rec)
		}
	}
	return rec
}

// AlertCount 返回进程启动以来累计触发的元宝负变动告警次数。
func (l *IngotAuditLog) AlertCount() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.alertCount
}

// TodayDelta 返回指定角色今日累计元宝净变动。
func (l *IngotAuditLog) TodayDelta(roleID string) int64 {
	nowDay := l.nowFn().Format("2006-01-02")
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.todayDate != nowDay {
		return 0
	}
	return l.todayDelta[roleID]
}

// Summary 返回完整审计汇总副本。
func (l *IngotAuditLog) Summary() IngotAuditSummary {
	nowDay := l.nowFn().Format("2006-01-02")
	l.mu.RLock()
	defer l.mu.RUnlock()

	deltaMap := make(map[string]int64, len(l.todayDelta))
	if l.todayDate == nowDay {
		for k, v := range l.todayDelta {
			deltaMap[k] = v
		}
	}
	recs := make([]IngotRecord, len(l.records))
	copy(recs, l.records)

	return IngotAuditSummary{
		AlertCount: l.alertCount,
		TodayDate:  nowDay,
		TodayDelta: deltaMap,
		Records:    recs,
	}
}
