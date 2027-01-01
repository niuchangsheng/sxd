package xianyi

import (
	"sort"
	"strings"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
)

// CompTemplate 定义一套自走棋目标阵容模板（核心羁绊 + 优先弈子类型 + 追星/主C权重）。
type CompTemplate struct {
	ID           string
	Name         string
	PrimaryBonds map[int32]int // bond_id -> 权重 (1..14)
	CoreTypes    map[int32]int // YiZiType -> 额外偏好分
	LockedGoal   bool          // 成就定向模式不中途切换模板
	NoAssist     bool          // 大师之路：不上阵辅战角色
	TargetCost3S int32         // 可选：定向追三星指定费用 (1..5)
}

// RunGoal 描述单局对弈的宏观收益目标。
type RunGoal struct {
	DifficultyID     int32
	Reason           string
	Comp             *CompTemplate
	PreferCollection bool
	WantEndless      bool
}

// 装备角色分类常量
const (
	equipRoleGeneric = 0
	equipRoleDPS     = 1 // 主C输出/绝技/暴击/连击装
	equipRoleTank    = 2 // 前排坦度/护盾/减伤/回血装
	equipRoleAura    = 3 // 团队光环/易损/虚弱装（唯一效果）
	equipRoleFill3   = 4 // 七宝妙树（占用全部 3 格装备槽，只能给 0 装备单位）
)

// classifyEquip 根据官方 ObjEquip 机制划分装备定位。
func classifyEquip(itemID int32) int {
	switch itemID {
	case 11105, 11120: // 七宝妙树 / 金炼·七宝妙树（占3槽）
		return equipRoleFill3
	case 11098, 11113, // 玄黄宝塔（全队减伤+按携带者最大生命8%/16%每回合加盾 -> 必给最高血前排！）
		11099, 11114, // 山河社稷图（单次受伤<=30%/20%+回血）
		11101, 11116, // 太极符印（减伤+亡语全队盾）
		11102, 11117, // 八卦仙衣（每回合回血20%/30%+固伤减免）
		11103, 11118: // 通天神火柱（每回合加生命上限+暴击）
		return equipRoleTank
	case 11100, 11115, // 紫金铃（敌方全员2回合虚弱 -12%/-25%伤害，唯一）
		11104, 11119: // 三宝玉如意（命中挂易损+8%/+20%受击增伤，唯一）
		return equipRoleAura
	case 11093, 11108, // 南明离火剑（每回合追加100%/200%普攻）
		11094, 11109, // 猎魂枪（偷取敌方最高三攻三防）
		11095, 11110, // 混元金斗（受击叠伤）
		11096, 11111, // 盘古幡（首击暴击+40%/80%爆伤）
		11097, 11112, // 飞龙宝杖（绝技+20%/40%+降气势需求）
		11106, 11121, // 九霄雷符（增伤+绝技叠暴击必杀）
		11107, 11122: // 崆峒龙印（每回合回气势+绝技连击）
		return equipRoleDPS
	default:
		return equipRoleGeneric
	}
}

// isTeamUniqueEquip 判断装备的团队唯一光环（全队穿 1 件即可，避免重复合成/浪费槽位）。
func isTeamUniqueEquip(itemID int32) bool {
	switch itemID {
	case 11098, 11113, 11100, 11115: // 玄黄宝塔、紫金铃
		return true
	}
	return false
}

// isSelfUniqueEquip 判断装备的单体唯一效果（同一弈子不可重复穿戴 2 件同类装）。
func isSelfUniqueEquip(itemID int32) bool {
	switch itemID {
	case 11093, 11108, 11096, 11111, 11097, 11112, 11098, 11113,
		11099, 11114, 11100, 11115, 11101, 11116, 11102, 11117,
		11104, 11119, 11105, 11120, 11107, 11122:
		return true
	}
	return false
}

