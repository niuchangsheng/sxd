import { parseDocument, YAMLSeq } from 'yaml'

export type CurrencyMode = 'coin_only' | 'coin_and_daoyuan'

export interface ShopScopeConfig {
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

function asCurrencyMode(raw: unknown): CurrencyMode | null {
  if (raw === 'coin_only') return 'coin_only'
  if (raw === 'coin_and_daoyuan' || raw === 'all') return 'coin_and_daoyuan'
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
    const globalCurrency = asCurrencyMode(sched.currency_mode) ?? 'coin_and_daoyuan'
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
      const ovCur = asCurrencyMode(ov.currency_mode)
      const ovShop = (ov.shop && typeof ov.shop === 'object'
        ? ov.shop
        : {}) as Record<string, unknown>
      const ovItems = asItemIds(ovShop.items)
      byServer[sid] = {
        currencyMode: ovCur ?? globalCurrency,
        items: ovItems ?? [...globalItems],
        inheritedCurrency: ovCur === null,
        inheritedItems: ovItems === null,
      }
    }

    return {
      servers: Array.from(servers),
      global: {
        currencyMode: globalCurrency,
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
 * 以保留注释和脱敏占位符的方式，仅更新目标作用域（全局或某区服）的 currency_mode 与 shop.items。
 */
export function applyShopConfigToYaml(
  rawYaml: string,
  scopeServerId: string,
  currencyMode: CurrencyMode,
  itemIds: number[],
): string {
  const doc = parseDocument(rawYaml.trim() ? rawYaml : '{}')

  const sorted = Array.from(new Set(itemIds.filter((n) => Number.isInteger(n) && n > 0))).sort(
    (a, b) => a - b,
  )
  const seq = doc.createNode(sorted) as YAMLSeq
  seq.flow = true

  if (!scopeServerId) {
    doc.setIn(['scheduler', 'currency_mode'], currencyMode)
    doc.setIn(['scheduler', 'shop', 'items'], seq)
  } else {
    doc.setIn(['scheduler', 'server_overrides', scopeServerId, 'currency_mode'], currencyMode)
    doc.setIn(['scheduler', 'server_overrides', scopeServerId, 'shop', 'items'], seq)
  }

  return doc.toString({ indent: 2, lineWidth: 120 })
}
