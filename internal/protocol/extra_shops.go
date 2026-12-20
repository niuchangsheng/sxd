package protocol

import (
	"fmt"
	"sync"
)

// ============================================================================
// 1. 云游商店（新游历商店 Mod_NewStTravelShop_Base, Module 516, 主服协议）
// ============================================================================
const (
	ActionIDNewStTravelShopPanel  uint32 = 0x02040000 // 516/0 get_panel_info
	ActionIDNewStTravelShopBuy    uint32 = 0x02040001 // 516/1 buy_item
	ActionIDNewStTravelShopStatus uint32 = 0x02040003 // 516/3 activity_status

	NewStTravelMoneyIngot   int32 = 3 // 元宝（红线禁购）
	NewStTravelMoneyDaoYuan int32 = 4 // 道缘
	NewStTravelMoneyCoin    int32 = 5 // 铜钱

	NewStTravelResultSuccess        uint8 = 0
	NewStTravelResultErrorID        uint8 = 1
	NewStTravelResultCountLimit     uint8 = 2
	NewStTravelResultSellOut        uint8 = 3
	NewStTravelResultChaosPackFull  uint8 = 4
	NewStTravelResultItemPackFull   uint8 = 5
	NewStTravelResultFunLimit       uint8 = 6
	NewStTravelResultNotEnoughIngot uint8 = 7
	NewStTravelResultNotEnoughCoins uint8 = 8
	NewStTravelResultNotEnoughDY    uint8 = 9
	NewStTravelResultFailed         uint8 = 10
)

type NewStTravelShopGood struct {
	ShopID     int32
	ItemID     int32
	Name       string
	ItemCount  int32
	MoneyType  int32 // 3=元宝(禁购) 4=道缘 5=铜钱
	Price      int32
	LimitCount int32
	NeedFuncID int32
}

// NewStTravelShopCatalog 官方 data/gamedata.db :: newShopGoods 全部 19 项（含元宝档用于 UI 锁定拦截）。
var NewStTravelShopCatalog = []NewStTravelShopGood{
	{ShopID: 1, ItemID: 2395, Name: "内丹", ItemCount: 1, MoneyType: 5, Price: 500000, LimitCount: 50, NeedFuncID: 104},
	{ShopID: 2, ItemID: 1740, Name: "境界点", ItemCount: 1, MoneyType: 5, Price: 500000, LimitCount: 40, NeedFuncID: 54},
	{ShopID: 3, ItemID: 347, Name: "黄玉牌", ItemCount: 1, MoneyType: 5, Price: 200000, LimitCount: 50, NeedFuncID: 0},
	{ShopID: 4, ItemID: 1743, Name: "仙令", ItemCount: 1, MoneyType: 5, Price: 100000, LimitCount: 200, NeedFuncID: 0},
	{ShopID: 5, ItemID: 2397, Name: "鸿蒙紫气", ItemCount: 1, MoneyType: 4, Price: 60, LimitCount: 20, NeedFuncID: 138},
	{ShopID: 6, ItemID: 5323, Name: "育灵丹", ItemCount: 1, MoneyType: 4, Price: 400, LimitCount: 3, NeedFuncID: 180},
	{ShopID: 7, ItemID: 2010, Name: "永恒灵宝", ItemCount: 1, MoneyType: 4, Price: 1500, LimitCount: 1, NeedFuncID: 96},
	{ShopID: 8, ItemID: 8161, Name: "金龙逆鳞", ItemCount: 1, MoneyType: 4, Price: 200, LimitCount: 20, NeedFuncID: 0},
	{ShopID: 9, ItemID: 4099, Name: "真元", ItemCount: 1, MoneyType: 4, Price: 80, LimitCount: 20, NeedFuncID: 146},
	{ShopID: 10, ItemID: 4431, Name: "轮回石", ItemCount: 1, MoneyType: 3, Price: 300, LimitCount: 1, NeedFuncID: 153},
	{ShopID: 11, ItemID: 6499, Name: "星石", ItemCount: 1, MoneyType: 3, Price: 60, LimitCount: 3, NeedFuncID: 0},
	{ShopID: 12, ItemID: 8359, Name: "冥想玉简", ItemCount: 1, MoneyType: 3, Price: 200, LimitCount: 5, NeedFuncID: 0},
	{ShopID: 13, ItemID: 9805, Name: "仙幽令", ItemCount: 1, MoneyType: 3, Price: 500, LimitCount: 1, NeedFuncID: 0},
	{ShopID: 14, ItemID: 9804, Name: "特殊资源自选包", ItemCount: 1, MoneyType: 3, Price: 600, LimitCount: 1, NeedFuncID: 0},
	{ShopID: 15, ItemID: 3693, Name: "皓月灵宝", ItemCount: 1, MoneyType: 3, Price: 800, LimitCount: 2, NeedFuncID: 96},
	{ShopID: 16, ItemID: 4612, Name: "仙丹小礼包", ItemCount: 1, MoneyType: 3, Price: 250, LimitCount: 1, NeedFuncID: 0},
	{ShopID: 17, ItemID: 9093, Name: "寻宝司南", ItemCount: 1, MoneyType: 3, Price: 120, LimitCount: 5, NeedFuncID: 0},
	{ShopID: 18, ItemID: 3055, Name: "五级魔石", ItemCount: 1, MoneyType: 3, Price: 180, LimitCount: 5, NeedFuncID: 130},
	{ShopID: 19, ItemID: 9761, Name: "高级幻灵丹", ItemCount: 1, MoneyType: 3, Price: 120, LimitCount: 5, NeedFuncID: 0},
}

var newStTravelGoodByShopID = func() map[int32]NewStTravelShopGood {
	m := make(map[int32]NewStTravelShopGood, len(NewStTravelShopCatalog))
	for _, g := range NewStTravelShopCatalog {
		m[g.ShopID] = g
	}
	return m
}()

func GetNewStTravelShopGood(shopID int32) (NewStTravelShopGood, bool) {
	g, ok := newStTravelGoodByShopID[shopID]
	return g, ok
}

type NewStTravelShopEntry struct {
	ShopID         int32
	LeftCount      int32
	HasBuyCount    int32
	IsOpenFunction int32
}

type NewStTravelShopPanel struct {
	DaoYuan int32
	Items   []NewStTravelShopEntry
}

func BuildNewStTravelShopPanelPacket() *Packet {
	return NewPacket(ActionIDNewStTravelShopPanel, nil)
}

