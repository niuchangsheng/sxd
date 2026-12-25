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

const warCallTimeout = 4 * time.Second

// NewWarSignupAwardsRoutine 构造「跨服与仙盟战免费报名领奖」例程：
// 覆盖 5 大零元宝保底参与/领奖入口（自动按主服/跨服仙界/圣域路由）：
//  1. 圣盟战 (Mod 423, 圣域): 开启自动报名 (423/17) + 报名期免费报名 (423/2)
//  2. 仙盟战 (Mod 181, 仙界跨服): 报名期免费报名 (181/2)
//  3. 天下第一帮派战 (Mod 49, 主服): 报名期免费报名 (49/5) + 领取保底奖励 (49/13-14)
//  4. 跨服仙界战 (Mod 507, 仙界跨服): 报名期免费报名 (507/5)
//  5. 山海遗迹 (Mod 467, 仙界跨服): 活动开放期领取每日免费宝库奖励 (467/26)
func NewWarSignupAwardsRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"war_signup_awards",
		"pvp",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -6),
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

			// 1. 主服：天下第一帮派战 (Mod 49) 报名 + 领奖
			if note := runWorldFactionWarFree(ctx, session, roleID); note != "" {
				notes = append(notes, note)
			}

			// 2. 仙界跨服：仙盟战 (181) + 跨服仙界战 (507) + 山海遗迹每日领奖 (467)
			if cross, err := session.OpenCrossServerSession(ctx); err == nil && cross != nil {
				defer cross.Close()
				if note := runStUnionWarSignUp(ctx, cross, roleID); note != "" {
					notes = append(notes, note)
				}
				if note := runNewServerWarApply(ctx, cross, roleID); note != "" {
					notes = append(notes, note)
				}
				if note := runStShanhaiRelicDaily(ctx, cross, roleID); note != "" {
					notes = append(notes, note)
				}
			}

			// 3. 圣域跨服：圣盟战 (423) 自动报名 + 报名
			if saint, err := session.OpenSaintAreaSession(ctx); err == nil && saint != nil {
				defer saint.Close()
				if note := runSaUnionWarSignUp(ctx, saint, roleID); note != "" {
					notes = append(notes, note)
				}
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, strings.Join(notes, "；"))
			} else {
				scheduler.ReportCompleted(ctx, "已巡检圣盟战/仙盟战/天下第一帮派战/跨服仙界战/山海遗迹（暂无可报名或待领奖）")
			}
			return nil
		},
	)
}

func callWithTimeout(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, warCallTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}

func runWorldFactionWarFree(ctx context.Context, session *client.RoleSession, roleID string) string {
	var actions []string

	stepResp, err := callWithTimeout(ctx, session, protocol.BuildWorldFactionWarStepPacket(), protocol.ActionIDWorldFactionWarStep)
	if err == nil && stepResp != nil {
		if hdr, pErr := protocol.ParseWorldFactionWarStepHeader(stepResp.Payload); pErr == nil {
			if hdr.RaceStep == protocol.WorldFactionWarStepSignUp && hdr.IsCanSignUp == 1 {
				signResp, sErr := callWithTimeout(ctx, session, protocol.BuildWorldFactionWarSignUpPacket(), protocol.ActionIDWorldFactionWarSignUp)
				if sErr == nil && signResp != nil && len(signResp.Payload) >= 1 && signResp.Payload[0] == protocol.WorldFactionWarSuccess {
					slog.Info("天下第一帮派战免费报名成功", "role_id", roleID)
					actions = append(actions, "天下第一帮派战已报名")
				}
			}
		}
	}

	awardResp, err := callWithTimeout(ctx, session, protocol.BuildWorldFactionWarAwardInfoPacket(), protocol.ActionIDWorldFactionWarAwardInfo)
	if err == nil && awardResp != nil {
		if fields, pErr := protocol.ParseWorldFactionWarAwardInfo(awardResp.Payload); pErr == nil && len(fields) >= 3 {
			if fields[0] > 0 && fields[1] > 0 && fields[2] == 0 {
				recResp, rErr := callWithTimeout(ctx, session, protocol.BuildWorldFactionWarReceiveAwardPacket(1), protocol.ActionIDWorldFactionWarReceiveAward)
				if rErr == nil && recResp != nil && len(recResp.Payload) >= 1 && recResp.Payload[0] == protocol.WorldFactionWarSuccess {
					slog.Info("天下第一帮派战奖励领取成功", "role_id", roleID)
					actions = append(actions, "天下第一帮派战领奖")
				}
			}
		}
	}

	return strings.Join(actions, "、")
}

