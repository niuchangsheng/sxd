package protocol

import "testing"

func TestRoleDetailCatalogIntegrity(t *testing.T) {
	if len(RoleAttrCategories) != 6 {
		t.Fatalf("expected 6 categories, got %d", len(RoleAttrCategories))
	}
	if len(RoleAttrShowCatalog) != 49 {
		t.Fatalf("expected 49 show attrs, got %d", len(RoleAttrShowCatalog))
	}
	if len(WarAttrCatalog) < 100 {
		t.Fatalf("expected >=100 war attrs, got %d", len(WarAttrCatalog))
	}
	if len(RoleStuntCatalog) < 1000 {
		t.Fatalf("expected >=1000 stunts, got %d", len(RoleStuntCatalog))
	}
	if len(SuperNaturalCatalog) != 303 {
		t.Fatalf("expected 303 supernaturals, got %d", len(SuperNaturalCatalog))
	}
	for _, show := range RoleAttrShowCatalog {
		if _, ok := WarAttrCatalog[show.AttrID]; !ok {
			t.Errorf("RoleAttrShowCatalog attr_id %d (%s) missing in WarAttrCatalog", show.AttrID, show.Name)
		}
	}
	if got := LookupRoleJobName(2); got != "剑灵" {
		t.Errorf("LookupRoleJobName(2) = %q, want 剑灵", got)
	}
	if got := LookupImmortalRealmName(1); got != "地仙1重" {
		t.Errorf("LookupImmortalRealmName(1) = %q, want 地仙1重", got)
	}
}

func TestFormatWarAttrValue(t *testing.T) {
	tests := []struct {
		attrID int32
		raw    int64
		want   string
	}{
		{1, 1250000, "1250000"}, // 生命 (integer)
		{8, 12350, "1235"},      // 命中等级 (SpecialDiv10)
		{8, 12356, "1236"},      // 命中等级 (rounding)
		{26, 2500, "25%"},       // 伤害加成 (AddType=2)
		{26, 1250, "12.5%"},     // 伤害加成 (1 decimal)
		{26, 1234, "12.34%"},    // 伤害加成 (2 decimals)
		{26, 0, "0%"},           // 伤害加成 0
		{74, 500, "5%"},         // 额外命中 (AddType=2)
	}
	for _, tc := range tests {
		if got := FormatWarAttrValue(tc.attrID, tc.raw); got != tc.want {
			t.Errorf("FormatWarAttrValue(%d, %d) = %q, want %q", tc.attrID, tc.raw, got, tc.want)
		}
	}
	if got := FormatWarAttrDelta(26, 500); got != "+5%" {
		t.Errorf("FormatWarAttrDelta(26, 500) = %q, want +5%%", got)
	}
	if got := FormatWarAttrDelta(1, 0); got != "0" {
		t.Errorf("FormatWarAttrDelta(1, 0) = %q, want 0", got)
	}
}

func TestParseRoleWarAttrNewResponse(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(2)   // role_id (剑灵女)
	w.WriteInt32(2)   // role_job_id
	w.WriteInt32(180) // role_level
	w.WriteInt32(1)   // stunt_id (御剑术)
	w.WriteInt32(25)  // artifact_level
	w.WriteUint8(RoleFlagYes)
	w.WriteUint16(2)  // 2 supernaturals
	w.WriteInt16(1)   // 重击1级
	w.WriteInt16(79)  // 治疗
	w.WriteUint8(0)   // furnace_partner_type
	w.WriteInt32(100) // suit_equip_id
	w.WriteInt32(200) // head_portrait_id
	w.WriteUint16(3)  // 3 attrs
	w.WriteInt32(1).WriteInt64(500000).WriteInt64(100000)
	w.WriteInt32(8).WriteInt64(15000).WriteInt64(5000)
	w.WriteInt32(26).WriteInt64(3250).WriteInt64(1000)

	got, err := ParseRoleWarAttrNewResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseRoleWarAttrNewResponse error: %v", err)
	}
	if got.RoleID != 2 || got.RoleLevel != 180 || got.StuntID != 1 || !got.IsPass {
		t.Fatalf("unexpected header: %+v", got)
	}
	if len(got.WearOnSuperNaturalIDs) != 2 || got.WearOnSuperNaturalIDs[0] != 1 || got.WearOnSuperNaturalIDs[1] != 79 {
		t.Fatalf("unexpected supernaturals: %+v", got.WearOnSuperNaturalIDs)
	}
	if len(got.Attrs) != 3 || got.Attrs[2].AttrID != 26 || got.Attrs[2].TotalVal != 3250 || got.Attrs[2].BaseVal != 1000 {
		t.Fatalf("unexpected attrs: %+v", got.Attrs)
	}
}

func TestParseRoleListResponseMultipleRoles(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(1001) // main_player_role_id
	w.WriteInt32(0)    // eq_id
	w.WriteInt32(999)  // player_id
	w.WriteInt32(12)   // sport_ranking
	w.WriteInt32(0)    // listener_count
	w.WriteInt32(88)   // flower_count
	w.WriteInt32(5500) // fame
	w.WriteString("凌霄仙盟")
	w.WriteString("测试主角")
	w.WriteInt32(88)
	w.WriteInt8(1).WriteInt8(2).WriteInt8(3)
	w.WriteInt16(7) // become_immortal_level (飞仙1重)
	w.WriteInt16(1) // link_soul_role_count

	w.WriteUint16(2) // 2 roles to verify exact 55-field framing
	for idx := 0; idx < 2; idx++ {
		name := "主角"
		prid := int32(1001)
		rid := int32(1)
		if idx == 1 {
			name = "杨戬"
			prid = 1002
			rid = 35
		}
		w.WriteString(name)
		w.WriteInt32(rid)
		w.WriteInt32(prid)
		w.WriteInt64(1000).WriteInt64(2000)
		w.WriteInt16(150)
		w.WriteInt8(2)
		w.WriteInt16(1)
		w.WriteInt64(300000).WriteInt64(300000)
		w.WriteInt32(1200).WriteInt32(1300).WriteInt32(900).WriteInt32(50000)
		w.WriteUint8(RoleDeployActive)
		w.WriteUint16(1).WriteInt32(42) // to_trans_list
		w.WriteUint16(0)                // be_trans_list
		w.WriteUint8(RoleFlagYes)       // has_excl_arti
		w.WriteUint16(1).WriteInt16(79) // wear_on_supernatural_list
		w.WriteInt16(5)                 // golden_dan_id
		w.WriteInt16(6)                 // suit_equip_id
		w.WriteBytes(make([]byte, roleListEntryTailFixedBytes))
		w.WriteUint16(1).WriteInt32(7) // tail array 1
		w.WriteUint16(0)               // tail array 2
		w.WriteInt32(11).WriteInt32(22)
	}

	got, err := ParseRoleListResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseRoleListResponse error: %v", err)
	}
	if got.MainPlayerRoleID != 1001 || got.FactionName != "凌霄仙盟" || got.BecomeImmortalLevel != 7 {
		t.Fatalf("unexpected header: %+v", got)
	}
	if len(got.Roles) != 2 {
		t.Fatalf("expected 2 roles, got %d", len(got.Roles))
	}
	if got.Roles[0].Name != "主角" || got.Roles[0].WuLi != 1200 || got.Roles[1].Name != "杨戬" || got.Roles[1].PlayerRoleID != 1002 {
		t.Fatalf("unexpected roles: %+v", got.Roles)
	}
}
