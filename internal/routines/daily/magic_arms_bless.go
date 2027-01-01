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

const magicArmsBlessTimeout = 5 * time.Second

// NewMagicArmsBlessRoutine 构造「神兵祝福」免费领奖例程 (Mod_MagicArms_Base 131/12→13, 0 元宝)：
// 仅对 is_reach==1 && is_get==0 发送 type=0 免费档，绝不触碰 type=1 元宝折扣档。
func NewMagicArmsBlessRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"magic_arms_bless",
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
			caller := kit.NewCaller(ctx, session, magicArmsBlessTimeout)

			mResp, err := caller.Call(protocol.BuildMagicArmsBlessInfoPacket(), protocol.ActionIDMagicArmsBlessInfo)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if err != nil || mResp == nil {
				scheduler.ReportCompleted(ctx, "神兵祝福已巡检（面板暂无返回）")
				return nil
			}
			entries, pErr := protocol.ParseMagicArmsBlessInfo(mResp.Payload)
			if pErr != nil {
				scheduler.ReportCompleted(ctx, "神兵祝福已巡检（暂无待领免费档）")
				return nil
			}

			claimed := 0
			for _, e := range entries {
				if e.IsReach != 1 || e.IsGet != 0 {
					continue
				}
				pkt, bErr := protocol.BuildMagicArmsFreeBlessGiftPacket(e.MagicArmsID)
				if bErr != nil {
					continue
				}
				gResp, gErr := caller.Call(pkt, protocol.ActionIDMagicArmsBlessGift)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.MagicArmsResultSuccess {
					claimed++
					slog.Info("神兵祝福免费礼领取成功", "role_id", roleID, "magic_arms_id", e.MagicArmsID)
				}
				time.Sleep(120 * time.Millisecond)
			}

			if claimed > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("已领取神兵祝福免费礼 ×%d", claimed))
			} else {
				scheduler.ReportCompleted(ctx, "神兵祝福已巡检（暂无待领免费档）")
			}
			return nil
		},
	)
}
