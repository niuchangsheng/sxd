// 本文件实现三界修炼 (Mod_ThreeWorld 529 / 人界修炼 Mod_HumanWorld 531)。
//
// 完整链路对齐官方 Main.swf (ThreeWorldController / HumanWorldAutoPracticeView / HumanWorldMapView)：
//  1. 主服 529/1 get_status 读取三界状态 (status, field_id, next_time, next_refine)；
//  2. 主服 531/12 practice_info 读取当前人界修炼房位与炼化进度；
//  3. 若三界处于可参与期且 field_id > 0，通过主服 529/2 get_login_info(field_id) 获取跨服凭据，
//     建立短生命周期三界跨服连接并执行 529/3 login；
//  4. 在三界跨服会话上查询 531/27 auto_practice_panel 获取本季全部刷出城镇及实时解锁态，
//     按配置策略（默认 max_elements：已解锁优先 + 五行总数和最高 Top 3）自动比对并在变化时
//     调用 531/28 set_auto_practice 同步游戏内 3 档自动修炼优先级；
//  5. 若已完成 (COMPLETE) 先在跨服调用 531/14 stop_practice 结算，随后在空闲态 (IDLE/OPEN)
//     按 3 优先级（及可选满房兜底队列）依次调用 531/30 auto_practice(town_id) + 531/13 start_practice；
//  6. 若正在修炼，自动在 min(炼化完成时刻+15s, 次日 00:05) 唤醒，既准时结算又在每日新区域解锁后
//     自动重新排序并同步最新 Top 3。
//
// 严守 0 元宝红线：绝不调用 531/15 加速或任何元宝操作。
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

var threeWorldCSTLoc = time.FixedZone("CST", 8*3600)

// threeWorldWaitUntil 判断三界状态是否处于“等待开放期” (status == 7 WAIT)，并返回服务端给出的开放时间点。
//
// 529/1 get_status 布局（ThreeWorldData.get_status）：
//   [UByte result][UByte status][Int32 field_id][Int32 next_time][Int32 next_refine]
// 注意：V1 是 field_id（如 s0 战区 ID 恰好为 7），而非状态码！只有 status == ThreeWorldWait (7)
// 时才处于等待开放期，此时 V2 (next_time) 为下次开放 Unix 时间戳。
func threeWorldWaitUntil(st *protocol.ThreeWorldStatus, now time.Time) (time.Time, bool) {
	if st == nil || st.Result() != protocol.ThreeWorldSuccess ||
		st.Status() != protocol.ThreeWorldWait || st.NextTime() <= 0 {
		return time.Time{}, false
	}
	until := time.Unix(int64(st.NextTime()), 0)
	if until.Before(now.Add(time.Minute)) || until.After(now.Add(30*24*time.Hour)) {
		return time.Time{}, false
	}
	return until, true
}

// nextThreeWorldDailyReset 返回下一个北京时间 00:05（用于在次日新区域解锁后及时重排 3 优先级）。
func nextThreeWorldDailyReset(now time.Time) time.Time {
	cst := now.In(threeWorldCSTLoc)
	nextDay := time.Date(cst.Year(), cst.Month(), cst.Day()+1, 0, 5, 0, 0, threeWorldCSTLoc)
	return nextDay
}

// formatThreeWorldPrioritySummary 将 3 槽优先级格式化为易读摘要，如 "#1 囚灵塔(总10) > #2 封天陵(总6) > #3 幽竹林(总4)"。
func formatThreeWorldPrioritySummary(triple [3]int32) string {
	parts := make([]string, 0, 3)
	for i, tid := range triple {
		if tid <= 0 {
			continue
		}
		if meta, ok := protocol.LookupThreeWorldTown(tid); ok {
			parts = append(parts, fmt.Sprintf("#%d %s(总%d)", i+1, meta.Name, meta.ElementSum()))
		} else {
			parts = append(parts, fmt.Sprintf("#%d 城镇#%d", i+1, tid))
		}
	}
	if len(parts) == 0 {
		return "未设置"
	}
	return strings.Join(parts, " > ")
}

// NewThreeWorldRoutine 使用默认配置（按五行总数和自动选 Top 3 + 满房兜底）构造三界修炼任务。
func NewThreeWorldRoutine() scheduler.ActivityRoutine {
	return NewThreeWorldRoutineWithConfig(config.ThreeWorldConfig{})
}

