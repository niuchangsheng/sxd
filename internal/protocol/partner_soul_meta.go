package protocol

// Code generated from Main.swf (PartnerSoulType / PartnerSoulArrayTypeData).

type PartnerSoulTurnTableMeta struct {
	ID      int32
	Name    string
	Tier    int32 // 1=一阶轮盘 2=二阶轮盘
	GridID1 int32
	GridID2 int32
}

type PartnerSoulRuneMeta struct {
	ID          int32
	Name        string
	TypeID      int32 // 1=蓝 2=紫 3=金 4=经验
	AttributeID int32 // 1=生命回复 2=伤害加成 3=伤害减免 4=气势回复
	Desc        string
}

type PartnerSoulRuneSkillMeta struct {
	ID   int32
	Name string
	Desc string
}

type PartnerSoulRuneLevelVal struct {
	AttrValue int32 // 主效果数值（type=1）
	WarValue  int32 // 释放战法属性继承百分比（type=2）
}

type PartnerSoulFuJingMeta struct {
	ID          int32
	Name        string
	AttributeID int32
}

type PartnerSoulArraySkillLevelMeta struct {
	SkillID  int32
	Level    int32
	Describe string
	Value    int32
}

var PartnerSoulTurnTablesByID = map[int32]PartnerSoulTurnTableMeta{
	1: {ID: 1, Name: "天之格", Tier: 1, GridID1: 1, GridID2: 11},
	2: {ID: 2, Name: "地之格", Tier: 1, GridID1: 2, GridID2: 12},
	3: {ID: 3, Name: "日之格", Tier: 1, GridID1: 3, GridID2: 13},
	4: {ID: 4, Name: "月之格", Tier: 1, GridID1: 4, GridID2: 14},
	5: {ID: 5, Name: "星之格", Tier: 1, GridID1: 5, GridID2: 15},
	6: {ID: 6, Name: "时之格", Tier: 2, GridID1: 6, GridID2: 16},
	7: {ID: 7, Name: "空之格", Tier: 2, GridID1: 7, GridID2: 17},
	8: {ID: 8, Name: "幻之格", Tier: 2, GridID1: 8, GridID2: 18},
}

var PartnerSoulRuneAttrNames = map[int32]string{
	1: "生命回复",
	2: "伤害加成",
	3: "伤害减免",
	4: "气势回复",
}

var PartnerSoulRunesByID = map[int32]PartnerSoulRuneMeta{
	1: {ID: 1, Name: "蓝色血石", TypeID: 1, AttributeID: 1, Desc: "升至10级可获得15%生命回复与70%释放战法属性加成"},
	2: {ID: 2, Name: "蓝色斗石", TypeID: 1, AttributeID: 2, Desc: "升至10级可获得15%伤害加成与70%释放战法属性加成"},
	3: {ID: 3, Name: "蓝色刚石", TypeID: 1, AttributeID: 3, Desc: "升至10级可获得15%伤害减免与70%释放战法属性加成"},
	4: {ID: 4, Name: "紫色血石", TypeID: 2, AttributeID: 1, Desc: "升至10级可获得25%生命回复与85%释放战法属性加成"},
	5: {ID: 5, Name: "紫色斗石", TypeID: 2, AttributeID: 2, Desc: "升至10级可获得25%伤害加成与85%释放战法属性加成"},
	6: {ID: 6, Name: "紫色刚石", TypeID: 2, AttributeID: 3, Desc: "升至10级可获得25%伤害减免与85%释放战法属性加成"},
	7: {ID: 7, Name: "金色血石", TypeID: 3, AttributeID: 1, Desc: "升至10级可获得35%生命回复与100%释放战法属性加成"},
	8: {ID: 8, Name: "金色斗石", TypeID: 3, AttributeID: 2, Desc: "升至10级可获得35%伤害加成与100%释放战法属性加成"},
	9: {ID: 9, Name: "金色刚石", TypeID: 3, AttributeID: 3, Desc: "升至10级可获得35%伤害减免与100%释放战法属性加成"},
	10: {ID: 10, Name: "小经验石", TypeID: 4, AttributeID: 0, Desc: "0"},
	11: {ID: 11, Name: "中经验石", TypeID: 4, AttributeID: 0, Desc: "0"},
	12: {ID: 12, Name: "大经验石", TypeID: 4, AttributeID: 0, Desc: "0"},
	13: {ID: 13, Name: "蓝色魂石", TypeID: 1, AttributeID: 4, Desc: "升至10级可获得32点气势回复与70%释放战法属性加成"},
	14: {ID: 14, Name: "紫色魂石", TypeID: 2, AttributeID: 4, Desc: "升至10级可获得46点气势回复与85%释放战法属性加成"},
	15: {ID: 15, Name: "金色魂石", TypeID: 3, AttributeID: 4, Desc: "升至10级可获得60点气势回复与100%释放战法属性加成"},
}

