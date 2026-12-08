# 系统架构与详细设计文档 (Design Document)

> 本文档面向研发与维护人员，描述 `sxd-auto` 完成 Phase 0~4 工程化重构、三层会话韧性架构（[ADR-0016](./adr/0016-three-layer-session-resilience-and-strict-tmpbuff-chain.md)）、`0/6` 功能探针前置门控以及 2026 官方静态字典重建后的整体架构、核心状态机、并发模型、协议与调度原语以及扩展规范。

---

## 1. 系统总体架构

`sxd-auto` 采用**单进程多角色隔离架构**：每个配置的角色在进程内拥有独立的网络长连接会话（`RoleSession`）与独立的事件驱动调度器（`RoleScheduler`），共享只读的官方静态数据字典仓储（`data/gamedata.db`）、问答引擎（`qa.Engine`）与内嵌 Web 管理面（`web.Server`）。

![sxd-auto 系统总体架构图](assets/architecture.svg)

### 1.1 核心设计原则
1. **单角色故障隔离**：每个角色独立持有 `RoleSession`、`RoleScheduler`、`sessionGovernor` 与 `DropTracker`，任一区服断线、超时或静默丢包不会阻塞或污染其他区服。
2. **零外部运行时依赖**：前端静态资源通过 `go:embed` 编入二进制，SQLite 使用纯 Go 驱动挂载 `data/gamedata.db`，单二进制即可部署。
3. **协议精确对齐与回包解析铁律（ADR-0015）**：严禁以“未超时”判定业务成功，所有业务请求必须解析结果码并按失败语义驱动熔断/冷却。
4. **元宝安全红线**：自动化默认只消耗免费次数、铜钱、道缘等常规资源；所有涉及元宝的入口（清冷却、买次数、高级抽奖、元宝培养等）默认禁止调用。
5. **三层会话韧性与功能探针前置（ADR-0016）**：传输层严格对齐官方 `Main.swf` 单调 `tmpBuff` 尾链、官方 `0/22` 心跳与子会话隔离；业务层优先依托 `0/6` 批量功能缓存、本地静态字典与只读状态查询前置判定开放与前置条件，杜绝盲发业务包触发服务端静默丢包（`context deadline exceeded`）。

---

## 2. 分层模块职责

### 2.1 网络会话与传输层 (`internal/client` + `internal/platform`)
经过职责拆分与三层会话韧性加固后，`internal/client` 按「传输层 / 会话状态机 / 尾链与治理 / 派生子会话 / 观测指标 / 领域封装」清晰分层：

