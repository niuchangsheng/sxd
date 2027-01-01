package daily

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const naturalTreasureTimeout = 5 * time.Second

// NewNaturalTreasureRoutine 构造「先天至宝」灵根积分免费领奖例程 (Mod_NaturalTreasure_Base 585/3→4, 0 元宝)：
// 领取全部已达标且未领取的免费灵根积分档位。
func NewNaturalTreasureRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"natural_treasure",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -2),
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
			caller := kit.NewCaller(ctx, session, naturalTreasureTimeout)

			nResp, err := caller.Call(protocol.BuildNaturalTreasureScoreInfoPacket(), protocol.ActionIDNaturalTreasureScoreInfo)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if err != nil || nResp == nil {
				scheduler.ReportCompleted(ctx, "先天至宝已巡检（面板暂无返回）")
				return nil
			}
			info, pErr := protocol.ParseNaturalTreasureScoreInfo(nResp.Payload)
			if pErr != nil {
				scheduler.ReportCompleted(ctx, "先天至宝已巡检（暂无待领积分档）")
				return nil
			}

			claimed := 0
			for _, tier := range protocol.NaturalTreasureScoreTiers {
				if info.CurScore < tier.NeedScore || info.Gained[tier.ID] {
					continue
				}
				pkt, bErr := protocol.BuildNaturalTreasureScoreGainPacket(tier.ID)
				if bErr != nil {
					continue
				}
				gResp, gErr := caller.Call(pkt, protocol.ActionIDNaturalTreasureScoreGain)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.NaturalTreasureResultSuccess {
					claimed++
					slog.Info("先天至宝积分免费奖领取成功", "role_id", roleID, "tier_id", tier.ID, "score", info.CurScore)
				}
				time.Sleep(120 * time.Millisecond)
			}

			if claimed > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("已领取先天至宝灵根积分免费奖 ×%d（当前积分 %d）", claimed, info.CurScore))
			} else {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("先天至宝已巡检（当前积分 %d，暂无待领档位）", info.CurScore))
			}
			return nil
		},
	)
}
