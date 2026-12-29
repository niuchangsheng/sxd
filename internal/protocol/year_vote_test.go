package protocol

import "testing"

func TestYearVotePacketsAndParsers(t *testing.T) {
	if pkt := BuildYearVotePartnerVotePanelPacket(); pkt.ActionID != ActionIDYearVotePartnerVotePanel || len(pkt.Payload) != 0 {
		t.Fatalf("unexpected partner_vote_panel packet: %+v", pkt)
	}
	if pkt := BuildYearVotePartnerVotePacket(571); pkt.ActionID != ActionIDYearVotePartnerVote {
		t.Fatalf("unexpected partner_vote packet action: %#x", pkt.ActionID)
	} else {
		r := NewReader(pkt.Payload)
		gotID, err := r.ReadInt32()
		if err != nil || gotID != 571 || r.Remaining() != 0 {
			t.Fatalf("unexpected partner_vote payload: id=%d err=%v rem=%d", gotID, err, r.Remaining())
		}
	}
	if pkt := BuildYearVoteGetPartnerVoteAwardPacket(2); pkt.ActionID != ActionIDYearVoteGetPartnerVoteAward {
		t.Fatalf("unexpected get_partner_vote_award action: %#x", pkt.ActionID)
	} else {
		r := NewReader(pkt.Payload)
		gotID, err := r.ReadInt32()
		if err != nil || gotID != 2 || r.Remaining() != 0 {
			t.Fatalf("unexpected get_partner_vote_award payload: id=%d err=%v rem=%d", gotID, err, r.Remaining())
		}
	}

	// Build a full 725/3 response payload
	w := NewWriter()
	w.WriteUint8(YearVoteResultSuccess)
	w.WriteInt32(2)  // left_vote_times
	w.WriteInt32(10) // total_vote_times
	w.WriteUint16(2) // partner_list len
	w.WriteInt32(337)
	w.WriteInt32(1)
	w.WriteInt32(1)
	w.WriteInt32(9988)
	w.WriteInt32(571)
	w.WriteInt32(2)
	w.WriteInt32(0)
	w.WriteInt32(8877)
	w.WriteUint16(2) // get_award_list len
	w.WriteInt32(1)
	w.WriteInt32(2)

	panel, err := ParseYearVotePartnerVotePanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseYearVotePartnerVotePanel failed: %v", err)
	}
	if panel.Result != YearVoteResultSuccess || panel.LeftVoteTimes != 2 || panel.TotalVoteTimes != 10 {
		t.Fatalf("unexpected panel header: %+v", panel)
	}
	if len(panel.Partners) != 2 || panel.Partners[0].RoleID != 337 || panel.Partners[0].VoteNum != 9988 || panel.Partners[1].RoleID != 571 {
		t.Fatalf("unexpected partners: %+v", panel.Partners)
	}
	if len(panel.ClaimedAwardIDs) != 2 || panel.ClaimedAwardIDs[0] != 1 || panel.ClaimedAwardIDs[1] != 2 {
		t.Fatalf("unexpected claimed awards: %+v", panel.ClaimedAwardIDs)
	}

	// Short error-only payload (e.g. STEP_ERROR when event is closed)
	errPanel, err := ParseYearVotePartnerVotePanel([]byte{YearVoteResultStepError})
	if err != nil || errPanel.Result != YearVoteResultStepError {
		t.Fatalf("expected graceful STEP_ERROR parse, got panel=%+v err=%v", errPanel, err)
	}

	if code, err := ParseYearVoteResult([]byte{YearVoteResultNoVoteTimes}); err != nil || code != YearVoteResultNoVoteTimes {
		t.Fatalf("unexpected ParseYearVoteResult: code=%d err=%v", code, err)
	}
}
