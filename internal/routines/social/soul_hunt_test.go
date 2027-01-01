package social

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

func soulHuntPanelPacket(result uint8, step int32) *protocol.Packet {
	var values [8]int32
	values[1] = step
	return protocol.BuildSoulHuntMainPanelResultPacket(result, values)
}

func TestSoulHuntRoutine_FightsUntilNoTimes(t *testing.T) {
	var panelCalls, fightCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSoulHuntMainPanel:
			panelCalls.Add(1)
			_ = protocol.WritePacket(conn, soulHuntPanelPacket(protocol.SoulHuntSuccess, 3))
		case protocol.ActionIDSoulHuntChallengePanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntSuccess}))
		case protocol.ActionIDSoulHuntStartChallenge:
			n := fightCalls.Add(1)
			result := protocol.SoulHuntSuccess
			if n >= 3 {
				result = protocol.SoulHuntNoChallengeTime
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{result}))
		}
	})
	defer sess.Close()

	// 次数不足时按下一轮开放/次日重置唤醒，而不是直接返回 nil。
	err := NewSoulHuntRoutine().Execute(kit.WithTimeoutOverride(context.Background(), 200*time.Millisecond), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("次数不足应返回 CooldownError, got %v", err)
	}
	if fightCalls.Load() != 3 {
		t.Fatalf("应在第 3 次返回次数不足时停止, fight calls = %d", fightCalls.Load())
	}
	if panelCalls.Load() < 3 {
		t.Fatalf("每次胜利后应刷新主面板, panel calls = %d", panelCalls.Load())
	}
}

// TestSoulHuntRoutine_ChallengePanelOKFightDroppedBacksOff 验证关卡面板 669/3 正常回包、
// 但挑战 669/5 被静默丢弃时，连续丢包计数不会被面板成功清零，
// 连续 3 轮后挂起到每日重置，而不是每 10 分钟无限重试。
func TestSoulHuntRoutine_ChallengePanelOKFightDroppedBacksOff(t *testing.T) {
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSoulHuntMainPanel:
			_ = protocol.WritePacket(conn, soulHuntPanelPacket(protocol.SoulHuntSuccess, 3))
		case protocol.ActionIDSoulHuntChallengePanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntSuccess}))
		case protocol.ActionIDSoulHuntStartChallenge:
			// 静默丢弃：不回包。
		}
	})
	defer sess.Close()
	scheduler.ResetSilentDrops(sess, "soul_hunt")

	routine := NewSoulHuntRoutine()
	ctx := kit.WithTimeoutOverride(context.Background(), 150*time.Millisecond)
	var lastErr error
	for i := 0; i < 3; i++ {
		lastErr = routine.Execute(ctx, sess, nil)
		if lastErr == nil {
			t.Fatalf("第 %d 轮挑战无回包应返回冷却错误", i+1)
		}
	}
	if n := scheduler.SilentDropCount(sess, "soul_hunt"); n < 3 {
		t.Fatalf("关卡面板成功不应清零挑战丢包计数, got %d", n)
	}
	var cd *scheduler.CooldownError
	if !errors.As(lastErr, &cd) {
		t.Fatalf("达到阈值后应返回 CooldownError, got %v", lastErr)
	}
	// HandleSilentDrop 到阈值后挂起至 min(次日 00:05, 6 小时)。
	exp := scheduler.NextDailyReset(time.Now())
	if cap := time.Now().Add(6 * time.Hour); exp.After(cap) {
		exp = cap
	}
	if d := cd.Until.Sub(exp); d > time.Minute || d < -time.Minute {
		t.Fatalf("熔断唤醒时间 = %s, want %s", cd.Until, exp)
	}
}

