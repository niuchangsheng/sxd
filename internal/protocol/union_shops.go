package protocol

import "fmt"

// 仙盟功勋商店（Mod_StUnionBesiegeHonorShop_Base, Module 224, 圣域协议）
// 与 仙盟群盟会商店（Mod_StUnionSixvsixShop_Base, Module 258, 圣域协议）。
//
// 协议依据 (Main.swf):
//   - Mod_StUnionBesiegeHonorShop_Base (224):
//       buy            (224/0): req=[Byte shop_id, Byte count]
//                               resp=[UByte result, Int item_number]
//       get_bought_list(224/1): req=[]
//                               resp=[Int honor, [[Int item_id, Int item_number]], [[Int item_id, Byte has_buy_count]]]
//   - Mod_StUnionSixvsixShop_Base (258):
//       get_exchange_list(258/0): req=[]
//                                 resp=[[[Byte shop_id, Int count, Short exchanged_count]], Int score]
//       exchange         (258/1): req=[Byte shop_id, Short count]
//                                 resp=[UByte result]
const (
	// ActionIDStUnionBesiegeHonorShopBuy 仙盟功勋商店购买 (224/0)
	ActionIDStUnionBesiegeHonorShopBuy uint32 = 0x00E00000
	// ActionIDStUnionBesiegeHonorShopList 仙盟功勋商店列表与功勋余额 (224/1)
	ActionIDStUnionBesiegeHonorShopList uint32 = 0x00E00001

	// ActionIDStUnionSixvsixShopList 仙盟群盟会商店列表与积分余额 (258/0)
	ActionIDStUnionSixvsixShopList uint32 = 0x01020000
	// ActionIDStUnionSixvsixShopExchange 仙盟群盟会商店兑换 (258/1)
	ActionIDStUnionSixvsixShopExchange uint32 = 0x01020001

	// Mod_StUnionBesiegeHonorShop_Base 响应码
	HonorShopResultSuccess        uint8 = 0
	HonorShopResultNoEnoughHonor  uint8 = 1
	HonorShopResultFunctionNoOpen uint8 = 2
	HonorShopResultAlreadyBought  uint8 = 3

	// Mod_StUnionSixvsixShop_Base 响应码
	SixvsixShopResultSuccess            uint8 = 0
	SixvsixShopResultFunctionNoOpen     uint8 = 1
	SixvsixShopResultExchangeCountLimit uint8 = 2
	SixvsixShopResultNoEnoughScore      uint8 = 3
	SixvsixShopResultItemFunctionNoOpen uint8 = 4
)

// StUnionHonorShopGood 描述仙盟攻城战功勋商店（Mod 224）的静态条目（纯功勋定价，0 元宝）。
type StUnionHonorShopGood struct {
	ShopID     int8   // 商店条目 ID (224/0 请求入参)
	ItemID     int32  // 道具 ID (224/1 回包键与 shop.items 匹配键)
	Name       string // 中文名称
	Sign       string // 英文标识
	ItemCount  int32  // 单份数量（1747 铜钱静态为 0，由服务端按等级动态计算）
	HonorPrice int32  // 单份所需仙盟功勋
	Limit      int32  // 限购次数
	Seq        int32  // 面板排序号
}

