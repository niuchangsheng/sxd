// Package protocol 提供符灵秘境 (Mod_RuneStoneMission_Base, Module 324 / 0x0144) 协议编解码。
//
// 协议定义对齐官方客户端 Main.swf (2026112001)::com.protocols.Mod_RuneStoneMission_Base、
// com.datas.FuShiData、fu_shi_pve.swf::McFuShiPve 与 2026-12-15 实机验证：
//
//	324/0 (0x01440000) get_info      req=[]       -> [UByte result, Array<[Byte floor, UByte challenge_flag, UByte is_trunk_completed, Byte branch_complete_seq]>]
//	324/1 (0x01440001) enter_mission req=[Short]  -> [UByte result]
//	324/2 (0x01440002) fight         req=[]       -> [UByte result, Array<WarReport>, Byte next_waves, Array<[Int item_id, Int count, UByte is_fu_shi]>, Int cd_overtimestamp]
//
// 玩法说明：
//   - 共 8 章 (floor 1..8)，每章含 1 个主线关卡 (seq=0) + 3 个支线关卡 (seq=1..3)，共 32 关；
//   - 关卡编号公式 (对齐 McFuShiPve.onEnterMissionClick)：
//     主线: (floor-1)*4 + 1；支线 seq (1..3): (floor-1)*4 + 1 + seq；
//   - 每关含 4 波怪物，进入副本 (324/1) 后连续调用 fight (324/2) 直至 next_waves<=0 通关或战败；
//   - 全程免费，零体力零元宝消耗。
package protocol

import (
	"encoding/binary"
	"fmt"
	"sort"
)

// ModuleRuneStoneMission 符灵秘境模块编号 (Mod_RuneStoneMission_Base, 0x0144)。
const ModuleRuneStoneMission uint16 = 324

// 符灵秘境动作编号 (Module 324)。
const (
	// ActionIDRuneStoneMissionGetInfo 查询符灵秘境各章主线/支线进度 (324/0 get_info)。
	ActionIDRuneStoneMissionGetInfo uint32 = 0x01440000
	// ActionIDRuneStoneMissionEnter 进入指定符灵秘境关卡 (324/1 enter_mission)。
	ActionIDRuneStoneMissionEnter uint32 = 0x01440001
	// ActionIDRuneStoneMissionFight 挑战当前符灵秘境波次 (324/2 fight)。
	ActionIDRuneStoneMissionFight uint32 = 0x01440002
)

// 符灵秘境章节挑战状态与布尔常量 (Mod_RuneStoneMission_Base.consts)。
const (
	RuneStoneMissionFlagLock   uint8 = 0 // LOCK: 章节未解锁
	RuneStoneMissionFlagUnlock uint8 = 1 // UNLOCK: 章节已解锁，存在未通关的主线或支线
	RuneStoneMissionFlagEnd    uint8 = 2 // END: 章节主线与 3 条支线已全部通关

	RuneStoneMissionYes uint8 = 3 // YES: 主线已通关
	RuneStoneMissionNo  uint8 = 4 // NO: 主线未通关
)

// 符灵秘境结果码常量 (Mod_RuneStoneMission_Base.consts)。
const (
	RuneStoneMissionResultSuccess          uint8 = 5  // SUCCESS
	RuneStoneMissionResultFunctionUnopen   uint8 = 6  // FUNCTION_UNOPEN: 功能未开启
	RuneStoneMissionResultFunctionNoOpen   uint8 = 7  // FUNCTION_NO_OPEN: 功能未开放
	RuneStoneMissionResultMissionLock      uint8 = 8  // MISSION_LOCK: 副本未解锁
	RuneStoneMissionResultAlreadyComplete  uint8 = 9  // ALREADY_COMPLETE: 已通关
	RuneStoneMissionResultPlayerLevelLimit uint8 = 10 // PLAYER_LEVEL_LIMIT: 玩家等级不足
	RuneStoneMissionResultFailure          uint8 = 11 // FAILURE: 失败
	RuneStoneMissionResultNoEnterMission   uint8 = 12 // NO_ENTER_MISSION: 没有进入副本
	RuneStoneMissionResultTimeCD           uint8 = 13 // TIME_CD: 战斗冷却中
)

