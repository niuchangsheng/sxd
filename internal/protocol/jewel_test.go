package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestJewelProtocolRoundTrip(t *testing.T) {
	pkt, err := protocol.BuildJewelMakePacket(3052, 5)
	if err != nil {
		t.Fatalf("BuildJewelMakePacket err: %v", err)
	}
	if pkt.ActionID != protocol.ActionIDJewelMake {
		t.Fatalf("action mismatch: 0x%08X", pkt.ActionID)
	}
	want := []byte{0x0B, 0xEC, 0x00, 0x00, 0x00, 0x05}
	if !bytes.Equal(pkt.Payload, want) {
		t.Fatalf("payload got %x want %x", pkt.Payload, want)
	}
	if _, err := protocol.BuildJewelMakePacket(3050, 1); err == nil {
		t.Fatal("expected error for invalid target item_id 3050")
	}

	// Parse scrap
	scrapBuf := new(bytes.Buffer)
	_ = binary.Write(scrapBuf, binary.BigEndian, int32(46920))
	_ = binary.Write(scrapBuf, binary.BigEndian, int32(3))
	scrap, err := protocol.ParseJewelScrapResponse(scrapBuf.Bytes())
	if err != nil || scrap.JewelScrap != 46920 || scrap.FreeTimes != 3 {
		t.Fatalf("unexpected scrap: %+v err=%v", scrap, err)
	}

	// Parse make response
	makeBuf := new(bytes.Buffer)
	_ = binary.Write(makeBuf, binary.BigEndian, protocol.JewelResultSuccess)
	_ = binary.Write(makeBuf, binary.BigEndian, int32(46900))
	_ = binary.Write(makeBuf, binary.BigEndian, uint16(1))
	_ = binary.Write(makeBuf, binary.BigEndian, int32(101))
	_ = binary.Write(makeBuf, binary.BigEndian, int16(3052))
	_ = binary.Write(makeBuf, binary.BigEndian, int16(2))
	_ = binary.Write(makeBuf, binary.BigEndian, int16(2))
	_ = binary.Write(makeBuf, binary.BigEndian, int32(6))
	_ = binary.Write(makeBuf, binary.BigEndian, int32(0))
	_ = binary.Write(makeBuf, binary.BigEndian, int32(0))
	res, err := protocol.ParseJewelMakeResponse(makeBuf.Bytes())
	if err != nil || !res.OK() || res.JewelScrap != 46900 || len(res.Changed) != 1 || res.Changed[0].Number != 6 {
		t.Fatalf("unexpected make resp: %+v err=%v", res, err)
	}
}
