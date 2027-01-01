// Package protocol 提供灵域猎妖 (Mod_SoulHunt_Base, Module 669 / 0x29D) 协议。
//
// 抓包基准: /tmp/henduo.pcapng（2026-11-14，qq s0）。
//
//	0 get_activity_state  [Int]
//	1 main_panel          [UByte result, Int×8, [Int,Int], Int×3]
//	3 challenge_panel     [Int step] → 关卡信息
//	5 start_challenge     [Int step] → 战报
//
// 所有请求尾部带 4 字节 PrevAct。
package protocol

import "fmt"

const (
	// ActionIDSoulHuntActivityState 活动状态 (669/0)
	ActionIDSoulHuntActivityState uint32 = 0x029D0000
	// ActionIDSoulHuntMainPanel 主面板 (669/1)
	ActionIDSoulHuntMainPanel uint32 = 0x029D0001
	// ActionIDSoulHuntChallengePanel 关卡面板 (669/3)
	ActionIDSoulHuntChallengePanel uint32 = 0x029D0003
	// ActionIDSoulHuntStartChallenge 发起挑战 (669/5)
	ActionIDSoulHuntStartChallenge uint32 = 0x029D0005
	// ActionIDSoulHuntSkillPanel 化身赋能面板 (669/6)
	ActionIDSoulHuntSkillPanel uint32 = 0x029D0006
	// ActionIDSoulHuntSkillUpgrade 化身赋能批量升级 (669/7)
	ActionIDSoulHuntSkillUpgrade uint32 = 0x029D0007
	// ActionIDSoulHuntTaskPanel 灵域猎场挑战任务面板 (669/9)
	ActionIDSoulHuntTaskPanel uint32 = 0x029D0009
	// ActionIDSoulHuntGetTaskAward 领取灵域猎场挑战奖励 (669/10)
	ActionIDSoulHuntGetTaskAward uint32 = 0x029D000A
	// ActionIDSoulHuntViewAutoFightResult 结算自动猎妖结果 (669/15)
	ActionIDSoulHuntViewAutoFightResult uint32 = 0x029D000F

	// ActionIDSoulHuntBlessMainPanel 灵域福赠主面板 (Mod_SoulHuntBlessGift_Base 672/0)
	ActionIDSoulHuntBlessMainPanel uint32 = 0x02A00000
	// ActionIDSoulHuntBlessGetAward 领取灵域福赠奖励 (Mod_SoulHuntBlessGift_Base 672/2)
	ActionIDSoulHuntBlessGetAward uint32 = 0x02A00002
)

// SoulHunt 结果码。
const (
	SoulHuntSuccess         uint8 = 0
	SoulHuntFuncNotOpen     uint8 = 1
	SoulHuntFailed          uint8 = 2
	SoulHuntCantChallenge   uint8 = 3
	SoulHuntNoIngot         uint8 = 4
	SoulHuntNoChallengeTime uint8 = 5
	SoulHuntIsFighting      uint8 = 6
	SoulHuntNoPotential     uint8 = 7
	SoulHuntUpLevelLimit    uint8 = 8
)

// SoulHuntMainPanel 表示灵域猎妖主面板关键字段。
type SoulHuntMainPanel struct {
	Result uint8
	// Values 面板的前 8 个整型字段；抓包中第 2 个字段为当前关卡 (cur_step)。
	Values [8]int32
	// StepPairs 关卡列表 [Int,Int]（对应客户端 step_list）。
	StepPairs [][2]int32
	// Tail 列表之后的 3 个 Int，用于确认 is_can_challenge / 活动时间等字段。
	Tail [3]int32
}

// CurrentStep 返回当前关卡编号。
func (p *SoulHuntMainPanel) CurrentStep() int32 {
	return p.Values[1]
}

// PhantomLevel 返回化身等级（SoulHuntData.main_panel 第 4 个整型字段 phantom_level）。
func (p *SoulHuntMainPanel) PhantomLevel() int32 {
	return p.Values[3]
}

func soulHuntPrevPacket(actionID uint32, prefix []byte) *Packet {
	payload := make([]byte, 0, len(prefix)+4)
	payload = append(payload, prefix...)
	payload = append(payload, 0, 0, 0, 0)
	pkt := NewPacket(actionID, payload)
	pkt.HasPrevAct = true
	return pkt
}

// BuildSoulHuntActivityStatePacket 构造活动状态查询 (669/0)。
func BuildSoulHuntActivityStatePacket() *Packet {
	return soulHuntPrevPacket(ActionIDSoulHuntActivityState, nil)
}

