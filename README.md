# sxd-auto (神仙道跨平台自动化助手)

<p align="center">
  <strong>基于 Go 脱机纯协议引擎与统一 Vue 3 响应式控制台的现代化神仙道跨平台助手 — 支持 Linux/NAS 服务端、Web、macOS、Windows 与 Android</strong>
</p>

<p align="center">
  <a href="https://golang.org/">
    <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go" alt="Go Version" />
  </a>
  <img src="https://img.shields.io/badge/UI-Vue_3_%2B_Tailwind_v4-42B883?style=flat-square" alt="Vue 3" />
  <img src="https://img.shields.io/badge/Desktop-macOS_%2F_Windows_(Wails_v3)-2563EB?style=flat-square" alt="Desktop" />
  <img src="https://img.shields.io/badge/Mobile-Android_APK_(sxdcore.aar)-3DDC84?style=flat-square" alt="Android" />
  <a href="./LICENSE">
    <img src="https://img.shields.io/badge/License-Apache_2.0-blue.svg?style=flat-square" alt="License" />
  </a>
</p>

---

## 📖 项目简介

`sxd-auto`（模块名 `sxd-pie-ng`）是《神仙道》的现代化 **Go 语言跨平台脱机自动化助手**。无需启动 Flash 或浏览器渲染环境，直接通过原生 TCP 二进制长连接与主服、跨服、圣域、仙盟城镇及独立聊天服交互，覆盖 **7 大领域、123 个自动化玩法例程**，内置严格 **0 元宝消费安全红线**、回包结果码解析铁律与官方 SWF 静态字典自动重建管线。

在跨平台架构下（参见 [ADR-0017](docs/adr/0017-cross-platform-embedded-engine-and-unified-spa.md)），项目采用 **「1 套可嵌入 Go 核心 + 1 套响应式 Vue 3 SPA + 极薄多端原生壳」** 设计，支持 **远程遥控为主（Linux/NAS 7×24 挂机节点）、本机挂机为辅（按需启停回环引擎）** 的使用方式：

- **Web 控制台**：通过 `go:embed` 直接打入服务端单文件二进制，开箱访问；
- **macOS / Windows 桌面端（`desktop/`，Wails v3）**：支持系统托盘后台保活、登录自启、便携模式（`portable.flag`）、系统唤醒/切网重连及按需启停本机辅助引擎；
- **Android 客户端（`mobile/android/`，Kotlin + `sxdcore.aar`）**：极薄 WebView 容器，支持远控多个 `dev`/NAS 节点，并可通过 `ForegroundService`（`dataSync`）+ `NetworkCallback` 切网防抖重连按需运行手机本机引擎。

---

## ✨ 核心特性

- 📱 **全平台统一体验（远程为主 · 本机为辅）**：一套响应式 Vue 3 + TypeScript + Tailwind v4 控制台（浅色/深色主题）同时服务 Web、macOS `.dmg`、Windows `.exe`/便携 `.zip` 与 Android `.apk`。支持多节点同屏聚合（推荐在 `dev`/NAS 按「1 账号 = 1 独立 YAML + 1 独立端口」运行，通过 Tailscale 内网 + Bearer Token 远控），并在桌面/手机端按需启停仅监听 `127.0.0.1:0` 的临时本机引擎。
- 🔐 **Fail-Closed 安全边界与纯 Go 心动验证码登录**：非回环地址监听未配置 `server.api_token`（或 `SXD_API_TOKEN`）时服务端强制拒绝启动；`/api/v1` 配置接口自动脱敏密钥并支持回写还原；内置纯 Go 心动官方图形验证码登录（由人工输入验证码，热更新 `A1/A2` Cookie 并自动重连，全平台免 Python）。
- 🔒 **0 元宝安全红线与实时审计**：所有默认玩法仅消耗免费次数、铜钱与道缘；引擎层内置 `IngotAuditLog` 实时追踪元宝变动并在任意负变动时经 SSE 推送告警；可视化商店配置器自动读取内嵌 `gamedata.db` 并强制锁定 `ingot_only` 商品防止误配。
- ⚡ **轻量高并发多区服与三层会话韧性（ADR-0016）**：每角色独占独立 `RoleSession`、`RoleScheduler`、`sessionGovernor` 与 `DropTracker`；底层通过单代隔离 `connTransport`、严格单调 `tmpBuff` 尾链、官方 `0/22` 保活与 `0/75` 探针响应、`90s` `0/6` 半开探针、常驻跨服保活（`cross_keepalive`）及 `0/6` 功能缓存前置门控，杜绝跨连接串包与静默丢包。
- 🛡️ **事件驱动拟人调度与横切中间件**：基于 `time.NewTimer` + `wakeCh` + `session.AwaitActive` 的零忙轮询调度器，按 `RoutinePhase` 语义阶段有序执行并注入拟人抖动；体力消耗严格遵循 **主线 > 支线 > 精英首通 (`300`) > 通天塔 (`290`) > 精英扫荡 (`280`)**；全部玩法统一使用 `internal/routines/kit` 原语与结果码解析铁律（ADR-0015）。
- 📚 **内嵌只读官方静态字典 & 智能题库**：`data/gamedata.db`（由 `scripts/rebuild_dict.py` 从官方 `2026112001` SWF 从零构建，35 张表 20,126 行）已通过 `data/embed.go` 内嵌至二进制，单文件部署与移动端沙箱启动时自动按 SHA-256 幂等释放并以只读 `immutable=1` 挂载，同时内置 5,719 题智能问答引擎。

