// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现孩子修行属性与炼体协议 (Module 343 / Mod_ChildrenPracticeProperty_Base，主服)：
//
//	get_children_practice_property_info (343/0, 0x01570000) request=[Int player_child_id]
//	    response=[Int level, Int exp, [Byte,Int] attrs, [Byte,Int] skills,
//	              Byte refining_the_body_times, Byte chain_soul_times,
//	              Int growth_gold, Int casting_point_num, Int ghost_num,
//	              Byte overplus_chain_soul_times]
//	refining                            (343/1, 0x01570001) request=[Byte type, Int player_child_id]
//	    response=[UByte result, Int level, Int exp, [Byte,Int] attrs,
//	              Byte refining_the_body_times, Byte chain_soul_times,
//	              Int growth_gold, Int casting_point_num_get, Int ghost_num_get,
//	              Byte overplus_chain_soul_times, Int exp_get, Byte is_bao_ji]
//
// 严格零元宝红线：
//   - type=0 为炼体（消耗培养金，每次 100 培养金，0 元宝）；
//   - type=1 为炼魂（消耗 50 元宝），本协议包不提供炼魂发包构造器，从结构上杜绝元宝消费。
package protocol

import "fmt"

const (
	// ActionIDChildrenPracticePropertyInfo 查询孩子修行属性与剩余炼体次数 (Module 343, Action 0 -> 0x01570000)
	ActionIDChildrenPracticePropertyInfo uint32 = 0x01570000
	// ActionIDChildrenPracticePropertyRefining 孩子修行炼体/炼魂 (Module 343, Action 1 -> 0x01570001)
	ActionIDChildrenPracticePropertyRefining uint32 = 0x01570001
	// ActionIDChildrenPracticePropertySkillUp 孩子修行技能激活/升级 (Module 343, Action 2 -> 0x01570002)
	ActionIDChildrenPracticePropertySkillUp uint32 = 0x01570002
)

// 孩子修行炼体类型与业务常量 (对齐官方 ChildrenPracticePropertyInfo / McChildrenPracticeProperty)。
const (
	// ChildrenRefineTypeBody 炼体（消耗培养金，0 元宝）
	ChildrenRefineTypeBody int8 = 0
	// ChildrenPracticeBodyRefineCost 单次炼体所需培养金 (levelNeedGrowthGold=100)
	ChildrenPracticeBodyRefineCost int32 = 100
	// ChildrenPracticeMaxLevel 孩子修行最高等级 (maxLevel=60)
	ChildrenPracticeMaxLevel int32 = 60
	// ChildrenPracticeDailyBodyRefineMax 每日炼体目标次数上限
	ChildrenPracticeDailyBodyRefineMax = 5
)

// 孩子修行结果码 (Mod_ChildrenPracticeProperty_Base)。
const (
	ChildrenPracticePropertyResultSuccess                 uint8 = 0
	ChildrenPracticePropertyResultNoTimes                 uint8 = 1
	ChildrenPracticePropertyResultNoGrowthGold            uint8 = 2
	ChildrenPracticePropertyResultNoGold                  uint8 = 3
	ChildrenPracticePropertyResultMaxLevel                uint8 = 4
	ChildrenPracticePropertyResultFailure                 uint8 = 5
	ChildrenPracticePropertyResultNoCastingPointNum       uint8 = 6
	ChildrenPracticePropertyResultNoGhostNum              uint8 = 7
	ChildrenPracticePropertyResultNoChildrenPracticeLevel uint8 = 8
	ChildrenPracticePropertyResultNoChengSheng            uint8 = 9
	ChildrenPracticePropertyResultNoSkill                 uint8 = 10
	ChildrenPracticePropertyResultMaxSkillLevel           uint8 = 11
)

// ChildrenPracticeKV 表示孩子修行属性或技能数组中的 (type/id, value/level) 条目。
type ChildrenPracticeKV struct {
	Key   int8
	Value int32
}

// ChildrenPracticePropertyInfo 表示 343/0 get_children_practice_property_info 回包。
type ChildrenPracticePropertyInfo struct {
	Level                   int32
	Exp                     int32
	Attributes              []ChildrenPracticeKV
	Skills                  []ChildrenPracticeKV
	RefiningTheBodyTimes    int8 // 今日剩余炼体次数
	ChainSoulTimes          int8 // 今日剩余炼魂次数（仅观测，绝不触发）
	GrowthGold              int32
	CastingPointNum         int32
	GhostNum                int32
	OverplusChainSoulTimes  int8
}