// BuildSoulHuntMainPanelPacket 构造主面板查询 (669/1)。
func BuildSoulHuntMainPanelPacket() *Packet {
	return soulHuntPrevPacket(ActionIDSoulHuntMainPanel, nil)
}

// BuildSoulHuntChallengePanelPacket 构造关卡面板查询 (669/3)。
func BuildSoulHuntChallengePanelPacket(step int32) *Packet {
	w := NewWriter()
	w.WriteInt32(step)
	return soulHuntPrevPacket(ActionIDSoulHuntChallengePanel, w.Bytes())
}

// BuildSoulHuntStartChallengePacket 构造挑战请求 (669/5)。
func BuildSoulHuntStartChallengePacket(step int32) *Packet {
	w := NewWriter()
	w.WriteInt32(step)
	return soulHuntPrevPacket(ActionIDSoulHuntStartChallenge, w.Bytes())
}

// ParseSoulHuntMainPanel 解析 669/1 主面板。
func ParseSoulHuntMainPanel(payload []byte) (*SoulHuntMainPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &SoulHuntMainPanel{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt result: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < len(out.Values); i++ {
		if out.Values[i], err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: soul hunt value[%d]: %v", ErrInvalidPayload, i, err)
		}
	}
	if n, e := r.ReadUint16(); e == nil {
		for i := 0; i < int(n); i++ {
			var pair [2]int32
			if pair[0], e = r.ReadInt32(); e != nil {
				break
			}
			if pair[1], e = r.ReadInt32(); e != nil {
				break
			}
			out.StepPairs = append(out.StepPairs, pair)
		}
	}
	for i := range out.Tail {
		if out.Tail[i], err = r.ReadInt32(); err != nil {
			break
		}
	}
	return out, nil
}

// ParseSoulHuntResult 解析单字节结果码。
func ParseSoulHuntResult(payload []byte) (uint8, error) {
	if len(payload) == 0 {
		return 0, fmt.Errorf("%w: empty soul hunt result", ErrInvalidPayload)
	}
	return payload[0], nil
}

// SoulHuntResultText 返回灵域猎妖结果码文本。
func SoulHuntResultText(code uint8) string {
	switch code {
	case SoulHuntSuccess:
		return "成功"
	case SoulHuntFuncNotOpen:
		return "功能未开放"
	case SoulHuntFailed:
		return "失败"
	case SoulHuntCantChallenge:
		return "无法挑战"
	case SoulHuntNoIngot:
		return "元宝不足"
	case SoulHuntNoChallengeTime:
		return "挑战次数不足"
	case SoulHuntIsFighting:
		return "正在战斗中"
	case SoulHuntNoPotential:
		return "潜力不足"
	case SoulHuntUpLevelLimit:
		return "升级上限"
	default:
		return "未知结果码"
	}
}

// BuildSoulHuntMainPanelResultPacket 构造主面板回包，供离线 mock 与单测使用。
func BuildSoulHuntMainPanelResultPacket(result uint8, values [8]int32) *Packet {
	w := NewWriter()
	w.WriteUint8(result)
	for _, v := range values {
		w.WriteInt32(v)
	}
	w.WriteUint16(0)
	w.WriteInt32(0)
	w.WriteInt32(0)
	w.WriteInt32(0)
	return NewPacket(ActionIDSoulHuntMainPanel, w.Bytes())
}

// SoulHuntBlessGift 结果码 (Mod_SoulHuntBlessGift_Base, Module 672)。
const (
	SoulHuntBlessSuccess              uint8 = 0
	SoulHuntBlessFailed               uint8 = 1
	SoulHuntBlessNoEnoughIngot        uint8 = 2
	SoulHuntBlessNoEnoughChargeIngot  uint8 = 3
	SoulHuntBlessItemPackFull         uint8 = 4
)

// SoulHuntSkillMeta 描述化身赋能属性配置（官方 Main.swf SoulHuntType.SoulHuntSkill）。
type SoulHuntSkillMeta struct {
	ID          int32
	Name        string
	UnlockLevel int32
	TopLevel    int32
	Potential   int32
}

