// Package protocol 提供仙幽猎境 (Mod_MysticCapture_Base, Module 762) 协议编解码。
//
// @author Ateng
// @since 2026-11-07
package protocol

import (
	"fmt"
)

// 仙幽猎境动作编号 (Mod_MysticCapture_Base)。
const (
	// ActionIDMysticHuntClickEnter 点击进入猎境预览 (Action 0 -> 0x02FA0000)
	ActionIDMysticHuntClickEnter uint32 = 0x02FA0000
	// ActionIDMysticHuntEnter 进入猎境 / 刷新当前猎境面板 (Action 1 -> 0x02FA0001)
	ActionIDMysticHuntEnter uint32 = 0x02FA0001
	// ActionIDMysticHuntCaptureSoul 使用葫芦捕捉魂灵 (Action 2 -> 0x02FA0002)
	ActionIDMysticHuntCaptureSoul uint32 = 0x02FA0002
	// ActionIDMysticHuntExit 退出猎境 (Action 3 -> 0x02FA0003)
	ActionIDMysticHuntExit uint32 = 0x02FA0003
	// ActionIDMysticHuntEntranceOpen 猎境入口开放状态 (Action 5 -> 0x02FA0005)
	ActionIDMysticHuntEntranceOpen uint32 = 0x02FA0005
)

// 仙幽猎境结果码 (Mod_MysticCapture_Base)。
const (
	// MysticHuntResultSuccess 成功
	MysticHuntResultSuccess uint8 = 0
	// MysticHuntResultMaxSouls 魂灵数量已达上限
	MysticHuntResultMaxSouls uint8 = 1
	// MysticHuntResultNoTimes 次数不足
	MysticHuntResultNoTimes uint8 = 2
	// MysticHuntResultFailed 失败
	MysticHuntResultFailed uint8 = 3
	// MysticHuntResultNotEnoughItem 道具不足
	MysticHuntResultNotEnoughItem uint8 = 4
	// MysticHuntResultWrongItemID 道具编号错误
	MysticHuntResultWrongItemID uint8 = 5
	// MysticHuntResultWrongHuntSoulID 魂编号错误
	MysticHuntResultWrongHuntSoulID uint8 = 6
	// MysticHuntResultAlreadyExit 已退出/不在猎境中
	MysticHuntResultAlreadyExit uint8 = 7
)

// 仙幽猎境单次投掷葫芦结果状态 (MysticCaptureTypeData.objResultState)。
const (
	MysticCaptureStateFullCapture   int32 = 1 // 特殊效果直接填满捕获度并捕获成功
	MysticCaptureStateCritCapture   int32 = 2 // 暴击翻倍并捕获成功
	MysticCaptureStateNormalCapture int32 = 3 // 正常提升并捕获成功
	MysticCaptureStateCritPending   int32 = 4 // 暴击翻倍但捕获度未满
	MysticCaptureStateNormalPending int32 = 5 // 正常提升但捕获度未满
)

