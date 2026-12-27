package protocol

import "fmt"

// Mod_PartnerSoul_Base (Mod 322 / 0x0142) 附灵轮盘 & Mod_PartnerSoulArray_Base (Mod 804 / 0x0324) 附灵卦阵 只读协议。
const (
	ActionIDPartnerSoulTurntableInfo uint32 = 0x01420000 // 322/0 get_fight_turntable_info
	ActionIDPartnerSoulPackageInfo   uint32 = 0x01420004 // 322/4 get_package_info
	ActionIDPartnerSoulArrayPanel    uint32 = 0x03240005 // 804/5 array_panel_info
)

// PartnerSoulTurntableSlot 表示 322/0 单个附灵轮盘格子（1..5 一阶轮盘，6..8 二阶轮盘）。
type PartnerSoulTurntableSlot struct {
	TurntableID         int8
	IsUnlock            int8
	FuShiSkill2IsUnlock int8
	RoleID              int32
	RoleLevel           int32
	RoleStuntID         int32
	HermitObjectSkillID int32
}

// PartnerSoulTurntableResp 表示 322/0 get_fight_turntable_info 响应。
type PartnerSoulTurntableResp struct {
	MissionLevel       int32
	BranchMissionLevel []int32
	ZiQi               int32
	Slots              []PartnerSoulTurntableSlot
}

// PartnerSoulRuneEntry 表示 322/4 get_package_info 中单颗符石（含装备在轮盘上及背包中）。
type PartnerSoulRuneEntry struct {
	PlayerFuShiID int32
	FuShiID       int32
	GridID        int32 // 1..8 / 11..18 表示装备在对应轮盘槽，>=100 或其它表示背包
	Level         int32
	Exp           int32
	UnlockLevel   int32
	SkillID       int32
}

// PartnerSoulArraySlot 表示 804/5 array_info 中单个附灵卦阵格子（1..8 乾/坎/艮/震/巽/离/坤/兑）。
type PartnerSoulArraySlot struct {
	ArrayID             int32
	IsUnlock            int32
	RoleID              int32
	RoleLevel           int32
	StuntID             int32
	HermitObjectSkillID int32
}

// PartnerSoulFuJingEntry 表示 804/5 fu_jing_info 中单颗符晶（grid_id < 100 表示装备在卦阵上）。
type PartnerSoulFuJingEntry struct {
	PlayerFuJingID int32
	FuJingID       int32
	Level          int32
	SkillID1       int32
	SkillLevel1    int32
	SkillID2       int32
	SkillLevel2    int32
	GridID         int32
}

// PartnerSoulArrayPanelResp 表示 804/5 array_panel_info 响应。
type PartnerSoulArrayPanelResp struct {
	Result     uint8
	ArraySlots []PartnerSoulArraySlot
	FuJings    []PartnerSoulFuJingEntry
	ItemNum    int32
}

// BuildPartnerSoulTurntableInfoPacket 构造 322/0 附灵轮盘查询包。
func BuildPartnerSoulTurntableInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPartnerSoulTurntableInfo, nil)
}

// BuildPartnerSoulPackageInfoPacket 构造 322/4 符石列表查询包。
func BuildPartnerSoulPackageInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPartnerSoulPackageInfo, nil)
}

// BuildPartnerSoulArrayPanelPacket 构造 804/5 附灵卦阵面板查询包。
func BuildPartnerSoulArrayPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPartnerSoulArrayPanel, nil)
}

// ParsePartnerSoulTurntableInfoResponse 解析 322/0 回包。
// Wire: [Int(mission_level), [[Int(branch_lv)]], Int(ziqi),
//        [[Byte(turntable_id), Byte(is_unlock), Byte(fu_shi_skill2_is_unlock),
//          Int(role_id), Int(role_level), Int(role_stunt_id), Int(hermit_object_skill_id)]]]
func ParsePartnerSoulTurntableInfoResponse(payload []byte) (*PartnerSoulTurntableResp, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &PartnerSoulTurntableResp{}
	var err error
	if out.MissionLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("partner_soul 322/0 mission_level: %w", err)
	}
	brLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("partner_soul 322/0 branch len: %w", err)
	}
	out.BranchMissionLevel = make([]int32, 0, brLen)
	for i := 0; i < int(brLen); i++ {
		v, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 branch[%d]: %w", i, err)
		}
		out.BranchMissionLevel = append(out.BranchMissionLevel, v)
	}
	if out.ZiQi, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("partner_soul 322/0 ziqi: %w", err)
	}
	slotLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("partner_soul 322/0 slots len: %w", err)
	}
	out.Slots = make([]PartnerSoulTurntableSlot, 0, slotLen)
	for i := 0; i < int(slotLen); i++ {
		var s PartnerSoulTurntableSlot
		if s.TurntableID, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] id: %w", i, err)
		}
		if s.IsUnlock, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] is_unlock: %w", i, err)
		}
		if s.FuShiSkill2IsUnlock, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] skill2_unlock: %w", i, err)
		}
		if s.RoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] role_id: %w", i, err)
		}
		if s.RoleLevel, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] role_level: %w", i, err)
		}
		if s.RoleStuntID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] stunt_id: %w", i, err)
		}
		if s.HermitObjectSkillID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("partner_soul 322/0 slot[%d] hermit_skill: %w", i, err)
		}
		out.Slots = append(out.Slots, s)
	}
	return out, nil
}

