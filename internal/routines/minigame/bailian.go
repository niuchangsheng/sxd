// 本文件实现百炼乾坤一 (Mod_BaiLianQianKun_Base, Module 272) 与
// 百炼乾坤二 (Mod_BaiLianQianKunTwo_Base, Module 320) 自动化。
//
// 执行策略（0 元宝）：
//  1. get_info(0) 读取当前层数、本周是否 100 层全通、以及一键扫荡是否已激活；
//  2. 若本周已全通则直接跳过，不发无意义请求；
//  3. 若一键扫荡已激活 (ACTIVATE)，先执行 one_key_challenge(2) 扫荡，再刷新面板；
//  4. 若不可扫荡（例如新号未首通）或扫荡后仍未满 100 层，则循环调用 challenge(1) 逐层挑战推进，
//     直到打通 100 层或遇战力卡关（LOSE）安全停止。
package minigame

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

const (
	// maxBaiLianChallengeSteps 单阶百炼乾坤单轮最多连续逐层挑战次数（共 100 层）。
	maxBaiLianChallengeSteps = 100
	// baiLianChallengeInterval 逐层挑战之间的礼貌间隔，避免触发服务端 TIME_CD。
	baiLianChallengeInterval = 350 * time.Millisecond
	// baiLianCDRetryWait 遇到 TIME_CD 时的短暂等待。
	baiLianCDRetryWait = 2 * time.Second
)

// NewBaiLianRoutine 构造百炼乾坤一/二自动化任务。
func NewBaiLianRoutine() scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	return scheduler.NewBaseRoutine(
		"bailian",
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
			if session.State() != client.StateActive {
				return nil
			}
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDBaiLianQianKun)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("百炼乾坤功能开放状态查询失败，本轮跳过", "role_id", session.RoleID(), "err", fErr)
				return nil
			}
			if !open {
				slog.Info("百炼乾坤功能未开放，跳过", "role_id", session.RoleID(), "function_id", protocol.FunctionIDBaiLianQianKun)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusNotOpen,
					Summary:    "百炼乾坤功能尚未开放",
				})
				return nil
			}

			caller := kit.NewCaller(ctx, session, callTimeout)
			call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					slog.Info("百炼乾坤协议无回包", "role_id", session.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}

			fetchInfo := func(two bool, name string) *protocol.BaiLianInfo {
				infoResp := call(protocol.BuildBaiLianInfoPacket(two), baiLianInfoAction(two))
				if infoResp == nil {
					return nil
				}
				info, err := protocol.ParseBaiLianInfo(infoResp.Payload, two)
				if err != nil {
					slog.Warn("解析"+name+"面板失败", "role_id", session.RoleID(), "err", err)
					return nil
				}
				return info
			}

			var summaryParts []string
			var items []scheduler.ProgressItem

			for _, two := range []bool{false, true} {
				if ctx.Err() != nil {
					return nil
				}
				name := "百炼乾坤一"
				key := "bailian_1"
				if two {
					name = "百炼乾坤二"
					key = "bailian_2"
				}

				info := fetchInfo(two, name)
				if info == nil {
					if abortErr := caller.AbortErr(); abortErr != nil {
						return abortErr
					}
					summaryParts = append(summaryParts, name+"：面板无回包")
					items = append(items, scheduler.ProgressItem{
						Key: key, Label: name, Status: "pending", Detail: "面板查询无回包",
					})
					continue
				}

				slog.Info(name+"面板",
					"role_id", session.RoleID(),
					"level", info.Level,
					"status", info.Status,
					"one_key_status", info.OneKeyStatus,
					"history_max", info.HistoryMaxLevel,
					"fields", info.Fields,
				)

				if info.IsUnopen(two) {
					slog.Info(name+"功能未开放，跳过", "role_id", session.RoleID())
					summaryParts = append(summaryParts, name+"：未开放")
					items = append(items, scheduler.ProgressItem{
						Key: key, Label: name, Status: "skipped", Detail: "功能未开放（需先通关前置条件）",
					})
					continue
				}

				if info.IsCompleted(two) {
					slog.Info(name+"本周已全通 100 层，跳过", "role_id", session.RoleID())
					summaryParts = append(summaryParts, name+"：100/100 已通关")
					items = append(items, scheduler.ProgressItem{
						Key: key, Label: name, Status: "done",
						Detail: fmt.Sprintf("本周 100/100 层已全通（历史最高 %d 层）", info.HistoryMaxLevel),
					})
					continue
				}

				swept := false
				if info.CanOneKey(two) {
					keyResp := call(protocol.BuildBaiLianOneKeyPacket(two), baiLianKeyAction(two))
					if keyResp == nil {
						if abortErr := caller.AbortErr(); abortErr != nil {
							return abortErr
						}
					} else if code, err := protocol.ParseActionFirstByte(keyResp.Payload, name+"一键挑战"); err == nil {
						if protocol.IsBaiLianOneKeyOK(two, code) {
							swept = true
							slog.Info(name+"一键扫荡成功", "role_id", session.RoleID(), "result", code)
							if refreshed := fetchInfo(two, name); refreshed != nil {
								info = refreshed
							}
						} else if two && code == protocol.BaiLianTwoFuncUnopen {
							slog.Info(name+"功能未开放", "role_id", session.RoleID())
							summaryParts = append(summaryParts, name+"：未开放")
							items = append(items, scheduler.ProgressItem{
								Key: key, Label: name, Status: "skipped", Detail: "功能未开放",
							})
							continue
						} else {
							slog.Info(name+"一键扫荡未生效，转为逐层挑战",
								"role_id", session.RoleID(), "result", code, "reason", protocol.BaiLianResultText(two, code))
						}
					}
				}

				if info.IsCompleted(two) {
					summaryParts = append(summaryParts, name+"：一键扫荡 100/100 已通关")
					items = append(items, scheduler.ProgressItem{
						Key: key, Label: name, Status: "done",
						Detail: "本周已一键扫荡至 100/100 层",
					})
					continue
				}

				// 不可扫荡（如未首通新号）或扫荡后尚未满 100 层：自动逐层挑战推进。
				wins, stopReason, aborted, abortErr := runBaiLianChallengeLoop(ctx, name, two, info.Level, session, caller, call)
				if aborted {
					return abortErr
				}

				if wins > 0 {
					if refreshed := fetchInfo(two, name); refreshed != nil {
						info = refreshed
					}
				}

				if info.IsCompleted(two) {
					detail := fmt.Sprintf("逐层挑战推进 %d 关，已全通 100/100 层", wins)
					if swept {
						detail = fmt.Sprintf("一键扫荡后继续挑战 %d 关，已全通 100/100 层", wins)
					}
					summaryParts = append(summaryParts, name+"：100/100 已通关")
					items = append(items, scheduler.ProgressItem{
						Key: key, Label: name, Status: "done", Detail: detail,
					})
				} else {
					var detail string
					switch {
					case swept && wins > 0:
						detail = fmt.Sprintf("一键扫荡后又推进 %d 关，当前第 %d/100 层（%s）", wins, info.Level, stopReason)
					case swept:
						detail = fmt.Sprintf("一键扫荡至第 %d/100 层，继续挑战止步于第 %d 层（%s）", info.Level, info.Level, stopReason)
					case wins > 0:
						detail = fmt.Sprintf("逐层挑战推进 %d 关，当前第 %d/100 层（%s）", wins, info.Level, stopReason)
					default:
						detail = fmt.Sprintf("当前第 %d/100 层，不可扫荡且尝试挑战止步（%s）", info.Level, stopReason)
					}
					summaryParts = append(summaryParts, fmt.Sprintf("%s：第 %d/100 层（本轮胜 %d 关）", name, info.Level, wins))
					items = append(items, scheduler.ProgressItem{
						Key: key, Label: name, Status: "done", Detail: detail,
					})
				}
			}

			if len(summaryParts) > 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusCompleted,
					Summary:    strings.Join(summaryParts, " · "),
					Items:      items,
				})
			}
			return nil
		},
	)
}

