package protocol

// Code generated from Main.swf (AwakeTypeData / RoleAwakeSoulTypeData).

// AwakeExtraEffectMeta 描述二次觉醒触发的额外效果（血量/攻击/防御）。
type AwakeExtraEffectMeta struct {
	ID   int32
	Sign string
	Name string
	Desc string
}

// AwakeInheritLevelMeta 描述觉醒继承等级对应的战力区间、继承觉醒数与属性加成百分比。
type AwakeInheritLevelMeta struct {
	Level           int32
	MinPower        int32
	MaxPower        int32
	AwakeSkillCount int32
	AttrAdd         int32 // 百分比
}

// AwakeSoulAdvancedMeta 描述护法神魂阶位（凡魂/真魂/元魂/玄魂 1..16 阶）。
type AwakeSoulAdvancedMeta struct {
	Height     int32
	Name       string
	PointLimit int32
	Type       int32
}

var AwakeExtraEffectsByID = map[int32]AwakeExtraEffectMeta{
	1: {ID: 1, Sign: "sheng_ming", Name: "生命加成", Desc: "回复主角25%最大血量"},
	2: {ID: 2, Sign: "gong_ji", Name: "攻击加成", Desc: "永久增加主角10%攻击力"},
	3: {ID: 3, Sign: "fang_yu", Name: "防御加成", Desc: "永久增加主角15%防御力"},
}

var AwakeInheritLevels = []AwakeInheritLevelMeta{
	{Level: 1, MinPower: 0, MaxPower: 24, AwakeSkillCount: 0, AttrAdd: 0},
	{Level: 2, MinPower: 25, MaxPower: 49, AwakeSkillCount: 1, AttrAdd: 0},
	{Level: 3, MinPower: 50, MaxPower: 74, AwakeSkillCount: 1, AttrAdd: 1},
	{Level: 4, MinPower: 75, MaxPower: 99, AwakeSkillCount: 2, AttrAdd: 1},
	{Level: 5, MinPower: 100, MaxPower: 124, AwakeSkillCount: 2, AttrAdd: 2},
	{Level: 6, MinPower: 125, MaxPower: 149, AwakeSkillCount: 3, AttrAdd: 2},
	{Level: 7, MinPower: 150, MaxPower: 174, AwakeSkillCount: 3, AttrAdd: 3},
	{Level: 8, MinPower: 175, MaxPower: 199, AwakeSkillCount: 4, AttrAdd: 3},
	{Level: 9, MinPower: 200, MaxPower: 224, AwakeSkillCount: 4, AttrAdd: 4},
	{Level: 10, MinPower: 225, MaxPower: 249, AwakeSkillCount: 5, AttrAdd: 4},
	{Level: 11, MinPower: 250, MaxPower: 5000, AwakeSkillCount: 5, AttrAdd: 5},
}

// AwakeInheritPower 返回指定品质与等级的觉醒技能书在觉醒继承中提供的战力值。
func AwakeInheritPower(qualityID, level int32) int32 {
	switch {
	case qualityID == 4 && level == 1: return 6
	case qualityID == 4 && level == 2: return 9
	case qualityID == 4 && level == 3: return 12
	case qualityID == 4 && level == 4: return 18
	case qualityID == 5 && level == 1: return 15
	case qualityID == 5 && level == 2: return 25
	case qualityID == 5 && level == 3: return 35
	case qualityID == 5 && level == 4: return 50
	case qualityID == 6 && level == 4: return 50
	case qualityID == 7 && level == 5: return 100
	case qualityID == 7 && level == 6: return 100
	case qualityID == 7 && level == 7: return 100
	default: return 0
	}
}

// ResolveAwakeInheritLevel 根据继承总战力返回对应继承等级配置。
func ResolveAwakeInheritLevel(power int32) AwakeInheritLevelMeta {
	for _, lv := range AwakeInheritLevels {
		if power >= lv.MinPower && power <= lv.MaxPower {
			return lv
		}
	}
	if len(AwakeInheritLevels) > 0 && power > AwakeInheritLevels[len(AwakeInheritLevels)-1].MaxPower {
		return AwakeInheritLevels[len(AwakeInheritLevels)-1]
	}
	return AwakeInheritLevels[0]
}