// SoulHuntSkills 汇总官方全部 15 项化身赋能属性。
var SoulHuntSkills = []SoulHuntSkillMeta{
	{ID: 8, Name: "觉醒效果", UnlockLevel: 10, TopLevel: 1, Potential: 0},
	{ID: 11, Name: "天缘效果", UnlockLevel: 20, TopLevel: 1, Potential: 0},
	{ID: 12, Name: "法阵效果", UnlockLevel: 22, TopLevel: 1, Potential: 0},
	{ID: 6, Name: "龙珠效果", UnlockLevel: 4, TopLevel: 10, Potential: 2},
	{ID: 10, Name: "法宝效果", UnlockLevel: 16, TopLevel: 5, Potential: 2},
	{ID: 18, Name: "幻兽技能", UnlockLevel: 15, TopLevel: 4, Potential: 5},
	{ID: 19, Name: "兵法阵型", UnlockLevel: 18, TopLevel: 5, Potential: 3},
	{ID: 13, Name: "气势恢复", UnlockLevel: 24, TopLevel: 10, Potential: 2},
	{ID: 14, Name: "反伤减免", UnlockLevel: 26, TopLevel: 10, Potential: 4},
	{ID: 15, Name: "忽视防御", UnlockLevel: 28, TopLevel: 10, Potential: 4},
	{ID: 5, Name: "命格属性", UnlockLevel: 2, TopLevel: 50, Potential: 1},
	{ID: 7, Name: "功法效果", UnlockLevel: 7, TopLevel: 100, Potential: 2},
	{ID: 9, Name: "天材地宝", UnlockLevel: 13, TopLevel: 15, Potential: 2},
	{ID: 17, Name: "幻兽宝石", UnlockLevel: 14, TopLevel: 25, Potential: 2},
	{ID: 1, Name: "化身属性百分比", UnlockLevel: 1, TopLevel: 90, Potential: 6},
}

// SoulHuntPhantomSkillCap 返回指定化身等级对应的单属性等级上限（官方 SoulHuntPhantomLevel: lv*5+5，上限 155）。
func SoulHuntPhantomSkillCap(phantomLevel int32) int32 {
	if phantomLevel <= 0 {
		return 10
	}
	capLv := phantomLevel*5 + 5
	if capLv > 155 {
		capLv = 155
	}
	return capLv
}

// SoulHuntTaskMeta 描述灵域猎场挑战任务配置（官方 Main.swf SoulHuntType.SoulHuntTask）。
type SoulHuntTaskMeta struct {
	ID      int32
	Type    int32 // 阶段 1~4
	TaskVal int32 // 目标猎妖数
}

// SoulHuntTasks 汇总官方全部 20 项灵域猎场挑战任务。
var SoulHuntTasks = []SoulHuntTaskMeta{
	{ID: 1, Type: 1, TaskVal: 20},
	{ID: 2, Type: 1, TaskVal: 40},
	{ID: 3, Type: 1, TaskVal: 60},
	{ID: 4, Type: 1, TaskVal: 80},
	{ID: 5, Type: 1, TaskVal: 100},
	{ID: 6, Type: 2, TaskVal: 30},
	{ID: 7, Type: 2, TaskVal: 60},
	{ID: 8, Type: 2, TaskVal: 90},
	{ID: 9, Type: 2, TaskVal: 120},
	{ID: 10, Type: 2, TaskVal: 150},
	{ID: 11, Type: 3, TaskVal: 40},
	{ID: 12, Type: 3, TaskVal: 80},
	{ID: 13, Type: 3, TaskVal: 120},
	{ID: 14, Type: 3, TaskVal: 160},
	{ID: 15, Type: 3, TaskVal: 200},
	{ID: 16, Type: 4, TaskVal: 50},
	{ID: 17, Type: 4, TaskVal: 100},
	{ID: 18, Type: 4, TaskVal: 150},
	{ID: 19, Type: 4, TaskVal: 200},
	{ID: 20, Type: 4, TaskVal: 250},
}

// SoulHuntChallengePanel 表示 669/3 challenge_panel 响应。
type SoulHuntChallengePanel struct {
	Result         uint8
	HasDetail      bool
	TopKill        int32
	Rank           int32
	RankPerc       int32
	NextRankPerc   int32
	NextNeedKill   int32
	LeftTimes      int32
	BuyTimes       int32
	CostIngot      int32
	AwardFlag      int32
	HaveAwardTask  int32
	AutoFightCount int
}

// SoulHuntSkillPanel 表示 669/6 skill_panel 响应。
type SoulHuntSkillPanel struct {
	Result        uint8
	LeftPotential int32
	SkillLevels   map[int32]int32
}

// SoulHuntTaskPanel 表示 669/9 task_panel 响应。
type SoulHuntTaskPanel struct {
	Result     uint8
	KillByType map[int32]int32
	Claimed    map[int32]bool
}

// SoulHuntTaskAwardResp 表示 669/10 get_task_award 响应。
type SoulHuntTaskAwardResp struct {
	Result       uint8
	PhantomLevel int32
	Exp          int32
}

// SoulHuntBlessAwardItem 表示 672/0 award_list 中的单条奖励项。
type SoulHuntBlessAwardItem struct {
	Level   int32
	AwardID int32
	ItemID  int32
	ItemNum int32
	IsFree  bool
	IsGet   bool
}

