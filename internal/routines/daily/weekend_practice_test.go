package daily

import (
	"testing"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
)

func TestSelectWeekendPracticeCandidate(t *testing.T) {
	cands := []protocol.WeekendPracticeCandidate{
		{PlayerRoleID: 101, RoleID: 11, Level: 300, State: protocol.WeekendPracticeRoleIdle},
		{PlayerRoleID: 102, RoleID: 12, Level: 281, State: protocol.WeekendPracticeRoleIdle},
		{PlayerRoleID: 103, RoleID: 13, Level: 1, State: protocol.WeekendPracticeRoleIdle},
		{PlayerRoleID: 104, RoleID: 14, Level: 150, State: protocol.WeekendPracticeRoleBusy},
	}
	names := map[int32]string{
		11: "佛李逍遥",
		12: "圣宇文拓",
		13: "仙水灵",
		14: "玲珑",
	}
	nameOf := func(rid int32) string { return names[rid] }

	chosen, ok := SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣宇文拓", "仙水灵"},
	}, nameOf, map[int32]bool{})
	if !ok || chosen.PlayerRoleID != 102 {
		t.Fatalf("expected 圣宇文拓 (102), got ok=%v chosen=%+v", ok, chosen)
	}

	chosen2, ok := SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣宇文拓", "仙水灵"},
	}, nameOf, map[int32]bool{102: true})
	if !ok || chosen2.PlayerRoleID != 103 {
		t.Fatalf("expected 仙水灵 (103), got ok=%v chosen=%+v", ok, chosen2)
	}

	fbFalse := false
	_, ok = SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣姜子牙"},
		AutoFallback: &fbFalse,
	}, nameOf, map[int32]bool{})
	if ok {
		t.Fatal("expected false when auto_fallback=false and no configured partner matches")
	}

	chosen3, ok := SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{}, nameOf, map[int32]bool{})
	if !ok || chosen3.PlayerRoleID != 103 {
		t.Fatalf("expected lowest non-max idle partner 仙水灵 (103), got ok=%v chosen=%+v", ok, chosen3)
	}
}
