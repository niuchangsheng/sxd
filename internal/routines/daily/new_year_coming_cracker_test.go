package daily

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

func encodeCrackerPanelForTest(p *protocol.NewYearComingCrackerPanel) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(uint16(len(p.LitGridIDs)))
	for _, g := range p.LitGridIDs {
		w.WriteInt8(g)
	}
	w.WriteUint16(uint16(len(p.AwardItems)))
	for _, it := range p.AwardItems {
		w.WriteInt32(it.ItemID)
		w.WriteInt32(it.ItemNum)
		w.WriteUint16(uint16(len(it.Grids)))
		for _, g := range it.Grids {
			w.WriteInt8(g.GridID)
			if g.IsLight {
				w.WriteInt8(1)
			} else {
				w.WriteInt8(0)
			}
		}
	}
	w.WriteInt32(p.ActValue)
	w.WriteUint16(uint16(len(p.ActAwards)))
	for _, aw := range p.ActAwards {
		w.WriteInt8(aw.ID)
		w.WriteUint16(uint16(len(aw.Items)))
		for _, it := range aw.Items {
			w.WriteInt32(it.ItemID)
			w.WriteInt32(it.ItemNum)
		}
		w.WriteInt32(aw.NeedActValue)
		if aw.IsGet {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	w.WriteInt32(p.Score)
	w.WriteUint16(uint16(len(p.ScoreAwards)))
	for _, sw := range p.ScoreAwards {
		w.WriteInt8(sw.ID)
		w.WriteUint16(uint16(len(sw.Items)))
		for _, it := range sw.Items {
			w.WriteInt32(it.ItemID)
			w.WriteInt32(it.ItemNum)
		}
		w.WriteInt32(sw.NeedScore)
		if sw.IsGet {
			w.WriteInt8(1)
		} else {
			w.WriteInt8(0)
		}
	}
	w.WriteInt32(p.MatchCount)
	return w.Bytes()
}

func encodeCrackerActionResp(code uint8, awards ...protocol.NewYearComingCrackerItem) []byte {
	w := protocol.NewWriter()
	w.WriteUint8(code)
	w.WriteUint16(uint16(len(awards)))
	for _, it := range awards {
		w.WriteInt32(it.ItemID)
		w.WriteInt32(it.ItemNum)
	}
	return w.Bytes()
}

func startCrackerMockSession(t *testing.T, handler func(*protocol.Packet) *protocol.Packet) (*client.RoleSession, func()) {
	t.Helper()
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "s1-cracker-test",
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
	sess.UpdatePlayerState(func(ps *client.PlayerState) {
		ps.Level = 150
	})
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
		t.Fatalf("session await active: %v", err)
	}
	return sess, func() {
		cancel()
		sess.Close()
	}
}

