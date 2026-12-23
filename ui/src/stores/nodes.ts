import { computed, markRaw, reactive, ref, shallowRef } from 'vue'
import { ApiError, NodeApiClient, normalizeBaseUrl } from '@/lib/api'
import { pushToast } from '@/stores/toast'
import { bindDesktopNodeHooks, initDesktopHost } from '@/stores/desktop'
import { bindAndroidNodeHooks, initAndroidHost } from '@/stores/android'
import type {
  HealthResponse,
  IngotAuditSummary,
  IngotRecord,
  LocalEngineStatus,
  LogEntry,
  NavTab,
  NodeProfile,
  NodeRuntimeState,
  PowerMode,
  RoleInfo,
  ServerEvent,
} from '@/types/api'

const NODES_STORAGE_KEY = 'sxd.nodes.v1'
const ACTIVE_NODE_KEY = 'sxd.active_node.v1'
const PREFS_STORAGE_KEY = 'sxd.prefs.v1'
const DESKTOP_LOCAL_NODE_ID = 'desktop-local-engine'
const ANDROID_LOCAL_NODE_ID = 'android-local-engine'

export function isEphemeralLocalNode(nodeId: string): boolean {
  return nodeId === DESKTOP_LOCAL_NODE_ID || nodeId === ANDROID_LOCAL_NODE_ID
}

export interface ConsolePrefs {
  sseEnabled: boolean
  pollIntervalSec: number
  powerMode: PowerMode
  prefsVersion?: number
}

const CURRENT_PREFS_VERSION = 2

function isPowerMode(v: unknown): v is PowerMode {
  return v === 'balanced' || v === 'eco' || v === 'realtime'
}

function loadPrefs(): ConsolePrefs {
  try {
    const raw = localStorage.getItem(PREFS_STORAGE_KEY)
    if (raw) {
      const p = JSON.parse(raw) as Partial<ConsolePrefs>
      const ver = typeof p.prefsVersion === 'number' ? p.prefsVersion : 1
      let poll =
        typeof p.pollIntervalSec === 'number' && p.pollIntervalSec >= 5
          ? p.pollIntervalSec
          : 30
      // 从旧版默认 15s 自动平滑迁移至 30s 省电基线（保留用户自行设定的其它档位）
      if (ver < CURRENT_PREFS_VERSION && poll === 15) {
        poll = 30
      }
      const resolved: ConsolePrefs = {
        sseEnabled: p.sseEnabled !== false,
        pollIntervalSec: poll,
        powerMode: isPowerMode(p.powerMode) ? p.powerMode : 'balanced',
        prefsVersion: CURRENT_PREFS_VERSION,
      }
      if (ver < CURRENT_PREFS_VERSION) {
        try {
          localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(resolved))
        } catch {
          // ignore storage quota errors
        }
      }
      return resolved
    }
  } catch {
    // fallback
  }
  return {
    sseEnabled: true,
    pollIntervalSec: 30,
    powerMode: 'balanced',
    prefsVersion: CURRENT_PREFS_VERSION,
  }
}

function loadNodes(): NodeProfile[] {
  const defaultLocal: NodeProfile = {
    id: 'current-origin',
    label: '当前节点',
    baseUrl: '',
    token: '',
    builtin: true,
  }
  try {
    const raw = localStorage.getItem(NODES_STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as NodeProfile[]
      if (Array.isArray(parsed) && parsed.length > 0) {
        const hasBuiltin = parsed.some((n) => n.id === 'current-origin')
        return hasBuiltin ? parsed : [defaultLocal, ...parsed]
      }
    }
  } catch {
    // fallback
  }
  return [defaultLocal]
}

export const prefs = reactive<ConsolePrefs>(loadPrefs())
export const nodeStates = reactive<Record<string, NodeRuntimeState>>({})
export const nodeOrder = ref<string[]>([])
export const activeNodeId = ref<string>(
  localStorage.getItem(ACTIVE_NODE_KEY) || 'current-origin',
)
export const liveLogs = shallowRef<LogEntry[]>([])
export const logsPaused = ref(false)
export const isSyncingAll = ref(false)
export const appForeground = ref(typeof document === 'undefined' ? true : !document.hidden)
export const appFocused = ref(typeof document === 'undefined' ? true : document.hasFocus())
export const appIdle = ref(false)
export const systemLowPower = ref(false)
export const routineEventSeq = ref(0)

export type PowerTier = 'background' | 'eco' | 'idle' | 'active'