var PartnerSoulRuneSkillsByID = map[int32]PartnerSoulRuneSkillMeta{
	1: {ID: 1, Name: "杀将", Desc: "选择被附灵伙伴时必定附加至攻击力最高者"},
	2: {ID: 2, Name: "金刚", Desc: "选择被附灵伙伴时必定附加至防御力最高者"},
	3: {ID: 3, Name: "先锋", Desc: "选择被附灵伙伴时必定附加至己方第一个出手伙伴"},
	4: {ID: 4, Name: "升阳", Desc: "附灵属性加成额外获得50%的加成效果"},
	5: {ID: 5, Name: "狂岚", Desc: "附灵伙伴的战法可造成50%的额外伤害"},
	6: {ID: 6, Name: "迅疾", Desc: "轮盘第一回合必定随机到此格子（若多个此技能则随机其中1个生效）"},
	7: {ID: 7, Name: "过载", Desc: "符石获得经验时可额外获得10%经验加成"},
	8: {ID: 8, Name: "血噬", Desc: "释放附灵战法时回复被附灵角色造成伤害50%的血量"},
	9: {ID: 9, Name: "里手", Desc: "轮盘第二回合必定随机到此格子（若多个此技能则随机其中1个生效）"},
	10: {ID: 10, Name: "潜伏", Desc: "轮盘第三回合必定随机到此格子（若多个此技能则随机其中1个生效）"},
	12: {ID: 12, Name: "兽斩", Desc: "释放附灵战法时有50%概率无视目标不死效果"},
	13: {ID: 13, Name: "隐忍", Desc: "选择附灵伙伴时必定附加至己方最后一个出手伙伴"},
	14: {ID: 14, Name: "蝶舞", Desc: "释放附灵战法时，获得当前回合数*8%的百分比伤害加成与忽视防御"},
}

