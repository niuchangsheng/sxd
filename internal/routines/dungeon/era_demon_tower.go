// Package dungeon 提供副本推图、主线任务循环、精英扫荡、六道轮回、伏魔塔、纪元锁妖塔等关卡挑战自动化。
//
// 本文件实现纪元锁妖塔 (Mod_EraRepressDemonTower_Base, Module 886 / 0x0376) 自动首通爬塔挑战。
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
	// eraDemonTowerMaxChallengesPerRun 单轮最多连续推进层数（单阶 20 层，留余量防止死循环）。
	eraDemonTowerMaxChallengesPerRun = 25
	// eraDemonTowerMaxLossRetries 同一层连续战败后的最大重试次数（总计最多 3 次）。
	eraDemonTowerMaxLossRetries = 2
	// eraDemonTowerCallTimeout 查询类请求单次超时。
	eraDemonTowerCallTimeout = 8 * time.Second
	// eraDemonTowerChallengeTimeout 886/1 挑战单次超时（实测战报可达 150KB、耗时 ~3s）。
	eraDemonTowerChallengeTimeout = 15 * time.Second
	// eraDemonTowerPowerCooldown 战力不足/未开赛/未开放冷却时长。
	eraDemonTowerPowerCooldown = 6 * time.Hour
	// eraDemonTowerSettlingCooldown 赛季结算中冷却时长。
	eraDemonTowerSettlingCooldown = time.Hour
)

// eraDemonTowerRetryGap 战败重试间隔（测试可覆盖）。
var eraDemonTowerRetryGap = time.Second

// eraDemonTowerStepStartCandidates 当 layer_list 为空且默认起点层无效时的探测候选。
var eraDemonTowerStepStartCandidates = []int32{1, 16, 21, 31, 41, 61, 81, 101}

