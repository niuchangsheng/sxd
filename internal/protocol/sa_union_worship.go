// Package protocol 提供圣盟膜拜/圣盟祭祀灵兽 (Mod_SaUnionWorship_Base, Module 419) 协议编解码。
//
// 客户端 SaUnionWorshipView 全部动作均走圣域跨服会话 (SOCKETSAINTAREA = 2, Mod 293):
//
//	419/1 open_panel req=[]            -> [Int×11]
//	419/2 worship    req=[UByte type]  -> [UByte result, Array<[Int item_id, Int count]>]
//	  type=0(COIN) 为铜钱档；type=1(INGOT) 为元宝档，自动化永久禁止。
package protocol

import "fmt"

// ModuleSaUnionWorship 圣盟膜拜模块编号 (Mod_SaUnionWorship_Base)。
const ModuleSaUnionWorship uint16 = 419

// 圣盟膜拜动作 ID (Module 419)。
const (
	// ActionIDSaUnionWorshipPanel 打开面板 (419/1 open_panel)
	ActionIDSaUnionWorshipPanel uint32 = 0x01A30001
	// ActionIDSaUnionWorship 执行祭祀/膜拜 (419/2 worship)
	ActionIDSaUnionWorship uint32 = 0x01A30002
	// ActionIDSaUnionWorshipVotePanel 圣盟祭祀奖励投票面板 (419/4 vote_panel)
	ActionIDSaUnionWorshipVotePanel uint32 = 0x01A30004
)

// 圣盟膜拜消耗类型。
const (
	// SaUnionWorshipUseCoin 铜钱祭祀（自动化唯一允许档位）
	SaUnionWorshipUseCoin uint8 = 0
	// SaUnionWorshipUseIngot 元宝祭祀（永久禁用）
	SaUnionWorshipUseIngot uint8 = 1
)

// 圣盟膜拜结果码 (Mod_SaUnionWorship_Base.consts)。
const (
	SaUnionWorshipResultSuccess   uint8 = 2
	SaUnionWorshipResultNoCoin    uint8 = 3
	SaUnionWorshipResultNoIngot   uint8 = 4
	SaUnionWorshipResultNoTime    uint8 = 5
	SaUnionWorshipResultPackFull  uint8 = 6
	SaUnionWorshipResultJoinToday uint8 = 7
	SaUnionWorshipResultFailed    uint8 = 8
	SaUnionWorshipResultIsVoted   uint8 = 9
)

// SaUnionWorshipPanel 对应 419/1 open_panel 返回的 11 个整型字段（对齐 SaUnionWorshipData.open_panel）。
type SaUnionWorshipPanel struct {
	LeftCoinTimes   int32 // 今日剩余铜钱祭祀次数
	LeftIngotTimes  int32 // 今日剩余元宝祭祀次数（只读参考，禁止消费）
	TotalTimes      int32 // 本周圣盟累计祭祀次数
	CoinCost        int32 // 单次铜钱祭祀消耗铜钱
	IngotCost       int32 // 单次元宝祭祀消耗元宝
	CoinAddTimes    int32 // 铜钱祭祀增加的圣盟祭祀次数
	IngotAddTimes   int32 // 元宝祭祀增加的圣盟祭祀次数
	CoinExp         int32 // 铜钱祭祀获得圣盟经验
	IngotExp        int32 // 元宝祭祀获得圣盟经验
	CoinContribute  int32 // 铜钱祭祀获得贡献
	IngotContribute int32 // 元宝祭祀获得贡献
}

// IsUnavailable 返回面板是否为全零无效状态（未加入圣盟或活动未开放）。
func (p *SaUnionWorshipPanel) IsUnavailable() bool {
	if p == nil {
		return true
	}
	return p.LeftCoinTimes <= 0 && p.LeftIngotTimes <= 0 && p.TotalTimes <= 0 && p.CoinCost <= 0
}

// SaUnionWorshipAward 描述 419/2 worship 成功时返回的单条奖励。
type SaUnionWorshipAward struct {
	ItemID int32
	Count  int32
}

// SaUnionWorshipResponse 描述 419/2 worship 完整回包。
type SaUnionWorshipResponse struct {
	Result uint8
	Awards []SaUnionWorshipAward
}

