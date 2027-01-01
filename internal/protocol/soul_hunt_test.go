package protocol

import "testing"

func TestSoulHuntProtocol_SkillTaskBlessRoundTrip(t *testing.T) {
	// 1. 669/3 challenge_panel
	w := NewWriter()
	w.WriteUint8(SoulHuntSuccess)
	w.WriteInt32(120) // top_kill
	w.WriteInt32(15)  // rank
	w.WriteInt32(10)  // rank_perc
	w.WriteInt32(5)   // next_rank_perc
	w.WriteInt32(150) // next_need_kill
	w.WriteInt32(3)   // left_times
	w.WriteInt32(0)   // buy_times
	w.WriteInt32(50)  // cost_ingot
	w.WriteInt32(0)   // award_flag
	w.WriteInt32(1)   // have_award_task
	w.WriteUint16(0)  // auto_fight_result
	ch, err := ParseSoulHuntChallengePanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseSoulHuntChallengePanel: %v", err)
	}
	if !ch.HasDetail || ch.TopKill != 120 || ch.LeftTimes != 3 || ch.HaveAwardTask != 1 {
		t.Fatalf("unexpected challenge panel: %+v", ch)
	}
	// 兼容 1 字节测试桩
	shortCh, err := ParseSoulHuntChallengePanel([]byte{SoulHuntSuccess})
	if err != nil || shortCh.HasDetail || shortCh.Result != SoulHuntSuccess {
		t.Fatalf("unexpected short challenge panel: %+v, err=%v", shortCh, err)
	}

	// 2. 669/6 skill_panel + 669/7 skill_upgrade
	ws := NewWriter()
	ws.WriteUint8(SoulHuntSuccess)
	ws.WriteInt32(18) // left_potential
	ws.WriteUint16(2)
	ws.WriteInt32(1)
	ws.WriteInt32(5)
	ws.WriteInt32(5)
	ws.WriteInt32(12)
	sp, err := ParseSoulHuntSkillPanel(ws.Bytes())
	if err != nil {
		t.Fatalf("ParseSoulHuntSkillPanel: %v", err)
	}
	if sp.LeftPotential != 18 || sp.SkillLevels[1] != 5 || sp.SkillLevels[5] != 12 {
		t.Fatalf("unexpected skill panel: %+v", sp)
	}
	upPkt := BuildSoulHuntSkillUpgradePacket([]int32{8, 6, 5})
	if upPkt.ActionID != ActionIDSoulHuntSkillUpgrade || !upPkt.HasPrevAct {
		t.Fatalf("unexpected skill upgrade packet header: %+v", upPkt)
	}
	if len(upPkt.Payload) != 2+3*4+4 {
		t.Fatalf("skill upgrade payload len = %d, want %d", len(upPkt.Payload), 2+3*4+4)
	}

	// 3. 669/9 task_panel + 669/10 get_task_award
	wt := NewWriter()
	wt.WriteUint8(SoulHuntSuccess)
	wt.WriteUint16(2)
	wt.WriteInt32(1)
	wt.WriteInt32(85)
	wt.WriteInt32(2)
	wt.WriteInt32(60)
	wt.WriteUint16(2)
	wt.WriteInt32(1)
	wt.WriteInt32(2)
	tp, err := ParseSoulHuntTaskPanel(wt.Bytes())
	if err != nil {
		t.Fatalf("ParseSoulHuntTaskPanel: %v", err)
	}
	if tp.KillByType[1] != 85 || tp.KillByType[2] != 60 || !tp.Claimed[1] || !tp.Claimed[2] || tp.Claimed[3] {
		t.Fatalf("unexpected task panel: %+v", tp)
	}
	wta := NewWriter()
	wta.WriteUint8(SoulHuntSuccess)
	wta.WriteInt32(14)
	wta.WriteInt32(3200)
	ta, err := ParseSoulHuntTaskAwardResp(wta.Bytes())
	if err != nil || ta.PhantomLevel != 14 || ta.Exp != 3200 {
		t.Fatalf("unexpected task award resp: %+v, err=%v", ta, err)
	}

	// 4. 672/0 bless_main_panel + 672/2 bless_get_award
	wb := NewWriter()
	wb.WriteInt32(12)  // now_level
	wb.WriteInt32(0)   // today_charge_ingot
	wb.WriteInt32(500) // need_charge_ingot
	wb.WriteUint8(0)   // is_active = false
	wb.WriteInt32(15)  // up_level
	wb.WriteUint16(2)  // 2 tiers
	// tier 10: 1 free unclaimed + 1 paid unclaimed
	wb.WriteInt32(10)
	wb.WriteUint16(2)
	wb.WriteInt32(101)
	wb.WriteInt32(2016)
	wb.WriteInt32(5)
	wb.WriteUint8(1) // is_free
	wb.WriteUint8(0) // is_get
	wb.WriteInt32(102)
	wb.WriteInt32(2017)
	wb.WriteInt32(10)
	wb.WriteUint8(0) // paid
	wb.WriteUint8(0) // is_get
	// tier 15 (locked): 1 free unclaimed
	wb.WriteInt32(15)
	wb.WriteUint16(1)
	wb.WriteInt32(151)
	wb.WriteInt32(2016)
	wb.WriteInt32(8)
	wb.WriteUint8(1)
	wb.WriteUint8(0)
	bp, err := ParseSoulHuntBlessPanel(wb.Bytes())
	if err != nil {
		t.Fatalf("ParseSoulHuntBlessPanel: %v", err)
	}
	if bp.NowLevel != 12 || bp.IsActive || len(bp.Items) != 3 {
		t.Fatalf("unexpected bless panel: %+v", bp)
	}
	if !bp.Items[0].IsFree || bp.Items[0].IsGet || bp.Items[1].IsFree || bp.Items[2].Level != 15 {
		t.Fatalf("unexpected bless items: %+v", bp.Items)
	}
	bgPkt := BuildSoulHuntBlessGetAwardPacket(10, 101)
	if bgPkt.ActionID != ActionIDSoulHuntBlessGetAward || !bgPkt.HasPrevAct || len(bgPkt.Payload) != 12 {
		t.Fatalf("unexpected bless get_award pkt: %+v", bgPkt)
	}
}
