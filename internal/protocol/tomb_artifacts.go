// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「诸法器冢（寻器 / 招灵）与器冢商店」协议 (Mod_TombArtifacts_Base, Module 801 / 0x0321)。
// 依据官方 Main.swf (com.protocols.Mod_TombArtifacts_Base / com.datas.TombArtifactsData /
// com.assist.server.TombArtifactsForm / com.assist.server.TombArtifactsType) 反汇编：
//   - get_state                    Act 0  -> 0x03210000  查询诸法器冢开放状态
//   - main_panel_info              Act 1  -> 0x03210001  [Int type_id(1=寻器/2=招灵)] 查询面板（含每日免费次数 free_times）
//   - draw                         Act 2  -> 0x03210002  [Int type_id, UByte draw_type(0=单抽)] 免费单抽寻器或招灵
//   - gain_luck_draw_award         Act 5  -> 0x03210005  [Int type_id] 领取特权保底奖励
//   - tomb_artifacts_shop_info     Act 13 -> 0x0321000D  查询器冢商店（货币：器冢残香）与各商品剩余可购次数
//   - buy_tomb_artifacts_shop_item Act 14 -> 0x0321000E  [Int shop_id, Int buy_times] 消耗器冢残香兑换器冢商店商品
// 严守 0 元宝红线：本包不提供也不调用 buy_res (801/4)、buy_wish_shop_item (801/9) 等任何元宝购买动作。
package protocol

import "fmt"

const (
	// ModuleTombArtifacts 诸法器冢模块编号 (0x0321)
	ModuleTombArtifacts uint16 = 801

	// ActionIDTombArtifactsGetState 查询诸法器冢开放状态 (801/0)
	ActionIDTombArtifactsGetState uint32 = 0x03210000
	// ActionIDTombArtifactsMainPanel 查询寻器/招灵主面板 (801/1)
	ActionIDTombArtifactsMainPanel uint32 = 0x03210001
	// ActionIDTombArtifactsDraw 执行寻器/招灵抽奖 (801/2)
	ActionIDTombArtifactsDraw uint32 = 0x03210002
	// ActionIDTombArtifactsGainLuckDrawAward 领取寻器/招灵特权保底奖励 (801/5)
	ActionIDTombArtifactsGainLuckDrawAward uint32 = 0x03210005
	// ActionIDTombArtifactsShopInfo 查询器冢商店信息 (801/13)
	ActionIDTombArtifactsShopInfo uint32 = 0x0321000D
	// ActionIDTombArtifactsBuyShopItem 购买器冢商店商品 (801/14)
	ActionIDTombArtifactsBuyShopItem uint32 = 0x0321000E
)

// TombArtifactsForm 寻器 / 招灵卡池类型常量。
const (
	TombArtifactsTypeXunQi    int32 = 1 // 寻器（法器池）
	TombArtifactsTypeZhaoLing int32 = 2 // 招灵（器灵池）

	TombArtifactsDrawOne uint8 = 0 // 单抽（每日免费次数仅支持单抽）
	TombArtifactsDrawTen uint8 = 1 // 十连抽（消耗资源，本机器人绝不自动调用）
)

// Mod_TombArtifacts_Base 官方结果码常量。
const (
	TombArtifactsResultSuccess               uint8 = 2
	TombArtifactsResultFailed                uint8 = 3
	TombArtifactsResultFunctionNoOpen        uint8 = 4
	TombArtifactsResultNotEnoughResource     uint8 = 5
	TombArtifactsResultCountLimit            uint8 = 6
	TombArtifactsResultItemPackFull          uint8 = 7
	TombArtifactsResultNotEnoughIngot        uint8 = 8
	TombArtifactsResultTimesLimit            uint8 = 9
	TombArtifactsResultNotEnoughLuckDrawTime uint8 = 10
	TombArtifactsResultHasGain               uint8 = 11
	TombArtifactsResultNotEnoughDrawTimes    uint8 = 12
	TombArtifactsResultLimitTimes            uint8 = 13
	TombArtifactsResultNotEnoughChargeIngot  uint8 = 14
	TombArtifactsResultChangeNumLimit        uint8 = 15
	TombArtifactsResultHasFull               uint8 = 16
	TombArtifactsResultNotSelectWishItem     uint8 = 17
)

