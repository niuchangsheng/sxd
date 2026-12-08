package dungeon

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
)

type stubHeroTownDict struct {
	dictionary.Repository
	towns []int
}

func (d *stubHeroTownDict) GetEliteMissionTowns() ([]int, error) {
	return d.towns, nil
}

// TestExecuteEliteMissionSweep_ConsecutiveListTimeoutsAbortEarly 回归验证：
// 英雄副本多城镇列表查询连续 2 个城镇超时后应立即中止本轮，不再逐城空等
// 全部剩余城镇（避免 2026-12-07 niuchangsheng.log 连续 7 次 8s 超时雪崩）。
func TestExecuteEliteMissionSweep_ConsecutiveListTimeoutsAbortEarly(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var listCalls atomic.Int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			if pkt.ActionID == protocol.ActionHeroMissionList {
				listCalls.Add(1)
				// 模拟静默丢包：不回包。
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "test-hero-abort",
		ServerAddr:        "mock-pipe",
		HeartbeatInterval: time.Hour,
		Dialer:            func(context.Context, string, string) (net.Conn, error) { return c1, nil },
		Authenticator:     func(*client.RoleSession) error { return nil },
	})
	defer sess.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := sess.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := sess.AwaitActive(ctx); err != nil {
		t.Fatalf("await active: %v", err)
	}
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Stamina = 100 })

	dict := &stubHeroTownDict{towns: []int{10, 15, 21, 22, 23, 24, 39, 40, 43, 54}}
	var costStamina int
	var gainExp, gainCoins int64
	rounds, err := executeEliteMissionSweep(
		kit.WithTimeoutOverride(ctx, 60*time.Millisecond), sess, dict,
		SweepConfig{},
		func() bool { return true },
		&costStamina, &gainExp, &gainCoins,
	)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if rounds != 0 {
		t.Fatalf("rounds = %d, want 0", rounds)
	}
	if got := listCalls.Load(); got != 2 {
		t.Fatalf("连续 2 城列表超时后应立即中止, 实际请求了 %d 城", got)
	}
}
