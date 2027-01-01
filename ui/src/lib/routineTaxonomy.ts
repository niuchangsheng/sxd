import type { RoutineCadenceId, RoutineCategoryId, RoutineStatus } from '@/types/api'

export interface RoutineCategoryMeta {
  id: RoutineCategoryId
  label: string
  shortLabel: string
  subtitle: string
  isSystem?: boolean
}

export interface RoutineCadenceMeta {
  id: RoutineCadenceId
  label: string
  shortLabel: string
  subtitle: string
  bg: string
  border: string
  color: string
  dot: string
}

/** 11 个神仙道游戏入口大区 + 置底系统保活 */
export const ROUTINE_CATEGORIES: RoutineCategoryMeta[] = [
  {
    id: 'welfare',
    label: '日常福利与签到',
    shortLabel: '日常福利',
    subtitle: '签到、小助手、邮件、在线/终结/系统奖励箱、VIP 礼包、阵营俸禄、微端礼包与活跃度',
  },
  {
    id: 'shop',
    label: '商店与资源采买',
    shortLabel: '商店采买',
    subtitle: '12 座统一商店按清单与货币策略自动采买（严守 0 元宝红线）',
  },
  {
    id: 'dungeon',
    label: '主线与经典副本',
    shortLabel: '主线副本',
    subtitle: '推图、精英扫荡、六道、伏魔/幻魔塔、生肖、魔王、宗师修行、百炼、五行、龙域与九空无界',
  },
  {
    id: 'homestead',
    label: '家园与资源挂机',
    shortLabel: '家园挂机',
    subtitle: '药园、取经、矿山、淬炼池、炼宝炉、练功房/修炼挂机、远征、宠物、家园奖励与孩子',
  },
  {
    id: 'growth',
    label: '角色与伙伴养成',
    shortLabel: '角色养成',
    subtitle: '打坐、灵脉、飞剑、神龙、封灵灵石、猎命/钓鱼、灵结/结缘、器冢、神兵、功法/天书、悟法与水灵',
  },
  {
    id: 'alliance',
    label: '仙盟与社交',
    shortLabel: '仙盟社交',
    subtitle: '宗门福利/灵兽/福地、仙盟上香/魔神、圣盟膜拜/幻魔塔、帮派活动、好友来信、NPC 与聊天室',
  },
  {
    id: 'shanhai',
    label: '山海界与通天',
    shortLabel: '山海通天',
    subtitle: '通天塔、通天道场、山海幻兽经脉、多宝山挖掘/寻宝、幻兽入侵与山海遗迹',
  },
  {
    id: 'era',
    label: '纪元与秘境',
    shortLabel: '纪元秘境',
    subtitle: '山河纪元、仙弈道争、轮回净地、无量劫海、无尽洞天、纪元联赛、灵契之地与跨服秘境',
  },
  {
    id: 'pvp',
    label: '竞技与跨服战',
    shortLabel: '竞技跨服',
    subtitle: '本服/仙界/圣域竞技、戮仙易位台、神仙联赛、帮派/仙盟/圣盟/跨服战、天梯、神魔与世界 BOSS',
  },
  {
    id: 'minigame',
    label: '每日趣味与小游戏',
    shortLabel: '每日趣味',
    subtitle: '吉星高照、仙旅奇缘、刮刮卡、问灵、点金石、喜从天降、五福临门、天帝宝库、卡牌与魂灵图鉴',
  },
  {
    id: 'events',
    label: '限时与节日活动',
    shortLabel: '限时节日',
    subtitle: '周末狂欢礼/水果机、节日商店、新年系列、拨云见日、冰窟探宝、仙葫芦、金榜、魔界远征与仙幽猎境',
  },
  {
    id: 'system',
    label: '系统维护与保活',
    shortLabel: '系统维护',
    subtitle: '跨服辅助连接保活与背包紧缺自动腾格（后台维护）',
    isSystem: true,
  },
]

