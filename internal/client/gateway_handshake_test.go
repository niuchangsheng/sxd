// Package client_test 验证角色客户端长连接真实登录握手、场景同步与心跳保活状态机。
//
// @author Ateng
// @since 2026-10-10
package client_test

import (
	"context"
	"encoding/hex"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

// TestRoleSession_DefaultGatewayHandshake_FullFlow 验证通过 net.Pipe 模拟真实网关：
// 1. 发送 Module 0, Action 0 登录请求
// 2. 接收并校验 ResultCode=4 认证成功回包
// 3. 自动触发 Action 72 (TownID=4879) 城镇场景初始化步 1
// 4. 自动触发 Action 99 场景进阶同步步 2
// 5. 自动触发 ActionIDPlayerInitStep3 (0x00A50000) 扩展模块初始化步 3
// 6. 自动触发 ActionIDPlayerGetInfo (0x00000002) 全量资产拉取步 4 (Golden Case 4 147B zlib 压缩包)
// 7. 成功流转至 StateActive、资产更新至真实快照并在激活态维持心跳保活
func TestRoleSession_DefaultGatewayHandshake_FullFlow(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	const goldenRespCase2Hex = "00000000040a000000000000000001000b0000108501"
	resp2Payload, _ := hex.DecodeString(goldenRespCase2Hex)
	const goldenRespCase3Hex = "0000130f00020000130f00001312"
	resp3Payload, _ := hex.DecodeString(goldenRespCase3Hex)
	const goldenCase4Hex = "0000008f789c6360606062e07cb668d9931d0d4fe7ec626060d461609865cec0c0c0913f79cd0f0610e8e1ba08a1f96742e421e03f140099331930012b946604620520f58719c8d067787ce00190d60262392036822a3262a838bcbd908149eb1b88c7c5a010fa99417085150303675a6a5e7a79625e6505031f9c195f6c61680cd5a9cf00f20183f43ba855600000c4182a72"
	case4Bytes, _ := hex.DecodeString(goldenCase4Hex)

	var serverWg sync.WaitGroup
	serverWg.Add(1)

	receivedLogin := make(chan bool, 1)
	receivedStep1 := make(chan bool, 1)
	receivedStep2 := make(chan bool, 1)
	receivedStep3 := make(chan bool, 1)
	receivedStep4 := make(chan bool, 1)
	receivedHeartbeat := make(chan bool, 2)

	// 模拟远程游戏网关
	go func() {
		defer serverWg.Done()
		defer serverConn.Close()

		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}

			switch pkt.ActionID {
			case protocol.ActionIDPlayerLogin:
				receivedLogin <- true
				// 回复 Golden Case 2 (ResultCode=4 认证成功)
				resp := protocol.NewPacket(protocol.ActionIDPlayerLogin, resp2Payload)
				_ = protocol.WritePacket(serverConn, resp)

			case protocol.ActionIDPlayerInitStep1:
				receivedStep1 <- true
				// 回复 Golden Case 3 (TownID=4879, TownLine=2)
				resp := protocol.NewPacket(protocol.ActionIDPlayerInitStep1, resp3Payload)
				_ = protocol.WritePacket(serverConn, resp)

			case protocol.ActionIDPlayerInitStep2:
				receivedStep2 <- true
				// 回复 Step2 确认
				resp := protocol.NewPacket(protocol.ActionIDPlayerInitStep2, []byte{0x00})
				_ = protocol.WritePacket(serverConn, resp)

			case protocol.ActionIDPlayerInitStep3:
				receivedStep3 <- true
				// 回复 Step3 确认
				resp := protocol.NewPacket(protocol.ActionIDPlayerInitStep3, make([]byte, 8))
				_ = protocol.WritePacket(serverConn, resp)

			case protocol.ActionIDPlayerGetInfo:
				receivedStep4 <- true
				// 回复 Golden Case 4 (整包 147 字节 zlib 压缩资产包)
				_, _ = serverConn.Write(case4Bytes)

			case protocol.ActionIDPlayerServerTime, protocol.ActionHeartbeat:
				select {
				case receivedHeartbeat <- true:
				default:
				}
				// 回复保活/时间同步包
				if pkt.ActionID == protocol.ActionIDPlayerServerTime {
					_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerServerTime, []byte{0, 0, 0, 1}))
				} else {
					_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionHeartbeat, []byte{0x01}))
				}
			}
		}
	}()

	cfg := client.SessionConfig{
		RoleID:            "role-gateway-01",
		RoleName:          "神仙测试玩家",
		Username:          "kongyu",
		Token:             "8b3a94ab933b3657ca188f05f8405db6",
		ServerAddr:        "gateway-test-pipe",
		HeartbeatInterval: 100 * time.Millisecond,
		HeartbeatTimeout:  500 * time.Millisecond,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		// 注意: 不配置 Authenticator，以此验证客户端默认自动触发网关握手与场景同步
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}

	// 1. 验证接收到登录请求
	select {
	case <-receivedLogin:
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到客户端登录握手包 (ActionIDPlayerLogin)")
	}

	// 2. 验证接收到 Action 72 场景初始化步 1
	select {
	case <-receivedStep1:
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到客户端场景同步包 (ActionIDPlayerInitStep1)")
	}

	// 3. 验证接收到 Action 99 场景初始化步 2
	select {
	case <-receivedStep2:
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到客户端场景同步包 (ActionIDPlayerInitStep2)")
	}

	// 4. 验证接收到 ActionIDPlayerInitStep3 扩展模块初始化步 3
	select {
	case <-receivedStep3:
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到客户端扩展模块同步包 (ActionIDPlayerInitStep3)")
	}

	// 5. 验证接收到 ActionIDPlayerGetInfo 全量资产获取步 4
	select {
	case <-receivedStep4:
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到客户端资产拉取包 (ActionIDPlayerGetInfo)")
	}

	// 6. 等待会话成功激活
	activeTimeout := time.After(2 * time.Second)
	for session.State() != client.StateActive {
		select {
		case <-activeTimeout:
			t.Fatalf("超时未能激活会话，当前状态: %s", session.State())
		case <-time.After(10 * time.Millisecond):
		}
	}

	// 7. 校验 TownID 与真实全量资产快照已更新
	state := session.GetPlayerState()
	if state.TownID != 4879 {
		t.Errorf("期望角色当前 TownID 为 4879, 实际为 %d", state.TownID)
	}
	if state.Level != 300 {
		t.Errorf("期望角色等级同步为 300, 实际为 %d", state.Level)
	}
	if state.Coins != 36231687416 {
		t.Errorf("期望角色铜钱同步为 36231687416, 实际为 %d", state.Coins)
	}
	if state.Ingots != 39479 {
		t.Errorf("期望角色元宝同步为 39479, 实际为 %d", state.Ingots)
	}
	if !session.PlayerStateSynced() {
		t.Error("握手步 4 成功后 PlayerStateSynced 应为 true")
	}

	// 8. 验证激活态心跳已定时发送
	select {
	case <-receivedHeartbeat:
	case <-time.After(2 * time.Second):
		t.Fatal("超时未收到激活态心跳包 (ActionHeartbeat)")
	}

	session.Close()
	serverWg.Wait()
}

