package protocol

import "testing"

func TestParseDragonBallLongPanResponse(t *testing.T) {
	w := NewWriter()
	w.WriteUint8(0)  // result=SUCCESS
	w.WriteUint16(2) // 2 grids

	// Grid 1: unlocked + equipped JinJiaLongLin (3) Lv.10
	w.WriteInt32(1).WriteInt32(1)
	w.WriteUint16(1)
	w.WriteInt32(5001).WriteInt16(3).WriteUint8(10).WriteUint8(10).WriteInt32(99999)
	w.WriteBytes([]byte{0, 0, 0, 0})
	w.WriteInt32(0).WriteInt32(2)
	w.WriteInt32(1) // is_active

	// Grid 2: locked (is_unlock=0), no ball
	w.WriteInt32(2).WriteInt32(0)
	w.WriteUint16(0)
	w.WriteInt32(0)

	w.WriteInt32(4).WriteInt32(10).WriteInt32(16)

	resp, err := ParseDragonBallLongPanResponse(w.Bytes())
	if err != nil {
		t.Fatalf("111/32 parse error: %v", err)
	}
	if len(resp.Grids) != 2 || resp.Grids[0].Ball == nil || resp.Grids[0].Ball.ItemID != 3 || resp.Grids[1].IsUnlock != 0 {
		t.Fatalf("unexpected longpan: %+v", resp)
	}
	if desc := DragonBallSkillDesc(3, 10); desc != "为全体增加神甲16" {
		t.Fatalf("unexpected desc: %q", desc)
	}
}
