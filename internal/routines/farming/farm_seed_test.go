package farming

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestFarmPurchaseCandidates_PreferredThenOthers(t *testing.T) {
	seeds := []protocol.FarmSeedItem{
		{SeedID: 175},
		{SeedID: 169},
		{SeedID: 176},
		{SeedID: 171},
		{SeedID: 180},
		{SeedID: 169}, // 重复项只保留一次
	}
	got := farmPurchaseCandidates(seeds)
	want := []int32{176, 169, 171, 175, 180}
	if len(got) != len(want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("candidates = %v, want %v", got, want)
		}
	}
}

func TestFarmPurchaseCandidates_CheapestCoinSeedFirst(t *testing.T) {
	seeds := []protocol.FarmSeedItem{
		{SeedID: 171, BuyNeedCoin: 1_000_000},
		{SeedID: 174, BuyNeedCoin: 500_000},
		{SeedID: 175, BuyNeedCoin: 200_000},
		{SeedID: 176, BuyNeedIngot: 30},
		{SeedID: 169, BuyNeedIngot: 20},
	}
	got := farmPurchaseCandidates(seeds)
	// 主力种子 176/169/171/174 优先（由调用方按元宝价跳过），
	// 其余未知种子按铜钱价格升序（175 在 174 之后）。
	want := []int32{176, 169, 171, 174, 175}
	rank := map[int32]int{}
	for i, id := range got {
		rank[id] = i
	}
	if rank[176] != 0 || rank[169] != 1 || rank[171] != 2 || rank[174] != 3 || rank[175] != 4 {
		t.Fatalf("candidates order = %v, want %v", got, want)
	}
}

// TestFarmCoinCandidateSummary 验证诊断日志只汇总铜钱计价且仍有次数的种子。
func TestFarmCoinCandidateSummary(t *testing.T) {
	seeds := []protocol.FarmSeedItem{
		{SeedID: 176, BuyNeedCoin: 1_500_000, RemainTimes: 3},
		{SeedID: 169, BuyNeedIngot: 30, RemainTimes: 3},
		{SeedID: 171, BuyNeedCoin: 0, RemainTimes: 3},
		{SeedID: 175, BuyNeedCoin: 200_000, RemainTimes: 0},
		{SeedID: 180, BuyNeedCoin: 300_000, RemainTimes: 1},
	}
	if got := farmCoinCandidateSummary(seeds); got != "176:1500000:3,180:300000:1" {
		t.Fatalf("summary = %q", got)
	}
}

func TestFarmCanAffordSeed_KeepsEqualReserve(t *testing.T) {
	cases := []struct {
		coins int64
		price int32
		want  bool
	}{
		{coins: 0, price: 1_000_000, want: true},          // 余额未知不拦截
		{coins: 1_900_000, price: 1_500_000, want: false}, // s0 实测：1.5M 占余额 79%
		{coins: 3_000_000, price: 1_500_000, want: true},
		{coins: 1_000_000, price: 500_000, want: true},
		{coins: 900_000, price: 500_000, want: false},
	}
	for _, c := range cases {
		if got := farmCanAffordSeed(c.coins, c.price); got != c.want {
			t.Errorf("farmCanAffordSeed(%d, %d) = %v, want %v", c.coins, c.price, got, c.want)
		}
	}
}

func TestFarmPlantCandidates_OnlyOwnedPreferredFirst(t *testing.T) {
	owned := map[int32]int32{
		176: 0,
		169: 2,
		171: 0,
		175: 1,
		180: 3,
	}
	got := farmPlantCandidates(owned)
	want := []int32{169, 175, 180}
	if len(got) != len(want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("candidates = %v, want %v", got, want)
		}
	}
}

func TestFarmPlantCandidates_Empty(t *testing.T) {
	if got := farmPlantCandidates(map[int32]int32{176: 0, 169: 0}); len(got) != 0 {
		t.Fatalf("expected no candidates, got %v", got)
	}
}

// TestFarmSeedBuyBackoffPerRole 验证购买退避按角色隔离。
//
// 2026-11-14 实测: s1 的 buy_new_herbs 被拒绝时，旧实现用包级退避
// 同时阻塞了 s0 的正常补仓。
func TestFarmSeedBuyBackoffPerRole(t *testing.T) {
	until := time.Now().Add(time.Hour).Unix()
	blockFarmSeedBuy("role-s1", until)
	if got := farmSeedBuyBlockedUntil("role-s1"); got != until {
		t.Fatalf("s1 backoff = %d, want %d", got, until)
	}
	if got := farmSeedBuyBlockedUntil("role-s0"); got != 0 {
		t.Fatalf("s0 backoff = %d, want 0 (按角色隔离)", got)
	}
}

