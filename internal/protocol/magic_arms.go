package protocol

import "fmt"

// Mod_MagicArms_Base (Mod 131 / 0x0083) 只读查询协议。
const (
	ModuleMagicArms uint16 = 131

	ActionMagicArmsGetInfo uint16 = 3

	ActionIDMagicArmsGetInfo uint32 = uint32(ModuleMagicArms)<<16 | uint32(ActionMagicArmsGetInfo)
)

// MagicArmSoulSkillSlot 表示神兵单个已镶嵌魂技槽位。
type MagicArmSoulSkillSlot struct {
	GridID      int8  // 槽位编号（1..9）
	SoulSkillID int32 // 魂技 ID（对应 MagicArmSoulSkillsByID）
}

// MagicArmRecord 表示 131/3 get_magic_arms_info 返回的单把神兵完整状态。
type MagicArmRecord struct {
	PlayerMagicArmsID int32
	MagicArmsID       int32
	Health            int64 // LongUtil (8 bytes)
	Defense           int32
	Attack            int32
	StuntDefense      int32
	StuntAttack       int32
	Critical          int32 // 展示值 = Critical * 10
	Kill              int32 // 展示值 = Kill * 10
	Protect           int32 // 展示值 = Protect * 10
	Dodge             int32 // 展示值 = Dodge * 10
	Hit               int32 // 展示值 = Hit * 10
	Block             int32 // 展示值 = Block * 10
	BreakCritical     int32 // 展示值 = BreakCritical * 10
	PlayerRoleID      int32 // 装备该神兵的角色 ID（0 表示在神兵背包未装备）
	Addition          int32 // 冶炼加成百分比（0..100）
	Score             int32
	FireNumber        int32

	HealthAddition        int32
	DefenseAddition       int32
	AttackAddition        int32
	StuntDefenseAddition  int32
	StuntAttackAddition   int32
	CriticalAddition      int32 // 展示值 = ceil(CriticalAddition / 10)
	KillAddition          int32 // 展示值 = ceil(KillAddition / 10)
	ProtectAddition       int32 // 展示值 = ceil(ProtectAddition / 10)
	DodgeAddition         int32 // 展示值 = ceil(DodgeAddition / 10)
	HitAddition           int32 // 展示值 = ceil(HitAddition / 10)
	BlockAddition         int32 // 展示值 = ceil(BlockAddition / 10)
	BreakCriticalAddition int32 // 展示值 = ceil(BreakCriticalAddition / 10)

	SoulSkills []MagicArmSoulSkillSlot
}

// MagicArmsGetInfoResp 表示 131/3 get_magic_arms_info 响应。
type MagicArmsGetInfoResp struct {
	AwakeningStatus uint8
	ScrapCount      int32
	MagicArms       []MagicArmRecord
	IsOpActAddition uint8
}

// BuildMagicArmsGetInfoPacket 构造 131/3 (Mod_MagicArms_Base.get_magic_arms_info) 只读查询包。
func BuildMagicArmsGetInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDMagicArmsGetInfo, nil)
}

