package client

import "context"

// FunctionProbeEvent 表示例程通过会话探测功能开放或终结状态时产生的只读观测事件。
type FunctionProbeEvent struct {
	FunctionID int32
	Kind       string // "open" | "ended"
	Value      bool   // Kind=="open" 时表示是否开放；Kind=="ended" 时表示是否已终结
}

// FunctionProbeObserver 观测回调，供调度器自动识别未开放/已终结状态。
type FunctionProbeObserver func(FunctionProbeEvent)

type functionProbeObserverKey struct{}

// WithFunctionProbeObserver 向执行上下文注入功能探测观测器。
func WithFunctionProbeObserver(ctx context.Context, fn FunctionProbeObserver) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, functionProbeObserverKey{}, fn)
}

func notifyFunctionProbe(ctx context.Context, ev FunctionProbeEvent) {
	if ctx == nil || ev.FunctionID <= 0 {
		return
	}
	fn, ok := ctx.Value(functionProbeObserverKey{}).(FunctionProbeObserver)
	if !ok || fn == nil {
		return
	}
	fn(ev)
}
