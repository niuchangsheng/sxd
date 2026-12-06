// Package client_test 验证角色会话长连接客户端生命周期、握手与状态机。
//
// @author Ateng
// @since 2026-10-08
package client_test

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestSessionState_String(t *testing.T) {
	tests := []struct {
		state    client.SessionState
		expected string
	}{
		{client.StateDisconnected, "Disconnected"},
		{client.StateConnecting, "Connecting"},
		{client.StateAuthenticating, "Authenticating"},
		{client.StateActive, "Active"},
		{client.StateReconnecting, "Reconnecting"},
		{client.StateClosed, "Closed"},
	}

	for _, tt := range tests {
		if tt.state.String() != tt.expected {
			t.Errorf("expected state %s, got %s", tt.expected, tt.state.String())
		}
	}
}

func TestRoleSession_ConnectAndAuthenticate(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	const actionLogin uint32 = 100
	const actionChat uint32 = 200

	var serverWg sync.WaitGroup
	serverWg.Add(1)

	// 模拟游戏服务端 Goroutine
	go func() {
		defer serverWg.Done()
		defer serverConn.Close()

		// 1. 读取客户端登录握手包
		loginPkt, err := protocol.ReadPacket(serverConn)
		if err != nil {
			t.Errorf("server read login packet failed: %v", err)
			return
		}
		if loginPkt.ActionID != actionLogin {
			t.Errorf("expected login action %d, got %d", actionLogin, loginPkt.ActionID)
			return
		}

		// 2. 回复登录成功响应 (Payload: status=0)
		resp := protocol.NewPacket(actionLogin, []byte{0x00})
		if err := protocol.WritePacket(serverConn, resp); err != nil {
			t.Errorf("server send login response failed: %v", err)
			return
		}

		// 3. 读取后续业务聊天包
		chatPkt, err := protocol.ReadPacket(serverConn)
		if err != nil {
			t.Errorf("server read chat packet failed: %v", err)
			return
		}
		if chatPkt.ActionID != actionChat {
			t.Errorf("expected chat action %d, got %d", actionChat, chatPkt.ActionID)
			return
		}

		// 4. 回复聊天确认包
		chatResp := protocol.NewPacket(actionChat, []byte("ok"))
		_ = protocol.WritePacket(serverConn, chatResp)
	}()

	receivedChatResp := make(chan *protocol.Packet, 1)

	cfg := client.SessionConfig{
		RoleID:            "role-1001",
		RoleName:          "剑灵测试角色",
		ServerAddr:        "mock-pipe",
		Token:             "mock-token-xyz",
		HeartbeatInterval: 1 * time.Second,
		HeartbeatTimeout:  500 * time.Millisecond,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error {
			// 发送登录包并等待回包
			loginPkt := protocol.NewPacket(actionLogin, []byte("mock-token-xyz"))
			return s.Send(loginPkt)
		},
	}

	session := client.NewRoleSession(cfg)
	session.RegisterHandler(actionChat, func(p *protocol.Packet) {
		receivedChatResp <- p
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}

	// 等待会话进入 Active 状态 (或超时)
	timeout := time.After(2 * time.Second)
	for session.State() != client.StateActive {
		select {
		case <-timeout:
			t.Fatalf("timed out waiting for session to become Active, current: %s", session.State())
		case <-time.After(10 * time.Millisecond):
		}
	}

	// 发送业务聊天包
	chatPkt := protocol.NewPacket(actionChat, []byte("hello-server"))
	if err := session.Send(chatPkt); err != nil {
		t.Fatalf("session.Send failed: %v", err)
	}

	select {
	case p := <-receivedChatResp:
		if string(p.Payload) != "ok" {
			t.Errorf("expected chat response 'ok', got '%s'", string(p.Payload))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for chat response")
	}

	// 关闭会话
	session.Close()
	serverWg.Wait()

	if session.State() != client.StateClosed {
		t.Errorf("expected state Closed, got %s", session.State())
	}
}

func TestRoleSession_Heartbeat(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	const actionHeartbeat uint32 = 0x0000004B
	heartbeatCount := 0
	var countMu sync.Mutex

	done := make(chan struct{})

	go func() {
		defer serverConn.Close()
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if pkt.ActionID == actionHeartbeat {
				countMu.Lock()
				heartbeatCount++
				// 首包前无 tmpBuff (0B)，第 2 包起自动携带 4B tmpBuff (=lastSent)。
				wantLen := 4
				if heartbeatCount == 1 {
					wantLen = 0
				}
				if len(pkt.Payload) != wantLen {
					t.Errorf("heartbeat #%d payload len = %d, want %d", heartbeatCount, len(pkt.Payload), wantLen)
				}
				if heartbeatCount >= 3 {
					select {
					case <-done:
					default:
						close(done)
					}
				}
				countMu.Unlock()
			}
		}
	}()

	cfg := client.SessionConfig{
		RoleID:            "role-heartbeat",
		RoleName:          "心跳测试角色",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: 40 * time.Millisecond,
		HeartbeatTimeout:  200 * time.Millisecond,
		HeartbeatActionID: actionHeartbeat,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error { return nil },
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}

	select {
	case <-done:
		// 成功收到至少 3 次心跳
	case <-time.After(2 * time.Second):
		countMu.Lock()
		c := heartbeatCount
		countMu.Unlock()
		t.Fatalf("timed out waiting for 3 heartbeats, received: %d", c)
	}

	session.Close()
}

func TestRoleSession_HeartbeatExcludedFromBusinessPrevAct(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	type capturedPacket struct {
		actionID uint32
		payload  []byte
	}
	capturedCh := make(chan capturedPacket, 8)
	go func() {
		defer serverConn.Close()
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			capturedCh <- capturedPacket{actionID: pkt.ActionID, payload: append([]byte(nil), pkt.Payload...)}
			if pkt.ActionID == protocol.ActionHeartbeat {
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionHeartbeat, []byte{0x01}))
			}
		}
	}()

	cfg := client.SessionConfig{
		RoleID:            "role-prevact-chain",
		RoleName:          "PrevAct链测试角色",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour, // 关闭自动心跳，避免干扰时序断言
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error { return nil },
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}
	defer session.Close()

	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("session did not become active, state=%s", session.State())
	}

	next := func(t *testing.T) capturedPacket {
		t.Helper()
		select {
		case p := <-capturedCh:
			return p
		case <-time.After(2 * time.Second):
			t.Fatal("未捕获到客户端发包")
			return capturedPacket{}
		}
	}

	// 1. 先发一个 Mod 0 业务包，建立 lastActionID。
	if err := session.Send(protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{0, 0, 0, 0})); err != nil {
		t.Fatalf("send player get info failed: %v", err)
	}
	if got := next(t); got.actionID != protocol.ActionIDPlayerGetInfo {
		t.Fatalf("expected get_info packet, got 0x%08X", got.actionID)
	}
	if got := session.LastActionID(); got != protocol.ActionIDPlayerGetInfo {
		t.Fatalf("expected lastActionID 0x%08X after get_info, got 0x%08X", protocol.ActionIDPlayerGetInfo, got)
	}

	// 2. 发送保活包 (0/22 server_time)：严格按 Main.swf 规则携带 4B tmpBuff (=0/2) 并推进 lastSent。
	hbPkt := protocol.NewPacket(protocol.ActionIDPlayerServerTime, nil)
	if err := session.Send(hbPkt); err != nil {
		t.Fatalf("send heartbeat failed: %v", err)
	}
	hb := next(t)
	if hb.actionID != protocol.ActionIDPlayerServerTime {
		t.Fatalf("expected server_time packet, got 0x%08X", hb.actionID)
	}
	if len(hb.payload) != 4 || binary.BigEndian.Uint32(hb.payload) != protocol.ActionIDPlayerGetInfo {
		t.Fatalf("保活包应携带前一条动作 0x%08X 作为 4B tmpBuff, got %x", protocol.ActionIDPlayerGetInfo, hb.payload)
	}

	// 3. lastActionID 与 lastBusiness 同步推进为 0/22。
	if got := session.LastActionID(); got != protocol.ActionIDPlayerServerTime {
		t.Fatalf("保活后 lastActionID 应为 0x%08X, got 0x%08X", protocol.ActionIDPlayerServerTime, got)
	}

	// 4. 紧随其后的 Mod 4 get_sections 必须携带 0/22 (严格 tmpBuff=lastSent)。
	secPkt := protocol.BuildMissionGetSectionsPacket(13, session.LastActionID())
	if err := session.Send(secPkt); err != nil {
		t.Fatalf("send get_sections failed: %v", err)
	}
	sec := next(t)
	if sec.actionID != protocol.ActionIDMissionGetSections {
		t.Fatalf("expected get_sections packet, got 0x%08X", sec.actionID)
	}
	if len(sec.payload) < 8 {
		t.Fatalf("get_sections payload too short: %x", sec.payload)
	}
	if got := binary.BigEndian.Uint32(sec.payload[len(sec.payload)-4:]); got != protocol.ActionIDPlayerServerTime {
		t.Fatalf("get_sections PrevAct 应严格为前序发送动作 0x%08X, got 0x%08X",
			protocol.ActionIDPlayerServerTime, got)
	}
}

