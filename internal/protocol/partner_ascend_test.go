package protocol

import "testing"

func TestParseFurnacePartnerInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(1006659) // player_role_id
	w.WriteInt16(594)     // role_id
	w.WriteUint8(0)       // is_deploy
	w.WriteInt8(30)       // earch_goblin_level
	w.WriteUint8(1)       // is_award_challenge_game
	w.WriteInt16(160)     // tian_gang_level
	w.WriteInt8(0)
	w.WriteInt8(0)
	w.WriteUint8(FurnacePartnerFlagYes) // is_open_tian_gang
	w.WriteInt16(734)
	w.WriteInt16(300)
	w.WriteUint8(1)
	w.WriteUint8(FurnacePartnerFlagYes) // is_can_to_god
	w.WriteInt8(60)                     // to_god_level
	w.WriteUint8(FurnacePartnerFlagYes) // is_can_to_sage
	w.WriteInt16(0)

	got, err := ParseFurnacePartnerInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseFurnacePartnerInfoResponse failed: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len=%d, want 1", len(got))
	}
	if got[0].PlayerRoleID != 1006659 || got[0].EarchGoblinLevel != 30 || got[0].TianGangLevel != 160 || got[0].ToGodLevel != 60 {
		t.Fatalf("unexpected entry: %+v", got[0])
	}
	if s := FormatTianGangLevel(160); s != "16阶10级" {
		t.Fatalf("FormatTianGangLevel(160) = %q, want 16阶10级", s)
	}
	if s := FormatTianGangLevel(51); s != "6阶1级" {
		t.Fatalf("FormatTianGangLevel(51) = %q, want 6阶1级", s)
	}
}

func TestParsePartnerSageInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint16(1)
	w.WriteInt16(594)
	w.WriteUint16(2)
	w.WriteInt8(1)
	w.WriteInt8(5)
	w.WriteInt16(0)
	w.WriteInt16(0)
	w.WriteInt8(2)
	w.WriteInt8(5)
	w.WriteInt16(0)
	w.WriteInt16(0)
	w.WriteUint16(1)
	w.WriteInt16(1)
	w.WriteInt32(1006659)
	w.WriteInt32(888)

	got, err := ParsePartnerSageInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParsePartnerSageInfoResponse failed: %v", err)
	}
	if got.SageStone != 888 || len(got.Roles) != 1 || !got.Roles[0].IsSaged() || len(got.Roles[0].SkillIDs) != 1 {
		t.Fatalf("unexpected sage response: %+v", got)
	}
}

func TestParsePartnerFaXiangInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(100) // ziqi
	w.WriteInt32(200) // pai
	w.WriteInt32(5)   // shelizi
	w.WriteUint16(1)
	w.WriteInt32(1006659)
	w.WriteInt32(594)
	w.WriteInt32(300)
	w.WriteInt32(0)
	w.WriteInt8(1)
	w.WriteInt8(5)
	w.WriteInt64(5)
	w.WriteInt8(3)
	w.WriteInt8(1)
	w.WriteInt8(0)
	w.WriteUint8(PartnerFaXiangStatusFo)
	w.WriteInt32(587)
	w.WriteInt8(1)
	w.WriteInt8(1)
	w.WriteInt8(1)
	w.WriteInt32(1200)
	w.WriteInt32(10) // lun_hui_shi
	w.WriteInt32(2)  // zhuan_shu_shelizi

	got, err := ParsePartnerFaXiangInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParsePartnerFaXiangInfoResponse failed: %v", err)
	}
	if len(got.Roles) != 1 || got.Roles[0].PlayerRoleID != 1006659 || got.Roles[0].CurStatus != PartnerFaXiangStatusFo || got.Roles[0].InitRoleID != 587 {
		t.Fatalf("unexpected faxiang response: %+v", got)
	}
}
