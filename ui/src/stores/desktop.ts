import { ref } from 'vue'
import { pushToast } from '@/stores/toast'
import type { DesktopInfo, LocalEngineStatus } from '@/types/api'

export const desktopInfo = ref<DesktopInfo | null>(null)
export const desktopBusy = ref(false)

let onLocalEngineSync: ((st: LocalEngineStatus) => void) | null = null
let onDesktopDetected: (() => void) | null = null

export function bindDesktopNodeHooks(hooks: {
  onDetected: () => void
  onLocalEngineSync: (st: LocalEngineStatus) => void
}) {
  onDesktopDetected = hooks.onDetected
  onLocalEngineSync = hooks.onLocalEngineSync
}

export async function initDesktopHost(): Promise<void> {
  try {
    const resp = await fetch('/desktop/api/info', { method: 'GET' })
    if (!resp.ok) return
    const ct = resp.headers.get('content-type') || ''
    if (!ct.includes('application/json')) return
    const data = (await resp.json()) as DesktopInfo
    if (!data || typeof data.platform !== 'string') return
    desktopInfo.value = data
    onDesktopDetected?.()
    onLocalEngineSync?.(data.local_engine)
  } catch {
    // 非桌面壳环境（普通浏览器访问 dev/NAS），静默忽略
  }
}

export async function refreshDesktopInfo(): Promise<void> {
  if (!desktopInfo.value) return
  try {
    const resp = await fetch('/desktop/api/info')
    if (!resp.ok) return
    const data = (await resp.json()) as DesktopInfo
    desktopInfo.value = data
    onLocalEngineSync?.(data.local_engine)
  } catch {
    // ignore
  }
}

export async function startDesktopLocalEngine(): Promise<void> {
  desktopBusy.value = true
  try {
    const resp = await fetch('/desktop/api/local-engine/start', { method: 'POST' })
    const data = (await resp.json()) as LocalEngineStatus & { error?: string }
    if (!resp.ok) {
      throw new Error(data.error || `HTTP ${resp.status}`)
    }
    if (desktopInfo.value) {
      desktopInfo.value = { ...desktopInfo.value, local_engine: data }
    }
    onLocalEngineSync?.(data)
    pushToast(`本机辅助引擎已启动 (${data.addr})`, 'ok')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '启动本机引擎失败', 'danger')
  } finally {
    desktopBusy.value = false
  }
}

export async function stopDesktopLocalEngine(): Promise<void> {
  desktopBusy.value = true
  try {
    const resp = await fetch('/desktop/api/local-engine/stop', { method: 'POST' })
    const data = (await resp.json()) as LocalEngineStatus & { error?: string }
    if (!resp.ok) {
      throw new Error(data.error || `HTTP ${resp.status}`)
    }
    if (desktopInfo.value) {
      desktopInfo.value = { ...desktopInfo.value, local_engine: { running: false } }
    }
    onLocalEngineSync?.({ running: false })
    pushToast('本机辅助引擎已安全停止', 'info')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '停止本机引擎失败', 'danger')
  } finally {
    desktopBusy.value = false
  }
}

export async function setDesktopAutostart(enabled: boolean): Promise<void> {
  desktopBusy.value = true
  try {
    const resp = await fetch('/desktop/api/autostart', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled }),
    })
    const data = (await resp.json()) as { autostart_enabled?: boolean; error?: string }
    if (!resp.ok) {
      throw new Error(data.error || `HTTP ${resp.status}`)
    }
    if (desktopInfo.value) {
      desktopInfo.value = {
        ...desktopInfo.value,
        autostart_enabled: Boolean(data.autostart_enabled),
      }
    }
    pushToast(enabled ? '已开启系统登录自启' : '已关闭系统登录自启', 'ok')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '设置开机自启失败', 'danger')
  } finally {
    desktopBusy.value = false
  }
}

export async function openDesktopDataDir(): Promise<void> {
  try {
    const resp = await fetch('/desktop/api/open-data-dir', { method: 'POST' })
    if (!resp.ok) {
      throw new Error(`HTTP ${resp.status}`)
    }
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '打开本地目录失败', 'danger')
  }
}
