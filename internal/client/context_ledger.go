// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件维护「业务上下文账本」：记录最近发送动作的模块/例程切换与 96/0
// 控制面调用，用于静默丢包归因和会话治理。
package client

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const contextLedgerSize = 32

type contextEntry struct {
	at       time.Time
	routine  string
	module   uint16
	actionID uint32
}

type contextLedgerSnapshot struct {
	switches     int
	controlCalls int
	entries      []contextEntry
}

// contextLedger 只统计业务上下文切换：Module 0（0/6、心跳等基础请求）
// 不计入切换；Module 96 的 96/0 计入控制面调用，并视为一次上下文变化。
type contextLedger struct {
	mu           sync.Mutex
	lastModule   uint16
	switches     int
	controlCalls int
	entries      [contextLedgerSize]contextEntry
	n            int
}

func (l *contextLedger) record(routine string, actionID uint32) {
	module := uint16(actionID >> 16)
	l.mu.Lock()
	defer l.mu.Unlock()

	if module != 0 {
		if l.lastModule != 0 && l.lastModule != module {
			l.switches++
		}
		l.lastModule = module
	}
	if module == 96 {
		l.controlCalls++
	}
	l.entries[l.n%contextLedgerSize] = contextEntry{
		at:       time.Now(),
		routine:  routine,
		module:   module,
		actionID: actionID,
	}
	l.n++
}

func (l *contextLedger) snapshot() contextLedgerSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.n
	if n > contextLedgerSize {
		n = contextLedgerSize
	}
	entries := make([]contextEntry, 0, n)
	start := l.n - n
	for i := start; i < l.n; i++ {
		entries = append(entries, l.entries[i%contextLedgerSize])
	}
	return contextLedgerSnapshot{
		switches:     l.switches,
		controlCalls: l.controlCalls,
		entries:      entries,
	}
}

func (s contextLedgerSnapshot) recentIDs() string {
	if len(s.entries) == 0 {
		return ""
	}
	parts := make([]string, 0, len(s.entries))
	for _, e := range s.entries {
		parts = append(parts, fmt.Sprintf("%s:%d/0x%08X", e.routine, e.module, e.actionID))
	}
	return strings.Join(parts, ",")
}

func formatAction(actionID uint32) string {
	return fmt.Sprintf("0x%08X (Mod %d, Act %d)", actionID, actionID>>16, actionID&0xFFFF)
}
