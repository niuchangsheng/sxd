// Package protocol 提供纪元锁妖塔 (Mod_EraRepressDemonTower_Base, Module 886 / 0x0376) 协议编解码。
//
// 协议定义对齐 docs/protocol/actions.json::Mod_EraRepressDemonTower_Base 与 2026-12-15 实机验证：
//
//	886/0 (0x03760000) panel_info            req=[]     -> [UByte result, Int*8, [[Int,Int,Int]], [[Int,Int]], Int*8]
//	886/1 (0x03760001) challenge             req=[Int]  -> [UByte result, [war_report...], [[Int,Int]]]
//	886/5 (0x03760005) get_rank              req=[]     -> [UByte result, Int*7, [rank...], [award...], Int]
//	886/6 (0x03760006) get_monster_team_info req=[Int]  -> [UByte result, Int team_id, [monster...]]
//	886/8 (0x03760008) get_base_info         req=[]     -> [Byte isSeasonTime]
//
// 本文件不构造 buy_ticket (886/2) 元宝购买请求，严格遵守零元宝红线。
package protocol

import (
	"encoding/binary"
	"fmt"
)

// ModuleEraDemonTower 纪元锁妖塔模块编号 (Mod_EraRepressDemonTower_Base, 0x0376)。
const ModuleEraDemonTower uint16 = 886

// 纪元锁妖塔动作编号 (Module 886)。
const (
	// ActionIDEraDemonTowerPanel 查询纪元锁妖塔主面板 (886/0 panel_info)。
	ActionIDEraDemonTowerPanel uint32 = 0x03760000
	// ActionIDEraDemonTowerChallenge 挑战纪元锁妖塔指定层 (886/1 challenge)。
	ActionIDEraDemonTowerChallenge uint32 = 0x03760001
	// ActionIDEraDemonTowerRank 查询纪元锁妖塔排行榜 (886/5 get_rank)。
	ActionIDEraDemonTowerRank uint32 = 0x03760005
	// ActionIDEraDemonTowerMonsterTeam 查询指定层怪物阵容 (886/6 get_monster_team_info)。
	ActionIDEraDemonTowerMonsterTeam uint32 = 0x03760006
	// ActionIDEraDemonTowerBaseInfo 查询纪元锁妖塔赛季开放状态 (886/8 get_base_info)。
	ActionIDEraDemonTowerBaseInfo uint32 = 0x03760008
)

// 纪元锁妖塔结果码 (Mod_EraRepressDemonTower_Base.consts)。
// 注意: 相比旧锁妖塔 (Module 705) 新增了 IS_SETTLING=3，后续错误码整体顺延 +1。
const (
	// EraDemonTowerResultSuccess 成功
	EraDemonTowerResultSuccess uint8 = 0
	// EraDemonTowerResultFailed 失败
	EraDemonTowerResultFailed uint8 = 1
	// EraDemonTowerResultFunctionNoOpen 功能未开放
	EraDemonTowerResultFunctionNoOpen uint8 = 2
	// EraDemonTowerResultIsSettling 赛季结算中
	EraDemonTowerResultIsSettling uint8 = 3
	// EraDemonTowerResultNotEnoughTicket 挑战券不足
	EraDemonTowerResultNotEnoughTicket uint8 = 4
	// EraDemonTowerResultLayerError 层数错误（当前阶已全部通关或尚未解锁）
	EraDemonTowerResultLayerError uint8 = 5
	// EraDemonTowerResultItemPackFull 背包已满
	EraDemonTowerResultItemPackFull uint8 = 6
	// EraDemonTowerResultRaceStepError 赛季阶段错误
	EraDemonTowerResultRaceStepError uint8 = 7
	// EraDemonTowerResultNotEnoughIngot 元宝不足
	EraDemonTowerResultNotEnoughIngot uint8 = 8
	// EraDemonTowerResultBuyNumError 购买次数错误
	EraDemonTowerResultBuyNumError uint8 = 9
)

// eraDemonTowerLayersPerStep 每个段位/阶次的层 ID 跨度（实机验证：Step 1 = 1..20，Step 2 = 21..40）。
const eraDemonTowerLayersPerStep int32 = 20

// EraDemonTowerPanel 表示纪元锁妖塔主面板 886/0 panel_info 回包。
type EraDemonTowerPanel struct {
	Result            uint8
	IsFirst           int32
	Season            int32
	LeftTime          int32
	NowStep           int32
	NowFinishLayer    int32
	NowTotalRound     int32
	NextLayerLeftTime int32
	Rank              int32
	StepList          []DemonTowerStep
	LayerList         []DemonTowerLayer
	BuyTicketNum      int32
	NowTicketNum      int32 // 对应背包道具 10837 (纪元锁妖塔挑战券)
	RaceStep          int32
	Ranks             int32
	Extra             [4]int32 // Module 886 新增的 4 个尾部整型字段
}

