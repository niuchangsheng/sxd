package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"sxd-pie-ng/internal/web"
)

func TestRoleDetailHistory_AutoManualAndPersistence(t *testing.T) {
	dir := t.TempDir()
	cachePath := filepath.Join(dir, "role_inspector_cache_dev-test.json")
	histPath := roleDetailHistoryPathFromCache(cachePath)
	if filepath.Base(histPath) != "role_detail_history_dev-test.json" {
		t.Fatalf("unexpected history filename: %s", histPath)
	}

	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)
	c1 := NewRoleDetailControllerWithCache(nil, nil, cachePath, 24*time.Hour)
	c1.cache.nowFunc = func() time.Time { return now }
	c1.history.nowFunc = func() time.Time { return now }

	snapDay1 := &web.RoleDetailSnapshot{
		RoleID:        "s0-hero",
		CharacterName: "测试主角.s0",
		PartnerName:   "测试主角.s0",
		IsMainRole:    true,
		Level:         185,
		WuLi:          10000,
		FatePower:     50000,
	}
	c1.cache.PutDetail("s0-hero", 0, snapDay1)

	// 1. 首次从缓存读取主角详情时，应自动沉淀当日首条 auto 快照
	got, err := c1.GetRoleDetail(context.Background(), "s0-hero", 0, false)
	if err != nil || got.Level != 185 {
		t.Fatalf("GetRoleDetail failed: %v %+v", err, got)
	}
	list, err := c1.ListRoleDetailSnapshots("s0-hero")
	if err != nil || len(list) != 1 || list[0].Kind != "auto" {
		t.Fatalf("expected 1 auto snapshot, got %+v err=%v", list, err)
	}

	// 同日再次 EnsureDailyAuto 不会覆盖当天基准快照
	now = now.Add(3 * time.Hour)
	snapDay1Later := *snapDay1
	snapDay1Later.WuLi = 12000
	c1.history.EnsureDailyAuto("s0-hero", &snapDay1Later)
	list, _ = c1.ListRoleDetailSnapshots("s0-hero")
	if len(list) != 1 || list[0].Snapshot.WuLi != 10000 {
		t.Fatalf("same-day EnsureDailyAuto should keep earliest baseline, got %+v", list)
	}

	// 2. 手动创建命名快照（离线时复用缓存）
	now = now.Add(1 * time.Hour)
	manualRec, err := c1.CreateRoleDetailSnapshot(context.Background(), "s0-hero", 0, "换龙珠前", false)
	if err != nil || manualRec == nil || manualRec.Kind != "manual" || manualRec.Label != "换龙珠前" {
		t.Fatalf("CreateRoleDetailSnapshot failed: %v %+v", err, manualRec)
	}

	// 3. 次日应新增一条新的每日 auto 快照
	now = now.Add(24 * time.Hour)
	snapDay2 := *snapDay1
	snapDay2.WuLi = 15000
	c1.history.EnsureDailyAuto("s0-hero", &snapDay2)

	// 4. 重启后从磁盘重新加载，验证 3 条快照均持久化且按时间倒序
	c2 := NewRoleDetailControllerWithCache(nil, nil, cachePath, 24*time.Hour)
	reloaded, err := c2.ListRoleDetailSnapshots("s0-hero")
	if err != nil || len(reloaded) != 3 {
		t.Fatalf("expected 3 reloaded snapshots, got %d err=%v", len(reloaded), err)
	}
	if reloaded[0].Snapshot.WuLi != 15000 || reloaded[1].Label != "换龙珠前" {
		t.Fatalf("unexpected snapshot order: %+v", reloaded)
	}

	// 5. 删除手动快照
	if err := c2.DeleteRoleDetailSnapshot("s0-hero", manualRec.ID); err != nil {
		t.Fatalf("DeleteRoleDetailSnapshot failed: %v", err)
	}
	afterDel, _ := c2.ListRoleDetailSnapshots("s0-hero")
	if len(afterDel) != 2 {
		t.Fatalf("expected 2 snapshots after delete, got %d", len(afterDel))
	}
}
