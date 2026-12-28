// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件补全「诸法洞天（远征洞天）」协议 (Mod_EndlessExpedition_Base, Module 797 / 0x031D, Actions 1..14)。
// 依据官方 Main.swf (com.protocols.Mod_EndlessExpedition_Base / com.datas.EndlessExpeditionData /
// com.views.endless_expedition.EndlessExpeditionMapView / EndlessExpeditionBoxRewardView)：
//   - mission_panel      Act 1  -> 0x031D0001  查询当前关卡、通关状态、可否斩杀 (quick_flag) 与未领宝箱数
//   - quick_pass         Act 3  -> 0x031D0003  [Int mission_id] 斩杀当前关卡（需 quick_flag != 0）
//   - challenge          Act 4  -> 0x031D0004  [Int mission_id] 正常挑战当前关卡（返回战报）
//   - left_award_list    Act 6  -> 0x031D0006  查询未领通关宝箱列表
//   - get_mission_award  Act 7  -> 0x031D0007  [Int mission_id] 领取指定关卡宝箱奖励（消耗体力，0 元宝）
//   - get_left_award     Act 8  -> 0x031D0008  一键领取遗留宝箱奖励（消耗体力，0 元宝）
//   - farest_pass_panel  Act 9  -> 0x031D0009  查询远征进度里程碑首通奖励面板
//   - get_pass_award     Act 10 -> 0x031D000A  [Int mission_id] 免费领取已达成的进度首通奖励
//   - enter_next_mission Act 14 -> 0x031D000E  通关后传送进入下一关
package protocol

import "fmt"

const (
	// ActionIDZhufaMissionPanel 查询诸法洞天（远征洞天）主面板 (797/1)
	ActionIDZhufaMissionPanel uint32 = 0x031D0001
	// ActionIDZhufaMissionInfo 查询关卡信息 (797/2)
	ActionIDZhufaMissionInfo uint32 = 0x031D0002
	// ActionIDZhufaQuickPass 斩杀当前关卡 (797/3)
	ActionIDZhufaQuickPass uint32 = 0x031D0003
	// ActionIDZhufaChallenge 正常挑战当前关卡 (797/4)
	ActionIDZhufaChallenge uint32 = 0x031D0004
	// ActionIDZhufaLeftAwardList 查询未领取宝箱列表 (797/6)
	ActionIDZhufaLeftAwardList uint32 = 0x031D0006
	// ActionIDZhufaGetMissionAward 领取当前关卡宝箱奖励 (797/7)
	ActionIDZhufaGetMissionAward uint32 = 0x031D0007
	// ActionIDZhufaGetLeftAward 一键领取遗留宝箱奖励 (797/8)
	ActionIDZhufaGetLeftAward uint32 = 0x031D0008
	// ActionIDZhufaFarestPassPanel 查询远征里程碑首通奖励面板 (797/9)
	ActionIDZhufaFarestPassPanel uint32 = 0x031D0009
	// ActionIDZhufaGetPassAward 领取里程碑首通奖励 (797/10)
	ActionIDZhufaGetPassAward uint32 = 0x031D000A
	// ActionIDZhufaEnterNextMission 进入下一关 (797/14)
	ActionIDZhufaEnterNextMission uint32 = 0x031D000E

	// ZhufaExpeditionMaxMissionID 官方 EndlessExpeditionTypeData.arrMission 总关数 (1..300)
	ZhufaExpeditionMaxMissionID int32 = 300
)

// Mod_EndlessExpedition_Base 补充结果码。
const (
	EndlessNotNormalMission uint8 = 3
	EndlessNotCompleted     uint8 = 4
)

// ZhufaMissionPanel 表示 797/1 mission_panel 响应。
type ZhufaMissionPanel struct {
	Result       uint8
	RegID        int32
	MissionID    int32
	PassFlag     bool
	GetAwardFlag bool
	QuickFlag    bool // true 表示当前关卡可斩杀 (quick_pass)
	LeftAwardNum int32
}

// IsAllCleared 返回是否已通关全部 300 关。
func (p *ZhufaMissionPanel) IsAllCleared() bool {
	if p == nil {
		return false
	}
	return p.MissionID >= ZhufaExpeditionMaxMissionID && p.PassFlag
}

// ZhufaPassAwardItem 表示 797/9 farest_pass_panel 中单条里程碑进度首通奖励。
type ZhufaPassAwardItem struct {
	MissionID int32
	GetFlag   bool // true 表示已领取
}

// ZhufaPassAwardPanel 表示 797/9 farest_pass_panel 响应。
type ZhufaPassAwardPanel struct {
	Result uint8
	Items  []ZhufaPassAwardItem
}