// NewThreeWorldRoutineWithConfig 使用指定三界修炼配置构造三界修炼任务。
func NewThreeWorldRoutineWithConfig(cfg config.ThreeWorldConfig) scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	mode := cfg.EffectiveMode()
	preferElem := cfg.EffectivePreferElement()
	fallbackWhenFull := cfg.EffectiveFallbackWhenFull()
	manualTowns := append([]int32(nil), cfg.ManualTowns...)

	return scheduler.NewBaseRoutine(
		"three_world",
		"daily",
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
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDThreeWorld)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("三界修炼功能开放状态查询失败，跳过本轮", "role_id", session.RoleID(), "err", fErr)
				return nil
			}
			if !open {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					Summary: "三界修炼功能尚未开放",
				})
				slog.Info("三界修炼功能未开放，6 小时后再检查",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDThreeWorld)
				return scheduler.NewCooldown(6*time.Hour, "三界修炼功能未开放")
			}

			caller := kit.NewCaller(ctx, session, callTimeout)
			callMain := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					slog.Info("三界修炼主服协议无回包", "role_id", session.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}

			now := time.Now()
			var statusObj *protocol.ThreeWorldStatus
			twStatus := uint8(0)
			hasTWStatus := false
			fieldID := int32(0)
			nextRefine := int32(0)

			// 1. 主服 529/1 get_status：确认开放状态、战区 field_id、下次炼化完成时间。
			if statusResp := callMain(protocol.BuildThreeWorldStatusPacket(), protocol.ActionIDThreeWorldStatus); statusResp != nil {
				st, err := protocol.ParseThreeWorldStatus(statusResp.Payload)
				if err != nil {
					slog.Warn("三界状态解析失败", "role_id", session.RoleID(), "err", err)
				} else {
					statusObj = st
					slog.Info("三界修炼状态", "role_id", session.RoleID(),
						"result", st.Result(),
						"status", st.Status(),
						"status_text", protocol.ThreeWorldStatusText(st.Status()),
						"field_id", st.FieldID(),
						"next_time", st.NextTime(),
						"next_refine", st.NextRefine())

					if st.Result() == protocol.ThreeWorldSuccess {
						twStatus = st.Status()
						hasTWStatus = true
						fieldID = st.FieldID()
						nextRefine = st.NextRefine()
					}

					if until, ok := threeWorldWaitUntil(st, now); ok {
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							Summary: fmt.Sprintf("三界修炼等待开放（预计 %s 开启）", until.In(threeWorldCSTLoc).Format("01-02 15:04")),
						})
						slog.Info("三界修炼处于等待期，按服务端开放时间唤醒",
							"role_id", session.RoleID(), "wake_at", until.Format(time.RFC3339))
						return scheduler.NewCooldownUntil(until, "三界修炼等待期（按服务端开放时间唤醒）")
					}
					if st.Result() == protocol.ThreeWorldSuccess &&
						(st.Status() == protocol.ThreeWorldClose || st.Status() == protocol.ThreeWorldReset) {
						msg := fmt.Sprintf("三界修炼当前%s，稍后再检", protocol.ThreeWorldStatusText(st.Status()))
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{Summary: msg})
						return scheduler.NewCooldown(2*time.Hour, msg)
					}
				}
			} else if abort := caller.AbortErr(); abort != nil {
				return abort
			}

			// 2. 主服 531/12 practice_info：读取当前人界修炼房位、炼化次数与进度。
			var pInfo *protocol.HumanWorldPracticeInfo
			infoResp := callMain(protocol.BuildHumanWorldPracticePacket(), protocol.ActionIDHumanWorldPractice)
			if infoResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if fieldID <= 0 {
					slog.Info("人界修炼面板无回包，稍后重试", "role_id", session.RoleID())
					return scheduler.NewCooldown(30*time.Minute, "人界修炼面板无回包")
				}
			} else {
				parsed, err := protocol.ParseHumanWorldPracticeInfo(infoResp.Payload)
				if err != nil {
					slog.Warn("人界修炼面板解析失败，稍后重试", "role_id", session.RoleID(), "err", err)
					if fieldID <= 0 {
						return scheduler.NewCooldown(10*time.Minute, "人界修炼面板解析失败")
					}
				} else if parsed.Result != protocol.HumanWorldSuccess {
					slog.Info("人界修炼主服面板返回不可用", "role_id", session.RoleID(),
						"result", parsed.Result, "result_text", protocol.HumanWorldResultText(parsed.Result))
					if fieldID <= 0 {
						return scheduler.NewCooldown(2*time.Hour, "人界修炼未开放")
					}
				} else {
					pInfo = parsed
					slog.Info("人界修炼面板", "role_id", session.RoleID(),
						"town_id", parsed.TownID, "town", protocol.ThreeWorldTownName(parsed.TownID),
						"room_id", parsed.RoomID, "next_time", parsed.NextTime,
						"refine", fmt.Sprintf("%d/%d", parsed.RefineTimes, parsed.RefineMax),
						"week", fmt.Sprintf("%d/%d", parsed.WeekNum, parsed.WeekMax))
				}
			}

			// 解析当前主状态：优先使用 529/1 status；未拿到时回退至 531/12 的旧字段兼容。
			state := int32(-1)
			if hasTWStatus {
				state = int32(twStatus)
			} else if statusObj != nil && (statusObj.Sub == protocol.ThreeWorldIdle ||
				statusObj.Sub == protocol.ThreeWorldPractice || statusObj.Sub == protocol.ThreeWorldComplete) {
				state = int32(statusObj.Sub)
			} else if pInfo != nil {
				state = pInfo.RefineTimes
			}

			// 3. 若 field_id <= 0（无法建立三界跨服连接，例如仅主服桩测试），回退到主服兼容逻辑。
			if fieldID <= 0 {
				return executeThreeWorldMainFallback(ctx, session, callMain, state)
			}

			// 4. 复用或建立常驻三界跨服会话 (529/2 -> 529/3)：不可主动 Close，否则服务端会移出房间并中止修炼。
			twSess, twErr := session.EnsureThreeWorldSession(ctx, fieldID)
			if twErr != nil {
				slog.Warn("三界跨服连接失败，稍后重试", "role_id", session.RoleID(), "field_id", fieldID, "err", twErr)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					Summary: fmt.Sprintf("三界跨服(战区#%d)连接失败，稍后重试", fieldID),
				})
				return scheduler.NewCooldown(15*time.Minute, "三界跨服连接失败")
			}

			twCaller := kit.NewCaller(ctx, twSess, callTimeout)
			callTW := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := twCaller.Call(pkt, act)
				if err != nil {
					slog.Info("三界跨服协议无回包", "role_id", session.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}

			// 5. 拉取 531/27 auto_practice_panel，获取本季全部刷出城镇及实时解锁态。
			var spawnedTowns []protocol.ThreeWorldAutoTown
			var currentTriple [3]int32
			prioritySynced := false
			prioritySyncErr := ""

			if panelResp := callTW(protocol.BuildHumanWorldAutoPracticePanelPacket(), protocol.ActionIDHumanWorldAutoPracticePanel); panelResp != nil {
				pRes, towns, pErr := protocol.ParseHumanWorldAutoPracticePanel(panelResp.Payload)
				if pErr != nil {
					slog.Warn("三界自动修炼面板解析失败", "role_id", session.RoleID(), "err", pErr)
				} else if pRes != protocol.HumanWorldSuccess {
					slog.Info("三界自动修炼面板返回非成功", "role_id", session.RoleID(),
						"result", pRes, "result_text", protocol.HumanWorldResultText(pRes))
				} else {
					spawnedTowns = towns
					currentTriple = protocol.ExtractCurrentThreeWorldPriorities(towns)

					// 计算期望的 3 档优先级
					var desiredTriple [3]int32
					switch mode {
					case config.ThreeWorldModeMaxElements:
						desiredTriple = protocol.NormalizePriorityTriple(
							protocol.ComputeBestThreeWorldPriorities(towns, preferElem),
						)
					case config.ThreeWorldModeManual:
						spawnedSet := make(map[int32]struct{}, len(towns))
						for _, t := range towns {
							spawnedSet[t.TownID] = struct{}{}
						}
						filtered := make([]int32, 0, len(manualTowns))
						for _, tid := range manualTowns {
							if _, ok := spawnedSet[tid]; ok {
								filtered = append(filtered, tid)
							}
						}
						desiredTriple = protocol.NormalizePriorityTriple(filtered)
					case config.ThreeWorldModeOff:
						desiredTriple = currentTriple
					}

					// 若与游戏服务端已保存优先级不同，调用 531/28 set_auto_practice 自动同步
					if mode != config.ThreeWorldModeOff && desiredTriple != ([3]int32{}) && desiredTriple != currentTriple {
						setResp := callTW(
							protocol.BuildHumanWorldSetAutoPracticePacket(desiredTriple[:]),
							protocol.ActionIDHumanWorldSetAutoPractice,
						)
						if setResp == nil {
							prioritySyncErr = "同步优先级无回包"
						} else if code, cErr := protocol.ParseActionFirstByte(setResp.Payload, "保存自动修炼优先级"); cErr != nil {
							prioritySyncErr = "同步优先级解析失败"
						} else if code != protocol.HumanWorldSuccess {
							prioritySyncErr = protocol.HumanWorldResultText(code)
							slog.Warn("三界自动修炼优先级同步失败", "role_id", session.RoleID(),
								"result", code, "reason", prioritySyncErr,
								"desired", desiredTriple)
						} else {
							slog.Info("三界自动修炼优先级已自动更新",
								"role_id", session.RoleID(),
								"mode", mode,
								"before", formatThreeWorldPrioritySummary(currentTriple),
								"after", formatThreeWorldPrioritySummary(desiredTriple))
							currentTriple = desiredTriple
							prioritySynced = true
							// 同步刷新内存中的 seq 标记用于进度展示
							seqByTown := map[int32]int32{}
							for i, tid := range currentTriple {
								if tid > 0 {
									seqByTown[tid] = int32(i + 1)
								}
							}
							for i := range spawnedTowns {
								spawnedTowns[i].Seq = seqByTown[spawnedTowns[i].TownID]
							}
						}
					}
				}
			}

			// 6. 状态说明（对齐 Main.swf HumanWorldMapView.tryAutoPractice 与 HumanWorldTownMapViewLang）：
			//   - COMPLETE(6) 表示今日修炼已全部完成，绝不可调用 531/14 stop_practice（stop_practice 会强行中止进行中修炼并损失进度）。
			settled := false

			// 7. 空闲 / 开放态：按 3 优先级（+ 可选满房兜底队列）自动进房并开始修炼（531/30 + 531/13）。
			startedTownID := int32(0)
			allRoomFull := false
			limitReached := false
			limitReason := ""
			var startAttempts []string

			if state == int32(protocol.ThreeWorldIdle) || state == int32(protocol.ThreeWorldOpen) {
				unlockMap := make(map[int32]bool, len(spawnedTowns))
				for _, t := range spawnedTowns {
					unlockMap[t.TownID] = t.IsUnlock
				}

				candidates := make([]int32, 0, len(spawnedTowns)+3)
				seen := make(map[int32]struct{}, len(spawnedTowns)+3)
				addCand := func(tid int32, requireUnlock bool) {
					if tid <= 0 {
						return
					}
					if _, dup := seen[tid]; dup {
						return
					}
					if requireUnlock && len(unlockMap) > 0 && !unlockMap[tid] {
						return
					}
					seen[tid] = struct{}{}
					candidates = append(candidates, tid)
				}
				for _, tid := range currentTriple {
					addCand(tid, true)
				}
				if fallbackWhenFull {
					for _, tid := range protocol.OrderedUnlockedThreeWorldTowns(spawnedTowns, preferElem) {
						addCand(tid, true)
					}
				}

				for _, tid := range candidates {
					autoResp := callTW(protocol.BuildHumanWorldAutoPracticePacket(tid), protocol.ActionIDHumanWorldAutoPractice)
					if autoResp == nil {
						startAttempts = append(startAttempts, fmt.Sprintf("%s:无回包", protocol.ThreeWorldTownName(tid)))
						continue
					}
					aCode, aErr := protocol.ParseActionFirstByte(autoResp.Payload, "人界自动进房")
					if aErr != nil {
						continue
					}
					if aCode == protocol.HumanWorldSuccess || aCode == protocol.HumanWorldInThisRoom {
						startResp := callTW(protocol.BuildHumanWorldStartPacket(), protocol.ActionIDHumanWorldStart)
						if startResp == nil {
							startAttempts = append(startAttempts, fmt.Sprintf("%s:开始修炼无回包", protocol.ThreeWorldTownName(tid)))
							break
						}
						sCode, sErr := protocol.ParseActionFirstByte(startResp.Payload, "人界开始修炼")
						if sErr != nil {
							break
						}
						slog.Info("人界自动进房并开始修炼",
							"role_id", session.RoleID(),
							"town_id", tid, "town", protocol.ThreeWorldTownName(tid),
							"enter_code", aCode, "start_code", sCode,
							"start_text", protocol.HumanWorldResultText(sCode))
						if sCode == protocol.HumanWorldSuccess {
							startedTownID = tid
							state = int32(protocol.ThreeWorldPractice)
							// 保持三界跨服会话短暂存活，等待跨服向主服回写并复核真实状态与炼化倒计时
							select {
							case <-ctx.Done():
							case <-time.After(600 * time.Millisecond):
							}
							if st2Resp := callMain(protocol.BuildThreeWorldStatusPacket(), protocol.ActionIDThreeWorldStatus); st2Resp != nil {
								if st2, e2 := protocol.ParseThreeWorldStatus(st2Resp.Payload); e2 == nil && st2.Result() == protocol.ThreeWorldSuccess {
									slog.Info("人界开始修炼后主服复核状态(跨服未断)",
										"role_id", session.RoleID(),
										"status", st2.Status(), "status_text", protocol.ThreeWorldStatusText(st2.Status()),
										"next_refine", st2.NextRefine())
									if st2.NextRefine() > 0 {
										nextRefine = st2.NextRefine()
									}
								}
							}
							if p2Resp := callMain(protocol.BuildHumanWorldPracticePacket(), protocol.ActionIDHumanWorldPractice); p2Resp != nil {
								if p2, e2 := protocol.ParseHumanWorldPracticeInfo(p2Resp.Payload); e2 == nil && p2.Result == protocol.HumanWorldSuccess {
									pInfo = p2
									slog.Info("人界开始修炼后主服复核面板(跨服未断)",
										"role_id", session.RoleID(),
										"town_id", p2.TownID, "room_id", p2.RoomID,
										"next_time", p2.NextTime, "refine", fmt.Sprintf("%d/%d", p2.RefineTimes, p2.RefineMax))
								}
							}
							break
						}
						if sCode == protocol.HumanWorldMaxRefine || sCode == protocol.HumanWorldEnterTomorrow {
							limitReached = true
							limitReason = protocol.HumanWorldResultText(sCode)
							break
						}
						startAttempts = append(startAttempts, fmt.Sprintf("%s:开始失败(%s)",
							protocol.ThreeWorldTownName(tid), protocol.HumanWorldResultText(sCode)))
						break
					}

					if aCode == protocol.HumanWorldRoomFull || aCode == protocol.HumanWorldTownLock || aCode == protocol.HumanWorldNotRoom {
						startAttempts = append(startAttempts, fmt.Sprintf("%s:%s",
							protocol.ThreeWorldTownName(tid), protocol.HumanWorldResultText(aCode)))
						if aCode == protocol.HumanWorldRoomFull {
							allRoomFull = true
						}
						continue
					}
					if aCode == protocol.HumanWorldAllRoomFull {
						allRoomFull = true
						startAttempts = append(startAttempts, fmt.Sprintf("%s:全部满房", protocol.ThreeWorldTownName(tid)))
						break
					}
					if aCode == protocol.HumanWorldMaxRefine || aCode == protocol.HumanWorldEnterTomorrow {
						limitReached = true
						limitReason = protocol.HumanWorldResultText(aCode)
						break
					}
					startAttempts = append(startAttempts, fmt.Sprintf("%s:%s",
						protocol.ThreeWorldTownName(tid), protocol.HumanWorldResultText(aCode)))
				}
				if startedTownID > 0 {
					allRoomFull = false
				}
			}

			// 8. 汇报结构化执行进度（展示当前房位、3 档优先级与本季全部刷出区域）。
			activeTownID := startedTownID
			if activeTownID == 0 && pInfo != nil {
				activeTownID = pInfo.TownID
			}
			prog := buildThreeWorldProgress(
				state, activeTownID, pInfo, currentTriple, spawnedTowns,
				mode, prioritySynced, prioritySyncErr, settled, startedTownID,
				allRoomFull, limitReached, limitReason, startAttempts,
			)
			scheduler.ReportProgress(ctx, prog)

			// 9. 智能唤醒：既准时在炼化完成时结算，也在次日 00:05 新区域解锁后立即重排 Top 3。
			nextReset := nextThreeWorldDailyReset(now)
			if limitReached {
				return scheduler.NewCooldownUntil(nextReset, fmt.Sprintf("三界修炼%s，次日 00:05 唤醒", limitReason))
			}
			if allRoomFull && startedTownID == 0 {
				return scheduler.NewCooldown(20*time.Minute, "三界修炼候选区域均满房，20 分钟后重试")
			}
			if state == int32(protocol.ThreeWorldPractice) {
				wakeAt := now.Add(2 * time.Hour)
				candTS := nextRefine
				if candTS <= 0 && pInfo != nil {
					candTS = pInfo.NextTime
				}
				if candTS > 0 {
					t := time.Unix(int64(candTS), 0).Add(15 * time.Second)
					if t.After(now.Add(30*time.Second)) && t.Before(now.Add(48*time.Hour)) {
						wakeAt = t
					}
				}
				if nextReset.After(now.Add(time.Minute)) && nextReset.Before(wakeAt) {
					wakeAt = nextReset
				}
				return scheduler.NewCooldownUntil(wakeAt, "三界修炼进行中（到点结算或跨日重排优先级）")
			}
			if state == int32(protocol.ThreeWorldComplete) {
				return scheduler.NewCooldownUntil(nextReset, "今日三界修炼已全部完成，次日 00:05 唤醒")
			}
			return nil
		},
	)
}

