package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// 1. 伙伴出征 (Mod_PartnerExpedition_Base, Module 462 = 0x01CE, 主服, 纯 0 元宝)
	ActionIDPartnerExpeditionPanel          uint32 = 0x01CE0000 // 462/0 panel_info
	ActionIDPartnerExpeditionGoOn           uint32 = 0x01CE0001 // 462/1 go_on
	ActionIDPartnerExpeditionGainGoOnAward  uint32 = 0x01CE0003 // 462/3 gain_go_on_award
	ActionIDPartnerExpeditionGainTotalAward uint32 = 0x01CE0004 // 462/4 gain_total_award
	PartnerExpeditionSuccess                uint8  = 0

	// 2. 仙界废墟 (Mod_StRuins_Base, Module 189 = 0x00BD, 仙界跨服, 纯 0 元宝)
	ActionIDStRuinsInfo      uint32 = 0x00BD0000 // 189/0 st_ruins_info
	ActionIDStRuinsFindScrap uint32 = 0x00BD0001 // 189/1 find_scrap
	ActionIDStRuinsMerge     uint32 = 0x00BD0006 // 189/6 merge
	ActionIDStRuinsDelivery  uint32 = 0x00BD0007 // 189/7 delivery
	StRuinsSuccess           uint8  = 0

	// 3. 宗门福地 (Mod_SectBlessLand_Base, Module 870 = 0x0366, 仙盟城镇会话, 0 元宝)
	ActionIDSectBlessLandGetStep        uint32 = 0x03660000 // 870/0 get_step
	ActionIDSectBlessLandTreeAwardPanel uint32 = 0x03660003 // 870/3 tree_level_award_panel
	ActionIDSectBlessLandGetTreeAward   uint32 = 0x03660004 // 870/4 get_tree_level_award
	SectBlessLandSuccess                uint8  = 0

	// 4. 圣域秘境探宝 (Mod_SaTrials_Base, Module 511 = 0x01FF, 圣域连接, 仅免费开箱与阶段领奖, 严禁 reset_trials)
	ActionIDSaTrialsPanelInfo     uint32 = 0x01FF0000 // 511/0 get_panel_info
	ActionIDSaTrialsOpenBox       uint32 = 0x01FF0003 // 511/3 open_box
	ActionIDSaTrialsGainStepAward uint32 = 0x01FF0006 // 511/6 gain_step_award
	SaTrialsSuccess               uint8  = 0

	// 5. 炼丹炉收丹 (Mod_AlchemyStove_Base, Module 647 = 0x0287, 主服, 仅收取已炼成丹药)
	ActionIDAlchemyStovePanel     uint32 = 0x02870000 // 647/0 get_panel_info
	ActionIDAlchemyStoveGainAward uint32 = 0x02870007 // 647/7 gain_award
	AlchemyStoveSuccess           uint8  = 2

	// 6. 人间界 Boss 礼包 (Mod_HumanWorldBossFight_Base, Module 530 = 0x0212, 主服, 0 元宝)
	ActionIDHumanWorldBossGiftInfo  uint32 = 0x02120003 // 530/3 get_gift_info
	ActionIDHumanWorldBossGiftClaim uint32 = 0x02120005 // 530/5 gain_gift_award
	HumanWorldBossSuccess           uint8  = 0
)

// PartnerExpeditionTotalAwardCosts 对应官方 PartnerExpeditionType.totalAwardList 累计积分领奖档位。
var PartnerExpeditionTotalAwardCosts = []int32{100, 200, 300, 400, 500}

// --- 1. 伙伴出征 (462) ---
type PartnerExpeditionMission struct {
	GridID        int32
	MissionID     int32
	IsGoOn        int32 // 1=进行中/待领奖, 0=空闲未派出
	EndTime       int32 // Unix 时间戳
	PlayerRoleIDs []int32
}

type PartnerExpeditionPanel struct {
	TotalScore     int32
	MaxGoOnCount   int32
	Missions       []PartnerExpeditionMission
	GainedTotalMap map[int32]bool
}

func BuildPartnerExpeditionPanelPacket() *Packet { return buildEmpty(ActionIDPartnerExpeditionPanel) }

func BuildPartnerExpeditionGoOnPacket(gridID int32, playerRoleIDs []int32) (*Packet, error) {
	if gridID <= 0 || len(playerRoleIDs) == 0 {
		return nil, fmt.Errorf("protocol/partner_expedition: invalid gridID=%d or empty roles", gridID)
	}
	buf := bytes.NewBuffer(make([]byte, 0, 6+len(playerRoleIDs)*4))
	_ = binary.Write(buf, binary.BigEndian, gridID)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(playerRoleIDs)))
	for _, rid := range playerRoleIDs {
		_ = binary.Write(buf, binary.BigEndian, rid)
	}
	return NewPacket(ActionIDPartnerExpeditionGoOn, buf.Bytes()), nil
}

