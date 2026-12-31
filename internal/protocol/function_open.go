package protocol

import "fmt"

// 功能开放状态查询 (Mod_Player_Base.check_function_open, Module 0, Action 69)。
//
// 服务端对未解锁模块通常静默丢弃业务请求; 该接口用于在发起业务前探测功能是否开放,
// 避免每个调度周期都等待业务请求超时。
const (
	// ActionIDPlayerCheckFunctionOpen 查询指定功能是否开放 (Module 0, Action 69 -> 0x00000045)
	ActionIDPlayerCheckFunctionOpen uint32 = 0x00000045

	// PlayerFunctionOpenTrue 功能已开放 (Mod_Player_Base.TRUE)
	PlayerFunctionOpenTrue uint8 = 119
	// PlayerFunctionOpenFalse 功能未开放 (Mod_Player_Base.FALSE)
	PlayerFunctionOpenFalse uint8 = 120

	// FunctionIDRefinePool 粗铁淬炼池功能编号 (FunctionTypeData: RefinePool)
	FunctionIDRefinePool int32 = 163
	// FunctionIDWorldBoss 世界Boss功能编号 (FunctionTypeData: WorldBoss)
	FunctionIDWorldBoss int32 = 39
	// FunctionIDWorshipMars 尊像膜拜功能编号 (FunctionTypeData: WorshipMars)
	FunctionIDWorshipMars int32 = 55
	// FunctionIDNimbus 灵脉功能编号 (FunctionTypeData: Nimbus)
	FunctionIDNimbus int32 = 85
	// FunctionIDJuLing 聚灵功能编号 (FunctionTypeData: JuLing)
	FunctionIDJuLing int32 = 147
	// FunctionIDWuFaField 悟法领域功能编号 (FunctionTypeData: WuFaField)
	FunctionIDWuFaField int32 = 245
	// FunctionIDFateHunt 猎命功能编号 (FunctionTypeData: Fate)
	FunctionIDFateHunt int32 = 24
	// FunctionIDZodiac 十二生肖功能编号 (FunctionTypeData: Zodiac)
	FunctionIDZodiac int32 = 58
	// FunctionIDBeelzebubTrials 魔王试炼功能编号 (FunctionTypeData: BeelzebubTrials)
	FunctionIDBeelzebubTrials int32 = 68
	// FunctionIDMiracleFighters 奇门遁甲功能编号 (FunctionTypeData: MiracleFighters)
	FunctionIDMiracleFighters int32 = 152
	// FunctionIDRepressDemonTower 锁妖塔功能编号 (FunctionTypeData: RepressDemonTower)
	FunctionIDRepressDemonTower int32 = 257
	// FunctionIDShanhaiWorld 山海九界功能编号 (FunctionTypeData: ShanhaiWorld，通天塔等玩法归属该功能)
	FunctionIDShanhaiWorld int32 = 243
	// FunctionIDEudemons 山海幻兽功能编号 (FunctionTypeData: Eudemons，含多宝山/异界入侵)
	FunctionIDEudemons int32 = 256
	// FunctionIDDestinySword 本命飞剑功能编号 (FunctionTypeData: DestinySword)
	FunctionIDDestinySword int32 = 289
	// FunctionIDLinkFate 结缘功能编号 (FunctionTypeData: LinkFate)
	FunctionIDLinkFate int32 = 140
	// FunctionIDPartnerLink 天缘/灵结功能编号 (FunctionTypeData: PartnerLink)
	FunctionIDPartnerLink int32 = 166
	// FunctionIDSaintArea 圣域功能编号 (FunctionTypeData: SaintArea)
	FunctionIDSaintArea int32 = 165
	// FunctionIDFaction 仙盟功能编号 (FunctionTypeData: st_union=119，历史沿用名)
	FunctionIDFaction int32 = 119
	// FunctionIDFactionClassic 传统帮派功能编号 (FunctionTypeData: Faction=13)
	FunctionIDFactionClassic int32 = 13
	// FunctionIDFarm 药园基础功能编号 (FunctionTypeData: Farm=15)
	FunctionIDFarm int32 = 15
	// FunctionIDFarmNew 新版果园/药园种子商店功能编号 (FunctionTypeData: FarmNew=171，门控 13/23 购种)
	FunctionIDFarmNew int32 = 171
	// FunctionIDRune 招财神符功能编号 (FunctionTypeData: Rune=26)
	FunctionIDRune int32 = 26
	// FunctionIDAgate 聚宝盆/批量神符功能编号 (FunctionTypeData: Agate=88，门控 16/3 批量神符)
	FunctionIDAgate int32 = 88
	// FunctionIDChaosVoid 混沌虚空功能编号 (FunctionTypeData: ChaosVoid=96，门控 652 仙界虚空膜拜)
	FunctionIDChaosVoid int32 = 96
	// FunctionIDLinkFateBox 结缘宝箱功能编号 (FunctionTypeData: LinkFateBox=142)
	FunctionIDLinkFateBox int32 = 142
	// FunctionIDPowerFame 威望功能编号 (FunctionTypeData: PowerFame=145，门控 179/10、179/11 仙盟神像上香)
	FunctionIDPowerFame int32 = 145
	// FunctionIDTreasureHouse 天帝宝库功能编号 (FunctionTypeData: TreasureHouse)
	FunctionIDTreasureHouse int32 = 231
	// FunctionIDStTrials 秘境探宝功能编号 (FunctionTypeData: StTrials)
	FunctionIDStTrials int32 = 128
	// FunctionIDStPracticeRoom 仙界练功房功能编号 (FunctionTypeData: StPracticeRoom)
	FunctionIDStPracticeRoom int32 = 94
	// FunctionIDTravelEvent 仙旅奇缘功能编号 (FunctionTypeData: TravelEvent)
	FunctionIDTravelEvent int32 = 34
	// FunctionIDRollCake 吉星高照功能编号 (FunctionTypeData: RollCake)
	FunctionIDRollCake int32 = 54
	// FunctionIDFindImmortal 喜从天降功能编号 (FunctionTypeData: FindImmortal)
	FunctionIDFindImmortal int32 = 70
	// FunctionIDFishing 钓鱼功能编号 (FunctionTypeData: Fishing)
	FunctionIDFishing int32 = 134
	// FunctionIDMarryHome 家园功能编号 (FunctionTypeData: MarryHome)
	FunctionIDMarryHome int32 = 131
	// FunctionIDAwakeForbiddenBook 禁地之书功能编号 (FunctionTypeData: AwakeForbiddenBook)
	FunctionIDAwakeForbiddenBook int32 = 308
	// FunctionIDGetPeach 摘仙桃功能编号 (FunctionTypeData: GetPeach)
	FunctionIDGetPeach int32 = 56
	// FunctionIDPetAnimal 叶公好龙培养功能编号 (FunctionTypeData: PetAnimal)
	FunctionIDPetAnimal int32 = 60
	// FunctionIDPartnerPractice 幻境修炼功能编号 (FunctionTypeData: PartnerPractice)
	FunctionIDPartnerPractice int32 = 170
	// FunctionIDPartnerExpedition 远征任务功能编号 (FunctionTypeData: expeditiontask)
	FunctionIDPartnerExpedition int32 = 200
	// FunctionIDEraCreationRealm 造化秘境功能编号 (FunctionTypeData: EraCreationRealm)
	FunctionIDEraCreationRealm int32 = 299
	// FunctionIDBaiLianQianKun 百炼乾坤功能编号 (FunctionTypeData: BaiLianQianKun)
	FunctionIDBaiLianQianKun int32 = 160
	// FunctionIDEraYanJie 纪元湮劫功能编号 (FunctionTypeData: JiYuanYanJie)
	FunctionIDEraYanJie int32 = 294
	// FunctionIDDragonball 神龙上供功能编号 (FunctionTypeData: Dragonball)
	FunctionIDDragonball int32 = 89
	// FunctionIDFiveBlessings 五福临门功能编号 (FunctionTypeData: FindImmortal2)
	FunctionIDFiveBlessings int32 = 136
	// FunctionIDLunHuiJingDi 轮回净地功能编号 (FunctionTypeData: LunHuiJingDi)
	FunctionIDLunHuiJingDi int32 = 292
	// FunctionIDStMine 仙界矿山功能编号 (FunctionTypeData: StMine，通关天庭女儿国(1)开启)
	FunctionIDStMine int32 = 157
	// FunctionIDDevilExpedition 魔界远征功能编号 (FunctionTypeData: DevilExpedition)
	FunctionIDDevilExpedition int32 = 201
	// FunctionIDMemoryZone 回忆之境功能编号 (FunctionTypeData: MemoryZone)
	FunctionIDMemoryZone int32 = 216
	// FunctionIDServerTower 全网伏魔塔功能编号 (FunctionTypeData: ServerTower)
	FunctionIDServerTower int32 = 181
	// FunctionIDPartnerSoul 伙伴附灵功能编号 (FunctionTypeData: PartnerSoul)
	FunctionIDPartnerSoul int32 = 175
	// FunctionIDFuShiPve 符灵秘境功能编号 (FunctionTypeData: FuShiPve，门控 Module 324)
	FunctionIDFuShiPve int32 = 176
	// FunctionIDChildren 孩子系统功能编号 (FunctionTypeData: Children，门控 Module 312/343)
	FunctionIDChildren int32 = 172
	// FunctionIDThreeWorld 三界功能编号 (FunctionTypeData: ThreeWorld，门控 Module 529/531 三界/人界修炼)
	FunctionIDThreeWorld int32 = 219
	// FunctionIDMasterPractice 宗师修行功能编号 (FunctionTypeData: MasterPractice，门控 Module 665 宗师修行)
	FunctionIDMasterPractice int32 = 251
	// FunctionIDImmortalFantasy 神仙幻境功能编号 (FunctionTypeData: ImmortalFantasy=84，门控 Module 102)
	FunctionIDImmortalFantasy int32 = 84
	// FunctionIDUnlimitChallenge 极限挑战功能编号 (FunctionTypeData: UnlimitChallenge=112，门控 Module 169)
	FunctionIDUnlimitChallenge int32 = 112
	// FunctionIDForbiddenArea 禁地之争功能编号 (FunctionTypeData: ForbiddenArea=127，门控 Module 198)
	FunctionIDForbiddenArea int32 = 127
	// FunctionIDLinkFatePve 缘劫之谷功能编号 (FunctionTypeData: LinkFatePve=141，门控 Module 233)
	FunctionIDLinkFatePve int32 = 141
)

// BuildCheckFunctionOpenPacket 构造功能开放状态查询封包。
//
// 线格式: Int32 function_id, Uint32 prev_act。
func BuildCheckFunctionOpenPacket(functionID int32, prevAct uint32) *Packet {
	w := NewWriter()
	w.WriteInt32(functionID)
	if prevAct == 0 {
		prevAct = ActionIDTownEnter
	}
	w.WriteUint32(prevAct)
	pkt := NewPacket(ActionIDPlayerCheckFunctionOpen, w.Bytes())
	// 心跳会推进服务端 PrevAct 链, 发包时由会话层用真实最近动作号覆盖尾部。
	pkt.HasPrevAct = true
	return pkt
}

// ParseCheckFunctionOpenResponse 解析功能开放状态查询回包。
func ParseCheckFunctionOpenResponse(payload []byte) (uint8, error) {
	r := NewReader(payload)
	flag, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("check function open: read flag: %w", err)
	}
	return flag, nil
}
