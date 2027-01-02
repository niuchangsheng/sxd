import { parseDocument } from 'yaml'

/** 具备详情抽屉内嵌可视化策略配置面板的玩法 ID 集合（单一真值） */
export const INLINE_CONFIG_ROUTINE_IDS = new Set<string>([
  'shop',
  'dungeon',
  'dungeon_sweep',
  'shuiling_invitation',
  'anniversary_sign_in',
  'three_world',
  'phantom_gem_lottery',
  'tomb_artifacts',
  'zhufa_expedition',
  'spirit_pool',
  'treasure_house',
  'master_practice',
  'six_realms',
  'pilgrimage',
  'weekend_practice',
  'year_vote',
  'clear_clouds',
  'era_super_sport',
  'xian_yi_dao_zheng',
])

export interface DungeonQuestConfigView {
  enabled: boolean
  autoReplenishStamina: boolean
  maxReplenishStamina: number
  inherited: boolean
}

export interface DungeonSweepConfigView {
  enabled: boolean
  globalElite: boolean
  sellSweptItems: boolean
  inherited: boolean
}

function asObj(v: unknown): Record<string, unknown> {
  return v && typeof v === 'object' ? (v as Record<string, unknown>) : {}
}

function asBool(v: unknown): boolean | null {
  return typeof v === 'boolean' ? v : null
}

function asInt(v: unknown): number | null {
  if (typeof v === 'number' && Number.isFinite(v)) return Math.round(v)
  return null
}

