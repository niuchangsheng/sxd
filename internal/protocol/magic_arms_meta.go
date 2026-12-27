package protocol

// Code generated from Main.swf (com.assist.server.MagicArmsType); DO NOT EDIT manually.

// MagicArmStageMeta 描述神兵探索阶段（白虎1阶 ~ 太初4阶）。
type MagicArmStageMeta struct {
	ID        int32
	Sign      string
	Name      string // 如 "太初神兵"
	StageName string // 如 "太初3阶"
	Level     int32  // 该大阶段内的阶数 1..4
	NextID    int32
}

// MagicArmSmeltSkillMeta 描述神兵冶炼加成档位技能（60%/70%/80%/90%/95%/100%）。
type MagicArmSmeltSkillMeta struct {
	ID           int32
	Sign         string
	Name         string
	Desc         string
	NeedAddition int32
	BonusText    string
}

// MagicArmSoulSkillMeta 描述神兵魂技静态配置。
type MagicArmSoulSkillMeta struct {
	ID       int32
	Sign     string
	Name     string
	TypeID   int32  // 1=普通魂技 2=非凡魂技 3=绝世魂技
	TypeName string
	Desc     string
}

var MagicArmStagesByID = map[int32]MagicArmStageMeta{
	1: {ID: 1, Sign: "BaiHuShenBing1", Name: "白虎神兵", StageName: "白虎1阶", Level: 1, NextID: 2},
	2: {ID: 2, Sign: "BaiHuShenBing2", Name: "白虎神兵", StageName: "白虎2阶", Level: 2, NextID: 3},
	3: {ID: 3, Sign: "BaiHuShenBing3", Name: "白虎神兵", StageName: "白虎3阶", Level: 3, NextID: 4},
	4: {ID: 4, Sign: "QingLongShenBing1", Name: "青龙神兵", StageName: "青龙1阶", Level: 1, NextID: 5},
	5: {ID: 5, Sign: "QingLongShenBing2", Name: "青龙神兵", StageName: "青龙2阶", Level: 2, NextID: 6},
	6: {ID: 6, Sign: "QingLongShenBing3", Name: "青龙神兵", StageName: "青龙3阶", Level: 3, NextID: 7},
	7: {ID: 7, Sign: "TianDiShenBing1", Name: "天地神兵", StageName: "天地1阶", Level: 1, NextID: 8},
	8: {ID: 8, Sign: "TianDiShenBing2", Name: "天地神兵", StageName: "天地2阶", Level: 2, NextID: 9},
	9: {ID: 9, Sign: "TianDiShenBing3", Name: "天地神兵", StageName: "天地3阶", Level: 3, NextID: 10},
	10: {ID: 10, Sign: "XuanHuangShenBing1", Name: "玄黄神兵", StageName: "玄黄1阶", Level: 1, NextID: 11},
	11: {ID: 11, Sign: "XuanHuangShenBing2", Name: "玄黄神兵", StageName: "玄黄2阶", Level: 2, NextID: 12},
	12: {ID: 12, Sign: "XuanHuangShenBing3", Name: "玄黄神兵", StageName: "玄黄3阶", Level: 3, NextID: 13},
	13: {ID: 13, Sign: "YuZhouShenBing1", Name: "宇宙神兵", StageName: "宇宙1阶", Level: 1, NextID: 14},
	14: {ID: 14, Sign: "YuZhouShenBing2", Name: "宇宙神兵", StageName: "宇宙2阶", Level: 2, NextID: 15},
	15: {ID: 15, Sign: "YuZhouShenBing3", Name: "宇宙神兵", StageName: "宇宙3阶", Level: 3, NextID: 16},
	16: {ID: 16, Sign: "HongHuangShenBing1", Name: "洪荒神兵", StageName: "洪荒1阶", Level: 1, NextID: 17},
	17: {ID: 17, Sign: "HongHuangShenBing2", Name: "洪荒神兵", StageName: "洪荒2阶", Level: 2, NextID: 18},
	18: {ID: 18, Sign: "HongHuangShenBing3", Name: "洪荒神兵", StageName: "洪荒3阶", Level: 3, NextID: 19},
	19: {ID: 19, Sign: "HongMengShenBing1", Name: "鸿蒙神兵", StageName: "鸿蒙1阶", Level: 1, NextID: 20},
	20: {ID: 20, Sign: "HongMengShenBing2", Name: "鸿蒙神兵", StageName: "鸿蒙2阶", Level: 2, NextID: 21},
	21: {ID: 21, Sign: "HongMengShenBing3", Name: "鸿蒙神兵", StageName: "鸿蒙3阶", Level: 3, NextID: 22},
	22: {ID: 22, Sign: "TaiChuShenBing1", Name: "太初神兵", StageName: "太初1阶", Level: 1, NextID: 23},
	23: {ID: 23, Sign: "TaiChuShenBing2", Name: "太初神兵", StageName: "太初2阶", Level: 2, NextID: 24},
	24: {ID: 24, Sign: "TaiChuShenBing3", Name: "太初神兵", StageName: "太初3阶", Level: 3, NextID: 25},
	25: {ID: 25, Sign: "TaiChuShenBing4", Name: "太初神兵", StageName: "太初4阶", Level: 4, NextID: 0},
}

