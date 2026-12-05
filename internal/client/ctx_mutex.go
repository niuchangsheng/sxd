// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件提供可被 context 取消的互斥锁，用于串行化可能长时间阻塞的操作
// （主动重建会话、平台 Web 换票），避免短超时调用方在 mutex 上无限等待。
package client

import "context"

// ctxMutex 是一个容量为 1 的 channel 信号量实现的互斥锁。
// 与 sync.Mutex 不同，Lock 会同时监听 ctx.Done()，调用方 ctx 到期即可返回，
// 不会被前一个持有者（例如正在等待 60 秒重连完成的 EnsureFreshConnection）长期阻塞。
type ctxMutex struct {
	ch chan struct{}
}

func newCtxMutex() *ctxMutex {
	m := &ctxMutex{ch: make(chan struct{}, 1)}
	m.ch <- struct{}{}
	return m
}

// Lock 获取锁；ctx 取消时返回 ctx.Err() 且不持有锁。
func (m *ctxMutex) Lock(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.ch:
		return nil
	}
}

// Unlock 释放锁。必须由成功 Lock 的调用方执行恰好一次。
func (m *ctxMutex) Unlock() {
	m.ch <- struct{}{}
}
