// Package protocol 提供主角与伙伴全量养成状态只读查询协议编解码（100% 只读，0 消耗）。
//
// 严格对齐官方 Main.swf 协议定义：
//   - 2/52   Mod_Item_Base.get_player_role_equip_list
//   - 2/30   Mod_Item_Base.get_player_role_elixir_record
//   - 34/4   Mod_SealSoul_Base.get_item_info_by_role_id
//   - 144/0  Mod_OrangeEquipment_Base.get_player_pack_orange_equipment_list
//   - 168/1  Mod_FiveElements_Base.get_role_five_elements
//   - 168/14 Mod_FiveElements_Base.detail_info
//   - 532/0  Mod_FiveElementsDisk_Base.main_panel_info
//   - 116/23 Mod_Bloodline_Base.detail_info
//   - 139/0  Mod_GoldenDan_Base.get_player_golden_dan_list
//   - 139/9  Mod_GoldenDan_Base.detail_info
//   - 22/6   Mod_Fate_Base.get_role_fate_list
//   - 37/0   Mod_Dujie_Base.dujie_info
//   - 152/0  Mod_RoleUpgrade_Base.role_upgrade_info
//   - 152/2  Mod_RoleUpgrade_Base.role_upgrade_talent_info
//   - 199/30 Mod_Awake_Base.role_awake_get_partner_list
//   - 72/0   Mod_Sigil_Base.player_sigil_info
//   - 322/2  Mod_PartnerSoul_Base.get_partner_list
//   - 839/1  Mod_RoleAwakeSoul_Base.get_panel_info
//   - 275/0  Mod_SpecialEffect_Base.get_info
//   - 512/0  Mod_ArmorRefine_Base.armor_refine_info
//   - 380/9  Mod_Artifact_Base.detail_info
//   - 262/0  Mod_MainRoleSaint_Base.get_info
//   - 456/1  Mod_MainRoleRebirth_Base.open_panel
package protocol

import "fmt"

// 只读养成状态查询 ActionID 常量。
const (
	ActionIDRoleEquipList        uint32 = 0x00020034 // 2/52
	ActionIDRoleElixirRecord     uint32 = 0x0002001E // 2/30
	ActionIDRoleSealSoulList     uint32 = 0x00220004 // 34/4
	ActionIDSealSoulResonanceInfo uint32 = 0x0022001E // 34/30
	ActionIDOrangeEquipList      uint32 = 0x00900000 // 144/0
	ActionIDRoleFiveElements          uint32 = 0x00A80001 // 168/1
	ActionIDFiveElementsSkillStatus   uint32 = 0x00A80005 // 168/5
	ActionIDFiveElementsRoleStone     uint32 = 0x00A80007 // 168/7
	ActionIDFiveElementsAttrAddition  uint32 = 0x00A8000B // 168/11
	ActionIDFiveElementsDetail        uint32 = 0x00A8000E // 168/14
	ActionIDFiveElementsDiskInfo      uint32 = 0x02140000 // 532/0
	ActionIDFiveElementsDiskDetail    uint32 = 0x02140002 // 532/2
	ActionIDFiveElementsDiskStoneInfo uint32 = 0x02140003 // 532/3
	ActionIDBloodlineDetail      uint32 = 0x00740017 // 116/23
	ActionIDGoldenDanList        uint32 = 0x008B0000 // 139/0
	ActionIDGoldenDanDetail      uint32 = 0x008B0009 // 139/9
	ActionIDRoleFateList         uint32 = 0x00160006 // 22/6
	ActionIDRoleDujieInfo        uint32 = 0x00250000 // 37/0
	ActionIDRoleUpgradeInfo      uint32 = 0x00980000 // 152/0
	ActionIDRoleUpgradeTalent    uint32 = 0x00980002 // 152/2
	ActionIDRoleAwakePartners    uint32 = 0x00C7001E // 199/30
	ActionIDPlayerSigilInfo      uint32 = 0x00480000 // 72/0
	ActionIDPartnerSoulList      uint32 = 0x01420002 // 322/2
	ActionIDRoleAwakeSoulPanel   uint32 = 0x03470001 // 839/1
	ActionIDSpecialEffectInfo    uint32 = 0x01130000 // 275/0
	ActionIDArmorRefineInfo      uint32 = 0x02000000 // 512/0
	ActionIDArtifactDetail       uint32 = 0x017C0009 // 380/9
	ActionIDMainRoleSaintInfo    uint32 = 0x01060000 // 262/0
	ActionIDMainRoleRebirthPanel uint32 = 0x01C80001 // 456/1
)

// ---- 1. 常规装备 (2/52) ----

type RoleEquipEntry struct {
	PlayerItemID         int32
	ItemID               int32
	GridID               int32
	UpgradeLevel         int32
	Price                int32
	Num                  int32
	Using                int32
	GoldID               int32
	EndTime              int32
	GodEquipLv           uint8
	GodEquipPercent      int32
	GodEquipWatID        int32
	JewelLv              uint8
	ZodiacStoneAddon     int16
	OpenLightFirstAttack int16
	JewelUpgradeLevel    uint8
	ExtremeUpgradeLevel  int32
}

func BuildRoleEquipListPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacketWithAutoPrevAct(ActionIDRoleEquipList, w.Bytes())
}

