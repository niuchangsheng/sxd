package social

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

// shortenTowerRoomGaps 缩短步骤间隔与推送超时，避免单测等待。
func shortenTowerRoomGaps(t *testing.T) {
	t.Helper()
	oldStep, oldEnter, oldWar, oldNext, oldNow :=
		towerRoomStepGap, towerRoomEnterGap, towerRoomWarTimeout, towerRoomNextFloorTimeout, towerRoomNow
	towerRoomStepGap = 0
	towerRoomEnterGap = 0
	towerRoomWarTimeout = 2 * time.Second
	towerRoomNextFloorTimeout = 200 * time.Millisecond
	towerRoomNow = func() time.Time { return time.Date(2026, 12, 15, 20, 0, 0, 0, time.Local) }
	t.Cleanup(func() {
		towerRoomStepGap = oldStep
		towerRoomEnterGap = oldEnter
		towerRoomWarTimeout = oldWar
		towerRoomNextFloorTimeout = oldNext
		towerRoomNow = oldNow
	})
}

func buildMockTowerPanel(result uint8, score int32, rewardTimes, boxTimes int8) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(result)
	w.WriteInt32(score)
	w.WriteUint8(uint8(rewardTimes))
	w.WriteUint8(uint8(boxTimes))
	w.WriteUint16(0) // teams count = 0
	return w.Bytes()
}

func buildMockTowerCreate(result uint8, roomID int32, partnerRoleID uint16) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(result)
	w.WriteInt32(roomID)
	w.WriteUint8(1)      // status
	w.WriteUint16(1)     // 1 member
	w.WriteUint8(1)      // pos
	w.WriteInt32(100001) // player_id
	w.WriteString("测试角色")
	w.WriteString("s0")
	w.WriteString("verycd")
	w.WriteUint16(300) // level
	w.WriteUint16(100) // stamina
	w.WriteUint16(partnerRoleID)
	w.WriteUint8(0)
	w.WriteInt32(0)
	w.WriteUint8(0)
	return w.Bytes()
}

func buildMockTowerWarResult(winnerID int32, nextFloor uint8) []byte {
	buf := make([]byte, 9)
	binary.BigEndian.PutUint16(buf[0:2], 1)
	buf[2] = 3
	binary.BigEndian.PutUint32(buf[3:7], uint32(winnerID))
	buf[8] = nextFloor
	return buf
}

// 正常路径：1~10 层通关 -> quit_team -> 面板确认 10/10 熔断至次日 -> close_panel。
func TestTowerRoomRoutine_HappyPath_TenFloorsAndExhausted(t *testing.T) {
	shortenTowerRoomGaps(t)

	var openCalls, createCalls, enterCalls, challengeCalls, nextFloorCalls, quitCalls, closeCalls, helperCalls atomic.Int32
	var floor atomic.Int32
	const roomID int32 = 2001

	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagOpen}))
		case protocol.ActionIDTowerRoomOpen:
			n := openCalls.Add(1)
			if n == 1 {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 0, 0, 0)))
			} else {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 1000, 10, 10)))
			}
		case protocol.ActionIDTowerRoomCreate:
			createCalls.Add(1)
			floor.Store(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerCreate(4, roomID, 0x0326)))
		case protocol.ActionIDTowerRoomHelperRoles:
			helperCalls.Add(1)
		case protocol.ActionIDTowerRoomEnterTower:
			enterCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomStartChallenge:
			challengeCalls.Add(1)
			cur := floor.Load()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
			nextF := uint8(cur + 1)
			if cur >= 10 {
				nextF = 0
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTowerRoomBattleReport, buildMockTowerWarResult(roomID, nextF)))
		case protocol.ActionIDTowerRoomEnterNextFloor:
			nextFloorCalls.Add(1)
			nf := uint8(floor.Add(1))
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTowerRoomResultNotify, []byte{nf}))
		case protocol.ActionIDTowerRoomQuitTeam:
			quitCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomClose:
			closeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if createCalls.Load() != 1 || enterCalls.Load() != 1 || challengeCalls.Load() != 10 || nextFloorCalls.Load() != 9 {
		t.Fatalf("calls create=%d enter=%d challenge=%d next=%d, want 1/1/10/9",
			createCalls.Load(), enterCalls.Load(), challengeCalls.Load(), nextFloorCalls.Load())
	}
	if quitCalls.Load() != 1 || closeCalls.Load() != 1 || helperCalls.Load() != 0 {
		t.Fatalf("quit=%d close=%d helper=%d, want 1/1/0",
			quitCalls.Load(), closeCalls.Load(), helperCalls.Load())
	}
}

