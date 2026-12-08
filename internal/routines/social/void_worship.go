// 本文件实现仙界虚空/大神榜膜拜 (Mod_StVoid_Base 652 + Mod_GodRankRank_Base 500)。
//
// 652 的正确 Socket 流程是:
//
//	open_panel (652/1) -> 返回 st_info_list 与 like_list
//	like       (652/2) -> 对 st_info_list 中尚未膜拜的 st_uid 点赞，领取奖励
//
// 注意: 652/4 get_world_pk_rank 与 652/3 get_war_power_rank 在官方客户端中
// 由 StVoidRankView 通过 HTTP (server-web/route.php?m=svs|svp) 获取排行榜，
// 不是游戏 Socket 动作；向主服长连接发送 652/4 必然无回包。
// 652 不可用或没有可膜拜对象时，回退到 500/1 大神榜膜拜。
package social

import (
	"context"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// NewVoidWorshipRoutine 构造虚空膜拜任务。
func NewVoidWorshipRoutine() scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	return scheduler.NewBaseRoutine(
		"void_worship",
		"social",
		scheduler.ScheduleCron,
		// 虚空/大神榜在长会话后段易被静默丢弃，登录后尽早执行。
		scheduler.PhasePriority(scheduler.PhaseCoreLoop, 30),
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			caller := kit.NewCaller(ctx, session, callTimeout)
			call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					slog.Info("虚空协议无回包", "role_id", session.RoleID(), "action", act, "err", err)
					return nil
				}
				return resp
			}

			// 0. 先用 0/6 缓存探测混沌虚空(96)是否开放：
			//   - 查询本身失败时直接退避，避免在连接抖动期连续叠加 652/1 + 500/1 两次 8s 超时；
			//   - 明确未开放时直接跳过 652/1 进入 500/1 大神榜兜底，零静默丢包。
			chaosVoidOpen, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDChaosVoid)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("仙界虚空功能开放状态查询失败，稍后重试", "role_id", session.RoleID(), "err", fErr)
				return scheduler.NewCooldown(10*time.Minute, "仙界虚空功能开放状态查询失败")
			}

			// 1. 优先走仙界虚空 652：open_panel 取 st_info_list → like 膜拜。
			if !chaosVoidOpen {
				slog.Info("混沌虚空功能(96)未开放，直接走大神榜膜拜", "role_id", session.RoleID())
			} else if openResp := call(protocol.BuildStVoidOpenPacket(), protocol.ActionIDStVoidOpen); openResp != nil {
				panel, pErr := protocol.ParseStVoidPanelResult(openResp.Payload)
				if pErr != nil {
					slog.Warn("解析仙界虚空面板失败", "role_id", session.RoleID(), "err", pErr)
				} else if panel.Result != protocol.StVoidResultSuccess {
					slog.Info("仙界虚空面板未开放", "role_id", session.RoleID(),
						"result", panel.Result, "result_text", protocol.StVoidResultText(panel.Result))
				} else {
					slog.Info("仙界虚空面板", "role_id", session.RoleID(),
						"st_name", panel.StName, "members", len(panel.Members),
						"liked", len(panel.LikedUIDs))
					liked := make(map[int32]bool, len(panel.LikedUIDs))
					for _, uid := range panel.LikedUIDs {
						liked[uid] = true
					}
					attempts := 0
					skippedLiked := 0
					gotIsLiked := 0
					for _, member := range panel.Members {
						if attempts >= 3 {
							break
						}
						if member.StUID == 0 {
							continue
						}
						if liked[member.StUID] {
							skippedLiked++
							continue
						}
						attempts++
						resp := call(protocol.BuildStVoidLikePacket(member.StUID), protocol.ActionIDStVoidLike)
						if resp == nil {
							if abort := caller.AbortErr(); abort != nil {
								return abort
							}
							break
						}
						got, lErr := protocol.ParseStVoidLikeResult(resp.Payload)
						if lErr != nil {
							slog.Warn("解析仙界虚空膜拜回包失败", "role_id", session.RoleID(), "err", lErr)
							break
						}
						switch got.Result {
						case protocol.StVoidResultSuccess:
							slog.Info("仙界虚空膜拜成功", "role_id", session.RoleID(),
								"st_uid", member.StUID, "nickname", member.Nickname,
								"awards", got.Awards)
							return nil
						case protocol.StVoidResultIsLiked:
							gotIsLiked++
							slog.Info("仙界虚空该玩家已膜拜，尝试下一位",
								"role_id", session.RoleID(), "st_uid", member.StUID)
							continue
						case protocol.StVoidResultPackFull:
							return scheduler.ErrBagFull
						default:
							slog.Info("仙界虚空膜拜未成功",
								"role_id", session.RoleID(), "st_uid", member.StUID,
								"result", got.Result, "result_text", protocol.StVoidResultText(got.Result))
						}
					}
					// 仙界虚空面板中全部可见成员均已膜拜（例如 s0 members=1 liked=1），
					// 说明今日虚空膜拜已完成，无需回退 500/1 大神榜每小时重试。
					if (attempts == 0 && skippedLiked > 0) || (attempts > 0 && gotIsLiked == attempts) {
						slog.Info("仙界虚空今日已全部膜拜完成",
							"role_id", session.RoleID(),
							"members", len(panel.Members),
							"liked", len(panel.LikedUIDs))
						return nil
					}
				}
			} else if abort := caller.AbortErr(); abort != nil {
				return abort
			} else {
				// 混沌虚空功能已开放但 652/1 无回包，说明当前存在服务端抖动或静默丢包，
				// 直接进入冷却重试，不再继续向同条会话叠加一次 8s 的 500/1 超时。
				slog.Info("仙界虚空主面板无回包，稍后重试", "role_id", session.RoleID())
				return scheduler.NewCooldown(30*time.Minute, "仙界虚空主面板无回包")
			}

			// 2. 兜底：大神榜 500/1 worship。
			resp, err := caller.Call(protocol.BuildGodRankWorshipPacket(), protocol.ActionIDGodRankWorship)
			if err != nil || resp == nil {
				if abort, ok := kit.IsAbortErr(err); ok {
					return abort
				}
				slog.Info("大神榜膜拜无回包，稍后重试", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "大神榜膜拜无回包")
			}
			code, pErr := protocol.ParseGodRankResult(resp.Payload)
			if pErr != nil {
				slog.Warn("解析大神榜膜拜回包失败", "role_id", session.RoleID(), "err", pErr)
				return nil
			}
			switch code {
			case protocol.GodRankResultSuccess:
				slog.Info("大神榜膜拜成功", "role_id", session.RoleID())
			case protocol.GodRankResultHasWorshiped:
				slog.Info("大神榜今日已膜拜", "role_id", session.RoleID())
			default:
				slog.Info("大神榜膜拜未成功", "role_id", session.RoleID(),
					"result", code, "result_text", protocol.GodRankResultText(code))
				// 非"已膜拜"的失败码持续出现时按 1 小时重试，避免每轮批次重复请求。
				return scheduler.NewCooldown(time.Hour, "大神榜膜拜失败")
			}
			return nil
		},
	)
}
