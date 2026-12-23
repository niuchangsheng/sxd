package protocol

import "testing"

func encodeSkyPalacePanelForTest(p *SkyPalacePanel) []byte {
	w := NewWriter()
	w.WriteInt16(p.Stage)
	w.WriteInt8(p.Level)
	w.WriteInt8(p.MaxLevel)
	w.WriteInt64(p.PracticExp)
	w.WriteInt64(p.MaxPracticExp)
	w.WriteInt32(p.Speed)
	w.WriteInt32(p.NextSpeed)
	w.WriteInt32(p.BreakTime)
	w.WriteInt32(p.BreakProb)
	w.WriteUint16(uint16(len(p.MedicineList)))
	for _, m := range p.MedicineList {
		w.WriteInt32(m.ItemID)
		w.WriteInt32(m.Num)
	}
	w.WriteInt32(p.Times)
	w.WriteInt32(p.MaxTimes)
	w.WriteInt32(p.CanCallBackTimes)
	w.WriteInt32(p.CallBackNeedIngot)
	w.WriteInt64(p.GrandTotalExp)
	w.WriteInt32(p.TranTimes)
	w.WriteInt32(p.MaxTranTimes)
	w.WriteInt32(p.SupplementTranTimes)
	w.WriteInt32(p.MaxSupplementTranTimes)
	w.WriteInt32(p.SupplementNeedIngot)
	w.WriteInt32(p.RecoverTime)
	w.WriteInt32(p.RecoverConsume)
	w.WriteInt32(p.NowConsume)
	w.WriteInt32(p.MedicineRate)
	w.WriteInt32(p.TranRate)
	w.WriteInt8(p.IsWeekendDiscount)
	w.WriteInt32(p.BenchmarkValue)
	w.WriteInt32(p.MindsetBonus)
	w.WriteInt64(p.MindsetBonusExp)
	w.WriteInt32(p.MindsetValue)
	w.WriteInt32(p.MindsetAwardTimes)
	w.WriteInt8(p.UseMedicineTimeLimit)
	return w.Bytes()
}

func TestSkyPalacePacketBuilders(t *testing.T) {
	if pkt := BuildSkyPalaceMainPanelPacket(); pkt.ActionID != ActionIDSkyPalaceMainPanel || len(pkt.Payload) != 0 {
		t.Fatalf("unexpected main panel pkt: act=0x%08x len=%d", pkt.ActionID, len(pkt.Payload))
	}
	if pkt := BuildSkyPalaceBreakThroughPacket(); pkt.ActionID != ActionIDSkyPalaceBreakThrough || len(pkt.Payload) != 0 {
		t.Fatalf("unexpected break through pkt: act=0x%08x len=%d", pkt.ActionID, len(pkt.Payload))
	}
	if pkt := BuildSkyPalaceClosePanelPacket(); pkt.ActionID != ActionIDSkyPalaceClosePanel || len(pkt.Payload) != 0 {
		t.Fatalf("unexpected close panel pkt: act=0x%08x len=%d", pkt.ActionID, len(pkt.Payload))
	}
}