func executeThreeWorldMainFallback(
	ctx context.Context,
	session *client.RoleSession,
	call func(*protocol.Packet, uint32) *protocol.Packet,
	state int32,
) error {
	switch state {
	case int32(protocol.ThreeWorldIdle):
		startResp := call(protocol.BuildHumanWorldStartPacket(), protocol.ActionIDHumanWorldStart)
		if startResp == nil {
			slog.Info("人界开始修炼无回包，稍后重试", "role_id", session.RoleID())
			return scheduler.NewCooldown(10*time.Minute, "人界开始修炼无回包")
		}
		code, sErr := protocol.ParseActionFirstByte(startResp.Payload, "人界开始修炼")
		if sErr != nil {
			return nil
		}
		slog.Info("人界开始修炼结果", "role_id", session.RoleID(),
			"result", code, "result_text", protocol.HumanWorldResultText(code))
		if code != protocol.HumanWorldSuccess {
			return scheduler.NewCooldown(2*time.Hour, "人界开始修炼未成功")
		}
	case int32(protocol.ThreeWorldComplete):
		slog.Info("今日人界修炼已完成，无需中止操作", "role_id", session.RoleID())
		return scheduler.NewCooldownUntil(nextThreeWorldDailyReset(time.Now()), "今日三界修炼已完成，次日 00:05 唤醒")
	default:
		slog.Info("人界修炼状态无需操作", "role_id", session.RoleID(), "state", state)
	}
	return nil
}

