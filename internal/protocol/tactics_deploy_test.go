package protocol

import "testing"

func TestParseTacticsDeployInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteInt16(18) // cur_tactics_deploy_id (偃月阵)
	w.WriteUint16(2) // 2 deploys
	// deploy 1: unlocked
	w.WriteInt16(18)
	w.WriteUint8(TacticsFlagNo) // unlocked
	w.WriteUint8(3)             // 三手
	w.WriteInt32(12)            // point_num
	w.WriteUint16(2)            // 2 additions
	w.WriteInt32(1)
	w.WriteInt32(1)
	w.WriteInt32(20)
	w.WriteInt32(4)
	w.WriteInt32(4)
	w.WriteInt32(10)
	w.WriteInt32(86) // skill_id
	w.WriteInt32(0)  // grade
	// deploy 2: locked
	w.WriteInt16(9)
	w.WriteUint8(TacticsFlagYes) // locked
	w.WriteUint8(0)
	w.WriteInt32(0)
	w.WriteUint16(0)
	w.WriteInt32(0)
	w.WriteInt32(1)
	// all_att_add_percent
	w.WriteInt32(15)
	// assist_tactics_deploy: 2 grids
	w.WriteUint16(2)
	w.WriteInt32(9)
	w.WriteInt32(1)
	w.WriteUint8(TacticsFlagNo)
	w.WriteUint8(1)
	w.WriteInt32(1)
	w.WriteInt32(0)
	w.WriteInt32(2)
	w.WriteUint8(TacticsFlagYes)
	w.WriteUint8(0)
	w.WriteInt32(0)

	info, err := ParseTacticsDeployInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseTacticsDeployInfoResponse err = %v", err)
	}
	if info.CurDeployID != 18 || info.AllAttAddPercent != 15 {
		t.Fatalf("CurDeployID=%d AllAttAddPercent=%d", info.CurDeployID, info.AllAttAddPercent)
	}
	if len(info.Deploys) != 2 || info.Deploys[0].IsLocked || !info.Deploys[1].IsLocked {
		t.Fatalf("Deploys lock parse wrong: %+v", info.Deploys)
	}
	if info.Deploys[0].EyeSeq != 3 || len(info.Deploys[0].AdditionList) != 2 {
		t.Fatalf("Deploy[0] = %+v", info.Deploys[0])
	}
	if len(info.Assists) != 2 || info.Assists[0].IsLocked || info.Assists[0].EyeSeq != 1 || !info.Assists[1].IsLocked {
		t.Fatalf("Assists = %+v", info.Assists)
	}
	// Check FormatTacticsAddon:
	// id=1: add_type=27 (hurt_reduce), add_value=5, per_value=5 -> 5 + 0.5*20 = 15 -> 受到伤害 -15%
	if got := FormatTacticsAddon(1, 20); got != "受到伤害 -15%" {
		t.Fatalf("FormatTacticsAddon(1,20) = %q, want 受到伤害 -15%%", got)
	}
	// id=4: add_type=24 (first_attack), add_value=2000, per_value=1500 -> 2000 + 150*10 = 3500 -> 先攻值 +3500
	if got := FormatTacticsAddon(4, 10); got != "先攻值 +3500" {
		t.Fatalf("FormatTacticsAddon(4,10) = %q, want 先攻值 +3500", got)
	}
	if lv, ok := LookupTacticsLevelMeta(120); !ok || lv.Health != 36200 || lv.FirstAttack != 2430 {
		t.Fatalf("LookupTacticsLevelMeta(120) = %+v, %v", lv, ok)
	}
}
