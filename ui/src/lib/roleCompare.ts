import { formatNumber } from '@/lib/format'
import type {
  RoleAttrCategoryGroup,
  RoleAttrItem,
  RoleDetailSnapshot,
  RoleSuperNaturalInfo,
} from '@/types/api'

/**
 * 与后端 internal/protocol/role_detail_catalog.go 保持完全一致的 SpecialDiv10 属性集合：
 * 这 12 项等级/概率属性在游戏展示时按 Math.round(raw / 10) 缩放。
 */
export const SPECIAL_DIV10_ATTR_IDS = new Set<number>([
  8, // 命中等级
  9, // 挡格等级
  10, // 闪避等级
  11, // 暴击等级
  13, // 破击等级
  14, // 韧性等级
  15, // 必杀等级
  16, // 守护等级
  30, // 破防等级
  31, // 破防概率
  33, // 抵御概率
  34, // 抵御等级
])

export type DeltaSign = 'up' | 'down' | 'same'

export interface CompareValueDelta {
  /** 已按游戏显示规则归一化后的差值（left - right） */
  delta: number
  /** 带符号的格式化差值（如 +12,450 / -3.5% / 0） */
  text: string
  /** 相对变化百分比文本（仅整数属性且基准 > 0 时给出，如 +14.2%） */
  pctText: string
  sign: DeltaSign
}

export interface CoreStatCompareRow {
  key: 'combat_power' | 'wuli' | 'jueji' | 'fashu' | 'fate_power'
  label: string
  accent?: boolean
  leftVal: number
  rightVal: number
  delta: CompareValueDelta
}

export interface SupernaturalCompareRow {
  key: string
  id: number
  name: string
  left?: RoleSuperNaturalInfo
  right?: RoleSuperNaturalInfo
  status: 'same' | 'level_changed' | 'only_left' | 'only_right'
  levelDelta: number
}

export interface AttrCompareRow {
  attrId: number
  seq: number
  name: string
  shortName: string
  desc: string
  addType: number
  left?: RoleAttrItem
  right?: RoleAttrItem
  leftDisplay: string
  rightDisplay: string
  leftBaseDisplay: string
  rightBaseDisplay: string
  leftExtraDisplay: string
  rightExtraDisplay: string
  delta: CompareValueDelta
  baseDelta: CompareValueDelta
  extraDelta: CompareValueDelta
  bothZero: boolean
}

export interface AttrCategoryCompareGroup {
  id: number
  name: string
  sign: string
  attrs: AttrCompareRow[]
  upCount: number
  downCount: number
  sameCount: number
}

export interface RoleComparisonResult {
  coreStats: CoreStatCompareRow[]
  levelDelta: number
  artifactLevelDelta: number
  artifactStageDelta: number
  stuntSame: boolean
  supernaturals: SupernaturalCompareRow[]
  categories: AttrCategoryCompareGroup[]
  summary: {
    upCount: number
    downCount: number
    sameCount: number
    totalCount: number
    nonZeroCount: number
  }
}

function formatTrimmedPercent(pct: number): string {
  const fixed = pct.toFixed(2).replace(/\.?0+$/, '')
  return `${fixed === '-0' || fixed === '' ? '0' : fixed}%`
}

export function formatRawAttrText(attrId: number, addType: number, raw: number): string {
  if (addType === 2) {
    return formatTrimmedPercent(raw / 100)
  }
  const scaled = SPECIAL_DIV10_ATTR_IDS.has(attrId) ? Math.round(raw / 10) : raw
  return formatNumber(scaled)
}

export function formatAttrDisplayText(attr: RoleAttrItem | undefined, attrId: number, addType: number): string {
  if (!attr) {
    return addType === 2 ? '0%' : '0'
  }
  if (!attr.total_text) {
    return formatRawAttrText(attrId, addType, attr.total_val)
  }
  if (addType === 2 || attr.total_text.endsWith('%')) {
    return attr.total_text
  }
  const n = Number(attr.total_text)
  if (Number.isFinite(n)) {
    return formatNumber(n)
  }
  return attr.total_text
}

function formatSubText(rawText: string | undefined, attrId: number, addType: number, rawVal: number): string {
  if (!rawText) {
    return formatRawAttrText(attrId, addType, rawVal)
  }
  if (addType === 2 || rawText.endsWith('%')) {
    return rawText
  }
  const sign = rawText.startsWith('+') ? '+' : rawText.startsWith('-') ? '-' : ''
  const num = Number(sign ? rawText.slice(1) : rawText)
  if (Number.isFinite(num)) {
    return `${sign}${formatNumber(num)}`
  }
  return rawText
}

