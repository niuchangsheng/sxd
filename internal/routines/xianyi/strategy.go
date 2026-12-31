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
	PrimaryBonds map[int32]int // bond_id -> 权重 (1..10)
	CoreTypes    map[int32]int // YiZiType -> 额外偏好分 (1..30)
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

// buildCoreComps 构造经过数据表验证的 3 套 S 级高胜率自适应模板。
func buildCoreComps() []*CompTemplate {
	return []*CompTemplate{
		{
			ID:   "tianjiang_yujian",
			Name: "天将御剑",
			PrimaryBonds: map[int32]int{
				5:  10, // 天将 [1..7] 全程平滑无断档
				9:  7,  // 御剑者 [2/4/6] 绝技增伤+破防
				12: 5,  // 气修 [2/4/6] 气势加速
				10: 4,  // 强身者 [2/4/6]
				6:  3,  // 龙守 [2/3/4/6] 兼顾白虎联动
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "summoner_linglong",
			Name: "召唤师玲珑",
			PrimaryBonds: map[int32]int{
				2:  10, // 召唤师 [2/4/6/8] 免费召唤玲珑+白嫖法宝
				9:  6,  // 御剑者
				12: 6,  // 气修
				7:  4,  // 禁地守卫（嫦娥联动如意宝箱）
				10: 3,  // 强身者
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "dragon_forbidden",
			Name: "龙守禁地",
			PrimaryBonds: map[int32]int{
				6:  10, // 龙守 [2/3/4/6] 神龙幻象橙龙珠
				7:  9,  // 禁地守卫 [2/3/4/6] 如意宝箱爆经济装备
				10: 5,  // 强身者
				8:  4,  // 征服者
				11: 4,  // 护卫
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
			5:      4, // 天将单挂也有效
			12:     3, // 气修补频率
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
		// 仅使用 unlockedDiffs 中确实存在的最高难度
		if len(unlockedDiffs) == 0 {
			maxDiff = snap.Main.JingJieID
		}
	}
	pickSafeDiff := func(drop int32) int32 {
		if drop > protocol.XianYiDiffRewardGapMax-2 {
			drop = protocol.XianYiDiffRewardGapMax - 2 // 保证在满奖励 10 级窗口内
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
	defaultComp := cores[0] // 天将御剑

	// 查找未完成的天缘满级挑战 (type 10..21 -> bond 1..12)
	pickAchievementComp := func() (*CompTemplate, string) {
		if snap == nil || len(snap.UnfinishedChallenge) == 0 {
			return nil, ""
		}
		// 优先做最强且最容易满级的天缘（天将5、修者3、神通者4、龙守6、禁地守卫7、召唤师2、御剑9、强身10、气修12、征服8、护卫11、御兽1）
		bondOrder := []int32{5, 3, 4, 6, 7, 2, 9, 10, 12, 8, 11, 1}
		for _, bid := range bondOrder {
			wantType := int32(9) + bid // type 10 = bond 1 .. type 21 = bond 12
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
			DifficultyID:     pickSafeDiff(4),
			Reason:           "稳刷周积分",
			Comp:             defaultComp,
			PreferCollection: true,
			WantEndless:      cfg.PlayEndless,
		}
	case "climb":
		return RunGoal{
			DifficultyID:     maxDiff,
			Reason:           "冲击最高难度升境",
			Comp:             defaultComp,
			PreferCollection: false,
			WantEndless:      cfg.PlayEndless,
		}
	case "achievement":
		if comp, reason := pickAchievementComp(); comp != nil {
			return RunGoal{
				DifficultyID:     pickSafeDiff(5),
				Reason:           reason,
				Comp:             comp,
				PreferCollection: true,
				WantEndless:      false,
			}
		}
		return RunGoal{
			DifficultyID:     pickSafeDiff(4),
			Reason:           "图鉴与常规成就收集",
			Comp:             defaultComp,
			PreferCollection: true,
			WantEndless:      cfg.PlayEndless,
		}
	default: // "auto": 收益最大化综合调度
		if weekScore < targetWeek {
			if recentLosses == 0 {
				return RunGoal{
					DifficultyID:     maxDiff,
					Reason:           "周积分未满且状态良好，边冲境边拿满周分",
					Comp:             defaultComp,
					PreferCollection: maxDiff <= 25,
					WantEndless:      cfg.PlayEndless,
				}
			}
			return RunGoal{
				DifficultyID:     pickSafeDiff(int32(recentLosses * 3)),
				Reason:           "降档保S评级稳刷周积分与秘籍经验",
				Comp:             defaultComp,
				PreferCollection: true,
				WantEndless:      false,
			}
		}
		// 周积分已满 10,000：若近期未连续失利且未达最高境，优先冲境；否则转入挑战成就/图鉴收割
		if maxDiff < 197 && recentLosses < 2 {
			return RunGoal{
				DifficultyID:     maxDiff,
				Reason:           "周分已满，冲击更高境界段位",
				Comp:             defaultComp,
				PreferCollection: false,
				WantEndless:      cfg.PlayEndless,
			}
		}
		if comp, reason := pickAchievementComp(); comp != nil {
			return RunGoal{
				DifficultyID:     pickSafeDiff(5),
				Reason:           reason,
				Comp:             comp,
				PreferCollection: true,
				WantEndless:      false,
			}
		}
		return RunGoal{
			DifficultyID:     pickSafeDiff(4),
			Reason:           "刷秘籍经验与图鉴收集",
			Comp:             defaultComp,
			PreferCollection: true,
			WantEndless:      cfg.PlayEndless,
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
	case 17: // 七转问道 (7级后每回合+8经验)
		base = 96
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
		base += 18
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
		score += 40
	case 2:
		score += 26
	case 3:
		score += 12
	}
	d := meta.Desc
	if strings.Contains(d, "冠冕") || strings.Contains(d, "人口") {
		score += 48
	}
	if strings.Contains(d, "金炼") || strings.Contains(d, "法宝") || strings.Contains(d, "灵材") || strings.Contains(d, "弈徽") {
		score += 24
	}
	// 经济/经验类在阶段 1 收益极高，阶段 3 权重衰减
	if strings.Contains(d, "利息") || strings.Contains(d, "金币") || strings.Contains(d, "经验") || strings.Contains(d, "免费刷新") || strings.Contains(d, "升级") {
		switch {
		case stage <= 1:
			score += 36
		case stage == 2:
			score += 18
		default:
			score += 4
		}
	}
	// 即时战力类在阶段 2/3 权重上升
	if strings.Contains(d, "伤害加成") || strings.Contains(d, "伤害减免") || strings.Contains(d, "三攻") || strings.Contains(d, "三防") || strings.Contains(d, "生命") || strings.Contains(d, "升星") || strings.Contains(d, "气势") || strings.Contains(d, "暴击") {
		switch {
		case stage <= 1:
			score += 18
		case stage == 2:
			score += 30
		default:
			score += 44
		}
	}
	if preferCollection && (collected == nil || !collected[strategyID]) {
		score += 18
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
		if sc > bestScore+6 {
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
		mult := int(u.Star)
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
				total += c.PrimaryBonds[em.BondID] * 3
			}
		}
	}
	for _, b := range panel.Bag {
		if em, ok := protocol.XianYiEquips[b.ItemID]; ok && em.BondID > 0 {
			total += c.PrimaryBonds[em.BondID] * 3
		}
	}
	return total
}

// UnitBuyScore 评估商店某弈子的购买价值（考虑对子/升星、核心羁绊、费用与阶段）。
func UnitBuyScore(yiZiID int32, comp *CompTemplate, panel *protocol.XianYiMainPanel) int {
	meta, ok := protocol.XianYiChampions[yiZiID]
	if !ok {
		return -1
	}
	if comp.NoAssist && meta.PosType == 2 {
		return -1
	}

	score := int(meta.Cost) * 6
	bondHits := 0
	for _, bid := range meta.Bonds {
		if w := comp.PrimaryBonds[bid]; w > 0 {
			score += w * 4
			bondHits++
		}
	}
	// 前期 2 召唤 / 2 禁地守卫 / 2 天将 强力打工加权
	if panel.NowStage == 1 {
		for _, bid := range meta.Bonds {
			if bid == 5 || bid == 2 || bid == 7 {
				score += 10
			}
		}
	}

	// 统计当前已有同名 1星 / 2星数量（用于合成升星）
	same1, same2, same3 := 0, 0, 0
	for _, u := range panel.Units {
		um, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || um.YiZiType != meta.YiZiType {
			continue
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
		score += 160 // 差一张合三星！
	} else if same1 >= 2 {
		score += 85 // 差一张合二星！
	} else if same2 >= 2 && bondHits > 0 {
		score += 55 // 追三星进度
	} else if same1 == 1 && (bondHits > 0 || panel.NowStage == 1) {
		score += 28 // 对子潜力
	}

	// 中后期过滤与阵容完全无关的 1~2 费杂牌
	if panel.NowStage >= 2 && bondHits == 0 && meta.Cost <= 2 && same1 < 2 {
		return 0
	}
	return score
}

// EvaluateBoard 评估一组上阵弈子的综合战力（单卡星级×费用 + 羁绊阶数加成 + 装备加成）。
func EvaluateBoard(units []protocol.XianYiUnit, comp *CompTemplate) int {
	bondCounts := make(map[int32]int32)
	seenType := make(map[int32]bool)
	total := 0

	for _, u := range units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok {
			continue
		}
		starMult := 10
		switch u.Star {
		case 2:
			starMult = 22
		case 3:
			starMult = 48
		}
		total += starMult * (int(meta.Cost) + 2)
		total += len(u.Equips) * 14
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			total += 500 // 玲珑幻象不可下阵
			continue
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
			w := 12
			if comp != nil && comp.PrimaryBonds[bid] > 0 {
				w += comp.PrimaryBonds[bid] * 3
			}
			// 满级天缘额外巨大加权
			if tier == len(bm.Thresholds) {
				w += 25
			}
			total += tier * tier * w
		}
	}
	return total
}

// SelectBestLineup 从所有可用弈子中贪心选出满足主战<=6、辅战<=6、总人口<=popMax 且无重名的最优阵容。
func SelectBestLineup(allUnits []protocol.XianYiUnit, popMax int8, comp *CompTemplate) (front []protocol.XianYiUnit, assist []protocol.XianYiUnit) {
	if popMax <= 0 {
		popMax = 1
	}
	// 每种 YiZiType 只保留星级/装备最强的 1 份作为上阵候选（玲珑幻象单独保留不计人口）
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
	for _, u := range bestByType {
		candidates = append(candidates, u)
	}
	// 按个体战力降序初排，保证确定性
	sort.Slice(candidates, func(i, j int) bool {
		pi, pj := unitIndividualPower(candidates[i]), unitIndividualPower(candidates[j])
		if pi != pj {
			return pi > pj
		}
		return candidates[i].PlayerYiZiID < candidates[j].PlayerYiZiID
	})

	selected := make([]protocol.XianYiUnit, 0, int(popMax))
	used := make(map[int32]bool)
	frontCnt, assistCnt := 0, 0

	// 保证至少 1 名主战弈子（服务端要求 NO_YI_ZI_IN_FRONT）
	for int8(len(selected)) < popMax {
		bestIdx := -1
		bestVal := -1 << 30
		for idx, cand := range candidates {
			if used[cand.PlayerYiZiID] {
				continue
			}
			meta := protocol.XianYiChampions[cand.YiZiID]
			if meta.PosType == 2 {
				if assistCnt >= 6 || (frontCnt == 0 && int8(len(selected)) == popMax-1) {
					continue
				}
			} else {
				if frontCnt >= 6 {
					continue
				}
			}
			trial := append(selected, cand)
			val := EvaluateBoard(trial, comp)
			// 确保首名必选主战
			if frontCnt == 0 && meta.PosType == 1 {
				val += 200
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

	// 前排护卫/高星肉盾排在前面，脆皮主C排在后面
	sort.Slice(front, func(i, j int) bool {
		mi := protocol.XianYiChampions[front[i].YiZiID]
		mj := protocol.XianYiChampions[front[j].YiZiID]
		ti := tankPriority(mi)
		tj := tankPriority(mj)
		if ti != tj {
			return ti > tj
		}
		return front[i].PlayerYiZiID < front[j].PlayerYiZiID
	})
	return front, assist
}

func tankPriority(m protocol.XianYiChampionMeta) int {
	if m.LocType == 3 { // 护卫
		return 3
	}
	for _, b := range m.Bonds {
		if b == 11 { // 护卫羁绊
			return 2
		}
	}
	if m.LocType == 1 { // 普伤半肉
		return 1
	}
	return 0 // 绝伤后排主C
}

func unitIndividualPower(u protocol.XianYiUnit) int {
	meta, ok := protocol.XianYiChampions[u.YiZiID]
	if !ok {
		return 0
	}
	return int(u.Star)*100 + int(meta.Cost)*18 + len(u.Equips)*15
}

// ChooseChestItem 为自选宝箱挑选最有价值的选项（冠冕材料 > 匹配弈徽 > 主C推荐法宝/灵材 > 高星弈子）。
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
			sc += 120
		}
		if eq, ok := protocol.XianYiEquips[opt.ItemID]; ok {
			switch eq.TypeID {
			case 3: // 金炼法宝
				sc += 95
			case 4: // 弈徽
				sc += 60
				if comp != nil && eq.BondID > 0 {
					sc += comp.PrimaryBonds[eq.BondID] * 8
				}
			case 2: // 基础法宝
				sc += 75
				if carry != nil && isRecommendedEquip(carry.YiZiID, eq.ID) {
					sc += 35
				}
			case 1: // 灵材：若能与背包灵材合成主C推荐法宝则大幅加分
				sc += 30
				if carry != nil {
					for matID := range bagMats {
						if crafted, ok := protocol.XianYiFindCraftResult(matID, eq.ID); ok && isRecommendedEquip(carry.YiZiID, crafted.ID) {
							sc += 45
						}
					}
				}
				if eq.ID == 11088 || eq.ID == 11092 { // 三攻/气势通用性强
					sc += 8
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

// PickMainCarry 从当前已上阵（非玲珑）弈子中挑选第一主 C。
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
		sc := int(u.Star)*120 + int(meta.Cost)*30
		if meta.PosType == 1 {
			sc += 25 // 主战优先吃输出装
		}
		if meta.LocType == 2 || meta.LocType == 1 {
			sc += 15
		}
		if comp != nil {
			for _, bid := range meta.Bonds {
				sc += comp.PrimaryBonds[bid] * 5
			}
		}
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
