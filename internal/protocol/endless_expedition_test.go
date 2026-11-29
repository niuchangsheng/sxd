package protocol_test

import (
	"encoding/hex"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

// 2026-11-15 /tmp/henduo.pcapng 无尽洞天面板（layer=23 出现在第 2 个 Int）。
const endlessPanelHex = "0000000bb40000001700000000000071e2000001fc0000000200001bee000000000000005b000000130000000000010000000a00000064000000010000000400000008"

// TestParseEndlessChallengeSummary 验证 797/23 回包头部：
// [UByte result][Byte battle_type][Int win]，result!=0 时不读取后续字段。
func TestParseEndlessChallengeSummary(t *testing.T) {
	cases := []struct {
		name       string
		payload    []byte
		wantResult uint8
		wantType   uint8
		wantWin    int32
	}{
		{"胜利", []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0xAA}, 0, 1, 1},
		{"失败", []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00}, 0, 0, 0},
		{"战斗冷却", []byte{0x0d, 0x00, 0x00}, 0x0d, 0, 0},
		{"空回包", nil, 0, 0, 0},
	}
	for _, tc := range cases {
		got := protocol.ParseEndlessChallengeSummary(tc.payload)
		if got.Result != tc.wantResult || got.BattleType != tc.wantType || got.Win != tc.wantWin {
			t.Fatalf("%s: got %+v, want result=%d type=%d win=%d",
				tc.name, got, tc.wantResult, tc.wantType, tc.wantWin)
		}
	}
}

func TestParseEndlessPanel(t *testing.T) {
	raw, err := hex.DecodeString(endlessPanelHex)
	if err != nil {
		t.Fatalf("hex: %v", err)
	}
	panel, err := protocol.ParseEndlessPanel(raw)
	if err != nil {
		t.Fatalf("ParseEndlessPanel: %v", err)
	}
	if panel.Result != protocol.EndlessSuccess || panel.Layer() != 23 {
		t.Fatalf("面板不符: result=%d layer=%d", panel.Result, panel.Layer())
	}
}

// TestBuildEndlessEnterNextLayerPacket_Action 守护 797/30 的线缆动作号。
//
// 原版 Mod_EndlessExpedition_Base 显式定义 endless_enter_next_layer.action=30；
// 历史实现误用 797/24（endless_rank 排行榜），排行榜首字节同样为 0 被误判
// 「进入下一层成功」，导致层号永不推进、每 5 分钟在同一层空转。
func TestBuildEndlessEnterNextLayerPacket_Action(t *testing.T) {
	pkt := protocol.BuildEndlessEnterNextLayerPacket()
	if pkt.ActionID != 0x031D001E {
		t.Fatalf("endless_enter_next_layer 动作号应为 797/30 (0x031D001E)，实际 0x%08X", pkt.ActionID)
	}
}
