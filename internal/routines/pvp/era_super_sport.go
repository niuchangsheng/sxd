package pvp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const (
	eraSportCallTimeout     = 8 * time.Second
	eraSportFightTimeout    = 15 * time.Second
	eraSportExitTimeout     = 2 * time.Second
	eraSportMaxAttempts     = 30
	eraSportMaxRankRetries  = 5
	eraSportMaxInFightRetry = 3
	eraSportHideChangeRank  = 3
)

// EraSuperSportConfig 戮仙易位台自动化策略配置 (Mod 876, 0 元宝)。
type EraSuperSportConfig struct {
	// Strategy 选对手策略："balanced"（默认稳中冲榜）/ "safe"（稳健保胜）/ "climb"（激进冲榜）。
	Strategy string
	// UseFreeRefresh 是否在无理想对手时自动使用每轮免费刷新次数 (最多 2 次，0 元宝)。nil 按 true 处理。
	UseFreeRefresh *bool
}

func (c EraSuperSportConfig) normalizedStrategy() string {
	switch strings.ToLower(strings.TrimSpace(c.Strategy)) {
	case "safe":
		return "safe"
	case "climb":
		return "climb"
	default:
		return "balanced"
	}
}

func (c EraSuperSportConfig) allowFreeRefresh() bool {
	if c.UseFreeRefresh == nil {
		return true
	}
	return *c.UseFreeRefresh
}