func TestNewYearComingCrackerRoutine_FullFlow(t *testing.T) {
	var (
		mu            sync.Mutex
		claimedActIDs []int8
		litOrder      []int8
		claimedScores []int8
		panel         = &protocol.NewYearComingCrackerPanel{
			LitGridIDs: []int8{1},
			AwardItems: []protocol.NewYearComingCrackerAwardItem{
				{
					ItemID:  4431,
					ItemNum: 1,
					Grids: []protocol.NewYearComingCrackerAwardGrid{
						{GridID: 1, IsLight: true},
						{GridID: 12, IsLight: false},
						{GridID: 13, IsLight: false},
						{GridID: 2, IsLight: true},
					},
				},
			},
			ActValue: 150,
			ActAwards: []protocol.NewYearComingCrackerActAward{
				{ID: 1, NeedActValue: 50, IsGet: false, Items: []protocol.NewYearComingCrackerItem{{ItemID: 9413, ItemNum: 2}}},
				{ID: 2, NeedActValue: 100, IsGet: false, Items: []protocol.NewYearComingCrackerItem{{ItemID: 9413, ItemNum: 1}}},
			},
			Score: 0,
			ScoreAwards: []protocol.NewYearComingCrackerScoreAward{
				{ID: 1, NeedScore: 20, IsGet: false, Items: []protocol.NewYearComingCrackerItem{{ItemID: 2343, ItemNum: 10}}},
				{ID: 2, NeedScore: 30, IsGet: false, Items: []protocol.NewYearComingCrackerItem{{ItemID: 2343, ItemNum: 20}}},
				{ID: 3, NeedScore: 100, IsGet: false, Items: []protocol.NewYearComingCrackerItem{{ItemID: 4431, ItemNum: 1}}},
			},
			MatchCount: 0,
		}
	)

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		mu.Lock()
		defer mu.Unlock()
		switch req.ActionID {
		case protocol.ActionIDNewYearComingCrackerMainPanel:
			return protocol.NewPacket(protocol.ActionIDNewYearComingCrackerMainPanel, encodeCrackerPanelForTest(panel))
		case protocol.ActionIDNewYearComingCrackerGetActValueAward:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt8()
			claimedActIDs = append(claimedActIDs, id)
			for i := range panel.ActAwards {
				if panel.ActAwards[i].ID == id && !panel.ActAwards[i].IsGet {
					panel.ActAwards[i].IsGet = true
					for _, it := range panel.ActAwards[i].Items {
						if it.ItemID == protocol.NewYearComingCrackerMatchItemID {
							panel.MatchCount += it.ItemNum
						}
					}
					return protocol.NewPacket(
						protocol.ActionIDNewYearComingCrackerGetActValueAward,
						encodeCrackerActionResp(protocol.NewYearComingCrackerResultSuccess, panel.ActAwards[i].Items...),
					)
				}
			}
			return protocol.NewPacket(
				protocol.ActionIDNewYearComingCrackerGetActValueAward,
				encodeCrackerActionResp(protocol.NewYearComingCrackerResultIsGet),
			)
		case protocol.ActionIDNewYearComingCrackerLight:
			r := protocol.NewReader(req.Payload)
			gid, _ := r.ReadInt8()
			litOrder = append(litOrder, gid)
			if panel.MatchCount <= 0 {
				return protocol.NewPacket(
					protocol.ActionIDNewYearComingCrackerLight,
					encodeCrackerActionResp(protocol.NewYearComingCrackerResultNoEnoughMatch),
				)
			}
			panel.MatchCount--
			panel.LitGridIDs = append(panel.LitGridIDs, gid)
			panel.Score += 10
			for i := range panel.AwardItems {
				for j := range panel.AwardItems[i].Grids {
					if panel.AwardItems[i].Grids[j].GridID == gid {
						panel.AwardItems[i].Grids[j].IsLight = true
					}
				}
			}
			return protocol.NewPacket(
				protocol.ActionIDNewYearComingCrackerLight,
				encodeCrackerActionResp(protocol.NewYearComingCrackerResultSuccess, protocol.NewYearComingCrackerItem{ItemID: 2343, ItemNum: 5}),
			)
		case protocol.ActionIDNewYearComingCrackerGetScoreAward:
			r := protocol.NewReader(req.Payload)
			id, _ := r.ReadInt8()
			claimedScores = append(claimedScores, id)
			for i := range panel.ScoreAwards {
				if panel.ScoreAwards[i].ID == id && !panel.ScoreAwards[i].IsGet && panel.Score >= panel.ScoreAwards[i].NeedScore {
					panel.ScoreAwards[i].IsGet = true
					return protocol.NewPacket(
						protocol.ActionIDNewYearComingCrackerGetScoreAward,
						encodeCrackerActionResp(protocol.NewYearComingCrackerResultSuccess, panel.ScoreAwards[i].Items...),
					)
				}
			}
			return protocol.NewPacket(
				protocol.ActionIDNewYearComingCrackerGetScoreAward,
				encodeCrackerActionResp(protocol.NewYearComingCrackerResultNoEnoughScore),
			)
		default:
			return nil
		}
	})
	defer cleanup()

	var reported scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})

	rt := NewNewYearComingCrackerRoutine()
	if err := rt.Execute(ctx, sess, nil); err != nil {
		t.Fatalf("expected nil error on completed day, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(claimedActIDs) != 2 || claimedActIDs[0] != 1 || claimedActIDs[1] != 2 {
		t.Fatalf("unexpected claimedActIDs: %+v", claimedActIDs)
	}
	// Must finish partially revealed multi-grid prize (12, 13) first, then next unlit board grid (3)
	if len(litOrder) != 3 || litOrder[0] != 12 || litOrder[1] != 13 || litOrder[2] != 3 {
		t.Fatalf("expected smart lighting order [12 13 3], got %+v", litOrder)
	}
	// Score reached 30 => must claim score awards 1 (need 20) & 2 (need 30), NOT 3 (need 100)
	if len(claimedScores) != 2 || claimedScores[0] != 1 || claimedScores[1] != 2 {
		t.Fatalf("unexpected claimedScores: %+v", claimedScores)
	}
	if reported.StatusHint != scheduler.StatusCompleted {
		t.Fatalf("expected StatusCompleted, got %s (%s)", reported.StatusHint, reported.Summary)
	}
}

