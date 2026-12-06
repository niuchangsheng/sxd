package dungeon

import (
	"context"
	"encoding/binary"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
)

// newTownResetTestSession 构造用于城镇复位测试的管道会话。
// handler 返回 respond=true 表示已回包；false 表示模拟静默丢弃。
func newTownResetTestSession(t *testing.T, handler func(pkt *protocol.Packet, conn net.Conn) bool) *client.RoleSession {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})
	go func() {
		for {
			pkt, err := protocol.ReadPacket(serverConn)
			if err != nil {
				return
			}
			handler(pkt, serverConn)
		}
	}()

	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:     "role-town-reset-test",
		RoleName:   "城镇复位测试",
		ServerAddr: "mock",
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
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
	if sess.State() != client.StateActive {
		t.Fatalf("session not active, state=%v", sess.State())
	}
	return sess
}

// TestEnterQuestTownScene_UsesAutoPrevActAndFallsBackAcrossTowns 验证城镇复位
// 始终由会话层严格追加当前 lastSent 作为 tmpBuff（不注入过期 0/2 显式锚点），
// 当首个城镇返回非 0 结果码时顺序回退备选主城 (3/1/2) 并成功。
func TestEnterQuestTownScene_UsesAutoPrevActAndFallsBackAcrossTowns(t *testing.T) {
	var sawExplicitPlayerInfo atomic.Bool
	var attempts atomic.Int32
	sess := newTownResetTestSession(t, func(pkt *protocol.Packet, conn net.Conn) bool {
		if pkt.ActionID != protocol.ActionIDTownEnter {
			return false
		}
		attempts.Add(1)
		if len(pkt.Payload) != 8 {
			return false
		}
		townID := int32(binary.BigEndian.Uint32(pkt.Payload[0:4]))
		tail := binary.BigEndian.Uint32(pkt.Payload[4:8])
		if tail == protocol.ActionIDPlayerGetInfo {
			sawExplicitPlayerInfo.Store(true)
		}
		if townID == 3 {
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTownEnter, []byte{0x00}))
			return true
		}
		// 主城镇返回非 0 结果码，驱动回退到备选城镇 3。
		_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTownEnter, []byte{0x01}))
		return true
	})

	sess.SetLastActionID(protocol.ActionIDMissionGetSections)
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.TownMapID = 21 })

	id, ok := enterQuestTownScene(context.Background(), sess)
	if !ok || id != 3 {
		t.Fatalf("期望主城镇拒绝后自动回退到城镇 3 成功, 实际 id=%d ok=%v", id, ok)
	}
	if sawExplicitPlayerInfo.Load() {
		t.Fatal("不应注入过期 0/2 显式 PrevAct 锚点破坏服务端 tmpBuff 尾链")
	}
	if attempts.Load() != 2 {
		t.Fatalf("应依次尝试城镇 21 与城镇 3 共 2 次, 实际 %d 次", attempts.Load())
	}
}

// TestEnterQuestTownScene_NoFallbackWhenFirstPassWorks 验证首轮成功时仅发送一次
// 且携带会话严格 tmpBuff 尾链。
func TestEnterQuestTownScene_NoFallbackWhenFirstPassWorks(t *testing.T) {
	var attempts atomic.Int32
	var gotTail atomic.Uint32
	sess := newTownResetTestSession(t, func(pkt *protocol.Packet, conn net.Conn) bool {
		if pkt.ActionID != protocol.ActionIDTownEnter {
			return false
		}
		attempts.Add(1)
		if len(pkt.Payload) == 8 {
			gotTail.Store(binary.BigEndian.Uint32(pkt.Payload[4:8]))
		}
		_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTownEnter, []byte{0x00}))
		return true
	})

	sess.SetLastActionID(protocol.ActionIDMissionGetSections)
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.TownMapID = 21 })

	id, ok := enterQuestTownScene(context.Background(), sess)
	if !ok || id != 21 {
		t.Fatalf("期望首轮直接进入城镇 21 成功, 实际 id=%d ok=%v", id, ok)
	}
	if attempts.Load() != 1 {
		t.Fatalf("首轮成功时应仅发送 1 次 enter_town, 实际 %d 次", attempts.Load())
	}
	if got := gotTail.Load(); got != protocol.ActionIDMissionGetSections {
		t.Fatalf("enter_town tmpBuff = 0x%08x, want 0x%08x", got, protocol.ActionIDMissionGetSections)
	}
}