func ParseRoleEquipListResponse(payload []byte) ([]RoleEquipEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("role equip count: %w", err)
	}
	out := make([]RoleEquipEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var e RoleEquipEntry
		if e.PlayerItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.ItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.GridID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.UpgradeLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.Price, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.Num, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.Using, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.GoldID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.EndTime, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.GodEquipLv, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.GodEquipPercent, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.GodEquipWatID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.JewelLv, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.ZodiacStoneAddon, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.OpenLightFirstAttack, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.JewelUpgradeLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.ExtremeUpgradeLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// ---- 2. 丹药服用记录 (2/30) ----

// ElixirFuseEntry 2/30 单颗丹药的融合槽状态。
type ElixirFuseEntry struct {
	Seq     int32
	FuseVal int32
	FuseLv  int32
}

type ElixirRecordRow struct {
	ItemID        int32 // 丹药道具 ID
	Type          int32 // 属性类型 (11001=武力, 11002=绝技, 11003=法术)
	AttrValue     int32 // 首颗丹药基础加成值 (a)
	EatenCount    int32 // 已服用数量 (c)
	GID           int32
	PackNum       int32
	NowMaxFuseLv  int32
	NextMaxFuseLv int32
	FuseCount     int
	Fuses         []ElixirFuseEntry
}

type RoleElixirRecord struct {
	PlayerRoleID     int32
	Records          []ElixirRecordRow
	ElixirItemCount  int
	FuseItemNum      int32
	FuseAddStrength  int32
	FuseAddAgile     int32
	FuseAddIntellect int32
}

func BuildRoleElixirRecordPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacketWithAutoPrevAct(ActionIDRoleElixirRecord, w.Bytes())
}

// ParseRoleElixirRecordResponse 解析 2/30:
// [Int role_id, [[Int*9, [[Int,Int,Int]]]], [[Int,Int,Int]], Int, Int, Int, Int]
func ParseRoleElixirRecordResponse(payload []byte) (*RoleElixirRecord, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &RoleElixirRecord{}
	var err error
	if res.PlayerRoleID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	recCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(recCnt); i++ {
		vals, err := readInt32s(r, 9)
		if err != nil {
			return nil, err
		}
		subCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		fuses := make([]ElixirFuseEntry, 0, subCnt)
		for j := 0; j < int(subCnt); j++ {
			fv, err := readInt32s(r, 3)
			if err != nil {
				return nil, err
			}
			fuses = append(fuses, ElixirFuseEntry{Seq: fv[0], FuseVal: fv[1], FuseLv: fv[2]})
		}
		res.Records = append(res.Records, ElixirRecordRow{
			ItemID:        vals[0],
			Type:          vals[1],
			AttrValue:     vals[2],
			EatenCount:    vals[3],
			GID:           vals[4],
			PackNum:       vals[5],
			NowMaxFuseLv:  vals[7],
			NextMaxFuseLv: vals[8],
			FuseCount:     int(subCnt),
			Fuses:         fuses,
		})
	}
	itemCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.ElixirItemCount = int(itemCnt)
	if err := skipInt32s(r, int(itemCnt)*3); err != nil {
		return nil, err
	}
	if res.FuseItemNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.FuseAddStrength, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.FuseAddAgile, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.FuseAddIntellect, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return res, nil
}

// ---- 3. 封灵灵件 (34/4) ----

type SealSoulAttr struct {
	AttrID int32
	Value  int32
}

type SealSoulEntry struct {
	PlayerSoulID int32
	SoulID       int32
	PackLocation int32
	OpenKey      int32
	Addition     int16
	MaxAddition  int16
	Attrs        []SealSoulAttr
}

// SealSoulNineRegion 表示 34/4 回包中的九界精魄等级条目 [Byte nineRegionsId, Byte nineRegionsLevel]。
type SealSoulNineRegion struct {
	RegionID uint8
	Level    uint8
}

type RoleSealSoulInfo struct {
	PlayerItemID   int32
	ItemID         int32
	ItemLv         int32
	ResonanceValue int32
	NineRegions    []SealSoulNineRegion
	Souls          []SealSoulEntry
}

type SealSoulResonanceInfo struct {
	LingShiNum     int32
	HighLingShiNum int32
	LingJingNum    int32
	UpgradeLevel   int32
	TopLevel       int32
}

func BuildSealSoulResonanceInfoPacket(playerItemID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerItemID)
	return NewPacketWithAutoPrevAct(ActionIDSealSoulResonanceInfo, w.Bytes())
}

func ParseSealSoulResonanceInfoResponse(payload []byte) (*SealSoulResonanceInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	v, err := readInt32s(r, 5)
	if err != nil {
		return nil, err
	}
	return &SealSoulResonanceInfo{
		LingShiNum:     v[0],
		HighLingShiNum: v[1],
		LingJingNum:    v[2],
		UpgradeLevel:   v[3],
		TopLevel:       v[4],
	}, nil
}

func BuildRoleSealSoulPacket(playerItemID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerItemID)
	return NewPacketWithAutoPrevAct(ActionIDRoleSealSoulList, w.Bytes())
}

