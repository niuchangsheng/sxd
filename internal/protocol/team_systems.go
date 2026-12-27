// Package protocol 提供全队共享养成系统只读查询协议编解码（100% 只读，0 消耗）。
//
// 新增编解码：
//   - 273/0  Mod_MagicWeapon_Base.get_magic_weapon_info (法宝/灵宝)
//   - 84/1   Mod_Mount_Base.get_player_mount_list       (坐骑)
//   - 7/4    Mod_Research_Base.research_add_list        (奇术加成)
//   - 615/0  Mod_SoulAbyss_Base.soul_abyss_panel        (灵结之渊)
//
// 其余全队系统复用项目已有只读编解码：
//   - 111/3  龙珠 (account_panels.go) + 48/0 神龙 (pet_animal.go)
//   - 486/1  法阵 (account_panels.go)
//   - 299/0  兵法 (account_panels.go)
//   - 657/1  功法 (extra_resources.go)
//   - 693/0  山海幻兽经脉 (eudemons.go) + 695/1 幻兽宝石 (phantom_gem.go)
//   - 280/0  圣器/神兵 (account_panels.go)
//   - 842/1  飞剑 (destiny_sword.go)
//   - 518/0  主角法相 (faxiang.go)
package protocol

import "fmt"

const (
	ActionIDMagicWeaponInfo      uint32 = 0x01110000 // 273/0
	ActionIDMagicWeaponResonance uint32 = 0x0111001A // 273/26
	ActionIDPlayerMountList      uint32 = 0x00540001 // 84/1
	ActionIDResearchAddList      uint32 = 0x00070004 // 7/4
	ActionIDSoulAbyssPanel       uint32 = 0x02670000 // 615/0
)

// ---- 1. 法宝 / 灵宝 (273/0) ----

// MagicWeaponGuanMoAttr 273/0 单条法宝灌魔属性。
type MagicWeaponGuanMoAttr struct {
	AttrID    int32
	AttrValue int32
	Quality   uint8 // 0=绿, 1=蓝, 2=紫, 3=金, 4=橙 (MagicWeaponData.OrangeQuality=4), 5=红
}

// MagicWeaponSlotDetail 273/0 单件已装配法宝详情（主法宝/副法宝一/副法宝二）。
type MagicWeaponSlotDetail struct {
	WeaponID       int32
	PlayerWeaponID int32
	Attrs          []MagicWeaponGuanMoAttr
	Grade          int32
	SlotType       int32 // 1=主法宝, 2=副法宝一, 3=副法宝二
}

// MagicWeaponLingJueDetail 273/0 单件灵觉法宝详情。
type MagicWeaponLingJueDetail struct {
	WeaponID       int32
	PlayerWeaponID int32
	ResonanceLevel int32
}

type MagicWeaponEquipSummary struct {
	PlayerRoleID   int32
	RoleID         int32
	WeaponID       int32
	WeaponIDs      []int32
	MagicLevel     int32
	MagicExp       int32
	NextLevelExp   int32
	LevelAddition  int32
	StoneLevel     int32
	WeaponCount    int
	Weapons        []MagicWeaponSlotDetail
	LingJueWeapons []MagicWeaponLingJueDetail
}

// MagicWeaponResonanceInfo 273/26 resonance_info 法宝共鸣全局状态。
type MagicWeaponResonanceInfo struct {
	ResonanceLevel int32
	ResNum         int32
}

func BuildMagicWeaponResonancePacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDMagicWeaponResonance, nil)
}

func ParseMagicWeaponResonanceResponse(payload []byte) (*MagicWeaponResonanceInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	lv, err := r.ReadInt32()
	if err != nil {
		return nil, err
	}
	resNum, err := r.ReadInt32()
	if err != nil {
		return nil, err
	}
	return &MagicWeaponResonanceInfo{ResonanceLevel: lv, ResNum: resNum}, nil
}

type MagicWeaponPanel struct {
	RoleWeapons     []MagicWeaponEquipSummary
	BigNum          int32
	SmallNum        int32
	CurFloor        int32
	PackWeaponCount int
	UnlockNum       int32
	PartnerMinLevel int32
	GuanMoFuNum     int32
}

func BuildMagicWeaponInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDMagicWeaponInfo, nil)
}

