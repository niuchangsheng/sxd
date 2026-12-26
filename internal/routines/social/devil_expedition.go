// 本文件实现魔界远征「单人远征」自动化 (Mod_DevilExpedition_Base, Module 429)。
//
// 抓包基准: /tmp/mojieyuanzheng.pcapng（2026-11-14，qq s0）。
//
// 链路:
//
//	activity_status(429/1) → open_match_panel(429/2)
//	→ 对 双生/魔神/隐仙 三类伙伴分别:
//	   start_expedition_single(429/63) → enter_town(429/13)
//	   → get_mission_data_m5/6/7(429/57|68|74) → move_to(429/17)
//	   → fight_monster_m5/6/7(429/58|69|75) → quit(429/29)
//
// 规则:
//   - 本周材料达到上限时不再触发对应伙伴挑战:
//     阴阳石 week_stone/week_stone_max 决定双生，隐仙石 week_stone2/week_stone2_max
//     决定隐仙，魔灵 soul.week_soul/week_max_soul 全部达到上限时跳过魔神；
//   - start_expedition_single 返回 NOT_ENOUGH_ITEM(10) 表示屠魔令不足，跳过该类型；
//   - 不购买宝箱（拒绝主动弹出的购买提示），不消耗元宝。
package social

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// devilTumoLingItemID 屠魔令道具编号 (Pieb.db item.id=6192)。
const devilTumoLingItemID int32 = 6192

// devilMonsterGodFightBudget 魔神伙伴（M5）单轮挑战预算：9 次平均分给三位
// 魔神伙伴（帝俊等）。旧逻辑把全部预算压在排序第一的 boss 上，其余两只
// 永远拿不到魔灵（2026-11-29 用户要求）。
const devilMonsterGodFightBudget = 9

// devilSoulWeekCapFallback 回包 week_max_soul/week_max 缺失时，单个魔神每周
// 魔灵上限兜底（线上为 20）。
const devilSoulWeekCapFallback = 20

// devilTumoLingCost 每次 start_expedition_single 消耗的屠魔令数量。
// 用户 2026-11-22 确认线上为 10（静态表描述为 5，以线上为准）。
const devilTumoLingCost int32 = 10

// devilNow 允许单测固定当前时间以覆盖活动窗口分支；生产环境即 time.Now。
var devilNow = time.Now

// devilMissionTownFallback 当服务端未推送 notify_enter_mission 时的已知城镇映射。
var devilMissionTownFallback = map[uint8]int32{
	protocol.DevilMissionYinYang: 144,
}

// devilFightPos 各类型怪物队伍的点击坐标（客户端 MonsterPos + 20px，按队伍 id-1 索引）。
var devilFightPos = map[uint8][][2]uint16{
	protocol.DevilMissionYinYang:    {{436, 413}, {802, 413}},
	protocol.DevilMissionMonsterGod: {{380, 261}, {710, 271}, {1040, 248}},
	protocol.DevilMissionHermit:     {{446, 408}, {816, 410}},
}

// devilTeamPos 返回指定队伍的点击坐标；越界时回退到首个位置。
func devilTeamPos(missionType uint8, teamID int32) [2]uint16 {
	positions := devilFightPos[missionType]
	if len(positions) == 0 {
		return [2]uint16{}
	}
	idx := int(teamID) - 1
	if idx < 0 || idx >= len(positions) {
		idx = 0
	}
	return positions[idx]
}

// devilEntryMissionTown 保存服务端下发的关卡/城镇。
type devilEntryMissionTown struct {
	missionID int32
	townID    int32
}

// devilEntryState 按会话缓存关卡通知处理器，避免每次 Routine 执行重复注册。
type devilEntryState struct {
	mu    sync.Mutex
	entry devilEntryMissionTown
}

var devilEntryStates sync.Map // *client.RoleSession -> *devilEntryState

