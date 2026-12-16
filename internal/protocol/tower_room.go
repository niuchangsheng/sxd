// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化与大端序编解码。
//
// 本文件实现全网伏魔塔 (Mod_ServerTower_Base, Module 341 / 0x0155) 协议编解码。
// 协议定义对齐官方 docs/protocol/actions.json::Mod_ServerTower_Base 与实机抓包/探针样本：
//
//	341/0  (0x01550000)  get_open_flag                -> [UByte flag: 2=OPEN, 3=CLOSE]
//	341/1  (0x01550001)  open_panel                   -> [UByte result, Int score, Byte reward_times, Byte box_times, [team...]]
//	341/2  (0x01550002)  close_panel                  -> [UByte result]
//	341/4  (0x01550004)  create_team                  -> [UByte result, Int team_id, Byte status, [member...]]
//	341/5  (0x01550005)  join_team                    -> [UByte result, Int team_id, Byte status, [member...]]
//	341/6  (0x01550006)  leave_team                   -> [UByte result]
//	341/9  (0x01550009)  helper_role_list             -> [[Int player_role_id, Short role_id, Short level, UByte status]]
//	341/10 (0x0155000A)  choose_role                  -> [UByte result]
//	341/12 (0x0155000C)  enter_tower                  -> [UByte result]
//	341/13 (0x0155000D)  start_challenge              -> [UByte result]
//	341/14 (0x0155000E)  notify_war_result            -> 战报推送 (含胜者 ID 与下一层号)
//	341/15 (0x0155000F)  enter_next_floor             -> [UByte result]
//	341/17 (0x01550011)  notify_all_enter_next_floor  -> [Byte floor]
//	341/18 (0x01550012)  get_exchange_info            -> [Int score, Int reset_ts, [award...]]
//	341/20 (0x01550014)  quit_team                    -> [UByte result]
//
// 结果码遵循 Mod_ServerTower_Base.consts: 2=OPEN, 3=CLOSE, 4=SUCCESS, 5=FAILED。
package protocol

import (
	"encoding/binary"
	"fmt"
)

// ModuleTowerRoom 全网伏魔塔模块编号 (Mod_ServerTower_Base, 0x0155)。
const ModuleTowerRoom uint16 = 341

// TowerRoomDailyRewardLimit 全网伏魔塔每日铜钱/积分与宝箱奖励次数上限（均为 10 次）。
const TowerRoomDailyRewardLimit = 10

// 模块 341 动作编号。
const (
	// ActionIDTowerRoomOpenFlag 查询活动开放状态 (341/0 get_open_flag)。
	ActionIDTowerRoomOpenFlag uint32 = 0x01550000
	// ActionIDTowerRoomOpen 入口/面板动作 (341/1 open_panel)。
	ActionIDTowerRoomOpen uint32 = 0x01550001
	// ActionIDTowerRoomClose 关闭面板 (341/2 close_panel)。
	ActionIDTowerRoomClose uint32 = 0x01550002
	// ActionIDTowerRoomCreate 创建队伍/房间 (341/4 create_team)。
	ActionIDTowerRoomCreate uint32 = 0x01550004
	// ActionIDTowerRoomJoin 加入队伍 (341/5 join_team)。
	ActionIDTowerRoomJoin uint32 = 0x01550005
	// ActionIDTowerRoomLeave 离开未开战队伍 (341/6 leave_team)。
	ActionIDTowerRoomLeave uint32 = 0x01550006
	// ActionIDTowerRoomHelperRoles 助战伙伴列表 (341/9 helper_role_list)。
	ActionIDTowerRoomHelperRoles uint32 = 0x01550009
	// ActionIDTowerRoomChooseRole 选择助战伙伴 (341/10 choose_role)。
	ActionIDTowerRoomChooseRole uint32 = 0x0155000A
	// ActionIDTowerRoomEnterTower 进入伏魔塔 (341/12 enter_tower)。
	ActionIDTowerRoomEnterTower uint32 = 0x0155000C
	// ActionIDTowerRoomUnseal 历史兼容别名，等价于 ActionIDTowerRoomEnterTower (341/12)。
	ActionIDTowerRoomUnseal uint32 = ActionIDTowerRoomEnterTower
	// ActionIDTowerRoomStartChallenge 发起当前层挑战 (341/13 start_challenge)。
	ActionIDTowerRoomStartChallenge uint32 = 0x0155000D
	// ActionIDTowerRoomNext 历史兼容别名，等价于 ActionIDTowerRoomStartChallenge (341/13)。
	ActionIDTowerRoomNext uint32 = ActionIDTowerRoomStartChallenge
	// ActionIDTowerRoomBattleReport 战斗结果推送 (341/14 notify_war_result)，服务端主动下发。
	ActionIDTowerRoomBattleReport uint32 = 0x0155000E
	// ActionIDTowerRoomEnterNextFloor 进入下一层 (341/15 enter_next_floor)。
	ActionIDTowerRoomEnterNextFloor uint32 = 0x0155000F
	// ActionIDTowerRoomStartBattle 历史兼容别名，等价于 ActionIDTowerRoomEnterNextFloor (341/15)。
	ActionIDTowerRoomStartBattle uint32 = ActionIDTowerRoomEnterNextFloor
	// ActionIDTowerRoomResultNotify 全员进入下一层通知 (341/17 notify_all_enter_next_floor)，服务端主动下发。
	ActionIDTowerRoomResultNotify uint32 = 0x01550011
	// ActionIDTowerRoomExchangeInfo 积分兑换信息 (341/18 get_exchange_info)。
	ActionIDTowerRoomExchangeInfo uint32 = 0x01550012
	// ActionIDTowerRoomQuitTeam 退出塔内队伍 (341/20 quit_team)。
	ActionIDTowerRoomQuitTeam uint32 = 0x01550014
)