// ParseRoleSealSoulResponse 解析 34/4 (SealSoulController.itemInfo + renderSoul):
// [Int playerItemId, Int itemId, Int itemLv, [[Byte, Byte]], [[Int*15, Short addition, Int*9, Short max_addition, Int need_score]], UByte, Int, Int]
func ParseRoleSealSoulResponse(payload []byte) (*RoleSealSoulInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &RoleSealSoulInfo{}
	var err error
	if info.PlayerItemID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if info.ItemID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if info.ItemLv, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	c1, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	if c1 > 0 {
		info.NineRegions = make([]SealSoulNineRegion, 0, c1)
	}
	for i := 0; i < int(c1); i++ {
		rid, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		rlv, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		if rid > 0 {
			info.NineRegions = append(info.NineRegions, SealSoulNineRegion{RegionID: rid, Level: rlv})
		}
	}
	c2, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(c2); i++ {
		head, err := readInt32s(r, 15)
		if err != nil {
			return nil, err
		}
		add, err := r.ReadInt16()
		if err != nil {
			return nil, err
		}
		mid, err := readInt32s(r, 9)
		if err != nil {
			return nil, err
		}
		maxAdd, err := r.ReadInt16()
		if err != nil {
			return nil, err
		}
		if _, err := r.ReadInt32(); err != nil { // need_score
			return nil, err
		}
		if head[1] <= 0 {
			continue
		}
		var attrs []SealSoulAttr
		for _, pair := range [][2]int32{
			{head[2], head[3]}, {head[4], head[5]}, {head[6], head[7]},
			{mid[0], mid[1]}, {mid[2], mid[3]}, {mid[4], mid[5]},
		} {
			if pair[0] > 0 && pair[1] > 0 {
				attrs = append(attrs, SealSoulAttr{AttrID: pair[0], Value: pair[1]})
			}
		}
		info.Souls = append(info.Souls, SealSoulEntry{
			PlayerSoulID: head[0],
			SoulID:       head[1],
			PackLocation: head[8],
			OpenKey:      head[9],
			Addition:     add,
			MaxAddition:  maxAdd,
			Attrs:        attrs,
		})
	}
	if _, err := r.ReadUint8(); err == nil {
		if _, err := r.ReadInt32(); err == nil {
			if rv, err := r.ReadInt32(); err == nil {
				info.ResonanceValue = rv
			}
		}
	}
	return info, nil
}

// ---- 4. 橙装 (144/0) ----

type OrangeEquipAttr struct {
	AttrID int32
	Value  int32
}

type OrangeEquipEntry struct {
	PlayerOrangeEquipID int32
	OrangeEquipID       int32
	GridID              int16
	PlayerRoleID        int32
	ResolveScrapNum     int32
	StarLevel           int32
	WashAttrs           []OrangeEquipAttr
}

type OrangeEquipPanel struct {
	OrangeScrapNum int32
	Equipments     []OrangeEquipEntry
	BaojiFuNum     int32
	LuckyFuNum     int32
	LingJingNum    int32
}

func BuildOrangeEquipListPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDOrangeEquipList, nil)
}

func ParseOrangeEquipListResponse(payload []byte) (*OrangeEquipPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &OrangeEquipPanel{}
	var err error
	if p.OrangeScrapNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(cnt); i++ {
		var e OrangeEquipEntry
		if e.PlayerOrangeEquipID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.OrangeEquipID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.GridID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.ResolveScrapNum, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.StarLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		wc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		for j := 0; j < int(wc); j++ {
			aid, err := r.ReadInt32()
			if err != nil {
				return nil, err
			}
			val, err := r.ReadInt32()
			if err != nil {
				return nil, err
			}
			e.WashAttrs = append(e.WashAttrs, OrangeEquipAttr{AttrID: aid, Value: val})
		}
		twc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		if err := skipInt32s(r, int(twc)*2); err != nil {
			return nil, err
		}
		p.Equipments = append(p.Equipments, e)
	}
	if p.BaojiFuNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.LuckyFuNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if err := skipInt32s(r, 2); err != nil { // followId, isOpenFollow
		return nil, err
	}
	if p.LingJingNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return p, nil
}

// ---- 5. 五行之灵 (168/1, 168/14) & 五行盘 (532/0) ----

// FiveElementEquipSlot 对齐 FiveElementsController.getRoleEquipList:
// [Int player_equip_id, Int equip_id, Byte grid_id, Int player_role_id, Int player_stone_id, Short count]。
type FiveElementEquipSlot struct {
	ID            int32
	ItemID        int32
	Pos           uint8
	PlayerRoleID  int32
	PlayerStoneID int32
	Count         int16
}

type FiveElementProp struct {
	Type  uint8
	Value int32
	Extra int32
}

type RoleFiveElementsInfo struct {
	Equips   []FiveElementEquipSlot
	Props    []FiveElementProp
	NowLevel uint8
	NowExp   int32
	TotalExp int32
}

func BuildRoleFiveElementsPacket(playerRoleID int32) *Packet {
	return BuildRoleFiveElementsWithStonePacket(playerRoleID, 0)
}

// BuildRoleFiveElementsWithStonePacket 构造 168/1 请求：
// 主角查 (playerRoleID, 0)，伙伴仙石查 (0, playerStoneID)（对齐 FiveElementsPackView）。
func BuildRoleFiveElementsWithStonePacket(playerRoleID, playerStoneID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	w.WriteInt32(playerStoneID)
	return NewPacketWithAutoPrevAct(ActionIDRoleFiveElements, w.Bytes())
}

func ParseRoleFiveElementsResponse(payload []byte) (*RoleFiveElementsInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &RoleFiveElementsInfo{}
	ec, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(ec); i++ {
		var s FiveElementEquipSlot
		if s.ID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.ItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.Pos, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if s.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.PlayerStoneID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if s.Count, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		info.Equips = append(info.Equips, s)
	}
	pc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(pc); i++ {
		var p FiveElementProp
		if p.Type, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if p.Value, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if p.Extra, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		info.Props = append(info.Props, p)
	}
	if info.NowLevel, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if info.NowExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if info.TotalExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return info, nil
}

