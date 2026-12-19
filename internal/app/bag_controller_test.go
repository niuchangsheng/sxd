package app

import (
	"testing"

	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/web"
)

func TestIsGiftPackItem_SafetyRules(t *testing.T) {
	cases := []struct {
		name string
		item *dictionary.Item
		want bool
	}{
		{
			name: "regular gift pack by type_id",
			item: &dictionary.Item{ID: 1, Name: "活动奖励", TypeID: 10009, Ingot: 0},
			want: true,
		},
		{
			name: "gift pack by name",
			item: &dictionary.Item{ID: 2, Name: "天魂自选礼包", TypeID: 99999, Ingot: 0},
			want: true,
		},
		{
			name: "ingot priced gift pack must be blocked by 0-ingot redline",
			item: &dictionary.Item{ID: 3, Name: "元宝特惠礼包", TypeID: 10009, Ingot: 100},
			want: false,
		},
		{
			name: "equipment is not gift pack",
			item: &dictionary.Item{ID: 4, Name: "逍遥法冠", TypeID: 1, Price: 5000, Ingot: 0},
			want: false,
		},
		{
			name: "craft scroll is not gift pack",
			item: &dictionary.Item{ID: 5, Name: "逍遥法冠制作卷", TypeID: 1002, Price: 3000, Ingot: 0},
			want: false,
		},
		{
			name: "nil item",
			item: nil,
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsGiftPackItem(tc.item); got != tc.want {
				t.Fatalf("IsGiftPackItem(%+v) = %v, want %v", tc.item, got, tc.want)
			}
		})
	}
}

func TestFindMatchingPackItem_PreventsSlotShift(t *testing.T) {
	snap := &web.RoleBagSnapshot{
		PackItems: []web.BagItemInfo{
			{GridID: 5, ItemID: 7089, PlayerItemID: 10001, Name: "天魂自选包"},
		},
	}
	if _, ok := findMatchingPackItem(snap, 5, 7089, 10001); !ok {
		t.Fatal("expected exact match to succeed")
	}
	if _, ok := findMatchingPackItem(snap, 5, 7089, 99999); ok {
		t.Fatal("expected mismatched PlayerItemID to fail")
	}
	if _, ok := findMatchingPackItem(snap, 5, 6192, 0); ok {
		t.Fatal("expected mismatched ItemID to fail")
	}
}
