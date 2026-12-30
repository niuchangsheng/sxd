// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「拨云见日」协议 (Mod_ClearClouds_Base, Module 608 / 0x0260)。
// 依据官方 Main.swf (com.protocols.Mod_ClearClouds_Base / com.datas.ClearCloundsData /
// com.assist.server.source.ClearCloundsTypeData) 与 clear_clounds/clear_clounds.swf 反汇编：
//   - 走主服连接 (SOCKETCOMMON = 0)，每层云界共 36 格 (grid_id = 1..36)；
//   - open_panel       Act 1 -> 0x02600001  查询当前层数、已选探云大奖、确认状态、探云令数、累计次数、已翻格子与已领额外奖
//   - big_award_list   Act 2 -> 0x02600002  查询各探云大奖已选次数
//   - select_big_award Act 3 -> 0x02600003  [Int32 big_award_id] 选择本层探云大奖
//   - start_confirm    Act 4 -> 0x02600004  确认锁定大奖并开启本层云界探索
//   - find_treasure    Act 5 -> 0x02600005  [Int32 grid_id] 消耗 1 枚探云令 (item_id=8158) 拨开云雾探索指定格子
//   - into_next_floor  Act 6 -> 0x02600006  探得本层大奖后进入下一重云界
//   - open_buy_panel   Act 7 -> 0x02600007  查询探云礼包界面（当前活跃度与各礼包已领/已购次数）
//   - buy_gift         Act 8 -> 0x02600008  [Int32 gift_id] 仅允许严格白名单内的活跃度免费礼包 (gift_id=1，600 活跃度领 3 探云令，0 元宝)
//   - get_extra_award  Act 9 -> 0x02600009  [Int32 extra_award_id] 领取累计探索次数额外奖励（20/50/80/120/160/220 次，0 元宝）
// 严守 0 元宝红线：绝不购买 gift_id >= 2 的任何元宝/充值礼包。
package protocol

import "fmt"

const (
	// ModuleClearClouds 拨云见日模块编号 (0x0260)
	ModuleClearClouds uint16 = 608

	// ActionIDClearCloudsOpenPanel 查询拨云见日主面板 (608/1 -> 0x02600001)
	ActionIDClearCloudsOpenPanel uint32 = 0x02600001
	// ActionIDClearCloudsBigAwardList 查询探云大奖选择次数列表 (608/2 -> 0x02600002)
	ActionIDClearCloudsBigAwardList uint32 = 0x02600002
	// ActionIDClearCloudsSelectBigAward 选择本层探云大奖 (608/3 -> 0x02600003)
	ActionIDClearCloudsSelectBigAward uint32 = 0x02600003
	// ActionIDClearCloudsStartConfirm 确认开启本层探索 (608/4 -> 0x02600004)
	ActionIDClearCloudsStartConfirm uint32 = 0x02600004
	// ActionIDClearCloudsFindTreasure 消耗探云令探索指定格子 (608/5 -> 0x02600005)
	ActionIDClearCloudsFindTreasure uint32 = 0x02600005
	// ActionIDClearCloudsIntoNextFloor 探得大奖后进入下一层云界 (608/6 -> 0x02600006)
	ActionIDClearCloudsIntoNextFloor uint32 = 0x02600006
	// ActionIDClearCloudsOpenBuyPanel 查询探云礼包面板 (608/7 -> 0x02600007)
	ActionIDClearCloudsOpenBuyPanel uint32 = 0x02600007
	// ActionIDClearCloudsBuyGift 领取/购买探云礼包 (608/8 -> 0x02600008；例程仅允许 gift_id=1 活跃度免费礼包)
	ActionIDClearCloudsBuyGift uint32 = 0x02600008
	// ActionIDClearCloudsGetExtraAward 领取累计探云次数额外奖励 (608/9 -> 0x02600009)
	ActionIDClearCloudsGetExtraAward uint32 = 0x02600009

	// ClearCloudsGridCount 每层云界格子总数 (1..36)
	ClearCloudsGridCount = 36
	// ClearCloudsTokenItemID 探云令道具 ID
	ClearCloudsTokenItemID int32 = 8158
	// ClearCloudsFreeActiveGiftID 唯一允许领取的 0 元宝活跃度免费探云令礼包 ID (type=1, 600 活跃度, 每日 1 次送 3 探云令)
	ClearCloudsFreeActiveGiftID int32 = 1
	// ClearCloudsFreeActiveGiftNeedDegree 领取活跃度探云令礼包所需当日活跃度
	ClearCloudsFreeActiveGiftNeedDegree int32 = 600
	// ClearCloudsFreeActiveGiftLimit 每日限领次数
	ClearCloudsFreeActiveGiftLimit int32 = 1
)