// MysticHuntResultText 返回 Mod_MysticCapture_Base 结果码的可读中文说明。
func MysticHuntResultText(code uint8) string {
	switch code {
	case MysticHuntResultSuccess:
		return "成功"
	case MysticHuntResultMaxSouls:
		return "魂灵数量已达上限"
	case MysticHuntResultNoTimes:
		return "今日进入次数已用尽"
	case MysticHuntResultFailed:
		return "操作失败"
	case MysticHuntResultNotEnoughItem:
		return "葫芦数量不足"
	case MysticHuntResultWrongItemID:
		return "葫芦道具编号错误"
	case MysticHuntResultWrongHuntSoulID:
		return "魂灵实例编号错误"
	case MysticHuntResultAlreadyExit:
		return "已退出猎境"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// MysticHuntClickEnterInfo 点击入口面板信息 (762/0 click_enter_hunt, 13 个 Int32)。
type MysticHuntClickEnterInfo struct {
	AllSoulsNum           int32
	HaveEnterTimes        int32
	TodayEnterTimes       int32
	IsEnterNoviceHunt     int32
	IsInHunt              int32
	PlayerLevel           int32
	PlayerScore           int32
	ChujiCalabashNum      int32
	MysticItemNum         int32
	PearlPrivilegeDay     int32
	ZhaoLingValue         int32
	XiYouSoulPro          int32
	NextLevelXiYouSoulPro int32
}

// MysticHuntSoul 猎境场景内的单只野生魂灵 (762/1 souls_info 元素)。
type MysticHuntSoul struct {
	HuntSoulID int32 // 场景内实例 ID
	SoulTypeID int32 // 魂灵种类 ID (对应 MysticSouls)
	Fitness    int32 // 当前已累积捕获度
	IsNew      int32 // 1=玩家尚未拥有该魂灵，0=已拥有
	IsXiYou    int32 // 1=稀有魂灵 (目标捕获度 60)，0=普通魂灵
}

// MysticHuntCalabash 猎境返回的葫芦库存项 (762/1 calabashes 元素)。
type MysticHuntCalabash struct {
	ItemID  int32
	ItemNum int32
}

// MysticHuntEnterPanel 进入/刷新猎境完整回包 (762/1 enter_hunt)。
type MysticHuntEnterPanel struct {
	Result                uint8
	Souls                 []MysticHuntSoul
	Calabashes            []MysticHuntCalabash
	PlayerLevel           int32
	PlayerScore           int32
	IsSkip                int32
	IsEnterNoviceHunt     int32
	ZhaoLingValue         int32
	XiYouSoulPro          int32
	NextLevelXiYouSoulPro int32
}

// MysticHuntCaptureResult 单次投掷葫芦回包 (762/2 capture_soul)。
type MysticHuntCaptureResult struct {
	Result     uint8
	StateID    int32 // 1~3=已捕获成功，4~5=未满
	AddFitness int32 // 本次实际增加捕获度（含暴击/填满效果）
	HuntSoulID int32
	SoulTypeID int32
	MySoulID   int32 // >0 表示本次已成功捕获到新魂灵实例
	IsNew      int32
}

// Captured 返回本次投掷是否已成功捕获目标魂灵。
func (r *MysticHuntCaptureResult) Captured() bool {
	if r == nil || r.Result != MysticHuntResultSuccess {
		return false
	}
	return r.MySoulID > 0 || (r.StateID >= MysticCaptureStateFullCapture && r.StateID <= MysticCaptureStateNormalCapture)
}

// BuildMysticHuntEntrancePacket 构造查询猎境入口开放状态封包 (762/5)。
func BuildMysticHuntEntrancePacket() *Packet {
	return NewPacket(ActionIDMysticHuntEntranceOpen, nil)
}

// BuildMysticHuntClickEnterPacket 构造点击入口查询状态封包 (762/0)。
func BuildMysticHuntClickEnterPacket() *Packet {
	return NewPacket(ActionIDMysticHuntClickEnter, nil)
}

// BuildMysticHuntEnterPacket 构造进入/刷新猎境封包 (762/1，空载荷不带 PrevAct)。
func BuildMysticHuntEnterPacket() *Packet {
	return NewPacket(ActionIDMysticHuntEnter, nil)
}

// BuildMysticHuntCaptureSoulPacket 构造使用葫芦捕获魂灵封包 (762/2)。
//
// 线格式：[Int32 hunt_soul_id, Int32 item_id]。
func BuildMysticHuntCaptureSoulPacket(huntSoulID, itemID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(huntSoulID)
	w.WriteInt32(itemID)
	return NewPacket(ActionIDMysticHuntCaptureSoul, w.Bytes())
}

// BuildMysticHuntExitPacket 构造退出猎境封包 (762/3)。
func BuildMysticHuntExitPacket() *Packet {
	return NewPacket(ActionIDMysticHuntExit, nil)
}

// ParseMysticHuntEntranceResult 解析入口开放状态 (Int, 1=开放)。
func ParseMysticHuntEntranceResult(payload []byte) (int32, error) {
	r := NewReader(payload)
	open, err := r.ReadInt32()
	if err != nil {
		return 0, fmt.Errorf("%w: failed to read mystic hunt entrance: %v", ErrInvalidPayload, err)
	}
	return open, nil
}

// BuildMysticHuntEntranceResultPacket 构造入口状态回包 (测试与 Mock 使用)。
func BuildMysticHuntEntranceResultPacket(open int32) *Packet {
	w := NewWriter()
	w.WriteInt32(open)
	return NewPacket(ActionIDMysticHuntEntranceOpen, w.Bytes())
}

// ParseMysticHuntClickEnter 解析点击入口信息回包 (762/0)。
func ParseMysticHuntClickEnter(payload []byte) (*MysticHuntClickEnterInfo, error) {
	r := NewReader(payload)
	out := &MysticHuntClickEnterInfo{}
	fields := []*int32{
		&out.AllSoulsNum,
		&out.HaveEnterTimes,
		&out.TodayEnterTimes,
		&out.IsEnterNoviceHunt,
		&out.IsInHunt,
		&out.PlayerLevel,
		&out.PlayerScore,
		&out.ChujiCalabashNum,
		&out.MysticItemNum,
		&out.PearlPrivilegeDay,
		&out.ZhaoLingValue,
		&out.XiYouSoulPro,
		&out.NextLevelXiYouSoulPro,
	}
	for i, ptr := range fields {
		v, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: mystic hunt click_enter field[%d]: %v", ErrInvalidPayload, i, err)
		}
		*ptr = v
	}
	return out, nil
}

// ParseMysticHuntEnterResult 解析进入猎境结果码 (兼容旧版仅需结果码的调用方)。
func ParseMysticHuntEnterResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	result, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: failed to read mystic hunt enter result: %v", ErrInvalidPayload, err)
	}
	return result, nil
}

