package protocol

import "fmt"

// 禁地之争协议 (Mod_ForbiddenArea_Base, Module 198 = 0x00C6, 主服, 0 元宝)。
// 普通层共 50 关 (seq=1..50, seq>=51 表示普通层已全通)，神秘层共 10 关 (hidden_seq=0..10)。
const (
	ModuleForbiddenArea uint16 = 198

	ActionIDForbiddenAreaInfo  uint32 = 0x00C60000 // 198/0 get_player_info
	ActionIDForbiddenAreaFight uint32 = 0x00C60001 // 198/1 fight

	ForbiddenAreaSuccess        uint8 = 0 // SUCCESS
	ForbiddenAreaFunctionNoOpen uint8 = 1 // FUNCTION_NO_OPEN
	ForbiddenAreaLevelLimit     uint8 = 2 // LEVEL_LIMIT
	ForbiddenAreaCompleteAll    uint8 = 3 // COMPLETE_ALL
	ForbiddenAreaCDTime         uint8 = 4 // CD_TIME

	ForbiddenAreaNormalMaxSeq int8 = 50
	ForbiddenAreaHiddenMaxSeq int8 = 10
)

func ForbiddenAreaResultName(code uint8) string {
	switch code {
	case ForbiddenAreaSuccess:
		return "成功"
	case ForbiddenAreaFunctionNoOpen:
		return "功能未开放"
	case ForbiddenAreaLevelLimit:
		return "等级不足"
	case ForbiddenAreaCompleteAll:
		return "已全部通关"
	case ForbiddenAreaCDTime:
		return "战斗冷却中"
	default:
		return fmt.Sprintf("未知(%d)", code)
	}
}

func BuildForbiddenAreaInfoPacket() *Packet  { return NewPacket(ActionIDForbiddenAreaInfo, nil) }
func BuildForbiddenAreaFightPacket() *Packet { return NewPacket(ActionIDForbiddenAreaFight, nil) }

type ForbiddenAreaInfo struct {
	Seq       int8  // 当前普通层待挑战关卡 (1..50; >=51 表示普通50关全通)
	Aura      int16 // 武魂奖励预览
	BoxID     int32 // 宝箱奖励预览
	HiddenSeq int8  // 神秘层当前待挑战层 (1..10; >10 表示神秘层10关全通)
}

func (i *ForbiddenAreaInfo) AllCleared() bool {
	if i == nil {
		return false
	}
	return i.Seq > ForbiddenAreaNormalMaxSeq && i.HiddenSeq > ForbiddenAreaHiddenMaxSeq
}

// ParseForbiddenAreaInfo 解析 198/0 get_player_info: [Byte seq, Short aura, Int box_id, Byte hidden_seq]。
func ParseForbiddenAreaInfo(payload []byte) (*ForbiddenAreaInfo, error) {
	r := NewReader(payload)
	seq, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("protocol/forbidden_area: seq: %w", err)
	}
	aura, err := r.ReadInt16()
	if err != nil {
		return nil, fmt.Errorf("protocol/forbidden_area: aura: %w", err)
	}
	boxID, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("protocol/forbidden_area: box_id: %w", err)
	}
	hiddenSeq, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("protocol/forbidden_area: hidden_seq: %w", err)
	}
	return &ForbiddenAreaInfo{Seq: seq, Aura: aura, BoxID: boxID, HiddenSeq: hiddenSeq}, nil
}

type ForbiddenAreaFightResult struct {
	Result     uint8
	AwardAura  int16
	AwardBoxID int32
}

// ParseForbiddenAreaFight 解析 198/1 fight: [UByte result, Byte mainCount, war_result..., Short award_aura, Int award_box_id]。
func ParseForbiddenAreaFight(payload []byte) (*ForbiddenAreaFightResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/forbidden_area: fight empty payload")
	}
	out := &ForbiddenAreaFightResult{Result: payload[0]}
	if out.Result == ForbiddenAreaSuccess && len(payload) >= 7 {
		r := NewReader(payload[len(payload)-6:])
		out.AwardAura, _ = r.ReadInt16()
		out.AwardBoxID, _ = r.ReadInt32()
	}
	return out, nil
}
