package protocol

import "testing"

func TestStUnionHonorShopProtocol(t *testing.T) {
	if len(StUnionHonorShopCatalog) != 9 {
		t.Fatalf("expected 9 honor shop goods, got %d", len(StUnionHonorShopCatalog))
	}
	if g, ok := GetStUnionHonorShopGood(347); !ok || g.ShopID != 1 || g.HonorPrice != 15 || g.Limit != 20 {
		t.Fatalf("unexpected honor good 347: %+v ok=%v", g, ok)
	}
	if g, ok := GetStUnionHonorShopGood(3726); !ok || g.ShopID != 9 || g.HonorPrice != 4000 || g.Limit != 1 {
		t.Fatalf("unexpected honor good 3726: %+v ok=%v", g, ok)
	}

	// Build & parse 224/1
	w := NewWriter()
	w.WriteInt32(320) // honor
	w.WriteUint16(2)  // available
	w.WriteInt32(347)
	w.WriteInt32(1)
	w.WriteInt32(1747)
	w.WriteInt32(2500000)
	w.WriteUint16(1) // bought
	w.WriteInt32(347)
	w.WriteInt8(6)

	list, err := ParseStUnionHonorShopList(w.Bytes())
	if err != nil {
		t.Fatalf("ParseStUnionHonorShopList err: %v", err)
	}
	if list.Honor != 320 || list.Available[1747] != 2500000 || list.BoughtCount[347] != 6 {
		t.Fatalf("unexpected parsed honor list: %+v", list)
	}

	// Build 224/0 buy
	pkt := BuildBuyStUnionHonorShopItemPacket(1, 5)
	if pkt.ActionID != ActionIDStUnionBesiegeHonorShopBuy || len(pkt.Payload) != 2 || pkt.Payload[0] != 1 || pkt.Payload[1] != 5 {
		t.Fatalf("unexpected buy packet: action=%#x payload=%x", pkt.ActionID, pkt.Payload)
	}

	// Parse 224/0 response
	rw := NewWriter()
	rw.WriteUint8(HonorShopResultSuccess)
	rw.WriteInt32(5)
	code, num, err := ParseBuyStUnionHonorShopResult(rw.Bytes())
	if err != nil || code != HonorShopResultSuccess || num != 5 {
		t.Fatalf("unexpected buy result: code=%d num=%d err=%v", code, num, err)
	}
}

func TestStUnionSixvsixShopProtocol(t *testing.T) {
	if len(StUnionSixvsixShopCatalog) != 9 {
		t.Fatalf("expected 9 valid sixvsix shop goods, got %d", len(StUnionSixvsixShopCatalog))
	}
	if g, ok := GetStUnionSixvsixShopGood(2403); !ok || g.ShopID != 1 || g.ScorePrice != 5 || g.LimitCount != 200 {
		t.Fatalf("unexpected sixvsix good 2403: %+v ok=%v", g, ok)
	}
	if g, ok := GetStUnionSixvsixShopGood(1747); !ok || g.ShopID != 10 || g.ScorePrice != 50 || g.LimitCount != 10 {
		t.Fatalf("unexpected sixvsix good 1747: %+v ok=%v", g, ok)
	}

	// Build & parse 258/0
	w := NewWriter()
	w.WriteUint16(2)
	w.WriteInt8(1)
	w.WriteInt32(10)
	w.WriteInt16(12)
	w.WriteInt8(2)
	w.WriteInt32(1)
	w.WriteInt16(3)
	w.WriteInt32(450) // score

	list, err := ParseStUnionSixvsixShopList(w.Bytes())
	if err != nil {
		t.Fatalf("ParseStUnionSixvsixShopList err: %v", err)
	}
	if list.Score != 450 || list.Entries[1].ExchangedCount != 12 || list.Entries[2].ExchangedCount != 3 {
		t.Fatalf("unexpected parsed sixvsix list: %+v", list)
	}

	// Build 258/1 exchange
	pkt := BuildExchangeStUnionSixvsixShopItemPacket(2, 10)
	if pkt.ActionID != ActionIDStUnionSixvsixShopExchange || len(pkt.Payload) != 3 {
		t.Fatalf("unexpected exchange packet: action=%#x payload=%x", pkt.ActionID, pkt.Payload)
	}

	code, err := ParseExchangeStUnionSixvsixShopResult([]byte{SixvsixShopResultItemFunctionNoOpen})
	if err != nil || code != SixvsixShopResultItemFunctionNoOpen {
		t.Fatalf("unexpected exchange result: code=%d err=%v", code, err)
	}
}
