package protocol

import "testing"

func TestDaoyuanShopNormalAndVipListCodec(t *testing.T) {
	normalPkt := BuildDaoyuanShopListPacket()
	if normalPkt.ActionID != ActionIDDaoyuanShopList || len(normalPkt.Payload) != 0 {
		t.Fatalf("normal list pkt = (0x%08X, %v), want (0x%08X, empty)",
			normalPkt.ActionID, normalPkt.Payload, ActionIDDaoyuanShopList)
	}

	nw := NewWriter()
	nw.WriteUint16(2)
	nw.WriteInt8(4)
	nw.WriteInt16(150)
	nw.WriteInt16(100)
	nw.WriteInt8(18)
	nw.WriteInt16(3)
	nw.WriteInt16(80)
	nw.WriteUint8(1)
	normalItems, flag, err := ParseDaoyuanShopList(nw.Bytes())
	if err != nil {
		t.Fatalf("ParseDaoyuanShopList error: %v", err)
	}
	if flag != 1 || len(normalItems) != 2 {
		t.Fatalf("normal list = (len=%d, flag=%d), want (2, 1)", len(normalItems), flag)
	}
	if normalItems[0] != (DaoyuanShopItem{Index: 4, ItemID: 0, RemainCount: 150, Discount: 100}) {
		t.Fatalf("normalItems[0] = %+v", normalItems[0])
	}
	if normalItems[1] != (DaoyuanShopItem{Index: 18, ItemID: 0, RemainCount: 3, Discount: 80}) {
		t.Fatalf("normalItems[1] = %+v", normalItems[1])
	}

	listPkt := BuildDaoyuanVipShopListPacket(DaoyuanVipShopTabFive)
	if listPkt.ActionID != ActionIDDaoyuanVipShopList {
		t.Fatalf("ActionID = 0x%08X, want 0x%08X", listPkt.ActionID, ActionIDDaoyuanVipShopList)
	}
	if len(listPkt.Payload) != 1 || listPkt.Payload[0] != DaoyuanVipShopTabFive {
		t.Fatalf("Payload = %v, want [%d]", listPkt.Payload, DaoyuanVipShopTabFive)
	}

	buyPkt := BuildDaoyuanShopBuyPacket(47, 1)
	if buyPkt.ActionID != ActionIDDaoyuanShopBuy {
		t.Fatalf("ActionID = 0x%08X, want 0x%08X", buyPkt.ActionID, ActionIDDaoyuanShopBuy)
	}
	if len(buyPkt.Payload) != 3 || buyPkt.Payload[0] != 47 || buyPkt.Payload[1] != 0 || buyPkt.Payload[2] != 1 {
		t.Fatalf("Buy payload = %v, want [47 0 1]", buyPkt.Payload)
	}

	w := NewWriter()
	w.WriteUint16(2)
	w.WriteInt8(47)
	w.WriteInt32(7089)
	w.WriteInt16(1)
	w.WriteInt16(100)
	w.WriteInt8(50)
	w.WriteInt32(6192)
	w.WriteInt16(0)
	w.WriteInt16(80)

	items, err := ParseDaoyuanVipShopList(w.Bytes())
	if err != nil {
		t.Fatalf("ParseDaoyuanVipShopList error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0] != (DaoyuanShopItem{Index: 47, ItemID: 7089, RemainCount: 1, Discount: 100}) {
		t.Fatalf("items[0] = %+v, unexpected", items[0])
	}
	if items[1] != (DaoyuanShopItem{Index: 50, ItemID: 6192, RemainCount: 0, Discount: 80}) {
		t.Fatalf("items[1] = %+v, unexpected", items[1])
	}

	code, err := ParseDaoyuanShopBuyResult([]byte{DaoyuanShopResultNoDaoYuan, 0, 0})
	if err != nil || code != DaoyuanShopResultNoDaoYuan {
		t.Fatalf("ParseDaoyuanShopBuyResult = (%d, %v), want (%d, nil)", code, err, DaoyuanShopResultNoDaoYuan)
	}
	if DaoyuanShopResultText(DaoyuanShopResultFunctionNotOpen) != "功能未开放" {
		t.Fatalf("unexpected result text: %s", DaoyuanShopResultText(DaoyuanShopResultFunctionNotOpen))
	}
}
