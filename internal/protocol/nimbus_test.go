package protocol

import (
	"encoding/hex"
	"testing"
)

func TestParseNimbusGatherResult_LiveSamplesOver256Nimbus(t *testing.T) {
	// 2026-12-25 s1-niuchangsheng 线上实测回包：
	// 当 nimbus >= 256 (0x000001eb = 491) 时，旧版误将 1B result + 3B nimbus 高位读成 Int32=1。
	raw1, err := hex.DecodeString("00000001eb00000002000001000e0005000a084a")
	if err != nil {
		t.Fatalf("decode raw1: %v", err)
	}
	got1, err := ParseNimbusGatherResult(raw1)
	if err != nil {
		t.Fatalf("parse raw1: %v", err)
	}
	if got1.Result != NimbusResultSuccess || got1.Nimbus != 491 || got1.GetNimbus != 2 || got1.IsLucky || got1.Crit != 1 || got1.Remain != 14 || got1.IngotTimes != 5 || got1.NeedIngot != 10 || got1.TotalCount != 2122 {
		t.Fatalf("raw1 parsed unexpectedly: %+v", *got1)
	}

	raw2, err := hex.DecodeString("00000001eb00000000010002000d0005000a084f")
	if err != nil {
		t.Fatalf("decode raw2: %v", err)
	}
	got2, err := ParseNimbusGatherResult(raw2)
	if err != nil {
		t.Fatalf("parse raw2: %v", err)
	}
	if got2.Result != NimbusResultSuccess || got2.Nimbus != 491 || got2.GetNimbus != 0 || !got2.IsLucky || got2.Crit != 2 || got2.Remain != 13 {
		t.Fatalf("raw2 parsed unexpectedly: %+v", *got2)
	}
}