// StUnionHonorShopCatalog 官方 Main.swf :: StUnionBesiegeHonorShopType.ShopTypeArr 全部 9 项商品（按 seq 排序，严格 0 元宝）。
var StUnionHonorShopCatalog = []StUnionHonorShopGood{
	{ShopID: 3, ItemID: 1747, Name: "铜钱", Sign: "HonorCoin", ItemCount: 1, HonorPrice: 30, Limit: 5, Seq: 1},
	{ShopID: 1, ItemID: 347, Name: "黄玉牌", Sign: "HonorHuangYuPai", ItemCount: 1, HonorPrice: 15, Limit: 20, Seq: 2},
	{ShopID: 2, ItemID: 1740, Name: "境界点", Sign: "HonorJingJieDian", ItemCount: 1, HonorPrice: 60, Limit: 5, Seq: 3},
	{ShopID: 4, ItemID: 2395, Name: "内丹", Sign: "HonorNeiDan", ItemCount: 1, HonorPrice: 60, Limit: 5, Seq: 4},
	{ShopID: 5, ItemID: 2263, Name: "器魂", Sign: "HonorQiHun", ItemCount: 1, HonorPrice: 60, Limit: 5, Seq: 5},
	{ShopID: 6, ItemID: 3050, Name: "魔石碎片", Sign: "HonorMoShiSuiPian", ItemCount: 1, HonorPrice: 15, Limit: 20, Seq: 6},
	{ShopID: 8, ItemID: 2452, Name: "血脉精华", Sign: "HonorXueMaiJingHua", ItemCount: 1, HonorPrice: 45, Limit: 5, Seq: 7},
	{ShopID: 7, ItemID: 2343, Name: "橙装碎片", Sign: "HonorChengZhuangSuiPian", ItemCount: 1, HonorPrice: 150, Limit: 5, Seq: 8},
	{ShopID: 9, ItemID: 3726, Name: "金甲白龙", Sign: "HonorJinJiaBaiLong", ItemCount: 1, HonorPrice: 4000, Limit: 1, Seq: 9},
}

var stUnionHonorShopByItemID = func() map[int32]StUnionHonorShopGood {
	m := make(map[int32]StUnionHonorShopGood, len(StUnionHonorShopCatalog))
	for _, g := range StUnionHonorShopCatalog {
		m[g.ItemID] = g
	}
	return m
}()

// GetStUnionHonorShopGood 按 item_id 查找仙盟功勋商店条目。
func GetStUnionHonorShopGood(itemID int32) (StUnionHonorShopGood, bool) {
	g, ok := stUnionHonorShopByItemID[itemID]
	return g, ok
}

// StUnionHonorShopList 对应 224/1 get_bought_list 回包。
type StUnionHonorShopList struct {
	Honor       int32           // 当前可用仙盟功勋
	Available   map[int32]int32 // item_id -> 单份发放数量 (出现在此 map 才代表 can_buy=true)
	BoughtCount map[int32]int8  // item_id -> 已购买次数
}

// BuildGetStUnionHonorShopListPacket 构造 224/1 get_bought_list 请求。
func BuildGetStUnionHonorShopListPacket() *Packet {
	return NewPacket(ActionIDStUnionBesiegeHonorShopList, nil)
}

// ParseStUnionHonorShopList 解析 224/1 get_bought_list 回包。
func ParseStUnionHonorShopList(payload []byte) (*StUnionHonorShopList, error) {
	r := NewReader(payload)
	honor, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read honor balance: %w", err)
	}
	availLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read honor available list len: %w", err)
	}
	avail := make(map[int32]int32, availLen)
	for i := 0; i < int(availLen); i++ {
		itemID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("read honor available[%d].item_id: %w", i, err)
		}
		itemNum, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("read honor available[%d].item_number: %w", i, err)
		}
		avail[itemID] = itemNum
	}
	boughtLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read honor bought list len: %w", err)
	}
	bought := make(map[int32]int8, boughtLen)
	for i := 0; i < int(boughtLen); i++ {
		itemID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("read honor bought[%d].item_id: %w", i, err)
		}
		cnt, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("read honor bought[%d].count: %w", i, err)
		}
		bought[itemID] = cnt
	}
	return &StUnionHonorShopList{
		Honor:       honor,
		Available:   avail,
		BoughtCount: bought,
	}, nil
}

// BuildBuyStUnionHonorShopItemPacket 构造 224/0 buy 请求 [int8 shop_id, int8 count]。
func BuildBuyStUnionHonorShopItemPacket(shopID, count int8) *Packet {
	w := NewWriter()
	w.WriteInt8(shopID)
	w.WriteInt8(count)
	return NewPacket(ActionIDStUnionBesiegeHonorShopBuy, w.Bytes())
}

