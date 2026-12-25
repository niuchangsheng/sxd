package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// Mod_Jewel_Base (Module 207 = 0x00CF)
	ActionIDJewelGetPackList uint32 = 0x00CF0000 // 207/0 获取魔石背包列表
	ActionIDJewelGetScrap    uint32 = 0x00CF0001 // 207/1 获取魔石碎片数量与福神免费次数
	ActionIDJewelMake        uint32 = 0x00CF0004 // 207/4 合成魔石

	JewelResultSuccess        uint8 = 0
	JewelResultItemNotExist   uint8 = 1
	JewelResultGridNotExist   uint8 = 2
	JewelResultPackFull       uint8 = 3
	JewelResultNotEnoughJewel uint8 = 4
	JewelResultNotEnoughCoin  uint8 = 5

	JewelScrapItemID int16 = 3050
	JewelCoinPerMake int64 = 200000
)

// JewelRecipe 对应官方 JewelItemTypeData 静态合成表。
type JewelRecipe struct {
	Level       int   `json:"level"`        // 1..10
	ItemID      int16 `json:"item_id"`      // 3051..3060
	MaterialID  int16 `json:"material_id"`  // 3050 (碎片) 或 3051..3059
	MaterialNum int32 `json:"material_num"` // lv1=10 碎片, lv2..10=3 上一级魔石
	CoinCost    int64 `json:"coin_cost"`    // 200000 铜钱/次
}

// JewelRecipes 为 1~10 级魔石官方合成配方（按 level-1 索引）。
var JewelRecipes = []JewelRecipe{
	{Level: 1, ItemID: 3051, MaterialID: 3050, MaterialNum: 10, CoinCost: JewelCoinPerMake},
	{Level: 2, ItemID: 3052, MaterialID: 3051, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 3, ItemID: 3053, MaterialID: 3052, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 4, ItemID: 3054, MaterialID: 3053, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 5, ItemID: 3055, MaterialID: 3054, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 6, ItemID: 3056, MaterialID: 3055, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 7, ItemID: 3057, MaterialID: 3056, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 8, ItemID: 3058, MaterialID: 3057, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 9, ItemID: 3059, MaterialID: 3058, MaterialNum: 3, CoinCost: JewelCoinPerMake},
	{Level: 10, ItemID: 3060, MaterialID: 3059, MaterialNum: 3, CoinCost: JewelCoinPerMake},
}

// JewelRecipeByLevel 按等级 (1..10) 查找魔石合成配方。
func JewelRecipeByLevel(level int) (JewelRecipe, bool) {
	if level < 1 || level > len(JewelRecipes) {
		return JewelRecipe{}, false
	}
	return JewelRecipes[level-1], true
}

// JewelPackEntry 对应 207/0 与 207/4 中的单条魔石记录。
type JewelPackEntry struct {
	PlayerJewelID     int32
	ItemID            int16
	GridID            int16
	Level             int16
	Number            int32
	PlayerItemID      int32
	JewelUpgradeLevel int32
}

// JewelScrapResponse 对应 207/1 (get_player_jewel_scrap)。
type JewelScrapResponse struct {
	JewelScrap     int32
	FreeTimes      int32 // 福神降临免费合成剩余次数
}

// JewelMakeResponse 对应 207/4 (make_jewel)。
type JewelMakeResponse struct {
	Result     uint8
	JewelScrap int32
	Changed    []JewelPackEntry
}

func (r *JewelMakeResponse) OK() bool {
	return r != nil && r.Result == JewelResultSuccess
}

func BuildJewelGetPackListPacket() *Packet {
	return NewPacket(ActionIDJewelGetPackList, []byte{})
}

func BuildJewelGetScrapPacket() *Packet {
	return NewPacket(ActionIDJewelGetScrap, []byte{})
}

func BuildJewelMakePacket(targetItemID int16, count int32) (*Packet, error) {
	if targetItemID < 3051 || targetItemID > 3060 {
		return nil, fmt.Errorf("protocol/jewel: invalid target item_id %d", targetItemID)
	}
	if count <= 0 {
		return nil, fmt.Errorf("protocol/jewel: invalid make count %d", count)
	}
	buf := bytes.NewBuffer(make([]byte, 0, 6))
	_ = binary.Write(buf, binary.BigEndian, targetItemID)
	_ = binary.Write(buf, binary.BigEndian, count)
	return NewPacket(ActionIDJewelMake, buf.Bytes()), nil
}

func readJewelEntryList(r *bytes.Reader) ([]JewelPackEntry, error) {
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/jewel: entry list count truncated")
	}
	var count uint16
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return nil, err
	}
	// Each entry: Int32(4) + Int16(2)*3 + Int32(4)*3 = 22 bytes
	if r.Len() < int(count)*22 {
		return nil, fmt.Errorf("protocol/jewel: entry list truncated (count=%d rem=%d)", count, r.Len())
	}
	out := make([]JewelPackEntry, count)
	for i := 0; i < int(count); i++ {
		e := &out[i]
		_ = binary.Read(r, binary.BigEndian, &e.PlayerJewelID)
		_ = binary.Read(r, binary.BigEndian, &e.ItemID)
		_ = binary.Read(r, binary.BigEndian, &e.GridID)
		_ = binary.Read(r, binary.BigEndian, &e.Level)
		_ = binary.Read(r, binary.BigEndian, &e.Number)
		_ = binary.Read(r, binary.BigEndian, &e.PlayerItemID)
		_ = binary.Read(r, binary.BigEndian, &e.JewelUpgradeLevel)
	}
	return out, nil
}

func ParseJewelPackListResponse(payload []byte) ([]JewelPackEntry, error) {
	return readJewelEntryList(bytes.NewReader(payload))
}

func ParseJewelScrapResponse(payload []byte) (*JewelScrapResponse, error) {
	if len(payload) < 8 {
		return nil, fmt.Errorf("protocol/jewel: scrap payload too short (%d)", len(payload))
	}
	r := bytes.NewReader(payload)
	resp := &JewelScrapResponse{}
	_ = binary.Read(r, binary.BigEndian, &resp.JewelScrap)
	_ = binary.Read(r, binary.BigEndian, &resp.FreeTimes)
	return resp, nil
}

func ParseJewelMakeResponse(payload []byte) (*JewelMakeResponse, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/jewel: make payload empty")
	}
	r := bytes.NewReader(payload)
	resp := &JewelMakeResponse{}
	_ = binary.Read(r, binary.BigEndian, &resp.Result)
	if r.Len() < 4 {
		return resp, nil
	}
	_ = binary.Read(r, binary.BigEndian, &resp.JewelScrap)
	if r.Len() >= 2 {
		changed, err := readJewelEntryList(r)
		if err != nil {
			return nil, err
		}
		resp.Changed = changed
	}
	return resp, nil
}
