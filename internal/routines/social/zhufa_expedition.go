// Package social 提供仙盟、社交、世界与万法/纪元类玩法自动化例程。
//
// 本文件实现「诸法洞天挑战（远征洞天）」(Mod_EndlessExpedition_Base, Module 797, Actions 1..14)：
//   - 支持「斩杀」(797/3 quick_pass) 与「正常挑战」(797/4 challenge) 两种通关方式：
//     - mode="auto" (默认): 当前关卡 quick_flag != 0 时自动斩杀，不可斩杀时自动发起正常挑战；
//     - mode="quick_only": 仅在可斩杀时执行斩杀，不可斩杀则停止；
//     - mode="challenge_only": 跳过斩杀直接执行正常挑战；
//   - 通关当前关卡后自动尝试领取本关宝箱（遇体力不足跳过，绝不消耗元宝补体力）并调用 797/14 进入下一关；
//   - 自动检查 797/9 远征进度里程碑首通奖励并调用 797/10 免费领取；
//   - 连续挑战失败达上限（2 次）后自动进入 6 小时冷却，避免战力不足空转。
package social

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	zhufaCallTimeout         = 8 * time.Second
	zhufaMaxMissionsPerRun   = 25
	zhufaMaxConsecutiveFails = 2
	zhufaFailCooldown        = 6 * time.Hour
)

// ZhufaExpeditionMode 诸法洞天挑战模式。
const (
	ZhufaModeAuto          = "auto"           // 优先斩杀，不可斩杀时正常挑战（默认）
	ZhufaModeQuickOnly     = "quick_only"     // 仅斩杀
	ZhufaModeChallengeOnly = "challenge_only" // 仅正常挑战
)

// ZhufaExpeditionConfig 控制诸法洞天（远征洞天）挑战策略。
type ZhufaExpeditionConfig struct {
	// Mode 挑战方式："auto"(默认：可斩杀则斩杀，否则正常挑战) / "quick_only"(仅斩杀) / "challenge_only"(仅正常挑战)。
	Mode string
	// ClaimChest 是否在通关后尝试领取消耗体力的通关宝箱 (797/7 & 797/8)，默认 true；体力不足自动跳过，0 元宝。
	ClaimChest *bool
}

// NormalizeZhufaExpeditionMode 规范化挑战模式字符串。
func NormalizeZhufaExpeditionMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ZhufaModeQuickOnly, "quick", "quick_pass", "zhansha", "斩杀", "仅斩杀":
		return ZhufaModeQuickOnly
	case ZhufaModeChallengeOnly, "challenge", "normal", "正常挑战", "仅挑战":
		return ZhufaModeChallengeOnly
	default:
		return ZhufaModeAuto
	}
}

func (c ZhufaExpeditionConfig) allowsClaimChest() bool {
	if c.ClaimChest == nil {
		return true
	}
	return *c.ClaimChest
}

