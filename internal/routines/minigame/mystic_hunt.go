// Package minigame 提供仙幽猎境等玩法自动化。
//
// 本文件实现仙幽猎境每日进入与智能魂灵捕获 (Mod_MysticCapture_Base, Module 762)：
//   - 入口开放检查：762/5 is_open_hunt_entrance（关闭时 30 分钟冷却重试）；
//   - 进入/刷新猎境：762/1 enter_hunt（同时完成每日活跃度任务 73「每日进入仙幽猎境」并拉取当前魂灵列表与 4 种葫芦库存）；
//   - 智能捕获规划（0 元宝）：
//     1. 依据官方 65 种魂灵表与稀有捕获度 (60) 精确计算每只魂灵的剩余所需捕获度 (target - fitness)；
//     2. 仅当现有四种常规葫芦（锻魂宝葫+4 / 炼魄珍葫+8 / 幽冥灵葫+12 / 黄泉仙葫+30）总捕获度 >= 剩余所需捕获度时才触发捕获，
//     绝不对无法确保捕获的魂灵浪费葫芦；
//     3. 目标排序：未拥有魂灵 (is_new=1) > 高星级 (3★>2★>1★) > 稀有魂灵 (is_xiyou=1) > 已有进度 > hunt_soul_id；
//     4. 葫芦组合规划：求解最小覆盖组合，优先消耗锻魂宝葫（每日 0 点补 2 个、上限 4 个），尽量保留高阶葫芦；
//     投掷顺序由低阶到高阶，每次投掷后立即重拉面板，若触发暴击翻倍或直接填满立即停止后续投掷以节省葫芦。
package minigame

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// DailyTaskMysticHunt 每日进入仙幽猎境任务编号。
const DailyTaskMysticHunt int32 = 73

const (
	mysticHuntCallTimeout = 10 * time.Second
	mysticHuntMaxThrows   = 60
)

// mysticHuntThrowDelay 连续投掷葫芦之间的短间隔（单元测试可覆盖为 0）。
var mysticHuntThrowDelay = 350 * time.Millisecond

// mysticGourdInventory 四种常规葫芦持有量快照。
type mysticGourdInventory struct {
	DuanHun   int32 // 9765 锻魂宝葫 (+4)
	LianPo    int32 // 9766 炼魄珍葫 (+8)
	YouMing   int32 // 9767 幽冥灵葫 (+12)
	HuangQuan int32 // 9768 黄泉仙葫 (+30)
}

func mysticInventoryFromCalabashes(list []protocol.MysticHuntCalabash) mysticGourdInventory {
	var inv mysticGourdInventory
	for _, g := range list {
		if g.ItemNum <= 0 {
			continue
		}
		switch g.ItemID {
		case protocol.ItemIDMysticGourdDuanHun:
			inv.DuanHun += g.ItemNum
		case protocol.ItemIDMysticGourdLianPo:
			inv.LianPo += g.ItemNum
		case protocol.ItemIDMysticGourdYouMing:
			inv.YouMing += g.ItemNum
		case protocol.ItemIDMysticGourdHuangQuan:
			inv.HuangQuan += g.ItemNum
		}
	}
	return inv
}

func (inv mysticGourdInventory) totalPower() int32 {
	return inv.DuanHun*4 + inv.LianPo*8 + inv.YouMing*12 + inv.HuangQuan*30
}

func (inv mysticGourdInventory) summary() string {
	return fmt.Sprintf("锻魂×%d 炼魄×%d 幽冥×%d 黄泉×%d (总捕获度 %d)",
		inv.DuanHun, inv.LianPo, inv.YouMing, inv.HuangQuan, inv.totalPower())
}

// mysticGourdPlan 单只魂灵的最优葫芦投放组合。
type mysticGourdPlan struct {
	U4       int32 // 锻魂宝葫 (+4)
	U8       int32 // 炼魄珍葫 (+8)
	U12      int32 // 幽冥灵葫 (+12)
	U30      int32 // 黄泉仙葫 (+30)
	Sum      int32 // 总提供捕获度
	Overflow int32 // 溢出捕获度 (Sum - Need)
	HighCost int32 // 高阶葫芦保护代价（越小越优先保留高阶葫芦、优先消耗锻魂宝葫）
}

