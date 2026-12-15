package daily

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

type shopBuyCall struct {
	index int8
	count int16
}

func parseBuyCall(payload []byte) shopBuyCall {
	return shopBuyCall{
		index: int8(payload[0]),
		count: int16(binary.BigEndian.Uint16(payload[1:3])),
	}
}

func openDaoyuanShopTestDict(t *testing.T) dictionary.Repository {
	t.Helper()
	repo, err := dictionary.NewRepository("")
	if err != nil {
		t.Fatalf("打开测试字典失败: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

func newDaoyuanShopMockSession(t *testing.T, handler func(net.Conn, *protocol.Packet)) *client.RoleSession {
	t.Helper()
	return newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDSaintAreaLoginInfo {
			// 快速返回空凭据，跳过 5s 圣域凭据超时，直接验证商店主逻辑。
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDSaintAreaLoginInfo, nil))
			return
		}
		handler(conn, pkt)
	})
}

func buildShopListPayload(items ...protocol.DaoyuanShopItem) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(items)))
	for _, it := range items {
		w.WriteInt8(it.Index)
		w.WriteInt32(it.ItemID)
		w.WriteInt16(it.RemainCount)
		w.WriteInt16(it.Discount)
	}
	return w.Bytes()
}

func TestDaoyuanVipShopRoutine_ListSilentDropCooldown(t *testing.T) {
	sess := newDaoyuanShopMockSession(t, func(net.Conn, *protocol.Packet) {
		// 列表查询模拟服务端静默丢包：不回包。
	})
	defer sess.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("列表无回包应返回 CooldownError, 实际: %v", err)
	}
}

func TestDaoyuanVipShopRoutine_PackFullStops(t *testing.T) {
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabFive:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildShopListPayload(protocol.DaoyuanShopItem{
						Index: 56, ItemID: itemShenJiaJingShi, RemainCount: 2, Discount: 100,
					}),
				))
			case protocol.DaoyuanVipShopTabEight:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildShopListPayload(),
				))
			}
		case protocol.ActionIDDaoyuanShopBuy:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanShopBuy,
				[]byte{protocol.DaoyuanShopResultPackFull, 0, 0}))
		}
	})
	defer sess.Close()

	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrBagFull) {
		t.Fatalf("背包已满应返回 ErrBagFull, 实际: %v", err)
	}
}

// TestDaoyuanVipShopRoutine_SaintAreaClosedSkips 验证圣域功能未开放时直接跳过，
// 不再回退主服产生必然的 132 静默丢包。
func TestDaoyuanVipShopRoutine_SaintAreaClosedSkips(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})
	var shopCalls int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(serverConn,
					protocol.BuildPlayerFunctionsResultPacket(nil))
			case protocol.ActionIDDaoyuanVipShopList, protocol.ActionIDDaoyuanShopBuy:
				atomic.AddInt32(&shopCalls, 1)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-daoyuan-sa-closed",
		RoleName:   "圣域未开放测试",
		ServerAddr: "mock-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	defer sess.Close()
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got := atomic.LoadInt32(&shopCalls); got != 0 {
		t.Fatalf("圣域未开放时不应发送 132 业务请求, 实际 %d 次", got)
	}
}

// TestDaoyuanVipShopRoutine_BuysWeeklyTianHunTuMoLingAndShenJiaByStock 验证进入每个 VIP 商店后，
// 先列举全部商品，再严格按 YAML 清单顺序与服务端剩余库存一次性购齐，未列入清单的商品绝不购买。
func TestDaoyuanVipShopRoutine_BuysWeeklyTianHunTuMoLingAndShenJiaByStock(t *testing.T) {
	var mu sync.Mutex
	var buys []shopBuyCall

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabFive:
				// 故意按服务端乱序下发，并混入未在 YAML 列表里的铜钱商品黄玉牌(37)。
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildShopListPayload(
						protocol.DaoyuanShopItem{Index: 37, ItemID: 347, RemainCount: 100, Discount: 100},
						protocol.DaoyuanShopItem{Index: 56, ItemID: itemShenJiaJingShi, RemainCount: 10, Discount: 100},
						protocol.DaoyuanShopItem{Index: 50, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 47, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
					),
				))
			case protocol.DaoyuanVipShopTabEight:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildShopListPayload(
						protocol.DaoyuanShopItem{Index: 49, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 48, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						// 元宝档轮回石 (id=40, ingot_price=500)，不应被购买
						protocol.DaoyuanShopItem{Index: 40, ItemID: 4431, RemainCount: 1, Discount: 100},
					),
				))
			}
		case protocol.ActionIDDaoyuanShopBuy:
			mu.Lock()
			buys = append(buys, parseBuyCall(pkt.Payload))
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopBuy,
				[]byte{protocol.DaoyuanShopResultSuccess, 0, 0},
			))
		}
	})
	defer sess.Close()

	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("本周全部购齐应返回次日重置 CooldownError, 实际: %v", err)
	}

	want := []shopBuyCall{
		{index: 47, count: 1},
		{index: 50, count: 1},
		{index: 56, count: 10},
		{index: 48, count: 1},
		{index: 49, count: 1},
	}
	mu.Lock()
	defer mu.Unlock()
	if len(buys) != len(want) {
		t.Fatalf("购买请求 = %+v, want %+v", buys, want)
	}
	for i := range want {
		if buys[i] != want[i] {
			t.Fatalf("购买请求[%d] = %+v, want %+v (全序列 %+v)", i, buys[i], want[i], buys)
		}
	}
}