// devilStateFor 返回会话对应的关卡状态；首次创建时注册 429/12 推送处理器。
func devilStateFor(session *client.RoleSession) *devilEntryState {
	if v, ok := devilEntryStates.Load(session); ok {
		return v.(*devilEntryState)
	}
	st := &devilEntryState{}
	actual, loaded := devilEntryStates.LoadOrStore(session, st)
	if loaded {
		return actual.(*devilEntryState)
	}
	session.RegisterHandler(protocol.ActionIDDevilNotifyEnterMission, func(pkt *protocol.Packet) {
		if len(pkt.Payload) < 12 {
			return
		}
		entry := devilEntryMissionTown{
			missionID: int32(uint32(pkt.Payload[0])<<24 | uint32(pkt.Payload[1])<<16 |
				uint32(pkt.Payload[2])<<8 | uint32(pkt.Payload[3])),
			townID: int32(uint32(pkt.Payload[4])<<24 | uint32(pkt.Payload[5])<<16 |
				uint32(pkt.Payload[6])<<8 | uint32(pkt.Payload[7])),
		}
		st.mu.Lock()
		st.entry = entry
		st.mu.Unlock()
		slog.Info("魔界远征进入关卡通知", "role_id", session.RoleID(),
			"mission_id", entry.missionID, "town_id", entry.townID)
	})
	return st
}

