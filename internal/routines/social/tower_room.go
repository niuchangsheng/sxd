// 本文件实现全网伏魔塔 (Mod_ServerTower_Base, Module 341 / 0x0155) 自动化。
//
// 协议链路对齐 docs/protocol/actions.json::Mod_ServerTower_Base 与 2026-12-15 实机验证：
//
//	341/0  get_open_flag               -> [UByte flag: 2=OPEN, 3=CLOSE]
//	341/1  open_panel                  -> [UByte result=4, Int score, Byte reward_times, Byte box_times, [teams...]]
//	341/4  create_team                 -> [UByte result=4, Int room_id, Byte status, [member...]]
//	341/9  helper_role_list            -> [[Int player_role_id, Short role_id, Short level, UByte status]] (未设助战时自动查询)
//	341/10 choose_role                 -> [UByte result=4] (未设助战时自动选最高等级助战伙伴)
//	341/12 enter_tower                 -> [UByte result=4]；进入后需等待约 5 秒倒计时再发起挑战
//	341/13 start_challenge             -> [UByte result=4]；服务端推送 341/14 notify_war_result (含 WinnerID 与 NextFloor)
//	341/15 enter_next_floor            -> [UByte result=4]；服务端推送 341/17 notify_all_enter_next_floor
//	341/20 quit_team                   -> [UByte result=4]；每轮结束务必退出塔内队伍，防止残留卡房导致后续 create_team 返回 5
//	341/2  close_panel                 -> [UByte result=4]
//
// 本实现不调用任何元宝购买类动作；每日铜钱/积分与宝箱次数均达上限 (10/10) 后熔断至次日，
// 若单人首层战力不足战败 (WinnerID != RoomID) 则退出队伍并冷却 6 小时。
package social

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	towerRoomCallTimeout = 10 * time.Second
	// towerRoomMaxFloors 单轮伏魔塔最高层数（实机验证 1~10 层，第 10 层通关后 NextFloor=0）。
	towerRoomMaxFloors = 10
	// towerRoomMaxRuns 单次调度最多连续开启的轮数（兼顾补齐 10/10 宝箱与只打前几层的角色）。
	towerRoomMaxRuns = 4
	// towerRoomOpenHour 全网伏魔塔每日开放时段起点（14:00–23:59）。
	towerRoomOpenHour = 14
	// towerRoomPowerCooldown 首层单人战力不足战败后的冷却时长。
	towerRoomPowerCooldown = 6 * time.Hour
)

// 步骤间隔与推送超时，测试中可缩短。
var (
	towerRoomStepGap          = 500 * time.Millisecond
	towerRoomEnterGap         = 5 * time.Second
	towerRoomWarTimeout       = 10 * time.Second
	towerRoomNextFloorTimeout = 3 * time.Second
	// towerRoomNow 便于单测注入固定时间。
	towerRoomNow = time.Now
)

// towerRoomPushState 保存会话级的 341/14 战报与 341/17 切层推送通道。
type towerRoomPushState struct {
	warCh       chan *protocol.TowerRoomWarResult
	nextFloorCh chan uint8
}

var towerRoomPushStates sync.Map // *client.RoleSession -> *towerRoomPushState

func towerRoomPushStateFor(session *client.RoleSession) *towerRoomPushState {
	if v, ok := towerRoomPushStates.Load(session); ok {
		return v.(*towerRoomPushState)
	}
	st := &towerRoomPushState{
		warCh:       make(chan *protocol.TowerRoomWarResult, 8),
		nextFloorCh: make(chan uint8, 8),
	}
	actual, loaded := towerRoomPushStates.LoadOrStore(session, st)
	if loaded {
		return actual.(*towerRoomPushState)
	}
	session.RegisterHandler(protocol.ActionIDTowerRoomBattleReport, func(pkt *protocol.Packet) {
		if pkt == nil {
			return
		}
		res, err := protocol.ParseTowerRoomWarResult(pkt.Payload)
		if err != nil {
			slog.Warn("解析全网伏魔塔战报推送失败", "role_id", session.RoleID(), "err", err)
			return
		}
		select {
		case st.warCh <- res:
		default:
			// 通道满时丢弃最旧一条，保证写入最新战报。
			select {
			case <-st.warCh:
			default:
			}
			select {
			case st.warCh <- res:
			default:
			}
		}
	})
	session.RegisterHandler(protocol.ActionIDTowerRoomResultNotify, func(pkt *protocol.Packet) {
		if pkt == nil || len(pkt.Payload) == 0 {
			return
		}
		floor := pkt.Payload[0]
		select {
		case st.nextFloorCh <- floor:
		default:
			select {
			case <-st.nextFloorCh:
			default:
			}
			select {
			case st.nextFloorCh <- floor:
			default:
			}
		}
	})
	return st
}