// TestDaoyuanVipShopRoutine_BlocksIngotItemsFromConfig 验证即使用户在配置中误填元宝商品
// (例如 VIP8 轮回石 4431, ingot_price=500)，也会被字典元宝红线拦截，绝不发送购买封包。
func TestDaoyuanVipShopRoutine_BlocksIngotItemsFromConfig(t *testing.T) {
	var buyCalls int32
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanVipShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanVipShopList,
				buildShopListPayload(
					protocol.DaoyuanShopItem{Index: 40, ItemID: 4431, RemainCount: 1, Discount: 100},
				),
			))
		case protocol.ActionIDDaoyuanShopBuy:
			atomic.AddInt32(&buyCalls, 1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopBuy,
				[]byte{protocol.DaoyuanShopResultSuccess, 0, 0},
			))
		}
	})
	defer sess.Close()

	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		VIP5Items: []int32{},
		VIP8Items: []int32{4431},
		DictRepo:  openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("无安全可买目标应冷却至次日重置, 实际: %v", err)
	}
	if got := atomic.LoadInt32(&buyCalls); got != 0 {
		t.Fatalf("元宝商品绝不应发起购买请求, 实际 %d 次", got)
	}
}

// TestDaoyuanVipShopRoutine_NoDaoYuanDegradesBatchAndStillBuysCheaper 验证道缘不足买全额库存时：
// 1. 买不起 1000 道缘天魂，仍能买下 500 道缘屠魔令；
// 2. 神甲晶石先按库存 10 发起批量购买失败后，自动降级逐个买下剩余道缘可负担的 2 份；
// 3. 最终返回 4h 短冷却等待道缘补充后再补买。
func TestDaoyuanVipShopRoutine_NoDaoYuanDegradesBatchAndStillBuysCheaper(t *testing.T) {
	var mu sync.Mutex
	var succeeded []shopBuyCall
	daoyuan := int32(850)

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabFive:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildShopListPayload(
						protocol.DaoyuanShopItem{Index: 47, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 50, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 56, ItemID: itemShenJiaJingShi, RemainCount: 10, Discount: 100},
					),
				))
			case protocol.DaoyuanVipShopTabEight:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildShopListPayload(
						protocol.DaoyuanShopItem{Index: 48, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 49, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
					),
				))
			}
		case protocol.ActionIDDaoyuanShopBuy:
			bc := parseBuyCall(pkt.Payload)
			unitPrice := int32(1000)
			switch bc.index {
			case 49, 50:
				unitPrice = 500
			case 56:
				unitPrice = 150
			}
			totalCost := unitPrice * int32(bc.count)
			mu.Lock()
			if daoyuan >= totalCost {
				daoyuan -= totalCost
				succeeded = append(succeeded, bc)
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanShopBuy,
					[]byte{protocol.DaoyuanShopResultSuccess, 0, 0},
				))
			} else {
				mu.Unlock()
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanShopBuy,
					[]byte{protocol.DaoyuanShopResultNoDaoYuan, 0, 0},
				))
			}
		}
	})
	defer sess.Close()

	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("道缘不足应返回短冷却 CooldownError, 实际: %v", err)
	}
	rem := time.Until(cd.Until)
	if rem < daoyuanShortRetryCooldown-time.Minute || rem > daoyuanShortRetryCooldown+time.Minute {
		t.Fatalf("道缘不足冷却时长 = %v, want ~%v", rem, daoyuanShortRetryCooldown)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []shopBuyCall{
		{index: 50, count: 1},
		{index: 56, count: 1},
		{index: 56, count: 1},
	}
	if len(succeeded) != len(want) {
		t.Fatalf("850 道缘应买下屠魔令×1 + 神甲晶石×1×2, 实际: %+v", succeeded)
	}
	for i := range want {
		if succeeded[i] != want[i] {
			t.Fatalf("succeeded[%d] = %+v, want %+v (全序列 %+v)", i, succeeded[i], want[i], succeeded)
		}
	}
}

