package protocol

import "testing"

func TestFestivalMessengerInfo_RoundTrip(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(180)                     // 冬至 2026-12-22
	w.WriteUint8(FestivalMessengerFalse)  // 未领取节日礼包 (1)
	w.WriteUint8(FestivalMessengerTrue)   // 已领取惊喜礼包 (0)
	w.WriteInt32(500)                     // 今日充值元宝
	w.WriteInt32(500)                     // 惊喜礼包充值门槛
	w.WriteUint16(1)
	w.WriteInt32(7089)
	w.WriteInt32(2)
	w.WriteInt32(288)
	w.WriteInt8(0)
	w.WriteUint16(1)
	w.WriteInt32(4431)
	w.WriteInt32(1)
	w.WriteInt32(1)
	w.WriteInt32(688)
	w.WriteInt8(1)
	w.WriteUint8(FestivalMessengerFalse)

	info, err := ParseFestivalMessengerInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseFestivalMessengerInfo failed: %v", err)
	}
	if info.FestivalID != 180 {
		t.Fatalf("FestivalID = %d, want 180", info.FestivalID)
	}
	if info.Gotten {
		t.Fatal("Gotten = true, want false (FALSE=1 means not gotten)")
	}
	if !info.SurpriseGotten {
		t.Fatal("SurpriseGotten = false, want true (TRUE=0 means gotten)")
	}
	if info.ChargeIngot != 500 || info.NeedChargeIngot != 500 {
		t.Fatalf("ChargeIngot/Need = %d/%d, want 500/500", info.ChargeIngot, info.NeedChargeIngot)
	}
	if len(info.DiscountItems) != 1 || info.DiscountItems[0].ItemID != 7089 || info.DiscountItems[0].Ingot != 288 {
		t.Fatalf("unexpected DiscountItems: %+v", info.DiscountItems)
	}
	if len(info.SurpriseDiscountItems) != 1 || info.SurpriseDiscountItems[0].ItemID != 4431 || info.SurpriseDiscountItems[0].TypeID != 1 {
		t.Fatalf("unexpected SurpriseDiscountItems: %+v", info.SurpriseDiscountItems)
	}
	if info.Showed {
		t.Fatal("Showed = true, want false")
	}
	if got := FormatFestivalLabel(180); got != "冬至 (2026-12-22)" {
		t.Fatalf("FormatFestivalLabel(180) = %q", got)
	}
}

func TestFestivalMessengerGetAwardPacketAndResult(t *testing.T) {
	pkt := BuildFestivalMessengerGetAwardPacket(FestivalMessengerAwardFestival)
	if pkt.ActionID != ActionIDFestivalMessengerGetAward {
		t.Fatalf("ActionID = 0x%08X, want 0x%08X", pkt.ActionID, ActionIDFestivalMessengerGetAward)
	}
	if len(pkt.Payload) != 1 || pkt.Payload[0] != FestivalMessengerAwardFestival {
		t.Fatalf("Payload = %x, want [02]", pkt.Payload)
	}
	code, err := ParseFestivalMessengerGetAwardResult([]byte{FestivalMessengerResultSuccess})
	if err != nil || code != FestivalMessengerResultSuccess {
		t.Fatalf("ParseFestivalMessengerGetAwardResult = (%d, %v), want (4, nil)", code, err)
	}
}
