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

const emperorFieldTimeout = 5 * time.Second

// NewSeasonEmperorFieldRoutine 构造「纪元仙帝秘境挂机」例程 (Mod_SeasonEmperorField_Base, Module 824, 主服, 纯 0 元宝)。
// 自动收取挂机奖励 (824/14)、若未在修炼则申请最高等级开放秘境免费修炼 (824/5)、榜首自动免费赐福 (824/8)。
func NewSeasonEmperorFieldRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"season_emperor_field",
		"pvp",
		scheduler.ScheduleLoop,
		scheduler.PhasePriority(scheduler.PhaseStandard, -6),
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

			openResp, err := callEmperor(ctx, session, protocol.BuildEmperorFieldIsOpenPacket(), protocol.ActionIDEmperorFieldIsOpen)
			if err != nil || openResp == nil || len(openResp.Payload) < 4 {
				scheduler.ReportNotOpen(ctx, "纪元仙帝秘境无回包（暂未开放）")
				return nil
			}
			if openResp.Payload[0] == 0 && openResp.Payload[1] == 0 && openResp.Payload[2] == 0 && openResp.Payload[3] == 0 {
				scheduler.ReportNotOpen(ctx, "纪元仙帝秘境暂未开放")
				return nil
			}

			var notes []string
			// 1. 尝试收取挂机奖励 (824/14)
			if awResp, awErr := callEmperor(ctx, session, protocol.BuildEmperorFieldGetAwardPacket(), protocol.ActionIDEmperorFieldGetAward); awErr == nil && awResp != nil && len(awResp.Payload) >= 1 && awResp.Payload[0] == protocol.EmperorFieldSuccess {
				slog.Info("纪元仙帝秘境挂机奖励领取成功", "role_id", roleID)
				notes = append(notes, "领取秘境收益")
			}

			// 2. 查看秘境总览，若未在修炼则挑最高等级开放秘境申请免费挂机
			ovResp, ovErr := callEmperor(ctx, session, protocol.BuildEmperorFieldOverviewPacket(), protocol.ActionIDEmperorFieldOverview)
			if ovErr == nil && ovResp != nil {
				if ov, pErr := protocol.ParseEmperorFieldOverview(ovResp.Payload); pErr == nil {
					cultivating := false
					var best *protocol.EmperorFieldEntry
					for i := range ov.Fields {
						f := &ov.Fields[i]
						if f.IsCultivate != 0 {
							cultivating = true
							if ov.IsTop != 0 {
								if bResp, bErr := callEmperor(ctx, session, protocol.BuildEmperorFieldTopBlessPacket(f.FieldID), protocol.ActionIDEmperorFieldTopBless); bErr == nil && bResp != nil && len(bResp.Payload) >= 1 && bResp.Payload[0] == protocol.EmperorFieldSuccess {
									slog.Info("纪元仙帝秘境榜首免费赐福成功", "role_id", roleID, "field_id", f.FieldID)
									notes = append(notes, "榜首赐福")
								}
							}
						}
						if f.State == protocol.EmperorFieldStateOpen {
							if best == nil || f.Level > best.Level {
								best = f
							}
						}
					}
					if !cultivating && best != nil {
						apResp, apErr := callEmperor(ctx, session, protocol.BuildEmperorFieldApplyCultivatePacket(best.FieldID, ""), protocol.ActionIDEmperorFieldApplyCultivate)
						if apErr == nil && apResp != nil && len(apResp.Payload) >= 1 && apResp.Payload[0] == protocol.EmperorFieldSuccess {
							slog.Info("纪元仙帝秘境申请修炼成功", "role_id", roleID, "field_id", best.FieldID, "level", best.Level)
							notes = append(notes, fmt.Sprintf("申请Lv.%d秘境修炼", best.Level))
						}
					}
				}
			}

			if len(notes) > 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{Summary: strings.Join(notes, "、")})
			} else {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{Summary: "纪元仙帝秘境已巡检（修炼中或暂无可申请秘境）"})
			}
			return nil
		},
	)
}

func callEmperor(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, emperorFieldTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}
