// 本文件实现魔界远征自动化 (Mod_DevilExpedition_Base, Module 429)。
//
// 抓包与 SWF 基准:
//   - 单人速通抓包: /tmp/mojieyuanzheng.pcapng（2026-11-14，qq s0）
//   - 普通 4 关 + 召唤替身: Main.swf / devil_expedition_ready.swf (Mod_DevilExpedition_Base)
//
// 双通道链路:
//  1. 速通单人通道（优先，0 道缘 0 元宝，需 fast_times > 0）:
//     activity_status(429/1) → open_match_panel(429/2) → start_expedition_single(429/63)
//     → enter_town(429/13) → get_mission_data_m5/6/7(429/57|68|74)
//     → move_to(429/17) → fight_monster_m5/6/7(429/58|69|75) → quit(429/29)
//  2. 普通自动通道（兜底，fast_times == 0 且 道缘 >= 400 时启用，消耗 10 屠魔令 + 400 道缘，0 元宝）:
//     create_team(429/5) → call_substitute(429/64, pos=2,3) → start_expedition(429/11)
//     → M1 妖魔道(429/24,25,30) → M2 幻阵(429/32,33,36) → M3 符文(429/50,51,53)
//     → [若本周未击杀 Boss: M4(429/37,38)] → M5/6/7 炼化 → quit(429/29)
//     （普通通关累计满 10 个魔灵/阴阳石后自动获得速通券，后续轮次无缝切回 0 道缘速通通道）
//
// 规则与安全红线:
//   - 智能防浪费选关: 按本周剩余缺口降序挑战，剩余缺口 < 5 的小尾巴延后，
//     避免为了最后 1~4 个石头消耗 10 屠魔令而耽误大缺口伙伴；
//   - 严守 0 元宝红线: 绝不调用 get_clue(429/54)、revive_teammate、inspire、
//     accept_buy_box/get_buy_box 等任何可能消耗元宝的接口。
package social

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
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

// devilTumoLingCost 每次远征消耗的屠魔令数量。
// 用户 2026-11-22 确认线上为 10（静态表描述为 5，以线上为准）。
const devilTumoLingCost int32 = 10

// devilNormalDaoYuanCost 普通通道召唤 2 名替身所需道缘（200×2=400 道缘，0 元宝）。
// 核对自 devil_expedition_ready.swf McDevilExpeditionReady.CallDaoYuanCost = 200。
const devilNormalDaoYuanCost int32 = 400

// devilSmallTailThreshold 本周剩余缺口低于该阈值视为“小尾巴”，延后至大缺口伙伴之后挑战，
// 避免在屠魔令有限时为 1~4 个石头浪费整张 10 屠魔令门票。
const devilSmallTailThreshold int32 = 5

// devilM2LastAreaID 第二关迷宫幻阵终点区域编号（DevilExpeditionMapView.LastAreaId = 4）。
const devilM2LastAreaID int32 = 4

// devilRefreshDegradeThreshold 战后刷新连续失败达到该次数后，缩短单次刷新探测超时
// （仍不因刷新失败退出战斗循环，保证花了 10 屠魔令能打满 9 场；仅当同时出现战斗失败时才提前收尾）。
const devilRefreshDegradeThreshold = 2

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

func (s *devilEntryState) reset() {
	s.mu.Lock()
	s.entry = devilEntryMissionTown{}
	s.mu.Unlock()
}

