// Package xianyi 实现「仙弈道争」全闭环自动化：
//   - 外围收益自动化 (Mod 893)：秘籍天赋按优先级拓扑激活 + 周/等级/境界/指引/挑战/图鉴全领奖
//   - 局内自走棋 AI 决策引擎 (Mod 892)：断点续局、经济与利息管理、多体系自适应阵容、装备合成与拆卸换装、站位优化
//   - 目标驱动收益最大化：周积分 10,000 速满 + 境界冲分 + 图鉴收集 + 29 项挑战定向追梦（全程 0 元宝）
package xianyi

import (
	"context"
	"log/slog"
	"sort"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
)

// OutsideSnapshot 汇总 Mod 893 局外完整快照，供目标规划与图鉴/成就追踪使用。
type OutsideSnapshot struct {
	SeasonActive        bool
	Main                *protocol.DaoZhengMainPanel
	SkillBook           *protocol.DaoZhengSkillBookPanel
	CollectedEnvs       map[int32]bool
	CollectedStrategies map[int32]bool
	UnfinishedChallenge map[int32]bool // mission_id -> true
	ActivatedSkillNodes int
	AwardsClaimed       int
}

// skillBookNodePriority 按收益放大倍率返回秘籍节点激活优先级（数值越大越优先）。
// 常驻节点 (BookType==1) 永久生效，永远优先于赛季节点 (BookType==2)。
func skillBookNodePriority(n protocol.XianYiSkillBookNode) int {
	base := 0
	if n.BookType == 1 {
		base = 1000
	}
	switch n.ID {
	// 常驻关键功能/经济/回血/气势节点
	case 1: // 环境刷新+1
		return base + 95
	case 10: // 0连胜仍得1金
		return base + 92
	case 11: // 开局1随机灵材
		return base + 90
	case 5: // 阶段1/2首领各送1灵材
		return base + 88
	case 9: // 策略各独立刷新1次
		return base + 86
	case 15: // 每回合回2血（保S评级神器）
		return base + 85
	case 8: // 初始气势+10/能量+5
		return base + 80
	case 14: // 回合气势恢复+3
		return base + 78
	case 12, 13: // 全体增伤/减伤+5%
		return base + 72
	// 赛季关键经济/回血/气势节点
	case 20: // 每阶段开始额外+2/4/6金
		return base + 95
	case 16, 34: // 首领剩余≥7回合回20/30血
		return base + 90
	case 30: // 血量首次≤50得5金
		return base + 85
	case 26, 39, 52: // 初始气势+10
		return base + 80
	case 25, 40, 43, 53: // 回合气势恢复+1
		return base + 76
	default:
		return base + 50 - int(n.ID%50)
	}
}

