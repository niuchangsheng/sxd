# 神仙道助手 Android 客户端（Kotlin + WebView + `sxdcore.aar`）

基于统一响应式 SPA（`ui/`）与 Go 核心引擎（`pkg/mobile` → `sxdcore.aar`）构建的极薄 Android 客户端（支持 Android 8.0–15 / `arm64-v8a`）。

## 核心特性
- **远程为主、本机为辅**：开箱即用，在「节点与设置」填入 Tailscale 内网的 `dev:8080` / `dev:8081` 与 Bearer Token 即可同屏远程操控与看实时日志，耗电极低。
- **手机本机挂机服务（按需启停）**：通过 `SxdEngineService`（`ForegroundService` · `dataSync`）在进程内加载 `sxdcore.aar`（严格遵守 Android 10+ `W^X` 安全限制），自动释放内嵌 `gamedata.db` 至 `filesDir` 并以只读不可变模式打开。
- **后台保活与网络自愈**：
  - 常驻状态栏通知（自带「停止本机引擎」快捷按钮）；
  - 注册 `ConnectivityManager.NetworkCallback`，Wi-Fi ↔ 4G/5G 切换自动防抖回调 `Mobile.notifyNetworkChanged()`；
  - 设置页内置「后台保活自检清单」：通知权限一键申请、忽略电池优化白名单一键跳转、系统应用详情直达。
- **纯 Go 心动登录**：界面内置官方图形验证码登录与 Cookie 热更新，无需 Python。

## 自动构建
无需本机安装 Android SDK / NDK，直接通过 GitHub Actions 工作流 `.github/workflows/android-build.yml` 云端产出 `sxd-helper-android-arm64.apk`。
