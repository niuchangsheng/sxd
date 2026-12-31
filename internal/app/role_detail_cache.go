package app

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"sxd-pie-ng/internal/web"
)

// DefaultRoleInspectorCacheTTL 为主角详细属性与资源总览的默认本地缓存过期时间（1 天）。
const DefaultRoleInspectorCacheTTL = 24 * time.Hour

type roleDetailCacheEntry struct {
	CachedAt  time.Time               `json:"cached_at"`
	ExpiresAt time.Time               `json:"expires_at"`
	Snapshot  *web.RoleDetailSnapshot `json:"snapshot"`
}

type roleResourcesCacheEntry struct {
	CachedAt  time.Time                  `json:"cached_at"`
	ExpiresAt time.Time                  `json:"expires_at"`
	Snapshot  *web.RoleResourcesSnapshot `json:"snapshot"`
}

type roleCultivationCacheEntry struct {
	CachedAt  time.Time                    `json:"cached_at"`
	ExpiresAt time.Time                    `json:"expires_at"`
	Snapshot  *web.RoleCultivationSnapshot `json:"snapshot"`
}

type roleTeamSystemsCacheEntry struct {
	CachedAt  time.Time                    `json:"cached_at"`
	ExpiresAt time.Time                    `json:"expires_at"`
	Snapshot  *web.RoleTeamSystemsSnapshot `json:"snapshot"`
}

type roleInspectorCacheDisk struct {
	Version      int                                   `json:"version"`
	Details      map[string]*roleDetailCacheEntry      `json:"details"`
	Resources    map[string]*roleResourcesCacheEntry   `json:"resources"`
	Cultivations map[string]*roleCultivationCacheEntry `json:"cultivations,omitempty"`
	TeamSystems  map[string]*roleTeamSystemsCacheEntry `json:"team_systems,omitempty"`
}

// roleInspectorCache 提供带磁盘持久化的内存缓存（默认 24 小时过期）。
type roleInspectorCache struct {
	mu        sync.RWMutex
	path      string
	ttl       time.Duration
	nowFunc   func() time.Time
	details      map[string]*roleDetailCacheEntry
	resources    map[string]*roleResourcesCacheEntry
	cultivations map[string]*roleCultivationCacheEntry
	teamSystems  map[string]*roleTeamSystemsCacheEntry
}

func newRoleInspectorCache(path string, ttl time.Duration) *roleInspectorCache {
	if ttl <= 0 {
		ttl = DefaultRoleInspectorCacheTTL
	}
	c := &roleInspectorCache{
		path:      path,
		ttl:       ttl,
		nowFunc:   time.Now,
		details:      make(map[string]*roleDetailCacheEntry),
		resources:    make(map[string]*roleResourcesCacheEntry),
		cultivations: make(map[string]*roleCultivationCacheEntry),
		teamSystems:  make(map[string]*roleTeamSystemsCacheEntry),
	}
	if path != "" {
		c.loadFromDisk()
	}
	return c
}

func detailCacheKey(roleID string, playerRoleID int32) string {
	return fmt.Sprintf("%s:%d", roleID, playerRoleID)
}

func (c *roleInspectorCache) now() time.Time {
	if c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}

func (c *roleInspectorCache) loadFromDisk() {
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return
	}
	var disk roleInspectorCacheDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		slog.Warn("读取角色属性/资源本地缓存失败，将忽略旧缓存", "path", c.path, "error", err)
		return
	}
	now := c.now()
	for k, e := range disk.Details {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			c.details[k] = e
		}
	}
	for k, e := range disk.Resources {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			c.resources[k] = e
		}
	}
	if disk.Version >= 3 {
		for k, e := range disk.Cultivations {
			if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
				c.cultivations[k] = e
			}
		}
	}
	for k, e := range disk.TeamSystems {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			c.teamSystems[k] = e
		}
	}
}

