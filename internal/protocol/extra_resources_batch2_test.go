package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestBatch2ProtocolsRoundTrip(t *testing.T) {
	// 1. PartnerExpeditionPanel
	pb := new(bytes.Buffer)
	_ = binary.Write(pb, binary.BigEndian, int32(250)) // total score
	_ = binary.Write(pb, binary.BigEndian, int32(3))   // max go on
	_ = binary.Write(pb, binary.BigEndian, uint16(1))
	_ = binary.Write(pb, binary.BigEndian, int32(1))    // grid_id
	_ = binary.Write(pb, binary.BigEndian, int32(2))    // mission_id
	_ = binary.Write(pb, binary.BigEndian, int32(1))    // is_go_on
	_ = binary.Write(pb, binary.BigEndian, int32(1000)) // end_time
	_ = binary.Write(pb, binary.BigEndian, uint16(1))
	_ = binary.Write(pb, binary.BigEndian, int32(9001))
	_ = binary.Write(pb, binary.BigEndian, int32(55))
	_ = binary.Write(pb, binary.BigEndian, uint16(1))
	_ = binary.Write(pb, binary.BigEndian, int32(100))
	pe, err := protocol.ParsePartnerExpeditionPanel(pb.Bytes())
	if err != nil || pe.TotalScore != 250 || pe.MaxGoOnCount != 3 || len(pe.Missions) != 1 || !pe.GainedTotalMap[100] || pe.Missions[0].PlayerRoleIDs[0] != 9001 {
		t.Fatalf("unexpected partner expedition panel: %+v err=%v", pe, err)
	}

	// 2. SectBlessLandTreeAwards
	sb := new(bytes.Buffer)
	_ = binary.Write(sb, binary.BigEndian, protocol.SectBlessLandSuccess)
	_ = binary.Write(sb, binary.BigEndian, uint16(2))
	_ = binary.Write(sb, binary.BigEndian, int32(1))
	_ = binary.Write(sb, binary.BigEndian, int32(2))
	_ = binary.Write(sb, binary.BigEndian, int32(4))
	tr, err := protocol.ParseSectBlessLandTreeAwards(sb.Bytes())
	if err != nil || tr.NowLevel != 4 || !tr.Claimed[1] || !tr.Claimed[2] || tr.Claimed[3] {
		t.Fatalf("unexpected sect bless land tree awards: %+v err=%v", tr, err)
	}

	// 3. AlchemyStoveHeader
	ab := new(bytes.Buffer)
	for _, v := range []int32{0, 1, 1, 10, 50, 3} {
		_ = binary.Write(ab, binary.BigEndian, v)
	}
	_ = binary.Write(ab, binary.BigEndian, uint16(2))
	ah, err := protocol.ParseAlchemyStoveHeader(ab.Bytes())
	if err != nil || ah.ResultCount != 2 || ah.StoveLevel != 3 {
		t.Fatalf("unexpected alchemy stove header: %+v err=%v", ah, err)
	}
}
