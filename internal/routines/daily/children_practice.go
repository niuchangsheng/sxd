// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现孩子修行「炼体」日常任务 (Module 343 / Mod_ChildrenPracticeProperty_Base)：
//   - 功能门控：FunctionIDChildren (172)；
//   - 拉取孩子主面板 (312/0)，筛选归属当前角色 (player_id == myPlayerID) 且处于青年期 (growth_step == 2) 的孩子；
//     注意：配偶的孩子在官方客户端隐藏修行按钮，向其发送 343/0 会被服务端静默丢弃，必须提前过滤；
//   - 查询孩子修行属性 (343/0)，读取今日剩余炼体次数 (refining_the_body_times) 与培养金 (growth_gold)；
//   - 仅调用炼体 (343/1, type=0，每次消耗 100 培养金，0 元宝)，每日最多炼体 5 次；
//   - 严禁调用炼魂 (type=1，50 元宝) 或购买培养金 (312/30，元宝)。
package daily

import (
	"context"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// childrenPracticePriority 孩子修行炼体调度优先级。
// 与 children_daily 同属高优段，确保在读取活跃度面板 (0/42) 之前执行，避免 312/343 链路污染。
var childrenPracticePriority = scheduler.PhasePriority(scheduler.PhaseHighPriority, 19)

// 包级间隔与超时配置（供单测缩短耗时，不影响生产默认值）。
var (
	childrenPracticePostInfoDelay = 300 * time.Millisecond
	childrenPracticeStepDelay     = 250 * time.Millisecond
	childrenPracticeSubTimeout    = 5 * time.Second
)

// NewChildrenPracticeRoutine 构造孩子修行每日炼体 5 次例程 (Module 343)。
func NewChildrenPracticeRoutine() scheduler.ActivityRoutine {
	const headerTimeout = 10 * time.Second

	return scheduler.NewBaseRoutine(
		"children_practice",
		"daily",
		scheduler.ScheduleCron,
		childrenPracticePriority,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			// 1. 功能开放门控 (FunctionIDChildren = 172)
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDChildren)
			if fErr != nil {
				slog.Info("孩子系统功能开放查询失败，本轮延后", "role_id", session.RoleID(), "err", fErr)
				return scheduler.NewCooldown(30*time.Minute, "孩子系统功能开放查询失败")
			}
			if !open {
				slog.Info("孩子系统未开放，跳过孩子修行炼体",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDChildren)
				return nil
			}

			caller := kit.NewCaller(ctx, session, headerTimeout)

			// 2. 拉取孩子主面板 (312/0)
			infoResp, err := caller.Call(protocol.BuildChildrenInfoPacket(), protocol.ActionIDChildrenInfo, headerTimeout)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("孩子主面板无回包，延后重试", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "孩子主面板无回包")
			}
			panel, err := protocol.ParseChildrenPanel(infoResp.Payload)
			if err != nil {
				slog.Warn("解析孩子主面板失败", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "解析孩子主面板失败")
			}
			if panel.Result != protocol.ChildrenResultSuccess {
				slog.Info("孩子主面板返回非成功",
					"role_id", session.RoleID(),
					"result", panel.Result,
					"result_text", protocol.ChildrenResultText(panel.Result))
				return scheduler.NewCooldown(30*time.Minute, "孩子主面板返回失败")
			}

			// 3. 筛选本人名下且处于青年期的孩子（严格对齐官方 McChildren.updateIsMine 与 _McQingNian）
			myPlayerID := session.PlayerID()
			var eligible []protocol.ChildInfo
			skippedOtherOwner := 0
			skippedStage := 0
			for _, child := range panel.Children {
				if myPlayerID > 0 && child.PlayerID > 0 && child.PlayerID != myPlayerID {
					skippedOtherOwner++
					continue
				}
				if child.GrowthStep != protocol.ChildrenGrowthStepQingNian {
					skippedStage++
					continue
				}
				eligible = append(eligible, child)
			}
			if len(eligible) == 0 {
				slog.Info("无本人青年期孩子可修行炼体，今日跳过",
					"role_id", session.RoleID(),
					"my_player_id", myPlayerID,
					"total_children", len(panel.Children),
					"skipped_other_owner", skippedOtherOwner,
					"skipped_stage", skippedStage,
					"growth_gold", panel.GrowthGold)
				return scheduler.ErrAttemptsExhausted
			}

			if childrenPracticePostInfoDelay > 0 && !kit.Sleep(ctx, childrenPracticePostInfoDelay) {
				return ctx.Err()
			}

			// 4. 逐个本人青年期孩子执行每日炼体（最多 5 次/天，严格 type=0 零元宝）
			refinedTotal := 0
			completedChildren := 0
			lackGrowthGold := false
			notChengSheng := false
			hadDrop := false
			hadErr := false

			for i, child := range eligible {
				if i >= maxChildrenPerRun || ctx.Err() != nil {
					break
				}
				propResp, pErr := caller.Call(
					protocol.BuildChildrenPracticePropertyInfoPacket(child.PlayerChildID),
					protocol.ActionIDChildrenPracticePropertyInfo,
					childrenPracticeSubTimeout,
				)
				if pErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Info("孩子修行面板无回包，跳过当前孩子",
						"role_id", session.RoleID(),
						"child_id", child.PlayerChildID,
						"nickname", child.Nickname,
						"err", pErr)
					hadDrop = true
					continue
				}
				prop, parseErr := protocol.ParseChildrenPracticePropertyInfo(propResp.Payload)
				if parseErr != nil {
					slog.Warn("解析孩子修行属性面板失败",
						"role_id", session.RoleID(),
						"child_id", child.PlayerChildID,
						"err", parseErr)
					hadErr = true
					continue
				}

				slog.Info("孩子修行面板状态",
					"role_id", session.RoleID(),
					"child_id", child.PlayerChildID,
					"nickname", child.Nickname,
					"level", prop.Level,
					"exp", prop.Exp,
					"body_remain", prop.RefiningTheBodyTimes,
					"growth_gold", prop.GrowthGold)

				if prop.Level >= protocol.ChildrenPracticeMaxLevel {
					slog.Info("孩子修行已达最高等级，跳过",
						"role_id", session.RoleID(),
						"child_id", child.PlayerChildID,
						"level", prop.Level)
					completedChildren++
					continue
				}
				if prop.RefiningTheBodyTimes <= 0 {
					slog.Info("孩子今日炼体次数已用完",
						"role_id", session.RoleID(),
						"child_id", child.PlayerChildID)
					completedChildren++
					continue
				}
				if prop.GrowthGold < protocol.ChildrenPracticeBodyRefineCost {
					slog.Info("孩子修行培养金不足，跳过炼体（严禁元宝购买培养金）",
						"role_id", session.RoleID(),
						"child_id", child.PlayerChildID,
						"growth_gold", prop.GrowthGold,
						"need", protocol.ChildrenPracticeBodyRefineCost)
					lackGrowthGold = true
					continue
				}

				maxRuns := int(prop.RefiningTheBodyTimes)
				if maxRuns > protocol.ChildrenPracticeDailyBodyRefineMax {
					maxRuns = protocol.ChildrenPracticeDailyBodyRefineMax
				}

				childDone := false
				remaining := prop.RefiningTheBodyTimes
				growthGold := prop.GrowthGold
				level := prop.Level

				for attempt := 0; attempt < maxRuns; attempt++ {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					if remaining <= 0 || level >= protocol.ChildrenPracticeMaxLevel {
						childDone = true
						break
					}
					if growthGold < protocol.ChildrenPracticeBodyRefineCost {
						lackGrowthGold = true
						break
					}

					refResp, rErr := caller.Call(
						protocol.BuildChildrenPracticeRefineBodyPacket(child.PlayerChildID),
						protocol.ActionIDChildrenPracticePropertyRefining,
						childrenPracticeSubTimeout,
					)
					if rErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Info("孩子修行炼体请求无回包，终止当前孩子",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"attempt", attempt+1,
							"err", rErr)
						hadDrop = true
						break
					}
					res, resErr := protocol.ParseChildrenPracticeRefiningResult(refResp.Payload)
					if resErr != nil {
						slog.Warn("解析孩子修行炼体回包失败",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"err", resErr)
						hadErr = true
						break
					}

					switch res.Result {
					case protocol.ChildrenPracticePropertyResultSuccess:
						refinedTotal++
						remaining = res.RefiningTheBodyTimes
						growthGold = res.GrowthGold
						level = res.Level
						slog.Info("孩子修行炼体成功",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"nickname", child.Nickname,
							"attempt", attempt+1,
							"level", res.Level,
							"exp", res.Exp,
							"exp_get", res.ExpGet,
							"is_bao_ji", res.IsBaoJi,
							"body_remain", res.RefiningTheBodyTimes,
							"growth_gold", res.GrowthGold)
						if remaining <= 0 || level >= protocol.ChildrenPracticeMaxLevel {
							childDone = true
						}
					case protocol.ChildrenPracticePropertyResultNoTimes,
						protocol.ChildrenPracticePropertyResultMaxLevel:
						slog.Info("孩子修行炼体停止",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"result", res.Result,
							"result_text", protocol.ChildrenPracticePropertyResultText(res.Result))
						childDone = true
					case protocol.ChildrenPracticePropertyResultNoGrowthGold:
						slog.Info("孩子修行培养金不足，停止炼体",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"result", res.Result)
						lackGrowthGold = true
					case protocol.ChildrenPracticePropertyResultNoChengSheng:
						slog.Info("主角未成圣，暂不可孩子修行炼体",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"result", res.Result)
						notChengSheng = true
					default:
						slog.Info("孩子修行炼体返回异常结果码，终止当前孩子",
							"role_id", session.RoleID(),
							"child_id", child.PlayerChildID,
							"result", res.Result,
							"result_text", protocol.ChildrenPracticePropertyResultText(res.Result))
						hadErr = true
					}

					if childDone || lackGrowthGold || notChengSheng || hadErr ||
						growthGold < protocol.ChildrenPracticeBodyRefineCost {
						if growthGold < protocol.ChildrenPracticeBodyRefineCost && !childDone {
							lackGrowthGold = true
						}
						break
					}
					if childrenPracticeStepDelay > 0 && !kit.Sleep(ctx, childrenPracticeStepDelay) {
						return ctx.Err()
					}
				}

				if childDone {
					completedChildren++
				}
			}

			processed := len(eligible)
			if processed > maxChildrenPerRun {
				processed = maxChildrenPerRun
			}
			slog.Info("孩子修行炼体本轮完成",
				"role_id", session.RoleID(),
				"refined_count", refinedTotal,
				"completed_children", completedChildren,
				"eligible_children", processed)

			if completedChildren >= processed && !lackGrowthGold && !notChengSheng && !hadDrop && !hadErr {
				return scheduler.ErrAttemptsExhausted
			}
			if notChengSheng {
				return scheduler.NewCooldown(4*time.Hour, "主角未成圣，暂不可孩子修行")
			}
			if lackGrowthGold {
				return scheduler.NewCooldown(1*time.Hour, "孩子修行培养金不足")
			}
			if hadDrop || hadErr {
				return scheduler.NewCooldown(30*time.Minute, "孩子修行协议异常")
			}
			return nil
		},
	)
}