// TestHerbGardenRoutine_NeverFallsBackToLegacyPlantHerbs 验证当新药园所有种子均需元宝计价
// 且存在空闲土地时，绝不回退发送旧版 13/5 (plant_herbs) 或 13/12，严守 0 元宝红线。
func TestHerbGardenRoutine_NeverFallsBackToLegacyPlantHerbs(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})

	var legacyPlantCalls atomic.Int32
	var legacyCoinTreeCalls atomic.Int32
	var buySeedCalls atomic.Int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(serverConn, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDFarm,
					protocol.FunctionIDFarmNew,
				}))
			case protocol.ActionIDFarmGetInfo:
				resp, _ := protocol.BuildFarmGetInfoResultPacket(protocol.FarmGetInfoResult{
					Fields: []protocol.FarmField{{LandID: 58773, State: 1}},
				})
				_ = protocol.WritePacket(serverConn, resp)
			case protocol.ActionIDFarmGetPlantState:
				w := protocol.NewWriter()
				w.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDFarmGetSeeds:
				w := protocol.NewWriter()
				w.WriteUint16(2)
				// 线格式: SeedID, OwnedCount, RemainTimes, BuyNeedCoin, BuyNeedIngot
				for _, id := range []int32{176, 169} {
					w.WriteInt32(id).WriteInt32(0).WriteInt32(3).WriteInt32(0).WriteInt32(100)
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDFarmBuySeed:
				buySeedCalls.Add(1)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, []byte{0x08}))
			case protocol.ActionIDFarmCoinTreeInfo:
				legacyCoinTreeCalls.Add(1)
				w := protocol.NewWriter()
				w.WriteInt32(3).WriteInt32(0).WriteInt32(100).WriteInt32(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDFarmPlantHerbs:
				legacyPlantCalls.Add(1)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FarmPlantSuccess}))
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-no-legacy-ingot-plant",
		RoleName:   "药园红线守护",
		ServerAddr: "mock-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Coins = 10_000_000 })

	if err := NewHerbGardenRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := buySeedCalls.Load(); got != 0 {
		t.Fatalf("元宝计价种子不得触发买种 13/23，实际发送 %d 次", got)
	}
	if got := legacyCoinTreeCalls.Load(); got != 0 {
		t.Fatalf("不得回退查询旧版摇钱树 13/12，实际发送 %d 次", got)
	}
	if got := legacyPlantCalls.Load(); got != 0 {
		t.Fatalf("严禁发送旧版摇钱树播种 13/5（每次扣 100 元宝），实际发送 %d 次", got)
	}
}

