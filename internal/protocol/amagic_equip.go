// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「诸法器灵（法器与器灵）」协议 (Mod_AmagicEquip_Base, Module 796 / 0x031C) 及官方元数据计算逻辑。
// 依据官方 Main.swf (com.protocols.Mod_AmagicEquip_Base / com.datas.AmagicEquipData /
// com.assist.server.AmagicEquipType / com.assist.server.source.AmagicEquipTypeData)：
//   - panel_info    Act 0 -> 0x031C0000  查询全队主角/伙伴已装备法器与器灵及总等级/总灵阶
//   - item_info     Act 1 -> 0x031C0001  [Int player_role_id] 查询单角色法器/器灵与附魔详情
//   - item_backpack Act 2 -> 0x031C0002  查询背包内全部法器/器灵
package protocol

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"sync"
)

const (
	// ModuleAmagicEquip 诸法器灵模块编号 (0x031C)
	ModuleAmagicEquip uint16 = 796

	// ActionIDAmagicEquipPanelInfo 查询诸法器灵主面板 (796/0)
	ActionIDAmagicEquipPanelInfo uint32 = 0x031C0000
	// ActionIDAmagicEquipItemInfo 查询单角色法器/器灵详情 (796/1)
	ActionIDAmagicEquipItemInfo uint32 = 0x031C0001
	// ActionIDAmagicEquipBackpack 查询法器/器灵背包 (796/2)
	ActionIDAmagicEquipBackpack uint32 = 0x031C0002

	// ItemTypeFaQi 法器道具大类 (ItemType.FaQi)
	ItemTypeFaQi int32 = 420000
	// ItemTypeQiLing 器灵道具大类 (ItemType.QiLing)
	ItemTypeQiLing int32 = 420002
)

// AmagicEquipWeaponWire 表示 796/0、796/1 中单件已装备法器或器灵的原始字段。
type AmagicEquipWeaponWire struct {
	ItemID       int32
	Step         int32
	Level        int32
	EnchantLevel int32
	EnchantStage int32
}

// AmagicEquipRoleWire 表示 796/0、796/1 中单个角色（主角或伙伴）的法器/器灵装备信息。
type AmagicEquipRoleWire struct {
	PlayerRoleID int32
	IsMainRole   bool
	RoleID       int32
	RoleName     string
	RoleLevel    int32
	Equips       []AmagicEquipWeaponWire
	IsDeploy     int8
}

// AmagicEquipTotalLevelWire 表示 796/0 返回的按 item_type (420000法器 / 420002器灵) 汇总的总等级与总灵阶。
type AmagicEquipTotalLevelWire struct {
	ItemType   int32
	TotalLevel int32
	TotalStep  int32
}

// AmagicEquipPanel 表示 796/0 panel_info 响应。
type AmagicEquipPanel struct {
	Roles       []AmagicEquipRoleWire
	TotalLevels []AmagicEquipTotalLevelWire
}

// AmagicEquipEnchantInfo 表示 796/1 item_info 尾部附魔详情。
type AmagicEquipEnchantInfo struct {
	TotalStep          int32
	EnchantLevel       int32
	EnchantStage       int32
	EnchantStageExp    int32
	EnchantItemID      int32
	EnchantItemLevel   int32
	EnchantItemSkillID int32
	EnchantItemStep    int32
	IsHaveEnchant      bool
	OneClickEnchant    int32
}

// AmagicEquipItemInfoResp 表示 796/1 item_info 响应。
type AmagicEquipItemInfoResp struct {
	Role    *AmagicEquipRoleWire
	Enchant *AmagicEquipEnchantInfo
}

// BuildAmagicEquipPanelInfoPacket 构造查询诸法器灵主面板封包 (796/0)。
func BuildAmagicEquipPanelInfoPacket() *Packet {
	return NewPacket(ActionIDAmagicEquipPanelInfo, nil)
}

// BuildAmagicEquipItemInfoPacket 构造查询单角色诸法器灵详情封包 (796/1)。
func BuildAmagicEquipItemInfoPacket(playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerRoleID)
	return NewPacket(ActionIDAmagicEquipItemInfo, w.Bytes())
}

