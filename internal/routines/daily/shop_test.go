package daily

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"strings"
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
		if pkt.ActionID == protocol.ActionIDSaintAreaLoginInfo || pkt.ActionID == protocol.ActionIDStcLoginGetInfo {
			// 快速返回空凭据，跳过跨服/圣域凭据超时，直接验证商店主逻辑。
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
			return
		}
		if pkt.ActionID == protocol.ActionIDNewStTravelShopPanel {
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0, 0, 0}))
			return
		}
		handler(conn, pkt)
	})
}

func buildNormalShopListPayload(items ...protocol.DaoyuanShopItem) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(items)))
	for _, it := range items {
		w.WriteInt8(it.Index)
		w.WriteInt16(it.RemainCount)
		w.WriteInt16(it.Discount)
	}
	w.WriteUint8(0)
	return w.Bytes()
}

func buildVipShopListPayload(items ...protocol.DaoyuanShopItem) []byte {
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

func TestShopRoutine_ListSilentDropCooldown(t *testing.T) {
	sess := newDaoyuanShopMockSession(t, func(net.Conn, *protocol.Packet) {
		// 列表查询模拟服务端静默丢包：不回包。
	})
	defer sess.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	err := NewShopRoutine(ShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("列表无回包应返回 CooldownError, 实际: %v", err)
	}
}

func TestShopRoutine_PackFullStops(t *testing.T) {
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			if pkt.Payload[0] == protocol.DaoyuanVipShopTabFive {
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(protocol.DaoyuanShopItem{
						Index: 56, ItemID: itemShenJiaJingShi, RemainCount: 2, Discount: 100,
					}),
				))
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanVipShopList,
				buildVipShopListPayload(),
			))
		case protocol.ActionIDDaoyuanShopBuy:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDaoyuanShopBuy,
				[]byte{protocol.DaoyuanShopResultPackFull, 0, 0}))
		}
	})
	defer sess.Close()

	err := NewShopRoutine(ShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrBagFull) {
		t.Fatalf("背包已满应返回 ErrBagFull, 实际: %v", err)
	}
}

