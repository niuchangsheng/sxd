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

export const ROUTINE_STATUS_META: Record<RoutineRuntimeStatus, StatusMeta> = {
  running: {
    id: 'running',
    label: '执行中',
    shortLabel: '执行中',
    bg: 'var(--accent-soft)',
    border: 'var(--accent-border)',
    color: 'var(--accent)',
    dot: 'var(--accent)',
  },
  ready: {
    id: 'ready',
    label: '待命/活跃',
    shortLabel: '待命',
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
  { id: 'ready', label: '待命' },
  { id: 'completed', label: '今日已完结' },
  { id: 'waiting_resource', label: '资源不足' },
  { id: 'cooling', label: '冷却等待' },
  { id: 'not_open', label: '未开放' },
  { id: 'ended', label: '已终结' },
  { id: 'quarantined', label: '异常隔离' },
  { id: 'disabled', label: '已停用' },
]

export function effectiveRoutineStatus(
  item: Pick<RoutineStatus | RoleRoutineStatus, 'status' | 'state' | 'enabled' | 'running'>,
): RoutineRuntimeStatus {
  if (item.running || item.status === 'running') return 'running'
  if (item.status && item.status in ROUTINE_STATUS_META) {
    return item.status as RoutineRuntimeStatus
  }
  if (!item.enabled || item.state === 'Disabled') return 'disabled'
  if (item.state === 'Cooling') return 'cooling'
  return 'ready'
}

export function getStatusMeta(status: RoutineRuntimeStatus): StatusMeta {
  return ROUTINE_STATUS_META[status] ?? ROUTINE_STATUS_META.ready
}

export function formatStatusBadgeText(
  item: Pick<RoutineStatus | RoleRoutineStatus, 'status' | 'state' | 'enabled' | 'running' | 'cooling_until'>,
): string {
  const st = effectiveRoutineStatus(item)
  const meta = getStatusMeta(st)
  if ((st === 'cooling' || st === 'waiting_resource' || st === 'quarantined') && item.cooling_until) {
    return `${meta.shortLabel} · 至 ${item.cooling_until}`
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
        bg: 'var(--accent-soft)',
        border: 'var(--accent-border)',
        color: 'var(--accent)',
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
