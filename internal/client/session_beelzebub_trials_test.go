package client

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

func TestRoleSession_BeelzebubTrials(t *testing.T) {
	// 启动基于 runMockGameServer 的模拟测试会话
	cfg := SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	}
	s := NewRoleSession(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	// 1. 测试今日挑战检查
	canChallenge, err := s.BeelzebubTrialsCheckCanChallenge(ctx)
	if err != nil {
		t.Fatalf("BeelzebubTrialsCheckCanChallenge failed: %v", err)
	}
	if !canChallenge {
		t.Fatalf("expected canChallenge true, got false")
	}

	// 2. 测试获取可挑战魔王列表
	canList, err := s.BeelzebubTrialsGetCanChallengeList(ctx)
	if err != nil {
		t.Fatalf("BeelzebubTrialsGetCanChallengeList failed: %v", err)
	}
	if len(canList) != 3 || canList[2] != 72 {
		t.Fatalf("expected 3 bosses with boss 72 (魔掌门神识), got %v", canList)
	}

	// 3. 测试打开主面板
	openData, err := s.BeelzebubTrialsOpen(ctx)
	if err != nil {
		t.Fatalf("BeelzebubTrialsOpen failed: %v", err)
	}
	if openData.MoralExp != 5000 || openData.MoralLv != 3 || !openData.MoralCanGet || !openData.InActivity {
		t.Fatalf("unexpected openData: %+v", openData)
	}

	// 4. 测试自建队伍
	cRes, err := s.BeelzebubTrialsCreateTeam(ctx, 72, protocol.BeelzebubTrialsNotLimit)
	if err != nil || cRes != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("BeelzebubTrialsCreateTeam failed: %v, res: %d", err, cRes)
	}

	// 5. 测试获取队伍信息
	leaderID, members, err := s.BeelzebubTrialsGetPlayerTeamInfo(ctx)
	if err != nil || leaderID != 1001 || len(members) != 1 {
		t.Fatalf("BeelzebubTrialsGetPlayerTeamInfo failed: %v, leader: %d, members: %v", err, leaderID, members)
	}

	// 6. 测试获取助战伙伴列表
	helpers, err := s.BeelzebubTrialsGetHelperRoles(ctx)
	if err != nil || len(helpers) != 2 {
		t.Fatalf("BeelzebubTrialsGetHelperRoles failed: %v, helpers: %v", err, helpers)
	}

	// 7. 测试挑选助战伙伴
	chRes, err := s.BeelzebubTrialsChooseHelper(ctx, helpers[0].RoleID, 1)
	if err != nil || chRes != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("BeelzebubTrialsChooseHelper failed: %v, res: %d", err, chRes)
	}

	// 8. 测试发起战斗
	fRes, err := s.BeelzebubTrialsFight(ctx)
	if err != nil || fRes != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("BeelzebubTrialsFight failed: %v, res: %d", err, fRes)
	}

	// 9. 测试拉取结算战报
	warRes, err := s.BeelzebubTrialsGetWarResult(ctx)
	if err != nil || warRes.Result != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("BeelzebubTrialsGetWarResult failed: %v, warRes: %+v", err, warRes)
	}

	// 10. 测试离开战场与退队
	if err := s.BeelzebubTrialsLeaveWar(ctx, 0); err != nil {
		t.Fatalf("BeelzebubTrialsLeaveWar failed: %v", err)
	}
	if err := s.BeelzebubTrialsExitTeam(ctx); err != nil {
		t.Fatalf("BeelzebubTrialsExitTeam failed: %v", err)
	}

	// 11. 测试道行查询与领取
	moral, err := s.BeelzebubTrialsOpenMoral(ctx)
	if err != nil || moral.Level != 2 || !moral.CanClaim {
		t.Fatalf("BeelzebubTrialsOpenMoral failed: %v, moral: %+v", err, moral)
	}
	mRes, err := s.BeelzebubTrialsGetMoralAward(ctx, moral.Level)
	if err != nil || mRes != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("BeelzebubTrialsGetMoralAward failed: %v, res: %d", err, mRes)
	}
}

