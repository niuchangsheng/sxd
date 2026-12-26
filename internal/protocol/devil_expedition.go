// Package protocol 提供魔界远征 (Mod_DevilExpedition_Base, Module 429 / 0x1AD) 协议编解码。
//
// 协议基准: 2026-11-14 官方客户端抓包 /tmp/mojieyuanzheng.pcapng 与
// /home/tongchen/rea-sxd/proto_full/scripts/com/protocols/Mod_DevilExpedition_Base.as。
//
// 单人远征链路:
//
//	activity_status(1) → open_match_panel(2) → start_expedition_single(63)
//	→ enter_town(13) → get_mission_data_m5/6/7(57/68/74)
//	→ move_to(17) → fight_monster_m5/6/7(58/69/75) → quit(29)
//
// 所有请求尾部带 4 字节 PrevAct；构建时写入占位并由会话层覆盖。
package protocol

import "fmt"

const (
	// ActionIDDevilActivityStatus 活动状态 (429/1)
	ActionIDDevilActivityStatus uint32 = 0x01AD0001
	// ActionIDDevilMatchPanel 匹配/签到面板 (429/2)
	ActionIDDevilMatchPanel uint32 = 0x01AD0002
	// ActionIDDevilCloseMatchPanel 关闭匹配面板 (429/3)
	ActionIDDevilCloseMatchPanel uint32 = 0x01AD0003
	// ActionIDDevilCreateTeam 创建远征房间 (429/5)
	ActionIDDevilCreateTeam uint32 = 0x01AD0005
	// ActionIDDevilLeaveTeam 离开远征房间 (429/7)
	ActionIDDevilLeaveTeam uint32 = 0x01AD0007
	// ActionIDDevilStartExpedition 开始普通远征 (429/11)
	ActionIDDevilStartExpedition uint32 = 0x01AD000B
	// ActionIDDevilNotifyEnterMission 服务端下发进入关卡 (429/12)
	ActionIDDevilNotifyEnterMission uint32 = 0x01AD000C
	// ActionIDDevilEnterTown 进入关卡城镇 (429/13)
	ActionIDDevilEnterTown uint32 = 0x01AD000D
	// ActionIDDevilMoveTo 移动 (429/17)
	ActionIDDevilMoveTo uint32 = 0x01AD0011
	// ActionIDDevilGetPlayers 关卡玩家列表 (429/19)
	ActionIDDevilGetPlayers uint32 = 0x01AD0013
	// ActionIDDevilGetDeployInfo 布阵信息 (429/20)
	ActionIDDevilGetDeployInfo uint32 = 0x01AD0014
	// ActionIDDevilGetTeamStatus 队伍/远征状态 (429/28)
	ActionIDDevilGetTeamStatus uint32 = 0x01AD001C
	// ActionIDDevilGetMissionDataM1 第一关妖魔道关卡数据 (429/24)
	ActionIDDevilGetMissionDataM1 uint32 = 0x01AD0018
	// ActionIDDevilFightMonsterM1 第一关妖魔道战斗 (429/25)
	ActionIDDevilFightMonsterM1 uint32 = 0x01AD0019
	// ActionIDDevilQuit 退出本轮远征 (429/29)
	ActionIDDevilQuit uint32 = 0x01AD001D
	// ActionIDDevilGetBoxM1 第一关免费通关宝箱 (429/30)
	ActionIDDevilGetBoxM1 uint32 = 0x01AD001E
	// ActionIDDevilEnterNextMission 传送进入下一关 (429/31)
	ActionIDDevilEnterNextMission uint32 = 0x01AD001F
	// ActionIDDevilGetMissionDataM2 第二关迷宫幻阵关卡数据 (429/32)
	ActionIDDevilGetMissionDataM2 uint32 = 0x01AD0020
	// ActionIDDevilEnterDoorM2 第二关迷宫幻阵进门 (429/33)
	ActionIDDevilEnterDoorM2 uint32 = 0x01AD0021
	// ActionIDDevilGetBoxM2 第二关免费通关宝箱 (429/36)
	ActionIDDevilGetBoxM2 uint32 = 0x01AD0024
	// ActionIDDevilGetMissionDataM4 第四关 Boss 关卡数据 (429/37)
	ActionIDDevilGetMissionDataM4 uint32 = 0x01AD0025
	// ActionIDDevilFightBossM4 第四关 Boss 战斗 (429/38)
	ActionIDDevilFightBossM4 uint32 = 0x01AD0026
	// ActionIDDevilGetMissionDataM3 第三关符文解封关卡数据 (429/50)
	ActionIDDevilGetMissionDataM3 uint32 = 0x01AD0032
	// ActionIDDevilFightMonsterM3 第三关符文解封战斗 (429/51)
	ActionIDDevilFightMonsterM3 uint32 = 0x01AD0033
	// ActionIDDevilGetBoxM3 第三关免费通关宝箱 (429/53)
	ActionIDDevilGetBoxM3 uint32 = 0x01AD0035
	// ActionIDDevilGetMissionDataM5 魔神伙伴关卡数据 (429/57)
	ActionIDDevilGetMissionDataM5 uint32 = 0x01AD0039
	// ActionIDDevilFightMonsterM5 魔神伙伴战斗 (429/58)
	ActionIDDevilFightMonsterM5 uint32 = 0x01AD003A
	// ActionIDDevilStartExpeditionSingle 单人远征 (429/63)
	ActionIDDevilStartExpeditionSingle uint32 = 0x01AD003F
	// ActionIDDevilCallSubstitute 召唤替身 (429/64，消耗 200 道缘/个，0 元宝)
	ActionIDDevilCallSubstitute uint32 = 0x01AD0040
	// ActionIDDevilRejectBuyBox 拒绝购买宝箱 (429/66)
	ActionIDDevilRejectBuyBox uint32 = 0x01AD0042
	// ActionIDDevilGetMissionDataM6 双生伙伴关卡数据 (429/68)
	ActionIDDevilGetMissionDataM6 uint32 = 0x01AD0044
	// ActionIDDevilFightMonsterM6 双生伙伴战斗 (429/69)
	ActionIDDevilFightMonsterM6 uint32 = 0x01AD0045
	// ActionIDDevilGetSkipWarInfo 跳过战斗信息 (429/73)
	ActionIDDevilGetSkipWarInfo uint32 = 0x01AD0049
	// ActionIDDevilGetMissionDataM7 隐仙伙伴关卡数据 (429/74)
	ActionIDDevilGetMissionDataM7 uint32 = 0x01AD004A
	// ActionIDDevilFightMonsterM7 隐仙伙伴战斗 (429/75)
	ActionIDDevilFightMonsterM7 uint32 = 0x01AD004B
)