func TestSoulHuntRoutine_NotOpenCooldown(t *testing.T) {
	var fightCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSoulHuntMainPanel:
			_ = protocol.WritePacket(conn, soulHuntPanelPacket(protocol.SoulHuntFuncNotOpen, 0))
		case protocol.ActionIDSoulHuntChallengePanel, protocol.ActionIDSoulHuntStartChallenge:
			fightCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewSoulHuntRoutine().Execute(kit.WithTimeoutOverride(context.Background(), 200*time.Millisecond), sess, nil)
	if err == nil {
		t.Fatal("功能未开放时应返回 CooldownError")
	}
	if fightCalls.Load() != 0 {
		t.Fatalf("功能未开放时不得发起挑战, calls = %d", fightCalls.Load())
	}
}

func TestSoulHuntRoutine_CantChallengeStops(t *testing.T) {
	var fightCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSoulHuntMainPanel:
			_ = protocol.WritePacket(conn, soulHuntPanelPacket(protocol.SoulHuntSuccess, 3))
		case protocol.ActionIDSoulHuntChallengePanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntCantChallenge}))
		case protocol.ActionIDSoulHuntStartChallenge:
			fightCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewSoulHuntRoutine().Execute(kit.WithTimeoutOverride(context.Background(), 200*time.Millisecond), sess, nil); err != nil {
		t.Fatalf("soul hunt: %v", err)
	}
	if fightCalls.Load() != 0 {
		t.Fatalf("关卡不可挑战时不得发起战斗, calls = %d", fightCalls.Load())
	}
}

