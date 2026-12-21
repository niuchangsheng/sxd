package app

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"sxd-pie-ng/internal/web"
)

const (
	maxManualDetailSnapshotsPerRole = 24
	maxAutoDetailSnapshotsPerRole   = 30
)

type roleDetailHistoryDisk struct {
	Version int                                      `json:"version"`
	Roles   map[string][]web.RoleDetailHistoryRecord `json:"roles"`
}

// roleDetailHistoryStore 提供角色详细属性历史快照的线程安全持久化存储（支持每日自动快照与手动命名快照）。
type roleDetailHistoryStore struct {
	mu      sync.RWMutex
	path    string
	nowFunc func() time.Time
	seq     atomic.Uint64
	roles   map[string][]web.RoleDetailHistoryRecord
}

func newRoleDetailHistoryStore(path string) *roleDetailHistoryStore {
	st := &roleDetailHistoryStore{
		path:    path,
		nowFunc: time.Now,
		roles:   make(map[string][]web.RoleDetailHistoryRecord),
	}
	if path != "" {
		st.loadFromDisk()
	}
	return st
}

func roleDetailHistoryPathFromCache(cachePath string) string {
	if strings.TrimSpace(cachePath) == "" {
		return ""
	}
	dir := filepath.Dir(cachePath)
	base := filepath.Base(cachePath)
	if strings.HasPrefix(base, "role_inspector_cache") {
		return filepath.Join(dir, strings.Replace(base, "role_inspector_cache", "role_detail_history", 1))
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if ext == "" {
		ext = ".json"
	}
	return filepath.Join(dir, stem+"_history"+ext)
}

func (s *roleDetailHistoryStore) now() time.Time {
	if s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

func (s *roleDetailHistoryStore) nextID(now time.Time) string {
	return fmt.Sprintf("snap-%d-%d", now.UnixMilli(), s.seq.Add(1))
}

func (s *roleDetailHistoryStore) loadFromDisk() {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var disk roleDetailHistoryDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		slog.Warn("读取角色属性历史快照失败，将忽略旧文件", "path", s.path, "error", err)
		return
	}
	for roleID, list := range disk.Roles {
		valid := make([]web.RoleDetailHistoryRecord, 0, len(list))
		for _, rec := range list {
			if rec.ID == "" || rec.Snapshot == nil {
				continue
			}
			valid = append(valid, rec)
		}
		if len(valid) > 0 {
			sortHistoryRecordsDesc(valid)
			s.roles[roleID] = valid
		}
	}
}

func (s *roleDetailHistoryStore) saveLocked() {
	if s.path == "" {
		return
	}
	disk := roleDetailHistoryDisk{
		Version: 1,
		Roles:   s.roles,
	}
	data, err := json.Marshal(disk)
	if err != nil {
		slog.Warn("序列化角色属性历史快照失败", "path", s.path, "error", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		slog.Warn("创建历史快照目录失败", "path", s.path, "error", err)
		return
	}
	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		slog.Warn("写入历史快照临时文件失败", "path", tmpPath, "error", err)
		return
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		slog.Warn("提交历史快照文件失败", "path", s.path, "error", err)
		_ = os.Remove(tmpPath)
	}
}

func cloneRoleDetailSnapshot(src *web.RoleDetailSnapshot) *web.RoleDetailSnapshot {
	if src == nil {
		return nil
	}
	raw, err := json.Marshal(src)
	if err != nil {
		cp := *src
		return &cp
	}
	var out web.RoleDetailSnapshot
	if err := json.Unmarshal(raw, &out); err != nil {
		cp := *src
		return &cp
	}
	return &out
}

func sortHistoryRecordsDesc(list []web.RoleDetailHistoryRecord) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CapturedAt != list[j].CapturedAt {
			return list[i].CapturedAt > list[j].CapturedAt
		}
		return list[i].ID > list[j].ID
	})
}

