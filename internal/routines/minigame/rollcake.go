// Package minigame 提供吉星高照、仙履奇缘答题、刮刮卡、钓鱼等益智趣味活动。
//
// 本文件实现个人吉星高照 (Mod_RollCake_Base, module 38) 自动化：
// 查询未领取记录与剩余次数 -> 投掷 6 颗骰子 -> 免费逆天改运至六吉 -> 领取奖励。
// 帮派吉星高照 (Mod_Faction_Base, module 10) 见 NewFactionLuckyStarRoutine。
package minigame

import (
	"context"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	// defaultRollCakeMaxRerollsPerRoll 单次投掷默认最大逆天改运次数 (对齐客户端 9 次上限)。
	defaultRollCakeMaxRerollsPerRoll = 9
	// maxRollCakeRollsPerRun 单次调度的最大投掷轮数，防止服务端异常未扣减次数时死循环。
	maxRollCakeRollsPerRun = 20
	// rollCakeRerollMinJi 触发逆天改运的最低吉数阈值 (吉 = 骰子点数 4)。
	rollCakeRerollMinJi = 2
	// rollCakeCallTimeout 单次协议请求超时。
	// 与项目内其他主服业务请求保持一致：3s 会把偶发慢回包误判为静默丢弃，
	// 而真正的静默丢弃仍由上层在超时后立即结束本轮。
	rollCakeCallTimeout = 8 * time.Second
)

// LuckyStarConfig 个人吉星高照自动化策略配置。
type LuckyStarConfig struct {
	// MaxRerollsPerRoll 每次投掷最多逆天改运次数 (默认 9，对齐客户端上限)
	MaxRerollsPerRoll int
}

// rollCakeNow 返回当前时间，供跨零点单测注入。
var rollCakeNow = time.Now

func rollCakeDateKey(t time.Time) int {
	y, m, d := t.Date()
	return y*10000 + int(m)*100 + d
}

// DefaultLuckyStarConfig 返回个人吉星高照默认策略：只使用免费改运次数，不消耗元宝。
func DefaultLuckyStarConfig() LuckyStarConfig {
	return LuckyStarConfig{MaxRerollsPerRoll: defaultRollCakeMaxRerollsPerRoll}
}