func (s *towerRoomPushState) drain() {
	for {
		select {
		case <-s.warCh:
		default:
			goto drainNext
		}
	}
drainNext:
	for {
		select {
		case <-s.nextFloorCh:
		default:
			return
		}
	}
}

// towerRoomUntilTodayOpen 返回距离今天 14:00 的等待时长；若已过 14:00 则返回 0。
func towerRoomUntilTodayOpen(now time.Time) time.Duration {
	if now.Hour() >= towerRoomOpenHour {
		return 0
	}
	todayOpen := time.Date(now.Year(), now.Month(), now.Day(), towerRoomOpenHour, 0, 0, 0, now.Location())
	if d := todayOpen.Sub(now); d > 0 {
		return d
	}
	return 0
}

// towerRoomUntilTomorrowOpen 返回距离次日 14:00 的等待时长。
func towerRoomUntilTomorrowOpen(now time.Time) time.Duration {
	tomorrowOpen := time.Date(now.Year(), now.Month(), now.Day(), towerRoomOpenHour, 0, 0, 0, now.Location()).AddDate(0, 0, 1)
	if d := tomorrowOpen.Sub(now); d > 0 {
		return d
	}
	return 24 * time.Hour
}

// towerRoomRewardsDone 返回今日铜钱/积分奖励与宝箱次数是否均已达到 10 次上限。
func towerRoomRewardsDone(p *protocol.TowerRoomPanel) bool {
	return p != nil &&
		int(p.RewardTimes) >= protocol.TowerRoomDailyRewardLimit &&
		int(p.BoxTimes) >= protocol.TowerRoomDailyRewardLimit
}

// pickBestTowerRoomHelper 从 341/9 助战伙伴列表中选择最优先助战伙伴：
// 优先高等级；同等级优先已上阵 (DEPLOY=20)，其次替补 (REPLACE=22)，最后未上阵 (NODEPLOY=21)。
func pickBestTowerRoomHelper(roles []protocol.TowerRoomHelperRole) (protocol.TowerRoomHelperRole, bool) {
	if len(roles) == 0 {
		return protocol.TowerRoomHelperRole{}, false
	}
	statusRank := func(st uint8) int {
		switch st {
		case protocol.TowerRoomRoleStatusDeploy:
			return 3
		case protocol.TowerRoomRoleStatusReplace:
			return 2
		case protocol.TowerRoomRoleStatusNoDeploy:
			return 1
		default:
			return 0
		}
	}
	best := roles[0]
	for _, r := range roles[1:] {
		if r.Level > best.Level || (r.Level == best.Level && statusRank(r.Status) > statusRank(best.Status)) {
			best = r
		}
	}
	return best, true
}