func (s *devilEntryState) get() devilEntryMissionTown {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entry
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
		if len(pkt.Payload) < 8 {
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

type devilResyncFn func(pkt *protocol.Packet, act uint32, timeout ...time.Duration) *protocol.Packet

// NewDevilExpeditionRoutine 构造魔界远征对战任务（速通单人优先 + 普通 0 元宝自动兜底）。
func NewDevilExpeditionRoutine() scheduler.ActivityRoutine {
	const callTimeout = 10 * time.Second
	const fightTimeout = 25 * time.Second
	const maxFights = 20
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
				"is_complete", panel.IsComplete, "souls", len(panel.Souls),
			)

			reportDevilExpeditionProgress(ctx, panel, panel.TumoLingNum, false)

			if panel.TumoLingNum <= 0 {
				slog.Info("魔界远征屠魔令为 0，跳过所有伙伴挑战", "role_id", session.RoleID())
				return scheduler.NewCooldown(time.Hour, "魔界远征屠魔令不足")
			}

			orderedTypes := devilSelectMissionOrder(panel)
			if len(orderedTypes) == 0 {
				slog.Info("魔界远征本周三伙伴材料均已达上限，无需挑战", "role_id", session.RoleID())
				return nil
			}

			tumoLing, tErr := session.GetItemNum(ctx, devilTumoLingItemID)
			if tErr != nil {
				if abort, ok := kit.IsAbortErr(tErr); ok {
					return abort
				}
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

			entryState := devilStateFor(session)
			remainingTumoLing := tumoLing
			daoYuanExhausted := false

			slog.Info("魔界远征智能选关顺序", "role_id", session.RoleID(),
				"order", devilMissionOrderSummary(panel, orderedTypes),
				"fast_times", panel.FastTimes,
				"dao_yuan", session.GetPlayerState().DaoYuan)

			for _, missionType := range orderedTypes {
				if ctx.Err() != nil {
					return nil
				}
				name := protocol.DevilMissionName(missionType)
				if capped, detail := devilMaterialCapped(panel, missionType); capped {
					slog.Info("魔界远征本周材料已达上限，跳过该伙伴挑战",
						"role_id", session.RoleID(), "mission", name, "detail", detail)
					continue
				}
				if remainingTumoLing < devilTumoLingCost {
					slog.Info("魔界远征剩余屠魔令不足，停止后续伙伴挑战",
						"role_id", session.RoleID(), "mission", name,
						"remaining", remainingTumoLing, "need", devilTumoLingCost)
					break
				}

				daoYuan := session.GetPlayerState().DaoYuan
				canNormalFallback := !daoYuanExhausted && daoYuan >= devilNormalDaoYuanCost

				// 当面板明确 fast_times == 0 且道缘充足时，直接走 0 元宝普通通道（省去必然返回 86 的 429/63）。
				useNormal := panel.FastTimes <= 0 && canNormalFallback
				entered := false

				if !useNormal {
					entryState.reset()
					startResp := resyncCall(protocol.BuildDevilStartSinglePacket(missionType),
						protocol.ActionIDDevilStartExpeditionSingle)
					if startResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Info("魔界远征开始无回包，结束本轮", "role_id", session.RoleID(), "mission", name)
						return scheduler.NewCooldown(time.Hour, "魔界远征开始无回包")
					}
					code, pErr := protocol.ParseDevilResult(startResp.Payload)
					if pErr != nil {
						return scheduler.NewCooldown(10*time.Minute, "魔界远征开始回包解析失败")
					}
					switch code {
					case protocol.DevilResultSuccess:
						entered = true
						if err := runDevilRefineStage(
							ctx, session, caller, resyncCall, entryState, panel,
							missionType, maxFights, devilMaxConsecutiveTeamFailures, fightTimeout,
						); err != nil {
							return err
						}
					case protocol.DevilResultNotEnoughItem:
						slog.Info("魔界远征屠魔令不足，跳过该伙伴挑战",
							"role_id", session.RoleID(), "mission", name)
						continue
					case protocol.DevilResultNoFastTimes:
						if canNormalFallback {
							slog.Info("魔界远征速通次数不足，切换 0 元宝普通替身通道",
								"role_id", session.RoleID(), "mission", name, "dao_yuan", daoYuan)
							useNormal = true
						} else {
							slog.Info("魔界远征快速挑战次数不足且道缘不足以召唤替身，熔断至次日重置",
								"role_id", session.RoleID(),
								"mission", name,
								"result_code", code,
								"fast_times", panel.FastTimes,
								"fast_need_soul", panel.FastNeedSoul,
								"dao_yuan", daoYuan)
							return scheduler.ErrAttemptsExhausted
						}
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
				}

				if useNormal {
					ran, noDaoYuan, stageFailed, nErr := runDevilNormalToRefine(
						ctx, session, caller, resyncCall, entryState, panel,
						missionType, maxFights, devilMaxConsecutiveTeamFailures, fightTimeout,
					)
					if nErr != nil {
						return nErr
					}
					if noDaoYuan {
						daoYuanExhausted = true
						slog.Info("魔界远征道缘不足，停止普通替身通道并熔断",
							"role_id", session.RoleID(), "mission", name)
						return scheduler.ErrAttemptsExhausted
					}
					entered = ran
					if stageFailed {
						slog.Info("魔界远征普通通道前置关卡未通关，停止本轮后续重试避免浪费门票",
							"role_id", session.RoleID(), "mission", name)
						break
					}
				}

				if entered {
					if remainingTumoLing >= devilTumoLingCost {
						remainingTumoLing -= devilTumoLingCost
					}
					// 战后刷新一次匹配面板：普通通道攒够 10 个魔灵/阴阳石后 fast_times 会自动补票，
					// 下一轮即可无缝切回 0 道缘速通单人通道，同时即时更新前端进度条。
					if freshResp := resyncCall(protocol.BuildDevilMatchPanelPacket(),
						protocol.ActionIDDevilMatchPanel); freshResp != nil {
						if freshPanel, fPErr := protocol.ParseDevilMatchPanel(freshResp.Payload); fPErr == nil &&
							freshPanel.Result == protocol.DevilResultSuccess {
							panel = freshPanel
							reportDevilExpeditionProgress(ctx, panel, remainingTumoLing, true)
						}
					}
				}
			}
			return nil
		},
		scheduler.WithReturnToTown(),
	)
}

// waitDevilMissionTown 等待服务端推送 429/12 notify_enter_mission，返回非 0 城镇号。
func waitDevilMissionTown(ctx context.Context, entryState *devilEntryState, expectedMission int32, fallbackTown int32) (devilEntryMissionTown, error) {
	waitDeadline := time.Now().Add(3 * time.Second)
	softDeadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(waitDeadline) {
		e := entryState.get()
		if e.townID != 0 {
			if expectedMission == 0 || e.missionID == expectedMission || time.Now().After(softDeadline) {
				return e, nil
			}
		}
		if !kit.Sleep(ctx, 100*time.Millisecond) {
			return devilEntryMissionTown{}, ctx.Err()
		}
	}
	e := entryState.get()
	if e.townID == 0 && fallbackTown != 0 {
		e.townID = fallbackTown
	}
	return e, nil
}

// enterDevilStageTown 进入当前远征关卡城镇并拉取场景玩家列表。
func enterDevilStageTown(session *client.RoleSession, caller *kit.Caller, resyncCall devilResyncFn, town int32, label string) (bool, error) {
	enterResp := resyncCall(protocol.BuildDevilEnterTownPacket(town), protocol.ActionIDDevilEnterTown)
	if enterResp == nil {
		if abort := caller.AbortErr(); abort != nil {
			return false, abort
		}
		return false, scheduler.NewCooldown(10*time.Minute, "魔界远征进入城镇无回包")
	}
	if enterCode, e := protocol.ParseDevilResult(enterResp.Payload); e != nil || enterCode != protocol.DevilResultSuccess {
		slog.Info("魔界远征进入城镇未成功", "role_id", session.RoleID(),
			"stage", label, "town", town, "result", enterCode)
		return false, nil
	}
	_ = resyncCall(protocol.BuildDevilGetPlayersPacket(), protocol.ActionIDDevilGetPlayers)
	return true, nil
}

