package client

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// TestChildSessionsDisableMainHeartbeatAndStaleProbe 验证 ADR-0016 传输层子会话隔离不变量：
// 通过 openChildSession 派生的任意子会话（跨服/圣域/仙盟/聊天室），即使调用方误传
// HeartbeatInterval=0 或较短正数且沿用主服心跳动作号，也必须强制禁用主服心跳与半开探针，
// 防止向子 Socket 注入主服 0/22 或 0/6 破坏其独立 tmpBuff 尾链。
func TestChildSessionsDisableMainHeartbeatAndStaleProbe(t *testing.T) {
	mainSess := NewRoleSession(SessionConfig{
		RoleID:             "role-child-iso-main",
		ServerAddr:         "mock-main",
		HeartbeatInterval:  -1,
		StaleProbeInterval: -1,
	})
	defer mainSess.Close()

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var leakedMainProbe atomic.Uint32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDStLogin:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDStLogin, []byte{0x00}))
			case protocol.ActionIDPlayerServerTime, protocol.ActionIDPlayerHeartbeat, protocol.ActionIDPlayerGetFunctions:
				leakedMainProbe.Store(pkt.ActionID)
			}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 故意传入极短主服心跳与半开探针间隔，验证 openChildSession 会兜底禁用。
	child, err := mainSess.openChildSession(ctx, ctx, "子会话隔离测试", SessionConfig{
		RoleID:               "role-child-iso-st",
		ServerAddr:           "mock-cross",
		HeartbeatInterval:    30 * time.Millisecond,
		StaleProbeInterval:   30 * time.Millisecond,
		MaxReconnectAttempts: 1,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(cs *RoleSession) error {
			cCtx, cCancel := context.WithTimeout(ctx, 2*time.Second)
			defer cCancel()
			_, callErr := cs.Call(cCtx, protocol.NewPacket(protocol.ActionIDStLogin, []byte{0x01}), protocol.ActionIDStLogin)
			return callErr
		},
	}, 3*time.Second)
	if err != nil {
		t.Fatalf("openChildSession failed: %v", err)
	}
	defer child.Close()

	if child.cfg.HeartbeatInterval >= 0 {
		t.Fatalf("子会话 HeartbeatInterval = %v, 期望 < 0（禁用主服心跳）", child.cfg.HeartbeatInterval)
	}
	if child.cfg.StaleProbeInterval >= 0 {
		t.Fatalf("子会话 StaleProbeInterval = %v, 期望 < 0（禁用主服半开探针）", child.cfg.StaleProbeInterval)
	}

	time.Sleep(150 * time.Millisecond)
	if leaked := leakedMainProbe.Load(); leaked != 0 {
		t.Fatalf("子会话泄露了主服保活/探针封包 0x%08X", leaked)
	}
}

