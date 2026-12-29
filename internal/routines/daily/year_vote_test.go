package daily

import (
	"context"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func encodeYearVotePanelForTest(result uint8, leftVotes, totalVotes int32, partners []protocol.YearVotePartnerEntry, claimed []int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(result)
	if result != protocol.YearVoteResultSuccess && len(partners) == 0 {
		return w.Bytes()
	}
	w.WriteInt32(leftVotes)
	w.WriteInt32(totalVotes)
	w.WriteUint16(uint16(len(partners)))
	for _, p := range partners {
		w.WriteInt32(p.RoleID)
		w.WriteInt32(p.Rank)
		w.WriteInt32(p.LeadFlag)
		w.WriteInt32(p.VoteNum)
	}
	w.WriteUint16(uint16(len(claimed)))
	for _, id := range claimed {
		w.WriteInt32(id)
	}
	return w.Bytes()
}

func TestYearVoteRoutine_VotesLinglongTwiceAndClaimsAward(t *testing.T) {
	var mu sync.Mutex
	leftVotes := int32(2)
	totalVotes := int32(2)
	partners := []protocol.YearVotePartnerEntry{
		{RoleID: 550, Rank: 1, LeadFlag: 1, VoteNum: 5000},
		{RoleID: 571, Rank: 2, LeadFlag: 0, VoteNum: 4200}, // 佛玲珑 (fallback 映射识别为玲珑)
	}
	var votedRoleIDs []int32
	var claimedAwardIDs []int32

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDYearVotePartnerVotePanel:
			return protocol.NewPacket(req.ActionID, encodeYearVotePanelForTest(
				protocol.YearVoteResultSuccess, leftVotes, totalVotes, partners, claimedAwardIDs,
			))
		case protocol.ActionIDYearVotePartnerVote:
			r := protocol.NewReader(req.Payload)
			rid, _ := r.ReadInt32()
			votedRoleIDs = append(votedRoleIDs, rid)
			leftVotes--
			totalVotes++
			return protocol.NewPacket(req.ActionID, []byte{protocol.YearVoteResultSuccess})
		case protocol.ActionIDYearVoteGetPartnerVoteAward:
			r := protocol.NewReader(req.Payload)
			aid, _ := r.ReadInt32()
			claimedAwardIDs = append(claimedAwardIDs, aid)
			return protocol.NewPacket(req.ActionID, []byte{protocol.YearVoteResultSuccess})
		default:
			t.Fatalf("unexpected action: %#x", req.ActionID)
			return nil
		}
	})
	defer cleanup()

	rt := NewYearVoteRoutine(DefaultYearVoteConfig())
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(votedRoleIDs) != 2 || votedRoleIDs[0] != 571 || votedRoleIDs[1] != 571 {
		t.Fatalf("expected 2 votes for 玲珑(571), got %v", votedRoleIDs)
	}
	// totalVotes reached 4 -> should claim award tier 1 (4 votes)
	if len(claimedAwardIDs) != 1 || claimedAwardIDs[0] != 1 {
		t.Fatalf("expected tier 1 award claimed at 4 votes, got %v", claimedAwardIDs)
	}
}

func TestYearVoteRoutine_NotOpenAndTargetMissingSafe(t *testing.T) {
	// Case 1: STEP_ERROR -> StatusNotOpen, zero vote calls
	var mu sync.Mutex
	voteCalls := 0
	sess1, cleanup1 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		if req.ActionID == protocol.ActionIDYearVotePartnerVotePanel {
			return protocol.NewPacket(req.ActionID, []byte{protocol.YearVoteResultStepError})
		}
		voteCalls++
		return protocol.NewPacket(req.ActionID, []byte{protocol.YearVoteResultSuccess})
	})
	defer cleanup1()

	var reported scheduler.RoutineProgress
	ctx1 := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})
	if err := NewYearVoteRoutine(DefaultYearVoteConfig()).Execute(ctx1, sess1, nil); err != nil {
		t.Fatalf("unexpected err on STEP_ERROR: %v", err)
	}
	if reported.StatusHint != scheduler.StatusNotOpen || voteCalls != 0 {
		t.Fatalf("expected StatusNotOpen and 0 vote calls, got status=%s calls=%d", reported.StatusHint, voteCalls)
	}

	// Case 2: Target partner not in candidate list -> NEVER blindly vote another partner
	sess2, cleanup2 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		if req.ActionID == protocol.ActionIDYearVotePartnerVotePanel {
			return protocol.NewPacket(req.ActionID, encodeYearVotePanelForTest(
				protocol.YearVoteResultSuccess, 2, 0,
				[]protocol.YearVotePartnerEntry{{RoleID: 99999, Rank: 1, VoteNum: 100}},
				nil,
			))
		}
		voteCalls++
		return protocol.NewPacket(req.ActionID, []byte{protocol.YearVoteResultSuccess})
	})
	defer cleanup2()

	if err := NewYearVoteRoutine(DefaultYearVoteConfig()).Execute(context.Background(), sess2, nil); err != nil {
		t.Fatalf("unexpected err when target missing: %v", err)
	}
	if voteCalls != 0 {
		t.Fatalf("expected 0 vote calls when target partner missing, got %d", voteCalls)
	}
}
