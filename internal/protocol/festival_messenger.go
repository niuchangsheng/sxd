// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「节日使者 / 节日商店」协议 (Mod_FestivalMessenger_Base, Module 266 / 0x010A)。
// 依据官方 Main.swf 反编译的 com.protocols.Mod_FestivalMessenger_Base、
// com.datas.FestivalMessengerData 与 com.assist.server.FestivalMessengerType：
//   - 走主服连接 (SOCKETCOMMON = 0)，开放前置为仙界 (FunctionType.SuperTown = 91)；
//   - get_info  Act 0 -> 0x010A0000  查询当前节日 ID、免费节日礼包/惊喜礼包领取状态、充值进度与折扣商品列表
//   - get_award Act 1 -> 0x010A0001  [UByte award_type] 领取免费节日礼包 (FESTIVAL=2) 或已达标惊喜礼包 (SURPRISE=3)
//   - show      Act 3 -> 0x010A0003  标记已查看面板
//   - buy_item  Act 2 -> 0x010A0002  需消耗元宝，严守 0 元宝红线，本包不提供也不调用。
package protocol

import "fmt"

const (
	// ModuleFestivalMessenger 节日使者 / 节日商店模块编号 (0x010A)
	ModuleFestivalMessenger uint16 = 266
	// FunctionIDSuperTown 仙界功能编号（节日使者前置开放条件）
	FunctionIDSuperTown int32 = 91

	// ActionIDFestivalMessengerGetInfo 查询节日商店主面板 (266/0 -> 0x010A0000)
	ActionIDFestivalMessengerGetInfo uint32 = 0x010A0000
	// ActionIDFestivalMessengerGetAward 领取节日礼包 / 惊喜礼包 (266/1 -> 0x010A0001)
	ActionIDFestivalMessengerGetAward uint32 = 0x010A0001
	// ActionIDFestivalMessengerShow 标记已查看节日商店面板 (266/3 -> 0x010A0003)
	ActionIDFestivalMessengerShow uint32 = 0x010A0003
)

// Mod_FestivalMessenger_Base 官方枚举常量。
// 特别注意：服务端布尔标志采用 TRUE=0、FALSE=1（见 FestivalMessengerData.get_info）。
const (
	FestivalMessengerTrue  uint8 = 0
	FestivalMessengerFalse uint8 = 1

	// 领取礼包类型参数 (get_award 请求参数)
	FestivalMessengerAwardFestival uint8 = 2 // 免费节日神秘大礼包 (item_id=4536)
	FestivalMessengerAwardSurprise uint8 = 3 // 节日惊喜礼包 (item_id=7538，当日充值达门槛后免费领取)

	// 服务端返回结果码
	FestivalMessengerResultSuccess              uint8 = 4
	FestivalMessengerResultGotten               uint8 = 5
	FestivalMessengerResultFailure              uint8 = 6
	FestivalMessengerResultFunctionNotOpen      uint8 = 7
	FestivalMessengerResultPackageFull          uint8 = 8
	FestivalMessengerResultNotEnoughChargeIngot uint8 = 9
	FestivalMessengerResultBuyed                uint8 = 10
	FestivalMessengerResultNotEnoughIngot       uint8 = 11
)

// FestivalMessengerResultDesc 返回节日商店结果码的可读中文说明。
func FestivalMessengerResultDesc(code uint8) string {
	switch code {
	case FestivalMessengerResultSuccess:
		return "领取成功"
	case FestivalMessengerResultGotten:
		return "已经领取"
	case FestivalMessengerResultFailure:
		return "没有可领取的奖励（可能尚在倒计时中）"
	case FestivalMessengerResultFunctionNotOpen:
		return "功能未开放"
	case FestivalMessengerResultPackageFull:
		return "背包已满"
	case FestivalMessengerResultNotEnoughChargeIngot:
		return "充值元宝不足"
	case FestivalMessengerResultBuyed:
		return "已经购买"
	case FestivalMessengerResultNotEnoughIngot:
		return "元宝不足"
	default:
		return fmt.Sprintf("未知错误(%d)", code)
	}
}

// FestivalMessengerMeta 描述已知节日的静态展示元数据（来自 Main.swf FestivalMessengerType）。
type FestivalMessengerMeta struct {
	ID      int32
	Name    string
	DateStr string // YYYY-MM-DD
}

