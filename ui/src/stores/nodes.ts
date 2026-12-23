import { computed, reactive, ref } from 'vue'
import { ApiError, NodeApiClient, normalizeBaseUrl } from '@/lib/api'
import { pushToast } from '@/stores/toast'
import { bindDesktopNodeHooks, initDesktopHost } from '@/stores/desktop'
import { bindAndroidNodeHooks, initAndroidHost } from '@/stores/android'
import type {
  IngotRecord,
  LocalEngineStatus,
  LogEntry,
  NavTab,
  NodeProfile,
  NodeRuntimeState,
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
}

function loadPrefs(): ConsolePrefs {
  try {
    const raw = localStorage.getItem(PREFS_STORAGE_KEY)
    if (raw) {
      const p = JSON.parse(raw) as Partial<ConsolePrefs>
      return {
        sseEnabled: p.sseEnabled !== false,
        pollIntervalSec:
          typeof p.pollIntervalSec === 'number' && p.pollIntervalSec >= 5
            ? p.pollIntervalSec
            : 30,
      }
    }
  } catch {
    // fallback
  }
  return { sseEnabled: true, pollIntervalSec: 30 }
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
export const liveLogs = ref<LogEntry[]>([])
export const logsPaused = ref(false)
export const isSyncingAll = ref(false)
export const appForeground = ref(typeof document === 'undefined' ? true : !document.hidden)

let pollTimer: number | null = null
let closeActiveSse: (() => void) | null = null
let sseReconnectTimer: number | null = null
let activeTab: NavTab = 'dashboard'
let docVisible = typeof document === 'undefined' ? true : !document.hidden
let hostVisible = true
let visibilityListenersBound = false
let lastForegroundSyncAt = 0
let loadingLogsNodeId: string | null = null
const lastAuditFetchAt = new Map<string, number>()
const nodeRefreshTimers = new Map<string, number>()
const nodeRefreshPendingAudit = new Map<string, boolean>()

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
  localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(prefs))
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
    window.clearInterval(pollTimer)
    pollTimer = null
  }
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

function syncBodyInactiveClass(foreground: boolean) {
  if (typeof document !== 'undefined' && document.body) {
    document.body.classList.toggle('app-inactive', !foreground)
  }
}

function applyForegroundState() {
  const next = docVisible && hostVisible
  syncBodyInactiveClass(next)
  if (next === appForeground.value) return
  appForeground.value = next

  if (!next) {
    stopPolling()
    clearScheduledNodeRefreshes()
    disconnectActiveNodeSse()
    return
  }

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

function onHostVisibilityChange(ev: Event) {
  const detail = (ev as CustomEvent<{ visible?: boolean }>).detail
  if (typeof detail?.visible === 'boolean') {
    hostVisible = detail.visible
    applyForegroundState()
  }
}

function bindVisibilityListeners() {
  if (visibilityListenersBound || typeof window === 'undefined') return
  visibilityListenersBound = true
  docVisible = typeof document === 'undefined' ? true : !document.hidden
  appForeground.value = docVisible && hostVisible
  syncBodyInactiveClass(appForeground.value)
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onDocumentVisibilityChange)
  }
  window.addEventListener('pagehide', onPageHide)
  window.addEventListener('pageshow', onPageShow)
  window.addEventListener('sxd-host-visibility', onHostVisibilityChange)
}

function unbindVisibilityListeners() {
  if (!visibilityListenersBound || typeof window === 'undefined') return
  visibilityListenersBound = false
  if (typeof document !== 'undefined') {
    document.removeEventListener('visibilitychange', onDocumentVisibilityChange)
  }
  window.removeEventListener('pagehide', onPageHide)
  window.removeEventListener('pageshow', onPageShow)
  window.removeEventListener('sxd-host-visibility', onHostVisibilityChange)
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

export async function refreshNode(
  nodeId: string,
  opts?: { includeAudit?: boolean },
): Promise<void> {
  const st = nodeStates[nodeId]
  if (!st) return
  const client = new NodeApiClient(st.profile)

  try {
    const [{ data: health, latencyMs }, roles] = await Promise.all([
      client.getHealth(),
      client.getRoles(),
    ])
    st.health = health
    st.roles = roles
    st.latencyMs = latencyMs
    st.status = 'online'
    st.lastError = ''
    st.lastSyncAt = Date.now()
    if (st.profile.builtin && health.node_name && st.profile.label === '当前节点') {
      st.profile.label = health.node_name
    }

    // 仅在首次加载、0 元宝告警数变化、显式请求（如 ingot_alert/ingot_change），或总览页超过 90s 时拉取审计明细，减少 1/3 轮询请求
    const now = Date.now()
    const lastAudit = lastAuditFetchAt.get(nodeId) || 0
    const prevAlertCount = st.ingotAudit?.alert_count ?? -1
    const needAudit =
      Boolean(opts?.includeAudit) ||
      !st.ingotAudit ||
      health.ingot_alert_count !== prevAlertCount ||
      (activeTab === 'dashboard' && now - lastAudit > 90_000)

    if (needAudit) {
      st.ingotAudit = await client.getIngotAudit()
      lastAuditFetchAt.set(nodeId, Date.now())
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

export async function refreshAllNodes(): Promise<void> {
  isSyncingAll.value = true
  lastForegroundSyncAt = Date.now()
  try {
    await Promise.all(nodeOrder.value.map((id) => refreshNode(id)))
  } finally {
    isSyncingAll.value = false
  }
}

export async function loadInitialLogs(nodeId = activeNodeId.value): Promise<void> {
  const st = nodeStates[nodeId]
  if (!st || st.status === 'unauthorized') return
  if (loadingLogsNodeId === nodeId) return
  loadingLogsNodeId = nodeId
  try {
    const entries = await getClientForNode(nodeId).getLogs({ limit: 350 })
    if (nodeId === activeNodeId.value) {
      liveLogs.value = entries
    }
  } catch {
    // ignore transient error
  } finally {
    if (loadingLogsNodeId === nodeId) {
      loadingLogsNodeId = null
    }
  }
}

function restartPolling() {
  stopPolling()
  if (!appForeground.value) return
  pollTimer = window.setInterval(() => {
    if (!appForeground.value) return
    void refreshAllNodes()
  }, prefs.pollIntervalSec * 1000)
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
      const entry = ev.data as LogEntry
      liveLogs.value.push(entry)
      if (liveLogs.value.length > 1000) {
        liveLogs.value.splice(0, liveLogs.value.length - 1000)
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
    ev.type === 'role_reconnect' ||
    ev.type === 'role_paused' ||
    ev.type === 'role_resumed' ||
    ev.type === 'cookie_updated' ||
    ev.type === 'routine_update' ||
    ev.type === 'bag_updated' ||
    ev.type === 'role_refreshed'
  ) {
    scheduleNodeRefresh(nodeId, false)
  }
}

export function disposeNodeStore() {
  unbindVisibilityListeners()
  stopPolling()
  clearScheduledNodeRefreshes()
  disconnectActiveNodeSse()
}
