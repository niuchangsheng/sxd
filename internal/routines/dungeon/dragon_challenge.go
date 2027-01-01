package dungeon

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const (
	dragonChallengeTimeout = 5 * time.Second
	dragonChallengeMaxRuns = 15
)

// NewDragonChallengeRoutine 构造「龙阵挑战（每周5次）」例程 (Mod_DragonChallenge_Base, Module 389, 主服, 0 元宝)。
// 仅消耗剩余免费挑战次数对已通关最高阶关卡一键扫荡 (389/3 practice_mission)，绝不调用 buy_times (389/1)。
func NewDragonChallengeRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"dragon_challenge",
		"dungeon",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -4),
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
			swept := 0

			for step := 0; step < dragonChallengeMaxRuns; step++ {
				qCtx, cancel := context.WithTimeout(ctx, dragonChallengeTimeout)
				resp, err := session.Call(qCtx, protocol.BuildDragonChallengeInfoPacket(), protocol.ActionIDDragonChallengeInfo)
				cancel()
				if err != nil || resp == nil {
					if step == 0 {
						scheduler.ReportNotOpen(ctx, "龙阵挑战面板无回包（暂未开放）")
						return nil
					}
					break
				}
				info, err := protocol.ParseDragonChallengeInfo(resp.Payload)
				if err != nil {
					if step == 0 {
						scheduler.ReportNotOpen(ctx, "龙阵挑战暂未开放")
						return nil
					}
					break
				}
				if info.LeftChallengeTimes <= 0 {
					break
				}

				// 挑选最高 ID 且可扫荡、仍有本关次数的关卡
				var target *protocol.DragonChallengeMission
				for i := range info.Missions {
					m := &info.Missions[i]
					if !m.CanPractice {
						continue
					}
					if m.MaxTimes > 0 && m.ChallengeTimes >= m.MaxTimes {
						continue
					}
					if target == nil || m.ID > target.ID {
						target = m
					}
				}
				if target == nil {
					if step == 0 {
						scheduler.ReportCompleted(ctx, fmt.Sprintf("剩余 %d 次，但暂无可一键扫荡的已通关龙阵关卡", info.LeftChallengeTimes))
						return nil
					}
					break
				}

				pCtx, pCancel := context.WithTimeout(ctx, dragonChallengeTimeout)
				pResp, pErr := session.Call(pCtx, protocol.BuildDragonChallengePracticePacket(int32(target.ID)), protocol.ActionIDDragonChallengePractice)
				pCancel()
				if pErr != nil || pResp == nil || len(pResp.Payload) < 1 || pResp.Payload[0] != protocol.DragonChallengeSuccess {
					break
				}
				swept++
				slog.Info("龙阵挑战一键扫荡成功", "role_id", roleID, "mission_id", target.ID, "left_before", info.LeftChallengeTimes)
				time.Sleep(180 * time.Millisecond)
			}

			if swept > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("龙阵挑战本周已免费扫荡 %d 次", swept))
			} else {
				scheduler.ReportCompleted(ctx, "龙阵挑战本周免费次数已用完")
			}
			return nil
		},
	)
}
