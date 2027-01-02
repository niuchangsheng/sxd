# 运维部署与排障手册 (Operations Guide)

> 本文档面向部署与运维人员，涵盖环境准备、生产部署、日志轮转、监控接口、凭据续期、常见故障定位与发布前检查。

---

## 1. 运行环境与依赖

| 项目 | 要求 |
| :--- | :--- |
| **操作系统 / 终端形态** | Linux/NAS 服务端（amd64/arm64）、macOS（Wails v3 `.dmg`）、Windows（Wails v3 `.exe`/便携 `.zip`）、Android 8.0–15（`arm64-v8a` `.apk` + `sxdcore.aar`） |
| **Go / Node 版本（编译期）** | Go 1.26+（根模块 Zero-CGO）；仅改动 `ui/` 时需 Node.js 22+（固定官方 `registry.npmjs.org`） |
| **运行期外部依赖** | 无（单二进制）；`data/gamedata.db` 与 Vue 3 SPA 已通过 `go:embed` 内嵌，单文件部署时自动按 SHA-256 释放至运行目录并以只读 `immutable=1` 挂载 |
| **网络出站** | TCP 出站至游戏网关（如 `*.sxdweb.xd.com:8200/8211/8480`）与心动 HTTPS 验证码/换票接口（`www.xd.com`） |
| **监听端口与安全边界** | 默认 `127.0.0.1:8080`；绑定非回环地址（如 Tailscale IP `100.x.y.z`）时**强制要求**配置 `server.api_token`（或环境变量 `SXD_API_TOKEN`），否则 Fail-Closed 拒绝启动 |

---

## 2. 编译与生产部署

### 2.1 编译二进制

```bash
# 本地编译（自动注入版本元数据）
go build -trimpath \
  -ldflags "-s -w -X main.Version=$(git describe --tags --always) -X main.Commit=$(git rev-parse --short HEAD) -X main.Date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o bin/sxd-auto ./cmd/server
```

部署目录最小集合（若未放置 `data/gamedata.db`，程序会自动从内嵌资产释放）：

```text
/opt/sxd-auto/
├── bin/sxd-auto             # 单二进制，内嵌 Vue 3 SPA 与 gamedata.db
├── configs/account1.yaml    # 权限建议 0600，切勿提交到 Git
├── configs/account2.yaml    # 多账号推荐 1 账号 = 1 份 YAML + 1 个独立端口
└── logs/                    # 运行日志目录（程序自动创建）
```

> [!TIP]
> **多账号生产部署拓扑（推荐）**：由于 `scheduler.server_overrides` 按区服覆盖且 `XindongAuthenticator` 为单进程实例，多账号 7×24 挂机推荐采用 **「1 账号 = 1 份独立 YAML + 1 个独立进程/端口」**（如 `:8080` 与 `:8081`），实现配置、Cookie、日志与重启半径 100% 物理隔离；再在 macOS / Windows / Android 跨端助手的「节点与设置」中填入各节点 Tailscale 地址与 Bearer Token，实现同屏聚合遥控。

### 2.2 `systemd` 守护进程部署（Linux 推荐）

创建 `/etc/systemd/system/sxd-auto.service`：

```ini
[Unit]
Description=sxd-auto Automation Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/opt/sxd-auto
ExecStart=/opt/sxd-auto/bin/sxd-auto --config /opt/sxd-auto/configs/config.yaml
Environment="PLATFORM_PASSWORD=your_password_if_needed"
Restart=on-failure
RestartSec=10s
KillSignal=SIGINT
TimeoutStopSec=15s

# 安全加固
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/opt/sxd-auto/logs /opt/sxd-auto/configs

[Install]
WantedBy=multi-user.target
```

启用与管理：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now sxd-auto
sudo systemctl status sxd-auto
journalctl -u sxd-auto -f
```

> [!IMPORTANT]
> **优雅停机**：进程监听 `SIGINT` / `SIGTERM`。收到信号后会立即取消所有运行中的 `kit.Caller` / `kit.Sleep`、关闭角色 TCP 会话与 Web 服务并在毫秒级安全退出；请使用 `SIGINT` / `SIGTERM`，避免直接 `kill -9`。

---

## 3. 日志管理与轮转

日志由 `internal/logging` 管理，同时输出到标准输出、内存环形缓冲（供 Web 控制台查看，最近 200 条）以及本地轮转文件：

```yaml
log:
  enabled: true
  dir: "logs"
  file: "sxd.log"
  level: "info"           # debug / info / warn / error
  format: "text"          # text / json（接 ELK/Loki 推荐 json）
  max_size_mb: 10         # 超过 10MB 立即切分
  rotate_interval: "24h"  # 定时切分，"0" 为关闭
  max_backups: 10         # 最多保留历史文件数
  max_age_days: 30        # 最长保留天数