// NewEraSuperSportRoutine 构造「戮仙易位台」例程 (Mod_EraSuperSport_Base, Module 876, 主服, 0 元宝)。
//   - 严守 0 元宝红线：绝不调用 buy_fight_num (876/3)。
//   - 展示阶段 (is_show == 1)：拉取 show_panel (876/5)，仅对未点赞的前 3 名执行免费点赞领奖 (876/10)。
//   - 挑战阶段 (is_fight == 1 && is_fight_ts == 1，常规每周四 10:00 ~ 每周五 22:00)：
//     自动按策略挑选对手打完本轮全部免费挑战次数 (876/2)，遇对手/自身排名变动 (3/4) 或战斗中 (6) 自动刷新重试，
//     在无合适对手时可消耗每轮 2 次免费刷新 (876/4, 0 元宝)，并规避已战败对手。
//   - 非挑战时段：按周四 10:05 精准定时唤醒，避免周四早间误标 completed 错过开战窗口。
func NewEraSuperSportRoutine(cfgs ...EraSuperSportConfig) scheduler.ActivityRoutine {
	var cfg EraSuperSportConfig
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}
	strategy := cfg.normalizedStrategy()
	useFreeRefresh := cfg.allowFreeRefresh()

	return scheduler.NewBaseRoutine(
		"era_super_sport",
		"pvp",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -5),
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

			openResp, err := callEraSport(ctx, session, protocol.BuildEraSuperSportIsOpenPacket(), protocol.ActionIDEraSuperSportIsOpen, eraSportCallTimeout)
			if err != nil || openResp == nil {
				scheduler.ReportNotOpen(ctx, "戮仙易位台无回包（暂未开放或未达纪元1级）")
				return nil
			}
			st, err := protocol.ParseEraSuperSportOpenStatus(openResp.Payload)
			if err != nil || st.OpenFlag == 0 {
				scheduler.ReportNotOpen(ctx, "戮仙易位台暂未开放（需当前纪元等级达到1级）")
				return nil
			}

			openedPanel := false
			defer func() {
				if !openedPanel {
					return
				}
				exitCtx, cancel := context.WithTimeout(context.Background(), eraSportExitTimeout)
				defer cancel()
				_, _ = session.Call(exitCtx, protocol.BuildEraSuperSportExitPanelPacket(), protocol.ActionIDEraSuperSportExitPanel)
			}()

			// ── 分支 A：展示阶段 (is_show == 1) —— 免费点赞前三名领纪元币 ──
			if st.IsShow != 0 {
				showResp, sErr := callEraSport(ctx, session, protocol.BuildEraSuperSportShowPanelPacket(), protocol.ActionIDEraSuperSportShowPanel, eraSportCallTimeout)
				if sErr != nil || showResp == nil {
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary:    "戮仙易位台展示面板拉取失败，稍后重试",
					})
					return scheduler.NewCooldown(15*time.Minute, "戮仙易位台展示面板超时")
				}
				openedPanel = true
				showPanel, pErr := protocol.ParseEraSuperSportShowPanel(showResp.Payload)
				if pErr != nil {
					slog.Warn("戮仙易位台展示面板解析失败", "role_id", roleID, "err", pErr)
					return scheduler.NewCooldown(15*time.Minute, "戮仙易位台展示面板解析失败")
				}

				likedNow := 0
				alreadyLiked := 0
				totalCoins := int32(0)
				for _, tp := range showPanel.TopPlayers {
					if tp.Rank < 1 || tp.Rank > 3 {
						continue
					}
					if tp.IsLiked {
						alreadyLiked++
						continue
					}
					lResp, lErr := callEraSport(ctx, session, protocol.BuildEraSuperSportLikeTop3Packet(tp.Rank), protocol.ActionIDEraSuperSportLikeTop3, eraSportCallTimeout)
					if lErr != nil || lResp == nil {
						slog.Warn("戮仙易位台前3名点赞无回包", "role_id", roleID, "rank", tp.Rank, "err", lErr)
						continue
					}
					lRes, lrErr := protocol.ParseEraSuperSportLikeResult(lResp.Payload)
					if lrErr != nil {
						continue
					}
					switch lRes.Result {
					case protocol.EraSuperSportSuccess:
						likedNow++
						got := int32(0)
						for _, aw := range lRes.Awards {
							got += aw.ItemNum
						}
						totalCoins += got
						slog.Info("戮仙易位台前3名免费点赞领奖成功",
							"role_id", roleID,
							"rank", tp.Rank,
							"target", tp.Nickname,
							"award_num", got,
						)
					case protocol.EraSuperSportAlreadyLike:
						alreadyLiked++
					case protocol.EraSuperSportNotShowStep:
						slog.Info("戮仙易位台已离开展示阶段", "role_id", roleID)
					default:
						slog.Info("戮仙易位台点赞返回非成功",
							"role_id", roleID,
							"rank", tp.Rank,
							"code", lRes.Result,
							"reason", protocol.EraSuperSportResultName(lRes.Result),
						)
					}
					if err := eraSportSleep(ctx, 150*time.Millisecond); err != nil {
						return err
					}
				}

				totalTop := len(showPanel.TopPlayers)
				if totalTop > 3 {
					totalTop = 3
				}
				doneLikes := likedNow + alreadyLiked
				summary := fmt.Sprintf("展示期（第%d季·第%d轮，排名 #%d）：前3名点赞 %d/%d",
					showPanel.Season, showPanel.NowRound, showPanel.SelfRank, doneLikes, totalTop)
				if likedNow > 0 {
					summary += fmt.Sprintf("（本次领赞 %d 次，获 %d 币）", likedNow, totalCoins)
				} else {
					summary += "（已全部领取）"
				}
				likeStatus := "done"
				if doneLikes < totalTop {
					likeStatus = "pending"
				}
				scheduler.ReportCompleted(ctx, summary,
					scheduler.ProgressItem{Key: "phase", Label: "当前阶段", Status: "done", Detail: fmt.Sprintf("展示期（第%d季·第%d轮）", showPanel.Season, showPanel.NowRound)},
					scheduler.ProgressItem{Key: "likes", Label: "前3名免费点赞", Status: likeStatus, Detail: fmt.Sprintf("%d/%d 次", doneLikes, totalTop)},
				)
				// 若周四早间尚处于展示期，安排周四 10:05 准时唤醒检查开战。
				now := time.Now()
				if now.Weekday() == time.Thursday && (now.Hour() < 10 || (now.Hour() == 10 && now.Minute() < 5)) {
					return scheduler.NewCooldownUntil(nextEraSuperSportCheckTime(now), "戮仙易位台展示期点赞已完成，待周四10:05开战检查")
				}
				return nil
			}

			// ── 分支 B：常规/挑战阶段 (is_show == 0) —— 拉取主面板 ──
			panel, err := fetchEraSportMainPanel(ctx, session)
			if err != nil {
				slog.Warn("戮仙易位台主面板拉取失败", "role_id", roleID, "err", err)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "戮仙易位台主面板拉取超时，稍后重试",
				})
				return scheduler.NewCooldown(10*time.Minute, "戮仙易位台主面板超时")
			}
			openedPanel = true

			slog.Info("戮仙易位台当前状态",
				"role_id", roleID,
				"season", panel.Season,
				"round", panel.NowRound,
				"zone_id", panel.ZoneID,
				"self_rank", panel.SelfRank,
				"self_era_lv", panel.SelfEraLevel,
				"rest_fight", panel.RestFightNum,
				"attack_num", panel.AttackNum,
				"left_free_refresh", panel.LeftFreeRefreshNum(),
				"is_fight", st.IsFight,
				"is_fight_ts", panel.IsFightTS,
				"opps", len(panel.Opps),
			)

			// 非易位挑战时段：不可 falsely 标为 24h completed，按窗口精准唤醒。
			if st.IsFight == 0 || !panel.IsFightTS {
				now := time.Now()
				wakeAt := nextEraSuperSportCheckTime(now)
				summary := fmt.Sprintf("非挑战时段（第%d季·第%d轮，当前排名 #%d，纪元Lv.%d），每周四10:00~周五22:00开放",
					panel.Season, panel.NowRound, panel.SelfRank, panel.SelfEraLevel)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    summary,
					Items: []scheduler.ProgressItem{
						{Key: "rank", Label: "当前排名", Status: "done", Detail: fmt.Sprintf("#%d（纪元Lv.%d）", panel.SelfRank, panel.SelfEraLevel)},
						{Key: "window", Label: "挑战时段", Status: "pending", Detail: "每周四10:00~周五22:00"},
						{Key: "rest", Label: "本轮余次", Status: "pending", Detail: fmt.Sprintf("%d/%d 次", panel.RestFightNum, protocol.EraSuperSportMaxFreeFightTimes)},
					},
				})
				return scheduler.NewCooldownUntil(wakeAt, summary)
			}

			// 排名初始化中 (opp_list 为空)
			if panel.RestFightNum > 0 && len(panel.Opps) == 0 {
				summary := fmt.Sprintf("第%d季·第%d轮对手初始化中（余次 %d），5分钟后重试", panel.Season, panel.NowRound, panel.RestFightNum)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    summary,
				})
				return scheduler.NewCooldown(5*time.Minute, summary)
			}

			startRank := panel.SelfRank
			currentRank := panel.SelfRank
			fightsDone := 0
			wins := 0
			losses := 0
			refreshesUsed := 0
			noMoreRefresh := false
			lostPlayers := make(map[int32]bool)
			rankChangeRetries := 0
			inFightRetries := 0
			transientFailures := 0

			for attempt := 0; attempt < eraSportMaxAttempts && panel.RestFightNum > 0 && panel.IsFightTS; attempt++ {
				if len(panel.Opps) == 0 {
					break
				}
				target, wantRefresh := pickEraSuperSportTarget(panel, strategy, lostPlayers)

				// 若当前对手均不理想且还有本轮免费刷新次数 (0 元宝)，先免费换一批对手
				if wantRefresh && useFreeRefresh && !noMoreRefresh &&
					panel.SelfRank > eraSportHideChangeRank &&
					panel.LeftFreeRefreshNum() > 0 &&
					refreshesUsed < int(protocol.EraSuperSportMaxFreeRefreshTimes) {
					rResp, rErr := callEraSport(ctx, session, protocol.BuildEraSuperSportFreshOppPacket(), protocol.ActionIDEraSuperSportFreshOpp, eraSportCallTimeout)
					if rErr == nil && rResp != nil && len(rResp.Payload) >= 1 && rResp.Payload[0] == protocol.EraSuperSportSuccess {
						refreshesUsed++
						slog.Info("戮仙易位台免费刷新对手成功",
							"role_id", roleID,
							"self_rank", panel.SelfRank,
							"self_era_lv", panel.SelfEraLevel,
							"refreshes_used", refreshesUsed,
						)
						if err := eraSportSleep(ctx, 200*time.Millisecond); err != nil {
							return err
						}
						if nextPanel, pErr := fetchEraSportMainPanel(ctx, session); pErr == nil {
							panel = nextPanel
							currentRank = panel.SelfRank
							continue
						}
					} else {
						noMoreRefresh = true
						var code uint8 = 255
						if rResp != nil && len(rResp.Payload) >= 1 {
							code = rResp.Payload[0]
						}
						slog.Info("戮仙易位台免费刷新对手跳过",
							"role_id", roleID,
							"code", code,
							"reason", protocol.EraSuperSportResultName(code),
							"err", rErr,
						)
					}
				}

				fResp, fErr := callEraSport(ctx, session, protocol.BuildEraSuperSportFightPacket(target.OppID), protocol.ActionIDEraSuperSportFight, eraSportFightTimeout)
				if fErr != nil || fResp == nil || len(fResp.Payload) < 1 {
					transientFailures++
					slog.Warn("戮仙易位台挑战请求超时或失败",
						"role_id", roleID,
						"opp_id", target.OppID,
						"target_rank", target.Rank,
						"target_era_lv", target.EraLevel,
						"attempt_fail", transientFailures,
						"err", fErr,
					)
					if transientFailures >= 2 {
						break
					}
					if err := eraSportSleep(ctx, 1200*time.Millisecond); err != nil {
						return err
					}
					if nextPanel, pErr := fetchEraSportMainPanel(ctx, session); pErr == nil {
						panel = nextPanel
						currentRank = panel.SelfRank
					}
					continue
				}

				fRes, parseErr := protocol.ParseEraSuperSportFightResult(fResp.Payload)
				if parseErr != nil {
					slog.Warn("戮仙易位台挑战回包解析失败", "role_id", roleID, "err", parseErr)
					break
				}

				switch fRes.Result {
				case protocol.EraSuperSportSuccess:
					fightsDone++
					rankChangeRetries = 0
					inFightRetries = 0
					transientFailures = 0
					if fRes.HasOutcome {
						if fRes.IsWin {
							wins++
						} else {
							losses++
							if target.PlayerID > 0 {
								lostPlayers[target.PlayerID] = true
							}
						}
						if fRes.NewRank > 0 {
							currentRank = fRes.NewRank
						}
					}
					slog.Info("戮仙易位台免费挑战完成",
						"role_id", roleID,
						"opp_id", target.OppID,
						"target_name", target.Nickname,
						"target_rank", target.Rank,
						"target_era_lv", target.EraLevel,
						"has_outcome", fRes.HasOutcome,
						"is_win", fRes.IsWin,
						"new_rank", currentRank,
						"rest_before", panel.RestFightNum,
					)
					if err := eraSportSleep(ctx, 350*time.Millisecond); err != nil {
						return err
					}
					nextPanel, pErr := fetchEraSportMainPanel(ctx, session)
					if pErr != nil {
						slog.Warn("戮仙易位台战后刷新主面板失败", "role_id", roleID, "err", pErr)
						// 预估剩余次数递减，留待短冷却补打
						if panel.RestFightNum > 0 {
							panel.RestFightNum--
						}
						transientFailures++
						if transientFailures >= 2 {
							break
						}
						continue
					}
					panel = nextPanel
					currentRank = panel.SelfRank

				case protocol.EraSuperSportOppRankChange, protocol.EraSuperSportSelfRankChange:
					rankChangeRetries++
					slog.Info("戮仙易位台对手或自身排名变化，刷新面板重试",
						"role_id", roleID,
						"opp_id", target.OppID,
						"code", fRes.Result,
						"reason", protocol.EraSuperSportResultName(fRes.Result),
						"retry", rankChangeRetries,
					)
					if rankChangeRetries > eraSportMaxRankRetries {
						break
					}
					if err := eraSportSleep(ctx, 300*time.Millisecond); err != nil {
						return err
					}
					nextPanel, pErr := fetchEraSportMainPanel(ctx, session)
					if pErr != nil {
						break
					}
					panel = nextPanel
					currentRank = panel.SelfRank

				case protocol.EraSuperSportIsInFight:
					inFightRetries++
					slog.Info("戮仙易位台服务端提示战斗中，稍候重试",
						"role_id", roleID,
						"retry", inFightRetries,
					)
					if inFightRetries > eraSportMaxInFightRetry {
						break
					}
					if err := eraSportSleep(ctx, 1500*time.Millisecond); err != nil {
						return err
					}
					if nextPanel, pErr := fetchEraSportMainPanel(ctx, session); pErr == nil {
						panel = nextPanel
						currentRank = panel.SelfRank
					}

				case protocol.EraSuperSportNoFightNum:
					panel.RestFightNum = 0

				case protocol.EraSuperSportNotFightTS:
					panel.IsFightTS = false

				default:
					slog.Info("戮仙易位台挑战中止",
						"role_id", roleID,
						"opp_id", target.OppID,
						"target_rank", target.Rank,
						"target_era_lv", target.EraLevel,
						"code", fRes.Result,
						"reason", protocol.EraSuperSportResultName(fRes.Result),
					)
					transientFailures = 2
				}

				if transientFailures >= 2 || rankChangeRetries > eraSportMaxRankRetries || inFightRetries > eraSportMaxInFightRetry {
					break
				}
			}

			rankPart := fmt.Sprintf("排名 #%d", currentRank)
			if startRank > 0 && currentRank > 0 && startRank != currentRank {
				rankPart = fmt.Sprintf("排名 #%d→#%d", startRank, currentRank)
			}
			var summary string
			if fightsDone > 0 {
				wl := ""
				if wins+losses > 0 {
					wl = fmt.Sprintf("（%d胜%d负）", wins, losses)
				}
				refPart := ""
				if refreshesUsed > 0 {
					refPart = fmt.Sprintf("，免费刷新 %d 次", refreshesUsed)
				}
				summary = fmt.Sprintf("第%d季·第%d轮：%s，本次挑战 %d 场%s%s，余次 %d",
					panel.Season, panel.NowRound, rankPart, fightsDone, wl, refPart, panel.RestFightNum)
			} else {
				summary = fmt.Sprintf("第%d季·第%d轮：%s，本轮免费挑战已打完（已战 %d 场，余次 %d）",
					panel.Season, panel.NowRound, rankPart, panel.AttackNum, panel.RestFightNum)
			}

			fightStatus := "done"
			if panel.RestFightNum > 0 {
				fightStatus = "pending"
			}
			items := []scheduler.ProgressItem{
				{Key: "rank", Label: "当前排名", Status: "done", Detail: fmt.Sprintf("%s（纪元Lv.%d）", rankPart, panel.SelfEraLevel)},
				{Key: "fights", Label: "本轮免费挑战", Status: fightStatus, Detail: fmt.Sprintf("已战 %d 场 / 余 %d 次", panel.AttackNum, panel.RestFightNum)},
				{Key: "refresh", Label: "免费刷新对手", Status: "done", Detail: fmt.Sprintf("余 %d/%d 次（0元宝）", panel.LeftFreeRefreshNum(), protocol.EraSuperSportMaxFreeRefreshTimes)},
			}

			// 若仍在开战时段且尚有免费挑战次数未打完（如网络抖动/超时中断），10 分钟后自动补打而非误标 24h 完成
			if panel.IsFightTS && panel.RestFightNum > 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    "挑战暂未打完，稍后补打：" + summary,
					Items:      items,
				})
				return scheduler.NewCooldown(10*time.Minute, "戮仙易位台尚有剩余免费挑战次数，10分钟后补打")
			}

			scheduler.ReportCompleted(ctx, summary, items...)
			slog.Info("戮仙易位台例程完成",
				"role_id", roleID,
				"season", panel.Season,
				"round", panel.NowRound,
				"start_rank", startRank,
				"final_rank", currentRank,
				"fights_done", fightsDone,
				"wins", wins,
				"losses", losses,
				"refreshes_used", refreshesUsed,
				"rest_fight", panel.RestFightNum,
			)
			return nil
		},
	)
}

