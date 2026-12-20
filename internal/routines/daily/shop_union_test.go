package daily

import (
	"context"
	"net"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestShopRoutine_StUnionHonorAndSixvsixShops(t *testing.T) {
	var mu sync.Mutex
	var honorBuys [][2]int8
	var sixvsixExchanges [][2]int32

	honorBalance := int32(100) // 黄玉牌(id=1, item=347, 单价15, 限购20, 已买16 -> 余4, 需60 -> 买4剩40); 境界点(id=2, item=1740, 单价60 -> 功勋不足跳过)
	scoreBalance := int32(85)  // 道缘(id=1, item=2403, 单价5, 限购200, 已兑195 -> 余5, 需25 -> 兑5剩60); 黄玉牌(id=2, item=347, 单价30, 已兑18 -> 余2, 需60 -> 兑2剩0); 橙装碎片(id=8, item=2343, 模拟物品功能未开放)

	funcs := append([]int32(nil), dailyAutomationFunctionIDs...)
	funcs = append(funcs, protocol.FunctionIDFaction)

	sess := newDailyMockSessionWithFunctions(t, funcs, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaintAreaLoginInfo, protocol.ActionIDStcLoginGetInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		case protocol.ActionIDStUnionBesiegeHonorShopList:
			w := protocol.NewWriter()
			w.WriteInt32(honorBalance)
			w.WriteUint16(2) // available: 347, 1740
			w.WriteInt32(347)
			w.WriteInt32(1)
			w.WriteInt32(1740)
			w.WriteInt32(1)
			w.WriteUint16(1) // bought: 347 -> 16
			w.WriteInt32(347)
			w.WriteInt8(16)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDStUnionBesiegeHonorShopList, w.Bytes()))
		case protocol.ActionIDStUnionBesiegeHonorShopBuy:
			r := protocol.NewReader(pkt.Payload)
			shopID, _ := r.ReadInt8()
			cnt, _ := r.ReadInt8()
			mu.Lock()
			honorBuys = append(honorBuys, [2]int8{shopID, cnt})
			honorBalance -= int32(cnt) * 15
			mu.Unlock()
			rw := protocol.NewWriter()
			rw.WriteUint8(protocol.HonorShopResultSuccess)
			rw.WriteInt32(int32(cnt))
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDStUnionBesiegeHonorShopBuy, rw.Bytes()))
		case protocol.ActionIDStUnionSixvsixShopList:
			w := protocol.NewWriter()
			w.WriteUint16(3)
			// shop_id=1 (道缘 2403), count=1, exchanged=195
			w.WriteInt8(1)
			w.WriteInt32(1)
			w.WriteInt16(195)
			// shop_id=2 (黄玉牌 347), count=1, exchanged=18
			w.WriteInt8(2)
			w.WriteInt32(1)
			w.WriteInt16(18)
			// shop_id=8 (橙装碎片 2343), count=1, exchanged=0
			w.WriteInt8(8)
			w.WriteInt32(1)
			w.WriteInt16(0)
			w.WriteInt32(scoreBalance)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDStUnionSixvsixShopList, w.Bytes()))
		case protocol.ActionIDStUnionSixvsixShopExchange:
			r := protocol.NewReader(pkt.Payload)
			shopID, _ := r.ReadInt8()
			cnt, _ := r.ReadInt16()
			mu.Lock()
			sixvsixExchanges = append(sixvsixExchanges, [2]int32{int32(shopID), int32(cnt)})
			mu.Unlock()
			if shopID == 8 {
				_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDStUnionSixvsixShopExchange, []byte{protocol.SixvsixShopResultItemFunctionNoOpen}))
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDStUnionSixvsixShopExchange, []byte{protocol.SixvsixShopResultSuccess}))
		}
	})
	defer sess.Close()

	var reported []scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = append(reported, p)
	})
	rt := NewShopRoutine(ShopConfig{
		Items:             []int32{347, 1740, 2403, 2343},
		AllowCoin:         boolPtr(false),
		AllowDaoYuan:      boolPtr(false),
		AllowYellowJade:   boolPtr(false),
		AllowHonor:        boolPtr(true),
		AllowSixvsixScore: boolPtr(true),
	})
	err := rt.Execute(ctx, sess, nil)
	if err == nil {
		t.Fatalf("expected cooldown when honor insufficient for 1740")
	}

	mu.Lock()
	hb := append([][2]int8(nil), honorBuys...)
	se := append([][2]int32(nil), sixvsixExchanges...)
	mu.Unlock()

	if len(hb) != 1 || hb[0] != [2]int8{1, 4} {
		t.Fatalf("unexpected honor buys: %v (want [[1 4]])", hb)
	}
	// 清单顺序 347(shop_id=2, 买2份花60, 剩25), 2403(shop_id=1, 买5份花25, 剩0), 2343(score=0 直接阻断不发包)
	if len(se) != 2 || se[0] != [2]int32{2, 2} || se[1] != [2]int32{1, 5} {
		t.Fatalf("unexpected sixvsix exchanges: %v (want [[2 2] [1 5]])", se)
	}
	if len(reported) == 0 || reported[len(reported)-1].StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource progress, got %+v", reported)
	}
}

func TestShopRoutine_HonorAndSixvsixDisabledSkipsPackets(t *testing.T) {
	var mu sync.Mutex
	unionCalled := false
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionBesiegeHonorShopList, protocol.ActionIDStUnionSixvsixShopList:
			mu.Lock()
			unionCalled = true
			mu.Unlock()
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanShopList, buildNormalShopListPayload()))
		case protocol.ActionIDDaoyuanVipShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanVipShopList, buildVipShopListPayload()))
		}
	})
	defer sess.Close()

	rt := NewShopRoutine(ShopConfig{
		Items:             []int32{347, 2403, 3726},
		AllowCoin:         boolPtr(true),
		AllowDaoYuan:      boolPtr(false),
		AllowYellowJade:   boolPtr(false),
		AllowHonor:        boolPtr(false),
		AllowSixvsixScore: boolPtr(false),
		DictRepo:          openDaoyuanShopTestDict(t),
	})
	_ = rt.Execute(context.Background(), sess, nil)

	mu.Lock()
	called := unionCalled
	mu.Unlock()
	if called {
		t.Fatalf("expected 224/1 and 258/0 not to be called when AllowHonor=false and AllowSixvsixScore=false")
	}
}
