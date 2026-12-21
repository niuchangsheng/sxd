// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「周年签到 / 新年签到」协议 (Mod_NewYearSignIn_Base, Module 603 / 0x025B，活动 ID 248)。
// 依据官方 Main.swf 反编译的 com.protocols.Mod_NewYearSignIn_Base、com.datas.NewYearSignInData、
// com.views.new_year_sign_in.* 与 com.assist.server.NewYearSignInType：
//   - 走主服连接 (SOCKETCOMMON = 0)；
//   - get_player_sign_in_info   Act 1 -> 0x025B0001  查询活动状态、是否已开启、4 档已选奖励、已签日期、累签奖励与累签碎片
//   - get_sign_in_award         Act 2 -> 0x025B0002  [Byte award_type(1~4)] 查询对应档位的服务端实时可选道具池
//   - choose_sign_in_award      Act 3 -> 0x025B0003  [Byte award_type(1~4), Int item_id] 设置某档位奖励（开启前可反复改）
//   - start_sign_in             Act 4 -> 0x025B0004  确认锁定 4 档奖励并开启签到（强不可逆）
//   - player_sign_in            Act 5 -> 0x025B0005  每日免费签到
//   - get_total_signed_in_award Act 7 -> 0x025B0007  [Int award_times_id] 领取累签里程碑奖励
//   - choose_scrap_award        Act 8 -> 0x025B0008  [Int scrap_item_id] 选定累签伙伴碎片（强不可逆）
//   - player_repair_sign_in     Act 6 -> 0x025B0006  元宝补签，严守 0 元宝红线，本包不提供也不调用。
package protocol

import (
	"fmt"
	"time"
)

const (
	// ModuleNewYearSignIn 周年签到 / 新年签到模块编号 (0x025B)
	ModuleNewYearSignIn uint16 = 603

	// ActionIDNewYearSignInInfo 查询周年签到面板信息 (603/1 -> 0x025B0001)
	ActionIDNewYearSignInInfo uint32 = 0x025B0001
	// ActionIDNewYearSignInGetAward 查询指定档位的可选道具列表 (603/2 -> 0x025B0002)
	ActionIDNewYearSignInGetAward uint32 = 0x025B0002
	// ActionIDNewYearSignInChooseAward 设置指定档位奖励 (603/3 -> 0x025B0003)
	ActionIDNewYearSignInChooseAward uint32 = 0x025B0003
	// ActionIDNewYearSignInStart 确认锁定 4 档并开启签到 (603/4 -> 0x025B0004)
	ActionIDNewYearSignInStart uint32 = 0x025B0004
	// ActionIDNewYearSignInSignIn 每日免费签到 (603/5 -> 0x025B0005)
	ActionIDNewYearSignInSignIn uint32 = 0x025B0005
	// ActionIDNewYearSignInGetTotalAward 领取累签里程碑奖励 (603/7 -> 0x025B0007)
	ActionIDNewYearSignInGetTotalAward uint32 = 0x025B0007
	// ActionIDNewYearSignInChooseScrapAward 选定累签伙伴碎片 (603/8 -> 0x025B0008)
	ActionIDNewYearSignInChooseScrapAward uint32 = 0x025B0008
)

// Mod_NewYearSignIn_Base 结果码常量。
const (
	NewYearSignInResultSuccess     uint8 = 0
	NewYearSignInResultFaild       uint8 = 1
	NewYearSignInResultHadSignedIn uint8 = 2
	NewYearSignInResultPackFull    uint8 = 3
	NewYearSignInResultFailed      uint8 = 4
	NewYearSignInResultNoIngot     uint8 = 5
)

// 4 个自选档位编号 (NewYearSignInType.SignInAwardType)。
const (
	NewYearSignInTierTop    int8 = 1 // 顶级奖励 (5 次)
	NewYearSignInTierHigh   int8 = 2 // 高级奖励 (10 次)
	NewYearSignInTierMid    int8 = 3 // 中级奖励 (15 次)
	NewYearSignInTierLow    int8 = 4 // 初级奖励 (20 次)
	NewYearSignInTierRandom int8 = 5 // 随机奖励 (40 次，系统固定无需设置)
)

