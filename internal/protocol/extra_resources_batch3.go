package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// 1. 仙幽魂灵图鉴 (Mod_MySoulBook_Base, Module 790 = 0x0316, 主服, 纯 0 元宝)
	ActionIDMySoulBookPanel        uint32 = 0x03160001 // 790/1 get_book_panel
	ActionIDMySoulBookCaptureAward uint32 = 0x03160002 // 790/2 get_capture_award
	ActionIDMySoulBookStepAward    uint32 = 0x03160003 // 790/3 get_step_award
	MySoulBookSuccess              uint8  = 0

	// 2. 周末修炼 (Mod_WeekendPractice_Base, Module 409 = 0x0199, 主服, 严禁 INGOT=19 与 unlock_room)
	ActionIDWeekendPracticeGetState  uint32 = 0x01990001 // 409/1 get_state
	ActionIDWeekendPracticeOpenPanel uint32 = 0x01990002 // 409/2 open_panel
	ActionIDWeekendPracticeRoleList  uint32 = 0x01990003 // 409/3 role_list
	ActionIDWeekendPracticeSelect    uint32 = 0x01990004 // 409/4 select_role
	ActionIDWeekendPracticeStart     uint32 = 0x01990005 // 409/5 start_practice
	ActionIDWeekendPracticeGetExp    uint32 = 0x01990008 // 409/8 get_exp

	WeekendPracticeRoleIdle     uint8 = 0
	WeekendPracticeRoleBusy     uint8 = 1
	WeekendPracticeStateNone    uint8 = 2
	WeekendPracticeStateRunning uint8 = 3
	WeekendPracticeStateFinish  uint8 = 4
	WeekendPracticeStateDone    uint8 = 5
	WeekendPracticeOpen         uint8 = 6
	WeekendPracticeClose        uint8 = 7
	WeekendPracticeSuccess      uint8 = 8
	// WeekendPracticeExpTypeNormal 硬编码只允许传 18 (NORMAL 免费领取)，严禁传 19 (INGOT 元宝多倍)！
	WeekendPracticeExpTypeNormal uint8 = 18

	// 3. 纪元仙帝秘境 (Mod_SeasonEmperorField_Base, Module 824 = 0x0338, 主服, 0 元宝)
	ActionIDEmperorFieldIsOpen         uint32 = 0x03380000 // 824/0 func_is_open
	ActionIDEmperorFieldOverview       uint32 = 0x03380001 // 824/1 field_overview
	ActionIDEmperorFieldApplyCultivate uint32 = 0x03380005 // 824/5 apply_cultivate
	ActionIDEmperorFieldTopBless       uint32 = 0x03380008 // 824/8 top_bless
	ActionIDEmperorFieldGetAward       uint32 = 0x0338000E // 824/14 get_award

	EmperorFieldStateOpen uint8 = 2
	EmperorFieldSuccess   uint8 = 5

	// 4. 大闹天宫 (Mod_UproarHeaven_Base, Module 78 = 0x004E, 主服, 纯 0 元宝)
	ActionIDUproarHeavenPalaceInfo   uint32 = 0x004E0000 // 78/0 palace_info
	ActionIDUproarHeavenMonsterInfo  uint32 = 0x004E0001 // 78/1 palace_monster_info
	ActionIDUproarHeavenFight        uint32 = 0x004E0002 // 78/2 fight
	ActionIDUproarHeavenReceiveAward uint32 = 0x004E0003 // 78/3 receive_award
	UproarHeavenSuccess              uint8  = 0

	// 5. 通用成就 (Mod_CommonAchievement_Base, Module 649 = 0x0289, 主服, 纯 0 元宝)
	ActionIDCommonAchievementInfo uint32 = 0x02890001 // 649/1 get_achievement_info
	ActionIDCommonAchievementGain uint32 = 0x02890002 // 649/2 gain_achievement
	CommonAchievementSuccess      uint8  = 0

	// 6. 宠物全明星 PVE 悬赏 (Mod_StPetAllStar_Base, Module 289 = 0x0121, 仙界跨服, 纯 0 元宝)
	ActionIDStPetAllStarStatus      uint32 = 0x01210000 // 289/0 get_pet_all_star_status
	ActionIDStPetAllStarPveInfo     uint32 = 0x01210001 // 289/1 pve_quest_info
	ActionIDStPetAllStarPvePets     uint32 = 0x01210002 // 289/2 get_pve_pet_list
	ActionIDStPetAllStarAcceptQuest uint32 = 0x01210005 // 289/5 accept_quest
	ActionIDStPetAllStarGetAward    uint32 = 0x01210006 // 289/6 get_pve_award

	StPetAllStarStatusPVE uint8 = 5
	StPetAllStarSuccess   uint8 = 11
)

