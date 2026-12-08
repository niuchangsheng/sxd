# 玩法子系统与自动化规则规范白皮书 (Routine Specification)

> [!NOTE]
> 本白皮书全面对齐原版 `pieb.ini` 与 `01.ini` 的调度逻辑，定义七大领域包（`activity`, `daily`, `dungeon`, `farming`, `minigame`, `pvp`, `social`）中具体玩法的状态机生命周期、前置卫语句检查、发包时序与语义智能熔断契约。

---

## 一、 领域包与玩法架构映射矩阵

```mermaid
flowchart TD
    Scheduler["事件驱动复合调度器 (RoleScheduler)<br/>Cron 批处理 + Loop 短自驱 + 拟人防封抖动管道"]

    subgraph 七大领域玩法包 ["Domain Routine Subpackages"]
        Activity["限时与周期活动域 (activity)<br/>天帝宝库 / 限时活动 / 节日与周期福利"]
        Daily["日常活跃域 (daily)<br/>签到 / 活跃小助手 / 邮件 / VIP俸禄 / 命格 / 装备强化"]
        Dungeon["关卡挑战域 (dungeon)<br/>体力扫荡 / 六道轮回 / 伏魔塔 / 轮回塔 / 练功房"]
        Farming["农场养成域 (farming)<br/>药园种植 / 作物收获 / 经验树定向灌注 / 飞升养成"]
        Minigame["趣味博弈域 (minigame)<br/>吉星高照 / 灵猴答题 / 仙履奇缘权重决策 / 叶公好龙"]
        PVP["竞技对抗域 (pvp)<br/>本服竞技场 / 仙界跨服竞技 / 圣域与跨服争霸"]
        Social["社交与帮派域 (social)<br/>壶中界8大祝福 / NPC结交 / 仙盟神兽 / 圣盟祭祀 / 取经"]
    end

    Scheduler --> Activity
    Scheduler --> Daily
    Scheduler --> Dungeon
    Scheduler --> Farming
    Scheduler --> Minigame
    Scheduler --> PVP
    Scheduler --> Social
```

| 领域包名称 | 对应目录 | 覆盖原版 `pieb.ini` / 扩展玩法模块 | 调度类型 | 优先级阶段 |
| :--- | :--- | :--- | :--- | :--- |
| **`activity`** | `internal/routines/activity` | 限时周期活动、天帝宝库自选大奖与节庆福利 | `ScheduleCron` | Standard / Low |
| **`daily`** | `internal/routines/daily` | `[日常]` 签到、小助手、邮件、VIP俸禄、称号、命格 | `ScheduleCron` (00:00, 06:02) | High / Normal |
| **`dungeon`** | `internal/routines/dungeon` | `[动作] 扫荡`、`[01.ini 扫荡]`、六道/伏魔/轮回塔 | `ScheduleLoop` (30m 周期) / `ScheduleCron` | Normal |
| **`farming`** | `internal/routines/farming` | `[农场]` 土地种植、作物收获、伙伴灌注、灵宠/飞升养成 | `ScheduleLoop` (15m 周期) / `ScheduleCron` | Normal |
| **`minigame`** | `internal/routines/minigame` | `[日常] 吉星高照`、`[01.ini 仙履奇缘]`、灵猴问答 | `ScheduleCron` (12:00, 18:01) | Normal / Low |
| **`pvp`** | `internal/routines/pvp` | `[日常] 本服竞技场`、`[圣域竞技]`、`[神魔大战]` | `ScheduleCron` (12:00, 20:01) | Normal |
| **`social`** | `internal/routines/social` | `[壶中界]`、`[仙盟]`、`[圣盟]`、`[结婚]`、`[取经]` | `ScheduleCron` (08:02, 22:01) | High / Normal |

---

## 二、 核心任务状态机与生命周期标准

所有日常活动任务必须严格遵循统一的状态机流转，禁止跳过前置卫语句检查：

```mermaid
stateDiagram-v2
    [*] --> 待调度
    待调度 --> 前置卫语句检查: 触发时间窗口到达
    
    state 前置卫语句检查 {
        [*] --> 会话检查: session.IsActive()
        会话检查 --> 背包检查: BagCapacity > 0
        背包检查 --> 资源检查: 体力 / 挑战次数 > 0
        资源检查 --> 阻断退出: 资源耗尽
        资源检查 --> 通过: 前置满足
    }

    前置卫语句检查 --> 阻断退出: 触发语义智能熔断
    阻断退出 --> 挂起等待: 熔断至下一恢复窗口 (如次日00:00)
    
    前置卫语句检查 --> 拟人防封抖动: 通过
    拟人防封抖动 --> 构造并发送封包: 注入 1~3s 动态随机延迟
    
    构造并发送封包 --> 响应解析与处理: TCP 接收应答
    
    state 响应解析与处理 {
        [*] --> 成功应答: 扣减本地计数, 更新状态
        [*] --> 业务失败: 次数耗尽 / 等级不足
    }
    
    响应解析与处理 --> 完成: 写入审计日志
    完成 --> [*]
```