// 符灵秘境静态拓扑常量 (对齐 PartnerSoulType.RuneStoneMissionList)。
const (
	RuneStoneMissionPerFloor        int16 = 4 // 每章 1 主线 + 3 支线
	RuneStoneMissionMaxBranchSeq    int8  = 3 // 每章最多 3 个支线 (seq=1..3)
	RuneStoneMissionWavesPerMission int   = 4 // 每关固定 4 波怪物
)

// runeStoneWarResultSchema 对齐 Main.swf (2026112001)::Mod_RuneStoneMission_Base.fight.response[1] 战报数组线格式。
// 符号映射: b=1B, h=2B, i=4B, q=8B, s=2B长度前缀UTF-8字符串, [...]=u16元素数前缀数组。
const runeStoneWarResultSchema = "[bi[is[iissiqqhbiihbbb[i]bbi[ibbh]bhbb[h][h]h[h]h[h][h]hb[i]qbiiibb[ii]b[i]qq[i]i[is]][iissiqqhbiihbbb[i]bbi[ibbh]bhbb[h][h]h[h]h[h][h]hb[i]qbiiibb[ii]b[i]qq[i]i[is]][iissiqqhbiihbbb[i]bbi[ibbh]bhbb[h][h]h[h]h[h][h]hb[i]qbiiibb[ii]b[i]qq[i]i[is]][iissiqqhbiihbbb[i]bbi[ibbh]bhbb[h][h]h[h]h[h][h]hb[i]qbiiibb[ii]b[i]qq[i]i[is]][iissiqqhbiihbbb[i]bbi[ibbh]bhbb[h][h]h[h]h[h][h]hb[i]qbiiibb[ii]b[i]qq[i]i[is]][i][ii]iiihisii[bbb[i]]i[ib]qq[i]b[i][biii[iibii]i]b[i]i[shhb[hi][hb]]i[ii][i]ii[is][biiiiiiii[ii]i][bbb[i]b]][[bs[is][s][iqiq][s][s][s][s][s]s][bbi[s][iqiq]][bbi][bs[h][s][s][h][s][s][h][s]s[h][s][s][h][s]s[i][s][h][h][ih[bh]s[h][s][h][s][h]s[h][s][h]s[i][h][h]iqqbbbibbbbbbbb[is]][is][iqiq][is]][iihb[bhb]s[h][s][s][h][s][s][h][s]s[h][s][s][h][s]s[i][s][h][h]ihiqqqqibbsqb[ih[bh]s[h][s][h][s][h]s[h][s][h]s[i][h][h]iqqbbbibbbbbbbb[is]][is][iqiq][is]iii][iq][is[is][s][s][s][s][s][s]][iqiqiiii][iqiq]]hii]"

// RuneStoneFloorInfo 描述 324/0 get_info 返回的单章进度。
type RuneStoneFloorInfo struct {
	Floor             int8  // 章节编号 (1..8)
	ChallengeFlag     uint8 // 0=LOCK, 1=UNLOCK, 2=END
	IsTrunkCompleted  uint8 // 3=YES(主线已通), 4=NO(主线未通)
	BranchCompleteSeq int8  // 已通关的最高支线序号 (0..3)
}

// IsCleared 返回该章主线与全部支线是否均已通关。
func (f RuneStoneFloorInfo) IsCleared() bool {
	return f.ChallengeFlag == RuneStoneMissionFlagEnd
}

// IsUnlocked 返回该章是否处于已解锁且仍可挑战状态。
func (f RuneStoneFloorInfo) IsUnlocked() bool {
	return f.ChallengeFlag == RuneStoneMissionFlagUnlock
}

// TrunkCompleted 返回该章主线是否已通关。
func (f RuneStoneFloorInfo) TrunkCompleted() bool {
	return f.IsTrunkCompleted == RuneStoneMissionYes
}

