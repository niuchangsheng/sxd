package protocol

// 神甲（512/0 Mod_ArmorRefine_Base）官方静态表，提取自 Main.swf / armor_refine_NewUI.swf
// com.assist.server.source.ArmorRefineTypeData。

const (
	ArmorRefineMaxLevel      = 20
	ArmorRefineSkillMaxLevel = 5
)

type ArmorRefineSkillLevelMeta struct {
	SkillID                 uint8
	SkillLevel              uint8
	Desc                    string
	RequireArmorRefineLevel uint8
}

type ArmorRefineStageMeta struct {
	ID                      int32
	Name                    string
	Desc                    string
	RequireArmorRefineLevel uint8
	RequireRefineStoneNum   int32
}

var armorRefineSkillNames = map[uint8]string{
	1: "免伤",
	2: "绝技防御",
	3: "额外血量恢复",
	4: "绝对伤害减免",
}

var armorRefineSkillLevels = []ArmorRefineSkillLevelMeta{
	// 1: 免伤
	{SkillID: 1, SkillLevel: 1, Desc: "每片神甲增加3%免伤", RequireArmorRefineLevel: 1},
	{SkillID: 1, SkillLevel: 2, Desc: "每片神甲增加3%免伤，所有角色增加1片初始神甲", RequireArmorRefineLevel: 5},
	{SkillID: 1, SkillLevel: 3, Desc: "每片神甲增加3%免伤，所有角色增加2片初始神甲", RequireArmorRefineLevel: 9},
	{SkillID: 1, SkillLevel: 4, Desc: "每片神甲增加3%免伤，所有角色每回合开始增加2片神甲", RequireArmorRefineLevel: 13},
	{SkillID: 1, SkillLevel: 5, Desc: "每片神甲增加3%免伤，所有角色每回合开始增加3片神甲", RequireArmorRefineLevel: 17},
	// 2: 绝技防御
	{SkillID: 2, SkillLevel: 1, Desc: "每片神甲增加0.8%绝技防御", RequireArmorRefineLevel: 3},
	{SkillID: 2, SkillLevel: 2, Desc: "每片神甲增加绝技防御提升至1.2%", RequireArmorRefineLevel: 7},
	{SkillID: 2, SkillLevel: 3, Desc: "每片神甲增加绝技防御提升至1.5%", RequireArmorRefineLevel: 11},
	{SkillID: 2, SkillLevel: 4, Desc: "每片神甲增加绝技防御提升至1.8%", RequireArmorRefineLevel: 15},
	{SkillID: 2, SkillLevel: 5, Desc: "每片神甲增加绝技防御提升至2%", RequireArmorRefineLevel: 19},
	// 3: 额外血量恢复
	{SkillID: 3, SkillLevel: 1, Desc: "每片神甲增加0.8%额外血量恢复", RequireArmorRefineLevel: 2},
	{SkillID: 3, SkillLevel: 2, Desc: "每片神甲增加额外血量恢复提升至1.2%", RequireArmorRefineLevel: 6},
	{SkillID: 3, SkillLevel: 3, Desc: "每片神甲增加额外血量恢复提升至1.5%", RequireArmorRefineLevel: 10},
	{SkillID: 3, SkillLevel: 4, Desc: "每片神甲增加额外血量恢复提升至1.8%", RequireArmorRefineLevel: 14},
	{SkillID: 3, SkillLevel: 5, Desc: "每片神甲增加额外血量恢复提升至2%", RequireArmorRefineLevel: 18},
	// 4: 绝对伤害减免
	{SkillID: 4, SkillLevel: 1, Desc: "每片神甲增加0.8%绝对伤害减免", RequireArmorRefineLevel: 4},
	{SkillID: 4, SkillLevel: 2, Desc: "每片神甲增加绝对伤害减免提升至1.2%", RequireArmorRefineLevel: 8},
	{SkillID: 4, SkillLevel: 3, Desc: "每片神甲增加绝对伤害减免提升至1.5%", RequireArmorRefineLevel: 12},
	{SkillID: 4, SkillLevel: 4, Desc: "每片神甲增加绝对伤害减免提升至1.8%", RequireArmorRefineLevel: 16},
	{SkillID: 4, SkillLevel: 5, Desc: "每片神甲增加绝对伤害减免提升至2%", RequireArmorRefineLevel: 20},
}

var armorRefineStages = []ArmorRefineStageMeta{
	{
		ID:                      1,
		Name:                    "一阶效果",
		Desc:                    "若自身神甲数量大于等于5/15/25，提升12%/20%/30%三防",
		RequireArmorRefineLevel: 10,
		RequireRefineStoneNum:   600,
	},
	{
		ID:                      2,
		Name:                    "二阶效果",
		Desc:                    "若自身神甲数量大于等于5/15/25，获得5/10/20点气势抑制",
		RequireArmorRefineLevel: 15,
		RequireRefineStoneNum:   800,
	},
	{
		ID:                      3,
		Name:                    "三阶效果",
		Desc:                    "若自身神甲数量大于等于5/15/25，获得10%/16%/25%所有伤害减免",
		RequireArmorRefineLevel: 20,
		RequireRefineStoneNum:   1000,
	},
}

// ArmorRefineSkillName 返回神甲技能名称（1~4）。
func ArmorRefineSkillName(skillID uint8) string {
	if name, ok := armorRefineSkillNames[skillID]; ok {
		return name
	}
	return ""
}

// LookupArmorRefineSkillLevel 返回指定技能与等级的官方配置。
func LookupArmorRefineSkillLevel(skillID, skillLevel uint8) (ArmorRefineSkillLevelMeta, bool) {
	for _, it := range armorRefineSkillLevels {
		if it.SkillID == skillID && it.SkillLevel == skillLevel {
			return it, true
		}
	}
	return ArmorRefineSkillLevelMeta{}, false
}

// LookupArmorRefineStage 返回指定神甲星阶（1~3）的官方配置。
func LookupArmorRefineStage(stageID int32) (ArmorRefineStageMeta, bool) {
	for _, st := range armorRefineStages {
		if st.ID == stageID {
			return st, true
		}
	}
	return ArmorRefineStageMeta{}, false
}