export const powerTier = computed<PowerTier>(() => {
  if (!appForeground.value) return 'background'
  if (prefs.powerMode === 'eco' || systemLowPower.value) return 'eco'
  if (prefs.powerMode === 'balanced' && (!appFocused.value || appIdle.value)) return 'idle'
  return 'active'
})

export const effectivePollIntervalSec = computed<number>(() => {
  const tier = powerTier.value
  if (tier === 'background') return 0
  if (tier === 'eco') {
    const activeBase = Math.max(prefs.pollIntervalSec, 60)
    return !appFocused.value || appIdle.value ? Math.max(activeBase * 2, 180) : activeBase
  }
  if (tier === 'idle') {
    return Math.min(180, Math.max(prefs.pollIntervalSec * 3, 90))
  }
  return prefs.pollIntervalSec
})

const FOREGROUND_IDLE_MS = 60_000
const LOG_BATCH_FLUSH_MS = 300

let pollTimer: number | null = null
let idleTimer: number | null = null
let logFlushTimer: number | null = null
let closeActiveSse: (() => void) | null = null
let sseReconnectTimer: number | null = null
let activeTab: NavTab = 'dashboard'
let docVisible = typeof document === 'undefined' ? true : !document.hidden
let hostVisible = true
let hostFocused = true
let windowFocused = typeof document === 'undefined' ? true : document.hasFocus()
let visibilityListenersBound = false
let lastForegroundSyncAt = 0
let lastUserActivityAt = Date.now()
let loadingLogsNodeId: string | null = null
let nextLogSeq = 1
let pendingLogBatch: LogEntry[] = []
const lastAuditFetchAt = new Map<string, number>()
const nodeRefreshTimers = new Map<string, number>()
const nodeRefreshPendingAudit = new Map<string, boolean>()
const snapshotUnsupportedNodes = new Set<string>()
const lastRolesSignature = new Map<string, string>()
const lastAuditSignature = new Map<string, string>()
const lastHealthSignature = new Map<string, string>()

function createRuntime(profile: NodeProfile): NodeRuntimeState {
  return {
    profile: { ...profile },
    status: 'unknown',
    latencyMs: null,
    lastError: '',
    lastSyncAt: null,
    sseConnected: false,
    health: null,
    roles: [],
    ingotAudit: null,
  }
}

export function savePrefs() {
  prefs.prefsVersion = CURRENT_PREFS_VERSION
  localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(prefs))
  syncBodyPowerClasses()
  restartPolling()
  connectActiveNodeSse()
}

function persistProfiles() {
  const list = nodeOrder.value
    .map((id) => nodeStates[id]?.profile)
    .filter((p): p is NodeProfile => Boolean(p) && !isEphemeralLocalNode(p.id))
  localStorage.setItem(NODES_STORAGE_KEY, JSON.stringify(list))
}

function handleEmbeddedHostDetected() {
  // 桌面端 / Android 客户端模式下，同源 URL 托管的是静态壳而非挂机节点，移除无意义的 current-origin 占位项
  if (nodeStates['current-origin']) {
    delete nodeStates['current-origin']
    nodeOrder.value = nodeOrder.value.filter((id) => id !== 'current-origin')
    if (activeNodeId.value === 'current-origin') {
      activeNodeId.value = nodeOrder.value[0] || ''
    }
  }
}

function syncLocalEngineNode(nodeId: string, label: string, st: LocalEngineStatus) {
  if (st.running && st.base_url) {
    const profile: NodeProfile = {
      id: nodeId,
      label,
      baseUrl: normalizeBaseUrl(st.base_url),
      token: st.token || '',
      builtin: true,
    }
    if (nodeStates[nodeId]) {
      nodeStates[nodeId].profile = profile
    } else {
      nodeStates[nodeId] = createRuntime(profile)
      nodeOrder.value.push(nodeId)
    }
    if (!activeNodeId.value || !nodeStates[activeNodeId.value]) {
      selectActiveNode(nodeId)
    } else {
      void refreshNode(nodeId)
    }
  } else if (nodeStates[nodeId]) {
    delete nodeStates[nodeId]
    nodeOrder.value = nodeOrder.value.filter((id) => id !== nodeId)
    if (activeNodeId.value === nodeId) {
      activeNodeId.value = nodeOrder.value[0] || ''
      if (activeNodeId.value) {
        selectActiveNode(activeNodeId.value)
      }
    }
  }
}