// TombArtifactsResultDesc 返回诸法器冢结果码的可读中文说明。
func TombArtifactsResultDesc(code uint8) string {
	switch code {
	case TombArtifactsResultSuccess:
		return "成功"
	case TombArtifactsResultFailed:
		return "操作失败"
	case TombArtifactsResultFunctionNoOpen:
		return "功能未开启"
	case TombArtifactsResultNotEnoughResource:
		return "资源不足"
	case TombArtifactsResultCountLimit:
		return "超过数量上限"
	case TombArtifactsResultItemPackFull:
		return "背包已满"
	case TombArtifactsResultNotEnoughIngot:
		return "元宝不足"
	case TombArtifactsResultTimesLimit:
		return "次数已达上限"
	case TombArtifactsResultNotEnoughLuckDrawTime:
		return "保底次数不足"
	case TombArtifactsResultHasGain:
		return "奖励已领取"
	case TombArtifactsResultLimitTimes:
		return "限购次数已满"
	default:
		return fmt.Sprintf("未知错误(%d)", code)
	}
}

// TombArtifactsTypeName 返回寻器/招灵卡池中文名称。
func TombArtifactsTypeName(typeID int32) string {
	switch typeID {
	case TombArtifactsTypeXunQi:
		return "寻器"
	case TombArtifactsTypeZhaoLing:
		return "招灵"
	default:
		return fmt.Sprintf("卡池#%d", typeID)
	}
}

// TombArtifactsShopLimitType 器冢商店限购周期。
const (
	TombArtifactsShopLimitWeekly  int32 = 1 // 周限购
	TombArtifactsShopLimitMonthly int32 = 2 // 月限购
)

// TombArtifactsShopGood 描述器冢商店的静态商品目录项（来自 Main.swf TombArtifactsType.ArrShop）。
type TombArtifactsShopGood struct {
	ShopID    int32  // 商店槽位 ID (1..20)，用于 801/14 buy_tomb_artifacts_shop_item
	ItemID    int32  // 兑换道具 ID
	ItemName  string // 道具中文名
	ItemNum   int32  // 单次兑换获得数量
	LimitType int32  // 1=周限购, 2=月限购
	BuyLimit  int32  // 周期限购次数
	NeedRes   int32  // 单次消耗「器冢残香」数量（0 元宝）
}

