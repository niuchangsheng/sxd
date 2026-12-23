import { ref } from 'vue'
import { pushToast } from '@/stores/toast'
import type { AndroidInfo, LocalEngineStatus } from '@/types/api'

export const androidInfo = ref<AndroidInfo | null>(null)
export const androidBusy = ref(false)

let onAndroidDetected: (() => void) | null = null
let onAndroidLocalEngineSync: ((st: LocalEngineStatus) => void) | null = null
let listenerBound = false
let pendingAction: 'start' | 'stop' | null = null
let busyFallbackTimer: number | null = null

export function bindAndroidNodeHooks(hooks: {
  onDetected: () => void
  onLocalEngineSync: (st: LocalEngineStatus) => void
}) {
  onAndroidDetected = hooks.onDetected
  onAndroidLocalEngineSync = hooks.onLocalEngineSync
}

function clearBusyFallback() {
  if (busyFallbackTimer !== null) {
    window.clearTimeout(busyFallbackTimer)
    busyFallbackTimer = null
  }
}

function parseAndroidInfo(raw: unknown): AndroidInfo | null {
  try {
    const data = typeof raw === 'string' ? (JSON.parse(raw) as AndroidInfo) : (raw as AndroidInfo)
    if (!data || data.platform !== 'android' || !data.local_engine) return null
    return data
  } catch {
    return null
  }
}

function applyAndroidInfo(data: AndroidInfo, fromNativeEvent: boolean) {
  const prevRunning = androidInfo.value?.local_engine.running ?? false
  androidInfo.value = data
  onAndroidLocalEngineSync?.(data.local_engine)
  if (typeof data.power_save_mode === 'boolean' && typeof window !== 'undefined') {
    window.dispatchEvent(
      new CustomEvent('sxd-host-power', { detail: { lowPower: data.power_save_mode } }),
    )
  }

  if (!fromNativeEvent) return

  if (pendingAction === 'start') {
    if (data.local_engine.running) {
      pendingAction = null
      androidBusy.value = false
      clearBusyFallback()
      pushToast(`手机本机引擎已启动 (${data.local_engine.addr || '127.0.0.1'})`, 'ok')
    } else if (data.local_engine.last_error) {
      pendingAction = null
      androidBusy.value = false
      clearBusyFallback()
      pushToast(`手机本机引擎启动失败：${data.local_engine.last_error}`, 'danger', 6000)
    }
    return
  }

  if (pendingAction === 'stop') {
    if (!data.local_engine.running) {
      pendingAction = null
      androidBusy.value = false
      clearBusyFallback()
      pushToast('手机本机引擎已安全停止', 'info')
    }
    return
  }

  // 来自通知栏快捷停止按钮或系统回收的状态变更
  if (prevRunning && !data.local_engine.running) {
    pushToast('手机本机引擎已停止运行', 'info')
  }
}

function handleAndroidStateEvent(ev: Event) {
  const detail = (ev as CustomEvent<unknown>).detail
  const parsed = parseAndroidInfo(detail)
  if (!parsed) return
  applyAndroidInfo(parsed, true)
}

function handleAndroidQrActionEvent(ev: Event) {
  const detail = (ev as CustomEvent<{ ok?: boolean; action?: string; message?: string }>).detail
  if (!detail?.message) return
  pushToast(detail.message, detail.ok ? 'ok' : 'warn', 5000)
}

/**
 * 同步检测 Android WebView 原生桥接。
 * 返回 true 表示当前运行在 Android 客户端内，后续无需探测桌面端 /desktop/api/info。
 */
export function initAndroidHost(): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.getAndroidInfoJson !== 'function') {
    return false
  }

  if (!listenerBound) {
    window.addEventListener('sxd-android-state', handleAndroidStateEvent)
    window.addEventListener('sxd-android-qr-action', handleAndroidQrActionEvent)
    listenerBound = true
  }

  const parsed = parseAndroidInfo(bridge.getAndroidInfoJson())
  if (!parsed) {
    return false
  }

  onAndroidDetected?.()
  applyAndroidInfo(parsed, false)
  return true
}

export function refreshAndroidInfo(): void {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.getAndroidInfoJson !== 'function') return
  const parsed = parseAndroidInfo(bridge.getAndroidInfoJson())
  if (parsed) {
    applyAndroidInfo(parsed, false)
  }
}

export function startAndroidLocalEngine(): void {
  const bridge = window.sxdAndroid
  if (!bridge) return
  pendingAction = 'start'
  androidBusy.value = true
  clearBusyFallback()
  busyFallbackTimer = window.setTimeout(() => {
    pendingAction = null
    androidBusy.value = false
    refreshAndroidInfo()
  }, 15000)

  try {
    bridge.startLocalEngine()
  } catch (err) {
    pendingAction = null
    androidBusy.value = false
    clearBusyFallback()
    pushToast(err instanceof Error ? err.message : '启动手机本机引擎失败', 'danger')
  }
}

