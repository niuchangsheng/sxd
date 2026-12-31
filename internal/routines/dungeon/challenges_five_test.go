package dungeon_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/dungeon"
	"sxd-pie-ng/internal/scheduler"
)

func buildFunctionEndPayload(entries []protocol.FunctionEndStatus) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(entries)))
	for _, e := range entries {
		w.WriteInt16(e.FunctionID)
		if e.Ended {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	return w.Bytes()
}

// 1. 缘劫之谷: 推进第 1 关 -> 第 2 关，随后连续 2 次挑战未提星 -> 6 小时冷却。
func TestLinkFatePveRoutine_ClearsAndStopsOnLoss(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	stars := map[int8]int8{}
	var fights []int8

	startMockDungeonServerWithFunctions(srvConn, []int32{protocol.FunctionIDLinkFatePve}, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDLinkFatePveGetInfo:
			mu.Lock()
			w := protocol.NewWriter()
			w.WriteUint16(uint16(len(stars)))
			for seq, st := range stars {
				w.WriteInt8(seq)
				w.WriteInt8(st)
			}
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDLinkFatePveGetInfo, w.Bytes()))
			return true
		case protocol.ActionIDLinkFatePveFight:
			seq := int8(pkt.Payload[0])
			mu.Lock()
			fights = append(fights, seq)
			switch seq {
			case 1:
				stars[1] = 3 // 首通 3 星
			case 2:
				stars[2] = 2 // 推进 2 星
			default:
				// 后续关卡（seq=3，或 seq=2 补星）战败不提星
			}
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDLinkFatePveFight, []byte{protocol.LinkFatePveSuccess}))
			return true
		}
		return false
	})

	r := dungeon.NewLinkFatePveRoutine()
	err := r.Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError after 2 losses, got: %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour || d > 7*time.Hour {
		t.Fatalf("expected ~6h cooldown, got %v", d)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(fights) != 4 || fights[0] != 1 || fights[1] != 2 || fights[2] != 3 || fights[3] != 2 {
		t.Fatalf("unexpected fight sequence: %v", fights)
	}
}

// 2. 禁地之争: 从普通第 50 关推进至隐藏第 10 关全通。
func TestForbiddenAreaRoutine_NormalToHiddenAndAllClear(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	seq := int8(50)
	hiddenSeq := int8(10)
	var fightCalls int

	startMockDungeonServerWithFunctions(srvConn, []int32{protocol.FunctionIDForbiddenArea}, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDForbiddenAreaInfo:
			mu.Lock()
			w := protocol.NewWriter()
			w.WriteInt8(seq)
			w.WriteInt16(100)
			w.WriteInt32(0)
			w.WriteInt8(hiddenSeq)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDForbiddenAreaInfo, w.Bytes()))
			return true
		case protocol.ActionIDForbiddenAreaFight:
			mu.Lock()
			fightCalls++
			if seq <= protocol.ForbiddenAreaNormalMaxSeq {
				seq = protocol.ForbiddenAreaNormalMaxSeq + 1
			} else if hiddenSeq <= protocol.ForbiddenAreaHiddenMaxSeq {
				hiddenSeq++
			}
			mu.Unlock()
			w := protocol.NewWriter()
			w.WriteUint8(protocol.ForbiddenAreaSuccess)
			w.WriteInt8(1)
			w.WriteInt16(50)
			w.WriteInt32(0)
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDForbiddenAreaFight, w.Bytes()))
			return true
		}
		return false
	})

	r := dungeon.NewForbiddenAreaRoutine()
	if err := r.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("expected nil on all-clear, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if fightCalls != 2 || seq != 51 || hiddenSeq != 11 {
		t.Fatalf("unexpected final state: fights=%d seq=%d hidden=%d", fightCalls, seq, hiddenSeq)
	}
}