func TestShopRoutine_SaintAreaClosedSkips(t *testing.T) {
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
			case protocol.ActionIDDaoyuanShopList, protocol.ActionIDDaoyuanVipShopList, protocol.ActionIDDaoyuanShopBuy:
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

	if err := NewShopRoutine(ShopConfig{
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got := atomic.LoadInt32(&shopCalls); got != 0 {
		t.Fatalf("圣域未开放时不应发送 132 业务请求, 实际 %d 次", got)
	}
}

// TestShopRoutine_TraversesAllFourShopsWithFlatItemList 验证统一商品清单自动遍历
// 普通道缘商店(132/0) + VIP2(9) + VIP5(10) + VIP8(11) 全部 4 个商店，按库存买齐；
// 同 item_id 同时存在道缘档与元宝档（如普通商店器魂 id=4 道缘 vs id=6 元宝）时仅买道缘档、拦截元宝档，
// 且未列入清单的商品绝不购买。
func TestShopRoutine_TraversesAllFourShopsWithFlatItemList(t *testing.T) {
	var mu sync.Mutex
	var buys []shopBuyCall

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(
					protocol.DaoyuanShopItem{Index: 4, RemainCount: 5, Discount: 100},    // 器魂 (2263, 20道缘)
					protocol.DaoyuanShopItem{Index: 6, RemainCount: 1500, Discount: 100}, // 器魂 (2263, 2元宝 -> 拦截)
					protocol.DaoyuanShopItem{Index: 5, RemainCount: 10, Discount: 100},   // 血脉精华 (未在清单 -> 跳过)
				),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabTwo:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 29, ItemID: 347, RemainCount: 100, Discount: 100}, // 黄玉牌 (铜钱)
						protocol.DaoyuanShopItem{Index: 64, ItemID: 6636, RemainCount: 20, Discount: 100}, // 金如意碎片 (元宝)
					),
				))
			case protocol.DaoyuanVipShopTabFive:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 37, ItemID: 347, RemainCount: 100, Discount: 100},
						protocol.DaoyuanShopItem{Index: 56, ItemID: itemShenJiaJingShi, RemainCount: 10, Discount: 100},
						protocol.DaoyuanShopItem{Index: 50, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 47, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 52, ItemID: 1743, RemainCount: 200, Discount: 100}, // 仙令 (未在清单)
					),
				))
			case protocol.DaoyuanVipShopTabEight:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 49, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 48, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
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

	err := NewShopRoutine(ShopConfig{
		Items:    []int32{2263, 347, itemTianHunPack, itemTuMoLing, itemShenJiaJingShi},
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("全部购齐应返回次日重置 CooldownError, 实际: %v", err)
	}

	want := []shopBuyCall{
		{index: 4, count: 5},    // 普通商店: 器魂(道缘)
		{index: 29, count: 100}, // VIP2商店: 黄玉牌(铜钱)
		{index: 37, count: 100}, // VIP5商店: 黄玉牌(铜钱)
		{index: 47, count: 1},   // VIP5商店: 天魂
		{index: 50, count: 1},   // VIP5商店: 屠魔令
		{index: 56, count: 10},  // VIP5商店: 神甲晶石
		{index: 48, count: 1},   // VIP8商店: 天魂
		{index: 49, count: 1},   // VIP8商店: 屠魔令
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

// TestShopRoutine_BlocksIngotAndUnlimitedItems 验证即使用户在配置中误填元宝商品
// (轮回石 4431) 或无限限购商品 (普通商店仙果 id=9, item_num=0, is_max_limit=1)，均被拦截绝不购买。
func TestShopRoutine_BlocksIngotAndUnlimitedItems(t *testing.T) {
	var buyCalls int32
	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(
					protocol.DaoyuanShopItem{Index: 9, RemainCount: 99, Discount: 100}, // 仙果 (3785, 无限限购)
				),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			if pkt.Payload[0] == protocol.DaoyuanVipShopTabEight {
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 40, ItemID: 4431, RemainCount: 1, Discount: 100},
					),
				))
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanVipShopList,
				buildVipShopListPayload(),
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

	err := NewShopRoutine(ShopConfig{
		Items:    []int32{3785, 4431},
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("无安全可买目标应冷却至次日重置, 实际: %v", err)
	}
	if got := atomic.LoadInt32(&buyCalls); got != 0 {
		t.Fatalf("元宝商品与无限限购商品绝不应发起购买请求, 实际 %d 次", got)
	}
}