// NewDevilExpeditionRoutine 构造魔界远征单人对战任务。
func NewDevilExpeditionRoutine() scheduler.ActivityRoutine {
	const callTimeout = 10 * time.Second
	const fightTimeout = 25 * time.Second
	const maxFights = 20
	// devilMaxConsecutiveTeamFailures 连续多少个怪物队伍战斗失败后结束该关卡。
	// 按用户约定「挑战副本需 N 次失败才退出」，避免把整张队伍列表都打一遍。
	const devilMaxConsecutiveTeamFailures = 3

	return scheduler.NewBaseRoutine(
		"devil_expedition",
		"social",
		scheduler.ScheduleCron,
		// 魔界远征 2/107 屠魔令查询与 429/63 在长会话后段易被静默丢弃，
		// 登录后优先完成。
		scheduler.PhasePriority(scheduler.PhaseEarlyBattle, 30),
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			// 0/69 只作快速预检：2026-12-06 探针实测 s1(128 级) 的
			// check_function_open(201) 返回 FALSE，但 429/1 activity_status
			// 返回 DE_OPEN(0)，说明该模块的 0/69 功能列表判定与活动后端
			// 状态不一致（open_level=535 也不是玩家等级门槛）。活动窗口内
			// 以 429/1 为权威；窗口外才用 0/69 结果按周五唤醒。
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDDevilExpedition)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				slog.Info("魔界远征功能开放状态查询失败，改用 429/1 活动状态判定",
					"role_id", session.RoleID(), "err", fErr)
			}
			if !devilWithinOpenWindow(devilNow()) {
				if fErr != nil || !open {
					wake := nextDevilOpenAt(devilNow())
					slog.Info("魔界远征功能未开放，等待下次开放",
						"role_id", session.RoleID(),
						"function_id", protocol.FunctionIDDevilExpedition,
						"wake_at", wake)
					return scheduler.NewCooldown(time.Until(wake), "魔界远征功能未开放")
				}
			} else if !open || fErr != nil {
				slog.Info("魔界远征 0/69 未开放（活动窗口内），改用 429/1 活动状态判定",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDDevilExpedition)
			}

			caller := kit.NewCaller(ctx, session, callTimeout)
			resyncCall := func(pkt *protocol.Packet, act uint32, timeout ...time.Duration) *protocol.Packet {
				resp, err := caller.CallResync(pkt, act, timeout...)
				if err != nil {
					slog.Info("魔界远征协议无回包", "role_id", session.RoleID(),
						"action", act, "err", err)
					return nil
				}
				return resp
			}
			isSessionAged := func() bool {
				since := session.ConnectionSince()
				return !since.IsZero() && time.Since(since) > client.HealthySessionAge
			}

			statusResp := resyncCall(protocol.BuildDevilActivityStatusPacket(),
				protocol.ActionIDDevilActivityStatus)
			if statusResp == nil && caller.AbortErr() == nil {
				if session.ReturnToTown(ctx, min(callTimeout, 2*time.Second)) {
					statusResp = resyncCall(protocol.BuildDevilActivityStatusPacket(),
						protocol.ActionIDDevilActivityStatus)
				} else if isSessionAged() {
					if err := session.EnsureFreshConnection(ctx, client.HealthySessionAge); err != nil {
						return err
					}
					statusResp = resyncCall(protocol.BuildDevilActivityStatusPacket(),
						protocol.ActionIDDevilActivityStatus)
				}
			}
			if statusResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "魔界远征状态无回包")
			}
			status, err := protocol.ParseDevilActivityStatus(statusResp.Payload)
			if err != nil {
				return scheduler.NewCooldown(30*time.Minute, "魔界远征状态解析失败")
			}
			if status != protocol.DevilActivityOpen {
				if devilWithinOpenWindow(devilNow()) {
					slog.Info("魔界远征活动状态为关闭（活动窗口内），稍后重试",
						"role_id", session.RoleID(), "status", status)
					return scheduler.NewCooldown(30*time.Minute, "魔界远征活动状态关闭")
				}
				wake := nextDevilOpenAt(devilNow())
				slog.Info("魔界远征未开放，等待下次开放", "role_id", session.RoleID(),
					"status", status, "wake_at", wake)
				return scheduler.NewCooldown(time.Until(wake), "魔界远征未开放")
			}

			panelResp := resyncCall(protocol.BuildDevilMatchPanelPacket(),
				protocol.ActionIDDevilMatchPanel)
			if panelResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "魔界远征面板无回包")
			}
			panel, err := protocol.ParseDevilMatchPanel(panelResp.Payload)
			if err != nil {
				slog.Warn("解析魔界远征面板失败，本轮跳过", "role_id", session.RoleID(), "err", err)
				return nil
			}
			if panel.Result != protocol.DevilResultSuccess {
				// 429/1 判定活动开放、但 429/2 仍返回失败（如 s1 128 级返回
				// FAILED(3) 且面板全零）：属于账号资格/等级段状态，不是次数
				// 不足。按失败码冷却，避免把全零面板误读成“屠魔令为 0”。
				slog.Info("魔界远征匹配面板未成功，本轮跳过",
					"role_id", session.RoleID(),
					"result_code", panel.Result,
					"result_text", protocol.DevilResultText(panel.Result))
				return scheduler.NewCooldown(time.Hour, fmt.Sprintf("魔界远征匹配面板失败码 %d", panel.Result))
			}
			slog.Info("魔界远征面板", "role_id", session.RoleID(),
				"tumoling", panel.TumoLingNum,
				"week_stone", panel.WeekStone, "week_stone_max", panel.WeekStoneMax,
				"week_stone2", panel.WeekStone2, "week_stone2_max", panel.WeekStone2Max,
				"fast_times", panel.FastTimes, "fast_need_soul", panel.FastNeedSoul,
				"left_join", panel.LeftJoin, "is_unlock", panel.IsUnlock,
				"souls", len(panel.Souls),
			)

			// 先上报面板已知的阴阳石 / 隐仙石 / 魔神魔灵与屠魔令进度
			reportDevilExpeditionProgress(ctx, panel, panel.TumoLingNum, false)

			// 屠魔令为 0 时任何类型的 start_expedition_single 都不可能成功。
			if panel.TumoLingNum <= 0 {
				slog.Info("魔界远征屠魔令为 0，跳过所有伙伴挑战", "role_id", session.RoleID())
				return scheduler.NewCooldown(time.Hour, "魔界远征屠魔令不足")
			}

			types := []uint8{
				protocol.DevilMissionYinYang,
				protocol.DevilMissionMonsterGod,
				protocol.DevilMissionHermit,
			}
			hasUncapped := false
			for _, mt := range types {
				if capped, _ := devilMaterialCapped(panel, mt); !capped {
					hasUncapped = true
					break
				}
			}
			if !hasUncapped {
				slog.Info("魔界远征本周三伙伴材料均已达上限，无需挑战", "role_id", session.RoleID())
				return nil
			}

			// 确认已开放、有次数且未满上限后直接在当前健康会话继续执行，不再按会话年龄主动拆链；
			// 2/107 若真实无回包则由下方 EnsureFreshConnection(ctx, 0) 限频兜底。
			// 屠魔令预检：每次 429/63 固定消耗 10 个，背包不足时服务端直接
			// 静默丢包，10 秒超时只会白占一轮（2026-11-22 10:32 实测）。
			// 面板的 tumoling_num 不是背包数量（docs/research/mojie-expedition-recon.md），
			// 必须用 2/107 查询道具 6192 的真实持有量。
			tumoLing, tErr := session.GetItemNum(ctx, devilTumoLingItemID)
			if tErr != nil {
				if abort, ok := kit.IsAbortErr(tErr); ok {
					return abort
				}
				// 2/107 是带参请求，老会话上会被静默丢弃（与回忆之境 526/2
				// 同一类问题）。重建连接后先发一个空参只读包建立 PrevAct 链，
				// 再重试一次数量查询；仍然失败才进入 30 分钟冷却。
				slog.Info("魔界远征屠魔令数量查询无回包，重建会话后重试",
					"role_id", session.RoleID(), "err", tErr)
				if rErr := session.EnsureFreshConnection(ctx, 0); rErr != nil {
					return rErr
				}
				_ = resyncCall(protocol.BuildDevilActivityStatusPacket(),
					protocol.ActionIDDevilActivityStatus)
				tumoLing, tErr = session.GetItemNum(ctx, devilTumoLingItemID)
				if tErr != nil {
					if abort, ok := kit.IsAbortErr(tErr); ok {
						return abort
					}
					slog.Info("魔界远征屠魔令数量查询重建后仍无回包，稍后重试",
						"role_id", session.RoleID(), "err", tErr)
					return scheduler.NewCooldown(30*time.Minute, "魔界远征屠魔令数量无回包")
				}
			}
			slog.Info("魔界远征屠魔令数量", "role_id", session.RoleID(),
				"have", tumoLing, "need", devilTumoLingCost)
			reportDevilExpeditionProgress(ctx, panel, tumoLing, true)
			if tumoLing < devilTumoLingCost {
				slog.Info("魔界远征屠魔令不足，跳过全部伙伴挑战",
					"role_id", session.RoleID(), "have", tumoLing, "need", devilTumoLingCost)
				return scheduler.NewCooldown(2*time.Hour, "魔界远征屠魔令不足")
			}

			// 服务端在 start_expedition_single 后推送 notify_enter_mission。
			entryState := devilStateFor(session)

			for _, missionType := range types {
				if ctx.Err() != nil {
					return nil
				}
				name := protocol.DevilMissionName(missionType)
				if capped, detail := devilMaterialCapped(panel, missionType); capped {
					slog.Info("魔界远征本周材料已达上限，跳过该伙伴挑战",
						"role_id", session.RoleID(), "mission", name, "detail", detail)
					continue
				}

				entryState.mu.Lock()
				entryState.entry = devilEntryMissionTown{}
				entryState.mu.Unlock()

				startResp := resyncCall(protocol.BuildDevilStartSinglePacket(missionType),
					protocol.ActionIDDevilStartExpeditionSingle)
				if startResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("魔界远征开始无回包，结束本轮", "role_id", session.RoleID(), "mission", name)
					// 实测该阶段对上下文极敏感，10 分钟重试会持续丢包；改为 1 小时低频探测。
					return scheduler.NewCooldown(time.Hour, "魔界远征开始无回包")
				}
				code, pErr := protocol.ParseDevilResult(startResp.Payload)
				if pErr != nil {
					return scheduler.NewCooldown(10*time.Minute, "魔界远征开始回包解析失败")
				}
				switch code {
				case protocol.DevilResultSuccess:
					// 继续
				case protocol.DevilResultNotEnoughItem:
					slog.Info("魔界远征屠魔令不足，跳过该伙伴挑战",
						"role_id", session.RoleID(), "mission", name)
					continue
				case protocol.DevilResultNoFastTimes:
					// 快速挑战次数耗尽：三类伙伴共用同一配额，继续发送只会
					// 重复得到 86，直接熔断至次日重置。
					slog.Info("魔界远征快速挑战次数不足，熔断至次日重置",
						"role_id", session.RoleID(),
						"mission", name,
						"result_code", code,
						"fast_times", panel.FastTimes,
						"fast_need_soul", panel.FastNeedSoul)
					return scheduler.ErrAttemptsExhausted
				case protocol.DevilResultNoTimes:
					slog.Info("魔界远征挑战次数不足，熔断至次日重置",
						"role_id", session.RoleID(), "mission", name, "result_code", code)
					return scheduler.ErrAttemptsExhausted
				case protocol.DevilActivityClose:
					slog.Info("魔界远征活动已关闭，结束本轮", "role_id", session.RoleID())
					return nil
				default:
					slog.Info("魔界远征开始未成功", "role_id", session.RoleID(),
						"mission", name, "result", code, "result_text", protocol.DevilResultText(code))
					continue
				}

				// 等待 notify_enter_mission 下发城镇。
				waitDeadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(waitDeadline) {
					entryState.mu.Lock()
					town := entryState.entry.townID
					entryState.mu.Unlock()
					if town != 0 {
						break
					}
					if !kit.Sleep(ctx, 100*time.Millisecond) {
						return ctx.Err()
					}
				}
				entryState.mu.Lock()
				town := entryState.entry.townID
				entryState.mu.Unlock()
				if town == 0 {
					town = devilMissionTownFallback[missionType]
				}
				if town == 0 {
					slog.Info("魔界远征未获得关卡城镇，跳过该伙伴挑战",
						"role_id", session.RoleID(), "mission", name)
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					continue
				}

				// 与抓包一致的进入序列。
				_ = resyncCall(protocol.BuildDevilCloseMatchPanelPacket(), protocol.ActionIDDevilCloseMatchPanel)
				_ = resyncCall(protocol.BuildDevilGetSkipWarInfoPacket(), protocol.ActionIDDevilGetSkipWarInfo)
				enterResp := resyncCall(protocol.BuildDevilEnterTownPacket(town), protocol.ActionIDDevilEnterTown)
				if enterResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					return scheduler.NewCooldown(10*time.Minute, "魔界远征进入城镇无回包")
				}
				if enterCode, e := protocol.ParseDevilResult(enterResp.Payload); e != nil || enterCode != protocol.DevilResultSuccess {
					slog.Info("魔界远征进入城镇未成功", "role_id", session.RoleID(),
						"mission", name, "town", town, "result", enterCode)
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					continue
				}
				_ = resyncCall(protocol.BuildDevilGetPlayersPacket(), protocol.ActionIDDevilGetPlayers)

				dataResp := resyncCall(protocol.BuildDevilGetMissionDataPacket(missionType),
					protocol.DevilMissionDataAction(missionType))
				if dataResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					return scheduler.NewCooldown(10*time.Minute, "魔界远征关卡数据无回包")
				}
				data, dErr := protocol.ParseDevilMissionData(missionType, dataResp.Payload)
				if dErr != nil {
					slog.Warn("解析魔界远征关卡数据失败", "role_id", session.RoleID(),
						"mission", name, "err", dErr)
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					continue
				}
				if data.Result != protocol.DevilResultSuccess {
					slog.Info("魔界远征关卡数据未成功", "role_id", session.RoleID(),
						"mission", name, "result", data.Result)
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					continue
				}
				if devilRefinesCapped(data.Refines) {
					slog.Info("魔界远征本周材料已达上限，放弃本次挑战",
						"role_id", session.RoleID(), "mission", name, "refines", data.Refines)
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					continue
				}
				_ = resyncCall(protocol.BuildDevilRejectBuyBoxPacket(), protocol.ActionIDDevilRejectBuyBox)

				teams := devilSortedTeams(data.TeamIDs)
				if len(teams) == 0 {
					slog.Info("魔界远征没有可挑战的怪物队伍", "role_id", session.RoleID(), "mission", name)
					_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
					continue
				}
				// 按队伍逐个尝试：当前队伍战斗失败后切换到下一个队伍。
				//
				// 魔神伙伴（M5）有三个 boss（如帝俊），每个 boss 每周最多 20 个魔灵：
				// 单轮 9 次预算按队伍数量均分（9/3=3 次/只），某只周上限已满或配额
				// 用尽即切到下一只，避免全部次数都压在排序第一的 boss 上。
				budget := maxFights
				perTeamQuota := 0
				if missionType == protocol.DevilMissionMonsterGod {
					budget = devilMonsterGodFightBudget
					if len(teams) > 0 {
						perTeamQuota = budget / len(teams)
						if perTeamQuota == 0 {
							perTeamQuota = 1
						}
					}
				}
				teamIdx := 0
				fights := 0
				teamFights := 0
				consecutiveFailures := 0
				for fights < budget && ctx.Err() == nil && teamIdx < len(teams) {
					teamID := teams[teamIdx]
					if missionType == protocol.DevilMissionMonsterGod {
						if devilTeamSoulCapped(teamID, data, panel) {
							slog.Info("魔界远征该魔神本周魔灵已达上限，切换下一只",
								"role_id", session.RoleID(), "mission", name,
								"team_id", teamID, "team_fights", teamFights)
							teamIdx++
							teamFights = 0
							continue
						}
						if perTeamQuota > 0 && teamFights >= perTeamQuota {
							teamIdx++
							teamFights = 0
							continue
						}
					}
					pos := devilTeamPos(missionType, teamID)
					// 429/17 无回包（官方 response 为空），只发送不等待。
					if sendErr := session.Send(protocol.BuildDevilMoveToPacket(pos[0], pos[1], pos[0], pos[1])); sendErr != nil {
						slog.Info("魔界远征移动发送失败", "role_id", session.RoleID(), "err", sendErr)
						break
					}
					fightResp := resyncCall(protocol.BuildDevilFightMonsterPacket(missionType, teamID),
						protocol.DevilFightAction(missionType), fightTimeout)
					if fightResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Info("魔界远征战斗无回包，结束该伙伴挑战",
							"role_id", session.RoleID(), "mission", name)
						break
					}
					fightCode, fErr := protocol.ParseDevilResult(fightResp.Payload)
					if fErr != nil {
						break
					}
					if fightCode != protocol.DevilResultSuccess {
						consecutiveFailures++
						slog.Info("魔界远征队伍战斗结束", "role_id", session.RoleID(),
							"mission", name, "team_id", teamID, "fights", fights,
							"consecutive_failures", consecutiveFailures,
							"result", fightCode, "result_text", protocol.DevilResultText(fightCode))
						if consecutiveFailures >= devilMaxConsecutiveTeamFailures {
							slog.Info("魔界远征连续多个队伍战斗失败，结束该关卡",
								"role_id", session.RoleID(), "mission", name,
								"consecutive_failures", consecutiveFailures)
							break
						}
						teamIdx++
						teamFights = 0
						continue
					}
					consecutiveFailures = 0
					fights++
					teamFights++
					slog.Info("魔界远征战斗成功", "role_id", session.RoleID(),
						"mission", name, "fights", fights, "team_id", teamID,
						"team_fights", teamFights)

					// 每场战斗后复查本周材料上限。
					refresh := resyncCall(protocol.BuildDevilGetMissionDataPacket(missionType),
						protocol.DevilMissionDataAction(missionType))
					if refresh == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					refreshed, rErr := protocol.ParseDevilMissionData(missionType, refresh.Payload)
					if rErr != nil {
						break
					}
					data = refreshed
					if devilRefinesCapped(refreshed.Refines) {
						slog.Info("魔界远征本周材料已达上限，停止挑战",
							"role_id", session.RoleID(), "mission", name, "fights", fights)
						break
					}
				}
				_ = resyncCall(protocol.BuildDevilGetDeployInfoPacket(), protocol.ActionIDDevilGetDeployInfo)
				_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
				slog.Info("魔界远征该伙伴挑战完成", "role_id", session.RoleID(),
					"mission", name, "fights", fights)
			}
			return nil
		},
		scheduler.WithReturnToTown(),
	)
}