// NextMissionID 按客户端 McFuShiPve.onEnterMissionClick 公式计算本章下一个未通关关卡 ID。
func (f RuneStoneFloorInfo) NextMissionID() (int16, bool) {
	if !f.IsUnlocked() || f.Floor <= 0 {
		return 0, false
	}
	base := int16(f.Floor-1) * RuneStoneMissionPerFloor
	if !f.TrunkCompleted() {
		return base + 1, true
	}
	if f.BranchCompleteSeq < 0 || f.BranchCompleteSeq >= RuneStoneMissionMaxBranchSeq {
		return 0, false
	}
	return base + int16(f.BranchCompleteSeq) + 2, true
}

// RuneStoneCandidate 表示一个可尝试挑战的符灵秘境目标关卡。
type RuneStoneCandidate struct {
	Floor     int8
	MissionID int16
	Seq       int8 // 0=主线, 1..3=支线
	IsTrunk   bool
}

// RuneStoneMissionInfo 描述 324/0 get_info 的完整回包。
type RuneStoneMissionInfo struct {
	Result uint8
	Floors []RuneStoneFloorInfo
}

// IsPassAll 返回是否所有已知章节均已通关 (对齐 FuShiData.isPassAll)。
func (info *RuneStoneMissionInfo) IsPassAll() bool {
	if info == nil || len(info.Floors) == 0 {
		return false
	}
	for _, f := range info.Floors {
		if !f.IsCleared() {
			return false
		}
	}
	return true
}

// NextCandidateMissions 按「已解锁未通主线优先（按章号升序），其次已解锁未通支线（按章号升序）」返回候选关卡。
//
// 优先主线的原因：
//   - 通关第 N 章主线即可解锁伙伴附灵轮盘格位及第 N+1 章主线，无需先打完第 N 章全部精英支线；
//   - 若某章支线或主线因战力/等级受阻并加入 skip，仍可继续推进其它已解锁章节。
func (info *RuneStoneMissionInfo) NextCandidateMissions(skip map[int16]bool, playerLevel int32) []RuneStoneCandidate {
	if info == nil || info.Result != RuneStoneMissionResultSuccess {
		return nil
	}
	var trunks, branches []RuneStoneCandidate
	for _, f := range info.Floors {
		mid, ok := f.NextMissionID()
		if !ok || skip[mid] {
			continue
		}
		if !f.TrunkCompleted() {
			if reqLv := RuneStoneMissionRequireLevel(f.Floor); playerLevel > 0 && reqLv > 0 && playerLevel < reqLv {
				continue
			}
			trunks = append(trunks, RuneStoneCandidate{
				Floor:     f.Floor,
				MissionID: mid,
				Seq:       0,
				IsTrunk:   true,
			})
		} else {
			branches = append(branches, RuneStoneCandidate{
				Floor:     f.Floor,
				MissionID: mid,
				Seq:       f.BranchCompleteSeq + 1,
				IsTrunk:   false,
			})
		}
	}
	return append(trunks, branches...)
}

// RuneStoneMissionAward 描述 324/2 fight 结算单条奖励。
type RuneStoneMissionAward struct {
	ItemID  int32
	Count   int32
	IsFuShi uint8
}

// RuneStoneMissionFightResult 描述 324/2 fight 回包解析结果。
type RuneStoneMissionFightResult struct {
	Result          uint8
	HasWarReport    bool
	WinnerID        int32 // >0 表示己方胜利 (通常为玩家 ID)；<=0 表示战败
	HasTail         bool  // 是否成功跳过战报并精确解析尾部字段 (next_waves / award_list / cd_overtimestamp)
	NextWaves       int8  // 下一波次号 (>0 表示还有后续波次；<=0 表示当前关卡已结束)
	Awards          []RuneStoneMissionAward
	CDOverTimestamp int32 // 冷却截止 Unix 秒时间戳
}

// Won 返回本波战斗是否取得胜利。
func (r *RuneStoneMissionFightResult) Won() bool {
	if r == nil || r.Result != RuneStoneMissionResultSuccess {
		return false
	}
	if r.HasWarReport {
		return r.WinnerID > 0
	}
	return true
}

// RuneStoneMissionRequireLevel 返回指定章节主线的等级要求 (对齐 PartnerSoulType.RuneStoneMissionList)。
// 第 1..8 章依次为 191, 196, 201, 206, 211, 216, 221, 226；未知章节返回 0 不做前置拦截。
func RuneStoneMissionRequireLevel(floor int8) int32 {
	if floor >= 1 && floor <= 8 {
		return 186 + 5*int32(floor)
	}
	return 0
}

