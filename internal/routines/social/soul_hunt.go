// 本文件实现灵域猎妖完整自动化 (Mod_SoulHunt_Base 669 & Mod_SoulHuntBlessGift_Base 672)：
//   1. 灵域猎场挑战：669/1 主面板 → 669/3 关卡面板(step) → 669/5 免费挑战(step)（严禁调用 669/4 买次数）
//   2. 领取挑战奖励：669/9 任务面板 → 669/10 领取所有已达成且未领的猎妖任务奖励
//   3. 化身赋能批量升级：669/6 技能面板 → 669/7 批量升级所有已解锁且可负担的属性点（含 0 潜能免费解锁项）
//   4. 领取灵域福赠奖励：672/0 福赠面板 → 672/2 领取所有已解锁免费档（或已激活档）奖励（严禁调用 672/1 付费激活）
//
// 全程严格 0 元宝消耗。
package social

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// maxSoulHuntBattles 单轮最多挑战次数（防止异常循环）。
const maxSoulHuntBattles = 8

// maxSoulHuntSkillUpgradeRounds 化身赋能批量升级单轮最多循环次数（防止异常死循环）。
const maxSoulHuntSkillUpgradeRounds = 40

// nextSoulHuntActivityTime 根据主面板 step_pairs 推算下一轮开放时间。
//
// 抓包实测 step_pairs 为 [轮次ID, 时间戳] 成对出现，每对是「本轮结束/下一轮
// 开始」（如 2026-11-22 23:59:30、2026-11-23 00:00:00）。取未来最近的两个
// 时间戳中的后一个作为下一轮开始时刻；只有一个时取该时刻。
func nextSoulHuntActivityTime(panel *protocol.SoulHuntMainPanel, now time.Time) time.Time {
	if panel == nil {
		return time.Time{}
	}
	var times []time.Time
	for _, p := range panel.StepPairs {
		if p[1] <= 0 {
			continue
		}
		t := time.Unix(int64(p[1]), 0)
		if t.After(now) {
			times = append(times, t)
		}
	}
	if len(times) == 0 {
		return time.Time{}
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	if len(times) >= 2 {
		return times[1]
	}
	return times[0]
}

// capFarEventWake 将跨多日/多周的远期活动唤醒时刻封顶到次日 00:05，
// 既避免当天高频空转，又能在官方临时提前调整活动排期时按日复查，避免盲睡数周。
func capFarEventWake(target, now time.Time) time.Time {
	dailyReset := scheduler.NextDailyReset(now)
	if target.IsZero() || target.After(dailyReset) {
		return dailyReset
	}
	return target
}

// planSoulHuntSkillBatch 根据化身等级、剩余潜能与当前各属性等级，规划下一轮批量升级的属性 ID 列表。
// 每项属性在单次 669/7 批量请求中最多出现 1 次（与官方 SoulHuntSkillView.onLevelUp 一致）。
func planSoulHuntSkillBatch(phantomLevel, leftPotential int32, skillLevels map[int32]int32) []int32 {
	if phantomLevel <= 0 {
		phantomLevel = 1
	}
	capLv := protocol.SoulHuntPhantomSkillCap(phantomLevel)
	rem := leftPotential
	var batch []int32
	for _, sk := range protocol.SoulHuntSkills {
		if sk.UnlockLevel > phantomLevel {
			continue
		}
		maxLv := sk.TopLevel
		if capLv < maxLv {
			maxLv = capLv
		}
		curLv := skillLevels[sk.ID]
		if curLv >= maxLv {
			continue
		}
		if sk.Potential > rem {
			continue
		}
		batch = append(batch, sk.ID)
		rem -= sk.Potential
	}
	return batch
}

// runSoulHuntSkillUpgrade 执行化身赋能批量升级，直至剩余潜能不足或所有已解锁属性满级。
func runSoulHuntSkillUpgrade(ctx context.Context, caller *kit.Caller, roleID string, phantomLevel int32, timeout time.Duration) int {
	totalUpgraded := 0
	for round := 0; round < maxSoulHuntSkillUpgradeRounds && ctx.Err() == nil; round++ {
		resp, err := caller.Call(protocol.BuildSoulHuntSkillPanelPacket(), protocol.ActionIDSoulHuntSkillPanel, timeout)
		if err != nil || resp == nil {
			break
		}
		sp, pErr := protocol.ParseSoulHuntSkillPanel(resp.Payload)
		if pErr != nil || sp.Result != protocol.SoulHuntSuccess {
			break
		}
		batch := planSoulHuntSkillBatch(phantomLevel, sp.LeftPotential, sp.SkillLevels)
		if len(batch) == 0 {
			break
		}
		upResp, upErr := caller.Call(protocol.BuildSoulHuntSkillUpgradePacket(batch), protocol.ActionIDSoulHuntSkillUpgrade, timeout)
		if upErr != nil || upResp == nil {
			break
		}
		code, cErr := protocol.ParseSoulHuntResult(upResp.Payload)
		if cErr != nil || code != protocol.SoulHuntSuccess {
			slog.Info("灵域猎妖化身赋能批量升级结束",
				"role_id", roleID, "batch", batch,
				"result", code, "result_text", protocol.SoulHuntResultText(code))
			break
		}
		totalUpgraded += len(batch)
		slog.Info("灵域猎妖化身赋能批量升级成功",
			"role_id", roleID, "round", round+1, "upgraded_ids", batch,
			"left_potential_before", sp.LeftPotential)
	}
	return totalUpgraded
}

// runSoulHuntTaskAwards 领取所有已达成且未领取的灵域猎场挑战任务奖励 (669/9 -> 669/10)。
func runSoulHuntTaskAwards(ctx context.Context, caller *kit.Caller, roleID string, phantomLevel int32, timeout time.Duration) (claimed int, newPhantomLevel int32) {
	newPhantomLevel = phantomLevel
	resp, err := caller.Call(protocol.BuildSoulHuntTaskPanelPacket(), protocol.ActionIDSoulHuntTaskPanel, timeout)
	if err != nil || resp == nil {
		return 0, newPhantomLevel
	}
	tp, pErr := protocol.ParseSoulHuntTaskPanel(resp.Payload)
	if pErr != nil || tp.Result != protocol.SoulHuntSuccess {
		return 0, newPhantomLevel
	}
	for _, task := range protocol.SoulHuntTasks {
		if ctx.Err() != nil {
			break
		}
		if tp.Claimed[task.ID] {
			continue
		}
		if tp.KillByType[task.Type] < task.TaskVal {
			continue
		}
		awResp, awErr := caller.Call(protocol.BuildSoulHuntGetTaskAwardPacket(task.ID), protocol.ActionIDSoulHuntGetTaskAward, timeout)
		if awErr != nil || awResp == nil {
			break
		}
		parsed, rErr := protocol.ParseSoulHuntTaskAwardResp(awResp.Payload)
		if rErr != nil || parsed.Result != protocol.SoulHuntSuccess {
			slog.Info("灵域猎妖领取挑战奖励返回非成功",
				"role_id", roleID, "task_id", task.ID,
				"result", parsed.Result, "result_text", protocol.SoulHuntResultText(parsed.Result))
			continue
		}
		claimed++
		if parsed.PhantomLevel > newPhantomLevel {
			newPhantomLevel = parsed.PhantomLevel
		}
		slog.Info("灵域猎妖挑战奖励领取成功",
			"role_id", roleID, "task_id", task.ID, "stage", task.Type,
			"kill_num", tp.KillByType[task.Type], "phantom_level", newPhantomLevel)
	}
	return claimed, newPhantomLevel
}

// runSoulHuntBlessGift 领取灵域福赠所有已解锁免费（或已激活）档位奖励 (672/0 -> 672/2)，严禁付费激活 672/1。
func runSoulHuntBlessGift(ctx context.Context, caller *kit.Caller, roleID string, timeout time.Duration) int {
	resp, err := caller.Call(protocol.BuildSoulHuntBlessMainPanelPacket(), protocol.ActionIDSoulHuntBlessMainPanel, timeout)
	if err != nil || resp == nil {
		return 0
	}
	bp, pErr := protocol.ParseSoulHuntBlessPanel(resp.Payload)
	if pErr != nil {
		slog.Warn("解析灵域福赠面板失败", "role_id", roleID, "err", pErr)
		return 0
	}
	claimed := 0
	for _, it := range bp.Items {
		if ctx.Err() != nil {
			break
		}
		if it.IsGet || it.Level > bp.NowLevel {
			continue
		}
		// 0 元宝红线：仅领取免费档，或账号自身已激活高级福赠时领取对应档位，绝不触发 672/1 付费激活。
		if !it.IsFree && !bp.IsActive {
			continue
		}
		awResp, awErr := caller.Call(protocol.BuildSoulHuntBlessGetAwardPacket(it.Level, it.AwardID), protocol.ActionIDSoulHuntBlessGetAward, timeout)
		if awErr != nil || awResp == nil {
			break
		}
		code, cErr := protocol.ParseSoulHuntResult(awResp.Payload)
		if cErr != nil {
			continue
		}
		if code != protocol.SoulHuntBlessSuccess {
			slog.Info("灵域福赠领奖返回非成功",
				"role_id", roleID, "level", it.Level, "award_id", it.AwardID,
				"result", code, "result_text", protocol.SoulHuntBlessResultText(code))
			if code == protocol.SoulHuntBlessItemPackFull {
				break
			}
			continue
		}
		claimed++
		slog.Info("灵域福赠奖励领取成功",
			"role_id", roleID, "level", it.Level, "award_id", it.AwardID,
			"item_id", it.ItemID, "item_num", it.ItemNum, "is_free", it.IsFree)
	}
	return claimed
}

// NewSoulHuntRoutine 构造灵域猎妖完整自动化任务（猎场挑战、挑战领奖、化身赋能批量升级、灵域福赠领奖）。
func NewSoulHuntRoutine() scheduler.ActivityRoutine {
	const callTimeout = 10 * time.Second
	const auxTimeout = 4 * time.Second
	// 实测成功挑战的回包在 1 秒内返回（00:43 连续三场），30 秒超时只会放大
	// 「服务端静默丢弃」时的空等；降到 15 秒。
	const fightTimeout = 15 * time.Second
	return scheduler.NewBaseRoutine(
		"soul_hunt",
		"social",
		scheduler.ScheduleCron,
		// 669/3 严格校验城镇/战场上下文：排在宝库(450)之后、所有其它战斗玩法之前。
		scheduler.PhasePriority(scheduler.PhaseTownSensitive, 29),
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			caller := kit.NewCaller(ctx, session, callTimeout)
			resyncCall := func(pkt *protocol.Packet, act uint32, timeout ...time.Duration) *protocol.Packet {
				resp, err := caller.CallResync(pkt, act, timeout...)
				if err != nil {
					slog.Info("灵域猎妖协议无回包", "role_id", session.RoleID(),
						"action", act, "err", err)
					return nil
				}
				return resp
			}

			// 严格 tmpBuff 尾链下不再按 30s 年龄主动拆链：
			// 先以带参 1/0 (ReturnToTown) 复位城镇并探测连接活性；若 1/0 正常回包说明连接
			// 健康（仅 669/1 自身业务静默丢弃，如 23:59:35~00:00:05 结算窗），重试一次即可，
			// 严禁拆毁健康共享会话；仅在 1/0 也无回包且会话超窗时才申请限频共享重建。
			panelResp := resyncCall(protocol.BuildSoulHuntMainPanelPacket(),
				protocol.ActionIDSoulHuntMainPanel)
			if panelResp == nil && caller.AbortErr() == nil {
				if session.ReturnToTown(ctx, min(callTimeout, 2*time.Second)) {
					panelResp = resyncCall(protocol.BuildSoulHuntMainPanelPacket(),
						protocol.ActionIDSoulHuntMainPanel)
				} else if since := session.ConnectionSince(); !since.IsZero() && time.Since(since) > client.HealthySessionAge {
					if err := session.EnsureFreshConnection(ctx, client.HealthySessionAge); err != nil {
						return err
					}
					panelResp = resyncCall(protocol.BuildSoulHuntMainPanelPacket(),
						protocol.ActionIDSoulHuntMainPanel)
				}
			}
			if panelResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "灵域猎妖主面板无回包")
			}
			panel, err := protocol.ParseSoulHuntMainPanel(panelResp.Payload)
			if err != nil {
				slog.Warn("解析灵域猎妖主面板失败，本轮跳过",
					"role_id", session.RoleID(), "err", err)
				return nil
			}
			if panel.Result != protocol.SoulHuntSuccess {
				slog.Info("灵域猎妖不可挑战", "role_id", session.RoleID(),
					"result", panel.Result, "result_text", protocol.SoulHuntResultText(panel.Result))
				if panel.Result == protocol.SoulHuntFuncNotOpen {
					return scheduler.NewCooldown(2*time.Hour, "灵域猎妖未开放")
				}
				return nil
			}
			step := panel.CurrentStep()
			phantomLv := panel.PhantomLevel()
			head := panelResp.Payload
			if len(head) > 160 {
				head = head[:160]
			}
			slog.Info("灵域猎妖主面板", "role_id", session.RoleID(), "step", step,
				"phantom_level", phantomLv, "values", panel.Values,
				"step_pairs", panel.StepPairs, "tail", panel.Tail,
				"payload_hex", fmt.Sprintf("%X", head))

			// 1. 战前化身赋能批量升级：先用现有潜能点满所有可升属性，再进猎场提战力！
			skillUpgrades := 0
			if phantomLv > 0 {
				skillUpgrades += runSoulHuntSkillUpgrade(ctx, caller, session.RoleID(), phantomLv, auxTimeout)
			}

			// 2. 灵域猎场免费挑战 (669/3 -> 669/5)
			fights := 0
			noChallengeTimes := false
			var deferredErr error
			if step <= 0 {
				slog.Info("灵域猎妖当前无可挑战关卡，继续执行领奖与赋能收尾", "role_id", session.RoleID())
			} else {
				// 挑战前先复位城镇清理上一玩法可能残留的战斗场景上下文，不再主动重建连接。
				_ = session.ReturnToTown(ctx, 4*time.Second)

				for fights < maxSoulHuntBattles && ctx.Err() == nil {
					challengeResp := resyncCall(protocol.BuildSoulHuntChallengePanelPacket(step),
						protocol.ActionIDSoulHuntChallengePanel)
					if challengeResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						// 本轮的挑战次数用尽时，服务端会静默丢弃 669/3。主面板的
						// step_pairs 已给出下一轮开放时间；若下一轮在 1 小时以后，
						// 直接唤醒到开放时间，避免每 10 分钟反复空等与丢包。
						nowTime := time.Now()
						if next := nextSoulHuntActivityTime(panel, nowTime); !next.IsZero() &&
							next.Sub(nowTime) > time.Hour {
							wakeAt := capFarEventWake(next, nowTime)
							slog.Info("灵域猎妖本轮已结束，按下一轮开放时间唤醒",
								"role_id", session.RoleID(), "next_open", next, "wake_at", wakeAt)
							deferredErr = scheduler.NewCooldownUntil(wakeAt, "灵域猎妖本轮已结束")
						} else {
							deferredErr = scheduler.HandleSilentDropCtx(ctx, session, "soul_hunt", 3,
								10*time.Minute, "灵域猎妖关卡面板无回包")
						}
						break
					}
					// 关卡面板成功不代表挑战动作可用，计数只在挑战请求真正回包后清零。
					chPanel, pErr := protocol.ParseSoulHuntChallengePanel(challengeResp.Payload)
					if pErr != nil {
						deferredErr = scheduler.NewCooldown(10*time.Minute, "灵域猎妖关卡面板解析失败")
						break
					}
					if chPanel.Result != protocol.SoulHuntSuccess {
						slog.Info("灵域猎妖关卡不可挑战，结束挑战阶段", "role_id", session.RoleID(),
							"step", step, "result", chPanel.Result, "result_text", protocol.SoulHuntResultText(chPanel.Result))
						break
					}
					if chPanel.HasDetail {
						if chPanel.AutoFightCount > 0 {
							_, _ = caller.Call(protocol.BuildSoulHuntViewAutoFightResultPacket(step),
								protocol.ActionIDSoulHuntViewAutoFightResult, auxTimeout)
						}
						if chPanel.LeftTimes <= 0 {
							noChallengeTimes = true
							slog.Info("灵域猎妖免费挑战次数已用尽", "role_id", session.RoleID(),
								"step", step, "top_kill", chPanel.TopKill, "have_award_task", chPanel.HaveAwardTask)
							break
						}
					}

					fightResp := resyncCall(protocol.BuildSoulHuntStartChallengePacket(step),
						protocol.ActionIDSoulHuntStartChallenge, fightTimeout)
					if fightResp == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						return scheduler.HandleSilentDropCtx(ctx, session, "soul_hunt", 3,
							10*time.Minute, "灵域猎妖挑战无回包")
					}
					scheduler.ResetSilentDropsCtx(ctx, session, "soul_hunt")
					code, pErr := protocol.ParseSoulHuntResult(fightResp.Payload)
					if pErr != nil {
						deferredErr = scheduler.NewCooldown(10*time.Minute, "灵域猎妖挑战回包解析失败")
						break
					}
					if code != protocol.SoulHuntSuccess {
						if code == protocol.SoulHuntNoChallengeTime {
							noChallengeTimes = true
						} else {
							slog.Info("灵域猎妖挑战结束", "role_id", session.RoleID(),
								"step", step, "fights", fights,
								"result", code, "result_text", protocol.SoulHuntResultText(code))
						}
						break
					}
					fights++
					slog.Info("灵域猎妖挑战成功", "role_id", session.RoleID(),
						"step", step, "fights", fights)

					// 刷新主面板，关卡与化身等级可能在胜利后推进。
					refresh := resyncCall(protocol.BuildSoulHuntMainPanelPacket(),
						protocol.ActionIDSoulHuntMainPanel)
					if refresh == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					next, rErr := protocol.ParseSoulHuntMainPanel(refresh.Payload)
					if rErr != nil || next.Result != protocol.SoulHuntSuccess {
						break
					}
					if next.PhantomLevel() > phantomLv {
						phantomLv = next.PhantomLevel()
					}
					if next.CurrentStep() <= 0 {
						break
					}
					if next.CurrentStep() != step {
						step = next.CurrentStep()
						slog.Info("灵域猎妖进入下一关", "role_id", session.RoleID(), "step", step)
					}
				}
			}

			// 3. 领取灵域猎场挑战任务奖励 (669/9 -> 669/10)
			taskAwards, newPhantomLv := runSoulHuntTaskAwards(ctx, caller, session.RoleID(), phantomLv, auxTimeout)
			leveledUp := newPhantomLv > phantomLv
			if newPhantomLv > phantomLv {
				phantomLv = newPhantomLv
			}

			// 4. 战后/领奖后若新增经验/升级，再跑一轮化身赋能批量升级把新潜能全部点满
			if phantomLv > 0 && (fights > 0 || taskAwards > 0 || leveledUp) {
				skillUpgrades += runSoulHuntSkillUpgrade(ctx, caller, session.RoleID(), phantomLv, auxTimeout)
			}

			// 5. 领取灵域福赠免费（或已激活）奖励 (672/0 -> 672/2)
			blessAwards := runSoulHuntBlessGift(ctx, caller, session.RoleID(), auxTimeout)

			slog.Info("灵域猎妖本轮完成", "role_id", session.RoleID(),
				"fights", fights, "task_awards", taskAwards,
				"skill_upgrades", skillUpgrades, "bless_awards", blessAwards,
				"phantom_level", phantomLv)

			if deferredErr != nil {
				return deferredErr
			}
			if noChallengeTimes {
				nowTime := time.Now()
				if next := nextSoulHuntActivityTime(panel, nowTime); !next.IsZero() {
					wakeAt := capFarEventWake(next, nowTime)
					slog.Info("灵域猎妖挑战次数不足，按下一轮开放时间唤醒",
						"role_id", session.RoleID(), "step", step, "fights", fights,
						"next_open", next.Format(time.RFC3339), "wake_at", wakeAt.Format(time.RFC3339))
					return scheduler.NewCooldownUntil(wakeAt, "灵域猎妖挑战次数不足")
				}
				return scheduler.NewCooldownUntil(scheduler.NextDailyReset(nowTime),
					"灵域猎妖挑战次数不足，等待次日重置")
			}
			return nil
		},
		scheduler.WithReturnToTown(),
	)
}
