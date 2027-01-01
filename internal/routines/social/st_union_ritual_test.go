package social

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestStUnionRitualRoutine_IncenseAndFights(t *testing.T) {
	var incenseCalls, fightCalls, buyCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionGodInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodIncense:
			incenseCalls.Add(1)
			if got := int32(uint32(pkt.Payload[0])<<24 | uint32(pkt.Payload[1])<<16 |
				uint32(pkt.Payload[2])<<8 | uint32(pkt.Payload[3])); got != 1 {
				t.Errorf("上香档位 = %d, want 1", got)
			}
			_ = protocol.WritePacket(conn, protocol.BuildStUnionIncenseResultPacket(
				protocol.StUnionIncenseSuccess, 34, 34, 0))
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			n := fightCalls.Add(1)
			result := uint8(protocol.StUnionTaskSuccess)
			if n >= 3 {
				result = protocol.StUnionTaskTimesUsed
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{result, 0, 0, 0, 0, 0}))
		case 0x01510003: // buy_ticket：自动化禁止调用
			buyCalls.Add(1)
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("skip sect session in test")
	})
	defer restoreSect()
	defer sess.Close()

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st_union_incense failed: %v", err)
	}
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if incenseCalls.Load() != 1 {
		t.Fatalf("应上香 1 次, calls = %d", incenseCalls.Load())
	}
	if fightCalls.Load() != 3 {
		t.Fatalf("应在第 3 次次数用完时停止, calls = %d", fightCalls.Load())
	}
	if buyCalls.Load() != 0 {
		t.Fatal("禁止调用 337/3 购买挑战券")
	}
}

func TestStUnionRitualRoutine_BuysTicketThenFights(t *testing.T) {
	var fightCalls, buyCalls atomic.Int32
	stUnionTicketBuyDisabled.Store(false)
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo, protocol.ActionIDStUnionGodInfo, protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodIncense:
			_ = protocol.WritePacket(conn, protocol.BuildStUnionIncenseResultPacket(
				protocol.StUnionIncenseNoCoin, 0, 0, 0))
		case protocol.ActionIDStUnionTaskFight:
			if fightCalls.Add(1) == 1 {
				// 第一次无券，购买后第二次成功。
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
					[]byte{protocol.StUnionTaskNoTicket, 0, 0, 0, 0, 0}))
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskSuccess, 0, 0, 0, 0, 0}))
		case protocol.ActionIDStUnionTaskBuyTicket:
			buyCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskSuccess}))
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("skip sect session in test")
	})
	defer restoreSect()
	defer sess.Close()

	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if buyCalls.Load() != 1 {
		t.Fatalf("无券时应购买 1 次挑战券, buys = %d", buyCalls.Load())
	}
	if fightCalls.Load() < 2 {
		t.Fatalf("购买后应再次挑战, fight calls = %d", fightCalls.Load())
	}
}

func TestStUnionRitualRoutine_IncenseFallsBackToSectTownSession(t *testing.T) {
	// 跨服会话：面板可读，但 179/11 被静默丢弃（不回包）。
	var sectTree, sectGod, sectIncense atomic.Int32
	cross := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo, protocol.ActionIDStUnionGodInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodIncense:
			// 跨服会话静默丢弃：不回任何包。
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskNoTicket, 0, 0, 0, 0, 0}))
		}
	})
	town := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo:
			sectTree.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodInfo:
			sectGod.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodIncense:
			sectIncense.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildStUnionIncenseResultPacket(
				protocol.StUnionIncenseSuccess, 34, 34, 5))
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return town, nil
	})
	defer restoreSect()
	defer cross.Close()
	defer town.Close()

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), cross, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if sectTree.Load() != 1 || sectGod.Load() != 1 || sectIncense.Load() != 1 {
		t.Fatalf("城镇会话应依次发送 179/0、179/10、179/11，实际 tree=%d god=%d incense=%d",
			sectTree.Load(), sectGod.Load(), sectIncense.Load())
	}
}

func TestStUnionRitualRoutine_CrossSessionFailed(t *testing.T) {
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("cross unavailable")
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("skip sect session in test")
	})
	defer restoreSect()
	defer sess.Close()

	err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("跨服会话失败应返回 CooldownError, got %v", err)
	}
}