// ParseBuyStUnionHonorShopResult 解析 224/0 buy 回包 [uint8 result, int32 item_number]。
func ParseBuyStUnionHonorShopResult(payload []byte) (result uint8, itemNumber int32, err error) {
	r := NewReader(payload)
	result, err = r.ReadUint8()
	if err != nil {
		return 0, 0, fmt.Errorf("read honor buy result: %w", err)
	}
	if r.Remaining() >= 4 {
		itemNumber, _ = r.ReadInt32()
	}
	return result, itemNumber, nil
}

// HonorShopResultText 返回仙盟功勋商店错误码可读文案。
func HonorShopResultText(code uint8) string {
	switch code {
	case HonorShopResultSuccess:
		return "购买成功"
	case HonorShopResultNoEnoughHonor:
		return "功勋不足"
	case HonorShopResultFunctionNoOpen:
		return "功能未开启"
	case HonorShopResultAlreadyBought:
		return "购买次数已达上限"
	default:
		return fmt.Sprintf("未知错误(%d)", code)
	}
}

// ---------------------------------------------------------------------------
// 仙盟群盟会商店 (Mod_StUnionSixvsixShop_Base, Module 258, 圣域协议)
// ---------------------------------------------------------------------------

// StUnionSixvsixShopGood 描述仙盟群盟会积分商店（Mod 258）的静态条目（纯群盟会积分定价，0 元宝）。
type StUnionSixvsixShopGood struct {
	ShopID     int8   // 商店条目 ID (258/0 回包键与 258/1 请求入参)
	ItemID     int32  // 道具 ID (与 shop.items 匹配)
	Name       string // 中文名称
	Sign       string // 英文标识
	ItemCount  int32  // 单份道具数量
	ScorePrice int32  // 单份所需群盟会积分
	LimitType  int32  // 限购周期类型 (1=常规限购)
	LimitCount int32  // 限购次数
	Seq        int32  // 面板排序号
	NeedFuncID int32  // 物品对应前置功能 ID (0 表示无前置)
}

// StUnionSixvsixShopCatalog 官方 Main.swf :: StUnionSixvsixShopType.ShopTypeArr 全部 9 项有效商品（按 seq 排序，排除占位符 shop_id=9 item_id=0，严格 0 元宝）。
var StUnionSixvsixShopCatalog = []StUnionSixvsixShopGood{
	{ShopID: 10, ItemID: 1747, Name: "铜钱", Sign: "SixvsixCoin", ItemCount: 1, ScorePrice: 50, LimitType: 1, LimitCount: 10, Seq: 1, NeedFuncID: 0},
	{ShopID: 1, ItemID: 2403, Name: "道缘", Sign: "SixvsixDaoYuan", ItemCount: 1, ScorePrice: 5, LimitType: 1, LimitCount: 200, Seq: 2, NeedFuncID: 0},
	{ShopID: 2, ItemID: 347, Name: "黄玉牌", Sign: "SixvsixHuangYuPai", ItemCount: 1, ScorePrice: 30, LimitType: 1, LimitCount: 20, Seq: 3, NeedFuncID: 0},
	{ShopID: 3, ItemID: 1740, Name: "境界点", Sign: "SixvsixJingJieDian", ItemCount: 1, ScorePrice: 80, LimitType: 1, LimitCount: 5, Seq: 4, NeedFuncID: 0},
	{ShopID: 4, ItemID: 2395, Name: "内丹", Sign: "SixvsixNeiDan", ItemCount: 1, ScorePrice: 80, LimitType: 1, LimitCount: 5, Seq: 5, NeedFuncID: 104},
	{ShopID: 5, ItemID: 2263, Name: "器魂", Sign: "SixvsixQiHun", ItemCount: 1, ScorePrice: 80, LimitType: 1, LimitCount: 5, Seq: 6, NeedFuncID: 101},
	{ShopID: 6, ItemID: 3050, Name: "魔石碎片", Sign: "SixvsixMoShiSuiPian", ItemCount: 1, ScorePrice: 30, LimitType: 1, LimitCount: 20, Seq: 7, NeedFuncID: 130},
	{ShopID: 7, ItemID: 1845, Name: "混沌灵液", Sign: "SixvsixHunDunLingYe", ItemCount: 1, ScorePrice: 30, LimitType: 1, LimitCount: 20, Seq: 8, NeedFuncID: 96},
	{ShopID: 8, ItemID: 2343, Name: "橙装碎片", Sign: "SixvsixChengZhuangSuiPian", ItemCount: 1, ScorePrice: 200, LimitType: 1, LimitCount: 5, Seq: 9, NeedFuncID: 109},
}