---

## 📚 文档导航

| 文档 | 说明 |
| :--- | :--- |
| [架构与详细设计文档](docs/design.md) | 跨平台总体架构、可嵌入引擎与 `/api/v1` 控制面、三层会话韧性状态机、调度原语与 `gamedata.db` 静态数据层 |
| [用户使用手册](docs/user-manual.md) | 服务端与多端快速上手、配置与多区服覆盖、新版 5 页控制台与可视化商店配置、心动登录与 FAQ |
| [运维部署与排障手册](docs/operations.md) | `dev`/NAS 多账号独立节点部署、Tailscale + Token 安全配置、`/api/v1` API 手册、CI 自动出包与排障 |
| [桌面端说明 (macOS / Windows)](desktop/README.md) | Wails v3 桌面客户端特性、便携模式与本地打包指引 |
| [Android 客户端说明](mobile/android/README.md) | Kotlin 容器、`sxdcore.aar`、`ForegroundService` 保活清单与 APK 云端构建 |
| [网络协议规范白皮书](docs/protocol-spec.md) | 二进制帧格式、编解码契约、回包解析铁律与黄金报文 |
| [玩法自动化规范白皮书](docs/routine-spec.md) | 任务状态机、语义智能熔断、连续丢包退避与工程原语规范 |
| [仙弈道争（自走棋）策略与设计](docs/xianyi-design.md) | Mod 892/893 协议契约、r398-01 数值校准、四支柱边际 EV 决策引擎、多流派动态转阵与实盘胜率演进 |
| [数据字典规范](docs/database-dictionary.md) | `data/gamedata.db` 官方静态表结构说明 |
| [商店商品映射表](docs/shop-items.md) | `scheduler.shop.items` 可配置道具 `item_id`、货币档位与全商店明细速查 |
| [架构决策记录 (ADR)](docs/adr/) | 关键工程决策与演进历史（含 [ADR-0016](docs/adr/0016-three-layer-session-resilience-and-strict-tmpbuff-chain.md)、[ADR-0017](docs/adr/0017-cross-platform-embedded-engine-and-unified-spa.md)） |

---

## 🏛️ 目录结构

```text
sxd-auto/
├── cmd/
│   └── server/                 # 轻量服务端 CLI 入口（委托 pkg/engine，零外部依赖单二进制）
├── pkg/
│   ├── engine/                 # 公开可嵌入核心引擎封装（供 cmd/server、desktop/、pkg/mobile 复用）
│   ├── webui/                  # 导出内嵌 SPA 静态文件系统（供 Wails 桌面端零拷贝复用）
│   └── mobile/                 # Android gomobile 扁平化导出层（编译为 sxdcore.aar）
├── internal/
│   ├── app/                    # 核心引擎编排、多角色舰队、ConfigController、Cookie/YAML 热重载
│   ├── paths/                  # 跨平台沙箱目录解析（AppPaths：Linux/macOS/Windows/Android/便携模式）
│   ├── assets/                 # 内嵌资产按 SHA-256 幂等释放（兼容移动端/桌面端只读沙箱）
│   ├── protocol/               # 二进制封包编解码、0x78 zlib 透明解压与 PrevActMode 契约
│   ├── client/                 # RoleSession 状态机、connTransport、PrevActChain、子会话工厂与健康度指标
│   ├── scheduler/              # 事件驱动 RoleScheduler、RoutinePhase 优先级、横切中间件与 DropTracker
│   ├── routines/               # 7 大领域 123 个玩法例程 + kit/ 统一调用原语
│   ├── platform/               # 平台换票驱动、账号级串行换票协调器、纯 Go 心动官方验证码登录
│   ├── dictionary/             # data/gamedata.db 纯 Go SQLite 只读（immutable=1）静态元数据仓储
│   ├── qa/                     # 仙旅奇缘 / 金榜题名智能题库匹配引擎
│   ├── config/                 # YAML 配置加载、环境变量展开、多区服覆盖与保注释回写
│   ├── logging/                # 按大小与时间双维度轮转的本地日志组件 + 内存环形缓冲
│   └── web/                    # /api/v1 控制面、SSE 事件流、Fail-Closed 鉴权、0 元宝审计与 static/ 内嵌 SPA
├── ui/                         # 统一响应式前端源码（Vue 3 + TypeScript + Tailwind v4，构建输出至 internal/web/static）
├── desktop/                    # 独立 Go 模块（Wails v3）：macOS (.dmg) / Windows (.exe + 便携包)，保持根模块 Zero-CGO
├── mobile/
│   └── android/                # 极薄 Kotlin 容器（WebViewAssetLoader + ForegroundService + NetworkCallback）
├── configs/                    # 配置模板 (config.example.yaml)
├── data/                       # 官方静态数据字典 (gamedata.db) 与 embed.go 内嵌声明
├── docs/                       # 设计文档、架构图、用户手册、运维手册、协议/玩法规范与 ADR
├── scripts/                    # 官方 SWF 字典重建 (rebuild_dict.py)、提交与发版脚本
├── test/probes/                # 隔离的脱机逆向探针脚本 (强制 //go:build probe)
└── .github/workflows/          # CI 门禁 + Desktop (.dmg/.exe) 与 Android (.apk) 云端自动构建
```

