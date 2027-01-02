package xianyi

import (
	"fmt"
	"sort"
	"strconv"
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
	DifficultyID              int32
	Reason                    string
	Comp                      *CompTemplate
	PreferCollection          bool
	HuntUncollectedEnvs       bool // 新手指南 #19：D1 强优先收录未收集环境
	HuntUncollectedStrategies bool // 新手指南 #20：D1 强优先刷新并收录未收集策略
	WantEndless               bool
}

// BoardQuality 描述当前棋盘真实战力成熟度（用于决定 8 级稳血 vs 冲 9 级 vs 3 阶段锁血）。
type BoardQuality struct {
	DeployedCount   int
	DeployedFront   int
	DeployedAssist  int
	DeployedHi45    int
	Deployed1StarHi int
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
			if u.Star < 2 {
				q.Deployed1StarHi++
			}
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
// xianYiCumLevelExpD29 对应 D29+ 词条 #6「升级惩罚1」(从第4级开始升级所需经验+2/级) 精确累计经验表：
// Lv.4->5: 18(32), Lv.5->6: 30(62), Lv.6->7: 44(106), Lv.7->8: 62(168), Lv.8->9: 80(248), Lv.9->10: 100(348)。
var xianYiCumLevelExpD29 = map[int8]int32{
	1: 0, 2: 2, 3: 6, 4: 14, 5: 32, 6: 62, 7: 106, 8: 168, 9: 248, 10: 348,
}

func ExpToNextLevel(level int8, gameExp int32) (needExp int32, goldNeeded int32) {
	return ExpToNextLevelForDiff(level, gameExp, 0)
}

func ExpToNextLevelForDiff(level int8, gameExp int32, diffID int32) (needExp int32, goldNeeded int32) {
	if level >= 10 {
		return 0, 0
	}
	tbl := xianYiCumLevelExp
	if diffID >= 29 {
		tbl = xianYiCumLevelExpD29
	}
	req, ok := tbl[level+1]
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
	equipRoleGeneric      = 0
	equipRoleDPS          = 1 // 通用核心输出装（南明离火剑/猎魂枪/盘古幡/飞龙宝杖/九霄雷符/通天神火柱，5费辅战3倍三攻吃满！）
	equipRoleTank         = 2 // 纯前排受击承伤装（山河社稷图/太极符印/八卦仙衣，辅战不受击绝不可穿）
	equipRoleAura         = 3 // 团队光环/易损/虚弱装（紫金铃/三宝玉如意，唯一效果）
	equipRoleFill3        = 4 // 七宝妙树（占用全部 3 格装备槽，只能给 0 装备单位）
	equipRoleFrontOnlyDPS = 5 // 前排限定受击/气势输出装（混元金斗受击叠伤、崆峒龙印回气势连击，仅主战位生效）
	equipRoleShield       = 6 // 玄黄宝塔（全队减伤+按携带者最大生命8%/16%每回合加盾 -> 给全队最高血弈子：黑无常4.2M / 帝俊干将梦瑶3.0M不死！）
	equipRoleShentong     = 7 // 神通法宝（虎啸/灵刃/祈愿/根性/见切/本气，享神通者全属性加成且带镜像/复活/绝对防御质变）
)

// classifyEquip 根据官方 ObjEquip 机制与 ArrYiZiAttr 数值划分装备定位。
func classifyEquip(itemID int32) int {
	switch itemID {
	case 11135, 11136, 11137, 11138, 11139, 11140: // 见切/本气/祈愿/根性/灵刃/虎啸神通
		return equipRoleShentong
	case 11105, 11120: // 七宝妙树 / 金炼·七宝妙树（占3槽）
		return equipRoleFill3
	case 11098, 11113: // 玄黄宝塔（全队减伤+按携带者最大生命8%/16%每回合加盾）
		return equipRoleShield
	case 11099, 11114, // 山河社稷图（单次受伤<=30%/20%+回血，仅前排生效）
		11101, 11116, // 太极符印（受击回气势+减伤+亡语全队盾，仅前排生效）
		11102, 11117, // 八卦仙衣（每回合回血20%/30%+固伤减免，仅前排生效）
		11089, 11090: // 三防/生命灵材（生死局残件给主坦）
		return equipRoleTank
	case 11100, 11115, // 紫金铃（敌方全员2回合虚弱 -12%/-25%伤害，唯一）
		11104, 11119: // 三宝玉如意（命中挂易损+8%/+20%受击增伤，唯一）
		return equipRoleAura
	case 11095, 11110, // 混元金斗（出手前每被攻击一次+20%/40%额外伤害 -> 辅战不受击零收益，仅前排主战有效！）
		11107, 11122: // 崆峒龙印（每回合回15/30气势+绝技连击 -> 仅前排用气势主战生效）
		return equipRoleFrontOnlyDPS
	case 11093, 11108, // 南明离火剑（+60%三攻+每回合追加100%/200%普攻 -> 5费辅战540万三攻核弹！）
		11094, 11109, // 猎魂枪（偷取敌方最高三攻三防，上限自身20%/40% -> 5费辅战上限最高！）
		11096, 11111, // 盘古幡（+30%三攻+首击暴击爆伤）
		11097, 11112, // 飞龙宝杖（+20%三攻+绝技增伤20%/40%）
		11103, 11118, // 通天神火柱（每回合加生命上限+200暴击必杀，帝俊/干将/轩辕官方首推！）
		11106, 11121, // 九霄雷符（全伤害+绝技叠暴击必杀）
		11088, 11091, 11092: // 三攻/暴击/气势灵材（生死局残件给主C）
		return equipRoleDPS
	default:
		return equipRoleGeneric
	}
}

// isTeamUniqueEquip 判断装备的团队唯一光环（全队穿 1 件即可，避免重复合成/浪费槽位）。
func isTeamUniqueEquip(itemID int32) bool {
	switch itemID {
	case 11098, 11113, 11100, 11115, 11104, 11119: // 玄黄宝塔、紫金铃、三宝玉如意（全队唯一光环/易损/虚弱，不可叠加！）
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
				2:  9, // 召唤师（姜子牙/荆轲/嫦娥，白嫖玲珑幻象多打1人）
				9:  8, // 御剑者（帝俊/干将/伏羲/荆轲，强化3-10斩杀输出）
				7:  7, // 禁地守卫（嫦娥/圣玄武/干将/唐僧）
				10: 5, // 强身者（姜子牙/圣青龙）
				11: 5, // 护卫（圣玄武/黑无常）
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "tianjiang_carry",
			Name: "天将强攻",
			PrimaryBonds: map[int32]int{
				9:  9, // 御剑者（帝俊/干将/伏羲/轩辕，5费核弹辅战核心）
				5:  7, // 天将（只挂 2/4 高费帝俊/伏羲/盘古，严禁塞低费天将挤走 5 费前排与龙守幻象！）
				6:  7, // 龙守（羲和/圣青龙 2 龙守白嫖神龙幻象抗 3 次首领攻击！）
				10: 6, // 强身者（盘古/圣青龙/姜子牙）
				11: 5, // 护卫（黑无常/圣玄武/夸父主坦）
			},
			CoreTypes: map[int32]int{},
		},
		{
			ID:   "xiuzhe_sword_burst",
			Name: "修者御剑",
			PrimaryBonds: map[int32]int{
				9:  9, // 御剑者（轩辕黄帝/帝俊/干将/伏羲，高额绝技爆发斩杀3-10首领）
				3:  9, // 修者（轩辕黄帝成为天尊 + 5费梦瑶联动，杜绝原御兽无高费主战C的短板）
				12: 6, // 气修（梦瑶/唐僧，全队高速回气连续释放绝技）
				7:  5, // 禁地守卫（干将/唐僧/圣玄武）
				11: 5, // 护卫（圣玄武/黑无常）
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

// PermanentSkillNodesActive 统计当前已点亮的常驻秘籍节点数 (BookType==1, ID 1..15，上限 15)。
func PermanentSkillNodesActive(snap *OutsideSnapshot) int {
	if snap == nil || snap.SkillBook == nil {
		return 0
	}
	cnt := 0
	for nid, on := range snap.SkillBook.ActiveNodes {
		if on && nid >= 1 && nid <= 15 {
			cnt++
		}
	}
	return cnt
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

	pickAchievementComp := func(noEmblemOnly bool) (*CompTemplate, string) {
		if snap == nil || len(snap.UnfinishedChallenge) == 0 {
			return nil, ""
		}
		// 优先挑选无弈徽必可单局满级的简单天缘：4人羁绊(修者3/神通4) -> 6人宽池(御剑9/征服8/禁地7/气修12/天将5/龙守6/护卫11) -> 8人(召唤2/御兽1)
		// 注意：强身者(B10)商店全主战最多上5人，无弈徽无法凑6强身，D1速刷跳过！
		bondOrder := []int32{3, 4, 9, 8, 7, 12, 5, 6, 11, 2, 1}
		if !noEmblemOnly {
			bondOrder = []int32{6, 5, 7, 11, 2, 9, 10, 12, 3, 4, 8, 1}
		}
		for _, bid := range bondOrder {
			wantType := int32(9) + bid
			for mid := range snap.UnfinishedChallenge {
				if meta, ok := protocol.XianYiChallengeMissions[mid]; ok && meta.Type == wantType {
					return BuildBondComp(bid), "冲挑战·满级" + protocol.XianYiBonds[bid].Name
				}
			}
		}
		// 兜底检查低难度极易完成的常规挑战（1=10级, 2=400金, 3=12装, 9=阵容价值100, 22=7天缘）
		if noEmblemOnly {
			for _, easyType := range []int32{1, 3, 22, 9, 2} {
				for mid := range snap.UnfinishedChallenge {
					if meta, ok := protocol.XianYiChallengeMissions[mid]; ok && meta.Type == easyType {
						return defaultComp, "冲挑战·常规成就#" + strconv.Itoa(int(mid))
					}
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
		achComp, reason := pickAchievementComp(false)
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
		// 最高优先级：优先完成新手指南第 1~4 章全部任务（唯一常驻秘籍点 item 11301 来源，全通后永久切回周分/冲境！）
		if snap != nil && snap.GuideChapter > 0 && len(snap.GuidePendingMissions) > 0 {
			minDiff := int32(1)
			if len(unlockedDiffs) > 0 {
				minDiff = unlockedDiffs[0]
				for _, id := range unlockedDiffs[1:] {
					if id < minDiff {
						minDiff = id
					}
				}
			}
			huntEnv := snap.GuidePendingMissions[19]
			huntStrat := snap.GuidePendingMissions[20]
			// 1) 指南 #26 (累计完成20个挑战)：优先在 D1 用无弈徽必满级天缘速刷挑战，同时兼顾收录策略/环境
			if snap.GuidePendingMissions[26] {
				if achComp, reason := pickAchievementComp(true); achComp != nil {
					return RunGoal{
						DifficultyID:              minDiff,
						Reason:                    "新手指南优先(#26挑战): D1速刷" + reason,
						Comp:                      achComp,
						PreferCollection:          true,
						HuntUncollectedEnvs:       huntEnv,
						HuntUncollectedStrategies: huntStrat,
					}
				}
			}
			// 2) 指南 #19(20环境) / #20(80策略) / #25(20次极评价S=100血) 或第 1~3 章/21/22 任务：
			//    在 D1（初始满血 100，无高难降血词条！）使用纯战力灵活拼多多碾压 3-10 拿 100血极(S)，同时高效收录未收集策略与环境！
			hasD1Guide := false
			for mid := range snap.GuidePendingMissions {
				if mid != 23 && mid != 24 { // 23=段位宗师、24=弈手Lv.50 需要正常冲高难
					hasD1Guide = true
					break
				}
			}
			if hasD1Guide {
				return RunGoal{
					DifficultyID:              minDiff,
					Reason:                    fmt.Sprintf("新手指南优先(第%d章): D1纯战力速刷极(S)评价与策略/环境图鉴", snap.GuideChapter),
					Comp:                      defaultComp,
					PreferCollection:          true,
					HuntUncollectedEnvs:       huntEnv,
					HuntUncollectedStrategies: huntStrat,
				}
			}
		}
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
				Reason:           "周分已满，全力冲击更高境界与外围等级",
				Comp:             defaultComp,
				PreferCollection: false, // 冲最高难度时禁用图鉴偏置，纯战力最优
			}
		}
		if recentLosses == 1 && maxDiff <= 5 {
			// 仅在中低难度 (maxDiff<=5) 顺带锁定冲满级天缘成就；高难 (D6+) 严禁锁死阵容导致翻车掉境！
			if achComp, reason := pickAchievementComp(false); achComp != nil {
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
// 官方 ObjStrategyQuality 机制：每选一个 彩/金/银 策略分别叠加 +12/+8/+4 敌人强度。
// 因此「定品全彩」(3×12=+36) 属于高危敌强陷阱，而「定品金章/定品银章」(敌强减半，仅 +12/+6) 属于一线冲分环境。
func ScoreEnv(envID int32, preferCollection bool, collected map[int32]bool) int {
	return ScoreEnvForDiff(envID, 0, preferCollection, collected)
}

// ScoreEnvForDiff 按副本难度分层评估环境：
//   - 高难 (D35+/D38+/D45+)：大幅抬升「定品银/金章」(敌方策略增幅减半) 与「三境赐金/七转问道/积机易价」(冲10赌三星五费引擎)，重罚高敌强彩环境；
//   - 低难 (D1~D20)：略微偏爱滚雪球速刷环境。
func ScoreEnvForDiff(envID int32, diffID int32, preferCollection bool, collected map[int32]bool) int {
	base := 65
	switch envID {
	case 3: // 三境赐金 (+6/8/12金 = +26金，无额外敌强；207局实盘 82.6% 全场断层第1)
		base = 104
	case 19: // 定品金章 (3金策略 + 敌人策略增幅减半，总敌强仅 +12；实盘 61.5%)
		base = 102
	case 20: // 定品银章 (3银策略 + 敌人策略增幅减半，总敌强仅 +6；实盘 69.6% 高难最稳)
		base = 102
	case 17: // 七转问道 (7级后每回合+8经验×4 = +32经验，直通Lv.9/10；实盘 67.9%)
		base = 101
	case 18: // 积势叠阵 (每回合叠+2%三攻/+1%增伤且零敌强税；423局实盘 D30-37 63.6% / D38+ 46.7% 冲41核心)
		base = 96
	case 21: // 六胜加冠 (6连胜送神仙冠冕+1人口；修正九宫格后423局 D38+ 飙升至 81.8% 9W/2L!)
		base = 95
	case 2: // 二阶金箓 (阶段2送金炼法宝自选箱；实盘 60%+)
		base = 92
	case 1: // 开局双箓 (2灵材自选箱；中低难不错但 D38+ 实盘仅 14.3% 2W/12L，高难分支下调)
		base = 92
	case 15: // 神棋启箓 (神棋+灵材自选箱；D38+ 仅 20.0%)
		base = 91
	case 9: // 三徽启局 (开局3随机弈徽，极大加速满级天缘与高羁绊)
		base = 90
	case 4: // 积机得金 (刷20次得30金；前期白板导致 423局 D38+ 仅 8.3% 1W/11L，显著下调)
		base = 80
	case 14: // 仙棋启箓 (仙棋+灵材自选箱；实盘 41.7% 回调)
		base = 84
	case 11: // 积机易价 (刷30次后+10金且1金刷新；前期白板导致207局实盘仅 25.0%，显著下调)
		base = 76
	case 5: // 天元赐子 (开局随机4费1星)
		base = 86
	case 22: // 弈徽随缘 (1弈徽 + 每回合白送同羁绊1星)
		base = 85
	case 8: // 幻枰得金 (随机环境+6金)
		base = 82
	case 10: // 徽器双赐 (1弈徽+1重铸器)
		base = 80
	case 6: // 地元赐子 (开局随机3费1星)
		base = 79
	case 16: // 定品三才 (左银中金右彩+1刷新，可主动避彩选银/金或削劫九重)
		base = 76
	case 12: // 定品首彩 (首策略强制彩 +12敌强)
		base = 64
	case 13: // 定品三彩 (三策略强制彩 +12敌强)
		base = 62
	case 7: // 定品全彩 (3彩策略 +36敌强，实盘 0/4 致命陷阱，必须避开并刷新)
		base = 25
	}
	if diffID >= 38 {
		switch envID {
		case 20: // 定品银章：423局实盘 D38+ 56.2% / D30-37 73.2%，稳健之王
			base += 18
		case 19, 3: // 定品金章 (52.4%) / 三境赐金 (50.0%, D39+ 58%)：高难顶级引擎
			base += 16
		case 17: // 七转问道：直通 Lv.9/10 引擎
			base += 14
		case 18: // 积势叠阵：零敌强税 + 3-10 叠出巨额三攻增伤，多次冲破 境40/41
			base += 12
		case 21: // 六胜加冠：修正真实站位后 D38+ 实盘 9W/2L (81.8%) 人口质变
			base += 10
		case 1, 4: // 开局双箓 (D38+ 14.3%) / 积机得金 (D38+ 8.3%)：高难前期白板陷阱
			base -= 12
		case 15: // 神棋启箓 (D38+ 20.0%)：前期节奏偏慢
			base -= 8
		case 12, 13, 7: // 高敌强彩策略陷阱在高难更致命
			base -= 14
		}
	} else if diffID >= 30 {
		switch envID {
		case 20:
			base += 10
		case 19, 3:
			base += 8
		case 17, 18:
			base += 6
		case 12, 13, 7:
			base -= 6
		}
	} else if diffID > 0 && diffID <= 20 {
		switch envID {
		case 3, 9, 1, 2:
			base += 4
		}
	}
	if preferCollection && (collected == nil || !collected[envID]) {
		// 对定品全彩等低分陷阱不给图鉴加权，防止为了开图鉴白送败局
		if base >= 75 {
			base += 14
		}
	}
	return base
}

// isTrapStrategy 过滤对 AI 风险极高的自残/清场/锁店类策略。
func isTrapStrategy(meta protocol.XianYiStrategyMeta) bool {
	switch meta.ID {
	case 34, 37, 66, 67, 81, 92: // 清枰换金、舍金待时、闭关三席、戒市三转、清枰换机、舍身待宝
		return true
	}
	for _, bad := range []string{"出售全部弈子", "出售场上和备战席上所有弈子", "立即失去全部金币", "立即扣除", "备战席上仅", "不能打开商店"} {
		if strings.Contains(meta.Desc, bad) {
			return true
		}
	}
	return false
}

// strategyStageTier 返回 [Stage1, Stage2, Stage3] 的精确原始强度分（不含品质敌强税）。
// 基于官方 ObjStrategy 的 value1..value10 数值与实盘高难/Fast-9 收益校准。
var strategyStageScores = map[int32][3]int{
	// === S+ 反难度（直接扣减敌人难度，净敌强为负！）===
	21: {138, 154, 170}, // 削劫九重 (彩, 敌难-20, 净敌强 -8)
	47: {126, 138, 152}, // 削劫六重 (金, 敌难-12, 净敌强 -4)
	95: {108, 118, 126}, // 削劫三重 (银, 敌难-6,  净敌强 -2)

	// === S+ 人口冠冕 & 全队高倍率战斗策略 ===
	16: {146, 152, 158}, // 对弈冠冕 (彩, +1人口且冠冕附带+20%三攻三防生命上限)
	89: {124, 130, 56},  // 九转加冠 (银, 升到9级送冠冕；阶段3通常已9级故大幅降权)
	26: {98, 124, 142},  // 五转蓄势 (金, 5回合后全队总伤+40%)
	77: {84, 106, 120},  // 阵缘共鸣 (银, 中难 61.1% 实用；D38+ 仅 39.1% / D39+ 14L 在高难分支 -10)
	78: {80, 106, 120},  // 四御护主 (银, 中难 70.7% 实用；D38+ 仅 29.4% 在高难分支 -10)
	94: {92, 114, 124},  // 天诛斩魁 (银, 每波开局重击最高血敌人；D38+ 52.2%)
	79: {98, 114, 126},  // 开局起势 (银, +20气势/+10辅战能量；423局双高：D30-37 81.8% / D38+ 69.2%!)
	58: {84, 98, 108},   // 天元镇位 (银, 主战1号位+12%伤+12%血)
	88: {106, 110, 106}, // 利势大振 (银, +15金 & 全队三攻+1%；D38+ 66.7%)
	87: {92, 96, 94},    // 利势初振 (银, +9金 & 全队三攻+1%)

	// === S/A 优质彩色策略（需高过 -24 敌强税才值得拿）===
	6:  {136, 136, 128}, // 天赐三才 (3个2星4费 + 6刷新 + 1灵材，即时战力拉满)
	2:  {140, 116, 62},  // 探囊摄子 (买经验-1金 + 升级偷最贵弈子，前期Fast-9神技)
	11: {136, 112, 58},  // 破境赐子 (每次升级送2星弈子+2金)
	10: {134, 124, 142}, // 金衍大成 (+45金 + 超50金白嫖刷新；阶段3净分118，10级赌三星五费顶级弹药)
	1:  {132, 102, 52},  // 聚金守一 (+10金 利息上限9 零花费满息)
	7:  {130, 104, 66},  // 聚金盈满 (+25金 利息上限10)
	15: {116, 116, 110}, // 炼器双灵 (2灵材 + 1金炼装备)
	9:  {124, 112, 130}, // 金衍小成 (+26金 + 超50金白嫖刷新；207局实盘 83.3% 胜率)
	8:  {98, 86, 56},    // 斩息问道 (无利息换+16金+8经验+每回合4经验，会毁滚雪球利息)
	18: {102, 92, 66},   // 灵泉五转 (1灵材+后续5回合各1灵材，阶段3太慢)
	17: {96, 88, 72},    // 妙树赐灵 (七宝妙树必出推荐+3暴击灵材，修复此前160分关键词误触)
	3:  {94, 88, 72},    // 天机再引 (45%概率返1次刷新，无即时战力)
	4:  {96, 74, 52},    // 点化授宝 (1个3星1费+1推荐法宝，后期乏力)
	5:  {96, 80, 48},    // 首子问道 (备战最左费用经验)
	13: {92, 82, 46},    // 化形换子 (买经验变高费)
	14: {90, 82, 48},    // 散财问道 (花钱刷新+2经验)
	19: {88, 84, 72},    // 易器金箓 (1金炼+装备席随机变)

	// === 优质金/银经济与成长策略 ===
	43: {102, 114, 114}, // 天元择仙 (金, 2个5费1星自选箱+1灵材；实盘 50.0% 微调回调)
	35: {116, 126, 114}, // 渡星成双 (金, +12金+下个4费升2星；423局 D38+ 6W/0L 100% / D30-37 69.2%!)
	41: {90, 98, 102},   // 固本回春 (金, +8金+10血/上限+战后回血；实盘回调防过度高估)
	64: {114, 116, 48},  // 九转赐金 (银, 升到9级得40金；阶段3通常已9级)
	29: {120, 116, 128}, // 三花满聚 (金, 连给36金；423局双高 D30-37 81.2% / D38+ 60.0%!)
	28: {110, 102, 114}, // 三花初聚 (金, 连给28金；阶段3净分102)
	39: {104, 98, 58},   // 密席问道 (金, 备战>=8每回合+3经验；D38+ 仅 25.0%，回调防抢经济卡)
	36: {98, 92, 56},    // 虚室生白 (金, 无闲置装备+3经验；D39+ 0W/9L / D30-37 50%，回调)
	23: {112, 106, 118}, // 天机长明 (金, +8金+4刷新+每回合1免费刷新；阶段3净分106)
	33: {108, 96, 66},   // 渡劫重赐 (金, 每阶段+6经验+3刷新)
	32: {102, 90, 62},   // 渡劫初赐 (金, 每阶段+4经验+2刷新)
	57: {104, 92, 62},   // 连势四起 (银, +4金+设4连胜)
	86: {76, 94, 104},   // 培元添寿 (银, +20血/上限)
	54: {88, 100, 100},  // 四象上阵 (银, 4个随机4费1星)
	73: {92, 98, 94},    // 灵赐天元 (银, 1灵材+1个4费+6金)
	85: {92, 98, 94},    // 金丹四转 (银, 2个4费+5金)
	84: {102, 102, 92},  // 金丹三转 (银, 3费+金币前期稳血滚雪球；207局实盘 76.5% 胜率)
	83: {100, 104, 96},  // 残局护元 (银, 生命灵材+存活主战产金；207局实盘 75.0% 胜率)
	61: {100, 100, 92},  // 灵金盈赐 (银, 1灵材+8金；207局实盘 83.3% 胜率，阶段3维持低于纯弹药卡)
	62: {96, 100, 90},   // 四转初赐 (银, D38+ 83.3% 5W/1L 前中期稳血经济卡)
	60: {88, 88, 82},    // 灵金初赐 (银, 1灵材+4金)
	51: {84, 92, 118},   // 天机十一 (银, 0敌强税白送11次免费刷新=22金弹药，阶段3净分118)
	46: {86, 86, 76},    // 淬器造宝 (金, 重铸/拆卸器；实盘 42.9% 回调)
	40: {88, 86, 74},    // 残局拾金 (金, 战后按剩余回合产金；高难回合短实盘 42.9% 回调)

	// === 明确降权：仅1费生效/后期废卡/破坏阵型类 ===
	20: {82, 64, 46}, // 借星耀阵 (彩, value1=1 仅随机1费临时4星！Fast-9后期几乎无1费)
	30: {72, 56, 40}, // 借星入阵 (金, value1=1 仅随机1费临时4星！后期废卡)
	93: {68, 50, 34}, // 凡尘结阵 (银, 仅按场上1费数量加成)
	24: {76, 60, 42}, // 衍子化形 (金, 仅1费卡持续复制)
	31: {58, 46, 34}, // 血契连势 (金, 战败多掉5血，高难极易暴毙)
	38: {68, 54, 40}, // 疏席问道 (金, 备战<=4才给经验，与我方抓对子冲突)
	42: {56, 72, 74}, // 散金易子 (金, 扣最多40金换随机4费1星)
	68: {52, 46, 38}, // 移形换席 (银, 备战最右3弈子随机变，破坏听牌对子)
	70: {44, 44, 44}, // 终劫回春 (银, 仅最终首领战胜利后才回血，对通关零帮助)
	80: {66, 38, 18}, // 超凡跃阶 (银, 阵上全变随机高1费，中后期直接拆散2★核心与羁绊)
}

// ScoreStrategy 按阶段 (1/2/3)、官方策略数值与品质敌强税 (彩-24/金-12/银0) 综合评分。
func ScoreStrategy(strategyID int32, stage int8, preferCollection bool, collected map[int32]bool) int {
	return ScoreStrategyForDiff(strategyID, stage, 0, preferCollection, collected)
}

// ScoreStrategyForDiff 按副本难度分层评估策略：
//   - 高难 (D35+/D38+/D45+)：强化「削劫九/六/三重」、冲 10 经济经验引擎(探囊摄子/九转/聚金/散财)与保血回春策略，同时加重普通彩策略敌强税；
//   - 低难 (D1~D20)：减免敌强税，偏爱速攻滚雪球。
func ScoreStrategyForDiff(strategyID int32, stage int8, diffID int32, preferCollection bool, collected map[int32]bool) int {
	meta, ok := protocol.XianYiStrategies[strategyID]
	if !ok {
		return 30
	}
	if isTrapStrategy(meta) {
		return -100
	}

	// 官方 ObjStrategyQuality: 彩=+12 敌强, 金=+8 敌强, 银=+4 敌强。
	// 以银色为 0 基准，对金/彩计入敌强税，确保在混合品质(如定品三才)或触发免费刷新时，
	// 只有真正高含金量的彩/金策略(如削劫九重、对弈冠冕、天赐三才)才能胜出。
	enemyTax := 0
	switch meta.Quality {
	case 1:
		enemyTax = 24
	case 2:
		enemyTax = 12
	case 3:
		enemyTax = 0
	}

	stageIdx := 0
	if stage == 2 {
		stageIdx = 1
	} else if stage >= 3 {
		stageIdx = 2
	}

	var score int
	if tiers, found := strategyStageScores[strategyID]; found {
		score = tiers[stageIdx] - enemyTax
	} else {
		// 其余常规策略的兜底关键词评分（先剥离「暴击灵材」等易误触词，不再叠加品质溢价）
		score = 72 - enemyTax
		d := strings.ReplaceAll(meta.Desc, "暴击灵材", "灵材")
		if strings.Contains(d, "敌人难度-") {
			score += 55
		}
		if strings.Contains(d, "冠冕") || strings.Contains(d, "人口") {
			score += 48
		}
		if strings.Contains(d, "金炼") || strings.Contains(d, "法宝") || strings.Contains(d, "灵材") || strings.Contains(d, "弈徽") {
			score += 18
		}
		if strings.Contains(d, "利息") || strings.Contains(d, "金币") || strings.Contains(d, "经验") || strings.Contains(d, "免费刷新") || strings.Contains(d, "升级") {
			switch stageIdx {
			case 0:
				score += 24
			case 1:
				score += 14
			default:
				score += 4
			}
		}
		if strings.Contains(d, "伤害加成") || strings.Contains(d, "伤害减免") || strings.Contains(d, "三攻") || strings.Contains(d, "三防") || strings.Contains(d, "护盾") || strings.Contains(d, "气势") {
			switch stageIdx {
			case 0:
				score += 14
			case 1:
				score += 26
			default:
				score += 38
			}
		}
	}

	if diffID >= 38 {
		switch strategyID {
		case 21, 47, 95: // 削劫九重/六重/三重：高难直接压低怪物词缀/倍率，收益指数放大
			score += 18
		case 2, 64, 89, 1, 7, 14: // 探囊摄子 / 九转赐金加冠 / 聚金守一盈满 / 散财：高难冲 10 追三星五费核心引擎（修正原 4 点化授宝误写）
			if stage <= 2 {
				score += 15
			}
		case 10, 9, 51, 29, 28, 23: // 金衍大/小成、天机十一、三花满/初聚、天机长明：高难阶段 3 赌三星五费顶级弹药（豁免普通彩税）
			if stage >= 3 {
				score += 6
			} else if strategyID == 10 || strategyID == 9 {
				score += 4
			}
		case 41: // 固本回春：高难仅小幅保血加权，避免挤掉顶级经济/战力策略（实盘仅 33.3%）
			score += 4
		case 77, 78: // 阵缘共鸣(累计 D38+ 6W/15L 28.6%) / 四御护主(累计 D38+ 9W/17L 34.6%)：高难降至 Stage3 免费刷新线(108)以下，主动换取削劫/冠冕/开局起势/弹药
			score -= 18
		default:
			if meta.Quality == 1 && strategyID != 16 { // 高难普通彩策略叠加战场规则敌强更痛
				score -= 8
			}
			if strings.Contains(meta.Desc, "恢复") || strings.Contains(meta.Desc, "生命上限") {
				score += 6
			}
		}
	} else if diffID >= 30 {
		switch strategyID {
		case 21, 47, 95:
			score += 10
		case 2, 64, 89:
			if stage <= 2 {
				score += 6
			}
		}
	} else if diffID > 0 && diffID <= 20 && meta.Quality == 1 {
		score += 8 // 低难敌人基数低，彩策略敌强税影响极小
	}

	if preferCollection && (collected == nil || !collected[strategyID]) {
		// 仅对及格线以上的策略加图鉴分，避免图鉴模式强选低分废卡
		if score >= 75 {
			score += 10
		}
	}
	return score
}

// MaybePivotComp 根据已到手的高星 4/5 费核心与弈徽，动态切到最契合的核心流派（默认低/中难口径）。
func MaybePivotComp(current *CompTemplate, panel *protocol.XianYiMainPanel) *CompTemplate {
	return MaybePivotCompForDiff(current, panel, 0)
}

// MaybePivotCompForDiff 结合副本难度动态转阵：
//   - 高难 (D35+) 对实盘弱势模板（天将强攻 25% / 召唤师玲珑 33% / 修者御剑 45%）施加契合度折扣，
//     引导阵容优先落入龙守御剑 (51%) / 禁地御剑 (47%) / 高费拼多多，除非确实手握压倒性弈徽与高星核心！
func MaybePivotCompForDiff(current *CompTemplate, panel *protocol.XianYiMainPanel, diffID int32) *CompTemplate {
	if current == nil || current.LockedGoal || panel == nil {
		return current
	}
	adjAffinity := func(c *CompTemplate) int {
		sc := compAffinity(c, panel)
		if diffID >= 35 {
			switch c.ID {
			case "tianjiang_carry":
				sc = sc * 82 / 100
			case "summoner_linglong":
				sc = sc * 86 / 100
			case "xiuzhe_sword_burst":
				sc = sc * 90 / 100
			}
		}
		return sc
	}
	cores := buildCoreComps()
	curScore := adjAffinity(current)
	best := current
	bestScore := curScore

	// 从「高费拼多多」切向明确单核体系阈值较低；已在明确体系间切换需显著领先 (+15% 且 +18 分)
	for _, c := range cores {
		if c.ID == current.ID {
			continue
		}
		sc := adjAffinity(c)
		need := curScore + curScore*15/100 + 18
		if current.ID == "flex_high_cost" {
			need = curScore + 12
		} else if panel.NowStage >= 3 {
			// 阶段 3 已经成型定阵并投入了 5 回合买牌与装备，严禁因微弱契合度波动在 3-1/3-2 临阵换帅！
			need = curScore + curScore*30/100 + 40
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
		switch {
		case meta.Cost >= 5:
			starNum = 800 // 官方 ArrYiZiAttr: 3★5费 9999万血 / 1820万~4860万三攻 = 无脑通杀
		case meta.Cost == 4:
			starNum = 340 // 官方 ArrYiZiAttr: 3★4费辅战 1035万三攻 (近 2倍 2★帝俊), 主战 673万三攻
		default:
			starNum = 250 // 1~3费 3★ 2.25x 血攻 + 满级技能
		}
	}
	p := costBase * starNum / 100
	if meta.LocType == 2 && meta.Cost >= 4 && meta.YiZiType != 32 {
		p = p * 108 / 100 // 4/5 费核心绝伤主C斩杀Boss权重（排除实盘胜率偏低的轩辕黄帝）
	}
	// 实盘 128 局 3-10 首领战统计校准：羲和(38)与帝俊(39)在全部通关局命中率 100%，缺羲和 0 胜；轩辕黄帝(32)胜率仅 2.3%。
	switch meta.YiZiType {
	case 38: // 羲和（5费主战，龙守+征服者，3-10 必带核心）
		p = p * 122 / 100
	case 40: // 黑无常（5费护卫主坦，420万血+196万防，D35+ 2★实盘胜率 71.9% vs 41.5%）
		p = p * 118 / 100
	case 39: // 帝俊（5费辅战，天将+御剑者，3-10 必带核弹）
		p = p * 115 / 100
	case 41: // 干将（5费辅战，禁地+御剑者；207局实盘 3-10 胜负差全场第一 +45.4%！）
		p = p * 114 / 100
	case 42: // 梦瑶（5费辅战，修者+气修，全队高速回气发动绝技）
		p = p * 106 / 100
	case 32: // 轩辕黄帝（4费主战脆皮，避免挤占圣青龙/白虎/羲和主战席位）
		p = p * 88 / 100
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
		// 3-9~3-10 决战波：禁地守卫(B7)官方局内 0 战斗属性（纯宝箱经济羁绊），决战期不给买牌凑羁绊加分！
		if stage >= 3 && round >= 9 && bid == 7 && !(comp != nil && comp.LockedGoal && comp.PrimaryBonds[7] >= 12) {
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
			if bid == 6 && (nextTier == 2 || (nextTier >= 3 && emblemCounts[6] >= 1)) {
				add += 75 // 3龙守(或有龙守弈徽冲4/6龙守) Lv.8/10 金橙龙珠质变；无徽不盲追4龙守防塞入十九妹/仙黄天化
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

// FiveCostChaseInfo 描述当前对局的 5 费冲三星聚焦状态（2 候选 -> >=6 张自动单锁 1 名核弹冲刺）。
type FiveCostChaseInfo struct {
	LeadType           int32 // 张数最多的 5 费目标 (4..8 张)
	LeadCopies         int   // 主目标当前累计张数 (1★=1, 2★=3)
	SecondType         int32 // 第二 5 费候选 (仅在 LeadCopies<6 时并行收集)
	SecondCopies       int
	SingleLock         bool  // LeadCopies >= 6 且尚未合出 3★ 5 费 -> 进入单锁全力冲刺模式！
	HasCompleted3Star5 bool  // 场上/备战已合出 3★ 5 费
}

func fiveCostChaseTieRank(yt int32) int {
	switch yt {
	case 38: // 羲和
		return 6
	case 39: // 帝俊
		return 5
	case 41: // 干将（207局 3-10 胜负差第一 +45.4%）
		return 4
	case 40: // 黑无常
		return 3
	case 37: // 姜子牙
		return 2
	case 42: // 梦瑶
		return 1
	default:
		return 0
	}
}

// AnalyzeLv10FiveCostChase 扫描当前场上与备战席的全部 5 费弈子张数，选出最接近三星的 1~2 名 5 费目标。
func AnalyzeLv10FiveCostChase(panel *protocol.XianYiMainPanel) FiveCostChaseInfo {
	var info FiveCostChaseInfo
	if panel == nil {
		return info
	}
	copies := make(map[int32]int)
	onBoard := make(map[int32]bool)
	for _, u := range panel.Units {
		um, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || um.Cost < 5 || um.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
			onBoard[um.YiZiType] = true
		}
		switch u.Star {
		case 1:
			copies[um.YiZiType]++
		case 2:
			copies[um.YiZiType] += 3
		default:
			copies[um.YiZiType] += 9
			info.HasCompleted3Star5 = true
		}
	}
	type cand struct {
		yt      int32
		copies  int
		onBoard bool
		rank    int
	}
	cands := make([]cand, 0, len(copies))
	for yt, c := range copies {
		if c >= 4 && c < 9 {
			cands = append(cands, cand{yt: yt, copies: c, onBoard: onBoard[yt], rank: fiveCostChaseTieRank(yt)})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].copies != cands[j].copies {
			return cands[i].copies > cands[j].copies
		}
		if cands[i].onBoard != cands[j].onBoard {
			return cands[i].onBoard
		}
		if cands[i].rank != cands[j].rank {
			return cands[i].rank > cands[j].rank
		}
		return cands[i].yt > cands[j].yt
	})
	if len(cands) >= 1 {
		info.LeadType = cands[0].yt
		info.LeadCopies = cands[0].copies
	}
	if len(cands) >= 2 {
		info.SecondType = cands[1].yt
		info.SecondCopies = cands[1].copies
	}
	if info.LeadCopies >= 6 && !info.HasCompleted3Star5 {
		info.SingleLock = true
	}
	return info
}


// Lv10FiveCostRollBudget 基于官方 r398-01 10级商店 25% 五费概率 (6种五费 => 单格命中 1/24，期望 14.6金/张)
// 与 10,000 次蒙特卡洛负二项分位数，返回「还差 k 张三星五费」达到 ~80% 成功率所需的精确 D 牌+买卡总预算：
//   k=1(8张): 22g | k=2(7张): 38g | k=3(6张): 54g | k=4(5张): 70g | k=5(4张): 86g | k=6(3张): 102g
func Lv10FiveCostRollBudget(missingCopies int) int32 {
	if missingCopies < 1 {
		missingCopies = 1
	}
	if missingCopies > 6 {
		missingCopies = 6
	}
	return int32(16*missingCopies + 6)
}

// BestFiveCostCopies 返回当前场上+备战席任意 5 费弈子的最高持有张数 (0..9)。
func BestFiveCostCopies(panel *protocol.XianYiMainPanel) int {
	if panel == nil {
		return 0
	}
	copies := make(map[int32]int)
	best := 0
	for _, u := range panel.Units {
		um, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || um.Cost < 5 || um.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		switch u.Star {
		case 1:
			copies[um.YiZiType]++
		case 2:
			copies[um.YiZiType] += 3
		default:
			copies[um.YiZiType] += 9
		}
		if copies[um.YiZiType] > best {
			best = copies[um.YiZiType]
		}
	}
	return best
}

// EstimateBenchLiquidationGold 估算当前备战席可安全变现的金币总额（排除目标 5 费、带装备卡、玲珑及场上 1★ 核心三神听牌）。
func EstimateBenchLiquidationGold(panel *protocol.XianYiMainPanel, leadType int32) int32 {
	if panel == nil {
		return 0
	}
	board1StarCore := make(map[int32]bool)
	for _, u := range panel.Units {
		if (u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist) && u.Star == 1 {
			if um, ok := protocol.XianYiChampions[u.YiZiID]; ok && (um.YiZiType == 38 || um.YiZiType == 39 || um.YiZiType == 40 || um.YiZiType == 41) {
				board1StarCore[um.YiZiType] = true
			}
		}
	}
	var total int32
	for _, u := range panel.Units {
		if u.Zone != protocol.XianYiZoneBench || len(u.Equips) > 0 {
			continue
		}
		um, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || um.YiZiType == protocol.XianYiTypeLingLong || (leadType > 0 && um.YiZiType == leadType) {
			continue
		}
		if board1StarCore[um.YiZiType] {
			continue
		}
		refund := um.Cost
		if u.Star == 2 && refund > 1 {
			refund = um.Cost * 2
		}
		total += refund
	}
	return total
}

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
	if comp == nil || !comp.LockedGoal {
		switch meta.YiZiType {
		case 38: // 羲和：3-10 必带核心
			score += 26
		case 39: // 帝俊：3-10 必带辅战核弹
			score += 22
		case 40: // 黑无常：5费 T0 主坦（D35+ 2★实盘胜率 71.9%）
			score += 24
		case 41: // 干将：5费辅战御剑核心（207局 3-10 胜负差第一 77.2% vs 31.8% = +45.4%！）
			score += 22
		case 42: // 梦瑶：5费气修回气辅战
			score += 14
		case 30: // 圣青龙：4费龙守主力
			score += 12
		case 26: // 白虎：3费三羁绊(天将/龙守/御剑)，3龙守关键拼图
			score += 14
		case 32: // 轩辕黄帝：避免抢占前排格与资金
			score -= 18
		}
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

	// 先统计场上高费成型度（全队 1★ 高费未升完前，严禁提前浪费金币和备战席追 3★！）
	deployedHi45 := 0
	deployed1StarHi := 0
	deployed2StarHi := 0
	for _, u := range panel.Units {
		if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
			if protocol.XianYiChampions[u.YiZiID].Cost >= 4 {
				deployedHi45++
				if u.Star >= 2 {
					deployed2StarHi++
				} else {
					deployed1StarHi++
				}
			}
		}
	}

	// 统计当前正在定向追 3★ 的高费目标数（已有 4+ 张同名 4/5 费，即双2★ 或 2★+1★），最多同时聚焦 2 名防爆备战席！
	typeCopies := make(map[int32]int)
	for _, u := range panel.Units {
		if um, ok := protocol.XianYiChampions[u.YiZiID]; ok && um.Cost >= 4 {
			switch u.Star {
			case 1:
				typeCopies[um.YiZiType]++
			case 2:
				typeCopies[um.YiZiType] += 3
			default:
				typeCopies[um.YiZiType] += 9
			}
		}
	}
	active3StarTargets := 0
	active3Star5Cost := 0
	for yt, cnt := range typeCopies {
		if cnt >= 4 && cnt < 9 {
			active3StarTargets++
			for _, u := range panel.Units {
				if um, ok := protocol.XianYiChampions[u.YiZiID]; ok && um.YiZiType == yt && um.Cost >= 5 {
					active3Star5Cost++
					break
				}
			}
		}
	}

	// 5 费追三星严格单核纪律（9 级与 10 级全程生效）：
	//   - 5 费卡池极深且单张成本高昂 (~14.6金/张)，即使到了 10 级也严禁同时开 2 个 5 费追 3★（防双向抽干金币+爆备战席）；
	//   - 一旦任意 5 费已开始追三 (LeadCopies >= 4) 且尚未合出 3★ 5 费，禁止再买其他已 2★ 5 费的第 4+ 张
	//     （仅豁免：直接差 1 张合 3★ 的第 9 张，或 4 vs 4 并列时直接合双 2★ 跃升 6 张反超单锁）；
	//   - 10 级停追全新 4 费三星（除非已听 8 张差 1 张）；主目标达 6 张 (SingleLock) 后彻底封禁所有非目标已 2★ 卡！
	lv10FiveMode := panel.NowStage >= 3 && panel.GameLevel >= 10
	chase := AnalyzeLv10FiveCostChase(panel)
	if !chase.HasCompleted3Star5 {
		if chase.LeadType > 0 && chase.LeadCopies >= 4 && meta.Cost >= 5 && same2 >= 1 && meta.YiZiType != chase.LeadType {
			instant3Star := same2 >= 2 && same1 >= 2
			canLeapToSingleLock := chase.LeadCopies < 5 && same2 == 1 && same1 >= 2
			if !instant3Star && !canLeapToSingleLock {
				return 0
			}
		}
		if lv10FiveMode {
			if chase.SingleLock && same2 >= 1 && meta.YiZiType != chase.LeadType {
				if !(meta.Cost == 4 && same2 >= 2 && same1 >= 2) {
					return 0
				}
			}
			if !chase.SingleLock && same2 == 1 && meta.Cost == 4 {
				return 0
			}
		}
	}

	// 已有 2★ 时的追 3★ 门控：
	//   - 场上仍有 >=2 名 1★ 高费待升 2★ 时，严禁买单 2★ 的第 4 张挤占 2★ 搜牌资金（10 级 5 费允许 <=2 名 1★）；
	//   - 一旦 9/10 级全队基本全 2★，精准解锁「定向追 1~2 名核心 4/5 费 3★」：
	//     3★ 5 费 = 9999 万血 / 4860 万攻（无脑通杀），3★ 4 费辅战 = 1035 万攻（近 2 倍 2★ 帝俊）！
	if same2 == 1 {
		minCoin3 := int32(20)
		if panel.NowStage >= 3 && panel.GameLevel >= 9 {
			if same1 >= 1 {
				minCoin3 = 5 // 已投入追梦的第 5/6 张，有钱必拿
			} else if meta.Cost >= 5 && onBoard {
				minCoin3 = 8
				if panel.GameLevel >= 10 || panel.NowRound >= 7 {
					minCoin3 = 5
				}
			} else if meta.Cost == 4 && onBoard && meta.PosType == 2 {
				minCoin3 = 10 // 4 费辅战 3★ 拥有 1035 万三攻核弹
			} else {
				minCoin3 = 16
			}
		}
		focusOK := true
		if same1 == 0 {
			if benchCnt >= 8 {
				focusOK = false
			} else if meta.Cost >= 5 && active3Star5Cost >= 1 {
				focusOK = false // 5 费严禁同时追 2 名 3★（无论 9 级还是 10 级）
			} else if active3StarTargets >= 2 {
				focusOK = false
			}
		}
		max1Star := 1
		if lv10FiveMode && meta.Cost >= 5 {
			max1Star = 2 // 10 级 10~11 人口允许 1~2 名新上 1★ 卡，不阻断 25% 商店五费追三！
		}
		readyFor3Star := deployed1StarHi <= max1Star && deployed2StarHi >= 5 && panel.Coin >= minCoin3 && meta.Cost >= 4 && (bondHits > 0 || onBoard) && focusOK
		if !readyFor3Star {
			return 0
		}
		if same1 >= 2 {
			if meta.Cost >= 5 {
				score += 135 // 第 6 张立合双 2★ 5 费并触发单锁！
			} else {
				score += 85
			}
		} else if same1 == 1 {
			if meta.Cost >= 5 {
				score += 75
			} else {
				score += 48
			}
		} else {
			if meta.Cost >= 5 && onBoard {
				score += 42 // 第 4 张定向开启 5 费追 3★
			} else if meta.Cost == 4 && onBoard && meta.PosType == 2 {
				score += 20
			} else {
				score += 5
			}
		}
	} else if same1 >= 2 && same2 >= 2 {
		// 差一张合三星！
		if meta.Cost >= 5 {
			if chase.SingleLock && meta.YiZiType == chase.LeadType {
				score += 550 // 单锁冲刺第 9 张：无条件直接终结比赛！
			} else {
				score += 420 // 3★ 5 费 = 直接终结比赛！
			}
		} else if meta.Cost == 4 {
			score += 300
		} else if meta.Cost == 3 {
			score += 160
		} else if panel.NowStage <= 2 {
			score += 100
		} else {
			score += 45
		}
	} else if same2 >= 2 && same1 == 1 && meta.Cost >= 4 && (bondHits > 0 || onBoard) {
		// 第 8 张（距 3★ 仅差 1 张！）
		if meta.Cost >= 5 {
			if chase.SingleLock && meta.YiZiType == chase.LeadType {
				score += 290
			} else {
				score += 210
			}
		} else {
			score += 145
		}
	} else if same1 >= 2 {
		// 差一张合二星（且目前尚未拥有 2★ -> 确定性即时战力质变！）
		if meta.Cost >= 4 {
			score += 185
		} else if meta.Cost == 3 {
			score += 105
		} else if panel.NowStage <= 2 || onBoard {
			score += 80
		} else {
			score += 20
		}
	} else if same1 == 1 {
		if meta.Cost >= 4 {
			if onBoard {
				score += 88 // 场上 1★ 4/5 费听牌升 2★ 最高优先级
			} else {
				score += 72
			}
		} else if meta.Cost == 3 && (bondHits > 0 || onBoard) {
			score += 38
		} else if panel.NowStage == 1 {
			score += 34 // 阶段 1 积极拿对子保连胜
		}
	} else if same2 >= 2 && meta.Cost >= 4 && (bondHits > 0 || onBoard) {
		if meta.Cost >= 5 {
			if chase.SingleLock && meta.YiZiType == chase.LeadType {
				score += 195 // 单锁冲刺第 7 张（距三星五费仅差 2 张）
			} else {
				score += 135 // 第 7 张（双 2★ 5 费冲 3★）
			}
		} else {
			score += 95
		}
	} else if same2 >= 2 && meta.Cost == 3 && onBoard && panel.NowStage <= 2 {
		score += 45
	}

	// 阶段 3 场上高费已基本满编 (>=6) 时：
	// 对「手上0张、未上阵、且不能立刻凑羁绊阶位」的全新 1★ 4费单卡一律降权到购买线(60)以下，
	// 彻底消除「买进备战席 -> 下回合满格再卖掉」的内耗，同时给 5 费三星腾出备战席与金币！
	threshCap := 40
	if deployed2StarHi >= 5 {
		threshCap = 95 // 已成型 5+ 个 2★ 高费后，仅真正的质变大羁绊(如 3龙守/4御剑/2召唤 >=95)才买全新 0 张 1★ 4费！
	}
	if panel.NowStage >= 3 && deployedHi45 >= 6 &&
		same1 == 0 && same2 == 0 && !onBoard && meta.Cost == 4 && threshBonus < threshCap &&
		!(comp != nil && comp.LockedGoal) {
		if !(!hasStrongTank && tankPriority(meta) >= 2) && !(meta.PosType == 2 && distinctAssist < needAssist) {
			if score > 42 {
				score = 42
			}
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

	// 成就锁羁绊模式（D1 速刷满级天缘）：凡是目标羁绊尚未拥有的新角色，无视费用直接高优收齐！
	isLockedNewMember := comp != nil && comp.LockedGoal && primaryHitWeight >= 12 && !onBoard && same1 == 0 && same2 == 0
	if isLockedNewMember {
		score += 180
	}

	// 阶段 2 中后期与阶段 3：严格屏蔽 1~2 费非核心低价值牌
	if panel.NowStage >= 3 && meta.Cost <= 2 {
		if !onBoard || same1 < 2 {
			if !(isLockedNewMember || (comp != nil && comp.LockedGoal && primaryHitWeight >= 12 && threshBonus > 0)) {
				return 0
			}
		}
	}
	if panel.NowStage == 2 && panel.NowRound >= 5 && meta.Cost == 1 {
		if !onBoard || same1 < 2 {
			if !(isLockedNewMember || (comp != nil && comp.LockedGoal && primaryHitWeight >= 12 && threshBonus > 0)) {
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
	bondLowCost := make(map[int32]int)
	summonerLowCost := 0
	hasJiangZiya, hasChangE, hasJingKe := false, false, false
	seenType := make(map[int32]bool)
	total := 0
	tankCount := 0
	hasLingLongUnit := false

	for _, u := range units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok {
			continue
		}
		if meta.YiZiType == protocol.XianYiTypeLingLong {
			hasLingLongUnit = true
			total += 1200 // 玲珑幻象不占人口
			continue
		}
		total += officialUnitStatPower(meta, u.Star)
		for _, eq := range u.Equips {
			if em, eok := protocol.XianYiEquips[eq.ItemID]; eok {
				switch em.TypeID {
				case 3: // 金炼法宝
					total += 140
				case 2, 4, 5: // 基础法宝/弈徽/神通
					total += 85
				default:
					total += 30
				}
			} else {
				total += 60
			}
		}
		if meta.PosType == 1 && tankPriority(meta) >= 2 {
			tankCount++
		}
		if !seenType[meta.YiZiType] {
			seenType[meta.YiZiType] = true
			switch meta.YiZiType {
			case 37:
				hasJiangZiya = true
			case 35:
				hasChangE = true
			case 28:
				hasJingKe = true
			}
			for _, bid := range meta.Bonds {
				if bid == 2 && meta.Cost <= 3 {
					summonerLowCost++
				}
			}
			for _, bid := range meta.Bonds {
				if bid > 0 {
					bondCounts[bid]++
					if meta.Cost <= 2 {
						bondLowCost[bid]++
					}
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
		// 3-9~3-10 决战波：禁地守卫(B7)官方局内 0 战斗属性（仅充能宝箱），常规冲境直接清零让位于真战斗羁绊
		// （6御剑/4龙守/4护卫/4修者/2召唤）；成就锁 6禁地 局保留！
		if stage >= 3 && round >= 9 && bid == 7 && !(comp != nil && comp.LockedGoal && comp.PrimaryBonds[7] >= 12) {
			continue
		}
		// 成就锁羁绊模式（D1 速刷满级天缘）：按唯一人数线性加权确保全部目标羁绊弈子优先上阵！
		if comp != nil && comp.LockedGoal && comp.PrimaryBonds[bid] >= 12 {
			total += int(cnt) * 900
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
			// 召唤类羁绊真实战力补偿：SelectBestLineupAt 评估候选阵容时未传入 0 人口幻象，
			// 若不给 2 召唤师(白嫖玲珑) 与 2 龙守(白嫖神龙幻象) 补偿底分，3-10 前极易误拆羁绊导致幻象消失！
			if bid == 2 && !hasLingLongUnit {
				// 阶段 2/3 免费 0 人口 3★ 玲珑等同白嫖 1 名带 2~3 件成品装的 2★ 高费主战（实盘 D28/D29 通关率极高），
				// 必须给足底分 (+840/+1000) 彻底杜绝 3-10 首领前为凑杂羁绊拆掉 2 召唤师导致 10 打变 9 打！
				if stage >= 2 {
					pts += 680 + tier*160
				} else {
					pts += 320 + tier*140
				}
			} else if bid == 6 {
				// 龙守神龙幻象分阶真实战力补偿（实盘 442 局 D30+ 验证：3龙守 68~78%，无徽强塞低费凑4龙守 D37+ 反而掉至 46%）：
				//   1阶(2人)=+220；2阶(3人)=+480（羲和+圣青龙+白虎黄金配比）；
				//   3阶(4人)：有龙守弈徽给 +780，无弈徽封顶 +520（杜绝踢掉 2召唤3★玲珑/2★黑无常 硬上十九妹+仙黄天化！）
				switch tier {
				case 1:
					pts += 220
				case 2:
					pts += 480
				case 3:
					if emblemCounts[6] >= 1 {
						pts += 780
					} else {
						pts += 520
					}
				default:
					pts += 1180
				}
			}
			if tier == maxTier {
				// 成就锁定目标羁绊保留保底质变分，常规局按真实满级天缘价值表区分真假质变！
				if comp != nil && comp.LockedGoal && comp.PrimaryBonds[bid] >= 12 {
					pts += 2500
				} else {
					spike := maxBondSpikeBonus(bid, emblemCounts[bid], stage, round)
					// 阶段 3 无御剑弈徽时，若强行塞入 1~2 费低费卡（如金明成/后羿）硬凑 6 御剑，取消满级质变溢价避免踢掉羲和！
					if stage >= 3 && bid == 9 && emblemCounts[bid] == 0 && bondLowCost[bid] > 0 {
						spike = 0
					}
					pts += spike
				}
			}
			total += pts
		}
	}
	// 官方 ObjBondEffect[5] 机制：玲珑的基础属性 = 己方召唤师属性均值！
	// 当召唤师卡在 3 人（未达 4 召唤档位，0 额外羁绊收益）时，额外挂低费召唤师或荆轲会稀释姜子牙(5费)+嫦娥(4费)赋予玲珑的均值三攻！
	if stage >= 2 && bondCounts[2] == 3 && !(comp != nil && comp.LockedGoal && comp.PrimaryBonds[2] >= 12) {
		if summonerLowCost > 0 {
			total -= 160
		} else if hasJiangZiya && hasChangE && hasJingKe {
			total -= 95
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

// unitOwnedCopies 统计指定 YiZiType 在场上与备战席的累计张数（1★=1、2★=3、3★=9）。
func unitOwnedCopies(units []protocol.XianYiUnit, yiziType int32) int {
	copies := 0
	for _, u := range units {
		m, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || m.YiZiType != yiziType {
			continue
		}
		switch u.Star {
		case 1:
			copies++
		case 2:
			copies += 3
		case 3:
			copies += 9
		}
	}
	return copies
}

// chestEquipDeficitScore 按当前阵容真实缺口（主坦承伤 / 羲和第2件山河图 / 主C输出 / 唯一光环）动态评估装备收益。
func chestEquipDeficitScore(
	eqID int32,
	hasTeamUniqueFamily func(int32) bool,
	tankCoreCount, carryDpsCount int,
	xiheNeedsShanHe, hasUtilityUnit bool,
) int {
	if hasTeamUniqueFamily(eqID) {
		return -85 // 已有同款团队唯一光环装（玄黄宝塔/紫金铃/三宝玉如意），绝不重复拿第2件！
	}
	switch eqID {
	case 11099, 11114: // 山河社稷图（主坦核心 + 羲和第2件锁血保活）
		if tankCoreCount == 0 {
			return 72
		}
		if tankCoreCount == 1 {
			return 52
		}
		if xiheNeedsShanHe {
			return 46
		}
		if tankCoreCount >= 3 && carryDpsCount < 3 {
			return -24
		}
		return 18
	case 11102, 11117, 11101, 11116: // 八卦仙衣 / 太极符印
		if tankCoreCount == 0 {
			return 64
		}
		if tankCoreCount == 1 {
			return 44
		}
		if tankCoreCount >= 3 && carryDpsCount < 3 {
			return -28
		}
		return 14
	case 11098, 11113: // 玄黄宝塔（首件全队减伤+护盾，非重复）
		if tankCoreCount < 2 {
			return 66
		}
		return 44
	case 11096, 11111, 11093, 11108, 11094, 11109, 11097, 11112, 11106, 11121: // T0 核弹输出装（盘古幡/南明/猎魂/飞龙/九霄）
		if carryDpsCount < 3 {
			return 58
		}
		if carryDpsCount < 5 {
			return 36
		}
		return 18
	case 11104, 11119, 11100, 11115: // 三宝玉如意 / 紫金铃（首件全队易损/虚弱光环）
		if tankCoreCount >= 2 && carryDpsCount >= 2 && hasUtilityUnit {
			return 50
		}
		return 28
	case 11107, 11122: // 崆峒龙印
		if carryDpsCount < 4 {
			return 30
		}
		return 16
	case 11095, 11110: // 混元金斗
		if tankCoreCount < 3 {
			return 22
		}
		return 8
	case 11103, 11118: // 通天神火柱（偏慢热兜底）
		return 6
	case 11105, 11120: // 七宝妙树
		if hasUtilityUnit {
			return 14
		}
		return -20
	}
	return 10
}

// emblemBreakpointBonus 评估新增一枚指定羁绊弈徽是否能立刻跨过真实羁绊档位（如 3→4 / 5→6 质变）。
func emblemBreakpointBonus(bondID int32, comp *CompTemplate, panel *protocol.XianYiMainPanel) (bonus int, crossesMajor bool) {
	if bondID <= 0 || panel == nil {
		return 0, false
	}
	bm, ok := protocol.XianYiBonds[bondID]
	if !ok {
		return 0, false
	}
	bc, _ := boardBondCounts(panel.Units)
	cur := bc[bondID]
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
	isPrimary := comp != nil && comp.PrimaryBonds[bondID] > 0
	if nextTier > curTier {
		if isPrimary && nextTier >= 2 {
			bonus += 75
			crossesMajor = true
		} else if isPrimary {
			bonus += 38
		} else if nextTier >= 2 {
			bonus += 32
		} else {
			bonus += 18
		}
	} else if curTier >= 2 {
		// 当前已激活中高档位且加 1 枚不能立刻跳档（如 4→5 卡在 6 之前），扣分防浪费自选弈徽！
		bonus -= 22
	}
	emCnt := countPanelEmblems(panel)[bondID] + 1
	if spike := maxBondSpikeBonus(bondID, emCnt, panel.NowStage, panel.NowRound); spike >= 300 && cur >= 2 {
		bonus += 45
		if isPrimary || cur >= 3 {
			crossesMajor = true
		}
	}
	return bonus, crossesMajor
}

// ShouldDeferChoiceChest 判断多选一自选箱是否应延迟到中后期再开，以根据真实阵容/装备/升星缺口最大化收益：
//   - 仅作用于多选一箱（XianYiBoxSelected && len(StashItems) >= 2）；随机箱/溢出箱/含可立刻合冠冕的仙神棋一律立开；
//   - 3-8~3-10 决战绝不延迟，全部清箱；
//   - 弈徽自选箱 (11328)：阶段1及未锁阵阶段2延迟，待 2-6+/3-1 定阵后按真实羁绊档位缺口开启（低血保命或立刻跳主羁绊大档位时提前开）；
//   - 灵材自选箱 (11295)：背包无配对灵材时延迟（0战力且兼顾虚室生白），一旦背包有配对灵材可立合急缺 T0 神装或攒够 2 个自选灵材箱即开；
//   - 法宝/金炼自选箱 (11296/11297)：防阶段2掉血红线——仅在阶段1(1-1~1-9 满血稳赢)或阶段2前期(2-1~2-5 极健康且稳赢)短暂观望掉落，一旦掉血/打不过/到 2-6 立刻开启止血；
//   - 弈子自选箱：延迟至能直接凑出 2★ (已有2张) 或 3★ (已有8张)，或 3-6+ / 低血救命时开启！
func ShouldDeferChoiceChest(
	ch protocol.XianYiLootChest,
	panel *protocol.XianYiMainPanel,
	comp *CompTemplate,
	ready CombatReadiness,
	justLost bool,
	diffID int32,
) bool {
	if panel == nil || ch.PlayerBoxID <= 0 || ch.ItemNum <= 0 || len(ch.StashItems) < 2 {
		return false
	}
	if protocol.XianYiBoxTypes[ch.ItemID] != protocol.XianYiBoxSelected {
		return false
	}
	// 3-8~3-10 决战绝不留箱，全部兑现成终局战力！
	if panel.NowStage >= 3 && panel.NowRound >= 8 {
		return false
	}
	// 若自选箱内含仙棋(11123)/神棋(11124)且背包已有另一颗可立刻合冠冕(+1人口)，立即开启！
	bagHasCrownMat := false
	bagMats := make(map[int32]int)
	ownedEquips := make(map[int32]int)
	for _, b := range panel.Bag {
		if b.ItemID == 11123 || b.ItemID == 11124 {
			bagHasCrownMat = true
		}
		if eq, ok := protocol.XianYiEquips[b.ItemID]; ok && eq.TypeID == 1 {
			bagMats[b.ItemID]++
		}
		ownedEquips[b.ItemID]++
	}
	for _, u := range panel.Units {
		for _, eq := range u.Equips {
			ownedEquips[eq.ItemID]++
		}
	}
	for _, opt := range ch.StashItems {
		if (opt.ItemID == 11123 || opt.ItemID == 11124) && bagHasCrownMat {
			return false
		}
	}

	// 识别多选一箱内容类别
	hasChamp, hasEmblem, hasMat, hasFinishedEquip := false, false, false, false
	for _, opt := range ch.StashItems {
		if _, ok := protocol.XianYiChampions[opt.ItemID]; ok {
			hasChamp = true
		} else if eq, ok := protocol.XianYiEquips[opt.ItemID]; ok {
			switch eq.TypeID {
			case 4:
				hasEmblem = true
			case 1:
				hasMat = true
			case 2, 3:
				hasFinishedEquip = true
			}
		}
	}

	// 1. 弈子自选箱（如 5 费自选箱）：能立合 2★/3★ 立即开；否则健康时留到中后期当万能升星券！
	if hasChamp && !hasFinishedEquip && !hasEmblem {
		for _, opt := range ch.StashItems {
			if cm, ok := protocol.XianYiChampions[opt.ItemID]; ok {
				copies := unitOwnedCopies(panel.Units, cm.YiZiType)
				if copies == 2 || copies == 8 {
					return false // 立刻合 2★ 或 3★！
				}
			}
		}
		if panel.NowStage <= 2 {
			return panel.HP > 58
		}
		// 阶段 3 (3-1~3-5) 健康稳赢时继续留着等 2★/3★ 听牌；3-6+ 或承压立即开
		return panel.NowRound <= 5 && panel.HP >= 68 && ready.CanBeat && !justLost
	}

	// 2. 弈徽自选箱 (11328)：等定阵后再按真实羁绊档位缺口选
	if ch.ItemID == 11328 || (hasEmblem && !hasFinishedEquip) {
		if panel.NowStage <= 1 {
			return panel.HP > 48
		}
		if panel.NowStage == 2 {
			if panel.HP <= 55 {
				return false
			}
			if panel.NowRound <= 5 {
				return true
			}
			// 2-6~2-10：若仍未定阵 (flex_high_cost) 且血量健康则等到 3-1 锁阵后开；
			// 若已锁阵且能立刻跨过主羁绊大档位，或 2-10 且血量承压，则立即开启！
			if comp == nil || comp.ID == "flex_high_cost" {
				return panel.HP >= 60
			}
			for _, opt := range ch.StashItems {
				if eq, ok := protocol.XianYiEquips[opt.ItemID]; ok && eq.TypeID == 4 {
					if _, major := emblemBreakpointBonus(eq.BondID, comp, panel); major {
						return false
					}
				}
			}
			if panel.NowRound == 10 && (panel.HP < 75 || justLost) {
				return false
			}
			return panel.HP >= 72 && !justLost && ready.CanBeat
		}
		// 阶段 3 (3-1+) Pass 2 已经在搜完牌、布完阵后执行，直接按真实缺口开启！
		return false
	}

	// 3. 灵材自选箱 (11295)：无配对灵材时延迟留箱（0战力+保虚室生白），有配对可立合急缺 T0 装或攒够 2 箱时开
	if ch.ItemID == 11295 || (hasMat && !hasFinishedEquip) {
		hasTeamUniqueFamily := func(id int32) bool {
			switch id {
			case 11098, 11113:
				return ownedEquips[11098]+ownedEquips[11113] > 0
			case 11100, 11115:
				return ownedEquips[11100]+ownedEquips[11115] > 0
			case 11104, 11119:
				return ownedEquips[11104]+ownedEquips[11119] > 0
			}
			return isTeamUniqueEquip(id) && ownedEquips[id] > 0
		}
		totalMatChests := int32(0)
		for _, c2 := range panel.Chests {
			if c2.ItemNum > 0 && c2.ItemID == 11295 {
				totalMatChests += c2.ItemNum
			}
		}
		canCraftNeededT0 := false
		for _, opt := range ch.StashItems {
			for matID := range bagMats {
				if crafted, ok := protocol.XianYiFindCraftResult(matID, opt.ItemID); ok {
					if hasTeamUniqueFamily(crafted.ID) {
						continue
					}
					switch crafted.ID {
					case 11098, 11099, 11102, 11096, 11093, 11094, 11106, 11100, 11104, 11097, 11107:
						canCraftNeededT0 = true
					}
				}
			}
		}
		if canCraftNeededT0 {
			// 阶段 2+ 一旦能配对合出急缺 T0 成品装立即开；阶段 1 满血稳赢时可稍等，掉血/1-10/背包>=4件立即开
			if panel.NowStage >= 2 || justLost || panel.HP <= 82 || panel.NowRound == 10 || len(panel.Bag) >= 4 {
				return false
			}
			return true
		}
		// 背包无配对灵材：但若手里已攒 >=2 个灵材自选箱且进入中后期或承压，可直接开两箱定做任意 T0 神装！
		if totalMatChests >= 2 && (panel.NowStage >= 3 || (panel.NowStage == 2 && (panel.NowRound >= 6 || !ready.CanBeat || justLost || panel.HP < 76))) {
			return false
		}
		// 仅 1 个孤立灵材自选箱且背包无配对灵材：单开裸灵材零战力，留到有配对或 3-5+/残血！
		if panel.NowStage <= 2 {
			return panel.HP >= 58
		}
		return panel.NowRound <= 4 && panel.HP >= 62 && ready.CanBeat
	}

	// 4. 成品法宝 / 金炼法宝自选箱 (11296 / 11297)：严防阶段 2 掉血！
	//    仅在阶段 1 (1-1~1-9 极健康稳赢) 或阶段 2 前期 (2-1~2-5 极健康稳赢) 观望自然掉落，
	//    一旦进入 2-6 定阵、或任何掉血/打不过回合立刻开启，绝不揣着金炼神装掉血！
	if ch.ItemID == 11296 || ch.ItemID == 11297 || hasFinishedEquip {
		if panel.NowStage <= 1 && panel.NowRound <= 9 {
			return panel.HP >= 82 && !justLost && ready.CanBeat
		}
		if panel.NowStage == 2 && panel.NowRound <= 5 {
			hpGate := int32(84)
			if diffID >= 36 {
				hpGate = 86
			}
			return panel.HP >= hpGate && !justLost && ready.CanBeat
		}
		return false
	}

	return false
}

// ChooseChestItem 为自选宝箱按当前真实缺口（冠冕 > 缺口主坦/主C/光环神装 > 精准跳档弈徽 > 配对T0灵材 > 听牌升星弈子）挑选最优选项。
func ChooseChestItem(chest protocol.XianYiLootChest, comp *CompTemplate, panel *protocol.XianYiMainPanel) int32 {
	if len(chest.StashItems) == 0 {
		return 0
	}
	bestID := chest.StashItems[0].ItemID
	bestScore := -1 << 29
	carry := PickMainCarry(panel.Units, comp)
	bagMats := make(map[int32]int)
	ownedEquips := make(map[int32]int)
	for _, b := range panel.Bag {
		if eq, ok := protocol.XianYiEquips[b.ItemID]; ok && eq.TypeID == 1 {
			bagMats[b.ItemID]++
		}
		ownedEquips[b.ItemID]++
	}
	xiheNeedsShanHe := false
	hasUtilityUnit := false
	for _, u := range panel.Units {
		for _, eq := range u.Equips {
			ownedEquips[eq.ItemID]++
		}
		if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
			continue
		}
		um := protocol.XianYiChampions[u.YiZiID]
		if um.YiZiType == 38 && len(u.Equips) < 3 {
			hasSH := false
			for _, eq := range u.Equips {
				if eq.ItemID == 11099 || eq.ItemID == 11114 {
					hasSH = true
					break
				}
			}
			if !hasSH {
				xiheNeedsShanHe = true
			}
		}
		if um.YiZiType != protocol.XianYiTypeLingLong && len(u.Equips) < 3 && !(carry != nil && u.PlayerYiZiID == carry.PlayerYiZiID) && !(um.Cost >= 5 && u.Zone == protocol.XianYiZoneAssist) {
			hasUtilityUnit = true
		}
	}
	// 团队唯一光环装的基础版/金炼版成对去重（同款全队光环不可叠加，绝不从自选箱里重复拿第2件！）
	hasTeamUniqueFamily := func(id int32) bool {
		switch id {
		case 11098, 11113: // 玄黄宝塔
			return ownedEquips[11098]+ownedEquips[11113] > 0
		case 11100, 11115: // 紫金铃
			return ownedEquips[11100]+ownedEquips[11115] > 0
		case 11104, 11119: // 三宝玉如意
			return ownedEquips[11104]+ownedEquips[11119] > 0
		}
		return isTeamUniqueEquip(id) && ownedEquips[id] > 0
	}
	tankCoreCount := ownedEquips[11099] + ownedEquips[11114] + ownedEquips[11102] + ownedEquips[11117] + ownedEquips[11101] + ownedEquips[11116] + ownedEquips[11098] + ownedEquips[11113]
	carryDpsCount := ownedEquips[11096] + ownedEquips[11111] + ownedEquips[11093] + ownedEquips[11108] + ownedEquips[11094] + ownedEquips[11109] + ownedEquips[11097] + ownedEquips[11112] + ownedEquips[11106] + ownedEquips[11121]

	for _, opt := range chest.StashItems {
		sc := 10
		if opt.ItemID == 11123 || opt.ItemID == 11124 { // 仙棋 / 神棋
			sc += 160
			if ownedEquips[11123]+ownedEquips[11124] > 0 {
				sc += 60 // 立刻凑齐第 2 颗合成 +1 人口冠冕！
			}
		}
		if eq, ok := protocol.XianYiEquips[opt.ItemID]; ok {
			switch eq.TypeID {
			case 3: // 金炼法宝：按当前主坦/主C/光环真实缺口加权 + 团队唯一严格去重
				sc += 110 + chestEquipDeficitScore(eq.ID, hasTeamUniqueFamily, tankCoreCount, carryDpsCount, xiheNeedsShanHe, hasUtilityUnit)
				if carry != nil && isRecommendedEquip(carry.YiZiID, eq.ID) && !hasTeamUniqueFamily(eq.ID) {
					sc += 16
				}
			case 4: // 弈徽：按当前棋盘精确档位跃迁 + 阵容主羁绊动态评分
				sc += 68
				if comp != nil && eq.BondID > 0 {
					sc += comp.PrimaryBonds[eq.BondID] * 8
				}
				if eq.BondID > 0 {
					bpBonus, _ := emblemBreakpointBonus(eq.BondID, comp, panel)
					sc += bpBonus
				}
			case 2: // 基础法宝：按当前主坦/主C/光环真实缺口加权
				sc += 78 + chestEquipDeficitScore(eq.ID, hasTeamUniqueFamily, tankCoreCount, carryDpsCount, xiheNeedsShanHe, hasUtilityUnit)
				if carry != nil && isRecommendedEquip(carry.YiZiID, eq.ID) && !hasTeamUniqueFamily(eq.ID) {
					sc += 18
				}
			case 1: // 灵材：与背包现有灵材逐一试合，按合成成品的真实缺口分取最优！
				sc += 30
				bestCraft := -1 << 20
				for matID := range bagMats {
					if crafted, ok := protocol.XianYiFindCraftResult(matID, eq.ID); ok {
						cs := chestEquipDeficitScore(crafted.ID, hasTeamUniqueFamily, tankCoreCount, carryDpsCount, xiheNeedsShanHe, hasUtilityUnit)
						if cs >= 20 {
							cs += 35 // 立即可合成急缺成品装加权
						}
						if carry != nil && isRecommendedEquip(carry.YiZiID, crafted.ID) && !hasTeamUniqueFamily(crafted.ID) {
							cs += 15
						}
						if cs > bestCraft {
							bestCraft = cs
						}
					}
				}
				if bestCraft > -1<<19 {
					sc += bestCraft
				} else {
					// 尚无配对灵材时，按当前更缺坦装还是输出装选最泛用母材
					if tankCoreCount < 2 {
						if eq.ID == 11089 || eq.ID == 11090 { // 三防 / 生命 -> 山河/玄黄/八卦母材
							sc += 24
						}
					} else if eq.ID == 11088 || eq.ID == 11091 { // 三攻 / 暴击 -> 盘古幡/南明/猎魂母材
						sc += 22
					}
				}
			}
		} else if cm, ok := protocol.XianYiChampions[opt.ItemID]; ok {
			sc += UnitBuyScore(opt.ItemID, comp, panel)
			copies := unitOwnedCopies(panel.Units, cm.YiZiType)
			if copies == 8 {
				sc += 500 // 直接合成 3★！
			} else if copies == 2 {
				sc += 220 // 直接合成 2★！
			} else if cm.Cost >= 5 && copies == 7 {
				sc += 120
			} else if cm.Cost >= 5 && copies == 1 {
				sc += 65
			}
		}
		if sc > bestScore {
			bestScore = sc
			bestID = opt.ItemID
		}
	}
	return bestID
}

// PickMainCarry 从当前已上阵（主战或辅战、非玲珑）弈子中挑选第一主 C。
// 官方 ArrYiZiAttr 实测数值：
//   - 2星 5费辅战（帝俊/干将/梦瑶）：三攻 540 万、暴击/必杀 1800（3倍主战）、增伤+36%、不受击不死 -> 第一核弹主C！
//   - 2星 5费主战绝伤（羲和/姜子牙）：三攻 351 万、暴击 600、增伤+18%
//   - 2星 4费辅战（祝融/伏羲/嫦娥）：三攻 345 万、暴击 1152、增伤+30%
//   - 2星 4费主战绝伤（轩辕黄帝/唐僧）：三攻 224 万；战士（盘古/圣青龙）：三攻 172 万
// 因此通用三攻/暴击/绝伤神装（南明离火剑/盘古幡/飞龙宝杖/九霄雷符/猎魂枪/通天神火柱）必须优先堆给高星5费辅战与高星绝伤主C，
// 而纯前排受击/气势装（混元金斗/崆峒龙印）与纯坦装则通过 equipRoleFrontOnlyDPS / equipRoleTank 严格限定在 ZONE_FRONT！
func PickMainCarry(units []protocol.XianYiUnit, comp *CompTemplate) *protocol.XianYiUnit {
	var best *protocol.XianYiUnit
	bestScore := -1 << 30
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
		if u.Zone == protocol.XianYiZoneAssist {
			if meta.Cost >= 5 {
				sc += 230 // 帝俊/干将/梦瑶：540万三攻 + 1800暴必 + 不死核弹
			} else if meta.Cost == 4 {
				sc += 140 // 祝融/伏羲/嫦娥：345万三攻 + 1152暴必
			} else {
				sc += 35
			}
		} else {
			if meta.LocType == 2 { // 绝伤核心输出 (羲和/姜子牙/轩辕黄帝/荆轲/唐僧)
				sc += 160
			} else if meta.LocType == 1 { // 普攻战士输出 (盘古/圣青龙)
				sc += 85
			} else if meta.LocType == 3 { // 护卫纯坦不抢纯输出装
				sc -= 260
			}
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
