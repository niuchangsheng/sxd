package daily

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestFateHuntRoutine_AppointsUnlockedHunterAndExchanges(t *testing.T) {
	var appointCalls, exchangeCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDGameAssistantInfo:
			_ = protocol.WritePacket(conn, protocol.BuildGameAssistantInfoResultPacket([]protocol.DailyActivityTask{
				{TaskID: DailyTaskFreeFate, CurTimes: 0, MaxTimes: 1, PerActiveAdd: 5},
				{TaskID: DailyTaskBuyMingGongScrap, CurTimes: 0, MaxTimes: 1, PerActiveAdd: 5},
			}))
		case protocol.ActionIDFateGetNPC:
			_ = protocol.WritePacket(conn, protocol.BuildFateHunterPanelResultPacket(protocol.FateHunterPanel{
				FreeAppointTimes: 1,
				Hunters: []protocol.FateHunter{
					{NpcID: 4, Status: 0},
					{NpcID: 1, Status: 1},
				},
				Tail: 100,
			}))
		case protocol.ActionIDFateTempList:
			_ = protocol.WritePacket(conn, protocol.BuildFateTempListResultPacket(nil))
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
			npcID := pkt.Payload[0]
			code := protocol.FateHuntResultInvalidFateNPCID
			if npcID == 1 {
				code = protocol.FateHuntResultSuccess
			}
			_ = protocol.WritePacket(conn, protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
				Result: code,
				FateID: 8,
				NpcID:  npcID,
			}))
		case protocol.ActionIDFateMingGongInfo:
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongInfoResultPacket(protocol.MingGongInfo{
				MingGong:      10,
				Scrap:         2628,
				ExchangeTimes: 500,
			}))
		case protocol.ActionIDFateExchangeMingGongScrap:
			exchangeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongExchangeResultPacket(protocol.MingGongExchangeResult{
				Result: protocol.FateHuntResultSuccess,
				Scrap:  2629,
			}))
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("fate hunt: %v", err)
	}
	// 已激活的猎命师优先，因此应先尝试 npc 1 并立即成功，只调用一次。
	if got := appointCalls.Load(); got != 1 {
		t.Fatalf("appoint calls = %d, want 1", got)
	}
	if got := exchangeCalls.Load(); got != 1 {
		t.Fatalf("exchange calls = %d, want 1", got)
	}
}

func TestFateHuntRoutine_SkipsWhenTasksComplete(t *testing.T) {
	var appointCalls, exchangeCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDGameAssistantInfo:
			_ = protocol.WritePacket(conn, protocol.BuildGameAssistantInfoResultPacket([]protocol.DailyActivityTask{
				{TaskID: DailyTaskFreeFate, CurTimes: 1, MaxTimes: 1, PerActiveAdd: 5},
				{TaskID: DailyTaskBuyMingGongScrap, CurTimes: 1, MaxTimes: 1, PerActiveAdd: 5},
			}))
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
		case protocol.ActionIDFateExchangeMingGongScrap:
			exchangeCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("fate hunt: %v", err)
	}
	if appointCalls.Load() != 0 || exchangeCalls.Load() != 0 {
		t.Fatalf("expected no business calls, appoint=%d exchange=%d",
			appointCalls.Load(), exchangeCalls.Load())
	}
}

func TestFateHuntRoutine_StopsWhenNotEnoughCoin(t *testing.T) {
	var exchangeCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDGameAssistantInfo:
			_ = protocol.WritePacket(conn, protocol.BuildGameAssistantInfoResultPacket([]protocol.DailyActivityTask{
				{TaskID: DailyTaskBuyMingGongScrap, CurTimes: 0, MaxTimes: 1, PerActiveAdd: 5},
			}))
		case protocol.ActionIDFateMingGongInfo:
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongInfoResultPacket(protocol.MingGongInfo{
				ExchangeTimes: 10,
			}))
		case protocol.ActionIDFateExchangeMingGongScrap:
			exchangeCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongExchangeResultPacket(protocol.MingGongExchangeResult{
				Result: protocol.FateHuntResultNotEnoughCoin,
			}))
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("fate hunt: %v", err)
	}
	if got := exchangeCalls.Load(); got != 1 {
		t.Fatalf("exchange calls = %d, want 1", got)
	}
}