// 首轮 10 层后宝箱 7/10 未满，应自动开启第 2 轮直至 10/10 熔断。
func TestTowerRoomRoutine_MultiRunForBoxes(t *testing.T) {
	shortenTowerRoomGaps(t)

	var openCalls, createCalls, quitCalls atomic.Int32
	var floor atomic.Int32
	const roomID int32 = 3001

	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagOpen}))
		case protocol.ActionIDTowerRoomOpen:
			switch openCalls.Add(1) {
			case 1:
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 0, 0, 0)))
			case 2:
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 1000, 10, 7)))
			default:
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 1000, 10, 10)))
			}
		case protocol.ActionIDTowerRoomCreate:
			createCalls.Add(1)
			floor.Store(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerCreate(4, roomID, 0x0326)))
		case protocol.ActionIDTowerRoomEnterTower:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomStartChallenge:
			cur := floor.Load()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
			nextF := uint8(cur + 1)
			if cur >= 10 {
				nextF = 0
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTowerRoomBattleReport, buildMockTowerWarResult(roomID, nextF)))
		case protocol.ActionIDTowerRoomEnterNextFloor:
			nf := uint8(floor.Add(1))
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTowerRoomResultNotify, []byte{nf}))
		case protocol.ActionIDTowerRoomQuitTeam:
			quitCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomClose:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if createCalls.Load() != 2 || quitCalls.Load() != 2 {
		t.Fatalf("create=%d quit=%d, want 2/2", createCalls.Load(), quitCalls.Load())
	}
}

// 面板已显示 10/10 满额时，不得创建队伍，直接熔断并关闭面板。
func TestTowerRoomRoutine_AlreadyExhaustedSkips(t *testing.T) {
	shortenTowerRoomGaps(t)

	var createCalls, closeCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagOpen}))
		case protocol.ActionIDTowerRoomOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 1000, 10, 10)))
		case protocol.ActionIDTowerRoomCreate:
			createCalls.Add(1)
		case protocol.ActionIDTowerRoomClose:
			closeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if createCalls.Load() != 0 || closeCalls.Load() != 1 {
		t.Fatalf("create=%d close=%d, want 0/1", createCalls.Load(), closeCalls.Load())
	}
}

// 队长未选助战伙伴 (partner=0) 时自动选择最高等级助战伙伴；若首层战败 (winner=-1) 应主动 quit_team 并冷却 6 小时。
func TestTowerRoomRoutine_AutoChooseHelperAndFirstFloorLossCooldown(t *testing.T) {
	shortenTowerRoomGaps(t)

	var chosenID atomic.Int32
	var nextFloorCalls, quitCalls, closeCalls atomic.Int32
	const roomID int32 = 686

	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagOpen}))
		case protocol.ActionIDTowerRoomOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 0, 0, 0)))
		case protocol.ActionIDTowerRoomCreate:
			// partnerRoleID = 0 触发自动选助战伙伴
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerCreate(4, roomID, 0)))
		case protocol.ActionIDTowerRoomHelperRoles:
			w := protocol.NewWriter()
			w.WriteUint16(3)
			// 伙伴1: lvl 118 DEPLOY
			w.WriteInt32(884675)
			w.WriteUint16(337)
			w.WriteUint16(118)
			w.WriteUint8(protocol.TowerRoomRoleStatusDeploy)
			// 伙伴2: lvl 142 REPLACE
			w.WriteInt32(884210)
			w.WriteUint16(77)
			w.WriteUint16(142)
			w.WriteUint8(protocol.TowerRoomRoleStatusReplace)
			// 伙伴3: lvl 142 DEPLOY (同级优先 DEPLOY)
			w.WriteInt32(884192)
			w.WriteUint16(157)
			w.WriteUint16(142)
			w.WriteUint8(protocol.TowerRoomRoleStatusDeploy)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDTowerRoomChooseRole:
			if len(pkt.Payload) >= 4 {
				chosenID.Store(int32(binary.BigEndian.Uint32(pkt.Payload[0:4])))
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomEnterTower:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomStartChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
			// 首层战败: winner=-1, nextFloor=1
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTowerRoomBattleReport, buildMockTowerWarResult(-1, 1)))
		case protocol.ActionIDTowerRoomEnterNextFloor:
			nextFloorCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomQuitTeam:
			quitCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomClose:
			closeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("首层战败应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < towerRoomPowerCooldown-time.Minute || d > towerRoomPowerCooldown+time.Minute {
		t.Fatalf("cooldown = %v, want ~%v", d, towerRoomPowerCooldown)
	}
	if chosenID.Load() != 884192 {
		t.Fatalf("chosen helper = %d, want 884192 (最高等级且 DEPLOY)", chosenID.Load())
	}
	if nextFloorCalls.Load() != 0 {
		t.Fatalf("首层战败后不应调用 enter_next_floor, got %d", nextFloorCalls.Load())
	}
	if quitCalls.Load() != 1 || closeCalls.Load() != 1 {
		t.Fatalf("quit=%d close=%d, want 1/1", quitCalls.Load(), closeCalls.Load())
	}
}

