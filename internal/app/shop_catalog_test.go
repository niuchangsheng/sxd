package app

import "testing"

func TestShopCatalogIncludesYuPaiQuotaShop(t *testing.T) {
	cat := NewShopCatalog(nil)
	all, err := cat.SearchShopItems("")
	if err != nil {
		t.Fatalf("SearchShopItems empty failed: %v", err)
	}
	if len(all) != 13 {
		t.Fatalf("expected 13 YuPaiQuota items when repo=nil, got %d", len(all))
	}
	for _, it := range all {
		if it.Tab != "限购商城" || it.Currency != "yellow_jade" || it.YellowJadePrice <= 0 || it.IngotOnly {
			t.Fatalf("unexpected YuPaiQuota item: %+v", it)
		}
	}

	byCN, err := cat.SearchShopItems("黄玉牌")
	if err != nil || len(byCN) != 13 {
		t.Fatalf("expected Chinese alias search 黄玉牌 -> 13 items, got %d err=%v", len(byCN), err)
	}
	byID, err := cat.SearchShopItems("5733")
	if err != nil || len(byID) != 1 || byID[0].Name != "顶级残卷宝箱" || byID[0].YellowJadePrice != 50 {
		t.Fatalf("expected 5733 顶级残卷宝箱 (50 黄玉牌), got %+v err=%v", byID, err)
	}
}
