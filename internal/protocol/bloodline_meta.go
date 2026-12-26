// Code generated from official Main.swf, blood_line.swf & templet.swf static tables.
package protocol

import "math"

// BloodlineTwoStageMeta 描述血脉二段变身 1~5 阶官方属性（BloodLineTypeData.TwoStageList）。
type BloodlineTwoStageMeta struct {
	Stage          int32
	StageLabel     string // 一阶..五阶
	TransformProb  int    // 二次变身触发概率 (%)
	HurtBonusPct   int    // 变身伤害加成 (%)
	AttrAddonPct   int    // 血脉属性加成 (%)
	AttackBonusPct int    // 变身攻击加成 (%)
}

// BloodlineTwoStageSkillMeta 描述二段变身技能（templet.swf RoleStuntData 443..452）。
type BloodlineTwoStageSkillMeta struct {
	ID   int32
	Name string
	Desc string
}

// BloodlineMainRoleBuff 描述主角血脉等级提供的全队四象百分比加成（BloodLineController.getMainRoleBuff）。
type BloodlineMainRoleBuff struct {
	QingLongPct int // 0 / 10 / 30
	BaiHuPct    int // 0 / 10 / 30
	ZhuQuePct   int // 0 / 10 / 30
	XuanWuPct   int // 0 / 10 / 30
}

// BloodlineStatLine 表示血脉属性合计中的单条属性（严格对齐 blood_line.swf McBookGrid.info）。
type BloodlineStatLine struct {
	Name  string
	Base  int64 // ceil(raw)
	Bonus int64 // ceil(raw * mainRoleBuffBonus) + floor(raw * twoStageAddon / 100)
	Total int64 // Base + Bonus
}

var BloodlineTwoStageCatalog = map[int32]BloodlineTwoStageMeta{
	1: {Stage: 1, StageLabel: "一阶", TransformProb: 30, HurtBonusPct: 6, AttrAddonPct: 10, AttackBonusPct: 5},
	2: {Stage: 2, StageLabel: "二阶", TransformProb: 35, HurtBonusPct: 8, AttrAddonPct: 12, AttackBonusPct: 6},
	3: {Stage: 3, StageLabel: "三阶", TransformProb: 40, HurtBonusPct: 10, AttrAddonPct: 14, AttackBonusPct: 8},
	4: {Stage: 4, StageLabel: "四阶", TransformProb: 45, HurtBonusPct: 12, AttrAddonPct: 17, AttackBonusPct: 10},
	5: {Stage: 5, StageLabel: "五阶", TransformProb: 50, HurtBonusPct: 15, AttrAddonPct: 20, AttackBonusPct: 12},
}

var BloodlineTwoStageSkillCatalog = map[int32]BloodlineTwoStageSkillMeta{
	443: {ID: 443, Name: "威压", Desc: "触发二次变身时，此次攻击降低目标10%攻击力与防御力两回合"},
	444: {ID: 444, Name: "神力", Desc: "触发二次变身时，增加己方纵排变身角色10%攻击两回合"},
	445: {ID: 445, Name: "甘霖", Desc: "触发二次变身时，全体恢复变身角色最大血量的10%"},
	446: {ID: 446, Name: "披甲", Desc: "触发二次变身时，己方全体神甲+5"},
	447: {ID: 447, Name: "激昂", Desc: "触发二次变身时，全体气势+20"},
	448: {ID: 448, Name: "星落", Desc: "触发二次变身时，召唤流星攻击敌方全体，造成自身攻击力20%的绝对伤害"},
	449: {ID: 449, Name: "卸甲", Desc: "触发二次变身时，减少敌方全体10片神甲"},
	450: {ID: 450, Name: "护佑", Desc: "触发二次变身时，自身一回合内绝对防御"},
	451: {ID: 451, Name: "追击", Desc: "触发二次变身时，本回合可连击一次"},
	452: {ID: 452, Name: "虎袭", Desc: "触发二次变身时，晕眩所有本次攻击目标一回合"},
}

