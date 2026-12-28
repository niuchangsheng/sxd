package protocol

import "testing"

func TestAmagicEquipCodecAndMeta(t *testing.T) {
	// Test panel_info roundtrip
	w := NewWriter()
	w.WriteUint16(1) // 1 role
	w.WriteInt32(10001)
	w.WriteInt8(1)
	w.WriteInt32(1)
	w.WriteString("主角")
	w.WriteInt32(250)
	w.WriteUint16(2) // 2 equips: 9945 (法器) & 9947 (器灵) — both type=1 (灼华)
	w.WriteInt32(9945)
	w.WriteInt32(3)
	w.WriteInt32(60)
	w.WriteInt32(0)
	w.WriteInt32(0)
	w.WriteInt32(9947)
	w.WriteInt32(2)
	w.WriteInt32(50)
	w.WriteInt32(0)
	w.WriteInt32(0)
	w.WriteInt8(1) // is_deploy
	w.WriteUint16(2)
	w.WriteInt32(ItemTypeFaQi)
	w.WriteInt32(120)
	w.WriteInt32(15)
	w.WriteInt32(ItemTypeQiLing)
	w.WriteInt32(60)
	w.WriteInt32(10)

	panel, err := ParseAmagicEquipPanelInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseAmagicEquipPanelInfo failed: %v", err)
	}
	if len(panel.Roles) != 1 || len(panel.Roles[0].Equips) != 2 || len(panel.TotalLevels) != 2 {
		t.Fatalf("unexpected parsed panel: %+v", panel)
	}

	// Verify metadata lookups & calculations
	it, ok := LookupAmagicEquipItem(9945)
	if !ok || it.Name != "灼华·铩羽刀" || it.Star != 5 || it.ItemType != ItemTypeFaQi {
		t.Fatalf("LookupAmagicEquipItem(9945) = (%+v, %v)", it, ok)
	}
	attrs := CalcAmagicEquipLevelAttrs(9945, 60)
	if len(attrs) == 0 {
		t.Fatal("expected non-empty level attrs for 9945 Lv.60")
	}
	skills := CalcAmagicEquipSkills(9945, 3, false)
	if len(skills) < 3 || !skills[0].Activated || !skills[2].Activated || (len(skills) > 3 && skills[3].Activated) {
		t.Fatalf("unexpected skills activation for step 3: %+v", skills)
	}
	sum := CalcAmagicEquipRoleSummary(panel.Roles[0], panel.TotalLevels)
	if !sum.IsResonance || sum.ResonanceStep != 2 || sum.ResonancePrefix != "灼华" || sum.ResonanceAddPct <= 0 {
		t.Fatalf("unexpected resonance summary: %+v", sum)
	}
	if len(sum.TotalAttrs) == 0 {
		t.Fatal("expected non-empty TotalAttrs in summary")
	}
}
