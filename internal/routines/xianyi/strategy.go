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

// BoardQuality 描述当前棋盘真实战力成熟度（用于决定 8 级稳血 vs 冲 9 级 vs 3 阶段锁血）。
type BoardQuality struct {
	DeployedCount   int
	DeployedFront   int
	DeployedAssist  int
	DeployedHi45    int
	Deployed2Star   int
	Deployed2StarHi int
	BenchCount      int
	MaxBondTier     int
}

// AssessBoardQuality 评估当前面板的场上质量与备战席占用。
func AssessBoardQuality(panel *protocol.XianYiMainPanel) BoardQuality {
	var q BoardQuality
	if panel == nil {
		return q
	}
	bondCounts := make(map[int32]int32)
	seenType := make(map[int32]bool)
	for _, u := range panel.Units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok {
			continue
		}
		if u.Zone == protocol.XianYiZoneBench {
			q.BenchCount++
			continue
		}
		if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
			continue
		}
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		q.DeployedCount++
		if u.Zone == protocol.XianYiZoneFront {
			q.DeployedFront++
		} else {
			q.DeployedAssist++
		}
		if meta.Cost >= 4 {
			q.DeployedHi45++
		}
		if u.Star >= 2 {
			q.Deployed2Star++
			if meta.Cost >= 4 {
				q.Deployed2StarHi++
			}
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
		if tier > q.MaxBondTier {
			q.MaxBondTier = tier
		}
	}
	return q
}

// xianYiCumLevelExp 官方 r398-01 ObjLevel 累计升级经验门槛（实测 main_panel_info.game_exp 为累计总经验）：
// 每级增量 = [2:2, 3:4, 4:8, 5:16, 6:28, 7:42, 8:60, 9:78, 10:98]。
var xianYiCumLevelExp = map[int8]int32{
	1:  0,
	2:  2,
	3:  6,
	4:  14,
	5:  30,
	6:  58,
	7:  100,
	8:  160,
	9:  238,
	10: 336,
}

