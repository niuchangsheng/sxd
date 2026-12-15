// Package protocol 提供道缘商店/精品杂货 VIP 商店协议 (Mod_StDaoyuanShop_Base, Module 132)。
//
//	daoyuan_vip_shop_item_list 132/3 request=[UByte vip_level]
//	  response=[[Byte index, Int item_id, Short remain_count, Short discount]]
//	buy_daoyuan_shop_item 132/1 request=[Byte index, Short count]
//	  response=[UByte result, Short]
package protocol

import "fmt"

const (
	// ActionIDDaoyuanVipShopList 查询 VIP 商店列表 (132/3 -> 0x00840003)
	ActionIDDaoyuanVipShopList uint32 = 0x00840003
	// ActionIDDaoyuanShopBuy 购买道缘商店商品 (132/1 -> 0x00840001)
	ActionIDDaoyuanShopBuy uint32 = 0x00840001
)

// VIP 商店页签参数。官方客户端直接把结果码常量 VIP_TWO/VIP_FIVE/VIP_EIGHT
// 作为 132/3 的网参，因此线上必须传 9/10/11，而不是 2/5/8。
const (
	DaoyuanVipShopTabTwo   uint8 = 9
	DaoyuanVipShopTabFive  uint8 = 10
	DaoyuanVipShopTabEight uint8 = 11
)

// 道缘商店结果码 (Mod_StDaoyuanShop_Base consts)。
const (
	DaoyuanShopResultSuccess         uint8 = 0
	DaoyuanShopResultItemNotExist    uint8 = 1
	DaoyuanShopResultNoDaoYuan       uint8 = 2
	DaoyuanShopResultNoIngot         uint8 = 3
	DaoyuanShopResultSpeakerLimit    uint8 = 4
	DaoyuanShopResultSystemError     uint8 = 5
	DaoyuanShopResultLinkFatePackFul uint8 = 6
	DaoyuanShopResultFunctionNotOpen uint8 = 7
	DaoyuanShopResultPackFull        uint8 = 8
	DaoyuanShopResultVipTwo          uint8 = 9
	DaoyuanShopResultVipFive         uint8 = 10
	DaoyuanShopResultVipEight        uint8 = 11
)

// DaoyuanShopItem 表示 VIP 商店 (132/3) 中的一个商品条目。
//
// 线上回包对照 data/gamedata.db :: daoyuanshop.item_num 证实：
//   - Index: 对应 daoyuanshop.id (商品主键索引，用于 132/1 购买请求)
//   - ItemID: 对应 daoyuanshop.item_id (道具 ID)
//   - RemainCount: 本周剩余可购买次数 (买 1 次减 1，归零表示本周已售罄)
//   - Discount: 折扣百分比 (100 表示原价)
//
// 实际价格与货币类型 (道缘/铜钱/元宝) 不在 132/3 中下发，必须结合
// data/gamedata.db :: daoyuanshop 按 Index 查询判定，严禁仅凭网络字段猜元宝档。
type DaoyuanShopItem struct {
	Index       int8
	ItemID      int32
	RemainCount int16
	Discount    int16
}

// BuildDaoyuanVipShopListPacket 构造 VIP 商店列表查询封包。
//
// 官方 request=[UByte vip_level]，服务端只接受这 1 字节。实测载荷末尾多带
// 4 字节 PrevAct 会被静默丢弃 (圣域会话同样)，因此 HasPrevAct 必须为 false。
func BuildDaoyuanVipShopListPacket(vipLevel uint8) *Packet {
	w := NewWriter()
	w.WriteUint8(vipLevel)
	return NewPacket(ActionIDDaoyuanVipShopList, w.Bytes())
}

// BuildDaoyuanShopBuyPacket 构造购买封包。
func BuildDaoyuanShopBuyPacket(index int8, count int16) *Packet {
	w := NewWriter()
	w.WriteInt8(index)
	w.WriteInt16(count)
	return NewPacket(ActionIDDaoyuanShopBuy, w.Bytes())
}

// ParseDaoyuanVipShopList 解析 VIP 商店列表。
func ParseDaoyuanVipShopList(payload []byte) ([]DaoyuanShopItem, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	count, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("道缘商店条目数量读取失败: %w", err)
	}
	items := make([]DaoyuanShopItem, 0, count)
	for i := 0; i < int(count); i++ {
		var it DaoyuanShopItem
		if it.Index, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("道缘商店条目[%d].index 读取失败: %w", i, err)
		}
		if it.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("道缘商店条目[%d].item_id 读取失败: %w", i, err)
		}
		if it.RemainCount, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("道缘商店条目[%d].remain_count 读取失败: %w", i, err)
		}
		if it.Discount, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("道缘商店条目[%d].discount 读取失败: %w", i, err)
		}
		items = append(items, it)
	}
	return items, nil
}

// ParseDaoyuanShopBuyResult 解析购买结果。
func ParseDaoyuanShopBuyResult(payload []byte) (uint8, error) {
	if len(payload) == 0 {
		return 0, fmt.Errorf("道缘商店购买结果码为空")
	}
	return payload[0], nil
}

// DaoyuanShopResultText 返回结果码文本。
func DaoyuanShopResultText(code uint8) string {
	switch code {
	case DaoyuanShopResultSuccess:
		return "成功"
	case DaoyuanShopResultItemNotExist:
		return "商品不存在"
	case DaoyuanShopResultNoDaoYuan:
		return "道缘不足"
	case DaoyuanShopResultNoIngot:
		return "元宝不足"
	case DaoyuanShopResultSpeakerLimit:
		return "喇叭次数上限"
	case DaoyuanShopResultSystemError:
		return "系统错误"
	case DaoyuanShopResultLinkFatePackFul:
		return "缘魂背包已满"
	case DaoyuanShopResultFunctionNotOpen:
		return "功能未开放"
	case DaoyuanShopResultPackFull:
		return "背包已满"
	case DaoyuanShopResultVipTwo:
		return "VIP2 不足"
	case DaoyuanShopResultVipFive:
		return "VIP5 不足"
	case DaoyuanShopResultVipEight:
		return "VIP8 不足"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}