func TestRoleSession_AutomaticReconnect(t *testing.T) {
	pipe1Client, pipe1Server := net.Pipe()
	pipe2Client, pipe2Server := net.Pipe()

	const actionLogin uint32 = 100
	dialCount := 0
	var dialMu sync.Mutex

	dialer := func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialMu.Lock()
		defer dialMu.Unlock()
		dialCount++
		if dialCount == 1 {
			return pipe1Client, nil
		}
		return pipe2Client, nil
	}

	// Server 1 处理首次连接，然后主动断开
	go func() {
		defer pipe1Server.Close()
		// 读取登录包
		_, _ = protocol.ReadPacket(pipe1Server)
		// 回复登录响应
		_ = protocol.WritePacket(pipe1Server, protocol.NewPacket(actionLogin, []byte{0x00}))
		// 稍微等待一下后主动掐断连接
		time.Sleep(30 * time.Millisecond)
	}()

	reconnected := make(chan struct{})

	// Server 2 处理重连后的第二次握手
	go func() {
		defer pipe2Server.Close()
		pkt, err := protocol.ReadPacket(pipe2Server)
		if err == nil && pkt.ActionID == actionLogin {
			_ = protocol.WritePacket(pipe2Server, protocol.NewPacket(actionLogin, []byte{0x00}))
			close(reconnected)
		}
	}()

	cfg := client.SessionConfig{
		RoleID:            "role-reconnect",
		RoleName:          "重连测试角色",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: 1 * time.Second,
		ReconnectInterval: 20 * time.Millisecond,
		Dialer:            dialer,
		Authenticator: func(s *client.RoleSession) error {
			return s.Send(protocol.NewPacket(actionLogin, []byte{0x01}))
		},
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	select {
	case <-reconnected:
		// 重连成功！
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for automatic reconnection")
	}

	session.Close()
}