export function computeAttrDelta(
  attrId: number,
  addType: number,
  leftRaw: number,
  rightRaw: number,
): CompareValueDelta {
  if (addType === 2) {
    const diffRaw = leftRaw - rightRaw
    const diffPct = diffRaw / 100
    const sign: DeltaSign = diffRaw > 0 ? 'up' : diffRaw < 0 ? 'down' : 'same'
    const absText = formatTrimmedPercent(Math.abs(diffPct))
    const text =
      sign === 'up' ? `+${absText}` : sign === 'down' ? `-${absText}` : '0%'
    return { delta: diffPct, text, pctText: '', sign }
  }

  const leftVal = SPECIAL_DIV10_ATTR_IDS.has(attrId) ? Math.round(leftRaw / 10) : leftRaw
  const rightVal = SPECIAL_DIV10_ATTR_IDS.has(attrId) ? Math.round(rightRaw / 10) : rightRaw
  const diff = leftVal - rightVal
  const sign: DeltaSign = diff > 0 ? 'up' : diff < 0 ? 'down' : 'same'
  const text =
    sign === 'up'
      ? `+${formatNumber(diff)}`
      : sign === 'down'
        ? `-${formatNumber(Math.abs(diff))}`
        : '0'

  let pctText = ''
  if (diff !== 0 && rightVal > 0) {
    const ratio = (diff / rightVal) * 100
    const rounded = Math.abs(ratio) >= 100 ? ratio.toFixed(0) : ratio.toFixed(1)
    const clean = rounded.replace(/\.0$/, '')
    if (clean !== '0' && clean !== '-0') {
      pctText = `${diff > 0 ? '+' : ''}${clean}%`
    }
  }
  return { delta: diff, text, pctText, sign }
}

export function computeIntDelta(leftVal: number, rightVal: number): CompareValueDelta {
  return computeAttrDelta(0, 1, leftVal, rightVal)
}

function compareSupernaturals(
  leftList: RoleSuperNaturalInfo[] = [],
  rightList: RoleSuperNaturalInfo[] = [],
): SupernaturalCompareRow[] {
  const map = new Map<string, SupernaturalCompareRow>()
  const keyOf = (sn: RoleSuperNaturalInfo) => (sn.id > 0 ? `id:${sn.id}` : `name:${sn.name}`)

  for (const sn of leftList) {
    const key = keyOf(sn)
    map.set(key, {
      key,
      id: sn.id,
      name: sn.name,
      left: sn,
      status: 'only_left',
      levelDelta: sn.level || 0,
    })
  }
  for (const sn of rightList) {
    const key = keyOf(sn)
    const existing = map.get(key)
    if (existing) {
      existing.right = sn
      const lvDiff = (existing.left?.level || 0) - (sn.level || 0)
      existing.levelDelta = lvDiff
      existing.status = lvDiff !== 0 ? 'level_changed' : 'same'
    } else {
      map.set(key, {
        key,
        id: sn.id,
        name: sn.name,
        right: sn,
        status: 'only_right',
        levelDelta: -(sn.level || 0),
      })
    }
  }

  const orderRank: Record<SupernaturalCompareRow['status'], number> = {
    level_changed: 0,
    only_left: 1,
    only_right: 2,
    same: 3,
  }
  return Array.from(map.values()).sort((a, b) => orderRank[a.status] - orderRank[b.status])
}

/**
 * 计算两份角色详细属性快照的全维度差值（delta = left - right）。
 * - 横向对比时：left = 角色 A，right = 角色 B，正值表示 A 领先于 B。
 * - 历史对比时：left = 较新/当前属性，right = 历史基准快照，正值表示成长提升。
 */
