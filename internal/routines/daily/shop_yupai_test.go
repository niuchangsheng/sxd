package daily

import (
	"context"
	"net"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func boolPtr(v bool) *bool { return &v }

func TestShopRoutine_YuPaiLimitShop_YellowJadeSwitchAndFallback(t *testing.T) {
	var mu sync.Mutex
	var boughtCalls [][3]int32 // [itemID, gridID, count]
	// 模拟黄玉牌预算 18 个：境界点(1740) 单价 6，周限 100，已买 95 -> 剩余 5 份（批量 5 份需 30 失败 -> 降级逐份买 3 份消耗 18 -> 第 4 份失败）
	jadeBudget := int32(18)

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDItemGetYuPaiNPCList:
			w := protocol.NewWriter()
			w.WriteUint16(0) // equip
			w.WriteUint16(0) // reel
			w.WriteUint16(0) // other
			w.WriteUint16(2) // quota: 1740(已买95/100), 1743(已买400/400)
			w.WriteInt32(1740)
			w.WriteInt16(95)
			w.WriteInt32(1743)
			w.WriteInt16(400)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDItemGetYuPaiNPCList, w.Bytes()))
		case protocol.ActionIDItemBuyYuPaiNPC:
			r := protocol.NewReader(pkt.Payload)
			itemID, _ := r.ReadInt32()
			gridID, _ := r.ReadInt16()
			count, _ := r.ReadInt16()
			mu.Lock()
			boughtCalls = append(boughtCalls, [3]int32{itemID, int32(gridID), int32(count)})
			g, ok := protocol.GetYuPaiQuotaGood(itemID)
			if !ok {
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDItemBuyYuPaiNPC, []byte{protocol.YuPaiShopResultItemNoExist}))
				return
			}
			cost := g.YellowJadePrice * int32(count)
			if cost > jadeBudget {
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDItemBuyYuPaiNPC, []byte{protocol.YuPaiShopResultInsufficientYuPai}))
				return
			}
			jadeBudget -= cost
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDItemBuyYuPaiNPC, []byte{protocol.YuPaiShopResultSuccess}))
		}
	})
	defer sess.Close()

	// 1. 仅开启黄玉牌（关闭金币和道源），清单含 1740(境界点) 与 1743(仙令)
	var reported []scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = append(reported, p)
	})
	rt := NewShopRoutine(ShopConfig{
		Items:           []int32{1740, 1743},
		AllowCoin:       boolPtr(false),
		AllowDaoYuan:    boolPtr(false),
		AllowYellowJade: boolPtr(true),
	})
	err := rt.Execute(ctx, sess, nil)
	if err == nil {
		t.Fatalf("expected cooldown error when yellow jade depleted partway")
	}

	mu.Lock()
	calls := append([][3]int32(nil), boughtCalls...)
	remJade := jadeBudget
	mu.Unlock()

	// 应发起: count=5(失败) -> count=1(成功) -> count=1(成功) -> count=1(成功) -> count=1(黄玉牌不足)
	if len(calls) != 5 || calls[0] != [3]int32{1740, 0, 5} || calls[1] != [3]int32{1740, 0, 1} || remJade != 0 {
		t.Fatalf("unexpected buy sequence=%v remJade=%d", calls, remJade)
	}
	if len(reported) == 0 || reported[len(reported)-1].StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource progress report, got %+v", reported)
	}
}

func TestShopRoutine_YuPaiDisabledSkipsPackets(t *testing.T) {
	var mu sync.Mutex
	yupaiListCalled := false
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDItemGetYuPaiNPCList:
			mu.Lock()
			yupaiListCalled = true
			mu.Unlock()
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanShopList, buildNormalShopListPayload()))
		case protocol.ActionIDDaoyuanVipShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanVipShopList, buildVipShopListPayload()))
		}
	})
	defer sess.Close()

	rt := NewShopRoutine(ShopConfig{
		Items:           []int32{1740},
		AllowCoin:       boolPtr(true),
		AllowDaoYuan:    boolPtr(false),
		AllowYellowJade: boolPtr(false),
		DictRepo:        openDaoyuanShopTestDict(t),
	})
	_ = rt.Execute(context.Background(), sess, nil)

	mu.Lock()
	called := yupaiListCalled
	mu.Unlock()
	if called {
		t.Fatalf("expected 2/124 not to be called when AllowYellowJade=false")
	}
}

func TestShopRoutine_DaoYuanOnlySkipsCoinItems(t *testing.T) {
	// 验证独立货币开关：仅开启道源（关闭金币/铜钱与黄玉牌）时，VIP2 铜钱黄玉牌跳过，而 VIP5 道源天魂自选包正常购买
	var mu sync.Mutex
	var bought []int8
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanShopList, buildNormalShopListPayload()))
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabTwo:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(protocol.DaoyuanShopItem{
						Index: 29, ItemID: 347, RemainCount: 5, Discount: 100,
					}),
				))
			case protocol.DaoyuanVipShopTabFive:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(protocol.DaoyuanShopItem{
						Index: 47, ItemID: 7089, RemainCount: 1, Discount: 100,
					}),
				))
			default:
				_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanVipShopList, buildVipShopListPayload()))
			}
		case protocol.ActionIDDaoyuanShopBuy:
			call := parseBuyCall(pkt.Payload)
			mu.Lock()
			bought = append(bought, call.index)
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanShopBuy, []byte{protocol.DaoyuanShopResultSuccess, 0, 0}))
		}
	})
	defer sess.Close()

	rt := NewShopRoutine(ShopConfig{
		Items:           []int32{347, 7089},
		AllowCoin:       boolPtr(false),
		AllowDaoYuan:    boolPtr(true),
		AllowYellowJade: boolPtr(false),
		DictRepo:        openDaoyuanShopTestDict(t),
	})
	err := rt.Execute(context.Background(), sess, nil)
	if err == nil {
		t.Fatalf("expected daily cooldown after buying target items")
	}

	mu.Lock()
	got := append([]int8(nil), bought...)
	mu.Unlock()
	if len(got) != 1 || got[0] != 47 {
		t.Fatalf("expected only daoyuan slot 47 to be bought when AllowCoin=false, got %v", got)
	}
}