// nextItemID 返回本轮应优先投掷的下一枚葫芦 ID（按低阶到高阶顺序，最大化利用暴击/直满节省高阶葫芦）。
func (p mysticGourdPlan) nextItemID() int32 {
	switch {
	case p.U4 > 0:
		return protocol.ItemIDMysticGourdDuanHun
	case p.U8 > 0:
		return protocol.ItemIDMysticGourdLianPo
	case p.U12 > 0:
		return protocol.ItemIDMysticGourdYouMing
	case p.U30 > 0:
		return protocol.ItemIDMysticGourdHuangQuan
	default:
		return 0
	}
}

func (p mysticGourdPlan) totalCount() int32 {
	return p.U4 + p.U8 + p.U12 + p.U30
}

func ceilDiv32(a, b int32) int32 {
	if a <= 0 {
		return 0
	}
	return (a + b - 1) / b
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

// planMysticGourds 计算捕获目标剩余捕获度 need 的最优最小覆盖葫芦组合。
//
// 规则：
//  1. 必须满足 4*u4 + 8*u8 + 12*u12 + 30*u30 >= need，否则返回 false（绝不冒险浪费葫芦）；
//  2. 必须是最小覆盖（移除任意一枚已选葫芦后总捕获度 < need），杜绝多余投掷；
//  3. 优先级：最小化高阶葫芦稀有度代价（炼魄=10 / 幽冥=20 / 黄泉=60，锻魂=0）
//     -> 最小化溢出 -> 最大化锻魂宝葫消耗 -> 最小化总投掷枚数。
func planMysticGourds(need int32, inv mysticGourdInventory) (mysticGourdPlan, bool) {
	if need <= 0 || inv.totalPower() < need {
		return mysticGourdPlan{}, false
	}
	max4 := min32(inv.DuanHun, ceilDiv32(need, 4))
	max8 := min32(inv.LianPo, ceilDiv32(need, 8))
	max12 := min32(inv.YouMing, ceilDiv32(need, 12))
	max30 := min32(inv.HuangQuan, ceilDiv32(need, 30))

	var best mysticGourdPlan
	found := false

	for u30 := int32(0); u30 <= max30; u30++ {
		s30 := u30 * 30
		for u12 := int32(0); u12 <= max12; u12++ {
			s12 := s30 + u12*12
			for u8 := int32(0); u8 <= max8; u8++ {
				s8 := s12 + u8*8
				rem := need - s8
				var u4 int32
				if rem > 0 {
					u4 = ceilDiv32(rem, 4)
					if u4 > max4 {
						continue
					}
				}
				sum := s8 + u4*4
				if sum < need {
					continue
				}
				// 最小覆盖检查：移除任意一枚所用葫芦均应使总捕获度 < need
				if (u4 > 0 && sum-4 >= need) ||
					(u8 > 0 && sum-8 >= need) ||
					(u12 > 0 && sum-12 >= need) ||
					(u30 > 0 && sum-30 >= need) {
					continue
				}
				cand := mysticGourdPlan{
					U4:       u4,
					U8:       u8,
					U12:      u12,
					U30:      u30,
					Sum:      sum,
					Overflow: sum - need,
					HighCost: u8*10 + u12*20 + u30*60,
				}
				if !found || betterMysticPlan(cand, best) {
					best = cand
					found = true
				}
			}
		}
	}
	return best, found
}

func betterMysticPlan(a, b mysticGourdPlan) bool {
	if a.HighCost != b.HighCost {
		return a.HighCost < b.HighCost
	}
	if a.Overflow != b.Overflow {
		return a.Overflow < b.Overflow
	}
	if a.U4 != b.U4 {
		return a.U4 > b.U4
	}
	return a.totalCount() < b.totalCount()
}

// mysticSoulCandidate 评估后的野生魂灵候选目标。
type mysticSoulCandidate struct {
	Soul       protocol.MysticHuntSoul
	Meta       protocol.MysticSoulMeta
	TargetFit  int32
	RemainFit  int32
	Capturable bool
	Plan       mysticGourdPlan
}

func evaluateMysticCandidates(souls []protocol.MysticHuntSoul, inv mysticGourdInventory) []mysticSoulCandidate {
	out := make([]mysticSoulCandidate, 0, len(souls))
	for _, s := range souls {
		meta, ok := protocol.MysticSoulByID(s.SoulTypeID)
		if !ok {
			continue
		}
		target := meta.Fitness
		if s.IsXiYou == 1 {
			target = protocol.MysticMaxRareFitness
		}
		remain := target - s.Fitness
		if remain <= 0 {
			continue
		}
		plan, can := planMysticGourds(remain, inv)
		out = append(out, mysticSoulCandidate{
			Soul:       s,
			Meta:       meta,
			TargetFit:  target,
			RemainFit:  remain,
			Capturable: can,
			Plan:       plan,
		})
	}
	// 排序：未拥有 (is_new=1) > 高星级 (star_id 降序) > 稀有 (is_xiyou=1) > 已有进度 (fitness 降序) > hunt_soul_id 升序
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Soul.IsNew == 1) != (b.Soul.IsNew == 1) {
			return a.Soul.IsNew == 1
		}
		if a.Meta.StarID != b.Meta.StarID {
			return a.Meta.StarID > b.Meta.StarID
		}
		if (a.Soul.IsXiYou == 1) != (b.Soul.IsXiYou == 1) {
			return a.Soul.IsXiYou == 1
		}
		if a.Soul.Fitness != b.Soul.Fitness {
			return a.Soul.Fitness > b.Soul.Fitness
		}
		return a.Soul.HuntSoulID < b.Soul.HuntSoulID
	})
	return out
}

