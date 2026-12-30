// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「拨云见日」(Mod_ClearClouds_Base, Module 608 / 0x0260)：
//   - 拉取 608/1 open_panel，若活动未开放或无回包则优雅标记未开放；
//   - 拉取 608/7 open_buy_panel，当活跃度 >= 600 且今日尚未领取时，自动调用 608/8 buy_gift(1)
//     领取活跃度免费探云令礼包（每日 3 枚探云令，严格白名单 gift_id=1，绝不购买任何元宝/充值礼包）；
//   - 若当前层尚未选定探云大奖 (big_award_id == 0)，自动拉取 608/2 big_award_list 按配置优先级或
//     智能高阶未达上限策略调用 608/3 select_big_award 选定大奖，再调用 608/4 start_confirm 开启本层；
//   - 循环消耗手中探云令调用 608/5 find_treasure 逐格探索 (1..36)，探得本层大奖 (big_flag == 1) 后
//     自动调用 608/6 into_next_floor 进入下一重云界并继续选大奖与探索；
//   - 自动调用 608/9 get_extra_award 领取所有已达标的累计探云次数额外奖励（20/50/80/120/160/220 次）；
//   - 若当日尚未领满活跃度探云令礼包 (active_degree < 600)，自动进入 45 分钟冷却，待活跃度达标后自动补领并探索；
//   - 严守 0 元宝红线。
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
	clearCloudsCallTimeout     = 6 * time.Second
	clearCloudsWaitActCooldown = 45 * time.Minute
	clearCloudsPackCooldown    = 30 * time.Minute
	clearCloudsMaxExploresRun  = 60
)

// ClearCloudsConfig 控制拨云见日探云大奖自选优先级。
type ClearCloudsConfig struct {
	// BigAwardIDs 优先选择的探云大奖 ID 列表（按顺序匹配当前层已解锁且未达选择上限的大奖；
	// 留空或全部已达上限时自动从当前层最高解锁档位中择优选取，最后兜底 ID=1 元气丹小礼包）。
	BigAwardIDs []int32
}

// DefaultClearCloudsConfig 返回默认拨云见日配置（智能高阶优先）。
func DefaultClearCloudsConfig() ClearCloudsConfig {
	return ClearCloudsConfig{}
}

func clearCloudsBigAwardLabel(id int32) string {
	if def, ok := protocol.LookupClearCloudsBigAward(id); ok {
		return fmt.Sprintf("%s×%d(#%d)", def.ItemName, def.ItemNum, def.ID)
	}
	if id <= 0 {
		return "未选择"
	}
	return fmt.Sprintf("大奖#%d", id)
}

func countClearCloudsOpenedGrids(panel *protocol.ClearCloudsPanel) int {
	if panel == nil {
		return 0
	}
	cnt := 0
	for _, g := range panel.AwardList {
		if g.ItemID > 0 {
			cnt++
		}
	}
	return cnt
}

func hasClearCloudsFoundBigAward(panel *protocol.ClearCloudsPanel) bool {
	if panel == nil {
		return false
	}
	for _, g := range panel.AwardList {
		if g.ItemID > 0 && g.BigFlag == 1 {
			return true
		}
	}
	return false
}

func pickNextClearCloudsGrid(panel *protocol.ClearCloudsPanel) (int32, bool) {
	if panel == nil {
		return 0, false
	}
	// 官方 open_panel 返回全部 36 格，未翻开格子 item_id == 0，已翻开格子 item_id > 0。
	opened := make(map[int32]bool, len(panel.AwardList))
	for _, g := range panel.AwardList {
		if g.ItemID > 0 {
			opened[g.GridID] = true
		}
	}
	for g := int32(1); g <= protocol.ClearCloudsGridCount; g++ {
		if !opened[g] {
			return g, true
		}
	}
	return 0, false
}

func markClearCloudsGridOpened(panel *protocol.ClearCloudsPanel, aw protocol.ClearCloudsOpenedGrid) {
	if panel == nil {
		return
	}
	if aw.ItemID <= 0 {
		aw.ItemID = 1
	}
	for i := range panel.AwardList {
		if panel.AwardList[i].GridID == aw.GridID {
			panel.AwardList[i] = aw
			return
		}
	}
	panel.AwardList = append(panel.AwardList, aw)
}

