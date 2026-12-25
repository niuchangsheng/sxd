package minigame

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const (
	phantomGemCallTimeout = 5 * time.Second
	phantomGemMaxSteps    = 40 // 单轮最多执行 40 次升阶防止意外死循环
)

// PhantomGemMergePlan 描述一次 100% 安全的幻兽宝石升阶操作（同类、未镶嵌、最高 5 阶）。
type PhantomGemMergePlan struct {
	GemID         int32
	GemName       string
	TargetID      int32
	FromStep      int32
	ToStep        int32
	MaterialIDs   []int32
	TargetCurExp  int32
	NeedExp       int32
	ProvidedExp   int32
}

// SelectPhantomGemMergePlan 从幻兽宝石背包中挑选一次 100% 必成功的同类未镶嵌宝石升阶方案。
// 安全铁律：
//  1. 绝不触碰已镶嵌在经脉上的宝石 (MeridiansID != 0)；
//  2. 只拿同种类 (相同 GemID) 的闲置宝石作为材料，绝不跨种类互吃；
//  3. maxStep 硬顶 protocol.PhantomGemSafeMaxStep (5 阶，官方表 init_prob=1000，0 铜钱、0 元宝、0 失败损耗)；
//  4. 优先用低阶同类宝石凑出最小溢出组合，刚好满足下一阶所需经验。
func SelectPhantomGemMergePlan(gems []protocol.PhantomGemEntry, maxStep int32) *PhantomGemMergePlan {
	if maxStep <= 1 || maxStep > protocol.PhantomGemSafeMaxStep {
		maxStep = protocol.PhantomGemSafeMaxStep
	}
	byGem := make(map[int32][]protocol.PhantomGemEntry)
	for _, g := range gems {
		if g.MeridiansID != 0 || g.PlayerGemID <= 0 || g.StepID < 1 || g.StepID >= maxStep {
			continue
		}
		if g.Exp <= 0 {
			if info, ok := protocol.PhantomGemStepTable[g.StepID]; ok {
				g.Exp = info.Exp
			}
		}
		byGem[g.GemID] = append(byGem[g.GemID], g)
	}

	// 按 gem_id 稳定顺序遍历
	gemIDs := make([]int32, 0, len(byGem))
	for gid := range byGem {
		gemIDs = append(gemIDs, gid)
	}
	sort.Slice(gemIDs, func(i, j int) bool { return gemIDs[i] < gemIDs[j] })

	for _, gid := range gemIDs {
		pool := byGem[gid]
		if len(pool) < 2 {
			continue
		}
		// 按阶数降序、经验降序、ID 升序排列，优先升阶已有的较高阶同类宝石
		sort.Slice(pool, func(i, j int) bool {
			if pool[i].StepID != pool[j].StepID {
				return pool[i].StepID > pool[j].StepID
			}
			if pool[i].Exp != pool[j].Exp {
				return pool[i].Exp > pool[j].Exp
			}
			return pool[i].PlayerGemID < pool[j].PlayerGemID
		})

		for ti := range pool {
			target := pool[ti]
			nextStep := target.StepID + 1
			if nextStep > maxStep {
				continue
			}
			nextInfo, ok := protocol.PhantomGemStepTable[nextStep]
			if !ok || nextInfo.InitProb < 1000 {
				continue
			}
			need := nextInfo.Exp - target.Exp
			if need <= 0 {
				continue
			}

			// 候选材料：同类、未镶嵌、阶数 <= target.StepID（绝不拿更高阶宝石当狗粮）
			mats := make([]protocol.PhantomGemEntry, 0, len(pool)-1)
			var totalAvail int32
			for mi, m := range pool {
				if mi == ti || m.StepID > target.StepID {
					continue
				}
				mats = append(mats, m)
				totalAvail += m.Exp
			}
			if totalAvail < need {
				continue
			}

			// 按阶数升序、经验升序排序，贪心先选低阶材料；若最后一步溢出过大则尝试向前回溯裁剪多余低阶项
			sort.Slice(mats, func(i, j int) bool {
				if mats[i].StepID != mats[j].StepID {
					return mats[i].StepID < mats[j].StepID
				}
				if mats[i].Exp != mats[j].Exp {
					return mats[i].Exp < mats[j].Exp
				}
				return mats[i].PlayerGemID < mats[j].PlayerGemID
			})

			chosen := make([]protocol.PhantomGemEntry, 0, len(mats))
			var sum int32
			for _, m := range mats {
				chosen = append(chosen, m)
				sum += m.Exp
				if sum >= need {
					break
				}
			}
			// 剔除多余的小材料减少溢出浪费（逆序尝试移除不影响 sum >= need 的项）
			if sum > need && len(chosen) > 1 {
				trimmed := make([]protocol.PhantomGemEntry, 0, len(chosen))
				for i := 0; i < len(chosen); i++ {
					if sum-chosen[i].Exp >= need {
						sum -= chosen[i].Exp
						continue
					}
					trimmed = append(trimmed, chosen[i])
				}
				chosen = trimmed
			}

			matIDs := make([]int32, 0, len(chosen))
			for _, m := range chosen {
				matIDs = append(matIDs, m.PlayerGemID)
			}
			name := protocol.PhantomGemNames[gid]
			if name == "" {
				name = fmt.Sprintf("幻兽宝石#%d", gid)
			}
			return &PhantomGemMergePlan{
				GemID:        gid,
				GemName:      name,
				TargetID:     target.PlayerGemID,
				FromStep:     target.StepID,
				ToStep:       nextStep,
				MaterialIDs:  matIDs,
				TargetCurExp: target.Exp,
				NeedExp:      need,
				ProvidedExp:  sum,
			}
		}
	}
	return nil
}