func TestRoleSession_BeelzebubTrialsAutoChallenge(t *testing.T) {
	// 启动基于 runMockGameServer 的模拟测试会话
	cfg := SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	}
	s := NewRoleSession(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	// 执行完整自动挑战闭环 (测试全自动从低等级优先锁定挑战)
	resDefault, err := s.BeelzebubTrialsAutoChallenge(ctx, 0)
	if err != nil {
		t.Fatalf("BeelzebubTrialsAutoChallenge (default 0) failed: %v", err)
	}
	if resDefault == nil || resDefault.Result != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("expected successful challenge, got %+v", resDefault)
	}

	// 执行完整自动挑战闭环 (优先指定 Boss 72 魔掌门神识)
	res, err := s.BeelzebubTrialsAutoChallenge(ctx, 72)
	if err != nil {
		t.Fatalf("BeelzebubTrialsAutoChallenge failed: %v", err)
	}
	if res == nil || res.Result != protocol.BeelzebubTrialsSuccess {
		t.Fatalf("expected successful challenge, got %+v", res)
	}
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll 验证逐关挑战会遍历可挑战列表中的全部关卡，
// 并在清完初始关卡后刷新列表，继续挑战新解锁的隐藏/神秘层关卡。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	createdBosses := make([]int32, 0, 5)
	fightCount := 0

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				// 无遗留队伍，允许 AutoChallengeAll 继续建队。
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				// 不关卡卡状态（与 runMockGameServer 一致），跳过可用性预检。
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen, beelzebubOpenPayload(nil),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				// 初始只返回 3 个普通关卡；清完后服务端解锁两个神秘层关卡：
				// 41 = 魔剑 (30 级)，42 = 紫霞仙子 (60 级)。
				mu.Lock()
				completed := len(createdBosses)
				mu.Unlock()

				bw := protocol.NewWriter()
				count := uint16(3)
				if completed >= 3 {
					count = 5
				}
				bw.WriteUint16(count)
				bw.WriteInt32(1)  // 魔化大魔王 (100 级)
				bw.WriteInt32(71) // 魔掌门元识 (30 级)
				bw.WriteInt32(72) // 魔掌门神识 (30 级)
				if completed >= 3 {
					bw.WriteInt32(41) // 神秘层·魔剑 (30 级)
					bw.WriteInt32(42) // 神秘层·紫霞仙子 (60 级)
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				r := protocol.NewReader(pkt.Payload)
				bossID, _ := r.ReadInt32()
				mu.Lock()
				createdBosses = append(createdBosses, bossID)
				mu.Unlock()
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCreateTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetHelperRoleList:
				hw := protocol.NewWriter()
				hw.WriteUint16(0) // 无可用助战，直接发起战斗
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetHelperRoleList, hw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsFight:
				mu.Lock()
				fightCount++
				mu.Unlock()
				// Action 13 为单向通知，不回包。
			case protocol.ActionIDBeelzebubTrialsGetWarResult:
				ww := protocol.NewWriter()
				ww.WriteUint8(protocol.BeelzebubTrialsSuccess)
				ww.WriteInt32(0)
				ww.WriteInt32(0)
				ww.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetWarResult, ww.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsLeaveWar:
				// 单向离场通知，不回包。
			case protocol.ActionIDBeelzebubTrialsExitTeam:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsExitTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsOpenMoral:
				mw := protocol.NewWriter()
				mw.WriteInt32(0) // exp
				mw.WriteInt32(0) // lv
				mw.WriteInt32(0) // 不可领取
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpenMoral, mw.Bytes(),
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "mock-pipe",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if err != nil {
		t.Fatalf("BeelzebubTrialsAutoChallengeAll failed: %v", err)
	}

	// 初始 3 关 + 刷新后新解锁的 2 个神秘层关卡，共 5 关都应完成。
	if len(results) != 5 {
		t.Fatalf("expected 5 challenge results (all stages incl. hidden), got %d", len(results))
	}
	for i, res := range results {
		if res == nil || res.Result != protocol.BeelzebubTrialsSuccess {
			t.Fatalf("result #%d expected success, got %+v", i, res)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if fightCount != 5 {
		t.Fatalf("expected 5 fights (one per stage), got %d", fightCount)
	}
	wantBosses := []int32{71, 72, 1, 41, 42}
	if len(createdBosses) != len(wantBosses) {
		t.Fatalf("expected create_team for %v, got %v", wantBosses, createdBosses)
	}
	for i, want := range wantBosses {
		if createdBosses[i] != want {
			t.Fatalf("expected create_team order %v, got %v", wantBosses, createdBosses)
		}
	}
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll_SilentDropCircuitBreaker 验证建队请求被服务端
// 静默丢弃（超时且无任何回包）时，逐关挑战会在首次无回包后熔断本轮，
// 而不是对可挑战列表中的每个关卡反复重试。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll_SilentDropCircuitBreaker(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	createAttempts := 0

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				// 无遗留队伍，允许 AutoChallengeAll 继续建队。
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				// 不关卡卡状态（与 runMockGameServer 一致），跳过可用性预检。
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen, beelzebubOpenPayload(nil),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				bw := protocol.NewWriter()
				bw.WriteUint16(3)
				bw.WriteInt32(71)
				bw.WriteInt32(72)
				bw.WriteInt32(1)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				mu.Lock()
				createAttempts++
				mu.Unlock()
				// 关键：不回包，模拟服务端静默丢弃建队动作。
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		// 复用 sandbox 的短超时（300ms），测试无需等待真实 3 秒。
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if !errors.Is(err, ErrBeelzebubTrialsNoResponse) {
		t.Fatalf("expected ErrBeelzebubTrialsNoResponse, got %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected no challenge results after circuit break, got %d", len(results))
	}

	mu.Lock()
	defer mu.Unlock()
	if createAttempts != beelzebubSilentDropThreshold {
		t.Fatalf("expected circuit break after %d create attempts, got %d",
			beelzebubSilentDropThreshold, createAttempts)
	}
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll_BusinessFailureCircuitBreaker 验证
// 建队返回明确业务失败码（code=6 INVALID_BEELZEBUB_TRIALS_ID）时，逐关挑战会在
// 连续 N 关失败后终止本轮并返回 ErrBeelzebubTrialsChallengeFailed，
// 而不是把可挑战列表里的每个关卡都打一遍。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll_BusinessFailureCircuitBreaker(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	createAttempts := 0
	createdBosses := make([]int32, 0, 8)

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen, beelzebubOpenPayload(nil),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				bw := protocol.NewWriter()
				// 提供 8 个关卡，确保熔断发生在列表耗尽之前。
				bw.WriteUint16(8)
				for _, id := range []int32{71, 72, 1, 41, 42, 144, 145, 146} {
					bw.WriteInt32(id)
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				r := protocol.NewReader(pkt.Payload)
				bossID, _ := r.ReadInt32()
				mu.Lock()
				createAttempts++
				createdBosses = append(createdBosses, bossID)
				mu.Unlock()
				// 明确业务失败码：试炼 ID 无效。
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCreateTeam,
					[]byte{protocol.BeelzebubTrialsInvalidTrialsID},
				))
			case protocol.ActionIDBeelzebubTrialsExitTeam:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsExitTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if !errors.Is(err, ErrBeelzebubTrialsChallengeFailed) {
		t.Fatalf("expected ErrBeelzebubTrialsChallengeFailed, got %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected no challenge results after circuit break, got %d", len(results))
	}

	mu.Lock()
	defer mu.Unlock()
	// 每关首次建队失败后先退队重试一次，因此尝试次数是熔断关卡数的两倍。
	if createAttempts != beelzebubChallengeFailureThreshold*2 {
		t.Fatalf("expected %d create attempts, got %d (bosses=%v)",
			beelzebubChallengeFailureThreshold*2, createAttempts, createdBosses)
	}
	distinct := make(map[int32]bool, len(createdBosses))
	for _, id := range createdBosses {
		distinct[id] = true
	}
	if len(distinct) != beelzebubChallengeFailureThreshold {
		t.Fatalf("expected %d distinct bosses attempted, got %v",
			beelzebubChallengeFailureThreshold, createdBosses)
	}
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll_TodayChallengedSkipsBoss 验证建队返回
// 13=TODAY_CHALLENGED / 27=HASGET 时按「今日已完成」跳过，不触发连续失败熔断。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll_TodayChallengedSkipsBoss(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	createdBosses := make([]int32, 0, 8)

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen, beelzebubOpenPayload(nil),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				bw := protocol.NewWriter()
				bw.WriteUint16(4)
				for _, id := range []int32{71, 72, 1, 41} {
					bw.WriteInt32(id)
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				r := protocol.NewReader(pkt.Payload)
				bossID, _ := r.ReadInt32()
				mu.Lock()
				createdBosses = append(createdBosses, bossID)
				mu.Unlock()
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCreateTeam,
					[]byte{protocol.BeelzebubTrialsTodayChallenged},
				))
			case protocol.ActionIDBeelzebubTrialsExitTeam:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsExitTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsOpenMoral:
				mw := protocol.NewWriter()
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpenMoral, mw.Bytes(),
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if err != nil {
		t.Fatalf("today-challenged 关卡不应触发熔断, got %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected no challenge results, got %d", len(results))
	}

	mu.Lock()
	defer mu.Unlock()
	if len(createdBosses) != 4 {
		t.Fatalf("expected all 4 bosses to be probed once, got %v", createdBosses)
	}
}

