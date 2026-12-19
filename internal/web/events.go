package web

import (
	"sync"
	"sync/atomic"
	"time"
)

// Event 表示推送给跨端 UI 的实时事件。
type Event struct {
	ID     uint64 `json:"id"`
	Type   string `json:"type"`
	Time   string `json:"time"`
	RoleID string `json:"role_id,omitempty"`
	Data   any    `json:"data,omitempty"`
}

// EventBroker 线程安全的非阻塞事件扇出中心，为 SSE (/api/v1/events) 提供实时广播。
type EventBroker struct {
	mu      sync.RWMutex
	subs    map[uint64]chan Event
	nextSub uint64
	seq     atomic.Uint64
}

// NewEventBroker 创建新的实时事件总线。
func NewEventBroker() *EventBroker {
	return &EventBroker{
		subs: make(map[uint64]chan Event),
	}
}

// Subscribe 注册一个订阅者通道，返回只读事件通道与取消订阅函数。
func (b *EventBroker) Subscribe(bufSize int) (<-chan Event, func()) {
	if bufSize <= 0 {
		bufSize = 64
	}
	ch := make(chan Event, bufSize)

	b.mu.Lock()
	b.nextSub++
	id := b.nextSub
	b.subs[id] = ch
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if existing, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(existing)
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Publish 非阻塞地向所有当前订阅者广播一条事件；慢消费者通道满时丢弃新事件以绝不阻塞业务线程。
func (b *EventBroker) Publish(eventType, roleID string, data any) Event {
	ev := Event{
		ID:     b.seq.Add(1),
		Type:   eventType,
		Time:   time.Now().Format(time.RFC3339),
		RoleID: roleID,
		Data:   data,
	}

	b.mu.RLock()
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	b.mu.RUnlock()
	return ev
}

// SubscriberCount 返回当前在线 SSE 订阅者数量。
func (b *EventBroker) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs)
}