// ExpToNextLevel 计算当前等级升到下一级还需多少经验（以及对应所需金币，每 4 金币 = 4 经验）。
func ExpToNextLevel(level int8, gameExp int32) (needExp int32, goldNeeded int32) {
	if level >= 10 {
		return 0, 0
	}
	req, ok := xianYiCumLevelExp[level+1]
	if !ok || req <= 0 {
		return 0, 0
	}
	need := req - gameExp
	if need <= 0 {
		return 0, 0
	}
	clicks := (need + 3) / 4
	return need, clicks * 4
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
		11103, 11118, // 通天神火柱（每回合加生命上限+暴击）
		11089, 11090: // 三防/生命灵材（生死局残件给主坦）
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
		11107, 11122, // 崆峒龙印（每回合回气势+绝技连击）
		11088, 11091, 11092: // 三攻/暴击/气势灵材（生死局残件给主C）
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

// buildCoreComps 构造 6 套权重均衡（每套总权重统一为 34）的 4/5 费高强度流派，
// 彻底消除默认模板权重偏心，让 AI 真正根据商店来牌与弈徽自由转阵。
func buildCoreComps() []*CompTemplate {
	return []*CompTemplate{
		{
			ID:   "dragon_sword_burst",
			Name: "龙守御剑",
			PrimaryBonds: map[int32]int{
				6:  10, // 龙守（羲和/圣青龙/白虎/小白龙）
				9:  9,  // 御剑者（帝俊/干将/伏羲/荆轲/轩辕黄帝）
				10: 7,  // 强身者（姜子牙/盘古/圣青龙）
				11: 5,  // 护卫（黑无常/圣玄武/夸父单主坦）
				5:  3,  // 天将挂件
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "forbidden_guard_econ",
			Name: "禁地御剑",
			PrimaryBonds: map[int32]int{
				7:  10, // 禁地守卫（干将/唐僧/圣玄武/嫦娥，滚宝箱装备打3-10极强）
				9:  8,  // 御剑者（干将/帝俊/伏羲/轩辕）
				11: 7,  // 护卫（圣玄武/黑无常/祝融）
				4:  5,  // 神通者（唐僧/祝融）
				12: 4,  // 气修（唐僧/梦瑶）
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "summoner_linglong",
			Name: "召唤师玲珑",
			PrimaryBonds: map[int32]int{
				2:  10, // 召唤师（姜子牙/荆轲/嫦娥，白嫖玲珑幻象多打1人）
				7:  7,  // 禁地守卫（嫦娥/圣玄武/干将/唐僧）
				11: 7,  // 护卫（圣玄武/黑无常）
				10: 5,  // 强身者（姜子牙/圣青龙）
				9:  5,  // 御剑者（荆轲/干将）
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "tianjiang_carry",
			Name: "天将强攻",
			PrimaryBonds: map[int32]int{
				5:  10, // 天将（帝俊/伏羲/盘古/白虎，全程平滑无断档）
				9:  8,  // 御剑者（帝俊/伏羲/干将）
				10: 7,  // 强身者（盘古/圣青龙/姜子牙）
				11: 5,  // 护卫（黑无常/夸父）
				1:  4,  // 御兽者（黑无常/夸父/伏羲联动）
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "beast_guard_tank",
			Name: "御兽护卫",
			PrimaryBonds: map[int32]int{
				1:  10, // 御兽者（黑无常/夸父/伏羲，高血叠属性）
				11: 9,  // 护卫（黑无常/夸父/圣玄武/祝融）
				5:  7,  // 天将（伏羲/帝俊/盘古）
				9:  5,  // 御剑者（伏羲/帝俊/干将）
				4:  3,  // 神通者（祝融/唐僧）
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "flex_high_cost",
			Name: "高费拼多多",
			PrimaryBonds: map[int32]int{
				6:  6,
				7:  6,
				5:  6,
				9:  6,
				10: 5,
				11: 5,
			},
			CoreTypes: map[int32]int{},
		},
	}
}

// BuildBondComp 为指定天缘构建定向冲满级羁绊的成就阵容模板。
func BuildBondComp(bondID int32) *CompTemplate {
	b := protocol.XianYiBonds[bondID]
	name := "满级天缘"
	if b.Name != "" {
		name = "满级天缘·" + b.Name
	}
	return &CompTemplate{
		ID:   "bond_" + b.Name,
		Name: name,
		PrimaryBonds: map[int32]int{
			bondID: 14,
			11:     5,
			9:      4,
			10:     4,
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
	// 初始开局使用「高费拼多多」作为中性起点，让阶段 1~2 完全按发牌员与弈徽自然定阵！
	defaultComp := cores[len(cores)-1]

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
		if recentLosses == 0 {
			return RunGoal{
				DifficultyID:     maxDiff,
				Reason:           "周分已满，冲击更高境界与外围等级",
				Comp:             defaultComp,
				PreferCollection: true,
			}
		}
		if recentLosses == 1 {
			if achComp, reason := pickAchievementComp(); achComp != nil {
				return RunGoal{
					DifficultyID:     pickSafeDiff(int32(recentLosses * 2)),
					Reason:           reason + "（顺刷秘籍经验）",
					Comp:             achComp,
					PreferCollection: true,
				}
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

// MaybePivotComp 根据已到手的高星 4/5 费核心与弈徽，动态切到最契合的核心流派。
// 支持在 1-6 / 2-2 / 2-6 / 3-1 多次评估，并使用滞回阈值防止来回震荡。
func MaybePivotComp(current *CompTemplate, panel *protocol.XianYiMainPanel) *CompTemplate {
	if current == nil || current.LockedGoal || panel == nil {
		return current
	}
	cores := buildCoreComps()
	curScore := compAffinity(current, panel)
	best := current
	bestScore := curScore

	// 从「高费拼多多」切向明确单核体系阈值较低；已在明确体系间切换需显著领先 (+15% 且 +18 分)
	for _, c := range cores {
		if c.ID == current.ID {
			continue
		}
		sc := compAffinity(c, panel)
		need := curScore + curScore*15/100 + 18
		if current.ID == "flex_high_cost" {
			need = curScore + 12
		}
		if sc >= need && sc > bestScore {
			bestScore = sc
			best = c
		}
	}
	return best
}

// compAffinity 衡量当前已有弈子（重权 4/5 费与 2★+）和弈徽对某流派的真实契合度。
func compAffinity(c *CompTemplate, panel *protocol.XianYiMainPanel) int {
	total := 0
	bondSeen := make(map[int32]map[int32]bool)
	for _, u := range panel.Units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		// 高费高星权重按 star^2 * cost^2 放大，彻底防止 1★ 1~2 费打工仔把后期方向锁死！
		starW := 1
		switch u.Star {
		case 2:
			starW = 4
		case 3:
			starW = 10
		}
		costW := int(meta.Cost)
		if meta.Cost >= 4 {
			costW = int(meta.Cost) * 2 // 4费=8, 5费=10
		}
		if panel.NowStage >= 2 && meta.Cost <= 2 && u.Star == 1 {
			costW = 0 // 阶段2+的1星低费打工仔不参与定阵投票
		}
		mult := starW * costW
		if mult > 0 {
			for _, bid := range meta.Bonds {
				if w := c.PrimaryBonds[bid]; w > 0 {
					total += w * mult
					if bondSeen[bid] == nil {
						bondSeen[bid] = make(map[int32]bool)
					}
					bondSeen[bid][meta.YiZiType] = true
				}
			}
		}
		// 装备上的弈徽是极强的转阵信号
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.BondID > 0 {
				total += c.PrimaryBonds[em.BondID] * 14
			}
		}
	}
	for _, b := range panel.Bag {
		if em, ok := protocol.XianYiEquips[b.ItemID]; ok && em.BondID > 0 {
			total += c.PrimaryBonds[em.BondID] * 14
		}
	}
	// 奖励同流派内已凑出多个不同主羁绊单位（成型度）
	for bid, types := range bondSeen {
		if len(types) >= 2 && c.PrimaryBonds[bid] >= 8 {
			total += len(types) * c.PrimaryBonds[bid] * 3
		}
	}
	return total
}

// officialUnitStatPower 基于官方 ArrYiZiAttr 实测数值的真实战力模型：
//   Cost 1..5 基础值 = [100, 174, 245, 426, 600]
//   Star 1..3 倍率   = [1.0, 1.5, 2.25]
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

// boardBondCounts 统计当前场上已激活的各羁绊唯一弈子数（含弈徽）。
func boardBondCounts(units []protocol.XianYiUnit) (map[int32]int32, map[int32]bool) {
	counts := make(map[int32]int32)
	seen := make(map[int32]bool)
	for _, u := range units {
		if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
			continue
		}
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		if !seen[meta.YiZiType] {
			seen[meta.YiZiType] = true
			for _, bid := range meta.Bonds {
				if bid > 0 {
					counts[bid]++
				}
			}
		}
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.BondID > 0 {
				counts[em.BondID]++
			}
		}
	}
	return counts, seen
}

// countPanelEmblems 统计当前已穿戴与背包中各羁绊弈徽数量。
func countPanelEmblems(panel *protocol.XianYiMainPanel) map[int32]int {
	res := make(map[int32]int)
	if panel == nil {
		return res
	}
	for _, u := range panel.Units {
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.BondID > 0 {
				res[em.BondID]++
			}
		}
	}
	for _, b := range panel.Bag {
		if em, ok := protocol.XianYiEquips[b.ItemID]; ok && em.BondID > 0 {
			res[em.BondID]++
		}
	}
	return res
}

// maxBondSpikeBonus 按官方 r398-01 满级天缘真实收益、弈子费用结构、主战5人上限与弈徽数量，
// 精准区分「真质变满级天缘」与「伪满级陷阱」：
//   - T0 无条件真质变：6御剑(+50%绝技+20%破防，0张1~2费)、4修者/4神通(仅4人口)
//   - T1 有弈徽或早成型真质变：有徽6龙守(每回合2颗Lv.10橙龙珠)、阶段2~3-5早6禁地(3倍充能滚金炼)、有徽6强身、双徽8召唤
//   - T2 避免硬追满级：6护卫(3-10缺输出超时 -> 负分惩罚)、7天将(仅+5%减伤 -> 0分)、无徽8召唤/8御兽
func maxBondSpikeBonus(bid int32, emblemCount int, stage, round int8) int {
	switch bid {
	case 9: // 6御剑者：5张4/5费 + 1张3费，0张1/2费，绝技+50%且暴击无视20%三防（上限<=360，绝不压倒5费/2★4费）
		return 320
	case 3, 4: // 4修者 / 4神通者：仅占4人口，高性价比副天缘
		return 220
	case 6: // 6龙守：有>=1弈徽避开主战5人卡位与1费金明成
		if emblemCount >= 1 {
			return 360
		}
		return 100
	case 7: // 6禁地守卫：纯经济宝箱羁绊（局内0战斗属性！），无弈徽坚决给0分防踢掉4/5费主力；仅早有弈徽给温和加分
		if emblemCount >= 1 && (stage <= 2 || (stage == 3 && round <= 3)) {
			return 180
		}
		return 0
	case 10: // 6强身者：商店8张全主战，必须有>=1强身弈徽给辅战才能凑出
		if emblemCount >= 1 {
			return 320
		}
		return 0
	case 2: // 8召唤师：双弈徽让玲珑白嫖3金炼且不带1费垃圾；无徽硬占8格必暴毙
		if emblemCount >= 2 {
			return 380
		}
		return 20
	case 12: // 6气修
		if emblemCount >= 1 {
			return 240
		}
		return 80
	case 1: // 8御兽者
		if emblemCount >= 2 {
			return 240
		}
		return 0
	case 8: // 6征服者
		if emblemCount >= 1 {
			return 160
		}
		return 20
	case 5: // 7天将：第7档仅+5%减伤，不要硬塞低费拖后腿
		return 0
	case 11: // 6护卫：5护卫主战严重缺输出导致3-10超时，明确惩罚，停2/4护卫即可！
		return -120
	default:
		return 60
	}
}

// bondThresholdDeltaBonus 计算买入一张未上场新弈子后，是否能立刻跨过关键羁绊阶位门槛（如 1->2, 3->4, 5->6）。
func bondThresholdDeltaBonus(meta protocol.XianYiChampionMeta, comp *CompTemplate, boardCounts map[int32]int32, onBoardTypes map[int32]bool, emblemCounts map[int32]int, stage, round int8) int {
	if onBoardTypes[meta.YiZiType] {
		return 0
	}
	bonus := 0
	for _, bid := range meta.Bonds {
		if bid <= 0 {
			continue
		}
		bm, ok := protocol.XianYiBonds[bid]
		if !ok {
			continue
		}
		cur := boardCounts[bid]
		next := cur + 1
		curTier, nextTier := 0, 0
		for _, th := range bm.Thresholds {
			if cur >= th {
				curTier++
			}
			if next >= th {
				nextTier++
			}
		}
		if nextTier > curTier {
			var add int
			if comp != nil && comp.PrimaryBonds[bid] > 0 {
				add = 24 + nextTier*16 + comp.PrimaryBonds[bid]*3
			} else if nextTier >= 2 {
				add = 18 + nextTier*10
			} else {
				add = 10 // 非主羁绊 2 件小挂件轻微加分，不压倒反堵塞规则
			}
			if nextTier == len(bm.Thresholds) {
				spike := maxBondSpikeBonus(bid, emblemCounts[bid], stage, round)
				if spike >= 300 {
					add += 65 // 真质变满级天缘（如6御剑/有徽6龙守/早6禁地/双徽8召唤）高优先拿下！
				} else if spike >= 180 {
					add += 35
				} else if spike <= 0 {
					add = 0 // 6护卫/7天将/无徽8御兽等伪满级不给买牌溢价
				}
			}
			bonus += add
		}
	}
	return bonus
}

// UnitBuyScore 评估商店某弈子的购买价值：
//   - 阶段 1：高权任意对子合 2★ 打工稳血 + 2 羁绊过渡；
//   - 阶段 2/3：聚焦核心羁绊 4/5 费 + 羁绊跃迁 + 升星对子，坚决拒绝乱买不搭界散件塞满备战席！
func UnitBuyScore(yiZiID int32, comp *CompTemplate, panel *protocol.XianYiMainPanel) int {
	meta, ok := protocol.XianYiChampions[yiZiID]
	if !ok {
		return -1
	}
	if comp != nil && comp.NoAssist && meta.PosType == 2 {
		return -1
	}

	score := 0
	switch meta.Cost {
	case 1:
		score = 10
	case 2:
		score = 18
	case 3:
		score = 30
	case 4:
		score = 64
	case 5:
		score = 92
	}

	// 统计辅战缺口、前排主坦缺口、备战席拥挤度与场上羁绊
	distinctAssist := 0
	seenAssist := make(map[int32]bool)
	hasStrongTank := false
	benchCnt := 0
	for _, u := range panel.Units {
		if u.Zone == protocol.XianYiZoneBench {
			benchCnt++
		}
		um, ook := protocol.XianYiChampions[u.YiZiID]
		if !ook {
			continue
		}
		if um.PosType == 2 && !seenAssist[um.YiZiType] {
			seenAssist[um.YiZiType] = true
			distinctAssist++
		}
		if u.Zone == protocol.XianYiZoneFront && tankPriority(um) >= 2 && (um.Cost >= 4 || u.Star >= 2) {
			hasStrongTank = true
		}
	}
	needAssist := int(panel.PopMax) - 5
	if needAssist < 0 {
		needAssist = 0
	}
	if meta.PosType == 2 && needAssist > 0 && distinctAssist < needAssist && !seenAssist[meta.YiZiType] {
		score += 55 // 缺辅战位优先补齐，绝不空人口！
	}
	if !hasStrongTank && meta.PosType == 1 && tankPriority(meta) >= 2 && meta.Cost >= 3 {
		score += 36 // 缺前排主坦时高权补护卫
	}

	bondHits := 0
	primaryHitWeight := 0
	if comp != nil {
		for _, bid := range meta.Bonds {
			if w := comp.PrimaryBonds[bid]; w > 0 {
				score += w * 4
				bondHits++
				if w > primaryHitWeight {
					primaryHitWeight = w
				}
			}
		}
	}

	// 羁绊阶位跃迁加分（买下立刻凑出 2/4/6 羁绊）
	boardCounts, onBoardTypes := boardBondCounts(panel.Units)
	emblemCounts := countPanelEmblems(panel)
	threshBonus := bondThresholdDeltaBonus(meta, comp, boardCounts, onBoardTypes, emblemCounts, panel.NowStage, panel.NowRound)
	score += threshBonus

	// 阶段 1 前期强力打工羁绊（2龙守/2天将/2护卫/2召唤/2禁地）
	if panel.NowStage == 1 {
		for _, bid := range meta.Bonds {
			if bid == 5 || bid == 6 || bid == 11 || bid == 2 || bid == 7 {
				score += 10
			}
		}
	}

	// 统计当前已有同名 1星 / 2星 / 3星数量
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
		// 差一张合三星！
		if meta.Cost >= 4 {
			score += 260
		} else if meta.Cost == 3 {
			score += 160
		} else if panel.NowStage <= 2 {
			score += 100
		} else {
			score += 45
		}
	} else if same1 >= 2 {
		// 差一张合二星！
		if meta.Cost >= 4 {
			score += 175
		} else if meta.Cost == 3 {
			score += 105
		} else if panel.NowStage <= 2 || onBoard {
			score += 80
		} else {
			score += 20
		}
	} else if same1 == 1 {
		if meta.Cost >= 4 {
			score += 72 // 4/5 费听牌升 2★ 极高价值
		} else if meta.Cost == 3 && (bondHits > 0 || onBoard) {
			score += 38
		} else if panel.NowStage == 1 {
			score += 34 // 阶段 1 积极拿对子保连胜
		}
	} else if same2 >= 2 && meta.Cost >= 4 && (bondHits > 0 || onBoard) {
		score += 70 // 4/5 费双 2★ 追 3★
	} else if same2 >= 2 && meta.Cost == 3 && onBoard && panel.NowStage <= 2 {
		score += 45
	}

	// 统计场上已有高费数量：高费不足 5 张时全力拿任意 4/5 费拉战力并保留转阵弹性；
	// 仅当场上高费已成型 (>=5 张) 或备战席拥挤 (>=5) 时，屏蔽不搭界且无听牌的 1★ 4 费孤立散件！
	deployedHi45 := 0
	for _, u := range panel.Units {
		if (u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist) && protocol.XianYiChampions[u.YiZiID].Cost >= 4 {
			deployedHi45++
		}
	}
	isOffTraitSingle := bondHits == 0 && threshBonus < 30 && same1 == 0 && same2 == 0 && !onBoard
	if isOffTraitSingle && meta.Cost == 4 {
		if (panel.NowStage >= 3 && (deployedHi45 >= 4 || benchCnt >= 5)) || (panel.NowStage == 2 && panel.NowRound >= 6 && benchCnt >= 6) {
			if !(!hasStrongTank && tankPriority(meta) >= 2) && !(meta.PosType == 2 && distinctAssist < needAssist) {
				score = 32
			}
		}
	}
	// 阶段 3 不搭界且无听牌的 1★ 5 费：备战席拥挤 (>=7) 且已有高费成型时不盲买
	if isOffTraitSingle && meta.Cost == 5 && panel.NowStage >= 3 && benchCnt >= 7 {
		if !(!hasStrongTank && tankPriority(meta) >= 2) && !(meta.PosType == 2 && distinctAssist < needAssist) {
			score = 48
		}
	}

	// 阶段 2 中后期与阶段 3：严格屏蔽 1~2 费非核心低价值牌
	if panel.NowStage >= 3 && meta.Cost <= 2 {
		if !onBoard || same1 < 2 {
			// 仅当成就锁羁绊且能立刻凑阶位跃迁时放行
			if !(comp != nil && comp.LockedGoal && primaryHitWeight >= 12 && threshBonus > 0) {
				return 0
			}
		}
	}
	if panel.NowStage == 2 && panel.NowRound >= 5 && meta.Cost == 1 {
		if !onBoard || same1 < 2 {
			if !(comp != nil && comp.LockedGoal && primaryHitWeight >= 12 && threshBonus > 0) {
				return 0
			}
		}
	}
	if panel.NowStage >= 2 && bondHits == 0 && threshBonus == 0 && meta.Cost <= 2 && same1 < 2 {
		return 0
	}
	return score
}

// EvaluateBoard 基于官方真实属性倍率评估一组上阵弈子的综合战力（默认按阶段3中期口径）。
func EvaluateBoard(units []protocol.XianYiUnit, comp *CompTemplate) int {
	return EvaluateBoardAt(units, comp, 3, 1)
}

// EvaluateBoardAt 结合当前阶段/回合与弈徽数量，精确评估上阵弈子战力（含真质变满级天缘与防伪满级约束）。
func EvaluateBoardAt(units []protocol.XianYiUnit, comp *CompTemplate, stage, round int8) int {
	bondCounts := make(map[int32]int32)
	emblemCounts := make(map[int32]int)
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
				emblemCounts[em.BondID]++
			}
		}
	}

	// 统计主战前排高费数量：避免辅战全高费而主战全是脆皮低费（如天将强攻只堆帝俊/伏羲辅战导致前排瞬间融化）
	frontHi45 := 0
	for _, u := range units {
		if m, ok := protocol.XianYiChampions[u.YiZiID]; ok && m.PosType == 1 && m.Cost >= 4 {
			frontHi45++
		}
	}
	if frontHi45 >= 2 {
		total += 120
	} else if len(units) >= 8 && frontHi45 <= 1 {
		total -= 140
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
			// 按 maxTier 归一化阶位进度 (0..1]，彻底修复「天将 7 阶 tier^2=49 暴涨到 10927 分、
			// 压垮 2★ 5 费主战」的严重失衡！满级羁绊统一在 950~1550 分区间。
			maxTier := len(bm.Thresholds)
			if maxTier < 1 {
				maxTier = 1
			}
			w := 520
			if comp != nil && comp.PrimaryBonds[bid] > 0 {
				w += comp.PrimaryBonds[bid] * 60
			}
			if bid == 6 || bid == 11 || bid == 5 || bid == 2 || bid == 7 {
				w += 180 // 龙守/护卫/天将/召唤/禁地 实战收益最高
			}
			pts := w * tier * tier / (maxTier * maxTier)
			if tier == maxTier {
				// 成就锁定目标羁绊保留保底质变分，常规局按真实满级天缘价值表区分真假质变！
				if comp != nil && comp.LockedGoal && comp.PrimaryBonds[bid] >= 12 {
					pts += 420
				} else {
					pts += maxBondSpikeBonus(bid, emblemCounts[bid], stage, round)
				}
			}
			total += pts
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
	default: // 9+ 人口至少 5 名主战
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

// SelectBestLineup 从所有可用弈子中选出满足主战<=5、辅战<=6、总人口<=popMax、保障前排下限且无重名的最优阵容。
func SelectBestLineup(allUnits []protocol.XianYiUnit, popMax int8, comp *CompTemplate) (front []protocol.XianYiUnit, assist []protocol.XianYiUnit) {
	return SelectBestLineupAt(allUnits, popMax, comp, 3, 1)
}

func SelectBestLineupAt(allUnits []protocol.XianYiUnit, popMax int8, comp *CompTemplate, stage, round int8) (front []protocol.XianYiUnit, assist []protocol.XianYiUnit) {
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
			val := EvaluateBoardAt(trial, comp, stage, round)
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

	// 前排护卫/肉盾 > 中排战士 > 后排绝伤主C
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
			case 3: // 金炼法宝
				sc += 105
				if eq.ID == 11113 || eq.ID == 11114 || eq.ID == 11111 || eq.ID == 11108 || eq.ID == 11122 {
					sc += 25
				}
			case 4: // 弈徽：解锁 6龙守/6强身/早6禁地/6御剑/8召唤 的关键弈徽极高优先！
				sc += 68
				if comp != nil && eq.BondID > 0 {
					sc += comp.PrimaryBonds[eq.BondID] * 9
				}
				if eq.BondID > 0 {
					bc, _ := boardBondCounts(panel.Units)
					emCnt := countPanelEmblems(panel)[eq.BondID] + 1
					if spike := maxBondSpikeBonus(eq.BondID, emCnt, panel.NowStage, panel.NowRound); spike >= 300 && bc[eq.BondID] >= 2 {
						sc += 55 // 拿这枚弈徽即可直通 S 级真质变满级天缘！
					}
				}
			case 2: // 基础法宝
				sc += 78
				if eq.ID == 11098 || eq.ID == 11099 || eq.ID == 11096 || eq.ID == 11093 || eq.ID == 11107 {
					sc += 20
				}
				if carry != nil && isRecommendedEquip(carry.YiZiID, eq.ID) {
					sc += 30
				}
			case 1: // 灵材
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
				if eq.ID == 11088 || eq.ID == 11089 || eq.ID == 11090 {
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

// PickMainTank 从当前已上阵主战（ZONE_FRONT、非玲珑）弈子中挑选第一主坦。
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