// 3. 极限挑战: 正常激活攻击加成 -> 挑战 -> 领取普通宝箱；以及终结期领取终结宝箱。
func TestUnlimitChallengeRoutine_BuffsFightsAndClaimsAward(t *testing.T) {
	t.Run("NormalFlow", func(t *testing.T) {
		sess, srvConn := createTestSession(t, 100)
		defer sess.Close()
		defer srvConn.Close()

		var mu sync.Mutex
		state := uint8(protocol.UnlimitChallengeCanChallenge)
		curLevel := int16(1)
		star := int8(3)
		awardBox := int16(0)
		var activatedTypes []uint8
		var fightCount int
		var claimAwardCount int

		startMockDungeonServerWithFunctions(srvConn, []int32{protocol.FunctionIDUnlimitChallenge}, func(pkt *protocol.Packet) bool {
			switch pkt.ActionID {
			case protocol.ActionIDIsGameFunctionEnd:
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDIsGameFunctionEnd, buildFunctionEndPayload(nil)))
				return true
			case protocol.ActionIDUnlimitChallengeInfo:
				mu.Lock()
				w := protocol.NewWriter()
				w.WriteUint8(state)
				w.WriteInt16(curLevel)
				w.WriteUint16(3)
				w.WriteUint8(protocol.UnlimitChallengeAddHealth)
				w.WriteInt8(10)
				w.WriteInt8(2)
				w.WriteUint8(protocol.UnlimitChallengeAddAttack)
				w.WriteInt8(10)
				w.WriteInt8(3)
				w.WriteUint8(protocol.UnlimitChallengeAddDefense)
				w.WriteInt8(10)
				w.WriteInt8(2)
				w.WriteInt8(star)
				w.WriteInt32(0)
				w.WriteInt16(awardBox)
				w.WriteUint16(0)
				w.WriteInt32(12)
				w.WriteInt16(0)
				mu.Unlock()
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDUnlimitChallengeInfo, w.Bytes()))
				return true
			case protocol.ActionIDUnlimitChallengeActivateBuff:
				mu.Lock()
				typ := pkt.Payload[0]
				activatedTypes = append(activatedTypes, typ)
				star = 0
				mu.Unlock()
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDUnlimitChallengeActivateBuff, []byte{protocol.UnlimitChallengeSuccess, 0, 0}))
				return true
			case protocol.ActionIDUnlimitChallengeStart:
				mu.Lock()
				fightCount++
				curLevel++
				awardBox = 4
				state = protocol.UnlimitChallengeChallengeOver
				mu.Unlock()
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDUnlimitChallengeStart, []byte{protocol.UnlimitChallengeSuccess}))
				return true
			case protocol.ActionIDUnlimitChallengeGetAward:
				mu.Lock()
				claimAwardCount++
				awardBox = 0
				mu.Unlock()
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDUnlimitChallengeGetAward, []byte{protocol.UnlimitChallengeSuccess}))
				return true
			}
			return false
		})

		r := dungeon.NewUnlimitChallengeRoutine()
		if err := r.Execute(context.Background(), sess, nil); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}

		mu.Lock()
		defer mu.Unlock()
		if len(activatedTypes) != 1 || activatedTypes[0] != protocol.UnlimitChallengeAddAttack {
			t.Fatalf("expected ATTACK buff activated first, got %v", activatedTypes)
		}
		if fightCount != 1 || claimAwardCount != 1 {
			t.Fatalf("expected 1 fight & 1 award claim, got fights=%d claims=%d", fightCount, claimAwardCount)
		}
	})

	t.Run("EndedClaimsEndAward", func(t *testing.T) {
		sess, srvConn := createTestSession(t, 100)
		defer sess.Close()
		defer srvConn.Close()

		var endClaims atomic.Int32
		startMockDungeonServerWithFunctions(srvConn, []int32{protocol.FunctionIDUnlimitChallenge}, func(pkt *protocol.Packet) bool {
			switch pkt.ActionID {
			case protocol.ActionIDIsGameFunctionEnd:
				payload := buildFunctionEndPayload([]protocol.FunctionEndStatus{
					{FunctionID: int16(protocol.FunctionIDUnlimitChallenge), Ended: true},
				})
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDIsGameFunctionEnd, payload))
				return true
			case protocol.ActionIDUnlimitChallengeInfo:
				w := protocol.NewWriter()
				w.WriteUint8(protocol.UnlimitChallengeChallengeOver)
				w.WriteInt16(15)
				w.WriteUint16(0)
				w.WriteInt8(0)
				w.WriteInt32(0)
				w.WriteInt16(0)
				w.WriteUint16(0)
				w.WriteInt32(45)
				w.WriteInt16(3) // end_box_number = 3
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDUnlimitChallengeInfo, w.Bytes()))
				return true
			case protocol.ActionIDUnlimitChallengeGetEndAward:
				endClaims.Add(1)
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDUnlimitChallengeGetEndAward, []byte{protocol.UnlimitChallengeSuccess}))
				return true
			}
			return false
		})

		r := dungeon.NewUnlimitChallengeRoutine()
		if err := r.Execute(context.Background(), sess, nil); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
		if endClaims.Load() != 1 {
			t.Fatalf("expected 1 end award claim, got %d", endClaims.Load())
		}
	})
}

// 4. 轮回战场: 跨关推进至满级全通 (FULL_LEVEL=3)。
func TestCircleWarRoutine_AdvancesAcrossBarriersToFullLevel(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	level := int8(12)
	barrier := int8(9)
	var challenges int

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDCircleWarInfo:
			mu.Lock()
			w := protocol.NewWriter()
			w.WriteUint8(protocol.CircleWarSuccess)
			w.WriteInt8(level)
			w.WriteInt8(barrier)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDCircleWarInfo, w.Bytes()))
			return true
		case protocol.ActionIDCircleWarChallenge:
			mu.Lock()
			challenges++
			w := protocol.NewWriter()
			if barrier < 10 {
				barrier = 10
				w.WriteUint8(protocol.CircleWarSuccess)
			} else {
				w.WriteUint8(protocol.CircleWarFullLevel)
			}
			w.WriteInt8(level)
			w.WriteInt8(barrier)
			w.WriteInt16(10)
			w.WriteInt16(20)
			w.WriteInt16(30)
			w.WriteInt16(40)
			w.WriteInt16(5)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDCircleWarChallenge, w.Bytes()))
			return true
		}
		return false
	})

	r := dungeon.NewCircleWarRoutine()
	if err := r.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("expected nil on FULL_LEVEL, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if challenges != 2 {
		t.Fatalf("expected 2 challenges (barrier 9->10 + FULL_LEVEL), got %d", challenges)
	}
}

