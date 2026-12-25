package protocol

import "testing"

func TestEudemonsInvadePanel_RoundTripAndAllCompleted(t *testing.T) {
	pkt := BuildEudemonsInvadePanelPacket()
	if pkt.ActionID != ActionIDHuanshouInvadeInfo || len(pkt.Payload) != 0 || pkt.HasPrevAct {
		t.Fatalf("unexpected 696/0 request pkt: %+v", pkt)
	}

	rounds := make([]EudemonsInvadeRound, 0, EudemonsInvadeTotalRounds)
	for i := 1; i <= EudemonsInvadeTotalRounds; i++ {
		rounds = append(rounds, EudemonsInvadeRound{RoundID: int32(i), IsGetAward: 1, IsComplete: 1})
	}
	respPkt := BuildEudemonsInvadePanelResultPacket(&EudemonsInvadePanel{
		Result:     EudemonsInvadeSuccess,
		Rounds:     rounds,
		NowStageID: 15,
	})
	got, err := ParseEudemonsInvadePanel(respPkt.Payload)
	if err != nil {
		t.Fatalf("ParseEudemonsInvadePanel failed: %v", err)
	}
	if !got.AllCompleted() || got.NowStageID != 15 {
		t.Fatalf("expected AllCompleted=true stage=15, got %+v", got)
	}
	c, a := got.CompletedCount()
	if c != 60 || a != 60 {
		t.Fatalf("expected 60/60, got %d/%d", c, a)
	}

	// 未全通场景
	rounds[59].IsComplete = 0
	respPkt2 := BuildEudemonsInvadePanelResultPacket(&EudemonsInvadePanel{
		Result:     EudemonsInvadeSuccess,
		Rounds:     rounds,
		NowStageID: 15,
	})
	got2, err := ParseEudemonsInvadePanel(respPkt2.Payload)
	if err != nil || got2.AllCompleted() {
		t.Fatalf("expected AllCompleted=false when round 60 incomplete, got %+v err=%v", got2, err)
	}
}