export function extractDungeonQuestConfig(
  rawYaml: string,
  scopeServerId: string,
): DungeonQuestConfigView {
  const fallback: DungeonQuestConfigView = {
    enabled: true,
    autoReplenishStamina: false,
    maxReplenishStamina: 200,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const gDungeon = asObj(sched.dungeon)
    const gQC = asObj(gDungeon.quest_cycle)

    const baseEnabled = asBool(gQC.enabled) ?? true
    const baseAuto = asBool(gQC.auto_replenish_stamina) ?? asBool(gDungeon.auto_replenish_stamina) ?? false
    const baseMax =
      asInt(gQC.max_replenish_stamina) ?? asInt(gDungeon.max_replenish_stamina) ?? 200

    if (!scopeServerId) {
      return {
        enabled: baseEnabled,
        autoReplenishStamina: baseAuto,
        maxReplenishStamina: baseMax,
        inherited: false,
      }
    }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovDungeon = asObj(ov.dungeon)
    const ovQC = asObj(ovDungeon.quest_cycle)

    const hasOverride =
      asBool(ovQC.enabled) !== null ||
      asBool(ovQC.auto_replenish_stamina) !== null ||
      asInt(ovQC.max_replenish_stamina) !== null

    return {
      enabled: asBool(ovQC.enabled) ?? baseEnabled,
      autoReplenishStamina: asBool(ovQC.auto_replenish_stamina) ?? baseAuto,
      maxReplenishStamina: asInt(ovQC.max_replenish_stamina) ?? baseMax,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyDungeonQuestConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Pick<DungeonQuestConfigView, 'enabled' | 'autoReplenishStamina' | 'maxReplenishStamina'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'dungeon', 'quest_cycle']
    : ['scheduler', 'dungeon', 'quest_cycle']

  doc.setIn([...basePath, 'enabled'], Boolean(cfg.enabled))
  doc.setIn([...basePath, 'auto_replenish_stamina'], Boolean(cfg.autoReplenishStamina))
  const safeMax = Math.max(0, Math.min(2000, Math.round(cfg.maxReplenishStamina || 0)))
  doc.setIn([...basePath, 'max_replenish_stamina'], safeMax)
  return doc.toString({ indent: 2, lineWidth: 120 })
}

export function extractDungeonSweepConfig(
  rawYaml: string,
  scopeServerId: string,
): DungeonSweepConfigView {
  const fallback: DungeonSweepConfigView = {
    enabled: true,
    globalElite: false,
    sellSweptItems: true,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const gDungeon = asObj(sched.dungeon)
    const gSw = asObj(gDungeon.sweep)

    const baseEnabled = asBool(gSw.enabled) ?? true
    const baseGlobal = asBool(gSw.global_elite) ?? false
    const baseSell =
      asBool(gSw.sell_swept_items) ??
      asBool(gSw.auto_sell_swept_items) ??
      asBool(gDungeon.sell_swept_items) ??
      asBool(gDungeon.auto_sell_swept_items) ??
      true

    if (!scopeServerId) {
      return {
        enabled: baseEnabled,
        globalElite: baseGlobal,
        sellSweptItems: baseSell,
        inherited: false,
      }
    }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovDungeon = asObj(ov.dungeon)
    const ovSw = asObj(ovDungeon.sweep)

    const hasOverride =
      asBool(ovSw.enabled) !== null ||
      asBool(ovSw.global_elite) !== null ||
      asBool(ovSw.sell_swept_items) !== null

    return {
      enabled: asBool(ovSw.enabled) ?? baseEnabled,
      globalElite: asBool(ovSw.global_elite) ?? baseGlobal,
      sellSweptItems:
        asBool(ovSw.sell_swept_items) ?? asBool(ovSw.auto_sell_swept_items) ?? baseSell,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyDungeonSweepConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Pick<DungeonSweepConfigView, 'enabled' | 'globalElite' | 'sellSweptItems'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'dungeon', 'sweep']
    : ['scheduler', 'dungeon', 'sweep']

  doc.setIn([...basePath, 'enabled'], Boolean(cfg.enabled))
  doc.setIn([...basePath, 'global_elite'], Boolean(cfg.globalElite))
  doc.setIn([...basePath, 'sell_swept_items'], Boolean(cfg.sellSweptItems))
  return doc.toString({ indent: 2, lineWidth: 120 })
}

export interface AnniversarySignInYamlConfig {
  autoStart: boolean
  scrapItemId: number
  tier1ItemId: number
  tier2ItemId: number
  tier3ItemId: number
  tier4ItemId: number
  inherited: boolean
}

export function extractAnniversarySignInConfig(
  rawYaml: string,
  scopeServerId: string,
): AnniversarySignInYamlConfig {
  const fallback: AnniversarySignInYamlConfig = {
    autoStart: false,
    scrapItemId: 0,
    tier1ItemId: 0,
    tier2ItemId: 0,
    tier3ItemId: 0,
    tier4ItemId: 0,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.anniversary_sign_in)

    const base: AnniversarySignInYamlConfig = {
      autoStart: asBool(g.auto_start) ?? false,
      scrapItemId: Math.max(0, asInt(g.scrap_item_id) ?? 0),
      tier1ItemId: Math.max(0, asInt(g.tier1_item_id) ?? 0),
      tier2ItemId: Math.max(0, asInt(g.tier2_item_id) ?? 0),
      tier3ItemId: Math.max(0, asInt(g.tier3_item_id) ?? 0),
      tier4ItemId: Math.max(0, asInt(g.tier4_item_id) ?? 0),
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovAnniv = asObj(ov.anniversary_sign_in)
    const hasOverride =
      asBool(ovAnniv.auto_start) !== null ||
      asInt(ovAnniv.scrap_item_id) !== null ||
      asInt(ovAnniv.tier1_item_id) !== null ||
      asInt(ovAnniv.tier2_item_id) !== null ||
      asInt(ovAnniv.tier3_item_id) !== null ||
      asInt(ovAnniv.tier4_item_id) !== null

    return {
      autoStart: asBool(ovAnniv.auto_start) ?? base.autoStart,
      scrapItemId: Math.max(0, asInt(ovAnniv.scrap_item_id) ?? base.scrapItemId),
      tier1ItemId: Math.max(0, asInt(ovAnniv.tier1_item_id) ?? base.tier1ItemId),
      tier2ItemId: Math.max(0, asInt(ovAnniv.tier2_item_id) ?? base.tier2ItemId),
      tier3ItemId: Math.max(0, asInt(ovAnniv.tier3_item_id) ?? base.tier3ItemId),
      tier4ItemId: Math.max(0, asInt(ovAnniv.tier4_item_id) ?? base.tier4ItemId),
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyAnniversarySignInConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<AnniversarySignInYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'anniversary_sign_in']
    : ['scheduler', 'anniversary_sign_in']

  doc.setIn([...basePath, 'auto_start'], Boolean(cfg.autoStart))
  doc.setIn([...basePath, 'scrap_item_id'], Math.max(0, Math.floor(cfg.scrapItemId || 0)))
  doc.setIn([...basePath, 'tier1_item_id'], Math.max(0, Math.floor(cfg.tier1ItemId || 0)))
  doc.setIn([...basePath, 'tier2_item_id'], Math.max(0, Math.floor(cfg.tier2ItemId || 0)))
  doc.setIn([...basePath, 'tier3_item_id'], Math.max(0, Math.floor(cfg.tier3ItemId || 0)))
  doc.setIn([...basePath, 'tier4_item_id'], Math.max(0, Math.floor(cfg.tier4ItemId || 0)))
  return doc.toString({ indent: 2, lineWidth: 120 })
}

export interface ThreeWorldYamlConfig {
  autoPriorityMode: 'max_elements' | 'manual' | 'off'
  preferElement: '' | 'jin' | 'mu' | 'shui' | 'huo' | 'tu'
  manualTowns: number[]
  fallbackWhenFull: boolean
  inherited: boolean
}

function asThreeWorldMode(v: unknown): 'max_elements' | 'manual' | 'off' | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (s === 'max_elements' || s === 'manual' || s === 'off') return s
  return null
}

function asThreeWorldElem(v: unknown): '' | 'jin' | 'mu' | 'shui' | 'huo' | 'tu' | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (s === '' || s === 'jin' || s === 'mu' || s === 'shui' || s === 'huo' || s === 'tu') {
    return s
  }
  return null
}

function asIntArray(v: unknown): number[] | null {
  if (!Array.isArray(v)) return null
  const out: number[] = []
  const seen = new Set<number>()
  for (const item of v) {
    const n = asInt(item)
    if (n !== null && n > 0 && !seen.has(n)) {
      seen.add(n)
      out.push(n)
      if (out.length >= 3) break
    }
  }
  return out
}

export function extractThreeWorldConfig(
  rawYaml: string,
  scopeServerId: string,
): ThreeWorldYamlConfig {
  const fallback: ThreeWorldYamlConfig = {
    autoPriorityMode: 'max_elements',
    preferElement: '',
    manualTowns: [],
    fallbackWhenFull: true,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.three_world)

    const base: ThreeWorldYamlConfig = {
      autoPriorityMode: asThreeWorldMode(g.auto_priority_mode) ?? 'max_elements',
      preferElement: asThreeWorldElem(g.prefer_element) ?? '',
      manualTowns: asIntArray(g.manual_towns) ?? [],
      fallbackWhenFull: asBool(g.fallback_when_full) ?? true,
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovTw = asObj(ov.three_world)
    const hasOverride =
      asThreeWorldMode(ovTw.auto_priority_mode) !== null ||
      asThreeWorldElem(ovTw.prefer_element) !== null ||
      asIntArray(ovTw.manual_towns) !== null ||
      asBool(ovTw.fallback_when_full) !== null

    return {
      autoPriorityMode: asThreeWorldMode(ovTw.auto_priority_mode) ?? base.autoPriorityMode,
      preferElement: asThreeWorldElem(ovTw.prefer_element) ?? base.preferElement,
      manualTowns: asIntArray(ovTw.manual_towns) ?? [...base.manualTowns],
      fallbackWhenFull: asBool(ovTw.fallback_when_full) ?? base.fallbackWhenFull,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyThreeWorldConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<ThreeWorldYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'three_world']
    : ['scheduler', 'three_world']

  const cleanTowns: number[] = []
  const seen = new Set<number>()
  for (const tid of cfg.manualTowns || []) {
    const n = Math.floor(Number(tid) || 0)
    if (n > 0 && !seen.has(n)) {
      seen.add(n)
      cleanTowns.push(n)
      if (cleanTowns.length >= 3) break
    }
  }

  doc.setIn([...basePath, 'auto_priority_mode'], cfg.autoPriorityMode || 'max_elements')
  doc.setIn([...basePath, 'prefer_element'], cfg.preferElement || '')
  doc.setIn([...basePath, 'fallback_when_full'], Boolean(cfg.fallbackWhenFull))
  doc.setIn([...basePath, 'manual_towns'], cleanTowns)
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// ── 第一梯队 6 大核心玩法策略 YAML 解析/写入 ────────────────────────────

function asPositiveIntList(v: unknown, maxLen = 64): number[] | null {
  if (!Array.isArray(v)) return null
  const out: number[] = []
  const seen = new Set<number>()
  for (const item of v) {
    const n = asInt(item)
    if (n !== null && n > 0 && !seen.has(n)) {
      seen.add(n)
      out.push(n)
      if (out.length >= maxLen) break
    }
  }
  return out
}

// 1. 多宝山普通寻宝 (scheduler.phantom_gem_lottery)
export type PhantomMountainName = '沧溟' | '玄晖' | '翠青' | '灵玉'

export interface PhantomGemLotteryYamlConfig {
  mountain: PhantomMountainName
  inherited: boolean
}

function normalizeMountain(v: unknown): PhantomMountainName | null {
  if (typeof v === 'number') {
    if (v === 1) return '沧溟'
    if (v === 2) return '玄晖'
    if (v === 3) return '翠青'
    if (v === 4) return '灵玉'
    return null
  }
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (!s) return null
  if (s === '1' || s === '沧溟' || s === 'cangming' || s === 'cang_ming') return '沧溟'
  if (s === '2' || s === '玄晖' || s === 'xuanhui' || s === 'xuan_hui') return '玄晖'
  if (s === '3' || s === '翠青' || s === 'cuiqing' || s === 'cui_qing') return '翠青'
  if (s === '4' || s === '灵玉' || s === 'lingyu' || s === 'ling_yu') return '灵玉'
  return null
}

export function extractPhantomGemLotteryConfig(
  rawYaml: string,
  scopeServerId: string,
): PhantomGemLotteryYamlConfig {
  const fallback: PhantomGemLotteryYamlConfig = {
    mountain: '灵玉',
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.phantom_gem_lottery)
    const baseMountain = normalizeMountain(g.mountain) ?? '灵玉'
    if (!scopeServerId) return { mountain: baseMountain, inherited: false }

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovPgl = asObj(ov.phantom_gem_lottery)
    const ovMountain = normalizeMountain(ovPgl.mountain)
    return {
      mountain: ovMountain ?? baseMountain,
      inherited: ovMountain === null,
    }
  } catch {
    return fallback
  }
}

export function applyPhantomGemLotteryConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<PhantomGemLotteryYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'phantom_gem_lottery']
    : ['scheduler', 'phantom_gem_lottery']
  doc.setIn([...basePath, 'mountain'], normalizeMountain(cfg.mountain) ?? '灵玉')
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 2. 粗铁淬炼池 (scheduler.spirit_pool)
export type SpiritPoolTarget = 'xuantie' | 'lingcai'

export interface SpiritPoolYamlConfig {
  refineTarget: SpiritPoolTarget
  inherited: boolean
}

function normalizeSpiritPoolTarget(v: unknown): SpiritPoolTarget | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (!s) return null
  if (s === 'xuantie' || s === 'xuan_tie' || s === '玄铁' || s === 'iron') return 'xuantie'
  if (s === 'lingcai' || s === 'ling_cai' || s === '灵材') return 'lingcai'
  return null
}