// runDevilRefineStage 执行 M5/M6/M7 炼化关卡进入、战斗循环与退场。
func runDevilRefineStage(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	resyncCall devilResyncFn,
	entryState *devilEntryState,
	panel *protocol.DevilMatchPanel,
	missionType uint8,
	maxFights int,
	maxConsecutiveTeamFailures int,
	fightTimeout time.Duration,
) error {
	name := protocol.DevilMissionName(missionType)
	expectedMission := devilRefineMissionID(missionType)
	entry, wErr := waitDevilMissionTown(ctx, entryState, expectedMission, devilMissionTownFallback[missionType])
	if wErr != nil {
		return wErr
	}
	town := entry.townID
	if town == 0 {
		slog.Info("魔界远征未获得关卡城镇，跳过该伙伴挑战",
			"role_id", session.RoleID(), "mission", name)
		_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
		return nil
	}

	_ = resyncCall(protocol.BuildDevilCloseMatchPanelPacket(), protocol.ActionIDDevilCloseMatchPanel)
	_ = resyncCall(protocol.BuildDevilGetSkipWarInfoPacket(), protocol.ActionIDDevilGetSkipWarInfo)
	enteredTown, eErr := enterDevilStageTown(session, caller, resyncCall, town, name)
	if eErr != nil {
		return eErr
	}
	if !enteredTown {
		_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
		return nil
	}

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
		return nil
	}
	if data.Result != protocol.DevilResultSuccess {
		slog.Info("魔界远征关卡数据未成功", "role_id", session.RoleID(),
			"mission", name, "result", data.Result)
		_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
		return nil
	}
	if devilRefinesCapped(data.Refines) {
		slog.Info("魔界远征本周材料已达上限，放弃本次挑战",
			"role_id", session.RoleID(), "mission", name, "refines", data.Refines)
		_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
		return nil
	}
	_ = resyncCall(protocol.BuildDevilRejectBuyBoxPacket(), protocol.ActionIDDevilRejectBuyBox)

	teams := devilSortedTeams(data.TeamIDs)
	if len(teams) == 0 {
		slog.Info("魔界远征没有可挑战的怪物队伍", "role_id", session.RoleID(), "mission", name)
		_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
		return nil
	}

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
	consecutiveRefreshErrors := 0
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
				"consecutive_refresh_errors", consecutiveRefreshErrors,
				"result", fightCode, "result_text", protocol.DevilResultText(fightCode))
			if consecutiveFailures >= maxConsecutiveTeamFailures ||
				(consecutiveRefreshErrors >= devilRefreshDegradeThreshold && consecutiveFailures >= 1) {
				slog.Info("魔界远征战斗失败（或伴随连续刷新失败），结束该关卡",
					"role_id", session.RoleID(), "mission", name,
					"consecutive_failures", consecutiveFailures,
					"consecutive_refresh_errors", consecutiveRefreshErrors)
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
		// 刷新仅用于判断是否已达本周上限：单次乃至多次刷新丢包/超时绝不直接退出整轮副本，
		// 跳过本轮上限检查继续打下一场（仅在战斗本身也失败或会话断开时才退出），
		// 保证消耗 10 屠魔令后一定打满全部场次，不出现“打 1 场就退出白扔 8 场”。
		var refresh *protocol.Packet
		if consecutiveRefreshErrors >= devilRefreshDegradeThreshold {
			refresh = resyncCall(protocol.BuildDevilGetMissionDataPacket(missionType),
				protocol.DevilMissionDataAction(missionType), 3*time.Second)
		} else {
			refresh = resyncCall(protocol.BuildDevilGetMissionDataPacket(missionType),
				protocol.DevilMissionDataAction(missionType))
		}
		if refresh == nil {
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			consecutiveRefreshErrors++
			slog.Warn("魔界远征战后刷新关卡数据无回包，跳过本轮上限检查继续下一场",
				"role_id", session.RoleID(), "mission", name,
				"fights", fights, "consecutive_refresh_errors", consecutiveRefreshErrors)
			continue
		}
		refreshed, rErr := protocol.ParseDevilMissionData(missionType, refresh.Payload)
		if rErr != nil {
			consecutiveRefreshErrors++
			slog.Warn("魔界远征战后解析关卡数据失败，跳过本轮上限检查继续下一场",
				"role_id", session.RoleID(), "mission", name,
				"fights", fights, "consecutive_refresh_errors", consecutiveRefreshErrors, "err", rErr)
			continue
		}
		consecutiveRefreshErrors = 0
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
	return nil
}