// ParseMysticHuntEnterPanel 解析进入/刷新猎境完整回包 (762/1)。
//
// 当结果码非 SUCCESS 或载荷仅含 1 字节结果码（如最小 Mock）时，优雅返回仅含 Result 的结构。
func ParseMysticHuntEnterPanel(payload []byte) (*MysticHuntEnterPanel, error) {
	r := NewReader(payload)
	res, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: mystic hunt enter result: %v", ErrInvalidPayload, err)
	}
	out := &MysticHuntEnterPanel{Result: res}
	if res != MysticHuntResultSuccess || r.Remaining() == 0 {
		return out, nil
	}

	soulCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: mystic hunt souls count: %v", ErrInvalidPayload, err)
	}
	if soulCount > 0 {
		out.Souls = make([]MysticHuntSoul, 0, soulCount)
		for i := 0; i < int(soulCount); i++ {
			var s MysticHuntSoul
			if s.HuntSoulID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt soul[%d].hunt_soul_id: %v", ErrInvalidPayload, i, err)
			}
			if s.SoulTypeID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt soul[%d].soul_type_id: %v", ErrInvalidPayload, i, err)
			}
			if s.Fitness, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt soul[%d].fitness: %v", ErrInvalidPayload, i, err)
			}
			if s.IsNew, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt soul[%d].is_new: %v", ErrInvalidPayload, i, err)
			}
			if s.IsXiYou, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt soul[%d].is_xiyou: %v", ErrInvalidPayload, i, err)
			}
			out.Souls = append(out.Souls, s)
		}
	}

	gourdCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: mystic hunt calabashes count: %v", ErrInvalidPayload, err)
	}
	if gourdCount > 0 {
		out.Calabashes = make([]MysticHuntCalabash, 0, gourdCount)
		for i := 0; i < int(gourdCount); i++ {
			var g MysticHuntCalabash
			if g.ItemID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt gourd[%d].item_id: %v", ErrInvalidPayload, i, err)
			}
			if g.ItemNum, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: mystic hunt gourd[%d].item_num: %v", ErrInvalidPayload, i, err)
			}
			out.Calabashes = append(out.Calabashes, g)
		}
	}

	tail := []*int32{
		&out.PlayerLevel,
		&out.PlayerScore,
		&out.IsSkip,
		&out.IsEnterNoviceHunt,
		&out.ZhaoLingValue,
		&out.XiYouSoulPro,
		&out.NextLevelXiYouSoulPro,
	}
	for i, ptr := range tail {
		v, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: mystic hunt enter tail[%d]: %v", ErrInvalidPayload, i, err)
		}
		*ptr = v
	}
	return out, nil
}