func readAmagicEquipRoleWire(r *Reader) (AmagicEquipRoleWire, error) {
	var role AmagicEquipRoleWire
	var err error
	if role.PlayerRoleID, err = r.ReadInt32(); err != nil {
		return role, fmt.Errorf("%w: read player_role_id: %v", ErrInvalidPayload, err)
	}
	isMain, err := r.ReadInt8()
	if err != nil {
		return role, fmt.Errorf("%w: read is_main_role: %v", ErrInvalidPayload, err)
	}
	role.IsMainRole = isMain == 1
	if role.RoleID, err = r.ReadInt32(); err != nil {
		return role, fmt.Errorf("%w: read role_id: %v", ErrInvalidPayload, err)
	}
	if role.RoleName, err = r.ReadString(); err != nil {
		return role, fmt.Errorf("%w: read role_name: %v", ErrInvalidPayload, err)
	}
	if role.RoleLevel, err = r.ReadInt32(); err != nil {
		return role, fmt.Errorf("%w: read role_level: %v", ErrInvalidPayload, err)
	}
	eqCount, err := r.ReadUint16()
	if err != nil {
		return role, fmt.Errorf("%w: read equip_list len: %v", ErrInvalidPayload, err)
	}
	role.Equips = make([]AmagicEquipWeaponWire, 0, eqCount)
	for i := 0; i < int(eqCount); i++ {
		var w AmagicEquipWeaponWire
		if w.ItemID, err = r.ReadInt32(); err != nil {
			return role, fmt.Errorf("%w: read equip[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if w.Step, err = r.ReadInt32(); err != nil {
			return role, fmt.Errorf("%w: read equip[%d].step: %v", ErrInvalidPayload, i, err)
		}
		if w.Level, err = r.ReadInt32(); err != nil {
			return role, fmt.Errorf("%w: read equip[%d].level: %v", ErrInvalidPayload, i, err)
		}
		if w.EnchantLevel, err = r.ReadInt32(); err != nil {
			return role, fmt.Errorf("%w: read equip[%d].enchant_level: %v", ErrInvalidPayload, i, err)
		}
		if w.EnchantStage, err = r.ReadInt32(); err != nil {
			return role, fmt.Errorf("%w: read equip[%d].enchant_stage: %v", ErrInvalidPayload, i, err)
		}
		role.Equips = append(role.Equips, w)
	}
	if role.IsDeploy, err = r.ReadInt8(); err != nil {
		return role, fmt.Errorf("%w: read is_deploy: %v", ErrInvalidPayload, err)
	}
	return role, nil
}

// ParseAmagicEquipPanelInfo 解析 796/0 panel_info 响应。
func ParseAmagicEquipPanelInfo(payload []byte) (*AmagicEquipPanel, error) {
	r := NewReader(payload)
	panel := &AmagicEquipPanel{}

	roleCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read role_list len: %v", ErrInvalidPayload, err)
	}
	panel.Roles = make([]AmagicEquipRoleWire, 0, roleCount)
	for i := 0; i < int(roleCount); i++ {
		role, err := readAmagicEquipRoleWire(r)
		if err != nil {
			return nil, fmt.Errorf("%w: role[%d]: %v", ErrInvalidPayload, i, err)
		}
		panel.Roles = append(panel.Roles, role)
	}

	totCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read total_level len: %v", ErrInvalidPayload, err)
	}
	panel.TotalLevels = make([]AmagicEquipTotalLevelWire, 0, totCount)
	for i := 0; i < int(totCount); i++ {
		var tl AmagicEquipTotalLevelWire
		if tl.ItemType, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read total_level[%d].item_type: %v", ErrInvalidPayload, i, err)
		}
		if tl.TotalLevel, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read total_level[%d].total_level: %v", ErrInvalidPayload, i, err)
		}
		if tl.TotalStep, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read total_level[%d].total_step: %v", ErrInvalidPayload, i, err)
		}
		panel.TotalLevels = append(panel.TotalLevels, tl)
	}
	return panel, nil
}

