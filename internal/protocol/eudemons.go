// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方幻兽主面板协议 (Mod_Eudemons_Base, Module 693 / 0x02B5)
// 与灵枢宝位/灵玉面板协议 (Mod_EudemonsStone_Base, Module 880 / 0x0370)。
// 依据官方 Main.swf 反编译的 com.protocols.Mod_Eudemons_Base、com.datas.EudemonsData、
// com.protocols.Mod_EudemonsStone_Base 与 com.datas.EudemonsStoneData：
//   - 693/0 panel_info           0x02B50000  查询幻兽皮肤、经脉、技能与宝石
//   - 693/1 get_skins            0x02B50001  查询已解锁皮肤及宝石 +5% 增益
//   - 693/8 activation_meridians 0x02B50008  激活经脉
//   - 880/0 is_func_open         0x03700000  查询灵枢宝位是否开启
//   - 880/1 get_panel_info       0x03700001  查询灵枢宝位经脉、灵玉、共鸣效果与总属性
package protocol

import "fmt"

const (
	// ModuleEudemons 幻兽模块编号 (0x02B5)
	ModuleEudemons uint16 = 693
	// ModuleEudemonsStone 灵枢宝位/灵玉模块编号 (0x0370)
	ModuleEudemonsStone uint16 = 880
)

// 幻兽与灵枢动作编号。
const (
	// ActionIDEudemonsPanel 查询幻兽面板 (693/0 -> 0x02B50000)
	ActionIDEudemonsPanel uint32 = 0x02B50000
	// ActionIDEudemonsSkins 查询幻兽已解锁皮肤列表 (693/1 -> 0x02B50001)
	ActionIDEudemonsSkins uint32 = 0x02B50001
	// ActionIDEudemonsActivateMeridians 激活幻兽经脉 (693/8 -> 0x02B50008)
	ActionIDEudemonsActivateMeridians uint32 = 0x02B50008

	// ActionIDEudemonsStoneFuncOpen 查询灵枢宝位是否开启 (880/0 -> 0x03700000)
	ActionIDEudemonsStoneFuncOpen uint32 = 0x03700000
	// ActionIDEudemonsStonePanel 查询灵枢宝位面板 (880/1 -> 0x03700001)
	ActionIDEudemonsStonePanel uint32 = 0x03700001
)

// 幻兽结果码 (Mod_Eudemons_Base)。
const (
	// EudemonsResultSuccess 成功
	EudemonsResultSuccess uint8 = 0
	// EudemonsResultFailed 失败
	EudemonsResultFailed uint8 = 1
	// EudemonsResultFuncNotOpen 功能未开放
	EudemonsResultFuncNotOpen uint8 = 2
	// EudemonsResultMeridiansError 经脉编号错误
	EudemonsResultMeridiansError uint8 = 9
	// EudemonsResultMeridiansNotActive 经脉未激活前置
	EudemonsResultMeridiansNotActive uint8 = 10
	// EudemonsResultMeridiansActive 经脉已激活
	EudemonsResultMeridiansActive uint8 = 12
	// EudemonsResultGemStepNotEnough 宝石阶数不足
	EudemonsResultGemStepNotEnough uint8 = 13
)

// EudemonsGemSlot 表示经脉（寒水/赤炎/苍翠）上镶嵌的一颗幻兽宝石。
// 对齐 EudemonsData.stoneList: [player_gem_id, gem_id, gem_step, grid_id, now_exp]。
type EudemonsGemSlot struct {
	PlayerGemID int32
	GemID       int32
	GemStep     int32
	GridID      int32
	NowExp      int32
}

// EudemonsMeridian 表示一条幻兽经脉（1=寒水经脉, 2=赤炎经脉, 3=苍翠经脉）。
type EudemonsMeridian struct {
	// ID 经脉编号
	ID int32
	// IsActive 是否已激活 (1 已激活)
	IsActive uint8
	// GemSlots 经脉上镶嵌的宝石列表
	GemSlots []EudemonsGemSlot
}

