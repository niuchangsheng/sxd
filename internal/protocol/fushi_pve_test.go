package protocol_test

import (
	"encoding/binary"
	"encoding/hex"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestBuildRuneStoneMissionPackets(t *testing.T) {
	infoPkt := protocol.BuildRuneStoneMissionGetInfoPacket()
	if infoPkt.ActionID != protocol.ActionIDRuneStoneMissionGetInfo || len(infoPkt.Payload) != 0 {
		t.Fatalf("get_info pkt = (0x%08x, len=%d), want (0x01440000, 0)", infoPkt.ActionID, len(infoPkt.Payload))
	}

	enterPkt := protocol.BuildRuneStoneMissionEnterPacket(17)
	if enterPkt.ActionID != protocol.ActionIDRuneStoneMissionEnter || len(enterPkt.Payload) != 2 {
		t.Fatalf("enter pkt = (0x%08x, len=%d), want (0x01440001, 2)", enterPkt.ActionID, len(enterPkt.Payload))
	}
	if got := int16(binary.BigEndian.Uint16(enterPkt.Payload)); got != 17 {
		t.Fatalf("enter mission_id = %d, want 17", got)
	}

	fightPkt := protocol.BuildRuneStoneMissionFightPacket()
	if fightPkt.ActionID != protocol.ActionIDRuneStoneMissionFight || len(fightPkt.Payload) != 0 {
		t.Fatalf("fight pkt = (0x%08x, len=%d), want (0x01440002, 0)", fightPkt.ActionID, len(fightPkt.Payload))
	}
}

func TestParseRuneStoneMissionInfo_LiveSampleAllCleared(t *testing.T) {
	// 2026-12-15 实机抓包样本 (configs/qq.yaml s0-tongchen, 全 8 章已通关)
	raw, err := hex.DecodeString("0500080102030302020303030203030402030305020303060203030702030308020303")
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}
	info, err := protocol.ParseRuneStoneMissionInfo(raw)
	if err != nil {
		t.Fatalf("ParseRuneStoneMissionInfo error: %v", err)
	}
	if info.Result != protocol.RuneStoneMissionResultSuccess {
		t.Fatalf("Result = %d, want %d", info.Result, protocol.RuneStoneMissionResultSuccess)
	}
	if len(info.Floors) != 8 {
		t.Fatalf("len(Floors) = %d, want 8", len(info.Floors))
	}
	if !info.IsPassAll() {
		t.Fatalf("IsPassAll() = false, want true")
	}
	if cands := info.NextCandidateMissions(nil, 300); len(cands) != 0 {
		t.Fatalf("NextCandidateMissions = %+v, want empty", cands)
	}
}

func TestParseRuneStoneMissionInfo_CandidatesAndOrdering(t *testing.T) {
	// 构造混合进度（乱序章节，验证排序与主线优先）：
	// floor 3: UNLOCK, trunk=NO,  branch=0 -> 主线 mission 9 (require_level=201)
	// floor 1: UNLOCK, trunk=YES, branch=1 -> 支线2 mission 3
	// floor 2: UNLOCK, trunk=NO,  branch=0 -> 主线 mission 5 (require_level=196)
	// floor 4: LOCK,   trunk=NO,  branch=0 -> 不可挑战
	w := protocol.NewWriter()
	w.WriteUint8(protocol.RuneStoneMissionResultSuccess)
	w.WriteUint16(4)
	// floor 3
	w.WriteInt8(3).WriteUint8(protocol.RuneStoneMissionFlagUnlock).WriteUint8(protocol.RuneStoneMissionNo).WriteInt8(0)
	// floor 1
	w.WriteInt8(1).WriteUint8(protocol.RuneStoneMissionFlagUnlock).WriteUint8(protocol.RuneStoneMissionYes).WriteInt8(1)
	// floor 2
	w.WriteInt8(2).WriteUint8(protocol.RuneStoneMissionFlagUnlock).WriteUint8(protocol.RuneStoneMissionNo).WriteInt8(0)
	// floor 4
	w.WriteInt8(4).WriteUint8(protocol.RuneStoneMissionFlagLock).WriteUint8(protocol.RuneStoneMissionNo).WriteInt8(0)

	info, err := protocol.ParseRuneStoneMissionInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseRuneStoneMissionInfo error: %v", err)
	}
	if info.IsPassAll() {
		t.Fatalf("IsPassAll() = true, want false")
	}
	if info.Floors[0].Floor != 1 || info.Floors[1].Floor != 2 || info.Floors[2].Floor != 3 {
		t.Fatalf("Floors not sorted ascending: %+v", info.Floors)
	}

	// 等级 210：应优先主线 5 (第2章主线) -> 主线 9 (第3章主线) -> 支线 3 (第1章支线2)
	cands := info.NextCandidateMissions(nil, 210)
	if len(cands) != 3 || cands[0].MissionID != 5 || cands[1].MissionID != 9 || cands[2].MissionID != 3 {
		t.Fatalf("cands(lv=210) = %+v, want [5, 9, 3]", cands)
	}

	// 等级 198：主线 9 (需 201 级) 被过滤，仅剩主线 5 与支线 3
	candsLv := info.NextCandidateMissions(nil, 198)
	if len(candsLv) != 2 || candsLv[0].MissionID != 5 || candsLv[1].MissionID != 3 {
		t.Fatalf("cands(lv=198) = %+v, want [5, 3]", candsLv)
	}

	// 跳过主线 5 后：顺延到主线 9 与支线 3
	candsSkip := info.NextCandidateMissions(map[int16]bool{5: true}, 210)
	if len(candsSkip) != 2 || candsSkip[0].MissionID != 9 || candsSkip[1].MissionID != 3 {
		t.Fatalf("cands(skip 5) = %+v, want [9, 3]", candsSkip)
	}
}