```

- 每次进程启动也会先归档一次旧 `sxd.log`，避免跨次启动日志混杂。
- 排障需要更细粒度报文信息时，可在启动参数追加 `--debug`（同时提升控制台、Web 缓冲与文件日志级别至 `DEBUG`）。

---

## 4. 监控与 `/api/v1` 控制面 API

Web 控制台默认绑定 `127.0.0.1:8080`。**非回环地址（如 Tailscale 内网 IP 或 `0.0.0.0`）必须配置 `server.api_token`（或 `SXD_API_TOKEN`）**，所有 `/api/*` 与 `/api/v1/*` 请求均需携带 `Authorization: Bearer <token>`（SSE 支持 `?token=<token>` 查询参数）；旧版 `/api/{health,roles,logs,routines}` 路由保持向后兼容。

| 端点 | 方法 | 用途 |
| :--- | :--- | :--- |
| `/api/v1/health` | `GET` | 存活与节点摘要（`node_name`、`version`、`uptime_sec`、`roles_online/total`、`ingot_alert_count`、`auth_required`） |
| `/api/v1/events` | `GET` | SSE 实时事件流（推送实时日志、元宝红线告警 `ingot_alert`、重连与配置变更事件） |
| `/api/v1/roles` | `GET` | 查询全部角色资产（等级/VIP/铜钱/元宝/体力/今日元宝变动）、连接健康指标 `health` 与例程隔离状态 `routine_health` |
| `/api/v1/roles/{roleID}/reconnect` | `POST` | 主动触发指定角色安全重连 |
| `/api/v1/routines` | `GET` | 查询全部玩法运行态、冷却时间与各角色状态（支持 `?role_id=<id>`） |
| `/api/v1/roles/{roleID}/routines/{id}/toggle` | `POST` | 动态启停玩法并支持持久化写回 YAML |
| `/api/v1/roles/{roleID}/routines/{id}/trigger` | `POST` | 手动单次立即触发指定角色上的某项玩法 |
| `/api/v1/roles/{roleID}/routines/preset` | `POST` | 应用内置预设策略组合 |
| `/api/v1/dict/shop-items` | `GET` | 从内嵌只读 `gamedata.db` 返回商店商品目录（含货币档位与 `ingot_only` 安全标记） |
| `/api/v1/config` | `GET` / `PUT` | 读取脱敏 YAML 与账号摘要 / 校验并保密钥回写 YAML 配置 |
| `/api/v1/config/validate` | `POST` | 仅执行 YAML 语法与策略合法性预检（不落盘） |
| `/api/v1/accounts/{index}/cookie` | `POST` | 热更新指定账号 Cookie（自动落盘 YAML、作废旧票并重连角色） |
| `/api/v1/auth/xindong/captcha` | `POST` | 拉取心动官方图形验证码（服务端为本次登录分配独立 `http.CookieJar`） |
| `/api/v1/auth/xindong/login` | `POST` | 提交用户亲自输入的验证码与心动凭据，换取 `A1/A2` Cookie 并自动落盘与热重连 |
| `/api/v1/logs` | `GET` | 获取内存脱敏日志（支持 `?limit=` 与过滤） |
| `/api/v1/audit/ingots` | `GET` | 查询 0 元宝红线审计摘要、今日各角色净变动与历史变动明细 |

健康检查示例：

```bash
curl -fsS -H "Authorization: Bearer ${SXD_API_TOKEN}" http://100.x.y.z:8080/api/v1/health
curl -fsS -H "Authorization: Bearer ${SXD_API_TOKEN}" http://100.x.y.z:8080/api/v1/audit/ingots
```

---

## 5. 凭据与会话生命周期维护

1. **Cookie 模式（强烈推荐）**：在 `accounts[].cookie` 填入心动平台 `A1=...; A2=...` Cookie，可绕过图形验证码风控，通常有效期数周。
2. **Cookie 过期热续期（推荐免重启）**：心动账号密码用户可直接在 Web / 桌面端 / Android 客户端的「配置与商店 → 账号与心动 Cookie」点击 **「心动验证码登录」**（纯 Go 独立 `CookieJar`，无需 Python，自动落盘并热重连角色）；QQ 快捷登录号可在同一页面点击 **「更新 Cookie」** 粘贴保存。命令行旧入口 `--browser-login` 仍作为备用保留。
3. **多区服账号级换票协调**：启动期由 `startup.ticket_min_interval_seconds` / `ticket_max_interval_seconds`（默认 2~5 秒）串行换票；运行期 `TicketCache` 按 `platform:username` 维度串行化换票并强制最小间隔 3 秒，不同账号并发互不阻塞，彻底避免同账号多区服并发换票互顶。
4. **常驻跨服保活、官方心跳与半开连接自愈（ADR-0016）**：主服使用官方 `0/22` 周期保活并异步响应服务端 `0/75` 探针，严禁客户端主动发裸 `0/75`；默认启用 `cross_keepalive`（主服建连满 `25s` 后建立常驻 login-only 仙界辅助连接 `94/0` + `6/12`）抵御网关 5 分钟墙钟扫描回收；主服空闲无下行包达 `90s`（`StaleProbeInterval`）且无在途业务请求时自动发送只读 `0/6` 活性探针，超时即以 `ErrStaleConnection` 快速重连；业务侧通过 `0/6` 功能缓存（30m TTL / 升级自动失效 / 超时沿用旧缓存）前置规避静默丢包。
5. **离线字典同步刷新**：游戏大版本更新（新增道具/伙伴/关卡/宝库大奖/魔王 Boss 等）后，执行以下两步从零重建 `data/gamedata.db`：
   ```bash
   go run -tags=probe test/probes/probe_ticket_extra.go       # 获取最新 cur_ver 与 diff_urls[cur_ver]
   python3 scripts/rebuild_dict.py --ver <cur_ver> --diff <diff_tag>
   go test -race -count=1 ./internal/dictionary ./internal/qa
   ```

---

## 6. 常见故障排障手册 (Troubleshooting)

| 日志特征 / 现象 | 常见原因 | 处置方式 |
| :--- | :--- | :--- |
| `角色身份认证失败 ... login handshake timeout` | 网关瞬时抖动或临时票据未就绪 | 调度器自动按指数退避（首次 20s）重连并刷新凭据；若持续失败，检查网络出站或重新执行 `--browser-login` |
| `ErrAuthRejected` / 被顶号 | 官方客户端或其他实例同时登录同一角色 | 关闭其他客户端；进程会在退避后自动重新换票登录 |
| `ErrRoleSelectionRequired (FIRST_TIME)` | 该区服尚未创建角色 | 自动化严禁自动创角；请先在官方客户端进入该区服建角后再启用 |
| `连续静默丢包 3 次，最长挂起 6h0m0s` | 当日次数已耗尽、活动未开启或服务端条件未满足 | 属正常熔断保护，到期或次日 `00:05` 自动恢复，无需人工干预 |
| `请求超时后单次安全重试 ... ok=false` | 特定协议在当前会话状态被服务端静默丢弃 | 属于 `CallWithPrevActResync` 以单调 `tmpBuff` 进行的单次安全重试；若长期全失败，优先检查是否缺少 `0/6` 功能开放前置探针或开启 `--debug` 观察 `recent_rx` 复现 |
| `例程连续静默丢包，已隔离` | 单个玩法在共享会话上连续静默丢包超过 `sessionGovernor` 阈值 | 共享会话治理已自动隔离该例程，不影响其他玩法；排查日志中的 `routine_id`/`action`/`recent_contexts` 并补齐功能探针或前置条件校验 |
| `背包已满` (`ErrBagFull`) | 角色背包无空位 | 确认 `dungeon_sweep`（内置扫前/扫后装备制作卷清理）与 `dungeon.sweep.sell_swept_items: true` 已启用，或手动清理背包 |
| `Web 控制台启动失败: address already in use` | 8080 端口被占用 | 修改配置 `server.port` 或停止冲突进程 |
| 推图/选奖/宗师修行无法识别名称或职业 | 缺少 `data/gamedata.db` | 检查启动日志是否有 `已成功挂载官方游戏数据字典 gamedata.db`，确保工作目录下存在 `data/gamedata.db` |

### 离线协议探针诊断

当需要针对单一协议进行实机抓包对齐或排查时，使用 `test/probes/` 下的隔离探针（带 `//go:build probe` 标签，不影响主程序构建）：

```bash
# 示例：运行网关握手探针
SXD_PROBE_SERVER=127.0.0.1:8381 SXD_PROBE_USER=xxx SXD_PROBE_HASH=xxx \
  go run -tags=probe test/probes/gateway_handshake.go
```

---

## 7. 多端云端自动构建与发布前校验清单

### 7.1 GitHub Actions 自动出包流水线
- **核心门禁**（`.github/workflows/ci.yml`）：执行 `go vet` 与全量 `-race` 回归测试。
- **桌面端构建**（`.github/workflows/desktop-build.yml`）：构建 `ui/` SPA、执行核心与 `desktop/host` `-race` 测试，自动产出 `sxd-helper-macos-arm64.dmg`、`sxd-helper-windows-amd64.exe` 与 `sxd-helper-windows-amd64-portable.zip`。
- **Android 构建**（`.github/workflows/android-build.yml`）：构建 `ui/` SPA、运行 `pkg/mobile` `-race` 单测、基于 NDK r27（16 KB 页对齐）编译 `sxdcore.aar` 并由 Gradle 打包 `sxd-helper-android-arm64.apk`。

### 7.2 本地提交与发布前校验清单

```bash
# 1. 静态检查与根模块构建（Zero-CGO）
go vet ./...
go build ./...

# 2. 根模块 + 桌面宿主模块并发竞态回归测试
go test -race -count=1 ./...
(cd desktop && go test -race -count=1 ./host/...)

# 3. 跨端编译冒烟校验
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/server
GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null ./cmd/server
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build ./pkg/mobile ./pkg/engine ./pkg/webui
(cd desktop && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags production -ldflags "-s -w -H=windowsgui" -o /dev/null .)

# 4. 前端同步与格式检查（若改动了 ui/）
(cd ui && npm ci && npm run build)
git diff --check
```