/** 5 种刷新周期与触发节奏 */
export const ROUTINE_CADENCES: RoutineCadenceMeta[] = [
  {
    id: 'daily',
    label: '每日一次',
    shortLabel: '每日',
    subtitle: '次日 00:05 重置 · 日常巡检看是否全绿完成',
    bg: 'var(--ok-soft)',
    border: 'var(--ok-border)',
    color: 'var(--ok)',
    dot: 'var(--ok)',
  },
  {
    id: 'loop',
    label: '循环收菜',
    shortLabel: '循环',
    subtitle: '成熟即收 / 定时续派 / 在线倒计时持续运转',
    bg: 'var(--info-soft)',
    border: 'var(--info-border)',
    color: 'var(--info)',
    dot: 'var(--info)',
  },
  {
    id: 'weekly',
    label: '每周一次',
    shortLabel: '每周',
    subtitle: '每周重置（百炼乾坤、圣盟幻魔塔等周常挑战）',
    bg: 'var(--accent-soft)',
    border: 'var(--accent-border)',
    color: 'var(--accent)',
    dot: 'var(--accent)',
  },
  {
    id: 'window',
    label: '限时窗口',
    shortLabel: '限时',
    subtitle: '固定时段 / 周末 / 活动周开放 · 未到点等待属正常',
    bg: 'var(--warn-soft)',
    border: 'var(--warn-border)',
    color: 'var(--warn)',
    dot: 'var(--warn)',
  },
  {
    id: 'permanent',
    label: '常驻 / 推进',
    shortLabel: '常驻',
    subtitle: '推图、爬塔首通、背包腾格、长期成就与系统保活',
    bg: 'var(--bg-subtle)',
    border: 'var(--border-strong)',
    color: 'var(--text-secondary)',
    dot: 'var(--text-muted)',
  },
]

const CATEGORY_MAP = new Map<string, RoutineCategoryMeta>(
  ROUTINE_CATEGORIES.map((c) => [c.id, c]),
)

const CADENCE_MAP = new Map<string, RoutineCadenceMeta>(
  ROUTINE_CADENCES.map((c) => [c.id, c]),
)

export function getCategoryMeta(id?: string): RoutineCategoryMeta {
  return (id && CATEGORY_MAP.get(id)) || ROUTINE_CATEGORIES[0]
}

export function getCadenceMeta(id?: string): RoutineCadenceMeta {
  return (id && CADENCE_MAP.get(id)) || ROUTINE_CADENCES[0]
}

/** 兼容尚未升级的旧节点：若服务端未返回 category/cadence，按 domain/schedule 兜底推断 */
export function resolveRoutineCategory(r: Pick<RoutineStatus, 'category' | 'domain' | 'id'>): RoutineCategoryId {
  if (r.category && CATEGORY_MAP.has(r.category)) {
    return r.category as RoutineCategoryId
  }
  if (r.id === 'shop') return 'shop'
  switch (r.domain) {
    case 'dungeon':
      return 'dungeon'
    case 'farming':
      return 'homestead'
    case 'social':
      return 'alliance'
    case 'pvp':
      return 'pvp'
    case 'minigame':
      return 'minigame'
    case 'system':
      return 'system'
    default:
      return 'welfare'
  }
}

export function resolveRoutineCadence(r: Pick<RoutineStatus, 'cadence' | 'schedule' | 'id'>): RoutineCadenceId {
  if (r.cadence && CADENCE_MAP.has(r.cadence)) {
    return r.cadence as RoutineCadenceId
  }
  if (r.id === 'cross_keepalive' || r.id === 'dungeon' || r.id === 'bag_cleanup') return 'permanent'
  if (r.schedule === 'Loop') return 'loop'
  return 'daily'
}

export function resolveRoutineWindowHint(r: Pick<RoutineStatus, 'window_hint' | 'cadence' | 'schedule' | 'id'>): string {
  if (r.window_hint) return r.window_hint
  const cad = resolveRoutineCadence(r)
  switch (cad) {
    case 'loop':
      return '循环挂机自动巡检'
    case 'weekly':
      return '每周重置'
    case 'window':
      return '按活动窗口开放'
    case 'permanent':
      return '常驻推进'
    default:
      return '次日 00:05 重置'
  }
}
