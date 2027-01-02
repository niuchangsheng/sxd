package xianyi

import (
	"sxd-pie-ng/internal/protocol"
)

// 回合类型常量（对齐官方 r398-01 ObjRoundType）
const (
	RoundTypeBattle   int8 = 1 // 普通战斗
	RoundTypeAward    int8 = 2 // 低难度奖励关（掉宝箱）
	RoundTypeStrategy int8 = 3 // 策略三选一 + 普通战斗
	RoundTypeBoss     int8 = 4 // 阶段首领（高难）
)

// HorizonPlanType 描述面向未来关键节点（2-10 / 3-1 / 3-10）的宏观经济路线。
type HorizonPlanType string

const (
	PlanEconEarly      HorizonPlanType = "econ_early"       // 阶段1保经济蓄势
	PlanFast9          HorizonPlanType = "fast_9"           // 预算充足且血量健康：速冲9级吃40%高费概率
	PlanStabilizeLv8   HorizonPlanType = "stabilize_lv8"    // 预算不足或掉血：8级先D成型再图9级
	PlanStage3Cap      HorizonPlanType = "stage3_cap"       // 阶段3拉满9级全员2★高费（有余钱可冲10级）
	PlanFinalBossAllIn HorizonPlanType = "final_boss_allin" // 3-8~3-10 决战：残值归零全仓换战力
)

// xianYiShopHighOdds 官方 r398-01 ArrShop 各等级商店出现 [4费%, 5费%] 的真实概率。
var xianYiShopHighOdds = map[int8][2]int{
	1:  {0, 0},
	2:  {0, 0},
	3:  {0, 0},
	4:  {0, 0},
	5:  {2, 0},
	6:  {5, 0},
	7:  {10, 1},
	8:  {22, 3},
	9:  {30, 10},
	10: {40, 25},
}

// RoundTypeFor 返回官方 ArrRoute 对应 (stage, round) 的精确回合类型。
func RoundTypeFor(stage, round int8) int8 {
	if stage >= 4 || round == 10 {
		return RoundTypeBoss
	}
	if round == 3 {
		return RoundTypeStrategy
	}
	if round == 6 || round == 9 || (stage == 1 && (round == 1 || round == 2)) {
		return RoundTypeAward
	}
	return RoundTypeBattle
}

// StreakBonusGold 对齐官方 ObjStreak：仅连胜奖（0/1/2/3/4 金），无连败补偿。
func StreakBonusGold(winStreak int8) int32 {
	switch {
	case winStreak >= 7:
		return 4
	case winStreak >= 5:
		return 3
	case winStreak >= 3:
		return 2
	case winStreak >= 1:
		return 1
	default:
		return 0
	}
}

// EconProfile 描述本局受开局环境与已选策略动态修正后的真实经济规则。
type EconProfile struct {
	InterestCapGold          int32 // 利息封顶金币（默认50；斩息问道=0；聚金守一=90；聚金盈满=100；金衍=80）
	BuyExpCost               int32 // 单次买经验花费（默认4；探囊摄子=3）
	PassiveExpPerRound       int32 // 每回合自然经验（默认2；斩息问道+4；七转问道7级后+8；疏席问道+3）
	ZeroSpendFreeMaxInterest bool  // 聚金守一(1) / 守一得机(55)：上回合0花费触发巨额奖励
	RollGivesExp             bool  // 散财问道(14)：付费刷新每次+2经验
	WantSmallBench           bool  // 疏席问道(38)：备战席<=4给+3经验/回合
	CurrentInterest          int32 // 当前金币可获利息
	WastedGold               int32 // 超出利息上限的零收益冗余金币
	Mod10Slack               int32 // 未达上限时当前整十零头 (coin % 10)
}