// buildCoreComps 构造基于官方 ArrYiZiAttr 实测的高前排强度 4/5 费主C阵容模板。
func buildCoreComps() []*CompTemplate {
	return []*CompTemplate{
		{
			ID:   "dragon_sword_burst",
			Name: "龙守御剑强攻",
			PrimaryBonds: map[int32]int{
				6:  10, // 龙守 [2/3/4/6] 神龙幻象 Lv.10 橙龙珠（羲和/圣青龙/白虎/小白龙）
				9:  9,  // 御剑者 [2/4/6] 绝技增伤+暴击无视20%三防（帝俊/干将/伏羲/荆轲/轩辕黄帝/白虎）
				5:  8,  // 天将 [1..7] 叠三攻/增伤/气势（帝俊/伏羲/盘古/白虎/太白）
				10: 7,  // 强身者 [2/4/6] 普攻增伤+暴击无视20%三防（姜子牙/盘古/圣青龙）
				7:  6,  // 禁地守卫 [2/3/4/6] 干将/圣玄武/唐僧/嫦娥 + 如意宝箱滚经济装备
				11: 5,  // 护卫 [2/4] 仅配 1~2 超级主坦（黑无常/圣玄武/夸父）保前排，不堆多坦拖回合
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "tianjiang_yujian",
			Name: "天将御剑",
			PrimaryBonds: map[int32]int{
				5:  10, // 天将 [1..7] 全程平滑无断档
				9:  8,  // 御剑者 [2/4/6] 绝技增伤+暴击破防
				11: 7,  // 护卫 [2/4/6] 补强主战前排防秒杀
				10: 5,  // 强身者 [2/4/6] 盘古/圣青龙
				12: 4,  // 气修 [2/4/6]
				6:  4,  // 龙守 [2/3/4/6]
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "summoner_linglong",
			Name: "召唤师玲珑",
			PrimaryBonds: map[int32]int{
				2:  10, // 召唤师 [2/4/6/8] 免费召唤玲珑+白嫖法宝（姜子牙/荆轲/嫦娥）
				7:  7,  // 禁地守卫（嫦娥/圣玄武/唐僧/干将）
				11: 7,  // 护卫（圣玄武/黑无常/夸父保前排）
				9:  6,  // 御剑者
				10: 5,  // 强身者（姜子牙）
			},
			CoreTypes: map[int32]int{},
		},
	}
}

// BuildBondComp 为 12 大天缘满级成就构造对应羁绊的定向阵容模板。
func BuildBondComp(bondID int32) *CompTemplate {
	bName := "天缘"
	if bm, ok := protocol.XianYiBonds[bondID]; ok {
		bName = bm.Name
	}
	return &CompTemplate{
		ID:   "bond_" + bName,
		Name: "满级天缘·" + bName,
		PrimaryBonds: map[int32]int{
			bondID: 14,
			11:     6, // 护卫稳前排
			5:      4, // 天将单挂有效
		},
		CoreTypes:  map[int32]int{},
		LockedGoal: true,
	}
}

// PlanRunGoal 结合配置、周积分、境界进度、图鉴缺口与未完成挑战规划本局最优目标。
func PlanRunGoal(cfg config.XianYiDaoZhengConfig, snap *OutsideSnapshot, unlockedDiffs []int32, recentLosses int) RunGoal {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = "auto"
	}
	targetWeek := int32(cfg.TargetWeekScore)
	if targetWeek <= 0 {
		targetWeek = protocol.XianYiOutsideWeekScoreLimit
	}

	maxDiff := int32(1)
	for _, id := range unlockedDiffs {
		if id > maxDiff {
			maxDiff = id
		}
	}
	if snap != nil && snap.Main != nil && snap.Main.JingJieID > maxDiff {
		if len(unlockedDiffs) == 0 {
			maxDiff = snap.Main.JingJieID
		}
	}
	pickSafeDiff := func(drop int32) int32 {
		if drop > protocol.XianYiDiffRewardGapMax-2 {
			drop = protocol.XianYiDiffRewardGapMax - 2
		}
		target := maxDiff - drop
		if target < 1 {
			target = 1
		}
		best := int32(1)
		for _, id := range unlockedDiffs {
			if id <= target && id > best {
				best = id
			}
		}
		if len(unlockedDiffs) == 0 {
			return target
		}
		return best
	}

	weekScore := int32(0)
	if snap != nil && snap.Main != nil {
		weekScore = snap.Main.WeekScore
	}

	cores := buildCoreComps()
	defaultComp := cores[0] // 龙守护卫强攻（高前排坦度+高费主C）

	pickAchievementComp := func() (*CompTemplate, string) {
		if snap == nil || len(snap.UnfinishedChallenge) == 0 {
			return nil, ""
		}
		bondOrder := []int32{6, 5, 7, 11, 2, 9, 10, 12, 3, 4, 8, 1}
		for _, bid := range bondOrder {
			wantType := int32(9) + bid
			for mid := range snap.UnfinishedChallenge {
				if meta, ok := protocol.XianYiChallengeMissions[mid]; ok && meta.Type == wantType {
					return BuildBondComp(bid), "冲挑战·满级" + protocol.XianYiBonds[bid].Name
				}
			}
		}
		return nil, ""
	}

	switch mode {
	case "farm_week":
		return RunGoal{
			DifficultyID:     pickSafeDiff(3),
			Reason:           "稳刷周积分(满额奖励窗口内降3档保S)",
			Comp:             defaultComp,
			PreferCollection: false,
		}
	case "climb":
		return RunGoal{
			DifficultyID:     maxDiff,
			Reason:           "全力冲刺最高境界难度",
			Comp:             defaultComp,
			PreferCollection: false,
		}
	case "achievement":
		achComp, reason := pickAchievementComp()
		if achComp == nil {
			achComp = defaultComp
			reason = "刷图鉴与剩余成就"
		}
		return RunGoal{
			DifficultyID:     pickSafeDiff(6),
			Reason:           reason,
			Comp:             achComp,
			PreferCollection: true,
		}
	default: // auto
		if weekScore < targetWeek {
			if recentLosses > 0 {
				return RunGoal{
					DifficultyID:     pickSafeDiff(int32(recentLosses * 2)),
					Reason:           "降档保S评级稳刷周积分与秘籍经验",
					Comp:             defaultComp,
					PreferCollection: true,
				}
			}
			return RunGoal{
				DifficultyID:     maxDiff,
				Reason:           "周积分未满且状态良好，边冲境边拿满周分",
				Comp:             defaultComp,
				PreferCollection: true,
			}
		}
		// 周分已满：优先状态良好时直接冲最高难度爬境（顺带点亮未收录图鉴）；遇壁垒失利后立即降档稳刷经验/秘籍并定向收割未完成天缘成就！
		if recentLosses == 0 {
			return RunGoal{
				DifficultyID:     maxDiff,
				Reason:           "周分已满，冲击更高境界与外围等级",
				Comp:             defaultComp,
				PreferCollection: true,
			}
		}
		if achComp, reason := pickAchievementComp(); achComp != nil {
			return RunGoal{
				DifficultyID:     pickSafeDiff(int32(recentLosses * 2)),
				Reason:           reason + "（顺刷秘籍经验）",
				Comp:             achComp,
				PreferCollection: true,
			}
		}
		if snap != nil && (len(snap.CollectedEnvs) < len(protocol.XianYiEnvs) || len(snap.CollectedStrategies) < 70) {
			return RunGoal{
				DifficultyID:     pickSafeDiff(int32(recentLosses * 2)),
				Reason:           "降档稳刷秘籍经验并补全图鉴奖励",
				Comp:             defaultComp,
				PreferCollection: true,
			}
		}
		return RunGoal{
			DifficultyID:     pickSafeDiff(3),
			Reason:           "稳态刷秘籍经验升级",
			Comp:             defaultComp,
			PreferCollection: true,
		}
	}
}

// ScoreEnv 为 22 个开局环境评分（高分优先，图鉴模式下对未收录环境加权）。
func ScoreEnv(envID int32, preferCollection bool, collected map[int32]bool) int {
	base := 65
	switch envID {
	case 3: // 三境赐金 (+6/8/12金)
		base = 100
	case 7: // 定品全彩
		base = 98
	case 17: // 七转问道 (7级后每回合+8经验，直通Lv.9/10!)
		base = 97
	case 21: // 六胜加冠 (6连胜送神仙冠冕)
		base = 95
	case 18: // 积势叠阵 (每回合叠三攻+增伤)
		base = 94
	case 1: // 开局双箓 (2灵材自选箱)
		base = 92
	case 14, 15: // 仙棋/神棋启箓
		base = 91
	case 9: // 三徽启局
		base = 90
	case 2: // 二阶金箓 (金炼法宝自选箱)
		base = 89
	case 11: // 积机易价 (刷30次后1金刷新)
		base = 88
	case 4: // 积机得金 (刷20次得30金)
		base = 87
	case 5: // 天元赐子 (开局4费)
		base = 86
	case 22: // 弈徽随缘
		base = 85
	case 12, 13, 16: // 彩色策略系
		base = 82
	case 8: // 幻枰得金
		base = 80
	case 10: // 徽器双赐
		base = 79
	case 6: // 地元赐子
		base = 78
	case 19: // 定品金章 (敌人策略增幅减半)
		base = 76
	case 20: // 定品银章
		base = 72
	}
	if preferCollection && (collected == nil || !collected[envID]) {
		base += 14
	}
	return base
}

// isTrapStrategy 过滤对 AI 风险极高的自残/清场类策略。
func isTrapStrategy(meta protocol.XianYiStrategyMeta) bool {
	switch meta.ID {
	case 34, 37: // 清枰换金、舍金待时
		return true
	}
	for _, bad := range []string{"出售全部弈子", "出售场上和备战席上所有弈子", "立即失去全部金币", "立即扣除", "备战席上仅"} {
		if strings.Contains(meta.Desc, bad) {
			return true
		}
	}
	return false
}

// ScoreStrategy 按阶段 (1/2/3)、策略品质与效果文本评分。
func ScoreStrategy(strategyID int32, stage int8, preferCollection bool, collected map[int32]bool) int {
	meta, ok := protocol.XianYiStrategies[strategyID]
	if !ok {
		return 30
	}
	if isTrapStrategy(meta) {
		return -100
	}
	score := 40
	// 官方 quality_id: 1=彩, 2=金, 3=银
	switch meta.Quality {
	case 1:
		score += 42
	case 2:
		score += 26
	case 3:
		score += 12
	}
	d := meta.Desc
	if strings.Contains(d, "冠冕") || strings.Contains(d, "人口") {
		score += 52
	}
	if strings.Contains(d, "金炼") || strings.Contains(d, "法宝") || strings.Contains(d, "灵材") || strings.Contains(d, "弈徽") {
		score += 26
	}
	// 经济/经验类在阶段 1 收益极高，阶段 3 权重衰减
	if strings.Contains(d, "利息") || strings.Contains(d, "金币") || strings.Contains(d, "经验") || strings.Contains(d, "免费刷新") || strings.Contains(d, "升级") {
		switch {
		case stage <= 1:
			score += 36
		case stage == 2:
			score += 18
		default:
			score += 2
		}
	}
	// 即时战力/坦度/回血类在阶段 2/3 权重大幅上升
	if strings.Contains(d, "伤害加成") || strings.Contains(d, "伤害减免") || strings.Contains(d, "三攻") || strings.Contains(d, "三防") || strings.Contains(d, "生命") || strings.Contains(d, "升星") || strings.Contains(d, "气势") || strings.Contains(d, "暴击") || strings.Contains(d, "护盾") {
		switch {
		case stage <= 1:
			score += 18
		case stage == 2:
			score += 34
		default:
			score += 52
		}
	}
	if preferCollection && (collected == nil || !collected[strategyID]) {
		score += 12
	}
	return score
}

// MaybePivotComp 在阶段 1 中后期根据已有高星弈子与弈徽自适应切到最契合的核心阵容。
func MaybePivotComp(current *CompTemplate, panel *protocol.XianYiMainPanel) *CompTemplate {
	if current == nil || current.LockedGoal || panel == nil {
		return current
	}
	cores := buildCoreComps()
	best := current
	bestScore := compAffinity(current, panel)
	for _, c := range cores {
		sc := compAffinity(c, panel)
		if sc > bestScore+8 {
			bestScore = sc
			best = c
		}
	}
	return best
}

func compAffinity(c *CompTemplate, panel *protocol.XianYiMainPanel) int {
	total := 0
	for _, u := range panel.Units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		mult := int(u.Star) * int(meta.Cost)
		if mult < 1 {
			mult = 1
		}
		for _, bid := range meta.Bonds {
			if w := c.PrimaryBonds[bid]; w > 0 {
				total += w * mult
			}
		}
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.BondID > 0 {
				total += c.PrimaryBonds[em.BondID] * 4
			}
		}
	}
	for _, b := range panel.Bag {
		if em, ok := protocol.XianYiEquips[b.ItemID]; ok && em.BondID > 0 {
			total += c.PrimaryBonds[em.BondID] * 4
		}
	}
	return total
}