func ParseNewStTravelShopPanel(payload []byte) (*NewStTravelShopPanel, error) {
	r := NewReader(payload)
	dy, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read travel shop dao_yuan: %w", err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read travel shop list len: %w", err)
	}
	items := make([]NewStTravelShopEntry, 0, n)
	for i := 0; i < int(n); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		left, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		bought, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		openFn, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		items = append(items, NewStTravelShopEntry{
			ShopID:         id,
			LeftCount:      left,
			HasBuyCount:    bought,
			IsOpenFunction: openFn,
		})
	}
	return &NewStTravelShopPanel{DaoYuan: dy, Items: items}, nil
}

func BuildNewStTravelShopBuyPacket(shopID, count int32) *Packet {
	w := NewWriter()
	w.WriteInt32(shopID)
	w.WriteInt32(count)
	return NewPacket(ActionIDNewStTravelShopBuy, w.Bytes())
}

func ParseNewStTravelShopBuyResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	return r.ReadUint8()
}

// ============================================================================
// 2. 圣域竞技场商店（Mod_SaSuperSport_Base, Module 384/4-5, 圣域协议, 动态列表）
// ============================================================================

type SaSuperSportShopGood struct {
	GoodsID      int32
	ItemID       int32
	Count        int32
	UseCount     int32
	TotalCount   int32
	NeedShengHun int32
}

type SaSuperSportShopInfo struct {
	ShengHun int32
	Items    []SaSuperSportShopGood
}

func BuildSaSuperSportShopInfoPacket() *Packet {
	return NewPacket(ActionIDSaSuperSportShopInfo, nil)
}

func ParseSaSuperSportShopInfo(payload []byte) (*SaSuperSportShopInfo, error) {
	r := NewReader(payload)
	sh, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read sheng_hun: %w", err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read sa_super_sport shop len: %w", err)
	}
	items := make([]SaSuperSportShopGood, 0, n)
	for i := 0; i < int(n); i++ {
		gid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		iid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		cnt, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		used, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		total, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		price, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		items = append(items, SaSuperSportShopGood{
			GoodsID:      gid,
			ItemID:       iid,
			Count:        cnt,
			UseCount:     used,
			TotalCount:   total,
			NeedShengHun: price,
		})
	}
	return &SaSuperSportShopInfo{ShengHun: sh, Items: items}, nil
}

func BuildSaSuperSportBuyPacket(goodsID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(goodsID)
	return NewPacket(ActionIDSaSuperSportBuy, w.Bytes())
}

func ParseSaSuperSportBuyResult(payload []byte) (code uint8, remainShengHun, goodsID, newUseCount int32, err error) {
	r := NewReader(payload)
	code, err = r.ReadUint8()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if r.Remaining() >= 4 {
		remainShengHun, _ = r.ReadInt32()
	}
	if r.Remaining() >= 4 {
		goodsID, _ = r.ReadInt32()
	}
	if r.Remaining() >= 4 {
		newUseCount, _ = r.ReadInt32()
	}
	return code, remainShengHun, goodsID, newUseCount, nil
}

// ============================================================================
// 3. 界渊之战积分商店（Mod_AbyssClash_Base, Module 818/7-8, 仙界跨服协议）
// ============================================================================

type AbyssClashShopGood struct {
	ShopID     int32
	ItemID     int32
	Name       string
	ItemNum    int32
	ScorePrice int32
	Limit      int32
}

// AbyssClashShopCatalog 官方 Main.swf :: AbyssClashType.objScoreExchange 全部 9 项（严格 0 元宝）。
var AbyssClashShopCatalog = []AbyssClashShopGood{
	{ShopID: 1, ItemID: 10304, Name: "虚空无相功残卷", ItemNum: 1, ScorePrice: 800, Limit: 10},
	{ShopID: 2, ItemID: 10305, Name: "虚空灭影法残卷", ItemNum: 1, ScorePrice: 500, Limit: 20},
	{ShopID: 3, ItemID: 10306, Name: "虚空魔焰诀残卷", ItemNum: 1, ScorePrice: 300, Limit: 50},
	{ShopID: 4, ItemID: 1411, Name: "女娲石碎片", ItemNum: 1, ScorePrice: 200, Limit: 20},
	{ShopID: 5, ItemID: 8643, Name: "随机功法残卷", ItemNum: 1, ScorePrice: 400, Limit: 50},
	{ShopID: 6, ItemID: 3050, Name: "魔石碎片", ItemNum: 1, ScorePrice: 4, Limit: 5000},
	{ShopID: 7, ItemID: 7892, Name: "盘古魂碎片", ItemNum: 1, ScorePrice: 400, Limit: 20},
	{ShopID: 8, ItemID: 1842, Name: "太极灵宝", ItemNum: 1, ScorePrice: 600, Limit: 50},
	{ShopID: 9, ItemID: 8700, Name: "冥想玄简", ItemNum: 1, ScorePrice: 7500, Limit: 2},
}

var abyssShopByItemID = func() map[int32]AbyssClashShopGood {
	m := make(map[int32]AbyssClashShopGood, len(AbyssClashShopCatalog))
	for _, g := range AbyssClashShopCatalog {
		m[g.ItemID] = g
	}
	return m
}()

func GetAbyssClashShopGood(itemID int32) (AbyssClashShopGood, bool) {
	g, ok := abyssShopByItemID[itemID]
	return g, ok
}

type AbyssClashStoreEntry struct {
	ShopID int32
	Num    int32 // 已兑换次数
	IsMax  int32 // 1 表示功法等已满不可再兑
}

type AbyssClashStoreInfo struct {
	Entries map[int32]AbyssClashStoreEntry
	Score   int32
	EndTS   int32
}

func BuildAbyssClashScoreStorePacket() *Packet {
	return NewPacket(ActionIDAbyssClashScoreStore, nil)
}

func ParseAbyssClashScoreStore(payload []byte) (*AbyssClashStoreInfo, error) {
	r := NewReader(payload)
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read abyss store len: %w", err)
	}
	entries := make(map[int32]AbyssClashStoreEntry, n)
	for i := 0; i < int(n); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		num, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		isMax, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		entries[id] = AbyssClashStoreEntry{ShopID: id, Num: num, IsMax: isMax}
	}
	score, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read abyss score: %w", err)
	}
	var endTS int32
	if r.Remaining() >= 4 {
		endTS, _ = r.ReadInt32()
	}
	return &AbyssClashStoreInfo{Entries: entries, Score: score, EndTS: endTS}, nil
}

func BuildAbyssClashScoreExchangePacket(shopID, count int32) *Packet {
	w := NewWriter()
	w.WriteInt32(shopID)
	w.WriteInt32(count)
	return NewPacket(ActionIDAbyssClashScoreExchange, w.Bytes())
}

func ParseAbyssClashScoreExchangeResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	return r.ReadUint8()
}

// ============================================================================
// 4. 无尽龙域商店（Mod_DragonAreaShop_Base, Module 534/1-4, 主服/圣域协议）
// ============================================================================
const (
	ActionIDDragonAreaBlessingPanel  uint32 = 0x02160001 // 534/1 blessing_panel
	ActionIDDragonAreaEnableBlessing uint32 = 0x02160002 // 534/2 enable_blessing
	ActionIDDragonAreaLuckyDayPanel  uint32 = 0x02160003 // 534/3 lucky_day_panel
	ActionIDDragonAreaCallLuckyDay   uint32 = 0x02160004 // 534/4 call_lucky_day

	DragonAreaShopResultSuccess   uint8 = 0
	DragonAreaShopResultFailed    uint8 = 1
	DragonAreaShopResultNoCoin    uint8 = 2
	DragonAreaShopResultIsEnable  uint8 = 3
	DragonAreaShopResultIsCall    uint8 = 4
	DragonAreaShopResultDuplicate uint8 = 5

	// SyntheticID 基址（远大于 gamedata.db max item_id=11310，绝不冲突）
	DragonAreaBlessingSyntheticBase int32 = 910000
	DragonAreaLuckyDaySyntheticBase int32 = 920000
	StUnionCardSoulSyntheticBase    int32 = 930000
)

type DragonAreaBlessingGood struct {
	BlessingID  int32
	SyntheticID int32
	Name        string
	Sign        string
	Desc        string
	Cost        int32
}

type DragonAreaLuckyDayGood struct {
	DayID       int32
	SyntheticID int32
	Name        string
	Sign        string
	Cost        int32
}

var DragonAreaBlessingCatalog = []DragonAreaBlessingGood{
	{BlessingID: 1, SyntheticID: 910001, Name: "五行天仪祝福", Sign: "WuXingTianYi", Desc: "五行天仪元宝转动必出中级碎片", Cost: 300},
	{BlessingID: 2, SyntheticID: 910002, Name: "猎妖祝福", Sign: "LieYao", Desc: "元宝猎妖价格8折", Cost: 200},
	{BlessingID: 3, SyntheticID: 910003, Name: "混沌虚空祝福", Sign: "HunDunXuKong", Desc: "混沌虚空中混沌灵液数量2倍", Cost: 200},
	{BlessingID: 4, SyntheticID: 910004, Name: "圣器淬炼祝福", Sign: "ShenQiCuiLian", Desc: "淬炼池每次淬炼/提炼成功概率提升10%", Cost: 300},
	{BlessingID: 5, SyntheticID: 910005, Name: "练功房祝福", Sign: "LianGongFang", Desc: "练功房产出经验加成8倍", Cost: 200},
	{BlessingID: 6, SyntheticID: 910006, Name: "神龙上供祝福", Sign: "ShenLongShangGong", Desc: "神龙上供中高级上供中全部火龙珠均为升级为烈火龙珠", Cost: 300},
	{BlessingID: 7, SyntheticID: 910007, Name: "幻境修炼祝福", Sign: "HuanJinXiuLian", Desc: "在幻境/天境修炼挑战中，可无视战场效果", Cost: 200},
}

var DragonAreaLuckyDayCatalog = []DragonAreaLuckyDayGood{
	{DayID: 3, SyntheticID: 920003, Name: "神兵（幸运日）", Sign: "magic_arms", Cost: 500},
	{DayID: 4, SyntheticID: 920004, Name: "主角成仙（幸运日）", Sign: "become_immortal", Cost: 500},
	{DayID: 5, SyntheticID: 920005, Name: "混沌虚空（幸运日）", Sign: "space_find", Cost: 500},
	{DayID: 7, SyntheticID: 920007, Name: "金丹（幸运日）", Sign: "golden_dan", Cost: 500},
	{DayID: 8, SyntheticID: 920008, Name: "五行天仪（幸运日）", Sign: "laba", Cost: 500},
	{DayID: 9, SyntheticID: 920009, Name: "猎妖（幸运日）", Sign: "hunt_demon", Cost: 500},
	{DayID: 10, SyntheticID: 920010, Name: "宠物房（幸运日）", Sign: "courtyard_pet", Cost: 500},
	{DayID: 11, SyntheticID: 920011, Name: "觉醒禁地之书（幸运日）", Sign: "awake_forbidden", Cost: 500},
	{DayID: 12, SyntheticID: 920012, Name: "至尊培养（幸运日）", Sign: "extreme_training", Cost: 500},
	{DayID: 13, SyntheticID: 920013, Name: "五福临门（幸运日）", Sign: "five_blessings", Cost: 500},
	{DayID: 14, SyntheticID: 920014, Name: "结缘石宝箱（幸运日）", Sign: "link_fate_box", Cost: 500},
	{DayID: 15, SyntheticID: 920015, Name: "神兵冶炼（幸运日）", Sign: "magic_arms_addition", Cost: 500},
	{DayID: 16, SyntheticID: 920016, Name: "失却之阵（幸运日）", Sign: "lost_deploy", Cost: 500},
	{DayID: 17, SyntheticID: 920017, Name: "坐骑购买或兑换（幸运日）", Sign: "mount_buy_or_exchange", Cost: 500},
	{DayID: 18, SyntheticID: 920018, Name: "天缘宝箱（幸运日）", Sign: "partner_link_box", Cost: 500},
	{DayID: 20, SyntheticID: 920020, Name: "兵法（幸运日）", Sign: "tactics", Cost: 500},
	{DayID: 21, SyntheticID: 920021, Name: "劫镖幸运日（幸运日）", Sign: "rob_money", Cost: 500},
	{DayID: 22, SyntheticID: 920022, Name: "符石宝殿幸运日（幸运日）", Sign: "fu_shi_hall", Cost: 500},
	{DayID: 24, SyntheticID: 920024, Name: "幻境修炼幸运日（幸运日）", Sign: "partner_practice", Cost: 500},
	{DayID: 27, SyntheticID: 920027, Name: "法力星图（幸运日）", Sign: "falixingtu", Cost: 500},
	{DayID: 28, SyntheticID: 920028, Name: "秘宝商铺（幸运日）", Sign: "mibaoshangpu", Cost: 500},
}

var dragonBlessingBySynth = func() map[int32]DragonAreaBlessingGood {
	m := make(map[int32]DragonAreaBlessingGood, len(DragonAreaBlessingCatalog))
	for _, g := range DragonAreaBlessingCatalog {
		m[g.SyntheticID] = g
	}
	return m
}()