// RoleLevelEntry 通用 [Int role_id, Int level] 列表项（168/14, 116/23, 139/9）。
type RoleLevelEntry struct {
	RoleID int32
	Level  int32
}

func BuildSimpleDetailInfoPacket(actionID uint32) *Packet {
	return NewPacketWithAutoPrevAct(actionID, nil)
}

func ParseRoleLevelListResponse(payload []byte) ([]RoleLevelEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]RoleLevelEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		rid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		lv, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		out = append(out, RoleLevelEntry{RoleID: rid, Level: lv})
	}
	return out, nil
}

type FiveElementsDiskSlot struct {
	PropertyID uint8 // 1=金 2=木 3=水 4=火 5=土
	DiskLevel  uint8
	NowExp     int32
	MaxLevel   uint8
}

// FiveElementsSkillStatusEntry 168/5 主角五行技能状态条目。
type FiveElementsSkillStatusEntry struct {
	ArtID    uint8
	IsActive bool // is_can_use == YES (17)
	IsUsed   bool // is_use == YES (17)
}

// FiveElementsSkillStatus 168/5 get_player_skill_status 响应。
type FiveElementsSkillStatus struct {
	Skills    []FiveElementsSkillStatusEntry
	ZiQiCount int32
}

func BuildFiveElementsSkillStatusPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDFiveElementsSkillStatus, nil)
}

func ParseFiveElementsSkillStatusResponse(payload []byte) (*FiveElementsSkillStatus, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := &FiveElementsSkillStatus{Skills: make([]FiveElementsSkillStatusEntry, 0, cnt)}
	const modFiveElementsYES uint8 = 17
	for i := 0; i < int(cnt); i++ {
		artID, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		canUse, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		isUse, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		out.Skills = append(out.Skills, FiveElementsSkillStatusEntry{
			ArtID:    artID,
			IsActive: canUse == modFiveElementsYES,
			IsUsed:   isUse == modFiveElementsYES,
		})
	}
	if r.Remaining() >= 4 {
		if zq, err := r.ReadInt32(); err == nil {
			out.ZiQiCount = zq
		}
	}
	return out, nil
}

// FiveElementsRoleStone 168/7 伙伴五行仙石数据。
type FiveElementsRoleStone struct {
	PlayerRoleID  int32
	PlayerStoneID int32
	Props         []FiveElementProp
	StoneLevel    uint8
}

func BuildFiveElementsRoleStonePacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDFiveElementsRoleStone, nil)
}

func ParseFiveElementsRoleStoneResponse(payload []byte) ([]FiveElementsRoleStone, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]FiveElementsRoleStone, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var st FiveElementsRoleStone
		// 官方 Mod_FiveElements_Base.get_player_role_five_elements_stone 顺序：
		// player_stone_id, player_role_id, property_list, level
		if st.PlayerStoneID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if st.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		pc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		for j := 0; j < int(pc); j++ {
			var p FiveElementProp
			if p.Type, err = r.ReadUint8(); err != nil {
				return nil, err
			}
			if p.Value, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if p.Extra, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			st.Props = append(st.Props, p)
		}
		if st.StoneLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// FiveElementsAttrAdditionEntry 168/11 五行属性加成激活状态条目。
type FiveElementsAttrAdditionEntry struct {
	AdditionID int32
	IsActive   bool // == YES (17)
}

func BuildFiveElementsAttrAdditionPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacketWithAutoPrevAct(ActionIDFiveElementsAttrAddition, w.Bytes())
}

func ParseFiveElementsAttrAdditionResponse(payload []byte) ([]FiveElementsAttrAdditionEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	const modFiveElementsYES uint8 = 17
	out := make([]FiveElementsAttrAdditionEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		aid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		flag, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		out = append(out, FiveElementsAttrAdditionEntry{AdditionID: aid, IsActive: flag == modFiveElementsYES})
	}
	return out, nil
}

// FiveElementsDiskMaterial 532/0 尾部五行精华库存条目。
type FiveElementsDiskMaterial struct {
	ItemID  int32
	ItemNum int32
}

type FiveElementsDiskPanel struct {
	Potentials []struct {
		PropertyID uint8
		DiskLevel  uint8
		RoleIDs    []int32
		Extra      uint8
	}
	Disks     []FiveElementsDiskSlot
	Materials []FiveElementsDiskMaterial
}

func BuildFiveElementsDiskInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDFiveElementsDiskInfo, nil)
}

func ParseFiveElementsDiskResponse(payload []byte) (*FiveElementsDiskPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &FiveElementsDiskPanel{}
	c1, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(c1); i++ {
		pid, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		dlv, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		rc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		rids, err := readInt32s(r, int(rc))
		if err != nil {
			return nil, err
		}
		ext, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		p.Potentials = append(p.Potentials, struct {
			PropertyID uint8
			DiskLevel  uint8
			RoleIDs    []int32
			Extra      uint8
		}{PropertyID: pid, DiskLevel: dlv, RoleIDs: rids, Extra: ext})
	}
	c2, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(c2); i++ {
		var d FiveElementsDiskSlot
		if d.PropertyID, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if d.DiskLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if d.NowExp, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if d.MaxLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		p.Disks = append(p.Disks, d)
	}
	if r.Remaining() >= 2 {
		c3, err := r.ReadUint16()
		if err == nil {
			for i := 0; i < int(c3); i++ {
				iid, e1 := r.ReadInt32()
				num, e2 := r.ReadInt32()
				if e1 != nil || e2 != nil {
					break
				}
				p.Materials = append(p.Materials, FiveElementsDiskMaterial{ItemID: iid, ItemNum: num})
			}
		}
	}
	return p, nil
}

