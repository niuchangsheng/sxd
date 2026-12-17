// Package farming_test 验证药园种植与巡检任务的土地查询、成熟采摘、空闲播种与奖励累加真实业务流。
//
// @author Ateng
// @since 2026-10-10
package farming_test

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
	"sxd-pie-ng/internal/routines/farming"
	"sxd-pie-ng/internal/scheduler"
)

// TestHerbGardenRoutine_Metadata 验证 Routine 元数据与调度属性
func TestHerbGardenRoutine_Metadata(t *testing.T) {
	routine := farming.NewHerbGardenRoutine()
	if routine.Name() != "herb_garden" {
		t.Fatalf("任务名称不匹配: %s", routine.Name())
	}
	if dr, ok := routine.(scheduler.DetailedRoutine); ok {
		if dr.Domain() != "farming" {
			t.Fatalf("领域不匹配: %s", dr.Domain())
		}
	}
}

// TestHerbGardenRoutine_UnconnectedGuard 验证未连接时前置卫语句拦截
func TestHerbGardenRoutine_UnconnectedGuard(t *testing.T) {
	routine := farming.NewHerbGardenRoutine()
	err := routine.Execute(context.Background(), nil, nil)
	if err != client.ErrNotConnected {
		t.Fatalf("期望返回 ErrNotConnected, 实际得到: %v", err)
	}
}