// NewEraDemonTowerRoutine 构造纪元锁妖塔自动挑战任务 (Mod_EraRepressDemonTower_Base, Module 886)。
//
// 实机协议特征 (2026-12-15, qq s0):
//   - 886/8 get_base_info         -> [Byte inSeason]
//   - 886/0 panel_info            -> 当前段位 NowStep、已通关 LayerList (如 Step 2 为 21..40)、NextLayerLeftTime 等
//   - 886/6 get_monster_team_info -> 当 LayerList 为空时只读确认当前段位首层编号
//   - 886/1 challenge(layerID)    -> 推进未通关新层 (max(LayerList)+1) 不消耗挑战券且首通奖励 +2 挑战券与纪元神魂礼包
//
// 本实现只推进未通关新层，不消耗挑战券重复刷已通层，也绝不调用 886/2 元宝购票。
func NewEraDemonTowerRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"era_demon_tower",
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
			slog.Info("正在执行副本任务: 纪元锁妖塔自动挑战", "role_id", session.RoleID())

			caller := kit.NewCaller(ctx, session, eraDemonTowerCallTimeout)

			// 1. 查询赛季开放状态 (886/8 get_base_info)。
			baseResp, baseErr := caller.Call(protocol.BuildEraDemonTowerBaseInfoPacket(), protocol.ActionIDEraDemonTowerBaseInfo)
			if baseErr != nil || baseResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("纪元锁妖塔赛季状态无回包，按连续丢包退避", "role_id", session.RoleID(), "err", baseErr)
				return scheduler.HandleSilentDropCtx(ctx, session, "era_demon_tower", 3,
					30*time.Minute, "纪元锁妖塔赛季状态无回包")
			}
			scheduler.ResetSilentDropsCtx(ctx, session, "era_demon_tower")
			inSeason, parseErr := protocol.ParseEraDemonTowerBaseInfoResult(baseResp.Payload)
			if parseErr != nil {
				slog.Warn("纪元锁妖塔赛季状态解析失败，跳过", "role_id", session.RoleID(), "err", parseErr)
				return nil
			}
			if !inSeason {
				slog.Info("纪元锁妖塔当前不在赛季时间，6 小时后再检查", "role_id", session.RoleID())
				return scheduler.NewCooldown(eraDemonTowerPowerCooldown, "纪元锁妖塔未开赛")
			}

			// 2. 循环查询面板并推进未通关新层。
			challenged := 0
			losses := 0
			var lastSucceededLayer int32

			for round := 0; round < eraDemonTowerMaxChallengesPerRun; round++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}

				panelResp, pErr := caller.Call(protocol.BuildEraDemonTowerPanelPacket(), protocol.ActionIDEraDemonTowerPanel)
				if pErr != nil || panelResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("纪元锁妖塔面板无回包，按连续丢包退避", "role_id", session.RoleID(), "err", pErr)
					return scheduler.HandleSilentDropCtx(ctx, session, "era_demon_tower", 3,
						30*time.Minute, "纪元锁妖塔面板无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "era_demon_tower")

				panel, err := protocol.ParseEraDemonTowerPanelResult(panelResp.Payload)
				if err != nil {
					slog.Warn("纪元锁妖塔面板解析失败，结束本轮", "role_id", session.RoleID(), "err", err)
					return nil
				}

				switch panel.Result {
				case protocol.EraDemonTowerResultSuccess:
					// 继续执行
				case protocol.EraDemonTowerResultFunctionNoOpen:
					slog.Info("纪元锁妖塔功能未开放，6 小时后再试", "role_id", session.RoleID())
					return scheduler.NewCooldown(eraDemonTowerPowerCooldown, "纪元锁妖塔功能未开放")
				case protocol.EraDemonTowerResultIsSettling:
					slog.Info("纪元锁妖塔赛季结算中，1 小时后再试", "role_id", session.RoleID())
					return scheduler.NewCooldown(eraDemonTowerSettlingCooldown, "纪元锁妖塔赛季结算中")
				default:
					slog.Info("纪元锁妖塔面板返回失败结果码，结束本轮",
						"role_id", session.RoleID(), "result", panel.Result,
						"result_text", protocol.EraDemonTowerResultText(panel.Result))
					return nil
				}

				if round == 0 {
					slog.Info("纪元锁妖塔主面板", "role_id", session.RoleID(),
						"season", panel.Season, "now_step", panel.NowStep,
						"finish_layer", panel.NowFinishLayer, "total_round", panel.NowTotalRound,
						"rank", panel.Rank, "tickets", panel.NowTicketNum,
						"next_layer_left_time", panel.NextLayerLeftTime, "layers", len(panel.LayerList))
				}

				target := panel.NextUnclearedLayerID()
				if len(panel.LayerList) == 0 {
					resolved, ok, rErr := resolveEraDemonTowerStartLayer(ctx, session, caller, panel, target)
					if rErr != nil {
						return rErr
					}
					if !ok {
						return eraDemonTowerCeilingResult(session, panel, target, challenged)
					}
					target = resolved
				}

				// 防止服务端未刷新通关记录导致在同一已胜层无限循环。
				if lastSucceededLayer > 0 && target == lastSucceededLayer {
					slog.Info("纪元锁妖塔目标层未推进，停止本轮避免重复消耗",
						"role_id", session.RoleID(), "layer", target, "challenged", challenged)
					return nil
				}

				chResp, cErr := kit.Call(ctx, session,
					protocol.BuildEraDemonTowerChallengePacket(target),
					protocol.ActionIDEraDemonTowerChallenge,
					eraDemonTowerChallengeTimeout)
				if cErr != nil || chResp == nil {
					if abort, ok := kit.IsAbortErr(cErr); ok {
						return abort
					}
					slog.Info("纪元锁妖塔挑战无回包，按连续丢包退避",
						"role_id", session.RoleID(), "layer", target, "err", cErr)
					return scheduler.HandleSilentDropCtx(ctx, session, "era_demon_tower", 3,
						30*time.Minute, "纪元锁妖塔挑战无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "era_demon_tower")

				chRes, pErr := protocol.ParseEraDemonTowerChallengeResult(chResp.Payload)
				if pErr != nil {
					slog.Warn("纪元锁妖塔挑战回包解析失败，结束本轮",
						"role_id", session.RoleID(), "layer", target, "err", pErr)
					return nil
				}

				handleLoss := func(reason string) (bool, error) {
					losses++
					if losses > eraDemonTowerMaxLossRetries {
						slog.Info("纪元锁妖塔连续挑战失败（战力不足），6 小时后再试",
							"role_id", session.RoleID(), "layer", target,
							"reason", reason, "retries", losses, "challenged", challenged)
						return false, scheduler.NewCooldown(eraDemonTowerPowerCooldown, "纪元锁妖塔当前层战力不足")
					}
					slog.Info("纪元锁妖塔本层挑战失败，重试同一层",
						"role_id", session.RoleID(), "layer", target,
						"reason", reason, "retry", losses, "max_retries", eraDemonTowerMaxLossRetries,
						"challenged", challenged)
					if !kit.Sleep(ctx, eraDemonTowerRetryGap) {
						return false, ctx.Err()
					}
					return true, nil
				}

				switch chRes.Result {
				case protocol.EraDemonTowerResultSuccess:
					if !chRes.Won() {
						cont, lErr := handleLoss("战报败北")
						if !cont {
							return lErr
						}
						continue
					}
					challenged++
					losses = 0
					lastSucceededLayer = target
					slog.Info("纪元锁妖塔挑战胜利", "role_id", session.RoleID(),
						"layer", target, "winner_id", chRes.WinnerID,
						"now_step", panel.NowStep, "finish_layer_before", panel.NowFinishLayer,
						"tickets_before", panel.NowTicketNum, "challenged", challenged)
					if jitter != nil {
						_ = jitter.Wait(ctx)
					}
				case protocol.EraDemonTowerResultFailed:
					// 实机确认 (s0-niuchangsheng): 当日开放层打满后挑战未解锁新层时，
					// 服务端返回 FAILED(1) 而非 LAYER_ERROR(5)；真实战败返回 SUCCESS(0)+战报。
					if eraDemonTowerIsLayerLocked(ctx, caller, panel, target) {
						return eraDemonTowerCeilingResult(session, panel, target, challenged)
					}
					cont, lErr := handleLoss("结果码失败")
					if !cont {
						return lErr
					}
					continue
				case protocol.EraDemonTowerResultFunctionNoOpen:
					slog.Info("纪元锁妖塔功能未开放，6 小时后再试", "role_id", session.RoleID(), "layer", target)
					return scheduler.NewCooldown(eraDemonTowerPowerCooldown, "纪元锁妖塔功能未开放")
				case protocol.EraDemonTowerResultIsSettling:
					slog.Info("纪元锁妖塔赛季结算中，1 小时后再试", "role_id", session.RoleID(), "layer", target)
					return scheduler.NewCooldown(eraDemonTowerSettlingCooldown, "纪元锁妖塔赛季结算中")
				case protocol.EraDemonTowerResultNotEnoughTicket:
					slog.Info("纪元锁妖塔挑战券不足，熔断至次日",
						"role_id", session.RoleID(), "layer", target, "challenged", challenged)
					return scheduler.ErrAttemptsExhausted
				case protocol.EraDemonTowerResultLayerError:
					return eraDemonTowerCeilingResult(session, panel, target, challenged)
				case protocol.EraDemonTowerResultItemPackFull:
					slog.Info("纪元锁妖塔背包已满，暂停挑战",
						"role_id", session.RoleID(), "layer", target, "challenged", challenged)
					return scheduler.ErrBagFull
				case protocol.EraDemonTowerResultRaceStepError:
					slog.Info("纪元锁妖塔赛季阶段限制，6 小时后再试",
						"role_id", session.RoleID(), "layer", target,
						"now_step", panel.NowStep, "finish_layer", panel.NowFinishLayer,
						"challenged", challenged)
					return scheduler.NewCooldown(eraDemonTowerPowerCooldown, "纪元锁妖塔赛季阶段限制")
				case protocol.EraDemonTowerResultNotEnoughIngot, protocol.EraDemonTowerResultBuyNumError:
					// 本实现从不购买挑战券；出现元宝/购票错误说明服务端状态异常。
					slog.Warn("纪元锁妖塔返回元宝/购票类错误，熔断跳过",
						"role_id", session.RoleID(), "layer", target,
						"result", chRes.Result, "result_text", protocol.EraDemonTowerResultText(chRes.Result))
					return scheduler.ErrConditionNotMet
				default:
					slog.Info("纪元锁妖塔挑战返回未知结果码，结束本轮",
						"role_id", session.RoleID(), "layer", target,
						"result", chRes.Result, "result_text", protocol.EraDemonTowerResultText(chRes.Result),
						"challenged", challenged)
					return nil
				}
			}

			slog.Info("纪元锁妖塔单轮挑战达到上限，等待下次调度",
				"role_id", session.RoleID(), "challenged", challenged)
			return nil
		},
	)
}

