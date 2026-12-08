package dungeon

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
)

type stubSweepMissionDict struct {
	dictionary.Repository
	eliteIDs []int
	missions map[int]*dictionary.Mission
}

func (s *stubSweepMissionDict) GetEliteMissionIDs() ([]int, error) { return s.eliteIDs, nil }
func (s *stubSweepMissionDict) GetMission(id int) (*dictionary.Mission, error) {
	return s.missions[id], nil
}

// TestSweepEliteMissionsWithoutTown_SkipsMissionTypeNonZero 回归验证：
// 25/0 返回的子关卡列表中若包含 MissionType=1（如 mission_id=457 精英巫毒教主），
// 必须过滤掉且绝不发往 Module 25 (25/1)，只扫荡 MissionType=0 的普通子关卡，
// 避免 10s 静默丢包并误报体力耗尽。
func TestSweepEliteMissionsWithoutTown_SkipsMissionTypeNonZero(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	var mu sync.Mutex
	var startedMissions []int32
	go func() {
		for {
			pkt, err := protocol.ReadPacket(c2)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDPracticeGetStatus:
				r := protocol.NewReader(pkt.Payload)
				did, _ := r.ReadInt32()
				w := protocol.NewWriter()
				w.WriteBytes([]byte("FP"))
				if did == 312 {
					// 仅返回 MissionType=1 的 457（精英巫毒教主）
					w.WriteUint16(1)
					w.WriteInt32(457).WriteInt16(40).WriteInt8(1)
				} else {
					// 同时返回 MissionType=1 的 457 和 MissionType=0 的 448：应仅挑 448
					w.WriteUint16(2)
					w.WriteInt32(457).WriteInt16(99).WriteInt8(1)
					w.WriteInt32(448).WriteInt16(31).WriteInt8(1)
				}
				w.WriteUint8(0)
				w.WriteUint32(0)
				w.WriteUint32(0)
				_ = protocol.WritePacket(c2, protocol.NewPacket(pkt.ActionID, w.Bytes()))
			case protocol.ActionIDPracticeStart:
				req, _ := protocol.ParseStartPracticeRequest(pkt.Payload)
				mu.Lock()
				startedMissions = append(startedMissions, req.MissionID)
				mu.Unlock()
				resp, _ := protocol.BuildStartPracticeResultPacket(protocol.StartPracticeResult{
					Result:    protocol.PracticeResultSuccess,
					MissionID: req.MissionID,
					Count:     req.Count,
				})
				_ = protocol.WritePacket(c2, resp)
			}
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "role-sweep-missiontype-test",
		RoleName:      "扫荡类型过滤测试",
		ServerAddr:    "mock-pipe",
		Dialer:        func(ctx context.Context, network, addr string) (net.Conn, error) { return c1, nil },
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(sess.Close)
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.Stamina = 100 })

	dict := &stubSweepMissionDict{
		eliteIDs: []int{312, 166},
		missions: map[int]*dictionary.Mission{
			457: {ID: 457, MapID: 13, Name: "精英巫毒教主", Type: 1},
			448: {ID: 448, MapID: 13, Name: "大裂谷(9)", Type: 0},
		},
	}

	swept, err := sweepEliteMissionsWithoutTown(context.Background(), sess, dict)
	if err != nil {
		t.Fatalf("sweepEliteMissionsWithoutTown: %v", err)
	}
	if swept != 1 {
		t.Fatalf("swept = %d, want 1", swept)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(startedMissions) != 1 || startedMissions[0] != 448 {
		t.Fatalf("startedMissions = %v, want [448]（绝不能包含 MissionType=1 的 457）", startedMissions)
	}
}