export function extractSpiritPoolConfig(
  rawYaml: string,
  scopeServerId: string,
): SpiritPoolYamlConfig {
  const fallback: SpiritPoolYamlConfig = {
    refineTarget: 'xuantie',
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.spirit_pool)
    const baseTarget = normalizeSpiritPoolTarget(g.refine_target) ?? 'xuantie'
    if (!scopeServerId) return { refineTarget: baseTarget, inherited: false }

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovSp = asObj(ov.spirit_pool)
    const ovTarget = normalizeSpiritPoolTarget(ovSp.refine_target)
    return {
      refineTarget: ovTarget ?? baseTarget,
      inherited: ovTarget === null,
    }
  } catch {
    return fallback
  }
}

export function applySpiritPoolConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<SpiritPoolYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'spirit_pool']
    : ['scheduler', 'spirit_pool']
  doc.setIn([...basePath, 'refine_target'], cfg.refineTarget === 'lingcai' ? 'lingcai' : 'xuantie')
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 3. 天帝宝库自选 (scheduler.treasure_house)
export type TreasureSelectionMode = 'auto' | 'rarity' | 'explicit'

export interface TreasureHouseYamlConfig {
  selectionMode: TreasureSelectionMode
  preferAwards: number[]
  tier1ItemId: number
  tier2ItemId: number
  tier3ItemId: number
  maxDrawTimes: number
  inherited: boolean
}

function normalizeTreasureMode(v: unknown): TreasureSelectionMode | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (s === 'auto' || s === 'rarity' || s === 'explicit') return s
  return null
}

