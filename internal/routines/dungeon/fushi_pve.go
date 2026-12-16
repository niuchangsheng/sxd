// Package dungeon 提供副本推图、主线任务循环、精英扫荡、六道轮回、伏魔塔、纪元锁妖塔、符灵秘境等关卡挑战自动化。
//
// 本文件实现符灵秘境 (Mod_RuneStoneMission_Base, Module 324 / 0x0144) 自动逐波通关挑战。
package dungeon

import (
	"context"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	// fushiPveMaxMissionsPerRun 单轮最多连续推进关卡数（防止新解锁角色单轮占用过长窗口）。
	fushiPveMaxMissionsPerRun = 8
	// fushiPveMaxWavesPerMission 单关最多战斗波次（正常每关固定 4 波，留安全余量）。
	fushiPveMaxWavesPerMission = 6
	// fushiPveMaxAlreadyDoneRetries 同一关卡连续返回 ALREADY_COMPLETE 的最大重试次数。
	fushiPveMaxAlreadyDoneRetries = 3
	// fushiPveMaxCDRetriesPerWave 单波短冷却内联重试上限。
	fushiPveMaxCDRetriesPerWave = 2
	// fushiPveCallTimeout 面板/进入关卡请求超时。
	fushiPveCallTimeout = 8 * time.Second
	// fushiPveFightTimeout 324/2 战斗请求超时（战报载荷较大）。
	fushiPveFightTimeout = 15 * time.Second
	// fushiPveMaxInlineCDWait 内联等待冷却上限；超出则交由调度器挂起冷却。
	fushiPveMaxInlineCDWait = 15 * time.Second
	// fushiPvePowerCooldown 功能未开放或战力/等级受阻时的退避时长。
	fushiPvePowerCooldown = 6 * time.Hour
)

// 可在单元测试中覆写的节奏参数。
var (
	fushiPveWaveGap        = 600 * time.Millisecond
	fushiPveFallbackCDWait = 3 * time.Second
	fushiPveNowFunc        = time.Now
)

