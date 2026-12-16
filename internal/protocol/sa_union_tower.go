// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现圣盟幻魔塔协议 (Module 443 / Mod_SaUnionTower_Base，圣域跨服会话 socket=2)：
//
//	get_info                    (443/0, 0x01BB0000) req=[] resp=[Int×7]
//	get_fight_panel_info        (443/1, 0x01BB0001) req=[] resp=[Int×8, Long×3]
//	fight                       (443/3, 0x01BB0003) req=[] resp=[UByte result, Int kill_num, war_result_list]
//	get_secret_fight_panel_info (443/6, 0x01BB0006) req=[] resp=[Int×7, [Int,Long], [Int,Int], [Int,Int]]
//	fight_secret                (443/8, 0x01BB0008) req=[] resp=[UByte result, Int kill_num, war_result_list, [Int,Long]]
//
// 严格零元宝红线：
//   - buy_fight_count (443/4) 为元宝购买挑战次数，本协议包不提供其构造器，从结构上杜绝元宝消费。
package protocol

import "fmt"

const (
	// ActionIDSaUnionTowerInfo 查询圣盟幻魔塔建造/等级信息 (Module 443, Action 0 -> 0x01BB0000)
	ActionIDSaUnionTowerInfo uint32 = 0x01BB0000
	// ActionIDSaUnionTowerFightPanel 查询圣盟幻魔塔普通层挑战面板 (Module 443, Action 1 -> 0x01BB0001)
	ActionIDSaUnionTowerFightPanel uint32 = 0x01BB0001
	// ActionIDSaUnionTowerDonate 圣盟幻魔塔铜钱捐献 (Module 443, Action 2 -> 0x01BB0002)
	ActionIDSaUnionTowerDonate uint32 = 0x01BB0002
	// ActionIDSaUnionTowerFight 圣盟幻魔塔普通层挑战 (Module 443, Action 3 -> 0x01BB0003)
	ActionIDSaUnionTowerFight uint32 = 0x01BB0003
	// ActionIDSaUnionTowerSecretPanel 查询圣盟幻魔塔神秘层挑战面板 (Module 443, Action 6 -> 0x01BB0006)
	ActionIDSaUnionTowerSecretPanel uint32 = 0x01BB0006
	// ActionIDSaUnionTowerFightSecret 圣盟幻魔塔神秘层挑战 (Module 443, Action 8 -> 0x01BB0008)
	ActionIDSaUnionTowerFightSecret uint32 = 0x01BB0008
)

// 圣盟幻魔塔业务常量 (对齐官方 Main.swf SaUnionTowerData / SaUnionTowerType)。
const (
	// SaUnionTowerLevelLimit 幻魔塔普通层最大层数 (TowerLevelLimit=50；超过则进入神秘层)
	SaUnionTowerLevelLimit int32 = 50
	// SaUnionTowerMaxLevelNeedCount 第 50 层通关所需圣盟累计击杀幻魔数
	SaUnionTowerMaxLevelNeedCount int32 = 15000
	// SaUnionTowerWeeklyMaxFights 每周免费挑战次数目标上限
	SaUnionTowerWeeklyMaxFights = 10
)

// 圣盟幻魔塔结果码 (Mod_SaUnionTower_Base)。
const (
	SaUnionTowerResultSuccess        uint8 = 2
	SaUnionTowerResultFunctionNoOpen uint8 = 3
	SaUnionTowerResultNotEnoughCoin  uint8 = 4
	SaUnionTowerResultDailyLimit     uint8 = 5
	SaUnionTowerResultJoinToday      uint8 = 6
	SaUnionTowerResultHasDonateMax   uint8 = 7
	SaUnionTowerResultFailure        uint8 = 8
	SaUnionTowerResultNoEnoughTime   uint8 = 9
	SaUnionTowerResultCompleteAll    uint8 = 10
	SaUnionTowerResultCDTime         uint8 = 11
	SaUnionTowerResultNotEnoughIngot uint8 = 12
	SaUnionTowerResultBuyCountLimit  uint8 = 13
)

// SaUnionTowerInfo 表示 443/0 get_info 回包（幻魔塔修建与层数状态）。
type SaUnionTowerInfo struct {
	BuildNeedContribute     int32
	BuildNeedCoin           int32
	Level                   int32
	HasContributeCount      int32
	HasDonateCoinCount      int32
	DailyDonateCoinCount    int32
	DailyMaxDonateCoinCount int32
}

// IsBuilt 返回幻魔塔是否已修建完成可供挑战（对齐官方 SaUnionTowerDonateView.isTowerBuilt: level > 0）。
func (i *SaUnionTowerInfo) IsBuilt() bool {
	return i != nil && i.Level > 0
}

