package daily

import (
	"context"
	"encoding/hex"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}
	return b
}

func encodeMemoryZoneBackPanel(
	res uint8,
	partners []protocol.MemoryZonePartner,
	todayTimes, freeTimes, ingotTimes, costIngot int32,
) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(res)
	if res != protocol.MemoryZoneResultSuccess {
		return w.Bytes()
	}
	w.WriteUint16(uint16(len(partners)))
	for _, p := range partners {
		w.WriteInt32(p.RoleID)
		w.WriteInt32(p.HaveScrap)
		w.WriteInt32(p.NeedScrap)
	}
	w.WriteInt32(todayTimes)
	w.WriteInt32(freeTimes)
	w.WriteInt32(ingotTimes)
	w.WriteInt32(costIngot)
	return w.Bytes()
}

func encodeMemoryZoneMainPanel(res uint8, cats []protocol.MemoryZoneCategory, daoyuan int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(res)
	if res != protocol.MemoryZoneResultSuccess {
		return w.Bytes()
	}
	w.WriteUint16(uint16(len(cats)))
	for _, c := range cats {
		w.WriteInt32(c.Type)
		w.WriteInt32(c.HaveNum)
		w.WriteInt32(c.MaxNum)
		w.WriteInt32(c.GetAward)
	}
	w.WriteInt32(daoyuan)
	return w.Bytes()
}

func encodeMemoryZoneBacktrack(res uint8, awards []protocol.MemoryZoneAward, partners []protocol.MemoryZonePartner, today, cost int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(res)
	if res != protocol.MemoryZoneResultSuccess {
		return w.Bytes()
	}
	w.WriteUint16(uint16(len(awards)))
	for _, a := range awards {
		w.WriteInt32(a.ItemID)
		w.WriteInt32(a.ItemNum)
	}
	w.WriteUint16(uint16(len(partners)))
	for _, p := range partners {
		w.WriteInt32(p.RoleID)
		w.WriteInt32(p.HaveScrap)
		w.WriteInt32(p.NeedScrap)
	}
	w.WriteInt32(today)
	w.WriteInt32(cost)
	return w.Bytes()
}

// TestMemoryZoneRoutine_BacktracksEveryZoneOnce 对齐真实面板结构：
// 忆之境有三个分区（type=1 活动伙伴轮 / type=2 活动伙伴 / type=3 魔神伙伴），
// 每个分区各有独立的每日免费回溯次数。例程应对每个“有免费次数且存在未拥有
// 伙伴”的分区各回溯一次，然后进入次日冷却；不能只回溯第一个分区就结束。
func TestMemoryZoneRoutine_BacktracksEveryZoneOnce(t *testing.T) {
	mainPayload := encodeMemoryZoneMainPanel(protocol.MemoryZoneResultSuccess, []protocol.MemoryZoneCategory{
		{Type: 1, HaveNum: 0, MaxNum: 6, GetAward: 1},
		{Type: 2, HaveNum: 0, MaxNum: 5, GetAward: 1},
		{Type: 3, HaveNum: 0, MaxNum: 3, GetAward: 1},
	}, 200)
	backGolden := mustHex(t, "000003000001e6000001f4000001f4000001e70000000b000001f4000001e800000000000001f400000000000000010000000900000000")

	var mu sync.Mutex
	var zones []int32
	var roles []int32

	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
		case protocol.ActionIDMemoryZoneMainPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, mainPayload))
		case protocol.ActionIDMemoryZoneBackPanel:
			r := protocol.NewReader(pkt.Payload)
			zoneType, _ := r.ReadInt32()
			mu.Lock()
			zones = append(zones, zoneType)
			mu.Unlock()
			var body []byte
			switch zoneType {
			case 3:
				body = backGolden
			case 2:
				body = encodeMemoryZoneBackPanel(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZonePartner{{RoleID: 324, HaveScrap: 0, NeedScrap: 500}, {RoleID: 366, HaveScrap: 0, NeedScrap: 500}},
					0, 1, 9, 0)
			case 1:
				body = encodeMemoryZoneBackPanel(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZonePartner{{RoleID: 130, HaveScrap: 0, NeedScrap: 500}},
					0, 1, 9, 0)
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, body))
		case protocol.ActionIDMemoryZoneBacktrack:
			r := protocol.NewReader(pkt.Payload)
			roleID, _ := r.ReadInt32()
			mu.Lock()
			roles = append(roles, roleID)
			mu.Unlock()
			cost := int32(4)
			if roleID == 487 {
				cost = 20
			}
			body := encodeMemoryZoneBacktrack(protocol.MemoryZoneResultSuccess,
				[]protocol.MemoryZoneAward{{ItemID: 8273, ItemNum: 1}},
				[]protocol.MemoryZonePartner{{RoleID: roleID, HaveScrap: 1, NeedScrap: 500}},
				1, cost)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, body))
		}
	})
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 })
	defer sess.Close()

	err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("三个分区免费次数用尽后应返回 ErrAttemptsExhausted, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(roles) != 3 {
		t.Fatalf("应对三个分区各回溯一次, got %v", roles)
	}
	if roles[0] != 487 || roles[1] != 324 || roles[2] != 130 {
		t.Fatalf("回溯顺序应为魔神(487)→活动(324)→活动轮(130), got %v", roles)
	}
	if len(zones) != 3 || zones[0] != 3 || zones[1] != 2 || zones[2] != 1 {
		t.Fatalf("分区查询顺序应为 3→2→1, got %v", zones)
	}
}