// selectClearCloudsBigAwardID 按用户优先级 -> 当前层已解锁最高阶限量大奖 -> 兜底 ID=1 选择本层探云大奖。
func selectClearCloudsBigAwardID(floor int32, selectTimes map[int32]int32, preferredIDs []int32) (protocol.ClearCloudsBigAwardDef, bool) {
	if floor <= 0 {
		floor = 1
	}
	canSelect := func(def protocol.ClearCloudsBigAwardDef) bool {
		if def.FloorLimit > floor {
			return false
		}
		used := selectTimes[def.ID]
		return used < def.SelectLimit
	}

	// 1. 优先匹配用户配置的探云大奖顺序
	for _, wantID := range preferredIDs {
		if def, ok := protocol.LookupClearCloudsBigAward(wantID); ok && canSelect(def) {
			return def, true
		}
	}

	// 2. 智能默认：优先当前层已解锁的最高阶限量大奖（ID 越靠后通常越稀有；ID=1 limit=99 作为最终兜底）
	var best *protocol.ClearCloudsBigAwardDef
	for i := range protocol.ClearCloudsBigAwards {
		def := protocol.ClearCloudsBigAwards[i]
		if !canSelect(def) {
			continue
		}
		isUnlimitedFallback := def.SelectLimit >= 99
		if best == nil {
			c := def
			best = &c
			continue
		}
		bestFallback := best.SelectLimit >= 99
		if bestFallback && !isUnlimitedFallback {
			c := def
			best = &c
			continue
		}
		if !bestFallback && isUnlimitedFallback {
			continue
		}
		if def.FloorLimit > best.FloorLimit || (def.FloorLimit == best.FloorLimit && def.ID > best.ID) {
			c := def
			best = &c
		}
	}
	if best != nil {
		return *best, true
	}
	return protocol.ClearCloudsBigAwardDef{}, false
}