### 2.1 语义智能熔断机制 (Semantic Cooling-off)
- **拒绝无谓重试**：当执行中服务端返回特定错误码（例如：`体力不足`、`今日挑战次数已用完`、`等级未达到解锁要求`）时，该 Routine 必须立即进入 **语义智能熔断状态**。
- **自动对齐恢复窗口**：系统将任务挂起至下一个逻辑重置时间点（如次日 `00:00`，或根据体力回复速率计算的具体时刻），而非在短时间内频繁重试消耗带宽与触发防挂检测。
- **定点批量唤醒不得提前拉起语义冷却**：Routine 返回 `CooldownError` / `ErrAttemptsExhausted` / 体力或背包熔断后，调度器记录 `holdUntil`；`TriggerBatch`（`cron_times` 定点批量唤醒）在 `holdUntil` 到期前必须跳过该任务，否则「冷却结束再唤醒」「活动开启后再唤醒」的语义会被盘中重置覆盖（2026-11-16 18:01 魔王试炼 4 小时冷却被 18:01 批量唤醒抹掉、44 分钟后重复请求的实例）。到期后批量唤醒自动恢复，执行成功时清除 `holdUntil`。
- **功能开放与前置条件必须探针前置（防静默丢包）**：发业务请求前必须优先使用 `RoleSession.IsFunctionOpen(functionID)`（底层 `0/6 get_player_function`，会话内缓存 30 分钟、角色升级自动失效、刷新超时沿用旧缓存并进入 2 分钟退避、冷启动超时 30 秒退避防风暴）；调度器中间件 `scheduler.WithFunctionID(id)` 亦优先零发包查询 `CachedFunctionOpen(id)`，仅当缓存冷启动或未命中时才回退 `CheckFunctionOpen`（`0/69`，回包 `119=开放 / 120=未开放`）。业务例程**严禁丢弃 `IsFunctionOpen` 错误**，严禁用“业务请求超时”反推功能未开放；对模块特有的静态/状态约束亦须前置过滤（例如 `dungeon_sweep` 仅向 Module 25 投递 `Missions.MissionType == 0` 普通关卡、`sa_union_worship` 优先读取 `572/1 SectMainInfo.AllianceID` 替代主服必丢包的 `413/4`、`herb_garden` 按 `15/171` 门控新旧药园、`st_union_ritual` 按 `119/145` 门控仙盟与威望、`void_worship` 按 `96` 门控混沌虚空、`jieyuan_box` 零发包复用 `CachedFunctionOpen(140/142)` 并在首次丢包后探测 `0/6`）。
- **静默无回包的边界**：仅当原生探测本身无回包时，才按会话异常记录 `WARN` 并跳过本轮；主服只读探测必须使用独立短超时（见 `SessionConfig.SectQueryTimeout`），不得占用城镇/跨服会话的长超时预算。
- **协议封装必须自带超时**：`RoleSession` 的每个协议封装方法都**不得**以调用方透传的 ctx 直接调用 `s.Call`。Routine 拿到的是调度器上下文（无 deadline），服务端静默丢包时会永久阻塞并冻结该角色的**全部**后续玩法（2026-11-10 叶公好龙 `check_function_open` 事故：调度协程挂死 24 分钟）。业务封装应设置 3~8 秒业务超时；`s.Call` 另对无 deadline 的调用兜底 30 秒，仅作最后防线。
- **连续失败/静默丢包阈值（N 次失败退出）**：同一玩法连续 N 次（默认 3）失败后必须熔断本轮并挂起，禁止把整张目标/关卡列表逐个打一遍。计数**只能在业务动作真正成功时清零**：面板、进度、功能开放等前置探测成功不得清零，否则「面板正常、业务动作被丢弃」时计数每轮被重置，永远达不到阈值（2026-11-21 飞升灌注 / 万古神墟 / 无量劫海 / 灵域猎妖 / 轮回图录 / 叶公好龙 均出现此缺陷）。达到阈值后挂起至 `min(次日 00:05, 6 小时)`，到期后自动恢复探测。
- **挑战类副本的失败口径**：战斗失败、建队被业务码拒绝、领奖失败都计入连续失败；`今日已挑战 / 已领取` 等「已完成」语义的结果码不计入失败，只跳过该目标。
  - **剧情副本（Mod 4）**：`enter_mission` / `fight_monster` 网络超时说明该会话的副本上下文已被服务端丢弃。2026-11-26 线上实测：旧实现不会标记失效，任务循环继续逐关卡盲打，单轮 8~9 个关卡各空等 8 秒（19.5 小时 107 次）。现在首次网络超时即置 `questContextBad`，由 `quest_cycle` 统一重连一次后继续；业务结果码失败（关卡未通关/卡战力）仍按原逻辑记录 `failedMissions` 跳过，不触发重连。
