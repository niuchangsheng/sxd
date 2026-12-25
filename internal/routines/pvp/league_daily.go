package pvp

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const leagueCallTimeout = 4 * time.Second

// NewLeagueDailyRoutine 构造「神仙/纪元联赛每日领奖与报名」例程 (Mod 716 + Mod 888, 主服, 0 元宝)。
func NewLeagueDailyRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"league_daily",
		"pvp",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -4),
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

			// 1. 神仙联赛 (Mod 716)
			if resp, err := callLeague(ctx, session, protocol.BuildImmortalLeaguePanelPacket(), protocol.ActionIDImmortalLeaguePanel); err == nil && resp != nil && len(resp.Payload) >= 1 && resp.Payload[0] == protocol.ImmortalLeagueSuccess {
				if aResp, aErr := callLeague(ctx, session, protocol.BuildImmortalLeagueApplyPacket(), protocol.ActionIDImmortalLeagueApply); aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.ImmortalLeagueSuccess {
					slog.Info("神仙联赛免费报名成功", "role_id", roleID)
					notes = append(notes, "神仙联赛已报名")
				}
				if dResp, dErr := callLeague(ctx, session, protocol.BuildImmortalLeagueDailyRewardPacket(), protocol.ActionIDImmortalLeagueDailyReward); dErr == nil && dResp != nil && len(dResp.Payload) >= 1 && dResp.Payload[0] == protocol.ImmortalLeagueSuccess {
					slog.Info("神仙联赛每日奖励领取成功", "role_id", roleID)
					notes = append(notes, "神仙联赛每日领奖")
				}
			}

			// 2. 纪元联赛 (Mod 888)
			if resp, err := callLeague(ctx, session, protocol.BuildEraImmortalLeaguePanelPacket(), protocol.ActionIDEraImmortalLeaguePanel); err == nil && resp != nil && len(resp.Payload) >= 1 && resp.Payload[0] == protocol.EraImmortalLeagueSuccess {
				if aResp, aErr := callLeague(ctx, session, protocol.BuildEraImmortalLeagueApplyPacket(), protocol.ActionIDEraImmortalLeagueApply); aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.EraImmortalLeagueSuccess {
					slog.Info("纪元联赛免费报名成功", "role_id", roleID)
					notes = append(notes, "纪元联赛已报名")
				}
				if dResp, dErr := callLeague(ctx, session, protocol.BuildEraImmortalLeagueDailyRewardPacket(), protocol.ActionIDEraImmortalLeagueDailyReward); dErr == nil && dResp != nil && len(dResp.Payload) >= 1 && dResp.Payload[0] == protocol.EraImmortalLeagueSuccess {
					slog.Info("纪元联赛每日奖励领取成功", "role_id", roleID)
					notes = append(notes, "纪元联赛每日领奖")
				}
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, strings.Join(notes, "；"))
			} else {
				scheduler.ReportCompleted(ctx, "已巡检神仙联赛与纪元联赛（今日奖励已领或非报名期）")
			}
			return nil
		},
	)
}

func callLeague(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, leagueCallTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}