func TestNewYearComingCrackerRoutine_WaitsForHigherActValue(t *testing.T) {
	panel := &protocol.NewYearComingCrackerPanel{
		ActValue: 50,
		ActAwards: []protocol.NewYearComingCrackerActAward{
			{ID: 1, NeedActValue: 50, IsGet: true},
			{ID: 2, NeedActValue: 150, IsGet: false},
		},
		Score: 10,
		ScoreAwards: []protocol.NewYearComingCrackerScoreAward{
			{ID: 1, NeedScore: 50, IsGet: false},
		},
		MatchCount: 0,
	}

	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		if req.ActionID == protocol.ActionIDNewYearComingCrackerMainPanel {
			return protocol.NewPacket(protocol.ActionIDNewYearComingCrackerMainPanel, encodeCrackerPanelForTest(panel))
		}
		return nil
	})
	defer cleanup()

	var reported scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})

	err := NewNewYearComingCrackerRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError waiting for higher act_value, got %v", err)
	}
	if reported.StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource, got %s", reported.StatusHint)
	}
}

func TestNewYearComingCrackerRoutine_PackFullAndNotOpen(t *testing.T) {
	// 1. Pack full stops lighting and enters cooldown
	panel := &protocol.NewYearComingCrackerPanel{
		ActValue:   100,
		ActAwards:  []protocol.NewYearComingCrackerActAward{{ID: 1, NeedActValue: 50, IsGet: true}},
		MatchCount: 2,
	}
	sess, cleanup := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		switch req.ActionID {
		case protocol.ActionIDNewYearComingCrackerMainPanel:
			return protocol.NewPacket(protocol.ActionIDNewYearComingCrackerMainPanel, encodeCrackerPanelForTest(panel))
		case protocol.ActionIDNewYearComingCrackerLight:
			return protocol.NewPacket(
				protocol.ActionIDNewYearComingCrackerLight,
				encodeCrackerActionResp(protocol.NewYearComingCrackerResultItemPackFull),
			)
		default:
			return nil
		}
	})
	defer cleanup()

	var reported scheduler.RoutineProgress
	ctx := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported = p
	})
	err := NewNewYearComingCrackerRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("expected CooldownError on pack full, got %v", err)
	}
	if reported.StatusHint != scheduler.StatusWaitingResource {
		t.Fatalf("expected StatusWaitingResource on pack full, got %s", reported.StatusHint)
	}

	// 2. Empty panel reports StatusNotOpen
	sess2, cleanup2 := startCrackerMockSession(t, func(req *protocol.Packet) *protocol.Packet {
		if req.ActionID == protocol.ActionIDNewYearComingCrackerMainPanel {
			return protocol.NewPacket(protocol.ActionIDNewYearComingCrackerMainPanel, encodeCrackerPanelForTest(&protocol.NewYearComingCrackerPanel{}))
		}
		return nil
	})
	defer cleanup2()

	var reported2 scheduler.RoutineProgress
	ctx2 := scheduler.WithProgressReporter(context.Background(), func(p scheduler.RoutineProgress) {
		reported2 = p
	})
	if err := NewNewYearComingCrackerRoutine().Execute(ctx2, sess2, nil); err != nil {
		t.Fatalf("expected nil on empty/not-open panel, got %v", err)
	}
	if reported2.StatusHint != scheduler.StatusNotOpen {
		t.Fatalf("expected StatusNotOpen, got %s", reported2.StatusHint)
	}
}