func pickNextMysticTarget(candidates []mysticSoulCandidate) (mysticSoulCandidate, bool) {
	for _, c := range candidates {
		if c.Capturable {
			return c, true
		}
	}
	return mysticSoulCandidate{}, false
}

// NewMysticHuntRoutine 构造仙幽猎境每日进入与智能捕获任务。
func NewMysticHuntRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"mystic_hunt",
		"minigame",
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

			caller := kit.NewCaller(ctx, session, mysticHuntCallTimeout)

			// 1. 入口开放检查 (按活动时段开放，关闭时后续请求会被服务端静默丢弃)。
			openResp := caller.TryCall(protocol.BuildMysticHuntEntrancePacket(), protocol.ActionIDMysticHuntEntranceOpen)
			if openResp == nil {
				if abortErr := caller.AbortErr(); abortErr != nil {
					return abortErr
				}
				slog.Info("仙幽猎境入口状态无回包，稍后重试", "role_id", session.RoleID())
				return scheduler.NewCooldown(10*time.Minute, "仙幽猎境入口状态无回包")
			}
			open, err := protocol.ParseMysticHuntEntranceResult(openResp.Payload)
			if err != nil {
				return fmt.Errorf("解析仙幽猎境入口状态失败: %w", err)
			}
			if open == 0 {
				slog.Info("仙幽猎境入口当前未开放，稍后重试", "role_id", session.RoleID())
				return scheduler.NewCooldown(30*time.Minute, "仙幽猎境入口未开放")
			}

			// 2. 进入/刷新猎境面板 (免费；若今日未进入则自动进入并完成活跃度任务 73，若已在猎境中则直接返回当前魂灵与葫芦)。
			fetchEnter := func() (*protocol.MysticHuntEnterPanel, error) {
				resp := caller.TryCall(protocol.BuildMysticHuntEnterPacket(), protocol.ActionIDMysticHuntEnter, 15*time.Second)
				if resp == nil {
					if abortErr := caller.AbortErr(); abortErr != nil {
						return nil, abortErr
					}
					return nil, nil
				}
				return protocol.ParseMysticHuntEnterPanel(resp.Payload)
			}

			panel, err := fetchEnter()
			if err != nil {
				return err
			}
			if panel == nil {
				slog.Info("仙幽猎境进入无回包，跳过", "role_id", session.RoleID())
				return nil
			}
			switch panel.Result {
			case protocol.MysticHuntResultSuccess:
				slog.Info("仙幽猎境进入成功",
					"role_id", session.RoleID(),
					"souls", len(panel.Souls),
					"gourds", mysticInventoryFromCalabashes(panel.Calabashes).summary(),
				)
			case protocol.MysticHuntResultAlreadyExit:
				slog.Info("仙幽猎境今日已退出/无需重复进入", "role_id", session.RoleID())
				scheduler.ReportCompleted(ctx, "今日仙幽猎境已完成")
				return nil
			case protocol.MysticHuntResultNoTimes:
				slog.Info("仙幽猎境今日进入次数已用尽", "role_id", session.RoleID())
				scheduler.ReportCompleted(ctx, "今日仙幽猎境次数已用尽")
				return nil
			default:
				slog.Warn("仙幽猎境进入失败",
					"role_id", session.RoleID(),
					"result", panel.Result,
					"reason", protocol.MysticHuntResultText(panel.Result),
				)
				return nil
			}

			// 若服务端返回最小载荷（无魂灵列表，如测试 Mock），进入即视为完成。
			if len(panel.Souls) == 0 {
				scheduler.ReportCompleted(ctx, "仙幽猎境当前无可捕获魂灵")
				return nil
			}

			// 3. 逐枚投掷循环：每次选最优可确保捕获目标，投掷最低阶规划葫芦并实时重拉面板以响应暴击/直满。
			capturedNames := make([]string, 0, len(panel.Souls))
			throwsUsed := make(map[int32]int)
			totalThrows := 0
			bagFull := false

			for totalThrows < mysticHuntMaxThrows {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				inv := mysticInventoryFromCalabashes(panel.Calabashes)
				candidates := evaluateMysticCandidates(panel.Souls, inv)
				target, ok := pickNextMysticTarget(candidates)
				if !ok {
					break
				}
				gourdID := target.Plan.nextItemID()
				if gourdID == 0 {
					break
				}

				slog.Info("仙幽猎境投掷葫芦",
					"role_id", session.RoleID(),
					"hunt_soul_id", target.Soul.HuntSoulID,
					"soul_name", target.Meta.Name,
					"star", target.Meta.StarID,
					"is_new", target.Soul.IsNew == 1,
					"is_xiyou", target.Soul.IsXiYou == 1,
					"fitness", fmt.Sprintf("%d/%d", target.Soul.Fitness, target.TargetFit),
					"gourd_id", gourdID,
					"gourd_name", protocol.MysticGourdName(gourdID),
					"plan", fmt.Sprintf("锻魂%d+炼魄%d+幽冥%d+黄泉%d", target.Plan.U4, target.Plan.U8, target.Plan.U12, target.Plan.U30),
				)

				capResp := caller.TryCall(
					protocol.BuildMysticHuntCaptureSoulPacket(target.Soul.HuntSoulID, gourdID),
					protocol.ActionIDMysticHuntCaptureSoul,
				)
				if capResp == nil {
					if abortErr := caller.AbortErr(); abortErr != nil {
						return abortErr
					}
					slog.Warn("仙幽猎境投掷葫芦无回包，中止本轮捕获", "role_id", session.RoleID())
					break
				}
				capRes, pErr := protocol.ParseMysticHuntCaptureSoul(capResp.Payload)
				if pErr != nil {
					slog.Warn("解析仙幽猎境捕获回包失败", "role_id", session.RoleID(), "err", pErr)
					break
				}

				if capRes.Result != protocol.MysticHuntResultSuccess {
					slog.Warn("仙幽猎境捕获未成功",
						"role_id", session.RoleID(),
						"result", capRes.Result,
						"reason", protocol.MysticHuntResultText(capRes.Result),
					)
					if capRes.Result == protocol.MysticHuntResultMaxSouls {
						bagFull = true
					}
					break
				}

				totalThrows++
				throwsUsed[gourdID]++
				if capRes.Captured() {
					tag := fmt.Sprintf("%d★%s", target.Meta.StarID, target.Meta.Name)
					if target.Soul.IsNew == 1 {
						tag = "[新]" + tag
					}
					if target.Soul.IsXiYou == 1 {
						tag = "[稀有]" + tag
					}
					capturedNames = append(capturedNames, tag)
					slog.Info("仙幽猎境成功捕获魂灵",
						"role_id", session.RoleID(),
						"soul", tag,
						"my_soul_id", capRes.MySoulID,
						"state_id", capRes.StateID,
						"add_fitness", capRes.AddFitness,
					)
				} else {
					slog.Info("仙幽猎境捕获度提升",
						"role_id", session.RoleID(),
						"soul_name", target.Meta.Name,
						"state_id", capRes.StateID,
						"add_fitness", capRes.AddFitness,
					)
				}

				if err := sleepMysticThrow(ctx); err != nil {
					return err
				}
				nextPanel, rErr := fetchEnter()
				if rErr != nil {
					return rErr
				}
				if nextPanel == nil || nextPanel.Result != protocol.MysticHuntResultSuccess {
					break
				}
				panel = nextPanel
			}

			// 4. 上报结构化执行进度
			inv := mysticInventoryFromCalabashes(panel.Calabashes)
			remCandidates := evaluateMysticCandidates(panel.Souls, inv)
			items := buildMysticProgressItems(capturedNames, throwsUsed, remCandidates, inv)

			if bagFull {
				summary := fmt.Sprintf("魂灵背包已满，已捕获 %d 只，剩余葫芦：%s", len(capturedNames), inv.summary())
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    summary,
					Items:      items,
				})
				return scheduler.NewCooldown(2*time.Hour, "仙幽猎境魂灵数量已达上限")
			}

			var summary string
			switch {
			case len(capturedNames) > 0 && len(remCandidates) == 0:
				summary = fmt.Sprintf("已捕获 %d 只（%s），场景魂灵已清空", len(capturedNames), strings.Join(capturedNames, "、"))
			case len(capturedNames) > 0:
				summary = fmt.Sprintf("已捕获 %d 只（%s），余 %d 只捕获度不足暂不触发 · 余葫：%s",
					len(capturedNames), strings.Join(capturedNames, "、"), len(remCandidates), inv.summary())
			default:
				summary = fmt.Sprintf("余 %d 只魂灵均超出当前葫芦总捕获度，未触发捕获 · %s", len(remCandidates), inv.summary())
			}
			slog.Info("仙幽猎境本轮捕获汇总",
				"role_id", session.RoleID(),
				"captured", len(capturedNames),
				"throws", totalThrows,
				"remaining_souls", len(remCandidates),
				"remaining_gourds", inv.summary(),
			)
			scheduler.ReportCompleted(ctx, summary, items...)
			return nil
		},
	)
}

