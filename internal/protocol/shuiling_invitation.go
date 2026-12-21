// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「水灵邀约」协议 (Mod_ShuilingInvitation_Base, Module 676 / 0x02A4)。
// 依据官方 Main.swf 反编译的 com.protocols.Mod_ShuilingInvitation_Base、
// com.datas.ShuilingInvitationData 与 com.assist.server.ShuilingInvitationType：
//   - main_panel_info        Act 0 -> 0x02A40000  查询水灵阶段、好感度、智谋值、可赠道具与今日赠礼次数
//   - unlock_stage           Act 1 -> 0x02A40001  [Byte stage] 解锁阶段
//   - send_favorability_item Act 2 -> 0x02A40002  [Int item_id] 赠送好感道具（可配置任意非元宝可赠道具）
//   - invite                 Act 3 -> 0x02A40003  招募水灵伙伴
package protocol

import (
	"fmt"
	"strings"
)

const (
	// ModuleShuilingInvitation 水灵邀约模块编号 (0x02A4)
	ModuleShuilingInvitation uint16 = 676
	// FunctionIDShuiLingInvitation 功能开放编号（ShuiLingInvitation；注意字典中 205 为主线任务/功能序号而非角色等级门槛）
	FunctionIDShuiLingInvitation int32 = 253
	// ItemIDYellowJade 黄玉牌官方道具编号
	ItemIDYellowJade int32 = 347
	// ItemIDCoin 铜钱官方道具编号
	ItemIDCoin int32 = 1747
	// ShuilingMaxFavorability 4 阶（山海界）满好感度门槛
	ShuilingMaxFavorability int32 = 800
)

// ShuilingGiftCatalogEntry 描述水灵邀约可赠送道具的静态参考元数据（来自实测 676/0 主面板与官方字典）。
type ShuilingGiftCatalogEntry struct {
	ItemID          int32
	Name            string
	DecreaseCount   int64
	AddFavorability int32
}

// KnownShuilingGiftItems 官方水灵邀约常见可赠送非元宝道具清单（实测来自 676/0）。
var KnownShuilingGiftItems = []ShuilingGiftCatalogEntry{
	{ItemID: 1747, Name: "铜钱", DecreaseCount: 10000, AddFavorability: 1},
	{ItemID: 347, Name: "黄玉牌", DecreaseCount: 80, AddFavorability: 3},
	{ItemID: 5323, Name: "育灵丹", DecreaseCount: 2, AddFavorability: 5},
	{ItemID: 2397, Name: "鸿蒙紫气", DecreaseCount: 10, AddFavorability: 4},
	{ItemID: 4099, Name: "真元", DecreaseCount: 5, AddFavorability: 4},
	{ItemID: 2471, Name: "高级灵石", DecreaseCount: 12, AddFavorability: 4},
	{ItemID: 3783, Name: "灵珠", DecreaseCount: 5, AddFavorability: 3},
	{ItemID: 4649, Name: "大灵力符", DecreaseCount: 4, AddFavorability: 3},
	{ItemID: 4519, Name: "驯养令", DecreaseCount: 80, AddFavorability: 3},
	{ItemID: 1740, Name: "境界点", DecreaseCount: 12, AddFavorability: 3},
	{ItemID: 1743, Name: "仙令", DecreaseCount: 50, AddFavorability: 2},
	{ItemID: 2263, Name: "器魂", DecreaseCount: 6, AddFavorability: 2},
	{ItemID: 2395, Name: "内丹", DecreaseCount: 4, AddFavorability: 2},
	{ItemID: 2452, Name: "血脉精华", DecreaseCount: 10, AddFavorability: 2},
	{ItemID: 3706, Name: "星魂", DecreaseCount: 40, AddFavorability: 2},
	{ItemID: 4759, Name: "炼器精华", DecreaseCount: 15, AddFavorability: 2},
	{ItemID: 5277, Name: "融合精华", DecreaseCount: 6, AddFavorability: 2},
}

// KnownShuilingGiftName 按道具 ID 返回静态表中的中文名称（未命中返回空字符串）。
func KnownShuilingGiftName(itemID int32) string {
	for _, it := range KnownShuilingGiftItems {
		if it.ItemID == itemID {
			return it.Name
		}
	}
	return ""
}

// IsShuilingForbiddenIngotItem 防御性校验 0 元宝红线：若道具名称为元宝则一律拒绝赠送。
func IsShuilingForbiddenIngotItem(itemID int32, itemName string) bool {
	if itemID <= 0 {
		return true
	}
	name := strings.TrimSpace(itemName)
	return name == "元宝" || name == "绑定元宝"
}