// pickEraSuperSportTarget 根据策略挑选最优对手，并返回是否建议先消耗免费刷新换一批对手。
func pickEraSuperSportTarget(panel *protocol.EraSuperSportPanel, strategy string, lostPlayers map[int32]bool) (protocol.EraSuperSportOpp, bool) {
	opps := panel.Opps
	selfRank := panel.SelfRank
	selfLv := panel.SelfEraLevel

	isHigherRank := func(o protocol.EraSuperSportOpp) bool {
		return selfRank <= 0 || (o.Rank > 0 && o.Rank < selfRank)
	}
	isUnlost := func(o protocol.EraSuperSportOpp) bool {
		return o.PlayerID == 0 || !lostPlayers[o.PlayerID]
	}

	var higherUnlost, higherBeatableUnlost, anyUnlost []protocol.EraSuperSportOpp
	for _, o := range opps {
		unlost := isUnlost(o)
		if unlost {
			anyUnlost = append(anyUnlost, o)
		}
		if isHigherRank(o) && unlost {
			higherUnlost = append(higherUnlost, o)
			if o.EraLevel <= selfLv {
				higherBeatableUnlost = append(higherBeatableUnlost, o)
			}
		}
	}

	pickByLowestLevelThenBestRank := func(list []protocol.EraSuperSportOpp) protocol.EraSuperSportOpp {
		best := list[0]
		for _, o := range list[1:] {
			if o.EraLevel < best.EraLevel || (o.EraLevel == best.EraLevel && o.Rank < best.Rank) {
				best = o
			}
		}
		return best
	}

	pickByBestRankThenLowestLevel := func(list []protocol.EraSuperSportOpp) protocol.EraSuperSportOpp {
		best := list[0]
		for _, o := range list[1:] {
			if o.Rank < best.Rank || (o.Rank == best.Rank && o.EraLevel < best.EraLevel) {
				best = o
			}
		}
		return best
	}

	pickBalanced := func(list []protocol.EraSuperSportOpp) protocol.EraSuperSportOpp {
		// 对明显弱于自身的对手（纪元等级低于自身 10 级以上），优先挑排名最靠前（rank 最小）的以加速冲榜；
		// 否则按纪元等级更低优先、同等级取排名最靠前。
		var clearlyWeaker []protocol.EraSuperSportOpp
		for _, o := range list {
			if selfLv-o.EraLevel >= 10 {
				clearlyWeaker = append(clearlyWeaker, o)
			}
		}
		if len(clearlyWeaker) > 0 {
			return pickByBestRankThenLowestLevel(clearlyWeaker)
		}
		return pickByLowestLevelThenBestRank(list)
	}

	switch strategy {
	case "safe":
		if len(higherBeatableUnlost) > 0 {
			return pickByLowestLevelThenBestRank(higherBeatableUnlost), false
		}
		if len(higherUnlost) > 0 {
			return pickByLowestLevelThenBestRank(higherUnlost), true
		}
		if len(anyUnlost) > 0 {
			return pickByLowestLevelThenBestRank(anyUnlost), true
		}
		return pickByLowestLevelThenBestRank(opps), true

	case "climb":
		if len(higherUnlost) > 0 {
			return pickByBestRankThenLowestLevel(higherUnlost), false
		}
		if len(anyUnlost) > 0 {
			return pickByBestRankThenLowestLevel(anyUnlost), true
		}
		return pickByLowestLevelThenBestRank(opps), true

	default: // "balanced"
		if len(higherBeatableUnlost) > 0 {
			return pickBalanced(higherBeatableUnlost), false
		}
		if len(higherUnlost) > 0 {
			// 所有高排名未战败对手的纪元等级都高于自身：建议先用免费刷新换一批
			return pickByLowestLevelThenBestRank(higherUnlost), true
		}
		if len(anyUnlost) > 0 {
			return pickByLowestLevelThenBestRank(anyUnlost), true
		}
		return pickByLowestLevelThenBestRank(opps), true
	}
}