export function buildRoleComparison(
  left: RoleDetailSnapshot,
  right: RoleDetailSnapshot,
): RoleComparisonResult {
  const coreStats: CoreStatCompareRow[] = [
    ...(left.combat_power || right.combat_power
      ? [
          {
            key: 'combat_power' as const,
            label: '战力',
            accent: true,
            leftVal: left.combat_power || 0,
            rightVal: right.combat_power || 0,
            delta: computeIntDelta(left.combat_power || 0, right.combat_power || 0),
          },
        ]
      : []),
    {
      key: 'wuli',
      label: '武力',
      leftVal: left.wuli,
      rightVal: right.wuli,
      delta: computeIntDelta(left.wuli, right.wuli),
    },
    {
      key: 'jueji',
      label: '绝技',
      leftVal: left.jueji,
      rightVal: right.jueji,
      delta: computeIntDelta(left.jueji, right.jueji),
    },
    {
      key: 'fashu',
      label: '法术',
      leftVal: left.fashu,
      rightVal: right.fashu,
      delta: computeIntDelta(left.fashu, right.fashu),
    },
    {
      key: 'fate_power',
      label: '命力',
      accent: true,
      leftVal: left.fate_power,
      rightVal: right.fate_power,
      delta: computeIntDelta(left.fate_power, right.fate_power),
    },
  ]

  // 合并所有 6 大属性分组（按分组 ID 升序）
  const catMetaMap = new Map<number, { id: number; name: string; sign: string }>()
  const leftAttrMap = new Map<number, Map<number, RoleAttrItem>>()
  const rightAttrMap = new Map<number, Map<number, RoleAttrItem>>()

  const ingest = (
    groups: RoleAttrCategoryGroup[] | undefined,
    target: Map<number, Map<number, RoleAttrItem>>,
  ) => {
    for (const g of groups || []) {
      if (!catMetaMap.has(g.id)) {
        catMetaMap.set(g.id, { id: g.id, name: g.name, sign: g.sign })
      }
      let m = target.get(g.id)
      if (!m) {
        m = new Map<number, RoleAttrItem>()
        target.set(g.id, m)
      }
      for (const a of g.attrs || []) {
        m.set(a.attr_id, a)
      }
    }
  }
  ingest(left.categories, leftAttrMap)
  ingest(right.categories, rightAttrMap)

  const catIds = Array.from(catMetaMap.keys()).sort((a, b) => a - b)
  const categories: AttrCategoryCompareGroup[] = []
  let totalUp = 0
  let totalDown = 0
  let totalSame = 0
  let totalCount = 0
  let nonZeroCount = 0

  for (const catId of catIds) {
    const meta = catMetaMap.get(catId)!
    const lm = leftAttrMap.get(catId) || new Map<number, RoleAttrItem>()
    const rm = rightAttrMap.get(catId) || new Map<number, RoleAttrItem>()

    const attrIds = new Set<number>([...lm.keys(), ...rm.keys()])
    const rows: AttrCompareRow[] = []
    let upCount = 0
    let downCount = 0
    let sameCount = 0

    for (const attrId of attrIds) {
      const la = lm.get(attrId)
      const ra = rm.get(attrId)
      const ref = la || ra!
      const addType = ref.add_type || (ref.total_text?.endsWith('%') ? 2 : 1)
      const leftTotal = la?.total_val ?? 0
      const rightTotal = ra?.total_val ?? 0
      const leftBase = la?.base_val ?? 0
      const rightBase = ra?.base_val ?? 0
      const leftExtra = la?.extra_val ?? 0
      const rightExtra = ra?.extra_val ?? 0

      const delta = computeAttrDelta(attrId, addType, leftTotal, rightTotal)
      const baseDelta = computeAttrDelta(attrId, addType, leftBase, rightBase)
      const extraDelta = computeAttrDelta(attrId, addType, leftExtra, rightExtra)
      const bothZero = leftTotal === 0 && rightTotal === 0 && leftBase === 0 && rightBase === 0

      if (!bothZero) nonZeroCount++
      totalCount++
      if (delta.sign === 'up') {
        upCount++
        totalUp++
      } else if (delta.sign === 'down') {
        downCount++
        totalDown++
      } else {
        sameCount++
        totalSame++
      }

      rows.push({
        attrId,
        seq: ref.seq || attrId,
        name: ref.name,
        shortName: ref.short_name || ref.name,
        desc: ref.desc || '',
        addType,
        left: la,
        right: ra,
        leftDisplay: formatAttrDisplayText(la, attrId, addType),
        rightDisplay: formatAttrDisplayText(ra, attrId, addType),
        leftBaseDisplay: formatSubText(la?.base_text, attrId, addType, leftBase),
        rightBaseDisplay: formatSubText(ra?.base_text, attrId, addType, rightBase),
        leftExtraDisplay: formatSubText(la?.extra_text, attrId, addType, leftExtra),
        rightExtraDisplay: formatSubText(ra?.extra_text, attrId, addType, rightExtra),
        delta,
        baseDelta,
        extraDelta,
        bothZero,
      })
    }

    rows.sort((a, b) => a.seq - b.seq || a.attrId - b.attrId)
    categories.push({
      id: meta.id,
      name: meta.name,
      sign: meta.sign,
      attrs: rows,
      upCount,
      downCount,
      sameCount,
    })
  }

  const stuntSame =
    (left.stunt?.id || 0) === (right.stunt?.id || 0) &&
    (left.stunt?.name || '') === (right.stunt?.name || '')

  return {
    coreStats,
    levelDelta: left.level - right.level,
    artifactLevelDelta: left.artifact_level - right.artifact_level,
    artifactStageDelta: left.artifact_stage - right.artifact_stage,
    stuntSame,
    supernaturals: compareSupernaturals(left.supernaturals, right.supernaturals),
    categories,
    summary: {
      upCount: totalUp,
      downCount: totalDown,
      sameCount: totalSame,
      totalCount,
      nonZeroCount,
    },
  }
}
