// Code generated from official Main.swf FiveElementsType & FiveElementsDiskTypeData tables.
package protocol

import "fmt"

// FiveElementPropName 返回 168/1 & 168/7 property_list.type 的官方中文名 (Mod_FiveElements_Base)。
func FiveElementPropName(t uint8) string {
	switch t {
	case 0:
		return "普通攻击"
	case 1:
		return "普攻减免"
	case 2:
		return "生命值"
	case 3:
		return "普通防御"
	case 4:
		return "绝攻减免"
	case 5:
		return "绝技防御"
	case 6:
		return "法术防御"
	case 7:
		return "绝技攻击"
	case 8:
		return "先攻值"
	default:
		return fmt.Sprintf("五行属性#%d", t)
	}
}

// FiveElementArtMeta 描述主角五行技能（168/5, FiveElementsType.ElementArtList）。
type FiveElementArtMeta struct {
	ID         uint8
	Name       string
	PropertyID uint8
	NeedLevel  int
	Desc       string
}

// FiveElementPartnerSkillMeta 描述伙伴按仙石等级解锁的五行技能（FiveElementsType.ElementRoleSkillList）。
type FiveElementPartnerSkillMeta struct {
	ID        int
	Name      string
	NeedLevel int
	Desc      string
}

// FiveElementAttrAdditionMeta 描述五行属性加成阶位（168/11, FiveElementsType.AttributeAdditionArray）。
type FiveElementAttrAdditionMeta struct {
	ID           int32
	Name         string
	PropertyID   uint8
	NeedLevel    int
	BonusSummary string
}

// FiveElementsDiskSkillMeta 描述五行圆盘潜能技能元数据（FiveElementsDiskTypeData.SkillObject）。
type FiveElementsDiskSkillMeta struct {
	ID         int32
	Name       string
	PropertyID uint8
	Seq        int
	NeedPoint  int
}

// FiveElementsDiskSkillAdd 描述五行圆盘 1~10 号潜能技能对应等级的属性加成。
type FiveElementsDiskSkillAdd struct {
	AttrName  string
	Value     int32
	IsPercent bool
}

// FiveElementsEssenceItemToProp 将五行精华 item_id 映射到元素编号 1..5（ElementPropertyList）。
var FiveElementsEssenceItemToProp = map[int32]uint8{
	7517: 1, // 金之精华
	7518: 2, // 木之精华
	7519: 3, // 水之精华
	7520: 4, // 火之精华
	7521: 5, // 土之精华
}

var FiveElementArtCatalog = map[uint8]FiveElementArtMeta{
	1: {ID: 1, Name: "金虹贯日", PropertyID: 1, NeedLevel: 10, Desc: "每次攻击时都有概率触发1次额外的普通攻击，同时该普通攻击可降低敌方15点气势"},
	2: {ID: 2, Name: "枯木逢春", PropertyID: 2, NeedLevel: 20, Desc: "阵亡时可将自身血量和防御值按一定比例转移给当前场上血量最低的伙伴"},
	3: {ID: 3, Name: "镜花水月", PropertyID: 3, NeedLevel: 30, Desc: "血量低于一定百分比时，自动进入隐身状态，持续2回合"},
	4: {ID: 4, Name: "星火燎原", PropertyID: 4, NeedLevel: 40, Desc: "每次攻击时都可给敌方增加1个火灵，当火灵达到3个时，则会爆炸，对该敌人及其周围敌方造成一定伤害"},
	5: {ID: 5, Name: "寸土不让", PropertyID: 5, NeedLevel: 50, Desc: "每次受到的伤害将不会超过自身最大血量的60%"},
	6: {ID: 6, Name: "金虹贯日二阶", PropertyID: 1, NeedLevel: 60, Desc: "每次攻击时都有概率触发1次额外的普通攻击，同时该普通攻击可降低敌方50点气势，强于一阶"},
	7: {ID: 7, Name: "枯木逢春二阶", PropertyID: 2, NeedLevel: 70, Desc: "阵亡时可将自身血量和防御值按一定比例转移给当前场上血量最低的两名伙伴，并加成孩子血量上限与防御，强于一阶"},
	8: {ID: 8, Name: "镜花水月二阶", PropertyID: 3, NeedLevel: 80, Desc: "血量低于一定百分比时，自动进入隐身状态，持续2回合，隐身失效时回复自身50%损失血量，强于一阶"},
	9: {ID: 9, Name: "星火燎原二阶", PropertyID: 4, NeedLevel: 90, Desc: "每次攻击时给敌方增加1个火灵，当火灵达到3个时，则会爆炸，对该敌人及其周围敌方造成当前血量一定百分比伤害并晕眩爆炸目标一回合，强于一阶"},
	10: {ID: 10, Name: "寸土不让二阶", PropertyID: 5, NeedLevel: 100, Desc: "每次受到的伤害将不会超过自身最大血量的40%，并反弹超出部分一半伤害，反弹伤害不超过自身承受的伤害"},
}

var FiveElementPartnerSkills = []FiveElementPartnerSkillMeta{
	{ID: 1, Name: "闪避", NeedLevel: 5, Desc: "增加闪避等级100"},
	{ID: 2, Name: "暴击", NeedLevel: 10, Desc: "增加暴击等级100"},
	{ID: 3, Name: "守护", NeedLevel: 15, Desc: "增加守护等级100"},
	{ID: 4, Name: "挡格", NeedLevel: 20, Desc: "增加挡格等级100"},
	{ID: 5, Name: "先攻", NeedLevel: 30, Desc: "增加先攻500"},
	{ID: 6, Name: "命中", NeedLevel: 55, Desc: "增加命中等级100"},
	{ID: 7, Name: "韧性", NeedLevel: 60, Desc: "增加韧性等级100"},
	{ID: 8, Name: "必杀", NeedLevel: 65, Desc: "增加必杀等级100"},
	{ID: 9, Name: "破击", NeedLevel: 70, Desc: "增加破击等级100"},
	{ID: 10, Name: "神甲", NeedLevel: 80, Desc: "增加5片初始神甲"},
}

