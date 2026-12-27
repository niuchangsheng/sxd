package protocol

import (
	"fmt"
	"math"
	"sort"
)

// 结缘（232/0 Mod_LinkFate_Base）官方静态表，提取自 Main.swf LinkFateTypeData / link_fate.swf。

const (
	LinkFateDishFuXi     int8 = 1 // 伏羲仙缘
	LinkFateDishNvWa     int8 = 2 // 女娲仙缘
	LinkFateDishShenNong int8 = 3 // 神农仙缘
	LinkFateDishXuanYuan int8 = 5 // 轩辕仙缘（主角特有）

	LinkFateSupernaturalQiangLi int16 = 23 // 强力（单个缘石自身属性 +10%）
	LinkFateSupernaturalJiLi    int16 = 34 // 激励（本仙缘所有缘石属性 +2%，可叠加）
)

type LinkFateSkillMeta struct {
	ID              int16
	Sign            string
	Name            string
	ConditionDesc   string
	Description     string
	DishID          int8 // 1/2/3/5=结缘技能, 4=缘石技能
	NeedStoneNumber int
	NeedStoneLevel  int
	AdvancedLevel   int16 // 0=一阶, 10=二阶
}

var linkFateSkillList = []LinkFateSkillMeta{
	{ID: 1, Sign: "QiHe1", Name: "气合1级", ConditionDesc: "装备5个5级缘石", Description: "阵上双方气势同时达到120时可获得免疫降气势效果", DishID: 3, NeedStoneNumber: 5, NeedStoneLevel: 5, AdvancedLevel: 0},
	{ID: 2, Sign: "QiHe2", Name: "气合2级", ConditionDesc: "装备5个10级缘石", Description: "阵上双方气势同时达到110时可获得免疫降气势效果", DishID: 3, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 0},
	{ID: 3, Sign: "QiHe3", Name: "气合3级", ConditionDesc: "装备5个15级缘石", Description: "阵上双方气势同时达到100时可获得免疫降气势效果", DishID: 3, NeedStoneNumber: 5, NeedStoneLevel: 15, AdvancedLevel: 0},
	{ID: 4, Sign: "WanGe1", Name: "挽歌1级", ConditionDesc: "装备5个5级缘石", Description: "阵亡时为结缘对象恢复自身的30%最大血量和2神甲", DishID: 2, NeedStoneNumber: 5, NeedStoneLevel: 5, AdvancedLevel: 0},
	{ID: 5, Sign: "WanGe2", Name: "挽歌2级", ConditionDesc: "装备5个10级缘石", Description: "阵亡时为结缘对象恢复自身的50%最大血量和3神甲", DishID: 2, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 0},
	{ID: 6, Sign: "WanGe3", Name: "挽歌3级", ConditionDesc: "装备5个15级缘石", Description: "阵亡时为结缘对象恢复自身的70%最大血量和5神甲", DishID: 2, NeedStoneNumber: 5, NeedStoneLevel: 15, AdvancedLevel: 0},
	{ID: 7, Sign: "ShunSha1", Name: "瞬杀1级", ConditionDesc: "装备5个5级缘石", Description: "替补上阵时若结缘对象存活，替补首次攻击可造成1.5倍伤害", DishID: 1, NeedStoneNumber: 5, NeedStoneLevel: 5, AdvancedLevel: 0},
	{ID: 8, Sign: "ShunSha2", Name: "瞬杀2级", ConditionDesc: "装备5个10级缘石", Description: "替补上阵时若结缘对象存活，替补首次攻击可造成1.7倍伤害", DishID: 1, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 0},
	{ID: 9, Sign: "ShunSha3", Name: "瞬杀3级", ConditionDesc: "装备5个15级缘石", Description: "替补上阵时若结缘对象存活，替补首次攻击可造成2倍伤害", DishID: 1, NeedStoneNumber: 5, NeedStoneLevel: 15, AdvancedLevel: 0},
	{ID: 17, Sign: "JinShen", Name: "金身", ConditionDesc: "", Description: "增加3点初始神甲", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 18, Sign: "BaiZhan", Name: "百战", ConditionDesc: "", Description: "增加500先攻", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 19, Sign: "DouHun", Name: "斗魂", ConditionDesc: "", Description: "提升5%最终伤害", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 20, Sign: "JianRen", Name: "坚韧", ConditionDesc: "", Description: "提升5%伤害减免", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 21, Sign: "YaZhi", Name: "压制", ConditionDesc: "", Description: "对副本怪物额外造成20%伤害", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 22, Sign: "ShengJi", Name: "充沛", ConditionDesc: "", Description: "每次吞噬缘石可额外获得10%经验", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 23, Sign: "ShuXing", Name: "强力", ConditionDesc: "", Description: "提升10%单个缘石自身属性", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 0},
	{ID: 24, Sign: "YuanZhu1", Name: "力盾1级", ConditionDesc: "装备5个10级缘石", Description: "若替补与结缘伙伴同时处于战场上，两者增加20%的免伤", DishID: 1, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 10},
	{ID: 25, Sign: "YuanZhu2", Name: "力盾2级", ConditionDesc: "装备5个20级缘石", Description: "若替补与结缘伙伴同时处于战场上，两者增加30%的免伤", DishID: 1, NeedStoneNumber: 5, NeedStoneLevel: 20, AdvancedLevel: 10},
	{ID: 26, Sign: "YuanZhu3", Name: "力盾3级", ConditionDesc: "装备5个30级缘石", Description: "若替补与结缘伙伴同时处于战场上，两者增加40%的免伤", DishID: 1, NeedStoneNumber: 5, NeedStoneLevel: 30, AdvancedLevel: 10},
	{ID: 27, Sign: "GuiLing1", Name: "归灵1级", ConditionDesc: "装备5个10级缘石", Description: "10%血复活较后阵亡的一个结缘角色", DishID: 2, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 10},
	{ID: 28, Sign: "GuiLing2", Name: "归灵2级", ConditionDesc: "装备5个20级缘石", Description: "30%血复活较后阵亡的一个结缘角色", DishID: 2, NeedStoneNumber: 5, NeedStoneLevel: 20, AdvancedLevel: 10},
	{ID: 29, Sign: "GuiLing3", Name: "归灵3级", ConditionDesc: "装备5个30级缘石", Description: "50%血复活较后阵亡的一个结缘角色", DishID: 2, NeedStoneNumber: 5, NeedStoneLevel: 30, AdvancedLevel: 10},
	{ID: 30, Sign: "LianJie1", Name: "血链1级", ConditionDesc: "装备5个10级缘石", Description: "一方受到伤害时，另一方可恢复伤害值20%的血量", DishID: 3, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 10},
	{ID: 31, Sign: "LianJie2", Name: "血链2级", ConditionDesc: "装备5个20级缘石", Description: "一方受到伤害时，另一方可恢复伤害值25%的血量", DishID: 3, NeedStoneNumber: 5, NeedStoneLevel: 20, AdvancedLevel: 10},
	{ID: 32, Sign: "LianJie3", Name: "血链3级", ConditionDesc: "装备5个30级缘石", Description: "一方受到伤害时，另一方可恢复伤害值30%的血量", DishID: 3, NeedStoneNumber: 5, NeedStoneLevel: 30, AdvancedLevel: 10},
	{ID: 33, Sign: "ChuanTou", Name: "穿透", ConditionDesc: "", Description: "对副本怪物额外忽视15%神甲效果", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 10},
	{ID: 34, Sign: "JiLi", Name: "激励", ConditionDesc: "", Description: "提升本仙缘所有石头2%属性（可叠加）", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 10},
	{ID: 35, Sign: "QuanNeng", Name: "全能", ConditionDesc: "", Description: "增加1%自身全属性", DishID: 4, NeedStoneNumber: 0, NeedStoneLevel: 0, AdvancedLevel: 10},
	{ID: 36, Sign: "NiRen1", Name: "逆刃1级", ConditionDesc: "装备5个5级缘石", Description: "若角色阵亡，另一名角色下次出手时增加阵亡角色20%攻击力，并有10%概率降低一名攻击目标血量至1（可重复触发）", DishID: 5, NeedStoneNumber: 5, NeedStoneLevel: 5, AdvancedLevel: 0},
	{ID: 37, Sign: "NiRen2", Name: "逆刃2级", ConditionDesc: "装备5个10级缘石", Description: "若角色阵亡，另一名角色下次出手时增加阵亡角色25%攻击力，并有20%概率降低一名攻击目标血量至1（可重复触发）", DishID: 5, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 0},
	{ID: 38, Sign: "NiRen3", Name: "逆刃3级", ConditionDesc: "装备5个15级缘石", Description: "若角色阵亡，另一名角色下次出手时增加阵亡角色30%攻击力，并有30%概率降低一名攻击目标血量至1（可重复触发）", DishID: 5, NeedStoneNumber: 5, NeedStoneLevel: 15, AdvancedLevel: 0},
	{ID: 39, Sign: "XueJi1", Name: "血祭1级", ConditionDesc: "装备5个10级缘石", Description: "当结缘伙伴同时在场时，释放绝技时可额外附加结缘伙伴损失血量的20%的绝对伤害，伤害由被攻击目标平分", DishID: 5, NeedStoneNumber: 5, NeedStoneLevel: 10, AdvancedLevel: 10},
	{ID: 40, Sign: "XueJi2", Name: "血祭2级", ConditionDesc: "装备5个20级缘石", Description: "当结缘伙伴同时在场时，释放绝技时可额外附加结缘伙伴损失血量的30%的绝对伤害，伤害由被攻击目标平分", DishID: 5, NeedStoneNumber: 5, NeedStoneLevel: 20, AdvancedLevel: 10},
	{ID: 41, Sign: "XueJi3", Name: "血祭3级", ConditionDesc: "装备5个30级缘石", Description: "当结缘伙伴同时在场时，释放绝技时可额外附加结缘伙伴损失血量的40%的绝对伤害，伤害由被攻击目标平分", DishID: 5, NeedStoneNumber: 5, NeedStoneLevel: 30, AdvancedLevel: 10},
}

