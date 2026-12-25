package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// 1. 圣盟战 (Mod_SaUnionWar_Base, Module 423 = 0x01A7, 圣域连接)
	ActionIDSaUnionWarPlayerStatus uint32 = 0x01A70001 // 423/1 get_player_sa_union_war_status
	ActionIDSaUnionWarSignUp       uint32 = 0x01A70002 // 423/2 sign_up
	ActionIDSaUnionWarGetStatus    uint32 = 0x01A7000E // 423/14 get_status
	ActionIDSaUnionWarAutoSign     uint32 = 0x01A70011 // 423/17 set_auto_sign_flag

	SaUnionWarStatusSignUp uint8 = 1
	SaUnionWarActionOK     uint8 = 16
	SaUnionWarSuccess      uint8 = 20

	// 2. 仙盟战 (Mod_StUnionWar_Base, Module 181 = 0x00B5, 仙界跨服连接)
	ActionIDStUnionWarPlayerStatus uint32 = 0x00B50001 // 181/1 get_player_st_union_war_status
	ActionIDStUnionWarSignUp       uint32 = 0x00B50002 // 181/2 sign_up
	ActionIDStUnionWarGetStatus    uint32 = 0x00B50011 // 181/17 get_status

	StUnionWarStatusSignUp uint8 = 1
	StUnionWarActionOK     uint8 = 16

	// 3. 天下第一帮派战 (Mod_WorldFactionWar_Base, Module 49 = 0x0031, 主服)
	ActionIDWorldFactionWarStep         uint32 = 0x00310000 // 49/0 get_race_step
	ActionIDWorldFactionWarSignUp       uint32 = 0x00310005 // 49/5 sign_up
	ActionIDWorldFactionWarAwardInfo    uint32 = 0x0031000D // 49/13 award_info
	ActionIDWorldFactionWarReceiveAward uint32 = 0x0031000E // 49/14 receive_award

	WorldFactionWarStepSignUp uint8 = 4
	WorldFactionWarSuccess    uint8 = 25

	// 4. 跨服仙界战 / 天榜 (Mod_NewServerWar_Base, Module 507 = 0x01FB, 仙界跨服连接)
	ActionIDNewServerWarStep  uint32 = 0x01FB0000 // 507/0 get_race_step
	ActionIDNewServerWarApply uint32 = 0x01FB0005 // 507/5 apply

	NewServerWarSuccess uint8 = 0
	NewServerWarReapply uint8 = 1

	// 5. 山海遗迹每日免费领奖 (Mod_StShanhaiRelic_Base, Module 467 = 0x01D3, 仙界跨服连接)
	ActionIDStShanhaiRelicState         uint32 = 0x01D30001 // 467/1 activity_state
	ActionIDStShanhaiRelicTreasury      uint32 = 0x01D30019 // 467/25 treasury_panel
	ActionIDStShanhaiRelicGetDailyAward uint32 = 0x01D3001A // 467/26 get_daily_award

	StShanhaiRelicStateNone uint8 = 0
	StShanhaiRelicSuccess   uint8 = 4
	StShanhaiRelicIsGet     uint8 = 19
)

// SaUnionWarPlayerStatus 对应 423/1: [UByteUtil status, IntUtil time, IntUtil auto_sign_flag]
type SaUnionWarPlayerStatus struct {
	Status       uint8
	Time         int32
	AutoSignFlag int32
}

func BuildSaUnionWarGetStatusPacket() *Packet    { return NewPacket(ActionIDSaUnionWarGetStatus, []byte{}) }
func BuildSaUnionWarPlayerStatusPacket() *Packet { return NewPacket(ActionIDSaUnionWarPlayerStatus, []byte{}) }
func BuildSaUnionWarSignUpPacket() *Packet       { return NewPacket(ActionIDSaUnionWarSignUp, []byte{}) }

func BuildSaUnionWarSetAutoSignPacket(flag int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 4))
	_ = binary.Write(buf, binary.BigEndian, flag)
	return NewPacket(ActionIDSaUnionWarAutoSign, buf.Bytes())
}

func ParseSaUnionWarPlayerStatus(payload []byte) (*SaUnionWarPlayerStatus, error) {
	if len(payload) < 9 {
		return nil, fmt.Errorf("protocol/war_signup: sa_union_war player status too short (%d)", len(payload))
	}
	r := bytes.NewReader(payload)
	out := &SaUnionWarPlayerStatus{}
	_ = binary.Read(r, binary.BigEndian, &out.Status)
	_ = binary.Read(r, binary.BigEndian, &out.Time)
	_ = binary.Read(r, binary.BigEndian, &out.AutoSignFlag)
	return out, nil
}