function extractTreasureTiers(obj: Record<string, unknown>): {
  t1: number | null
  t2: number | null
  t3: number | null
} {
  // 对齐 Go ResolveSelections 优先级：awards > award_ids > tier1~3_item_id
  if (Array.isArray(obj.awards) && obj.awards.length >= 3) {
    const a0 = asObj(obj.awards[0])
    const a1 = asObj(obj.awards[1])
    const a2 = asObj(obj.awards[2])
    const t1 = asInt(a0.item_id)
    const t2 = asInt(a1.item_id)
    const t3 = asInt(a2.item_id)
    if ((t1 ?? 0) > 0 || (t2 ?? 0) > 0 || (t3 ?? 0) > 0) {
      return { t1: t1 && t1 > 0 ? t1 : null, t2: t2 && t2 > 0 ? t2 : null, t3: t3 && t3 > 0 ? t3 : null }
    }
  }
  if (Array.isArray(obj.award_ids) && obj.award_ids.length >= 3) {
    const t1 = asInt(obj.award_ids[0])
    const t2 = asInt(obj.award_ids[1])
    const t3 = asInt(obj.award_ids[2])
    if ((t1 ?? 0) > 0 || (t2 ?? 0) > 0 || (t3 ?? 0) > 0) {
      return { t1: t1 && t1 > 0 ? t1 : null, t2: t2 && t2 > 0 ? t2 : null, t3: t3 && t3 > 0 ? t3 : null }
    }
  }
  const t1 = asInt(obj.tier1_item_id)
  const t2 = asInt(obj.tier2_item_id)
  const t3 = asInt(obj.tier3_item_id)
  return {
    t1: t1 && t1 > 0 ? t1 : null,
    t2: t2 && t2 > 0 ? t2 : null,
    t3: t3 && t3 > 0 ? t3 : null,
  }
}

