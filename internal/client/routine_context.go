// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件把「当前是哪个 Routine 在发包」注入调用上下文，供会话治理器做
// 按例程的静默丢包归因、上下文重建配额与控制面调用配额。
package client

import "context"

type routineIDKey struct{}

// WithRoutineID 把例程 ID 写入上下文。调度器在调用 Routine 前注入，
// 客户端在 Call/EnsureFreshConnection 等入口读取。
func WithRoutineID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, routineIDKey{}, id)
}

// RoutineIDFromContext 返回上下文中的例程 ID；未注入时返回空串。
func RoutineIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(routineIDKey{}).(string)
	return id
}

// routineID 归一化：空 ID 记为 unknown，便于日志/指标聚合。
func routineID(ctx context.Context) string {
	id := RoutineIDFromContext(ctx)
	if id == "" {
		return "unknown"
	}
	return id
}