func TestParseSkyPalaceMainPanel(t *testing.T) {
	want := &SkyPalacePanel{
		Stage:         12,
		Level:         4,
		MaxLevel:      9,
		PracticExp:    9876543210,
		MaxPracticExp: 9000000000,
		Speed:         1200,
		NextSpeed:     1350,
		BreakTime:     0,
		BreakProb:     75,
		MedicineList: []SkyPalaceMedicineEntry{
			{ItemID: 8308, Num: 12},
			{ItemID: 8309, Num: 3},
		},
		Times:                  5,
		MaxTimes:               15,
		CanCallBackTimes:       2,
		CallBackNeedIngot:      20,
		GrandTotalExp:          123456789012,
		TranTimes:              1,
		MaxTranTimes:           3,
		SupplementTranTimes:    0,
		MaxSupplementTranTimes: 2,
		SupplementNeedIngot:    50,
		RecoverTime:            1800,
		RecoverConsume:         2,
		NowConsume:             150,
		MedicineRate:           100,
		TranRate:               100,
		IsWeekendDiscount:      1,
		BenchmarkValue:         80,
		MindsetBonus:           120,
		MindsetBonusExp:        240,
		MindsetValue:           350,
		MindsetAwardTimes:      1,
		UseMedicineTimeLimit:   1,
	}

	raw := encodeSkyPalacePanelForTest(want)
	got, err := ParseSkyPalaceMainPanel(raw)
	if err != nil {
		t.Fatalf("ParseSkyPalaceMainPanel failed: %v", err)
	}
	if got.Stage != want.Stage || got.Level != want.Level || got.MaxLevel != want.MaxLevel {
		t.Fatalf("stage/level mismatch: got=(%d,%d/%d)", got.Stage, got.Level, got.MaxLevel)
	}
	if got.PracticExp != want.PracticExp || got.MaxPracticExp != want.MaxPracticExp {
		t.Fatalf("exp mismatch: got=%d/%d", got.PracticExp, got.MaxPracticExp)
	}
	if got.BreakProb != want.BreakProb || got.RecoverTime != want.RecoverTime || got.NowConsume != want.NowConsume {
		t.Fatalf("break fields mismatch: prob=%d recover=%d consume=%d", got.BreakProb, got.RecoverTime, got.NowConsume)
	}
	if len(got.MedicineList) != 2 || got.MedicineList[0].ItemID != 8308 || got.MedicineList[1].Num != 3 {
		t.Fatalf("medicine_list mismatch: %+v", got.MedicineList)
	}
	if got.MindsetBonusExp != want.MindsetBonusExp || got.UseMedicineTimeLimit != want.UseMedicineTimeLimit {
		t.Fatalf("tail fields mismatch: bonusExp=%d limit=%d", got.MindsetBonusExp, got.UseMedicineTimeLimit)
	}

	// 空丹药列表也应正常解析
	emptyWant := *want
	emptyWant.MedicineList = nil
	if _, err := ParseSkyPalaceMainPanel(encodeSkyPalacePanelForTest(&emptyWant)); err != nil {
		t.Fatalf("ParseSkyPalaceMainPanel empty medicine list failed: %v", err)
	}

	// 截断载荷应返回错误
	if _, err := ParseSkyPalaceMainPanel(raw[:len(raw)-1]); err == nil {
		t.Fatalf("expected error on truncated payload")
	}
}

func TestParseSkyPalaceActionCodeAndStages(t *testing.T) {
	code, err := ParseSkyPalaceActionCode([]byte{SkyPalaceBreakThroughFailed})
	if err != nil || code != SkyPalaceBreakThroughFailed {
		t.Fatalf("unexpected code=%d err=%v", code, err)
	}
	if SkyPalaceResultText(SkyPalaceBreakThroughFailed) == "" {
		t.Fatalf("empty result text")
	}
	if _, err := ParseSkyPalaceActionCode(nil); err == nil {
		t.Fatalf("expected error on empty payload")
	}

	if len(SkyPalaceStages) != int(SkyPalaceMaxStage) {
		t.Fatalf("expected %d stages, got %d", SkyPalaceMaxStage, len(SkyPalaceStages))
	}
	st1, ok := SkyPalaceStageByID(1)
	if !ok || st1.Name != "聚元境初期" || st1.BreakConsume != 10 || st1.BreakRecoverTime != 600 {
		t.Fatalf("unexpected stage 1: %+v ok=%v", st1, ok)
	}
	st57, ok := SkyPalaceStageByID(57)
	if !ok || st57.Name != "混元境后期" || st57.BreakConsume != 25 || st57.BreakRecoverTime != 7200 {
		t.Fatalf("unexpected stage 57: %+v ok=%v", st57, ok)
	}
	if got := SkyPalaceStageName(99); got != "第99阶" {
		t.Fatalf("unexpected fallback stage name: %q", got)
	}
}