// 残留卡房场景：首次 create_team 返回 5 (FAILED) -> 主动 quit_team 恢复 -> 重试 create_team 成功。
func TestTowerRoomRoutine_StuckRoomRecovery(t *testing.T) {
	shortenTowerRoomGaps(t)

	var createCalls, quitCalls atomic.Int32
	const roomID int32 = 8051

	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagOpen}))
		case protocol.ActionIDTowerRoomOpen:
			if createCalls.Load() >= 2 {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 1000, 10, 10)))
			} else {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 0, 0, 0)))
			}
		case protocol.ActionIDTowerRoomCreate:
			if createCalls.Add(1) == 1 {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomResultFailed, 0, 0, 0, 0}))
			} else {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerCreate(4, roomID, 0x0326)))
			}
		case protocol.ActionIDTowerRoomEnterTower:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomStartChallenge:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTowerRoomBattleReport, buildMockTowerWarResult(roomID, 0)))
		case protocol.ActionIDTowerRoomQuitTeam:
			quitCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomClose:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if createCalls.Load() != 2 || quitCalls.Load() != 2 {
		t.Fatalf("create=%d quit=%d, want 2/2 (卡房恢复+结束退队)", createCalls.Load(), quitCalls.Load())
	}
}

// 进入塔内失败时应主动 leave_team 并停止挑战。
func TestTowerRoomRoutine_EnterTowerFailureLeavesTeam(t *testing.T) {
	shortenTowerRoomGaps(t)

	var leaveCalls, challengeCalls, closeCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagOpen}))
		case protocol.ActionIDTowerRoomOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerPanel(4, 0, 0, 0)))
		case protocol.ActionIDTowerRoomCreate:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, buildMockTowerCreate(4, 2001, 0x0326)))
		case protocol.ActionIDTowerRoomEnterTower:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomResultFailed}))
		case protocol.ActionIDTowerRoomLeave:
			leaveCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		case protocol.ActionIDTowerRoomStartChallenge:
			challengeCalls.Add(1)
		case protocol.ActionIDTowerRoomClose:
			closeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{4}))
		}
	})
	defer sess.Close()

	if err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("err = %v", err)
	}
	if challengeCalls.Load() != 0 || leaveCalls.Load() != 1 || closeCalls.Load() != 1 {
		t.Fatalf("challenge=%d leave=%d close=%d, want 0/1/1",
			challengeCalls.Load(), leaveCalls.Load(), closeCalls.Load())
	}
}

// 341/0 返回 CLOSE(3) 时应按开放时段冷却至次日 14:00，不发面板与创建请求。
func TestTowerRoomRoutine_OpenFlagCloseCooldown(t *testing.T) {
	shortenTowerRoomGaps(t)
	towerRoomNow = func() time.Time { return time.Date(2026, 12, 14, 20, 0, 0, 0, time.Local) } // 周一 20:00

	var openCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDTowerRoomOpenFlag:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.TowerRoomFlagClose}))
		case protocol.ActionIDTowerRoomOpen:
			openCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("期望 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 17*time.Hour+59*time.Minute || d > 18*time.Hour+time.Minute {
		t.Fatalf("cooldown = %v, want ~18h (次日 14:00)", d)
	}
	if openCalls.Load() != 0 {
		t.Fatalf("未开放时不应发 open_panel, openCalls=%d", openCalls.Load())
	}
}

// 14:00 前不发任何协议包，直接冷却至当日 14:00。
func TestTowerRoomRoutine_BeforeOpenHourCooldown(t *testing.T) {
	shortenTowerRoomGaps(t)
	towerRoomNow = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local) }

	var anyCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID>>16 == uint32(protocol.ModuleTowerRoom) {
			anyCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewTowerRoomRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("期望 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 3*time.Hour+59*time.Minute || d > 4*time.Hour+time.Minute {
		t.Fatalf("cooldown = %v, want ~4h", d)
	}
	if anyCalls.Load() != 0 {
		t.Fatalf("14:00 前不应发送 341 请求, got %d", anyCalls.Load())
	}
}