// EudemonsPanel 表示幻兽主面板 (693/0)。
type EudemonsPanel struct {
	// Result 面板结果码
	Result uint8
	// SkinID 当前皮肤编号
	SkinID int32
	// StoneMaxLevel 寒水/赤炎/苍翠镶嵌宝石总阶数
	StoneMaxLevel int32
	// Meridians 经脉列表
	Meridians []EudemonsMeridian
	// BeastSkill 已装备幻兽绝技 [item_id, grid_id]
	BeastSkill [][2]int32
	// PassiveSkill 已装备幻兽被动 [item_id, grid_id]
	PassiveSkill [][2]int32
	// GemExpList 背包中各宝石经验 [gem_id, exp]
	GemExpList [][2]int32
	// TotalStoneStep 灵枢宝位灵玉总阶数
	TotalStoneStep int32
}

// EudemonsSkinEntry 表示已解锁幻兽皮肤 (693/1: [skin_id, gem_id])。
type EudemonsSkinEntry struct {
	SkinID int32
	GemID  int32 // >0 表示对该 gem_id 的宝石总属性提供 +5%（向上取整）增益
}

// EudemonsStoneSlot 表示灵枢宝位单格镶嵌的灵玉。
// 对齐 EudemonsStoneData.get_panel_info: [grid_id, player_stone_id, stone_id, step, attr_value, skill_level, now_exp]。
type EudemonsStoneSlot struct {
	GridID        int32
	PlayerStoneID int32
	StoneID       int32
	Step          int32
	AttrValue     int32
	SkillLevel    int32
	NowExp        int32
}

// EudemonsStoneMeridian 表示灵枢宝位的一条灵枢经脉（1=魄金, 2=魂木, 3=志水, 4=神火, 5=意土）。
type EudemonsStoneMeridian struct {
	ID         int32
	StoneSlots []EudemonsStoneSlot
}

// EudemonsStoneEffectEntry 表示灵枢宝位的一条共鸣效果（镇灵/藏锋/破劫/蕴神/宝华/通幽）。
type EudemonsStoneEffectEntry struct {
	EffectTypeID int32
	EffectID     int32
	Level        int32 // 当前对应灵玉已镶嵌总阶数
}

// EudemonsStoneTotalAttr 表示灵枢宝位按灵玉种类汇总的属性与技能总等级。
type EudemonsStoneTotalAttr struct {
	StoneID         int32
	TotalAttrValue  int32
	TotalSkillLevel int32
}

// EudemonsStonePanel 表示灵枢宝位面板 (880/1)。
type EudemonsStonePanel struct {
	Result         uint8
	TotalStep      int32
	Meridians      []EudemonsStoneMeridian
	EffectList     []EudemonsStoneEffectEntry
	TotalAttrList  []EudemonsStoneTotalAttr
	StoneExpList   [][2]int32
}

// BuildEudemonsPanelPacket 构造查询幻兽面板封包 (0x02B50000)。
func BuildEudemonsPanelPacket() *Packet {
	return NewPacket(ActionIDEudemonsPanel, nil)
}

// BuildEudemonsSkinsPacket 构造查询幻兽已解锁皮肤列表封包 (0x02B50001)。
func BuildEudemonsSkinsPacket() *Packet {
	return NewPacket(ActionIDEudemonsSkins, nil)
}

// BuildEudemonsActivateMeridiansPacket 构造激活经脉封包 (0x02B50008)。
func BuildEudemonsActivateMeridiansPacket(meridiansID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(meridiansID)
	return NewPacket(ActionIDEudemonsActivateMeridians, w.Bytes())
}

// BuildEudemonsStoneFuncOpenPacket 构造查询灵枢宝位开启状态封包 (0x03700000)。
func BuildEudemonsStoneFuncOpenPacket() *Packet {
	return NewPacket(ActionIDEudemonsStoneFuncOpen, nil)
}

// BuildEudemonsStonePanelPacket 构造查询灵枢宝位面板封包 (0x03700001)。
func BuildEudemonsStonePanelPacket() *Packet {
	return NewPacket(ActionIDEudemonsStonePanel, nil)
}

