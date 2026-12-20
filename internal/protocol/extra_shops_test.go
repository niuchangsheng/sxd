package protocol

import "testing"

func TestExtraShopsCatalogsAndCodecs(t *testing.T) {
	if len(NewStTravelShopCatalog) != 19 {
		t.Fatalf("expected 19 NewStTravelShop items, got %d", len(NewStTravelShopCatalog))
	}
	if len(AbyssClashShopCatalog) != 9 {
		t.Fatalf("expected 9 AbyssClash items, got %d", len(AbyssClashShopCatalog))
	}
	if len(DragonAreaBlessingCatalog) != 7 || len(DragonAreaLuckyDayCatalog) != 21 {
		t.Fatalf("unexpected DragonAreaShop counts: bless=%d lucky=%d", len(DragonAreaBlessingCatalog), len(DragonAreaLuckyDayCatalog))
	}
	if len(StShanhaiShopCatalog) != 14 {
		t.Fatalf("expected 14 StShanhaiShop items, got %d", len(StShanhaiShopCatalog))
	}
	if len(StArenaExploitShopCatalog) != 13 {
		t.Fatalf("expected 13 StArenaShop items, got %d", len(StArenaExploitShopCatalog))
	}
	if len(StUnionShopCatalog) != 60 {
		t.Fatalf("expected 60 StUnionShop card souls, got %d", len(StUnionShopCatalog))
	}

	// 1. NewStTravelShop 516/0
	w := NewWriter()
	w.WriteInt32(1200)
	w.WriteUint16(1)
	w.WriteInt32(3)
	w.WriteInt32(50)
	w.WriteInt32(10)
	w.WriteInt32(1)
	tp, err := ParseNewStTravelShopPanel(w.Bytes())
	if err != nil || tp.DaoYuan != 1200 || len(tp.Items) != 1 || tp.Items[0].ShopID != 3 {
		t.Fatalf("ParseNewStTravelShopPanel failed: %+v err=%v", tp, err)
	}

	// 2. SaSuperSport 384/4
	w = NewWriter()
	w.WriteInt32(500)
	w.WriteUint16(1)
	w.WriteInt32(7)
	w.WriteInt32(347)
	w.WriteInt32(10)
	w.WriteInt32(1)
	w.WriteInt32(5)
	w.WriteInt32(80)
	ssp, err := ParseSaSuperSportShopInfo(w.Bytes())
	if err != nil || ssp.ShengHun != 500 || len(ssp.Items) != 1 || ssp.Items[0].ItemID != 347 {
		t.Fatalf("ParseSaSuperSportShopInfo failed: %+v err=%v", ssp, err)
	}

	// 3. AbyssClash 818/7
	w = NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(4)
	w.WriteInt32(3)
	w.WriteInt32(0)
	w.WriteInt32(2400)
	w.WriteInt32(1800000000)
	ab, err := ParseAbyssClashScoreStore(w.Bytes())
	if err != nil || ab.Score != 2400 || ab.Entries[4].Num != 3 {
		t.Fatalf("ParseAbyssClashScoreStore failed: %+v err=%v", ab, err)
	}

	// 4. DragonAreaShop 534/1 & 534/3
	w = NewWriter()
	w.WriteUint8(DragonAreaShopResultSuccess)
	w.WriteInt32(900)
	w.WriteInt32(2000)
	w.WriteUint16(1)
	w.WriteInt32(3)
	w.WriteInt32(0)
	w.WriteInt32(1)
	bp, err := ParseDragonAreaBlessingPanel(w.Bytes())
	if err != nil || bp.Coin != 900 || bp.IsDragonClear != 1 {
		t.Fatalf("ParseDragonAreaBlessingPanel failed: %+v err=%v", bp, err)
	}

	// 5. StShanhaiShop 467/28
	w = NewWriter()
	w.WriteUint8(StShanhaiResultSuccess)
	w.WriteUint16(1)
	w.WriteInt32(13)
	w.WriteInt32(5)
	sh, err := ParseStShanhaiShopPanel(w.Bytes())
	if err != nil || sh.Result != StShanhaiResultSuccess || sh.BuyTimesByID[13] != 5 {
		t.Fatalf("ParseStShanhaiShopPanel failed: %+v err=%v", sh, err)
	}

	// 6. StArenaShop 214/5
	w = NewWriter()
	w.WriteUint16(1)
	w.WriteInt8(7)
	w.WriteInt16(120)
	ar, err := ParseStArenaExploitShopList(w.Bytes())
	if err != nil || ar[7] != 120 {
		t.Fatalf("ParseStArenaExploitShopList failed: %+v err=%v", ar, err)
	}

	// 7. StUnionShop 193/0
	w = NewWriter()
	w.WriteInt32(850)
	w.WriteUint16(1)
	w.WriteInt8(1)
	w.WriteInt8(3)
	su, err := ParseStUnionShopInfo(w.Bytes())
	if err != nil || su.ContributeValue != 850 || su.RemainByQualityID[1] != 3 {
		t.Fatalf("ParseStUnionShopInfo failed: %+v err=%v", su, err)
	}

	// 8. SaUnionShop 413/26
	w = NewWriter()
	w.WriteInt32(5)
	w.WriteInt32(1200)
	w.WriteUint16(1)
	w.WriteInt32(11)
	w.WriteInt32(347)
	w.WriteInt64(50)
	w.WriteInt32(200)
	w.WriteInt8(4)
	w.WriteInt8(5)
	w.WriteInt32(3)
	sau, err := ParseSaUnionShopInfo(w.Bytes())
	if err != nil || sau.UnionLevel != 5 || sau.ContributeValue != 1200 || len(sau.Items) != 1 || sau.Items[0].ItemID != 347 {
		t.Fatalf("ParseSaUnionShopInfo failed: %+v err=%v", sau, err)
	}
}