// Mod_ClearClouds_Base 官方返回结果码常量。
const (
	ClearCloudsResultSuccess         uint8 = 0  // SUCCESS
	ClearCloudsResultFailed          uint8 = 1  // FAILED
	ClearCloudsResultGotBigAward     uint8 = 2  // GOT_BIG_AWARD
	ClearCloudsResultSelectLimit     uint8 = 3  // SELECT_LIMIT
	ClearCloudsResultFloorLimit      uint8 = 4  // FLOOR_LIMIT
	ClearCloudsResultNoBigAward      uint8 = 5  // NO_BIG_AWARD
	ClearCloudsResultLessToken       uint8 = 6  // LESS_TOKEN
	ClearCloudsResultItemPackFull    uint8 = 7  // ITEM_PACK_FULL
	ClearCloudsResultNoEmptyGrid     uint8 = 8  // NO_EMPTY_GRID
	ClearCloudsResultNotFinish       uint8 = 9  // NOT_FINISH
	ClearCloudsResultLessDegree      uint8 = 10 // LESS_DEGREE
	ClearCloudsResultLessIngot       uint8 = 11 // LESS_INGOT
	ClearCloudsResultLessChargeIngot uint8 = 12 // LESS_CHARGE_INGOT
	ClearCloudsResultBuyLimit        uint8 = 13 // BUY_LIMIT
	ClearCloudsResultLessTimes       uint8 = 14 // LESS_TIMES
	ClearCloudsResultIsGot           uint8 = 15 // IS_GOT
)

