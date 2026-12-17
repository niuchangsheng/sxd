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

func buildEraDemonTowerPanel(nowStep, nowFinishLayer, nextLeftTime, tickets int32, layers [][2]int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(protocol.EraDemonTowerResultSuccess)
	w.WriteInt32(0)              // is_first
	w.WriteInt32(2)              // season
	w.WriteInt32(1800000)        // left_time
	w.WriteInt32(nowStep)        // now_step
	w.WriteInt32(nowFinishLayer) // now_finish_layer
	w.WriteInt32(32)             // now_total_round
	w.WriteInt32(nextLeftTime)   // next_layer_left_time
	w.WriteInt32(66)             // rank
	w.WriteUint16(0)             // step_list
	w.WriteUint16(uint16(len(layers)))
	for _, l := range layers {
		w.WriteInt32(l[0])
		w.WriteInt32(l[1])
	}
	w.WriteInt32(0)       // buy_ticket_num
	w.WriteInt32(tickets) // now_ticket_num
	w.WriteInt32(2803)    // race_step
	w.WriteInt32(0)       // ranks
	w.WriteInt32(4)       // extra[0]
	w.WriteInt32(200)     // extra[1]
	w.WriteInt32(0)       // extra[2]
	w.WriteInt32(1)       // extra[3]
	return w.Bytes()
}

func buildEraChallengeResp(result uint8, winnerID int32) []byte {
	if result != protocol.EraDemonTowerResultSuccess {
		return []byte{result, 0, 0, 0, 0}
	}
	buf := make([]byte, 10)
	buf[0] = result
	binary.BigEndian.PutUint16(buf[1:3], 1) // 1 battle
	buf[3] = 3
	binary.BigEndian.PutUint32(buf[4:8], uint32(winnerID))
	return buf
}

// 正常推图路径: 从 30 层继续推进 31、32，到 33 返回 LAYER_ERROR(5) 且无解锁倒计时 -> ErrAttemptsExhausted。
func TestEraDemonTowerRoutine_ClimbsUntilLayerCeiling(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	panelIdx := 0
	panels := [][]byte{
		buildEraDemonTowerPanel(2, 10, 0, 20, [][2]int32{{29, 4}, {30, 2}}),
		buildEraDemonTowerPanel(2, 11, 0, 22, [][2]int32{{29, 4}, {30, 2}, {31, 2}}),
		buildEraDemonTowerPanel(2, 12, 0, 24, [][2]int32{{29, 4}, {30, 2}, {31, 2}, {32, 5}}),
	}
	var challenged []int32

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDEraDemonTowerBaseInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{1}))
			return true
		case protocol.ActionIDEraDemonTowerPanel:
			mu.Lock()
			idx := panelIdx
			if idx >= len(panels) {
				idx = len(panels) - 1
			}
			panelIdx++
			p := panels[idx]
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, p))
			return true
		case protocol.ActionIDEraDemonTowerChallenge:
			layer, _ := protocol.NewReader(pkt.Payload).ReadInt32()
			mu.Lock()
			challenged = append(challenged, layer)
			mu.Unlock()
			if layer >= 33 {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultLayerError, 0)))
			} else {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultSuccess, 234797)))
			}
			return true
		}
		return false
	})

	err := dungeon.NewEraDemonTowerRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("到达顶层应返回 ErrAttemptsExhausted, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []int32{31, 32, 33}
	if len(challenged) != len(want) || challenged[0] != 31 || challenged[1] != 32 || challenged[2] != 33 {
		t.Fatalf("challenged = %v, want %v", challenged, want)
	}
}

// 面板 LayerList 为空且 Step=2 时，通过 886/6 确认从第 21 层开打，碰到 LAYER_ERROR 且 NextLayerLeftTime>0 时按倒计时冷却。
func TestEraDemonTowerRoutine_EmptyLayerListAndUnlockCountdown(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	var challenged []int32
	panelCalls := 0

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDEraDemonTowerBaseInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{1}))
			return true
		case protocol.ActionIDEraDemonTowerPanel:
			mu.Lock()
			panelCalls++
			n := panelCalls
			mu.Unlock()
			if n == 1 {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraDemonTowerPanel(2, 0, 1200, 0, nil)))
			} else {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraDemonTowerPanel(2, 1, 1200, 2, [][2]int32{{21, 3}})))
			}
			return true
		case protocol.ActionIDEraDemonTowerMonsterTeam:
			layer, _ := protocol.NewReader(pkt.Payload).ReadInt32()
			if layer == 21 {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0, 31}))
			} else {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EraDemonTowerResultLayerError, 0, 0, 0, 0}))
			}
			return true
		case protocol.ActionIDEraDemonTowerChallenge:
			layer, _ := protocol.NewReader(pkt.Payload).ReadInt32()
			mu.Lock()
			challenged = append(challenged, layer)
			mu.Unlock()
			if layer == 21 {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultSuccess, 234797)))
			} else {
				_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultLayerError, 0)))
			}
			return true
		}
		return false
	})

	err := dungeon.NewEraDemonTowerRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("等待新层解锁应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 19*time.Minute || d > 22*time.Minute {
		t.Fatalf("cooldown = %v, want ~20m15s", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(challenged) != 2 || challenged[0] != 21 || challenged[1] != 22 {
		t.Fatalf("challenged = %v, want [21 22]", challenged)
	}
}

// 战报败北 (result=0 但 winner=-1) 应触发重试并在超过上限后 6 小时冷却。
func TestEraDemonTowerRoutine_WarReportLossCoolsDown(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	attempts := 0

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDEraDemonTowerBaseInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{1}))
			return true
		case protocol.ActionIDEraDemonTowerPanel:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraDemonTowerPanel(2, 10, 0, 20, [][2]int32{{30, 2}})))
			return true
		case protocol.ActionIDEraDemonTowerChallenge:
			mu.Lock()
			attempts++
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultSuccess, -1)))
			return true
		}
		return false
	})

	err := dungeon.NewEraDemonTowerRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("连续战败应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour+59*time.Minute {
		t.Fatalf("cooldown = %v, want ~6h", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3 (1 次首战 + 2 次重试)", attempts)
	}
}