// SaUnionTowerFightPanel 表示 443/1 get_fight_panel_info 回包（普通层挑战面板）。
type SaUnionTowerFightPanel struct {
	SaUnionLevel           int32
	MaxFightCount          int32
	MaxFightBuyCount       int32
	Level                  int32
	HasFightCount          int32
	HasBuyFightCount       int32
	KillMonsterCount       int32
	PlayerKillMonsterCount int32
	CoinAwardNum           int64
	CoinAwardNumLimit      int64
	NextCoinAwardNumLimit  int64
}

// RemainingCount 返回本周剩余可挑战次数 (max_fight_count + has_buy_fight_count - has_fight_count)。
func (p *SaUnionTowerFightPanel) RemainingCount() int32 {
	if p == nil {
		return 0
	}
	rem := p.MaxFightCount + p.HasBuyFightCount - p.HasFightCount
	if rem < 0 {
		return 0
	}
	return rem
}

// IsTowerComplete 返回圣盟是否已通关全部 50 层并进入神秘层（对齐官方 SaUnionTowerData.isTowerComplete）。
func (p *SaUnionTowerFightPanel) IsTowerComplete() bool {
	if p == nil {
		return false
	}
	if p.Level > SaUnionTowerLevelLimit {
		return true
	}
	return p.Level == SaUnionTowerLevelLimit && p.KillMonsterCount >= SaUnionTowerMaxLevelNeedCount
}

// SaUnionTowerSecretAward 表示 443/6 中的神秘层周奖励条目 [Int item_id, Long item_num]。
type SaUnionTowerSecretAward struct {
	ItemID  int32
	ItemNum int64
}

// SaUnionTowerKillBonus 表示 443/6 中的击杀加成档位 [Int kill_count, Int add_percent]。
type SaUnionTowerKillBonus struct {
	KillCount  int32
	AddPercent int32
}

// SaUnionTowerSecretPanel 表示 443/6 get_secret_fight_panel_info 回包（神秘层挑战面板）。
type SaUnionTowerSecretPanel struct {
	SaUnionLevel           int32
	MaxFightCount          int32
	MaxFightBuyCount       int32
	HasFightCount          int32
	HasBuyFightCount       int32
	KillMonsterCount       int32
	PlayerKillMonsterCount int32
	WeekAwards             []SaUnionTowerSecretAward
	UnionKillBonus         []SaUnionTowerKillBonus
	PlayerKillBonus        []SaUnionTowerKillBonus
}

// RemainingCount 返回神秘层本周剩余可挑战次数。
func (p *SaUnionTowerSecretPanel) RemainingCount() int32 {
	if p == nil {
		return 0
	}
	rem := p.MaxFightCount + p.HasBuyFightCount - p.HasFightCount
	if rem < 0 {
		return 0
	}
	return rem
}

// SaUnionTowerFightResult 表示 443/3 fight 或 443/8 fight_secret 的核心结果字段。
type SaUnionTowerFightResult struct {
	Result         uint8
	KillMonsterNum int32
}

// BuildSaUnionTowerInfoPacket 构造查询圣盟幻魔塔修建信息封包 (443/0)。
func BuildSaUnionTowerInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSaUnionTowerInfo, nil)
}

// BuildSaUnionTowerFightPanelPacket 构造查询圣盟幻魔塔普通层面板封包 (443/1)。
func BuildSaUnionTowerFightPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSaUnionTowerFightPanel, nil)
}

// BuildSaUnionTowerFightPacket 构造圣盟幻魔塔普通层挑战封包 (443/3)。
func BuildSaUnionTowerFightPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSaUnionTowerFight, nil)
}

// BuildSaUnionTowerSecretPanelPacket 构造查询圣盟幻魔塔神秘层面板封包 (443/6)。
func BuildSaUnionTowerSecretPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSaUnionTowerSecretPanel, nil)
}

// BuildSaUnionTowerFightSecretPacket 构造圣盟幻魔塔神秘层挑战封包 (443/8)。
func BuildSaUnionTowerFightSecretPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSaUnionTowerFightSecret, nil)
}

// ParseSaUnionTowerInfo 解析 443/0 get_info 回包。
func ParseSaUnionTowerInfo(payload []byte) (*SaUnionTowerInfo, error) {
	r := NewReader(payload)
	info := &SaUnionTowerInfo{}
	var err error
	if info.BuildNeedContribute, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 build_need_contribute 读取失败: %w", err)
	}
	if info.BuildNeedCoin, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 build_need_coin 读取失败: %w", err)
	}
	if info.Level, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 level 读取失败: %w", err)
	}
	if info.HasContributeCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 has_contribute_count 读取失败: %w", err)
	}
	if info.HasDonateCoinCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 has_donate_coin_count 读取失败: %w", err)
	}
	if info.DailyDonateCoinCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 daily_donate_coin_count 读取失败: %w", err)
	}
	if info.DailyMaxDonateCoinCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 daily_max_donate_coin_count 读取失败: %w", err)
	}
	return info, nil
}