var PartnerSoulRuneLevelVals = map[[2]int32]PartnerSoulRuneLevelVal{
	{1, 1}: {AttrValue: 6, WarValue: 56},
	{1, 2}: {AttrValue: 7, WarValue: 57},
	{1, 3}: {AttrValue: 8, WarValue: 58},
	{1, 4}: {AttrValue: 9, WarValue: 59},
	{1, 5}: {AttrValue: 10, WarValue: 60},
	{1, 6}: {AttrValue: 11, WarValue: 62},
	{1, 7}: {AttrValue: 12, WarValue: 64},
	{1, 8}: {AttrValue: 13, WarValue: 66},
	{1, 9}: {AttrValue: 14, WarValue: 68},
	{1, 10}: {AttrValue: 15, WarValue: 70},
	{2, 1}: {AttrValue: 6, WarValue: 56},
	{2, 2}: {AttrValue: 7, WarValue: 57},
	{2, 3}: {AttrValue: 8, WarValue: 58},
	{2, 4}: {AttrValue: 9, WarValue: 59},
	{2, 5}: {AttrValue: 10, WarValue: 60},
	{2, 6}: {AttrValue: 11, WarValue: 62},
	{2, 7}: {AttrValue: 12, WarValue: 64},
	{2, 8}: {AttrValue: 13, WarValue: 66},
	{2, 9}: {AttrValue: 14, WarValue: 68},
	{2, 10}: {AttrValue: 15, WarValue: 70},
	{3, 1}: {AttrValue: 6, WarValue: 56},
	{3, 2}: {AttrValue: 7, WarValue: 57},
	{3, 3}: {AttrValue: 8, WarValue: 58},
	{3, 4}: {AttrValue: 9, WarValue: 59},
	{3, 5}: {AttrValue: 10, WarValue: 60},
	{3, 6}: {AttrValue: 11, WarValue: 62},
	{3, 7}: {AttrValue: 12, WarValue: 64},
	{3, 8}: {AttrValue: 13, WarValue: 66},
	{3, 9}: {AttrValue: 14, WarValue: 68},
	{3, 10}: {AttrValue: 15, WarValue: 70},
	{4, 1}: {AttrValue: 11, WarValue: 62},
	{4, 2}: {AttrValue: 12, WarValue: 64},
	{4, 3}: {AttrValue: 13, WarValue: 66},
	{4, 4}: {AttrValue: 14, WarValue: 68},
	{4, 5}: {AttrValue: 15, WarValue: 70},
	{4, 6}: {AttrValue: 17, WarValue: 73},
	{4, 7}: {AttrValue: 19, WarValue: 76},
	{4, 8}: {AttrValue: 21, WarValue: 79},
	{4, 9}: {AttrValue: 23, WarValue: 82},
	{4, 10}: {AttrValue: 25, WarValue: 85},
	{5, 1}: {AttrValue: 11, WarValue: 62},
	{5, 2}: {AttrValue: 12, WarValue: 64},
	{5, 3}: {AttrValue: 13, WarValue: 66},
	{5, 4}: {AttrValue: 14, WarValue: 68},
	{5, 5}: {AttrValue: 15, WarValue: 70},
	{5, 6}: {AttrValue: 17, WarValue: 73},
	{5, 7}: {AttrValue: 19, WarValue: 76},
	{5, 8}: {AttrValue: 21, WarValue: 79},
	{5, 9}: {AttrValue: 23, WarValue: 82},
	{5, 10}: {AttrValue: 25, WarValue: 85},
	{6, 1}: {AttrValue: 11, WarValue: 62},
	{6, 2}: {AttrValue: 12, WarValue: 64},
	{6, 3}: {AttrValue: 13, WarValue: 66},
	{6, 4}: {AttrValue: 14, WarValue: 68},
	{6, 5}: {AttrValue: 15, WarValue: 70},
	{6, 6}: {AttrValue: 17, WarValue: 73},
	{6, 7}: {AttrValue: 19, WarValue: 76},
	{6, 8}: {AttrValue: 21, WarValue: 79},
	{6, 9}: {AttrValue: 23, WarValue: 82},
	{6, 10}: {AttrValue: 25, WarValue: 85},
	{7, 1}: {AttrValue: 16, WarValue: 72},
	{7, 2}: {AttrValue: 17, WarValue: 74},
	{7, 3}: {AttrValue: 18, WarValue: 76},
	{7, 4}: {AttrValue: 19, WarValue: 78},
	{7, 5}: {AttrValue: 20, WarValue: 80},
	{7, 6}: {AttrValue: 23, WarValue: 84},
	{7, 7}: {AttrValue: 26, WarValue: 88},
	{7, 8}: {AttrValue: 29, WarValue: 92},
	{7, 9}: {AttrValue: 32, WarValue: 96},
	{7, 10}: {AttrValue: 35, WarValue: 100},
	{8, 1}: {AttrValue: 16, WarValue: 72},
	{8, 2}: {AttrValue: 17, WarValue: 74},
	{8, 3}: {AttrValue: 18, WarValue: 76},
	{8, 4}: {AttrValue: 19, WarValue: 78},
	{8, 5}: {AttrValue: 20, WarValue: 80},
	{8, 6}: {AttrValue: 23, WarValue: 84},
	{8, 7}: {AttrValue: 26, WarValue: 88},
	{8, 8}: {AttrValue: 29, WarValue: 92},
	{8, 9}: {AttrValue: 32, WarValue: 96},
	{8, 10}: {AttrValue: 35, WarValue: 100},
	{9, 1}: {AttrValue: 16, WarValue: 72},
	{9, 2}: {AttrValue: 17, WarValue: 74},
	{9, 3}: {AttrValue: 18, WarValue: 76},
	{9, 4}: {AttrValue: 19, WarValue: 78},
	{9, 5}: {AttrValue: 20, WarValue: 80},
	{9, 6}: {AttrValue: 23, WarValue: 84},
	{9, 7}: {AttrValue: 26, WarValue: 88},
	{9, 8}: {AttrValue: 29, WarValue: 92},
	{9, 9}: {AttrValue: 32, WarValue: 96},
	{9, 10}: {AttrValue: 35, WarValue: 100},
	{13, 1}: {AttrValue: 5, WarValue: 56},
	{13, 2}: {AttrValue: 8, WarValue: 57},
	{13, 3}: {AttrValue: 11, WarValue: 58},
	{13, 4}: {AttrValue: 14, WarValue: 59},
	{13, 5}: {AttrValue: 17, WarValue: 60},
	{13, 6}: {AttrValue: 20, WarValue: 62},
	{13, 7}: {AttrValue: 23, WarValue: 64},
	{13, 8}: {AttrValue: 26, WarValue: 66},
	{13, 9}: {AttrValue: 29, WarValue: 68},
	{13, 10}: {AttrValue: 32, WarValue: 70},
	{14, 1}: {AttrValue: 10, WarValue: 62},
	{14, 2}: {AttrValue: 14, WarValue: 64},
	{14, 3}: {AttrValue: 18, WarValue: 66},
	{14, 4}: {AttrValue: 22, WarValue: 68},
	{14, 5}: {AttrValue: 26, WarValue: 70},
	{14, 6}: {AttrValue: 30, WarValue: 73},
	{14, 7}: {AttrValue: 34, WarValue: 76},
	{14, 8}: {AttrValue: 38, WarValue: 79},
	{14, 9}: {AttrValue: 42, WarValue: 82},
	{14, 10}: {AttrValue: 46, WarValue: 85},
	{15, 1}: {AttrValue: 15, WarValue: 72},
	{15, 2}: {AttrValue: 20, WarValue: 74},
	{15, 3}: {AttrValue: 25, WarValue: 76},
	{15, 4}: {AttrValue: 30, WarValue: 78},
	{15, 5}: {AttrValue: 35, WarValue: 80},
	{15, 6}: {AttrValue: 40, WarValue: 84},
	{15, 7}: {AttrValue: 45, WarValue: 88},
	{15, 8}: {AttrValue: 50, WarValue: 92},
	{15, 9}: {AttrValue: 55, WarValue: 96},
	{15, 10}: {AttrValue: 60, WarValue: 100},
}