// SyncOutsideAndClaimAll 同步 Mod 893 局外状态，自动激活秘籍天赋并领取所有可领免费奖励。
func SyncOutsideAndClaimAll(ctx context.Context, caller *kit.Caller, roleID string) *OutsideSnapshot {
	snap := &OutsideSnapshot{
		CollectedEnvs:       make(map[int32]bool),
		CollectedStrategies: make(map[int32]bool),
		UnfinishedChallenge: make(map[int32]bool),
	}

	// 1. 查询活动阶段 893/0 get_step
	stepResp, err := caller.Call(protocol.BuildDaoZhengGetStepPacket(), protocol.ActionIDDaoZhengGetStep)
	if err != nil || stepResp == nil {
		return snap
	}
	if st, pErr := protocol.ParseDaoZhengStep(stepResp.Payload); pErr == nil {
		// now_step > 0 或 flag > 0 表示赛季开放中
		snap.SeasonActive = st.NowStep > 0 || st.Flag > 0 || st.SettleTS > 0
	} else {
		snap.SeasonActive = true
	}

	// 2. 主面板 893/1 + 领等级/周/境界奖励 (893/2, 893/4, 893/3)
	if mpResp, mErr := caller.Call(protocol.BuildDaoZhengMainPanelPacket(), protocol.ActionIDDaoZhengMainPanel); mErr == nil && mpResp != nil {
		if mp, pErr := protocol.ParseDaoZhengMainPanel(mpResp.Payload); pErr == nil {
			snap.Main = mp
			if mp.JingJieID > 0 || mp.MatchLevel > 0 || mp.WeekScore > 0 {
				snap.SeasonActive = true
			}
			if mp.MatchLevel > mp.GetAwardLevel {
				if r, rErr := caller.Call(protocol.BuildDaoZhengLevelAwardPacket(), protocol.ActionIDDaoZhengLevelAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					snap.AwardsClaimed++
					slog.Info("仙弈道争等级奖领取成功", "role_id", roleID, "level", mp.MatchLevel)
				}
			}
			if mp.WeekScore >= 1000 && mp.GetWeekAwardID < 6 {
				if r, rErr := caller.Call(protocol.BuildDaoZhengWeekAwardPacket(), protocol.ActionIDDaoZhengWeekAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					snap.AwardsClaimed++
					slog.Info("仙弈道争周奖励领取成功", "role_id", roleID, "week_score", mp.WeekScore)
				}
			}
			// 8 大境界对应的最小 jing_jie_id (童子=1, 散人=4, 弈士=9, 宗师=17, 真人=29, 道君=46, 仙尊=69, 道祖=99)
			bigThresholds := [8]int32{1, 4, 9, 17, 29, 46, 69, 99}
			for bigID := int32(1); bigID <= 8; bigID++ {
				if mp.JingJieID < bigThresholds[bigID-1] || mp.ClaimedJingJie[bigID] {
					continue
				}
				if r, rErr := caller.Call(protocol.BuildDaoZhengJingJieAwardPacket(bigID), protocol.ActionIDDaoZhengJingJieAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					snap.AwardsClaimed++
					slog.Info("仙弈道争境界奖领取成功", "role_id", roleID, "big_id", bigID)
				}
			}
		}
	}

	// 3. 指引任务/章节奖励 (893/5 -> 893/6, 893/7)
	if gpResp, gErr := caller.Call(protocol.BuildDaoZhengGuidePanelPacket(), protocol.ActionIDDaoZhengGuidePanel); gErr == nil && gpResp != nil {
		if gp, pErr := protocol.ParseDaoZhengGuidePanel(gpResp.Payload); pErr == nil {
			for _, mid := range gp.UnclaimedMissions {
				if r, rErr := caller.Call(protocol.BuildDaoZhengGuideMissionAwardPacket(mid), protocol.ActionIDDaoZhengGuideMissionAw); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					snap.AwardsClaimed++
				}
			}
			if gp.NowChapter > 0 && gp.IsGetChapterAward == 0 && len(gp.UnclaimedMissions) == 0 {
				if r, rErr := caller.Call(protocol.BuildDaoZhengGuideChapterAwardPacket(gp.NowChapter), protocol.ActionIDDaoZhengGuideChapterAw); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					snap.AwardsClaimed++
				}
			}
		}
	}

	// 4. 挑战成就面板 & 领奖 (893/11 -> 893/12)
	if cpResp, cErr := caller.Call(protocol.BuildDaoZhengChallengePanelPacket(), protocol.ActionIDDaoZhengChallengePanel); cErr == nil && cpResp != nil {
		if cp, pErr := protocol.ParseDaoZhengChallengePanel(cpResp.Payload); pErr == nil {
			for _, m := range cp.Missions {
				if m.IsGet {
					continue
				}
				meta, ok := protocol.XianYiChallengeMissions[m.MissionID]
				canClaim := m.Value > 0 && (!ok || meta.Value <= 0 || m.Value >= meta.Value)
				if canClaim {
					if r, rErr := caller.Call(protocol.BuildDaoZhengChallengeAwardPacket(m.MissionID), protocol.ActionIDDaoZhengChallengeAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
						snap.AwardsClaimed++
						slog.Info("仙弈道争挑战成就领取成功", "role_id", roleID, "mission_id", m.MissionID)
						continue
					}
				}
				snap.UnfinishedChallenge[m.MissionID] = true
			}
		}
	}

	// 5. 图鉴明细 & 图鉴奖励领奖 (893/13, 893/14 -> 893/15)
	if ciResp, ciErr := caller.Call(protocol.BuildDaoZhengCollectionInfoPacket(), protocol.ActionIDDaoZhengCollectionInfo); ciErr == nil && ciResp != nil {
		if ci, pErr := protocol.ParseDaoZhengCollectionInfo(ciResp.Payload); pErr == nil {
			snap.CollectedEnvs = ci.EnvIDs
			snap.CollectedStrategies = ci.StrategyIDs
		}
	}
	if caResp, caErr := caller.Call(protocol.BuildDaoZhengCollectionPanelPacket(), protocol.ActionIDDaoZhengCollectionPanel); caErr == nil && caResp != nil {
		if awards, pErr := protocol.ParseDaoZhengCollectionAwards(caResp.Payload); pErr == nil {
			for _, aw := range awards {
				if aw.IsGet {
					continue
				}
				// 检查是否达到对应收集档位（type 1=策略, type 2=环境）
				if aw.Value <= 0 {
					continue
				}
				if r, rErr := caller.Call(protocol.BuildDaoZhengCollectionAwardPacket(aw.AwardID), protocol.ActionIDDaoZhengCollectionAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					snap.AwardsClaimed++
					slog.Info("仙弈道争图鉴奖励领取成功", "role_id", roleID, "award_id", aw.AwardID)
				}
			}
		}
	}

	// 6. 秘籍天赋自动按优先级激活 (893/8 -> 893/9)
	snap.ActivatedSkillNodes = autoActivateSkillBook(ctx, caller, roleID, snap)
	return snap
}