// TestShopRoutine_NoDaoYuanDegradesBatchAndStillBuysCheaper 验证道缘不足买全额库存时：
// 买不起 1000 道缘天魂，仍能买下 500 道缘屠魔令；神甲晶石批量买 10 失败后自动降级逐份买下可负担的 2 份，
// 并返回 4h 短冷却。
func TestShopRoutine_NoDaoYuanDegradesBatchAndStillBuysCheaper(t *testing.T) {
	var mu sync.Mutex
	var succeeded []shopBuyCall
	daoyuan := int32(850)

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabTwo:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(),
				))
			case protocol.DaoyuanVipShopTabFive:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 47, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 50, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 56, ItemID: itemShenJiaJingShi, RemainCount: 10, Discount: 100},
					),
				))
			case protocol.DaoyuanVipShopTabEight:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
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

	err := NewShopRoutine(ShopConfig{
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

// TestShopRoutine_VIPPrecheckFiltersTabs 验证 VIP 等级自动决定遍历的商店集合：
// VIP0 只查普通商店(132/0)；VIP3 查普通+VIP2(9)；VIP6 查普通+VIP2(9)+VIP5(10)。
func TestShopRoutine_VIPPrecheckFiltersTabs(t *testing.T) {
	var normalCalls atomic.Int32
	var vipTabs []uint8
	var mu sync.Mutex

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			normalCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			mu.Lock()
			vipTabs = append(vipTabs, pkt.Payload[0])
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanVipShopList,
				buildVipShopListPayload(),
			))
		}
	})
	defer sess.Close()
	dict := openDaoyuanShopTestDict(t)

	// VIP0: 仅查普通商店
	sess.UpdatePlayerState(func(st *client.PlayerState) {
		st.Level = 150
		st.VIP = 0
	})
	_ = NewShopRoutine(ShopConfig{DictRepo: dict}).Execute(context.Background(), sess, nil)
	mu.Lock()
	if normalCalls.Load() != 1 || len(vipTabs) != 0 {
		t.Fatalf("VIP0 应仅查普通商店, normal=%d vipTabs=%v", normalCalls.Load(), vipTabs)
	}
	normalCalls.Store(0)
	vipTabs = nil
	mu.Unlock()

	// VIP3: 查普通商店 + VIP2(9)
	sess.UpdatePlayerState(func(st *client.PlayerState) {
		st.Level = 200
		st.VIP = 3
	})
	_ = NewShopRoutine(ShopConfig{DictRepo: dict}).Execute(context.Background(), sess, nil)
	mu.Lock()
	if normalCalls.Load() != 1 || len(vipTabs) != 1 || vipTabs[0] != protocol.DaoyuanVipShopTabTwo {
		t.Fatalf("VIP3 应查普通+VIP2, normal=%d vipTabs=%v", normalCalls.Load(), vipTabs)
	}
	normalCalls.Store(0)
	vipTabs = nil
	mu.Unlock()

	// VIP6: 查普通商店 + VIP2(9) + VIP5(10)，不查 VIP8(11)
	sess.UpdatePlayerState(func(st *client.PlayerState) {
		st.Level = 300
		st.VIP = 6
	})
	_ = NewShopRoutine(ShopConfig{DictRepo: dict}).Execute(context.Background(), sess, nil)
	mu.Lock()
	defer mu.Unlock()
	if normalCalls.Load() != 1 || len(vipTabs) != 2 ||
		vipTabs[0] != protocol.DaoyuanVipShopTabTwo || vipTabs[1] != protocol.DaoyuanVipShopTabFive {
		t.Fatalf("VIP6 应查普通+VIP2+VIP5, normal=%d vipTabs=%v", normalCalls.Load(), vipTabs)
	}
}