// ComputeEconProfile 结合 panel.StrategyIDs / EnvID 计算本局精确经济参数。
func ComputeEconProfile(panel *protocol.XianYiMainPanel) EconProfile {
	p := EconProfile{
		InterestCapGold:    50,
		BuyExpCost:         4,
		PassiveExpPerRound: 2,
	}
	if panel == nil {
		return p
	}
	hasStrat := make(map[int32]bool, len(panel.StrategyIDs))
	for _, sid := range panel.StrategyIDs {
		hasStrat[sid] = true
	}

	if hasStrat[8] { // 斩息问道：本局0利息，每回合+4经验
		p.InterestCapGold = 0
		p.PassiveExpPerRound += 4
	} else {
		if hasStrat[7] { // 聚金盈满：利息上限10 (100金)
			p.InterestCapGold = 100
		} else if hasStrat[1] { // 聚金守一：利息上限9 (90金)，0花费白送满息
			p.InterestCapGold = 90
			p.ZeroSpendFreeMaxInterest = true
		} else if hasStrat[9] || hasStrat[10] { // 金衍小成/大成：超50金部分每10金白送免费刷新
			p.InterestCapGold = 80
		}
	}
	if hasStrat[55] { // 守一得机：0花费下回合+2免费刷新
		p.ZeroSpendFreeMaxInterest = true
	}
	if hasStrat[2] { // 探囊摄子：买经验-1金 (3金买4经验)
		p.BuyExpCost = 3
	}
	if hasStrat[14] { // 散财问道：每次付费刷新+2经验
		p.RollGivesExp = true
	}
	if hasStrat[38] { // 疏席问道：备战席<=4时+3经验/回合
		p.WantSmallBench = true
		p.PassiveExpPerRound += 3
	}
	if panel.EnvID == 17 && panel.GameLevel >= 7 { // 七转问道：7级后每回合+8经验
		p.PassiveExpPerRound += 8
	}

	if p.InterestCapGold > 0 {
		capTier := p.InterestCapGold / 10
		curTier := panel.Coin / 10
		if curTier > capTier {
			curTier = capTier
		}
		p.CurrentInterest = curTier
		if panel.Coin > p.InterestCapGold {
			p.WastedGold = panel.Coin - p.InterestCapGold
		} else {
			p.Mod10Slack = panel.Coin % 10
		}
	} else {
		// 0 利息模式：全部金币留在手里都不产利息
		p.WastedGold = panel.Coin
	}
	return p
}

// ExpGoldNeeded 使用本局真实 BuyExpCost（3或4金）计算升到下一级所需精确金币。
func ExpGoldNeeded(level int8, gameExp int32, buyExpCost int32) (needExp int32, goldNeeded int32) {
	return ExpGoldNeededForDiff(level, gameExp, buyExpCost, 0)
}

func ExpGoldNeededForDiff(level int8, gameExp int32, buyExpCost int32, diffID int32) (needExp int32, goldNeeded int32) {
	if buyExpCost <= 0 {
		buyExpCost = 4
	}
	need, _ := ExpToNextLevelForDiff(level, gameExp, diffID)
	if need <= 0 {
		// 兼容更高难度额外升级惩罚：若累计经验已达上限但服务器等级尚未跳级，至少补 1 手买经验避免卡死！
		if level >= 4 && level < 10 {
			return 4, buyExpCost
		}
		return 0, 0
	}
	clicks := (need + 3) / 4
	return need, clicks * buyExpCost
}

// CombatReadiness 回答第一问：「当前阵容能否打过本回合？缺口多大？是否必须立刻花钱？」
type CombatReadiness struct {
	RoundType    int8
	CurrentPower int
	TargetPower  int
	CanBeat      bool
	PowerDeficit int
	MustWinNow   bool
}