// TestRoleSession_BeelzebubTrialsCreateTeam_WrapsSilentDrop 验证建队请求超时时会被识别为
// 服务端静默丢弃，方便上层按确定性拒绝处理，而不是当成普通业务失败码。
func TestRoleSession_BeelzebubTrialsCreateTeam_WrapsSilentDrop(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	go func() {
		for {
			if _, err := protocol.ReadPacket(serverConn); err != nil {
				return
			}
			// 不回复任何报文。
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	_, err := s.BeelzebubTrialsCreateTeam(ctx, 71, protocol.BeelzebubTrialsNotLimit)
	if !errors.Is(err, ErrBeelzebubTrialsNoResponse) {
		t.Fatalf("expected ErrBeelzebubTrialsNoResponse, got %v", err)
	}
}

// beelzebubOpenPayload 构造含关卡状态列表的面板回包，用于可用性预检测试。
func beelzebubOpenPayload(bosses []protocol.BeelzebubBossStatus) []byte {
	w := protocol.NewWriter()
	w.WriteUint16(0) // 无现有队伍
	w.WriteInt32(0)  // 附加 Int32
	w.WriteUint16(uint16(len(bosses)))
	for _, b := range bosses {
		w.WriteInt32(b.BossID)
		w.WriteInt32(b.Times)
		if b.TodayChallenged {
			w.WriteInt32(1)
		} else {
			w.WriteInt32(0)
		}
	}
	w.WriteInt32(0) // moralExp
	w.WriteInt32(1) // moralLv
	w.WriteInt32(0) // bGet
	w.WriteUint8(protocol.BeelzebubTrialsOnActivity)
	return w.Bytes()
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll_AllBossesCleared 验证面板显示所有关卡
// 均已完成（今日已挑战或累计次数达上限）时，自动化不再发送任何 create_team 请求。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll_AllBossesCleared(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	createAttempts := 0

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				// 无遗留队伍，允许 AutoChallengeAll 继续建队。
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen,
					beelzebubOpenPayload([]protocol.BeelzebubBossStatus{
						{BossID: 71, Times: 3},                        // 累计次数达上限
						{BossID: 72, Times: 0, TodayChallenged: true}, // 今日已挑战
						{BossID: 1, Times: 7},                         // 累计次数达上限
					}),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				bw := protocol.NewWriter()
				bw.WriteUint16(3)
				bw.WriteInt32(71)
				bw.WriteInt32(72)
				bw.WriteInt32(1)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				mu.Lock()
				createAttempts++
				mu.Unlock()
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCreateTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsOpenMoral:
				mw := protocol.NewWriter()
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpenMoral, mw.Bytes(),
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if err != nil {
		t.Fatalf("expected clean skip, got error: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected no results when all bosses cleared, got %d", len(results))
	}
	mu.Lock()
	defer mu.Unlock()
	if createAttempts != 0 {
		t.Fatalf("expected no create_team requests when all bosses cleared, got %d", createAttempts)
	}
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll_FiltersClearedBosses 验证面板中
// 已完成的关卡会被跳过，而仍有剩余次数与面板未收录的新解锁关卡仍然挑战。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll_FiltersClearedBosses(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	createdBosses := make([]int32, 0, 3)

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				// 无遗留队伍，允许 AutoChallengeAll 继续建队。
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				// 71 累计次数已达上限；72 今日未挑战且次数未达上限；1 未出现在面板（视为新解锁，保持可挑战）。
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen,
					beelzebubOpenPayload([]protocol.BeelzebubBossStatus{
						{BossID: 71, Times: 3},
						{BossID: 72, Times: 2},
					}),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				bw := protocol.NewWriter()
				bw.WriteUint16(3)
				bw.WriteInt32(71)
				bw.WriteInt32(72)
				bw.WriteInt32(1)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				r := protocol.NewReader(pkt.Payload)
				bossID, _ := r.ReadInt32()
				mu.Lock()
				createdBosses = append(createdBosses, bossID)
				mu.Unlock()
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCreateTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetHelperRoleList:
				hw := protocol.NewWriter()
				hw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetHelperRoleList, hw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsFight:
				// 单向通知，不回包。
			case protocol.ActionIDBeelzebubTrialsGetWarResult:
				ww := protocol.NewWriter()
				ww.WriteUint8(protocol.BeelzebubTrialsSuccess)
				ww.WriteInt32(0)
				ww.WriteInt32(0)
				ww.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetWarResult, ww.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsLeaveWar:
				// 单向离场通知，不回包。
			case protocol.ActionIDBeelzebubTrialsExitTeam:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsExitTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsOpenMoral:
				mw := protocol.NewWriter()
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpenMoral, mw.Bytes(),
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1001",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error {
			return nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if err != nil {
		t.Fatalf("auto challenge failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 challenge results (72 + newly unlocked 1), got %d", len(results))
	}

	mu.Lock()
	defer mu.Unlock()
	want := []int32{72, 1}
	if len(createdBosses) != len(want) {
		t.Fatalf("expected create_team for %v, got %v", want, createdBosses)
	}
	for i := range want {
		if createdBosses[i] != want[i] {
			t.Fatalf("expected create_team order %v, got %v", want, createdBosses)
		}
	}
}

func TestBeelzebubTrialsExitTeam_FailureResultCode(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			if pkt.ActionID == protocol.ActionIDBeelzebubTrialsExitTeam {
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsExitTeam,
					[]byte{protocol.BeelzebubTrialsFailed},
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr: "sandbox",
		RoleID:     "1002",
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return clientConn, nil
		},
		Authenticator: func(s *RoleSession) error { return nil },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatalf("session start failed: %v", err)
	}
	defer s.Close()

	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if err := s.BeelzebubTrialsExitTeam(ctx); err == nil {
		t.Fatal("expected error when exit_team returns non-success result code")
	}
}

// TestOrderBeelzebubCandidates_NormalBeforeSecret 验证普通关 (secret=0) 始终排在神秘层 (secret>0) 之前，
// 避免 100/110/120 级神秘层 (144/145/146) 抢占队首并因 code=6 饿死 130/140 级普通关。
func TestOrderBeelzebubCandidates_NormalBeforeSecret(t *testing.T) {
	if !protocol.BeelzebubTrialsBossIsSecret(144) || protocol.BeelzebubTrialsBossIsSecret(1) {
		t.Skip("beelzebub_boss 字典不可用，跳过排序断言")
	}
	got := orderBeelzebubCandidates([]int32{144, 145, 146, 138, 1, 41}, 0)
	// 普通关: 1 (100级?), 138 (180级); 神秘层: 41 (30级), 144 (100级), 145 (110级), 146 (120级)
	seenSecret := false
	for _, c := range got {
		if c.isSecret {
			seenSecret = true
		} else if seenSecret {
			t.Fatalf("普通关 %d (%s) 不应排在神秘层之后: %+v", c.id, c.name, got)
		}
	}
	// 显式指定 preferBossID 仍优先。
	pref := orderBeelzebubCandidates([]int32{144, 138, 1}, 144)
	if len(pref) == 0 || pref[0].id != 144 {
		t.Fatalf("preferBossID=144 应排首位, got %+v", pref)
	}
}

// TestRoleSession_BeelzebubTrialsAutoChallengeAll_SecretInvalidSkippedWithoutStarvingNormal 复刻线上 s1 场景：
// 144/145/146 神秘层返回 code=6 (INVALID_BEELZEBUB_TRIALS_ID)，但列表后方存在可打普通关；
// 应先完成普通关，神秘层跳过并记入当日缓存（不触发连续失败熔断），同日第二次执行不再对已缓存神秘层发起建队。
func TestRoleSession_BeelzebubTrialsAutoChallengeAll_SecretInvalidSkippedWithoutStarvingNormal(t *testing.T) {
	if !protocol.BeelzebubTrialsBossIsSecret(144) {
		t.Skip("beelzebub_boss 字典不可用，跳过测试")
	}
	roleID := "s1-secret-skip-test"
	clearBeelzebubSecretInvalidCache(roleID)
	t.Cleanup(func() { clearBeelzebubSecretInvalidCache(roleID) })

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var mu sync.Mutex
	var createdBosses []int32
	normalDone := false

	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt.ActionID {
			case protocol.ActionIDBeelzebubTrialsCheckCanChallenge:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsCheckCanChallenge,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo:
				tw := protocol.NewWriter()
				tw.WriteInt32(0)
				tw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetPlayerTeamInfo, tw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsOpen:
				mu.Lock()
				done := normalDone
				mu.Unlock()
				var rows []protocol.BeelzebubBossStatus
				if done {
					rows = []protocol.BeelzebubBossStatus{
						{BossID: 138, Times: 1, TodayChallenged: true},
						{BossID: 144, Times: 0, TodayChallenged: false},
					}
				} else {
					rows = []protocol.BeelzebubBossStatus{
						{BossID: 138, Times: 0, TodayChallenged: false},
						{BossID: 144, Times: 0, TodayChallenged: false},
					}
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpen, beelzebubOpenPayload(rows),
				))
			case protocol.ActionIDBeelzebubTrialsGetCanChallengeList:
				bw := protocol.NewWriter()
				bw.WriteUint16(4)
				for _, id := range []int32{144, 145, 146, 138} {
					bw.WriteInt32(id)
				}
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetCanChallengeList, bw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsCreateTeam:
				bossID, _ := protocol.NewReader(pkt.Payload).ReadInt32()
				mu.Lock()
				createdBosses = append(createdBosses, bossID)
				mu.Unlock()
				if bossID == 138 {
					_ = protocol.WritePacket(serverConn, protocol.NewPacket(
						protocol.ActionIDBeelzebubTrialsCreateTeam,
						[]byte{protocol.BeelzebubTrialsSuccess},
					))
				} else {
					_ = protocol.WritePacket(serverConn, protocol.NewPacket(
						protocol.ActionIDBeelzebubTrialsCreateTeam,
						[]byte{protocol.BeelzebubTrialsInvalidTrialsID},
					))
				}
			case protocol.ActionIDBeelzebubTrialsGetHelperRoleList:
				hw := protocol.NewWriter()
				hw.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetHelperRoleList, hw.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsFight:
				mu.Lock()
				normalDone = true
				mu.Unlock()
			case protocol.ActionIDBeelzebubTrialsGetWarResult:
				ww := protocol.NewWriter()
				ww.WriteUint8(protocol.BeelzebubTrialsSuccess)
				ww.WriteInt32(0)
				ww.WriteInt32(0)
				ww.WriteUint16(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsGetWarResult, ww.Bytes(),
				))
			case protocol.ActionIDBeelzebubTrialsExitTeam:
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsExitTeam,
					[]byte{protocol.BeelzebubTrialsSuccess},
				))
			case protocol.ActionIDBeelzebubTrialsOpenMoral:
				mw := protocol.NewWriter()
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				mw.WriteInt32(0)
				mw.WriteUint8(0)
				_ = protocol.WritePacket(serverConn, protocol.NewPacket(
					protocol.ActionIDBeelzebubTrialsOpenMoral, mw.Bytes(),
				))
			}
		}
	}()

	s := NewRoleSession(SessionConfig{
		ServerAddr:    "sandbox",
		RoleID:        roleID,
		Dialer:        func(ctx context.Context, network, addr string) (net.Conn, error) { return clientConn, nil },
		Authenticator: func(s *RoleSession) error { return nil },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()
	deadline := time.Now().Add(2 * time.Second)
	for s.State() != StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// 第 1 轮：普通关 138 必须排在 144/145/146 之前完成，神秘层 144/145/146 遇 code=6 安静跳过不熔断。
	results, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if err != nil {
		t.Fatalf("第 1 轮不应报错, got %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("第 1 轮应完成 1 场普通关挑战, got %d", len(results))
	}
	mu.Lock()
	firstRunBosses := append([]int32(nil), createdBosses...)
	createdBosses = nil
	mu.Unlock()
	if len(firstRunBosses) == 0 || firstRunBosses[0] != 138 {
		t.Fatalf("第 1 轮应优先挑战普通关 138，实际顺序: %v", firstRunBosses)
	}

	// 第 2 轮（同日，且面板仍有其他未完成普通关/未跳过预检场景下）：已缓存的 144/145/146 不再发起建队。
	// 让 138 标记已完成以测试队列被缓存清空。
	results2, err := s.BeelzebubTrialsAutoChallengeAll(ctx, 0)
	if err != nil {
		t.Fatalf("第 2 轮不应报错, got %v", err)
	}
	if len(results2) != 0 {
		t.Fatalf("第 2 轮不应产生新战报, got %d", len(results2))
	}
	mu.Lock()
	secondRunBosses := append([]int32(nil), createdBosses...)
	mu.Unlock()
	if len(secondRunBosses) != 0 {
		t.Fatalf("第 2 轮已缓存神秘层不应再建队, got %v", secondRunBosses)
	}
}
