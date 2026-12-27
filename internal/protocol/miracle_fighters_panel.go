package protocol

import "fmt"

// MiracleFighterDanEntry 表示 251/0（奇门一）或 392/0（奇门二）中单枚奇门遁甲的完整状态。
type MiracleFighterDanEntry struct {
	MiracleID           int32
	MiracleLevel        int32 // 0..128（共 8 门，每门 16 级）
	BreakLock           int32
	NormalPracticeTimes int32
	IngotPracticeTimes  int32
	PlayerRoleID        int32 // 装备该奇门的角色 ID（0 表示未佩戴）
}

// MiracleFightersPanelResp 表示 251/0（奇门一）或 392/0（奇门二）完整响应。
type MiracleFightersPanelResp struct {
	Result      uint8
	MiracleLock int32
	LockedCount int8
	Entries     []MiracleFighterDanEntry
	// 仅奇门二（392/0）携带的额外资源计数
	DaoYuan int32
	ZiQi    int32
}

// MiracleResolvedStatus 表示按官方 MiracleFightersData.parseMiracleInfo 规则计算出的奇门状态。
type MiracleResolvedStatus struct {
	Level       int32  // 0..128
	DoorStage   int32  // 当前所处第几门 1..8（0 表示未修炼）
	DoorName    string // 开门..死门
	SubLevel    int32  // 当前门内等级 1..16
	Stunt1Stage int32  // 聚气/负甲已激活阶数 0..8
	Stunt1Name  string // 如 "聚气八阶" / "负甲八阶"
	Stunt1Desc  string
	Stunt2Stage int32  // 破甲/铁甲已激活阶数 0..8
	Stunt2Name  string // 如 "破甲八阶" / "铁甲八阶"
	Stunt2Desc  string
}

func parseMiracleFightersPanelResp(payload []byte, isTwo bool) (*MiracleFightersPanelResp, error) {
	tag := "251/0"
	if isTwo {
		tag = "392/0"
	}
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("miracle_fighters %s result: %w", tag, err)
	}
	mlock, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("miracle_fighters %s miracle_lock: %w", tag, err)
	}
	lcnt, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("miracle_fighters %s locked_count: %w", tag, err)
	}
	listLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("miracle_fighters %s dan_list len: %w", tag, err)
	}
	entries := make([]MiracleFighterDanEntry, 0, listLen)
	for i := 0; i < int(listLen); i++ {
		var e MiracleFighterDanEntry
		for fi, dst := range []*int32{
			&e.MiracleID, &e.MiracleLevel, &e.BreakLock,
			&e.NormalPracticeTimes, &e.IngotPracticeTimes, &e.PlayerRoleID,
		} {
			if *dst, err = r.ReadInt32(); err != nil {
				return nil, fmt.Errorf("miracle_fighters %s[%d] field#%d: %w", tag, i, fi, err)
			}
		}
		entries = append(entries, e)
	}
	out := &MiracleFightersPanelResp{
		Result:      res,
		MiracleLock: mlock,
		LockedCount: lcnt,
		Entries:     entries,
	}
	if isTwo && r.Remaining() >= 8 {
		if out.DaoYuan, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("miracle_fighters 392/0 daoyuan: %w", err)
		}
		if out.ZiQi, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("miracle_fighters 392/0 ziqi: %w", err)
		}
	}
	return out, nil
}

// ParseMiracleFighters1Panel 解析 251/0 奇门一完整响应。
func ParseMiracleFighters1Panel(payload []byte) (*MiracleFightersPanelResp, error) {
	return parseMiracleFightersPanelResp(payload, false)
}

// ParseMiracleFighters2Panel 解析 392/0 奇门二完整响应。
func ParseMiracleFighters2Panel(payload []byte) (*MiracleFightersPanelResp, error) {
	return parseMiracleFightersPanelResp(payload, true)
}

// FindByPlayerRoleID 返回指定角色装备的奇门记录（未装备则返回 nil）。
func (resp *MiracleFightersPanelResp) FindByPlayerRoleID(playerRoleID int32) *MiracleFighterDanEntry {
	if resp == nil || playerRoleID <= 0 {
		return nil
	}
	for i := range resp.Entries {
		if resp.Entries[i].PlayerRoleID == playerRoleID {
			return &resp.Entries[i]
		}
	}
	return nil
}

// ResolveMiracleStatus 严格按官方 MiracleFightersData.parseMiracleInfo 规则推算当前奇门的门阶及两项已激活技能。
// tier: 1=奇门一（聚气/破甲），2=奇门二（负甲/铁甲）。
func ResolveMiracleStatus(tier int, level int32) MiracleResolvedStatus {
	st := MiracleResolvedStatus{Level: level}
	if level <= 0 {
		return st
	}
	doors := Miracle1Doors
	if tier == 2 {
		doors = Miracle2Doors
	}
	stage := (level + 15) / 16
	if stage > 8 {
		stage = 8
	}
	sub := level - (stage-1)*16
	if sub > 16 {
		sub = 16
	}
	st.DoorStage = stage
	st.SubLevel = sub
	if stage >= 1 && int(stage) < len(MiracleDoorNames) {
		st.DoorName = MiracleDoorNames[stage]
	}

	// Stunt1: level >= (stage-1)*16 + 8 => stage, else if stage > 1 => stage-1
	s1Stage := int32(0)
	if level >= (stage-1)*16+8 {
		s1Stage = stage
	} else if stage > 1 {
		s1Stage = stage - 1
	}
	if s1Stage > 0 {
		if dm, ok := doors[s1Stage]; ok {
			st.Stunt1Stage = s1Stage
			st.Stunt1Name = dm.Stunt1Name
			st.Stunt1Desc = dm.Stunt1Desc
		}
	}

	// Stunt2: level >= (stage-1)*16 + 16 => stage, else if stage > 1 => stage-1
	s2Stage := int32(0)
	if level >= (stage-1)*16+16 {
		s2Stage = stage
	} else if stage > 1 {
		s2Stage = stage - 1
	}
	if s2Stage > 0 {
		if dm, ok := doors[s2Stage]; ok {
			st.Stunt2Stage = s2Stage
			st.Stunt2Name = dm.Stunt2Name
			st.Stunt2Desc = dm.Stunt2Desc
		}
	}
	return st
}
