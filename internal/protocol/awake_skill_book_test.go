package protocol

import "testing"

func TestParseAwakeSkillBookInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteInt8(10) // open_grid_number
	// equip_skill_book_info (2 books: 1 in primary grid 201, 1 in secondary grid 206)
	w.WriteUint16(2)
	writeBook := func(id int32, itemID, gridID, lv int16) {
		w.WriteInt32(id)
		w.WriteInt16(itemID)
		w.WriteInt16(gridID)
		w.WriteInt16(lv)
		w.WriteInt32(100) // resolve_price
		w.WriteInt16(1)   // number
		w.WriteUint16(0)  // skill_list
	}
	writeBook(1001, 2738, 201, 4)
	writeBook(1002, 2762, 206, 4)

	w.WriteInt32(45) // trigger_prob
	w.WriteUint16(2) // 2 extra effects
	w.WriteInt32(1)
	w.WriteUint8(1)
	w.WriteUint8(0)
	w.WriteUint8(1)
	w.WriteInt32(500)
	w.WriteInt32(2)
	w.WriteUint8(1)
	w.WriteUint8(1)
	w.WriteUint8(1)
	w.WriteInt32(500)

	w.WriteUint8(AwakeResultSuccess) // inherit_status = 5 (open)
	w.WriteInt8(6)                   // inherit_open_grid_number
	w.WriteUint16(1)                 // 1 inherit book
	writeBook(2001, 6835, 301, 5)

	w.WriteInt32(24) // awake_point
	w.WriteInt32(26) // awake_point_limit
	w.WriteUint16(1) // 1 role_skill_book
	writeBook(3001, 2738, 1001, 4)

	w.WriteUint16(1) // 1 role in role_list
	w.WriteInt32(1001)
	w.WriteInt32(99)
	w.WriteInt32(300)

	w.WriteInt32(125) // soul_level
	w.WriteInt32(13)  // soul_advanced (玄魂 13阶)
	w.WriteUint16(1)  // 1 attr
	w.WriteInt32(1)
	w.WriteInt32(500000)

	resp, err := ParseAwakeSkillBookInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseAwakeSkillBookInfoResponse error: %v", err)
	}
	if resp.OpenGridNumber != 10 || len(resp.EquipSkillBooks) != 2 || resp.TriggerProb != 45 {
		t.Fatalf("unexpected header: %+v", resp)
	}
	if resp.InheritStatus != AwakeResultSuccess || len(resp.InheritSkillBooks) != 1 {
		t.Fatalf("unexpected inherit: %+v", resp)
	}
	if resp.AwakePoint != 24 || resp.AwakePointLimit != 26 || len(resp.RoleSkillBooks) != 1 || len(resp.RoleList) != 1 {
		t.Fatalf("unexpected protector: %+v", resp)
	}
	if sa := AwakeSoulAdvancedByHeight[resp.SoulAdvanced]; sa.Name != "玄魂" {
		t.Fatalf("unexpected soul advanced: %+v", sa)
	}
	if lv := ResolveAwakeInheritLevel(100); lv.Level != 5 || lv.AwakeSkillCount != 2 || lv.AttrAdd != 2 {
		t.Fatalf("unexpected inherit level for power=100: %+v", lv)
	}
}