// devilMaterialCapped 判断面板显示的本周材料是否达到上限。
func devilMaterialCapped(panel *protocol.DevilMatchPanel, missionType uint8) (bool, string) {
	if panel == nil {
		return false, ""
	}
	switch missionType {
	case protocol.DevilMissionYinYang:
		if panel.WeekStoneMax > 0 && panel.WeekStone >= panel.WeekStoneMax {
			return true, fmt.Sprintf("阴阳石 %d/%d", panel.WeekStone, panel.WeekStoneMax)
		}
	case protocol.DevilMissionHermit:
		if panel.WeekStone2Max > 0 && panel.WeekStone2 >= panel.WeekStone2Max {
			return true, fmt.Sprintf("隐仙石 %d/%d", panel.WeekStone2, panel.WeekStone2Max)
		}
	case protocol.DevilMissionMonsterGod:
		if len(panel.Souls) == 0 {
			return false, ""
		}
		minWeek := panel.Souls[0].WeekSoul
		for _, s := range panel.Souls {
			if s.WeekSoul < s.WeekMaxSoul {
				return false, ""
			}
			if s.WeekSoul < minWeek {
				minWeek = s.WeekSoul
			}
		}
		return true, fmt.Sprintf("魔灵 %d/%d", minWeek, panel.Souls[0].WeekMaxSoul)
	}
	return false, ""
}

