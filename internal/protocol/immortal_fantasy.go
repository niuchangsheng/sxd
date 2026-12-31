package protocol

import "fmt"

// 神仙幻境协议 (Mod_ImmortalFantasy_Base, Module 102 = 0x0066, 主服, 0 元宝)。
const (
	ModuleImmortalFantasy uint16 = 102

	ActionIDImmortalFantasyInfo          uint32 = 0x00660000 // 102/0 get_fantasy_stage_challenge_info
	ActionIDImmortalFantasyPSS           uint32 = 0x00660001 // 102/1 do_paper_scissors_and_stone
	ActionIDImmortalFantasyOpenBox       uint32 = 0x00660002 // 102/2 open_box
	ActionIDImmortalFantasyThrowDice     uint32 = 0x00660003 // 102/3 throw_a_dice
	ActionIDImmortalFantasyPickUpItem    uint32 = 0x00660004 // 102/4 pick_up_stage_item
	ActionIDImmortalFantasyTalkNPC       uint32 = 0x00660005 // 102/5 talk_with_npc
	ActionIDImmortalFantasyStageVideo    uint32 = 0x00660006 // 102/6 play_stage_video
	ActionIDImmortalFantasyPreVideo      uint32 = 0x00660007 // 102/7 play_pre_video
	ActionIDImmortalFantasyPostVideo     uint32 = 0x00660008 // 102/8 play_post_video
	ActionIDImmortalFantasyFight         uint32 = 0x0066000A // 102/10 fight
	ActionIDImmortalFantasyCompleteList  uint32 = 0x0066000B // 102/11 get_player_complete_mission_list

	// 猜拳手势
	FantasyScissor uint8 = 0
	FantasyStone   uint8 = 1
	FantasyPaper   uint8 = 2

	// 返回码与标志常量 (Mod_ImmortalFantasy_Base)
	FantasyErrStageMonster  uint8 = 3
	FantasyNoPSS            uint8 = 4
	FantasySuccess          uint8 = 5
	FantasyThrowWrong       uint8 = 6
	FantasyInsufficientLv   uint8 = 7
	FantasyInsufficientKey  uint8 = 8
	FantasyAlreadyDo        uint8 = 9
	FantasyPlayer           uint8 = 10
	FantasyMonster          uint8 = 11
	FantasyNobody           uint8 = 12
	FantasyNoOpenBox        uint8 = 13
	FantasyBoxSeqError      uint8 = 14
	FantasyStageClear       uint8 = 15
	FantasyStageUnclear     uint8 = 16
	FantasyNoDice           uint8 = 20
	FantasyNoItem           uint8 = 21
	FantasyNoNPC            uint8 = 22
	FantasyErrStage         uint8 = 23
	FantasyNoVideo          uint8 = 24
	FantasyFailure          uint8 = 25
	FantasyStageComplete    uint8 = 26
	FantasyDragonHealthZero uint8 = 27
	FantasyChallengeable    uint8 = 28
	FantasyTimesUseUp       uint8 = 29
	FantasyError            uint8 = 30

	// 特殊玩法类型 (stage_exp_id)
	FantasyExpMainRoleOnly int8 = 1 // 仅主角上阵
	FantasyExpCaiQuan      int8 = 2 // 猜拳
	FantasyExpBoxStage     int8 = 3 // 宝箱关
	FantasyExpDice         int8 = 4 // 投骰子
	FantasyExpDragonBlood  int8 = 5 // 龙血关卡
)

// ImmortalFantasyStageStep 神仙幻境单步配置（来自 Main.swf ImmortalFantasyType.immortalFantasyStage）。
type ImmortalFantasyStageStep struct {
	MissionSeqID   int32
	StageID        int8
	StageVideoID   int32
	StageExpID     int8
	SpecialFlag    int8 // 1=NPC对话, 2=拾取道具
	Sequence       int8
	MonsterSceneID int32 // >0 表示怪物战斗
	BoxesID        int32 // >0 表示开宝箱
	NPCID          int32
	ItemID         int32
}

func (s ImmortalFantasyStageStep) IsNPC() bool     { return s.SpecialFlag == 1 }
func (s ImmortalFantasyStageStep) IsItem() bool    { return s.SpecialFlag == 2 }
func (s ImmortalFantasyStageStep) IsBox() bool     { return s.BoxesID > 0 }
func (s ImmortalFantasyStageStep) IsMonster() bool { return s.MonsterSceneID > 0 }