// ParseSaUnionTowerFightPanel 解析 443/1 get_fight_panel_info 回包。
func ParseSaUnionTowerFightPanel(payload []byte) (*SaUnionTowerFightPanel, error) {
	r := NewReader(payload)
	p := &SaUnionTowerFightPanel{}
	var err error
	if p.SaUnionLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 sa_union_level 读取失败: %w", err)
	}
	if p.MaxFightCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 max_fight_count 读取失败: %w", err)
	}
	if p.MaxFightBuyCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 max_fight_buy_count 读取失败: %w", err)
	}
	if p.Level, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 level 读取失败: %w", err)
	}
	if p.HasFightCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 has_fight_count 读取失败: %w", err)
	}
	if p.HasBuyFightCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 has_buy_fight_count 读取失败: %w", err)
	}
	if p.KillMonsterCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 kill_monster_count 读取失败: %w", err)
	}
	if p.PlayerKillMonsterCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 player_kill_monster_count 读取失败: %w", err)
	}
	if p.CoinAwardNum, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 coin_award_num 读取失败: %w", err)
	}
	if p.CoinAwardNumLimit, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 coin_award_num_limit 读取失败: %w", err)
	}
	if p.NextCoinAwardNumLimit, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔 next_coin_award_num_limit 读取失败: %w", err)
	}
	return p, nil
}

// ParseSaUnionTowerSecretPanel 解析 443/6 get_secret_fight_panel_info 回包。
func ParseSaUnionTowerSecretPanel(payload []byte) (*SaUnionTowerSecretPanel, error) {
	r := NewReader(payload)
	p := &SaUnionTowerSecretPanel{}
	var err error
	if p.SaUnionLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 sa_union_level 读取失败: %w", err)
	}
	if p.MaxFightCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 max_fight_count 读取失败: %w", err)
	}
	if p.MaxFightBuyCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 max_fight_buy_count 读取失败: %w", err)
	}
	if p.HasFightCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 has_fight_count 读取失败: %w", err)
	}
	if p.HasBuyFightCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 has_buy_fight_count 读取失败: %w", err)
	}
	if p.KillMonsterCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 kill_monster_count 读取失败: %w", err)
	}
	if p.PlayerKillMonsterCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层 player_kill_monster_count 读取失败: %w", err)
	}
	awardCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔神秘层周奖励数量读取失败: %w", err)
	}
	p.WeekAwards = make([]SaUnionTowerSecretAward, 0, awardCount)
	for i := 0; i < int(awardCount); i++ {
		id, e := r.ReadInt32()
		if e != nil {
			return nil, fmt.Errorf("圣盟幻魔塔神秘层周奖励[%d] item_id 读取失败: %w", i, e)
		}
		num, e := r.ReadInt64()
		if e != nil {
			return nil, fmt.Errorf("圣盟幻魔塔神秘层周奖励[%d] item_num 读取失败: %w", i, e)
		}
		p.WeekAwards = append(p.WeekAwards, SaUnionTowerSecretAward{ItemID: id, ItemNum: num})
	}
	readBonus := func(label string) ([]SaUnionTowerKillBonus, error) {
		cnt, e := r.ReadUint16()
		if e != nil {
			return nil, fmt.Errorf("圣盟幻魔塔神秘层 %s 数量读取失败: %w", label, e)
		}
		out := make([]SaUnionTowerKillBonus, 0, cnt)
		for i := 0; i < int(cnt); i++ {
			k, e := r.ReadInt32()
			if e != nil {
				return nil, fmt.Errorf("圣盟幻魔塔神秘层 %s[%d] kill 读取失败: %w", label, i, e)
			}
			pct, e := r.ReadInt32()
			if e != nil {
				return nil, fmt.Errorf("圣盟幻魔塔神秘层 %s[%d] pct 读取失败: %w", label, i, e)
			}
			out = append(out, SaUnionTowerKillBonus{KillCount: k, AddPercent: pct})
		}
		return out, nil
	}
	if p.UnionKillBonus, err = readBonus("union_bonus"); err != nil {
		return nil, err
	}
	if p.PlayerKillBonus, err = readBonus("player_bonus"); err != nil {
		return nil, err
	}
	return p, nil
}

// ParseSaUnionTowerFightResult 解析 443/3 fight 或 443/8 fight_secret 回包。
func ParseSaUnionTowerFightResult(payload []byte) (*SaUnionTowerFightResult, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("圣盟幻魔塔挑战结果码读取失败: %w", err)
	}
	res := &SaUnionTowerFightResult{Result: code}
	if code != SaUnionTowerResultSuccess {
		return res, nil
	}
	if r.Remaining() >= 4 {
		killNum, kErr := r.ReadInt32()
		if kErr == nil {
			res.KillMonsterNum = killNum
		}
	}
	return res, nil
}