var AwakeSoulAdvancedByHeight = map[int32]AwakeSoulAdvancedMeta{
	1: {Height: 1, Name: "凡魂", PointLimit: 2, Type: 1},
	2: {Height: 2, Name: "凡魂", PointLimit: 4, Type: 1},
	3: {Height: 3, Name: "凡魂", PointLimit: 6, Type: 1},
	4: {Height: 4, Name: "凡魂", PointLimit: 8, Type: 1},
	5: {Height: 5, Name: "真魂", PointLimit: 10, Type: 2},
	6: {Height: 6, Name: "真魂", PointLimit: 12, Type: 2},
	7: {Height: 7, Name: "真魂", PointLimit: 14, Type: 2},
	8: {Height: 8, Name: "真魂", PointLimit: 16, Type: 2},
	9: {Height: 9, Name: "元魂", PointLimit: 18, Type: 3},
	10: {Height: 10, Name: "元魂", PointLimit: 20, Type: 3},
	11: {Height: 11, Name: "元魂", PointLimit: 22, Type: 3},
	12: {Height: 12, Name: "元魂", PointLimit: 24, Type: 3},
	13: {Height: 13, Name: "玄魂", PointLimit: 26, Type: 4},
	14: {Height: 14, Name: "玄魂", PointLimit: 28, Type: 4},
	15: {Height: 15, Name: "玄魂", PointLimit: 30, Type: 4},
	16: {Height: 16, Name: "玄魂", PointLimit: 32, Type: 4},
}

// AwakeBookMeta 描述觉醒技能书在 ItemTypeData 中的静态品质与等级（requireLevel）。
type AwakeBookMeta struct {
	ItemID       int32
	Name         string
	QualityID    int32 // 4=高级 5=顶级 6=终级 7=融合
	RequireLevel int32 // 1..7（叠加 skill_list 长度即最终觉醒书等级）
}

