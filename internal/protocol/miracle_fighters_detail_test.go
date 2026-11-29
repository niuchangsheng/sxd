package protocol_test

import (
	"testing"

	"sxd-pie-ng/internal/protocol"
)

// TestParseMiracleFightersDetailInfo 验证 251/5 detail_info 的条目编解码。
func TestParseMiracleFightersDetailInfo(t *testing.T) {
	pkt := protocol.BuildMiracleFightersDetailInfoResultPacket(
		protocol.ActionIDMiracleFightersDetailInfo,
		[]protocol.MiracleFightersEntry{{ID: 77, Value: 3}, {ID: 128, Value: 0}},
	)
	got, err := protocol.ParseMiracleFightersDetailInfo(pkt.Payload)
	if err != nil {
		t.Fatalf("parse detail: %v", err)
	}
	if len(got) != 2 || got[0].ID != 77 || got[1].Value != 0 {
		t.Fatalf("unexpected detail: %+v", got)
	}

	// 空列表：返回空切片而不是错误。
	empty, err := protocol.ParseMiracleFightersDetailInfo(
		protocol.BuildMiracleFightersDetailInfoResultPacket(protocol.ActionIDMiracleFightersTwoDetailInfo, nil).Payload)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty detail: %+v err=%v", empty, err)
	}
}
