package protocol

import "testing"

func TestParseGongfaMainPanelResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint8(0)      // result = SUCCESS
	w.WriteInt32(18)     // title_id -> 逍遥修士·八阶
	w.WriteInt32(123456) // total_score
	w.WriteInt32(10)     // point_num
	w.WriteInt32(20)     // stone_num
	w.WriteInt32(300)    // player_level
	w.WriteInt32(5)      // sky_stage
	w.WriteInt32(9)      // like_num
	w.WriteUint16(2)
	// entry 1: id=1 (普通), owned
	for _, v := range []int32{1, 10, 2, 400, 0, 20, 1, 60} {
		w.WriteInt32(v)
	}
	w.WriteUint8(0)
	w.WriteUint8(1)
	w.WriteUint8(0)
	// entry 2: id=2, not owned
	for _, v := range []int32{2, 0, 0, 0, 5, 0, 0, 0} {
		w.WriteInt32(v)
	}
	w.WriteUint8(0)
	w.WriteUint8(0)
	w.WriteUint8(0)

	p, err := ParseGongfaMainPanelResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseGongfaMainPanelResponse err = %v", err)
	}
	if p.TitleID != 18 || p.Score != 123456 {
		t.Fatalf("TitleID=%d Score=%d, want 18 / 123456", p.TitleID, p.Score)
	}
	if got := GongFaTitleName(p.TitleID); got != "逍遥修士·八阶" {
		t.Fatalf("GongFaTitleName(18) = %q, want 逍遥修士·八阶", got)
	}
	if len(p.Entries) != 2 || p.Entries[0].HaveFlag != 1 || p.Entries[1].HaveFlag != 0 {
		t.Fatalf("Entries = %+v", p.Entries)
	}
	if q, ok := LookupGongFaQuality(1); !ok || q != GongFaQualityNormal {
		t.Fatalf("LookupGongFaQuality(1) = %d, %v", q, ok)
	}
}