var AwakeBookMetaByItemID = map[int32]AwakeBookMeta{
	2735: {ItemID: 2735, Name: "初级破甲", QualityID: 2, RequireLevel: 1},
	2736: {ItemID: 2736, Name: "初级破甲", QualityID: 2, RequireLevel: 2},
	2737: {ItemID: 2737, Name: "初级破甲", QualityID: 2, RequireLevel: 3},
	2738: {ItemID: 2738, Name: "初级破甲", QualityID: 2, RequireLevel: 4},
	2739: {ItemID: 2739, Name: "初级威逼", QualityID: 2, RequireLevel: 1},
	2740: {ItemID: 2740, Name: "初级威逼", QualityID: 2, RequireLevel: 2},
	2741: {ItemID: 2741, Name: "初级威逼", QualityID: 2, RequireLevel: 3},
	2742: {ItemID: 2742, Name: "初级威逼", QualityID: 2, RequireLevel: 4},
	2743: {ItemID: 2743, Name: "初级魅惑", QualityID: 2, RequireLevel: 1},
	2744: {ItemID: 2744, Name: "初级魅惑", QualityID: 2, RequireLevel: 2},
	2745: {ItemID: 2745, Name: "初级魅惑", QualityID: 2, RequireLevel: 3},
	2746: {ItemID: 2746, Name: "初级魅惑", QualityID: 2, RequireLevel: 4},
	2747: {ItemID: 2747, Name: "初级激怒", QualityID: 2, RequireLevel: 1},
	2748: {ItemID: 2748, Name: "初级激怒", QualityID: 2, RequireLevel: 2},
	2749: {ItemID: 2749, Name: "初级激怒", QualityID: 2, RequireLevel: 3},
	2750: {ItemID: 2750, Name: "初级激怒", QualityID: 2, RequireLevel: 4},
	2751: {ItemID: 2751, Name: "初级沉睡", QualityID: 2, RequireLevel: 1},
	2752: {ItemID: 2752, Name: "初级沉睡", QualityID: 2, RequireLevel: 2},
	2753: {ItemID: 2753, Name: "初级沉睡", QualityID: 2, RequireLevel: 3},
	2754: {ItemID: 2754, Name: "初级沉睡", QualityID: 2, RequireLevel: 4},
	2755: {ItemID: 2755, Name: "初级佛光", QualityID: 2, RequireLevel: 1},
	2756: {ItemID: 2756, Name: "初级佛光", QualityID: 2, RequireLevel: 2},
	2757: {ItemID: 2757, Name: "初级佛光", QualityID: 2, RequireLevel: 3},
	2758: {ItemID: 2758, Name: "初级佛光", QualityID: 2, RequireLevel: 4},
	2759: {ItemID: 2759, Name: "中级破甲", QualityID: 3, RequireLevel: 1},
	2760: {ItemID: 2760, Name: "中级破甲", QualityID: 3, RequireLevel: 2},
	2761: {ItemID: 2761, Name: "中级破甲", QualityID: 3, RequireLevel: 3},
	2762: {ItemID: 2762, Name: "中级破甲", QualityID: 3, RequireLevel: 4},
	2763: {ItemID: 2763, Name: "中级威逼", QualityID: 3, RequireLevel: 1},
	2764: {ItemID: 2764, Name: "中级威逼", QualityID: 3, RequireLevel: 2},
	2765: {ItemID: 2765, Name: "中级威逼", QualityID: 3, RequireLevel: 3},
	2766: {ItemID: 2766, Name: "中级威逼", QualityID: 3, RequireLevel: 4},
	2767: {ItemID: 2767, Name: "中级魅惑", QualityID: 3, RequireLevel: 1},
	2768: {ItemID: 2768, Name: "中级魅惑", QualityID: 3, RequireLevel: 2},
	2769: {ItemID: 2769, Name: "中级魅惑", QualityID: 3, RequireLevel: 3},
	2770: {ItemID: 2770, Name: "中级魅惑", QualityID: 3, RequireLevel: 4},
	2771: {ItemID: 2771, Name: "中级激怒", QualityID: 3, RequireLevel: 1},
	2772: {ItemID: 2772, Name: "中级激怒", QualityID: 3, RequireLevel: 2},
	2773: {ItemID: 2773, Name: "中级激怒", QualityID: 3, RequireLevel: 3},
	2774: {ItemID: 2774, Name: "中级激怒", QualityID: 3, RequireLevel: 4},
	2775: {ItemID: 2775, Name: "中级沉睡", QualityID: 3, RequireLevel: 1},
	2776: {ItemID: 2776, Name: "中级沉睡", QualityID: 3, RequireLevel: 2},
	2777: {ItemID: 2777, Name: "中级沉睡", QualityID: 3, RequireLevel: 3},
	2778: {ItemID: 2778, Name: "中级沉睡", QualityID: 3, RequireLevel: 4},
	2779: {ItemID: 2779, Name: "中级佛光", QualityID: 3, RequireLevel: 1},
	2780: {ItemID: 2780, Name: "中级佛光", QualityID: 3, RequireLevel: 2},
	2781: {ItemID: 2781, Name: "中级佛光", QualityID: 3, RequireLevel: 3},
	2782: {ItemID: 2782, Name: "中级佛光", QualityID: 3, RequireLevel: 4},
	2783: {ItemID: 2783, Name: "中级殇盾", QualityID: 3, RequireLevel: 1},
	2784: {ItemID: 2784, Name: "中级殇盾", QualityID: 3, RequireLevel: 2},
	2785: {ItemID: 2785, Name: "中级殇盾", QualityID: 3, RequireLevel: 3},
	2786: {ItemID: 2786, Name: "中级殇盾", QualityID: 3, RequireLevel: 4},
	2787: {ItemID: 2787, Name: "高级破甲", QualityID: 4, RequireLevel: 1},
	2788: {ItemID: 2788, Name: "高级破甲", QualityID: 4, RequireLevel: 2},
	2789: {ItemID: 2789, Name: "高级破甲", QualityID: 4, RequireLevel: 3},
	2790: {ItemID: 2790, Name: "高级破甲", QualityID: 4, RequireLevel: 4},
	2791: {ItemID: 2791, Name: "高级威逼", QualityID: 4, RequireLevel: 1},
	2792: {ItemID: 2792, Name: "高级威逼", QualityID: 4, RequireLevel: 2},
	2793: {ItemID: 2793, Name: "高级威逼", QualityID: 4, RequireLevel: 3},
	2794: {ItemID: 2794, Name: "高级威逼", QualityID: 4, RequireLevel: 4},
	2795: {ItemID: 2795, Name: "高级石化", QualityID: 4, RequireLevel: 1},
	2796: {ItemID: 2796, Name: "高级石化", QualityID: 4, RequireLevel: 2},
	2797: {ItemID: 2797, Name: "高级石化", QualityID: 4, RequireLevel: 3},
	2798: {ItemID: 2798, Name: "高级石化", QualityID: 4, RequireLevel: 4},
	2799: {ItemID: 2799, Name: "高级魅惑", QualityID: 4, RequireLevel: 1},
	2800: {ItemID: 2800, Name: "高级魅惑", QualityID: 4, RequireLevel: 2},
	2801: {ItemID: 2801, Name: "高级魅惑", QualityID: 4, RequireLevel: 3},
	2802: {ItemID: 2802, Name: "高级魅惑", QualityID: 4, RequireLevel: 4},
	2803: {ItemID: 2803, Name: "高级激怒", QualityID: 4, RequireLevel: 1},
	2804: {ItemID: 2804, Name: "高级激怒", QualityID: 4, RequireLevel: 2},
	2805: {ItemID: 2805, Name: "高级激怒", QualityID: 4, RequireLevel: 3},
	2806: {ItemID: 2806, Name: "高级激怒", QualityID: 4, RequireLevel: 4},
	2807: {ItemID: 2807, Name: "高级三生", QualityID: 4, RequireLevel: 1},
	2808: {ItemID: 2808, Name: "高级三生", QualityID: 4, RequireLevel: 2},
	2809: {ItemID: 2809, Name: "高级三生", QualityID: 4, RequireLevel: 3},
	2810: {ItemID: 2810, Name: "高级三生", QualityID: 4, RequireLevel: 4},
	2811: {ItemID: 2811, Name: "高级沉睡", QualityID: 4, RequireLevel: 1},
	2812: {ItemID: 2812, Name: "高级沉睡", QualityID: 4, RequireLevel: 2},
	2813: {ItemID: 2813, Name: "高级沉睡", QualityID: 4, RequireLevel: 3},
	2814: {ItemID: 2814, Name: "高级沉睡", QualityID: 4, RequireLevel: 4},
	2815: {ItemID: 2815, Name: "高级佛光", QualityID: 4, RequireLevel: 1},
	2816: {ItemID: 2816, Name: "高级佛光", QualityID: 4, RequireLevel: 2},
	2817: {ItemID: 2817, Name: "高级佛光", QualityID: 4, RequireLevel: 3},
	2818: {ItemID: 2818, Name: "高级佛光", QualityID: 4, RequireLevel: 4},
	2819: {ItemID: 2819, Name: "高级殇盾", QualityID: 4, RequireLevel: 1},
	2820: {ItemID: 2820, Name: "高级殇盾", QualityID: 4, RequireLevel: 2},
	2821: {ItemID: 2821, Name: "高级殇盾", QualityID: 4, RequireLevel: 3},
	2822: {ItemID: 2822, Name: "高级殇盾", QualityID: 4, RequireLevel: 4},
	2823: {ItemID: 2823, Name: "高级嗜血", QualityID: 4, RequireLevel: 1},
	2824: {ItemID: 2824, Name: "高级嗜血", QualityID: 4, RequireLevel: 2},
	2825: {ItemID: 2825, Name: "高级嗜血", QualityID: 4, RequireLevel: 3},
	2826: {ItemID: 2826, Name: "高级嗜血", QualityID: 4, RequireLevel: 4},
	2827: {ItemID: 2827, Name: "高级影侍", QualityID: 4, RequireLevel: 1},
	2828: {ItemID: 2828, Name: "高级影侍", QualityID: 4, RequireLevel: 2},
	2829: {ItemID: 2829, Name: "高级影侍", QualityID: 4, RequireLevel: 3},
	2830: {ItemID: 2830, Name: "高级影侍", QualityID: 4, RequireLevel: 4},
	2831: {ItemID: 2831, Name: "顶级破甲", QualityID: 5, RequireLevel: 1},
	2832: {ItemID: 2832, Name: "顶级破甲", QualityID: 5, RequireLevel: 2},
	2833: {ItemID: 2833, Name: "顶级破甲", QualityID: 5, RequireLevel: 3},
	2834: {ItemID: 2834, Name: "顶级破甲", QualityID: 5, RequireLevel: 4},
	2835: {ItemID: 2835, Name: "顶级威逼", QualityID: 5, RequireLevel: 1},
	2836: {ItemID: 2836, Name: "顶级威逼", QualityID: 5, RequireLevel: 2},
	2837: {ItemID: 2837, Name: "顶级威逼", QualityID: 5, RequireLevel: 3},
	2838: {ItemID: 2838, Name: "顶级威逼", QualityID: 5, RequireLevel: 4},
	2839: {ItemID: 2839, Name: "顶级石化", QualityID: 5, RequireLevel: 1},
	2840: {ItemID: 2840, Name: "顶级石化", QualityID: 5, RequireLevel: 2},
	2841: {ItemID: 2841, Name: "顶级石化", QualityID: 5, RequireLevel: 3},
	2842: {ItemID: 2842, Name: "顶级石化", QualityID: 5, RequireLevel: 4},
	2843: {ItemID: 2843, Name: "顶级魅惑", QualityID: 5, RequireLevel: 1},
	2844: {ItemID: 2844, Name: "顶级魅惑", QualityID: 5, RequireLevel: 2},
	2845: {ItemID: 2845, Name: "顶级魅惑", QualityID: 5, RequireLevel: 3},
	2846: {ItemID: 2846, Name: "顶级魅惑", QualityID: 5, RequireLevel: 4},
	2847: {ItemID: 2847, Name: "顶级激怒", QualityID: 5, RequireLevel: 1},
	2848: {ItemID: 2848, Name: "顶级激怒", QualityID: 5, RequireLevel: 2},
	2849: {ItemID: 2849, Name: "顶级激怒", QualityID: 5, RequireLevel: 3},
	2850: {ItemID: 2850, Name: "顶级激怒", QualityID: 5, RequireLevel: 4},
	2851: {ItemID: 2851, Name: "顶级三生", QualityID: 5, RequireLevel: 1},
	2852: {ItemID: 2852, Name: "顶级三生", QualityID: 5, RequireLevel: 2},
	2853: {ItemID: 2853, Name: "顶级三生", QualityID: 5, RequireLevel: 3},
	2854: {ItemID: 2854, Name: "顶级三生", QualityID: 5, RequireLevel: 4},
	2855: {ItemID: 2855, Name: "顶级沉睡", QualityID: 5, RequireLevel: 1},
	2856: {ItemID: 2856, Name: "顶级沉睡", QualityID: 5, RequireLevel: 2},
	2857: {ItemID: 2857, Name: "顶级沉睡", QualityID: 5, RequireLevel: 3},
	2858: {ItemID: 2858, Name: "顶级沉睡", QualityID: 5, RequireLevel: 4},
	2859: {ItemID: 2859, Name: "顶级佛光", QualityID: 5, RequireLevel: 1},
	2860: {ItemID: 2860, Name: "顶级佛光", QualityID: 5, RequireLevel: 2},
	2861: {ItemID: 2861, Name: "顶级佛光", QualityID: 5, RequireLevel: 3},
	2862: {ItemID: 2862, Name: "顶级佛光", QualityID: 5, RequireLevel: 4},
	2863: {ItemID: 2863, Name: "顶级殇盾", QualityID: 5, RequireLevel: 1},
	2864: {ItemID: 2864, Name: "顶级殇盾", QualityID: 5, RequireLevel: 2},
	2865: {ItemID: 2865, Name: "顶级殇盾", QualityID: 5, RequireLevel: 3},
	2866: {ItemID: 2866, Name: "顶级殇盾", QualityID: 5, RequireLevel: 4},
	2867: {ItemID: 2867, Name: "顶级听天", QualityID: 5, RequireLevel: 1},
	2868: {ItemID: 2868, Name: "顶级听天", QualityID: 5, RequireLevel: 2},
	2869: {ItemID: 2869, Name: "顶级听天", QualityID: 5, RequireLevel: 3},
	2870: {ItemID: 2870, Name: "顶级听天", QualityID: 5, RequireLevel: 4},
	2871: {ItemID: 2871, Name: "顶级嗜血", QualityID: 5, RequireLevel: 1},
	2872: {ItemID: 2872, Name: "顶级嗜血", QualityID: 5, RequireLevel: 2},
	2873: {ItemID: 2873, Name: "顶级嗜血", QualityID: 5, RequireLevel: 3},
	2874: {ItemID: 2874, Name: "顶级嗜血", QualityID: 5, RequireLevel: 4},
	2875: {ItemID: 2875, Name: "顶级慧根", QualityID: 5, RequireLevel: 1},
	2876: {ItemID: 2876, Name: "顶级慧根", QualityID: 5, RequireLevel: 2},
	2877: {ItemID: 2877, Name: "顶级慧根", QualityID: 5, RequireLevel: 3},
	2878: {ItemID: 2878, Name: "顶级慧根", QualityID: 5, RequireLevel: 4},
	2879: {ItemID: 2879, Name: "顶级龙怒", QualityID: 5, RequireLevel: 1},
	2880: {ItemID: 2880, Name: "顶级龙怒", QualityID: 5, RequireLevel: 2},
	2881: {ItemID: 2881, Name: "顶级龙怒", QualityID: 5, RequireLevel: 3},
	2882: {ItemID: 2882, Name: "顶级龙怒", QualityID: 5, RequireLevel: 4},
	2883: {ItemID: 2883, Name: "顶级影侍", QualityID: 5, RequireLevel: 1},
	2884: {ItemID: 2884, Name: "顶级影侍", QualityID: 5, RequireLevel: 2},
	2885: {ItemID: 2885, Name: "顶级影侍", QualityID: 5, RequireLevel: 3},
	2886: {ItemID: 2886, Name: "顶级影侍", QualityID: 5, RequireLevel: 4},
	4567: {ItemID: 4567, Name: "高级沉默", QualityID: 4, RequireLevel: 1},
	4568: {ItemID: 4568, Name: "高级沉默", QualityID: 4, RequireLevel: 2},
	4569: {ItemID: 4569, Name: "高级沉默", QualityID: 4, RequireLevel: 3},
	4570: {ItemID: 4570, Name: "高级沉默", QualityID: 4, RequireLevel: 4},
	4571: {ItemID: 4571, Name: "顶级沉默", QualityID: 5, RequireLevel: 1},
	4572: {ItemID: 4572, Name: "顶级沉默", QualityID: 5, RequireLevel: 2},
	4573: {ItemID: 4573, Name: "顶级沉默", QualityID: 5, RequireLevel: 3},
	4574: {ItemID: 4574, Name: "顶级沉默", QualityID: 5, RequireLevel: 4},
	4587: {ItemID: 4587, Name: "终极潜行", QualityID: 6, RequireLevel: 4},
	5069: {ItemID: 5069, Name: "终极刃甲", QualityID: 6, RequireLevel: 4},
	5325: {ItemID: 5325, Name: "终极献祭", QualityID: 6, RequireLevel: 4},
	5528: {ItemID: 5528, Name: "终极彻杀", QualityID: 6, RequireLevel: 4},
	5731: {ItemID: 5731, Name: "终极魂斩", QualityID: 6, RequireLevel: 4},
	5887: {ItemID: 5887, Name: "终极天眼", QualityID: 6, RequireLevel: 4},
	6011: {ItemID: 6011, Name: "终极禁锢", QualityID: 6, RequireLevel: 4},
	6132: {ItemID: 6132, Name: "终极饮血", QualityID: 6, RequireLevel: 4},
	6476: {ItemID: 6476, Name: "终极幻惑", QualityID: 6, RequireLevel: 4},
	6834: {ItemID: 6834, Name: "终极狂怒", QualityID: 6, RequireLevel: 4},
	6835: {ItemID: 6835, Name: "喋血怒号", QualityID: 7, RequireLevel: 5},
	6836: {ItemID: 6836, Name: "魔瞳斩绝", QualityID: 7, RequireLevel: 5},
	6837: {ItemID: 6837, Name: "见龙卸甲", QualityID: 7, RequireLevel: 5},
	6838: {ItemID: 6838, Name: "浮生若梦", QualityID: 7, RequireLevel: 5},
	6839: {ItemID: 6839, Name: "幻影灭杀", QualityID: 7, RequireLevel: 5},
	7143: {ItemID: 7143, Name: "终极唤龙", QualityID: 6, RequireLevel: 4},
	7319: {ItemID: 7319, Name: "终极衰败", QualityID: 6, RequireLevel: 4},
	7323: {ItemID: 7323, Name: "龙之灾厄", QualityID: 7, RequireLevel: 5},
	7565: {ItemID: 7565, Name: "终极化形", QualityID: 6, RequireLevel: 4},
	7747: {ItemID: 7747, Name: "终极神格", QualityID: 6, RequireLevel: 4},
	7748: {ItemID: 7748, Name: "超神入化", QualityID: 7, RequireLevel: 5},
	8002: {ItemID: 8002, Name: "终极龙怒", QualityID: 6, RequireLevel: 4},
	8023: {ItemID: 8023, Name: "终极灭焰", QualityID: 6, RequireLevel: 4},
	8024: {ItemID: 8024, Name: "盛怒龙炎", QualityID: 7, RequireLevel: 5},
	8218: {ItemID: 8218, Name: "终极壁垒", QualityID: 6, RequireLevel: 4},
	8251: {ItemID: 8251, Name: "终极肃清", QualityID: 6, RequireLevel: 4},
	8252: {ItemID: 8252, Name: "坚壁清野", QualityID: 7, RequireLevel: 5},
	8642: {ItemID: 8642, Name: "终极永恒", QualityID: 6, RequireLevel: 4},
	8658: {ItemID: 8658, Name: "终极裂空", QualityID: 6, RequireLevel: 4},
	8659: {ItemID: 8659, Name: "沉寂虚空", QualityID: 7, RequireLevel: 5},
	9436: {ItemID: 9436, Name: "终极乱阵", QualityID: 6, RequireLevel: 4},
	9437: {ItemID: 9437, Name: "终极号角", QualityID: 6, RequireLevel: 4},
	9438: {ItemID: 9438, Name: "阵破长鸣", QualityID: 7, RequireLevel: 5},
	10341: {ItemID: 10341, Name: "终极潜击", QualityID: 6, RequireLevel: 4},
	10363: {ItemID: 10363, Name: "终极裁决", QualityID: 6, RequireLevel: 4},
	10600: {ItemID: 10600, Name: "终极连闪", QualityID: 6, RequireLevel: 4},
	10818: {ItemID: 10818, Name: "终极燎原", QualityID: 6, RequireLevel: 4},
	10868: {ItemID: 10868, Name: "终极猎影", QualityID: 6, RequireLevel: 4},
}
