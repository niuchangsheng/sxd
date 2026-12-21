package protocol

import (
	"testing"
)

func TestThreeWorldGetLoginInfoAndLoginPackets(t *testing.T) {
	pkt := BuildThreeWorldGetLoginInfoPacket(7)
	if pkt.ActionID != ActionIDThreeWorldGetLoginInfo {
		t.Fatalf("ActionID = 0x%08x, want 0x%08x", pkt.ActionID, ActionIDThreeWorldGetLoginInfo)
	}
	r := NewReader(pkt.Payload)
	fid, err := r.ReadInt32()
	if err != nil || fid != 7 {
		t.Fatalf("field_id = %d, err = %v", fid, err)
	}

	respBytes := NewWriter().
		WriteUint8(ThreeWorldSuccess).
		WriteString("10.0.0.8").
		WriteString("8301").
		WriteString("tw_s7").
		WriteString("node_7").
		WriteInt32(1797900000).
		WriteString("abcdef123456").
		Bytes()
	info, err := ParseThreeWorldGetLoginInfo(respBytes)
	if err != nil {
		t.Fatalf("ParseThreeWorldGetLoginInfo: %v", err)
	}
	if info.Result != ThreeWorldSuccess || info.Host != "10.0.0.8" || info.Port != 8301 ||
		info.ServerName != "tw_s7" || info.Node != "node_7" || info.Time != 1797900000 || info.PassCode != "abcdef123456" {
		t.Fatalf("unexpected info: %+v", info)
	}

	loginPkt, err := BuildThreeWorldLoginPacket(ThreeWorldLoginRequest{
		ServerName: info.ServerName,
		PlayerID:   123456,
		Node:       info.Node,
		Time:       info.Time,
		PassCode:   info.PassCode,
	})
	if err != nil {
		t.Fatalf("BuildThreeWorldLoginPacket: %v", err)
	}
	lr := NewReader(loginPkt.Payload)
	sn, _ := lr.ReadString()
	pid, _ := lr.ReadInt32()
	nd, _ := lr.ReadString()
	ts, _ := lr.ReadInt32()
	pc, _ := lr.ReadString()
	if sn != "tw_s7" || pid != 123456 || nd != "node_7" || ts != 1797900000 || pc != "abcdef123456" {
		t.Fatalf("login payload mismatch: sn=%q pid=%d nd=%q ts=%d pc=%q", sn, pid, nd, ts, pc)
	}

	loginRespBytes := NewWriter().
		WriteUint8(ThreeWorldSuccess).
		WriteInt32(99).
		WriteInt32(1797900005).
		WriteInt32(0).
		WriteInt32(2).
		Bytes()
	lres, err := ParseThreeWorldLoginResult(loginRespBytes)
	if err != nil {
		t.Fatalf("ParseThreeWorldLoginResult: %v", err)
	}
	if lres.Result != ThreeWorldSuccess || lres.RegID != 99 || lres.ServerTime != 1797900005 || lres.PKStep != 2 {
		t.Fatalf("unexpected login result: %+v", lres)
	}
}

func TestHumanWorldAutoPracticePanelAndSetPacket(t *testing.T) {
	// 构造 531/27 回包：4 座城镇（2 座已解锁，2 座未解锁）
	w := NewWriter().WriteUint8(HumanWorldSuccess).WriteUint16(4)
	w.WriteInt32(112).WriteInt32(1).WriteInt32(1) // 幽竹林 SUM=4 unlocked seq=1
	w.WriteInt32(107).WriteInt32(2).WriteInt32(1) // 星月坡 SUM=3 unlocked seq=2
	w.WriteInt32(131).WriteInt32(0).WriteInt32(0) // 囚灵塔 SUM=10 locked seq=0
	w.WriteInt32(141).WriteInt32(3).WriteInt32(0) // 封天陵 SUM=6 locked seq=3

	res, towns, err := ParseHumanWorldAutoPracticePanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseHumanWorldAutoPracticePanel: %v", err)
	}
	if res != HumanWorldSuccess || len(towns) != 4 {
		t.Fatalf("res=%d len=%d", res, len(towns))
	}
	cur := ExtractCurrentThreeWorldPriorities(towns)
	if cur != [3]int32{112, 107, 141} {
		t.Fatalf("current priorities = %v, want [112 107 141]", cur)
	}

	// 计算最优优先级：已解锁优先（112 SUM=4, 107 SUM=3），不足 3 座用未解锁最高 SUM 补齐（131 SUM=10）
	best := ComputeBestThreeWorldPriorities(towns, "")
	if len(best) != 3 || best[0] != 112 || best[1] != 107 || best[2] != 131 {
		t.Fatalf("best = %v, want [112 107 131]", best)
	}

	// 验证 531/28 set_auto_practice 封包严格遵循 [[1,t1],[2,t2],[3,t3]]
	setPkt := BuildHumanWorldSetAutoPracticePacket([]int32{131, 141})
	if setPkt.ActionID != ActionIDHumanWorldSetAutoPractice {
		t.Fatalf("ActionID = 0x%08x", setPkt.ActionID)
	}
	sr := NewReader(setPkt.Payload)
	cnt, err := sr.ReadUint16()
	if err != nil || cnt != 3 {
		t.Fatalf("cnt = %d, err = %v", cnt, err)
	}
	wantPairs := [][2]int32{{1, 131}, {2, 141}, {3, 0}}
	for i, wp := range wantPairs {
		seq, _ := sr.ReadInt32()
		tid, _ := sr.ReadInt32()
		if seq != wp[0] || tid != wp[1] {
			t.Fatalf("slot %d = [%d,%d], want %v", i, seq, tid, wp)
		}
	}
}