var MagicArmSmeltSkills = []MagicArmSmeltSkillMeta{
	{ID: 1, Sign: "shang_hai_jia_cheng", Name: "伤害加成", Desc: "伤害加成+15%，神兵冶炼加成提升至60%可解锁", NeedAddition: 60, BonusText: "伤害加成+15%"},
	{ID: 2, Sign: "shang_hai_jian_mian", Name: "伤害减免", Desc: "伤害减免+15%，神兵冶炼加成提升至70%可解锁", NeedAddition: 70, BonusText: "伤害减免+15%"},
	{ID: 3, Sign: "po_fang_gai_lv", Name: "破防概率", Desc: "破防概率+150，神兵冶炼加成提升至80%可解锁", NeedAddition: 80, BonusText: "破防概率+150"},
	{ID: 4, Sign: "di_yu_gai_lv", Name: "抵御概率", Desc: "抵御概率+150，神兵冶炼加成提升至90%可解锁", NeedAddition: 90, BonusText: "抵御概率+150"},
	{ID: 5, Sign: "po_fang_deng_ji", Name: "破防等级", Desc: "破防等级+150，神兵冶炼加成提升至95%可解锁", NeedAddition: 95, BonusText: "破防等级+150"},
	{ID: 6, Sign: "di_yu_deng_ji", Name: "抵御等级", Desc: "抵御等级+150，神兵冶炼加成提升至100%可解锁", NeedAddition: 100, BonusText: "抵御等级+150"},
}

var MagicArmSoulSkillTypesByID = map[int32]string{
	1: "普通魂技",
	2: "非凡魂技",
	3: "绝世魂技",
}

// MagicArmSoulSkillGridCount 返回指定 magic_arms_id 解锁的魂技格子总数（2~9）。
func MagicArmSoulSkillGridCount(magicArmsID int32) int32 {
	maxGrid := int32(0)
	if magicArmsID >= 1 { maxGrid = 2 }
	if magicArmsID >= 4 { maxGrid = 3 }
	if magicArmsID >= 7 { maxGrid = 4 }
	if magicArmsID >= 10 { maxGrid = 5 }
	if magicArmsID >= 13 { maxGrid = 6 }
	if magicArmsID >= 16 { maxGrid = 7 }
	if magicArmsID >= 19 { maxGrid = 8 }
	if magicArmsID >= 22 { maxGrid = 9 }
	return maxGrid
}