// Mod_ServerTower_Base 状态与结果码常量。
const (
	// TowerRoomFlagOpen 活动已开放 (341/0 返回值)。
	TowerRoomFlagOpen uint8 = 2
	// TowerRoomFlagClose 活动已关闭 (341/0 返回值)。
	TowerRoomFlagClose uint8 = 3
	// TowerRoomResultSuccess 房间/挑战流程成功结果码。
	TowerRoomResultSuccess uint8 = 4
	// TowerRoomResultFailed 通用失败（未开放、已在塔内队伍中、已达顶层等）。
	TowerRoomResultFailed uint8 = 5
	// TowerRoomResultNotOpen 历史兼容别名，等价于 TowerRoomResultFailed (5)。
	TowerRoomResultNotOpen uint8 = TowerRoomResultFailed
	// TowerRoomResultInvalidTeamID 无效队伍 ID。
	TowerRoomResultInvalidTeamID uint8 = 9
	// TowerRoomResultFullMember 队伍已满。
	TowerRoomResultFullMember uint8 = 10
	// TowerRoomResultIsBegin 队伍已开战。
	TowerRoomResultIsBegin uint8 = 11
	// TowerRoomResultAlreadyJoined 已在队伍中。
	TowerRoomResultAlreadyJoined uint8 = 12
	// TowerRoomResultNotInTeam 未在队伍中。
	TowerRoomResultNotInTeam uint8 = 13
	// TowerRoomResultNotLeader 非队长。
	TowerRoomResultNotLeader uint8 = 14
	// TowerRoomResultMemberCountLimit 人数不满足限制。
	TowerRoomResultMemberCountLimit uint8 = 23
	// TowerRoomResultLackOfScore 积分不足。
	TowerRoomResultLackOfScore uint8 = 24
	// TowerRoomResultTimesLimit 次数上限。
	TowerRoomResultTimesLimit uint8 = 25

	// 助战伙伴状态码 (341/9 helper_role_list)。
	TowerRoomRoleStatusDeploy   uint8 = 20
	TowerRoomRoleStatusNoDeploy uint8 = 21
	TowerRoomRoleStatusReplace  uint8 = 22
)

// BuildTowerRoomOpenFlagPacket 构造活动开放状态查询封包 (341/0 get_open_flag)。
func BuildTowerRoomOpenFlagPacket() *Packet {
	return NewPacket(ActionIDTowerRoomOpenFlag, nil)
}

// BuildTowerRoomOpenPacket 构造房间入口/面板封包 (341/1 open_panel)。
func BuildTowerRoomOpenPacket(prevAct uint32) *Packet {
	return buildTowerRoomPacket(ActionIDTowerRoomOpen, prevAct)
}