export const orderedNodes = computed<NodeRuntimeState[]>(() =>
  nodeOrder.value
    .map((id) => nodeStates[id])
    .filter((st): st is NodeRuntimeState => Boolean(st)),
)

export const activeNode = computed<NodeRuntimeState>(() => {
  return (
    nodeStates[activeNodeId.value] ||
    orderedNodes.value[0] ||
    createRuntime({
      id: 'current-origin',
      label: '当前节点',
      baseUrl: '',
      token: '',
      builtin: true,
    })
  )
})

export function getClientForNode(nodeId: string): NodeApiClient {
  const st = nodeStates[nodeId] || activeNode.value
  return new NodeApiClient(st.profile)
}

export interface AggregatedRole extends RoleInfo {
  nodeId: string
  nodeLabel: string
}

export const aggregatedRoles = computed<AggregatedRole[]>(() => {
  const list: AggregatedRole[] = []
  for (const st of orderedNodes.value) {
    const label = st.health?.node_name || st.profile.label
    for (const r of st.roles) {
      list.push({
        ...r,
        nodeId: st.profile.id,
        nodeLabel: label,
      })
    }
  }
  return list
})

export interface AggregatedIngotAlert extends IngotRecord {
  nodeId: string
  nodeLabel: string
}

export const aggregatedIngotStatus = computed(() => {
  let alertCount = 0
  let totalDeltaToday = 0
  const alerts: AggregatedIngotAlert[] = []
  const recentRecords: AggregatedIngotAlert[] = []

  for (const st of orderedNodes.value) {
    const label = st.health?.node_name || st.profile.label
    if (st.ingotAudit) {
      alertCount += st.ingotAudit.alert_count
      for (const delta of Object.values(st.ingotAudit.today_delta || {})) {
        totalDeltaToday += delta
      }
      for (const rec of st.ingotAudit.records || []) {
        const enriched = { ...rec, nodeId: st.profile.id, nodeLabel: label }
        recentRecords.push(enriched)
        if (rec.alert || rec.delta < 0) {
          alerts.push(enriched)
        }
      }
    } else if (st.health?.ingot_alert_count) {
      alertCount += st.health.ingot_alert_count
    }
  }

  recentRecords.sort((a, b) => b.time.localeCompare(a.time))
  alerts.sort((a, b) => b.time.localeCompare(a.time))

  return {
    alertCount,
    totalDeltaToday,
    alerts,
    recentRecords: recentRecords.slice(0, 40),
  }
})

function stopPolling() {
  if (pollTimer !== null) {
    window.clearTimeout(pollTimer)
    pollTimer = null
  }
}

function clearIdleTimer() {
  if (idleTimer !== null) {
    window.clearTimeout(idleTimer)
    idleTimer = null
  }
}

function clearLogFlushTimer() {
  if (logFlushTimer !== null) {
    window.clearTimeout(logFlushTimer)
    logFlushTimer = null
  }
  pendingLogBatch = []
}

function clearScheduledNodeRefreshes() {
  for (const timer of nodeRefreshTimers.values()) {
    window.clearTimeout(timer)
  }
  nodeRefreshTimers.clear()
  nodeRefreshPendingAudit.clear()
}

function disconnectActiveNodeSse() {
  if (closeActiveSse) {
    closeActiveSse()
    closeActiveSse = null
  }
  if (sseReconnectTimer !== null) {
    window.clearTimeout(sseReconnectTimer)
    sseReconnectTimer = null
  }
  for (const st of orderedNodes.value) {
    st.sseConnected = false
  }
}

function syncBodyPowerClasses() {
  if (typeof document !== 'undefined' && document.body) {
    document.body.classList.toggle('app-inactive', !appForeground.value)
    document.body.classList.toggle('app-eco', powerTier.value === 'eco')
  }
}

function armIdleTimer() {
  clearIdleTimer()
  if (!appForeground.value) return
  idleTimer = window.setTimeout(() => {
    idleTimer = null
    if (!appForeground.value) return
    const prevTier = powerTier.value
    appIdle.value = true
    if (powerTier.value !== prevTier) {
      syncBodyPowerClasses()
      restartPolling()
    }
  }, FOREGROUND_IDLE_MS)
}