export function stopAndroidLocalEngine(): void {
  const bridge = window.sxdAndroid
  if (!bridge) return
  pendingAction = 'stop'
  androidBusy.value = true
  clearBusyFallback()
  busyFallbackTimer = window.setTimeout(() => {
    pendingAction = null
    androidBusy.value = false
    refreshAndroidInfo()
  }, 10000)

  try {
    bridge.stopLocalEngine()
  } catch (err) {
    pendingAction = null
    androidBusy.value = false
    clearBusyFallback()
    pushToast(err instanceof Error ? err.message : '停止手机本机引擎失败', 'danger')
  }
}

export function notifyAndroidNetworkChanged(): void {
  const bridge = window.sxdAndroid
  if (!bridge) return
  try {
    bridge.notifyNetworkChanged()
    pushToast('已通知手机本机引擎立即探测并重连活跃角色', 'info')
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '触发网络重连失败', 'danger')
  }
}

export function requestAndroidNotificationPermission(): void {
  window.sxdAndroid?.requestNotificationPermission()
}

export function requestAndroidBatteryExemption(): void {
  window.sxdAndroid?.requestBatteryOptimizationExemption()
}

export function openAndroidAppSettings(): void {
  window.sxdAndroid?.openAppSettings()
}

export interface AndroidQrScanResult {
  ok: boolean
  content?: string
  error?: string
  cancelled?: boolean
}

export function isAndroidQrSupported(): boolean {
  const bridge = window.sxdAndroid
  return Boolean(
    bridge &&
      typeof bridge.scanQrCode === 'function' &&
      (androidInfo.value?.qr_scan_supported ?? true),
  )
}

function invokeNativeQr(action: 'camera' | 'gallery'): Promise<AndroidQrScanResult> {
  const bridge = window.sxdAndroid
  const fn = action === 'camera' ? bridge?.scanQrCode : bridge?.pickQrImageFromGallery
  if (!fn) {
    return Promise.resolve({
      ok: false,
      error: '当前版本客户端不支持原生扫码，请升级到最新 Android APK',
    })
  }

  return new Promise<AndroidQrScanResult>((resolve) => {
    let settled = false
    const finish = (res: AndroidQrScanResult) => {
      if (settled) return
      settled = true
      window.removeEventListener('sxd-android-qr', onEvent)
      window.clearTimeout(timer)
      resolve(res)
    }

    const onEvent = (ev: Event) => {
      const detail = (ev as CustomEvent<AndroidQrScanResult>).detail
      finish(detail || { ok: false, error: '未收到扫码结果' })
    }

    const timer = window.setTimeout(() => {
      finish({ ok: false, cancelled: true })
    }, 180_000)

    window.addEventListener('sxd-android-qr', onEvent)
    try {
      fn.call(bridge)
    } catch (err) {
      finish({
        ok: false,
        error: err instanceof Error ? err.message : '唤起扫码组件失败',
      })
    }
  })
}

export function scanAndroidQrCode(): Promise<AndroidQrScanResult> {
  return invokeNativeQr('camera')
}

export function pickAndroidQrImage(): Promise<AndroidQrScanResult> {
  return invokeNativeQr('gallery')
}

export function isAndroidQrImageActionsSupported(): boolean {
  const bridge = window.sxdAndroid
  return Boolean(
    bridge &&
      (typeof bridge.showQrImageMenu === 'function' || typeof bridge.saveQrAndOpenQQ === 'function'),
  )
}

export function showAndroidQrImageMenu(dataUrl: string, title = '识别二维码'): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.showQrImageMenu !== 'function' || !dataUrl) return false
  try {
    bridge.showQrImageMenu(dataUrl, title)
    return true
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '打开二维码识别菜单失败', 'danger')
    return false
  }
}

export function sendQrToQQOnAndroid(dataUrl: string): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || !dataUrl) return false
  const fn = bridge.sendQrToQQ || bridge.recognizeQrAndOpenQQ || bridge.shareQrImage
  if (typeof fn !== 'function') return false
  try {
    fn.call(bridge, dataUrl)
    return true
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '发送二维码到 QQ 失败', 'danger')
    return false
  }
}

export function saveQrAndOpenQQOnAndroid(dataUrl: string): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.saveQrAndOpenQQ !== 'function' || !dataUrl) return false
  try {
    bridge.saveQrAndOpenQQ(dataUrl)
    return true
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存并唤起 QQ 失败', 'danger')
    return false
  }
}

export function recognizeQrAndOpenQQOnAndroid(dataUrl: string): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.recognizeQrAndOpenQQ !== 'function' || !dataUrl) return false
  try {
    bridge.recognizeQrAndOpenQQ(dataUrl)
    return true
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '识别二维码并拉起 QQ 失败', 'danger')
    return false
  }
}

export function saveQrToGalleryOnAndroid(dataUrl: string): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.saveQrImageToGallery !== 'function' || !dataUrl) return false
  try {
    bridge.saveQrImageToGallery(dataUrl)
    return true
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '保存二维码到相册失败', 'danger')
    return false
  }
}

export function shareQrImageOnAndroid(dataUrl: string): boolean {
  const bridge = window.sxdAndroid
  if (!bridge || typeof bridge.shareQrImage !== 'function' || !dataUrl) return false
  try {
    bridge.shareQrImage(dataUrl)
    return true
  } catch (err) {
    pushToast(err instanceof Error ? err.message : '分享二维码失败', 'danger')
    return false
  }
}