// ClearCloudsResultName 返回拨云见日结果码的可读中文说明。
func ClearCloudsResultName(code uint8) string {
	switch code {
	case ClearCloudsResultSuccess:
		return "成功"
	case ClearCloudsResultFailed:
		return "失败/未开放"
	case ClearCloudsResultGotBigAward:
		return "已获得本层大奖"
	case ClearCloudsResultSelectLimit:
		return "该大奖已达选择上限"
	case ClearCloudsResultFloorLimit:
		return "未达该大奖解锁层数"
	case ClearCloudsResultNoBigAward:
		return "未选择本层大奖"
	case ClearCloudsResultLessToken:
		return "探云令不足"
	case ClearCloudsResultItemPackFull:
		return "背包已满"
	case ClearCloudsResultNoEmptyGrid:
		return "背包空间不足"
	case ClearCloudsResultNotFinish:
		return "尚未获得本层大奖"
	case ClearCloudsResultLessDegree:
		return "活跃度不足"
	case ClearCloudsResultLessIngot:
		return "元宝不足"
	case ClearCloudsResultLessChargeIngot:
		return "充值元宝不足"
	case ClearCloudsResultBuyLimit:
		return "已达领取/购买上限"
	case ClearCloudsResultLessTimes:
		return "累计探索次数不足"
	case ClearCloudsResultIsGot:
		return "已领取"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// ClearCloudsBigAwardDef 描述单个可选探云大奖（来自 ClearCloundsTypeData.BigAwards）。
type ClearCloudsBigAwardDef struct {
	ID          int32
	ItemID      int32
	ItemName    string
	ItemNum     int32
	FloorLimit  int32
	SelectLimit int32
}

// ClearCloudsBigAwards 官方全部 26 项探云大奖元数据（1～12 层逐步解锁）。
var ClearCloudsBigAwards = []ClearCloudsBigAwardDef{
	{ID: 1, ItemID: 4611, ItemName: "元气丹小礼包", ItemNum: 1, FloorLimit: 1, SelectLimit: 99},
	{ID: 2, ItemID: 4954, ItemName: "血魂石", ItemNum: 2, FloorLimit: 1, SelectLimit: 2},
	{ID: 3, ItemID: 6499, ItemName: "星石", ItemNum: 2, FloorLimit: 1, SelectLimit: 2},
	{ID: 4, ItemID: 3055, ItemName: "五级魔石", ItemNum: 1, FloorLimit: 2, SelectLimit: 5},
	{ID: 5, ItemID: 2010, ItemName: "永恒灵宝", ItemNum: 1, FloorLimit: 2, SelectLimit: 5},
	{ID: 6, ItemID: 7298, ItemName: "神甲晶石", ItemNum: 15, FloorLimit: 2, SelectLimit: 10},
	{ID: 7, ItemID: 5852, ItemName: "一品神器包", ItemNum: 1, FloorLimit: 3, SelectLimit: 10},
	{ID: 8, ItemID: 9085, ItemName: "幻兽宝石随机包", ItemNum: 2, FloorLimit: 3, SelectLimit: 5},
	{ID: 9, ItemID: 4431, ItemName: "轮回石", ItemNum: 1, FloorLimit: 4, SelectLimit: 2},
	{ID: 10, ItemID: 8700, ItemName: "冥想玄简", ItemNum: 2, FloorLimit: 5, SelectLimit: 2},
	{ID: 11, ItemID: 5182, ItemName: "命宫", ItemNum: 1, FloorLimit: 5, SelectLimit: 2},
	{ID: 12, ItemID: 7697, ItemName: "修为资源自选包", ItemNum: 3, FloorLimit: 6, SelectLimit: 2},
	{ID: 13, ItemID: 5116, ItemName: "兽魂", ItemNum: 1, FloorLimit: 7, SelectLimit: 2},
	{ID: 14, ItemID: 10578, ItemName: "法器器灵突破包", ItemNum: 6, FloorLimit: 7, SelectLimit: 2},
	{ID: 15, ItemID: 5853, ItemName: "二品神器包", ItemNum: 1, FloorLimit: 8, SelectLimit: 10},
	{ID: 16, ItemID: 6758, ItemName: "金色缘魂自选包", ItemNum: 1, FloorLimit: 9, SelectLimit: 2},
	{ID: 17, ItemID: 10362, ItemName: "砥剑石", ItemNum: 12, FloorLimit: 9, SelectLimit: 2},
	{ID: 18, ItemID: 7957, ItemName: "古宝随机包", ItemNum: 1, FloorLimit: 10, SelectLimit: 2},
	{ID: 19, ItemID: 10378, ItemName: "新高级资源包", ItemNum: 1, FloorLimit: 10, SelectLimit: 1},
	{ID: 20, ItemID: 7925, ItemName: "至贞元气", ItemNum: 30, FloorLimit: 10, SelectLimit: 2},
	{ID: 21, ItemID: 3056, ItemName: "六级魔石", ItemNum: 1, FloorLimit: 11, SelectLimit: 5},
	{ID: 22, ItemID: 2456, ItemName: "惊鸿灵宝", ItemNum: 1, FloorLimit: 11, SelectLimit: 5},
	{ID: 23, ItemID: 8369, ItemName: "通玄旁门功法自选包", ItemNum: 1, FloorLimit: 11, SelectLimit: 1},
	{ID: 24, ItemID: 9804, ItemName: "特殊资源自选包", ItemNum: 1, FloorLimit: 12, SelectLimit: 1},
	{ID: 25, ItemID: 4588, ItemName: "仙丹礼包", ItemNum: 1, FloorLimit: 12, SelectLimit: 1},
	{ID: 26, ItemID: 9768, ItemName: "黄泉仙葫", ItemNum: 1, FloorLimit: 12, SelectLimit: 1},
}

// LookupClearCloudsBigAward 根据大奖 ID 查找官方探云大奖定义。
func LookupClearCloudsBigAward(id int32) (ClearCloudsBigAwardDef, bool) {
	for _, a := range ClearCloudsBigAwards {
		if a.ID == id {
			return a, true
		}
	}
	return ClearCloudsBigAwardDef{}, false
}

// ClearCloudsExtraAwardDef 描述累计探索次数额外奖励档位（来自 ClearCloundsTypeData.ExtraAwards）。
type ClearCloudsExtraAwardDef struct {
	ID      int32
	Times   int32
	ItemID  int32
	ItemNum int32
	Season  int32
}

// ClearCloudsExtraAwards 官方累计探云次数额外奖励（第 1 期 ID 1..6，第 2 期 ID 7..12）。
var ClearCloudsExtraAwards = []ClearCloudsExtraAwardDef{
	{ID: 1, Times: 20, ItemID: 10378, ItemNum: 1, Season: 1},
	{ID: 2, Times: 50, ItemID: 8359, ItemNum: 2, Season: 1},
	{ID: 3, Times: 80, ItemID: 10018, ItemNum: 4, Season: 1},
	{ID: 4, Times: 120, ItemID: 10863, ItemNum: 2, Season: 1},
	{ID: 5, Times: 160, ItemID: 7958, ItemNum: 1, Season: 1},
	{ID: 6, Times: 220, ItemID: 7959, ItemNum: 1, Season: 1},
	{ID: 7, Times: 20, ItemID: 10378, ItemNum: 1, Season: 2},
	{ID: 8, Times: 50, ItemID: 8161, ItemNum: 120, Season: 2},
	{ID: 9, Times: 80, ItemID: 10018, ItemNum: 4, Season: 2},
	{ID: 10, Times: 120, ItemID: 6024, ItemNum: 1, Season: 2},
	{ID: 11, Times: 160, ItemID: 7958, ItemNum: 1, Season: 2},
	{ID: 12, Times: 220, ItemID: 8162, ItemNum: 1, Season: 2},
}

// ClearCloudsExtraAwardsForSeason 返回指定期数的累计探索额外奖励档位列表。
func ClearCloudsExtraAwardsForSeason(season int32) []ClearCloudsExtraAwardDef {
	var out []ClearCloudsExtraAwardDef
	for _, a := range ClearCloudsExtraAwards {
		if a.Season == season {
			out = append(out, a)
		}
	}
	return out
}

// ClearCloudsOpenedGrid 表示本层已翻开格子 ([Int32 grid_id, Int32 item_id, Int32 item_num, Int32 big_flag])。
type ClearCloudsOpenedGrid struct {
	GridID  int32
	ItemID  int32
	ItemNum int32
	BigFlag int32 // 1 = 本层探云大奖
}

// ClearCloudsLeftAward 表示本层剩余奖池条目 ([Int32 item_id, Int32 item_num, Int32 left_num])。
type ClearCloudsLeftAward struct {
	ItemID  int32
	ItemNum int32
	LeftNum int32
}

// ClearCloudsPanel 表示 608/1 open_panel 响应。
type ClearCloudsPanel struct {
	Result         uint8
	Floor          int32
	BigAwardID     int32
	ConfirmFlag    int32 // 1 = 已确认开始本层探索
	TokenNum       int32 // 当前探云令数
	TotalTimes     int32 // 本期累计探索次数
	AwardList      []ClearCloudsOpenedGrid
	ClaimedExtras  []int32
	LeftAwardList  []ClearCloudsLeftAward
	NowSeason      int32
}

// ClearCloudsBigAwardListResp 表示 608/2 big_award_list 响应。
type ClearCloudsBigAwardListResp struct {
	Result      uint8
	SelectTimes map[int32]int32 // big_award_id -> 已选次数
}

// ClearCloudsFindResult 表示 608/5 find_treasure 响应。
type ClearCloudsFindResult struct {
	Result uint8
	Awards []ClearCloudsOpenedGrid
}

// ClearCloudsBuyPanel 表示 608/7 open_buy_panel 响应。
type ClearCloudsBuyPanel struct {
	Result       uint8
	ActiveDegree int32
	ChargeIngot  int32
	CostIngot    int32
	BuyTimes     map[int32]int32 // gift_id -> 今日已领/已购次数
}

// BuildClearCloudsOpenPanelPacket 构造查询主面板封包 (608/1)。
func BuildClearCloudsOpenPanelPacket() *Packet {
	return NewPacket(ActionIDClearCloudsOpenPanel, nil)
}

// BuildClearCloudsBigAwardListPacket 构造查询探云大奖列表封包 (608/2)。
func BuildClearCloudsBigAwardListPacket() *Packet {
	return NewPacket(ActionIDClearCloudsBigAwardList, nil)
}

// BuildClearCloudsSelectBigAwardPacket 构造选择探云大奖封包 (608/3)。
func BuildClearCloudsSelectBigAwardPacket(bigAwardID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(bigAwardID)
	return NewPacket(ActionIDClearCloudsSelectBigAward, w.Bytes())
}

// BuildClearCloudsStartConfirmPacket 构造确认开启本层探索封包 (608/4)。
func BuildClearCloudsStartConfirmPacket() *Packet {
	return NewPacket(ActionIDClearCloudsStartConfirm, nil)
}

// BuildClearCloudsFindTreasurePacket 构造拨云探索指定格子封包 (608/5)。
func BuildClearCloudsFindTreasurePacket(gridID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(gridID)
	return NewPacket(ActionIDClearCloudsFindTreasure, w.Bytes())
}

// BuildClearCloudsIntoNextFloorPacket 构造进入下一层云界封包 (608/6)。
func BuildClearCloudsIntoNextFloorPacket() *Packet {
	return NewPacket(ActionIDClearCloudsIntoNextFloor, nil)
}

// BuildClearCloudsOpenBuyPanelPacket 构造查询探云礼包面板封包 (608/7)。
func BuildClearCloudsOpenBuyPanelPacket() *Packet {
	return NewPacket(ActionIDClearCloudsOpenBuyPanel, nil)
}

// BuildClearCloudsBuyGiftPacket 构造领取探云礼包封包 (608/8)。
func BuildClearCloudsBuyGiftPacket(giftID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(giftID)
	return NewPacket(ActionIDClearCloudsBuyGift, w.Bytes())
}

// BuildClearCloudsGetExtraAwardPacket 构造领取累计探云次数额外奖励封包 (608/9)。
func BuildClearCloudsGetExtraAwardPacket(extraAwardID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(extraAwardID)
	return NewPacket(ActionIDClearCloudsGetExtraAward, w.Bytes())
}

func readClearCloudsOpenedGrids(r *Reader, field string) ([]ClearCloudsOpenedGrid, error) {
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read %s len: %v", ErrInvalidPayload, field, err)
	}
	out := make([]ClearCloudsOpenedGrid, 0, n)
	for i := 0; i < int(n); i++ {
		var g ClearCloudsOpenedGrid
		if g.GridID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read %s[%d].grid_id: %v", ErrInvalidPayload, field, i, err)
		}
		if g.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read %s[%d].item_id: %v", ErrInvalidPayload, field, i, err)
		}
		if g.ItemNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read %s[%d].item_num: %v", ErrInvalidPayload, field, i, err)
		}
		if g.BigFlag, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read %s[%d].big_flag: %v", ErrInvalidPayload, field, i, err)
		}
		out = append(out, g)
	}
	return out, nil
}