// runDevilNormalToRefine 执行 0 元宝普通替身通道：
// create_team(429/5) → call_substitute(429/64, pos=2,3) → start_expedition(429/11)
// → M1 → M2 → M3 → (若本周未击杀 Boss: M4) → M5/6/7 炼化。
//
// 返回 (是否已消耗门票开始远征, 是否因道缘不足失败, 需立即中断的错误)。
func runDevilNormalToRefine(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	resyncCall devilResyncFn,
	entryState *devilEntryState,
	panel *protocol.DevilMatchPanel,
	missionType uint8,
	maxFights int,
	maxConsecutiveTeamFailures int,
	fightTimeout time.Duration,
) (bool, bool, bool, error) {
	name := protocol.DevilMissionName(missionType)
	slog.Info("魔界远征启动 0 元宝普通替身通道",
		"role_id", session.RoleID(), "target_mission", name,
		"is_complete", panel.IsComplete, "dao_yuan", session.GetPlayerState().DaoYuan)

	// 1. 创建私人房间（密码防路人误入）。
	createResp := resyncCall(protocol.BuildDevilCreateTeamPacket("远征", "8888"),
		protocol.ActionIDDevilCreateTeam)
	if createResp == nil {
		if abort := caller.AbortErr(); abort != nil {
			return false, false, false, abort
		}
		slog.Info("魔界远征创建房间无回包", "role_id", session.RoleID())
		return false, false, false, nil
	}
	createCode, err := protocol.ParseDevilResult(createResp.Payload)
	if err != nil {
		return false, false, false, nil
	}
	if createCode == protocol.DevilResultHaveTeam {
		var statusCode uint8
		var tsMission, tsTown int32
		if tsResp := resyncCall(protocol.BuildDevilGetTeamStatusPacket(), protocol.ActionIDDevilGetTeamStatus); tsResp != nil && len(tsResp.Payload) >= 9 {
			r := protocol.NewReader(tsResp.Payload)
			statusCode, _ = r.ReadUint8()
			tsMission, _ = r.ReadInt32()
			tsTown, _ = r.ReadInt32()
		}
		var leaveCode, quitCode uint8
		if lr := resyncCall(protocol.BuildDevilLeaveTeamPacket(), protocol.ActionIDDevilLeaveTeam); lr != nil {
			leaveCode, _ = protocol.ParseDevilResult(lr.Payload)
		}
		if qr := resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit); qr != nil {
			quitCode, _ = protocol.ParseDevilResult(qr.Payload)
		}
		slog.Info("魔界远征创建房间遇到已有队伍，尝试离队/退出后重试",
			"role_id", session.RoleID(),
			"team_status", statusCode, "mission_id", tsMission, "town_id", tsTown,
			"leave_result", leaveCode, "quit_result", quitCode)
		createResp = resyncCall(protocol.BuildDevilCreateTeamPacket("远征", "8888"),
			protocol.ActionIDDevilCreateTeam)
		if createResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, false, false, abort
			}
			return false, false, false, nil
		}
		if createCode, err = protocol.ParseDevilResult(createResp.Payload); err != nil {
			return false, false, false, nil
		}
	}
	if createCode != protocol.DevilResultSuccess {
		slog.Info("魔界远征创建房间失败", "role_id", session.RoleID(),
			"result", createCode, "result_text", protocol.DevilResultText(createCode))
		return false, createCode == protocol.DevilResultNotEnoughDaoYuan, false, nil
	}

	leaveRoom := func() {
		_ = resyncCall(protocol.BuildDevilLeaveTeamPacket(), protocol.ActionIDDevilLeaveTeam)
	}

	// 2. 召唤 2 名替身（pos=2, pos=3；200 道缘/名，共 400 道缘，0 元宝）。
	for _, pos := range []int32{2, 3} {
		subResp := resyncCall(protocol.BuildDevilCallSubstitutePacket(pos),
			protocol.ActionIDDevilCallSubstitute)
		if subResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, false, false, abort
			}
			leaveRoom()
			return false, false, false, nil
		}
		subCode, sErr := protocol.ParseDevilResult(subResp.Payload)
		if sErr != nil || subCode != protocol.DevilResultSuccess {
			slog.Info("魔界远征召唤替身失败", "role_id", session.RoleID(),
				"pos", pos, "result", subCode, "result_text", protocol.DevilResultText(subCode))
			leaveRoom()
			return false, subCode == protocol.DevilResultNotEnoughDaoYuan, false, nil
		}
	}

	// 3. 出征进入第一关。
	entryState.reset()
	startResp := resyncCall(protocol.BuildDevilStartExpeditionPacket(),
		protocol.ActionIDDevilStartExpedition)
	if startResp == nil {
		if abort := caller.AbortErr(); abort != nil {
			return false, false, false, abort
		}
		leaveRoom()
		return false, false, false, nil
	}
	startCode, sErr := protocol.ParseDevilResult(startResp.Payload)
	if sErr != nil || startCode != protocol.DevilResultSuccess {
		slog.Info("魔界远征普通出征失败", "role_id", session.RoleID(),
			"result", startCode, "result_text", protocol.DevilResultText(startCode))
		leaveRoom()
		return false, startCode == protocol.DevilResultNotEnoughDaoYuan, false, nil
	}

	// 一旦 start_expedition 成功，已消耗 10 屠魔令 + 400 道缘进入副本；
	// 任何提前退出必须调用 429/29 quit 避免卡在副本里。
	_ = resyncCall(protocol.BuildDevilCloseMatchPanelPacket(), protocol.ActionIDDevilCloseMatchPanel)
	_ = resyncCall(protocol.BuildDevilGetSkipWarInfoPacket(), protocol.ActionIDDevilGetSkipWarInfo)

	quitExpedition := func(reason string) {
		slog.Info("魔界远征普通通道提前退出", "role_id", session.RoleID(), "reason", reason)
		_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
	}

	// === 第一关 (M1 妖魔道) ===
	if ok, m1Err := runDevilNormalM1(ctx, session, caller, resyncCall, entryState, fightTimeout); m1Err != nil {
		return true, false, true, m1Err
	} else if !ok {
		quitExpedition("M1 未能通关")
		return true, false, true, nil
	}

	// === 第二关 (M2 迷宫幻阵) ===
	if ok, m2Err := runDevilNormalM2(ctx, session, caller, resyncCall, entryState, fightTimeout); m2Err != nil {
		return true, false, true, m2Err
	} else if !ok {
		quitExpedition("M2 未能通关")
		return true, false, true, nil
	}

	// === 第三关 (M3 符文解封，0 元宝不调用 get_clue) ===
	if ok, m3Err := runDevilNormalM3(ctx, session, caller, resyncCall, entryState, fightTimeout); m3Err != nil {
		return true, false, true, m3Err
	} else if !ok {
		quitExpedition("M3 未能通关")
		return true, false, true, nil
	}

	// === M3 传送门分流（与 DevilExpeditionMapView::onPortal 完全一致） ===
	if panel.IsComplete == 1 {
		// 本周已击杀过 Boss，直接传送进目标炼化关 (M5/M6/M7)！
		entryState.reset()
		nextResp := resyncCall(protocol.BuildDevilEnterNextMissionPacket(missionType),
			protocol.ActionIDDevilEnterNextMission)
		if nextResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return true, false, true, abort
			}
			quitExpedition("M3→炼化传送无回包")
			return true, false, true, nil
		}
		if code, nErr := protocol.ParseDevilResult(nextResp.Payload); nErr != nil || code != protocol.DevilResultSuccess {
			slog.Info("魔界远征 M3 直通炼化失败", "role_id", session.RoleID(),
				"target", name, "result", code, "result_text", protocol.DevilResultText(code))
			quitExpedition("M3→炼化传送失败")
			return true, false, true, nil
		}
	} else {
		// 本周尚未击杀 Boss：先传送进 M4 击杀 Boss，再尝试进目标炼化关。
		entryState.reset()
		nextResp := resyncCall(protocol.BuildDevilEnterNextMissionPacket(protocol.DevilMissionNext),
			protocol.ActionIDDevilEnterNextMission)
		if nextResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return true, false, true, abort
			}
			quitExpedition("M3→M4 传送无回包")
			return true, false, true, nil
		}
		if code, nErr := protocol.ParseDevilResult(nextResp.Payload); nErr != nil || code != protocol.DevilResultSuccess {
			slog.Info("魔界远征 M3→M4 传送失败", "role_id", session.RoleID(),
				"result", code, "result_text", protocol.DevilResultText(code))
			quitExpedition("M3→M4 传送失败")
			return true, false, true, nil
		}
		bossDead, m4Err := runDevilNormalM4(ctx, session, caller, resyncCall, entryState, fightTimeout)
		if m4Err != nil {
			return true, false, true, m4Err
		}
		if !bossDead {
			quitExpedition("M4 Boss 未击杀")
			return true, false, true, nil
		}
		// Boss 已击杀，尝试继续进入炼化关；若服务端本轮直接结束则安全退出。
		entryState.reset()
		toRefineResp := resyncCall(protocol.BuildDevilEnterNextMissionPacket(missionType),
			protocol.ActionIDDevilEnterNextMission)
		if toRefineResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return true, false, true, abort
			}
			quitExpedition("M4 击杀后结束本轮")
			return true, false, true, nil
		}
		if code, nErr := protocol.ParseDevilResult(toRefineResp.Payload); nErr != nil || code != protocol.DevilResultSuccess {
			slog.Info("魔界远征 M4 Boss 击杀后无法直通炼化，结束本轮（下轮将直通炼化）",
				"role_id", session.RoleID(), "result", code, "result_text", protocol.DevilResultText(code))
			_ = resyncCall(protocol.BuildDevilQuitPacket(), protocol.ActionIDDevilQuit)
			return true, false, true, nil
		}
	}

	// === M5/M6/M7 炼化关（复用统一战斗循环 + 退场） ===
	if err := runDevilRefineStage(
		ctx, session, caller, resyncCall, entryState, panel,
		missionType, maxFights, maxConsecutiveTeamFailures, fightTimeout,
	); err != nil {
		return true, false, false, err
	}
	return true, false, false, nil
}