var linkFateSkillByID = func() map[int16]LinkFateSkillMeta {
	m := make(map[int16]LinkFateSkillMeta, len(linkFateSkillList))
	for _, it := range linkFateSkillList {
		m[it.ID] = it
	}
	return m
}()

func LinkFateDishName(dishID int8) string {
	switch dishID {
	case LinkFateDishFuXi:
		return "伏羲仙缘"
	case LinkFateDishNvWa:
		return "女娲仙缘"
	case LinkFateDishShenNong:
		return "神农仙缘"
	case LinkFateDishXuanYuan:
		return "轩辕仙缘"
	default:
		return fmt.Sprintf("仙缘 #%d", dishID)
	}
}

func LinkFateSlotName(idx int) string {
	switch idx {
	case 0:
		return "生缘格"
	case 1:
		return "尘缘格"
	case 2:
		return "情缘格"
	case 3:
		return "宿缘格"
	case 4:
		return "心缘格"
	default:
		return fmt.Sprintf("缘石格 %d", idx+1)
	}
}

func LookupLinkFateSkill(id int16) (LinkFateSkillMeta, bool) {
	m, ok := linkFateSkillByID[id]
	return m, ok
}

// LinkFateMutualSkillsForDish 返回指定仙缘盘在指定进阶档（0=一阶 / 10=二阶）下的结缘技能列表（按 need_stone_level 降序）。
func LinkFateMutualSkillsForDish(dishID int8, advLevel int16) []LinkFateSkillMeta {
	var out []LinkFateSkillMeta
	for _, it := range linkFateSkillList {
		if it.DishID == dishID && it.AdvancedLevel == advLevel {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].NeedStoneLevel > out[j].NeedStoneLevel
	})
	return out
}