// NewYearSignInSelectableTiers 返回开启前需要设置的 4 个自选档位编号（固定顺序 1~4）。
var NewYearSignInSelectableTiers = []int8{
	NewYearSignInTierTop,
	NewYearSignInTierHigh,
	NewYearSignInTierMid,
	NewYearSignInTierLow,
}

// NewYearSignInTierMeta 描述档位元数据。
type NewYearSignInTierMeta struct {
	AwardType  int8
	Name       string
	AwardTimes int32
}

// NewYearSignInTierInfo 返回档位名称与活动期总抽取次数。
func NewYearSignInTierInfo(awardType int8) NewYearSignInTierMeta {
	switch awardType {
	case NewYearSignInTierTop:
		return NewYearSignInTierMeta{AwardType: 1, Name: "顶级奖励", AwardTimes: 5}
	case NewYearSignInTierHigh:
		return NewYearSignInTierMeta{AwardType: 2, Name: "高级奖励", AwardTimes: 10}
	case NewYearSignInTierMid:
		return NewYearSignInTierMeta{AwardType: 3, Name: "中级奖励", AwardTimes: 15}
	case NewYearSignInTierLow:
		return NewYearSignInTierMeta{AwardType: 4, Name: "初级奖励", AwardTimes: 20}
	case NewYearSignInTierRandom:
		return NewYearSignInTierMeta{AwardType: 5, Name: "随机奖励", AwardTimes: 40}
	default:
		return NewYearSignInTierMeta{AwardType: awardType, Name: fmt.Sprintf("档位#%d", awardType)}
	}
}

// NewYearSignInResultDesc 返回结果码的可读中文说明。
func NewYearSignInResultDesc(code uint8) string {
	switch code {
	case NewYearSignInResultSuccess:
		return "成功"
	case NewYearSignInResultFaild, NewYearSignInResultFailed:
		return "失败"
	case NewYearSignInResultHadSignedIn:
		return "今日已签到"
	case NewYearSignInResultPackFull:
		return "背包已满"
	case NewYearSignInResultNoIngot:
		return "元宝不足"
	default:
		return fmt.Sprintf("未知状态(%d)", code)
	}
}

// NewYearSignInAwardItem 表示单条道具奖励 [Int item_id, Int item_num]。
type NewYearSignInAwardItem struct {
	ItemID  int32
	ItemNum int32
}

// NewYearSignInDayRecord 表示单日签到记录 [Int signed_in_date, [Int item_id, Int item_num]]。
type NewYearSignInDayRecord struct {
	SignedInDate int32
	Awards       []NewYearSignInAwardItem
}

// NewYearSignInChosenSlot 表示 4 档自选奖励中的单档状态
// [Byte award_type, Int award_item_id, Int now_award_num, Int total_award_num]。
type NewYearSignInChosenSlot struct {
	AwardType     int8
	AwardItemID   int32
	NowAwardNum   int32
	TotalAwardNum int32
}

// NewYearSignInTotalAward 表示累签里程碑奖励条目
// [Int award_times_id, Int sign_times, [Int item_id, Int item_num], Byte is_get]。
type NewYearSignInTotalAward struct {
	AwardTimesID int32
	SignTimes    int32
	Awards       []NewYearSignInAwardItem
	IsGet        int8
}

// NewYearSignInScrapOption 表示可选的累签伙伴碎片条目
// [Int scrap_item_id, Int role_id, Int num, Int limit_num, Byte is_have_role]。
type NewYearSignInScrapOption struct {
	ScrapItemID int32
	RoleID      int32
	Num         int32
	LimitNum    int32
	IsHaveRole  int8
}

// NewYearSignInInfo 表示周年签到主面板响应 (603/1)。
type NewYearSignInInfo struct {
	IsChooseAward      int8
	IsStarted          bool
	SignedInDays       []NewYearSignInDayRecord
	ChooseAwardList    []NewYearSignInChosenSlot
	TotalSignedInCount int8
	RepairSignInCount  int8
	TotalAwards        []NewYearSignInTotalAward
	ChooseScrapList    []NewYearSignInScrapOption
	ChooseScrapItemID  int32
}

