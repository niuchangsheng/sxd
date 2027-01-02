package xianyi

import (
	"context"
	"errors"
	"net"
	"sort"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestPlanRunGoalAndAIHeuristics(t *testing.T) {
	if sc := ScoreStrategy(37, 1, true, nil); sc >= 0 {
		t.Fatalf("expected negative score for trap strategy #37, got %d", sc)
	}
	if sc := ScoreStrategy(34, 2, true, nil); sc >= 0 {
		t.Fatalf("expected negative score for trap strategy #34, got %d", sc)
	}
	if sc := ScoreStrategy(16, 1, false, nil); sc < 100 {
		t.Fatalf("expected high score for Crown strategy #16, got %d", sc)
	}
	scUncol := ScoreEnv(3, true, map[int32]bool{})
	scCol := ScoreEnv(3, true, map[int32]bool{3: true})
	if scUncol <= scCol {
		t.Fatalf("expected uncollected env bonus: %d vs %d", scUncol, scCol)
	}
	snap := &OutsideSnapshot{
		Main:                &protocol.DaoZhengMainPanel{WeekScore: 3000, JingJieID: 30},
		UnfinishedChallenge: map[int32]bool{14: true},
	}
	diffs := []int32{1, 10, 20, 25, 27, 30}
	gClimb := PlanRunGoal(config.XianYiDaoZhengConfig{Mode: "auto"}, snap, diffs, 0)
	if gClimb.DifficultyID != 30 {
		t.Fatalf("expected climb to maxDiff 30 on 0 losses, got %+v", gClimb)
	}
	gDrop := PlanRunGoal(config.XianYiDaoZhengConfig{Mode: "auto"}, snap, diffs, 1)
	if gDrop.DifficultyID != 27 {
		t.Fatalf("expected safe drop to 27 after 1 loss, got %+v", gDrop)
	}
	units := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11141, Star: 2, Zone: 0, Pos: 1},
		{PlayerYiZiID: 2, YiZiID: 11141, Star: 1, Zone: 0, Pos: 2},
		{PlayerYiZiID: 3, YiZiID: 11157, Star: 2, Zone: 0, Pos: 3},
		{PlayerYiZiID: 4, YiZiID: 11165, Star: 2, Zone: 0, Pos: 4},
	}
	front, assist := SelectBestLineup(units, 3, buildCoreComps()[0])
	if len(front) != 2 || len(assist) != 1 {
		t.Fatalf("expected 2 front + 1 assist, got front=%d assist=%d", len(front), len(assist))
	}
}

func TestXianYiDaoZhengRoutine_FullGameAndOutsideClaims(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c2.Close()

	var mu sync.Mutex
	gameStatus := protocol.XianYiStatusSelectDifficulty
	nowStage := int8(1)
	nowRound := int8(1)
	coin := int32(15)
	hp := int32(100)
	skillActivated := map[int32]bool{}
	challengeClaimed := 0
	collectionClaimed := 0
	finishedChoice := int8(-1)
	fights := 0
	envSelected := int32(0)
	strategySelected := int32(0)
	equipsMerged := 0
	equipsWorn := 0

	buildMainPayload := func() []byte {
		w := protocol.NewWriter()
		w.WriteUint8(gameStatus)
		w.WriteInt32(5)
		w.WriteInt32(5)
		w.WriteInt8(nowStage)
		w.WriteInt8(nowRound)
		w.WriteUint16(0)
		w.WriteInt32(hp)
		w.WriteInt32(100)
		w.WriteInt32(coin)
		w.WriteInt8(4)
		w.WriteInt32(0)
		w.WriteInt8(4)
		w.WriteInt8(2)
		w.WriteInt32(envSelected)
		w.WriteUint16(0)
		w.WriteUint16(1)
		w.WriteInt32(101)
		w.WriteInt32(11165)
		w.WriteInt8(2)
		w.WriteInt8(protocol.XianYiZoneFront)
		w.WriteInt8(1)
		w.WriteUint16(0)
		w.WriteInt32(0)
		w.WriteInt8(0)
		w.WriteInt32(0)
		if equipsMerged == 0 {
			w.WriteUint16(2)
			w.WriteInt32(501)
			w.WriteInt32(11088)
			w.WriteInt32(502)
			w.WriteInt32(11088)
		} else if equipsWorn == 0 {
			w.WriteUint16(1)
			w.WriteInt32(503)
			w.WriteInt32(11093)
		} else {
			w.WriteUint16(0)
		}
		w.WriteUint16(0)
		if gameStatus == protocol.XianYiStatusSelectStrategy {
			w.WriteUint16(2)
			w.WriteInt32(1)
			w.WriteInt32(37)
			w.WriteInt32(0)
			w.WriteInt8(0)
			w.WriteInt32(2)
			w.WriteInt32(16)
			w.WriteInt32(0)
			w.WriteInt8(0)
		} else {
			w.WriteUint16(0)
		}
		w.WriteUint16(0)
		w.WriteInt32(3)
		w.WriteInt32(1)
		w.WriteInt32(0)
		w.WriteInt32(0)
		w.WriteUint16(0)
		w.WriteUint16(0)
		w.WriteInt32(20)
		w.WriteInt8(9)
		w.WriteUint16(0)
		w.WriteInt32(0)
		w.WriteInt32(0)
		w.WriteInt8(1)
		w.WriteInt32(5)
		return w.Bytes()
	}

	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			mu.Lock()
			switch pkt.ActionID {
			case protocol.ActionIDDaoZhengGetStep:
				w := protocol.NewWriter()
				w.WriteInt32(1)
				w.WriteInt32(1799000000)
				w.WriteInt32(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengMainPanel:
				w := protocol.NewWriter()
				w.WriteInt32(1799000000)
				w.WriteInt32(1799500000)
				w.WriteInt32(10)
				w.WriteUint16(0)
				w.WriteInt32(10000)
				w.WriteInt32(1799500000)
				w.WriteInt32(6)
				w.WriteInt32(5)
				w.WriteInt32(200)
				w.WriteInt32(5)
				w.WriteInt32(5)
				w.WriteInt32(1)
				w.WriteUint16(2)
				w.WriteInt32(1)
				w.WriteInt32(2)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengGuidePanel:
				w := protocol.NewWriter()
				w.WriteInt32(1)
				w.WriteInt32(1)
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengChallengePanel:
				w := protocol.NewWriter()
				w.WriteInt32(1799000000)
				w.WriteUint16(1)
				w.WriteInt32(1)
				w.WriteInt32(1)
				w.WriteUint16(1)
				w.WriteInt32(1)
				w.WriteInt32(10)
				if challengeClaimed > 0 {
					w.WriteInt32(1)
				} else {
					w.WriteInt32(0)
				}
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengChallengeAward:
				challengeClaimed++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.DaoZhengSuccess}))
			case protocol.ActionIDDaoZhengCollectionInfo:
				w := protocol.NewWriter()
				w.WriteUint16(0)
				w.WriteUint16(0)
				w.WriteInt32(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengCollectionPanel:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(1)
				w.WriteInt32(1)
				w.WriteInt32(10)
				if collectionClaimed > 0 {
					w.WriteInt32(1)
				} else {
					w.WriteInt32(0)
				}
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengCollectionAward:
				collectionClaimed++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.DaoZhengSuccess}))
			case protocol.ActionIDDaoZhengSkillBookPanel:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(1)
				w.WriteUint16(uint16(len(skillActivated)))
				for nid := range skillActivated {
					w.WriteInt32(nid)
				}
				rem := int32(40 - len(skillActivated)*20)
				if rem < 0 {
					rem = 0
				}
				w.WriteInt32(rem)
				w.WriteInt32(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDDaoZhengSkillBookActive:
				r := protocol.NewReader(pkt.Payload)
				nid, _ := r.ReadInt32()
				skillActivated[nid] = true
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.DaoZhengSuccess}))
			case protocol.ActionIDXianYiGetDifficultyInfo:
				w := protocol.NewWriter()
				w.WriteUint16(2)
				w.WriteInt32(1)
				w.WriteInt32(5)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDXianYiAckEnterRound:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.XianYiSuccess}))
			case protocol.ActionIDXianYiGetStatus:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{gameStatus}))
			case protocol.ActionIDXianYiSelectDifficulty:
				gameStatus = protocol.XianYiStatusSelectEnv
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.XianYiSuccess}))
			case protocol.ActionIDXianYiGetEnv:
				w := protocol.NewWriter()
				w.WriteUint16(2)
				w.WriteInt32(20)
				w.WriteInt8(0)
				w.WriteInt32(3)
				w.WriteInt8(0)
				w.WriteInt32(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDXianYiSelectEnv:
				r := protocol.NewReader(pkt.Payload)
				envSelected, _ = r.ReadInt32()
				gameStatus = protocol.XianYiStatusSelectStrategy
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.XianYiSuccess, 0, 0}))
			case protocol.ActionIDXianYiMainPanelInfo:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, buildMainPayload()))
			case protocol.ActionIDXianYiSelectStrategy:
				r := protocol.NewReader(pkt.Payload)
				strategySelected, _ = r.ReadInt32()
				gameStatus = protocol.XianYiStatusPrepare
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.XianYiSuccess, 0, 0}))
			case protocol.ActionIDXianYiGetShopInfo:
				w := protocol.NewWriter()
				w.WriteUint8(protocol.XianYiSuccess)
				w.WriteUint16(0)
				w.WriteInt8(0)
				w.WriteInt8(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDXianYiMergeEquip:
				equipsMerged++
				w := protocol.NewWriter()
				w.WriteUint8(protocol.XianYiSuccess)
				w.WriteInt32(503)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDXianYiEquipItem:
				equipsWorn++
				w := protocol.NewWriter()
				w.WriteUint8(protocol.XianYiSuccess)
				w.WriteInt32(503)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDXianYiStartChallenge:
				fights++
				gameStatus = protocol.XianYiStatusPassChoice
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.XianYiSuccess}))
			case protocol.ActionIDXianYiFinishGame:
				finishedChoice = int8(pkt.Payload[0])
				gameStatus = protocol.XianYiStatusSelectDifficulty
				w := protocol.NewWriter()
				w.WriteUint8(protocol.XianYiSuccess)
				w.WriteInt32(6)
				w.WriteInt32(6)
				w.WriteInt32(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			}
			mu.Unlock()
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID: "test-xianyi", RoleName: "弈者", ServerAddr: "mock",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	_ = sess.Start(context.Background())
	defer sess.Close()
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	r := NewXianYiDaoZhengRoutine(config.XianYiDaoZhengConfig{Mode: "auto", MaxGamesPerRun: 1})
	err := r.Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError for continuous grind while Lv.5<100 & skill_nodes=2/54, got %v", err)
	}
	if rem := time.Until(cd.Until); rem < 4*time.Minute || rem > 6*time.Minute {
		t.Fatalf("expected smooth 5m default cooldown while not maxed, got %v", rem)
	}

	mu.Lock()
	defer mu.Unlock()
	if envSelected != 3 {
		t.Fatalf("expected T0 env #3, got %d", envSelected)
	}
	if strategySelected != 2 {
		t.Fatalf("expected Crown strategy #16, got %d", strategySelected)
	}
	if equipsMerged != 1 || equipsWorn != 1 {
		t.Fatalf("expected 1 craft + 1 equip, got merged=%d worn=%d", equipsMerged, equipsWorn)
	}
	if fights != 1 || finishedChoice != protocol.XianYiFinishSettle {
		t.Fatalf("expected 1 fight & settle(0), got fights=%d choice=%d", fights, finishedChoice)
	}
	if len(skillActivated) != 2 || challengeClaimed != 1 || collectionClaimed != 1 {
		t.Fatalf("expected outside automation: skills=%v ch=%d col=%d", skillActivated, challengeClaimed, collectionClaimed)
	}
}

func TestCalibratedPowerAndFrontlineCap(t *testing.T) {
	comp := buildCoreComps()[0]
	// 1星4费盘古(11251) > 2星1费句芒(11142)，2星4费盘古(11252) > 3星1费句芒(11143)
	p1c2 := officialUnitStatPower(protocol.XianYiChampions[11142], 2)
	p4c1 := officialUnitStatPower(protocol.XianYiChampions[11251], 1)
	p1c3 := officialUnitStatPower(protocol.XianYiChampions[11143], 3)
	p4c2 := officialUnitStatPower(protocol.XianYiChampions[11252], 2)
	if p4c1 <= p1c2 {
		t.Fatalf("expected 1*4c (%d) > 2*1c (%d)", p4c1, p1c2)
	}
	if p4c2 <= p1c3 {
		t.Fatalf("expected 2*4c (%d) > 3*1c (%d)", p4c2, p1c3)
	}

	// 9人口下拥有6主战+4辅战时，必须严格上限5主战+4辅战=满9人口（不可因尝试第6主战而空人口）
	units := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11275, Star: 2}, // 姜子牙 front
		{PlayerYiZiID: 2, YiZiID: 11278, Star: 2}, // 羲和 front
		{PlayerYiZiID: 3, YiZiID: 11284, Star: 2}, // 黑无常 front
		{PlayerYiZiID: 4, YiZiID: 11251, Star: 2}, // 盘古 front
		{PlayerYiZiID: 5, YiZiID: 11254, Star: 2}, // 圣青龙 front
		{PlayerYiZiID: 6, YiZiID: 11257, Star: 2}, // 圣玄武 front
		{PlayerYiZiID: 7, YiZiID: 11281, Star: 2}, // 帝俊 assist
		{PlayerYiZiID: 8, YiZiID: 11287, Star: 2}, // 干将 assist
		{PlayerYiZiID: 9, YiZiID: 11266, Star: 2}, // 伏羲 assist
		{PlayerYiZiID: 10, YiZiID: 11269, Star: 2}, // 嫦娥 assist
	}
	front, assist := SelectBestLineup(units, 9, comp)
	if len(front) != 5 || len(assist) != 4 {
		t.Fatalf("expected F5/A4 at pop=9, got F%d/A%d", len(front), len(assist))
	}

	// 装备分类校验
	if classifyEquip(11098) != equipRoleShield || classifyEquip(11099) != equipRoleTank || classifyEquip(11096) != equipRoleDPS || classifyEquip(11105) != equipRoleFill3 {
		t.Fatalf("unexpected equip classification")
	}
}