// ParseMysticHuntCaptureSoul 解析使用葫芦捕获魂灵回包 (762/2)。
func ParseMysticHuntCaptureSoul(payload []byte) (*MysticHuntCaptureResult, error) {
	r := NewReader(payload)
	res, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: mystic hunt capture result: %v", ErrInvalidPayload, err)
	}
	out := &MysticHuntCaptureResult{Result: res}
	if res != MysticHuntResultSuccess || r.Remaining() == 0 {
		return out, nil
	}
	if out.StateID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: mystic hunt capture state_id: %v", ErrInvalidPayload, err)
	}
	if out.AddFitness, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: mystic hunt capture add_fitness: %v", ErrInvalidPayload, err)
	}
	if out.HuntSoulID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: mystic hunt capture hunt_soul_id: %v", ErrInvalidPayload, err)
	}
	if out.SoulTypeID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: mystic hunt capture soul_type_id: %v", ErrInvalidPayload, err)
	}
	if out.MySoulID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: mystic hunt capture my_soul_id: %v", ErrInvalidPayload, err)
	}
	// 其余 8 个 Int32 (type_id..personal_special) + skills [[Int32, Int32]] + 3 个 Int32 (score, max_score, is_new)
	if r.Remaining() > 0 {
		for i := 0; i < 8; i++ {
			if _, err = r.ReadInt32(); err != nil {
				return out, nil
			}
		}
		skCount, err := r.ReadUint16()
		if err != nil {
			return out, nil
		}
		for i := 0; i < int(skCount); i++ {
			if _, err = r.ReadInt32(); err != nil {
				return out, nil
			}
			if _, err = r.ReadInt32(); err != nil {
				return out, nil
			}
		}
		if _, err = r.ReadInt32(); err != nil {
			return out, nil
		}
		if _, err = r.ReadInt32(); err != nil {
			return out, nil
		}
		if isNew, err := r.ReadInt32(); err == nil {
			out.IsNew = isNew
		}
	}
	return out, nil
}

// BuildMysticHuntEnterResultPacket 构造进入猎境回包 (测试与 Mock 使用)。
func BuildMysticHuntEnterResultPacket(result uint8) *Packet {
	return NewPacket(ActionIDMysticHuntEnter, []byte{result})
}

// BuildMysticHuntEnterPanelPacket 构造完整进入猎境回包 (测试与 Mock 使用)。
func BuildMysticHuntEnterPanelPacket(p *MysticHuntEnterPanel) *Packet {
	w := NewWriter()
	w.WriteUint8(p.Result)
	if p.Result != MysticHuntResultSuccess {
		return NewPacket(ActionIDMysticHuntEnter, w.Bytes())
	}
	w.WriteUint16(uint16(len(p.Souls)))
	for _, s := range p.Souls {
		w.WriteInt32(s.HuntSoulID)
		w.WriteInt32(s.SoulTypeID)
		w.WriteInt32(s.Fitness)
		w.WriteInt32(s.IsNew)
		w.WriteInt32(s.IsXiYou)
	}
	w.WriteUint16(uint16(len(p.Calabashes)))
	for _, g := range p.Calabashes {
		w.WriteInt32(g.ItemID)
		w.WriteInt32(g.ItemNum)
	}
	w.WriteInt32(p.PlayerLevel)
	w.WriteInt32(p.PlayerScore)
	w.WriteInt32(p.IsSkip)
	w.WriteInt32(p.IsEnterNoviceHunt)
	w.WriteInt32(p.ZhaoLingValue)
	w.WriteInt32(p.XiYouSoulPro)
	w.WriteInt32(p.NextLevelXiYouSoulPro)
	return NewPacket(ActionIDMysticHuntEnter, w.Bytes())
}

// BuildMysticHuntCaptureResultPacket 构造捕获魂灵回包 (测试与 Mock 使用)。
func BuildMysticHuntCaptureResultPacket(r *MysticHuntCaptureResult) *Packet {
	w := NewWriter()
	w.WriteUint8(r.Result)
	if r.Result != MysticHuntResultSuccess {
		return NewPacket(ActionIDMysticHuntCaptureSoul, w.Bytes())
	}
	w.WriteInt32(r.StateID)
	w.WriteInt32(r.AddFitness)
	w.WriteInt32(r.HuntSoulID)
	w.WriteInt32(r.SoulTypeID)
	w.WriteInt32(r.MySoulID)
	for i := 0; i < 8; i++ {
		w.WriteInt32(0)
	}
	w.WriteUint16(0) // skills
	w.WriteInt32(0)  // score
	w.WriteInt32(0)  // max_score
	w.WriteInt32(r.IsNew)
	return NewPacket(ActionIDMysticHuntCaptureSoul, w.Bytes())
}
