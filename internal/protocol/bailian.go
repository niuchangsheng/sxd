// Package protocol 提供百炼乾坤一/二 (Mod_BaiLianQianKun_Base / Two, Module 272/320) 协议编解码。
package protocol

import (
	"fmt"
)

// 百炼乾坤动作 ID。
const (
	ActionIDBaiLianOneInfo  uint32 = 0x01100000
	ActionIDBaiLianOneFight uint32 = 0x01100001
	ActionIDBaiLianOneKey   uint32 = 0x01100002
	ActionIDBaiLianTwoInfo  uint32 = 0x01400000
	ActionIDBaiLianTwoFight uint32 = 0x01400001
	ActionIDBaiLianTwoKey   uint32 = 0x01400002
)

// 百炼乾坤一结果码 (Module 272)。
const (
	BaiLianOneHasGet      uint8 = 0
	BaiLianOneUnGet       uint8 = 1
	BaiLianOneCompleted   uint8 = 2
	BaiLianOneUncompleted uint8 = 3
	BaiLianOneActivate    uint8 = 4
	BaiLianOneNonActivate uint8 = 5
	BaiLianOneWin         uint8 = 6
	BaiLianOneLose        uint8 = 7
	BaiLianOneTimeCD      uint8 = 8
	BaiLianOneFailed      uint8 = 9
	BaiLianOneSuccess     uint8 = 10
	BaiLianOneFighting    uint8 = 11
	BaiLianOneLock        uint8 = 12
	BaiLianOnePass        uint8 = 13
)

// 百炼乾坤二结果码 (Module 320)。
const (
	BaiLianTwoHasGet     uint8 = 0
	BaiLianTwoUnGet      uint8 = 1
	BaiLianTwoCompleted  uint8 = 2
	BaiLianTwoUncomplete uint8 = 3
	BaiLianTwoActivate   uint8 = 4
	BaiLianTwoNonActive  uint8 = 5
	BaiLianTwoSuccess    uint8 = 6
	BaiLianTwoFuncUnopen uint8 = 7
	BaiLianTwoWin        uint8 = 8
	BaiLianTwoLose       uint8 = 9
	BaiLianTwoTimeCD     uint8 = 10
	BaiLianTwoFailed     uint8 = 11
	BaiLianTwoFighting   uint8 = 12
	BaiLianTwoLock       uint8 = 13
	BaiLianTwoPass       uint8 = 14
)

// BuildBaiLianInfoPacket 构造百炼乾坤面板查询封包。
func BuildBaiLianInfoPacket(two bool) *Packet {
	if two {
		return NewPacket(ActionIDBaiLianTwoInfo, nil)
	}
	return NewPacket(ActionIDBaiLianOneInfo, nil)
}

// BuildBaiLianChallengePacket 构造百炼乾坤单次挑战封包。
func BuildBaiLianChallengePacket(two bool) *Packet {
	if two {
		return NewPacket(ActionIDBaiLianTwoFight, nil)
	}
	return NewPacket(ActionIDBaiLianOneFight, nil)
}

// BuildBaiLianOneKeyPacket 构造百炼乾坤一键挑战/扫荡封包。
func BuildBaiLianOneKeyPacket(two bool) *Packet {
	if two {
		return NewPacket(ActionIDBaiLianTwoKey, nil)
	}
	return NewPacket(ActionIDBaiLianOneKey, nil)
}

// BaiLianInfo 表示百炼乾坤面板的可读字段。
//
// 对齐官方 BaiLianQianKunData.parseBaiLianQianKunInfo:
// [level, first_award_flag, status, one_key_status, completed_player_count, decrement_percent, history_max_level]。
type BaiLianInfo struct {
	// Result 320 首字节状态 (SUCCESS=6 / FUNCTION_UNOPEN=7)；272 无独立结果码。
	Result uint8
	// Level 当前待挑战关卡 (1..100)。
	Level int32
	// FirstAwardFlag 首通奖励领取标记 (HAS_GET=0 / UNGET=1)。
	FirstAwardFlag uint8
	// Status 通关状态 (COMPLETED=2 / UNCOMPLETED=3)。
	Status uint8
	// OneKeyStatus 一键扫荡状态 (ACTIVATE=4 / NONACTIVATED=5)。
	OneKeyStatus uint8
	// CompletedPlayerCount 本服全通人数。
	CompletedPlayerCount int32
	// DecrementPercent 怪物属性衰减万分比 (/10 为百分比)。
	DecrementPercent int16
	// HistoryMaxLevel 历史最高通关层数 (0..100)。
	HistoryMaxLevel int16
	// Fields 兼容保留：按协议顺序保存后 6 个字段。
	Fields []int32
	// Aux1 兼容保留：DecrementPercent 原始值。
	Aux1 int32
}

// IsUnopen 判断该阶百炼乾坤是否未开放。
func (b *BaiLianInfo) IsUnopen(two bool) bool {
	if b == nil {
		return true
	}
	if two {
		if b.Result == BaiLianTwoFuncUnopen {
			return true
		}
		if b.Level <= 0 && b.Status == 0 && b.OneKeyStatus == 0 {
			return true
		}
	}
	return b.Level <= 0 && b.Status == 0 && b.OneKeyStatus == 0
}

