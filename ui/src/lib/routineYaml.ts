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