// nextEraSuperSportCheckTime 计算非挑战时段下的下一次巡检唤醒时间。
// 官方常规挑战窗口为每周四 10:00 ~ 每周五 22:00；周四早间精准唤醒到 10:05 防止漏打。
func nextEraSuperSportCheckTime(now time.Time) time.Time {
	loc := now.Location()
	wd := now.Weekday()
	switch wd {
	case time.Thursday:
		thuOpen := time.Date(now.Year(), now.Month(), now.Day(), 10, 5, 0, 0, loc)
		if now.Before(thuOpen) {
			return thuOpen
		}
		return now.Add(30 * time.Minute)
	case time.Friday:
		friClose := time.Date(now.Year(), now.Month(), now.Day(), 21, 30, 0, 0, loc)
		if now.Before(friClose) {
			return now.Add(30 * time.Minute)
		}
		return scheduler.NextDailyReset(now)
	default:
		return scheduler.NextDailyReset(now)
	}
}

func fetchEraSportMainPanel(ctx context.Context, s *client.RoleSession) (*protocol.EraSuperSportPanel, error) {
	resp, err := callEraSport(ctx, s, protocol.BuildEraSuperSportMainPanelPacket(), protocol.ActionIDEraSuperSportMainPanel, eraSportCallTimeout)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, fmt.Errorf("era_super_sport main_panel empty response")
	}
	return protocol.ParseEraSuperSportMainPanel(resp.Payload)
}

func callEraSport(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32, timeout time.Duration) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}

func eraSportSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