// resolveEraDemonTowerStartLayer 当面板 LayerList 为空时，通过只读 886/6 确认本阶首个有效层号。
func resolveEraDemonTowerStartLayer(
	ctx context.Context,
	session *client.RoleSession,
	caller *kit.Caller,
	panel *protocol.EraDemonTowerPanel,
	primary int32,
) (int32, bool, error) {
	probe := func(layerID int32) (uint8, error) {
		resp, err := caller.Call(
			protocol.BuildEraDemonTowerMonsterTeamPacket(layerID),
			protocol.ActionIDEraDemonTowerMonsterTeam,
		)
		if err != nil || resp == nil {
			if abort := caller.AbortErr(); abort != nil {
				return 0, abort
			}
			return 0, err
		}
		res, _, pErr := protocol.ParseEraDemonTowerMonsterTeamResult(resp.Payload)
		return res, pErr
	}

	res, err := probe(primary)
	if err != nil {
		if abort, ok := kit.IsAbortErr(err); ok {
			return 0, false, abort
		}
		// 886/6 探测异常时直接回退使用默认起点层发起挑战。
		return primary, true, nil
	}
	if res == protocol.EraDemonTowerResultSuccess {
		return primary, true, nil
	}
	if res != protocol.EraDemonTowerResultLayerError {
		return primary, true, nil
	}

	for _, cand := range eraDemonTowerStepStartCandidates {
		if ctx.Err() != nil {
			return 0, false, ctx.Err()
		}
		if cand == primary {
			continue
		}
		cRes, cErr := probe(cand)
		if cErr != nil {
			if abort, ok := kit.IsAbortErr(cErr); ok {
				return 0, false, abort
			}
			continue
		}
		if cRes == protocol.EraDemonTowerResultSuccess {
			slog.Info("纪元锁妖塔定位本阶起始层", "role_id", session.RoleID(),
				"now_step", panel.NowStep, "start_layer", cand)
			return cand, true, nil
		}
	}
	return 0, false, nil
}

