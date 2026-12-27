package protocol

import "testing"

func TestSealSoulAttrColor(t *testing.T) {
	// 橙色灵件 (soulID=91, quality=4) 普通攻击 (attrID=4 -> warAttr=2) 6 档 + 低于最低档(白)
	cases := []struct {
		name      string
		attrID    int32
		soulID    int32
		rawVal    int32
		wantColor string
		wantMax   bool
	}{
		{"below_min_white", 4, 91, 1000 * 1000, "white", false},
		{"orange_stone_green", 4, 91, 1850 * 1000, "green", false},
		{"orange_stone_blue", 4, 91, 1950 * 1000, "blue", false},
		{"orange_stone_purple", 4, 91, 2100 * 1000, "purple", false},
		{"orange_stone_gold", 4, 91, 2400 * 1000, "gold", false},
		{"orange_stone_orange", 4, 91, 3000 * 1000, "orange", false},
		{"orange_stone_red_max", 4, 91, 3500 * 1000, "red", true},
		// 橙灵件生命 (attrID=1 -> warAttr=1)
		{"orange_life_orange", 1, 94, 19850 * 1000, "orange", false},
		{"orange_life_red_max", 1, 94, 25000 * 1000, "red", true},
		// 橙灵件暴击 (attrID=31 -> warAttr=11, 16% = 16000)
		{"orange_crit_red_max", 31, 91, 16000, "red", true},
		{"orange_crit_orange", 31, 91, 12300, "orange", false},
		// 橙灵件伤害加成 (attrID=59 -> warAttr=26, 10% = 10000)
		{"orange_hurt_red_max", 59, 91, 10000, "red", true},
		// 金灵件 (soulID=3, quality=3) 5 档满值为橙 (2500)
		{"gold_stone_orange_max", 4, 3, 2500 * 1000, "orange", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SealSoulAttrColor(tc.attrID, tc.soulID, tc.rawVal)
			if got.ColorKey != tc.wantColor || got.IsMax != tc.wantMax {
				t.Fatalf("SealSoulAttrColor(%d,%d,%d) = %+v, want color=%s isMax=%v",
					tc.attrID, tc.soulID, tc.rawVal, got, tc.wantColor, tc.wantMax)
			}
		})
	}
}

func TestSealSoulResonanceRates(t *testing.T) {
	up, top, comb := SealSoulResonanceRates(78, 6)
	if up != 178 || top != 250 || comb != 445 {
		t.Fatalf("rates(78,6) = (%d,%d,%d), want (178,250,445)", up, top, comb)
	}
}

func TestLookupNineRegionEssenceBonus(t *testing.T) {
	if _, ok := LookupNineRegionEssenceBonus(1, 10, 2); ok {
		t.Fatal("count=2 should not activate essence")
	}
	b, ok := LookupNineRegionEssenceBonus(1, 10, 6)
	if !ok || b.WarAttr1 != 1 || b.Val1 != 10000 || b.WarAttr2 != 7 || b.Val2 != 2000 {
		t.Fatalf("神农精魄 Lv.10 (6/6) = %+v ok=%v", b, ok)
	}
}