var FiveElementAttrAdditionCatalog = map[int32]FiveElementAttrAdditionMeta{
	1: {ID: 1, Name: "金属性加成一阶", PropertyID: 1, NeedLevel: 55, BonusSummary: "普攻 +10%、普攻减免 +10%"},
	2: {ID: 2, Name: "木属性加成一阶", PropertyID: 2, NeedLevel: 60, BonusSummary: "生命 +10%、普防 +10%"},
	3: {ID: 3, Name: "水属性加成一阶", PropertyID: 3, NeedLevel: 65, BonusSummary: "绝攻减免 +10%、绝防 +10%"},
	4: {ID: 4, Name: "火属性加成一阶", PropertyID: 4, NeedLevel: 70, BonusSummary: "法防 +10%、绝攻 +10%"},
	5: {ID: 5, Name: "土属性加成一阶", PropertyID: 5, NeedLevel: 75, BonusSummary: "先攻 +10%"},
	6: {ID: 6, Name: "金属性加成二阶", PropertyID: 1, NeedLevel: 80, BonusSummary: "普攻 +20%、普攻减免 +20%"},
	7: {ID: 7, Name: "木属性加成二阶", PropertyID: 2, NeedLevel: 85, BonusSummary: "生命 +20%、普防 +20%"},
	8: {ID: 8, Name: "水属性加成二阶", PropertyID: 3, NeedLevel: 90, BonusSummary: "绝攻减免 +20%、绝防 +20%"},
	9: {ID: 9, Name: "火属性加成二阶", PropertyID: 4, NeedLevel: 95, BonusSummary: "法防 +20%、绝攻 +20%"},
	10: {ID: 10, Name: "土属性加成二阶", PropertyID: 5, NeedLevel: 100, BonusSummary: "先攻 +20%"},
}

var fiveElementsDiskMaxExp = map[[2]uint8]int32{
	{1, 1}: 60,
	{1, 2}: 210,
	{1, 3}: 450,
	{1, 4}: 810,
	{1, 5}: 1290,
	{2, 1}: 60,
	{2, 2}: 210,
	{2, 3}: 450,
	{2, 4}: 810,
	{2, 5}: 1290,
	{3, 1}: 60,
	{3, 2}: 210,
	{3, 3}: 450,
	{3, 4}: 810,
	{3, 5}: 1290,
	{4, 1}: 60,
	{4, 2}: 210,
	{4, 3}: 450,
	{4, 4}: 810,
	{4, 5}: 1290,
	{5, 1}: 60,
	{5, 2}: 210,
	{5, 3}: 450,
	{5, 4}: 810,
	{5, 5}: 1290,
}

