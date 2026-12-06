package client

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// TestBusinessAnchor_AdvancesMonotonicallyAfterDrop 验证官方 Main.swf tmpBuff 语义：
// 即使 actB 超时无回包，服务端同样已经将期望尾链推进到 actB；下一次请求 actC 必须携带
// actB（绝不能回退到旧 lastAck actA，否则触发服务端连接级污染锁存）。
func TestBusinessAnchor_AdvancesMonotonicallyAfterDrop(t *testing.T) {
	const (
		actA uint32 = 0x00040000
		actB uint32 = 0x00040001 // 该请求会被静默丢弃（如未开放功能）
		actC uint32 = 0x00040003
		actD uint32 = 0x00040004
	)

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	tails := make(map[uint32]uint32)
	var tailMu chan struct{} = make(chan struct{}, 1)

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if len(pkt.Payload) >= 4 {
				tail := binary.BigEndian.Uint32(pkt.Payload[len(pkt.Payload)-4:])
				tailMu <- struct{}{}
				tails[pkt.ActionID] = tail
				<-tailMu
			}
			// actB 静默丢弃：不回包。
			if pkt.ActionID != actB {
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(pkt.ActionID, []byte{0x00}))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		RoleID:     "role-chain-monotonic",
		ServerAddr: "mock-pipe",
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(*RoleSession) error { return nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer s.Close()
	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	chainPkt := func(act uint32) *protocol.Packet {
		return &protocol.Packet{ActionID: act, Payload: make([]byte, 4), HasPrevAct: true}
	}

	// A：正常回包，成为最后确认动作。
	if _, err := s.Call(ctx, chainPkt(actA), actA); err != nil {
		t.Fatalf("call A: %v", err)
	}
	if got := s.LastAckActionID(); got != actA {
		t.Fatalf("lastAck = 0x%08X, want A", got)
	}

	// B：服务端不回包，仅作超时诊断标记，但 tmpBuff 严格单调前进至 B。
	bCtx, bCancel := context.WithTimeout(ctx, 120*time.Millisecond)
	_, _ = s.Call(bCtx, chainPkt(actB), actB)
	bCancel()
	if !s.prevAct.IsDirty() {
		t.Fatal("B 超时后应记录诊断脏标记")
	}

	// C：锚点必须严格为 B（最后已发送动作），绝不能回退到旧 lastAck A。
	if _, err := s.Call(ctx, chainPkt(actC), actC); err != nil {
		t.Fatalf("call C: %v", err)
	}
	tailMu <- struct{}{}
	tailC := tails[actC]
	<-tailMu
	if tailC != actB {
		t.Fatalf("C 的 PrevAct = 0x%08X, want B(0x%08X)", tailC, actB)
	}

	// D：C 已确认后锚点为 C。
	if _, err := s.Call(ctx, chainPkt(actD), actD); err != nil {
		t.Fatalf("call D: %v", err)
	}
	tailMu <- struct{}{}
	tailD := tails[actD]
	<-tailMu
	if tailD != actC {
		t.Fatalf("D 的 PrevAct = 0x%08X, want C(0x%08X)", tailD, actC)
	}
}
