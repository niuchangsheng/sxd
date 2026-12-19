package app

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

const (
	bagCallTimeout     = 5 * time.Second
	bagPostActionDelay = 150 * time.Millisecond
)

// knownGiftPackTypeIDs 来源于 data/gamedata.db :: item.type_id 核验的礼包/宝箱/福袋/铜钱袋分类集合。
var knownGiftPackTypeIDs = map[int]bool{
	501:    true, // 铜/银/金宝箱
	10007:  true, // 成长/回归礼包
	10009:  true, // 神秘/活动礼包
	10010:  true, // 大礼包
	10011:  true, // 节日礼盒/礼包
	13000:  true, // 红包
	19000:  true, // 铜钱袋
	24000:  true, // 节日豪礼/红包/铜钱袋
	25000:  true, // 至尊替补礼包
	32000:  true, // 地宫宝箱
	36000:  true, // 结缘宝箱
	42001:  true, // 夫妻宝箱
	42100:  true, // 活动/终结礼包
	44001:  true, // 愚人宝箱
	160001: true, // 幸运/豪华福袋
	260001: true, // 小礼包
	340005: true, // 幻兽宝石随机包
	470000: true, // 幻兽灵玉随机包
	490000: true, // 仙弈宝箱
}

var giftPackNameKeywords = []string{
	"礼包", "礼盒", "福袋", "红包", "铜钱袋", "随机包", "宝箱", "自选包",
}

// BagController 实现 web.BagController：负责实时查询角色背包、安全打开礼包、售卖道具与刷新角色属性。
type BagController struct {
	sessions *SessionManager
	dictRepo dictionary.Repository
}

// NewBagController 创建角色背包与属性控制器。
func NewBagController(sessions *SessionManager, dictRepo dictionary.Repository) *BagController {
	return &BagController{
		sessions: sessions,
		dictRepo: dictRepo,
	}
}

func (c *BagController) lookupActiveSession(roleID string) (*client.RoleSession, error) {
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

// GetRoleBag 实时调用 Mod 2 Act 41 拉取指定角色的主背包与随身仓库列表，并结合 gamedata.db 补全元数据。
func (c *BagController) GetRoleBag(ctx context.Context, roleID string) (*web.RoleBagSnapshot, error) {
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}
	return c.fetchBagSnapshot(ctx, sess, roleID)
}

func (c *BagController) fetchBagSnapshot(ctx context.Context, sess *client.RoleSession, roleID string) (*web.RoleBagSnapshot, error) {
	qCtx, cancel := context.WithTimeout(ctx, bagCallTimeout)
	defer cancel()

	resp, err := sess.Call(qCtx, protocol.BuildGetPackItemListPacket(), protocol.ActionIDItemGetPackList)
	if err != nil {
		return nil, fmt.Errorf("查询背包列表失败: %w", err)
	}
	if resp == nil {
		return nil, fmt.Errorf("查询背包列表返回空响应")
	}
	pack, err := protocol.ParsePackItemListResponse(resp.Payload)
	if err != nil {
		return nil, fmt.Errorf("解析背包列表失败: %w", err)
	}

	packItems := c.enrichItems(pack.PackItems, true)
	warehouseItems := c.enrichItems(pack.WarehouseItems, false)
	sort.Slice(packItems, func(i, j int) bool {
		if packItems[i].GridID != packItems[j].GridID {
			return packItems[i].GridID < packItems[j].GridID
		}
		return packItems[i].PlayerItemID < packItems[j].PlayerItemID
	})
	sort.Slice(warehouseItems, func(i, j int) bool {
		if warehouseItems[i].GridID != warehouseItems[j].GridID {
			return warehouseItems[i].GridID < warehouseItems[j].GridID
		}
		return warehouseItems[i].PlayerItemID < warehouseItems[j].PlayerItemID
	})

	capVal := int(pack.PackCapacity)
	used := len(packItems)
	free := capVal - used
	if free < 0 {
		free = 0
	}

	ps := sess.GetPlayerState()
	return &web.RoleBagSnapshot{
		RoleID:            roleID,
		CharacterName:     ps.OriginNickName,
		PackCapacity:      capVal,
		PackUsed:          used,
		PackFree:          free,
		PackItems:         packItems,
		WarehouseCapacity: int(pack.WarehouseCapacity),
		WarehouseItems:    warehouseItems,
		SyncedAt:          time.Now().Format(time.RFC3339),
	}, nil
}

