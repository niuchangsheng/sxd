package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestPhantomGemProtocolRoundTrip(t *testing.T) {
	pkt, err := protocol.BuildPhantomGemStepUpPacket(1001, []int32{1002, 1003}, 0)
	if err != nil {
		t.Fatalf("BuildPhantomGemStepUpPacket err: %v", err)
	}
	if pkt.ActionID != protocol.ActionIDPhantomGemStepUp {
		t.Fatalf("action mismatch: 0x%08X", pkt.ActionID)
	}
	want := new(bytes.Buffer)
	_ = binary.Write(want, binary.BigEndian, int32(1001))
	_ = binary.Write(want, binary.BigEndian, uint16(2))
	_ = binary.Write(want, binary.BigEndian, int32(1002))
	_ = binary.Write(want, binary.BigEndian, int32(1003))
	_ = binary.Write(want, binary.BigEndian, int32(0))
	if !bytes.Equal(pkt.Payload, want.Bytes()) {
		t.Fatalf("payload got %x want %x", pkt.Payload, want.Bytes())
	}

	bagBuf := new(bytes.Buffer)
	_ = binary.Write(bagBuf, binary.BigEndian, uint16(2))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(10))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(1))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(2))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(0))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(300))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(11))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(1))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(1))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(5))
	_ = binary.Write(bagBuf, binary.BigEndian, int32(100))

	gems, err := protocol.ParsePhantomGemBagPanelResponse(bagBuf.Bytes())
	if err != nil || len(gems) != 2 || gems[0].PlayerGemID != 10 || gems[0].MeridiansID != 0 || gems[1].MeridiansID != 5 {
		t.Fatalf("unexpected gems: %+v err=%v", gems, err)
	}
}