// 活动状态 (activity_status 回包)。
const (
	DevilActivityOpen  uint8 = 0 // DE_OPEN
	DevilActivityClose uint8 = 1 // DE_CLOSE
)

// 关卡传送 / 单人远征类型 (enter_next_mission / start_expedition_single 首字节)。
const (
	// DevilMissionNext 普通推进下一关 (M1→M2→M3→M4)
	DevilMissionNext uint8 = 66
	// DevilMissionYinYang 双生伙伴 (阴阳殿 M6)
	DevilMissionYinYang uint8 = 68
	// DevilMissionMonsterGod 魔神伙伴 (M5)
	DevilMissionMonsterGod uint8 = 67
	// DevilMissionHermit 隐仙伙伴 (M7)
	DevilMissionHermit uint8 = 69
)

// 关键结果码 (Mod_DevilExpedition_Base)。
const (
	DevilResultSuccess          uint8 = 2
	DevilResultFailed           uint8 = 3
	DevilResultHaveTeam         uint8 = 7
	DevilResultNotEnoughItem    uint8 = 10
	DevilResultBossDead         uint8 = 11
	DevilResultNotEnoughDaoYuan uint8 = 33
	DevilResultM2Success        uint8 = 39
	DevilResultM2FailWin        uint8 = 40
	DevilResultM3Success        uint8 = 45
	DevilResultIsDead           uint8 = 52
	DevilResultMaxKill          uint8 = 53
	DevilResultItemPackFull     uint8 = 65
	DevilResultNotComplete      uint8 = 70
	DevilResultNotGetAward      uint8 = 71
	DevilResultFight            uint8 = 75
	DevilResultAlreadyFight     uint8 = 76
	DevilResultNoLife           uint8 = 78
	DevilResultMonsterTeamDead  uint8 = 79
	DevilResultNoTimes          uint8 = 81
	// DevilResultNoFastTimes 快速挑战次数不足 (NO_FAST_TIMES)。
	// 单人远征 429/63 在快速挑战次数耗尽时返回该码。
	DevilResultNoFastTimes uint8 = 86
)

// DevilSoul 表示匹配面板中一条伙伴魔灵的本周进度。
type DevilSoul struct {
	RoleID      int32
	TotalSoul   int32
	WeekSoul    int32
	WeekMaxSoul int32
}

// DevilMatchPanel 表示魔界远征匹配面板 (429/2)。
type DevilMatchPanel struct {
	Result        uint8
	IsComplete    uint8
	LevelSection  int32
	TumoLingNum   int32
	LeftJoin      int32
	Souls         []DevilSoul
	TotalStone    int32
	WeekStone     int32
	WeekStoneMax  int32
	TotalStone2   int32
	WeekStone2    int32
	WeekStone2Max int32
	IsUnlock      uint8
	FastTimes     int32 // 快速挑战（单人远征）剩余次数
	FastNeedSoul  uint8 // 快速挑战所需魔灵
}

// DevilRefine 表示关卡炼化进度。
//
// M5 为 [role_id, get_soul, current_bout, need_bout, week_soul, max_week_soul]；
// M6/M7 为 [get_stone, current_bout, need_bout, week_stone, max_week_stone]。
type DevilRefine struct {
	RoleID      int32
	Got         int32
	CurrentBout int32
	NeedBout    int32
	Week        int32
	WeekMax     int32
}

// DevilMissionData 表示 get_mission_data_m5/6/7 的关键字段。
type DevilMissionData struct {
	Result   uint8
	Refines  []DevilRefine
	TeamIDs  []int32
	BoxCount int
}

// DevilMember 表示关卡内队员状态摘要 (20 字段协议项)。
type DevilMember struct {
	PlayerID     int32
	IsLeader     uint8
	Life         uint8
	MissionID    int32
	AreaID       int32
	IsSubstitute uint8
}

// DevilBox 表示普通关卡 (M1/M2/M3) 的免费通关宝箱。
type DevilBox struct {
	BoxID    int32
	PlayerID int32 // 0 表示未领取
}

// DevilMissionM1Data 表示第一关 (429/24) 数据。
type DevilMissionM1Data struct {
	Result     uint8
	Members    []DevilMember
	TeamIDs    []int32
	Boxes      []DevilBox
	KillNum    int32
	MaxKillNum int32
}

// DevilDoorM2 表示第二关幻阵门。
type DevilDoorM2 struct {
	DoorID   int32
	PlayerID int32 // 非 0 表示已探索
	IsFight  uint8
	IsReal   uint8
}

// DevilAreaM2 表示第二关幻阵区域。
type DevilAreaM2 struct {
	AreaID int32
	Doors  []DevilDoorM2
}

// DevilMissionM2Data 表示第二关 (429/32) 数据。
type DevilMissionM2Data struct {
	Result  uint8
	Members []DevilMember
	Areas   []DevilAreaM2
	Boxes   []DevilBox
}

// DevilInscriptionM3 表示第三关石碑符文条目。
type DevilInscriptionM3 struct {
	TeamID int32
	IsHide uint8
}