func (c *roleInspectorCache) saveLocked() {
	if c.path == "" {
		return
	}
	now := c.now()
	disk := roleInspectorCacheDisk{
		Version:      3,
		Details:      make(map[string]*roleDetailCacheEntry, len(c.details)),
		Resources:    make(map[string]*roleResourcesCacheEntry, len(c.resources)),
		Cultivations: make(map[string]*roleCultivationCacheEntry, len(c.cultivations)),
		TeamSystems:  make(map[string]*roleTeamSystemsCacheEntry, len(c.teamSystems)),
	}
	for k, e := range c.details {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			disk.Details[k] = e
		}
	}
	for k, e := range c.resources {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			disk.Resources[k] = e
		}
	}
	for k, e := range c.cultivations {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			disk.Cultivations[k] = e
		}
	}
	for k, e := range c.teamSystems {
		if e != nil && e.Snapshot != nil && now.Before(e.ExpiresAt) {
			disk.TeamSystems[k] = e
		}
	}
	data, err := json.Marshal(disk)
	if err != nil {
		slog.Warn("序列化角色属性/资源本地缓存失败", "path", c.path, "error", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		slog.Warn("创建本地缓存目录失败", "path", c.path, "error", err)
		return
	}
	tmpPath := c.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		slog.Warn("写入角色属性/资源本地缓存临时文件失败", "path", tmpPath, "error", err)
		return
	}
	if err := os.Rename(tmpPath, c.path); err != nil {
		slog.Warn("提交角色属性/资源本地缓存文件失败", "path", c.path, "error", err)
		_ = os.Remove(tmpPath)
	}
}

func (c *roleInspectorCache) GetDetail(roleID string, playerRoleID int32) (*web.RoleDetailSnapshot, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.details[detailCacheKey(roleID, playerRoleID)]
	if !ok || e == nil || e.Snapshot == nil {
		return nil, false
	}
	if !c.now().Before(e.ExpiresAt) {
		return nil, false
	}
	cp := *e.Snapshot
	cp.FromCache = true
	cp.CachedAt = e.CachedAt.Format(time.RFC3339)
	cp.ExpiresAt = e.ExpiresAt.Format(time.RFC3339)
	cp.CacheTTLSec = int64(c.ttl.Seconds())
	return &cp, true
}