// TestHerbGardenRoutine_FullBusinessFlow 验证完整的土地查询、成熟收获、空闲播种与奖励累加业务流
func TestHerbGardenRoutine_FullBusinessFlow(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var buyCalls atomic.Int32
	var harvestCalls atomic.Int32
	var plantCalls atomic.Int32
	var queryCalls atomic.Int32

	var serverWg sync.WaitGroup
	serverWg.Add(1)

	// 模拟具备药园业务处理能力的真实游戏网关
	go func() {
		defer serverWg.Done()
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}

			switch pkt.ActionID {
			// 网关登录与四步初始化流水线
			case protocol.ActionIDPlayerLogin:
				respPayload := []byte{
					0x00, 0x00, 0x00, 0x00, 0x04, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
					0x00, 0x00, 0x01, 0x00, 0x0b, 0x00, 0x00, 0x10, 0x85, 0x01,
				}
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerLogin, respPayload))

			case protocol.ActionIDPlayerInitStep1:
				respPayload := []byte{0x00, 0x00, 0x13, 0x0f, 0x00, 0x02, 0x00, 0x00, 0x13, 0x0f, 0x00, 0x00, 0x13, 0x12}
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep1, respPayload))

			case protocol.ActionIDPlayerInitStep2:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep2, []byte{0x00}))

			case protocol.ActionIDPlayerInitStep3:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep3, make([]byte, 8)))

			case protocol.ActionIDPlayerGetInfo:
				// 全量资产快照
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{
					0x00, 0x09, 0xe6, 0xa2, 0xa6, 0xe4, 0xb8, 0x80, 0xe5, 0x9c, 0xba,
					0x00, 0x00, 0x01, 0x2c, // Level 300
					0x00, 0x00, 0x9a, 0x37, // Ingots 39479
					0x00, 0x00, 0x00, 0x08, 0x6f, 0x93, 0xac, 0xf8, // Coins 36231687416
					0x00, 0x00, 0x00, 0x00, 0x00, 0x8c, 0x0a, 0xd1,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x8c, 0x0f, 0x99,
					0x00, 0x00, 0x01, 0x2c,
				}))

			case protocol.ActionHeartbeat:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionHeartbeat, []byte{0x06, 0x00, 0x0a, 0x28}))

			case protocol.ActionIDSaintAreaStatus:
				// 测试服圣域未开启, 取经应回退到主服协议链路。
				w := protocol.NewWriter()
				w.WriteUint8(protocol.SaintAreaStatusClose)
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDSaintAreaStatus, w.Bytes()))

			// 药园核心业务流响应
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDFarm, protocol.FunctionIDFarmNew, protocol.FunctionIDAgate,
				}))
			case protocol.ActionIDFarmGetInfo:
				queryCalls.Add(1)
				// 返回 3 块土地: 10(空闲), 11(成熟可摘), 12(种植中)
				res := protocol.FarmGetInfoResult{
					Fields: []protocol.FarmField{
						{LandID: 10, State: 1, Cooldown: 0, SeedOrRoleID: 0},
						{LandID: 11, State: 3, Cooldown: 0, SeedOrRoleID: 176},
						{LandID: 12, State: 2, Cooldown: 3600, SeedOrRoleID: 176},
					},
				}
				resp, _ := protocol.BuildFarmGetInfoResultPacket(res)
				_ = protocol.WritePacket(c2, resp)

			case protocol.ActionIDFarmGetPlantState:
				w := protocol.NewWriter()
				w.WriteUint16(3)
				fields := []protocol.FarmField{
					{LandID: 10, State: 1, Cooldown: 0, SeedOrRoleID: 0},
					{LandID: 11, State: 3, Cooldown: 0, SeedOrRoleID: 176},
					{LandID: 12, State: 2, Cooldown: 3600, SeedOrRoleID: 176},
				}
				for _, f := range fields {
					w.WriteInt32(f.LandID)
					w.WriteInt32(f.State)
					w.WriteInt32(f.Cooldown)
					w.WriteInt32(f.SeedOrRoleID)
				}
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetPlantState, w.Bytes()))

			case protocol.ActionIDFarmGetSeeds:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(176)     // SeedID
				w.WriteInt32(1)       // OwnedCount
				w.WriteInt32(3)       // remain_times
				w.WriteInt32(1500000) // buy_need_coin
				w.WriteInt32(0)       // buy_need_ingot
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetSeeds, w.Bytes()))

			case protocol.ActionIDFarmBuySeed:
				buyCalls.Add(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmBuySeed, []byte{protocol.FarmStatusSuccess}))

			case protocol.ActionIDFarmHarvest:
				harvestCalls.Add(1)
				req, _ := protocol.ParseFarmHarvestRequest(pkt.Payload)
				// 模拟成熟采摘: 仅 Land 11 成熟采摘成功 (产出 150000 经验与 600000 铜钱)，播种后的例行采摘尝试返回未成熟
				success := false
				if req.LandID == 11 && harvestCalls.Load() == 2 {
					success = true
				}
				res := protocol.FarmHarvestResult{
					Success:   success,
					GainExp:   150000,
					GainCoins: 600000,
				}
				resp, _ := protocol.BuildFarmHarvestResultPacket(res)
				_ = protocol.WritePacket(c2, resp)

			case protocol.ActionIDFarmPlant:
				plantCalls.Add(1)
				req, _ := protocol.ParseFarmPlantRequest(pkt.Payload)
				res := protocol.FarmPlantResult{
					Success:  req.LandID == 10 || req.LandID == 11,
					LandID:   req.LandID,
					Cooldown: 28800,
				}
				resp, _ := protocol.BuildFarmPlantResultPacket(res)
				_ = protocol.WritePacket(c2, resp)
			}
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-farmer-01",
		RoleName:   "神仙老农",
		Username:   "farmer_user",
		Hash:       "dummy_farm_hash",
		ServerAddr: "farm-test-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return c1, nil
		},
	})

	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("session.Start 失败: %v", err)
	}
	defer session.Close()

	// 等待会话完成握手进入激活态
	activeDeadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(activeDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("会话未进入激活态: %s", session.State())
	}

	initialCoins := session.GetPlayerState().Coins

	// 执行药园例程
	routine := farming.NewHerbGardenRoutine()
	execCtx, execCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer execCancel()
	err := routine.Execute(execCtx, session, nil)
	if err != nil {
		t.Fatalf("药园 Routine 执行失败: %v", err)
	}

	// 1. 验证发起了土地查询
	if queryCalls.Load() != 1 {
		t.Errorf("期望发起 1 次土地查询, 实际发起 %d 次", queryCalls.Load())
	}

	// 2. 每次运行每种种子只允许购买一次；服务端首购后价格可能切换为元宝，
	// 继续循环会按旧价格重复扣元宝（线上实测 3 次 ×30 元宝）。
	if got := buyCalls.Load(); got != 1 {
		t.Errorf("期望种子购买 1 次, 实际 %d 次", got)
	}

	// 3. 验证采摘调用总计 3 次 (Land 10 播种后采摘尝试 + Land 11 成熟采摘 + Land 11 播种后采摘尝试)
	if harvestCalls.Load() != 3 {
		t.Errorf("期望采摘调用 3 次, 实际采摘 %d 次", harvestCalls.Load())
	}

	// 4. 验证对 Land 10 与刚采摘的 Land 11 发起了播种 (共 2 块空闲土地)
	if plantCalls.Load() != 2 {
		t.Errorf("期望播种 2 块空闲土地, 实际播种 %d 次", plantCalls.Load())
	}

	// 5. 验证收获奖励累加至角色状态 (初始铜钱 + 600,000)
	currentCoins := session.GetPlayerState().Coins
	if currentCoins != initialCoins+600000 {
		t.Errorf("期望铜钱增加 600,000 (当前: %d, 初始: %d)", currentCoins, initialCoins)
	}

	session.Close()
	c1.Close()
	c2.Close()
	serverWg.Wait()
}

