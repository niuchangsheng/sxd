// 本文件实现圣盟膜拜/圣盟祭祀灵兽 (Mod_SaUnionWorship_Base, Module 419)。
//
// 官方流程 (Main.swf::SaUnionWorshipView / SaUnionWorshipData 实机对齐)：
//
//	全部动作走圣域跨服会话 (SOCKETSAINTAREA = 2, OpenSaintAreaSession):
//	  419/1 open_panel req=[]            -> [Int×11]:
//	    left_coin_times, left_ingot_times, total_times,
//	    coin_cost, ingot_cost, coin_add_times, ingot_add_times,
//	    coin_exp, ingot_exp, coin_contribute, ingot_contribute
//	  419/2 worship    req=[UByte type]  -> [UByte result, Array<[Int item_id, Int count]>]
//
// 仅使用 type=0 (SaUnionWorshipUseCoin) 铜钱档；type=1 元宝档永久禁用。
package social

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	// saUnionWorshipSaintTimeout 圣域跨服会话建立与整轮祭祀生命周期预算。
	saUnionWorshipSaintTimeout = 30 * time.Second
	// saUnionWorshipCallTimeout 单次圣域协议请求超时。
	saUnionWorshipCallTimeout = 8 * time.Second
	// saUnionWorshipMaxCoinPerRun 单轮最多连续铜钱祭祀次数安全上限。
	saUnionWorshipMaxCoinPerRun = 5
)

// openSaUnionWorshipSaintSession 建立圣域跨服会话；单测可替换。
var openSaUnionWorshipSaintSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
	return s.OpenSaintAreaSession(ctx)
}