func pruneHistoryRecords(list []web.RoleDetailHistoryRecord) []web.RoleDetailHistoryRecord {
	sortHistoryRecordsDesc(list)
	out := make([]web.RoleDetailHistoryRecord, 0, len(list))
	manualCount := 0
	autoCount := 0
	for _, rec := range list {
		if rec.Kind == "manual" {
			if manualCount >= maxManualDetailSnapshotsPerRole {
				continue
			}
			manualCount++
			out = append(out, rec)
		} else {
			if autoCount >= maxAutoDetailSnapshotsPerRole {
				continue
			}
			autoCount++
			out = append(out, rec)
		}
	}
	return out
}

// List 返回指定角色的所有历史快照（按采集时间倒序，最新在前）。
func (s *roleDetailHistoryStore) List(roleID string) []web.RoleDetailHistoryRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.roles[roleID]
	if len(src) == 0 {
		return []web.RoleDetailHistoryRecord{}
	}
	out := make([]web.RoleDetailHistoryRecord, len(src))
	for i, rec := range src {
		rec.Snapshot = cloneRoleDetailSnapshot(rec.Snapshot)
		out[i] = rec
	}
	return out
}

// EnsureDailyAuto 为主角每天保留首份自动快照（作为当日成长对比基准）；当日已有自动快照时不覆盖。
func (s *roleDetailHistoryStore) EnsureDailyAuto(roleID string, snap *web.RoleDetailSnapshot) {
	if s == nil || roleID == "" || snap == nil || !snap.IsMainRole {
		return
	}
	now := s.now()
	todayPrefix := now.Format("2006-01-02")

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.roles[roleID] {
		if existing.Kind == "auto" && strings.HasPrefix(existing.CapturedAt, todayPrefix) {
			return
		}
	}

	cp := cloneRoleDetailSnapshot(snap)
	cp.FromCache = false
	rec := web.RoleDetailHistoryRecord{
		ID:         s.nextID(now),
		RoleID:     roleID,
		Label:      now.Format("01-02") + " 每日自动快照",
		Kind:       "auto",
		CapturedAt: now.Format(time.RFC3339),
		Snapshot:   cp,
	}
	s.roles[roleID] = pruneHistoryRecords(append(s.roles[roleID], rec))
	s.saveLocked()
}

// SaveManual 保存一条用户主动创建的命名属性快照。
func (s *roleDetailHistoryStore) SaveManual(roleID, label string, snap *web.RoleDetailSnapshot) *web.RoleDetailHistoryRecord {
	if s == nil || roleID == "" || snap == nil {
		return nil
	}
	now := s.now()
	cleanLabel := strings.TrimSpace(label)
	if runes := []rune(cleanLabel); len(runes) > 48 {
		cleanLabel = string(runes[:48])
	}
	if cleanLabel == "" {
		if snap.IsMainRole || snap.PartnerName == "" {
			cleanLabel = now.Format("01-02 15:04") + " 手动快照"
		} else {
			cleanLabel = fmt.Sprintf("%s · %s", snap.PartnerName, now.Format("01-02 15:04"))
		}
	}

	cp := cloneRoleDetailSnapshot(snap)
	cp.FromCache = false
	rec := web.RoleDetailHistoryRecord{
		ID:         s.nextID(now),
		RoleID:     roleID,
		Label:      cleanLabel,
		Kind:       "manual",
		CapturedAt: now.Format(time.RFC3339),
		Snapshot:   cp,
	}

	s.mu.Lock()
	s.roles[roleID] = pruneHistoryRecords(append(s.roles[roleID], rec))
	s.saveLocked()
	s.mu.Unlock()

	ret := rec
	ret.Snapshot = cloneRoleDetailSnapshot(rec.Snapshot)
	return &ret
}

// Delete 删除指定角色下的某条历史快照，返回是否命中删除。
func (s *roleDetailHistoryStore) Delete(roleID, snapshotID string) bool {
	if s == nil || roleID == "" || snapshotID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.roles[roleID]
	idx := -1
	for i, rec := range list {
		if rec.ID == snapshotID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	next := make([]web.RoleDetailHistoryRecord, 0, len(list)-1)
	next = append(next, list[:idx]...)
	next = append(next, list[idx+1:]...)
	if len(next) == 0 {
		delete(s.roles, roleID)
	} else {
		s.roles[roleID] = next
	}
	s.saveLocked()
	return true
}
