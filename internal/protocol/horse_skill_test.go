package protocol

import "testing"

func TestParseHorseSkillRoleListAndUpLevel(t *testing.T) {
	w := NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(227943) // player_role_id
	w.WriteInt32(204)    // role_id
	w.WriteInt32(300)    // role_level
	w.WriteInt32(9001)   // horse_stone_id
	w.WriteInt8(65)      // horse_stone_level
	w.WriteUint16(1)
	w.WriteInt32(153)
	w.WriteInt32(1)
	w.WriteUint16(0)
	w.WriteUint8(0)
	w.WriteInt32(0)
	w.WriteInt32(0)
	w.WriteUint16(0) // unequipped
	w.WriteUint16(2) // team addons
	w.WriteInt8(1)
	w.WriteInt32(500000)
	w.WriteInt8(24)
	w.WriteInt32(12000)
	w.WriteInt32(150) // total_star_count
	w.WriteInt32(150) // total_star_count_add_percent

	got, err := ParseHorseSkillRoleListResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseHorseSkillRoleListResponse failed: %v", err)
	}
	if len(got.Roles) != 1 || got.Roles[0].HorseStoneID != 9001 || got.Roles[0].HorseStoneLevel != 65 {
		t.Fatalf("unexpected roles: %+v", got.Roles)
	}
	if len(got.TeamAddons) != 2 || got.TotalStarCount != 150 || got.TotalStarCountAddPercent != 150 {
		t.Fatalf("unexpected addons: %+v", got)
	}
	lv1, lv2, lim := HorseSkillLevelSummary(65, false)
	if lv1 != 5 || lv2 != 5 || lim != 5 {
		t.Fatalf("HorseSkillLevelSummary(65)=(%d,%d,%d), want (5,5,5)", lv1, lv2, lim)
	}

	w2 := NewWriter()
	w2.WriteInt32(10)
	w2.WriteInt32(0)
	w2.WriteInt32(9001)
	w2.WriteInt8(65)
	w2.WriteInt32(0)
	w2.WriteInt32(12000)
	w2.WriteUint16(0)
	w2.WriteUint16(1)
	w2.WriteInt32(11)
	w2.WriteInt32(3001)
	w2.WriteInt8(1)
	w2.WriteInt32(153)
	w2.WriteInt32(0)
	w2.WriteInt8(1)
	w2.WriteInt32(0)
	w2.WriteInt32(12)
	w2.WriteInt32(3002)
	w2.WriteInt32(154)
	w2.WriteInt32(0)
	w2.WriteInt8(1)
	w2.WriteInt32(0)
	w2.WriteInt32(13)
	w2.WriteInt32(3003)

	up, err := ParseHorseSkillUpLevelInfoResponse(w2.Bytes())
	if err != nil {
		t.Fatalf("ParseHorseSkillUpLevelInfoResponse failed: %v", err)
	}
	if up.HorseStoneID != 9001 || len(up.HorseList) != 1 || up.HorseList[0].HorseItemIDForLimit != 3003 {
		t.Fatalf("unexpected up_level_info: %+v", up)
	}
}