// BuildTowerRoomClosePacket 构造关闭面板封包 (341/2 close_panel)。
func BuildTowerRoomClosePacket() *Packet {
	return NewPacket(ActionIDTowerRoomClose, nil)
}

// BuildTowerRoomCreatePacket 构造创建房间封包 (341/4 create_team)。
func BuildTowerRoomCreatePacket(prevAct uint32) *Packet {
	return buildTowerRoomPacket(ActionIDTowerRoomCreate, prevAct)
}

// BuildTowerRoomLeaveTeamPacket 构造离开未开战队伍封包 (341/6 leave_team)。
func BuildTowerRoomLeaveTeamPacket() *Packet {
	return NewPacket(ActionIDTowerRoomLeave, nil)
}

// BuildTowerRoomHelperRolesPacket 构造助战伙伴列表查询封包 (341/9 helper_role_list)。
func BuildTowerRoomHelperRolesPacket() *Packet {
	return NewPacket(ActionIDTowerRoomHelperRoles, nil)
}

// BuildTowerRoomChooseRolePacket 构造选择助战伙伴封包 (341/10 choose_role)。
func BuildTowerRoomChooseRolePacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacket(ActionIDTowerRoomChooseRole, w.Bytes())
}

// BuildTowerRoomEnterTowerPacket 构造进入伏魔塔封包 (341/12 enter_tower)。
func BuildTowerRoomEnterTowerPacket(prevAct uint32) *Packet {
	return buildTowerRoomPacket(ActionIDTowerRoomEnterTower, prevAct)
}

// BuildTowerRoomUnsealPacket 历史兼容别名，构造进入伏魔塔封包 (341/12)。
func BuildTowerRoomUnsealPacket(prevAct uint32) *Packet {
	return BuildTowerRoomEnterTowerPacket(prevAct)
}

// BuildTowerRoomStartChallengePacket 构造开始当前层挑战封包 (341/13 start_challenge)。
func BuildTowerRoomStartChallengePacket(prevAct uint32) *Packet {
	return buildTowerRoomPacket(ActionIDTowerRoomStartChallenge, prevAct)
}

// BuildTowerRoomNextPacket 历史兼容别名，构造开始当前层挑战封包 (341/13)。
func BuildTowerRoomNextPacket(prevAct uint32) *Packet {
	return BuildTowerRoomStartChallengePacket(prevAct)
}

// BuildTowerRoomEnterNextFloorPacket 构造进入下一层封包 (341/15 enter_next_floor)。
func BuildTowerRoomEnterNextFloorPacket(prevAct uint32) *Packet {
	return buildTowerRoomPacket(ActionIDTowerRoomEnterNextFloor, prevAct)
}

// BuildTowerRoomStartBattlePacket 历史兼容别名，构造进入下一层封包 (341/15)。
func BuildTowerRoomStartBattlePacket(prevAct uint32) *Packet {
	return BuildTowerRoomEnterNextFloorPacket(prevAct)
}

// BuildTowerRoomQuitTeamPacket 构造退出塔内队伍封包 (341/20 quit_team)。
func BuildTowerRoomQuitTeamPacket() *Packet {
	return NewPacket(ActionIDTowerRoomQuitTeam, nil)
}

func buildTowerRoomPacket(actionID, prevAct uint32) *Packet {
	if prevAct == 0 {
		prevAct = ActionIDTownEnter
	}
	w := NewWriter()
	w.WriteUint32(prevAct)
	return NewPacketWithAutoPrevActTail(actionID, w.Bytes())
}

// ParseTowerRoomOpenFlag 解析 341/0 get_open_flag 回包 ([UByte flag])。
func ParseTowerRoomOpenFlag(payload []byte) (uint8, error) {
	if len(payload) < 1 {
		return 0, fmt.Errorf("全网伏魔塔开放状态回包为空")
	}
	return payload[0], nil
}

// TowerRoomTeamSummary 表示 341/1 open_panel 列表中的待开战队伍条目。
type TowerRoomTeamSummary struct {
	TeamID      int32
	LeaderName  string
	ServerName  string
	Platform    string
	LeaderLevel int16
	MemberCount uint8
	Extra       int16
}

