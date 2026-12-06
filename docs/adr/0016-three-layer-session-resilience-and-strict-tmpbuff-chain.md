# 16. 三层会话韧性架构、严格 `tmpBuff` 尾链与丢包六态分诊规范

日期: 2026-12-07

## 状态

已通过 (Accepted)

> _提示：本决策以官方 `Main.swf` 反汇编（`com:DataBase.netCall`、`com.haloer.data:ClientSocket.sendData`、`com:View.afterGetPlayerInfo`、`com.views:LoginView`）及控制变量实机探针（`test/probes/probe_server_drop_mechanics_live.go`）为基准事实，正式替代早期文档中关于“30 秒会话健康窗必须主动重建”“超时 `MarkDirty` 回退 `lastAck`”“客户端主动发 `0/75` 心跳”“登录 `0/0` 后抢发 `0/72`”以及“96/0 单次必然耗尽上下文”的过渡性推论。_

## 上下文 (Context)

长期以来，重型玩法（无量劫海、悬空灌注、魔界远征、五行天宫、无尽洞天、灵域猎妖、六道轮回等）在长连接运行 30 秒至 4 分钟后频繁出现静默丢包，旧实现被迫在 13 个重型例程入口执行 10s/30s/3m 主动拆链重建，带来频繁断线、跨服辅助会话被拆与握手碰撞。

对官方 `Main.swf` 的 AVM2 反汇编与实机对照探针揭示了全部根因：

1. **严格单调 `tmpBuff` 尾链与不可逆污染锁存**：官方客户端在每条独立 TCP Socket 上维护 4 字节 `tmpBuff`。仅连接首包（`0/0`、`94/0`、`293/0`、`336/12`、`575/2`）不带尾链；首包发出后，本连接**之后每一条 C2S 封包无例外在载荷末尾附加恰好 4 字节上一条已发送 `ActionID`（`lastSent`）**，并在发包后立即单调推进 `lastSent`。服务端只要收到任意 1 条缺失尾链、错位尾链或 8 字节双尾的封包，就会对该 TCP 连接置位**不可逆污染锁存**——此后空参只读看似还能回包，但所有带参/敏感调用（`853/2`、`357/0`、`2/107` 等）在本连接上永久静默丢弃，任何 `Resync` 都无法在同连接恢复。
2. **超时回退 `lastAck` 反而制造污染**：当某请求因功能未开放、关卡未解锁等业务原因被服务端静默忽略时，服务端仍会把期望 `tmpBuff` 推进到该已发 ActionID。客户端若在超时后 `MarkDirty` 回退至 `lastAck` 或覆写 `lastRx`（含服务端推送），会立即触发上述不可逆锁存。
3. **客户端主动发 `0/75` 与 `0/0` 前抢发 `0/72`**：官方客户端从不主动发送 `0/75`（`0/75` 是服务端下发的心跳探针，客户端仅在其回调中回复 `0/22 server_time`）；且登录必须等 `0/0` 认证回包完成后才发送 `0/72`，在慢认证区服（如 `s0` ~830–930ms）抢发 `0/72` 会导致网关在 5 秒后直接关闭连接（`ErrLoginHandshakeClosed`）。
4. **单点业务丢包误拆健康连接**：在严格 `tmpBuff` 下，单模块业务丢包不会污染连接；但旧例程在 `669/1` 结算窗或未解锁 `4/1` 超时后直接调用 `EnsureFreshConnection`，无谓拆毁完全健康的共享会话。

## 架构决策 (Decision)

确立**三层会话韧性架构（Three-Layer Session Resilience）**、**静默丢包六态分诊（Silent-Drop Mode Taxonomy）**与对应的**开发/测试/CI 强制门禁**。

### 1. 三层会话职责与边界

