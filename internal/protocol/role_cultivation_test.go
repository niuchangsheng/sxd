package protocol

import "testing"

func TestRoleCultivationCodecs_RoundTrip(t *testing.T) {
	// 1. 2/52 RoleEquipList
	w := NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(1001).WriteInt32(2002).WriteInt32(1).WriteInt32(180).WriteInt32(0).WriteInt32(1).WriteInt32(1).WriteInt32(12).WriteInt32(0)
	w.WriteUint8(5).WriteInt32(100).WriteInt32(0).WriteUint8(9).WriteInt16(3).WriteInt16(450).WriteUint8(2).WriteInt32(15)
	eqs, err := ParseRoleEquipListResponse(w.Bytes())
	if err != nil || len(eqs) != 1 || eqs[0].UpgradeLevel != 180 || eqs[0].GoldID != 12 || eqs[0].JewelLv != 9 || eqs[0].ExtremeUpgradeLevel != 15 {
		t.Fatalf("equip parse failed: %v %+v", err, eqs)
	}

	// 2. 144/0 OrangeEquipList
	w = NewWriter()
	w.WriteInt32(888).WriteUint16(1)
	w.WriteInt32(10).WriteInt32(501).WriteInt16(2).WriteInt32(9001).WriteInt32(50).WriteInt32(6)
	w.WriteUint16(1).WriteInt32(1).WriteInt32(1200)
	w.WriteUint16(0)
	w.WriteInt32(5).WriteInt32(3).WriteInt32(0).WriteInt32(0).WriteInt32(77).WriteInt32(0).WriteInt32(0)
	oe, err := ParseOrangeEquipListResponse(w.Bytes())
	if err != nil || oe.OrangeScrapNum != 888 || len(oe.Equipments) != 1 || oe.Equipments[0].StarLevel != 6 || oe.LingJingNum != 77 {
		t.Fatalf("orange equip parse failed: %v %+v", err, oe)
	}

	// 3. 168/1 FiveElements
	w = NewWriter()
	w.WriteUint16(1).WriteInt32(1).WriteInt32(3).WriteUint8(1).WriteInt32(10).WriteInt32(500).WriteInt16(0)
	w.WriteUint16(1).WriteUint8(1).WriteInt32(2500).WriteInt32(0)
	w.WriteUint8(45).WriteInt32(1200).WriteInt32(5000).WriteUint8(0).WriteUint8(0)
	fe, err := ParseRoleFiveElementsResponse(w.Bytes())
	if err != nil || fe.NowLevel != 45 || len(fe.Equips) != 1 || len(fe.Props) != 1 {
		t.Fatalf("five elements parse failed: %v %+v", err, fe)
	}

	// 4. 37/0 Dujie
	w = NewWriter()
	w.WriteInt32(9001).WriteUint8(10).WriteUint8(5).WriteUint8(10).WriteUint8(6)
	w.WriteInt32(200).WriteInt32(500).WriteInt32(300).WriteInt32(1200).WriteUint8(1).WriteUint8(0)
	dj, err := ParseRoleDujieInfoResponse(w.Bytes())
	if err != nil || dj.NowState != 10 || dj.NowStateLevel != 5 || DujieStateName(dj.NowState) != "仙人一阶" {
		t.Fatalf("dujie parse failed: %v %+v", err, dj)
	}

	// 5. 22/6 FateList
	w = NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(11).WriteInt16(99).WriteUint8(12).WriteInt32(4000).WriteInt32(9001).WriteUint8(1).WriteInt32(500).WriteUint8(0).WriteUint16(0).WriteInt32(0).WriteUint8(0)
	w.WriteInt32(99999).WriteUint8(8).WriteUint8(1).WriteUint8(1).WriteUint8(12).WriteInt32(0).WriteUint8(0)
	fl, err := ParseRoleFateListResponse(w.Bytes())
	if err != nil || fl.FatePower != 99999 || fl.CanWearNumber != 8 || len(fl.Fates) != 1 || fl.Fates[0].Level != 12 {
		t.Fatalf("fate list parse failed: %v %+v", err, fl)
	}

	// 6. 615/0 SoulAbyss
	w = NewWriter()
	w.WriteInt32(42).WriteUint16(1)
	w.WriteUint8(1).WriteInt32(10).WriteInt32(101).WriteUint16(2)
	w.WriteInt32(1001).WriteInt32(5).WriteInt32(1)
	w.WriteInt32(1002).WriteInt32(88).WriteInt32(2)
	w.WriteInt32(2203).WriteInt32(58)
	sa, err := ParseSoulAbyssPanelResponse(w.Bytes())
	if err != nil || sa.EarthLevel != 42 || len(sa.Souls) != 1 || len(sa.Souls[0].Roles) != 2 || sa.BookChapter != 2203 || sa.JieJing != 58 {
		t.Fatalf("soul abyss parse failed: %v %+v", err, sa)
	}

	// 7. 262/0 MainRoleSaint
	w = NewWriter()
	w.WriteUint16(1).WriteUint8(1).WriteInt64(100)
	w.WriteUint8(0).WriteUint8(1).WriteInt32(50)
	st, err := ParseMainRoleSaintInfoResponse(w.Bytes())
	if err != nil || !st.IsMainRoleSaint || st.ZiQiNum != 50 {
		t.Fatalf("saint parse failed: %v %+v", err, st)
	}
}
