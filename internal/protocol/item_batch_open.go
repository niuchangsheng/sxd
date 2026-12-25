package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// ActionIDItemBatchGridItem 游戏内“一键打开礼包”协议 (Mod_Item_Base.player_batch_grid_item: Module 2, Action 170 -> 0x000200AA)
	ActionIDItemBatchGridItem uint32 = 0x000200AA

	// ItemBatchOpenSuccess 对应客户端 Mod_Item_Base.SUCCESS = 162。
	ItemBatchOpenSuccess uint8 = 162

	// ItemTypeHuoDongLiBao 对应 ItemType.HuoDongLiBao (活动礼包)。
	ItemTypeHuoDongLiBao = 10009

	// ItemTypeRandomLiBao 对应 ItemType.RandomLiBao (随机礼包)。
	ItemTypeRandomLiBao = 10011
)

// oneKeyOpenGiftItemIDs 对应官方客户端 ItemAutoGiftOpenType.itemIds 显式允许一键打开的 21 个道具 ID。
var oneKeyOpenGiftItemIDs = map[int32]struct{}{
	1545: {},
	1905: {},
	1906: {},
	2290: {},
	2464: {},
	2478: {},
	2479: {},
	2480: {},
	4062: {},
	4274: {},
	4291: {},
	4392: {},
	4611: {},
	4982: {},
	5104: {},
	5180: {},
	5605: {},
	5638: {},
	6134: {},
	6135: {},
	6241: {},
}

// OneKeyGiftBucket 按官方 RoleMsgView.getGiftGridIds 规则返回道具所属的一键开礼包分桶优先级：
//   - 1: type_id == 10009 (ItemType.HuoDongLiBao 活动礼包)
//   - 2: type_id == 10011 (ItemType.RandomLiBao 随机礼包)
//   - 3: item_id 在 ItemAutoGiftOpenType.itemIds 白名单内
//   - 0: 不属于官方“一键打开礼包”范围（例如自选礼包、装备、消耗品等）
func OneKeyGiftBucket(itemID int32, typeID int) int {
	switch typeID {
	case ItemTypeHuoDongLiBao:
		return 1
	case ItemTypeRandomLiBao:
		return 2
	}
	if _, ok := oneKeyOpenGiftItemIDs[itemID]; ok {
		return 3
	}
	return 0
}

// IsOneKeyOpenGift 判断指定道具是否符合官方“一键打开礼包”筛选条件。
func IsOneKeyOpenGift(itemID int32, typeID int) bool {
	return OneKeyGiftBucket(itemID, typeID) > 0
}

// BatchOpenGiftReward 表示 Mod 2/170 回包中的单项获得道具记录。
type BatchOpenGiftReward struct {
	ItemID  int32
	ItemNum int32
}

// BatchOpenGiftResponse 对应 Mod 2 Act 170 (player_batch_grid_item) 的回包结构：
// [UByteUtil result, [[IntUtil gift_item_id]], [[IntUtil item_id, IntUtil item_num]]]
type BatchOpenGiftResponse struct {
	Result            uint8
	OpenedGiftItemIDs []int32
	Rewards           []BatchOpenGiftReward
}

// OK 判断回包是否成功 (result == Mod_Item_Base.SUCCESS = 162)。
func (r *BatchOpenGiftResponse) OK() bool {
	return r != nil && r.Result == ItemBatchOpenSuccess
}

// BuildBatchOpenGiftPacket 构造 Mod 2 Act 170 (player_batch_grid_item) 请求封包。
// 请求结构: [[IntUtil]] -> uint16 count + count * int32(grid_id)。
func BuildBatchOpenGiftPacket(gridIDs []int32) (*Packet, error) {
	if len(gridIDs) == 0 {
		return nil, fmt.Errorf("protocol/item_batch_open: gridIDs is empty")
	}
	if len(gridIDs) > 0xFFFF {
		return nil, fmt.Errorf("protocol/item_batch_open: gridIDs too many (%d)", len(gridIDs))
	}
	buf := bytes.NewBuffer(make([]byte, 0, 2+len(gridIDs)*4))
	_ = binary.Write(buf, binary.BigEndian, uint16(len(gridIDs)))
	for _, gid := range gridIDs {
		if gid <= 0 {
			return nil, fmt.Errorf("protocol/item_batch_open: invalid grid_id %d", gid)
		}
		_ = binary.Write(buf, binary.BigEndian, gid)
	}
	return NewPacket(ActionIDItemBatchGridItem, buf.Bytes()), nil
}

// ParseBatchOpenGiftResponse 解析 Mod 2 Act 170 (player_batch_grid_item) 回包。
func ParseBatchOpenGiftResponse(payload []byte) (*BatchOpenGiftResponse, error) {
	if len(payload) < 1 {
		return nil, ErrItemPayloadShort
	}
	r := bytes.NewReader(payload)
	resp := &BatchOpenGiftResponse{}
	if err := binary.Read(r, binary.BigEndian, &resp.Result); err != nil {
		return nil, fmt.Errorf("protocol/item_batch_open: read result: %w", err)
	}
	if r.Len() == 0 {
		return resp, nil
	}

	var giftCount uint16
	if err := binary.Read(r, binary.BigEndian, &giftCount); err != nil {
		return nil, fmt.Errorf("protocol/item_batch_open: read gift_array count: %w", err)
	}
	if r.Len() < int(giftCount)*4 {
		return nil, fmt.Errorf("protocol/item_batch_open: gift_array truncated (count=%d, rem=%d)", giftCount, r.Len())
	}
	resp.OpenedGiftItemIDs = make([]int32, giftCount)
	for i := 0; i < int(giftCount); i++ {
		if err := binary.Read(r, binary.BigEndian, &resp.OpenedGiftItemIDs[i]); err != nil {
			return nil, fmt.Errorf("protocol/item_batch_open: read gift_array[%d]: %w", i, err)
		}
	}

	if r.Len() == 0 {
		return resp, nil
	}
	var rewardCount uint16
	if err := binary.Read(r, binary.BigEndian, &rewardCount); err != nil {
		return nil, fmt.Errorf("protocol/item_batch_open: read item_array count: %w", err)
	}
	if r.Len() < int(rewardCount)*8 {
		return nil, fmt.Errorf("protocol/item_batch_open: item_array truncated (count=%d, rem=%d)", rewardCount, r.Len())
	}
	resp.Rewards = make([]BatchOpenGiftReward, rewardCount)
	for i := 0; i < int(rewardCount); i++ {
		if err := binary.Read(r, binary.BigEndian, &resp.Rewards[i].ItemID); err != nil {
			return nil, fmt.Errorf("protocol/item_batch_open: read reward[%d].item_id: %w", i, err)
		}
		if err := binary.Read(r, binary.BigEndian, &resp.Rewards[i].ItemNum); err != nil {
			return nil, fmt.Errorf("protocol/item_batch_open: read reward[%d].item_num: %w", i, err)
		}
	}
	return resp, nil
}