// DevilMissionM3Data 表示第三关 (429/50) 数据。
type DevilMissionM3Data struct {
	Result       uint8
	Members      []DevilMember
	TeamIDs      []int32
	Boxes        []DevilBox
	Inscriptions []DevilInscriptionM3
	GetClueTimes uint8
}

// DevilMissionM4Data 表示第四关 Boss (429/37) 数据。
type DevilMissionM4Data struct {
	Result    uint8
	Members   []DevilMember
	BossID    int32
	TeamLife  int32
	BossMaxHP int64
	BossHP    int64
}

func devilPrevActPacket(actionID uint32, prefix []byte) *Packet {
	payload := make([]byte, 0, len(prefix)+4)
	payload = append(payload, prefix...)
	payload = append(payload, 0, 0, 0, 0)
	pkt := NewPacket(actionID, payload)
	pkt.PrevActFromLastSent = true
	return pkt
}

// BuildDevilActivityStatusPacket 构造活动状态查询 (429/1)。
func BuildDevilActivityStatusPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilActivityStatus, nil)
}

// BuildDevilMatchPanelPacket 构造匹配面板查询 (429/2)。
func BuildDevilMatchPanelPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilMatchPanel, nil)
}

// BuildDevilStartSinglePacket 构造单人远征 (429/63)：[Byte mission_type]。
func BuildDevilStartSinglePacket(missionType uint8) *Packet {
	return devilPrevActPacket(ActionIDDevilStartExpeditionSingle, []byte{missionType})
}

// BuildDevilEnterTownPacket 构造进入关卡城镇 (429/13)：[Int town_id]。
func BuildDevilEnterTownPacket(townID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(townID)
	return devilPrevActPacket(ActionIDDevilEnterTown, w.Bytes())
}

// BuildDevilMoveToPacket 构造移动 (429/17)：[Short fromX][Short fromY][Short toX][Short toY]。
func BuildDevilMoveToPacket(fromX, fromY, toX, toY uint16) *Packet {
	w := NewWriter()
	w.WriteUint16(fromX)
	w.WriteUint16(fromY)
	w.WriteUint16(toX)
	w.WriteUint16(toY)
	return devilPrevActPacket(ActionIDDevilMoveTo, w.Bytes())
}

// BuildDevilCloseMatchPanelPacket 构造关闭匹配面板 (429/3)。
func BuildDevilCloseMatchPanelPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilCloseMatchPanel, nil)
}

// BuildDevilGetSkipWarInfoPacket 构造跳过战斗信息查询 (429/73)。
func BuildDevilGetSkipWarInfoPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilGetSkipWarInfo, nil)
}

// BuildDevilGetDeployInfoPacket 构造布阵信息查询 (429/20)。
func BuildDevilGetDeployInfoPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilGetDeployInfo, nil)
}

// BuildDevilGetPlayersPacket 构造关卡玩家列表查询 (429/19)。
func BuildDevilGetPlayersPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilGetPlayers, nil)
}

// BuildDevilGetTeamStatusPacket 构造队伍/远征状态查询 (429/28)。
func BuildDevilGetTeamStatusPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilGetTeamStatus, nil)
}

// BuildDevilQuitPacket 构造退出本轮远征 (429/29)。
func BuildDevilQuitPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilQuit, nil)
}

// BuildDevilRejectBuyBoxPacket 构造拒绝购买宝箱 (429/66)。
func BuildDevilRejectBuyBoxPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilRejectBuyBox, nil)
}

// BuildDevilCreateTeamPacket 构造创建房间 (429/5)：[String roomName, String password]。
func BuildDevilCreateTeamPacket(roomName, password string) *Packet {
	w := NewWriter()
	w.WriteString(roomName)
	w.WriteString(password)
	return devilPrevActPacket(ActionIDDevilCreateTeam, w.Bytes())
}

// BuildDevilLeaveTeamPacket 构造离开房间 (429/7)。
func BuildDevilLeaveTeamPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilLeaveTeam, nil)
}

// BuildDevilCallSubstitutePacket 构造召唤替身 (429/64)：[Int pos]（2 或 3，200 道缘/个，0 元宝）。
func BuildDevilCallSubstitutePacket(pos int32) *Packet {
	w := NewWriter()
	w.WriteInt32(pos)
	return devilPrevActPacket(ActionIDDevilCallSubstitute, w.Bytes())
}

// BuildDevilStartExpeditionPacket 构造开始普通远征 (429/11)。
func BuildDevilStartExpeditionPacket() *Packet {
	return devilPrevActPacket(ActionIDDevilStartExpedition, nil)
}

// BuildDevilEnterNextMissionPacket 构造传送下一关 (429/31)：[UByte nextType]。
func BuildDevilEnterNextMissionPacket(nextType uint8) *Packet {
	return devilPrevActPacket(ActionIDDevilEnterNextMission, []byte{nextType})
}

// BuildDevilGetMissionDataM1Packet 构造第一关数据查询 (429/24)。
func BuildDevilGetMissionDataM1Packet() *Packet {
	return devilPrevActPacket(ActionIDDevilGetMissionDataM1, nil)
}

// BuildDevilFightMonsterM1Packet 构造第一关战斗 (429/25)：[Int team_id]。
func BuildDevilFightMonsterM1Packet(teamID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(teamID)
	return devilPrevActPacket(ActionIDDevilFightMonsterM1, w.Bytes())
}

// BuildDevilGetBoxM1Packet 构造第一关免费通关宝箱领取 (429/30)：[Int box_id]。
func BuildDevilGetBoxM1Packet(boxID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(boxID)
	return devilPrevActPacket(ActionIDDevilGetBoxM1, w.Bytes())
}