// AssessCombatReadiness 结合当前最优上阵战力、ArrRoute 关型、难度系数与上回合 LastRemainMon 闭环评估胜算。
func AssessCombatReadiness(panel *protocol.XianYiMainPanel, comp *CompTemplate, diffID int32, justLost bool) CombatReadiness {
	if panel == nil {
		return CombatReadiness{CanBeat: true}
	}
	rt := RoundTypeFor(panel.NowStage, panel.NowRound)

	// 评估「当前已有棋子能摆出的最强阵容」战力
	front, assist := SelectBestLineupAt(panel.Units, panel.PopMax, comp, panel.NowStage, panel.NowRound)
	bestLineup := make([]protocol.XianYiUnit, 0, len(front)+len(assist))
	bestLineup = append(bestLineup, front...)
	bestLineup = append(bestLineup, assist...)
	// 若场上已有玲珑幻象，一并计入当前真实战力
	for _, u := range panel.Units {
		if m, ok := protocol.XianYiChampions[u.YiZiID]; ok && m.YiZiType == protocol.XianYiTypeLingLong {
			bestLineup = append(bestLineup, u)
		}
	}
	curPower := EvaluateBoardAt(bestLineup, comp, panel.NowStage, panel.NowRound)

	// 基于 700+ 场高难实盘校准的阶段基准战力曲线（修复原先 D30+ 3-10 虚高至 18,026 导致 CanBeat 恒假的问题）
	baseTarget := 400
	switch panel.NowStage {
	case 1:
		baseTarget = 320 + int(panel.NowRound)*145 // 1-1: 465 -> 1-10: 1770
	case 2:
		baseTarget = 1850 + int(panel.NowRound)*215 // 2-1: 2065 -> 2-10: 4000
	case 3:
		baseTarget = 4000 + int(panel.NowRound)*165 // 3-1: 4165 -> 3-5: 4825 -> 3-10: 5650
	default:
		baseTarget = 6800
	}

	// 按 ArrRoute 关型修正（奖励关低难、首领关高难）
	switch rt {
	case RoundTypeAward:
		baseTarget = baseTarget * 78 / 100
	case RoundTypeBoss:
		baseTarget = baseTarget * 116 / 100
	}

	// 按难度系数连续阶梯修正（取消 D30 提前封顶，真实拉开 D30 / D38 / D45 / D55+ 难度区分度，上限 245%）
	if diffID < 1 {
		diffID = 1
	}
	diffPct := 100
	if diffID <= 12 {
		diffPct += int(diffID-1) * 5 // D12: 155%
	} else if diffID <= 37 {
		diffPct += 11*5 + int(diffID-12)*8/5 // D30: 183%, D37: 195%
	} else {
		diffPct += 11*5 + 25*8/5 + int(diffID-37)*2 // D38: 197%, D45: 211%, D55: 231%
	}
	if diffPct > 245 {
		diffPct = 245
	}
	targetPower := baseTarget * diffPct / 100

	// 闭环反馈：若上一场刚输，按 LastRemainMon（敌方残怪数）动态抬高需求校准实际强度！
	if justLost {
		rem := panel.LastRemainMon
		switch {
		case rem >= 5:
			targetPower = maxInt(targetPower, curPower*138/100)
		case rem >= 3:
			targetPower = maxInt(targetPower, curPower*122/100)
		default:
			// 仅剩 1~2 怪或未报残怪：微调补强即可，避免恐慌花光经济
			targetPower = maxInt(targetPower, curPower*110/100)
		}
	}

	deficit := targetPower - curPower
	if deficit < 0 {
		deficit = 0
	}
	// 阶段 3 结构性硬门槛：若场上高费 <5 或 2★高费 <3，绝不判定为「稳过」，强制进入补强！
	qNow := AssessBoardQuality(panel)
	if panel.NowStage >= 3 && (qNow.DeployedHi45 < 5 || qNow.Deployed2StarHi < 3) {
		minDef := (5-qNow.DeployedHi45)*220 + (3-qNow.Deployed2StarHi)*260
		if minDef < 300 {
			minDef = 300
		}
		if deficit < minDef {
			deficit = minDef
		}
	}
	// 真实战绩闭环覆盖：阶段 1/2 非首领波若刚刚 2+ 连胜且上波未败，说明当前战力足以稳吃本波！
	// 防止高难 (D15+) 下静态估算值虚高导致在 2-2..2-9 连胜期间恐慌锁死在 6/7 级把经济 D 光！
	if panel.NowStage <= 2 && rt != RoundTypeBoss && !justLost && panel.WinStreak >= 2 {
		deficit = 0
	} else if panel.NowStage == 3 && panel.NowRound >= 2 && panel.NowRound <= 7 && rt != RoundTypeBoss &&
		!justLost && panel.WinStreak >= 3 && qNow.DeployedHi45 >= 6 && qNow.Deployed2StarHi >= 5 {
		// 阶段 3 实盘 3+ 连胜且已成型 5+ 个 2★ 高费：闭环认定当前非首领波可稳过，激活 Branch D 与回合末凑整息！
		deficit = 0
	}
	canBeat := deficit == 0

	// 是否必须当回合花钱转胜（防止阶段1/2前期为了省6点血而毁掉50利息！）
	mustWin := false
	switch {
	case panel.NowStage >= 3:
		mustWin = true // 阶段3输一场扣15~27血，必保！
	case rt == RoundTypeBoss && panel.NowStage >= 2:
		mustWin = true // 2-10 首领
	case panel.HP <= 68:
		mustWin = true // 血量警戒
	case panel.WinStreak >= 4 && deficit <= 650:
		mustWin = true // 保 4+ 高连胜 (+3~4金/回合)，小额补强极值！
	}

	return CombatReadiness{
		RoundType:    rt,
		CurrentPower: curPower,
		TargetPower:  targetPower,
		CanBeat:      canBeat,
		PowerDeficit: deficit,
		MustWinNow:   mustWin,
	}
}