// NextUnclearedLayerID 返回当前待首通的下一层 ID。
//
// 实机验证 (2026-12-15, qq s0):
//   - NowStep=2，已通关 LayerList=[21..30] 时，challenge(31..40) 依次推进并首通领奖，
//     challenge(41) 返回 LAYER_ERROR(5)。
//   - 因此已有通关记录时取 max(LayerList)+1；无记录时按 (NowStep-1)*20+1 计算本阶首层。
func (p *EraDemonTowerPanel) NextUnclearedLayerID() int32 {
	if p == nil {
		return 1
	}
	var maxLayer int32
	for _, l := range p.LayerList {
		if l.LayerID > maxLayer {
			maxLayer = l.LayerID
		}
	}
	if maxLayer > 0 {
		return maxLayer + 1
	}
	if p.NowStep > 1 {
		return (p.NowStep-1)*eraDemonTowerLayersPerStep + 1
	}
	return 1
}

// EraDemonTowerChallengeResult 表示 886/1 challenge 回包解析结果。
type EraDemonTowerChallengeResult struct {
	Result       uint8
	HasWarReport bool
	WinnerID     int32 // 战报中胜方 ID（>0 为玩家胜，-1 为怪物胜）
}

// Won 返回本次挑战是否取得战斗胜利。
func (r *EraDemonTowerChallengeResult) Won() bool {
	if r == nil || r.Result != EraDemonTowerResultSuccess {
		return false
	}
	if r.HasWarReport {
		return r.WinnerID > 0
	}
	return true
}

// BuildEraDemonTowerBaseInfoPacket 构造赛季开放状态查询封包 (886/8 get_base_info)。
func BuildEraDemonTowerBaseInfoPacket() *Packet {
	return NewPacket(ActionIDEraDemonTowerBaseInfo, nil)
}

// BuildEraDemonTowerPanelPacket 构造主面板查询封包 (886/0 panel_info)。
func BuildEraDemonTowerPanelPacket() *Packet {
	return NewPacket(ActionIDEraDemonTowerPanel, nil)
}

// BuildEraDemonTowerRankPacket 构造排行榜查询封包 (886/5 get_rank)。
func BuildEraDemonTowerRankPacket() *Packet {
	return NewPacket(ActionIDEraDemonTowerRank, nil)
}

// BuildEraDemonTowerMonsterTeamPacket 构造怪物阵容查询封包 (886/6 get_monster_team_info)。
func BuildEraDemonTowerMonsterTeamPacket(layerID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(layerID)
	return NewPacket(ActionIDEraDemonTowerMonsterTeam, w.Bytes())
}

// BuildEraDemonTowerChallengePacket 构造挑战指定层封包 (886/1 challenge)。
func BuildEraDemonTowerChallengePacket(layerID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(layerID)
	return NewPacket(ActionIDEraDemonTowerChallenge, w.Bytes())
}

// ParseEraDemonTowerBaseInfoResult 解析 886/8 get_base_info 回包 ([Byte isSeasonTime])。
func ParseEraDemonTowerBaseInfoResult(payload []byte) (bool, error) {
	if len(payload) == 0 {
		return false, fmt.Errorf("%w: era demon tower base_info payload is empty", ErrInvalidPayload)
	}
	return payload[0] != 0, nil
}

// ParseEraDemonTowerPanelResult 解析 886/0 panel_info 回包。
// 线格式: [UByte result, Int*8, [[Int,Int,Int]], [[Int,Int]], Int*8]。
func ParseEraDemonTowerPanelResult(payload []byte) (*EraDemonTowerPanel, error) {
	r := NewReader(payload)
	res := &EraDemonTowerPanel{}
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: failed to read era demon tower result: %v", ErrInvalidPayload, err)
	}
	if res.Result != EraDemonTowerResultSuccess {
		return res, nil
	}

	fields := []*int32{
		&res.IsFirst, &res.Season, &res.LeftTime, &res.NowStep,
		&res.NowFinishLayer, &res.NowTotalRound, &res.NextLayerLeftTime, &res.Rank,
	}
	for i, dst := range fields {
		if *dst, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower field[%d]: %v", ErrInvalidPayload, i, err)
		}
	}

	stepCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read era demon tower step count: %v", ErrInvalidPayload, err)
	}
	res.StepList = make([]DemonTowerStep, 0, stepCount)
	for i := 0; i < int(stepCount); i++ {
		var step DemonTowerStep
		if step.StepUpID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower step[%d].step_up_id: %v", ErrInvalidPayload, i, err)
		}
		if step.LayerNeed, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower step[%d].layer_need: %v", ErrInvalidPayload, i, err)
		}
		if step.RoundNeed, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower step[%d].round_need: %v", ErrInvalidPayload, i, err)
		}
		res.StepList = append(res.StepList, step)
	}

	layerCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read era demon tower layer count: %v", ErrInvalidPayload, err)
	}
	res.LayerList = make([]DemonTowerLayer, 0, layerCount)
	for i := 0; i < int(layerCount); i++ {
		var layer DemonTowerLayer
		if layer.LayerID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower layer[%d].layer_id: %v", ErrInvalidPayload, i, err)
		}
		if layer.FastestRound, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower layer[%d].fastest_round: %v", ErrInvalidPayload, i, err)
		}
		res.LayerList = append(res.LayerList, layer)
	}

	tailFields := []*int32{
		&res.BuyTicketNum, &res.NowTicketNum, &res.RaceStep, &res.Ranks,
		&res.Extra[0], &res.Extra[1], &res.Extra[2], &res.Extra[3],
	}
	for i, dst := range tailFields {
		if i >= 4 && r.Remaining() < 4 {
			// 兼容省略尾部 4 个扩展整型的短 mock 样本。
			break
		}
		if *dst, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: failed to read era demon tower tail[%d]: %v", ErrInvalidPayload, i, err)
		}
	}
	return res, nil
}