func TestRoleSession_MaxReconnectLimit(t *testing.T) {
	cfg := client.SessionConfig{
		RoleID:               "role-max-retry",
		RoleName:             "重试超限测试",
		ServerAddr:           "mock-pipe",
		ReconnectInterval:    10 * time.Millisecond,
		MaxReconnectAttempts: 2,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return nil, errors.New("connection refused")
		},
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	timeout := time.After(2 * time.Second)
	for session.State() != client.StateClosed {
		select {
		case <-timeout:
			t.Fatalf("expected session to reach StateClosed after max retries, got %s", session.State())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestRoleSession_SendErrors(t *testing.T) {
	cfg := client.SessionConfig{
		RoleID:     "role-err",
		RoleName:   "发送错误测试",
		ServerAddr: "mock-pipe",
	}

	session := client.NewRoleSession(cfg)
	pkt := protocol.NewPacket(1, nil)

	// 1. 未连接时发送
	err := session.Send(pkt)
	if !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("expected ErrNotConnected, got %v", err)
	}
	err = session.SendCompressed(pkt)
	if !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("expected ErrNotConnected for SendCompressed, got %v", err)
	}

	// 2. 关闭后发送
	session.Close()
	err = session.Send(pkt)
	if !errors.Is(err, client.ErrSessionClosed) {
		t.Errorf("expected ErrSessionClosed, got %v", err)
	}
	err = session.SendCompressed(pkt)
	if !errors.Is(err, client.ErrSessionClosed) {
		t.Errorf("expected ErrSessionClosed for SendCompressed, got %v", err)
	}
}

func TestRoleSession_SendCompressed_Active(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	const actionCompressed uint32 = 888

	received := make(chan *protocol.Packet, 1)
	go func() {
		defer serverConn.Close()
		pkt, err := protocol.ReadPacket(serverConn)
		if err == nil {
			received <- pkt
		}
	}()

	cfg := client.SessionConfig{
		RoleID:     "role-comp",
		RoleName:   "压缩测试角色",
		ServerAddr: "mock-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error { return nil },
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	for session.State() != client.StateActive {
		time.Sleep(10 * time.Millisecond)
	}

	rawText := "compressed-payload-content"
	if err := session.SendCompressed(protocol.NewPacket(actionCompressed, []byte(rawText))); err != nil {
		t.Fatalf("SendCompressed failed: %v", err)
	}

	select {
	case pkt := <-received:
		if pkt.ActionID != actionCompressed || string(pkt.Payload) != rawText {
			t.Errorf("received packet mismatch: %+v", pkt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for compressed packet")
	}

	session.Close()
}

func TestRoleSession_StLoginWithCredentials(t *testing.T) {
	cfg := client.SessionConfig{
		RoleID:        "role-stlogin",
		RoleName:      "梦一场",
		ServerAddr:    "mock",
		ServerID:      "fengwanyx_s813",
		Time1:         1791469000,
		Hash1:         "5f4dcc3b5aa765d61d8327deb882cf99",
		Authenticator: client.DefaultAuthenticator,
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if session.State() != client.StateActive {
		t.Fatalf("expected StateActive, got %s", session.State())
	}

	// 验证体力同步到了 200 或 201 点 (主服真实全量资产快照)
	stamina := session.GetStamina()
	if stamina != 200 && stamina != 201 {
		t.Errorf("expected stamina 200 or 201, got %d", stamina)
	}

	session.Close()
}

func TestRoleSession_SyncQuests(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDQuestList {
				// 模拟下发 1 个已接任务 (Quest 157, State 0)
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(157)
				w.WriteInt32(0)
				w.WriteBytes(make([]byte, 15)) // 15B 扩展元数据
				_ = protocol.WritePacket(c2, protocol.NewPacket(protocol.ActionIDQuestList, w.Bytes()))
			}
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-sync-quests",
		RoleName:   "任务同步角色",
		ServerAddr: "mock",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return c1, nil
		},
		Authenticator: func(s *client.RoleSession) error {
			return nil
		},
	})
	_ = session.Start(context.Background())
	defer session.Close()

	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	items, err := session.SyncQuests(context.Background())
	if err != nil {
		t.Fatalf("SyncQuests 失败: %v", err)
	}
	if len(items) != 1 || items[0].QuestID != 157 {
		t.Fatalf("SyncQuests 任务数据不匹配: %+v", items)
	}

	quests := session.GetQuests()
	if st, ok := quests[157]; !ok || st != 0 {
		t.Fatalf("会话快照中任务状态未正确更新: %+v", quests)
	}
}

// TestRoleSession_Module25BareStatusNotRewritten 验证裸 [Int32 mission] 状态查询
// 不会被会话层的 PrevAct 改写覆盖成前序动作号。
//
// 2026-11-14 实机: 25/0 只接受 4 字节裸载荷；旧实现因 mod==25 自动覆盖末尾
// 4 字节，把 mission_id 改成了 lastActionID，导致全局精英扫荡全部超时。
func TestRoleSession_Module25BareStatusNotRewritten(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	captured := make(chan protocol.Packet, 4)
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			captured <- *pkt
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:            "role-mod25-bare",
		RoleName:          "裸状态查询测试",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}
	defer session.Close()
	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	next := func() protocol.Packet {
		t.Helper()
		select {
		case p := <-captured:
			return p
		case <-time.After(2 * time.Second):
			t.Fatal("未捕获到客户端发包")
			return protocol.Packet{}
		}
	}

	// 建立非零 lastActionID。
	if err := session.Send(protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{0, 0, 0, 0})); err != nil {
		t.Fatalf("send get info: %v", err)
	}
	next()

	if err := session.Send(protocol.BuildPracticeGetStatusBarePacket(854)); err != nil {
		t.Fatalf("send bare status: %v", err)
	}
	pkt := next()
	if pkt.ActionID != protocol.ActionIDPracticeGetStatus {
		t.Fatalf("ActionID = 0x%08X", pkt.ActionID)
	}
	// 严格 Main.swf tmpBuff 规则：4B 业务参数 [missionID=854] 不被覆写，并在末尾追加 4B lastSent (0/2)。
	want := []byte{0x00, 0x00, 0x03, 0x56, 0x00, 0x00, 0x00, 0x02}
	if len(pkt.Payload) != len(want) {
		t.Fatalf("payload len = %d, want %d (payload=%x)", len(pkt.Payload), len(want), pkt.Payload)
	}
	for i := range want {
		if pkt.Payload[i] != want[i] {
			t.Fatalf("payload = %x, want %x", pkt.Payload, want)
		}
	}
}