// TestRoleSession_DefaultGatewayHandshake_Rejected 验证当服务端返回非法凭据 (ResultCode!=4) 时抛出明确异常并拒绝激活
func TestRoleSession_DefaultGatewayHandshake_Rejected(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	var serverWg sync.WaitGroup
	serverWg.Add(1)

	go func() {
		defer serverWg.Done()
		defer serverConn.Close()

		pkt, err := protocol.ReadPacket(serverConn)
		if err != nil {
			return
		}
		if pkt.ActionID == protocol.ActionIDPlayerLogin {
			// 回复 ResultCode = 1 (凭证认证失败)
			failPayload := []byte{0x00, 0x00, 0x00, 0x00, 0x01}
			_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerLogin, failPayload))
		}
	}()

	cfg := client.SessionConfig{
		RoleID:               "role-rejected-01",
		RoleName:             "非法凭证角色",
		Username:             "bad_user",
		Token:                "invalid_token",
		ServerAddr:           "gateway-reject-pipe",
		MaxReconnectAttempts: 1, // 失败后不重试直接退出
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_ = session.Start(ctx)

	// 等待会话关闭或状态判定
	time.Sleep(300 * time.Millisecond)

	if session.State() == client.StateActive {
		t.Fatal("凭据认证失败时不应进入 StateActive")
	}

	session.Close()
	serverWg.Wait()
}

// TestGatewayHandshake_NoPrematureStep1BeforeLoginAck 验证 DefaultGatewayAuthenticator
// 严格对齐官方 Main.swf (LoginView.show -> loginCallback -> InitLoadingView.show)：
// 在服务端尚未回复 0/0 登录响应前，绝不提前流水线发送 0/72 (ActionIDPlayerInitStep1)。
func TestGatewayHandshake_NoPrematureStep1BeforeLoginAck(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	premature := make(chan uint32, 4)
	step1Tail := make(chan uint32, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		// 1. 读取首包 0/0 登录请求
		pkt, err := protocol.ReadPacket(serverConn)
		if err != nil {
			return
		}
		if pkt.ActionID != protocol.ActionIDPlayerLogin {
			premature <- pkt.ActionID
			return
		}
		// 2. 模拟慢网关认证耗时 (150ms)，期间不应收到任何未鉴权请求（例如提前流水线的 0/72）
		_ = serverConn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
		if extra, rErr := protocol.ReadPacket(serverConn); rErr == nil {
			premature <- extra.ActionID
			return
		}
		_ = serverConn.SetReadDeadline(time.Time{})

		// 3. 回复 0/0 登录成功 (ResultCode=4 GoldenLayout)
		_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{0, 0, 0, 0, 4}))

		// 4. 随后必须收到 0/72，且 4 字节 tmpBuff 尾链严格为 0x00000000 (0/0)
		p2, err := protocol.ReadPacket(serverConn)
		if err != nil {
			return
		}
		if p2.ActionID == protocol.ActionIDPlayerInitStep1 && len(p2.Payload) == 4 {
			tail := uint32(p2.Payload[0])<<24 | uint32(p2.Payload[1])<<16 | uint32(p2.Payload[2])<<8 | uint32(p2.Payload[3])
			step1Tail <- tail
			_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerInitStep1, []byte{0x00, 0x00, 0x13, 0x0F, 0x02}))
		}
		// 消费剩余握手包直到关闭
		for {
			p, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if p.ActionID == protocol.ActionIDPlayerGetInfo {
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{0}))
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:               "role-no-premature-step1",
		RoleName:             "慢登录测试",
		Username:             "slow_user",
		Token:                "tok",
		ServerAddr:           "mock-slow-login",
		HeartbeatInterval:    -1,
		StaleProbeInterval:   -1,
		MaxReconnectAttempts: 1,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sess.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sess.Close()

	select {
	case act := <-premature:
		t.Fatalf("在 0/0 登录回包到达前收到了未鉴权请求 0x%08x（禁止提前流水线发 0/72）", act)
	case tail := <-step1Tail:
		if tail != protocol.ActionIDPlayerLogin {
			t.Fatalf("0/72 尾链 = 0x%08x, 期望 0x%08x (0/0)", tail, protocol.ActionIDPlayerLogin)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("等待 0/72 握手步 1 超时")
	}

	sess.Close()
	<-done
}