// ParsePartnerSoulPackageInfoResponse 解析 322/4 符石列表回包。
// Wire: [[[Int(player_fu_shi_id), Int(fu_shi_id), Int(grid_id), Int(level), Int(exp), Int(unlock_level), Int(skill_id)]]]
func ParsePartnerSoulPackageInfoResponse(payload []byte) ([]PartnerSoulRuneEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("partner_soul 322/4 len: %w", err)
	}
	out := make([]PartnerSoulRuneEntry, 0, n)
	for i := 0; i < int(n); i++ {
		var e PartnerSoulRuneEntry
		for fi, dst := range []*int32{
			&e.PlayerFuShiID, &e.FuShiID, &e.GridID,
			&e.Level, &e.Exp, &e.UnlockLevel, &e.SkillID,
		} {
			if *dst, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("partner_soul 322/4[%d] field#%d: %w", i, fi, err)
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// ParsePartnerSoulArrayPanelResponse 解析 804/5 附灵卦阵面板回包。
// Wire: [UByte(result), [[Int×6 array_info]], [[Int×8 fu_jing_info]], Int(item_num)]
func ParsePartnerSoulArrayPanelResponse(payload []byte) (*PartnerSoulArrayPanelResp, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &PartnerSoulArrayPanelResp{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("partner_soul_array 804/5 result: %w", err)
	}
	if r.Remaining() < 2 {
		return out, nil
	}
	aLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("partner_soul_array 804/5 array_info len: %w", err)
	}
	out.ArraySlots = make([]PartnerSoulArraySlot, 0, aLen)
	for i := 0; i < int(aLen); i++ {
		var s PartnerSoulArraySlot
		for fi, dst := range []*int32{
			&s.ArrayID, &s.IsUnlock, &s.RoleID, &s.RoleLevel, &s.StuntID, &s.HermitObjectSkillID,
		} {
			if *dst, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("partner_soul_array 804/5 array[%d] f#%d: %w", i, fi, err)
			}
		}
		out.ArraySlots = append(out.ArraySlots, s)
	}
	fjLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("partner_soul_array 804/5 fu_jing_info len: %w", err)
	}
	out.FuJings = make([]PartnerSoulFuJingEntry, 0, fjLen)
	for i := 0; i < int(fjLen); i++ {
		var fj PartnerSoulFuJingEntry
		for fi, dst := range []*int32{
			&fj.PlayerFuJingID, &fj.FuJingID, &fj.Level,
			&fj.SkillID1, &fj.SkillLevel1, &fj.SkillID2, &fj.SkillLevel2, &fj.GridID,
		} {
			if *dst, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("partner_soul_array 804/5 fujing[%d] f#%d: %w", i, fi, err)
			}
		}
		out.FuJings = append(out.FuJings, fj)
	}
	if r.Remaining() >= 4 {
		out.ItemNum, _ = r.ReadInt32()
	}
	return out, nil
}

// FormatPartnerSoulEffect 格式化符石/符晶的效果（主属性 + 战法属性继承）。
func FormatPartnerSoulEffect(attrID, attrVal, warVal int32) string {
	attrName := PartnerSoulRuneAttrNames[attrID]
	if attrName == "" {
		attrName = fmt.Sprintf("属性#%d", attrID)
	}
	var mainPart string
	if attrVal > 0 {
		if attrID == 4 { // 气势回复为固定数值
			mainPart = fmt.Sprintf("%s +%d", attrName, attrVal)
		} else {
			mainPart = fmt.Sprintf("%s +%d%%", attrName, attrVal)
		}
	}
	if warVal > 0 {
		warPart := fmt.Sprintf("战法继承 %d%%", warVal)
		if mainPart != "" {
			return mainPart + " · " + warPart
		}
		return warPart
	}
	return mainPart
}