func buildThreeWorldProgress(
	state int32,
	activeTownID int32,
	pInfo *protocol.HumanWorldPracticeInfo,
	triple [3]int32,
	spawned []protocol.ThreeWorldAutoTown,
	mode string,
	prioritySynced bool,
	prioritySyncErr string,
	settled bool,
	startedTownID int32,
	allRoomFull bool,
	limitReached bool,
	limitReason string,
	startAttempts []string,
) scheduler.RoutineProgress {
	priSummary := formatThreeWorldPrioritySummary(triple)
	var summary string
	switch {
	case startedTownID > 0:
		meta, ok := protocol.LookupThreeWorldTown(startedTownID)
		elemText := ""
		if ok {
			elemText = " (" + meta.FormatElements() + ")"
		}
		prefix := ""
		if settled {
			prefix = "已结算并"
		}
		if prioritySynced {
			prefix += "已自动更新 Top3 优先级并"
		}
		summary = fmt.Sprintf("%s进入「%s」%s 开始修炼 · 优先级：%s",
			prefix, protocol.ThreeWorldTownName(startedTownID), elemText, priSummary)
	case limitReached:
		summary = fmt.Sprintf("三界修炼%s · 优先级：%s", limitReason, priSummary)
	case allRoomFull:
		summary = fmt.Sprintf("候选区域满房等待空位 · 优先级：%s", priSummary)
	case state == int32(protocol.ThreeWorldPractice):
		townDesc := protocol.ThreeWorldTownName(activeTownID)
		if meta, ok := protocol.LookupThreeWorldTown(activeTownID); ok {
			townDesc = fmt.Sprintf("%s (%s)", meta.Name, meta.FormatElements())
		}
		syncTag := ""
		if prioritySynced {
			syncTag = " · 已自动更新 3 优先级"
		}
		summary = fmt.Sprintf("修炼中：%s%s · 优先级：%s", townDesc, syncTag, priSummary)
	default:
		syncTag := ""
		if prioritySynced {
			syncTag = "已自动更新 3 优先级 · "
		}
		summary = fmt.Sprintf("%s当前状态：%s · 优先级：%s",
			syncTag, protocol.ThreeWorldStatusText(uint8(state)), priSummary)
	}

	items := make([]scheduler.ProgressItem, 0, 8+len(spawned))
	if pInfo != nil {
		detail := fmt.Sprintf("当前位置：%s", protocol.ThreeWorldTownName(activeTownID))
		if pInfo.RoomID > 0 {
			detail += fmt.Sprintf(" 房#%d", pInfo.RoomID)
		}
		if pInfo.RefineMax > 0 {
			detail += fmt.Sprintf(" · 炼化 %d/%d", pInfo.RefineTimes, pInfo.RefineMax)
		}
		if pInfo.WeekMax > 0 {
			detail += fmt.Sprintf(" · 周限 %d/%d", pInfo.WeekNum, pInfo.WeekMax)
		}
		st := "done"
		if state == int32(protocol.ThreeWorldIdle) {
			st = "pending"
		}
		items = append(items, scheduler.ProgressItem{
			Key:    "practice_state",
			Label:  "人界修炼实时状态",
			Detail: detail,
			Status: st,
		})
	}

	modeLabel := map[string]string{
		config.ThreeWorldModeMaxElements: "自动按五行总数和重排",
		config.ThreeWorldModeManual:      "手动固定优先级",
		config.ThreeWorldModeOff:         "仅沿用游戏内设置",
	}[mode]
	priStatus := "done"
	priDetail := fmt.Sprintf("策略：%s · %s", modeLabel, priSummary)
	if prioritySyncErr != "" {
		priStatus = "blocked"
		priDetail += " · 同步异常：" + prioritySyncErr
	}
	items = append(items, scheduler.ProgressItem{
		Key:    "priority_summary",
		Label:  "自动修炼 3 优先级",
		Detail: priDetail,
		Status: priStatus,
	})

	if len(startAttempts) > 0 {
		items = append(items, scheduler.ProgressItem{
			Key:    "start_attempts",
			Label:  "本轮进房尝试轨迹",
			Detail: strings.Join(startAttempts, " / "),
			Status: "skipped",
		})
	}

	// 附加本季刷出城镇清单（按五行总和倒序）
	ranked := protocol.ComputeBestThreeWorldPriorities(spawned, "")
	bestRank := make(map[int32]int, len(ranked))
	for i, tid := range ranked {
		bestRank[tid] = i + 1
	}
	for _, t := range spawned {
		meta, ok := protocol.LookupThreeWorldTown(t.TownID)
		name := protocol.ThreeWorldTownName(t.TownID)
		detail := "未知区域"
		if ok {
			detail = fmt.Sprintf("%s · %s · %d×%d人位", meta.TierName(), meta.FormatElements(), meta.RoomNum, meta.RoomLimit)
		}
		if t.Seq > 0 {
			detail = fmt.Sprintf("当前优先级 #%d · %s", t.Seq, detail)
		} else if rk, has := bestRank[t.TownID]; has {
			detail = fmt.Sprintf("推荐 #%d · %s", rk, detail)
		}
		st := "skipped"
		if t.IsUnlock {
			if t.Seq > 0 {
				st = "done"
			} else {
				st = "pending"
			}
		} else {
			detail = "未解锁 · " + detail
		}
		items = append(items, scheduler.ProgressItem{
			Key:    fmt.Sprintf("town_%d", t.TownID),
			Label:  fmt.Sprintf("%s (#%d)", name, t.TownID),
			Detail: detail,
			Status: st,
		})
	}

	return scheduler.RoutineProgress{
		Summary: summary,
		Items:   items,
	}
}