var FiveElementsDiskSkillCatalog = map[int32]FiveElementsDiskSkillMeta{
	1: {ID: 1, Name: "绝技攻击", PropertyID: 1, Seq: 1, NeedPoint: 1},
	2: {ID: 2, Name: "生命", PropertyID: 1, Seq: 2, NeedPoint: 1},
	3: {ID: 3, Name: "绝技防御", PropertyID: 1, Seq: 3, NeedPoint: 1},
	4: {ID: 4, Name: "命中等级", PropertyID: 1, Seq: 4, NeedPoint: 1},
	5: {ID: 5, Name: "破击等级", PropertyID: 1, Seq: 5, NeedPoint: 1},
	6: {ID: 6, Name: "挡格等级", PropertyID: 1, Seq: 6, NeedPoint: 1},
	7: {ID: 7, Name: "个人先攻", PropertyID: 1, Seq: 7, NeedPoint: 1},
	8: {ID: 8, Name: "伤害加成", PropertyID: 1, Seq: 8, NeedPoint: 1},
	9: {ID: 9, Name: "气势需求", PropertyID: 1, Seq: 9, NeedPoint: 1},
	10: {ID: 10, Name: "反伤减免", PropertyID: 1, Seq: 10, NeedPoint: 1},
	11: {ID: 11, Name: "金戈铁马", PropertyID: 1, Seq: 11, NeedPoint: 2},
	12: {ID: 12, Name: "点石成金", PropertyID: 1, Seq: 12, NeedPoint: 2},
	13: {ID: 13, Name: "生命", PropertyID: 2, Seq: 1, NeedPoint: 1},
	14: {ID: 14, Name: "法术防御", PropertyID: 2, Seq: 2, NeedPoint: 1},
	15: {ID: 15, Name: "法术攻击", PropertyID: 2, Seq: 3, NeedPoint: 1},
	16: {ID: 16, Name: "挡格等级", PropertyID: 2, Seq: 4, NeedPoint: 1},
	17: {ID: 17, Name: "韧性等级", PropertyID: 2, Seq: 5, NeedPoint: 1},
	18: {ID: 18, Name: "守护等级", PropertyID: 2, Seq: 6, NeedPoint: 1},
	19: {ID: 19, Name: "个人先攻", PropertyID: 2, Seq: 7, NeedPoint: 1},
	20: {ID: 20, Name: "剩余气势", PropertyID: 2, Seq: 8, NeedPoint: 1},
	21: {ID: 21, Name: "气势需求", PropertyID: 2, Seq: 9, NeedPoint: 1},
	22: {ID: 22, Name: "额外恢复", PropertyID: 2, Seq: 10, NeedPoint: 1},
	23: {ID: 23, Name: "朽木生花", PropertyID: 2, Seq: 11, NeedPoint: 2},
	24: {ID: 24, Name: "连理之木", PropertyID: 2, Seq: 12, NeedPoint: 2},
	25: {ID: 25, Name: "绝技防御", PropertyID: 3, Seq: 1, NeedPoint: 1},
	26: {ID: 26, Name: "法术防御", PropertyID: 3, Seq: 2, NeedPoint: 1},
	27: {ID: 27, Name: "普通防御", PropertyID: 3, Seq: 3, NeedPoint: 1},
	28: {ID: 28, Name: "命中等级", PropertyID: 3, Seq: 4, NeedPoint: 1},
	29: {ID: 29, Name: "闪避等级", PropertyID: 3, Seq: 5, NeedPoint: 1},
	30: {ID: 30, Name: "韧性等级", PropertyID: 3, Seq: 6, NeedPoint: 1},
	31: {ID: 31, Name: "个人先攻", PropertyID: 3, Seq: 7, NeedPoint: 1},
	32: {ID: 32, Name: "伤害减免", PropertyID: 3, Seq: 8, NeedPoint: 1},
	33: {ID: 33, Name: "气势需求", PropertyID: 3, Seq: 9, NeedPoint: 1},
	34: {ID: 34, Name: "剩余气势", PropertyID: 3, Seq: 10, NeedPoint: 1},
	35: {ID: 35, Name: "流水行云", PropertyID: 3, Seq: 11, NeedPoint: 2},
	36: {ID: 36, Name: "蛟龙戏水", PropertyID: 3, Seq: 12, NeedPoint: 2},
	37: {ID: 37, Name: "普通攻击", PropertyID: 4, Seq: 1, NeedPoint: 1},
	38: {ID: 38, Name: "绝技攻击", PropertyID: 4, Seq: 2, NeedPoint: 1},
	39: {ID: 39, Name: "法术攻击", PropertyID: 4, Seq: 3, NeedPoint: 1},
	40: {ID: 40, Name: "破击等级", PropertyID: 4, Seq: 4, NeedPoint: 1},
	41: {ID: 41, Name: "暴击等级", PropertyID: 4, Seq: 5, NeedPoint: 1},
	42: {ID: 42, Name: "命中等级", PropertyID: 4, Seq: 6, NeedPoint: 1},
	43: {ID: 43, Name: "个人先攻", PropertyID: 4, Seq: 7, NeedPoint: 1},
	44: {ID: 44, Name: "绝对伤害", PropertyID: 4, Seq: 8, NeedPoint: 1},
	45: {ID: 45, Name: "气势需求", PropertyID: 4, Seq: 9, NeedPoint: 1},
	46: {ID: 46, Name: "必杀等级", PropertyID: 4, Seq: 10, NeedPoint: 1},
	47: {ID: 47, Name: "火树银花", PropertyID: 4, Seq: 11, NeedPoint: 2},
	48: {ID: 48, Name: "烽火连年", PropertyID: 4, Seq: 12, NeedPoint: 2},
	49: {ID: 49, Name: "法术攻击", PropertyID: 5, Seq: 1, NeedPoint: 1},
	50: {ID: 50, Name: "生命", PropertyID: 5, Seq: 2, NeedPoint: 1},
	51: {ID: 51, Name: "绝技防御", PropertyID: 5, Seq: 3, NeedPoint: 1},
	52: {ID: 52, Name: "闪避等级", PropertyID: 5, Seq: 4, NeedPoint: 1},
	53: {ID: 53, Name: "暴击等级", PropertyID: 5, Seq: 5, NeedPoint: 1},
	54: {ID: 54, Name: "守护等级", PropertyID: 5, Seq: 6, NeedPoint: 1},
	55: {ID: 55, Name: "个人先攻", PropertyID: 5, Seq: 7, NeedPoint: 1},
	56: {ID: 56, Name: "绝对减伤", PropertyID: 5, Seq: 8, NeedPoint: 1},
	57: {ID: 57, Name: "气势需求", PropertyID: 5, Seq: 9, NeedPoint: 1},
	58: {ID: 58, Name: "气势抑制", PropertyID: 5, Seq: 10, NeedPoint: 1},
	59: {ID: 59, Name: "土崩瓦解", PropertyID: 5, Seq: 11, NeedPoint: 2},
	60: {ID: 60, Name: "积土成山", PropertyID: 5, Seq: 12, NeedPoint: 2},
}

