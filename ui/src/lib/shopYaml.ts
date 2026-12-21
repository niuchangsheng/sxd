import { parseDocument, YAMLSeq } from 'yaml'

export type AllowedCurrency =
  | 'coin'
  | 'daoyuan'
  | 'yellow_jade'
  | 'honor'
  | 'sixvsix_score'
  | 'sheng_hun'
  | 'abyss_score'
  | 'dragon_coin'
  | 'shanhai_stone'
  | 'arena_exploit'
  | 'union_contribute'
export type CurrencyMode = 'coin_only' | 'coin_and_daoyuan'

export const ALL_ALLOWED_CURRENCIES: AllowedCurrency[] = [
  'coin',
  'daoyuan',
  'yellow_jade',
  'honor',
  'sixvsix_score',
  'sheng_hun',
  'abyss_score',
  'dragon_coin',
  'shanhai_stone',
  'arena_exploit',
  'union_contribute',
]

export const CURRENCY_META: Record<
  AllowedCurrency,
  { label: string; shortLabel: string; desc: string }
> = {
  coin: {
    label: '金币 / 铜钱',
    shortLabel: '铜钱',
    desc: '道缘/VIP 商店、云游商店与琳琅阁的铜钱档商品',
  },
  daoyuan: {
    label: '道源 / 道缘',
    shortLabel: '道源',
    desc: '道缘/VIP 商店与云游商店的道源档商品',
  },
  yellow_jade: {
    label: '黄玉牌',
    shortLabel: '黄玉牌',
    desc: '限购商城（玉牌限购 Mod 2/124）每周限购道具',
  },
  honor: {
    label: '仙盟功勋',
    shortLabel: '功勋',
    desc: '仙盟功勋商店（Mod 224）',
  },
  sixvsix_score: {
    label: '群盟会积分',
    shortLabel: '群盟会积分',
    desc: '仙盟群盟会商店（Mod 258）',
  },
  sheng_hun: {
    label: '圣魂',
    shortLabel: '圣魂',
    desc: '圣域竞技场商店（Mod 384）',
  },
  abyss_score: {
    label: '界渊积分',
    shortLabel: '界渊积分',
    desc: '界渊之战积分商店（Mod 818）',
  },
  dragon_coin: {
    label: '龙域币',
    shortLabel: '龙域币',
    desc: '无尽龙域商店（Mod 534 祝福与幸运日召唤）',
  },
  shanhai_stone: {
    label: '山海石',
    shortLabel: '山海石',
    desc: '山海商店（Mod 467）',
  },
  arena_exploit: {
    label: '仙界荣誉',
    shortLabel: '荣誉',
    desc: '仙界竞技场荣誉商店（Mod 214）',
  },
  union_contribute: {
    label: '仙盟/圣盟贡献',
    shortLabel: '盟贡献',
    desc: '仙盟商店（Mod 193 卡魂）与圣盟商店（Mod 413）',
  },
}

export interface ShuilingScopeConfig {
  allowYellowJade: boolean
  maxFavorability: number
  reserveYellowJade: number
  inherited: boolean
}

export interface ParsedShuilingOverview {
  global: ShuilingScopeConfig
  byServer: Record<string, ShuilingScopeConfig>
}

export interface ShopScopeConfig {
  allowedCurrencies: AllowedCurrency[]
  currencyMode: CurrencyMode
  items: number[]
  inheritedCurrency: boolean
  inheritedItems: boolean
}

export interface ParsedShopOverview {
  servers: string[]
  global: ShopScopeConfig
  byServer: Record<string, ShopScopeConfig>
}