// --- 1. 仙幽魂灵图鉴 (790) ---
type MySoulBookEntry struct {
	HuntSoulID   int32
	State        int32
	CaptureNum   int32
	GetAwardID   int32
	IsNew        int32
	IsHaveAward  int32
}

type MySoulBookPanel struct {
	Souls           []MySoulBookEntry
	StepValue       int32
	LatestGetStepID int32
}

func BuildMySoulBookPanelPacket() *Packet               { return buildEmpty(ActionIDMySoulBookPanel) }
func BuildMySoulBookCaptureAwardPacket(id int32) *Packet { return buildInt32(ActionIDMySoulBookCaptureAward, id) }
func BuildMySoulBookStepAwardPacket() *Packet           { return buildEmpty(ActionIDMySoulBookStepAward) }

func ParseMySoulBookPanel(payload []byte) (*MySoulBookPanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/my_soul_book: panel short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := &MySoulBookPanel{Souls: make([]MySoulBookEntry, 0, n)}
	for i := 0; i < int(n); i++ {
		var e MySoulBookEntry
		if err := binary.Read(r, binary.BigEndian, &e.HuntSoulID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &e.State)
		_ = binary.Read(r, binary.BigEndian, &e.CaptureNum)
		_ = binary.Read(r, binary.BigEndian, &e.GetAwardID)
		_ = binary.Read(r, binary.BigEndian, &e.IsNew)
		_ = binary.Read(r, binary.BigEndian, &e.IsHaveAward)
		out.Souls = append(out.Souls, e)
	}
	if r.Len() >= 8 {
		_ = binary.Read(r, binary.BigEndian, &out.StepValue)
		_ = binary.Read(r, binary.BigEndian, &out.LatestGetStepID)
	}
	return out, nil
}

// --- 2. 周末修炼 (409) ---
type WeekendPracticeRoomRole struct {
	PlayerRoleID int32
	RoleID       int32
	Level        int32
	EquipID      int32
}

type WeekendPracticeRoom struct {
	RoomID        int32
	Roles         []WeekendPracticeRoomRole
	PracticeTimes int32
	FinishTime    int32
	PlayerLv      int32
	PracticeState uint8
}

type WeekendPracticeCandidate struct {
	PlayerRoleID int32
	RoleID       int32
	Level        int32
	State        uint8 // 0=IDLE, 1=PRACTICE
}

func BuildWeekendPracticeGetStatePacket() *Packet  { return buildEmpty(ActionIDWeekendPracticeGetState) }
func BuildWeekendPracticeOpenPanelPacket() *Packet { return buildEmpty(ActionIDWeekendPracticeOpenPanel) }
func BuildWeekendPracticeRoleListPacket() *Packet  { return buildEmpty(ActionIDWeekendPracticeRoleList) }
func BuildWeekendPracticeStartPacket(roomID int32) *Packet {
	return buildInt32(ActionIDWeekendPracticeStart, roomID)
}

func BuildWeekendPracticeSelectRolePacket(roomID, playerRoleID int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 8))
	_ = binary.Write(buf, binary.BigEndian, roomID)
	_ = binary.Write(buf, binary.BigEndian, playerRoleID)
	return NewPacket(ActionIDWeekendPracticeSelect, buf.Bytes())
}

// BuildWeekendPracticeGetExpFreePacket 硬编码发送 NORMAL(18)，绝对不消耗元宝！
func BuildWeekendPracticeGetExpFreePacket(roomID int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 5))
	_ = binary.Write(buf, binary.BigEndian, roomID)
	_ = binary.Write(buf, binary.BigEndian, WeekendPracticeExpTypeNormal)
	return NewPacket(ActionIDWeekendPracticeGetExp, buf.Bytes())
}