// TestDaoyuanVipShopRoutine_VIPPrecheckFiltersTabs 验证 VIP 等级过滤：
// VIP<5 不发起任何商店查询；VIP6 仅查 VIP5 不查 VIP8。
func TestDaoyuanVipShopRoutine_VIPPrecheckFiltersTabs(t *testing.T) {
	var tabs []uint8
	var mu sync.Mutex

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDDaoyuanVipShopList {
			mu.Lock()
			tabs = append(tabs, pkt.Payload[0])
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanVipShopList,
				buildShopListPayload(),
			))
		}
	})
	defer sess.Close()

	// VIP4 角色：直接跳过，零 132 请求。
	sess.UpdatePlayerState(func(st *client.PlayerState) {
		st.Level = 150
		st.VIP = 4
	})
	if err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("VIP4 execute error: %v", err)
	}
	mu.Lock()
	if len(tabs) != 0 {
		t.Fatalf("VIP4 不应查询商店列表, 实际 tabs=%v", tabs)
	}
	mu.Unlock()

	// VIP6 角色：仅查询 VIP5 (tab=10)，不查 VIP8 (tab=11)。
	sess.UpdatePlayerState(func(st *client.PlayerState) {
		st.Level = 300
		st.VIP = 6
	})
	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("VIP6 购齐后应返回冷却, 实际: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(tabs) != 1 || tabs[0] != protocol.DaoyuanVipShopTabFive {
		t.Fatalf("VIP6 应只查 VIP5 页签(%d), 实际 tabs=%v", protocol.DaoyuanVipShopTabFive, tabs)
	}
}

// TestDaoyuanVipShopRoutine_CoinOnlyRequiresBothListAndCoin 验证双重门禁 (AND 规则)：
// - 47 天魂 / 50 屠魔令：在清单中但是道缘档 -> 跳过；
// - 52 仙令：是铜钱档但不在清单中 -> 跳过；
// - 37 黄玉牌：同时在清单中且为铜钱档 -> 按库存 100 一次性购买。
func TestDaoyuanVipShopRoutine_CoinOnlyRequiresBothListAndCoin(t *testing.T) {
	var mu sync.Mutex
	var buys []shopBuyCall

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanVipShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanVipShopList,
				buildShopListPayload(
					protocol.DaoyuanShopItem{Index: 47, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
					protocol.DaoyuanShopItem{Index: 50, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
					protocol.DaoyuanShopItem{Index: 52, ItemID: 1743, RemainCount: 200, Discount: 100}, // 仙令 (铜钱，但未配置在清单中)
					protocol.DaoyuanShopItem{Index: 37, ItemID: 347, RemainCount: 100, Discount: 100},  // 黄玉牌 (铜钱，且在清单中)
				),
			))
		case protocol.ActionIDDaoyuanShopBuy:
			mu.Lock()
			buys = append(buys, parseBuyCall(pkt.Payload))
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopBuy,
				[]byte{protocol.DaoyuanShopResultSuccess, 0, 0},
			))
		}
	})
	defer sess.Close()

	err := NewDaoyuanVipShopRoutine(DaoyuanVipShopConfig{
		VIP5Items: []int32{itemTianHunPack, itemTuMoLing, 347},
		VIP8Items: []int32{},
		CoinOnly:  true,
		DictRepo:  openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("购齐符合条件的目标后应冷却至次日重置, 实际: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(buys) != 1 || buys[0] != (shopBuyCall{index: 37, count: 100}) {
		t.Fatalf("coin_only + YAML 清单交集应仅按库存买黄玉牌(37)×100, 实际: %+v", buys)
	}
}
