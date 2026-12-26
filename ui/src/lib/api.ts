import type {
  AnniversaryActionResult,
  AnniversarySignInSnapshot,
  BagActionResult,
  BagBatchOpenResult,
  JewelMakeRequest,
  JewelMakeResult,
  RoleJewelSnapshot,
  HealthResponse,
  IngotAuditSummary,
  LogEntry,
  NodeProfile,
  NodeSnapshotResponse,
  RoleBagSnapshot,
  RoleDetailHistoryRecord,
  RoleCultivationSnapshot,
  RoleDetailSnapshot,
  RoleTeamSystemsSnapshot,
  RoleInfo,
  RoleResourcesSnapshot,
  RoutineStatus,
  RoutineStrategyCatalog,
  SanitizedConfig,
  ServerEvent,
  ShopItemInfo,
  ThreeWorldActionResult,
  ThreeWorldElementKey,
  ThreeWorldSaveRequest,
  ThreeWorldSnapshot,
  DevilExpeditionSnapshot,
  XindongCaptchaChallenge,
  XindongQQQRChallenge,
  XindongQQQRPollResponse,
} from '@/types/api'

export class ApiError extends Error {
  readonly status: number
  readonly payload?: unknown
  constructor(status: number, message: string, payload?: unknown) {
    super(message)
    this.status = status
    this.payload = payload
  }
}

export function normalizeBaseUrl(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  return trimmed.replace(/\/+$/, '')
}

export function buildNodeUrl(baseUrl: string, path: string): string {
  const base = normalizeBaseUrl(baseUrl)
  if (!base) {
    return path.startsWith('/') ? path : `/${path}`
  }
  return `${base}${path.startsWith('/') ? path : `/${path}`}`
}

export class NodeApiClient {
  private readonly baseUrl: string
  private readonly token: string

  constructor(node: Pick<NodeProfile, 'baseUrl' | 'token'>) {
    this.baseUrl = normalizeBaseUrl(node.baseUrl)
    this.token = node.token.trim()
  }