// NewLuckyStarRoutine 构造个人吉星高照摇骰子任务。
//
// 协议对齐 2026 客户端 Mod_RollCake_Base (module 38):
//   - Action 5 get_state 查询是否有未领取的投掷记录
//   - Action 4 get_award 领取投掷奖励 (含补领上次未领取记录)
//   - Action 2 get_count 查询今日剩余投掷次数与免费改运次数
//   - Action 0 roll 投掷 6 颗骰子
//   - Action 3 reroll 逆天改运，直至六颗骰子全部为吉(4)或次数用尽
func NewLuckyStarRoutine(cfgs ...LuckyStarConfig) scheduler.ActivityRoutine {
	cfg := DefaultLuckyStarConfig()
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}
	if cfg.MaxRerollsPerRoll <= 0 {
		cfg.MaxRerollsPerRoll = defaultRollCakeMaxRerollsPerRoll
	}

	return scheduler.NewBaseRoutine(
		"lucky_star",
		"minigame",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			slog.Info("正在执行益智任务: 吉星高照摇骰子", "role_id", session.RoleID())

			// 功能未开放时服务端会静默丢弃 Module 38 请求，先用 Action 6 缓存判定。
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDRollCake)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("吉星高照功能开放状态查询失败，跳过",
					"role_id", session.RoleID(), "err", fErr)
				return nil
			}
			if !open {
				slog.Info("吉星高照功能未开放，跳过",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDRollCake)
				return nil
			}
			// 功能终结检查 (Mod 127 Act 0)：达到终结条件（如 roll_count=6000）后转为每日终结礼包，
			// 领完前 12/1 投掷会被服务端静默丢弃。
			if ended, eErr := session.IsFunctionEnded(ctx, protocol.FunctionIDRollCake); eErr != nil {
				if abortErr, ok := kit.IsAbortErr(eErr); ok {
					return abortErr
				}
				slog.Debug("查询吉星高照功能终结状态失败，继续原流程",
					"role_id", session.RoleID(), "err", eErr)
			} else if ended {
				slog.Info("吉星高照功能已终结（奖励转为功能终结礼包），跳过",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDRollCake)
				return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), "吉星高照功能已终结")
			}

			caller := kit.NewCaller(ctx, session, rollCakeCallTimeout)
			call := func(pkt *protocol.Packet, actionID uint32) ([]byte, error) {
				resp, err := caller.Call(pkt, actionID)
				if err != nil {
					return nil, err
				}
				if resp == nil {
					return nil, client.ErrSessionClosed
				}
				return resp.Payload, nil
			}

			prevAct := uint32(protocol.ActionIDTownEnter)

			// 1. 查询是否存在上次未领取的投掷记录，存在则先补领，避免阻塞本次投掷。
			statePayload, err := call(protocol.BuildRollCakeGetStatePacket(prevAct), protocol.ActionIDRollCakeGetState)
			if err != nil {
				if abortErr, ok := kit.IsAbortErr(err); ok {
					return abortErr
				}
				// 服务端静默丢弃或断线重连都表现为无回包，本轮跳过。
				slog.Info("查询吉星高照未领取记录无回包，跳过", "role_id", session.RoleID(), "err", err)
				return nil
			}
			state, err := protocol.ParseRollCakeStateResult(statePayload)
			if err != nil {
				slog.Warn("解析吉星高照未领取记录失败", "role_id", session.RoleID(), "err", err)
				return nil
			}
			prevAct = protocol.ActionIDRollCakeGetState

			if state.Msg == protocol.RollCakeCodeHaveRecord {
				awardPayload, aErr := call(protocol.BuildRollCakeGetAwardPacket(prevAct), protocol.ActionIDRollCakeGetAward)
				if aErr != nil {
					if abortErr, ok := kit.IsAbortErr(aErr); ok {
						return abortErr
					}
					slog.Warn("补领上次吉星高照奖励失败", "role_id", session.RoleID(), "err", aErr)
					return nil
				}
				award, pErr := protocol.ParseRollCakeAwardResult(awardPayload)
				if pErr != nil {
					slog.Warn("解析吉星高照补领回包失败", "role_id", session.RoleID(), "err", pErr)
					return nil
				}
				if award.Msg != protocol.RollCakeCodeSuccess {
					// 回包到达但领奖未成功：不能记录为「已补领」，保留记录待下次。
					slog.Info("补领上次吉星高照奖励未成功", "role_id", session.RoleID(),
						"result", award.Msg)
					return nil
				}
				prevAct = protocol.ActionIDRollCakeGetAward
				slog.Info("已补领上次吉星高照奖励",
					"role_id", session.RoleID(),
					"reward_type", state.Type,
					"dice", state.Dice,
				)
			}

			// 2. 查询今日剩余投掷次数与免费改运次数。
			countPayload, err := call(protocol.BuildRollCakeGetCountPacket(prevAct), protocol.ActionIDRollCakeGetCount)
			if err != nil {
				if abortErr, ok := kit.IsAbortErr(err); ok {
					return abortErr
				}
				slog.Warn("查询吉星高照剩余次数失败", "role_id", session.RoleID(), "err", err)
				return nil
			}
			info, err := protocol.ParseRollCakeCountResult(countPayload)
			if err != nil {
				slog.Warn("解析吉星高照剩余次数失败", "role_id", session.RoleID(), "err", err)
				return nil
			}
			prevAct = protocol.ActionIDRollCakeGetCount

			remain := info.Count
			freeRerolls := info.FreeRerollTimes
			slog.Info("吉星高照当前状态",
				"role_id", session.RoleID(),
				"remain_times", remain,
				"free_reroll_times", freeRerolls,
				"max_buy_reroll_times", info.MaxBuyRerollTimes,
				"roll_count", info.RollCount,
			)
			if remain <= 0 {
				slog.Info("今日吉星高照投掷次数已用尽", "role_id", session.RoleID())
				return nil
			}

			// 3. 循环投掷、改运并领奖，直至次数用尽 (仅使用免费改运次数)。
			rolls := 0
			maxRolls := maxRollCakeRollsPerRun
			lastRollDate := rollCakeDateKey(rollCakeNow())
			rolledOverDay := false
			for remain > 0 && rolls < maxRolls {
				if err := ctx.Err(); err != nil {
					slog.Info("吉星高照投掷已取消，提前退出", "role_id", session.RoleID(), "err", err)
					return nil
				}

				beforeRemain := remain
				rollPayload, err := call(protocol.BuildRollCakeRollPacket(prevAct), protocol.ActionIDRollCakeRoll)
				if err != nil {
					if abortErr, ok := kit.IsAbortErr(err); ok {
						return abortErr
					}
					slog.Info("吉星高照投掷未收到回包", "role_id", session.RoleID(), "err", err)
					return nil
				}
				roll, err := protocol.ParseRollCakeRollResult(rollPayload)
				if err != nil {
					slog.Warn("解析吉星高照投掷回包失败", "role_id", session.RoleID(), "err", err)
					return nil
				}
				prevAct = protocol.ActionIDRollCakeRoll

				if roll.Msg != protocol.RollCakeCodeSuccess {
					slog.Warn("吉星高照投掷被服务端拒绝", "role_id", session.RoleID(), "result", roll.Msg)
					break
				}
				rolls++

				// 逆天改运：六颗骰子全部为吉(4)或免费次数用尽时停止，永不消耗元宝。
				// 优化策略：仅当本手已有 2 吉及以上，或这是今日最后一次投掷时才改运，
				// 否则保留改运次数给后续更有潜力的投掷。
				dice := roll.Dice
				lastType := roll.Type
				rerolls := 0
				if shouldRerollRollCake(dice, remain <= 1) {
					for rerolls < cfg.MaxRerollsPerRoll && !allRollCakeJi(dice) {
						if freeRerolls <= 0 {
							break
						}

						rrPayload, err := call(protocol.BuildRollCakeRerollPacket(prevAct), protocol.ActionIDRollCakeReroll)
						if err != nil {
							if abortErr, ok := kit.IsAbortErr(err); ok {
								return abortErr
							}
							slog.Info("吉星高照逆天改运未收到回包", "role_id", session.RoleID(), "err", err)
							return nil
						}
						rr, err := protocol.ParseRollCakeRerollResult(rrPayload)
						if err != nil {
							slog.Warn("解析吉星高照逆天改运回包失败", "role_id", session.RoleID(), "err", err)
							return nil
						}
						prevAct = protocol.ActionIDRollCakeReroll

						if rr.Msg != protocol.RollCakeCodeSuccess {
							switch rr.Msg {
							case protocol.RollCakeCodeNoRerollTimes:
								slog.Info("今日吉星高照改运次数已用尽", "role_id", session.RoleID())
							case protocol.RollCakeCodeNotEnoughIngot:
								slog.Warn("吉星高照逆天改运元宝不足", "role_id", session.RoleID())
							default:
								slog.Warn("吉星高照逆天改运被服务端拒绝", "role_id", session.RoleID(), "result", rr.Msg)
							}
							break
						}

						rerolls++
						dice = rr.Dice
						lastType = rr.Type
						freeRerolls = rr.FreeRerollTimes
					}
				} else {
					slog.Info("吉星高照本手吉数不足，保留逆天改运次数",
						"role_id", session.RoleID(),
						"dice", dice,
						"ji_count", countRollCakeJi(dice),
						"remain_times", remain,
					)
				}

				// 领取本次投掷奖励，未领奖会阻塞下一次投掷。
				awardPayload, err := call(protocol.BuildRollCakeGetAwardPacket(prevAct), protocol.ActionIDRollCakeGetAward)
				if err != nil {
					if abortErr, ok := kit.IsAbortErr(err); ok {
						return abortErr
					}
					slog.Info("吉星高照领取奖励未收到回包", "role_id", session.RoleID(), "err", err)
					return nil
				}
				award, err := protocol.ParseRollCakeAwardResult(awardPayload)
				if err != nil {
					slog.Warn("解析吉星高照领取奖励回包失败", "role_id", session.RoleID(), "err", err)
					return nil
				}
				prevAct = protocol.ActionIDRollCakeGetAward
				if award.Msg != protocol.RollCakeCodeSuccess {
					slog.Warn("吉星高照领取奖励被服务端拒绝", "role_id", session.RoleID(), "result", award.Msg)
					break
				}

				// 领奖后刷新剩余次数与免费改运次数 (服务端可能在此阶段扣减次数)。
				countUpdated := false
				if payload, err := call(protocol.BuildRollCakeGetCountPacket(prevAct), protocol.ActionIDRollCakeGetCount); err == nil {
					if latest, err := protocol.ParseRollCakeCountResult(payload); err == nil {
						remain = latest.Count
						freeRerolls = latest.FreeRerollTimes
						countUpdated = true
					}
					prevAct = protocol.ActionIDRollCakeGetCount
				}
				if !countUpdated {
					remain--
				}

				slog.Info("吉星高照投掷完成",
					"role_id", session.RoleID(),
					"roll", rolls,
					"reward_type", lastType,
					"dice", dice,
					"all_ji", allRollCakeJi(dice),
					"rerolls", rerolls,
					"remain_times", remain,
					"free_reroll_times", freeRerolls,
				)

				curDate := rollCakeDateKey(rollCakeNow())
				crossedDay := curDate != lastRollDate
				lastRollDate = curDate

				// 熔断保护：服务端未扣减次数时立即退出，避免重复消耗；
				// 若恰逢跨零点重置，允许单次按新一日余量继续投掷而不误报 WARN。
				if countUpdated && remain >= beforeRemain {
					if crossedDay && !rolledOverDay {
						rolledOverDay = true
						maxRolls += maxRollCakeRollsPerRun
						slog.Info("吉星高照跨零点次数已刷新，继续按新余量投掷",
							"role_id", session.RoleID(),
							"before_times", beforeRemain,
							"after_times", remain,
						)
					} else {
						slog.Warn("吉星高照投掷次数未扣减，熔断退出",
							"role_id", session.RoleID(),
							"before_times", beforeRemain,
							"after_times", remain,
						)
						break
					}
				}

				if remain > 0 && jitter != nil {
					_ = jitter.Wait(ctx)
				}
			}

			slog.Info("吉星高照摇骰子完成",
				"role_id", session.RoleID(),
				"rolls", rolls,
				"remain_times", remain,
			)
			return nil
		},
	)
}

// shouldRerollRollCake 判断当前投掷是否触发逆天改运：
// 今日最后一次投掷必定改运；其余情况仅当吉数达到 rollCakeRerollMinJi 时才改运。
func shouldRerollRollCake(dice []int8, isLastRoll bool) bool {
	if isLastRoll {
		return true
	}
	return countRollCakeJi(dice) >= rollCakeRerollMinJi
}

// countRollCakeJi 统计六颗骰子中吉(点数 4)的数量。
func countRollCakeJi(dice []int8) int {
	count := 0
	for _, num := range dice {
		if num == 4 {
			count++
		}
	}
	return count
}

// allRollCakeJi 判断六颗骰子是否全部为吉(点数 4)，对齐客户端 isALLJi 判定。
func allRollCakeJi(dice []int8) bool {
	return len(dice) > 0 && countRollCakeJi(dice) == len(dice)
}
