// Package xianyi 实现「仙弈道争」全闭环自动化：
//   - 外围收益自动化 (Mod 893)：秘籍天赋按优先级拓扑激活 + 周/等级/境界/指引/挑战/图鉴全领奖
//   - 局内自走棋 AI 决策引擎 (Mod 892)：断点续局、经济与利息管理、多体系自适应阵容、装备合成与拆卸换装、站位优化
//   - 目标驱动收益最大化：周积分 10,000 速满 + 境界冲分 + 图鉴收集 + 29 项挑战定向追梦（全程 0 元宝）
package xianyi

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
)

// OutsideSnapshot 汇总 Mod 893 局外完整快照，供目标规划与图鉴/成就追踪使用。
type OutsideSnapshot struct {
	StepQueried         bool // 893/0 get_step 是否成功收到服务端回包（区分网络超时与真正未开季）
	SeasonActive        bool
	Main                *protocol.DaoZhengMainPanel
	SkillBook           *protocol.DaoZhengSkillBookPanel
	CollectedEnvs       map[int32]bool
	CollectedStrategies map[int32]bool
	UnfinishedChallenge  map[int32]bool // mission_id -> true
	GuideChapter         int32
	GuidePendingMissions map[int32]bool // 未完成的指南任务 ID
	ActivatedSkillNodes  int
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
	// 常驻 15 节点 (BookType==1, 指南任务提供 260 点 item 11301 = 13/15 节点)：
	// N1~N8 激活后，第一时间沿 N11(开局+1灵材) -> N14(回气+3) -> N15(每回合回2血=+60血/局!) 直冲核心质变节点！
	case 1: // 环境刷新+1
		return base + 99
	case 5: // 阶段1/2首领各送1灵材
		return base + 98
	case 8: // 初始气势+10/能量+5
		return base + 97
	case 11: // 开局1随机灵材（前置 N8，解锁 N14）
		return base + 96
	case 14: // 回合气势恢复+3（前置 N11，解锁 N15！）
		return base + 95
	case 15: // 每回合回2血（整局+60血，保S/容错第一神器！）
		return base + 94
	case 10: // 0连胜仍得1金（解锁 N13 减伤+5%）
		return base + 91
	case 13: // 全体伤害减免+5%
		return base + 90
	case 9: // 策略各独立刷新1次（解锁 N12 增伤+5%）
		return base + 88
	case 12: // 全体伤害加成+5%
		return base + 87

	// 赛季秘籍 (BookType==2, Lv.100 最多 545 点 = 27/39 节点)：
	// 第一优先级：14 节点最短主干直冲 N54「坚毅不倒」(280点，免死回1血，整局多一条命！)
	// 按拓扑顺序 220->207 递减，保证单轮顺序打通主干且绝不被旁支抢点！
	case 16: // 首领>=7回合回20血
		return base + 220
	case 17: // 三攻+3%
		return base + 219
	case 20: // 每阶段开始+2/4/6金
		return base + 218
	case 24: // 防御概率+25
		return base + 217
	case 27: // 三攻+3%
		return base + 216
	case 30: // 血量首次<=50得5金
		return base + 215
	case 31: // 三攻+3%
		return base + 214
	case 34: // 阶段3首领>=7回合回30血
		return base + 213
	case 38: // 伤害减免+2%
		return base + 212
	case 41: // 攻击概率+25
		return base + 211
	case 44: // 阶段2开始+1重铸器
		return base + 210
	case 48: // 生命上限+3%
		return base + 209
	case 51: // 三防+3%
		return base + 208
	case 54: // 坚毅不倒：致命伤恢复至1血（每局1次！）
		return base + 207

	// 第二优先级：剩余 13 节点 (260点) 精准拿满全部 3 个「初始气势+10」(N52/N26/N39) + 增伤/减伤/回气！
	case 52: // 初始气势+10/能量+5（主干 N48 已直接解锁，仅需20点！）
		return base + 185
	case 45: // 伤害加成+2%（前置 N44）
		return base + 180
	case 47: // 三攻+3%（前置 N45）
		return base + 179
	case 46: // 伤害减免+2%（前置 N44）
		return base + 175
	case 49: // 攻击概率+25（前置 N46）
		return base + 174
	case 53: // 回合气势恢复+1（前置 N49）
		return base + 173
	case 21: // 伤害加成+2%（前置 N20）
		return base + 170
	case 23: // 攻击概率+25（前置 N21）
		return base + 169
	case 26: // 初始气势+10/能量+5（前置 N23）
		return base + 168
	case 22: // 伤害减免+2%（前置 N20）
		return base + 165
	case 25: // 回合气势恢复+1（前置 N22）
		return base + 164
	case 36: // 防御概率+25（前置 N34）
		return base + 160
	case 39: // 初始气势+10/能量+5（前置 N36）
		return base + 159
	case 43: // 回合气势恢复+1（前置 N39）
		return base + 155
	case 35: // 攻击概率+25（前置 N34）
		return base + 150
	case 37: // 伤害加成+2%（前置 N35）
		return base + 149
	case 40: // 回合气势恢复+1（前置 N37）
		return base + 148
	default:
		return base + 50 - int(n.ID%50)
	}
}