// 5. 神仙幻境: 串联 剧情动画 + NPC + 战斗 + 拾取道具 + 开宝箱 + 猜拳 + 投骰子 -> AllComplete。
func TestImmortalFantasyPveRoutine_DrivesVideoNpcItemBoxPssDiceFight(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	type stateStep struct {
		mission  int32
		stage    int8
		seq      int8
		needPSS  bool
		needDice bool
		allDone  bool
	}
	steps := []stateStep{
		{mission: 1, stage: 1, seq: 1},                  // NPC (StageVideoID=544)
		{mission: 1, stage: 2, seq: 1},                  // Monster (StageVideoID=550)
		{mission: 1, stage: 2, seq: 2},                  // Item
		{mission: 3, stage: 3, seq: 2},                  // Box
		{mission: 3, stage: 5, seq: 1, needPSS: true},   // Monster + PSS (StageExpID=2)
		{mission: 2, stage: 3, seq: 2, needDice: true},  // Monster + Dice (StageExpID=4)
		{mission: 6, stage: 5, seq: 1, allDone: true},   // AllComplete
	}

	var mu sync.Mutex
	idx := 0
	seen := map[uint32]int{}

	startMockDungeonServerWithFunctions(srvConn, []int32{protocol.FunctionIDImmortalFantasy}, func(pkt *protocol.Packet) bool {
		mu.Lock()
		seen[pkt.ActionID]++
		cur := steps[idx]
		mu.Unlock()

		switch pkt.ActionID {
		case protocol.ActionIDImmortalFantasyInfo:
			w := protocol.NewWriter()
			w.WriteInt32(cur.mission)
			w.WriteInt8(cur.stage)
			w.WriteInt8(1) // stage_video_flag (1 = need play)
			w.WriteInt8(cur.seq)
			w.WriteInt8(1) // pre_video_flag (1 = need play)
			w.WriteInt8(1) // post_video_flag (1 = need play)
			w.WriteInt32(100)
			w.WriteInt8(5) // remain_challenge_times
			if cur.needDice {
				w.WriteInt8(1)
			} else {
				w.WriteInt8(0)
			}
			if cur.needPSS {
				w.WriteInt8(1)
			} else {
				w.WriteInt8(0)
			}
			if cur.allDone {
				w.WriteInt8(1)
			} else {
				w.WriteInt8(0)
			}
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(protocol.ActionIDImmortalFantasyInfo, w.Bytes()))
			return true

		case protocol.ActionIDImmortalFantasyStageVideo,
			protocol.ActionIDImmortalFantasyPreVideo,
			protocol.ActionIDImmortalFantasyPostVideo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FantasySuccess}))
			return true

		case protocol.ActionIDImmortalFantasyTalkNPC,
			protocol.ActionIDImmortalFantasyPickUpItem,
			protocol.ActionIDImmortalFantasyOpenBox:
			mu.Lock()
			if idx < len(steps)-1 {
				idx++
			}
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FantasySuccess}))
			return true

		case protocol.ActionIDImmortalFantasyFight:
			mu.Lock()
			if idx < len(steps)-1 {
				idx++
			}
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FantasyChallengeable, protocol.FantasyStageClear}))
			return true

		case protocol.ActionIDImmortalFantasyPSS:
			mu.Lock()
			steps[idx].needPSS = false
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FantasySuccess, protocol.FantasyPlayer, 1}))
			return true

		case protocol.ActionIDImmortalFantasyThrowDice:
			mu.Lock()
			steps[idx].needDice = false
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.FantasySuccess, 6, 3}))
			return true
		}
		return false
	})

	r := dungeon.NewImmortalFantasyPveRoutine()
	if err := r.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("expected nil on AllComplete, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	for _, act := range []uint32{
		protocol.ActionIDImmortalFantasyStageVideo,
		protocol.ActionIDImmortalFantasyPreVideo,
		protocol.ActionIDImmortalFantasyTalkNPC,
		protocol.ActionIDImmortalFantasyPickUpItem,
		protocol.ActionIDImmortalFantasyOpenBox,
		protocol.ActionIDImmortalFantasyPSS,
		protocol.ActionIDImmortalFantasyThrowDice,
		protocol.ActionIDImmortalFantasyFight,
	} {
		if seen[act] == 0 {
			t.Fatalf("expected action 0x%08X to be called at least once, seen=%v", act, seen)
		}
	}
}