// ParseSaUnionWorshipPanel 解析 419/1 open_panel 响应中的 11 个 Int32 字段。
func ParseSaUnionWorshipPanel(payload []byte) ([]int32, error) {
	p := DecompressPayloadIfNeeded(payload)
	if len(p) < 4 || len(p)%4 != 0 {
		return nil, fmt.Errorf("圣盟膜拜面板长度异常: %d", len(p))
	}
	r := NewReader(p)
	out := make([]int32, 0, len(p)/4)
	for i := 0; i < len(p)/4; i++ {
		v, err := r.ReadInt32()
		if err != nil {
			return out, fmt.Errorf("圣盟膜拜面板第 %d 个字段: %v", i, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// ParseSaUnionWorshipPanelInfo 将 419/1 open_panel 响应解析为具名结构体。
func ParseSaUnionWorshipPanelInfo(payload []byte) (*SaUnionWorshipPanel, error) {
	vals, err := ParseSaUnionWorshipPanel(payload)
	if err != nil {
		return nil, err
	}
	if len(vals) < 3 {
		return nil, fmt.Errorf("%w: sa union worship panel fields=%d < 3", ErrInvalidPayload, len(vals))
	}
	get := func(i int) int32 {
		if i < len(vals) {
			return vals[i]
		}
		return 0
	}
	return &SaUnionWorshipPanel{
		LeftCoinTimes:   get(0),
		LeftIngotTimes:  get(1),
		TotalTimes:      get(2),
		CoinCost:        get(3),
		IngotCost:       get(4),
		CoinAddTimes:    get(5),
		IngotAddTimes:   get(6),
		CoinExp:         get(7),
		IngotExp:        get(8),
		CoinContribute:  get(9),
		IngotContribute: get(10),
	}, nil
}

// BuildSaUnionWorshipPanelPacket 构造 419/1 open_panel 查询封包（空参数，PrevAct 由会话层自动补齐）。
func BuildSaUnionWorshipPanelPacket() *Packet {
	return NewPacket(ActionIDSaUnionWorshipPanel, nil)
}

// BuildSaUnionWorshipPanelPacketWithPrev 构造携带 PrevAct 的面板查询封包（兼容旧调用点）。
func BuildSaUnionWorshipPanelPacketWithPrev(prevAct uint32) *Packet {
	w := NewWriter()
	if prevAct == 0 {
		prevAct = ActionIDTownEnter
	}
	w.WriteUint32(prevAct)
	return NewPacketWithAutoPrevActTail(ActionIDSaUnionWorshipPanel, w.Bytes())
}

// BuildSaUnionWorshipPacket 构造 419/2 worship 封包：[UByte type]。
func BuildSaUnionWorshipPacket(useType uint8) *Packet {
	return NewPacket(ActionIDSaUnionWorship, []byte{useType})
}

// ParseSaUnionWorshipResult 解析膜拜结果码。
func ParseSaUnionWorshipResult(payload []byte) (uint8, error) {
	if len(payload) == 0 {
		return 0, fmt.Errorf("圣盟膜拜结果码为空")
	}
	return payload[0], nil
}

// ParseSaUnionWorshipResponse 解析 419/2 worship 完整响应 ([UByte result, Array<[Int, Int]>])。
func ParseSaUnionWorshipResponse(payload []byte) (*SaUnionWorshipResponse, error) {
	p := DecompressPayloadIfNeeded(payload)
	if len(p) == 0 {
		return nil, fmt.Errorf("%w: sa union worship response is empty", ErrInvalidPayload)
	}
	r := NewReader(p)
	resCode, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: sa union worship result: %v", ErrInvalidPayload, err)
	}
	out := &SaUnionWorshipResponse{Result: resCode}
	if resCode != SaUnionWorshipResultSuccess || r.Remaining() < 2 {
		return out, nil
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	out.Awards = make([]SaUnionWorshipAward, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		itemID, e1 := r.ReadInt32()
		num, e2 := r.ReadInt32()
		if e1 != nil || e2 != nil {
			break
		}
		out.Awards = append(out.Awards, SaUnionWorshipAward{ItemID: itemID, Count: num})
	}
	return out, nil
}

// SaUnionWorshipResultText 返回结果码文本。
func SaUnionWorshipResultText(code uint8) string {
	switch code {
	case SaUnionWorshipResultSuccess:
		return "成功"
	case SaUnionWorshipResultNoCoin:
		return "铜钱不足"
	case SaUnionWorshipResultNoIngot:
		return "元宝不足"
	case SaUnionWorshipResultNoTime:
		return "次数不足"
	case SaUnionWorshipResultPackFull:
		return "背包已满"
	case SaUnionWorshipResultJoinToday:
		return "第一天加入不能祭祀"
	case SaUnionWorshipResultFailed:
		return "失败"
	case SaUnionWorshipResultIsVoted:
		return "已投票"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}