var fiveElementsDiskSkillDescs = map[[2]int32]string{
	{11, 1}: "副本战斗中，自身攻击敌方木属性单位时，可偷取其2%攻防加至己方全体,若目标为无属性也可触发，但数值减半。单次不超过自身属性的4%",
	{11, 2}: "副本战斗中，自身攻击敌方木属性单位时，可偷取其3%攻防加至己方全体,若目标为无属性也可触发，但数值减半。单次不超过自身属性的6%",
	{11, 3}: "副本战斗中，自身攻击敌方木属性单位时，可偷取其4%攻防加至己方全体,若目标为无属性也可触发，但数值减半。单次不超过自身属性的8%",
	{12, 1}: "副本战斗中，若自身与土属性的己方单位相邻，减免土属性己方单位受到的50%全部伤害",
	{12, 2}: "副本战斗中，若自身与土属性的己方单位相邻，减免土属性己方单位受到的65%全部伤害",
	{12, 3}: "副本战斗中，若自身与土属性的己方单位相邻，减免土属性己方单位受到的80%全部伤害",
	{23, 1}: "副本战斗中，自身阵亡时可必定复活一次",
	{23, 2}: "副本战斗中，自身阵亡时可必定复活一次，复活时双方阵上每有一个木属性单位便恢复己方全体20点气势",
	{23, 3}: "副本战斗中，自身阵亡时可必定复活一次，复活时双方阵上每有一个木属性单位便恢复己方全体40点气势",
	{24, 1}: "副本战斗中，自身每次释放战法可减少水属性的己方目标3点气势需求，最多可叠加10次",
	{24, 2}: "副本战斗中，自身每次释放战法可减少水属性的己方目标4点气势需求，最多可叠加10次",
	{24, 3}: "副本战斗中，自身每次释放战法可减少水属性的己方目标5点气势需求，最多可叠加10次",
	{35, 1}: "副本战斗中，单回合内水属性单位每出手过一次，下次水属性单位伤害提升20%，回合内可叠加，回合结束后重置",
	{35, 2}: "副本战斗中，单回合内水属性单位每出手过一次，下次水属性单位伤害提升20%，回合内可叠加，回合结束后重置，且若自身气势需求低于60，可额外进行一次连击",
	{35, 3}: "副本战斗中，单回合内水属性单位每出手过一次，下次水属性单位伤害提升30%，回合内可叠加，回合结束后重置，且若自身气势需求低于70，可额外进行一次连击",
	{36, 1}: "副本战斗中，单回合内自身攻击过的火属性敌方目标对己方单位造成伤害时，有30%概率抵御该次伤害（若目标为无属性也可触发，但概率减半）",
	{36, 2}: "副本战斗中，单回合内自身攻击过的火属性敌方目标对己方单位造成伤害时，有45%概率抵御该次伤害（若目标为无属性也可触发，但概率减半）",
	{36, 3}: "副本战斗中，单回合内自身攻击过的火属性敌方目标对己方单位造成伤害时，有60%概率抵御该次伤害（若目标为无属性也可触发，但概率减半）",
	{47, 1}: "副本战斗中，木属性角色可额外获得自身25%的攻击力",
	{47, 2}: "副本战斗中，木属性角色可额外获得自身35%的攻击力",
	{47, 3}: "副本战斗中，木属性角色可额外获得自身50%的攻击力",
	{48, 1}: "副本战斗中，攻击敌方金属性或无属性目标时可无视绝对防御效果",
	{48, 2}: "副本战斗中，攻击敌方金属性或无属性目标时可无视绝对防御效果并额外忽视其15%防御",
	{48, 3}: "副本战斗中，攻击敌方金属性或无属性目标时可无视绝对防御效果并额外忽视其30%防御",
	{59, 1}: "副本战斗中，自身离场时，混乱敌方全体木属性以外的单位一回合",
	{59, 2}: "副本战斗中，自身离场时，混乱敌方全体木属性以外的单位一回合并减少其15%生命上限",
	{59, 3}: "副本战斗中，自身离场时，混乱敌方全体木属性以外的单位一回合并减少其30%生命上限",
	{60, 1}: "副本战斗中，自身全属性提升双方场上土属性单位数量*10%",
	{60, 2}: "副本战斗中，自身全属性提升双方场上土属性单位数量*12%，当土属性单位数量大于3时自身免疫晕眩混乱封印绝技",
	{60, 3}: "副本战斗中，自身全属性提升双方场上土属性单位数量*15%，当土属性单位数量大于2时自身免疫晕眩混乱封印绝技",
}