// BuildZhufaMissionPanelPacket 构造 797/1 查询远征洞天主面板封包。
func BuildZhufaMissionPanelPacket() *Packet {
	return NewPacket(ActionIDZhufaMissionPanel, nil)
}

// BuildZhufaQuickPassPacket 构造 797/3 斩杀封包。
func BuildZhufaQuickPassPacket(missionID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(missionID)
	return NewPacket(ActionIDZhufaQuickPass, w.Bytes())
}

// BuildZhufaChallengePacket 构造 797/4 正常挑战封包。
func BuildZhufaChallengePacket(missionID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(missionID)
	return NewPacket(ActionIDZhufaChallenge, w.Bytes())
}

// BuildZhufaGetMissionAwardPacket 构造 797/7 领取关卡宝箱封包。
func BuildZhufaGetMissionAwardPacket(missionID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(missionID)
	return NewPacket(ActionIDZhufaGetMissionAward, w.Bytes())
}

// BuildZhufaGetLeftAwardPacket 构造 797/8 一键领取遗留宝箱封包。
func BuildZhufaGetLeftAwardPacket() *Packet {
	return NewPacket(ActionIDZhufaGetLeftAward, nil)
}

// BuildZhufaFarestPassPanelPacket 构造 797/9 查询里程碑首通奖励面板封包。
func BuildZhufaFarestPassPanelPacket() *Packet {
	return NewPacket(ActionIDZhufaFarestPassPanel, nil)
}

// BuildZhufaGetPassAwardPacket 构造 797/10 领取里程碑首通奖励封包。
func BuildZhufaGetPassAwardPacket(missionID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(missionID)
	return NewPacket(ActionIDZhufaGetPassAward, w.Bytes())
}

// BuildZhufaEnterNextMissionPacket 构造 797/14 传送进入下一关封包。
func BuildZhufaEnterNextMissionPacket() *Packet {
	return NewPacket(ActionIDZhufaEnterNextMission, nil)
}

// ParseZhufaMissionPanel 解析 797/1 mission_panel 响应。
func ParseZhufaMissionPanel(payload []byte) (*ZhufaMissionPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &ZhufaMissionPanel{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: read zhufa mission_panel result: %v", ErrInvalidPayload, err)
	}
	if out.Result != EndlessSuccess && r.Remaining() < 24 {
		return out, nil
	}
	if out.RegID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read reg_id: %v", ErrInvalidPayload, err)
	}
	if out.MissionID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read mission_id: %v", ErrInvalidPayload, err)
	}
	passFlag, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("%w: read pass_flag: %v", ErrInvalidPayload, err)
	}
	getAwardFlag, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("%w: read get_award_flag: %v", ErrInvalidPayload, err)
	}
	quickFlag, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("%w: read quick_flag: %v", ErrInvalidPayload, err)
	}
	if out.LeftAwardNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read left_award_num: %v", ErrInvalidPayload, err)
	}
	out.PassFlag = passFlag != 0
	out.GetAwardFlag = getAwardFlag != 0
	out.QuickFlag = quickFlag != 0
	return out, nil
}

// ParseZhufaFarestPassPanel 解析 797/9 farest_pass_panel 响应。
// 结构：[UByte result, [[Int mission_id, Int get_flag, [Int reg_id, String server_name, String nickname, Int role_id, Int head_id, Int rim_id]]]]
func ParseZhufaFarestPassPanel(payload []byte) (*ZhufaPassAwardPanel, error) {
	p := DecompressPayloadIfNeeded(payload)
	r := NewReader(p)
	out := &ZhufaPassAwardPanel{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("%w: read farest_pass result: %v", ErrInvalidPayload, err)
	}
	if out.Result != EndlessSuccess || r.Remaining() < 2 {
		return out, nil
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read farest_pass list len: %v", ErrInvalidPayload, err)
	}
	out.Items = make([]ZhufaPassAwardItem, 0, n)
	for i := 0; i < int(n); i++ {
		mid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read farest_pass[%d].mission_id: %v", ErrInvalidPayload, i, err)
		}
		gf, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read farest_pass[%d].get_flag: %v", ErrInvalidPayload, i, err)
		}
		// skip player tuple list: [Int, String, String, Int, Int, Int]
		pLen, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("%w: read farest_pass[%d].player len: %v", ErrInvalidPayload, i, err)
		}
		for j := 0; j < int(pLen); j++ {
			if _, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if _, err = r.ReadString(); err != nil {
				return nil, err
			}
			if _, err = r.ReadString(); err != nil {
				return nil, err
			}
			if _, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if _, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if _, err = r.ReadInt32(); err != nil {
				return nil, err
			}
		}
		out.Items = append(out.Items, ZhufaPassAwardItem{
			MissionID: mid,
			GetFlag:   gf != 0,
		})
	}
	return out, nil
}