func TestParseRuneStoneMissionInfo_FailureCode(t *testing.T) {
	info, err := protocol.ParseRuneStoneMissionInfo([]byte{protocol.RuneStoneMissionResultFunctionUnopen})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Result != protocol.RuneStoneMissionResultFunctionUnopen {
		t.Fatalf("Result = %d, want %d", info.Result, protocol.RuneStoneMissionResultFunctionUnopen)
	}
	if _, err := protocol.ParseRuneStoneMissionInfo(nil); err == nil {
		t.Fatalf("expected error on empty payload")
	}
}

func TestParseRuneStoneMissionEnterResult(t *testing.T) {
	// 2026-12-15 实机抓包样本 (configs/qq.yaml): 0x09 = ALREADY_COMPLETE
	res, err := protocol.ParseRuneStoneMissionEnterResult([]byte{0x09})
	if err != nil || res != protocol.RuneStoneMissionResultAlreadyComplete {
		t.Fatalf("got (%d, %v), want (%d, nil)", res, err, protocol.RuneStoneMissionResultAlreadyComplete)
	}
	if _, err := protocol.ParseRuneStoneMissionEnterResult(nil); err == nil {
		t.Fatalf("expected error on empty enter payload")
	}
}

func TestParseRuneStoneMissionFightResult(t *testing.T) {
	// 1. 2026-12-15 实机抓包样本 (configs/qq.yaml): NO_ENTER_MISSION(12) + 空战报 + next_waves=0 + 空奖励 + cd=0
	liveNoEnter, _ := hex.DecodeString("0c000000000000000000")
	r1, err := protocol.ParseRuneStoneMissionFightResult(liveNoEnter)
	if err != nil {
		t.Fatalf("parse liveNoEnter error: %v", err)
	}
	if r1.Result != protocol.RuneStoneMissionResultNoEnterMission || r1.Won() || !r1.HasTail || r1.NextWaves != 0 || r1.CDOverTimestamp != 0 {
		t.Fatalf("r1 = %+v, unexpected", r1)
	}

	// 2. 构造完整合法空战报 + 成功 + next_waves=2 + 1 条奖励 + cd=1700000010
	w := protocol.NewWriter()
	w.WriteUint8(protocol.RuneStoneMissionResultSuccess)
	w.WriteUint16(0) // war_result count = 0
	w.WriteInt8(2)   // next_waves = 2
	w.WriteUint16(1) // award_list count = 1
	w.WriteInt32(5414).WriteInt32(3).WriteUint8(1)
	w.WriteInt32(1700000010)
	r2, err := protocol.ParseRuneStoneMissionFightResult(w.Bytes())
	if err != nil {
		t.Fatalf("parse r2 error: %v", err)
	}
	if !r2.Won() || !r2.HasTail || r2.NextWaves != 2 || len(r2.Awards) != 1 || r2.Awards[0].ItemID != 5414 || r2.Awards[0].Count != 3 || r2.CDOverTimestamp != 1700000010 {
		t.Fatalf("r2 = %+v, unexpected", r2)
	}

	// 3. 含战报但截断（验证战报 schema 变更降级路径仍可准确区分胜负）：
	// result=5(SUCCESS), war_count=1, b0=3, winner_id=234797(0x0003952d)
	winHead, _ := hex.DecodeString("050001030003952d0000")
	r3, err := protocol.ParseRuneStoneMissionFightResult(winHead)
	if err != nil || !r3.Won() || !r3.HasWarReport || r3.WinnerID != 234797 || r3.HasTail {
		t.Fatalf("r3 = %+v err=%v, want Won=true HasWarReport=true HasTail=false", r3, err)
	}

	// 4. 战报败北样本: result=5, war_count=1, b0=3, winner_id=-1 (0xffffffff)
	lossHead, _ := hex.DecodeString("05000103ffffffff0000")
	r4, err := protocol.ParseRuneStoneMissionFightResult(lossHead)
	if err != nil || r4.Won() || !r4.HasWarReport || r4.WinnerID != -1 {
		t.Fatalf("r4 = %+v err=%v, want Won=false WinnerID=-1", r4, err)
	}

	// 5. TIME_CD(13) 带冷却时间戳
	wCD := protocol.NewWriter()
	wCD.WriteUint8(protocol.RuneStoneMissionResultTimeCD)
	wCD.WriteUint16(0) // empty war_result
	wCD.WriteInt8(1)
	wCD.WriteUint16(0)
	wCD.WriteInt32(1700000099)
	r5, err := protocol.ParseRuneStoneMissionFightResult(wCD.Bytes())
	if err != nil || r5.Result != protocol.RuneStoneMissionResultTimeCD || !r5.HasTail || r5.CDOverTimestamp != 1700000099 {
		t.Fatalf("r5 = %+v err=%v", r5, err)
	}

	// 6. 构造 1 条严格遵循 runeStoneWarResultSchema 的最小合法战报 + 尾部字段，验证 skipWireSchema 精确对齐！
	wFull := protocol.NewWriter()
	wFull.WriteUint8(protocol.RuneStoneMissionResultSuccess)
	wFull.WriteUint16(1)       // war_result count = 1
	wFull.WriteInt8(3)         // b0
	wFull.WriteInt32(234797)   // winner_id
	wFull.WriteUint16(0)       // war_result[2] array len=0
	wFull.WriteUint16(0)       // war_result[3] array len=0
	wFull.WriteInt16(1)        // h
	wFull.WriteInt32(0)        // i
	wFull.WriteInt32(0)        // i
	wFull.WriteInt8(0)         // next_waves = 0 (关卡通关!)
	wFull.WriteUint16(1)       // award_list count = 1
	wFull.WriteInt32(11).WriteInt32(1).WriteUint8(1)
	wFull.WriteInt32(1700000123)
	r6, err := protocol.ParseRuneStoneMissionFightResult(wFull.Bytes())
	if err != nil {
		t.Fatalf("parse r6 error: %v", err)
	}
	if !r6.Won() || !r6.HasWarReport || r6.WinnerID != 234797 || !r6.HasTail || r6.NextWaves != 0 || len(r6.Awards) != 1 || r6.Awards[0].ItemID != 11 || r6.CDOverTimestamp != 1700000123 {
		t.Fatalf("r6 = %+v, want full parsed win+tail", r6)
	}
}

func TestRuneStoneMissionHelpers(t *testing.T) {
	if got := protocol.RuneStoneMissionName(1); got != "第1章主线" {
		t.Fatalf("name(1) = %q", got)
	}
	if got := protocol.RuneStoneMissionName(4); got != "第1章支线(3)" {
		t.Fatalf("name(4) = %q", got)
	}
	if got := protocol.RuneStoneMissionName(29); got != "第8章主线" {
		t.Fatalf("name(29) = %q", got)
	}
	if got := protocol.RuneStoneMissionRequireLevel(1); got != 191 {
		t.Fatalf("reqLevel(1) = %d, want 191", got)
	}
	if got := protocol.RuneStoneMissionRequireLevel(8); got != 226 {
		t.Fatalf("reqLevel(8) = %d, want 226", got)
	}
	if got := protocol.RuneStoneMissionResultText(protocol.RuneStoneMissionResultTimeCD); got != "战斗冷却" {
		t.Fatalf("text(TIME_CD) = %q", got)
	}
}