// RuneStoneMissionName 返回关卡编号的可读中文名（如 "第1章主线" / "第2章支线(1)"）。
func RuneStoneMissionName(missionID int16) string {
	if missionID <= 0 {
		return fmt.Sprintf("未知关卡(%d)", missionID)
	}
	floor := (missionID-1)/RuneStoneMissionPerFloor + 1
	seq := (missionID - 1) % RuneStoneMissionPerFloor
	if seq == 0 {
		return fmt.Sprintf("第%d章主线", floor)
	}
	return fmt.Sprintf("第%d章支线(%d)", floor, seq)
}

// BuildRuneStoneMissionGetInfoPacket 构造 324/0 get_info 查询封包（空参数，PrevAct 由会话层自动补齐）。
func BuildRuneStoneMissionGetInfoPacket() *Packet {
	return NewPacket(ActionIDRuneStoneMissionGetInfo, nil)
}

// BuildRuneStoneMissionEnterPacket 构造 324/1 enter_mission 进入关卡封包：[Short mission_id]。
func BuildRuneStoneMissionEnterPacket(missionID int16) *Packet {
	w := NewWriter()
	w.WriteInt16(missionID)
	return NewPacket(ActionIDRuneStoneMissionEnter, w.Bytes())
}

// BuildRuneStoneMissionFightPacket 构造 324/2 fight 波次战斗封包（空参数，PrevAct 由会话层自动补齐）。
func BuildRuneStoneMissionFightPacket() *Packet {
	return NewPacket(ActionIDRuneStoneMissionFight, nil)
}

// ParseRuneStoneMissionInfo 解析 324/0 get_info 回包。
func ParseRuneStoneMissionInfo(payload []byte) (*RuneStoneMissionInfo, error) {
	r := NewReader(payload)
	result, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read rune stone mission get_info result: %v", ErrInvalidPayload, err)
	}
	info := &RuneStoneMissionInfo{Result: result}
	if result != RuneStoneMissionResultSuccess {
		return info, nil
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read rune stone mission floor count: %v", ErrInvalidPayload, err)
	}
	info.Floors = make([]RuneStoneFloorInfo, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		floor, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read floor[%d]: %v", ErrInvalidPayload, i, err)
		}
		flag, err := r.ReadUint8()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read challenge_flag[%d]: %v", ErrInvalidPayload, i, err)
		}
		trunkDone, err := r.ReadUint8()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read is_trunk_completed[%d]: %v", ErrInvalidPayload, i, err)
		}
		branchSeq, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read branch_complete_seq[%d]: %v", ErrInvalidPayload, i, err)
		}
		info.Floors = append(info.Floors, RuneStoneFloorInfo{
			Floor:             floor,
			ChallengeFlag:     flag,
			IsTrunkCompleted:  trunkDone,
			BranchCompleteSeq: branchSeq,
		})
	}
	sort.Slice(info.Floors, func(i, j int) bool {
		return info.Floors[i].Floor < info.Floors[j].Floor
	})
	return info, nil
}

// ParseRuneStoneMissionEnterResult 解析 324/1 enter_mission 回包。
func ParseRuneStoneMissionEnterResult(payload []byte) (uint8, error) {
	if len(payload) < 1 {
		return 0, fmt.Errorf("%w: rune stone enter_mission payload is empty", ErrInvalidPayload)
	}
	return payload[0], nil
}

