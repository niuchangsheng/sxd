package protocol

import (
	"bytes"
	"testing"
)

func TestParseSaUnionPlayerInfo(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(88)
	w.WriteString("烟雨圣盟")
	w.WriteInt16(3)
	w.WriteInt16(7)
	w.WriteInt16(42)
	w.WriteInt32(1234)

	info, err := ParseSaUnionPlayerInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseSaUnionPlayerInfo: %v", err)
	}
	if info.SaUnionID != 88 || info.Name != "烟雨圣盟" ||
		info.Level != 3 || info.Rank != 7 || info.MemberCount != 42 {
		t.Fatalf("解析结果不符: %+v", info)
	}
}

func TestParseSaUnionPlayerInfo_NotJoined(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(0)
	w.WriteString("")
	w.WriteInt16(0)
	w.WriteInt16(0)
	w.WriteInt16(0)

	info, err := ParseSaUnionPlayerInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseSaUnionPlayerInfo: %v", err)
	}
	if info.SaUnionID != 0 || info.MemberCount != 0 {
		t.Fatalf("未加入圣盟应为空信息: %+v", info)
	}
}

func TestParseSaUnionPlayerInfo_Invalid(t *testing.T) {
	if _, err := ParseSaUnionPlayerInfo(nil); err == nil {
		t.Fatal("空回包应报错")
	}
	if _, err := ParseSaUnionPlayerInfo([]byte{0, 0, 0}); err == nil {
		t.Fatal("过短回包应报错")
	}
	if _, err := ParseSaUnionPlayerInfo([]byte{0, 0, 0, 1}); err == nil {
		t.Fatal("缺失 String 长度字段应报错")
	}
}

func TestBuildSaUnionPlayerInfoPacket(t *testing.T) {
	pkt := BuildSaUnionPlayerInfoPacket(0x01A30001)
	if pkt.ActionID != ActionIDSaUnionPlayerInfo {
		t.Fatalf("ActionID = 0x%08X", pkt.ActionID)
	}
	if !pkt.HasPrevAct {
		t.Fatal("应携带 PrevAct")
	}
	if !bytes.Equal(pkt.Payload, []byte{0x01, 0xA3, 0x00, 0x01}) {
		t.Fatalf("Payload = %x", pkt.Payload)
	}
}