function onUserActivity() {
  const now = Date.now()
  if (!appIdle.value && now - lastUserActivityAt < 10_000) {
    return
  }
  lastUserActivityAt = now
  const prevTier = powerTier.value
  appIdle.value = false
  armIdleTimer()
  if (powerTier.value !== prevTier) {
    syncBodyPowerClasses()
    restartPolling()
    if (appForeground.value && Date.now() - lastForegroundSyncAt > 15_000) {
      void refreshAllNodes()
    }
  }
}

function applyFocusState() {
  const nextFocused = windowFocused && hostFocused
  if (nextFocused === appFocused.value) return
  const prevTier = powerTier.value
  appFocused.value = nextFocused
  if (nextFocused) {
    lastUserActivityAt = Date.now()
    appIdle.value = false
    armIdleTimer()
  }
  if (powerTier.value !== prevTier) {
    syncBodyPowerClasses()
    restartPolling()
    if (nextFocused && appForeground.value && Date.now() - lastForegroundSyncAt > 15_000) {
      void refreshAllNodes()
    }
  }
}

function applyForegroundState() {
  const next = docVisible && hostVisible
  if (next === appForeground.value) {
    syncBodyPowerClasses()
    return
  }
  appForeground.value = next
  syncBodyPowerClasses()

  if (!next) {
    stopPolling()
    clearIdleTimer()
    clearLogFlushTimer()
    clearScheduledNodeRefreshes()
    disconnectActiveNodeSse()
    return
  }

  lastUserActivityAt = Date.now()
  appIdle.value = false
  armIdleTimer()
  restartPolling()
  connectActiveNodeSse()
  if (Date.now() - lastForegroundSyncAt > 5000) {
    void refreshAllNodes()
    if (activeTab === 'logs' && !logsPaused.value) {
      void loadInitialLogs(activeNodeId.value)
    }
  }
}

function onDocumentVisibilityChange() {
  docVisible = typeof document === 'undefined' ? true : !document.hidden
  applyForegroundState()
}

function onPageHide() {
  docVisible = false
  applyForegroundState()
}

function onPageShow() {
  docVisible = typeof document === 'undefined' ? true : !document.hidden
  applyForegroundState()
}

function onWindowFocus() {
  windowFocused = true
  applyFocusState()
}

function onWindowBlur() {
  windowFocused = false
  applyFocusState()
}

function onHostVisibilityChange(ev: Event) {
  const detail = (ev as CustomEvent<{ visible?: boolean }>).detail
  if (typeof detail?.visible === 'boolean') {
    hostVisible = detail.visible
    applyForegroundState()
  }
}

function onHostFocusChange(ev: Event) {
  const detail = (ev as CustomEvent<{ focused?: boolean }>).detail
  if (typeof detail?.focused === 'boolean') {
    hostFocused = detail.focused
    applyFocusState()
  }
}

function onHostPowerChange(ev: Event) {
  const detail = (ev as CustomEvent<{ lowPower?: boolean }>).detail
  if (typeof detail?.lowPower === 'boolean' && detail.lowPower !== systemLowPower.value) {
    systemLowPower.value = detail.lowPower
    syncBodyPowerClasses()
    restartPolling()
    connectActiveNodeSse()
  }
}

function bindVisibilityListeners() {
  if (visibilityListenersBound || typeof window === 'undefined') return
  visibilityListenersBound = true
  docVisible = typeof document === 'undefined' ? true : !document.hidden
  windowFocused = typeof document === 'undefined' ? true : document.hasFocus()
  appForeground.value = docVisible && hostVisible
  appFocused.value = windowFocused && hostFocused
  syncBodyPowerClasses()
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onDocumentVisibilityChange)
  }
  window.addEventListener('pagehide', onPageHide)
  window.addEventListener('pageshow', onPageShow)
  window.addEventListener('focus', onWindowFocus)
  window.addEventListener('blur', onWindowBlur)
  window.addEventListener('sxd-host-visibility', onHostVisibilityChange)
  window.addEventListener('sxd-host-focus', onHostFocusChange)
  window.addEventListener('sxd-host-power', onHostPowerChange)
  window.addEventListener('pointerdown', onUserActivity, { passive: true })
  window.addEventListener('keydown', onUserActivity, { passive: true })
  window.addEventListener('touchstart', onUserActivity, { passive: true })
  window.addEventListener('wheel', onUserActivity, { passive: true })
  armIdleTimer()
}