export function normalizeCurrencyToken(raw: unknown): AllowedCurrency | null {
  if (typeof raw !== 'string') return null
  const token = raw.trim().toLowerCase()
  switch (token) {
    case 'coin':
    case 'gold':
    case 'tongqian':
    case '铜钱':
    case '金币':
      return 'coin'
    case 'daoyuan':
    case 'dao_yuan':
    case '道源':
    case '道缘':
      return 'daoyuan'
    case 'yellow_jade':
    case 'yellowjade':
    case 'yupai':
    case 'yu_pai':
    case 'jade':
    case '黄玉牌':
    case '玉牌':
      return 'yellow_jade'
    case 'honor':
    case 'merit':
    case 'gongxun':
    case 'faction_honor':
    case 'union_honor':
    case '功勋':
    case '仙盟功勋':
      return 'honor'
    case 'sixvsix_score':
    case 'sixvsix':
    case 'union_sixvsix':
    case 'qunmenghui':
    case 'qunmenghui_score':
    case '群盟会':
    case '群盟会积分':
      return 'sixvsix_score'
    case 'sheng_hun':
    case 'shenghun':
    case 'sa_super_sport':
    case '圣魂':
    case '圣域竞技场':
      return 'sheng_hun'
    case 'abyss_score':
    case 'abyss':
    case 'jieyuan':
    case '界渊':
    case '界渊积分':
      return 'abyss_score'
    case 'dragon_coin':
    case 'dragoncoin':
    case 'dragon':
    case 'longyubi':
    case '龙域币':
    case '无尽龙域':
      return 'dragon_coin'
    case 'shanhai_stone':
    case 'shanhai':
    case 'shanhaishi':
    case '山海石':
    case '山海商店':
      return 'shanhai_stone'
    case 'arena_exploit':
    case 'exploit':
    case 'st_arena':
    case '仙界荣誉':
    case '荣誉':
    case '战功':
      return 'arena_exploit'
    case 'union_contribute':
    case 'contribute':
    case 'union_contrib':
    case 'gongxian':
    case '仙盟贡献':
    case '圣盟贡献':
    case '贡献':
      return 'union_contribute'
    default:
      // 严守 0 元宝红线：任何 ingot / yuanbao 或未知货币一律拒绝
      return null
  }
}

export function canonicalizeCurrencies(list: readonly unknown[]): AllowedCurrency[] {
  const picked = new Set<AllowedCurrency>()
  for (const item of list) {
    const norm = normalizeCurrencyToken(item)
    if (norm) picked.add(norm)
  }
  return ALL_ALLOWED_CURRENCIES.filter((c) => picked.has(c))
}

function asCurrencyMode(raw: unknown): CurrencyMode | null {
  if (raw === 'coin_only') return 'coin_only'
  if (raw === 'coin_and_daoyuan' || raw === 'all') return 'coin_and_daoyuan'
  return null
}

function currenciesFromMode(mode: CurrencyMode): AllowedCurrency[] {
  return mode === 'coin_only' ? ['coin'] : ['coin', 'daoyuan']
}

export function deriveCurrencyMode(allowed: readonly AllowedCurrency[]): CurrencyMode {
  return allowed.includes('daoyuan') ? 'coin_and_daoyuan' : 'coin_only'
}

function extractNodeCurrencies(node: Record<string, unknown>): AllowedCurrency[] | null {
  if (Array.isArray(node.allowed_currencies)) {
    return canonicalizeCurrencies(node.allowed_currencies)
  }
  const legacy = asCurrencyMode(node.currency_mode)
  if (legacy) {
    return currenciesFromMode(legacy)
  }
  return null
}

function asItemIds(raw: unknown): number[] | null {
  if (!Array.isArray(raw)) return null
  const out: number[] = []
  for (const v of raw) {
    const n = Number(v)
    if (Number.isInteger(n) && n > 0 && !out.includes(n)) {
      out.push(n)
    }
  }
  return out
}