// officialUnitStatPower 基于官方 ArrYiZiAttr 实测数值的真实战力模型：
//   Cost 1..5 基础值 = [100, 174, 245, 426, 600]
//   Star 1..3 倍率   = [1.0, 1.5, 2.25]（2星 4费=639，2星 5费=900，远超 3星 1费=225！）
//   前排护卫/主战肉盾额外给坦度系数（黑无常/圣玄武/夸父 实测血量高出同费 40%~55%）
func officialUnitStatPower(meta protocol.XianYiChampionMeta, star int8) int {
	costBase := 100
	switch meta.Cost {
	case 1:
		costBase = 100
	case 2:
		costBase = 174
	case 3:
		costBase = 245
	case 4:
		costBase = 426
	case 5:
		costBase = 600
	}
	starNum := 100
	switch star {
	case 2:
		starNum = 160 // 1.5x 血攻 + 技能阶位跃升
	case 3:
		starNum = 250 // 2.25x 血攻 + 满级技能
	}
	p := costBase * starNum / 100
	if meta.LocType == 2 && meta.Cost >= 4 {
		p = p * 108 / 100 // 4/5 费核心绝伤主C斩杀Boss权重
	}
	return p
}

// UnitBuyScore 评估商店某弈子的购买价值（核心目标：中期稳血过渡，后期全员 2★ 4/5 费主战+核心辅战）。
func UnitBuyScore(yiZiID int32, comp *CompTemplate, panel *protocol.XianYiMainPanel) int {
	meta, ok := protocol.XianYiChampions[yiZiID]
	if !ok {
		return -1
	}
	if comp.NoAssist && meta.PosType == 2 {
		return -1
	}

	// 按官方属性曲线给基础分：4费/5费天然高优先！
	score := 0
	switch meta.Cost {
	case 1:
		score = 10
	case 2:
		score = 18
	case 3:
		score = 32
	case 4:
		score = 68
	case 5:
		score = 96
	}
	// 统计当前已有不同辅战弈子种类，保障 pop>=6 时凑齐 F5/A4 绝不空人口！
	distinctAssist := 0
	seenAssist := make(map[int32]bool)
	for _, u := range panel.Units {
		if um, ook := protocol.XianYiChampions[u.YiZiID]; ook && um.PosType == 2 && !seenAssist[um.YiZiType] {
			seenAssist[um.YiZiType] = true
			distinctAssist++
		}
	}
	needAssist := int(panel.PopMax) - 5
	if needAssist < 0 {
		needAssist = 0
	}
	if meta.PosType == 2 && needAssist > 0 && distinctAssist < needAssist && !seenAssist[meta.YiZiType] {
		score += 55 // 缺辅战人口位时优先补强力辅战，避免 6打8 / 8打9！
	}
	if meta.PosType == 1 && meta.Cost >= 4 {
		score += 14
	}
	if meta.PosType == 2 && meta.Cost >= 4 {
		score += 14 // 帝俊/干将/伏羲/嫦娥/梦瑶/祝融 同样是顶级核心！
	}

	bondHits := 0
	for _, bid := range meta.Bonds {
		if w := comp.PrimaryBonds[bid]; w > 0 {
			score += w * 4
			bondHits++
		}
	}
	// 阶段 1 前期强力打工羁绊（2龙守/2天将/2护卫/2召唤/2禁地）
	if panel.NowStage == 1 {
		for _, bid := range meta.Bonds {
			if bid == 5 || bid == 6 || bid == 11 || bid == 2 || bid == 7 {
				score += 10
			}
		}
	}

	// 统计当前已有同名 1星 / 2星数量（用于合成升星）
	same1, same2, same3 := 0, 0, 0
	onBoard := false
	for _, u := range panel.Units {
		um, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || um.YiZiType != meta.YiZiType {
			continue
		}
		if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
			onBoard = true
		}
		switch u.Star {
		case 1:
			same1++
		case 2:
			same2++
		default:
			same3++
		}
	}
	if same3 > 0 {
		return -10 // 已有三星不再买
	}

	if same1 >= 2 && same2 >= 2 {
		// 差一张合三星！高费优先度极高
		if meta.Cost >= 4 {
			score += 240
		} else if meta.Cost == 3 {
			score += 150
		} else if panel.NowStage <= 2 {
			score += 100
		} else {
			score += 40
		}
	} else if same1 >= 2 {
		// 差一张合二星！
		if meta.Cost >= 4 {
			score += 160
		} else if meta.Cost == 3 {
			score += 95
		} else if panel.NowStage <= 2 || onBoard {
			score += 70
		} else {
			score += 20
		}
	} else if same1 == 1 {
		if meta.Cost >= 4 {
			score += 65 // 4/5 费听牌极高价值！
		} else if meta.Cost == 3 && (bondHits > 0 || onBoard) {
			score += 35
		} else if panel.NowStage == 1 && (bondHits > 0 || meta.PosType == 1) {
			score += 28
		}
	} else if same2 >= 2 && meta.Cost >= 3 && (bondHits > 0 || onBoard) {
		score += 55
	}

	// 阶段 2 中后期与阶段 3：严格屏蔽 1~2 费非核心低价值牌（防止塞满备战席 & 浪费经济）
	if panel.NowStage >= 3 && meta.Cost <= 2 {
		if !onBoard || same1 < 2 {
			return 0
		}
	}
	if panel.NowStage == 2 && panel.NowRound >= 5 && meta.Cost == 1 {
		if !onBoard || same1 < 2 {
			return 0
		}
	}
	if panel.NowStage >= 2 && bondHits == 0 && meta.Cost <= 2 && same1 < 2 {
		return 0
	}
	return score
}