var ImmortalFantasyStages = []ImmortalFantasyStageStep{
	{MissionSeqID: 1, StageID: 1, StageVideoID: 544, StageExpID: 0, SpecialFlag: 1, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 1, ItemID: 0},
	{MissionSeqID: 1, StageID: 2, StageVideoID: 550, StageExpID: 1, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1383, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 1, StageID: 2, StageVideoID: 0, StageExpID: 0, SpecialFlag: 2, Sequence: 2, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 1},
	{MissionSeqID: 1, StageID: 3, StageVideoID: 0, StageExpID: 0, SpecialFlag: 2, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 2},
	{MissionSeqID: 1, StageID: 3, StageVideoID: 0, StageExpID: 8, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1384, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 1, StageID: 4, StageVideoID: 0, StageExpID: 0, SpecialFlag: 1, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 2, ItemID: 0},
	{MissionSeqID: 1, StageID: 5, StageVideoID: 555, StageExpID: 6, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1385, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 1, StageVideoID: 558, StageExpID: 0, SpecialFlag: 1, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 3, ItemID: 0},
	{MissionSeqID: 2, StageID: 2, StageVideoID: 559, StageExpID: 0, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1386, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 3, StageVideoID: 560, StageExpID: 0, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1387, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 3, StageVideoID: 0, StageExpID: 4, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1388, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 3, StageVideoID: 0, StageExpID: 0, SpecialFlag: 2, Sequence: 3, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 3},
	{MissionSeqID: 2, StageID: 3, StageVideoID: 0, StageExpID: 6, SpecialFlag: 0, Sequence: 4, MonsterSceneID: 1389, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 4, StageVideoID: 564, StageExpID: 0, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1390, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 4, StageVideoID: 0, StageExpID: 0, SpecialFlag: 1, Sequence: 2, MonsterSceneID: 0, BoxesID: 0, NPCID: 4, ItemID: 0},
	{MissionSeqID: 2, StageID: 4, StageVideoID: 0, StageExpID: 0, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 1391, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 2, StageID: 5, StageVideoID: 568, StageExpID: 8, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1392, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 1, StageVideoID: 0, StageExpID: 0, SpecialFlag: 2, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 4},
	{MissionSeqID: 3, StageID: 2, StageVideoID: 571, StageExpID: 0, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1393, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 573, StageExpID: 0, SpecialFlag: 1, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 8, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 0, BoxesID: 1, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 0, BoxesID: 4, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 4, MonsterSceneID: 0, BoxesID: 5, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 5, MonsterSceneID: 0, BoxesID: 6, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 6, MonsterSceneID: 0, BoxesID: 2, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 3, StageVideoID: 0, StageExpID: 0, SpecialFlag: 0, Sequence: 7, MonsterSceneID: 1395, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 4, StageVideoID: 577, StageExpID: 4, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1396, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 4, StageVideoID: 0, StageExpID: 1, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1397, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 5, StageVideoID: 580, StageExpID: 2, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1398, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 3, StageID: 5, StageVideoID: 0, StageExpID: 0, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1399, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 4, StageID: 1, StageVideoID: 583, StageExpID: 0, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1400, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 4, StageID: 1, StageVideoID: 0, StageExpID: 2, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1401, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 4, StageID: 1, StageVideoID: 0, StageExpID: 2, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 1402, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 4, StageID: 2, StageVideoID: 587, StageExpID: 0, SpecialFlag: 1, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 9, ItemID: 0},
	{MissionSeqID: 4, StageID: 2, StageVideoID: 0, StageExpID: 0, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1403, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 4, StageID: 2, StageVideoID: 0, StageExpID: 8, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 1404, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 4, StageID: 3, StageVideoID: 591, StageExpID: 6, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1405, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 5, StageID: 1, StageVideoID: 593, StageExpID: 0, SpecialFlag: 2, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 5},
	{MissionSeqID: 5, StageID: 1, StageVideoID: 0, StageExpID: 0, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1406, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 5, StageID: 2, StageVideoID: 596, StageExpID: 0, SpecialFlag: 2, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 7},
	{MissionSeqID: 5, StageID: 2, StageVideoID: 0, StageExpID: 8, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1407, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 5, StageID: 2, StageVideoID: 0, StageExpID: 0, SpecialFlag: 1, Sequence: 3, MonsterSceneID: 0, BoxesID: 0, NPCID: 10, ItemID: 0},
	{MissionSeqID: 5, StageID: 3, StageVideoID: 600, StageExpID: 6, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1408, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 5, StageID: 4, StageVideoID: 602, StageExpID: 4, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1409, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 5, StageID: 4, StageVideoID: 0, StageExpID: 2, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1410, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 5, StageID: 4, StageVideoID: 0, StageExpID: 7, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 1411, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 605, StageExpID: 2, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1412, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 0, StageExpID: 0, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1413, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 0, BoxesID: 7, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 4, MonsterSceneID: 0, BoxesID: 8, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 5, MonsterSceneID: 0, BoxesID: 9, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 6, MonsterSceneID: 0, BoxesID: 10, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 1, StageVideoID: 0, StageExpID: 3, SpecialFlag: 0, Sequence: 7, MonsterSceneID: 0, BoxesID: 3, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 2, StageVideoID: 607, StageExpID: 1, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1415, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 3, StageVideoID: 609, StageExpID: 0, SpecialFlag: 2, Sequence: 1, MonsterSceneID: 0, BoxesID: 0, NPCID: 0, ItemID: 6},
	{MissionSeqID: 6, StageID: 3, StageVideoID: 0, StageExpID: 7, SpecialFlag: 0, Sequence: 2, MonsterSceneID: 1416, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 3, StageVideoID: 0, StageExpID: 6, SpecialFlag: 0, Sequence: 3, MonsterSceneID: 1417, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 4, StageVideoID: 613, StageExpID: 0, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1418, BoxesID: 0, NPCID: 0, ItemID: 0},
	{MissionSeqID: 6, StageID: 5, StageVideoID: 614, StageExpID: 5, SpecialFlag: 0, Sequence: 1, MonsterSceneID: 1419, BoxesID: 0, NPCID: 0, ItemID: 0},
}