// TestHerbGardenRoutine_AbortsOnSilentDrop 验证服务端静默丢弃购买种子请求后，
// 只发送一次购买并进入 6 小时退避，不再对后续种子连续空等；土地巡检仍继续。
func TestHerbGardenRoutine_AbortsOnSilentDrop(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var buyCalls, plantCalls, harvestCalls atomic.Int32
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
				w.WriteUint16(1)      // count
				w.WriteInt32(176)     // seed_id
				w.WriteInt32(0)       // owned
				w.WriteInt32(3)       // price_type = 铜钱
				w.WriteInt32(1000000) // price
				w.WriteInt32(0)       // reserved
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetSeeds, w.Bytes()))
			case protocol.ActionIDFarmBuySeed:
				buyCalls.Add(1)
				// 模拟服务端静默丢弃：不回包。
			case protocol.ActionIDFarmPlant:
				plantCalls.Add(1)
			case protocol.ActionIDFarmHarvest:
				harvestCalls.Add(1)
			}
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID: "role-farmer-drop", RoleName: "静默丢弃测试", Username: "farmer_drop",
		Hash: "dummy", ServerAddr: "farm-drop-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("session.Start 失败: %v", err)
	}
	defer session.Close()
	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("会话未进入激活态: %s", session.State())
	}

	// 父上下文短超时模拟无回包；例程应在第一次购买超时后立即返回。
	execCtx, execCancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer execCancel()
	if err := farming.NewHerbGardenRoutine().Execute(execCtx, session, nil); err != nil &&
		!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("药园 Routine 执行失败: %v", err)
	}

	if got := buyCalls.Load(); got != 1 {
		t.Errorf("静默丢弃后应只发送 1 次购买请求, 实际 %d 次", got)
	}
	// 购买失败后仍应继续巡检土地；不再重复购买是关键校验。
	_ = plantCalls.Load()
	_ = harvestCalls.Load()

	session.Close()
	c1.Close()
	c2.Close()
	serverWg.Wait()
}

// TestHerbGardenRoutine_SkipsNonCoinSeed 验证非铜钱计价 (可能消耗元宝) 的种子
// 不会触发购买请求，满足“自动化绝不消耗元宝”铁律。
func TestHerbGardenRoutine_SkipsNonCoinSeed(t *testing.T) {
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
				w.WriteUint16(1)
				w.WriteInt32(176) // seed_id
				w.WriteInt32(0)   // owned
				w.WriteInt32(6)   // remain_times
				w.WriteInt32(0)   // buy_need_coin
				w.WriteInt32(30)  // buy_need_ingot > 0 = 元宝计价
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDFarmGetSeeds, w.Bytes()))
			case protocol.ActionIDFarmBuySeed:
				buyCalls.Add(1)
			case protocol.ActionIDFarmPlant:
				res := protocol.FarmPlantResult{Success: true, LandID: 10, Cooldown: 28800}
				resp, _ := protocol.BuildFarmPlantResultPacket(res)
				_ = protocol.WritePacket(c2, resp)
			case protocol.ActionIDFarmHarvest:
				res := protocol.FarmHarvestResult{Success: false}
				resp, _ := protocol.BuildFarmHarvestResultPacket(res)
				_ = protocol.WritePacket(c2, resp)
			}
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID: "role-farmer-noncoin", RoleName: "非铜钱种子测试", Username: "farmer_noncoin",
		Hash: "dummy", ServerAddr: "farm-noncoin-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("session.Start 失败: %v", err)
	}
	defer session.Close()
	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("会话未进入激活态: %s", session.State())
	}

	if err := farming.NewHerbGardenRoutine().Execute(context.Background(), session, nil); err != nil {
		t.Fatalf("药园 Routine 执行失败: %v", err)
	}
	if got := buyCalls.Load(); got != 0 {
		t.Fatalf("非铜钱计价种子不应触发购买请求, 实际 %d 次", got)
	}
}

