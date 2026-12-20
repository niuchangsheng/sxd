package protocol

import "fmt"

// 限购商城（玉牌限购兑换 · 商城-精品杂货 YuPaiQuota）协议定义 (Mod_Item_Base, Module 2)。
//
// 依据 2026 官方 Main.swf (Mod_Item_Base / ItemData / YuPaiShopView) 与 templet.swf (ItemTypeData):
//   - 2/123 (0x0002007B) get_yupai_info:            request=[]                        response=[[Int item_id, Int num]]
//   - 2/124 (0x0002007C) get_yupai_npc_item_list:   request=[]                        response=[[Int],[Int],[Int],[Int item_id, Short bought_times]]
//   - 2/125 (0x0002007D) player_buy_yupai_npc_item: request=[Int item_id, Short grid_id, Short count]  response=[UByte result, ...updatedGrids]
//
// 协议直接走主服连接 (Module 2)，无需圣域会话，低等级角色亦可访问。
const (
	ActionIDItemGetYuPaiInfo    uint32 = 0x0002007B // Mod 2, Act 123
	ActionIDItemGetYuPaiNPCList uint32 = 0x0002007C // Mod 2, Act 124
	ActionIDItemBuyYuPaiNPC     uint32 = 0x0002007D // Mod 2, Act 125
)

// Mod_Item_Base 玉牌限购购买结果码 (对齐 Main.swf Mod_Item_Base 常量)。
const (
	YuPaiShopResultActionSuccess     uint8 = 20  // ACTION_SUCCESS
	YuPaiShopResultPackFull          uint8 = 23  // PACK_FULL
	YuPaiShopResultInsufficientIngot uint8 = 24  // INSUFFICIENT_INGOT
	YuPaiShopResultNotEnoughGrid     uint8 = 42  // NOT_ENOUGH_GRID
	YuPaiShopResultItemNoExist       uint8 = 150 // NPC_ITEM_NO_EXIST
	YuPaiShopResultSuccess           uint8 = 162 // SUCCESS
	YuPaiShopResultInsufficientYuPai uint8 = 184 // INSUFFICIENT_YUPAI
	YuPaiShopResultNoEnoughGrid      uint8 = 185 // NOENOUGH_GRID
	YuPaiShopResultBuyLimit          uint8 = 186 // BUY_NUMBER_LIMIT
	YuPaiShopResultGridMaxLimit      uint8 = 221 // GRID_MAX_LIMIT
	YuPaiShopResultMaxBuyCount       uint8 = 226 // MAX_BUY_COUNT_LIMIT
)

// YuPaiQuotaGood 表示限购商城（玉牌限购）中的静态商品定义 (来源 templet.swf ItemTypeData.Items)。
// 全部 13 项均严格使用黄玉牌 (item_id=347) 结算，ingot=0、coin=0。
type YuPaiQuotaGood struct {
	ItemID          int32
	Name            string
	Sign            string
	YellowJadePrice int32 // 单次购买消耗黄玉牌数量 (col[26])
	WeekLimit       int32 // 每周限购次数 (col[27])
}

// YuPaiQuotaCatalog 限购商城·玉牌限购全量 13 项黄玉牌商品静态目录 (按 item_id 升序)。
var YuPaiQuotaCatalog = []YuPaiQuotaGood{
	{ItemID: 1740, Name: "境界点", Sign: "jing_jie_dian", YellowJadePrice: 6, WeekLimit: 100},
	{ItemID: 1743, Name: "仙令", Sign: "xian_ling", YellowJadePrice: 1, WeekLimit: 400},
	{ItemID: 1845, Name: "混沌灵液", Sign: "hun_dun_ling_ye", YellowJadePrice: 2, WeekLimit: 400},
	{ItemID: 2263, Name: "器魂", Sign: "qi_hun", YellowJadePrice: 7, WeekLimit: 50},
	{ItemID: 2395, Name: "内丹", Sign: "nei_dan_zi_yuan", YellowJadePrice: 7, WeekLimit: 50},
	{ItemID: 2427, Name: "初级五行之灵", Sign: "chu_ji_wu_xing_zhi_ling", YellowJadePrice: 7, WeekLimit: 50},
	{ItemID: 2452, Name: "血脉精华", Sign: "xue_mai_jing_hua", YellowJadePrice: 5, WeekLimit: 100},
	{ItemID: 2471, Name: "高级灵石", Sign: "gao_ji_ling_shi", YellowJadePrice: 4, WeekLimit: 50},
	{ItemID: 2726, Name: "高级残卷宝箱", Sign: "gao_ji_can_juan_bao_xiang", YellowJadePrice: 15, WeekLimit: 15},
	{ItemID: 3050, Name: "魔石碎片", Sign: "MoShiSuiPian", YellowJadePrice: 1, WeekLimit: 400},
	{ItemID: 3706, Name: "星魂", Sign: "xing_hun", YellowJadePrice: 2, WeekLimit: 400},
	{ItemID: 4519, Name: "驯养令", Sign: "xun_yang_ling", YellowJadePrice: 2, WeekLimit: 400},
	{ItemID: 5733, Name: "顶级残卷宝箱", Sign: "ding_ji_can_juan_bao_xiang", YellowJadePrice: 50, WeekLimit: 10},
}