// ParseAmagicEquipItemInfo 解析 796/1 item_info 响应。
func ParseAmagicEquipItemInfo(payload []byte) (*AmagicEquipItemInfoResp, error) {
	r := NewReader(payload)
	resp := &AmagicEquipItemInfoResp{}

	roleCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read item_info role len: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(roleCount); i++ {
		role, err := readAmagicEquipRoleWire(r)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			cp := role
			resp.Role = &cp
		}
	}

	resCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read item_info res len: %v", ErrInvalidPayload, err)
	}
	for i := 0; i < int(resCount); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
	}

	if r.Remaining() >= 40 {
		e := &AmagicEquipEnchantInfo{}
		e.TotalStep, _ = r.ReadInt32()
		e.EnchantLevel, _ = r.ReadInt32()
		e.EnchantStage, _ = r.ReadInt32()
		e.EnchantStageExp, _ = r.ReadInt32()
		e.EnchantItemID, _ = r.ReadInt32()
		e.EnchantItemLevel, _ = r.ReadInt32()
		e.EnchantItemSkillID, _ = r.ReadInt32()
		e.EnchantItemStep, _ = r.ReadInt32()
		isHave, _ := r.ReadInt32()
		e.IsHaveEnchant = isHave != 0
		e.OneClickEnchant, _ = r.ReadInt32()
		resp.Enchant = e
	}
	return resp, nil
}

//go:embed amagic_equip_meta.json.gz
var amagicEquipMetaGZ []byte

// AmagicEquipItemMeta 静态法器/器灵元数据。
type AmagicEquipItemMeta struct {
	ID       int32  `json:"id"`
	Name     string `json:"name"`
	ItemType int32  `json:"item_type"` // 420000=法器, 420002=器灵
	Type     int32  `json:"type"`      // 前缀共鸣套装 ID
	Star     int32  `json:"star"`      // 星级 (3/4/5)
	ScrapID  int32  `json:"scrap_id"`
}

// AmagicEquipPrefixMeta 共鸣前缀元数据。
type AmagicEquipPrefixMeta struct {
	ID   int32  `json:"id"`
	Sign string `json:"sign"`
	Name string `json:"name"`
}

// AmagicEquipStepMeta 灵阶解锁法术元数据。
type AmagicEquipStepMeta struct {
	Step      int32 `json:"step"`
	SkillID   int32 `json:"skill_id"`
	UpSkillID int32 `json:"up_skill_id"`
}

// AmagicEquipSkillMeta 法术描述元数据。
type AmagicEquipSkillMeta struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// AmagicEquipTotalLevelAddMeta 总等级加成档位。
type AmagicEquipTotalLevelAddMeta struct {
	Level    int32 `json:"level"`
	ItemType int32 `json:"item_type"`
	Add      int32 `json:"add"`
}

// AmagicEquipTotalStepSkillMeta 总灵阶解锁技能。
type AmagicEquipTotalStepSkillMeta struct {
	ID       int32  `json:"id"`
	Step     int32  `json:"step"`
	Name     string `json:"name"`
	Desc     string `json:"desc"`
	ItemType int32  `json:"item_type"`
}

// AmagicEquipAttrDef 属性名称与展示类型。
type AmagicEquipAttrDef struct {
	Name    string `json:"name"`
	AddType int32  `json:"add_type"` // 1=固定值, 2=百分比
}

type amagicEquipMetaStore struct {
	Items             map[string]AmagicEquipItemMeta   `json:"items"`
	Types             map[string]AmagicEquipPrefixMeta `json:"types"`
	Steps             map[string][]AmagicEquipStepMeta `json:"steps"`
	Skills            map[string]AmagicEquipSkillMeta  `json:"skills"`
	Resonance         map[string]int32                 `json:"resonance"`
	TotalLevelAdd     []AmagicEquipTotalLevelAddMeta   `json:"total_level_add"`
	TotalStepSkills   []AmagicEquipTotalStepSkillMeta  `json:"total_step_skills"`
	AttrDefs          map[string]AmagicEquipAttrDef    `json:"attr_defs"`
	SpecialMul10Attrs []int32                          `json:"special_mul10_attrs"`
	AttrSort          []int32                          `json:"attr_sort"`
	LevelAttrs        map[string][][3]int64            `json:"level_attrs"`
	EnchantAttrs      map[string][][3]int64            `json:"enchant_attrs"`

	mul10Set  map[int32]bool
	sortOrder map[int32]int
}

