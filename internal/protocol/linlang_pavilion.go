package protocol

import (
	"fmt"
	"math"
)

// 琳琅阁协议定义 (Mod_LinlangPavilion_Base, Module 651)。
//
// 依据 2026 官方 Main.swf (Mod_LinlangPavilion_Base / LinlangPavilionData / LinlangPavilionView / LinlangPavilionType):
//   - 651/0 (0x028B0000) open_panel:   request=[]
//     response=[Int tong_tian_tower_heaven, [[Int item_list_id, Int discount_id, Int is_buy]],
//     Int lin_lang_ling, Int refresh_time, Int is_lucky_day, Int lucky_day_times,
//     Int npc_friendship, Int free_refresh_count, Int ingot_refresh_count, Int free_expire_time]
//   - 651/1 (0x028B0001) buy_item:     request=[Int item_list_id]  response=[UByte result]
//   - 651/2 (0x028B0002) refresh_item: request=[]                  response=[UByte result]
//
// 严格遵守 0 元宝红线：
//   - 仅允许购买 cost_item_id == 1747 (铜钱) 的货位，凡 cost_item_id == 3345 (游戏元宝) 或未知货位一律拒绝；
//   - 刷新仅允许在 free_refresh_count > 0 或琳琅特权未过期 (free_expire_time > now && ingot_refresh_count > 0) 时执行，绝不触发元宝刷新。
const (
	ActionIDLinlangOpenPanel   uint32 = 0x028B0000 // Mod 651, Act 0
	ActionIDLinlangBuyItem     uint32 = 0x028B0001 // Mod 651, Act 1
	ActionIDLinlangRefreshItem uint32 = 0x028B0002 // Mod 651, Act 2
)

// Mod_LinlangPavilion_Base 结果码常量。
const (
	LinlangResultSuccess           uint8 = 0  // SUCCESS
	LinlangResultFailed            uint8 = 1  // FAILD
	LinlangResultNotEnoughIngot    uint8 = 2  // NOT_ENOUGH_INGOT
	LinlangResultNotEnoughCoin     uint8 = 3  // NOT_ENOUGH_COIN
	LinlangResultNotEnoughResource uint8 = 4  // NOT_ENOUGH_RESOURCE
	LinlangResultIsBuy             uint8 = 5  // IS_BUY
	LinlangResultItemError         uint8 = 6  // ITEM_ERROR
	LinlangResultPackFull          uint8 = 7  // ITEM_PACK_FULL
	LinlangResultCountLimit        uint8 = 8  // COUNT_LIMIT
	LinlangResultUnSet             uint8 = 9  // UN_SET
	LinlangResultItemEmpty         uint8 = 10 // ITEM_EMPTY
)

// 琳琅阁货币道具 ID（对应 LinlangPavilionType.ItemListLinlangPavilionObj.cost_item_id）。
const (
	LinlangCostCoinItemID  int32 = 1747 // 铜钱（唯一允许自动消费的货币）
	LinlangCostIngotItemID int32 = 3345 // 游戏元宝（严格禁止）
)

// LinlangShelfEntry 表示 651/0 open_panel 返回的单个实时货架槽位。
type LinlangShelfEntry struct {
	ItemListID int32 // 对应 LinlangPavilionSlotsByID 的主键 ID，同时也是 651/1 buy_item 的入参
	DiscountID int32 // 对应 LinlangPavilionDiscountsByID 的折扣 ID
	IsBuy      bool  // true 表示本轮已购买
}

// LinlangPanelInfo 表示 651/0 (open_panel) 回包完整信息。
type LinlangPanelInfo struct {
	TongTianTowerHeaven int32
	Items               []LinlangShelfEntry
	LinLangLing         int32 // 琳琅令数量
	RefreshTime         int32 // 下次自动刷新时间（秒或 Unix 时间戳）
	IsLuckyDay          int32
	LuckyDayTimes       int32
	NPCFriendship       int32
	FreeRefreshCount    int32 // 剩余免费刷新次数
	IngotRefreshCount   int32 // 剩余元宝刷新次数
	FreeExpireTime      int32 // 琳琅特权宝珠到期 Unix 时间戳
}

// ResolvedLinlangItem 将实时货位与静态配置、折扣档位合并后的安全结算视图。
type ResolvedLinlangItem struct {
	Slot       LinlangPavilionSlotDef
	Discount   int32 // 100=原价, 90=9折, 60=6折, 40=4折
	ActualCost int64 // ceil(CostItemNum * Discount / 100)
	IsBuy      bool
	IsCoin     bool // 仅当 CostItemID == 1747 时为 true
	IsIngot    bool // 非铜钱货位一律按元宝/高危拦截
}