// stUnionGodPanelWithRecords 构造 179/10 面板回包。
func stUnionGodPanelWithRecords(records []protocol.StUnionGodRecord) *protocol.Packet {
	return protocol.BuildStUnionGodInfoResultPacket(1, 100, 0, 0, records)
}

// TestStUnionRitualRoutine_SkipsIncenseWhenOfferedToday 验证 179/10 面板已记录
// 今日上香时不再发 179/11（服务端会对重复上香静默丢包），并清零丢包计数。
func TestStUnionRitualRoutine_SkipsIncenseWhenOfferedToday(t *testing.T) {
	var incenseCalls, fightCalls atomic.Int32
	now := time.Now()
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodInfo:
			_ = protocol.WritePacket(conn, stUnionGodPanelWithRecords([]protocol.StUnionGodRecord{
				{PlayerID: 999, Name: "同尘", Platform: "qq", Server: "s0",
					// 用 now 而非 now-1h：凌晨 00:xx 运行时 now-1h 会落到前一天，
					// 按自然日判定的「今日已上香」会误判为 false。
					A: 1, B: 34, Time: now.Unix()},
			}))
		case protocol.ActionIDStUnionGodIncense:
			incenseCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildStUnionIncenseResultPacket(
				protocol.StUnionIncenseSuccess, 34, 34, 0))
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskTimesUsed, 0, 0, 0, 0, 0}))
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("skip sect session in test")
	})
	defer restoreSect()
	defer sess.Close()

	// 预置一个历史丢包计数，验证「今日已上香」会将其清零。
	scheduler.NoteSilentDrop(sess, stUnionIncenseDropKey)
	if err := NewStUnionIncenseRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st_union_incense failed: %v", err)
	}
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if incenseCalls.Load() != 0 {
		t.Fatalf("今日已上香时不应再发 179/11, calls = %d", incenseCalls.Load())
	}
	if fightCalls.Load() != 1 {
		t.Fatalf("跳过上香后仍应继续魔神挑战, fights = %d", fightCalls.Load())
	}
	if got := scheduler.SilentDropCount(sess, stUnionIncenseDropKey); got != 0 {
		t.Fatalf("今日已上香应清零丢包计数, got %d", got)
	}
}

// TestStUnionRitualRoutine_AttemptsIncenseWhenOnlyOthersOffered 验证面板只有他人记录时
// 仍正常尝试 179/11，预检不能误伤未上香的情况。
func TestStUnionRitualRoutine_AttemptsIncenseWhenOnlyOthersOffered(t *testing.T) {
	var incenseCalls atomic.Int32
	now := time.Now()
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodInfo:
			_ = protocol.WritePacket(conn, stUnionGodPanelWithRecords([]protocol.StUnionGodRecord{
				{PlayerID: 1000, Name: "他人", Platform: "qq", Server: "s0",
					A: 1, B: 34, Time: now.Add(-time.Hour).Unix()},
			}))
		case protocol.ActionIDStUnionGodIncense:
			incenseCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildStUnionIncenseResultPacket(
				protocol.StUnionIncenseSuccess, 34, 34, 0))
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskTimesUsed, 0, 0, 0, 0, 0}))
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("skip sect session in test")
	})
	defer restoreSect()
	defer sess.Close()

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if incenseCalls.Load() != 1 {
		t.Fatalf("未上香时应尝试 179/11 一次, calls = %d", incenseCalls.Load())
	}
}

// TestStUnionRitualRoutine_SectSessionSkipsIncenseWhenOfferedToday 验证兜底城镇会话
// 的 179/10 面板也参与预检：今日已上香时不再发 179/11。
func TestStUnionRitualRoutine_SectSessionSkipsIncenseWhenOfferedToday(t *testing.T) {
	var sectIncense atomic.Int32
	now := time.Now()
	cross := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo, protocol.ActionIDStUnionGodInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
			// 179/11 跨服会话静默丢弃。
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskTimesUsed, 0, 0, 0, 0, 0}))
		}
	})
	town := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionGodInfo:
			_ = protocol.WritePacket(conn, stUnionGodPanelWithRecords([]protocol.StUnionGodRecord{
				{PlayerID: 999, Name: "同尘", Platform: "qq", Server: "s0",
					// 同上：避免凌晨跨日导致「今日已上香」预检失效。
					A: 1, B: 34, Time: now.Unix()},
			}))
		case protocol.ActionIDStUnionGodIncense:
			sectIncense.Add(1)
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return town, nil
	})
	defer restoreSect()
	defer cross.Close()
	defer town.Close()

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), cross, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if sectIncense.Load() != 0 {
		t.Fatalf("城镇会话面板显示今日已上香时不应再发 179/11, calls = %d", sectIncense.Load())
	}
}

