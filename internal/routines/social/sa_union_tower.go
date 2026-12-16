// 本文件实现圣盟幻魔塔每周挑战例程 (Mod_SaUnionTower_Base, Module 443，每周 10 次)。
//
// 官方流程 (Main.swf::SaUnionTowerDonateView / SaUnionTowerView / SaUnionTowerData 实机对齐)：
//
//	全部动作走圣域跨服会话 (SOCKETSAINTAREA = 2, OpenSaintAreaSession)：
//	  1. 443/0 get_info                    检查幻魔塔是否已修建完成 (level > 0)；
//	  2. 443/1 get_fight_panel_info        检查圣盟等级、当前层数、本周已用/上限次数，并判定是否已通关 50 层进入神秘层；
//	  3. 若已通关全部 50 层 (level > 50 或 level==50 && kill>=15000)，查询 443/6 get_secret_fight_panel_info，
//	     并调用 443/8 fight_secret 挑战神秘层；否则调用 443/3 fight 挑战普通层（若中途返回 COMPLETE_ALL=10，自动切换神秘层）；
//	  4. 严格零元宝：仅消耗本周免费/现有次数（单轮最多 10 次），永不调用 443/4 buy_fight_count。
package social

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	saUnionTowerSaintTimeout = 150 * time.Second
	saUnionTowerPanelTimeout = 8 * time.Second
	saUnionTowerFightTimeout = 20 * time.Second
)

// 包级延迟配置与会话工厂（供单测注入与加速）。
var (
	saUnionTowerFightInterval = 600 * time.Millisecond
	saUnionTowerCDRetryDelay  = 3 * time.Second
	openSaUnionTowerSaint     = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s.OpenSaintAreaSession(ctx)
	}
)