| 层 | 负责什么 | 强制设计规则与触发动作 |
| :--- | :--- | :--- |
| **传输层 (Transport)** | TCP 物理连通性、握手时序、官方保活与多 Socket 隔离 | 1. 仅在 `EOF` / 写失败 / 半开探针失败时重连，禁止因单业务超时直接拆 TCP；<br>2. 严格遵循 `0/0` 回包后再发 `0/72 -> 0/99 -> 165/0 -> 0/2`，严禁未鉴权前抢发 `0/72`；<br>3. 主服保活统一使用 `0/22`（带 4B `tmpBuff`）并异步响应服务端 `0/75` 推送回 `0/22`，严禁客户端主动发 `0/75`；<br>4. 所有派生子会话（跨服 / 圣域 / 宗门 / 聊天室）在 `openChildSession` 强制关闭主服心跳与半开探针（`HeartbeatInterval = -1`、`StaleProbeInterval = -1`）；<br>5. 主服存活满 `CrossKeepaliveMinMainAge (25s)` 后尽快建立 login-only 跨服辅助常驻，跨过每 5 分钟墙钟扫描点。 |
| **尾链层 (Tail-Chain Prevention)** | 保证单连接 `tmpBuff` **零失步（预防层而非事后修补层）** | 1. `PrevActChain` 在 `writeLocked` 内原子维护 `hasSent` 与单调 `lastSent`：首包 0B 尾，后续每一包无例外携带恰好 4B `lastSent`（`PrevActAutoBusiness` 覆盖末 4B、`PrevActNone` 自动追加 4B），发送后立即单调推进；<br>2. 超时/静默丢包**严禁回退 `lastAck`**，严禁用 `lastRx` 或 `SetLastActionID` 篡改尾链；<br>3. 协议构造器严禁手工写入 4B `prevAct` 后仍返回 `PrevActNone`（会导致 8B 双尾毒丸）；<br>4. 生产业务例程严禁使用 `PrevActExplicit` / `SendVerbatim` / `EnterTownWithAnchor` / `SetLastActionID` / `MarkDirty`。 |
| **服务端上下文层 (Server Context)** | 场景/模块前置状态修复与限频共享重建兜底 | 1. 重型玩法直接复用健康长连接，**严禁按 10s/30s/3m 入口主动拆链**；<br>2. 发生单点无回包时，必须按三级递进恢复：**先调用 `ReturnToTown (1/0)`**（带参 40ms 既复位城镇场景又验证连接活性）→ 若 `1/0` 成功则仅原地重试一次目标查询，仍无回包按 Mode-2 例程级冷却退避（**严禁拆毁健康连接**）→ **仅当 `1/0` 也失败且会话年龄超过 `HealthySessionAge (3m)` 时**，才作为最后手段申请全局限频共享重建；<br>3. 触发共享重建前先调用 `suspendCrossSession()` 关闭辅助连接再拆主服 TCP；<br>4. 写/战斗调用前必须做好原生前置探测（`0/6`、`0/69`、`4/0 get_sections` 未解锁拦截），禁止明知未开放/未解锁仍盲发写包。 |

### 2. 服务端 6 种丢包 / 断链模式与标准恢复矩阵

| 模式 | 判定特征 | 标准恢复与预防策略 |
| :--- | :--- | :--- |
| **Mode 1：尾链污染不可逆锁存** | 发出缺失/错位/双尾封包后，空参读偶有回包，带参 `1/0`、`2/107`、`357/0`、`853/2` 全部永久无回包 | 预防为主（尾链层零失步）；一旦发生（`1/0` 探活失败）仅能走 Layer-3 限频共享重建 |
| **Mode 2：单动作业务条件不满足** | 未开放功能、未解锁关卡、账号限制、午夜结算窗等单点无回包，但 `1/0` / 其它模块 100% 正常 | 前置原生探测拦截 + 绝不回退 `lastAck` + 绝不拆连接 + 例程级语义冷却退避 |
| **Mode 3：场景 / 模块种子缺失或突发过密** | 战斗后未回城或缺少前置面板种子导致写动作无回包，回城/补种子后恢复 | `ReturnToTown (1/0)` + 模块种子 + 发包节奏控制（`>=200ms`），无需重建 TCP |
| **Mode 4：多 Socket 路由或子会话保活污染** | 跨服/圣域/宗门/聊天室协议发错链路或混入主服心跳/探针 | 统一走独立子会话与 `openChildSession`，独立 `tmpBuff` 且禁主服心跳/探针 |
| **Mode 5：重战斗慢计算或服务端瞬时卡顿** | 85KB–123KB 大战报或零点结算服务端卡顿延迟回包 | 给足单次超时预算；非幂等写超时先只读核对状态再决定；确认连接失活（`1/0` 失败）再限频重建 |
| **Mode 6：传输层 EOF / 5 分钟墙钟扫描 / 握手抢发踢线** | 底层 `EOF`、未常驻辅助连接撞上 `:X0:33`/`:X5:33` 扫描点、或 `0/0` 未回包前发 `0/72` 触发 5s 断链 | 禁止抢发 `0/72` + 25s 建立 login-only 跨服常驻 + 仅真实传输断链走退避换票重连 |

### 3. 强制测试与 CI 门禁标准

为防止后续开发或重构无意破坏上述规则，以下检查作为强制 CI 门禁持续运行（`go test -race ./...`）：