// eraDemonTowerCeilingResult 在碰到 LAYER_ERROR(5) 时按新层解锁倒计时决定等待时长或当日熔断。
func eraDemonTowerCeilingResult(session *client.RoleSession, panel *protocol.EraDemonTowerPanel, target int32, challenged int) error {
	if panel != nil && panel.NextLayerLeftTime > 0 {
		wait := time.Duration(panel.NextLayerLeftTime)*time.Second + 15*time.Second
		slog.Info("纪元锁妖塔新层尚未解锁，等待解锁后重试",
			"role_id", session.RoleID(), "layer", target,
			"next_layer_left_time", panel.NextLayerLeftTime, "retry_in", wait, "challenged", challenged)
		return scheduler.NewCooldown(wait, "纪元锁妖塔等待新层解锁")
	}
	slog.Info("纪元锁妖塔当前阶层已全部通关，熔断至次日",
		"role_id", session.RoleID(), "layer", target,
		"now_step", panel.NowStep, "finish_layer", panel.NowFinishLayer,
		"total_round", panel.NowTotalRound, "rank", panel.Rank, "challenged", challenged)
	return scheduler.ErrAttemptsExhausted
}

// eraDemonTowerIsLayerLocked 在 886/1 返回 FAILED(1) 时判定目标层是否尚未解锁或已达顶层。
//
//  1. 面板存在 NextLayerLeftTime > 0 时直接按新层未解锁处理（等待倒计时归零后复查）；
//  2. 否则用只读 886/6 get_monster_team_info(target) 探测，返回 LAYER_ERROR/FAILED 亦视为顶层/未开放。
func eraDemonTowerIsLayerLocked(
	ctx context.Context,
	caller *kit.Caller,
	panel *protocol.EraDemonTowerPanel,
	target int32,
) bool {
	if panel != nil && panel.NextLayerLeftTime > 0 {
		return true
	}
	if ctx.Err() != nil {
		return false
	}
	resp, err := caller.Call(
		protocol.BuildEraDemonTowerMonsterTeamPacket(target),
		protocol.ActionIDEraDemonTowerMonsterTeam,
	)
	if err != nil || resp == nil {
		return false
	}
	res, _, pErr := protocol.ParseEraDemonTowerMonsterTeamResult(resp.Payload)
	if pErr != nil {
		return false
	}
	return res == protocol.EraDemonTowerResultLayerError || res == protocol.EraDemonTowerResultFailed
}
