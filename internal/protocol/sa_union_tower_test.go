package protocol_test

import (
	"encoding/hex"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestSaUnionTowerBuilders(t *testing.T) {
	cases := []struct {
		name string
		pkt  *protocol.Packet
		act  uint32
	}{
		{"get_info", protocol.BuildSaUnionTowerInfoPacket(), protocol.ActionIDSaUnionTowerInfo},
		{"fight_panel", protocol.BuildSaUnionTowerFightPanelPacket(), protocol.ActionIDSaUnionTowerFightPanel},
		{"fight", protocol.BuildSaUnionTowerFightPacket(), protocol.ActionIDSaUnionTowerFight},
		{"secret_panel", protocol.BuildSaUnionTowerSecretPanelPacket(), protocol.ActionIDSaUnionTowerSecretPanel},
		{"fight_secret", protocol.BuildSaUnionTowerFightSecretPacket(), protocol.ActionIDSaUnionTowerFightSecret},
	}
	for _, tc := range cases {
		if tc.pkt.ActionID != tc.act {
			t.Fatalf("%s action = 0x%08X, want 0x%08X", tc.name, tc.pkt.ActionID, tc.act)
		}
		if tc.pkt.PrevActMode != protocol.PrevActAutoBusiness {
			t.Fatalf("%s PrevActMode = %v, want PrevActAutoBusiness", tc.name, tc.pkt.PrevActMode)
		}
		if len(tc.pkt.Payload) != 4 {
			t.Fatalf("%s payload len = %d, want 4", tc.name, len(tc.pkt.Payload))
		}
	}
}

func TestParseSaUnionTower_LivePayloads(t *testing.T) {
	raw0, err := hex.DecodeString("000186a03b9aca0000000033000186a03b9aca000000000001312d00")
	if err != nil {
		t.Fatalf("decode 443/0: %v", err)
	}
	info, err := protocol.ParseSaUnionTowerInfo(raw0)
	if err != nil {
		t.Fatalf("parse 443/0: %v", err)
	}
	if !info.IsBuilt() || info.Level != 51 || info.BuildNeedContribute != 100000 || info.BuildNeedCoin != 1000000000 {
		t.Fatalf("443/0 = %+v", info)
	}

	raw1, err := hex.DecodeString("0000000a0000000a00000005000000330000000000000000000000000000000000000000000000000000000029b927000000000029b92700")
	if err != nil {
		t.Fatalf("decode 443/1: %v", err)
	}
	panel, err := protocol.ParseSaUnionTowerFightPanel(raw1)
	if err != nil {
		t.Fatalf("parse 443/1: %v", err)
	}
	if panel.SaUnionLevel != 10 || panel.MaxFightCount != 10 || panel.Level != 51 ||
		panel.HasFightCount != 0 || panel.RemainingCount() != 10 || !panel.IsTowerComplete() ||
		panel.CoinAwardNumLimit != 700000000 {
		t.Fatalf("443/1 = %+v", panel)
	}

	raw6, err := hex.DecodeString("0000000a0000000a0000000500000000000000000000697600000000000200001297000000000000012c00000927000000000000001e0005000003e80000000a000007d00000001400000bb80000001e00000fa00000002800001388000000320005000000320000000a0000006400000014000000960000001e000000c800000028000000fa00000032")
	if err != nil {
		t.Fatalf("decode 443/6: %v", err)
	}
	secret, err := protocol.ParseSaUnionTowerSecretPanel(raw6)
	if err != nil {
		t.Fatalf("parse 443/6: %v", err)
	}
	if secret.SaUnionLevel != 10 || secret.MaxFightCount != 10 || secret.HasFightCount != 0 ||
		secret.RemainingCount() != 10 || secret.KillMonsterCount != 26998 ||
		len(secret.WeekAwards) != 2 || secret.WeekAwards[0].ItemID != 4759 || secret.WeekAwards[0].ItemNum != 300 ||
		len(secret.UnionKillBonus) != 5 || len(secret.PlayerKillBonus) != 5 {
		t.Fatalf("443/6 = %+v", secret)
	}
}

func TestParseSaUnionTowerFightResult_SuccessAndShortFail(t *testing.T) {
	pkt := protocol.BuildSaUnionTowerFightResultPacket(protocol.ActionIDSaUnionTowerFightSecret, protocol.SaUnionTowerResultSuccess, 138)
	res, err := protocol.ParseSaUnionTowerFightResult(pkt.Payload)
	if err != nil {
		t.Fatalf("parse success: %v", err)
	}
	if res.Result != protocol.SaUnionTowerResultSuccess || res.KillMonsterNum != 138 {
		t.Fatalf("res = %+v", res)
	}

	fail, err := protocol.ParseSaUnionTowerFightResult([]byte{protocol.SaUnionTowerResultNoEnoughTime})
	if err != nil {
		t.Fatalf("parse fail: %v", err)
	}
	if fail.Result != protocol.SaUnionTowerResultNoEnoughTime || fail.KillMonsterNum != 0 {
		t.Fatalf("fail = %+v", fail)
	}

	if txt := protocol.SaUnionTowerResultText(protocol.SaUnionTowerResultCompleteAll); txt != "已通关全部普通层" {
		t.Fatalf("unexpected text: %s", txt)
	}
}

func TestSaUnionTowerFightPanel_IsTowerCompleteEdgeCases(t *testing.T) {
	if (&protocol.SaUnionTowerFightPanel{Level: 49, KillMonsterCount: 20000}).IsTowerComplete() {
		t.Fatal("level 49 should not be complete")
	}
	if (&protocol.SaUnionTowerFightPanel{Level: 50, KillMonsterCount: 14999}).IsTowerComplete() {
		t.Fatal("level 50 with 14999 kills should not be complete")
	}
	if !(&protocol.SaUnionTowerFightPanel{Level: 50, KillMonsterCount: 15000}).IsTowerComplete() {
		t.Fatal("level 50 with 15000 kills should be complete")
	}
	if !(&protocol.SaUnionTowerFightPanel{Level: 51, KillMonsterCount: 0}).IsTowerComplete() {
		t.Fatal("level 51 should be complete")
	}
}