// TestMemoryZoneRoutine_SkipsZoneWithAllOwnedPartners 验证某分区伙伴已全部
// 拥有时（活动伙伴已集齐），不会为其浪费回溯次数，只处理其余可用分区。
func TestMemoryZoneRoutine_SkipsZoneWithAllOwnedPartners(t *testing.T) {
	mainPayload := encodeMemoryZoneMainPanel(protocol.MemoryZoneResultSuccess, []protocol.MemoryZoneCategory{
		{Type: 1, HaveNum: 0, MaxNum: 6, GetAward: 0},
		{Type: 2, HaveNum: 0, MaxNum: 5, GetAward: 0},
		{Type: 3, HaveNum: 0, MaxNum: 3, GetAward: 0},
	}, 200)

	var roles []int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
		case protocol.ActionIDMemoryZoneMainPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, mainPayload))
		case protocol.ActionIDMemoryZoneBackPanel:
			r := protocol.NewReader(pkt.Payload)
			zoneType, _ := r.ReadInt32()
			var body []byte
			switch zoneType {
			case 3: // 魔神伙伴已全部拥有
				body = encodeMemoryZoneBackPanel(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZonePartner{{RoleID: 486, HaveScrap: 500, NeedScrap: 500}},
					0, 1, 9, 0)
			default:
				body = encodeMemoryZoneBackPanel(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZonePartner{{RoleID: int32(300 + zoneType), HaveScrap: 0, NeedScrap: 500}},
					0, 1, 9, 0)
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, body))
		case protocol.ActionIDMemoryZoneBacktrack:
			r := protocol.NewReader(pkt.Payload)
			roleID, _ := r.ReadInt32()
			roles = append(roles, roleID)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				encodeMemoryZoneBacktrack(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZoneAward{{ItemID: 8273, ItemNum: 1}},
					[]protocol.MemoryZonePartner{{RoleID: roleID, HaveScrap: 1, NeedScrap: 500}}, 1, 4)))
		}
	})
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 })
	defer sess.Close()

	err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("免费次数用尽后应返回 ErrAttemptsExhausted, got %v", err)
	}
	if len(roles) != 2 || roles[0] != 302 || roles[1] != 301 {
		t.Fatalf("已集齐分区不应回溯，仅处理 302/301, got %v", roles)
	}
}

