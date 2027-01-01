package xianyi

import (
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestComputeEconProfile_DynamicStrategies(t *testing.T) {
	// 默认 50 金上限
	def := ComputeEconProfile(&protocol.XianYiMainPanel{Coin: 63, GameLevel: 6})
	if def.InterestCapGold != 50 || def.CurrentInterest != 5 || def.WastedGold != 13 || def.BuyExpCost != 4 {
		t.Fatalf("default econ = %+v", def)
	}

	// 斩息问道(8) + 探囊摄子(2)：0利息、每回合+6经验、买经验3金
	noInt := ComputeEconProfile(&protocol.XianYiMainPanel{Coin: 40, GameLevel: 7, StrategyIDs: []int32{8, 2}})
	if noInt.InterestCapGold != 0 || noInt.WastedGold != 40 || noInt.BuyExpCost != 3 || noInt.PassiveExpPerRound != 6 {
		t.Fatalf("strat 8+2 econ = %+v", noInt)
	}

	// 聚金守一(1) + 七转问道(Env 17 @ Lv.7)：90金上限 + 0花费满息 + 每回合10经验
	s1 := ComputeEconProfile(&protocol.XianYiMainPanel{Coin: 45, GameLevel: 7, EnvID: 17, StrategyIDs: []int32{1}})
	if s1.InterestCapGold != 90 || !s1.ZeroSpendFreeMaxInterest || s1.PassiveExpPerRound != 10 {
		t.Fatalf("strat 1 + env 17 econ = %+v", s1)
	}

	// 聚金盈满(7)：100金上限
	s7 := ComputeEconProfile(&protocol.XianYiMainPanel{Coin: 95, GameLevel: 8, StrategyIDs: []int32{7}})
	if s7.InterestCapGold != 100 || s7.CurrentInterest != 9 || s7.Mod10Slack != 5 {
		t.Fatalf("strat 7 econ = %+v", s7)
	}
}

func TestAssessCombatReadiness_RouteAndRemainMonFeedback(t *testing.T) {
	if RoundTypeFor(1, 1) != RoundTypeAward || RoundTypeFor(2, 6) != RoundTypeAward || RoundTypeFor(3, 10) != RoundTypeBoss {
		t.Fatalf("RoundTypeFor mismatch")
	}

	comp := buildCoreComps()[0]
	// 阶段 1 低连胜不强行破经济；高连胜 (5连胜) 在可补强时触发 MustWinNow
	pLowStreak := &protocol.XianYiMainPanel{NowStage: 1, NowRound: 4, HP: 100, PopMax: 3, WinStreak: 1}
	rLow := AssessCombatReadiness(pLowStreak, comp, 1, false)
	if rLow.MustWinNow {
		t.Fatalf("阶段1低连胜满血不应强制破经济: %+v", rLow)
	}

	// 阶段 3 刚输且残余 6 个怪 -> 目标战力应显著抬高并触发 MustWinNow
	pS3 := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 2, HP: 75, PopMax: 8, LastHPDelta: -19, LastRemainMon: 6,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★圣青龙
			{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★羲和
			{PlayerYiZiID: 3, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★黑无常
		},
	}
	rS3 := AssessCombatReadiness(pS3, comp, 3, true)
	if rS3.CanBeat || !rS3.MustWinNow || rS3.PowerDeficit <= 0 {
		t.Fatalf("阶段3大败(残6怪)应判定打不过且必须立刻补强: %+v", rS3)
	}
}

func TestPlanHorizon_Fast9VsStabilizeLv8(t *testing.T) {
	q := BoardQuality{DeployedHi45: 1, Deployed2Star: 3}

	// 2-6 满血 100、70金币、Lv.7(108exp)、5连胜 -> 预算充裕，走 PlanFast9
	pRich := &protocol.XianYiMainPanel{NowStage: 2, NowRound: 6, HP: 100, Coin: 70, GameLevel: 7, GameExp: 108, WinStreak: 5}
	hRich := PlanHorizon(pRich, ComputeEconProfile(pRich), q)
	if hRich.Type != PlanFast9 || hRich.ProjectedSpareAtS3 < 24 {
		t.Fatalf("经济充裕应选 PlanFast9, got %+v", hRich)
	}

	// 2-6 血量 58、仅 12 金币、Lv.6(60exp)、0连胜 -> 预算严重不足，切 PlanStabilizeLv8 绝不硬赌上9！
	pPoor := &protocol.XianYiMainPanel{NowStage: 2, NowRound: 6, HP: 58, Coin: 12, GameLevel: 6, GameExp: 60, WinStreak: 0}
	hPoor := PlanHorizon(pPoor, ComputeEconProfile(pPoor), q)
	if hPoor.Type != PlanStabilizeLv8 || hPoor.TargetLevel != 8 {
		t.Fatalf("预算不足/低血应选 PlanStabilizeLv8, got %+v", hPoor)
	}

	// 3-9 决战（经验远不够上10）-> PlanFinalBossAllIn, TargetLevel=9
	pBoss := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 9, HP: 60, Coin: 30, GameLevel: 9, GameExp: 250}
	hBoss := PlanHorizon(pBoss, ComputeEconProfile(pBoss), q)
	if hBoss.Type != PlanFinalBossAllIn || hBoss.TargetLevel != 9 {
		t.Fatalf("3-9 经验不足上10时应保持 TargetLevel=9, got %+v", hBoss)
	}

	// 3-10 决战（exp=330，仅差6经验=8金即可上10人口！）-> TargetLevel=10
	pBoss10 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 10, HP: 34, Coin: 9, GameLevel: 9, GameExp: 330}
	hBoss10 := PlanHorizon(pBoss10, ComputeEconProfile(pBoss10), q)
	if hBoss10.Type != PlanFinalBossAllIn || hBoss10.TargetLevel != 10 {
		t.Fatalf("3-10 差8金上10人口时应设 TargetLevel=10, got %+v", hBoss10)
	}
}