// fateHuntBaseMock 构造免费猎命任务面板与猎命师列表的公共 mock 分支。
func fateHuntBaseMock(conn net.Conn, pkt *protocol.Packet, tempFates []protocol.TempFate) bool {
	switch pkt.ActionID {
	case protocol.ActionIDGameAssistantInfo:
		_ = protocol.WritePacket(conn, protocol.BuildGameAssistantInfoResultPacket([]protocol.DailyActivityTask{
			{TaskID: DailyTaskFreeFate, CurTimes: 0, MaxTimes: 1, PerActiveAdd: 5},
		}))
	case protocol.ActionIDFateGetNPC:
		_ = protocol.WritePacket(conn, protocol.BuildFateHunterPanelResultPacket(protocol.FateHunterPanel{
			FreeAppointTimes: 1,
			Hunters:          []protocol.FateHunter{{NpcID: 1, Status: 1}},
			Tail:             100,
		}))
	case protocol.ActionIDFateTempList:
		_ = protocol.WritePacket(conn, protocol.BuildFateTempListResultPacket(tempFates))
	default:
		return false
	}
	return true
}

// TestFateHuntRoutine_PicksUpTempFateAfterSuccess 验证猎命成功后立即领取临时命格，
// 避免临时背包累积到 FULL_TEMP_BAG(13)。
func TestFateHuntRoutine_PicksUpTempFateAfterSuccess(t *testing.T) {
	var pickedID atomic.Int64
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if fateHuntBaseMock(conn, pkt, nil) {
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFateAppointNPC:
			_ = protocol.WritePacket(conn, protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
				Result: protocol.FateHuntResultSuccess, FateID: 8, NpcID: 1, TempFateID: 77,
			}))
		case protocol.ActionIDFatePickup:
			// 官方线格式: [Uint16 count][count × Int64][Uint32 PrevAct]。
			if len(pkt.Payload) >= 10 {
				if n := binary.BigEndian.Uint16(pkt.Payload[:2]); n > 0 {
					pickedID.Store(int64(binary.BigEndian.Uint64(pkt.Payload[2:10])))
				}
			}
			_ = protocol.WritePacket(conn, protocol.BuildFatePickupResultPacket(protocol.FatePickupResult{
				Result: protocol.FateHuntResultSuccess, ItemIDs: []int64{8801},
			}))
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("fate hunt: %v", err)
	}
	if got := pickedID.Load(); got != 77 {
		t.Fatalf("应领取临时命格 77, got %d", got)
	}
}

// TestFateHuntRoutine_ClearsFullTempBagThenRetries 验证 appoint 返回
// FULL_TEMP_BAG(13) 时先领取临时命格，再重试同一猎命师并成功。
func TestFateHuntRoutine_ClearsFullTempBagThenRetries(t *testing.T) {
	var mu sync.Mutex
	var sequence []string
	appointCalls := 0
	tempListCalls := 0
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		// 首次列表返回 1 个临时命格，领取并复核后应变为空。
		var tempFates []protocol.TempFate
		if pkt.ActionID == protocol.ActionIDFateTempList {
			tempListCalls++
			if tempListCalls == 1 {
				tempFates = []protocol.TempFate{{TempFateID: 55, FateID: 3}}
			}
		}
		if fateHuntBaseMock(conn, pkt, tempFates) {
			if pkt.ActionID == protocol.ActionIDFateTempList {
				mu.Lock()
				sequence = append(sequence, "temp_list")
				mu.Unlock()
			}
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFatePickup:
			mu.Lock()
			sequence = append(sequence, "pickup")
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.BuildFatePickupResultPacket(protocol.FatePickupResult{
				Result: protocol.FateHuntResultSuccess,
			}))
		case protocol.ActionIDFateAppointNPC:
			appointCalls++
			code := protocol.FateHuntResultFullTempBag
			tempID := int64(0)
			if appointCalls > 1 {
				code = protocol.FateHuntResultSuccess
				tempID = 99
			}
			_ = protocol.WritePacket(conn, protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
				Result: code, NpcID: 1, TempFateID: tempID,
			}))
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("fate hunt: %v", err)
	}
	if appointCalls != 2 {
		t.Fatalf("appoint calls = %d, want 2（13 后清理重试一次）", appointCalls)
	}
	mu.Lock()
	defer mu.Unlock()
	// 预期顺序：清理临时背包（列表+领取）→ appoint 13 → 再次清理 → appoint 成功 → 领取新临时命格
	if len(sequence) < 2 || sequence[0] != "temp_list" || sequence[1] != "pickup" {
		t.Fatalf("应先清理临时背包再猎命, 实际序列 %v", sequence)
	}
}