export function extractTreasureHouseConfig(
  rawYaml: string,
  scopeServerId: string,
): TreasureHouseYamlConfig {
  const fallback: TreasureHouseYamlConfig = {
    selectionMode: 'rarity',
    preferAwards: [],
    tier1ItemId: 50,
    tier2ItemId: 25,
    tier3ItemId: 42,
    maxDrawTimes: 10,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.treasure_house)
    const gTiers = extractTreasureTiers(g)

    const base: TreasureHouseYamlConfig = {
      selectionMode: normalizeTreasureMode(g.selection_mode) ?? 'rarity',
      preferAwards: asPositiveIntList(g.prefer_awards, 30) ?? [],
      tier1ItemId: gTiers.t1 ?? 50,
      tier2ItemId: gTiers.t2 ?? 25,
      tier3ItemId: gTiers.t3 ?? 42,
      maxDrawTimes: Math.max(1, asInt(g.max_draw_times) ?? 10),
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovTh = asObj(ov.treasure_house)
    const ovTiers = extractTreasureTiers(ovTh)
    const hasOverride =
      normalizeTreasureMode(ovTh.selection_mode) !== null ||
      asPositiveIntList(ovTh.prefer_awards, 30) !== null ||
      ovTiers.t1 !== null ||
      ovTiers.t2 !== null ||
      ovTiers.t3 !== null ||
      asInt(ovTh.max_draw_times) !== null

    return {
      selectionMode: normalizeTreasureMode(ovTh.selection_mode) ?? base.selectionMode,
      preferAwards: asPositiveIntList(ovTh.prefer_awards, 30) ?? [...base.preferAwards],
      tier1ItemId: ovTiers.t1 ?? base.tier1ItemId,
      tier2ItemId: ovTiers.t2 ?? base.tier2ItemId,
      tier3ItemId: ovTiers.t3 ?? base.tier3ItemId,
      maxDrawTimes: Math.max(1, asInt(ovTh.max_draw_times) ?? base.maxDrawTimes),
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyTreasureHouseConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<TreasureHouseYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'treasure_house']
    : ['scheduler', 'treasure_house']

  const cleanPrefer = asPositiveIntList(cfg.preferAwards, 30) ?? []
  const t1 = Math.max(1, Math.floor(Number(cfg.tier1ItemId) || 50))
  const t2 = Math.max(1, Math.floor(Number(cfg.tier2ItemId) || 25))
  const t3 = Math.max(1, Math.floor(Number(cfg.tier3ItemId) || 42))
  const maxDraw = Math.min(50, Math.max(1, Math.floor(Number(cfg.maxDrawTimes) || 10)))

  doc.setIn([...basePath, 'selection_mode'], normalizeTreasureMode(cfg.selectionMode) ?? 'rarity')
  doc.setIn([...basePath, 'prefer_awards'], cleanPrefer)
  doc.setIn([...basePath, 'tier1_item_id'], t1)
  doc.setIn([...basePath, 'tier2_item_id'], t2)
  doc.setIn([...basePath, 'tier3_item_id'], t3)
  doc.setIn([...basePath, 'max_draw_times'], maxDraw)
  // 清理旧写法 award_ids / awards，防止 Go ResolveSelections 按高优先级覆盖新保存的三档值
  doc.deleteIn([...basePath, 'award_ids'])
  doc.deleteIn([...basePath, 'awards'])
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 4. 宗师修行试炼 (scheduler.master_practice)
export interface MasterPracticeYamlConfig {
  practiceOrder: number[]
  maxStarsPerJob: number
  maxChallengesPerDay: number
  maxRetriesPerStar: number
  autoNormalizeDeploy: boolean
  allowSwitchStunt: boolean
  allowStepUp: boolean
  switchJobOnFailure: boolean
  inherited: boolean
}

export function extractMasterPracticeConfig(
  rawYaml: string,
  scopeServerId: string,
): MasterPracticeYamlConfig {
  const fallback: MasterPracticeYamlConfig = {
    practiceOrder: [],
    maxStarsPerJob: 30,
    maxChallengesPerDay: 3,
    maxRetriesPerStar: 2,
    autoNormalizeDeploy: true,
    allowSwitchStunt: true,
    allowStepUp: true,
    switchJobOnFailure: true,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.master_practice)

    const base: MasterPracticeYamlConfig = {
      practiceOrder: asPositiveIntList(g.practice_order, 12) ?? [],
      maxStarsPerJob: Math.max(1, asInt(g.max_stars_per_job) ?? 30),
      maxChallengesPerDay: Math.max(1, asInt(g.max_challenges_per_day) ?? 3),
      maxRetriesPerStar: Math.max(0, asInt(g.max_retries_per_star) ?? 2),
      autoNormalizeDeploy: asBool(g.auto_normalize_deploy) ?? true,
      allowSwitchStunt: asBool(g.allow_switch_stunt) ?? true,
      allowStepUp: asBool(g.allow_step_up) ?? true,
      switchJobOnFailure: asBool(g.switch_job_on_failure) ?? true,
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovMp = asObj(ov.master_practice)
    const hasOverride =
      asPositiveIntList(ovMp.practice_order, 12) !== null ||
      asInt(ovMp.max_stars_per_job) !== null ||
      asInt(ovMp.max_challenges_per_day) !== null ||
      asInt(ovMp.max_retries_per_star) !== null ||
      asBool(ovMp.auto_normalize_deploy) !== null ||
      asBool(ovMp.allow_switch_stunt) !== null ||
      asBool(ovMp.allow_step_up) !== null ||
      asBool(ovMp.switch_job_on_failure) !== null

    return {
      practiceOrder: asPositiveIntList(ovMp.practice_order, 12) ?? [...base.practiceOrder],
      maxStarsPerJob: Math.max(1, asInt(ovMp.max_stars_per_job) ?? base.maxStarsPerJob),
      maxChallengesPerDay: Math.max(1, asInt(ovMp.max_challenges_per_day) ?? base.maxChallengesPerDay),
      maxRetriesPerStar: Math.max(0, asInt(ovMp.max_retries_per_star) ?? base.maxRetriesPerStar),
      autoNormalizeDeploy: asBool(ovMp.auto_normalize_deploy) ?? base.autoNormalizeDeploy,
      allowSwitchStunt: asBool(ovMp.allow_switch_stunt) ?? base.allowSwitchStunt,
      allowStepUp: asBool(ovMp.allow_step_up) ?? base.allowStepUp,
      switchJobOnFailure: asBool(ovMp.switch_job_on_failure) ?? base.switchJobOnFailure,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyMasterPracticeConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<MasterPracticeYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'master_practice']
    : ['scheduler', 'master_practice']

  const cleanOrder = asPositiveIntList(cfg.practiceOrder, 12) ?? []
  doc.setIn([...basePath, 'practice_order'], cleanOrder)
  doc.setIn([...basePath, 'max_stars_per_job'], Math.min(99, Math.max(1, Math.floor(Number(cfg.maxStarsPerJob) || 30))))
  doc.setIn([...basePath, 'max_challenges_per_day'], Math.min(10, Math.max(1, Math.floor(Number(cfg.maxChallengesPerDay) || 3))))
  doc.setIn([...basePath, 'max_retries_per_star'], Math.min(10, Math.max(0, Math.floor(Number(cfg.maxRetriesPerStar) ?? 2))))
  doc.setIn([...basePath, 'auto_normalize_deploy'], Boolean(cfg.autoNormalizeDeploy))
  doc.setIn([...basePath, 'allow_switch_stunt'], Boolean(cfg.allowSwitchStunt))
  doc.setIn([...basePath, 'allow_step_up'], Boolean(cfg.allowStepUp))
  doc.setIn([...basePath, 'switch_job_on_failure'], Boolean(cfg.switchJobOnFailure))
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 5. 六道轮回挑战 (scheduler.six_realms)
export interface SixRealmsYamlConfig {
  autoReset: boolean
  autoSellBlue: boolean
  autoSellPurple: boolean
  maxFloorRetries: number
  inherited: boolean
}

export function extractSixRealmsConfig(
  rawYaml: string,
  scopeServerId: string,
): SixRealmsYamlConfig {
  const fallback: SixRealmsYamlConfig = {
    autoReset: true,
    autoSellBlue: true,
    autoSellPurple: false,
    maxFloorRetries: 3,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.six_realms)

    const base: SixRealmsYamlConfig = {
      autoReset: asBool(g.auto_reset) ?? true,
      autoSellBlue: asBool(g.auto_sell_blue) ?? true,
      autoSellPurple: asBool(g.auto_sell_purple) ?? false,
      maxFloorRetries: Math.max(1, asInt(g.max_floor_retries) ?? 3),
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovSr = asObj(ov.six_realms)
    const hasOverride =
      asBool(ovSr.auto_reset) !== null ||
      asBool(ovSr.auto_sell_blue) !== null ||
      asBool(ovSr.auto_sell_purple) !== null ||
      asInt(ovSr.max_floor_retries) !== null

    return {
      autoReset: asBool(ovSr.auto_reset) ?? base.autoReset,
      autoSellBlue: asBool(ovSr.auto_sell_blue) ?? base.autoSellBlue,
      autoSellPurple: asBool(ovSr.auto_sell_purple) ?? base.autoSellPurple,
      maxFloorRetries: Math.max(1, asInt(ovSr.max_floor_retries) ?? base.maxFloorRetries),
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applySixRealmsConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<SixRealmsYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'six_realms']
    : ['scheduler', 'six_realms']

  doc.setIn([...basePath, 'auto_reset'], Boolean(cfg.autoReset))
  doc.setIn([...basePath, 'auto_sell_blue'], Boolean(cfg.autoSellBlue))
  doc.setIn([...basePath, 'auto_sell_purple'], Boolean(cfg.autoSellPurple))
  // 保持 >= 1，确保 Go bootstrap 检测到非零配置并应用显式 false 开关
  doc.setIn([...basePath, 'max_floor_retries'], Math.min(10, Math.max(1, Math.floor(Number(cfg.maxFloorRetries) || 3))))
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 6. 西天取经护送 (scheduler.pilgrimage)
export type PilgrimageSaintAreaMode = 'auto' | 'force' | 'allow_fallback'

export interface PilgrimageYamlConfig {
  autoRob: boolean
  maxRobAttempts: number
  maxProbeTargets: number
  saintAreaMode: PilgrimageSaintAreaMode
  inherited: boolean
}

function forceSaintAreaToMode(v: boolean | null): PilgrimageSaintAreaMode | null {
  if (v === null) return null
  return v ? 'force' : 'allow_fallback'
}

export function extractPilgrimageConfig(
  rawYaml: string,
  scopeServerId: string,
): PilgrimageYamlConfig {
  const fallback: PilgrimageYamlConfig = {
    autoRob: true,
    maxRobAttempts: 5,
    maxProbeTargets: 8,
    saintAreaMode: 'auto',
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.pilgrimage)

    const base: PilgrimageYamlConfig = {
      autoRob: asBool(g.auto_rob) ?? true,
      maxRobAttempts: Math.min(5, Math.max(1, asInt(g.max_rob_attempts) ?? 5)),
      maxProbeTargets: Math.min(50, Math.max(1, asInt(g.max_probe_targets) ?? 8)),
      saintAreaMode: forceSaintAreaToMode(asBool(g.force_saint_area)) ?? 'auto',
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovPil = asObj(ov.pilgrimage)
    const hasOverride =
      asBool(ovPil.auto_rob) !== null ||
      asInt(ovPil.max_rob_attempts) !== null ||
      asInt(ovPil.max_probe_targets) !== null ||
      asBool(ovPil.force_saint_area) !== null

    return {
      autoRob: asBool(ovPil.auto_rob) ?? base.autoRob,
      maxRobAttempts: Math.min(5, Math.max(1, asInt(ovPil.max_rob_attempts) ?? base.maxRobAttempts)),
      maxProbeTargets: Math.min(50, Math.max(1, asInt(ovPil.max_probe_targets) ?? base.maxProbeTargets)),
      saintAreaMode: forceSaintAreaToMode(asBool(ovPil.force_saint_area)) ?? base.saintAreaMode,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyPilgrimageConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<PilgrimageYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'pilgrimage']
    : ['scheduler', 'pilgrimage']

  doc.setIn([...basePath, 'auto_rob'], Boolean(cfg.autoRob))
  doc.setIn([...basePath, 'max_rob_attempts'], Math.min(5, Math.max(1, Math.floor(Number(cfg.maxRobAttempts) || 5))))
  doc.setIn([...basePath, 'max_probe_targets'], Math.min(50, Math.max(1, Math.floor(Number(cfg.maxProbeTargets) || 8))))
  if (cfg.saintAreaMode === 'force') {
    doc.setIn([...basePath, 'force_saint_area'], true)
  } else if (cfg.saintAreaMode === 'allow_fallback') {
    doc.setIn([...basePath, 'force_saint_area'], false)
  } else {
    doc.deleteIn([...basePath, 'force_saint_area'])
  }
  return doc.toString({ indent: 2, lineWidth: 120 })
}

export interface WeekendPracticeYamlConfig {
  partnerNames: string[]
  autoFallback: boolean
  inherited: boolean
}

function asStringList(v: unknown): string[] | null {
  if (!Array.isArray(v)) return null
  const out: string[] = []
  const seen = new Set<string>()
  for (const item of v) {
    const s = String(item ?? '').trim()
    if (!s || seen.has(s)) continue
    seen.add(s)
    out.push(s)
  }
  return out
}

export function extractWeekendPracticeConfig(
  rawYaml: string,
  scopeServerId = '',
): WeekendPracticeYamlConfig {
  const fallback: WeekendPracticeYamlConfig = {
    partnerNames: [],
    autoFallback: true,
    inherited: Boolean(scopeServerId),
  }
  try {
    const doc = parseDocument(rawYaml || '{}')
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.weekend_practice)
    const basePartners = asStringList(g.partner_names) ?? []
    const baseExplicitFallback = asBool(g.auto_fallback)
    const base: WeekendPracticeYamlConfig = {
      partnerNames: basePartners,
      autoFallback: baseExplicitFallback ?? basePartners.length === 0,
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovWp = asObj(ov.weekend_practice)
    const ovPartners = asStringList(ovWp.partner_names)
    const ovExplicitFallback = asBool(ovWp.auto_fallback)
    const hasOverride = ovPartners !== null || ovExplicitFallback !== null
    const effectivePartners = ovPartners ?? base.partnerNames

    return {
      partnerNames: effectivePartners,
      autoFallback:
        ovExplicitFallback ??
        baseExplicitFallback ??
        effectivePartners.length === 0,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyWeekendPracticeConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<WeekendPracticeYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'weekend_practice']
    : ['scheduler', 'weekend_practice']

  const cleaned = asStringList(cfg.partnerNames) ?? []
  doc.setIn([...basePath, 'partner_names'], cleaned)
  doc.setIn([...basePath, 'auto_fallback'], Boolean(cfg.autoFallback))
  return doc.toString({ indent: 2, lineWidth: 120 })
}


// 7. 诸法器冢每日免费寻器/招灵 (scheduler.tomb_artifacts)
export type TombArtifactsDrawType = 'xun_qi' | 'zhao_ling'

export interface TombArtifactsYamlConfig {
  drawType: TombArtifactsDrawType
  inherited: boolean
}

function normalizeTombDrawType(v: unknown): TombArtifactsDrawType | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (!s) return null
  if (s === 'zhao_ling' || s === 'zhaoling' || s === '2' || s === '招灵' || s === '召灵' || s === '器灵') {
    return 'zhao_ling'
  }
  if (s === 'xun_qi' || s === 'xunqi' || s === '1' || s === '寻器' || s === '法器') {
    return 'xun_qi'
  }
  return null
}

export function extractTombArtifactsConfig(
  rawYaml: string,
  scopeServerId: string,
): TombArtifactsYamlConfig {
  const fallback: TombArtifactsYamlConfig = { drawType: 'xun_qi', inherited: Boolean(scopeServerId) }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.tomb_artifacts)
    const baseDraw = normalizeTombDrawType(g.draw_type) ?? 'xun_qi'
    if (!scopeServerId) return { drawType: baseDraw, inherited: false }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovTa = asObj(ov.tomb_artifacts)
    const ovDraw = normalizeTombDrawType(ovTa.draw_type)
    return {
      drawType: ovDraw ?? baseDraw,
      inherited: ovDraw === null,
    }
  } catch {
    return fallback
  }
}

export function applyTombArtifactsConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<TombArtifactsYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'tomb_artifacts']
    : ['scheduler', 'tomb_artifacts']
  doc.setIn([...basePath, 'draw_type'], normalizeTombDrawType(cfg.drawType) ?? 'xun_qi')
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 8. 诸法洞天挑战 (scheduler.zhufa_expedition)
export type ZhufaExpeditionMode = 'auto' | 'quick_only' | 'challenge_only'

export interface ZhufaExpeditionYamlConfig {
  mode: ZhufaExpeditionMode
  claimChest: boolean
  inherited: boolean
}

function normalizeZhufaMode(v: unknown): ZhufaExpeditionMode | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (!s) return null
  if (s === 'quick_only' || s === 'quick' || s === '斩杀' || s === '仅斩杀') return 'quick_only'
  if (s === 'challenge_only' || s === 'challenge' || s === '正常挑战' || s === '仅挑战') return 'challenge_only'
  if (s === 'auto' || s === '自动') return 'auto'
  return null
}

export function extractZhufaExpeditionConfig(
  rawYaml: string,
  scopeServerId: string,
): ZhufaExpeditionYamlConfig {
  const fallback: ZhufaExpeditionYamlConfig = {
    mode: 'auto',
    claimChest: true,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.zhufa_expedition)
    const baseMode = normalizeZhufaMode(g.mode) ?? 'auto'
    const baseChest = typeof g.claim_chest === 'boolean' ? g.claim_chest : true
    if (!scopeServerId) return { mode: baseMode, claimChest: baseChest, inherited: false }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovZ = asObj(ov.zhufa_expedition)
    const ovMode = normalizeZhufaMode(ovZ.mode)
    const hasOvChest = typeof ovZ.claim_chest === 'boolean'
    return {
      mode: ovMode ?? baseMode,
      claimChest: hasOvChest ? (ovZ.claim_chest as boolean) : baseChest,
      inherited: ovMode === null && !hasOvChest,
    }
  } catch {
    return fallback
  }
}

export function applyZhufaExpeditionConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<ZhufaExpeditionYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'zhufa_expedition']
    : ['scheduler', 'zhufa_expedition']
  doc.setIn([...basePath, 'mode'], normalizeZhufaMode(cfg.mode) ?? 'auto')
  doc.setIn([...basePath, 'claim_chest'], Boolean(cfg.claimChest))
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 9. 年度票选·人气伙伴 (scheduler.year_vote)
export interface YearVoteYamlConfig {
  partnerName: string
  inherited: boolean
}

export function extractYearVoteConfig(
  rawYaml: string,
  scopeServerId: string,
): YearVoteYamlConfig {
  const fallback: YearVoteYamlConfig = { partnerName: '玲珑', inherited: Boolean(scopeServerId) }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.year_vote)
    const baseName = typeof g.partner_name === 'string' && g.partner_name.trim() ? g.partner_name.trim() : '玲珑'
    if (!scopeServerId) return { partnerName: baseName, inherited: false }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovYv = asObj(ov.year_vote)
    const ovName = typeof ovYv.partner_name === 'string' && ovYv.partner_name.trim() ? ovYv.partner_name.trim() : null
    return {
      partnerName: ovName ?? baseName,
      inherited: ovName === null,
    }
  } catch {
    return fallback
  }
}