// HorizonPlan 回答第四问：「几个回合后的关键节点（3-1 断崖 / 3-10 首领）要靠什么阵容和预算打得过？」
type HorizonPlan struct {
	Type               HorizonPlanType
	TargetLevel        int8
	RoundsToS3         int
	ProjectedSpareAtS3 int32 // 按当前收入倒推到 3-1 上 9 级后的预期剩余搜牌资金
}


// HasLv10EconGreenLight 判断当前对局是否具备「冲 10 级追三星五费」的绿灯经济/经验引擎：
//   - 环境加速：三境赐金(3) / 积机易价(11) / 七转问道(17)
//   - 策略加速：高利息上限(>=80) / 探囊摄子(BuyExpCost<=3) / 散财问道(RollGivesExp) / 九转赐金(64) / 九转加冠(89)
//   - 阵容引擎：场上已激活 4+ 禁地守卫(Bond 7) 持续滚宝箱
func HasLv10EconGreenLight(panel *protocol.XianYiMainPanel, econ EconProfile) bool {
	if panel == nil {
		return false
	}
	if panel.EnvID == 3 || panel.EnvID == 11 || panel.EnvID == 17 {
		return true
	}
	if econ.InterestCapGold >= 80 || econ.BuyExpCost <= 3 || econ.RollGivesExp {
		return true
	}
	for _, sid := range panel.StrategyIDs {
		if sid == 64 || sid == 89 {
			return true
		}
	}
	// 统计场上禁地守卫(Bond 7)激活数
	b7Types := make(map[int32]bool)
	b7Emblems := 0
	for _, u := range panel.Units {
		if u.Zone != protocol.XianYiZoneFront && u.Zone != protocol.XianYiZoneAssist {
			continue
		}
		if um, ok := protocol.XianYiChampions[u.YiZiID]; ok {
			for _, bid := range um.Bonds {
				if bid == 7 {
					b7Types[um.YiZiType] = true
				}
			}
		}
		for _, eq := range u.Equips {
			if em, ok := protocol.XianYiEquips[eq.ItemID]; ok && em.TypeID == 4 && em.BondID == 7 {
				b7Emblems++
			}
		}
	}
	return len(b7Types)+b7Emblems >= 4
}


// Lv10CrossRollReserve 从概率 + 手上缺牌数 k + 备战席可变现金币 + 剩余回合自然收入，
// 精确推导跨上 10 级后必须保留的最低手头 D 牌现金（绝不光杆空升 10 级，也绝不早早打断 50 金利息引擎！）：
//   - 3-1~3-6 蓄水期：守住 50 金满息（只用 >50 金溢出买经验），不降息提前空升；
//   - 3-7 过渡期：默认留 40 金（若已单锁 k<=2 则按 80% 概率公式留 22~38 金）；
//   - 3-8/3-9 决战窗口：按 Lv10FiveCostRollBudget(k) 扣除后续自然收入(3-8=+26g, 3-9=+13g)与备战席变现金，要求净现金落在 [22, 44]g；
//   - 3-10 终局：无后续回合，仅在距 10 级 <=12 金（便宜+1人口）或手头净现金直达 80% 赌牌线时升 10。
func Lv10CrossRollReserve(panel *protocol.XianYiMainPanel, econ EconProfile, diffID int32) int32 {
	if panel == nil {
		return 36
	}
	effCap := econ.InterestCapGold
	chase := AnalyzeLv10FiveCostChase(panel)
	best5 := BestFiveCostCopies(panel)
	if chase.LeadCopies > best5 {
		best5 = chase.LeadCopies
	}
	k := 9 - best5
	if k < 1 {
		k = 1
	}
	if k > 6 {
		k = 6
	}
	need80 := Lv10FiveCostRollBudget(k)
	benchGold := EstimateBenchLiquidationGold(panel, chase.LeadType)

	if panel.NowStage == 3 && panel.NowRound <= 6 {
		if effCap == 0 {
			return 32 // 斩息问道无利息，至少留 32 金上 10 即 D
		}
		target := int32(50)
		if effCap < target {
			target = effCap
		}
		return target
	}
	if panel.NowStage == 3 && panel.NowRound == 7 {
		if effCap == 0 {
			return 28
		}
		target := int32(36)
		if chase.SingleLock && need80 < target {
			target = need80
		}
		if effCap < target {
			target = effCap
		}
		return target
	}
	if panel.NowStage >= 3 && panel.NowRound == 8 {
		// 3-8 后续 3-9/3-10 仍可自然入账约 26 金 + 备战席变现；结合多目标并行概率，净现金上限收敛为 34 金（34+26+20=80g 总弹药！）
		// 若已沉没 80+ 金经验（距 10 级 <=20 金），最低底线放宽至 20 金，杜绝在 exp=328 功亏一篑浪费已买经验！
		_, gTo10 := ExpGoldNeededForDiff(9, panel.GameExp, econ.BuyExpCost, diffID)
		minCash := need80 - 26 - benchGold
		floorCash := int32(24)
		if k == 1 {
			floorCash = 22
		}
		if gTo10 > 0 && gTo10 <= 20 {
			floorCash = 20
		}
		if minCash < floorCash {
			minCash = floorCash
		}
		maxCap := int32(34)
		if gTo10 > 0 && gTo10 <= 20 {
			maxCap = 24
		}
		if minCash > maxCap {
			minCash = maxCap
		}
		return minCash
	}
	if panel.NowStage >= 3 && panel.NowRound == 9 {
		// 3-9 后续仅剩 3-10 (+13 金) + 备战席变现，净现金封顶 36 金
		_, gTo10 := ExpGoldNeededForDiff(9, panel.GameExp, econ.BuyExpCost, diffID)
		minCash := need80 - 13 - benchGold
		if minCash < 22 {
			minCash = 22
		}
		maxCap := int32(36)
		if gTo10 > 0 && gTo10 <= 16 {
			maxCap = 22
		}
		if minCash > maxCap {
			minCash = maxCap
		}
		return minCash
	}
	// 3-10 终局：无下一回合
	needNow := need80 - benchGold
	if needNow < 16 {
		needNow = 16
	}
	if needNow > 38 {
		needNow = 38
	}
	return needNow
}