// LinkFateAttrPair 表示一项已计算的整数属性。
type LinkFateAttrPair struct {
	Label string
	Value int64
}

func (s LinkFateStone) rawAttrs() []struct {
	label string
	val   float64
} {
	return []struct {
		label string
		val   float64
	}{
		{"生命", float64(s.Health) * 0.01},
		{"普攻", float64(s.Attack) * 0.01},
		{"普防", float64(s.Defense) * 0.01},
		{"绝攻", float64(s.StuntAttack) * 0.01},
		{"绝防", float64(s.StuntDefense) * 0.01},
		{"法攻", float64(s.MagicAttack) * 0.01},
		{"法防", float64(s.MagicDefense) * 0.01},
		{"命中", float64(s.Hit) * 0.1},
		{"挡格", float64(s.Block) * 0.1},
		{"闪避", float64(s.Dodge) * 0.1},
		{"暴击", float64(s.Critical) * 0.1},
		{"破击", float64(s.BreakBlock) * 0.1},
		{"韧性", float64(s.BreakCritical) * 0.1},
		{"必杀", float64(s.Kill) * 0.1},
		{"守护", float64(s.Protect) * 0.1},
	}
}

// CalcLinkFateJiLiAddon 计算本仙缘盘总「激励」加成（所有装备缘石 + 进阶永久缘石，每颗 +2%）。
func CalcLinkFateJiLiAddon(dish LinkFateDish) float64 {
	cnt := 0
	for _, s := range dish.EquipStones {
		if s.PlayerStoneID > 0 && s.SupernaturalID == LinkFateSupernaturalJiLi {
			cnt++
		}
	}
	for _, s := range dish.AdvancedStones {
		if s.SupernaturalID == LinkFateSupernaturalJiLi {
			cnt++
		}
	}
	return float64(cnt) * 0.02
}

