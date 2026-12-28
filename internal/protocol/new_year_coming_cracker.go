// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「辞旧迎新 · 点燃爆竹」协议 (Mod_NewYearComingCracker_Base, Module 726 / 0x02D6)。
// 依据官方 Main.swf (com.protocols.Mod_NewYearComingCracker_Base / com.datas.NewYearComingCrackerData)
// 与 new_year_coming_cracker.swf (Mc_NewYearComingCracker) 反汇编：
//   - 走主服连接 (SOCKETCOMMON = 0)，棋盘共 60 格（grid_id = 1..60）；
//   - main_panel          Act 0 -> 0x02D60000  查询已点燃格子、隐藏/已揭晓奖励、活跃度奖励、积分奖励与燃红火把数量 (item_id=9413)
//   - light               Act 1 -> 0x02D60001  [Byte grid_id] 消耗 1 个燃红火把点燃指定格子爆竹
//   - get_act_value_award Act 2 -> 0x02D60002  [Byte act_value_award_id] 按每日活跃度领取燃红火把
//   - get_score_award     Act 3 -> 0x02D60003  [Byte score_award_id] 按累计积分领取积分奖励
// 全程 0 元宝消耗。
package protocol

import "fmt"

const (
	// ModuleNewYearComingCracker 辞旧迎新·点燃爆竹模块编号 (0x02D6)
	ModuleNewYearComingCracker uint16 = 726

	// ActionIDNewYearComingCrackerMainPanel 查询辞旧迎新爆竹主面板 (726/0 -> 0x02D60000)
	ActionIDNewYearComingCrackerMainPanel uint32 = 0x02D60000
	// ActionIDNewYearComingCrackerLight 点燃指定格子爆竹 (726/1 -> 0x02D60001)
	ActionIDNewYearComingCrackerLight uint32 = 0x02D60001
	// ActionIDNewYearComingCrackerGetActValueAward 领取活跃度燃红火把奖励 (726/2 -> 0x02D60002)
	ActionIDNewYearComingCrackerGetActValueAward uint32 = 0x02D60002
	// ActionIDNewYearComingCrackerGetScoreAward 领取积分档位奖励 (726/3 -> 0x02D60003)
	ActionIDNewYearComingCrackerGetScoreAward uint32 = 0x02D60003

	// NewYearComingCrackerMatchItemID 燃红火把道具 ID
	NewYearComingCrackerMatchItemID int32 = 9413
	// NewYearComingCrackerGridCount 爆竹棋盘总格数 (mc_grid1..mc_grid60)
	NewYearComingCrackerGridCount = 60
)

// Mod_NewYearComingCracker_Base 官方返回结果码常量。
const (
	NewYearComingCrackerResultSuccess          uint8 = 0
	NewYearComingCrackerResultFailed           uint8 = 1
	NewYearComingCrackerResultItemPackFull     uint8 = 2
	NewYearComingCrackerResultNoEnoughMatch    uint8 = 3
	NewYearComingCrackerResultIsLight          uint8 = 4
	NewYearComingCrackerResultNoEnoughActValue uint8 = 5
	NewYearComingCrackerResultIsGet            uint8 = 6
	NewYearComingCrackerResultNoEnoughScore    uint8 = 7
)

// NewYearComingCrackerResultDesc 返回辞旧迎新·点燃爆竹结果码的可读中文说明。
func NewYearComingCrackerResultDesc(code uint8) string {
	switch code {
	case NewYearComingCrackerResultSuccess:
		return "成功"
	case NewYearComingCrackerResultFailed:
		return "操作失败"
	case NewYearComingCrackerResultItemPackFull:
		return "背包已满"
	case NewYearComingCrackerResultNoEnoughMatch:
		return "燃红火把不足"
	case NewYearComingCrackerResultIsLight:
		return "该爆竹已点燃"
	case NewYearComingCrackerResultNoEnoughActValue:
		return "活跃度不足"
	case NewYearComingCrackerResultIsGet:
		return "奖励已领取"
	case NewYearComingCrackerResultNoEnoughScore:
		return "积分不足"
	default:
		return fmt.Sprintf("未知错误(%d)", code)
	}
}

