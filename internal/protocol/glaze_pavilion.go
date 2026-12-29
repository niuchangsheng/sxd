// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「琉璃宝阁」协议 (Mod_GlazePavilion_Base, Module 799 / 0x031F)。
// 依据官方 Main.swf (com.protocols.Mod_GlazePavilion_Base / com.datas.GlazePavilionData /
// com.assist.server.source.GlazePavilionTypeData) 反汇编：
//   - 走主服连接 (SOCKETCOMMON = 0)，240 级万法界每周二 0 点交替开启青玉宝阁/碧水宝阁；
//   - get_state        Act 0 -> 0x031F0000  查询当期 season 与是否有可领红点
//   - main_panel_info  Act 1 -> 0x031F0001  查询当期 season、轮次 round(1..3)、已领积分奖励、当前积分 now_score 等
//   - get_score_award  Act 2 -> 0x031F0002  [Int32 score_award_id] 领取积分档位奖励（0 元宝）
//   - daily_task_info  Act 3 -> 0x031F0003  查询每日任务进度 [daily_task_id, task_value, is_get]
//   - get_daily_task   Act 4 -> 0x031F0004  [Int32 daily_task_id] 领取已完成每日任务的琉璃积分（0 元宝）
//   - limited_buy_info Act 7 -> 0x031F0007  查询限时特卖礼包购买次数
//   - limited_buy      Act 8 -> 0x031F0008  [Int32 id] 仅用于严格白名单内的 0 元宝免费礼包 (is_free=1)
// 严守 0 元宝红线：绝不购买任何元宝/充值礼包，也不自动消耗琉璃兑换商店物品。
package protocol

import "fmt"

const (
	// ModuleGlazePavilion 琉璃宝阁模块编号 (0x031F)
	ModuleGlazePavilion uint16 = 799

	// ActionIDGlazePavilionGetState 查询琉璃宝阁开启状态与期数 (799/0 -> 0x031F0000)
	ActionIDGlazePavilionGetState uint32 = 0x031F0000
	// ActionIDGlazePavilionMainPanelInfo 查询琉璃宝阁主面板 (799/1 -> 0x031F0001)
	ActionIDGlazePavilionMainPanelInfo uint32 = 0x031F0001
	// ActionIDGlazePavilionGetScoreAward 领取琉璃积分档位奖励 (799/2 -> 0x031F0002)
	ActionIDGlazePavilionGetScoreAward uint32 = 0x031F0002
	// ActionIDGlazePavilionDailyTaskInfo 查询琉璃宝阁每日任务进度 (799/3 -> 0x031F0003)
	ActionIDGlazePavilionDailyTaskInfo uint32 = 0x031F0003
	// ActionIDGlazePavilionGetDailyTask 领取琉璃宝阁每日任务奖励 (799/4 -> 0x031F0004)
	ActionIDGlazePavilionGetDailyTask uint32 = 0x031F0004
	// ActionIDGlazePavilionLimitedBuyInfo 查询限时特卖礼包状态 (799/7 -> 0x031F0007)
	ActionIDGlazePavilionLimitedBuyInfo uint32 = 0x031F0007
	// ActionIDGlazePavilionLimitedBuy 领取/购买限时特卖礼包 (799/8 -> 0x031F0008；例程仅允许白名单 0 元宝免费礼包)
	ActionIDGlazePavilionLimitedBuy uint32 = 0x031F0008
)

// Mod_GlazePavilion_Base 官方返回结果码常量。
const (
	GlazePavilionResultSuccess            uint8 = 0  // SUCCESS
	GlazePavilionResultFailed             uint8 = 1  // FAILED
	GlazePavilionResultActNotOpen         uint8 = 2  // ACT_NOT_OPEN
	GlazePavilionResultIDError            uint8 = 3  // ID_ERROR
	GlazePavilionResultNotEnoughScore     uint8 = 4  // NOT_ENOUGH_SCORE
	GlazePavilionResultIsGet              uint8 = 5  // IS_GET
	GlazePavilionResultItemPackFull       uint8 = 6  // ITEM_PACK_FULL
	GlazePavilionResultTaskNotCompleted   uint8 = 7  // TASK_NOT_COMPLETED
	GlazePavilionResultExchangeLimit      uint8 = 8  // EXCHANGE_LIMIT
	GlazePavilionResultPreLayerNotExch    uint8 = 9  // PRE_LAYER_NOT_EXCHANGE
	GlazePavilionResultNotEnoughResource  uint8 = 10 // NOT_ENOUGH_RESOURCE
	GlazePavilionResultBuyLimit           uint8 = 11 // BUY_LIMIT
	GlazePavilionResultNotEnoughIngot     uint8 = 12 // NOT_ENOUGH_INGOT
	GlazePavilionResultNotEnoughChargeIng uint8 = 13 // NOT_ENOUGTH_CHARGE_INGOT
)

