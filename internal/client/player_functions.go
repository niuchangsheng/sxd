// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件实现角色已开放功能列表的查询与缓存 (Mod_Player_Base.get_player_function)。
package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// 已开放功能列表缓存与失败退避策略（包级变量，便于单测缩短窗口）。
//
// 功能开放状态只在角色升级或推进剧情时单调递增（已开放功能不会回退）；
// 30 分钟 TTL 配合「角色升级立即失效」与「刷新超时沿用旧缓存 + 退避」，
// 可彻底避免 5 分钟缓存过期叠加瞬时抖动时连续多个玩法一起重发 0/6 引发超时风暴。
var (
	playerFunctionsCacheTTL          = 30 * time.Minute
	playerFunctionsStaleRetryBackoff = 2 * time.Minute
	playerFunctionsColdRetryBackoff  = 30 * time.Second
)

// RefreshPlayerFunctions 拉取当前角色已开放功能列表并刷新本地缓存。
func (s *RoleSession) RefreshPlayerFunctions(ctx context.Context) (map[int32]bool, error) {
	pkt := protocol.BuildGetPlayerFunctionsPacket(s.LastActionID())
	timeout := s.callTimeout(8*time.Second, 300*time.Millisecond)
	cCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	resp, err := s.Call(cCtx, pkt, protocol.ActionIDPlayerGetFunctions)
	if err != nil {
		return nil, fmt.Errorf("get player functions: %w", err)
	}
	if resp == nil {
		return nil, errors.New("empty player functions response")
	}
	functions, err := protocol.ParsePlayerFunctionsResponse(resp.Payload)
	if err != nil {
		return nil, err
	}

	open := make(map[int32]bool, len(functions))
	for _, f := range functions {
		// 服务端只下发已开放条目；isPlayed 仅表示是否体验过，不影响开放判定。
		open[f.ID] = true
	}

	curLevel := s.GetPlayerState().Level
	s.functionMu.Lock()
	s.functionOpen = open
	s.functionAt = time.Now()
	s.functionLevel = curLevel
	s.functionRetryAfter = time.Time{}
	s.functionMu.Unlock()
	return open, nil
}

// CachedFunctionOpen 零发包读取当前会话已缓存的功能开放状态。
//
// 返回 (open, known)：缓存尚未加载时 known=false；已加载时返回本地缓存结果。
// 适用于对登录首包上下文敏感的玩法（如结缘宝箱）以及调度器中间件快速放行，
// 避免无谓发送 0/6 或不稳定的 0/69 探测包。
func (s *RoleSession) CachedFunctionOpen(functionID int32) (open bool, known bool) {
	s.functionMu.RLock()
	cached := s.functionOpen
	s.functionMu.RUnlock()
	if cached == nil {
		return false, false
	}
	return cached[functionID], true
}

// IsFunctionOpen 判断指定功能当前是否对角色开放。
//
// 优先使用会话内缓存（30 分钟有效，角色升级时自动失效）；缓存过期或尚未加载时
// 调用 RefreshPlayerFunctions。
//   - 若已有历史缓存且本次 0/6 刷新仅因网络/服务端瞬时超时失败，沿用已有缓存并
//     进入短退避窗口，防止后续多个玩法连续触发 0/6 超时风暴；
//   - 若冷启动缓存为空且 0/6 超时，同样进入短退避窗口快速返回错误；
//   - 返回错误表示无法确定开放状态（网络/协议异常），调用方不应把错误当成“未开放”，
//     但也应立即跳过对应玩法，禁止继续向服务端发送可能被静默丢弃的业务请求。
func (s *RoleSession) IsFunctionOpen(ctx context.Context, functionID int32) (bool, error) {
	open, err := s.RefreshPlayerFunctionsIfStale(ctx)
	if err != nil {
		return false, err
	}
	isOpen := open[functionID]
	notifyFunctionProbe(ctx, FunctionProbeEvent{
		FunctionID: functionID,
		Kind:       "open",
		Value:      isOpen,
	})
	return isOpen, nil
}

// RefreshPlayerFunctionsIfStale 仅在缓存为空/过期（或角色升级）时刷新，供需要批量判定的调用方使用。
func (s *RoleSession) RefreshPlayerFunctionsIfStale(ctx context.Context) (map[int32]bool, error) {
	now := time.Now()
	curLevel := s.GetPlayerState().Level

	s.functionMu.RLock()
	cached := s.functionOpen
	fetchedAt := s.functionAt
	cachedLevel := s.functionLevel
	retryAfter := s.functionRetryAfter
	s.functionMu.RUnlock()

	leveledUp := curLevel > 0 && cachedLevel > 0 && curLevel > cachedLevel
	if cached != nil && !leveledUp {
		if now.Sub(fetchedAt) < playerFunctionsCacheTTL || now.Before(retryAfter) {
			return cached, nil
		}
	}
	if cached == nil && now.Before(retryAfter) {
		return nil, fmt.Errorf("get player functions: retry cooldown active: %w", context.DeadlineExceeded)
	}

	open, err := s.RefreshPlayerFunctions(ctx)
	if err != nil {
		isConnAbort := errors.Is(err, ErrNotConnected) || errors.Is(err, ErrSessionClosed) || errors.Is(err, context.Canceled)
		if cached != nil && !isConnAbort {
			backoff := playerFunctionsStaleRetryBackoff
			s.functionMu.Lock()
			s.functionRetryAfter = time.Now().Add(backoff)
			s.functionMu.Unlock()
			slog.Info("功能开放列表刷新无回包，沿用已有缓存并暂缓刷新",
				"role_id", s.RoleID(), "retry_in", backoff, "err", err)
			return cached, nil
		}
		if cached == nil && errors.Is(err, context.DeadlineExceeded) && !isConnAbort {
			s.functionMu.Lock()
			s.functionRetryAfter = time.Now().Add(playerFunctionsColdRetryBackoff)
			s.functionMu.Unlock()
		}
		return nil, err
	}
	return open, nil
}