export function applyYearVoteConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<YearVoteYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'year_vote']
    : ['scheduler', 'year_vote']
  const name = cfg.partnerName.trim() || '玲珑'
  doc.setIn([...basePath, 'partner_name'], name)
  return doc.toString({ indent: 2, lineWidth: 120 })
}

// 10. 拨云见日 (scheduler.clear_clouds)
export interface ClearCloudsYamlConfig {
  bigAwardIds: number[]
  inherited: boolean
}

function normalizePositiveIntList(v: unknown): number[] | null {
  if (!Array.isArray(v)) return null
  const out: number[] = []
  const seen = new Set<number>()
  for (const item of v) {
    const n = Number(item)
    if (Number.isInteger(n) && n > 0 && !seen.has(n)) {
      seen.add(n)
      out.push(n)
    }
  }
  return out
}

export function extractClearCloudsConfig(
  rawYaml: string,
  scopeServerId: string,
): ClearCloudsYamlConfig {
  const fallback: ClearCloudsYamlConfig = { bigAwardIds: [], inherited: Boolean(scopeServerId) }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.clear_clouds)
    const baseIds = normalizePositiveIntList(g.big_award_ids) ?? []
    if (!scopeServerId) return { bigAwardIds: baseIds, inherited: false }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovCc = asObj(ov.clear_clouds)
    const ovIds = normalizePositiveIntList(ovCc.big_award_ids)
    return {
      bigAwardIds: ovIds ?? baseIds,
      inherited: ovIds === null,
    }
  } catch {
    return fallback
  }
}