// BuildDevilGetMissionDataM2Packet 构造第二关数据查询 (429/32)。
func BuildDevilGetMissionDataM2Packet() *Packet {
	return devilPrevActPacket(ActionIDDevilGetMissionDataM2, nil)
}

// BuildDevilEnterDoorM2Packet 构造第二关幻阵进门 (429/33)：[Int door_id]。
func BuildDevilEnterDoorM2Packet(doorID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(doorID)
	return devilPrevActPacket(ActionIDDevilEnterDoorM2, w.Bytes())
}

// BuildDevilGetBoxM2Packet 构造第二关免费通关宝箱领取 (429/36)：[Int box_id]。
func BuildDevilGetBoxM2Packet(boxID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(boxID)
	return devilPrevActPacket(ActionIDDevilGetBoxM2, w.Bytes())
}

// BuildDevilGetMissionDataM3Packet 构造第三关数据查询 (429/50)。
func BuildDevilGetMissionDataM3Packet() *Packet {
	return devilPrevActPacket(ActionIDDevilGetMissionDataM3, nil)
}

// BuildDevilFightMonsterM3Packet 构造第三关战斗 (429/51)：[Int team_id]。
func BuildDevilFightMonsterM3Packet(teamID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(teamID)
	return devilPrevActPacket(ActionIDDevilFightMonsterM3, w.Bytes())
}

// BuildDevilGetBoxM3Packet 构造第三关免费通关宝箱领取 (429/53)：[Int box_id]。
func BuildDevilGetBoxM3Packet(boxID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(boxID)
	return devilPrevActPacket(ActionIDDevilGetBoxM3, w.Bytes())
}

// BuildDevilGetMissionDataM4Packet 构造第四关 Boss 数据查询 (429/37)。
func BuildDevilGetMissionDataM4Packet() *Packet {
	return devilPrevActPacket(ActionIDDevilGetMissionDataM4, nil)
}

// BuildDevilFightBossM4Packet 构造第四关 Boss 战斗 (429/38)。
func BuildDevilFightBossM4Packet() *Packet {
	return devilPrevActPacket(ActionIDDevilFightBossM4, nil)
}

// DevilMissionDataAction 返回指定伙伴类型对应的关卡数据动作。
func DevilMissionDataAction(missionType uint8) uint32 {
	switch missionType {
	case DevilMissionMonsterGod:
		return ActionIDDevilGetMissionDataM5
	case DevilMissionHermit:
		return ActionIDDevilGetMissionDataM7
	default:
		return ActionIDDevilGetMissionDataM6
	}
}

// DevilFightAction 返回指定伙伴类型对应的战斗动作。
func DevilFightAction(missionType uint8) uint32 {
	switch missionType {
	case DevilMissionMonsterGod:
		return ActionIDDevilFightMonsterM5
	case DevilMissionHermit:
		return ActionIDDevilFightMonsterM7
	default:
		return ActionIDDevilFightMonsterM6
	}
}

// DevilMissionName 返回伙伴类型名称。
func DevilMissionName(missionType uint8) string {
	switch missionType {
	case DevilMissionMonsterGod:
		return "魔神伙伴"
	case DevilMissionHermit:
		return "隐仙伙伴"
	default:
		return "双生伙伴"
	}
}

// BuildDevilFightMonsterPacket 构造战斗请求 (429/58|69|75)：[Int monster_team_id]。
func BuildDevilFightMonsterPacket(missionType uint8, teamID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(teamID)
	return devilPrevActPacket(DevilFightAction(missionType), w.Bytes())
}

// BuildDevilGetMissionDataPacket 构造关卡数据查询 (429/57|68|74)。
func BuildDevilGetMissionDataPacket(missionType uint8) *Packet {
	return devilPrevActPacket(DevilMissionDataAction(missionType), nil)
}

// ParseDevilActivityStatus 解析活动状态 (429/1)：首字节 DE_OPEN=0 / DE_CLOSE=1。
func ParseDevilActivityStatus(payload []byte) (uint8, error) {
	if len(payload) == 0 {
		return 0, fmt.Errorf("%w: empty devil activity status", ErrInvalidPayload)
	}
	return payload[0], nil
}

// ParseDevilResult 解析单字节结果码回包。
func ParseDevilResult(payload []byte) (uint8, error) {
	if len(payload) == 0 {
		return 0, fmt.Errorf("%w: empty devil result", ErrInvalidPayload)
	}
	return payload[0], nil
}

// ParseDevilMatchPanel 解析 429/2 匹配面板。
func ParseDevilMatchPanel(payload []byte) (*DevilMatchPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &DevilMatchPanel{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil panel result: %v", ErrInvalidPayload, err)
	}
	if out.IsComplete, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil panel is_complete: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt32(); err != nil { // boss_id
		return nil, fmt.Errorf("%w: devil panel boss_id: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt64(); err != nil { // max_health
		return nil, fmt.Errorf("%w: devil panel max_health: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt64(); err != nil { // left_health
		return nil, fmt.Errorf("%w: devil panel left_health: %v", ErrInvalidPayload, err)
	}
	if out.LevelSection, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil panel level_section: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt64(); err != nil { // total_hurt
		return nil, fmt.Errorf("%w: devil panel total_hurt: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt64(); err != nil { // top_hurt
		return nil, fmt.Errorf("%w: devil panel top_hurt: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt32(); err != nil { // total_times
		return nil, fmt.Errorf("%w: devil panel total_times: %v", ErrInvalidPayload, err)
	}
	if out.TumoLingNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil panel tumoling: %v", ErrInvalidPayload, err)
	}
	if out.LeftJoin, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil panel left_join: %v", ErrInvalidPayload, err)
	}
	// top_bout / total_bout
	if _, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if _, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	soulCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil panel soul count: %v", ErrInvalidPayload, err)
	}
	out.Souls = make([]DevilSoul, 0, soulCount)
	for i := 0; i < int(soulCount); i++ {
		var s DevilSoul
		if s.RoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: devil soul[%d] role: %v", ErrInvalidPayload, i, err)
		}
		if s.TotalSoul, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.WeekSoul, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.WeekMaxSoul, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.Souls = append(out.Souls, s)
	}
	// team_arr：跳过 [Int,String,String,String,String,Int,Int,Int,Byte]
	teamCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil panel team count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(teamCount); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		for j := 0; j < 4; j++ {
			if _, err = r.ReadString(); err != nil {
				return nil, err
			}
		}
		for j := 0; j < 3; j++ {
			if _, err = r.ReadInt32(); err != nil {
				return nil, err
			}
		}
		if _, err = r.ReadUint8(); err != nil {
			return nil, err
		}
	}
	if out.IsUnlock, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if out.FastTimes, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.FastNeedSoul, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if _, err = r.ReadUint8(); err != nil { // qijue_open
		return nil, err
	}
	if out.TotalStone, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.WeekStone, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.WeekStoneMax, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.TotalStone2, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.WeekStone2, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.WeekStone2Max, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return out, nil
}

