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
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func humanWorldPracticePayload(res uint8, state int32) []byte {
	w := protocol.NewWriter().WriteUint8(res)
	w.WriteInt32(0).WriteInt32(0).WriteInt32(0).WriteInt32(state).WriteInt32(0).WriteInt32(0).WriteInt32(0)
	return w.Bytes()
}

func TestThreeWorldRoutine_IdleCallsStart(t *testing.T) {
	var startCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess, protocol.ThreeWorldIdle, 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldPractice:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, humanWorldPracticePayload(0, 4)))
		case protocol.ActionIDHumanWorldStart:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess}))
		}
	})
	defer sess.Close()

	if err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("three world: %v", err)
	}
	if startCalls.Load() != 1 {
		t.Fatalf("空闲时应开始修炼, start calls = %d", startCalls.Load())
	}
}

func TestThreeWorldRoutine_CompleteCallsStop(t *testing.T) {
	var stopCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess, protocol.ThreeWorldComplete, 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldPractice:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, humanWorldPracticePayload(0, 6)))
		case protocol.ActionIDHumanWorldStop:
			stopCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess}))
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("今日完成应冷却至次日, got %v", err)
	}
	if stopCalls.Load() != 0 {
		t.Fatalf("COMPLETE 表示今日修炼已完成，绝不应调用 stop_practice(531/14), stop calls = %d", stopCalls.Load())
	}
}

func TestThreeWorldRoutine_WaitsUntilServerOpenTime(t *testing.T) {
	openAt := time.Now().Add(3 * 24 * time.Hour).Truncate(time.Second)
	var startCalls, infoCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			// status=7(WAIT), field_id=7, next_time=<开放时间戳>, next_refine=0
			w := protocol.NewWriter().WriteUint8(protocol.ThreeWorldSuccess).WriteUint8(protocol.ThreeWorldWait)
			w.WriteInt32(7).
				WriteInt32(int32(openAt.Unix())).
				WriteInt32(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDHumanWorldPractice:
			infoCalls.Add(1)
		case protocol.ActionIDHumanWorldStart:
			startCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("等待期应返回 CooldownError, got %v", err)
	}
	if delta := cd.Until.Sub(openAt); delta < -time.Second || delta > time.Second {
		t.Fatalf("应唤醒于服务端开放时间 %v, got %v", openAt, cd.Until)
	}
	if startCalls.Load() != 0 || infoCalls.Load() != 0 {
		t.Fatalf("等待期不应请求 531 面板/开始, info=%d start=%d", infoCalls.Load(), startCalls.Load())
	}
}

func TestThreeWorldWaitUntil_DoesNotMisclassifyFieldID7AsWait(t *testing.T) {
	now := time.Now()
	futureTS := int32(now.Add(10 * 24 * time.Hour).Unix())
	// 关键回归：s0 线上返回 result=0, status=4(IDLE), field_id=7, next_time=赛季重置时间。
	// 旧实现误把 field_id==7 当作 WAIT==7 导致休眠数周！
	stIdleField7 := protocol.ThreeWorldStatus{
		State: protocol.ThreeWorldSuccess,
		Sub:   protocol.ThreeWorldIdle,
		V1:    7,
		V2:    futureTS,
		V3:    0,
	}
	if _, ok := threeWorldWaitUntil(&stIdleField7, now); ok {
		t.Fatalf("status=IDLE + field_id=7 绝不应误判为 WAIT 等待期")
	}

	cases := []struct {
		name string
		st   protocol.ThreeWorldStatus
		ok   bool
	}{
		{name: "等待期未来时间", st: protocol.ThreeWorldStatus{State: 0, Sub: protocol.ThreeWorldWait, V1: 7, V2: int32(now.Add(2 * time.Hour).Unix())}, ok: true},
		{name: "非等待状态", st: protocol.ThreeWorldStatus{State: 0, Sub: protocol.ThreeWorldIdle, V1: 7, V2: int32(now.Add(2 * time.Hour).Unix())}, ok: false},
		{name: "时间戳已过", st: protocol.ThreeWorldStatus{State: 0, Sub: protocol.ThreeWorldWait, V1: 7, V2: int32(now.Add(-time.Hour).Unix())}, ok: false},
		{name: "时间戳过远", st: protocol.ThreeWorldStatus{State: 0, Sub: protocol.ThreeWorldWait, V1: 7, V2: int32(now.Add(60 * 24 * time.Hour).Unix())}, ok: false},
		{name: "无时间戳", st: protocol.ThreeWorldStatus{State: 0, Sub: protocol.ThreeWorldWait, V1: 7, V2: 0}, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ok := threeWorldWaitUntil(&tc.st, now)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
		})
	}
}

