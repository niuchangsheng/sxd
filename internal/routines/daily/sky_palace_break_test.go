package daily

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func encodeTestSkyPalacePanel(p *protocol.SkyPalacePanel) []byte {
	w := protocol.NewWriter()
	w.WriteInt16(p.Stage)
	w.WriteInt8(p.Level)
	w.WriteInt8(p.MaxLevel)
	w.WriteInt64(p.PracticExp)
	w.WriteInt64(p.MaxPracticExp)
	w.WriteInt32(p.Speed)
	w.WriteInt32(p.NextSpeed)
	w.WriteInt32(p.BreakTime)
	w.WriteInt32(p.BreakProb)
	w.WriteUint16(uint16(len(p.MedicineList)))
	for _, m := range p.MedicineList {
		w.WriteInt32(m.ItemID)
		w.WriteInt32(m.Num)
	}
	w.WriteInt32(p.Times)
	w.WriteInt32(p.MaxTimes)
	w.WriteInt32(p.CanCallBackTimes)
	w.WriteInt32(p.CallBackNeedIngot)
	w.WriteInt64(p.GrandTotalExp)
	w.WriteInt32(p.TranTimes)
	w.WriteInt32(p.MaxTranTimes)
	w.WriteInt32(p.SupplementTranTimes)
	w.WriteInt32(p.MaxSupplementTranTimes)
	w.WriteInt32(p.SupplementNeedIngot)
	w.WriteInt32(p.RecoverTime)
	w.WriteInt32(p.RecoverConsume)
	w.WriteInt32(p.NowConsume)
	w.WriteInt32(p.MedicineRate)
	w.WriteInt32(p.TranRate)
	w.WriteInt8(p.IsWeekendDiscount)
	w.WriteInt32(p.BenchmarkValue)
	w.WriteInt32(p.MindsetBonus)
	w.WriteInt64(p.MindsetBonusExp)
	w.WriteInt32(p.MindsetValue)
	w.WriteInt32(p.MindsetAwardTimes)
	w.WriteInt8(p.UseMedicineTimeLimit)
	return w.Bytes()
}

func encodeTestPlayerFunctions(ids ...int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(ids)))
	for _, id := range ids {
		w.WriteInt32(id)
		w.WriteUint8(1)
	}
	return w.Bytes()
}

func startSkyPalaceMockSession(
	t *testing.T,
	shanhaiOpen bool,
	handler func(*protocol.Packet) *protocol.Packet,
) (*client.RoleSession, func()) {
	t.Helper()
	openFlag := protocol.PlayerFunctionOpenFalse
	var funcPayload []byte
	if shanhaiOpen {
		openFlag = protocol.PlayerFunctionOpenTrue
		funcPayload = encodeTestPlayerFunctions(protocol.FunctionIDShanhaiWorld)
	} else {
		funcPayload = encodeTestPlayerFunctions()
	}
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s0-skypalace-test",
		RoleName:          "测试道友",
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
					if pkt.ActionID == protocol.ActionIDPlayerGetFunctions {
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, funcPayload))
						continue
					}
					if pkt.ActionID == protocol.ActionIDPlayerCheckFunctionOpen {
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{openFlag}))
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
	ctx, cancel := context.WithCancel(context.Background())
	if err := sess.Start(ctx); err != nil {
		cancel()
		t.Fatalf("start mock session: %v", err)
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

func runSkyPalaceWithProgress(t *testing.T, sess *client.RoleSession) (error, scheduler.RoutineProgress) {
	t.Helper()
	origDelay := skyPalaceStepDelay
	skyPalaceStepDelay = 0
	t.Cleanup(func() { skyPalaceStepDelay = origDelay })

	var (
		mu   sync.Mutex
		last scheduler.RoutineProgress
	)
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		mu.Lock()
		last = p
		mu.Unlock()
	})
	r := NewSkyPalaceBreakRoutine()
	err := r.Execute(ctx, sess, nil)
	mu.Lock()
	defer mu.Unlock()
	return err, last
}

