package social

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func startZhufaMockSession(t *testing.T, handler func(*protocol.Packet) *protocol.Packet) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s1-zhufa-test",
		RoleName:          "测试主角",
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
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Level = 250 })
	ctx, cancel := context.WithCancel(context.Background())
	if err := sess.Start(ctx); err != nil {
		cancel()
		t.Fatalf("session start: %v", err)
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

func encodeZhufaPanel(missionID int32, passFlag, getAwardFlag, quickFlag bool, leftNum int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(protocol.EndlessSuccess)
	w.WriteInt32(1)
	w.WriteInt32(missionID)
	if passFlag {
		w.WriteInt32(1)
	} else {
		w.WriteInt32(0)
	}
	if getAwardFlag {
		w.WriteInt32(1)
	} else {
		w.WriteInt32(0)
	}
	if quickFlag {
		w.WriteInt32(1)
	} else {
		w.WriteInt32(0)
	}
	w.WriteInt32(leftNum)
	return w.Bytes()
}

func encodeZhufaChallengeResp(result uint8, win int32) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(result)
	w.WriteInt8(1)
	w.WriteInt32(win)
	return w.Bytes()
}

func TestZhufaExpeditionRoutine_QuickPassAndChallengeFlow(t *testing.T) {
	var (
		mu             sync.Mutex
		missionID      int32 = 10
		passFlag             = false
		getAwardFlag         = false
		quickCalls     []int32
		challengeCalls []int32
		chestCalls     []int32
		passAwardCalls []int32
	)

	sess, cleanup := startZhufaMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDZhufaMissionPanel:
			// 关 10 可斩杀；关 11 不可斩杀（正常挑战胜利）；关 12 不可斩杀且战败 2 次后冷却
			qf := missionID == 10
			return protocol.NewPacket(req.ActionID, encodeZhufaPanel(missionID, passFlag, getAwardFlag, qf, 0))
		case protocol.ActionIDZhufaQuickPass:
			r := protocol.NewReader(req.Payload)
			mid, _ := r.ReadInt32()
			quickCalls = append(quickCalls, mid)
			passFlag = true
			return protocol.NewPacket(req.ActionID, []byte{protocol.EndlessSuccess})
		case protocol.ActionIDZhufaChallenge:
			r := protocol.NewReader(req.Payload)
			mid, _ := r.ReadInt32()
			challengeCalls = append(challengeCalls, mid)
			if mid == 11 {
				passFlag = true
				return protocol.NewPacket(req.ActionID, encodeZhufaChallengeResp(protocol.EndlessSuccess, 1))
			}
			// mid == 12 loses
			return protocol.NewPacket(req.ActionID, encodeZhufaChallengeResp(protocol.EndlessSuccess, 0))
		case protocol.ActionIDZhufaGetMissionAward:
			r := protocol.NewReader(req.Payload)
			mid, _ := r.ReadInt32()
			chestCalls = append(chestCalls, mid)
			getAwardFlag = true
			w := protocol.NewWriter()
			w.WriteUint8(protocol.EndlessSuccess)
			w.WriteUint16(0)
			return protocol.NewPacket(req.ActionID, w.Bytes())
		case protocol.ActionIDZhufaEnterNextMission:
			missionID++
			passFlag = false
			getAwardFlag = false
			return protocol.NewPacket(req.ActionID, []byte{protocol.EndlessSuccess})
		case protocol.ActionIDZhufaFarestPassPanel:
			fw := protocol.NewWriter()
			fw.WriteUint8(protocol.EndlessSuccess)
			fw.WriteUint16(1)
			fw.WriteInt32(10)
			fw.WriteInt32(0)
			fw.WriteUint16(0)
			return protocol.NewPacket(req.ActionID, fw.Bytes())
		case protocol.ActionIDZhufaGetPassAward:
			r := protocol.NewReader(req.Payload)
			mid, _ := r.ReadInt32()
			passAwardCalls = append(passAwardCalls, mid)
			return protocol.NewPacket(req.ActionID, []byte{protocol.EndlessSuccess})
		default:
			return nil
		}
	})
	defer cleanup()

	var reported scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})

	err := NewZhufaExpeditionRoutine(ZhufaExpeditionConfig{Mode: ZhufaModeAuto}).Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError after 2 defeats on mission 12, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(quickCalls) != 1 || quickCalls[0] != 10 {
		t.Fatalf("expected quick_pass on mission 10, got %+v", quickCalls)
	}
	if len(challengeCalls) != 3 || challengeCalls[0] != 11 || challengeCalls[1] != 12 || challengeCalls[2] != 12 {
		t.Fatalf("expected challenge on [11 12 12], got %+v", challengeCalls)
	}
	if len(chestCalls) != 2 || chestCalls[0] != 10 || chestCalls[1] != 11 {
		t.Fatalf("expected chest claims on [10 11], got %+v", chestCalls)
	}
	if len(passAwardCalls) != 1 || passAwardCalls[0] != 10 {
		t.Fatalf("expected pass award claim for mission 10, got %+v", passAwardCalls)
	}
	if reported.StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource, got %s", reported.StatusHint)
	}
}