// ResolveLinlangShelfItem 根据静态货位表与折扣表解析单件琳琅阁货架商品。
// 若静态表缺失该槽位则 fail-closed 返回 ok=false。
func ResolveLinlangShelfItem(entry LinlangShelfEntry) (ResolvedLinlangItem, bool) {
	slot, ok := LinlangPavilionSlotsByID[entry.ItemListID]
	if !ok {
		return ResolvedLinlangItem{}, false
	}
	discount := int32(100)
	if disc, hasDisc := LinlangPavilionDiscountsByID[entry.DiscountID]; hasDisc && disc.Discount > 0 {
		discount = disc.Discount
	}
	actualCost := int64(math.Ceil(float64(slot.CostItemNum) * float64(discount) / 100.0))
	isCoin := slot.CostItemID == LinlangCostCoinItemID
	return ResolvedLinlangItem{
		Slot:       slot,
		Discount:   discount,
		ActualCost: actualCost,
		IsBuy:      entry.IsBuy,
		IsCoin:     isCoin,
		IsIngot:    !isCoin,
	}, true
}

// BuildLinlangOpenPanelPacket 构造 651/0 (open_panel) 查询封包。
func BuildLinlangOpenPanelPacket() *Packet {
	return NewPacket(ActionIDLinlangOpenPanel, nil)
}

// ParseLinlangOpenPanel 解析 651/0 (open_panel) 回包。
func ParseLinlangOpenPanel(payload []byte) (*LinlangPanelInfo, error) {
	r := NewReader(payload)
	info := &LinlangPanelInfo{}
	var err error

	if info.TongTianTowerHeaven, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read heaven: %w", err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("linlang open_panel: read item_list len: %w", err)
	}
	info.Items = make([]LinlangShelfEntry, 0, n)
	for i := 0; i < int(n); i++ {
		slotID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("linlang open_panel: read item[%d].id: %w", i, err)
		}
		discID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("linlang open_panel: read item[%d].discount_id: %w", i, err)
		}
		isBuy, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("linlang open_panel: read item[%d].is_buy: %w", i, err)
		}
		info.Items = append(info.Items, LinlangShelfEntry{
			ItemListID: slotID,
			DiscountID: discID,
			IsBuy:      isBuy != 0,
		})
	}
	if info.LinLangLing, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read lin_lang_ling: %w", err)
	}
	if info.RefreshTime, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read refresh_time: %w", err)
	}
	if info.IsLuckyDay, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read is_lucky_day: %w", err)
	}
	if info.LuckyDayTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read lucky_day_times: %w", err)
	}
	if info.NPCFriendship, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read npc_friendship: %w", err)
	}
	if info.FreeRefreshCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read free_refresh_count: %w", err)
	}
	if info.IngotRefreshCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read ingot_refresh_count: %w", err)
	}
	if info.FreeExpireTime, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("linlang open_panel: read free_expire_time: %w", err)
	}
	return info, nil
}

// BuildLinlangBuyItemPacket 构造 651/1 (buy_item) 购买封包。
func BuildLinlangBuyItemPacket(itemListID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(itemListID)
	return NewPacket(ActionIDLinlangBuyItem, w.Bytes())
}

// ParseLinlangBuyResult 解析 651/1 (buy_item) 结果码。
func ParseLinlangBuyResult(payload []byte) (uint8, error) {
	if len(payload) < 1 {
		return 0, fmt.Errorf("linlang buy_item: empty payload")
	}
	return payload[0], nil
}

// BuildLinlangRefreshPacket 构造 651/2 (refresh_item) 刷新封包。
func BuildLinlangRefreshPacket() *Packet {
	return NewPacket(ActionIDLinlangRefreshItem, nil)
}

// ParseLinlangRefreshResult 解析 651/2 (refresh_item) 结果码。
func ParseLinlangRefreshResult(payload []byte) (uint8, error) {
	if len(payload) < 1 {
		return 0, fmt.Errorf("linlang refresh_item: empty payload")
	}
	return payload[0], nil
}

// LinlangResultText 返回 651 协议结果码的可读中文说明。
func LinlangResultText(code uint8) string {
	switch code {
	case LinlangResultSuccess:
		return "成功"
	case LinlangResultNotEnoughIngot:
		return "元宝不足(触发红线保护)"
	case LinlangResultNotEnoughCoin:
		return "铜钱不足"
	case LinlangResultNotEnoughResource:
		return "资源不足"
	case LinlangResultIsBuy:
		return "已购买"
	case LinlangResultItemError:
		return "物品错误"
	case LinlangResultPackFull:
		return "背包已满"
	case LinlangResultCountLimit:
		return "刷新次数限制"
	case LinlangResultUnSet:
		return "未设置"
	case LinlangResultItemEmpty:
		return "无可购买物品"
	default:
		return fmt.Sprintf("失败(%d)", code)
	}
}
