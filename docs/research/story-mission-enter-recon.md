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