- **断线与超时的重试口径（2026-11-22）**：
  - Routine 执行**中途**因会话断开返回 `client.ErrNotConnected` 时，调度器按 **90 秒**短重试，而不是把 Cron 任务推迟到下一次定点唤醒（2~4 小时）导致剩余次数漏做；会话未恢复期间调度器本身不会拉起任务（前置检查直接返回，不产生请求）。90 秒覆盖实测重连耗时中位数（主动重建 23 秒 / 被动踢线 76 秒，p90 约 111 秒）；原先的 5 分钟会让被打断的玩法空等 4 分钟以上。
  - 请求超时（`context.DeadlineExceeded` / 服务端静默丢包）且 Routine 自身没有 dropbackoff 计数时，调度器按 **30 分钟**重试；已接入 `HandleSilentDrop` 的玩法仍以「连续 3 次 → 挂起至 min(次日重置, 6 小时)」为准。
  - **重连窗口一律等待，不冒执行（2026-11-28 架构收敛）**：会话状态机在 `Connecting`/`Authenticating`/`Reconnecting` 时连接暂不可用但正在自愈，这些状态由 `SessionState.IsRecovering()` 统一识别。架构上分三层保证「重连期间绝不产生 `session is not active` 空转」：
    1. `RoleSession.AwaitActive(ctx)`：状态通道驱动的阻塞等待（无轮询），`Closed` 立即返回 `ErrSessionClosed`；
    2. `EnsureFreshConnection` 串行化重建决策（`rebuildMu`），状态机正在恢复时先等待（上限 `sessionActiveWait=60s`）再评估年龄；`maxAge=0` 的强制重建带 3 秒合并窗口，避免多个玩法在恢复瞬间连环拆连接；
    3. `kit.Call` / `kit.CallResync` 在首次调用遇到可自愈的 `ErrNotConnected` 时，等待会话重新激活后重试一次（上限 60 秒），再把真正的失败按 `ErrNotConnected` 上抛；Dungeon 等长流程在阶段边界（推图→扫荡、扫荡→兜底出售）用 `awaitSessionActive` 显式等待。
    等待超时仍返回 `ErrNotConnected`，由调度器 90 秒短重试；`Disconnected`/`Closed` 不等待，立即失败，避免未启动会话被拖住。
- **三层会话韧性架构与去 30s 主动重建（2026-12-07 基准定论，详见 [ADR-0016](./adr/0016-three-layer-session-resilience-and-strict-tmpbuff-chain.md)）**：
  - 官方 `Main.swf` 反汇编与对照探针（`test/probes/probe_server_drop_mechanics_live.go`）已证实，历史上重型玩法在 30 秒后丢包并非服务端存在 30 秒老化窗口，而是客户端自身发出的裸 `0/75` 心跳、裸 `96/0`、`MarkDirty` 回退 `lastAck`、过期 `PrevActExplicit` 与 8B 双尾封包触发了服务端不可逆 `tmpBuff` 污染锁存。
  - **禁止入口主动按短窗口拆链**：在严格 `tmpBuff` 下，所有重型玩法（无量劫海、悬空灌注、魔界远征、五行天宫、无尽洞天、灵域猎妖、六道轮回、万古神墟、灵脉、修真境界、纪元造化、法相、幻石等）**直接复用健康长连接执行**，严禁在入口按 `10s`/`30s`/`60s`/`3m` 主动调用 `EnsureFreshConnection` 拆毁健康连接（由 `TestRoutinesNoProactiveShortWindowRebuild` 静态守护）。
  - **Layer-3 轻恢复优先阶梯**：当某只读面板/状态查询发生无回包时，必须按以下顺序恢复：
    1. 先调用 `session.ReturnToTown(ctx, min(callTimeout, 2*time.Second))`（带参 `1/0`，约 40ms 同时完成城镇场景复位与连接活性探测）；
    2. 若 `1/0` 成功，证明共享连接**未中毒**（仅当前动作属于 Mode-2 业务静默丢包或 Mode-3 缺城镇场景），原地重试一次查询后若仍无回包，直接按例程冷却退避，**严禁拆毁健康共享会话**；
    3. 仅当带参 `1/0` 也失败且会话年龄超过 `client.HealthySessionAge (3m)` 时，才作为最后手段申请全局限频的 `EnsureFreshConnection(ctx, client.HealthySessionAge)`；重建前自动先断常驻跨服辅助连接再拆主服 TCP。
  - **强制重建合并**：业务异常触发的 `EnsureFreshConnection(ctx, 0)` 若距任意一次主动重建不足 90 秒会被合并，防止多例程连环拆链；仅确实需要全新 Mod 4 上下文的剧情副本使用 `EnsureFreshConnectionForce`（自带 3 分钟节流），且对已从 `4/0 get_sections` 确认未解锁的目标关卡（目标不在已开放章节列表且无可用前置关）必须直接跳过、严禁强发 `4/1` 误置 `questContextBad`。
  - **常驻跨服连接时机**：因重型玩法不再在登录早期主动拆主服，`CrossKeepaliveMinMainAge` 下调为 **25 秒**，确保主服在首个 5 分钟墙钟扫描点前尽早建立 login-only 辅助连接（`8219`/`8480`）常驻保活；所有派生子会话（跨服 / 圣域 / 宗门 / 聊天室）在 `openChildSession` 强制禁用主服心跳与半开探针。