var dragonLuckyDayBySynth = func() map[int32]DragonAreaLuckyDayGood {
	m := make(map[int32]DragonAreaLuckyDayGood, len(DragonAreaLuckyDayCatalog))
	for _, g := range DragonAreaLuckyDayCatalog {
		m[g.SyntheticID] = g
	}
	return m
}()

func GetDragonAreaBlessingGood(syntheticID int32) (DragonAreaBlessingGood, bool) {
	g, ok := dragonBlessingBySynth[syntheticID]
	return g, ok
}

func GetDragonAreaLuckyDayGood(syntheticID int32) (DragonAreaLuckyDayGood, bool) {
	g, ok := dragonLuckyDayBySynth[syntheticID]
	return g, ok
}

type DragonAreaBlessingPanel struct {
	Result        uint8
	Coin          int32
	CoinLimit     int32
	ExpireByID    map[int32]int32
	IsDragonClear int32
}

type DragonAreaLuckyDayEntry struct {
	DayID      int32
	IsEnable   int32
	ExpireTime int32
}

type DragonAreaLuckyDayPanel struct {
	Result    uint8
	Coin      int32
	CoinLimit int32
	Entries   map[int32]DragonAreaLuckyDayEntry
}

func BuildDragonAreaBlessingPanelPacket() *Packet {
	return NewPacket(ActionIDDragonAreaBlessingPanel, nil)
}

func ParseDragonAreaBlessingPanel(payload []byte) (*DragonAreaBlessingPanel, error) {
	r := NewReader(payload)
	res, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	out := &DragonAreaBlessingPanel{Result: res, ExpireByID: make(map[int32]int32)}
	if r.Remaining() < 8 {
		return out, nil
	}
	out.Coin, _ = r.ReadInt32()
	out.CoinLimit, _ = r.ReadInt32()
	n, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	for i := 0; i < int(n); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		exp, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		out.ExpireByID[id] = exp
	}
	if r.Remaining() >= 4 {
		out.IsDragonClear, _ = r.ReadInt32()
	}
	return out, nil
}

func BuildDragonAreaEnableBlessingPacket(blessingID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(blessingID)
	return NewPacket(ActionIDDragonAreaEnableBlessing, w.Bytes())
}

func ParseDragonAreaActionResult(payload []byte) (code uint8, coinLeft, expireTime int32, err error) {
	r := NewReader(payload)
	code, err = r.ReadUint8()
	if err != nil {
		return 0, 0, 0, err
	}
	if r.Remaining() >= 4 {
		coinLeft, _ = r.ReadInt32()
	}
	if r.Remaining() >= 4 {
		expireTime, _ = r.ReadInt32()
	}
	return code, coinLeft, expireTime, nil
}

func BuildDragonAreaLuckyDayPanelPacket() *Packet {
	return NewPacket(ActionIDDragonAreaLuckyDayPanel, nil)
}

func ParseDragonAreaLuckyDayPanel(payload []byte) (*DragonAreaLuckyDayPanel, error) {
	r := NewReader(payload)
	res, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	out := &DragonAreaLuckyDayPanel{Result: res, Entries: make(map[int32]DragonAreaLuckyDayEntry)}
	if r.Remaining() < 8 {
		return out, nil
	}
	out.Coin, _ = r.ReadInt32()
	out.CoinLimit, _ = r.ReadInt32()
	n, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	for i := 0; i < int(n); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		en, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		exp, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		out.Entries[id] = DragonAreaLuckyDayEntry{DayID: id, IsEnable: en, ExpireTime: exp}
	}
	return out, nil
}

func BuildDragonAreaCallLuckyDayPacket(dayID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(dayID)
	return NewPacket(ActionIDDragonAreaCallLuckyDay, w.Bytes())
}

// ============================================================================
// 5. 山海商店（Mod_StShanhaiRelic_Base, Module 467/28-29, 仙界跨服协议）
// ============================================================================
const (
	ActionIDStShanhaiShopPanel uint32 = 0x01D3001C // 467/28 shop_panel
	ActionIDStShanhaiShopBuy   uint32 = 0x01D3001D // 467/29 buy_shop_item

	StShanhaiResultSuccess      uint8 = 4
	StShanhaiResultFailed       uint8 = 5
	StShanhaiResultMaxBuy       uint8 = 10
	StShanhaiResultItemPackFull uint8 = 22
	StShanhaiResultNoStone      uint8 = 23
)

type StShanhaiShopGood struct {
	ShopID     int32
	ItemID     int32
	Name       string
	ItemNum    int32
	StonePrice int32
	Limit      int32
}

// StShanhaiShopCatalog 官方 data/gamedata.db :: StShanhaiShop 全部 14 项（纯山海石，0 元宝）。
var StShanhaiShopCatalog = []StShanhaiShopGood{
	{ShopID: 1, ItemID: 4431, Name: "轮回石", ItemNum: 1, StonePrice: 50, Limit: 2},
	{ShopID: 2, ItemID: 5182, Name: "命宫", ItemNum: 1, StonePrice: 50, Limit: 2},
	{ShopID: 3, ItemID: 5852, Name: "一品神器包", ItemNum: 1, StonePrice: 50, Limit: 2},
	{ShopID: 4, ItemID: 4611, Name: "元气丹小礼包", ItemNum: 1, StonePrice: 25, Limit: 3},
	{ShopID: 5, ItemID: 4954, Name: "血魂石", ItemNum: 1, StonePrice: 25, Limit: 3},
	{ShopID: 6, ItemID: 6499, Name: "星石", ItemNum: 1, StonePrice: 15, Limit: 3},
	{ShopID: 7, ItemID: 3054, Name: "四级魔石", ItemNum: 1, StonePrice: 10, Limit: 3},
	{ShopID: 8, ItemID: 4641, Name: "幻世卡魂包", ItemNum: 1, StonePrice: 10, Limit: 5},
	{ShopID: 9, ItemID: 2407, Name: "超级火龙珠", ItemNum: 5, StonePrice: 10, Limit: 5},
	{ShopID: 10, ItemID: 5398, Name: "高级进阶丹", ItemNum: 2, StonePrice: 10, Limit: 3},
	{ShopID: 11, ItemID: 2397, Name: "鸿蒙紫气", ItemNum: 10, StonePrice: 8, Limit: 5},
	{ShopID: 12, ItemID: 1740, Name: "境界点", ItemNum: 10, StonePrice: 5, Limit: 5},
	{ShopID: 13, ItemID: 347, Name: "黄玉牌", ItemNum: 50, StonePrice: 3, Limit: 20},
	{ShopID: 14, ItemID: 3706, Name: "星魂", ItemNum: 20, StonePrice: 1, Limit: 20},
}

