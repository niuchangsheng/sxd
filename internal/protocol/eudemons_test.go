package protocol_test

import (
	"strings"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestEudemonsPanelRoundTripWithGems(t *testing.T) {
	want := protocol.EudemonsPanel{
		Result:        protocol.EudemonsResultSuccess,
		SkinID:        2,
		StoneMaxLevel: 33,
		Meridians: []protocol.EudemonsMeridian{
			{
				ID:       1,
				IsActive: 1,
				GemSlots: []protocol.EudemonsGemSlot{
					{PlayerGemID: 101, GemID: 1, GemStep: 5, GridID: 1, NowExp: 5500},
					{PlayerGemID: 102, GemID: 8, GemStep: 4, GridID: 2, NowExp: 2200},
				},
			},
			{ID: 2, IsActive: 0},
			{ID: 3, IsActive: 0},
		},
		BeastSkill:     [][2]int32{{8892, 1}, {0, 2}, {0, 3}},
		PassiveSkill:   [][2]int32{{8896, 1}, {8899, 2}},
		GemExpList:     [][2]int32{{1, 500}},
		TotalStoneStep: 42,
	}
	pkt := protocol.BuildEudemonsPanelResultPacket(want)
	got, err := protocol.ParseEudemonsPanelResult(pkt.Payload)
	if err != nil {
		t.Fatalf("ParseEudemonsPanelResult: %v", err)
	}
	if got.SkinID != 2 || got.StoneMaxLevel != 33 || got.TotalStoneStep != 42 {
		t.Fatalf("header mismatch: %+v", got)
	}
	if len(got.Meridians) != 3 || len(got.Meridians[0].GemSlots) != 2 {
		t.Fatalf("meridians mismatch: %+v", got.Meridians)
	}
	if got.Meridians[0].GemSlots[0] != want.Meridians[0].GemSlots[0] {
		t.Fatalf("gem slot[0] mismatch: got %+v want %+v", got.Meridians[0].GemSlots[0], want.Meridians[0].GemSlots[0])
	}
	if len(got.BeastSkill) != 3 || got.BeastSkill[0] != [2]int32{8892, 1} {
		t.Fatalf("beast skill mismatch: %+v", got.BeastSkill)
	}
	if len(got.PassiveSkill) != 2 || got.PassiveSkill[1] != [2]int32{8899, 2} {
		t.Fatalf("passive skill mismatch: %+v", got.PassiveSkill)
	}
}

func TestEudemonsStonePanelRoundTrip(t *testing.T) {
	want := protocol.EudemonsStonePanel{
		Result:    protocol.EudemonsResultSuccess,
		TotalStep: 35,
		Meridians: []protocol.EudemonsStoneMeridian{
			{
				ID: 1,
				StoneSlots: []protocol.EudemonsStoneSlot{
					{GridID: 1, PlayerStoneID: 501, StoneID: 1, Step: 7, AttrValue: 2172, SkillLevel: 1, NowExp: 0},
					{GridID: 2, PlayerStoneID: 502, StoneID: 6, Step: 5, AttrValue: 223333, SkillLevel: 0, NowExp: 100},
				},
			},
		},
		EffectList: []protocol.EudemonsStoneEffectEntry{
			{EffectTypeID: 1, EffectID: 1, Level: 30},
		},
		TotalAttrList: []protocol.EudemonsStoneTotalAttr{
			{StoneID: 1, TotalAttrValue: 2172, TotalSkillLevel: 1},
		},
		StoneExpList: [][2]int32{{1, 200}},
	}
	pkt := protocol.BuildEudemonsStonePanelResultPacket(want)
	got, err := protocol.ParseEudemonsStonePanelResponse(pkt.Payload)
	if err != nil {
		t.Fatalf("ParseEudemonsStonePanelResponse: %v", err)
	}
	if got.TotalStep != 35 || len(got.Meridians) != 1 || len(got.Meridians[0].StoneSlots) != 2 {
		t.Fatalf("unexpected stone panel: %+v", got)
	}
	if got.Meridians[0].StoneSlots[0] != want.Meridians[0].StoneSlots[0] {
		t.Fatalf("stone slot mismatch: got %+v", got.Meridians[0].StoneSlots[0])
	}
	if len(got.EffectList) != 1 || got.EffectList[0].EffectID != 1 {
		t.Fatalf("effect mismatch: %+v", got.EffectList)
	}
	if len(got.TotalAttrList) != 1 || got.TotalAttrList[0].TotalAttrValue != 2172 {
		t.Fatalf("total attr mismatch: %+v", got.TotalAttrList)
	}
}

func TestEudemonsMetaHelpers(t *testing.T) {
	step, next := protocol.ResolveEudemonsSkillStep(33, protocol.EudemonsBeastSkillSteps)
	if step != 1 || next != 120 {
		t.Fatalf("ResolveEudemonsSkillStep(33) = (%d, %d), want (1, 120)", step, next)
	}
	step, next = protocol.ResolveEudemonsSkillStep(180, protocol.EudemonsBeastSkillSteps)
	if step != 4 || next != -1 {
		t.Fatalf("ResolveEudemonsSkillStep(180) = (%d, %d), want (4, -1)", step, next)
	}

	if got := protocol.FormatPhantomGemAttr(protocol.PhantomGemAttr{AttrID: 1, AttrType: 1, AttrVal: 16849}); got != "生命 +16849" {
		t.Fatalf("FormatPhantomGemAttr flat = %q", got)
	}
	if got := protocol.FormatPhantomGemAttr(protocol.PhantomGemAttr{AttrID: 68, AttrType: 2, AttrVal: 25}); got != "三攻加成 +2.5%" {
		t.Fatalf("FormatPhantomGemAttr pct = %q", got)
	}
	if got := protocol.ApplySkinGemBonus(100, 1); got != 105 {
		t.Fatalf("ApplySkinGemBonus(100,1) = %d", got)
	}

	name, desc := protocol.FormatEudemonsStoneSkillDesc(1, 2)
	if name != "后土" || !strings.Contains(desc, "2%防御类属性") {
		t.Fatalf("FormatEudemonsStoneSkillDesc(1,2) = (%q, %q)", name, desc)
	}
	name, desc = protocol.FormatEudemonsStoneSkillDesc(3, 3)
	if name != "春生" || !strings.Contains(desc, "降低幻兽灵力需求3") {
		t.Fatalf("FormatEudemonsStoneSkillDesc(3,3) = (%q, %q)", name, desc)
	}
	name, desc = protocol.FormatEudemonsStoneSkillDesc(4, 1)
	if name != "天阳" || !strings.Contains(desc, "0.5%") {
		t.Fatalf("FormatEudemonsStoneSkillDesc(4,1) = (%q, %q)", name, desc)
	}
}