// TowerRoomPanel 表示 341/1 open_panel 面板解析结果。
type TowerRoomPanel struct {
	Result      uint8
	Score       int32
	RewardTimes int8 // 今日已获铜钱/积分次数 (上限 10)
	BoxTimes    int8 // 今日已获宝箱次数 (上限 10)
	Teams       []TowerRoomTeamSummary
}

// ParseTowerRoomPanel 解析 341/1 open_panel 回包。
// 线格式: [UByte result, Int score, Byte reward_times, Byte box_times,
//   Array<[Int team_id, String leader, String server, String platform, Short level, Byte members, Short extra]>]
func ParseTowerRoomPanel(payload []byte) (*TowerRoomPanel, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("全网伏魔塔面板回包为空")
	}
	r := NewReader(payload)
	result, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("全网伏魔塔面板结果码读取失败: %w", err)
	}
	panel := &TowerRoomPanel{Result: result}
	if result != TowerRoomResultSuccess && len(payload) < 7 {
		return panel, nil
	}
	if len(payload) < 7 {
		return nil, fmt.Errorf("全网伏魔塔面板回包过短: %d", len(payload))
	}
	if panel.Score, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("全网伏魔塔积分读取失败: %w", err)
	}
	rt, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("全网伏魔塔奖励次数读取失败: %w", err)
	}
	panel.RewardTimes = int8(rt)
	bt, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("全网伏魔塔宝箱次数读取失败: %w", err)
	}
	panel.BoxTimes = int8(bt)
	if r.Remaining() >= 2 {
		count, err := r.ReadUint16()
		if err != nil {
			return panel, nil
		}
		panel.Teams = make([]TowerRoomTeamSummary, 0, count)
		for i := 0; i < int(count); i++ {
			var tm TowerRoomTeamSummary
			if tm.TeamID, err = r.ReadInt32(); err != nil {
				break
			}
			if tm.LeaderName, err = r.ReadString(); err != nil {
				break
			}
			if tm.ServerName, err = r.ReadString(); err != nil {
				break
			}
			if tm.Platform, err = r.ReadString(); err != nil {
				break
			}
			lvl, err := r.ReadUint16()
			if err != nil {
				break
			}
			tm.LeaderLevel = int16(lvl)
			if tm.MemberCount, err = r.ReadUint8(); err != nil {
				break
			}
			extra, err := r.ReadUint16()
			if err != nil {
				break
			}
			tm.Extra = int16(extra)
			panel.Teams = append(panel.Teams, tm)
		}
	}
	return panel, nil
}

// TowerRoomCreateResult 表示创建房间回包 (341/4 create_team) 解析结果。
type TowerRoomCreateResult struct {
	// Result 结果码，4 = SUCCESS
	Result uint8
	// RoomID 房间编号 (回包第 2~5 字节)
	RoomID int32
	// Status 队伍状态/初始层号
	Status uint8
	// HasMemberSnapshot 是否包含成员快照
	HasMemberSnapshot bool
	// PartnerRoleID 队长当前已选助战伙伴的 RoleID (0 表示尚未选择助战伙伴)
	PartnerRoleID uint16
	// Raw 原始载荷
	Raw []byte
}

