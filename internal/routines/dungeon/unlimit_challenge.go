package dungeon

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

const (
	unlimitCallTimeout  = 10 * time.Second
	unlimitFightTimeout = 20 * time.Second
	unlimitMaxFloors    = 40
)

// NewUnlimitChallengeRoutine 构造「极限挑战」每日挑战与领奖例程 (Mod_UnlimitChallenge_Base, Module 169, FunctionID=112, 0 元宝)。
//   - 若功能已终结 (127/0)：检查 end_box_number，有可领终结宝箱时自动领取 (169/5)，否则标记 ended。
//   - 正常开放期：每关开打前自动用已得星星激活最优临时属性加成（攻击 > 生命 > 防御，169/2），
//     循环挑战至战败/全通 (169/3)，并自动领取奖励宝箱 (169/4)。
func NewUnlimitChallengeRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"unlimit_challenge",
		"dungeon",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -4),
		0,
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

			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDUnlimitChallenge)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				return scheduler.NewCooldown(10*time.Minute, "极限挑战功能开放状态查询失败")
			}
			if !open {
				scheduler.ReportNotOpen(ctx, "极限挑战功能尚未开放（需通关神魔战场9）")
				return nil
			}

			ended, _ := session.IsFunctionEnded(ctx, protocol.FunctionIDUnlimitChallenge)
			caller := kit.NewCaller(ctx, session, unlimitCallTimeout)
			fetchInfo := func() (*protocol.UnlimitChallengeInfo, error) {
				resp, err := caller.Call(protocol.BuildUnlimitChallengeInfoPacket(), protocol.ActionIDUnlimitChallengeInfo)
				if err != nil {
					return nil, err
				}
				return protocol.ParseUnlimitChallengeInfo(resp.Payload)
			}

			info, err := fetchInfo()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if ended {
					scheduler.ReportEnded(ctx, "极限挑战功能已终结")
					return nil
				}
				return scheduler.NewCooldown(30*time.Minute, "极限挑战面板无回包")
			}

			claimedBoxes := int16(0)
			claimEndAward := func() error {
				if info.EndBoxNumber <= 0 {
					return nil
				}
				resp, cErr := caller.Call(protocol.BuildUnlimitChallengeGetEndAwardPacket(), protocol.ActionIDUnlimitChallengeGetEndAward)
				if cErr != nil || resp == nil || len(resp.Payload) < 1 {
					return cErr
				}
				switch resp.Payload[0] {
				case protocol.UnlimitChallengeSuccess:
					claimedBoxes += info.EndBoxNumber
					slog.Info("极限挑战终结宝箱领取成功", "role_id", roleID, "end_box", info.EndBoxNumber)
					info.EndBoxNumber = 0
				case protocol.UnlimitChallengePackFull:
					return scheduler.ErrBagFull
				}
				return nil
			}

			claimNormalAward := func() error {
				if info.AwardBoxNumber <= 0 {
					return nil
				}
				resp, cErr := caller.Call(protocol.BuildUnlimitChallengeGetAwardPacket(), protocol.ActionIDUnlimitChallengeGetAward)
				if cErr != nil || resp == nil || len(resp.Payload) < 1 {
					return cErr
				}
				switch resp.Payload[0] {
				case protocol.UnlimitChallengeSuccess:
					claimedBoxes += info.AwardBoxNumber
					slog.Info("极限挑战宝箱领取成功", "role_id", roleID, "award_box", info.AwardBoxNumber)
					info.AwardBoxNumber = 0
				case protocol.UnlimitChallengePackFull:
					return scheduler.ErrBagFull
				}
				return nil
			}

			if ended {
				if err := claimEndAward(); err != nil {
					return err
				}
				if claimedBoxes > 0 {
					scheduler.ReportCompleted(ctx, fmt.Sprintf("极限挑战（已终结）：领取终结宝箱 %d 个", claimedBoxes))
				} else {
					scheduler.ReportEnded(ctx, "极限挑战功能已终结")
				}
				return nil
			}

			// 若有历史未领宝箱且无法继续挑战，先领奖刷新
			if info.AwardBoxNumber > 0 && info.State != protocol.UnlimitChallengeCanChallenge {
				if err := claimNormalAward(); err != nil {
					return err
				}
				if nextInfo, nErr := fetchInfo(); nErr == nil {
					info = nextInfo
				}
			}

			startLevel := info.CurLevel
			fightsDone := 0
			buffsActivated := 0

			for step := 0; step < unlimitMaxFloors && ctx.Err() == nil && info.State == protocol.UnlimitChallengeCanChallenge; step++ {
				// 1. 优先用可用星星激活临时属性加成（攻击 > 生命 > 防御）
				for buffTry := 0; buffTry < 6 && info.Star > 0; buffTry++ {
					buffType, ok := pickUnlimitBuff(info)
					if !ok {
						break
					}
					bResp, bErr := caller.Call(protocol.BuildUnlimitChallengeActivateBuffPacket(buffType), protocol.ActionIDUnlimitChallengeActivateBuff)
					if bErr != nil || bResp == nil {
						break
					}
					bCode, newAdds, pErr := protocol.ParseUnlimitChallengeActivateBuff(bResp.Payload)
					if pErr != nil || bCode != protocol.UnlimitChallengeSuccess {
						break
					}
					buffsActivated++
					if len(newAdds) > 0 {
						info.Additions = newAdds
					}
					if nextInfo, nErr := fetchInfo(); nErr == nil {
						info = nextInfo
					} else {
						break
					}
				}

				// 2. 发起挑战 (169/3)
				fResp, fErr := caller.Call(protocol.BuildUnlimitChallengeStartPacket(), protocol.ActionIDUnlimitChallengeStart, unlimitFightTimeout)
				if fErr != nil || fResp == nil || len(fResp.Payload) < 1 {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("极限挑战战斗无回包", "role_id", roleID, "level", info.CurLevel, "err", fErr)
					break
				}
				code := fResp.Payload[0]
				switch code {
				case protocol.UnlimitChallengeSuccess:
					fightsDone++
					if err := dungeonSleep(ctx, 350*time.Millisecond); err != nil {
						return err
					}
					nextInfo, nErr := fetchInfo()
					if nErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						break
					}
					slog.Info("极限挑战战斗完成",
						"role_id", roleID,
						"prev_level", info.CurLevel,
						"cur_level", nextInfo.CurLevel,
						"state", protocol.UnlimitChallengeResultName(nextInfo.State),
						"star", nextInfo.Star,
						"award_box", nextInfo.AwardBoxNumber,
					)
					info = nextInfo
				case protocol.UnlimitChallengeHasAward:
					if err := claimNormalAward(); err != nil {
						return err
					}
					if nextInfo, nErr := fetchInfo(); nErr == nil {
						info = nextInfo
					} else {
						step = unlimitMaxFloors
					}
				case protocol.UnlimitChallengePackFull:
					return scheduler.ErrBagFull
				default:
					slog.Info("极限挑战停止", "role_id", roleID, "level", info.CurLevel, "code", code, "reason", protocol.UnlimitChallengeResultName(code))
					step = unlimitMaxFloors
				}
			}

			// 3. 领取本次挑战获得的奖励宝箱 (169/4) 与终结宝箱 (169/5)
			if err := claimNormalAward(); err != nil {
				return err
			}
			if err := claimEndAward(); err != nil {
				return err
			}

			summary := fmt.Sprintf("极限挑战：第 %d 关（本次战 %d 场，累计 %d 星，领宝箱 %d 个）",
				info.CurLevel, fightsDone, info.TotalStar, claimedBoxes)
			if startLevel > 0 && info.CurLevel > startLevel {
				summary = fmt.Sprintf("极限挑战：第 %d→%d 关（本次战 %d 场，加成×%d，累计 %d 星，领宝箱 %d 个）",
					startLevel, info.CurLevel, fightsDone, buffsActivated, info.TotalStar, claimedBoxes)
			}
			scheduler.ReportCompleted(ctx, summary,
				scheduler.ProgressItem{Key: "level", Label: "当前关卡", Status: "done", Detail: fmt.Sprintf("第 %d 关", info.CurLevel)},
				scheduler.ProgressItem{Key: "stars", Label: "累计星数", Status: "done", Detail: fmt.Sprintf("%d 星", info.TotalStar)},
				scheduler.ProgressItem{Key: "boxes", Label: "奖励宝箱", Status: "done", Detail: fmt.Sprintf("本次领取 %d 个", claimedBoxes)},
			)
			slog.Info("极限挑战例程完成",
				"role_id", roleID,
				"start_level", startLevel,
				"cur_level", info.CurLevel,
				"fights", fightsDone,
				"buffs", buffsActivated,
				"claimed_boxes", claimedBoxes,
				"total_star", info.TotalStar,
			)
			return nil
		},
	)
}

// pickUnlimitBuff 按 攻击(1) > 生命(0) > 防御(2) 优先级选择当前可用星星激活的加成。
func pickUnlimitBuff(info *protocol.UnlimitChallengeInfo) (uint8, bool) {
	if info == nil || info.Star <= 0 || len(info.Additions) == 0 {
		return 0, false
	}
	priority := []uint8{
		protocol.UnlimitChallengeAddAttack,
		protocol.UnlimitChallengeAddHealth,
		protocol.UnlimitChallengeAddDefense,
	}
	for _, want := range priority {
		for _, a := range info.Additions {
			if a.Type == want && a.NeedStar > 0 && info.Star >= a.NeedStar {
				return a.Type, true
			}
		}
	}
	return 0, false
}