func TestMarginalEV_ShopMergeAndRollOuts(t *testing.T) {
	comp := buildCoreComps()[0] // 龙守御剑
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 2, HP: 80, PopMax: 8, GameLevel: 9, Coin: 30,
		Units: []protocol.XianYiUnit{
			// 已有两张 1★ 羲和(11278) -> 商店再买 1 张即合 2★ 羲和！
			{PlayerYiZiID: 1, YiZiID: 11278, Star: 1, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 2, YiZiID: 11278, Star: 1, Zone: protocol.XianYiZoneBench},
			// 两张 1★ 圣青龙(11254)
			{PlayerYiZiID: 3, YiZiID: 11254, Star: 1, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 4, YiZiID: 11254, Star: 1, Zone: protocol.XianYiZoneBench},
			// 两张 1★ 帝俊(11281)
			{PlayerYiZiID: 5, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 6, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench},
		},
	}
	r := AssessCombatReadiness(panel, comp, 1, false)
	deltaMerge := SimulateShopBuyDelta(panel, comp, 11278, r.CurrentPower)
	if deltaMerge < 250 {
		t.Fatalf("差1张合2★5费羲和的确定性 ΔPower 应>=250, got %d", deltaMerge)
	}

	econ := ComputeEconProfile(panel)
	outs9, ev9 := CountRollOuts(panel, comp, econ)
	panel.GameLevel = 7
	_, ev7 := CountRollOuts(panel, comp, econ)
	if outs9 < 3 || ev9 <= ev7*2 {
		t.Fatalf("Lv.9 3对高费听牌的 RollEV 应远高于 Lv.7: outs=%d ev9=%.1f ev7=%.1f", outs9, ev9, ev7)
	}
}