// SlotByType 返回指定档位 (1~4) 的当前状态。
func (info *NewYearSignInInfo) SlotByType(awardType int8) (NewYearSignInChosenSlot, bool) {
	if info == nil {
		return NewYearSignInChosenSlot{}, false
	}
	for _, s := range info.ChooseAwardList {
		if s.AwardType == awardType {
			return s, true
		}
	}
	return NewYearSignInChosenSlot{}, false
}

// ChosenSlotCount 返回 4 个自选档位 (1~4) 中已选定道具的数量。
func (info *NewYearSignInInfo) ChosenSlotCount() int {
	cnt := 0
	for _, t := range NewYearSignInSelectableTiers {
		if s, ok := info.SlotByType(t); ok && s.AwardItemID > 0 {
			cnt++
		}
	}
	return cnt
}

// TodaySignedRecord 判断主面板 signed_in_data_list 中是否已包含今日 (东八区/本地日期) 签到记录。
// 服务端对当日已签过的角色再次发送 603/5 时可能静默丢包，前置判断可避免无谓等待超时。
func (info *NewYearSignInInfo) TodaySignedRecord(now time.Time) (NewYearSignInDayRecord, bool) {
	if info == nil || len(info.SignedInDays) == 0 {
		return NewYearSignInDayRecord{}, false
	}
	tz := time.FixedZone("CST", 8*3600)
	nowCST := now.In(tz)
	y1, m1, d1 := nowCST.Date()
	todayInt := int32(y1*10000 + int(m1)*100 + d1)
	for _, rec := range info.SignedInDays {
		if rec.SignedInDate == todayInt {
			return rec, true
		}
		if rec.SignedInDate > 1_000_000_000 {
			ry, rm, rd := time.Unix(int64(rec.SignedInDate), 0).In(tz).Date()
			if ry == y1 && rm == m1 && rd == d1 {
				return rec, true
			}
		}
	}
	return NewYearSignInDayRecord{}, false
}

// NeedsScrapSelection 返回是否尚需先选定累签伙伴碎片。
func (info *NewYearSignInInfo) NeedsScrapSelection() bool {
	return info != nil && len(info.ChooseScrapList) > 0 && info.ChooseScrapItemID <= 0
}

// NewYearSignInCandidate 表示某档位的可选道具候选项 [Int award_item_id, Int total_award_num]。
type NewYearSignInCandidate struct {
	AwardItemID   int32
	TotalAwardNum int32
}

// NewYearSignInActionResult 表示每日签到 (603/5) 响应。
type NewYearSignInActionResult struct {
	Result       uint8
	SignedInDate int32
	Awards       []NewYearSignInAwardItem
}

// BuildNewYearSignInInfoPacket 构造查询周年签到主面板封包 (603/1)。
func BuildNewYearSignInInfoPacket() *Packet {
	return NewPacket(ActionIDNewYearSignInInfo, nil)
}