// TestFateHuntRoutine_TempBagBlockedByFatePackFull 验证命格背包已满时领取临时命格
// 返回 33，任务进入 2 小时冷却而不是继续空转。
func TestFateHuntRoutine_TempBagBlockedByFatePackFull(t *testing.T) {
	var appointCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if fateHuntBaseMock(conn, pkt, []protocol.TempFate{{TempFateID: 55, FateID: 3}}) {
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFatePickup:
			_ = protocol.WritePacket(conn, protocol.BuildFatePickupResultPacket(protocol.FatePickupResult{
				Result: protocol.FateHuntResultFatePackFull,
			}))
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewFateHuntRoutine().Execute(context.Background(), sess, nil)
	var cdErr *scheduler.CooldownError
	if !errors.As(err, &cdErr) {
		t.Fatalf("命格背包已满应返回冷却错误, got %v", err)
	}
	if appointCalls.Load() != 0 {
		t.Fatalf("临时命格无法领取时不应发起猎命, appoint calls = %d", appointCalls.Load())
	}
}

// TestFateHuntRoutine_TempPickupIneffectiveBacksOff 验证「领取回包 SUCCESS 但
// 临时背包条目原样保留」（命格背包无空位）时，任务不再继续猎命，而是明确
// 熔断并退避，避免每轮空发几十条领取请求。
func TestFateHuntRoutine_TempPickupIneffectiveBacksOff(t *testing.T) {
	var appointCalls, pickupCalls atomic.Int32
	tempFates := []protocol.TempFate{{TempFateID: 55, FateID: 3}, {TempFateID: 56, FateID: 4}}
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if fateHuntBaseMock(conn, pkt, tempFates) {
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFatePickup:
			pickupCalls.Add(1)
			// 服务端返回 SUCCESS，但命格背包无空位，实际上没有出库。
			_ = protocol.WritePacket(conn, protocol.BuildFatePickupResultPacket(protocol.FatePickupResult{
				Result: protocol.FateHuntResultSuccess,
			}))
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewFateHuntRoutine().Execute(context.Background(), sess, nil)
	var cdErr *scheduler.CooldownError
	if !errors.As(err, &cdErr) {
		t.Fatalf("临时命格无法出库时应返回冷却错误, got %v", err)
	}
	if appointCalls.Load() != 0 {
		t.Fatalf("无法清空临时背包时不应发起猎命, appoint calls = %d", appointCalls.Load())
	}
	if got := pickupCalls.Load(); got > 2 {
		t.Fatalf("应只尝试领取一轮（%d 个），实际 %d 次", len(tempFates), got)
	}
}

// TestFateHuntRoutine_PickupNoResponseContinuesWhenTempBagNotFull 验证 22/2 批量领取
// 无回包但临时背包未满 (<20) 时，不阻塞当日免费猎命。
func TestFateHuntRoutine_PickupNoResponseContinuesWhenTempBagNotFull(t *testing.T) {
	prev := fateHuntCallTimeout
	fateHuntCallTimeout = 80 * time.Millisecond
	t.Cleanup(func() {
		fateHuntCallTimeout = prev
		clearFatePickupDropMuted("role-daily-quest-test")
	})

	var appointCalls, pickupCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if fateHuntBaseMock(conn, pkt, []protocol.TempFate{{TempFateID: 55, FateID: 3}}) {
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFateMingGongInfo:
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongInfoResultPacket(protocol.MingGongInfo{}))
		case protocol.ActionIDFatePickup:
			pickupCalls.Add(1)
			// 模拟服务端静默丢弃 22/2，不回包。
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
				Result: protocol.FateHuntResultSuccess, FateID: 8, NpcID: 1, TempFateID: 77,
			}))
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("临时背包未满时不应因 22/2 无回包阻断免费猎命, got %v", err)
	}
	if got := appointCalls.Load(); got != 1 {
		t.Fatalf("应继续发起 1 次免费猎命, got %d", got)
	}
	if got := pickupCalls.Load(); got != 1 {
		t.Fatalf("本轮已确认 22/2 无回包，猎命成功后不应再次重复等待 22/2, got %d", got)
	}
}

