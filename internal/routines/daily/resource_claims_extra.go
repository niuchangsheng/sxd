package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const extraClaimTimeout = 4 * time.Second

// NewResourceClaimsExtraRoutine 构造「功法/天书/雇佣/仙弈道争免费领奖」聚合例程 (主服, 0 元宝)：
//  1. 功法领地 (Mod 657): 领里程碑奖励 (657/8) + 免费给好友功法点赞 (657/5→7)
//  2. 天书密卷 (Mod 596): 查询等级奖励并自动领取未领档位 (596/3→7)
//  3. 伙伴雇佣 (Mod 329): 领取伙伴被雇佣收益 (329/0→4)
//  4. 仙弈道争外围 (Mod 893): 领取周奖励(893/4)、等级奖励(893/2)、境界奖励(893/3)与指引任务/章节奖励(893/5→6/7)
func NewResourceClaimsExtraRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"resource_claims_extra",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -3),
		24*time.Hour,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}
			roleID := session.RoleID()
			var notes []string

			// 1. 功法领地：里程碑 + 好友点赞
			if note := claimGongfaFree(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 2. 天书密卷：等级免费奖励
			if note := claimSecretScrollFree(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 3. 伙伴雇佣：领取被雇佣收益
			if note := claimStHirePartnerAward(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 4. 仙弈道争外围：周奖/等级奖/境界奖/指引奖
			if note := claimDaoZhengFree(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 5. 炼丹炉收取已炼成丹药 (Mod 647, 不消耗元宝)
			if note := claimAlchemyStoveFree(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 6. 人间界 Boss 礼包免费领取 (Mod 530, 0 元宝)
			if note := claimHumanWorldBossGifts(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 7. 通用成就一键领奖 (Mod 649, 0 元宝)
			if note := claimCommonAchievements(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "已领取："+strings.Join(notes, "；"))
			} else {
				scheduler.ReportCompleted(ctx, "已巡检功法/天书/雇佣/仙弈道争（暂无待领免费奖励）")
			}
			return nil
		},
	)
}

func callExtra(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, extraClaimTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}

func claimGongfaFree(ctx context.Context, s *client.RoleSession, roleID string) string {
	var parts []string
	if mResp, err := callExtra(ctx, s, protocol.BuildGongfaMilestoneAwardPacket(), protocol.ActionIDGongfaMilestoneAward); err == nil && mResp != nil && len(mResp.Payload) >= 1 && mResp.Payload[0] == protocol.GongfaSuccess {
		slog.Info("功法领地里程碑免费领奖成功", "role_id", roleID)
		parts = append(parts, "功法里程碑")
	}
	if fResp, err := callExtra(ctx, s, protocol.BuildGongfaFriendListPacket(), protocol.ActionIDGongfaFriendList); err == nil && fResp != nil {
		if friends, pErr := protocol.ParseGongfaFriendList(fResp.Payload); pErr == nil && len(friends) > 0 {
			zans := 0
			for i := 0; i < len(friends) && i < 10 && zans < 5; i++ {
				f := friends[i]
				if f.PlayerID <= 0 {
					continue
				}
				zResp, zErr := callExtra(ctx, s, protocol.BuildGongfaZanFriendPacket(f.ServerName, f.PlayerID), protocol.ActionIDGongfaZanFriend)
				if zErr == nil && zResp != nil && len(zResp.Payload) >= 1 && zResp.Payload[0] == protocol.GongfaSuccess {
					zans++
				}
				time.Sleep(100 * time.Millisecond)
			}
			if zans > 0 {
				slog.Info("功法领地好友免费点赞成功", "role_id", roleID, "count", zans)
				parts = append(parts, fmt.Sprintf("功法点赞×%d", zans))
			}
		}
	}
	return strings.Join(parts, "、")
}

func claimSecretScrollFree(ctx context.Context, s *client.RoleSession, roleID string) string {
	resp, err := callExtra(ctx, s, protocol.BuildSecretScrollFaPacket(), protocol.ActionIDSecretScrollFa)
	if err != nil || resp == nil {
		return ""
	}
	hdr, err := protocol.ParseSecretScrollLevelAwardHeader(resp.Payload)
	if err != nil || hdr.Result != protocol.SecretScrollSuccess || hdr.CurLevel <= 0 {
		return ""
	}
	claimed := 0
	for lv := int32(1); lv <= hdr.CurLevel && lv <= 50; lv++ {
		if hdr.ClaimedSet[lv] {
			continue
		}
		aResp, aErr := callExtra(ctx, s, protocol.BuildSecretScrollGetLevelAwardPacket(lv), protocol.ActionIDSecretScrollLevelAward)
		if aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.SecretScrollSuccess {
			claimed++
			slog.Info("天书密卷等级免费奖领取成功", "role_id", roleID, "level", lv)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if claimed > 0 {
		return fmt.Sprintf("天书密卷等级奖×%d", claimed)
	}
	return ""
}

func claimStHirePartnerAward(ctx context.Context, s *client.RoleSession, roleID string) string {
	if _, err := callExtra(ctx, s, protocol.BuildStHirePartnerInfoPacket(), protocol.ActionIDStHirePartnerInfo); err != nil {
		return ""
	}
	resp, err := callExtra(ctx, s, protocol.BuildStHirePartnerAwardPacket(), protocol.ActionIDStHirePartnerAward)
	if err == nil && resp != nil && len(resp.Payload) >= 1 && resp.Payload[0] == protocol.StHirePartnerSuccess {
		slog.Info("伙伴雇佣收益领取成功", "role_id", roleID)
		return "伙伴雇佣收益"
	}
	return ""
}

func claimDaoZhengFree(ctx context.Context, s *client.RoleSession, roleID string) string {
	if _, err := callExtra(ctx, s, protocol.BuildDaoZhengGetStepPacket(), protocol.ActionIDDaoZhengGetStep); err != nil {
		return ""
	}
	var parts []string
	if mpResp, err := callExtra(ctx, s, protocol.BuildDaoZhengMainPanelPacket(), protocol.ActionIDDaoZhengMainPanel); err == nil && mpResp != nil {
		if mp, pErr := protocol.ParseDaoZhengMainPanel(mpResp.Payload); pErr == nil {
			if mp.MatchLevel > mp.GetAwardLevel {
				if r, rErr := callExtra(ctx, s, protocol.BuildDaoZhengLevelAwardPacket(), protocol.ActionIDDaoZhengLevelAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					slog.Info("仙弈道争等级奖领取成功", "role_id", roleID)
					parts = append(parts, "道争等级奖")
				}
			}
			if mp.WeekScore > 0 {
				if r, rErr := callExtra(ctx, s, protocol.BuildDaoZhengWeekAwardPacket(), protocol.ActionIDDaoZhengWeekAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					slog.Info("仙弈道争周奖励领取成功", "role_id", roleID)
					parts = append(parts, "道争周奖")
				}
			}
			jjClaimed := 0
			for id := int32(1); id <= mp.JingJieID && id <= 30; id++ {
				if mp.ClaimedJingJie[id] {
					continue
				}
				if r, rErr := callExtra(ctx, s, protocol.BuildDaoZhengJingJieAwardPacket(id), protocol.ActionIDDaoZhengJingJieAward); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					jjClaimed++
				}
				time.Sleep(100 * time.Millisecond)
			}
			if jjClaimed > 0 {
				slog.Info("仙弈道争境界奖领取成功", "role_id", roleID, "count", jjClaimed)
				parts = append(parts, fmt.Sprintf("道争境界奖×%d", jjClaimed))
			}
		}
	}

	if gpResp, err := callExtra(ctx, s, protocol.BuildDaoZhengGuidePanelPacket(), protocol.ActionIDDaoZhengGuidePanel); err == nil && gpResp != nil {
		if gp, pErr := protocol.ParseDaoZhengGuidePanel(gpResp.Payload); pErr == nil {
			mClaimed := 0
			for _, mid := range gp.UnclaimedMissions {
				if r, rErr := callExtra(ctx, s, protocol.BuildDaoZhengGuideMissionAwardPacket(mid), protocol.ActionIDDaoZhengGuideMissionAw); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					mClaimed++
				}
				time.Sleep(100 * time.Millisecond)
			}
			if mClaimed > 0 {
				slog.Info("仙弈道争指引任务奖领取成功", "role_id", roleID, "count", mClaimed)
				parts = append(parts, fmt.Sprintf("道争指引×%d", mClaimed))
			}
			if gp.NowChapter > 0 && gp.IsGetChapterAward == 0 {
				if r, rErr := callExtra(ctx, s, protocol.BuildDaoZhengGuideChapterAwardPacket(gp.NowChapter), protocol.ActionIDDaoZhengGuideChapterAw); rErr == nil && r != nil && len(r.Payload) >= 1 && r.Payload[0] == protocol.DaoZhengSuccess {
					slog.Info("仙弈道争章节奖领取成功", "role_id", roleID, "chapter", gp.NowChapter)
					parts = append(parts, "道争章节奖")
				}
			}
		}
	}
	return strings.Join(parts, "、")
}

func claimAlchemyStoveFree(ctx context.Context, s *client.RoleSession, roleID string) string {
	resp, err := callExtra(ctx, s, protocol.BuildAlchemyStovePanelPacket(), protocol.ActionIDAlchemyStovePanel)
	if err != nil || resp == nil {
		return ""
	}
	hdr, err := protocol.ParseAlchemyStoveHeader(resp.Payload)
	if err != nil || hdr.ResultCount <= 0 {
		return ""
	}
	gResp, gErr := callExtra(ctx, s, protocol.BuildAlchemyStoveGainAwardPacket(), protocol.ActionIDAlchemyStoveGainAward)
	if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.AlchemyStoveSuccess {
		slog.Info("炼丹炉收取已炼成丹药成功", "role_id", roleID, "result_count", hdr.ResultCount)
		return fmt.Sprintf("炼丹炉收丹×%d", hdr.ResultCount)
	}
	return ""
}

func claimHumanWorldBossGifts(ctx context.Context, s *client.RoleSession, roleID string) string {
	resp, err := callExtra(ctx, s, protocol.BuildHumanWorldBossGiftInfoPacket(), protocol.ActionIDHumanWorldBossGiftInfo)
	if err != nil || resp == nil {
		return ""
	}
	gifts, err := protocol.ParseHumanWorldBossGiftInfo(resp.Payload)
	if err != nil || len(gifts) == 0 {
		return ""
	}
	claimed := 0
	for _, g := range gifts {
		if g.BossID <= 0 || g.GiftID <= 0 || g.State != 1 {
			continue
		}
		cResp, cErr := callExtra(ctx, s, protocol.BuildHumanWorldBossGiftClaimPacket(g.BossID, g.GiftID), protocol.ActionIDHumanWorldBossGiftClaim)
		if cErr == nil && cResp != nil && len(cResp.Payload) >= 1 && cResp.Payload[0] == protocol.HumanWorldBossSuccess {
			claimed++
			slog.Info("人间界Boss礼包领取成功", "role_id", roleID, "boss_id", g.BossID, "gift_id", g.GiftID)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if claimed > 0 {
		return fmt.Sprintf("人间界Boss礼包×%d", claimed)
	}
	return ""
}

func claimCommonAchievements(ctx context.Context, s *client.RoleSession, roleID string) string {
	claimed := 0
	for group := int32(1); group <= 5; group++ {
		resp, err := callExtra(ctx, s, protocol.BuildCommonAchievementInfoPacket(group), protocol.ActionIDCommonAchievementInfo)
		if err != nil || resp == nil {
			continue
		}
		entries, pErr := protocol.ParseCommonAchievementInfo(resp.Payload)
		if pErr != nil || len(entries) == 0 {
			continue
		}
		for _, e := range entries {
			if e.ID <= 0 || e.State != 1 {
				continue
			}
			gResp, gErr := callExtra(ctx, s, protocol.BuildCommonAchievementGainPacket(e.ID), protocol.ActionIDCommonAchievementGain)
			if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.CommonAchievementSuccess {
				claimed++
				slog.Info("通用成就免费奖励领取成功", "role_id", roleID, "group", group, "achievement_id", e.ID)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if claimed > 0 {
		return fmt.Sprintf("通用成就×%d", claimed)
	}
	return ""
}