// FiveElementsDiskSkillState 532/2 单个潜能技能状态。
type FiveElementsDiskSkillState struct {
	SkillID       int32
	SkillLevel    uint8
	IsLock        uint8
	SkillMaxLevel uint8
}

// FiveElementsDiskDetail 532/2 five_elements_disk_info 响应（含潜能点与 12 项潜能技能）。
type FiveElementsDiskDetail struct {
	PropertyID    uint8
	DiskLevel     uint8
	NowExp        int32
	MaxLevel      uint8
	QianNengPoint int32
	Skills        []FiveElementsDiskSkillState
}

func BuildFiveElementsDiskDetailPacket(propertyID uint8) *Packet {
	w := NewWriter()
	w.WriteUint8(propertyID)
	return NewPacketWithAutoPrevAct(ActionIDFiveElementsDiskDetail, w.Bytes())
}

func ParseFiveElementsDiskDetailResponse(payload []byte) (*FiveElementsDiskDetail, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	d := &FiveElementsDiskDetail{}
	var err error
	if d.PropertyID, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.DiskLevel, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.NowExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if d.MaxLevel, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.QianNengPoint, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	d.Skills = make([]FiveElementsDiskSkillState, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var sk FiveElementsDiskSkillState
		if sk.SkillID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sk.SkillLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if sk.IsLock, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if sk.SkillMaxLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		d.Skills = append(d.Skills, sk)
	}
	return d, nil
}

// FiveElementsDiskStoneEntry 532/3 five_elements_stone_info 单颗五行仙石赋属信息。
type FiveElementsDiskStoneEntry struct {
	PlayerStoneID int32
	PropertyID    uint8
	StoneLevel    int32
	RoleID        int32
}

type FiveElementsDiskStonePanel struct {
	Stones             []FiveElementsDiskStoneEntry
	MainRolePropertyID uint8
}

func BuildFiveElementsDiskStoneInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDFiveElementsDiskStoneInfo, nil)
}

func ParseFiveElementsDiskStoneInfoResponse(payload []byte) (*FiveElementsDiskStonePanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := &FiveElementsDiskStonePanel{Stones: make([]FiveElementsDiskStoneEntry, 0, cnt)}
	for i := 0; i < int(cnt); i++ {
		var e FiveElementsDiskStoneEntry
		if e.PlayerStoneID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.PropertyID, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.StoneLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.Stones = append(out.Stones, e)
	}
	if r.Remaining() >= 1 {
		if mp, err := r.ReadUint8(); err == nil {
			out.MainRolePropertyID = mp
		}
	}
	return out, nil
}

// ---- 6. 金丹 (139/0) ----

type GoldenDanEntry struct {
	PlayerDanID  int32
	Height       int32
	DanID        int16
	PlayerRoleID int32
}

func BuildGoldenDanListPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDGoldenDanList, nil)
}

func ParseGoldenDanListResponse(payload []byte) ([]GoldenDanEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]GoldenDanEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var e GoldenDanEntry
		if e.PlayerDanID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.Height, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.DanID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// ---- 7. 命格 (22/6) ----

type RoleFateSlot struct {
	PlayerFateID int32
	FateID       int16
	Level        uint8
	Exp          int32
	PlayerRoleID int32 // upDataExp in 22/6
	Position     uint8 // 实际槽位 position (field 10)
	AttrVal      int32 // wearLevel in 22/6
	TopLevel     uint8 // 命格突破等级 (field 7)
}

type RoleFateListInfo struct {
	Fates         []RoleFateSlot
	FatePower     int32
	CanWearNumber uint8
	MaxLevel      uint8
}

func BuildRoleFateListPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacketWithAutoPrevAct(ActionIDRoleFateList, w.Bytes())
}

// ParseRoleFateListResponse 解析 22/6:
// [[Int, Short, Byte, Int, Int, Byte, Int, Byte, [Short], Int, Byte], Int, Byte, Byte, Byte, Byte, Int, Byte]
func ParseRoleFateListResponse(payload []byte) (*RoleFateListInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &RoleFateListInfo{}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(cnt); i++ {
		var f RoleFateSlot
		if f.PlayerFateID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if f.FateID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if f.Level, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if f.Exp, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if f.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if f.Position, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if f.AttrVal, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if f.TopLevel, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		subCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		for j := 0; j < int(subCnt); j++ {
			if _, err = r.ReadInt16(); err != nil {
				return nil, err
			}
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if pos, err := r.ReadUint8(); err != nil {
			return nil, err
		} else if pos > 0 {
			f.Position = pos
		}
		info.Fates = append(info.Fates, f)
	}
	if info.FatePower, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if info.CanWearNumber, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if _, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if _, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if info.MaxLevel, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	return info, nil
}

// ---- 8. 渡劫 / 境界 (37/0) ----

type RoleDujieInfo struct {
	PlayerRoleID        int32
	NowState            uint8
	NowStateLevel       uint8
	NextState           uint8
	NextStateLevel      uint8
	NeedRoleLevel       int32
	NeedStatePoint      int32
	RoleStatePoint      int32
	PlayerStatePoint    int32
	FunctionOpen        uint8
	NewStageFlag        uint8
}

func BuildRoleDujieInfoPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacketWithAutoPrevAct(ActionIDRoleDujieInfo, w.Bytes())
}

