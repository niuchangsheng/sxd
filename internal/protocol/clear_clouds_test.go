package protocol

import "testing"

func TestClearCloudsPacketsAndParsers(t *testing.T) {
	if pkt := BuildClearCloudsSelectBigAwardPacket(3); pkt.ActionID != ActionIDClearCloudsSelectBigAward {
		t.Fatalf("unexpected select_big_award action: %#x", pkt.ActionID)
	}
	if pkt := BuildClearCloudsFindTreasurePacket(12); pkt.ActionID != ActionIDClearCloudsFindTreasure {
		t.Fatalf("unexpected find_treasure action: %#x", pkt.ActionID)
	}

	// open_panel (608/1)
	w := NewWriter()
	w.WriteUint8(ClearCloudsResultSuccess)
	w.WriteInt32(2) // floor
	w.WriteInt32(3) // big_award_id
	w.WriteInt32(1) // confirm_flag
	w.WriteInt32(5) // token_num
	w.WriteInt32(21) // total_times
	w.WriteUint16(1) // award_list
	w.WriteInt32(1)
	w.WriteInt32(6499)
	w.WriteInt32(2)
	w.WriteInt32(1)
	w.WriteUint16(1) // get_extra_list
	w.WriteInt32(7)
	w.WriteUint16(1) // left_award_list
	w.WriteInt32(4611)
	w.WriteInt32(1)
	w.WriteInt32(4)
	w.WriteInt32(2) // now_season
	panel, err := ParseClearCloudsOpenPanel(w.Bytes())
	if err != nil || panel.Floor != 2 || panel.BigAwardID != 3 || panel.TokenNum != 5 || panel.NowSeason != 2 {
		t.Fatalf("unexpected open_panel: %+v err=%v", panel, err)
	}
	if len(panel.AwardList) != 1 || panel.AwardList[0].BigFlag != 1 || len(panel.ClaimedExtras) != 1 || panel.ClaimedExtras[0] != 7 {
		t.Fatalf("unexpected open_panel lists: %+v", panel)
	}

	// open_buy_panel (608/7)
	wb := NewWriter()
	wb.WriteUint8(ClearCloudsResultSuccess)
	wb.WriteInt32(850) // active_degree
	wb.WriteInt32(0)
	wb.WriteInt32(0)
	wb.WriteUint16(1)
	wb.WriteInt32(1)
	wb.WriteInt32(0)
	bp, err := ParseClearCloudsBuyPanel(wb.Bytes())
	if err != nil || bp.ActiveDegree != 850 || bp.BuyTimes[1] != 0 {
		t.Fatalf("unexpected buy panel: %+v err=%v", bp, err)
	}

	// Extra awards for season 2
	ex2 := ClearCloudsExtraAwardsForSeason(2)
	if len(ex2) != 6 || ex2[0].ID != 7 || ex2[0].Times != 20 || ex2[5].ID != 12 {
		t.Fatalf("unexpected season 2 extra awards: %+v", ex2)
	}
}