// GlazePavilionTaskType 每日任务类型（来自 GlazePavilionTypeData.arrDailyTask.type）。
const (
	GlazePavilionTaskTypeActive      int32 = 1 // 每日活跃度任务 (300 / 600 / 1000)
	GlazePavilionTaskTypeSpendIngot  int32 = 2 // 今日消耗元宝任务 (500)
	GlazePavilionTaskTypeChargeIngot int32 = 3 // 今日充值元宝任务 (100)
)

// GlazePavilionResultName 返回琉璃宝阁结果码的可读中文说明。
func GlazePavilionResultName(code uint8) string {
	switch code {
	case GlazePavilionResultSuccess:
		return "成功"
	case GlazePavilionResultFailed:
		return "失败"
	case GlazePavilionResultActNotOpen:
		return "活动未开启"
	case GlazePavilionResultIDError:
		return "ID错误"
	case GlazePavilionResultNotEnoughScore:
		return "积分不足"
	case GlazePavilionResultIsGet:
		return "已领取"
	case GlazePavilionResultItemPackFull:
		return "背包已满"
	case GlazePavilionResultTaskNotCompleted:
		return "任务未完成"
	case GlazePavilionResultExchangeLimit:
		return "兑换次数达上限"
	case GlazePavilionResultPreLayerNotExch:
		return "前置层未兑换"
	case GlazePavilionResultNotEnoughResource:
		return "琉璃不足"
	case GlazePavilionResultBuyLimit:
		return "已达领取/购买上限"
	case GlazePavilionResultNotEnoughIngot:
		return "元宝不足"
	case GlazePavilionResultNotEnoughChargeIng:
		return "充值元宝不足"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// GlazePavilionSeasonName 返回当期宝阁名称。
func GlazePavilionSeasonName(season int32) string {
	switch season {
	case 1, 3:
		return fmt.Sprintf("青玉宝阁(第%d期)", season)
	case 2, 4:
		return fmt.Sprintf("碧水宝阁(第%d期)", season)
	default:
		return fmt.Sprintf("琉璃宝阁(第%d期)", season)
	}
}

// GlazePavilionDailyTaskDef 描述单条琉璃宝阁每日任务元数据（来自 GlazePavilionTypeData.arrDailyTask）。
type GlazePavilionDailyTaskDef struct {
	ID        int32
	Name      string
	TaskType  int32
	NeedValue int32
	ScoreNum  int32
}

// GlazePavilionDailyTasksForSeason 返回指定期数 season 的 5 条每日任务定义。
// 官方 arrDailyTask 严格按每期 5 条连续编号：id = (season-1)*5 + 1..5。
func GlazePavilionDailyTasksForSeason(season int32) []GlazePavilionDailyTaskDef {
	if season <= 0 {
		return nil
	}
	base := (season - 1) * 5
	return []GlazePavilionDailyTaskDef{
		{ID: base + 1, Name: "活跃度任务一(300)", TaskType: GlazePavilionTaskTypeActive, NeedValue: 300, ScoreNum: 20},
		{ID: base + 2, Name: "活跃度任务二(600)", TaskType: GlazePavilionTaskTypeActive, NeedValue: 600, ScoreNum: 20},
		{ID: base + 3, Name: "活跃度任务三(1000)", TaskType: GlazePavilionTaskTypeActive, NeedValue: 1000, ScoreNum: 20},
		{ID: base + 4, Name: "今日充值任务(100)", TaskType: GlazePavilionTaskTypeChargeIngot, NeedValue: 100, ScoreNum: 20},
		{ID: base + 5, Name: "今日消耗任务(500)", TaskType: GlazePavilionTaskTypeSpendIngot, NeedValue: 500, ScoreNum: 20},
	}
}

// GlazePavilionScoreAwardDef 描述单档积分奖励元数据（来自 GlazePavilionTypeData.objScoreTaskAward）。
type GlazePavilionScoreAwardDef struct {
	ID        int32
	NeedScore int32
}

var glazePavilionScoreThresholds = []int32{100, 300, 600, 1000, 1500, 2200, 3000}

// GlazePavilionScoreAwardsForRound 返回指定 (season, round) 的 7 档积分奖励定义。
// 官方 objScoreTaskAward 严格按每期 3 轮、每轮 7 档连续编号：id = ((season-1)*3 + (round-1))*7 + 1..7。
func GlazePavilionScoreAwardsForRound(season, round int32) []GlazePavilionScoreAwardDef {
	if season <= 0 || round <= 0 || round > 3 {
		return nil
	}
	base := ((season-1)*3 + (round - 1)) * int32(len(glazePavilionScoreThresholds))
	out := make([]GlazePavilionScoreAwardDef, len(glazePavilionScoreThresholds))
	for i, need := range glazePavilionScoreThresholds {
		out[i] = GlazePavilionScoreAwardDef{
			ID:        base + int32(i) + 1,
			NeedScore: need,
		}
	}
	return out
}

// glazePavilionFreeLimitedIDs 严格白名单：仅包含官方 GlazePavilionTypeData.objLimited 中
// 经反汇编核实 is_free=1、ingot=0、charge_ingot=0 的当期免费礼包 ID。
var glazePavilionFreeLimitedIDs = map[int32]int32{
	1: 1,
	2: 9,
	3: 17,
	4: 25,
}

// GlazePavilionFreeGiftID 返回当期 0 元宝免费礼包 ID（仅已知白名单期数返回 true）。
func GlazePavilionFreeGiftID(season int32) (int32, bool) {
	id, ok := glazePavilionFreeLimitedIDs[season]
	return id, ok
}

// GlazePavilionState 表示 799/0 get_state 响应。
type GlazePavilionState struct {
	Season    int32
	IsReceive bool
}

// GlazePavilionScoreTaskProgress 表示主面板中单条玩法积分来源进度。
type GlazePavilionScoreTaskProgress struct {
	TaskID int32
	Score  int32
}

// GlazePavilionMainPanel 表示 799/1 main_panel_info 响应。
type GlazePavilionMainPanel struct {
	Season            int32
	Round             int32
	ClaimedScoreIDs   []int32
	ScoreTasks        []GlazePavilionScoreTaskProgress
	DailyTaskReceive  bool
	LimitedBuyReceive bool
	NowScore          int32
}

// GlazePavilionDailyTaskProgress 表示 799/3 daily_task_info 单条任务进度。
type GlazePavilionDailyTaskProgress struct {
	DailyTaskID int32
	TaskValue   int32
	IsGet       bool
}

// GlazePavilionLimitedBuyInfo 表示 799/7 limited_buy_info 响应。
type GlazePavilionLimitedBuyInfo struct {
	ChargeIngot int32
	BuyTimes    map[int32]int32
}

// BuildGlazePavilionGetStatePacket 构造查询琉璃宝阁状态封包 (799/0)。
func BuildGlazePavilionGetStatePacket() *Packet {
	return NewPacket(ActionIDGlazePavilionGetState, nil)
}

// BuildGlazePavilionMainPanelInfoPacket 构造查询琉璃宝阁主面板封包 (799/1)。
func BuildGlazePavilionMainPanelInfoPacket() *Packet {
	return NewPacket(ActionIDGlazePavilionMainPanelInfo, nil)
}

// BuildGlazePavilionGetScoreAwardPacket 构造领取琉璃积分奖励封包 (799/2)。
func BuildGlazePavilionGetScoreAwardPacket(awardID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(awardID)
	return NewPacket(ActionIDGlazePavilionGetScoreAward, w.Bytes())
}

// BuildGlazePavilionDailyTaskInfoPacket 构造查询每日任务进度封包 (799/3)。
func BuildGlazePavilionDailyTaskInfoPacket() *Packet {
	return NewPacket(ActionIDGlazePavilionDailyTaskInfo, nil)
}

// BuildGlazePavilionGetDailyTaskPacket 构造领取每日任务奖励封包 (799/4)。
func BuildGlazePavilionGetDailyTaskPacket(dailyTaskID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(dailyTaskID)
	return NewPacket(ActionIDGlazePavilionGetDailyTask, w.Bytes())
}

// BuildGlazePavilionLimitedBuyInfoPacket 构造查询限时特卖礼包封包 (799/7)。
func BuildGlazePavilionLimitedBuyInfoPacket() *Packet {
	return NewPacket(ActionIDGlazePavilionLimitedBuyInfo, nil)
}

// BuildGlazePavilionLimitedBuyPacket 构造领取/购买限时特卖礼包封包 (799/8)。
func BuildGlazePavilionLimitedBuyPacket(limitedID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(limitedID)
	return NewPacket(ActionIDGlazePavilionLimitedBuy, w.Bytes())
}

// ParseGlazePavilionGetState 解析 799/0 get_state 响应 ([Int32 season, Int8 is_receive])。
func ParseGlazePavilionGetState(payload []byte) (*GlazePavilionState, error) {
	r := NewReader(payload)
	season, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("%w: read glaze_pavilion season: %v", ErrInvalidPayload, err)
	}
	recv, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("%w: read glaze_pavilion is_receive: %v", ErrInvalidPayload, err)
	}
	return &GlazePavilionState{
		Season:    season,
		IsReceive: recv == 1,
	}, nil
}