// CalcLinkFateStoneAttrs 计算单颗缘石（含强力 + 激励）的非零属性列表。
func CalcLinkFateStoneAttrs(s LinkFateStone, jiliAddon float64) []LinkFateAttrPair {
	addon := jiliAddon
	if s.SupernaturalID == LinkFateSupernaturalQiangLi {
		addon += 0.10
	}
	var out []LinkFateAttrPair
	for _, a := range s.rawAttrs() {
		if a.val <= 0 {
			continue
		}
		v := int64(math.Floor(a.val*(1.0+addon) + 1e-9))
		if v > 0 {
			out = append(out, LinkFateAttrPair{Label: a.label, Value: v})
		}
	}
	return out
}

// CalcLinkFateDishTotalAttrs 按官方 McLinkFate.updateSupernatural + LinkFateUtil.curAdvancedProperty 精确计算仙缘盘 15 项合计非零属性。
func CalcLinkFateDishTotalAttrs(dish LinkFateDish) []LinkFateAttrPair {
	jili := CalcLinkFateJiLiAddon(dish)
	labels := []string{"生命", "普攻", "普防", "绝攻", "绝防", "法攻", "法防", "命中", "挡格", "闪避", "暴击", "破击", "韧性", "必杀", "守护"}
	equipSum := make([]float64, len(labels))
	advSum := make([]float64, len(labels))

	for _, s := range dish.EquipStones {
		if s.PlayerStoneID <= 0 {
			continue
		}
		addon := jili
		if s.SupernaturalID == LinkFateSupernaturalQiangLi {
			addon += 0.10
		}
		for i, a := range s.rawAttrs() {
			if a.val > 0 {
				equipSum[i] += a.val * (1.0 + addon)
			}
		}
	}
	for _, s := range dish.AdvancedStones {
		addon := jili
		if s.SupernaturalID == LinkFateSupernaturalQiangLi {
			addon += 0.10
		}
		for i, a := range s.rawAttrs() {
			if a.val > 0 {
				advSum[i] += math.Floor(a.val*(1.0+addon) + 1e-9)
			}
		}
	}

	var out []LinkFateAttrPair
	for i, lbl := range labels {
		tot := int64(math.Floor(equipSum[i] + advSum[i] + 1e-9))
		if tot > 0 {
			out = append(out, LinkFateAttrPair{Label: lbl, Value: tot})
		}
	}
	return out
}

// ResolveLinkFateActiveMutual 计算仙缘盘当前启用的结缘技能（按 McDish.updateMutual 规则）。
// 返回：(已激活的技能, 是否激活, 下一级/最低档提示技能)。
func ResolveLinkFateActiveMutual(dish LinkFateDish) (active LinkFateSkillMeta, ok bool, fallback LinkFateSkillMeta) {
	tiers := LinkFateMutualSkillsForDish(dish.DishID, dish.AdvancedLevel)
	if len(tiers) == 0 {
		return LinkFateSkillMeta{}, false, LinkFateSkillMeta{}
	}
	fallback = tiers[len(tiers)-1]
	// 若已进阶（advanced_flag > 0）且当前切回较低阶（advanced_level < advanced_flag），永久满级激活
	if dish.AdvancedLevel < dish.AdvancedFlag {
		return tiers[0], true, fallback
	}
	for _, tier := range tiers {
		cnt := 0
		for _, s := range dish.EquipStones {
			if s.PlayerStoneID > 0 && int(s.Level) >= tier.NeedStoneLevel {
				cnt++
			}
		}
		if cnt >= tier.NeedStoneNumber {
			return tier, true, fallback
		}
	}
	return LinkFateSkillMeta{}, false, fallback
}