// NewTowerRoomRoutine 构造全网伏魔塔自动挑战任务。
func NewTowerRoomRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"tower_room",
		"social",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			if session.State() != client.StateActive {
				return nil
			}
			// 零发包快速门禁：若 0/6 功能列表已确认未开放全网伏魔塔 (181)，直接跳过。
			if open, known := session.CachedFunctionOpen(protocol.FunctionIDServerTower); known && !open {
				slog.Info("全网伏魔塔功能尚未开放，跳过",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDServerTower)
				return scheduler.ErrConditionNotMet
			}

			now := towerRoomNow()
			if wait := towerRoomUntilTodayOpen(now); wait > 0 {
				slog.Info("全网伏魔塔每日 14:00-23:59 开放，等待开放时段",
					"role_id", session.RoleID(), "retry_in", wait)
				return scheduler.NewCooldown(wait, "全网伏魔塔未到开放时段")
			}

			caller := kit.NewCaller(ctx, session, towerRoomCallTimeout)
			call := func(pkt *protocol.Packet) *protocol.Packet {
				resp, err := caller.Call(pkt, pkt.ActionID)
				if err != nil {
					slog.Info("全网伏魔塔请求无回包", "role_id", session.RoleID(),
						"action", pkt.ActionID, "err", err)
					return nil
				}
				return resp
			}

			// 1. 服务端实查开放状态 (341/0 get_open_flag)，不硬编码星期，以服务端为准。
			flagResp := call(protocol.BuildTowerRoomOpenFlagPacket())
			if flagResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(15*time.Minute, "全网伏魔塔开放状态无回包")
			}
			openFlag, err := protocol.ParseTowerRoomOpenFlag(flagResp.Payload)
			if err != nil {
				slog.Warn("解析全网伏魔塔开放状态失败", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "全网伏魔塔开放状态异常")
			}
			if openFlag == protocol.TowerRoomFlagClose {
				if now.Hour() == towerRoomOpenHour && now.Minute() < 5 {
					slog.Info("全网伏魔塔 14:00 附近尚未开启，5 分钟后复查", "role_id", session.RoleID())
					return scheduler.NewCooldown(5*time.Minute, "全网伏魔塔等待开启")
				}
				delay := towerRoomUntilTomorrowOpen(now)
				slog.Info("全网伏魔塔今日未开放，等待次日 14:00",
					"role_id", session.RoleID(), "flag", openFlag, "retry_in", delay)
				return scheduler.NewCooldown(delay, "全网伏魔塔非开放日")
			}
			if openFlag != protocol.TowerRoomFlagOpen {
				slog.Info("全网伏魔塔开放状态异常，1 小时后复查",
					"role_id", session.RoleID(), "flag", openFlag,
					"flag_text", protocol.TowerRoomResultText(openFlag))
				return scheduler.NewCooldown(time.Hour, "全网伏魔塔状态异常")
			}

			// 2. 打开入口面板 (341/1 open_panel) 检查今日已获奖励/宝箱次数。
			fetchPanel := func() (*protocol.TowerRoomPanel, error) {
				resp := call(protocol.BuildTowerRoomOpenPacket(session.LastActionID()))
				if resp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, scheduler.NewCooldown(15*time.Minute, "全网伏魔塔面板无回包")
				}
				p, pErr := protocol.ParseTowerRoomPanel(resp.Payload)
				if pErr != nil {
					slog.Warn("解析全网伏魔塔入口面板失败", "role_id", session.RoleID(), "err", pErr)
					return nil, nil
				}
				return p, nil
			}

			panel, panelErr := fetchPanel()
			if panelErr != nil {
				return panelErr
			}
			if panel == nil {
				return nil
			}
			if panel.Result != protocol.TowerRoomResultSuccess {
				slog.Info("全网伏魔塔入口面板未成功", "role_id", session.RoleID(),
					"result", panel.Result, "result_text", protocol.TowerRoomResultText(panel.Result))
				if panel.Result == protocol.TowerRoomResultFailed {
					return scheduler.NewCooldown(time.Hour, "全网伏魔塔未开放")
				}
				return nil
			}
			// 面板打开后确保结束时关闭面板 (341/2 close_panel)，并解析回包遵循回包解析铁律。
			defer func() {
				if ctx.Err() != nil || session.State() != client.StateActive {
					return
				}
				closeResp := call(protocol.BuildTowerRoomClosePacket())
				if closeResp == nil {
					return
				}
				if code, ok := firstResult(closeResp); !ok || code != protocol.TowerRoomResultSuccess {
					slog.Debug("全网伏魔塔关闭面板返回非成功", "role_id", session.RoleID(),
						"ok", ok, "result", code)
				}
			}()

			slog.Info("全网伏魔塔入口面板", "role_id", session.RoleID(),
				"score", panel.Score, "reward_times", panel.RewardTimes,
				"box_times", panel.BoxTimes, "open_teams", len(panel.Teams))
			if towerRoomRewardsDone(panel) {
				slog.Info("全网伏魔塔今日铜钱/积分与宝箱次数均已达上限，熔断至次日",
					"role_id", session.RoleID(), "score", panel.Score,
					"reward_times", panel.RewardTimes, "box_times", panel.BoxTimes)
				return scheduler.ErrAttemptsExhausted
			}

			pushState := towerRoomPushStateFor(session)
			totalWins := 0

			for run := 0; run < towerRoomMaxRuns; run++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}

				// 3. 创建队伍 (341/4 create_team)；若命中残留队伍卡房 (result=5/12)，主动 quit/leave 恢复并重试一次。
				createRes, cErr := createTowerRoomTeam(session, caller, call)
				if cErr != nil {
					return cErr
				}
				if createRes == nil {
					if totalWins > 0 {
						break
					}
					return scheduler.NewCooldown(30*time.Minute, "全网伏魔塔创建房间失败")
				}

				inTeam := true
				inTower := false
				exitTeam := func() {
					if !inTeam || ctx.Err() != nil || session.State() != client.StateActive {
						return
					}
					var resp *protocol.Packet
					actionName := "leave_team"
					if inTower {
						actionName = "quit_team"
						resp = call(protocol.BuildTowerRoomQuitTeamPacket())
					} else {
						resp = call(protocol.BuildTowerRoomLeaveTeamPacket())
					}
					if resp != nil {
						if code, ok := firstResult(resp); !ok || code != protocol.TowerRoomResultSuccess {
							slog.Info("全网伏魔塔退出队伍返回非成功", "role_id", session.RoleID(),
								"action", actionName, "ok", ok, "result", code,
								"result_text", protocol.TowerRoomResultText(code))
						}
					}
					inTeam = false
					inTower = false
				}

				slog.Info("全网伏魔塔房间创建成功", "role_id", session.RoleID(),
					"run", run+1, "room_id", createRes.RoomID, "partner_role_id", createRes.PartnerRoleID)

				// 4. 若尚未配置助战伙伴 (partner_role_id=0)，自动查询 341/9 并选择最优助战伙伴 (341/10)。
				if createRes.HasMemberSnapshot && createRes.PartnerRoleID == 0 {
					ensureTowerRoomHelper(session, call)
				}

				// 5. 进入伏魔塔 (341/12 enter_tower)。
				enterResp := call(protocol.BuildTowerRoomEnterTowerPacket(session.LastActionID()))
				if enterResp == nil {
					exitTeam()
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					return scheduler.NewCooldown(15*time.Minute, "全网伏魔塔进入塔内无回包")
				}
				if code, ok := firstResult(enterResp); !ok {
					slog.Warn("全网伏魔塔进入塔内回包为空", "role_id", session.RoleID())
					exitTeam()
					return nil
				} else if code != protocol.TowerRoomResultSuccess {
					slog.Info("全网伏魔塔进入塔内未成功", "role_id", session.RoleID(),
						"result", code, "result_text", protocol.TowerRoomResultText(code))
					exitTeam()
					return nil
				}
				inTower = true
				slog.Info("全网伏魔塔已进入", "role_id", session.RoleID(), "room_id", createRes.RoomID)

				if err := waitGap(ctx, towerRoomEnterGap); err != nil {
					exitTeam()
					return err
				}

				// 6. 逐层挑战循环 (1~10 层): 341/13 start_challenge -> 等 341/14 战报判胜负 ->
				// 胜利且未通关则 341/15 enter_next_floor -> 等 341/17 切层通知。
				runWins := 0
				lostFloor := 0
				for floor := 1; floor <= towerRoomMaxFloors; floor++ {
					if ctx.Err() != nil {
						exitTeam()
						return ctx.Err()
					}
					pushState.drain()

					chResp := call(protocol.BuildTowerRoomStartChallengePacket(session.LastActionID()))
					if chResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							exitTeam()
							return abort
						}
						slog.Info("全网伏魔塔发起挑战无回包，结束本轮",
							"role_id", session.RoleID(), "floor", floor)
						break
					}
					if code, ok := firstResult(chResp); !ok {
						slog.Warn("全网伏魔塔发起挑战回包为空", "role_id", session.RoleID(), "floor", floor)
						break
					} else if code != protocol.TowerRoomResultSuccess {
						slog.Info("全网伏魔塔发起挑战未成功，结束本轮", "role_id", session.RoleID(),
							"floor", floor, "result", code, "result_text", protocol.TowerRoomResultText(code))
						break
					}

					warRes, warOK := waitTowerRoomWarResult(ctx, pushState.warCh, towerRoomWarTimeout)
					if !warOK {
						if ctx.Err() != nil {
							exitTeam()
							return ctx.Err()
						}
						slog.Warn("全网伏魔塔等待战报推送超时，终止本轮",
							"role_id", session.RoleID(), "room_id", createRes.RoomID, "floor", floor)
						break
					}

					won := warRes.WinnerID > 0 && warRes.WinnerID == createRes.RoomID
					if !won {
						lostFloor = floor
						slog.Info("全网伏魔塔本层挑战失败", "role_id", session.RoleID(),
							"room_id", createRes.RoomID, "floor", floor,
							"winner_id", warRes.WinnerID, "run_wins", runWins)
						break
					}

					runWins++
					totalWins++
					slog.Info("全网伏魔塔本层挑战胜利", "role_id", session.RoleID(),
						"room_id", createRes.RoomID, "floor", floor,
						"next_floor", warRes.NextFloor, "run_wins", runWins, "total_wins", totalWins)

					if warRes.NextFloor == 0 || floor >= towerRoomMaxFloors {
						slog.Info("全网伏魔塔本轮十层通关", "role_id", session.RoleID(),
							"room_id", createRes.RoomID, "run_wins", runWins)
						break
					}

					nextResp := call(protocol.BuildTowerRoomEnterNextFloorPacket(session.LastActionID()))
					if nextResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							exitTeam()
							return abort
						}
						slog.Info("全网伏魔塔进入下一层无回包，结束本轮",
							"role_id", session.RoleID(), "floor", floor)
						break
					}
					if code, ok := firstResult(nextResp); !ok {
						slog.Warn("全网伏魔塔进入下一层回包为空", "role_id", session.RoleID(), "floor", floor)
						break
					} else if code != protocol.TowerRoomResultSuccess {
						slog.Info("全网伏魔塔进入下一层未成功，结束本轮", "role_id", session.RoleID(),
							"floor", floor, "result", code, "result_text", protocol.TowerRoomResultText(code))
						break
					}

					if _, ok := waitTowerRoomNextFloor(ctx, pushState.nextFloorCh, towerRoomNextFloorTimeout); !ok && ctx.Err() != nil {
						exitTeam()
						return ctx.Err()
					}
					if err := waitGap(ctx, towerRoomStepGap); err != nil {
						exitTeam()
						return err
					}
				}

				// 7. 务必主动退出塔内队伍 (341/20 quit_team)，杜绝卡房。
				exitTeam()

				// 单人首层直接战败：战力不足（无法单刷），诚实记录并冷却 6 小时，不再伪报完成。
				if runWins == 0 && lostFloor == 1 {
					slog.Info("全网伏魔塔首层单人挑战失败（战力不足），6 小时后再试",
						"role_id", session.RoleID(), "room_id", createRes.RoomID,
						"reward_times", panel.RewardTimes, "box_times", panel.BoxTimes)
					return scheduler.NewCooldown(towerRoomPowerCooldown, "全网伏魔塔战力不足")
				}

				// 刷新面板确认最新奖励/宝箱进度。
				updated, uErr := fetchPanel()
				if uErr != nil {
					return uErr
				}
				if updated != nil && updated.Result == protocol.TowerRoomResultSuccess {
					panel = updated
					slog.Info("全网伏魔塔本轮结算", "role_id", session.RoleID(),
						"run", run+1, "run_wins", runWins, "total_wins", totalWins,
						"score", panel.Score, "reward_times", panel.RewardTimes, "box_times", panel.BoxTimes)
					if towerRoomRewardsDone(panel) {
						slog.Info("全网伏魔塔今日奖励与宝箱已全部领满，熔断至次日",
							"role_id", session.RoleID(), "score", panel.Score,
							"reward_times", panel.RewardTimes, "box_times", panel.BoxTimes,
							"total_wins", totalWins)
						return scheduler.ErrAttemptsExhausted
					}
				}
				if runWins == 0 {
					break
				}
				if run+1 < towerRoomMaxRuns {
					if err := waitGap(ctx, towerRoomStepGap); err != nil {
						return err
					}
				}
			}

			slog.Info("全网伏魔塔本次巡检完成", "role_id", session.RoleID(),
				"total_wins", totalWins, "score", panel.Score,
				"reward_times", panel.RewardTimes, "box_times", panel.BoxTimes)
			return nil
		},
	)
}