export function applyClearCloudsConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<ClearCloudsYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'clear_clouds']
    : ['scheduler', 'clear_clouds']
  const ids = normalizePositiveIntList(cfg.bigAwardIds) ?? []
  doc.setIn([...basePath, 'big_award_ids'], ids)
  return doc.toString({ indent: 2, lineWidth: 120 })
}


// 11. 戮仙易位台 (scheduler.era_super_sport)
export type EraSuperSportStrategy = 'balanced' | 'safe' | 'climb'

export interface EraSuperSportYamlConfig {
  strategy: EraSuperSportStrategy
  useFreeRefresh: boolean
  inherited: boolean
}

function normalizeEraSuperSportStrategy(v: unknown): EraSuperSportStrategy | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (s === 'balanced' || s === 'safe' || s === 'climb') return s
  return null
}

export function extractEraSuperSportConfig(
  rawYaml: string,
  scopeServerId: string,
): EraSuperSportYamlConfig {
  const fallback: EraSuperSportYamlConfig = {
    strategy: 'balanced',
    useFreeRefresh: true,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.era_super_sport)
    const baseStrategy = normalizeEraSuperSportStrategy(g.strategy) ?? 'balanced'
    const baseRefresh = typeof g.use_free_refresh === 'boolean' ? g.use_free_refresh : true
    if (!scopeServerId) {
      return { strategy: baseStrategy, useFreeRefresh: baseRefresh, inherited: false }
    }
    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovEs = asObj(ov.era_super_sport)
    const ovStrategy = normalizeEraSuperSportStrategy(ovEs.strategy)
    const ovRefresh = typeof ovEs.use_free_refresh === 'boolean' ? ovEs.use_free_refresh : null
    return {
      strategy: ovStrategy ?? baseStrategy,
      useFreeRefresh: ovRefresh ?? baseRefresh,
      inherited: ovStrategy === null && ovRefresh === null,
    }
  } catch {
    return fallback
  }
}