// EvaluateBoard 基于官方真实属性倍率评估一组上阵弈子的综合战力。
func EvaluateBoard(units []protocol.XianYiUnit, comp *CompTemplate) int {
	bondCounts := make(map[int32]int32)
	seenType := make(map[int32]bool)
	total := 0
	tankCount := 0

	for _, u := range units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok {
			continue
		}
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			total += 1200 // 玲珑幻象不占人口
			continue
		}
		total += officialUnitStatPower(meta, u.Star)
		total += len(u.Equips) * 55
		if meta.PosType == 1 && tankPriority(meta) >= 2 {
			tankCount++
		}
		if !seenType[meta.YiZiType] {
			seenType[meta.YiZiType] = true
			for _, bid := range meta.Bonds {
				if bid > 0 {
					bondCounts[bid]++
				}
			}
		}
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.BondID > 0 {
				bondCounts[em.BondID]++
			}
		}
	}

	// 前排最优坦度配比：保留 1~2 名主坦吸收伤害，3 名及以上纯坦则惩罚（避免 3-10 首领 10 回合打不死！）
	if tankCount >= 1 {
		total += 150
	}
	if tankCount >= 3 {
		total -= (tankCount - 2) * 180
	}

	for bid, cnt := range bondCounts {
		bm, ok := protocol.XianYiBonds[bid]
		if !ok {
			continue
		}
		tier := 0
		for _, th := range bm.Thresholds {
			if cnt >= th {
				tier++
			}
		}
		if tier > 0 {
			// 羁绊价值随阶数递增，但不得压倒 2星 4/5费与 1星 1费之间 6~14倍的真实数值鸿沟
			w := 45
			if comp != nil && comp.PrimaryBonds[bid] > 0 {
				w += comp.PrimaryBonds[bid] * 8
			}
			if bid == 6 || bid == 11 || bid == 5 || bid == 2 {
				w += 25 // 龙守/护卫/天将/召唤 实战收益最高
			}
			if tier == len(bm.Thresholds) {
				w += 60 // 满级天缘质变
			}
			total += tier * tier * w
		}
	}
	return total
}