// NewFuShiPveRoutine 构造符灵秘境自动挑战任务 (Mod_RuneStoneMission_Base, Module 324)。
//
// 玩法与协议流程 (对齐 Main.swf 2026112001 与 2026-12-15 实机校验)：
//   - 0/69  check_function_open(176)  -> 检查 FuShiPve 功能是否开启
//   - 324/0 get_info                  -> 查询全 8 章主线/支线进度 (LOCK/UNLOCK/END)
//   - 324/1 enter_mission(missionID)  -> 进入未通关主线或支线关卡
//   - 324/2 fight                     -> 逐波挑战 (4 波/关) 直至 next_waves<=0 通关或战败
//
// 优先级策略: 已解锁未通主线优先（按章号升序，解锁附灵轮盘格位与后续章节），其次已解锁支线；
// 若某关因战力/等级受阻，自动跳过并继续推进其余已解锁章节。全程零体力、零元宝消耗。
func NewFuShiPveRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"fushi_pve",
		"dungeon",
		scheduler.ScheduleCron,
		scheduler.PriorityLow,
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
			slog.Info("正在执行副本任务: 符灵秘境自动挑战", "role_id", session.RoleID())

			// 0. 功能开放前置检查 (FunctionIDFuShiPve = 176)。
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDFuShiPve)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				slog.Info("符灵秘境功能开放检查失败，跳过本轮", "role_id", session.RoleID(), "err", fErr)
				return nil
			}
			if !open {
				slog.Info("符灵秘境功能未开放，6 小时后再检查", "role_id", session.RoleID(),
					"function_id", protocol.FunctionIDFuShiPve)
				return scheduler.NewCooldown(fushiPvePowerCooldown, "符灵秘境功能未开放")
			}

			caller := kit.NewCaller(ctx, session, fushiPveCallTimeout)
			fightCaller := kit.NewCaller(ctx, session, fushiPveFightTimeout)

			blocked := make(map[int16]bool)
			cleared := 0
			attempts := 0
			var lastAlreadyDoneID int16
			alreadyDoneRetries := 0
			loggedSummary := false

			for attempts < fushiPveMaxMissionsPerRun {
				if ctx.Err() != nil {
					return ctx.Err()
				}

				// 1. 查询 324/0 get_info 获取全章节进度。
				infoResp, iErr := caller.Call(
					protocol.BuildRuneStoneMissionGetInfoPacket(),
					protocol.ActionIDRuneStoneMissionGetInfo,
				)
				if iErr != nil || infoResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("符灵秘境面板无回包，按连续丢包退避", "role_id", session.RoleID(), "err", iErr)
					return scheduler.HandleSilentDropCtx(ctx, session, "fushi_pve", 3,
						30*time.Minute, "符灵秘境面板无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "fushi_pve")

				info, pErr := protocol.ParseRuneStoneMissionInfo(infoResp.Payload)
				if pErr != nil {
					slog.Warn("符灵秘境面板解析失败，结束本轮", "role_id", session.RoleID(), "err", pErr)
					return nil
				}

				switch info.Result {
				case protocol.RuneStoneMissionResultSuccess:
					// 继续执行
				case protocol.RuneStoneMissionResultFunctionUnopen, protocol.RuneStoneMissionResultFunctionNoOpen:
					slog.Info("符灵秘境功能未开放，6 小时后再试", "role_id", session.RoleID(),
						"result", info.Result, "result_text", protocol.RuneStoneMissionResultText(info.Result))
					return scheduler.NewCooldown(fushiPvePowerCooldown, "符灵秘境功能未开放")
				default:
					slog.Info("符灵秘境面板返回失败结果码，结束本轮", "role_id", session.RoleID(),
						"result", info.Result, "result_text", protocol.RuneStoneMissionResultText(info.Result))
					return nil
				}

				if !loggedSummary {
					loggedSummary = true
					slog.Info("符灵秘境进度面板", "role_id", session.RoleID(),
						"floors", len(info.Floors), "pass_all", info.IsPassAll())
				}

				if info.IsPassAll() {
					slog.Info("符灵秘境全部章节已通关，熔断至次日", "role_id", session.RoleID(),
						"floors", len(info.Floors), "cleared_this_run", cleared)
					return scheduler.ErrAttemptsExhausted
				}

				playerLevel := int32(session.GetPlayerState().Level)
				cands := info.NextCandidateMissions(blocked, playerLevel)
				if len(cands) == 0 {
					slog.Info("符灵秘境当前无更多可挑战关卡，6 小时后再试",
						"role_id", session.RoleID(), "cleared_this_run", cleared,
						"blocked_count", len(blocked), "player_level", playerLevel)
					return scheduler.NewCooldown(fushiPvePowerCooldown, "符灵秘境当前受等级或战力限制")
				}
				cand := cands[0]
				missionName := protocol.RuneStoneMissionName(cand.MissionID)

				// 2. 调用 324/1 enter_mission 进入目标关卡。
				enterResp, eErr := caller.Call(
					protocol.BuildRuneStoneMissionEnterPacket(cand.MissionID),
					protocol.ActionIDRuneStoneMissionEnter,
				)
				if eErr != nil || enterResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("符灵秘境进入关卡无回包，按连续丢包退避", "role_id", session.RoleID(),
						"mission_id", cand.MissionID, "mission", missionName, "err", eErr)
					return scheduler.HandleSilentDropCtx(ctx, session, "fushi_pve", 3,
						30*time.Minute, "符灵秘境进入关卡无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "fushi_pve")

				enterRes, epErr := protocol.ParseRuneStoneMissionEnterResult(enterResp.Payload)
				if epErr != nil {
					slog.Warn("符灵秘境进入关卡回包解析失败，跳过本关", "role_id", session.RoleID(),
						"mission_id", cand.MissionID, "err", epErr)
					blocked[cand.MissionID] = true
					continue
				}

				switch enterRes {
				case protocol.RuneStoneMissionResultSuccess:
					slog.Info("符灵秘境进入关卡成功", "role_id", session.RoleID(),
						"floor", cand.Floor, "mission_id", cand.MissionID, "mission", missionName)
				case protocol.RuneStoneMissionResultAlreadyComplete:
					if cand.MissionID == lastAlreadyDoneID {
						alreadyDoneRetries++
					} else {
						lastAlreadyDoneID = cand.MissionID
						alreadyDoneRetries = 1
					}
					slog.Info("符灵秘境关卡已通关，刷新进度", "role_id", session.RoleID(),
						"mission_id", cand.MissionID, "mission", missionName, "retries", alreadyDoneRetries)
					if alreadyDoneRetries >= fushiPveMaxAlreadyDoneRetries {
						blocked[cand.MissionID] = true
					}
					continue
				case protocol.RuneStoneMissionResultMissionLock, protocol.RuneStoneMissionResultPlayerLevelLimit:
					slog.Info("符灵秘境关卡未满足进入条件，跳过并尝试其它章节", "role_id", session.RoleID(),
						"mission_id", cand.MissionID, "mission", missionName,
						"result", enterRes, "result_text", protocol.RuneStoneMissionResultText(enterRes))
					blocked[cand.MissionID] = true
					continue
				case protocol.RuneStoneMissionResultFunctionUnopen, protocol.RuneStoneMissionResultFunctionNoOpen:
					slog.Info("符灵秘境功能未开放，6 小时后再试", "role_id", session.RoleID(),
						"result", enterRes, "result_text", protocol.RuneStoneMissionResultText(enterRes))
					return scheduler.NewCooldown(fushiPvePowerCooldown, "符灵秘境功能未开放")
				case protocol.RuneStoneMissionResultTimeCD:
					slog.Info("符灵秘境进入关卡冷却中，稍后再试", "role_id", session.RoleID(),
						"mission_id", cand.MissionID, "mission", missionName)
					return scheduler.NewCooldown(time.Minute, "符灵秘境战斗冷却")
				default:
					slog.Info("符灵秘境进入关卡失败，跳过本关", "role_id", session.RoleID(),
						"mission_id", cand.MissionID, "mission", missionName,
						"result", enterRes, "result_text", protocol.RuneStoneMissionResultText(enterRes))
					blocked[cand.MissionID] = true
					continue
				}

				attempts++

				// 3. 逐波调用 324/2 fight，直至整关通关 (next_waves<=0) 或战败/受阻。
				cdRetries := 0
				for wave := 1; wave <= fushiPveMaxWavesPerMission; {
					if ctx.Err() != nil {
						return ctx.Err()
					}

					fightResp, fFightErr := fightCaller.Call(
						protocol.BuildRuneStoneMissionFightPacket(),
						protocol.ActionIDRuneStoneMissionFight,
					)
					if fFightErr != nil || fightResp == nil {
						if abort := fightCaller.AbortErr(); abort != nil {
							return abort
						}
						slog.Info("符灵秘境战斗无回包，按连续丢包退避", "role_id", session.RoleID(),
							"mission_id", cand.MissionID, "mission", missionName, "wave", wave, "err", fFightErr)
						return scheduler.HandleSilentDropCtx(ctx, session, "fushi_pve", 3,
							30*time.Minute, "符灵秘境战斗无回包")
					}
					scheduler.ResetSilentDropsCtx(ctx, session, "fushi_pve")

					fightRes, fpErr := protocol.ParseRuneStoneMissionFightResult(fightResp.Payload)
					if fpErr != nil {
						slog.Warn("符灵秘境战斗回包解析失败，跳过本关", "role_id", session.RoleID(),
							"mission_id", cand.MissionID, "wave", wave, "err", fpErr)
						blocked[cand.MissionID] = true
						break
					}

					switch fightRes.Result {
					case protocol.RuneStoneMissionResultSuccess:
						cdRetries = 0
						if !fightRes.Won() {
							slog.Info("符灵秘境波次战败，跳过本关", "role_id", session.RoleID(),
								"mission_id", cand.MissionID, "mission", missionName,
								"wave", wave, "winner_id", fightRes.WinnerID)
							blocked[cand.MissionID] = true
							if cdWait := fushiPveCDWait(fightRes.CDOverTimestamp); cdWait > 0 {
								if cdWait > fushiPveMaxInlineCDWait {
									return scheduler.NewCooldown(cdWait, "符灵秘境战败冷却")
								}
								if !kit.Sleep(ctx, cdWait) {
									return ctx.Err()
								}
							}
							goto nextMission
						}

						slog.Info("符灵秘境波次胜利", "role_id", session.RoleID(),
							"mission_id", cand.MissionID, "mission", missionName,
							"wave", wave, "next_waves", fightRes.NextWaves,
							"has_tail", fightRes.HasTail, "awards", len(fightRes.Awards))

						if fightRes.HasTail {
							if fightRes.NextWaves <= 0 {
								cleared++
								slog.Info("符灵秘境关卡通关", "role_id", session.RoleID(),
									"mission_id", cand.MissionID, "mission", missionName,
									"waves_fought", wave, "cleared_this_run", cleared,
									"awards", len(fightRes.Awards))
								goto nextMission
							}
						} else if wave >= protocol.RuneStoneMissionWavesPerMission {
							cleared++
							slog.Info("符灵秘境关卡通关(按标准4波校验)", "role_id", session.RoleID(),
								"mission_id", cand.MissionID, "mission", missionName,
								"waves_fought", wave, "cleared_this_run", cleared)
							goto nextMission
						}

						wait := fushiPveWaveGap
						if cdWait := fushiPveCDWait(fightRes.CDOverTimestamp); cdWait > wait {
							if cdWait > fushiPveMaxInlineCDWait {
								return scheduler.NewCooldown(cdWait, "符灵秘境波次冷却")
							}
							wait = cdWait
						}
						if !kit.Sleep(ctx, wait) {
							return ctx.Err()
						}
						wave++

					case protocol.RuneStoneMissionResultTimeCD:
						cdWait := fushiPveCDWait(fightRes.CDOverTimestamp)
						if cdWait <= 0 {
							cdWait = fushiPveFallbackCDWait
						}
						if cdWait > fushiPveMaxInlineCDWait || cdRetries >= fushiPveMaxCDRetriesPerWave {
							slog.Info("符灵秘境战斗冷却中，交由调度器挂起", "role_id", session.RoleID(),
								"mission_id", cand.MissionID, "mission", missionName,
								"wave", wave, "wait", cdWait)
							return scheduler.NewCooldown(cdWait, "符灵秘境战斗冷却")
						}
						cdRetries++
						slog.Info("符灵秘境短冷却，等待后重试当前波次", "role_id", session.RoleID(),
							"mission_id", cand.MissionID, "wave", wave, "wait", cdWait, "retry", cdRetries)
						if !kit.Sleep(ctx, cdWait) {
							return ctx.Err()
						}

					case protocol.RuneStoneMissionResultNoEnterMission:
						slog.Info("符灵秘境战斗返回未进入副本，刷新进度", "role_id", session.RoleID(),
							"mission_id", cand.MissionID, "mission", missionName, "wave", wave)
						if wave == 1 {
							blocked[cand.MissionID] = true
						}
						goto nextMission

					case protocol.RuneStoneMissionResultFunctionUnopen, protocol.RuneStoneMissionResultFunctionNoOpen:
						slog.Info("符灵秘境功能未开放，6 小时后再试", "role_id", session.RoleID(),
							"result", fightRes.Result, "result_text", protocol.RuneStoneMissionResultText(fightRes.Result))
						return scheduler.NewCooldown(fushiPvePowerCooldown, "符灵秘境功能未开放")

					default:
						slog.Info("符灵秘境战斗返回失败结果码，跳过本关", "role_id", session.RoleID(),
							"mission_id", cand.MissionID, "mission", missionName, "wave", wave,
							"result", fightRes.Result, "result_text", protocol.RuneStoneMissionResultText(fightRes.Result))
						blocked[cand.MissionID] = true
						goto nextMission
					}
				}
			nextMission:
			}

			slog.Info("符灵秘境单轮推进达到上限，等待下次调度",
				"role_id", session.RoleID(), "cleared_this_run", cleared, "attempts", attempts)
			return nil
		},
	)
}

// fushiPveCDWait 根据服务端返回的 cd_overtimestamp 计算剩余冷却时长（带 500ms 缓冲）。
func fushiPveCDWait(cdOverTS int32) time.Duration {
	if cdOverTS <= 0 {
		return 0
	}
	until := time.Unix(int64(cdOverTS), 0)
	rem := until.Sub(fushiPveNowFunc())
	if rem <= 0 {
		return 0
	}
	return rem + 500*time.Millisecond
}