var (
	amagicEquipMetaOnce sync.Once
	amagicEquipMetaInst *amagicEquipMetaStore
)

func getAmagicEquipMeta() *amagicEquipMetaStore {
	amagicEquipMetaOnce.Do(func() {
		s := &amagicEquipMetaStore{
			mul10Set:  make(map[int32]bool),
			sortOrder: make(map[int32]int),
		}
		zr, err := gzip.NewReader(bytes.NewReader(amagicEquipMetaGZ))
		if err == nil {
			_ = json.NewDecoder(zr).Decode(s)
			_ = zr.Close()
		}
		for _, id := range s.SpecialMul10Attrs {
			s.mul10Set[id] = true
		}
		for idx, id := range s.AttrSort {
			s.sortOrder[id] = idx
		}
		amagicEquipMetaInst = s
	})
	return amagicEquipMetaInst
}

// AmagicEquipAttrEntry 表示一条已解析计算好的法器/器灵属性。
type AmagicEquipAttrEntry struct {
	AttrID     int32
	Name       string
	AddType    int32   // 1=整数值, 2=百分比
	Value      float64 // 基础值（或总览中的基础合计）
	ExtraValue float64 // 总览中由共鸣 + 总等级百分比产生的额外加成
}

// FormatAmagicEquipAttrValue 格式化单条属性值。
func FormatAmagicEquipAttrValue(addType int32, v float64) string {
	if addType == 2 {
		// 对齐 AmagicEquipData.paseWeaponInfo: Number(value * 100).toFixed(1) + "%"
		pct := v * 100.0
		s := fmt.Sprintf("%.1f", pct)
		if len(s) >= 2 && s[len(s)-2:] == ".0" {
			s = s[:len(s)-2]
		}
		return s + "%"
	}
	return strconv.FormatInt(int64(math.Round(v)), 10)
}

// LookupAmagicEquipItem 按 item_id 查询法器/器灵静态元数据。
func LookupAmagicEquipItem(itemID int32) (AmagicEquipItemMeta, bool) {
	m := getAmagicEquipMeta()
	it, ok := m.Items[strconv.Itoa(int(itemID))]
	return it, ok
}

// LookupAmagicEquipPrefix 按共鸣前缀 ID 查询前缀名。
func LookupAmagicEquipPrefix(typeID int32) (AmagicEquipPrefixMeta, bool) {
	m := getAmagicEquipMeta()
	p, ok := m.Types[strconv.Itoa(int(typeID))]
	return p, ok
}

// LookupAmagicEquipSkill 按技能 ID 查询法术详情。
func LookupAmagicEquipSkill(skillID int32) (AmagicEquipSkillMeta, bool) {
	m := getAmagicEquipMeta()
	sk, ok := m.Skills[strconv.Itoa(int(skillID))]
	return sk, ok
}

// AmagicEquipUnlockedSkill 表示某件法器/器灵按灵阶解锁的法术。
type AmagicEquipUnlockedSkill struct {
	Step      int32
	SkillID   int32
	Name      string
	Desc      string
	Activated bool
}

// CalcAmagicEquipSkills 计算法器/器灵各灵阶法术及解锁状态。
func CalcAmagicEquipSkills(itemID, step int32, useUpgraded bool) []AmagicEquipUnlockedSkill {
	m := getAmagicEquipMeta()
	stepRows := m.Steps[strconv.Itoa(int(itemID))]
	if len(stepRows) == 0 {
		return nil
	}
	out := make([]AmagicEquipUnlockedSkill, 0, len(stepRows))
	for _, row := range stepRows {
		sid := row.SkillID
		if useUpgraded && row.UpSkillID > 0 {
			sid = row.UpSkillID
		}
		sk := m.Skills[strconv.Itoa(int(sid))]
		out = append(out, AmagicEquipUnlockedSkill{
			Step:      row.Step,
			SkillID:   sid,
			Name:      sk.Name,
			Desc:      sk.Desc,
			Activated: step >= row.Step,
		})
	}
	return out
}