// TestHerbGardenRoutine_RetriesAnotherSeedAfterDrop 验证首个种子购买被服务端
// 静默丢弃后会换用下一种铜钱种子；只有连续两个种子都无回包才进入 6 小时退避。
func TestHerbGardenRoutine_RetriesAnotherSeedAfterDrop(t *testing.T) {
	oldTimeout := farmCallTimeout
	farmCallTimeout = 150 * time.Millisecond
	t.Cleanup(func() { farmCallTimeout = oldTimeout })

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var buyCalls atomic.Int32
	var buyMu sync.Mutex
	bought := make([]int32, 0, 2)
	var serverWg sync.WaitGroup
	serverWg.Add(1)
	go func() {
		defer serverWg.Done()
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerLogin:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{
					0x00, 0x00, 0x00, 0x00, 0x04, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
					0x00, 0x00, 0x01, 0x00, 0x0b, 0x00, 0x00, 0x10, 0x85, 0x01,
				}))
			case protocol.ActionIDPlayerInitStep1:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep1,
					[]byte{0x00, 0x00, 0x13, 0x0f, 0x00, 0x02, 0x00, 0x00, 0x13, 0x0f, 0x00, 0x00, 0x13, 0x12}))
			case protocol.ActionIDPlayerInitStep2:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep2, []byte{0x00}))
			case protocol.ActionIDPlayerInitStep3:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep3, make([]byte, 8)))
			case protocol.ActionIDPlayerGetInfo:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{
					0x00, 0x09, 0xe6, 0xa2, 0xa6, 0xe4, 0xb8, 0x80, 0xe5, 0x9c, 0xba,
					0x00, 0x00, 0x01, 0x2c,
					0x00, 0x00, 0x9a, 0x37,
					0x00, 0x00, 0x00, 0x08, 0x6f, 0x93, 0xac, 0xf8,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x8c, 0x0a, 0xd1,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x8c, 0x0f, 0x99,
					0x00, 0x00, 0x01, 0x2c,
				}))
			case protocol.ActionHeartbeat:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionHeartbeat, []byte{0x06, 0x00, 0x0a, 0x28}))
			case protocol.ActionIDSaintAreaStatus:
				w := protocol.NewWriter()
				w.WriteUint8(protocol.SaintAreaStatusClose)
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDSaintAreaStatus, w.Bytes()))
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDFarm, protocol.FunctionIDFarmNew, protocol.FunctionIDAgate,
				}))
			case protocol.ActionIDFarmGetInfo:
				resp, _ := protocol.BuildFarmGetInfoResultPacket(protocol.FarmGetInfoResult{Fields: []protocol.FarmField{
					{LandID: 10, State: 1},
				}})
				_ = protocol.WritePacket(c2, resp)
			case protocol.ActionIDFarmGetPlantState:
				w := protocol.NewWriter()
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetPlantState, w.Bytes()))
			case protocol.ActionIDFarmGetSeeds:
				w := protocol.NewWriter()
				w.WriteUint16(2)
				// 176: 首选种子，本测模拟服务端对该种子静默丢弃。
				w.WriteInt32(176)
				w.WriteInt32(0)
				w.WriteInt32(3)
				w.WriteInt32(100)
				w.WriteInt32(0)
				// 169: 备选种子，可正常购买。
				w.WriteInt32(169)
				w.WriteInt32(0)
				w.WriteInt32(3)
				w.WriteInt32(50)
				w.WriteInt32(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetSeeds, w.Bytes()))
			case protocol.ActionIDFarmBuySeed:
				buyCalls.Add(1)
				r := protocol.NewReader(pkt.Payload)
				seedID, _ := r.ReadInt32()
				buyMu.Lock()
				bought = append(bought, seedID)
				buyMu.Unlock()
				if seedID == 169 {
					_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmBuySeed,
						[]byte{protocol.FarmStatusSuccess}))
				}
			case protocol.ActionIDFarmPlant:
				req, _ := protocol.ParseFarmPlantRequest(pkt.Payload)
				resp, _ := protocol.BuildFarmPlantResultPacket(protocol.FarmPlantResult{
					Success: true, LandID: req.LandID, Cooldown: 28800,
				})
				_ = protocol.WritePacket(c2, resp)
			case protocol.ActionIDFarmHarvest:
				resp, _ := protocol.BuildFarmHarvestResultPacket(protocol.FarmHarvestResult{Success: false})
				_ = protocol.WritePacket(c2, resp)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID: "role-farmer-retry", RoleName: "换种重试", Username: "farmer_retry",
		Hash: "dummy", ServerAddr: "farm-retry-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("session.Start 失败: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		t.Fatalf("会话未进入激活态: %s", sess.State())
	}

	execCtx, execCancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer execCancel()
	if err := NewHerbGardenRoutine().Execute(execCtx, sess, nil); err != nil &&
		!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("药园 Routine 执行失败: %v", err)
	}

	if got := buyCalls.Load(); got != 2 {
		t.Fatalf("应尝试 2 种种子购买, 实际 %d 次", got)
	}
	buyMu.Lock()
	got := append([]int32(nil), bought...)
	buyMu.Unlock()
	if len(got) != 2 || got[0] != 176 || got[1] != 169 {
		t.Fatalf("购买顺序 = %v, 期望 [176 169]", got)
	}
	// 成功购买后不应进入退避。
	if until := farmSeedBuyBlockedUntil("role-farmer-retry"); until != 0 {
		t.Fatalf("成功补仓后不应退避, blocked_until=%d", until)
	}
}

