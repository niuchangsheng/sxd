package farming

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

const partnerExpTimeout = 5 * time.Second

// NewPartnerExpeditionRoutine 构造「伙伴出征挂机」例程 (Mod_PartnerExpedition_Base, Module 462, 主服, 纯 0 元宝)。
// 每 30 分钟巡检一次：
//  1. 领取已到期出征任务奖励 (462/3)
//  2. 领取已达标的累计积分宝箱 (462/4, 100/200/300/400/500)
//  3. 若当前在途任务 < max_go_on_count，自动挑选闲置伙伴派出空闲任务继续挂机 (462/1)
func NewPartnerExpeditionRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"partner_expedition",
		"farming",
		scheduler.ScheduleLoop,
		scheduler.PhasePriority(scheduler.PhaseStandard, -4),
		1*time.Hour,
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

			pResp, err := callPartnerExp(ctx, session, protocol.BuildPartnerExpeditionPanelPacket(), protocol.ActionIDPartnerExpeditionPanel)
			if err != nil || pResp == nil {
				scheduler.ReportNotOpen(ctx, "伙伴出征面板无回包（暂未开放）")
				return scheduler.NewCooldown(2*time.Hour, "伙伴出征面板暂不可用")
			}
			panel, err := protocol.ParsePartnerExpeditionPanel(pResp.Payload)
			if err != nil || (panel.MaxGoOnCount == 0 && len(panel.Missions) == 0) {
				scheduler.ReportNotOpen(ctx, "伙伴出征暂未开放")
				return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), "伙伴出征暂未开放")
			}

			var notes []string
			nowUnix := int32(time.Now().Unix())

			// 1. 领取所有已到期的出征奖励
			claimedMissions := 0
			for _, m := range panel.Missions {
				if m.IsGoOn == 1 && m.EndTime > 0 && m.EndTime <= nowUnix {
					rResp, rErr := callPartnerExp(ctx, session, protocol.BuildPartnerExpeditionGainGoOnAwardPacket(m.GridID), protocol.ActionIDPartnerExpeditionGainGoOnAward)
					if rErr == nil && rResp != nil && len(rResp.Payload) >= 1 && rResp.Payload[0] == protocol.PartnerExpeditionSuccess {
						claimedMissions++
						slog.Info("伙伴出征任务奖励领取成功", "role_id", roleID, "grid_id", m.GridID, "mission_id", m.MissionID)
					}
					time.Sleep(150 * time.Millisecond)
				}
			}
			if claimedMissions > 0 {
				notes = append(notes, fmt.Sprintf("领出征奖×%d", claimedMissions))
				// 重新拉取面板刷新积分与空闲任务槽
				if r2, e2 := callPartnerExp(ctx, session, protocol.BuildPartnerExpeditionPanelPacket(), protocol.ActionIDPartnerExpeditionPanel); e2 == nil && r2 != nil {
					if p2, pe2 := protocol.ParsePartnerExpeditionPanel(r2.Payload); pe2 == nil {
						panel = p2
					}
				}
			}

			// 2. 领取累计积分奖励 (100/200/300/400/500)
			claimedTotal := 0
			for _, cost := range protocol.PartnerExpeditionTotalAwardCosts {
				if panel.TotalScore < cost || panel.GainedTotalMap[cost] {
					continue
				}
				tResp, tErr := callPartnerExp(ctx, session, protocol.BuildPartnerExpeditionGainTotalAwardPacket(cost), protocol.ActionIDPartnerExpeditionGainTotalAward)
				if tErr == nil && tResp != nil && len(tResp.Payload) >= 1 && tResp.Payload[0] == protocol.PartnerExpeditionSuccess {
					claimedTotal++
					slog.Info("伙伴出征累计积分奖励领取成功", "role_id", roleID, "cost_num", cost, "total_score", panel.TotalScore)
				}
				time.Sleep(120 * time.Millisecond)
			}
			if claimedTotal > 0 {
				notes = append(notes, fmt.Sprintf("领积分箱×%d", claimedTotal))
			}

			// 3. 若有空闲出征名额，拉取角色伙伴列表并派遣闲置伙伴出发
			activeCount := int32(0)
			busyRoles := make(map[int32]bool)
			var idleMissions []protocol.PartnerExpeditionMission
			for _, m := range panel.Missions {
				if m.IsGoOn == 1 {
					activeCount++
					for _, prid := range m.PlayerRoleIDs {
						busyRoles[prid] = true
					}
				} else if m.GridID > 0 {
					idleMissions = append(idleMissions, m)
				}
			}

			dispatched := 0
			if activeCount < panel.MaxGoOnCount && len(idleMissions) > 0 {
				ps := session.GetPlayerState()
				if ps.PlayerID > 0 {
					rlResp, rlErr := callPartnerExp(ctx, session, protocol.BuildGetRoleListPacket(int32(ps.PlayerID)), protocol.ActionIDRoleGetRoleList)
					if rlErr == nil && rlResp != nil {
						if roleList, pErr := protocol.ParseRoleListResponse(rlResp.Payload); pErr == nil {
							var freePartners []int32
							for _, pr := range roleList.Roles {
								if pr.PlayerRoleID > 0 && pr.PlayerRoleID != roleList.MainPlayerRoleID && !busyRoles[pr.PlayerRoleID] {
									freePartners = append(freePartners, pr.PlayerRoleID)
								}
							}
							idx := 0
							for _, m := range idleMissions {
								if activeCount >= panel.MaxGoOnCount || idx >= len(freePartners) {
									break
								}
								// 每任务最多派 3 名闲置伙伴（或剩余全部闲置伙伴）
								end := idx + 3
								if end > len(freePartners) {
									end = len(freePartners)
								}
								chosen := freePartners[idx:end]
								pkt, bErr := protocol.BuildPartnerExpeditionGoOnPacket(m.GridID, chosen)
								if bErr != nil {
									continue
								}
								gResp, gErr := callPartnerExp(ctx, session, pkt, protocol.ActionIDPartnerExpeditionGoOn)
								if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.PartnerExpeditionSuccess {
									dispatched++
									activeCount++
									idx = end
									slog.Info("伙伴出征自动派遣成功", "role_id", roleID, "grid_id", m.GridID, "partners", len(chosen))
								}
								time.Sleep(150 * time.Millisecond)
							}
						}
					}
				}
			}
			if dispatched > 0 {
				notes = append(notes, fmt.Sprintf("新派出征×%d", dispatched))
				// 刷新一次面板以获取新派任务的精确 EndTime 倒计时
				if r3, e3 := callPartnerExp(ctx, session, protocol.BuildPartnerExpeditionPanelPacket(), protocol.ActionIDPartnerExpeditionPanel); e3 == nil && r3 != nil {
					if p3, pe3 := protocol.ParsePartnerExpeditionPanel(r3.Payload); pe3 == nil {
						panel = p3
					}
				}
			}

			if len(notes) > 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					Summary: fmt.Sprintf("%s（在途 %d/%d，积分 %d）", strings.Join(notes, "、"), activeCount, panel.MaxGoOnCount, panel.TotalScore),
				})
			} else {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					Summary: fmt.Sprintf("伙伴出征挂机中（在途 %d/%d，积分 %d）", activeCount, panel.MaxGoOnCount, panel.TotalScore),
				})
			}

			// 按最早到期在途出征任务的精确 EndTime 唤醒，避免 30 分钟频繁轮询打断仙弈。
			nowAfter := time.Now()
			nowAfterUnix := int32(nowAfter.Unix())
			var earliestEnd int32
			for _, m := range panel.Missions {
				if m.IsGoOn == 1 && m.EndTime > nowAfterUnix {
					if earliestEnd == 0 || m.EndTime < earliestEnd {
						earliestEnd = m.EndTime
					}
				}
			}
			if earliestEnd > 0 {
				wait := clampDuration(time.Duration(earliestEnd-nowAfterUnix+15)*time.Second, 5*time.Minute, 8*time.Hour)
				wakeAt := nowAfter.Add(wait)
				return scheduler.NewCooldownUntil(wakeAt, fmt.Sprintf("伙伴出征在途中，%s 到期领奖", wakeAt.Format("15:04")))
			}
			if activeCount == 0 {
				return scheduler.NewCooldown(2*time.Hour, "伙伴出征暂无可派任务")
			}
			return nil
		},
	)
}

func callPartnerExp(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, partnerExpTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}
