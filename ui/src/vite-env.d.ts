/// <reference types="vite/client" />

declare global {
  interface Window {
    /** 供 Phase 3 Wails 桌面端与 Phase 4 Android 原生容器注入的原生桥接对象 */
    sxdBridge?: {
      platform?: 'macos' | 'windows' | 'android'
      openXindongLogin?: (nodeUrl: string, accountIndex: number) => Promise<string | void>
      notifyNetworkChanged?: () => void
      openBatteryOptimizationSettings?: () => void
    }
  }
}

export {}
