package protocol

import "testing"

func TestResourceShowCatalogAndParser(t *testing.T) {
	if len(ResourceShowCatalog) != 317 {
		t.Fatalf("expected 317 catalog items, got %d", len(ResourceShowCatalog))
	}
	entry, ok := ResourceShowCatalogByItemID[347]
	if !ok || entry.Type != 1 {
		t.Fatalf("expected 黄玉牌(347) in type=1, got %+v ok=%v", entry, ok)
	}

	w := NewWriter()
	w.WriteUint16(2)
	w.WriteInt32(347).WriteInt32(128).WriteInt32(1)
	w.WriteInt32(1740).WriteInt32(0).WriteInt32(0)

	got, err := ParseResourceShowPanelResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseResourceShowPanelResponse error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(got))
	}
	if got[0].ItemID != 347 || got[0].ItemNum != 128 || !got[0].IsFunOpen {
		t.Fatalf("unexpected row[0]: %+v", got[0])
	}
	if got[1].ItemID != 1740 || got[1].ItemNum != 0 || got[1].IsFunOpen {
		t.Fatalf("unexpected row[1]: %+v", got[1])
	}
}