1. **协议层防双尾静态门禁（[prevact_contract_test.go](../../internal/protocol/prevact_contract_test.go)）**：
   - `TestAllPrevActBuildersDeclareMode`：所有带 `prevAct` 形参的 Builder 必须显式声明尾链模式；
   - `TestNoManualPrevActTailWithPrevActNone`：AST 扫描全部 `internal/protocol/*.go` 中的 `Build*` 函数——任何在函数体内手工写入 `PrevAct`/`prevAct`/`prevAction*` 尾链字节的构造器，绝不能返回隐式 `PrevActNone`（杜绝 8B 双尾毒丸）。
2. **业务例程控制面与会话层静态门禁（[contract_internal_test.go](../../internal/routines/contract_internal_test.go)）**：
   - `TestRoutinesDoNotBypassControlPlane`：禁止生产例程调用 `FetchCrossServerCredentials`、`ActionIDStcLoginGetInfo`、`OpenCrossServerSessionWithInfo`、`SendRaw`、`ReconnectNow`、`EnsureCrossSessionAlive`（`system/cross_keepalive.go` 除外），**并新增禁止** `SetLastActionID`、`BuildPlayerHeartbeatPacket`、`ActionIDPlayerHeartbeat`、`ActionHeartbeat`、`SendVerbatim`、`EnterTownWithAnchor`、`PrevActExplicit`、`NewPacketWithExplicitPrevAct`、`NewPacketWithExplicitPrevActTail`、`MarkDirty`；
   - `TestRoutinesNoProactiveShortWindowRebuild`：AST 扫描全部 `EnsureFreshConnection` 调用，严禁传入任何非 `0` 且非 `client.HealthySessionAge` 的短窗口时长（杜绝 10s/30s/60s 主动拆链回潮）。
3. **传输层、子会话与严格 `tmpBuff` 行为门禁（[session_layer_contract_test.go](../../internal/client/session_layer_contract_test.go) & [gateway_handshake_test.go](../../internal/client/gateway_handshake_test.go)）**：
   - `TestGatewayHandshake_NoPrematureStep1BeforeLoginAck`：守护 `0/0` 未回包前绝不提前发 `0/72`；
   - `TestChildSessionsDisableMainHeartbeatAndStaleProbe`：验证 `openChildSession` 强制关闭主服心跳与半开探针；
   - `TestRoleSession_StrictServerTmpBuffContract`：端到端模拟严格 `Main.swf` 不可逆污染锁存服务端，覆盖握手、`0/22` 心跳、`0/75` 推送回复、Mode-2 静默丢包、`CallWithPrevActResync` 与重型敏感调用，断言 0 尾链错位、0 连接污染。
4. **全量 121 例程严格 `tmpBuff` 矩阵门禁（[context_matrix_test.go](../../internal/routines/context_matrix_test.go) & [mock_server.go](../../internal/client/mock_server.go)）**：
   - `MockContextBudget.StrictTmpBuff` 对所有已注册例程的每一条出站封包执行实时 `tmpBuff` 连续性校验与禁止客户端主动 `0/75` 校验，任何新老玩法违规立即在 `TestRoutineContextBudgetMatrix` 阻断合并。
5. **新功能与改动上线前实机验证准则**：
   - 涉及传输层、尾链层、跨服会话或重型玩法修改时，必须以只读探针（`test/probes/probe_server_drop_mechanics_live.go`，0 元宝消耗）与多轮真机 `cmd/server` 联跑验证（覆盖至少 1 次 5 分钟墙钟扫描点 `:X0:33`/`:X5:33`，确认 0 `ERROR`、0 隔离、0 主动 30s 重建与重型玩法长连接零丢包）。

## 结果与影响 (Consequences)

### 正向收益

- 重型玩法彻底告别 30s 窗口自毁重建，单条主服连接可稳定跨越多轮 5 分钟墙钟扫描点与午夜重置（实机 5 轮验证单连接 6–7 分钟零断线零丢包）；
- 所有协议构造器、例程与子会话规则均由 AST 静态测试 + 严格 `tmpBuff` Mock 矩阵测试在 CI 自动守护，后续开发无法静默破坏；
- Mode-2 单点业务丢包与 Mode-1/Mode-6 连接异常彻底解耦，大幅降低重连抖动与平台换票频率。

### 潜在代价

- 新增协议构造器若需要透传特殊尾链测试，必须通过 `test/probes/` 或 `*_test.go` 验证，不得在 `internal/routines/` 生产代码中绕过会话层尾链；
- 涉及服务端新模块的异常丢包排查时，需先按六态分诊表定位归属层，再用只读探针取证，不得再以“加一个 30 秒主动重连”掩盖根因。