// parseYuBaoDetail 对齐 MagicWeaponData.parseYuBaoInfo:
// head=[0:player_yu_bao_id, 1:player_role_id, 2:role_id, 3:magic_level, 4:magic_exp, 5:next_level_exp, 6:level_addition],
// weapon_list=[[player_weapon_id, weapon_id, [[attr_id, attr_val, qual]], grade, is_equip]],
// stone_level, weapon_lingjue_list=[[Int, Int, Int]]。
// parseYuBaoDetail 对齐 MagicWeaponData.parseYuBaoInfo:
// head=[0:player_yu_bao_id, 1:player_role_id, 2:role_id, 3:magic_level, 4:magic_exp, 5:next_level_exp, 6:level_addition]
// weapon_list[i]: [0:equip_weapon_id(模板ID), 1:equip_player_weapon_id(实例ID), 2:attribute_list, 3:grade, 4:type]
func parseYuBaoDetail(r *Reader) (MagicWeaponEquipSummary, error) {
	var out MagicWeaponEquipSummary
	head, err := readInt32s(r, 7)
	if err != nil {
		return out, err
	}
	out.PlayerRoleID = head[1]
	out.RoleID = head[2]
	out.MagicLevel = head[3]
	out.MagicExp = head[4]
	out.NextLevelExp = head[5]
	out.LevelAddition = head[6]

	c1, err := r.ReadUint16()
	if err != nil {
		return out, err
	}
	out.WeaponCount = int(c1)
	out.Weapons = make([]MagicWeaponSlotDetail, 0, c1)
	for i := 0; i < int(c1); i++ {
		wHead, err := readInt32s(r, 2) // [0]=equip_weapon_id, [1]=equip_player_weapon_id
		if err != nil {
			return out, err
		}
		if wHead[0] > 0 {
			out.WeaponIDs = append(out.WeaponIDs, wHead[0])
		}
		c2, err := r.ReadUint16()
		if err != nil {
			return out, err
		}
		attrs := make([]MagicWeaponGuanMoAttr, 0, c2)
		for j := 0; j < int(c2); j++ {
			av, err := readInt32s(r, 2)
			if err != nil {
				return out, err
			}
			q, err := r.ReadUint8()
			if err != nil {
				return out, err
			}
			attrs = append(attrs, MagicWeaponGuanMoAttr{AttrID: av[0], AttrValue: av[1], Quality: q})
		}
		gt, err := readInt32s(r, 2) // grade, type
		if err != nil {
			return out, err
		}
		out.Weapons = append(out.Weapons, MagicWeaponSlotDetail{
			WeaponID:       wHead[0],
			PlayerWeaponID: wHead[1],
			Attrs:          attrs,
			Grade:          gt[0],
			SlotType:       gt[1],
		})
	}
	stLv, err := r.ReadInt32()
	if err != nil {
		return out, err
	}
	out.StoneLevel = stLv

	c3, err := r.ReadUint16()
	if err != nil {
		return out, err
	}
	out.LingJueWeapons = make([]MagicWeaponLingJueDetail, 0, c3)
	for i := 0; i < int(c3); i++ {
		lj, err := readInt32s(r, 3) // equip_weapon_id, equip_player_weapon_id, resonance_level
		if err != nil {
			return out, err
		}
		out.LingJueWeapons = append(out.LingJueWeapons, MagicWeaponLingJueDetail{
			WeaponID:       lj[0],
			PlayerWeaponID: lj[1],
			ResonanceLevel: lj[2],
		})
	}
	return out, nil
}

func ParseMagicWeaponInfoResponse(payload []byte) (*MagicWeaponPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &MagicWeaponPanel{}
	rc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(rc); i++ {
		prid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		roleIDFromList, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil { // level
			return nil, err
		}
		if _, err = r.ReadUint8(); err != nil { // is_deploy
			return nil, err
		}
		if _, err = r.ReadInt16(); err != nil { // suit_equip_id
			return nil, err
		}
		wc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		for j := 0; j < int(wc); j++ {
			yb, err := parseYuBaoDetail(r)
			if err != nil {
				return nil, err
			}
			yb.PlayerRoleID = prid
			if yb.RoleID <= 0 {
				yb.RoleID = roleIDFromList
			}
			if len(yb.WeaponIDs) > 0 {
				yb.WeaponID = yb.WeaponIDs[0]
			}
			p.RoleWeapons = append(p.RoleWeapons, yb)
		}
	}
	if p.BigNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.SmallNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.CurFloor, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	pc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	p.PackWeaponCount = int(pc)
	for i := 0; i < int(pc); i++ {
		if _, err := parseYuBaoDetail(r); err != nil {
			return nil, err
		}
	}
	if p.UnlockNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.PartnerMinLevel, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.GuanMoFuNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return p, nil
}

// ---- 2. 坐骑 (84/1) ----

type MountEntry struct {
	PlayerMountID int32
	MountID       int32
	BuffTime      int32
	CanChangeIDs  []int32
}

type PlayerMountList struct {
	Mounts []MountEntry
	Count  int32
}

func BuildPlayerMountListPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPlayerMountList, nil)
}

func ParsePlayerMountListResponse(payload []byte) (*PlayerMountList, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := &PlayerMountList{Mounts: make([]MountEntry, 0, cnt)}
	for i := 0; i < int(cnt); i++ {
		var m MountEntry
		if m.PlayerMountID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if m.MountID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if m.BuffTime, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		cc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		if m.CanChangeIDs, err = readInt32s(r, int(cc)); err != nil {
			return nil, err
		}
		out.Mounts = append(out.Mounts, m)
	}
	if out.Count, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- 3. 奇术加成 (7/4) ----

type ResearchAddEntry struct {
	ResearchID   int32
	OrderKey     int32
	AdditionType int32
	AddValue     int32
}

func BuildResearchAddListPacket(playerID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerID)
	return NewPacketWithAutoPrevAct(ActionIDResearchAddList, w.Bytes())
}

