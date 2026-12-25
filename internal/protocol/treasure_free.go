package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// 1. 神兵祝福免费礼 (Mod_MagicArms_Base, Module 131 = 0x0083, 主服)
	ActionIDMagicArmsBlessInfo uint32 = 0x0083000C // 131/12 magic_arms_bless_info
	ActionIDMagicArmsBlessGift uint32 = 0x0083000D // 131/13 get_magic_arms_bless_gift

	MagicArmsResultSuccess uint8 = 3
	// MagicArmsBlessGiftTypeFree 严格只允许发 0（免费礼）；1 为元宝折扣购买，严禁使用！
	MagicArmsBlessGiftTypeFree int8 = 0

	// 2. 先天至宝积分奖励 (Mod_NaturalTreasure_Base, Module 585 = 0x0249, 主服)
	ActionIDNaturalTreasureScoreInfo uint32 = 0x02490003 // 585/3 score_award_info
	ActionIDNaturalTreasureScoreGain uint32 = 0x02490004 // 585/4 gain_score_award

	NaturalTreasureResultSuccess uint8 = 0
)

// NaturalTreasureScoreTier 对应官方 NaturalTreasureTypeData.ScoreAward 11 档免费积分奖励。
type NaturalTreasureScoreTier struct {
	ID        int32
	NeedScore int32
}

var NaturalTreasureScoreTiers = []NaturalTreasureScoreTier{
	{ID: 1, NeedScore: 0},
	{ID: 2, NeedScore: 100},
	{ID: 3, NeedScore: 300},
	{ID: 4, NeedScore: 800},
	{ID: 5, NeedScore: 1600},
	{ID: 6, NeedScore: 2500},
	{ID: 7, NeedScore: 3500},
	{ID: 8, NeedScore: 4500},
	{ID: 9, NeedScore: 6000},
	{ID: 10, NeedScore: 8000},
	{ID: 11, NeedScore: 10000},
}

// MagicArmsBlessEntry 对应 131/12 回包单条神兵祝福礼包。
type MagicArmsBlessEntry struct {
	MagicArmsID int32
	IsGet       int8 // 0=未领免费礼, 1=已领
	IsBuy       int8
	Ingot       int32
	Discount    int32
	IsReach     int8 // 1=已达标可领免费礼
}

func BuildMagicArmsBlessInfoPacket() *Packet {
	return NewPacket(ActionIDMagicArmsBlessInfo, []byte{})
}

// BuildMagicArmsFreeBlessGiftPacket 构造 131/13 仅领取免费档 (type=0) 的请求包。
func BuildMagicArmsFreeBlessGiftPacket(magicArmsID int32) (*Packet, error) {
	if magicArmsID <= 0 {
		return nil, fmt.Errorf("protocol/treasure_free: invalid magic_arms_id %d", magicArmsID)
	}
	buf := bytes.NewBuffer(make([]byte, 0, 5))
	_ = binary.Write(buf, binary.BigEndian, magicArmsID)
	_ = binary.Write(buf, binary.BigEndian, MagicArmsBlessGiftTypeFree) // 硬编码 0 = 免费档
	return NewPacket(ActionIDMagicArmsBlessGift, buf.Bytes()), nil
}

// ParseMagicArmsBlessInfo 解析 131/12:
// [[magic_arms_id(i32), free_list([[i32,i32]]), is_get(i8), buy_list([[i32,i32]]), is_buy(i8), ingot(i32), discount(i32), is_reach(i8)]]
func ParseMagicArmsBlessInfo(payload []byte) ([]MagicArmsBlessEntry, error) {
	if len(payload) < 2 {
		return nil, fmt.Errorf("protocol/treasure_free: magic_arms_bless_info too short")
	}
	r := bytes.NewReader(payload)
	var count uint16
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return nil, err
	}
	out := make([]MagicArmsBlessEntry, 0, count)
	for i := 0; i < int(count); i++ {
		var e MagicArmsBlessEntry
		if err := binary.Read(r, binary.BigEndian, &e.MagicArmsID); err != nil {
			return nil, err
		}
		var freeN uint16
		if err := binary.Read(r, binary.BigEndian, &freeN); err != nil {
			return nil, err
		}
		if r.Len() < int(freeN)*8 {
			return nil, fmt.Errorf("protocol/treasure_free: free_list truncated")
		}
		for j := 0; j < int(freeN); j++ {
			var skip1, skip2 int32
			_ = binary.Read(r, binary.BigEndian, &skip1)
			_ = binary.Read(r, binary.BigEndian, &skip2)
		}
		if err := binary.Read(r, binary.BigEndian, &e.IsGet); err != nil {
			return nil, err
		}
		var buyN uint16
		if err := binary.Read(r, binary.BigEndian, &buyN); err != nil {
			return nil, err
		}
		if r.Len() < int(buyN)*8 {
			return nil, fmt.Errorf("protocol/treasure_free: buy_list truncated")
		}
		for j := 0; j < int(buyN); j++ {
			var skip1, skip2 int32
			_ = binary.Read(r, binary.BigEndian, &skip1)
			_ = binary.Read(r, binary.BigEndian, &skip2)
		}
		if err := binary.Read(r, binary.BigEndian, &e.IsBuy); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &e.Ingot); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &e.Discount); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &e.IsReach); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// NaturalTreasureScoreInfo 对应 585/3: [cur_score(i32), [[award_id(i32)]]]
type NaturalTreasureScoreInfo struct {
	CurScore int32
	Gained   map[int32]bool
}

func BuildNaturalTreasureScoreInfoPacket() *Packet {
	return NewPacket(ActionIDNaturalTreasureScoreInfo, []byte{})
}

func BuildNaturalTreasureScoreGainPacket(awardID int32) (*Packet, error) {
	if awardID <= 0 {
		return nil, fmt.Errorf("protocol/treasure_free: invalid award_id %d", awardID)
	}
	buf := bytes.NewBuffer(make([]byte, 0, 4))
	_ = binary.Write(buf, binary.BigEndian, awardID)
	return NewPacket(ActionIDNaturalTreasureScoreGain, buf.Bytes()), nil
}

func ParseNaturalTreasureScoreInfo(payload []byte) (*NaturalTreasureScoreInfo, error) {
	if len(payload) < 6 {
		return nil, fmt.Errorf("protocol/treasure_free: score_award_info too short (%d)", len(payload))
	}
	r := bytes.NewReader(payload)
	out := &NaturalTreasureScoreInfo{Gained: make(map[int32]bool)}
	if err := binary.Read(r, binary.BigEndian, &out.CurScore); err != nil {
		return nil, err
	}
	var count uint16
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return nil, err
	}
	if r.Len() < int(count)*4 {
		return nil, fmt.Errorf("protocol/treasure_free: gain_list truncated")
	}
	for i := 0; i < int(count); i++ {
		var id int32
		_ = binary.Read(r, binary.BigEndian, &id)
		out.Gained[id] = true
	}
	return out, nil
}
