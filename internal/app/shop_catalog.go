package app

import (
	"fmt"
	"strconv"
	"strings"

	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/web"
)

// ShopCatalog 基于本地 gamedata.db 实现道缘/VIP 商店商品字典搜索（web.ShopCatalogProvider）。
type ShopCatalog struct {
	repo dictionary.Repository
}

// NewShopCatalog 创建商店商品字典提供器。
func NewShopCatalog(repo dictionary.Repository) *ShopCatalog {
	return &ShopCatalog{repo: repo}
}

// SearchShopItems 按名称、标识、页签或数字 ID 搜索商品；query 为空时返回全量商店目录。
func (c *ShopCatalog) SearchShopItems(query string) ([]web.ShopItemInfo, error) {
	if c == nil || c.repo == nil {
		return []web.ShopItemInfo{}, nil
	}
	lister, ok := c.repo.(dictionary.DaoyuanShopLister)
	if !ok {
		return []web.ShopItemInfo{}, nil
	}
	items, err := lister.ListDaoyuanShopItems()
	if err != nil {
		return nil, err
	}

	kw := strings.ToLower(strings.TrimSpace(query))
	out := make([]web.ShopItemInfo, 0, len(items))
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

func matchShopItem(it web.ShopItemInfo, kw string) bool {
	if strings.Contains(strings.ToLower(it.Name), kw) ||
		strings.Contains(strings.ToLower(it.Sign), kw) ||
		strings.Contains(strings.ToLower(it.Tab), kw) ||
		strings.Contains(strings.ToLower(it.Currency), kw) {
		return true
	}
	if strconv.Itoa(int(it.ItemID)) == kw || strconv.Itoa(int(it.ID)) == kw {
		return true
	}
	return false
}
