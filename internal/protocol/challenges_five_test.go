package protocol

import "testing"

func TestFiveChallengeProtocols(t *testing.T) {
	// 1. LinkFatePve (233)
	if p := BuildLinkFatePveFightPacket(7); p.ActionID != ActionIDLinkFatePveFight || len(p.Payload) != 1 || p.Payload[0] != 7 {
		t.Fatalf("unexpected LinkFatePve fight pkt: %+v", p)
	}
	w := NewWriter()
	w.WriteUint16(2)
	w.WriteInt8(1)
	w.WriteInt8(3)
	w.WriteInt8(2)
	w.WriteInt8(2)
	lf, err := ParseLinkFatePveInfo(w.Bytes())
	if err != nil || len(lf) != 2 || lf[0].SeqID != 1 || lf[0].Star != 3 || lf[1].Star != 2 {
		t.Fatalf("ParseLinkFatePveInfo failed: %+v err=%v", lf, err)
	}
	if len(LinkFatePveStages) != 25 {
		t.Fatalf("expected 25 LinkFatePve stages, got %d", len(LinkFatePveStages))
	}

	// 2. ForbiddenArea (198)
	w = NewWriter()
	w.WriteInt8(51)
	w.WriteInt16(120)
	w.WriteInt32(9001)
	w.WriteInt8(11)
	fa, err := ParseForbiddenAreaInfo(w.Bytes())
	if err != nil || !fa.AllCleared() || fa.Aura != 120 || fa.BoxID != 9001 {
		t.Fatalf("ParseForbiddenAreaInfo failed: %+v err=%v", fa, err)
	}

	// 3. UnlimitChallenge (169)
	w = NewWriter()
	w.WriteUint8(UnlimitChallengeCanChallenge)
	w.WriteInt16(12)
	w.WriteUint16(1)
	w.WriteUint8(UnlimitChallengeAddAttack)
	w.WriteInt8(15)
	w.WriteInt8(3)
	w.WriteInt8(5) // star
	w.WriteInt32(2)
	w.WriteInt16(4) // award_box
	w.WriteUint16(1)
	w.WriteInt16(11)
	w.WriteInt32(3)
	w.WriteInt32(33) // total_star
	w.WriteInt16(0)  // end_box
	uc, err := ParseUnlimitChallengeInfo(w.Bytes())
	if err != nil || uc.State != UnlimitChallengeCanChallenge || uc.CurLevel != 12 || uc.Star != 5 || len(uc.Additions) != 1 || uc.TotalStar != 33 {
		t.Fatalf("ParseUnlimitChallengeInfo failed: %+v err=%v", uc, err)
	}

	// 4. CircleWar (108)
	w = NewWriter()
	w.WriteUint8(CircleWarSuccess)
	w.WriteInt8(7)
	w.WriteInt8(3)
	cw, err := ParseCircleWarInfo(w.Bytes())
	if err != nil || cw.Result != CircleWarSuccess || cw.Level != 7 || cw.Barrier != 3 {
		t.Fatalf("ParseCircleWarInfo failed: %+v err=%v", cw, err)
	}
	w = NewWriter()
	w.WriteUint8(CircleWarSuccess)
	w.WriteInt8(7)
	w.WriteInt8(4)
	w.WriteInt16(10)
	w.WriteInt16(20)
	w.WriteInt16(30)
	w.WriteInt16(40)
	w.WriteInt16(5)
	cwr, err := ParseCircleWarChallenge(w.Bytes())
	if err != nil || cwr.Barrier != 4 || cwr.XueHunShiNum != 40 {
		t.Fatalf("ParseCircleWarChallenge failed: %+v err=%v", cwr, err)
	}

	// 5. ImmortalFantasy (102)
	if len(ImmortalFantasyStages) != 59 {
		t.Fatalf("expected 59 ImmortalFantasy stages, got %d", len(ImmortalFantasyStages))
	}
	stStep, ok := LookupImmortalFantasyStep(3, 3, 2)
	if !ok || !stStep.IsBox() || stStep.BoxesID != 1 {
		t.Fatalf("unexpected step (3,3,2): %+v ok=%v", stStep, ok)
	}
	w = NewWriter()
	w.WriteInt32(2)
	w.WriteInt8(3)
	w.WriteInt8(1)
	w.WriteInt8(4)
	w.WriteInt8(1)
	w.WriteInt8(0)
	w.WriteInt32(100)
	w.WriteInt8(5)
	w.WriteInt8(0)
	w.WriteInt8(1)
	w.WriteInt8(0)
	ifi, err := ParseImmortalFantasyInfo(w.Bytes())
	if err != nil || ifi.MissionSeqID != 2 || ifi.StageID != 3 || ifi.Sequence != 4 || ifi.RemainChallengeTimes != 5 || !ifi.NeedPSS || ifi.AllComplete {
		t.Fatalf("ParseImmortalFantasyInfo failed: %+v err=%v", ifi, err)
	}
}