// SoulHuntBlessPanel 表示 672/0 main_panel_info 响应。
type SoulHuntBlessPanel struct {
	NowLevel         int32
	TodayChargeIngot int32
	NeedChargeIngot  int32
	IsActive         bool
	UpLevel          int32
	Items            []SoulHuntBlessAwardItem
}

// BuildSoulHuntSkillPanelPacket 构造化身赋能面板查询 (669/6)。
func BuildSoulHuntSkillPanelPacket() *Packet {
	return soulHuntPrevPacket(ActionIDSoulHuntSkillPanel, nil)
}

// BuildSoulHuntSkillUpgradePacket 构造化身赋能批量升级请求 (669/7, [[Int skill_id]])。
func BuildSoulHuntSkillUpgradePacket(skillIDs []int32) *Packet {
	w := NewWriter()
	w.WriteUint16(uint16(len(skillIDs)))
	for _, id := range skillIDs {
		w.WriteInt32(id)
	}
	return soulHuntPrevPacket(ActionIDSoulHuntSkillUpgrade, w.Bytes())
}

// BuildSoulHuntTaskPanelPacket 构造灵域猎场挑战任务面板查询 (669/9)。
func BuildSoulHuntTaskPanelPacket() *Packet {
	return soulHuntPrevPacket(ActionIDSoulHuntTaskPanel, nil)
}

// BuildSoulHuntGetTaskAwardPacket 构造领取灵域猎场挑战奖励请求 (669/10, [Int task_id])。
func BuildSoulHuntGetTaskAwardPacket(taskID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(taskID)
	return soulHuntPrevPacket(ActionIDSoulHuntGetTaskAward, w.Bytes())
}

// BuildSoulHuntViewAutoFightResultPacket 构造结算自动猎妖结果请求 (669/15, [Int step])。
func BuildSoulHuntViewAutoFightResultPacket(step int32) *Packet {
	w := NewWriter()
	w.WriteInt32(step)
	return soulHuntPrevPacket(ActionIDSoulHuntViewAutoFightResult, w.Bytes())
}

// BuildSoulHuntBlessMainPanelPacket 构造灵域福赠主面板查询 (672/0)。
func BuildSoulHuntBlessMainPanelPacket() *Packet {
	return soulHuntPrevPacket(ActionIDSoulHuntBlessMainPanel, nil)
}

// BuildSoulHuntBlessGetAwardPacket 构造领取灵域福赠奖励请求 (672/2, [Int level, Int award_id])。
func BuildSoulHuntBlessGetAwardPacket(level, awardID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(level)
	w.WriteInt32(awardID)
	return soulHuntPrevPacket(ActionIDSoulHuntBlessGetAward, w.Bytes())
}

// ParseSoulHuntChallengePanel 解析 669/3 challenge_panel 响应（兼容仅含 1 字节结果码的测试桩）。
func ParseSoulHuntChallengePanel(payload []byte) (*SoulHuntChallengePanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &SoulHuntChallengePanel{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt challenge result: %v", ErrInvalidPayload, err)
	}
	if out.Result != SoulHuntSuccess || len(p) < 1+10*4 {
		return out, nil
	}
	out.HasDetail = true
	fields := []*int32{
		&out.TopKill, &out.Rank, &out.RankPerc, &out.NextRankPerc, &out.NextNeedKill,
		&out.LeftTimes, &out.BuyTimes, &out.CostIngot, &out.AwardFlag, &out.HaveAwardTask,
	}
	for _, fp := range fields {
		if *fp, err = r.ReadInt32(); err != nil {
			out.HasDetail = false
			return out, nil
		}
	}
	if n, e := r.ReadUint16(); e == nil {
		out.AutoFightCount = int(n)
	}
	return out, nil
}

// ParseSoulHuntSkillPanel 解析 669/6 skill_panel 响应: [UByte result, Int left_potential, [[Int skill_id, Int skill_level]]]。
func ParseSoulHuntSkillPanel(payload []byte) (*SoulHuntSkillPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &SoulHuntSkillPanel{SkillLevels: make(map[int32]int32)}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt skill result: %v", ErrInvalidPayload, err)
	}
	if out.Result != SoulHuntSuccess {
		return out, nil
	}
	if out.LeftPotential, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt left_potential: %v", ErrInvalidPayload, err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: soul hunt skill count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(n); i++ {
		sid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt skill[%d].id: %v", ErrInvalidPayload, i, err)
		}
		lv, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt skill[%d].level: %v", ErrInvalidPayload, i, err)
		}
		out.SkillLevels[sid] = lv
	}
	return out, nil
}