- **共享会话控制面与严格尾链门禁**：同一角色所有玩法共享一条 `RoleSession`，遵循以下强制边界：
  1. 业务例程禁止直接调用 `FetchCrossServerCredentials` / `SendRaw` / `SendVerbatim` / `ReconnectNow` / `EnsureCrossSessionAlive` / `SetLastActionID` / `MarkDirty` / `EnterTownWithAnchor` / `BuildPlayerHeartbeatPacket` / `PrevActExplicit`；跨服统一走 `OpenCrossServerSession(WithTimeout)`，进城统一走 `EnterTown` / `ReturnToTown`；
  2. 客户端按例程记账静默丢包、上下文重建、96/0 调用；超限自动隔离该例程（`RoleSession.RoutineHealth()` 可观测），调度器跳过隔离中的任务；
  3. 调度器在同优先级内优先选择相同 `ContextKey` 的任务，减少跨模块切换；
  4. Mock 服务端同时实现「上下文预算」与「严格 `Main.swf` `tmpBuff` 连续性」模型（`client.MockContextBudget{StrictTmpBuff: true}`），`TestRoutineContextBudgetMatrix` 在 CI 逐例程校验全部 121 个玩法的尾链合规性、0 客户端主动 `0/75` 与控制面预算；
  5. 高风险新玩法先加入 `scheduler.canary_routines`，只在 `role.canary=true` 的灰度角色运行。
- **会话回收扫描与辅助连接常驻（2026-11-25 控制变量探针最终定论）**：服务端并非「登录后 N 分钟踢线」，而是**每 5 分钟按墙钟执行回收扫描**（如 `:00:33` / `:05:33` / `:10:33`），回收建连满约 120 秒且**无活跃跨服辅助连接**的主服会话。登录时刻距扫描点的距离决定了表面上 2m04s~4m42s（常见约 4m30s）的断链年龄。
  - **纯主服报文均无法阻止回收**：`test/probes/probe_isolate_keepalive_live.go` 控制变量实测证实，纯空闲、周期 `0/75`、`0/22`、`1/0 enter_town` 乃至每 60 秒发送 `0/6 get_player_function` 均**不能**阻止网关回收。
  - **原版浏览器 10+ 分钟零操作不掉线的真相**：逆向原版 `Main.swf`（`View.as:16639 chatConnect()`）与解析 `/tmp/daily.pcapng`（12m32s 零断连）证实：官方客户端登录主城后立即建立一条常驻 `SOCKETSERVERTOWN`（`8219`/`8480`）连接，仅执行 `94/0 Mod_StLogin_Base.login` 与 `6/12 Mod_Chat_Base.enter_st_channel`，**绝不调用** `95/0 Mod_StTown_Base.enter_town`。
  - **常驻 login-only 跨服会话与进城生命周期隔离**：`RoleSession.EnsureCrossSessionAlive`（由 `cross_keepalive` 默认启用维护）严格对齐 `chatConnect` 仅登录并加入仙界频道，不进入仙界城镇。当仙界业务需要临时调用 `OpenCrossServerSession` 进入仙界城镇（`95/0`）时，自动先挂起常驻 `8219`（防止同角色双 `8219` 连接互踢），并在 `Close()` 时发送 `95/2 leave_town` 退出跨服地图后自动恢复常驻保活。
  - **禁止在章节/前置包失败后强发战斗序列**：`wuliang_jiehai` 中若 `853/2` 章节面板无回包或返回非零错误码，严禁继续发送 `854/1` / `853/3` / `853/4`（实测非法序列会在 `<1s` 内被网关直接踢 `EOF`）。
  - **一次性票据消费态跟踪**：网关登录 `Hash` 票据一经认证即被消费作废；无论是主动重建（`EnsureFreshConnection`、副本推图 `reconnectQuestSession`）还是建连已满 15 秒后的被动 `EOF`，重连前均须调用 `RefreshCredentials` 换取新票据（`XindongAuthenticator` 加互斥锁保证多服并发换票安全），消除旧票据复用导致的连续握手超时黑洞。

### 2.2 回包解析铁律（强制）

> [!IMPORTANT]
> **收到回包 ≠ 业务成功。** 任何 Routine 在发包后必须解析回包结果码，并以失败语义驱动下一步，禁止只判断网络层是否超时。

1. **禁止丢弃应答**：禁止使用 `_, _ = session.Call(...)` 丢弃带结果码的业务回包。仅心跳、纯通知或协议明确无 `result` 字段的封包可豁免，且必须在代码注释中说明协议依据。
2. **先校验结果码，再读业务数据**：失败回包可能被截断或不包含完整业务字段；在 `result_code` 未确认成功前，禁止读取或采信后续业务字段。
3. **成功值按模块定义**：不同模块的成功码不同（如 `0` / `2` / `4` / `97`），必须依据 [protocol-spec.md](./protocol-spec.md) 中对应模块的协议定义判断，严禁统一假设 `0` 为成功。
4. **失败语义必须驱动下一步动作**：