func runDevilNormalM1(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	resyncCall devilResyncFn,
	entryState *devilEntryState,
	fightTimeout time.Duration,
) (bool, error) {
	entry, err := waitDevilMissionTown(ctx, entryState, 1, 0)
	if err != nil {
		return false, err
	}
	if entry.townID == 0 {
		return false, nil
	}
	entered, err := enterDevilStageTown(session, caller, resyncCall, entry.townID, "M1")
	if err != nil || !entered {
		return false, err
	}
	dataResp := resyncCall(protocol.BuildDevilGetMissionDataM1Packet(), protocol.ActionIDDevilGetMissionDataM1)
	if dataResp == nil {
		return false, caller.AbortErr()
	}
	m1, err := protocol.ParseDevilMissionM1(dataResp.Payload)
	if err != nil || m1.Result != protocol.DevilResultSuccess {
		slog.Warn("魔界远征 M1 数据失败", "role_id", session.RoleID(), "err", err)
		return false, nil
	}
	slog.Info("魔界远征进入 M1", "role_id", session.RoleID(),
		"kill", m1.KillNum, "max_kill", m1.MaxKillNum, "teams", len(m1.TeamIDs), "boxes", len(m1.Boxes))

	const maxM1Fights = 25
	for i := 0; i < maxM1Fights && ctx.Err() == nil; i++ {
		if len(m1.Boxes) > 0 || (m1.MaxKillNum > 0 && m1.KillNum >= m1.MaxKillNum) {
			break
		}
		teams := devilOrderM1Teams(m1.TeamIDs)
		if len(teams) == 0 {
			break
		}
		targetID := teams[0]
		fResp := resyncCall(protocol.BuildDevilFightMonsterM1Packet(targetID),
			protocol.ActionIDDevilFightMonsterM1, fightTimeout)
		if fResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			break
		}
		code, fErr := protocol.ParseDevilResult(fResp.Payload)
		if fErr != nil {
			break
		}
		if code == protocol.DevilResultMaxKill {
			break
		}
		if code == protocol.DevilResultNoLife || code == protocol.DevilResultIsDead {
			slog.Info("魔界远征 M1 角色阵亡/生命耗尽", "role_id", session.RoleID(), "result", code)
			return false, nil
		}
		ref := resyncCall(protocol.BuildDevilGetMissionDataM1Packet(), protocol.ActionIDDevilGetMissionDataM1)
		if ref == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			continue
		}
		if parsed, pErr := protocol.ParseDevilMissionM1(ref.Payload); pErr == nil && parsed.Result == protocol.DevilResultSuccess {
			m1 = parsed
			if len(m1.Boxes) > 0 || m1.KillNum%5 == 0 {
				slog.Info("魔界远征 M1 进度", "role_id", session.RoleID(),
					"last_team", targetID, "kill", m1.KillNum, "max_kill", m1.MaxKillNum,
					"teams_left", len(m1.TeamIDs), "boxes", len(m1.Boxes))
			}
		}
	}

	for _, b := range m1.Boxes {
		if b.PlayerID == 0 {
			_ = resyncCall(protocol.BuildDevilGetBoxM1Packet(b.BoxID), protocol.ActionIDDevilGetBoxM1)
		}
	}

	entryState.reset()
	nextResp := resyncCall(protocol.BuildDevilEnterNextMissionPacket(protocol.DevilMissionNext),
		protocol.ActionIDDevilEnterNextMission)
	if nextResp == nil {
		return false, caller.AbortErr()
	}
	code, err := protocol.ParseDevilResult(nextResp.Payload)
	if err != nil || code != protocol.DevilResultSuccess {
		slog.Info("魔界远征 M1→M2 传送失败", "role_id", session.RoleID(),
			"result", code, "result_text", protocol.DevilResultText(code))
		return false, nil
	}
	slog.Info("魔界远征 M1 通关，进入 M2", "role_id", session.RoleID(), "kill", m1.KillNum)
	return true, nil
}