// minRequiredFront 根据当前人口下限保障足够的主战前排数量（防止辅战过多导致主战被秒全灭）。
func minRequiredFront(popMax int8, availableFront int) int {
	want := 1
	switch {
	case popMax <= 2:
		want = int(popMax)
	case popMax <= 4:
		want = int(popMax) - 1
	case popMax <= 6:
		want = 4
	case popMax <= 8:
		want = 5
	default: // 9+ 人口至少 5~6 名主战
		want = 5
	}
	if want > 5 {
		want = 5
	}
	if availableFront < want {
		return availableFront
	}
	return want
}

// SelectBestLineup 从所有可用弈子中选出满足主战<=5（常规人口硬上限，玲珑幻象额外占位）、辅战<=6、总人口<=popMax、保障前排下限且无重名的最优阵容。
func SelectBestLineup(allUnits []protocol.XianYiUnit, popMax int8, comp *CompTemplate) (front []protocol.XianYiUnit, assist []protocol.XianYiUnit) {
	if popMax <= 0 {
		popMax = 1
	}
	bestByType := make(map[int32]protocol.XianYiUnit)
	for _, u := range allUnits {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok {
			continue
		}
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		if comp != nil && comp.NoAssist && meta.PosType == 2 {
			continue
		}
		cur, exists := bestByType[meta.YiZiType]
		if !exists || unitIndividualPower(u) > unitIndividualPower(cur) {
			bestByType[meta.YiZiType] = u
		}
	}

	candidates := make([]protocol.XianYiUnit, 0, len(bestByType))
	availFront := 0
	for _, u := range bestByType {
		candidates = append(candidates, u)
		if protocol.XianYiChampions[u.YiZiID].PosType != 2 {
			availFront++
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		pi, pj := unitIndividualPower(candidates[i]), unitIndividualPower(candidates[j])
		if pi != pj {
			return pi > pj
		}
		return candidates[i].PlayerYiZiID < candidates[j].PlayerYiZiID
	})

	minFront := minRequiredFront(popMax, availFront)
	selected := make([]protocol.XianYiUnit, 0, int(popMax))
	used := make(map[int32]bool)
	frontCnt, assistCnt := 0, 0

	for int8(len(selected)) < popMax {
		remSlots := int(popMax) - len(selected)
		needFront := minFront - frontCnt
		mustPickFront := needFront >= remSlots

		bestIdx := -1
		bestVal := -1 << 30
		for idx, cand := range candidates {
			if used[cand.PlayerYiZiID] {
				continue
			}
			meta := protocol.XianYiChampions[cand.YiZiID]
			if meta.PosType == 2 {
				if mustPickFront || assistCnt >= 6 {
					continue
				}
			} else {
				if frontCnt >= 5 {
					continue
				}
			}
			trial := append(selected, cand)
			val := EvaluateBoard(trial, comp)
			if frontCnt == 0 && meta.PosType == 1 {
				val += 300
			}
			if val > bestVal {
				bestVal = val
				bestIdx = idx
			}
		}
		if bestIdx < 0 {
			break
		}
		pick := candidates[bestIdx]
		used[pick.PlayerYiZiID] = true
		selected = append(selected, pick)
		if protocol.XianYiChampions[pick.YiZiID].PosType == 2 {
			assistCnt++
			assist = append(assist, pick)
		} else {
			frontCnt++
			front = append(front, pick)
		}
	}

	// 前排护卫/高星肉盾排在前面抗伤，脆皮主C排在后排输出
	sort.Slice(front, func(i, j int) bool {
		mi := protocol.XianYiChampions[front[i].YiZiID]
		mj := protocol.XianYiChampions[front[j].YiZiID]
		ti := tankPriority(mi)
		tj := tankPriority(mj)
		if ti != tj {
			return ti > tj
		}
		pi := officialUnitStatPower(mi, front[i].Star)
		pj := officialUnitStatPower(mj, front[j].Star)
		if pi != pj {
			return pi > pj
		}
		return front[i].PlayerYiZiID < front[j].PlayerYiZiID
	})
	return front, assist
}

