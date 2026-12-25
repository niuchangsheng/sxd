package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// Mod_PhantomGem_Base (Module 695 = 0x02B7)
	ActionIDPhantomGemBagPanel    uint32 = 0x02B70001 // 695/1 幻兽宝石背包面板
	ActionIDPhantomGemStepUpPanel uint32 = 0x02B70002 // 695/2 幻兽宝石升阶面板
	ActionIDPhantomGemStepUp      uint32 = 0x02B70003 // 695/3 幻兽宝石升阶

	PhantomGemResultSuccess    uint8 = 0
	PhantomGemResultFailed     uint8 = 1
	PhantomGemResultLowExp     uint8 = 2
	PhantomGemResultProbFailed uint8 = 3
	PhantomGemResultTopStep    uint8 = 4
	PhantomGemResultNoProbItem uint8 = 5
	PhantomGemResultLowStep    uint8 = 6

	// PhantomGemSafeMaxStep 官方 ObjPhantomGemStep 中 init_prob=1000 (100% 必成功、0 损耗) 的最高安全阶数。
	// 从 5 阶升 6 阶起 init_prob=900 且失败会扣除 15030 经验，因此自动合成严禁超过 5 阶。
	PhantomGemSafeMaxStep int32 = 5
)

// PhantomGemStepInfo 对应官方 PhantomGemTypeData.ObjPhantomGemStep。
type PhantomGemStepInfo struct {
	StepID   int32
	Exp      int32
	InitProb int32 // 千分比：1000 = 100%
}

// PhantomGemStepTable 1~6 阶经验与成功率表。
var PhantomGemStepTable = map[int32]PhantomGemStepInfo{
	1: {StepID: 1, Exp: 100, InitProb: 1000},
	2: {StepID: 2, Exp: 300, InitProb: 1000},
	3: {StepID: 3, Exp: 900, InitProb: 1000},
	4: {StepID: 4, Exp: 2200, InitProb: 1000},
	5: {StepID: 5, Exp: 5500, InitProb: 1000},
	6: {StepID: 6, Exp: 13800, InitProb: 900},
}

// PhantomGemNames 对应官方 ObjPhantomGem 12 种宝石名称。
var PhantomGemNames = map[int32]string{
	1:  "红宝石",
	2:  "黄宝石",
	3:  "蓝宝石",
	4:  "橙宝石",
	5:  "绿宝石",
	6:  "黑宝石",
	7:  "紫宝石",
	8:  "海棠石",
	9:  "天青石",
	10: "玛瑙石",
	11: "玄青石",
	12: "孔雀石",
}

// PhantomGemEntry 对应 695/1 (bag_panel) 中的单颗幻兽宝石。
type PhantomGemEntry struct {
	PlayerGemID int32
	GemID       int32
	StepID      int32
	MeridiansID int32 // >0 表示已镶嵌在经脉上，0 表示在背包中闲置
	Exp         int32
}

func BuildPhantomGemBagPanelPacket() *Packet {
	return NewPacket(ActionIDPhantomGemBagPanel, []byte{})
}

func BuildPhantomGemStepUpPanelPacket(playerGemID int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 4))
	_ = binary.Write(buf, binary.BigEndian, playerGemID)
	return NewPacket(ActionIDPhantomGemStepUpPanel, buf.Bytes())
}

// BuildPhantomGemStepUpPacket 构造 695/3 (gem_step_up):
// Request: [IntUtil target_player_gem_id, [[IntUtil material_player_gem_id]], IntUtil prob_item_num]
func BuildPhantomGemStepUpPacket(targetPlayerGemID int32, materialGemIDs []int32, probItemNum int32) (*Packet, error) {
	if targetPlayerGemID <= 0 {
		return nil, fmt.Errorf("protocol/phantom_gem: invalid target_player_gem_id %d", targetPlayerGemID)
	}
	if len(materialGemIDs) == 0 {
		return nil, fmt.Errorf("protocol/phantom_gem: empty materialGemIDs")
	}
	buf := bytes.NewBuffer(make([]byte, 0, 10+len(materialGemIDs)*4))
	_ = binary.Write(buf, binary.BigEndian, targetPlayerGemID)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(materialGemIDs)))
	for _, mid := range materialGemIDs {
		_ = binary.Write(buf, binary.BigEndian, mid)
	}
	_ = binary.Write(buf, binary.BigEndian, probItemNum)
	return NewPacket(ActionIDPhantomGemStepUp, buf.Bytes()), nil
}

func ParsePhantomGemBagPanelResponse(payload []byte) ([]PhantomGemEntry, error) {
	if len(payload) < 2 {
		return nil, fmt.Errorf("protocol/phantom_gem: bag_panel payload too short")
	}
	r := bytes.NewReader(payload)
	var count uint16
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return nil, err
	}
	if r.Len() < int(count)*20 {
		return nil, fmt.Errorf("protocol/phantom_gem: bag_panel truncated (count=%d rem=%d)", count, r.Len())
	}
	out := make([]PhantomGemEntry, count)
	for i := 0; i < int(count); i++ {
		e := &out[i]
		_ = binary.Read(r, binary.BigEndian, &e.PlayerGemID)
		_ = binary.Read(r, binary.BigEndian, &e.GemID)
		_ = binary.Read(r, binary.BigEndian, &e.StepID)
		_ = binary.Read(r, binary.BigEndian, &e.MeridiansID)
		_ = binary.Read(r, binary.BigEndian, &e.Exp)
	}
	return out, nil
}

func ParsePhantomGemStepUpResponse(payload []byte) (uint8, error) {
	if len(payload) < 1 {
		return 0, fmt.Errorf("protocol/phantom_gem: step_up response empty")
	}
	return payload[0], nil
}