// runBaiLianChallengeLoop 在未通关且不可扫荡（或扫荡后仍有新层）时，逐层调用 challenge 推进，
// 直到通关 100 层、战败卡关（LOSE）或触发安全上限。
func runBaiLianChallengeLoop(
	ctx context.Context,
	name string,
	two bool,
	startLevel int32,
	session *client.RoleSession,
	caller *kit.Caller,
	call func(*protocol.Packet, uint32) *protocol.Packet,
) (wins int, stopReason string, aborted bool, abortErr error) {
	act := protocol.ActionIDBaiLianOneFight
	if two {
		act = protocol.ActionIDBaiLianTwoFight
	}
	curLevel := startLevel
	if curLevel <= 0 {
		curLevel = 1
	}
	cdRetries := 0
	for step := 0; step < maxBaiLianChallengeSteps; step++ {
		if ctx.Err() != nil {
			return wins, "上下文取消", false, nil
		}
		resp := call(protocol.BuildBaiLianChallengePacket(two), act)
		if resp == nil {
			if err := caller.AbortErr(); err != nil {
				return wins, "会话中断", true, err
			}
			return wins, "挑战无回包", false, nil
		}
		code, err := protocol.ParseActionFirstByte(resp.Payload, name+"逐层挑战")
		if err != nil {
			slog.Warn("解析"+name+"挑战结果失败", "role_id", session.RoleID(), "err", err)
			return wins, "回包解析失败", false, nil
		}
		switch {
		case protocol.IsBaiLianChallengeWin(two, code):
			wins++
			cdRetries = 0
			slog.Info(name+"逐层挑战胜利",
				"role_id", session.RoleID(), "level", curLevel, "wins", wins, "result", code)
			if curLevel >= 100 {
				return wins, "已达 100 层", false, nil
			}
			curLevel++
			select {
			case <-ctx.Done():
				return wins, "上下文取消", false, nil
			case <-time.After(baiLianChallengeInterval):
			}
		case protocol.IsBaiLianChallengeLose(two, code):
			slog.Info(name+"逐层挑战战败，停止推层",
				"role_id", session.RoleID(), "level", curLevel, "wins", wins, "result", code)
			return wins, fmt.Sprintf("第 %d 层战力不足卡关", curLevel), false, nil
		case protocol.IsBaiLianChallengeCD(two, code):
			if cdRetries < 1 {
				cdRetries++
				slog.Info(name+"挑战冷却中，稍等重试",
					"role_id", session.RoleID(), "level", curLevel, "result", code)
				select {
				case <-ctx.Done():
					return wins, "上下文取消", false, nil
				case <-time.After(baiLianCDRetryWait):
				}
				continue
			}
			return wins, "挑战冷却中", false, nil
		default:
			reason := protocol.BaiLianResultText(two, code)
			slog.Info(name+"逐层挑战停止",
				"role_id", session.RoleID(), "level", curLevel, "wins", wins, "result", code, "reason", reason)
			return wins, reason, false, nil
		}
	}
	return wins, "达到单轮推层上限", false, nil
}

func baiLianInfoAction(two bool) uint32 {
	if two {
		return protocol.ActionIDBaiLianTwoInfo
	}
	return protocol.ActionIDBaiLianOneInfo
}

func baiLianKeyAction(two bool) uint32 {
	if two {
		return protocol.ActionIDBaiLianTwoKey
	}
	return protocol.ActionIDBaiLianOneKey
}
