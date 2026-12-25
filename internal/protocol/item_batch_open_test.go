package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestOneKeyGiftBucketAndEligibility(t *testing.T) {
	if got := protocol.OneKeyGiftBucket(99999, protocol.ItemTypeHuoDongLiBao); got != 1 {
		t.Fatalf("expected bucket 1 for type 10009, got %d", got)
	}
	if got := protocol.OneKeyGiftBucket(99999, protocol.ItemTypeRandomLiBao); got != 2 {
		t.Fatalf("expected bucket 2 for type 10011, got %d", got)
	}
	for _, id := range []int32{1545, 1905, 4291, 6241} {
		if got := protocol.OneKeyGiftBucket(id, 10010); got != 3 {
			t.Fatalf("expected bucket 3 for explicit item %d, got %d", id, got)
		}
		if !protocol.IsOneKeyOpenGift(id, 10010) {
			t.Fatalf("expected item %d to be one-key openable", id)
		}
	}
	// 自选礼包/普通大礼包/装备等不应被纳入一键打开
	for _, tc := range []struct {
		itemID int32
		typeID int
	}{
		{88888, 10010},
		{88889, 501},
		{88890, 1},
		{88891, 42100},
	} {
		if protocol.IsOneKeyOpenGift(tc.itemID, tc.typeID) {
			t.Fatalf("item %d (type %d) should NOT be one-key openable", tc.itemID, tc.typeID)
		}
	}
}

func TestBuildAndParseBatchOpenGift(t *testing.T) {
	pkt, err := protocol.BuildBatchOpenGiftPacket([]int32{3, 7, 15})
	if err != nil {
		t.Fatalf("BuildBatchOpenGiftPacket failed: %v", err)
	}
	if pkt.ActionID != protocol.ActionIDItemBatchGridItem {
		t.Fatalf("expected action 0x%08X, got 0x%08X", protocol.ActionIDItemBatchGridItem, pkt.ActionID)
	}
	expected := []byte{
		0x00, 0x03,
		0x00, 0x00, 0x00, 0x03,
		0x00, 0x00, 0x00, 0x07,
		0x00, 0x00, 0x00, 0x0F,
	}
	if !bytes.Equal(pkt.Payload, expected) {
		t.Fatalf("payload mismatch:\ngot:  %x\nwant: %x", pkt.Payload, expected)
	}

	if _, err := protocol.BuildBatchOpenGiftPacket(nil); err == nil {
		t.Fatal("expected error for empty gridIDs")
	}

	buf := new(bytes.Buffer)
	_ = binary.Write(buf, binary.BigEndian, protocol.ItemBatchOpenSuccess)
	_ = binary.Write(buf, binary.BigEndian, uint16(2))
	_ = binary.Write(buf, binary.BigEndian, int32(4291))
	_ = binary.Write(buf, binary.BigEndian, int32(5104))
	_ = binary.Write(buf, binary.BigEndian, uint16(2))
	_ = binary.Write(buf, binary.BigEndian, int32(1747))
	_ = binary.Write(buf, binary.BigEndian, int32(50000))
	_ = binary.Write(buf, binary.BigEndian, int32(2290))
	_ = binary.Write(buf, binary.BigEndian, int32(3))

	resp, err := protocol.ParseBatchOpenGiftResponse(buf.Bytes())
	if err != nil {
		t.Fatalf("ParseBatchOpenGiftResponse failed: %v", err)
	}
	if !resp.OK() || resp.Result != 162 {
		t.Fatalf("expected OK (162), got result=%d", resp.Result)
	}
	if len(resp.OpenedGiftItemIDs) != 2 || resp.OpenedGiftItemIDs[0] != 4291 || resp.OpenedGiftItemIDs[1] != 5104 {
		t.Fatalf("unexpected opened gifts: %+v", resp.OpenedGiftItemIDs)
	}
	if len(resp.Rewards) != 2 || resp.Rewards[0].ItemID != 1747 || resp.Rewards[0].ItemNum != 50000 || resp.Rewards[1].ItemID != 2290 || resp.Rewards[1].ItemNum != 3 {
		t.Fatalf("unexpected rewards: %+v", resp.Rewards)
	}
}
