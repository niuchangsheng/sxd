// Package app 封装神仙道助手的运行时编排、角色舰队管理与跨平台可嵌入引擎实现。
package app

import (
	"context"
	"log/slog"
	"sync"
)

// MultiHandler 将单条 slog 记录并发分发到多个目标 Handler（控制台、内存环形缓冲、本地轮转文件等）。
type MultiHandler struct {
	mu       sync.RWMutex
	handlers []slog.Handler
}

// NewMultiHandler 创建复合日志处理器。
func NewMultiHandler(handlers ...slog.Handler) *MultiHandler {
	cp := make([]slog.Handler, 0, len(handlers))
	for _, h := range handlers {
		if h != nil {
			cp = append(cp, h)
		}
	}
	return &MultiHandler{handlers: cp}
}

// AddHandler 运行时追加子处理器（线程安全）。
func (m *MultiHandler) AddHandler(h slog.Handler) {
	if h == nil {
		return
	}
	m.mu.Lock()
	m.handlers = append(m.handlers, h)
	m.mu.Unlock()
}

func (m *MultiHandler) snapshot() []slog.Handler {
	m.mu.RLock()
	hs := append([]slog.Handler(nil), m.handlers...)
	m.mu.RUnlock()
	return hs
}

// Enabled 当任一子处理器允许该日志级别时返回 true。
func (m *MultiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.snapshot() {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

// Handle 将日志记录写入所有启用了对应级别的子处理器。
func (m *MultiHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, h := range m.snapshot() {
		if h.Enabled(ctx, r.Level) {
			_ = h.Handle(ctx, r)
		}
	}
	return nil
}

// WithAttrs 为所有子处理器附加固定字段并返回新组合实例。
func (m *MultiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hs := m.snapshot()
	next := make([]slog.Handler, 0, len(hs))
	for _, h := range hs {
		next = append(next, h.WithAttrs(attrs))
	}
	return &MultiHandler{handlers: next}
}

// WithGroup 为所有子处理器附加字段分组并返回新组合实例。
func (m *MultiHandler) WithGroup(name string) slog.Handler {
	hs := m.snapshot()
	next := make([]slog.Handler, 0, len(hs))
	for _, h := range hs {
		next = append(next, h.WithGroup(name))
	}
	return &MultiHandler{handlers: next}
}
