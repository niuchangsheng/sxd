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

const commonAchievementTimeout = 4 * time.Second

// NewCommonAchievementRoutine 构造「通用成就领奖」例程 (Mod 649, 0 元宝)：
// 巡检 5 组通用成就列表并自动领取全部已达标免费奖励 (649/0→1)。
func NewCommonAchievementRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"common_achievement",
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
			caller := kit.NewCaller(ctx, session, commonAchievementTimeout)

			claimed := 0
			for group := int32(1); group <= 5; group++ {
				resp, err := caller.Call(protocol.BuildCommonAchievementInfoPacket(group), protocol.ActionIDCommonAchievementInfo)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if err != nil || resp == nil {
					continue
				}
				entries, pErr := protocol.ParseCommonAchievementInfo(resp.Payload)
				if pErr != nil || len(entries) == 0 {
					continue
				}
				for _, e := range entries {
					if e.ID <= 0 || e.State != 1 {
						continue
					}
					gResp, gErr := caller.Call(protocol.BuildCommonAchievementGainPacket(e.ID), protocol.ActionIDCommonAchievementGain)
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.CommonAchievementSuccess {
						claimed++
						slog.Info("通用成就免费奖励领取成功", "role_id", roleID, "group", group, "achievement_id", e.ID)
					}
					time.Sleep(100 * time.Millisecond)
				}
			}

			if claimed > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("通用成就已领取免费奖励 ×%d", claimed))
			} else {
				scheduler.ReportCompleted(ctx, "通用成就已巡检（暂无待领奖励）")
			}
			return nil
		},
	)
}