// SyncOutsideAndClaimAll 同步 Mod 893 局外状态，自动激活秘籍天赋并领取所有可领免费奖励。
func SyncOutsideAndClaimAll(ctx context.Context, caller *kit.Caller, roleID string) *OutsideSnapshot {
	snap := &OutsideSnapshot{
		CollectedEnvs:       make(map[int32]bool),
		CollectedStrategies: make(map[int32]bool),
		UnfinishedChallenge:  make(map[int32]bool),
		GuidePendingMissions: make(map[int32]bool),
	}

	// 1. 查询活动阶段 893/0 get_step
	stepResp, err := caller.Call(protocol.BuildDaoZhengGetStepPacket(), protocol.ActionIDDaoZhengGetStep)
	if err != nil || stepResp == nil {
		return snap
	}
	snap.StepQueried = true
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

	// 3. 指引任务/章节奖励 (893/5 -> 893/6, 893/7)，每章完成后送 100 常驻秘籍点 (item 3345)！
	for guidePass := 0; guidePass < 2 && ctx.Err() == nil; guidePass++ {
		gpResp, gErr := caller.Call(protocol.BuildDaoZhengGuidePanelPacket(), protocol.ActionIDDaoZhengGuidePanel)
		if gErr != nil || gpResp == nil {
			break
		}
		gp, pErr := protocol.ParseDaoZhengGuidePanel(gpResp.Payload)
		if pErr != nil {
			break
		}
		claimedThisPass := 0
		for _, mid := range gp.UnclaimedMissions {
			if r, rErr := caller.Call(protocol.BuildDaoZhengGuideMissionAwardPacket(mid), protocol.ActionIDDaoZhengGuideMissionAw); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
				snap.AwardsClaimed++
				claimedThisPass++
				slog.Info("仙弈道争指南任务奖励领取成功", "role_id", roleID, "chapter", gp.NowChapter, "mission_id", mid)
			}
		}
		chapterAdvanced := false
		if gp.NowChapter > 0 && gp.IsGetChapterAward == 0 {
			if r, rErr := caller.Call(protocol.BuildDaoZhengGuideChapterAwardPacket(gp.NowChapter), protocol.ActionIDDaoZhengGuideChapterAw); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
				snap.AwardsClaimed++
				chapterAdvanced = true
				slog.Info("仙弈道争指南章节大奖领取成功(+100常驻秘籍点)", "role_id", roleID, "chapter", gp.NowChapter)
			}
		}
		if !chapterAdvanced && claimedThisPass == 0 {
			snap.GuideChapter = gp.NowChapter
			if gp.NowChapter > 0 && gp.IsGetChapterAward == 0 {
				var pending []string
				for _, m := range gp.Missions {
					if m.IsGet == 0 {
						pending = append(pending, fmt.Sprintf("%d:%d", m.MissionID, m.Value))
						snap.GuidePendingMissions[m.MissionID] = true
					}
				}
				slog.Info("仙弈道争指南进度", "role_id", roleID, "chapter", gp.NowChapter, "pending_missions", pending)
			}
			break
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

	// 赛季秘籍智能免费重置 (893/10, 0元宝)：
	// 若赛季总点数 >= 280 (足够沿 14 节点最短主干直达 N54「坚毅不倒」) 但 N54 尚未激活，
	// 立即免费重置赛季节点并按「N54主干 + 3个初始气势+10」最优路线重新激活！
	activeSeasonPts := int32(0)
	for _, node := range protocol.XianYiSkillBookNodes {
		if node.BookType == 2 && sb.ActiveNodes[node.ID] {
			activeSeasonPts += node.Cost
		}
	}
	totalSeasonBudget := activeSeasonPts + sb.SeasonItemNum
	if !sb.ActiveNodes[54] && activeSeasonPts > 0 && totalSeasonBudget >= 280 {
		if rResp, rErr := caller.Call(protocol.BuildDaoZhengSkillBookResetPacket(), protocol.ActionIDDaoZhengSkillBookReset); rErr == nil && rResp != nil && len(rResp.Payload) >= 1 && rResp.Payload[0] == protocol.DaoZhengSuccess {
			slog.Info("仙弈道争赛季秘籍免费重置成功，重点 N54 坚毅不倒最优路线",
				"role_id", roleID,
				"active_season_pts", activeSeasonPts,
				"season_budget", totalSeasonBudget,
			)
			if sb2Resp, err2 := caller.Call(protocol.BuildDaoZhengSkillBookPanelPacket(), protocol.ActionIDDaoZhengSkillBookPanel); err2 == nil && sb2Resp != nil {
				if sb2, pErr2 := protocol.ParseDaoZhengSkillBookPanel(sb2Resp.Payload); pErr2 == nil {
					sb = sb2
					snap.SkillBook = sb2
				}
			}
		}
	}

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
	// 多轮尝试以处理解锁父节点后新开放的子节点（N16->N54 最短主干 14 跳，给足 20 轮）
	for pass := 0; pass < 20 && ctx.Err() == nil; pass++ {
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
	permCnt, seasonCnt := 0, 0
	for nid, on := range sb.ActiveNodes {
		if !on {
			continue
		}
		if nid <= 15 {
			permCnt++
		} else {
			seasonCnt++
		}
	}
	if activated > 0 {
		slog.Info("仙弈道争秘籍点亮汇总",
			"role_id", roleID,
			"activated", activated,
			"perm_nodes", permCnt,
			"season_nodes", seasonCnt,
			"has_n54", sb.ActiveNodes[54],
			"common_left", sb.CommonItemNum,
			"season_left", sb.SeasonItemNum,
		)
	}
	return activated
}