func BuildPartnerExpeditionGainGoOnAwardPacket(gridID int32) *Packet {
	return buildInt32(ActionIDPartnerExpeditionGainGoOnAward, gridID)
}

func BuildPartnerExpeditionGainTotalAwardPacket(costNum int32) *Packet {
	return buildInt32(ActionIDPartnerExpeditionGainTotalAward, costNum)
}

func ParsePartnerExpeditionPanel(payload []byte) (*PartnerExpeditionPanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 10 {
		return nil, fmt.Errorf("protocol/partner_expedition: panel payload short (%d)", len(payload))
	}
	out := &PartnerExpeditionPanel{GainedTotalMap: make(map[int32]bool)}
	_ = binary.Read(r, binary.BigEndian, &out.TotalScore)
	_ = binary.Read(r, binary.BigEndian, &out.MaxGoOnCount)

	var mCount uint16
	if err := binary.Read(r, binary.BigEndian, &mCount); err != nil {
		return nil, err
	}
	out.Missions = make([]PartnerExpeditionMission, 0, mCount)
	for i := 0; i < int(mCount); i++ {
		var m PartnerExpeditionMission
		if err := binary.Read(r, binary.BigEndian, &m.GridID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &m.MissionID)
		_ = binary.Read(r, binary.BigEndian, &m.IsGoOn)
		_ = binary.Read(r, binary.BigEndian, &m.EndTime)
		var rCount uint16
		if err := binary.Read(r, binary.BigEndian, &rCount); err != nil {
			return nil, err
		}
		for j := 0; j < int(rCount); j++ {
			var prid, rid int32
			if err := binary.Read(r, binary.BigEndian, &prid); err != nil {
				return nil, err
			}
			_ = binary.Read(r, binary.BigEndian, &rid)
			if prid > 0 {
				m.PlayerRoleIDs = append(m.PlayerRoleIDs, prid)
			}
		}
		out.Missions = append(out.Missions, m)
	}

	if r.Len() >= 2 {
		var tCount uint16
		if err := binary.Read(r, binary.BigEndian, &tCount); err == nil {
			for i := 0; i < int(tCount); i++ {
				var c int32
				if err := binary.Read(r, binary.BigEndian, &c); err != nil {
					break
				}
				out.GainedTotalMap[c] = true
			}
		}
	}
	return out, nil
}

// --- 2. 仙界废墟 (189) ---
type StRuinsNode struct {
	Pos   int8
	Flag  int8
	State int8
}

type StRuinsInfo struct {
	Nodes     []StRuinsNode
	LeftTimes int32
	Field2    int32
	Field3    int32
}

func BuildStRuinsInfoPacket() *Packet     { return buildEmpty(ActionIDStRuinsInfo) }
func BuildStRuinsMergePacket() *Packet    { return buildEmpty(ActionIDStRuinsMerge) }
func BuildStRuinsDeliveryPacket() *Packet { return buildEmpty(ActionIDStRuinsDelivery) }
func BuildStRuinsFindScrapPacket(pos int8) *Packet {
	return NewPacket(ActionIDStRuinsFindScrap, []byte{byte(pos)})
}

func ParseStRuinsInfo(payload []byte) (*StRuinsInfo, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/st_ruins: info short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := &StRuinsInfo{Nodes: make([]StRuinsNode, 0, n)}
	for i := 0; i < int(n); i++ {
		var node StRuinsNode
		if err := binary.Read(r, binary.BigEndian, &node.Pos); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &node.Flag)
		_ = binary.Read(r, binary.BigEndian, &node.State)
		out.Nodes = append(out.Nodes, node)
	}
	if r.Len() >= 12 {
		_ = binary.Read(r, binary.BigEndian, &out.LeftTimes)
		_ = binary.Read(r, binary.BigEndian, &out.Field2)
		_ = binary.Read(r, binary.BigEndian, &out.Field3)
	}
	return out, nil
}

// --- 3. 宗门福地 (870) ---
type SectBlessLandTreeAwards struct {
	Result   uint8
	Claimed  map[int32]bool
	NowLevel int32
}

func BuildSectBlessLandGetStepPacket() *Packet { return buildEmpty(ActionIDSectBlessLandGetStep) }
func BuildSectBlessLandTreeAwardPanelPacket(sectID int32) *Packet {
	return buildInt32(ActionIDSectBlessLandTreeAwardPanel, sectID)
}
func BuildSectBlessLandGetTreeAwardPacket(sectID, level int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 8))
	_ = binary.Write(buf, binary.BigEndian, sectID)
	_ = binary.Write(buf, binary.BigEndian, level)
	return NewPacket(ActionIDSectBlessLandGetTreeAward, buf.Bytes())
}