// TestHerbGardenRoutine_SkipsSpecialLandAndBacksOffUnharvestable 验证：
//  1. 13/21 返回 rawSeedOrState=2 的特殊占位地块会被识别为 FarmLandStateSpecial，
//     既不触发 13/25 采摘，也不会被误判为空地去触发买种子或播种；
//  2. 真实成熟地块 (rawSeedOrState=176) 采摘返回失败后会按 (role_id, land_id) 进入 6h 退避，
//     下一次巡检不再重复发送必然失败的 13/25 采摘请求。
func TestHerbGardenRoutine_SkipsSpecialLandAndBacksOffUnharvestable(t *testing.T) {
	const (
		roleID      = "role-farm-special-and-backoff"
		specialLand = int32(161476)
		stuckLand   = int32(182296)
	)
	oldTimeout := farmCallTimeout
	farmCallTimeout = 200 * time.Millisecond
	t.Cleanup(func() {
		farmCallTimeout = oldTimeout
		clearFarmHarvestBlock(roleID, specialLand)
		clearFarmHarvestBlock(roleID, stuckLand)
	})

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var buyCalls atomic.Int32
	var harvestCalls atomic.Int32
	var harvestMu sync.Mutex
	var harvestedLands []int32

	var serverWg sync.WaitGroup
	serverWg.Add(1)
	go func() {
		defer serverWg.Done()
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerLogin:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{
					0x00, 0x00, 0x00, 0x00, 0x04, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
					0x00, 0x00, 0x01, 0x00, 0x0b, 0x00, 0x00, 0x10, 0x85, 0x01,
				}))
			case protocol.ActionIDPlayerInitStep1:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep1,
					[]byte{0x00, 0x00, 0x13, 0x0f, 0x00, 0x02, 0x00, 0x00, 0x13, 0x0f, 0x00, 0x00, 0x13, 0x12}))
			case protocol.ActionIDPlayerInitStep2:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep2, []byte{0x00}))
			case protocol.ActionIDPlayerInitStep3:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep3, make([]byte, 8)))
			case protocol.ActionIDPlayerGetInfo:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{
					0x00, 0x09, 0xe6, 0xa2, 0xa6, 0xe4, 0xb8, 0x80, 0xe5, 0x9c, 0xba,
					0x00, 0x00, 0x01, 0x2c,
					0x00, 0x00, 0x9a, 0x37,
					0x00, 0x00, 0x00, 0x08, 0x6f, 0x93, 0xac, 0xf8,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x8c, 0x0a, 0xd1,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x8c, 0x0f, 0x99,
					0x00, 0x00, 0x01, 0x2c,
				}))
			case protocol.ActionHeartbeat:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionHeartbeat, []byte{0x06, 0x00, 0x0a, 0x28}))
			case protocol.ActionIDSaintAreaStatus:
				w := protocol.NewWriter()
				w.WriteUint8(protocol.SaintAreaStatusClose)
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDSaintAreaStatus, w.Bytes()))
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDFarm, protocol.FunctionIDFarmNew, protocol.FunctionIDAgate,
				}))
			case protocol.ActionIDFarmGetInfo:
				resp, _ := protocol.BuildFarmGetInfoResultPacket(protocol.FarmGetInfoResult{Fields: []protocol.FarmField{
					{LandID: specialLand, State: 1},
					{LandID: stuckLand, State: 1},
				}})
				_ = protocol.WritePacket(c2, resp)
			case protocol.ActionIDFarmGetPlantState:
				w := protocol.NewWriter()
				w.WriteUint16(2)
				// 特殊占位地块: cooldown=0, rawSeedOrState=2 -> FarmLandStateSpecial(4)
				w.WriteInt32(specialLand).WriteInt32(0).WriteInt32(0).WriteInt32(2).WriteBytes([]byte{1, 0, 0})
				// 真实成熟地块: cooldown=0, rawSeedOrState=176 -> State=3
				w.WriteInt32(stuckLand).WriteInt32(0).WriteInt32(0).WriteInt32(176).WriteBytes([]byte{1, 0, 0})
				w.WriteInt32(100)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetPlantState, w.Bytes()))
			case protocol.ActionIDFarmGetSeeds:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(176).WriteInt32(0).WriteInt32(3).WriteInt32(100).WriteInt32(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetSeeds, w.Bytes()))
			case protocol.ActionIDFarmBuySeed:
				buyCalls.Add(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmBuySeed, []byte{protocol.FarmStatusSuccess}))
			case protocol.ActionIDFarmHarvest:
				harvestCalls.Add(1)
				r := protocol.NewReader(pkt.Payload)
				landID, _ := r.ReadInt32()
				harvestMu.Lock()
				harvestedLands = append(harvestedLands, landID)
				harvestMu.Unlock()
				resp, _ := protocol.BuildFarmHarvestResultPacket(protocol.FarmHarvestResult{Success: false})
				_ = protocol.WritePacket(c2, resp)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID: roleID, RoleName: "特殊地块回归", Username: "farm_special",
		Hash: "dummy", ServerAddr: "farm-special-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("session.Start 失败: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		t.Fatalf("会话未进入激活态: %s", sess.State())
	}

	routine := NewHerbGardenRoutine()
	for round := 1; round <= 2; round++ {
		execCtx, execCancel := context.WithTimeout(context.Background(), 4*time.Second)
		err := routine.Execute(execCtx, sess, nil)
		execCancel()
		if err != nil {
			t.Fatalf("第 %d 轮执行失败: %v", round, err)
		}
	}

	if got := buyCalls.Load(); got != 0 {
		t.Fatalf("特殊占位地块不应触发买种子, buyCalls=%d", got)
	}
	if got := harvestCalls.Load(); got != 1 {
		t.Fatalf("仅应尝试采摘真实成熟地块 1 次（第二轮命中退避）, harvestCalls=%d", got)
	}
	harvestMu.Lock()
	gotLands := append([]int32(nil), harvestedLands...)
	harvestMu.Unlock()
	if len(gotLands) != 1 || gotLands[0] != stuckLand {
		t.Fatalf("harvestedLands = %v, want [%d]", gotLands, stuckLand)
	}
	if until := farmHarvestBlockedUntil(roleID, stuckLand); until <= time.Now().Unix() {
		t.Fatalf("采摘失败后应记录 6h 退避, until=%d", until)
	}
	if until := farmHarvestBlockedUntil(roleID, specialLand); until != 0 {
		t.Fatalf("特殊占位地块不应误记采摘退避, until=%d", until)
	}
}