// TombArtifactsShopCatalog 器冢商店全部 20 项商品静态目录（0 元宝，消耗器冢残香）。
var TombArtifactsShopCatalog = []TombArtifactsShopGood{
	{ShopID: 1, ItemID: 10018, ItemName: "寻缘诀", ItemNum: 1, LimitType: TombArtifactsShopLimitWeekly, BuyLimit: 50, NeedRes: 3},
	{ShopID: 2, ItemID: 10006, ItemName: "蕴法玉珏", ItemNum: 1, LimitType: TombArtifactsShopLimitWeekly, BuyLimit: 999, NeedRes: 1},
	{ShopID: 3, ItemID: 10008, ItemName: "灵精舍利", ItemNum: 1, LimitType: TombArtifactsShopLimitWeekly, BuyLimit: 999, NeedRes: 1},
	{ShopID: 4, ItemID: 10381, ItemName: "契缘符", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 3, NeedRes: 50},
	{ShopID: 5, ItemID: 10481, ItemName: "日宫·司辰衡碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 6, ItemID: 10482, ItemName: "日宫·瑞执灵碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 7, ItemID: 10402, ItemName: "无相·称心铁碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 8, ItemID: 10403, ItemName: "无相·千变尊碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 9, ItemID: 10337, ItemName: "赤霄·焚心舞碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 10, ItemID: 10338, ItemName: "赤霄·焚心尊碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 11, ItemID: 10139, ItemName: "神威·驭神尊碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 12, ItemID: 10137, ItemName: "神威·驭神卷碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 13, ItemID: 10079, ItemName: "龙腾·风雷尊碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 14, ItemID: 10080, ItemName: "龙腾·风雷引碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 15, ItemID: 9992, ItemName: "红莲·惊鸿灵碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 16, ItemID: 9978, ItemName: "红莲·惊鸿带碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 17, ItemID: 9991, ItemName: "鎏金·赤心灵碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 18, ItemID: 9977, ItemName: "鎏金·赤心佩碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 19, ItemID: 9948, ItemName: "灼华·铩羽尊碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
	{ShopID: 20, ItemID: 9946, ItemName: "灼华·铩羽刀碎片", ItemNum: 10, LimitType: TombArtifactsShopLimitMonthly, BuyLimit: 10, NeedRes: 20},
}

var tombArtifactsShopByItemID = func() map[int32]TombArtifactsShopGood {
	m := make(map[int32]TombArtifactsShopGood, len(TombArtifactsShopCatalog))
	for _, g := range TombArtifactsShopCatalog {
		m[g.ItemID] = g
	}
	return m
}()

var tombArtifactsShopByShopID = func() map[int32]TombArtifactsShopGood {
	m := make(map[int32]TombArtifactsShopGood, len(TombArtifactsShopCatalog))
	for _, g := range TombArtifactsShopCatalog {
		m[g.ShopID] = g
	}
	return m
}()

// GetTombArtifactsShopGoodByItemID 按道具 ID 查询器冢商店静态商品。
func GetTombArtifactsShopGoodByItemID(itemID int32) (TombArtifactsShopGood, bool) {
	g, ok := tombArtifactsShopByItemID[itemID]
	return g, ok
}

// GetTombArtifactsShopGoodByShopID 按商店槽位 ID 查询器冢商店静态商品。
func GetTombArtifactsShopGoodByShopID(shopID int32) (TombArtifactsShopGood, bool) {
	g, ok := tombArtifactsShopByShopID[shopID]
	return g, ok
}

// TombArtifactsProtection 保底计数条目。
type TombArtifactsProtection struct {
	QualityType    int32
	ResType        int32
	LeftProtection int32
}

// TombArtifactsMainPanel 表示 801/1 main_panel_info 响应。
type TombArtifactsMainPanel struct {
	ResNum              int32
	FreeTimes           int8
	Protections         []TombArtifactsProtection
	BuyTimes            int32
	DrawTimes           int32
	TypeID              int32
	IsActivatedLuckDraw int32
	LuckDrawTimes       int32
}

// TombArtifactsDrawAward 表示 801/2 draw / 801/5 gain_luck_draw_award 的单条奖励。
type TombArtifactsDrawAward struct {
	AwardID int32
	IsFull  bool
	IsNew   bool
}

// TombArtifactsDrawResult 表示 801/2 draw 或 801/5 gain_luck_draw_award 响应。
type TombArtifactsDrawResult struct {
	Result uint8
	Awards []TombArtifactsDrawAward
}

// TombArtifactsShopSlot 表示 801/13 返回的单个商店槽位剩余可购次数。
type TombArtifactsShopSlot struct {
	ShopID       int32
	LeftBuyTimes int32
}

// TombArtifactsShopInfo 表示 801/13 tomb_artifacts_shop_info 响应。
type TombArtifactsShopInfo struct {
	Result       uint8
	CanXiangNum  int32 // 器冢残香数量
	Slots        []TombArtifactsShopSlot
	LeftByShopID map[int32]int32
}

// BuildTombArtifactsGetStatePacket 构造查询诸法器冢开放状态封包 (801/0)。
func BuildTombArtifactsGetStatePacket() *Packet {
	return NewPacket(ActionIDTombArtifactsGetState, nil)
}

// ParseTombArtifactsGetState 解析 801/0 响应。
func ParseTombArtifactsGetState(payload []byte) (int8, error) {
	r := NewReader(payload)
	st, err := r.ReadInt8()
	if err != nil {
		return 0, fmt.Errorf("%w: read tomb_artifacts state: %v", ErrInvalidPayload, err)
	}
	return st, nil
}

// BuildTombArtifactsMainPanelPacket 构造查询诸法器冢主面板封包 (801/1)。
func BuildTombArtifactsMainPanelPacket(typeID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(typeID)
	return NewPacket(ActionIDTombArtifactsMainPanel, w.Bytes())
}

// ParseTombArtifactsMainPanel 解析 801/1 main_panel_info 响应。
func ParseTombArtifactsMainPanel(payload []byte) (*TombArtifactsMainPanel, error) {
	r := NewReader(payload)
	out := &TombArtifactsMainPanel{}
	var err error
	if out.ResNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read res_num: %v", ErrInvalidPayload, err)
	}
	if out.FreeTimes, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read free_times: %v", ErrInvalidPayload, err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read protections len: %v", ErrInvalidPayload, err)
	}
	out.Protections = make([]TombArtifactsProtection, 0, n)
	for i := 0; i < int(n); i++ {
		var p TombArtifactsProtection
		if p.QualityType, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read protection[%d].quality_type: %v", ErrInvalidPayload, i, err)
		}
		if p.ResType, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read protection[%d].res_type: %v", ErrInvalidPayload, i, err)
		}
		if p.LeftProtection, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read protection[%d].left_protection: %v", ErrInvalidPayload, i, err)
		}
		out.Protections = append(out.Protections, p)
	}
	if out.BuyTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read buy_times: %v", ErrInvalidPayload, err)
	}
	if out.DrawTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read draw_times: %v", ErrInvalidPayload, err)
	}
	if out.TypeID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read type_id: %v", ErrInvalidPayload, err)
	}
	if out.IsActivatedLuckDraw, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read is_activated_luck_draw: %v", ErrInvalidPayload, err)
	}
	if out.LuckDrawTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read luck_draw_times: %v", ErrInvalidPayload, err)
	}
	return out, nil
}