| 文件 | 核心职责 |
| :--- | :--- |
| [transport.go](../internal/client/transport.go) | 单代 TCP 连接传输对象 `connTransport`：独占 `net.Conn`、写锁与 10s 写超时（写错/超时立即断链防帧错乱）、16KB `bufio.Reader` 读循环、本代 `pendingCalls` 路由表与连接级 `ctx/cancel`；断线时整对象销毁并排空等待通道，从结构上杜绝跨连接串包 |
| [session.go](../internal/client/session.go) | `RoleSession` 生命周期状态机（`Disconnected`/`Connecting`/`Authenticating`/`Active`/`Reconnecting`/`Closed`）、`AwaitActive` 事件等待、`cfgMu` 并发安全配置快照与串行换票、官方 `0/22` 周期保活与服务端 `0/75` 异步探针响应、限频主动重建（`EnsureFreshConnection` + `HealthySessionAge (3m)` + 可取消 `ctxMutex` + `1.5s` 网关释放缓冲 + 90s 强制重建合并窗口，剧情副本经 `EnsureFreshConnectionForce` 绕过）、幂等 `finalize`、`Close`/`onBeforeClose` 离城时序、`90s` `0/6` 半开僵尸连接活性探针（`StaleProbeInterval`）与回包回调 panic 隔离 |
| [child_session.go](../internal/client/child_session.go) | 统一派生子会话工厂 `openChildSession(lifeCtx, waitCtx, ...)`：分离生命周期上下文与激活等待超时，统一处理 `AwaitActive`、失败回收并强制设置 `StaleProbeInterval = -1` 禁用主服心跳与半开探针，避免污染子 Socket 独立 `tmpBuff` |
| [prevact.go](../internal/client/prevact.go) | 并发安全的 `PrevActChain` 状态机：在 `writeLocked` 内严格按 `Main.swf` 规则单调推进 `tmpBuff`（`lastSent`），绝不因超时回退 `lastAck` 或被 `lastRx` 覆写；维护最近 32 条收包环形诊断缓冲供排障溯源 |
| [player_functions.go](../internal/client/player_functions.go) | `0/6 get_player_function` 批量功能开放探针与会话内缓存：30 分钟 TTL、角色升级（`functionLevel` 变化）自动失效、刷新超时沿用旧缓存并进入 2 分钟退避、冷启动超时 30 秒退避防请求风暴（重连自动清空），并提供零发包只读查询 `CachedFunctionOpen(functionID)` |
| [governor.go](../internal/client/governor.go) / [context_ledger.go](../internal/client/context_ledger.go) | 按例程共享会话治理与上下文账本：`sessionGovernor` 记账各例程静默丢包、上下文重建与控制面调用并在超限时自动隔离（`RoutineHealth()` 可观测）；`contextLedger` 记录近期模块切换与调用归因 |
| [metrics.go](../internal/client/metrics.go) | 线程安全连接健康度快照 `SessionMetrics`（连接代数、存活/收包间隔、被动断线、主动重建、握手失败、半开探针、跨服保活状态、上下文切换与隔离例程数及最近断线原因），供 Web `/api/roles` 透出 |
| [player_state.go](../internal/client/player_state.go) | `PlayerState` 资产快照、下行属性推送解析（`update_player_data`）、`FetchLatestPlayerInfo` 与 `SyncQuests` |
| [gateway_auth.go](../internal/client/gateway_auth.go) | `DefaultGatewayAuthenticator` 四步登录握手与全量角色资产初始化；严格等待 `0/0` 登录回包后再发 `0/72 -> 0/99 -> 165/0 -> 0/2`，监听连接级 `connCtx` 实现握手 EOF 秒级快速失败 |
| [town_practice.go](../internal/client/town_practice.go) | 主城切换（`EnterTown`/`ReturnToTown`）与城镇打坐练功协议封装；带参 `1/0` 同时作为 Layer-3 连接活性轻探测原语 |
| [beelzebub_session.go](../internal/client/beelzebub_session.go) / [beelzebub_trials.go](../internal/client/beelzebub_trials.go) | 魔王试炼（Mod 57）会话封装、组队与自动挑战编排 |
| [tower_actions.go](../internal/client/tower_actions.go) | 六道轮回塔（Mod 32）与背包物品出售封装 |
| [cross_server.go](../internal/client/cross_server.go) / [saint_area.go](../internal/client/saint_area.go) / [sect_town.go](../internal/client/sect_town.go) / [server_chat_room.go](../internal/client/server_chat_room.go) | 仙界常驻保活辅助连接（`94/0` + `6/12`，不进城，抵御 5 分钟墙钟扫描回收；建连采用「锁外 I/O + 提交前代际校验」两阶段，不阻塞主服重连/关闭/观测；主服存活满 `CrossKeepaliveMinMainAge (25s)` 后尽快建立/恢复，重连恢复统一归因至 `cross_keepalive`）、仙界城镇（`onBeforeClose` 发送 `95/2 leave_town`，`onAfterClose` 同步短超时恢复常驻辅助连接）、圣域（含 `sa_dragon_area` Module 362）、仙盟城镇（含 `572/1 SectMainInfo`）与独立聊天服子会话 |
| [mock_server.go](../internal/client/mock_server.go) | 供离线调试、沙箱与单元测试使用的虚拟协议服务端 `runMockGameServer` 与严格 `tmpBuff` / 上下文预算模型 `MockContextBudget` |
| [cache.go](../internal/platform/cache.go) | `TicketCache` 按 `platform:username` 维度的账号级换票门闩（`accountLoginGate`）与最小换票间隔（默认 3s）：不同账号并发换票互不阻塞，同账号多区服运行期严格串行防互顶 |

#### 2.1.1 共享会话治理与三层韧性架构（ADR-0016）

同一角色所有玩法共享一条主服 TCP 连接。官方 `Main.swf` 反汇编与对照探针已证实，历史上重型玩法在长连接上突发不可逆丢包，主因并非服务端 30 秒老化窗口，而是破坏 `tmpBuff` 连续性的畸形报文（如裸 `0/75` 心跳、裸 `96/0`、回退 `lastAck`、过期显式尾链、8B 双尾封包）以及跨模块高频切换耗尽上下文。系统按三层架构收口：