func runStUnionWarSignUp(ctx context.Context, cross *client.RoleSession, roleID string) string {
	stResp, err := callWithTimeout(ctx, cross, protocol.BuildStUnionWarGetStatusPacket(), protocol.ActionIDStUnionWarGetStatus)
	if err != nil || stResp == nil || len(stResp.Payload) < 1 || stResp.Payload[0] != protocol.StUnionWarStatusSignUp {
		return ""
	}
	sResp, err := callWithTimeout(ctx, cross, protocol.BuildStUnionWarSignUpPacket(), protocol.ActionIDStUnionWarSignUp)
	if err == nil && sResp != nil && len(sResp.Payload) >= 1 && sResp.Payload[0] == protocol.StUnionWarActionOK {
		slog.Info("仙盟战免费报名成功", "role_id", roleID)
		return "仙盟战已报名"
	}
	return ""
}

func runNewServerWarApply(ctx context.Context, cross *client.RoleSession, roleID string) string {
	stepResp, err := callWithTimeout(ctx, cross, protocol.BuildNewServerWarStepPacket(), protocol.ActionIDNewServerWarStep)
	if err != nil || stepResp == nil || len(stepResp.Payload) < 8 {
		return ""
	}
	aResp, err := callWithTimeout(ctx, cross, protocol.BuildNewServerWarApplyPacket(), protocol.ActionIDNewServerWarApply)
	if err == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.NewServerWarSuccess {
		slog.Info("跨服仙界战免费报名成功", "role_id", roleID)
		return "跨服仙界战已报名"
	}
	return ""
}

func runStShanhaiRelicDaily(ctx context.Context, cross *client.RoleSession, roleID string) string {
	stResp, err := callWithTimeout(ctx, cross, protocol.BuildStShanhaiRelicStatePacket(), protocol.ActionIDStShanhaiRelicState)
	if err != nil || stResp == nil || len(stResp.Payload) < 1 || stResp.Payload[0] == protocol.StShanhaiRelicStateNone {
		return ""
	}
	trResp, err := callWithTimeout(ctx, cross, protocol.BuildStShanhaiRelicTreasuryPacket(), protocol.ActionIDStShanhaiRelicTreasury)
	if err != nil || trResp == nil {
		return ""
	}
	resCode, dailyFlag, err := protocol.ParseStShanhaiRelicTreasuryHeader(trResp.Payload)
	if err != nil || resCode != protocol.StShanhaiRelicSuccess || dailyFlag != 0 {
		return ""
	}
	awResp, err := callWithTimeout(ctx, cross, protocol.BuildStShanhaiRelicGetDailyAwardPacket(), protocol.ActionIDStShanhaiRelicGetDailyAward)
	if err == nil && awResp != nil && len(awResp.Payload) >= 1 && awResp.Payload[0] == protocol.StShanhaiRelicSuccess {
		slog.Info("山海遗迹每日免费奖励领取成功", "role_id", roleID)
		return "山海遗迹每日领奖"
	}
	return ""
}

func runSaUnionWarSignUp(ctx context.Context, saint *client.RoleSession, roleID string) string {
	var actions []string
	psResp, err := callWithTimeout(ctx, saint, protocol.BuildSaUnionWarPlayerStatusPacket(), protocol.ActionIDSaUnionWarPlayerStatus)
	if err == nil && psResp != nil {
		if ps, pErr := protocol.ParseSaUnionWarPlayerStatus(psResp.Payload); pErr == nil && ps.AutoSignFlag == 0 {
			aResp, aErr := callWithTimeout(ctx, saint, protocol.BuildSaUnionWarSetAutoSignPacket(1), protocol.ActionIDSaUnionWarAutoSign)
			if aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.SaUnionWarSuccess {
				slog.Info("圣盟战已开启自动报名", "role_id", roleID)
				actions = append(actions, "圣盟战开启自动报名")
			}
		}
	}

	stResp, err := callWithTimeout(ctx, saint, protocol.BuildSaUnionWarGetStatusPacket(), protocol.ActionIDSaUnionWarGetStatus)
	if err == nil && stResp != nil && len(stResp.Payload) >= 1 && stResp.Payload[0] == protocol.SaUnionWarStatusSignUp {
		sResp, sErr := callWithTimeout(ctx, saint, protocol.BuildSaUnionWarSignUpPacket(), protocol.ActionIDSaUnionWarSignUp)
		if sErr == nil && sResp != nil && len(sResp.Payload) >= 1 && (sResp.Payload[0] == protocol.SaUnionWarActionOK || sResp.Payload[0] == protocol.SaUnionWarSuccess) {
			slog.Info("圣盟战免费报名成功", "role_id", roleID)
			actions = append(actions, "圣盟战已报名")
		}
	}
	return strings.Join(actions, "、")
}
