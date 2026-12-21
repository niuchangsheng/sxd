// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「周年签到 / 新年签到」(Mod_NewYearSignIn_Base, Module 603 / 0x025B，活动 ID 248)：
//   - 拉取 603/1 主面板获取活动状态、是否已开启 (is_choose_award)、4 档已选奖励、累签伙伴碎片与累签奖励；
//   - 未开启阶段 (is_choose_award == 0)：
//   - 默认安全策略 (AutoStart=false)：绝不擅自替用户锁定不可逆的 4 档奖励或伙伴碎片，
//     仅上报当前已选状态 (StatusWaitingResource)，由用户在前端抽屉可视化选奖并点击开启；
//   - 显式开启策略 (AutoStart=true)：严格校验 YAML 配齐 4 档（及可选伙伴碎片）且全部命中
//     服务端 603/2 实时候选池后，按序发送 603/8 (若需) + 603/3 × 4 次 + 603/4 开启；
//   - 已开启阶段 (is_choose_award == 1)：
//   - 每日自动调用 603/5 免费签到 + 603/7 领取所有已达标累签里程碑奖励；
//   - 严守 0 元宝红线，永不调用 603/6 元宝补签。
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// AnniversarySignInConfig 周年签到策略配置。
type AnniversarySignInConfig struct {
	AutoStart   bool
	ScrapItemID int32
	Tier1ItemID int32
	Tier2ItemID int32
	Tier3ItemID int32
	Tier4ItemID int32
	DictRepo    dictionary.Repository
}

// DefaultAnniversarySignInConfig 返回默认安全配置（AutoStart=false 防误锁）。
func DefaultAnniversarySignInConfig() AnniversarySignInConfig {
	return AnniversarySignInConfig{
		AutoStart: false,
	}
}

func (c AnniversarySignInConfig) tierItemID(awardType int8) int32 {
	switch awardType {
	case protocol.NewYearSignInTierTop:
		return c.Tier1ItemID
	case protocol.NewYearSignInTierHigh:
		return c.Tier2ItemID
	case protocol.NewYearSignInTierMid:
		return c.Tier3ItemID
	case protocol.NewYearSignInTierLow:
		return c.Tier4ItemID
	default:
		return 0
	}
}