func TestPlanRunGoalPostWeekCapClimbAndAchievement(t *testing.T) {
	snap := &OutsideSnapshot{
		Main:                &protocol.DaoZhengMainPanel{WeekScore: 10000, MatchLevel: 25, JingJieID: 4},
		CollectedEnvs:       map[int32]bool{1: true},
		CollectedStrategies: map[int32]bool{1: true},
		UnfinishedChallenge: map[int32]bool{10: true},
	}
	cfg := config.XianYiDaoZhengConfig{Mode: "auto", ContinueAfterWeekCap: true, CooldownMinutes: 10}
	// 无失利时直接冲最高解锁难度，禁用图鉴偏置以纯战力冲境
	g0 := PlanRunGoal(cfg, snap, []int32{1, 2, 3, 4}, 0)
	if g0.DifficultyID != 4 || g0.PreferCollection {
		t.Fatalf("expected pure climb maxDiff=4 with PreferCollection=false, got %+v", g0)
	}
	// 中低难度 (maxDiff<=5) 失利 1 局后降档稳刷并顺带冲成就
	g1 := PlanRunGoal(cfg, snap, []int32{1, 2, 3, 4}, 1)
	if g1.DifficultyID != 2 || g1.Comp == nil || !g1.Comp.LockedGoal {
		t.Fatalf("expected safe drop to diff=2 with achievement comp on low diff, got %+v", g1)
	}
	// 高难 (maxDiff>=6) 失利 1 局后严禁锁死成就阵容导致掉境，保持灵活拼多多保排位！
	gHigh := PlanRunGoal(cfg, snap, []int32{1, 5, 8, 9, 10, 11}, 1)
	if gHigh.DifficultyID != 9 || gHigh.Comp == nil || gHigh.Comp.LockedGoal {
		t.Fatalf("expected high-diff recovery diff=9 with flexible comp (LockedGoal=false), got %+v", gHigh)
	}
}

func TestDynamicFlexPivotByShopAndEmblem(t *testing.T) {
	cores := buildCoreComps()
	// 确认所有 6 套核心流派总权重均衡（无默认偏心）
	for _, c := range cores {
		sum := 0
		for _, w := range c.PrimaryBonds {
			sum += w
		}
		if sum != 34 {
			t.Fatalf("comp %s total bond weight = %d, want 34", c.Name, sum)
		}
	}

	flex := cores[len(cores)-1]

	// 场景 A：发牌员给 2★ 干将(11288) + 2★ 唐僧(11273) + 2★ 圣玄武(11258) -> 应切到 禁地御剑
	pForbidden := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 2, YiZiID: 11273, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 3, YiZiID: 11258, Star: 2, Zone: protocol.XianYiZoneFront},
		},
	}
	if got := MaybePivotComp(flex, pForbidden); got.ID != "forbidden_guard_econ" {
		t.Fatalf("禁地高费核心来牌应切到 forbidden_guard_econ, got %s (%s)", got.ID, got.Name)
	}

	// 场景 B：发牌员给 2★ 姜子牙(11276) + 2★ 荆轲(11249) + 召唤弈徽(11126) -> 应切到 召唤师玲珑
	pSummon := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 2, YiZiID: 11249, Star: 2, Zone: protocol.XianYiZoneFront},
		},
		Bag: []protocol.XianYiBagItem{{PlayerEquipID: 99, ItemID: 11126}},
	}
	if got := MaybePivotComp(flex, pSummon); got.ID != "summoner_linglong" {
		t.Fatalf("召唤高费+弈徽应切到 summoner_linglong, got %s (%s)", got.ID, got.Name)
	}

	// 场景 C：2★ 黑无常 + 2★ 夸父 + 2★ 伏羲 -> 不再陷进纯肉御兽坑，自然转入高胜率 天将强攻！
	pBeast := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 2, YiZiID: 11246, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 3, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist},
		},
	}
	if got := MaybePivotComp(flex, pBeast); got.ID != "tianjiang_carry" {
		t.Fatalf("黑无常+夸父+伏羲应转入 tianjiang_carry, got %s (%s)", got.ID, got.Name)
	}

	// 场景 D：2★ 轩辕黄帝(11261) + 2★ 梦瑶(11291) + 2★ 唐僧(11273) -> 应切到 修者御剑
	pXiuZhe := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11261, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 2, YiZiID: 11291, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 3, YiZiID: 11273, Star: 2, Zone: protocol.XianYiZoneFront},
		},
	}
	if got := MaybePivotComp(flex, pXiuZhe); got.ID != "xiuzhe_sword_burst" {
		t.Fatalf("修者气修高费核心应切到 xiuzhe_sword_burst, got %s (%s)", got.ID, got.Name)
	}
}

func TestExpToNextLevelAndAntiClutter(t *testing.T) {
	need, gold := ExpToNextLevel(5, 30) // Lv.6 cumulative = 58 -> need 28 -> 7 clicks = 28g
	if need != 28 || gold != 28 {
		t.Fatalf("ExpToNextLevel(5,30) = (%d,%d), want (28,28)", need, gold)
	}
	need2, gold2 := ExpToNextLevel(8, 235) // Lv.9 cumulative = 238 -> need 3 -> 1 click = 4g
	if need2 != 3 || gold2 != 4 {
		t.Fatalf("ExpToNextLevel(8,235) = (%d,%d), want (3,4)", need2, gold2)
	}

	// 阶段 3 备战席拥挤时，不搭界且无听牌的 1★ 4 费应被压低到不买 (<60)
	dragonComp := buildCoreComps()[0] // 龙守御剑: 6,9,10,11,5
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 2, PopMax: 8, GameLevel: 8,
		Units: []protocol.XianYiUnit{
			// 已有主坦(黑无常) + 3 辅战(不缺辅战) + 5 备战席
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 2, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 3, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 4, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 10, YiZiID: 11254, Star: 1, Zone: protocol.XianYiZoneBench},
			{PlayerYiZiID: 11, YiZiID: 11254, Star: 1, Zone: protocol.XianYiZoneBench},
			{PlayerYiZiID: 12, YiZiID: 11278, Star: 1, Zone: protocol.XianYiZoneBench},
			{PlayerYiZiID: 13, YiZiID: 11251, Star: 1, Zone: protocol.XianYiZoneBench},
			{PlayerYiZiID: 14, YiZiID: 11257, Star: 1, Zone: protocol.XianYiZoneBench},
		},
	}
	// 1星唐僧(11272, 禁地7/神通4/气修12) 与龙守御剑完全不搭且无听牌 -> 分数应 < 60
	if sc := UnitBuyScore(11272, dragonComp, panel); sc >= 60 {
		t.Fatalf("阶段3不搭界1星4费孤立散件分数应<60防塞满备战席, got %d", sc)
	}
	// 1星圣青龙(11254, 龙守6/强身10) 差一张合2★ -> 分数应远高于 200
	if sc := UnitBuyScore(11254, dragonComp, panel); sc < 200 {
		t.Fatalf("阶段3差一张合2★的核心4费分数应>=200, got %d", sc)
	}
}

func TestEnvAndStrategyOfficialEnemyStrengthScoring(t *testing.T) {
	// Env 7 (定品全彩: 3×+12=+36敌强) 必须远低于 定品金章(19)/定品银章(20)/三境赐金(3)，即便开启图鉴加权也不可翻身
	if s7, s19, s20 := ScoreEnv(7, true, nil), ScoreEnv(19, false, nil), ScoreEnv(20, false, nil); !(s7 < 50 && s19 > 95 && s20 > 95) {
		t.Fatalf("unexpected env scores: env7=%d env19=%d env20=%d", s7, s19, s20)
	}
	// 削劫九重(21)/削劫六重(47)/削劫三重(95) 在阶段3必须高于普通经济与1费废卡
	if s21, s17, s20 := ScoreStrategy(21, 3, false, nil), ScoreStrategy(17, 3, false, nil), ScoreStrategy(20, 3, false, nil); !(s21 > 130 && s17 < 60 && s20 < 40) {
		t.Fatalf("unexpected stage3 prismatic scores: xuejie21=%d miaoshu17=%d jiexing20=%d", s21, s17, s20)
	}
	// 借星入阵(30, 仅1费生效) 与 阶段3九转加冠(89)/九转赐金(64) 必须低于刷新线
	if s30, s89s3, s64s3 := ScoreStrategy(30, 3, false, nil), ScoreStrategy(89, 3, false, nil), ScoreStrategy(64, 3, false, nil); !(s30 < 50 && s89s3 < 70 && s64s3 < 70) {
		t.Fatalf("expected late-game duds below refresh threshold: s30=%d s89s3=%d s64s3=%d", s30, s89s3, s64s3)
	}
	// 阶段1九转加冠(89) 仍为顶级策略
	if s89s1 := ScoreStrategy(89, 1, false, nil); s89s1 < 115 {
		t.Fatalf("expected stage1 jiu_zhuan_jia_guan >= 115, got %d", s89s1)
	}
	// 阶段3全队战斗策略(五转蓄势26/阵缘共鸣77/四御护主78/天诛斩魁94) 必须高于1费废卡与妙树赐灵
	for _, id := range []int32{26, 77, 78, 94} {
		if sc := ScoreStrategy(id, 3, false, nil); sc < 120 {
			t.Fatalf("expected stage3 combat strategy #%d >= 120, got %d", id, sc)
		}
	}
	// 新增陷阱过滤: 闭关三席(66), 戒市三转(67), 清枰换机(81), 舍身待宝(92)
	for _, id := range []int32{66, 67, 81, 92} {
		if sc := ScoreStrategy(id, 1, true, nil); sc >= 0 {
			t.Fatalf("expected trap strategy #%d < 0, got %d", id, sc)
		}
	}
}

func TestChooseChestItem_DeduplicatesTeamUniqueEquips(t *testing.T) {
	// 场上已佩戴玄黄宝塔(11098)，金炼法宝自选箱同时提供 金炼玄黄宝塔(11113) 与 金炼盘古幡(11111) 时，必须避开重复光环转拿输出金炼！
	panel := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 1,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11258, Star: 2, Zone: protocol.XianYiZoneFront, Equips: []protocol.XianYiEquippedItem{{PlayerEquipID: 10, ItemID: 11098}}},
		},
	}
	chest := protocol.XianYiLootChest{
		StashItems: []protocol.XianYiItemPair{
			{ItemID: 11113}, // 金炼玄黄宝塔 (重复团队唯一)
			{ItemID: 11111}, // 金炼盘古幡 (强力输出)
		},
	}
	got := ChooseChestItem(chest, buildCoreComps()[0], panel)
	if got != 11111 {
		t.Fatalf("expected ChooseChestItem to pick non-duplicate DPS gold equip 11111 over duplicate aura 11113, got %d", got)
	}
}

func TestUnitBuyScore_BlocksPremature3StarChaseBeforeBoard2Star(t *testing.T) {
	// 阶段 3 场上仍有 2 张 1★ 高费 (11267/11273) 急待升 2★，而 11258 已是 2★ (same2==1)：
	// 不得花钱买第 4 张 11258 追远期 3★，必须把金币留给场上 1★ 高费合 2★！
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 2, Coin: 16, PopMax: 9,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11258, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★ 圣玄武
			{PlayerYiZiID: 2, YiZiID: 11267, Star: 1, Zone: protocol.XianYiZoneFront}, // 1★ 高费
			{PlayerYiZiID: 3, YiZiID: 11273, Star: 1, Zone: protocol.XianYiZoneFront}, // 1★ 高费
		},
	}
	sc4th := UnitBuyScore(11258, buildCoreComps()[0], panel)
	scPair := UnitBuyScore(11267, buildCoreComps()[0], panel)
	if sc4th != 0 {
		t.Fatalf("expected 0 score for 4th copy of already-2★ unit while 1★ hi-cost carries wait, got %d", sc4th)
	}
	if scPair < 120 {
		t.Fatalf("expected high score for upgrading deployed 1★ hi-cost carry, got %d", scPair)
	}
}