// TestRoleSession_ItemUseGridKeepsBarePayload 验证 2 字节 use_grid/sell 不被追加 PrevAct。
//
// 2026-11-14 实机: s0 体力道具 2/53 带 PrevAct 时全部超时；
// 裸 [Int16 grid_id] 正常回包（58 字节）。
func TestRoleSession_ItemUseGridKeepsBarePayload(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	captured := make(chan protocol.Packet, 4)
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			captured <- *pkt
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:            "role-item-use-bare",
		RoleName:          "裸使用物品测试",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}
	defer session.Close()
	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	next := func() protocol.Packet {
		t.Helper()
		select {
		case p := <-captured:
			return p
		case <-time.After(2 * time.Second):
			t.Fatal("未捕获到客户端发包")
			return protocol.Packet{}
		}
	}

	// 建立非零 lastActionID，确保旧逻辑会触发自动追加。
	if err := session.Send(protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{0, 0, 0, 0})); err != nil {
		t.Fatalf("send get info: %v", err)
	}
	next()

	pkt, err := protocol.BuildUseGridItemPacket(8)
	if err != nil {
		t.Fatalf("BuildUseGridItemPacket: %v", err)
	}
	if err := session.Send(pkt); err != nil {
		t.Fatalf("send use grid: %v", err)
	}
	got := next()
	if got.ActionID != protocol.ActionIDItemUseGrid {
		t.Fatalf("ActionID = 0x%08X", got.ActionID)
	}
	// 严格 Main.swf tmpBuff 规则：2B 业务参数 [grid_id=8] 不被覆写，并在末尾追加 4B lastSent (0/2)。
	wantUse := []byte{0x00, 0x08, 0x00, 0x00, 0x00, 0x02}
	if len(got.Payload) != len(wantUse) {
		t.Fatalf("payload = %x, want %x", got.Payload, wantUse)
	}
	for i := range wantUse {
		if got.Payload[i] != wantUse[i] {
			t.Fatalf("payload = %x, want %x", got.Payload, wantUse)
		}
	}
}