// ParseGlazePavilionMainPanelInfo 解析 799/1 main_panel_info 响应：
// [Int32 season, Int32 round, Array([Int32]), Array([Int32, Int32]), Int8 daily_task_receive, Int8 limited_buy_receive, Int32 now_score]
func ParseGlazePavilionMainPanelInfo(payload []byte) (*GlazePavilionMainPanel, error) {
	r := NewReader(payload)
	p := &GlazePavilionMainPanel{}
	var err error
	if p.Season, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read season: %v", ErrInvalidPayload, err)
	}
	if p.Round, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read round: %v", ErrInvalidPayload, err)
	}

	awardCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read get_score_awards len: %v", ErrInvalidPayload, err)
	}
	p.ClaimedScoreIDs = make([]int32, 0, awardCount)
	for i := 0; i < int(awardCount); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read get_score_awards[%d]: %v", ErrInvalidPayload, i, err)
		}
		p.ClaimedScoreIDs = append(p.ClaimedScoreIDs, id)
	}

	taskCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read tasks len: %v", ErrInvalidPayload, err)
	}
	p.ScoreTasks = make([]GlazePavilionScoreTaskProgress, 0, taskCount)
	for i := 0; i < int(taskCount); i++ {
		var st GlazePavilionScoreTaskProgress
		if st.TaskID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read tasks[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if st.Score, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read tasks[%d].score: %v", ErrInvalidPayload, i, err)
		}
		p.ScoreTasks = append(p.ScoreTasks, st)
	}

	dailyRecv, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("%w: read daily_task_receive: %v", ErrInvalidPayload, err)
	}
	p.DailyTaskReceive = dailyRecv == 1

	limRecv, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("%w: read limited_buy_receive: %v", ErrInvalidPayload, err)
	}
	p.LimitedBuyReceive = limRecv == 1

	if p.NowScore, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read now_score: %v", ErrInvalidPayload, err)
	}
	return p, nil
}