func devilMyM2AreaID(members []protocol.DevilMember) int32 {
	for _, m := range members {
		if m.IsLeader == 1 && m.MissionID == 2 {
			return m.AreaID
		}
	}
	for _, m := range members {
		if m.IsSubstitute == 0 && m.MissionID == 2 {
			return m.AreaID
		}
	}
	for _, m := range members {
		if m.MissionID == 2 {
			return m.AreaID
		}
	}
	return 0
}

type devilM2DoorKey struct {
	areaID int32
	doorID int32
}

func pickDevilM2Door(m2 *protocol.DevilMissionM2Data, myArea int32, tried map[devilM2DoorKey]bool) (int32, int32, bool) {
	if m2 == nil || len(m2.Areas) == 0 {
		return 0, 0, false
	}
	pickFrom := func(areaID int32, doors []protocol.DevilDoorM2) (int32, bool) {
		for _, d := range doors {
			if d.IsReal == 1 && d.PlayerID == 0 && !tried[devilM2DoorKey{areaID, d.DoorID}] {
				return d.DoorID, true
			}
		}
		for _, d := range doors {
			if d.PlayerID == 0 && !tried[devilM2DoorKey{areaID, d.DoorID}] {
				return d.DoorID, true
			}
		}
		for _, d := range doors {
			if !tried[devilM2DoorKey{areaID, d.DoorID}] {
				return d.DoorID, true
			}
		}
		return 0, false
	}
	if myArea > 0 {
		for _, a := range m2.Areas {
			if a.AreaID == myArea {
				if id, ok := pickFrom(a.AreaID, a.Doors); ok {
					return a.AreaID, id, true
				}
			}
		}
	}
	for _, a := range m2.Areas {
		if id, ok := pickFrom(a.AreaID, a.Doors); ok {
			return a.AreaID, id, true
		}
	}
	return 0, 0, false
}

func runDevilNormalM2(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	resyncCall devilResyncFn,
	entryState *devilEntryState,
	fightTimeout time.Duration,
) (bool, error) {
	entry, err := waitDevilMissionTown(ctx, entryState, 2, 0)
	if err != nil {
		return false, err
	}
	if entry.townID == 0 {
		return false, nil
	}
	entered, err := enterDevilStageTown(session, caller, resyncCall, entry.townID, "M2")
	if err != nil || !entered {
		return false, err
	}
	dataResp := resyncCall(protocol.BuildDevilGetMissionDataM2Packet(), protocol.ActionIDDevilGetMissionDataM2)
	if dataResp == nil {
		return false, caller.AbortErr()
	}
	m2, err := protocol.ParseDevilMissionM2(dataResp.Payload)
	if err != nil || m2.Result != protocol.DevilResultSuccess {
		slog.Warn("魔界远征 M2 数据失败", "role_id", session.RoleID(), "err", err)
		return false, nil
	}
	slog.Info("魔界远征进入 M2", "role_id", session.RoleID(),
		"my_area", devilMyM2AreaID(m2.Members), "areas", len(m2.Areas), "boxes", len(m2.Boxes))

	tried := make(map[devilM2DoorKey]bool)
	const maxM2Steps = 25
	for i := 0; i < maxM2Steps && ctx.Err() == nil; i++ {
		myArea := devilMyM2AreaID(m2.Members)
		if myArea >= devilM2LastAreaID && len(m2.Boxes) > 0 {
			break
		}
		areaID, doorID, ok := pickDevilM2Door(m2, myArea, tried)
		if !ok {
			break
		}
		tried[devilM2DoorKey{areaID, doorID}] = true
		dResp := resyncCall(protocol.BuildDevilEnterDoorM2Packet(doorID),
			protocol.ActionIDDevilEnterDoorM2, fightTimeout)
		if dResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			break
		}
		code, dErr := protocol.ParseDevilResult(dResp.Payload)
		if dErr != nil {
			break
		}
		if code == protocol.DevilResultNoLife || code == protocol.DevilResultIsDead {
			slog.Info("魔界远征 M2 角色阵亡/生命耗尽", "role_id", session.RoleID(), "result", code)
			return false, nil
		}
		ref := resyncCall(protocol.BuildDevilGetMissionDataM2Packet(), protocol.ActionIDDevilGetMissionDataM2)
		if ref == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			continue
		}
		if parsed, pErr := protocol.ParseDevilMissionM2(ref.Payload); pErr == nil && parsed.Result == protocol.DevilResultSuccess {
			m2 = parsed
			slog.Info("魔界远征 M2 进度", "role_id", session.RoleID(),
				"from_area", areaID, "door_id", doorID, "result", code,
				"now_area", devilMyM2AreaID(m2.Members), "boxes", len(m2.Boxes))
		}
	}

	for _, b := range m2.Boxes {
		if b.PlayerID == 0 {
			_ = resyncCall(protocol.BuildDevilGetBoxM2Packet(b.BoxID), protocol.ActionIDDevilGetBoxM2)
		}
	}

	entryState.reset()
	nextResp := resyncCall(protocol.BuildDevilEnterNextMissionPacket(protocol.DevilMissionNext),
		protocol.ActionIDDevilEnterNextMission)
	if nextResp == nil {
		return false, caller.AbortErr()
	}
	code, err := protocol.ParseDevilResult(nextResp.Payload)
	if err != nil || code != protocol.DevilResultSuccess {
		slog.Info("魔界远征 M2→M3 传送失败", "role_id", session.RoleID(),
			"result", code, "result_text", protocol.DevilResultText(code))
		return false, nil
	}
	slog.Info("魔界远征 M2 通关，进入 M3", "role_id", session.RoleID(), "area", devilMyM2AreaID(m2.Members))
	return true, nil
}