// createTowerRoomTeam 创建房间；若命中残留队伍卡房 (5/12)，尝试 quit_team/leave_team 后重试一次。
func createTowerRoomTeam(
	session *client.RoleSession,
	caller *kit.Caller,
	call func(*protocol.Packet) *protocol.Packet,
) (*protocol.TowerRoomCreateResult, error) {
	attempt := func() (*protocol.TowerRoomCreateResult, error) {
		resp := call(protocol.BuildTowerRoomCreatePacket(session.LastActionID()))
		if resp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return nil, abort
			}
			return nil, scheduler.NewCooldown(15*time.Minute, "全网伏魔塔创建房间无回包")
		}
		res, err := protocol.ParseTowerRoomCreateResult(resp.Payload)
		if err != nil {
			slog.Warn("解析全网伏魔塔创建房间回包失败", "role_id", session.RoleID(), "err", err)
			return nil, nil
		}
		return res, nil
	}

	res, err := attempt()
	if err != nil || res == nil {
		return nil, err
	}
	if res.Result == protocol.TowerRoomResultSuccess {
		return res, nil
	}
	if res.Result == protocol.TowerRoomResultFailed || res.Result == protocol.TowerRoomResultAlreadyJoined {
		slog.Info("全网伏魔塔创建房间失败，尝试退出残留队伍后重试", "role_id", session.RoleID(),
			"result", res.Result, "result_text", protocol.TowerRoomResultText(res.Result))
		recovered := false
		if qResp := call(protocol.BuildTowerRoomQuitTeamPacket()); qResp != nil {
			if code, ok := firstResult(qResp); ok && code == protocol.TowerRoomResultSuccess {
				recovered = true
			}
		}
		if !recovered {
			if lResp := call(protocol.BuildTowerRoomLeaveTeamPacket()); lResp != nil {
				if code, ok := firstResult(lResp); ok && code == protocol.TowerRoomResultSuccess {
					recovered = true
				}
			}
		}
		if recovered {
			res2, err2 := attempt()
			if err2 != nil || res2 == nil {
				return nil, err2
			}
			if res2.Result == protocol.TowerRoomResultSuccess {
				return res2, nil
			}
			res = res2
		}
	}
	slog.Info("全网伏魔塔创建房间未成功", "role_id", session.RoleID(),
		"result", res.Result, "result_text", protocol.TowerRoomResultText(res.Result))
	return nil, nil
}

