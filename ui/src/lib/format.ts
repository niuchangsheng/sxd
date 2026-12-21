export function formatCoins(val: number): string {
  const abs = Math.abs(val)
  const sign = val < 0 ? '-' : ''
  if (abs >= 1e8) return `${sign}${(abs / 1e8).toFixed(2)} 亿`
  if (abs >= 1e4) return `${sign}${(abs / 1e4).toFixed(1)} 万`
  return `${sign}${abs.toLocaleString('zh-CN')}`
}

export function formatNumber(val: number): string {
  return val.toLocaleString('zh-CN')
}

export function formatDelta(val: number): string {
  if (val > 0) return `+${val.toLocaleString('zh-CN')}`
  if (val < 0) return val.toLocaleString('zh-CN')
  return '0'
}

export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '—'
  const s = Math.floor(seconds)
  if (s < 60) return `${s}秒`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}分${s % 60}秒`
  const h = Math.floor(m / 60)
  if (h < 24) return `${h}小时${m % 60}分`
  const d = Math.floor(h / 24)
  return `${d}天${h % 24}小时`
}

export function formatPlatform(p?: string): string {
  if (!p) return '未知平台'
  const lower = p.toLowerCase()
  if (lower === 'xindong' || lower === 'xd') return '心动'
  if (lower === 'fengwan' || lower === 'fw') return '疯玩'
  return p
}

export function formatRoleState(state: string): {
  label: string
  tone: 'ok' | 'warn' | 'danger' | 'muted'
} {
  switch (state) {
    case 'Active':
      return { label: '在线挂机', tone: 'ok' }
    case 'Connecting':
    case 'Authenticating':
    case 'Reconnecting':
      return { label: state === 'Reconnecting' ? '重连中' : '登录中', tone: 'warn' }
    case 'Paused':
      return { label: '已停止挂机', tone: 'muted' }
    case 'Disconnected':
      return { label: '未连接', tone: 'muted' }
    case 'Closed':
      return { label: '已停止', tone: 'danger' }
    default:
      return { label: state || '未知', tone: 'muted' }
  }
}

export interface DomainMeta {
  id: string
  label: string
}

export const ROUTINE_DOMAINS: DomainMeta[] = [
  { id: 'all', label: '全部玩法' },
  { id: 'daily', label: '日常福利' },
  { id: 'dungeon', label: '副本试炼' },
  { id: 'farming', label: '资源养成' },
  { id: 'minigame', label: '益智秘境' },
  { id: 'pvp', label: '竞技排位' },
  { id: 'social', label: '帮派社交' },
  { id: 'system', label: '系统巡检' },
]

export function domainLabel(domain: string): string {
  return ROUTINE_DOMAINS.find((d) => d.id === domain)?.label ?? domain
}