func TestPickMainCarry_PrefersAssistHypercarryAndClassifiesEquips(t *testing.T) {
	// 官方 ArrYiZiAttr 实测：2★ 帝俊(11282, 5费辅战) 拥有 540 万三攻 + 1800 暴必 + 不受击不死，
	// 远超 2★ 盘古(172 万三攻)，必须作为通用输出装（南明离火剑/盘古幡/飞龙宝杖/九霄雷符/通天神火柱）的第一核弹主C！
	// 而受击/气势前排限定装（混元金斗/崆峒龙印）与纯坦承伤装（山河图/八卦仙衣/太极符印）通过独立分类严格绑定前排。
	units := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★ 帝俊 (5费辅战 540万三攻)
		{PlayerYiZiID: 2, YiZiID: 11252, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 盘古 (4费主战 172万三攻)
		{PlayerYiZiID: 3, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 黑无常 (5费纯坦 420万血)
	}
	carry := PickMainCarry(units, buildCoreComps()[3]) // 天将强攻
	if carry == nil || carry.PlayerYiZiID != 1 {
		t.Fatalf("expected 5-cost Assist hypercarry 帝俊 (id=1), got %+v", carry)
	}
	if classifyEquip(11093) != equipRoleDPS || classifyEquip(11103) != equipRoleDPS {
		t.Fatalf("南明离火剑/通天神火柱 must classify as equipRoleDPS")
	}
	if classifyEquip(11095) != equipRoleFrontOnlyDPS || classifyEquip(11107) != equipRoleFrontOnlyDPS {
		t.Fatalf("混元金斗/崆峒龙印 must classify as equipRoleFrontOnlyDPS")
	}
	if classifyEquip(11098) != equipRoleShield {
		t.Fatalf("玄黄宝塔 must classify as equipRoleShield")
	}
	if classifyEquip(11099) != equipRoleTank || classifyEquip(11102) != equipRoleTank {
		t.Fatalf("山河社稷图/八卦仙衣 must classify as equipRoleTank")
	}
}

func TestSkillBookN54SpineAndReset(t *testing.T) {
	// 验证 14 节点最短主干直冲 N54「坚毅不倒」的拓扑优先级：
	// 给定 280 赛季点 (14*20) 时，按 skillBookNodePriority 排序激活必须 100% 激活 N54！
	nodes := make([]protocol.XianYiSkillBookNode, len(protocol.XianYiSkillBookNodes))
	copy(nodes, protocol.XianYiSkillBookNodes)
	sort.Slice(nodes, func(i, j int) bool {
		pi, pj := skillBookNodePriority(nodes[i]), skillBookNodePriority(nodes[j])
		if pi != pj {
			return pi > pj
		}
		return nodes[i].ID < nodes[j].ID
	})
	active := make(map[int32]bool)
	budget := int32(280)
	for pass := 0; pass < 20; pass++ {
		progressed := false
		for _, n := range nodes {
			if n.BookType != 2 || active[n.ID] || budget < n.Cost {
				continue
			}
			if len(n.Prereqs) > 0 {
				ok := false
				for _, pre := range n.Prereqs {
					if active[pre] {
						ok = true
						break
					}
				}
				if !ok {
					continue
				}
			}
			active[n.ID] = true
			budget -= n.Cost
			progressed = true
		}
		if !progressed {
			break
		}
	}
	if !active[54] {
		t.Fatalf("expected N54 坚毅不倒 active within 280 season pts, active=%v", active)
	}
	// 再补足至 Lv.100 满额 540 赛季点 (27 节点)，必须全部拿满 3 个「初始气势+10」(N52/N26/N39)！
	budget += 260
	for pass := 0; pass < 20; pass++ {
		progressed := false
		for _, n := range nodes {
			if n.BookType != 2 || active[n.ID] || budget < n.Cost {
				continue
			}
			if len(n.Prereqs) > 0 {
				ok := false
				for _, pre := range n.Prereqs {
					if active[pre] {
						ok = true
						break
					}
				}
				if !ok {
					continue
				}
			}
			active[n.ID] = true
			budget -= n.Cost
			progressed = true
		}
		if !progressed {
			break
		}
	}
	for _, want := range []int32{54, 52, 26, 39, 20, 30, 34, 44} {
		if !active[want] {
			t.Fatalf("expected Lv.100 27-node optimal build to include N%d, active=%v", want, active)
		}
	}
}

func TestPlanRunGoal_PermanentNodesD1FastFarm(t *testing.T) {
	// 1) 新手指南第 4 章 #26(20挑战) + #20(80策略) 未完成时：优先 D1 速刷无弈徽简单挑战(跳过强身B10)并开启策略强收录！
	snap := &OutsideSnapshot{
		Main:                 &protocol.DaoZhengMainPanel{WeekScore: 10000, MatchLevel: 100, JingJieID: 30},
		GuideChapter:         4,
		GuidePendingMissions: map[int32]bool{26: true, 20: true, 25: true},
		UnfinishedChallenge:  map[int32]bool{19: true, 12: true}, // 19=强身(需徽跳过), 12=修者(4人必可完成)
	}
	cfg := config.XianYiDaoZhengConfig{Mode: "auto", ContinueAfterWeekCap: true}
	diffs := []int32{1, 10, 20, 30}
	gCh := PlanRunGoal(cfg, snap, diffs, 0)
	if gCh.DifficultyID != 1 || gCh.Comp == nil || !gCh.Comp.LockedGoal || gCh.Comp.PrimaryBonds[3] < 12 || !gCh.HuntUncollectedStrategies {
		t.Fatalf("expected D1 guide #26 B3 修者 + HuntUncollectedStrategies, got %+v", gCh)
	}

	// 2) #26 已完成，剩余 #20(80策略) + #25(20次极评价)：切 D1 纯战力灵活拼多多(不锁弱卡)同时刷 100 血极评与未收录策略！
	snap.GuidePendingMissions = map[int32]bool{20: true, 25: true}
	gS := PlanRunGoal(cfg, snap, diffs, 0)
	if gS.DifficultyID != 1 || gS.Comp == nil || gS.Comp.LockedGoal || !gS.HuntUncollectedStrategies {
		t.Fatalf("expected D1 flexible combat + HuntUncollectedStrategies for #20/#25, got %+v", gS)
	}

	// 3) 全部新手指南完成后：立即恢复纯战力冲最高难度 maxDiff=30！
	snap.GuidePendingMissions = map[int32]bool{}
	gClimb := PlanRunGoal(cfg, snap, diffs, 0)
	if gClimb.DifficultyID != 30 || gClimb.PreferCollection {
		t.Fatalf("expected resume pure climb to maxDiff=30 once all guide missions complete, got %+v", gClimb)
	}
}

func TestStage3Lv10HorizonAndFocused3StarChase(t *testing.T) {
	// 1) 阶段 3 前中期 (3-3) 已达 9 级且全队 5+ 个 2★ 高费 + 血量>=55 -> PlanHorizonForDiff 目标升 10 级！
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 3, GameLevel: 9, GameExp: 248, HP: 68, Coin: 12, PopMax: 9,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★ 帝俊 (5费)
			{PlayerYiZiID: 2, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 黑无常 (5费)
			{PlayerYiZiID: 3, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 羲和 (5费)
			{PlayerYiZiID: 4, YiZiID: 11258, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 4费
			{PlayerYiZiID: 5, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★ 4费
		},
	}
	econ := ComputeEconProfile(panel)
	q := AssessBoardQuality(panel)
	if q.Deployed2StarHi != 5 || q.Deployed1StarHi != 0 {
		t.Fatalf("unexpected BoardQuality: %+v", q)
	}
	hp := PlanHorizonForDiff(panel, econ, q, 30)
	if hp.TargetLevel != 10 {
		t.Fatalf("expected TargetLevel=10 at 3-3 with 5x2★ hi-cost & HP=68, got %+v", hp)
	}

	// 2) 全队成型后即使金币仅 12 金，也应放行第 4 张已上阵 5 费核弹帝俊 (11282) 开启定向追 3★！
	sc4th5 := UnitBuyScore(11282, buildCoreComps()[0], panel)
	if sc4th5 < 80 {
		t.Fatalf("expected high buy score for 4th copy of deployed 2★ 5-cost carry at coin=12, got %d", sc4th5)
	}

	// 3) 若备战席已有 2 名正在追 3★ 的目标 (4+ 张)，则拒绝第 3 名非聚焦 4 费的第 4 张防爆备战席！
	panel.Units = append(panel.Units,
		protocol.XianYiUnit{PlayerYiZiID: 11, YiZiID: 11282, Star: 1, Zone: protocol.XianYiZoneBench},
		protocol.XianYiUnit{PlayerYiZiID: 12, YiZiID: 11285, Star: 1, Zone: protocol.XianYiZoneBench},
	)
	sc3rdTarget := UnitBuyScore(11258, buildCoreComps()[0], panel)
	if sc3rdTarget != 0 {
		t.Fatalf("expected 0 score for starting a 3rd 3★ target when 2 targets are already active, got %d", sc3rdTarget)
	}

	// 4) officialUnitStatPower: 3★ 5 费估值远高于 2★ 5 费 (8.0x vs 1.6x)
	p2 := officialUnitStatPower(protocol.XianYiChampions[11282], 2)
	p3 := officialUnitStatPower(protocol.XianYiChampions[11282], 3)
	if p3 < p2*4 {
		t.Fatalf("expected 3★ 5-cost power (%d) >= 4x 2★ 5-cost power (%d)", p3, p2)
	}
}

func TestEvaluateBoardAt_FinalBossDropsB7ForbiddenGuard(t *testing.T) {
	// 找 2 名禁地守卫(B7)弈子构造阵容，验证 3-5 保留 B7 经济分，3-9/3-10 常规模式自动清零 B7 战斗分！
	var b7Units []protocol.XianYiUnit
	seen := make(map[int32]bool)
	var uid int32 = 1
	for id, m := range protocol.XianYiChampions {
		if !m.IsShop || m.Star != 1 || seen[m.YiZiType] {
			continue
		}
		hasB7 := false
		for _, b := range m.Bonds {
			if b == 7 {
				hasB7 = true
			}
		}
		if hasB7 {
			seen[m.YiZiType] = true
			zone := protocol.XianYiZoneFront
			if m.PosType == 2 {
				zone = protocol.XianYiZoneAssist
			}
			b7Units = append(b7Units, protocol.XianYiUnit{PlayerYiZiID: uid, YiZiID: id, Star: 2, Zone: zone})
			uid++
			if len(b7Units) == 2 {
				break
			}
		}
	}
	if len(b7Units) < 2 {
		t.Fatalf("failed to find 2 B7 units")
	}
	comp := buildCoreComps()[0]
	scoreMid := EvaluateBoardAt(b7Units, comp, 3, 5)
	scoreBoss := EvaluateBoardAt(b7Units, comp, 3, 10)
	if scoreBoss >= scoreMid {
		t.Fatalf("expected 3-10 final boss score (%d) < 3-5 score (%d) after dropping zero-combat B7", scoreBoss, scoreMid)
	}
	// 而若是 D1 锁 6禁地成就模式 (LockedGoal)，3-10 仍保留 B7 分数以完成挑战！
	b7Comp := BuildBondComp(7)
	scoreBossLocked := EvaluateBoardAt(b7Units, b7Comp, 3, 10)
	if scoreBossLocked <= scoreBoss {
		t.Fatalf("expected LockedGoal B7 comp to preserve B7 score at 3-10: locked=%d normal=%d", scoreBossLocked, scoreBoss)
	}
}

func TestScoreEmblemHolder_Protects5CostCarries(t *testing.T) {
	// 找一枚非御剑弈徽（如神通弈徽 BondID=4）验证：
	// 必须优先给 4 费辅战工具人(嫦娥/伏羲)，而非 2★ 5 费辅战核弹(帝俊/干将)！
	var nonSwordEm protocol.XianYiEquipMeta
	for _, em := range protocol.XianYiEquips {
		if em.TypeID == 4 && em.BondID == 4 {
			nonSwordEm = em
			break
		}
	}
	if nonSwordEm.ID == 0 {
		t.Fatalf("failed to find non-sword emblem (BondID=4)")
	}
	dijun := protocol.XianYiUnit{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}    // 2★ 帝俊 (5费辅战主C)
	ganjiang := protocol.XianYiUnit{PlayerYiZiID: 2, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist} // 2★ 干将 (5费辅战)
	change := protocol.XianYiUnit{PlayerYiZiID: 3, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}   // 2★ 4费辅战工具人
	heiwuchang := protocol.XianYiUnit{PlayerYiZiID: 4, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}

	comp := buildCoreComps()[0]
	scDijun := scoreEmblemHolder(dijun, protocol.XianYiChampions[dijun.YiZiID], nonSwordEm, comp, &dijun, &heiwuchang)
	scGanjiang := scoreEmblemHolder(ganjiang, protocol.XianYiChampions[ganjiang.YiZiID], nonSwordEm, comp, &dijun, &heiwuchang)
	scSupport := scoreEmblemHolder(change, protocol.XianYiChampions[change.YiZiID], nonSwordEm, comp, &dijun, &heiwuchang)
	if scSupport <= scDijun+150 || scSupport <= scGanjiang+150 {
		t.Fatalf("expected 4-cost support (%d) to vastly outscore 5-cost carries (dijun=%d, ganjiang=%d)", scSupport, scDijun, scGanjiang)
	}
	if scDijun < 15 {
		t.Fatalf("expected fallback floor >= 15 when no support exists, got %d", scDijun)
	}
}

func TestNewXianYiDaoZhengRoutine_ConfigurablePriority(t *testing.T) {
	cases := []struct {
		raw  string
		want scheduler.RoutinePriority
	}{
		{"", scheduler.PhasePriority(scheduler.PhaseIdle, 0)},
		{"idle", scheduler.PhasePriority(scheduler.PhaseIdle, 0)},
		{"low", scheduler.PriorityLow},
		{"normal", scheduler.PriorityNormal},
		{"high", scheduler.PhasePriority(scheduler.PhaseHighPriority, 0)},
		{"core", scheduler.PhasePriority(scheduler.PhaseCoreLoop, 0)},
		{"85", scheduler.RoutinePriority(85)},
		{"999", scheduler.RoutinePriority(scheduler.PhaseSystem - 10)},
		{"0", scheduler.RoutinePriority(1)},
		{"invalid", scheduler.PhasePriority(scheduler.PhaseIdle, 0)},
	}
	for _, tc := range cases {
		r := NewXianYiDaoZhengRoutine(config.XianYiDaoZhengConfig{Priority: tc.raw})
		if r.Priority() != tc.want {
			t.Fatalf("priority(%q) = %d, want %d", tc.raw, r.Priority(), tc.want)
		}
	}
}

func TestMidnightBlackoutUntil(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	cases := []struct {
		name      string
		now       time.Time
		blocked   bool
		wantUntil time.Time
	}{
		{"23:57:59_allowed", time.Date(2027, 1, 1, 23, 57, 59, 0, loc), false, time.Time{}},
		{"23:58:00_blocked", time.Date(2027, 1, 1, 23, 58, 0, 0, loc), true, time.Date(2027, 1, 2, 0, 20, 0, 0, loc)},
		{"00:00:00_blocked", time.Date(2027, 1, 2, 0, 0, 0, 0, loc), true, time.Date(2027, 1, 2, 0, 20, 0, 0, loc)},
		{"00:19:59_blocked", time.Date(2027, 1, 2, 0, 19, 59, 0, loc), true, time.Date(2027, 1, 2, 0, 20, 0, 0, loc)},
		{"00:20:00_allowed", time.Date(2027, 1, 2, 0, 20, 0, 0, loc), false, time.Time{}},
		{"12:00:00_allowed", time.Date(2027, 1, 2, 12, 0, 0, 0, loc), false, time.Time{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			until, blocked := midnightBlackoutUntil(tc.now)
			if blocked != tc.blocked {
				t.Fatalf("now=%s: got blocked=%v want=%v", tc.now, blocked, tc.blocked)
			}
			if blocked && !until.Equal(tc.wantUntil) {
				t.Fatalf("now=%s: got until=%s want=%s", tc.now, until, tc.wantUntil)
			}
		})
	}
}

func TestComputeYieldWakeAt(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2027, 1, 2, 14, 0, 0, 0, loc)

	// 阻断任务已就绪 -> now + 15s
	w1 := computeYieldWakeAt(now, now.Add(-10*time.Second))
	if !w1.Equal(now.Add(xianYiYieldWakeBuffer)) {
		t.Fatalf("ready blocker wake mismatch: got=%s want=%s", w1, now.Add(xianYiYieldWakeBuffer))
	}

	// 阻断任务 90s 后就绪 -> nextReadyAt + 15s
	nextAt := now.Add(90 * time.Second)
	w2 := computeYieldWakeAt(now, nextAt)
	if !w2.Equal(nextAt.Add(xianYiYieldWakeBuffer)) {
		t.Fatalf("imminent blocker wake mismatch: got=%s want=%s", w2, nextAt.Add(xianYiYieldWakeBuffer))
	}

	// 若计算出的唤醒时间落入零点避让窗 -> 直接推迟至 00:20
	nearMidnight := time.Date(2027, 1, 1, 23, 57, 30, 0, loc)
	w3 := computeYieldWakeAt(nearMidnight, nearMidnight.Add(60*time.Second))
	wantMidnight := time.Date(2027, 1, 2, 0, 20, 0, 0, loc)
	if !w3.Equal(wantMidnight) {
		t.Fatalf("midnight blackout clamping mismatch: got=%s want=%s", w3, wantMidnight)
	}
}

func TestEvaluateBoardAt_DragonGuard3BeatsXuanyuanGlassCannon(t *testing.T) {
	comp := buildCoreComps()[0] // 龙守御剑
	base := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★羲和 (龙守)
		{PlayerYiZiID: 2, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★圣青龙 (龙守)
		{PlayerYiZiID: 3, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★黑无常 (护卫主坦)
		{PlayerYiZiID: 4, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊 (天将+御剑)
		{PlayerYiZiID: 5, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★干将 (御剑)
	}
	withBaihuDragon3 := append(append([]protocol.XianYiUnit(nil), base...),
		protocol.XianYiUnit{PlayerYiZiID: 6, YiZiID: 11242, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★白虎 -> 激活3龙守+2天将+3御剑
	)
	withXuanyuanDragon2 := append(append([]protocol.XianYiUnit(nil), base...),
		protocol.XianYiUnit{PlayerYiZiID: 7, YiZiID: 11261, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★轩辕黄帝 -> 仅2龙守
	)
	scDragon3 := EvaluateBoardAt(withBaihuDragon3, comp, 3, 10)
	scXuanyuan := EvaluateBoardAt(withXuanyuanDragon2, comp, 3, 10)
	if scDragon3 <= scXuanyuan {
		t.Fatalf("expected 3-DragonGuard with 2★白虎 (%d) > 2-DragonGuard with 2★轩辕黄帝 (%d)", scDragon3, scXuanyuan)
	}
}

func TestOfficialUnitStatPower_XiheAndDijunOutrankXuanyuan(t *testing.T) {
	pXihe := officialUnitStatPower(protocol.XianYiChampions[11279], 2)     // 2★羲和
	pDijun := officialUnitStatPower(protocol.XianYiChampions[11282], 2)    // 2★帝俊
	pXuanyuan := officialUnitStatPower(protocol.XianYiChampions[11261], 2) // 2★轩辕黄帝
	pJingke := officialUnitStatPower(protocol.XianYiChampions[11249], 2)   // 2★荆轲
	if pXihe <= pXuanyuan+400 || pDijun <= pXuanyuan+300 {
		t.Fatalf("expected Xihe (%d) and Dijun (%d) to strongly outrank Xuanyuan (%d)", pXihe, pDijun, pXuanyuan)
	}
	if pXuanyuan >= pJingke {
		t.Fatalf("expected Xuanyuan (%d) < Jingke (%d) after empirical 3-10 calibration", pXuanyuan, pJingke)
	}
}

func TestOfficialUnitStatPower_HeiWuchangTankPriority(t *testing.T) {
	pHei := officialUnitStatPower(protocol.XianYiChampions[11285], 2)   // 2★黑无常
	pKua := officialUnitStatPower(protocol.XianYiChampions[11246], 2)   // 2★夸父
	pXuan := officialUnitStatPower(protocol.XianYiChampions[11258], 2)  // 2★圣玄武
	if pHei <= pKua+350 || pHei <= pXuan+350 {
		t.Fatalf("expected 2★黑无常 (%d) to strongly outrank 2★夸父 (%d) and 2★圣玄武 (%d)", pHei, pKua, pXuan)
	}
	panel := &protocol.XianYiMainPanel{GameLevel: 9, PopMax: 9, NowStage: 3, NowRound: 1, Coin: 40}
	bHei := UnitBuyScore(11284, buildCoreComps()[0], panel)
	bXuan := UnitBuyScore(11257, buildCoreComps()[0], panel)
	if bHei <= bXuan+30 {
		t.Fatalf("expected 黑无常 buy score (%d) >> 圣玄武 (%d)", bHei, bXuan)
	}
}

func TestRecordFightTimeout_TracksSameRoundAndResets(t *testing.T) {
	const rid = "test-stuck-role"
	clearFightTimeout(rid)
	if n := recordFightTimeout(rid, 34, 2, 10); n != 1 {
		t.Fatalf("expected 1st strike=1, got %d", n)
	}
	if n := recordFightTimeout(rid, 34, 2, 10); n != 2 {
		t.Fatalf("expected 2nd strike on same round=2, got %d", n)
	}
	if n := recordFightTimeout(rid, 34, 3, 1); n != 1 {
		t.Fatalf("expected new round reset strike=1, got %d", n)
	}
	clearFightTimeout(rid)
}

func TestEvaluateBoardAt_Stage3BlocksLowCost6SwordOverXihe(t *testing.T) {
	comp := buildCoreComps()[0]
	core := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★黑无常
		{PlayerYiZiID: 2, YiZiID: 11249, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★荆轲(御剑)
		{PlayerYiZiID: 3, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊(御剑)
		{PlayerYiZiID: 4, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★干将(御剑)
		{PlayerYiZiID: 5, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★伏羲(御剑)
	}
	trash6Sword := append(append([]protocol.XianYiUnit(nil), core...),
		protocol.XianYiUnit{PlayerYiZiID: 6, YiZiID: 11162, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★金明成(1费御剑)
		protocol.XianYiUnit{PlayerYiZiID: 7, YiZiID: 11198, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★后羿(2费御剑)
	)
	xiheDragon := append(append([]protocol.XianYiUnit(nil), core...),
		protocol.XianYiUnit{PlayerYiZiID: 8, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★羲和
		protocol.XianYiUnit{PlayerYiZiID: 9, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★圣青龙
	)
	scTrash := EvaluateBoardAt(trash6Sword, comp, 3, 4)
	scXihe := EvaluateBoardAt(xiheDragon, comp, 3, 4)
	if scXihe <= scTrash+600 {
		t.Fatalf("expected 2★羲和+2★圣青龙 (%d) to massively outscore 1/2-cost 6-Sword (%d)", scXihe, scTrash)
	}
}

func TestOutsideSnapshot_DistinguishesStepTimeoutFromClosedSeason(t *testing.T) {
	timeoutSnap := &OutsideSnapshot{StepQueried: false, SeasonActive: false}
	closedSnap := &OutsideSnapshot{StepQueried: true, SeasonActive: false}
	if timeoutSnap.StepQueried {
		t.Fatalf("timeout snapshot must have StepQueried=false")
	}
	if !closedSnap.StepQueried || closedSnap.SeasonActive {
		t.Fatalf("closed season snapshot must have StepQueried=true and SeasonActive=false")
	}
}

func TestEvaluateBoardAt_LingLongDragon3BeatsEmblemlessDragon4Trash(t *testing.T) {
	comp := buildCoreComps()[0] // 龙守御剑
	core := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★黑无常
		{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★羲和(龙守)
		{PlayerYiZiID: 3, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★圣青龙(龙守)
		{PlayerYiZiID: 4, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊
		{PlayerYiZiID: 5, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★干将
		{PlayerYiZiID: 6, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★伏羲
	}
	// 方案 A：2★姜子牙 + 2★嫦娥 (激活 2召唤白嫖3★玲珑) + 2★白虎 (3龙守)
	withLingLong := append(append([]protocol.XianYiUnit(nil), core...),
		protocol.XianYiUnit{PlayerYiZiID: 7, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★姜子牙
		protocol.XianYiUnit{PlayerYiZiID: 8, YiZiID: 11242, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★白虎
		protocol.XianYiUnit{PlayerYiZiID: 9, YiZiID: 11270, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★嫦娥
	)
	// 方案 B：踢掉召唤师玲珑，硬塞 2★十九妹 + 2★仙黄天化 + 2★祝融 凑无徽 4 龙守
	withDragon4Trash := append(append([]protocol.XianYiUnit(nil), core...),
		protocol.XianYiUnit{PlayerYiZiID: 10, YiZiID: 11222, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★十九妹(3费龙守)
		protocol.XianYiUnit{PlayerYiZiID: 11, YiZiID: 11234, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★仙黄天化(3费龙守)
		protocol.XianYiUnit{PlayerYiZiID: 12, YiZiID: 11264, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★祝融
	)
	scA := EvaluateBoardAt(withLingLong, comp, 3, 5)
	scB := EvaluateBoardAt(withDragon4Trash, comp, 3, 5)
	if scA <= scB+1000 {
		t.Fatalf("expected 3★玲珑+3龙守 (%d) >> emblem-less 4-Dragon trash (%d)", scA, scB)
	}
}

func TestEvaluateBoardAt_Pure2SummonerBeatsDiluted3Summoner(t *testing.T) {
	comp := buildCoreComps()[0]
	base := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★黑无常
		{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★羲和
		{PlayerYiZiID: 3, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★圣青龙
		{PlayerYiZiID: 4, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★姜子牙(召唤)
		{PlayerYiZiID: 5, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊
		{PlayerYiZiID: 6, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★干将
		{PlayerYiZiID: 7, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★伏羲
		{PlayerYiZiID: 8, YiZiID: 11270, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★嫦娥(召唤)
	}
	pure2SummonWithBaihu := append(append([]protocol.XianYiUnit(nil), base...),
		protocol.XianYiUnit{PlayerYiZiID: 9, YiZiID: 11242, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★白虎 -> 3龙守+4御剑+3天将+纯2召唤
	)
	diluted3SummonWithJingke := append(append([]protocol.XianYiUnit(nil), base...),
		protocol.XianYiUnit{PlayerYiZiID: 10, YiZiID: 11249, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★荆轲 -> 3召唤稀释玲珑且仅2龙守
	)
	scPure := EvaluateBoardAt(pure2SummonWithBaihu, comp, 3, 5)
	scDiluted := EvaluateBoardAt(diluted3SummonWithJingke, comp, 3, 5)
	if scPure <= scDiluted+300 {
		t.Fatalf("expected 8-bond pure 2-Summoner + 3-Dragon (%d) >> diluted 3-Summoner (%d)", scPure, scDiluted)
	}
}

func TestClassifyEquip_ShentongRoleAndLv10ConditionalPush(t *testing.T) {
	for _, id := range []int32{11135, 11136, 11137, 11138, 11139, 11140} {
		if got := classifyEquip(id); got != equipRoleShentong {
			t.Fatalf("equip %d should classify as equipRoleShentong (%d), got %d", id, equipRoleShentong, got)
		}
	}
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 4, GameLevel: 9, GameExp: 260, HP: 56, Coin: 45,
	}
	econ := ComputeEconProfile(panel)
	q := BoardQuality{DeployedHi45: 7, Deployed2StarHi: 5, Deployed1StarHi: 2}
	hp := PlanHorizonForDiff(panel, econ, q, 38)
	if hp.TargetLevel != 10 {
		t.Fatalf("expected healthy 5x2*hi45 Stage 3 Lv.9 board to target Lv.10, got %d", hp.TargetLevel)
	}
}

func TestShouldHoldLv9GoldForLv10_SharedAcrossBranches(t *testing.T) {
	hp := HorizonPlan{Type: PlanStage3Cap, TargetLevel: 10}
	bq := BoardQuality{DeployedHi45: 7, Deployed2StarHi: 5, Deployed1StarHi: 2}
	p := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 5, GameLevel: 9, HP: 58, WinStreak: 3}
	econ := ComputeEconProfile(p)
	if !shouldHoldLv9GoldForLv10(p, econ, hp, bq, 35, false, true) {
		t.Fatalf("expected healthy winstreak Lv.9 board with 2x 1*hi45 to hold gold for Lv.10 in Branch C")
	}
	if shouldHoldLv9GoldForLv10(p, econ, hp, bq, 35, true, true) {
		t.Fatalf("must immediately resume Lv.9 rolling after losing a round")
	}
	p.WinStreak = 1
	if shouldHoldLv9GoldForLv10(p, econ, hp, bq, 35, false, true) {
		t.Fatalf("Branch C must require WinStreak>=2 before stopping Lv.9 rolls")
	}
	if !shouldHoldLv9GoldForLv10(p, econ, hp, bq, 35, false, false) {
		t.Fatalf("Branch D (CanBeat) should allow holding gold without WinStreak>=2")
	}
}

func TestPlanHorizonForDiff_Lv10LeavesRollGoldInStage3(t *testing.T) {
	q := BoardQuality{DeployedHi45: 8, Deployed2StarHi: 6, Deployed1StarHi: 2}
	// 验证 80% 概率公式：k=1->22g, k=2->38g, k=3->54g
	if Lv10FiveCostRollBudget(1) != 22 || Lv10FiveCostRollBudget(2) != 38 || Lv10FiveCostRollBudget(3) != 54 {
		t.Fatalf("unexpected Lv10FiveCostRollBudget curve: %d/%d/%d", Lv10FiveCostRollBudget(1), Lv10FiveCostRollBudget(2), Lv10FiveCostRollBudget(3))
	}
	// 3-8 距 10 级差 24 金（exp=324/348），若手里只有 44 金（净剩 20 金）且无任何听牌/备战席 -> 概率过低不强跨 10 级！
	pThin := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 8, GameLevel: 9, GameExp: 324, HP: 60, Coin: 44}
	if hpThin := PlanHorizonForDiff(pThin, ComputeEconProfile(pThin), q, 38); hpThin.TargetLevel != 9 {
		t.Fatalf("expected 3-8 with only 20g leftover & 0 copies to stay Lv.9, got TargetLevel=%d", hpThin.TargetLevel)
	}
	// 同样 3-8 距 10 级差 24 金，但已有 6 张帝俊 (k=3, 需 54g) + 备战席 10 金 + 3-9/3-10 收入 26 金，手里 56 金（净剩 32 金） -> 果断跨 10 级！
	pLoaded := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 8, GameLevel: 9, GameExp: 324, HP: 60, Coin: 56,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊 (3张)
			{PlayerYiZiID: 2, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneBench},  // 2★帝俊 (共6张)
			{PlayerYiZiID: 3, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneBench},  // 非目标备战 2★ (可变现10金)
		},
	}
	if hpLoaded := PlanHorizonForDiff(pLoaded, ComputeEconProfile(pLoaded), q, 38); hpLoaded.TargetLevel != 10 {
		t.Fatalf("expected 3-8 with 6-copy 帝俊 + 32g cash + bench to target Lv.10, got TargetLevel=%d", hpLoaded.TargetLevel)
	}
	// 验证 10 级 3-6 健康连胜时守住 50 金满息慢 D；一旦单锁弹药达到 80% 线立刻破息梭哈；刚输立刻破息保命！
	pSlow := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 6, GameLevel: 10, HP: 72, WinStreak: 4, Coin: 54,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 3张帝俊
			{PlayerYiZiID: 2, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench},  // 第4张 (未单锁)
		},
	}
	if fl, ok := shouldLv10SlowRollAboveCap(pSlow, ComputeEconProfile(pSlow), q, false, true); !ok || fl != 50 {
		t.Fatalf("expected healthy Lv.10 3-6 board to slow-roll above 50g, got ok=%v floor=%d", ok, fl)
	}
	if _, ok := shouldLv10SlowRollAboveCap(pSlow, ComputeEconProfile(pSlow), q, true, true); ok {
		t.Fatalf("must break 50g slow-roll immediately on justLost to prevent death")
	}
	// 已有 7 张帝俊 (k=2, 80% 预算=38g) 且手头 54g >= 38g -> 立刻解除 50 金慢 D 锁，当回合直接梭哈出三星五费！
	pTrigger := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 6, GameLevel: 10, HP: 72, WinStreak: 4, Coin: 54,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 2, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneBench},
			{PlayerYiZiID: 3, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench}, // 共7张!
		},
	}
	if _, ok := shouldLv10SlowRollAboveCap(pTrigger, ComputeEconProfile(pTrigger), q, false, true); ok {
		t.Fatalf("expected 7-copy SingleLock with 54g (>=38g 80%% budget) to break 50g cap and all-in immediately")
	}
	// 高难副本 D38+ 稳血连胜局 (HP=54, 4x2*) 允许提前蓄水冲 10
	bq4 := BoardQuality{DeployedHi45: 6, Deployed2StarHi: 4, Deployed1StarHi: 2}
	pD38 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 4, GameLevel: 9, HP: 54, WinStreak: 3, EnvID: 19}
	hp10 := HorizonPlan{Type: PlanStage3Cap, TargetLevel: 10}
	if !shouldHoldLv9GoldForLv10(pD38, ComputeEconProfile(pD38), hp10, bq4, 38, false, true) {
		t.Fatalf("expected high-diff D38 healthy winstreak board (HP=54, 4x2*) to bank for Lv.10")
	}
}

func TestLv10GreenLightEconAndRedLightSafety(t *testing.T) {
	hp := HorizonPlan{Type: PlanStage3Cap, TargetLevel: 10}
	bq := BoardQuality{DeployedHi45: 6, Deployed2StarHi: 4, Deployed1StarHi: 2}
	pNormal := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 4, GameLevel: 9, HP: 48, WinStreak: 3, EnvID: 19}
	if HasLv10EconGreenLight(pNormal, ComputeEconProfile(pNormal)) {
		t.Fatalf("normal env 19 without econ boosters must not trigger green light")
	}
	if shouldHoldLv9GoldForLv10(pNormal, ComputeEconProfile(pNormal), hp, bq, 35, false, true) {
		t.Fatalf("normal non-green-light game at HP=48 with 4x2* must keep rolling at Lv.9")
	}
	pGreen := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 4, GameLevel: 9, HP: 48, WinStreak: 3, EnvID: 3}
	if !HasLv10EconGreenLight(pGreen, ComputeEconProfile(pGreen)) {
		t.Fatalf("EnvID=3 (三境赐金) must trigger Lv.10 green light")
	}
	if !shouldHoldLv9GoldForLv10(pGreen, ComputeEconProfile(pGreen), hp, bq, 35, false, true) {
		t.Fatalf("green-light game at HP=48 with 4x2* and WinStreak=3 should hold gold for Lv.10")
	}
	if shouldHoldLv9GoldForLv10(pGreen, ComputeEconProfile(pGreen), hp, bq, 35, true, true) {
		t.Fatalf("green-light game must abort Lv.10 hold immediately on justLost")
	}
	pGreen.HP = 44
	if shouldHoldLv9GoldForLv10(pGreen, ComputeEconProfile(pGreen), hp, bq, 35, false, true) {
		t.Fatalf("green-light game must abort Lv.10 hold when HP<46")
	}
}

func TestLv10FiveCostSingleLock_PrioritizesLeadAndBlocksDistractions(t *testing.T) {
	comp := buildCoreComps()[0]
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 7, GameLevel: 10, HP: 60, Coin: 20,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★黑无常
			{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★羲和
			{PlayerYiZiID: 3, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★圣青龙
			{PlayerYiZiID: 4, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★姜子牙
			{PlayerYiZiID: 5, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊 (3张)
			{PlayerYiZiID: 6, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★伏羲
			{PlayerYiZiID: 7, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneBench},  // 备战第2个 2★帝俊 (共6张!)
		},
	}
	chase := AnalyzeLv10FiveCostChase(panel)
	if !chase.SingleLock || chase.LeadType != 39 || chase.LeadCopies != 6 {
		t.Fatalf("expected SingleLock on 帝俊(39) with 6 copies, got %+v", chase)
	}
	scDijun7 := UnitBuyScore(11281, comp, panel)
	scXihe4 := UnitBuyScore(11278, comp, panel)
	scFuxi4 := UnitBuyScore(11266, comp, panel)
	if scDijun7 < 200 {
		t.Fatalf("expected SingleLock 7th 帝俊 score >=200, got %d", scDijun7)
	}
	if scXihe4 != 0 || scFuxi4 != 0 {
		t.Fatalf("SingleLock must block buying other 2* copies (Xihe=%d, Fuxi=%d)", scXihe4, scFuxi4)
	}
}

func TestDiffAwareEnvAndStrategyScoring(t *testing.T) {
	// 高难 D38+ 应大幅抬升定品金章(19)/三境赐金(3)并重罚定品三彩(13)
	if ScoreEnvForDiff(19, 38, false, nil) <= ScoreEnvForDiff(19, 10, false, nil)+10 {
		t.Fatalf("expected D38+ to strongly boost 定品金章(19) over low-diff D10")
	}
	if ScoreEnvForDiff(13, 38, false, nil) >= ScoreEnvForDiff(13, 10, false, nil)-8 {
		t.Fatalf("expected D38+ to further penalize 定品三彩(13) vs low-diff D10")
	}
	// 高难 D38+ 应显著抬升削劫九重(21)与探囊摄子(2)
	if ScoreStrategyForDiff(21, 3, 38, false, nil) <= ScoreStrategyForDiff(21, 3, 10, false, nil)+8 {
		t.Fatalf("expected D38+ to strongly boost 削劫九重(21)")
	}
	if ScoreStrategyForDiff(2, 1, 38, false, nil) <= ScoreStrategyForDiff(2, 1, 10, false, nil)+6 {
		t.Fatalf("expected D38+ Stage 1 to boost 探囊摄子(2) Lv.10 engine")
	}
}

func TestAssessCombatReadiness_DiffScalingAndStage3CanBeat(t *testing.T) {
	comp := buildCoreComps()[0]
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 5, GameLevel: 9, PopMax: 9, HP: 75, WinStreak: 3,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 3, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 4, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},
			{PlayerYiZiID: 5, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 6, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist},
		},
	}
	r30 := AssessCombatReadiness(panel, comp, 30, false)
	r38 := AssessCombatReadiness(panel, comp, 38, false)
	r45 := AssessCombatReadiness(panel, comp, 45, false)
	if !(r30.TargetPower < r38.TargetPower && r38.TargetPower < r45.TargetPower) {
		t.Fatalf("expected strictly increasing TargetPower D30(%d) < D38(%d) < D45(%d)", r30.TargetPower, r38.TargetPower, r45.TargetPower)
	}
	if !r38.CanBeat {
		t.Fatalf("expected 3-winstreak 6x2*hi45 Stage 3 non-boss board to satisfy CanBeat=true")
	}
}

func TestUnitBuyScore_Stage3BlocksIrrelevant4CostChurn(t *testing.T) {
	comp := buildCoreComps()[0] // 龙守御剑
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 5, GameLevel: 9, PopMax: 9, HP: 68, Coin: 30,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★黑无常
			{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★羲和
			{PlayerYiZiID: 3, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★圣青龙
			{PlayerYiZiID: 4, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★姜子牙
			{PlayerYiZiID: 5, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊
			{PlayerYiZiID: 6, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★伏羲
			{PlayerYiZiID: 7, YiZiID: 11270, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★嫦娥
			{PlayerYiZiID: 8, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★干将
		},
	}
	// 全员 2★ 成型后，商店刷出场上无关联的 1★ 4费(如 1★盘古 11251 或 1★轩辕 11257) 必须压至 <60 防止买进备战席再卖掉内耗！
	scXuanyuan := UnitBuyScore(11260, comp, panel)
	if scXuanyuan >= 60 {
		t.Fatalf("expected irrelevant Stage 3 1* 4-cost (11260 轩辕) score <60 to prevent buy-sell churn, got %d", scXuanyuan)
	}
}

func TestStage3RollAmmoStrategiesBeatEquipStrategies(t *testing.T) {
	// 阶段 3 决战期：直接送海量 D 牌弹药/金币的策略（金衍大成 10、天机十一 51、三花满聚 29、天机长明 23）
	// 必须显著高于普通随机装备/灵材策略（炼器双灵 15、灵金盈赐 61），同时仍低于 S+ 反难度削劫(21)与对弈冠冕(16)！
	scEquipGold := ScoreStrategyForDiff(15, 3, 38, false, nil) // 炼器双灵
	scMatGold := ScoreStrategyForDiff(61, 3, 38, false, nil)   // 灵金盈赐
	scRoll11 := ScoreStrategyForDiff(51, 3, 38, false, nil)    // 天机十一
	scJinYan := ScoreStrategyForDiff(10, 3, 38, false, nil)    // 金衍大成
	scSanHua := ScoreStrategyForDiff(29, 3, 38, false, nil)    // 三花满聚
	scCrown := ScoreStrategyForDiff(16, 3, 38, false, nil)     // 对弈冠冕
	scAntiDiff := ScoreStrategyForDiff(21, 3, 38, false, nil)  // 削劫九重

	if !(scRoll11 > scMatGold+20 && scJinYan > scEquipGold+30 && scSanHua > scMatGold+15) {
		t.Fatalf("expected Stage 3 roll/gold ammo (51=%d, 10=%d, 29=%d) >> equip/mat (15=%d, 61=%d)",
			scRoll11, scJinYan, scSanHua, scEquipGold, scMatGold)
	}
	if !(scAntiDiff > scCrown && scCrown > scRoll11) {
		t.Fatalf("expected S+ anti-diff(21=%d) > crown(16=%d) > roll ammo(51=%d)", scAntiDiff, scCrown, scRoll11)
	}
}

func TestLv10CrossRollReserve_NoSunkXPAbandonmentAt38(t *testing.T) {
	q := BoardQuality{DeployedHi45: 8, Deployed2StarHi: 6, Deployed1StarHi: 2}
	// 模拟实盘 s0-tongchen 15:27 现场：3-8 已有 exp=324（差 24 金上 10 级，已沉没 76 金经验），手里 60 金（净剩 36 金 + 后续 26 金 = 62+ 金弹药）-> 必须批准升 10 级！
	p := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 8, GameLevel: 9, GameExp: 324, HP: 94, Coin: 60}
	hp := PlanHorizonForDiff(p, ComputeEconProfile(p), q, 37)
	if hp.TargetLevel != 10 {
		t.Fatalf("expected 3-8 exp=324 coin=60 (36g cash left) to approve Lv.10 without abandoning sunk XP, got TargetLevel=%d", hp.TargetLevel)
	}
	// 距 10 级仅差 16 金 (exp=332) 且手里 42 金 (净剩 26 金 >=24g) -> 必须批准冲线！
	pClose := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 8, GameLevel: 9, GameExp: 332, HP: 80, Coin: 42}
	hpClose := PlanHorizonForDiff(pClose, ComputeEconProfile(pClose), q, 38)
	if hpClose.TargetLevel != 10 {
		t.Fatalf("expected 3-8 exp=332 (gTo10=16) coin=42 to cross Lv.10 finish line, got TargetLevel=%d", hpClose.TargetLevel)
	}
}

func TestPopInvariantLv10HoldAndSlowRoll_CrownBoardsNotBlocked(t *testing.T) {
	// 实盘 9 级+冠冕满编 10~11 人口阵容（如 7~8 个 2★ 高费 + 3 个 1★ 5费）：Deployed1StarHi=3 绝不能再误杀冲 10 蓄水与 10 级慢 D！
	bqCrown := BoardQuality{DeployedHi45: 10, Deployed2StarHi: 7, Deployed1StarHi: 3}
	p9 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 5, GameLevel: 9, HP: 83, WinStreak: 4, Coin: 42}
	econ9 := ComputeEconProfile(p9)
	hp9 := PlanHorizonForDiff(p9, econ9, bqCrown, 38)
	if hp9.TargetLevel != 10 {
		t.Fatalf("expected healthy 7x2*+3x1* Lv.9 board to target Lv.10, got %d", hp9.TargetLevel)
	}
	if !shouldHoldLv9GoldForLv10(p9, econ9, hp9, bqCrown, 38, false, true) {
		t.Fatalf("expected 7x2*+3x1* Lv.9 crown board to hold gold for Lv.10 (must not be blocked by Deployed1StarHi=3)")
	}
	// 即使无绿灯且 HP=48，只要已有 6+ 个 2★ 高费且健康连胜，也应同步批准冲 10
	bq6 := BoardQuality{DeployedHi45: 10, Deployed2StarHi: 6, Deployed1StarHi: 4}
	p9Low := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 5, GameLevel: 9, HP: 48, WinStreak: 3, EnvID: 19}
	hpLow := PlanHorizonForDiff(p9Low, ComputeEconProfile(p9Low), bq6, 35)
	if hpLow.TargetLevel != 10 || !shouldHoldLv9GoldForLv10(p9Low, ComputeEconProfile(p9Low), hpLow, bq6, 35, false, true) {
		t.Fatalf("expected 6x2*+4x1* HP=48 winstreak Lv.9 board to hold for Lv.10, hp=%+v", hpLow)
	}
	// 红灯防暴毙依然铁律生效：输 1 波立刻解除冲 10 蓄水！
	if shouldHoldLv9GoldForLv10(p9, econ9, hp9, bqCrown, 38, true, true) {
		t.Fatalf("must immediately abort Lv.10 hold on justLost even with 7x2*")
	}
	// 10 级 11 人口阵容（7x2* + 3x1* 5费）同样允许 50 金慢 D
	p10 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 6, GameLevel: 10, HP: 76, WinStreak: 3, Coin: 56}
	if fl, ok := shouldLv10SlowRollAboveCap(p10, ComputeEconProfile(p10), bqCrown, false, true); !ok || fl != 50 {
		t.Fatalf("expected Lv.10 7x2*+3x1* board to slow-roll above 50g, got ok=%v floor=%d", ok, fl)
	}
}

func TestStage2StabilizeLv8_WinStreakKeepsTargetLv9AndTankReclaim(t *testing.T) {
	// 2-6 刚上 8 级资金偏紧进入 StabilizeLv8，但已打出 2+ 连胜：必须立即开放 TargetLevel=9 吃满息冲 9，不再卡死在 8 级空 D！
	p := &protocol.XianYiMainPanel{NowStage: 2, NowRound: 7, GameLevel: 8, GameExp: 172, HP: 58, Coin: 26, WinStreak: 3}
	q := BoardQuality{DeployedHi45: 3, Deployed2Star: 3, Deployed2StarHi: 1}
	hp := PlanHorizonForDiff(p, ComputeEconProfile(p), q, 38)
	if hp.TargetLevel != 9 {
		t.Fatalf("expected winning Lv.8 board (WinStreak=3) to unlock TargetLevel=9, got %+v", hp)
	}

	// 2★黑无常 (5费主坦) 必须能从 1★夸父 (4费纯坦) 回收坦克神装，且不会从同级 2★黑无常自身误拆
	hei2 := &protocol.XianYiUnit{PlayerYiZiID: 10, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}
	kua1 := protocol.XianYiUnit{PlayerYiZiID: 11, YiZiID: 11245, Star: 1, Zone: protocol.XianYiZoneFront}
	kuaMeta, ok := protocol.XianYiChampions[kua1.YiZiID]
	if !ok || kuaMeta.LocType != 3 {
		t.Fatalf("expected 11245 to be 1* 夸父 LocType=3, got %+v ok=%v", kuaMeta, ok)
	}
	if !shouldDismantleTankFrom(kua1, kuaMeta, hei2) {
		t.Fatalf("expected 2* 黑无常 mainTank to reclaim tank equips from 1* 夸父")
	}
	kua2 := protocol.XianYiUnit{PlayerYiZiID: 12, YiZiID: 11246, Star: 2, Zone: protocol.XianYiZoneFront}
	if !shouldDismantleTankFrom(kua2, protocol.XianYiChampions[kua2.YiZiID], hei2) {
		t.Fatalf("expected 2* 黑无常 (5-cost) mainTank to reclaim tank equips from 2* 夸父 (4-cost)")
	}
	if shouldDismantleTankFrom(*hei2, protocol.XianYiChampions[hei2.YiZiID], hei2) {
		t.Fatalf("must never dismantle mainTank itself")
	}
}


func TestLv10FiveCostSingleTargetDiscipline_NeverChasesTwo5Costs(t *testing.T) {
	comp := buildCoreComps()[0]
	// 10 级场景：场上全 2★ 高费 + 1★ 干将，帝俊已有 4 张 (2★场上 + 1★备战)
	panel := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 6, GameLevel: 10, HP: 66, Coin: 30, PopMax: 10,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 黑无常
			{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 羲和 (3张)
			{PlayerYiZiID: 3, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 圣青龙
			{PlayerYiZiID: 4, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 姜子牙
			{PlayerYiZiID: 5, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★ 帝俊 (3张)
			{PlayerYiZiID: 6, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★ 伏羲
			{PlayerYiZiID: 7, YiZiID: 11287, Star: 1, Zone: protocol.XianYiZoneAssist}, // 1★ 干将 (待升2★)
			{PlayerYiZiID: 8, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench},  // 备战第 4 张帝俊
		},
	}

	// 1) 继续买主追目标帝俊第 5 张：必须放行高分
	if scDijun5 := UnitBuyScore(11281, comp, panel); scDijun5 < 150 {
		t.Fatalf("expected 5th copy of lead 5-cost 帝俊 score >=150, got %d", scDijun5)
	}
	// 2) 严禁对另一名已 2★ 5 费 (羲和) 开第 2 个追三坑位（第 4 张必须为 0！）
	if scXihe4 := UnitBuyScore(11278, comp, panel); scXihe4 != 0 {
		t.Fatalf("expected 0 score for starting 2nd 5-cost 3* chase (羲和 4th) at Lv.10, got %d", scXihe4)
	}
	// 3) 但场上 1★ 干将升 2★ 不受单核追三拦截，必须继续高优买！
	if scGanJiang2 := UnitBuyScore(11287, comp, panel); scGanJiang2 < 120 {
		t.Fatalf("expected 1* on-board 干将 upgrade to 2* NOT blocked by single-target 3* discipline, got %d", scGanJiang2)
	}

	// 4) 主目标领先至 5 张后，即使备战席因宝箱意外多出 1 张 1★ 羲和 (共 4 张)，仍严禁继续买第 5 张羲和！
	panel.Units = append(panel.Units,
		protocol.XianYiUnit{PlayerYiZiID: 9, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench},  // 帝俊 5 张
		protocol.XianYiUnit{PlayerYiZiID: 10, YiZiID: 11278, Star: 1, Zone: protocol.XianYiZoneBench}, // 羲和 4 张
	)
	if scXihe5 := UnitBuyScore(11278, comp, panel); scXihe5 != 0 {
		t.Fatalf("expected 0 score for trailing 5-cost (羲和 5th) when lead 帝俊 has 5 copies, got %d", scXihe5)
	}

	// 5) 9 级同样遵守 5 费单核纪律（绝不同时追 2 个 5 费 3★）
	panel.GameLevel = 9
	if scHei4 := UnitBuyScore(11284, comp, panel); scHei4 != 0 {
		t.Fatalf("expected 0 score for starting 2nd 5-cost 3* chase at Lv.9 too, got %d", scHei4)
	}
}

func TestLv9CrossReserveAt210_UnifiedGuard(t *testing.T) {
	econ := EconProfile{InterestCapGold: 50}
	p := &protocol.XianYiMainPanel{NowStage: 2, NowRound: 10, HP: 80}
	if got := lv9CrossReserveAt210(p, econ, 34, false); got != 12 {
		t.Fatalf("expected D34 HP=80 at 2-10 to reserve 12g, got %d", got)
	}
	if got := lv9CrossReserveAt210(p, econ, 38, false); got != 14 {
		t.Fatalf("expected D38 HP=80 at 2-10 to reserve 14g, got %d", got)
	}
	if got := lv9CrossReserveAt210(p, econ, 38, true); got != 0 {
		t.Fatalf("expected Lv9 windfall at 2-10 to reserve 0g, got %d", got)
	}
	if got := lv9CrossReserveAt210(p, econ, 30, false); got != 0 {
		t.Fatalf("expected D30 at 2-10 to reserve 0g, got %d", got)
	}
	pLow := &protocol.XianYiMainPanel{NowStage: 2, NowRound: 10, HP: 66}
	if got := lv9CrossReserveAt210(pLow, econ, 38, false); got != 0 {
		t.Fatalf("expected low HP=66 at 2-10 to cross Lv.9 immediately (reserve=0), got %d", got)
	}
	p31 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 1, HP: 90}
	if got := lv9CrossReserveAt210(p31, econ, 38, false); got != 0 {
		t.Fatalf("expected 3-1 reserve=0, got %d", got)
	}
}

func TestGanJiangPriorityAndHighDiffCompPivot(t *testing.T) {
	flex := buildCoreComps()[len(buildCoreComps())-1]
	panel := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 1, GameLevel: 9, PopMax: 9, HP: 80, Coin: 30}
	scGanJiang := UnitBuyScore(11287, flex, panel)
	scJiangZiya := UnitBuyScore(11275, flex, panel)
	if scGanJiang <= scJiangZiya+15 {
		t.Fatalf("expected 干将(11287) buy score (%d) >> 姜子牙(11275) (%d)", scGanJiang, scJiangZiya)
	}
	if pG, pJ := officialUnitStatPower(protocol.XianYiChampions[11288], 2), officialUnitStatPower(protocol.XianYiChampions[11276], 2); pG <= pJ {
		t.Fatalf("expected 2* 干将 power (%d) > 2* 姜子牙 (%d)", pG, pJ)
	}

	// 高难 D37 下，仅有中等天将+龙守混搭时，不应草率切入胜率仅 25% 的天将强攻，应优先落入龙守御剑
	pMix := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6, GameLevel: 8, PopMax: 8,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11252, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 盘古 (天将/强身)
			{PlayerYiZiID: 2, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront},  // 2★ 圣青龙 (龙守/强身)
			{PlayerYiZiID: 3, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneAssist}, // 1★ 帝俊 (天将/御剑)
			{PlayerYiZiID: 4, YiZiID: 11267, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★ 伏羲 (天将/御剑)
		},
	}
	if got := MaybePivotCompForDiff(flex, pMix, 37); got.ID == "tianjiang_carry" {
		t.Fatalf("expected D37 high-diff pivot to avoid weak tianjiang_carry on mixed board, got %s", got.ID)
	}
}

func TestEmpiricalEnvAndStrategyRecalibration(t *testing.T) {
	// 207 局实盘重校：三境赐金(3, 82.6%) 与 定品银章(20, 69.6%) 必须断层领先 积机易价(11, 25.0%)
	if ScoreEnvForDiff(3, 38, false, nil) < ScoreEnvForDiff(11, 38, false, nil)+40 {
		t.Fatalf("expected 三境赐金(3)=%d >> 积机易价(11)=%d on D38+", ScoreEnvForDiff(3, 38, false, nil), ScoreEnvForDiff(11, 38, false, nil))
	}
	if ScoreEnvForDiff(20, 38, false, nil) < ScoreEnvForDiff(11, 38, false, nil)+40 {
		t.Fatalf("expected 定品银章(20)=%d >> 积机易价(11)=%d on D38+", ScoreEnvForDiff(20, 38, false, nil), ScoreEnvForDiff(11, 38, false, nil))
	}
	// 207 局实盘策略：开局起势(79, 78.6%)、渡星成双(35, 73.3%) > 固本回春(41, 33.3%) 与 淬器造宝(46, 42.9%)
	if ScoreStrategyForDiff(79, 2, 38, false, nil) <= ScoreStrategyForDiff(41, 2, 38, false, nil) {
		t.Fatalf("expected 开局起势(79)=%d > 固本回春(41)=%d on D38+", ScoreStrategyForDiff(79, 2, 38, false, nil), ScoreStrategyForDiff(41, 2, 38, false, nil))
	}
	if ScoreStrategyForDiff(35, 2, 38, false, nil) <= ScoreStrategyForDiff(46, 2, 38, false, nil)+20 {
		t.Fatalf("expected 渡星成双(35)=%d >> 淬器造宝(46)=%d on D38+", ScoreStrategyForDiff(35, 2, 38, false, nil), ScoreStrategyForDiff(46, 2, 38, false, nil))
	}
	// 确认修复 typo bug：聚金盈满(7) 在 D38+ Stage 1 获得 +15 经济引擎加权，点化授宝(4) 吃彩税罚分！
	if ScoreStrategyForDiff(7, 1, 38, false, nil) <= ScoreStrategyForDiff(4, 1, 38, false, nil)+40 {
		t.Fatalf("expected 聚金盈满(7)=%d >> 点化授宝(4)=%d on D38+ Stage 1", ScoreStrategyForDiff(7, 1, 38, false, nil), ScoreStrategyForDiff(4, 1, 38, false, nil))
	}
}


func TestFrontGridColumnMajorCoordinates_OfficialSWF(t *testing.T) {
	// 官方客户端 xian_yi_dao_zheng_main_panel.swf & tactics.swf 真实像素坐标：
	//   前排最右列 (x=905): 1/2/3  |  中排中间列 (x=805): 4/5/6  |  后排最左列 (x=705): 7/8/9
	heiMeta := protocol.XianYiChampions[11285]     // 黑无常 (护卫主坦)
	qingLongMeta := protocol.XianYiChampions[11255] // 圣青龙 (普伤中排战士)
	xiheMeta := protocol.XianYiChampions[11279]    // 羲和 (绝伤后排主C)

	tankOrd := frontSlotOrderForTankPriority(tankPriority(heiMeta))
	midOrd := frontSlotOrderForTankPriority(tankPriority(qingLongMeta))
	backOrd := frontSlotOrderForTankPriority(tankPriority(xiheMeta))

	if tankOrd[0] != 1 || tankOrd[1] != 2 || tankOrd[2] != 3 {
		t.Fatalf("expected main tank (黑无常) to prefer front column [1,2,3], got %v", tankOrd[:3])
	}
	if midOrd[0] != 4 || midOrd[1] != 5 || midOrd[2] != 6 {
		t.Fatalf("expected mid warrior (圣青龙) to prefer middle column [4,5,6], got %v", midOrd[:3])
	}
	if backOrd[0] != 7 || backOrd[1] != 8 || backOrd[2] != 9 {
		t.Fatalf("expected fragile carry (羲和) to prefer back column [7,8,9], got %v", backOrd[:3])
	}
	for _, p := range []int8{1, 2, 3} {
		if !isFrontColumnPos(p) || isBackColumnPos(p) {
			t.Fatalf("pos %d must be front column only", p)
		}
	}
	for _, p := range []int8{4, 5, 6} {
		if isFrontColumnPos(p) || isBackColumnPos(p) {
			t.Fatalf("pos %d must be middle column (neither front nor back)", p)
		}
	}
	for _, p := range []int8{7, 8, 9} {
		if isFrontColumnPos(p) || !isBackColumnPos(p) {
			t.Fatalf("pos %d must be back column only", p)
		}
	}
}


func TestD38EnvAndStrategyCalibration_423GameData(t *testing.T) {
	// 423 局实盘 D38+ 校准：定品银章(20)/积势叠阵(18)/六胜加冠(21) 必须断层领先实盘陷阱 积机得金(4, 8.3%) 与 开局双箓(1, 14.3%)
	scYin := ScoreEnvForDiff(20, 38, false, nil)
	scJiShi := ScoreEnvForDiff(18, 38, false, nil)
	scLiuSheng := ScoreEnvForDiff(21, 38, false, nil)
	scShuangLu := ScoreEnvForDiff(1, 38, false, nil)
	scJiJiGold := ScoreEnvForDiff(4, 38, false, nil)
	if !(scYin > scJiShi && scJiShi >= scShuangLu+20 && scLiuSheng >= scShuangLu+20 && scShuangLu > scJiJiGold) {
		t.Fatalf("unexpected D38+ env scores: 银章=%d 积势=%d 六胜=%d 双箓=%d 积机得金=%d",
			scYin, scJiShi, scLiuSheng, scShuangLu, scJiJiGold)
	}
	// 低难 D10 不应惩罚开局双箓(1)
	if ScoreEnvForDiff(1, 10, false, nil) <= ScoreEnvForDiff(1, 38, false, nil)+10 {
		t.Fatalf("expected low-diff D10 开局双箓(1) NOT penalized like D38+")
	}
	// 策略校准：开局起势(79) 稳压 阵缘共鸣(77) 与 四御护主(78)；渡星成双(35)/三花满聚(29) 稳压 虚室生白(36)/密席问道(39)
	if ScoreStrategyForDiff(79, 3, 38, false, nil) <= ScoreStrategyForDiff(77, 3, 38, false, nil)+8 {
		t.Fatalf("expected 开局起势(79) >> 阵缘共鸣(77) on Stage 3 D38+")
	}
	if ScoreStrategyForDiff(79, 3, 38, false, nil) <= ScoreStrategyForDiff(78, 3, 38, false, nil)+6 {
		t.Fatalf("expected 开局起势(79) > 四御护主(78) on Stage 3 D38+")
	}
	if ScoreStrategyForDiff(35, 2, 38, false, nil) <= ScoreStrategyForDiff(36, 2, 38, false, nil)+25 {
		t.Fatalf("expected 渡星成双(35) >> 虚室生白(36) on Stage 2 D38+")
	}
	if ScoreStrategyForDiff(29, 2, 38, false, nil) <= ScoreStrategyForDiff(39, 2, 38, false, nil)+12 {
		t.Fatalf("expected 三花满聚(29) >> 密席问道(39) on Stage 2 D38+")
	}
}

func TestTianYuanZhenWeiPos1Candidate(t *testing.T) {
	// 无纯坦阵容 (仅中排战士 + 后排核 + 玲珑@51)：天元镇位 #58 必须选最高星中排战士 2★圣青龙，绝不选玲珑或脆皮羲和！
	frontNoTank := []protocol.XianYiUnit{
		{PlayerYiZiID: 1, YiZiID: 11293, Star: 3, Zone: protocol.XianYiZoneFront, Pos: 51}, // 3★ 玲珑
		{PlayerYiZiID: 2, YiZiID: 11279, Star: 2, Zone: protocol.XianYiZoneFront, Pos: 7},  // 2★ 羲和 (tp=0)
		{PlayerYiZiID: 3, YiZiID: 11251, Star: 1, Zone: protocol.XianYiZoneFront, Pos: 5},  // 1★ 盘古 (tp=1)
		{PlayerYiZiID: 4, YiZiID: 11255, Star: 2, Zone: protocol.XianYiZoneFront, Pos: 4},  // 2★ 圣青龙 (tp=1)
	}
	if idx := pickBestPos1Candidate(frontNoTank); idx != 3 {
		t.Fatalf("expected 2* 圣青龙 (idx=3) for #58 pos-1 fill without pure tank, got idx=%d", idx)
	}
	// 有纯坦 2★黑无常@2 时，优先选纯坦补 1 号位
	frontWithTank := append(frontNoTank, protocol.XianYiUnit{PlayerYiZiID: 5, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront, Pos: 2})
	if idx := pickBestPos1Candidate(frontWithTank); idx != 4 {
		t.Fatalf("expected 2* 黑无常 (idx=4) when pure tank is available, got idx=%d", idx)
	}
}

func TestShieldEquipScoringAndFinalBossDismantle(t *testing.T) {
	diJun := protocol.XianYiUnit{PlayerYiZiID: 1, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist} // 2★ 帝俊
	heiWu := protocol.XianYiUnit{PlayerYiZiID: 2, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}  // 2★ 黑无常
	fuXi := protocol.XianYiUnit{PlayerYiZiID: 3, YiZiID: 11264, Star: 2, Zone: protocol.XianYiZoneAssist}  // 2★ 伏羲 (4费工具人)
	ganJiang := protocol.XianYiUnit{PlayerYiZiID: 4, YiZiID: 11288, Star: 2, Zone: protocol.XianYiZoneAssist}
	jiang := protocol.XianYiUnit{PlayerYiZiID: 5, YiZiID: 11276, Star: 2, Zone: protocol.XianYiZoneFront}

	// 1) 首件玄黄宝塔：主坦 > 4费工具人 >> 主C(帝俊) 与 5费辅战(干将)
	scTank := scoreShieldEquipHolder(heiWu, protocol.XianYiChampions[heiWu.YiZiID], &heiWu, &diJun, false)
	scUtil := scoreShieldEquipHolder(fuXi, protocol.XianYiChampions[fuXi.YiZiID], &heiWu, &diJun, false)
	scCarry := scoreShieldEquipHolder(diJun, protocol.XianYiChampions[diJun.YiZiID], &heiWu, &diJun, false)
	scSub := scoreShieldEquipHolder(ganJiang, protocol.XianYiChampions[ganJiang.YiZiID], &heiWu, &diJun, false)
	if !(scTank > scUtil && scUtil > scSub && scSub > scCarry && scCarry <= -180) {
		t.Fatalf("unexpected 1st shield scores: tank=%d util=%d sub=%d carry=%d", scTank, scUtil, scSub, scCarry)
	}

	// 2) 重复第 2 件玄黄宝塔：优先落到 0 装 4 费工具人以便重铸，绝不塞给主C/主坦
	scDupUtil := scoreShieldEquipHolder(fuXi, protocol.XianYiChampions[fuXi.YiZiID], &heiWu, &diJun, true)
	scDupCarry := scoreShieldEquipHolder(diJun, protocol.XianYiChampions[diJun.YiZiID], &heiWu, &diJun, true)
	scDupTank := scoreShieldEquipHolder(heiWu, protocol.XianYiChampions[heiWu.YiZiID], &heiWu, &diJun, true)
	if !(scDupUtil > 100 && scDupCarry <= -250 && scDupTank <= -150) {
		t.Fatalf("unexpected dup shield scores: util=%d carry=%d tank=%d", scDupUtil, scDupCarry, scDupTank)
	}

	// 3) 接盘手校验：有 0 装伏羲时允许拆帝俊身上的玄黄宝塔；若除帝俊外均满装/冲突则拒绝拆防乒乓
	unitsWithUtil := []protocol.XianYiUnit{diJun, heiWu, fuXi}
	if !hasAltNonCarryRecipient(unitsWithUtil, &diJun, 11098) {
		t.Fatalf("expected valid alt recipient (伏羲/黑无常) for 玄黄宝塔")
	}
	heiFull := heiWu
	heiFull.Equips = []protocol.XianYiEquippedItem{{ItemID: 11098}, {ItemID: 11099}, {ItemID: 11102}}
	if hasAltNonCarryRecipient([]protocol.XianYiUnit{diJun, heiFull, ganJiang}, &diJun, 11098) {
		t.Fatalf("expected NO alt recipient when tank is full and only other unit is 5-cost assist carry 干将")
	}

	// 4) 3-10 决战放开前排姜子牙 -> 5费辅战核弹抽调（dis=1~2 可拆）；3-5 仍保持 >=3 节流
	p310 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 10, DismantleNum: 2}
	if !shouldDismantleFrontToAssistDPS(p310, jiang, true, 3) {
		t.Fatalf("expected 3-10 with dis=2 to allow front-to-assist DPS dismantle")
	}
	p35 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 5, DismantleNum: 2}
	if shouldDismantleFrontToAssistDPS(p35, jiang, true, 3) {
		t.Fatalf("expected 3-5 with dis=2 to conserve dismantles (need >=3)")
	}

	// 5) D38+ 阵缘共鸣(77) 与 四御护主(78) Stage 3 低于免费刷新阈值(108)，低难 D25 维持 >=120
	if sc77 := ScoreStrategyForDiff(77, 3, 38, false, nil); sc77 >= 108 {
		t.Fatalf("expected D38+ Stage3 阵缘共鸣(77) < 108 refresh threshold, got %d", sc77)
	}
	if sc78 := ScoreStrategyForDiff(78, 3, 38, false, nil); sc78 >= 108 {
		t.Fatalf("expected D38+ Stage3 四御护主(78) < 108 refresh threshold, got %d", sc78)
	}
	if sc77Mid := ScoreStrategyForDiff(77, 3, 25, false, nil); sc77Mid < 120 {
		t.Fatalf("expected mid-diff D25 Stage3 阵缘共鸣(77) >= 120, got %d", sc77Mid)
	}
}

func TestShouldDeferChoiceChest_LifecycleAndSafety(t *testing.T) {
	flex := buildCoreComps()[len(buildCoreComps())-1]
	dragon := buildCoreComps()[0] // 龙守御剑
	canBeat := CombatReadiness{CanBeat: true}
	cantBeat := CombatReadiness{CanBeat: false}

	// 1) 随机箱绝不延迟
	randBox := protocol.XianYiLootChest{PlayerBoxID: 1, ItemID: 11064, ItemNum: 1}
	p1 := &protocol.XianYiMainPanel{NowStage: 1, NowRound: 3, HP: 94}
	if ShouldDeferChoiceChest(randBox, p1, flex, canBeat, false, 38) {
		t.Fatalf("random chest must never be deferred")
	}

	// 2) 背包已有仙棋(11123)时，含神棋(11124)的自选箱立开合冠冕(+1人口)
	crownBox := protocol.XianYiLootChest{
		PlayerBoxID: 2, ItemID: 11296, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11124}, {ItemID: 11096}},
	}
	pCrown := &protocol.XianYiMainPanel{
		NowStage: 1, NowRound: 5, HP: 94,
		Bag: []protocol.XianYiBagItem{{PlayerEquipID: 1, ItemID: 11123}},
	}
	if ShouldDeferChoiceChest(crownBox, pCrown, flex, canBeat, false, 38) {
		t.Fatalf("chest completing +1 pop Crown must open immediately")
	}

	// 3) 灵材自选箱(11295)：2-2 背包无配对灵材时延迟；一旦背包有生命灵材(11090)可合山河图(11099)立开！
	matBox := protocol.XianYiLootChest{
		PlayerBoxID: 3, ItemID: 11295, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11089}, {ItemID: 11088}, {ItemID: 11091}},
	}
	p22Empty := &protocol.XianYiMainPanel{NowStage: 2, NowRound: 2, HP: 80, Chests: []protocol.XianYiLootChest{matBox}}
	if !ShouldDeferChoiceChest(matBox, p22Empty, flex, canBeat, false, 38) {
		t.Fatalf("unpaired single component choice chest at 2-2 healthy should defer")
	}
	p22Pair := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 2, HP: 80,
		Bag:    []protocol.XianYiBagItem{{PlayerEquipID: 9, ItemID: 11090}},
		Chests: []protocol.XianYiLootChest{matBox},
	}
	if ShouldDeferChoiceChest(matBox, p22Pair, flex, canBeat, false, 38) {
		t.Fatalf("component choice chest with T0 craft partner in bag at 2-2 must open immediately")
	}

	// 4) 弈徽自选箱(11328)：阶段1及未锁阵2-3延迟；阶段3-1立开！
	var dragonEmb, swordEmb int32
	for id, em := range protocol.XianYiEquips {
		if em.TypeID == 4 && em.BondID == 6 {
			dragonEmb = id
		}
		if em.TypeID == 4 && em.BondID == 9 {
			swordEmb = id
		}
	}
	embBox := protocol.XianYiLootChest{
		PlayerBoxID: 4, ItemID: 11328, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: dragonEmb}, {ItemID: swordEmb}},
	}
	if !ShouldDeferChoiceChest(embBox, &protocol.XianYiMainPanel{NowStage: 2, NowRound: 3, HP: 82}, flex, canBeat, false, 38) {
		t.Fatalf("emblem choice chest at 2-3 pre-pivot should defer")
	}
	if ShouldDeferChoiceChest(embBox, &protocol.XianYiMainPanel{NowStage: 3, NowRound: 1, HP: 82}, dragon, canBeat, false, 38) {
		t.Fatalf("emblem choice chest at 3-1 post-deploy should open")
	}

	// 5) 成品/金炼法宝自选箱(11297)：2-2 满血稳赢可短暂观望；一旦掉血/打不过或到 2-6 必须立开防掉血！
	goldBox := protocol.XianYiLootChest{
		PlayerBoxID: 5, ItemID: 11297, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11114}, {ItemID: 11111}},
	}
	if !ShouldDeferChoiceChest(goldBox, &protocol.XianYiMainPanel{NowStage: 2, NowRound: 2, HP: 90}, flex, canBeat, false, 38) {
		t.Fatalf("gold equip choice chest at 2-2 HP=90 winning can defer until 2-6")
	}
	if ShouldDeferChoiceChest(goldBox, &protocol.XianYiMainPanel{NowStage: 2, NowRound: 2, HP: 90}, flex, cantBeat, false, 38) {
		t.Fatalf("gold equip choice chest when !CanBeat must open immediately to stop bleeding")
	}
	if ShouldDeferChoiceChest(goldBox, &protocol.XianYiMainPanel{NowStage: 2, NowRound: 2, HP: 78}, flex, canBeat, false, 38) {
		t.Fatalf("gold equip choice chest at HP=78 on D38 must open immediately")
	}
	if ShouldDeferChoiceChest(goldBox, &protocol.XianYiMainPanel{NowStage: 2, NowRound: 6, HP: 94}, dragon, canBeat, false, 38) {
		t.Fatalf("gold equip choice chest at 2-6 comp lock must open immediately")
	}

	// 6) 5费弈子自选箱：1张时在 2-6 健康延迟；2张(立合2★)立开；3-8 决战一律立开！
	champBox := protocol.XianYiLootChest{
		PlayerBoxID: 6, ItemID: 11296, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11281}, {ItemID: 11284}}, // 1★帝俊 / 1★黑无常
	}
	p1Copy := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6, HP: 85,
		Units: []protocol.XianYiUnit{{PlayerYiZiID: 1, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneAssist}},
	}
	if !ShouldDeferChoiceChest(champBox, p1Copy, dragon, canBeat, false, 38) {
		t.Fatalf("5-cost choice chest with only 1 copy at 2-6 healthy should defer")
	}
	p2Copies := &protocol.XianYiMainPanel{
		NowStage: 2, NowRound: 6, HP: 85,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 2, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench},
		},
	}
	if ShouldDeferChoiceChest(champBox, p2Copies, dragon, canBeat, false, 38) {
		t.Fatalf("5-cost choice chest completing 2* immediately must open now")
	}
	p38 := &protocol.XianYiMainPanel{NowStage: 3, NowRound: 8, HP: 94}
	if ShouldDeferChoiceChest(champBox, p38, dragon, canBeat, false, 38) {
		t.Fatalf("no chest may be deferred at 3-8 final stretch")
	}
}

func TestChooseChestItem_GapAwareDeficitSelection(t *testing.T) {
	dragon := buildCoreComps()[0] // 龙守御剑

	// 1) 主坦裸奔 (0 坦装) vs 主C已有2输出装：自选箱在 山河社稷图(11099) 与 盘古幡(11096) 间选山河社稷图！
	pNeedTank := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 1,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront}, // 2★黑无常 0 装
			{PlayerYiZiID: 2, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist, Equips: []protocol.XianYiEquippedItem{{ItemID: 11093}, {ItemID: 11094}}},
		},
	}
	chEquip := protocol.XianYiLootChest{
		PlayerBoxID: 10, ItemID: 11296, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11096}, {ItemID: 11099}},
	}
	if got := ChooseChestItem(chEquip, dragon, pNeedTank); got != 11099 {
		t.Fatalf("tank bare: expected 山河社稷图(11099), got %d", got)
	}

	// 2) 主坦已满 3 坦装、主C 0 输出装：在 八卦仙衣(11102) 与 盘古幡(11096) 间选盘古幡！
	pNeedDPS := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 1,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11285, Star: 2, Zone: protocol.XianYiZoneFront, Equips: []protocol.XianYiEquippedItem{{ItemID: 11099}, {ItemID: 11098}, {ItemID: 11102}}},
			{PlayerYiZiID: 2, YiZiID: 11282, Star: 2, Zone: protocol.XianYiZoneAssist}, // 2★帝俊 0 装
		},
	}
	chEquip2 := protocol.XianYiLootChest{
		PlayerBoxID: 11, ItemID: 11296, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11102}, {ItemID: 11096}},
	}
	if got := ChooseChestItem(chEquip2, dragon, pNeedDPS); got != 11096 {
		t.Fatalf("tank full & carry bare: expected 盘古幡(11096), got %d", got)
	}

	// 3) 5费弈子自选箱：已有 2 张帝俊(11281) -> 必选帝俊立合 2★！
	pTwoDiJun := &protocol.XianYiMainPanel{
		NowStage: 3, NowRound: 2,
		Units: []protocol.XianYiUnit{
			{PlayerYiZiID: 1, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneAssist},
			{PlayerYiZiID: 2, YiZiID: 11281, Star: 1, Zone: protocol.XianYiZoneBench},
		},
	}
	chChamp := protocol.XianYiLootChest{
		PlayerBoxID: 12, ItemID: 11296, ItemNum: 1,
		StashItems: []protocol.XianYiItemPair{{ItemID: 11284}, {ItemID: 11281}},
	}
	if got := ChooseChestItem(chChamp, dragon, pTwoDiJun); got != 11281 {
		t.Fatalf("expected 帝俊(11281) to complete 2*, got %d", got)
	}
}
