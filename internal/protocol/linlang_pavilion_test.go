package protocol

import "testing"

func TestLinlangPavilionCatalogAndResolve(t *testing.T) {
	if len(LinlangPavilionSlotsByID) != 737 {
		t.Fatalf("expected 737 slots, got %d", len(LinlangPavilionSlotsByID))
	}
	if len(LinlangPavilionDiscountsByID) != 2948 {
		t.Fatalf("expected 2948 discounts, got %d", len(LinlangPavilionDiscountsByID))
	}
	if len(LinlangCoinItemSet) != 42 {
		t.Fatalf("expected 42 coin items, got %d", len(LinlangCoinItemSet))
	}

	// Slot 1 is cost_item_id=3345 (ingot) -> MUST resolve as IsCoin=false, IsIngot=true
	ingotRes, ok := ResolveLinlangShelfItem(LinlangShelfEntry{ItemListID: 1, DiscountID: 3, IsBuy: false})
	if !ok {
		t.Fatalf("slot 1 missing")
	}
	if ingotRes.IsCoin || !ingotRes.IsIngot {
		t.Fatalf("slot 1 must be flagged as ingot-forbidden: %+v", ingotRes)
	}
	if ingotRes.Discount != 60 || ingotRes.ActualCost != 132 {
		t.Fatalf("slot 1 discount math mismatch: %+v", ingotRes)
	}

	// Find a coin slot (cost_item_id=1747) and verify IsCoin=true
	var coinSlotID int32
	for id, s := range LinlangPavilionSlotsByID {
		if s.CostItemID == LinlangCostCoinItemID {
			coinSlotID = id
			break
		}
	}
	if coinSlotID == 0 {
		t.Fatalf("no coin slot found")
	}
	coinRes, ok := ResolveLinlangShelfItem(LinlangShelfEntry{ItemListID: coinSlotID, DiscountID: 0, IsBuy: false})
	if !ok || !coinRes.IsCoin || coinRes.IsIngot {
		t.Fatalf("coin slot %d resolve failed: %+v ok=%v", coinSlotID, coinRes, ok)
	}
}

func TestParseLinlangOpenPanel(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(9) // heaven
	w.WriteUint16(2)
	w.WriteInt32(1).WriteInt32(2).WriteInt32(0)
	w.WriteInt32(101).WriteInt32(401).WriteInt32(1)
	w.WriteInt32(3)       // lin_lang_ling
	w.WriteInt32(7200)    // refresh_time
	w.WriteInt32(1)       // is_lucky_day
	w.WriteInt32(2)       // lucky_day_times
	w.WriteInt32(100)     // npc_friendship
	w.WriteInt32(2)       // free_refresh_count
	w.WriteInt32(5)       // ingot_refresh_count
	w.WriteInt32(1800000) // free_expire_time

	got, err := ParseLinlangOpenPanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseLinlangOpenPanel error: %v", err)
	}
	if got.TongTianTowerHeaven != 9 || len(got.Items) != 2 || !got.Items[1].IsBuy {
		t.Fatalf("unexpected items: %+v", got)
	}
	if got.LinLangLing != 3 || got.FreeRefreshCount != 2 || got.IngotRefreshCount != 5 || got.FreeExpireTime != 1800000 {
		t.Fatalf("unexpected counters: %+v", got)
	}
}
