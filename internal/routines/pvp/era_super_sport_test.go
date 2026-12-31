package pvp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func writeEraTestStr(buf *bytes.Buffer, s string) {
	_ = binary.Write(buf, binary.BigEndian, uint16(len(s)))
	buf.WriteString(s)
}

func encodeEraOpenStatus(openFlag, isShow, isFight int32) *protocol.Packet {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, openFlag)
	_ = binary.Write(&b, binary.BigEndian, isShow)
	_ = binary.Write(&b, binary.BigEndian, isFight)
	return &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportIsOpen, Payload: b.Bytes()}
}

func encodeEraMainPanel(season, round, selfLv, selfRank, attackNum, restFight, freshUsed, isFightTS int32, opps []protocol.EraSuperSportOpp) *protocol.Packet {
	var b bytes.Buffer
	for _, v := range []int32{season, round, 1735912800, 1739000000, 1, selfLv, selfRank, 1001, 0} {
		_ = binary.Write(&b, binary.BigEndian, v)
	}
	_ = binary.Write(&b, binary.BigEndian, uint16(len(opps)))
	for _, o := range opps {
		_ = binary.Write(&b, binary.BigEndian, o.OppID)
		_ = binary.Write(&b, binary.BigEndian, o.Rank)
		_ = binary.Write(&b, binary.BigEndian, o.PlayerID)
		writeEraTestStr(&b, o.ServerName)
		writeEraTestStr(&b, o.Nickname)
		_ = binary.Write(&b, binary.BigEndian, o.RoleID)
		_ = binary.Write(&b, binary.BigEndian, o.SuitID)
		_ = binary.Write(&b, binary.BigEndian, o.EraLevel)
		_ = binary.Write(&b, binary.BigEndian, uint16(len(o.DeployRoles)))
		for _, dr := range o.DeployRoles {
			_ = binary.Write(&b, binary.BigEndian, dr)
		}
	}
	_ = binary.Write(&b, binary.BigEndian, uint16(0)) // 0 fight reports
	for _, v := range []int32{attackNum, restFight, 5, freshUsed, isFightTS} {
		_ = binary.Write(&b, binary.BigEndian, v)
	}
	return &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportMainPanel, Payload: b.Bytes()}
}

func encodeEraShowPanel(season, round, selfLv, selfRank int32, tops []protocol.EraSuperSportTopPlayer) *protocol.Packet {
	var b bytes.Buffer
	for _, v := range []int32{season, round, 1, selfLv, selfRank, 1001, 0} {
		_ = binary.Write(&b, binary.BigEndian, v)
	}
	_ = binary.Write(&b, binary.BigEndian, uint16(len(tops)))
	for _, tp := range tops {
		_ = binary.Write(&b, binary.BigEndian, tp.Rank)
		_ = binary.Write(&b, binary.BigEndian, tp.PlayerID)
		writeEraTestStr(&b, tp.ServerName)
		writeEraTestStr(&b, tp.Nickname)
		_ = binary.Write(&b, binary.BigEndian, tp.RoleID)
		_ = binary.Write(&b, binary.BigEndian, tp.SuitID)
		_ = binary.Write(&b, binary.BigEndian, tp.EraLevel)
		_ = binary.Write(&b, binary.BigEndian, uint16(0))
		_ = binary.Write(&b, binary.BigEndian, tp.LikeNum)
		liked := int32(0)
		if tp.IsLiked {
			liked = 1
		}
		_ = binary.Write(&b, binary.BigEndian, liked)
	}
	_ = binary.Write(&b, binary.BigEndian, uint16(0))
	return &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportShowPanel, Payload: b.Bytes()}
}

func encodeEraFightResp(code uint8, isWin int32, newRank int32) *protocol.Packet {
	var b bytes.Buffer
	b.WriteByte(code)
	if code == protocol.EraSuperSportSuccess {
		b.Write([]byte{0x01, 0x02, 0x03}) // mock war report bytes
		_ = binary.Write(&b, binary.BigEndian, isWin)
		_ = binary.Write(&b, binary.BigEndian, newRank)
	}
	return &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportFight, Payload: b.Bytes()}
}

func encodeEraLikeResp(code uint8, itemID, itemNum int32) *protocol.Packet {
	var b bytes.Buffer
	b.WriteByte(code)
	if code == protocol.EraSuperSportSuccess {
		_ = binary.Write(&b, binary.BigEndian, uint16(1))
		_ = binary.Write(&b, binary.BigEndian, itemID)
		_ = binary.Write(&b, binary.BigEndian, itemNum)
	}
	return &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportLikeTop3, Payload: b.Bytes()}
}