var fiveElementsDiskSkillAdds = map[[2]int32]FiveElementsDiskSkillAdd{
	{1, 1}: {AttrName: "绝攻", Value: 2, IsPercent: true},
	{1, 2}: {AttrName: "绝攻", Value: 3, IsPercent: true},
	{1, 3}: {AttrName: "绝攻", Value: 5, IsPercent: true},
	{1, 4}: {AttrName: "绝攻", Value: 6, IsPercent: true},
	{1, 5}: {AttrName: "绝攻", Value: 8, IsPercent: true},
	{2, 1}: {AttrName: "生命", Value: 2, IsPercent: true},
	{2, 2}: {AttrName: "生命", Value: 3, IsPercent: true},
	{2, 3}: {AttrName: "生命", Value: 5, IsPercent: true},
	{2, 4}: {AttrName: "生命", Value: 6, IsPercent: true},
	{2, 5}: {AttrName: "生命", Value: 8, IsPercent: true},
	{3, 1}: {AttrName: "绝防", Value: 2, IsPercent: true},
	{3, 2}: {AttrName: "绝防", Value: 3, IsPercent: true},
	{3, 3}: {AttrName: "绝防", Value: 5, IsPercent: true},
	{3, 4}: {AttrName: "绝防", Value: 6, IsPercent: true},
	{3, 5}: {AttrName: "绝防", Value: 8, IsPercent: true},
	{4, 1}: {AttrName: "命中等级", Value: 1, IsPercent: true},
	{4, 2}: {AttrName: "命中等级", Value: 2, IsPercent: true},
	{4, 3}: {AttrName: "命中等级", Value: 3, IsPercent: true},
	{4, 4}: {AttrName: "命中等级", Value: 4, IsPercent: true},
	{4, 5}: {AttrName: "命中等级", Value: 5, IsPercent: true},
	{5, 1}: {AttrName: "破击等级", Value: 1, IsPercent: true},
	{5, 2}: {AttrName: "破击等级", Value: 2, IsPercent: true},
	{5, 3}: {AttrName: "破击等级", Value: 3, IsPercent: true},
	{5, 4}: {AttrName: "破击等级", Value: 4, IsPercent: true},
	{5, 5}: {AttrName: "破击等级", Value: 5, IsPercent: true},
	{6, 1}: {AttrName: "挡格等级", Value: 1, IsPercent: true},
	{6, 2}: {AttrName: "挡格等级", Value: 2, IsPercent: true},
	{6, 3}: {AttrName: "挡格等级", Value: 3, IsPercent: true},
	{6, 4}: {AttrName: "挡格等级", Value: 4, IsPercent: true},
	{6, 5}: {AttrName: "挡格等级", Value: 5, IsPercent: true},
	{7, 1}: {AttrName: "先攻值", Value: 1, IsPercent: true},
	{7, 2}: {AttrName: "先攻值", Value: 2, IsPercent: true},
	{7, 3}: {AttrName: "先攻值", Value: 3, IsPercent: true},
	{7, 4}: {AttrName: "先攻值", Value: 4, IsPercent: true},
	{7, 5}: {AttrName: "先攻值", Value: 5, IsPercent: true},
	{8, 1}: {AttrName: "伤害加成", Value: 5, IsPercent: true},
	{8, 2}: {AttrName: "伤害加成", Value: 10, IsPercent: true},
	{8, 3}: {AttrName: "伤害加成", Value: 15, IsPercent: true},
	{8, 4}: {AttrName: "伤害加成", Value: 20, IsPercent: true},
	{8, 5}: {AttrName: "伤害加成", Value: 25, IsPercent: true},
	{9, 1}: {AttrName: "气势需求", Value: -2, IsPercent: false},
	{9, 2}: {AttrName: "气势需求", Value: -4, IsPercent: false},
	{9, 3}: {AttrName: "气势需求", Value: -6, IsPercent: false},
	{9, 4}: {AttrName: "气势需求", Value: -8, IsPercent: false},
	{9, 5}: {AttrName: "气势需求", Value: -10, IsPercent: false},
	{10, 1}: {AttrName: "反伤减免", Value: 3, IsPercent: true},
	{10, 2}: {AttrName: "反伤减免", Value: 6, IsPercent: true},
	{10, 3}: {AttrName: "反伤减免", Value: 9, IsPercent: true},
	{10, 4}: {AttrName: "反伤减免", Value: 12, IsPercent: true},
	{10, 5}: {AttrName: "反伤减免", Value: 15, IsPercent: true},
	{13, 1}: {AttrName: "生命", Value: 2, IsPercent: true},
	{13, 2}: {AttrName: "生命", Value: 3, IsPercent: true},
	{13, 3}: {AttrName: "生命", Value: 5, IsPercent: true},
	{13, 4}: {AttrName: "生命", Value: 6, IsPercent: true},
	{13, 5}: {AttrName: "生命", Value: 8, IsPercent: true},
	{14, 1}: {AttrName: "法防", Value: 2, IsPercent: true},
	{14, 2}: {AttrName: "法防", Value: 3, IsPercent: true},
	{14, 3}: {AttrName: "法防", Value: 5, IsPercent: true},
	{14, 4}: {AttrName: "法防", Value: 6, IsPercent: true},
	{14, 5}: {AttrName: "法防", Value: 8, IsPercent: true},
	{15, 1}: {AttrName: "法攻", Value: 2, IsPercent: true},
	{15, 2}: {AttrName: "法攻", Value: 3, IsPercent: true},
	{15, 3}: {AttrName: "法攻", Value: 5, IsPercent: true},
	{15, 4}: {AttrName: "法攻", Value: 6, IsPercent: true},
	{15, 5}: {AttrName: "法攻", Value: 8, IsPercent: true},
	{16, 1}: {AttrName: "挡格等级", Value: 1, IsPercent: true},
	{16, 2}: {AttrName: "挡格等级", Value: 2, IsPercent: true},
	{16, 3}: {AttrName: "挡格等级", Value: 3, IsPercent: true},
	{16, 4}: {AttrName: "挡格等级", Value: 4, IsPercent: true},
	{16, 5}: {AttrName: "挡格等级", Value: 5, IsPercent: true},
	{17, 1}: {AttrName: "韧性等级", Value: 1, IsPercent: true},
	{17, 2}: {AttrName: "韧性等级", Value: 2, IsPercent: true},
	{17, 3}: {AttrName: "韧性等级", Value: 3, IsPercent: true},
	{17, 4}: {AttrName: "韧性等级", Value: 4, IsPercent: true},
	{17, 5}: {AttrName: "韧性等级", Value: 5, IsPercent: true},
	{18, 1}: {AttrName: "守护等级", Value: 1, IsPercent: true},
	{18, 2}: {AttrName: "守护等级", Value: 2, IsPercent: true},
	{18, 3}: {AttrName: "守护等级", Value: 3, IsPercent: true},
	{18, 4}: {AttrName: "守护等级", Value: 4, IsPercent: true},
	{18, 5}: {AttrName: "守护等级", Value: 5, IsPercent: true},
	{19, 1}: {AttrName: "先攻值", Value: 1, IsPercent: true},
	{19, 2}: {AttrName: "先攻值", Value: 2, IsPercent: true},
	{19, 3}: {AttrName: "先攻值", Value: 3, IsPercent: true},
	{19, 4}: {AttrName: "先攻值", Value: 4, IsPercent: true},
	{19, 5}: {AttrName: "先攻值", Value: 5, IsPercent: true},
	{20, 1}: {AttrName: "剩余气势", Value: 2, IsPercent: false},
	{20, 2}: {AttrName: "剩余气势", Value: 4, IsPercent: false},
	{20, 3}: {AttrName: "剩余气势", Value: 6, IsPercent: false},
	{20, 4}: {AttrName: "剩余气势", Value: 8, IsPercent: false},
	{20, 5}: {AttrName: "剩余气势", Value: 10, IsPercent: false},
	{21, 1}: {AttrName: "气势需求", Value: -2, IsPercent: false},
	{21, 2}: {AttrName: "气势需求", Value: -4, IsPercent: false},
	{21, 3}: {AttrName: "气势需求", Value: -6, IsPercent: false},
	{21, 4}: {AttrName: "气势需求", Value: -8, IsPercent: false},
	{21, 5}: {AttrName: "气势需求", Value: -10, IsPercent: false},
	{22, 1}: {AttrName: "额外生命恢复", Value: 2, IsPercent: true},
	{22, 2}: {AttrName: "额外生命恢复", Value: 4, IsPercent: true},
	{22, 3}: {AttrName: "额外生命恢复", Value: 6, IsPercent: true},
	{22, 4}: {AttrName: "额外生命恢复", Value: 8, IsPercent: true},
	{22, 5}: {AttrName: "额外生命恢复", Value: 10, IsPercent: true},
	{25, 1}: {AttrName: "绝防", Value: 2, IsPercent: true},
	{25, 2}: {AttrName: "绝防", Value: 3, IsPercent: true},
	{25, 3}: {AttrName: "绝防", Value: 5, IsPercent: true},
	{25, 4}: {AttrName: "绝防", Value: 6, IsPercent: true},
	{25, 5}: {AttrName: "绝防", Value: 8, IsPercent: true},
	{26, 1}: {AttrName: "法防", Value: 2, IsPercent: true},
	{26, 2}: {AttrName: "法防", Value: 3, IsPercent: true},
	{26, 3}: {AttrName: "法防", Value: 5, IsPercent: true},
	{26, 4}: {AttrName: "法防", Value: 6, IsPercent: true},
	{26, 5}: {AttrName: "法防", Value: 8, IsPercent: true},
	{27, 1}: {AttrName: "普防", Value: 2, IsPercent: true},
	{27, 2}: {AttrName: "普防", Value: 3, IsPercent: true},
	{27, 3}: {AttrName: "普防", Value: 5, IsPercent: true},
	{27, 4}: {AttrName: "普防", Value: 6, IsPercent: true},
	{27, 5}: {AttrName: "普防", Value: 8, IsPercent: true},
	{28, 1}: {AttrName: "命中等级", Value: 1, IsPercent: true},
	{28, 2}: {AttrName: "命中等级", Value: 2, IsPercent: true},
	{28, 3}: {AttrName: "命中等级", Value: 3, IsPercent: true},
	{28, 4}: {AttrName: "命中等级", Value: 4, IsPercent: true},
	{28, 5}: {AttrName: "命中等级", Value: 5, IsPercent: true},
	{29, 1}: {AttrName: "闪避等级", Value: 1, IsPercent: true},
	{29, 2}: {AttrName: "闪避等级", Value: 2, IsPercent: true},
	{29, 3}: {AttrName: "闪避等级", Value: 3, IsPercent: true},
	{29, 4}: {AttrName: "闪避等级", Value: 4, IsPercent: true},
	{29, 5}: {AttrName: "闪避等级", Value: 5, IsPercent: true},
	{30, 1}: {AttrName: "韧性等级", Value: 1, IsPercent: true},
	{30, 2}: {AttrName: "韧性等级", Value: 2, IsPercent: true},
	{30, 3}: {AttrName: "韧性等级", Value: 3, IsPercent: true},
	{30, 4}: {AttrName: "韧性等级", Value: 4, IsPercent: true},
	{30, 5}: {AttrName: "韧性等级", Value: 5, IsPercent: true},
	{31, 1}: {AttrName: "先攻值", Value: 1, IsPercent: true},
	{31, 2}: {AttrName: "先攻值", Value: 2, IsPercent: true},
	{31, 3}: {AttrName: "先攻值", Value: 3, IsPercent: true},
	{31, 4}: {AttrName: "先攻值", Value: 4, IsPercent: true},
	{31, 5}: {AttrName: "先攻值", Value: 5, IsPercent: true},
	{32, 1}: {AttrName: "伤害减免", Value: 5, IsPercent: true},
	{32, 2}: {AttrName: "伤害减免", Value: 10, IsPercent: true},
	{32, 3}: {AttrName: "伤害减免", Value: 15, IsPercent: true},
	{32, 4}: {AttrName: "伤害减免", Value: 20, IsPercent: true},
	{32, 5}: {AttrName: "伤害减免", Value: 25, IsPercent: true},
	{33, 1}: {AttrName: "气势需求", Value: -2, IsPercent: false},
	{33, 2}: {AttrName: "气势需求", Value: -4, IsPercent: false},
	{33, 3}: {AttrName: "气势需求", Value: -6, IsPercent: false},
	{33, 4}: {AttrName: "气势需求", Value: -8, IsPercent: false},
	{33, 5}: {AttrName: "气势需求", Value: -10, IsPercent: false},
	{34, 1}: {AttrName: "剩余气势", Value: 2, IsPercent: false},
	{34, 2}: {AttrName: "剩余气势", Value: 4, IsPercent: false},
	{34, 3}: {AttrName: "剩余气势", Value: 6, IsPercent: false},
	{34, 4}: {AttrName: "剩余气势", Value: 8, IsPercent: false},
	{34, 5}: {AttrName: "剩余气势", Value: 10, IsPercent: false},
	{37, 1}: {AttrName: "普攻", Value: 2, IsPercent: true},
	{37, 2}: {AttrName: "普攻", Value: 3, IsPercent: true},
	{37, 3}: {AttrName: "普攻", Value: 5, IsPercent: true},
	{37, 4}: {AttrName: "普攻", Value: 6, IsPercent: true},
	{37, 5}: {AttrName: "普攻", Value: 8, IsPercent: true},
	{38, 1}: {AttrName: "绝攻", Value: 2, IsPercent: true},
	{38, 2}: {AttrName: "绝攻", Value: 3, IsPercent: true},
	{38, 3}: {AttrName: "绝攻", Value: 5, IsPercent: true},
	{38, 4}: {AttrName: "绝攻", Value: 6, IsPercent: true},
	{38, 5}: {AttrName: "绝攻", Value: 8, IsPercent: true},
	{39, 1}: {AttrName: "法攻", Value: 2, IsPercent: true},
	{39, 2}: {AttrName: "法攻", Value: 3, IsPercent: true},
	{39, 3}: {AttrName: "法攻", Value: 5, IsPercent: true},
	{39, 4}: {AttrName: "法攻", Value: 6, IsPercent: true},
	{39, 5}: {AttrName: "法攻", Value: 8, IsPercent: true},
	{40, 1}: {AttrName: "破击等级", Value: 1, IsPercent: true},
	{40, 2}: {AttrName: "破击等级", Value: 2, IsPercent: true},
	{40, 3}: {AttrName: "破击等级", Value: 3, IsPercent: true},
	{40, 4}: {AttrName: "破击等级", Value: 4, IsPercent: true},
	{40, 5}: {AttrName: "破击等级", Value: 5, IsPercent: true},
	{41, 1}: {AttrName: "暴击等级", Value: 1, IsPercent: true},
	{41, 2}: {AttrName: "暴击等级", Value: 2, IsPercent: true},
	{41, 3}: {AttrName: "暴击等级", Value: 3, IsPercent: true},
	{41, 4}: {AttrName: "暴击等级", Value: 4, IsPercent: true},
	{41, 5}: {AttrName: "暴击等级", Value: 5, IsPercent: true},
	{42, 1}: {AttrName: "命中等级", Value: 1, IsPercent: true},
	{42, 2}: {AttrName: "命中等级", Value: 2, IsPercent: true},
	{42, 3}: {AttrName: "命中等级", Value: 3, IsPercent: true},
	{42, 4}: {AttrName: "命中等级", Value: 4, IsPercent: true},
	{42, 5}: {AttrName: "命中等级", Value: 5, IsPercent: true},
	{43, 1}: {AttrName: "先攻值", Value: 1, IsPercent: true},
	{43, 2}: {AttrName: "先攻值", Value: 2, IsPercent: true},
	{43, 3}: {AttrName: "先攻值", Value: 3, IsPercent: true},
	{43, 4}: {AttrName: "先攻值", Value: 4, IsPercent: true},
	{43, 5}: {AttrName: "先攻值", Value: 5, IsPercent: true},
	{44, 1}: {AttrName: "绝对伤害", Value: 50000, IsPercent: false},
	{44, 2}: {AttrName: "绝对伤害", Value: 100000, IsPercent: false},
	{44, 3}: {AttrName: "绝对伤害", Value: 150000, IsPercent: false},
	{44, 4}: {AttrName: "绝对伤害", Value: 200000, IsPercent: false},
	{44, 5}: {AttrName: "绝对伤害", Value: 250000, IsPercent: false},
	{45, 1}: {AttrName: "气势需求", Value: -2, IsPercent: false},
	{45, 2}: {AttrName: "气势需求", Value: -4, IsPercent: false},
	{45, 3}: {AttrName: "气势需求", Value: -6, IsPercent: false},
	{45, 4}: {AttrName: "气势需求", Value: -8, IsPercent: false},
	{45, 5}: {AttrName: "气势需求", Value: -10, IsPercent: false},
	{46, 1}: {AttrName: "必杀等级", Value: 1, IsPercent: true},
	{46, 2}: {AttrName: "必杀等级", Value: 2, IsPercent: true},
	{46, 3}: {AttrName: "必杀等级", Value: 3, IsPercent: true},
	{46, 4}: {AttrName: "必杀等级", Value: 4, IsPercent: true},
	{46, 5}: {AttrName: "必杀等级", Value: 5, IsPercent: true},
	{49, 1}: {AttrName: "法攻", Value: 2, IsPercent: true},
	{49, 2}: {AttrName: "法攻", Value: 3, IsPercent: true},
	{49, 3}: {AttrName: "法攻", Value: 5, IsPercent: true},
	{49, 4}: {AttrName: "法攻", Value: 6, IsPercent: true},
	{49, 5}: {AttrName: "法攻", Value: 8, IsPercent: true},
	{50, 1}: {AttrName: "生命", Value: 2, IsPercent: true},
	{50, 2}: {AttrName: "生命", Value: 3, IsPercent: true},
	{50, 3}: {AttrName: "生命", Value: 5, IsPercent: true},
	{50, 4}: {AttrName: "生命", Value: 6, IsPercent: true},
	{50, 5}: {AttrName: "生命", Value: 8, IsPercent: true},
	{51, 1}: {AttrName: "绝防", Value: 2, IsPercent: true},
	{51, 2}: {AttrName: "绝防", Value: 3, IsPercent: true},
	{51, 3}: {AttrName: "绝防", Value: 5, IsPercent: true},
	{51, 4}: {AttrName: "绝防", Value: 6, IsPercent: true},
	{51, 5}: {AttrName: "绝防", Value: 8, IsPercent: true},
	{52, 1}: {AttrName: "闪避等级", Value: 1, IsPercent: true},
	{52, 2}: {AttrName: "闪避等级", Value: 2, IsPercent: true},
	{52, 3}: {AttrName: "闪避等级", Value: 3, IsPercent: true},
	{52, 4}: {AttrName: "闪避等级", Value: 4, IsPercent: true},
	{52, 5}: {AttrName: "闪避等级", Value: 5, IsPercent: true},
	{53, 1}: {AttrName: "暴击等级", Value: 1, IsPercent: true},
	{53, 2}: {AttrName: "暴击等级", Value: 2, IsPercent: true},
	{53, 3}: {AttrName: "暴击等级", Value: 3, IsPercent: true},
	{53, 4}: {AttrName: "暴击等级", Value: 4, IsPercent: true},
	{53, 5}: {AttrName: "暴击等级", Value: 5, IsPercent: true},
	{54, 1}: {AttrName: "守护等级", Value: 1, IsPercent: true},
	{54, 2}: {AttrName: "守护等级", Value: 2, IsPercent: true},
	{54, 3}: {AttrName: "守护等级", Value: 3, IsPercent: true},
	{54, 4}: {AttrName: "守护等级", Value: 4, IsPercent: true},
	{54, 5}: {AttrName: "守护等级", Value: 5, IsPercent: true},
	{55, 1}: {AttrName: "先攻值", Value: 1, IsPercent: true},
	{55, 2}: {AttrName: "先攻值", Value: 2, IsPercent: true},
	{55, 3}: {AttrName: "先攻值", Value: 3, IsPercent: true},
	{55, 4}: {AttrName: "先攻值", Value: 4, IsPercent: true},
	{55, 5}: {AttrName: "先攻值", Value: 5, IsPercent: true},
	{56, 1}: {AttrName: "绝对减伤", Value: 50000, IsPercent: false},
	{56, 2}: {AttrName: "绝对减伤", Value: 100000, IsPercent: false},
	{56, 3}: {AttrName: "绝对减伤", Value: 150000, IsPercent: false},
	{56, 4}: {AttrName: "绝对减伤", Value: 200000, IsPercent: false},
	{56, 5}: {AttrName: "绝对减伤", Value: 250000, IsPercent: false},
	{57, 1}: {AttrName: "气势需求", Value: -2, IsPercent: false},
	{57, 2}: {AttrName: "气势需求", Value: -4, IsPercent: false},
	{57, 3}: {AttrName: "气势需求", Value: -6, IsPercent: false},
	{57, 4}: {AttrName: "气势需求", Value: -8, IsPercent: false},
	{57, 5}: {AttrName: "气势需求", Value: -10, IsPercent: false},
	{58, 1}: {AttrName: "气势抑制", Value: 1, IsPercent: false},
	{58, 2}: {AttrName: "气势抑制", Value: 2, IsPercent: false},
	{58, 3}: {AttrName: "气势抑制", Value: 3, IsPercent: false},
	{58, 4}: {AttrName: "气势抑制", Value: 4, IsPercent: false},
	{58, 5}: {AttrName: "气势抑制", Value: 5, IsPercent: false},
}

