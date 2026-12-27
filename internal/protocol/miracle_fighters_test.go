package protocol

import "testing"

func TestParseMiracleFightersResponses(t *testing.T) {
	// 奇门一 (251/0)
	w1 := NewWriter()
	w1.WriteUint8(0)  // result=SUCCESS
	w1.WriteInt32(8)  // miracle_lock
	w1.WriteInt8(1)   // locked_count
	w1.WriteUint16(2) // 2 entries
	// Entry 0: 128 级满阶 -> 死门 16/16，聚气八阶 + 破甲八阶
	w1.WriteInt32(1)
	w1.WriteInt32(128)
	w1.WriteInt32(8)
	w1.WriteInt32(0)
	w1.WriteInt32(0)
	w1.WriteInt32(227943)
	// Entry 1: 120 级 -> 死门 8/16，聚气八阶 + 破甲七阶
	w1.WriteInt32(2)
	w1.WriteInt32(120)
	w1.WriteInt32(7)
	w1.WriteInt32(0)
	w1.WriteInt32(0)
	w1.WriteInt32(1006659)

	resp1, err := ParseMiracleFighters1Panel(w1.Bytes())
	if err != nil {
		t.Fatalf("ParseMiracleFighters1Panel error: %v", err)
	}
	e0 := resp1.FindByPlayerRoleID(227943)
	if e0 == nil || e0.MiracleLevel != 128 {
		t.Fatalf("unexpected entry 0: %+v", e0)
	}
	st0 := ResolveMiracleStatus(1, e0.MiracleLevel)
	if st0.DoorName != "死门" || st0.Stunt1Name != "聚气八阶" || st0.Stunt2Name != "破甲八阶" {
		t.Fatalf("unexpected status 128: %+v", st0)
	}
	st1 := ResolveMiracleStatus(1, 120)
	if st1.Stunt1Name != "聚气八阶" || st1.Stunt2Name != "破甲七阶" {
		t.Fatalf("unexpected status 120: %+v", st1)
	}

	// 奇门二 (392/0)
	w2 := NewWriter()
	w2.WriteUint8(0)
	w2.WriteInt32(8)
	w2.WriteInt8(0)
	w2.WriteUint16(1)
	w2.WriteInt32(1)
	w2.WriteInt32(128)
	w2.WriteInt32(8)
	w2.WriteInt32(0)
	w2.WriteInt32(0)
	w2.WriteInt32(227943)
	w2.WriteInt32(999) // daoyuan
	w2.WriteInt32(888) // ziqi

	resp2, err := ParseMiracleFighters2Panel(w2.Bytes())
	if err != nil {
		t.Fatalf("ParseMiracleFighters2Panel error: %v", err)
	}
	if resp2.DaoYuan != 999 || resp2.ZiQi != 888 {
		t.Fatalf("unexpected resources: %+v", resp2)
	}
	st2 := ResolveMiracleStatus(2, 128)
	if st2.DoorName != "死门" || st2.Stunt1Name != "负甲八阶" || st2.Stunt2Name != "铁甲八阶" {
		t.Fatalf("unexpected tier2 status 128: %+v", st2)
	}
	if a1 := Miracle1CumulativeAttrs(128); a1.Health <= 0 {
		t.Fatalf("expected positive miracle1 health, got %+v", a1)
	}
	if a2 := Miracle2CumulativeAttrs(128); a2.Health <= 0 {
		t.Fatalf("expected positive miracle2 health, got %+v", a2)
	}
}