// ParseDevilMissionData 解析 429/57|68|74 关卡数据的关键字段。
func ParseDevilMissionData(missionType uint8, payload []byte) (*DevilMissionData, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &DevilMissionData{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil mission result: %v", ErrInvalidPayload, err)
	}
	// members：20 字段
	memberCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil members count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(memberCount); i++ {
		if err = skipDevilMember(r); err != nil {
			return nil, fmt.Errorf("%w: devil member[%d]: %v", ErrInvalidPayload, i, err)
		}
	}
	// teams：[Int id, Int monster_id]
	teamCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil teams count: %v", ErrInvalidPayload, err)
	}
	out.TeamIDs = make([]int32, 0, teamCount)
	for i := 0; i < int(teamCount); i++ {
		id, e := r.ReadInt32()
		if e != nil {
			return nil, fmt.Errorf("%w: devil team[%d] id: %v", ErrInvalidPayload, i, e)
		}
		if _, e = r.ReadInt32(); e != nil {
			return nil, fmt.Errorf("%w: devil team[%d] monster: %v", ErrInvalidPayload, i, e)
		}
		out.TeamIDs = append(out.TeamIDs, id)
	}
	// records：[UByte log_type, [Long] var_list]
	recordCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil records count: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(recordCount); i++ {
		if _, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		n, e := r.ReadUint16()
		if e != nil {
			return nil, e
		}
		for j := 0; j < int(n); j++ {
			if _, err = r.ReadInt64(); err != nil {
				return nil, err
			}
		}
	}
	// refines：M5 六字段，M6/M7 五字段
	refineCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil refine count: %v", ErrInvalidPayload, err)
	}
	out.Refines = make([]DevilRefine, 0, refineCount)
	for i := 0; i < int(refineCount); i++ {
		var ref DevilRefine
		if missionType == DevilMissionMonsterGod {
			if ref.RoleID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if ref.Got, err = r.ReadInt32(); err != nil {
				return nil, err
			}
		} else {
			if ref.Got, err = r.ReadInt32(); err != nil {
				return nil, err
			}
		}
		if ref.CurrentBout, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if ref.NeedBout, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if ref.Week, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if ref.WeekMax, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.Refines = append(out.Refines, ref)
	}
	// 尾部：level_section / team_life / (show_buy_tips) / boxes
	if _, err = r.ReadInt32(); err != nil { // level_section
		return nil, err
	}
	if _, err = r.ReadInt32(); err != nil { // team_life
		return nil, err
	}
	if _, err = r.ReadInt32(); err != nil { // show_buy_tips（三类关卡均为 Int）
		return nil, err
	}
	boxCount, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.BoxCount = int(boxCount)
	return out, nil
}

func readDevilMember(r *Reader) (DevilMember, error) {
	// player_id, is_leader, level, nickname, life, head_id, is_leave, role_id,
	// revive_time, mission_id, area_id, boss_life, damage(Long), isComplete,
	// inspire_daoyuan, inspire_ingot, up_power(Long), has_shield, bout, is_substitute
	var m DevilMember
	var err error
	if m.PlayerID, err = r.ReadInt32(); err != nil {
		return m, err
	}
	if m.IsLeader, err = r.ReadUint8(); err != nil {
		return m, err
	}
	if _, err = r.ReadInt32(); err != nil { // level
		return m, err
	}
	if _, err = r.ReadString(); err != nil { // nickname
		return m, err
	}
	if m.Life, err = r.ReadUint8(); err != nil {
		return m, err
	}
	if _, err = r.ReadInt32(); err != nil { // head_id
		return m, err
	}
	if _, err = r.ReadUint8(); err != nil { // is_leave
		return m, err
	}
	if _, err = r.ReadInt32(); err != nil { // role_id
		return m, err
	}
	if _, err = r.ReadInt32(); err != nil { // revive_time
		return m, err
	}
	if m.MissionID, err = r.ReadInt32(); err != nil {
		return m, err
	}
	if m.AreaID, err = r.ReadInt32(); err != nil {
		return m, err
	}
	if _, err = r.ReadInt32(); err != nil { // boss_life
		return m, err
	}
	if _, err = r.ReadInt64(); err != nil { // damage
		return m, err
	}
	for i := 0; i < 3; i++ { // isComplete, inspire_daoyuan, inspire_ingot
		if _, err = r.ReadUint8(); err != nil {
			return m, err
		}
	}
	if _, err = r.ReadInt64(); err != nil { // up_power
		return m, err
	}
	if _, err = r.ReadUint8(); err != nil { // has_shield
		return m, err
	}
	if _, err = r.ReadInt32(); err != nil { // bout
		return m, err
	}
	if m.IsSubstitute, err = r.ReadUint8(); err != nil {
		return m, err
	}
	return m, nil
}

