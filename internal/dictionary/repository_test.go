// Package dictionary_test 提供数据字典仓储模块的黑盒行为测试。
//
// @author Ateng
// @since 2026-10-08
package dictionary_test

import (
	"errors"
	"testing"

	"sxd-pie-ng/internal/dictionary"
)

func TestRepository_Queries(t *testing.T) {
	repo, err := dictionary.NewRepository("")
	if err != nil {
		t.Fatalf("初始化数据字典仓储失败: %v", err)
	}
	defer repo.Close()

	t.Run("GetItem", func(t *testing.T) {
		item, err := repo.GetItem(7)
		if err != nil {
			t.Fatalf("获取道具失败: %v", err)
		}
		if item == nil || item.Name != "气血包" {
			t.Errorf("期望道具名称为 '气血包', 实际为 %+v", item)
		}
		if item.TypeID != 10001 {
			t.Errorf("期望道具 TypeID 为 10001, 实际为 %d", item.TypeID)
		}

		// 测试不存在的道具
		_, err = repo.GetItem(99999999)
		if !errors.Is(err, dictionary.ErrNotFound) {
			t.Errorf("期望返回 ErrNotFound, 实际返回 %v", err)
		}
	})

	t.Run("GetNPC", func(t *testing.T) {
		npc, err := repo.GetNPC(1)
		if err != nil {
			t.Fatalf("获取 NPC 失败: %v", err)
		}
		if npc == nil || npc.Name != "村长" {
			t.Errorf("期望 NPC 名称为 '村长', 实际为 %+v", npc)
		}
	})

	t.Run("GetTownNPCIDByNPCID", func(t *testing.T) {
		// 静态编号 107 是阴阳王，其城镇 NPC 行号为 275；行号 107 是另一名 NPC。
		got, err := repo.GetTownNPCIDByNPCID(107)
		if err != nil {
			t.Fatalf("解析城镇 NPC 行号失败: %v", err)
		}
		if got != 275 {
			t.Errorf("静态 NPC 107 的城镇行号 = %d, want 275", got)
		}
		if _, err := repo.GetTownNPCIDByNPCID(99999999); !errors.Is(err, dictionary.ErrNotFound) {
			t.Errorf("不存在的 NPC 应返回 ErrNotFound, 实际: %v", err)
		}
	})

	t.Run("GetRoleType", func(t *testing.T) {
		role, err := repo.GetRoleType(1)
		if err != nil {
			t.Fatalf("获取角色伙伴失败: %v", err)
		}
		if role == nil || role.Name != "剑灵男" {
			t.Errorf("期望伙伴名称为 '剑灵男', 实际为 %+v", role)
		}
	})

	t.Run("SearchItems", func(t *testing.T) {
		items, err := repo.SearchItems("气血")
		if err != nil {
			t.Fatalf("模糊搜索道具失败: %v", err)
		}
		if len(items) == 0 {
			t.Fatal("搜索 '气血' 返回结果为空")
		}
		found := false
		for _, it := range items {
			if it.Name == "气血包" {
				found = true
				break
			}
		}
		if !found {
			t.Error("搜索结果中未包含 '气血包'")
		}
	})

	t.Run("GetMission", func(t *testing.T) {
		m, err := repo.GetMission(1)
		if err != nil {
			t.Fatalf("获取副本关卡失败: %v", err)
		}
		if m == nil || m.Name != "浮月林道(1)" {
			t.Errorf("期望关卡名称为 '浮月林道(1)', 实际为 %+v", m)
		}
		if m.Power != 5 {
			t.Errorf("期望单次体力消耗为 5, 实际为 %d", m.Power)
		}

		highest, err := repo.GetHighestMission(false)
		if err != nil {
			t.Fatalf("获取最高等级副本失败: %v", err)
		}
		if highest == nil || highest.ID <= 0 {
			t.Fatalf("期望返回有效的最高等级关卡, 实际为 %+v", highest)
		}

		// 验证根据等级寻址最优关卡
		lvl1Mission, err := repo.GetHighestMissionByLevel(1, false)
		if err != nil {
			t.Fatalf("获取 1 级推荐关卡失败: %v", err)
		}
		if lvl1Mission == nil || lvl1Mission.ID <= 0 {
			t.Errorf("1 级推荐关卡应有效: %+v", lvl1Mission)
		}

		lvl50Mission, err := repo.GetHighestMissionByLevel(50, false)
		if err != nil {
			t.Fatalf("获取 50 级推荐关卡失败: %v", err)
		}
		if lvl50Mission.MissionLock > 50*1000 {
			t.Errorf("50 级推荐关卡 Lock (%d) 不应超出 50000", lvl50Mission.MissionLock)
		}
		if lvl50Mission.MissionLock <= lvl1Mission.MissionLock {
			t.Errorf("50 级推荐关卡 Lock 应高于 1 级关卡: %d vs %d", lvl50Mission.MissionLock, lvl1Mission.MissionLock)
		}

		// 验证三类副本 (主线 0, 精英 1, 支线 2) 查询
		mainMission, err := repo.GetHighestMissionByTypeAndLevel(50, 0)
		if err != nil || mainMission == nil || mainMission.Type != 0 {
			t.Errorf("主线关卡查询失败: %v, %+v", err, mainMission)
		}

		eliteMission, err := repo.GetHighestMissionByTypeAndLevel(50, 1)
		if err != nil || eliteMission == nil || eliteMission.Type != 1 {
			t.Errorf("精英关卡查询失败: %v, %+v", err, eliteMission)
		}

		sideMission, err := repo.GetHighestMissionByTypeAndLevel(50, 2)
		// 支线若库中存在则必须 Type=2，若不存在返回 ErrNotFound 均可接受
		if err == nil && sideMission != nil && sideMission.Type != 2 {
			t.Errorf("支线关卡查询预期 Type=2，实际为 %d", sideMission.Type)
		}

		// 验证任务关联关卡列表
		mainMissions, err := repo.GetQuestMissions(1, 32)
		if err != nil || len(mainMissions) == 0 {
			t.Errorf("期望查出 32 级以下主线任务关卡列表: err=%v, count=%d", err, len(mainMissions))
		}
		sideMissions, err := repo.GetQuestMissions(2, 32)
		if err != nil || len(sideMissions) == 0 {
			t.Errorf("期望查出 32 级以下支线任务关卡列表: err=%v, count=%d", err, len(sideMissions))
		}
	})

	t.Run("GetWishpoolAward", func(t *testing.T) {
		award, err := repo.GetWishpoolAward(12)
		if err != nil {
			t.Fatalf("查询天帝宝库大奖失败: %v", err)
		}
		if award == nil || award.ID != 12 {
			t.Fatalf("预期返回 ID 为 12 的大奖条目, 实际: %+v", award)
		}
		if award.ItemName == "" {
			t.Errorf("预期解析出道具名称, 实际为空: %+v", award)
		}
		if award.Quality != 1 || award.Sort != 12 || award.FuncID != 92 {
			t.Errorf("预期宝库大奖扩展列正确 (Quality=1,Sort=12,FuncID=92), 实际: %+v", award)
		}

		awards, err := repo.GetWishpoolAwards()
		if err != nil {
			t.Fatalf("查询全部天帝宝库大奖失败: %v", err)
		}
		if len(awards) < 49 {
			t.Errorf("预期大奖映射数量 >= 49, 实际: %d", len(awards))
		}
	})

	t.Run("GetNPCQuestAnswer", func(t *testing.T) {
		q, err := repo.GetNPCQuestAnswer(1)
		if err != nil {
			t.Fatalf("查询 NPC 结交问答失败: %v", err)
		}
		if q.BestAnswer != 15 || q.BestAward != 12 {
			t.Errorf("预期第 1 题最优答案 (15, 12), 实际: %+v", q)
		}
		if _, err := repo.GetNPCQuestAnswer(999); err != dictionary.ErrNotFound {
			t.Errorf("未知题号预期 ErrNotFound, 实际: %v", err)
		}
	})

	t.Run("GetBeelzebubBoss", func(t *testing.T) {
		b, err := repo.GetBeelzebubBoss(144)
		if err != nil {
			t.Fatalf("查询魔王试炼 Boss 失败: %v", err)
		}
		if b.Name != "美猴王" || b.Level != 100 || b.MaxTimes != 1 || b.Secret != 2 {
			t.Errorf("预期 Boss 144 元数据匹配官方表, 实际: %+v", b)
		}
		if _, err := repo.GetBeelzebubBoss(99999); err != dictionary.ErrNotFound {
			t.Errorf("未知 Boss 预期 ErrNotFound, 实际: %v", err)
		}
	})

	t.Run("GetFaxiangPrayAward", func(t *testing.T) {
		a, err := repo.GetFaxiangPrayAward(15)
		if err != nil {
			t.Fatalf("查询法相祈愿奖励失败: %v", err)
		}
		if a.CostDaoYuan != 100 || a.AddExp != 760 {
			t.Errorf("预期法相奖励 15 (CostDaoYuan=100, AddExp=760), 实际: %+v", a)
		}
		if _, err := repo.GetFaxiangPrayAward(999); err != dictionary.ErrNotFound {
			t.Errorf("未知法相奖励预期 ErrNotFound, 实际: %v", err)
		}
	})

	t.Run("GetDaoyuanShopItem", func(t *testing.T) {
		checks := []struct {
			id      int32
			itemID  int32
			vip     int
			daoyuan int32
			ingot   int32
			itemNum int32
		}{
			{47, 7089, 5, 1000, 0, 1}, // VIP5 天魂自选包
			{50, 6192, 5, 500, 0, 1},  // VIP5 屠魔令
			{56, 7298, 5, 150, 0, 10}, // VIP5 神甲晶石
			{48, 7089, 8, 1000, 0, 1}, // VIP8 天魂自选包
			{49, 6192, 8, 500, 0, 1},  // VIP8 屠魔令
			{40, 4431, 8, 0, 500, 1},  // VIP8 轮回石 (元宝档)
		}
		for _, tc := range checks {
			it, err := repo.GetDaoyuanShopItem(tc.id)
			if err != nil {
				t.Fatalf("GetDaoyuanShopItem(%d) error: %v", tc.id, err)
			}
			if it.ItemID != tc.itemID || it.NeedVIP != tc.vip ||
				it.DaoYuanPrice != tc.daoyuan || it.IngotPrice != tc.ingot || it.ItemNum != tc.itemNum {
				t.Errorf("GetDaoyuanShopItem(%d) = %+v, want %+v", tc.id, it, tc)
			}
		}
		if _, err := repo.GetDaoyuanShopItem(99999); err != dictionary.ErrNotFound {
			t.Errorf("未知商店条目预期 ErrNotFound, 实际: %v", err)
		}
	})

	t.Run("GetEliteMissionTowns", func(t *testing.T) {
		towns, err := repo.GetEliteMissionTowns()
		if err != nil {
			t.Fatalf("查询精英副本城镇列表失败: %v", err)
		}
		if len(towns) == 0 {
			t.Fatalf("预期至少存在一个含精英副本的城镇")
		}
		seen := make(map[int]bool, len(towns))
		hasFirst, hasLast := false, false
		for _, townID := range towns {
			if townID <= 0 {
				t.Errorf("精英副本城镇 ID 必须为正数, 实际 %d", townID)
			}
			if seen[townID] {
				t.Errorf("精英副本城镇 ID 重复: %d", townID)
			}
			seen[townID] = true
			if townID == 4 {
				hasFirst = true
			}
			if townID == 55 {
				hasLast = true
			}
		}
		if !hasFirst || !hasLast {
			t.Errorf("预期精英副本城镇覆盖 4..55, 实际: %v", towns)
		}
	})
}

func TestListDaoyuanShopItems(t *testing.T) {
	repo, err := dictionary.NewRepository("")
	if err != nil {
		t.Fatalf("NewRepository: %v", err)
	}
	defer repo.Close()

	lister, ok := repo.(dictionary.DaoyuanShopLister)
	if !ok {
		t.Fatal("sqliteRepository should implement DaoyuanShopLister")
	}
	items, err := lister.ListDaoyuanShopItems()
	if err != nil {
		t.Fatalf("ListDaoyuanShopItems: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected non-empty daoyuanshop items")
	}
	for i := 1; i < len(items); i++ {
		if items[i].ID <= items[i-1].ID {
			t.Fatalf("items not strictly sorted by ID at %d: %d <= %d", i, items[i].ID, items[i-1].ID)
		}
	}
}