var stShanhaiByItemID = func() map[int32]StShanhaiShopGood {
	m := make(map[int32]StShanhaiShopGood, len(StShanhaiShopCatalog))
	for _, g := range StShanhaiShopCatalog {
		m[g.ItemID] = g
	}
	return m
}()

func GetStShanhaiShopGood(itemID int32) (StShanhaiShopGood, bool) {
	g, ok := stShanhaiByItemID[itemID]
	return g, ok
}

type StShanhaiShopPanel struct {
	Result       uint8
	BuyTimesByID map[int32]int32 // shop_id -> buy_times
}

func BuildStShanhaiShopPanelPacket() *Packet {
	return NewPacket(ActionIDStShanhaiShopPanel, nil)
}

func ParseStShanhaiShopPanel(payload []byte) (*StShanhaiShopPanel, error) {
	r := NewReader(payload)
	res, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	out := &StShanhaiShopPanel{Result: res, BuyTimesByID: make(map[int32]int32)}
	if r.Remaining() < 2 {
		return out, nil
	}
	n, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	for i := 0; i < int(n); i++ {
		id, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		bt, err := r.ReadInt32()
		if err != nil {
			return out, err
		}
		out.BuyTimesByID[id] = bt
	}
	return out, nil
}

func BuildStShanhaiShopBuyPacket(shopID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(shopID)
	return NewPacket(ActionIDStShanhaiShopBuy, w.Bytes())
}

func ParseStShanhaiShopBuyResult(payload []byte) (code uint8, extra int32, err error) {
	r := NewReader(payload)
	code, err = r.ReadUint8()
	if err != nil {
		return 0, 0, err
	}
	if r.Remaining() >= 4 {
		extra, _ = r.ReadInt32()
	}
	return code, extra, nil
}

// ============================================================================
// 6. 仙界竞技场荣誉商店（Mod_StArena_Base, Module 214/5-6, 主服/跨服协议）
// ============================================================================
const (
	ActionIDStArenaExploitShopList uint32 = 0x00D60005 // 214/5 exploit_shop_item_list
	ActionIDStArenaExploitShopBuy  uint32 = 0x00D60006 // 214/6 buy_exploit_shop_item

	StArenaShopResultSuccess          uint8 = 13
	StArenaShopResultFuncEnd          uint8 = 15
	StArenaShopResultFail             uint8 = 16
	StArenaShopResultItemNotExist     uint8 = 19
	StArenaShopResultNotEnoughExploit uint8 = 20
	StArenaShopResultNotEnoughNum     uint8 = 21
	StArenaShopResultNotEnoughFun     uint8 = 22
	StArenaShopResultPackFull         uint8 = 23
)

type StArenaExploitShopGood struct {
	ShopID       int8
	ItemID       int32
	Name         string
	ExploitPrice int32
	Limit        int32
	OrderID      int32
}

// StArenaExploitShopCatalog 官方 Main.swf :: StArenaType.ShopGoods 全部 13 项（按 order_id 排序，0 元宝）。
var StArenaExploitShopCatalog = []StArenaExploitShopGood{
	{ShopID: 12, ItemID: 7924, Name: "素净元气", ExploitPrice: 50, Limit: 50, OrderID: 1},
	{ShopID: 11, ItemID: 7926, Name: "元气结晶", ExploitPrice: 50, Limit: 100, OrderID: 2},
	{ShopID: 10, ItemID: 1411, Name: "女娲石碎片", ExploitPrice: 100, Limit: 5, OrderID: 3},
	{ShopID: 13, ItemID: 8362, Name: "精修点", ExploitPrice: 35, Limit: 100, OrderID: 4},
	{ShopID: 6, ItemID: 1747, Name: "铜钱", ExploitPrice: 8, Limit: 250, OrderID: 5},
	{ShopID: 7, ItemID: 347, Name: "黄玉牌", ExploitPrice: 4, Limit: 400, OrderID: 6},
	{ShopID: 1, ItemID: 1740, Name: "境界点", ExploitPrice: 16, Limit: 100, OrderID: 7},
	{ShopID: 2, ItemID: 2395, Name: "内丹", ExploitPrice: 16, Limit: 100, OrderID: 8},
	{ShopID: 3, ItemID: 2263, Name: "器魂", ExploitPrice: 16, Limit: 100, OrderID: 9},
	{ShopID: 4, ItemID: 3050, Name: "魔石碎片", ExploitPrice: 4, Limit: 800, OrderID: 10},
	{ShopID: 5, ItemID: 2452, Name: "血脉精华", ExploitPrice: 12, Limit: 250, OrderID: 11},
	{ShopID: 8, ItemID: 4519, Name: "驯养令", ExploitPrice: 4, Limit: 400, OrderID: 12},
	{ShopID: 9, ItemID: 3783, Name: "灵珠", ExploitPrice: 40, Limit: 50, OrderID: 13},
}

var stArenaShopByItemID = func() map[int32]StArenaExploitShopGood {
	m := make(map[int32]StArenaExploitShopGood, len(StArenaExploitShopCatalog))
	for _, g := range StArenaExploitShopCatalog {
		m[g.ItemID] = g
	}
	return m
}()

func GetStArenaExploitShopGood(itemID int32) (StArenaExploitShopGood, bool) {
	g, ok := stArenaShopByItemID[itemID]
	return g, ok
}

func BuildStArenaExploitShopListPacket() *Packet {
	return NewPacket(ActionIDStArenaExploitShopList, nil)
}

func ParseStArenaExploitShopList(payload []byte) (map[int8]int16, error) {
	r := NewReader(payload)
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read st_arena shop len: %w", err)
	}
	out := make(map[int8]int16, n)
	for i := 0; i < int(n); i++ {
		gid, err := r.ReadInt8()
		if err != nil {
			return nil, err
		}
		cnt, err := r.ReadInt16()
		if err != nil {
			return nil, err
		}
		out[gid] = cnt
	}
	return out, nil
}

func BuildStArenaExploitShopBuyPacket(shopID int8, count int16) *Packet {
	w := NewWriter()
	w.WriteInt8(shopID)
	w.WriteInt16(count)
	return NewPacket(ActionIDStArenaExploitShopBuy, w.Bytes())
}

func ParseStArenaExploitShopBuyResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	return r.ReadUint8()
}

