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

func TestPlanMysticGourds_Strategy(t *testing.T) {
	// 1. 优先消耗锻魂宝葫：need=16，有 4 锻魂 + 1 炼魄，应选 4×锻魂 保留炼魄
	p, ok := planMysticGourds(16, mysticGourdInventory{DuanHun: 4, LianPo: 1})
	if !ok || p.U4 != 4 || p.U8 != 0 || p.Sum != 16 {
		t.Fatalf("expected 4xDuanHun, got %+v ok=%v", p, ok)
	}
	if p.nextItemID() != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("expected throw DuanHun first, got %d", p.nextItemID())
	}

	// 2. 捕获度不足时返回 false，绝不触发捕获
	if _, ok := planMysticGourds(30, mysticGourdInventory{DuanHun: 4, LianPo: 1}); ok {
		t.Fatalf("total=24 < 30 must not be capturable")
	}

	// 3. 3★(need=30)，拥有 4 锻魂 + 2 炼魄 + 1 幽冥 + 1 黄泉：应优先耗锻魂+炼魄 (4*4+2*8=32)，保留幽冥和黄泉
	p, ok = planMysticGourds(30, mysticGourdInventory{DuanHun: 4, LianPo: 2, YouMing: 1, HuangQuan: 1})
	if !ok || p.U4 != 4 || p.U8 != 2 || p.U12 != 0 || p.U30 != 0 {
		t.Fatalf("expected 4xDuanHun + 2xLianPo to preserve YouMing/HuangQuan, got %+v ok=%v", p, ok)
	}

	// 4. 最小覆盖检查：need=30，只有 4 锻魂 + 1 黄泉，应直接选 1×黄泉，不能多余搭配锻魂
	p, ok = planMysticGourds(30, mysticGourdInventory{DuanHun: 4, HuangQuan: 1})
	if !ok || p.U4 != 0 || p.U30 != 1 || p.Sum != 30 {
		t.Fatalf("expected minimal cover 1xHuangQuan only, got %+v ok=%v", p, ok)
	}

	// 5. 稀有魂灵 need=60，有 4 锻魂 + 1 炼魄 + 1 幽冥 + 1 黄泉 (total=66)：最小覆盖应为 3 锻魂 + 1 炼魄 + 1 幽冥 + 1 黄泉 = 62，且先投锻魂
	p, ok = planMysticGourds(60, mysticGourdInventory{DuanHun: 4, LianPo: 1, YouMing: 1, HuangQuan: 1})
	if !ok || p.U4 != 3 || p.U8 != 1 || p.U12 != 1 || p.U30 != 1 || p.Sum != 62 {
		t.Fatalf("expected 3+1+1+1=62 for rare 60, got %+v ok=%v", p, ok)
	}
	if p.nextItemID() != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("expected DuanHun thrown first for crit savings, got %d", p.nextItemID())
	}
}

func TestEvaluateMysticCandidates_PriorityOrder(t *testing.T) {
	// soul 1 = 3★(30), soul 18 = 2★(16), soul 35 = 1★(8)
	souls := []protocol.MysticHuntSoul{
		{HuntSoulID: 1, SoulTypeID: 1, Fitness: 0, IsNew: 0},  // 已拥有 3★ (need 30)
		{HuntSoulID: 2, SoulTypeID: 18, Fitness: 0, IsNew: 1}, // 未拥有 2★ (need 16)
		{HuntSoulID: 3, SoulTypeID: 35, Fitness: 0, IsNew: 1}, // 未拥有 1★ (need 8)
		{HuntSoulID: 4, SoulTypeID: 1, Fitness: 0, IsNew: 1},  // 未拥有 3★ (need 30)
	}
	// 总捕获度 24：未拥有 3★(30) 捕不到，应跳过它，优先选未拥有 2★(16) 而非未拥有 1★(8) 或已拥有 3★
	inv := mysticGourdInventory{DuanHun: 4, LianPo: 1}
	cands := evaluateMysticCandidates(souls, inv)
	target, ok := pickNextMysticTarget(cands)
	if !ok || target.Soul.HuntSoulID != 2 {
		t.Fatalf("expected unowned 2★ soul (id=2), got %+v ok=%v", target, ok)
	}

	// 总捕获度 32：应优先选未拥有 3★ (id=4)
	inv2 := mysticGourdInventory{DuanHun: 4, LianPo: 2}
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

func TestMysticHuntRoutine_SkipsWhenInsufficientGourds(t *testing.T) {
	origDelay := mysticHuntThrowDelay
	mysticHuntThrowDelay = 0
	t.Cleanup(func() { mysticHuntThrowDelay = origDelay })

	var capCalls atomic.Int32
	sess, cleanup := startMysticMockSession(t, func(pkt *protocol.Packet) *protocol.Packet {
		switch pkt.ActionID {
		case protocol.ActionIDMysticHuntEntranceOpen:
			return protocol.BuildMysticHuntEntranceResultPacket(1)
		case protocol.ActionIDMysticHuntEnter:
			return protocol.BuildMysticHuntEnterPanelPacket(&protocol.MysticHuntEnterPanel{
				Result: protocol.MysticHuntResultSuccess,
				Souls: []protocol.MysticHuntSoul{
					{HuntSoulID: 1, SoulTypeID: 1, Fitness: 0, IsNew: 1}, // 3★ need 30
				},
				Calabashes: []protocol.MysticHuntCalabash{
					{ItemID: protocol.ItemIDMysticGourdDuanHun, ItemNum: 4}, // 16
					{ItemID: protocol.ItemIDMysticGourdLianPo, ItemNum: 1},  // 8 -> total 24 < 30
				},
			})
		case protocol.ActionIDMysticHuntCaptureSoul:
			capCalls.Add(1)
			return protocol.BuildMysticHuntCaptureResultPacket(&protocol.MysticHuntCaptureResult{Result: protocol.MysticHuntResultSuccess})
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
		t.Fatalf("must not trigger capture when total gourds (24) < soul need (30), got %d calls", capCalls.Load())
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
			// 第 1 次对未拥有 2★(id=20) 投锻魂宝葫直接触发直满捕获！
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
			// 1★(id=10) 正常每次 +4，2 枚锻魂捕获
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
	// 期望：第 1 枚投给 20 (直满省下 3 枚锻魂)，第 2、3 枚投给 10，全程只用锻魂宝葫 (剩余 1 锻魂 + 1 炼魄)
	if len(throws) != 3 {
		t.Fatalf("expected 3 throws total, got %d: %+v", len(throws), throws)
	}
	if throws[0].soulID != 20 || throws[0].itemID != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("first throw should target unowned 2★(20) with DuanHun, got %+v", throws[0])
	}
	if throws[1].soulID != 10 || throws[2].soulID != 10 || throws[1].itemID != protocol.ItemIDMysticGourdDuanHun {
		t.Fatalf("subsequent throws should target 1★(10) with DuanHun, got %+v", throws[1:])
	}
	if gourds[protocol.ItemIDMysticGourdLianPo] != 1 {
		t.Fatalf("LianPo gourd should be preserved, got %d", gourds[protocol.ItemIDMysticGourdLianPo])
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
