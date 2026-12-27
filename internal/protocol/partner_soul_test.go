package protocol

import "testing"

func TestParsePartnerSoulProtocols(t *testing.T) {
	// 322/0 turntable
	w0 := NewWriter()
	w0.WriteInt32(10) // mission_level
	w0.WriteUint16(1)
	w0.WriteInt32(3)
	w0.WriteInt32(500) // ziqi
	w0.WriteUint16(2)
	// Slot 1 (天之格, tier 1)
	w0.WriteInt8(1).WriteInt8(1).WriteInt8(1)
	w0.WriteInt32(101).WriteInt32(300).WriteInt32(50).WriteInt32(0)
	// Slot 6 (时之格, tier 2)
	w0.WriteInt8(6).WriteInt8(1).WriteInt8(0)
	w0.WriteInt32(102).WriteInt32(280).WriteInt32(51).WriteInt32(0)

	tt, err := ParsePartnerSoulTurntableInfoResponse(w0.Bytes())
	if err != nil {
		t.Fatalf("322/0 parse error: %v", err)
	}
	if len(tt.Slots) != 2 || tt.Slots[0].TurntableID != 1 || tt.Slots[1].TurntableID != 6 {
		t.Fatalf("unexpected slots: %+v", tt.Slots)
	}
	if PartnerSoulTurnTablesByID[1].Tier != 1 || PartnerSoulTurnTablesByID[6].Tier != 2 {
		t.Fatalf("unexpected tiers")
	}

	// 322/4 package runes
	w4 := NewWriter()
	w4.WriteUint16(1)
	w4.WriteInt32(9001).WriteInt32(15).WriteInt32(1).WriteInt32(10).WriteInt32(9999).WriteInt32(10).WriteInt32(6)
	runes, err := ParsePartnerSoulPackageInfoResponse(w4.Bytes())
	if err != nil {
		t.Fatalf("322/4 parse error: %v", err)
	}
	if len(runes) != 1 || runes[0].FuShiID != 15 || runes[0].Level != 10 || runes[0].SkillID != 6 {
		t.Fatalf("unexpected runes: %+v", runes)
	}
	lvVal := PartnerSoulRuneLevelVals[[2]int32{15, 10}]
	if eff := FormatPartnerSoulEffect(4, lvVal.AttrValue, lvVal.WarValue); eff != "气势回复 +60 · 战法继承 100%" {
		t.Fatalf("unexpected effect: %q", eff)
	}

	// 804/5 array_panel_info
	w5 := NewWriter()
	w5.WriteUint8(0)
	w5.WriteUint16(1)
	w5.WriteInt32(1).WriteInt32(1).WriteInt32(105).WriteInt32(300).WriteInt32(60).WriteInt32(0)
	w5.WriteUint16(1)
	w5.WriteInt32(8001).WriteInt32(2).WriteInt32(5).WriteInt32(1).WriteInt32(5).WriteInt32(4).WriteInt32(3).WriteInt32(1)
	w5.WriteInt32(42)

	arr, err := ParsePartnerSoulArrayPanelResponse(w5.Bytes())
	if err != nil {
		t.Fatalf("804/5 parse error: %v", err)
	}
	if len(arr.ArraySlots) != 1 || len(arr.FuJings) != 1 || arr.FuJings[0].Level != 5 {
		t.Fatalf("unexpected array panel: %+v", arr)
	}
}