func skipDevilMember(r *Reader) error {
	_, err := readDevilMember(r)
	return err
}

func readDevilMembers(r *Reader) ([]DevilMember, error) {
	n, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]DevilMember, 0, n)
	for i := 0; i < int(n); i++ {
		m, e := readDevilMember(r)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, nil
}

func readDevilTeamIDs(r *Reader) ([]int32, error) {
	n, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]int32, 0, n)
	for i := 0; i < int(n); i++ {
		id, e := r.ReadInt32()
		if e != nil {
			return nil, e
		}
		if _, e = r.ReadInt32(); e != nil { // monster_id
			return nil, e
		}
		out = append(out, id)
	}
	return out, nil
}

func skipDevilRecords(r *Reader) error {
	n, err := r.ReadUint16()
	if err != nil {
		return err
	}
	for i := 0; i < int(n); i++ {
		if _, err = r.ReadUint8(); err != nil {
			return err
		}
		cnt, e := r.ReadUint16()
		if e != nil {
			return e
		}
		for j := 0; j < int(cnt); j++ {
			if _, err = r.ReadInt64(); err != nil {
				return err
			}
		}
	}
	return nil
}

func readDevilBoxes(r *Reader) ([]DevilBox, error) {
	n, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]DevilBox, 0, n)
	for i := 0; i < int(n); i++ {
		var b DevilBox
		if b.BoxID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if b.PlayerID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// ParseDevilMissionM1 解析第一关数据 (429/24)。
func ParseDevilMissionM1(payload []byte) (*DevilMissionM1Data, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DevilMissionM1Data{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil m1 result: %v", ErrInvalidPayload, err)
	}
	if out.Result != DevilResultSuccess {
		return out, nil
	}
	if out.Members, err = readDevilMembers(r); err != nil {
		return nil, fmt.Errorf("%w: devil m1 members: %v", ErrInvalidPayload, err)
	}
	if out.TeamIDs, err = readDevilTeamIDs(r); err != nil {
		return nil, fmt.Errorf("%w: devil m1 teams: %v", ErrInvalidPayload, err)
	}
	if err = skipDevilRecords(r); err != nil {
		return nil, fmt.Errorf("%w: devil m1 records: %v", ErrInvalidPayload, err)
	}
	if out.Boxes, err = readDevilBoxes(r); err != nil {
		return nil, fmt.Errorf("%w: devil m1 boxes: %v", ErrInvalidPayload, err)
	}
	if out.KillNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil m1 kill_num: %v", ErrInvalidPayload, err)
	}
	if out.MaxKillNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil m1 max_kill_num: %v", ErrInvalidPayload, err)
	}
	_, _ = r.ReadInt32() // level_section
	return out, nil
}

// ParseDevilMissionM2 解析第二关数据 (429/32)。
// 顺序已核对 Mod_DevilExpedition_Base & DevilExpeditionData：members, areas, boxes, records, level_section。
func ParseDevilMissionM2(payload []byte) (*DevilMissionM2Data, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DevilMissionM2Data{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil m2 result: %v", ErrInvalidPayload, err)
	}
	if out.Result != DevilResultSuccess {
		return out, nil
	}
	if out.Members, err = readDevilMembers(r); err != nil {
		return nil, fmt.Errorf("%w: devil m2 members: %v", ErrInvalidPayload, err)
	}
	areaCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil m2 area count: %v", ErrInvalidPayload, err)
	}
	out.Areas = make([]DevilAreaM2, 0, areaCnt)
	for i := 0; i < int(areaCnt); i++ {
		var area DevilAreaM2
		if area.AreaID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: devil m2 area[%d] id: %v", ErrInvalidPayload, i, err)
		}
		doorCnt, e := r.ReadUint16()
		if e != nil {
			return nil, fmt.Errorf("%w: devil m2 area[%d] door count: %v", ErrInvalidPayload, i, e)
		}
		area.Doors = make([]DevilDoorM2, 0, doorCnt)
		for j := 0; j < int(doorCnt); j++ {
			var d DevilDoorM2
			if d.DoorID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if d.PlayerID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if d.IsFight, err = r.ReadUint8(); err != nil {
				return nil, err
			}
			if d.IsReal, err = r.ReadUint8(); err != nil {
				return nil, err
			}
			area.Doors = append(area.Doors, d)
		}
		out.Areas = append(out.Areas, area)
	}
	if out.Boxes, err = readDevilBoxes(r); err != nil {
		return nil, fmt.Errorf("%w: devil m2 boxes: %v", ErrInvalidPayload, err)
	}
	if err = skipDevilRecords(r); err != nil {
		return nil, fmt.Errorf("%w: devil m2 records: %v", ErrInvalidPayload, err)
	}
	_, _ = r.ReadInt32() // level_section
	return out, nil
}

// ParseDevilMissionM3 解析第三关数据 (429/50)。
func ParseDevilMissionM3(payload []byte) (*DevilMissionM3Data, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DevilMissionM3Data{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil m3 result: %v", ErrInvalidPayload, err)
	}
	if out.Result != DevilResultSuccess {
		return out, nil
	}
	if out.Members, err = readDevilMembers(r); err != nil {
		return nil, fmt.Errorf("%w: devil m3 members: %v", ErrInvalidPayload, err)
	}
	if out.TeamIDs, err = readDevilTeamIDs(r); err != nil {
		return nil, fmt.Errorf("%w: devil m3 teams: %v", ErrInvalidPayload, err)
	}
	if err = skipDevilRecords(r); err != nil {
		return nil, fmt.Errorf("%w: devil m3 records: %v", ErrInvalidPayload, err)
	}
	if out.Boxes, err = readDevilBoxes(r); err != nil {
		return nil, fmt.Errorf("%w: devil m3 boxes: %v", ErrInvalidPayload, err)
	}
	insCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: devil m3 inscription count: %v", ErrInvalidPayload, err)
	}
	out.Inscriptions = make([]DevilInscriptionM3, 0, insCnt)
	for i := 0; i < int(insCnt); i++ {
		var ins DevilInscriptionM3
		if ins.TeamID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if ins.IsHide, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		out.Inscriptions = append(out.Inscriptions, ins)
	}
	if out.GetClueTimes, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil m3 clue_times: %v", ErrInvalidPayload, err)
	}
	_, _ = r.ReadInt32() // level_section
	return out, nil
}