// ParseEudemonsPanelResult 解析幻兽主面板 (693/0)。
func ParseEudemonsPanelResult(payload []byte) (*EudemonsPanel, error) {
	r := NewReader(payload)
	p := &EudemonsPanel{}
	var err error
	if p.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: failed to read eudemons result: %v", ErrInvalidPayload, err)
	}
	if p.Result != EudemonsResultSuccess {
		return p, nil
	}
	if p.SkinID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: failed to read skin_id: %v", ErrInvalidPayload, err)
	}
	if p.StoneMaxLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: failed to read stone_max_level: %v", ErrInvalidPayload, err)
	}
	meridianCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read meridians count: %v", ErrInvalidPayload, err)
	}
	p.Meridians = make([]EudemonsMeridian, 0, meridianCount)
	for i := 0; i < int(meridianCount); i++ {
		var m EudemonsMeridian
		if m.ID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read meridian[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if m.IsActive, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("%w: failed to read meridian[%d].is_active: %v", ErrInvalidPayload, i, err)
		}
		slotCount, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read meridian[%d].stone count: %v", ErrInvalidPayload, i, err)
		}
		m.GemSlots = make([]EudemonsGemSlot, 0, slotCount)
		for j := 0; j < int(slotCount); j++ {
			var g EudemonsGemSlot
			if g.PlayerGemID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read meridian[%d].gem[%d].player_gem_id: %v", ErrInvalidPayload, i, j, err)
			}
			if g.GemID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read meridian[%d].gem[%d].gem_id: %v", ErrInvalidPayload, i, j, err)
			}
			if g.GemStep, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read meridian[%d].gem[%d].gem_step: %v", ErrInvalidPayload, i, j, err)
			}
			if g.GridID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read meridian[%d].gem[%d].grid_id: %v", ErrInvalidPayload, i, j, err)
			}
			if g.NowExp, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read meridian[%d].gem[%d].now_exp: %v", ErrInvalidPayload, i, j, err)
			}
			m.GemSlots = append(m.GemSlots, g)
		}
		p.Meridians = append(p.Meridians, m)
	}
	if err = readIntPairList(r, &p.BeastSkill, "beast_skill"); err != nil {
		return nil, err
	}
	if err = readIntPairList(r, &p.PassiveSkill, "passive_skill"); err != nil {
		return nil, err
	}
	if err = readIntPairList(r, &p.GemExpList, "gem_exp_list"); err != nil {
		return nil, err
	}
	if p.TotalStoneStep, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: failed to read total_stone_step: %v", ErrInvalidPayload, err)
	}
	return p, nil
}

// ParseEudemonsSkinsResponse 解析幻兽已解锁皮肤列表 (693/1)。
func ParseEudemonsSkinsResponse(payload []byte) ([]EudemonsSkinEntry, error) {
	r := NewReader(payload)
	var pairs [][2]int32
	if err := readIntPairList(r, &pairs, "eudemons_skins"); err != nil {
		return nil, err
	}
	out := make([]EudemonsSkinEntry, len(pairs))
	for i, p := range pairs {
		out[i] = EudemonsSkinEntry{SkinID: p[0], GemID: p[1]}
	}
	return out, nil
}

// ParseEudemonsStoneFuncOpenResponse 解析灵枢宝位是否开启 (880/0)。
func ParseEudemonsStoneFuncOpenResponse(payload []byte) (bool, error) {
	r := NewReader(payload)
	v, err := r.ReadInt32()
	if err != nil {
		return false, fmt.Errorf("%w: failed to read eudemons stone is_func_open: %v", ErrInvalidPayload, err)
	}
	return v == 1, nil
}

