package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const gongfaTerritoryTimeout = 4 * time.Second

// NewGongfaTerritoryRoutine 构造「功法领地」每日例程 (Mod 657, 0 元宝)：
// 自动领取功法领地里程碑免费奖励 (657/8) 并给好友功法免费点赞最多 5 次 (657/5→7)。
func NewGongfaTerritoryRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"gongfa_territory",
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
			caller := kit.NewCaller(ctx, session, gongfaTerritoryTimeout)
			var parts []string

			if mResp, err := caller.Call(protocol.BuildGongfaMilestoneAwardPacket(), protocol.ActionIDGongfaMilestoneAward); err == nil && mResp != nil && len(mResp.Payload) >= 1 && mResp.Payload[0] == protocol.GongfaSuccess {
				slog.Info("功法领地里程碑免费领奖成功", "role_id", roleID)
				parts = append(parts, "里程碑奖励")
			}
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}

			if fResp, err := caller.Call(protocol.BuildGongfaFriendListPacket(), protocol.ActionIDGongfaFriendList); err == nil && fResp != nil {
				if friends, pErr := protocol.ParseGongfaFriendList(fResp.Payload); pErr == nil && len(friends) > 0 {
					zans := 0
					for i := 0; i < len(friends) && i < 10 && zans < 5; i++ {
						fr := friends[i]
						if fr.PlayerID <= 0 {
							continue
						}
						zResp, zErr := caller.Call(protocol.BuildGongfaZanFriendPacket(fr.ServerName, fr.PlayerID), protocol.ActionIDGongfaZanFriend)
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						if zErr == nil && zResp != nil && len(zResp.Payload) >= 1 && zResp.Payload[0] == protocol.GongfaSuccess {
							zans++
						}
						time.Sleep(100 * time.Millisecond)
					}
					if zans > 0 {
						slog.Info("功法领地好友免费点赞成功", "role_id", roleID, "count", zans)
						parts = append(parts, fmt.Sprintf("好友点赞×%d", zans))
					}
				}
			}
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}

			if len(parts) > 0 {
				scheduler.ReportCompleted(ctx, "功法领地已完成："+strings.Join(parts, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "功法领地已巡检（暂无待领里程碑或免费点赞）")
			}
			return nil
		},
	)
}
