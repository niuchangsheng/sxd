package protocol

import "fmt"

// Mod_TianShu_Base (Mod 243 / 0x00F3) 天书只读查询协议。
const (
	ModuleTianShu uint16 = 243

	ActionTianShuGetInfo uint16 = 0

	ActionIDTianShuGetInfo uint32 = uint32(ModuleTianShu)<<16 | uint32(ActionTianShuGetInfo)
)

// 官方 TianShuType 书籍类型常量（Main.swf com.assist.server.TianShuType）。
const (
	TianShuTypeTianShu    int8 = 1 // 天书（最高 300 级）
	TianShuTypeFoTianShu  int8 = 2 // 佛像之书（最高 100 级）
	TianShuTypeMoTianShu  int8 = 3 // 魔像之书（最高 100 级）
	TianShuTypeCangJieShu int8 = 4 // 仓颉书（最高 300 级）
)

// TianShuBookMeta 描述四本天书的静态元数据。
type TianShuBookMeta struct {
	TypeID   int8
	Sign     string
	Name     string
	MaxLevel int32
}

// TianShuBooksOrdered 按官方 TianShuTypeSigns 顺序排列的四本天书。
var TianShuBooksOrdered = []TianShuBookMeta{
	{TypeID: TianShuTypeTianShu, Sign: "tianshu", Name: "天书", MaxLevel: 300},
	{TypeID: TianShuTypeCangJieShu, Sign: "cangjieshu", Name: "仓颉书", MaxLevel: 300},
	{TypeID: TianShuTypeFoTianShu, Sign: "fotianshu", Name: "佛像之书", MaxLevel: 100},
	{TypeID: TianShuTypeMoTianShu, Sign: "motianshu", Name: "魔像之书", MaxLevel: 100},
}

// TianShuBookMetaByID 按 TypeID 查四本天书元数据。
func TianShuBookMetaByID(typeID int8) (TianShuBookMeta, bool) {
	for _, m := range TianShuBooksOrdered {
		if m.TypeID == typeID {
			return m, true
		}
	}
	return TianShuBookMeta{}, false
}

// TianShuItemPair 表示 243/0 item_list 中的单项道具计数。
type TianShuItemPair struct {
	ItemID int32
	Count  int16
}

// TianShuBreakItem 表示 243/0 break_item_list 中的单项突破道具需求。
type TianShuBreakItem struct {
	Field0 int32
	Field1 int32
	Field2 int32
}

// TianShuBookInfo 表示 243/0 get_info 返回的单本天书状态。
type TianShuBookInfo struct {
	TypeID        int8
	ActiveFlag    uint8
	Level         int16
	Exp           int16
	ZhenYuan      int32
	Items         []TianShuItemPair
	BreakItems    []TianShuBreakItem
	NowMaxLevel   int32
	IsOpen        uint8
	StatueLevel   int32
}

// TianShuGetInfoResp 表示 243/0 get_info 响应。
type TianShuGetInfoResp struct {
	Books []TianShuBookInfo
}

// BuildTianShuGetInfoPacket 构造 243/0 (Mod_TianShu_Base.get_info) 只读查询包。
func BuildTianShuGetInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDTianShuGetInfo, nil)
}

// ParseTianShuGetInfoResponse 解析 243/0 get_info 响应。
// Wire schema (Main.swf Mod_TianShu_Base.get_info):
// [[[Byte(tian_shu_type_id), UByte(active_flag), Short(level), Short(exp), Int(zhenyuan),
//    [[Int(item_id), Short(count)]],
//    [[Int, Int, Int]],
//    Int(now_max_level), UByte(is_open), Int(statue_level)]]]
func ParseTianShuGetInfoResponse(payload []byte) (*TianShuGetInfoResp, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("tian_shu 243/0 books len: %w", err)
	}
	books := make([]TianShuBookInfo, 0, n)
	for i := 0; i < int(n); i++ {
		var b TianShuBookInfo
		if b.TypeID, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] type_id: %w", i, err)
		}
		if b.ActiveFlag, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] active_flag: %w", i, err)
		}
		if b.Level, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] level: %w", i, err)
		}
		if b.Exp, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] exp: %w", i, err)
		}
		if b.ZhenYuan, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] zhenyuan: %w", i, err)
		}
		itemLen, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] item_list len: %w", i, err)
		}
		if itemLen > 0 {
			b.Items = make([]TianShuItemPair, 0, itemLen)
			for j := 0; j < int(itemLen); j++ {
				id, err := r.ReadInt32()
				if err != nil {
					return nil, fmt.Errorf("tian_shu 243/0[%d] item[%d] id: %w", i, j, err)
				}
				cnt, err := r.ReadInt16()
				if err != nil {
					return nil, fmt.Errorf("tian_shu 243/0[%d] item[%d] count: %w", i, j, err)
				}
				b.Items = append(b.Items, TianShuItemPair{ItemID: id, Count: cnt})
			}
		}
		breakLen, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] break_item_list len: %w", i, err)
		}
		if breakLen > 0 {
			b.BreakItems = make([]TianShuBreakItem, 0, breakLen)
			for j := 0; j < int(breakLen); j++ {
				var bi TianShuBreakItem
				if bi.Field0, err = r.ReadInt32(); err != nil {
					return nil, fmt.Errorf("tian_shu 243/0[%d] break[%d] f0: %w", i, j, err)
				}
				if bi.Field1, err = r.ReadInt32(); err != nil {
					return nil, fmt.Errorf("tian_shu 243/0[%d] break[%d] f1: %w", i, j, err)
				}
				if bi.Field2, err = r.ReadInt32(); err != nil {
					return nil, fmt.Errorf("tian_shu 243/0[%d] break[%d] f2: %w", i, j, err)
				}
				b.BreakItems = append(b.BreakItems, bi)
			}
		}
		if b.NowMaxLevel, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] now_max_level: %w", i, err)
		}
		if b.IsOpen, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] is_open: %w", i, err)
		}
		if b.StatueLevel, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("tian_shu 243/0[%d] statue_level: %w", i, err)
		}
		books = append(books, b)
	}
	return &TianShuGetInfoResp{Books: books}, nil
}

// FindByTypeID 按书籍类型 ID 查找（1=天书, 2=佛像之书, 3=魔像之书, 4=仓颉书）。
func (resp *TianShuGetInfoResp) FindByTypeID(typeID int8) *TianShuBookInfo {
	if resp == nil {
		return nil
	}
	for i := range resp.Books {
		if resp.Books[i].TypeID == typeID {
			return &resp.Books[i]
		}
	}
	return nil
}