// ParseRuneStoneMissionFightResult 解析 324/2 fight 回包。
//
// 线格式: [UByte result, Array<WarReport>, Byte next_waves, Array<[Int item_id, Int count, UByte is_fu_shi]>, Int cd_overtimestamp]。
// 总是提取首字节 result 以及非空战报头部的 WinnerID；并尝试按精确 schema 跳过战报读取尾部字段。
// 若未来客户端版本变更战报内部字段导致跳过未精确对齐，不中断返回，保留 Result/WinnerID 并将 HasTail 置为 false。
func ParseRuneStoneMissionFightResult(payload []byte) (*RuneStoneMissionFightResult, error) {
	if len(payload) == 0 {
		return nil, fmt.Errorf("%w: rune stone fight payload is empty", ErrInvalidPayload)
	}
	res := &RuneStoneMissionFightResult{Result: payload[0]}
	if len(payload) >= 8 {
		battleCount := binary.BigEndian.Uint16(payload[1:3])
		if battleCount > 0 {
			res.HasWarReport = true
			res.WinnerID = int32(binary.BigEndian.Uint32(payload[4:8]))
		}
	}

	// 尝试按精确 schema 跳过 war_result 并读取尾部 next_waves / award_list / cd_overtimestamp。
	r := NewReader(payload[1:])
	if err := skipWireSchema(r, runeStoneWarResultSchema); err == nil {
		nextWaves, err1 := r.ReadInt8()
		awardCnt, err2 := r.ReadUint16()
		if err1 == nil && err2 == nil && r.Remaining() == int(awardCnt)*9+4 {
			awards := make([]RuneStoneMissionAward, 0, awardCnt)
			ok := true
			for i := 0; i < int(awardCnt); i++ {
				itemID, e1 := r.ReadInt32()
				count, e2 := r.ReadInt32()
				isFuShi, e3 := r.ReadUint8()
				if e1 != nil || e2 != nil || e3 != nil {
					ok = false
					break
				}
				awards = append(awards, RuneStoneMissionAward{
					ItemID:  itemID,
					Count:   count,
					IsFuShi: isFuShi,
				})
			}
			if ok {
				if cdTS, err3 := r.ReadInt32(); err3 == nil && r.Remaining() == 0 {
					res.HasTail = true
					res.NextWaves = nextWaves
					res.Awards = awards
					res.CDOverTimestamp = cdTS
				}
			}
		}
	}
	return res, nil
}

// skipWireSchema 按紧凑线格式描述符跳过一段结构体/数组序列。
func skipWireSchema(r *Reader, schema string) error {
	for i := 0; i < len(schema); {
		switch schema[i] {
		case 'b':
			if _, err := r.ReadUint8(); err != nil {
				return err
			}
			i++
		case 'h':
			if _, err := r.ReadUint16(); err != nil {
				return err
			}
			i++
		case 'i':
			if _, err := r.ReadInt32(); err != nil {
				return err
			}
			i++
		case 'q':
			if _, err := r.ReadInt64(); err != nil {
				return err
			}
			i++
		case 's':
			if _, err := r.ReadString(); err != nil {
				return err
			}
			i++
		case '[':
			depth := 1
			j := i + 1
			for j < len(schema) && depth > 0 {
				if schema[j] == '[' {
					depth++
				} else if schema[j] == ']' {
					depth--
				}
				j++
			}
			if depth != 0 {
				return fmt.Errorf("%w: unbalanced wire schema at %d", ErrInvalidPayload, i)
			}
			sub := schema[i+1 : j-1]
			cnt, err := r.ReadUint16()
			if err != nil {
				return err
			}
			for k := 0; k < int(cnt); k++ {
				if err := skipWireSchema(r, sub); err != nil {
					return err
				}
			}
			i = j
		default:
			return fmt.Errorf("%w: unknown wire schema token %q", ErrInvalidPayload, schema[i])
		}
	}
	return nil
}

// RuneStoneMissionResultText 返回符灵秘境结果码的中文语义文本。
func RuneStoneMissionResultText(result uint8) string {
	switch result {
	case RuneStoneMissionResultSuccess:
		return "成功"
	case RuneStoneMissionResultFunctionUnopen:
		return "功能未开启"
	case RuneStoneMissionResultFunctionNoOpen:
		return "功能未开放"
	case RuneStoneMissionResultMissionLock:
		return "副本未解锁"
	case RuneStoneMissionResultAlreadyComplete:
		return "已通关"
	case RuneStoneMissionResultPlayerLevelLimit:
		return "玩家等级不足"
	case RuneStoneMissionResultFailure:
		return "失败"
	case RuneStoneMissionResultNoEnterMission:
		return "没有进入副本"
	case RuneStoneMissionResultTimeCD:
		return "战斗冷却"
	default:
		return fmt.Sprintf("未知结果码(%d)", result)
	}
}
