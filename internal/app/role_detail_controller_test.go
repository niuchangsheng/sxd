package app

import (
	"testing"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestBuildRoleDetailSnapshot(t *testing.T) {
	ps := client.PlayerState{
		PlayerID:       8888,
		OriginNickName: "长生剑客.s0",
		Level:          180,
		VIP:            8,
	}
	roleList := &protocol.RoleListResponse{
		MainPlayerRoleID:    101,
		PlayerID:            8888,
		SportRanking:        9,
		Fame:                123456,
		FlowerCount:         66,
		FactionName:         "凌霄宗",
		BecomeImmortalLevel: 12, // 长生仙1重
		Roles: []protocol.RoleListEntry{
			{
				Name:         "杨戬",
				RoleID:       35,
				PlayerRoleID: 102,
				Level:        175,
				JobID:        5,
				IsDeploy:     protocol.RoleDeployActive,
				WuLi:         800,
			},
			{
				Name:         "长生剑客.s0",
				RoleID:       1,
				PlayerRoleID: 101,
				Level:        180,
				JobID:        2,
				IsDeploy:     protocol.RoleDeployActive,
				WuLi:         1500,
				JueJi:        1800,
				FaShu:        1200,
				FatePower:    98765,
			},
		},
	}
	warAttr := &protocol.RoleWarAttrNewResponse{
		RoleID:                1,
		RoleJobID:             2,
		RoleLevel:             180,
		StuntID:               1,
		ArtifactLevel:         23,
		IsPass:                true,
		WearOnSuperNaturalIDs: []int16{1, 79},
		Attrs: []protocol.RoleWarAttrEntry{
			{AttrID: 1, TotalVal: 5200000, BaseVal: 1200000}, // 生命
			{AttrID: 8, TotalVal: 24500, BaseVal: 10000},     // 命中等级 (/10)
			{AttrID: 26, TotalVal: 3500, BaseVal: 1000},      // 伤害加成 (%)
		},
	}

	snap := buildRoleDetailSnapshot("s0-test", ps, roleList, warAttr, 101, 101)
	if !snap.IsMainRole || snap.PartnerName != "长生剑客.s0" || snap.JobName != "剑灵" {
		t.Fatalf("unexpected identity: %+v", snap)
	}
	if snap.ImmortalRealmName != "长生仙1重" || snap.ArtifactStage != 3 {
		t.Fatalf("unexpected realm/artifact: realm=%q stage=%d", snap.ImmortalRealmName, snap.ArtifactStage)
	}
	if snap.Stunt == nil || snap.Stunt.Name != "御剑术" || snap.Stunt.Description == "" {
		t.Fatalf("unexpected stunt: %+v", snap.Stunt)
	}
	if len(snap.SuperNaturals) != 2 || snap.SuperNaturals[0].Name != "重击1级" || snap.SuperNaturals[1].Name != "治疗" {
		t.Fatalf("unexpected supernaturals: %+v", snap.SuperNaturals)
	}
	if len(snap.Partners) != 2 || !snap.Partners[0].IsMain {
		t.Fatalf("expected main role sorted first in partners: %+v", snap.Partners)
	}
	if len(snap.Categories) != 6 {
		t.Fatalf("expected 6 official categories, got %d", len(snap.Categories))
	}
	// Verify formatted values
	cat1 := snap.Categories[0]
	if cat1.Attrs[0].Name != "生命" || cat1.Attrs[0].TotalText != "5200000" || cat1.Attrs[0].ExtraText != "+4000000" {
		t.Fatalf("unexpected health attr: %+v", cat1.Attrs[0])
	}
	cat2 := snap.Categories[1]
	if cat2.Attrs[0].Name != "命中等级" || cat2.Attrs[0].TotalText != "2450" || cat2.Attrs[0].ExtraText != "+1450" {
		t.Fatalf("unexpected hit attr: %+v", cat2.Attrs[0])
	}
	cat5 := snap.Categories[4]
	if cat5.Attrs[0].Name != "伤害加成" || cat5.Attrs[0].TotalText != "35%" || cat5.Attrs[0].ExtraText != "+25%" {
		t.Fatalf("unexpected hurt_add attr: %+v", cat5.Attrs[0])
	}
}

func TestBuildRoleResourcesSnapshotSorting(t *testing.T) {
	ctrl := NewRoleDetailController(nil, nil)
	ps := client.PlayerState{
		OriginNickName: "长生剑客.s0",
		Coins:          999999,
		Ingots:         12345,
		Stamina:        280,
		MaxStamina:     300,
	}
	rows := []protocol.ResourceShowEntry{
		{ItemID: 1740, ItemNum: 0, IsFunOpen: false}, // 境界点 (sort 2, closed)
		{ItemID: 1743, ItemNum: 50, IsFunOpen: true}, // 仙令 (sort 3, open)
		{ItemID: 347, ItemNum: 120, IsFunOpen: true}, // 黄玉牌 (sort 1, open)
	}
	snap := ctrl.buildRoleResourcesSnapshot("s0-test", ps, rows)
	if snap.TotalCount != 3 || snap.OpenCount != 2 || snap.OwnedCount != 2 {
		t.Fatalf("unexpected counts: %+v", snap)
	}
	// Open items sorted before closed; within open, sort 1 (347) before sort 3 (1743)
	if snap.Items[0].ItemID != 347 || snap.Items[1].ItemID != 1743 || snap.Items[2].ItemID != 1740 {
		t.Fatalf("unexpected sort order: %+v", snap.Items)
	}
}