// NewSaUnionTowerRoutine 构造圣盟幻魔塔每周 10 次挑战例程 (Module 443)。
func NewSaUnionTowerRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"sa_union_tower",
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

			// 1. 圣域功能开放门控 (FunctionIDSaintArea = 165)
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDSaintArea)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("圣域功能开放状态查询失败，稍后重试圣盟幻魔塔", "role_id", session.RoleID(), "err", fErr)
				return scheduler.NewCooldown(10*time.Minute, "圣域功能开放状态查询失败")
			}
			if !open {
				slog.Info("圣域功能未开放，跳过圣盟幻魔塔",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDSaintArea)
				return scheduler.ErrConditionNotMet
			}

			// 2. 建立圣域跨服会话 (socket = 2)
			saCtx, saCancel := context.WithTimeout(ctx, saUnionTowerSaintTimeout)
			defer saCancel()
			sa, saErr := openSaUnionTowerSaint(saCtx, session)
			if saErr != nil {
				if errors.Is(saErr, client.ErrSaintAreaCredentialMissing) {
					slog.Info("当前角色/区服圣域凭据为空，跳过圣盟幻魔塔", "role_id", session.RoleID())
					return scheduler.ErrConditionNotMet
				}
				if abortErr, ok := kit.IsAbortErr(saErr); ok {
					return abortErr
				}
				slog.Warn("建立圣盟幻魔塔圣域会话失败，稍后重试", "role_id", session.RoleID(), "err", saErr)
				return scheduler.NewCooldown(30*time.Minute, "圣盟幻魔塔圣域会话建立失败")
			}
			if sa == nil {
				return scheduler.NewCooldown(30*time.Minute, "圣盟幻魔塔圣域会话为空")
			}
			if sa != session {
				defer sa.Close()
			}

			caller := kit.NewCaller(saCtx, sa, saUnionTowerPanelTimeout)

			// 3. 查询 443/0 get_info：确认幻魔塔已修建完成 (level > 0)
			infoResp, err := caller.Call(protocol.BuildSaUnionTowerInfoPacket(), protocol.ActionIDSaUnionTowerInfo, saUnionTowerPanelTimeout)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("圣盟幻魔塔建造信息无回包，延后重试", "role_id", session.RoleID(), "err", err)
				return scheduler.HandleSilentDropCtx(ctx, session, "sa_union_tower", 3,
					30*time.Minute, "圣盟幻魔塔建造信息无回包")
			}
			scheduler.ResetSilentDropsCtx(ctx, session, "sa_union_tower")
			towerInfo, pErr := protocol.ParseSaUnionTowerInfo(infoResp.Payload)
			if pErr != nil {
				slog.Warn("解析圣盟幻魔塔建造信息失败", "role_id", session.RoleID(), "err", pErr)
				return scheduler.NewCooldown(30*time.Minute, "解析圣盟幻魔塔建造信息失败")
			}
			if !towerInfo.IsBuilt() {
				slog.Info("圣盟幻魔塔尚未修建完成，跳过本轮挑战",
					"role_id", session.RoleID(),
					"level", towerInfo.Level,
					"has_contribute", towerInfo.HasContributeCount,
					"need_contribute", towerInfo.BuildNeedContribute)
				return scheduler.NewCooldown(2*time.Hour, "圣盟幻魔塔尚未修建完成")
			}

			// 4. 查询 443/1 get_fight_panel_info：判定圣盟状态、普通/神秘层模式与剩余次数
			panelResp, err := caller.Call(protocol.BuildSaUnionTowerFightPanelPacket(), protocol.ActionIDSaUnionTowerFightPanel, saUnionTowerPanelTimeout)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("圣盟幻魔塔挑战面板无回包，延后重试", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "圣盟幻魔塔挑战面板无回包")
			}
			fightPanel, pErr := protocol.ParseSaUnionTowerFightPanel(panelResp.Payload)
			if pErr != nil {
				slog.Warn("解析圣盟幻魔塔挑战面板失败", "role_id", session.RoleID(), "err", pErr)
				return scheduler.NewCooldown(30*time.Minute, "解析圣盟幻魔塔挑战面板失败")
			}
			if fightPanel.SaUnionLevel <= 0 {
				slog.Info("角色未加入圣盟或圣盟等级为 0，跳过圣盟幻魔塔", "role_id", session.RoleID())
				return scheduler.ErrConditionNotMet
			}

			isSecret := fightPanel.IsTowerComplete()
			remaining := fightPanel.RemainingCount()
			hasFight := fightPanel.HasFightCount
			maxFight := fightPanel.MaxFightCount

			if isSecret {
				secResp, sErr := caller.Call(protocol.BuildSaUnionTowerSecretPanelPacket(), protocol.ActionIDSaUnionTowerSecretPanel, saUnionTowerPanelTimeout)
				if sErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("圣盟幻魔塔神秘层面板无回包，延后重试", "role_id", session.RoleID(), "err", sErr)
					return scheduler.NewCooldown(30*time.Minute, "圣盟幻魔塔神秘层面板无回包")
				}
				secPanel, spErr := protocol.ParseSaUnionTowerSecretPanel(secResp.Payload)
				if spErr != nil {
					slog.Warn("解析圣盟幻魔塔神秘层面板失败", "role_id", session.RoleID(), "err", spErr)
					return scheduler.NewCooldown(30*time.Minute, "解析圣盟幻魔塔神秘层面板失败")
				}
				remaining = secPanel.RemainingCount()
				hasFight = secPanel.HasFightCount
				maxFight = secPanel.MaxFightCount
				slog.Info("圣盟幻魔塔神秘层面板状态",
					"role_id", session.RoleID(),
					"sa_union_level", secPanel.SaUnionLevel,
					"has_fight", hasFight,
					"max_fight", maxFight,
					"remaining", remaining,
					"union_kills", secPanel.KillMonsterCount,
					"player_kills", secPanel.PlayerKillMonsterCount)
			} else {
				slog.Info("圣盟幻魔塔普通层面板状态",
					"role_id", session.RoleID(),
					"sa_union_level", fightPanel.SaUnionLevel,
					"level", fightPanel.Level,
					"has_fight", hasFight,
					"max_fight", maxFight,
					"remaining", remaining,
					"union_kills", fightPanel.KillMonsterCount,
					"player_kills", fightPanel.PlayerKillMonsterCount)
			}

			if remaining <= 0 {
				slog.Info("圣盟幻魔塔本周挑战次数已用完，跳过",
					"role_id", session.RoleID(),
					"has_fight", hasFight,
					"max_fight", maxFight,
					"is_secret", isSecret)
				return scheduler.ErrAttemptsExhausted
			}

			// 5. 连续执行免费挑战（单轮最多 10 次，绝不元宝买次数）
			targetRuns := int(remaining)
			if targetRuns > protocol.SaUnionTowerWeeklyMaxFights {
				targetRuns = protocol.SaUnionTowerWeeklyMaxFights
			}

			fought := 0
			totalKills := int32(0)
			switchedToSecret := false
			cdRetried := false

			for fought < targetRuns {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				var reqPkt *protocol.Packet
				var respAct uint32
				if isSecret {
					reqPkt = protocol.BuildSaUnionTowerFightSecretPacket()
					respAct = protocol.ActionIDSaUnionTowerFightSecret
				} else {
					reqPkt = protocol.BuildSaUnionTowerFightPacket()
					respAct = protocol.ActionIDSaUnionTowerFight
				}

				fightResp, fCallErr := caller.Call(reqPkt, respAct, saUnionTowerFightTimeout)
				if fCallErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("圣盟幻魔塔挑战无回包，结束本轮",
						"role_id", session.RoleID(),
						"is_secret", isSecret,
						"fought", fought,
						"err", fCallErr)
					return scheduler.NewCooldown(30*time.Minute, "圣盟幻魔塔挑战无回包")
				}

				res, rErr := protocol.ParseSaUnionTowerFightResult(fightResp.Payload)
				if rErr != nil {
					slog.Warn("解析圣盟幻魔塔挑战回包失败", "role_id", session.RoleID(), "err", rErr)
					return scheduler.NewCooldown(30*time.Minute, "解析圣盟幻魔塔挑战回包失败")
				}

				switch res.Result {
				case protocol.SaUnionTowerResultSuccess:
					fought++
					totalKills += res.KillMonsterNum
					remaining--
					cdRetried = false
					slog.Info("圣盟幻魔塔挑战成功",
						"role_id", session.RoleID(),
						"is_secret", isSecret,
						"level", fightPanel.Level,
						"fought", fought,
						"target", targetRuns,
						"kill_monster_num", res.KillMonsterNum,
						"remaining_est", remaining)
					if fought < targetRuns && saUnionTowerFightInterval > 0 {
						if !kit.Sleep(ctx, saUnionTowerFightInterval) {
							return ctx.Err()
						}
					}
				case protocol.SaUnionTowerResultCompleteAll:
					if !isSecret && !switchedToSecret {
						switchedToSecret = true
						isSecret = true
						slog.Info("圣盟幻魔塔普通层已全部通关，切换神秘层继续挑战", "role_id", session.RoleID())
						_, _ = caller.Call(protocol.BuildSaUnionTowerSecretPanelPacket(), protocol.ActionIDSaUnionTowerSecretPanel, saUnionTowerPanelTimeout)
						continue
					}
					slog.Info("圣盟幻魔塔已通关全部关卡", "role_id", session.RoleID(), "fought", fought)
					return scheduler.ErrAttemptsExhausted
				case protocol.SaUnionTowerResultNoEnoughTime:
					slog.Info("圣盟幻魔塔本周挑战次数已耗尽",
						"role_id", session.RoleID(),
						"fought", fought,
						"total_kills", totalKills)
					return scheduler.ErrAttemptsExhausted
				case protocol.SaUnionTowerResultCDTime:
					if !cdRetried && saUnionTowerCDRetryDelay > 0 {
						cdRetried = true
						slog.Info("圣盟幻魔塔挑战冷却中，短暂等待后重试一次",
							"role_id", session.RoleID(),
							"wait", saUnionTowerCDRetryDelay,
							"fought", fought)
						if !kit.Sleep(ctx, saUnionTowerCDRetryDelay) {
							return ctx.Err()
						}
						continue
					}
					slog.Info("圣盟幻魔塔挑战仍在冷却中，延后继续剩余次数",
						"role_id", session.RoleID(),
						"fought", fought,
						"remaining_est", remaining)
					return scheduler.NewCooldown(2*time.Minute, "圣盟幻魔塔挑战冷却中")
				case protocol.SaUnionTowerResultJoinToday:
					slog.Info("今日刚加入圣盟，明日再挑战圣盟幻魔塔", "role_id", session.RoleID())
					return scheduler.ErrAttemptsExhausted
				case protocol.SaUnionTowerResultFunctionNoOpen:
					slog.Info("圣盟幻魔塔功能未开放，跳过", "role_id", session.RoleID())
					return scheduler.ErrConditionNotMet
				default:
					slog.Info("圣盟幻魔塔挑战返回非成功结果码，终止本轮",
						"role_id", session.RoleID(),
						"fought", fought,
						"result", res.Result,
						"result_text", protocol.SaUnionTowerResultText(res.Result))
					return scheduler.NewCooldown(30*time.Minute, "圣盟幻魔塔挑战返回异常结果码")
				}
			}

			// 6. 挑战完毕后复查面板确认真实剩余次数
			finalRemaining := remaining
			if isSecret {
				if secResp, sErr := caller.Call(protocol.BuildSaUnionTowerSecretPanelPacket(), protocol.ActionIDSaUnionTowerSecretPanel, saUnionTowerPanelTimeout); sErr == nil {
					if secPanel, spErr := protocol.ParseSaUnionTowerSecretPanel(secResp.Payload); spErr == nil {
						finalRemaining = secPanel.RemainingCount()
					}
				}
			} else {
				if pResp, pCallErr := caller.Call(protocol.BuildSaUnionTowerFightPanelPacket(), protocol.ActionIDSaUnionTowerFightPanel, saUnionTowerPanelTimeout); pCallErr == nil {
					if fp, fpErr := protocol.ParseSaUnionTowerFightPanel(pResp.Payload); fpErr == nil {
						finalRemaining = fp.RemainingCount()
					}
				}
			}

			slog.Info("圣盟幻魔塔本轮挑战完成",
				"role_id", session.RoleID(),
				"is_secret", isSecret,
				"fought", fought,
				"total_kills", totalKills,
				"final_remaining", finalRemaining)

			if finalRemaining <= 0 {
				return scheduler.ErrAttemptsExhausted
			}
			return nil
		},
	)
}