// PlanHorizon 从当前回合向 3-1 断崖与 3-10 首领精确倒推预算，自动决定 Fast-9 还是 8 级稳血。
func PlanHorizon(panel *protocol.XianYiMainPanel, econ EconProfile, q BoardQuality) HorizonPlan {
	return PlanHorizonForDiff(panel, econ, q, 0)
}

func PlanHorizonForDiff(panel *protocol.XianYiMainPanel, econ EconProfile, q BoardQuality, diffID int32) HorizonPlan {
	if panel == nil {
		return HorizonPlan{Type: PlanEconEarly, TargetLevel: 6}
	}
	if panel.NowStage >= 3 && panel.NowRound >= 8 {
		tLv := maxInt8(panel.GameLevel, 9)
		if panel.GameLevel == 9 {
			_, gTo10 := ExpGoldNeededForDiff(9, panel.GameExp, econ.BuyExpCost, diffID)
			maxLv10Gold := int32(32)
			if q.Deployed2StarHi >= 5 || diffID >= 38 {
				maxLv10Gold = 56 // 高难蓄满 80~95 金在 3-8 跨 10 后依然保有 36~44+ 金现金+备战席全仓赌三星五费！
			}
			rollBuf := Lv10CrossRollReserve(panel, econ, diffID)
			if panel.NowRound >= 10 && gTo10 <= 12 {
				rollBuf = 0
			}
			if gTo10 > 0 && panel.Coin >= gTo10+rollBuf && gTo10 <= maxLv10Gold {
				tLv = 10
			}
		}
		return HorizonPlan{Type: PlanFinalBossAllIn, TargetLevel: tLv}
	}
	if panel.NowStage >= 3 {
		tLv := int8(9)
		greenLight := HasLv10EconGreenLight(panel, econ)
		if panel.GameLevel >= 9 && panel.NowRound <= 7 && q.DeployedHi45 >= 5 &&
			((q.Deployed2StarHi >= 6 && panel.HP >= 46) ||
				(q.Deployed2StarHi >= 5 && panel.HP >= 50) ||
				(q.Deployed2StarHi >= 4 && panel.HP >= 62) ||
				(greenLight && q.Deployed2StarHi >= 4 && panel.HP >= 46) ||
				(diffID >= 38 && q.Deployed2StarHi >= 4 && panel.HP >= 52)) {
			tLv = 10
		}
		return HorizonPlan{Type: PlanStage3Cap, TargetLevel: tLv}
	}
	if panel.NowStage <= 1 {
		tLv := int8(6)
		if panel.NowRound >= 8 {
			tLv = 7 // 1-8~1-10 满息溢出资金 (60~90金) 提前消化到 7 级，避免揣着 90 金 6 级挨 1-10/2-1 毒打！
		}
		return HorizonPlan{Type: PlanEconEarly, TargetLevel: tLv, RoundsToS3: int(11-panel.NowRound) + 10}
	}

	// 阶段 2（2-1 ~ 2-10）：精确向 3-1 倒推上 9 级预算！
	roundsToS3 := int(11 - panel.NowRound) // 2-1 -> 10回合，2-6 -> 5回合，2-10 -> 1回合
	if roundsToS3 < 1 {
		roundsToS3 = 1
	}
	natExp := int32(roundsToS3) * econ.PassiveExpPerRound
	cum9 := xianYiCumLevelExp[9]
	if diffID >= 29 {
		cum9 = xianYiCumLevelExpD29[9]
	}
	expGap9 := cum9 - panel.GameExp - natExp
	if expGap9 < 0 {
		expGap9 = 0
	}
	goldFor9 := ((expGap9 + 3) / 4) * econ.BuyExpCost
	// 实盘日志校准：阶段2含基础5金+击杀/宝箱/退役变现约+4金/回合 + 利息 + 连胜
	expectedIncomePerRound := int32(9) + econ.CurrentInterest + StreakBonusGold(panel.WinStreak)
	if econ.InterestCapGold > 0 && econ.CurrentInterest < 4 && panel.Coin >= 30 {
		expectedIncomePerRound++ // 后续回合利息还会上涨
	}
	// 计入确定性的 9 级/3-1 资金红利：三境赐金(Env 3, 3-1送+12金)、九转赐金(Strat 64, 升9送+40金)、九转加冠(Strat 89, 升9白嫖+1人口冠冕)
	lv9Windfall := int32(0)
	hasLv9PowerSpike := false
	if panel.EnvID == 3 {
		lv9Windfall += 12
	}
	for _, sid := range panel.StrategyIDs {
		switch sid {
		case 64: // 九转赐金：升到 9 级立返 40 金
			if panel.GameLevel < 9 {
				lv9Windfall += 40
				hasLv9PowerSpike = true
			}
		case 89: // 九转加冠：升到 9 级立送冠冕(+1人口)，相当于白嫖双人口质变！
			if panel.GameLevel < 9 {
				lv9Windfall += 28
				hasLv9PowerSpike = true
			}
		}
	}
	projSpare := panel.Coin + int32(roundsToS3)*expectedIncomePerRound + lv9Windfall - goldFor9

	// 只要血量健康且倒推到 3-1 上 9 级后有足够搜牌余量（D21+两败即掉至66血，放宽至HP>=60；含九转红利放宽至HP>=52），果断走 Fast-9！
	spareReq := int32(24)
	if panel.HP >= 80 {
		spareReq = 12
	} else if panel.HP >= 60 {
		spareReq = 18
	}
	minFast9HP := int32(60)
	if diffID >= 30 {
		// D30+ 阶段2输两波常见落至 52~58 血，强锁 8 级反而因 5 费概率过低死在 3-2~3-3，适当放宽走 Fast-9 抢 9 级！
		minFast9HP = 52
	}
	if hasLv9PowerSpike {
		minFast9HP -= 8
	}
	if panel.HP >= minFast9HP && (projSpare >= spareReq || econ.InterestCapGold == 0 || (hasLv9PowerSpike && projSpare >= 0)) {
		tLv := int8(9)
		if panel.NowRound < 6 && panel.GameLevel < 7 {
			tLv = 7
		} else if panel.NowRound < 7 && panel.GameLevel < 8 {
			tLv = 8
		}
		return HorizonPlan{
			Type:               PlanFast9,
			TargetLevel:        tLv,
			RoundsToS3:         roundsToS3,
			ProjectedSpareAtS3: projSpare,
		}
	}

	// 预算偏紧或血量已承压：先在 8 级稳血；但一旦已达 8 级且手里溢出 54+ 金或已有九转红利/基本成型，
	// 开放 TargetLevel=9 让超 50 金冗余资金平滑买经验，杜绝揣着 64~91 金卡在 8 级发呆！
	stabTarget := int8(8)
	if panel.GameLevel >= 8 && (panel.Coin >= 54 || hasLv9PowerSpike || panel.WinStreak >= 2 ||
		(q.DeployedHi45 >= 4 && q.Deployed2Star >= 4) ||
		(panel.NowRound >= 8 && (panel.Coin >= 42 || (q.DeployedHi45 >= 4 && q.Deployed2Star >= 3)))) {
		stabTarget = 9
	}
	return HorizonPlan{
		Type:               PlanStabilizeLv8,
		TargetLevel:        stabTarget,
		RoundsToS3:         roundsToS3,
		ProjectedSpareAtS3: projSpare,
	}
}