function unbindVisibilityListeners() {
  if (!visibilityListenersBound || typeof window === 'undefined') return
  visibilityListenersBound = false
  clearIdleTimer()
  if (typeof document !== 'undefined') {
    document.removeEventListener('visibilitychange', onDocumentVisibilityChange)
  }
  window.removeEventListener('pagehide', onPageHide)
  window.removeEventListener('pageshow', onPageShow)
  window.removeEventListener('focus', onWindowFocus)
  window.removeEventListener('blur', onWindowBlur)
  window.removeEventListener('sxd-host-visibility', onHostVisibilityChange)
  window.removeEventListener('sxd-host-focus', onHostFocusChange)
  window.removeEventListener('sxd-host-power', onHostPowerChange)
  window.removeEventListener('pointerdown', onUserActivity)
  window.removeEventListener('keydown', onUserActivity)
  window.removeEventListener('touchstart', onUserActivity)
  window.removeEventListener('wheel', onUserActivity)
}

export function setActiveConsoleTab(tab: NavTab) {
  const prev = activeTab
  activeTab = tab
  const wantLogs = tab === 'logs'
  const hadLogs = prev === 'logs'

  if (wantLogs !== hadLogs && appForeground.value) {
    if (prefs.sseEnabled) {
      connectActiveNodeSse()
    }
    if (wantLogs && !logsPaused.value) {
      void loadInitialLogs(activeNodeId.value)
    }
  }

  if (tab === 'dashboard' && prev !== 'dashboard' && appForeground.value) {
    const now = Date.now()
    const targetId = activeNodeId.value
    if (targetId && nodeStates[targetId] && now - (lastAuditFetchAt.get(targetId) || 0) > 90_000) {
      void refreshNode(targetId, { includeAudit: true })
    }
  }
}

export function initNodeStore() {
  bindVisibilityListeners()
  const profiles = loadNodes()
  nodeOrder.value = []
  for (const p of profiles) {
    nodeStates[p.id] = createRuntime(p)
    nodeOrder.value.push(p.id)
  }
  if (!nodeStates[activeNodeId.value] && nodeOrder.value.length > 0) {
    activeNodeId.value = nodeOrder.value[0]
  }
  bindDesktopNodeHooks({
    onDetected: handleEmbeddedHostDetected,
    onLocalEngineSync: (st) => syncLocalEngineNode(DESKTOP_LOCAL_NODE_ID, '本机引擎', st),
  })
  bindAndroidNodeHooks({
    onDetected: handleEmbeddedHostDetected,
    onLocalEngineSync: (st) => syncLocalEngineNode(ANDROID_LOCAL_NODE_ID, '手机本机引擎', st),
  })

  const isAndroid = initAndroidHost()
  if (isAndroid) {
    if (appForeground.value) {
      void refreshAllNodes()
      connectActiveNodeSse()
    }
  } else {
    void initDesktopHost().then(() => {
      if (appForeground.value) {
        void refreshAllNodes()
        connectActiveNodeSse()
      }
    })
  }
  restartPolling()
}

export function selectActiveNode(nodeId: string) {
  if (!nodeStates[nodeId]) return
  activeNodeId.value = nodeId
  localStorage.setItem(ACTIVE_NODE_KEY, nodeId)
  liveLogs.value = []
  void refreshNode(nodeId, { includeAudit: activeTab === 'dashboard' })
  if (activeTab === 'logs') {
    void loadInitialLogs(nodeId)
  }
  connectActiveNodeSse()
}

export function addOrUpdateNode(input: {
  id?: string
  label: string
  baseUrl: string
  token: string
}): string {
  const cleanUrl = normalizeBaseUrl(input.baseUrl)
  const id = input.id || `node-${Date.now().toString(36)}`
  const existing = nodeStates[id]
  const profile: NodeProfile = {
    id,
    label: input.label.trim() || (cleanUrl || '当前节点'),
    baseUrl: cleanUrl,
    token: input.token.trim(),
    builtin: existing?.profile.builtin ?? false,
  }
  if (existing) {
    existing.profile = profile
  } else {
    nodeStates[id] = createRuntime(profile)
    nodeOrder.value.push(id)
  }
  persistProfiles()
  void refreshNode(id)
  if (id === activeNodeId.value) {
    connectActiveNodeSse()
  }
  return id
}

/**
 * 通过二维码或链接批量导入远程节点：按归一化 baseUrl 自动去重（已存在则更新备注与 Token，不存在则新增）。
 */
