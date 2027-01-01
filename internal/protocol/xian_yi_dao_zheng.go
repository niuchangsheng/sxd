// Package protocol 提供「仙弈道争」自走棋全套协议：
//   - 局内核心协议 Mod_XianYiDaoZheng_Base (Module 892 = 0x037C, 24 actions)
//   - 局外扩展协议 Mod_XianYiDaoZhengOutside_Base (Module 893 = 0x037D, 秘籍/挑战/图鉴/赛季状态)
//
// 全程 0 元宝消耗。
package protocol

import "fmt"

const (
	ModuleXianYiDaoZheng        uint16 = 892 // 0x037C
	ModuleXianYiDaoZhengOutside uint16 = 893 // 0x037D

	// Mod 892: 局内对弈动作
	ActionIDXianYiGetStatus         uint32 = 0x037C0000 // 892/0  get_status
	ActionIDXianYiGetDifficultyInfo uint32 = 0x037C0001 // 892/1  get_difficulty_info
	ActionIDXianYiSelectDifficulty  uint32 = 0x037C0002 // 892/2  select_difficulty [Int]
	ActionIDXianYiGetEnv            uint32 = 0x037C0003 // 892/3  get_env
	ActionIDXianYiRefreshEnv        uint32 = 0x037C0004 // 892/4  refresh_env
	ActionIDXianYiSelectEnv         uint32 = 0x037C0005 // 892/5  select_env [Int]
	ActionIDXianYiMainPanelInfo     uint32 = 0x037C0006 // 892/6  main_panel_info
	ActionIDXianYiRefreshStrategy   uint32 = 0x037C0007 // 892/7  refresh_strategy [Int index]
	ActionIDXianYiMoveYiZi          uint32 = 0x037C0008 // 892/8  move_yi_zi [Int id, Byte zone, Byte pos]
	ActionIDXianYiEquipItem         uint32 = 0x037C0009 // 892/9  equip_item [Int player_equip_id, Int player_yi_zi_id]
	ActionIDXianYiUseReforge        uint32 = 0x037C000B // 892/11 use_reforge [Int player_equip_id]
	ActionIDXianYiUseDismantle      uint32 = 0x037C000C // 892/12 use_dismantle [Int player_yi_zi_id]
	ActionIDXianYiSelectStrategy    uint32 = 0x037C000D // 892/13 select_strategy [Int index]
	ActionIDXianYiStartChallenge    uint32 = 0x037C000E // 892/14 start_challenge
	ActionIDXianYiQuitGame          uint32 = 0x037C000F // 892/15 quit_game
	ActionIDXianYiFinishGame        uint32 = 0x037C0010 // 892/16 finish_game [Byte choice: 0=settle, 1=endless]
	ActionIDXianYiOpenChest         uint32 = 0x037C0011 // 892/17 open_chest [Int box_id, Int item_id, Int select_item_id]
	ActionIDXianYiGetShopInfo       uint32 = 0x037C0012 // 892/18 get_shop_info
	ActionIDXianYiRefreshShop       uint32 = 0x037C0013 // 892/19 refresh_shop
	ActionIDXianYiLockShop          uint32 = 0x037C0014 // 892/20 lock_shop [Byte flag]
	ActionIDXianYiBuyYiZi           uint32 = 0x037C0015 // 892/21 buy_yi_zi [Byte grid_id]
	ActionIDXianYiSellYiZi          uint32 = 0x037C0016 // 892/22 sell_yi_zi [Int player_yi_zi_id]
	ActionIDXianYiBuyExp            uint32 = 0x037C0017 // 892/23 buy_exp
	ActionIDXianYiMergeEquip        uint32 = 0x037C0018 // 892/24 merge_equip [Int equip_id1, Int equip_id2]
	ActionIDXianYiAckEnterRound     uint32 = 0x037C0019 // 892/25 ack_enter_round

	// Mod 893: 补齐秘籍/图鉴明细/排行动作（其余已在 extra_resources.go 定义）
	ActionIDDaoZhengSkillBookPanel  uint32 = 0x037D0008 // 893/8  skill_book_panel
	ActionIDDaoZhengSkillBookActive uint32 = 0x037D0009 // 893/9  skill_book_active_node [Int node_id]
	ActionIDDaoZhengSkillBookReset  uint32 = 0x037D000A // 893/10 skill_book_reset_season
	ActionIDDaoZhengCollectionInfo  uint32 = 0x037D000D // 893/13 collection_panel
	ActionIDDaoZhengGetRank         uint32 = 0x037D0010 // 893/16 get_rank
)