// ChildrenPracticeRefiningResult 表示 343/1 refining 回包。
type ChildrenPracticeRefiningResult struct {
	Result                 uint8
	Level                  int32
	Exp                    int32
	Attributes             []ChildrenPracticeKV
	RefiningTheBodyTimes   int8 // 炼体后今日剩余炼体次数
	ChainSoulTimes         int8
	GrowthGold             int32
	CastingPointNumGet     int32
	GhostNumGet            int32
	OverplusChainSoulTimes int8
	ExpGet                 int32
	IsBaoJi                int8
}

// BuildChildrenPracticePropertyInfoPacket 构造查询孩子修行属性封包 (343/0)。
func BuildChildrenPracticePropertyInfoPacket(childID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(childID)
	return NewPacketWithAutoPrevAct(ActionIDChildrenPracticePropertyInfo, w.Bytes())
}

// BuildChildrenPracticeRefineBodyPacket 构造孩子修行「炼体」封包 (343/1, type=0 固定零元宝)。
func BuildChildrenPracticeRefineBodyPacket(childID int32) *Packet {
	w := NewWriter()
	w.WriteInt8(ChildrenRefineTypeBody)
	w.WriteInt32(childID)
	return NewPacketWithAutoPrevAct(ActionIDChildrenPracticePropertyRefining, w.Bytes())
}

func readChildrenPracticeKVList(r *Reader) ([]ChildrenPracticeKV, error) {
	count, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	items := make([]ChildrenPracticeKV, 0, count)
	for i := 0; i < int(count); i++ {
		k, err := r.ReadInt8()
		if err != nil {
			return nil, err
		}
		v, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		items = append(items, ChildrenPracticeKV{Key: k, Value: v})
	}
	return items, nil
}

// ParseChildrenPracticePropertyInfo 解析 343/0 get_children_practice_property_info 回包。
func ParseChildrenPracticePropertyInfo(payload []byte) (*ChildrenPracticePropertyInfo, error) {
	r := NewReader(payload)
	info := &ChildrenPracticePropertyInfo{}
	var err error
	if info.Level, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("孩子修行等级读取失败: %w", err)
	}
	if info.Exp, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("孩子修行经验读取失败: %w", err)
	}
	if info.Attributes, err = readChildrenPracticeKVList(r); err != nil {
		return nil, fmt.Errorf("孩子修行属性列表读取失败: %w", err)
	}
	if info.Skills, err = readChildrenPracticeKVList(r); err != nil {
		return nil, fmt.Errorf("孩子修行技能列表读取失败: %w", err)
	}
	if info.RefiningTheBodyTimes, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("孩子修行剩余炼体次数读取失败: %w", err)
	}
	if info.ChainSoulTimes, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("孩子修行剩余炼魂次数读取失败: %w", err)
	}
	if info.GrowthGold, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("孩子修行培养金读取失败: %w", err)
	}
	if info.CastingPointNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("孩子修行铸魂点读取失败: %w", err)
	}
	if info.GhostNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("孩子修行魂灵数读取失败: %w", err)
	}
	if info.OverplusChainSoulTimes, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("孩子修行累计炼魂余次读取失败: %w", err)
	}
	return info, nil
}

// ParseChildrenPracticeRefiningResult 解析 343/1 refining 回包。
// 非 SUCCESS 时兼容服务端短包（仅返回结果码或截断后续字段）。
func ParseChildrenPracticeRefiningResult(payload []byte) (*ChildrenPracticeRefiningResult, error) {
	r := NewReader(payload)
	res := &ChildrenPracticeRefiningResult{}
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("孩子修行炼体结果码读取失败: %w", err)
	}
	if res.Result != ChildrenPracticePropertyResultSuccess && r.Remaining() == 0 {
		return res, nil
	}
	if res.Level, err = r.ReadInt32(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行炼体后等级读取失败: %w", err)
	}
	if res.Exp, err = r.ReadInt32(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行炼体后经验读取失败: %w", err)
	}
	if res.Attributes, err = readChildrenPracticeKVList(r); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行炼体后属性列表读取失败: %w", err)
	}
	if res.RefiningTheBodyTimes, err = r.ReadInt8(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行炼体剩余次数读取失败: %w", err)
	}
	if res.ChainSoulTimes, err = r.ReadInt8(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行炼魂剩余次数读取失败: %w", err)
	}
	if res.GrowthGold, err = r.ReadInt32(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行炼体后培养金读取失败: %w", err)
	}
	if res.CastingPointNumGet, err = r.ReadInt32(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行铸魂点增量读取失败: %w", err)
	}
	if res.GhostNumGet, err = r.ReadInt32(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行魂灵增量读取失败: %w", err)
	}
	if res.OverplusChainSoulTimes, err = r.ReadInt8(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行累计炼魂余次读取失败: %w", err)
	}
	if res.ExpGet, err = r.ReadInt32(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行本次获得经验读取失败: %w", err)
	}
	if res.IsBaoJi, err = r.ReadInt8(); err != nil {
		if res.Result != ChildrenPracticePropertyResultSuccess {
			return res, nil
		}
		return nil, fmt.Errorf("孩子修行暴击标记读取失败: %w", err)
	}
	return res, nil
}