func ParseRoleDujieInfoResponse(payload []byte) (*RoleDujieInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	d := &RoleDujieInfo{}
	var err error
	if d.PlayerRoleID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if d.NowState, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.NowStateLevel, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.NextState, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.NextStateLevel, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if d.NeedRoleLevel, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if d.NeedStatePoint, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if d.RoleStatePoint, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if d.PlayerStatePoint, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if r.Remaining() >= 2 {
		d.FunctionOpen, _ = r.ReadUint8()
		d.NewStageFlag, _ = r.ReadUint8()
	}
	return d, nil
}

// DujieStateName 返回官方 DuJieType 25 阶渡劫境界中文名称。
func DujieStateName(state uint8) string {
	names := []string{
		"凡人",
		"炼气", "筑基", "结丹", "元婴", "化神", "炼虚", "合体", "大乘", "渡劫",
		"仙人一阶", "仙人二阶", "仙人三阶", "仙人四阶", "仙人五阶", "仙人六阶", "仙人七阶", "仙人八阶", "仙人九阶",
		"上仙", "高仙", "太仙", "玄仙", "天仙", "真仙", "神仙",
	}
	if int(state) < len(names) {
		return names[state]
	}
	return fmt.Sprintf("境界%d", state)
}

// FormatDujieRealm 将渡劫境界与小阶段映射为游戏内标准称谓（1=初期, 2=中期, 3=后期），如「神仙后期」。
func FormatDujieRealm(state, level uint8) string {
	base := DujieStateName(state)
	switch level {
	case 1:
		return base + "初期"
	case 2:
		return base + "中期"
	case 3:
		return base + "后期"
	default:
		if level > 3 {
			return fmt.Sprintf("%s%d阶", base, level)
		}
		return base
	}
}

// ---- 9. 伙伴升阶/觉醒/符印/仙魂/元神/特效/淬炼/神器 ----

type RoleUpgradeInfo struct {
	ActivatedSteps int
	TotalSteps     int
	WarPower       int64
	ItemID         int32
}

func BuildRoleUpgradeInfoPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacketWithAutoPrevAct(ActionIDRoleUpgradeInfo, w.Bytes())
}

func ParseRoleUpgradeInfoResponse(payload []byte) (*RoleUpgradeInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info := &RoleUpgradeInfo{TotalSteps: int(cnt)}
	for i := 0; i < int(cnt); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		st, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		if st > 0 {
			info.ActivatedSteps++
		}
	}
	if info.WarPower, err = r.ReadInt64(); err != nil {
		return nil, err
	}
	if info.ItemID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return info, nil
}

type RoleAwakePartnerEntry struct {
	PlayerRoleID int32
	RoleID       int32
	RoleLevel    int32
	ChooseNum    int32
	EquipGrids   []int32
}

func BuildRoleAwakePartnersPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDRoleAwakePartners, nil)
}

func ParseRoleAwakePartnersResponse(payload []byte) ([]RoleAwakePartnerEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]RoleAwakePartnerEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var e RoleAwakePartnerEntry
		if e.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.ChooseNum, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		gc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		if e.EquipGrids, err = readInt32s(r, int(gc)); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

type SigilStuntEntry struct {
	StuntID     uint8
	IsActivate  uint8 // 0=YES(已激活), 1=NO(未激活) (Mod_Sigil_Base.YES=0, NO=1)
	IsActivated bool
}

type PlayerSigilInfo struct {
	CurStuntID uint8
	Stunts     []SigilStuntEntry
}

func BuildPlayerSigilInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPlayerSigilInfo, nil)
}

// ParsePlayerSigilInfoResponse 解析 72/0:
// [Byte cur_stunt_id, [[Byte stunt_id, [[Int item_id, Int have_number]], UByte is_activate]]]
// 注意 Mod_Sigil_Base.YES=0, NO=1。
func ParsePlayerSigilInfoResponse(payload []byte) (*PlayerSigilInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &PlayerSigilInfo{}
	var err error
	if info.CurStuntID, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(cnt); i++ {
		var s SigilStuntEntry
		if s.StuntID, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		mc, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		if err := skipInt32s(r, int(mc)*2); err != nil {
			return nil, err
		}
		if s.IsActivate, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		s.IsActivated = s.IsActivate == 0
		info.Stunts = append(info.Stunts, s)
	}
	return info, nil
}

type PartnerSoulEntry struct {
	PlayerRoleID int32
	RoleID       int32
	Field2       int32
	Field3       int32
	Field4       int32
}

func BuildPartnerSoulListPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPartnerSoulList, nil)
}

func ParsePartnerSoulListResponse(payload []byte) ([]PartnerSoulEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]PartnerSoulEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		v, err := readInt32s(r, 5)
		if err != nil {
			return nil, err
		}
		out = append(out, PartnerSoulEntry{
			PlayerRoleID: v[0], RoleID: v[1], Field2: v[2], Field3: v[3], Field4: v[4],
		})
	}
	return out, nil
}

type RoleAwakeSoulPanel struct {
	MaxLevel  int32
	Advanced  int32
	PlayerExp int32
	AttrCount int
	ShenYiNum int32
	PoYuanNum int32
}

func BuildRoleAwakeSoulPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDRoleAwakeSoulPanel, nil)
}

func ParseRoleAwakeSoulPanelResponse(payload []byte) (*RoleAwakeSoulPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &RoleAwakeSoulPanel{}
	var err error
	if p.MaxLevel, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.Advanced, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.PlayerExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	ac, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	p.AttrCount = int(ac)
	if err := skipInt32s(r, int(ac)*2); err != nil {
		return nil, err
	}
	if p.ShenYiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.PoYuanNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return p, nil
}

type SpecialEffectLevel struct {
	Type  uint8
	Level int16
}

type SpecialEffectInfo struct {
	Infos          []SpecialEffectLevel
	SaintFlag      uint8
	SpecialEffect  int16
	SpecialEffectQ int16
	SageStoneCount int32
}

func BuildSpecialEffectInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDSpecialEffectInfo, nil)
}

func ParseSpecialEffectInfoResponse(payload []byte) (*SpecialEffectInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &SpecialEffectInfo{}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(cnt); i++ {
		t, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		lv, err := r.ReadInt16()
		if err != nil {
			return nil, err
		}
		info.Infos = append(info.Infos, SpecialEffectLevel{Type: t, Level: lv})
	}
	if info.SaintFlag, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if info.SpecialEffect, err = r.ReadInt16(); err != nil {
		return nil, err
	}
	if info.SpecialEffectQ, err = r.ReadInt16(); err != nil {
		return nil, err
	}
	if info.SageStoneCount, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return info, nil
}

type ArmorRefineSkillEntry struct {
	SkillID                 uint8
	Level                   uint8
	RequireArmorRefineLevel uint8
}

type ArmorRefineRoleEntry struct {
	RoleID   int32
	ArmorNum uint8
}

type ArmorRefineStageEntry struct {
	StageID  int32
	IsActive bool
}

type ArmorRefineInfo struct {
	Level              uint8
	SkillCount         int
	Skills             []ArmorRefineSkillEntry
	RoleLevels         map[int32]uint8 // keyed by game role_id (not player_role_id)
	Roles              []ArmorRefineRoleEntry
	RefineStoneNum     int32
	NeedRefineStoneNum int32
	ActiveStageCount   int
	Stages             []ArmorRefineStageEntry
}

func BuildArmorRefineInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDArmorRefineInfo, nil)
}

func ParseArmorRefineInfoResponse(payload []byte) (*ArmorRefineInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &ArmorRefineInfo{RoleLevels: make(map[int32]uint8)}
	var err error
	if info.Level, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	sc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info.SkillCount = int(sc)
	info.Skills = make([]ArmorRefineSkillEntry, 0, int(sc))
	for i := 0; i < int(sc); i++ {
		skillID, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		lv, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		reqLv, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		info.Skills = append(info.Skills, ArmorRefineSkillEntry{
			SkillID:                 skillID,
			Level:                   lv,
			RequireArmorRefineLevel: reqLv,
		})
	}
	rc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info.Roles = make([]ArmorRefineRoleEntry, 0, int(rc))
	for i := 0; i < int(rc); i++ {
		rid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		armorNum, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		info.RoleLevels[rid] = armorNum
		info.Roles = append(info.Roles, ArmorRefineRoleEntry{
			RoleID:   rid,
			ArmorNum: armorNum,
		})
	}
	if info.RefineStoneNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if info.NeedRefineStoneNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	// 可选 6th field: armor_refine_stage_list [[Int armor_refine_stage_id, Byte is_act]] (is_act == 1 表示已激活)
	if sc2, err := r.ReadUint16(); err == nil {
		info.Stages = make([]ArmorRefineStageEntry, 0, int(sc2))
		for i := 0; i < int(sc2); i++ {
			stageID, err := r.ReadInt32()
			if err != nil {
				break
			}
			isAct, err := r.ReadUint8()
			if err != nil {
				break
			}
			active := isAct == 1
			if active {
				info.ActiveStageCount++
			}
			info.Stages = append(info.Stages, ArmorRefineStageEntry{
				StageID:  stageID,
				IsActive: active,
			})
		}
	}
	return info, nil
}

// ---- 10. 主角专属: 成圣 (262/0) & 转生/轮回 (456/1) ----

type MainRoleSaintInfo struct {
	CondCount       int
	IsMainRoleSaint bool
	CanBecomeSaint  bool
	ZiQiNum         int32
}

func BuildMainRoleSaintInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDMainRoleSaintInfo, nil)
}

func ParseMainRoleSaintInfoResponse(payload []byte) (*MainRoleSaintInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info := &MainRoleSaintInfo{CondCount: int(cnt)}
	for i := 0; i < int(cnt); i++ {
		if _, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt64(); err != nil {
			return nil, err
		}
	}
	isSaint, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	canSaint, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	ziqi, err := r.ReadInt32()
	if err != nil {
		return nil, err
	}
	// 官方 Mod_MainRoleSaint_Base: TRUE=0, FALSE=1
	info.IsMainRoleSaint = isSaint == 0
	info.CanBecomeSaint = canSaint == 0
	info.ZiQiNum = ziqi
	return info, nil
}

type MainRoleRebirthPanel struct {
	NowStep      int32
	NowState     uint8
	StoneNum     int32
	ZhulingNum   int32
	ZhulingStart uint8
	ZhulingTime  int32
	CanBreak     bool
}

func BuildMainRoleRebirthPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDMainRoleRebirthPanel, nil)
}

func ParseMainRoleRebirthPanelResponse(payload []byte) (*MainRoleRebirthPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	p := &MainRoleRebirthPanel{}
	var err error
	if p.NowStep, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.NowState, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if p.StoneNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.ZhulingNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if p.ZhulingStart, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	if p.ZhulingTime, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	cb, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	p.CanBreak = cb > 0
	return p, nil
}


// BloodlineFullEntry 描述 116/0 单条血脉完整字段（含佩戴角色 PlayerRoleID 与四圣兽/二段血魄）。
type BloodlineFullEntry struct {
	PlayerBloodlineID  int32
	Level              int32
	Exp                int32
	Potential          int32
	EquipPlayerRoleID  int32
	QingLongPoint      int32
	QingLongRate       int32 // 原始值 / 100 = 一阶青龙成长率
	BaiHuPoint         int32
	BaiHuRate          int32
	ZhuQuePoint        int32
	ZhuQueRate         int32
	XuanWuPoint        int32
	XuanWuRate         int32
	Rank               int32
	IsActivity         bool  // 血脉心魂已激活 (byte == 0, Mod_Bloodline_Base.TRUE)
	IsLevelActivity    bool  // 血魄已升级 (byte == 0)
	HasLimit           bool  // 突破上限 (byte == 0)
	QingLongRate2      int32 // 原始值 / 100 = 二阶青龙成长率
	BaiHuRate2         int32
	ZhuQueRate2        int32
	XuanWuRate2        int32
	MainRoleLevel      int32
	TwoStageLv         int32 // 二段变身阶数 0..5
	TwoStageSkillID    int32 // 二段变身技能 stunt_id (443..452)
	ActivateThirdLater bool  // 血灵结晶已激活 (byte == 0)
}

type BloodlineFullPanel struct {
	Entries []BloodlineFullEntry
	RoleIDs map[int32]int32 // player_role_id -> role_id
}

func ParseBloodlinePanelFull(payload []byte) (*BloodlineFullPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	if _, err := r.ReadUint8(); err != nil { // isWakeUp
		return nil, err
	}
	roleCount, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	roleIDs := make(map[int32]int32, roleCount)
	for i := 0; i < int(roleCount); i++ {
		rv, err := readInt32s(r, 3) // player_role_id, role_id, level
		if err != nil {
			return nil, err
		}
		roleIDs[rv[0]] = rv[1]
		if _, err := r.ReadUint8(); err != nil {
			return nil, err
		}
		if _, err := r.ReadInt16(); err != nil {
			return nil, err
		}
		if _, err := r.ReadUint8(); err != nil {
			return nil, err
		}
	}
	if err := skipInt32s(r, 2); err != nil { // min, cream
		return nil, err
	}
	bloodCount, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	panel := &BloodlineFullPanel{
		Entries: make([]BloodlineFullEntry, 0, bloodCount),
		RoleIDs: roleIDs,
	}
	for i := 0; i < int(bloodCount); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		lv, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		v1, err := readInt32s(r, 5) // exp, potential, equip_role, qingLongPoint, qingLongRate
		if err != nil {
			return nil, err
		}
		if _, err := r.ReadUint8(); err != nil {
			return nil, err
		}
		bh, err := readInt32s(r, 2)
		if err != nil {
			return nil, err
		}
		if _, err := r.ReadUint8(); err != nil {
			return nil, err
		}
		zq, err := readInt32s(r, 2)
		if err != nil {
			return nil, err
		}
		if _, err := r.ReadUint8(); err != nil {
			return nil, err
		}
		xw, err := readInt32s(r, 2)
		if err != nil {
			return nil, err
		}
		if _, err := r.ReadUint8(); err != nil {
			return nil, err
		}
		rank, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		flags, err := r.ReadBytes(3) // isActivity, isLevelActivity, hasLimit (0 == Mod_Bloodline_Base.TRUE)
		if err != nil {
			return nil, err
		}
		var rates2 [4]int32
		for j := 0; j < 4; j++ {
			if rates2[j], err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if _, err := r.ReadUint8(); err != nil {
				return nil, err
			}
		}
		mainLv, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		twoLv, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		twoSkill, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		thirdFlag, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		panel.Entries = append(panel.Entries, BloodlineFullEntry{
			PlayerBloodlineID:  id,
			Level:              int32(lv),
			Exp:                v1[0],
			Potential:          v1[1],
			EquipPlayerRoleID:  v1[2],
			QingLongPoint:      v1[3],
			QingLongRate:       v1[4],
			BaiHuPoint:         bh[0],
			BaiHuRate:          bh[1],
			ZhuQuePoint:        zq[0],
			ZhuQueRate:         zq[1],
			XuanWuPoint:        xw[0],
			XuanWuRate:         xw[1],
			Rank:               rank,
			IsActivity:         flags[0] == 0,
			IsLevelActivity:    flags[1] == 0,
			HasLimit:           flags[2] == 0,
			QingLongRate2:      rates2[0],
			BaiHuRate2:         rates2[1],
			ZhuQueRate2:        rates2[2],
			XuanWuRate2:        rates2[3],
			MainRoleLevel:      mainLv,
			TwoStageLv:         twoLv,
			TwoStageSkillID:    twoSkill,
			ActivateThirdLater: thirdFlag == 0,
		})
	}
	return panel, nil
}