// TestRoleSession_PrevActSkipsHeartbeat 验证心跳不参与业务 PrevAct 尾链：
// 心跳之后发送的业务请求应携带最后一条业务动作，而不是 0x4B。
// 2026-11-22 实测：357/0 携带 0x4B 尾链会被服务端静默丢弃，携带业务动作正常。
func TestRoleSession_PrevActSkipsHeartbeat(t *testing.T) {
	clientConn, serverConn := net.Pipe()

	type capturedPacket struct {
		actionID uint32
		payload  []byte
	}
	capturedCh := make(chan capturedPacket, 8)
	go func() {
		defer serverConn.Close()
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			capturedCh <- capturedPacket{actionID: pkt.ActionID, payload: append([]byte(nil), pkt.Payload...)}
		}
	}()

	cfg := client.SessionConfig{
		RoleID:            "role-business-prevact",
		RoleName:          "业务尾链测试角色",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error { return nil },
	}

	session := client.NewRoleSession(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := session.Start(ctx); err != nil {
		t.Fatalf("session.Start failed: %v", err)
	}
	defer session.Close()

	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("session did not become active, state=%s", session.State())
	}

	next := func(t *testing.T) capturedPacket {
		t.Helper()
		select {
		case p := <-capturedCh:
			return p
		case <-time.After(2 * time.Second):
			t.Fatal("未捕获到客户端发包")
			return capturedPacket{}
		}
	}

	if err := session.Send(protocol.BuildLevitateInfoPacket(protocol.LevitateTypeMainRole)); err != nil {
		t.Fatalf("send business A: %v", err)
	}
	_ = next(t)

	if err := session.Send(protocol.NewPacket(protocol.ActionIDPlayerServerTime, nil)); err != nil {
		t.Fatalf("send server_time: %v", err)
	}
	hb := next(t)
	if hb.actionID != protocol.ActionIDPlayerServerTime {
		t.Fatalf("expected server_time, got 0x%08X", hb.actionID)
	}
	if got := session.LastActionID(); got != protocol.ActionIDPlayerServerTime {
		t.Fatalf("LastActionID 应为 0/22, got 0x%08X", got)
	}
	if got := session.LastBusinessActionID(); got != protocol.ActionIDPlayerServerTime {
		t.Fatalf("LastBusinessActionID 应单调推进为 0x%08X, got 0x%08X",
			protocol.ActionIDPlayerServerTime, got)
	}

	if err := session.Send(protocol.BuildLevitatePerfusionPacket(protocol.LevitateTypeRole)); err != nil {
		t.Fatalf("send business B: %v", err)
	}
	b := next(t)
	if b.actionID != protocol.ActionIDLevitatePerfusion {
		t.Fatalf("expected perfusion, got 0x%08X", b.actionID)
	}
	if len(b.payload) < 4 {
		t.Fatalf("payload too short: %x", b.payload)
	}
	if got := binary.BigEndian.Uint32(b.payload[len(b.payload)-4:]); got != protocol.ActionIDPlayerServerTime {
		t.Fatalf("业务 PrevAct 应严格为前序发送动作 0x%08X, got 0x%08X",
			protocol.ActionIDPlayerServerTime, got)
	}
}