export function importNodesFromQr(
  items: Array<{ label: string; baseUrl: string; token: string }>,
): { added: number; updated: number; ids: string[] } {
  let added = 0
  let updated = 0
  const ids: string[] = []

  for (let i = 0; i < items.length; i++) {
    const it = items[i]
    const cleanUrl = normalizeBaseUrl(it.baseUrl)
    if (!cleanUrl) continue

    const matchId = nodeOrder.value.find((nid) => {
      const st = nodeStates[nid]
      if (!st || isEphemeralLocalNode(nid)) return false
      return normalizeBaseUrl(st.profile.baseUrl) === cleanUrl
    })

    if (matchId) {
      addOrUpdateNode({
        id: matchId,
        label: it.label || nodeStates[matchId].profile.label,
        baseUrl: cleanUrl,
        token: it.token || nodeStates[matchId].profile.token,
      })
      updated++
      ids.push(matchId)
    } else {
      const id = addOrUpdateNode({
        id: `node-${Date.now().toString(36)}-${i}`,
        label: it.label,
        baseUrl: cleanUrl,
        token: it.token,
      })
      added++
      ids.push(id)
    }
  }

  // 若当前没有活跃节点或当前节点尚未在线，则自动切换到首个导入节点
  const cur = nodeStates[activeNodeId.value]
  if (ids.length > 0 && (!cur || cur.status !== 'online')) {
    selectActiveNode(ids[0])
  }

  return { added, updated, ids }
}

export function setNodeToken(nodeId: string, token: string) {
  const st = nodeStates[nodeId]
  if (!st) return
  st.profile.token = token.trim()
  persistProfiles()
  void refreshNode(nodeId)
  if (nodeId === activeNodeId.value) {
    connectActiveNodeSse()
  }
}

export function removeNode(nodeId: string) {
  const st = nodeStates[nodeId]
  if (!st || st.profile.builtin) return
  delete nodeStates[nodeId]
  nodeOrder.value = nodeOrder.value.filter((id) => id !== nodeId)
  persistProfiles()
  if (activeNodeId.value === nodeId) {
    selectActiveNode(nodeOrder.value[0] || 'current-origin')
  }
}

function bucketDurationSec(sec: number | undefined): number {
  if (!sec || sec < 0) return -1
  if (sec < 60) return Math.floor(sec / 15)
  return 100 + Math.floor(sec / 60)
}

function computeHealthSignature(h: HealthResponse): string {
  return `${h.status}|${h.version}|${h.node_name}|${h.roles_total}|${h.roles_online}|${h.roles_paused ?? 0}|${h.ingot_alert_count}|${h.auth_required}|${Math.floor((h.uptime_sec || 0) / 60)}`
}

function computeRolesSignature(roles: RoleInfo[]): string {
  return roles
    .map((r) => {
      const a = r.assets
      const h = r.health
      const rh = r.routine_health
        ? r.routine_health
            .map((x) => `${x.routine_id}:${x.silent_drops}:${x.quarantined_until || ''}`)
            .join(',')
        : ''
      return [
        r.role_id,
        r.character_name || r.role_name,
        r.state,
        a
          ? `${a.level}:${a.vip}:${a.ingots}:${a.ingot_delta_today}:${a.coins}:${a.stamina}:${a.max_stamina}:${a.extra_stamina ?? 0}:${a.health ?? 0}:${a.max_health ?? 0}:${a.experience}:${a.town_name || a.town_map_id || a.town_id}:${a.bag_capacity ?? 0}`
          : '-',
        h
          ? `${h.conn_generation}:${bucketDurationSec(h.conn_age_sec)}:${bucketDurationSec(h.last_rx_age_sec)}:${h.passive_disconnects}:${h.quarantined_routines}:${h.last_disconnect_reason || ''}`
          : '-',
        rh,
      ].join('#')
    })
    .join('|')
}

function computeAuditSignature(audit: IngotAuditSummary): string {
  const firstRec = audit.records?.[0]
  return `${audit.alert_count}|${audit.today_date}|${JSON.stringify(audit.today_delta || {})}|${audit.records?.length || 0}|${firstRec ? `${firstRec.time}:${firstRec.delta}:${firstRec.after}` : ''}`
}