- **Layer-1 传输层严格不变量**：所有主服与派生子会话严格维护单调 `tmpBuff=lastSent`；仅以 `0/22` 周期保活并异步回复服务端 `0/75`；子会话禁用主服心跳与半开探针；`0/0` 回包前严禁抢发 `0/72`。
- **Layer-2 控制面能力隔离与治理**：
  - 业务例程禁止直接调用 `FetchCrossServerCredentials` / `SendRaw` / `SendVerbatim` / `ReconnectNow` / `EnsureCrossSessionAlive` / `SetLastActionID` / `MarkDirty` / `EnterTownWithAnchor` / `BuildPlayerHeartbeatPacket` / `PrevActExplicit`；跨服统一走 `OpenCrossServerSession(WithTimeout)`（由 `TestRoutinesDoNotBypassControlPlane` 静态守护）。
  - 禁止玩法入口按 `10s`/`30s`/`60s`/`3m` 主动拆毁健康长连接（由 `TestRoutinesNoProactiveShortWindowRebuild` 静态守护）。
  - `sessionGovernor` 按例程记账静默丢包、上下文重建与 `96/0` 调用，超限自动隔离异常例程，调度器跳过隔离任务；`contextLedger` 输出归因上下文；指标透出 `context_switches` / `control_plane_calls` / `quarantined_routines`。
  - `BaseRoutine.ContextKey()` 声明业务上下文，调度器在同优先级就绪任务中优先选择相同 `ContextKey`，减少跨模块切换；高风险新玩法通过 `scheduler.canary_routines` + `role.canary` 灰度放量。
- **Layer-3 轻恢复优先阶梯与功能探针前置**：
  - 业务执行前优先通过 `IsFunctionOpen` / `CachedFunctionOpen`（`0/6` 批量功能缓存）、字典字段过滤（如 `Missions.Type == 0`）或状态面板（如 `572/1 SectMainInfo.AllianceID`）确认前置条件，避免对未开放或不支持的模块盲发写请求。
  - 只读面板偶发超时时，优先以 `ReturnToTown (1/0)` 验证共享连接活性；若 `1/0` 正常则仅做原地重试或例程冷却，严禁拆毁健康共享会话；仅当 `1/0` 也失活且连接年龄超过 `HealthySessionAge (3m)` 时才限频重建。
- **CI 静态与矩阵门禁**：`TestNoManualPrevActTailWithPrevActNone`、`TestChildSessionsDisableMainHeartbeatAndStaleProbe`、`TestRoleSession_StrictServerTmpBuffContract` 与 `TestRoutineContextBudgetMatrix`（开启 `MockContextBudget{StrictTmpBuff: true}`）在 CI 中持续守护全量例程。

### 2.2 协议编解码与严格 `tmpBuff` 尾链状态机 (`internal/protocol` + `internal/client/prevact.go`)
1. **帧格式与流式解压**：
   - 物理帧固定 8 字节大端头：`[4B Length][2B ModuleID][2B ActionID]` + 变长 Payload。
   - 下行 Payload 若首字节为 `0x78`（zlib CMF 魔数），由 `DecompressPayloadIfNeeded` 自动尝试透明解压，解压失败时安全降级为原始字节。
2. **统一 `PrevActMode` 契约**（[packet.go](../internal/protocol/packet.go)）：
   - 单条 TCP 连接上除首包（如主服 `0/0`、跨服 `94/0`、圣域 `293/0`、聊天室 `336/12`、宗门 `575/2`）为 0 字节尾链外，**之后每条 C2S 封包都必须在末尾携带恰好 4 字节大端序上一条已发送 `ActionID`（`tmpBuff` / `lastSent`）**。
   - `PrevActNone`：构造器仅写入纯业务参数，由传输层 `StampPayload` 自动在末尾追加 4 字节 `lastSent`（严禁手工写入 4B `prevAct` 却声明 `PrevActNone` 造成 8B 双尾毒丸，由 `TestNoManualPrevActTailWithPrevActNone` 静态拦截）。
   - `PrevActAutoBusiness`：构造器通过 `NewPacketWithAutoPrevActTail` / `NewPacketWithAutoPrevAct` 预留 4 字节尾链占位，发送瞬间在 `writeLocked` 内原子覆写为最新 `lastSent`。
   - `PrevActExplicit`：**仅限单测与离线诊断探针**显式指定 4 字节锚点，生产例程禁止构造过期显式锚点（由 `TestAllPrevActBuildersDeclareMode` 与 `TestRoutinesDoNotBypassControlPlane` 双重守护）。
