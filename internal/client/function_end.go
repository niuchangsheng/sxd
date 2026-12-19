// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件实现已终结功能列表的查询、会话内缓存与实时推送失效
// (Mod_FunctionEnd_Base.is_game_function_end, Module 127, Action 0 / 4)。
//
// 玩法达到上限终结后（如吉星高照 54、拜关公 55、魔王试炼 68、喜从天降 70、
// 灵脉 85、世界 Boss 39），奖励转为每日「功能终结礼包」(127/1 -> 127/2)，
// 原玩法面板在领完终结礼包前仍可能显示剩余次数，但发业务写包会被服务端静默丢弃。
// 通过 127/0 统一前置探测并缓存，可从源头消除这类已终结玩法的静默丢包超时。
package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// 已终结功能列表缓存与失败退避策略（包级变量，便于单测缩短窗口）。
//
// 功能终结状态单调递增（已终结功能不会回退）；30 分钟 TTL 配合角色升级自动失效、
// 127/4 notify_function_end 实时更新及超时退避，兼顾零漏判与零请求风暴。
var (
	functionEndCacheTTL          = 30 * time.Minute
	functionEndStaleRetryBackoff = 2 * time.Minute
	functionEndColdRetryBackoff  = 30 * time.Second
)

// RefreshFunctionEndStatus 拉取当前角色已终结功能列表 (127/0) 并刷新本地缓存。
func (s *RoleSession) RefreshFunctionEndStatus(ctx context.Context) (map[int32]bool, error) {
	pkt := protocol.BuildIsGameFunctionEndPacket()
	timeout := s.callTimeout(8*time.Second, 300*time.Millisecond)
	cCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, err := s.Call(cCtx, pkt, protocol.ActionIDIsGameFunctionEnd)
	if err != nil {
		return nil, fmt.Errorf("is game function end: %w", err)
	}
	if resp == nil {
		return nil, errors.New("empty function end response")
	}
	statuses, err := protocol.ParseIsGameFunctionEndResult(resp.Payload)
	if err != nil {
		return nil, err
	}

	ended := make(map[int32]bool, len(statuses))
	for _, st := range statuses {
		if st.Ended {
			ended[int32(st.FunctionID)] = true
		}
	}

	curLevel := s.GetPlayerState().Level
	s.functionEndMu.Lock()
	s.functionEnd = ended
	s.functionEndAt = time.Now()
	s.functionEndLevel = curLevel
	s.functionEndRetryAfter = time.Time{}
	s.functionEndMu.Unlock()
	return ended, nil
}

// CachedFunctionEnded 零发包读取当前会话已缓存的功能终结状态。
//
// 返回 (ended, known)：缓存尚未加载时 known=false；已加载时返回本地缓存结果。
func (s *RoleSession) CachedFunctionEnded(functionID int32) (ended bool, known bool) {
	s.functionEndMu.RLock()
	cached := s.functionEnd
	s.functionEndMu.RUnlock()
	if cached == nil {
		return false, false
	}
	return cached[functionID], true
}

// IsFunctionEnded 判断指定功能是否已被服务端终结（转为功能终结礼包）。
//
// 优先命中 30 分钟会话缓存（角色升级或收到 127/4 推送后自动更新）；
// 若缓存为空/过期则拉取 127/0；已有缓存且刷新超时时沿用旧缓存并进入 2 分钟退避。
func (s *RoleSession) IsFunctionEnded(ctx context.Context, functionID int32) (bool, error) {
	ended, err := s.RefreshFunctionEndStatusIfStale(ctx)
	if err != nil {
		return false, err
	}
	isEnded := ended[functionID]
	notifyFunctionProbe(ctx, FunctionProbeEvent{
		FunctionID: functionID,
		Kind:       "ended",
		Value:      isEnded,
	})
	return isEnded, nil
}

// RefreshFunctionEndStatusIfStale 仅在缓存为空/过期（或角色升级）时刷新 127/0。
func (s *RoleSession) RefreshFunctionEndStatusIfStale(ctx context.Context) (map[int32]bool, error) {
	now := time.Now()
	curLevel := s.GetPlayerState().Level

	s.functionEndMu.RLock()
	cached := s.functionEnd
	fetchedAt := s.functionEndAt
	cachedLevel := s.functionEndLevel
	retryAfter := s.functionEndRetryAfter
	s.functionEndMu.RUnlock()

	leveledUp := curLevel > 0 && cachedLevel > 0 && curLevel > cachedLevel
	if cached != nil && !leveledUp {
		if now.Sub(fetchedAt) < functionEndCacheTTL || now.Before(retryAfter) {
			return cached, nil
		}
	}
	if cached == nil && now.Before(retryAfter) {
		return nil, fmt.Errorf("is game function end: retry cooldown active: %w", context.DeadlineExceeded)
	}

	ended, err := s.RefreshFunctionEndStatus(ctx)
	if err != nil {
		isConnAbort := errors.Is(err, ErrNotConnected) || errors.Is(err, ErrSessionClosed) || errors.Is(err, context.Canceled)
		if cached != nil && !isConnAbort {
			backoff := functionEndStaleRetryBackoff
			s.functionEndMu.Lock()
			s.functionEndRetryAfter = time.Now().Add(backoff)
			s.functionEndMu.Unlock()
			slog.Info("功能终结列表刷新无回包，沿用已有缓存并暂缓刷新",
				"role_id", s.RoleID(), "retry_in", backoff, "err", err)
			return cached, nil
		}
		if cached == nil && errors.Is(err, context.DeadlineExceeded) && !isConnAbort {
			s.functionEndMu.Lock()
			s.functionEndRetryAfter = time.Now().Add(functionEndColdRetryBackoff)
			s.functionEndMu.Unlock()
		}
		return nil, err
	}
	return ended, nil
}

// applyFunctionEndNotify 处理服务端主动推送的 127/4 notify_function_end ([Short function_id])。
//
// 若当前已有缓存，立即将新终结的功能 ID 写入（复制 map 保证并发读安全）；
// 同时清空时间戳以促使下一次检查顺便刷新完整清单。
func (s *RoleSession) applyFunctionEndNotify(payload []byte) {
	var fid int32
	hasID := false
	if len(payload) >= 2 {
		r := protocol.NewReader(payload)
		if id, err := r.ReadInt16(); err == nil && id > 0 {
			fid = int32(id)
			hasID = true
		}
	}
	s.functionEndMu.Lock()
	if hasID && s.functionEnd != nil {
		next := make(map[int32]bool, len(s.functionEnd)+1)
		for k, v := range s.functionEnd {
			next[k] = v
		}
		next[fid] = true
		s.functionEnd = next
	}
	s.functionEndAt = time.Time{}
	s.functionEndMu.Unlock()
	if hasID {
		slog.Info("收到服务端功能终结通知，已更新本地缓存",
			"role_id", s.RoleID(), "function_id", fid)
	}
}
