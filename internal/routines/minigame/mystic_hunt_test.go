package minigame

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

func TestPlanMysticGourds_ZeroWasteExactMatch(t *testing.T) {
	// 1. 优先消耗锻魂宝葫：need=16，有 4 锻魂 + 1 炼魄，应选 4×锻魂=16 保留炼魄
	p, ok := planMysticGourds(16, mysticGourdInventory{DuanHun: 4, LianPo: 1})
	if !ok || p.U4 != 4 || p.U8 != 0 || p.Sum != 16 || p.Overflow != 0 {
		t.Fatalf("expected exact 4xDuanHun=16, got %+v ok=%v", p, ok)
	}
	if p.nextItemID() != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("expected throw DuanHun first, got %d", p.nextItemID())
	}

	// 2. 零浪费原则：need=8，仅有 1 幽冥(12 > 8) 或 1 黄泉(30 > 8)，严禁捕获
	if p, ok := planMysticGourds(8, mysticGourdInventory{YouMing: 1}); ok {
		t.Fatalf("12 > 8 must be rejected (zero waste), got %+v", p)
	}
	if p, ok := planMysticGourds(8, mysticGourdInventory{HuangQuan: 1}); ok {
		t.Fatalf("30 > 8 must be rejected (zero waste), got %+v", p)
	}

	// 3. 零浪费原则：need=30 (3★)，有 4 锻魂 + 2 炼魄 + 1 幽冥 (只能凑 32 > 30)，无精确 30 组合应拒绝
	if p, ok := planMysticGourds(30, mysticGourdInventory{DuanHun: 4, LianPo: 2, YouMing: 1}); ok {
		t.Fatalf("32 > 30 must be rejected (zero waste), got %+v", p)
	}
	// 但拥有黄泉仙葫(30)时应精确匹配 1×黄泉=30
	p, ok = planMysticGourds(30, mysticGourdInventory{DuanHun: 4, LianPo: 2, HuangQuan: 1})
	if !ok || p.U4 != 0 || p.U8 != 0 || p.U30 != 1 || p.Sum != 30 {
		t.Fatalf("expected exact 1xHuangQuan=30, got %+v ok=%v", p, ok)
	}

	// 4. 零浪费原则：need=16 (2★)，仅有 1 炼魄(8) + 1 幽冥(12) -> 20 > 16，应拒绝
	if p, ok := planMysticGourds(16, mysticGourdInventory{LianPo: 1, YouMing: 1}); ok {
		t.Fatalf("20 > 16 must be rejected (zero waste), got %+v", p)
	}
	// 1 锻魂(4) + 1 幽冥(12) = 16 -> 精确匹配
	p, ok = planMysticGourds(16, mysticGourdInventory{DuanHun: 1, YouMing: 1})
	if !ok || p.U4 != 1 || p.U12 != 1 || p.Sum != 16 {
		t.Fatalf("expected exact 1xDuanHun+1xYouMing=16, got %+v ok=%v", p, ok)
	}

	// 5. 稀有魂灵 need=60：4 锻魂(16) + 1 炼魄(8) + 1 幽冥(12) + 1 黄泉(30) 只能凑 62/66 > 60，应拒绝
	if p, ok := planMysticGourds(60, mysticGourdInventory{DuanHun: 4, LianPo: 1, YouMing: 1, HuangQuan: 1}); ok {
		t.Fatalf("62 > 60 must be rejected (zero waste), got %+v", p)
	}
	// 4 锻魂(16) + 1 炼魄(8) + 3 幽冥(36) = 60 -> 精确匹配且先投锻魂
	p, ok = planMysticGourds(60, mysticGourdInventory{DuanHun: 4, LianPo: 1, YouMing: 3})
	if !ok || p.U4 != 4 || p.U8 != 1 || p.U12 != 3 || p.Sum != 60 {
		t.Fatalf("expected exact 4+1+3=60, got %+v ok=%v", p, ok)
	}
	if p.nextItemID() != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("expected DuanHun thrown first, got %d", p.nextItemID())
	}
}