// NewPhantomGemMergeRoutine 构造「幻兽宝石自动合成」例程 (Mod_PhantomGem_Base, Module 695)。
// 仅合并背包中未镶嵌的同类低阶宝石，严格封顶 5 阶 (100% 成功、0 铜钱、0 元宝、0 失败损耗)。
func NewPhantomGemMergeRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"phantom_gem_merge",
		"minigame",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -8),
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
			mergedCount := 0
			lastDetail := ""

			for step := 0; step < phantomGemMaxSteps; step++ {
				qCtx, cancel := context.WithTimeout(ctx, phantomGemCallTimeout)
				resp, err := session.Call(qCtx, protocol.BuildPhantomGemBagPanelPacket(), protocol.ActionIDPhantomGemBagPanel)
				cancel()
				if err != nil {
					if step == 0 {
						return fmt.Errorf("查询幻兽宝石背包失败: %w", err)
					}
					break
				}
				if resp == nil || len(resp.Payload) < 2 {
					if step == 0 {
						scheduler.ReportNotOpen(ctx, "幻兽宝石面板无回包（可能未开放）")
						return nil
					}
					break
				}
				gems, err := protocol.ParsePhantomGemBagPanelResponse(resp.Payload)
				if err != nil {
					return fmt.Errorf("解析幻兽宝石背包失败: %w", err)
				}

				plan := SelectPhantomGemMergePlan(gems, protocol.PhantomGemSafeMaxStep)
				if plan == nil {
					break
				}

				pkt, err := protocol.BuildPhantomGemStepUpPacket(plan.TargetID, plan.MaterialIDs, 0)
				if err != nil {
					return err
				}
				upCtx, upCancel := context.WithTimeout(ctx, phantomGemCallTimeout)
				upResp, err := session.Call(upCtx, pkt, protocol.ActionIDPhantomGemStepUp)
				upCancel()
				if err != nil {
					return fmt.Errorf("幻兽宝石升阶请求失败: %w", err)
				}
				if upResp == nil {
					break
				}
				code, err := protocol.ParsePhantomGemStepUpResponse(upResp.Payload)
				if err != nil {
					return err
				}
				if code != protocol.PhantomGemResultSuccess {
					slog.Warn("幻兽宝石自动合成中止",
						"role_id", roleID,
						"gem", plan.GemName,
						"from_step", plan.FromStep,
						"to_step", plan.ToStep,
						"result_code", code,
					)
					break
				}

				mergedCount++
				lastDetail = fmt.Sprintf("%s %d阶→%d阶", plan.GemName, plan.FromStep, plan.ToStep)
				slog.Info("幻兽宝石自动合成成功",
					"role_id", roleID,
					"gem", plan.GemName,
					"from_step", plan.FromStep,
					"to_step", plan.ToStep,
					"consumed_materials", len(plan.MaterialIDs),
					"provided_exp", plan.ProvidedExp,
					"need_exp", plan.NeedExp,
				)
				time.Sleep(150 * time.Millisecond)
			}

			if mergedCount > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("本次安全合成 %d 次（最新：%s，上限5阶100%%成功）", mergedCount, lastDetail))
			} else {
				scheduler.ReportCompleted(ctx, "背包闲置同类宝石暂无可 100% 安全升阶项（上限5阶）")
			}
			return nil
		},
	)
}