// devilRefinesCapped 判断关卡内炼化进度是否全部达到本周上限。
// devilRefineForTeam 在关卡 refines 中查找指定 boss 的周进度。
func devilRefineForTeam(data *protocol.DevilMissionData, teamID int32) (protocol.DevilRefine, bool) {
	if data == nil {
		return protocol.DevilRefine{}, false
	}
	for _, r := range data.Refines {
		if r.RoleID == teamID {
			return r, true
		}
	}
	return protocol.DevilRefine{}, false
}

// devilSoulForTeam 在匹配面板 soul_arr 中查找指定 boss 的周进度。
func devilSoulForTeam(panel *protocol.DevilMatchPanel, teamID int32) (protocol.DevilSoul, bool) {
	if panel == nil {
		return protocol.DevilSoul{}, false
	}
	for _, s := range panel.Souls {
		if s.RoleID == teamID {
			return s, true
		}
	}
	return protocol.DevilSoul{}, false
}

// devilTeamSoulCapped 判断某个魔神本周魔灵是否已达上限。
// 优先使用关卡 refines（M5 带 RoleID），缺失时回退到面板 soul_arr。
func devilTeamSoulCapped(teamID int32, data *protocol.DevilMissionData, panel *protocol.DevilMatchPanel) bool {
	if r, ok := devilRefineForTeam(data, teamID); ok {
		limit := r.WeekMax
		if limit <= 0 {
			limit = devilSoulWeekCapFallback
		}
		return r.Week >= limit
	}
	if s, ok := devilSoulForTeam(panel, teamID); ok {
		limit := s.WeekMaxSoul
		if limit <= 0 {
			limit = devilSoulWeekCapFallback
		}
		return s.WeekSoul >= limit
	}
	return false
}