// EvaluateLevelUpEV 评估「跨门槛升 1 级」的边际战力/金币收益（即时多上 1 人战力增量 + 商店高费概率跃迁价值）。
func EvaluateLevelUpEV(panel *protocol.XianYiMainPanel, comp *CompTemplate, econ EconProfile, curPower int) (goldCost int32, immediateDelta int, totalEVPerGold float64) {
	return EvaluateLevelUpEVForDiff(panel, comp, econ, curPower, 0)
}

func EvaluateLevelUpEVForDiff(panel *protocol.XianYiMainPanel, comp *CompTemplate, econ EconProfile, curPower int, diffID int32) (goldCost int32, immediateDelta int, totalEVPerGold float64) {
	if panel == nil || panel.GameLevel >= 10 {
		return 0, 0, 0
	}
	_, goldCost = ExpGoldNeededForDiff(panel.GameLevel, panel.GameExp, econ.BuyExpCost, diffID)
	if goldCost <= 0 {
		return 0, 0, 0
	}
	// 精确模拟人口 +1 后能多上哪张备战席棋子 + 触发什么羁绊！
	nextFront, nextAssist := SelectBestLineupAt(panel.Units, panel.PopMax+1, comp, panel.NowStage, panel.NowRound)
	nextLineup := make([]protocol.XianYiUnit, 0, len(nextFront)+len(nextAssist))
	nextLineup = append(nextLineup, nextFront...)
	nextLineup = append(nextLineup, nextAssist...)
	for _, u := range panel.Units {
		if m, ok := protocol.XianYiChampions[u.YiZiID]; ok && m.YiZiType == protocol.XianYiTypeLingLong {
			nextLineup = append(nextLineup, u)
		}
	}
	nextPower := EvaluateBoardAt(nextLineup, comp, panel.NowStage, panel.NowRound)
	immediateDelta = nextPower - curPower
	if immediateDelta < 0 {
		immediateDelta = 0
	}

	// 商店概率跃迁价值（7->8 4费翻2.2倍，8->9 5费翻3.3倍，9->10 5费翻2.5倍）
	curOdds := xianYiShopHighOdds[panel.GameLevel]
	nxtOdds := xianYiShopHighOdds[panel.GameLevel+1]
	oddsJumpVal := float64((nxtOdds[0]-curOdds[0])*12 + (nxtOdds[1]-curOdds[1])*38)
	if panel.NowStage == 3 && panel.NowRound >= 9 {
		oddsJumpVal *= 0.2 // 最后2回合来不及靠概率慢慢回本，只看即时+1人口战力
	}

	totalEVPerGold = (float64(immediateDelta) + oddsJumpVal) / float64(goldCost)
	return goldCost, immediateDelta, totalEVPerGold
}