3. **单调尾链推进与单次安全重试**：
   - 主服周期保活统一发送 `0/22 server_time`（自动携带并推进 4 字节 `tmpBuff`）；官方客户端从不主动发送 `0/75`，仅在收到服务端下发 `0/75` 时异步回复 `0/22`；服务端异步推送不污染 `lastSent`。
   - 单次业务请求超时或被静默丢弃时，服务端仍已将期望 `tmpBuff` 推进至该已发送 `ActionID`；因此 `RecordSent` 无条件单调推进 `lastSent`，**严禁**回退 `lastAck` 或以 `lastRx` / `SetLastActionID` 覆写尾链；`MarkDirty()` 仅用于诊断观测。
   - `CallWithPrevActResync` 仅在 `context.DeadlineExceeded` 且父上下文未取消时，使用当前最新单调 `tmpBuff` 重试一次；遇到断线/关闭/取消直接透传错误。
4. **模块化协议文件**：协议层按游戏模块独立拆分（`function_open.go`、`online_gift.go`、`jieyuan_box.go`、`st_union.go`、`caravan.go`、`demon_tower.go`、`treasure_house.go`、`bailian.go`、`partner_practice.go`、`era_creation.go`、`cultivation_card.go` 等），全目录无超千行巨文件。

### 2.3 事件驱动调度器与横切中间件 (`internal/scheduler`)
```mermaid
stateDiagram-v2
    [*] --> Idle: 计算最近到期任务 wait
    Idle --> Picking: Timer 到期 / wakeCh 唤醒
    Picking --> SessionCheck: 选取最高优先级就绪任务 (ContextKey 亲和 + 跳过隔离)
    SessionCheck --> Idle: 会话未激活 (AwaitActive 等待)
    SessionCheck --> Middleware: 会话 Active
    Middleware --> Execute: 0/6 缓存优先 FunctionID 门禁 + 注入 DropTracker
    Execute --> PostTown: defer WithReturnToTown()
    PostTown --> Classify: 错误语义分类
    Classify --> Cooling: CooldownError / ErrAttemptsExhausted / ErrBagFull
    Classify --> ShortRetry: ErrNotConnected (90s)
    Classify --> SilentBackoff: DeadlineExceeded (连续 3 次 → min(次日 00:05, 6h))
    Classify --> Done: nil (清零该任务丢包计数)
    Cooling --> Idle
    ShortRetry --> Idle
    SilentBackoff --> Idle
    Done --> Idle
```

- **零忙轮询事件驱动与上下文亲和**（[scheduler.go](../internal/scheduler/scheduler.go)）：`pickNextReadyOrWait()` 在锁内过滤被 `sessionGovernor` 隔离的任务，按优先级与 `ContextKey` 亲和度选出下一个可执行项或精确等待时长，通过 `time.NewTimer(wait)` 休眠；会话未激活时直接阻塞在事件驱动的 `session.AwaitActive(ctx)`（零轮询、重连恢复瞬间拉起）；`Register`、`SetRoutineEnabled(..., true)`、`TriggerBatch` 通过非阻塞 `wakeCh` 立即唤醒调度循环。
- **语义化优先级阶段**（[routine.go](../internal/scheduler/routine.go)）：禁止魔数优先级，统一使用 `PhasePriority(phase, offset)`：
  - `PhaseSystem (500)`：系统维护与首包上下文极敏感任务（`jieyuan_box` 520 结缘宝箱需保持 `232/30` 首包顺序、`cross_keepalive` 510 常驻跨服保活）
  - `PhaseTownSensitive (420)`：对城镇上下文极敏感的玩法（天帝宝库、灵域猎妖）
  - `PhaseEarlyBattle (350)`：长会话后段易丢包的战斗/养成（五行天宫、无量劫海、飞升、魔界远征、无尽洞天等）
  - `PhaseCoreLoop (300)`：核心体力与循环链路，严格分层为 **主支线/精英首通推图 `dungeon` (300) > 通天塔 `tong_tian_tower` (290) > 精英副本扫荡 `dungeon_sweep` (280)**
  - `PhaseEarlyWindow (200)`：早间敏感窗口任务
  - `PhaseHighPriority (100)` / `PhaseStandard (50)` / `PhaseCleanup (10)`：常规日常（含圣域无尽龙域 `sa_dragon_area`）与收尾清理
- **声明式横切选项**：
  - `WithReturnToTown(timeout...)`：玩法退出时自动回城，避免战斗场景残留污染后续玩法；
  - `WithFunctionID(id)`：优先零发包查询 `session.CachedFunctionOpen(id)`（已由 `0/6` 缓存确认开放时直接放行，避开不可靠的 `0/69` 单功能探测）；缓存未命中时再回退 `CheckFunctionOpen (0/69)`；
  - `WithSilentDropPolicy(threshold, retry)`：定制静默丢包退避阈值与短重试周期。
