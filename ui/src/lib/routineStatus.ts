import type { RoleRoutineStatus, RoutineRuntimeStatus, RoutineStatus } from '@/types/api'

export interface StatusMeta {
  id: RoutineRuntimeStatus
  label: string
  shortLabel: string
  bg: string
  border: string
  color: string
  dot: string
  muted?: boolean
}

// 配色语义收敛：
// - 亮绿色 (--ok)：仅用于「执行中」与「今日已完结」
// - 柔和蓝 (--info)：用于「等待下次」与「冷却等待」
// - 中性灰：用于「排队中」（未跑过/队列等待），消除大面积绿色视觉噪音
// - 琥珀黄 (--warn) / 警示红 (--danger)：用于「资源不足」与「异常隔离」
// - 弱化灰 (muted)：用于「未开放 / 已终结 / 已停用」
export const ROUTINE_STATUS_META: Record<RoutineRuntimeStatus, StatusMeta> = {
  running: {
    id: 'running',
    label: '执行中',
    shortLabel: '执行中',
    bg: 'var(--ok-soft)',
    border: 'var(--ok-border)',
    color: 'var(--ok)',
    dot: 'var(--ok)',
  },
  completed: {
    id: 'completed',
    label: '今日已完结',
    shortLabel: '已完结',
    bg: 'var(--ok-soft)',
    border: 'var(--ok-border)',
    color: 'var(--ok)',
    dot: 'var(--ok)',
  },
  waiting_next: {
    id: 'waiting_next',
    label: '等待下次',
    shortLabel: '等待下次',
    bg: 'var(--info-soft)',
    border: 'var(--info-border)',
    color: 'var(--info)',
    dot: 'var(--info)',
  },
  queued: {
    id: 'queued',
    label: '排队中',
    shortLabel: '排队中',
    bg: 'var(--bg-subtle)',
    border: 'var(--border-strong)',
    color: 'var(--text-secondary)',
    dot: 'var(--text-muted)',
  },
  waiting_resource: {
    id: 'waiting_resource',
    label: '资源不足',
    shortLabel: '待资源',
    bg: 'var(--warn-soft)',
    border: 'var(--warn-border)',
    color: 'var(--warn)',
    dot: 'var(--warn)',
  },
  cooling: {
    id: 'cooling',
    label: '冷却等待',
    shortLabel: '冷却中',
    bg: 'var(--info-soft)',
    border: 'var(--info-border)',
    color: 'var(--info)',
    dot: 'var(--info)',
  },
  quarantined: {
    id: 'quarantined',
    label: '异常隔离',
    shortLabel: '已隔离',
    bg: 'var(--danger-soft)',
    border: 'var(--danger-border)',
    color: 'var(--danger)',
    dot: 'var(--danger)',
  },
  not_open: {
    id: 'not_open',
    label: '未开放',
    shortLabel: '未开放',
    bg: 'var(--bg-subtle)',
    border: 'var(--border-strong)',
    color: 'var(--text-secondary)',
    dot: 'var(--text-muted)',
    muted: true,
  },
  ended: {
    id: 'ended',
    label: '已终结',
    shortLabel: '已终结',
    bg: 'var(--bg-subtle)',
    border: 'var(--border)',
    color: 'var(--text-muted)',
    dot: 'var(--text-muted)',
    muted: true,
  },
  disabled: {
    id: 'disabled',
    label: '已停用',
    shortLabel: '已停用',
    bg: 'var(--bg-subtle)',
    border: 'var(--border)',
    color: 'var(--text-muted)',
    dot: 'var(--text-muted)',
    muted: true,
  },
}

export const STATUS_FILTER_OPTIONS: Array<{ id: 'all' | RoutineRuntimeStatus; label: string }> = [
  { id: 'all', label: '全部' },
  { id: 'running', label: '执行中' },
  { id: 'completed', label: '今日已完结' },
  { id: 'waiting_next', label: '等待下次' },
  { id: 'queued', label: '排队中' },
  { id: 'waiting_resource', label: '资源不足' },
  { id: 'cooling', label: '冷却等待' },
  { id: 'not_open', label: '未开放' },
  { id: 'ended', label: '已终结' },
  { id: 'quarantined', label: '异常隔离' },
  { id: 'disabled', label: '已停用' },
]

