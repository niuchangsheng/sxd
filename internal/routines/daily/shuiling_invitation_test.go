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

func buildShuilingPanelPayload(stage, maxStage int8, fav, wisdom int32, items []protocol.ShuilingFavorabilityItem, sendTimes, maxTimes int16) []byte {
	w := protocol.NewWriter()
	w.WriteInt8(stage)
	w.WriteInt8(maxStage)
	w.WriteInt32(fav)
	w.WriteInt32(wisdom)
	w.WriteInt8(1)
	w.WriteUint16(uint16(len(items)))
	for _, it := range items {
		w.WriteInt32(it.ItemID)
		w.WriteInt64(it.ItemNum)
		w.WriteInt32(it.AddFavorability)
		w.WriteInt64(it.DecreaseCount)
	}
	w.WriteInt16(sendTimes)
	w.WriteInt16(maxTimes)
	return w.Bytes()
}

func startShuilingMockSession(
	t *testing.T,
	level int,
	handler func(req *protocol.Packet) *protocol.Packet,
) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s0-shuiling-test",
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
					if resp := handler(pkt); resp != nil {
						_ = protocol.WritePacket(c2, resp)
					}
				}
			}()
			return c1, nil
		},
	})
	sess.UpdatePlayerState(func(ps *client.PlayerState) {
		ps.Level = level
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

func TestShuilingInvitation_DisabledByDefaultSkipsGifting(t *testing.T) {
	var mu sync.Mutex
	var sentIDs []int32
	sess, cleanup := startShuilingMockSession(t, 300, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				2, 4, 300, 300,
				[]protocol.ShuilingFavorabilityItem{{ItemID: 347, ItemNum: 500, AddFavorability: 20, DecreaseCount: 50}},
				0, 5,
			))
		case protocol.ActionIDShuilingSendFavorabilityItem:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt32()
			mu.Lock()
			sentIDs = append(sentIDs, id)
			mu.Unlock()
			return protocol.NewPacket(req.ActionID, []byte{protocol.ShuilingResultSuccess})
		}
		return nil
	})
	defer cleanup()

	rt := NewShuilingInvitationRoutine(DefaultShuilingInvitationConfig())
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sentIDs) != 0 {
		t.Fatalf("expected 0 gifts when AllowYellowJade=false, got %v", sentIDs)
	}
}

func TestShuilingInvitation_GiftsYellowJadeRespectingTargetAndReserve(t *testing.T) {
	var mu sync.Mutex
	curFav := int32(760)
	curNum := int64(250)
	sendTimes := int16(0)
	var sentIDs []int32

	sess, cleanup := startShuilingMockSession(t, 300, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				3, 4, curFav, 600,
				[]protocol.ShuilingFavorabilityItem{
					{ItemID: 9999, ItemNum: 999, AddFavorability: 5, DecreaseCount: 1},
					{ItemID: 347, ItemNum: curNum, AddFavorability: 20, DecreaseCount: 50},
				},
				sendTimes, 5,
			))
		case protocol.ActionIDShuilingSendFavorabilityItem:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt32()
			sentIDs = append(sentIDs, id)
			curFav += 20
			curNum -= 50
			sendTimes++
			return protocol.NewPacket(req.ActionID, []byte{protocol.ShuilingResultSuccess})
		}
		return nil
	})
	defer cleanup()

	// 好感 760 -> 目标 800（需 2 次 × 20 = +40），同时保留线 100（250 - 2*50 = 150 >= 100）
	// 应精准赠送恰好 2 次黄玉牌 (347) 后即停手，不会多送第 3 次也不会送其他道具 9999！
	rt := NewShuilingInvitationRoutine(ShuilingInvitationConfig{
		AllowYellowJade:   true,
		MaxFavorability:   800,
		ReserveYellowJade: 100,
	})
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sentIDs) != 2 || sentIDs[0] != 347 || sentIDs[1] != 347 {
		t.Fatalf("expected exactly 2 yellow jade gifts [347, 347], got %v", sentIDs)
	}
	if curFav != 800 {
		t.Fatalf("expected final favorability 800, got %d", curFav)
	}
}

func TestShuilingInvitation_StopsAtReserveLine(t *testing.T) {
	var mu sync.Mutex
	curNum := int64(120)
	sendTimes := int16(0)
	var sentCount int

	sess, cleanup := startShuilingMockSession(t, 300, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				2, 4, 200, 200,
				[]protocol.ShuilingFavorabilityItem{{ItemID: 347, ItemNum: curNum, AddFavorability: 20, DecreaseCount: 50}},
				sendTimes, 5,
			))
		case protocol.ActionIDShuilingSendFavorabilityItem:
			sentCount++
			curNum -= 50
			sendTimes++
			return protocol.NewPacket(req.ActionID, []byte{protocol.ShuilingResultSuccess})
		}
		return nil
	})
	defer cleanup()

	// 持有 120，单次耗 50，保留线 100 -> 120-50=70 < 100，应一次都不送并返回冷却等待资源
	rt := NewShuilingInvitationRoutine(ShuilingInvitationConfig{
		AllowYellowJade:   true,
		MaxFavorability:   800,
		ReserveYellowJade: 100,
	})
	err := rt.Execute(context.Background(), sess, nil)
	if err == nil {
		t.Fatal("expected cooldown error when reserve line blocks gifting")
	}
	var cd *scheduler.CooldownError
	if !asCooldown(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	if sentCount != 0 {
		t.Fatalf("expected 0 gifts when below reserve line, got %d", sentCount)
	}
}

func asCooldown(err error, target **scheduler.CooldownError) bool {
	if c, ok := err.(*scheduler.CooldownError); ok {
		*target = c
		return true
	}
	return false
}
