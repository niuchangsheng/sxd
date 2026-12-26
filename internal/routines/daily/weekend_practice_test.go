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

	// 显式配置了 partner_names 但未写 auto_fallback 时，默认不兜底，避免误选仙水灵
	_, ok = SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣姜子牙"},
	}, nameOf, map[int32]bool{})
	if ok {
		t.Fatal("expected false when partner_names is configured and auto_fallback is omitted")
	}

	// 显式配置 auto_fallback=false 时不兜底
	fbFalse := false
	_, ok = SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣姜子牙"},
		AutoFallback: &fbFalse,
	}, nameOf, map[int32]bool{})
	if ok {
		t.Fatal("expected false when auto_fallback=false and no configured partner matches")
	}

	// 显式配置 auto_fallback=true 时允许兜底选最低级未满级伙伴
	fbTrue := true
	chosenFallback, ok := SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣姜子牙"},
		AutoFallback: &fbTrue,
	}, nameOf, map[int32]bool{})
	if !ok || chosenFallback.PlayerRoleID != 103 {
		t.Fatalf("expected fallback 仙水灵 (103) when auto_fallback=true, got ok=%v chosen=%+v", ok, chosenFallback)
	}

	// 未配置任何指定伙伴且未写 auto_fallback 时，默认开启自动兜底
	chosen3, ok := SelectWeekendPracticeCandidate(cands, config.WeekendPracticeConfig{}, nameOf, map[int32]bool{})
	if !ok || chosen3.PlayerRoleID != 103 {
		t.Fatalf("expected lowest non-max idle partner 仙水灵 (103), got ok=%v chosen=%+v", ok, chosen3)
	}
}

func TestShouldStartOccupiedWeekendRoom(t *testing.T) {
	names := map[int32]string{
		12: "圣姜子牙",
		13: "仙水灵",
	}
	nameOf := func(rid int32) string { return names[rid] }

	roomWithShuiling := protocol.WeekendPracticeRoom{
		RoomID:        2,
		PracticeState: protocol.WeekendPracticeStateNone,
		Roles:         []protocol.WeekendPracticeRoomRole{{PlayerRoleID: 203, RoleID: 13, Level: 164}},
	}
	roomWithJiang := protocol.WeekendPracticeRoom{
		RoomID:        1,
		PracticeState: protocol.WeekendPracticeStateNone,
		Roles:         []protocol.WeekendPracticeRoomRole{{PlayerRoleID: 202, RoleID: 12, Level: 216}},
	}
	roomMixed := protocol.WeekendPracticeRoom{
		RoomID:        3,
		PracticeState: protocol.WeekendPracticeStateNone,
		Roles: []protocol.WeekendPracticeRoomRole{
			{PlayerRoleID: 202, RoleID: 12, Level: 216},
			{PlayerRoleID: 203, RoleID: 13, Level: 164},
		},
	}

	// 未开启兜底（显式 false 或省略 auto_fallback 且配了名单）：房间里是仙水灵 -> 禁止启动
	fbFalse := false
	for _, cfg := range []config.WeekendPracticeConfig{
		{PartnerNames: []string{"圣姜子牙"}, AutoFallback: &fbFalse},
		{PartnerNames: []string{"圣姜子牙"}},
		{PartnerRoleIDs: []int32{202}},
	} {
		if shouldStartOccupiedWeekendRoom(roomWithShuiling, cfg, nameOf) {
			t.Fatalf("expected occupied room with non-target 仙水灵 to be skipped for cfg=%+v", cfg)
		}
		if !shouldStartOccupiedWeekendRoom(roomWithJiang, cfg, nameOf) {
			t.Fatalf("expected occupied room with target 圣姜子牙 to start for cfg=%+v", cfg)
		}
		if shouldStartOccupiedWeekendRoom(roomMixed, cfg, nameOf) {
			t.Fatalf("expected mixed room containing non-target 仙水灵 to be skipped for cfg=%+v", cfg)
		}
	}

	// 显式开启兜底或未配置目标名单：允许启动
	fbTrue := true
	if !shouldStartOccupiedWeekendRoom(roomWithShuiling, config.WeekendPracticeConfig{
		PartnerNames: []string{"圣姜子牙"},
		AutoFallback: &fbTrue,
	}, nameOf) {
		t.Fatal("expected occupied room to start when auto_fallback=true")
	}
	if !shouldStartOccupiedWeekendRoom(roomWithShuiling, config.WeekendPracticeConfig{}, nameOf) {
		t.Fatal("expected occupied room to start when no target partners configured")
	}
}
