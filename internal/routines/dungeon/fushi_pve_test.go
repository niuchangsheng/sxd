package dungeon_test

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/dungeon"
	"sxd-pie-ng/internal/scheduler"
)

func buildFuShiPveInfoPayload(result uint8, floors []protocol.RuneStoneFloorInfo) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(result)
	if result != protocol.RuneStoneMissionResultSuccess {
		return w.Bytes()
	}
	w.WriteUint16(uint16(len(floors)))
	for _, f := range floors {
		w.WriteInt8(f.Floor)
		w.WriteUint8(f.ChallengeFlag)
		w.WriteUint8(f.IsTrunkCompleted)
		w.WriteInt8(f.BranchCompleteSeq)
	}
	return w.Bytes()
}

// buildFuShiFightResp 构造严格对齐 runeStoneWarResultSchema 的 324/2 回包（含战报胜负、next_waves、奖励与冷却时间戳）。
func buildFuShiFightResp(result uint8, winnerID int32, nextWaves int8, cdOverTS int32, withWar bool) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(result)
	if withWar {
		w.WriteUint16(1) // war_result count = 1
		w.WriteInt8(3)
		w.WriteInt32(winnerID)
		w.WriteUint16(0) // fighters array
		w.WriteUint16(0) // rounds array
		w.WriteInt16(1)
		w.WriteInt32(0)
		w.WriteInt32(0)
	} else {
		w.WriteUint16(0)
	}
	w.WriteInt8(nextWaves)
	w.WriteUint16(0) // awards
	w.WriteInt32(cdOverTS)
	return w.Bytes()
}

// 1. 全章已通关（对齐 qq s0 实机状态）-> 返回 ErrAttemptsExhausted，不发起 enter/fight。
func TestFuShiPveRoutine_AllClearedReturnsExhausted(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	floors := make([]protocol.RuneStoneFloorInfo, 0, 8)
	for f := int8(1); f <= 8; f++ {
		floors = append(floors, protocol.RuneStoneFloorInfo{
			Floor:             f,
			ChallengeFlag:     protocol.RuneStoneMissionFlagEnd,
			IsTrunkCompleted:  protocol.RuneStoneMissionYes,
			BranchCompleteSeq: 3,
		})
	}
	var entered, fought int
	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
			return true
		case protocol.ActionIDRuneStoneMissionGetInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiPveInfoPayload(protocol.RuneStoneMissionResultSuccess, floors)))
			return true
		case protocol.ActionIDRuneStoneMissionEnter:
			entered++
			return true
		case protocol.ActionIDRuneStoneMissionFight:
			fought++
			return true
		}
		return false
	})

	err := dungeon.NewFuShiPveRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("全通关应返回 ErrAttemptsExhausted, got %v", err)
	}
	if entered != 0 || fought != 0 {
		t.Fatalf("全通关不应发起 enter/fight, got entered=%d fought=%d", entered, fought)
	}
}

