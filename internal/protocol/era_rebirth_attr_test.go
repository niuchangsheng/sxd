package protocol

import "testing"

func TestEraRebirthAttrLevelUpProtocol(t *testing.T) {
	if p := BuildEraRebirthAttrStartFuncPacket(); p.ActionID != ActionIDEraRebirthAttrStartFunc || !p.PrevActFromLastSent || len(p.Payload) != 4 {
		t.Fatalf("unexpected start_func pkt: %+v", p)
	}
	if p := BuildEraRebirthAttrLevelUpPacket(); p.ActionID != ActionIDEraRebirthAttrLevelUp || !p.PrevActFromLastSent || len(p.Payload) != 4 {
		t.Fatalf("unexpected level_up pkt: %+v", p)
	}

	w := NewWriter()
	w.WriteInt32(3)
	season, err := ParseEraRebirthAttrSeason(w.Bytes())
	if err != nil || season != 3 {
		t.Fatalf("ParseEraRebirthAttrSeason = %d, err=%v", season, err)
	}

	panelPkt := BuildEraRebirthAttrFullPanelPacket(EraRebirthAttrPanel{
		IsStartFunc:       true,
		LastRebirthRate:   2500,
		Level:             120,
		SeasonExp:         9876543210,
		SeasonCoin:        123456789,
		SeasonDan:         420,
		MissionLevel:      45,
		IsAutoUseTimeItem: true,
		IsAutoDuYe:        true,
		PlayerLevel:       300,
		AttrRate:          80,
		NextAttrRate:      90,
	})
	got, err := ParseEraRebirthAttrPanel(panelPkt.Payload)
	if err != nil {
		t.Fatalf("ParseEraRebirthAttrPanel err: %v", err)
	}
	if !got.IsStartFunc || got.Level != 120 || got.SeasonExp != 9876543210 || got.SeasonCoin != 123456789 || got.SeasonDan != 420 || got.MissionLevel != 45 || !got.IsAutoUseTimeItem || !got.IsAutoDuYe || got.PlayerLevel != 300 {
		t.Fatalf("unexpected parsed panel: %+v", got)
	}

	resPkt := BuildEraRebirthAttrLevelUpResultPacket(EraRebirthAttrSuccess, []EraRebirthTimeItem{{ItemID: 10754, Num: 2}})
	res, err := ParseEraRebirthAttrLevelUp(resPkt.Payload)
	if err != nil || res.Result != EraRebirthAttrSuccess || len(res.UsedItems) != 1 || res.UsedItems[0].ItemID != 10754 || res.UsedItems[0].Num != 2 {
		t.Fatalf("ParseEraRebirthAttrLevelUp failed: %+v err=%v", res, err)
	}
}
