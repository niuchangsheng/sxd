# 神仙道助手桌面端（macOS & Windows · Wails v3）

基于 `github.com/wailsapp/wails/v3` 封装的跨平台桌面客户端，复用统一的 `ui/` 响应式多节点 SPA 与 `pkg/engine` 核心引擎。

## 核心特性
- **远程为主、本机为辅**：默认直连远端 `dev` / NAS 节点（如 Tailscale 内网 `http://100.x.y.z:8080` 与 `:8081` + Bearer Token）；需要临时在本机挂机时，可在「节点与设置」或系统托盘菜单中一键启停本机辅助引擎。
- **系统托盘与关窗保活**：关闭主窗口仅隐藏至顶部菜单栏 / 系统托盘，点击托盘图标或 macOS Dock 图标随时恢复。
- **休眠唤醒自愈**：监听系统休眠唤醒 (`SystemDidWake`) 与网络切换 (`NetworkChanged`)，自动刷新本机引擎半开连接。
- **纯 Go 心动登录**：内置心动官方图形验证码登录与 Cookie 热更新，无需 Python 环境。
- **Windows 便携模式**：在 `sxd-helper.exe` 同级目录放置空文件 `portable.flag` 即可将全部数据与配置保存在同级 `portable_data/` 目录中；移除该文件则默认使用 `%APPDATA%\sxd-helper\`。

## 首次打开提示（个人自用免商业签名）
- **macOS**：从 GitHub Actions 下载 `.dmg` 并拖入「应用程序」后，如遇系统提示“无法验证开发者”，在终端执行一次：
  ```bash
  xattr -dr com.apple.quarantine "/Applications/神仙道助手.app"
  ```
- **Windows**：如遇 SmartScreen 蓝色提示框，点击「更多信息」→「仍要运行」即可。
