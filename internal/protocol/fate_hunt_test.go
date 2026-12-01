package protocol_test

import (
	"encoding/hex"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestParseFateHunterPanel_RoundTrip(t *testing.T) {
	panel := protocol.FateHunterPanel{
		FreeAppointTimes: 1,
		Hunters: []protocol.FateHunter{
			{NpcID: 4, Status: 0, CanBuyTimer: 30, MaxBuyTimes: 30, BuyPrice: 20},
			{NpcID: 3, Status: 0},
			{NpcID: 1, Status: 1},
		},
		Tail: 100,
	}
	pkt := protocol.BuildFateHunterPanelResultPacket(panel)
	got, err := protocol.ParseFateHunterPanel(pkt.Payload)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.FreeAppointTimes != 1 || got.Tail != 100 || len(got.Hunters) != 3 {
		t.Fatalf("panel = %+v", got)
	}
	if got.Hunters[0].NpcID != 4 || got.Hunters[0].BuyPrice != 20 {
		t.Fatalf("hunter[0] = %+v", got.Hunters[0])
	}
	if got.Hunters[2].Status != 1 {
		t.Fatalf("hunter[2] = %+v", got.Hunters[2])
	}
}

func TestParseFateAppointResult_SuccessAndInvalid(t *testing.T) {
	okPkt := protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
		Result:     protocol.FateHuntResultSuccess,
		FateID:     8,
		NpcID:      1,
		TempFateID: 123456789,
	})
	res, err := protocol.ParseFateAppointResult(okPkt.Payload)
	if err != nil {
		t.Fatalf("parse success: %v", err)
	}
	if res.Result != protocol.FateHuntResultSuccess || res.FateID != 8 || res.NpcID != 1 || res.TempFateID != 123456789 {
		t.Fatalf("result = %+v", res)
	}

	badPkt := protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
		Result: protocol.FateHuntResultInvalidFateNPCID,
		NpcID:  5,
	})
	bad, err := protocol.ParseFateAppointResult(badPkt.Payload)
	if err != nil {
		t.Fatalf("parse invalid: %v", err)
	}
	if bad.Result != protocol.FateHuntResultInvalidFateNPCID {
		t.Fatalf("bad result = %+v", bad)
	}
}

func TestParseFateMingGongInfo_RoundTrip(t *testing.T) {
	pkt := protocol.BuildFateMingGongInfoResultPacket(protocol.MingGongInfo{
		MingGong:      10,
		Scrap:         2628,
		ExchangeTimes: 500,
	})
	info, err := protocol.ParseFateMingGongInfo(pkt.Payload)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if info.MingGong != 10 || info.Scrap != 2628 || info.ExchangeTimes != 500 {
		t.Fatalf("info = %+v", info)
	}
}

func TestParseFateMingGongExchangeResult_RoundTrip(t *testing.T) {
	pkt := protocol.BuildFateMingGongExchangeResultPacket(protocol.MingGongExchangeResult{
		Result: protocol.FateHuntResultSuccess,
		Scrap:  2629,
	})
	res, err := protocol.ParseFateMingGongExchangeResult(pkt.Payload)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.Result != protocol.FateHuntResultSuccess || res.Scrap != 2629 {
		t.Fatalf("res = %+v", res)
	}

	noCoin := protocol.BuildFateMingGongExchangeResultPacket(protocol.MingGongExchangeResult{
		Result: protocol.FateHuntResultNotEnoughCoin,
		Scrap:  10,
	})
	res, err = protocol.ParseFateMingGongExchangeResult(noCoin.Payload)
	if err != nil {
		t.Fatalf("parse no coin: %v", err)
	}
	if res.Result != protocol.FateHuntResultNotEnoughCoin {
		t.Fatalf("res = %+v", res)
	}
}