func LookupImmortalFantasyStep(missionSeqID int32, stageID, seq int8) (ImmortalFantasyStageStep, bool) {
	for _, s := range ImmortalFantasyStages {
		if s.MissionSeqID == missionSeqID && s.StageID == stageID && s.Sequence == seq {
			return s, true
		}
	}
	return ImmortalFantasyStageStep{}, false
}

func ImmortalFantasyStageHasVideo(missionSeqID int32, stageID int8) bool {
	for _, s := range ImmortalFantasyStages {
		if s.MissionSeqID == missionSeqID && s.StageID == stageID && s.StageVideoID > 0 {
			return true
		}
	}
	return false
}

func ImmortalFantasyResultName(code uint8) string {
	switch code {
	case FantasySuccess:
		return "成功"
	case FantasyAlreadyDo:
		return "已完成"
	case FantasyInsufficientLv:
		return "等级不足"
	case FantasyInsufficientKey:
		return "钥匙不足"
	case FantasyStageComplete:
		return "本关已通关"
	case FantasyDragonHealthZero:
		return "龙血已耗尽"
	case FantasyTimesUseUp:
		return "今日挑战次数已用尽"
	case FantasyFailure:
		return "挑战失败"
	default:
		return fmt.Sprintf("代码(%d)", code)
	}
}

func BuildImmortalFantasyInfoPacket() *Packet {
	return NewPacket(ActionIDImmortalFantasyInfo, nil)
}

func buildFantasyMissionStageSeq(act uint32, mission int32, stage, seq int8) *Packet {
	w := NewWriter()
	w.WriteInt32(mission)
	w.WriteInt8(stage)
	w.WriteInt8(seq)
	return NewPacket(act, w.Bytes())
}

func BuildImmortalFantasyPSSPacket(mission int32, stage, seq int8, throw uint8) *Packet {
	w := NewWriter()
	w.WriteInt32(mission)
	w.WriteInt8(stage)
	w.WriteInt8(seq)
	w.WriteUint8(throw)
	return NewPacket(ActionIDImmortalFantasyPSS, w.Bytes())
}

func BuildImmortalFantasyOpenBoxPacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyOpenBox, mission, stage, seq)
}

func BuildImmortalFantasyThrowDicePacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyThrowDice, mission, stage, seq)
}

func BuildImmortalFantasyPickUpItemPacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyPickUpItem, mission, stage, seq)
}

func BuildImmortalFantasyTalkNPCPacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyTalkNPC, mission, stage, seq)
}