// ParseEraDemonTowerMonsterTeamResult 解析 886/6 get_monster_team_info 回包 ([UByte result, Int team_id, ...])。
func ParseEraDemonTowerMonsterTeamResult(payload []byte) (uint8, int32, error) {
	r := NewReader(payload)
	result, err := r.ReadUint8()
	if err != nil {
		return 0, 0, fmt.Errorf("%w: failed to read era demon tower monster_team result: %v", ErrInvalidPayload, err)
	}
	if result != EraDemonTowerResultSuccess {
		return result, 0, nil
	}
	teamID, err := r.ReadInt32()
	if err != nil {
		return result, 0, fmt.Errorf("%w: failed to read era demon tower monster_team team_id: %v", ErrInvalidPayload, err)
	}
	return result, teamID, nil
}

// ParseEraDemonTowerRankSelfLayer 解析 886/5 get_rank 回包的自身最高通关层数。
func ParseEraDemonTowerRankSelfLayer(payload []byte) (uint8, int32, error) {
	r := NewReader(payload)
	result, err := r.ReadUint8()
	if err != nil {
		return 0, 0, fmt.Errorf("%w: failed to read era demon tower rank result: %v", ErrInvalidPayload, err)
	}
	if result != EraDemonTowerResultSuccess {
		return result, 0, nil
	}
	selfLayer, err := r.ReadInt32()
	if err != nil {
		return result, 0, fmt.Errorf("%w: failed to read era demon tower rank self_layer: %v", ErrInvalidPayload, err)
	}
	return result, selfLayer, nil
}

// ParseEraDemonTowerChallengeResult 解析 886/1 challenge 回包。
//
// 线格式: [UByte result, Array<[Byte, Int winner_id, ...]>, Array<[Int item_id, Int num]>]。
// 若包含非空战报数组，提取第一场战报的 WinnerID 以区分真实胜负。
func ParseEraDemonTowerChallengeResult(payload []byte) (*EraDemonTowerChallengeResult, error) {
	if len(payload) == 0 {
		return nil, fmt.Errorf("%w: era demon tower challenge payload is empty", ErrInvalidPayload)
	}
	res := &EraDemonTowerChallengeResult{Result: payload[0]}
	if res.Result == EraDemonTowerResultSuccess && len(payload) >= 8 {
		battleCount := binary.BigEndian.Uint16(payload[1:3])
		if battleCount > 0 {
			res.HasWarReport = true
			res.WinnerID = int32(binary.BigEndian.Uint32(payload[4:8]))
		}
	}
	return res, nil
}

// EraDemonTowerResultText 返回纪元锁妖塔结果码的中文语义文本。
func EraDemonTowerResultText(result uint8) string {
	switch result {
	case EraDemonTowerResultSuccess:
		return "成功"
	case EraDemonTowerResultFailed:
		return "失败"
	case EraDemonTowerResultFunctionNoOpen:
		return "功能未开放"
	case EraDemonTowerResultIsSettling:
		return "赛季结算中"
	case EraDemonTowerResultNotEnoughTicket:
		return "挑战券不足"
	case EraDemonTowerResultLayerError:
		return "层数错误"
	case EraDemonTowerResultItemPackFull:
		return "背包已满"
	case EraDemonTowerResultRaceStepError:
		return "赛季阶段错误"
	case EraDemonTowerResultNotEnoughIngot:
		return "元宝不足"
	case EraDemonTowerResultBuyNumError:
		return "购买次数错误"
	default:
		return fmt.Sprintf("未知结果码(%d)", result)
	}
}