| 失败语义 | 强制处理策略 |
| :--- | :--- |
| 次数不足 / 今日已用完 | 返回 `scheduler.ErrAttemptsExhausted`，熔断挂起至次日重置。 |
| 冷却中 | 读取回包中的 `cdTimer` / 冷却字段，本轮退出并等待冷却结束；除显式配置外，严禁消耗元宝清除冷却。 |
| 条件不满足（等级、前置任务、无可领悟技能、无可挑战目标） | 返回 `scheduler.ErrConditionNotMet` 或本轮正常退出；禁止原样连续重试。 |
| 背包已满 | 返回 `scheduler.ErrBagFull`，进入短冷却。 |
| 未知错误码 | 记录 `routine`、`ActionID` 与 `result_code` 后终止本轮，禁止盲目重复发包。 |

5. **成功也要校验副作用**：成功码之外，还需校验次数是否推进、奖励是否到账、状态是否变化；出现“成功码但业务未生效”时记录告警并按失败处理。
6. **测试覆盖**：新增或修改玩法必须覆盖成功路径与至少一个失败码路径；仅验证“回包到达”的假成功测试视为无效。

### 2.3 拟人防封随机抖动 (Jitter Pipeline)
- 每次与服务端发起核心交互前，必须穿透调用 `jitter.Wait(ctx)`。
- 在 `configs/config.yaml` 中配置抖动区间（默认 `min: 1.0s, max: 3.0s`），利用泊松或高斯分布生成不可预测的操作间隔。

### 2.4 玩法工程原语与横切中间件
- **语义化优先级阶段**：所有 Routine 优先级必须使用 `scheduler.Priority*` 或 `scheduler.PhasePriority(phase, offset)`（`PhaseCleanup` / `PhaseStandard` / `PhaseHighPriority` / `PhaseEarlyWindow` / `PhaseCoreLoop` / `PhaseEarlyBattle` / `PhaseTownSensitive` / `PhaseSystem`），禁止直接填写魔数 `scheduler.RoutinePriority(NNN)`。
- **声明式生命周期选项**：战斗或跨场景结束后需要回城的玩法，统一在 `scheduler.NewBaseRoutine(...)` 末尾声明 `scheduler.WithReturnToTown()`，不再手写 `defer session.ReturnToTown(...)`；需原生功能门禁或自定义静默丢包阈值的玩法可使用 `scheduler.WithFunctionID(...)` 与 `scheduler.WithSilentDropPolicy(...)`。
- **调度器隔离丢包计数**：玩法记录/清零静默丢包必须使用上下文感知接口 `scheduler.HandleSilentDropCtx` / `ResetSilentDropsCtx` / `NoteSilentDropCtx` / `SilentDropCountCtx`，由所属 `RoleScheduler` 的独立 `DropTracker` 承载，避免全局单例互相污染。
- **统一调用与休眠原语（`internal/routines/kit`）**：
  - 玩法内统一使用 `kit.NewCaller(ctx, session, timeout)`（或 `kit.Call` / `kit.CallResync`），遇 `nil`/错误时通过 `caller.AbortErr()` 或 `kit.IsAbortErr(err)` 立即向上透传断线与取消事件，不得手写吞错局部 `call` 闭包。
  - 所有短暂停顿必须使用可中断的 `kit.Sleep(ctx, d)`，禁止在玩法中使用裸 `time.Sleep`。
  - 单元测试可使用 `kit.WithTimeoutOverride(ctx, d)` 压缩静默丢包超时，避免测试长时干等。
- **统一严格 `tmpBuff` 尾链语义**：封包尾部 4 字节前序动作由 `protocol.PrevActMode`（`PrevActNone` / `PrevActAutoBusiness` / `PrevActExplicit`）显式声明，由 `client.PrevActChain` 在 `writeLocked` 内按 `Main.swf` 规则单调维护 `lastSent`（首包 0B，后续每包恒带 4B `lastSent`，严禁超时回退 `lastAck` 或 `lastRx` 覆写）。

### 2.5 设计与测试准入规范（强制）

任何新增或修改协议、会话层、重型玩法的改动在合并前必须同时满足以下设计、单测与实机验收清单（详见 [ADR-0016](./adr/0016-three-layer-session-resilience-and-strict-tmpbuff-chain.md)）：

1. **设计审查清单**：
   - 协议构造器：若业务有 4 字节尾链占位，必须使用 `NewPacketWithAutoPrevActTail` / `NewPacketWithAutoPrevAct`；若只写业务参数，使用 `NewPacket`（`PrevActNone`）由会话层自动追加 4 字节 `tmpBuff`；严禁手工写 4B `prevAct` 却返回 `PrevActNone`（8B 双尾毒丸）。
   - 玩法入口与恢复：严禁入口处按 10s/30s/3m 主动拆连接；先原生探测（`0/6` / `0/69` / `4/0`）并解析所有结果码；面板无回包时先调 `ReturnToTown (1/0)` 验证活性，仅 `1/0` 也失败且超窗时才申请限频共享重建。
   - 非幂等写/战斗：超时后必须先只读核对状态，严禁盲目重发扣费/扣次请求。