var knownFestivals = map[int32]FestivalMessengerMeta{
	150: {ID: 150, Name: "国庆节", DateStr: "2025-10-01"},
	151: {ID: 151, Name: "重阳节", DateStr: "2025-10-29"},
	152: {ID: 152, Name: "万圣节", DateStr: "2025-10-31"},
	153: {ID: 153, Name: "光棍节", DateStr: "2025-11-11"},
	154: {ID: 154, Name: "冬至", DateStr: "2025-12-21"},
	155: {ID: 155, Name: "圣诞节", DateStr: "2025-12-25"},
	156: {ID: 156, Name: "感恩节", DateStr: "2025-11-27"},
	157: {ID: 157, Name: "建军节", DateStr: "2025-08-01"},
	158: {ID: 158, Name: "教师节", DateStr: "2025-09-10"},
	159: {ID: 159, Name: "元旦", DateStr: "2026-01-04"},
	160: {ID: 160, Name: "腊八节", DateStr: "2026-01-26"},
	161: {ID: 161, Name: "春节", DateStr: "2026-02-17"},
	162: {ID: 162, Name: "情人节", DateStr: "2026-02-14"},
	163: {ID: 163, Name: "元宵节", DateStr: "2026-03-03"},
	164: {ID: 164, Name: "妇女节", DateStr: "2026-03-08"},
	165: {ID: 165, Name: "植树节", DateStr: "2026-03-12"},
	166: {ID: 166, Name: "愚人节", DateStr: "2026-04-01"},
	167: {ID: 167, Name: "清明节", DateStr: "2026-04-05"},
	168: {ID: 168, Name: "劳动节", DateStr: "2026-05-01"},
	169: {ID: 169, Name: "母亲节", DateStr: "2026-05-10"},
	170: {ID: 170, Name: "儿童节", DateStr: "2026-06-01"},
	171: {ID: 171, Name: "端午节", DateStr: "2026-06-19"},
	172: {ID: 172, Name: "父亲节", DateStr: "2026-06-21"},
	173: {ID: 173, Name: "建党节", DateStr: "2026-07-01"},
	174: {ID: 174, Name: "七夕", DateStr: "2026-08-19"},
	175: {ID: 175, Name: "中秋节", DateStr: "2026-09-25"},
	176: {ID: 176, Name: "国庆节", DateStr: "2026-10-01"},
	177: {ID: 177, Name: "重阳节", DateStr: "2026-10-18"},
	178: {ID: 178, Name: "万圣节", DateStr: "2026-10-31"},
	179: {ID: 179, Name: "光棍节", DateStr: "2026-11-11"},
	180: {ID: 180, Name: "冬至", DateStr: "2026-12-22"},
	181: {ID: 181, Name: "圣诞节", DateStr: "2026-12-25"},
	182: {ID: 182, Name: "感恩节", DateStr: "2026-11-26"},
	183: {ID: 183, Name: "建军节", DateStr: "2026-08-01"},
	184: {ID: 184, Name: "教师节", DateStr: "2026-09-10"},
}

// FormatFestivalLabel 将 festival_id 格式化为可读节日名（未知编号回退为 节日#ID）。
func FormatFestivalLabel(festivalID int32) string {
	if meta, ok := knownFestivals[festivalID]; ok {
		return fmt.Sprintf("%s (%s)", meta.Name, meta.DateStr)
	}
	return fmt.Sprintf("节日#%d", festivalID)
}

// FestivalMessengerDiscountItem 表示节日折扣商城中的单条商品（仅元宝购买，只读展示绝不购买）。
type FestivalMessengerDiscountItem struct {
	ItemID  int32
	Num     int32
	Ingot   int32
	BuyFlag int8
}

// FestivalMessengerSurpriseDiscountItem 表示惊喜折扣商城中的单条商品（仅元宝购买，只读展示绝不购买）。
type FestivalMessengerSurpriseDiscountItem struct {
	ItemID  int32
	TypeID  int32
	Num     int32
	Ingot   int32
	BuyFlag int8
}