func runDevilNormalM3(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	resyncCall devilResyncFn,
	entryState *devilEntryState,
	fightTimeout time.Duration,
) (bool, error) {
	entry, err := waitDevilMissionTown(ctx, entryState, 3, 0)
	if err != nil {
		return false, err
	}
	if entry.townID == 0 {
		return false, nil
	}
	entered, err := enterDevilStageTown(session, caller, resyncCall, entry.townID, "M3")
	if err != nil || !entered {
		return false, err
	}
	dataResp := resyncCall(protocol.BuildDevilGetMissionDataM3Packet(), protocol.ActionIDDevilGetMissionDataM3)
	if dataResp == nil {
		return false, caller.AbortErr()
	}
	m3, err := protocol.ParseDevilMissionM3(dataResp.Payload)
	if err != nil || m3.Result != protocol.DevilResultSuccess {
		slog.Warn("魔界远征 M3 数据失败", "role_id", session.RoleID(), "err", err)
		return false, nil
	}
	slog.Info("魔界远征进入 M3（严守 0 元宝不调用 get_clue）", "role_id", session.RoleID(),
		"teams", m3.TeamIDs, "inscriptions", len(m3.Inscriptions), "boxes", len(m3.Boxes))

	// M3 规则：按石碑符文序列依次击败对应怪物队伍；若某些位置隐藏(team_id==0)，轮询场上存活队伍。
	insIdx := 0
	fallbackIdx := 0
	const maxM3Fights = 25
	for i := 0; i < maxM3Fights && ctx.Err() == nil; i++ {
		if len(m3.Boxes) > 0 {
			break
		}
		teams := devilSortedTeams(m3.TeamIDs)
		if len(teams) == 0 {
			break
		}
		alive := make(map[int32]bool, len(teams))
		for _, id := range teams {
			alive[id] = true
		}

		var targetID int32
		usedIns := false
		for insIdx < len(m3.Inscriptions) {
			cand := m3.Inscriptions[insIdx].TeamID
			if cand > 0 && alive[cand] {
				targetID = cand
				usedIns = true
				break
			}
			insIdx++
		}
		if targetID == 0 {
			targetID = teams[fallbackIdx%len(teams)]
			fallbackIdx++
		}

		fResp := resyncCall(protocol.BuildDevilFightMonsterM3Packet(targetID),
			protocol.ActionIDDevilFightMonsterM3, fightTimeout)
		if fResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			break
		}
		code, fErr := protocol.ParseDevilResult(fResp.Payload)
		if fErr != nil {
			break
		}
		if code == protocol.DevilResultNoLife || code == protocol.DevilResultIsDead {
			slog.Info("魔界远征 M3 角色阵亡/生命耗尽", "role_id", session.RoleID(), "result", code)
			return false, nil
		}
		if usedIns {
			insIdx++
		}

		prevInsLen := len(m3.Inscriptions)
		ref := resyncCall(protocol.BuildDevilGetMissionDataM3Packet(), protocol.ActionIDDevilGetMissionDataM3)
		if ref == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			continue
		}
		if parsed, pErr := protocol.ParseDevilMissionM3(ref.Payload); pErr == nil && parsed.Result == protocol.DevilResultSuccess {
			m3 = parsed
			if len(m3.Inscriptions) < prevInsLen {
				insIdx = 0
			}
			slog.Info("魔界远征 M3 进度", "role_id", session.RoleID(),
				"team_id", targetID, "result", code, "teams_left", m3.TeamIDs,
				"inscriptions", m3.Inscriptions, "boxes", len(m3.Boxes))
		}
	}

	for _, b := range m3.Boxes {
		if b.PlayerID == 0 {
			_ = resyncCall(protocol.BuildDevilGetBoxM3Packet(b.BoxID), protocol.ActionIDDevilGetBoxM3)
		}
	}
	slog.Info("魔界远征 M3 结束", "role_id", session.RoleID(), "boxes", len(m3.Boxes), "remaining_teams", len(m3.TeamIDs))
	return len(m3.Boxes) > 0 || len(m3.TeamIDs) == 0, nil
}