func autoActivateSkillBook(ctx context.Context, caller *kit.Caller, roleID string, snap *OutsideSnapshot) int {
	sbResp, err := caller.Call(protocol.BuildDaoZhengSkillBookPanelPacket(), protocol.ActionIDDaoZhengSkillBookPanel)
	if err != nil || sbResp == nil {
		return 0
	}
	sb, pErr := protocol.ParseDaoZhengSkillBookPanel(sbResp.Payload)
	if pErr != nil {
		return 0
	}
	snap.SkillBook = sb

	// 拷贝一份节点列表按优先级排序
	nodes := make([]protocol.XianYiSkillBookNode, len(protocol.XianYiSkillBookNodes))
	copy(nodes, protocol.XianYiSkillBookNodes)
	sort.Slice(nodes, func(i, j int) bool {
		pi, pj := skillBookNodePriority(nodes[i]), skillBookNodePriority(nodes[j])
		if pi != pj {
			return pi > pj
		}
		return nodes[i].ID < nodes[j].ID
	})

	activated := 0
	blocked := make(map[int32]bool)
	// 多轮尝试以处理解锁父节点后新开放的子节点
	for pass := 0; pass < 8 && ctx.Err() == nil; pass++ {
		progressed := false
		for _, node := range nodes {
			if sb.ActiveNodes[node.ID] || blocked[node.ID] {
				continue
			}
			// 费用检查：常驻节点耗 CommonItemNum，赛季节点耗 SeasonItemNum
			have := sb.SeasonItemNum
			if node.BookType == 1 {
				have = sb.CommonItemNum
			}
			if have < node.Cost {
				continue
			}
			// 前置检查：至少有任意前置已激活（无前置时直接可点）；若服务端要求全前置会返回 NOT_ACTIVE_PRE(13)
			if len(node.Prereqs) > 0 {
				anyPre := false
				for _, pre := range node.Prereqs {
					if sb.ActiveNodes[pre] {
						anyPre = true
						break
					}
				}
				if !anyPre {
					continue
				}
			}
			resp, aErr := caller.Call(protocol.BuildDaoZhengSkillBookActivePacket(node.ID), protocol.ActionIDDaoZhengSkillBookActive)
			if aErr != nil || resp == nil || len(resp.Payload) < 1 {
				return activated
			}
			switch resp.Payload[0] {
			case protocol.DaoZhengSuccess:
				sb.ActiveNodes[node.ID] = true
				if node.BookType == 1 {
					sb.CommonItemNum -= node.Cost
				} else {
					sb.SeasonItemNum -= node.Cost
				}
				activated++
				progressed = true
				slog.Info("仙弈道争秘籍节点激活成功",
					"role_id", roleID,
					"node_id", node.ID,
					"book_type", node.BookType,
					"desc", node.Desc,
				)
			case protocol.DaoZhengAlreadyActive:
				sb.ActiveNodes[node.ID] = true
			case protocol.DaoZhengNotActivePre:
				// 当前仍缺前置，等其他前置激活后下轮再试
				continue
			case protocol.DaoZhengNotEnoughItem:
				if node.BookType == 1 {
					sb.CommonItemNum = 0
				} else {
					sb.SeasonItemNum = 0
				}
			default:
				blocked[node.ID] = true
			}
		}
		if !progressed {
			break
		}
	}
	return activated
}