// FestivalMessengerInfo 表示节日商店主面板响应 (266/0)。
// 对应协议结构: [Int festival_id, UByte gotten_flag, UByte surprise_gotten_flag,
// Int charge_ingot, Int need_charge_ingot,
// [Int item_id, Int num, Int ingot, Byte buy_flag],
// [Int item_id, Int type_id, Int num, Int ingot, Byte buy_flag],
// UByte showed_flag]。
type FestivalMessengerInfo struct {
	FestivalID            int32
	Gotten                bool
	SurpriseGotten        bool
	ChargeIngot           int32
	NeedChargeIngot       int32
	DiscountItems         []FestivalMessengerDiscountItem
	SurpriseDiscountItems []FestivalMessengerSurpriseDiscountItem
	Showed                bool
}

// BuildFestivalMessengerGetInfoPacket 构造查询节日商店面板封包 (266/0)。
func BuildFestivalMessengerGetInfoPacket() *Packet {
	return NewPacket(ActionIDFestivalMessengerGetInfo, nil)
}

// ParseFestivalMessengerInfo 解析节日商店面板响应 (266/0)。
func ParseFestivalMessengerInfo(payload []byte) (*FestivalMessengerInfo, error) {
	r := NewReader(payload)
	info := &FestivalMessengerInfo{}
	var err error
	if info.FestivalID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read festival_id: %v", ErrInvalidPayload, err)
	}
	gottenFlag, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read gotten_flag: %v", ErrInvalidPayload, err)
	}
	info.Gotten = gottenFlag == FestivalMessengerTrue

	surpriseFlag, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read surprise_gotten_flag: %v", ErrInvalidPayload, err)
	}
	info.SurpriseGotten = surpriseFlag == FestivalMessengerTrue

	if info.ChargeIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read charge_ingot: %v", ErrInvalidPayload, err)
	}
	if info.NeedChargeIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read need_charge_ingot: %v", ErrInvalidPayload, err)
	}

	discCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read discount_item_list len: %v", ErrInvalidPayload, err)
	}
	info.DiscountItems = make([]FestivalMessengerDiscountItem, 0, discCount)
	for i := 0; i < int(discCount); i++ {
		var it FestivalMessengerDiscountItem
		if it.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read discount[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if it.Num, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read discount[%d].num: %v", ErrInvalidPayload, i, err)
		}
		if it.Ingot, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read discount[%d].ingot: %v", ErrInvalidPayload, i, err)
		}
		if it.BuyFlag, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read discount[%d].buy_flag: %v", ErrInvalidPayload, i, err)
		}
		info.DiscountItems = append(info.DiscountItems, it)
	}

	surpCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read surprise_discount_item_list len: %v", ErrInvalidPayload, err)
	}
	info.SurpriseDiscountItems = make([]FestivalMessengerSurpriseDiscountItem, 0, surpCount)
	for i := 0; i < int(surpCount); i++ {
		var it FestivalMessengerSurpriseDiscountItem
		if it.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read surprise_discount[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if it.TypeID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read surprise_discount[%d].type_id: %v", ErrInvalidPayload, i, err)
		}
		if it.Num, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read surprise_discount[%d].num: %v", ErrInvalidPayload, i, err)
		}
		if it.Ingot, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read surprise_discount[%d].ingot: %v", ErrInvalidPayload, i, err)
		}
		if it.BuyFlag, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read surprise_discount[%d].buy_flag: %v", ErrInvalidPayload, i, err)
		}
		info.SurpriseDiscountItems = append(info.SurpriseDiscountItems, it)
	}

	showedFlag, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read showed_flag: %v", ErrInvalidPayload, err)
	}
	info.Showed = showedFlag == FestivalMessengerTrue
	return info, nil
}

// BuildFestivalMessengerGetAwardPacket 构造领取节日礼包封包 (266/1)。
// awardType 仅应传入 FestivalMessengerAwardFestival(2) 或 FestivalMessengerAwardSurprise(3)。
func BuildFestivalMessengerGetAwardPacket(awardType uint8) *Packet {
	w := NewWriter()
	w.WriteUint8(awardType)
	return NewPacket(ActionIDFestivalMessengerGetAward, w.Bytes())
}

// ParseFestivalMessengerGetAwardResult 解析领取节日礼包结果码 (266/1)。
func ParseFestivalMessengerGetAwardResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read get_award result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
