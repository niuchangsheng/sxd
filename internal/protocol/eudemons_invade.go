// Package protocol 提供山海幻兽入侵 (Mod_EudemonsInvade_Base, Module 696) 协议编解码。
//
// 依据官方 Main.swf com.protocols.Mod_EudemonsInvade_Base：
//   - 696/0 panel_info  req=[]  resp=[UByte result, [[Int round_id, Int is_get_award, Int is_complete]], Int now_stage_id, Int extra]
//   - 共 3 章 (少清门 / 玉清门 / 上清门) × 5 关 × 4 轮 = 60 轮永久通关进度。
package protocol

import "fmt"

// Mod_EudemonsInvade_Base 结果码常量。
const (
	EudemonsInvadeSuccess     uint8 = 0  // SUCCESS
	EudemonsInvadeFailed      uint8 = 1  // FAILED
	EudemonsInvadeFuncNoOpen  uint8 = 2  // FUNCTION_NO_OPEN
	EudemonsInvadeCompleteAll uint8 = 14 // COMPLETE_ALL
	EudemonsInvadeTotalRounds       = 60 // 官方总轮数 (3 章 × 20 轮)
)

// EudemonsInvadeRound 单个入侵轮次的通关与领奖状态。
type EudemonsInvadeRound struct {
	RoundID    int32
	IsGetAward int32
	IsComplete int32
}

// EudemonsInvadePanel 山海幻兽入侵主面板回包 (696/0 panel_info)。
type EudemonsInvadePanel struct {
	Result     uint8
	Rounds     []EudemonsInvadeRound
	NowStageID int32
}

// CompletedCount 返回已通关轮数与已领奖轮数。
func (p *EudemonsInvadePanel) CompletedCount() (completed, awarded int) {
	if p == nil {
		return 0, 0
	}
	for _, rd := range p.Rounds {
		if rd.IsComplete > 0 {
			completed++
		}
		if rd.IsGetAward > 0 {
			awarded++
		}
	}
	return completed, awarded
}

// AllCompleted 返回是否已全部 60 轮通关且领奖完毕。
func (p *EudemonsInvadePanel) AllCompleted() bool {
	if p == nil {
		return false
	}
	if p.Result == EudemonsInvadeCompleteAll {
		return true
	}
	if len(p.Rounds) < EudemonsInvadeTotalRounds {
		return false
	}
	completed, awarded := p.CompletedCount()
	return completed >= len(p.Rounds) && awarded >= len(p.Rounds)
}

// BuildEudemonsInvadePanelPacket 构造查询山海幻兽入侵主面板请求 (696/0，空载荷)。
func BuildEudemonsInvadePanelPacket() *Packet {
	return NewPacket(ActionIDHuanshouInvadeInfo, nil)
}

// ParseEudemonsInvadePanel 解析山海幻兽入侵主面板回包 (696/0)。
func ParseEudemonsInvadePanel(payload []byte) (*EudemonsInvadePanel, error) {
	r := NewReader(payload)
	res, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: eudemons_invade panel result: %v", ErrInvalidPayload, err)
	}
	out := &EudemonsInvadePanel{Result: res}
	if res != EudemonsInvadeSuccess || r.Remaining() == 0 {
		return out, nil
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: eudemons_invade rounds count: %v", ErrInvalidPayload, err)
	}
	if cnt > 0 {
		out.Rounds = make([]EudemonsInvadeRound, 0, cnt)
		for i := 0; i < int(cnt); i++ {
			id, e1 := r.ReadInt32()
			aw, e2 := r.ReadInt32()
			cp, e3 := r.ReadInt32()
			if e1 != nil || e2 != nil || e3 != nil {
				return nil, fmt.Errorf("%w: eudemons_invade round[%d] truncated", ErrInvalidPayload, i)
			}
			out.Rounds = append(out.Rounds, EudemonsInvadeRound{
				RoundID:    id,
				IsGetAward: aw,
				IsComplete: cp,
			})
		}
	}
	if r.Remaining() >= 4 {
		out.NowStageID, _ = r.ReadInt32()
	}
	return out, nil
}

// BuildEudemonsInvadePanelResultPacket 构造 696/0 回包（测试与 Mock 使用）。
func BuildEudemonsInvadePanelResultPacket(p *EudemonsInvadePanel) *Packet {
	w := NewWriter()
	w.WriteUint8(p.Result)
	if p.Result != EudemonsInvadeSuccess {
		return NewPacket(ActionIDHuanshouInvadeInfo, w.Bytes())
	}
	w.WriteUint16(uint16(len(p.Rounds)))
	for _, rd := range p.Rounds {
		w.WriteInt32(rd.RoundID)
		w.WriteInt32(rd.IsGetAward)
		w.WriteInt32(rd.IsComplete)
	}
	w.WriteInt32(p.NowStageID)
	w.WriteInt32(1)
	return NewPacket(ActionIDHuanshouInvadeInfo, w.Bytes())
}