export function applyEraSuperSportConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<EraSuperSportYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'era_super_sport']
    : ['scheduler', 'era_super_sport']
  const strategy = normalizeEraSuperSportStrategy(cfg.strategy) ?? 'balanced'
  doc.setIn([...basePath, 'strategy'], strategy)
  doc.setIn([...basePath, 'use_free_refresh'], Boolean(cfg.useFreeRefresh))
  return doc.toString({ indent: 2, lineWidth: 120 })
}


// 12. 仙弈道争（自走棋） (scheduler.xian_yi_dao_zheng)
export type XianYiMode = 'auto' | 'climb' | 'farm_week' | 'achievement'
export type XianYiPriorityPreset = 'idle' | 'low' | 'normal' | 'high' | 'core'

export interface XianYiDaoZhengYamlConfig {
  mode: XianYiMode
  priority: string
  maxGamesPerRun: number
  cooldownMinutes: number
  continueAfterWeekCap: boolean
  inherited: boolean
}

function normalizeXianYiMode(v: unknown): XianYiMode | null {
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (s === 'auto' || s === 'climb' || s === 'farm_week' || s === 'achievement') return s
  return null
}

function normalizeXianYiPriority(v: unknown): string | null {
  if (typeof v === 'number' && Number.isFinite(v)) {
    const n = Math.min(490, Math.max(1, Math.floor(v)))
    return String(n)
  }
  if (typeof v !== 'string') return null
  const s = v.trim().toLowerCase()
  if (!s) return null
  if (s === 'idle' || s === 'low' || s === 'normal' || s === 'standard' || s === 'high' || s === 'core') {
    return s === 'standard' ? 'normal' : s
  }
  if (/^\d+$/.test(s)) {
    const n = Math.min(490, Math.max(1, Number(s)))
    return String(n)
  }
  return null
}

export function extractXianYiDaoZhengConfig(
  rawYaml: string,
  scopeServerId: string,
): XianYiDaoZhengYamlConfig {
  const fallback: XianYiDaoZhengYamlConfig = {
    mode: 'auto',
    priority: 'idle',
    maxGamesPerRun: 6,
    cooldownMinutes: 5,
    continueAfterWeekCap: true,
    inherited: Boolean(scopeServerId),
  }
  if (!rawYaml.trim()) return fallback
  try {
    const doc = parseDocument(rawYaml)
    const root = asObj(doc.toJS())
    const sched = asObj(root.scheduler)
    const g = asObj(sched.xian_yi_dao_zheng)

    const base: XianYiDaoZhengYamlConfig = {
      mode: normalizeXianYiMode(g.mode) ?? 'auto',
      priority: normalizeXianYiPriority(g.priority) ?? 'idle',
      maxGamesPerRun: Math.min(50, Math.max(1, asInt(g.max_games_per_run) ?? 6)),
      cooldownMinutes: Math.min(120, Math.max(1, asInt(g.cooldown_minutes) ?? 5)),
      continueAfterWeekCap: asBool(g.continue_after_week_cap) ?? true,
      inherited: false,
    }
    if (!scopeServerId) return base

    const overrides = asObj(sched.server_overrides)
    const ov = asObj(overrides[scopeServerId])
    const ovXy = asObj(ov.xian_yi_dao_zheng)
    const ovMode = normalizeXianYiMode(ovXy.mode)
    const ovPrio = normalizeXianYiPriority(ovXy.priority)
    const ovMax = asInt(ovXy.max_games_per_run)
    const ovCd = asInt(ovXy.cooldown_minutes)
    const ovCont = asBool(ovXy.continue_after_week_cap)
    const hasOverride =
      ovMode !== null || ovPrio !== null || ovMax !== null || ovCd !== null || ovCont !== null

    return {
      mode: ovMode ?? base.mode,
      priority: ovPrio ?? base.priority,
      maxGamesPerRun: Math.min(50, Math.max(1, ovMax ?? base.maxGamesPerRun)),
      cooldownMinutes: Math.min(120, Math.max(1, ovCd ?? base.cooldownMinutes)),
      continueAfterWeekCap: ovCont ?? base.continueAfterWeekCap,
      inherited: !hasOverride,
    }
  } catch {
    return fallback
  }
}

export function applyXianYiDaoZhengConfig(
  rawYaml: string,
  scopeServerId: string,
  cfg: Omit<XianYiDaoZhengYamlConfig, 'inherited'>,
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'xian_yi_dao_zheng']
    : ['scheduler', 'xian_yi_dao_zheng']

  doc.setIn([...basePath, 'mode'], normalizeXianYiMode(cfg.mode) ?? 'auto')
  doc.setIn([...basePath, 'priority'], normalizeXianYiPriority(cfg.priority) ?? 'idle')
  doc.setIn(
    [...basePath, 'max_games_per_run'],
    Math.min(50, Math.max(1, Math.floor(Number(cfg.maxGamesPerRun) || 6))),
  )
  doc.setIn(
    [...basePath, 'cooldown_minutes'],
    Math.min(120, Math.max(1, Math.floor(Number(cfg.cooldownMinutes) || 5))),
  )
  doc.setIn([...basePath, 'continue_after_week_cap'], Boolean(cfg.continueAfterWeekCap))
  return doc.toString({ indent: 2, lineWidth: 120 })
}