func TestFatePacketBuilders(t *testing.T) {
	npcPkt := protocol.BuildFateGetNPCPacket()
	if npcPkt.ActionID != protocol.ActionIDFateGetNPC || !npcPkt.HasPrevAct || len(npcPkt.Payload) != 4 {
		t.Fatalf("get npc packet = %+v", npcPkt)
	}
	apptPkt := protocol.BuildFateAppointNPCPacket(3)
	if apptPkt.ActionID != protocol.ActionIDFateAppointNPC || apptPkt.HasPrevAct || len(apptPkt.Payload) != 1 || apptPkt.Payload[0] != 3 {
		t.Fatalf("appoint packet = %+v", apptPkt)
	}
	exPkt := protocol.BuildFateExchangeMingGongScrapPacket(2)
	if exPkt.ActionID != protocol.ActionIDFateExchangeMingGongScrap || len(exPkt.Payload) != 4 || exPkt.Payload[3] != 2 {
		t.Fatalf("exchange packet = %+v", exPkt)
	}
}

// TestFateTempListRoundTrip 验证临时命格列表 (22/1) 编解码。
func TestFateTempListRoundTrip(t *testing.T) {
	pkt := protocol.BuildFateTempListResultPacket([]protocol.TempFate{
		{TempFateID: 7001, FateID: 8},
		{TempFateID: 7002, FateID: 21},
	})
	got, err := protocol.ParseFateTempList(pkt.Payload)
	if err != nil {
		t.Fatalf("parse temp list: %v", err)
	}
	if len(got) != 2 || got[0].TempFateID != 7001 || got[1].FateID != 21 {
		t.Fatalf("unexpected temp list: %+v", got)
	}
}

// TestParseFatePickupResult 验证领取临时命格 (22/2) 的两种回包形态。
func TestParseFatePickupResult(t *testing.T) {
	full := protocol.BuildFatePickupResultPacket(protocol.FatePickupResult{
		Result: protocol.FateHuntResultSuccess, ItemIDs: []int64{9001},
	})
	got, err := protocol.ParseFatePickupResult(full.Payload)
	if err != nil || got.Result != protocol.FateHuntResultSuccess || len(got.ItemIDs) != 1 || got.ItemIDs[0] != 9001 {
		t.Fatalf("full payload: %+v err=%v", got, err)
	}

	// 失败回包可能只有 1 字节结果码。
	short, err := protocol.ParseFatePickupResult([]byte{protocol.FateHuntResultFatePackFull})
	if err != nil || short.Result != protocol.FateHuntResultFatePackFull || len(short.ItemIDs) != 0 {
		t.Fatalf("short payload: %+v err=%v", short, err)
	}
}

// TestFateResultText 验证常用结果码文本。
func TestFateResultText(t *testing.T) {
	cases := map[uint8]string{
		protocol.FateHuntResultSuccess:          "成功",
		protocol.FateHuntResultBagFull:          "命格背包已满",
		protocol.FateHuntResultFullTempBag:      "临时命格背包已满",
		protocol.FateHuntResultFatePackFull:     "命格背包已满",
		protocol.FateHuntResultInvalidFateNPCID: "猎命师编号无效",
	}
	for code, want := range cases {
		if got := protocol.FateResultText(code); got != want {
			t.Fatalf("FateResultText(%d) = %q, want %q", code, got, want)
		}
	}
}

// TestBuildFatePickupIDsPacket_GoldenCapture 对齐官方抓包 (/tmp/fate.pcapng)
// 的 22/2 批量领取报文：
//
//	[Uint16 count][count × Int64][Uint32 PrevAct=0x0016001F]
//
// 历史实现发送裸 Int64，服务端把 ID 高 16 位当 count=0，回 SUCCESS + 空
// gridList 而不领取；本测试用抓包原样字节守护线格式。
func TestBuildFatePickupIDsPacket_GoldenCapture(t *testing.T) {
	ids := []int64{
		0x3bbfc519, 0x3bc014f4, 0x3bc01558, 0x3bc0bf77,
		0x3bc0c259, 0x3bc24967, 0x3bc33153,
	}
	pkt := protocol.BuildFatePickupIDsPacket(ids, protocol.ActionIDFateMingGongInfo)
	const want = "0007000000003bbfc519000000003bc014f4000000003bc01558000000003bc0bf77000000003bc0c259000000003bc24967000000003bc331530016001f"
	if got := hex.EncodeToString(pkt.Payload); got != want {
		t.Fatalf("22/2 载荷与官方抓包不一致\n got=%s\nwant=%s", got, want)
	}
	if pkt.ActionID != protocol.ActionIDFatePickup {
		t.Fatalf("动作号不符: 0x%08X", pkt.ActionID)
	}
}