func TestMemoryZoneRoutine_AlreadyUsedTodayOrCostsIngot(t *testing.T) {
	cases := []struct {
		name       string
		todayTimes int32
		freeTimes  int32
		costIngot  int32
	}{
		{name: "今日已回溯", todayTimes: 1, freeTimes: 1, costIngot: 0},
		{name: "需要消耗元宝", todayTimes: 0, freeTimes: 1, costIngot: 20},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var backtrackCalls atomic.Int32
			sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
				switch pkt.ActionID {
				case protocol.ActionIDPlayerCheckFunctionOpen:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
				case protocol.ActionIDMemoryZoneMainPanel:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, encodeMemoryZoneMainPanel(
						protocol.MemoryZoneResultSuccess,
						[]protocol.MemoryZoneCategory{{Type: 3, HaveNum: 1, MaxNum: 3, GetAward: 1}},
						200,
					)))
				case protocol.ActionIDMemoryZoneBackPanel:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, encodeMemoryZoneBackPanel(
						protocol.MemoryZoneResultSuccess,
						[]protocol.MemoryZonePartner{
							{RoleID: 486, HaveScrap: 500, NeedScrap: 500},
							{RoleID: 487, HaveScrap: 11, NeedScrap: 500},
						},
						tc.todayTimes, tc.freeTimes, 9, tc.costIngot,
					)))
				case protocol.ActionIDMemoryZoneBacktrack:
					backtrackCalls.Add(1)
				}
			})
			sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 }) // 回忆之境 open_level=405
			defer sess.Close()

			err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
			if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
				t.Fatalf("got %v, want ErrAttemptsExhausted", err)
			}
			if backtrackCalls.Load() != 0 {
				t.Fatalf("无免费次数或需消耗元宝时绝不能发送 526/4, calls = %d", backtrackCalls.Load())
			}
		})
	}
}

func TestMemoryZoneRoutine_AllPartnersOwned(t *testing.T) {
	var backtrackCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
		case protocol.ActionIDMemoryZoneMainPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, encodeMemoryZoneMainPanel(
				protocol.MemoryZoneResultSuccess,
				[]protocol.MemoryZoneCategory{
					{Type: 1, HaveNum: 6, MaxNum: 6, GetAward: 1},
					{Type: 2, HaveNum: 5, MaxNum: 5, GetAward: 1},
					{Type: 3, HaveNum: 3, MaxNum: 3, GetAward: 1},
				},
				200,
			)))
		case protocol.ActionIDMemoryZoneBacktrack:
			backtrackCalls.Add(1)
		}
	})
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 }) // 回忆之境 open_level=405
	defer sess.Close()

	err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("全部伙伴已拥有应返回 ErrConditionNotMet, got %v", err)
	}
	if backtrackCalls.Load() != 0 {
		t.Fatalf("不应发送回溯请求, calls = %d", backtrackCalls.Load())
	}
}

func TestMemoryZoneRoutine_FunctionNotOpen(t *testing.T) {
	var mainCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenFalse}))
		case protocol.ActionIDMemoryZoneMainPanel:
			mainCalls.Add(1)
		}
	})
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 }) // 回忆之境 open_level=405
	defer sess.Close()

	err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("功能未开放应返回 ErrConditionNotMet, got %v", err)
	}
	if mainCalls.Load() != 0 {
		t.Fatalf("功能未开放时不应发送 526/1, calls = %d", mainCalls.Load())
	}
}