2. **自动化单测与 CI 静态门禁（强制全绿）**：
   - 业务回包单测：覆盖成功路径 + 至少一个失败结果码路径 + 超时/无回包冷却分支；
   - `TestAllPrevActBuildersDeclareMode` & `TestNoManualPrevActTailWithPrevActNone`（防双尾/未声明尾链模式）；
   - `TestRoutinesDoNotBypassControlPlane` & `TestRoutinesNoProactiveShortWindowRebuild`（禁越权调用、禁 `0/75`、禁 `SetLastActionID`、禁过期 `PrevActExplicit`、禁入口短窗口拆链）；
   - `TestGatewayHandshake_NoPrematureStep1BeforeLoginAck`、`TestChildSessionsDisableMainHeartbeatAndStaleProbe`、`TestRoleSession_StrictServerTmpBuffContract`（守护传输层握手、子会话隔离与严格 `tmpBuff` 契约）；
   - `TestRoutineContextBudgetMatrix`（在 `MockContextBudget{StrictTmpBuff: true}` 上对全量注册例程逐一校验尾链连续性与控制面预算）；
   - `TestRoutines_DefaultOnPolicy`（新玩法默认开启策略）；
   - 全仓库门禁命令：`go vet ./... && go build -tags=probe -o /dev/null ./test/probes/probe_server_drop_mechanics_live.go && go test -race ./...`。
3. **实机验证准入（改动涉及会话层、尾链层、跨服或重型玩法时必做）**：
   - 先用只读探针（`test/probes/probe_server_drop_mechanics_live.go`，0 元宝消耗）验证协议尾链不触发 Mode-1 不可逆污染；
   - 再用 `go run ./cmd/server/ -config=configs/niuchangsheng.yaml` 至少跑满 1 个 5 分钟墙钟扫描点（如跨 `:X0:33`/`:X5:33`），核验 0 `ERROR`、0 例程隔离、0 主动 30s 拆链，且重型玩法在长连接上正常执行。

---

## 三、 六大核心玩法子系统实战规范

### 3.1 副本推图、通天塔与精英扫荡体力优先级 (`dungeon` / `tong_tian_tower` / `dungeon_sweep`)
- **全局体力调度顺序**：为避免自然体力被精英副本扫荡提前耗尽，系统在 `PhaseCoreLoop (300)` 阶段严格拆分为三级优先级：
  1. **主支线与精英首通推图 (`dungeon`，`PhaseCoreLoop + 0 = 300`)**：执行 `quest_cycle`，接取（`State == 0`，5 槽位上限）与推进（`State == 1`）两个阶段均按 `主线 (Type=1) > 支线 (Type=2) > 精英首通 (Type=4) > 其他` 稳定排序；`auto_replenish_stamina` 仅作用于推图。
  2. **通天塔 (`tong_tian_tower`，`PhaseCoreLoop - 10 = 290`)**：消耗剩余自然体力逐层挑战与突破重天（不消耗元宝）。
  3. **精英副本扫荡 (`dungeon_sweep`，`PhaseCoreLoop - 20 = 280`)**：最后消耗剩余自然体力执行精英副本扫荡与装备制作卷清理；配置层仅写 `dungeon: true` 时自动同时开启 `dungeon` 与 `dungeon_sweep`（向后兼容）。
- **调度策略**：`dungeon` / `dungeon_sweep` 为 `ScheduleLoop`（每 30 分钟）；`tong_tian_tower` 为 `ScheduleCron`。
- **前置检查**：
  1. `session.GetStamina() >= 5`（单次关卡基础体力消耗为 5 点）。
  2. `session.GetPlayerState().BagCapacity > 0`（防止背包满导致掉落装备损毁）。
- **关卡寻址算法**：
  1. 若配置中指定了 `TargetMissionID`，优先扫荡该关卡；
  2. 若未指定，查询本地数据库 `data/gamedata.db` 中的 `Missions` 表，按 `01.ini` 的 `从高等级扫起=是` 选取当前等级允许的最高收益 BOSS 关卡；`sweepEliteMissionsWithoutTown` 强制过滤 `MissionType == 0`（普通关卡），`MissionType == 1` 的精英首领（如 `457` 精英巫毒教主）统一交由 Module 35 城镇扫荡处理，严禁发往 `25/1` 触发静默丢包。
- **发包时序**：
  1. 发送 `Module 25, Action 1 (0x00190001)` 发起扫荡；
  2. 解析回包扣减本地体力记录。若体力不足，触发熔断挂起。

