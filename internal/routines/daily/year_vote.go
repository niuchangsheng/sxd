// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「年度票选 · 人气伙伴」(Mod_YearVote_Base, Module 725 / 0x02D5)：
//   - 拉取 725/3 partner_vote_panel，若活动未开启、阶段不符或无回包则优雅标记未开放；
//   - 每日自动获取的免费人气伙伴票数（通常每日 2 票）全部投给目标伙伴（默认「玲珑」，支持在配置中修改伙伴名或 role_id）；
//   - 通过本地角色字典 (roletype) 精确/去前缀/包含匹配候选列表中的目标伙伴，找不到目标时绝不乱投其他伙伴；
//   - 投票后刷新面板并自动领取已达标的累计投票档位奖励（4/8/12/16/20 票，725/5 get_partner_vote_award）；
//   - 严守 0 元宝红线：绝不调用任何元宝购买双倍票或充值参选接口。
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	yearVoteCallTimeout  = 6 * time.Second
	yearVotePackCooldown = 30 * time.Minute
	yearVoteMaxVotesLoop = 20

	// DefaultYearVotePartnerName 默认人气伙伴投票目标名称。
	DefaultYearVotePartnerName = "玲珑"
)

// linglongFallbackRoleIDs 当字典不可用时用于兜底识别「玲珑」各飞升阶位 (roletype.id)。
var linglongFallbackRoleIDs = map[int32]string{
	337: "玲珑",
	338: "仙玲珑",
	339: "神玲珑",
	433: "圣玲珑",
	571: "佛玲珑",
	572: "魔玲珑",
}

// YearVoteConfig 控制年度票选·人气伙伴自动投票目标。
type YearVoteConfig struct {
	// PartnerName 目标人气伙伴名称（默认 "玲珑"，支持匹配 "玲珑"/"圣玲珑"/"佛玲珑" 等）。
	PartnerName string
	// PartnerRoleID 可选显式指定候选伙伴 role_id（>0 时优先于 PartnerName）。
	PartnerRoleID int32
	// DictRepo 用于将候选 role_id 映射为官方伙伴名称。
	DictRepo dictionary.Repository
}

// DefaultYearVoteConfig 返回默认年度票选配置（投给玲珑）。
func DefaultYearVoteConfig() YearVoteConfig {
	return YearVoteConfig{
		PartnerName: DefaultYearVotePartnerName,
	}
}

func stripPartnerTierPrefix(name string) string {
	s := strings.TrimSpace(name)
	for _, prefix := range []string{"圣", "神", "仙", "佛", "魔", "天"} {
		if strings.HasPrefix(s, prefix) && len([]rune(s)) > 1 {
			return strings.TrimPrefix(s, prefix)
		}
	}
	return s
}

func resolveYearVoteCandidateName(dictRepo dictionary.Repository, roleID int32) string {
	if dictRepo != nil {
		if rt, err := dictRepo.GetRoleType(int(roleID)); err == nil && rt != nil && strings.TrimSpace(rt.Name) != "" {
			return strings.TrimSpace(rt.Name)
		}
	}
	if name, ok := linglongFallbackRoleIDs[roleID]; ok {
		return name
	}
	return fmt.Sprintf("伙伴#%d", roleID)
}

func matchYearVotePartner(
	partners []protocol.YearVotePartnerEntry,
	targetName string,
	targetRoleID int32,
	dictRepo dictionary.Repository,
) (*protocol.YearVotePartnerEntry, string) {
	if len(partners) == 0 {
		return nil, ""
	}
	if targetRoleID > 0 {
		for i := range partners {
			if partners[i].RoleID == targetRoleID {
				return &partners[i], resolveYearVoteCandidateName(dictRepo, partners[i].RoleID)
			}
		}
		return nil, ""
	}

	want := strings.TrimSpace(targetName)
	if want == "" {
		want = DefaultYearVotePartnerName
	}
	wantStripped := stripPartnerTierPrefix(want)

	names := make([]string, len(partners))
	for i, p := range partners {
		names[i] = resolveYearVoteCandidateName(dictRepo, p.RoleID)
	}

	// Pass 1: 名称完全匹配
	for i := range partners {
		if names[i] == want {
			return &partners[i], names[i]
		}
	}
	// Pass 2: 去除飞升前缀（仙/神/圣/佛/魔）后完全匹配
	for i := range partners {
		if stripPartnerTierPrefix(names[i]) == wantStripped {
			return &partners[i], names[i]
		}
	}
	// Pass 3: 包含匹配（例如配置 "玲珑" 命中任何含 "玲珑" 的候选伙伴）
	for i := range partners {
		if strings.Contains(names[i], want) {
			return &partners[i], names[i]
		}
	}
	return nil, ""
}

