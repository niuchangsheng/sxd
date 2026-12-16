package protocol

import "testing"

func TestParseSaUnionWorshipPanel(t *testing.T) {
	w := NewWriter()
	expected := []int32{1, 3, 21, 5000000, 20, 1, 2, 200, 300, 100, 200}
	for _, v := range expected {
		w.WriteInt32(v)
	}
	got, err := ParseSaUnionWorshipPanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseSaUnionWorshipPanel error: %v", err)
	}
	if len(got) != len(expected) {
		t.Fatalf("len = %d, want %d", len(got), len(expected))
	}
	for i := range expected {
		if got[i] != expected[i] {
			t.Errorf("field[%d] = %d, want %d", i, got[i], expected[i])
		}
	}

	panel, err := ParseSaUnionWorshipPanelInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseSaUnionWorshipPanelInfo error: %v", err)
	}
	if panel.LeftCoinTimes != 1 || panel.LeftIngotTimes != 3 || panel.TotalTimes != 21 ||
		panel.CoinCost != 5000000 || panel.CoinExp != 200 || panel.CoinContribute != 100 || panel.IsUnavailable() {
		t.Fatalf("panel = %+v, unexpected", panel)
	}

	// 全 0 面板判定为不可用
	zeroPanel, err := ParseSaUnionWorshipPanelInfo(make([]byte, 44))
	if err != nil || !zeroPanel.IsUnavailable() {
		t.Fatalf("zeroPanel = (%+v, %v), want IsUnavailable=true", zeroPanel, err)
	}
}

func TestParseSaUnionWorshipPanel_InvalidLength(t *testing.T) {
	if _, err := ParseSaUnionWorshipPanel([]byte{1, 2, 3}); err == nil {
		t.Fatal("expected error for invalid length")
	}
}

func TestParseSaUnionWorshipResult(t *testing.T) {
	code, err := ParseSaUnionWorshipResult([]byte{SaUnionWorshipResultSuccess, 0, 0})
	if err != nil || code != SaUnionWorshipResultSuccess {
		t.Fatalf("got (%d, %v), want (%d, nil)", code, err, SaUnionWorshipResultSuccess)
	}
	if _, err := ParseSaUnionWorshipResult(nil); err == nil {
		t.Fatal("expected error for empty payload")
	}

	// 含奖励数组的完整成功回包
	w := NewWriter()
	w.WriteUint8(SaUnionWorshipResultSuccess)
	w.WriteUint16(2)
	w.WriteInt32(1740).WriteInt32(10)
	w.WriteInt32(3050).WriteInt32(80)
	resp, err := ParseSaUnionWorshipResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseSaUnionWorshipResponse error: %v", err)
	}
	if resp.Result != SaUnionWorshipResultSuccess || len(resp.Awards) != 2 || resp.Awards[0].ItemID != 1740 || resp.Awards[1].Count != 80 {
		t.Fatalf("resp = %+v, unexpected", resp)
	}

	// 失败码回包（仅 1 字节）
	failResp, err := ParseSaUnionWorshipResponse([]byte{SaUnionWorshipResultNoCoin})
	if err != nil || failResp.Result != SaUnionWorshipResultNoCoin || len(failResp.Awards) != 0 {
		t.Fatalf("failResp = (%+v, %v), want NO_COIN", failResp, err)
	}
}
