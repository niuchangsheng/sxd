// Package protocol 提供仙幽猎境协议编解码测试。
//
// @author Ateng
// @since 2026-11-07
package protocol

import (
	"encoding/hex"
	"testing"
)

func TestMysticHuntPackets(t *testing.T) {
	entrance := BuildMysticHuntEntrancePacket()
	if entrance.ActionID != ActionIDMysticHuntEntranceOpen || entrance.HasPrevAct || len(entrance.Payload) != 0 {
		t.Fatalf("入口状态封包不符: %+v", entrance)
	}
	enter := BuildMysticHuntEnterPacket()
	if enter.ActionID != ActionIDMysticHuntEnter || enter.HasPrevAct || len(enter.Payload) != 0 {
		t.Fatalf("进入封包不符: %+v", enter)
	}
	capPkt := BuildMysticHuntCaptureSoulPacket(5, ItemIDMysticGourdDuanHun)
	if capPkt.ActionID != ActionIDMysticHuntCaptureSoul || len(capPkt.Payload) != 8 {
		t.Fatalf("捕获封包不符: %+v", capPkt)
	}
}

func TestMysticHuntResults(t *testing.T) {
	open, err := ParseMysticHuntEntranceResult([]byte{0, 0, 0, 0})
	if err != nil || open != 0 {
		t.Fatalf("入口关闭解析不符: open=%d err=%v", open, err)
	}
	openPkt := BuildMysticHuntEntranceResultPacket(1)
	if open, err = ParseMysticHuntEntranceResult(openPkt.Payload); err != nil || open != 1 {
		t.Fatalf("入口开放解析不符: open=%d err=%v", open, err)
	}
	if _, err := ParseMysticHuntEntranceResult(nil); err == nil {
		t.Fatal("空载荷应返回错误")
	}

	if code, err := ParseMysticHuntEnterResult([]byte{MysticHuntResultSuccess}); err != nil || code != MysticHuntResultSuccess {
		t.Fatalf("成功码解析不符: code=%d err=%v", code, err)
	}
	if code, err := ParseMysticHuntEnterResult([]byte{MysticHuntResultNoTimes}); err != nil || code != MysticHuntResultNoTimes {
		t.Fatalf("失败码解析不符: code=%d err=%v", code, err)
	}
	if _, err := ParseMysticHuntEnterResult(nil); err == nil {
		t.Fatal("空载荷应返回错误")
	}
	if got := hex.EncodeToString(BuildMysticHuntEnterResultPacket(0).Payload); got != "00" {
		t.Fatalf("进入回包编码不符: %s", got)
	}
}

func TestMysticHuntLiveSamplesAndSouls(t *testing.T) {
	// 实机抓取样本 (s0-tongchen, 762/0 click_enter_hunt, 52B)
	raw0, err := hex.DecodeString("0000000500000001000000010000000100000001000000020000818300000004000000000000000000000000000000c80000012c")
	if err != nil {
		t.Fatal(err)
	}
	clickInfo, err := ParseMysticHuntClickEnter(raw0)
	if err != nil {
		t.Fatalf("ParseMysticHuntClickEnter failed: %v", err)
	}
	if clickInfo.AllSoulsNum != 5 || clickInfo.IsInHunt != 1 || clickInfo.ChujiCalabashNum != 4 {
		t.Fatalf("unexpected clickInfo: %+v", clickInfo)
	}

	// 实机抓取样本 (s0-tongchen, 762/1 enter_hunt, 173B)
	raw1, err := hex.DecodeString("000005000000050000002300000000000000000000000000000002000000250000000000000000000000000000000100000024000000000000000000000000000000040000002400000000000000000000000000000003000000120000000000000000000000000005000026290000000000002628000000000000262500000004000026270000000000002626000000010000000200008183000000000000000000000000000000c80000012c")
	if err != nil {
		t.Fatal(err)
	}
	panel, err := ParseMysticHuntEnterPanel(raw1)
	if err != nil {
		t.Fatalf("ParseMysticHuntEnterPanel failed: %v", err)
	}
	if panel.Result != MysticHuntResultSuccess || len(panel.Souls) != 5 || len(panel.Calabashes) != 5 {
		t.Fatalf("unexpected enter panel: res=%d souls=%d gourds=%d", panel.Result, len(panel.Souls), len(panel.Calabashes))
	}
	if panel.Souls[4].HuntSoulID != 3 || panel.Souls[4].SoulTypeID != 18 {
		t.Fatalf("unexpected soul[4]: %+v", panel.Souls[4])
	}

	// 捕获回包解析
	capPkt := BuildMysticHuntCaptureResultPacket(&MysticHuntCaptureResult{
		Result:     MysticHuntResultSuccess,
		StateID:    MysticCaptureStateCritCapture,
		AddFitness: 8,
		HuntSoulID: 3,
		SoulTypeID: 18,
		MySoulID:   1001,
		IsNew:      1,
	})
	capRes, err := ParseMysticHuntCaptureSoul(capPkt.Payload)
	if err != nil || !capRes.Captured() || capRes.AddFitness != 8 || capRes.MySoulID != 1001 {
		t.Fatalf("unexpected capture result: %+v err=%v", capRes, err)
	}

	// 65 种魂灵元数据校验
	if len(MysticSouls) != 65 {
		t.Fatalf("expected 65 MysticSouls, got %d", len(MysticSouls))
	}
	if s18, ok := MysticSoulByID(18); !ok || s18.Name != "冰晶鸾" || s18.StarID != 2 || s18.Fitness != 16 {
		t.Fatalf("unexpected soul 18: %+v ok=%v", s18, ok)
	}
	if s1, ok := MysticSoulByID(1); !ok || s1.StarID != 3 || s1.Fitness != 30 {
		t.Fatalf("unexpected soul 1: %+v ok=%v", s1, ok)
	}
}
