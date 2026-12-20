package daily

import (
	"context"
	"net"
	"sync"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestShopRoutine_AllEightNewShopsEndToEnd(t *testing.T) {
	protocol.UpdateCachedSaSuperSportGoods(nil)
	protocol.UpdateCachedSaUnionShopGoods(nil)
	t.Cleanup(func() {
		protocol.UpdateCachedSaSuperSportGoods(nil)
		protocol.UpdateCachedSaUnionShopGoods(nil)
	})

	var mu sync.Mutex
	var travelBuys [][2]int32
	var superSportBuys []int32
	var abyssExchanges [][2]int32
	var dragonBlessings []int32
	var dragonLuckyDays []int32
	var shanhaiBuys []int32
	var arenaBuys [][2]int32
	var stUnionBuys []int16
	var saUnionBuys []int32

	shanhaiStone := int32(6) // 347 黄玉牌(shop_id=13) 单价 3 山海石 -> 买 2 份后山海石不足

	funcs := append([]int32(nil), dailyAutomationFunctionIDs...)
	funcs = append(funcs, protocol.FunctionIDFaction)

	sess := newDailyMockSessionWithFunctions(t, funcs, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaintAreaLoginInfo, protocol.ActionIDStcLoginGetInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))

		// 1. 云游商店 516/0 -> 516/1 (id=3 黄玉牌 铜钱, id=5 鸿蒙紫气 道缘, id=10 轮回石 元宝[必须拦截])
		case protocol.ActionIDNewStTravelShopPanel:
			w := protocol.NewWriter()
			w.WriteInt32(500) // dao_yuan
			w.WriteUint16(3)
			// id=3 (黄玉牌 coin, left=10, bought=48, limit=50 -> remain=2)
			w.WriteInt32(3); w.WriteInt32(10); w.WriteInt32(48); w.WriteInt32(1)
			// id=5 (鸿蒙紫气 daoyuan, left=5, bought=18, limit=20 -> remain=2)
			w.WriteInt32(5); w.WriteInt32(5); w.WriteInt32(18); w.WriteInt32(1)
			// id=10 (轮回石 元宝档! 即使在清单中也严禁购买)
			w.WriteInt32(10); w.WriteInt32(1); w.WriteInt32(0); w.WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDNewStTravelShopBuy:
			r := protocol.NewReader(pkt.Payload)
			id, _ := r.ReadInt32(); cnt, _ := r.ReadInt32()
			mu.Lock(); travelBuys = append(travelBuys, [2]int32{id, cnt}); mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.NewStTravelResultSuccess}))

		// 2. 圣域竞技场 384/4 -> 384/5 (goods_id=1, item_id=347, 单价100, use=3/total=5 -> 买2份)
		case protocol.ActionIDSaSuperSportShopInfo:
			w := protocol.NewWriter()
			w.WriteInt32(250) // sheng_hun
			w.WriteUint16(1)
			w.WriteInt32(1); w.WriteInt32(347); w.WriteInt32(10); w.WriteInt32(3); w.WriteInt32(5); w.WriteInt32(100)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDSaSuperSportBuy:
			r := protocol.NewReader(pkt.Payload)
			gid, _ := r.ReadInt32()
			mu.Lock(); superSportBuys = append(superSportBuys, gid); n := len(superSportBuys); mu.Unlock()
			w := protocol.NewWriter()
			w.WriteUint8(protocol.SaSuperSportResultSuccess)
			w.WriteInt32(250 - int32(n)*100)
			w.WriteInt32(gid)
			w.WriteInt32(3 + int32(n))
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		// 3. 界渊商店 818/7 -> 818/8 (id=4 女娲石碎片 1411 单价200 限20 已兑18 -> 兑2; id=1 虚空无相功 10304 isMax=1 跳过!)
		case protocol.ActionIDAbyssClashScoreStore:
			w := protocol.NewWriter()
			w.WriteUint16(2)
			w.WriteInt32(4); w.WriteInt32(18); w.WriteInt32(0)
			w.WriteInt32(1); w.WriteInt32(0); w.WriteInt32(1) // isMax=1
			w.WriteInt32(1000) // score
			w.WriteInt32(1800000000)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDAbyssClashScoreExchange:
			r := protocol.NewReader(pkt.Payload)
			id, _ := r.ReadInt32(); cnt, _ := r.ReadInt32()
			mu.Lock(); abyssExchanges = append(abyssExchanges, [2]int32{id, cnt}); mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.AbyssClashResultSuccess}))

		// 4. 无尽龙域商店 534/1-4 (blessing_id=3 混沌虚空 200龙域币, day_id=5 混沌虚空幸运日 500龙域币)
		case protocol.ActionIDDragonAreaBlessingPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.DragonAreaShopResultSuccess)
			w.WriteInt32(800); w.WriteInt32(2000)
			w.WriteUint16(1); w.WriteInt32(3); w.WriteInt32(0)
			w.WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDragonAreaEnableBlessing:
			r := protocol.NewReader(pkt.Payload)
			id, _ := r.ReadInt32()
			mu.Lock(); dragonBlessings = append(dragonBlessings, id); mu.Unlock()
			w := protocol.NewWriter()
			w.WriteUint8(protocol.DragonAreaShopResultSuccess); w.WriteInt32(600); w.WriteInt32(86400)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDragonAreaLuckyDayPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.DragonAreaShopResultSuccess)
			w.WriteInt32(600); w.WriteInt32(2000)
			w.WriteUint16(1); w.WriteInt32(5); w.WriteInt32(1); w.WriteInt32(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDragonAreaCallLuckyDay:
			r := protocol.NewReader(pkt.Payload)
			id, _ := r.ReadInt32()
			mu.Lock(); dragonLuckyDays = append(dragonLuckyDays, id); mu.Unlock()
			w := protocol.NewWriter()
			w.WriteUint8(protocol.DragonAreaShopResultSuccess); w.WriteInt32(100); w.WriteInt32(86400)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		// 5. 山海商店 467/28 -> 467/29 (shop_id=13 黄玉牌 347, 单价3, 已买15/20, 有6山海石 -> 买2次)
		case protocol.ActionIDStShanhaiShopPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.StShanhaiResultSuccess)
			w.WriteUint16(1); w.WriteInt32(13); w.WriteInt32(15)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDStShanhaiShopBuy:
			r := protocol.NewReader(pkt.Payload)
			sid, _ := r.ReadInt32()
			mu.Lock()
			if shanhaiStone < 3 {
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StShanhaiResultNoStone, 0, 0, 0, 0}))
				return
			}
			shanhaiStone -= 3
			shanhaiBuys = append(shanhaiBuys, sid)
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StShanhaiResultSuccess, 0, 0, 0, 0}))

		// 6. 荣誉商店 214/5 -> 214/6 (shop_id=7 黄玉牌 347, remain=10)
		case protocol.ActionIDStArenaExploitShopList:
			w := protocol.NewWriter()
			w.WriteUint16(1); w.WriteInt8(7); w.WriteInt16(10)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDStArenaExploitShopBuy:
			r := protocol.NewReader(pkt.Payload)
			sid, _ := r.ReadInt8(); cnt, _ := r.ReadInt16()
			mu.Lock(); arenaBuys = append(arenaBuys, [2]int32{int32(sid), int32(cnt)}); mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StArenaShopResultSuccess}))

		// 7. 仙盟商店 193/0 -> 193/1 (卡魂 card_soul_id=1 张麻子卡魂 synth=930001, quality=1 50贡献, remain=2)
		case protocol.ActionIDStUnionShopInfo:
			w := protocol.NewWriter()
			w.WriteInt32(120) // contribute
			w.WriteUint16(1); w.WriteInt8(1); w.WriteInt8(2)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDStUnionShopExchange:
			r := protocol.NewReader(pkt.Payload)
			cid, _ := r.ReadInt16()
			mu.Lock(); stUnionBuys = append(stUnionBuys, cid); mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StUnionShopResultSuccess}))

		// 8. 圣盟商店 413/26 -> 413/27 (awardID=9, itemID=347, score=100, remain=2, needLevel=3, unionLevel=5; awardID=10 needLevel=8 跳过!)
		case protocol.ActionIDSaUnionShopInfo:
			w := protocol.NewWriter()
			w.WriteInt32(5); w.WriteInt32(250)
			w.WriteUint16(2)
			w.WriteInt32(9); w.WriteInt32(347); w.WriteInt64(50); w.WriteInt32(100); w.WriteInt8(2); w.WriteInt8(2); w.WriteInt32(3)
			w.WriteInt32(10); w.WriteInt32(1411); w.WriteInt64(5); w.WriteInt32(50); w.WriteInt8(1); w.WriteInt8(1); w.WriteInt32(8)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDSaUnionShopExchange:
			r := protocol.NewReader(pkt.Payload)
			aid, _ := r.ReadInt32()
			mu.Lock(); saUnionBuys = append(saUnionBuys, aid); mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SaUnionShopResultSuccess}))

		// Mod 132 空列表
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildNormalShopListPayload()))
		case protocol.ActionIDDaoyuanVipShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildVipShopListPayload()))
		}
	})
	defer sess.Close()

	rt := NewShopRoutine(ShopConfig{
		Items:                []int32{347, 2397, 4431, 1411, 10304, 910003, 920005, 930001},
		AllowCoin:            boolPtr(true),
		AllowDaoYuan:         boolPtr(true),
		AllowYellowJade:      boolPtr(false),
		AllowHonor:           boolPtr(false),
		AllowSixvsixScore:    boolPtr(false),
		AllowShengHun:        boolPtr(true),
		AllowAbyssScore:      boolPtr(true),
		AllowDragonCoin:      boolPtr(true),
		AllowShanhaiStone:    boolPtr(true),
		AllowArenaExploit:    boolPtr(true),
		AllowUnionContribute: boolPtr(true),
		DictRepo:             openDaoyuanShopTestDict(t),
	})
	_ = rt.Execute(context.Background(), sess, nil)

	mu.Lock()
	defer mu.Unlock()
	// 1. 云游商店买了 id=3(铜钱2份) & id=5(道缘2份)，绝未买 id=10(4431元宝档)!
	if len(travelBuys) != 2 || travelBuys[0] != [2]int32{3, 2} || travelBuys[1] != [2]int32{5, 2} {
		t.Fatalf("unexpected travelBuys: %v", travelBuys)
	}
	// 2. 圣域竞技场买了 2 次 goods_id=1，且写入动态缓存
	if len(superSportBuys) != 2 || len(protocol.GetCachedSaSuperSportGoods()) != 1 {
		t.Fatalf("unexpected superSportBuys=%v cache=%d", superSportBuys, len(protocol.GetCachedSaSuperSportGoods()))
	}
	// 3. 界渊商店兑了 id=4 2份，跳过了 isMax=1 的 id=1
	if len(abyssExchanges) != 1 || abyssExchanges[0] != [2]int32{4, 2} {
		t.Fatalf("unexpected abyssExchanges: %v", abyssExchanges)
	}
	// 4. 无尽龙域激活了祝福 3 & 召唤了幸运日 5
	if len(dragonBlessings) != 1 || dragonBlessings[0] != 3 || len(dragonLuckyDays) != 1 || dragonLuckyDays[0] != 5 {
		t.Fatalf("unexpected dragon buys: bless=%v lucky=%v", dragonBlessings, dragonLuckyDays)
	}
	// 5. 山海商店逐份买了 2 次 shop_id=13（第3次山海石不足停止）
	if len(shanhaiBuys) != 2 || shanhaiBuys[0] != 13 {
		t.Fatalf("unexpected shanhaiBuys: %v", shanhaiBuys)
	}
	// 6. 荣誉商店买了 shop_id=7 10份
	if len(arenaBuys) != 1 || arenaBuys[0] != [2]int32{7, 10} {
		t.Fatalf("unexpected arenaBuys: %v", arenaBuys)
	}
	// 7. 仙盟商店兑了 2 次卡魂 1
	if len(stUnionBuys) != 2 || stUnionBuys[0] != 1 {
		t.Fatalf("unexpected stUnionBuys: %v", stUnionBuys)
	}
	// 8. 圣盟商店兑了 2 次 awardID=9，跳过 needLevel=8 的 awardID=10，且写入动态缓存
	if len(saUnionBuys) != 2 || saUnionBuys[0] != 9 || len(protocol.GetCachedSaUnionShopGoods()) != 1 && len(protocol.GetCachedSaUnionShopGoods()) != 2 {
		t.Fatalf("unexpected saUnionBuys=%v cache=%d", saUnionBuys, len(protocol.GetCachedSaUnionShopGoods()))
	}
}
