package protocol

import "testing"

func TestShuilingInvitationProtocolRoundTrip(t *testing.T) {
	if pkt := BuildShuilingMainPanelInfoPacket(); pkt.ActionID != ActionIDShuilingMainPanelInfo || len(pkt.Payload) != 0 {
		t.Fatalf("unexpected main panel packet: act=0x%08X len=%d", pkt.ActionID, len(pkt.Payload))
	}

	giftPkt := BuildShuilingSendFavorabilityItemPacket(ItemIDYellowJade)
	if giftPkt.ActionID != ActionIDShuilingSendFavorabilityItem {
		t.Fatalf("unexpected send action: 0x%08X", giftPkt.ActionID)
	}
	r := NewReader(giftPkt.Payload)
	gotID, err := r.ReadInt32()
	if err != nil || gotID != ItemIDYellowJade {
		t.Fatalf("expected item_id=%d, got %d err=%v", ItemIDYellowJade, gotID, err)
	}

	// Build a realistic 676/0 panel response
	w := NewWriter()
	w.WriteInt8(2)        // stage
	w.WriteInt8(4)        // max_stage
	w.WriteInt32(320)     // favorability
	w.WriteInt32(450)     // wisdom_value
	w.WriteInt8(1)        // is_invit
	w.WriteUint16(2)      // 2 items
	w.WriteInt32(347)     // 黄玉牌
	w.WriteInt64(1500)    // item_num
	w.WriteInt32(10)      // add_favorability
	w.WriteInt64(50)      // decrease_count
	w.WriteInt32(1001)    // 其他道具
	w.WriteInt64(99)      // item_num
	w.WriteInt32(5)       // add_favorability
	w.WriteInt64(1)       // decrease_count
	w.WriteInt16(2)       // send_times
	w.WriteInt16(5)       // max_send_times

	panel, err := ParseShuilingMainPanelInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseShuilingMainPanelInfo failed: %v", err)
	}
	if panel.Stage != 2 || panel.MaxStage != 4 || panel.Favorability != 320 || panel.WisdomValue != 450 || panel.IsInvite != 1 {
		t.Fatalf("unexpected header: %+v", panel)
	}
	if len(panel.Items) != 2 || panel.Items[0].ItemID != 347 || panel.Items[0].ItemNum != 1500 || panel.Items[0].AddFavorability != 10 || panel.Items[0].DecreaseCount != 50 {
		t.Fatalf("unexpected items: %+v", panel.Items)
	}
	if panel.SendTimes != 2 || panel.MaxSendTimes != 5 {
		t.Fatalf("unexpected times: %d/%d", panel.SendTimes, panel.MaxSendTimes)
	}

	code, err := ParseShuilingSendFavorabilityItemResult([]byte{ShuilingResultSuccess})
	if err != nil || code != ShuilingResultSuccess {
		t.Fatalf("unexpected result: code=%d err=%v", code, err)
	}
	if _, err := ParseShuilingMainPanelInfo([]byte{1, 2}); err == nil {
		t.Fatal("expected error for truncated main panel payload")
	}
}
