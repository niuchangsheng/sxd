package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

const (
	jewelCallTimeout   = 5 * time.Second
	jewelStepDelay     = 120 * time.Millisecond
	jewelMaxBatchChunk = 500 // 单次 207/4 合成请求最多发 500 次，避免超大批量异常
)

var jewelLevelNames = [11]string{
	"",
	"一级魔石", "二级魔石", "三级魔石", "四级魔石", "五级魔石",
	"六级魔石", "七级魔石", "八级魔石", "九级魔石", "十级魔石",
}

// JewelController 实现 web.JewelController：提供实时魔石库存查询与受铜钱上限保护的手动合成功能。
type JewelController struct {
	sessions *SessionManager
}

func NewJewelController(sessions *SessionManager) *JewelController {
	return &JewelController{sessions: sessions}
}

func (c *JewelController) lookupActiveSession(roleID string) (*client.RoleSession, error) {
	if c.sessions == nil {
		return nil, fmt.Errorf("%w: %s", web.ErrBagRoleNotFound, roleID)
	}
	sess, ok := c.sessions.GetSession(roleID)
	if !ok || sess == nil {
		return nil, fmt.Errorf("%w: %s", web.ErrBagRoleNotFound, roleID)
	}
	if sess.State() != client.StateActive {
		return nil, fmt.Errorf("%w (%s 当前状态: %s)", web.ErrBagNotConnected, roleID, sess.State().String())
	}
	return sess, nil
}

func (c *JewelController) GetRoleJewel(ctx context.Context, roleID string) (*web.RoleJewelSnapshot, error) {
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}
	return c.fetchJewelSnapshot(ctx, sess, roleID)
}

func (c *JewelController) fetchJewelSnapshot(ctx context.Context, sess *client.RoleSession, roleID string) (*web.RoleJewelSnapshot, error) {
	qCtx, cancel := context.WithTimeout(ctx, jewelCallTimeout)
	defer cancel()

	packResp, err := sess.Call(qCtx, protocol.BuildJewelGetPackListPacket(), protocol.ActionIDJewelGetPackList)
	if err != nil {
		return nil, fmt.Errorf("查询魔石背包失败: %w", err)
	}
	if packResp == nil {
		return nil, fmt.Errorf("查询魔石背包返回空响应")
	}
	entries, err := protocol.ParseJewelPackListResponse(packResp.Payload)
	if err != nil {
		return nil, fmt.Errorf("解析魔石背包失败: %w", err)
	}

	scrapCtx, scrapCancel := context.WithTimeout(ctx, jewelCallTimeout)
	defer scrapCancel()
	var scrapNum, freeTimes int32
	if scrapResp, err := sess.Call(scrapCtx, protocol.BuildJewelGetScrapPacket(), protocol.ActionIDJewelGetScrap); err == nil && scrapResp != nil {
		if parsed, pErr := protocol.ParseJewelScrapResponse(scrapResp.Payload); pErr == nil {
			scrapNum = parsed.JewelScrap
			freeTimes = parsed.FreeTimes
		}
	}

	// 按 1..10 级聚合背包中未镶嵌 (PlayerItemID == 0) 魔石数量
	counts := make([]int32, 11)
	for _, e := range entries {
		if e.PlayerItemID != 0 {
			continue
		}
		lv := int(e.Level)
		if lv < 1 || lv > 10 {
			if e.ItemID >= 3051 && e.ItemID <= 3060 {
				lv = int(e.ItemID - 3050)
			}
		}
		if lv >= 1 && lv <= 10 && e.Number > 0 {
			counts[lv] += e.Number
		}
	}

	levels := make([]web.JewelLevelInfo, 0, 10)
	for _, rec := range protocol.JewelRecipes {
		var maxMake int32
		if rec.Level == 1 {
			maxMake = scrapNum / rec.MaterialNum
		} else {
			maxMake = counts[rec.Level-1] / rec.MaterialNum
		}
		levels = append(levels, web.JewelLevelInfo{
			Level:         rec.Level,
			ItemID:        rec.ItemID,
			Name:          jewelLevelNames[rec.Level],
			Count:         counts[rec.Level],
			MaterialID:    rec.MaterialID,
			MaterialNum:   rec.MaterialNum,
			CoinPerMake:   rec.CoinCost,
			MaxSingleMake: maxMake,
		})
	}

	ps := sess.GetPlayerState()
	return &web.RoleJewelSnapshot{
		RoleID:        roleID,
		CharacterName: ps.OriginNickName,
		Coins:         ps.Coins,
		JewelScrap:    scrapNum,
		FreeTimes:     freeTimes,
		CoinPerMake:   protocol.JewelCoinPerMake,
		Levels:        levels,
		SyncedAt:      time.Now().Format(time.RFC3339),
	}, nil
}