// ParseGlazePavilionDailyTaskInfo 解析 799/3 daily_task_info 响应：
// [Array([Int32 daily_task_id, Int32 task_value, Int8 is_get])]
func ParseGlazePavilionDailyTaskInfo(payload []byte) ([]GlazePavilionDailyTaskProgress, error) {
	r := NewReader(payload)
	count, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read daily_task_info len: %v", ErrInvalidPayload, err)
	}
	out := make([]GlazePavilionDailyTaskProgress, 0, count)
	for i := 0; i < int(count); i++ {
		var item GlazePavilionDailyTaskProgress
		if item.DailyTaskID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read daily_task[%d].id: %v", ErrInvalidPayload, i, err)
		}
		if item.TaskValue, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read daily_task[%d].value: %v", ErrInvalidPayload, i, err)
		}
		isGet, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read daily_task[%d].is_get: %v", ErrInvalidPayload, i, err)
		}
		item.IsGet = isGet == 1
		out = append(out, item)
	}
	return out, nil
}

// ParseGlazePavilionLimitedBuyInfo 解析 799/7 limited_buy_info 响应：
// [Int32 charge_ingot, Array([Int32 id, Int32 buy_times])]
func ParseGlazePavilionLimitedBuyInfo(payload []byte) (*GlazePavilionLimitedBuyInfo, error) {
	r := NewReader(payload)
	chargeIngot, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("%w: read charge_ingot: %v", ErrInvalidPayload, err)
	}
	count, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read items_info len: %v", ErrInvalidPayload, err)
	}
	info := &GlazePavilionLimitedBuyInfo{
		ChargeIngot: chargeIngot,
		BuyTimes:    make(map[int32]int32, count),
	}
	for i := 0; i < int(count); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read limited[%d].id: %v", ErrInvalidPayload, i, err)
		}
		times, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read limited[%d].buy_times: %v", ErrInvalidPayload, i, err)
		}
		info.BuyTimes[id] = times
	}
	return info, nil
}

// ParseGlazePavilionResult 解析 799/2、799/4、799/8 的单字节结果码。
func ParseGlazePavilionResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read glaze_pavilion result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