// ParseNewYearSignInInfo 解析周年签到主面板回包 (603/1)。
func ParseNewYearSignInInfo(payload []byte) (*NewYearSignInInfo, error) {
	r := NewReader(payload)
	info := &NewYearSignInInfo{}
	var err error

	if info.IsChooseAward, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read is_choose_award: %v", ErrInvalidPayload, err)
	}
	info.IsStarted = info.IsChooseAward != 0

	// signed_in_data_list: [[Int signed_in_date, [[Int item_id, Int item_num]]]]
	signedCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read signed_in_data_list len: %v", ErrInvalidPayload, err)
	}
	info.SignedInDays = make([]NewYearSignInDayRecord, 0, signedCount)
	for i := 0; i < int(signedCount); i++ {
		var rec NewYearSignInDayRecord
		if rec.SignedInDate, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read signed_in[%d].date: %v", ErrInvalidPayload, i, err)
		}
		awCnt, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: read signed_in[%d].awards len: %v", ErrInvalidPayload, i, err)
		}
		rec.Awards = make([]NewYearSignInAwardItem, 0, awCnt)
		for j := 0; j < int(awCnt); j++ {
			var aw NewYearSignInAwardItem
			if aw.ItemID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: read signed_in[%d].award[%d].item_id: %v", ErrInvalidPayload, i, j, err)
			}
			if aw.ItemNum, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: read signed_in[%d].award[%d].item_num: %v", ErrInvalidPayload, i, j, err)
			}
			rec.Awards = append(rec.Awards, aw)
		}
		info.SignedInDays = append(info.SignedInDays, rec)
	}

	// choose_award_list: [[Byte award_type, Int award_item_id, Int now_award_num, Int total_award_num]]
	chooseCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read choose_award_list len: %v", ErrInvalidPayload, err)
	}
	info.ChooseAwardList = make([]NewYearSignInChosenSlot, 0, chooseCount)
	for i := 0; i < int(chooseCount); i++ {
		var slot NewYearSignInChosenSlot
		if slot.AwardType, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read choose[%d].award_type: %v", ErrInvalidPayload, i, err)
		}
		if slot.AwardItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read choose[%d].award_item_id: %v", ErrInvalidPayload, i, err)
		}
		if slot.NowAwardNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read choose[%d].now_award_num: %v", ErrInvalidPayload, i, err)
		}
		if slot.TotalAwardNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read choose[%d].total_award_num: %v", ErrInvalidPayload, i, err)
		}
		info.ChooseAwardList = append(info.ChooseAwardList, slot)
	}

	if info.TotalSignedInCount, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read total_signed_in_count: %v", ErrInvalidPayload, err)
	}
	if info.RepairSignInCount, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("%w: read repair_sign_in_count: %v", ErrInvalidPayload, err)
	}

	// total_signed_in_award_list: [[Int award_times_id, Int sign_times, [[Int item_id, Int item_num]], Byte is_get]]
	totalAwardCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read total_signed_in_award_list len: %v", ErrInvalidPayload, err)
	}
	info.TotalAwards = make([]NewYearSignInTotalAward, 0, totalAwardCnt)
	for i := 0; i < int(totalAwardCnt); i++ {
		var ta NewYearSignInTotalAward
		if ta.AwardTimesID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read total_award[%d].award_times_id: %v", ErrInvalidPayload, i, err)
		}
		if ta.SignTimes, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read total_award[%d].sign_times: %v", ErrInvalidPayload, i, err)
		}
		awCnt, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: read total_award[%d].awards len: %v", ErrInvalidPayload, i, err)
		}
		ta.Awards = make([]NewYearSignInAwardItem, 0, awCnt)
		for j := 0; j < int(awCnt); j++ {
			var aw NewYearSignInAwardItem
			if aw.ItemID, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: read total_award[%d].award[%d].item_id: %v", ErrInvalidPayload, i, j, err)
			}
			if aw.ItemNum, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("%w: read total_award[%d].award[%d].item_num: %v", ErrInvalidPayload, i, j, err)
			}
			ta.Awards = append(ta.Awards, aw)
		}
		if ta.IsGet, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read total_award[%d].is_get: %v", ErrInvalidPayload, i, err)
		}
		info.TotalAwards = append(info.TotalAwards, ta)
	}

	// choose_scrap_list: [[Int scrap_item_id, Int role_id, Int num, Int limit_num, Byte is_have_role]]
	scrapCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read choose_scrap_list len: %v", ErrInvalidPayload, err)
	}
	info.ChooseScrapList = make([]NewYearSignInScrapOption, 0, scrapCnt)
	for i := 0; i < int(scrapCnt); i++ {
		var sc NewYearSignInScrapOption
		if sc.ScrapItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read scrap[%d].scrap_item_id: %v", ErrInvalidPayload, i, err)
		}
		if sc.RoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read scrap[%d].role_id: %v", ErrInvalidPayload, i, err)
		}
		if sc.Num, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read scrap[%d].num: %v", ErrInvalidPayload, i, err)
		}
		if sc.LimitNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read scrap[%d].limit_num: %v", ErrInvalidPayload, i, err)
		}
		if sc.IsHaveRole, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read scrap[%d].is_have_role: %v", ErrInvalidPayload, i, err)
		}
		info.ChooseScrapList = append(info.ChooseScrapList, sc)
	}

	if info.ChooseScrapItemID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read choose_scrap_item_id: %v", ErrInvalidPayload, err)
	}
	return info, nil
}