// NewZhufaExpeditionRoutine 构造诸法洞天（远征洞天）自动挑战例程 (Mod 797 Actions 1..14)。
func NewZhufaExpeditionRoutine(cfg ZhufaExpeditionConfig) scheduler.ActivityRoutine {
	mode := NormalizeZhufaExpeditionMode(cfg.Mode)
	claimChest := cfg.allowsClaimChest()

	return scheduler.NewBaseRoutine(
		"zhufa_expedition",
		"social",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}

			caller := kit.NewCaller(ctx, session, zhufaCallTimeout)

			fetchPanel := func() (*protocol.ZhufaMissionPanel, error) {
				resp, err := caller.Call(
					protocol.BuildZhufaMissionPanelPacket(),
					protocol.ActionIDZhufaMissionPanel,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, err
				}
				return protocol.ParseZhufaMissionPanel(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("诸法洞天面板查询无回包，视为未开启", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "诸法洞天暂未开放或无回包")
				return nil
			}
			if panel.Result != protocol.EndlessSuccess {
				if panel.Result == protocol.EndlessFailed || panel.Result == protocol.EndlessNotOpen || panel.Result == protocol.EndlessNotSatisfied {
					slog.Info("诸法洞天未开放", "role_id", session.RoleID(), "result", panel.Result)
					scheduler.ReportNotOpen(ctx, "诸法洞天暂未开放（需开启万法界）")
					return nil
				}
				slog.Warn("诸法洞天面板返回非成功状态", "role_id", session.RoleID(), "result", panel.Result)
				return scheduler.NewCooldown(30*time.Minute, fmt.Sprintf("诸法洞天面板状态异常(%d)", panel.Result))
			}

			slog.Info("诸法洞天面板",
				"role_id", session.RoleID(),
				"mission_id", panel.MissionID,
				"pass_flag", panel.PassFlag,
				"get_award_flag", panel.GetAwardFlag,
				"quick_flag", panel.QuickFlag,
				"left_award_num", panel.LeftAwardNum,
				"mode", mode,
			)

			var (
				quickCleared     int
				challengeCleared int
				chestsClaimed    int
				passAwardsClaim  int
				consecutiveFails int
				packFull         bool
				noPower          bool
				stoppedQuickOnly bool
				hitWarCD         bool
			)

			// 辅助：尝试领取当前关卡宝箱（体力不足自动跳过，0 元宝）
			tryClaimMissionChest := func(mid int32) {
				if !claimChest || noPower || packFull {
					return
				}
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return
					}
				}
				resp, cErr := caller.Call(
					protocol.BuildZhufaGetMissionAwardPacket(mid),
					protocol.ActionIDZhufaGetMissionAward,
				)
				if cErr != nil {
					return
				}
				code, pErr := protocol.ParseEndlessResult(resp.Payload)
				if pErr != nil {
					return
				}
				switch code {
				case protocol.EndlessSuccess:
					chestsClaimed++
					slog.Info("已领取诸法洞天关卡宝箱", "role_id", session.RoleID(), "mission_id", mid)
				case protocol.EndlessNoPower:
					noPower = true
					slog.Info("体力不足，跳过后续诸法洞天关卡宝箱领取（不耗元宝）", "role_id", session.RoleID(), "mission_id", mid)
				case protocol.EndlessItemPackFull:
					packFull = true
					slog.Warn("背包已满，暂停领取诸法洞天宝箱", "role_id", session.RoleID(), "mission_id", mid)
				}
			}

			for step := 0; step < zhufaMaxMissionsPerRun; step++ {
				if packFull || hitWarCD {
					break
				}
				// 1. 当前关已通关：领宝箱并尝试进入下一关
				if panel.PassFlag {
					if !panel.GetAwardFlag {
						tryClaimMissionChest(panel.MissionID)
						if packFull {
							break
						}
					}
					if panel.IsAllCleared() {
						slog.Info("诸法洞天全部 300 关均已通关", "role_id", session.RoleID(), "mission_id", panel.MissionID)
						break
					}
					if jitter != nil {
						if err := jitter.Wait(ctx); err != nil {
							return err
						}
					}
					nResp, nErr := caller.Call(
						protocol.BuildZhufaEnterNextMissionPacket(),
						protocol.ActionIDZhufaEnterNextMission,
					)
					if nErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					nCode, _ := protocol.ParseEndlessResult(nResp.Payload)
					if nCode == protocol.EndlessFinalMission {
						slog.Info("诸法洞天已达最终关卡", "role_id", session.RoleID(), "mission_id", panel.MissionID)
						break
					}
					if nCode != protocol.EndlessSuccess {
						slog.Info("诸法洞天进入下一关未成功", "role_id", session.RoleID(), "mission_id", panel.MissionID, "result", nCode)
						break
					}
					updated, fErr := fetchPanel()
					if fErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					if updated.Result != protocol.EndlessSuccess {
						break
					}
					panel = updated
					continue
				}

				// 2. 当前关未通关：依据模式决定「斩杀」或「正常挑战」
				useQuick := panel.QuickFlag && mode != ZhufaModeChallengeOnly
				if !useQuick && mode == ZhufaModeQuickOnly {
					stoppedQuickOnly = true
					slog.Info("当前诸法洞天关卡不可斩杀，按仅斩杀模式停止",
						"role_id", session.RoleID(), "mission_id", panel.MissionID)
					break
				}

				if useQuick {
					if jitter != nil {
						if err := jitter.Wait(ctx); err != nil {
							return err
						}
					}
					qResp, qErr := caller.Call(
						protocol.BuildZhufaQuickPassPacket(panel.MissionID),
						protocol.ActionIDZhufaQuickPass,
					)
					if qErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Warn("诸法洞天斩杀请求无回包", "role_id", session.RoleID(), "mission_id", panel.MissionID, "error", qErr)
						break
					}
					qCode, _ := protocol.ParseEndlessResult(qResp.Payload)
					if qCode == protocol.EndlessSuccess {
						quickCleared++
						consecutiveFails = 0
						slog.Info("诸法洞天斩杀通关成功", "role_id", session.RoleID(), "mission_id", panel.MissionID)
						updated, fErr := fetchPanel()
						if fErr != nil {
							if abort := caller.AbortErr(); abort != nil {
								return abort
							}
							break
						}
						panel = updated
						continue
					}
					if qCode == protocol.EndlessItemPackFull {
						packFull = true
						break
					}
					if qCode == protocol.EndlessWarCD {
						hitWarCD = true
						break
					}
					// auto 模式下若服务端拒绝斩杀（例如精英/Boss关），自动回退为正常挑战
					if mode == ZhufaModeAuto && (qCode == protocol.EndlessNotSatisfied || qCode == protocol.EndlessNotNormalMission) {
						slog.Info("当前关卡不满足斩杀条件，回退为正常挑战",
							"role_id", session.RoleID(), "mission_id", panel.MissionID, "code", qCode)
					} else {
						slog.Info("诸法洞天斩杀未成功",
							"role_id", session.RoleID(), "mission_id", panel.MissionID, "code", qCode)
						if mode == ZhufaModeQuickOnly {
							stoppedQuickOnly = true
						}
						break
					}
				}

				// 正常挑战 (797/4)
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				cResp, cErr := caller.Call(
					protocol.BuildZhufaChallengePacket(panel.MissionID),
					protocol.ActionIDZhufaChallenge,
				)
				if cErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("诸法洞天正常挑战无回包", "role_id", session.RoleID(), "mission_id", panel.MissionID, "error", cErr)
					break
				}
				sum := protocol.ParseEndlessChallengeSummary(cResp.Payload)
				if sum == nil {
					slog.Warn("诸法洞天挑战战报解析失败", "role_id", session.RoleID(), "mission_id", panel.MissionID)
					break
				}
				if sum.Result != protocol.EndlessSuccess {
					if sum.Result == protocol.EndlessWarCD {
						hitWarCD = true
					} else if sum.Result == protocol.EndlessItemPackFull {
						packFull = true
					} else {
						slog.Info("诸法洞天正常挑战未成功",
							"role_id", session.RoleID(), "mission_id", panel.MissionID, "result", sum.Result)
					}
					break
				}

				if sum.Win > 0 {
					challengeCleared++
					consecutiveFails = 0
					slog.Info("诸法洞天正常挑战胜利",
						"role_id", session.RoleID(), "mission_id", panel.MissionID, "win", sum.Win)
					updated, fErr := fetchPanel()
					if fErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					panel = updated
					continue
				}

				// 战败计数
				consecutiveFails++
				slog.Info("诸法洞天正常挑战未通关",
					"role_id", session.RoleID(), "mission_id", panel.MissionID,
					"consecutive_fails", consecutiveFails)
				if consecutiveFails >= zhufaMaxConsecutiveFails {
					break
				}
			}

			// 3. 遗留通关宝箱补领（797/8，仅在允许领宝箱且有体力时）
			if claimChest && !noPower && !packFull && panel.LeftAwardNum > 0 {
				if lResp, lErr := caller.Call(
					protocol.BuildZhufaGetLeftAwardPacket(),
					protocol.ActionIDZhufaGetLeftAward,
				); lErr == nil {
					if code, pErr := protocol.ParseEndlessResult(lResp.Payload); pErr == nil {
						switch code {
						case protocol.EndlessSuccess:
							chestsClaimed += int(panel.LeftAwardNum)
							slog.Info("已一键领取诸法洞天遗留宝箱", "role_id", session.RoleID(), "count", panel.LeftAwardNum)
						case protocol.EndlessNoPower:
							noPower = true
						case protocol.EndlessItemPackFull:
							packFull = true
						}
					}
				}
			}

			// 4. 免费领取已达成的远征进度里程碑首通奖励 (797/9 -> 797/10，0 体力 0 元宝)
			if !packFull {
				if fpResp, fpErr := caller.Call(
					protocol.BuildZhufaFarestPassPanelPacket(),
					protocol.ActionIDZhufaFarestPassPanel,
				); fpErr == nil {
					if fp, pErr := protocol.ParseZhufaFarestPassPanel(fpResp.Payload); pErr == nil && fp.Result == protocol.EndlessSuccess {
						clearedMax := panel.MissionID
						if !panel.PassFlag && clearedMax > 0 {
							clearedMax--
						}
						for _, it := range fp.Items {
							if it.GetFlag || it.MissionID <= 0 || it.MissionID > clearedMax {
								continue
							}
							if jitter != nil {
								if err := jitter.Wait(ctx); err != nil {
									return err
								}
							}
							aResp, aErr := caller.Call(
								protocol.BuildZhufaGetPassAwardPacket(it.MissionID),
								protocol.ActionIDZhufaGetPassAward,
							)
							if aErr != nil {
								break
							}
							code, _ := protocol.ParseEndlessResult(aResp.Payload)
							if code == protocol.EndlessSuccess {
								passAwardsClaim++
								slog.Info("已领取诸法洞天里程碑首通奖励", "role_id", session.RoleID(), "mission_id", it.MissionID)
							} else if code == protocol.EndlessItemPackFull {
								packFull = true
								break
							}
						}
					}
				}
			}

			// 5. 上报进度与冷却策略
			totalCleared := quickCleared + challengeCleared
			summary := fmt.Sprintf("诸法洞天第 %d 关（模式:%s），本次斩杀 %d 关、挑战 %d 关，领宝箱 %d、首通奖 %d",
				panel.MissionID, mode, quickCleared, challengeCleared, chestsClaimed, passAwardsClaim)
			items := []scheduler.ProgressItem{
				{
					Key:    "progress",
					Label:  fmt.Sprintf("当前关卡：诸法洞天 %03d", panel.MissionID),
					Status: "done",
					Detail: fmt.Sprintf("斩杀 +%d · 正常挑战 +%d · 可斩杀=%v", quickCleared, challengeCleared, panel.QuickFlag),
				},
				{
					Key:    "awards",
					Label:  "通关宝箱与首通奖",
					Status: "done",
					Detail: fmt.Sprintf("关卡宝箱 +%d · 首通里程碑 +%d", chestsClaimed, passAwardsClaim),
				},
			}

			if packFull {
				items[1].Status = "blocked"
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "背包已满暂停：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(30*time.Minute, "诸法洞天领奖/挑战时背包已满")
			}
			if hitWarCD {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "战斗冷却中：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(5*time.Minute, "诸法洞天战斗冷却中")
			}
			if consecutiveFails >= zhufaMaxConsecutiveFails {
				items[0].Status = "waiting"
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "战力暂不足，6小时后再试：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(zhufaFailCooldown, "诸法洞天本关连续未通关")
			}
			if stoppedQuickOnly {
				items[0].Status = "skipped"
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    "当前关不可斩杀（仅斩杀模式已停手）：" + summary,
					Items:      items,
				})
				return nil
			}
			if totalCleared >= zhufaMaxMissionsPerRun && !panel.IsAllCleared() {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "本轮推进达上限，稍后继续：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(5*time.Minute, "诸法洞天单轮推进上限，稍后继续")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			return nil
		},
	)
}
