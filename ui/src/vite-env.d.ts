/// <reference types="vite/client" />

declare global {
  interface Window {
    /** 供 Phase 3 Wails 桌面端或通用容器预留的桥接对象 */
    sxdBridge?: {
      platform?: 'macos' | 'windows' | 'android'
      openXindongLogin?: (nodeUrl: string, accountIndex: number) => Promise<string | void>
      notifyNetworkChanged?: () => void
      openBatteryOptimizationSettings?: () => void
    }
    /** Phase 4 Android 原生 WebView 注入的 @JavascriptInterface 桥接对象 */
    sxdAndroid?: {
      getAndroidInfoJson: () => string
      setThemeMode?: (isDark: boolean) => void
      startLocalEngine: () => void
      stopLocalEngine: () => void
      notifyNetworkChanged: () => void
      requestNotificationPermission: () => void
      requestBatteryOptimizationExemption: () => void
      openAppSettings: () => void
      scanQrCode?: () => void
      pickQrImageFromGallery?: () => void
      showQrImageMenu?: (dataUrl: string, title: string) => void
      sendQrToQQ?: (dataUrl: string) => void
      saveQrAndOpenQQ?: (dataUrl: string) => void
      recognizeQrAndOpenQQ?: (dataUrl: string) => void
      saveQrImageToGallery?: (dataUrl: string) => void
      shareQrImage?: (dataUrl: string) => void
    }
  }
}

export {}