// TestRoleSession_StrictServerTmpBuffContract 端到端模拟严格对齐官方 Main.swf 的
// 不可逆污染锁存服务端（ADR-0016 契约守护）：
//   - 首包 0/0 必须无尾链；
//   - 之后每一条 C2S 封包（0/72、0/99、165/0、0/2、0/22 保活、响应 0/75 推送回 0/22、
//     Mode-2 静默丢包动作、CallWithPrevActResync、带参 1/0 / 853/2 / 357/0）都必须
//     严格携带 4 字节上一条已发送 ActionID，且严禁客户端主动发 0/75；
//   - 一旦任意一包错位，服务端永久置位 tainted=true 并丢弃所有带参请求；
//   - Mode-2 静默丢包时服务端依然推进 expectedTmpBuff，验证会话不会因超时回退 lastAck 而中毒。
func TestRoleSession_StrictServerTmpBuffContract(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	const mode2DropAction uint32 = 0x02BD0000 // 701/0 模拟未开放功能的 Mode-2 单点静默丢包

	var (
		mu              sync.Mutex
		hasFirst        bool
		expectedTmpBuff uint32
		tainted         bool
		violations      []string
		sawActive075    bool
		saw022Count     int
	)

	// 用于控制服务端在握手完成后推送一次 0/75，验证客户端异步回复 0/22 同样严格带 tmpBuff。
	push075Ch := make(chan struct{}, 1)
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			mu.Lock()
			if pkt.ActionID == protocol.ActionIDPlayerHeartbeat {
				sawActive075 = true
				tainted = true
				violations = append(violations, "client actively sent 0/75")
			}
			if !hasFirst {
				hasFirst = true
				expectedTmpBuff = pkt.ActionID
			} else {
				if len(pkt.Payload) < 4 {
					tainted = true
					violations = append(violations, "missing 4B tmpBuff")
				} else {
					got := binary.BigEndian.Uint32(pkt.Payload[len(pkt.Payload)-4:])
					if got != expectedTmpBuff {
						tainted = true
						violations = append(violations, "tmpBuff mismatch")
					}
				}
				// 即使后续业务静默丢弃，服务端依然单调推进 expectedTmpBuff。
				expectedTmpBuff = pkt.ActionID
			}
			isTainted := tainted
			if pkt.ActionID == protocol.ActionIDPlayerServerTime {
				saw022Count++
			}
			mu.Unlock()

			switch pkt.ActionID {
			case protocol.ActionIDPlayerLogin:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{0, 0, 0, 0, 4}))
			case protocol.ActionIDPlayerInitStep1:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerInitStep1, []byte{0, 0, 0x13, 0x0F, 0x02}))
			case protocol.ActionIDPlayerInitStep2:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerInitStep2, []byte{0}))
			case protocol.ActionIDPlayerInitStep3:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerInitStep3, make([]byte, 8)))
			case protocol.ActionIDPlayerGetInfo:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerGetInfo, []byte{0}))
			case protocol.ActionIDPlayerServerTime:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerServerTime, []byte{0, 0, 0, 1}))
			case mode2DropAction:
				// Mode-2 单动作静默丢包：不回包，但 expectedTmpBuff 已单调推进。
				continue
			case protocol.ActionIDTownEnter, protocol.ActionIDEraInfiniteChapter, protocol.ActionIDLevitateInfo:
				if isTainted {
					continue // 污染锁存后永久丢弃带参/敏感请求
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, []byte{0x00}))
			}

			select {
			case <-push075Ch:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(protocol.ActionIDPlayerHeartbeat, []byte{0}))
			default:
			}
		}
	}()

	sess := NewRoleSession(SessionConfig{
		RoleID:               "role-strict-tmpbuff",
		RoleName:             "严格尾链契约测试",
		Username:             "strict_u",
		Token:                "tok",
		ServerAddr:           "mock-strict-tmpbuff",
		HeartbeatInterval:    80 * time.Millisecond,
		HeartbeatTimeout:     500 * time.Millisecond,
		StaleProbeInterval:   -1,
		MaxReconnectAttempts: 1,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := sess.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sess.Close()

	waitCtx, wCancel := context.WithTimeout(ctx, 3*time.Second)
	if err := sess.AwaitActive(waitCtx); err != nil {
		wCancel()
		t.Fatalf("AwaitActive: %v", err)
	}
	wCancel()

	// 1. 等待至少一次 0/22 主动保活，并触发一次服务端 0/75 推送回 0/22
	time.Sleep(120 * time.Millisecond)
	push075Ch <- struct{}{}
	if !sess.ReturnToTown(ctx, time.Second) {
		t.Fatal("首轮 ReturnToTown(1/0) 失败")
	}
	time.Sleep(60 * time.Millisecond)

	// 2. 触发一次 Mode-2 静默丢包（含 CallWithPrevActResync 重试）
	_, dropErr := sess.CallWithPrevActResync(ctx, 80*time.Millisecond, protocol.NewPacket(mode2DropAction, nil), mode2DropAction)
	if dropErr == nil {
		t.Fatal("Mode-2 丢包动作预期超时，实际成功")
	}

	// 3. Mode-2 超时之后，连接绝不能因回退 lastAck 而中毒：连续验证 853/2、357/0、1/0 全部 100% 正常
	for _, tc := range []struct {
		name string
		pkt  *protocol.Packet
	}{
		{"853/2", protocol.BuildEraInfiniteChapterPacket(1)},
		{"357/0", protocol.BuildLevitateInfoPacket(protocol.LevitateTypeRole)},
		{"1/0", protocol.BuildEnterTownPacket(3)},
	} {
		cCtx, cCancel := context.WithTimeout(ctx, time.Second)
		resp, err := sess.Call(cCtx, tc.pkt, tc.pkt.ActionID)
		cCancel()
		if err != nil || resp == nil {
			t.Fatalf("Mode-2 超时后敏感调用 %s 失败（疑似尾链失步污染）: err=%v", tc.name, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if sawActive075 {
		t.Fatal("客户端违规主动发送了 0/75 心跳")
	}
	if saw022Count < 2 {
		t.Fatalf("期望至少收到 2 次 0/22（定时保活 + 0/75 推送回复），实际 %d 次", saw022Count)
	}
	if tainted || len(violations) > 0 {
		t.Fatalf("严格 tmpBuff 契约失败: tainted=%v violations=%v", tainted, violations)
	}
}

// TestMockContextBudget_StrictTmpBuffCatchesPoisoner 验证 MockContextBudget 在
// StrictTmpBuff=true 下能可靠拦截错位尾链与客户端主动 0/75，确保 CI 矩阵门禁真实生效。
func TestMockContextBudget_StrictTmpBuffCatchesPoisoner(t *testing.T) {
	b := &MockContextBudget{StrictTmpBuff: true}

	// 首包 0/0 无尾链：合法
	if drop := b.observePacket(protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{1, 2})); drop {
		t.Fatal("首包 0/0 不应被丢弃")
	}
	// 第二包 0/72 携带 0x00000000 尾链：合法
	if drop := b.observePacket(protocol.NewPacket(protocol.ActionIDPlayerInitStep1, []byte{0, 0, 0, 0})); drop {
		t.Fatal("正确尾链的 0/72 不应被丢弃")
	}
	if len(b.TmpBuffViolations()) != 0 || b.Poisoned() {
		t.Fatalf("合法序列不应触发违规: violations=%v poisoned=%v", b.TmpBuffViolations(), b.Poisoned())
	}

	// 第三包 853/2 携带错误尾链 0xDEADBEEF：必须记录违规并永久置位 poisoned
	_ = b.observePacket(protocol.NewPacket(protocol.ActionIDEraInfiniteChapter, []byte{0, 0, 0, 1, 0xDE, 0xAD, 0xBE, 0xEF}))
	if !b.Poisoned() || len(b.TmpBuffViolations()) == 0 {
		t.Fatal("错位 tmpBuff 必须立即触发违规记录与污染锁存")
	}
	// 污染锁存后，后续非 Module 0 业务请求即使尾链恢复正确也必须被静默丢弃
	if drop := b.observePacket(protocol.NewPacket(protocol.ActionIDLevitateInfo, []byte{1, 0x03, 0x55, 0x00, 0x02})); !drop {
		t.Fatal("污染锁存后后续带参业务请求必须被静默丢弃")
	}

	// 独立验证客户端主动发 0/75 必被拦截
	b2 := &MockContextBudget{StrictTmpBuff: true}
	_ = b2.observePacket(protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{1}))
	_ = b2.observePacket(protocol.NewPacket(protocol.ActionIDPlayerHeartbeat, []byte{0, 0, 0, 0}))
	if !b2.Poisoned() || len(b2.TmpBuffViolations()) == 0 {
		t.Fatal("客户端主动发送 0/75 必须触发严格 tmpBuff 门禁拦截")
	}
}
