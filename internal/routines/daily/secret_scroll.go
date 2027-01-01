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

const secretScrollTimeout = 4 * time.Second

// NewSecretScrollRoutine 构造「天书密卷」每日领奖例程 (Mod 596, 0 元宝)：
// 查询天书密卷当前等级并自动领取全部未领取的免费等级奖励 (596/3→7)。
func NewSecretScrollRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"secret_scroll",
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
			caller := kit.NewCaller(ctx, session, secretScrollTimeout)

			resp, err := caller.Call(protocol.BuildSecretScrollFaPacket(), protocol.ActionIDSecretScrollFa)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if err != nil || resp == nil {
				scheduler.ReportCompleted(ctx, "天书密卷面板未返回（暂不可领）")
				return nil
			}
			hdr, pErr := protocol.ParseSecretScrollLevelAwardHeader(resp.Payload)
			if pErr != nil || hdr.Result != protocol.SecretScrollSuccess || hdr.CurLevel <= 0 {
				scheduler.ReportCompleted(ctx, "天书密卷已巡检（暂无待领等级奖励）")
				return nil
			}

			claimed := 0
			for lv := int32(1); lv <= hdr.CurLevel && lv <= 50; lv++ {
				if hdr.ClaimedSet[lv] {
					continue
				}
				aResp, aErr := caller.Call(protocol.BuildSecretScrollGetLevelAwardPacket(lv), protocol.ActionIDSecretScrollLevelAward)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.SecretScrollSuccess {
					claimed++
					slog.Info("天书密卷等级免费奖领取成功", "role_id", roleID, "level", lv)
				}
				time.Sleep(100 * time.Millisecond)
			}

			if claimed > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("天书密卷已领取免费等级奖励 ×%d（当前 Lv.%d）", claimed, hdr.CurLevel))
			} else {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("天书密卷已巡检（当前 Lv.%d，暂无待领档位）", hdr.CurLevel))
			}
			return nil
		},
	)
}
