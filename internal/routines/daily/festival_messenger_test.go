package daily

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func buildFestivalInfoPayload(festivalID int32, gotten, surpriseGotten bool, charge, need int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(festivalID)
	if gotten {
		w.WriteUint8(protocol.FestivalMessengerTrue)
	} else {
		w.WriteUint8(protocol.FestivalMessengerFalse)
	}
	if surpriseGotten {
		w.WriteUint8(protocol.FestivalMessengerTrue)
	} else {
		w.WriteUint8(protocol.FestivalMessengerFalse)
	}
	w.WriteInt32(charge)
	w.WriteInt32(need)
	w.WriteUint16(1) // 1 个元宝折扣商品（测试绝不触发购买）
	w.WriteInt32(7089)
	w.WriteInt32(1)
	w.WriteInt32(288)
	w.WriteInt8(0)
	w.WriteUint16(0)
	w.WriteUint8(protocol.FestivalMessengerFalse)
	return w.Bytes()
}

func startFestivalMockSession(t *testing.T, handler func(*protocol.Packet) *protocol.Packet) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s1-festival-test",
		RoleName:          "测试主角",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: -1,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c1, c2 := net.Pipe()
			go func() {
				defer c2.Close()
				for {
					pkt, err := protocol.ReadPacket(c2)
					if err != nil {
						return
					}
					if pkt.ActionID == protocol.ActionIDPlayerCheckFunctionOpen {
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
						continue
					}
					if handler != nil {
						if resp := handler(pkt); resp != nil {
							_ = protocol.WritePacket(c2, resp)
						}
					}
				}
			}()
			return c1, nil
		},
	})
	sess.UpdatePlayerState(func(ps *client.PlayerState) {
		ps.Level = 150
	})
	ctx, cancel := context.WithCancel(context.Background())
	if err := sess.Start(ctx); err != nil {
		cancel()
		t.Fatalf("session start: %v", err)
	}
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	if err := sess.AwaitActive(waitCtx); err != nil {
		cancel()
		sess.Close()
		t.Fatalf("await active: %v", err)
	}
	return sess, func() {
		cancel()
		sess.Close()
	}
}

func TestFestivalMessenger_ClaimsFreeGiftOnlyWhenUncharged(t *testing.T) {
	var mu sync.Mutex
	var claimedTypes []uint8
	sess, cleanup := startFestivalMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDFestivalMessengerGetInfo:
			return protocol.NewPacket(req.ActionID, buildFestivalInfoPayload(180, false, false, 0, 500))
		case protocol.ActionIDFestivalMessengerGetAward:
			r := protocol.NewReader(req.Payload)
			tp, _ := r.ReadUint8()
			mu.Lock()
			claimedTypes = append(claimedTypes, tp)
			mu.Unlock()
			return protocol.NewPacket(req.ActionID, []byte{protocol.FestivalMessengerResultSuccess})
		}
		return nil
	})
	defer cleanup()

	rt := NewFestivalMessengerRoutine()
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(claimedTypes) != 1 || claimedTypes[0] != protocol.FestivalMessengerAwardFestival {
		t.Fatalf("expected only FESTIVAL(2) claim, got %v", claimedTypes)
	}
}

func TestFestivalMessenger_SkipsAlreadyGottenAndClaimsEligibleSurprise(t *testing.T) {
	var mu sync.Mutex
	var claimedTypes []uint8
	sess, cleanup := startFestivalMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDFestivalMessengerGetInfo:
			return protocol.NewPacket(req.ActionID, buildFestivalInfoPayload(180, true, false, 600, 500))
		case protocol.ActionIDFestivalMessengerGetAward:
			r := protocol.NewReader(req.Payload)
			tp, _ := r.ReadUint8()
			mu.Lock()
			claimedTypes = append(claimedTypes, tp)
			mu.Unlock()
			return protocol.NewPacket(req.ActionID, []byte{protocol.FestivalMessengerResultSuccess})
		}
		return nil
	})
	defer cleanup()

	rt := NewFestivalMessengerRoutine()
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(claimedTypes) != 1 || claimedTypes[0] != protocol.FestivalMessengerAwardSurprise {
		t.Fatalf("expected only SURPRISE(3) claim when FESTIVAL already gotten & charge met, got %v", claimedTypes)
	}
}

func TestFestivalMessenger_PackFullReturnsCooldown(t *testing.T) {
	sess, cleanup := startFestivalMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDFestivalMessengerGetInfo:
			return protocol.NewPacket(req.ActionID, buildFestivalInfoPayload(180, false, true, 0, 500))
		case protocol.ActionIDFestivalMessengerGetAward:
			return protocol.NewPacket(req.ActionID, []byte{protocol.FestivalMessengerResultPackageFull})
		}
		return nil
	})
	defer cleanup()

	rt := NewFestivalMessengerRoutine()
	err := rt.Execute(context.Background(), sess, nil)
	if err == nil {
		t.Fatal("expected cooldown error when package is full")
	}
	var cd *scheduler.CooldownError
	if !asCooldown(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
}

func TestFestivalMessenger_InactiveFestivalDoesNotClaim(t *testing.T) {
	var claimed bool
	sess, cleanup := startFestivalMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDFestivalMessengerGetInfo:
			return protocol.NewPacket(req.ActionID, buildFestivalInfoPayload(0, false, false, 0, 0))
		case protocol.ActionIDFestivalMessengerGetAward:
			claimed = true
			return protocol.NewPacket(req.ActionID, []byte{protocol.FestivalMessengerResultFailure})
		}
		return nil
	})
	defer cleanup()

	rt := NewFestivalMessengerRoutine()
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if claimed {
		t.Fatal("should not call get_award when festival_id == 0")
	}
}
