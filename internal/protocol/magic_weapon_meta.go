// Code generated from official Main.swf MagicWeaponTypeData & WarAttributeType; DO NOT EDIT manually.
package protocol

import "fmt"

// MagicWeaponMeta 单件法宝基础元数据（来自 MagicWeaponTypeData.magicWeaponList）。
type MagicWeaponMeta struct {
	ID            int32
	Name          string
	ResonanceType int32 // 1=攻伐, 2=守御, 3=妙法
	Health        int32
	Attack        int32
	Defense       int32
	StuntAttack   int32
	StuntDefense  int32
	MagicAttack   int32
	MagicDefense  int32
	Hit           int32
	Dodge         int32
	Critical      int32
	Block         int32
	BreakCritical int32
	BreakBlock    int32
	Kill          int32
	Protect       int32
}

// MagicWeaponSkillMeta 法宝技能（来自 MagicWeaponTypeData.magicWeaponSkillList）。
type MagicWeaponSkillMeta struct {
	MagicWeaponID int32
	SkillLevel    int32 // 1..5 阶
	Name          string
	Desc          string
}

// MagicWeaponDeputyEffect 融合石等级对应的副法宝生效效果（来自 magicWeaponDeputyEffectList）。
type MagicWeaponDeputyEffect struct {
	MagicWeaponType int32 // 2=副法宝一, 3=副法宝二, 4=开启副法宝二
	StoneLevel      int32
	SkillLevel      int32
	AttrEffectPct   int32
}

// MagicWeaponResonanceAttr 法宝共鸣属性条目。
type MagicWeaponResonanceAttr struct {
	AttrType int32
	Value    int32
	Rate     int32 // 1=绝对值, 100/1000/10000=百分比分母
}

var MagicWeaponResonanceTypeNames = map[int32]string{
	1: "攻伐",
	2: "守御",
	3: "妙法",
}

// WarAttributeNames 官方 WarAttributeType.Data (attr_id -> 展示名)。
var WarAttributeNames = map[int32]string{
	1: "生命",
	2: "普攻",
	3: "普防",
	4: "法攻",
	5: "法防",
	6: "绝攻",
	7: "绝防",
	8: "命中",
	9: "挡格",
	10: "闪避",
	11: "暴击",
	12: "气势",
	13: "破击",
	14: "韧性",
	15: "必杀",
	16: "守护",
	17: "绝免",
	18: "普免",
	19: "普伤",
	20: "法伤",
	21: "破军",
	22: "刚毅",
	23: "追魂",
	24: "先攻",
	25: "无极",
	26: "伤害加成",
	27: "伤害减免",
	28: "绝对伤害",
	29: "熔炉buff",
	30: "穿透",
	31: "透率",
	32: "加成",
	33: "抗率",
	34: "抵抗",
	35: "忽视神甲",
	36: "神甲抵抗",
	37: "绝对减伤",
	38: "绝攻伤害",
	39: "剩余气势",
	40: "法攻减免",
	41: "武力",
	42: "绝技",
	43: "法术",
	44: "反伤减免",
	45: "额外恢复",
	46: "基础三围加成",
	47: "气势抑制",
	48: "神甲上限",
	49: "气势恢复",
	50: "气势需求",
	51: "神甲恢复",
	52: "绝攻加成",
	53: "绝防加成",
	54: "普攻加成",
	55: "普防加成",
	56: "法攻加成",
	57: "法防加成",
	58: "生命加成",
	59: "反弹伤害",
	60: "扣除神甲",
	61: "忽视防御",
	62: "成长防御",
	63: "三围",
	64: "全属性",
	65: "暴击加成",
	66: "必杀加成",
	67: "三攻",
	68: "三攻加成",
	69: "三防",
	70: "三防加成",
	71: "封印抵抗",
	72: "封印加成",
	73: "额外闪避",
	74: "额外命中",
	75: "额外韧性",
	76: "额外暴击",
	77: "额外格挡",
	78: "额外破击",
	79: "反伤加成",
	80: "攻击概率属性",
	81: "攻击概率加成",
	82: "防御概率属性",
	83: "防御概率加成",
	84: "全部伤害加成",
	85: "全部伤害减免",
	86: "护盾易损",
	87: "护盾抵抗",
	88: "防御下降抵抗",
	90: "攻击下降抵抗",
	91: "先攻加成",
	92: "法则压制",
	93: "法则抵抗",
	94: "法宝封印抵抗",
	95: "护盾穿透",
	96: "防御抵抗",
	97: "属性提升",
	98: "神魂强度",
	99: "生命削减",
	100: "削减抑制",
	101: "成长攻击",
	102: "护佑概率",
	103: "侵蚀概率",
	104: "绝对伤害加成",
	105: "绝对伤害减免",
	106: "守护加成",
	107: "韧性加成",
	108: "挡格加成",
	109: "复伤减免",
}