// SaUnionTowerResultText 返回圣盟幻魔塔结果码中文语义。
func SaUnionTowerResultText(code uint8) string {
	switch code {
	case SaUnionTowerResultSuccess:
		return "成功"
	case SaUnionTowerResultFunctionNoOpen:
		return "功能未开放"
	case SaUnionTowerResultNotEnoughCoin:
		return "铜钱不足"
	case SaUnionTowerResultDailyLimit:
		return "已达每日上限"
	case SaUnionTowerResultJoinToday:
		return "今日刚加入圣盟"
	case SaUnionTowerResultHasDonateMax:
		return "已达建造条件"
	case SaUnionTowerResultFailure:
		return "失败"
	case SaUnionTowerResultNoEnoughTime:
		return "本周剩余挑战次数不足"
	case SaUnionTowerResultCompleteAll:
		return "已通关全部普通层"
	case SaUnionTowerResultCDTime:
		return "挑战冷却中"
	case SaUnionTowerResultNotEnoughIngot:
		return "元宝不足"
	case SaUnionTowerResultBuyCountLimit:
		return "购买次数已达上限"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// BuildSaUnionTowerInfoResultPacket 构造 443/0 回包，供离线单测使用。
func BuildSaUnionTowerInfoResultPacket(info SaUnionTowerInfo) *Packet {
	w := NewWriter()
	w.WriteInt32(info.BuildNeedContribute)
	w.WriteInt32(info.BuildNeedCoin)
	w.WriteInt32(info.Level)
	w.WriteInt32(info.HasContributeCount)
	w.WriteInt32(info.HasDonateCoinCount)
	w.WriteInt32(info.DailyDonateCoinCount)
	w.WriteInt32(info.DailyMaxDonateCoinCount)
	return NewPacket(ActionIDSaUnionTowerInfo, w.Bytes())
}

// BuildSaUnionTowerFightPanelResultPacket 构造 443/1 回包，供离线单测使用。
func BuildSaUnionTowerFightPanelResultPacket(p SaUnionTowerFightPanel) *Packet {
	w := NewWriter()
	w.WriteInt32(p.SaUnionLevel)
	w.WriteInt32(p.MaxFightCount)
	w.WriteInt32(p.MaxFightBuyCount)
	w.WriteInt32(p.Level)
	w.WriteInt32(p.HasFightCount)
	w.WriteInt32(p.HasBuyFightCount)
	w.WriteInt32(p.KillMonsterCount)
	w.WriteInt32(p.PlayerKillMonsterCount)
	w.WriteInt64(p.CoinAwardNum)
	w.WriteInt64(p.CoinAwardNumLimit)
	w.WriteInt64(p.NextCoinAwardNumLimit)
	return NewPacket(ActionIDSaUnionTowerFightPanel, w.Bytes())
}

// BuildSaUnionTowerSecretPanelResultPacket 构造 443/6 回包，供离线单测使用。
func BuildSaUnionTowerSecretPanelResultPacket(p SaUnionTowerSecretPanel) *Packet {
	w := NewWriter()
	w.WriteInt32(p.SaUnionLevel)
	w.WriteInt32(p.MaxFightCount)
	w.WriteInt32(p.MaxFightBuyCount)
	w.WriteInt32(p.HasFightCount)
	w.WriteInt32(p.HasBuyFightCount)
	w.WriteInt32(p.KillMonsterCount)
	w.WriteInt32(p.PlayerKillMonsterCount)
	w.WriteUint16(uint16(len(p.WeekAwards)))
	for _, a := range p.WeekAwards {
		w.WriteInt32(a.ItemID)
		w.WriteInt64(a.ItemNum)
	}
	w.WriteUint16(uint16(len(p.UnionKillBonus)))
	for _, b := range p.UnionKillBonus {
		w.WriteInt32(b.KillCount)
		w.WriteInt32(b.AddPercent)
	}
	w.WriteUint16(uint16(len(p.PlayerKillBonus)))
	for _, b := range p.PlayerKillBonus {
		w.WriteInt32(b.KillCount)
		w.WriteInt32(b.AddPercent)
	}
	return NewPacket(ActionIDSaUnionTowerSecretPanel, w.Bytes())
}

// BuildSaUnionTowerFightResultPacket 构造 443/3 或 443/8 回包，供离线单测使用。
func BuildSaUnionTowerFightResultPacket(actionID uint32, result uint8, killMonsterNum int32) *Packet {
	w := NewWriter()
	w.WriteUint8(result)
	if result == SaUnionTowerResultSuccess {
		w.WriteInt32(killMonsterNum)
		w.WriteUint16(0)
	}
	return NewPacket(actionID, w.Bytes())
}
