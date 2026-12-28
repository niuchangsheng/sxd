package protocol

import (
	"errors"
	"testing"
)

func encodeNewYearComingCrackerPanel(p *NewYearComingCrackerPanel) []byte {
	w := NewWriter()
	w.WriteUint16(uint16(len(p.LitGridIDs)))
	for _, g := range p.LitGridIDs {
		w.WriteInt8(g)
	}
	w.WriteUint16(uint16(len(p.AwardItems)))
	for _, it := range p.AwardItems {
		w.WriteInt32(it.ItemID)
		w.WriteInt32(it.ItemNum)
		w.WriteUint16(uint16(len(it.Grids)))
		for _, g := range it.Grids {
			w.WriteInt8(g.GridID)
			if g.IsLight {
				w.WriteInt8(1)
			} else {
				w.WriteInt8(0)
			}
		}
	}
	w.WriteInt32(p.ActValue)
	w.WriteUint16(uint16(len(p.ActAwards)))
	for _, aw := range p.ActAwards {
		w.WriteInt8(aw.ID)
		w.WriteUint16(uint16(len(aw.Items)))
		for _, it := range aw.Items {
			w.WriteInt32(it.ItemID)
			w.WriteInt32(it.ItemNum)
		}
		w.WriteInt32(aw.NeedActValue)
		if aw.IsGet {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	w.WriteInt32(p.Score)
	w.WriteUint16(uint16(len(p.ScoreAwards)))
	for _, sw := range p.ScoreAwards {
		w.WriteInt8(sw.ID)
		w.WriteUint16(uint16(len(sw.Items)))
		for _, it := range sw.Items {
			w.WriteInt32(it.ItemID)
			w.WriteInt32(it.ItemNum)
		}
		w.WriteInt32(sw.NeedScore)
		if sw.IsGet {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	w.WriteInt32(p.MatchCount)
	return w.Bytes()
}

func TestNewYearComingCrackerMainPanelCodec(t *testing.T) {
	pkt := BuildNewYearComingCrackerMainPanelPacket()
	if pkt.ActionID != ActionIDNewYearComingCrackerMainPanel || len(pkt.Payload) != 0 {
		t.Fatalf("unexpected main_panel packet: action=%#x len=%d", pkt.ActionID, len(pkt.Payload))
	}

	want := &NewYearComingCrackerPanel{
		LitGridIDs: []int8{1, 2, 15, 60},
		AwardItems: []NewYearComingCrackerAwardItem{
			{
				ItemID:  4431,
				ItemNum: 1,
				Grids: []NewYearComingCrackerAwardGrid{
					{GridID: 1, IsLight: true},
					{GridID: 2, IsLight: true},
					{GridID: 11, IsLight: false},
					{GridID: 12, IsLight: false},
				},
			},
		},
		ActValue: 180,
		ActAwards: []NewYearComingCrackerActAward{
			{
				ID:           1,
				Items:        []NewYearComingCrackerItem{{ItemID: NewYearComingCrackerMatchItemID, ItemNum: 2}},
				NeedActValue: 50,
				IsGet:        true,
			},
			{
				ID:           2,
				Items:        []NewYearComingCrackerItem{{ItemID: NewYearComingCrackerMatchItemID, ItemNum: 3}},
				NeedActValue: 150,
				IsGet:        false,
			},
		},
		Score: 25,
		ScoreAwards: []NewYearComingCrackerScoreAward{
			{
				ID:        1,
				Items:     []NewYearComingCrackerItem{{ItemID: 2343, ItemNum: 20}},
				NeedScore: 20,
				IsGet:     false,
			},
		},
		MatchCount: 4,
	}

	got, err := ParseNewYearComingCrackerMainPanel(encodeNewYearComingCrackerPanel(want))
	if err != nil {
		t.Fatalf("ParseNewYearComingCrackerMainPanel failed: %v", err)
	}
	if got.ActValue != 180 || got.Score != 25 || got.MatchCount != 4 {
		t.Fatalf("scalar mismatch: got act=%d score=%d match=%d", got.ActValue, got.Score, got.MatchCount)
	}
	if len(got.LitGridIDs) != 4 || got.LitGridIDs[3] != 60 {
		t.Fatalf("LitGridIDs mismatch: %+v", got.LitGridIDs)
	}
	if len(got.AwardItems) != 1 || len(got.AwardItems[0].Grids) != 4 || got.AwardItems[0].Grids[2].IsLight {
		t.Fatalf("AwardItems mismatch: %+v", got.AwardItems)
	}
	if len(got.ActAwards) != 2 || !got.ActAwards[0].IsGet || got.ActAwards[1].IsGet {
		t.Fatalf("ActAwards mismatch: %+v", got.ActAwards)
	}
	if len(got.ScoreAwards) != 1 || got.ScoreAwards[0].NeedScore != 20 || got.ScoreAwards[0].IsGet {
		t.Fatalf("ScoreAwards mismatch: %+v", got.ScoreAwards)
	}

	// Truncated payload must return ErrInvalidPayload
	if _, err := ParseNewYearComingCrackerMainPanel([]byte{0x00, 0x01}); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload on truncated panel, got %v", err)
	}
}

func TestNewYearComingCrackerActionsCodec(t *testing.T) {
	lightPkt := BuildNewYearComingCrackerLightPacket(17)
	if lightPkt.ActionID != ActionIDNewYearComingCrackerLight || len(lightPkt.Payload) != 1 || lightPkt.Payload[0] != 17 {
		t.Fatalf("unexpected light packet: %+v", lightPkt)
	}
	actPkt := BuildNewYearComingCrackerGetActValueAwardPacket(3)
	if actPkt.ActionID != ActionIDNewYearComingCrackerGetActValueAward || len(actPkt.Payload) != 1 || actPkt.Payload[0] != 3 {
		t.Fatalf("unexpected act award packet: %+v", actPkt)
	}
	scorePkt := BuildNewYearComingCrackerGetScoreAwardPacket(2)
	if scorePkt.ActionID != ActionIDNewYearComingCrackerGetScoreAward || len(scorePkt.Payload) != 1 || scorePkt.Payload[0] != 2 {
		t.Fatalf("unexpected score award packet: %+v", scorePkt)
	}

	w := NewWriter()
	w.WriteUint8(NewYearComingCrackerResultSuccess)
	w.WriteUint16(2)
	w.WriteInt32(NewYearComingCrackerMatchItemID)
	w.WriteInt32(3)
	w.WriteInt32(2343)
	w.WriteInt32(20)

	res, err := ParseNewYearComingCrackerActionResult(w.Bytes())
	if err != nil {
		t.Fatalf("ParseNewYearComingCrackerActionResult failed: %v", err)
	}
	if res.Result != NewYearComingCrackerResultSuccess || len(res.Awards) != 2 || res.Awards[0].ItemNum != 3 {
		t.Fatalf("unexpected action result: %+v", res)
	}

	// Non-success with only 1-byte code should still parse cleanly
	resErr, err := ParseNewYearComingCrackerActionResult([]byte{NewYearComingCrackerResultNoEnoughMatch})
	if err != nil {
		t.Fatalf("unexpected error on 1-byte non-success payload: %v", err)
	}
	if resErr.Result != NewYearComingCrackerResultNoEnoughMatch || len(resErr.Awards) != 0 {
		t.Fatalf("unexpected 1-byte result: %+v", resErr)
	}

	if _, err := ParseNewYearComingCrackerActionResult(nil); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload on empty action payload, got %v", err)
	}
}