var yuPaiQuotaByItemID = func() map[int32]YuPaiQuotaGood {
	m := make(map[int32]YuPaiQuotaGood, len(YuPaiQuotaCatalog))
	for _, g := range YuPaiQuotaCatalog {
		m[g.ItemID] = g
	}
	return m
}()

// GetYuPaiQuotaGood 按道具 ID 查询限购商城黄玉牌静态商品定义。
func GetYuPaiQuotaGood(itemID int32) (YuPaiQuotaGood, bool) {
	g, ok := yuPaiQuotaByItemID[itemID]
	return g, ok
}

// YuPaiQuotaItem 表示 2/124 (get_yupai_npc_item_list) 第 4 组 (gridsQuota) 返回的实时限购条目。
type YuPaiQuotaItem struct {
	ItemID      int32
	BoughtTimes int16 // 本周已购买次数 (todayCardBuyTimes)
}

// BuildGetYuPaiShopListPacket 构造查询玉牌商人/限购商城商品列表封包 (2/124)。
func BuildGetYuPaiShopListPacket() *Packet {
	return NewPacket(ActionIDItemGetYuPaiNPCList, nil)
}

// ParseYuPaiShopList 解析 2/124 回包，返回第 4 组玉牌限购列表 (gridsQuota)。
//
// 回包结构: [ [Int] (equip), [Int] (reel), [Int] (other), [Int item_id, Short bought_times] (quota) ]。
func ParseYuPaiShopList(payload []byte) ([]YuPaiQuotaItem, error) {
	r := NewReader(payload)

	// 跳过前 3 组静态列表 (gridsEquip / gridsReel / gridsOther)，每组为 [uint16 count][count × int32]
	for group := 0; group < 3; group++ {
		n, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("yupai shop list: read group %d len: %w", group, err)
		}
		for i := 0; i < int(n); i++ {
			if _, err := r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("yupai shop list: read group %d item %d: %w", group, i, err)
			}
		}
	}

	// 第 4 组: gridsQuota -> [uint16 count][count × (int32 item_id, int16 bought_times)]
	qn, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("yupai shop list: read quota len: %w", err)
	}
	items := make([]YuPaiQuotaItem, 0, qn)
	for i := 0; i < int(qn); i++ {
		itemID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("yupai shop list: read quota[%d].item_id: %w", i, err)
		}
		bought, err := r.ReadInt16()
		if err != nil {
			return nil, fmt.Errorf("yupai shop list: read quota[%d].bought_times: %w", i, err)
		}
		items = append(items, YuPaiQuotaItem{
			ItemID:      itemID,
			BoughtTimes: bought,
		})
	}
	return items, nil
}

// BuildBuyYuPaiShopItemPacket 构造玉牌限购购买封包 (2/125)。
// gridID 传 0 表示由服务端自动分配背包空格；count 为购买数量 (>=1)。
func BuildBuyYuPaiShopItemPacket(itemID int32, gridID int16, count int16) *Packet {
	w := NewWriter()
	w.WriteInt32(itemID)
	w.WriteInt16(gridID)
	w.WriteInt16(count)
	return NewPacket(ActionIDItemBuyYuPaiNPC, w.Bytes())
}

// ParseBuyYuPaiShopResult 解析 2/125 购买回包的首字节结果码。
func ParseBuyYuPaiShopResult(payload []byte) (uint8, error) {
	if len(payload) < 1 {
		return 0, fmt.Errorf("yupai shop buy: empty payload")
	}
	return payload[0], nil
}

// YuPaiShopResultText 返回玉牌限购购买结果码的可读中文说明。
func YuPaiShopResultText(code uint8) string {
	switch code {
	case YuPaiShopResultSuccess, YuPaiShopResultActionSuccess:
		return "成功"
	case YuPaiShopResultInsufficientYuPai:
		return "黄玉牌不足"
	case YuPaiShopResultBuyLimit, YuPaiShopResultMaxBuyCount:
		return "本周限购次数已用完"
	case YuPaiShopResultPackFull, YuPaiShopResultNotEnoughGrid, YuPaiShopResultNoEnoughGrid, YuPaiShopResultGridMaxLimit:
		return "背包已满"
	case YuPaiShopResultInsufficientIngot:
		return "元宝不足(触发红线保护)"
	case YuPaiShopResultItemNoExist:
		return "商品不存在"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}
