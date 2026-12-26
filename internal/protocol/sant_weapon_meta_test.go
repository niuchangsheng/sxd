package protocol

import "testing"

func TestSantWeaponLevelAttrsAndStarBonus(t *testing.T) {
	// 圣法冠 (id=1) Lv.50 (十阶5级) 6星 (+50%): 命中 +500 (+250), 挡格 +500 (+250)
	lvName, attrs := SantWeaponLevelAttrs(1, 50, 6)
	if lvName != "十阶5级" {
		t.Fatalf("expected 十阶5级, got %q", lvName)
	}
	if len(attrs) != 2 || attrs[0].Name != "命中" || attrs[0].Base != 500 || attrs[0].StarBonus != 250 || attrs[1].Name != "挡格" || attrs[1].Total != 750 {
		t.Fatalf("unexpected 圣法冠 attrs: %+v", attrs)
	}

	// 圣戟 (id=5) Lv.50 6星: 暴击 +500 (+250), 破防等级 +180 (+90)
	lvName2, attrs2 := SantWeaponLevelAttrs(5, 50, 6)
	if lvName2 != "十阶5级" || len(attrs2) != 2 {
		t.Fatalf("unexpected 圣戟 attrs: lv=%s attrs=%+v", lvName2, attrs2)
	}
	if attrs2[0].Name != "暴击" || attrs2[0].Base != 500 || attrs2[0].StarBonus != 250 {
		t.Fatalf("unexpected 圣戟 critical: %+v", attrs2[0])
	}
	if attrs2[1].Name != "破防等级" || attrs2[1].Base != 180 || attrs2[1].StarBonus != 90 {
		t.Fatalf("unexpected 圣戟 pofang_effect: %+v", attrs2[1])
	}
}

func TestSantWeaponSuitesAndLingCai(t *testing.T) {
	// 6件6星圣器 + 18颗浮金灵材 -> 先攻 +5000, 全属性 +5%
	var ws []SantWeapon
	for i := 0; i < 6; i++ {
		ws = append(ws, SantWeapon{
			ItemID:    1,
			Level:     50,
			StarLevel: 6,
			LingCais: []SantWeaponLingCai{
				{Position: 1, LingCaiID: 40}, // 浮金
				{Position: 2, LingCaiID: 55}, // 穿透浮金 (attr_type=30, 20*10=200)
				{Position: 3, LingCaiID: 58}, // 抗率浮金 (attr_type=33, 20*10=200)
			},
		})
	}
	starSt := EvalSantWeaponStarSuite(ws)
	if starSt.ActiveStar != 6 || starSt.ActiveFirstAtk != 5000 || starSt.NextStar != 0 {
		t.Fatalf("unexpected star suite: %+v", starSt)
	}
	lcSt := EvalSantWeaponLingCaiSuite(ws)
	if lcSt.ActivePercent != 5 || lcSt.FuJinPlus != 18 {
		t.Fatalf("unexpected lingcai suite: %+v", lcSt)
	}
	m55 := LingCaiCatalog[55]
	if m55.TypeName != "浮金" || m55.AttrName != "破防等级" || m55.DisplayVal != 200 {
		t.Fatalf("unexpected LingCaiCatalog[55]: %+v", m55)
	}
	ef, pr := SantWeaponTotalLevelAddon(300)
	if ef != 310 || pr != 310 {
		t.Fatalf("expected 310/310 for total level 300, got %d/%d", ef, pr)
	}
}