// ParseDevilMissionM4 解析第四关 Boss 数据 (429/37)。
func ParseDevilMissionM4(payload []byte) (*DevilMissionM4Data, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DevilMissionM4Data{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: devil m4 result: %v", ErrInvalidPayload, err)
	}
	if out.Result != DevilResultSuccess {
		return out, nil
	}
	if out.Members, err = readDevilMembers(r); err != nil {
		return nil, fmt.Errorf("%w: devil m4 members: %v", ErrInvalidPayload, err)
	}
	if err = skipDevilRecords(r); err != nil {
		return nil, fmt.Errorf("%w: devil m4 records: %v", ErrInvalidPayload, err)
	}
	if out.BossID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil m4 boss_id: %v", ErrInvalidPayload, err)
	}
	if _, err = r.ReadInt32(); err != nil { // level_section
		return nil, err
	}
	if out.TeamLife, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: devil m4 team_life: %v", ErrInvalidPayload, err)
	}
	if out.BossMaxHP, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("%w: devil m4 boss_max_hp: %v", ErrInvalidPayload, err)
	}
	if out.BossHP, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("%w: devil m4 boss_hp: %v", ErrInvalidPayload, err)
	}
	_, _ = r.ReadInt32() // boss_dec_rate
	return out, nil
}

// DevilResultText 返回魔界远征结果码文本。
func DevilResultText(code uint8) string {
	switch code {
	case DevilActivityOpen:
		return "活动开放"
	case DevilActivityClose:
		return "活动关闭"
	case DevilResultSuccess:
		return "成功"
	case DevilResultFailed:
		return "失败"
	case DevilResultNotEnoughItem:
		return "屠魔令不足"
	case DevilResultHaveTeam:
		return "已在队伍中"
	case DevilResultBossDead:
		return "Boss 已被击杀"
	case DevilResultNotEnoughDaoYuan:
		return "道缘不足"
	case DevilResultIsDead:
		return "角色已阵亡"
	case DevilResultMaxKill:
		return "已达本关击杀上限"
	case DevilResultNotComplete:
		return "当前关卡尚未完成"
	case DevilResultNotGetAward:
		return "尚未领取本关宝箱"
	case DevilResultFight:
		return "触发战斗"
	case DevilResultItemPackFull:
		return "背包已满"
	case DevilResultAlreadyFight:
		return "已战斗过"
	case DevilResultNoLife:
		return "没有生命次数"
	case DevilResultMonsterTeamDead:
		return "怪物队伍已被击败"
	case DevilResultNoTimes:
		return "次数不足"
	case DevilResultNoFastTimes:
		return "快速挑战次数不足"
	default:
		return "未知结果码"
	}
}

// BuildDevilMatchPanelResultPacket 构造匹配面板回包，供离线 mock 与单测使用。
func BuildDevilMatchPanelResultPacket(p DevilMatchPanel) *Packet {
	w := NewWriter()
	w.WriteUint8(p.Result)
	w.WriteUint8(p.IsComplete)
	w.WriteInt32(0) // boss_id
	w.WriteInt64(0) // max_health
	w.WriteInt64(0) // left_health
	w.WriteInt32(p.LevelSection)
	w.WriteInt64(0) // total_hurt
	w.WriteInt64(0) // top_hurt
	w.WriteInt32(0) // total_times
	w.WriteInt32(p.TumoLingNum)
	w.WriteInt32(p.LeftJoin)
	w.WriteInt32(0) // top_bout
	w.WriteInt32(0) // total_bout
	w.WriteUint16(uint16(len(p.Souls)))
	for _, s := range p.Souls {
		w.WriteInt32(s.RoleID)
		w.WriteInt32(s.TotalSoul)
		w.WriteInt32(s.WeekSoul)
		w.WriteInt32(s.WeekMaxSoul)
	}
	w.WriteUint16(0) // team_arr
	if p.IsUnlock == 0 {
		p.IsUnlock = 1
	}
	w.WriteUint8(p.IsUnlock)
	w.WriteInt32(p.FastTimes)
	w.WriteUint8(p.FastNeedSoul)
	w.WriteUint8(0) // qijue_open
	w.WriteInt32(p.TotalStone)
	w.WriteInt32(p.WeekStone)
	w.WriteInt32(p.WeekStoneMax)
	w.WriteInt32(p.TotalStone2)
	w.WriteInt32(p.WeekStone2)
	w.WriteInt32(p.WeekStone2Max)
	return NewPacket(ActionIDDevilMatchPanel, w.Bytes())
}

// BuildDevilMissionDataResultPacket 构造关卡数据回包，供离线 mock 与单测使用。
func BuildDevilMissionDataResultPacket(missionType uint8, result uint8, teams []int32, refines []DevilRefine) *Packet {
	w := NewWriter()
	w.WriteUint8(result)
	w.WriteUint16(0) // members
	w.WriteUint16(uint16(len(teams)))
	for _, id := range teams {
		w.WriteInt32(id)
		w.WriteInt32(0)
	}
	w.WriteUint16(0) // records
	w.WriteUint16(uint16(len(refines)))
	for _, r := range refines {
		if missionType == DevilMissionMonsterGod {
			w.WriteInt32(r.RoleID)
			w.WriteInt32(r.Got)
		} else {
			w.WriteInt32(r.Got)
		}
		w.WriteInt32(r.CurrentBout)
		w.WriteInt32(r.NeedBout)
		w.WriteInt32(r.Week)
		w.WriteInt32(r.WeekMax)
	}
	w.WriteInt32(0)  // level_section
	w.WriteInt32(0)  // team_life
	w.WriteInt32(0)  // show_buy_tips
	w.WriteUint16(0) // boxes
	return NewPacket(DevilMissionDataAction(missionType), w.Bytes())
}

