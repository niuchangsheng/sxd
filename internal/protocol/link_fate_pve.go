package protocol

import "fmt"

// 缘劫之谷协议 (Mod_LinkFatePve_Base, Module 233 = 0x00E9, 主服, 0 元宝)。
const (
	ModuleLinkFatePve uint16 = 233

	ActionIDLinkFatePveGetInfo uint32 = 0x00E90000 // 233/0 get_info
	ActionIDLinkFatePveFight   uint32 = 0x00E90001 // 233/1 fight (req: [Byte seq_id])

	LinkFatePveLevelLimit  uint8 = 0 // LEVEL_LIMIT
	LinkFatePveCompleteAll uint8 = 1 // COMPLETE_ALL
	LinkFatePveSuccess     uint8 = 2 // SUCCESS
	LinkFatePveLock        uint8 = 3 // LOCK
	LinkFatePveCD          uint8 = 4 // CD
	LinkFatePveTrue        uint8 = 5 // TRUE
	LinkFatePveFalse       uint8 = 6 // FALSE
)

// LinkFatePveStageMeta 缘劫之谷关卡静态配置（来自 Main.swf LinkFateTypeData.missionList）。
type LinkFatePveStageMeta struct {
	SeqID     int8
	TrialID   int8 // 1生缘劫 2尘缘劫 3情缘劫 4宿缘劫 5心缘劫
	NeedLevel int32
}

var LinkFatePveStages = []LinkFatePveStageMeta{
	{SeqID: 1, TrialID: 1, NeedLevel: 160},
	{SeqID: 2, TrialID: 1, NeedLevel: 160},
	{SeqID: 3, TrialID: 1, NeedLevel: 160},
	{SeqID: 4, TrialID: 1, NeedLevel: 160},
	{SeqID: 5, TrialID: 1, NeedLevel: 160},
	{SeqID: 6, TrialID: 2, NeedLevel: 165},
	{SeqID: 7, TrialID: 2, NeedLevel: 165},
	{SeqID: 8, TrialID: 2, NeedLevel: 165},
	{SeqID: 9, TrialID: 2, NeedLevel: 165},
	{SeqID: 10, TrialID: 2, NeedLevel: 165},
	{SeqID: 11, TrialID: 3, NeedLevel: 170},
	{SeqID: 12, TrialID: 3, NeedLevel: 170},
	{SeqID: 13, TrialID: 3, NeedLevel: 170},
	{SeqID: 14, TrialID: 3, NeedLevel: 170},
	{SeqID: 15, TrialID: 3, NeedLevel: 170},
	{SeqID: 16, TrialID: 4, NeedLevel: 175},
	{SeqID: 17, TrialID: 4, NeedLevel: 175},
	{SeqID: 18, TrialID: 4, NeedLevel: 175},
	{SeqID: 19, TrialID: 4, NeedLevel: 175},
	{SeqID: 20, TrialID: 4, NeedLevel: 175},
	{SeqID: 21, TrialID: 5, NeedLevel: 180},
	{SeqID: 22, TrialID: 5, NeedLevel: 180},
	{SeqID: 23, TrialID: 5, NeedLevel: 180},
	{SeqID: 24, TrialID: 5, NeedLevel: 180},
	{SeqID: 25, TrialID: 5, NeedLevel: 180},
}

func LinkFatePveTrialName(trialID int8) string {
	switch trialID {
	case 1:
		return "生缘劫"
	case 2:
		return "尘缘劫"
	case 3:
		return "情缘劫"
	case 4:
		return "宿缘劫"
	case 5:
		return "心缘劫"
	default:
		return fmt.Sprintf("第%d劫", trialID)
	}
}

func LinkFatePveResultName(code uint8) string {
	switch code {
	case LinkFatePveLevelLimit:
		return "等级不足"
	case LinkFatePveCompleteAll:
		return "已全部通关"
	case LinkFatePveSuccess:
		return "成功"
	case LinkFatePveLock:
		return "关卡未解锁"
	case LinkFatePveCD:
		return "战斗冷却中"
	default:
		return fmt.Sprintf("未知(%d)", code)
	}
}

func BuildLinkFatePveGetInfoPacket() *Packet {
	return NewPacket(ActionIDLinkFatePveGetInfo, nil)
}

func BuildLinkFatePveFightPacket(seqID int8) *Packet {
	w := NewWriter()
	w.WriteInt8(seqID)
	return NewPacket(ActionIDLinkFatePveFight, w.Bytes())
}

type LinkFatePveProgress struct {
	SeqID int8
	Star  int8
}

// ParseLinkFatePveInfo 解析 233/0 get_info: [[Byte seq_id, Byte star]]。
func ParseLinkFatePveInfo(payload []byte) ([]LinkFatePveProgress, error) {
	r := NewReader(payload)
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/link_fate_pve: get_info count: %w", err)
	}
	out := make([]LinkFatePveProgress, 0, n)
	for i := 0; i < int(n); i++ {
		seq, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("protocol/link_fate_pve: seq[%d]: %w", i, err)
		}
		star, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("protocol/link_fate_pve: star[%d]: %w", i, err)
		}
		out = append(out, LinkFatePveProgress{SeqID: seq, Star: star})
	}
	return out, nil
}

type LinkFatePveFightResult struct {
	Result uint8
	CDTime int32 // 当 Result==CD 或尾随存在时表示剩余冷却
}

// ParseLinkFatePveFight 解析 233/1 fight: [UByte result, war_report..., Byte mainCount, UByte openGrid, [[Int, Byte]], Int cdTime]。
func ParseLinkFatePveFight(payload []byte) (*LinkFatePveFightResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/link_fate_pve: fight empty payload")
	}
	out := &LinkFatePveFightResult{Result: payload[0]}
	if len(payload) >= 5 {
		r := NewReader(payload[len(payload)-4:])
		if cd, err := r.ReadInt32(); err == nil && cd >= 0 && cd < 86400000 {
			out.CDTime = cd
		}
	}
	return out, nil
}