// MakeRoleJewel 手动触发魔石合成（严格 0 元宝、受铜钱预算与角色铜钱余额双重保护）。
func (c *JewelController) MakeRoleJewel(ctx context.Context, roleID string, req web.JewelMakeRequest) (*web.JewelMakeResult, error) {
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "single"
	}
	if mode != "single" && mode != "cascade" {
		return nil, fmt.Errorf("%w: 不支持的合成模式 %q", web.ErrBagUnsupportedAction, mode)
	}

	snap, err := c.fetchJewelSnapshot(ctx, sess, roleID)
	if err != nil {
		return nil, err
	}

	// 计算可用铜钱预算（绝不超过当前持有铜钱，若指定 max_coins 则取较小值）
	budgetCoins := snap.Coins
	if req.MaxCoins > 0 && req.MaxCoins < budgetCoins {
		budgetCoins = req.MaxCoins
	}
	if budgetCoins < 0 {
		budgetCoins = 0
	}
	remFree := snap.FreeTimes
	var spentCoins int64

	// 本地推演库存
	counts := make([]int32, 11)
	for _, lv := range snap.Levels {
		if lv.Level >= 1 && lv.Level <= 10 {
			counts[lv.Level] = lv.Count
		}
	}
	scrap := snap.JewelScrap

	// 计算本次计划要执行的 (level, wantCount) 步骤
	type planStep struct {
		level int
		count int32
	}
	var plan []planStep

	if mode == "single" {
		if req.TargetLevel < 1 || req.TargetLevel > 10 || req.Count <= 0 {
			return nil, fmt.Errorf("%w: 无效的目标阶数 (%d) 或数量 (%d)", web.ErrBagUnsupportedAction, req.TargetLevel, req.Count)
		}
		plan = append(plan, planStep{level: req.TargetLevel, count: req.Count})
	} else {
		if req.ToLevel < 2 || req.ToLevel > 10 {
			return nil, fmt.Errorf("%w: 级联合成目标阶数须在 2~10 之间 (got %d)", web.ErrBagUnsupportedAction, req.ToLevel)
		}
		startLv := 2
		if req.IncludeScrap {
			startLv = 1
		}
		for lv := startLv; lv <= req.ToLevel; lv++ {
			plan = append(plan, planStep{level: lv, count: 0}) // 0 表示按当前材料+预算尽可能多合
		}
	}

	var reports []web.JewelMakeStepReport
	var totalMade int32
	stopReason := ""

	for _, st := range plan {
		rec, ok := protocol.JewelRecipeByLevel(st.level)
		if !ok {
			continue
		}
		var availByMat int32
		if st.level == 1 {
			availByMat = scrap / rec.MaterialNum
		} else {
			availByMat = counts[st.level-1] / rec.MaterialNum
		}
		if availByMat <= 0 {
			continue
		}
		want := st.count
		if want <= 0 || want > availByMat {
			want = availByMat
		}

		// 受预算（含福神免费次数）限制可合成次数
		remBudget := budgetCoins - spentCoins
		maxByCoins := remFree + int32(remBudget/rec.CoinCost)
		if maxByCoins <= 0 {
			stopReason = "铜钱预算或余额不足，已提前停止"
			break
		}
		if want > maxByCoins {
			want = maxByCoins
			stopReason = "已达到本次设定的铜钱上限，提前停止"
		}

		// 分块发送 207/4
		var lvMade int32
		var lvEstCoins int64
		var lastCode uint8
		failed := false
		for want > 0 {
			chunk := want
			if chunk > jewelMaxBatchChunk {
				chunk = jewelMaxBatchChunk
			}
			pkt, pErr := protocol.BuildJewelMakePacket(rec.ItemID, chunk)
			if pErr != nil {
				return nil, pErr
			}
			cCtx, cCancel := context.WithTimeout(ctx, jewelCallTimeout)
			resp, cErr := sess.Call(cCtx, pkt, protocol.ActionIDJewelMake)
			cCancel()
			if cErr != nil {
				return nil, fmt.Errorf("发送合成 %s 请求失败: %w", jewelLevelNames[st.level], cErr)
			}
			if resp == nil {
				return nil, fmt.Errorf("合成 %s 返回空响应", jewelLevelNames[st.level])
			}
			parsed, parseErr := protocol.ParseJewelMakeResponse(resp.Payload)
			if parseErr != nil {
				return nil, fmt.Errorf("解析合成 %s 回包失败: %w", jewelLevelNames[st.level], parseErr)
			}
			lastCode = parsed.Result
			if !parsed.OK() {
				failed = true
				switch parsed.Result {
				case protocol.JewelResultNotEnoughCoin:
					stopReason = "服务端提示铜钱不足，已停止合成"
				case protocol.JewelResultPackFull:
					stopReason = "魔石背包已满，已停止合成"
				case protocol.JewelResultNotEnoughJewel:
					stopReason = "材料魔石不足，已停止合成"
				default:
					stopReason = fmt.Sprintf("服务端拒绝合成 (result=%d)", parsed.Result)
				}
				break
			}

			// 扣除免费次数并统计铜钱消耗
			usedFree := chunk
			if usedFree > remFree {
				usedFree = remFree
			}
			remFree -= usedFree
			paidCount := chunk - usedFree
			chunkCoins := int64(paidCount) * rec.CoinCost

			spentCoins += chunkCoins
			lvEstCoins += chunkCoins
			lvMade += chunk
			totalMade += chunk
			want -= chunk

			// 更新本地推演库存供下一级使用
			if st.level == 1 {
				scrap = parsed.JewelScrap
				counts[1] += chunk
			} else {
				counts[st.level-1] -= chunk * rec.MaterialNum
				counts[st.level] += chunk
			}
			time.Sleep(jewelStepDelay)
		}

		if lvMade > 0 || failed {
			reports = append(reports, web.JewelMakeStepReport{
				Level:      st.level,
				ItemID:     rec.ItemID,
				Name:       jewelLevelNames[st.level],
				Count:      lvMade,
				EstCoins:   lvEstCoins,
				ResultCode: lastCode,
			})
		}
		if failed {
			break
		}
	}

	if totalMade > 0 {
		// 顺手刷新一次角色最新铜钱
		rCtx, rCancel := context.WithTimeout(ctx, jewelCallTimeout)
		_, _ = sess.FetchLatestPlayerInfo(rCtx)
		rCancel()
		slog.Info("手动魔石合成完成",
			"role_id", roleID,
			"mode", mode,
			"total_made", totalMade,
			"est_coins", spentCoins,
			"stop_reason", stopReason,
		)
	}

	refreshed, _ := c.fetchJewelSnapshot(ctx, sess, roleID)
	if refreshed == nil {
		refreshed = snap
	}

	ok := totalMade > 0 || stopReason == ""
	var msg string
	if totalMade == 0 {
		if stopReason != "" {
			msg = stopReason
		} else {
			msg = "当前没有可合成的魔石"
		}
	} else {
		parts := make([]string, 0, len(reports))
		for _, rep := range reports {
			if rep.Count > 0 {
				parts = append(parts, fmt.Sprintf("%s×%d", rep.Name, rep.Count))
			}
		}
		msg = fmt.Sprintf("合成完成：%s（预计消耗约 %.2f 万铜钱）", strings.Join(parts, "、"), float64(spentCoins)/10000.0)
		if stopReason != "" {
			msg += "；" + stopReason
		}
	}

	return &web.JewelMakeResult{
		OK:         ok,
		Mode:       mode,
		TotalMade:  totalMade,
		EstCoins:   spentCoins,
		Steps:      reports,
		StopReason: stopReason,
		Message:    msg,
		Snapshot:   refreshed,
	}, nil
}