// FiveElementsDiskNextLevelNeedExp 按官方 FiveElementsDiskData.main_panel_info 计算提升至下一级还需经验：
// off_next_level_exp = max_exp(level+1) - now_exp（满级返回 0）。
func FiveElementsDiskNextLevelNeedExp(propertyID, diskLevel, maxLevel uint8, nowExp int32) (needTotal int32, remaining int32, isFull bool) {
	if maxLevel > 0 && diskLevel >= maxLevel {
		return nowExp, 0, true
	}
	nextMax := fiveElementsDiskMaxExp[[2]uint8{propertyID, diskLevel + 1}]
	if nextMax <= 0 {
		return nowExp, 0, true
	}
	rem := nextMax - nowExp
	if rem < 0 {
		rem = 0
	}
	return nextMax, rem, false
}

// FormatFiveElementsDiskSkillEffect 返回五行圆盘潜能技能在指定等级的效果文本。
func FormatFiveElementsDiskSkillEffect(skillID int32, skillLevel uint8) (label string, desc string) {
	meta, ok := FiveElementsDiskSkillCatalog[skillID]
	name := fmt.Sprintf("潜能#%d", skillID)
	if ok {
		name = meta.Name
	}
	lv := int32(skillLevel)
	if lv <= 0 {
		lv = 1
	}
	if add, okA := fiveElementsDiskSkillAdds[[2]int32{skillID, lv}]; okA {
		sign := "+"
		if add.Value < 0 {
			sign = ""
		}
		unit := ""
		if add.IsPercent {
			unit = "%"
		}
		return fmt.Sprintf("%s %s%d%s", add.AttrName, sign, add.Value, unit), fmt.Sprintf("%s Lv.%d：%s %s%d%s", name, skillLevel, add.AttrName, sign, add.Value, unit)
	}
	d := fiveElementsDiskSkillDescs[[2]int32{skillID, lv}]
	return fmt.Sprintf("%s Lv.%d", name, skillLevel), d
}
