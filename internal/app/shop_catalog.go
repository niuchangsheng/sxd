package app

import (
	"fmt"
	"strconv"
	"strings"

	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

// ShopCatalog 基于本地 gamedata.db 与官方商店目录实现全商店商品搜索（web.ShopCatalogProvider）。
type ShopCatalog struct {
	repo dictionary.Repository
}

// NewShopCatalog 创建商店商品字典提供器。
func NewShopCatalog(repo dictionary.Repository) *ShopCatalog {
	return &ShopCatalog{repo: repo}
}

// SearchShopItems 按名称、标识、页签、货币或数字 ID 搜索商品；query 为空时返回全量商店目录。
func (c *ShopCatalog) SearchShopItems(query string) ([]web.ShopItemInfo, error) {
	kw := strings.ToLower(strings.TrimSpace(query))
	out := make([]web.ShopItemInfo, 0, 128)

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
				info := web.ShopItemInfo{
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
					IngotPrice:   it.IngotPrice,
					IngotOnly:    ingotOnly,
					Currency:     currency,
				}
				if kw != "" && !matchShopItem(info, kw) {
					continue
				}
				out = append(out, info)
			}
		}
	}

	// 追加限购商城（玉牌限购 · Mod 2/124）全部 13 项黄玉牌商品（严格 0 元宝）
	for _, g := range protocol.YuPaiQuotaCatalog {
		info := web.ShopItemInfo{
			ID:              20000 + g.ItemID,
			ItemID:          g.ItemID,
			Name:            g.Name,
			Sign:            g.Sign,
			Tab:             "限购商城",
			NeedVIP:         0,
			ItemCount:       1,
			ItemNum:         g.WeekLimit,
			IsMaxLimit:      true,
			YellowJadePrice: g.YellowJadePrice,
			IngotOnly:       false,
			Currency:        "yellow_jade",
		}
		if kw != "" && !matchShopItem(info, kw) {
			continue
		}
		out = append(out, info)
	}

	// 追加仙盟功勋商店（仙盟攻城战功勋商店 · Mod 224）全部 9 项功勋商品（严格 0 元宝）
	for _, g := range protocol.StUnionHonorShopCatalog {
		info := web.ShopItemInfo{
			ID:         30000 + int32(g.ShopID),
			ItemID:     g.ItemID,
			Name:       g.Name,
			Sign:       g.Sign,
			Tab:        "仙盟功勋",
			NeedVIP:    0,
			ItemCount:  g.ItemCount,
			ItemNum:    g.Limit,
			IsMaxLimit: true,
			HonorPrice: g.HonorPrice,
			IngotOnly:  false,
			Currency:   "honor",
		}
		if kw != "" && !matchShopItem(info, kw) {
			continue
		}
		out = append(out, info)
	}

	// 追加仙盟群盟会商店（群盟会积分商店 · Mod 258）全部 9 项有效积分商品（严格 0 元宝）
	for _, g := range protocol.StUnionSixvsixShopCatalog {
		info := web.ShopItemInfo{
			ID:                40000 + int32(g.ShopID),
			ItemID:            g.ItemID,
			Name:              g.Name,
			Sign:              g.Sign,
			Tab:               "群盟会商店",
			NeedVIP:           0,
			ItemCount:         g.ItemCount,
			ItemNum:           g.LimitCount,
			IsMaxLimit:        true,
			SixvsixScorePrice: g.ScorePrice,
			IngotOnly:         false,
			Currency:          "sixvsix_score",
		}
		if kw != "" && !matchShopItem(info, kw) {
			continue
		}
		out = append(out, info)
	}

	return out, nil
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