// StUnionWarPlayerStatus 对应 181/1: [UByteUtil status, IntUtil time]
type StUnionWarPlayerStatus struct {
	Status uint8
	Time   int32
}

func BuildStUnionWarGetStatusPacket() *Packet    { return NewPacket(ActionIDStUnionWarGetStatus, []byte{}) }
func BuildStUnionWarPlayerStatusPacket() *Packet { return NewPacket(ActionIDStUnionWarPlayerStatus, []byte{}) }
func BuildStUnionWarSignUpPacket() *Packet       { return NewPacket(ActionIDStUnionWarSignUp, []byte{}) }

func ParseStUnionWarPlayerStatus(payload []byte) (*StUnionWarPlayerStatus, error) {
	if len(payload) < 5 {
		return nil, fmt.Errorf("protocol/war_signup: st_union_war player status too short (%d)", len(payload))
	}
	r := bytes.NewReader(payload)
	out := &StUnionWarPlayerStatus{}
	_ = binary.Read(r, binary.BigEndian, &out.Status)
	_ = binary.Read(r, binary.BigEndian, &out.Time)
	return out, nil
}

// WorldFactionWarStepHeader 对应 49/0 前 3 个字节: [ByteUtil is_can_sign_up, UByteUtil race_type, UByteUtil race_step, ...]
type WorldFactionWarStepHeader struct {
	IsCanSignUp int8
	RaceType    uint8
	RaceStep    uint8
}

func BuildWorldFactionWarStepPacket() *Packet      { return NewPacket(ActionIDWorldFactionWarStep, []byte{}) }
func BuildWorldFactionWarSignUpPacket() *Packet    { return NewPacket(ActionIDWorldFactionWarSignUp, []byte{}) }
func BuildWorldFactionWarAwardInfoPacket() *Packet { return NewPacket(ActionIDWorldFactionWarAwardInfo, []byte{}) }

func BuildWorldFactionWarReceiveAwardPacket(awardID int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 4))
	_ = binary.Write(buf, binary.BigEndian, awardID)
	return NewPacket(ActionIDWorldFactionWarReceiveAward, buf.Bytes())
}

func ParseWorldFactionWarStepHeader(payload []byte) (*WorldFactionWarStepHeader, error) {
	if len(payload) < 3 {
		return nil, fmt.Errorf("protocol/war_signup: world_faction_war step too short (%d)", len(payload))
	}
	return &WorldFactionWarStepHeader{
		IsCanSignUp: int8(payload[0]),
		RaceType:    payload[1],
		RaceStep:    payload[2],
	}, nil
}

// ParseWorldFactionWarAwardInfo 解析 49/13: [[IntUtil]] (每条 1 个 int32，前 3 条或列表项表示可领奖励状态/ID)。
func ParseWorldFactionWarAwardInfo(payload []byte) ([]int32, error) {
	if len(payload) < 2 {
		return nil, fmt.Errorf("protocol/war_signup: world_faction_war award_info too short")
	}
	r := bytes.NewReader(payload)
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if r.Len() < int(n)*4 {
		return nil, fmt.Errorf("protocol/war_signup: world_faction_war award_info truncated")
	}
	out := make([]int32, n)
	for i := 0; i < int(n); i++ {
		_ = binary.Read(r, binary.BigEndian, &out[i])
	}
	return out, nil
}

func BuildNewServerWarStepPacket() *Packet  { return NewPacket(ActionIDNewServerWarStep, []byte{}) }
func BuildNewServerWarApplyPacket() *Packet { return NewPacket(ActionIDNewServerWarApply, []byte{}) }

func BuildStShanhaiRelicStatePacket() *Packet         { return NewPacket(ActionIDStShanhaiRelicState, []byte{}) }
func BuildStShanhaiRelicTreasuryPacket() *Packet      { return NewPacket(ActionIDStShanhaiRelicTreasury, []byte{}) }
func BuildStShanhaiRelicGetDailyAwardPacket() *Packet { return NewPacket(ActionIDStShanhaiRelicGetDailyAward, []byte{}) }

// ParseStShanhaiRelicDailyFlag 解析 467/25 treasury_panel 头部以读取每日领奖状态:
// [UByteUtil result, IntUtil, IntUtil, ByteUtil daily_flag, ...]
func ParseStShanhaiRelicTreasuryHeader(payload []byte) (result uint8, dailyFlag int8, err error) {
	if len(payload) < 10 {
		return 0, 0, fmt.Errorf("protocol/war_signup: shanhai_relic treasury too short (%d)", len(payload))
	}
	return payload[0], int8(payload[9]), nil
}