// ChildrenPracticePropertyResultText 返回孩子修行结果码中文语义。
func ChildrenPracticePropertyResultText(code uint8) string {
	switch code {
	case ChildrenPracticePropertyResultSuccess:
		return "成功"
	case ChildrenPracticePropertyResultNoTimes:
		return "今日炼体次数不足"
	case ChildrenPracticePropertyResultNoGrowthGold:
		return "培养金不足"
	case ChildrenPracticePropertyResultNoGold:
		return "元宝不足"
	case ChildrenPracticePropertyResultMaxLevel:
		return "修行已达最高等级"
	case ChildrenPracticePropertyResultFailure:
		return "失败"
	case ChildrenPracticePropertyResultNoCastingPointNum:
		return "铸魂点不足"
	case ChildrenPracticePropertyResultNoGhostNum:
		return "魂灵点不足"
	case ChildrenPracticePropertyResultNoChildrenPracticeLevel:
		return "孩子修行等级不足"
	case ChildrenPracticePropertyResultNoChengSheng:
		return "主角未成圣"
	case ChildrenPracticePropertyResultNoSkill:
		return "没有该技能"
	case ChildrenPracticePropertyResultMaxSkillLevel:
		return "技能已达最高等级"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// BuildChildrenPracticePropertyInfoResultPacket 构造 343/0 回包，供离线单测使用。
func BuildChildrenPracticePropertyInfoResultPacket(info ChildrenPracticePropertyInfo) *Packet {
	w := NewWriter()
	w.WriteInt32(info.Level)
	w.WriteInt32(info.Exp)
	w.WriteUint16(uint16(len(info.Attributes)))
	for _, kv := range info.Attributes {
		w.WriteInt8(kv.Key)
		w.WriteInt32(kv.Value)
	}
	w.WriteUint16(uint16(len(info.Skills)))
	for _, kv := range info.Skills {
		w.WriteInt8(kv.Key)
		w.WriteInt32(kv.Value)
	}
	w.WriteInt8(info.RefiningTheBodyTimes)
	w.WriteInt8(info.ChainSoulTimes)
	w.WriteInt32(info.GrowthGold)
	w.WriteInt32(info.CastingPointNum)
	w.WriteInt32(info.GhostNum)
	w.WriteInt8(info.OverplusChainSoulTimes)
	return NewPacket(ActionIDChildrenPracticePropertyInfo, w.Bytes())
}

// BuildChildrenPracticeRefiningResultPacket 构造 343/1 回包，供离线单测使用。
func BuildChildrenPracticeRefiningResultPacket(res ChildrenPracticeRefiningResult) *Packet {
	w := NewWriter()
	w.WriteUint8(res.Result)
	w.WriteInt32(res.Level)
	w.WriteInt32(res.Exp)
	w.WriteUint16(uint16(len(res.Attributes)))
	for _, kv := range res.Attributes {
		w.WriteInt8(kv.Key)
		w.WriteInt32(kv.Value)
	}
	w.WriteInt8(res.RefiningTheBodyTimes)
	w.WriteInt8(res.ChainSoulTimes)
	w.WriteInt32(res.GrowthGold)
	w.WriteInt32(res.CastingPointNumGet)
	w.WriteInt32(res.GhostNumGet)
	w.WriteInt8(res.OverplusChainSoulTimes)
	w.WriteInt32(res.ExpGet)
	w.WriteInt8(res.IsBaoJi)
	return NewPacket(ActionIDChildrenPracticePropertyRefining, w.Bytes())
}