var MagicWeaponCatalog = map[int32]MagicWeaponMeta{
	1: {ID: 1, Name: "金蛇伞", ResonanceType: 0, Health: 0, Attack: 0, Defense: 5000, StuntAttack: 0, StuntDefense: 5000, MagicAttack: 0, MagicDefense: 5000, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	2: {ID: 2, Name: "碧玉箫", ResonanceType: 0, Health: 0, Attack: 0, Defense: 0, StuntAttack: 5000, StuntDefense: 0, MagicAttack: 5000, MagicDefense: 0, Hit: 100, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	3: {ID: 3, Name: "混天绫", ResonanceType: 0, Health: 0, Attack: 5000, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 100, BreakCritical: 100, BreakBlock: 0, Kill: 0, Protect: 0},
	4: {ID: 4, Name: "照妖镜", ResonanceType: 0, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 100, Block: 0, BreakCritical: 0, BreakBlock: 100, Kill: 100, Protect: 0},
	5: {ID: 5, Name: "乾坤袋", ResonanceType: 0, Health: 10000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 7500, MagicAttack: 0, MagicDefense: 7500, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	6: {ID: 6, Name: "白虎印", ResonanceType: 0, Health: 0, Attack: 7500, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 100, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 150, Kill: 0, Protect: 0},
	7: {ID: 7, Name: "玄武盾", ResonanceType: 0, Health: 0, Attack: 0, Defense: 7500, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 150, BreakBlock: 0, Kill: 0, Protect: 100},
	8: {ID: 8, Name: "犀牛鼓", ResonanceType: 0, Health: 0, Attack: 0, Defense: 0, StuntAttack: 7500, StuntDefense: 0, MagicAttack: 7500, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 150, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	9: {ID: 9, Name: "凤凰琴", ResonanceType: 0, Health: 15000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 150, BreakCritical: 0, BreakBlock: 0, Kill: 150, Protect: 0},
	10: {ID: 10, Name: "炎龙鼎", ResonanceType: 0, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 150, Dodge: 150, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 150},
	11: {ID: 11, Name: "山河社稷图", ResonanceType: 2, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 200, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 200},
	12: {ID: 12, Name: "三宝玉如意", ResonanceType: 2, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 10000, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	13: {ID: 13, Name: "七宝妙树", ResonanceType: 2, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 200, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 200},
	14: {ID: 14, Name: "十二品莲台", ResonanceType: 3, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 10000, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	15: {ID: 15, Name: "混元金斗", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 10000, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	16: {ID: 16, Name: "太极符印", ResonanceType: 3, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 10000, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 200, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	17: {ID: 17, Name: "通天神火柱", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 200, Kill: 0, Protect: 0},
	18: {ID: 18, Name: "八卦仙衣", ResonanceType: 2, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 200, BreakBlock: 0, Kill: 0, Protect: 200},
	19: {ID: 19, Name: "清净琉璃瓶", ResonanceType: 2, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 200, Critical: 0, Block: 200, BreakCritical: 200, BreakBlock: 0, Kill: 0, Protect: 0},
	20: {ID: 20, Name: "盘古幡", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 200, Kill: 200, Protect: 0},
	21: {ID: 21, Name: "南明离火剑", ResonanceType: 1, Health: 50000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 200, Kill: 0, Protect: 0},
	22: {ID: 22, Name: "玄黄宝塔", ResonanceType: 2, Health: 50000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 10000, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 200},
	23: {ID: 23, Name: "崆峒龙印", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 10000, StuntDefense: 10000, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	24: {ID: 24, Name: "五火神焰扇", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 200, BreakBlock: 200, Kill: 0, Protect: 0},
	25: {ID: 25, Name: "紫金葫芦", ResonanceType: 2, Health: 50000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 10000, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 200, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	26: {ID: 26, Name: "飞龙宝杖", ResonanceType: 3, Health: 0, Attack: 10000, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 200, Kill: 200, Protect: 0},
	27: {ID: 27, Name: "九黎炼妖壶", ResonanceType: 3, Health: 50000, Attack: 0, Defense: 0, StuntAttack: 10000, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	28: {ID: 28, Name: "罗刹芭蕉扇", ResonanceType: 3, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 200, BreakCritical: 200, BreakBlock: 0, Kill: 0, Protect: 200},
	29: {ID: 29, Name: "穿心锁", ResonanceType: 3, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 200, Kill: 0, Protect: 0},
	30: {ID: 30, Name: "凝幽青光戒", ResonanceType: 2, Health: 0, Attack: 10000, Defense: 0, StuntAttack: 10000, StuntDefense: 0, MagicAttack: 10000, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	31: {ID: 31, Name: "玄象琵琶", ResonanceType: 3, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 200, Critical: 0, Block: 0, BreakCritical: 200, BreakBlock: 0, Kill: 0, Protect: 0},
	32: {ID: 32, Name: "乾天火灵珠", ResonanceType: 1, Health: 0, Attack: 10000, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	33: {ID: 33, Name: "猎魂枪", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 10000, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	34: {ID: 34, Name: "玉虚琉璃灯", ResonanceType: 2, Health: 0, Attack: 10000, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 10000, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	35: {ID: 35, Name: "紫金铃", ResonanceType: 1, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 200, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	36: {ID: 36, Name: "打神鞭", ResonanceType: 3, Health: 0, Attack: 0, Defense: 0, StuntAttack: 10000, StuntDefense: 0, MagicAttack: 10000, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	37: {ID: 37, Name: "冰心玉佩", ResonanceType: 3, Health: 20000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	38: {ID: 38, Name: "九霄雷符", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	39: {ID: 39, Name: "罗烟幔", ResonanceType: 3, Health: 50000, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 200, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 0, Protect: 0},
	40: {ID: 40, Name: "玄冰匣", ResonanceType: 2, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 200, Dodge: 0, Critical: 0, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 200},
	41: {ID: 41, Name: "朱雀令", ResonanceType: 1, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 200, Critical: 200, Block: 0, BreakCritical: 0, BreakBlock: 0, Kill: 200, Protect: 0},
	42: {ID: 42, Name: "定风珠", ResonanceType: 2, Health: 0, Attack: 0, Defense: 0, StuntAttack: 0, StuntDefense: 0, MagicAttack: 0, MagicDefense: 0, Hit: 0, Dodge: 0, Critical: 0, Block: 200, BreakCritical: 200, BreakBlock: 0, Kill: 0, Protect: 200},
}

var MagicWeaponSkillCatalog = map[[2]int32]MagicWeaponSkillMeta{
	{1, 1}: {MagicWeaponID: 1, SkillLevel: 1, Name: "金蛇伞一阶", Desc: "进入战场时提高自身10%生命上限"},
	{1, 2}: {MagicWeaponID: 1, SkillLevel: 2, Name: "金蛇伞二阶", Desc: "进入战场时提高自身15%生命上限"},
	{1, 3}: {MagicWeaponID: 1, SkillLevel: 3, Name: "金蛇伞三阶", Desc: "进入战场时提高自身20%生命上限"},
	{1, 4}: {MagicWeaponID: 1, SkillLevel: 4, Name: "金蛇伞四阶", Desc: "进入战场时提高自身25%生命上限"},
	{1, 5}: {MagicWeaponID: 1, SkillLevel: 5, Name: "金蛇伞五阶", Desc: "进入战场时提高自身30%生命上限"},
	{2, 1}: {MagicWeaponID: 2, SkillLevel: 1, Name: "碧玉箫一阶", Desc: "攻击敌方主角时可造成30%的额外伤害"},
	{2, 2}: {MagicWeaponID: 2, SkillLevel: 2, Name: "碧玉箫二阶", Desc: "攻击敌方主角时可造成35%的额外伤害"},
	{2, 3}: {MagicWeaponID: 2, SkillLevel: 3, Name: "碧玉箫三阶", Desc: "攻击敌方主角时可造成40%的额外伤害"},
	{2, 4}: {MagicWeaponID: 2, SkillLevel: 4, Name: "碧玉箫四阶", Desc: "攻击敌方主角时可造成45%的额外伤害"},
	{2, 5}: {MagicWeaponID: 2, SkillLevel: 5, Name: "碧玉箫五阶", Desc: "攻击敌方主角时可造成50%的额外伤害"},
	{3, 1}: {MagicWeaponID: 3, SkillLevel: 1, Name: "混天绫一阶", Desc: "减免20%的普通攻击伤害"},
	{3, 2}: {MagicWeaponID: 3, SkillLevel: 2, Name: "混天绫二阶", Desc: "减免25%的普通攻击伤害"},
	{3, 3}: {MagicWeaponID: 3, SkillLevel: 3, Name: "混天绫三阶", Desc: "减免30%的普通攻击伤害"},
	{3, 4}: {MagicWeaponID: 3, SkillLevel: 4, Name: "混天绫四阶", Desc: "减免35%的普通攻击伤害"},
	{3, 5}: {MagicWeaponID: 3, SkillLevel: 5, Name: "混天绫五阶", Desc: "减免40%的普通攻击伤害"},
	{4, 1}: {MagicWeaponID: 4, SkillLevel: 1, Name: "照妖镜一阶", Desc: "攻击无视敌方5%的防御，暴击时可造成5%的额外伤害"},
	{4, 2}: {MagicWeaponID: 4, SkillLevel: 2, Name: "照妖镜二阶", Desc: "攻击无视敌方7%的防御，暴击时可造成7%的额外伤害"},
	{4, 3}: {MagicWeaponID: 4, SkillLevel: 3, Name: "照妖镜三阶", Desc: "攻击无视敌方9%的防御，暴击时可造成9%的额外伤害"},
	{4, 4}: {MagicWeaponID: 4, SkillLevel: 4, Name: "照妖镜四阶", Desc: "攻击无视敌方12%的防御，暴击时可造成12%的额外伤害"},
	{4, 5}: {MagicWeaponID: 4, SkillLevel: 5, Name: "照妖镜五阶", Desc: "攻击无视敌方15%的防御，暴击时可造成15%的额外伤害"},
	{5, 1}: {MagicWeaponID: 5, SkillLevel: 1, Name: "乾坤袋一阶", Desc: "每回合回复自身损失的10%血量和10气势"},
	{5, 2}: {MagicWeaponID: 5, SkillLevel: 2, Name: "乾坤袋二阶", Desc: "每回合回复自身损失的15%血量和15气势"},
	{5, 3}: {MagicWeaponID: 5, SkillLevel: 3, Name: "乾坤袋三阶", Desc: "每回合回复自身损失的20%血量和20气势"},
	{5, 4}: {MagicWeaponID: 5, SkillLevel: 4, Name: "乾坤袋四阶", Desc: "每回合回复自身损失的25%血量和25气势"},
	{5, 5}: {MagicWeaponID: 5, SkillLevel: 5, Name: "乾坤袋五阶", Desc: "每回合回复自身损失的30%血量和30气势"},
	{6, 1}: {MagicWeaponID: 6, SkillLevel: 1, Name: "白虎印一阶", Desc: "反弹第一次受到的60%绝技伤害"},
	{6, 2}: {MagicWeaponID: 6, SkillLevel: 2, Name: "白虎印二阶", Desc: "反弹第一次受到的70%绝技伤害"},
	{6, 3}: {MagicWeaponID: 6, SkillLevel: 3, Name: "白虎印三阶", Desc: "反弹第一次受到的80%绝技伤害"},
	{6, 4}: {MagicWeaponID: 6, SkillLevel: 4, Name: "白虎印四阶", Desc: "反弹第一次受到的90%绝技伤害"},
	{6, 5}: {MagicWeaponID: 6, SkillLevel: 5, Name: "白虎印五阶", Desc: "反弹第一次受到的100%绝技伤害"},
	{7, 1}: {MagicWeaponID: 7, SkillLevel: 1, Name: "玄武盾一阶", Desc: "减免15%的绝技攻击伤害"},
	{7, 2}: {MagicWeaponID: 7, SkillLevel: 2, Name: "玄武盾二阶", Desc: "减免18%的绝技攻击伤害"},
	{7, 3}: {MagicWeaponID: 7, SkillLevel: 3, Name: "玄武盾三阶", Desc: "减免22%的绝技攻击伤害"},
	{7, 4}: {MagicWeaponID: 7, SkillLevel: 4, Name: "玄武盾四阶", Desc: "减免26%的绝技攻击伤害"},
	{7, 5}: {MagicWeaponID: 7, SkillLevel: 5, Name: "玄武盾五阶", Desc: "减免30%的绝技攻击伤害"},
	{8, 1}: {MagicWeaponID: 8, SkillLevel: 1, Name: "犀牛鼓一阶", Desc: "降低5点自身气势释放需求"},
	{8, 2}: {MagicWeaponID: 8, SkillLevel: 2, Name: "犀牛鼓二阶", Desc: "降低10点自身气势释放需求"},
	{8, 3}: {MagicWeaponID: 8, SkillLevel: 3, Name: "犀牛鼓三阶", Desc: "降低15点自身气势释放需求"},
	{8, 4}: {MagicWeaponID: 8, SkillLevel: 4, Name: "犀牛鼓四阶", Desc: "降低20点自身气势释放需求"},
	{8, 5}: {MagicWeaponID: 8, SkillLevel: 5, Name: "犀牛鼓五阶", Desc: "降低25点自身气势释放需求"},
	{9, 1}: {MagicWeaponID: 9, SkillLevel: 1, Name: "凤凰琴一阶", Desc: "被攻击时有10%概率触发绝对防御"},
	{9, 2}: {MagicWeaponID: 9, SkillLevel: 2, Name: "凤凰琴二阶", Desc: "被攻击时有12%概率触发绝对防御"},
	{9, 3}: {MagicWeaponID: 9, SkillLevel: 3, Name: "凤凰琴三阶", Desc: "被攻击时有14%概率触发绝对防御"},
	{9, 4}: {MagicWeaponID: 9, SkillLevel: 4, Name: "凤凰琴四阶", Desc: "被攻击时有17%概率触发绝对防御"},
	{9, 5}: {MagicWeaponID: 9, SkillLevel: 5, Name: "凤凰琴五阶", Desc: "被攻击时有20%概率触发绝对防御"},
	{10, 1}: {MagicWeaponID: 10, SkillLevel: 1, Name: "炎龙鼎一阶", Desc: "60%概率抵御第一次绝技攻击"},
	{10, 2}: {MagicWeaponID: 10, SkillLevel: 2, Name: "炎龙鼎二阶", Desc: "70%概率抵御第一次绝技攻击"},
	{10, 3}: {MagicWeaponID: 10, SkillLevel: 3, Name: "炎龙鼎三阶", Desc: "80%概率抵御第一次绝技攻击"},
	{10, 4}: {MagicWeaponID: 10, SkillLevel: 4, Name: "炎龙鼎四阶", Desc: "90%概率抵御第一次绝技攻击"},
	{10, 5}: {MagicWeaponID: 10, SkillLevel: 5, Name: "炎龙鼎五阶", Desc: "100%概率抵御第一次绝技攻击"},
	{11, 1}: {MagicWeaponID: 11, SkillLevel: 1, Name: "山河社稷图一阶", Desc: "每次受到伤害不大于自身50%最大血量"},
	{11, 2}: {MagicWeaponID: 11, SkillLevel: 2, Name: "山河社稷图二阶", Desc: "每次受到伤害不大于自身45%最大血量"},
	{11, 3}: {MagicWeaponID: 11, SkillLevel: 3, Name: "山河社稷图三阶", Desc: "每次受到伤害不大于自身40%最大血量"},
	{11, 4}: {MagicWeaponID: 11, SkillLevel: 4, Name: "山河社稷图四阶", Desc: "每次受到伤害不大于自身35%最大血量"},
	{11, 5}: {MagicWeaponID: 11, SkillLevel: 5, Name: "山河社稷图五阶", Desc: "每次受到伤害不大于自身30%最大血量"},
	{12, 1}: {MagicWeaponID: 12, SkillLevel: 1, Name: "三宝玉如意一阶", Desc: "绝技攻击可降低敌方4%当前血量上限，并回复造成伤害20%的血量"},
	{12, 2}: {MagicWeaponID: 12, SkillLevel: 2, Name: "三宝玉如意二阶", Desc: "绝技攻击可降低敌方5%当前血量上限，并回复造成伤害25%的血量"},
	{12, 3}: {MagicWeaponID: 12, SkillLevel: 3, Name: "三宝玉如意三阶", Desc: "绝技攻击可降低敌方6%当前血量上限，并回复造成伤害30%的血量"},
	{12, 4}: {MagicWeaponID: 12, SkillLevel: 4, Name: "三宝玉如意四阶", Desc: "绝技攻击可降低敌方7%当前血量上限，并回复造成伤害35%的血量"},
	{12, 5}: {MagicWeaponID: 12, SkillLevel: 5, Name: "三宝玉如意五阶", Desc: "绝技攻击可降低敌方8%当前血量上限，并回复造成伤害40%的血量"},
	{13, 1}: {MagicWeaponID: 13, SkillLevel: 1, Name: "七宝妙树一阶", Desc: "每回合结束时为全体回复自身损失血量10%的血量，角色阵亡时全体绝对防御1次攻击"},
	{13, 2}: {MagicWeaponID: 13, SkillLevel: 2, Name: "七宝妙树二阶", Desc: "每回合结束时为全体回复自身损失血量12%的血量，角色阵亡时全体绝对防御1次攻击"},
	{13, 3}: {MagicWeaponID: 13, SkillLevel: 3, Name: "七宝妙树三阶", Desc: "每回合结束时为全体回复自身损失血量14%的血量，角色阵亡时全体绝对防御1次攻击"},
	{13, 4}: {MagicWeaponID: 13, SkillLevel: 4, Name: "七宝妙树四阶", Desc: "每回合结束时为全体回复自身损失血量17%的血量，角色阵亡时全体绝对防御2次攻击"},
	{13, 5}: {MagicWeaponID: 13, SkillLevel: 5, Name: "七宝妙树五阶", Desc: "每回合结束时为全体回复自身损失血量20%的血量，角色阵亡时全体绝对防御2次攻击"},
	{14, 1}: {MagicWeaponID: 14, SkillLevel: 1, Name: "十二品莲台一阶", Desc: "增加自身4%全属性，永久免疫中毒、灼烧与混乱"},
	{14, 2}: {MagicWeaponID: 14, SkillLevel: 2, Name: "十二品莲台二阶", Desc: "增加自身5%全属性，永久免疫中毒、灼烧与混乱"},
	{14, 3}: {MagicWeaponID: 14, SkillLevel: 3, Name: "十二品莲台三阶", Desc: "增加自身6%全属性，永久免疫中毒、灼烧与混乱"},
	{14, 4}: {MagicWeaponID: 14, SkillLevel: 4, Name: "十二品莲台四阶", Desc: "增加自身7%全属性，永久免疫中毒、灼烧与混乱"},
	{14, 5}: {MagicWeaponID: 14, SkillLevel: 5, Name: "十二品莲台五阶", Desc: "增加自身8%全属性，永久免疫中毒、灼烧与混乱"},
	{15, 1}: {MagicWeaponID: 15, SkillLevel: 1, Name: "混元金斗一阶", Desc: "回合出手前每被攻击一次即可增加下次出手12%的额外伤害，最多增加100%，若被暴击过则下次攻击必定暴击"},
	{15, 2}: {MagicWeaponID: 15, SkillLevel: 2, Name: "混元金斗二阶", Desc: "回合出手前每被攻击一次即可增加下次出手15%的额外伤害，最多增加100%，若被暴击过则下次攻击必定暴击"},
	{15, 3}: {MagicWeaponID: 15, SkillLevel: 3, Name: "混元金斗三阶", Desc: "回合出手前每被攻击一次即可增加下次出手18%的额外伤害，最多增加100%，若被暴击过则下次攻击必定暴击"},
	{15, 4}: {MagicWeaponID: 15, SkillLevel: 4, Name: "混元金斗四阶", Desc: "回合出手前每被攻击一次即可增加下次出手21%的额外伤害，最多增加100%，若被暴击过则下次攻击必定暴击"},
	{15, 5}: {MagicWeaponID: 15, SkillLevel: 5, Name: "混元金斗五阶", Desc: "回合出手前每被攻击一次即可增加下次出手25%的额外伤害，最多增加100%，若被暴击过则下次攻击必定暴击"},
	{16, 1}: {MagicWeaponID: 16, SkillLevel: 1, Name: "太极符印一阶", Desc: "降低攻击者5点气势，减免并吸收10%所受伤害，最终阵亡时对敌方血量最高者造成法宝吸收总伤害等值的绝对伤害"},
	{16, 2}: {MagicWeaponID: 16, SkillLevel: 2, Name: "太极符印二阶", Desc: "降低攻击者10点气势，减免并吸收15%所受伤害，最终阵亡时对敌方血量最高者造成法宝吸收总伤害等值的绝对伤害"},
	{16, 3}: {MagicWeaponID: 16, SkillLevel: 3, Name: "太极符印三阶", Desc: "降低攻击者15点气势，减免并吸收20%所受伤害，最终阵亡时对敌方血量最高者造成法宝吸收总伤害等值的绝对伤害"},
	{16, 4}: {MagicWeaponID: 16, SkillLevel: 4, Name: "太极符印四阶", Desc: "降低攻击者20点气势，减免并吸收25%所受伤害，最终阵亡时对敌方血量最高者造成法宝吸收总伤害等值的绝对伤害"},
	{16, 5}: {MagicWeaponID: 16, SkillLevel: 5, Name: "太极符印五阶", Desc: "降低攻击者25点气势，减免并吸收30%所受伤害，最终阵亡时对敌方血量最高者造成法宝吸收总伤害等值的绝对伤害"},
	{17, 1}: {MagicWeaponID: 17, SkillLevel: 1, Name: "通天神火柱一阶", Desc: "攻击附加自身命中和破击合计值4倍的绝对伤害，若攻击被目标档格或闪避，永久增加自身破击和命中10%，可叠加"},
	{17, 2}: {MagicWeaponID: 17, SkillLevel: 2, Name: "通天神火柱二阶", Desc: "攻击附加自身命中和破击合计值5倍的绝对伤害，若攻击被目标档格或闪避，永久增加自身破击和命中12%，可叠加"},
	{17, 3}: {MagicWeaponID: 17, SkillLevel: 3, Name: "通天神火柱三阶", Desc: "攻击附加自身命中和破击合计值6倍的绝对伤害，若攻击被目标档格或闪避，永久增加自身破击和命中14%，可叠加"},
	{17, 4}: {MagicWeaponID: 17, SkillLevel: 4, Name: "通天神火柱四阶", Desc: "攻击附加自身命中和破击合计值7倍的绝对伤害，若攻击被目标档格或闪避，永久增加自身破击和命中16%，可叠加"},
	{17, 5}: {MagicWeaponID: 17, SkillLevel: 5, Name: "通天神火柱五阶", Desc: "攻击附加自身命中和破击合计值8倍的绝对伤害，若攻击被目标档格或闪避，永久增加自身破击和命中18%，可叠加"},
	{18, 1}: {MagicWeaponID: 18, SkillLevel: 1, Name: "八卦仙衣一阶", Desc: "获得自身当前血量10%的绝对减伤，自身受到的伤害大于自身剩余血量时，受到所有伤害减免40%；每回合开始获得一次抵御效果，每回合结束时恢复自身血量上限30%的生命值"},
	{18, 2}: {MagicWeaponID: 18, SkillLevel: 2, Name: "八卦仙衣二阶", Desc: "获得自身当前血量15%的绝对减伤，自身受到的伤害大于自身剩余血量时，受到所有伤害减免45%；每回合开始获得一次抵御效果，每回合结束时恢复自身血量上限30%的生命值"},
	{18, 3}: {MagicWeaponID: 18, SkillLevel: 3, Name: "八卦仙衣三阶", Desc: "获得自身当前血量20%的绝对减伤，自身受到的伤害大于自身剩余血量时，受到所有伤害减免50%；每回合开始获得一次抵御效果，每回合结束时恢复自身血量上限30%的生命值"},
	{18, 4}: {MagicWeaponID: 18, SkillLevel: 4, Name: "八卦仙衣四阶", Desc: "获得自身当前血量25%的绝对减伤，自身受到的伤害大于自身剩余血量时，受到所有伤害减免55%；每回合开始获得一次抵御效果，每回合结束时恢复自身血量上限30%的生命值"},
	{18, 5}: {MagicWeaponID: 18, SkillLevel: 5, Name: "八卦仙衣五阶", Desc: "获得自身当前血量30%的绝对减伤，自身受到的伤害大于自身剩余血量时，受到所有伤害减免60%；每回合开始获得一次抵御效果，每回合结束时恢复自身血量上限30%的生命值"},
	{19, 1}: {MagicWeaponID: 19, SkillLevel: 1, Name: "清净琉璃瓶一阶", Desc: "受到攻击后，可为当前场上血量最低的角色增加自身损失血量数值的13%的三防与血量上限，同时攻击目标下一次攻击造成的绝对伤害减少65%"},
	{19, 2}: {MagicWeaponID: 19, SkillLevel: 2, Name: "清净琉璃瓶二阶", Desc: "受到攻击后，可为当前场上血量最低的角色增加自身损失血量数值的16%的三防与血量上限，同时攻击目标下一次攻击造成的绝对伤害减少70%"},
	{19, 3}: {MagicWeaponID: 19, SkillLevel: 3, Name: "清净琉璃瓶三阶", Desc: "受到攻击后，可为当前场上血量最低的角色增加自身损失血量数值的19%的三防与血量上限，同时攻击目标下一次攻击造成的绝对伤害减少75%"},
	{19, 4}: {MagicWeaponID: 19, SkillLevel: 4, Name: "清净琉璃瓶四阶", Desc: "受到攻击后，可为当前场上血量最低的角色增加自身损失血量数值的22%的三防与血量上限，同时攻击目标下一次攻击造成的绝对伤害减少80%"},
	{19, 5}: {MagicWeaponID: 19, SkillLevel: 5, Name: "清净琉璃瓶五阶", Desc: "受到攻击后，可为当前场上血量最低的角色增加自身损失血量数值的25%的三防与血量上限，同时攻击目标下一次攻击造成的绝对伤害减少85%"},
	{20, 1}: {MagicWeaponID: 20, SkillLevel: 1, Name: "盘古幡一阶", Desc: "每回合第一次攻击可造成1.4倍所有伤害,对攻击目标造成的伤害高于目标剩余血量时，减半目标气势并永久提升目标7点气势需求"},
	{20, 2}: {MagicWeaponID: 20, SkillLevel: 2, Name: "盘古幡二阶", Desc: "每回合第一次攻击可造成1.45倍所有伤害,对攻击目标造成的伤害高于目标剩余血量时，减半目标气势并永久提升目标9点气势需求"},
	{20, 3}: {MagicWeaponID: 20, SkillLevel: 3, Name: "盘古幡三阶", Desc: "每回合第一次攻击可造成1.5倍所有伤害,对攻击目标造成的伤害高于目标剩余血量时，减半目标气势并永久提升目标11点气势需求"},
	{20, 4}: {MagicWeaponID: 20, SkillLevel: 4, Name: "盘古幡四阶", Desc: "每回合第一次攻击可造成1.55倍所有伤害,对攻击目标造成的伤害高于目标剩余血量时，减半目标气势并永久提升目标13点气势需求"},
	{20, 5}: {MagicWeaponID: 20, SkillLevel: 5, Name: "盘古幡五阶", Desc: "每回合第一次攻击可造成1.6倍所有伤害,对攻击目标造成的伤害高于目标剩余血量时，减半目标气势并永久提升目标15点气势需求"},
	{21, 1}: {MagicWeaponID: 21, SkillLevel: 1, Name: "南明离火剑一阶", Desc: "每回合结束时，可对敌方防御最低的目标进行一次普通攻击，若此攻击未击杀目标，提升自身15%三攻，可叠加，自身击杀任意1个目标后重置叠攻效果"},
	{21, 2}: {MagicWeaponID: 21, SkillLevel: 2, Name: "南明离火剑二阶", Desc: "每回合结束时，可对敌方防御最低的目标进行一次普通攻击，若此攻击未击杀目标，提升自身17%三攻，可叠加，自身击杀任意1个目标后重置叠攻效果"},
	{21, 3}: {MagicWeaponID: 21, SkillLevel: 3, Name: "南明离火剑三阶", Desc: "每回合结束时，可对敌方防御最低的目标进行一次普通攻击，若此攻击未击杀目标，提升自身20%三攻，可叠加，自身击杀任意1个目标后重置叠攻效果"},
	{21, 4}: {MagicWeaponID: 21, SkillLevel: 4, Name: "南明离火剑四阶", Desc: "每回合结束时，可对敌方防御最低的目标进行一次普通攻击，若此攻击未击杀目标，提升自身22%三攻，可叠加，自身击杀任意1个目标后重置叠攻效果"},
	{21, 5}: {MagicWeaponID: 21, SkillLevel: 5, Name: "南明离火剑五阶", Desc: "每回合结束时，可对敌方防御最低的目标进行一次普通攻击，若此攻击未击杀目标，提升自身25%三攻，可叠加，自身击杀任意1个目标后重置叠攻效果"},
	{22, 1}: {MagicWeaponID: 22, SkillLevel: 1, Name: "玄黄宝塔一阶", Desc: "减免自身受到的30%所有伤害，每回合开始时为全体增加宝塔携带者当前血量8%的护盾，且每有一个己方角色阵亡时回复自身所有损失血量"},
	{22, 2}: {MagicWeaponID: 22, SkillLevel: 2, Name: "玄黄宝塔二阶", Desc: "减免自身受到的35%所有伤害，每回合开始时为全体增加宝塔携带者当前血量9%的护盾，且每有一个己方角色阵亡时回复自身所有损失血量"},
	{22, 3}: {MagicWeaponID: 22, SkillLevel: 3, Name: "玄黄宝塔三阶", Desc: "减免自身受到的40%所有伤害，每回合开始时为全体增加宝塔携带者当前血量10%的护盾，且每有一个己方角色阵亡时回复自身所有损失血量"},
	{22, 4}: {MagicWeaponID: 22, SkillLevel: 4, Name: "玄黄宝塔四阶", Desc: "减免自身受到的45%所有伤害，每回合开始时为全体增加宝塔携带者当前血量11%的护盾，且每有一个己方角色阵亡时回复自身所有损失血量"},
	{22, 5}: {MagicWeaponID: 22, SkillLevel: 5, Name: "玄黄宝塔五阶", Desc: "减免自身受到的50%所有伤害，每回合开始时为全体增加宝塔携带者当前血量12%的护盾，且每有一个己方角色阵亡时回复自身所有损失血量"},
	{23, 1}: {MagicWeaponID: 23, SkillLevel: 1, Name: "崆峒龙印一阶", Desc: "回合首次绝技攻击时，若当前气势大于气势需求2倍，立即进行一次绝技连击，否则下次攻击降低气势需求15点；触发连击后恢复气势需求；法宝携带者在场时，己方复活角色下一次攻击无视气势需求，并附加复活血量20%的绝对伤害"},
	{23, 2}: {MagicWeaponID: 23, SkillLevel: 2, Name: "崆峒龙印二阶", Desc: "回合首次绝技攻击时，若当前气势大于气势需求2倍，立即进行一次绝技连击，否则下次攻击降低气势需求20点；触发连击后恢复气势需求；法宝携带者在场时，己方复活角色下一次攻击无视气势需求，并附加复活血量25%的绝对伤害"},
	{23, 3}: {MagicWeaponID: 23, SkillLevel: 3, Name: "崆峒龙印三阶", Desc: "回合首次绝技攻击时，若当前气势大于气势需求2倍，立即进行一次绝技连击，否则下次攻击降低气势需求25点；触发连击后恢复气势需求；法宝携带者在场时，己方复活角色下一次攻击无视气势需求，并附加复活血量30%的绝对伤害"},
	{23, 4}: {MagicWeaponID: 23, SkillLevel: 4, Name: "崆峒龙印四阶", Desc: "回合首次绝技攻击时，若当前气势大于气势需求2倍，立即进行一次绝技连击，否则下次攻击降低气势需求30点；触发连击后恢复气势需求；法宝携带者在场时，己方复活角色下一次攻击无视气势需求，并附加复活血量35%的绝对伤害"},
	{23, 5}: {MagicWeaponID: 23, SkillLevel: 5, Name: "崆峒龙印五阶", Desc: "回合首次绝技攻击时，若当前气势大于气势需求2倍，立即进行一次绝技连击，否则下次攻击降低气势需求35点；触发连击后恢复气势需求；法宝携带者在场时，己方复活角色下一次攻击无视气势需求，并附加复活血量40%的绝对伤害"},
	{24, 1}: {MagicWeaponID: 24, SkillLevel: 1, Name: "五火神焰扇一阶", Desc: "携带者在场时，己方攻击附加携带者8%攻击力的绝对伤害；携带者攻击时若自身血量≥50%上限，附加自身当前血量20%的绝对伤害，否则回复本次伤害20%的血量"},
	{24, 2}: {MagicWeaponID: 24, SkillLevel: 2, Name: "五火神焰扇二阶", Desc: "携带者在场时，己方攻击附加携带者9%攻击力的绝对伤害；携带者攻击时若自身当前血量≥50%上限，附加自身血量20%的绝对伤害，否则回复本次伤害20%的血量"},
	{24, 3}: {MagicWeaponID: 24, SkillLevel: 3, Name: "五火神焰扇三阶", Desc: "携带者在场时，己方攻击附加携带者10%攻击力的绝对伤害；携带者攻击时若自身血量≥50%上限，附加自身当前血量20%的绝对伤害，否则回复本次伤害20%的血量"},
	{24, 4}: {MagicWeaponID: 24, SkillLevel: 4, Name: "五火神焰扇四阶", Desc: "携带者在场时，己方攻击附加携带者11%攻击力的绝对伤害；携带者攻击时若自身血量≥50%上限，附加自身当前血量20%的绝对伤害，否则回复本次伤害20%的血量"},
	{24, 5}: {MagicWeaponID: 24, SkillLevel: 5, Name: "五火神焰扇五阶", Desc: "携带者在场时，己方攻击附加携带者12%攻击力的绝对伤害；携带者攻击时若自身血量≥50%上限，附加自身当前血量20%的绝对伤害，否则回复本次伤害20%的血量"},
	{25, 1}: {MagicWeaponID: 25, SkillLevel: 1, Name: "紫金葫芦一阶", Desc: "奇数回合开始时，立即获得3层绝对防御护盾，同时每层绝对防御护盾减免10%受到的绝对伤害；每损失1层绝对防御护盾,永久提升己方全体3%攻击与防御"},
	{25, 2}: {MagicWeaponID: 25, SkillLevel: 2, Name: "紫金葫芦二阶", Desc: "奇数回合开始时，立即获得3层绝对防御护盾，同时每层绝对防御护盾减免13%受到的绝对伤害；每损失1层绝对防御护盾,永久提升己方全体3%攻击与防御"},
	{25, 3}: {MagicWeaponID: 25, SkillLevel: 3, Name: "紫金葫芦三阶", Desc: "奇数回合开始时，立即获得3层绝对防御护盾，同时每层绝对防御护盾减免16%受到的绝对伤害；每损失1层绝对防御护盾,永久提升己方全体3%攻击与防御"},
	{25, 4}: {MagicWeaponID: 25, SkillLevel: 4, Name: "紫金葫芦四阶", Desc: "奇数回合开始时，立即获得3层绝对防御护盾，同时每层绝对防御护盾减免20%受到的绝对伤害；每损失1层绝对防御护盾,永久提升己方全体3%攻击与防御"},
	{25, 5}: {MagicWeaponID: 25, SkillLevel: 5, Name: "紫金葫芦五阶", Desc: "奇数回合开始时，立即获得3层绝对防御护盾，同时每层绝对防御护盾减免25%受到的绝对伤害；每损失1层绝对防御护盾,永久提升己方全体3%攻击与防御"},
	{26, 1}: {MagicWeaponID: 26, SkillLevel: 1, Name: "飞龙宝杖一阶", Desc: "当前气势低于气势需求时，免疫降气势，否则免疫晕眩；绝技攻击所有伤害提升10%，并对命中目标攻击最高者封印特技1回合；普通攻击永久偷取命中目标1%攻击力（单次不超过自身攻击10%）"},
	{26, 2}: {MagicWeaponID: 26, SkillLevel: 2, Name: "飞龙宝杖二阶", Desc: "当前气势低于气势需求时，免疫降气势，否则免疫晕眩；绝技攻击所有伤害提升15%，并对命中目标攻击最高者封印特技1回合；普通攻击永久偷取命中目标2%攻击力（单次不超过自身攻击10%）"},
	{26, 3}: {MagicWeaponID: 26, SkillLevel: 3, Name: "飞龙宝杖三阶", Desc: "当前气势低于气势需求时，免疫降气势，否则免疫晕眩；绝技攻击所有伤害提升20%，并对命中目标攻击最高者封印特技1回合；普通攻击永久偷取命中目标3%攻击力（单次不超过自身攻击10%）"},
	{26, 4}: {MagicWeaponID: 26, SkillLevel: 4, Name: "飞龙宝杖四阶", Desc: "当前气势低于气势需求时，免疫降气势，否则免疫晕眩；绝技攻击所有伤害提升25%，并对命中目标攻击最高者封印特技1回合；普通攻击永久偷取命中目标4%攻击力（单次不超过自身攻击10%）"},
	{26, 5}: {MagicWeaponID: 26, SkillLevel: 5, Name: "飞龙宝杖五阶", Desc: "当前气势低于气势需求时，免疫降气势，否则免疫晕眩；绝技攻击所有伤害提升30%，并对命中目标攻击最高者封印特技1回合；普通攻击永久偷取命中目标5%攻击力（单次不超过自身攻击10%）"},
	{27, 1}: {MagicWeaponID: 27, SkillLevel: 1, Name: "九黎炼妖壶一阶", Desc: "每回合首次绝技攻击时，将命中目标中攻击最高与防御最高者（优先非召唤角色）各封印绝技一回合，若为同一人则额外封印神通一回合；每次攻击附加目标生命上限10%的绝对伤害（不超过携带者50%攻击力），若该伤害达上限，永久提升自身2%攻击力（每次出手最多提升1次）"},
	{27, 2}: {MagicWeaponID: 27, SkillLevel: 2, Name: "九黎炼妖壶二阶", Desc: "每回合首次绝技攻击时，将命中目标中攻击最高与防御最高者（优先非召唤角色）各封印绝技一回合，若为同一人则额外封印神通一回合；每次攻击附加目标生命上限10%的绝对伤害（不超过携带者50%攻击力），若该伤害达上限，永久提升自身3%攻击力（每次出手最多提升1次）"},
	{27, 3}: {MagicWeaponID: 27, SkillLevel: 3, Name: "九黎炼妖壶三阶", Desc: "每回合首次绝技攻击时，将命中目标中攻击最高与防御最高者（优先非召唤角色）各封印绝技一回合，若为同一人则额外封印神通一回合；每次攻击附加目标生命上限10%的绝对伤害（不超过携带者50%攻击力），若该伤害达上限，永久提升自身4%攻击力（每次出手最多提升1次）"},
	{27, 4}: {MagicWeaponID: 27, SkillLevel: 4, Name: "九黎炼妖壶四阶", Desc: "每回合首次绝技攻击时，将命中目标中攻击最高与防御最高者（优先非召唤角色）各封印绝技一回合，若为同一人则额外封印神通一回合；每次攻击附加目标生命上限10%的绝对伤害（不超过携带者50%攻击力），若该伤害达上限，永久提升自身5%攻击力（每次出手最多提升1次）"},
	{27, 5}: {MagicWeaponID: 27, SkillLevel: 5, Name: "九黎炼妖壶五阶", Desc: "每回合首次绝技攻击时，将命中目标中攻击最高与防御最高者（优先非召唤角色）各封印绝技一回合，若为同一人则额外封印神通一回合；每次攻击附加目标生命上限10%的绝对伤害（不超过携带者50%攻击力），若该伤害达上限，永久提升自身6%攻击力（每次出手最多提升1次）"},
	{28, 1}: {MagicWeaponID: 28, SkillLevel: 1, Name: "罗刹芭蕉扇一阶", Desc: "携带者在场时，己方被攻击时可减免携带者三防等值的所有伤害，最高减免此次伤害的20%；携带者被击杀时（复活或离场），永久降低击杀者50%三攻并平均加至己方全体（召唤物除外且每场战斗最多生效一次）"},
	{28, 2}: {MagicWeaponID: 28, SkillLevel: 2, Name: "罗刹芭蕉扇二阶", Desc: "携带者在场时，己方被攻击时可减免携带者三防等值的所有伤害，最高减免此次伤害的25%；携带者被击杀时（复活或离场），永久降低击杀者50%三攻并平均加至己方全体（召唤物除外且每场战斗最多生效一次）"},
	{28, 3}: {MagicWeaponID: 28, SkillLevel: 3, Name: "罗刹芭蕉扇三阶", Desc: "携带者在场时，己方被攻击时可减免携带者三防等值的所有伤害，最高减免此次伤害的30%；携带者被击杀时（复活或离场），永久降低击杀者50%三攻并平均加至己方全体（召唤物除外且每场战斗最多生效一次）"},
	{28, 4}: {MagicWeaponID: 28, SkillLevel: 4, Name: "罗刹芭蕉扇四阶", Desc: "携带者在场时，己方被攻击时可减免携带者三防等值的所有伤害，最高减免此次伤害的35%；携带者被击杀时（复活或离场），永久降低击杀者50%三攻并平均加至己方全体（召唤物除外且每场战斗最多生效一次）"},
	{28, 5}: {MagicWeaponID: 28, SkillLevel: 5, Name: "罗刹芭蕉扇五阶", Desc: "携带者在场时，己方被攻击时可减免携带者三防等值的所有伤害，最高减免此次伤害的40%；携带者被击杀时（复活或离场），永久降低击杀者50%三攻并平均加至己方全体（召唤物除外且每场战斗最多生效一次）"},
	{29, 1}: {MagicWeaponID: 29, SkillLevel: 1, Name: "穿心锁一阶", Desc: "进入战斗后，携带者以自身防御类属性的12%提升自身攻击类属性。携带者每回合首次攻击时，若攻击类概率属性之和高于目标的防御类概率属性之和，对该目标随机施加其中一种异常状态（晕眩1回合、禁锢1回合、气势上限永久提升50、全属性永久降低6%）；否则携带者偷取该目标3%攻击类属性（不超过自身6%）。"},
	{29, 2}: {MagicWeaponID: 29, SkillLevel: 2, Name: "穿心锁二阶", Desc: "进入战斗后，携带者以自身防御类属性的14%提升自身攻击类属性。携带者每回合首次攻击时，若攻击类概率属性之和高于目标的防御类概率属性之和，对该目标随机施加其中一种异常状态（晕眩1回合、禁锢1回合、气势上限永久提升50、全属性永久降低6%）；否则携带者偷取该目标3%攻击类属性（不超过自身6%）。"},
	{29, 3}: {MagicWeaponID: 29, SkillLevel: 3, Name: "穿心锁三阶", Desc: "进入战斗后，携带者以自身防御类属性的16%提升自身攻击类属性。携带者每回合首次攻击时，若攻击类概率属性之和高于目标的防御类概率属性之和，对该目标随机施加其中一种异常状态（晕眩1回合、禁锢1回合、气势上限永久提升50、全属性永久降低6%）；否则携带者偷取该目标3%攻击类属性（不超过自身6%）。"},
	{29, 4}: {MagicWeaponID: 29, SkillLevel: 4, Name: "穿心锁四阶", Desc: "进入战斗后，携带者以自身防御类属性的18%提升自身攻击类属性。携带者每回合首次攻击时，若攻击类概率属性之和高于目标的防御类概率属性之和，对该目标随机施加其中一种异常状态（晕眩1回合、禁锢1回合、气势上限永久提升50、全属性永久降低6%）；否则携带者偷取该目标3%攻击类属性（不超过自身6%）。"},
	{29, 5}: {MagicWeaponID: 29, SkillLevel: 5, Name: "穿心锁五阶", Desc: "进入战斗后，携带者以自身防御类属性的20%提升自身攻击类属性。携带者每回合首次攻击时，若攻击类概率属性之和高于目标的防御类概率属性之和，对该目标随机施加其中一种异常状态（晕眩1回合、禁锢1回合、气势上限永久提升50、全属性永久降低6%）；否则携带者偷取该目标3%攻击类属性（不超过自身6%）。"},
	{30, 1}: {MagicWeaponID: 30, SkillLevel: 1, Name: "凝幽青光戒一阶", Desc: "携带者受到致命伤害时，若本回合尚未出手，可复活1次(优先判断，每场战斗限2次)；顺位在自己之前的己方角色，每回合首次攻击永久提升己方全体4%三攻，自身及顺位在自己之后的己方角色，每回合首次攻击对命中目标血量最低者封印绝技与神通1回合"},
	{30, 2}: {MagicWeaponID: 30, SkillLevel: 2, Name: "凝幽青光戒二阶", Desc: "携带者受到致命伤害时，若本回合尚未出手，可复活1次(优先判断，每场战斗限2次)；顺位在自己之前的己方角色，每回合首次攻击永久提升己方全体5%三攻，自身及顺位在自己之后的己方角色，每回合首次攻击对命中目标血量最低者封印绝技与神通1回合"},
	{30, 3}: {MagicWeaponID: 30, SkillLevel: 3, Name: "凝幽青光戒三阶", Desc: "携带者受到致命伤害时，若本回合尚未出手，可复活1次(优先判断，每场战斗限2次)；顺位在自己之前的己方角色，每回合首次攻击永久提升己方全体6%三攻，自身及顺位在自己之后的己方角色，每回合首次攻击对命中目标血量最低者封印绝技与神通1回合"},
	{30, 4}: {MagicWeaponID: 30, SkillLevel: 4, Name: "凝幽青光戒四阶", Desc: "携带者受到致命伤害时，若本回合尚未出手，可复活1次(优先判断，每场战斗限2次)；顺位在自己之前的己方角色，每回合首次攻击永久提升己方全体7%三攻，自身及顺位在自己之后的己方角色，每回合首次攻击对命中目标血量最低者封印绝技与神通1回合"},
	{30, 5}: {MagicWeaponID: 30, SkillLevel: 5, Name: "凝幽青光戒五阶", Desc: "携带者受到致命伤害时，若本回合尚未出手，可复活1次(优先判断，每场战斗限2次)；顺位在自己之前的己方角色，每回合首次攻击永久提升己方全体8%三攻，自身及顺位在自己之后的己方角色，每回合首次攻击对命中目标血量最低者封印绝技与神通1回合"},
	{31, 1}: {MagicWeaponID: 31, SkillLevel: 1, Name: "玄象琵琶一阶", Desc: "场上任意角色绝技攻击后，携带者有60%概率清除自身绝技、神通、气势封印；每次触发该清除效果己方全体提升5%所有伤害减免(上限80%)，若成功清除封印则下次概率降低20%；每回合开始时重置伤害减免比例与清除封印概率"},
	{31, 2}: {MagicWeaponID: 31, SkillLevel: 2, Name: "玄象琵琶二阶", Desc: "场上任意角色绝技攻击后，携带者有70%概率清除自身绝技、神通、气势封印；每次触发该清除效果己方全体提升5%所有伤害减免(上限80%)，若成功清除封印则下次概率降低20%；每回合开始时重置伤害减免比例与清除封印概率"},
	{31, 3}: {MagicWeaponID: 31, SkillLevel: 3, Name: "玄象琵琶三阶", Desc: "场上任意角色绝技攻击后，携带者有80%概率清除自身绝技、神通、气势封印；每次触发该清除效果己方全体提升5%所有伤害减免(上限80%)，若成功清除封印则下次概率降低20%；每回合开始时重置伤害减免比例与清除封印概率"},
	{31, 4}: {MagicWeaponID: 31, SkillLevel: 4, Name: "玄象琵琶四阶", Desc: "场上任意角色绝技攻击后，携带者有90%概率清除自身绝技、神通、气势封印；每次触发该清除效果己方全体提升5%所有伤害减免(上限80%)，若成功清除封印则下次概率降低20%；每回合开始时重置伤害减免比例与清除封印概率"},
	{31, 5}: {MagicWeaponID: 31, SkillLevel: 5, Name: "玄象琵琶五阶", Desc: "场上任意角色绝技攻击后，携带者有100%概率清除自身绝技、神通、气势封印；每次触发该清除效果己方全体提升5%所有伤害减免(上限80%)，若成功清除封印则下次概率降低20%；每回合开始时重置伤害减免比例与清除封印概率"},
	{32, 1}: {MagicWeaponID: 32, SkillLevel: 1, Name: "乾天火灵珠一阶", Desc: "携带者每攻击两次则会使随机一个被攻击目标进入炙炎状态，该状态下出手将损失6%生命上限与1%防御类属性，该状态下无法闪避及抵御,出手后解除。若同一目标再次进入炙炎状态，该炙炎状态将会得到强化，每次损失的生命上限与防御类属性额外增加50%，可叠加"},
	{32, 2}: {MagicWeaponID: 32, SkillLevel: 2, Name: "乾天火灵珠二阶", Desc: "携带者每攻击两次则会使随机一个被攻击目标进入炙炎状态，该状态下出手将损失7%生命上限与2%防御类属性，该状态下无法闪避及抵御,出手后解除。若同一目标再次进入炙炎状态，该炙炎状态将会得到强化，每次损失的生命上限与防御类属性额外增加50%，可叠加"},
	{32, 3}: {MagicWeaponID: 32, SkillLevel: 3, Name: "乾天火灵珠三阶", Desc: "携带者每攻击两次则会使随机一个被攻击目标进入炙炎状态，该状态下出手将损失8%生命上限与2%防御类属性，该状态下无法闪避及抵御,出手后解除。若同一目标再次进入炙炎状态，该炙炎状态将会得到强化，每次损失的生命上限与防御类属性额外增加50%，可叠加"},
	{32, 4}: {MagicWeaponID: 32, SkillLevel: 4, Name: "乾天火灵珠四阶", Desc: "携带者每攻击两次则会使随机一个被攻击目标进入炙炎状态，该状态下出手将损失9%生命上限与4%防御类属性，该状态下无法闪避及抵御,出手后解除。若同一目标再次进入炙炎状态，该炙炎状态将会得到强化，每次损失的生命上限与防御类属性额外增加50%，可叠加"},
	{32, 5}: {MagicWeaponID: 32, SkillLevel: 5, Name: "乾天火灵珠五阶", Desc: "携带者每攻击两次则会使随机一个被攻击目标进入炙炎状态，该状态下出手将损失10%生命上限与5%防御类属性，该状态下无法闪避及抵御,出手后解除。若同一目标再次进入炙炎状态，该炙炎状态将会得到强化，每次损失的生命上限与防御类属性额外增加50%，可叠加"},
	{33, 1}: {MagicWeaponID: 33, SkillLevel: 1, Name: "猎魂枪一阶", Desc: "进入战斗后，携带者立即偷取敌方攻击最高者10%三攻（副本偷取值不超过自身三攻的100%）。双方每有1个角色(非幻象)触发复活，携带者永久提升5%全属性(副本每回合限5次)，每有1个角色(非幻象)阵亡离场，携带者永久提升15%全属性(副本每回合限5次)"},
	{33, 2}: {MagicWeaponID: 33, SkillLevel: 2, Name: "猎魂枪二阶", Desc: "进入战斗后，携带者立即偷取敌方攻击最高者15%三攻（副本偷取值不超过自身三攻的100%）。双方每有1个角色(非幻象)触发复活，携带者永久提升5%全属性(副本每回合限5次)，每有1个角色(非幻象)阵亡离场，携带者永久提升15%全属性(副本每回合限5次)"},
	{33, 3}: {MagicWeaponID: 33, SkillLevel: 3, Name: "猎魂枪三阶", Desc: "进入战斗后，携带者立即偷取敌方攻击最高者20%三攻（副本偷取值不超过自身三攻的100%）。双方每有1个角色(非幻象)触发复活，携带者永久提升5%全属性(副本每回合限5次)，每有1个角色(非幻象)阵亡离场，携带者永久提升15%全属性(副本每回合限5次)"},
	{33, 4}: {MagicWeaponID: 33, SkillLevel: 4, Name: "猎魂枪四阶", Desc: "进入战斗后，携带者立即偷取敌方攻击最高者25%三攻（副本偷取值不超过自身三攻的100%）。双方每有1个角色(非幻象)触发复活，携带者永久提升5%全属性(副本每回合限5次)，每有1个角色(非幻象)阵亡离场，携带者永久提升15%全属性(副本每回合限5次)"},
	{33, 5}: {MagicWeaponID: 33, SkillLevel: 5, Name: "猎魂枪五阶", Desc: "进入战斗后，携带者立即偷取敌方攻击最高者30%三攻（副本偷取值不超过自身三攻的100%）。双方每有1个角色(非幻象)触发复活，携带者永久提升5%全属性(副本每回合限5次)，每有1个角色(非幻象)阵亡离场，携带者永久提升15%全属性(副本每回合限5次)"},
	{34, 1}: {MagicWeaponID: 34, SkillLevel: 1, Name: "玉虚琉璃灯一阶", Desc: "携带者每回合首次攻击，对命中目标中攻击最高者封印绝技、神通、特技1回合；携带者在场时，敌方角色若拥有绝技、神通、特技、气势封印其中1种状态(免疫封印时受到对应封印效果也视为拥有该状态)，则受到所有伤害提升10%,若拥有其中2种状态，则受到攻击无法抵御"},
	{34, 2}: {MagicWeaponID: 34, SkillLevel: 2, Name: "玉虚琉璃灯二阶", Desc: "携带者每回合首次攻击，对命中目标中攻击最高者封印绝技、神通、特技1回合；携带者在场时，敌方角色若拥有绝技、神通、特技、气势封印其中1种状态(免疫封印时受到对应封印效果也视为拥有该状态)，则受到所有伤害提升15%,若拥有其中2种状态，则受到攻击无法抵御"},
	{34, 3}: {MagicWeaponID: 34, SkillLevel: 3, Name: "玉虚琉璃灯三阶", Desc: "携带者每回合首次攻击，对命中目标中攻击最高者封印绝技、神通、特技1回合；携带者在场时，敌方角色若拥有绝技、神通、特技、气势封印其中1种状态(免疫封印时受到对应封印效果也视为拥有该状态)，则受到所有伤害提升20%,若拥有其中2种状态，则受到攻击无法抵御"},
	{34, 4}: {MagicWeaponID: 34, SkillLevel: 4, Name: "玉虚琉璃灯四阶", Desc: "携带者每回合首次攻击，对命中目标中攻击最高者封印绝技、神通、特技1回合；携带者在场时，敌方角色若拥有绝技、神通、特技、气势封印其中1种状态(免疫封印时受到对应封印效果也视为拥有该状态)，则受到所有伤害提升25%,若拥有其中2种状态，则受到攻击无法抵御"},
	{34, 5}: {MagicWeaponID: 34, SkillLevel: 5, Name: "玉虚琉璃灯五阶", Desc: "携带者每回合首次攻击，对命中目标中攻击最高者封印绝技、神通、特技1回合；携带者在场时，敌方角色若拥有绝技、神通、特技、气势封印其中1种状态(免疫封印时受到对应封印效果也视为拥有该状态)，则受到所有伤害提升30%,若拥有其中2种状态，则受到攻击无法抵御"},
	{35, 1}: {MagicWeaponID: 35, SkillLevel: 1, Name: "紫金铃一阶", Desc: "携带者进场时永久降低敌方全体50%命中，每回合首次攻击必定命中并降低随机1个目标20%命中(单次不超过自身闪避的50%)，自身每次被攻击永久提升己方全体3%三防，若触发闪避或额外闪避，增加三防翻倍并额外提升己方全体3%血量上限"},
	{35, 2}: {MagicWeaponID: 35, SkillLevel: 2, Name: "紫金铃二阶", Desc: "携带者进场时永久降低敌方全体50%命中，每回合首次攻击必定命中并降低随机1个目标25%命中(单次不超过自身闪避的50%)，自身每次被攻击永久提升己方全体3%三防，若触发闪避或额外闪避，增加三防翻倍并额外提升己方全体3%血量上限"},
	{35, 3}: {MagicWeaponID: 35, SkillLevel: 3, Name: "紫金铃三阶", Desc: "携带者进场时永久降低敌方全体50%命中，每回合首次攻击必定命中并降低随机1个目标30%命中(单次不超过自身闪避的50%)，自身每次被攻击永久提升己方全体3%三防，若触发闪避或额外闪避，增加三防翻倍并额外提升己方全体3%血量上限"},
	{35, 4}: {MagicWeaponID: 35, SkillLevel: 4, Name: "紫金铃四阶", Desc: "携带者进场时永久降低敌方全体50%命中，每回合首次攻击必定命中并降低随机1个目标35%命中(单次不超过自身闪避的50%)，自身每次被攻击永久提升己方全体3%三防，若触发闪避或额外闪避，增加三防翻倍并额外提升己方全体3%血量上限"},
	{35, 5}: {MagicWeaponID: 35, SkillLevel: 5, Name: "紫金铃五阶", Desc: "携带者进场时永久降低敌方全体50%命中，每回合首次攻击必定命中并降低随机1个目标40%命中(单次不超过自身闪避的50%)，自身每次被攻击永久提升己方全体3%三防，若触发闪避或额外闪避，增加三防翻倍并额外提升己方全体3%血量上限"},
	{36, 1}: {MagicWeaponID: 36, SkillLevel: 1, Name: "打神鞭一阶", Desc: "携带者在场时，敌方任意目标复活后，封印8%全属性(不含血量)持续到回合结束，封印效果可叠加，上限99%，回合结束时永久降低各目标封印属性一半的全属性(单次降低全属性不超过目标30%)，若封印目标阵亡离场，携带者永久获得其被封印属性(每次获得全属性不超过自身10%，副本战斗每回合限3次)"},
	{36, 2}: {MagicWeaponID: 36, SkillLevel: 2, Name: "打神鞭二阶", Desc: "携带者在场时，敌方任意目标复活后，封印10%全属性(不含血量)持续到回合结束，封印效果可叠加，上限99%，回合结束时永久降低各目标封印属性一半的全属性(单次降低全属性不超过目标30%)，若封印目标阵亡离场，携带者永久获得其被封印属性(每次获得全属性不超过自身10%，副本战斗每回合限3次)"},
	{36, 3}: {MagicWeaponID: 36, SkillLevel: 3, Name: "打神鞭三阶", Desc: "携带者在场时，敌方任意目标复活后，封印12%全属性(不含血量)持续到回合结束，封印效果可叠加，上限99%，回合结束时永久降低各目标封印属性一半的全属性(单次降低全属性不超过目标30%)，若封印目标阵亡离场，携带者永久获得其被封印属性(每次获得全属性不超过自身10%，副本战斗每回合限3次)"},
	{36, 4}: {MagicWeaponID: 36, SkillLevel: 4, Name: "打神鞭四阶", Desc: "携带者在场时，敌方任意目标复活后，封印14%全属性(不含血量)持续到回合结束，封印效果可叠加，上限99%，回合结束时永久降低各目标封印属性一半的全属性(单次降低全属性不超过目标30%)，若封印目标阵亡离场，携带者永久获得其被封印属性(每次获得全属性不超过自身10%，副本战斗每回合限3次)"},
	{36, 5}: {MagicWeaponID: 36, SkillLevel: 5, Name: "打神鞭五阶", Desc: "携带者在场时，敌方任意目标复活后，封印16%全属性(不含血量)持续到回合结束，封印效果可叠加，上限99%，回合结束时永久降低各目标封印属性一半的全属性(单次降低全属性不超过目标30%)，若封印目标阵亡离场，携带者永久获得其被封印属性(每次获得全属性不超过自身10%，副本战斗每回合限3次)"},
	{37, 1}: {MagicWeaponID: 37, SkillLevel: 1, Name: "冰心玉佩一阶", Desc: "携带者可获得自身三防50%的绝对伤害减免，携带者攻击前，可降低被攻击目标当前40%的生命护盾，携带者若未阵亡离场（替补生效），对方全体获得的生命护盾减少20%"},
	{37, 2}: {MagicWeaponID: 37, SkillLevel: 2, Name: "冰心玉佩二阶", Desc: "携带者可获得自身三防50%的绝对伤害减免，携带者攻击前，可降低被攻击目标当前45%的生命护盾，携带者若未阵亡离场（替补生效），对方全体获得的生命护盾减少25%"},
	{37, 3}: {MagicWeaponID: 37, SkillLevel: 3, Name: "冰心玉佩三阶", Desc: "携带者可获得自身三防50%的绝对伤害减免，携带者攻击前，可降低被攻击目标当前50%的生命护盾，携带者若未阵亡离场（替补生效），对方全体获得的生命护盾减少30%"},
	{37, 4}: {MagicWeaponID: 37, SkillLevel: 4, Name: "冰心玉佩四阶", Desc: "携带者可获得自身三防50%的绝对伤害减免，携带者攻击前，可降低被攻击目标当前55%的生命护盾，携带者若未阵亡离场（替补生效），对方全体获得的生命护盾减少35%"},
	{37, 5}: {MagicWeaponID: 37, SkillLevel: 5, Name: "冰心玉佩五阶", Desc: "携带者可获得自身三防50%的绝对伤害减免，携带者攻击前，可降低被攻击目标当前60%的生命护盾，携带者若未阵亡离场（替补生效），对方全体获得的生命护盾减少40%"},
	{38, 1}: {MagicWeaponID: 38, SkillLevel: 1, Name: "九霄雷符一阶", Desc: "携带者每回合首次攻击前，若己方角色（不含幻象）神甲之和大于对方角色之和，可进行一次战法连击，否则己方全体增加2点神甲上限（最多增加至50）；携带者绝技攻击后，可额外降低被攻击目标30%当前神甲，且每回合首次绝技攻击可额外减少目标2点神甲上限（最多降低至20）"},
	{38, 2}: {MagicWeaponID: 38, SkillLevel: 2, Name: "九霄雷符二阶", Desc: "携带者每回合首次攻击前，若己方角色（不含幻象）神甲之和大于对方角色之和，可进行一次战法连击，否则己方全体增加2点神甲上限（最多增加至50）；携带者绝技攻击后，可额外降低被攻击目标35%当前神甲，且每回合首次绝技攻击可额外减少目标2点神甲上限（最多降低至20）"},
	{38, 3}: {MagicWeaponID: 38, SkillLevel: 3, Name: "九霄雷符三阶", Desc: "携带者每回合首次攻击前，若己方角色（不含幻象）神甲之和大于对方角色之和，可进行一次战法连击，否则己方全体增加2点神甲上限（最多增加至50）；携带者绝技攻击后，可额外降低被攻击目标40%当前神甲，且每回合首次绝技攻击可额外减少目标2点神甲上限（最多降低至20）"},
	{38, 4}: {MagicWeaponID: 38, SkillLevel: 4, Name: "九霄雷符四阶", Desc: "携带者每回合首次攻击前，若己方角色（不含幻象）神甲之和大于对方角色之和，可进行一次战法连击，否则己方全体增加2点神甲上限（最多增加至50）；携带者绝技攻击后，可额外降低被攻击目标45%当前神甲，且每回合首次绝技攻击可额外减少目标2点神甲上限（最多降低至20）"},
	{38, 5}: {MagicWeaponID: 38, SkillLevel: 5, Name: "九霄雷符五阶", Desc: "携带者每回合首次攻击前，若己方角色（不含幻象）神甲之和大于对方角色之和，可进行一次战法连击，否则己方全体增加2点神甲上限（最多增加至50）；携带者绝技攻击后，可额外降低被攻击目标50%当前神甲，且每回合首次绝技攻击可额外减少目标2点神甲上限（最多降低至20）"},
	{39, 1}: {MagicWeaponID: 39, SkillLevel: 1, Name: "罗烟幔一阶", Desc: "自身登场的前3回合，若自身不是对方唯一攻击目标，可将其取消，每次取消获得0.5%的全属性加成（含生命上限）最大不超过25次，效果结束后若取消次数大于20次，额外获得10层绝对防御护盾与持续2回合的不死效果"},
	{39, 2}: {MagicWeaponID: 39, SkillLevel: 2, Name: "罗烟幔二阶", Desc: "自身登场的前3回合，若自身不是对方唯一攻击目标，可将其取消，每次取消获得1%的全属性加成（含生命上限）最大不超过25次，效果结束后若取消次数大于20次，额外获得10层绝对防御护盾与持续2回合的不死效果"},
	{39, 3}: {MagicWeaponID: 39, SkillLevel: 3, Name: "罗烟幔三阶", Desc: "自身登场的前3回合，若自身不是对方唯一攻击目标，可将其取消，每次取消获得1.5%的全属性加成（含生命上限）最大不超过25次，效果结束后若取消次数大于20次，额外获得10层绝对防御护盾与持续2回合的不死效果"},
	{39, 4}: {MagicWeaponID: 39, SkillLevel: 4, Name: "罗烟幔四阶", Desc: "自身登场的前3回合，若自身不是对方唯一攻击目标，可将其取消，每次取消获得2%的全属性加成（含生命上限）最大不超过25次，效果结束后若取消次数大于20次，额外获得10层绝对防御护盾与持续2回合的不死效果"},
	{39, 5}: {MagicWeaponID: 39, SkillLevel: 5, Name: "罗烟幔五阶", Desc: "自身登场的前3回合，若自身不是对方唯一攻击目标，可将其取消，每次取消获得2.5%的全属性加成（含生命上限）最大不超过25次，效果结束后若取消次数大于20次，额外获得10层绝对防御护盾与持续2回合的不死效果"},
	{40, 1}: {MagicWeaponID: 40, SkillLevel: 1, Name: "玄冰匣一阶", Desc: "携带者自身的晕眩，冰冻状态无法被清除，自身每回合首次释放战法后40%概率赋予自身晕眩效果一回合。同时自身的晕眩冰冻状态不会中断自身出手并转换为寒体效果；该状态下免疫绝技封印，释放战法无气势需求，命中目标后清除自身全部剩余气势，降低命中目标等值气势且无法免疫，每清除50点气势，可随机获得1层抵御（上限5层）/2%全属性（不含生命上限）/3%生命上限。每次释放战法最多触发10次，若触发10次可提升对方全体30气势需求"},
	{40, 2}: {MagicWeaponID: 40, SkillLevel: 2, Name: "玄冰匣二阶", Desc: "携带者自身的晕眩，冰冻状态无法被清除，自身每回合首次释放战法后45%概率赋予自身晕眩效果一回合。同时自身的晕眩冰冻状态不会中断自身出手并转换为寒体效果；该状态下免疫绝技封印，释放战法无气势需求，命中目标后清除自身全部剩余气势，降低命中目标等值气势且无法免疫，每清除45点气势，可随机获得1层抵御（上限5层）/2%全属性（不含生命上限）/3%生命上限。每次释放战法最多触发10次，若触发10次可提升对方全体30气势需求"},
	{40, 3}: {MagicWeaponID: 40, SkillLevel: 3, Name: "玄冰匣三阶", Desc: "携带者自身的晕眩，冰冻状态无法被清除，自身每回合首次释放战法后50%概率赋予自身晕眩效果一回合。同时自身的晕眩冰冻状态不会中断自身出手并转换为寒体效果；该状态下免疫绝技封印，释放战法无气势需求，命中目标后清除自身全部剩余气势，降低命中目标等值气势且无法免疫，每清除40点气势，可随机获得1层抵御（上限5层）/2%全属性（不含生命上限）/3%生命上限。每次释放战法最多触发10次，若触发10次可提升对方全体30气势需求"},
	{40, 4}: {MagicWeaponID: 40, SkillLevel: 4, Name: "玄冰匣四阶", Desc: "携带者自身的晕眩，冰冻状态无法被清除，自身每回合首次释放战法后55%概率赋予自身晕眩效果一回合。同时自身的晕眩冰冻状态不会中断自身出手并转换为寒体效果；该状态下免疫绝技封印，释放战法无气势需求，命中目标后清除自身全部剩余气势，降低命中目标等值气势且无法免疫，每清除35点气势，可随机获得1层抵御（上限5层）/2%全属性（不含生命上限）/3%生命上限。每次释放战法最多触发10次，若触发10次可提升对方全体30气势需求"},
	{40, 5}: {MagicWeaponID: 40, SkillLevel: 5, Name: "玄冰匣五阶", Desc: "携带者自身的晕眩，冰冻状态无法被清除，自身每回合首次释放战法后60%概率赋予自身晕眩效果一回合。同时自身的晕眩冰冻状态不会中断自身出手并转换为寒体效果；该状态下免疫绝技封印，释放战法无气势需求，命中目标后清除自身全部剩余气势，降低命中目标等值气势且无法免疫，每清除30点气势，可随机获得1层抵御（上限5层）/2%全属性（不含生命上限）/3%生命上限。每次释放战法最多触发10次，若触发10次可提升对方全体30气势需求"},
	{41, 1}: {MagicWeaponID: 41, SkillLevel: 1, Name: "朱雀令一阶", Desc: "携带者被攻击时，有10%概率赋予攻击者炙炎状态，每个攻击者每回合最多1次，可与乾天火灵珠叠加强化，携带者在场时，炙炎状态下出手将额外损失1%攻击类属性，且根据叠加层数*4%的概率中断出手，同时场上敌方因炙炎减少的属性的30%将增加至携带者"},
	{41, 2}: {MagicWeaponID: 41, SkillLevel: 2, Name: "朱雀令二阶", Desc: "携带者被攻击时，有15%概率赋予攻击者炙炎状态，每个攻击者每回合最多1次，可与乾天火灵珠叠加强化，携带者在场时，炙炎状态下出手将额外损失2%攻击类属性，且根据叠加层数*4%的概率中断出手，同时场上敌方因炙炎减少的属性的30%将增加至携带者"},
	{41, 3}: {MagicWeaponID: 41, SkillLevel: 3, Name: "朱雀令三阶", Desc: "携带者被攻击时，有20%概率赋予攻击者炙炎状态，每个攻击者每回合最多1次，可与乾天火灵珠叠加强化，携带者在场时，炙炎状态下出手将额外损失3%攻击类属性，且根据叠加层数*4%的概率中断出手，同时场上敌方因炙炎减少的属性的30%将增加至携带者"},
	{41, 4}: {MagicWeaponID: 41, SkillLevel: 4, Name: "朱雀令四阶", Desc: "携带者被攻击时，有25%概率赋予攻击者炙炎状态，每个攻击者每回合最多1次，可与乾天火灵珠叠加强化，携带者在场时，炙炎状态下出手将额外损失4%攻击类属性，且根据叠加层数*4%的概率中断出手，同时场上敌方因炙炎减少的属性的30%将增加至携带者"},
	{41, 5}: {MagicWeaponID: 41, SkillLevel: 5, Name: "朱雀令五阶", Desc: "携带者被攻击时，有30%概率赋予攻击者炙炎状态，每个攻击者每回合最多1次，可与乾天火灵珠叠加强化，携带者在场时，炙炎状态下出手将额外损失5%攻击类属性，且根据叠加层数*4%的概率中断出手，同时场上敌方因炙炎减少的属性的30%将增加至携带者"},
	{42, 1}: {MagicWeaponID: 42, SkillLevel: 1, Name: "定风珠一阶", Desc: "携带者自身免疫化形，每回合首次出手前清除自身以及自身之前顺位的非幻象角色晕眩、混乱、化形、催眠状态，并为自身以及自身之后顺位的非幻象角色提升相当于自身出手顺序*0.5%全属性（不含血量）若成功清除任意状态时属性加成翻倍"},
	{42, 2}: {MagicWeaponID: 42, SkillLevel: 2, Name: "定风珠二阶", Desc: "携带者自身免疫化形，每回合首次出手前清除自身以及自身之前顺位的非幻象角色晕眩、混乱、化形、催眠状态，并为自身以及自身之后顺位的非幻象角色提升相当于自身出手顺序*1%全属性（不含血量）若成功清除任意状态时属性加成翻倍"},
	{42, 3}: {MagicWeaponID: 42, SkillLevel: 3, Name: "定风珠三阶", Desc: "携带者自身免疫化形，每回合首次出手前清除自身以及自身之前顺位的非幻象角色晕眩、混乱、化形、催眠状态，并为自身以及自身之后顺位的非幻象角色提升相当于自身出手顺序*1.5%全属性（不含血量）若成功清除任意状态时属性加成翻倍"},
	{42, 4}: {MagicWeaponID: 42, SkillLevel: 4, Name: "定风珠四阶", Desc: "携带者自身免疫化形，每回合首次出手前清除自身以及自身之前顺位的非幻象角色晕眩、混乱、化形、催眠状态，并为自身以及自身之后顺位的非幻象角色提升相当于自身出手顺序*2%全属性（不含血量）若成功清除任意状态时属性加成翻倍"},
	{42, 5}: {MagicWeaponID: 42, SkillLevel: 5, Name: "定风珠五阶", Desc: "携带者自身免疫化形，每回合首次出手前清除自身以及自身之前顺位的非幻象角色晕眩、混乱、化形、催眠状态，并为自身以及自身之后顺位的非幻象角色提升相当于自身出手顺序*2.5%全属性（不含血量）若成功清除任意状态时属性加成翻倍"},
}

var MagicWeaponDeputyEffectCatalog = map[int32]MagicWeaponDeputyEffect{
	1: {MagicWeaponType: 2, StoneLevel: 1, SkillLevel: 0, AttrEffectPct: 20},
	2: {MagicWeaponType: 2, StoneLevel: 2, SkillLevel: 1, AttrEffectPct: 20},
	3: {MagicWeaponType: 2, StoneLevel: 3, SkillLevel: 1, AttrEffectPct: 40},
	4: {MagicWeaponType: 2, StoneLevel: 4, SkillLevel: 2, AttrEffectPct: 40},
	5: {MagicWeaponType: 2, StoneLevel: 5, SkillLevel: 2, AttrEffectPct: 60},
	6: {MagicWeaponType: 2, StoneLevel: 6, SkillLevel: 3, AttrEffectPct: 60},
	7: {MagicWeaponType: 2, StoneLevel: 7, SkillLevel: 3, AttrEffectPct: 80},
	8: {MagicWeaponType: 2, StoneLevel: 8, SkillLevel: 4, AttrEffectPct: 80},
	9: {MagicWeaponType: 2, StoneLevel: 9, SkillLevel: 4, AttrEffectPct: 100},
	10: {MagicWeaponType: 2, StoneLevel: 10, SkillLevel: 5, AttrEffectPct: 100},
	11: {MagicWeaponType: 4, StoneLevel: 11, SkillLevel: 1, AttrEffectPct: 0},
	12: {MagicWeaponType: 3, StoneLevel: 12, SkillLevel: 1, AttrEffectPct: 20},
	13: {MagicWeaponType: 3, StoneLevel: 13, SkillLevel: 1, AttrEffectPct: 40},
	14: {MagicWeaponType: 3, StoneLevel: 14, SkillLevel: 2, AttrEffectPct: 40},
	15: {MagicWeaponType: 3, StoneLevel: 15, SkillLevel: 2, AttrEffectPct: 60},
	16: {MagicWeaponType: 3, StoneLevel: 16, SkillLevel: 3, AttrEffectPct: 60},
	17: {MagicWeaponType: 3, StoneLevel: 17, SkillLevel: 3, AttrEffectPct: 80},
	18: {MagicWeaponType: 3, StoneLevel: 18, SkillLevel: 4, AttrEffectPct: 80},
	19: {MagicWeaponType: 3, StoneLevel: 19, SkillLevel: 4, AttrEffectPct: 100},
	20: {MagicWeaponType: 3, StoneLevel: 20, SkillLevel: 5, AttrEffectPct: 100},
}

var MagicWeaponResonanceAttrs = map[int32][]MagicWeaponResonanceAttr{
	1: {{AttrType: 24, Value: 0, Rate: 1}, {AttrType: 67, Value: 0, Rate: 1}, {AttrType: 69, Value: 0, Rate: 1}, {AttrType: 94, Value: 0, Rate: 10000}},
	2: {{AttrType: 24, Value: 150, Rate: 1}, {AttrType: 67, Value: 600, Rate: 1}, {AttrType: 69, Value: 600, Rate: 1}, {AttrType: 94, Value: 2, Rate: 10000}},
	3: {{AttrType: 24, Value: 300, Rate: 1}, {AttrType: 67, Value: 1200, Rate: 1}, {AttrType: 69, Value: 1200, Rate: 1}, {AttrType: 94, Value: 4, Rate: 10000}},
	4: {{AttrType: 24, Value: 450, Rate: 1}, {AttrType: 67, Value: 1800, Rate: 1}, {AttrType: 69, Value: 1800, Rate: 1}, {AttrType: 94, Value: 7, Rate: 10000}},
	5: {{AttrType: 24, Value: 600, Rate: 1}, {AttrType: 67, Value: 2400, Rate: 1}, {AttrType: 69, Value: 2400, Rate: 1}, {AttrType: 94, Value: 9, Rate: 10000}},
	6: {{AttrType: 24, Value: 750, Rate: 1}, {AttrType: 67, Value: 3000, Rate: 1}, {AttrType: 69, Value: 3000, Rate: 1}, {AttrType: 94, Value: 11, Rate: 10000}},
	7: {{AttrType: 24, Value: 900, Rate: 1}, {AttrType: 67, Value: 3600, Rate: 1}, {AttrType: 69, Value: 3600, Rate: 1}, {AttrType: 94, Value: 13, Rate: 10000}},
	8: {{AttrType: 24, Value: 1050, Rate: 1}, {AttrType: 67, Value: 4200, Rate: 1}, {AttrType: 69, Value: 4200, Rate: 1}, {AttrType: 94, Value: 15, Rate: 10000}},
	9: {{AttrType: 24, Value: 1200, Rate: 1}, {AttrType: 67, Value: 4800, Rate: 1}, {AttrType: 69, Value: 4800, Rate: 1}, {AttrType: 94, Value: 18, Rate: 10000}},
	10: {{AttrType: 24, Value: 1350, Rate: 1}, {AttrType: 67, Value: 5400, Rate: 1}, {AttrType: 69, Value: 5400, Rate: 1}, {AttrType: 94, Value: 20, Rate: 10000}},
	11: {{AttrType: 24, Value: 1500, Rate: 1}, {AttrType: 67, Value: 6000, Rate: 1}, {AttrType: 69, Value: 6000, Rate: 1}, {AttrType: 94, Value: 22, Rate: 10000}},
	12: {{AttrType: 24, Value: 1650, Rate: 1}, {AttrType: 67, Value: 6600, Rate: 1}, {AttrType: 69, Value: 6600, Rate: 1}, {AttrType: 94, Value: 24, Rate: 10000}},
	13: {{AttrType: 24, Value: 1800, Rate: 1}, {AttrType: 67, Value: 7200, Rate: 1}, {AttrType: 69, Value: 7200, Rate: 1}, {AttrType: 94, Value: 26, Rate: 10000}},
	14: {{AttrType: 24, Value: 1950, Rate: 1}, {AttrType: 67, Value: 7800, Rate: 1}, {AttrType: 69, Value: 7800, Rate: 1}, {AttrType: 94, Value: 29, Rate: 10000}},
	15: {{AttrType: 24, Value: 2100, Rate: 1}, {AttrType: 67, Value: 8400, Rate: 1}, {AttrType: 69, Value: 8400, Rate: 1}, {AttrType: 94, Value: 31, Rate: 10000}},
	16: {{AttrType: 24, Value: 2250, Rate: 1}, {AttrType: 67, Value: 9000, Rate: 1}, {AttrType: 69, Value: 9000, Rate: 1}, {AttrType: 94, Value: 33, Rate: 10000}},
	17: {{AttrType: 24, Value: 2400, Rate: 1}, {AttrType: 67, Value: 9600, Rate: 1}, {AttrType: 69, Value: 9600, Rate: 1}, {AttrType: 94, Value: 35, Rate: 10000}},
	18: {{AttrType: 24, Value: 2550, Rate: 1}, {AttrType: 67, Value: 10200, Rate: 1}, {AttrType: 69, Value: 10200, Rate: 1}, {AttrType: 94, Value: 37, Rate: 10000}},
	19: {{AttrType: 24, Value: 2700, Rate: 1}, {AttrType: 67, Value: 10800, Rate: 1}, {AttrType: 69, Value: 10800, Rate: 1}, {AttrType: 94, Value: 40, Rate: 10000}},
	20: {{AttrType: 24, Value: 2850, Rate: 1}, {AttrType: 67, Value: 11400, Rate: 1}, {AttrType: 69, Value: 11400, Rate: 1}, {AttrType: 94, Value: 42, Rate: 10000}},
	21: {{AttrType: 24, Value: 3000, Rate: 1}, {AttrType: 67, Value: 12000, Rate: 1}, {AttrType: 69, Value: 12000, Rate: 1}, {AttrType: 94, Value: 44, Rate: 10000}},
	22: {{AttrType: 24, Value: 3150, Rate: 1}, {AttrType: 67, Value: 12600, Rate: 1}, {AttrType: 69, Value: 12600, Rate: 1}, {AttrType: 94, Value: 46, Rate: 10000}},
	23: {{AttrType: 24, Value: 3300, Rate: 1}, {AttrType: 67, Value: 13200, Rate: 1}, {AttrType: 69, Value: 13200, Rate: 1}, {AttrType: 94, Value: 48, Rate: 10000}},
	24: {{AttrType: 24, Value: 3450, Rate: 1}, {AttrType: 67, Value: 13800, Rate: 1}, {AttrType: 69, Value: 13800, Rate: 1}, {AttrType: 94, Value: 51, Rate: 10000}},
	25: {{AttrType: 24, Value: 3600, Rate: 1}, {AttrType: 67, Value: 14400, Rate: 1}, {AttrType: 69, Value: 14400, Rate: 1}, {AttrType: 94, Value: 53, Rate: 10000}},
	26: {{AttrType: 24, Value: 3750, Rate: 1}, {AttrType: 67, Value: 15000, Rate: 1}, {AttrType: 69, Value: 15000, Rate: 1}, {AttrType: 94, Value: 55, Rate: 10000}},
	27: {{AttrType: 24, Value: 3900, Rate: 1}, {AttrType: 67, Value: 15600, Rate: 1}, {AttrType: 69, Value: 15600, Rate: 1}, {AttrType: 94, Value: 57, Rate: 10000}},
	28: {{AttrType: 24, Value: 4050, Rate: 1}, {AttrType: 67, Value: 16200, Rate: 1}, {AttrType: 69, Value: 16200, Rate: 1}, {AttrType: 94, Value: 59, Rate: 10000}},
	29: {{AttrType: 24, Value: 4200, Rate: 1}, {AttrType: 67, Value: 16800, Rate: 1}, {AttrType: 69, Value: 16800, Rate: 1}, {AttrType: 94, Value: 62, Rate: 10000}},
	30: {{AttrType: 24, Value: 4350, Rate: 1}, {AttrType: 67, Value: 17400, Rate: 1}, {AttrType: 69, Value: 17400, Rate: 1}, {AttrType: 94, Value: 64, Rate: 10000}},
	31: {{AttrType: 24, Value: 4500, Rate: 1}, {AttrType: 67, Value: 18000, Rate: 1}, {AttrType: 69, Value: 18000, Rate: 1}, {AttrType: 94, Value: 66, Rate: 10000}},
	32: {{AttrType: 24, Value: 4700, Rate: 1}, {AttrType: 67, Value: 18900, Rate: 1}, {AttrType: 69, Value: 18900, Rate: 1}, {AttrType: 94, Value: 69, Rate: 10000}},
	33: {{AttrType: 24, Value: 4900, Rate: 1}, {AttrType: 67, Value: 19800, Rate: 1}, {AttrType: 69, Value: 19800, Rate: 1}, {AttrType: 94, Value: 72, Rate: 10000}},
	34: {{AttrType: 24, Value: 5100, Rate: 1}, {AttrType: 67, Value: 20700, Rate: 1}, {AttrType: 69, Value: 20700, Rate: 1}, {AttrType: 94, Value: 75, Rate: 10000}},
	35: {{AttrType: 24, Value: 5300, Rate: 1}, {AttrType: 67, Value: 21600, Rate: 1}, {AttrType: 69, Value: 21600, Rate: 1}, {AttrType: 94, Value: 78, Rate: 10000}},
	36: {{AttrType: 24, Value: 5500, Rate: 1}, {AttrType: 67, Value: 22500, Rate: 1}, {AttrType: 69, Value: 22500, Rate: 1}, {AttrType: 94, Value: 81, Rate: 10000}},
	37: {{AttrType: 24, Value: 5700, Rate: 1}, {AttrType: 67, Value: 23400, Rate: 1}, {AttrType: 69, Value: 23400, Rate: 1}, {AttrType: 94, Value: 84, Rate: 10000}},
	38: {{AttrType: 24, Value: 5900, Rate: 1}, {AttrType: 67, Value: 24300, Rate: 1}, {AttrType: 69, Value: 24300, Rate: 1}, {AttrType: 94, Value: 87, Rate: 10000}},
	39: {{AttrType: 24, Value: 6100, Rate: 1}, {AttrType: 67, Value: 25200, Rate: 1}, {AttrType: 69, Value: 25200, Rate: 1}, {AttrType: 94, Value: 90, Rate: 10000}},
	40: {{AttrType: 24, Value: 6300, Rate: 1}, {AttrType: 67, Value: 26100, Rate: 1}, {AttrType: 69, Value: 26100, Rate: 1}, {AttrType: 94, Value: 93, Rate: 10000}},
	41: {{AttrType: 24, Value: 6500, Rate: 1}, {AttrType: 67, Value: 27000, Rate: 1}, {AttrType: 69, Value: 27000, Rate: 1}, {AttrType: 94, Value: 96, Rate: 10000}},
	42: {{AttrType: 24, Value: 6750, Rate: 1}, {AttrType: 67, Value: 28000, Rate: 1}, {AttrType: 69, Value: 28000, Rate: 1}, {AttrType: 94, Value: 100, Rate: 10000}},
	43: {{AttrType: 24, Value: 7000, Rate: 1}, {AttrType: 67, Value: 29000, Rate: 1}, {AttrType: 69, Value: 29000, Rate: 1}, {AttrType: 94, Value: 103, Rate: 10000}},
	44: {{AttrType: 24, Value: 7250, Rate: 1}, {AttrType: 67, Value: 30000, Rate: 1}, {AttrType: 69, Value: 30000, Rate: 1}, {AttrType: 94, Value: 107, Rate: 10000}},
	45: {{AttrType: 24, Value: 7500, Rate: 1}, {AttrType: 67, Value: 31000, Rate: 1}, {AttrType: 69, Value: 31000, Rate: 1}, {AttrType: 94, Value: 110, Rate: 10000}},
	46: {{AttrType: 24, Value: 7750, Rate: 1}, {AttrType: 67, Value: 32000, Rate: 1}, {AttrType: 69, Value: 32000, Rate: 1}, {AttrType: 94, Value: 114, Rate: 10000}},
	47: {{AttrType: 24, Value: 8000, Rate: 1}, {AttrType: 67, Value: 33000, Rate: 1}, {AttrType: 69, Value: 33000, Rate: 1}, {AttrType: 94, Value: 117, Rate: 10000}},
	48: {{AttrType: 24, Value: 8250, Rate: 1}, {AttrType: 67, Value: 34000, Rate: 1}, {AttrType: 69, Value: 34000, Rate: 1}, {AttrType: 94, Value: 121, Rate: 10000}},
	49: {{AttrType: 24, Value: 8500, Rate: 1}, {AttrType: 67, Value: 35000, Rate: 1}, {AttrType: 69, Value: 35000, Rate: 1}, {AttrType: 94, Value: 124, Rate: 10000}},
	50: {{AttrType: 24, Value: 8750, Rate: 1}, {AttrType: 67, Value: 36000, Rate: 1}, {AttrType: 69, Value: 36000, Rate: 1}, {AttrType: 94, Value: 128, Rate: 10000}},
	51: {{AttrType: 24, Value: 9000, Rate: 1}, {AttrType: 67, Value: 37000, Rate: 1}, {AttrType: 69, Value: 37000, Rate: 1}, {AttrType: 94, Value: 131, Rate: 10000}},
	52: {{AttrType: 24, Value: 9250, Rate: 1}, {AttrType: 67, Value: 38000, Rate: 1}, {AttrType: 69, Value: 38000, Rate: 1}, {AttrType: 94, Value: 135, Rate: 10000}},
	53: {{AttrType: 24, Value: 9500, Rate: 1}, {AttrType: 67, Value: 39000, Rate: 1}, {AttrType: 69, Value: 39000, Rate: 1}, {AttrType: 94, Value: 138, Rate: 10000}},
	54: {{AttrType: 24, Value: 9750, Rate: 1}, {AttrType: 67, Value: 40000, Rate: 1}, {AttrType: 69, Value: 40000, Rate: 1}, {AttrType: 94, Value: 142, Rate: 10000}},
	55: {{AttrType: 24, Value: 10000, Rate: 1}, {AttrType: 67, Value: 41000, Rate: 1}, {AttrType: 69, Value: 41000, Rate: 1}, {AttrType: 94, Value: 145, Rate: 10000}},
	56: {{AttrType: 24, Value: 10250, Rate: 1}, {AttrType: 67, Value: 42000, Rate: 1}, {AttrType: 69, Value: 42000, Rate: 1}, {AttrType: 94, Value: 149, Rate: 10000}},
	57: {{AttrType: 24, Value: 10500, Rate: 1}, {AttrType: 67, Value: 43000, Rate: 1}, {AttrType: 69, Value: 43000, Rate: 1}, {AttrType: 94, Value: 152, Rate: 10000}},
	58: {{AttrType: 24, Value: 10750, Rate: 1}, {AttrType: 67, Value: 44000, Rate: 1}, {AttrType: 69, Value: 44000, Rate: 1}, {AttrType: 94, Value: 156, Rate: 10000}},
	59: {{AttrType: 24, Value: 11000, Rate: 1}, {AttrType: 67, Value: 45000, Rate: 1}, {AttrType: 69, Value: 45000, Rate: 1}, {AttrType: 94, Value: 159, Rate: 10000}},
	60: {{AttrType: 24, Value: 11250, Rate: 1}, {AttrType: 67, Value: 46000, Rate: 1}, {AttrType: 69, Value: 46000, Rate: 1}, {AttrType: 94, Value: 163, Rate: 10000}},
	61: {{AttrType: 24, Value: 11500, Rate: 1}, {AttrType: 67, Value: 47000, Rate: 1}, {AttrType: 69, Value: 47000, Rate: 1}, {AttrType: 94, Value: 166, Rate: 10000}},
	62: {{AttrType: 24, Value: 11820, Rate: 1}, {AttrType: 67, Value: 48300, Rate: 1}, {AttrType: 69, Value: 48300, Rate: 1}, {AttrType: 94, Value: 170, Rate: 10000}},
	63: {{AttrType: 24, Value: 12140, Rate: 1}, {AttrType: 67, Value: 49600, Rate: 1}, {AttrType: 69, Value: 49600, Rate: 1}, {AttrType: 94, Value: 174, Rate: 10000}},
	64: {{AttrType: 24, Value: 12460, Rate: 1}, {AttrType: 67, Value: 50900, Rate: 1}, {AttrType: 69, Value: 50900, Rate: 1}, {AttrType: 94, Value: 178, Rate: 10000}},
	65: {{AttrType: 24, Value: 12780, Rate: 1}, {AttrType: 67, Value: 52200, Rate: 1}, {AttrType: 69, Value: 52200, Rate: 1}, {AttrType: 94, Value: 182, Rate: 10000}},
	66: {{AttrType: 24, Value: 13100, Rate: 1}, {AttrType: 67, Value: 53500, Rate: 1}, {AttrType: 69, Value: 53500, Rate: 1}, {AttrType: 94, Value: 186, Rate: 10000}},
	67: {{AttrType: 24, Value: 13420, Rate: 1}, {AttrType: 67, Value: 54800, Rate: 1}, {AttrType: 69, Value: 54800, Rate: 1}, {AttrType: 94, Value: 190, Rate: 10000}},
	68: {{AttrType: 24, Value: 13740, Rate: 1}, {AttrType: 67, Value: 56100, Rate: 1}, {AttrType: 69, Value: 56100, Rate: 1}, {AttrType: 94, Value: 194, Rate: 10000}},
	69: {{AttrType: 24, Value: 14060, Rate: 1}, {AttrType: 67, Value: 57400, Rate: 1}, {AttrType: 69, Value: 57400, Rate: 1}, {AttrType: 94, Value: 198, Rate: 10000}},
	70: {{AttrType: 24, Value: 14380, Rate: 1}, {AttrType: 67, Value: 58700, Rate: 1}, {AttrType: 69, Value: 58700, Rate: 1}, {AttrType: 94, Value: 202, Rate: 10000}},
	71: {{AttrType: 24, Value: 14700, Rate: 1}, {AttrType: 67, Value: 60000, Rate: 1}, {AttrType: 69, Value: 60000, Rate: 1}, {AttrType: 94, Value: 206, Rate: 10000}},
	72: {{AttrType: 24, Value: 15100, Rate: 1}, {AttrType: 67, Value: 61200, Rate: 1}, {AttrType: 69, Value: 61200, Rate: 1}, {AttrType: 94, Value: 211, Rate: 10000}},
	73: {{AttrType: 24, Value: 15500, Rate: 1}, {AttrType: 67, Value: 62400, Rate: 1}, {AttrType: 69, Value: 62400, Rate: 1}, {AttrType: 94, Value: 216, Rate: 10000}},
	74: {{AttrType: 24, Value: 15900, Rate: 1}, {AttrType: 67, Value: 63600, Rate: 1}, {AttrType: 69, Value: 63600, Rate: 1}, {AttrType: 94, Value: 221, Rate: 10000}},
	75: {{AttrType: 24, Value: 16300, Rate: 1}, {AttrType: 67, Value: 64800, Rate: 1}, {AttrType: 69, Value: 64800, Rate: 1}, {AttrType: 94, Value: 226, Rate: 10000}},
	76: {{AttrType: 24, Value: 16700, Rate: 1}, {AttrType: 67, Value: 66000, Rate: 1}, {AttrType: 69, Value: 66000, Rate: 1}, {AttrType: 94, Value: 231, Rate: 10000}},
	77: {{AttrType: 24, Value: 17100, Rate: 1}, {AttrType: 67, Value: 67200, Rate: 1}, {AttrType: 69, Value: 67200, Rate: 1}, {AttrType: 94, Value: 236, Rate: 10000}},
	78: {{AttrType: 24, Value: 17500, Rate: 1}, {AttrType: 67, Value: 68400, Rate: 1}, {AttrType: 69, Value: 68400, Rate: 1}, {AttrType: 94, Value: 241, Rate: 10000}},
	79: {{AttrType: 24, Value: 17900, Rate: 1}, {AttrType: 67, Value: 69600, Rate: 1}, {AttrType: 69, Value: 69600, Rate: 1}, {AttrType: 94, Value: 246, Rate: 10000}},
	80: {{AttrType: 24, Value: 18300, Rate: 1}, {AttrType: 67, Value: 70800, Rate: 1}, {AttrType: 69, Value: 70800, Rate: 1}, {AttrType: 94, Value: 251, Rate: 10000}},
	81: {{AttrType: 24, Value: 18700, Rate: 1}, {AttrType: 67, Value: 72000, Rate: 1}, {AttrType: 69, Value: 72000, Rate: 1}, {AttrType: 94, Value: 256, Rate: 10000}},
	82: {{AttrType: 24, Value: 19050, Rate: 1}, {AttrType: 67, Value: 73400, Rate: 1}, {AttrType: 69, Value: 73400, Rate: 1}, {AttrType: 94, Value: 261, Rate: 10000}},
	83: {{AttrType: 24, Value: 19400, Rate: 1}, {AttrType: 67, Value: 74800, Rate: 1}, {AttrType: 69, Value: 74800, Rate: 1}, {AttrType: 94, Value: 266, Rate: 10000}},
	84: {{AttrType: 24, Value: 19750, Rate: 1}, {AttrType: 67, Value: 76200, Rate: 1}, {AttrType: 69, Value: 76200, Rate: 1}, {AttrType: 94, Value: 271, Rate: 10000}},
	85: {{AttrType: 24, Value: 20100, Rate: 1}, {AttrType: 67, Value: 77600, Rate: 1}, {AttrType: 69, Value: 77600, Rate: 1}, {AttrType: 94, Value: 276, Rate: 10000}},
	86: {{AttrType: 24, Value: 20450, Rate: 1}, {AttrType: 67, Value: 79000, Rate: 1}, {AttrType: 69, Value: 79000, Rate: 1}, {AttrType: 94, Value: 281, Rate: 10000}},
	87: {{AttrType: 24, Value: 20800, Rate: 1}, {AttrType: 67, Value: 80400, Rate: 1}, {AttrType: 69, Value: 80400, Rate: 1}, {AttrType: 94, Value: 286, Rate: 10000}},
	88: {{AttrType: 24, Value: 21150, Rate: 1}, {AttrType: 67, Value: 81800, Rate: 1}, {AttrType: 69, Value: 81800, Rate: 1}, {AttrType: 94, Value: 291, Rate: 10000}},
	89: {{AttrType: 24, Value: 21500, Rate: 1}, {AttrType: 67, Value: 83200, Rate: 1}, {AttrType: 69, Value: 83200, Rate: 1}, {AttrType: 94, Value: 296, Rate: 10000}},
	90: {{AttrType: 24, Value: 21850, Rate: 1}, {AttrType: 67, Value: 84600, Rate: 1}, {AttrType: 69, Value: 84600, Rate: 1}, {AttrType: 94, Value: 301, Rate: 10000}},
	91: {{AttrType: 24, Value: 22200, Rate: 1}, {AttrType: 67, Value: 86000, Rate: 1}, {AttrType: 69, Value: 86000, Rate: 1}, {AttrType: 94, Value: 306, Rate: 10000}},
	92: {{AttrType: 24, Value: 22600, Rate: 1}, {AttrType: 67, Value: 87600, Rate: 1}, {AttrType: 69, Value: 87600, Rate: 1}, {AttrType: 94, Value: 312, Rate: 10000}},
	93: {{AttrType: 24, Value: 23000, Rate: 1}, {AttrType: 67, Value: 89200, Rate: 1}, {AttrType: 69, Value: 89200, Rate: 1}, {AttrType: 94, Value: 318, Rate: 10000}},
	94: {{AttrType: 24, Value: 23400, Rate: 1}, {AttrType: 67, Value: 90800, Rate: 1}, {AttrType: 69, Value: 90800, Rate: 1}, {AttrType: 94, Value: 324, Rate: 10000}},
	95: {{AttrType: 24, Value: 23800, Rate: 1}, {AttrType: 67, Value: 92400, Rate: 1}, {AttrType: 69, Value: 92400, Rate: 1}, {AttrType: 94, Value: 330, Rate: 10000}},
	96: {{AttrType: 24, Value: 24200, Rate: 1}, {AttrType: 67, Value: 94000, Rate: 1}, {AttrType: 69, Value: 94000, Rate: 1}, {AttrType: 94, Value: 336, Rate: 10000}},
	97: {{AttrType: 24, Value: 24600, Rate: 1}, {AttrType: 67, Value: 95600, Rate: 1}, {AttrType: 69, Value: 95600, Rate: 1}, {AttrType: 94, Value: 342, Rate: 10000}},
	98: {{AttrType: 24, Value: 25000, Rate: 1}, {AttrType: 67, Value: 97200, Rate: 1}, {AttrType: 69, Value: 97200, Rate: 1}, {AttrType: 94, Value: 348, Rate: 10000}},
	99: {{AttrType: 24, Value: 25400, Rate: 1}, {AttrType: 67, Value: 98800, Rate: 1}, {AttrType: 69, Value: 98800, Rate: 1}, {AttrType: 94, Value: 354, Rate: 10000}},
	100: {{AttrType: 24, Value: 25800, Rate: 1}, {AttrType: 67, Value: 100400, Rate: 1}, {AttrType: 69, Value: 100400, Rate: 1}, {AttrType: 94, Value: 360, Rate: 10000}},
	101: {{AttrType: 24, Value: 26200, Rate: 1}, {AttrType: 67, Value: 102000, Rate: 1}, {AttrType: 69, Value: 102000, Rate: 1}, {AttrType: 94, Value: 366, Rate: 10000}},
	102: {{AttrType: 24, Value: 26650, Rate: 1}, {AttrType: 67, Value: 103800, Rate: 1}, {AttrType: 69, Value: 103800, Rate: 1}, {AttrType: 94, Value: 374, Rate: 10000}},
	103: {{AttrType: 24, Value: 27100, Rate: 1}, {AttrType: 67, Value: 105600, Rate: 1}, {AttrType: 69, Value: 105600, Rate: 1}, {AttrType: 94, Value: 382, Rate: 10000}},
	104: {{AttrType: 24, Value: 27550, Rate: 1}, {AttrType: 67, Value: 107400, Rate: 1}, {AttrType: 69, Value: 107400, Rate: 1}, {AttrType: 94, Value: 390, Rate: 10000}},
	105: {{AttrType: 24, Value: 28000, Rate: 1}, {AttrType: 67, Value: 109200, Rate: 1}, {AttrType: 69, Value: 109200, Rate: 1}, {AttrType: 94, Value: 398, Rate: 10000}},
	106: {{AttrType: 24, Value: 28450, Rate: 1}, {AttrType: 67, Value: 111000, Rate: 1}, {AttrType: 69, Value: 111000, Rate: 1}, {AttrType: 94, Value: 406, Rate: 10000}},
	107: {{AttrType: 24, Value: 28900, Rate: 1}, {AttrType: 67, Value: 112800, Rate: 1}, {AttrType: 69, Value: 112800, Rate: 1}, {AttrType: 94, Value: 414, Rate: 10000}},
	108: {{AttrType: 24, Value: 29350, Rate: 1}, {AttrType: 67, Value: 114600, Rate: 1}, {AttrType: 69, Value: 114600, Rate: 1}, {AttrType: 94, Value: 422, Rate: 10000}},
	109: {{AttrType: 24, Value: 29800, Rate: 1}, {AttrType: 67, Value: 116400, Rate: 1}, {AttrType: 69, Value: 116400, Rate: 1}, {AttrType: 94, Value: 430, Rate: 10000}},
	110: {{AttrType: 24, Value: 30250, Rate: 1}, {AttrType: 67, Value: 118200, Rate: 1}, {AttrType: 69, Value: 118200, Rate: 1}, {AttrType: 94, Value: 438, Rate: 10000}},
	111: {{AttrType: 24, Value: 30700, Rate: 1}, {AttrType: 67, Value: 120000, Rate: 1}, {AttrType: 69, Value: 120000, Rate: 1}, {AttrType: 94, Value: 446, Rate: 10000}},
	112: {{AttrType: 24, Value: 31100, Rate: 1}, {AttrType: 67, Value: 121850, Rate: 1}, {AttrType: 69, Value: 121850, Rate: 1}, {AttrType: 94, Value: 452, Rate: 10000}},
	113: {{AttrType: 24, Value: 31500, Rate: 1}, {AttrType: 67, Value: 123700, Rate: 1}, {AttrType: 69, Value: 123700, Rate: 1}, {AttrType: 94, Value: 458, Rate: 10000}},
	114: {{AttrType: 24, Value: 31900, Rate: 1}, {AttrType: 67, Value: 125550, Rate: 1}, {AttrType: 69, Value: 125550, Rate: 1}, {AttrType: 94, Value: 464, Rate: 10000}},
	115: {{AttrType: 24, Value: 32300, Rate: 1}, {AttrType: 67, Value: 127400, Rate: 1}, {AttrType: 69, Value: 127400, Rate: 1}, {AttrType: 94, Value: 470, Rate: 10000}},
	116: {{AttrType: 24, Value: 32700, Rate: 1}, {AttrType: 67, Value: 129250, Rate: 1}, {AttrType: 69, Value: 129250, Rate: 1}, {AttrType: 94, Value: 476, Rate: 10000}},
	117: {{AttrType: 24, Value: 33100, Rate: 1}, {AttrType: 67, Value: 131100, Rate: 1}, {AttrType: 69, Value: 131100, Rate: 1}, {AttrType: 94, Value: 482, Rate: 10000}},
	118: {{AttrType: 24, Value: 33500, Rate: 1}, {AttrType: 67, Value: 132950, Rate: 1}, {AttrType: 69, Value: 132950, Rate: 1}, {AttrType: 94, Value: 488, Rate: 10000}},
	119: {{AttrType: 24, Value: 33900, Rate: 1}, {AttrType: 67, Value: 134800, Rate: 1}, {AttrType: 69, Value: 134800, Rate: 1}, {AttrType: 94, Value: 494, Rate: 10000}},
	120: {{AttrType: 24, Value: 34300, Rate: 1}, {AttrType: 67, Value: 136650, Rate: 1}, {AttrType: 69, Value: 136650, Rate: 1}, {AttrType: 94, Value: 500, Rate: 10000}},
	121: {{AttrType: 24, Value: 34700, Rate: 1}, {AttrType: 67, Value: 138500, Rate: 1}, {AttrType: 69, Value: 138500, Rate: 1}, {AttrType: 94, Value: 506, Rate: 10000}},
	122: {{AttrType: 24, Value: 35240, Rate: 1}, {AttrType: 67, Value: 140600, Rate: 1}, {AttrType: 69, Value: 140600, Rate: 1}, {AttrType: 94, Value: 514, Rate: 10000}},
	123: {{AttrType: 24, Value: 35780, Rate: 1}, {AttrType: 67, Value: 142700, Rate: 1}, {AttrType: 69, Value: 142700, Rate: 1}, {AttrType: 94, Value: 522, Rate: 10000}},
	124: {{AttrType: 24, Value: 36320, Rate: 1}, {AttrType: 67, Value: 144800, Rate: 1}, {AttrType: 69, Value: 144800, Rate: 1}, {AttrType: 94, Value: 530, Rate: 10000}},
	125: {{AttrType: 24, Value: 36860, Rate: 1}, {AttrType: 67, Value: 146900, Rate: 1}, {AttrType: 69, Value: 146900, Rate: 1}, {AttrType: 94, Value: 538, Rate: 10000}},
	126: {{AttrType: 24, Value: 37400, Rate: 1}, {AttrType: 67, Value: 149000, Rate: 1}, {AttrType: 69, Value: 149000, Rate: 1}, {AttrType: 94, Value: 546, Rate: 10000}},
	127: {{AttrType: 24, Value: 37940, Rate: 1}, {AttrType: 67, Value: 151100, Rate: 1}, {AttrType: 69, Value: 151100, Rate: 1}, {AttrType: 94, Value: 554, Rate: 10000}},
	128: {{AttrType: 24, Value: 38480, Rate: 1}, {AttrType: 67, Value: 153200, Rate: 1}, {AttrType: 69, Value: 153200, Rate: 1}, {AttrType: 94, Value: 562, Rate: 10000}},
	129: {{AttrType: 24, Value: 39020, Rate: 1}, {AttrType: 67, Value: 155300, Rate: 1}, {AttrType: 69, Value: 155300, Rate: 1}, {AttrType: 94, Value: 570, Rate: 10000}},
	130: {{AttrType: 24, Value: 39560, Rate: 1}, {AttrType: 67, Value: 157400, Rate: 1}, {AttrType: 69, Value: 157400, Rate: 1}, {AttrType: 94, Value: 578, Rate: 10000}},
	131: {{AttrType: 24, Value: 40100, Rate: 1}, {AttrType: 67, Value: 159500, Rate: 1}, {AttrType: 69, Value: 159500, Rate: 1}, {AttrType: 94, Value: 586, Rate: 10000}},
	132: {{AttrType: 24, Value: 40600, Rate: 1}, {AttrType: 67, Value: 161500, Rate: 1}, {AttrType: 69, Value: 161500, Rate: 1}, {AttrType: 94, Value: 594, Rate: 10000}},
	133: {{AttrType: 24, Value: 41100, Rate: 1}, {AttrType: 67, Value: 163500, Rate: 1}, {AttrType: 69, Value: 163500, Rate: 1}, {AttrType: 94, Value: 602, Rate: 10000}},
	134: {{AttrType: 24, Value: 41600, Rate: 1}, {AttrType: 67, Value: 165500, Rate: 1}, {AttrType: 69, Value: 165500, Rate: 1}, {AttrType: 94, Value: 610, Rate: 10000}},
	135: {{AttrType: 24, Value: 42100, Rate: 1}, {AttrType: 67, Value: 167500, Rate: 1}, {AttrType: 69, Value: 167500, Rate: 1}, {AttrType: 94, Value: 618, Rate: 10000}},
	136: {{AttrType: 24, Value: 42600, Rate: 1}, {AttrType: 67, Value: 169500, Rate: 1}, {AttrType: 69, Value: 169500, Rate: 1}, {AttrType: 94, Value: 626, Rate: 10000}},
	137: {{AttrType: 24, Value: 43100, Rate: 1}, {AttrType: 67, Value: 171500, Rate: 1}, {AttrType: 69, Value: 171500, Rate: 1}, {AttrType: 94, Value: 634, Rate: 10000}},
	138: {{AttrType: 24, Value: 43600, Rate: 1}, {AttrType: 67, Value: 173500, Rate: 1}, {AttrType: 69, Value: 173500, Rate: 1}, {AttrType: 94, Value: 642, Rate: 10000}},
	139: {{AttrType: 24, Value: 44100, Rate: 1}, {AttrType: 67, Value: 175500, Rate: 1}, {AttrType: 69, Value: 175500, Rate: 1}, {AttrType: 94, Value: 650, Rate: 10000}},
	140: {{AttrType: 24, Value: 44600, Rate: 1}, {AttrType: 67, Value: 177500, Rate: 1}, {AttrType: 69, Value: 177500, Rate: 1}, {AttrType: 94, Value: 658, Rate: 10000}},
	141: {{AttrType: 24, Value: 45100, Rate: 1}, {AttrType: 67, Value: 179500, Rate: 1}, {AttrType: 69, Value: 179500, Rate: 1}, {AttrType: 94, Value: 666, Rate: 10000}},
	142: {{AttrType: 24, Value: 45700, Rate: 1}, {AttrType: 67, Value: 181900, Rate: 1}, {AttrType: 69, Value: 181900, Rate: 1}, {AttrType: 94, Value: 675, Rate: 10000}},
	143: {{AttrType: 24, Value: 46300, Rate: 1}, {AttrType: 67, Value: 184300, Rate: 1}, {AttrType: 69, Value: 184300, Rate: 1}, {AttrType: 94, Value: 684, Rate: 10000}},
	144: {{AttrType: 24, Value: 46900, Rate: 1}, {AttrType: 67, Value: 186700, Rate: 1}, {AttrType: 69, Value: 186700, Rate: 1}, {AttrType: 94, Value: 693, Rate: 10000}},
	145: {{AttrType: 24, Value: 47500, Rate: 1}, {AttrType: 67, Value: 189100, Rate: 1}, {AttrType: 69, Value: 189100, Rate: 1}, {AttrType: 94, Value: 702, Rate: 10000}},
	146: {{AttrType: 24, Value: 48100, Rate: 1}, {AttrType: 67, Value: 191500, Rate: 1}, {AttrType: 69, Value: 191500, Rate: 1}, {AttrType: 94, Value: 711, Rate: 10000}},
	147: {{AttrType: 24, Value: 48700, Rate: 1}, {AttrType: 67, Value: 193900, Rate: 1}, {AttrType: 69, Value: 193900, Rate: 1}, {AttrType: 94, Value: 720, Rate: 10000}},
	148: {{AttrType: 24, Value: 49300, Rate: 1}, {AttrType: 67, Value: 196300, Rate: 1}, {AttrType: 69, Value: 196300, Rate: 1}, {AttrType: 94, Value: 729, Rate: 10000}},
	149: {{AttrType: 24, Value: 49900, Rate: 1}, {AttrType: 67, Value: 198700, Rate: 1}, {AttrType: 69, Value: 198700, Rate: 1}, {AttrType: 94, Value: 738, Rate: 10000}},
	150: {{AttrType: 24, Value: 50500, Rate: 1}, {AttrType: 67, Value: 201100, Rate: 1}, {AttrType: 69, Value: 201100, Rate: 1}, {AttrType: 94, Value: 747, Rate: 10000}},
	151: {{AttrType: 24, Value: 51100, Rate: 1}, {AttrType: 67, Value: 203500, Rate: 1}, {AttrType: 69, Value: 203500, Rate: 1}, {AttrType: 94, Value: 756, Rate: 10000}},
	152: {{AttrType: 24, Value: 51750, Rate: 1}, {AttrType: 67, Value: 206100, Rate: 1}, {AttrType: 69, Value: 206100, Rate: 1}, {AttrType: 94, Value: 766, Rate: 10000}},
	153: {{AttrType: 24, Value: 52400, Rate: 1}, {AttrType: 67, Value: 208700, Rate: 1}, {AttrType: 69, Value: 208700, Rate: 1}, {AttrType: 94, Value: 776, Rate: 10000}},
	154: {{AttrType: 24, Value: 53050, Rate: 1}, {AttrType: 67, Value: 211300, Rate: 1}, {AttrType: 69, Value: 211300, Rate: 1}, {AttrType: 94, Value: 786, Rate: 10000}},
	155: {{AttrType: 24, Value: 53700, Rate: 1}, {AttrType: 67, Value: 213900, Rate: 1}, {AttrType: 69, Value: 213900, Rate: 1}, {AttrType: 94, Value: 796, Rate: 10000}},
	156: {{AttrType: 24, Value: 54350, Rate: 1}, {AttrType: 67, Value: 216500, Rate: 1}, {AttrType: 69, Value: 216500, Rate: 1}, {AttrType: 94, Value: 806, Rate: 10000}},
	157: {{AttrType: 24, Value: 55000, Rate: 1}, {AttrType: 67, Value: 219100, Rate: 1}, {AttrType: 69, Value: 219100, Rate: 1}, {AttrType: 94, Value: 816, Rate: 10000}},
	158: {{AttrType: 24, Value: 55650, Rate: 1}, {AttrType: 67, Value: 221700, Rate: 1}, {AttrType: 69, Value: 221700, Rate: 1}, {AttrType: 94, Value: 826, Rate: 10000}},
	159: {{AttrType: 24, Value: 56300, Rate: 1}, {AttrType: 67, Value: 224300, Rate: 1}, {AttrType: 69, Value: 224300, Rate: 1}, {AttrType: 94, Value: 836, Rate: 10000}},
	160: {{AttrType: 24, Value: 56950, Rate: 1}, {AttrType: 67, Value: 226900, Rate: 1}, {AttrType: 69, Value: 226900, Rate: 1}, {AttrType: 94, Value: 846, Rate: 10000}},
	161: {{AttrType: 24, Value: 57600, Rate: 1}, {AttrType: 67, Value: 229500, Rate: 1}, {AttrType: 69, Value: 229500, Rate: 1}, {AttrType: 94, Value: 856, Rate: 10000}},
	162: {{AttrType: 24, Value: 58300, Rate: 1}, {AttrType: 67, Value: 232300, Rate: 1}, {AttrType: 69, Value: 232300, Rate: 1}, {AttrType: 94, Value: 866, Rate: 10000}},
	163: {{AttrType: 24, Value: 59000, Rate: 1}, {AttrType: 67, Value: 235100, Rate: 1}, {AttrType: 69, Value: 235100, Rate: 1}, {AttrType: 94, Value: 876, Rate: 10000}},
	164: {{AttrType: 24, Value: 59700, Rate: 1}, {AttrType: 67, Value: 237900, Rate: 1}, {AttrType: 69, Value: 237900, Rate: 1}, {AttrType: 94, Value: 886, Rate: 10000}},
	165: {{AttrType: 24, Value: 60400, Rate: 1}, {AttrType: 67, Value: 240700, Rate: 1}, {AttrType: 69, Value: 240700, Rate: 1}, {AttrType: 94, Value: 896, Rate: 10000}},
	166: {{AttrType: 24, Value: 61100, Rate: 1}, {AttrType: 67, Value: 243500, Rate: 1}, {AttrType: 69, Value: 243500, Rate: 1}, {AttrType: 94, Value: 906, Rate: 10000}},
	167: {{AttrType: 24, Value: 61800, Rate: 1}, {AttrType: 67, Value: 246300, Rate: 1}, {AttrType: 69, Value: 246300, Rate: 1}, {AttrType: 94, Value: 916, Rate: 10000}},
	168: {{AttrType: 24, Value: 62500, Rate: 1}, {AttrType: 67, Value: 249100, Rate: 1}, {AttrType: 69, Value: 249100, Rate: 1}, {AttrType: 94, Value: 926, Rate: 10000}},
	169: {{AttrType: 24, Value: 63200, Rate: 1}, {AttrType: 67, Value: 251900, Rate: 1}, {AttrType: 69, Value: 251900, Rate: 1}, {AttrType: 94, Value: 936, Rate: 10000}},
	170: {{AttrType: 24, Value: 63900, Rate: 1}, {AttrType: 67, Value: 254700, Rate: 1}, {AttrType: 69, Value: 254700, Rate: 1}, {AttrType: 94, Value: 946, Rate: 10000}},
	171: {{AttrType: 24, Value: 64600, Rate: 1}, {AttrType: 67, Value: 257500, Rate: 1}, {AttrType: 69, Value: 257500, Rate: 1}, {AttrType: 94, Value: 956, Rate: 10000}},
	172: {{AttrType: 24, Value: 65300, Rate: 1}, {AttrType: 67, Value: 260500, Rate: 1}, {AttrType: 69, Value: 260500, Rate: 1}, {AttrType: 94, Value: 966, Rate: 10000}},
	173: {{AttrType: 24, Value: 66000, Rate: 1}, {AttrType: 67, Value: 263500, Rate: 1}, {AttrType: 69, Value: 263500, Rate: 1}, {AttrType: 94, Value: 976, Rate: 10000}},
	174: {{AttrType: 24, Value: 66700, Rate: 1}, {AttrType: 67, Value: 266500, Rate: 1}, {AttrType: 69, Value: 266500, Rate: 1}, {AttrType: 94, Value: 986, Rate: 10000}},
	175: {{AttrType: 24, Value: 67400, Rate: 1}, {AttrType: 67, Value: 269500, Rate: 1}, {AttrType: 69, Value: 269500, Rate: 1}, {AttrType: 94, Value: 996, Rate: 10000}},
	176: {{AttrType: 24, Value: 68100, Rate: 1}, {AttrType: 67, Value: 272500, Rate: 1}, {AttrType: 69, Value: 272500, Rate: 1}, {AttrType: 94, Value: 1006, Rate: 10000}},
	177: {{AttrType: 24, Value: 68800, Rate: 1}, {AttrType: 67, Value: 275500, Rate: 1}, {AttrType: 69, Value: 275500, Rate: 1}, {AttrType: 94, Value: 1016, Rate: 10000}},
	178: {{AttrType: 24, Value: 69500, Rate: 1}, {AttrType: 67, Value: 278500, Rate: 1}, {AttrType: 69, Value: 278500, Rate: 1}, {AttrType: 94, Value: 1026, Rate: 10000}},
	179: {{AttrType: 24, Value: 70200, Rate: 1}, {AttrType: 67, Value: 281500, Rate: 1}, {AttrType: 69, Value: 281500, Rate: 1}, {AttrType: 94, Value: 1036, Rate: 10000}},
	180: {{AttrType: 24, Value: 70900, Rate: 1}, {AttrType: 67, Value: 284500, Rate: 1}, {AttrType: 69, Value: 284500, Rate: 1}, {AttrType: 94, Value: 1046, Rate: 10000}},
	181: {{AttrType: 24, Value: 71600, Rate: 1}, {AttrType: 67, Value: 287500, Rate: 1}, {AttrType: 69, Value: 287500, Rate: 1}, {AttrType: 94, Value: 1056, Rate: 10000}},
	182: {{AttrType: 24, Value: 72400, Rate: 1}, {AttrType: 67, Value: 290800, Rate: 1}, {AttrType: 69, Value: 290800, Rate: 1}, {AttrType: 94, Value: 1067, Rate: 10000}},
	183: {{AttrType: 24, Value: 73200, Rate: 1}, {AttrType: 67, Value: 294100, Rate: 1}, {AttrType: 69, Value: 294100, Rate: 1}, {AttrType: 94, Value: 1078, Rate: 10000}},
	184: {{AttrType: 24, Value: 74000, Rate: 1}, {AttrType: 67, Value: 297400, Rate: 1}, {AttrType: 69, Value: 297400, Rate: 1}, {AttrType: 94, Value: 1090, Rate: 10000}},
	185: {{AttrType: 24, Value: 74800, Rate: 1}, {AttrType: 67, Value: 300700, Rate: 1}, {AttrType: 69, Value: 300700, Rate: 1}, {AttrType: 94, Value: 1101, Rate: 10000}},
	186: {{AttrType: 24, Value: 75600, Rate: 1}, {AttrType: 67, Value: 304000, Rate: 1}, {AttrType: 69, Value: 304000, Rate: 1}, {AttrType: 94, Value: 1112, Rate: 10000}},
	187: {{AttrType: 24, Value: 76400, Rate: 1}, {AttrType: 67, Value: 307300, Rate: 1}, {AttrType: 69, Value: 307300, Rate: 1}, {AttrType: 94, Value: 1124, Rate: 10000}},
	188: {{AttrType: 24, Value: 77200, Rate: 1}, {AttrType: 67, Value: 310600, Rate: 1}, {AttrType: 69, Value: 310600, Rate: 1}, {AttrType: 94, Value: 1135, Rate: 10000}},
	189: {{AttrType: 24, Value: 78000, Rate: 1}, {AttrType: 67, Value: 313900, Rate: 1}, {AttrType: 69, Value: 313900, Rate: 1}, {AttrType: 94, Value: 1146, Rate: 10000}},
	190: {{AttrType: 24, Value: 78800, Rate: 1}, {AttrType: 67, Value: 317200, Rate: 1}, {AttrType: 69, Value: 317200, Rate: 1}, {AttrType: 94, Value: 1158, Rate: 10000}},
	191: {{AttrType: 24, Value: 79600, Rate: 1}, {AttrType: 67, Value: 320500, Rate: 1}, {AttrType: 69, Value: 320500, Rate: 1}, {AttrType: 94, Value: 1169, Rate: 10000}},
	192: {{AttrType: 24, Value: 80400, Rate: 1}, {AttrType: 67, Value: 323700, Rate: 1}, {AttrType: 69, Value: 323700, Rate: 1}, {AttrType: 94, Value: 1181, Rate: 10000}},
	193: {{AttrType: 24, Value: 81200, Rate: 1}, {AttrType: 67, Value: 326900, Rate: 1}, {AttrType: 69, Value: 326900, Rate: 1}, {AttrType: 94, Value: 1193, Rate: 10000}},
	194: {{AttrType: 24, Value: 82000, Rate: 1}, {AttrType: 67, Value: 330100, Rate: 1}, {AttrType: 69, Value: 330100, Rate: 1}, {AttrType: 94, Value: 1205, Rate: 10000}},
	195: {{AttrType: 24, Value: 82800, Rate: 1}, {AttrType: 67, Value: 333300, Rate: 1}, {AttrType: 69, Value: 333300, Rate: 1}, {AttrType: 94, Value: 1217, Rate: 10000}},
	196: {{AttrType: 24, Value: 83600, Rate: 1}, {AttrType: 67, Value: 336500, Rate: 1}, {AttrType: 69, Value: 336500, Rate: 1}, {AttrType: 94, Value: 1229, Rate: 10000}},
	197: {{AttrType: 24, Value: 84400, Rate: 1}, {AttrType: 67, Value: 339700, Rate: 1}, {AttrType: 69, Value: 339700, Rate: 1}, {AttrType: 94, Value: 1242, Rate: 10000}},
	198: {{AttrType: 24, Value: 85200, Rate: 1}, {AttrType: 67, Value: 342900, Rate: 1}, {AttrType: 69, Value: 342900, Rate: 1}, {AttrType: 94, Value: 1254, Rate: 10000}},
	199: {{AttrType: 24, Value: 86000, Rate: 1}, {AttrType: 67, Value: 346100, Rate: 1}, {AttrType: 69, Value: 346100, Rate: 1}, {AttrType: 94, Value: 1266, Rate: 10000}},
	200: {{AttrType: 24, Value: 86800, Rate: 1}, {AttrType: 67, Value: 349300, Rate: 1}, {AttrType: 69, Value: 349300, Rate: 1}, {AttrType: 94, Value: 1278, Rate: 10000}},
	201: {{AttrType: 24, Value: 87600, Rate: 1}, {AttrType: 67, Value: 352500, Rate: 1}, {AttrType: 69, Value: 352500, Rate: 1}, {AttrType: 94, Value: 1290, Rate: 10000}},
	202: {{AttrType: 24, Value: 88430, Rate: 1}, {AttrType: 67, Value: 356100, Rate: 1}, {AttrType: 69, Value: 356100, Rate: 1}, {AttrType: 94, Value: 1303, Rate: 10000}},
	203: {{AttrType: 24, Value: 89260, Rate: 1}, {AttrType: 67, Value: 359700, Rate: 1}, {AttrType: 69, Value: 359700, Rate: 1}, {AttrType: 94, Value: 1316, Rate: 10000}},
	204: {{AttrType: 24, Value: 90090, Rate: 1}, {AttrType: 67, Value: 363300, Rate: 1}, {AttrType: 69, Value: 363300, Rate: 1}, {AttrType: 94, Value: 1329, Rate: 10000}},
	205: {{AttrType: 24, Value: 90920, Rate: 1}, {AttrType: 67, Value: 366900, Rate: 1}, {AttrType: 69, Value: 366900, Rate: 1}, {AttrType: 94, Value: 1342, Rate: 10000}},
	206: {{AttrType: 24, Value: 91750, Rate: 1}, {AttrType: 67, Value: 370500, Rate: 1}, {AttrType: 69, Value: 370500, Rate: 1}, {AttrType: 94, Value: 1355, Rate: 10000}},
	207: {{AttrType: 24, Value: 92580, Rate: 1}, {AttrType: 67, Value: 374100, Rate: 1}, {AttrType: 69, Value: 374100, Rate: 1}, {AttrType: 94, Value: 1368, Rate: 10000}},
	208: {{AttrType: 24, Value: 93410, Rate: 1}, {AttrType: 67, Value: 377700, Rate: 1}, {AttrType: 69, Value: 377700, Rate: 1}, {AttrType: 94, Value: 1381, Rate: 10000}},
	209: {{AttrType: 24, Value: 94240, Rate: 1}, {AttrType: 67, Value: 381300, Rate: 1}, {AttrType: 69, Value: 381300, Rate: 1}, {AttrType: 94, Value: 1395, Rate: 10000}},
	210: {{AttrType: 24, Value: 95070, Rate: 1}, {AttrType: 67, Value: 384900, Rate: 1}, {AttrType: 69, Value: 384900, Rate: 1}, {AttrType: 94, Value: 1408, Rate: 10000}},
	211: {{AttrType: 24, Value: 95900, Rate: 1}, {AttrType: 67, Value: 388500, Rate: 1}, {AttrType: 69, Value: 388500, Rate: 1}, {AttrType: 94, Value: 1421, Rate: 10000}},
	212: {{AttrType: 24, Value: 96900, Rate: 1}, {AttrType: 67, Value: 392300, Rate: 1}, {AttrType: 69, Value: 392300, Rate: 1}, {AttrType: 94, Value: 1435, Rate: 10000}},
	213: {{AttrType: 24, Value: 97900, Rate: 1}, {AttrType: 67, Value: 396100, Rate: 1}, {AttrType: 69, Value: 396100, Rate: 1}, {AttrType: 94, Value: 1449, Rate: 10000}},
	214: {{AttrType: 24, Value: 98900, Rate: 1}, {AttrType: 67, Value: 399900, Rate: 1}, {AttrType: 69, Value: 399900, Rate: 1}, {AttrType: 94, Value: 1464, Rate: 10000}},
	215: {{AttrType: 24, Value: 99900, Rate: 1}, {AttrType: 67, Value: 403700, Rate: 1}, {AttrType: 69, Value: 403700, Rate: 1}, {AttrType: 94, Value: 1478, Rate: 10000}},
	216: {{AttrType: 24, Value: 100900, Rate: 1}, {AttrType: 67, Value: 407500, Rate: 1}, {AttrType: 69, Value: 407500, Rate: 1}, {AttrType: 94, Value: 1492, Rate: 10000}},
	217: {{AttrType: 24, Value: 101900, Rate: 1}, {AttrType: 67, Value: 411300, Rate: 1}, {AttrType: 69, Value: 411300, Rate: 1}, {AttrType: 94, Value: 1506, Rate: 10000}},
	218: {{AttrType: 24, Value: 102900, Rate: 1}, {AttrType: 67, Value: 415100, Rate: 1}, {AttrType: 69, Value: 415100, Rate: 1}, {AttrType: 94, Value: 1521, Rate: 10000}},
	219: {{AttrType: 24, Value: 103900, Rate: 1}, {AttrType: 67, Value: 418900, Rate: 1}, {AttrType: 69, Value: 418900, Rate: 1}, {AttrType: 94, Value: 1535, Rate: 10000}},
	220: {{AttrType: 24, Value: 104900, Rate: 1}, {AttrType: 67, Value: 422700, Rate: 1}, {AttrType: 69, Value: 422700, Rate: 1}, {AttrType: 94, Value: 1549, Rate: 10000}},
	221: {{AttrType: 24, Value: 105900, Rate: 1}, {AttrType: 67, Value: 426500, Rate: 1}, {AttrType: 69, Value: 426500, Rate: 1}, {AttrType: 94, Value: 1563, Rate: 10000}},
	222: {{AttrType: 24, Value: 107000, Rate: 1}, {AttrType: 67, Value: 431700, Rate: 1}, {AttrType: 69, Value: 431700, Rate: 1}, {AttrType: 94, Value: 1578, Rate: 10000}},
	223: {{AttrType: 24, Value: 108100, Rate: 1}, {AttrType: 67, Value: 436900, Rate: 1}, {AttrType: 69, Value: 436900, Rate: 1}, {AttrType: 94, Value: 1593, Rate: 10000}},
	224: {{AttrType: 24, Value: 109200, Rate: 1}, {AttrType: 67, Value: 442100, Rate: 1}, {AttrType: 69, Value: 442100, Rate: 1}, {AttrType: 94, Value: 1607, Rate: 10000}},
	225: {{AttrType: 24, Value: 110300, Rate: 1}, {AttrType: 67, Value: 447300, Rate: 1}, {AttrType: 69, Value: 447300, Rate: 1}, {AttrType: 94, Value: 1622, Rate: 10000}},
	226: {{AttrType: 24, Value: 111400, Rate: 1}, {AttrType: 67, Value: 452500, Rate: 1}, {AttrType: 69, Value: 452500, Rate: 1}, {AttrType: 94, Value: 1637, Rate: 10000}},
	227: {{AttrType: 24, Value: 112500, Rate: 1}, {AttrType: 67, Value: 457700, Rate: 1}, {AttrType: 69, Value: 457700, Rate: 1}, {AttrType: 94, Value: 1651, Rate: 10000}},
	228: {{AttrType: 24, Value: 113600, Rate: 1}, {AttrType: 67, Value: 462900, Rate: 1}, {AttrType: 69, Value: 462900, Rate: 1}, {AttrType: 94, Value: 1666, Rate: 10000}},
	229: {{AttrType: 24, Value: 114700, Rate: 1}, {AttrType: 67, Value: 468100, Rate: 1}, {AttrType: 69, Value: 468100, Rate: 1}, {AttrType: 94, Value: 1681, Rate: 10000}},
	230: {{AttrType: 24, Value: 115800, Rate: 1}, {AttrType: 67, Value: 473300, Rate: 1}, {AttrType: 69, Value: 473300, Rate: 1}, {AttrType: 94, Value: 1695, Rate: 10000}},
	231: {{AttrType: 24, Value: 116900, Rate: 1}, {AttrType: 67, Value: 478500, Rate: 1}, {AttrType: 69, Value: 478500, Rate: 1}, {AttrType: 94, Value: 1710, Rate: 10000}},
	232: {{AttrType: 24, Value: 118000, Rate: 1}, {AttrType: 67, Value: 482600, Rate: 1}, {AttrType: 69, Value: 482600, Rate: 1}, {AttrType: 94, Value: 1724, Rate: 10000}},
	233: {{AttrType: 24, Value: 119100, Rate: 1}, {AttrType: 67, Value: 486700, Rate: 1}, {AttrType: 69, Value: 486700, Rate: 1}, {AttrType: 94, Value: 1739, Rate: 10000}},
	234: {{AttrType: 24, Value: 120200, Rate: 1}, {AttrType: 67, Value: 490800, Rate: 1}, {AttrType: 69, Value: 490800, Rate: 1}, {AttrType: 94, Value: 1754, Rate: 10000}},
	235: {{AttrType: 24, Value: 121300, Rate: 1}, {AttrType: 67, Value: 494900, Rate: 1}, {AttrType: 69, Value: 494900, Rate: 1}, {AttrType: 94, Value: 1768, Rate: 10000}},
	236: {{AttrType: 24, Value: 122400, Rate: 1}, {AttrType: 67, Value: 499000, Rate: 1}, {AttrType: 69, Value: 499000, Rate: 1}, {AttrType: 94, Value: 1783, Rate: 10000}},
	237: {{AttrType: 24, Value: 123500, Rate: 1}, {AttrType: 67, Value: 503100, Rate: 1}, {AttrType: 69, Value: 503100, Rate: 1}, {AttrType: 94, Value: 1798, Rate: 10000}},
	238: {{AttrType: 24, Value: 124600, Rate: 1}, {AttrType: 67, Value: 507200, Rate: 1}, {AttrType: 69, Value: 507200, Rate: 1}, {AttrType: 94, Value: 1812, Rate: 10000}},
	239: {{AttrType: 24, Value: 125700, Rate: 1}, {AttrType: 67, Value: 511300, Rate: 1}, {AttrType: 69, Value: 511300, Rate: 1}, {AttrType: 94, Value: 1827, Rate: 10000}},
	240: {{AttrType: 24, Value: 126800, Rate: 1}, {AttrType: 67, Value: 515400, Rate: 1}, {AttrType: 69, Value: 515400, Rate: 1}, {AttrType: 94, Value: 1842, Rate: 10000}},
	241: {{AttrType: 24, Value: 128000, Rate: 1}, {AttrType: 67, Value: 519500, Rate: 1}, {AttrType: 69, Value: 519500, Rate: 1}, {AttrType: 94, Value: 1856, Rate: 10000}},
	242: {{AttrType: 24, Value: 129200, Rate: 1}, {AttrType: 67, Value: 524000, Rate: 1}, {AttrType: 69, Value: 524000, Rate: 1}, {AttrType: 94, Value: 1873, Rate: 10000}},
	243: {{AttrType: 24, Value: 130400, Rate: 1}, {AttrType: 67, Value: 528500, Rate: 1}, {AttrType: 69, Value: 528500, Rate: 1}, {AttrType: 94, Value: 1890, Rate: 10000}},
	244: {{AttrType: 24, Value: 131600, Rate: 1}, {AttrType: 67, Value: 533000, Rate: 1}, {AttrType: 69, Value: 533000, Rate: 1}, {AttrType: 94, Value: 1907, Rate: 10000}},
	245: {{AttrType: 24, Value: 132800, Rate: 1}, {AttrType: 67, Value: 537500, Rate: 1}, {AttrType: 69, Value: 537500, Rate: 1}, {AttrType: 94, Value: 1923, Rate: 10000}},
	246: {{AttrType: 24, Value: 134000, Rate: 1}, {AttrType: 67, Value: 542000, Rate: 1}, {AttrType: 69, Value: 542000, Rate: 1}, {AttrType: 94, Value: 1940, Rate: 10000}},
	247: {{AttrType: 24, Value: 135200, Rate: 1}, {AttrType: 67, Value: 546500, Rate: 1}, {AttrType: 69, Value: 546500, Rate: 1}, {AttrType: 94, Value: 1957, Rate: 10000}},
	248: {{AttrType: 24, Value: 136400, Rate: 1}, {AttrType: 67, Value: 551000, Rate: 1}, {AttrType: 69, Value: 551000, Rate: 1}, {AttrType: 94, Value: 1974, Rate: 10000}},
	249: {{AttrType: 24, Value: 137600, Rate: 1}, {AttrType: 67, Value: 555500, Rate: 1}, {AttrType: 69, Value: 555500, Rate: 1}, {AttrType: 94, Value: 1990, Rate: 10000}},
	250: {{AttrType: 24, Value: 138800, Rate: 1}, {AttrType: 67, Value: 560000, Rate: 1}, {AttrType: 69, Value: 560000, Rate: 1}, {AttrType: 94, Value: 2007, Rate: 10000}},
	251: {{AttrType: 24, Value: 140000, Rate: 1}, {AttrType: 67, Value: 564500, Rate: 1}, {AttrType: 69, Value: 564500, Rate: 1}, {AttrType: 94, Value: 2024, Rate: 10000}},
	252: {{AttrType: 24, Value: 141200, Rate: 1}, {AttrType: 67, Value: 568900, Rate: 1}, {AttrType: 69, Value: 568900, Rate: 1}, {AttrType: 94, Value: 2042, Rate: 10000}},
	253: {{AttrType: 24, Value: 142400, Rate: 1}, {AttrType: 67, Value: 573300, Rate: 1}, {AttrType: 69, Value: 573300, Rate: 1}, {AttrType: 94, Value: 2060, Rate: 10000}},
	254: {{AttrType: 24, Value: 143600, Rate: 1}, {AttrType: 67, Value: 577700, Rate: 1}, {AttrType: 69, Value: 577700, Rate: 1}, {AttrType: 94, Value: 2078, Rate: 10000}},
	255: {{AttrType: 24, Value: 144800, Rate: 1}, {AttrType: 67, Value: 582100, Rate: 1}, {AttrType: 69, Value: 582100, Rate: 1}, {AttrType: 94, Value: 2097, Rate: 10000}},
	256: {{AttrType: 24, Value: 146000, Rate: 1}, {AttrType: 67, Value: 586500, Rate: 1}, {AttrType: 69, Value: 586500, Rate: 1}, {AttrType: 94, Value: 2115, Rate: 10000}},
	257: {{AttrType: 24, Value: 147200, Rate: 1}, {AttrType: 67, Value: 590900, Rate: 1}, {AttrType: 69, Value: 590900, Rate: 1}, {AttrType: 94, Value: 2133, Rate: 10000}},
	258: {{AttrType: 24, Value: 148400, Rate: 1}, {AttrType: 67, Value: 595300, Rate: 1}, {AttrType: 69, Value: 595300, Rate: 1}, {AttrType: 94, Value: 2151, Rate: 10000}},
	259: {{AttrType: 24, Value: 149600, Rate: 1}, {AttrType: 67, Value: 599700, Rate: 1}, {AttrType: 69, Value: 599700, Rate: 1}, {AttrType: 94, Value: 2169, Rate: 10000}},
	260: {{AttrType: 24, Value: 150800, Rate: 1}, {AttrType: 67, Value: 604100, Rate: 1}, {AttrType: 69, Value: 604100, Rate: 1}, {AttrType: 94, Value: 2187, Rate: 10000}},
	261: {{AttrType: 24, Value: 152000, Rate: 1}, {AttrType: 67, Value: 608500, Rate: 1}, {AttrType: 69, Value: 608500, Rate: 1}, {AttrType: 94, Value: 2206, Rate: 10000}},
	262: {{AttrType: 24, Value: 153200, Rate: 1}, {AttrType: 67, Value: 613500, Rate: 1}, {AttrType: 69, Value: 613500, Rate: 1}, {AttrType: 94, Value: 2224, Rate: 10000}},
	263: {{AttrType: 24, Value: 154400, Rate: 1}, {AttrType: 67, Value: 618500, Rate: 1}, {AttrType: 69, Value: 618500, Rate: 1}, {AttrType: 94, Value: 2242, Rate: 10000}},
	264: {{AttrType: 24, Value: 155600, Rate: 1}, {AttrType: 67, Value: 623500, Rate: 1}, {AttrType: 69, Value: 623500, Rate: 1}, {AttrType: 94, Value: 2260, Rate: 10000}},
	265: {{AttrType: 24, Value: 156800, Rate: 1}, {AttrType: 67, Value: 628500, Rate: 1}, {AttrType: 69, Value: 628500, Rate: 1}, {AttrType: 94, Value: 2278, Rate: 10000}},
	266: {{AttrType: 24, Value: 158000, Rate: 1}, {AttrType: 67, Value: 633500, Rate: 1}, {AttrType: 69, Value: 633500, Rate: 1}, {AttrType: 94, Value: 2297, Rate: 10000}},
	267: {{AttrType: 24, Value: 159200, Rate: 1}, {AttrType: 67, Value: 638500, Rate: 1}, {AttrType: 69, Value: 638500, Rate: 1}, {AttrType: 94, Value: 2315, Rate: 10000}},
	268: {{AttrType: 24, Value: 160400, Rate: 1}, {AttrType: 67, Value: 643500, Rate: 1}, {AttrType: 69, Value: 643500, Rate: 1}, {AttrType: 94, Value: 2333, Rate: 10000}},
	269: {{AttrType: 24, Value: 161600, Rate: 1}, {AttrType: 67, Value: 648500, Rate: 1}, {AttrType: 69, Value: 648500, Rate: 1}, {AttrType: 94, Value: 2351, Rate: 10000}},
	270: {{AttrType: 24, Value: 162800, Rate: 1}, {AttrType: 67, Value: 653500, Rate: 1}, {AttrType: 69, Value: 653500, Rate: 1}, {AttrType: 94, Value: 2369, Rate: 10000}},
	271: {{AttrType: 24, Value: 164000, Rate: 1}, {AttrType: 67, Value: 658500, Rate: 1}, {AttrType: 69, Value: 658500, Rate: 1}, {AttrType: 94, Value: 2387, Rate: 10000}},
	272: {{AttrType: 24, Value: 165200, Rate: 1}, {AttrType: 67, Value: 663500, Rate: 1}, {AttrType: 69, Value: 663500, Rate: 1}, {AttrType: 94, Value: 2406, Rate: 10000}},
	273: {{AttrType: 24, Value: 166400, Rate: 1}, {AttrType: 67, Value: 668500, Rate: 1}, {AttrType: 69, Value: 668500, Rate: 1}, {AttrType: 94, Value: 2424, Rate: 10000}},
	274: {{AttrType: 24, Value: 167600, Rate: 1}, {AttrType: 67, Value: 673500, Rate: 1}, {AttrType: 69, Value: 673500, Rate: 1}, {AttrType: 94, Value: 2442, Rate: 10000}},
	275: {{AttrType: 24, Value: 168800, Rate: 1}, {AttrType: 67, Value: 678500, Rate: 1}, {AttrType: 69, Value: 678500, Rate: 1}, {AttrType: 94, Value: 2460, Rate: 10000}},
	276: {{AttrType: 24, Value: 170000, Rate: 1}, {AttrType: 67, Value: 683500, Rate: 1}, {AttrType: 69, Value: 683500, Rate: 1}, {AttrType: 94, Value: 2478, Rate: 10000}},
	277: {{AttrType: 24, Value: 171200, Rate: 1}, {AttrType: 67, Value: 688500, Rate: 1}, {AttrType: 69, Value: 688500, Rate: 1}, {AttrType: 94, Value: 2497, Rate: 10000}},
	278: {{AttrType: 24, Value: 172400, Rate: 1}, {AttrType: 67, Value: 693500, Rate: 1}, {AttrType: 69, Value: 693500, Rate: 1}, {AttrType: 94, Value: 2515, Rate: 10000}},
	279: {{AttrType: 24, Value: 173600, Rate: 1}, {AttrType: 67, Value: 698500, Rate: 1}, {AttrType: 69, Value: 698500, Rate: 1}, {AttrType: 94, Value: 2533, Rate: 10000}},
	280: {{AttrType: 24, Value: 174800, Rate: 1}, {AttrType: 67, Value: 703500, Rate: 1}, {AttrType: 69, Value: 703500, Rate: 1}, {AttrType: 94, Value: 2551, Rate: 10000}},
	281: {{AttrType: 24, Value: 176000, Rate: 1}, {AttrType: 67, Value: 708800, Rate: 1}, {AttrType: 69, Value: 708800, Rate: 1}, {AttrType: 94, Value: 2571, Rate: 10000}},
	282: {{AttrType: 24, Value: 177200, Rate: 1}, {AttrType: 67, Value: 714100, Rate: 1}, {AttrType: 69, Value: 714100, Rate: 1}, {AttrType: 94, Value: 2591, Rate: 10000}},
	283: {{AttrType: 24, Value: 178400, Rate: 1}, {AttrType: 67, Value: 719400, Rate: 1}, {AttrType: 69, Value: 719400, Rate: 1}, {AttrType: 94, Value: 2611, Rate: 10000}},
	284: {{AttrType: 24, Value: 179600, Rate: 1}, {AttrType: 67, Value: 724700, Rate: 1}, {AttrType: 69, Value: 724700, Rate: 1}, {AttrType: 94, Value: 2631, Rate: 10000}},
	285: {{AttrType: 24, Value: 180800, Rate: 1}, {AttrType: 67, Value: 730000, Rate: 1}, {AttrType: 69, Value: 730000, Rate: 1}, {AttrType: 94, Value: 2651, Rate: 10000}},
	286: {{AttrType: 24, Value: 182000, Rate: 1}, {AttrType: 67, Value: 735300, Rate: 1}, {AttrType: 69, Value: 735300, Rate: 1}, {AttrType: 94, Value: 2671, Rate: 10000}},
	287: {{AttrType: 24, Value: 183200, Rate: 1}, {AttrType: 67, Value: 740600, Rate: 1}, {AttrType: 69, Value: 740600, Rate: 1}, {AttrType: 94, Value: 2691, Rate: 10000}},
	288: {{AttrType: 24, Value: 184400, Rate: 1}, {AttrType: 67, Value: 745900, Rate: 1}, {AttrType: 69, Value: 745900, Rate: 1}, {AttrType: 94, Value: 2711, Rate: 10000}},
	289: {{AttrType: 24, Value: 185600, Rate: 1}, {AttrType: 67, Value: 751200, Rate: 1}, {AttrType: 69, Value: 751200, Rate: 1}, {AttrType: 94, Value: 2731, Rate: 10000}},
	290: {{AttrType: 24, Value: 186800, Rate: 1}, {AttrType: 67, Value: 756500, Rate: 1}, {AttrType: 69, Value: 756500, Rate: 1}, {AttrType: 94, Value: 2751, Rate: 10000}},
	291: {{AttrType: 24, Value: 188000, Rate: 1}, {AttrType: 67, Value: 759100, Rate: 1}, {AttrType: 69, Value: 759100, Rate: 1}, {AttrType: 94, Value: 2751, Rate: 10000}},
	292: {{AttrType: 24, Value: 189200, Rate: 1}, {AttrType: 67, Value: 764700, Rate: 1}, {AttrType: 69, Value: 764700, Rate: 1}, {AttrType: 94, Value: 2769, Rate: 10000}},
	293: {{AttrType: 24, Value: 190400, Rate: 1}, {AttrType: 67, Value: 770300, Rate: 1}, {AttrType: 69, Value: 770300, Rate: 1}, {AttrType: 94, Value: 2787, Rate: 10000}},
	294: {{AttrType: 24, Value: 191600, Rate: 1}, {AttrType: 67, Value: 775900, Rate: 1}, {AttrType: 69, Value: 775900, Rate: 1}, {AttrType: 94, Value: 2805, Rate: 10000}},
	295: {{AttrType: 24, Value: 192800, Rate: 1}, {AttrType: 67, Value: 781500, Rate: 1}, {AttrType: 69, Value: 781500, Rate: 1}, {AttrType: 94, Value: 2823, Rate: 10000}},
	296: {{AttrType: 24, Value: 194000, Rate: 1}, {AttrType: 67, Value: 787100, Rate: 1}, {AttrType: 69, Value: 787100, Rate: 1}, {AttrType: 94, Value: 2841, Rate: 10000}},
	297: {{AttrType: 24, Value: 195200, Rate: 1}, {AttrType: 67, Value: 792700, Rate: 1}, {AttrType: 69, Value: 792700, Rate: 1}, {AttrType: 94, Value: 2859, Rate: 10000}},
	298: {{AttrType: 24, Value: 196400, Rate: 1}, {AttrType: 67, Value: 798300, Rate: 1}, {AttrType: 69, Value: 798300, Rate: 1}, {AttrType: 94, Value: 2877, Rate: 10000}},
	299: {{AttrType: 24, Value: 197600, Rate: 1}, {AttrType: 67, Value: 803900, Rate: 1}, {AttrType: 69, Value: 803900, Rate: 1}, {AttrType: 94, Value: 2895, Rate: 10000}},
	300: {{AttrType: 24, Value: 198800, Rate: 1}, {AttrType: 67, Value: 809500, Rate: 1}, {AttrType: 69, Value: 809500, Rate: 1}, {AttrType: 94, Value: 2913, Rate: 10000}},
	301: {{AttrType: 24, Value: 200000, Rate: 1}, {AttrType: 67, Value: 815100, Rate: 1}, {AttrType: 69, Value: 815100, Rate: 1}, {AttrType: 94, Value: 2931, Rate: 10000}},
	302: {{AttrType: 24, Value: 201200, Rate: 1}, {AttrType: 67, Value: 820700, Rate: 1}, {AttrType: 69, Value: 820700, Rate: 1}, {AttrType: 94, Value: 2949, Rate: 10000}},
	303: {{AttrType: 24, Value: 202400, Rate: 1}, {AttrType: 67, Value: 826300, Rate: 1}, {AttrType: 69, Value: 826300, Rate: 1}, {AttrType: 94, Value: 2967, Rate: 10000}},
	304: {{AttrType: 24, Value: 203600, Rate: 1}, {AttrType: 67, Value: 831900, Rate: 1}, {AttrType: 69, Value: 831900, Rate: 1}, {AttrType: 94, Value: 2985, Rate: 10000}},
	305: {{AttrType: 24, Value: 204800, Rate: 1}, {AttrType: 67, Value: 837500, Rate: 1}, {AttrType: 69, Value: 837500, Rate: 1}, {AttrType: 94, Value: 3003, Rate: 10000}},
	306: {{AttrType: 24, Value: 206000, Rate: 1}, {AttrType: 67, Value: 843100, Rate: 1}, {AttrType: 69, Value: 843100, Rate: 1}, {AttrType: 94, Value: 3021, Rate: 10000}},
	307: {{AttrType: 24, Value: 207200, Rate: 1}, {AttrType: 67, Value: 848700, Rate: 1}, {AttrType: 69, Value: 848700, Rate: 1}, {AttrType: 94, Value: 3039, Rate: 10000}},
	308: {{AttrType: 24, Value: 208400, Rate: 1}, {AttrType: 67, Value: 854300, Rate: 1}, {AttrType: 69, Value: 854300, Rate: 1}, {AttrType: 94, Value: 3057, Rate: 10000}},
	309: {{AttrType: 24, Value: 209600, Rate: 1}, {AttrType: 67, Value: 859900, Rate: 1}, {AttrType: 69, Value: 859900, Rate: 1}, {AttrType: 94, Value: 3075, Rate: 10000}},
	310: {{AttrType: 24, Value: 210800, Rate: 1}, {AttrType: 67, Value: 865500, Rate: 1}, {AttrType: 69, Value: 865500, Rate: 1}, {AttrType: 94, Value: 3093, Rate: 10000}},
	311: {{AttrType: 24, Value: 212100, Rate: 1}, {AttrType: 67, Value: 871700, Rate: 1}, {AttrType: 69, Value: 871700, Rate: 1}, {AttrType: 94, Value: 3113, Rate: 10000}},
	312: {{AttrType: 24, Value: 213400, Rate: 1}, {AttrType: 67, Value: 877900, Rate: 1}, {AttrType: 69, Value: 877900, Rate: 1}, {AttrType: 94, Value: 3133, Rate: 10000}},
	313: {{AttrType: 24, Value: 214700, Rate: 1}, {AttrType: 67, Value: 884100, Rate: 1}, {AttrType: 69, Value: 884100, Rate: 1}, {AttrType: 94, Value: 3153, Rate: 10000}},
	314: {{AttrType: 24, Value: 216000, Rate: 1}, {AttrType: 67, Value: 890300, Rate: 1}, {AttrType: 69, Value: 890300, Rate: 1}, {AttrType: 94, Value: 3173, Rate: 10000}},
	315: {{AttrType: 24, Value: 217300, Rate: 1}, {AttrType: 67, Value: 896500, Rate: 1}, {AttrType: 69, Value: 896500, Rate: 1}, {AttrType: 94, Value: 3193, Rate: 10000}},
	316: {{AttrType: 24, Value: 218600, Rate: 1}, {AttrType: 67, Value: 902700, Rate: 1}, {AttrType: 69, Value: 902700, Rate: 1}, {AttrType: 94, Value: 3213, Rate: 10000}},
	317: {{AttrType: 24, Value: 219900, Rate: 1}, {AttrType: 67, Value: 908900, Rate: 1}, {AttrType: 69, Value: 908900, Rate: 1}, {AttrType: 94, Value: 3233, Rate: 10000}},
	318: {{AttrType: 24, Value: 221200, Rate: 1}, {AttrType: 67, Value: 915100, Rate: 1}, {AttrType: 69, Value: 915100, Rate: 1}, {AttrType: 94, Value: 3253, Rate: 10000}},
	319: {{AttrType: 24, Value: 222500, Rate: 1}, {AttrType: 67, Value: 921300, Rate: 1}, {AttrType: 69, Value: 921300, Rate: 1}, {AttrType: 94, Value: 3273, Rate: 10000}},
	320: {{AttrType: 24, Value: 223800, Rate: 1}, {AttrType: 67, Value: 927500, Rate: 1}, {AttrType: 69, Value: 927500, Rate: 1}, {AttrType: 94, Value: 3293, Rate: 10000}},
	321: {{AttrType: 24, Value: 225100, Rate: 1}, {AttrType: 67, Value: 933700, Rate: 1}, {AttrType: 69, Value: 933700, Rate: 1}, {AttrType: 94, Value: 3313, Rate: 10000}},
	322: {{AttrType: 24, Value: 226400, Rate: 1}, {AttrType: 67, Value: 939900, Rate: 1}, {AttrType: 69, Value: 939900, Rate: 1}, {AttrType: 94, Value: 3333, Rate: 10000}},
	323: {{AttrType: 24, Value: 227700, Rate: 1}, {AttrType: 67, Value: 946100, Rate: 1}, {AttrType: 69, Value: 946100, Rate: 1}, {AttrType: 94, Value: 3353, Rate: 10000}},
	324: {{AttrType: 24, Value: 229000, Rate: 1}, {AttrType: 67, Value: 952300, Rate: 1}, {AttrType: 69, Value: 952300, Rate: 1}, {AttrType: 94, Value: 3373, Rate: 10000}},
	325: {{AttrType: 24, Value: 230300, Rate: 1}, {AttrType: 67, Value: 958500, Rate: 1}, {AttrType: 69, Value: 958500, Rate: 1}, {AttrType: 94, Value: 3393, Rate: 10000}},
	326: {{AttrType: 24, Value: 231600, Rate: 1}, {AttrType: 67, Value: 964700, Rate: 1}, {AttrType: 69, Value: 964700, Rate: 1}, {AttrType: 94, Value: 3413, Rate: 10000}},
	327: {{AttrType: 24, Value: 232900, Rate: 1}, {AttrType: 67, Value: 970900, Rate: 1}, {AttrType: 69, Value: 970900, Rate: 1}, {AttrType: 94, Value: 3433, Rate: 10000}},
	328: {{AttrType: 24, Value: 234200, Rate: 1}, {AttrType: 67, Value: 977100, Rate: 1}, {AttrType: 69, Value: 977100, Rate: 1}, {AttrType: 94, Value: 3453, Rate: 10000}},
	329: {{AttrType: 24, Value: 235500, Rate: 1}, {AttrType: 67, Value: 983300, Rate: 1}, {AttrType: 69, Value: 983300, Rate: 1}, {AttrType: 94, Value: 3473, Rate: 10000}},
	330: {{AttrType: 24, Value: 236800, Rate: 1}, {AttrType: 67, Value: 989500, Rate: 1}, {AttrType: 69, Value: 989500, Rate: 1}, {AttrType: 94, Value: 3493, Rate: 10000}},
}

// MagicWeaponMainSkillLevel 根据御宝等级返回主法宝生效的技能阶位（1..5 阶）。
// 对齐 MagicWeaponData.SkillLvl_Need_MagicLvl = [0, 20, 40, 60, 80]。
func MagicWeaponMainSkillLevel(magicLevel int32) int32 {
	switch {
	case magicLevel >= 80:
		return 5
	case magicLevel >= 60:
		return 4
	case magicLevel >= 40:
		return 3
	case magicLevel >= 20:
		return 2
	default:
		return 1
	}
}

// MagicWeaponDeputyEffectsByStoneLevel 返回融合石等级对应的副法宝一/副法宝二属性生效比例与技能阶位。
func MagicWeaponDeputyEffectsByStoneLevel(stoneLevel int32) (sub1AttrPct, sub1SkillLv, sub2AttrPct, sub2SkillLv int32) {
	if stoneLevel <= 0 {
		return 0, 0, 0, 0
	}
	if stoneLevel <= 10 {
		if e, ok := MagicWeaponDeputyEffectCatalog[stoneLevel]; ok {
			return e.AttrEffectPct, e.SkillLevel, 0, 0
		}
		return 0, 0, 0, 0
	}
	// 融合石 >= 11 级时，副法宝一满效（100% 属性、5 阶技能），开始生效副法宝二
	sub1AttrPct, sub1SkillLv = 100, 5
	if stoneLevel > 20 {
		stoneLevel = 20
	}
	if e, ok := MagicWeaponDeputyEffectCatalog[stoneLevel]; ok {
		sub2AttrPct = e.AttrEffectPct
		sub2SkillLv = e.SkillLevel
	}
	return sub1AttrPct, sub1SkillLv, sub2AttrPct, sub2SkillLv
}

// FormatMagicWeaponResonanceLevel 对齐 MagicWeaponData.getResonanceLevelName:
// stage = max(1, ceil(lv/10)), step = (lv-1)%10 + 1 -> "X阶Y级"。
func FormatMagicWeaponResonanceLevel(level int32) string {
	if level <= 0 {
		return "未开启"
	}
	stage := (level-1)/10 + 1
	step := (level-1)%10 + 1
	return fmt.Sprintf("%d阶%d级 (Lv.%d)", stage, step, level)
}

// MagicWeaponBaseAttrLines 返回法宝基础属性列表（按 scalePct% 缩放，scalePct=100 为全额）。
func MagicWeaponBaseAttrLines(weaponID int32, scalePct int32) []string {
	m, ok := MagicWeaponCatalog[weaponID]
	if !ok {
		return nil
	}
	if scalePct <= 0 {
		scalePct = 100
	}
	scale := func(v int32) int32 {
		if scalePct == 100 {
			return v
		}
		return int32(int64(v) * int64(scalePct) / 100)
	}
	type pair struct {
		name string
		val  int32
	}
	fields := []pair{
		{"生命", m.Health},
		{"普攻", m.Attack},
		{"普防", m.Defense},
		{"绝攻", m.StuntAttack},
		{"绝防", m.StuntDefense},
		{"法攻", m.MagicAttack},
		{"法防", m.MagicDefense},
		{"命中", m.Hit},
		{"闪避", m.Dodge},
		{"暴击", m.Critical},
		{"挡格", m.Block},
		{"韧性", m.BreakCritical},
		{"破击", m.BreakBlock},
		{"必杀", m.Kill},
		{"守护", m.Protect},
	}
	var out []string
	for _, f := range fields {
		if f.val > 0 {
			out = append(out, fmt.Sprintf("%s +%d", f.name, scale(f.val)))
		}
	}
	return out
}

// WarAttributeName 返回官方战斗属性名称。
func WarAttributeName(attrID int32) string {
	if nm := WarAttributeNames[attrID]; nm != "" {
		return nm
	}
	return fmt.Sprintf("属性#%d", attrID)
}

// MagicWeaponGuanMoColor 将法宝灌魔品质映射到前端颜色标识与中文品质名。
// 对齐 MagicWeaponData.OrangeQuality = 4（绿/蓝/紫/金/橙/红）。
func MagicWeaponGuanMoColor(quality uint8) (color string, label string) {
	switch quality {
	case 0:
		return "green", "绿"
	case 1:
		return "blue", "蓝"
	case 2:
		return "purple", "紫"
	case 3:
		return "gold", "金"
	case 4:
		return "orange", "橙"
	case 5:
		return "red", "红"
	default:
		if quality > 5 {
			return "red", "红"
		}
		return "white", "白"
	}
}