func TestMemoryZoneRoutine_BacktrackResultCodes(t *testing.T) {
	cases := []struct {
		name  string
		code  uint8
		check func(error) bool
	}{
		{
			name:  "MAX_TIMES 熔断至次日",
			code:  protocol.MemoryZoneResultMaxTimes,
			check: func(err error) bool { return errors.Is(err, scheduler.ErrAttemptsExhausted) },
		},
		{
			name:  "NO_INGOT 停止不消耗元宝",
			code:  protocol.MemoryZoneResultNoIngot,
			check: func(err error) bool { return errors.Is(err, scheduler.ErrAttemptsExhausted) },
		},
		{
			name: "FAILED 进入冷却",
			code: protocol.MemoryZoneResultFailed,
			check: func(err error) bool {
				var cd *scheduler.CooldownError
				return errors.As(err, &cd)
			},
		},
		{
			name: "未知结果码进入冷却",
			code: 99,
			check: func(err error) bool {
				var cd *scheduler.CooldownError
				return errors.As(err, &cd)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
				switch pkt.ActionID {
				case protocol.ActionIDPlayerCheckFunctionOpen:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
				case protocol.ActionIDMemoryZoneMainPanel:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, encodeMemoryZoneMainPanel(
						protocol.MemoryZoneResultSuccess,
						[]protocol.MemoryZoneCategory{{Type: 3, HaveNum: 0, MaxNum: 3, GetAward: 0}},
						200,
					)))
				case protocol.ActionIDMemoryZoneBackPanel:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, encodeMemoryZoneBackPanel(
						protocol.MemoryZoneResultSuccess,
						[]protocol.MemoryZonePartner{
							{RoleID: 486, HaveScrap: 0, NeedScrap: 500},
							{RoleID: 487, HaveScrap: 0, NeedScrap: 500},
							{RoleID: 488, HaveScrap: 0, NeedScrap: 500},
						},
						0, 1, 9, 0,
					)))
				case protocol.ActionIDMemoryZoneBacktrack:
					_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{tc.code}))
				}
			})
			sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 }) // 回忆之境 open_level=405
			defer sess.Close()

			err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
			if err == nil || !tc.check(err) {
				t.Fatalf("result=%d got err=%v", tc.code, err)
			}
		})
	}
}

// TestMemoryZoneRoutine_SkipsWhenFunctionClosed 验证开放判据只看 0/69：
// 服务端返回 FALSE 时跳过；不再使用数据字典 functions.open_level（405）做
// 等级门槛（2026-12-03 探针：s1 123 级 0/69 返回 TRUE(119)，526/1 正常回包）。
func TestMemoryZoneRoutine_SkipsWhenFunctionClosed(t *testing.T) {
	var probes atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDPlayerCheckFunctionOpen {
			probes.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenFalse}))
		}
	})
	defer sess.Close()
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 123 })

	err := NewMemoryZoneRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("功能未开放应返回 ErrConditionNotMet, got %v", err)
	}
	if probes.Load() == 0 {
		t.Fatal("应通过 0/69 判断功能是否开放")
	}
}

// newDailyReconnectingMockSession 构造支持 EnsureFreshConnection 重建的会话：
// 每次 Dialer 调用建立一条全新 net.Pipe，handler 的 gen 从 1 开始递增，
// 用于模拟“老会话带参请求被静默丢弃 → 重建后重试成功”。
func newDailyReconnectingMockSession(
	t *testing.T,
	handler func(conn net.Conn, pkt *protocol.Packet, gen int),
) *client.RoleSession {
	t.Helper()
	var gen atomic.Int32
	var mu sync.Mutex
	var conns []net.Conn
	dial := func(context.Context, string, string) (net.Conn, error) {
		serverConn, clientConn := net.Pipe()
		curGen := int(gen.Add(1))
		mu.Lock()
		conns = append(conns, serverConn, clientConn)
		mu.Unlock()
		go func() {
			defer serverConn.Close()
			for {
				pkt, err := protocol.ReadPacket(serverConn)
				if err != nil {
					return
				}
				if pkt.ActionID == protocol.ActionIDPlayerGetFunctions {
					_ = protocol.WritePacket(serverConn, protocol.BuildPlayerFunctionsResultPacket(dailyAutomationFunctionIDs))
					continue
				}
				handler(serverConn, pkt, curGen)
			}
		}()
		return clientConn, nil
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "role-memory-zone-reconnect-test",
		RoleName:      "回忆之境重建测试",
		ServerAddr:    "mock-pipe",
		Dialer:        dial,
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		t.Fatalf("session not active: %s", sess.State())
	}
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 500 })
	return sess
}

