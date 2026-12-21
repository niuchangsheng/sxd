package daily

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func buildShuilingPanelPayload(stage, maxStage int8, fav, wisdom int32, items []protocol.ShuilingFavorabilityItem, sendTimes, maxSendTimes int16) []byte {
	w := protocol.NewWriter()
	w.WriteInt8(stage)
	w.WriteInt8(maxStage)
	w.WriteInt32(fav)
	w.WriteInt32(wisdom)
	w.WriteInt8(0) // is_invite
	w.WriteUint16(uint16(len(items)))
	for _, it := range items {
		w.WriteInt32(it.ItemID)
		w.WriteInt64(it.ItemNum)
		w.WriteInt32(it.AddFavorability)
		w.WriteInt64(it.DecreaseCount)
	}
	w.WriteInt16(sendTimes)
	w.WriteInt16(maxSendTimes)
	return w.Bytes()
}

func startShuilingMockSession(t *testing.T, level int, handler func(*protocol.Packet) *protocol.Packet) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s1-shuiling-test",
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

func TestShuilingInvitation_EmptyItemsSkipsGifting(t *testing.T) {
	var mu sync.Mutex
	var sentIDs []int32
	sess, cleanup := startShuilingMockSession(t, 150, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				2, 4, 300, 300,
				[]protocol.ShuilingFavorabilityItem{
					{ItemID: 1747, ItemNum: 5000000, AddFavorability: 1, DecreaseCount: 10000},
					{ItemID: 347, ItemNum: 500, AddFavorability: 3, DecreaseCount: 80},
				},
				0, 4,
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
		t.Fatalf("expected 0 gifts when Items is empty, got %v", sentIDs)
	}
}

func TestShuilingInvitation_Level150NotBlockedAndPriorityFallback(t *testing.T) {
	var mu sync.Mutex
	curFav := int32(200)
	stocks := map[int32]int64{
		5323: 5,       // 育灵丹：耗 2 (+5好感)，保留 2 -> 可送 1 次 (5-2=3 >= 2, 再送 3-2=1 < 2 停止)
		347:  200,     // 黄玉牌：耗 80 (+3好感)，保留 100 -> 可送 1 次 (200-80=120 >= 100, 再送 120-80=40 < 100 停止)
		1747: 1000000, // 铜钱：耗 10000 (+1好感)，保留 0 -> 补足剩余 2 次
	}
	sendTimes := int16(0)
	var sentIDs []int32

	sess, cleanup := startShuilingMockSession(t, 150, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				2, 4, curFav, 600,
				[]protocol.ShuilingFavorabilityItem{
					{ItemID: 1747, ItemNum: stocks[1747], AddFavorability: 1, DecreaseCount: 10000},
					{ItemID: 347, ItemNum: stocks[347], AddFavorability: 3, DecreaseCount: 80},
					{ItemID: 5323, ItemNum: stocks[5323], AddFavorability: 5, DecreaseCount: 2},
				},
				sendTimes, 4,
			))
		case protocol.ActionIDShuilingSendFavorabilityItem:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt32()
			sentIDs = append(sentIDs, id)
			switch id {
			case 5323:
				stocks[id] -= 2
				curFav += 5
			case 347:
				stocks[id] -= 80
				curFav += 3
			case 1747:
				stocks[id] -= 10000
				curFav += 1
			}
			sendTimes++
			return protocol.NewPacket(req.ActionID, []byte{protocol.ShuilingResultSuccess})
		}
		return nil
	})
	defer cleanup()

	// Lv 150 (类似 ncs-s1) 不应被旧的 205 级门槛拦截！
	// 且严格按照 [5323, 347, 1747] 顺序赠送：1次育灵丹 + 1次黄玉牌 + 2次铜钱 = 今日 4 次满额。
	rt := NewShuilingInvitationRoutine(ShuilingInvitationConfig{
		Items:           []int32{5323, 347, 1747},
		MaxFavorability: 800,
		ReserveCount:    0,
		ItemReserves: map[int32]int64{
			5323: 2,
			347:  100,
		},
	})
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed for Lv 150: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []int32{5323, 347, 1747, 1747}
	if len(sentIDs) != len(want) {
		t.Fatalf("expected sentIDs=%v, got %v", want, sentIDs)
	}
	for i := range want {
		if sentIDs[i] != want[i] {
			t.Fatalf("sentIDs[%d] = %d, want %d (all=%v)", i, sentIDs[i], want[i], sentIDs)
		}
	}
	if curFav != 210 {
		t.Fatalf("expected final favorability 210 (200+5+3+1+1), got %d", curFav)
	}
}

func TestShuilingInvitation_LegacyAllowYellowJadeCompat(t *testing.T) {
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

	// 旧配置仅设置 AllowYellowJade=true, ReserveYellowJade=100（Items=nil），应兼容自动赠送黄玉牌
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

	sess, cleanup := startShuilingMockSession(t, 150, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				2, 4, 200, 200,
				[]protocol.ShuilingFavorabilityItem{{ItemID: 347, ItemNum: curNum, AddFavorability: 3, DecreaseCount: 80}},
				sendTimes, 4,
			))
		case protocol.ActionIDShuilingSendFavorabilityItem:
			sentCount++
			curNum -= 80
			sendTimes++
			return protocol.NewPacket(req.ActionID, []byte{protocol.ShuilingResultSuccess})
		}
		return nil
	})
	defer cleanup()

	// 持有 120，单次耗 80，保留线 100 -> 120-80=40 < 100，应一次都不送并返回冷却等待资源
	rt := NewShuilingInvitationRoutine(ShuilingInvitationConfig{
		Items:           []int32{347},
		MaxFavorability: 800,
		ReserveCount:    100,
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

type fakeIngotDict struct {
	dictionary.Repository
}

func (f fakeIngotDict) GetItem(id int) (*dictionary.Item, error) {
	if id == 99999 {
		return &dictionary.Item{ID: id, Name: "元宝"}, nil
	}
	return nil, nil
}

func TestShuilingInvitation_RejectsIngotItem(t *testing.T) {
	var mu sync.Mutex
	var sentIDs []int32
	sess, cleanup := startShuilingMockSession(t, 200, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDShuilingMainPanelInfo:
			return protocol.NewPacket(req.ActionID, buildShuilingPanelPayload(
				2, 4, 200, 200,
				[]protocol.ShuilingFavorabilityItem{
					{ItemID: 99999, ItemNum: 5000, AddFavorability: 10, DecreaseCount: 10},
				},
				0, 4,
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

	rt := NewShuilingInvitationRoutine(ShuilingInvitationConfig{
		Items:           []int32{99999},
		MaxFavorability: 800,
		DictRepo:        fakeIngotDict{},
	})
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sentIDs) != 0 {
		t.Fatalf("expected 0 gifts for forbidden ingot item, got %v", sentIDs)
	}
}

func asCooldown(err error, target **scheduler.CooldownError) bool {
	if c, ok := err.(*scheduler.CooldownError); ok {
		*target = c
		return true
	}
	return false
}