// BuildTombArtifactsDrawPacket 构造寻器/招灵抽奖封包 (801/2)。
// 调用方必须先确认 free_times > 0 且仅传入 TombArtifactsDrawOne(0)。
func BuildTombArtifactsDrawPacket(typeID int32, drawType uint8) *Packet {
	w := NewWriter()
	w.WriteInt32(typeID)
	w.WriteUint8(drawType)
	return NewPacket(ActionIDTombArtifactsDraw, w.Bytes())
}

// BuildTombArtifactsGainLuckDrawAwardPacket 构造领取特权保底奖励封包 (801/5)。
func BuildTombArtifactsGainLuckDrawAwardPacket(typeID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(typeID)
	return NewPacket(ActionIDTombArtifactsGainLuckDrawAward, w.Bytes())
}

// ParseTombArtifactsDrawResult 解析 801/2 或 801/5 响应。
func ParseTombArtifactsDrawResult(payload []byte) (*TombArtifactsDrawResult, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read draw result: %v", ErrInvalidPayload, err)
	}
	res := &TombArtifactsDrawResult{Result: code}
	if r.Remaining() == 0 {
		return res, nil
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read draw awards len: %v", ErrInvalidPayload, err)
	}
	res.Awards = make([]TombArtifactsDrawAward, 0, n)
	for i := 0; i < int(n); i++ {
		var aw TombArtifactsDrawAward
		if aw.AwardID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read draw award[%d].id: %v", ErrInvalidPayload, i, err)
		}
		isFull, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read draw award[%d].is_full: %v", ErrInvalidPayload, i, err)
		}
		isNew, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read draw award[%d].is_new: %v", ErrInvalidPayload, i, err)
		}
		aw.IsFull = isFull != 0
		aw.IsNew = isNew != 0
		res.Awards = append(res.Awards, aw)
	}
	return res, nil
}

// BuildTombArtifactsShopInfoPacket 构造查询器冢商店信息封包 (801/13)。
func BuildTombArtifactsShopInfoPacket() *Packet {
	return NewPacket(ActionIDTombArtifactsShopInfo, nil)
}

// ParseTombArtifactsShopInfo 解析 801/13 tomb_artifacts_shop_info 响应。
func ParseTombArtifactsShopInfo(payload []byte) (*TombArtifactsShopInfo, error) {
	r := NewReader(payload)
	info := &TombArtifactsShopInfo{
		LeftByShopID: make(map[int32]int32),
	}
	var err error
	if info.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: read tomb shop result: %v", ErrInvalidPayload, err)
	}
	if info.CanXiangNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read qi_zhong_can_xiang_num: %v", ErrInvalidPayload, err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read shop_info len: %v", ErrInvalidPayload, err)
	}
	info.Slots = make([]TombArtifactsShopSlot, 0, n)
	for i := 0; i < int(n); i++ {
		var sl TombArtifactsShopSlot
		if sl.ShopID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read shop_info[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if sl.LeftBuyTimes, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read shop_info[%d].left_buy_times: %v", ErrInvalidPayload, i, err)
		}
		info.Slots = append(info.Slots, sl)
		info.LeftByShopID[sl.ShopID] = sl.LeftBuyTimes
	}
	// overflow_list (optional trailing list, skip cleanly if present)
	if r.Remaining() >= 2 {
		ovCount, err := r.ReadUint16()
		if err == nil {
			for i := 0; i < int(ovCount) && r.Remaining() >= 16; i++ {
				_, _ = r.ReadInt32()
				_, _ = r.ReadInt32()
				_, _ = r.ReadInt32()
				_, _ = r.ReadInt32()
			}
		}
	}
	return info, nil
}

// BuildTombArtifactsBuyShopItemPacket 构造器冢商店兑换商品封包 (801/14)。
func BuildTombArtifactsBuyShopItemPacket(shopID, buyTimes int32) *Packet {
	w := NewWriter()
	w.WriteInt32(shopID)
	w.WriteInt32(buyTimes)
	return NewPacket(ActionIDTombArtifactsBuyShopItem, w.Bytes())
}

// ParseTombArtifactsBuyShopItemResult 解析 801/14 购买结果码。
func ParseTombArtifactsBuyShopItemResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read tomb shop buy result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