// ParseEudemonsStonePanelResponse 解析灵枢宝位面板 (880/1)。
func ParseEudemonsStonePanelResponse(payload []byte) (*EudemonsStonePanel, error) {
	r := NewReader(payload)
	p := &EudemonsStonePanel{}
	var err error
	if p.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: failed to read eudemons stone result: %v", ErrInvalidPayload, err)
	}
	if p.Result != EudemonsResultSuccess {
		return p, nil
	}
	if p.TotalStep, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: failed to read eudemons stone total_step: %v", ErrInvalidPayload, err)
	}
	mCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read eudemons stone meridians count: %v", ErrInvalidPayload, err)
	}
	p.Meridians = make([]EudemonsStoneMeridian, 0, mCount)
	for i := 0; i < int(mCount); i++ {
		var m EudemonsStoneMeridian
		if m.ID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read stone meridian[%d].id: %v", ErrInvalidPayload, i, err)
		}
		sCount, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read stone meridian[%d].count: %v", ErrInvalidPayload, i, err)
		}
		m.StoneSlots = make([]EudemonsStoneSlot, 0, sCount)
		for j := 0; j < int(sCount); j++ {
			var s EudemonsStoneSlot
			if s.GridID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].grid_id: %v", ErrInvalidPayload, i, j, err)
			}
			if s.PlayerStoneID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].player_stone_id: %v", ErrInvalidPayload, i, j, err)
			}
			if s.StoneID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].stone_id: %v", ErrInvalidPayload, i, j, err)
			}
			if s.Step, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].step: %v", ErrInvalidPayload, i, j, err)
			}
			if s.AttrValue, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].attr_value: %v", ErrInvalidPayload, i, j, err)
			}
			if s.SkillLevel, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].skill_level: %v", ErrInvalidPayload, i, j, err)
			}
			if s.NowExp, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: failed to read stone[%d][%d].now_exp: %v", ErrInvalidPayload, i, j, err)
			}
			m.StoneSlots = append(m.StoneSlots, s)
		}
		p.Meridians = append(p.Meridians, m)
	}
	efCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read eudemons stone effect_list count: %v", ErrInvalidPayload, err)
	}
	p.EffectList = make([]EudemonsStoneEffectEntry, 0, efCount)
	for i := 0; i < int(efCount); i++ {
		var ef EudemonsStoneEffectEntry
		if ef.EffectTypeID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read effect[%d].type_id: %v", ErrInvalidPayload, i, err)
		}
		if ef.EffectID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read effect[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if ef.Level, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read effect[%d].level: %v", ErrInvalidPayload, i, err)
		}
		p.EffectList = append(p.EffectList, ef)
	}
	taCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read eudemons stone total_attr_list count: %v", ErrInvalidPayload, err)
	}
	p.TotalAttrList = make([]EudemonsStoneTotalAttr, 0, taCount)
	for i := 0; i < int(taCount); i++ {
		var ta EudemonsStoneTotalAttr
		if ta.StoneID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read total_attr[%d].stone_id: %v", ErrInvalidPayload, i, err)
		}
		if ta.TotalAttrValue, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read total_attr[%d].attr_value: %v", ErrInvalidPayload, i, err)
		}
		if ta.TotalSkillLevel, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read total_attr[%d].skill_level: %v", ErrInvalidPayload, i, err)
		}
		p.TotalAttrList = append(p.TotalAttrList, ta)
	}
	if err = readIntPairList(r, &p.StoneExpList, "stone_exp_list"); err != nil {
		return nil, err
	}
	return p, nil
}

func readIntPairList(r *Reader, dst *[][2]int32, name string) error {
	count, err := r.ReadUint16()
	if err != nil {
		return fmt.Errorf("%w: failed to read %s count: %v", ErrInvalidPayload, name, err)
	}
	*dst = make([][2]int32, 0, count)
	for i := 0; i < int(count); i++ {
		a, err := r.ReadInt32()
		if err != nil {
			return fmt.Errorf("%w: failed to read %s[%d].a: %v", ErrInvalidPayload, name, i, err)
		}
		b, err := r.ReadInt32()
		if err != nil {
			return fmt.Errorf("%w: failed to read %s[%d].b: %v", ErrInvalidPayload, name, i, err)
		}
		*dst = append(*dst, [2]int32{a, b})
	}
	return nil
}