#### 3.1.2 圣域无尽龙域 / 龙域战场 (`sa_dragon_area`)
- **协议与连接路由**：`Mod_SaDragonArea_Base`（Module 362），全部动作必须走圣域独立长连接（`OpenSaintAreaSession` / `SOCKETSAINTAREA`），主服发包无响应。
- **调度策略**：`ScheduleCron`，优先级 `PriorityNormal`；前置检查 `FunctionIDSaintArea` 与圣域连接凭据（未开放圣域的区服返回 `ErrConditionNotMet` 平滑跳过，不刷告警）。
- **执行流程（0 元宝）**：
  1. 调用 `362/0 get_dragon_area_info` 获取当前层数 `seq`、可免费一键扫荡上限 `quick_seq` 与 `is_dragon_clear`；若 `is_dragon_clear != 0` 返回 `ErrAttemptsExhausted`。
  2. 若 `seq <= quick_seq`，先调用 `362/4 quick_fight` 执行免费一键扫荡并刷新面板。
  3. 循环调用 `362/2 fight` 逐层挑战，解析结果码分流：`0=SUCCESS` 后复查 `362/0` 判断 `seq` 是否推进（同层连续战败 3 次进入 4 小时冷却），`2=COMPLETE_ALL` 熔断至次日，`4=CD` 短暂等待重试，`1=FUNCTION_NO_OPEN` / `3=SAINT_AREA_CLOSE` 返回 `ErrConditionNotMet`。

#### 3.1.1 精英副本扫荡 (`sweep_elite`)

- **协议归属**：精英/英雄副本属于 `Mod_HeroMission_Base`（**Module 35 / 0x0023**），与主线 `Module 25` 完全异构；旧实现的 `Module 111 / 0x006F` 与 `0x00230002` 主线降级均属误用，已移除。
- **实机验证的载荷布局**（`test/probes/probe_hero_practice_live.go`）：
  1. `get_hero_mission_list` (`0x00230000`)：`Uint16 town_id` + 4 字节 PrevAct；
  2. `start_practice` (`0x00230002`)：`Uint16 town_id, UByte auto_num, UByte hero_type` + 4 字节 PrevAct；
  3. `quickly` (`0x00230007`)：业务载荷为空 + 4 字节 PrevAct；
  4. `stop_practice` (`0x00230003`)：业务载荷为空 + 4 字节 PrevAct。

  > [!IMPORTANT]
  > 官方 `DataBase.netCall` 会在**每个请求**末尾追加 4 字节前序动作 (tmpBuff)。
  > 2026-11-07 实机验证：Module 35 请求省略该尾部虽能被服务端受理，但会使服务端动作链失步，
  > 导致紧接着的 Module 2 `player_sell_item` 被静默丢弃（8 秒无回包），精英扫荡物因此全部出售失败。
  > 所有 Module 35 构造器必须写入 4 字节占位并设置 `HasPrevAct=true`，由会话层在发包时填充真实动作号。
- **结果码分流**：`3=SUCCESS`、`6=BAG_FULL`、`7=NOT_ENOUGH_POWER`、`8=NO_MISSION`、`4=NOT_ENOUGH_INGOT`。收到 `4` 必须立即停止，避免误消耗元宝。
- **城镇全量覆盖**：扫荡入口是城镇而非单个副本实例；`data/gamedata.db` 中 `Missions.MissionType=1` 的 `map` 去重即为全部精英副本城镇。自动化逐城镇执行 `list -> start_practice -> quickly`，不设本地轮数上限；体力与每日次数由服务端熔断。
- **自动出售**：每个城镇结束后对比背包 `PlayerItemID -> Field5 数量` 基线，卖出新增格位；已有格位数量增加时，仅对精英副本主要掉落类型（`item.type_id=1002` 制作卷）整格出售，避免误卖玩家原有的包子/粽子/茶叶蛋等消耗品库存。刚结束扫荡时首个出售请求可能超时，需以 8 秒超时并短暂等待后重试一次。背包满时先 `stop_practice` 并卖出已结算掉落，再重试当前城镇；仍无法腾出空间才返回 `scheduler.ErrBagFull`。
- **瞬时超时**：单个城镇的列表/扫荡请求超时需短暂退避后重试（最多 4 次），避免偶发网络抖动导致整座城镇漏扫。

### 3.2 药园农场 (`herb_garden`)
- **调度策略**：`ScheduleLoop`，每 15 分钟巡视一次。
- **功能探针门控**：入口先探测 `FunctionIDFarm (15)`，未开放直接跳过整个 Module 13 链路；购买新药园种子（`13/23`）前额外探测 `FunctionIDFarmNew (171)`，未开放直接跳过买种避免静默丢包。
- **发包时序**：
  1. **查询状态**：发送 `Module 13, Action 0 (0x000D0000)`，获取 6 块土地的成熟计时；
  2. **收获作物**：遍历所有成熟土地，依次发送 `Module 13, Action 25 (0x000D0019)`；
  3. **重新种植**：对空闲土地，读取 `pieb.ini [农场]` 配置的种子优先级（经验丹果树、奇异果树、道源果树），并指派配置中的主力伙伴（如神夸父、伏羲等），发送 `Module 13, Action 24 (0x000D0018)`。

