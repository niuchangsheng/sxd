package protocol

// 结缘面板协议 (Mod_LinkFate_Base, Module 232 Action 0 -> 0x00E80000 get_link_fate_info)。

const (
	ActionIDLinkFateInfo uint32 = 0x00E80000 // 232/0

	LinkFateDeploy   uint8 = 0
	LinkFateNoDeploy uint8 = 1
	LinkFateReplace  uint8 = 2
	LinkFateUnlock   uint8 = 3
	LinkFateLock     uint8 = 4
)

type LinkFateRole struct {
	PlayerRoleID int32
	RoleID       int16
	Position     int8
	IsDeploy     uint8
	SuitEquipID  int16
}

type LinkFateStone struct {
	PlayerStoneID  int32
	ItemID         int16
	GridID         int32
	Level          int8
	Experience     int32
	SupernaturalID int16
	Health         int64 // 原始值，显示需 * 0.01
	Attack         int32 // 原始值，显示需 * 0.01
	Defense        int32
	StuntAttack    int32
	StuntDefense   int32
	MagicAttack    int32
	MagicDefense   int32
	Hit            int32 // 原始值，显示需 * 0.1
	Block          int32
	Dodge          int32
	Critical       int32
	BreakBlock     int32
	BreakCritical  int32
	Kill           int32
	Protect        int32
	AdvancedFlag   int16 // 0=当前装备缘石, !=0=进阶永久吸收缘石
}

type LinkFateDish struct {
	DishID         int8 // 1=伏羲, 2=女娲, 3=神农, 5=轩辕
	Roles          []LinkFateRole
	EquipStones    []LinkFateStone
	AdvancedStones []LinkFateStone
	AdvancedFlag   int16 // 0=未进阶, 10=已进阶
	AdvancedLevel  int16 // 当前启用的结缘技能阶位: 0=一阶, 10=二阶
}

type LinkFateInfo struct {
	PVELevel            int16
	Dishes              []LinkFateDish
	SpecialLockFlag     uint8 // 3=UNLOCK, 4=LOCK
	SpecialUnlockTokens int16 // 轩辕氏信物数量
}

// BuildLinkFateInfoPacket 构造 232/0 结缘面板只读查询封包。
func BuildLinkFateInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDLinkFateInfo, nil)
}

// ParseLinkFateInfoResponse 解析 232/0 (Mod_LinkFate_Base.get_link_fate_info) 回包。
func ParseLinkFateInfoResponse(payload []byte) (*LinkFateInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &LinkFateInfo{}
	var err error
	if info.PVELevel, err = r.ReadInt16(); err != nil {
		return nil, err
	}
	dc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info.Dishes = make([]LinkFateDish, 0, int(dc))
	for i := 0; i < int(dc); i++ {
		var d LinkFateDish
		did, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		d.DishID = int8(did)

		rc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		d.Roles = make([]LinkFateRole, 0, int(rc))
		for j := 0; j < int(rc); j++ {
			var role LinkFateRole
			if role.PlayerRoleID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if role.RoleID, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			pos, err := r.ReadUint8()
			if err != nil {
				return nil, err
			}
			role.Position = int8(pos)
			if role.IsDeploy, err = r.ReadUint8(); err != nil {
				return nil, err
			}
			if role.SuitEquipID, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			d.Roles = append(d.Roles, role)
		}

		sc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		for j := 0; j < int(sc); j++ {
			var st LinkFateStone
			if st.PlayerStoneID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.ItemID, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			if st.GridID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			lv, err := r.ReadUint8()
			if err != nil {
				return nil, err
			}
			st.Level = int8(lv)
			if st.Experience, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.SupernaturalID, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			if st.Health, err = r.ReadInt64(); err != nil {
				return nil, err
			}
			if st.Attack, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Defense, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.StuntAttack, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.StuntDefense, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.MagicAttack, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.MagicDefense, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Hit, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Block, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Dodge, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Critical, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.BreakBlock, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.BreakCritical, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Kill, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.Protect, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if st.AdvancedFlag, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			if st.AdvancedFlag == 0 {
				d.EquipStones = append(d.EquipStones, st)
			} else {
				d.AdvancedStones = append(d.AdvancedStones, st)
			}
		}

		if d.AdvancedFlag, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if d.AdvancedLevel, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		info.Dishes = append(info.Dishes, d)
	}
	if info.SpecialLockFlag, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if info.SpecialUnlockTokens, err = r.ReadInt16(); err != nil {
		return nil, err
	}
	return info, nil
}
