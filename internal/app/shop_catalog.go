package app

import (
	"fmt"
	"strconv"
	"strings"

	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

// ShopCatalog 基于本地 gamedata.db、官方静态表与动态商店实时缓存实现全 12 座商店商品搜索。
type ShopCatalog struct {
	repo dictionary.Repository
}

// NewShopCatalog 创建商店商品字典提供器。
func NewShopCatalog(repo dictionary.Repository) *ShopCatalog {
	return &ShopCatalog{repo: repo}
}

func (c *ShopCatalog) lookupItemName(itemID int32) string {
	if c != nil && c.repo != nil && itemID > 0 {
		if it, err := c.repo.GetItem(int(itemID)); err == nil && it != nil && it.Name != "" {
			return it.Name
		}
	}
	return fmt.Sprintf("道具 #%d", itemID)
}

// SearchShopItems 按名称、标识、页签、货币或数字 ID 搜索商品；query 为空时返回全量商店目录。
func (c *ShopCatalog) SearchShopItems(query string) ([]web.ShopItemInfo, error) {
	kw := strings.ToLower(strings.TrimSpace(query))
	out := make([]web.ShopItemInfo, 0, 280)
	appendIfMatch := func(info web.ShopItemInfo) {
		if kw == "" || matchShopItem(info, kw) {
			out = append(out, info)
		}
	}

	// 1. 普通 / VIP2 / VIP5 / VIP8 道缘商店（gamedata.db :: daoyuanshop, 71 项）
	if c != nil && c.repo != nil {
		if lister, ok := c.repo.(dictionary.DaoyuanShopLister); ok {
			items, err := lister.ListDaoyuanShopItems()
			if err != nil {
				return nil, err
			}
			for _, it := range items {
				if it == nil {
					continue
				}
				tab := formatShopTab(it.NeedVIP)
				currency, ingotOnly := classifyShopCurrency(it)
				price, unit := daoyuanPriceUnit(it, currency)
				appendIfMatch(web.ShopItemInfo{
					ID:           it.ID,
					ItemID:       it.ItemID,
					Name:         it.Name,
					Sign:         it.Sign,
					Tab:          tab,
					NeedVIP:      int32(it.NeedVIP),
					ItemCount:    it.ItemCount,
					ItemNum:      it.ItemNum,
					IsMaxLimit:   it.IsMaxLimit,
					CoinPrice:    it.CoinPrice,
					DaoYuanPrice: it.DaoYuanPrice,
					Price:        price,
					PriceUnit:    unit,
					IngotPrice:   it.IngotPrice,
					IngotOnly:    ingotOnly,
					Currency:     currency,
				})
			}
		}
	}

	// 2. 限购商城（玉牌限购 · Mod 2/124，13 项，黄玉牌）
	for _, g := range protocol.YuPaiQuotaCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:              20000 + g.ItemID,
			ItemID:          g.ItemID,
			Name:            g.Name,
			Sign:            g.Sign,
			Tab:             "限购商城",
			ItemCount:       1,
			ItemNum:         g.WeekLimit,
			IsMaxLimit:      true,
			YellowJadePrice: g.YellowJadePrice,
			Price:           g.YellowJadePrice,
			PriceUnit:       "黄玉牌",
			Currency:        "yellow_jade",
		})
	}

	// 3. 仙盟功勋商店（Mod 224，9 项，仙盟功勋）
	for _, g := range protocol.StUnionHonorShopCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         30000 + int32(g.ShopID),
			ItemID:     g.ItemID,
			Name:       g.Name,
			Sign:       g.Sign,
			Tab:        "仙盟功勋",
			ItemCount:  g.ItemCount,
			ItemNum:    g.Limit,
			IsMaxLimit: true,
			HonorPrice: g.HonorPrice,
			Price:      g.HonorPrice,
			PriceUnit:  "功勋",
			Currency:   "honor",
		})
	}

	// 4. 仙盟群盟会商店（Mod 258，9 项，群盟会积分）
	for _, g := range protocol.StUnionSixvsixShopCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:                40000 + int32(g.ShopID),
			ItemID:            g.ItemID,
			Name:              g.Name,
			Sign:              g.Sign,
			Tab:               "群盟会商店",
			ItemCount:         g.ItemCount,
			ItemNum:           g.LimitCount,
			IsMaxLimit:        true,
			SixvsixScorePrice: g.ScorePrice,
			Price:             g.ScorePrice,
			PriceUnit:         "群盟会积分",
			Currency:          "sixvsix_score",
		})
	}

	// 5. 云游商店（新游历商店 Mod 516，19 项：铜钱/道缘/元宝，元宝档硬锁定！）
	for _, g := range protocol.NewStTravelShopCatalog {
		info := web.ShopItemInfo{
			ID:         50000 + g.ShopID,
			ItemID:     g.ItemID,
			Name:       g.Name,
			Tab:        "云游商店",
			ItemCount:  g.ItemCount,
			ItemNum:    g.LimitCount,
			IsMaxLimit: true,
			Price:      g.Price,
		}
		switch g.MoneyType {
		case protocol.NewStTravelMoneyCoin:
			info.CoinPrice = g.Price
			info.PriceUnit = "铜钱"
			info.Currency = "coin"
		case protocol.NewStTravelMoneyDaoYuan:
			info.DaoYuanPrice = g.Price
			info.PriceUnit = "道源"
			info.Currency = "daoyuan"
		default:
			info.IngotPrice = g.Price
			info.IngotOnly = true
			info.PriceUnit = "元宝"
			info.Currency = "ingot"
		}
		appendIfMatch(info)
	}

	// 6. 界渊之战积分商店（Mod 818/7-8，9 项，界渊积分）
	for _, g := range protocol.AbyssClashShopCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         60000 + g.ShopID,
			ItemID:     g.ItemID,
			Name:       g.Name,
			Tab:        "界渊商店",
			ItemCount:  g.ItemNum,
			ItemNum:    g.Limit,
			IsMaxLimit: true,
			Price:      g.ScorePrice,
			PriceUnit:  "界渊积分",
			Currency:   "abyss_score",
		})
	}

	// 7. 无尽龙域商店（Mod 534，7 项龙域祝福 + 21 项幸运日召唤，龙域币）
	for _, g := range protocol.DragonAreaBlessingCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         70000 + g.BlessingID,
			ItemID:     g.SyntheticID,
			Name:       g.Name,
			Sign:       g.Sign,
			Tab:        "无尽龙域",
			ItemCount:  1,
			ItemNum:    1,
			IsMaxLimit: true,
			Price:      g.Cost,
			PriceUnit:  "龙域币",
			Currency:   "dragon_coin",
		})
	}
	for _, g := range protocol.DragonAreaLuckyDayCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         71000 + g.DayID,
			ItemID:     g.SyntheticID,
			Name:       g.Name,
			Sign:       g.Sign,
			Tab:        "无尽龙域",
			ItemCount:  1,
			ItemNum:    1,
			IsMaxLimit: true,
			Price:      g.Cost,
			PriceUnit:  "龙域币",
			Currency:   "dragon_coin",
		})
	}

	// 8. 山海商店（Mod 467/28-29，14 项，山海石）
	for _, g := range protocol.StShanhaiShopCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         80000 + g.ShopID,
			ItemID:     g.ItemID,
			Name:       g.Name,
			Tab:        "山海商店",
			ItemCount:  g.ItemNum,
			ItemNum:    g.Limit,
			IsMaxLimit: true,
			Price:      g.StonePrice,
			PriceUnit:  "山海石",
			Currency:   "shanhai_stone",
		})
	}

	// 8B. 器冢商店（Mod 801/13-14，20 项，器冢残香，0 元宝）
	for _, g := range protocol.TombArtifactsShopCatalog {
		tab := "器冢商店·周限购"
		if g.LimitType == protocol.TombArtifactsShopLimitMonthly {
			tab = "器冢商店·月限购"
		}
		appendIfMatch(web.ShopItemInfo{
			ID:         120000 + g.ShopID,
			ItemID:     g.ItemID,
			Name:       g.ItemName,
			Tab:        tab,
			ItemCount:  g.ItemNum,
			ItemNum:    g.BuyLimit,
			IsMaxLimit: true,
			Price:      g.NeedRes,
			PriceUnit:  "器冢残香",
			Currency:   "qizhong_canxiang",
		})
	}

	// 9. 仙界竞技场荣誉商店（Mod 214/5-6，13 项，仙界荣誉）
	for _, g := range protocol.StArenaExploitShopCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         90000 + int32(g.ShopID),
			ItemID:     g.ItemID,
			Name:       g.Name,
			Tab:        "荣誉商店",
			ItemCount:  1,
			ItemNum:    g.Limit,
			IsMaxLimit: true,
			Price:      g.ExploitPrice,
			PriceUnit:  "荣誉",
			Currency:   "arena_exploit",
		})
	}

	// 10. 仙盟商店（Mod 193，60 项卡魂，仙盟贡献）
	for _, g := range protocol.StUnionShopCatalog {
		appendIfMatch(web.ShopItemInfo{
			ID:         100000 + int32(g.CardSoulID),
			ItemID:     g.SyntheticID,
			Name:       fmt.Sprintf("%s (%s)", g.Name, g.QualityName),
			Sign:       g.Sign,
			Tab:        "仙盟商店",
			ItemCount:  1,
			ItemNum:    1,
			IsMaxLimit: true,
			Price:      g.ContributePrice,
			PriceUnit:  "仙盟贡献",
			Currency:   "union_contribute",
		})
	}

	// 11. 圣域竞技场商店（Mod 384/4 动态缓存条目，圣魂）
	for _, g := range protocol.GetCachedSaSuperSportGoods() {
		appendIfMatch(web.ShopItemInfo{
			ID:         110000 + g.GoodsID,
			ItemID:     g.ItemID,
			Name:       c.lookupItemName(g.ItemID),
			Tab:        "圣域竞技场",
			ItemCount:  g.Count,
			ItemNum:    g.TotalCount,
			IsMaxLimit: true,
			Price:      g.NeedShengHun,
			PriceUnit:  "圣魂",
			Currency:   "sheng_hun",
		})
	}

	// 12. 圣盟商店（Mod 413/26 动态缓存条目，圣盟贡献）
	for _, g := range protocol.GetCachedSaUnionShopGoods() {
		appendIfMatch(web.ShopItemInfo{
			ID:         120000 + g.AwardID,
			ItemID:     g.ItemID,
			Name:       c.lookupItemName(g.ItemID),
			Tab:        "圣盟商店",
			ItemCount:  int32(g.AwardNum),
			ItemNum:    int32(g.MaxExchange),
			IsMaxLimit: true,
			Price:      g.Score,
			PriceUnit:  "圣盟贡献",
			Currency:   "union_contribute",
		})
	}

	// 13. 琳琅阁（Mod 651，42 项铜钱商品 + 仅元宝档锁定参照）
	for _, g := range protocol.LinlangPavilionCatalog {
		name := g.Name
		if name == "" || strings.HasPrefix(name, "道具 #") {
			name = c.lookupItemName(g.ItemID)
		}
		info := web.ShopItemInfo{
			ID:         130000 + g.SlotID,
			ItemID:     g.ItemID,
			Name:       name,
			Tab:        "琳琅阁",
			ItemCount:  g.ItemNum,
			ItemNum:    1,
			IsMaxLimit: true,
			Price:      g.CostItemNum,
		}
		if g.CostItemID == protocol.LinlangCostCoinItemID {
			info.CoinPrice = g.CostItemNum
			info.PriceUnit = "铜钱"
			info.Currency = "coin"
		} else {
			info.IngotPrice = g.CostItemNum
			info.IngotOnly = true
			info.PriceUnit = "元宝"
			info.Currency = "ingot"
		}
		appendIfMatch(info)
	}

	return out, nil
}

