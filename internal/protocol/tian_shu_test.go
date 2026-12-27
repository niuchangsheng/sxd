package protocol

import "testing"

func TestParseTianShuGetInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint16(4) // 4 books

	writeBook := func(typeID int8, active uint8, lv int16, exp int16, zy int32, nowMax int32, isOpen uint8, statueLv int32) {
		w.WriteInt8(typeID)
		w.WriteUint8(active)
		w.WriteInt16(lv)
		w.WriteInt16(exp)
		w.WriteInt32(zy)
		w.WriteUint16(1) // 1 item
		w.WriteInt32(1001)
		w.WriteInt16(5)
		w.WriteUint16(0) // 0 break items
		w.WriteInt32(nowMax)
		w.WriteUint8(isOpen)
		w.WriteInt32(statueLv)
	}
	writeBook(TianShuTypeTianShu, 1, 300, 0, 50000, 300, 1, 0)
	writeBook(TianShuTypeCangJieShu, 1, 215, 400, 50000, 300, 1, 0)
	writeBook(TianShuTypeFoTianShu, 1, 88, 100, 50000, 100, 1, 10)
	writeBook(TianShuTypeMoTianShu, 1, 76, 50, 50000, 100, 1, 9)

	resp, err := ParseTianShuGetInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseTianShuGetInfoResponse error: %v", err)
	}
	if len(resp.Books) != 4 {
		t.Fatalf("expected 4 books, got %d", len(resp.Books))
	}
	if b := resp.FindByTypeID(TianShuTypeTianShu); b == nil || b.Level != 300 {
		t.Fatalf("unexpected tianshu: %+v", b)
	}
	if b := resp.FindByTypeID(TianShuTypeCangJieShu); b == nil || b.Level != 215 {
		t.Fatalf("unexpected cangjieshu: %+v", b)
	}
	if b := resp.FindByTypeID(TianShuTypeFoTianShu); b == nil || b.Level != 88 || b.StatueLevel != 10 {
		t.Fatalf("unexpected fotianshu: %+v", b)
	}
	if b := resp.FindByTypeID(TianShuTypeMoTianShu); b == nil || b.Level != 76 || b.StatueLevel != 9 {
		t.Fatalf("unexpected motianshu: %+v", b)
	}
}
