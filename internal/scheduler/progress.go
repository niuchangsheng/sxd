package scheduler

import (
	"context"
	"strings"
	"time"
)

// 标准玩法运行态标识（供控制面 /api/v1/routines 与前端玩法中心统一消费）。
const (
	StatusRunning         = "running"          // 当前正在执行
	StatusNotOpen         = "not_open"         // 功能未开放（等级门槛或 0/6、0/69 判定未解锁）
	StatusEnded           = "ended"            // 功能已永久终结（127/0 或永久目标已达成）
	StatusCompleted       = "completed"        // 今日已完结（次数耗尽或日常已全部完成）
	StatusWaitingResource = "waiting_resource" // 资源前置受限（体力不足 / 背包已满等）
	StatusWaitingNext     = "waiting_next"     // 已跑过至少一轮的循环/周期任务，等待下次调度时间
	StatusCooling         = "cooling"          // 冷却中 / 等待活动窗口 / 丢包退避中
	StatusQueued          = "queued"           // 排队中（尚未轮到本轮执行或等待调度队列）
	StatusQuarantined     = "quarantined"      // 因连续静默丢包被会话治理隔离
	StatusDisabled        = "disabled"         // 配置或手动停用
	StatusReady           = "ready"            // 兼容旧版客户端的语义别名（现已拆分为 queued / waiting_next）
)

// ProgressItem 表示单条结构化执行明细（例如单个副本扫荡状态、商店单个商品、主线任务节点）。
type ProgressItem struct {
	Key    string `json:"key,omitempty"`
	Label  string `json:"label"`
	Status string `json:"status"` // done | pending | running | skipped | blocked | failed
	Detail string `json:"detail,omitempty"`
}

// RoutineProgress 表示玩法通过上下文上报的实时或最近一次执行进度。
type RoutineProgress struct {
	// StatusHint 可选提示调度器本次执行结果应归类为某种语义状态（如 not_open / ended / completed / waiting_resource）。
	StatusHint string         `json:"status_hint,omitempty"`
	Summary    string         `json:"summary"`
	Items      []ProgressItem `json:"items,omitempty"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// Clone 深拷贝一份进度快照，避免并发读写切片竞态。
func (p *RoutineProgress) Clone() *RoutineProgress {
	if p == nil {
		return nil
	}
	cp := *p
	if len(p.Items) > 0 {
		cp.Items = make([]ProgressItem, len(p.Items))
		copy(cp.Items, p.Items)
	}
	return &cp
}

// RoutineSnapshot 表示单角色单玩法的完整运行态与进度快照。
type RoutineSnapshot struct {
	Status         string           `json:"status"`
	Reason         string           `json:"reason,omitempty"`
	Running        bool             `json:"running,omitempty"`
	StartedAt      time.Time        `json:"started_at,omitempty"`
	LastRunAt      time.Time        `json:"last_run_at,omitempty"`
	LastDurationMs int64            `json:"last_duration_ms,omitempty"`
	NextRunAt      time.Time        `json:"next_run_at,omitempty"`
	CoolingUntil   time.Time        `json:"cooling_until,omitempty"`
	RunCount       int              `json:"run_count"`
	FunctionID     int32            `json:"function_id,omitempty"`
	MinLevel       int32            `json:"min_level,omitempty"`
	Progress       *RoutineProgress `json:"progress,omitempty"`
}

type progressReporterKey struct{}

// ProgressReporterFunc 进度上报回调函数类型。
type ProgressReporterFunc func(RoutineProgress)

// WithProgressReporter 向执行上下文注入进度上报器（由 RoleScheduler 自动装配）。
func WithProgressReporter(ctx context.Context, fn ProgressReporterFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, progressReporterKey{}, fn)
}

// ReportProgress 在玩法执行过程中上报最新结构化进度；若上下文未挂载上报器则安全空操作。
func ReportProgress(ctx context.Context, p RoutineProgress) {
	if ctx == nil {
		return
	}
	fn, ok := ctx.Value(progressReporterKey{}).(ProgressReporterFunc)
	if !ok || fn == nil {
		return
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
	}
	fn(p)
}

// ReportNotOpen 便捷上报「功能未开放」状态与原因。
func ReportNotOpen(ctx context.Context, reason string) {
	ReportProgress(ctx, RoutineProgress{
		StatusHint: StatusNotOpen,
		Summary:    strings.TrimSpace(reason),
	})
}

// ReportEnded 便捷上报「功能已永久终结」状态与原因。
func ReportEnded(ctx context.Context, reason string) {
	ReportProgress(ctx, RoutineProgress{
		StatusHint: StatusEnded,
		Summary:    strings.TrimSpace(reason),
	})
}

// ReportCompleted 便捷上报「今日已完结」状态、摘要与可选明细。
func ReportCompleted(ctx context.Context, summary string, items ...ProgressItem) {
	ReportProgress(ctx, RoutineProgress{
		StatusHint: StatusCompleted,
		Summary:    strings.TrimSpace(summary),
		Items:      items,
	})
}

func classifyCooldownStatus(cdErr *CooldownError, now time.Time) string {
	if cdErr == nil {
		return StatusCooling
	}
	r := strings.TrimSpace(cdErr.Reason)
	switch {
	case strings.Contains(r, "隔离"):
		return StatusQuarantined
	case strings.Contains(r, "未开放") || strings.Contains(r, "未解锁") || strings.Contains(r, "等级不足"):
		return StatusNotOpen
	case strings.Contains(r, "已终结") || strings.Contains(r, "全部通关"):
		return StatusEnded
	case strings.Contains(r, "体力不足") || strings.Contains(r, "背包已满") || strings.Contains(r, "道缘不足"):
		return StatusWaitingResource
	case strings.Contains(r, "今日已完成") ||
		strings.Contains(r, "今日已完结") ||
		strings.Contains(r, "已全部") ||
		strings.Contains(r, "已用尽") ||
		strings.Contains(r, "已耗尽") ||
		strings.Contains(r, "已领完") ||
		strings.Contains(r, "已买空") ||
		strings.Contains(r, "已达上限") ||
		strings.Contains(r, "次数不足") ||
		strings.Contains(r, "无剩余次数"):
		return StatusCompleted
	}
	// 若唤醒时间落在次日 00:00~00:15 且非丢包退避，通常代表今日已完结待零点重置
	if !cdErr.Until.IsZero() && !strings.Contains(r, "丢包") && !strings.Contains(r, "活动未开放") {
		tomorrow := now.AddDate(0, 0, 1)
		dayStart := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 0, 0, 0, tomorrow.Location())
		if !cdErr.Until.Before(dayStart) && cdErr.Until.Before(dayStart.Add(20*time.Minute)) {
			return StatusCompleted
		}
	}
	return StatusCooling
}
