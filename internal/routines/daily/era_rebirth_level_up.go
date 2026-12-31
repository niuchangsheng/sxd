// 本文件实现轮回净地·观自在自动突破升级 (Mod_EraRebirthLandAttr_Base, Module 851, 0 元宝)。
//
// 流程对齐官方客户端 EraRebirthLandAttrUpView.onUp / EraRebirthLandStartView.onStart:
//
//	851/0 get_now_season → 851/1 get_panel_info
//	→ 若 is_start_func == 0 则自动 851/2 start_func 开启本赛季轮回净地
//	→ 循环调用 851/3 level_up（升级与突破共用同一接口，仅消耗劫尘/道种/血髓，0 元宝）
//	→ 遇 NOT_ENOUGH_ITEM(4) / MISSION_LIMIT(5) / FAILED(3) / FUNC_NOT_OPEN(1) 收敛。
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

const (
	eraRebirthLevelUpCallTimeout = 8 * time.Second
	eraRebirthMaxLevelUpsPerRun  = 100
)

// NewEraRebirthLevelUpRoutine 构造轮回净地·观自在自动突破升级任务。
func NewEraRebirthLevelUpRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"era_rebirth_level_up",
		"daily",
		scheduler.ScheduleLoop,
		// 略低于 rebirth_land 与 era_rebirth_attr_gift，优先领取挂机奖励与时间道具后再突破升级。
		scheduler.PhasePriority(scheduler.PhaseStandard, -5),
		2*time.Hour,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}
			if session.State() != client.StateActive {
				return nil
			}
			roleID := session.RoleID()

			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDLunHuiJingDi)
			if fErr != nil {
				if abort, ok := kit.IsAbortErr(fErr); ok {
					return abort
				}
				return scheduler.NewCooldown(10*time.Minute, "轮回净地功能开放状态查询失败")
			}
			if !open {
				scheduler.ReportNotOpen(ctx, "轮回净地功能尚未开放")
				return nil
			}

			caller := kit.NewCaller(ctx, session, eraRebirthLevelUpCallTimeout)
			call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					return nil
				}
				return resp
			}

			// 1. 查询当前纪元赛季 (851/0)
			seasonResp := call(protocol.BuildEraRebirthAttrSeasonPacket(), protocol.ActionIDEraRebirthAttrSeason)
			if abort := caller.AbortErr(); abort != nil {
				return abort
			}
			if seasonResp == nil {
				return scheduler.NewCooldown(30*time.Minute, "轮回净地观自在赛季查询无回包")
			}
			season, sErr := protocol.ParseEraRebirthAttrSeason(seasonResp.Payload)
			if sErr != nil {
				return scheduler.NewCooldown(30*time.Minute, "轮回净地观自在赛季解析失败")
			}
			if season <= 0 {
				scheduler.ReportCompleted(ctx, "轮回净地当前处于休赛期")
				return scheduler.NewCooldown(2*time.Hour, "轮回净地当前处于休赛期")
			}

			fetchPanel := func() (*protocol.EraRebirthAttrPanel, error) {
				resp := call(protocol.BuildEraRebirthAttrPanelPacket(), protocol.ActionIDEraRebirthAttrPanel)
				if resp == nil {
					return nil, fmt.Errorf("no response")
				}
				return protocol.ParseEraRebirthAttrPanel(resp.Payload)
			}

			// 2. 拉取观自在属性面板 (851/1)
			panel, pErr := fetchPanel()
			if pErr != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "观自在面板无回包或解析失败")
			}

			// 3. 若本赛季尚未开启轮回净地，自动开启 (851/2)
			if !panel.IsStartFunc {
				startResp := call(protocol.BuildEraRebirthAttrStartFuncPacket(), protocol.ActionIDEraRebirthAttrStartFunc)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if startResp != nil && len(startResp.Payload) > 0 {
					code := startResp.Payload[0]
					slog.Info("轮回净地本赛季自动开启",
						"role_id", roleID,
						"season", season,
						"result", code,
						"result_text", protocol.EraRebirthAttrResultText(code),
					)
					if code == protocol.EraRebirthAttrFuncNotOpen {
						scheduler.ReportNotOpen(ctx, "轮回净地功能尚未开放")
						return nil
					}
					if refreshed, rErr := fetchPanel(); rErr == nil {
						panel = refreshed
					}
				}
			}

			startLevel := panel.Level
			upgraded := 0
			usedTimeItems := int32(0)
			stopReason := ""

			// 4. 循环调用 851/3 level_up 完成连续升级与突破（仅消耗劫尘/道种/血髓，0 元宝）
			for step := 0; step < eraRebirthMaxLevelUpsPerRun && ctx.Err() == nil; step++ {
				resp := call(protocol.BuildEraRebirthAttrLevelUpPacket(), protocol.ActionIDEraRebirthAttrLevelUp)
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				if resp == nil {
					stopReason = "升级请求无回包"
					slog.Warn("观自在突破升级无回包，中止本轮",
						"role_id", roleID,
						"level", panel.Level,
						"upgraded", upgraded,
					)
					break
				}
				res, parseErr := protocol.ParseEraRebirthAttrLevelUp(resp.Payload)
				if parseErr != nil {
					stopReason = "升级回包解析失败"
					break
				}

				switch res.Result {
				case protocol.EraRebirthAttrSuccess:
					upgraded++
					for _, it := range res.UsedItems {
						usedTimeItems += it.Num
					}
					prevLevel := panel.Level
					if refreshed, rErr := fetchPanel(); rErr == nil {
						panel = refreshed
					} else {
						panel.Level++
					}
					slog.Info("轮回净地观自在突破升级成功",
						"role_id", roleID,
						"season", season,
						"level_before", prevLevel,
						"level_after", panel.Level,
						"season_exp", panel.SeasonExp,
						"season_coin", panel.SeasonCoin,
						"season_dan", panel.SeasonDan,
						"used_time_items", len(res.UsedItems),
					)
					if step+1 < eraRebirthMaxLevelUpsPerRun {
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(120 * time.Millisecond):
						}
					}

				case protocol.EraRebirthAttrNotEnoughItem:
					stopReason = "资源不足"
					step = eraRebirthMaxLevelUpsPerRun

				case protocol.EraRebirthAttrMissionLimit:
					stopReason = fmt.Sprintf("需推进无尽洞天关卡（当前第%d关）", panel.MissionLevel)
					step = eraRebirthMaxLevelUpsPerRun

				case protocol.EraRebirthAttrFuncNotOpen:
					scheduler.ReportNotOpen(ctx, "轮回净地观自在功能未开放")
					return scheduler.NewCooldown(2*time.Hour, "轮回净地观自在功能未开放")

				case protocol.EraRebirthAttrFailed:
					stopReason = "已达当前上限"
					step = eraRebirthMaxLevelUpsPerRun

				default:
					stopReason = fmt.Sprintf("%s(%d)", protocol.EraRebirthAttrResultText(res.Result), res.Result)
					step = eraRebirthMaxLevelUpsPerRun
				}
			}

			items := buildEraRebirthLevelUpItems(startLevel, panel, upgraded)
			summary := formatEraRebirthLevelUpSummary(startLevel, panel.Level, upgraded, usedTimeItems, stopReason)
			scheduler.ReportCompleted(ctx, summary, items...)
			slog.Info("轮回净地观自在巡检完成",
				"role_id", roleID,
				"season", season,
				"start_level", startLevel,
				"cur_level", panel.Level,
				"upgraded", upgraded,
				"used_time_items", usedTimeItems,
				"season_exp", panel.SeasonExp,
				"season_coin", panel.SeasonCoin,
				"season_dan", panel.SeasonDan,
				"mission_level", panel.MissionLevel,
				"stop_reason", stopReason,
			)

			// 若本次打满单轮 100 级上限且未遇停止原因，30 秒后继续升级剩余等级。
			if upgraded >= eraRebirthMaxLevelUpsPerRun && stopReason == "" {
				return scheduler.NewCooldown(30*time.Second, "观自在连续升级达单轮上限，稍后继续")
			}
			return nil
		},
	)
}