// ============================================================================
// 7. 仙盟商店（Mod_StUnionShop_Base, Module 193/0-1, 仙界跨服协议, 卡魂兑换）
// ============================================================================
const (
	ActionIDStUnionShopInfo     uint32 = 0x00C10000 // 193/0 get_shop_info
	ActionIDStUnionShopExchange uint32 = 0x00C10001 // 193/1 exchange

	StUnionShopResultSuccess             uint8 = 0
	StUnionShopResultFunctionNoOpen      uint8 = 1
	StUnionShopResultTotalLimit          uint8 = 2
	StUnionShopResultNoEnoughContribute  uint8 = 3
	StUnionShopResultUnExchangeable      uint8 = 4
	StUnionShopResultCardSoulError       uint8 = 5
)

type StUnionCardSoulGood struct {
	CardSoulID      int16
	SyntheticID     int32
	QualityID       int8
	QualityName     string
	Name            string
	Sign            string
	ContributePrice int32
}

// StUnionShopCatalog 官方 Main.swf :: CardSoulType 品质 1~3 可兑换卡魂（共 60 项，严格 0 元宝）。
var StUnionShopCatalog = []StUnionCardSoulGood{
	{CardSoulID: 1, SyntheticID: 930001, QualityID: 1, QualityName: "人间卡魂", Name: "张麻子卡魂", Sign: "ZhangMaZiKaHun", ContributePrice: 50},
	{CardSoulID: 2, SyntheticID: 930002, QualityID: 1, QualityName: "人间卡魂", Name: "楚楚卡魂", Sign: "ChuChuKaHun", ContributePrice: 50},
	{CardSoulID: 3, SyntheticID: 930003, QualityID: 1, QualityName: "人间卡魂", Name: "将臣卡魂", Sign: "JiangChenKaHun", ContributePrice: 50},
	{CardSoulID: 4, SyntheticID: 930004, QualityID: 1, QualityName: "人间卡魂", Name: "金明成卡魂", Sign: "JinMingChengKaHun", ContributePrice: 50},
	{CardSoulID: 5, SyntheticID: 930005, QualityID: 1, QualityName: "人间卡魂", Name: "程仙狂卡魂", Sign: "ChengXianKuangKaHun", ContributePrice: 50},
	{CardSoulID: 6, SyntheticID: 930006, QualityID: 1, QualityName: "人间卡魂", Name: "小师妹卡魂", Sign: "XiaoShiMeiKaHun", ContributePrice: 50},
	{CardSoulID: 7, SyntheticID: 930007, QualityID: 1, QualityName: "人间卡魂", Name: "聂小倩卡魂", Sign: "NieXiaoQianKaHun", ContributePrice: 50},
	{CardSoulID: 8, SyntheticID: 930008, QualityID: 1, QualityName: "人间卡魂", Name: "宁采臣卡魂", Sign: "NingCaiChenKaHun", ContributePrice: 50},
	{CardSoulID: 9, SyntheticID: 930009, QualityID: 1, QualityName: "人间卡魂", Name: "沉香卡魂", Sign: "ChenXiangKaHun", ContributePrice: 50},
	{CardSoulID: 10, SyntheticID: 930010, QualityID: 1, QualityName: "人间卡魂", Name: "魅影卡魂", Sign: "MeiYingKaHun", ContributePrice: 50},
	{CardSoulID: 11, SyntheticID: 930011, QualityID: 1, QualityName: "人间卡魂", Name: "方子晴卡魂", Sign: "FangZiQingKaHun", ContributePrice: 50},
	{CardSoulID: 12, SyntheticID: 930012, QualityID: 1, QualityName: "人间卡魂", Name: "后羿卡魂", Sign: "HouYiKaHun", ContributePrice: 50},
	{CardSoulID: 13, SyntheticID: 930013, QualityID: 1, QualityName: "人间卡魂", Name: "飞卫卡魂", Sign: "FeiWeiKaHun", ContributePrice: 50},
	{CardSoulID: 14, SyntheticID: 930014, QualityID: 1, QualityName: "人间卡魂", Name: "黄飞虎卡魂", Sign: "HuangFeiHuKaHun", ContributePrice: 50},
	{CardSoulID: 15, SyntheticID: 930015, QualityID: 1, QualityName: "人间卡魂", Name: "金吒卡魂", Sign: "JinZhaKaHun", ContributePrice: 50},
	{CardSoulID: 16, SyntheticID: 930016, QualityID: 1, QualityName: "人间卡魂", Name: "木吒卡魂", Sign: "MuZhaKaHun", ContributePrice: 50},
	{CardSoulID: 17, SyntheticID: 930017, QualityID: 1, QualityName: "人间卡魂", Name: "荆轲卡魂", Sign: "JingKeKaHun", ContributePrice: 50},
	{CardSoulID: 18, SyntheticID: 930018, QualityID: 1, QualityName: "人间卡魂", Name: "十九妹卡魂", Sign: "ShiJiuMeiKaHun", ContributePrice: 50},
	{CardSoulID: 19, SyntheticID: 930019, QualityID: 1, QualityName: "人间卡魂", Name: "燕赤霞卡魂", Sign: "YanChiXiaKaHun", ContributePrice: 50},
	{CardSoulID: 20, SyntheticID: 930020, QualityID: 1, QualityName: "人间卡魂", Name: "黄天化卡魂", Sign: "HuangTianHuaKaHun", ContributePrice: 50},
	{CardSoulID: 21, SyntheticID: 930021, QualityID: 2, QualityName: "妖界卡魂", Name: "天泣卡魂", Sign: "TianQiKaHun", ContributePrice: 100},
	{CardSoulID: 22, SyntheticID: 930022, QualityID: 2, QualityName: "妖界卡魂", Name: "燃魁卡魂", Sign: "RanKuiKaHun", ContributePrice: 100},
	{CardSoulID: 23, SyntheticID: 930023, QualityID: 2, QualityName: "妖界卡魂", Name: "刑天卡魂", Sign: "XingTianKaHun", ContributePrice: 100},
	{CardSoulID: 24, SyntheticID: 930024, QualityID: 2, QualityName: "妖界卡魂", Name: "夜魅卡魂", Sign: "YeMeiKaHun", ContributePrice: 100},
	{CardSoulID: 25, SyntheticID: 930025, QualityID: 2, QualityName: "妖界卡魂", Name: "罗刹剑神卡魂", Sign: "LuoChaJianShenKaHun", ContributePrice: 100},
	{CardSoulID: 26, SyntheticID: 930026, QualityID: 2, QualityName: "妖界卡魂", Name: "武罗卡魂", Sign: "WuLuoKaHun", ContributePrice: 100},
	{CardSoulID: 27, SyntheticID: 930027, QualityID: 2, QualityName: "妖界卡魂", Name: "天妖星卡魂", Sign: "TianYaoXingKaHun", ContributePrice: 100},
	{CardSoulID: 28, SyntheticID: 930028, QualityID: 2, QualityName: "妖界卡魂", Name: "妖娆卡魂", Sign: "YaoRaoKaHun", ContributePrice: 100},
	{CardSoulID: 29, SyntheticID: 930029, QualityID: 2, QualityName: "妖界卡魂", Name: "五道将军卡魂", Sign: "WuDaoJiangJunKaHun", ContributePrice: 100},
	{CardSoulID: 30, SyntheticID: 930030, QualityID: 2, QualityName: "妖界卡魂", Name: "孟婆卡魂", Sign: "MengPoKaHun", ContributePrice: 100},
	{CardSoulID: 31, SyntheticID: 930031, QualityID: 2, QualityName: "妖界卡魂", Name: "龅牙卡魂", Sign: "BaoYaKaHun", ContributePrice: 100},
	{CardSoulID: 32, SyntheticID: 930032, QualityID: 2, QualityName: "妖界卡魂", Name: "红孩儿卡魂", Sign: "HongHaiErKaHun", ContributePrice: 100},
	{CardSoulID: 33, SyntheticID: 930033, QualityID: 2, QualityName: "妖界卡魂", Name: "铁扇公主卡魂", Sign: "TieShanGongZhuKaHun", ContributePrice: 100},
	{CardSoulID: 34, SyntheticID: 930034, QualityID: 2, QualityName: "妖界卡魂", Name: "牛魔王卡魂", Sign: "NiuMoWangKaHun", ContributePrice: 100},
	{CardSoulID: 35, SyntheticID: 930035, QualityID: 2, QualityName: "妖界卡魂", Name: "妲己卡魂", Sign: "DaJiKaHun", ContributePrice: 100},
	{CardSoulID: 36, SyntheticID: 930036, QualityID: 2, QualityName: "妖界卡魂", Name: "银角大王卡魂", Sign: "YinJiaoDaWangKaHun", ContributePrice: 100},
	{CardSoulID: 37, SyntheticID: 930037, QualityID: 2, QualityName: "妖界卡魂", Name: "金角大王卡魂", Sign: "JinJiaoDaWangKaHun", ContributePrice: 100},
	{CardSoulID: 38, SyntheticID: 930038, QualityID: 2, QualityName: "妖界卡魂", Name: "东皇太一卡魂", Sign: "DongHuangTaiYiKaHun", ContributePrice: 100},
	{CardSoulID: 39, SyntheticID: 930039, QualityID: 2, QualityName: "妖界卡魂", Name: "伏羲化身卡魂", Sign: "FuXiHuaShenKaHun", ContributePrice: 100},
	{CardSoulID: 40, SyntheticID: 930040, QualityID: 2, QualityName: "妖界卡魂", Name: "蚩尤卡魂", Sign: "ChiYouKaHun", ContributePrice: 100},
	{CardSoulID: 41, SyntheticID: 930041, QualityID: 3, QualityName: "仙境卡魂", Name: "小仙童卡魂", Sign: "XiaoXianTongKaHun", ContributePrice: 200},
	{CardSoulID: 42, SyntheticID: 930042, QualityID: 3, QualityName: "仙境卡魂", Name: "句芒卡魂", Sign: "GouMangKaHun", ContributePrice: 200},
	{CardSoulID: 43, SyntheticID: 930043, QualityID: 3, QualityName: "仙境卡魂", Name: "应龙卡魂", Sign: "YingLongKaHun", ContributePrice: 200},
	{CardSoulID: 44, SyntheticID: 930044, QualityID: 3, QualityName: "仙境卡魂", Name: "小龙女卡魂", Sign: "XiaoLongNvKaHun", ContributePrice: 200},
	{CardSoulID: 45, SyntheticID: 930045, QualityID: 3, QualityName: "仙境卡魂", Name: "雷震子卡魂", Sign: "LeiZhenZiKaHun", ContributePrice: 200},
	{CardSoulID: 46, SyntheticID: 930046, QualityID: 3, QualityName: "仙境卡魂", Name: "杨戬卡魂", Sign: "YangJianKaHun", ContributePrice: 200},
	{CardSoulID: 47, SyntheticID: 930047, QualityID: 3, QualityName: "仙境卡魂", Name: "九凤卡魂", Sign: "JiuFengKaHun", ContributePrice: 200},
	{CardSoulID: 48, SyntheticID: 930048, QualityID: 3, QualityName: "仙境卡魂", Name: "牡丹仙子卡魂", Sign: "MuDanXianZiKaHun", ContributePrice: 200},
	{CardSoulID: 49, SyntheticID: 930049, QualityID: 3, QualityName: "仙境卡魂", Name: "巨灵神卡魂", Sign: "JuLingShenKaHun", ContributePrice: 200},
	{CardSoulID: 50, SyntheticID: 930050, QualityID: 3, QualityName: "仙境卡魂", Name: "九天仙女卡魂", Sign: "JiuTianXianNvKaHun", ContributePrice: 200},
	{CardSoulID: 51, SyntheticID: 930051, QualityID: 3, QualityName: "仙境卡魂", Name: "猪八戒卡魂", Sign: "ZhuBaJieKaHun", ContributePrice: 200},
	{CardSoulID: 52, SyntheticID: 930052, QualityID: 3, QualityName: "仙境卡魂", Name: "齐天大圣卡魂", Sign: "QiTianDaShengKaHun", ContributePrice: 200},
	{CardSoulID: 53, SyntheticID: 930053, QualityID: 3, QualityName: "仙境卡魂", Name: "王母娘娘卡魂", Sign: "WangMuNiangNiangKaHun", ContributePrice: 200},
	{CardSoulID: 54, SyntheticID: 930054, QualityID: 3, QualityName: "仙境卡魂", Name: "嫦娥卡魂", Sign: "ChangEKaHun", ContributePrice: 200},
	{CardSoulID: 55, SyntheticID: 930055, QualityID: 3, QualityName: "仙境卡魂", Name: "女娲卡魂", Sign: "NvWaKaHun", ContributePrice: 200},
	{CardSoulID: 56, SyntheticID: 930056, QualityID: 3, QualityName: "仙境卡魂", Name: "天师钟馗卡魂", Sign: "TianShiZhongKuiKaHun", ContributePrice: 200},
	{CardSoulID: 57, SyntheticID: 930057, QualityID: 3, QualityName: "仙境卡魂", Name: "菩提小子卡魂", Sign: "PuTiXiaoZiKaHun", ContributePrice: 200},
	{CardSoulID: 58, SyntheticID: 930058, QualityID: 3, QualityName: "仙境卡魂", Name: "韩湘子卡魂", Sign: "HanXiangZiKaHun", ContributePrice: 200},
	{CardSoulID: 59, SyntheticID: 930059, QualityID: 3, QualityName: "仙境卡魂", Name: "太白金星卡魂", Sign: "TaiBaiJinXingKaHun", ContributePrice: 200},
	{CardSoulID: 60, SyntheticID: 930060, QualityID: 3, QualityName: "仙境卡魂", Name: "陆压道君卡魂", Sign: "LuYaDaoJunKaHun", ContributePrice: 200},
}

