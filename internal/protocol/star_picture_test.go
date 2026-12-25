// Package protocol 提供法力星图协议编解码测试。
//
// @author Ateng
// @since 2026-11-07
package protocol

import (
	"encoding/hex"
	"testing"
)

func TestStarPicture_InfoRoundTrip(t *testing.T) {
	info := StarPictureInfo{
		HasDivination:   0,
		FreeDivination:  1,
		IngotDivination: 2,
		ChipCount:       45,
		ResetCount:      1,
		CurDeployLevel:  2,
		Awards: []StarPictureAward{
			{ID: 1, ItemID: 6907, ItemCount: 1, IsLocked: 0},
			{ID: 2, ItemID: 6909, ItemCount: 1, IsLocked: 1},
		},
	}
	pkt := BuildStarPictureInfoResultPacket(info)
	parsed, err := ParseStarPictureInfoResult(pkt.Payload)
	if err != nil {
		t.Fatalf("ParseStarPictureInfoResult 失败: %v", err)
	}
	if parsed.FreeDivination != 1 || parsed.IngotDivination != 2 || parsed.ChipCount != 45 || len(parsed.Awards) != 2 || parsed.Awards[1].ItemID != 6909 {
		t.Fatalf("解析字段不符: %+v", parsed)
	}
	if _, err := ParseStarPictureInfoResult(nil); err == nil {
		t.Fatal("空载荷应返回错误")
	}
	if _, err := ParseStarPictureInfoResult(make([]byte, 12)); err == nil {
		t.Fatal("短载荷应返回错误")
	}

	// 线上实采 90 字节样本 (s0-tongchen, 含 5 件未领取法力石)
	liveRaw, err := hex.DecodeString("0000000100000001000000020000004700000000000000010005000500001afc000000010000000200001afb000000010000000100001afb000000010000000400001afc000000010000000300001afd00000001000001010000")
	if err != nil {
		t.Fatal(err)
	}
	liveInfo, err := ParseStarPictureInfoResult(liveRaw)
	if err != nil {
		t.Fatalf("parse live 485/0 failed: %v", err)
	}
	if liveInfo.HasDivination != 1 || liveInfo.ChipCount != 71 || len(liveInfo.Awards) != 5 {
		t.Fatalf("unexpected live 485/0: %+v", liveInfo)
	}
}

func TestStarPicture_RequestsAndResults(t *testing.T) {
	infoPkt, err := BuildStarPictureInfoPacket(0)
	if err != nil {
		t.Fatalf("BuildStarPictureInfoPacket 失败: %v", err)
	}
	if infoPkt.ActionID != ActionIDStarPictureInfo || infoPkt.HasPrevAct || len(infoPkt.Payload) != 0 {
		t.Fatalf("面板封包应为空载荷无 PrevAct: %+v", infoPkt)
	}

	divPkt, err := BuildStarPictureDivinationPacket(0)
	if err != nil {
		t.Fatalf("BuildStarPictureDivinationPacket 失败: %v", err)
	}
	if divPkt.ActionID != ActionIDStarPictureDivination || divPkt.HasPrevAct || len(divPkt.Payload) != 0 {
		t.Fatalf("占星封包应为空载荷无 PrevAct: %+v", divPkt)
	}

	gainPkt := BuildStarPictureGainAwardPacket()
	if gainPkt.ActionID != ActionIDStarPictureGainAward || len(gainPkt.Payload) != 0 {
		t.Fatalf("领奖封包不符: %+v", gainPkt)
	}

	ok, err := ParseStarPictureDivinationResult([]byte{StarPictureResultSuccess})
	if err != nil || ok != StarPictureResultSuccess {
		t.Fatalf("成功码解析不符: code=%d err=%v", ok, err)
	}
	if _, err := ParseStarPictureDivinationResult(nil); err == nil {
		t.Fatal("空载荷应返回错误")
	}

	w := NewWriter()
	w.WriteUint8(StarPictureResultSuccess)
	w.WriteUint16(1)
	w.WriteInt32(6909)
	w.WriteInt32(2)
	code, items, err := ParseStarPictureGainAwardResult(w.Bytes())
	if err != nil || code != StarPictureResultSuccess || len(items) != 1 || items[0].ItemID != 6909 || items[0].ItemCount != 2 {
		t.Fatalf("ParseStarPictureGainAwardResult failed: code=%d items=%+v err=%v", code, items, err)
	}
}