// Mod 892 状态与结果码常量 (Mod_XianYiDaoZheng_Base)
const (
	XianYiStatusSelectDifficulty uint8 = 0
	XianYiStatusSelectEnv        uint8 = 1
	XianYiStatusPrepare          uint8 = 2
	XianYiStatusSelectStrategy   uint8 = 3
	XianYiStatusPassChoice       uint8 = 4

	XianYiSuccess          uint8 = 5
	XianYiFailed           uint8 = 6
	XianYiFuncNotOpen      uint8 = 7
	XianYiNotInRaceStart   uint8 = 8
	XianYiAlreadyInGame    uint8 = 9
	XianYiDifficultyError  uint8 = 10
	XianYiDifficultyLocked uint8 = 11
	XianYiNotInGame        uint8 = 12
	XianYiStatusError      uint8 = 13
	XianYiTimesLimit       uint8 = 14
	XianYiChoiceError      uint8 = 15
	XianYiIDError          uint8 = 16
	XianYiWrongZone        uint8 = 17
	XianYiPosOccupied      uint8 = 18
	XianYiPopFull          uint8 = 19
	XianYiSameYiZiOnBoard  uint8 = 20
	XianYiBenchFull        uint8 = 21
	XianYiBenchNotEnough   uint8 = 22
	XianYiEquipSlotFull     uint8 = 23
	XianYiEquipDupBond      uint8 = 24
	XianYiNoReforge         uint8 = 25
	XianYiNoEquip           uint8 = 26
	XianYiNoDismantle       uint8 = 27
	XianYiBagFull           uint8 = 28
	XianYiNoYiZiInFront     uint8 = 29
	XianYiShopClosed        uint8 = 30
	XianYiCoinNotEnough     uint8 = 31
	XianYiShopEmpty         uint8 = 32
	XianYiLevelMax          uint8 = 33
	XianYiMergeError        uint8 = 34

	// 区域常量 (XianYiDaoZhengData)
	XianYiZoneBench  int8 = 0
	XianYiZoneFront  int8 = 1
	XianYiZoneAssist int8 = 2

	// 过关结算选项 (XianYiDaoZhengWinView)
	XianYiFinishSettle  int8 = 0
	XianYiFinishEndless int8 = 1

	// 宝箱类型
	XianYiBoxRandom   int32 = 1
	XianYiBoxSelected int32 = 2
	XianYiBoxOverflow int32 = 3

	// 特殊弈子类型（玲珑幻象不可装备/下阵）
	XianYiTypeLingLong int32 = 43

	// 周积分上限
	XianYiOutsideWeekScoreLimit int32 = 10000
	XianYiDiffRewardGapMax      int32 = 10

	// Mod 893 结果码补充
	DaoZhengFuncNotOpen   uint8 = 6
	DaoZhengNoAward       uint8 = 7
	DaoZhengPackageFull   uint8 = 8
	DaoZhengFailed        uint8 = 9
	DaoZhengAlreadyGet    uint8 = 10
	DaoZhengCanNotGet     uint8 = 11
	DaoZhengAlreadyActive uint8 = 12
	DaoZhengNotActivePre  uint8 = 13
	DaoZhengNotEnoughItem uint8 = 14
)