func TestEvaluateMysticCandidates_PriorityOrder(t *testing.T) {
	souls := []protocol.MysticHuntSoul{
		{HuntSoulID: 1, SoulTypeID: 1, Fitness: 0, IsNew: 0},  // 已拥有 3★ (need 30)
		{HuntSoulID: 2, SoulTypeID: 18, Fitness: 0, IsNew: 1}, // 未拥有 2★ (need 16)
		{HuntSoulID: 3, SoulTypeID: 35, Fitness: 0, IsNew: 1}, // 未拥有 1★ (need 8)
		{HuntSoulID: 4, SoulTypeID: 1, Fitness: 0, IsNew: 1},  // 未拥有 3★ (need 30)
	}
	// 4 锻魂 + 2 炼魄：无法零浪费匹配 30，应跳过未拥有 3★，优先选未拥有 2★ (id=2)
	inv := mysticGourdInventory{DuanHun: 4, LianPo: 2}
	cands := evaluateMysticCandidates(souls, inv)
	target, ok := pickNextMysticTarget(cands)
	if !ok || target.Soul.HuntSoulID != 2 {
		t.Fatalf("expected unowned 2★ soul (id=2), got %+v ok=%v", target, ok)
	}

	// 拥有黄泉仙葫(30)：应优先选未拥有 3★ (id=4)
	inv2 := mysticGourdInventory{DuanHun: 4, HuangQuan: 1}
	cands2 := evaluateMysticCandidates(souls, inv2)
	target2, ok := pickNextMysticTarget(cands2)
	if !ok || target2.Soul.HuntSoulID != 4 {
		t.Fatalf("expected unowned 3★ soul (id=4), got %+v ok=%v", target2, ok)
	}
}