func writeDevilMember(w *Writer, m DevilMember) {
	w.WriteInt32(m.PlayerID)
	w.WriteUint8(m.IsLeader)
	w.WriteInt32(0)  // level
	w.WriteString("") // nickname
	w.WriteUint8(m.Life)
	w.WriteInt32(0) // head_id
	w.WriteUint8(0) // is_leave
	w.WriteInt32(0) // role_id
	w.WriteInt32(0) // revive_time
	w.WriteInt32(m.MissionID)
	w.WriteInt32(m.AreaID)
	w.WriteInt32(0) // boss_life
	w.WriteInt64(0) // damage
	w.WriteUint8(0) // isComplete
	w.WriteUint8(0) // inspire_daoyuan
	w.WriteUint8(0) // inspire_ingot
	w.WriteInt64(0) // up_power
	w.WriteUint8(0) // has_shield
	w.WriteInt32(0) // bout
	w.WriteUint8(m.IsSubstitute)
}

// BuildDevilMissionM1ResultPacket 构造第一关数据回包（供单测使用）。
func BuildDevilMissionM1ResultPacket(d DevilMissionM1Data) *Packet {
	w := NewWriter()
	w.WriteUint8(d.Result)
	if d.Result == DevilResultSuccess {
		w.WriteUint16(uint16(len(d.Members)))
		for _, m := range d.Members {
			writeDevilMember(w, m)
		}
		w.WriteUint16(uint16(len(d.TeamIDs)))
		for _, id := range d.TeamIDs {
			w.WriteInt32(id)
			w.WriteInt32(0)
		}
		w.WriteUint16(0) // records
		w.WriteUint16(uint16(len(d.Boxes)))
		for _, b := range d.Boxes {
			w.WriteInt32(b.BoxID)
			w.WriteInt32(b.PlayerID)
		}
		w.WriteInt32(d.KillNum)
		w.WriteInt32(d.MaxKillNum)
		w.WriteInt32(0) // level_section
	}
	return NewPacket(ActionIDDevilGetMissionDataM1, w.Bytes())
}

// BuildDevilMissionM2ResultPacket 构造第二关数据回包（供单测使用）。
func BuildDevilMissionM2ResultPacket(d DevilMissionM2Data) *Packet {
	w := NewWriter()
	w.WriteUint8(d.Result)
	if d.Result == DevilResultSuccess {
		w.WriteUint16(uint16(len(d.Members)))
		for _, m := range d.Members {
			writeDevilMember(w, m)
		}
		w.WriteUint16(uint16(len(d.Areas)))
		for _, a := range d.Areas {
			w.WriteInt32(a.AreaID)
			w.WriteUint16(uint16(len(a.Doors)))
			for _, door := range a.Doors {
				w.WriteInt32(door.DoorID)
				w.WriteInt32(door.PlayerID)
				w.WriteUint8(door.IsFight)
				w.WriteUint8(door.IsReal)
			}
		}
		w.WriteUint16(uint16(len(d.Boxes)))
		for _, b := range d.Boxes {
			w.WriteInt32(b.BoxID)
			w.WriteInt32(b.PlayerID)
		}
		w.WriteUint16(0) // records
		w.WriteInt32(0)  // level_section
	}
	return NewPacket(ActionIDDevilGetMissionDataM2, w.Bytes())
}

// BuildDevilMissionM3ResultPacket 构造第三关数据回包（供单测使用）。
func BuildDevilMissionM3ResultPacket(d DevilMissionM3Data) *Packet {
	w := NewWriter()
	w.WriteUint8(d.Result)
	if d.Result == DevilResultSuccess {
		w.WriteUint16(uint16(len(d.Members)))
		for _, m := range d.Members {
			writeDevilMember(w, m)
		}
		w.WriteUint16(uint16(len(d.TeamIDs)))
		for _, id := range d.TeamIDs {
			w.WriteInt32(id)
			w.WriteInt32(0)
		}
		w.WriteUint16(0) // records
		w.WriteUint16(uint16(len(d.Boxes)))
		for _, b := range d.Boxes {
			w.WriteInt32(b.BoxID)
			w.WriteInt32(b.PlayerID)
		}
		w.WriteUint16(uint16(len(d.Inscriptions)))
		for _, ins := range d.Inscriptions {
			w.WriteInt32(ins.TeamID)
			w.WriteUint8(ins.IsHide)
		}
		w.WriteUint8(d.GetClueTimes)
		w.WriteInt32(0) // level_section
	}
	return NewPacket(ActionIDDevilGetMissionDataM3, w.Bytes())
}

// BuildDevilMissionM4ResultPacket 构造第四关 Boss 数据回包（供单测使用）。
func BuildDevilMissionM4ResultPacket(d DevilMissionM4Data) *Packet {
	w := NewWriter()
	w.WriteUint8(d.Result)
	if d.Result == DevilResultSuccess {
		w.WriteUint16(uint16(len(d.Members)))
		for _, m := range d.Members {
			writeDevilMember(w, m)
		}
		w.WriteUint16(0) // records
		w.WriteInt32(d.BossID)
		w.WriteInt32(0) // level_section
		w.WriteInt32(d.TeamLife)
		w.WriteInt64(d.BossMaxHP)
		w.WriteInt64(d.BossHP)
		w.WriteInt32(0) // boss_dec_rate
	}
	return NewPacket(ActionIDDevilGetMissionDataM4, w.Bytes())
}
