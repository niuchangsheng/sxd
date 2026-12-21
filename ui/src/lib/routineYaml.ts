import { parseDocument } from 'yaml'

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
