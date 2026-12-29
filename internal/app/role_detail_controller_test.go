package app

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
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

func TestRoleInspectorCachePersistenceAndTTL(t *testing.T) {
	dir := t.TempDir()
	cachePath := dir + "/role_inspector_cache.json"

	now := time.Now().UTC().Truncate(time.Second)
	c1 := NewRoleDetailControllerWithCache(nil, nil, cachePath, 24*time.Hour)
	c1.cache.nowFunc = func() time.Time { return now }

	detailSnap := &web.RoleDetailSnapshot{
		RoleID:               "s0-test",
		CharacterName:        "遁一",
		MainPlayerRoleID:     101,
		SelectedPlayerRoleID: 101,
		IsMainRole:           true,
		PartnerName:          "遁一",
		Level:                300,
	}
	resSnap := &web.RoleResourcesSnapshot{
		RoleID:        "s0-test",
		CharacterName: "遁一",
		TotalCount:    317,
		OwnedCount:    130,
	}
	c1.cache.PutDetail("s0-test", 0, detailSnap)
	c1.cache.PutResources("s0-test", resSnap)

	if detailSnap.FromCache || detailSnap.CacheTTLSec != 86400 {
		t.Fatalf("expected fresh put metadata, got fromCache=%v ttl=%d", detailSnap.FromCache, detailSnap.CacheTTLSec)
	}

	// 新建实例从磁盘加载：12 小时后仍命中缓存（无需在线会话）
	c2 := NewRoleDetailControllerWithCache(nil, nil, cachePath, 24*time.Hour)
	c2.cache.nowFunc = func() time.Time { return now.Add(12 * time.Hour) }

	gotDetail, err := c2.GetRoleDetail(context.Background(), "s0-test", 0, false)
	if err != nil {
		t.Fatalf("expected cached detail hit, got err: %v", err)
	}
	if !gotDetail.FromCache || gotDetail.PartnerName != "遁一" {
		t.Fatalf("unexpected cached detail: %+v", gotDetail)
	}
	gotDetailByID, err := c2.GetRoleDetail(context.Background(), "s0-test", 101, false)
	if err != nil || !gotDetailByID.FromCache {
		t.Fatalf("expected cached detail hit by mainPlayerRoleID=101, got err=%v", err)
	}

	gotRes, err := c2.GetRoleResources(context.Background(), "s0-test", false)
	if err != nil || !gotRes.FromCache || gotRes.OwnedCount != 130 {
		t.Fatalf("expected cached resources hit, got res=%+v err=%v", gotRes, err)
	}

	// 强制刷新 (forceRefresh=true) 必须绕过缓存
	if _, err := c2.GetRoleDetail(context.Background(), "s0-test", 0, true); err == nil {
		t.Fatalf("expected forceRefresh=true to bypass cache")
	}

	// 超过 24 小时后过期，应不再命中缓存
	c2.cache.nowFunc = func() time.Time { return now.Add(24*time.Hour + time.Second) }
	if _, err := c2.GetRoleDetail(context.Background(), "s0-test", 0, false); err == nil {
		t.Fatalf("expected expired detail cache miss")
	}
	if _, err := c2.GetRoleResources(context.Background(), "s0-test", false); err == nil {
		t.Fatalf("expected expired resources cache miss")
	}
}


func TestInspectorSingleflightCoalescesAndIsolatesCallerCancel(t *testing.T) {
	var flight inspectorSingleflight[string]
	var calls atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{})

	fn := func(runCtx context.Context) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return "ok-value", nil
		case <-runCtx.Done():
			return "", runCtx.Err()
		}
	}

	ctx1, cancel1 := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	var err1, err2, err3 error
	var val2, val3 string

	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err1 = flight.do(ctx1, "s0:0", fn)
	}()

	<-started

	wg.Add(2)
	go func() {
		defer wg.Done()
		val2, err2 = flight.do(context.Background(), "s0:0", fn)
	}()
	go func() {
		defer wg.Done()
		val3, err3 = flight.do(context.Background(), "s0:0", fn)
	}()

	// 等待并发调用者挂载到同一在途请求后，取消第一个调用者；
	// 其余共享调用者仍应收到成功结果且只触发 1 次底层调用。
	time.Sleep(30 * time.Millisecond)
	cancel1()
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("expected exactly 1 underlying call, got %d", calls.Load())
	}
	if err1 != context.Canceled {
		t.Fatalf("expected caller 1 canceled, got %v", err1)
	}
	if err2 != nil || val2 != "ok-value" || err3 != nil || val3 != "ok-value" {
		t.Fatalf("expected callers 2&3 to succeed, got (%q, %v) and (%q, %v)", val2, err2, val3, err3)
	}
}

func TestGetOrFetchRoleListCoalescesAndReusesCache(t *testing.T) {
	ctrl := NewRoleDetailControllerWithCache(nil, nil, t.TempDir()+"/cache.json", time.Hour)
	var calls atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{})

	fetcher := func(ctx context.Context) (*protocol.RoleListResponse, error) {
		n := calls.Add(1)
		if n == 1 {
			close(started)
			<-release
		}
		return &protocol.RoleListResponse{
			MainPlayerRoleID: 101,
			Roles:            []protocol.RoleListEntry{{PlayerRoleID: 101}, {PlayerRoleID: 102}},
		}, nil
	}

	var wg sync.WaitGroup
	var list1, list2 *protocol.RoleListResponse
	var err1, err2 error

	wg.Add(1)
	go func() {
		defer wg.Done()
		list1, _, err1 = ctrl.getOrFetchRoleList(context.Background(), "s0-test", true, fetcher)
	}()
	<-started
	wg.Add(1)
	go func() {
		defer wg.Done()
		// 模拟 /cultivation 并发触发的 forceRefresh=false 请求
		list2, _, err2 = ctrl.getOrFetchRoleList(context.Background(), "s0-test", false, fetcher)
	}()

	time.Sleep(25 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("expected concurrent forceRefresh=true and false to coalesce into 1 Mod 5/2 call, got %d", calls.Load())
	}
	if err1 != nil || err2 != nil || list1 == nil || list2 == nil || list1.MainPlayerRoleID != 101 || list2.MainPlayerRoleID != 101 {
		t.Fatalf("unexpected concurrent results: list1=%+v err1=%v list2=%+v err2=%v", list1, err1, list2, err2)
	}

	// 紧接着切换伙伴查看（forceRefresh=false）应直接命中 5 分钟内存 roleList，不发起第二次 Mod 5/2
	list3, ms3, err3 := ctrl.getOrFetchRoleList(context.Background(), "s0-test", false, fetcher)
	if err3 != nil || list3 == nil || ms3 != 0 || calls.Load() != 1 {
		t.Fatalf("expected cached roleList reuse (0ms, 1 total call), got ms=%d calls=%d err=%v", ms3, calls.Load(), err3)
	}

	// 显式 forceRefresh=true 应触发新的 Mod 5/2
	list4, _, err4 := ctrl.getOrFetchRoleList(context.Background(), "s0-test", true, fetcher)
	if err4 != nil || list4 == nil || calls.Load() != 2 {
		t.Fatalf("expected explicit forceRefresh to invoke fetcher (2 total calls), got calls=%d err=%v", calls.Load(), err4)
	}
}