func TestSoulHuntRoutine_FullFlowBlessSkillChallengeTask(t *testing.T) {
	var (
		fights       atomic.Int32
		skillBatches atomic.Int32
		taskClaims   atomic.Int32
		blessClaims  atomic.Int32
		paidCalls    atomic.Int32
	)
	phantomLv := int32(10)
	leftPotential := int32(6)
	skillLevels := map[int32]int32{
		1: 0, // cost 6
		5: 0, // cost 1
		6: 0, // cost 2
		7: 0, // cost 2
		8: 0, // cost 0 (free unlock at lv10!)
	}
	leftTimes := int32(2)
	taskClaimed := map[int32]bool{1: true} // task 1 already claimed
	killStage1 := int32(20)
	blessClaimed := map[int32]bool{101: true} // 101 already claimed

	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSoulHuntMainPanel:
			var values [8]int32
			values[1] = 1         // step 1
			values[3] = phantomLv // phantom_level
			_ = protocol.WritePacket(conn, protocol.BuildSoulHuntMainPanelResultPacket(protocol.SoulHuntSuccess, values))

		case protocol.ActionIDSoulHuntSkillPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.SoulHuntSuccess)
			w.WriteInt32(leftPotential)
			w.WriteUint16(uint16(len(skillLevels)))
			for id, lv := range skillLevels {
				w.WriteInt32(id)
				w.WriteInt32(lv)
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		case protocol.ActionIDSoulHuntSkillUpgrade:
			r := protocol.NewReader(pkt.Payload)
			n, _ := r.ReadUint16()
			skillBatches.Add(1)
			for i := 0; i < int(n); i++ {
				sid, _ := r.ReadInt32()
				for _, sk := range protocol.SoulHuntSkills {
					if sk.ID == sid {
						leftPotential -= sk.Potential
						skillLevels[sid]++
						break
					}
				}
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntSuccess}))

		case protocol.ActionIDSoulHuntChallengePanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.SoulHuntSuccess)
			w.WriteInt32(killStage1) // top_kill
			w.WriteInt32(10)         // rank
			w.WriteInt32(5)          // rank_perc
			w.WriteInt32(1)          // next_rank_perc
			w.WriteInt32(100)        // next_need_kill
			w.WriteInt32(leftTimes)  // left_times
			w.WriteInt32(0)          // buy_times
			w.WriteInt32(50)         // cost_ingot
			w.WriteInt32(0)          // award_flag
			w.WriteInt32(1)          // have_award_task
			w.WriteUint16(0)         // auto_fight_result
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		case protocol.ActionIDSoulHuntStartChallenge:
			fights.Add(1)
			leftTimes--
			killStage1 = 65 // completes task 2 (40) & task 3 (60), not task 4 (80)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntSuccess}))

		case protocol.ActionIDSoulHuntTaskPanel:
			w := protocol.NewWriter()
			w.WriteUint8(protocol.SoulHuntSuccess)
			w.WriteUint16(1)
			w.WriteInt32(1)
			w.WriteInt32(killStage1)
			w.WriteUint16(uint16(len(taskClaimed)))
			for tid := range taskClaimed {
				w.WriteInt32(tid)
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		case protocol.ActionIDSoulHuntGetTaskAward:
			r := protocol.NewReader(pkt.Payload)
			tid, _ := r.ReadInt32()
			taskClaimed[tid] = true
			taskClaims.Add(1)
			// 领奖后化身升至 11 级并获得新潜能 3 点
			phantomLv = 11
			leftPotential += 3
			w := protocol.NewWriter()
			w.WriteUint8(protocol.SoulHuntSuccess)
			w.WriteInt32(phantomLv)
			w.WriteInt32(500)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		case protocol.ActionIDSoulHuntBlessMainPanel:
			w := protocol.NewWriter()
			w.WriteInt32(phantomLv) // now_level = 11
			w.WriteInt32(0)
			w.WriteInt32(500)
			w.WriteUint8(0) // is_active = false (未付费激活！)
			w.WriteInt32(15)
			w.WriteUint16(2)
			// tier 10: 101(free,已领), 102(free,未领->应领!), 103(paid,未领->严禁领!)
			w.WriteInt32(10)
			w.WriteUint16(3)
			w.WriteInt32(101); w.WriteInt32(2016); w.WriteInt32(5); w.WriteUint8(1); w.WriteUint8(1)
			w.WriteInt32(102); w.WriteInt32(2016); w.WriteInt32(5); w.WriteUint8(1); w.WriteUint8(0)
			w.WriteInt32(103); w.WriteInt32(2017); w.WriteInt32(10); w.WriteUint8(0); w.WriteUint8(0)
			// tier 15 (未达等级): 151(free,未领->跳过!)
			w.WriteInt32(15)
			w.WriteUint16(1)
			w.WriteInt32(151); w.WriteInt32(2016); w.WriteInt32(8); w.WriteUint8(1); w.WriteUint8(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))

		case protocol.ActionIDSoulHuntBlessGetAward:
			r := protocol.NewReader(pkt.Payload)
			lv, _ := r.ReadInt32()
			aid, _ := r.ReadInt32()
			if lv > phantomLv || aid == 103 || blessClaimed[aid] {
				paidCalls.Add(1)
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntBlessFailed}))
				return
			}
			blessClaimed[aid] = true
			blessClaims.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.SoulHuntBlessSuccess}))

		case 0x029D0004, 0x02A00001: // buy_challenge_times / bless active (严禁调用!)
			paidCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewSoulHuntRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError after free times exhausted, got %v", err)
	}
	if paidCalls.Load() != 0 {
		t.Fatalf("0-ingot redline violated: paidCalls=%d", paidCalls.Load())
	}
	if fights.Load() != 2 {
		t.Fatalf("expected 2 free fights, got %d", fights.Load())
	}
	if taskClaims.Load() != 2 { // task 2 (40) & task 3 (60)
		t.Fatalf("expected 2 task awards claimed (ids 2,3), got %d", taskClaims.Load())
	}
	if blessClaims.Load() != 1 || !blessClaimed[102] {
		t.Fatalf("expected exactly 1 free bless award (102) claimed, got %d", blessClaims.Load())
	}
	if skillLevels[8] != 1 {
		t.Fatalf("expected free 0-potential skill #8 unlocked, level=%d", skillLevels[8])
	}
	if leftPotential != 0 {
		t.Fatalf("expected all potential points spent via batch upgrades, left=%d batches=%d levels=%v",
			leftPotential, skillBatches.Load(), skillLevels)
	}
}