func (c *BagController) enrichItems(records []protocol.ItemRecord, inMainPack bool) []web.BagItemInfo {
	out := make([]web.BagItemInfo, 0, len(records))
	for _, rec := range records {
		qty := rec.Field5
		if qty <= 0 {
			qty = 1
		}
		info := web.BagItemInfo{
			PlayerItemID: rec.PlayerItemID,
			ItemID:       rec.ItemID,
			GridID:       rec.GridID,
			Quantity:     qty,
			ItemType:     rec.ItemType,
			Name:         fmt.Sprintf("道具 #%d", rec.ItemID),
			Category:     "other",
		}
		if c.dictRepo != nil {
			if dItem, err := c.dictRepo.GetItem(int(rec.ItemID)); err == nil && dItem != nil {
				if dItem.Name != "" {
					info.Name = dItem.Name
				}
				info.TypeID = dItem.TypeID
				info.Quality = dItem.Quality
				info.RequireLevel = dItem.RequireLevel
				info.Price = dItem.Price
				info.Ingot = dItem.Ingot
				info.Description = strings.TrimSpace(dItem.Description)
				info.IsGiftPack = IsGiftPackItem(dItem)
				info.Category = classifyBagCategory(dItem, info.IsGiftPack)
				info.Sellable = inMainPack && dItem.Price > 0
			}
		}
		out = append(out, info)
	}
	return out
}

// IsGiftPackItem 判定道具是否属于可直接双击打开的非元宝礼包类道具。
func IsGiftPackItem(dItem *dictionary.Item) bool {
	if dItem == nil || dItem.Ingot > 0 {
		return false
	}
	if knownGiftPackTypeIDs[dItem.TypeID] {
		return true
	}
	for _, kw := range giftPackNameKeywords {
		if strings.Contains(dItem.Name, kw) {
			return true
		}
	}
	return false
}

func classifyBagCategory(dItem *dictionary.Item, isGift bool) string {
	if isGift {
		return "gift"
	}
	if dItem == nil {
		return "other"
	}
	switch {
	case dItem.TypeID >= 1 && dItem.TypeID <= 10:
		return "equipment"
	case dItem.TypeID == 1001 || dItem.TypeID == 1002 || strings.Contains(dItem.Name, "制作卷"):
		return "scroll"
	case dItem.TypeID == 10001 || dItem.TypeID == 11001 || dItem.TypeID == 11002 || dItem.TypeID == 11003 ||
		dItem.TypeID == 20000 || dItem.TypeID == 30500 || dItem.TypeID == 30600:
		return "consumable"
	case dItem.TypeID == 10003 || dItem.TypeID == 10004 || dItem.TypeID == 8001 || dItem.TypeID == 27000 || dItem.TypeID == 29001:
		return "material"
	default:
		return "other"
	}
}

func findMatchingPackItem(snap *web.RoleBagSnapshot, gridID, itemID, playerItemID int32) (*web.BagItemInfo, bool) {
	if snap == nil {
		return nil, false
	}
	for i := range snap.PackItems {
		it := &snap.PackItems[i]
		if it.GridID != gridID || it.ItemID != itemID {
			continue
		}
		if playerItemID > 0 && it.PlayerItemID != playerItemID {
			continue
		}
		return it, true
	}
	return nil, false
}

// UseRoleGiftItem 校验格位一致性与 0 元宝/礼包红线后，调用 Mod 2 Act 53 打开指定礼包。
func (c *BagController) UseRoleGiftItem(ctx context.Context, roleID string, gridID, itemID, playerItemID int32) (*web.BagActionResult, error) {
	if gridID <= 0 || gridID > 32767 || itemID <= 0 {
		return nil, fmt.Errorf("%w: 无效的格位 (%d) 或道具 ID (%d)", web.ErrBagUnsupportedAction, gridID, itemID)
	}
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}

	// 操作前拉取实时快照核对格位，杜绝后台例程整理背包导致误开其他格位物品
	currentSnap, err := c.fetchBagSnapshot(ctx, sess, roleID)
	if err != nil {
		return nil, err
	}
	target, found := findMatchingPackItem(currentSnap, gridID, itemID, playerItemID)
	if !found {
		return &web.BagActionResult{
			OK:     false,
			Action: "use_gift",
			GridID: gridID,
			ItemID: itemID,
			Bag:    currentSnap,
		}, web.ErrBagSlotChanged
	}
	if target.Ingot > 0 {
		return nil, fmt.Errorf("%w: 「%s」涉及元宝价值，已按 0 元宝红线拦截", web.ErrBagUnsupportedAction, target.Name)
	}
	if !target.IsGiftPack {
		return nil, fmt.Errorf("%w: 「%s」不属于礼包类道具，暂不支持双击打开", web.ErrBagUnsupportedAction, target.Name)
	}

	usePkt, err := protocol.BuildUseGridItemPacket(int16(gridID))
	if err != nil {
		return nil, err
	}
	uCtx, cancel := context.WithTimeout(ctx, bagCallTimeout)
	resp, callErr := sess.Call(uCtx, usePkt, protocol.ActionIDItemUseGrid)
	cancel()
	if callErr != nil || resp == nil {
		return nil, fmt.Errorf("打开礼包请求无回包或失败: %w", callErr)
	}
	ok, code, pErr := protocol.ParseUseGridItemResponse(resp.Payload)
	if pErr != nil {
		return nil, fmt.Errorf("解析打开礼包回包失败: %w", pErr)
	}

	if ok {
		slog.Info("控制台手动打开背包礼包成功",
			"role_id", roleID,
			"grid_id", gridID,
			"item_id", itemID,
			"item_name", target.Name,
			"result_code", code,
		)
		select {
		case <-time.After(bagPostActionDelay):
		case <-ctx.Done():
		}
		_, _ = sess.FetchLatestPlayerInfo(ctx)
	} else {
		slog.Warn("控制台手动打开背包礼包被服务端拒绝",
			"role_id", roleID,
			"grid_id", gridID,
			"item_id", itemID,
			"item_name", target.Name,
			"result_code", code,
		)
	}

	refreshed, _ := c.fetchBagSnapshot(ctx, sess, roleID)
	if refreshed == nil {
		refreshed = currentSnap
	}
	msg := fmt.Sprintf("已打开「%s」", target.Name)
	if !ok {
		msg = fmt.Sprintf("未能打开「%s」(result_code=%d，可能需游戏内多选一或条件未满足)", target.Name, code)
	}
	return &web.BagActionResult{
		OK:         ok,
		Action:     "use_gift",
		GridID:     gridID,
		ItemID:     itemID,
		ItemName:   target.Name,
		ResultCode: code,
		Message:    msg,
		Bag:        refreshed,
	}, nil
}