// TestEnterQuestTownScene_ShortCircuitsOnDisconnect 验证首次 enter_town 触发服务端
// EOF 断链后，立即中止后续回退城镇 (3/1/2) 与 0/2 锚点重试，避免在死连接上空耗。
func TestEnterQuestTownScene_ShortCircuitsOnDisconnect(t *testing.T) {
	var attempts atomic.Int32
	sess := newTownResetTestSession(t, func(pkt *protocol.Packet, conn net.Conn) bool {
		if pkt.ActionID == protocol.ActionIDTownEnter {
			attempts.Add(1)
			_ = conn.Close() // 模拟服务端立即 FIN (EOF)
			return true
		}
		return false
	})

	sess.SetLastActionID(protocol.ActionIDQuestList)
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.TownMapID = 22 })

	id, ok := enterQuestTownScene(context.Background(), sess)
	if ok || id != 0 {
		t.Fatalf("期望断链后返回 (0, false), 实际 (%d, %v)", id, ok)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("断链后应立即短路，仅尝试 1 次 enter_town, 实际 %d 次", got)
	}
}

type stubLockedMissionRepo struct {
	dictionary.Repository
	missions map[int]*dictionary.Mission
}

func (r *stubLockedMissionRepo) GetMission(id int) (*dictionary.Mission, error) {
	if m, ok := r.missions[id]; ok {
		return m, nil
	}
	return nil, dictionary.ErrNotFound
}

// TestAdvanceQuestMission_SkipsLockedMissionNotInSections 验证当 4/0 get_sections
// 成功返回当前章节的非空关卡列表，且目标关卡不在已开放列表、前置未通关卡已失败/暂停时，
// 直接跳过该目标关卡：绝不发送 4/1 进入（避免 8 秒静默丢包误置 questContextBad 触发会话重建）。
func TestAdvanceQuestMission_SkipsLockedMissionNotInSections(t *testing.T) {
	var enterCalls atomic.Int32
	sess := newTownResetTestSession(t, func(pkt *protocol.Packet, conn net.Conn) bool {
		switch pkt.ActionID {
		case protocol.ActionIDTownEnter:
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDTownEnter, []byte{0x00}))
			return true
		case protocol.ActionIDMissionGetSections:
			// 章节 24 已开放 715(已通) 和 717(未通)，718 尚未解锁不在列表内。
			// 每条记录 10 字节: [Int32 mid][Int8 status][Uint8 rank][Int8 isBoss][Int16 compCount][Int8 diff]
			w := protocol.NewWriter()
			w.WriteUint16(2)
			w.WriteInt32(715)
			w.WriteInt8(1)
			w.WriteUint8(1)
			w.WriteInt8(0)
			w.WriteInt16(1)
			w.WriteInt8(0)
			w.WriteInt32(717)
			w.WriteInt8(0)
			w.WriteUint8(0)
			w.WriteInt8(0)
			w.WriteInt16(0)
			w.WriteInt8(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDMissionGetSections, w.Bytes()))
			return true
		case protocol.ActionIDMissionPlotEnter:
			enterCalls.Add(1)
			return false
		}
		return false
	})

	sess.UpdatePlayerState(func(ps *client.PlayerState) {
		ps.Level = 128
		ps.Stamina = 40
		ps.TownMapID = 24
	})
	sess.SetLastActionID(protocol.ActionIDQuestList)

	repo := &stubLockedMissionRepo{
		missions: map[int]*dictionary.Mission{
			717: {ID: 717, MapID: 24, SectionID: 24, Name: "黑暗皇城(7)", Type: 0, MissionLock: 43070},
			718: {ID: 718, MapID: 24, SectionID: 24, Name: "黑暗皇城(8)", Type: 0, MissionLock: 43080},
		},
	}
	q := &dictionary.Quest{ID: 723, Title: "黑暗忍者", Type: 1, MissionID: 718}
	cleared := map[int]bool{}
	failed := map[int]bool{717: true} // 前置关 717 本轮已暂停/失败
	cost := 0
	var gainExp, gainCoins int64

	ok := advanceQuestMission(
		context.Background(), sess, repo, q, 0, 45,
		func() bool { return true }, &cost, &gainExp, &gainCoins, cleared, failed,
	)
	if ok {
		t.Fatal("未解锁关卡不应报告推进成功")
	}
	if got := enterCalls.Load(); got != 0 {
		t.Fatalf("目标关卡不在已开放章节列表时不应发送 4/1 enter_mission, 实际发送 %d 次", got)
	}
	if _, bad := questContextBad.Load(sess); bad {
		t.Fatal("跳过未解锁关卡不应置位 questContextBad（避免无谓触发会话重建）")
	}
	if !failed[718] {
		t.Fatal("未解锁的目标关卡应记录到 failedMissions 中避免同轮重复尝试")
	}
}