// 水灵邀约动作编号 (Mod_ShuilingInvitation_Base)。
const (
	// ActionIDShuilingMainPanelInfo 查询水灵邀约主面板 (676/0 -> 0x02A40000)
	ActionIDShuilingMainPanelInfo uint32 = 0x02A40000
	// ActionIDShuilingUnlockStage 解锁水灵阶段剧情 (676/1 -> 0x02A40001)
	ActionIDShuilingUnlockStage uint32 = 0x02A40001
	// ActionIDShuilingSendFavorabilityItem 赠送道具增加水灵好感度 (676/2 -> 0x02A40002)
	ActionIDShuilingSendFavorabilityItem uint32 = 0x02A40002
	// ActionIDShuilingInvite 招募水灵 (676/3 -> 0x02A40003)
	ActionIDShuilingInvite uint32 = 0x02A40003
)

// 水灵邀约结果码 (Mod_ShuilingInvitation_Base)。
const (
	ShuilingResultSuccess   uint8 = 0
	ShuilingResultFailed    uint8 = 1
	ShuilingResultIsLock    uint8 = 2
	ShuilingResultNotEnough uint8 = 3
)

// ShuilingResultDesc 返回水灵邀约结果码的可读中文说明。
func ShuilingResultDesc(code uint8) string {
	switch code {
	case ShuilingResultSuccess:
		return "成功"
	case ShuilingResultFailed:
		return "失败"
	case ShuilingResultIsLock:
		return "未解锁"
	case ShuilingResultNotEnough:
		return "道具数量不足"
	default:
		return fmt.Sprintf("未知错误(%d)", code)
	}
}

// ShuilingFavorabilityItem 表示服务端下发的一项可赠送好感道具条目。
// 对应协议结构: [Int item_id, Long item_num, Int add_favorability, Long decrease_count]。
type ShuilingFavorabilityItem struct {
	ItemID          int32
	ItemNum         int64
	AddFavorability int32
	DecreaseCount   int64
}

// ShuilingMainPanelInfo 表示水灵邀约主面板响应 (676/0)。
// 对应协议结构: [Byte stage, Byte max_stage, Int favorability, Int wisdom_value,
// Byte is_invit, [Int, Long, Int, Long], Short send_times, Short max_send_times]。
type ShuilingMainPanelInfo struct {
	Stage        int8
	MaxStage     int8
	Favorability int32
	WisdomValue  int32
	IsInvite     int8
	Items        []ShuilingFavorabilityItem
	SendTimes    int16
	MaxSendTimes int16
}

// BuildShuilingMainPanelInfoPacket 构造查询水灵邀约主面板封包 (676/0)。
func BuildShuilingMainPanelInfoPacket() *Packet {
	return NewPacket(ActionIDShuilingMainPanelInfo, nil)
}

// ParseShuilingMainPanelInfo 解析水灵邀约主面板回包 (676/0)。
func ParseShuilingMainPanelInfo(payload []byte) (*ShuilingMainPanelInfo, error) {
	r := NewReader(payload)
	info := &ShuilingMainPanelInfo{}
	var err error
	if info.Stage, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling stage: %v", ErrInvalidPayload, err)
	}
	if info.MaxStage, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling max_stage: %v", ErrInvalidPayload, err)
	}
	if info.Favorability, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling favorability: %v", ErrInvalidPayload, err)
	}
	if info.WisdomValue, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling wisdom_value: %v", ErrInvalidPayload, err)
	}
	if info.IsInvite, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling is_invit: %v", ErrInvalidPayload, err)
	}
	count, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read shuiling item count: %v", ErrInvalidPayload, err)
	}
	info.Items = make([]ShuilingFavorabilityItem, 0, count)
	for i := 0; i < int(count); i++ {
		var it ShuilingFavorabilityItem
		if it.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read shuiling item[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if it.ItemNum, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("%w: read shuiling item[%d].item_num: %v", ErrInvalidPayload, i, err)
		}
		if it.AddFavorability, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read shuiling item[%d].add_favorability: %v", ErrInvalidPayload, i, err)
		}
		if it.DecreaseCount, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("%w: read shuiling item[%d].decrease_count: %v", ErrInvalidPayload, i, err)
		}
		info.Items = append(info.Items, it)
	}
	if info.SendTimes, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling send_times: %v", ErrInvalidPayload, err)
	}
	if info.MaxSendTimes, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("%w: read shuiling max_send_times: %v", ErrInvalidPayload, err)
	}
	return info, nil
}

// BuildShuilingSendFavorabilityItemPacket 构造赠送水灵好感道具封包 (676/2)。
func BuildShuilingSendFavorabilityItemPacket(itemID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(itemID)
	return NewPacket(ActionIDShuilingSendFavorabilityItem, w.Bytes())
}

// ParseShuilingSendFavorabilityItemResult 解析赠送好感道具结果码 (676/2)。
func ParseShuilingSendFavorabilityItemResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read shuiling send result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
