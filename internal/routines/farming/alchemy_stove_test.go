package farming

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestAlchemyStoveRoutine(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var (
		mu      sync.Mutex
		claimed bool
	)
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			mu.Lock()
			switch pkt.ActionID {
			case 0x00000000:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{0}))
			case protocol.ActionIDAlchemyStovePanel:
				w := protocol.NewWriter()
				w.WriteInt32(0) // finish_time
				w.WriteInt32(1) // has_refine
				w.WriteInt32(1) // need_refine
				w.WriteInt32(1) // formula_id
				w.WriteInt32(0) // stove_exp
				w.WriteInt32(1) // stove_level
				w.WriteUint16(2) // result_count = 2
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDAlchemyStoveGainAward:
				claimed = true
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.AlchemyStoveSuccess}))
			}
			mu.Unlock()
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID: "test-alchemy", RoleName: "炼丹师", ServerAddr: "mock",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	_ = sess.Start(context.Background())
	defer sess.Close()
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := NewAlchemyStoveRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("NewAlchemyStoveRoutine failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !claimed {
		t.Fatalf("expected alchemy stove gain award to be called")
	}
}