// CountRollOuts 统计当前手里的有效听牌数（4/5 费对子、场上核心对子）并结合 ArrShop 算出每 2 金 D 牌的期望战力/金。
func CountRollOuts(panel *protocol.XianYiMainPanel, comp *CompTemplate, econ EconProfile) (outs int, evPerGold float64) {
	if panel == nil {
		return 0, 0
	}
	type stat struct {
		c1, c2  int
		onBoard bool
		cost    int32
		inComp  bool
	}
	byType := make(map[int32]*stat)
	for _, u := range panel.Units {
		meta, ok := protocol.XianYiChampions[u.YiZiID]
		if !ok || meta.YiZiType == protocol.XianYiTypeLingLong {
			continue
		}
		st := byType[meta.YiZiType]
		if st == nil {
			inC := false
			if comp != nil {
				for _, bid := range meta.Bonds {
					if comp.PrimaryBonds[bid] > 0 {
						inC = true
						break
					}
				}
			}
			st = &stat{cost: meta.Cost, inComp: inC}
			byType[meta.YiZiType] = st
		}
		if u.Zone == protocol.XianYiZoneFront || u.Zone == protocol.XianYiZoneAssist {
			st.onBoard = true
		}
		if u.Star == 1 {
			st.c1++
		} else if u.Star == 2 {
			st.c2++
		}
	}

	odds := xianYiShopHighOdds[panel.GameLevel]
	hi4Prob := float64(odds[0]) / 100.0
	hi5Prob := float64(odds[1]) / 100.0

	expectedGain := 0.0
	for _, st := range byType {
		// 差 1 张合 2★ 或 3★ 的高价值听牌！
		near2 := st.c1 >= 2
		near3 := st.c2 >= 2 && st.c1 >= 1
		if !near2 && !near3 {
			continue
		}
		if !st.onBoard && st.cost <= 3 {
			continue
		}
		outs++
		// 5 格商店单次刷新命中该听牌的近似期望战力增量
		switch st.cost {
		case 5:
			expectedGain += hi5Prob * 5.0 * (1.0 / 6.0) * 420.0
		case 4:
			expectedGain += hi4Prob * 5.0 * (1.0 / 10.0) * 320.0
		case 3:
			if panel.NowStage <= 2 {
				expectedGain += 0.30 * 5.0 * (1.0 / 12.0) * 180.0
			}
		}
	}

	// 除了现有对子听牌外，Lv.8/9 本身每抽还能搜到全新 4/5 费主力替换场上的低费打工仔
	q := AssessBoardQuality(panel)
	if q.DeployedHi45 < 5 {
		missing := float64(5 - q.DeployedHi45)
		expectedGain += (hi4Prob*110.0 + hi5Prob*220.0) * (1.0 + missing*0.25)
	} else if q.Deployed2StarHi < 4 {
		expectedGain += hi4Prob*70.0 + hi5Prob*160.0
	}

	// 散财问道(14)：付费刷新白赚 +2 XP，等价额外价值
	if econ.RollGivesExp {
		expectedGain += 28.0
	}

	// 每次付费刷新花 2 金
	return outs, expectedGain / 2.0
}