func ParseWeekendPracticeOpenPanel(payload []byte) ([]WeekendPracticeRoom, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/weekend_practice: open_panel short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := make([]WeekendPracticeRoom, 0, n)
	for i := 0; i < int(n); i++ {
		var rm WeekendPracticeRoom
		if err := binary.Read(r, binary.BigEndian, &rm.RoomID); err != nil {
			return nil, err
		}
		var rn uint16
		if err := binary.Read(r, binary.BigEndian, &rn); err != nil {
			return nil, err
		}
		for j := 0; j < int(rn); j++ {
			var rr WeekendPracticeRoomRole
			if err := binary.Read(r, binary.BigEndian, &rr.PlayerRoleID); err != nil {
				return nil, err
			}
			_ = binary.Read(r, binary.BigEndian, &rr.RoleID)
			_ = binary.Read(r, binary.BigEndian, &rr.Level)
			_ = binary.Read(r, binary.BigEndian, &rr.EquipID)
			rm.Roles = append(rm.Roles, rr)
		}
		_ = binary.Read(r, binary.BigEndian, &rm.PracticeTimes)
		_ = binary.Read(r, binary.BigEndian, &rm.FinishTime)
		_ = binary.Read(r, binary.BigEndian, &rm.PlayerLv)
		_ = binary.Read(r, binary.BigEndian, &rm.PracticeState)
		out = append(out, rm)
	}
	return out, nil
}

func ParseWeekendPracticeRoleList(payload []byte) ([]WeekendPracticeCandidate, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/weekend_practice: role_list short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := make([]WeekendPracticeCandidate, 0, n)
	for i := 0; i < int(n); i++ {
		var c WeekendPracticeCandidate
		if err := binary.Read(r, binary.BigEndian, &c.PlayerRoleID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &c.RoleID)
		_ = binary.Read(r, binary.BigEndian, &c.Level)
		_ = binary.Read(r, binary.BigEndian, &c.State)
		out = append(out, c)
	}
	return out, nil
}

// --- 3. 纪元仙帝秘境 (824) ---
type EmperorFieldEntry struct {
	FieldID     int32
	Level       int32
	State       uint8
	StartTS     int32
	IsCultivate int32
	PlayerNum   int32
	ServerName  string
	PlayerID    int32
	Nickname    string
}

type EmperorFieldOverview struct {
	Fields      []EmperorFieldEntry
	IsTop       int32
	IsUseScroll int32
	TongfuNum   int32
}

func BuildEmperorFieldIsOpenPacket() *Packet        { return buildEmpty(ActionIDEmperorFieldIsOpen) }
func BuildEmperorFieldOverviewPacket() *Packet      { return buildEmpty(ActionIDEmperorFieldOverview) }
func BuildEmperorFieldTopBlessPacket(id int32) *Packet { return buildInt32(ActionIDEmperorFieldTopBless, id) }
func BuildEmperorFieldGetAwardPacket() *Packet      { return buildEmpty(ActionIDEmperorFieldGetAward) }

func BuildEmperorFieldApplyCultivatePacket(fieldID int32, msg string) *Packet {
	mb := []byte(msg)
	buf := bytes.NewBuffer(make([]byte, 0, 6+len(mb)))
	_ = binary.Write(buf, binary.BigEndian, fieldID)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(mb)))
	buf.Write(mb)
	return NewPacket(ActionIDEmperorFieldApplyCultivate, buf.Bytes())
}

func ParseEmperorFieldOverview(payload []byte) (*EmperorFieldOverview, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/emperor_field: overview short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := &EmperorFieldOverview{Fields: make([]EmperorFieldEntry, 0, n)}
	for i := 0; i < int(n); i++ {
		var f EmperorFieldEntry
		if err := binary.Read(r, binary.BigEndian, &f.FieldID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &f.Level)
		_ = binary.Read(r, binary.BigEndian, &f.State)
		_ = binary.Read(r, binary.BigEndian, &f.StartTS)
		_ = binary.Read(r, binary.BigEndian, &f.IsCultivate)
		_ = binary.Read(r, binary.BigEndian, &f.PlayerNum)
		var err error
		if f.ServerName, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &f.PlayerID)
		if f.Nickname, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		var roleID, clothID int32
		_ = binary.Read(r, binary.BigEndian, &roleID)
		_ = binary.Read(r, binary.BigEndian, &clothID)
		out.Fields = append(out.Fields, f)
	}
	if r.Len() >= 12 {
		_ = binary.Read(r, binary.BigEndian, &out.IsTop)
		_ = binary.Read(r, binary.BigEndian, &out.IsUseScroll)
		_ = binary.Read(r, binary.BigEndian, &out.TongfuNum)
	}
	return out, nil
}

// --- 4. 大闹天宫 (78) ---
type UproarHeavenPalace struct {
	LevelID  int32
	Pass     bool
	Open     bool
	CanFight bool
	WarFail  bool
}

