# 工程 Agent 协作规范 (Engineering Agent Guidelines)

## 铁律 (Iron Laws)

- **回包解析铁律**：所有业务请求必须解析响应包体（至少读取 `result_code` / `result`），并依据具体失败语义（次数不足、冷却中、条件不满足/无可领悟技能、背包已满、未知错误码等）执行对应的熔断、挂起或退出分支。**严禁**以“`session.Call` 未返回错误”或“收到回包”判定业务成功，**严禁**用 `_, _ = session.Call(...)` 丢弃带结果码的响应。新增或修改玩法必须为成功路径与至少一个失败码补充单元测试。详见 [docs/routine-spec.md](./docs/routine-spec.md) 2.2 节、[docs/protocol-spec.md](./docs/protocol-spec.md) 1.2 节与 [ADR-0015](./docs/adr/0015-mandatory-response-result-code-handling.md)。
- **新增玩法默认开启**：在 [internal/routines/registry.go](./internal/routines/registry.go) 注册新玩法时，除用户明确要求关闭或高风险可选特性外，一律设置 `DefaultOn: true`，确保现有运行配置无需手动追加开关即可自动启用（由 `TestRoutines_DefaultOnPolicy` 单测守护）。
- **共享会话与三层韧性铁律**：同一角色的所有玩法共享一条 `RoleSession`，严格按「传输层 / 尾链预防层 / 服务端上下文层」分层治理（详见 [ADR-0016](./docs/adr/0016-three-layer-session-resilience-and-strict-tmpbuff-chain.md)、[docs/protocol-spec.md](./docs/protocol-spec.md) 1.3 节与 [docs/routine-spec.md](./docs/routine-spec.md) 2.1/2.5 节）：
  1. **严格 `tmpBuff` 零失步**：首包（如 `0/0`）0B 尾，之后每条 C2S 包在 `writeLocked` 内单调附加恰好 4B `lastSent`，超时绝不回退 `lastAck`、绝不以 `lastRx` 覆写；登录必须等 `0/0` 回包后再发 `0/72`；保活统一用 `0/22` 并响应服务端 `0/75` 推送，严禁客户端主动发 `0/75`；所有派生子会话强制禁用主服心跳与半开探针。
  2. **协议构造器防双尾**：手工写入 4B `prevAct` 占位的构造器必须声明 `NewPacketWithAutoPrevActTail`（禁止返回隐式 `PrevActNone` 造成 8B 双尾毒丸）。
  3. **禁止越权与禁止 30s 入口自断**：业务例程**严禁**调用 `FetchCrossServerCredentials`、`SendRaw`、`SendVerbatim`、`ReconnectNow`、`EnsureCrossSessionAlive`（`system/cross_keepalive.go` 除外）、`SetLastActionID`、`MarkDirty`、`EnterTownWithAnchor`、`BuildPlayerHeartbeatPacket`、`PrevActExplicit`，也不得直接构造 `96/0` 或在入口按 `10s`/`30s`/`3m` 主动拆链；单点无回包必须先用带参 `ReturnToTown (1/0)` 验证活性，仅 `1/0` 也失败且超窗时才申请限频共享重建；跨服统一走 `OpenCrossServerSession(WithTimeout)`。
  4. **CI 静态与矩阵门禁**：`TestAllPrevActBuildersDeclareMode`、`TestNoManualPrevActTailWithPrevActNone`、`TestRoutinesDoNotBypassControlPlane`、`TestRoutinesNoProactiveShortWindowRebuild`、`TestGatewayHandshake_NoPrematureStep1BeforeLoginAck`、`TestChildSessionsDisableMainHeartbeatAndStaleProbe`、`TestRoleSession_StrictServerTmpBuffContract` 与严格 `tmpBuff` 模式下的 `TestRoutineContextBudgetMatrix` 在 CI 强制拦截越界实现；高风险新玩法先加入 `scheduler.canary_routines`，仅在 `role.canary=true` 的灰度角色运行。

## Core specifications

开发具体业务模块前，按触发条件查阅对应规范：

- **网络协议与编解码**：实现二进制封包、流式解压或报文单测时，查阅 [docs/protocol-spec.md](./docs/protocol-spec.md)。
- **元数据与数据字典**：操作 `data/gamedata.db` 静态表结构或 SQLite 仓储时，查阅 [docs/database-dictionary.md](./docs/database-dictionary.md)。
- **自动化玩法与调度**：实现 Routine 任务生命周期、卫语句、智能熔断与拟人抖动时，查阅 [docs/routine-spec.md](./docs/routine-spec.md)。
- **逆向探针与交互验证**：编写或复用脱机协议验证代码时，统一存放于 `test/probes/`，强制声明 `//go:build probe` 与结构化头注释，严禁硬编码敏感凭据。参见 [docs/adr/0013-recon-probe-isolation-and-test-harness.md](./docs/adr/0013-recon-probe-isolation-and-test-harness.md)。

## Agent skills

### Issue tracker

操作任务、缺陷或运行 `gh` 命令时，统一通过 GitHub Issues 驱动。参见 [docs/agents/issue-tracker.md](./docs/agents/issue-tracker.md)。

### Triage labels

分诊或流转 Issue/PR 状态时，遵循标准五大角色标签体系。参见 [docs/agents/triage-labels.md](./docs/agents/triage-labels.md)。

### Domain docs

命名领域实体或评估方案冲突时，遵循单上下文（single-context）规范，查阅 [CONTEXT.md](./CONTEXT.md) 与 [docs/adr/](./docs/adr/)。流程参见 [docs/agents/domain.md](./docs/agents/domain.md)。

### Architectural recon

行为异常、协议未明或实现存疑时，以原版 `C:\software\疯玩神仙道\pie.exe` 为基准事实（Ground Truth），使用 REA MCP 工具或 [reverse-engineer-anything](./.agents/skills/reverse-engineer-anything/SKILL.md) 技能进行逆向分析与行为对齐；期间编写的验证代码必须沉淀至 `test/probes/` 探针以便直接复用，已有成果参见 [docs/research/](./docs/research/)。