export function extractShopConfigFromYaml(rawYaml: string): ParsedShopOverview {
  const fallback: ParsedShopOverview = {
    servers: [],
    global: {
      allowedCurrencies: ['coin', 'daoyuan'],
      currencyMode: 'coin_and_daoyuan',
      items: [],
      inheritedCurrency: false,
      inheritedItems: false,
    },
    byServer: {},
  }
  if (!rawYaml.trim()) return fallback

  try {
    const doc = parseDocument(rawYaml)
    const obj = doc.toJS() as Record<string, unknown> | null
    if (!obj || typeof obj !== 'object') return fallback

    const servers = new Set<string>()
    const accounts = Array.isArray(obj.accounts) ? obj.accounts : []
    for (const acc of accounts) {
      if (acc && typeof acc === 'object' && Array.isArray((acc as Record<string, unknown>).roles)) {
        for (const r of (acc as Record<string, unknown>).roles as Array<Record<string, unknown>>) {
          if (typeof r?.server_id === 'string' && r.server_id.trim()) {
            servers.add(r.server_id.trim())
          }
        }
      }
    }

    const sched = (obj.scheduler && typeof obj.scheduler === 'object'
      ? obj.scheduler
      : {}) as Record<string, unknown>
    const globalCurrencies = extractNodeCurrencies(sched) ?? ['coin', 'daoyuan']
    const globalShop = (sched.shop && typeof sched.shop === 'object'
      ? sched.shop
      : {}) as Record<string, unknown>
    const globalItems = asItemIds(globalShop.items) ?? []

    const overrides = (sched.server_overrides && typeof sched.server_overrides === 'object'
      ? sched.server_overrides
      : {}) as Record<string, Record<string, unknown>>
    for (const sid of Object.keys(overrides)) {
      servers.add(sid)
    }

    const byServer: Record<string, ShopScopeConfig> = {}
    for (const sid of servers) {
      const ov = overrides[sid] ?? {}
      const ovCurrencies = extractNodeCurrencies(ov)
      const effectiveCurrencies = ovCurrencies ?? [...globalCurrencies]
      const ovShop = (ov.shop && typeof ov.shop === 'object'
        ? ov.shop
        : {}) as Record<string, unknown>
      const ovItems = asItemIds(ovShop.items)
      byServer[sid] = {
        allowedCurrencies: effectiveCurrencies,
        currencyMode: deriveCurrencyMode(effectiveCurrencies),
        items: ovItems ?? [...globalItems],
        inheritedCurrency: ovCurrencies === null,
        inheritedItems: ovItems === null,
      }
    }

    return {
      servers: Array.from(servers),
      global: {
        allowedCurrencies: globalCurrencies,
        currencyMode: deriveCurrencyMode(globalCurrencies),
        items: globalItems,
        inheritedCurrency: false,
        inheritedItems: false,
      },
      byServer,
    }
  } catch {
    return fallback
  }
}

/**
 * 以保留注释和脱敏占位符的方式，仅更新目标作用域（全局或某区服）的 allowed_currencies、currency_mode 与 shop.items。
 */
export function applyShopConfigToYaml(
  rawYaml: string,
  scopeServerId: string,
  allowedCurrencies: readonly AllowedCurrency[],
  itemIds: number[],
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')

  const canonical = canonicalizeCurrencies(allowedCurrencies)
  const curSeq = doc.createNode(canonical) as YAMLSeq
  curSeq.flow = true
  const derivedMode = deriveCurrencyMode(canonical)

  const sorted = Array.from(new Set(itemIds.filter((n) => Number.isInteger(n) && n > 0))).sort(
    (a, b) => a - b,
  )
  const itemSeq = doc.createNode(sorted) as YAMLSeq
  itemSeq.flow = true

  if (!scopeServerId) {
    doc.setIn(['scheduler', 'allowed_currencies'], curSeq)
    doc.setIn(['scheduler', 'currency_mode'], derivedMode)
    doc.setIn(['scheduler', 'shop', 'items'], itemSeq)
  } else {
    doc.setIn(['scheduler', 'server_overrides', scopeServerId, 'allowed_currencies'], curSeq)
    doc.setIn(['scheduler', 'server_overrides', scopeServerId, 'currency_mode'], derivedMode)
    doc.setIn(['scheduler', 'server_overrides', scopeServerId, 'shop', 'items'], itemSeq)
  }

  return doc.toString({ indent: 2, lineWidth: 120 })
}

function parseShuilingNode(node: Record<string, unknown> | undefined): {
  allowYellowJade?: boolean
  maxFavorability?: number
  reserveYellowJade?: number
} {
  if (!node || typeof node !== 'object') return {}
  const sl = node.shuiling_invitation
  if (!sl || typeof sl !== 'object') return {}
  const rec = sl as Record<string, unknown>
  const out: {
    allowYellowJade?: boolean
    maxFavorability?: number
    reserveYellowJade?: number
  } = {}
  if (typeof rec.allow_yellow_jade === 'boolean') {
    out.allowYellowJade = rec.allow_yellow_jade
  }
  if (typeof rec.max_favorability === 'number' && Number.isFinite(rec.max_favorability) && rec.max_favorability > 0) {
    out.maxFavorability = Math.floor(rec.max_favorability)
  }
  if (typeof rec.reserve_yellow_jade === 'number' && Number.isFinite(rec.reserve_yellow_jade) && rec.reserve_yellow_jade >= 0) {
    out.reserveYellowJade = Math.floor(rec.reserve_yellow_jade)
  }
  return out
}