// NewClearCloudsRoutine 构造「拨云见日」自动化例程 (Mod 608)。
func NewClearCloudsRoutine(cfg ClearCloudsConfig) scheduler.ActivityRoutine {
	preferredIDs := append([]int32(nil), cfg.BigAwardIDs...)
	return scheduler.NewBaseRoutine(
		"clear_clouds",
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

			caller := kit.NewCaller(ctx, session, clearCloudsCallTimeout)

			fetchPanel := func() (*protocol.ClearCloudsPanel, error) {
				resp, err := caller.Call(
					protocol.BuildClearCloudsOpenPanelPacket(),
					protocol.ActionIDClearCloudsOpenPanel,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, err
				}
				return protocol.ParseClearCloudsOpenPanel(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("拨云见日面板查询无回包，视为暂未开放", "role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "拨云见日活动暂未开放或无回包")
				return nil
			}
			if panel.Result != protocol.ClearCloudsResultSuccess || panel.Floor <= 0 {
				slog.Info("当前不在拨云见日活动窗口内",
					"role_id", session.RoleID(),
					"result", protocol.ClearCloudsResultName(panel.Result),
					"floor", panel.Floor,
				)
				scheduler.ReportNotOpen(ctx, fmt.Sprintf("拨云见日暂未开放（%s）", protocol.ClearCloudsResultName(panel.Result)))
				return nil
			}

			var (
				freeGiftClaimed   bool
				freeGiftAlready   bool
				waitingActiveGift bool
				activeDegree      int32
				exploresDone      int
				bigAwardsHit      int
				floorsAdvanced    int
				extrasClaimed     int
				packFull          bool
			)

			// 1. 每日从探云礼包领取 600 活跃度免费探云令 (严格白名单 gift_id=1，0 元宝)
			bpResp, bpErr := caller.Call(
				protocol.BuildClearCloudsOpenBuyPanelPacket(),
				protocol.ActionIDClearCloudsOpenBuyPanel,
			)
			if bpErr != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("拨云见日探云礼包面板查询失败", "role_id", session.RoleID(), "error", bpErr)
			} else if bp, parseErr := protocol.ParseClearCloudsBuyPanel(bpResp.Payload); parseErr == nil && bp.Result == protocol.ClearCloudsResultSuccess {
				activeDegree = bp.ActiveDegree
				if bp.BuyTimes[protocol.ClearCloudsFreeActiveGiftID] >= protocol.ClearCloudsFreeActiveGiftLimit {
					freeGiftAlready = true
				} else if bp.ActiveDegree < protocol.ClearCloudsFreeActiveGiftNeedDegree {
					waitingActiveGift = true
					slog.Info("拨云见日活跃度暂未满 600，待活跃度达标后补领探云令",
						"role_id", session.RoleID(), "active_degree", bp.ActiveDegree)
				} else {
					buyResp, buyErr := caller.Call(
						protocol.BuildClearCloudsBuyGiftPacket(protocol.ClearCloudsFreeActiveGiftID),
						protocol.ActionIDClearCloudsBuyGift,
					)
					if buyErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Warn("拨云见日领取活跃度探云令失败", "role_id", session.RoleID(), "error", buyErr)
					} else if code, cErr := protocol.ParseClearCloudsResult(buyResp.Payload); cErr == nil {
						switch code {
						case protocol.ClearCloudsResultSuccess:
							freeGiftClaimed = true
							freeGiftAlready = true
							slog.Info("拨云见日活跃度免费探云令领取成功 (+3 探云令)",
								"role_id", session.RoleID(), "active_degree", bp.ActiveDegree)
						case protocol.ClearCloudsResultBuyLimit, protocol.ClearCloudsResultIsGot:
							freeGiftAlready = true
						case protocol.ClearCloudsResultLessDegree:
							waitingActiveGift = true
						case protocol.ClearCloudsResultItemPackFull, protocol.ClearCloudsResultNoEmptyGrid:
							packFull = true
							slog.Warn("拨云见日领取探云令时背包已满", "role_id", session.RoleID())
						default:
							slog.Info("拨云见日活跃度探云令暂不可领",
								"role_id", session.RoleID(), "code", code, "reason", protocol.ClearCloudsResultName(code))
						}
					}
				}
			}

			// 领取探云令后刷新主面板以同步最新 token_num
			if freeGiftClaimed && !packFull {
				if refreshed, refErr := fetchPanel(); refErr == nil && refreshed != nil && refreshed.Result == protocol.ClearCloudsResultSuccess {
					panel = refreshed
				} else if abort := caller.AbortErr(); abort != nil {
					return abort
				}
			}

			// 辅助：若当前层未选探云大奖则选大奖，若未确认开启则确认开启
			ensureFloorReady := func() bool {
				if panel.BigAwardID <= 0 {
					listResp, lErr := caller.Call(
						protocol.BuildClearCloudsBigAwardListPacket(),
						protocol.ActionIDClearCloudsBigAwardList,
					)
					selectTimes := map[int32]int32{}
					if lErr == nil {
						if parsed, pErr := protocol.ParseClearCloudsBigAwardList(listResp.Payload); pErr == nil && parsed.Result == protocol.ClearCloudsResultSuccess {
							selectTimes = parsed.SelectTimes
						}
					} else if abort := caller.AbortErr(); abort != nil {
						return false
					}
					chosen, ok := selectClearCloudsBigAwardID(panel.Floor, selectTimes, preferredIDs)
					if !ok {
						slog.Warn("拨云见日未能为当前层找到可用探云大奖", "role_id", session.RoleID(), "floor", panel.Floor)
						return false
					}
					selResp, sErr := caller.Call(
						protocol.BuildClearCloudsSelectBigAwardPacket(chosen.ID),
						protocol.ActionIDClearCloudsSelectBigAward,
					)
					if sErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return false
						}
						slog.Warn("拨云见日选择探云大奖失败", "role_id", session.RoleID(), "floor", panel.Floor, "award_id", chosen.ID, "error", sErr)
						return false
					}
					code, _ := protocol.ParseClearCloudsResult(selResp.Payload)
					if code != protocol.ClearCloudsResultSuccess {
						slog.Warn("拨云见日选择探云大奖未成功",
							"role_id", session.RoleID(), "floor", panel.Floor, "award_id", chosen.ID,
							"code", code, "reason", protocol.ClearCloudsResultName(code))
						return false
					}
					panel.BigAwardID = chosen.ID
					slog.Info("拨云见日已选定本层探云大奖",
						"role_id", session.RoleID(), "floor", panel.Floor, "award", clearCloudsBigAwardLabel(chosen.ID))
					select {
					case <-ctx.Done():
						return false
					case <-time.After(180 * time.Millisecond):
					}
				}
				if panel.ConfirmFlag == 0 {
					cResp, cErr := caller.Call(
						protocol.BuildClearCloudsStartConfirmPacket(),
						protocol.ActionIDClearCloudsStartConfirm,
					)
					if cErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return false
						}
						slog.Warn("拨云见日开启本层探索失败", "role_id", session.RoleID(), "floor", panel.Floor, "error", cErr)
						return false
					}
					code, _ := protocol.ParseClearCloudsResult(cResp.Payload)
					if code != protocol.ClearCloudsResultSuccess {
						slog.Warn("拨云见日确认开启本层未成功",
							"role_id", session.RoleID(), "floor", panel.Floor,
							"code", code, "reason", protocol.ClearCloudsResultName(code))
						return false
					}
					panel.ConfirmFlag = 1
					slog.Info("拨云见日已开启本层云界探索",
						"role_id", session.RoleID(), "floor", panel.Floor, "award", clearCloudsBigAwardLabel(panel.BigAwardID))
					select {
					case <-ctx.Done():
						return false
					case <-time.After(180 * time.Millisecond):
					}
				}
				return true
			}

			advanceFloorIfBigAwardFound := func() bool {
				if !hasClearCloudsFoundBigAward(panel) && countClearCloudsOpenedGrids(panel) < protocol.ClearCloudsGridCount {
					return false
				}
				nfResp, nfErr := caller.Call(
					protocol.BuildClearCloudsIntoNextFloorPacket(),
					protocol.ActionIDClearCloudsIntoNextFloor,
				)
				if nfErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return false
					}
					slog.Warn("拨云见日进入下一层失败", "role_id", session.RoleID(), "floor", panel.Floor, "error", nfErr)
					return false
				}
				code, _ := protocol.ParseClearCloudsResult(nfResp.Payload)
				if code != protocol.ClearCloudsResultSuccess {
					slog.Info("拨云见日暂无法进入下一层",
						"role_id", session.RoleID(), "floor", panel.Floor, "code", code, "reason", protocol.ClearCloudsResultName(code))
					return false
				}
				floorsAdvanced++
				slog.Info("拨云见日已进入下一重云界", "role_id", session.RoleID(), "prev_floor", panel.Floor)
				select {
				case <-ctx.Done():
					return false
				case <-time.After(200 * time.Millisecond):
				}
				if refreshed, refErr := fetchPanel(); refErr == nil && refreshed != nil && refreshed.Result == protocol.ClearCloudsResultSuccess {
					panel = refreshed
					return true
				}
				return false
			}

			slog.Info("拨云见日当前状态",
				"role_id", session.RoleID(),
				"season", panel.NowSeason,
				"floor", panel.Floor,
				"big_award", clearCloudsBigAwardLabel(panel.BigAwardID),
				"confirm_flag", panel.ConfirmFlag,
				"token_num", panel.TokenNum,
				"total_times", panel.TotalTimes,
				"opened_grids", countClearCloudsOpenedGrids(panel),
				"active_degree", activeDegree,
			)

			// 2. 先选定探云大奖并开启本层，再消耗全部探云令探索；探得大奖自动进入下一层
			if !packFull {
				// 若上一轮刚抽到大奖但尚未进下一层，先自动进下一层
				if hasClearCloudsFoundBigAward(panel) {
					advanceFloorIfBigAwardFound()
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
				}
				// 无论当前是否有探云令，确保本层已选定探云大奖并开启探索（满足「先选择探云大奖」）
				if panel.BigAwardID <= 0 || panel.ConfirmFlag == 0 {
					ensureFloorReady()
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
				}

				for step := 0; step < clearCloudsMaxExploresRun && !packFull && panel.TokenNum > 0; step++ {
					if hasClearCloudsFoundBigAward(panel) {
						if !advanceFloorIfBigAwardFound() {
							break
						}
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
					}
					if panel.BigAwardID <= 0 || panel.ConfirmFlag == 0 {
						if !ensureFloorReady() {
							break
						}
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
					}
					gridID, ok := pickNextClearCloudsGrid(panel)
					if !ok {
						if !advanceFloorIfBigAwardFound() {
							break
						}
						continue
					}
					fResp, fErr := caller.Call(
						protocol.BuildClearCloudsFindTreasurePacket(gridID),
						protocol.ActionIDClearCloudsFindTreasure,
					)
					if fErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						slog.Warn("拨云见日探索格子失败", "role_id", session.RoleID(), "floor", panel.Floor, "grid_id", gridID, "error", fErr)
						break
					}
					fr, pErr := protocol.ParseClearCloudsFindResult(fResp.Payload)
					if pErr != nil {
						slog.Warn("拨云见日探索响应解析失败", "role_id", session.RoleID(), "error", pErr)
						break
					}
					switch fr.Result {
					case protocol.ClearCloudsResultSuccess:
						exploresDone++
						if panel.TokenNum > 0 {
							panel.TokenNum--
						}
						panel.TotalTimes++
						gotBig := false
						for _, aw := range fr.Awards {
							markClearCloudsGridOpened(panel, aw)
							if aw.BigFlag == 1 {
								gotBig = true
								bigAwardsHit++
							}
						}
						if len(fr.Awards) == 0 {
							markClearCloudsGridOpened(panel, protocol.ClearCloudsOpenedGrid{GridID: gridID, ItemID: 1})
						}
						slog.Info("拨云见日探索成功",
							"role_id", session.RoleID(),
							"floor", panel.Floor,
							"grid_id", gridID,
							"got_big_award", gotBig,
							"token_left", panel.TokenNum,
							"explores_done", exploresDone,
						)
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(200 * time.Millisecond):
						}
						if gotBig {
							if advanceFloorIfBigAwardFound() {
								ensureFloorReady()
							}
							if abort := caller.AbortErr(); abort != nil {
								return abort
							}
						}
					case protocol.ClearCloudsResultLessToken:
						panel.TokenNum = 0
					case protocol.ClearCloudsResultItemPackFull, protocol.ClearCloudsResultNoEmptyGrid:
						packFull = true
						slog.Warn("拨云见日探索时背包已满，延后重试", "role_id", session.RoleID())
					case protocol.ClearCloudsResultGotBigAward:
						if !advanceFloorIfBigAwardFound() {
							step = clearCloudsMaxExploresRun
						}
					default:
						slog.Info("拨云见日探索终止",
							"role_id", session.RoleID(),
							"floor", panel.Floor,
							"grid_id", gridID,
							"code", fr.Result,
							"reason", protocol.ClearCloudsResultName(fr.Result),
						)
						step = clearCloudsMaxExploresRun
					}
				}
			}

			// 3. 刷新主面板并领取已达标的累计探云次数额外奖励 (608/9)
			if exploresDone > 0 && !packFull {
				if refreshed, refErr := fetchPanel(); refErr == nil && refreshed != nil && refreshed.Result == protocol.ClearCloudsResultSuccess {
					panel = refreshed
				} else if abort := caller.AbortErr(); abort != nil {
					return abort
				}
			}

			claimedExtraSet := make(map[int32]bool, len(panel.ClaimedExtras))
			for _, id := range panel.ClaimedExtras {
				claimedExtraSet[id] = true
			}
			seasonExtras := protocol.ClearCloudsExtraAwardsForSeason(panel.NowSeason)
			for _, tier := range seasonExtras {
				if packFull || claimedExtraSet[tier.ID] || panel.TotalTimes < tier.Times {
					continue
				}
				eResp, eErr := caller.Call(
					protocol.BuildClearCloudsGetExtraAwardPacket(tier.ID),
					protocol.ActionIDClearCloudsGetExtraAward,
				)
				if eErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("拨云见日领取累计次数额外奖励失败", "role_id", session.RoleID(), "extra_id", tier.ID, "error", eErr)
					continue
				}
				code, _ := protocol.ParseClearCloudsResult(eResp.Payload)
				switch code {
				case protocol.ClearCloudsResultSuccess:
					extrasClaimed++
					claimedExtraSet[tier.ID] = true
					slog.Info("拨云见日累计探索额外奖励领取成功",
						"role_id", session.RoleID(), "extra_id", tier.ID, "need_times", tier.Times, "item_id", tier.ItemID, "item_num", tier.ItemNum)
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(180 * time.Millisecond):
					}
				case protocol.ClearCloudsResultIsGot:
					claimedExtraSet[tier.ID] = true
				case protocol.ClearCloudsResultItemPackFull, protocol.ClearCloudsResultNoEmptyGrid:
					packFull = true
					slog.Warn("拨云见日领取额外奖励时背包已满", "role_id", session.RoleID(), "extra_id", tier.ID)
				default:
					slog.Info("拨云见日额外奖励暂不可领",
						"role_id", session.RoleID(), "extra_id", tier.ID, "code", code, "reason", protocol.ClearCloudsResultName(code))
				}
			}

			// 4. 结构化进度汇报与冷却策略
			giftStatus := "waiting"
			giftDetail := fmt.Sprintf("当日活跃 %d/600，达标后自动领 3 探云令", activeDegree)
			if freeGiftAlready {
				giftStatus = "done"
				if freeGiftClaimed {
					giftDetail = fmt.Sprintf("已领今日活跃度探云令×3（本次 +3，活跃 %d）", activeDegree)
				} else {
					giftDetail = fmt.Sprintf("今日活跃度探云令已领取（活跃 %d）", activeDegree)
				}
			} else if packFull {
				giftStatus = "blocked"
				giftDetail = "背包已满待领取活跃度探云令"
			}

			exploreStatus := "done"
			if packFull {
				exploreStatus = "blocked"
			} else if waitingActiveGift || panel.TokenNum > 0 {
				exploreStatus = "waiting"
			}

			extraDone := 0
			for _, t := range seasonExtras {
				if claimedExtraSet[t.ID] {
					extraDone++
				}
			}
			extraStatus := "done"
			if packFull && extraDone < len(seasonExtras) {
				extraStatus = "blocked"
			} else if extraDone < len(seasonExtras) {
				extraStatus = "waiting"
			}

			items := []scheduler.ProgressItem{
				{
					Key:    "daily_gift",
					Label:  "活跃度探云令礼包",
					Status: giftStatus,
					Detail: giftDetail,
				},
				{
					Key:    "cloud_explore",
					Label:  "拨云探索与选大奖",
					Status: exploreStatus,
					Detail: fmt.Sprintf("第 %d 层（大奖：%s），已翻 %d/36 格，本次探 %d 次，中大奖 %d，余令 %d",
						panel.Floor, clearCloudsBigAwardLabel(panel.BigAwardID), countClearCloudsOpenedGrids(panel), exploresDone, bigAwardsHit, panel.TokenNum),
				},
				{
					Key:    "extra_awards",
					Label:  "累计探云额外奖励",
					Status: extraStatus,
					Detail: fmt.Sprintf("本期累计 %d 次，已领 %d/%d 档（本次 +%d）",
						panel.TotalTimes, extraDone, len(seasonExtras), extrasClaimed),
				},
			}
			summary := fmt.Sprintf("第%d层（%s），本次探%d次/余令%d，活跃礼%s，累计%d次（额外奖%d/%d）",
				panel.Floor, clearCloudsBigAwardLabel(panel.BigAwardID), exploresDone, panel.TokenNum,
				map[bool]string{true: "已领", false: "待600活跃"}[freeGiftAlready],
				panel.TotalTimes, extraDone, len(seasonExtras))

			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "背包已满暂停：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(clearCloudsPackCooldown, "拨云见日领奖或探索时背包已满")
			}
			if waitingActiveGift {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "等待600活跃领探云令：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(clearCloudsWaitActCooldown, "拨云见日等待当日活跃度达 600 领取免费探云令并探索")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			slog.Info("拨云见日例程完成",
				"role_id", session.RoleID(),
				"floor", panel.Floor,
				"big_award", clearCloudsBigAwardLabel(panel.BigAwardID),
				"free_gift_claimed", freeGiftClaimed,
				"explores_done", exploresDone,
				"big_awards_hit", bigAwardsHit,
				"floors_advanced", floorsAdvanced,
				"extras_claimed", extrasClaimed,
				"token_left", panel.TokenNum,
			)
			return nil
		},
	)
}