func sleepMysticThrow(ctx context.Context) error {
	if mysticHuntThrowDelay <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(mysticHuntThrowDelay):
		return nil
	}
}

func buildMysticProgressItems(
	captured []string,
	throwsUsed map[int32]int,
	remaining []mysticSoulCandidate,
	inv mysticGourdInventory,
) []scheduler.ProgressItem {
	items := make([]scheduler.ProgressItem, 0, len(remaining)+2)
	usedParts := make([]string, 0, 4)
	for _, g := range protocol.MysticRegularGourds {
		if n := throwsUsed[g.ItemID]; n > 0 {
			usedParts = append(usedParts, fmt.Sprintf("%s×%d", g.Name, n))
		}
	}
	usedText := "未消耗葫芦"
	if len(usedParts) > 0 {
		usedText = "已消耗：" + strings.Join(usedParts, " ")
	}
	items = append(items, scheduler.ProgressItem{
		Key:    "gourds",
		Label:  "葫芦库存与消耗",
		Status: "done",
		Detail: fmt.Sprintf("%s · 剩余：%s", usedText, inv.summary()),
	})
	if len(captured) > 0 {
		items = append(items, scheduler.ProgressItem{
			Key:    "captured",
			Label:  fmt.Sprintf("本轮已捕获 (%d)", len(captured)),
			Status: "done",
			Detail: strings.Join(captured, "、"),
		})
	}
	for _, c := range remaining {
		tags := fmt.Sprintf("%d★", c.Meta.StarID)
		if c.Soul.IsNew == 1 {
			tags += " 未拥有"
		}
		if c.Soul.IsXiYou == 1 {
			tags += " 稀有"
		}
		items = append(items, scheduler.ProgressItem{
			Key:    fmt.Sprintf("soul_%d", c.Soul.HuntSoulID),
			Label:  fmt.Sprintf("%s (%s)", c.Meta.Name, tags),
			Status: "skipped",
			Detail: fmt.Sprintf("捕获度 %d/%d（还差 %d，当前葫芦总捕获度 %d 不足）",
				c.Soul.Fitness, c.TargetFit, c.RemainFit, inv.totalPower()),
		})
	}
	return items
}
