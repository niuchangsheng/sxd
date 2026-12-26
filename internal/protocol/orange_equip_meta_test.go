package protocol

import "testing"

func TestOrangeEquipBaseAttrs(t *testing.T) {
	// 战神法冠 Lv.300 (id=11975): 普防 15204, 绝防 23615；10阶(+100%) -> 30408, 47230
	meta, ok := OrangeEquipCatalog[11975]
	if !ok {
		t.Fatal("expected OrangeEquipCatalog[11975] to exist")
	}
	attrs := OrangeEquipBaseAttrs(meta, 10)
	if len(attrs) != 2 {
		t.Fatalf("expected 2 base attrs for 战神法冠, got %+v", attrs)
	}
	if attrs[0].Name != "普防" || attrs[0].Total != 30408 || attrs[0].Bonus != 15204 {
		t.Fatalf("unexpected defense attr: %+v", attrs[0])
	}
	if attrs[1].Name != "绝防" || attrs[1].Total != 47230 || attrs[1].Bonus != 23615 {
		t.Fatalf("unexpected stunt defense attr: %+v", attrs[1])
	}

	// 0阶无加成
	attrs0 := OrangeEquipBaseAttrs(meta, 0)
	if attrs0[0].Total != 15204 || attrs0[0].Bonus != 0 {
		t.Fatalf("unexpected 0-star attr: %+v", attrs0[0])
	}

	// 向上取整验证: 15204 * 0.1 = 1520.4 -> ceil = 1521 -> total = 16725
	if got := OrangeEquipFinalAttrValue(15204, 1); got != 16725 {
		t.Fatalf("expected ceil bonus 16725, got %d", got)
	}
}

func TestOrangeEquipWashAttrFormatAndColor(t *testing.T) {
	cases := []struct {
		attrID    int32
		value     int32
		wantText  string
		wantColor string
		wantLabel string
		wantMax   bool
	}{
		// 绿 (0-19%)
		{26, 66, "伤害加成 +6.6%", "green", "绿", false},
		{4, 68400, "法攻 +68400", "green", "绿", false},
		// 蓝 (20-49%)
		{58, 24, "生命加成 +2.4%", "blue", "蓝", false},
		{37, 132000, "绝对减伤 +132000", "blue", "蓝", false},
		// 紫 (50-64%)
		{36, 354, "神甲抵抗 +35.4%", "purple", "紫", false},
		{7, 183600, "绝防 +183600", "purple", "紫", false},
		// 红 (65-79%)
		{3, 270000, "普防 +270000", "red", "红", false},
		// 橙 (80-100%)
		{28, 240000, "绝对伤害 +240000", "orange", "橙", false},
		{2, 291600, "普攻 +291600", "orange", "橙", false},
		{26, 600, "伤害加成 +60%", "orange", "橙", true},
	}
	for _, tc := range cases {
		if got := FormatOrangeEquipWashAttr(tc.attrID, tc.value, ""); got != tc.wantText {
			t.Errorf("FormatOrangeEquipWashAttr(%d,%d) = %q, want %q", tc.attrID, tc.value, got, tc.wantText)
		}
		c := OrangeEquipWashAttrColor(tc.attrID, tc.value)
		if c.ColorKey != tc.wantColor || c.ColorLabel != tc.wantLabel || c.IsMax != tc.wantMax {
			t.Errorf("OrangeEquipWashAttrColor(%d,%d) = %+v, want color=%s label=%s max=%v",
				tc.attrID, tc.value, c, tc.wantColor, tc.wantLabel, tc.wantMax)
		}
	}
}
