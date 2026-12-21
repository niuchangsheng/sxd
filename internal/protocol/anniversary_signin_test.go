package protocol

import "testing"

func TestNewYearSignInInfo_RoundTrip(t *testing.T) {
	w := NewWriter()
	w.WriteInt8(0) // is_choose_award = 0 (未开启)
	// signed_in_data_list (1)
	w.WriteUint16(1)
	w.WriteInt32(20261222)
	w.WriteUint16(1)
	w.WriteInt32(4431)
	w.WriteInt32(1)
	// choose_award_list (4)
	w.WriteUint16(4)
	w.WriteInt8(1); w.WriteInt32(4431); w.WriteInt32(0); w.WriteInt32(5)
	w.WriteInt8(2); w.WriteInt32(7089); w.WriteInt32(0); w.WriteInt32(40)
	w.WriteInt8(3); w.WriteInt32(0); w.WriteInt32(0); w.WriteInt32(0)
	w.WriteInt8(4); w.WriteInt32(347); w.WriteInt32(0); w.WriteInt32(1600)
	w.WriteInt8(1) // total_signed_in_count
	w.WriteInt8(0) // repair_sign_in_count
	// total_signed_in_award_list (1)
	w.WriteUint16(1)
	w.WriteInt32(1)
	w.WriteInt32(1)
	w.WriteUint16(1)
	w.WriteInt32(9762)
	w.WriteInt32(20)
	w.WriteInt8(0)
	// choose_scrap_list (1)
	w.WriteUint16(1)
	w.WriteInt32(9762)
	w.WriteInt32(500)
	w.WriteInt32(10)
	w.WriteInt32(100)
	w.WriteInt8(0)
	w.WriteInt32(0) // choose_scrap_item_id

	info, err := ParseNewYearSignInInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseNewYearSignInInfo failed: %v", err)
	}
	if info.IsStarted {
		t.Fatal("IsStarted = true, want false")
	}
	if info.ChosenSlotCount() != 3 {
		t.Fatalf("ChosenSlotCount = %d, want 3", info.ChosenSlotCount())
	}
	if !info.NeedsScrapSelection() {
		t.Fatal("NeedsScrapSelection = false, want true")
	}
	if info.TotalSignedInCount != 1 || len(info.TotalAwards) != 1 || info.TotalAwards[0].AwardTimesID != 1 {
		t.Fatalf("unexpected total awards: %+v", info.TotalAwards)
	}
	if len(info.ChooseScrapList) != 1 || info.ChooseScrapList[0].ScrapItemID != 9762 {
		t.Fatalf("unexpected scrap list: %+v", info.ChooseScrapList)
	}
}

func TestNewYearSignInPacketsAndCandidates(t *testing.T) {
	cw := NewWriter()
	cw.WriteUint16(2)
	cw.WriteInt32(4431); cw.WriteInt32(5)
	cw.WriteInt32(5182); cw.WriteInt32(5)
	cands, err := ParseNewYearSignInCandidates(cw.Bytes())
	if err != nil || len(cands) != 2 || cands[0].AwardItemID != 4431 || cands[1].TotalAwardNum != 5 {
		t.Fatalf("ParseNewYearSignInCandidates = (%+v, %v)", cands, err)
	}

	choosePkt := BuildNewYearSignInChooseAwardPacket(2, 7089)
	if choosePkt.ActionID != ActionIDNewYearSignInChooseAward {
		t.Fatalf("choose ActionID = 0x%08X", choosePkt.ActionID)
	}
	r := NewReader(choosePkt.Payload)
	tier, _ := r.ReadInt8()
	itemID, _ := r.ReadInt32()
	if tier != 2 || itemID != 7089 {
		t.Fatalf("choose payload = (%d, %d), want (2, 7089)", tier, itemID)
	}

	aw := NewWriter()
	aw.WriteUint8(NewYearSignInResultSuccess)
	aw.WriteInt32(20261222)
	aw.WriteUint16(1)
	aw.WriteInt32(7089)
	aw.WriteInt32(4)
	res, err := ParseNewYearSignInActionResult(aw.Bytes())
	if err != nil || res.Result != NewYearSignInResultSuccess || res.SignedInDate != 20261222 || len(res.Awards) != 1 {
		t.Fatalf("ParseNewYearSignInActionResult = (%+v, %v)", res, err)
	}
}