func XianYiResultName(code uint8) string {
	switch code {
	case XianYiSuccess:
		return "成功"
	case XianYiFailed:
		return "失败"
	case XianYiFuncNotOpen:
		return "功能未开放"
	case XianYiNotInRaceStart:
		return "不在赛季开放期"
	case XianYiAlreadyInGame:
		return "已在对局中"
	case XianYiDifficultyError:
		return "难度参数错误"
	case XianYiDifficultyLocked:
		return "难度未解锁"
	case XianYiNotInGame:
		return "不在对局中"
	case XianYiStatusError:
		return "阶段状态不匹配"
	case XianYiTimesLimit:
		return "次数受限"
	case XianYiChoiceError:
		return "选项错误"
	case XianYiIDError:
		return "ID错误"
	case XianYiWrongZone:
		return "区域错误"
	case XianYiPosOccupied:
		return "位置已占用"
	case XianYiPopFull:
		return "人口已满"
	case XianYiSameYiZiOnBoard:
		return "同名弈子已上阵"
	case XianYiBenchFull:
		return "备战席已满"
	case XianYiBenchNotEnough:
		return "备战席不足"
	case XianYiEquipSlotFull:
		return "装备槽已满"
	case XianYiEquipDupBond:
		return "重复羁绊装备"
	case XianYiBagFull:
		return "装备背包已满"
	case XianYiNoYiZiInFront:
		return "主战区无弈子"
	case XianYiShopClosed:
		return "商店已关闭"
	case XianYiCoinNotEnough:
		return "金币不足"
	case XianYiShopEmpty:
		return "商店槽位为空"
	case XianYiLevelMax:
		return "已达满级"
	case XianYiMergeError:
		return "合成错误"
	default:
		return fmt.Sprintf("代码(%d)", code)
	}
}

// ── Mod 892 Builders ────────────────────────────────────────────────────────

func BuildXianYiGetStatusPacket() *Packet         { return NewPacket(ActionIDXianYiGetStatus, nil) }
func BuildXianYiGetDifficultyInfoPacket() *Packet { return NewPacket(ActionIDXianYiGetDifficultyInfo, nil) }
func BuildXianYiSelectDifficultyPacket(diffID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(diffID)
	return NewPacket(ActionIDXianYiSelectDifficulty, w.Bytes())
}
func BuildXianYiGetEnvPacket() *Packet     { return NewPacket(ActionIDXianYiGetEnv, nil) }
func BuildXianYiRefreshEnvPacket() *Packet { return NewPacket(ActionIDXianYiRefreshEnv, nil) }
func BuildXianYiSelectEnvPacket(envID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(envID)
	return NewPacket(ActionIDXianYiSelectEnv, w.Bytes())
}
func BuildXianYiMainPanelInfoPacket() *Packet { return NewPacket(ActionIDXianYiMainPanelInfo, nil) }
func BuildXianYiRefreshStrategyPacket(index int32) *Packet {
	w := NewWriter()
	w.WriteInt32(index)
	return NewPacket(ActionIDXianYiRefreshStrategy, w.Bytes())
}
func BuildXianYiMoveYiZiPacket(playerYiZiID int32, zone, pos int8) *Packet {
	w := NewWriter()
	w.WriteInt32(playerYiZiID)
	w.WriteInt8(zone)
	w.WriteInt8(pos)
	return NewPacket(ActionIDXianYiMoveYiZi, w.Bytes())
}
func BuildXianYiEquipItemPacket(playerYiZiID, playerEquipID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerEquipID)
	w.WriteInt32(playerYiZiID)
	return NewPacket(ActionIDXianYiEquipItem, w.Bytes())
}
func BuildXianYiUseReforgePacket(playerEquipID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerEquipID)
	return NewPacket(ActionIDXianYiUseReforge, w.Bytes())
}
func BuildXianYiUseDismantlePacket(playerYiZiID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerYiZiID)
	return NewPacket(ActionIDXianYiUseDismantle, w.Bytes())
}
func BuildXianYiSelectStrategyPacket(index int32) *Packet {
	w := NewWriter()
	w.WriteInt32(index)
	return NewPacket(ActionIDXianYiSelectStrategy, w.Bytes())
}
func BuildXianYiStartChallengePacket() *Packet { return NewPacket(ActionIDXianYiStartChallenge, nil) }
func BuildXianYiQuitGamePacket() *Packet       { return NewPacket(ActionIDXianYiQuitGame, nil) }
func BuildXianYiFinishGamePacket(choice int8) *Packet {
	w := NewWriter()
	w.WriteInt8(choice)
	return NewPacket(ActionIDXianYiFinishGame, w.Bytes())
}
func BuildXianYiOpenChestPacket(boxID, itemID, selectItemID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(boxID)
	w.WriteInt32(itemID)
	w.WriteInt32(selectItemID)
	return NewPacket(ActionIDXianYiOpenChest, w.Bytes())
}
func BuildXianYiGetShopInfoPacket() *Packet { return NewPacket(ActionIDXianYiGetShopInfo, nil) }
func BuildXianYiRefreshShopPacket() *Packet { return NewPacket(ActionIDXianYiRefreshShop, nil) }
func BuildXianYiLockShopPacket(lock int8) *Packet {
	w := NewWriter()
	w.WriteInt8(lock)
	return NewPacket(ActionIDXianYiLockShop, w.Bytes())
}
func BuildXianYiBuyYiZiPacket(gridID int8) *Packet {
	w := NewWriter()
	w.WriteInt8(gridID)
	return NewPacket(ActionIDXianYiBuyYiZi, w.Bytes())
}
func BuildXianYiSellYiZiPacket(playerYiZiID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerYiZiID)
	return NewPacket(ActionIDXianYiSellYiZi, w.Bytes())
}
func BuildXianYiBuyExpPacket() *Packet { return NewPacket(ActionIDXianYiBuyExp, nil) }
func BuildXianYiAckEnterRoundPacket() *Packet { return NewPacket(ActionIDXianYiAckEnterRound, nil) }
func BuildXianYiMergeEquipPacket(equipID1, equipID2 int32) *Packet {
	w := NewWriter()
	w.WriteInt32(equipID1)
	w.WriteInt32(equipID2)
	return NewPacket(ActionIDXianYiMergeEquip, w.Bytes())
}