func (c *roleInspectorCache) PutDetail(roleID string, requestedPRID int32, snap *web.RoleDetailSnapshot) {
	if snap == nil {
		return
	}
	now := c.now()
	exp := now.Add(c.ttl)
	snap.FromCache = false
	snap.CachedAt = now.Format(time.RFC3339)
	snap.ExpiresAt = exp.Format(time.RFC3339)
	snap.CacheTTLSec = int64(c.ttl.Seconds())

	stored := *snap
	entry := &roleDetailCacheEntry{
		CachedAt:  now,
		ExpiresAt: exp,
		Snapshot:  &stored,
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.details[detailCacheKey(roleID, requestedPRID)] = entry
	if snap.SelectedPlayerRoleID > 0 {
		c.details[detailCacheKey(roleID, snap.SelectedPlayerRoleID)] = entry
	}
	if snap.IsMainRole {
		c.details[detailCacheKey(roleID, 0)] = entry
	}
	c.saveLocked()
}

func (c *roleInspectorCache) GetResources(roleID string) (*web.RoleResourcesSnapshot, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.resources[roleID]
	if !ok || e == nil || e.Snapshot == nil {
		return nil, false
	}
	if !c.now().Before(e.ExpiresAt) {
		return nil, false
	}
	cp := *e.Snapshot
	cp.FromCache = true
	cp.CachedAt = e.CachedAt.Format(time.RFC3339)
	cp.ExpiresAt = e.ExpiresAt.Format(time.RFC3339)
	cp.CacheTTLSec = int64(c.ttl.Seconds())
	return &cp, true
}

func (c *roleInspectorCache) PutResources(roleID string, snap *web.RoleResourcesSnapshot) {
	if snap == nil {
		return
	}
	now := c.now()
	exp := now.Add(c.ttl)
	snap.FromCache = false
	snap.CachedAt = now.Format(time.RFC3339)
	snap.ExpiresAt = exp.Format(time.RFC3339)
	snap.CacheTTLSec = int64(c.ttl.Seconds())

	stored := *snap
	entry := &roleResourcesCacheEntry{
		CachedAt:  now,
		ExpiresAt: exp,
		Snapshot:  &stored,
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.resources[roleID] = entry
	c.saveLocked()
}

// roleInspectorCacheFileName 返回按节点名隔离的缓存文件名，避免同主机多实例互相覆盖磁盘缓存。
func roleInspectorCacheFileName(nodeName string) string {
	var b []byte
	for i := 0; i < len(nodeName); i++ {
		ch := nodeName[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b = append(b, ch)
		}
	}
	if len(b) == 0 {
		return "role_inspector_cache.json"
	}
	return "role_inspector_cache_" + string(b) + ".json"
}

// routineStateFileName 返回按节点名隔离的当日玩法运行状态持久化文件名（位于 data/runtime/）。
func routineStateFileName(nodeName string) string {
	var b []byte
	for i := 0; i < len(nodeName); i++ {
		ch := nodeName[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b = append(b, ch)
		}
	}
	if len(b) == 0 {
		return "routine_state.json"
	}
	return "routine_state_" + string(b) + ".json"
}

// ingotAuditFileName 返回按节点名隔离的元宝红线审计流水持久化文件名（位于 data/runtime/）。
func ingotAuditFileName(nodeName string) string {
	var b []byte
	for i := 0; i < len(nodeName); i++ {
		ch := nodeName[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b = append(b, ch)
		}
	}
	if len(b) == 0 {
		return "ingot_audit.json"
	}
	return "ingot_audit_" + string(b) + ".json"
}


func (c *roleInspectorCache) GetCultivation(roleID string, playerRoleID int32) (*web.RoleCultivationSnapshot, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.cultivations[detailCacheKey(roleID, playerRoleID)]
	if !ok || e == nil || e.Snapshot == nil || !c.now().Before(e.ExpiresAt) {
		return nil, false
	}
	cp := *e.Snapshot
	cp.FromCache = true
	cp.CachedAt = e.CachedAt.Format(time.RFC3339)
	cp.ExpiresAt = e.ExpiresAt.Format(time.RFC3339)
	cp.CacheTTLSec = int64(c.ttl.Seconds())
	return &cp, true
}

func (c *roleInspectorCache) PutCultivation(roleID string, requestedPRID int32, snap *web.RoleCultivationSnapshot) {
	if snap == nil {
		return
	}
	now := c.now()
	exp := now.Add(c.ttl)
	snap.FromCache = false
	snap.CachedAt = now.Format(time.RFC3339)
	snap.ExpiresAt = exp.Format(time.RFC3339)
	snap.CacheTTLSec = int64(c.ttl.Seconds())
	stored := *snap
	entry := &roleCultivationCacheEntry{CachedAt: now, ExpiresAt: exp, Snapshot: &stored}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cultivations[detailCacheKey(roleID, requestedPRID)] = entry
	if snap.SelectedPlayerRoleID > 0 {
		c.cultivations[detailCacheKey(roleID, snap.SelectedPlayerRoleID)] = entry
	}
	if snap.IsMainRole {
		c.cultivations[detailCacheKey(roleID, 0)] = entry
	}
	c.saveLocked()
}

func (c *roleInspectorCache) GetTeamSystems(roleID string) (*web.RoleTeamSystemsSnapshot, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.teamSystems[roleID]
	if !ok || e == nil || e.Snapshot == nil || !c.now().Before(e.ExpiresAt) {
		return nil, false
	}
	cp := *e.Snapshot
	cp.FromCache = true
	cp.CachedAt = e.CachedAt.Format(time.RFC3339)
	cp.ExpiresAt = e.ExpiresAt.Format(time.RFC3339)
	cp.CacheTTLSec = int64(c.ttl.Seconds())
	return &cp, true
}

func (c *roleInspectorCache) PutTeamSystems(roleID string, snap *web.RoleTeamSystemsSnapshot) {
	if snap == nil {
		return
	}
	now := c.now()
	exp := now.Add(c.ttl)
	snap.FromCache = false
	snap.CachedAt = now.Format(time.RFC3339)
	snap.ExpiresAt = exp.Format(time.RFC3339)
	snap.CacheTTLSec = int64(c.ttl.Seconds())
	stored := *snap
	entry := &roleTeamSystemsCacheEntry{CachedAt: now, ExpiresAt: exp, Snapshot: &stored}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.teamSystems[roleID] = entry
	c.saveLocked()
}