func BuildUproarHeavenPalaceInfoPacket() *Packet { return buildEmpty(ActionIDUproarHeavenPalaceInfo) }
func BuildUproarHeavenReceiveAwardPacket(lvID int32) *Packet {
	return buildInt32(ActionIDUproarHeavenReceiveAward, lvID)
}
func BuildUproarHeavenFightPacket(lvID, seq int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 8))
	_ = binary.Write(buf, binary.BigEndian, lvID)
	_ = binary.Write(buf, binary.BigEndian, seq)
	return NewPacket(ActionIDUproarHeavenFight, buf.Bytes())
}

func ParseUproarHeavenPalaceInfo(payload []byte) ([]UproarHeavenPalace, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/uproar_heaven: palace_info short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := make([]UproarHeavenPalace, 0, n)
	for i := 0; i < int(n); i++ {
		var p UproarHeavenPalace
		var bPass, bOpen, bCanFight, bWarFail int8
		if err := binary.Read(r, binary.BigEndian, &p.LevelID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &bPass)
		_ = binary.Read(r, binary.BigEndian, &bOpen)
		_ = binary.Read(r, binary.BigEndian, &bCanFight)
		_ = binary.Read(r, binary.BigEndian, &bWarFail)
		p.Pass = bPass == 1
		p.Open = bOpen == 1
		p.CanFight = bCanFight == 1
		p.WarFail = bWarFail != 0
		out = append(out, p)
	}
	return out, nil
}

// --- 5. 通用成就 (649) ---
type CommonAchievementEntry struct {
	ID       int32
	State    int32 // 1=已完成可领取 (0=未完成, 2=已领取)
	Progress int32
}

func BuildCommonAchievementInfoPacket(group int32) *Packet {
	return buildInt32(ActionIDCommonAchievementInfo, group)
}
func BuildCommonAchievementGainPacket(id int32) *Packet {
	return buildInt32(ActionIDCommonAchievementGain, id)
}

func ParseCommonAchievementInfo(payload []byte) ([]CommonAchievementEntry, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/common_achievement: info short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := make([]CommonAchievementEntry, 0, n)
	for i := 0; i < int(n); i++ {
		var e CommonAchievementEntry
		if err := binary.Read(r, binary.BigEndian, &e.ID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &e.State)
		_ = binary.Read(r, binary.BigEndian, &e.Progress)
		out = append(out, e)
	}
	return out, nil
}

// --- 6. 宠物全明星 PVE 悬赏 (289) ---
type StPetAllStarPvePet struct {
	PetID    int32
	Quality  int8
	LockFlag uint8
	Level    int8
}

func BuildStPetAllStarStatusPacket() *Packet   { return buildEmpty(ActionIDStPetAllStarStatus) }
func BuildStPetAllStarPveInfoPacket() *Packet  { return buildEmpty(ActionIDStPetAllStarPveInfo) }
func BuildStPetAllStarPvePetsPacket() *Packet  { return buildEmpty(ActionIDStPetAllStarPvePets) }
func BuildStPetAllStarGetAwardPacket() *Packet { return buildEmpty(ActionIDStPetAllStarGetAward) }

func BuildStPetAllStarAcceptQuestPacket(petIDs []int16) (*Packet, error) {
	if len(petIDs) == 0 {
		return nil, fmt.Errorf("protocol/st_pet_all_star: empty petIDs")
	}
	buf := bytes.NewBuffer(make([]byte, 0, 2+len(petIDs)*2))
	_ = binary.Write(buf, binary.BigEndian, uint16(len(petIDs)))
	for _, id := range petIDs {
		_ = binary.Write(buf, binary.BigEndian, id)
	}
	return NewPacket(ActionIDStPetAllStarAcceptQuest, buf.Bytes()), nil
}

func ParseStPetAllStarPvePets(payload []byte) ([]StPetAllStarPvePet, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/st_pet_all_star: pve_pet_list short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := make([]StPetAllStarPvePet, 0, n)
	for i := 0; i < int(n); i++ {
		var p StPetAllStarPvePet
		if err := binary.Read(r, binary.BigEndian, &p.PetID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &p.Quality)
		_ = binary.Read(r, binary.BigEndian, &p.LockFlag)
		_ = binary.Read(r, binary.BigEndian, &p.Level)
		out = append(out, p)
	}
	return out, nil
}
