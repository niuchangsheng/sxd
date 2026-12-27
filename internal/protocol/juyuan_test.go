package protocol

import "testing"

func TestParseJuYuanGetInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(1006659) // player_role_id
	w.WriteInt16(594)     // role_id
	w.WriteInt16(300)     // level
	w.WriteInt16(0)       // suit_equip_id
	w.WriteUint8(JuYuanFlagTrue)

	w.WriteUint16(1)
	w.WriteInt32(101)     // id
	w.WriteInt32(1006659) // player_role_id
	w.WriteInt8(13)       // level (十三阶精魄)
	w.WriteInt32(5)       // wuli_equip_count
	w.WriteInt32(5)       // fashu_equip_count
	w.WriteInt32(5)       // jueji_equip_count
	w.WriteInt32(260)     // wuli_plus
	w.WriteInt32(260)     // fashu_plus
	w.WriteInt32(260)     // jueji_plus
	w.WriteInt32(130000)  // health_plus
	w.WriteUint8(JuYuanFlagTrue)
	w.WriteInt32(15) // vitality_level (+50%)
	w.WriteInt32(6)  // high_vitality_level (+10%)

	w.WriteInt32(12) // wuli_count
	w.WriteInt32(8)  // fashu_count
	w.WriteInt32(5)  // jueji_count

	got, err := ParseJuYuanGetInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseJuYuanGetInfoResponse failed: %v", err)
	}
	if len(got.Roles) != 1 || len(got.Spirits) != 1 {
		t.Fatalf("unexpected counts: roles=%d spirits=%d", len(got.Roles), len(got.Spirits))
	}
	sp := got.Spirits[0]
	if JuYuanStageName(sp.Level) != "十三阶精魄" {
		t.Fatalf("stage=%q, want 十三阶精魄", JuYuanStageName(sp.Level))
	}
	if rate := sp.TotalAddRate(); rate != 60 {
		t.Fatalf("rate=%d, want 60", rate)
	}
	if s := FormatJuYuanBonus("武力", sp.WuLiPlus, sp.TotalAddRate()); s != "武力 +260 (+156)" {
		t.Fatalf("bonus=%q, want 武力 +260 (+156)", s)
	}
	if sp.EffectiveHealthPlus() != 130000 {
		t.Fatalf("health=%d, want 130000", sp.EffectiveHealthPlus())
	}
	// Check incomplete full-5 health adjustment (-10000)
	sp.CompleteFlag = JuYuanFlagFalse
	if sp.EffectiveHealthPlus() != 120000 {
		t.Fatalf("pending health=%d, want 120000", sp.EffectiveHealthPlus())
	}
}