var stUnionShopBySynth = func() map[int32]StUnionCardSoulGood {
	m := make(map[int32]StUnionCardSoulGood, len(StUnionShopCatalog))
	for _, g := range StUnionShopCatalog {
		m[g.SyntheticID] = g
	}
	return m
}()

func GetStUnionShopGood(syntheticID int32) (StUnionCardSoulGood, bool) {
	g, ok := stUnionShopBySynth[syntheticID]
	return g, ok
}

type StUnionShopInfo struct {
	ContributeValue   int32
	RemainByQualityID map[int8]int8
}

func BuildStUnionShopInfoPacket() *Packet {
	return NewPacket(ActionIDStUnionShopInfo, nil)
}

func ParseStUnionShopInfo(payload []byte) (*StUnionShopInfo, error) {
	r := NewReader(payload)
	contrib, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read st_union contribute: %w", err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read st_union shop len: %w", err)
	}
	rem := make(map[int8]int8, n)
	for i := 0; i < int(n); i++ {
		qid, err := r.ReadInt8()
		if err != nil {
			return nil, err
		}
		cnt, err := r.ReadInt8()
		if err != nil {
			return nil, err
		}
		rem[qid] = cnt
	}
	return &StUnionShopInfo{ContributeValue: contrib, RemainByQualityID: rem}, nil
}