- **实例隔离 `DropTracker`**（[dropbackoff.go](../internal/scheduler/dropbackoff.go)）：每个 `RoleScheduler` 独立持有 `drops *DropTracker` 并通过 `WithDropTracker(ctx, drops)` 注入上下文；玩法侧统一使用 `HandleSilentDropCtx` / `ResetSilentDropsCtx` / `NoteSilentDropCtx` / `SilentDropCountCtx`，彻底消除进程级全局状态串扰。

### 2.4 玩法调用原语与 7 大领域包 (`internal/routines`)
- **统一调用原语**（[caller.go](../internal/routines/kit/caller.go)）：
  - `kit.NewCaller(ctx, session, defaultTimeout)` 统一管理超时上下文并保留 `LastErr()`；
  - `caller.AbortErr()` 与 `kit.IsAbortErr(err)` 将 `ErrNotConnected`、`ErrSessionClosed`、`context.Canceled` 统一识别为必须立即中止本轮的终止错误，防止断线被误当静默丢包吞掉；
  - `kit.Sleep(ctx, d)` 取代裸 `time.Sleep`，支持 `SIGINT` 毫秒级退出；
  - `kit.WithTimeoutOverride(ctx, d)` 允许单测将 8~45 秒业务超时压缩到毫秒级。
- **7 大领域包与注册工厂**（[registry.go](../internal/routines/registry.go)）：
  - `daily`（31 项）、`dungeon`（13 项，含 `dungeon` / `tong_tian_tower` / `dungeon_sweep` 与圣域无尽龙域 `sa_dragon_area`）、`farming`（7 项）、`minigame`（36 项）、`pvp`（9 项）、`social`（26 项）、`system`（1 项：`cross_keepalive`），共 **123 个例程**，全部按单玩法/单业务域拆分为内聚文件。

### 2.5 官方静态数据层 (`data/gamedata.db`)、自动构建管线与题库 (`internal/qa`)
- `internal/dictionary` 以只读模式挂载 `data/gamedata.db`（带进程级 `Default()` 共享与热点表内存缓存），作为全系统唯一的官方 SWF 静态数据层：为主线推图（任务/NPC/关卡锁/怪物编队）、精英扫荡与背包清理（`item`、`Missions.MissionType`）、宗师修行（`roletype`）、功能开放元数据（`functions`）、天帝宝库自选大奖（`wishpoolaward`）、NPC 结交问答（`NPCQuest`）、魔王试炼 Boss 元数据（`beelzebub_boss`）及主角法相祈愿奖励（`faxiang_pray_award`）提供统一查询，彻底消除了代码中散落的 SWF 硬编码补丁。
- [rebuild_dict.py](../scripts/rebuild_dict.py) 内建纯 Python AVM2 DoABC 字节码求值器，可按官方 CDN `cur_ver` 自动下载最新 `Index.swf` / `Main.swf` / `templet.swf` 并**从零构建**全部 35 张官方静态表（当前对齐 `2026112001`，共 20,126 行），同时写入 `_rebuild_meta` 追踪版本。
- `internal/qa` 启动时预加载 5,719 道题库，服务仙旅奇缘与金榜题名自动答题。

---

## 3. 工程质量与扩展约定

新增玩法或协议时必须遵守：
1. **协议层**：明确声明 `PrevActMode`（禁止手工写 4B 尾链仍返回 `PrevActNone`），解析器先校验结果码再读业务字段（ADR-0015 / ADR-0016）；
2. **探针前置与会话安全**：发业务包前优先使用 `IsFunctionOpen` / `CachedFunctionOpen`（`0/6` 缓存）或只读元数据确认开放与前置条件，禁止以业务超时探测未开放功能，禁止入口短窗口主动拆链，禁止吞掉功能探测错误；
3. **玩法层**：使用 `kit.NewCaller` + `kit.Sleep` + `PhasePriority` + `*Ctx` 丢包接口；战斗/跨场景玩法声明 `scheduler.WithReturnToTown()`；
4. **测试层**：覆盖成功路径、至少一个失败码路径及超时/未开放冷却路径，通过 `go vet ./...` 与 `go test -race ./...`（含 `TestRoutineContextBudgetMatrix` 严格 `tmpBuff` 矩阵门禁）；
5. **逆向探针**：统一存放于 `test/probes/`，首行强制声明 `//go:build probe`，禁止硬编码真实凭据（ADR-0013）。
