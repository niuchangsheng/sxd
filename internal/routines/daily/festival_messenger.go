// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「节日商店 · 免费领取节日礼包」(Mod_FestivalMessenger_Base, Module 266 / 0x010A)：
//   - 功能前置：仙界开放 (FunctionID 91, SuperTown)；
//   - 拉取 266/0 主面板获取当前节日 ID、免费节日礼包/惊喜礼包领取状态与今日充值进度；
//   - 节日期间免费调用 266/1 get_award(FESTIVAL=2) 领取「节日神秘大礼包」；
//   - 若角色当天充值已达门槛且尚未领取惊喜礼包，顺手免费调用 266/1 get_award(SURPRISE=3)；
//   - 严守 0 元宝红线：绝不调用 buy_item (266/2) 购买任何元宝折扣商品。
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

// NewFestivalMessengerRoutine 构造节日商店自动领取节日礼包任务 (Mod 266)。
func NewFestivalMessengerRoutine() scheduler.ActivityRoutine {
	const callTimeout = 6 * time.Second

	return scheduler.NewBaseRoutine(
		"festival_messenger",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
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

			caller := kit.NewCaller(ctx, session, callTimeout)
			resp, err := caller.Call(
				protocol.BuildFestivalMessengerGetInfoPacket(),
				protocol.ActionIDFestivalMessengerGetInfo,
			)
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("节日商店面板查询无回包，视为暂未开放",
					"role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "节日商店暂未开放或无回包")
				return nil
			}

			info, err := protocol.ParseFestivalMessengerInfo(resp.Payload)
			if err != nil {
				slog.Warn("节日商店面板回包解析失败",
					"role_id", session.RoleID(), "error", err)
				return err
			}

			if info.FestivalID <= 0 {
				slog.Info("当前不在节日商店活动窗口内", "role_id", session.RoleID())
				scheduler.ReportNotOpen(ctx, "当前不在节日商店开放窗口内")
				return nil
			}

			festLabel := protocol.FormatFestivalLabel(info.FestivalID)
			slog.Info("节日商店面板",
				"role_id", session.RoleID(),
				"festival_id", info.FestivalID,
				"festival", festLabel,
				"gotten", info.Gotten,
				"surprise_gotten", info.SurpriseGotten,
				"charge_ingot", info.ChargeIngot,
				"need_charge_ingot", info.NeedChargeIngot,
				"discount_items", len(info.DiscountItems),
				"surprise_discount_items", len(info.SurpriseDiscountItems),
			)

			items := make([]scheduler.ProgressItem, 0, 3)
			summaryParts := make([]string, 0, 3)
			packFull := false

			// 1. 免费节日礼包 (FESTIVAL=2，0 元宝)
			if info.Gotten {
				items = append(items, scheduler.ProgressItem{
					Key:    "festival_gift",
					Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
					Status: "done",
					Detail: "已领取",
				})
				summaryParts = append(summaryParts, "节日礼包已领取")
			} else {
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				aResp, aErr := caller.Call(
					protocol.BuildFestivalMessengerGetAwardPacket(protocol.FestivalMessengerAwardFestival),
					protocol.ActionIDFestivalMessengerGetAward,
				)
				if aErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("领取节日礼包无回包", "role_id", session.RoleID(), "festival", festLabel, "error", aErr)
					items = append(items, scheduler.ProgressItem{
						Key:    "festival_gift",
						Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
						Status: "blocked",
						Detail: "领取请求无回包",
					})
					summaryParts = append(summaryParts, "节日礼包领取无回包")
				} else if code, pErr := protocol.ParseFestivalMessengerGetAwardResult(aResp.Payload); pErr != nil {
					slog.Warn("领取节日礼包回包解析失败", "role_id", session.RoleID(), "error", pErr)
					items = append(items, scheduler.ProgressItem{
						Key:    "festival_gift",
						Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
						Status: "blocked",
						Detail: "结果解析失败",
					})
					summaryParts = append(summaryParts, "节日礼包解析失败")
				} else {
					switch code {
					case protocol.FestivalMessengerResultSuccess:
						slog.Info("已免费领取节日商店节日礼包",
							"role_id", session.RoleID(), "festival_id", info.FestivalID, "festival", festLabel)
						items = append(items, scheduler.ProgressItem{
							Key:    "festival_gift",
							Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
							Status: "done",
							Detail: "本次免费领取成功",
						})
						summaryParts = append(summaryParts, "本次成功领取节日礼包")
					case protocol.FestivalMessengerResultGotten:
						items = append(items, scheduler.ProgressItem{
							Key:    "festival_gift",
							Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
							Status: "done",
							Detail: "已经领取",
						})
						summaryParts = append(summaryParts, "节日礼包已领取")
					case protocol.FestivalMessengerResultFunctionNotOpen:
						scheduler.ReportNotOpen(ctx, fmt.Sprintf("%s 节日商店尚未开放", festLabel))
						return nil
					case protocol.FestivalMessengerResultPackageFull:
						packFull = true
						slog.Warn("领取节日礼包时背包已满", "role_id", session.RoleID(), "festival", festLabel)
						items = append(items, scheduler.ProgressItem{
							Key:    "festival_gift",
							Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
							Status: "blocked",
							Detail: "背包已满，待清理后重试",
						})
						summaryParts = append(summaryParts, "背包已满待重试")
					case protocol.FestivalMessengerResultFailure:
						// 节日预告倒计时期间尚未到节日当天 00:00 时，服务端会返回 FAILURE(6)
						slog.Info("节日礼包当前暂不可领（可能尚在节日预告倒计时中）",
							"role_id", session.RoleID(), "festival_id", info.FestivalID, "festival", festLabel)
						items = append(items, scheduler.ProgressItem{
							Key:    "festival_gift",
							Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
							Status: "skipped",
							Detail: "尚在节日预告倒计时中，节日当天自动领取",
						})
						summaryParts = append(summaryParts, "预告倒计时中（节日当天可领）")
					default:
						desc := protocol.FestivalMessengerResultDesc(code)
						slog.Info("领取节日礼包返回非成功状态",
							"role_id", session.RoleID(), "festival", festLabel, "code", code, "reason", desc)
						items = append(items, scheduler.ProgressItem{
							Key:    "festival_gift",
							Label:  fmt.Sprintf("%s · 节日神秘大礼包", festLabel),
							Status: "skipped",
							Detail: desc,
						})
						summaryParts = append(summaryParts, "节日礼包: "+desc)
					}
				}
			}

			// 2. 惊喜礼包 (SURPRISE=3)：仅当今日充值已自然达标时免费顺手领取（0 元宝消费）
			if info.SurpriseGotten {
				items = append(items, scheduler.ProgressItem{
					Key:    "surprise_gift",
					Label:  "节日惊喜礼包",
					Status: "done",
					Detail: "已领取",
				})
			} else if info.NeedChargeIngot > 0 && info.ChargeIngot >= info.NeedChargeIngot {
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				sResp, sErr := caller.Call(
					protocol.BuildFestivalMessengerGetAwardPacket(protocol.FestivalMessengerAwardSurprise),
					protocol.ActionIDFestivalMessengerGetAward,
				)
				if sErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					items = append(items, scheduler.ProgressItem{
						Key:    "surprise_gift",
						Label:  "节日惊喜礼包",
						Status: "skipped",
						Detail: "领取请求无回包",
					})
				} else if code, pErr := protocol.ParseFestivalMessengerGetAwardResult(sResp.Payload); pErr == nil {
					switch code {
					case protocol.FestivalMessengerResultSuccess:
						slog.Info("已免费领取节日惊喜礼包",
							"role_id", session.RoleID(), "festival", festLabel,
							"charge_ingot", info.ChargeIngot, "need_charge_ingot", info.NeedChargeIngot)
						items = append(items, scheduler.ProgressItem{
							Key:    "surprise_gift",
							Label:  "节日惊喜礼包",
							Status: "done",
							Detail: fmt.Sprintf("充值达标 (%d/%d)，本次领取成功", info.ChargeIngot, info.NeedChargeIngot),
						})
						summaryParts = append(summaryParts, "已领惊喜礼包")
					case protocol.FestivalMessengerResultGotten:
						items = append(items, scheduler.ProgressItem{
							Key:    "surprise_gift",
							Label:  "节日惊喜礼包",
							Status: "done",
							Detail: "已经领取",
						})
					case protocol.FestivalMessengerResultPackageFull:
						packFull = true
						items = append(items, scheduler.ProgressItem{
							Key:    "surprise_gift",
							Label:  "节日惊喜礼包",
							Status: "blocked",
							Detail: "背包已满，待清理后重试",
						})
					default:
						items = append(items, scheduler.ProgressItem{
							Key:    "surprise_gift",
							Label:  "节日惊喜礼包",
							Status: "skipped",
							Detail: protocol.FestivalMessengerResultDesc(code),
						})
					}
				}
			} else {
				items = append(items, scheduler.ProgressItem{
					Key:    "surprise_gift",
					Label:  "节日惊喜礼包",
					Status: "skipped",
					Detail: fmt.Sprintf("今日充值 %d/%d 元宝未达门槛（仅免费领，不消费元宝）", info.ChargeIngot, info.NeedChargeIngot),
				})
			}

			// 3. 折扣商城提示（全为元宝档，严守 0 元宝红线，仅展示）
			totalDiscount := len(info.DiscountItems) + len(info.SurpriseDiscountItems)
			if totalDiscount > 0 {
				items = append(items, scheduler.ProgressItem{
					Key:    "discount_shop",
					Label:  fmt.Sprintf("节日折扣商城 (%d 件)", totalDiscount),
					Status: "skipped",
					Detail: "全为元宝折扣商品，按 0 元宝红线跳过购买",
				})
			}

			summary := fmt.Sprintf("%s：%s", festLabel, strings.Join(summaryParts, " · "))
			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    summary,
					Items:      items,
				})
				return scheduler.NewCooldown(2*time.Hour, "节日礼包领取时背包已满")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			return nil
		},
		scheduler.WithFunctionIDBestEffort(protocol.FunctionIDSuperTown),
	)
}