func startMysticMockSession(t *testing.T, handler func(*protocol.Packet) *protocol.Packet) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s0-mystic-test",
		RoleName:          "测试猎手",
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
					if resp := handler(pkt); resp != nil {
						_ = protocol.WritePacket(c2, resp)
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

func TestMysticHuntRoutine_SkipsOvershootAndUsesZanLiNeverCallsExit(t *testing.T) {
	origDelay := mysticHuntThrowDelay
	mysticHuntThrowDelay = 0
	t.Cleanup(func() { mysticHuntThrowDelay = origDelay })

	var capCalls, exitCalls atomic.Int32
	sess, cleanup := startMysticMockSession(t, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDMysticHuntEntranceOpen:
			return protocol.BuildMysticHuntEntranceResultPacket(1)
		case protocol.ActionIDMysticHuntEnter:
			return protocol.BuildMysticHuntEnterPanelPacket(&protocol.MysticHuntEnterPanel{
				Result: protocol.MysticHuntResultSuccess,
				Souls: []protocol.MysticHuntSoul{
					{HuntSoulID: 1, SoulTypeID: 1, Fitness: 0, IsNew: 1},  // 3★ need 30
					{HuntSoulID: 2, SoulTypeID: 35, Fitness: 0, IsNew: 0}, // 1★ need 8
				},
				Calabashes: []protocol.MysticHuntCalabash{
					{ItemID: protocol.ItemIDMysticGourdYouMing, ItemNum: 3}, // 12/24/36，对 8 和 30 均会溢出浪费
				},
			})
		case protocol.ActionIDMysticHuntCaptureSoul:
			capCalls.Add(1)
			return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{Result: protocol.MysticHuntResultSuccess})
		case protocol.ActionIDMysticHuntExit:
			exitCalls.Add(1)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.MysticHuntResultSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	r := NewMysticHuntRoutine()
	if err := r.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if capCalls.Load() != 0 {
		t.Fatalf("must not trigger capture when all combinations overshoot, got %d calls", capCalls.Load())
	}
	if exitCalls.Load() != 0 {
		t.Fatalf("must use ZanLi (never call 762/3 exit_hunt), got %d exit calls", exitCalls.Load())
	}
}

func TestMysticHuntRoutine_CapturesPriorityAndSavesGourdsOnCrit(t *testing.T) {
	origDelay := mysticHuntThrowDelay
	mysticHuntThrowDelay = 0
	t.Cleanup(func() { mysticHuntThrowDelay = origDelay })

	var mu sync.Mutex
	souls := []protocol.MysticHuntSoul{
		{HuntSoulID: 10, SoulTypeID: 35, Fitness: 0, IsNew: 0}, // 1★ need 8 (已拥有)
		{HuntSoulID: 20, SoulTypeID: 18, Fitness: 0, IsNew: 1}, // 2★ need 16 (未拥有 -> 第一优先级)
	}
	gourds := map[int32]int32{
		protocol.ItemIDMysticGourdDuanHun: 4,
		protocol.ItemIDMysticGourdLianPo:  1,
	}
	type throwRec struct{ soulID, itemID int32 }
	var throws []throwRec
	var exitCalls atomic.Int32

	sess, cleanup := startMysticMockSession(t, func(pkt *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch pkt.ActionID {
		case protocol.ActionIDMysticHuntEntranceOpen:
			return protocol.BuildMysticHuntEntranceResultPacket(1)
		case protocol.ActionIDMysticHuntEnter:
			cal := make([]protocol.MysticHuntCalabash, 0, len(gourds))
			for id, n := range gourds {
				cal = append(cal, protocol.MysticHuntCalabash{ItemID: id, ItemNum: n})
			}
			cpSouls := append([]protocol.MysticHuntSoul(nil), souls...)
			return protocol.BuildMysticHuntEnterPanelPacket(&protocol.MysticHuntEnterPanel{
				Result:     protocol.MysticHuntResultSuccess,
				Souls:      cpSouls,
				Calabashes: cal,
			})
		case protocol.ActionIDMysticHuntCaptureSoul:
			r := protocol.NewReader(pkt.Payload)
			hid, _ := r.ReadInt32()
			iid, _ := r.ReadInt32()
			throws = append(throws, throwRec{hid, iid})
			gourds[iid]--
			if hid == 20 {
				next := make([]protocol.MysticHuntSoul, 0, len(souls))
				for _, s := range souls {
					if s.HuntSoulID != 20 {
						next = append(next, s)
					}
				}
				souls = next
				return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{
					Result:     protocol.MysticHuntResultSuccess,
					StateID:    protocol.MysticCaptureStateFullCapture,
					AddFitness: 16,
					HuntSoulID: 20,
					SoulTypeID: 18,
					MySoulID:   9001,
					IsNew:      1,
				})
			}
			for idx := range souls {
				if souls[idx].HuntSoulID == hid {
					souls[idx].Fitness += 4
					if souls[idx].Fitness >= 8 {
						souls = append(souls[:idx], souls[idx+1:]...)
						return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{
							Result:     protocol.MysticHuntResultSuccess,
							StateID:    protocol.MysticCaptureStateNormalCapture,
							AddFitness: 4,
							HuntSoulID: hid,
							SoulTypeID: 35,
							MySoulID:   9002,
						})
					}
					return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{
						Result:     protocol.MysticHuntResultSuccess,
						StateID:    protocol.MysticCaptureStateNormalPending,
						AddFitness: 4,
						HuntSoulID: hid,
						SoulTypeID: 35,
					})
				}
			}
			return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{Result: protocol.MysticHuntResultWrongHuntSoulID})
		case protocol.ActionIDMysticHuntExit:
			exitCalls.Add(1)
			return protocol.NewPacket(pkt.ActionID, []byte{protocol.MysticHuntResultSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	r := NewMysticHuntRoutine()
	if err := r.Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(throws) != 3 {
		t.Fatalf("expected 3 throws total, got %d: %+v", len(throws), throws)
	}
	if throws[0].soulID != 20 || throws[0].itemID != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("first throw should target unowned 2★(20) with DuanHun, got %+v", throws[0])
	}
	if gourds[protocol.ItemIDMysticGourdLianPo] != 1 {
		t.Fatalf("LianPo gourd should be preserved, got %d", gourds[protocol.ItemIDMysticGourdLianPo])
	}
	if exitCalls.Load() != 0 {
		t.Fatalf("must never call 762/3 exit_hunt")
	}
}

func TestMysticHuntRoutine_MaxSoulsStopsCleanly(t *testing.T) {
	origDelay := mysticHuntThrowDelay
	mysticHuntThrowDelay = 0
	t.Cleanup(func() { mysticHuntThrowDelay = origDelay })

	sess, cleanup := startMysticMockSession(t, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDMysticHuntEntranceOpen:
			return protocol.BuildMysticHuntEntranceResultPacket(1)
		case protocol.ActionIDMysticHuntEnter:
			return protocol.BuildMysticHuntEnterPanelPacket(&protocol.MysticHuntEnterPanel{
				Result: protocol.MysticHuntResultSuccess,
				Souls:  []protocol.MysticHuntSoul{{HuntSoulID: 1, SoulTypeID: 35, Fitness: 0}},
				Calabashes: []protocol.MysticHuntCalabash{
					{ItemID: protocol.ItemIDMysticGourdDuanHun, ItemNum: 2},
				},
			})
		case protocol.ActionIDMysticHuntCaptureSoul:
			return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{
				Result: protocol.MysticHuntResultMaxSouls,
			})
		default:
			return nil
		}
	})
	defer cleanup()

	var last scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		last = p
	})
	err := NewMysticHuntRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError on MAX_SOULS, got %v", err)
	}
	if last.StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource, got %q", last.StatusHint)
	}
}
