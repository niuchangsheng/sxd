package protocol

import "testing"

func TestYuPaiShopCodec(t *testing.T) {
	// Build a realistic 2/124 response with 3 prefix arrays + 2 quota items
	w := NewWriter()
	// group 0 (equip): 1 item
	w.WriteUint16(1)
	w.WriteInt32(1154)
	// group 1 (reel): 0 items
	w.WriteUint16(0)
	// group 2 (other): 2 items
	w.WriteUint16(2)
	w.WriteInt32(1368)
	w.WriteInt32(1415)
	// group 3 (quota): 2 items
	w.WriteUint16(2)
	w.WriteInt32(1740)
	w.WriteInt16(12)
	w.WriteInt32(5733)
	w.WriteInt16(10)

	items, err := ParseYuPaiShopList(w.Bytes())
	if err != nil {
		t.Fatalf("ParseYuPaiShopList failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 quota items, got %d", len(items))
	}
	if items[0].ItemID != 1740 || items[0].BoughtTimes != 12 {
		t.Fatalf("unexpected item[0]: %+v", items[0])
	}
	if items[1].ItemID != 5733 || items[1].BoughtTimes != 10 {
		t.Fatalf("unexpected item[1]: %+v", items[1])
	}

	buyPkt := BuildBuyYuPaiShopItemPacket(1740, 0, 5)
	if buyPkt.ActionID != ActionIDItemBuyYuPaiNPC || len(buyPkt.Payload) != 8 {
		t.Fatalf("unexpected buy packet: action=0x%08x len=%d", buyPkt.ActionID, len(buyPkt.Payload))
	}
	code, err := ParseBuyYuPaiShopResult([]byte{YuPaiShopResultSuccess})
	if err != nil || code != YuPaiShopResultSuccess {
		t.Fatalf("unexpected buy result: code=%d err=%v", code, err)
	}

	if len(YuPaiQuotaCatalog) != 13 {
		t.Fatalf("expected 13 YuPai quota catalog items, got %d", len(YuPaiQuotaCatalog))
	}
	for _, g := range YuPaiQuotaCatalog {
		if g.YellowJadePrice <= 0 || g.WeekLimit <= 0 {
			t.Fatalf("invalid catalog entry: %+v", g)
		}
	}
}
