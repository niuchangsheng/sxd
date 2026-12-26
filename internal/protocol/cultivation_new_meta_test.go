package protocol

import "testing"

func TestMagicWeaponMetaHelpers(t *testing.T) {
	if got := MagicWeaponMainSkillLevel(100); got != 5 {
		t.Fatalf("MagicWeaponMainSkillLevel(100) = %d, want 5", got)
	}
	if got := MagicWeaponMainSkillLevel(40); got != 3 {
		t.Fatalf("MagicWeaponMainSkillLevel(40) = %d, want 3", got)
	}
	a1, s1, a2, s2 := MagicWeaponDeputyEffectsByStoneLevel(10)
	if a1 != 100 || s1 != 5 || a2 != 0 || s2 != 0 {
		t.Fatalf("StoneLevel 10 got (%d,%d,%d,%d), want (100,5,0,0)", a1, s1, a2, s2)
	}
	a1, s1, a2, s2 = MagicWeaponDeputyEffectsByStoneLevel(20)
	if a1 != 100 || s1 != 5 || a2 != 100 || s2 != 5 {
		t.Fatalf("StoneLevel 20 got (%d,%d,%d,%d), want (100,5,100,5)", a1, s1, a2, s2)
	}
	if got := FormatMagicWeaponResonanceLevel(25); got != "3阶5级 (Lv.25)" {
		t.Fatalf("FormatMagicWeaponResonanceLevel(25) = %q", got)
	}
	if c, l := MagicWeaponGuanMoColor(4); c != "orange" || l != "橙" {
		t.Fatalf("MagicWeaponGuanMoColor(4) = (%q,%q), want (orange,橙)", c, l)
	}
}

func TestBecomeImmortalAndXiuZhenHelpers(t *testing.T) {
	if got := FormatBecomeImmortalTitle(51); got != "凌霄上仙5星" {
		t.Fatalf("FormatBecomeImmortalTitle(51) = %q, want 凌霄上仙5星", got)
	}
	cur, nextNeed, nextName := XiuZhenStepByPoints(0, 5372)
	if cur == nil || cur.Name != "天帝" || nextNeed != 6500 || nextName != "鸿蒙" {
		t.Fatalf("XiuZhenStepByPoints(0, 5372) = (%+v, %d, %q), want 天帝/6500/鸿蒙", cur, nextNeed, nextName)
	}
}

func TestDujieRealmNaming(t *testing.T) {
	// state 7 = 神仙 (verify via DujieStateName)
	for st := uint8(1); st <= 25; st++ {
		if DujieStateName(st) == "神仙" {
			if got := FormatDujieRealm(st, 3); got != "神仙后期" {
				t.Fatalf("FormatDujieRealm(%d, 3) = %q, want 神仙后期", st, got)
			}
			if got := FormatDujieRealm(st, 1); got != "神仙初期" {
				t.Fatalf("FormatDujieRealm(%d, 1) = %q, want 神仙初期", st, got)
			}
			if got := FormatDujieRealm(st, 2); got != "神仙中期" {
				t.Fatalf("FormatDujieRealm(%d, 2) = %q, want 神仙中期", st, got)
			}
			return
		}
	}
	t.Fatal("神仙 state not found in DujieStateName")
}

func TestElixirSoulParserAndFuse(t *testing.T) {
	w := NewWriter()
	w.WriteUint8(0)       // SUCCESS
	w.WriteInt32(227943)  // player_role_id
	w.WriteUint16(2)      // 2 souls
	w.WriteUint8(1)       // 二品武力丹魂
	w.WriteUint8(2)       // DONE
	w.WriteUint8(2)       // 三品武力丹魂
	w.WriteUint8(3)       // UNDO
	w.WriteInt16(10)      // normal
	w.WriteInt16(5)       // high
	w.WriteUint8(3)       // 克敌三阶
	w.WriteInt32(49691)   // state_point

	info, err := ParseElixirSoulRoleDetailResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseElixirSoulRoleDetailResponse err: %v", err)
	}
	if !info.ActivatedSouls[1] || info.ActivatedSouls[2] || info.SkillLevel != 3 {
		t.Fatalf("unexpected ElixirSoulRoleInfo: %+v", info)
	}
	if got := ElixirFuseAttrForLevel(380, 1); got <= 0 {
		t.Fatalf("ElixirFuseAttrForLevel(380, 1) = %d, want > 0", got)
	}
}