// ── Mod 893 Extension Builders ──────────────────────────────────────────────

func BuildDaoZhengSkillBookPanelPacket() *Packet { return NewPacket(ActionIDDaoZhengSkillBookPanel, nil) }
func BuildDaoZhengSkillBookActivePacket(nodeID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(nodeID)
	return NewPacket(ActionIDDaoZhengSkillBookActive, w.Bytes())
}
func BuildDaoZhengSkillBookResetPacket() *Packet { return NewPacket(ActionIDDaoZhengSkillBookReset, nil) }
func BuildDaoZhengCollectionInfoPacket() *Packet { return NewPacket(ActionIDDaoZhengCollectionInfo, nil) }

// ── Mod 893 Extension Parsers ───────────────────────────────────────────────

type DaoZhengStepInfo struct {
	NowStep  int32
	SettleTS int32
	Flag     int32
}

// ParseDaoZhengStep 解析 893/0 get_step: [Int now_step, Int settle_ts, Int flag]。
func ParseDaoZhengStep(payload []byte) (*DaoZhengStepInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	nowStep, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: step now_step: %w", err)
	}
	settleTS, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: step settle_ts: %w", err)
	}
	flag, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: step flag: %w", err)
	}
	return &DaoZhengStepInfo{NowStep: nowStep, SettleTS: settleTS, Flag: flag}, nil
}

type DaoZhengSkillBookPanel struct {
	ActiveNodes   map[int32]bool
	CommonItemNum int32
	SeasonItemNum int32
}

// ParseDaoZhengSkillBookPanel 解析 893/8 skill_book_panel: [[[Int type, [[Int node_id]]]], Int common_item_num, Int season_item_num]。
func ParseDaoZhengSkillBookPanel(payload []byte) (*DaoZhengSkillBookPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DaoZhengSkillBookPanel{ActiveNodes: make(map[int32]bool)}
	btCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: skill_book bt count: %w", err)
	}
	for i := 0; i < int(btCnt); i++ {
		if _, err := r.ReadInt32(); err != nil { // book_type
			return nil, fmt.Errorf("protocol/xianyi: skill_book type[%d]: %w", i, err)
		}
		nCnt, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: skill_book node count[%d]: %w", i, err)
		}
		for j := 0; j < int(nCnt); j++ {
			nid, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("protocol/xianyi: skill_book node[%d][%d]: %w", i, j, err)
			}
			out.ActiveNodes[nid] = true
		}
	}
	if out.CommonItemNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: skill_book common_item_num: %w", err)
	}
	if out.SeasonItemNum, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: skill_book season_item_num: %w", err)
	}
	return out, nil
}

