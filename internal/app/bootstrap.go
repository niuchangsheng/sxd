package app

import (
	"strings"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/qa"
	"sxd-pie-ng/internal/routines"
	"sxd-pie-ng/internal/routines/daily"
	"sxd-pie-ng/internal/routines/pvp"
	"sxd-pie-ng/internal/routines/dungeon"
	"sxd-pie-ng/internal/routines/farming"
	"sxd-pie-ng/internal/routines/minigame"
	"sxd-pie-ng/internal/routines/social"
)

// BuildRoutineEnabledMap 将预设与显式开关合并为玩法启用矩阵。
// dungeon 与 dungeon_sweep 互为兼容别名。
func BuildRoutineEnabledMap(sc config.SchedulerConfig) map[string]bool {
	enabled := make(map[string]bool)
	if strings.EqualFold(sc.Preset, "all") {
		for _, d := range routines.GetAllDefinitions() {
			enabled[d.ID] = true
		}
	}
	for k, v := range sc.Routines {
		enabled[k] = v
		switch k {
		case "dungeon":
			if _, explicit := sc.Routines["dungeon_sweep"]; !explicit {
				enabled["dungeon_sweep"] = v
			}
		case "dungeon_sweep":
			if _, explicit := sc.Routines["dungeon"]; !explicit {
				enabled["dungeon"] = v
			}
		}
	}
	return enabled
}

// ApplyCanaryPolicy 把灰度玩法限制在 role.canary=true 的角色上。
// 非灰度角色即使全局开启，也会强制关闭 canary_routines 中列出的玩法，
// 避免新实现首次上线影响存量业务。canary_routines 为空时不做限制。
func ApplyCanaryPolicy(enabled map[string]bool, canaryRoutines []string, roleCanary bool) {
	if roleCanary || len(canaryRoutines) == 0 {
		return
	}
	for _, id := range canaryRoutines {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		enabled[id] = false
	}
}