// 2. 正常推图路径：优先推进主线(2章主线=5)4波通关，再推进支线(1章支线3=4)4波通关，最终全章 END -> ErrAttemptsExhausted。
func TestFuShiPveRoutine_ClearsTrunkThenBranchToCompletion(t *testing.T) {
	dungeon.SetFuShiPveTimingForTest(time.Millisecond, time.Millisecond, time.Now)
	defer dungeon.ResetFuShiPveTimingForTest()

	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	floors := []protocol.RuneStoneFloorInfo{
		{Floor: 1, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionYes, BranchCompleteSeq: 2},
		{Floor: 2, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionNo, BranchCompleteSeq: 3},
	}
	var curMission int16
	var curWave int8
	var enterSeq []int16
	fightCalls := 0

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
			return true
		case protocol.ActionIDRuneStoneMissionGetInfo:
			mu.Lock()
			snap := append([]protocol.RuneStoneFloorInfo(nil), floors...)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiPveInfoPayload(protocol.RuneStoneMissionResultSuccess, snap)))
			return true
		case protocol.ActionIDRuneStoneMissionEnter:
			mid := int16(binary.BigEndian.Uint16(pkt.Payload[:2]))
			mu.Lock()
			curMission = mid
			curWave = 1
			enterSeq = append(enterSeq, mid)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.RuneStoneMissionResultSuccess}))
			return true
		case protocol.ActionIDRuneStoneMissionFight:
			mu.Lock()
			fightCalls++
			var nextW int8
			if curWave < 4 {
				curWave++
				nextW = curWave
			} else {
				nextW = 0
				switch curMission {
				case 5: // 第2章主线通关 -> 第2章全满 END
					floors[1].IsTrunkCompleted = protocol.RuneStoneMissionYes
					floors[1].ChallengeFlag = protocol.RuneStoneMissionFlagEnd
				case 4: // 第1章支线3通关 -> 第1章全满 END
					floors[0].BranchCompleteSeq = 3
					floors[0].ChallengeFlag = protocol.RuneStoneMissionFlagEnd
				}
			}
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiFightResp(protocol.RuneStoneMissionResultSuccess, 234797, nextW, 0, true)))
			return true
		}
		return false
	})

	err := dungeon.NewFuShiPveRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("打完全部章节应返回 ErrAttemptsExhausted, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(enterSeq) != 2 || enterSeq[0] != 5 || enterSeq[1] != 4 {
		t.Fatalf("enterSeq = %v, want [5, 4] (主线优先后支线)", enterSeq)
	}
	if fightCalls != 8 {
		t.Fatalf("fightCalls = %d, want 8 (2 missions * 4 waves)", fightCalls)
	}
}

// 3. 战败分流：第2章主线(5)第2波战败 -> 跳过第2章，继续推进第1章支线1(2)并通关 -> 剩余仅受阻关卡返回 6h 冷却。
func TestFuShiPveRoutine_SkipsDefeatedMissionAndContinuesOtherFloor(t *testing.T) {
	dungeon.SetFuShiPveTimingForTest(time.Millisecond, time.Millisecond, time.Now)
	defer dungeon.ResetFuShiPveTimingForTest()

	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	floors := []protocol.RuneStoneFloorInfo{
		{Floor: 1, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionYes, BranchCompleteSeq: 0},
		{Floor: 2, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionNo, BranchCompleteSeq: 0},
	}
	var curMission int16
	var curWave int8
	var enterSeq []int16

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
			return true
		case protocol.ActionIDRuneStoneMissionGetInfo:
			mu.Lock()
			snap := append([]protocol.RuneStoneFloorInfo(nil), floors...)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiPveInfoPayload(protocol.RuneStoneMissionResultSuccess, snap)))
			return true
		case protocol.ActionIDRuneStoneMissionEnter:
			mid := int16(binary.BigEndian.Uint16(pkt.Payload[:2]))
			mu.Lock()
			curMission = mid
			curWave = 1
			enterSeq = append(enterSeq, mid)
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.RuneStoneMissionResultSuccess}))
			return true
		case protocol.ActionIDRuneStoneMissionFight:
			mu.Lock()
			m, w := curMission, curWave
			if m == 5 && w == 2 {
				mu.Unlock()
				// 第2章主线第2波战败 (winnerID=-1)
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiFightResp(protocol.RuneStoneMissionResultSuccess, -1, 0, 0, true)))
				return true
			}
			var nextW int8
			if w < 4 {
				curWave++
				nextW = curWave
			} else {
				nextW = 0
				if m == 2 {
					floors[0].BranchCompleteSeq = 3
					floors[0].ChallengeFlag = protocol.RuneStoneMissionFlagEnd
				}
			}
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiFightResp(protocol.RuneStoneMissionResultSuccess, 234797, nextW, 0, true)))
			return true
		}
		return false
	})

	err := dungeon.NewFuShiPveRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("仅剩战败受阻关卡应返回 CooldownError, got %v", err)
	}
	if rem := time.Until(cd.Until); rem < 5*time.Hour {
		t.Fatalf("冷却时长过短: %v", rem)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(enterSeq) != 2 || enterSeq[0] != 5 || enterSeq[1] != 2 {
		t.Fatalf("enterSeq = %v, want [5, 2]", enterSeq)
	}
}