var PartnerSoulArrayGridsByID = map[int32]string{
	1: "乾之格",
	2: "坎之格",
	3: "艮之格",
	4: "震之格",
	5: "巽之格",
	6: "离之格",
	7: "坤之格",
	8: "兑之格",
}

var PartnerSoulFuJingsByID = map[int32]PartnerSoulFuJingMeta{
	1: {ID: 1, Name: "红色血晶", AttributeID: 1},
	2: {ID: 2, Name: "红色斗晶", AttributeID: 2},
	3: {ID: 3, Name: "红色刚晶", AttributeID: 3},
	4: {ID: 4, Name: "红色魂晶", AttributeID: 4},
}

var PartnerSoulFuJingLevelVals = map[[2]int32]PartnerSoulRuneLevelVal{
	{1, 1}: {AttrValue: 35, WarValue: 105},
	{1, 2}: {AttrValue: 40, WarValue: 110},
	{1, 3}: {AttrValue: 45, WarValue: 115},
	{1, 4}: {AttrValue: 50, WarValue: 120},
	{1, 5}: {AttrValue: 55, WarValue: 125},
	{2, 1}: {AttrValue: 35, WarValue: 105},
	{2, 2}: {AttrValue: 40, WarValue: 110},
	{2, 3}: {AttrValue: 45, WarValue: 115},
	{2, 4}: {AttrValue: 50, WarValue: 120},
	{2, 5}: {AttrValue: 55, WarValue: 125},
	{3, 1}: {AttrValue: 35, WarValue: 105},
	{3, 2}: {AttrValue: 40, WarValue: 110},
	{3, 3}: {AttrValue: 45, WarValue: 115},
	{3, 4}: {AttrValue: 50, WarValue: 120},
	{3, 5}: {AttrValue: 55, WarValue: 125},
	{4, 1}: {AttrValue: 60, WarValue: 105},
	{4, 2}: {AttrValue: 65, WarValue: 110},
	{4, 3}: {AttrValue: 70, WarValue: 115},
	{4, 4}: {AttrValue: 75, WarValue: 120},
	{4, 5}: {AttrValue: 80, WarValue: 125},
}