func ParseResearchAddListResponse(payload []byte) ([]ResearchAddEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]ResearchAddEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		v, err := readInt32s(r, 4)
		if err != nil {
			return nil, err
		}
		out = append(out, ResearchAddEntry{
			ResearchID: v[0], OrderKey: v[1], AdditionType: v[2], AddValue: v[3],
		})
	}
	return out, nil
}

// ---- 4. 灵结之渊 (615/0) ----

type SoulAbyssBoundRole struct {
	PlayerRoleID int32
	RoleID       int32
	GridID       int32
}

type SoulAbyssLinkSlot struct {
	SoulType    uint8
	SoulLevel   int32
	SoulSkillID int32
	Roles       []SoulAbyssBoundRole
}

type SoulAbyssPanel struct {
	EarthLevel  int32
	Souls       []SoulAbyssLinkSlot
	BookChapter int32 // 文书残章
	JieJing     int32 // 龙脉结晶
}

func BuildSoulAbyssPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSoulAbyssPanel, nil)
}

// ParseSoulAbyssPanelResponse 解析 615/0:
// [Int earth_level, [[Byte soul_type, Int soul_level, Int soul_skill_id, [[Int player_role_id, Int role_id, Int grid_id]]]], Int book_chapter, Int jie_jing]
func ParseSoulAbyssPanelResponse(payload []byte) (*SoulAbyssPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &SoulAbyssPanel{}
	var err error
	if p.EarthLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("soul abyss earth_level: %w", err)
	}
	sc, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("soul abyss count: %w", err)
	}
	for i := 0; i < int(sc); i++ {
		var s SoulAbyssLinkSlot
		if s.SoulType, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if s.SoulLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.SoulSkillID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		rc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		for j := 0; j < int(rc); j++ {
			v, err := readInt32s(r, 3)
			if err != nil {
				return nil, err
			}
			s.Roles = append(s.Roles, SoulAbyssBoundRole{
				PlayerRoleID: v[0], RoleID: v[1], GridID: v[2],
			})
		}
		p.Souls = append(p.Souls, s)
	}
	if p.BookChapter, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.JieJing, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return p, nil
}

// FiveElementName 返回五行属性名称。
func FiveElementName(propID int) string {
	switch propID {
	case 1:
		return "金"
	case 2:
		return "木"
	case 3:
		return "水"
	case 4:
		return "火"
	case 5:
		return "土"
	default:
		return fmt.Sprintf("属性%d", propID)
	}
}

// ---- 5. 功法主面板 (657/1) ----

type GongfaEntry struct {
	ID         int32
	Level      int32
	Grade      int32
	Score      int32
	CanJuanNum int32
	ShowFlag   uint8
	HaveFlag   uint8 // 1 = 已获得
	TargetFlag uint8
}

type GongfaMainPanel struct {
	IsOpen      uint8 // result (0 = SUCCESS)
	TitleID     int32 // 阶段 ID -> GongFaTitleName (如 18 -> 逍遥修士·八阶)
	Score       int32 // 功法总评分 (total_score)
	PointNum    int32
	StoneNum    int32
	PlayerLevel int32
	SkyStage    int32
	LikeNum     int32
	Entries     []GongfaEntry
}

func BuildGongfaMainPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDGongfaMainPanel, nil)
}

// ParseGongfaMainPanelResponse 解析 657/1 (GongFaData.main_panel):
// [UByte result, Int title_id, Int total_score, Int point_num, Int stone_num,
//
//	Int player_level, Int sky_stage, Int like_num,
//	[[Int gongfa_id, Int level, Int grade, Int score, Int canjuan_num,
//	  Int effect_val, Int effect_num, Int effect_limit,
//	  Byte show_flag, Byte have_flag, Byte target_flag]],
//	[Int milestone_id]]
func ParseGongfaMainPanelResponse(payload []byte) (*GongfaMainPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &GongfaMainPanel{}
	var err error
	if p.IsOpen, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	hdr, err := readInt32s(r, 7)
	if err != nil {
		return nil, err
	}
	p.TitleID = hdr[0]
	p.Score = hdr[1]
	p.PointNum = hdr[2]
	p.StoneNum = hdr[3]
	p.PlayerLevel = hdr[4]
	p.SkyStage = hdr[5]
	p.LikeNum = hdr[6]

	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	p.Entries = make([]GongfaEntry, 0, int(cnt))
	for i := 0; i < int(cnt); i++ {
		vals, err := readInt32s(r, 8)
		if err != nil {
			return nil, err
		}
		showFlag, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		haveFlag, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		targetFlag, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		p.Entries = append(p.Entries, GongfaEntry{
			ID:         vals[0],
			Level:      vals[1],
			Grade:      vals[2],
			Score:      vals[3],
			CanJuanNum: vals[4],
			ShowFlag:   showFlag,
			HaveFlag:   haveFlag,
			TargetFlag: targetFlag,
		})
	}
	return p, nil
}
