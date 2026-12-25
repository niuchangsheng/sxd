package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestWarSignupAndTreasureFreeProtocols(t *testing.T) {
	// 1. MagicArms free gift enforces type=0 (free)
	pkt, err := protocol.BuildMagicArmsFreeBlessGiftPacket(7)
	if err != nil {
		t.Fatalf("BuildMagicArmsFreeBlessGiftPacket err: %v", err)
	}
	want := []byte{0x00, 0x00, 0x00, 0x07, 0x00}
	if !bytes.Equal(pkt.Payload, want) {
		t.Fatalf("magic arms free gift payload got %x want %x", pkt.Payload, want)
	}

	// Parse MagicArmsBlessInfo
	mb := new(bytes.Buffer)
	_ = binary.Write(mb, binary.BigEndian, uint16(1))
	_ = binary.Write(mb, binary.BigEndian, int32(7))
	_ = binary.Write(mb, binary.BigEndian, uint16(1))
	_ = binary.Write(mb, binary.BigEndian, int32(1747))
	_ = binary.Write(mb, binary.BigEndian, int32(50000))
	_ = binary.Write(mb, binary.BigEndian, int8(0)) // is_get
	_ = binary.Write(mb, binary.BigEndian, uint16(0))
	_ = binary.Write(mb, binary.BigEndian, int8(0))   // is_buy
	_ = binary.Write(mb, binary.BigEndian, int32(100)) // ingot
	_ = binary.Write(mb, binary.BigEndian, int32(80))  // discount
	_ = binary.Write(mb, binary.BigEndian, int8(1))    // is_reach
	entries, err := protocol.ParseMagicArmsBlessInfo(mb.Bytes())
	if err != nil || len(entries) != 1 || entries[0].MagicArmsID != 7 || entries[0].IsReach != 1 || entries[0].IsGet != 0 {
		t.Fatalf("unexpected magic arms entries: %+v err=%v", entries, err)
	}

	// 2. NaturalTreasureScoreInfo
	nb := new(bytes.Buffer)
	_ = binary.Write(nb, binary.BigEndian, int32(350))
	_ = binary.Write(nb, binary.BigEndian, uint16(2))
	_ = binary.Write(nb, binary.BigEndian, int32(1))
	_ = binary.Write(nb, binary.BigEndian, int32(2))
	ns, err := protocol.ParseNaturalTreasureScoreInfo(nb.Bytes())
	if err != nil || ns.CurScore != 350 || !ns.Gained[1] || !ns.Gained[2] || ns.Gained[3] {
		t.Fatalf("unexpected natural treasure score info: %+v err=%v", ns, err)
	}

	// 3. SaUnionWar player status
	sb := new(bytes.Buffer)
	_ = binary.Write(sb, binary.BigEndian, uint8(1))
	_ = binary.Write(sb, binary.BigEndian, int32(12345))
	_ = binary.Write(sb, binary.BigEndian, int32(0))
	st, err := protocol.ParseSaUnionWarPlayerStatus(sb.Bytes())
	if err != nil || st.Status != 1 || st.AutoSignFlag != 0 {
		t.Fatalf("unexpected sa union war status: %+v err=%v", st, err)
	}
}