var PartnerSoulArraySkillsByID = map[int32]string{
	1: "神速",
	2: "追命",
	3: "伏击",
	4: "斥候",
	5: "殿后",
	6: "逐影",
	7: "凌锋",
	8: "断云",
	9: "燎阳",
	10: "透体",
	11: "绝牢",
	12: "洞明",
}

var PartnerSoulArraySkillLevels = map[[2]int32]PartnerSoulArraySkillLevelMeta{
	{1, 1}: {SkillID: 1, Level: 1, Describe: "神速1级：卦阵第一回合50%随机到此格子（若多个此技能则等级最高的生效）", Value: 50},
	{1, 2}: {SkillID: 1, Level: 2, Describe: "神速2级：卦阵第一回合60%随机到此格子（若多个此技能则等级最高的生效）", Value: 60},
	{1, 3}: {SkillID: 1, Level: 3, Describe: "神速3级：卦阵第一回合70%随机到此格子（若多个此技能则等级最高的生效）", Value: 70},
	{1, 4}: {SkillID: 1, Level: 4, Describe: "神速4级：卦阵第一回合80%随机到此格子（若多个此技能则等级最高的生效）", Value: 80},
	{1, 5}: {SkillID: 1, Level: 5, Describe: "神速5级：卦阵第一回合必定随机到此格子（若多个此技能则等级最高的生效）", Value: 100},
	{2, 1}: {SkillID: 2, Level: 1, Describe: "追命1级：卦阵第二回合50%随机到此格子（若多个此技能则等级最高的生效）", Value: 50},
	{2, 2}: {SkillID: 2, Level: 2, Describe: "追命2级：卦阵第二回合60%随机到此格子（若多个此技能则等级最高的生效）", Value: 60},
	{2, 3}: {SkillID: 2, Level: 3, Describe: "追命3级：卦阵第二回合70%随机到此格子（若多个此技能则等级最高的生效）", Value: 70},
	{2, 4}: {SkillID: 2, Level: 4, Describe: "追命4级：卦阵第二回合80%随机到此格子（若多个此技能则等级最高的生效）", Value: 80},
	{2, 5}: {SkillID: 2, Level: 5, Describe: "追命5级：卦阵第二回合必定随机到此格子（若多个此技能则等级最高的生效）", Value: 100},
	{3, 1}: {SkillID: 3, Level: 1, Describe: "伏击1级：卦阵第三回合50%随机到此格子（若多个此技能则等级最高的生效）", Value: 50},
	{3, 2}: {SkillID: 3, Level: 2, Describe: "伏击2级：卦阵第三回合60%随机到此格子（若多个此技能则等级最高的生效）", Value: 60},
	{3, 3}: {SkillID: 3, Level: 3, Describe: "伏击3级：卦阵第三回合70%随机到此格子（若多个此技能则等级最高的生效）", Value: 70},
	{3, 4}: {SkillID: 3, Level: 4, Describe: "伏击4级：卦阵第三回合80%随机到此格子（若多个此技能则等级最高的生效）", Value: 80},
	{3, 5}: {SkillID: 3, Level: 5, Describe: "伏击5级：卦阵第三回合必定随机到此格子（若多个此技能则等级最高的生效）", Value: 100},
	{4, 1}: {SkillID: 4, Level: 1, Describe: "斥候1级：卦阵附灵技能50%附加到轮盘附灵角色的上一顺位", Value: 50},
	{4, 2}: {SkillID: 4, Level: 2, Describe: "斥候2级：卦阵附灵技能60%附加到轮盘附灵角色的上一顺位", Value: 60},
	{4, 3}: {SkillID: 4, Level: 3, Describe: "斥候3级：卦阵附灵技能70%附加到轮盘附灵角色的上一顺位", Value: 70},
	{4, 4}: {SkillID: 4, Level: 4, Describe: "斥候4级：卦阵附灵技能80%附加到轮盘附灵角色的上一顺位", Value: 80},
	{4, 5}: {SkillID: 4, Level: 5, Describe: "斥候5级：卦阵附灵技能必定附加到轮盘附灵角色的上一顺位", Value: 100},
	{5, 1}: {SkillID: 5, Level: 1, Describe: "殿后1级：卦阵附灵技能50%附加到轮盘附灵角色的下一顺位", Value: 50},
	{5, 2}: {SkillID: 5, Level: 2, Describe: "殿后2级：卦阵附灵技能60%附加到轮盘附灵角色的下一顺位", Value: 60},
	{5, 3}: {SkillID: 5, Level: 3, Describe: "殿后3级：卦阵附灵技能70%附加到轮盘附灵角色的下一顺位", Value: 70},
	{5, 4}: {SkillID: 5, Level: 4, Describe: "殿后4级：卦阵附灵技能80%附加到轮盘附灵角色的下一顺位", Value: 80},
	{5, 5}: {SkillID: 5, Level: 5, Describe: "殿后5级：卦阵附灵技能必定附加到轮盘附灵角色的下一顺位", Value: 100},
	{6, 1}: {SkillID: 6, Level: 1, Describe: "逐影1级：释放附灵战法增加5%的额外命中", Value: 5},
	{6, 2}: {SkillID: 6, Level: 2, Describe: "逐影2级：释放附灵战法增加10%的额外命中", Value: 10},
	{6, 3}: {SkillID: 6, Level: 3, Describe: "逐影3级：释放附灵战法增加15%的额外命中", Value: 15},
	{6, 4}: {SkillID: 6, Level: 4, Describe: "逐影4级：释放附灵战法增加30%的额外命中", Value: 30},
	{6, 5}: {SkillID: 6, Level: 5, Describe: "逐影5级：释放附灵战法增加50%的额外命中", Value: 50},
	{7, 1}: {SkillID: 7, Level: 1, Describe: "凌锋1级：释放附灵战法增加5%的额外暴击", Value: 5},
	{7, 2}: {SkillID: 7, Level: 2, Describe: "凌锋2级：释放附灵战法增加10%的额外暴击", Value: 10},
	{7, 3}: {SkillID: 7, Level: 3, Describe: "凌锋3级：释放附灵战法增加15%的额外暴击", Value: 15},
	{7, 4}: {SkillID: 7, Level: 4, Describe: "凌锋4级：释放附灵战法增加30%的额外暴击", Value: 30},
	{7, 5}: {SkillID: 7, Level: 5, Describe: "凌锋5级：释放附灵战法增加50%的额外暴击", Value: 50},
	{8, 1}: {SkillID: 8, Level: 1, Describe: "断云1级：释放附灵战法增加5%的额外破击", Value: 5},
	{8, 2}: {SkillID: 8, Level: 2, Describe: "断云2级：释放附灵战法增加10%的额外破击", Value: 10},
	{8, 3}: {SkillID: 8, Level: 3, Describe: "断云3级：释放附灵战法增加15%的额外破击", Value: 15},
	{8, 4}: {SkillID: 8, Level: 4, Describe: "断云4级：释放附灵战法增加30%的额外破击", Value: 30},
	{8, 5}: {SkillID: 8, Level: 5, Describe: "断云5级：释放附灵战法增加50%的额外破击", Value: 50},
	{9, 1}: {SkillID: 9, Level: 1, Describe: "燎阳1级：附灵属性加成额外获得30%的加成效果", Value: 30},
	{9, 2}: {SkillID: 9, Level: 2, Describe: "燎阳2级：附灵属性加成额外获得40%的加成效果", Value: 40},
	{9, 3}: {SkillID: 9, Level: 3, Describe: "燎阳3级：附灵属性加成额外获得50%的加成效果", Value: 50},
	{9, 4}: {SkillID: 9, Level: 4, Describe: "燎阳4级：附灵属性加成额外获得60%的加成效果", Value: 80},
	{9, 5}: {SkillID: 9, Level: 5, Describe: "燎阳5级：附灵属性加成额外获得80%的加成效果", Value: 50},
	{10, 6}: {SkillID: 10, Level: 6, Describe: "特殊技能：附灵战法无视护盾，并降低目标50%护盾值", Value: 50},
	{11, 6}: {SkillID: 11, Level: 6, Describe: "特殊技能：释放附灵战法后1回合内无法被斩杀", Value: 1},
	{12, 6}: {SkillID: 12, Level: 6, Describe: "特殊技能：附灵战法无视隐身", Value: 100},
}
