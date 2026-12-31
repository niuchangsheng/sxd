package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	ingotAuditDiskVersion       = 1
	defaultIngotAuditMaxRecords = 2000
)

// IngotRecord 单笔元宝余额变动审计记录（0 元宝红线守卫核心数据）。
type IngotRecord struct {
	Time   string `json:"time"`
	RoleID string `json:"role_id"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	Alert  bool   `json:"alert"`
	// Source 标识变动来源："realtime" 为在线实时属性推送，"sync" 为跨重启/重连全量资产同步差额。
	Source string `json:"source,omitempty"`
}

// IngotBalanceSnapshot 记录角色最近一次观测到的元宝余额基线，用于跨重启/离线差额审计。
type IngotBalanceSnapshot struct {
	Ingots    int64  `json:"ingots"`
	UpdatedAt string `json:"updated_at"`
}

// IngotAuditSummary 元宝红线审计汇总视图。
type IngotAuditSummary struct {
	AlertCount int              `json:"alert_count"`
	TodayDate  string           `json:"today_date"`
	TodayDelta map[string]int64 `json:"today_delta"`
	Records    []IngotRecord    `json:"records"`
}

type ingotAuditDisk struct {
	Version     int                             `json:"version"`
	UpdatedAt   string                          `json:"updated_at"`
	AlertCount  int                             `json:"alert_count"`
	TodayDate   string                          `json:"today_date"`
	TodayDelta  map[string]int64                `json:"today_delta"`
	LastBalance map[string]IngotBalanceSnapshot `json:"last_balance,omitempty"`
	Records     []IngotRecord                   `json:"records"`
}

// IngotAuditLog 线程安全的元宝变动环形审计日志，检测到负变动 (delta < 0) 立即触发告警。
// 支持通过 EnablePersistence 将流水、当日净变动、告警计数与角色余额基线原子落盘至 data/runtime/。
type IngotAuditLog struct {
	mu          sync.RWMutex
	saveMu      sync.Mutex // 串行化磁盘写入；加锁顺序恒为 saveMu -> mu，避免阻塞读且防止旧快照覆盖新快照
	maxRecords  int
	records     []IngotRecord
	alertCount  int
	todayDate   string
	todayDelta  map[string]int64
	lastBalance map[string]IngotBalanceSnapshot
	persistPath string
	broker      *EventBroker
	nowFn       func() time.Time
}

// NewIngotAuditLog 创建元宝红线审计记录器。
func NewIngotAuditLog(maxRecords int, broker *EventBroker) *IngotAuditLog {
	if maxRecords <= 0 {
		maxRecords = 500
	}
	now := time.Now()
	return &IngotAuditLog{
		maxRecords:  maxRecords,
		records:     make([]IngotRecord, 0, min(maxRecords, 512)),
		todayDate:   now.Format("2006-01-02"),
		todayDelta:  make(map[string]int64),
		lastBalance: make(map[string]IngotBalanceSnapshot),
		broker:      broker,
		nowFn:       time.Now,
	}
}

// SetBroker 动态绑定事件总线，用于推送 ingot_change / ingot_alert 实时事件。
func (l *IngotAuditLog) SetBroker(broker *EventBroker) {
	l.mu.Lock()
	l.broker = broker
	l.mu.Unlock()
}

// EnablePersistence 启用流水持久化：自动加载历史 JSON 并在每次元宝变动或基线更新时原子落盘。
func (l *IngotAuditLog) EnablePersistence(path string) error {
	cleanPath := strings.TrimSpace(path)

	l.saveMu.Lock()
	defer l.saveMu.Unlock()

	if cleanPath == "" {
		l.mu.Lock()
		l.persistPath = ""
		l.mu.Unlock()
		return nil
	}

	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		l.mu.Lock()
		l.persistPath = cleanPath
		hasPending := len(l.records) > 0 || len(l.lastBalance) > 0
		l.mu.Unlock()
		if errors.Is(err, os.ErrNotExist) {
			if hasPending {
				return l.writeDiskLocked()
			}
			return nil
		}
		return err
	}

	var disk ingotAuditDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		l.mu.Lock()
		l.persistPath = cleanPath
		l.mu.Unlock()
		return err
	}

	now := l.nowFn()
	today := now.Format("2006-01-02")

	l.mu.Lock()
	l.persistPath = cleanPath

	loadedRecords := disk.Records
	if len(loadedRecords) > l.maxRecords {
		loadedRecords = loadedRecords[len(loadedRecords)-l.maxRecords:]
	}

	// 合并磁盘历史与调用 EnablePersistence 前可能已写入的内存记录
	merged := make([]IngotRecord, 0, min(len(loadedRecords)+len(l.records), l.maxRecords))
	merged = append(merged, loadedRecords...)
	merged = append(merged, l.records...)
	if len(merged) > l.maxRecords {
		merged = merged[len(merged)-l.maxRecords:]
	}
	l.records = merged

	loadedAlerts := disk.AlertCount
	if loadedAlerts < 0 {
		loadedAlerts = 0
	}
	l.alertCount += loadedAlerts
	recordAlerts := 0
	for _, rec := range l.records {
		if rec.Alert || rec.Delta < 0 {
			recordAlerts++
		}
	}
	if l.alertCount < recordAlerts {
		l.alertCount = recordAlerts
	}

	// 恢复当日净变动（跨零点自动归零）
	restoredToday := make(map[string]int64)
	if disk.TodayDate == today {
		for k, v := range disk.TodayDelta {
			restoredToday[k] = v
		}
	}
	if l.todayDate == today {
		for k, v := range l.todayDelta {
			restoredToday[k] += v
		}
	}
	l.todayDate = today
	l.todayDelta = restoredToday

	// 恢复各角色最近已知余额基线（内存已有新值时以内存为准）
	if l.lastBalance == nil {
		l.lastBalance = make(map[string]IngotBalanceSnapshot)
	}
	for roleID, snap := range disk.LastBalance {
		if _, exists := l.lastBalance[roleID]; !exists {
			l.lastBalance[roleID] = snap
		}
	}
	// 兜底：若旧文件没有 last_balance，从最后一条流水推导基线
	for _, rec := range loadedRecords {
		if rec.RoleID == "" {
			continue
		}
		if _, exists := l.lastBalance[rec.RoleID]; !exists {
			l.lastBalance[rec.RoleID] = IngotBalanceSnapshot{
				Ingots:    rec.After,
				UpdatedAt: rec.Time,
			}
		}
	}
	l.mu.Unlock()
	return nil
}

// Record 记录一笔实时元宝余额变动；当 after < before 时自动标记 Alert=true 并广播红线告警事件。
func (l *IngotAuditLog) Record(roleID string, before, after int64) IngotRecord {
	return l.recordWithSource(roleID, before, after, "realtime")
}

// ObserveBalance 在网关握手完成全量角色资产同步后登记最新元宝余额。
// 首次见到该角色时仅持久化基线，不生成伪变动；若与持久化基线相比余额发生变化，
// 则记录一条 source="sync" 的跨重启/离线变动流水（若减少则立刻触发红线告警）。
func (l *IngotAuditLog) ObserveBalance(roleID string, ingots int64) (IngotRecord, bool) {
	if roleID == "" || ingots < 0 {
		return IngotRecord{}, false
	}

	now := l.nowFn()
	nowStr := now.Format(time.RFC3339)

	l.mu.Lock()
	if l.lastBalance == nil {
		l.lastBalance = make(map[string]IngotBalanceSnapshot)
	}
	prev, exists := l.lastBalance[roleID]
	if !exists {
		l.lastBalance[roleID] = IngotBalanceSnapshot{
			Ingots:    ingots,
			UpdatedAt: nowStr,
		}
		needPersist := l.persistPath != ""
		l.mu.Unlock()
		if needPersist {
			l.persistBestEffort()
		}
		return IngotRecord{}, false
	}
	if prev.Ingots == ingots {
		l.mu.Unlock()
		return IngotRecord{}, false
	}
	rec, broker, needPersist := l.appendRecordLocked(now, roleID, prev.Ingots, ingots, "sync")
	l.mu.Unlock()

	if needPersist {
		l.persistBestEffort()
	}
	if rec.Alert {
		slog.Warn("检测到离线或跨重启期间元宝减少（0 元宝红线告警）",
			"role_id", roleID,
			"before", rec.Before,
			"after", rec.After,
			"delta", rec.Delta,
		)
	} else {
		slog.Info("检测到离线或跨重启期间元宝增加",
			"role_id", roleID,
			"before", rec.Before,
			"after", rec.After,
			"delta", rec.Delta,
		)
	}
	if broker != nil {
		broker.Publish("ingot_change", roleID, rec)
		if rec.Alert {
			broker.Publish("ingot_alert", roleID, rec)
		}
	}
	return rec, true
}

func (l *IngotAuditLog) recordWithSource(roleID string, before, after int64, source string) IngotRecord {
	now := l.nowFn()
	l.mu.Lock()
	rec, broker, needPersist := l.appendRecordLocked(now, roleID, before, after, source)
	l.mu.Unlock()

	if needPersist {
		l.persistBestEffort()
	}
	if broker != nil {
		broker.Publish("ingot_change", roleID, rec)
		if rec.Alert {
			broker.Publish("ingot_alert", roleID, rec)
		}
	}
	return rec
}

func (l *IngotAuditLog) appendRecordLocked(now time.Time, roleID string, before, after int64, source string) (IngotRecord, *EventBroker, bool) {
	day := now.Format("2006-01-02")
	nowStr := now.Format(time.RFC3339)
	delta := after - before
	rec := IngotRecord{
		Time:   nowStr,
		RoleID: roleID,
		Before: before,
		After:  after,
		Delta:  delta,
		Alert:  delta < 0,
		Source: source,
	}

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
	if l.lastBalance == nil {
		l.lastBalance = make(map[string]IngotBalanceSnapshot)
	}
	l.lastBalance[roleID] = IngotBalanceSnapshot{
		Ingots:    after,
		UpdatedAt: nowStr,
	}
	return rec, l.broker, l.persistPath != ""
}

// Flush 主动将当前内存审计状态原子刷新到持久化文件（供停机收尾调用）。
func (l *IngotAuditLog) Flush() error {
	l.saveMu.Lock()
	defer l.saveMu.Unlock()
	return l.writeDiskLocked()
}

func (l *IngotAuditLog) persistBestEffort() {
	l.saveMu.Lock()
	defer l.saveMu.Unlock()
	if err := l.writeDiskLocked(); err != nil {
		slog.Warn("持久化元宝审计流水失败", "error", err)
	}
}

// writeDiskLocked 必须在持有 l.saveMu 的前提下调用，内部只短时持有 l.mu.RLock 拷贝快照后落盘。
func (l *IngotAuditLog) writeDiskLocked() error {
	now := l.nowFn()
	nowDay := now.Format("2006-01-02")

	l.mu.RLock()
	path := l.persistPath
	if path == "" {
		l.mu.RUnlock()
		return nil
	}
	deltaMap := make(map[string]int64, len(l.todayDelta))
	if l.todayDate == nowDay {
		for k, v := range l.todayDelta {
			deltaMap[k] = v
		}
	}
	balMap := make(map[string]IngotBalanceSnapshot, len(l.lastBalance))
	for k, v := range l.lastBalance {
		balMap[k] = v
	}
	recs := make([]IngotRecord, len(l.records))
	copy(recs, l.records)
	disk := ingotAuditDisk{
		Version:     ingotAuditDiskVersion,
		UpdatedAt:   now.Format(time.RFC3339),
		AlertCount:  l.alertCount,
		TodayDate:   nowDay,
		TodayDelta:  deltaMap,
		LastBalance: balMap,
		Records:     recs,
	}
	l.mu.RUnlock()

	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// AlertCount 返回累计触发的元宝负变动告警次数。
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

// LastBalance 返回指定角色最近已知的元宝余额快照副本。
func (l *IngotAuditLog) LastBalance(roleID string) (IngotBalanceSnapshot, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	snap, ok := l.lastBalance[roleID]
	return snap, ok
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
