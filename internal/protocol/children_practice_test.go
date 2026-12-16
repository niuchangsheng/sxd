package protocol_test

import (
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestChildrenPracticePropertyBuilders(t *testing.T) {
	infoPkt := protocol.BuildChildrenPracticePropertyInfoPacket(1812)
	if infoPkt.ActionID != protocol.ActionIDChildrenPracticePropertyInfo {
		t.Fatalf("info action = 0x%08X", infoPkt.ActionID)
	}
	if infoPkt.PrevActMode != protocol.PrevActAutoBusiness {
		t.Fatalf("info PrevActMode = %v", infoPkt.PrevActMode)
	}
	// [Int32 childID] + [4B PrevAct placeholder]
	if len(infoPkt.Payload) != 8 || int32(binary.BigEndian.Uint32(infoPkt.Payload[:4])) != 1812 {
		t.Fatalf("info payload = %x", infoPkt.Payload)
	}

	refinePkt := protocol.BuildChildrenPracticeRefineBodyPacket(1812)
	if refinePkt.ActionID != protocol.ActionIDChildrenPracticePropertyRefining {
		t.Fatalf("refine action = 0x%08X", refinePkt.ActionID)
	}
	if refinePkt.PrevActMode != protocol.PrevActAutoBusiness {
		t.Fatalf("refine PrevActMode = %v", refinePkt.PrevActMode)
	}
	// [Int8 type=0 (炼体)] + [Int32 childID] + [4B PrevAct placeholder]
	if len(refinePkt.Payload) != 9 {
		t.Fatalf("refine payload len = %d", len(refinePkt.Payload))
	}
	if refinePkt.Payload[0] != 0 {
		t.Fatalf("refine type = %d, MUST be 0 (body refine, zero ingots)", refinePkt.Payload[0])
	}
	if int32(binary.BigEndian.Uint32(refinePkt.Payload[1:5])) != 1812 {
		t.Fatalf("refine childID = %d", int32(binary.BigEndian.Uint32(refinePkt.Payload[1:5])))
	}
}

func TestParseChildrenPracticePropertyInfo_RoundTrip(t *testing.T) {
	src := protocol.ChildrenPracticePropertyInfo{
		Level: 12,
		Exp:   350,
		Attributes: []protocol.ChildrenPracticeKV{
			{Key: 1, Value: 120},
			{Key: 2, Value: 85},
		},
		Skills: []protocol.ChildrenPracticeKV{
			{Key: 10, Value: 3},
		},
		RefiningTheBodyTimes:   5,
		ChainSoulTimes:         10,
		GrowthGold:             2400,
		CastingPointNum:        4,
		GhostNum:               2,
		OverplusChainSoulTimes: 7,
	}
	pkt := protocol.BuildChildrenPracticePropertyInfoResultPacket(src)
	got, err := protocol.ParseChildrenPracticePropertyInfo(pkt.Payload)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.Level != 12 || got.Exp != 350 || got.RefiningTheBodyTimes != 5 ||
		got.ChainSoulTimes != 10 || got.GrowthGold != 2400 ||
		got.CastingPointNum != 4 || got.GhostNum != 2 || got.OverplusChainSoulTimes != 7 {
		t.Fatalf("got = %+v", got)
	}
	if len(got.Attributes) != 2 || got.Attributes[1].Value != 85 || len(got.Skills) != 1 || got.Skills[0].Value != 3 {
		t.Fatalf("attrs/skills mismatch: %+v", got)
	}
}

func TestParseChildrenPracticeRefiningResult_RoundTripAndShortFailure(t *testing.T) {
	src := protocol.ChildrenPracticeRefiningResult{
		Result:                 protocol.ChildrenPracticePropertyResultSuccess,
		Level:                  13,
		Exp:                    45,
		Attributes:             []protocol.ChildrenPracticeKV{{Key: 1, Value: 130}},
		RefiningTheBodyTimes:   4,
		ChainSoulTimes:         10,
		GrowthGold:             2300,
		CastingPointNumGet:     5,
		GhostNumGet:            2,
		OverplusChainSoulTimes: 7,
		ExpGet:                 150,
		IsBaoJi:                1,
	}
	pkt := protocol.BuildChildrenPracticeRefiningResultPacket(src)
	got, err := protocol.ParseChildrenPracticeRefiningResult(pkt.Payload)
	if err != nil {
		t.Fatalf("parse success: %v", err)
	}
	if got.Result != 0 || got.Level != 13 || got.RefiningTheBodyTimes != 4 ||
		got.GrowthGold != 2300 || got.ExpGet != 150 || got.IsBaoJi != 1 {
		t.Fatalf("got = %+v", got)
	}

	// Short failure payload (only 1 byte result code)
	failRes, err := protocol.ParseChildrenPracticeRefiningResult([]byte{protocol.ChildrenPracticePropertyResultNoGrowthGold})
	if err != nil {
		t.Fatalf("parse short failure: %v", err)
	}
	if failRes.Result != protocol.ChildrenPracticePropertyResultNoGrowthGold {
		t.Fatalf("fail result = %d", failRes.Result)
	}

	if _, err := protocol.ParseChildrenPracticeRefiningResult(nil); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if txt := protocol.ChildrenPracticePropertyResultText(protocol.ChildrenPracticePropertyResultNoChengSheng); txt != "主角未成圣" {
		t.Fatalf("unexpected text: %s", txt)
	}
}