  private async request<T>(
    path: string,
    init: RequestInit = {},
    timeoutMs = 10000,
  ): Promise<T> {
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), timeoutMs)
    const headers = new Headers(init.headers)
    if (this.token) {
      headers.set('Authorization', `Bearer ${this.token}`)
    }
    if (init.body && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json')
    }

    try {
      const resp = await fetch(buildNodeUrl(this.baseUrl, path), {
        ...init,
        headers,
        signal: controller.signal,
      })
      const text = await resp.text()
      let data: unknown = null
      if (text) {
        try {
          data = JSON.parse(text)
        } catch {
          data = text
        }
      }
      if (!resp.ok) {
        const msg =
          typeof data === 'object' && data !== null && 'error' in data
            ? String((data as { error: unknown }).error)
            : `HTTP ${resp.status}`
        throw new ApiError(resp.status, msg, data)
      }
      return data as T
    } catch (err) {
      if (err instanceof ApiError) throw err
      if (err instanceof DOMException && err.name === 'AbortError') {
        throw new ApiError(0, '请求超时，请检查节点网络连通性')
      }
      throw new ApiError(0, err instanceof Error ? err.message : '网络连接失败')
    } finally {
      window.clearTimeout(timer)
    }
  }

  async getHealth(): Promise<{ data: HealthResponse; latencyMs: number }> {
    const t0 = performance.now()
    const data = await this.request<HealthResponse>('/api/v1/health', {}, 6000)
    return { data, latencyMs: Math.max(1, Math.round(performance.now() - t0)) }
  }

  async getSnapshot(
    includeAudit = false,
  ): Promise<{ data: NodeSnapshotResponse; latencyMs: number }> {
    const t0 = performance.now()
    const qs = includeAudit ? '?include_audit=1' : ''
    const data = await this.request<NodeSnapshotResponse>(`/api/v1/snapshot${qs}`, {}, 6000)
    return { data, latencyMs: Math.max(1, Math.round(performance.now() - t0)) }
  }

  getRoles(): Promise<RoleInfo[]> {
    return this.request<RoleInfo[]>('/api/v1/roles')
  }

  reconnectRole(roleID: string): Promise<{ status: string; role_id: string }> {
    return this.request(`/api/v1/roles/${encodeURIComponent(roleID)}/reconnect`, {
      method: 'POST',
    })
  }

  pauseRole(roleID: string): Promise<{ status: string; role_id: string; state: string }> {
    return this.request(`/api/v1/roles/${encodeURIComponent(roleID)}/pause`, {
      method: 'POST',
    })
  }

  resumeRole(roleID: string): Promise<{ status: string; role_id: string; state: string }> {
    return this.request(`/api/v1/roles/${encodeURIComponent(roleID)}/resume`, {
      method: 'POST',
    })
  }

  pauseAllRoles(): Promise<{ status: string; count: number }> {
    return this.request('/api/v1/roles/pause-all', {
      method: 'POST',
    })
  }

  resumeAllRoles(): Promise<{ status: string; count: number }> {
    return this.request('/api/v1/roles/resume-all', {
      method: 'POST',
    })
  }

  refreshRoleAttributes(roleID: string): Promise<{ status: string; role_id: string }> {
    return this.request(
      `/api/v1/roles/${encodeURIComponent(roleID)}/refresh`,
      { method: 'POST' },
      12000,
    )
  }

  getRoleBag(roleID: string): Promise<RoleBagSnapshot> {
    return this.request<RoleBagSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/bag`,
      {},
      12000,
    )
  }

  getRoleDetail(
    roleID: string,
    playerRoleID?: number,
    forceRefresh = false,
  ): Promise<RoleDetailSnapshot> {
    const sp = new URLSearchParams()
    if (playerRoleID && playerRoleID > 0) {
      sp.set('player_role_id', String(playerRoleID))
    }
    if (forceRefresh) {
      sp.set('refresh', '1')
    }
    const qs = sp.toString() ? `?${sp.toString()}` : ''
    return this.request<RoleDetailSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/detail${qs}`,
      {},
      12000,
    )
  }

  getRoleDetailSnapshots(roleID: string): Promise<RoleDetailHistoryRecord[]> {
    return this.request<RoleDetailHistoryRecord[]>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/detail/snapshots`,
      {},
      10000,
    )
  }

  createRoleDetailSnapshot(
    roleID: string,
    payload: { label?: string; player_role_id?: number; refresh?: boolean } = {},
  ): Promise<RoleDetailHistoryRecord> {
    return this.request<RoleDetailHistoryRecord>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/detail/snapshots`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      15000,
    )
  }

  deleteRoleDetailSnapshot(
    roleID: string,
    snapshotID: string,
  ): Promise<{ status: string; id: string }> {
    return this.request<{ status: string; id: string }>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/detail/snapshots/${encodeURIComponent(snapshotID)}`,
      { method: 'DELETE' },
      10000,
    )
  }

  getRoleCultivation(
    roleID: string,
    playerRoleID?: number,
    forceRefresh = false,
  ): Promise<RoleCultivationSnapshot> {
    const sp = new URLSearchParams()
    if (playerRoleID && playerRoleID > 0) {
      sp.set('player_role_id', String(playerRoleID))
    }
    if (forceRefresh) {
      sp.set('refresh', '1')
    }
    const qs = sp.toString() ? `?${sp.toString()}` : ''
    return this.request<RoleCultivationSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/cultivation${qs}`,
      {},
      35000,
    )
  }

  getRoleTeamSystems(
    roleID: string,
    forceRefresh = false,
  ): Promise<RoleTeamSystemsSnapshot> {
    const qs = forceRefresh ? '?refresh=1' : ''
    return this.request<RoleTeamSystemsSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/team-systems${qs}`,
      {},
      35000,
    )
  }

  getRoleResources(roleID: string, forceRefresh = false): Promise<RoleResourcesSnapshot> {
    const qs = forceRefresh ? '?refresh=1' : ''
    return this.request<RoleResourcesSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/resources${qs}`,
      {},
      12000,
    )
  }

  getRoleAnniversarySignIn(roleID: string): Promise<AnniversarySignInSnapshot> {
    return this.request<AnniversarySignInSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/anniversary-signin`,
      {},
      15000,
    )
  }

  chooseRoleAnniversaryScrap(roleID: string, scrapItemID: number): Promise<AnniversaryActionResult> {
    return this.request<AnniversaryActionResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/anniversary-signin/choose-scrap`,
      {
        method: 'POST',
        body: JSON.stringify({ scrap_item_id: scrapItemID }),
      },
      15000,
    )
  }

  saveRoleAnniversaryAwards(
    roleID: string,
    awards: Record<string, number>,
    start: boolean,
  ): Promise<AnniversaryActionResult> {
    return this.request<AnniversaryActionResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/anniversary-signin/choose-awards`,
      {
        method: 'POST',
        body: JSON.stringify({ awards, start }),
      },
      20000,
    )
  }

  getRoleThreeWorld(
    roleID: string,
    preferElement: ThreeWorldElementKey = '',
  ): Promise<ThreeWorldSnapshot> {
    const qs = preferElement ? `?prefer_element=${encodeURIComponent(preferElement)}` : ''
    return this.request<ThreeWorldSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/three-world${qs}`,
      {},
      15000,
    )
  }

  setRoleThreeWorldAutoPractice(
    roleID: string,
    payload: ThreeWorldSaveRequest,
  ): Promise<ThreeWorldActionResult> {
    return this.request<ThreeWorldActionResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/three-world/auto-practice`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      20000,
    )
  }

  getRoleDevilExpedition(roleID: string): Promise<DevilExpeditionSnapshot> {
    return this.request<DevilExpeditionSnapshot>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/devil-expedition`,
      {},
      20000,
    )
  }

  useRoleGiftItem(
    roleID: string,
    payload: { grid_id: number; item_id: number; player_item_id?: number },
  ): Promise<BagActionResult> {
    return this.request<BagActionResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/bag/use`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      15000,
    )
  }

  batchOpenRoleGifts(roleID: string): Promise<BagBatchOpenResult> {
    return this.request<BagBatchOpenResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/bag/open-all-gifts`,
      {
        method: 'POST',
      },
      20000,
    )
  }

  getRoleJewel(roleID: string): Promise<RoleJewelSnapshot> {
    return this.request<RoleJewelSnapshot>(`/api/v1/roles/${encodeURIComponent(roleID)}/jewel`, {}, 15000)
  }

  makeRoleJewel(roleID: string, payload: JewelMakeRequest): Promise<JewelMakeResult> {
    return this.request<JewelMakeResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/jewel/make`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      30000,
    )
  }

  sellRoleBagItem(
    roleID: string,
    payload: { grid_id: number; item_id: number; player_item_id?: number },
  ): Promise<BagActionResult> {
    return this.request<BagActionResult>(
      `/api/v1/roles/${encodeURIComponent(roleID)}/bag/sell`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      15000,
    )
  }

  getRoutines(roleID = ''): Promise<RoutineStatus[]> {
    const qs = roleID ? `?role_id=${encodeURIComponent(roleID)}` : ''
    return this.request<RoutineStatus[]>(`/api/v1/routines${qs}`)
  }

  /**
   * 条件拉取玩法调度列表（支持 ETag / If-None-Match -> 304 Not Modified）。
   * 命中 304 时跳过 JSON 解析与响应体传输，显著降低前台 CPU/网络能耗。
   */
  async getRoutinesConditional(
    roleID = '',
    etag = '',
  ): Promise<{ notModified: boolean; etag: string; data?: RoutineStatus[] }> {
    const qs = roleID ? `?role_id=${encodeURIComponent(roleID)}` : ''
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 10000)
    const headers = new Headers()
    if (this.token) {
      headers.set('Authorization', `Bearer ${this.token}`)
    }
    if (etag) {
      headers.set('If-None-Match', etag)
    }

    try {
      const resp = await fetch(buildNodeUrl(this.baseUrl, `/api/v1/routines${qs}`), {
        headers,
        signal: controller.signal,
      })
      const nextEtag = resp.headers.get('ETag') || ''
      if (resp.status === 304) {
        return { notModified: true, etag: nextEtag || etag }
      }
      const text = await resp.text()
      let data: unknown = null
      if (text) {
        try {
          data = JSON.parse(text)
        } catch {
          data = text
        }
      }
      if (!resp.ok) {
        const msg =
          typeof data === 'object' && data !== null && 'error' in data
            ? String((data as { error: unknown }).error)
            : `HTTP ${resp.status}`
        throw new ApiError(resp.status, msg, data)
      }
      return {
        notModified: false,
        etag: nextEtag,
        data: Array.isArray(data) ? (data as RoutineStatus[]) : [],
      }
    } catch (err) {
      if (err instanceof ApiError) throw err
      if (err instanceof DOMException && err.name === 'AbortError') {
        throw new ApiError(0, '请求超时，请检查节点网络连通性')
      }
      throw new ApiError(0, err instanceof Error ? err.message : '网络连接失败')
    } finally {
      window.clearTimeout(timer)
    }
  }

  toggleRoutine(
    roleID: string,
    routineID: string,
    enabled: boolean,
    persist: boolean,
  ): Promise<{ status: string }> {
    const target = roleID ? encodeURIComponent(roleID) : '_all'
    return this.request(
      `/api/v1/roles/${target}/routines/${encodeURIComponent(routineID)}/toggle`,
      {
        method: 'POST',
        body: JSON.stringify({ enabled, persist }),
      },
    )
  }

  triggerRoutine(roleID: string, routineID: string): Promise<{ status: string }> {
    return this.request(
      `/api/v1/roles/${encodeURIComponent(roleID)}/routines/${encodeURIComponent(routineID)}/trigger`,
      {
        method: 'POST',
      },
    )
  }

  applyPreset(
    roleID: string,
    preset: 'recommended' | 'all' | 'none',
  ): Promise<{ status: string }> {
    const target = roleID ? encodeURIComponent(roleID) : '_all'
    return this.request(`/api/v1/roles/${target}/routines/preset`, {
      method: 'POST',
      body: JSON.stringify({ preset }),
    })
  }

  searchShopItems(query = ''): Promise<ShopItemInfo[]> {
    const qs = query.trim() ? `?q=${encodeURIComponent(query.trim())}` : ''
    return this.request<ShopItemInfo[]>(`/api/v1/dict/shop-items${qs}`)
  }

  getRoutineStrategyCatalog(): Promise<RoutineStrategyCatalog> {
    return this.request<RoutineStrategyCatalog>('/api/v1/dict/strategy-catalog')
  }

  getConfig(): Promise<SanitizedConfig> {
    return this.request<SanitizedConfig>('/api/v1/config')
  }

  validateConfig(yamlText: string): Promise<{ valid: boolean; error?: string }> {
    return this.request('/api/v1/config/validate', {
      method: 'POST',
      body: JSON.stringify({ yaml: yamlText }),
    })
  }

  saveConfig(yamlText: string): Promise<{ status: string }> {
    return this.request('/api/v1/config', {
      method: 'PUT',
      body: JSON.stringify({ yaml: yamlText }),
    })
  }

  updateAccountCookie(
    accountIndex: number,
    cookie: string,
  ): Promise<{ status: string; account_index: number }> {
    return this.request(`/api/v1/accounts/${accountIndex}/cookie`, {
      method: 'POST',
      body: JSON.stringify({ cookie }),
    })
  }

  startXindongCaptcha(): Promise<XindongCaptchaChallenge> {
    return this.request<XindongCaptchaChallenge>('/api/v1/auth/xindong/captcha', {
      method: 'POST',
    }, 15000)
  }

  completeXindongLogin(payload: {
    account_index: number
    session_id: string
    username: string
    password: string
    captcha: string
  }): Promise<{ status: string; account_index: number }> {
    return this.request('/api/v1/auth/xindong/login', {
      method: 'POST',
      body: JSON.stringify(payload),
    }, 20000)
  }

  startXindongQQQR(): Promise<XindongQQQRChallenge> {
    return this.request<XindongQQQRChallenge>(
      '/api/v1/auth/xindong/qq/start',
      { method: 'POST' },
      15000,
    )
  }

  pollXindongQQQR(payload: {
    account_index: number
    session_id: string
  }): Promise<XindongQQQRPollResponse> {
    return this.request<XindongQQQRPollResponse>(
      '/api/v1/auth/xindong/qq/poll',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      15000,
    )
  }

  getLogs(params: {
    role?: string
    level?: string
    q?: string
    limit?: number
  }): Promise<LogEntry[]> {
    const sp = new URLSearchParams()
    if (params.role) sp.set('role', params.role)
    if (params.level) sp.set('level', params.level)
    if (params.q) sp.set('q', params.q)
    if (params.limit) sp.set('limit', String(params.limit))
    const qs = sp.toString() ? `?${sp.toString()}` : ''
    return this.request<LogEntry[]>(`/api/v1/logs${qs}`)
  }

  getIngotAudit(): Promise<IngotAuditSummary> {
    return this.request<IngotAuditSummary>('/api/v1/audit/ingots')
  }

  openEventStream(handlers: {
    includeLogs?: boolean
    onOpen?: () => void
    onError?: () => void
    onEvent: (ev: ServerEvent) => void
  }): () => void {
    const sp = new URLSearchParams()
    if (this.token) sp.set('token', this.token)
    if (handlers.includeLogs === false) sp.set('logs', '0')
    const qs = sp.toString() ? `?${sp.toString()}` : ''
    const url = buildNodeUrl(this.baseUrl, `/api/v1/events${qs}`)
    const es = new EventSource(url)

    es.onopen = () => handlers.onOpen?.()
    es.onerror = () => handlers.onError?.()

    const types = [
      'hello',
      'log',
      'ingot_change',
      'ingot_alert',
      'routine_update',
      'routine_triggered',
      'role_reconnect',
      'role_paused',
      'role_resumed',
      'config_saved',
      'cookie_updated',
      'bag_updated',
      'role_refreshed',
    ]

    for (const evType of types) {
      es.addEventListener(evType, (raw) => {
        const msgEvent = raw as MessageEvent<string>
        try {
          const parsed = JSON.parse(msgEvent.data) as ServerEvent
          handlers.onEvent(parsed)
        } catch {
          // ignore malformed frames
        }
      })
    }

    return () => {
      es.close()
    }
  }
}
