// Package protocol 提供神仙道客户端与服务器之间的二进制协议编解码。
//
// 本文件实现每日灵脉 (Mod_Nimbus_Base, Module 104 / 0x68)。
//
// 对齐官方客户端 com.protocols.Mod_Nimbus_Base 与 com.datas.NimbusData：
//
//	104/0 nimbus_info   request=[] (+ auto prevAct)
//	                    response=[Int32 nimbus, Int16 commonTimes, Int16 ingotTimes, Int16 crit, Int16 needIngot, Int16 totalCount] (14B)
//	104/1 gather_nimbus request=[Uint8 gourdType] (+ auto prevAct)  (木葫芦 type=0)
//	                    response=[UByte result, Int32 nimbus, Int32 getNimbus, Byte isLucky, Int16 crit, Int16 commonTimes, Int16 ingotTimes, Int16 needIngot, Int16 totalCount] (20B)
package protocol

import "fmt"

// 灵脉模块协议号 (Mod_Nimbus_Base, Module 104)。
const (
	// ActionIDNimbusInfo 查询灵脉面板 (Action 0 -> 0x00680000)
	ActionIDNimbusInfo uint32 = 0x00680000
	// ActionIDNimbusGather 采集灵脉 (Action 1 -> 0x00680001)
	ActionIDNimbusGather uint32 = 0x00680001
)

// 灵脉结果码 (Mod_Nimbus_Base)。
const (
	NimbusResultSuccess       int32 = 0
	NimbusResultFailed        int32 = 1
	NimbusResultNoEnoughIngot int32 = 2
	NimbusResultNoEnoughLevel int32 = 3
	NimbusResultNoEnoughTime  int32 = 4
)

// 灵脉葫芦类型。官方客户端按类型 0 连续采集 30 次。
const (
	// NimbusGourdWood 木葫芦
	NimbusGourdWood uint8 = 0
)

// NimbusInfo 表示灵脉面板 (104/0 回包)。
type NimbusInfo struct {
	// Nimbus 当前灵气值
	Nimbus int32
	// Remain 今日剩余免费木葫芦采集次数 (commonTimes)
	Remain int16
	// Gain 兼容保留：官方第 3 字段实际为 ingotTimes (今日剩余元宝采集次数)
	Gain int16
	// Crit 当前暴击倍率/计数
	Crit int16
	// NeedIngot 元宝采集单次所需元宝
	NeedIngot int16
	// TotalCount 历史累计采集次数
	TotalCount int16
	// Raw 原始载荷，便于字段漂移时诊断
	Raw []byte
}

// NimbusGatherResult 表示采集灵脉回包 (104/1)。
type NimbusGatherResult struct {
	// Result 结果码 (UByte: 0=SUCCESS, 1=FAILED, 2=NO_ENOUGH_INGOT, 3=NO_ENOUGH_LEVEL, 4=NO_ENOUGH_TIME)
	Result int32
	// Nimbus 采集后的当前总灵气值
	Nimbus int32
	// GetNimbus 本次实际获得的灵气值
	GetNimbus int32
	// IsLucky 是否触发幸运/特殊事件 (Byte == 1)
	IsLucky bool
	// Crit 暴击值
	Crit int16
	// Remain 本次采集后剩余免费次数 (commonTimes)
	Remain int16
	// Gain 兼容保留：本次实际获得灵气 (int16(GetNimbus))
	Gain int16
	// IngotTimes 剩余元宝采集次数
	IngotTimes int16
	// NeedIngot 下次元宝采集所需元宝
	NeedIngot int16
	// TotalCount 历史累计采集次数
	TotalCount int16
	// Raw 原始载荷
	Raw []byte
}

// BuildNimbusInfoPacket 构造灵脉面板查询封包 (104/0)。
func BuildNimbusInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDNimbusInfo, nil)
}

// BuildNimbusGatherPacket 构造采集灵脉封包 (104/1)。
// 官方线格式: [Uint8 gourdType][Uint32 prevAct]。
func BuildNimbusGatherPacket(gourdType uint8) *Packet {
	return NewPacketWithAutoPrevAct(ActionIDNimbusGather, []byte{gourdType})
}

// ParseNimbusInfo 解析灵脉面板回包 (104/0)。
//
// 官方 14 字节: Int32 nimbus, Int16 commonTimes, Int16 ingotTimes, Int16 crit, Int16 needIngot, Int16 totalCount。
func ParseNimbusInfo(payload []byte) (*NimbusInfo, error) {
	if len(payload) < 8 {
		return nil, fmt.Errorf("%w: nimbus info too short (%d)", ErrInvalidPayload, len(payload))
	}
	r := NewReader(payload)
	info := &NimbusInfo{Raw: append([]byte(nil), payload...)}
	var err error
	if info.Nimbus, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: nimbus info nimbus: %v", ErrInvalidPayload, err)
	}
	if info.Remain, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("%w: nimbus info remain: %v", ErrInvalidPayload, err)
	}
	if info.Gain, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("%w: nimbus info ingot_times: %v", ErrInvalidPayload, err)
	}
	if r.Remaining() >= 6 {
		info.Crit, _ = r.ReadInt16()
		info.NeedIngot, _ = r.ReadInt16()
		info.TotalCount, _ = r.ReadInt16()
	}
	return info, nil
}

// ParseNimbusGatherResult 解析采集灵脉回包 (104/1)。
//
// 官方 20 字节布局 (Mod_Nimbus_Base.gather_nimbus):
// UByte result, Int32 nimbus, Int32 getNimbus, Byte isLucky,
// Int16 crit, Int16 commonTimes, Int16 ingotTimes, Int16 needIngot, Int16 totalCount。
func ParseNimbusGatherResult(payload []byte) (*NimbusGatherResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("%w: nimbus gather too short (%d)", ErrInvalidPayload, len(payload))
	}
	r := NewReader(payload)
	res := &NimbusGatherResult{Raw: append([]byte(nil), payload...)}
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: nimbus gather result: %v", ErrInvalidPayload, err)
	}
	res.Result = int32(code)
	if res.Result != NimbusResultSuccess && r.Remaining() < 13 {
		return res, nil
	}
	if r.Remaining() < 13 {
		return nil, fmt.Errorf("%w: nimbus gather payload too short (%d)", ErrInvalidPayload, len(payload))
	}
	if res.Nimbus, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: nimbus gather nimbus: %v", ErrInvalidPayload, err)
	}
	if res.GetNimbus, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: nimbus gather get_nimbus: %v", ErrInvalidPayload, err)
	}
	res.Gain = int16(res.GetNimbus)
	lucky, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: nimbus gather is_lucky: %v", ErrInvalidPayload, err)
	}
	res.IsLucky = lucky == 1
	if res.Crit, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("%w: nimbus gather crit: %v", ErrInvalidPayload, err)
	}
	if res.Remain, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("%w: nimbus gather remain: %v", ErrInvalidPayload, err)
	}
	if r.Remaining() >= 2 {
		res.IngotTimes, _ = r.ReadInt16()
	}
	if r.Remaining() >= 2 {
		res.NeedIngot, _ = r.ReadInt16()
	}
	if r.Remaining() >= 2 {
		res.TotalCount, _ = r.ReadInt16()
	}
	return res, nil
}