func tankPriority(m protocol.XianYiChampionMeta) int {
	if m.LocType == 3 { // 专职护卫坦克（黑无常/圣玄武/夸父/金吒/牡丹仙子/西门小吹/何仙姑）
		return 3
	}
	for _, b := range m.Bonds {
		if b == 11 { // 护卫羁绊
			return 2
		}
	}
	if m.LocType == 1 { // 普伤半肉战士（盘古/圣青龙/杨戬/小白龙/仙黄天化）
		return 1
	}
	return 0 // 绝伤后排主C
}

func unitIndividualPower(u protocol.XianYiUnit) int {
	meta, ok := protocol.XianYiChampions[u.YiZiID]
	if !ok {
		return 0
	}
	return officialUnitStatPower(meta, u.Star) + len(u.Equips)*55
}

// ChooseChestItem 为自选宝箱挑选最有价值的选项（冠冕材料 > T0金炼 > 匹配弈徽 > 主C/主坦神装 > 灵材 > 高费弈子）。
func ChooseChestItem(chest protocol.XianYiLootChest, comp *CompTemplate, panel *protocol.XianYiMainPanel) int32 {
	if len(chest.StashItems) == 0 {
		return 0
	}
	bestID := chest.StashItems[0].ItemID
	bestScore := -1
	carry := PickMainCarry(panel.Units, comp)
	bagMats := make(map[int32]int)
	for _, b := range panel.Bag {
		bagMats[b.ItemID]++
	}

	for _, opt := range chest.StashItems {
		sc := 10
		if opt.ItemID == 11123 || opt.ItemID == 11124 { // 仙棋 / 神棋
			sc += 130
		}
		if eq, ok := protocol.XianYiEquips[opt.ItemID]; ok {
			switch eq.TypeID {
			case 3: // 金炼法宝：玄黄宝塔/山河社稷图/盘古幡/南明离火剑/崆峒龙印 极强
				sc += 105
				if eq.ID == 11113 || eq.ID == 11114 || eq.ID == 11111 || eq.ID == 11108 || eq.ID == 11122 {
					sc += 25
				}
			case 4: // 弈徽
				sc += 65
				if comp != nil && eq.BondID > 0 {
					sc += comp.PrimaryBonds[eq.BondID] * 9
				}
			case 2: // 基础法宝
				sc += 78
				if eq.ID == 11098 || eq.ID == 11099 || eq.ID == 11096 || eq.ID == 11093 || eq.ID == 11107 {
					sc += 20
				}
				if carry != nil && isRecommendedEquip(carry.YiZiID, eq.ID) {
					sc += 30
				}
			case 1: // 灵材：优先能合成玄黄宝塔/山河社稷图/盘古幡/南明离火剑或主C推荐装
				sc += 30
				for matID := range bagMats {
					if crafted, ok := protocol.XianYiFindCraftResult(matID, eq.ID); ok {
						if crafted.ID == 11098 || crafted.ID == 11099 || crafted.ID == 11096 || crafted.ID == 11093 || crafted.ID == 11107 {
							sc += 42
						}
						if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) {
							sc += 35
						}
					}
				}
				if eq.ID == 11088 || eq.ID == 11089 || eq.ID == 11090 { // 三攻/三防/生命灵材泛用最强
					sc += 10
				}
			}
		} else if _, ok := protocol.XianYiChampions[opt.ItemID]; ok {
			sc += UnitBuyScore(opt.ItemID, comp, panel)
		}
		if sc > bestScore {
			bestScore = sc
			bestID = opt.ItemID
		}
	}
	return bestID
}