// 失败码分流: 结算中(3) / 挑战券不足(4) / 背包已满(6) / 未开赛(base=0)。
func TestEraDemonTowerRoutine_FailureCodes(t *testing.T) {
	cases := []struct {
		name      string
		baseOpen  byte
		chalCode  uint8
		wantErr   error
		wantCDMin time.Duration
	}{
		{name: "out_of_season", baseOpen: 0, wantCDMin: 5*time.Hour + 59*time.Minute},
		{name: "is_settling", baseOpen: 1, chalCode: protocol.EraDemonTowerResultIsSettling, wantCDMin: 59 * time.Minute},
		{name: "not_enough_ticket", baseOpen: 1, chalCode: protocol.EraDemonTowerResultNotEnoughTicket, wantErr: scheduler.ErrAttemptsExhausted},
		{name: "bag_full", baseOpen: 1, chalCode: protocol.EraDemonTowerResultItemPackFull, wantErr: scheduler.ErrBagFull},
		{name: "not_enough_ingot", baseOpen: 1, chalCode: protocol.EraDemonTowerResultNotEnoughIngot, wantErr: scheduler.ErrConditionNotMet},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sess, srvConn := createTestSession(t, 100)
			defer sess.Close()
			defer srvConn.Close()

			startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
				switch pkt.ActionID {
				case protocol.ActionIDEraDemonTowerBaseInfo:
					_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{tc.baseOpen}))
					return true
				case protocol.ActionIDEraDemonTowerPanel:
					_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraDemonTowerPanel(2, 10, 0, 20, [][2]int32{{30, 2}})))
					return true
				case protocol.ActionIDEraDemonTowerChallenge:
					_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(tc.chalCode, 0)))
					return true
				}
				return false
			})

			err := dungeon.NewEraDemonTowerRoutine().Execute(context.Background(), sess, nil)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			var cd *scheduler.CooldownError
			if !errors.As(err, &cd) {
				t.Fatalf("err = %v, want CooldownError", err)
			}
			if d := time.Until(cd.Until); d < tc.wantCDMin {
				t.Fatalf("cooldown = %v, want >= %v", d, tc.wantCDMin)
			}
		})
	}
}

// 实机复刻 (s0-niuchangsheng): 本阶已通关当日开放的 5 层 (21..25) 且 next_layer_left_time > 0，
// 挑战未解锁第 26 层返回 FAILED(1) 时应按解锁倒计时精准冷却，且只发起 1 次尝试不重复重试。
func TestEraDemonTowerRoutine_FailedResultWithUnlockCountdownWaitsForUnlock(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	attempts := 0

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDEraDemonTowerBaseInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{1}))
			return true
		case protocol.ActionIDEraDemonTowerPanel:
			layers := [][2]int32{{21, 2}, {22, 2}, {23, 2}, {24, 2}, {25, 3}}
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraDemonTowerPanel(2, 5, 3600, 60, layers)))
			return true
		case protocol.ActionIDEraDemonTowerChallenge:
			mu.Lock()
			attempts++
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultFailed, 0)))
			return true
		}
		return false
	})

	err := dungeon.NewEraDemonTowerRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("未解锁层返回 FAILED(1) 且有倒计时时应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 59*time.Minute || d > 62*time.Minute {
		t.Fatalf("cooldown = %v, want ~1h0m15s", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts != 1 {
		t.Fatalf("未解锁层只应尝试 1 次即按倒计时冷却, got %d", attempts)
	}
}

// 无解锁倒计时且挑战返回 FAILED(1) 时，经 886/6 探测确认目标层无效应直接熔断至次日。
func TestEraDemonTowerRoutine_FailedResultWithMonsterProbeLayerErrorExhausts(t *testing.T) {
	sess, srvConn := createTestSession(t, 100)
	defer sess.Close()
	defer srvConn.Close()

	var mu sync.Mutex
	attempts := 0
	probes := 0

	startMockDungeonServer(srvConn, func(pkt *protocol.Packet) bool {
		switch pkt.ActionID {
		case protocol.ActionIDEraDemonTowerBaseInfo:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{1}))
			return true
		case protocol.ActionIDEraDemonTowerPanel:
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraDemonTowerPanel(2, 20, 0, 60, [][2]int32{{40, 2}})))
			return true
		case protocol.ActionIDEraDemonTowerChallenge:
			mu.Lock()
			attempts++
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, buildEraChallengeResp(protocol.EraDemonTowerResultFailed, 0)))
			return true
		case protocol.ActionIDEraDemonTowerMonsterTeam:
			mu.Lock()
			probes++
			mu.Unlock()
			_ = protocol.WritePacket(srvConn, protocol.NewPacket(pkt.ActionID, []byte{protocol.EraDemonTowerResultLayerError, 0, 0, 0, 0}))
			return true
		}
		return false
	})

	err := dungeon.NewEraDemonTowerRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("886/6 确认顶层无效时应返回 ErrAttemptsExhausted, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts != 1 || probes != 1 {
		t.Fatalf("expected attempts=1 probes=1, got attempts=%d probes=%d", attempts, probes)
	}
}