// BuildNewYearSignInGetAwardPacket 构造查询指定档位可选奖励池封包 (603/2)。
func BuildNewYearSignInGetAwardPacket(awardType int8) *Packet {
	w := NewWriter()
	w.WriteInt8(awardType)
	return NewPacket(ActionIDNewYearSignInGetAward, w.Bytes())
}

// ParseNewYearSignInCandidates 解析某档位的可选道具列表回包 (603/2)。
func ParseNewYearSignInCandidates(payload []byte) ([]NewYearSignInCandidate, error) {
	r := NewReader(payload)
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read candidate count: %v", ErrInvalidPayload, err)
	}
	out := make([]NewYearSignInCandidate, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var c NewYearSignInCandidate
		if c.AwardItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read candidate[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if c.TotalAwardNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read candidate[%d].total_num: %v", ErrInvalidPayload, i, err)
		}
		out = append(out, c)
	}
	return out, nil
}

// BuildNewYearSignInChooseAwardPacket 构造设置某档位自选奖励封包 (603/3)。
// 请求结构: [Byte award_type, Int award_item_id]。
func BuildNewYearSignInChooseAwardPacket(awardType int8, itemID int32) *Packet {
	w := NewWriter()
	w.WriteInt8(awardType)
	w.WriteInt32(itemID)
	return NewPacket(ActionIDNewYearSignInChooseAward, w.Bytes())
}

// BuildNewYearSignInStartPacket 构造确认开启周年签到封包 (603/4)。
func BuildNewYearSignInStartPacket() *Packet {
	return NewPacket(ActionIDNewYearSignInStart, nil)
}

// BuildNewYearSignInSignInPacket 构造每日免费签到封包 (603/5)。
func BuildNewYearSignInSignInPacket() *Packet {
	return NewPacket(ActionIDNewYearSignInSignIn, nil)
}

// BuildNewYearSignInGetTotalAwardPacket 构造领取累签里程碑奖励封包 (603/7)。
func BuildNewYearSignInGetTotalAwardPacket(awardTimesID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(awardTimesID)
	return NewPacket(ActionIDNewYearSignInGetTotalAward, w.Bytes())
}

// BuildNewYearSignInChooseScrapAwardPacket 构造选定累签伙伴碎片封包 (603/8)。
func BuildNewYearSignInChooseScrapAwardPacket(scrapItemID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(scrapItemID)
	return NewPacket(ActionIDNewYearSignInChooseScrapAward, w.Bytes())
}

// ParseNewYearSignInResultCode 解析单字节结果码回包 (603/3, 603/4, 603/7, 603/8)。
func ParseNewYearSignInResultCode(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read result code: %v", ErrInvalidPayload, err)
	}
	return code, nil
}

// ParseNewYearSignInActionResult 解析每日签到回包 (603/5)。
// 回包结构: [UByte result, Int signed_in_date, [[Int item_id, Int item_num]]]。
func ParseNewYearSignInActionResult(payload []byte) (*NewYearSignInActionResult, error) {
	r := NewReader(payload)
	res := &NewYearSignInActionResult{}
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: read sign_in result: %v", ErrInvalidPayload, err)
	}
	if r.Remaining() == 0 {
		return res, nil
	}
	if res.SignedInDate, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read signed_in_date: %v", ErrInvalidPayload, err)
	}
	if r.Remaining() == 0 {
		return res, nil
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read sign_in awards len: %v", ErrInvalidPayload, err)
	}
	res.Awards = make([]NewYearSignInAwardItem, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var aw NewYearSignInAwardItem
		if aw.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read sign_in award[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if aw.ItemNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read sign_in award[%d].item_num: %v", ErrInvalidPayload, i, err)
		}
		res.Awards = append(res.Awards, aw)
	}
	return res, nil
}