type DaoZhengChallengeMission struct {
	Tab       int32
	MissionID int32
	Value     int32
	IsGet     bool
}

type DaoZhengChallengePanel struct {
	SettleTS int32
	Missions []DaoZhengChallengeMission
}

// ParseDaoZhengChallengePanel 解析 893/11 challenge_panel: [Int settle_ts, [[Int tab, Int red_dot, [[Int mission_id, Int value, Int is_get]]]]]。
func ParseDaoZhengChallengePanel(payload []byte) (*DaoZhengChallengePanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DaoZhengChallengePanel{}
	var err error
	if out.SettleTS, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: challenge settle_ts: %w", err)
	}
	tabCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: challenge tab count: %w", err)
	}
	for i := 0; i < int(tabCnt); i++ {
		tab, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: challenge tab[%d]: %w", i, err)
		}
		if _, err := r.ReadInt32(); err != nil { // is_red_dot
			return nil, fmt.Errorf("protocol/xianyi: challenge red_dot[%d]: %w", i, err)
		}
		mCnt, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: challenge mission count[%d]: %w", i, err)
		}
		for j := 0; j < int(mCnt); j++ {
			mid, e1 := r.ReadInt32()
			val, e2 := r.ReadInt32()
			ig, e3 := r.ReadInt32()
			if e1 != nil || e2 != nil || e3 != nil {
				return nil, fmt.Errorf("protocol/xianyi: challenge mission[%d][%d] truncated", i, j)
			}
			out.Missions = append(out.Missions, DaoZhengChallengeMission{
				Tab:       tab,
				MissionID: mid,
				Value:     val,
				IsGet:     ig != 0,
			})
		}
	}
	return out, nil
}

type DaoZhengCollectionInfo struct {
	StrategyIDs map[int32]bool
	EnvIDs      map[int32]bool
	IsRedDot    bool
}

// ParseDaoZhengCollectionInfo 解析 893/13 collection_panel: [[[Int strategy_id]], [[Int env_id]], Int is_red_dot]。
func ParseDaoZhengCollectionInfo(payload []byte) (*DaoZhengCollectionInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DaoZhengCollectionInfo{
		StrategyIDs: make(map[int32]bool),
		EnvIDs:      make(map[int32]bool),
	}
	sc, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: coll strategy count: %w", err)
	}
	for i := 0; i < int(sc); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: coll strategy[%d]: %w", i, err)
		}
		out.StrategyIDs[id] = true
	}
	ec, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: coll env count: %w", err)
	}
	for i := 0; i < int(ec); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: coll env[%d]: %w", i, err)
		}
		out.EnvIDs[id] = true
	}
	rd, err := r.ReadInt32()
	if err == nil {
		out.IsRedDot = rd != 0
	}
	return out, nil
}

type DaoZhengCollectionAward struct {
	AwardID int32
	Type    int32
	Value   int32
	IsGet   bool
}

// ParseDaoZhengCollectionAwards 解析 893/14 collection_award_panel: [[[Int award_id, Int type, Int value, Int is_get]]]。
func ParseDaoZhengCollectionAwards(payload []byte) ([]DaoZhengCollectionAward, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: coll award count: %w", err)
	}
	out := make([]DaoZhengCollectionAward, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		id, e1 := r.ReadInt32()
		tp, e2 := r.ReadInt32()
		val, e3 := r.ReadInt32()
		ig, e4 := r.ReadInt32()
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			return nil, fmt.Errorf("protocol/xianyi: coll award[%d] truncated", i)
		}
		out = append(out, DaoZhengCollectionAward{AwardID: id, Type: tp, Value: val, IsGet: ig != 0})
	}
	return out, nil
}