export async function refreshNode(
  nodeId: string,
  opts?: { includeAudit?: boolean },
): Promise<void> {
  const st = nodeStates[nodeId]
  if (!st) return
  const client = new NodeApiClient(st.profile)

  const now = Date.now()
  const lastAudit = lastAuditFetchAt.get(nodeId) || 0
  const wantAuditUpfront =
    Boolean(opts?.includeAudit) ||
    !st.ingotAudit ||
    (activeTab === 'dashboard' && now - lastAudit > 90_000)

  try {
    let health: HealthResponse
    let roles: RoleInfo[]
    let latencyMs: number
    let ingotAudit: IngotAuditSummary | undefined

    if (!snapshotUnsupportedNodes.has(nodeId)) {
      try {
        const snap = await client.getSnapshot(wantAuditUpfront)
        health = snap.data.health
        roles = snap.data.roles || []
        latencyMs = snap.latencyMs
        ingotAudit = snap.data.ingot_audit
      } catch (snapErr) {
        if (snapErr instanceof ApiError && snapErr.status === 404) {
          snapshotUnsupportedNodes.add(nodeId)
          const [hRes, rRes] = await Promise.all([client.getHealth(), client.getRoles()])
          health = hRes.data
          latencyMs = hRes.latencyMs
          roles = rRes
        } else {
          throw snapErr
        }
      }
    } else {
      const [hRes, rRes] = await Promise.all([client.getHealth(), client.getRoles()])
      health = hRes.data
      latencyMs = hRes.latencyMs
      roles = rRes
    }

    const prevAlertCount = st.ingotAudit?.alert_count ?? -1
    const alertCountChanged = health.ingot_alert_count !== prevAlertCount
    if (!ingotAudit && (wantAuditUpfront || alertCountChanged)) {
      ingotAudit = await client.getIngotAudit()
    }

    // 仅在界面可见字段实际变化时替换浅层引用，避免每轮静默轮询触发无效 DOM 重排与 GPU 合成
    const hSig = computeHealthSignature(health)
    if (!st.health || lastHealthSignature.get(nodeId) !== hSig) {
      lastHealthSignature.set(nodeId, hSig)
      st.health = markRaw(health)
    }

    const rSig = computeRolesSignature(roles)
    if (lastRolesSignature.get(nodeId) !== rSig) {
      lastRolesSignature.set(nodeId, rSig)
      st.roles = markRaw(roles)
    }

    if (ingotAudit) {
      const aSig = computeAuditSignature(ingotAudit)
      if (!st.ingotAudit || lastAuditSignature.get(nodeId) !== aSig) {
        lastAuditSignature.set(nodeId, aSig)
        st.ingotAudit = markRaw(ingotAudit)
      }
      lastAuditFetchAt.set(nodeId, Date.now())
    }

    // 仅延迟变动明显（>= 15ms）或首次在线时更新 latencyMs，减少无意义的数字跳动重绘
    if (st.latencyMs === null || Math.abs(st.latencyMs - latencyMs) >= 15) {
      st.latencyMs = latencyMs
    }
    if (st.status !== 'online') st.status = 'online'
    if (st.lastError !== '') st.lastError = ''
    st.lastSyncAt = Date.now()
    if (st.profile.builtin && health.node_name && st.profile.label === '当前节点') {
      st.profile.label = health.node_name
    }
  } catch (err) {
    st.latencyMs = null
    if (err instanceof ApiError && err.status === 401) {
      st.status = 'unauthorized'
      st.lastError = '需要 Bearer 访问令牌 (401)'
    } else {
      st.status = 'offline'
      st.lastError = err instanceof Error ? err.message : '节点不可达'
    }
  }
}

export async function refreshAllNodes(opts?: { manual?: boolean }): Promise<void> {
  const showSpinner = Boolean(opts?.manual)
  if (showSpinner) {
    isSyncingAll.value = true
  }
  lastForegroundSyncAt = Date.now()
  try {
    await Promise.all(
      nodeOrder.value.map((id) => refreshNode(id, { includeAudit: showSpinner })),
    )
  } finally {
    if (showSpinner) {
      isSyncingAll.value = false
    }
  }
}

function tagLogEntries(entries: LogEntry[]): LogEntry[] {
  return entries.map((e) => markRaw({ ...e, _seq: nextLogSeq++ }))
}

function flushPendingLogs() {
  logFlushTimer = null
  if (pendingLogBatch.length === 0) return
  const batch = pendingLogBatch
  pendingLogBatch = []
  const merged = liveLogs.value.concat(batch)
  liveLogs.value = merged.length > 1000 ? merged.slice(merged.length - 1000) : merged
}

