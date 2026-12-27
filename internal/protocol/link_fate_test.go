package protocol

import "testing"

func TestParseLinkFateInfoResponseAndCalc(t *testing.T) {
	w := NewWriter()
	w.WriteInt16(5)  // pve_level
	w.WriteUint16(1) // 1 dish
	// dish 1 (伏羲仙缘)
	w.WriteUint8(uint8(LinkFateDishFuXi))
	// 2 roles
	w.WriteUint16(2)
	w.WriteInt32(1001)
	w.WriteInt16(594)
	w.WriteUint8(1)
	w.WriteUint8(LinkFateDeploy)
	w.WriteInt16(0)
	w.WriteInt32(1002)
	w.WriteInt16(604)
	w.WriteUint8(2)
	w.WriteUint8(LinkFateDeploy)
	w.WriteInt16(0)
	// 6 stones: 5 equipped (Lv.15, one has 强力23, one has 激励34) + 1 advanced (Lv.50, has 金身17)
	w.WriteUint16(6)
	writeStone := func(id int32, itemID int16, grid int32, lv int8, sn int16, hp int64, crit int32, adv int16) {
		w.WriteInt32(id)
		w.WriteInt16(itemID)
		w.WriteInt32(grid)
		w.WriteUint8(uint8(lv))
		w.WriteInt32(1000)
		w.WriteInt16(sn)
		w.WriteInt64(hp)
		for k := 0; k < 6; k++ {
			w.WriteInt32(0) // atk..mdef
		}
		w.WriteInt32(0)
		w.WriteInt32(0)
		w.WriteInt32(0) // hit, block, dodge
		w.WriteInt32(crit)
		w.WriteInt32(0)
		w.WriteInt32(0)
		w.WriteInt32(0)
		w.WriteInt32(0)
		w.WriteInt16(adv)
	}
	writeStone(1, 3946, 1, 15, LinkFateSupernaturalQiangLi, 100000, 100, 0) // hp=1000, crit=10, addon=12% -> 1120, 11.2
	writeStone(2, 3950, 2, 15, LinkFateSupernaturalJiLi, 100000, 0, 0)      // hp=1000, addon=2% -> 1020
	writeStone(3, 3954, 3, 15, 0, 0, 0, 0)
	writeStone(4, 3958, 4, 15, 0, 0, 0, 0)
	writeStone(5, 3962, 5, 15, 0, 0, 0, 0)
	writeStone(6, 3946, 0, 50, 17, 50000, 0, 1) // adv hp=500, addon=2% -> 510
	w.WriteInt16(0)                             // advanced_flag
	w.WriteInt16(0)                             // advanced_level
	w.WriteUint8(LinkFateUnlock)
	w.WriteInt16(2)

	info, err := ParseLinkFateInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseLinkFateInfoResponse err = %v", err)
	}
	if info.PVELevel != 5 || len(info.Dishes) != 1 || info.SpecialLockFlag != LinkFateUnlock || info.SpecialUnlockTokens != 2 {
		t.Fatalf("info = %+v", info)
	}
	d := info.Dishes[0]
	if len(d.EquipStones) != 5 || len(d.AdvancedStones) != 1 {
		t.Fatalf("EquipStones=%d AdvancedStones=%d", len(d.EquipStones), len(d.AdvancedStones))
	}
	totals := CalcLinkFateDishTotalAttrs(d)
	// hp = floor(1120 + 1020 + 510) = 2650, crit = floor(11.2) = 11
	if len(totals) != 2 || totals[0].Label != "生命" || totals[0].Value != 2650 || totals[1].Label != "暴击" || totals[1].Value != 11 {
		t.Fatalf("totals = %+v", totals)
	}
	mut, ok, _ := ResolveLinkFateActiveMutual(d)
	if !ok || mut.Name != "瞬杀3级" {
		t.Fatalf("ResolveLinkFateActiveMutual = %+v, %v", mut, ok)
	}
}