var stUnionSixvsixShopByItemID = func() map[int32]StUnionSixvsixShopGood {
	m := make(map[int32]StUnionSixvsixShopGood, len(StUnionSixvsixShopCatalog))
	for _, g := range StUnionSixvsixShopCatalog {
		m[g.ItemID] = g
	}
	return m
}()

// GetStUnionSixvsixShopGood 按 item_id 查找群盟会积分商店条目。
func GetStUnionSixvsixShopGood(itemID int32) (StUnionSixvsixShopGood, bool) {
	g, ok := stUnionSixvsixShopByItemID[itemID]
	return g, ok
}

// StUnionSixvsixShopEntry 对应 258/0 回包中的单条兑换进度。
type StUnionSixvsixShopEntry struct {
	ShopID         int8
	ItemCount      int32
	ExchangedCount int16
}

// StUnionSixvsixShopList 对应 258/0 get_exchange_list 回包。
type StUnionSixvsixShopList struct {
	Entries map[int8]StUnionSixvsixShopEntry // shop_id -> 条目状态
	Score   int32                            // 当前可用群盟会积分
}

// BuildGetStUnionSixvsixShopListPacket 构造 258/0 get_exchange_list 请求。
func BuildGetStUnionSixvsixShopListPacket() *Packet {
	return NewPacket(ActionIDStUnionSixvsixShopList, nil)
}

// ParseStUnionSixvsixShopList 解析 258/0 get_exchange_list 回包。
func ParseStUnionSixvsixShopList(payload []byte) (*StUnionSixvsixShopList, error) {
	r := NewReader(payload)
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read sixvsix shop list len: %w", err)
	}
	entries := make(map[int8]StUnionSixvsixShopEntry, cnt)
	for i := 0; i < int(cnt); i++ {
		shopID, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("read sixvsix[%d].shop_id: %w", i, err)
		}
		itemCount, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("read sixvsix[%d].count: %w", i, err)
		}
		exchanged, err := r.ReadInt16()
		if err != nil {
			return nil, fmt.Errorf("read sixvsix[%d].exchanged_count: %w", i, err)
		}
		entries[shopID] = StUnionSixvsixShopEntry{
			ShopID:         shopID,
			ItemCount:      itemCount,
			ExchangedCount: exchanged,
		}
	}
	score, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read sixvsix score: %w", err)
	}
	return &StUnionSixvsixShopList{
		Entries: entries,
		Score:   score,
	}, nil
}

// BuildExchangeStUnionSixvsixShopItemPacket 构造 258/1 exchange 请求 [int8 shop_id, int16 count]。
func BuildExchangeStUnionSixvsixShopItemPacket(shopID int8, count int16) *Packet {
	w := NewWriter()
	w.WriteInt8(shopID)
	w.WriteInt16(count)
	return NewPacket(ActionIDStUnionSixvsixShopExchange, w.Bytes())
}

// ParseExchangeStUnionSixvsixShopResult 解析 258/1 exchange 回包 [uint8 result]。
func ParseExchangeStUnionSixvsixShopResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("read sixvsix exchange result: %w", err)
	}
	return code, nil
}

// SixvsixShopResultText 返回群盟会积分商店错误码可读文案。
func SixvsixShopResultText(code uint8) string {
	switch code {
	case SixvsixShopResultSuccess:
		return "兑换成功"
	case SixvsixShopResultFunctionNoOpen:
		return "功能未开放"
	case SixvsixShopResultExchangeCountLimit:
		return "兑换数量限制"
	case SixvsixShopResultNoEnoughScore:
		return "群盟会积分不足"
	case SixvsixShopResultItemFunctionNoOpen:
		return "物品对应功能未开放"
	default:
		return fmt.Sprintf("未知错误(%d)", code)
	}
}
