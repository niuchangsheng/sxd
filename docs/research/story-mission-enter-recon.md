# 剧情副本 4/1 enter_mission 编队下发侦察（2026-11-30）

## 结论

- 对 mission 666（古城废墟(3)，map 23），4/1 成功回包固定为 **22 字节**：
  `[UByte status][Int32 mission][Int32 ?][Byte ?][Int32 ?][Int32 ?][UInt16 mCnt][...]`，
  其中 `mCnt`（偏移 18..20）为 **0**——服务端不下发任何怪物编队。
- 官方客户端此时用 `MissionType.loadMissionData(missionId)` 从本地
  `assets/templet/mission/<id>.txt` 读取场景与怪物组，因此该关卡的 4/2
  队伍 ID **只能**来自客户端资源；`data/gamedata.db` 的 `Missions.monsters`
  对该关卡是错误来源。
- 线上实证：用字典回退得到 1587 后发送 4/2，服务端**直接 reset TCP 连接**
  （`connection lost in flight` + `read: connection reset by peer`），
  并非普通静默丢包。三次重置后剧情关卡熔断按 6 小时暂停（已生效）。
- 对照组：mission 576（东瀛(7)）同样 mCnt=0，但字典队伍 1590 被服务端接受
  并完成波次（2026-11-22 日志）。说明字典回退对部分关卡有效，不能一刀切禁用；
  666 更像「特殊场景关卡」（客户端 `MissionType.isSpecialMission` 分支）。

## 探针

`test/probes/probe_story_enter_dump_live.go`（只读 4/0 → 4/1，不打 4/2）：

```bash
SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
  SXD_PROBE_MISSION_ID=666 SXD_PROBE_MAP_ID=23 \
  go run -tags=probe test/probes/probe_story_enter_dump_live.go
```

实测输出（2026-11-30 08:42）：

```
enter_mission 回包 len=22 hex=0a0000029a0000000400000047e017da952b00000000
首字节结果 status=0x0A
按官方偏移解析怪物编队 mcnt_at_18=0 tail_len=2
```

注：本次探针在 4/1 前只补发了 4/25、未走完整城镇复位，首字节为 `0x0A`；
正常推图流程中同一关卡首字节为 `0x00` 且同样 `mCnt=0`。两者 mCnt 一致，
不影响「不下发编队」这一结论；`0x0A` 的精确含义仍待 Mod_Mission_Base 反编译确认。

## 待办

- 取得客户端 `assets/templet/mission/666.txt`（或 `is_special_scene` 的动作号）
  后，为「mCnt=0 且属于特殊场景」的关卡补场景跳转/对话流程，或直接跳过；
- 在此之前保留字典回退 + 6 小时熔断：每次重置连接后由 quest_cycle 重连，
  连续 3 次即暂停该关卡，避免每轮空等与反复强迫重登。
## Module 25 扫荡时序（/tmp/story_repeat.pcapng，端口 8211）

官方客户端一次扫荡的完整时序：

```
4/0 get_sections → 4/25 plot_prep ×2 → 25/0 get_status (回包 31B)
  ── 2.28s ──→ 25/1 start_practice [Int mission][Int16 count][U8 autoSale][PrevAct]
  ← 回包 13B（9B 载荷）
  ── 12.7ms ──→ 25/3 quickly [Int16 count=0][PrevAct=0x00190001]
  ← 回包 3B (result, U16 count)
  ← 随后 3 秒内大量 25/4 推送（战斗进度/奖励），客户端据此播放扫荡动画
```

- 我方 25/0/25/1/25/3 的载荷长度与 PrevAct 与官方一致（12/15/10 字节帧）。
- 线上 25/3 约半数被静默丢弃（8 秒超时）。丢弃时服务端不会产生 25/4 推送，
  说明扫荡没有真正执行；因此「不扣体力、不加奖励」的保守记账是正确的。
- 客户端在 25/1 回包后等待约 12.7ms 才发 25/3，我方是解析后立即发送；
  是否因发送过早与服务端会话建立竞态导致丢包，尚未验证（不建议盲目重试
  25/3：若首包实际已执行仅回包丢失，重试会二次消耗体力）。
- 结论：维持现策略——25/3 丢包计一次关卡失败，连续 3 次暂停该关卡 6 小时。

## 关键结论：25/3 加速只在 count>=2 时被受理（2026-11-30 探针）

`test/probes/probe_story_sweep_order_live.go` 在干净新会话上逐项对照官方时序后确认：

| 25/1 请求 count | 25/1 回包授予 | 25/3 回包 | 体力变化 |
|---|---|---|---|
| 1 | 1 | **无回包（静默丢弃）** | 总体力不变 |
| 2 | 2 | `000000` 成功 | 总体力 -5 |
| 4 | 3（服务端钳制） | 成功 | 总体力 -5 |
| 10 | 6（服务端钳制） | 成功 | 总体力 -5 |

- 本服扫荡**按次固定消耗 5 点总体力**（与请求/授予轮数无关），不是每轮 5 点。
- 25/3 在 count=1 时不执行、不回包；这正是线上 14 次扫荡仅 2 次成功的根因
  （s1 基础体力常年 <10，旧代码用「基础体力/5」算出 count 恒为 1）。
- 4/25 前置、2.3s 起始间隔、12ms 加速间隔均不改变 count=1 的丢弃结果，
  但保留 4/25 以对齐官方序列。
- 修复：扫荡可用次数改用总体力计算，并且每轮至少请求 2 连扫；
  本地按次扣 5 体力。修复后 25/3 稳定回包，扫荡才真正执行。