// ── Mod 892 Parsers ─────────────────────────────────────────────────────────

// ParseXianYiDifficultyInfo 解析 892/1 get_difficulty_info: [Int total_star]（r398-01），兼容旧版列表。
// 官方 ObjDifficulty 全 197 档严格按 unlock_need_star = (id - 1) * 3 解锁，因此 maxUnlockedDiff = total_star/3 + 1。
func ParseXianYiDifficultyInfo(payload []byte) ([]int32, error) {
	data := DecompressPayloadIfNeeded(payload)
	r := NewReader(data)
	if len(data) == 4 {
		totalStar, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: diff total_star: %w", err)
		}
		if totalStar < 0 {
			totalStar = 0
		}
		maxID := totalStar/3 + 1
		if maxID > 197 {
			maxID = 197
		}
		out := make([]int32, 0, maxID)
		for id := int32(1); id <= maxID; id++ {
			out = append(out, id)
		}
		return out, nil
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: diff count: %w", err)
	}
	out := make([]int32, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("protocol/xianyi: diff[%d]: %w", i, err)
		}
		out = append(out, id)
	}
	return out, nil
}

type XianYiEnvOption struct {
	EnvID    int32
	Selected bool
}

type XianYiEnvPanel struct {
	Options     []XianYiEnvOption
	RefreshLeft int32
}

// ParseXianYiEnv 解析 892/3 get_env: [[[Int env_id, Byte selected]], Int refresh_left]（r398-01）。
func ParseXianYiEnv(payload []byte) (*XianYiEnvPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: env count: %w", err)
	}
	out := &XianYiEnvPanel{Options: make([]XianYiEnvOption, 0, cnt)}
	for i := 0; i < int(cnt); i++ {
		id, e1 := r.ReadInt32()
		sel, e2 := r.ReadInt8()
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("protocol/xianyi: env[%d] truncated", i)
		}
		out.Options = append(out.Options, XianYiEnvOption{EnvID: id, Selected: sel != 0})
	}
	if r.Remaining() >= 4 {
		if out.RefreshLeft, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("protocol/xianyi: env refresh_left: %w", err)
		}
	} else if r.Remaining() >= 1 {
		v, e := r.ReadInt8()
		if e != nil {
			return nil, fmt.Errorf("protocol/xianyi: env refresh_left: %w", e)
		}
		out.RefreshLeft = int32(v)
	}
	return out, nil
}

type XianYiEquippedItem struct {
	PlayerEquipID int32
	ItemID        int32
	SlotID        int32
}

type XianYiUnit struct {
	PlayerYiZiID int32
	YiZiID       int32
	Star         int8
	Zone         int8 // 0=bench, 1=front, 2=assist
	Pos          int8
	Equips       []XianYiEquippedItem
	Exp          int32
}

type XianYiBagItem struct {
	PlayerEquipID int32
	ItemID        int32
}

type XianYiItemPair struct {
	ItemID  int32
	ItemNum int32
}

type XianYiLootChest struct {
	PlayerBoxID int32
	ItemID      int32
	ItemNum     int32
	StashItems  []XianYiItemPair
	Exp         int32
}

type XianYiStrategyChoice struct {
	Index       int32
	StrategyID  int32
	RefreshLeft int32
	IsSelected  bool
}

type XianYiMainPanel struct {
	GameStatus      uint8
	MaxDifficultyID int32
	NewDifficultyID int32
	NowStage        int8
	NowRound        int8
	HP              int32
	HPMax           int32
	Coin            int32
	GameLevel       int8
	GameExp         int32
	PopMax          int8
	WinStreak       int8
	EnvID           int32
	StrategyIDs     []int32
	Units           []XianYiUnit
	Bag             []XianYiBagItem
	Chests          []XianYiLootChest
	StrategyChoices []XianYiStrategyChoice
	DismantleNum    int32
	ReforgeNum      int32
	LastHPDelta     int32
	LastRemainMon   int32
	TotalGetCoin    int32
	BenchUsableNum  int8
	RoundSpentCoin  int32
	RoundAddExp     int32
	FirstEnterRound bool
	JingJie         int32
}