// TestStUnionRitualRoutine_SkipsIncenseWhenActivityFinished 验证 179/0 首字节为
// 179/10 面板权威字段 incense_count/total_count：
// 不再调用 179/0 许愿树（其首字节是树等级而非结束状态）；
// 当 incense_count >= total_count 时即使历史记录无本角色名也直接跳过 179/11，并继续魔神挑战。
func TestStUnionRitualRoutine_UsesGodInfoCountNotTreeLevel(t *testing.T) {
	var treeCalls, godCalls, incenseCalls, fightCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionTreeInfo:
			treeCalls.Add(1)
		case protocol.ActionIDStUnionGodInfo:
			godCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.BuildStUnionGodInfoResultPacket(7, 102850, 1, 1, nil))
		case protocol.ActionIDStUnionGodIncense:
			incenseCalls.Add(1)
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskTimesUsed, 0, 0, 0, 0, 0}))
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	var sectOpened atomic.Int32
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		sectOpened.Add(1)
		return nil, errors.New("should not open sect session")
	})
	defer restoreSect()
	defer sess.Close()
	scheduler.ResetSilentDrops(sess, stUnionIncenseDropKey)

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st_union_incense failed: %v", err)
	}
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("st union ritual: %v", err)
	}
	if treeCalls.Load() != 0 {
		t.Fatalf("不应调用 179/0 许愿树接口, got %d", treeCalls.Load())
	}
	if godCalls.Load() != 1 || incenseCalls.Load() != 0 {
		t.Fatalf("incense_count==total_count 时应查神像 1 次且不发上香, god=%d incense=%d",
			godCalls.Load(), incenseCalls.Load())
	}
	if sectOpened.Load() != 0 {
		t.Fatalf("今日已上香不应打开仙盟城镇会话, calls=%d", sectOpened.Load())
	}
	if fightCalls.Load() != 1 {
		t.Fatalf("跳过上香后仍应继续魔神挑战, fights=%d", fightCalls.Load())
	}
	if got := scheduler.SilentDropCount(sess, stUnionIncenseDropKey); got != 0 {
		t.Fatalf("今日已上香不应计入静默丢包, got %d", got)
	}
}

// TestStUnionRitualRoutine_CachesNoFaction 验证未加入仙盟的角色在首次识别后
// 缓存 12 小时，后续启动批次不再空跑跨服/城镇探测。
func TestStUnionRitualRoutine_CachesNoFaction(t *testing.T) {
	// 单测禁用持久化，并清理共享 mock 角色的负缓存，避免污染其它用例。
	oldPath := stUnionNoFactionFilePath
	stUnionNoFactionFilePath = ""
	var cacheKey string
	t.Cleanup(func() {
		stUnionNoFactionFilePath = oldPath
		if cacheKey != "" {
			stUnionNoFactionUntil.Delete(cacheKey)
		}
	})
	var infoCalls, fightCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDStUnionGodInfo:
			// 上香面板无回包：模拟未加入仙盟时的跨服表现。
		case protocol.ActionIDStUnionTaskInfo:
			infoCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0}))
		case protocol.ActionIDStUnionTaskFight:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID,
				[]byte{protocol.StUnionTaskNotInUnion, 0, 0, 0, 0, 0}))
		}
	})
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()
	restoreSect := SetStUnionSectSessionOpenerForTest(func(_ context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("skip sect session in test")
	})
	defer restoreSect()
	defer sess.Close()
	cacheKey = sess.RoleID()

	// 首次执行：识别到「未加入仙盟」，写入负缓存。
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if fightCalls.Load() != 1 {
		t.Fatalf("首次应发起 1 次魔神挑战, got %d", fightCalls.Load())
	}
	infoBefore, fightBefore := infoCalls.Load(), fightCalls.Load()

	// 第二次执行：命中缓存，直接跳过且不再发任何协议。
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("second run err = %v, want ErrConditionNotMet", err)
	}
	if infoCalls.Load() != infoBefore || fightCalls.Load() != fightBefore {
		t.Fatalf("缓存期内不应再发协议, info %d->%d fight %d->%d",
			infoBefore, infoCalls.Load(), fightBefore, fightCalls.Load())
	}
}

