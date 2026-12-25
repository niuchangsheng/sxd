package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestExtraResourcesProtocolParsers(t *testing.T) {
	// 1. DragonChallengeInfo
	db := new(bytes.Buffer)
	_ = binary.Write(db, binary.BigEndian, uint16(1))
	_ = binary.Write(db, binary.BigEndian, int16(3))
	_ = binary.Write(db, binary.BigEndian, int16(10))
	_ = binary.Write(db, binary.BigEndian, int16(0))
	_ = binary.Write(db, binary.BigEndian, int16(3))
	_ = binary.Write(db, binary.BigEndian, int32(1))
	_ = binary.Write(db, binary.BigEndian, int32(1))
	_ = binary.Write(db, binary.BigEndian, uint16(2))
	_ = binary.Write(db, binary.BigEndian, int8(1))
	_ = binary.Write(db, binary.BigEndian, int8(2))
	_ = binary.Write(db, binary.BigEndian, int8(1)) // is_can_practice
	_ = binary.Write(db, binary.BigEndian, int32(0)) // coin cost
	_ = binary.Write(db, binary.BigEndian, int32(3)) // left_challenge_times
	_ = binary.Write(db, binary.BigEndian, int32(0))
	_ = binary.Write(db, binary.BigEndian, int32(0))
	_ = binary.Write(db, binary.BigEndian, int32(50))
	dc, err := protocol.ParseDragonChallengeInfo(db.Bytes())
	if err != nil || dc.LeftChallengeTimes != 3 || len(dc.Missions) != 1 || !dc.Missions[0].CanPractice || dc.Missions[0].ID != 3 {
		t.Fatalf("unexpected dragon challenge info: %+v err=%v", dc, err)
	}

	// 2. EraSuperSportMainPanel
	eb := new(bytes.Buffer)
	for _, v := range []int32{1, 2, 100, 200, 3, 15, 42, 7, 8} {
		_ = binary.Write(eb, binary.BigEndian, v)
	}
	_ = binary.Write(eb, binary.BigEndian, uint16(1)) // 1 opp
	_ = binary.Write(eb, binary.BigEndian, int32(2))   // opp_id
	_ = binary.Write(eb, binary.BigEndian, int32(40))  // rank
	_ = binary.Write(eb, binary.BigEndian, int32(999)) // player_id
	_ = binary.Write(eb, binary.BigEndian, uint16(2))
	eb.WriteString("s1")
	_ = binary.Write(eb, binary.BigEndian, uint16(3))
	eb.WriteString("bot")
	_ = binary.Write(eb, binary.BigEndian, int32(1))  // role_id
	_ = binary.Write(eb, binary.BigEndian, int32(2))  // suit_id
	_ = binary.Write(eb, binary.BigEndian, int32(12)) // era_level
	_ = binary.Write(eb, binary.BigEndian, uint16(0)) // deploy list
	_ = binary.Write(eb, binary.BigEndian, uint16(0)) // report list
	_ = binary.Write(eb, binary.BigEndian, int32(2))  // attack_fight_num
	_ = binary.Write(eb, binary.BigEndian, int32(5))  // rest_fight_num
	es, err := protocol.ParseEraSuperSportMainPanel(eb.Bytes())
	if err != nil || es.RestFightNum != 5 || len(es.Opps) != 1 || es.Opps[0].Rank != 40 || es.Opps[0].EraLevel != 12 {
		t.Fatalf("unexpected era super sport panel: %+v err=%v", es, err)
	}

	// 3. SecretScroll header
	sb := new(bytes.Buffer)
	_ = binary.Write(sb, binary.BigEndian, protocol.SecretScrollSuccess)
	_ = binary.Write(sb, binary.BigEndian, int32(4))
	_ = binary.Write(sb, binary.BigEndian, int32(10))
	_ = binary.Write(sb, binary.BigEndian, uint16(2))
	_ = binary.Write(sb, binary.BigEndian, int32(1))
	_ = binary.Write(sb, binary.BigEndian, int32(2))
	ss, err := protocol.ParseSecretScrollLevelAwardHeader(sb.Bytes())
	if err != nil || ss.CurLevel != 4 || !ss.ClaimedSet[1] || !ss.ClaimedSet[2] || ss.ClaimedSet[3] {
		t.Fatalf("unexpected secret scroll header: %+v err=%v", ss, err)
	}
}