// 4. TIME_CD 处理：短冷却内联等待后重试同波胜利；长冷却直接返回 CooldownError。
func TestFuShiPveRoutine_TimeCDInlineRetryAndLongCooldown(t *testing.T) {
	now := time.Unix(1700000000, 0)
	dungeon.SetFuShiPveTimingForTest(time.Millisecond, time.Millisecond, func() time.Time { return now })
	defer dungeon.ResetFuShiPveTimingForTest()

	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	floors := []protocol.RuneStoneFloorInfo{
		{Floor: 1, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionNo, BranchCompleteSeq: 0},
	}
	var mu sync.Mutex
	fightIdx := 0

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
			return true
		case protocol.ActionIDRuneStoneMissionGetInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiPveInfoPayload(protocol.RuneStoneMissionResultSuccess, floors)))
			return true
		case protocol.ActionIDRuneStoneMissionEnter:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.RuneStoneMissionResultSuccess}))
			return true
		case protocol.ActionIDRuneStoneMissionFight:
			mu.Lock()
			fightIdx++
			idx := fightIdx
			mu.Unlock()
			switch idx {
			case 1:
				// 第 1 次触发短 TIME_CD（无未来时间戳 -> 使用 fallback 1ms 内联等待）
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiFightResp(protocol.RuneStoneMissionResultTimeCD, 0, 1, 0, false)))
			case 2:
				// 重试后第 1 波胜利，下一波为 2
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiFightResp(protocol.RuneStoneMissionResultSuccess, 234797, 2, 0, true)))
			default:
				// 第 2 波触发长 TIME_CD（120s 后截止 -> 返回 CooldownError）
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiFightResp(protocol.RuneStoneMissionResultTimeCD, 0, 2, int32(now.Unix()+120), false)))
			}
			return true
		}
		return false
	})

	err := dungeon.NewFuShiPveRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("长 TIME_CD 应返回 CooldownError, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if fightIdx != 3 {
		t.Fatalf("fightIdx = %d, want 3 (短CD重试成功+第2波长CD)", fightIdx)
	}
}

// 5. 功能未开启与失败码分流：0/69 返回未开放 -> 6h 冷却且不发 324/0。
func TestFuShiPveRoutine_FunctionNotOpenCooldown(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	called324 := false
	startMockDungeonServerWithFunctions(srvConn, nil, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDRuneStoneMissionGetInfo:
			called324 = true
			return true
		}
		return false
	})

	err := dungeon.NewFuShiPveRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("功能未开放应返回 CooldownError, got %v", err)
	}
	if called324 {
		t.Fatalf("功能未开放时不应发送 324/0 get_info")
	}
}

// 6. 进入关卡返回 PLAYER_LEVEL_LIMIT(10) -> 跳过该关并尝试下一章；全部受限时返回 CooldownError。
func TestFuShiPveRoutine_LevelLimitAndMissionLockSkip(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	floors := []protocol.RuneStoneFloorInfo{
		{Floor: 1, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionNo, BranchCompleteSeq: 0},
		{Floor: 2, ChallengeFlag: protocol.RuneStoneMissionFlagUnlock, IsTrunkCompleted: protocol.RuneStoneMissionNo, BranchCompleteSeq: 0},
	}
	var enterSeq []int16
	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
			return true
		case protocol.ActionIDRuneStoneMissionGetInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildFuShiPveInfoPayload(protocol.RuneStoneMissionResultSuccess, floors)))
			return true
		case protocol.ActionIDRuneStoneMissionEnter:
			mid := int16(binary.BigEndian.Uint16(pkt.Payload[:2]))
			enterSeq = append(enterSeq, mid)
			if mid == 1 {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.RuneStoneMissionResultPlayerLevelLimit}))
			} else {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.RuneStoneMissionResultMissionLock}))
			}
			return true
		}
		return false
	})

	err := dungeon.NewFuShiPveRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("等级/解锁限制应返回 CooldownError, got %v", err)
	}
	if len(enterSeq) != 2 || enterSeq[0] != 1 || enterSeq[1] != 5 {
		t.Fatalf("enterSeq = %v, want [1, 5]", enterSeq)
	}
}