// BloodlineQualityName 按 BloodLineTypeData.BloodLineInfo 返回血脉品质阶位名。
func BloodlineQualityName(level int32) string {
	switch {
	case level >= 71:
		return "天尊血脉"
	case level >= 61:
		return "神王血脉"
	case level >= 51:
		return "真神血脉"
	case level >= 41:
		return "天神血脉"
	case level >= 31:
		return "天仙血脉"
	case level >= 21:
		return "金仙血脉"
	case level >= 11:
		return "真仙血脉"
	case level >= 1:
		return "地仙血脉"
	default:
		return "未觉醒血脉"
	}
}

// CalcBloodlineMainRoleBuff 按官方 BloodLineController.getMainRoleBuff 计算主角血脉等级对全队四象的加成百分比。
// 阈值：10/20/30/40 级各 +10%，50/60/70/80 级各 +20%（满 80 级每象 +30%）。
func CalcBloodlineMainRoleBuff(mainRoleLevel int32) BloodlineMainRoleBuff {
	var b BloodlineMainRoleBuff
	if mainRoleLevel >= 10 {
		b.QingLongPct += 10
	}
	if mainRoleLevel >= 20 {
		b.BaiHuPct += 10
	}
	if mainRoleLevel >= 30 {
		b.ZhuQuePct += 10
	}
	if mainRoleLevel >= 40 {
		b.XuanWuPct += 10
	}
	if mainRoleLevel >= 50 {
		b.QingLongPct += 20
	}
	if mainRoleLevel >= 60 {
		b.BaiHuPct += 20
	}
	if mainRoleLevel >= 70 {
		b.ZhuQuePct += 20
	}
	if mainRoleLevel >= 80 {
		b.XuanWuPct += 20
	}
	return b
}

// CalcBloodlineStats 按 blood_line.swf McBookGrid.info 官方公式计算单条血脉 8 项属性合计。
func CalcBloodlineStats(e BloodlineFullEntry) []BloodlineStatLine {
	buff := CalcBloodlineMainRoleBuff(e.MainRoleLevel)
	var stageAddon int
	if meta, ok := BloodlineTwoStageCatalog[e.TwoStageLv]; ok {
		stageAddon = meta.AttrAddonPct
	}

	qlRate := float64(e.QingLongRate+e.QingLongRate2) / 100.0
	bhRate := float64(e.BaiHuRate+e.BaiHuRate2) / 100.0
	zqRate := float64(e.ZhuQueRate+e.ZhuQueRate2) / 100.0
	xwRate := float64(e.XuanWuRate+e.XuanWuRate2) / 100.0

	calc := func(name string, coef float64, rate float64, point int32, mul10 float64, buffPct int) (BloodlineStatLine, bool) {
		raw := coef * rate * float64(point) * mul10
		if raw <= 0 {
			return BloodlineStatLine{}, false
		}
		base := int64(math.Ceil(raw))
		var bonus int64
		if buffPct > 0 || stageAddon > 0 {
			bonus = int64(math.Ceil(raw*(float64(buffPct)/100.0))) + int64(math.Floor(raw*float64(stageAddon)/100.0))
		}
		return BloodlineStatLine{
			Name:  name,
			Base:  base,
			Bonus: bonus,
			Total: base + bonus,
		}, true
	}

	defs := []struct {
		name    string
		coef    float64
		rate    float64
		point   int32
		mul10   float64
		buffPct int
	}{
		{"生命", 80, qlRate, e.QingLongPoint, 1, buff.QingLongPct},
		{"普防", 25, qlRate, e.QingLongPoint, 1, buff.QingLongPct},
		{"普攻", 25, bhRate, e.BaiHuPoint, 1, buff.BaiHuPct},
		{"暴击", 0.07, bhRate, e.BaiHuPoint, 10, buff.BaiHuPct},
		{"绝攻", 25, zqRate, e.ZhuQuePoint, 1, buff.ZhuQuePct},
		{"命中", 0.07, zqRate, e.ZhuQuePoint, 10, buff.ZhuQuePct},
		{"闪避", 0.07, xwRate, e.XuanWuPoint, 10, buff.XuanWuPct},
		{"挡格", 0.07, xwRate, e.XuanWuPoint, 10, buff.XuanWuPct},
	}
	var out []BloodlineStatLine
	for _, d := range defs {
		if line, ok := calc(d.name, d.coef, d.rate, d.point, d.mul10, d.buffPct); ok {
			out = append(out, line)
		}
	}
	return out
}