// TestStUnionRitualRoutine_SkipsWhenStUnionClosed 验证仙盟功能(119)未开放时直接跳过，不建立跨服会话。
func TestStUnionRitualRoutine_SkipsWhenStUnionClosed(t *testing.T) {
	var openCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDPlayerGetFunctions {
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(nil))
		}
	})
	defer sess.Close()
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		openCalls.Add(1)
		return s, nil
	})
	defer restore()

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), sess, nil); !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("st_union_incense: want ErrConditionNotMet, got %v", err)
	}
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("仙盟功能未开放期望 ErrConditionNotMet, got %v", err)
	}
	if got := openCalls.Load(); got != 0 {
		t.Fatalf("仙盟功能未开放时不得建立跨服会话，实际调用 %d 次", got)
	}
}

// TestStUnionRitualRoutine_SkipsGodInfoWhenPowerFameClosed 验证仙盟(119)已开放但威望(145)未开放时，
// 跳过 179/0、179/10、179/11（消除 2×8s 静默丢包），同时继续检查 337 魔神挑战。
func TestStUnionRitualRoutine_SkipsGodInfoWhenPowerFameClosed(t *testing.T) {
	oldPath := stUnionNoFactionFilePath
	stUnionNoFactionFilePath = ""
	var cacheKey string
	t.Cleanup(func() {
		stUnionNoFactionFilePath = oldPath
		if cacheKey != "" {
			stUnionNoFactionUntil.Delete(cacheKey)
		}
	})

	var treeCalls, godCalls, incenseCalls, taskCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			// 开放 119(st_union)，未开放 145(PowerFame)
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{
				protocol.FunctionIDFaction,
			}))
		case protocol.ActionIDStUnionTreeInfo:
			treeCalls.Add(1)
		case protocol.ActionIDStUnionGodInfo:
			godCalls.Add(1)
		case protocol.ActionIDStUnionGodIncense:
			incenseCalls.Add(1)
		case protocol.ActionIDStUnionTaskInfo:
			taskCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}))
		case protocol.ActionIDStUnionTaskFight:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StUnionTaskNotInUnion, 0, 0, 0, 0, 0}))
		}
	})
	defer sess.Close()
	cacheKey = sess.RoleID()
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()

	if err := NewStUnionIncenseRoutine().Execute(context.Background(), sess, nil); !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("威望未开放时上香应返回 ErrConditionNotMet, got %v", err)
	}
	if err := NewStUnionGodRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if treeCalls.Load() != 0 || godCalls.Load() != 0 || incenseCalls.Load() != 0 {
		t.Fatalf("威望未开放时不得发送 179/0/10/11，实际 tree=%d god=%d incense=%d",
			treeCalls.Load(), godCalls.Load(), incenseCalls.Load())
	}
	if taskCalls.Load() != 1 {
		t.Fatalf("仍应查询 337 魔神面板，实际 %d 次", taskCalls.Load())
	}
}

func TestStUnionRitualRoutine_CoinOnlySkipsTicketBuy(t *testing.T) {
	oldPath := stUnionNoFactionFilePath
	stUnionNoFactionFilePath = ""
	var cacheKey string
	t.Cleanup(func() {
		stUnionNoFactionFilePath = oldPath
		if cacheKey != "" {
			stUnionNoFactionUntil.Delete(cacheKey)
		}
	})

	var buyCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket([]int32{
				protocol.FunctionIDFaction,
			}))
		case protocol.ActionIDStUnionTaskInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, make([]byte, 16)))
		case protocol.ActionIDStUnionTaskFight:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StUnionTaskNoTicket, 0, 0, 0, 0, 0}))
		case protocol.ActionIDStUnionTaskBuyTicket:
			buyCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.StUnionTaskSuccess}))
		}
	})
	defer sess.Close()
	cacheKey = sess.RoleID()
	restore := SetStUnionSessionOpenerForTest(func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})
	defer restore()

	if err := NewStUnionGodRoutine(StUnionRitualConfig{CoinOnly: true}).Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if got := buyCalls.Load(); got != 0 {
		t.Fatalf("coin_only 模式不得消耗道源购买挑战券, 实际 buyCalls=%d", got)
	}
}
