package social

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

// saWorshipPanelPayload 构造 419/1 面板回包（11 个 Int）。
// 字段顺序：left_coin_times, left_ingot_times, total_times, coin_cost, ...
func saWorshipPanelPayload(leftCoin, leftIngot, total, coinCost int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(leftCoin)
	w.WriteInt32(leftIngot)
	w.WriteInt32(total)
	w.WriteInt32(coinCost)
	for i := 4; i < 11; i++ {
		w.WriteInt32(0)
	}
	return w.Bytes()
}

// stubSaUnionWorshipSaint 替换圣域跨服会话构造器，并在用例结束时恢复。
func stubSaUnionWorshipSaint(t *testing.T,
	opener func(context.Context, *client.RoleSession) (*client.RoleSession, error)) {
	t.Helper()
	prev := openSaUnionWorshipSaintSession
	openSaUnionWorshipSaintSession = opener
	t.Cleanup(func() { openSaUnionWorshipSaintSession = prev })
}

func seedRichCoins(sess *client.RoleSession) {
	sess.UpdatePlayerState(func(ps *client.PlayerState) {
		ps.Coins = 100_000_000
	})
}

func TestSaUnionWorshipRoutine_UsesSaintAreaSessionAndSucceeds(t *testing.T) {
	var saPanelCalls, saWorshipCalls atomic.Int32
	sa := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			n := saPanelCalls.Add(1)
			left := int32(2) - (n - 1)
			if left < 0 {
				left = 0
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(left, 3, 21, 5000000)))
		case protocol.ActionIDSaUnionWorship:
			if len(pkt.Payload) < 1 || pkt.Payload[0] != protocol.SaUnionWorshipUseCoin {
				t.Errorf("必须仅使用铜钱档 (0), got %v", pkt.Payload)
			}
			saWorshipCalls.Add(1)
			w := protocol.NewWriter()
			w.WriteUint8(protocol.SaUnionWorshipResultSuccess)
			w.WriteUint16(1)
			w.WriteInt32(1740).WriteInt32(10)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDSaUnionWorship, w.Bytes()))
		}
	})
	defer sa.Close()

	// 模拟真实圣域子会话：生命周期绑定在传入 ctx 上，ctx 提前取消即关闭。
	stubSaUnionWorshipSaint(t, func(ctx context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		go func() {
			<-ctx.Done()
			sa.Close()
		}()
		return sa, nil
	})

	var mainWorshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDSaUnionWorship {
			mainWorshipCalls.Add(1)
		}
	})
	seedRichCoins(sess)
	defer sess.Close()

	if err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("圣域会话祭祀成功不应报错: %v", err)
	}
	if n := saWorshipCalls.Load(); n != 2 {
		t.Fatalf("left_coin_times=2 应连续完成 2 次铜钱祭祀, got %d", n)
	}
	if n := mainWorshipCalls.Load(); n != 0 {
		t.Fatalf("主服不应收到 419/2 祭祀请求, got %d", n)
	}
}

// 周一刚重置 total_times=0 但 left_coin_times=1 时仍应正常祭祀（修复旧代码误判）。
func TestSaUnionWorshipRoutine_MondayZeroTotalStillWorships(t *testing.T) {
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 3, 0, 5000000)))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultSuccess, 0, 0}))
		}
	})
	seedRichCoins(sess)
	defer sess.Close()
	stubSaUnionWorshipSaint(t, func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})

	if err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("周一首祭不应报错: %v", err)
	}
	if worshipCalls.Load() != 1 {
		t.Fatalf("周一首祭应执行 1 次, got %d", worshipCalls.Load())
	}
}

func TestSaUnionWorshipRoutine_FailureCooldownAndNotCountedAsDrop(t *testing.T) {
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 3, 21, 5000000)))
		case protocol.ActionIDSaUnionWorship:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultFailed}))
		}
	})
	seedRichCoins(sess)
	defer sess.Close()
	stubSaUnionWorshipSaint(t, func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})

	scheduler.ResetSilentDrops(sess, "sa_union_worship")
	for i := 0; i < 3; i++ {
		err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
		var cd *scheduler.CooldownError
		if !errors.As(err, &cd) {
			t.Fatalf("第 %d 轮业务失败应返回 CooldownError, got %v", i+1, err)
		}
	}
	if n := scheduler.SilentDropCount(sess, "sa_union_worship"); n != 0 {
		t.Fatalf("业务失败不应计入静默丢包, got %d", n)
	}
}

func TestSaUnionWorshipRoutine_UnavailableAllZeroPanel(t *testing.T) {
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
		}
	})
	defer sess.Close()
	stubSaUnionWorshipSaint(t, func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("全零面板应返回 CooldownError, got %v", err)
	}
	if worshipCalls.Load() != 0 {
		t.Fatalf("全零面板不应发起祭祀, got %d", worshipCalls.Load())
	}
}

func TestSaUnionWorshipRoutine_NoCoinTimesDoneForToday(t *testing.T) {
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(0, 3, 21, 5000000)))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
		}
	})
	defer sess.Close()
	stubSaUnionWorshipSaint(t, func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})

	if err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("铜钱次数已用完应正常结束, got %v", err)
	}
	if worshipCalls.Load() != 0 {
		t.Fatalf("铜钱次数已用完不应发起祭祀, got %d", worshipCalls.Load())
	}
}

func TestSaUnionWorshipRoutine_SaintAreaMissingReturnsConditionNotMet(t *testing.T) {
	sess := newSocialOpenMockSession(t, func(net.Conn, *protocol.Packet) {})
	defer sess.Close()
	stubSaUnionWorshipSaint(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, client.ErrSaintAreaCredentialMissing
	})

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrConditionNotMet) {
		t.Fatalf("圣域凭据缺失应返回 ErrConditionNotMet, got %v", err)
	}
}

func TestSaUnionWorshipRoutine_BagFullAndNoCoin(t *testing.T) {
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 3, 21, 5000000)))
		case protocol.ActionIDSaUnionWorship:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultPackFull}))
		}
	})
	seedRichCoins(sess)
	defer sess.Close()
	stubSaUnionWorshipSaint(t, func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrBagFull) {
		t.Fatalf("背包满应返回 ErrBagFull, got %v", err)
	}
}

func TestSaUnionWorshipRoutine_InsufficientCoinsSkips(t *testing.T) {
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 3, 21, 5000000)))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
		}
	})
	defer sess.Close() // 默认铜钱 1,000,000 < 5,000,000
	stubSaUnionWorshipSaint(t, func(_ context.Context, s *client.RoleSession) (*client.RoleSession, error) {
		return s, nil
	})

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("铜钱不足应返回 CooldownError, got %v", err)
	}
	if worshipCalls.Load() != 0 {
		t.Fatalf("铜钱不足不应发起祭祀, got %d", worshipCalls.Load())
	}
}
