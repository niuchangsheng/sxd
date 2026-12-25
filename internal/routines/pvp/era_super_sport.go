package pvp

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

const (
	eraSportCallTimeout = 5 * time.Second
	eraSportMaxFights   = 15
)

// NewEraSuperSportRoutine 构造「纪元竞技场免费挑战与点赞」例程 (Mod 876, 主服, 0 元宝)。
// 绝不调用 buy_fight_num (876/3)，仅消耗每日免费挑战次数 + 免费点赞前 3 名领奖。
func NewEraSuperSportRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"era_super_sport",
		"pvp",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -5),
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

			openResp, err := callEraSport(ctx, session, protocol.BuildEraSuperSportIsOpenPacket(), protocol.ActionIDEraSuperSportIsOpen)
			if err != nil || openResp == nil {
				scheduler.ReportNotOpen(ctx, "纪元竞技场无回包（暂未开放）")
				return nil
			}
			st, err := protocol.ParseEraSuperSportOpenStatus(openResp.Payload)
			if err != nil || st.OpenFlag == 0 {
				scheduler.ReportNotOpen(ctx, "纪元竞技场暂未开放")
				return nil
			}

			var notes []string

			// 1. 免费点赞前三名领奖励 (876/5 -> 876/10)
			if showResp, sErr := callEraSport(ctx, session, protocol.BuildEraSuperSportShowPanelPacket(), protocol.ActionIDEraSuperSportShowPanel); sErr == nil && showResp != nil {
				liked := 0
				for rank := int32(1); rank <= 3; rank++ {
					lResp, lErr := callEraSport(ctx, session, protocol.BuildEraSuperSportLikeTop3Packet(rank), protocol.ActionIDEraSuperSportLikeTop3)
					if lErr == nil && lResp != nil && len(lResp.Payload) >= 1 && lResp.Payload[0] == protocol.EraSuperSportSuccess {
						liked++
					}
					time.Sleep(120 * time.Millisecond)
				}
				if liked > 0 {
					slog.Info("纪元竞技场前3名免费点赞领奖成功", "role_id", roleID, "liked", liked)
					notes = append(notes, fmt.Sprintf("免费点赞×%d", liked))
				}
			}

			// 2. 仅在战斗开放期 (st.IsFight != 0) 消耗每日免费挑战次数 (绝不买次数)
			fights := 0
			if st.IsFight != 0 {
				for i := 0; i < eraSportMaxFights; i++ {
					pResp, pErr := callEraSport(ctx, session, protocol.BuildEraSuperSportMainPanelPacket(), protocol.ActionIDEraSuperSportMainPanel)
					if pErr != nil || pResp == nil {
						break
					}
					panel, parseErr := protocol.ParseEraSuperSportMainPanel(pResp.Payload)
					if parseErr != nil || panel.RestFightNum <= 0 || len(panel.Opps) == 0 {
						break
					}
					// 优先挑纪元等级最低、排名数字最大的软柿子对手
					best := panel.Opps[0]
					for _, opp := range panel.Opps[1:] {
						if opp.EraLevel < best.EraLevel || (opp.EraLevel == best.EraLevel && opp.Rank > best.Rank) {
							best = opp
						}
					}
					fResp, fErr := callEraSport(ctx, session, protocol.BuildEraSuperSportFightPacket(best.OppID), protocol.ActionIDEraSuperSportFight)
					if fErr != nil || fResp == nil || len(fResp.Payload) < 1 {
						break
					}
					if fResp.Payload[0] != protocol.EraSuperSportSuccess {
						slog.Info("纪元竞技场挑战中止", "role_id", roleID, "opp_id", best.OppID, "target_rank", best.Rank, "target_era_lv", best.EraLevel, "result_code", fResp.Payload[0])
						break
					}
					fights++
					slog.Info("纪元竞技场免费挑战成功", "role_id", roleID, "opp_id", best.OppID, "target_rank", best.Rank, "target_era_lv", best.EraLevel, "rest_before", panel.RestFightNum)
					time.Sleep(300 * time.Millisecond)
				}
			}
			if fights > 0 {
				notes = append(notes, fmt.Sprintf("免费挑战 %d 场", fights))
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "纪元竞技场今日免费挑战与点赞已全部完成")
			}
			return nil
		},
	)
}

func callEraSport(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, eraSportCallTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}