// ParseXianYiMainPanel 解析 892/6 main_panel_info（官方 33 字段）。
func ParseXianYiMainPanel(payload []byte) (*XianYiMainPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &XianYiMainPanel{}
	var err error

	if out.GameStatus, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: main status: %w", err)
	}
	if out.MaxDifficultyID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: main max_diff: %w", err)
	}
	if out.NewDifficultyID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: main new_diff: %w", err)
	}
	if out.NowStage, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: main stage: %w", err)
	}
	if out.NowRound, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("protocol/xianyi: main round: %w", err)
	}
	// [5] round_info: [[Byte, Int, Byte]]
	riCnt, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("protocol/xianyi: main round_info cnt: %w", err)
	}
	for i := 0; i < int(riCnt); i++ {
		if _, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt8(); err != nil {
			return nil, err
		}
	}
	if out.HP, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.HPMax, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.Coin, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.GameLevel, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	if out.GameExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.PopMax, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	if out.WinStreak, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	if out.EnvID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	// [14] strategy_ids: [[Int id, Int extra]] (r398-01)
	stCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.StrategyIDs = make([]int32, 0, stCnt)
	for i := 0; i < int(stCnt); i++ {
		v, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.StrategyIDs = append(out.StrategyIDs, v)
	}
	// [15] yi_zi_list: [[Int, Int, Byte, Byte, Byte, [[Int, Int, Int]], Int]]
	yzCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.Units = make([]XianYiUnit, 0, yzCnt)
	for i := 0; i < int(yzCnt); i++ {
		var u XianYiUnit
		if u.PlayerYiZiID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if u.YiZiID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if u.Star, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if u.Zone, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if u.Pos, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		eqCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		u.Equips = make([]XianYiEquippedItem, 0, eqCnt)
		for j := 0; j < int(eqCnt); j++ {
			peid, e1 := r.ReadInt32()
			iid, e2 := r.ReadInt32()
			sid, e3 := r.ReadInt32()
			if e1 != nil || e2 != nil || e3 != nil {
				return nil, fmt.Errorf("protocol/xianyi: unit equip truncated")
			}
			u.Equips = append(u.Equips, XianYiEquippedItem{PlayerEquipID: peid, ItemID: iid, SlotID: sid})
		}
		if u.Exp, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		// r398-01 新增 Byte + Int 扩展字段
		if _, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.Units = append(out.Units, u)
	}
	// [16] bag_list: [[Int, Int]]
	bgCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.Bag = make([]XianYiBagItem, 0, bgCnt)
	for i := 0; i < int(bgCnt); i++ {
		peid, e1 := r.ReadInt32()
		iid, e2 := r.ReadInt32()
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("protocol/xianyi: bag truncated")
		}
		out.Bag = append(out.Bag, XianYiBagItem{PlayerEquipID: peid, ItemID: iid})
	}
	// [17] loot_chest_list: [[Int, Int, Int, [[Int, Int]], Int]]
	chCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.Chests = make([]XianYiLootChest, 0, chCnt)
	for i := 0; i < int(chCnt); i++ {
		var c XianYiLootChest
		if c.PlayerBoxID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if c.ItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if c.ItemNum, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		sCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		c.StashItems = make([]XianYiItemPair, 0, sCnt)
		for j := 0; j < int(sCnt); j++ {
			id, e1 := r.ReadInt32()
			num, e2 := r.ReadInt32()
			if e1 != nil || e2 != nil {
				return nil, fmt.Errorf("protocol/xianyi: chest stash truncated")
			}
			c.StashItems = append(c.StashItems, XianYiItemPair{ItemID: id, ItemNum: num})
		}
		if c.Exp, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		out.Chests = append(out.Chests, c)
	}
	// [18] strategy_choice_list: [[Int index, Int strategy_id, Int refresh_left, Byte is_selected]] (r398-01)
	scCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.StrategyChoices = make([]XianYiStrategyChoice, 0, scCnt)
	for i := 0; i < int(scCnt); i++ {
		idx, e1 := r.ReadInt32()
		sid, e2 := r.ReadInt32()
		rl, e3 := r.ReadInt32()
		sel, e4 := r.ReadInt8()
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			return nil, fmt.Errorf("protocol/xianyi: strategy_choice truncated")
		}
		out.StrategyChoices = append(out.StrategyChoices, XianYiStrategyChoice{
			Index: idx, StrategyID: sid, RefreshLeft: rl, IsSelected: sel != 0,
		})
	}
	// [19] monster_preview: [[Int, Int, Int, Int]] (r398-01)
	mpCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(mpCnt); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
	}
	// [20..23]
	if out.DismantleNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.ReforgeNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.LastHPDelta, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.LastRemainMon, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	// [24] round_start_strategy_awards: [[Int, Int]]
	raCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(raCnt); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
	}
	// [25] ci_zhuis: [[Int]]
	czCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(czCnt); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
	}
	// [26..32]
	if out.TotalGetCoin, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.BenchUsableNum, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	// [28] special_pattern: [[Int]]
	spCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(spCnt); i++ {
		if _, err = r.ReadInt32(); err != nil {
			return nil, err
		}
	}
	if out.RoundSpentCoin, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.RoundAddExp, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	fe, err := r.ReadInt8()
	if err != nil {
		return nil, err
	}
	out.FirstEnterRound = fe != 0
	if out.JingJie, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return out, nil
}

