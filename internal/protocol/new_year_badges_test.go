package protocol

import "testing"

func TestNewYearBadgesPacketsAndParsers(t *testing.T) {
	if pkt := BuildNewYearBadgesAlightPacket(3, 4); pkt.ActionID != ActionIDNewYearBadgesAlight {
		t.Fatalf("unexpected alight action: %#x", pkt.ActionID)
	} else {
		r := NewReader(pkt.Payload)
		x, _ := r.ReadInt8()
		y, _ := r.ReadInt8()
		if x != 3 || y != 4 || r.Remaining() != 0 {
			t.Fatalf("unexpected alight payload: (%d,%d) rem=%d", x, y, r.Remaining())
		}
	}

	w := NewWriter()
	w.WriteUint16(2)
	w.WriteInt32(6001)
	w.WriteInt32(5)
	w.WriteInt32(6002)
	w.WriteInt32(2)
	w.WriteUint16(2)
	w.WriteInt32(6001)
	w.WriteInt32(1)
	w.WriteInt8(0)
	w.WriteInt8(1)
	w.WriteInt8(1)
	w.WriteInt8(0)
	w.WriteInt32(1747)
	w.WriteInt32(100000)
	w.WriteInt8(1)
	w.WriteInt8(6)
	w.WriteInt8(1)
	w.WriteInt8(1)
	w.WriteInt8(0)

	info, err := ParseNewYearBadgesInfo(w.Bytes())
	if err != nil {
		t.Fatalf("ParseNewYearBadgesInfo failed: %v", err)
	}
	if len(info.Badges) != 2 || info.Badges[0].ItemID != 6001 || info.Badges[0].Num != 5 {
		t.Fatalf("unexpected badges: %+v", info.Badges)
	}
	if len(info.Grids) != 2 || info.Grids[0].Type != 0 || info.Grids[0].IsAlight || !info.Grids[1].IsAlight || info.BigAwardGot {
		t.Fatalf("unexpected grids/bigAward: %+v", info)
	}

	wa := NewWriter()
	wa.WriteUint8(NewYearBadgesResultSuccess)
	wa.WriteUint16(1)
	wa.WriteInt8(6)
	wa.WriteInt8(1)
	wa.WriteInt32(1747)
	wa.WriteInt32(100000)
	ar, err := ParseNewYearBadgesAlightResult(wa.Bytes())
	if err != nil || ar.Result != NewYearBadgesResultSuccess || len(ar.Awards) != 1 || ar.Awards[0].ItemID != 1747 {
		t.Fatalf("unexpected alight result: %+v err=%v", ar, err)
	}
}