// TestRoleSession_HeartbeatFiresDuringStalledPendingCall 验证业务请求长超时被服务端
// 静默丢弃时，超过 HeartbeatInterval 后仍能正常发送默认 0/22 保活包，不再被 pendingCalls 饿死。
func TestRoleSession_HeartbeatFiresDuringStalledPendingCall(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	hbSeen := make(chan struct{}, 1)

	go func() {
		defer serverConn.Close()
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDPlayerServerTime {
				select {
				case hbSeen <- struct{}{}:
				default:
				}
			}
			// 刻意不回复业务请求，模拟静默丢包挂起
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:            "role-hb-pending",
		RoleName:          "心跳保活测试",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: 40 * time.Millisecond,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error { return nil },
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	defer session.Close()

	deadline := time.Now().Add(2 * time.Second)
	for session.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if session.State() != client.StateActive {
		t.Fatalf("session not active, state=%v", session.State())
	}

	callCtx, cancel := context.WithTimeout(context.Background(), 220*time.Millisecond)
	defer cancel()
	_, err := session.Call(callCtx, protocol.NewPacket(0x000A0001, nil), 0x000A0001)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("期望业务请求静默超时, got %v", err)
	}

	select {
	case <-hbSeen:
	default:
		t.Fatal("业务请求静默挂起超过 HeartbeatInterval 期间未发出保活包 (0/22)")
	}
}

// TestRoleSession_ServerHeartPushRepliesServerTime 验证对齐官方 Main.swf com:View.afterGetPlayerInfo：
// 收到服务端推送的 0/75 (Mod_Player_Base.heart) 时，客户端自动回发带 4B tmpBuff 的 0/22 (server_time)。
func TestRoleSession_ServerHeartPushRepliesServerTime(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	gotServerTime := make(chan []byte, 2)
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDPlayerServerTime {
				gotServerTime <- append([]byte(nil), pkt.Payload...)
			}
		}
	}()

	session := client.NewRoleSession(client.SessionConfig{
		RoleID:            "role-heart-push",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *client.RoleSession) error { return nil },
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	defer session.Close()

	waitCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := session.AwaitActive(waitCtx); err != nil {
		t.Fatalf("await active: %v", err)
	}
	// 发送首包建立 tmpBuff=0x00000002
	if err := session.Send(protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{0, 0, 0, 0})); err != nil {
		t.Fatalf("send first pkt: %v", err)
	}

	// 模拟服务端推送 0/75 (heart)
	if err := protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerHeartbeat, []byte{1})); err != nil {
		t.Fatalf("write heart push: %v", err)
	}

	select {
	case payload := <-gotServerTime:
		if len(payload) != 4 || binary.BigEndian.Uint32(payload) != protocol.ActionIDPlayerGetInfo {
			t.Fatalf("0/75 回应的 0/22 载荷 = %x, want 00000002", payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("收到服务端 0/75 推送后未自动回发 0/22 server_time")
	}
}
