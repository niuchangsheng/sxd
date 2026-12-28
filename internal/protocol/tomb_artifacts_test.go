package protocol

import (
	"errors"
	"testing"
)

func TestTombArtifactsCodec(t *testing.T) {
	if pkt := BuildTombArtifactsGetStatePacket(); pkt.ActionID != ActionIDTombArtifactsGetState {
		t.Fatalf("unexpected get_state action=%#x", pkt.ActionID)
	}
	st, err := ParseTombArtifactsGetState([]byte{1})
	if err != nil || st != 1 {
		t.Fatalf("ParseTombArtifactsGetState = (%d, %v)", st, err)
	}

	// main_panel_info
	mpkt := BuildTombArtifactsMainPanelPacket(TombArtifactsTypeXunQi)
	if mpkt.ActionID != ActionIDTombArtifactsMainPanel || len(mpkt.Payload) != 4 {
		t.Fatalf("unexpected main_panel pkt: %+v", mpkt)
	}
	w := NewWriter()
	w.WriteInt32(12) // res_num
	w.WriteInt8(1)   // free_times
	w.WriteUint16(1) // protections
	w.WriteInt32(1)
	w.WriteInt32(1)
	w.WriteInt32(15)
	w.WriteInt32(0)  // buy_times
	w.WriteInt32(25) // draw_times
	w.WriteInt32(TombArtifactsTypeXunQi)
	w.WriteInt32(0) // is_activated_luck_draw
	w.WriteInt32(5) // luck_draw_times
	panel, err := ParseTombArtifactsMainPanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseTombArtifactsMainPanel failed: %v", err)
	}
	if panel.ResNum != 12 || panel.FreeTimes != 1 || panel.TypeID != 1 || len(panel.Protections) != 1 || panel.Protections[0].LeftProtection != 15 {
		t.Fatalf("panel mismatch: %+v", panel)
	}

	// draw
	dpkt := BuildTombArtifactsDrawPacket(TombArtifactsTypeZhaoLing, TombArtifactsDrawOne)
	if dpkt.ActionID != ActionIDTombArtifactsDraw || len(dpkt.Payload) != 5 {
		t.Fatalf("unexpected draw pkt: %+v", dpkt)
	}
	dw := NewWriter()
	dw.WriteUint8(TombArtifactsResultSuccess)
	dw.WriteUint16(1)
	dw.WriteInt32(1001)
	dw.WriteInt8(0)
	dw.WriteInt8(1)
	dres, err := ParseTombArtifactsDrawResult(dw.Bytes())
	if err != nil || dres.Result != TombArtifactsResultSuccess || len(dres.Awards) != 1 || !dres.Awards[0].IsNew {
		t.Fatalf("ParseTombArtifactsDrawResult = (%+v, %v)", dres, err)
	}

	// shop info & buy
	sw := NewWriter()
	sw.WriteUint8(TombArtifactsResultSuccess)
	sw.WriteInt32(180) // canxiang
	sw.WriteUint16(2)
	sw.WriteInt32(1)
	sw.WriteInt32(48)
	sw.WriteInt32(4)
	sw.WriteInt32(3)
	sw.WriteUint16(0) // overflow_list
	sinfo, err := ParseTombArtifactsShopInfo(sw.Bytes())
	if err != nil {
		t.Fatalf("ParseTombArtifactsShopInfo failed: %v", err)
	}
	if sinfo.Result != TombArtifactsResultSuccess || sinfo.CanXiangNum != 180 || sinfo.LeftByShopID[1] != 48 || sinfo.LeftByShopID[4] != 3 {
		t.Fatalf("shop info mismatch: %+v", sinfo)
	}
	bpkt := BuildTombArtifactsBuyShopItemPacket(1, 5)
	if bpkt.ActionID != ActionIDTombArtifactsBuyShopItem || len(bpkt.Payload) != 8 {
		t.Fatalf("unexpected buy pkt: %+v", bpkt)
	}
	code, err := ParseTombArtifactsBuyShopItemResult([]byte{TombArtifactsResultSuccess})
	if err != nil || code != TombArtifactsResultSuccess {
		t.Fatalf("ParseTombArtifactsBuyShopItemResult = (%d, %v)", code, err)
	}

	if _, err := ParseTombArtifactsMainPanel([]byte{0x00}); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload, got %v", err)
	}
	if _, ok := GetTombArtifactsShopGoodByItemID(10018); !ok {
		t.Fatal("expected item 10018 (寻缘诀) in TombArtifactsShopCatalog")
	}
}
