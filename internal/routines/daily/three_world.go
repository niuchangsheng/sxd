// 本文件实现三界修炼 (Mod_ThreeWorld 529 / 人界修炼 Mod_HumanWorld 531)。
//
// 529 get_status(1) 返回三界状态；人界修炼通过 531 practice_info(12) 读取状态，
// 空闲时 start_practice(13)，已完成时 stop_practice(14) 结算。不使用加速(15)。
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

// threeWorldWaitUntil 判断三界状态是否处于“等待期”，并返回服务端给出的开放时间点。
//
// 529 get_status 的布局为 [UByte state][UByte sub][Int32 v1][Int32 v2][Int32 v3]。
// 2026-12-03 实测 s0: state=0 sub=4 values=[7 1797177600 0]，其中 v1=7 对应
// ThreeWorldWait，v2=1797177600 为 2026-12-14 00:00:00 的 Unix 秒。该状态下
// 人界 start(531/13) 始终返回 result=1(失败)，此前例程每 2 小时盲目重试一次。
// 仅当时间点在未来 1 分钟至 30 天内时才采用，避免把历史时间戳误当开放时间。
func threeWorldWaitUntil(st *protocol.ThreeWorldStatus, now time.Time) (time.Time, bool) {
	if st == nil || st.V1 != int32(protocol.ThreeWorldWait) || st.V2 <= 0 {
		return time.Time{}, false
	}
	until := time.Unix(int64(st.V2), 0)
	if until.Before(now.Add(time.Minute)) || until.After(now.Add(30*24*time.Hour)) {
		return time.Time{}, false
	}
	return until, true
}

// NewThreeWorldRoutine 构造三界修炼日常任务。
func NewThreeWorldRoutine() scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	return scheduler.NewBaseRoutine(
		"three_world",
		"daily",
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
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDThreeWorld)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("三界修炼功能开放状态查询失败，跳过本轮", "role_id", session.RoleID(), "err", fErr)
				return nil
			}
			if !open {
				slog.Info("三界修炼功能未开放，6 小时后再检查",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDThreeWorld)
				return scheduler.NewCooldown(6*time.Hour, "三界修炼功能未开放")
			}
			caller := kit.NewCaller(ctx, session, callTimeout)
			call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					slog.Info("三界修炼协议无回包", "role_id", session.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}

			// 1. 三界总状态（入口可能只在跨服会话可达，失败不阻断人界修炼）。
			threeWorldSub := int32(-1)
			if statusResp := call(protocol.BuildThreeWorldStatusPacket(), protocol.ActionIDThreeWorldStatus); statusResp != nil {
				st, err := protocol.ParseThreeWorldStatus(statusResp.Payload)
				if err != nil {
					slog.Warn("三界状态解析失败", "role_id", session.RoleID(), "err", err)
				} else {
					threeWorldSub = int32(st.Sub)
					slog.Info("三界修炼状态", "role_id", session.RoleID(),
						"state", st.State, "sub", st.Sub, "values", []int32{st.V1, st.V2, st.V3})
					// 等待期：服务端给出开放时间点（V2 Unix 秒），直接睡到开放时刻，
					// 避免整段时间每 2 小时盲目 start 一次并固定失败。
					if until, ok := threeWorldWaitUntil(st, time.Now()); ok {
						slog.Info("三界修炼处于等待期，按服务端开放时间唤醒",
							"role_id", session.RoleID(), "wake_at", until.Format(time.RFC3339))
						return scheduler.NewCooldownUntil(until, "三界修炼等待期（按服务端开放时间唤醒）")
					}
				}
			} else if abort := caller.AbortErr(); abort != nil {
				return abort
			}

			// 2. 人界修炼状态。
			infoResp := call(protocol.BuildHumanWorldPracticePacket(), protocol.ActionIDHumanWorldPractice)
			if infoResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("人界修炼面板无回包，稍后重试", "role_id", session.RoleID())
				return scheduler.NewCooldown(30*time.Minute, "人界修炼面板无回包")
			}
			res, vals, err := protocol.ParseHumanWorldPractice(infoResp.Payload)
			if err != nil {
				slog.Warn("人界修炼面板解析失败，稍后重试", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(10*time.Minute, "人界修炼面板解析失败")
			}
			if res != protocol.ThreeWorldSuccess {
				slog.Info("人界修炼不可用，稍后重试", "role_id", session.RoleID(),
					"result", res, "result_text", protocol.ThreeWorldResultText(res))
				return scheduler.NewCooldown(2*time.Hour, "人界修炼未开放")
			}
			slog.Info("人界修炼面板", "role_id", session.RoleID(), "values", vals)

			// 优先使用 529 sub 状态：4 IDLE / 5 PRACTICE / 6 COMPLETE；否则回退到 531 面板。
			state := threeWorldSub
			if state != int32(protocol.ThreeWorldIdle) && state != int32(protocol.ThreeWorldPractice) &&
				state != int32(protocol.ThreeWorldComplete) && len(vals) > 3 {
				state = vals[3]
			}
			switch state {
			case int32(protocol.ThreeWorldIdle):
				startResp := call(protocol.BuildHumanWorldStartPacket(), protocol.ActionIDHumanWorldStart)
				if startResp == nil {
					slog.Info("人界开始修炼无回包，稍后重试", "role_id", session.RoleID())
					return scheduler.NewCooldown(10*time.Minute, "人界开始修炼无回包")
				}
				code, sErr := protocol.ParseActionFirstByte(startResp.Payload, "人界开始修炼")
				if sErr != nil {
					return nil
				}
				slog.Info("人界开始修炼结果", "role_id", session.RoleID(),
					"result", code, "result_text", protocol.ThreeWorldResultText(code))
				if code != protocol.ThreeWorldSuccess {
					return scheduler.NewCooldown(2*time.Hour, "人界开始修炼未成功")
				}
			case int32(protocol.ThreeWorldComplete):
				stopResp := call(protocol.BuildHumanWorldStopPacket(), protocol.ActionIDHumanWorldStop)
				if stopResp == nil {
					slog.Info("人界结算修炼无回包，稍后重试", "role_id", session.RoleID())
					return scheduler.NewCooldown(10*time.Minute, "人界结算修炼无回包")
				}
				code, sErr := protocol.ParseActionFirstByte(stopResp.Payload, "人界结算修炼")
				if sErr != nil {
					return nil
				}
				slog.Info("人界结算修炼结果", "role_id", session.RoleID(),
					"result", code, "result_text", protocol.ThreeWorldResultText(code))
				if code != protocol.ThreeWorldSuccess {
					return scheduler.NewCooldown(2*time.Hour, "人界结算修炼未成功")
				}
			default:
				slog.Info("人界修炼状态无需操作", "role_id", session.RoleID(), "state", state)
			}
			return nil
		},
	)
}