// PickMainCarry 从当前已上阵（非玲珑）弈子中挑选第一主 C（高费高星输出位优先）。
func PickMainCarry(units []protocol.XianYiUnit, comp *CompTemplate) *protocol.XianYiUnit {
	var best *protocol.XianYiUnit
	bestScore := -1
	for i := range units {
		u := &units[i]
		if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
			continue
		}
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		sc := officialUnitStatPower(meta, u.Star)
		if meta.LocType == 2 { // 绝伤核心输出
			sc += 120
		} else if meta.LocType == 1 { // 普攻战士输出
			sc += 90
		} else if meta.LocType == 3 { // 护卫坦克不抢纯输出装
			sc -= 140
		}
		if meta.PosType == 1 {
			sc += 40
		}
		if comp != nil {
			for _, bid := range meta.Bonds {
				sc += comp.PrimaryBonds[bid] * 6
			}
		}
		if sc > bestScore {
			bestScore = sc
			best = u
		}
	}
	return best
}

// PickMainTank 从当前已上阵主战（ZONE_FRONT、非玲珑）弈子中挑选第一主坦（玄黄宝塔/山河社稷图/八卦仙衣最佳载体）。
func PickMainTank(units []protocol.XianYiUnit) *protocol.XianYiUnit {
	var best *protocol.XianYiUnit
	bestScore := -1
	for i := range units {
		u := &units[i]
		if u.Zone != protocol.XianYiZoneFront {
			continue
		}
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		sc := officialUnitStatPower(meta, u.Star) + tankPriority(meta)*260
		if sc > bestScore {
			bestScore = sc
			best = u
		}
	}
	return best
}

func isRecommendedEquip(yiZiID, equipID int32) bool {
	meta, ok := protocol.XianYiChampions[yiZiID]
	if !ok {
		return false
	}
	for _, rec := range protocol.XianYiRecommendedEquips[meta.YiZiType] {
		if rec == equipID {
			return true
		}
	}
	return false
}