func TestComputeBestThreeWorldPriorities_DynamicUnlockAndTieBreak(t *testing.T) {
	// 全部 28 座城镇都必须在静态表中且五行和 > 0
	all := AllThreeWorldTowns()
	if len(all) != 28 {
		t.Fatalf("catalog len = %d, want 28", len(all))
	}
	for _, m := range all {
		if m.ElementSum() <= 0 || m.Capacity() <= 0 || m.Name == "" {
			t.Fatalf("invalid town meta: %+v", m)
		}
	}

	// 场景 1：仅普通/中级解锁，幽竹林(112: type=1, cap=150, SUM=4, 木2火1土1) vs 天泉涧(116: type=2, cap=90, SUM=4, 金2水2)
	// 同 SUM=4 时无偏向按容量 150 > 90 优先幽竹林；偏向金时天泉涧(金2) 反超幽竹林(金0)
	day1 := []ThreeWorldAutoTown{
		{TownID: 114, IsUnlock: true},  // 水云涧 SUM=2
		{TownID: 107, IsUnlock: true},  // 星月坡 SUM=3
		{TownID: 112, IsUnlock: true},  // 幽竹林 SUM=4 cap=150 金0木2
		{TownID: 116, IsUnlock: true},  // 天泉涧 SUM=4 cap=90  金2水2
		{TownID: 141, IsUnlock: false}, // 封天陵 SUM=6 locked
		{TownID: 131, IsUnlock: false}, // 囚灵塔 SUM=10 locked
	}
	gotNoPrefer := ComputeBestThreeWorldPriorities(day1, "")
	if gotNoPrefer[0] != 112 || gotNoPrefer[1] != 116 || gotNoPrefer[2] != 107 {
		t.Fatalf("day1 no prefer = %v, want [112 116 107]", gotNoPrefer)
	}
	gotPreferJin := ComputeBestThreeWorldPriorities(day1, "jin")
	if gotPreferJin[0] != 116 || gotPreferJin[1] != 112 || gotPreferJin[2] != 107 {
		t.Fatalf("day1 prefer jin = %v, want [116 112 107]", gotPreferJin)
	}

	// 场景 2：次日高级区解锁（141 封天陵 SUM=6, 131 囚灵塔 SUM=10），自动重排立即上位
	day2 := append([]ThreeWorldAutoTown(nil), day1...)
	day2[4].IsUnlock = true
	day2[5].IsUnlock = true
	gotDay2 := ComputeBestThreeWorldPriorities(day2, "")
	if gotDay2[0] != 131 || gotDay2[1] != 141 || gotDay2[2] != 112 {
		t.Fatalf("day2 unlocked = %v, want [131 141 112]", gotDay2)
	}

	// 顺延兜底队列应包含全部 6 座已解锁城镇且严格降序
	fallback := OrderedUnlockedThreeWorldTowns(day2, "")
	if len(fallback) != 6 || fallback[0] != 131 || fallback[1] != 141 || fallback[5] != 114 {
		t.Fatalf("fallback = %v", fallback)
	}
}

func TestParseHumanWorldAutoPracticeInfo(t *testing.T) {
	w := NewWriter().WriteUint8(HumanWorldSuccess).WriteUint16(3)
	w.WriteInt32(3).WriteInt32(107)
	w.WriteInt32(1).WriteInt32(131)
	w.WriteInt32(2).WriteInt32(141)

	res, slots, err := ParseHumanWorldAutoPracticeInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseHumanWorldAutoPracticeInfo: %v", err)
	}
	if res != HumanWorldSuccess || len(slots) != 3 {
		t.Fatalf("res=%d len=%d", res, len(slots))
	}
	if slots[0].Seq != 1 || slots[0].TownID != 131 || slots[1].TownID != 141 || slots[2].TownID != 107 {
		t.Fatalf("slots not sorted: %+v", slots)
	}
}