// NewYearComingCrackerItem 表示单个奖励道具。
type NewYearComingCrackerItem struct {
	ItemID  int32
	ItemNum int32
}

// NewYearComingCrackerAwardGrid 表示某个棋盘奖励格子及其点燃状态。
type NewYearComingCrackerAwardGrid struct {
	GridID  int8
	IsLight bool
}

// NewYearComingCrackerAwardItem 表示棋盘上占据 1/2/4 格的爆竹奖励项。
type NewYearComingCrackerAwardItem struct {
	ItemID  int32
	ItemNum int32
	Grids   []NewYearComingCrackerAwardGrid
}

// NewYearComingCrackerActAward 表示每日活跃度对应的燃红火把档位。
type NewYearComingCrackerActAward struct {
	ID           int8
	Items        []NewYearComingCrackerItem
	NeedActValue int32
	IsGet        bool
}

// NewYearComingCrackerScoreAward 表示爆竹积分对应的奖励档位。
type NewYearComingCrackerScoreAward struct {
	ID        int8
	Items     []NewYearComingCrackerItem
	NeedScore int32
	IsGet     bool
}

// NewYearComingCrackerPanel 表示 726/0 main_panel 返回的完整状态。
type NewYearComingCrackerPanel struct {
	LitGridIDs  []int8 // grid_list: 已点燃格子 ID (1..60)
	AwardItems  []NewYearComingCrackerAwardItem
	ActValue    int32
	ActAwards   []NewYearComingCrackerActAward
	Score       int32
	ScoreAwards []NewYearComingCrackerScoreAward
	MatchCount  int32 // 当前拥有燃红火把数量
}

// NewYearComingCrackerActionResult 表示 726/1、726/2、726/3 的统一响应结构。
type NewYearComingCrackerActionResult struct {
	Result uint8
	Awards []NewYearComingCrackerItem
}

// BuildNewYearComingCrackerMainPanelPacket 构造查询辞旧迎新爆竹主面板封包 (726/0)。
func BuildNewYearComingCrackerMainPanelPacket() *Packet {
	return NewPacket(ActionIDNewYearComingCrackerMainPanel, nil)
}

// BuildNewYearComingCrackerLightPacket 构造点燃指定格子爆竹封包 (726/1)。
func BuildNewYearComingCrackerLightPacket(gridID int8) *Packet {
	w := NewWriter()
	w.WriteInt8(gridID)
	return NewPacket(ActionIDNewYearComingCrackerLight, w.Bytes())
}

// BuildNewYearComingCrackerGetActValueAwardPacket 构造领取活跃度火把奖励封包 (726/2)。
func BuildNewYearComingCrackerGetActValueAwardPacket(actValueAwardID int8) *Packet {
	w := NewWriter()
	w.WriteInt8(actValueAwardID)
	return NewPacket(ActionIDNewYearComingCrackerGetActValueAward, w.Bytes())
}

// BuildNewYearComingCrackerGetScoreAwardPacket 构造领取积分奖励封包 (726/3)。
func BuildNewYearComingCrackerGetScoreAwardPacket(scoreAwardID int8) *Packet {
	w := NewWriter()
	w.WriteInt8(scoreAwardID)
	return NewPacket(ActionIDNewYearComingCrackerGetScoreAward, w.Bytes())
}

func readNewYearComingCrackerItems(r *Reader, field string) ([]NewYearComingCrackerItem, error) {
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read %s len: %v", ErrInvalidPayload, field, err)
	}
	items := make([]NewYearComingCrackerItem, 0, n)
	for i := 0; i < int(n); i++ {
		var it NewYearComingCrackerItem
		if it.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read %s[%d].item_id: %v", ErrInvalidPayload, field, i, err)
		}
		if it.ItemNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read %s[%d].item_num: %v", ErrInvalidPayload, field, i, err)
		}
		items = append(items, it)
	}
	return items, nil
}