func decodeAmagicEquipRawAttrs(m *amagicEquipMetaStore, rows [][3]int64) []AmagicEquipAttrEntry {
	if len(rows) == 0 {
		return nil
	}
	out := make([]AmagicEquipAttrEntry, 0, len(rows))
	for _, row := range rows {
		aid := int32(row[0])
		rawVal := float64(row[1])
		rate := float64(row[2])
		if rate <= 0 {
			rate = 1
		}
		val := rawVal / rate
		if m.mul10Set[aid] {
			val *= 10
		}
		def, ok := m.AttrDefs[strconv.Itoa(int(aid))]
		name := def.Name
		addType := def.AddType
		if !ok {
			name = fmt.Sprintf("属性#%d", aid)
			addType = 1
		}
		// 对齐 AmagicEquipType.getAttrList / getEnchantAttrList：attr_type == 46（基础三围加成）按百分比展示
		if aid == 46 {
			addType = 2
		}
		out = append(out, AmagicEquipAttrEntry{
			AttrID:  aid,
			Name:    name,
			AddType: addType,
			Value:   val,
		})
	}
	return out
}

// CalcAmagicEquipLevelAttrs 计算法器/器灵在指定等级的基础属性（对齐 AmagicEquipType.getAttrList）。
func CalcAmagicEquipLevelAttrs(itemID, level int32) []AmagicEquipAttrEntry {
	m := getAmagicEquipMeta()
	rows := m.LevelAttrs[fmt.Sprintf("%d:%d", itemID, level)]
	return decodeAmagicEquipRawAttrs(m, rows)
}

// CalcAmagicEquipEnchantAttrs 计算法器/器灵的附魔属性（对齐 AmagicEquipType.getEnchantAttrList）。
func CalcAmagicEquipEnchantAttrs(itemID, enchantLevel, enchantStage int32) []AmagicEquipAttrEntry {
	if enchantLevel <= 0 && enchantStage <= 0 {
		return nil
	}
	m := getAmagicEquipMeta()
	rows := m.EnchantAttrs[fmt.Sprintf("%d:%d:%d", itemID, enchantLevel, enchantStage)]
	return decodeAmagicEquipRawAttrs(m, rows)
}

// CalcAmagicEquipResonanceAdd 查询共鸣百分比加成（对齐 AmagicEquipType.getResonanceAddRate）。
func CalcAmagicEquipResonanceAdd(prefixType, minStep int32) int32 {
	if prefixType <= 0 || minStep <= 0 {
		return 0
	}
	m := getAmagicEquipMeta()
	return m.Resonance[fmt.Sprintf("%d:%d", prefixType, minStep)]
}

// CalcAmagicEquipTotalLevelAdd 查询指定大类总等级对应的百分比加成（对齐 AmagicEquipType.getCurTotalLevelAdd）。
func CalcAmagicEquipTotalLevelAdd(totalLevel, itemType int32) int32 {
	m := getAmagicEquipMeta()
	var bestLvl, bestAdd int32
	for _, row := range m.TotalLevelAdd {
		if row.ItemType == itemType && row.Level <= totalLevel && row.Level >= bestLvl {
			bestLvl = row.Level
			bestAdd = row.Add
		}
	}
	return bestAdd
}

// AmagicEquipRoleSummary 表示单角色已装备法器+器灵的汇总属性总览与共鸣状态（对齐 AmagicEquipData.paseRoleInfo）。
type AmagicEquipRoleSummary struct {
	IsResonance      bool
	ResonancePrefix  string
	ResonanceStep    int32
	ResonanceAddPct  int32
	FaQiTotalLvAdd   int32
	QiLingTotalLvAdd int32
	TotalAttrs       []AmagicEquipAttrEntry
}

