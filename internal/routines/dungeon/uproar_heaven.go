package dungeon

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

const uproarHeavenTimeout = 5 * time.Second

// NewUproarHeavenRoutine 构造「大闹天宫免费推关领奖」例程 (Mod_UproarHeaven_Base, Module 78, 主服, 纯 0 元宝)。
func NewUproarHeavenRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"uproar_heaven",
		"dungeon",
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

			pCtx, pCancel := context.WithTimeout(ctx, uproarHeavenTimeout)
			pResp, err := session.Call(pCtx, protocol.BuildUproarHeavenPalaceInfoPacket(), protocol.ActionIDUproarHeavenPalaceInfo)
			pCancel()
			if err != nil || pResp == nil {
				scheduler.ReportNotOpen(ctx, "大闹天宫面板无回包（暂未开放或已终结）")
				return nil
			}
			palaces, err := protocol.ParseUproarHeavenPalaceInfo(pResp.Payload)
			if err != nil || len(palaces) == 0 {
				scheduler.ReportNotOpen(ctx, "大闹天宫暂未开放")
				return nil
			}

			var notes []string
			fought := 0
			claimed := 0
			for _, pal := range palaces {
				if !pal.Open {
					continue
				}
				// 1. 若已通关尝试领奖 (78/3)
				if pal.Pass {
					aCtx, aCancel := context.WithTimeout(ctx, uproarHeavenTimeout)
					aResp, aErr := session.Call(aCtx, protocol.BuildUproarHeavenReceiveAwardPacket(pal.LevelID), protocol.ActionIDUproarHeavenReceiveAward)
					aCancel()
					if aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.UproarHeavenSuccess {
						claimed++
						slog.Info("大闹天宫宫殿奖励领取成功", "role_id", roleID, "level_id", pal.LevelID)
					}
					time.Sleep(120 * time.Millisecond)
					continue
				}
				// 2. 若未通关且可挑战，尝试免费推进 (78/2)
				if pal.CanFight && !pal.WarFail && fought < 5 {
					fCtx, fCancel := context.WithTimeout(ctx, uproarHeavenTimeout)
					fResp, fErr := session.Call(fCtx, protocol.BuildUproarHeavenFightPacket(pal.LevelID, 1), protocol.ActionIDUproarHeavenFight)
					fCancel()
					if fErr == nil && fResp != nil && len(fResp.Payload) >= 1 && fResp.Payload[0] == protocol.UproarHeavenSuccess {
						fought++
						slog.Info("大闹天宫免费挑战成功", "role_id", roleID, "level_id", pal.LevelID)
					}
					time.Sleep(250 * time.Millisecond)
				}
			}

			if fought > 0 {
				notes = append(notes, fmt.Sprintf("挑战×%d", fought))
			}
			if claimed > 0 {
				notes = append(notes, fmt.Sprintf("领奖×%d", claimed))
			}
			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "大闹天宫："+strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "大闹天宫已巡检完毕（暂无新可打关卡或待领奖）")
			}
			return nil
		},
	)
}