type XianYiShopSlot struct {
	GridID int8
	YiZiID int32
}

type XianYiShopInfo struct {
	Result      uint8
	Slots       []XianYiShopSlot
	Locked      bool
	FreeRefresh int8
}

// ParseXianYiShopInfo 解析 892/18 get_shop_info: [UByte result, [[Byte grid_id, Int yi_zi_id]], Byte locked, Byte free_refresh]。
func ParseXianYiShopInfo(payload []byte) (*XianYiShopInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &XianYiShopInfo{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, err
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out.Slots = make([]XianYiShopSlot, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		gid, e1 := r.ReadInt8()
		yid, e2 := r.ReadInt32()
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("protocol/xianyi: shop slot truncated")
		}
		out.Slots = append(out.Slots, XianYiShopSlot{GridID: gid, YiZiID: yid})
	}
	lk, err := r.ReadInt8()
	if err != nil {
		return nil, err
	}
	out.Locked = lk != 0
	if out.FreeRefresh, err = r.ReadInt8(); err != nil {
		return nil, err
	}
	return out, nil
}

type XianYiFinishResult struct {
	Result        uint8
	JingJie       int32
	MatchLevel    int32
	MatchLevelExp int32
}

// ParseXianYiFinishResult 解析 892/15 quit_game 与 892/16 finish_game: [UByte result, Int jing_jie, Int match_level, Int match_level_exp]。
func ParseXianYiFinishResult(payload []byte) (*XianYiFinishResult, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	out := &XianYiFinishResult{Result: res}
	if r.Remaining() >= 12 {
		out.JingJie, _ = r.ReadInt32()
		out.MatchLevel, _ = r.ReadInt32()
		out.MatchLevelExp, _ = r.ReadInt32()
	}
	return out, nil
}

// ParseXianYiRefreshStrategy 解析 892/7 refresh_strategy: [UByte result, [[Int index, Int strategy_id, Int refresh_left, Byte is_selected]]] (r398-01)。
func ParseXianYiRefreshStrategy(payload []byte) (uint8, []XianYiStrategyChoice, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return 0, nil, err
	}
	var out []XianYiStrategyChoice
	if r.Remaining() >= 2 {
		cnt, err := r.ReadUint16()
		if err == nil {
			out = make([]XianYiStrategyChoice, 0, cnt)
			for i := 0; i < int(cnt); i++ {
				idx, e1 := r.ReadInt32()
				sid, e2 := r.ReadInt32()
				rl, e3 := r.ReadInt32()
				sel, e4 := r.ReadInt8()
				if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
					break
				}
				out = append(out, XianYiStrategyChoice{Index: idx, StrategyID: sid, RefreshLeft: rl, IsSelected: sel != 0})
			}
		}
	}
	return res, out, nil
}