// ParseMagicArmsGetInfoResponse 解析 131/3 get_magic_arms_info 响应。
// Wire schema (Main.swf Mod_MagicArms_Base.get_magic_arms_info):
// [UByte(awakening_status), Int(scrap_count),
//  [[Int(player_magic_arms_id), Int(magic_arms_id), Long(health),
//    Int(defense), Int(attack), Int(stunt_defense), Int(stunt_attack),
//    Int(critical), Int(kill), Int(protect), Int(dodge), Int(hit), Int(block), Int(break_critical),
//    Int(player_role_id), Int(addition), Int(score), Int(fire_number),
//    Int(health_addition), Int(defense_addition), Int(attack_addition),
//    Int(stunt_defense_addition), Int(stunt_attack_addition),
//    Int(critical_addition), Int(kill_addition), Int(protect_addition),
//    Int(dodge_addition), Int(hit_addition), Int(block_addition), Int(break_critical_addition),
//    [[Byte(grid_id), Int(soul_skill_id)]]]],
//  UByte(is_op_act_magic_arms_addtion)]
func ParseMagicArmsGetInfoResponse(payload []byte) (*MagicArmsGetInfoResp, error) {
	r := NewReader(payload)
	awakeningStatus, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("magic_arms 131/3 awakening_status: %w", err)
	}
	scrapCount, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("magic_arms 131/3 scrap_count: %w", err)
	}
	listLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("magic_arms 131/3 list len: %w", err)
	}
	arms := make([]MagicArmRecord, 0, listLen)
	for i := 0; i < int(listLen); i++ {
		var rec MagicArmRecord
		if rec.PlayerMagicArmsID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("magic_arms 131/3[%d] player_magic_arms_id: %w", i, err)
		}
		if rec.MagicArmsID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("magic_arms 131/3[%d] magic_arms_id: %w", i, err)
		}
		if rec.Health, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("magic_arms 131/3[%d] health: %w", i, err)
		}
		intFields := []*int32{
			&rec.Defense, &rec.Attack, &rec.StuntDefense, &rec.StuntAttack,
			&rec.Critical, &rec.Kill, &rec.Protect, &rec.Dodge, &rec.Hit, &rec.Block, &rec.BreakCritical,
			&rec.PlayerRoleID, &rec.Addition, &rec.Score, &rec.FireNumber,
			&rec.HealthAddition, &rec.DefenseAddition, &rec.AttackAddition,
			&rec.StuntDefenseAddition, &rec.StuntAttackAddition,
			&rec.CriticalAddition, &rec.KillAddition, &rec.ProtectAddition,
			&rec.DodgeAddition, &rec.HitAddition, &rec.BlockAddition, &rec.BreakCriticalAddition,
		}
		for fi, dst := range intFields {
			if *dst, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("magic_arms 131/3[%d] field#%d: %w", i, fi+3, err)
			}
		}
		skillLen, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("magic_arms 131/3[%d] soul_skill_list len: %w", i, err)
		}
		if skillLen > 0 {
			rec.SoulSkills = make([]MagicArmSoulSkillSlot, 0, skillLen)
			for si := 0; si < int(skillLen); si++ {
				gid, err := r.ReadInt8()
				if err != nil {
					return nil, fmt.Errorf("magic_arms 131/3[%d] soul_skill[%d] grid_id: %w", i, si, err)
				}
				sid, err := r.ReadInt32()
				if err != nil {
					return nil, fmt.Errorf("magic_arms 131/3[%d] soul_skill[%d] soul_skill_id: %w", i, si, err)
				}
				rec.SoulSkills = append(rec.SoulSkills, MagicArmSoulSkillSlot{
					GridID:      gid,
					SoulSkillID: sid,
				})
			}
		}
		arms = append(arms, rec)
	}
	isOpAct, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("magic_arms 131/3 is_op_act_magic_arms_addtion: %w", err)
	}
	return &MagicArmsGetInfoResp{
		AwakeningStatus: awakeningStatus,
		ScrapCount:      scrapCount,
		MagicArms:       arms,
		IsOpActAddition: isOpAct,
	}, nil
}

// FindByPlayerRoleID 返回指定角色装备的神兵记录（若未装备则返回 nil）。
func (resp *MagicArmsGetInfoResp) FindByPlayerRoleID(playerRoleID int32) *MagicArmRecord {
	if resp == nil || playerRoleID <= 0 {
		return nil
	}
	for i := range resp.MagicArms {
		if resp.MagicArms[i].PlayerRoleID == playerRoleID {
			return &resp.MagicArms[i]
		}
	}
	return nil
}

// MagicArmCeilDiv10 按官方 MagicArmsEquipt / MagicArmsUpgrade 规则计算 Math.ceil(val / 10)。
func MagicArmCeilDiv10(v int32) int32 {
	if v <= 0 {
		return 0
	}
	return (v + 9) / 10
}