func BuildImmortalFantasyStageVideoPacket(mission int32, stage int8) *Packet {
	w := NewWriter()
	w.WriteInt32(mission)
	w.WriteInt8(stage)
	return NewPacket(ActionIDImmortalFantasyStageVideo, w.Bytes())
}

func BuildImmortalFantasyPreVideoPacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyPreVideo, mission, stage, seq)
}

func BuildImmortalFantasyPostVideoPacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyPostVideo, mission, stage, seq)
}

func BuildImmortalFantasyFightPacket(mission int32, stage, seq int8) *Packet {
	return buildFantasyMissionStageSeq(ActionIDImmortalFantasyFight, mission, stage, seq)
}

type ImmortalFantasyInfo struct {
	MissionSeqID         int32
	StageID              int8
	NeedStageVideo       bool // 1 表示需要播放关卡入场剧情 (ImmortalFantasyMapView)
	Sequence             int8
	NeedPreVideo         bool // 1 表示需要播放前置剧情
	NeedPostVideo        bool // 1 表示需要播放后置剧情
	RemainDragonBlood    int32
	RemainChallengeTimes int8
	NeedDice             bool // 1 表示开打前需要先投骰子 (102/3)
	NeedPSS              bool // 1 表示开打前需要先猜拳 (102/1)
	AllComplete          bool
}

// ParseImmortalFantasyInfo 解析 102/0 get_fantasy_stage_challenge_info。
// [Int mission, Byte stage, Byte stage_video, Byte seq, Byte pre_video, Byte post_video, Int dragon_blood, Byte remain_times, Byte dice_flag, Byte pps_flag, Byte all_complete]
func ParseImmortalFantasyInfo(payload []byte) (*ImmortalFantasyInfo, error) {
	if len(payload) < 17 {
		return nil, fmt.Errorf("protocol/immortal_fantasy: info short (%d)", len(payload))
	}
	r := NewReader(payload)
	out := &ImmortalFantasyInfo{}
	out.MissionSeqID, _ = r.ReadInt32()
	out.StageID, _ = r.ReadInt8()
	sv, _ := r.ReadInt8()
	out.NeedStageVideo = sv != 0
	out.Sequence, _ = r.ReadInt8()
	pv, _ := r.ReadInt8()
	out.NeedPreVideo = pv != 0
	postv, _ := r.ReadInt8()
	out.NeedPostVideo = postv != 0
	out.RemainDragonBlood, _ = r.ReadInt32()
	out.RemainChallengeTimes, _ = r.ReadInt8()
	df, _ := r.ReadInt8()
	out.NeedDice = df != 0
	pf, _ := r.ReadInt8()
	out.NeedPSS = pf != 0
	ac, _ := r.ReadInt8()
	out.AllComplete = ac != 0
	return out, nil
}

type ImmortalFantasyDiceResult struct {
	Result       uint8
	PlayerThrow  int8
	MonsterThrow int8
}

func ParseImmortalFantasyDice(payload []byte) (*ImmortalFantasyDiceResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/immortal_fantasy: dice empty")
	}
	out := &ImmortalFantasyDiceResult{Result: payload[0]}
	if len(payload) >= 3 {
		out.PlayerThrow = int8(payload[1])
		out.MonsterThrow = int8(payload[2])
	}
	return out, nil
}

type ImmortalFantasyPSSResult struct {
	Result       uint8
	Winner       uint8 // FANTASY_PLAYER(10) / FANTASY_MONSTER(11) / FANTASY_NOBODY(12)
	MonsterThrow uint8
}

func ParseImmortalFantasyPSS(payload []byte) (*ImmortalFantasyPSSResult, error) {
	if len(payload) < 3 {
		return nil, fmt.Errorf("protocol/immortal_fantasy: pss short (%d)", len(payload))
	}
	return &ImmortalFantasyPSSResult{Result: payload[0], Winner: payload[1], MonsterThrow: payload[2]}, nil
}

type ImmortalFantasyFightResult struct {
	Result         uint8
	StageClearFlag uint8 // STAGE_CLEAR(15) / STAGE_UNCLEAR(16)
}

func ParseImmortalFantasyFight(payload []byte) (*ImmortalFantasyFightResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/immortal_fantasy: fight empty")
	}
	out := &ImmortalFantasyFightResult{Result: payload[0]}
	if len(payload) >= 2 {
		out.StageClearFlag = payload[1]
	}
	return out, nil
}
