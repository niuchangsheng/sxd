package daily

import (
	"context"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const partnerHireTimeout = 4 * time.Second

// NewPartnerHireAwardRoutine 构造「伙伴雇佣收益」每日领奖例程 (Mod 329, 0 元宝)：
// 查询伙伴雇佣面板并自动领取伙伴被雇佣产生的免费收益 (329/0→4)。
func NewPartnerHireAwardRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"partner_hire_award",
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
			caller := kit.NewCaller(ctx, session, partnerHireTimeout)

			if _, err := caller.Call(protocol.BuildStHirePartnerInfoPacket(), protocol.ActionIDStHirePartnerInfo); err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				scheduler.ReportCompleted(ctx, "伙伴雇佣收益已巡检（面板暂无返回）")
				return nil
			}
			resp, err := caller.Call(protocol.BuildStHirePartnerAwardPacket(), protocol.ActionIDStHirePartnerAward)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if err == nil && resp != nil && len(resp.Payload) >= 1 && resp.Payload[0] == protocol.StHirePartnerSuccess {
				slog.Info("伙伴雇佣收益领取成功", "role_id", roleID)
				scheduler.ReportCompleted(ctx, "已领取伙伴被雇佣免费收益")
			} else {
				scheduler.ReportCompleted(ctx, "伙伴雇佣收益已巡检（暂无待领收益）")
			}
			return nil
		},
	)
}