// ParseClearCloudsOpenPanel 解析 608/1 open_panel 响应。
func ParseClearCloudsOpenPanel(payload []byte) (*ClearCloudsPanel, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read open_panel result: %v", ErrInvalidPayload, err)
	}
	p := &ClearCloudsPanel{Result: code}
	if code != ClearCloudsResultSuccess && r.Remaining() == 0 {
		return p, nil
	}
	if p.Floor, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read floor: %v", ErrInvalidPayload, err)
	}
	if p.BigAwardID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read big_award_id: %v", ErrInvalidPayload, err)
	}
	if p.ConfirmFlag, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read confirm_flag: %v", ErrInvalidPayload, err)
	}
	if p.TokenNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read token_num: %v", ErrInvalidPayload, err)
	}
	if p.TotalTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read total_times: %v", ErrInvalidPayload, err)
	}
	if p.AwardList, err = readClearCloudsOpenedGrids(r, "award_list"); err != nil {
		return nil, err
	}
	extraCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read get_extra_list len: %v", ErrInvalidPayload, err)
	}
	p.ClaimedExtras = make([]int32, 0, extraCount)
	for i := 0; i < int(extraCount); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read get_extra_list[%d]: %v", ErrInvalidPayload, i, err)
		}
		p.ClaimedExtras = append(p.ClaimedExtras, id)
	}
	leftCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read left_award_list len: %v", ErrInvalidPayload, err)
	}
	p.LeftAwardList = make([]ClearCloudsLeftAward, 0, leftCount)
	for i := 0; i < int(leftCount); i++ {
		var la ClearCloudsLeftAward
		if la.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read left_award[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if la.ItemNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read left_award[%d].item_num: %v", ErrInvalidPayload, i, err)
		}
		if la.LeftNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read left_award[%d].left_num: %v", ErrInvalidPayload, i, err)
		}
		p.LeftAwardList = append(p.LeftAwardList, la)
	}
	if p.NowSeason, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read now_season: %v", ErrInvalidPayload, err)
	}
	return p, nil
}