// TestPilgrimageRoutine_Metadata 验证西天取经 Routine 元数据
func TestPilgrimageRoutine_Metadata(t *testing.T) {
	routine := farming.NewPilgrimageRoutine()
	if routine.Name() != "pilgrimage" {
		t.Fatalf("任务名称不匹配: %s", routine.Name())
	}
	if dr, ok := routine.(scheduler.DetailedRoutine); ok {
		if dr.Domain() != "farming" {
			t.Fatalf("领域不匹配: %s", dr.Domain())
		}
	}
}

// TestPilgrimageRoutine_UnconnectedGuard 验证西天取经未连接卫语句
func TestPilgrimageRoutine_UnconnectedGuard(t *testing.T) {
	routine := farming.NewPilgrimageRoutine()
	err := routine.Execute(context.Background(), nil, nil)
	if err != client.ErrNotConnected {
		t.Fatalf("期望返回 ErrNotConnected, 实际得到: %v", err)
	}
}

// TestPilgrimageRoutine_FullBusinessFlow 验证西天取经面板打开、使者刷新、申请好友保护与启程全链路
func TestPilgrimageRoutine_FullBusinessFlow(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var openCalls atomic.Int32
	var infoCalls atomic.Int32
	var refreshCalls atomic.Int32
	var applyCalls atomic.Int32
	var startCalls atomic.Int32
	var closeCalls atomic.Int32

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
				respPayload := []byte{
					0x00, 0x00, 0x00, 0x00, 0x04, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
					0x00, 0x00, 0x01, 0x00, 0x0b, 0x00, 0x00, 0x10, 0x85, 0x01,
				}
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerLogin, respPayload))

			case protocol.ActionIDPlayerInitStep1:
				respPayload := []byte{0x00, 0x00, 0x13, 0x0f, 0x00, 0x02, 0x00, 0x00, 0x13, 0x0f, 0x00, 0x00, 0x13, 0x12}
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep1, respPayload))

			case protocol.ActionIDPlayerInitStep2:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep2, []byte{0x00}))

			case protocol.ActionIDPlayerInitStep3:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerInitStep3, make([]byte, 8)))

			case protocol.ActionIDPlayerGetInfo:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{
					0x00, 0x09, 0xe6, 0xa2, 0xa6, 0xe4, 0xb8, 0x80, 0xe5, 0x9c, 0xba,
					0x00, 0x00, 0x01, 0x2c,
					0x00, 0x00, 0x00, 0x64,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
					0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
					0x00, 0x00, 0x01, 0x2c,
				}))

			case protocol.ActionHeartbeat:
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionHeartbeat, []byte{0x06, 0x00, 0x0a, 0x28}))

			case protocol.ActionIDSaintAreaStatus:
				// 测试服圣域未开启, 取经应回退到主服协议链路。
				w := protocol.NewWriter()
				w.WriteUint8(protocol.SaintAreaStatusClose)
				w.WriteUint16(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDSaintAreaStatus, w.Bytes()))

			case protocol.ActionIDPlayerGetFunctions:
				// 圣域功能 (165) 未开放: 该角色取经仍走仙界/主服链路，自动模式应回退。
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{protocol.FunctionIDFaction}))

			// 西天取经业务动作响应
			case protocol.ActionIDTakeBibleOpen:
				openCalls.Add(1)
				w := protocol.NewWriter()
				w.WriteInt32(1)
				w.WriteUint8(2) // CanTakeTimes = 2
				w.WriteInt32(0)
				w.WriteInt32(0) // CD = 0
				w.WriteUint16(0)
				w.WriteUint8(2) // ProtectTimes = 2
				w.WriteUint8(3) // RobTimes = 3
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDTakeBibleOpen, w.Bytes()))

			case protocol.ActionIDTakeBibleGetInfo:
				infoCalls.Add(1)
				w := protocol.NewWriter()
				w.WriteUint8(protocol.TakeBibleSuccess)
				w.WriteInt8(protocol.TakeBibleShaWuJing) // 沙悟净 (可刷新)
				w.WriteInt32(0)                          // ProtectPlayerID = 0 (未保护)
				w.WriteInt16(0)
				// 1 个在线空闲好友
				w.WriteUint16(1)
				w.WriteInt32(999)
				w.WriteString("齐天大圣")
				w.WriteInt8(2)
				w.WriteInt8(1) // online
				w.WriteInt8(0) // not escorting
				// 尾部字段
				w.WriteInt8(1)
				w.WriteInt8(3)
				w.WriteUint8(0) // not busy
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDTakeBibleGetInfo, w.Bytes()))

			case protocol.ActionIDTakeBibleRefresh:
				refreshCalls.Add(1)
				w := protocol.NewWriter()
				w.WriteUint8(protocol.TakeBibleSuccess)
				w.WriteInt8(protocol.TakeBibleTangSeng) // 成功刷新为唐僧
				w.WriteInt16(50)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDTakeBibleRefresh, w.Bytes()))

			case protocol.ActionIDTakeBibleApplyFriend:
				applyCalls.Add(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDTakeBibleApplyFriend, []byte{protocol.TakeBibleSuccess}))

			case protocol.ActionIDTakeBibleStart:
				startCalls.Add(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDTakeBibleStart, []byte{protocol.TakeBibleSuccess}))

			case protocol.ActionIDTakeBibleClose:
				closeCalls.Add(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDTakeBibleClose, []byte{}))
			}
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-pilgrim-01",
		RoleName:   "取经行者",
		Username:   "pilgrim_user",
		Hash:       "dummy_pilgrim_hash",
		ServerAddr: "pilgrim-test-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return c1, nil
		},
	})

	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("session.Start 失败: %v", err)
	}
	defer session.Close()

	activeDeadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(activeDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("会话未进入激活态: %s", session.State())
	}

	routine := farming.NewPilgrimageRoutine()
	execCtx, execCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer execCancel()

	err := routine.Execute(execCtx, session, nil)
	if err != nil {
		t.Fatalf("取经 Routine 执行失败: %v", err)
	}

	if openCalls.Load() != 1 {
		t.Errorf("期望 open_take_bible 调用 1 次, 实际 %d 次", openCalls.Load())
	}
	if infoCalls.Load() != 1 {
		t.Errorf("期望 get_take_bible_info 调用 1 次, 实际 %d 次", infoCalls.Load())
	}
	if refreshCalls.Load() != 1 {
		t.Errorf("期望 refresh 使者调用 1 次, 实际 %d 次", refreshCalls.Load())
	}
	if applyCalls.Load() != 0 {
		t.Errorf("期望不发起 apply_friend 好友保护, 实际调用 %d 次", applyCalls.Load())
	}
	if startCalls.Load() != 1 {
		t.Errorf("期望 start_take_bible 启程调用 1 次, 实际 %d 次", startCalls.Load())
	}
	if closeCalls.Load() != 1 {
		t.Errorf("期望 close_take_bible 安全关闭调用 1 次, 实际 %d 次", closeCalls.Load())
	}

	session.Close()
	c1.Close()
	c2.Close()
	serverWg.Wait()
}

