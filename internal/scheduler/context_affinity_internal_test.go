package scheduler

import (
	"context"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
)

type affinityRoutine struct {
	name string
	key  string
	prio RoutinePriority
}

func (r *affinityRoutine) Name() string              { return r.name }
func (r *affinityRoutine) Priority() RoutinePriority { return r.prio }
func (r *affinityRoutine) Interval() time.Duration   { return time.Minute }
func (r *affinityRoutine) ContextKey() string        { return r.key }
func (r *affinityRoutine) Execute(context.Context, *client.RoleSession, *Jitter) error {
	return nil
}

// TestPickNext_PrefersSameContextAtSamePriority 验证同优先级就绪任务中优先选择
// 与上次执行相同业务上下文的任务，减少跨模块切换。
func TestPickNext_PrefersSameContextAtSamePriority(t *testing.T) {
	s := &RoleScheduler{
		items: []*scheduledItem{
			{routine: &affinityRoutine{name: "module_b", key: "ctx_b", prio: 100}},
			{routine: &affinityRoutine{name: "module_a", key: "ctx_a", prio: 100}},
			{routine: &affinityRoutine{name: "low", key: "ctx_low", prio: 50}},
		},
	}

	// 无历史上下文：保持注册顺序（module_b）。
	item, _ := s.pickNextReadyOrWait()
	if item == nil || item.routine.Name() != "module_b" {
		t.Fatalf("无历史上下文时应按注册顺序选择 module_b, got %v", item)
	}

	// 上次执行 ctx_a：同优先级内应优先 module_a。
	s.lastContextKey = "ctx_a"
	item, _ = s.pickNextReadyOrWait()
	if item == nil || item.routine.Name() != "module_a" {
		t.Fatalf("应优先同上下文 module_a, got %v", item)
	}

	// 更高优先级任务仍然优先，不受上下文亲和影响。
	s.items = append(s.items, &scheduledItem{routine: &affinityRoutine{name: "high", key: "ctx_high", prio: 200}})
	item, _ = s.pickNextReadyOrWait()
	if item == nil || item.routine.Name() != "high" {
		t.Fatalf("高优先级任务应优先, got %v", item)
	}
}

// TestNoteContextLocked_CountsSwitches 验证调度器按任务 ContextKey 统计切换次数。
func TestNoteContextLocked_CountsSwitches(t *testing.T) {
	s := &RoleScheduler{}
	a := &affinityRoutine{name: "a", key: "ctx_a"}
	b := &affinityRoutine{name: "b", key: "ctx_b"}

	s.itemsMu.Lock()
	s.noteContextLocked(a) // 首次不计数
	s.noteContextLocked(a) // 同上下文不计数
	s.noteContextLocked(b) // +1
	s.noteContextLocked(b) // 不计数
	s.noteContextLocked(a) // +1
	s.itemsMu.Unlock()

	if got := s.ContextSwitches(); got != 2 {
		t.Fatalf("context switches = %d, want 2", got)
	}
	if s.lastContextKey != "ctx_a" {
		t.Fatalf("lastContextKey = %q, want ctx_a", s.lastContextKey)
	}
}