// TestMemoryZoneRoutine_ReconnectsAfterBackPanelDrop 验证老会话上 526/2 带参
// 请求被静默丢弃时，例程会重建连接、重新拉主面板建立 PrevAct 链后重试，
// 而不是直接把当天回忆之境记成一次静默丢包并挂起 30 分钟。
func TestMemoryZoneRoutine_ReconnectsAfterBackPanelDrop(t *testing.T) {
	mainPayload := encodeMemoryZoneMainPanel(protocol.MemoryZoneResultSuccess, []protocol.MemoryZoneCategory{
		{Type: 3, HaveNum: 0, MaxNum: 3},
	}, 200)

	var backtracks atomic.Int32
	sess := newDailyReconnectingMockSession(t, func(conn net.Conn, pkt *protocol.Packet, gen int) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerCheckFunctionOpen:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.PlayerFunctionOpenTrue}))
		case protocol.ActionIDMemoryZoneMainPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, mainPayload))
		case protocol.ActionIDMemoryZoneBackPanel:
			if gen == 1 {
				// 模拟老会话：带参 526/2 被服务端静默丢弃。
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				encodeMemoryZoneBackPanel(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZonePartner{{RoleID: 486, HaveScrap: 0, NeedScrap: 500}},
					0, 1, 9, 0)))
		case protocol.ActionIDMemoryZoneBacktrack:
			backtracks.Add(1)
			r := protocol.NewReader(pkt.Payload)
			roleID, _ := r.ReadInt32()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				encodeMemoryZoneBacktrack(protocol.MemoryZoneResultSuccess,
					[]protocol.MemoryZoneAward{{ItemID: 8272, ItemNum: 1}},
					[]protocol.MemoryZonePartner{{RoleID: roleID, HaveScrap: 1, NeedScrap: 500}}, 1, 20)))
		}
	})
	defer sess.Close()

	ctx := kit.WithTimeoutOverride(context.Background(), 50*time.Millisecond)
	err := NewMemoryZoneRoutine().Execute(ctx, sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("重建后应完成一次免费回溯并熔断至次日, got %v", err)
	}
	if backtracks.Load() != 1 {
		t.Fatalf("重建后应回溯一次, got %d", backtracks.Load())
	}
}

// TestMemoryZoneRoutine_BacktrackTimeoutNeverAutoRetries 验证 526/4 回溯请求超时时
// 绝不自动重发：该接口首免次费 (20 元宝)，超时重发会导致第二次回溯扣元宝。
func TestMemoryZoneRoutine_BacktrackTimeoutNeverAutoRetries(t *testing.T) {
	mainPayload := encodeMemoryZoneMainPanel(protocol.MemoryZoneResultSuccess, []protocol.MemoryZoneCategory{
		{Type: 3, HaveNum: 1, MaxNum: 3, GetAward: 0},
	}, 0)
	backPayload := encodeMemoryZoneBackPanel(protocol.MemoryZoneResultSuccess, []protocol.MemoryZonePartner{
		{RoleID: 487, HaveScrap: 25, NeedScrap: 500},
	}, 0, 1, 0, 0)

	var backtrackCalls atomic.Int32
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPlayerGetFunctions:
				_ = protocol.WritePacket(c2, protocol.BuildPlayerFunctionsResultPacket([]int32{
					protocol.FunctionIDMemoryZone,
				}))
			case protocol.ActionIDMemoryZoneMainPanel:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, mainPayload))
			case protocol.ActionIDMemoryZoneBackPanel:
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, backPayload))
			case protocol.ActionIDMemoryZoneBacktrack:
				backtrackCalls.Add(1)
				// 模拟零点高峰响应延迟超时：不回包。
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-mz-no-retry",
		RoleName:   "回忆之境防重发",
		ServerAddr: "mock-pipe",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return c1, nil
		},
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	ctx := kit.WithTimeoutOverride(context.Background(), 80*time.Millisecond)
	err := NewMemoryZoneRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("回溯超时应返回 CooldownError, got %v", err)
	}
	if got := backtrackCalls.Load(); got != 1 {
		t.Fatalf("526/4 超时严禁自动重发（首免次费 20 元宝），实际发送 %d 次", got)
	}
}
