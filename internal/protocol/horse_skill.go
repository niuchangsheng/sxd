package protocol

import "fmt"

// 坐骑灵蕴 (Mod 338: Mod_HorseSkill_Base) 100% 只读查询协议。
// 严格对齐 Main.swf HorseSkillData + HorseSkillType + horse_skill_NewUI.swf:
//   - 338/0  player_role_list (含全角色灵蕴ID/等级/技能与全队加成 team_addon_list)
//   - 338/3  up_level_info    (指定灵蕴石详细等级/经验与 1~5 星灵蕴坐骑+技能槽)
const (
	ActionIDHorseSkillRoleList    uint32 = 0x01520000 // 338/0
	ActionIDHorseSkillUpLevelInfo uint32 = 0x01520003 // 338/3

	MaxHorseSkillStoneLevel int8 = 65
)

// HorseSkillSlotBrief 表示 338/0 中单个技能简表 [skill_id, rank_star]。
type HorseSkillSlotBrief struct {
	SkillID  int32
	RankStar int32
}

// HorseSkillRoleEntry 表示 338/0 中单名角色的灵蕴装配信息。
type HorseSkillRoleEntry struct {
	PlayerRoleID      int32
	RoleID            int32
	RoleLevel         int32
	HorseStoneID      int32
	HorseStoneLevel   int8
	Skills1           []HorseSkillSlotBrief
	Skills2           []HorseSkillSlotBrief
	IsDeploy          uint8
	MysticPartnerFlag int32
	LockFlag          int32
}

// HorseSkillUnequippedStone 表示 338/0 中未装备的灵蕴石。
type HorseSkillUnequippedStone struct {
	HorseStoneID    int32
	HorseStoneLevel int8
}

// HorseSkillTeamAddon 表示 338/0 中全队加成单条属性。
type HorseSkillTeamAddon struct {
	WarAttrTypeID int8
	Value         int32
}

// HorseSkillRoleListResponse 表示 338/0 回包。
type HorseSkillRoleListResponse struct {
	Roles                    []HorseSkillRoleEntry
	UnequippedStones         []HorseSkillUnequippedStone
	TeamAddons               []HorseSkillTeamAddon
	TotalStarCount           int32
	TotalStarCountAddPercent int32
}

// BuildHorseSkillRoleListPacket 构造 338/0 只读查询包。
func BuildHorseSkillRoleListPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDHorseSkillRoleList, nil)
}

// ParseHorseSkillRoleListResponse 解析 338/0 回包:
// [[[Int,Int,Int,Int,Byte,[[Int,Int]],[[Int,Int]],UByte,Int,Int]], [[Int,Byte]], [[Byte,Int]], Int, Int]
func ParseHorseSkillRoleListResponse(payload []byte) (*HorseSkillRoleListResponse, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &HorseSkillRoleListResponse{}

	roleCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.Roles = make([]HorseSkillRoleEntry, 0, roleCnt)
	for i := 0; i < int(roleCnt); i++ {
		var e HorseSkillRoleEntry
		if e.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.HorseStoneID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.HorseStoneLevel, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		sk1Cnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		e.Skills1 = make([]HorseSkillSlotBrief, 0, sk1Cnt)
		for j := 0; j < int(sk1Cnt); j++ {
			var sb HorseSkillSlotBrief
			if sb.SkillID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sb.RankStar, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			e.Skills1 = append(e.Skills1, sb)
		}
		sk2Cnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		e.Skills2 = make([]HorseSkillSlotBrief, 0, sk2Cnt)
		for j := 0; j < int(sk2Cnt); j++ {
			var sb HorseSkillSlotBrief
			if sb.SkillID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sb.RankStar, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			e.Skills2 = append(e.Skills2, sb)
		}
		if e.IsDeploy, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.MysticPartnerFlag, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.LockFlag, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.Roles = append(res.Roles, e)
	}

	stoneCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.UnequippedStones = make([]HorseSkillUnequippedStone, 0, stoneCnt)
	for i := 0; i < int(stoneCnt); i++ {
		var st HorseSkillUnequippedStone
		if st.HorseStoneID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if st.HorseStoneLevel, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		res.UnequippedStones = append(res.UnequippedStones, st)
	}

	addonCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.TeamAddons = make([]HorseSkillTeamAddon, 0, addonCnt)
	for i := 0; i < int(addonCnt); i++ {
		var ad HorseSkillTeamAddon
		if ad.WarAttrTypeID, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if ad.Value, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.TeamAddons = append(res.TeamAddons, ad)
	}

	if res.TotalStarCount, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.TotalStarCountAddPercent, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return res, nil
}