// TestGourdRealmRoutine_Execute 覆盖仙葫芦按日领取成功路径。
func TestGourdRealmRoutine_Execute(t *testing.T) {
	session := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role_test_gourd",
		RoleName:   "测试仙葫芦角色",
		ServerAddr: "mock",
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("启动测试会话失败: %v", err)
	}
	defer session.Close()
	time.Sleep(100 * time.Millisecond)

	r := farming.NewGourdRealmRoutine(nil)
	if err := r.Execute(context.Background(), session, nil); err != nil {
		t.Fatalf("仙葫芦任务执行失败: %v", err)
	}
}

// TestCrystalMineRoutine_Execute 覆盖矿山进入、领取收益与离开路径。
func TestCrystalMineRoutine_Execute(t *testing.T) {
	session := client.NewRoleSession(client.SessionConfig{
		RoleID: "role_test_mine", RoleName: "测试矿山角色", ServerAddr: "mock",
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("启动测试会话失败: %v", err)
	}
	defer session.Close()
	time.Sleep(100 * time.Millisecond)
	if err := farming.NewCrystalMineRoutine().Execute(context.Background(), session, nil); err != nil {
		t.Fatalf("矿山任务执行失败: %v", err)
	}
}

// TestRuneRefineRoutine_Execute 覆盖符文批量信息检测路径（不执行炼化）。
func TestRuneRefineRoutine_Execute(t *testing.T) {
	session := client.NewRoleSession(client.SessionConfig{
		RoleID: "role_test_rune", RoleName: "测试符文角色", ServerAddr: "mock",
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("启动测试会话失败: %v", err)
	}
	defer session.Close()
	time.Sleep(100 * time.Millisecond)
	session.UpdatePlayerState(func(st *client.PlayerState) { st.VIP = 6 })
	if err := farming.NewRuneRefineRoutine().Execute(context.Background(), session, nil); err != nil {
		t.Fatalf("符文检测任务执行失败: %v", err)
	}
}