func devilRefinesCapped(refines []protocol.DevilRefine) bool {
	if len(refines) == 0 {
		return false
	}
	for _, r := range refines {
		if r.WeekMax <= 0 || r.Week < r.WeekMax {
			return false
		}
	}
	return true
}

// devilSortedTeams 返回升序排列的怪物队伍编号（客户端按 id 降序展示，先打最小 id）。
func devilSortedTeams(ids []int32) []int32 {
	out := append([]int32(nil), ids...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// devilWithinOpenWindow 判断当前是否处于魔界远征活动窗口（周五 00:05 ~ 周一 00:05，
// 按星期近似：周五/周六/周日）。窗口内功能未开放按普通批次重试，窗口外按下次
// 开放时间唤醒。
func devilWithinOpenWindow(now time.Time) bool {
	switch now.Weekday() {
	case time.Friday, time.Saturday, time.Sunday:
		return true
	default:
		return false
	}
}

// nextDevilOpenAt 返回下一次魔界远征开放时刻（每周五 00:05，活动持续五六日）。
func nextDevilOpenAt(now time.Time) time.Time {
	open := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, now.Location())
	for open.Weekday() != time.Friday {
		open = open.AddDate(0, 0, 1)
	}
	if !now.Before(open) {
		open = open.AddDate(0, 0, 7)
	}
	return open
}

// reportDevilExpeditionProgress 向调度面板上报魔界远征屠魔令、阴阳石、隐仙石与魔神魔灵进度。
func reportDevilExpeditionProgress(ctx context.Context, panel *protocol.DevilMatchPanel, tumoLing int32, exactTumo bool) {
	if panel == nil {
		return
	}
	var mgTotal, mgWeek, mgWeekMax int32
	for _, s := range panel.Souls {
		wMax := s.WeekMaxSoul
		if wMax <= 0 {
			wMax = devilSoulWeekCapFallback
		}
		mgTotal += s.TotalSoul
		mgWeek += s.WeekSoul
		mgWeekMax += wMax
	}
	tumoLabel := fmt.Sprintf("%d 个", tumoLing)
	if !exactTumo && tumoLing == 0 {
		tumoLabel = "0 个"
	}
	summary := fmt.Sprintf("屠魔令 %s · 阴阳石 %d/%d(累计%d) · 隐仙石 %d/%d(累计%d) · 魔神 %d/%d(累计%d)",
		tumoLabel,
		panel.WeekStone, panel.WeekStoneMax, panel.TotalStone,
		panel.WeekStone2, panel.WeekStone2Max, panel.TotalStone2,
		mgWeek, mgWeekMax, mgTotal,
	)
	items := []scheduler.ProgressItem{
		{
			Key:    "tumoling",
			Label:  "屠魔令",
			Detail: fmt.Sprintf("当前持有 %d 个（单次远征消耗 %d 个）", tumoLing, devilTumoLingCost),
			Status: func() string {
				if tumoLing >= devilTumoLingCost {
					return "done"
				}
				return "blocked"
			}(),
		},
		{
			Key:    "yinyang",
			Label:  "双生 · 阴阳石",
			Detail: fmt.Sprintf("已获得 %d 个 · 本周 %d/%d", panel.TotalStone, panel.WeekStone, panel.WeekStoneMax),
			Status: func() string {
				if panel.WeekStoneMax > 0 && panel.WeekStone >= panel.WeekStoneMax {
					return "done"
				}
				return "pending"
			}(),
		},
		{
			Key:    "hermit",
			Label:  "隐仙 · 隐仙石",
			Detail: fmt.Sprintf("已获得 %d 个 · 本周 %d/%d", panel.TotalStone2, panel.WeekStone2, panel.WeekStone2Max),
			Status: func() string {
				if panel.WeekStone2Max > 0 && panel.WeekStone2 >= panel.WeekStone2Max {
					return "done"
				}
				return "pending"
			}(),
		},
	}
	for idx, s := range panel.Souls {
		wMax := s.WeekMaxSoul
		if wMax <= 0 {
			wMax = devilSoulWeekCapFallback
		}
		st := "pending"
		if s.WeekSoul >= wMax {
			st = "done"
		}
		items = append(items, scheduler.ProgressItem{
			Key:    fmt.Sprintf("soul_%d", s.RoleID),
			Label:  fmt.Sprintf("魔神 #%d（角色ID %d）", idx+1, s.RoleID),
			Detail: fmt.Sprintf("已获得 %d 个 · 本周 %d/%d", s.TotalSoul, s.WeekSoul, wMax),
			Status: st,
		})
	}
	scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
		Summary: summary,
		Items:   items,
	})
}