// IsCompleted 判断本周 100 层是否已全部通关。
func (b *BaiLianInfo) IsCompleted(two bool) bool {
	if b == nil {
		return false
	}
	if two {
		return b.Status == BaiLianTwoCompleted
	}
	return b.Status == BaiLianOneCompleted
}

// CanOneKey 判断当前是否已激活一键扫荡。
func (b *BaiLianInfo) CanOneKey(two bool) bool {
	if b == nil {
		return false
	}
	if two {
		return b.OneKeyStatus == BaiLianTwoActivate
	}
	return b.OneKeyStatus == BaiLianOneActivate
}

// IsBaiLianOneKeyOK 判断一键扫荡结果码是否表示成功提交。
func IsBaiLianOneKeyOK(two bool, code uint8) bool {
	if two {
		return code == BaiLianTwoSuccess || code == BaiLianTwoWin || code == BaiLianTwoPass || code == BaiLianTwoFighting
	}
	return code == BaiLianOneSuccess || code == BaiLianOneWin || code == BaiLianOnePass || code == BaiLianOneFighting
}

// IsBaiLianChallengeWin 判断单次逐层挑战结果码是否表示胜利通关。
func IsBaiLianChallengeWin(two bool, code uint8) bool {
	if two {
		return code == BaiLianTwoWin || code == BaiLianTwoSuccess || code == BaiLianTwoPass
	}
	return code == BaiLianOneWin || code == BaiLianOneSuccess || code == BaiLianOnePass
}

// IsBaiLianChallengeLose 判断单次逐层挑战结果码是否表示战败。
func IsBaiLianChallengeLose(two bool, code uint8) bool {
	if two {
		return code == BaiLianTwoLose
	}
	return code == BaiLianOneLose
}

// IsBaiLianChallengeCD 判断单次逐层挑战结果码是否处于冷却中。
func IsBaiLianChallengeCD(two bool, code uint8) bool {
	if two {
		return code == BaiLianTwoTimeCD
	}
	return code == BaiLianOneTimeCD
}

// BaiLianResultText 返回百炼乾坤结果码的可读说明。
func BaiLianResultText(two bool, code uint8) string {
	if two {
		switch code {
		case BaiLianTwoSuccess:
			return "成功"
		case BaiLianTwoFuncUnopen:
			return "功能未开放"
		case BaiLianTwoWin:
			return "挑战胜利"
		case BaiLianTwoLose:
			return "挑战战败"
		case BaiLianTwoTimeCD:
			return "冷却中"
		case BaiLianTwoFailed:
			return "不可挑战/失败"
		case BaiLianTwoFighting:
			return "战斗进行中"
		case BaiLianTwoLock:
			return "未解锁"
		case BaiLianTwoPass:
			return "已通关"
		default:
			return fmt.Sprintf("未知状态(%d)", code)
		}
	}
	switch code {
	case BaiLianOneSuccess:
		return "成功"
	case BaiLianOneWin:
		return "挑战胜利"
	case BaiLianOneLose:
		return "挑战战败"
	case BaiLianOneTimeCD:
		return "冷却中"
	case BaiLianOneFailed:
		return "不可挑战/失败"
	case BaiLianOneFighting:
		return "战斗进行中"
	case BaiLianOneLock:
		return "未解锁"
	case BaiLianOnePass:
		return "已通关"
	default:
		return fmt.Sprintf("未知状态(%d)", code)
	}
}

// ParseBaiLianInfo 解析百炼乾坤面板。two=true 时按 320 布局（首字节为状态）。
func ParseBaiLianInfo(payload []byte, two bool) (*BaiLianInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &BaiLianInfo{}
	if two {
		res, err := r.ReadUint8()
		if err != nil {
			return nil, fmt.Errorf("百炼乾坤二状态读取失败: %w", err)
		}
		info.Result = res
		if res == BaiLianTwoFuncUnopen && r.Remaining() == 0 {
			return info, nil
		}
		level, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("百炼乾坤二关卡读取失败: %w", err)
		}
		info.Level = int32(level)
	} else {
		level, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("百炼乾坤一关卡读取失败: %w", err)
		}
		info.Level = int32(level)
	}
	firstAward, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("百炼乾坤状态字段[0]读取失败: %w", err)
	}
	status, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("百炼乾坤状态字段[1]读取失败: %w", err)
	}
	oneKeyStatus, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("百炼乾坤状态字段[2]读取失败: %w", err)
	}
	info.FirstAwardFlag = firstAward
	info.Status = status
	info.OneKeyStatus = oneKeyStatus
	info.Fields = append(info.Fields, int32(firstAward), int32(status), int32(oneKeyStatus))

	completedCount, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("百炼乾坤积分读取失败: %w", err)
	}
	info.CompletedPlayerCount = completedCount
	info.Fields = append(info.Fields, completedCount)

	decPct, err := r.ReadInt16()
	if err != nil {
		return nil, fmt.Errorf("百炼乾坤字段读取失败: %w", err)
	}
	histMax, err := r.ReadInt16()
	if err != nil {
		return nil, fmt.Errorf("百炼乾坤次数读取失败: %w", err)
	}
	info.DecrementPercent = decPct
	info.HistoryMaxLevel = histMax
	info.Fields = append(info.Fields, int32(decPct), int32(histMax))
	info.Aux1 = int32(decPct)
	return info, nil
}