// NewYearVoteRoutine 构造「年度票选 · 人气伙伴」自动化例程 (Mod 725)。
func NewYearVoteRoutine(cfg YearVoteConfig) scheduler.ActivityRoutine {
	targetName := strings.TrimSpace(cfg.PartnerName)
	if targetName == "" {
		targetName = DefaultYearVotePartnerName
	}
	targetRoleID := cfg.PartnerRoleID
	dictRepo := cfg.DictRepo

	return scheduler.NewBaseRoutine(
		"year_vote",
		"daily",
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

			caller := kit.NewCaller(ctx, session, yearVoteCallTimeout)
			fetchPanel := func() (*protocol.YearVotePartnerPanel, error) {
				resp, err := caller.Call(
					protocol.BuildYearVotePartnerVotePanelPacket(),
					protocol.ActionIDYearVotePartnerVotePanel,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, err
				}
				return protocol.ParseYearVotePartnerVotePanel(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("年度票选·人气伙伴面板查询无回包，视为暂未开放",
					"role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "年度票选活动暂未开放或无回包")
				return nil
			}

			if panel.Result == protocol.YearVoteResultStepError ||
				(panel.Result != protocol.YearVoteResultSuccess && len(panel.Partners) == 0) {
				slog.Info("当前不在年度票选·人气伙伴投票阶段",
					"role_id", session.RoleID(),
					"result", protocol.YearVoteResultName(panel.Result),
				)
				scheduler.ReportNotOpen(ctx, fmt.Sprintf("年度票选未开放（%s）", protocol.YearVoteResultName(panel.Result)))
				return nil
			}

			target, matchedName := matchYearVotePartner(panel.Partners, targetName, targetRoleID, dictRepo)
			slog.Info("年度票选·人气伙伴面板",
				"role_id", session.RoleID(),
				"left_vote_times", panel.LeftVoteTimes,
				"total_vote_times", panel.TotalVoteTimes,
				"candidates", len(panel.Partners),
				"claimed_awards", len(panel.ClaimedAwardIDs),
				"target_cfg", targetName,
				"matched_partner", matchedName,
			)

			var (
				votesDone     int
				awardsClaimed int
				packFull      bool
			)

			// 1. 将当日剩余免费票数全部投给目标伙伴（默认玲珑）
			if panel.LeftVoteTimes > 0 {
				if target == nil {
					candSummaries := make([]string, 0, len(panel.Partners))
					for _, p := range panel.Partners {
						candSummaries = append(candSummaries, fmt.Sprintf("%s(%d)", resolveYearVoteCandidateName(dictRepo, p.RoleID), p.RoleID))
					}
					slog.Warn("年度票选未在候选名单中找到目标伙伴，已跳过投票以防错投",
						"role_id", session.RoleID(),
						"target_name", targetName,
						"target_role_id", targetRoleID,
						"candidates", strings.Join(candSummaries, ", "),
					)
				} else {
					budget := int(panel.LeftVoteTimes)
					if budget > yearVoteMaxVotesLoop {
						budget = yearVoteMaxVotesLoop
					}
					for i := 0; i < budget; i++ {
						resp, callErr := caller.Call(
							protocol.BuildYearVotePartnerVotePacket(target.RoleID),
							protocol.ActionIDYearVotePartnerVote,
						)
						if callErr != nil {
							if abort := caller.AbortErr(); abort != nil {
								return abort
							}
							slog.Warn("年度票选投票请求失败",
								"role_id", session.RoleID(),
								"partner", matchedName,
								"partner_role_id", target.RoleID,
								"error", callErr,
							)
							break
						}
						code, parseErr := protocol.ParseYearVoteResult(resp.Payload)
						if parseErr != nil {
							slog.Warn("年度票选投票响应解析失败", "role_id", session.RoleID(), "error", parseErr)
							break
						}
						if code == protocol.YearVoteResultSuccess {
							votesDone++
							slog.Info("年度票选·人气伙伴投票成功",
								"role_id", session.RoleID(),
								"partner", matchedName,
								"partner_role_id", target.RoleID,
								"votes_done", votesDone,
							)
							if i+1 < budget {
								select {
								case <-ctx.Done():
									return ctx.Err()
								case <-time.After(250 * time.Millisecond):
								}
							}
							continue
						}
						slog.Info("年度票选投票终止",
							"role_id", session.RoleID(),
							"partner", matchedName,
							"code", code,
							"reason", protocol.YearVoteResultName(code),
						)
						break
					}

					// 投票后刷新面板获取最新累计票数与已领奖励列表
					if votesDone > 0 {
						if refreshed, refErr := fetchPanel(); refErr == nil && refreshed != nil && refreshed.Result == protocol.YearVoteResultSuccess {
							panel = refreshed
						} else if abort := caller.AbortErr(); abort != nil {
							return abort
						} else {
							panel.TotalVoteTimes += int32(votesDone)
							if panel.LeftVoteTimes >= int32(votesDone) {
								panel.LeftVoteTimes -= int32(votesDone)
							} else {
								panel.LeftVoteTimes = 0
							}
						}
					}
				}
			}

			// 2. 自动领取所有已达标的累计投票档位奖励（4/8/12/16/20 票）
			claimedSet := make(map[int32]bool, len(panel.ClaimedAwardIDs))
			for _, id := range panel.ClaimedAwardIDs {
				claimedSet[id] = true
			}
			for _, tier := range protocol.YearVotePartnerAwards {
				if claimedSet[tier.ID] || panel.TotalVoteTimes < tier.VoteTimes {
					continue
				}
				resp, callErr := caller.Call(
					protocol.BuildYearVoteGetPartnerVoteAwardPacket(tier.ID),
					protocol.ActionIDYearVoteGetPartnerVoteAward,
				)
				if callErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("年度票选领取累计投票奖励失败",
						"role_id", session.RoleID(),
						"award_id", tier.ID,
						"need_votes", tier.VoteTimes,
						"error", callErr,
					)
					continue
				}
				code, parseErr := protocol.ParseYearVoteResult(resp.Payload)
				if parseErr != nil {
					slog.Warn("年度票选领取奖励响应解析失败", "role_id", session.RoleID(), "award_id", tier.ID, "error", parseErr)
					continue
				}
				switch code {
				case protocol.YearVoteResultSuccess:
					awardsClaimed++
					claimedSet[tier.ID] = true
					slog.Info("年度票选·领取累计投票奖励成功",
						"role_id", session.RoleID(),
						"award_id", tier.ID,
						"need_votes", tier.VoteTimes,
						"item", tier.ItemName,
						"item_num", tier.ItemNum,
					)
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(200 * time.Millisecond):
					}
				case protocol.YearVoteResultItemPackFull:
					packFull = true
					slog.Warn("年度票选领取累计投票奖励时背包已满，延后重试",
						"role_id", session.RoleID(), "award_id", tier.ID)
				case protocol.YearVoteResultIsGot:
					claimedSet[tier.ID] = true
				default:
					slog.Info("年度票选累计投票奖励暂不可领",
						"role_id", session.RoleID(),
						"award_id", tier.ID,
						"code", code,
						"reason", protocol.YearVoteResultName(code),
					)
				}
				if packFull {
					break
				}
			}

			claimedTotal := len(claimedSet)
			totalTiers := len(protocol.YearVotePartnerAwards)
			displayPartner := matchedName
			if displayPartner == "" {
				displayPartner = targetName + "（未匹配）"
			}
			voteStatus := "done"
			if panel.LeftVoteTimes > 0 {
				voteStatus = "blocked"
			}
			awardStatus := "done"
			if packFull && claimedTotal < totalTiers {
				awardStatus = "blocked"
			} else if claimedTotal < totalTiers {
				awardStatus = "waiting"
			}
			items := []scheduler.ProgressItem{
				{
					Key:    "partner_vote",
					Label:  "人气伙伴投票",
					Status: voteStatus,
					Detail: fmt.Sprintf("目标 %s，本次投 %d 票，今日剩余 %d 票", displayPartner, votesDone, panel.LeftVoteTimes),
				},
				{
					Key:    "partner_awards",
					Label:  "累计投票奖励",
					Status: awardStatus,
					Detail: fmt.Sprintf("累计 %d 票，已领 %d/%d 档（本次 +%d）", panel.TotalVoteTimes, claimedTotal, totalTiers, awardsClaimed),
				},
			}
			summary := fmt.Sprintf("目标 %s，今日剩余 %d 票（本次投 %d 票），累计 %d 票（领奖 %d/%d）",
				displayPartner, panel.LeftVoteTimes, votesDone, panel.TotalVoteTimes, claimedTotal, totalTiers)

			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "背包已满暂停：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(yearVotePackCooldown,
					fmt.Sprintf("年度票选累计奖励待背包清理后重试（已投 %d 票，已领 %d 档）", votesDone, awardsClaimed))
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			slog.Info("年度票选·人气伙伴例程完成",
				"role_id", session.RoleID(),
				"partner", matchedName,
				"votes_done", votesDone,
				"left_vote_times", panel.LeftVoteTimes,
				"total_vote_times", panel.TotalVoteTimes,
				"awards_claimed", awardsClaimed,
			)
			return nil
		},
	)
}
