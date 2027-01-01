package daily

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestSplitDailyClaimRoutines(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var (
		mu              sync.Mutex
		gongfaMilestone bool
		gongfaZan       int
		scrollClaimed   int
		hireClaimed     bool
		bossGiftClaimed int
		achClaimed      int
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
			case protocol.ActionIDGongfaMilestoneAward:
				gongfaMilestone = true
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.GongfaSuccess}))
			case protocol.ActionIDGongfaFriendList:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteString("s0")
				w.WriteInt32(10001)
				w.WriteInt32(1)
				w.WriteInt32(1)
				w.WriteInt32(1)
				w.WriteInt32(500)
				w.WriteString("道友")
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDGongfaZanFriend:
				gongfaZan++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.GongfaSuccess}))
			case protocol.ActionIDSecretScrollFa:
				w := protocol.NewWriter()
				w.WriteUint8(protocol.SecretScrollSuccess)
				w.WriteInt32(2)
				w.WriteInt32(0)
				w.WriteUint16(1)
				w.WriteInt32(1)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDSecretScrollLevelAward:
				scrollClaimed++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.SecretScrollSuccess}))
			case protocol.ActionIDStHirePartnerInfo:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.StHirePartnerSuccess}))
			case protocol.ActionIDStHirePartnerAward:
				hireClaimed = true
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.StHirePartnerSuccess}))
			case protocol.ActionIDHumanWorldBossGiftInfo:
				w := protocol.NewWriter()
				w.WriteUint16(1)  // bossN
				w.WriteInt32(10)  // bossID
				w.WriteUint16(1)  // giftN
				w.WriteInt32(20)  // giftID
				w.WriteUint16(0)  // itemN
				w.WriteInt32(1)   // state = 1
				w.WriteInt32(0)   // extra
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDHumanWorldBossGiftClaim:
				bossGiftClaimed++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.HumanWorldBossSuccess}))
			case protocol.ActionIDCommonAchievementInfo:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(101)
				w.WriteInt32(1) // state
				w.WriteInt32(1) // progress
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDCommonAchievementGain:
				achClaimed++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.CommonAchievementSuccess}))
			}
			mu.Unlock()
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID: "test-split", RoleName: "测试", ServerAddr: "mock",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
	})
	_ = sess.Start(context.Background())
	defer sess.Close()
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, r := range []struct {
		name string
		run  func() error
	}{
		{"gongfa_territory", func() error { return NewGongfaTerritoryRoutine().Execute(ctx, sess, nil) }},
		{"secret_scroll", func() error { return NewSecretScrollRoutine().Execute(ctx, sess, nil) }},
		{"partner_hire_award", func() error { return NewPartnerHireAwardRoutine().Execute(ctx, sess, nil) }},
		{"human_world_boss_gift", func() error { return NewHumanWorldBossGiftRoutine().Execute(ctx, sess, nil) }},
		{"common_achievement", func() error { return NewCommonAchievementRoutine().Execute(ctx, sess, nil) }},
	} {
		if err := r.run(); err != nil {
			t.Fatalf("%s failed: %v", r.name, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if !gongfaMilestone || gongfaZan != 1 || scrollClaimed != 1 || !hireClaimed || bossGiftClaimed != 1 || achClaimed != 5 {
		t.Fatalf("unexpected claim counters: milestone=%v zan=%d scroll=%d hire=%v boss=%d ach=%d",
			gongfaMilestone, gongfaZan, scrollClaimed, hireClaimed, bossGiftClaimed, achClaimed)
	}
}

func TestMagicArmsBlessAndNaturalTreasureRoutines(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var (
		mu         sync.Mutex
		armsClaim  int
		ntClaim    int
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
			case protocol.ActionIDMagicArmsBlessInfo:
				w := protocol.NewWriter()
				w.WriteUint16(1)
				w.WriteInt32(101) // magic_arms_id
				w.WriteUint16(0)  // free_list
				w.WriteInt8(0)    // is_get = 0
				w.WriteUint16(0)  // buy_list
				w.WriteInt8(0)    // is_buy = 0
				w.WriteInt32(0)   // ingot
				w.WriteInt32(0)   // discount
				w.WriteInt8(1)    // is_reach = 1
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDMagicArmsBlessGift:
				armsClaim++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.MagicArmsResultSuccess}))
			case protocol.ActionIDNaturalTreasureScoreInfo:
				w := protocol.NewWriter()
				w.WriteInt32(1000) // cur_score >= first tier
				w.WriteUint16(0)   // gained list empty
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDNaturalTreasureScoreGain:
				ntClaim++
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.NaturalTreasureResultSuccess}))
			}
			mu.Unlock()
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID: "test-treasure", RoleName: "神兵测试", ServerAddr: "mock",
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

	if err := NewMagicArmsBlessRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("magic_arms_bless failed: %v", err)
	}
	if err := NewNaturalTreasureRoutine().Execute(ctx, sess, nil); err != nil {
		t.Fatalf("natural_treasure failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if armsClaim != 1 || ntClaim == 0 {
		t.Fatalf("unexpected claim counts: arms=%d nt=%d", armsClaim, ntClaim)
	}
}