export async function loadInitialLogs(nodeId = activeNodeId.value): Promise<void> {
  const st = nodeStates[nodeId]
  if (!st || st.status === 'unauthorized') return
  if (loadingLogsNodeId === nodeId) return
  loadingLogsNodeId = nodeId
  try {
    const entries = await getClientForNode(nodeId).getLogs({ limit: 350 })
    if (nodeId === activeNodeId.value) {
      clearLogFlushTimer()
      liveLogs.value = tagLogEntries(entries)
    }
  } catch {
    // ignore transient error
  } finally {
    if (loadingLogsNodeId === nodeId) {
      loadingLogsNodeId = null
    }
  }
}

function scheduleNextPoll() {
  stopPolling()
  const sec = effectivePollIntervalSec.value
  if (sec <= 0 || !appForeground.value) return
  pollTimer = window.setTimeout(async () => {
    pollTimer = null
    if (!appForeground.value) return
    await refreshAllNodes()
    scheduleNextPoll()
  }, sec * 1000)
}

function restartPolling() {
  scheduleNextPoll()
}

function scheduleNodeRefresh(nodeId: string, includeAudit = false) {
  if (!appForeground.value) return
  if (includeAudit) {
    nodeRefreshPendingAudit.set(nodeId, true)
  }
  if (nodeRefreshTimers.has(nodeId)) return
  const timer = window.setTimeout(() => {
    nodeRefreshTimers.delete(nodeId)
    const wantAudit = Boolean(nodeRefreshPendingAudit.get(nodeId))
    nodeRefreshPendingAudit.delete(nodeId)
    if (!appForeground.value) return
    void refreshNode(nodeId, { includeAudit: wantAudit })
  }, 1500)
  nodeRefreshTimers.set(nodeId, timer)
}

export function connectActiveNodeSse() {
  disconnectActiveNodeSse()

  if (!appForeground.value) {
    return
  }

  // 极致省电模式 / 系统低电量模式下，仅在主动查看「实时日志」页签时建立长连接 SSE，避免常驻无线电唤醒
  if (powerTier.value === 'eco' && activeTab !== 'logs') {
    return
  }

  const targetId = activeNodeId.value
  const st = nodeStates[targetId]
  if (!st || !prefs.sseEnabled || st.status === 'unauthorized') {
    return
  }

  const client = new NodeApiClient(st.profile)
  closeActiveSse = client.openEventStream({
    includeLogs: activeTab === 'logs',
    onOpen: () => {
      if (nodeStates[targetId]) {
        nodeStates[targetId].sseConnected = true
      }
    },
    onError: () => {
      if (nodeStates[targetId]) {
        nodeStates[targetId].sseConnected = false
      }
    },
    onEvent: (ev: ServerEvent) => {
      if (targetId !== activeNodeId.value) return
      handleActiveNodeEvent(targetId, ev)
    },
  })
}

function handleActiveNodeEvent(nodeId: string, ev: ServerEvent) {
  if (ev.type === 'log' && ev.data) {
    if (!logsPaused.value) {
      const entry = markRaw({ ...(ev.data as LogEntry), _seq: nextLogSeq++ })
      pendingLogBatch.push(entry)
      if (logFlushTimer === null) {
        logFlushTimer = window.setTimeout(flushPendingLogs, LOG_BATCH_FLUSH_MS)
      }
    }
    return
  }

  if (ev.type === 'ingot_alert' && ev.data) {
    const rec = ev.data as IngotRecord
    pushToast(
      `0 元宝红线告警：${rec.role_id} 元宝变动 ${rec.delta}（${rec.before} → ${rec.after}）`,
      'danger',
      8000,
    )
    void refreshNode(nodeId, { includeAudit: true })
    return
  }

  if (ev.type === 'ingot_change') {
    scheduleNodeRefresh(nodeId, true)
    return
  }

  if (
    ev.type === 'routine_update' ||
    ev.type === 'routine_triggered' ||
    ev.type === 'role_paused' ||
    ev.type === 'role_resumed' ||
    ev.type === 'config_saved'
  ) {
    routineEventSeq.value++
    scheduleNodeRefresh(nodeId, false)
    return
  }

  if (
    ev.type === 'role_reconnect' ||
    ev.type === 'cookie_updated' ||
    ev.type === 'bag_updated' ||
    ev.type === 'role_refreshed'
  ) {
    scheduleNodeRefresh(nodeId, false)
  }
}

export function disposeNodeStore() {
  unbindVisibilityListeners()
  stopPolling()
  clearLogFlushTimer()
  clearScheduledNodeRefreshes()
  disconnectActiveNodeSse()
}