### 3.3 仙旅奇缘事件抉择 (`travel_event`)
- **调度策略**：`ScheduleCron`，每日 `12:00` 与 `18:01` 触发。
- **智能决策流**：
  1. 发送 `Module 21, Action 0 (0x00150000)` 查询今日已参与次数 `joinCount` 与总次数 `totalCount`；
  2. 发送 `Module 21, Action 1 (0x00150001)` 拉取当前随机事件、故事文本与分支选项；
  3. **三级漏斗检索**：
     - 在 `data/answers.txt`（GBK 编码 JSON）建立的内存哈希索引中匹配故事文本；
     - 按 `01.ini [仙履奇缘]` 的收益优先级规则决策：`体力 > 声望 > 阅历 > 铜钱`；
     - 命中失败时回退到官方首个分支；
  4. 发送 `Module 21, Action 2 (0x00150002)` 提交 `eventId + answerId`（严格 8 字节，不带 PrevAct）；
  5. 以回包中的 `joinCount` 推进循环；若次数未推进或 `cdTimer > 0` 则立即熔断退出，不主动消耗元宝消除冷却。

### 3.4 竞技场挑战 (`arena_challenge`)
- **调度策略**：`ScheduleCron`，对齐每日奖励结算时间（`12:00` 与 `20:01`）。
- **策略过滤**：
  1. 发送 `Module 28, Action 13 (0x001C000D)`，确认剩余挑战次数 > 0；
  2. 发送 `Module 28, Action 0 (0x001C0000)`，拉取当前 5 位候选对手；
  3. **软柿子筛选算法**：根据 `01.ini [仙界竞技场] 对手战力上限`，优先选择排位最靠前、且战斗力低于玩家当前战力的对手；
  4. 发送 `Module 28, Action 1 (0x001C0001)` 发起挑战。

### 3.5 壶中界祝福与结交 (`pot_refinement`)
- **调度策略**：`ScheduleCron`，每日 `08:02` 与 `22:01` 执行。
- **业务动作**：
  1. 维持 8 大核心祝福（取经、宠物、觉醒、虚空、魔石、五行、仙桃、种植祝福）；当剩余有效时间小于 4000 秒时重新炼化；
  2. 自动与 10 位仙界 NPC（土地公、陆吾、柳如烟、月老、芸娘等）批量送礼结交，消耗配置指定的货币（道源）。

### 3.6 仙界练功房 (`training_room`)
- **调度策略**：`ScheduleLoop`，每 60 分钟巡检一次。
- **跨服链路**：`Mod 96` 申请凭据 → `Mod 94` 登录仙界节点 → `Mod 95` 进入仙界城镇 → `Mod 117` 练功房业务。
- **前置卫语句**：`enter_room` 返回 `FUNCTION_NO_OPEN (8)` 时返回 `scheduler.ErrConditionNotMet` 熔断本轮；跨服凭据不可用时静默跳过，不阻断主服任务。
- **状态机**：
  1. `get_rooms` 读取各房间人数、当前练功标记与所在品质；
  2. 按 5→1 星查找 `count < 固定席位数` 的房间，再以 `get_room_info` 核对真实空闲席位（固定席位数见协议规范 4.14）；
  3. 当前房间收益不低于所有候选时原地领取经验，不反复换座；
  4. 需要换房时严格按官方顺序执行 `player_leave_seat` → `get_room_practice_exp` → `get_seat_info` → `sit_down`；
  5. 星级席位在查询与入座之间被抢占时继续尝试下一空位，全部失败后回落普通练功场（品质 100）。
- **严格载荷约束**：`get_room_info` / `sit_down` / `get_seat_info` / `rob_the_seat` / `get_free_room_info_by_page` 必须发送精确长度的纯业务载荷，**禁止追加 `PrevAct`**（追加会被服务端静默丢弃）；其余空载荷动作可携带 `PrevAct`。
- **资源约束**：默认 `allow_rob_seat=false`，只占空闲席位；开启后按对手战力升序抢夺满员高星房间，且每次争夺后重新 `get_rooms` 确认归属。永不调用 `buy_rob_time` / `clean_rob_cd_time`，不消耗元宝。

---

## 四、 存量代码迁移与接口对接契约

针对现有 `internal/routines/` 中仅包含空日志的半成品，在后续重构推进时统一遵循本契约：

```go
// 规范化打桩示例 (对齐 internal/routines/daily/daily.go)
func NewSignInRoutine() scheduler.ActivityRoutine {
    return scheduler.NewBaseRoutine(
        "daily_sign_in",
        "daily",
        scheduler.ScheduleCron,
        scheduler.PriorityHigh,
        0,
        func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
            if session == nil {
                return client.ErrNotConnected
            }
            if jitter != nil {
                _ = jitter.Wait(ctx)
            }
            
            // TODO(Ateng): 发送 Module 0, Action 2 确认角色基础属性
            // TODO(Ateng): 发送 Module 0, Action 72 获取每日签到奖励状态并提交签到请求
            slog.Info("正在执行日常任务: 每日签到与在线福利领取", "role_id", session.RoleID())
            return nil
        },
    )
}
```

> [!CAUTION]
> 上述代码仅用于展示 Routine 骨架，**不得作为业务实现的完成标准**。提交业务实现前必须补齐回包 `result_code` 解析、失败语义分流与对应测试，否则视为未完成。
