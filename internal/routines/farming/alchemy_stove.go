package farming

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

const alchemyStoveTimeout = 4 * time.Second

// NewAlchemyStoveRoutine 构造「炼丹炉收丹」例程 (Mod 647, 0 元宝)：
// 查询炼丹炉面板，若存在已炼成丹药则免费收取 (647/0→2)，绝不消耗元宝加速。
func NewAlchemyStoveRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"alchemy_stove",
		"farming",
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
			caller := kit.NewCaller(ctx, session, alchemyStoveTimeout)

			resp, err := caller.Call(protocol.BuildAlchemyStovePanelPacket(), protocol.ActionIDAlchemyStovePanel)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if err != nil || resp == nil {
				scheduler.ReportCompleted(ctx, "炼丹炉已巡检（暂不可用）")
				return nil
			}
			hdr, pErr := protocol.ParseAlchemyStoveHeader(resp.Payload)
			if pErr != nil || hdr.ResultCount <= 0 {
				scheduler.ReportCompleted(ctx, "炼丹炉已巡检（暂无已炼成丹药）")
				return nil
			}
			gResp, gErr := caller.Call(protocol.BuildAlchemyStoveGainAwardPacket(), protocol.ActionIDAlchemyStoveGainAward)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.AlchemyStoveSuccess {
				slog.Info("炼丹炉收取已炼成丹药成功", "role_id", roleID, "result_count", hdr.ResultCount)
				scheduler.ReportCompleted(ctx, fmt.Sprintf("炼丹炉已收取已炼成丹药 ×%d", hdr.ResultCount))
			} else {
				scheduler.ReportCompleted(ctx, "炼丹炉已巡检（暂无可收丹药）")
			}
			return nil
		},
	)
}