func TestSkyPalaceBreak_NotOpen(t *testing.T) {
	var calledPanel atomic.Bool
	sess, cleanup := startSkyPalaceMockSession(t, false, func(pkt *protocol.Packet) *protocol.Packet {
		if pkt.ActionID == protocol.ActionIDSkyPalaceMainPanel {
			calledPanel.Store(true)
		}
		return nil
	})
	defer cleanup()

	err, prog := runSkyPalaceWithProgress(t, sess)
	if calledPanel.Load() {
		t.Fatalf("should not call 646/1 when ShanhaiWorld is not open")
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	if prog.StatusHint != scheduler.StatusNotOpen {
		t.Fatalf("expected StatusNotOpen, got %q", prog.StatusHint)
	}
}

func TestSkyPalaceBreak_RecoverCooldownSkipsBreakAndQuickRecovery(t *testing.T) {
	var breakCalled, forbiddenCalled atomic.Bool
	sess, cleanup := startSkyPalaceMockSession(t, true, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDSkyPalaceMainPanel:
			return protocol.NewPacket(pkt.ActionID, encodeTestSkyPalacePanel(&protocol.SkyPalacePanel{
				Stage:         14,
				Level:         1,
				MaxLevel:      14,
				PracticExp:    99999999,
				MaxPracticExp: 9763200,
				BreakProb:     55,
				RecoverTime:   1800,
				NowConsume:    500,
			}))
		case protocol.ActionIDSkyPalaceBreakThrough:
			breakCalled.Store(true)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		case protocol.ActionIDSkyPalaceClosePanel:
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		default:
			forbiddenCalled.Store(true)
			return nil
		}
	})
	defer cleanup()

	before := time.Now()
	err, _ := runSkyPalaceWithProgress(t, sess)
	if breakCalled.Load() || forbiddenCalled.Load() {
		t.Fatalf("must not break or call quick_recovery during cooldown: break=%v forbidden=%v",
			breakCalled.Load(), forbiddenCalled.Load())
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	gotDur := cd.Until.Sub(before)
	if gotDur < 1810*time.Second || gotDur > 1830*time.Second {
		t.Fatalf("expected ~1815s cooldown, got %v", gotDur)
	}
}