func BuildStUnionShopExchangePacket(cardSoulID int16) *Packet {
	w := NewWriter()
	w.WriteInt16(cardSoulID)
	return NewPacket(ActionIDStUnionShopExchange, w.Bytes())
}

func ParseStUnionShopExchangeResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	return r.ReadUint8()
}

// ============================================================================
// 8. 圣盟商店（Mod_SaUnion_Base, Module 413/26-27, 圣域协议, 动态列表）
// ============================================================================
const (
	ActionIDSaUnionShopInfo     uint32 = 0x019D001A // 413/26 get_shop_info
	ActionIDSaUnionShopExchange uint32 = 0x019D001B // 413/27 exchange

	SaUnionShopResultSuccess            uint8 = 2
	SaUnionShopResultTotalLimit         uint8 = 48
	SaUnionShopResultFunctionNoOpen     uint8 = 50
	SaUnionShopResultNoEnoughContribute uint8 = 55
	SaUnionShopResultUnionLevelLimit    uint8 = 56
	SaUnionShopResultItemPackFull       uint8 = 57
	SaUnionShopResultLinkFatePackFull   uint8 = 58
)

type SaUnionShopGood struct {
	AwardID     int32
	ItemID      int32
	AwardNum    int64
	Score       int32 // 所需圣盟贡献值
	RemainNum   int8
	MaxExchange int8
	NeedLevel   int32
}

type SaUnionShopInfo struct {
	UnionLevel      int32
	ContributeValue int32
	Items           []SaUnionShopGood
}

func BuildSaUnionShopInfoPacket() *Packet {
	return NewPacket(ActionIDSaUnionShopInfo, nil)
}

func ParseSaUnionShopInfo(payload []byte) (*SaUnionShopInfo, error) {
	r := NewReader(payload)
	lv, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read sa_union level: %w", err)
	}
	contrib, err := r.ReadInt32()
	if err != nil {
		return nil, fmt.Errorf("read sa_union contribute: %w", err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("read sa_union shop len: %w", err)
	}
	items := make([]SaUnionShopGood, 0, n)
	for i := 0; i < int(n); i++ {
		aid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		iid, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		anum, err := r.ReadInt64()
		if err != nil {
			return nil, err
		}
		score, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		rem, err := r.ReadInt8()
		if err != nil {
			return nil, err
		}
		maxEx, err := r.ReadInt8()
		if err != nil {
			return nil, err
		}
		needLv, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		items = append(items, SaUnionShopGood{
			AwardID:     aid,
			ItemID:      iid,
			AwardNum:    anum,
			Score:       score,
			RemainNum:   rem,
			MaxExchange: maxEx,
			NeedLevel:   needLv,
		})
	}
	return &SaUnionShopInfo{UnionLevel: lv, ContributeValue: contrib, Items: items}, nil
}

func BuildSaUnionShopExchangePacket(awardID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(awardID)
	return NewPacket(ActionIDSaUnionShopExchange, w.Bytes())
}

func ParseSaUnionShopExchangeResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	return r.ReadUint8()
}

// ============================================================================
// 动态商店实时目录缓存（供 圣域竞技场 384/4 与 圣盟商店 413/26 同步至 Web UI 勾选）
// ============================================================================

var (
	dynamicShopMu            sync.RWMutex
	cachedSaSuperSportGoods  []SaSuperSportShopGood
	cachedSaUnionShopGoods   []SaUnionShopGood
)

// UpdateCachedSaSuperSportGoods 更新最近一次从 384/4 获取的圣域竞技场商店列表。
func UpdateCachedSaSuperSportGoods(goods []SaSuperSportShopGood) {
	dynamicShopMu.Lock()
	defer dynamicShopMu.Unlock()
	cachedSaSuperSportGoods = append([]SaSuperSportShopGood(nil), goods...)
}

// GetCachedSaSuperSportGoods 返回最近缓存的圣域竞技场商店列表副本。
func GetCachedSaSuperSportGoods() []SaSuperSportShopGood {
	dynamicShopMu.RLock()
	defer dynamicShopMu.RUnlock()
	return append([]SaSuperSportShopGood(nil), cachedSaSuperSportGoods...)
}

// UpdateCachedSaUnionShopGoods 更新最近一次从 413/26 获取的圣盟商店列表。
func UpdateCachedSaUnionShopGoods(goods []SaUnionShopGood) {
	dynamicShopMu.Lock()
	defer dynamicShopMu.Unlock()
	cachedSaUnionShopGoods = append([]SaUnionShopGood(nil), goods...)
}

// GetCachedSaUnionShopGoods 返回最近缓存的圣盟商店列表副本。
func GetCachedSaUnionShopGoods() []SaUnionShopGood {
	dynamicShopMu.RLock()
	defer dynamicShopMu.RUnlock()
	return append([]SaUnionShopGood(nil), cachedSaUnionShopGoods...)
}
