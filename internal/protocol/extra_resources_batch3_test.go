package protocol_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestBatch3ProtocolsRoundTrip(t *testing.T) {
	// 1. WeekendPractice get_exp MUST hardcode NORMAL=18 (0 ingot!)
	pkt := protocol.BuildWeekendPracticeGetExpFreePacket(1)
	want := []byte{0x00, 0x00, 0x00, 0x01, 18}
	if !bytes.Equal(pkt.Payload, want) {
		t.Fatalf("weekend_practice get_exp payload got %x want %x", pkt.Payload, want)
	}

	// Parse open_panel
	wb := new(bytes.Buffer)
	_ = binary.Write(wb, binary.BigEndian, uint16(1))
	_ = binary.Write(wb, binary.BigEndian, int32(1)) // room_id
	_ = binary.Write(wb, binary.BigEndian, uint16(1))
	_ = binary.Write(wb, binary.BigEndian, int32(9001))
	_ = binary.Write(wb, binary.BigEndian, int32(42))
	_ = binary.Write(wb, binary.BigEndian, int32(1))
	_ = binary.Write(wb, binary.BigEndian, int32(0))
	_ = binary.Write(wb, binary.BigEndian, int32(2))
	_ = binary.Write(wb, binary.BigEndian, int32(0))
	_ = binary.Write(wb, binary.BigEndian, int32(300))
	_ = binary.Write(wb, binary.BigEndian, protocol.WeekendPracticeStateFinish)
	rooms, err := protocol.ParseWeekendPracticeOpenPanel(wb.Bytes())
	if err != nil || len(rooms) != 1 || rooms[0].PracticeState != protocol.WeekendPracticeStateFinish || rooms[0].Roles[0].PlayerRoleID != 9001 {
		t.Fatalf("unexpected weekend practice rooms: %+v err=%v", rooms, err)
	}

	// 2. MySoulBookPanel
	sb := new(bytes.Buffer)
	_ = binary.Write(sb, binary.BigEndian, uint16(1))
	for _, v := range []int32{12, 1, 3, 0, 1, 1, 50, 2} {
		_ = binary.Write(sb, binary.BigEndian, v)
	}
	book, err := protocol.ParseMySoulBookPanel(sb.Bytes())
	if err != nil || len(book.Souls) != 1 || book.Souls[0].HuntSoulID != 12 || book.Souls[0].IsHaveAward != 1 || book.StepValue != 50 {
		t.Fatalf("unexpected soul book: %+v err=%v", book, err)
	}

	// 3. UproarHeavenPalaceInfo
	ub := new(bytes.Buffer)
	_ = binary.Write(ub, binary.BigEndian, uint16(1))
	_ = binary.Write(ub, binary.BigEndian, int32(1))
	_ = binary.Write(ub, binary.BigEndian, int8(1)) // pass
	_ = binary.Write(ub, binary.BigEndian, int8(1)) // open
	_ = binary.Write(ub, binary.BigEndian, int8(0)) // canFight
	_ = binary.Write(ub, binary.BigEndian, int8(0)) // warFail
	palaces, err := protocol.ParseUproarHeavenPalaceInfo(ub.Bytes())
	if err != nil || len(palaces) != 1 || !palaces[0].Pass || !palaces[0].Open {
		t.Fatalf("unexpected palaces: %+v err=%v", palaces, err)
	}

	// 4. CommonAchievementInfo
	cb := new(bytes.Buffer)
	_ = binary.Write(cb, binary.BigEndian, uint16(1))
	_ = binary.Write(cb, binary.BigEndian, int32(101))
	_ = binary.Write(cb, binary.BigEndian, int32(1))
	_ = binary.Write(cb, binary.BigEndian, int32(5))
	achs, err := protocol.ParseCommonAchievementInfo(cb.Bytes())
	if err != nil || len(achs) != 1 || achs[0].ID != 101 || achs[0].State != 1 {
		t.Fatalf("unexpected achievements: %+v err=%v", achs, err)
	}
}