// NewSaUnionWorshipRoutine 构造圣盟祭祀灵兽（铜钱档）任务。
func NewSaUnionWorshipRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"sa_union_worship",
		"social",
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

			// 1. 圣域功能开放检查 (FunctionIDSaintArea = 165)。
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDSaintArea)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("圣域功能开放状态查询失败，稍后重试", "role_id", session.RoleID(), "err", fErr)
				return scheduler.NewCooldown(10*time.Minute, "圣域功能开放状态查询失败")
			}
			if !open {
				slog.Info("圣域功能未开放，跳过圣盟祭祀",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDSaintArea)
				return scheduler.ErrConditionNotMet
			}

			// 2. 建立圣域跨服会话（生命周期覆盖整轮 419/1 与 419/2 调用）。
			saCtx, saCancel := context.WithTimeout(ctx, saUnionWorshipSaintTimeout)
			defer saCancel()
			sa, saErr := openSaUnionWorshipSaintSession(saCtx, session)
			if saErr != nil {
				if errors.Is(saErr, client.ErrSaintAreaCredentialMissing) {
					slog.Info("当前角色/区服圣域凭据为空（未开放圣域），跳过圣盟祭祀",
						"role_id", session.RoleID())
					return scheduler.ErrConditionNotMet
				}
				if abortErr, ok := kit.IsAbortErr(saErr); ok {
					return abortErr
				}
				slog.Warn("建立圣盟祭祀圣域会话失败，稍后重试", "role_id", session.RoleID(), "err", saErr)
				return scheduler.NewCooldown(30*time.Minute, "圣盟祭祀圣域会话建立失败")
			}
			if sa == nil {
				return scheduler.NewCooldown(30*time.Minute, "圣盟祭祀圣域会话为空")
			}
			if sa != session {
				defer sa.Close()
			}

			caller := kit.NewCaller(saCtx, sa, saUnionWorshipCallTimeout)
			call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					slog.Info("圣盟祭祀协议无回包", "role_id", session.RoleID(),
						"action", act, "err", err)
					return nil
				}
				return resp
			}

			// 3. 查询 419/1 open_panel，按 left_coin_times 连续完成免费/铜钱档祭祀。
			done := 0
			for round := 0; round < saUnionWorshipMaxCoinPerRun; round++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				panelResp := call(protocol.BuildSaUnionWorshipPanelPacket(), protocol.ActionIDSaUnionWorshipPanel)
				if panelResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					return scheduler.HandleSilentDropCtx(ctx, session, "sa_union_worship", 3,
						30*time.Minute, "圣盟祭祀面板无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "sa_union_worship")

				panel, pErr := protocol.ParseSaUnionWorshipPanelInfo(panelResp.Payload)
				if pErr != nil {
					slog.Warn("解析圣盟祭祀面板失败", "role_id", session.RoleID(), "err", pErr)
					return scheduler.NewCooldown(30*time.Minute, "圣盟祭祀面板解析失败")
				}
				slog.Info("圣盟祭祀面板", "role_id", session.RoleID(),
					"left_coin_times", panel.LeftCoinTimes,
					"left_ingot_times", panel.LeftIngotTimes,
					"total_times", panel.TotalTimes,
					"coin_cost", panel.CoinCost,
					"coin_exp", panel.CoinExp,
					"coin_contribute", panel.CoinContribute)

				if panel.LeftCoinTimes <= 0 {
					if done == 0 && panel.IsUnavailable() {
						slog.Info("未加入圣盟或圣盟祭祀未开放（面板全零），6 小时后复查",
							"role_id", session.RoleID())
						return scheduler.NewCooldown(6*time.Hour, "圣盟祭祀未开放或未加入圣盟")
					}
					slog.Info("圣盟祭祀铜钱次数已用完，等待次日刷新",
						"role_id", session.RoleID(), "done_this_run", done,
						"total_times", panel.TotalTimes)
					return nil
				}

				if coins := session.GetPlayerState().Coins; coins > 0 && panel.CoinCost > 0 && coins < int64(panel.CoinCost) {
					slog.Info("铜钱不足，跳过圣盟祭祀", "role_id", session.RoleID(),
						"coins", coins, "coin_cost", panel.CoinCost, "done_this_run", done)
					return scheduler.NewCooldown(2*time.Hour, "圣盟祭祀铜钱不足")
				}

				// 4. 发起 419/2 worship(COIN=0)；严禁使用 INGOT=1。
				wResp := call(protocol.BuildSaUnionWorshipPacket(protocol.SaUnionWorshipUseCoin),
					protocol.ActionIDSaUnionWorship)
				if wResp == nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					return scheduler.HandleSilentDropCtx(ctx, session, "sa_union_worship", 3,
						30*time.Minute, "圣盟祭祀无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "sa_union_worship")

				res, rErr := protocol.ParseSaUnionWorshipResponse(wResp.Payload)
				if rErr != nil {
					slog.Warn("解析圣盟祭祀回包失败", "role_id", session.RoleID(),
						"err", rErr, "payload_hex", hex.EncodeToString(wResp.Payload))
					return scheduler.NewCooldown(30*time.Minute, "圣盟祭祀回包解析失败")
				}
				switch res.Result {
				case protocol.SaUnionWorshipResultSuccess:
					done++
					slog.Info("圣盟祭祀成功", "role_id", session.RoleID(),
						"done_this_run", done, "coin_cost", panel.CoinCost,
						"awards", len(res.Awards),
						"payload_hex", hex.EncodeToString(wResp.Payload))
					if panel.LeftCoinTimes <= 1 {
						return nil
					}
				case protocol.SaUnionWorshipResultNoCoin:
					slog.Info("圣盟祭祀返回铜钱不足，2 小时后再试", "role_id", session.RoleID(), "done_this_run", done)
					return scheduler.NewCooldown(2*time.Hour, "圣盟祭祀铜钱不足")
				case protocol.SaUnionWorshipResultPackFull:
					return scheduler.ErrBagFull
				case protocol.SaUnionWorshipResultJoinToday, protocol.SaUnionWorshipResultNoTime, protocol.SaUnionWorshipResultIsVoted:
					slog.Info("圣盟祭祀今日已完成或不可参与", "role_id", session.RoleID(),
						"result", res.Result, "result_text", protocol.SaUnionWorshipResultText(res.Result),
						"done_this_run", done)
					return nil
				case protocol.SaUnionWorshipResultNoIngot:
					slog.Warn("圣盟祭祀铜钱档异常返回元宝不足，立即停止", "role_id", session.RoleID())
					return nil
				default:
					slog.Info("圣盟祭祀未成功，6 小时后再试", "role_id", session.RoleID(),
						"result", res.Result, "result_text", protocol.SaUnionWorshipResultText(res.Result),
						"done_this_run", done)
					return scheduler.NewCooldown(6*time.Hour, "圣盟祭祀业务失败")
				}
			}
			return nil
		},
	)
}
