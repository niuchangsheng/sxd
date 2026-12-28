package app

import (
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestShopCatalogIncludesAllTwelveShops(t *testing.T) {
	protocol.UpdateCachedSaSuperSportGoods(nil)
	protocol.UpdateCachedSaUnionShopGoods(nil)
	t.Cleanup(func() {
		protocol.UpdateCachedSaSuperSportGoods(nil)
		protocol.UpdateCachedSaUnionShopGoods(nil)
	})

	cat := NewShopCatalog(nil)
	all, err := cat.SearchShopItems("")
	if err != nil {
		t.Fatalf("SearchShopItems empty failed: %v", err)
	}
	// 13 限购 + 9 仙盟功勋 + 9 群盟会 + 19 云游 + 9 界渊 + 28 无尽龙域 + 14 山海 + 20 器冢商店 + 13 荣誉 + 60 仙盟商店 + 62 琳琅阁 = 256
	if len(all) != 256 {
		t.Fatalf("expected 256 static non-db shop items when repo=nil, got %d", len(all))
	}
	tombItems, err := cat.SearchShopItems("器冢商店")
	if err != nil || len(tombItems) != 20 {
		t.Fatalf("expected 20 器冢商店 items, got %d err=%v", len(tombItems), err)
	}
	if tombItems[0].Currency != "qizhong_canxiang" || tombItems[0].IngotOnly {
		t.Fatalf("unexpected 器冢商店 item[0]: %+v", tombItems[0])
	}

	// 验证琳琅阁 62 项：42 项铜钱档 + 20 项元宝档强制锁定 ingot_only=true
	linlang, err := cat.SearchShopItems("琳琅阁")
	if err != nil || len(linlang) != 62 {
		t.Fatalf("expected 62 琳琅阁 items, got %d err=%v", len(linlang), err)
	}
	llCoin, llIngot := 0, 0
	for _, it := range linlang {
		if it.IngotOnly {
			llIngot++
		} else if it.Currency == "coin" {
			llCoin++
		}
	}
	if llCoin != 42 || llIngot != 20 {
		t.Fatalf("unexpected 琳琅阁 currency split: coin=%d ingot=%d", llCoin, llIngot)
	}

	// 验证云游商店 19 项中有 10 项元宝档强制锁定 ingot_only=true
	travel, err := cat.SearchShopItems("云游商店")
	if err != nil || len(travel) != 19 {
		t.Fatalf("expected 19 云游商店 items, got %d err=%v", len(travel), err)
	}
	ingotCnt, coinCnt, dyCnt := 0, 0, 0
	for _, it := range travel {
		switch {
		case it.IngotOnly:
			ingotCnt++
		case it.Currency == "coin":
			coinCnt++
		case it.Currency == "daoyuan":
			dyCnt++
		}
	}
	if coinCnt != 4 || dyCnt != 5 || ingotCnt != 10 {
		t.Fatalf("unexpected 云游商店 currency split: coin=%d dy=%d ingot=%d", coinCnt, dyCnt, ingotCnt)
	}

	// 验证动态商店缓存注入圣域竞技场 & 圣盟商店
	protocol.UpdateCachedSaSuperSportGoods([]protocol.SaSuperSportShopGood{
		{GoodsID: 1, ItemID: 347, Count: 10, UseCount: 0, TotalCount: 5, NeedShengHun: 100},
	})
	protocol.UpdateCachedSaUnionShopGoods([]protocol.SaUnionShopGood{
		{AwardID: 2, ItemID: 1740, AwardNum: 5, Score: 150, RemainNum: 3, MaxExchange: 3, NeedLevel: 1},
	})
	saSport, _ := cat.SearchShopItems("圣域竞技场")
	saUnion, _ := cat.SearchShopItems("圣盟商店")
	if len(saSport) != 1 || saSport[0].Currency != "sheng_hun" || saSport[0].Price != 100 {
		t.Fatalf("unexpected dynamic 圣域竞技场 items: %+v", saSport)
	}
	if len(saUnion) != 1 || saUnion[0].Currency != "union_contribute" || saUnion[0].Price != 150 {
		t.Fatalf("unexpected dynamic 圣盟商店 items: %+v", saUnion)
	}
}
