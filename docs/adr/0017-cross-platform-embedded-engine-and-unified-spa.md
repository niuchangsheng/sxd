# ADR-0017: 跨平台可嵌入引擎、统一响应式 SPA 与多端极薄容器架构

- **状态 (Status)**: Accepted
- **日期 (Date)**: 2026-12-19
- **关联文档**: [docs/design.md](../design.md)、[docs/operations.md](../operations.md)、[desktop/README.md](../../desktop/README.md)、[mobile/android/README.md](../../mobile/android/README.md)

---

## 背景 (Context)

`sxd-pie-ng` 最初面向 Linux 命令行与单页内嵌 Web 监控台设计，存在以下跨平台约束：

1. **多端控制需求**：需要在 macOS、Windows 与 Android 手机上统一监控与操控 7×24 运行在 `dev`/NAS 上的多个挂机节点，并在临时需要时允许在桌面端或手机端本地按需拉起挂机引擎。
2. **依赖与沙箱隔离约束**：根模块必须维持纯 Go `Zero-CGO`，避免 Linux 服务端编译被桌面 GUI 依赖污染；Android 10+ 严格执行 `W^X` 策略（禁止在私有数据目录执行独立二进制），且移动端/macOS 沙箱中无工作目录相对路径 `data/gamedata.db`。
3. **安全与合规边界**：远程多节点访问需要强鉴权与防密钥泄露；登录心动平台必须保留人工输入官方图形验证码流程（严禁自动破解/绕过 CAPTCHA，且不依赖本机 Python 环境）；所有默认玩法与 UI 商店配置必须坚守 0 元宝消费红线。

---

## 架构决策 (Decision)

采用 **「1 套可嵌入 Go 核心 + 1 套响应式 Vue 3 SPA + 极薄多端原生壳」** 的分层跨平台架构，并确立 **「远程遥控为主、本机挂机为辅；1 账号 = 1 独立节点」** 的运维拓扑：

### 1. 核心引擎可嵌入化与资产自包含（Phase 1）
- 引入 `internal/app` 编排核心运行时，经公开包 `pkg/engine` 向 `cmd/server`、`desktop/` 与 `pkg/mobile` 暴露统一生命周期接口（`Start` / `Stop` / `Addr` / `NotifyNetworkChanged`）。
- 统一经 `internal/paths.AppPaths` 解析配置、资产、运行时状态与日志目录，消除硬编码相对路径。
- 通过 `data/embed.go` 将 `data/gamedata.db` 内嵌进二进制，`internal/assets` 按 SHA-256 幂等释放，`internal/dictionary` 以只读不可变模式（`immutable=1`）挂载，兼容只读应用沙箱与单二进制分发。
- 控制面升级至 `/api/v1/*`（兼容保留 `/api/*`）：新增 SSE 实时事件流（`/api/v1/events`）、`IngotAuditLog` 0 元宝审计（`/api/v1/audit/ingots`）、脱敏 YAML 读写与回写密钥还原（`/api/v1/config`）、基于 `gamedata.db` 的商店目录查询（`/api/v1/dict/shop-items`）、非回环 Fail-Closed Bearer 鉴权（强制 `server.api_token` / `SXD_API_TOKEN`）以及纯 Go 心动官方图形验证码登录（`/api/v1/auth/xindong/{captcha,login}`，每次请求使用独立 `http.CookieJar`）。

### 2. 统一响应式前端 SPA（Phase 2）
- 在 `ui/` 使用 Vue 3 + TypeScript + Tailwind v4 构建响应式多节点控制台（总览、玩法控制、配置与商店、实时日志、节点与设置），固定 `ui/.npmrc` 指向官方 `https://registry.npmjs.org/`，编译产物提交并嵌入 `internal/web/static/`（经 `pkg/webui.StaticFS()` 供服务端与桌面端共享）。
- 可视化商店配置器直连 `/api/v1/dict/shop-items`，使用保注释 YAML AST 编辑并强制锁定 `ingot_only` 商品禁止勾选。

### 3. 独立模块桌面端（Phase 3：`desktop/` · Wails v3）
- 桌面端独立维护 `desktop/go.mod`（通过 `replace sxd-pie-ng => ..` 仅引用公开包 `pkg/engine` 与 `pkg/webui`），保证根模块 100% `Zero-CGO`。
- 纯 Go 宿主控制器抽离为 `desktop/host` 便于无头 Linux CI 执行 `-race` 单测；原生壳提供系统托盘驻留、隐藏到托盘、单实例互斥、登录自启、便携模式（`portable.flag`）、系统休眠唤醒与切网重连钩子，以及按需启停仅监听 `127.0.0.1:0` + 一次性 32 字节令牌的本机引擎。

### 4. Android 极薄容器与 `sxdcore.aar`（Phase 4：`pkg/mobile` + `mobile/android/`）
- `pkg/mobile` 提供严格遵循 `gomobile` 扁平基础类型约束的出口（`Start` / `Stop` / `IsRunning` / `NotifyNetworkChanged` / `GetStatusJSON` / `DefaultConfigPath`），启动前自动配置 `TMPDIR=cacheDir` 避免 SQLite 访问不可写的 `/tmp`。
- CI 使用 NDK r27 + `CGO_LDFLAGS="-Wl,-z,max-page-size=16384"`（兼容 Android 15/16 16 KB 页对齐）编译 `sxdcore.aar`，在进程内通过 JNI 加载以严格遵守 Android 10+ `W^X` 规范。
- Kotlin 容器壳采用 `WebViewAssetLoader`（`http://appassets.androidplatform.net/assets/ui/index.html`）托管内嵌 SPA，避免访问 Tailscale 内网 HTTP 节点触发 Mixed Content 拦截；`SxdEngineService` 以 `dataSync` 前台服务保活、注册 `ConnectivityManager.NetworkCallback`（4s 防抖）切网重连并实现 Android 15 `onTimeout()` 优雅停机；设置页内置「后台保活自检清单」。

### 5. 多账号部署拓扑约定
- 因 `scheduler.server_overrides` 按区服覆盖且 `XindongAuthenticator` 当前为单进程实例，多账号 7×24 挂机约定在 `dev`/NAS 按 **「1 账号 = 1 独立 YAML + 1 独立端口」**（如 `:8080` / `:8081`）物理隔离运行，在各端 UI 中通过多节点管理同屏聚合控制。

---

## 后果与权衡 (Consequences)

- **收益**：核心协议/玩法逻辑零分叉；Web、macOS、Windows、Android 四端共享同一 UI 与 `/api/v1` 契约；GitHub Actions 自动产出 `.dmg`、`.exe`/便携 `.zip` 与 `.apk`，个人自用零本地跨端工具链维护成本。
- **权衡**：修改 `ui/` 后需同步构建并提交 `internal/web/static/`；单进程内同时托管多个心动账号前需先将 `XindongAuthenticator` 与 `server_overrides` 升级为账号级隔离（当前通过独立节点端口规避）。
