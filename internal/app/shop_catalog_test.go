package app

import "testing"

func TestShopCatalogIncludesYuPaiHonorAndSixvsixShops(t *testing.T) {
	cat := NewShopCatalog(nil)
	all, err := cat.SearchShopItems("")
	if err != nil {
		t.Fatalf("SearchShopItems empty failed: %v", err)
	}
	// 13 限购商城 + 9 仙盟功勋 + 9 群盟会商店 = 31
	if len(all) != 31 {
		t.Fatalf("expected 31 static shop items when repo=nil, got %d", len(all))
	}

	byJade, err := cat.SearchShopItems("黄玉牌")
	if err != nil || len(byJade) != 15 {
		// 13 items with currency=yellow_jade + 2 items named "黄玉牌" (item_id=347) in 仙盟功勋 & 群盟会商店
		t.Fatalf("expected search 黄玉牌 -> 15 items, got %d err=%v", len(byJade), err)
	}

	byHonor, err := cat.SearchShopItems("仙盟功勋")
	if err != nil || len(byHonor) != 9 {
		t.Fatalf("expected 9 仙盟功勋 items, got %d err=%v", len(byHonor), err)
	}
	for _, it := range byHonor {
		if it.Tab != "仙盟功勋" || it.Currency != "honor" || it.HonorPrice <= 0 || it.IngotOnly {
			t.Fatalf("unexpected honor item: %+v", it)
		}
	}

	bySix, err := cat.SearchShopItems("群盟会商店")
	if err != nil || len(bySix) != 9 {
		t.Fatalf("expected 9 群盟会商店 items, got %d err=%v", len(bySix), err)
	}
	for _, it := range bySix {
		if it.Tab != "群盟会商店" || it.Currency != "sixvsix_score" || it.SixvsixScorePrice <= 0 || it.IngotOnly {
			t.Fatalf("unexpected sixvsix item: %+v", it)
		}
	}

	byDragon, err := cat.SearchShopItems("3726")
	if err != nil || len(byDragon) != 1 || byDragon[0].Name != "金甲白龙" || byDragon[0].HonorPrice != 4000 {
		t.Fatalf("expected 3726 金甲白龙 (4000 功勋), got %+v err=%v", byDragon, err)
	}
}
