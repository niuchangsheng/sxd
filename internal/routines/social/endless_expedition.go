// 本文件实现无尽洞天自动挑战 (Mod_EndlessExpedition_Base, Module 797)。
//
// 抓包基准: /tmp/henduo.pcapng（2026-11-14，qq s0）：
//
//	797/20 活动状态 → 797/21 面板（第 2 个 Int 为当前层）
//	→ 797/32 禁选列表(layer) → 797/22 怪物队伍(layer)
//	→ 797/23 挑战(layer) → 重新拉面板，层数变化则继续
//
// 不购买通行证/超级奖励（797/26、29 等），不消耗元宝。
package social

import (
	"context"
	"encoding/hex"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// maxEndlessChallenges 单轮最多挑战层数。
const maxEndlessChallenges = 6

const (
	// endlessLayerFailLimit 同一层连续「797/30 返回 NOT_PASS」的次数上限。
	// 达到后按战力不足暂停；否则每 5 分钟战斗冷却结束后都会再打一次，
	// 整天空转（2026-11-30 s1 在 layer=1 实测）。
	endlessLayerFailLimit = 3
	endlessLayerFailHold  = 6 * time.Hour
)

// endlessLayerFailures 记录 角色|层 的连续未通关次数（跨轮次保留）。
var endlessLayerFailures sync.Map

func endlessLayerFailKey(session *client.RoleSession, layer int32) string {
	return session.RoleID() + "|" + strconv.FormatInt(int64(layer), 10)
}

// noteEndlessLayerFailure 记录本层一次「未通关」；连续达到上限时返回 6 小时冷却。
func noteEndlessLayerFailure(session *client.RoleSession, layer int32) error {
	key := endlessLayerFailKey(session, layer)
	n := 1
	if v, ok := endlessLayerFailures.Load(key); ok {
		if prev, ok := v.(int); ok {
			n = prev + 1
		}
	}
	endlessLayerFailures.Store(key, n)
	if n < endlessLayerFailLimit {
		return nil
	}
	endlessLayerFailures.Delete(key)
	slog.Warn("无尽洞天本层连续未通关，战力不足，6 小时后再试",
		"role_id", session.RoleID(), "layer", layer, "failures", n)
	return scheduler.NewCooldown(endlessLayerFailHold, "无尽洞天本层连续未通关")
}

// NewEndlessExpeditionRoutine 构造无尽洞天挑战任务。
func NewEndlessExpeditionRoutine() scheduler.ActivityRoutine {
	const callTimeout = 10 * time.Second
	// 实测成功挑战的回包在 1 秒内返回（01:05 多次），35 秒超时只会让
	// 「服务端静默丢弃挑战」的单轮阻塞 70 秒（含 PrevAct 重试）。降到 15 秒。
	const fightTimeout = 15 * time.Second
	return scheduler.NewBaseRoutine(
		"endless_expedition",
		"social",
		scheduler.ScheduleCron,
		// 无尽洞天在长会话后段实测会被批量静默丢弃，登录后优先执行。
		scheduler.PhasePriority(scheduler.PhaseEarlyBattle, 10),
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			// 797/22 的前置窗口比其它读请求更短：2026-11-29 实测 53 秒会话
			// 上仍被静默丢弃（重连后立即恢复），因此与飞升/五行统一收紧到
			// 30 秒，入场即重建而不是先丢一次再补重建。
			const endlessFreshSessionAge = 30 * time.Second
			caller := kit.NewCaller(ctx, session, callTimeout)
			resyncCall := func(pkt *protocol.Packet, act uint32, timeout ...time.Duration) *protocol.Packet {
				resp, err := caller.CallResync(pkt, act, timeout...)
				if err != nil {
					slog.Info("无尽洞天协议无回包", "role_id", session.RoleID(),
						"action", act, "err", err)
					return nil
				}
				return resp
			}
			isSessionAged := func() bool {
				since := session.ConnectionSince()
				return !since.IsZero() && time.Since(since) > endlessFreshSessionAge
			}

			// 先查询状态与主面板：未开放或不可挑战时不重建健康会话。
			stateResp := resyncCall(protocol.BuildEndlessActivityStatePacket(),
				protocol.ActionIDEndlessActivityState)
			if stateResp == nil && caller.AbortErr() == nil && isSessionAged() {
				if err := session.EnsureFreshConnection(ctx, endlessFreshSessionAge); err != nil {
					return err
				}
				stateResp = resyncCall(protocol.BuildEndlessActivityStatePacket(),
					protocol.ActionIDEndlessActivityState)
			}
			if stateResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "无尽洞天状态无回包")
			}
			state, sErr := protocol.ParseEndlessActivityState(stateResp.Payload)
			if sErr != nil {
				return scheduler.NewCooldown(30*time.Minute, "无尽洞天状态解析失败")
			}
			slog.Info("无尽洞天活动状态", "role_id", session.RoleID(), "state", state)

			panelResp := resyncCall(protocol.BuildEndlessPanelPacket(),
				protocol.ActionIDEndlessPanel)
			if panelResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "无尽洞天面板无回包")
			}
			panel, pErr := protocol.ParseEndlessPanel(panelResp.Payload)
			if pErr != nil {
				slog.Warn("解析无尽洞天面板失败，本轮跳过", "role_id", session.RoleID(), "err", pErr)
				return nil
			}
			if panel.Result != protocol.EndlessSuccess {
				slog.Info("无尽洞天不可挑战", "role_id", session.RoleID(),
					"result", panel.Result, "result_text", protocol.EndlessResultText(panel.Result))
				if panel.Result == protocol.EndlessNotOpen {
					return scheduler.NewCooldown(2*time.Hour, "无尽洞天未开放")
				}
				return nil
			}
			layer := panel.Layer()
			// 同时打印 11 个面板字段：层号之外可能还有本层进度，
			// 用于判断「挑战成功但层数不变」是进度累积还是面板未推进。
			slog.Info("无尽洞天当前层", "role_id", session.RoleID(), "layer", layer,
				"values", panel.Values)
			if layer <= 0 {
				return nil
			}

			// 确认可挑战后，若会话已超过 60s 健康窗再按需重建并重拉面板。
			if isSessionAged() {
				if err := session.EnsureFreshConnection(ctx, endlessFreshSessionAge); err != nil {
					return err
				}
				_ = resyncCall(protocol.BuildEndlessActivityStatePacket(),
					protocol.ActionIDEndlessActivityState)
				_ = resyncCall(protocol.BuildEndlessPanelPacket(),
					protocol.ActionIDEndlessPanel)
			}

			// 797/22/23 只在新建会话的前约 60 秒内被服务端处理。入场前的年龄
			// 校验发生在拉面板之前，而 797/22 本身要等 10–25 秒（超时+重同步），
			// 挑战真正发送时会话可能已越过窗口：2026-11-28 13:55 实测 89 秒、
			// 14:06 实测 78 秒发送的 797/23 均被静默丢弃。因此在每次发送
			// 797/22 与 797/23 之前都按真实时刻复核，超窗则重建并重拉面板
			// （层数可能已推进）。返回值 stop=true 表示本轮应结束，err 为结果。
			challenges := 0
			// advances 单独统计本轮层数推进次数，避免进层消耗战斗预算。
			advances := 0
			// triedNextLayer 保证每轮最多尝试一次 797/30，避免未通关时反复请求。
			triedNextLayer := false
			ensureFreshForChallenge := func() (bool, error) {
				if !isSessionAged() {
					return false, nil
				}
				slog.Info("无尽洞天请求前会话已超健康窗口，重建后继续",
					"role_id", session.RoleID(), "layer", layer, "challenges", challenges)
				if err := session.EnsureFreshConnection(ctx, endlessFreshSessionAge); err != nil {
					return true, err
				}
				refreshed := resyncCall(protocol.BuildEndlessPanelPacket(),
					protocol.ActionIDEndlessPanel)
				if refreshed == nil {
					if abort := caller.AbortErr(); abort != nil {
						return true, abort
					}
					return true, scheduler.NewCooldown(10*time.Minute, "无尽洞天重建后拉面板失败")
				}
				nextPanel, nErr := protocol.ParseEndlessPanel(refreshed.Payload)
				if nErr != nil || nextPanel.Result != protocol.EndlessSuccess || nextPanel.Layer() <= 0 {
					slog.Info("无尽洞天重建后不可挑战，结束本轮", "role_id", session.RoleID(),
						"layer", layer, "err", nErr)
					return true, nil
				}
				if nextPanel.Layer() != layer {
					slog.Info("无尽洞天重建后层数变化", "role_id", session.RoleID(),
						"from", layer, "to", nextPanel.Layer())
					layer = nextPanel.Layer()
				}
				return false, nil
			}

			// tryEnterNextLayer 发送 797/30 进入下一层并按返回码刷新层号。
			//   advanced: 面板层号已推进（layer 已更新）
			//   notPass:  服务端明确返回 NOT_PASS(8)，即本层战斗未通关
			//   stop:     本轮应结束（无回包/解析失败/进层成功但层号未变）
			tryEnterNextLayer := func() (advanced bool, notPass bool, stop bool, err error) {
				nlResp := resyncCall(protocol.BuildEndlessEnterNextLayerPacket(),
					protocol.ActionIDEndlessEnterNextLayer)
				if nlResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return false, false, true, abort
					}
					slog.Info("无尽洞天进入下一层无回包，保留本层挑战",
						"role_id", session.RoleID(), "layer", layer)
					return false, false, false, nil
				}
				code, nErr := protocol.ParseEndlessResult(nlResp.Payload)
				if nErr != nil {
					slog.Warn("无尽洞天进入下一层回包解析失败", "role_id", session.RoleID(), "err", nErr)
					return false, false, true, nil
				}
				if code == protocol.EndlessNotPass {
					slog.Info("无尽洞天本层尚未通关", "role_id", session.RoleID(),
						"layer", layer, "result", code,
						"result_text", protocol.EndlessResultText(code))
					return false, true, false, nil
				}
				if code != protocol.EndlessSuccess {
					slog.Info("无尽洞天进入下一层未成功", "role_id", session.RoleID(),
						"layer", layer, "result", code,
						"result_text", protocol.EndlessResultText(code))
					return false, false, true, nil
				}
				slog.Info("无尽洞天进入下一层成功，重新读取面板",
					"role_id", session.RoleID(), "layer", layer)
				// 对齐官方客户端：enter_next_layer 回调后先查
				// get_activity_state(797/20)，再拉面板。
				_ = resyncCall(protocol.BuildEndlessActivityStatePacket(),
					protocol.ActionIDEndlessActivityState)
				var np *protocol.EndlessPanel
				if resumed := resyncCall(protocol.BuildEndlessPanelPacket(),
					protocol.ActionIDEndlessPanel); resumed != nil {
					if parsed, npErr := protocol.ParseEndlessPanel(resumed.Payload); npErr == nil &&
						parsed.Result == protocol.EndlessSuccess && parsed.Layer() > 0 {
						np = parsed
					}
				}
				oldLayer := layer
				switch {
				case np == nil:
					slog.Info("无尽洞天进入下一层后拉面板失败", "role_id", session.RoleID())
					return false, false, true, nil
				case np.Layer() != oldLayer:
					slog.Info("无尽洞天层数推进", "role_id", session.RoleID(),
						"from", oldLayer, "to", np.Layer())
					layer = np.Layer()
					endlessLayerFailures.Delete(endlessLayerFailKey(session, oldLayer))
					return true, false, false, nil
				default:
					// 797/30 返回成功但层号不变：服务端认为本层已通关但
					// 下一层尚未开放，或面板更新滞后。记录后结束本轮。
					slog.Info("无尽洞天进入下一层成功但层号未推进，本层仍需通关",
						"role_id", session.RoleID(), "layer", layer)
					return false, false, true, nil
				}
			}

			infoRetried := false
			for challenges < maxEndlessChallenges && advances < maxEndlessChallenges && ctx.Err() == nil {
				if stop, err := ensureFreshForChallenge(); stop {
					return err
				}
				// 禁选列表仅为客户端展示所需，实测该请求在多数状态下会被
				// 服务端静默丢弃；直接跳过该请求，避免污染后续挑战链路。
				// 797/22 怪物队伍是 797/23 的前置上下文：2026-11-28 13:55 与
				// 2026-11-29 15:30 两次实测，797/22 无回包后紧接着的 797/23
				// 也必定被静默丢弃。因此 797/22 丢包时重建会话、重拉面板并重试
				// 本层一次，而不是盲目挑战后吃 1 小时熔断。
				if infoResp := resyncCall(protocol.BuildEndlessMonsterTeamInfoPacket(layer),
					protocol.ActionIDEndlessMonsterTeamInfo); infoResp != nil {
					infoRetried = false
					if code, iErr := protocol.ParseEndlessResult(infoResp.Payload); iErr != nil {
						slog.Warn("无尽洞天怪物队伍解析失败", "role_id", session.RoleID(), "err", iErr)
					} else if code == protocol.EndlessFailed {
						// 本层没有可挑战怪物：客户端此时只会显示传送门，
						// 由玩家走入传送门触发 797/30。例程直接尝试进入
						// 下一层；若服务端返回 NOT_PASS 则本层确实尚未通关。
						slog.Info("无尽洞天当前层无怪物可挑战，尝试进入下一层",
							"role_id", session.RoleID(), "layer", layer,
							"result", code, "result_text", protocol.EndlessResultText(code))
						advanced, notPass, _, aErr := tryEnterNextLayer()
						if aErr != nil {
							return aErr
						}
						if advanced {
							advances++
							continue
						}
						if notPass {
							if fErr := noteEndlessLayerFailure(session, layer); fErr != nil {
								return fErr
							}
						}
						return nil
					} else if code != protocol.EndlessSuccess {
						slog.Info("无尽洞天当前层不可挑战，结束本轮", "role_id", session.RoleID(),
							"layer", layer, "result", code, "result_text", protocol.EndlessResultText(code))
						return nil
					}
				} else {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					if infoRetried {
						slog.Info("无尽洞天重建后怪物队伍仍无回包，稍后再试",
							"role_id", session.RoleID(), "layer", layer)
						return scheduler.NewCooldown(10*time.Minute, "无尽洞天怪物队伍无回包")
					}
					infoRetried = true
					slog.Info("无尽洞天怪物队伍无回包，重建会话后重试本层",
						"role_id", session.RoleID(), "layer", layer, "challenges", challenges)
					if err := session.EnsureFreshConnection(ctx, 0); err != nil {
						return err
					}
					refreshed := resyncCall(protocol.BuildEndlessPanelPacket(),
						protocol.ActionIDEndlessPanel)
					if refreshed == nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						return scheduler.NewCooldown(10*time.Minute, "无尽洞天重建后拉面板失败")
					}
					nextPanel, nErr := protocol.ParseEndlessPanel(refreshed.Payload)
					if nErr != nil || nextPanel.Result != protocol.EndlessSuccess || nextPanel.Layer() <= 0 {
						slog.Info("无尽洞天重建后不可挑战，结束本轮", "role_id", session.RoleID(),
							"layer", layer, "err", nErr)
						return nil
					}
					if nextPanel.Layer() != layer {
						slog.Info("无尽洞天重建后层数变化", "role_id", session.RoleID(),
							"from", layer, "to", nextPanel.Layer())
						layer = nextPanel.Layer()
					}
					continue
				}

				// 797/22 的等待可能把会话推出健康窗口，挑战发送前必须再复核一次。
				if stop, err := ensureFreshForChallenge(); stop {
					return err
				}
				fightResp := resyncCall(protocol.BuildEndlessChallengePacket(layer),
					protocol.ActionIDEndlessChallenge, fightTimeout)
				if fightResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					// 服务端在当日次数/状态耗尽后会静默丢弃挑战请求：连续 3 次无回包
					// 即挂起到次日重置，避免整晚每小时空等。
					return scheduler.HandleSilentDropCtx(ctx, session, "endless_expedition", 3,
						time.Hour, "无尽洞天挑战无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "endless_expedition")
				code, fErr := protocol.ParseEndlessResult(fightResp.Payload)
				if fErr != nil {
					return scheduler.NewCooldown(10*time.Minute, "无尽洞天挑战回包解析失败")
				}
				if code != protocol.EndlessSuccess {
					head := fightResp.Payload
					if len(head) > 32 {
						head = head[:32]
					}
					slog.Info("无尽洞天挑战结束", "role_id", session.RoleID(),
						"layer", layer, "challenges", challenges,
						"result", code, "result_text", protocol.EndlessResultText(code),
						"payload_len", len(fightResp.Payload), "payload_head", hex.EncodeToString(head))
					if code == protocol.EndlessWarCD {
						// 挑战必须发生在新建会话上（797/22/23 在 45~90 秒会话上
						// 会被静默丢弃），而每次重连都会换票并重建跨服辅助连接。
						// 45 秒一轮会造成每小时数十次登录；改为 5 分钟一轮，
						// 在保持推进的同时显著降低登录/保活抖动。
						return scheduler.NewCooldown(5*time.Minute, "无尽洞天战斗冷却")
					}
					return nil
				}
				challenges++
				// 797/23 的 result==0 只表示战斗被受理，真正的胜负在回包的
				// [Byte battle_type, Int win] 中。记录 win 以区分「胜利推进」
				// 与「战斗失败但结果码为 0」。
				summary := protocol.ParseEndlessChallengeSummary(fightResp.Payload)
				head := fightResp.Payload
				if len(head) > 16 {
					head = head[:16]
				}
				slog.Info("无尽洞天挑战成功", "role_id", session.RoleID(),
					"layer", layer, "challenges", challenges,
					"battle_type", summary.BattleType, "win", summary.Win,
					"payload_len", len(fightResp.Payload),
					"payload_head", hex.EncodeToString(head))

				// 重新拉面板，服务端推进层数后继续。
				refresh := resyncCall(protocol.BuildEndlessPanelPacket(),
					protocol.ActionIDEndlessPanel)
				if refresh == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					return nil
				}
				next, rErr := protocol.ParseEndlessPanel(refresh.Payload)
				if rErr != nil || next.Result != protocol.EndlessSuccess || next.Layer() <= 0 {
					return nil
				}
				if next.Layer() == layer {
					slog.Info("无尽洞天本层继续挑战", "role_id", session.RoleID(),
						"layer", layer, "challenges", challenges)
					// 客户端在本层通关（面板 pass_flag）后通过传送门发送
					// 797/30 进入下一层，之后层号才会变化。旧实现误发
					// 797/24（排行榜）并因首字节 0 误判成功，层号因此长期
					// 停在原层。每轮最多尝试一次；未通关时服务端返回
					// NOT_PASS(8)，计入本层连续未通关熔断。
					if !triedNextLayer {
						triedNextLayer = true
						advanced, notPass, stop, aErr := tryEnterNextLayer()
						if aErr != nil {
							return aErr
						}
						if notPass {
							if fErr := noteEndlessLayerFailure(session, layer); fErr != nil {
								return fErr
							}
						}
						if stop {
							return nil
						}
						if advanced {
							advances++
						}
					}
					continue
				}
				slog.Info("无尽洞天进入下一层", "role_id", session.RoleID(),
					"from", layer, "to", next.Layer())
				endlessLayerFailures.Delete(endlessLayerFailKey(session, layer))
				layer = next.Layer()
			}
			slog.Info("无尽洞天本轮完成", "role_id", session.RoleID(), "challenges", challenges)
			return nil
		},
		scheduler.WithReturnToTown(),
	)
}
