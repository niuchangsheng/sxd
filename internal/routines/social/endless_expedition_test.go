package social

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

// resetEndlessLayerFailures 清空跨轮次的本层失败计数，避免社交包内多个
// 用例共用同一 role_id 时互相污染熔断状态。
func resetEndlessLayerFailures(t *testing.T) {
	t.Helper()
	clear := func() {
		endlessLayerFailures.Range(func(k, _ any) bool {
			endlessLayerFailures.Delete(k)
			return true
		})
	}
	clear()
	t.Cleanup(clear)
}

func endlessPanelPacket(result uint8, layer int32) *protocol.Packet {
	var values [11]int32
	values[1] = layer
	return protocol.BuildEndlessPanelResultPacket(result, values)
}

func TestEndlessExpeditionRoutine_ChallengesAndAdvances(t *testing.T) {
	resetEndlessLayerFailures(t)
	var panelCalls, fightCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEndlessActivityState:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{0, 0, 0, 1, 0xf5}))
		case protocol.ActionIDEndlessPanel:
			n := panelCalls.Add(1)
			layer := int32(23)
			if n >= 2 {
				layer = 24
			}
			_ = protocol.WritePacket(conn, endlessPanelPacket(protocol.EndlessSuccess, layer))
		case protocol.ActionIDEndlessBanList, protocol.ActionIDEndlessMonsterTeamInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess, 0}))
		case protocol.ActionIDEndlessChallenge:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess}))
		case protocol.ActionIDEndlessEnterNextLayer:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessNotPass}))
		}
	})
	defer sess.Close()

	if err := NewEndlessExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("endless expedition: %v", err)
	}
	// 23 层胜利后推进到 24；24 层持续未推进时继续挑战，直到单轮上限。
	if fightCalls.Load() != maxEndlessChallenges {
		t.Fatalf("应在同一层继续挑战至上限, fight calls = %d", fightCalls.Load())
	}
}

// TestEndlessExpeditionRoutine_EntersNextLayerWhenPassed 验证本层通关后
// 发送 797/24 进入下一层，并按新层继续挑战；每轮最多发送一次。
func TestEndlessExpeditionRoutine_EntersNextLayerWhenPassed(t *testing.T) {
	resetEndlessLayerFailures(t)
	var fightCalls, nextLayerCalls atomic.Int32
	var entered atomic.Bool
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEndlessActivityState:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{0, 0, 0, 1, 0xf5}))
		case protocol.ActionIDEndlessPanel:
			layer := int32(23)
			if entered.Load() {
				layer = 24
			}
			_ = protocol.WritePacket(conn, endlessPanelPacket(protocol.EndlessSuccess, layer))
		case protocol.ActionIDEndlessMonsterTeamInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess, 0}))
		case protocol.ActionIDEndlessChallenge:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess}))
		case protocol.ActionIDEndlessEnterNextLayer:
			nextLayerCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess}))
			entered.Store(true)
		}
	})
	defer sess.Close()

	if err := NewEndlessExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("endless expedition: %v", err)
	}
	if nextLayerCalls.Load() != 1 {
		t.Fatalf("每轮应只尝试一次进入下一层, calls = %d", nextLayerCalls.Load())
	}
	if fightCalls.Load() != maxEndlessChallenges {
		t.Fatalf("进入 24 层后应继续挑战至单轮上限, fight calls = %d", fightCalls.Load())
	}
}

func TestEndlessExpeditionRoutine_NoPowerStops(t *testing.T) {
	var fightCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEndlessActivityState:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 1, 0xf5}))
		case protocol.ActionIDEndlessPanel:
			_ = protocol.WritePacket(conn, endlessPanelPacket(protocol.EndlessSuccess, 23))
		case protocol.ActionIDEndlessBanList, protocol.ActionIDEndlessMonsterTeamInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess, 0}))
		case protocol.ActionIDEndlessChallenge:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessNoPower}))
		}
	})
	defer sess.Close()

	if err := NewEndlessExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("endless expedition: %v", err)
	}
	if fightCalls.Load() != 1 {
		t.Fatalf("体力不足后应停止, fight calls = %d", fightCalls.Load())
	}
}

func TestEndlessExpeditionRoutine_NotOpenCooldown(t *testing.T) {
	var fightCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEndlessActivityState:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0}))
		case protocol.ActionIDEndlessPanel:
			_ = protocol.WritePacket(conn, endlessPanelPacket(protocol.EndlessNotOpen, 0))
		case protocol.ActionIDEndlessChallenge:
			fightCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewEndlessExpeditionRoutine().Execute(context.Background(), sess, nil)
	if err == nil {
		t.Fatal("未开放时应返回 CooldownError")
	}
	if fightCalls.Load() != 0 {
		t.Fatalf("未开放时不得挑战, calls = %d", fightCalls.Load())
	}
}

// TestEndlessLayerFailureBreaker 验证同一层连续 3 次「未通关」后进入 6 小时
// 冷却：否则战斗冷却 5 分钟一到就会再打一次，整天空转（2026-11-30 s1 实测）。
func TestEndlessLayerFailureBreaker(t *testing.T) {
	resetEndlessLayerFailures(t)
	sess := client.NewRoleSession(client.SessionConfig{RoleID: "s1-endless-fail", ServerAddr: "mock"})

	for i := 1; i <= 2; i++ {
		if err := noteEndlessLayerFailure(sess, 1); err != nil {
			t.Fatalf("第 %d 次未通关不应熔断: %v", i, err)
		}
	}
	err := noteEndlessLayerFailure(sess, 1)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("第 3 次未通关应返回 CooldownError，实际: %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour {
		t.Fatalf("冷却应接近 6 小时，实际剩余 %v", d)
	}
	// 熔断后计数清零，下一次重新从 1 开始。
	if err := noteEndlessLayerFailure(sess, 1); err != nil {
		t.Fatalf("熔断后应重新计数，实际: %v", err)
	}
}

// TestEndlessExpeditionRoutine_AdvancesWhenNoMonster 验证本层已通关、
// 797/22 返回 FAILED（无怪物可挑战）时，例程会发 797/30 进入下一层，
// 而不是直接结束本轮（s0 在 layer=1 已通关但从未进层）。
func TestEndlessExpeditionRoutine_AdvancesWhenNoMonster(t *testing.T) {
	resetEndlessLayerFailures(t)
	var nextLayerCalls atomic.Int32
	var entered atomic.Bool
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDEndlessActivityState:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 1, 0xf5}))
		case protocol.ActionIDEndlessPanel:
			layer := int32(1)
			if entered.Load() {
				layer = 2
			}
			_ = protocol.WritePacket(conn, endlessPanelPacket(protocol.EndlessSuccess, layer))
		case protocol.ActionIDEndlessMonsterTeamInfo:
			if !entered.Load() {
				// 本层已通关：没有可挑战的怪物。
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessFailed}))
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess, 0}))
		case protocol.ActionIDEndlessEnterNextLayer:
			nextLayerCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessSuccess}))
			entered.Store(true)
		case protocol.ActionIDEndlessChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EndlessWarCD}))
		}
	})
	defer sess.Close()

	err := NewEndlessExpeditionRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if err != nil && !errors.As(err, &cd) {
		t.Fatalf("endless expedition: %v", err)
	}
	if nextLayerCalls.Load() != 1 {
		t.Fatalf("已通关层应发一次 797/30，实际 %d 次", nextLayerCalls.Load())
	}
}