// ParseEudemonsActionCode 解析单结果码动作。
func ParseEudemonsActionCode(payload []byte) (uint8, error) {
	if len(payload) == 0 {
		return 0, fmt.Errorf("%w: empty eudemons action result", ErrInvalidPayload)
	}
	return payload[0], nil
}

// BuildEudemonsPanelResultPacket 构造幻兽面板回包，供离线 mock 与单测使用。
func BuildEudemonsPanelResultPacket(p EudemonsPanel) *Packet {
	w := NewWriter()
	w.WriteUint8(p.Result)
	if p.Result == EudemonsResultSuccess {
		w.WriteInt32(p.SkinID)
		w.WriteInt32(p.StoneMaxLevel)
		w.WriteUint16(uint16(len(p.Meridians)))
		for _, m := range p.Meridians {
			w.WriteInt32(m.ID)
			w.WriteUint8(m.IsActive)
			w.WriteUint16(uint16(len(m.GemSlots)))
			for _, g := range m.GemSlots {
				w.WriteInt32(g.PlayerGemID)
				w.WriteInt32(g.GemID)
				w.WriteInt32(g.GemStep)
				w.WriteInt32(g.GridID)
				w.WriteInt32(g.NowExp)
			}
		}
		w.WriteUint16(uint16(len(p.BeastSkill)))
		for _, v := range p.BeastSkill {
			w.WriteInt32(v[0])
			w.WriteInt32(v[1])
		}
		w.WriteUint16(uint16(len(p.PassiveSkill)))
		for _, v := range p.PassiveSkill {
			w.WriteInt32(v[0])
			w.WriteInt32(v[1])
		}
		w.WriteUint16(uint16(len(p.GemExpList)))
		for _, v := range p.GemExpList {
			w.WriteInt32(v[0])
			w.WriteInt32(v[1])
		}
		w.WriteInt32(p.TotalStoneStep)
	}
	return NewPacket(ActionIDEudemonsPanel, w.Bytes())
}

// BuildEudemonsStonePanelResultPacket 构造灵枢宝位面板回包，供离线 mock 与单测使用。
func BuildEudemonsStonePanelResultPacket(p EudemonsStonePanel) *Packet {
	w := NewWriter()
	w.WriteUint8(p.Result)
	if p.Result == EudemonsResultSuccess {
		w.WriteInt32(p.TotalStep)
		w.WriteUint16(uint16(len(p.Meridians)))
		for _, m := range p.Meridians {
			w.WriteInt32(m.ID)
			w.WriteUint16(uint16(len(m.StoneSlots)))
			for _, s := range m.StoneSlots {
				w.WriteInt32(s.GridID)
				w.WriteInt32(s.PlayerStoneID)
				w.WriteInt32(s.StoneID)
				w.WriteInt32(s.Step)
				w.WriteInt32(s.AttrValue)
				w.WriteInt32(s.SkillLevel)
				w.WriteInt32(s.NowExp)
			}
		}
		w.WriteUint16(uint16(len(p.EffectList)))
		for _, ef := range p.EffectList {
			w.WriteInt32(ef.EffectTypeID)
			w.WriteInt32(ef.EffectID)
			w.WriteInt32(ef.Level)
		}
		w.WriteUint16(uint16(len(p.TotalAttrList)))
		for _, ta := range p.TotalAttrList {
			w.WriteInt32(ta.StoneID)
			w.WriteInt32(ta.TotalAttrValue)
			w.WriteInt32(ta.TotalSkillLevel)
		}
		w.WriteUint16(uint16(len(p.StoneExpList)))
		for _, v := range p.StoneExpList {
			w.WriteInt32(v[0])
			w.WriteInt32(v[1])
		}
	}
	return NewPacket(ActionIDEudemonsStonePanel, w.Bytes())
}

// BuildEudemonsActionCodePacket 构造单结果码回包，供离线 mock 与单测使用。
func BuildEudemonsActionCodePacket(actionID uint32, code uint8) *Packet {
	return NewPacket(actionID, []byte{code})
}
