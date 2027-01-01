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

// NewWorldFactionWarRoutine 构造「天下第一帮派战」免费报名与保底领奖例程 (Mod 49, 主服, 0 元宝)。
func NewWorldFactionWarRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"world_faction_war",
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
			note := runWorldFactionWarFree(ctx, session, session.RoleID())
			if note != "" {
				scheduler.ReportCompleted(ctx, note)
			} else {
				scheduler.ReportCompleted(ctx, "已巡检天下第一帮派战（非报名期且暂无待领奖）")
			}
			return nil
		},
	)
}

// NewStUnionWarRoutine 构造「仙盟战报名」例程 (Mod 181, 仙界跨服, 0 元宝)。
func NewStUnionWarRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"st_union_war",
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
			cross, err := session.OpenCrossServerSession(ctx)
			if err != nil || cross == nil {
				return scheduler.NewCooldown(30*time.Minute, "仙界跨服会话不可用")
			}
			defer cross.Close()
			if note := runStUnionWarSignUp(ctx, cross, session.RoleID()); note != "" {
				scheduler.ReportCompleted(ctx, note)
			} else {
				scheduler.ReportCompleted(ctx, "已巡检仙盟战（非报名期或已报名）")
			}
			return nil
		},
	)
}

// NewSaUnionWarRoutine 构造「圣盟战自动报名」例程 (Mod 423, 圣域跨服, 0 元宝)。
func NewSaUnionWarRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"sa_union_war",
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
			saint, err := session.OpenSaintAreaSession(ctx)
			if err != nil || saint == nil {
				return scheduler.ErrConditionNotMet
			}
			defer saint.Close()
			if note := runSaUnionWarSignUp(ctx, saint, session.RoleID()); note != "" {
				scheduler.ReportCompleted(ctx, note)
			} else {
				scheduler.ReportCompleted(ctx, "已巡检圣盟战（自动报名已开启且暂无待报名）")
			}
			return nil
		},
	)
}

// NewCrossServerWarRoutine 构造「跨服仙界战报名」例程 (Mod 507, 仙界跨服, 0 元宝)。
func NewCrossServerWarRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"cross_server_war",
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
			cross, err := session.OpenCrossServerSession(ctx)
			if err != nil || cross == nil {
				return scheduler.NewCooldown(30*time.Minute, "仙界跨服会话不可用")
			}
			defer cross.Close()
			if note := runNewServerWarApply(ctx, cross, session.RoleID()); note != "" {
				scheduler.ReportCompleted(ctx, note)
			} else {
				scheduler.ReportCompleted(ctx, "已巡检跨服仙界战（非报名期或已报名）")
			}
			return nil
		},
	)
}

// NewShanhaiRelicRoutine 构造「山海遗迹每日领奖」例程 (Mod 467, 仙界跨服, 0 元宝)。
func NewShanhaiRelicRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"shanhai_relic",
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
			cross, err := session.OpenCrossServerSession(ctx)
			if err != nil || cross == nil {
				return scheduler.NewCooldown(30*time.Minute, "仙界跨服会话不可用")
			}
			defer cross.Close()
			if note := runStShanhaiRelicDaily(ctx, cross, session.RoleID()); note != "" {
				scheduler.ReportCompleted(ctx, note)
			} else {
				scheduler.ReportCompleted(ctx, "已巡检山海遗迹（今日奖励已领或未开放）")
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
