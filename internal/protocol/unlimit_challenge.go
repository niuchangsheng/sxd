package protocol

import "fmt"

// 极限挑战协议 (Mod_UnlimitChallenge_Base, Module 169 = 0x00A9, 主服, 0 元宝)。
const (
	ModuleUnlimitChallenge uint16 = 169

	ActionIDUnlimitChallengeInfo         uint32 = 0x00A90000 // 169/0 player_unlimit_challenge_info
	ActionIDUnlimitChallengeMonsterInfo  uint32 = 0x00A90001 // 169/1 monster_deploy_info
	ActionIDUnlimitChallengeActivateBuff uint32 = 0x00A90002 // 169/2 activate_war_addition (req: [UByte addition_type])
	ActionIDUnlimitChallengeStart        uint32 = 0x00A90003 // 169/3 start_challenge
	ActionIDUnlimitChallengeGetAward     uint32 = 0x00A90004 // 169/4 get_award
	ActionIDUnlimitChallengeGetEndAward  uint32 = 0x00A90005 // 169/5 get_end_award
	ActionIDUnlimitChallengeEndBoxNumber uint32 = 0x00A90006 // 169/6 get_player_end_box_number

	// 临时属性加成类型
	UnlimitChallengeAddHealth  uint8 = 0 // HEALTH
	UnlimitChallengeAddAttack  uint8 = 1 // ATTACK
	UnlimitChallengeAddDefense uint8 = 2 // DEFENSE

	// 状态与返回码
	UnlimitChallengeCanChallenge   uint8 = 3  // CAN_CHALLENGE
	UnlimitChallengeCanntChallenge uint8 = 4  // CANNT_CHALLENGE
	UnlimitChallengeChallengeOver  uint8 = 5  // CHALLENGE_OVER
	UnlimitChallengeSuccess        uint8 = 6  // SUCCESS
	UnlimitChallengeNoEnoughStar   uint8 = 7  // NO_ENOUGH_STAR
	UnlimitChallengeFailed         uint8 = 8  // FAILED
	UnlimitChallengeHasAward       uint8 = 9  // HAS_AWARD
	UnlimitChallengePackFull       uint8 = 10 // PACK_FULL
)

func UnlimitChallengeResultName(code uint8) string {
	switch code {
	case UnlimitChallengeCanChallenge:
		return "可挑战"
	case UnlimitChallengeCanntChallenge:
		return "不可挑战"
	case UnlimitChallengeChallengeOver:
		return "挑战结束"
	case UnlimitChallengeSuccess:
		return "成功"
	case UnlimitChallengeNoEnoughStar:
		return "星星不足"
	case UnlimitChallengeFailed:
		return "失败"
	case UnlimitChallengeHasAward:
		return "有待领取奖励"
	case UnlimitChallengePackFull:
		return "背包已满"
	default:
		return fmt.Sprintf("未知(%d)", code)
	}
}

func BuildUnlimitChallengeInfoPacket() *Packet {
	return NewPacket(ActionIDUnlimitChallengeInfo, nil)
}

func BuildUnlimitChallengeActivateBuffPacket(addType uint8) *Packet {
	w := NewWriter()
	w.WriteUint8(addType)
	return NewPacket(ActionIDUnlimitChallengeActivateBuff, w.Bytes())
}

func BuildUnlimitChallengeStartPacket() *Packet {
	return NewPacket(ActionIDUnlimitChallengeStart, nil)
}

func BuildUnlimitChallengeGetAwardPacket() *Packet {
	return NewPacket(ActionIDUnlimitChallengeGetAward, nil)
}

func BuildUnlimitChallengeGetEndAwardPacket() *Packet {
	return NewPacket(ActionIDUnlimitChallengeGetEndAward, nil)
}

type UnlimitChallengeAddition struct {
	Type     uint8 // 0=生命, 1=攻击, 2=防御
	Addition int8
	NeedStar int8
}

type UnlimitChallengeLevelStar struct {
	Level   int16
	CurStar int32
}

type UnlimitChallengeInfo struct {
	State          uint8 // CAN_CHALLENGE(3) / CANNT_CHALLENGE(4) / CHALLENGE_OVER(5)
	CurLevel       int16
	Additions      []UnlimitChallengeAddition
	Star           int8
	WarChangeID    int32
	AwardBoxNumber int16
	LevelStars     []UnlimitChallengeLevelStar
	TotalStar      int32
	EndBoxNumber   int16
}

// ParseUnlimitChallengeInfo 解析 169/0 player_unlimit_challenge_info。
func ParseUnlimitChallengeInfo(payload []byte) (*UnlimitChallengeInfo, error) {
	r := NewReader(payload)
	out := &UnlimitChallengeInfo{}
	var err error
	if out.State, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("protocol/unlimit_challenge: state: %w", err)
	}
	if out.CurLevel, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("protocol/unlimit_challenge: cur_level: %w", err)
	}
	addN, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/unlimit_challenge: additions count: %w", err)
	}
	out.Additions = make([]UnlimitChallengeAddition, 0, addN)
	for i := 0; i < int(addN); i++ {
		var a UnlimitChallengeAddition
		if a.Type, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if a.Addition, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if a.NeedStar, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		out.Additions = append(out.Additions, a)
	}
	if out.Star, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	if out.WarChangeID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.AwardBoxNumber, err = r.ReadInt16(); err != nil {
		return nil, err
	}
	lsN, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.LevelStars = make([]UnlimitChallengeLevelStar, 0, lsN)
	for i := 0; i < int(lsN); i++ {
		var ls UnlimitChallengeLevelStar
		if ls.Level, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if ls.CurStar, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.LevelStars = append(out.LevelStars, ls)
	}
	if r.Remaining() >= 6 {
		out.TotalStar, _ = r.ReadInt32()
		out.EndBoxNumber, _ = r.ReadInt16()
	}
	return out, nil
}

// ParseUnlimitChallengeActivateBuff 解析 169/2 activate_war_addition: [UByte result, [[UByte, Byte, Byte]]]。
func ParseUnlimitChallengeActivateBuff(payload []byte) (uint8, []UnlimitChallengeAddition, error) {
	if len(payload) < 1 {
		return 0, nil, fmt.Errorf("protocol/unlimit_challenge: activate_war_addition empty")
	}
	r := NewReader(payload)
	code, _ := r.ReadUint8()
	var adds []UnlimitChallengeAddition
	if r.Remaining() >= 2 {
		if n, err := r.ReadUint16(); err == nil {
			adds = make([]UnlimitChallengeAddition, 0, n)
			for i := 0; i < int(n); i++ {
				t, e1 := r.ReadUint8()
				v, e2 := r.ReadInt8()
				s, e3 := r.ReadInt8()
				if e1 != nil || e2 != nil || e3 != nil {
					break
				}
				adds = append(adds, UnlimitChallengeAddition{Type: t, Addition: v, NeedStar: s})
			}
		}
	}
	return code, adds, nil
}
