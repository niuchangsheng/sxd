package protocol

import "testing"

func TestParseMagicArmsGetInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint8(1)     // awakening_status
	w.WriteInt32(12345) // scrap_count
	w.WriteUint16(2)    // 2 magic arms

	// Arm 0: equipped by player_role_id=2001, 太初3阶 (24), 100% smelt, 2 soul skills
	w.WriteInt32(9001)     // player_magic_arms_id
	w.WriteInt32(24)       // magic_arms_id = 太初3阶
	w.WriteInt64(5000000)  // health (int64)
	w.WriteInt32(12000)    // defense
	w.WriteInt32(34000)    // attack
	w.WriteInt32(11000)    // stunt_defense
	w.WriteInt32(36000)    // stunt_attack
	w.WriteInt32(25)       // critical -> 250
	w.WriteInt32(20)       // kill -> 200
	w.WriteInt32(15)       // protect -> 150
	w.WriteInt32(10)       // dodge -> 100
	w.WriteInt32(18)       // hit -> 180
	w.WriteInt32(12)       // block -> 120
	w.WriteInt32(14)       // break_critical -> 140
	w.WriteInt32(2001)     // player_role_id
	w.WriteInt32(100)      // addition (100%)
	w.WriteInt32(88888)    // score
	w.WriteInt32(5)        // fire_number
	w.WriteInt32(5000000)  // health_addition
	w.WriteInt32(12000)    // defense_addition
	w.WriteInt32(34000)    // attack_addition
	w.WriteInt32(11000)    // stunt_defense_addition
	w.WriteInt32(36000)    // stunt_attack_addition
	w.WriteInt32(251)      // critical_addition -> ceil(251/10)=26
	w.WriteInt32(200)      // kill_addition -> 20
	w.WriteInt32(150)      // protect_addition -> 15
	w.WriteInt32(100)      // dodge_addition -> 10
	w.WriteInt32(180)      // hit_addition -> 18
	w.WriteInt32(120)      // block_addition -> 12
	w.WriteInt32(140)      // break_critical_addition -> 14
	w.WriteUint16(2)       // 2 soul skills
	w.WriteInt8(1)
	w.WriteInt32(1)
	w.WriteInt8(2)
	w.WriteInt32(48)

	// Arm 1: unequipped
	w.WriteInt32(9002)
	w.WriteInt32(1)
	w.WriteInt64(1000)
	for i := 0; i < 27; i++ {
		w.WriteInt32(0)
	}
	w.WriteUint16(0)

	w.WriteUint8(0) // is_op_act_magic_arms_addtion

	resp, err := ParseMagicArmsGetInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseMagicArmsGetInfoResponse error: %v", err)
	}
	if resp.AwakeningStatus != 1 || resp.ScrapCount != 12345 || len(resp.MagicArms) != 2 {
		t.Fatalf("unexpected header: %+v", resp)
	}
	arm := resp.FindByPlayerRoleID(2001)
	if arm == nil {
		t.Fatalf("expected arm for player_role_id=2001")
	}
	if arm.MagicArmsID != 24 || arm.Health != 5000000 || arm.Addition != 100 || len(arm.SoulSkills) != 2 {
		t.Fatalf("unexpected arm: %+v", arm)
	}
	if st, ok := MagicArmStagesByID[arm.MagicArmsID]; !ok || st.StageName != "太初3阶" {
		t.Fatalf("unexpected stage meta: %+v (ok=%v)", st, ok)
	}
	if MagicArmCeilDiv10(arm.CriticalAddition) != 26 || MagicArmCeilDiv10(200) != 20 || MagicArmCeilDiv10(0) != 0 {
		t.Fatalf("unexpected MagicArmCeilDiv10")
	}
	if MagicArmSoulSkillGridCount(24) != 9 || MagicArmSoulSkillGridCount(1) != 2 {
		t.Fatalf("unexpected grid count")
	}
	if len(MagicArmSmeltSkills) != 6 {
		t.Fatalf("expected 6 smelt skills, got %d", len(MagicArmSmeltSkills))
	}
	if _, ok := MagicArmSoulSkillsByID[1]; !ok {
		t.Fatalf("missing soul skill 1")
	}
}