// SimulateShopBuyDelta 精确模拟买下商店某张牌（含自动合 2★/3★）后对场上最优阵容带来的即时战力增量。
func SimulateShopBuyDelta(panel *protocol.XianYiMainPanel, comp *CompTemplate, yiZiID int32, curPower int) int {
	meta, ok := protocol.XianYiChampions[yiZiID]
	if !ok || panel == nil {
		return 0
	}
	sim := make([]protocol.XianYiUnit, len(panel.Units))
	copy(sim, panel.Units)

	// 模拟加入新弈子并触发 3 合 1 升星
	sim = append(sim, protocol.XianYiUnit{
		PlayerYiZiID: -999,
		YiZiID:       yiZiID,
		Star:         1,
		Zone:         protocol.XianYiZoneBench,
	})
	for star := int8(1); star <= 2; star++ {
		idxs := make([]int, 0, 3)
		for i, u := range sim {
			if um, ook := protocol.XianYiChampions[u.YiZiID]; ook && um.YiZiType == meta.YiZiType && u.Star == star {
				idxs = append(idxs, i)
			}
		}
		if len(idxs) >= 3 {
			// 升级第一张并移除后两张
			keep := idxs[0]
			sim[keep].Star = star + 1
			// 找到对应星级 ID（连续编码：1★+1=2★, +2=3★）
			if _, okNext := protocol.XianYiChampions[sim[keep].YiZiID+1]; okNext {
				sim[keep].YiZiID++
			}
			// 倒序删除后两张
			for k := 2; k >= 1; k-- {
				rm := idxs[k]
				sim = append(sim[:rm], sim[rm+1:]...)
			}
		}
	}

	nf, na := SelectBestLineupAt(sim, panel.PopMax, comp, panel.NowStage, panel.NowRound)
	nextLineup := make([]protocol.XianYiUnit, 0, len(nf)+len(na))
	nextLineup = append(nextLineup, nf...)
	nextLineup = append(nextLineup, na...)
	for _, u := range sim {
		if m, ok := protocol.XianYiChampions[u.YiZiID]; ok && m.YiZiType == protocol.XianYiTypeLingLong {
			nextLineup = append(nextLineup, u)
		}
	}
	delta := EvaluateBoardAt(nextLineup, comp, panel.NowStage, panel.NowRound) - curPower
	if delta < 0 {
		return 0
	}
	return delta
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func maxInt8(a, b int8) int8 {
	if a > b {
		return a
	}
	return b
}