// HorseSkillAdvanceItem 表示 338/3 升阶所需道具项。
type HorseSkillAdvanceItem struct {
	ItemID  int32
	CurNum  int32
	NeedNum int32
}

// HorseSkillStarSlot 表示 338/3 中单个星级 (1~5星) 的坐骑与技能槽位。
type HorseSkillStarSlot struct {
	HorseID            int32
	HorseItemID        int32
	Star               int8
	SkillID            int32
	NextSkillID        int32
	IsActive           int8
	ActiveNeedIngot    int32
	HorseID2           int32
	HorseItemID2       int32
	SkillID2           int32
	NextSkillID2       int32
	IsActive2          int8
	ActiveNeedIngot2   int32
	HorseIDForLimit    int32
	HorseItemIDForLimit int32
}

// HorseSkillUpLevelInfoResponse 表示 338/3 (up_level_info) 回包。
type HorseSkillUpLevelInfoResponse struct {
	YuLingDanCount   int32
	YuLingDanTimes   int32
	HorseStoneID     int32
	HorseStoneLevel  int8
	NowExp           int32
	UpLevelNeedExp   int32
	AdvanceItemList  []HorseSkillAdvanceItem
	HorseList        []HorseSkillStarSlot
}

// BuildHorseSkillUpLevelInfoPacket 构造 338/3 只读查询包。
func BuildHorseSkillUpLevelInfoPacket(horseStoneID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(horseStoneID)
	return NewPacketWithAutoPrevAct(ActionIDHorseSkillUpLevelInfo, w.Bytes())
}

// ParseHorseSkillUpLevelInfoResponse 解析 338/3 回包:
// [Int, Int, Int, Byte, Int, Int, [[Int,Int,Int]], [[Int,Int,Byte,Int,Int,Byte,Int,Int,Int,Int,Int,Byte,Int,Int,Int]]]
func ParseHorseSkillUpLevelInfoResponse(payload []byte) (*HorseSkillUpLevelInfoResponse, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &HorseSkillUpLevelInfoResponse{}
	var err error
	if res.YuLingDanCount, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.YuLingDanTimes, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.HorseStoneID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.HorseStoneLevel, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	if res.NowExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.UpLevelNeedExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	advCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.AdvanceItemList = make([]HorseSkillAdvanceItem, 0, advCnt)
	for i := 0; i < int(advCnt); i++ {
		var it HorseSkillAdvanceItem
		if it.ItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if it.CurNum, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if it.NeedNum, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.AdvanceItemList = append(res.AdvanceItemList, it)
	}
	hCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.HorseList = make([]HorseSkillStarSlot, 0, hCnt)
	for i := 0; i < int(hCnt); i++ {
		var sl HorseSkillStarSlot
		if sl.HorseID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.HorseItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.Star, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if sl.SkillID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.NextSkillID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.IsActive, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if sl.ActiveNeedIngot, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.HorseID2, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.HorseItemID2, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.SkillID2, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.NextSkillID2, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.IsActive2, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if sl.ActiveNeedIngot2, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.HorseIDForLimit, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sl.HorseItemIDForLimit, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.HorseList = append(res.HorseList, sl)
	}
	return res, nil
}

// HorseSkillLevelSummary 根据灵蕴等级计算一阶/二阶/极限技能等级（对齐 HorseSkillTip.StoneLevel_SkillLevel1/2/3）。
func HorseSkillLevelSummary(stoneLv int8, inAdvance bool) (lv1 int, lv2 int, limitStars int) {
	th1 := []int8{0, 5, 10, 15, 20}
	for _, t := range th1 {
		if stoneLv > t || (stoneLv == t && !inAdvance) {
			lv1++
		}
	}
	if lv1 == 0 && stoneLv > 0 {
		lv1 = 1
	}
	if stoneLv >= 20 {
		th2 := []int8{20, 25, 30, 35, 40}
		for _, t := range th2 {
			if stoneLv > t || (stoneLv == t && !inAdvance) {
				lv2++
			}
		}
		if lv2 == 0 {
			lv2 = 1
		}
	}
	th3 := []int8{45, 50, 55, 60, 65}
	for _, t := range th3 {
		if stoneLv >= t {
			limitStars++
		}
	}
	return lv1, lv2, limitStars
}

// HorseSkillWarAttrName 格式化灵蕴全队加成属性名（对齐 Main.swf WarAttributeType.Data）。
func HorseSkillWarAttrName(attrID int8) string {
	if nm := WarAttrNamesByID[int32(attrID)]; nm != "" {
		return nm
	}
	if nm := FaXiangWarAttrName[int32(attrID)]; nm != "" {
		return nm
	}
	return fmt.Sprintf("属性#%d", attrID)
}