func runDevilNormalM4(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	resyncCall devilResyncFn,
	entryState *devilEntryState,
	fightTimeout time.Duration,
) (bool, error) {
	entry, err := waitDevilMissionTown(ctx, entryState, 4, 0)
	if err != nil {
		return false, err
	}
	if entry.townID == 0 {
		return false, nil
	}
	entered, err := enterDevilStageTown(session, caller, resyncCall, entry.townID, "M4")
	if err != nil || !entered {
		return false, err
	}
	dataResp := resyncCall(protocol.BuildDevilGetMissionDataM4Packet(), protocol.ActionIDDevilGetMissionDataM4)
	if dataResp == nil {
		return false, caller.AbortErr()
	}
	m4, err := protocol.ParseDevilMissionM4(dataResp.Payload)
	if err != nil || m4.Result != protocol.DevilResultSuccess {
		slog.Warn("魔界远征 M4 Boss 数据失败", "role_id", session.RoleID(), "err", err)
		return false, nil
	}
	slog.Info("魔界远征进入 M4 Boss", "role_id", session.RoleID(),
		"boss_id", m4.BossID, "hp", m4.BossHP, "max_hp", m4.BossMaxHP)

	const maxM4Fights = 20
	for i := 0; i < maxM4Fights && ctx.Err() == nil; i++ {
		if m4.BossHP <= 0 {
			return true, nil
		}
		fResp := resyncCall(protocol.BuildDevilFightBossM4Packet(),
			protocol.ActionIDDevilFightBossM4, fightTimeout)
		if fResp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			break
		}
		code, fErr := protocol.ParseDevilResult(fResp.Payload)
		if fErr != nil {
			break
		}
		if code == protocol.DevilResultBossDead {
			return true, nil
		}
		if code == protocol.DevilResultNoLife || code == protocol.DevilResultIsDead {
			slog.Info("魔界远征 M4 角色阵亡/生命耗尽", "role_id", session.RoleID(), "result", code)
			return false, nil
		}
		ref := resyncCall(protocol.BuildDevilGetMissionDataM4Packet(), protocol.ActionIDDevilGetMissionDataM4)
		if ref == nil {
			if abort := caller.AbortErr(); abort != nil {
				return false, abort
			}
			continue
		}
		if parsed, pErr := protocol.ParseDevilMissionM4(ref.Payload); pErr == nil && parsed.Result == protocol.DevilResultSuccess {
			m4 = parsed
		}
	}
	return m4.BossHP <= 0, nil
}

func devilRefineMissionID(missionType uint8) int32 {
	switch missionType {
	case protocol.DevilMissionMonsterGod:
		return 5
	case protocol.DevilMissionHermit:
		return 7
	default:
		return 6
	}
}

// devilMissionDeficit 计算指定伙伴类型本周尚缺的材料总数。
func devilMissionDeficit(panel *protocol.DevilMatchPanel, missionType uint8) int32 {
	if panel == nil {
		return 0
	}
	switch missionType {
	case protocol.DevilMissionYinYang:
		if panel.WeekStoneMax <= 0 {
			return devilSoulWeekCapFallback
		}
		if panel.WeekStone >= panel.WeekStoneMax {
			return 0
		}
		return panel.WeekStoneMax - panel.WeekStone
	case protocol.DevilMissionHermit:
		if panel.WeekStone2Max <= 0 {
			return devilSoulWeekCapFallback
		}
		if panel.WeekStone2 >= panel.WeekStone2Max {
			return 0
		}
		return panel.WeekStone2Max - panel.WeekStone2
	case protocol.DevilMissionMonsterGod:
		if len(panel.Souls) == 0 {
			return devilSoulWeekCapFallback
		}
		var deficit int32
		for _, s := range panel.Souls {
			wMax := s.WeekMaxSoul
			if wMax <= 0 {
				wMax = devilSoulWeekCapFallback
			}
			if s.WeekSoul < wMax {
				deficit += wMax - s.WeekSoul
			}
		}
		return deficit
	}
	return 0
}

// devilSelectMissionOrder 返回防浪费的智能选关顺位：
//  1. 跳过本周已达上限（缺口为 0）的伙伴；
//  2. 第一梯队（剩余缺口 >= 5）按缺口从大到小排序（平局保持 双生→魔神→隐仙）；
//  3. 第二梯队（剩余缺口 1~4 的小尾巴）延后至第一梯队之后，同样按缺口降序。
func devilSelectMissionOrder(panel *protocol.DevilMatchPanel) []uint8 {
	base := []uint8{
		protocol.DevilMissionYinYang,
		protocol.DevilMissionMonsterGod,
		protocol.DevilMissionHermit,
	}
	type item struct {
		mt      uint8
		deficit int32
		tie     int
	}
	var tier1, tier2 []item
	for i, mt := range base {
		if capped, _ := devilMaterialCapped(panel, mt); capped {
			continue
		}
		def := devilMissionDeficit(panel, mt)
		if def <= 0 {
			continue
		}
		it := item{mt: mt, deficit: def, tie: i}
		if def >= devilSmallTailThreshold {
			tier1 = append(tier1, it)
		} else {
			tier2 = append(tier2, it)
		}
	}
	sortTier := func(s []item) {
		sort.SliceStable(s, func(i, j int) bool {
			if s[i].deficit != s[j].deficit {
				return s[i].deficit > s[j].deficit
			}
			return s[i].tie < s[j].tie
		})
	}
	sortTier(tier1)
	sortTier(tier2)

	out := make([]uint8, 0, len(tier1)+len(tier2))
	for _, it := range tier1 {
		out = append(out, it.mt)
	}
	for _, it := range tier2 {
		out = append(out, it.mt)
	}
	return out
}

func devilMissionOrderSummary(panel *protocol.DevilMatchPanel, order []uint8) []string {
	res := make([]string, 0, len(order))
	for _, mt := range order {
		res = append(res, fmt.Sprintf("%s(缺口%d)", protocol.DevilMissionName(mt), devilMissionDeficit(panel, mt)))
	}
	return res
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
			wMax := s.WeekMaxSoul
			if wMax <= 0 {
				wMax = devilSoulWeekCapFallback
			}
			if s.WeekSoul < wMax {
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

// devilRefinesCapped 判断关卡内炼化进度是否全部达到本周上限。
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

// devilOrderM1Teams 将第一关（10 列 × 3 路共 30 支怪物）按“单路贯通优先”排序：
// 优先打通第 1 路 (1,4,7,...,28，仅需 10 场即可突破第 10 列触发通关宝箱，远低于 24 杀上限)，
// 再依次补打第 2 路 (2,5,8,...,29) 与第 3 路 (3,6,9,...,30)。
func devilOrderM1Teams(ids []int32) []int32 {
	sorted := devilSortedTeams(ids)
	out := make([]int32, 0, len(sorted))
	for _, lane := range []int32{1, 2, 0} {
		for _, id := range sorted {
			if id%3 == lane {
				out = append(out, id)
			}
		}
	}
	return out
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

// devilWithinOpenWindow 判断当前是否处于魔界远征活动窗口（周五/周六/周日）。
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
