package protocol

import "testing"

func TestParseArmorRefineInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint8(11) // armor_refine_level (11星)
	// skill_list: 4 skills
	w.WriteUint16(4)
	w.WriteUint8(1); w.WriteUint8(3); w.WriteUint8(13)
	w.WriteUint8(2); w.WriteUint8(3); w.WriteUint8(15)
	w.WriteUint8(3); w.WriteUint8(3); w.WriteUint8(14)
	w.WriteUint8(4); w.WriteUint8(2); w.WriteUint8(12)
	// role_list: 2 roles
	w.WriteUint16(2)
	w.WriteInt32(204); w.WriteUint8(18)
	w.WriteInt32(594); w.WriteUint8(15)
	// stones
	w.WriteInt32(496)
	w.WriteInt32(500)
	// stages: 3 stages (stage 1 active)
	w.WriteUint16(3)
	w.WriteInt32(1); w.WriteUint8(1)
	w.WriteInt32(2); w.WriteUint8(0)
	w.WriteInt32(3); w.WriteUint8(0)

	info, err := ParseArmorRefineInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseArmorRefineInfoResponse err = %v", err)
	}
	if info.Level != 11 {
		t.Fatalf("Level = %d, want 11", info.Level)
	}
	if len(info.Skills) != 4 || info.Skills[0].SkillID != 1 || info.Skills[0].Level != 3 || info.Skills[0].RequireArmorRefineLevel != 13 {
		t.Fatalf("Skills = %+v", info.Skills)
	}
	if len(info.Roles) != 2 || info.Roles[0].RoleID != 204 || info.Roles[0].ArmorNum != 18 || info.RoleLevels[594] != 15 {
		t.Fatalf("Roles = %+v, RoleLevels = %+v", info.Roles, info.RoleLevels)
	}
	if info.RefineStoneNum != 496 || info.NeedRefineStoneNum != 500 {
		t.Fatalf("Stones = %d/%d", info.RefineStoneNum, info.NeedRefineStoneNum)
	}
	if info.ActiveStageCount != 1 || len(info.Stages) != 3 || !info.Stages[0].IsActive || info.Stages[1].IsActive {
		t.Fatalf("Stages = %+v, ActiveStageCount = %d", info.Stages, info.ActiveStageCount)
	}
	if got := ArmorRefineSkillName(4); got != "绝对伤害减免" {
		t.Fatalf("ArmorRefineSkillName(4) = %q", got)
	}
	if meta, ok := LookupArmorRefineSkillLevel(1, 3); !ok || meta.Desc != "每片神甲增加3%免伤，所有角色增加2片初始神甲" {
		t.Fatalf("LookupArmorRefineSkillLevel(1,3) = %+v, %v", meta, ok)
	}
	if st, ok := LookupArmorRefineStage(1); !ok || st.Name != "一阶效果" {
		t.Fatalf("LookupArmorRefineStage(1) = %+v, %v", st, ok)
	}
}
