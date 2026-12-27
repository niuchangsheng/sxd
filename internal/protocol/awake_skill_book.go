package protocol

import "fmt"

// Mod_Awake_Base (Mod 199 / 0x00C7) 主角觉醒 / 二次觉醒 / 觉醒继承 / 护法觉醒 只读查询协议。
const (
	ActionIDAwakeSkillBookInfo uint32 = 0x00C70000 // 199/0 player_skill_book_info
	ActionIDAwakeInfoList      uint32 = 0x00C70021 // 199/33 awake_info_list

	// Mod_Awake_Base 布尔标志位：YES=0 表示是/已激活/已启用，NO=1 表示否。
	AwakeFlagYes uint8 = 0
	AwakeFlagNo  uint8 = 1
)

// AwakeEquippedBook 表示 199/0 中单本已装配的觉醒技能书（主角觉醒/二次觉醒/觉醒继承/护法觉醒共用结构）。
type AwakeEquippedBook struct {
	PlayerAwakeID int32
	ItemID        int16
	GridID        int16
	Level         int16
	ResolvePrice  int32
	Number        int16
	SkillIDs      []int32
}

// AwakeExtraEffectEntry 表示 199/0 中单条二次觉醒额外效果状态。
type AwakeExtraEffectEntry struct {
	ExtraEffectID int32
	IsActive      uint8
	IsUse         uint8
	CostType      uint8
	CostNum       int32
}

// AwakeProtectorRoleEntry 表示 199/0 role_list 中单条护法伙伴槽位。
type AwakeProtectorRoleEntry struct {
	GridID    int32
	RoleID    int32
	RoleLevel int32
}

// AwakeSoulAttrEntry 表示 199/0 add_attr_list 中单条护法神魂属性加成。
type AwakeSoulAttrEntry struct {
	AttrID int32
	Value  int32
}

// AwakeSkillBookInfoResp 表示 199/0 player_skill_book_info 完整响应。
type AwakeSkillBookInfoResp struct {
	OpenGridNumber        int8
	EquipSkillBooks       []AwakeEquippedBook
	TriggerProb           int32
	ExtraEffects          []AwakeExtraEffectEntry
	InheritStatus         uint8 // 5 (AwakeResultSuccess) 表示已开启觉醒继承
	InheritOpenGridNumber int8
	InheritSkillBooks     []AwakeEquippedBook
	AwakePoint            int32
	AwakePointLimit       int32
	RoleSkillBooks        []AwakeEquippedBook
	RoleList              []AwakeProtectorRoleEntry
	SoulLevel             int32
	SoulAdvanced          int32
	SoulAddAttrs          []AwakeSoulAttrEntry
}

// BuildAwakeSkillBookInfoPacket 构造 199/0 (Mod_Awake_Base.player_skill_book_info) 只读查询包。
func BuildAwakeSkillBookInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDAwakeSkillBookInfo, nil)
}

func readAwakeBookList(r *Reader, tag string) ([]AwakeEquippedBook, error) {
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("awake 199/0 %s len: %w", tag, err)
	}
	out := make([]AwakeEquippedBook, 0, n)
	for i := 0; i < int(n); i++ {
		var b AwakeEquippedBook
		if b.PlayerAwakeID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] player_awake_id: %w", tag, i, err)
		}
		if b.ItemID, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] item_id: %w", tag, i, err)
		}
		if b.GridID, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] grid_id: %w", tag, i, err)
		}
		if b.Level, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] level: %w", tag, i, err)
		}
		if b.ResolvePrice, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] resolve_price: %w", tag, i, err)
		}
		if b.Number, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] number: %w", tag, i, err)
		}
		skLen, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("awake 199/0 %s[%d] skill_list len: %w", tag, i, err)
		}
		if skLen > 0 {
			b.SkillIDs = make([]int32, 0, skLen)
			for j := 0; j < int(skLen); j++ {
				sid, err := r.ReadInt32()
				if err != nil {
					return nil, fmt.Errorf("awake 199/0 %s[%d] skill[%d]: %w", tag, i, j, err)
				}
				b.SkillIDs = append(b.SkillIDs, sid)
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// ParseAwakeSkillBookInfoResponse 解析 199/0 player_skill_book_info 响应。
func ParseAwakeSkillBookInfoResponse(payload []byte) (*AwakeSkillBookInfoResp, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &AwakeSkillBookInfoResp{}
	var err error

	if out.OpenGridNumber, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("awake 199/0 open_grid_number: %w", err)
	}
	if out.EquipSkillBooks, err = readAwakeBookList(r, "equip_skill_book_info"); err != nil {
		return nil, err
	}
	if out.TriggerProb, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("awake 199/0 trigger_prob: %w", err)
	}

	effLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("awake 199/0 extra_effect_list len: %w", err)
	}
	out.ExtraEffects = make([]AwakeExtraEffectEntry, 0, effLen)
	for i := 0; i < int(effLen); i++ {
		var ef AwakeExtraEffectEntry
		if ef.ExtraEffectID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 extra_effect[%d] id: %w", i, err)
		}
		if ef.IsActive, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("awake 199/0 extra_effect[%d] is_active: %w", i, err)
		}
		if ef.IsUse, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("awake 199/0 extra_effect[%d] is_use: %w", i, err)
		}
		if ef.CostType, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("awake 199/0 extra_effect[%d] cost_type: %w", i, err)
		}
		if ef.CostNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 extra_effect[%d] cost_num: %w", i, err)
		}
		out.ExtraEffects = append(out.ExtraEffects, ef)
	}

	if out.InheritStatus, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("awake 199/0 inherit_status: %w", err)
	}
	if out.InheritOpenGridNumber, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("awake 199/0 inherit_open_grid_number: %w", err)
	}
	if out.InheritSkillBooks, err = readAwakeBookList(r, "inherit_skill_book_info"); err != nil {
		return nil, err
	}
	if out.AwakePoint, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("awake 199/0 awake_point: %w", err)
	}
	if out.AwakePointLimit, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("awake 199/0 awake_point_limit: %w", err)
	}
	if out.RoleSkillBooks, err = readAwakeBookList(r, "role_skill_book_info"); err != nil {
		return nil, err
	}

	roleLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("awake 199/0 role_list len: %w", err)
	}
	out.RoleList = make([]AwakeProtectorRoleEntry, 0, roleLen)
	for i := 0; i < int(roleLen); i++ {
		var rl AwakeProtectorRoleEntry
		if rl.GridID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 role_list[%d] grid_id: %w", i, err)
		}
		if rl.RoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 role_list[%d] role_id: %w", i, err)
		}
		if rl.RoleLevel, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 role_list[%d] role_level: %w", i, err)
		}
		out.RoleList = append(out.RoleList, rl)
	}

	if out.SoulLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("awake 199/0 soul_level: %w", err)
	}
	if out.SoulAdvanced, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("awake 199/0 soul_advanced: %w", err)
	}

	attrLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("awake 199/0 add_attr_list len: %w", err)
	}
	out.SoulAddAttrs = make([]AwakeSoulAttrEntry, 0, attrLen)
	for i := 0; i < int(attrLen); i++ {
		var at AwakeSoulAttrEntry
		if at.AttrID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 add_attr[%d] attr_id: %w", i, err)
		}
		if at.Value, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("awake 199/0 add_attr[%d] value: %w", i, err)
		}
		out.SoulAddAttrs = append(out.SoulAddAttrs, at)
	}
	return out, nil
}