// ParseClearCloudsBigAwardList 解析 608/2 big_award_list 响应。
func ParseClearCloudsBigAwardList(payload []byte) (*ClearCloudsBigAwardListResp, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read big_award_list result: %v", ErrInvalidPayload, err)
	}
	res := &ClearCloudsBigAwardListResp{
		Result:      code,
		SelectTimes: make(map[int32]int32),
	}
	if code != ClearCloudsResultSuccess && r.Remaining() == 0 {
		return res, nil
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read big_award_list len: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(n); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read big_award[%d].id: %v", ErrInvalidPayload, i, err)
		}
		times, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read big_award[%d].times: %v", ErrInvalidPayload, i, err)
		}
		res.SelectTimes[id] = times
	}
	return res, nil
}

// ParseClearCloudsFindResult 解析 608/5 find_treasure 响应。
func ParseClearCloudsFindResult(payload []byte) (*ClearCloudsFindResult, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read find_treasure result: %v", ErrInvalidPayload, err)
	}
	res := &ClearCloudsFindResult{Result: code}
	if r.Remaining() == 0 {
		return res, nil
	}
	if res.Awards, err = readClearCloudsOpenedGrids(r, "find_awards"); err != nil {
		return nil, err
	}
	return res, nil
}

// ParseClearCloudsBuyPanel 解析 608/7 open_buy_panel 响应。
func ParseClearCloudsBuyPanel(payload []byte) (*ClearCloudsBuyPanel, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read open_buy_panel result: %v", ErrInvalidPayload, err)
	}
	p := &ClearCloudsBuyPanel{
		Result:   code,
		BuyTimes: make(map[int32]int32),
	}
	if code != ClearCloudsResultSuccess && r.Remaining() == 0 {
		return p, nil
	}
	if p.ActiveDegree, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read active_degree: %v", ErrInvalidPayload, err)
	}
	if p.ChargeIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read charge_ingot: %v", ErrInvalidPayload, err)
	}
	if p.CostIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read cost_ingot: %v", ErrInvalidPayload, err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read buy_gift_list len: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(n); i++ {
		gid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read buy_gift[%d].id: %v", ErrInvalidPayload, i, err)
		}
		cnt, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read buy_gift[%d].times: %v", ErrInvalidPayload, i, err)
		}
		p.BuyTimes[gid] = cnt
	}
	return p, nil
}

// ParseClearCloudsResult 解析单字节（或首字节为 result）的拨云见日响应结果码。
func ParseClearCloudsResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read clear_clouds result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
