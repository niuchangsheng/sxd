package client

import (
	"context"
	"encoding/hex"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// TestDefaultGatewayAuthenticator_IndependentInitTimeoutAndStep4Retry 验证：
// 1. 0/0 登录耗尽大部分登录预算后，Step 1 与 Step 4 仍拥有独立超时预算而不被挤压；
// 2. Step 4 首次超时时自动单次重试，成功后 PlayerStateSynced 正确置为 true。
func TestDefaultGatewayAuthenticator_IndependentInitTimeoutAndStep4Retry(t *testing.T) {
	prevLoginTO, prevStepTO := gatewayLoginTimeout, gatewayInitStepTimeout
	gatewayLoginTimeout = 250 * time.Millisecond
	gatewayInitStepTimeout = 150 * time.Millisecond
	t.Cleanup(func() {
		gatewayLoginTimeout = prevLoginTO
		gatewayInitStepTimeout = prevStepTO
	})

	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	const goldenCase4Hex = "0000008f789c6360606062e07cb668d9931d0d4fe7ec626060d461609865cec0c0c0913f79cd0f0610e8e1ba08a1f96742e421e03f140099331930012b946604620520f58719c8d067787ce00190d60262392036822a3262a838bcbd908149eb1b88c7c5a010fa99417085150303675a6a5e7a79625e6505031f9c195f6c61680cd5a9cf00f20183f43ba855600000c4182a72"
	case4Bytes, _ := hex.DecodeString(goldenCase4Hex)

	var step4Calls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerLogin:
				// 故意耗时 180ms（若共享 250ms 预算，后续 Step 1 + Step 4 重试必然失败）
				time.Sleep(180 * time.Millisecond)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{0, 0, 0, 0, 4}))
			case protocol.ActionIDPlayerInitStep1:
				time.Sleep(50 * time.Millisecond)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerInitStep1, []byte{0x00, 0x00, 0x13, 0x0F, 0x02}))
			case protocol.ActionIDPlayerGetInfo:
				// 首次静默丢弃触发步 4 超时重试，第二次正常返回资产快照。
				if step4Calls.Add(1) == 2 {
					_, _ = serverConn.Write(case4Bytes)
				}
			}
		}
	}()

	sess := NewRoleSession(SessionConfig{
		RoleID:               "role-step4-retry",
		RoleName:             "步4重试测试",
		Username:             "u",
		Token:                "tok",
		ServerAddr:           "mock-step4",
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

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer waitCancel()
	if err := sess.AwaitActive(waitCtx); err != nil {
		t.Fatalf("AwaitActive: %v", err)
	}
	if got := step4Calls.Load(); got != 2 {
		t.Fatalf("Step 4 应重试 1 次 (共 2 次), got %d", got)
	}
	if !sess.PlayerStateSynced() {
		t.Fatal("Step 4 重试成功后 PlayerStateSynced 应为 true")
	}
	if lvl := sess.GetPlayerState().Level; lvl != 300 {
		t.Fatalf("期望同步后等级 300, got %d", lvl)
	}
	sess.Close()
	<-done
}