func ParseSectBlessLandTreeAwards(payload []byte) (*SectBlessLandTreeAwards, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 3 {
		return nil, fmt.Errorf("protocol/sect_bless_land: tree_level_award_panel short")
	}
	out := &SectBlessLandTreeAwards{Claimed: make(map[int32]bool)}
	_ = binary.Read(r, binary.BigEndian, &out.Result)
	if out.Result != SectBlessLandSuccess {
		return out, nil
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	for i := 0; i < int(n); i++ {
		var lv int32
		if err := binary.Read(r, binary.BigEndian, &lv); err != nil {
			return nil, err
		}
		out.Claimed[lv] = true
	}
	if r.Len() >= 4 {
		_ = binary.Read(r, binary.BigEndian, &out.NowLevel)
	}
	return out, nil
}

// --- 4. 圣域秘境探宝 (511) ---
func BuildSaTrialsPanelInfoPacket() *Packet     { return buildEmpty(ActionIDSaTrialsPanelInfo) }
func BuildSaTrialsOpenBoxPacket() *Packet       { return buildEmpty(ActionIDSaTrialsOpenBox) }
func BuildSaTrialsGainStepAwardPacket() *Packet { return buildEmpty(ActionIDSaTrialsGainStepAward) }

// --- 5. 炼丹炉收丹 (647) ---
type AlchemyStoveHeader struct {
	FinishTime    int32
	HasRefineNum  int32
	NeedRefineNum int32
	CurFormulaID  int32
	StoveExp      int32
	StoveLevel    int32
	ResultCount   int
}

func BuildAlchemyStovePanelPacket() *Packet     { return buildEmpty(ActionIDAlchemyStovePanel) }
func BuildAlchemyStoveGainAwardPacket() *Packet { return buildEmpty(ActionIDAlchemyStoveGainAward) }

func ParseAlchemyStoveHeader(payload []byte) (*AlchemyStoveHeader, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 26 {
		return nil, fmt.Errorf("protocol/alchemy_stove: panel short (%d)", len(payload))
	}
	out := &AlchemyStoveHeader{}
	_ = binary.Read(r, binary.BigEndian, &out.FinishTime)
	_ = binary.Read(r, binary.BigEndian, &out.HasRefineNum)
	_ = binary.Read(r, binary.BigEndian, &out.NeedRefineNum)
	_ = binary.Read(r, binary.BigEndian, &out.CurFormulaID)
	_ = binary.Read(r, binary.BigEndian, &out.StoveExp)
	_ = binary.Read(r, binary.BigEndian, &out.StoveLevel)
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out.ResultCount = int(n)
	return out, nil
}

// --- 6. 人间界 Boss 礼包 (530) ---
type HumanWorldBossGift struct {
	BossID int32
	GiftID int32
	State  int32 // 1=可领取 (未领)
}

func BuildHumanWorldBossGiftInfoPacket() *Packet { return buildEmpty(ActionIDHumanWorldBossGiftInfo) }
func BuildHumanWorldBossGiftClaimPacket(bossID, giftID int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 8))
	_ = binary.Write(buf, binary.BigEndian, bossID)
	_ = binary.Write(buf, binary.BigEndian, giftID)
	return NewPacket(ActionIDHumanWorldBossGiftClaim, buf.Bytes())
}

// ParseHumanWorldBossGiftInfo 解析 530/3:
// [[[boss_id(i32), [[gift_id(i32), [[item_id(i32), item_num(i32)]], state(i32), param(i32)]], boss_param(i32)]]]
func ParseHumanWorldBossGiftInfo(payload []byte) ([]HumanWorldBossGift, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/human_world_boss: gift_info short")
	}
	var bossN uint16
	if err := binary.Read(r, binary.BigEndian, &bossN); err != nil {
		return nil, err
	}
	var out []HumanWorldBossGift
	for i := 0; i < int(bossN); i++ {
		var bossID int32
		if err := binary.Read(r, binary.BigEndian, &bossID); err != nil {
			return nil, err
		}
		var giftN uint16
		if err := binary.Read(r, binary.BigEndian, &giftN); err != nil {
			return nil, err
		}
		for j := 0; j < int(giftN); j++ {
			var giftID, state, extra int32
			if err := binary.Read(r, binary.BigEndian, &giftID); err != nil {
				return nil, err
			}
			var itemN uint16
			if err := binary.Read(r, binary.BigEndian, &itemN); err != nil {
				return nil, err
			}
			for k := 0; k < int(itemN); k++ {
				var iid, inum int32
				_ = binary.Read(r, binary.BigEndian, &iid)
				_ = binary.Read(r, binary.BigEndian, &inum)
			}
			_ = binary.Read(r, binary.BigEndian, &state)
			_ = binary.Read(r, binary.BigEndian, &extra)
			out = append(out, HumanWorldBossGift{BossID: bossID, GiftID: giftID, State: state})
		}
		var bossTail int32
		_ = binary.Read(r, binary.BigEndian, &bossTail)
	}
	return out, nil
}