// ParseSoulHuntTaskPanel 解析 669/9 task_panel 响应: [UByte result, [[Int type, Int kill_num]], [[Int claimed_task_id]]]。
func ParseSoulHuntTaskPanel(payload []byte) (*SoulHuntTaskPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &SoulHuntTaskPanel{
		KillByType: make(map[int32]int32),
		Claimed:    make(map[int32]bool),
	}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt task result: %v", ErrInvalidPayload, err)
	}
	if out.Result != SoulHuntSuccess {
		return out, nil
	}
	kn, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: soul hunt task kill count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(kn); i++ {
		tp, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt task kill[%d].type: %v", ErrInvalidPayload, i, err)
		}
		num, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt task kill[%d].num: %v", ErrInvalidPayload, i, err)
		}
		out.KillByType[tp] = num
	}
	cn, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: soul hunt task claimed count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(cn); i++ {
		tid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt task claimed[%d]: %v", ErrInvalidPayload, i, err)
		}
		out.Claimed[tid] = true
	}
	return out, nil
}

// ParseSoulHuntTaskAwardResp 解析 669/10 get_task_award 响应: [UByte result, Int phantom_level, Int exp]。
func ParseSoulHuntTaskAwardResp(payload []byte) (*SoulHuntTaskAwardResp, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &SoulHuntTaskAwardResp{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt task award result: %v", ErrInvalidPayload, err)
	}
	if out.Result == SoulHuntSuccess && len(p) >= 9 {
		out.PhantomLevel, _ = r.ReadInt32()
		out.Exp, _ = r.ReadInt32()
	}
	return out, nil
}

// ParseSoulHuntBlessPanel 解析 672/0 main_panel_info 响应:
// [Int now_level, Int today_charge_ingot, Int need_charge_ingot, Byte is_active, Int up_level,
//  [[Int level, [[Int award_id, Int item_id, Int item_num, Byte is_free, Byte is_get]]]]]。
func ParseSoulHuntBlessPanel(payload []byte) (*SoulHuntBlessPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &SoulHuntBlessPanel{}
	var err error
	if out.NowLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt bless now_level: %v", ErrInvalidPayload, err)
	}
	if out.TodayChargeIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt bless today_charge: %v", ErrInvalidPayload, err)
	}
	if out.NeedChargeIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt bless need_charge: %v", ErrInvalidPayload, err)
	}
	active, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: soul hunt bless is_active: %v", ErrInvalidPayload, err)
	}
	out.IsActive = active != 0
	if out.UpLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: soul hunt bless up_level: %v", ErrInvalidPayload, err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: soul hunt bless tier count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(n); i++ {
		lv, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt bless tier[%d].level: %v", ErrInvalidPayload, i, err)
		}
		m, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: soul hunt bless tier[%d].count: %v", ErrInvalidPayload, i, err)
		}
		for j := 0; j < int(m); j++ {
			aid, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("%w: soul hunt bless item[%d][%d].award_id: %v", ErrInvalidPayload, i, j, err)
			}
			iid, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("%w: soul hunt bless item[%d][%d].item_id: %v", ErrInvalidPayload, i, j, err)
			}
			inum, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("%w: soul hunt bless item[%d][%d].item_num: %v", ErrInvalidPayload, i, j, err)
			}
			isFree, err := r.ReadUint8()
			if err != nil {
				return nil, fmt.Errorf("%w: soul hunt bless item[%d][%d].is_free: %v", ErrInvalidPayload, i, j, err)
			}
			isGet, err := r.ReadUint8()
			if err != nil {
				return nil, fmt.Errorf("%w: soul hunt bless item[%d][%d].is_get: %v", ErrInvalidPayload, i, j, err)
			}
			out.Items = append(out.Items, SoulHuntBlessAwardItem{
				Level:   lv,
				AwardID: aid,
				ItemID:  iid,
				ItemNum: inum,
				IsFree:  isFree != 0,
				IsGet:   isGet != 0,
			})
		}
	}
	return out, nil
}

// SoulHuntBlessResultText 返回灵域福赠结果码文本。
func SoulHuntBlessResultText(code uint8) string {
	switch code {
	case SoulHuntBlessSuccess:
		return "成功"
	case SoulHuntBlessFailed:
		return "失败"
	case SoulHuntBlessNoEnoughIngot:
		return "元宝不足"
	case SoulHuntBlessNoEnoughChargeIngot:
		return "充值元宝不足"
	case SoulHuntBlessItemPackFull:
		return "背包已满"
	default:
		return "未知结果码"
	}
}