func daoyuanPriceUnit(it *dictionary.DaoyuanShopItem, cur string) (int32, string) {
	switch cur {
	case "ingot":
		return it.IngotPrice, "元宝"
	case "daoyuan":
		return it.DaoYuanPrice, "道源"
	case "coin":
		return it.CoinPrice, "铜钱"
	default:
		return 0, "免费"
	}
}

func formatShopTab(needVIP int) string {
	if needVIP <= 0 {
		return "普通"
	}
	return fmt.Sprintf("VIP%d", needVIP)
}

func classifyShopCurrency(it *dictionary.DaoyuanShopItem) (currency string, ingotOnly bool) {
	if it.IngotPrice > 0 {
		return "ingot", true
	}
	if it.DaoYuanPrice > 0 {
		return "daoyuan", false
	}
	if it.CoinPrice > 0 {
		return "coin", false
	}
	return "free", false
}

func currencyAliases(cur string) string {
	switch cur {
	case "coin":
		return "coin 金币 铜钱"
	case "daoyuan":
		return "daoyuan 道源 道缘"
	case "yellow_jade":
		return "yellow_jade 黄玉牌 玉牌 限购"
	case "honor":
		return "honor 功勋 仙盟功勋 攻城"
	case "sixvsix_score":
		return "sixvsix_score 群盟会 群盟会积分 积分 6v6"
	case "sheng_hun":
		return "sheng_hun 圣魂 圣域竞技场"
	case "abyss_score":
		return "abyss_score 界渊 界渊积分 界渊之战"
	case "dragon_coin":
		return "dragon_coin 龙域币 无尽龙域 祝福 幸运日"
	case "shanhai_stone":
		return "shanhai_stone 山海石 山海商店"
	case "qizhong_canxiang":
		return "qizhong_canxiang 器冢残香 器冢商店 诸法器冢 法器 器灵"
	case "arena_exploit":
		return "arena_exploit 仙界荣誉 荣誉 战功 仙界竞技场"
	case "union_contribute":
		return "union_contribute 仙盟贡献 圣盟贡献 贡献"
	case "ingot":
		return "ingot 元宝"
	default:
		return cur
	}
}

func matchShopItem(it web.ShopItemInfo, kw string) bool {
	if strings.Contains(strings.ToLower(it.Name), kw) ||
		strings.Contains(strings.ToLower(it.Sign), kw) ||
		strings.Contains(strings.ToLower(it.Tab), kw) ||
		strings.Contains(strings.ToLower(currencyAliases(it.Currency)), kw) {
		return true
	}
	if strconv.Itoa(int(it.ItemID)) == kw || strconv.Itoa(int(it.ID)) == kw {
		return true
	}
	return false
}