// NewAnniversarySignInRoutine 构造周年签到自动化例程 (Mod 603)。
func NewAnniversarySignInRoutine(cfgs ...AnniversarySignInConfig) scheduler.ActivityRoutine {
	const callTimeout = 6 * time.Second
	cfg := DefaultAnniversarySignInConfig()
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}

	itemName := func(id int32) string {
		if id <= 0 {
			return "未设置"
		}
		if cfg.DictRepo != nil {
			if meta, err := cfg.DictRepo.GetItem(int(id)); err == nil && meta != nil && meta.Name != "" {
				return meta.Name
			}
		}
		return fmt.Sprintf("道具#%d", id)
	}

	buildSlotItems := func(info *protocol.NewYearSignInInfo) []scheduler.ProgressItem {
		items := make([]scheduler.ProgressItem, 0, 8)
		if len(info.ChooseScrapList) > 0 || info.ChooseScrapItemID > 0 {
			st := "done"
			detail := fmt.Sprintf("已选：%s (#%d)", itemName(info.ChooseScrapItemID), info.ChooseScrapItemID)
			if info.ChooseScrapItemID <= 0 {
				st = "blocked"
				detail = fmt.Sprintf("未选择（共 %d 个可选伙伴碎片，选定后不可更改）", len(info.ChooseScrapList))
			}
			items = append(items, scheduler.ProgressItem{
				Key:    "scrap_award",
				Label:  "累签伙伴碎片",
				Status: st,
				Detail: detail,
			})
		}

		for _, t := range protocol.NewYearSignInSelectableTiers {
			meta := protocol.NewYearSignInTierInfo(t)
			slot, ok := info.SlotByType(t)
			st := "blocked"
			detail := "未设置（请在详情抽屉点选）"
			if ok && slot.AwardItemID > 0 {
				st = "done"
				if info.IsStarted {
					detail = fmt.Sprintf("%s (#%d) · 已得 %d/%d",
						itemName(slot.AwardItemID), slot.AwardItemID, slot.NowAwardNum, slot.TotalAwardNum)
				} else {
					detail = fmt.Sprintf("已暂选：%s (#%d)（开启前可改）",
						itemName(slot.AwardItemID), slot.AwardItemID)
				}
			}
			items = append(items, scheduler.ProgressItem{
				Key:    fmt.Sprintf("tier_%d", t),
				Label:  fmt.Sprintf("%s (%d次)", meta.Name, meta.AwardTimes),
				Status: st,
				Detail: detail,
			})
		}
		return items
	}

	return scheduler.NewBaseRoutine(
		"anniversary_sign_in",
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
			fetchInfo := func() (*protocol.NewYearSignInInfo, error) {
				resp, err := caller.Call(
					protocol.BuildNewYearSignInInfoPacket(),
					protocol.ActionIDNewYearSignInInfo,
				)
				if err != nil {
					return nil, err
				}
				return protocol.ParseNewYearSignInInfo(resp.Payload)
			}

			info, err := fetchInfo()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("周年签到面板查询无回包，视为活动未开放",
					"role_id", session.RoleID(), "error", err)
				scheduler.ReportNotOpen(ctx, "周年签到当前未开放或无回包")
				return nil
			}

			// 全空回包说明当前不在活动窗口内
			if !info.IsStarted && len(info.ChooseAwardList) == 0 && len(info.TotalAwards) == 0 && len(info.ChooseScrapList) == 0 {
				slog.Info("周年签到返回空面板，当前不在活动期", "role_id", session.RoleID())
				scheduler.ReportNotOpen(ctx, "周年签到当前不在活动期")
				return nil
			}

			slog.Info("周年签到面板",
				"role_id", session.RoleID(),
				"started", info.IsStarted,
				"chosen_slots", info.ChosenSlotCount(),
				"total_signed_in", info.TotalSignedInCount,
				"scrap_item_id", info.ChooseScrapItemID,
				"scrap_options", len(info.ChooseScrapList),
				"total_awards", len(info.TotalAwards),
				"auto_start", cfg.AutoStart,
			)

			// ── 分支 A：尚未开启签到（需先设置 4 档奖励 + 可选累签碎片 + start_sign_in）──
			if !info.IsStarted {
				if !cfg.AutoStart {
					scrapHint := ""
					if info.NeedsScrapSelection() {
						scrapHint = " · 累签碎片未选"
					}
					scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
						StatusHint: scheduler.StatusWaitingResource,
						Summary: fmt.Sprintf("周年签到待开启（已选 %d/4 档%s），请在玩法详情抽屉设置 4 档奖励后确认开启",
							info.ChosenSlotCount(), scrapHint),
						Items: buildSlotItems(info),
					})
					return scheduler.NewCooldown(4*time.Hour, "等待设置 4 档自选奖励并开启周年签到")
				}

				// AutoStart=true：严格校验每一步，绝不盲选
				// 1. 累签伙伴碎片（若有且未选）
				if info.NeedsScrapSelection() {
					if cfg.ScrapItemID <= 0 {
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusWaitingResource,
							Summary:    "周年签到需先选定累签伙伴碎片，请配置 scrap_item_id 或在前端抽屉手动选择",
							Items:      buildSlotItems(info),
						})
						return scheduler.NewCooldown(4*time.Hour, "缺少累签伙伴碎片配置")
					}
					validScrap := false
					for _, sc := range info.ChooseScrapList {
						if sc.ScrapItemID == cfg.ScrapItemID {
							validScrap = true
							break
						}
					}
					if !validScrap {
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusWaitingResource,
							Summary:    fmt.Sprintf("配置的累签碎片 #%d 不在当前活动可选列表中，已暂停自动开启", cfg.ScrapItemID),
							Items:      buildSlotItems(info),
						})
						return scheduler.NewCooldown(4*time.Hour, "累签伙伴碎片配置无效")
					}
					sResp, sErr := caller.Call(
						protocol.BuildNewYearSignInChooseScrapAwardPacket(cfg.ScrapItemID),
						protocol.ActionIDNewYearSignInChooseScrapAward,
					)
					if sErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						return scheduler.NewCooldown(30*time.Minute, "选定累签伙伴碎片无回包")
					}
					code, pErr := protocol.ParseNewYearSignInResultCode(sResp.Payload)
					if pErr != nil || code != protocol.NewYearSignInResultSuccess {
						slog.Warn("自动选定周年签到累签碎片失败",
							"role_id", session.RoleID(), "scrap_item_id", cfg.ScrapItemID, "code", code, "err", pErr)
						return scheduler.NewCooldown(2*time.Hour, "自动选定累签碎片失败")
					}
					info.ChooseScrapItemID = cfg.ScrapItemID
					slog.Info("已按配置选定周年签到累签伙伴碎片",
						"role_id", session.RoleID(), "scrap_item_id", cfg.ScrapItemID, "name", itemName(cfg.ScrapItemID))
				}

				// 2. 校验并依次设置 4 档奖励（603/2 核对候选池 + 603/3 × 4 次）
				desiredByTier := make(map[int8]int32, 4)
				for _, t := range protocol.NewYearSignInSelectableTiers {
					wantID := cfg.tierItemID(t)
					if wantID <= 0 {
						if slot, ok := info.SlotByType(t); ok && slot.AwardItemID > 0 {
							wantID = slot.AwardItemID
						}
					}
					if wantID <= 0 {
						meta := protocol.NewYearSignInTierInfo(t)
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusWaitingResource,
							Summary:    fmt.Sprintf("自动开启已暂停：缺少 %s (tier%d_item_id) 配置", meta.Name, t),
							Items:      buildSlotItems(info),
						})
						return scheduler.NewCooldown(4*time.Hour, "缺少 4 档自选奖励配置")
					}
					desiredByTier[t] = wantID
				}

				for _, t := range protocol.NewYearSignInSelectableTiers {
					wantID := desiredByTier[t]
					if slot, ok := info.SlotByType(t); ok && slot.AwardItemID == wantID {
						continue
					}
					// 先查实时候选池校验 item_id 合法性
					cResp, cErr := caller.Call(
						protocol.BuildNewYearSignInGetAwardPacket(t),
						protocol.ActionIDNewYearSignInGetAward,
					)
					if cErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						return scheduler.NewCooldown(30*time.Minute, "查询周年签到档位奖池无回包")
					}
					cands, pErr := protocol.ParseNewYearSignInCandidates(cResp.Payload)
					if pErr != nil {
						return pErr
					}
					inPool := false
					for _, c := range cands {
						if c.AwardItemID == wantID {
							inPool = true
							break
						}
					}
					if !inPool {
						meta := protocol.NewYearSignInTierInfo(t)
						scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
							StatusHint: scheduler.StatusWaitingResource,
							Summary:    fmt.Sprintf("自动开启已暂停：%s 配置的 #%d (%s) 不在服务端当前可选池中", meta.Name, wantID, itemName(wantID)),
							Items:      buildSlotItems(info),
						})
						return scheduler.NewCooldown(4*time.Hour, "档位奖励配置不在服务端可选池中")
					}

					if jitter != nil {
						if err := jitter.Wait(ctx); err != nil {
							return err
						}
					}
					chResp, chErr := caller.Call(
						protocol.BuildNewYearSignInChooseAwardPacket(t, wantID),
						protocol.ActionIDNewYearSignInChooseAward,
					)
					if chErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						return scheduler.NewCooldown(30*time.Minute, "设置周年签到档位奖励无回包")
					}
					code, rErr := protocol.ParseNewYearSignInResultCode(chResp.Payload)
					if rErr != nil || code != protocol.NewYearSignInResultSuccess {
						slog.Warn("设置周年签到档位奖励失败",
							"role_id", session.RoleID(), "tier", t, "item_id", wantID, "code", code, "err", rErr)
						return scheduler.NewCooldown(2*time.Hour, "设置周年签到档位奖励失败")
					}
					slog.Info("已设置周年签到档位奖励",
						"role_id", session.RoleID(), "tier", t, "item_id", wantID, "item_name", itemName(wantID))
				}

				// 3. 四档就绪，调用 603/4 start_sign_in 开启签到
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				stResp, stErr := caller.Call(
					protocol.BuildNewYearSignInStartPacket(),
					protocol.ActionIDNewYearSignInStart,
				)
				if stErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					return scheduler.NewCooldown(30*time.Minute, "开启周年签到无回包")
				}
				stCode, stParseErr := protocol.ParseNewYearSignInResultCode(stResp.Payload)
				if stParseErr != nil || stCode != protocol.NewYearSignInResultSuccess {
					slog.Warn("开启周年签到失败",
						"role_id", session.RoleID(), "code", stCode, "err", stParseErr)
					return scheduler.NewCooldown(2*time.Hour, "开启周年签到失败")
				}
				slog.Info("已按 YAML 策略锁定 4 档并开启周年签到", "role_id", session.RoleID())

				if refreshed, rErr := fetchInfo(); rErr == nil && refreshed != nil {
					info = refreshed
				} else {
					info.IsStarted = true
				}
			}

			// ── 分支 B：已开启阶段 —— 每日免费签到 (603/5) + 领取达标累签奖励 (603/7) ──
			packFull := false
			signStatusItem := scheduler.ProgressItem{
				Key:    "daily_sign",
				Label:  "今日周年签到",
				Status: "done",
				Detail: "今日已完成签到",
			}
			signSummary := "今日已签"

			if todayRec, alreadySigned := info.TodaySignedRecord(time.Now()); alreadySigned {
				awardDescs := make([]string, 0, len(todayRec.Awards))
				for _, aw := range todayRec.Awards {
					awardDescs = append(awardDescs, fmt.Sprintf("%s×%d", itemName(aw.ItemID), aw.ItemNum))
				}
				if len(awardDescs) > 0 {
					got := strings.Join(awardDescs, "、")
					signStatusItem.Detail = fmt.Sprintf("今日已签到（获得 %s）", got)
					signSummary = fmt.Sprintf("今日已签（%s）", got)
				} else {
					signStatusItem.Detail = "今日已签到"
					signSummary = "今日已签"
				}
			} else {
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				signResp, signErr := caller.Call(
					protocol.BuildNewYearSignInSignInPacket(),
					protocol.ActionIDNewYearSignInSignIn,
				)
				if signErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					signStatusItem.Status = "blocked"
					signStatusItem.Detail = "签到请求无回包"
					signSummary = "签到无回包"
				} else if actRes, pErr := protocol.ParseNewYearSignInActionResult(signResp.Payload); pErr != nil {
					signStatusItem.Status = "blocked"
					signStatusItem.Detail = "签到回包解析失败"
					signSummary = "签到回包解析失败"
				} else {
					switch actRes.Result {
					case protocol.NewYearSignInResultSuccess:
						awardDescs := make([]string, 0, len(actRes.Awards))
						for _, aw := range actRes.Awards {
							awardDescs = append(awardDescs, fmt.Sprintf("%s×%d", itemName(aw.ItemID), aw.ItemNum))
						}
						gotText := strings.Join(awardDescs, "、")
						if gotText == "" {
							gotText = "签到奖励"
						}
						slog.Info("周年签到成功",
							"role_id", session.RoleID(), "date", actRes.SignedInDate, "awards", gotText)
						signStatusItem.Status = "done"
						signStatusItem.Detail = fmt.Sprintf("本次签到成功（获得 %s）", gotText)
						signSummary = fmt.Sprintf("本次签到成功（%s）", gotText)
						if refreshed, rErr := fetchInfo(); rErr == nil && refreshed != nil {
							info = refreshed
						}
					case protocol.NewYearSignInResultHadSignedIn:
						signStatusItem.Status = "done"
						signStatusItem.Detail = "今日已签到"
						signSummary = "今日已签"
					case protocol.NewYearSignInResultPackFull:
						packFull = true
						signStatusItem.Status = "blocked"
						signStatusItem.Detail = "背包已满，待清理后重试"
						signSummary = "背包已满待重试"
					default:
						desc := protocol.NewYearSignInResultDesc(actRes.Result)
						signStatusItem.Status = "skipped"
						signStatusItem.Detail = desc
						signSummary = desc
					}
				}
			}

			// 领取所有已达标且未领取的累签里程碑奖励 (603/7)
			claimedMilestones := 0
			totalMilestones := len(info.TotalAwards)
			alreadyClaimedMilestones := 0
			for _, ta := range info.TotalAwards {
				if ta.IsGet != 0 {
					alreadyClaimedMilestones++
					continue
				}
				if int32(info.TotalSignedInCount) < ta.SignTimes {
					continue
				}
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				mResp, mErr := caller.Call(
					protocol.BuildNewYearSignInGetTotalAwardPacket(ta.AwardTimesID),
					protocol.ActionIDNewYearSignInGetTotalAward,
				)
				if mErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					break
				}
				code, pErr := protocol.ParseNewYearSignInResultCode(mResp.Payload)
				if pErr != nil {
					break
				}
				if code == protocol.NewYearSignInResultSuccess {
					claimedMilestones++
					alreadyClaimedMilestones++
					slog.Info("已领取周年签到累签奖励",
						"role_id", session.RoleID(),
						"award_times_id", ta.AwardTimesID,
						"sign_times", ta.SignTimes,
					)
				} else if code == protocol.NewYearSignInResultPackFull {
					packFull = true
					slog.Warn("领取周年签到累签奖励时背包已满",
						"role_id", session.RoleID(), "award_times_id", ta.AwardTimesID)
					break
				}
			}

			items := make([]scheduler.ProgressItem, 0, 8)
			items = append(items, signStatusItem)
			if totalMilestones > 0 {
				mDetail := fmt.Sprintf("已领 %d/%d 档（累计签到 %d 天）", alreadyClaimedMilestones, totalMilestones, info.TotalSignedInCount)
				if claimedMilestones > 0 {
					mDetail = fmt.Sprintf("本次新领 %d 档 · %s", claimedMilestones, mDetail)
				}
				items = append(items, scheduler.ProgressItem{
					Key:    "total_milestones",
					Label:  "累签里程碑奖励",
					Status: "done",
					Detail: mDetail,
				})
			}
			items = append(items, buildSlotItems(info)...)

			summary := fmt.Sprintf("已开启 · 累签 %d 天 · %s", info.TotalSignedInCount, signSummary)
			if claimedMilestones > 0 {
				summary += fmt.Sprintf(" · 领累签 %d 档", claimedMilestones)
			}
			if packFull {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    summary,
					Items:      items,
				})
				return scheduler.NewCooldown(2*time.Hour, "周年签到领奖时背包已满")
			}

			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			return nil
		},
	)
}