func TestThreeWorldRoutine_CrossServerAutoPriorityAndFallback(t *testing.T) {
	var (
		mu             sync.Mutex
		savedTriple    [3]int32
		autoEnterCalls []int32
		startCalls     int
		stopCalls      int
	)

	// 构造带路由拨号的双服桩：main-server 响应 529/1 + 529/2 + 531/12；tw-server 响应 529/3 + 531/27 + 531/28 + 531/30 + 531/13 + 531/14。
	dialer := func(_ context.Context, _, addr string) (net.Conn, error) {
		c1, c2 := net.Pipe()
		go func() {
			defer c2.Close()
			for {
				pkt, err := protocol.ReadPacket(c2)
				if err != nil {
					return
				}
				if addr == "tw.mock:8301" {
					switch pkt.ActionID {
					case protocol.ActionIDThreeWorldLogin:
						resp := protocol.NewWriter().WriteUint8(protocol.ThreeWorldSuccess).
							WriteInt32(1).WriteInt32(int32(time.Now().Unix())).WriteInt32(0).WriteInt32(0).Bytes()
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, resp))
					case protocol.ActionIDHumanWorldAutoPracticePanel:
						// 模拟当前已解锁 4 座城镇（112 幽竹林 SUM=4，109 九龙坡 SUM=4，107 星月坡 SUM=3，114 水云涧 SUM=2），
						// 未解锁 131 囚灵塔 SUM=10；服务端旧优先级仅为 [114, 0, 0]。
						w := protocol.NewWriter().WriteUint8(protocol.HumanWorldSuccess).WriteUint16(5)
						w.WriteInt32(114).WriteInt32(1).WriteInt32(1)
						w.WriteInt32(107).WriteInt32(0).WriteInt32(1)
						w.WriteInt32(109).WriteInt32(0).WriteInt32(1)
						w.WriteInt32(112).WriteInt32(0).WriteInt32(1)
						w.WriteInt32(131).WriteInt32(0).WriteInt32(0)
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
					case protocol.ActionIDHumanWorldSetAutoPractice:
						r := protocol.NewReader(pkt.Payload)
						cnt, _ := r.ReadUint16()
						mu.Lock()
						for i := 0; i < int(cnt); i++ {
							seq, _ := r.ReadInt32()
							tid, _ := r.ReadInt32()
							if seq >= 1 && seq <= 3 {
								savedTriple[seq-1] = tid
							}
						}
						mu.Unlock()
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.HumanWorldSuccess}))
					case protocol.ActionIDHumanWorldStop:
						mu.Lock()
						stopCalls++
						mu.Unlock()
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.HumanWorldSuccess}))
					case protocol.ActionIDHumanWorldAutoPractice:
						r := protocol.NewReader(pkt.Payload)
						tid, _ := r.ReadInt32()
						mu.Lock()
						autoEnterCalls = append(autoEnterCalls, tid)
						mu.Unlock()
						// 模拟 Top1(112) 满房，Top2(109) 进房成功！
						if tid == 112 {
							_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.HumanWorldRoomFull}))
						} else {
							_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.HumanWorldSuccess}))
						}
					case protocol.ActionIDHumanWorldStart:
						mu.Lock()
						startCalls++
						mu.Unlock()
						_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, []byte{protocol.HumanWorldSuccess}))
					}
					continue
				}

				// 主服处理器
				switch pkt.ActionID {
				case protocol.ActionIDPlayerGetFunctions:
					w := protocol.NewWriter().WriteUint16(1).WriteInt32(protocol.FunctionIDThreeWorld).WriteInt32(1)
					_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
				case protocol.ActionIDThreeWorldStatus:
					// status=IDLE(4), field_id=7 -> 应自动更新 3 优先级、112 满房后顺延 109 进房并开始修炼！
					w := protocol.NewWriter().WriteUint8(protocol.ThreeWorldSuccess).WriteUint8(protocol.ThreeWorldIdle)
					w.WriteInt32(7).WriteInt32(int32(time.Now().Add(7 * 24 * time.Hour).Unix())).WriteInt32(0)
					_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
				case protocol.ActionIDThreeWorldGetLoginInfo:
					w := protocol.NewWriter().WriteUint8(protocol.ThreeWorldSuccess).
						WriteString("tw.mock").WriteString("8301").
						WriteString("tw_s7").WriteString("n7").
						WriteInt32(int32(time.Now().Unix())).WriteString("secret")
					_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
				case protocol.ActionIDHumanWorldPractice:
					_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, humanWorldPracticePayload(0, 0)))
				}
			}
		}()
		return c1, nil
	}

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:             "s0-tw-test",
		ServerAddr:         "main.mock:8200",
		PlayerID:           1001,
		Dialer:             dialer,
		Authenticator:      func(*client.RoleSession) error { return nil },
		HeartbeatInterval:  -1,
		StaleProbeInterval: -1,
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start mock session: %v", err)
	}
	defer sess.Close()
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		t.Fatalf("session state = %v, want StateActive", sess.State())
	}

	rt := NewThreeWorldRoutineWithConfig(config.ThreeWorldConfig{
		AutoPriorityMode: config.ThreeWorldModeMaxElements,
	})
	err := rt.Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if err != nil && !errors.As(err, &cd) {
		t.Fatalf("execute three world: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	// 期望按五行总数和 + 容量选出 [112(SUM=4,cap=150), 109(SUM=4,cap=90), 107(SUM=3)]
	if savedTriple != [3]int32{112, 109, 107} {
		t.Fatalf("savedTriple = %v, want [112 109 107]", savedTriple)
	}
	if stopCalls != 0 {
		t.Fatalf("stopCalls = %d, want 0", stopCalls)
	}
	if len(autoEnterCalls) != 2 || autoEnterCalls[0] != 112 || autoEnterCalls[1] != 109 {
		t.Fatalf("autoEnterCalls = %v, want [112 109]", autoEnterCalls)
	}
	if startCalls != 1 {
		t.Fatalf("startCalls = %d, want 1", startCalls)
	}
}

func TestThreeWorldRoutine_PracticeFailedNoStart(t *testing.T) {
	var startCalls atomic.Int32
	sess := newDailyMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldSuccess, protocol.ThreeWorldClose, 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldPractice:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.ThreeWorldFailed, 0, 0, 0, 0}))
		case protocol.ActionIDHumanWorldStart:
			startCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if err != nil && !errors.As(err, &cd) {
		t.Fatalf("three world: %v", err)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("关闭/失败时不应开始修炼, start calls = %d", startCalls.Load())
	}
}

func TestThreeWorldRoutine_FunctionNotOpenSkipsAndCoolsDown(t *testing.T) {
	var statusCalls, practiceCalls atomic.Int32
	sess := newDailyMockSessionWithFunctions(t, nil, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDThreeWorldStatus:
			statusCalls.Add(1)
		case protocol.ActionIDHumanWorldPractice:
			practiceCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewThreeWorldRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("三界功能(219)未开放应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour+59*time.Minute {
		t.Fatalf("cooldown = %v, want ~6h", d)
	}
	if statusCalls.Load() != 0 || practiceCalls.Load() != 0 {
		t.Fatalf("功能未开放时不应发送 529/531，status=%d practice=%d", statusCalls.Load(), practiceCalls.Load())
	}
}