func TestSkyPalaceBreak_AtMaxLevelNeverCallsDujie(t *testing.T) {
	const actionBeginCrossing uint32 = 0x02860003
	var breakCalled, dujieCalled atomic.Bool
	sess, cleanup := startSkyPalaceMockSession(t, true, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDSkyPalaceMainPanel:
			return protocol.NewPacket(pkt.ActionID, encodeTestSkyPalacePanel(&protocol.SkyPalacePanel{
				Stage:         14,
				Level:         14,
				MaxLevel:      14,
				PracticExp:    99999999,
				MaxPracticExp: 9763200,
				BreakProb:     55,
				RecoverTime:   0,
				NowConsume:    500,
			}))
		case protocol.ActionIDSkyPalaceBreakThrough:
			breakCalled.Store(true)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		case actionBeginCrossing:
			dujieCalled.Store(true)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		case protocol.ActionIDSkyPalaceClosePanel:
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	err, prog := runSkyPalaceWithProgress(t, sess)
	if breakCalled.Load() || dujieCalled.Load() {
		t.Fatalf("must never break or dujie at stage cap: break=%v dujie=%v",
			breakCalled.Load(), dujieCalled.Load())
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	if prog.Summary == "" {
		t.Fatalf("expected non-empty summary for waiting dujie")
	}
}

func TestSkyPalaceBreak_MultiSuccessThenFailRespectsServerRecoverTime(t *testing.T) {
	var mu sync.Mutex
	cur := &protocol.SkyPalacePanel{
		Stage:         14,
		Level:         1,
		MaxLevel:      14,
		PracticExp:    50000000,
		MaxPracticExp: 9763200,
		BreakProb:     55,
		RecoverTime:   0,
		NowConsume:    200,
	}
	var breakCalls, closeCalls atomic.Int32

	sess, cleanup := startSkyPalaceMockSession(t, true, func(pkt *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch pkt.ActionID {
		case protocol.ActionIDSkyPalaceMainPanel:
			return protocol.NewPacket(pkt.ActionID, encodeTestSkyPalacePanel(cur))
		case protocol.ActionIDSkyPalaceBreakThrough:
			n := breakCalls.Add(1)
			if n <= 2 {
				cur.Level++
				cur.PracticExp -= cur.MaxPracticExp
				cur.NowConsume -= 18
				return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
			}
			// 第 3 次突破失败：服务端设置 7200s 冷却且成功率 +10%
			cur.RecoverTime = 7200
			cur.BreakProb = 65
			cur.NowConsume -= 9
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceBreakThroughFailed})
		case protocol.ActionIDSkyPalaceClosePanel:
			closeCalls.Add(1)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	before := time.Now()
	err, _ := runSkyPalaceWithProgress(t, sess)
	if got := breakCalls.Load(); got != 3 {
		t.Fatalf("expected 3 break calls (2 success + 1 fail), got %d", got)
	}
	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("expected 1 close_panel call, got %d", got)
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError after fail, got %v", err)
	}
	gotDur := cd.Until.Sub(before)
	if gotDur < 7210*time.Second || gotDur > 7230*time.Second {
		t.Fatalf("expected ~7215s server cooldown, got %v", gotDur)
	}
}

func TestSkyPalaceBreak_InsufficientConsumeMarksWaitingResource(t *testing.T) {
	var breakCalled atomic.Bool
	sess, cleanup := startSkyPalaceMockSession(t, true, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDSkyPalaceMainPanel:
			return protocol.NewPacket(pkt.ActionID, encodeTestSkyPalacePanel(&protocol.SkyPalacePanel{
				Stage:         14, // BreakConsume = 18
				Level:         2,
				MaxLevel:      14,
				PracticExp:    20000000,
				MaxPracticExp: 9763200,
				BreakProb:     55,
				RecoverTime:   0,
				NowConsume:    12, // 不足 18
			}))
		case protocol.ActionIDSkyPalaceBreakThrough:
			breakCalled.Store(true)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		case protocol.ActionIDSkyPalaceClosePanel:
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	err, prog := runSkyPalaceWithProgress(t, sess)
	if breakCalled.Load() {
		t.Fatalf("must not call 646/2 when 鸿蒙紫气 is insufficient")
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	if prog.StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource, got %q", prog.StatusHint)
	}
}

func TestSkyPalaceBreak_AccumulatingExpClampsBreakTime(t *testing.T) {
	var breakCalled atomic.Bool
	sess, cleanup := startSkyPalaceMockSession(t, true, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDSkyPalaceMainPanel:
			return protocol.NewPacket(pkt.ActionID, encodeTestSkyPalacePanel(&protocol.SkyPalacePanel{
				Stage:         1,
				Level:         1,
				MaxLevel:      4,
				PracticExp:    100000,
				MaxPracticExp: 5760000,
				BreakTime:     80000, // > 2h, should clamp to 2h
				BreakProb:     100,
				NowConsume:    500,
			}))
		case protocol.ActionIDSkyPalaceBreakThrough:
			breakCalled.Store(true)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		case protocol.ActionIDSkyPalaceClosePanel:
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	before := time.Now()
	err, _ := runSkyPalaceWithProgress(t, sess)
	if breakCalled.Load() {
		t.Fatalf("must not break when practic_exp < max_practic_exp")
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	gotDur := cd.Until.Sub(before)
	if gotDur < 119*time.Minute || gotDur > 121*time.Minute {
		t.Fatalf("expected clamped ~2h wait, got %v", gotDur)
	}
}

func TestSkyPalaceBreak_FailFallbackToStaticRecoverTime(t *testing.T) {
	var panelCalls atomic.Int32
	sess, cleanup := startSkyPalaceMockSession(t, true, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDSkyPalaceMainPanel:
			panelCalls.Add(1)
			return protocol.NewPacket(pkt.ActionID, encodeTestSkyPalacePanel(&protocol.SkyPalacePanel{
				Stage:         14, // BreakRecoverTime = 7200
				Level:         2,
				MaxLevel:      14,
				PracticExp:    20000000,
				MaxPracticExp: 9763200,
				BreakProb:     55,
				RecoverTime:   0, // 模拟刷新仍返回 0，应回退静态表 7200s
				NowConsume:    200,
			}))
		case protocol.ActionIDSkyPalaceBreakThrough:
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceBreakThroughFailed})
		case protocol.ActionIDSkyPalaceClosePanel:
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.SkyPalaceSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	before := time.Now()
	err, _ := runSkyPalaceWithProgress(t, sess)
	if got := panelCalls.Load(); got != 2 {
		t.Fatalf("expected 2 main_panel calls (initial + post-fail refresh), got %d", got)
	}
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError, got %v", err)
	}
	gotDur := cd.Until.Sub(before)
	if gotDur < 7210*time.Second || gotDur > 7230*time.Second {
		t.Fatalf("expected ~7215s static fallback cooldown, got %v", gotDur)
	}
}