// 兼容旧版节点返回的 "HH:MM:SS" / "MM-DD HH:MM" 时钟串，判断是否为未来时刻。
function isFutureRoutineClock(raw?: string): boolean {
  if (!raw) return false
  const s = raw.trim()
  if (!s) return false
  const now = new Date()
  const hms = /^(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(s)
  if (hms) {
    const dt = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate(),
      Number(hms[1]),
      Number(hms[2]),
      hms[3] ? Number(hms[3]) : 0,
    )
    return dt.getTime() > now.getTime() + 5000
  }
  const mdhm = /^(\d{2})-(\d{2})\s+(\d{2}):(\d{2})$/.exec(s)
  if (mdhm) {
    let dt = new Date(
      now.getFullYear(),
      Number(mdhm[1]) - 1,
      Number(mdhm[2]),
      Number(mdhm[3]),
      Number(mdhm[4]),
      0,
    )
    // 处理跨年 12-31 -> 01-01
    if (dt.getTime() < now.getTime() - 180 * 86400 * 1000) {
      dt = new Date(
        now.getFullYear() + 1,
        Number(mdhm[1]) - 1,
        Number(mdhm[2]),
        Number(mdhm[3]),
        Number(mdhm[4]),
        0,
      )
    }
    return dt.getTime() > now.getTime() + 5000
  }
  return false
}

// 紧凑展示时钟文本：当日 "HH:MM:SS" 裁剪为 "HH:MM"，跨日保留 "MM-DD HH:MM"。
export function formatCompactClock(raw?: string): string {
  if (!raw) return ''
  const s = raw.trim()
  if (/^\d{2}:\d{2}:\d{2}$/.test(s)) {
    return s.slice(0, 5)
  }
  return s
}

export function effectiveRoutineStatus(
  item: Pick<
    RoutineStatus | RoleRoutineStatus,
    'status' | 'state' | 'enabled' | 'running' | 'run_count' | 'next_run_at'
  >,
): RoutineRuntimeStatus {
  if (item.running || item.status === 'running') return 'running'
  // 向下兼容旧版后端返回的 ready：按 run_count 与 next_run_at 精准拆分
  if (item.status === 'ready') {
    if ((item.run_count ?? 0) > 0 && isFutureRoutineClock(item.next_run_at)) {
      return 'waiting_next'
    }
    return 'queued'
  }
  if (item.status && item.status in ROUTINE_STATUS_META) {
    return item.status as RoutineRuntimeStatus
  }
  if (!item.enabled || item.state === 'Disabled') return 'disabled'
  if (item.state === 'Cooling') return 'cooling'
  if ((item.run_count ?? 0) > 0 && isFutureRoutineClock(item.next_run_at)) {
    return 'waiting_next'
  }
  return 'queued'
}

export function getStatusMeta(status: RoutineRuntimeStatus): StatusMeta {
  return ROUTINE_STATUS_META[status] ?? ROUTINE_STATUS_META.queued
}

export function formatStatusBadgeText(
  item: Pick<
    RoutineStatus | RoleRoutineStatus,
    'status' | 'state' | 'enabled' | 'running' | 'cooling_until' | 'next_run_at' | 'run_count'
  >,
): string {
  const st = effectiveRoutineStatus(item)
  const meta = getStatusMeta(st)
  if (st === 'waiting_next') {
    const t = formatCompactClock(item.next_run_at)
    return t ? `${meta.shortLabel} · ${t}` : meta.label
  }
  if ((st === 'cooling' || st === 'waiting_resource' || st === 'quarantined') && item.cooling_until) {
    const t = formatCompactClock(item.cooling_until)
    return `${meta.shortLabel} · 至 ${t}`
  }
  return meta.label
}

export function formatDurationMs(ms?: number): string {
  if (!ms || ms <= 0) return '—'
  if (ms < 1000) return `${ms} ms`
  const sec = ms / 1000
  if (sec < 60) return `${sec.toFixed(1)} s`
  const m = Math.floor(sec / 60)
  const rem = Math.round(sec % 60)
  return `${m}m ${rem}s`
}

export function progressItemStyle(status: string): {
  label: string
  bg: string
  border: string
  color: string
} {
  switch (status) {
    case 'done':
      return {
        label: '已完成',
        bg: 'var(--ok-soft)',
        border: 'var(--ok-border)',
        color: 'var(--ok)',
      }
    case 'running':
      return {
        label: '进行中',
        bg: 'var(--ok-soft)',
        border: 'var(--ok-border)',
        color: 'var(--ok)',
      }
    case 'blocked':
      return {
        label: '受阻',
        bg: 'var(--warn-soft)',
        border: 'var(--warn-border)',
        color: 'var(--warn)',
      }
    case 'failed':
      return {
        label: '失败',
        bg: 'var(--danger-soft)',
        border: 'var(--danger-border)',
        color: 'var(--danger)',
      }
    case 'skipped':
      return {
        label: '已跳过',
        bg: 'var(--bg-subtle)',
        border: 'var(--border)',
        color: 'var(--text-muted)',
      }
    default:
      return {
        label: '待执行',
        bg: 'var(--info-soft)',
        border: 'var(--info-border)',
        color: 'var(--info)',
      }
  }
}