// TestHerbGardenRoutine_SkipsSeedBuyWhenFarmNewClosed 验证果园(171)未开放时跳过 13/23 购种，
// 不触发静默丢包，同时仍继续巡检土地。
func TestHerbGardenRoutine_SkipsSeedBuyWhenFarmNewClosed(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var buyCalls atomic.Int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerGetFunctions:
				// 仅开放基础药园(15)，未开放果园(171)
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDFarm,
				}))
			case protocol.ActionIDFarmGetInfo:
				resp, _ := protocol.BuildFarmGetInfoResultPacket(protocol.FarmGetInfoResult{
					Fields: []protocol.FarmField{{LandID: 10, State: 1}},
				})
				_ = protocol.WritePacket(c2, resp)
			case protocol.ActionIDFarmGetPlantState:
				w := protocol.NewWriter()
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetPlantState, w.Bytes()))
			case protocol.ActionIDFarmGetSeeds:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(176).WriteInt32(0).WriteInt32(3).WriteInt32(100).WriteInt32(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetSeeds, w.Bytes()))
			case protocol.ActionIDFarmBuySeed:
				buyCalls.Add(1)
			case protocol.ActionIDFarmPlant:
				resp, _ := protocol.BuildFarmPlantResultPacket(protocol.FarmPlantResult{Success: false, LandID: 10})
				_ = protocol.WritePacket(c2, resp)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "role-farm-no-farmnew",
		RoleName:      "未开果园角色",
		ServerAddr:    "mock-pipe",
		Dialer:        func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Coins = 10_000_000 })

	if err := NewHerbGardenRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := buyCalls.Load(); got != 0 {
		t.Fatalf("果园(171)未开放时不得发送 13/23 购种请求，实际发送 %d 次", got)
	}
}

// TestRuneRefineRoutine_SkipsWhenAgateClosed 验证聚宝盆(88)未开放时跳过 16/3 查询，避免 8s 静默丢包。
func TestRuneRefineRoutine_SkipsWhenAgateClosed(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var runeCalls atomic.Int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDRune,
				}))
			case protocol.ActionIDRuneBatchList:
				runeCalls.Add(1)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "role-rune-no-agate",
		RoleName:      "未开聚宝盆角色",
		ServerAddr:    "mock-pipe",
		Dialer:        func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if err := NewRuneRefineRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := runeCalls.Load(); got != 0 {
		t.Fatalf("聚宝盆(88)未开放时不得发送 16/3，实际发送 %d 次", got)
	}
}

