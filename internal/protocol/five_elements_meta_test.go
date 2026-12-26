package protocol

import "testing"

func TestFiveElementsMetaAndDisk(t *testing.T) {
	need, rem, full := FiveElementsDiskNextLevelNeedExp(1, 1, 5, 163)
	if full || need != 210 || rem != 47 {
		t.Fatalf("expected need=210 rem=47 full=false, got need=%d rem=%d full=%v", need, rem, full)
	}
	_, rem5, full5 := FiveElementsDiskNextLevelNeedExp(1, 5, 5, 1290)
	if !full5 || rem5 != 0 {
		t.Fatalf("expected full at lv5, got rem=%d full=%v", rem5, full5)
	}
	if got := FiveElementArtCatalog[10].Name; got != "寸土不让二阶" {
		t.Fatalf("expected 寸土不让二阶, got %q", got)
	}
	lbl, desc := FormatFiveElementsDiskSkillEffect(1, 5)
	if lbl != "绝攻 +8%" || desc == "" {
		t.Fatalf("unexpected skill 1 lv5: lbl=%q desc=%q", lbl, desc)
	}
	lbl2, desc2 := FormatFiveElementsDiskSkillEffect(60, 3)
	if lbl2 != "积土成山 Lv.3" || desc2 == "" {
		t.Fatalf("unexpected skill 60 lv3: lbl=%q desc=%q", lbl2, desc2)
	}
}

func TestParseFiveElementsRoleStoneResponseOrder(t *testing.T) {
	w := NewWriter()
	w.WriteUint16(1)     // 1 stone
	w.WriteInt32(9001)   // player_stone_id
	w.WriteInt32(123456) // player_role_id
	w.WriteUint16(1)     // 1 prop
	w.WriteUint8(1)      // type=1 普通攻击
	w.WriteInt32(57840)  // value
	w.WriteInt32(11568)  // addition_value
	w.WriteUint8(100)    // level

	stones, err := ParseFiveElementsRoleStoneResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseFiveElementsRoleStoneResponse err: %v", err)
	}
	if len(stones) != 1 {
		t.Fatalf("got %d stones, want 1", len(stones))
	}
	st := stones[0]
	if st.PlayerStoneID != 9001 || st.PlayerRoleID != 123456 || st.StoneLevel != 100 {
		t.Fatalf("unexpected stone header: %+v", st)
	}
	if len(st.Props) != 1 || st.Props[0].Type != 1 || st.Props[0].Value != 57840 || st.Props[0].Extra != 11568 {
		t.Fatalf("unexpected stone props: %+v", st.Props)
	}
}
