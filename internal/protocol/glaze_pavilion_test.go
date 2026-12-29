package protocol

import "testing"

func TestGlazePavilionPacketsAndParsers(t *testing.T) {
	// get_state (799/0)
	w0 := NewWriter()
	w0.WriteInt32(4)
	w0.WriteInt8(1)
	st, err := ParseGlazePavilionGetState(w0.Bytes())
	if err != nil || st.Season != 4 || !st.IsReceive {
		t.Fatalf("unexpected state: %+v err=%v", st, err)
	}

	// main_panel_info (799/1)
	w1 := NewWriter()
	w1.WriteInt32(4)
	w1.WriteInt32(1)
	w1.WriteUint16(2)
	w1.WriteInt32(64)
	w1.WriteInt32(65)
	w1.WriteUint16(1)
	w1.WriteInt32(1)
	w1.WriteInt32(120)
	w1.WriteInt8(1)
	w1.WriteInt8(0)
	w1.WriteInt32(340)
	mp, err := ParseGlazePavilionMainPanelInfo(w1.Bytes())
	if err != nil || mp.Season != 4 || mp.Round != 1 || mp.NowScore != 340 || !mp.DailyTaskReceive || mp.LimitedBuyReceive {
		t.Fatalf("unexpected main panel: %+v err=%v", mp, err)
	}
	if len(mp.ClaimedScoreIDs) != 2 || mp.ClaimedScoreIDs[0] != 64 || len(mp.ScoreTasks) != 1 || mp.ScoreTasks[0].Score != 120 {
		t.Fatalf("unexpected main panel lists: %+v", mp)
	}

	// daily_task_info (799/3)
	w3 := NewWriter()
	w3.WriteUint16(2)
	w3.WriteInt32(16)
	w3.WriteInt32(1050)
	w3.WriteInt8(0)
	w3.WriteInt32(17)
	w3.WriteInt32(1050)
	w3.WriteInt8(1)
	tasks, err := ParseGlazePavilionDailyTaskInfo(w3.Bytes())
	if err != nil || len(tasks) != 2 || tasks[0].DailyTaskID != 16 || tasks[0].IsGet || !tasks[1].IsGet {
		t.Fatalf("unexpected daily tasks: %+v err=%v", tasks, err)
	}

	// limited_buy_info (799/7)
	w7 := NewWriter()
	w7.WriteInt32(0)
	w7.WriteUint16(1)
	w7.WriteInt32(25)
	w7.WriteInt32(1)
	lim, err := ParseGlazePavilionLimitedBuyInfo(w7.Bytes())
	if err != nil || lim.ChargeIngot != 0 || lim.BuyTimes[25] != 1 {
		t.Fatalf("unexpected limited buy info: %+v err=%v", lim, err)
	}

	// Verify catalog formulas match GlazePavilionTypeData
	s4Tasks := GlazePavilionDailyTasksForSeason(4)
	if len(s4Tasks) != 5 || s4Tasks[0].ID != 16 || s4Tasks[4].ID != 20 {
		t.Fatalf("unexpected season 4 daily task IDs: %+v", s4Tasks)
	}
	s4r3Awards := GlazePavilionScoreAwardsForRound(4, 3)
	if len(s4r3Awards) != 7 || s4r3Awards[0].ID != 78 || s4r3Awards[6].ID != 84 || s4r3Awards[6].NeedScore != 3000 {
		t.Fatalf("unexpected season 4 round 3 score award IDs: %+v", s4r3Awards)
	}
	if id, ok := GlazePavilionFreeGiftID(4); !ok || id != 25 {
		t.Fatalf("unexpected free gift id for season 4: id=%d ok=%v", id, ok)
	}
	if _, ok := GlazePavilionFreeGiftID(99); ok {
		t.Fatalf("expected unknown season 99 to not allow free gift id")
	}
}