func TestEraSuperSportRoutine_ShowPhaseLikesUnlikedTop3(t *testing.T) {
	var mu sync.Mutex
	var likedRanks []int32
	exitCalled := false

	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEraSuperSportIsOpen:
			_ = protocol.WritePacket(conn, encodeEraOpenStatus(1, 1, 0))
		case protocol.ActionIDEraSuperSportShowPanel:
			_ = protocol.WritePacket(conn, encodeEraShowPanel(4, 3, 120, 350, []protocol.EraSuperSportTopPlayer{
				{Rank: 1, PlayerID: 101, Nickname: "大佬一", EraLevel: 200, LikeNum: 50, IsLiked: true},
				{Rank: 2, PlayerID: 102, Nickname: "大佬二", EraLevel: 190, LikeNum: 30, IsLiked: false},
				{Rank: 3, PlayerID: 103, Nickname: "大佬三", EraLevel: 185, LikeNum: 20, IsLiked: false},
			}))
		case protocol.ActionIDEraSuperSportLikeTop3:
			rank := int32(binary.BigEndian.Uint32(pkt.Payload))
			mu.Lock()
			likedRanks = append(likedRanks, rank)
			mu.Unlock()
			_ = protocol.WritePacket(conn, encodeEraLikeResp(protocol.EraSuperSportSuccess, 9001, 6))
		case protocol.ActionIDEraSuperSportExitPanel:
			mu.Lock()
			exitCalled = true
			mu.Unlock()
			_ = protocol.WritePacket(conn, &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportExitPanel, Payload: []byte{0}})
		case 0x036C0003:
			t.Errorf("FORBIDDEN: buy_fight_num (876/3) must never be called!")
		}
	})

	r := NewEraSuperSportRoutine()
	err := r.Execute(context.Background(), sess, nil)
	if err != nil {
		// On Thursday before 10:05 it may return CooldownError, otherwise nil.
		var cd *scheduler.CooldownError
		if !errors.As(err, &cd) {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(likedRanks) != 2 || likedRanks[0] != 2 || likedRanks[1] != 3 {
		t.Fatalf("expected likes for ranks [2 3], got %v", likedRanks)
	}
	if !exitCalled {
		t.Fatalf("expected exit_panel (876/12) to be called")
	}
}

func TestEraSuperSportRoutine_FightPhaseRefreshRankChangeAndLossAvoidance(t *testing.T) {
	var mu sync.Mutex
	restFight := int32(3)
	attackNum := int32(7)
	freshUsed := int32(0)
	selfRank := int32(420)
	fightSeq := 0
	var foughtOpps []int32
	exitCalled := false

	// Initial opps: all higher era level than self(100) -> should trigger free fresh_opp!
	// After fresh_opp: opp 1 (lv 100, rank 390, pid 201), opp 2 (lv 20, rank 380, pid 202), opp 3 (lv 15, rank 400, pid 203).
	// Balanced picks opp 2 (clearly weaker & higher rank 380).
	// Fight 1: returns OPP_RANK_CHANGE(3) -> must retry, NOT abort!
	// Fight 2: wins against opp 2 -> selfRank=380, restFight=2.
	// Next panel after win: opp 1 (lv 95, rank 360, pid 301 - loses!), opp 2 (lv 100, rank 370, pid 302).
	// Fight 3: picks opp 1 (lv 95 < 100), loses -> records pid 301 as lost!
	// Fight 4: avoids lost pid 301, picks opp 2 (pid 302), wins -> selfRank=370, restFight=0!
	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		mu.Lock()
		defer mu.Unlock()
		switch pkt.ActionID {
		case protocol.ActionIDEraSuperSportIsOpen:
			_ = protocol.WritePacket(conn, encodeEraOpenStatus(1, 0, 1))
		case protocol.ActionIDEraSuperSportMainPanel:
			var opps []protocol.EraSuperSportOpp
			if freshUsed == 0 {
				opps = []protocol.EraSuperSportOpp{
					{OppID: 1, Rank: 390, PlayerID: 101, Nickname: "鲸鱼A", EraLevel: 180},
					{OppID: 2, Rank: 400, PlayerID: 102, Nickname: "鲸鱼B", EraLevel: 150},
				}
			} else if selfRank == 420 {
				opps = []protocol.EraSuperSportOpp{
					{OppID: 1, Rank: 390, PlayerID: 201, Nickname: "同级", EraLevel: 100},
					{OppID: 2, Rank: 380, PlayerID: 202, Nickname: "软柿子高排", EraLevel: 20},
					{OppID: 3, Rank: 400, PlayerID: 203, Nickname: "软柿子低排", EraLevel: 15},
				}
			} else {
				opps = []protocol.EraSuperSportOpp{
					{OppID: 1, Rank: 360, PlayerID: 301, Nickname: "伪装大佬", EraLevel: 95},
					{OppID: 2, Rank: 370, PlayerID: 302, Nickname: "可赢对手", EraLevel: 100},
				}
			}
			_ = protocol.WritePacket(conn, encodeEraMainPanel(4, 3, 100, selfRank, attackNum, restFight, freshUsed, 1, opps))
		case protocol.ActionIDEraSuperSportFreshOpp:
			freshUsed++
			_ = protocol.WritePacket(conn, &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportFreshOpp, Payload: []byte{protocol.EraSuperSportSuccess}})
		case protocol.ActionIDEraSuperSportFight:
			oppID := int32(binary.BigEndian.Uint32(pkt.Payload))
			foughtOpps = append(foughtOpps, oppID)
			fightSeq++
			switch fightSeq {
			case 1:
				// Simulate OPP_RANK_CHANGE (3)
				_ = protocol.WritePacket(conn, encodeEraFightResp(protocol.EraSuperSportOppRankChange, 0, 0))
			case 2:
				// Win against opp 2 -> jump to rank 380
				selfRank = 380
				restFight--
				attackNum++
				_ = protocol.WritePacket(conn, encodeEraFightResp(protocol.EraSuperSportSuccess, 1, 380))
			case 3:
				// Lose against opp 1 (pid 301) -> stay rank 380
				restFight--
				attackNum++
				_ = protocol.WritePacket(conn, encodeEraFightResp(protocol.EraSuperSportSuccess, 0, 380))
			case 4:
				// Should now pick opp 2 (avoiding lost pid 301) and win!
				selfRank = 370
				restFight--
				attackNum++
				_ = protocol.WritePacket(conn, encodeEraFightResp(protocol.EraSuperSportSuccess, 1, 370))
			default:
				_ = protocol.WritePacket(conn, encodeEraFightResp(protocol.EraSuperSportNoFightNum, 0, 0))
			}
		case protocol.ActionIDEraSuperSportExitPanel:
			exitCalled = true
			_ = protocol.WritePacket(conn, &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportExitPanel, Payload: []byte{0}})
		case 0x036C0003:
			t.Errorf("FORBIDDEN: buy_fight_num (876/3) must never be called!")
		}
	})

	r := NewEraSuperSportRoutine(EraSuperSportConfig{Strategy: "balanced"})
	if err := r.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if freshUsed != 1 {
		t.Fatalf("expected 1 free refresh, got %d", freshUsed)
	}
	wantFights := []int32{2, 2, 1, 2}
	if len(foughtOpps) != len(wantFights) {
		t.Fatalf("foughtOpps mismatch: got %v, want %v", foughtOpps, wantFights)
	}
	for i := range wantFights {
		if foughtOpps[i] != wantFights[i] {
			t.Fatalf("fight[%d] oppID=%d, want %d (all=%v)", i, foughtOpps[i], wantFights[i], foughtOpps)
		}
	}
	if selfRank != 370 || restFight != 0 || !exitCalled {
		t.Fatalf("final state mismatch: rank=%d rest=%d exit=%v", selfRank, restFight, exitCalled)
	}
}