// ParseTowerRoomCreateResult 解析创建房间回包 (341/4)。
func ParseTowerRoomCreateResult(payload []byte) (*TowerRoomCreateResult, error) {
	if len(payload) < 5 {
		return nil, fmt.Errorf("房间创建回包过短: %d", len(payload))
	}
	r := NewReader(payload)
	res := &TowerRoomCreateResult{Raw: payload}
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("房间创建结果码读取失败: %w", err)
	}
	if res.RoomID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("房间编号读取失败: %w", err)
	}
	// 可选解析成员快照，提取队长当前配置的助战伙伴 RoleID。
	// 线格式: [Byte status, Uint16 count, [Byte pos, Int playerID, Str nick, Str server, Str platform, Short lvl, Short stamina, Short partnerRoleID, ...]]
	if res.Result == TowerRoomResultSuccess && r.Remaining() >= 3 {
		status, sErr := r.ReadUint8()
		count, cErr := r.ReadUint16()
		if sErr == nil && cErr == nil {
			res.Status = status
			if count > 0 {
				if _, e := r.ReadUint8(); e == nil { // pos
					if _, e = r.ReadInt32(); e == nil { // playerID
						if _, e = r.ReadString(); e == nil { // nick
							if _, e = r.ReadString(); e == nil { // server
								if _, e = r.ReadString(); e == nil { // platform
									if _, e = r.ReadUint16(); e == nil { // level
										if _, e = r.ReadUint16(); e == nil { // stamina
											if partner, e := r.ReadUint16(); e == nil {
												res.HasMemberSnapshot = true
												res.PartnerRoleID = partner
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	return res, nil
}

// TowerRoomHelperRole 表示 341/9 helper_role_list 中的可助战伙伴。
type TowerRoomHelperRole struct {
	PlayerRoleID int32
	RoleID       uint16
	Level        uint16
	Status       uint8 // 20=DEPLOY, 21=NODEPLOY, 22=REPLACE
}

// ParseTowerRoomHelperRoles 解析 341/9 helper_role_list 回包。
func ParseTowerRoomHelperRoles(payload []byte) ([]TowerRoomHelperRole, error) {
	if len(payload) < 2 {
		return nil, fmt.Errorf("助战伙伴列表回包过短: %d", len(payload))
	}
	r := NewReader(payload)
	count, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("助战伙伴数量读取失败: %w", err)
	}
	roles := make([]TowerRoomHelperRole, 0, count)
	for i := 0; i < int(count); i++ {
		var hr TowerRoomHelperRole
		if hr.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("助战伙伴[%d] player_role_id 读取失败: %w", i, err)
		}
		if hr.RoleID, err = r.ReadUint16(); err != nil {
			return nil, fmt.Errorf("助战伙伴[%d] role_id 读取失败: %w", i, err)
		}
		if hr.Level, err = r.ReadUint16(); err != nil {
			return nil, fmt.Errorf("助战伙伴[%d] level 读取失败: %w", i, err)
		}
		if hr.Status, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("助战伙伴[%d] status 读取失败: %w", i, err)
		}
		roles = append(roles, hr)
	}
	return roles, nil
}

// TowerRoomWarResult 表示 341/14 notify_war_result 推送的关键胜负与层数信息。
type TowerRoomWarResult struct {
	BattleCount uint16
	WinnerID    int32 // 等于 RoomID 表示己方胜利；-1 表示战败
	NextFloor   uint8 // 胜利时为下一层编号 (2..10) 或 0 (第 10 层通关)；战败时保持当前层
}

// ParseTowerRoomWarResult 解析 341/14 notify_war_result 推送。
func ParseTowerRoomWarResult(payload []byte) (*TowerRoomWarResult, error) {
	if len(payload) < 8 {
		return nil, fmt.Errorf("全网伏魔塔战报推送过短: %d", len(payload))
	}
	cnt := binary.BigEndian.Uint16(payload[0:2])
	if cnt == 0 {
		return nil, fmt.Errorf("全网伏魔塔战报推送场次为 0")
	}
	winner := int32(binary.BigEndian.Uint32(payload[3:7]))
	nextFloor := payload[len(payload)-1]
	return &TowerRoomWarResult{
		BattleCount: cnt,
		WinnerID:    winner,
		NextFloor:   nextFloor,
	}, nil
}

// TowerRoomResultText 返回房间流程结果码文本。
func TowerRoomResultText(code uint8) string {
	switch code {
	case TowerRoomFlagOpen:
		return "活动已开放"
	case TowerRoomFlagClose:
		return "活动未开放"
	case TowerRoomResultSuccess:
		return "成功"
	case TowerRoomResultFailed:
		return "失败（未开放或已在队伍/已达上限）"
	case TowerRoomResultInvalidTeamID:
		return "无效队伍编号"
	case TowerRoomResultFullMember:
		return "队伍已满"
	case TowerRoomResultIsBegin:
		return "队伍已开始挑战"
	case TowerRoomResultAlreadyJoined:
		return "已在队伍中"
	case TowerRoomResultNotInTeam:
		return "未在队伍中"
	case TowerRoomResultNotLeader:
		return "非队长"
	case TowerRoomResultMemberCountLimit:
		return "队伍人数限制"
	case TowerRoomResultLackOfScore:
		return "积分不足"
	case TowerRoomResultTimesLimit:
		return "次数已达上限"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}
