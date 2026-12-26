import type { RoleCultivationSnapshot, RoleDetailSnapshot, RoleResourcesSnapshot, RoleTeamSystemsSnapshot } from '@/types/api'

/** 默认本地缓存过期时间：1 天（24 小时） */
export const DEFAULT_INSPECTOR_CACHE_TTL_MS = 24 * 60 * 60 * 1000

const CACHE_PREFIX = 'sxd.inspector.cache.v1:'

export interface LocalCacheEnvelope<T> {
  cachedAt: number
  expiresAt: number
  data: T
}

export interface LocalCacheLookup<T> {
  data: T
  cachedAt: number
  expiresAt: number
  expired: boolean
}

function detailKey(nodeId: string, roleId: string, playerRoleId: number): string {
  const prid = playerRoleId > 0 ? String(playerRoleId) : 'main'
  return `${CACHE_PREFIX}detail:${nodeId}:${roleId}:${prid}`
}

function resourcesKey(nodeId: string, roleId: string): string {
  return `${CACHE_PREFIX}resources:${nodeId}:${roleId}`
}

function parseEnvelope<T>(raw: string | null): LocalCacheLookup<T> | null {
  if (!raw) return null
  try {
    const env = JSON.parse(raw) as LocalCacheEnvelope<T>
    if (!env || typeof env !== 'object' || !env.data || !Number.isFinite(env.expiresAt)) {
      return null
    }
    return {
      data: env.data,
      cachedAt: Number(env.cachedAt) || 0,
      expiresAt: Number(env.expiresAt),
      expired: Date.now() >= Number(env.expiresAt),
    }
  } catch {
    return null
  }
}

function computeTiming(meta?: {
  cached_at?: string
  expires_at?: string
  synced_at?: string
}): { cachedAt: number; expiresAt: number } {
  const now = Date.now()
  const parsedCached = meta?.cached_at
    ? Date.parse(meta.cached_at)
    : meta?.synced_at
      ? Date.parse(meta.synced_at)
      : NaN
  const cachedAt = Number.isFinite(parsedCached) ? parsedCached : now

  const parsedExpires = meta?.expires_at ? Date.parse(meta.expires_at) : NaN
  const expiresAt =
    Number.isFinite(parsedExpires) && parsedExpires > cachedAt
      ? parsedExpires
      : cachedAt + DEFAULT_INSPECTOR_CACHE_TTL_MS
  return { cachedAt, expiresAt }
}

function pruneExpiredEntries(): void {
  try {
    const now = Date.now()
    const keysToDelete: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i)
      if (!k || !k.startsWith(CACHE_PREFIX)) continue
      const parsed = parseEnvelope<unknown>(localStorage.getItem(k))
      if (!parsed || now >= parsed.expiresAt) {
        keysToDelete.push(k)
      }
    }
    for (const k of keysToDelete) {
      localStorage.removeItem(k)
    }
  } catch {
    // ignore storage errors in restricted contexts
  }
}

function writeRaw<T>(key: string, data: T, cachedAt: number, expiresAt: number): void {
  const payload = JSON.stringify({ cachedAt, expiresAt, data } satisfies LocalCacheEnvelope<T>)
  try {
    localStorage.setItem(key, payload)
  } catch {
    pruneExpiredEntries()
    try {
      localStorage.setItem(key, payload)
    } catch {
      // ignore if storage is full or disabled
    }
  }
}

export function readCachedRoleDetail(
  nodeId: string,
  roleId: string,
  playerRoleId = 0,
): LocalCacheLookup<RoleDetailSnapshot> | null {
  try {
    return parseEnvelope<RoleDetailSnapshot>(localStorage.getItem(detailKey(nodeId, roleId, playerRoleId)))
  } catch {
    return null
  }
}

export function writeCachedRoleDetail(
  nodeId: string,
  roleId: string,
  requestedPlayerRoleId: number,
  snap: RoleDetailSnapshot,
): { cachedAt: number; expiresAt: number } {
  const timing = computeTiming(snap)
  writeRaw(detailKey(nodeId, roleId, requestedPlayerRoleId), snap, timing.cachedAt, timing.expiresAt)
  if (snap.selected_player_role_id > 0 && snap.selected_player_role_id !== requestedPlayerRoleId) {
    writeRaw(
      detailKey(nodeId, roleId, snap.selected_player_role_id),
      snap,
      timing.cachedAt,
      timing.expiresAt,
    )
  }
  if (snap.is_main_role && requestedPlayerRoleId !== 0) {
    writeRaw(detailKey(nodeId, roleId, 0), snap, timing.cachedAt, timing.expiresAt)
  }
  return timing
}

