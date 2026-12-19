// Package web 提供基于 Go 内嵌文件系统（go:embed）的 Web 控制台与 /api/v1 控制面服务，
// 支持多节点远程控制、实时 SSE 事件流、元宝红线审计与实时日志检索。
//
// @author Ateng
// @since 2026-10-08
package web

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// LogEntry 单条日志结构体，供前端实时控制台与跨端客户端展示。
type LogEntry struct {
	Time      string            `json:"time"`
	Timestamp string            `json:"timestamp,omitempty"`
	Level     string            `json:"level"`
	RoleID    string            `json:"role_id,omitempty"`
	Message   string            `json:"message"`
	Attrs     map[string]string `json:"attrs,omitempty"`
}

// LogBuffer 环形内存日志收集缓冲区，实现 slog.Handler 接口。
type LogBuffer struct {
	maxSize  int
	minLevel slog.Level
	entries  []LogEntry
	onAppend func(LogEntry)
	mu       sync.RWMutex
}

// NewLogBuffer 创建指定容量的内存日志缓冲区。
func NewLogBuffer(maxSize int) *LogBuffer {
	if maxSize <= 0 {
		maxSize = 500
	}
	return &LogBuffer{
		maxSize:  maxSize,
		minLevel: slog.LevelInfo,
		entries:  make([]LogEntry, 0, maxSize),
	}
}

// SetMinLevel 设置缓冲区允许接收的最低日志级别。
func (b *LogBuffer) SetMinLevel(level slog.Level) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.minLevel = level
}

// SetOnAppend 注册日志追加回调（例如向 SSE EventBroker 实时广播）。
func (b *LogBuffer) SetOnAppend(fn func(LogEntry)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.onAppend = fn
}

// Enabled 报告是否启用特定级别的日志记录。
func (b *LogBuffer) Enabled(ctx context.Context, level slog.Level) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return level >= b.minLevel
}

// Handle 将日志记录存入环形缓冲区，提取 role_id 与结构化字段并对敏感键脱敏。
func (b *LogBuffer) Handle(ctx context.Context, r slog.Record) error {
	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}
	entry := LogEntry{
		Time:      t.Format(time.TimeOnly),
		Timestamp: t.Format(time.RFC3339),
		Level:     r.Level.String(),
		Message:   r.Message,
	}

	if r.NumAttrs() > 0 {
		attrs := make(map[string]string, r.NumAttrs())
		r.Attrs(func(a slog.Attr) bool {
			k := a.Key
			v := redactIfSensitive(k, a.Value.String())
			if k == "role_id" {
				entry.RoleID = v
			}
			attrs[k] = v
			return true
		})
		if len(attrs) > 0 {
			entry.Attrs = attrs
		}
	}

	b.mu.Lock()
	if len(b.entries) >= b.maxSize {
		b.entries = append(b.entries[1:], entry)
	} else {
		b.entries = append(b.entries, entry)
	}
	cb := b.onAppend
	b.mu.Unlock()

	if cb != nil {
		cb(entry)
	}
	return nil
}

// WithAttrs 实现 slog.Handler 接口。
func (b *LogBuffer) WithAttrs(attrs []slog.Attr) slog.Handler {
	return b
}

// WithGroup 实现 slog.Handler 接口。
func (b *LogBuffer) WithGroup(name string) slog.Handler {
	return b
}

// GetLogs 获取当前缓冲区中的全部日志切片副本。
func (b *LogBuffer) GetLogs() []LogEntry {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if len(b.entries) == 0 {
		return []LogEntry{}
	}

	res := make([]LogEntry, len(b.entries))
	copy(res, b.entries)
	return res
}

// QueryLogs 按角色、最低级别、关键词与条数上限检索日志（返回最新 limit 条，保持时间正序）。
func (b *LogBuffer) QueryLogs(roleID, minLevel, query string, limit int) []LogEntry {
	all := b.GetLogs()
	minRank := parseLevelRank(minLevel)
	qLower := strings.ToLower(strings.TrimSpace(query))

	filtered := make([]LogEntry, 0, len(all))
	for _, e := range all {
		if roleID != "" && e.RoleID != roleID {
			continue
		}
		if minRank > 0 && parseLevelRank(e.Level) < minRank {
			continue
		}
		if qLower != "" && !logMatchesQuery(e, qLower) {
			continue
		}
		filtered = append(filtered, e)
	}

	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return filtered
}

func parseLevelRank(level string) int {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "DEBUG":
		return 1
	case "INFO":
		return 2
	case "WARN", "WARNING":
		return 3
	case "ERROR":
		return 4
	default:
		return 0
	}
}

func logMatchesQuery(e LogEntry, qLower string) bool {
	if strings.Contains(strings.ToLower(e.Message), qLower) {
		return true
	}
	if strings.Contains(strings.ToLower(e.RoleID), qLower) {
		return true
	}
	for k, v := range e.Attrs {
		if strings.Contains(strings.ToLower(k), qLower) || strings.Contains(strings.ToLower(v), qLower) {
			return true
		}
	}
	return false
}

func redactIfSensitive(key, val string) string {
	k := strings.ToLower(key)
	for _, s := range []string{"cookie", "password", "passwd", "api_token", "secret", "authorization"} {
		if strings.Contains(k, s) {
			if val == "" {
				return ""
			}
			return fmt.Sprintf("***(len=%d)", len(val))
		}
	}
	return val
}