// NewRegistryFactory 根据区服生效配置构建独立玩法工厂。
// 同一区服的多个角色可以共享同一个工厂 (工厂在装配完成后只读)。
func NewRegistryFactory(
	sc config.SchedulerConfig,
	qaEngine qa.Engine,
	dictRepo dictionary.Repository,
) *routines.RegistryFactory {
	factory := routines.NewRegistryFactory(qaEngine, dictRepo)

	// 1. 副本推图与扫荡配置
	dCfg := dungeon.DefaultSweepConfig()
	hasSubDungeon := sc.Dungeon.QuestCycle.Enabled ||
		sc.Dungeon.QuestCycle.AutoReplenishStamina ||
		sc.Dungeon.QuestCycle.MaxReplenishStamina > 0 ||
		sc.Dungeon.QuestCycle.MaxReplenishTimes > 0 ||
		sc.Dungeon.Sweep.Enabled ||
		sc.Dungeon.Sweep.GlobalElite ||
		sc.Dungeon.Sweep.SellSweptItems ||
		sc.Dungeon.Sweep.AutoSellSweptItems ||
		sc.Dungeon.SellSweptItems ||
		sc.Dungeon.AutoSellSweptItems ||
		len(sc.Dungeon.Sweep.Pipeline) > 0
	if hasSubDungeon {
		dCfg.QuestCycle.Enabled = sc.Dungeon.QuestCycle.Enabled
		dCfg.QuestCycle.AutoReplenishStamina = sc.Dungeon.QuestCycle.AutoReplenishStamina
		dCfg.QuestCycle.MaxReplenishStamina = sc.Dungeon.QuestCycle.MaxReplenishStamina
		dCfg.QuestCycle.MaxReplenishTimes = sc.Dungeon.QuestCycle.MaxReplenishTimes
	} else {
		dCfg.QuestCycle.AutoReplenishStamina = sc.Dungeon.AutoReplenishStamina
		dCfg.QuestCycle.MaxReplenishStamina = sc.Dungeon.MaxReplenishStamina
		dCfg.QuestCycle.MaxReplenishTimes = sc.Dungeon.MaxReplenishTimes
	}
	if hasSubDungeon {
		dCfg.Sweep.Enabled = sc.Dungeon.Sweep.Enabled
		dCfg.Sweep.Pipeline = sc.Dungeon.Sweep.Pipeline
		dCfg.Sweep.PreferPracticeQuickly = sc.Dungeon.Sweep.PreferPracticeQuickly
		dCfg.Sweep.SellSweptItems = sc.Dungeon.Sweep.SellSweptItems || sc.Dungeon.Sweep.AutoSellSweptItems || sc.Dungeon.SellSweptItems || sc.Dungeon.AutoSellSweptItems
		dCfg.Sweep.GlobalElite = sc.Dungeon.Sweep.GlobalElite
	} else {
		if len(sc.Dungeon.Pipeline) > 0 {
			dCfg.Sweep.Pipeline = sc.Dungeon.Pipeline
		}
		dCfg.Sweep.PreferPracticeQuickly = sc.Dungeon.PreferPracticeQuickly
		dCfg.Sweep.SellSweptItems = sc.Dungeon.SellSweptItems || sc.Dungeon.AutoSellSweptItems
	}
	dCfg.Pipeline = sc.Dungeon.Pipeline
	dCfg.PreferPracticeQuickly = sc.Dungeon.PreferPracticeQuickly
	dCfg.AutoReplenishStamina = sc.Dungeon.AutoReplenishStamina
	dCfg.MaxReplenishStamina = sc.Dungeon.MaxReplenishStamina
	dCfg.MaxReplenishTimes = sc.Dungeon.MaxReplenishTimes
	dCfg.SellSweptItems = dCfg.Sweep.SellSweptItems
	factory.SetDungeonConfig(dCfg)

	// 2. 结缘宝箱配置 (每批最多 10 个)
	jBoxCfg := social.DefaultJieYuanBoxConfig()
	if sc.JieYuanBox.MaxBatchSize > 0 {
		jBoxCfg.MaxBatchSize = sc.JieYuanBox.MaxBatchSize
	}
	factory.SetJieYuanBoxConfig(jBoxCfg)

	// 3. 帮派祭神上香配置 (默认免费白檀香，不主动覆盖更高祝福)
	fbCfg := social.DefaultFactionBlessingConfig()
	if sc.FactionBlessing.OfferingID > 0 {
		fbCfg.OfferingID = sc.FactionBlessing.OfferingID
	}
	fbCfg.AllowCover = sc.FactionBlessing.AllowCover
	factory.SetFactionBlessingConfig(fbCfg)

	// 3.1 帮派转盘配置 (默认抽到 1-5 品丹药制作卷自动卖出)
	fwCfg := social.DefaultFactionLuckyWheelConfig()
	if sc.FactionWheel.SellLowPillScrolls != nil {
		fwCfg.SellLowPillScrolls = *sc.FactionWheel.SellLowPillScrolls
	}
	factory.SetFactionLuckyWheelConfig(fwCfg)

	// 3.2 全网聊天室每日表情发言配置 (默认 1 号表情包第 16 个表情)
	crCfg := social.DefaultServerChatRoomConfig()
	if sc.ServerChatRoom.EipNum != "" {
		crCfg.EipNum = sc.ServerChatRoom.EipNum
	}
	if sc.ServerChatRoom.EipIndex != "" {
		crCfg.EipIndex = sc.ServerChatRoom.EipIndex
	}
	crCfg.Message = sc.ServerChatRoom.Message
	crCfg.RoomID = sc.ServerChatRoom.RoomID
	factory.SetServerChatRoomConfig(crCfg)

	// 4. 天帝宝库自选三档大奖配置
	thCfg := minigame.TreasureHouseConfig{
		DictRepo:      dictRepo,
		SelectionMode: sc.TreasureHouse.SelectionMode,
		PreferAwards:  sc.TreasureHouse.PreferAwards,
		Interactive:   sc.TreasureHouse.Interactive,
		Awards:        sc.TreasureHouse.ResolveSelections(),
		MaxDrawTimes:  sc.TreasureHouse.MaxDrawTimes,
	}
	factory.SetTreasureHouseConfig(thCfg)

	// 5. 个人吉星高照策略配置 (仅使用免费逆天改运次数，永不消耗元宝)
	lsCfg := minigame.DefaultLuckyStarConfig()
	if sc.LuckyStar.MaxRerollsPerRoll > 0 {
		lsCfg.MaxRerollsPerRoll = sc.LuckyStar.MaxRerollsPerRoll
	}
	factory.SetLuckyStarConfig(lsCfg)

	// 5.1 宗师修行方向顺序与阵容整理策略配置
	mpCfg := minigame.DefaultMasterPracticeConfig()
	mpCfg.DictRepo = dictRepo
	mpCfg.PracticeOrder = sc.MasterPractice.PracticeOrder
	if sc.MasterPractice.MaxStarsPerJob > 0 {
		mpCfg.MaxStarsPerJob = sc.MasterPractice.MaxStarsPerJob
	}
	if sc.MasterPractice.MaxChallengesPerDay > 0 {
		mpCfg.MaxChallengesPerDay = sc.MasterPractice.MaxChallengesPerDay
	}
	if sc.MasterPractice.AutoNormalizeDeploy != nil {
		mpCfg.AutoNormalizeDeploy = *sc.MasterPractice.AutoNormalizeDeploy
	}
	if sc.MasterPractice.AllowSwitchStunt != nil {
		mpCfg.AllowSwitchStunt = *sc.MasterPractice.AllowSwitchStunt
	}
	if sc.MasterPractice.AllowStepUp != nil {
		mpCfg.AllowStepUp = *sc.MasterPractice.AllowStepUp
	}
	if sc.MasterPractice.MaxRetriesPerStar > 0 {
		mpCfg.MaxRetriesPerStar = sc.MasterPractice.MaxRetriesPerStar
	}
	if sc.MasterPractice.SwitchJobOnFailure != nil {
		mpCfg.SwitchJobOnFailure = *sc.MasterPractice.SwitchJobOnFailure
	}
	factory.SetMasterPracticeConfig(mpCfg)

	// 5.2 山海幻兽·多宝山普通寻宝目标宝山配置（默认灵玉，可选沧溟/玄晖/翠青/灵玉）
	pglCfg := minigame.DefaultPhantomGemLotteryConfig()
	if sc.PhantomGemLottery.Mountain != "" {
		pglCfg.Mountain = sc.PhantomGemLottery.Mountain
	}
	factory.SetPhantomGemLotteryConfig(pglCfg)

	// 6. 在线礼包与功能终结礼包策略配置
	ogCfg := daily.DefaultOnlineGiftConfig()
	if sc.OnlineGift.ClaimFunctionEndGifts != nil {
		ogCfg.ClaimFunctionEndGifts = *sc.OnlineGift.ClaimFunctionEndGifts
	}
	if sc.OnlineGift.MaxClaimsPerGift > 0 {
		ogCfg.MaxClaimsPerGift = sc.OnlineGift.MaxClaimsPerGift
	}
	factory.SetOnlineGiftConfig(ogCfg)

	// 7. 魔王试炼自动化策略配置
	btCfg := dungeon.DefaultBeelzebubTrialsConfig()
	if sc.BeelzebubTrials.PreferBossID > 0 {
		btCfg.PreferBossID = sc.BeelzebubTrials.PreferBossID
	}
	if sc.BeelzebubTrials.MinLevel > 0 {
		btCfg.MinLevel = sc.BeelzebubTrials.MinLevel
	}
	btCfg.AutoMoralAward = sc.BeelzebubTrials.AutoMoralAward
	factory.SetBeelzebubTrialsConfig(btCfg)

	// 8. 仙界练功房挂机收益维护策略配置 (默认只占空闲席位，不主动 PVP 争夺)
	trCfg := dungeon.DefaultTrainingRoomConfig()
	if sc.TrainingRoom.AllowRobSeat || sc.TrainingRoom.MaxRobAttempts > 0 {
		trCfg.AllowRobSeat = sc.TrainingRoom.AllowRobSeat
		if sc.TrainingRoom.MaxRobAttempts > 0 {
			trCfg.MaxRobAttempts = sc.TrainingRoom.MaxRobAttempts
		}
	}
	factory.SetTrainingRoomConfig(trCfg)

	// 9. 六道轮回挑战与灵件策略配置
	srCfg := dungeon.DefaultSixRealmsConfig()
	if sc.SixRealms.AutoReset || sc.SixRealms.AutoSellBlue || sc.SixRealms.AutoSellPurple || sc.SixRealms.MaxFloorRetries > 0 {
		srCfg.AutoReset = sc.SixRealms.AutoReset
		srCfg.AutoSellBlue = sc.SixRealms.AutoSellBlue
		srCfg.AutoSellPurple = sc.SixRealms.AutoSellPurple
		if sc.SixRealms.MaxFloorRetries > 0 {
			srCfg.MaxFloorRetries = sc.SixRealms.MaxFloorRetries
		}
	}
	factory.SetSixRealmsConfig(srCfg)

	// 10. 西天取经护送与打劫策略配置 (默认自动打劫，仅使用免费次数)
	pCfg := farming.DefaultPilgrimageConfig()
	if sc.Pilgrimage.AutoRob != nil {
		pCfg.AutoRob = *sc.Pilgrimage.AutoRob
	}
	if sc.Pilgrimage.MaxRobAttempts > 0 {
		pCfg.MaxRobAttempts = sc.Pilgrimage.MaxRobAttempts
	}
	if sc.Pilgrimage.MaxProbeTargets > 0 {
		pCfg.MaxProbeTargets = sc.Pilgrimage.MaxProbeTargets
	}
	if sc.Pilgrimage.ForceSaintArea != nil {
		if *sc.Pilgrimage.ForceSaintArea {
			pCfg.SaintAreaFallback = farming.SaintAreaForceOnly
		} else {
			pCfg.SaintAreaFallback = farming.SaintAreaAllowFallback
		}
	}
	factory.SetPilgrimageConfig(pCfg)

	// 11. 粗铁淬炼池策略配置 (默认淬炼玄铁; 可切换提炼灵材, 两者均只消耗铜钱)
	spCfg := farming.DefaultSpiritPoolConfig()
	if target, ok := farming.ParseSpiritPoolRefineTarget(sc.SpiritPool.RefineTarget); ok {
		spCfg.Target = target
	}
	factory.SetSpiritPoolConfig(spCfg)

	// 12. 全局/区服 11 种非元宝独立货币开关（严守 0 元宝红线）
	allowCoin := sc.AllowCoin()
	allowDaoYuan := sc.AllowDaoYuan()
	allowYellowJade := sc.AllowYellowJade()
	allowHonor := sc.AllowHonor()
	allowSixvsixScore := sc.AllowSixvsixScore()
	allowShengHun := sc.AllowShengHun()
	allowAbyssScore := sc.AllowAbyssScore()
	allowDragonCoin := sc.AllowDragonCoin()
	allowShanhaiStone := sc.AllowShanhaiStone()
	allowArenaExploit := sc.AllowArenaExploit()
	allowUnionContribute := sc.AllowUnionContribute()
	allowQizhongCanxiang := sc.AllowQizhongCanxiang()
	factory.SetAllowDaoYuan(allowDaoYuan)

	// 13. 通用商店全 12 座商店统一购买配置（严守 0 元宝红线）
	shopCfg := daily.DefaultShopConfig()
	shopCfg.AllowCoin = &allowCoin
	shopCfg.AllowDaoYuan = &allowDaoYuan
	shopCfg.AllowYellowJade = &allowYellowJade
	shopCfg.AllowHonor = &allowHonor
	shopCfg.AllowSixvsixScore = &allowSixvsixScore
	shopCfg.AllowShengHun = &allowShengHun
	shopCfg.AllowAbyssScore = &allowAbyssScore
	shopCfg.AllowDragonCoin = &allowDragonCoin
	shopCfg.AllowShanhaiStone = &allowShanhaiStone
	shopCfg.AllowArenaExploit = &allowArenaExploit
	shopCfg.AllowUnionContribute = &allowUnionContribute
	shopCfg.AllowQizhongCanxiang = &allowQizhongCanxiang
	shopCfg.CoinOnly = !allowDaoYuan
	if sc.Shop.Items != nil {
		shopCfg.Items = append([]int32(nil), sc.Shop.Items...)
	}
	factory.SetShopConfig(shopCfg)

	// 14. 水灵邀约赠礼配置（Mod 676，可配置任意非元宝赠礼道具优先级清单）
	slCfg := daily.DefaultShuilingInvitationConfig()
	slCfg.Items = sc.EffectiveShuilingItems()
	if sc.ShuilingInvitation.MaxFavorability > 0 {
		slCfg.MaxFavorability = sc.ShuilingInvitation.MaxFavorability
	}
	if sc.ShuilingInvitation.ReserveCount > 0 {
		slCfg.ReserveCount = sc.ShuilingInvitation.ReserveCount
	}
	slCfg.ItemReserves = sc.EffectiveShuilingItemReserves()
	factory.SetShuilingInvitationConfig(slCfg)

	// 15. 周年签到策略配置（Mod 603，默认 auto_start=false 防误锁）
	annivCfg := daily.DefaultAnniversarySignInConfig()
	annivCfg.AutoStart = sc.AnniversarySignIn.AutoStart
	annivCfg.ScrapItemID = sc.AnniversarySignIn.ScrapItemID
	annivCfg.Tier1ItemID = sc.AnniversarySignIn.Tier1ItemID
	annivCfg.Tier2ItemID = sc.AnniversarySignIn.Tier2ItemID
	annivCfg.Tier3ItemID = sc.AnniversarySignIn.Tier3ItemID
	annivCfg.Tier4ItemID = sc.AnniversarySignIn.Tier4ItemID
	factory.SetAnniversarySignInConfig(annivCfg)
	factory.SetThreeWorldConfig(sc.ThreeWorld)
	factory.SetWeekendPracticeConfig(sc.WeekendPractice)
	factory.SetTombArtifactsConfig(daily.TombArtifactsConfig{
		DrawType: sc.TombArtifacts.DrawType,
	})
	factory.SetZhufaExpeditionConfig(social.ZhufaExpeditionConfig{
		Mode:       sc.ZhufaExpedition.Mode,
		ClaimChest: sc.ZhufaExpedition.ClaimChest,
	})
	factory.SetYearVoteConfig(daily.YearVoteConfig{
		PartnerName:   sc.YearVote.PartnerName,
		PartnerRoleID: sc.YearVote.PartnerRoleID,
		DictRepo:      dictRepo,
	})
	factory.SetClearCloudsConfig(daily.ClearCloudsConfig{
		BigAwardIDs: sc.ClearClouds.BigAwardIDs,
	})
	factory.SetXianYiDaoZhengConfig(sc.XianYiDaoZheng)
	factory.SetEraSuperSportConfig(pvp.EraSuperSportConfig{
		Strategy:       sc.EraSuperSport.Strategy,
		UseFreeRefresh: sc.EraSuperSport.UseFreeRefresh,
	})

	return factory
}

// ResolveServerAddr 解析区服网关地址；sandbox/空值走已知静态映射。
func ResolveServerAddr(role config.RoleConfig) string {
	serverAddr := role.ServerAddr
	if serverAddr != "" && serverAddr != "sandbox" {
		return serverAddr
	}
	if strings.Contains(role.ServerID, "813") {
		return "49.232.196.100:8381"
	}
	if strings.EqualFold(role.ServerID, "s0") || strings.EqualFold(role.ServerID, "0") {
		return "9x050.sxdweb.xd.com:8200"
	}
	return serverAddr
}