// ParseNewYearComingCrackerMainPanel 解析辞旧迎新爆竹主面板响应 (726/0)。
func ParseNewYearComingCrackerMainPanel(payload []byte) (*NewYearComingCrackerPanel, error) {
	r := NewReader(payload)
	panel := &NewYearComingCrackerPanel{}

	gridCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read grid_list len: %v", ErrInvalidPayload, err)
	}
	panel.LitGridIDs = make([]int8, 0, gridCount)
	for i := 0; i < int(gridCount); i++ {
		gid, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d]: %v", ErrInvalidPayload, i, err)
		}
		panel.LitGridIDs = append(panel.LitGridIDs, gid)
	}

	awardCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read award_item_list len: %v", ErrInvalidPayload, err)
	}
	panel.AwardItems = make([]NewYearComingCrackerAwardItem, 0, awardCount)
	for i := 0; i < int(awardCount); i++ {
		var item NewYearComingCrackerAwardItem
		if item.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read award_item[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if item.ItemNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read award_item[%d].item_num: %v", ErrInvalidPayload, i, err)
		}
		subCount, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: read award_item[%d].grid_list len: %v", ErrInvalidPayload, i, err)
		}
		item.Grids = make([]NewYearComingCrackerAwardGrid, 0, subCount)
		for j := 0; j < int(subCount); j++ {
			gid, err := r.ReadInt8()
			if err != nil {
				return nil, fmt.Errorf("%w: read award_item[%d].grid[%d].grid_id: %v", ErrInvalidPayload, i, j, err)
			}
			isLight, err := r.ReadInt8()
			if err != nil {
				return nil, fmt.Errorf("%w: read award_item[%d].grid[%d].is_light: %v", ErrInvalidPayload, i, j, err)
			}
			item.Grids = append(item.Grids, NewYearComingCrackerAwardGrid{
				GridID:  gid,
				IsLight: isLight != 0,
			})
		}
		panel.AwardItems = append(panel.AwardItems, item)
	}

	if panel.ActValue, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read act_value: %v", ErrInvalidPayload, err)
	}

	actCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read act_value_award_list len: %v", ErrInvalidPayload, err)
	}
	panel.ActAwards = make([]NewYearComingCrackerActAward, 0, actCount)
	for i := 0; i < int(actCount); i++ {
		var aw NewYearComingCrackerActAward
		if aw.ID, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read act_award[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if aw.Items, err = readNewYearComingCrackerItems(r, fmt.Sprintf("act_award[%d].items", i)); err != nil {
			return nil, err
		}
		if aw.NeedActValue, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read act_award[%d].need_act_value: %v", ErrInvalidPayload, i, err)
		}
		isGet, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read act_award[%d].is_get: %v", ErrInvalidPayload, i, err)
		}
		aw.IsGet = isGet != 0
		panel.ActAwards = append(panel.ActAwards, aw)
	}

	if panel.Score, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read score: %v", ErrInvalidPayload, err)
	}

	scoreCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read score_award_list len: %v", ErrInvalidPayload, err)
	}
	panel.ScoreAwards = make([]NewYearComingCrackerScoreAward, 0, scoreCount)
	for i := 0; i < int(scoreCount); i++ {
		var sw NewYearComingCrackerScoreAward
		if sw.ID, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read score_award[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if sw.Items, err = readNewYearComingCrackerItems(r, fmt.Sprintf("score_award[%d].items", i)); err != nil {
			return nil, err
		}
		if sw.NeedScore, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read score_award[%d].need_score: %v", ErrInvalidPayload, i, err)
		}
		isGet, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read score_award[%d].is_get: %v", ErrInvalidPayload, i, err)
		}
		sw.IsGet = isGet != 0
		panel.ScoreAwards = append(panel.ScoreAwards, sw)
	}

	if panel.MatchCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read match_count: %v", ErrInvalidPayload, err)
	}
	return panel, nil
}

// ParseNewYearComingCrackerActionResult 解析 726/1 (light)、726/2 (get_act_value_award)、726/3 (get_score_award) 响应。
func ParseNewYearComingCrackerActionResult(payload []byte) (*NewYearComingCrackerActionResult, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read result: %v", ErrInvalidPayload, err)
	}
	res := &NewYearComingCrackerActionResult{Result: code}
	if r.Remaining() == 0 {
		return res, nil
	}
	items, err := readNewYearComingCrackerItems(r, "award_list")
	if err != nil {
		return nil, err
	}
	res.Awards = items
	return res, nil
}