var MagicArmSoulSkillsByID = map[int32]MagicArmSoulSkillMeta{
	1: {ID: 1, Sign: "ming_zhong_pt", Name: "命中", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始命中等级"},
	2: {ID: 2, Sign: "shan_bi_pt", Name: "闪避", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始闪避等级"},
	3: {ID: 3, Sign: "po_ji_pt", Name: "破击", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始破击等级"},
	4: {ID: 4, Sign: "dang_ge_pt", Name: "格挡", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始挡格等级"},
	5: {ID: 5, Sign: "bao_ji_pt", Name: "暴击", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始暴击等级"},
	6: {ID: 6, Sign: "ren_xing_pt", Name: "韧性", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始韧性等级"},
	7: {ID: 7, Sign: "bi_sha_pt", Name: "必杀", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始必杀等级"},
	8: {ID: 8, Sign: "shou_hu_pt", Name: "守护", TypeID: 1, TypeName: "普通魂技", Desc: "提升自身1%初始守护等级"},
	9: {ID: 9, Sign: "jia_shang_pt", Name: "加伤", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2%伤害加成"},
	10: {ID: 10, Sign: "jian_shang_pt", Name: "减伤", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2%伤害减免"},
	11: {ID: 11, Sign: "po_jia_pt", Name: "破甲", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2%忽视神甲"},
	12: {ID: 12, Sign: "kang_jia_pt", Name: "抗甲", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2%神甲抵抗"},
	13: {ID: 13, Sign: "hui_xie_pt", Name: "回血", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2%额外生命回复"},
	14: {ID: 14, Sign: "mian_fan_pt", Name: "免反", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2%反伤减免"},
	15: {ID: 15, Sign: "yu_qi_pt", Name: "余气", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2点剩余气势"},
	16: {ID: 16, Sign: "yi_qi_pt", Name: "抑气", TypeID: 1, TypeName: "普通魂技", Desc: "增加自身2点气势抑制"},
	17: {ID: 17, Sign: "xu_qi_pt", Name: "需气", TypeID: 1, TypeName: "普通魂技", Desc: "降低自身2点气势需求"},
	18: {ID: 18, Sign: "hui_qi_pt", Name: "回气", TypeID: 1, TypeName: "普通魂技", Desc: "每回合开始增加自身5点气势恢复"},
	19: {ID: 19, Sign: "ming_zhong_ff", Name: "命中", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始命中等级"},
	20: {ID: 20, Sign: "shan_bi_ff", Name: "闪避", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始闪避等级"},
	21: {ID: 21, Sign: "po_ji_ff", Name: "破击", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始破击等级"},
	22: {ID: 22, Sign: "dang_ge_ff", Name: "格挡", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始挡格等级"},
	23: {ID: 23, Sign: "bao_ji_ff", Name: "暴击", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始暴击等级"},
	24: {ID: 24, Sign: "ren_xing_ff", Name: "韧性", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始韧性等级"},
	25: {ID: 25, Sign: "bi_sha_ff", Name: "必杀", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始必杀等级"},
	26: {ID: 26, Sign: "shou_hu_ff", Name: "守护", TypeID: 2, TypeName: "非凡魂技", Desc: "提升自身5%初始守护等级"},
	27: {ID: 27, Sign: "jia_shang_ff", Name: "加伤", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身12%伤害加成"},
	28: {ID: 28, Sign: "jian_shang_ff", Name: "减伤", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身12%伤害减免"},
	29: {ID: 29, Sign: "po_jia_ff", Name: "破甲", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身12%忽视神甲"},
	30: {ID: 30, Sign: "kang_jia_ff", Name: "抗甲", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身12%神甲抵抗"},
	31: {ID: 31, Sign: "hui_xie_ff", Name: "回血", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身10%额外生命回复"},
	32: {ID: 32, Sign: "mian_fan_ff", Name: "免反", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身10%反伤减免"},
	33: {ID: 33, Sign: "yu_qi_ff", Name: "余气", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身10点剩余气势"},
	34: {ID: 34, Sign: "yi_qi_ff", Name: "抑气", TypeID: 2, TypeName: "非凡魂技", Desc: "增加自身10点气势抑制"},
	35: {ID: 35, Sign: "xu_qi_ff", Name: "需气", TypeID: 2, TypeName: "非凡魂技", Desc: "降低自身10点气势需求"},
	36: {ID: 36, Sign: "hui_qi_ff", Name: "回气", TypeID: 2, TypeName: "非凡魂技", Desc: "每回合开始增加自身25点气势恢复"},
	37: {ID: 37, Sign: "gong_fa", Name: "攻罚", TypeID: 3, TypeName: "绝世魂技", Desc: "每回合首次攻击偷取命中目标攻击最高者3%三攻(不超过自身三攻的5%)"},
	38: {ID: 38, Sign: "tie_xue", Name: "铁血", TypeID: 3, TypeName: "绝世魂技", Desc: "自身血量上限最多被降低至进战场初始值的5%"},
	39: {ID: 39, Sign: "jin_qi", Name: "劲气", TypeID: 3, TypeName: "绝世魂技", Desc: "每次获得气势时额外增加10%气势"},
	40: {ID: 40, Sign: "jie_fang", Name: "戒防", TypeID: 3, TypeName: "绝世魂技", Desc: "每回合首次被攻击时，免疫敌方忽视防御效果"},
	41: {ID: 41, Sign: "ru_gui", Name: "如归", TypeID: 3, TypeName: "绝世魂技", Desc: "阵亡离场时，将自身当前15%全属性平均加至己方其余角色(非幻象)"},
	42: {ID: 42, Sign: "wu_shuang", Name: "无双", TypeID: 3, TypeName: "绝世魂技", Desc: "战斗开始时己方每拥有1个该技能，替补伙伴登场后全属性(含血量)提升8%"},
	43: {ID: 43, Sign: "feng_chi", Name: "风驰", TypeID: 3, TypeName: "绝世魂技", Desc: "第1回合，提升己方全体0.5%~1.5%先攻"},
	44: {ID: 44, Sign: "zhen_hun", Name: "镇魂", TypeID: 3, TypeName: "绝世魂技", Desc: "己方每拥有1个该技能，敌方复活血量减少6%"},
	45: {ID: 45, Sign: "po_jun", Name: "破军", TypeID: 3, TypeName: "绝世魂技", Desc: "战斗开始时己方每拥有1个该技能，永久降低敌方攻击最高者3%攻击"},
	46: {ID: 46, Sign: "tong_qiang", Name: "铜墙", TypeID: 3, TypeName: "绝世魂技", Desc: "战斗开始时己方每拥有1个该技能，永久降低敌方防御最高者5%防御"},
	47: {ID: 47, Sign: "xue_yu", Name: "血誉", TypeID: 3, TypeName: "绝世魂技", Desc: "战斗开始时己方每拥有1个该技能，永久降低敌方血量最高者5%血量上限"},
	48: {ID: 48, Sign: "shuang_jue", Name: "双绝", TypeID: 3, TypeName: "绝世魂技", Desc: "绝技攻击额外扣除命中目标1层绝对防御，若层数不足则绝技伤害提升30%"},
}
