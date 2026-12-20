package daily

import (
	"context"
	"testing"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func buildLinlangPanelPayload(items []protocol.LinlangShelfEntry, freeRefresh, linLangLing, ingotRefresh, refreshTime, freeExpire int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(9)
	w.WriteUint16(uint16(len(items)))
	for _, it := range items {
		isBuy := int32(0)
		if it.IsBuy {
			isBuy = 1
		}
		w.WriteInt32(it.ItemListID).WriteInt32(it.DiscountID).WriteInt32(isBuy)
	}
	w.WriteInt32(linLangLing)
	w.WriteInt32(refreshTime)
	w.WriteInt32(0) // is_lucky_day
	w.WriteInt32(0) // lucky_day_times
	w.WriteInt32(0) // npc_friendship
	w.WriteInt32(freeRefresh)
	w.WriteInt32(ingotRefresh)
	w.WriteInt32(freeExpire)
	return w.Bytes()
}

func findLinlangSlotsForItem(itemID int32) (coinSlotID, ingotSlotID int32) {
	for id, s := range protocol.LinlangPavilionSlotsByID {
		if s.ItemID != itemID {
			continue
		}
		if s.CostItemID == protocol.LinlangCostCoinItemID && coinSlotID == 0 {
			coinSlotID = id
		}
		if s.CostItemID == protocol.LinlangCostIngotItemID && ingotSlotID == 0 {
			ingotSlotID = id
		}
	}
	return coinSlotID, ingotSlotID
}

func TestRunLinlangPavilionShop_CoinOnlyAndFreeRefreshSafety(t *testing.T) {
	// 黄玉牌 (347) 同时存在铜钱货位与元宝货位，验证只买铜钱货位、绝不买元宝货位；
	// 且仅在 free_refresh_count > 0 时刷新，free_refresh_count == 0 时绝不碰元宝刷新/琳琅令。
	coinSlot, ingotSlot := findLinlangSlotsForItem(347)
	if coinSlot == 0 || ingotSlot == 0 {
		t.Fatalf("expected both coin and ingot slots for item 347, got coin=%d ingot=%d", coinSlot, ingotSlot)
	}

	var boughtSlots []int32
	refreshCalls := 0
	openCalls := 0

	fakeCall := func(_ *client.RoleSession, pkt *protocol.Packet, act uint32) *protocol.Packet {
		switch act {
		case protocol.ActionIDLinlangOpenPanel:
			openCalls++
			if openCalls == 1 {
				// 第 1 轮：同时挂着 347 铜钱档 + 347 元宝档，剩余 1 次免费刷新
				payload := buildLinlangPanelPayload([]protocol.LinlangShelfEntry{
					{ItemListID: ingotSlot, DiscountID: 0, IsBuy: false},
					{ItemListID: coinSlot, DiscountID: 0, IsBuy: false},
				}, 1, 5, 5, 7200, 0)
				return protocol.NewPacket(act, payload)
			}
			// 第 2 轮：免费刷新次数已耗尽 (0)，即使仍有 5 个琳琅令与 5 次元宝刷新，也不得继续刷新！
			payload := buildLinlangPanelPayload([]protocol.LinlangShelfEntry{
				{ItemListID: coinSlot, DiscountID: 0, IsBuy: false},
			}, 0, 5, 5, 7200, 0)
			return protocol.NewPacket(act, payload)
		case protocol.ActionIDLinlangBuyItem:
			r := protocol.NewReader(pkt.Payload)
			slotID, _ := r.ReadInt32()
			boughtSlots = append(boughtSlots, slotID)
			return protocol.NewPacket(act, []byte{protocol.LinlangResultSuccess})
		case protocol.ActionIDLinlangRefreshItem:
			refreshCalls++
			return protocol.NewPacket(act, []byte{protocol.LinlangResultSuccess})
		default:
			return nil
		}
	}

	sess := &client.RoleSession{}
	var st daoyuanShopRunState
	if err := runLinlangPavilionShop(context.Background(), sess, fakeCall, []int32{347}, true, nil, &st); err != nil {
		t.Fatalf("runLinlangPavilionShop error: %v", err)
	}
	if len(boughtSlots) != 2 || boughtSlots[0] != coinSlot || boughtSlots[1] != coinSlot {
		t.Fatalf("expected exactly 2 coin slot buys (%d), got %v", coinSlot, boughtSlots)
	}
	if refreshCalls != 1 {
		t.Fatalf("expected exactly 1 free refresh call, got %d", refreshCalls)
	}
	if st.totalBought != 2 || len(st.skippedIngot) != 1 || st.ingotAbort {
		t.Fatalf("unexpected state: totalBought=%d skippedIngot=%d ingotAbort=%v", st.totalBought, len(st.skippedIngot), st.ingotAbort)
	}
	if st.nextLinlangRefreshAt.IsZero() {
		t.Fatalf("expected nextLinlangRefreshAt to be recorded from refresh_time=7200")
	}
}

func TestRunLinlangPavilionShop_SkipsWhenCoinDisabled(t *testing.T) {
	called := false
	fakeCall := func(_ *client.RoleSession, _ *protocol.Packet, _ uint32) *protocol.Packet {
		called = true
		return nil
	}
	sess := &client.RoleSession{}
	var st daoyuanShopRunState
	if err := runLinlangPavilionShop(context.Background(), sess, fakeCall, []int32{347}, false, nil, &st); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if called {
		t.Fatalf("must not issue RPC when allowCoin is false")
	}
	if st.skippedByCurrency != 1 {
		t.Fatalf("expected skippedByCurrency=1, got %d", st.skippedByCurrency)
	}
}
