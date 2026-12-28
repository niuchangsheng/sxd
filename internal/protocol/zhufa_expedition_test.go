package protocol

import "testing"

func TestZhufaExpeditionCodec(t *testing.T) {
	w := NewWriter()
	w.WriteUint8(EndlessSuccess)
	w.WriteInt32(1)
	w.WriteInt32(42)
	w.WriteInt32(0) // pass_flag
	w.WriteInt32(0) // get_award_flag
	w.WriteInt32(1) // quick_flag
	w.WriteInt32(2) // left_award_num
	p, err := ParseZhufaMissionPanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseZhufaMissionPanel failed: %v", err)
	}
	if p.MissionID != 42 || p.PassFlag || !p.QuickFlag || p.LeftAwardNum != 2 || p.IsAllCleared() {
		t.Fatalf("unexpected panel: %+v", p)
	}

	// Test farest_pass_panel
	fw := NewWriter()
	fw.WriteUint8(EndlessSuccess)
	fw.WriteUint16(2)
	fw.WriteInt32(10)
	fw.WriteInt32(0) // unclaimed
	fw.WriteUint16(1)
	fw.WriteInt32(1)
	fw.WriteString("s0")
	fw.WriteString("测试玩家")
	fw.WriteInt32(1)
	fw.WriteInt32(2)
	fw.WriteInt32(3)
	fw.WriteInt32(20)
	fw.WriteInt32(1) // claimed
	fw.WriteUint16(0)
	fp, err := ParseZhufaFarestPassPanel(fw.Bytes())
	if err != nil {
		t.Fatalf("ParseZhufaFarestPassPanel failed: %v", err)
	}
	if len(fp.Items) != 2 || fp.Items[0].MissionID != 10 || fp.Items[0].GetFlag || !fp.Items[1].GetFlag {
		t.Fatalf("unexpected farest_pass panel: %+v", fp)
	}

	if pkt := BuildZhufaQuickPassPacket(42); pkt.ActionID != ActionIDZhufaQuickPass || len(pkt.Payload) != 4 {
		t.Fatalf("unexpected quick_pass pkt: %+v", pkt)
	}
	if pkt := BuildZhufaChallengePacket(42); pkt.ActionID != ActionIDZhufaChallenge || len(pkt.Payload) != 4 {
		t.Fatalf("unexpected challenge pkt: %+v", pkt)
	}
}