// TestShopRoutine_CoinOnlyRequiresBothListAndCoin 验证双重门禁 (AND 规则) 在全商店生效：
// - 47/48 天魂、50/49 屠魔令：在清单中但是道缘档 -> 跳过；
// - 52 仙令：是铜钱档但不在清单中 -> 跳过；
// - 29(VIP2) / 37(VIP5) 黄玉牌：同时在清单中且为铜钱档 -> 两个商店均按库存 100 购齐。
func TestShopRoutine_CoinOnlyRequiresBothListAndCoin(t *testing.T) {
	var mu sync.Mutex
	var buys []shopBuyCall

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(
					protocol.DaoyuanShopItem{Index: 4, RemainCount: 10, Discount: 100}, // 器魂(道缘)
				),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabTwo:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 29, ItemID: 347, RemainCount: 100, Discount: 100},
					),
				))
			case protocol.DaoyuanVipShopTabFive:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 47, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 50, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 52, ItemID: 1743, RemainCount: 200, Discount: 100},
						protocol.DaoyuanShopItem{Index: 37, ItemID: 347, RemainCount: 100, Discount: 100},
					),
				))
			case protocol.DaoyuanVipShopTabEight:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 48, ItemID: itemTianHunPack, RemainCount: 1, Discount: 100},
						protocol.DaoyuanShopItem{Index: 49, ItemID: itemTuMoLing, RemainCount: 1, Discount: 100},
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

	err := NewShopRoutine(ShopConfig{
		Items:    []int32{itemTianHunPack, itemTuMoLing, 347},
		CoinOnly: true,
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("购齐符合条件的目标后应冷却至次日重置, 实际: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []shopBuyCall{
		{index: 29, count: 100},
		{index: 37, count: 100},
	}
	if len(buys) != len(want) || buys[0] != want[0] || buys[1] != want[1] {
		t.Fatalf("coin_only + 统一清单交集应仅按库存买 VIP2/VIP5 黄玉牌(29/37)×100, 实际: %+v", buys)
	}
}

// TestShopRoutine_MultiSlotIngotDuplicateLogsInfoNotWarn 验证同道具存在非元宝槽与元宝槽时
// （同页签如 2471 高级灵石 index=11/12，或跨页签如 1740 境界点 index=46/26），
// 跳过元宝副本槽仅记录 INFO 而非 WARN；仅当配置道具全部槽位均需元宝时才打 WARN。
func TestShopRoutine_MultiSlotIngotDuplicateLogsInfoNotWarn(t *testing.T) {
	var logBuf bytes.Buffer
	oldLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(oldLogger) })

	var mu sync.Mutex
	var buys []shopBuyCall

	sess := newDaoyuanShopMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDDaoyuanShopList:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDDaoyuanShopList,
				buildNormalShopListPayload(
					protocol.DaoyuanShopItem{Index: 11, RemainCount: 5, Discount: 100},  // 2471 高级灵石 (道源)
					protocol.DaoyuanShopItem{Index: 12, RemainCount: 10, Discount: 100}, // 2471 高级灵石 (元宝副本)
					protocol.DaoyuanShopItem{Index: 46, RemainCount: 10, Discount: 100}, // 1740 境界点 (普通店元宝)
					protocol.DaoyuanShopItem{Index: 22, RemainCount: 5, Discount: 100},  // 5398 仅元宝道具 (无非元宝槽)
				),
			))
		case protocol.ActionIDDaoyuanVipShopList:
			switch pkt.Payload[0] {
			case protocol.DaoyuanVipShopTabTwo:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(
						protocol.DaoyuanShopItem{Index: 26, ItemID: 1740, RemainCount: 3, Discount: 100}, // 1740 境界点 (VIP2 道源)
					),
				))
			default:
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDaoyuanVipShopList,
					buildVipShopListPayload(),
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

	_ = NewShopRoutine(ShopConfig{
		Items:    []int32{2471, 1740, 5398},
		DictRepo: openDaoyuanShopTestDict(t),
	}).Execute(context.Background(), sess, nil)

	mu.Lock()
	bought := append([]shopBuyCall(nil), buys...)
	mu.Unlock()
	if len(bought) != 2 || bought[0] != (shopBuyCall{index: 11, count: 5}) || bought[1] != (shopBuyCall{index: 26, count: 3}) {
		t.Fatalf("应仅购入非元宝槽 11 与 26，实际: %+v", bought)
	}

	logs := logBuf.String()
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, "item_id=2471") && strings.Contains(line, "level=WARN") {
			t.Fatalf("2471 存在道源槽，跳过元宝副本槽不应打 WARN: %s", line)
		}
		if strings.Contains(line, "item_id=1740") && strings.Contains(line, "level=WARN") {
			t.Fatalf("1740 在 VIP2 存在道源槽，跳过普通店元宝槽不应打 WARN: %s", line)
		}
	}
	if !strings.Contains(logs, "道缘商店同道具存在元宝副本槽位") {
		t.Fatalf("应输出 INFO 级副本槽跳过日志，实际:\n%s", logs)
	}
	if meta, err := openDaoyuanShopTestDict(t).GetDaoyuanShopItem(22); err == nil && meta != nil && meta.IngotPrice > 0 {
		if !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "item_id=5398") {
			t.Fatalf("纯元宝配置项 5398 应记录 WARN，实际:\n%s", logs)
		}
	}
}