func TestSelectiveMaxBondSpikeWeighting(t *testing.T) {
	// T0: 6御剑稳定正收益，且封顶在安全区间（绝不压倒 1★5费=600）
	if got := maxBondSpikeBonus(9, 0, 3, 5); got < 300 || got > 400 {
		t.Fatalf("6御剑应在 [300,400] 安全区间, got %d", got)
	}
	// T1: 6龙守有弈徽远高于无弈徽
	if withEm, noEm := maxBondSpikeBonus(6, 1, 3, 5), maxBondSpikeBonus(6, 0, 3, 5); withEm < 320 || withEm <= noEm*2 {
		t.Fatalf("6龙守有徽(%d)应大幅高于无徽(%d)", withEm, noEm)
	}
	// 6禁地守卫为纯经济羁绊：无徽给0防踢主力，仅早有徽给温和加分
	if noEm, withEmEarly, withEmLate := maxBondSpikeBonus(7, 0, 2, 8), maxBondSpikeBonus(7, 1, 2, 8), maxBondSpikeBonus(7, 1, 3, 6); noEm != 0 || withEmEarly < 150 || withEmLate != 0 {
		t.Fatalf("6禁地守卫应为 无徽=0(%d) / 早有徽>=150(%d) / 晚有徽=0(%d)", noEm, withEmEarly, withEmLate)
	}
	// T1: 8召唤双徽高优 vs 无徽防暴毙
	if twoEm, noEm := maxBondSpikeBonus(2, 2, 3, 4), maxBondSpikeBonus(2, 0, 3, 4); twoEm < 350 || noEm > 50 {
		t.Fatalf("8召唤双徽(%d)应远高于无徽(%d)", twoEm, noEm)
	}
	// T2: 6护卫明确负分防3-10超时；7天将0额外溢价
	if g6 := maxBondSpikeBonus(11, 0, 3, 8); g6 >= 0 {
		t.Fatalf("6护卫应负分避免3-10缺输出超时, got %d", g6)
	}
	if tj7 := maxBondSpikeBonus(5, 0, 3, 8); tj7 != 0 {
		t.Fatalf("7天将不应给额外满级溢价, got %d", tj7)
	}
}

func TestPlanHorizon_Lv9WindfallPreventsLv8Trap(t *testing.T) {
	// 复现 s1 D10 实盘：2-10 处于 Lv.8 exp=170 coin=43，手握「九转赐金(64)」(+40金)，必须走 Fast-9 而非卡死在 8 级！
	p := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 10, HP: 96, Coin: 43, GameLevel: 8, GameExp: 170,
		StrategyIDs: []int32{64},
	}
	econ := ComputeEconProfile(p)
	plan := PlanHorizon(p, econ, AssessBoardQuality(p))
	if plan.Type != PlanFast9 || plan.TargetLevel != 9 {
		t.Fatalf("expected PlanFast9(Target=9) with Strat 64 windfall, got %+v", plan)
	}
}

func TestAssessCombatReadiness_Stage2WinStreakOverridesHighDiffStaticTarget(t *testing.T) {
	// 复现 s0 D18 实盘：2-5 hp=58 但已连胜 3 场且上波未败，不得被静态高难估算误判为打不过而在7级狂D！
	p := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 5, HP: 58, WinStreak: 3, GameLevel: 7, PopMax: 7,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneFront},
		},
	}
	r := AssessCombatReadiness(p, buildCoreComps()[0], 18, false)
	if !r.CanBeat {
		t.Fatalf("expected CanBeat=true on Stage 2 non-boss win streak (streak=3, !justLost), got %+v", r)
	}
	// 但若上波刚败 (justLost=true)，即便曾有连胜也必须判定为 CanBeat=false
	rLost := AssessCombatReadiness(p, buildCoreComps()[0], 18, true)
	if rLost.CanBeat {
		t.Fatalf("expected CanBeat=false when justLost=true, got %+v", rLost)
	}
}

func TestPlanHorizon_D25TwoLossesHP66DoesNotFreezeAtLv8(t *testing.T) {
	// 复现 s0 D25 实盘：两连败后 hp=66 (低于旧68门槛)，在 2-10 揣着 64 金 + 九转加冠(89) 必须冲 9 级，绝不可卡死 TargetLevel=8！
	p := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 10, HP: 66, Coin: 64, GameLevel: 8, GameExp: 174,
		StrategyIDs: []int32{89},
	}
	plan := PlanHorizon(p, ComputeEconProfile(p), AssessBoardQuality(p))
	if plan.TargetLevel != 9 {
		t.Fatalf("expected TargetLevel=9 at 2-10 with hp=66 coin=64 Strat 89, got %+v", plan)
	}
	// 即便没有九转策略、血量跌至 55，已 8 级且溢出 60 金时也必须开放 TargetLevel=9 消化冗余资金
	p2 := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 8, HP: 55, Coin: 60, GameLevel: 8, GameExp: 170,
	}
	plan2 := PlanHorizon(p2, ComputeEconProfile(p2), AssessBoardQuality(p2))
	if plan2.TargetLevel != 9 {
		t.Fatalf("expected StabilizeLv8 with lv=8 coin=60 to allow TargetLevel=9 surplus XP, got %+v", plan2)
	}
}