func TestPickStMineHole_SkipsProtectedHoles(t *testing.T) {
	now := int32(1700000000)
	holes := []protocol.StMineHole{
		{HoleID: 1, Status: protocol.StMineHoleCanBeRob, PlayerID: 10, PlayerLevel: 100, ProtectOverTimestamp: now + 600},
		{HoleID: 2, Status: protocol.StMineHoleCanBeRob, PlayerID: 20, PlayerLevel: 200, ProtectOverTimestamp: now - 10},
	}
	got, ok := pickStMineHole(holes, 999, now)
	if !ok || got.HoleID != 2 {
		t.Fatalf("应跳过保护期内矿洞 1 并选中非保护矿洞 2, got=(%v, %+v)", ok, got)
	}

	allProtected := []protocol.StMineHole{
		{HoleID: 1, Status: protocol.StMineHoleRob, PlayerID: 10, PlayerLevel: 100, ProtectOverTimestamp: now + 600},
	}
	if _, ok := pickStMineHole(allProtected, 999, now); ok {
		t.Fatal("全部矿洞均在保护期内时应返回 ok=false")
	}
}

func TestRuneRefineRoutine_BlockedByRoleIDPersistsAndReturnsCooldown(t *testing.T) {
	roleID := "rune-refine-role-block-test"
	runeRefineBlocked.Delete(roleID)
	defer runeRefineBlocked.Delete(roleID)

	var batchCalls atomic.Int32
	makeSess := func() *client.RoleSession {
		c1, c2 := net.Pipe()
		t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
		go func() {
			for {
				pkt, err := protocol.ReadPacket(c2)
				if err != nil {
					return
				}
				switch pkt.ActionID {
				case protocol.ActionIDPlayerGetFunctions:
					_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDAgate}))
				case protocol.ActionIDRuneBatchList:
					batchCalls.Add(1)
					// 模拟 16/3 静默丢包。
				}
			}
		}()
		s := client.NewRoleSession(client.SessionConfig{
			RoleID:        roleID,
			ServerAddr:    "mock-pipe",
			Dialer:        func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
			Authenticator: func(*client.RoleSession) error { return nil },
		})
		_ = s.Start(context.Background())
		t.Cleanup(s.Close)
		awaitCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.AwaitActive(awaitCtx); err != nil {
			t.Fatalf("AwaitActive: %v", err)
		}
		return s
	}

	s1 := makeSess()
	shortCtx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	err := NewRuneRefineRoutine().Execute(shortCtx, s1, nil)
	cancel()
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("16/3 静默超时应返回 12h CooldownError, got %v", err)
	}
	if batchCalls.Load() != 1 {
		t.Fatalf("首次应发起 1 次 16/3 请求, got %d", batchCalls.Load())
	}

	// 重连后的全新 RoleSession 实例（同 roleID）应直接命中 12h 冷却不再发包。
	s2 := makeSess()
	err2 := NewRuneRefineRoutine().Execute(context.Background(), s2, nil)
	if !errors.As(err2, &cd) {
		t.Fatalf("同 roleID 重连后应仍返回 CooldownError, got %v", err2)
	}
	if batchCalls.Load() != 1 {
		t.Fatalf("同 roleID 冷却期内不应再发 16/3, got %d", batchCalls.Load())
	}
}

func TestRuneRefineRoutine_SkipsWhenVIPZero(t *testing.T) {
	roleID := "rune-refine-vip0-test"
	runeRefineBlocked.Delete(roleID)
	defer runeRefineBlocked.Delete(roleID)

	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })

	var batchCalls atomic.Int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDAgate}))
			case protocol.ActionIDRuneBatchList:
				batchCalls.Add(1)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        roleID,
		ServerAddr:    "mock-pipe",
		Dialer:        func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(sess.Close)
	awaitCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := sess.AwaitActive(awaitCtx); err != nil {
		t.Fatalf("AwaitActive: %v", err)
	}
	sess.UpdatePlayerState(func(st *client.PlayerState) {
		st.Level = 144
		st.VIP = 0
	})

	err := NewRuneRefineRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("VIP=0 应返回 CooldownError, got %v", err)
	}
	if batchCalls.Load() != 0 {
		t.Fatalf("VIP=0 时不应发送 16/3，实际发送 %d 次", batchCalls.Load())
	}
}
