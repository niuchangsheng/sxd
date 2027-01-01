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

const humanWorldBossGiftTimeout = 4 * time.Second

// NewHumanWorldBossGiftRoutine 构造「人间界 Boss 礼包」免费领取例程 (Mod 530, 0 元宝)：
// 查询人间界 Boss 免费礼包列表并自动领取全部可领礼包 (530/6→7)。
func NewHumanWorldBossGiftRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"human_world_boss_gift",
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
			caller := kit.NewCaller(ctx, session, humanWorldBossGiftTimeout)

			resp, err := caller.Call(protocol.BuildHumanWorldBossGiftInfoPacket(), protocol.ActionIDHumanWorldBossGiftInfo)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if err != nil || resp == nil {
				scheduler.ReportCompleted(ctx, "人间界 Boss 礼包已巡检（暂无返回）")
				return nil
			}
			gifts, pErr := protocol.ParseHumanWorldBossGiftInfo(resp.Payload)
			if pErr != nil || len(gifts) == 0 {
				scheduler.ReportCompleted(ctx, "人间界 Boss 礼包已巡检（暂无待领礼包）")
				return nil
			}

			claimed := 0
			for _, g := range gifts {
				if g.BossID <= 0 || g.GiftID <= 0 || g.State != 1 {
					continue
				}
				cResp, cErr := caller.Call(protocol.BuildHumanWorldBossGiftClaimPacket(g.BossID, g.GiftID), protocol.ActionIDHumanWorldBossGiftClaim)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if cErr == nil && cResp != nil && len(cResp.Payload) >= 1 && cResp.Payload[0] == protocol.HumanWorldBossSuccess {
					claimed++
					slog.Info("人间界Boss礼包领取成功", "role_id", roleID, "boss_id", g.BossID, "gift_id", g.GiftID)
				}
				time.Sleep(100 * time.Millisecond)
			}

			if claimed > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("已领取人间界 Boss 免费礼包 ×%d", claimed))
			} else {
				scheduler.ReportCompleted(ctx, "人间界 Boss 礼包已巡检（暂无待领礼包）")
			}
			return nil
		},
	)
}