// ensureTowerRoomHelper 在队长尚未选定助战伙伴时，自动从 341/9 选择最优伙伴并调用 341/10。
func ensureTowerRoomHelper(session *client.RoleSession, call func(*protocol.Packet) *protocol.Packet) {
	listResp := call(protocol.BuildTowerRoomHelperRolesPacket())
	if listResp == nil {
		return
	}
	roles, err := protocol.ParseTowerRoomHelperRoles(listResp.Payload)
	if err != nil {
		slog.Warn("解析全网伏魔塔助战伙伴列表失败", "role_id", session.RoleID(), "err", err)
		return
	}
	best, ok := pickBestTowerRoomHelper(roles)
	if !ok {
		return
	}
	chooseResp := call(protocol.BuildTowerRoomChooseRolePacket(best.PlayerRoleID))
	if chooseResp == nil {
		return
	}
	if code, ok := firstResult(chooseResp); ok && code == protocol.TowerRoomResultSuccess {
		slog.Info("全网伏魔塔已自动配置助战伙伴", "role_id", session.RoleID(),
			"player_role_id", best.PlayerRoleID, "partner_role_id", best.RoleID,
			"partner_level", best.Level, "status", best.Status)
	} else {
		slog.Info("全网伏魔塔选择助战伙伴未成功", "role_id", session.RoleID(),
			"player_role_id", best.PlayerRoleID, "result", code,
			"result_text", protocol.TowerRoomResultText(code))
	}
}

func waitTowerRoomWarResult(ctx context.Context, ch <-chan *protocol.TowerRoomWarResult, timeout time.Duration) (*protocol.TowerRoomWarResult, bool) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, false
	case res := <-ch:
		return res, res != nil
	case <-timer.C:
		return nil, false
	}
}

func waitTowerRoomNextFloor(ctx context.Context, ch <-chan uint8, timeout time.Duration) (uint8, bool) {
	if timeout <= 0 {
		return 0, false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 0, false
	case fl := <-ch:
		return fl, true
	case <-timer.C:
		return 0, false
	}
}

func firstResult(resp *protocol.Packet) (uint8, bool) {
	if resp == nil || len(resp.Payload) == 0 {
		return 0, false
	}
	return resp.Payload[0], true
}

func waitGap(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