export function readCachedRoleResources(
  nodeId: string,
  roleId: string,
): LocalCacheLookup<RoleResourcesSnapshot> | null {
  try {
    return parseEnvelope<RoleResourcesSnapshot>(localStorage.getItem(resourcesKey(nodeId, roleId)))
  } catch {
    return null
  }
}

export function writeCachedRoleResources(
  nodeId: string,
  roleId: string,
  snap: RoleResourcesSnapshot,
): { cachedAt: number; expiresAt: number } {
  const timing = computeTiming(snap)
  writeRaw(resourcesKey(nodeId, roleId), snap, timing.cachedAt, timing.expiresAt)
  return timing
}

export function formatCacheRemaining(expiresAtMs: number): string {
  const diffSec = Math.floor((expiresAtMs - Date.now()) / 1000)
  if (diffSec <= 0) return '已过期'
  const hours = Math.floor(diffSec / 3600)
  const mins = Math.floor((diffSec % 3600) / 60)
  if (hours >= 1) {
    return mins > 0 ? `剩余 ${hours}小时${mins}分` : `剩余 ${hours}小时`
  }
  if (mins >= 1) {
    return `剩余 ${mins}分钟`
  }
  return '即将过期'
}

export function formatShortTimestamp(epochMs: number): string {
  if (!Number.isFinite(epochMs) || epochMs <= 0) return ''
  const d = new Date(epochMs)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function cultivationKey(nodeId: string, roleId: string, playerRoleId: number): string {
  const prid = playerRoleId > 0 ? String(playerRoleId) : 'main'
  return `${CACHE_PREFIX}cultivation.v6:${nodeId}:${roleId}:${prid}`
}

function teamSystemsKey(nodeId: string, roleId: string): string {
  return `${CACHE_PREFIX}team_systems.v4:${nodeId}:${roleId}`
}

export function readCachedRoleCultivation(
  nodeId: string,
  roleId: string,
  playerRoleId = 0,
): LocalCacheLookup<RoleCultivationSnapshot> | null {
  try {
    return parseEnvelope<RoleCultivationSnapshot>(
      localStorage.getItem(cultivationKey(nodeId, roleId, playerRoleId)),
    )
  } catch {
    return null
  }
}

export function writeCachedRoleCultivation(
  nodeId: string,
  roleId: string,
  requestedPlayerRoleId: number,
  snap: RoleCultivationSnapshot,
): { cachedAt: number; expiresAt: number } {
  const timing = computeTiming(snap)
  writeRaw(cultivationKey(nodeId, roleId, requestedPlayerRoleId), snap, timing.cachedAt, timing.expiresAt)
  if (snap.selected_player_role_id > 0 && snap.selected_player_role_id !== requestedPlayerRoleId) {
    writeRaw(cultivationKey(nodeId, roleId, snap.selected_player_role_id), snap, timing.cachedAt, timing.expiresAt)
  }
  if (snap.is_main_role && requestedPlayerRoleId !== 0) {
    writeRaw(cultivationKey(nodeId, roleId, 0), snap, timing.cachedAt, timing.expiresAt)
  }
  return timing
}

export function readCachedRoleTeamSystems(
  nodeId: string,
  roleId: string,
): LocalCacheLookup<RoleTeamSystemsSnapshot> | null {
  try {
    return parseEnvelope<RoleTeamSystemsSnapshot>(
      localStorage.getItem(teamSystemsKey(nodeId, roleId)),
    )
  } catch {
    return null
  }
}

export function writeCachedRoleTeamSystems(
  nodeId: string,
  roleId: string,
  snap: RoleTeamSystemsSnapshot,
): { cachedAt: number; expiresAt: number } {
  const timing = computeTiming(snap)
  writeRaw(teamSystemsKey(nodeId, roleId), snap, timing.cachedAt, timing.expiresAt)
  return timing
}

