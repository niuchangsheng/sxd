package protocol

import "fmt"

// 轮回战场协议 (Mod_CircleWar_Base, Module 108 = 0x006C, 主服, 0 元宝)。
// 统一涵盖轮回战场一 (level 1..6) 与轮回战场二 (level 7..12)，每重 10 关。
const (
	ModuleCircleWar uint16 = 108

	ActionIDCircleWarInfo      uint32 = 0x006C0000 // 108/0 circlewar_info
	ActionIDCircleWarChallenge uint32 = 0x006C0001 // 108/1 challenge

	CircleWarTopLoop        uint8 = 0 // TOP_LOOP (已达最高轮回上限)
	CircleWarSuccess        uint8 = 1 // SUCCESS
	CircleWarNoEnoughZodiac uint8 = 2 // NO_ENOUGH_ZODIAC (生肖未达要求)
	CircleWarFullLevel      uint8 = 3 // FULL_LEVEL (已全部通关)
	CircleWarFail           uint8 = 4 // FAIL
	CircleWarCDTime         uint8 = 5 // CD_TIME
	CircleWarBagFull        uint8 = 6 // BAG_FULL
	CircleWarNoEnoughLevel  uint8 = 7 // NO_ENOUGH_LEVEL
)

func CircleWarResultName(code uint8) string {
	switch code {
	case CircleWarTopLoop:
		return "已达最高轮回上限"
	case CircleWarSuccess:
		return "成功"
	case CircleWarNoEnoughZodiac:
		return "生肖未达要求"
	case CircleWarFullLevel:
		return "已全部通关"
	case CircleWarFail:
		return "挑战失败"
	case CircleWarCDTime:
		return "战斗冷却中"
	case CircleWarBagFull:
		return "背包已满"
	case CircleWarNoEnoughLevel:
		return "等级不足"
	default:
		return fmt.Sprintf("未知(%d)", code)
	}
}

func BuildCircleWarInfoPacket() *Packet      { return NewPacket(ActionIDCircleWarInfo, nil) }
func BuildCircleWarChallengePacket() *Packet { return NewPacket(ActionIDCircleWarChallenge, nil) }

type CircleWarInfo struct {
	Result     uint8
	Level      int8 // now_circle_level (1..12)
	Barrier    int8 // now_barrier (1..10)
}

// ParseCircleWarInfo 解析 108/0 circlewar_info: [UByte result, Byte now_circle_level, Byte now_barrier]。
func ParseCircleWarInfo(payload []byte) (*CircleWarInfo, error) {
	if len(payload) < 3 {
		return nil, fmt.Errorf("protocol/circle_war: info short (%d)", len(payload))
	}
	r := NewReader(payload)
	res, _ := r.ReadUint8()
	lv, _ := r.ReadInt8()
	bar, _ := r.ReadInt8()
	return &CircleWarInfo{Result: res, Level: lv, Barrier: bar}, nil
}

type CircleWarChallengeResult struct {
	Result               uint8
	Level                int8
	Barrier              int8
	SoulStoneAdd         int16
	AuraNum              int16
	BloodlineEssenceNum  int16
	XueHunShiNum         int16
	MainRoleNumber       int16
}

// ParseCircleWarChallenge 解析 108/1 challenge:
// [UByte result, Byte circlewar_level, Byte barrier, Short soul_stone, Short aura, Short bloodline_essence, Short xue_hun_shi, Short main_role_number, war_result...]。
func ParseCircleWarChallenge(payload []byte) (*CircleWarChallengeResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/circle_war: challenge empty")
	}
	r := NewReader(payload)
	out := &CircleWarChallengeResult{}
	out.Result, _ = r.ReadUint8()
	if r.Remaining() >= 2 {
		out.Level, _ = r.ReadInt8()
		out.Barrier, _ = r.ReadInt8()
	}
	if r.Remaining() >= 10 {
		out.SoulStoneAdd, _ = r.ReadInt16()
		out.AuraNum, _ = r.ReadInt16()
		out.BloodlineEssenceNum, _ = r.ReadInt16()
		out.XueHunShiNum, _ = r.ReadInt16()
		out.MainRoleNumber, _ = r.ReadInt16()
	}
	return out, nil
}