func TestEraSuperSportRoutine_NonFightWindowReturnsCooldown(t *testing.T) {
	sess := newPvPMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEraSuperSportIsOpen:
			_ = protocol.WritePacket(conn, encodeEraOpenStatus(1, 0, 0))
		case protocol.ActionIDEraSuperSportMainPanel:
			_ = protocol.WritePacket(conn, encodeEraMainPanel(4, 3, 100, 420, 0, 10, 0, 0, nil))
		case protocol.ActionIDEraSuperSportExitPanel:
			_ = protocol.WritePacket(conn, &protocol.Packet{ActionID: protocol.ActionIDEraSuperSportExitPanel, Payload: []byte{0}})
		}
	})
	r := NewEraSuperSportRoutine()
	err := r.Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError during non-fight window, got %v", err)
	}
}

func TestNextEraSuperSportCheckTime(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	// Thursday 08:15 -> Thursday 10:05
	thuMorning := time.Date(2026, 12, 31, 8, 15, 0, 0, loc)
	got := nextEraSuperSportCheckTime(thuMorning)
	want := time.Date(2026, 12, 31, 10, 5, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("Thu morning wake: got %v, want %v", got, want)
	}
	// Thursday 10:30 -> +30m
	thuMid := time.Date(2026, 12, 31, 10, 30, 0, 0, loc)
	if got := nextEraSuperSportCheckTime(thuMid); !got.Equal(thuMid.Add(30 * time.Minute)) {
		t.Fatalf("Thu mid wake: got %v, want +30m", got)
	}
}
