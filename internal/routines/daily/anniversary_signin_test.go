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

func buildAnniversaryInfoPayload(started bool, slots map[int8]int32, totalCount int8, scrapID int32, includeScrapOpt bool, milestones []protocol.NewYearSignInTotalAward) []byte {
	w := protocol.NewWriter()
	if started {
		w.WriteInt8(1)
	} else {
		w.WriteInt8(0)
	}
	w.WriteUint16(0) // signed_in_data_list
	w.WriteUint16(4)
	for _, t := range protocol.NewYearSignInSelectableTiers {
		id := slots[t]
		w.WriteInt8(t)
		w.WriteInt32(id)
		w.WriteInt32(0)
		w.WriteInt32(5)
	}
	w.WriteInt8(totalCount)
	w.WriteInt8(0) // repair_sign_in_count
	w.WriteUint16(uint16(len(milestones)))
	for _, m := range milestones {
		w.WriteInt32(m.AwardTimesID)
		w.WriteInt32(m.SignTimes)
		w.WriteUint16(uint16(len(m.Awards)))
		for _, aw := range m.Awards {
			w.WriteInt32(aw.ItemID)
			w.WriteInt32(aw.ItemNum)
		}
		w.WriteInt8(m.IsGet)
	}
	if includeScrapOpt {
		w.WriteUint16(1)
		w.WriteInt32(9762)
		w.WriteInt32(500)
		w.WriteInt32(0)
		w.WriteInt32(100)
		w.WriteInt8(0)
	} else {
		w.WriteUint16(0)
	}
	w.WriteInt32(scrapID)
	return w.Bytes()
}

func startAnniversaryMockSession(t *testing.T, handler func(*protocol.Packet) *protocol.Packet) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s0-anniv-test",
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
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 150 })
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

func TestAnniversarySignIn_AutoStartFalseNeverLocks(t *testing.T) {
	var writeCalled bool
	sess, cleanup := startAnniversaryMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDNewYearSignInInfo:
			return protocol.NewPacket(req.ActionID, buildAnniversaryInfoPayload(false, map[int8]int32{}, 0, 0, true, nil))
		case protocol.ActionIDNewYearSignInChooseAward, protocol.ActionIDNewYearSignInStart, protocol.ActionIDNewYearSignInChooseScrapAward, protocol.ActionIDNewYearSignInSignIn:
			writeCalled = true
			return protocol.NewPacket(req.ActionID, []byte{protocol.NewYearSignInResultSuccess})
		}
		return nil
	})
	defer cleanup()

	// 默认 AutoStart=false，即使填了 4 档也绝不能擅自锁定开启！
	rt := NewAnniversarySignInRoutine(AnniversarySignInConfig{
		AutoStart:   false,
		ScrapItemID: 9762,
		Tier1ItemID: 4431,
		Tier2ItemID: 7089,
		Tier3ItemID: 2397,
		Tier4ItemID: 347,
	})
	err := rt.Execute(context.Background(), sess, nil)
	if err == nil {
		t.Fatal("expected cooldown waiting for manual setup when AutoStart=false")
	}
	var cd *scheduler.CooldownError
	if !asCooldown(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	if writeCalled {
		t.Fatal("must NOT send any choose/start/sign-in write packet when AutoStart=false")
	}
}

func TestAnniversarySignIn_AutoStartSets4TiersStartsSignsAndClaimsMilestone(t *testing.T) {
	var mu sync.Mutex
	started := false
	scrapID := int32(0)
	slots := map[int8]int32{}
	totalCount := int8(0)
	milestoneClaimed := int8(0)
	var actions []string

	pools := map[int8][]int32{
		1: {2455, 4431, 5182},
		2: {2010, 7089, 7697},
		3: {1411, 2397, 5323},
		4: {347, 1740, 1743},
	}

	sess, cleanup := startAnniversaryMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDNewYearSignInInfo:
			return protocol.NewPacket(req.ActionID, buildAnniversaryInfoPayload(
				started, slots, totalCount, scrapID, true,
				[]protocol.NewYearSignInTotalAward{
					{AwardTimesID: 1, SignTimes: 1, Awards: []protocol.NewYearSignInAwardItem{{ItemID: 9762, ItemNum: 20}}, IsGet: milestoneClaimed},
					{AwardTimesID: 2, SignTimes: 3, Awards: []protocol.NewYearSignInAwardItem{{ItemID: 9762, ItemNum: 20}}, IsGet: 0},
				},
			))
		case protocol.ActionIDNewYearSignInChooseScrapAward:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt32()
			scrapID = id
			actions = append(actions, "choose_scrap")
			return protocol.NewPacket(req.ActionID, []byte{protocol.NewYearSignInResultSuccess})
		case protocol.ActionIDNewYearSignInGetAward:
			r := protocol.NewReader(req.Payload)
			tier, _ := r.ReadInt8()
			w := protocol.NewWriter()
			w.WriteUint16(uint16(len(pools[tier])))
			for _, id := range pools[tier] {
				w.WriteInt32(id)
				w.WriteInt32(10)
			}
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDNewYearSignInChooseAward:
			r := protocol.NewReader(req.Payload)
			tier, _ := r.ReadInt8()
			id, _ := r.ReadInt32()
			slots[tier] = id
			actions = append(actions, "choose_tier")
			return protocol.NewPacket(req.ActionID, []byte{protocol.NewYearSignInResultSuccess})
		case protocol.ActionIDNewYearSignInStart:
			started = true
			actions = append(actions, "start")
			return protocol.NewPacket(req.ActionID, []byte{protocol.NewYearSignInResultSuccess})
		case protocol.ActionIDNewYearSignInSignIn:
			totalCount++
			actions = append(actions, "sign_in")
			w := protocol.NewWriter()
			w.WriteUint8(protocol.NewYearSignInResultSuccess)
			w.WriteInt32(20261222)
			w.WriteUint16(1)
			w.WriteInt32(4431)
			w.WriteInt32(1)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDNewYearSignInGetTotalAward:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt32()
			if id == 1 {
				milestoneClaimed = 1
			}
			actions = append(actions, "claim_total")
			return protocol.NewPacket(req.ActionID, []byte{protocol.NewYearSignInResultSuccess})
		}
		return nil
	})
	defer cleanup()

	rt := NewAnniversarySignInRoutine(AnniversarySignInConfig{
		AutoStart:   true,
		ScrapItemID: 9762,
		Tier1ItemID: 4431,
		Tier2ItemID: 7089,
		Tier3ItemID: 2397,
		Tier4ItemID: 347,
	})
	if err := rt.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{"choose_scrap", "choose_tier", "choose_tier", "choose_tier", "choose_tier", "start", "sign_in", "claim_total"}
	if len(actions) != len(want) {
		t.Fatalf("actions = %v, want %v", actions, want)
	}
	for i := range want {
		if actions[i] != want[i] {
			t.Fatalf("actions[%d] = %s, want %s (all=%v)", i, actions[i], want[i], actions)
		}
	}
	if !started || totalCount != 1 || milestoneClaimed != 1 {
		t.Fatalf("unexpected final state: started=%v total=%d milestone=%d", started, totalCount, milestoneClaimed)
	}
}