// SellRoleBagItem 校验格位一致性后，调用 Mod 2 Act 73 售卖指定格位道具并刷新背包与角色资产。
func (c *BagController) SellRoleBagItem(ctx context.Context, roleID string, gridID, itemID, playerItemID int32) (*web.BagActionResult, error) {
	if gridID <= 0 || gridID > 32767 || itemID <= 0 {
		return nil, fmt.Errorf("%w: 无效的格位 (%d) 或道具 ID (%d)", web.ErrBagUnsupportedAction, gridID, itemID)
	}
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}

	currentSnap, err := c.fetchBagSnapshot(ctx, sess, roleID)
	if err != nil {
		return nil, err
	}
	target, found := findMatchingPackItem(currentSnap, gridID, itemID, playerItemID)
	if !found {
		return &web.BagActionResult{
			OK:     false,
			Action: "sell",
			GridID: gridID,
			ItemID: itemID,
			Bag:    currentSnap,
		}, web.ErrBagSlotChanged
	}

	sellPkt, err := protocol.BuildSellItemPacket(int16(gridID))
	if err != nil {
		return nil, err
	}
	sCtx, cancel := context.WithTimeout(ctx, bagCallTimeout)
	resp, callErr := sess.Call(sCtx, sellPkt, protocol.ActionIDItemSell)
	cancel()
	if callErr != nil || resp == nil {
		return nil, fmt.Errorf("售卖道具请求无回包或失败: %w", callErr)
	}
	ok, code, pErr := protocol.ParseSellItemResponse(resp.Payload)
	if pErr != nil {
		return nil, fmt.Errorf("解析售卖道具回包失败: %w", pErr)
	}

	if ok {
		slog.Info("控制台手动售卖背包道具成功",
			"role_id", roleID,
			"grid_id", gridID,
			"item_id", itemID,
			"item_name", target.Name,
			"quantity", target.Quantity,
			"unit_price", target.Price,
			"result_code", code,
		)
		select {
		case <-time.After(bagPostActionDelay):
		case <-ctx.Done():
		}
		_, _ = sess.FetchLatestPlayerInfo(ctx)
	} else {
		slog.Warn("控制台手动售卖背包道具被服务端拒绝",
			"role_id", roleID,
			"grid_id", gridID,
			"item_id", itemID,
			"item_name", target.Name,
			"result_code", code,
		)
	}

	refreshed, _ := c.fetchBagSnapshot(ctx, sess, roleID)
	if refreshed == nil {
		refreshed = currentSnap
	}
	msg := fmt.Sprintf("已售出「%s」×%d", target.Name, target.Quantity)
	if ok && target.Price > 0 {
		msg = fmt.Sprintf("已售出「%s」×%d（预计获得 %d 铜钱）", target.Name, target.Quantity, int64(target.Price)*int64(target.Quantity))
	} else if !ok {
		msg = fmt.Sprintf("服务端拒绝售卖「%s」(result_code=%d，可能为不可出售/绑定道具)", target.Name, code)
	}
	return &web.BagActionResult{
		OK:         ok,
		Action:     "sell",
		GridID:     gridID,
		ItemID:     itemID,
		ItemName:   target.Name,
		ResultCode: code,
		Message:    msg,
		Bag:        refreshed,
	}, nil
}

// RefreshRoleAttributes 主动拉取 Mod 0 Act 2 最新角色属性快照。
func (c *BagController) RefreshRoleAttributes(ctx context.Context, roleID string) error {
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return err
	}
	_, err = sess.FetchLatestPlayerInfo(ctx)
	return err
}