func formatEraRebirthLevelUpSummary(startLv, curLv int32, upgraded int, usedTimeItems int32, stopReason string) string {
	if upgraded > 0 {
		s := fmt.Sprintf("观自在突破升级：Lv.%d → Lv.%d（+%d 级）", startLv, curLv, upgraded)
		if usedTimeItems > 0 {
			s += fmt.Sprintf("，消耗时间道具 %d 个", usedTimeItems)
		}
		if stopReason != "" {
			s += "，" + stopReason
		}
		return s
	}
	if stopReason != "" {
		return fmt.Sprintf("观自在 Lv.%d（%s）", curLv, stopReason)
	}
	return fmt.Sprintf("观自在 Lv.%d", curLv)
}

func buildEraRebirthLevelUpItems(startLv int32, panel *protocol.EraRebirthAttrPanel, upgraded int) []scheduler.ProgressItem {
	lvDetail := fmt.Sprintf("Lv.%d", panel.Level)
	if upgraded > 0 {
		lvDetail = fmt.Sprintf("Lv.%d → Lv.%d (+%d)", startLv, panel.Level, upgraded)
	}
	return []scheduler.ProgressItem{
		{
			Key:    "level",
			Label:  "观自在等级",
			Status: "done",
			Detail: lvDetail,
		},
		{
			Key:    "resources",
			Label:  "净地资源",
			Status: "done",
			Detail: fmt.Sprintf("劫尘 %d · 道种 %d · 血髓 %d", panel.SeasonExp, panel.SeasonCoin, panel.SeasonDan),
		},
		{
			Key:    "mission",
			Label:  "关卡进度",
			Status: "done",
			Detail: fmt.Sprintf("第 %d 关", panel.MissionLevel),
		},
	}
}