// CalcAmagicEquipRoleSummary 汇总单角色已装备法器与器灵的共鸣与属性总览。
func CalcAmagicEquipRoleSummary(role AmagicEquipRoleWire, totalLevels []AmagicEquipTotalLevelWire) AmagicEquipRoleSummary {
	m := getAmagicEquipMeta()
	var sum AmagicEquipRoleSummary
	for _, tl := range totalLevels {
		switch tl.ItemType {
		case ItemTypeFaQi:
			sum.FaQiTotalLvAdd = CalcAmagicEquipTotalLevelAdd(tl.TotalLevel, ItemTypeFaQi)
		case ItemTypeQiLing:
			sum.QiLingTotalLvAdd = CalcAmagicEquipTotalLevelAdd(tl.TotalLevel, ItemTypeQiLing)
		}
	}

	type acc struct {
		entry      AmagicEquipAttrEntry
		byItemType map[int32]float64
	}
	agg := make(map[int32]*acc)
	addAttr := func(a AmagicEquipAttrEntry, itemType int32) {
		cur, ok := agg[a.AttrID]
		if !ok {
			cur = &acc{
				entry:      AmagicEquipAttrEntry{AttrID: a.AttrID, Name: a.Name, AddType: a.AddType},
				byItemType: make(map[int32]float64),
			}
			agg[a.AttrID] = cur
		}
		cur.entry.Value += a.Value
		cur.byItemType[itemType] += a.Value
	}

	var firstPrefix int32
	var minStep int32
	for _, eq := range role.Equips {
		meta, ok := LookupAmagicEquipItem(eq.ItemID)
		if !ok {
			continue
		}
		if firstPrefix == 0 {
			firstPrefix = meta.Type
			minStep = eq.Step
		} else {
			if firstPrefix == meta.Type {
				sum.IsResonance = true
			}
			if eq.Step < minStep {
				minStep = eq.Step
			}
		}
		for _, a := range CalcAmagicEquipLevelAttrs(eq.ItemID, eq.Level) {
			addAttr(a, meta.ItemType)
		}
		for _, a := range CalcAmagicEquipEnchantAttrs(eq.ItemID, eq.EnchantLevel, eq.EnchantStage) {
			addAttr(a, meta.ItemType)
		}
	}

	if sum.IsResonance && firstPrefix > 0 && minStep > 0 {
		sum.ResonanceStep = minStep
		sum.ResonanceAddPct = CalcAmagicEquipResonanceAdd(firstPrefix, minStep)
		if p, ok := LookupAmagicEquipPrefix(firstPrefix); ok {
			sum.ResonancePrefix = p.Name
		}
	}

	out := make([]AmagicEquipAttrEntry, 0, len(agg))
	for _, cur := range agg {
		// 对齐 AmagicEquipData.paseRoleInfo 额外加成计算：
		// 百分比属性 (add_type==2) 除以 100（数值本身已是百分数，需按 (resonance_add + total_level_add) / 100 比例加成）；
		// 注意 AS3 中 add_type==2 时 local10=1 (值在 AS3 中直接乘整数百分比? 实测基础值 0.2% * 5% = 0.01% -> 实际都是 /100.0)
		// 校准：在 AS3 paseRoleInfo 中 value 已除以 rate(10000)，对于 add_type==2（如 20/10000 = 0.002 -> 展示为 0.2%），
		// 乘以 (res+tot) 再乘 100 等价于按百分数乘 (res+tot)/100.0！
		if v, ok := cur.byItemType[ItemTypeFaQi]; ok {
			pct := float64(sum.ResonanceAddPct+sum.FaQiTotalLvAdd) / 100.0
			cur.entry.ExtraValue += v * pct
		}
		if v, ok := cur.byItemType[ItemTypeQiLing]; ok {
			pct := float64(sum.ResonanceAddPct+sum.QiLingTotalLvAdd) / 100.0
			cur.entry.ExtraValue += v * pct
		}
		out = append(out, cur.entry)
	}
	sort.Slice(out, func(i, j int) bool {
		oi, okI := m.sortOrder[out[i].AttrID]
		oj, okJ := m.sortOrder[out[j].AttrID]
		if okI && okJ && oi != oj {
			return oi < oj
		}
		if okI != okJ {
			return okI
		}
		return out[i].AttrID < out[j].AttrID
	})
	sum.TotalAttrs = out
	return sum
}