---

## 🛠️ 快速开始

### 方式一：服务端挂机节点（Linux / NAS / 本机命令行）

```bash
# 1. 复制并填写配置文件（多账号推荐 1 账号 = 1 份 YAML + 1 个独立端口）
cp configs/config.example.yaml configs/config.yaml

# 2. 编译零外部依赖单二进制（内嵌 Vue 3 SPA 与 gamedata.db）
go build -o bin/sxd-auto ./cmd/server

# 3. 启动运行（浏览器打开 http://127.0.0.1:8080 即可控制、配置商店与心动验证码登录）
./bin/sxd-auto --config configs/config.yaml
```

若需通过 Tailscale/局域网从 macOS、Windows 或 Android 远程遥控该节点，请在 YAML 中配置非回环地址与强随机 `api_token`：

```yaml
server:
  host: "100.x.y.z"             # 建议仅绑定 Tailscale 内网 IP
  port: 8080
  node_name: "dev-主号"
  api_token: "替换为32位以上随机令牌" # 非回环地址必填，也可通过环境变量 SXD_API_TOKEN 注入
```

### 方式二：跨平台客户端（macOS / Windows / Android）

无需本机配置 Android SDK 或多系统交叉环境，直接从仓库 **GitHub Actions → Artifacts** 下载云端自动打包产物：

| 平台 | 工作流 | 产物名称 |
| :--- | :--- | :--- |
| **macOS (Apple Silicon)** | `Desktop Build (macOS & Windows)` | `sxd-helper-macos-arm64.dmg` |
| **Windows (x64)** | `Desktop Build (macOS & Windows)` | `sxd-helper-windows-amd64.exe` / `sxd-helper-windows-amd64-portable.zip` |
| **Android (arm64-v8a)** | `Android Build (APK · arm64-v8a)` | `sxd-helper-android-arm64.apk`（及 `sxdcore.aar`） |

安装打开后，在 **「节点与设置」** 中填入远程节点地址与 `api_token` 即可同屏遥控；需要临时本机挂机时，可在同一页面一键启停本机引擎（Android 端提供后台保活自检清单）。

### 常用命令与开发校验

```bash
# 服务端常用参数
./bin/sxd-auto -v                                      # 查看版本与构建信息
./bin/sxd-auto --config configs/config.yaml --debug    # 开启 Debug 详细协议日志

# 同步最新官方 SWF 静态字典
go run -tags=probe test/probes/probe_ticket_extra.go
python3 scripts/rebuild_dict.py --ver 2026112001 --diff r395-01

# 前端 SPA 开发与同步内嵌静态目录（构建产物同步至 internal/web/static/）
cd ui && npm ci && npm run build

# 全量校验（根模块 + 桌面宿主模块 + 移动桥接）
go vet ./...
go test -race -count=1 ./...
(cd desktop && go test -race -count=1 ./host/...)
```

---

## 🤝 贡献与发版

- 提交代码请遵循 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/)，可使用内置交互式脚本 `bash scripts/commit.sh`。
- 发版流程请使用 `bash scripts/release.sh --dry-run` 预演后执行 `bash scripts/release.sh`。
- 协作规范与工程铁律参见 [CONTRIBUTING.md](./CONTRIBUTING.md) 与 [AGENTS.md](./AGENTS.md)。

---

## 📄 开源许可证

本项目基于 [Apache License 2.0](./LICENSE) 协议开源。