// TestFateHuntRoutine_PickupNoResponseBacksOffWhenTempBagFull 验证临时背包已满 (20 格)
// 且 22/2 批量领取无回包时，应熔断退避 6 小时而不是继续无效猎命。
func TestFateHuntRoutine_PickupNoResponseBacksOffWhenTempBagFull(t *testing.T) {
	prev := fateHuntCallTimeout
	fateHuntCallTimeout = 80 * time.Millisecond
	t.Cleanup(func() {
		fateHuntCallTimeout = prev
		clearFatePickupDropMuted("role-daily-quest-test")
	})

	full := make([]protocol.TempFate, 20)
	for i := range full {
		full[i] = protocol.TempFate{TempFateID: int64(100 + i), FateID: 1}
	}
	var appointCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if fateHuntBaseMock(conn, pkt, full) {
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFateMingGongInfo:
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongInfoResultPacket(protocol.MingGongInfo{}))
		case protocol.ActionIDFatePickup:
			// 模拟静默无回包
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewFateHuntRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("临时背包满且领取无回包应返回 CooldownError, got %v", err)
	}
	if appointCalls.Load() != 0 {
		t.Fatalf("临时背包满时不应发起猎命, got %d", appointCalls.Load())
	}
}

// TestFateHuntRoutine_PickupDropMutedSkipsSecondRound22_2 验证 22/2 首次静默丢包后，
// 6 小时内同角色再次执行时跳过 22/2 避免再次超时，但未满 20 格时仍正常免费猎命。
func TestFateHuntRoutine_PickupDropMutedSkipsSecondRound22_2(t *testing.T) {
	prev := fateHuntCallTimeout
	fateHuntCallTimeout = 80 * time.Millisecond
	clearFatePickupDropMuted("role-daily-quest-test")
	t.Cleanup(func() {
		fateHuntCallTimeout = prev
		clearFatePickupDropMuted("role-daily-quest-test")
	})

	var pickupCalls, appointCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if fateHuntBaseMock(conn, pkt, []protocol.TempFate{{TempFateID: 55, FateID: 3}}) {
			return
		}
		switch pkt.ActionID {
		case protocol.ActionIDFateMingGongInfo:
			_ = protocol.WritePacket(conn, protocol.BuildFateMingGongInfoResultPacket(protocol.MingGongInfo{}))
		case protocol.ActionIDFatePickup:
			pickupCalls.Add(1)
			// 模拟服务端静默丢弃 22/2
		case protocol.ActionIDFateAppointNPC:
			appointCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildFateAppointResultPacket(protocol.AppointFateResult{
				Result: protocol.FateHuntResultSuccess, FateID: 8, NpcID: 1, TempFateID: 77,
			}))
		}
	})
	defer sess.Close()

	for round := 0; round < 2; round++ {
		if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
			t.Fatalf("round %d: unexpected error %v", round, err)
		}
	}
	if got := pickupCalls.Load(); got != 1 {
		t.Fatalf("22/2 首次无回包后应缓存静默 6 小时，两轮共应发包 1 次，实际 %d 次", got)
	}
	if got := appointCalls.Load(); got != 2 {
		t.Fatalf("临时背包未满时两轮均应正常执行免费猎命，实际 %d 次", got)
	}
}

// TestFateHuntRoutine_SkipsWhenFateFunctionClosed 验证猎命功能(24)未开放时跳过 22/0。
func TestFateHuntRoutine_SkipsWhenFateFunctionClosed(t *testing.T) {
	var npcCalls atomic.Int32
	sess := newDailyMockSessionWithFunctions(t, []int32{protocol.FunctionIDFaction}, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDGameAssistantInfo:
			_ = protocol.WritePacket(conn, protocol.BuildGameAssistantInfoResultPacket([]protocol.DailyActivityTask{
				{TaskID: DailyTaskFreeFate, CurTimes: 0, MaxTimes: 1, PerActiveAdd: 5},
			}))
		case protocol.ActionIDFateGetNPC:
			npcCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewFateHuntRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := npcCalls.Load(); got != 0 {
		t.Fatalf("猎命功能未开放时不得发送 22/0，实际发送 %d 次", got)
	}
}