export function extractShuilingConfigFromYaml(rawYaml: string): ParsedShuilingOverview {
  const defaultScope: ShuilingScopeConfig = {
    allowYellowJade: false,
    maxFavorability: 800,
    reserveYellowJade: 0,
    inherited: false,
  }
  if (!rawYaml.trim()) {
    return { global: { ...defaultScope }, byServer: {} }
  }
  try {
    const doc = parseDocument(rawYaml)
    const obj = doc.toJS() as Record<string, unknown> | null
    if (!obj || typeof obj !== 'object') {
      return { global: { ...defaultScope }, byServer: {} }
    }
    const sched = (obj.scheduler && typeof obj.scheduler === 'object'
      ? obj.scheduler
      : {}) as Record<string, unknown>
    const g = parseShuilingNode(sched)
    const globalCfg: ShuilingScopeConfig = {
      allowYellowJade: g.allowYellowJade ?? false,
      maxFavorability: g.maxFavorability ?? 800,
      reserveYellowJade: g.reserveYellowJade ?? 0,
      inherited: false,
    }

    const servers = new Set<string>()
    const accounts = Array.isArray(obj.accounts) ? obj.accounts : []
    for (const acc of accounts) {
      if (acc && typeof acc === 'object' && Array.isArray((acc as Record<string, unknown>).roles)) {
        for (const r of (acc as Record<string, unknown>).roles as Array<Record<string, unknown>>) {
          if (typeof r?.server_id === 'string' && r.server_id.trim()) {
            servers.add(r.server_id.trim())
          }
        }
      }
    }
    const overrides = (sched.server_overrides && typeof sched.server_overrides === 'object'
      ? sched.server_overrides
      : {}) as Record<string, Record<string, unknown>>
    for (const sid of Object.keys(overrides)) {
      servers.add(sid)
    }

    const byServer: Record<string, ShuilingScopeConfig> = {}
    for (const sid of servers) {
      const ov = parseShuilingNode(overrides[sid])
      const hasOverride =
        ov.allowYellowJade !== undefined ||
        ov.maxFavorability !== undefined ||
        ov.reserveYellowJade !== undefined
      byServer[sid] = {
        allowYellowJade: ov.allowYellowJade ?? globalCfg.allowYellowJade,
        maxFavorability: ov.maxFavorability ?? globalCfg.maxFavorability,
        reserveYellowJade: ov.reserveYellowJade ?? globalCfg.reserveYellowJade,
        inherited: !hasOverride,
      }
    }
    return { global: globalCfg, byServer }
  } catch {
    return { global: { ...defaultScope }, byServer: {} }
  }
}

export function applyShuilingConfigToYaml(
  rawYaml: string,
  scopeServerId: string,
  cfg: { allowYellowJade: boolean; maxFavorability: number; reserveYellowJade: number },
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')
  const maxFav =
    Number.isFinite(cfg.maxFavorability) && cfg.maxFavorability > 0
      ? Math.floor(cfg.maxFavorability)
      : 800
  const reserve =
    Number.isFinite(cfg.reserveYellowJade) && cfg.reserveYellowJade >= 0
      ? Math.floor(cfg.reserveYellowJade)
      : 0

  const basePath = scopeServerId
    ? ['scheduler', 'server_overrides', scopeServerId, 'shuiling_invitation']
    : ['scheduler', 'shuiling_invitation']
  doc.setIn([...basePath, 'allow_yellow_jade'], Boolean(cfg.allowYellowJade))
  doc.setIn([...basePath, 'max_favorability'], maxFav)
  doc.setIn([...basePath, 'reserve_yellow_jade'], reserve)
  return doc.toString({ indent: 2, lineWidth: 120 })
}
