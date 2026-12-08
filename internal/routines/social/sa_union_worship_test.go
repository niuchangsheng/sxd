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
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// saWorshipPanelPayload 构造 419/1 面板回包（11 个 Int）。
// 字段顺序：left_coin_times, left_ingot_times, total_times, 其余为消耗/收益。
func saWorshipPanelPayload(leftCoin, leftIngot, total int32) []byte {
	w := protocol.NewWriter()
	w.WriteInt32(leftCoin)
	w.WriteInt32(leftIngot)
	w.WriteInt32(total)
	for i := 3; i < 11; i++ {
		w.WriteInt32(0)
	}
	return w.Bytes()
}

// stubSaUnionWorshipTown 替换仙盟城镇会话构造器，并在用例结束时恢复。
func stubSaUnionWorshipTown(t *testing.T,
	opener func(context.Context, *client.RoleSession) (*client.RoleSession, error)) {
	t.Helper()
	prev := openSaUnionWorshipTownSession
	openSaUnionWorshipTownSession = opener
	t.Cleanup(func() { openSaUnionWorshipTownSession = prev })
}

func TestSaUnionWorshipRoutine_FailureCooldown(t *testing.T) {
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("未加入仙盟")
	})
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 0, 1)))
		case protocol.ActionIDSaUnionWorship:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultFailed, 0, 0}))
		}
	})
	defer sess.Close()

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("膜拜失败应返回 CooldownError, 实际: %v", err)
	}
}

// TestSaUnionWorshipRoutine_BusinessFailureNotCounted 验证服务端返回明确结果码
// 时属于业务失败，不应计入静默丢包退避。
func TestSaUnionWorshipRoutine_BusinessFailureNotCounted(t *testing.T) {
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("未加入仙盟")
	})
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 0, 1)))
		case protocol.ActionIDSaUnionWorship:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultFailed, 0, 0}))
		}
	})
	defer sess.Close()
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

func TestSaUnionWorshipRoutine_Success(t *testing.T) {
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("未加入仙盟")
	})
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(1, 0, 1)))
		case protocol.ActionIDSaUnionWorship:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultSuccess, 0, 0}))
		}
	})
	defer sess.Close()

	if err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("膜拜成功不应报错: %v", err)
	}
}

// TestSaUnionWorshipRoutine_ActivityClosed 面板总次数为 0 且角色未加入圣盟：
// 不发送必然失败（FAILED=8）的膜拜写请求，12 小时后复查。
func TestSaUnionWorshipRoutine_ActivityClosed(t *testing.T) {
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("未加入仙盟")
	})
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
		case protocol.ActionIDSaUnionPlayerInfo:
			w := protocol.NewWriter()
			w.WriteInt32(0)
			w.WriteString("")
			w.WriteInt16(0)
			w.WriteInt16(0)
			w.WriteInt16(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionPlayerInfo, w.Bytes()))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("活动未开放应返回 CooldownError, 实际: %v", err)
	}
	if d := time.Until(cd.Until); d < 11*time.Hour || d > 13*time.Hour {
		t.Fatalf("未加入圣盟应冷却约 12 小时, 实际: %v", d)
	}
	if n := worshipCalls.Load(); n != 0 {
		t.Fatalf("活动未开放时不应发送膜拜请求, got %d 次", n)
	}
}

// TestSaUnionWorshipRoutine_ActivityClosedJoinedUnion 面板总次数为 0 但已加入圣盟：
// 说明祭祀当前时段未开放，6 小时后重试。
func TestSaUnionWorshipRoutine_ActivityClosedJoinedUnion(t *testing.T) {
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("未加入仙盟")
	})
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
		case protocol.ActionIDSaUnionPlayerInfo:
			w := protocol.NewWriter()
			w.WriteInt32(88)
			w.WriteString("烟雨圣盟")
			w.WriteInt16(3)
			w.WriteInt16(7)
			w.WriteInt16(42)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionPlayerInfo, w.Bytes()))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("活动未开放应返回 CooldownError, 实际: %v", err)
	}
	if d := time.Until(cd.Until); d < 5*time.Hour || d > 7*time.Hour {
		t.Fatalf("已入圣盟但祭祀未开放应冷却约 6 小时, 实际: %v", d)
	}
	if n := worshipCalls.Load(); n != 0 {
		t.Fatalf("活动未开放时不应发送膜拜请求, got %d 次", n)
	}
}

// TestSaUnionWorshipRoutine_NoCoinTimes 铜钱次数已用完：不发膜拜请求，等次日刷新。
func TestSaUnionWorshipRoutine_NoCoinTimes(t *testing.T) {
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return nil, errors.New("未加入仙盟")
	})
	var worshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(0, 0, 3)))
		case protocol.ActionIDSaUnionWorship:
			worshipCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("次数用完应正常结束: %v", err)
	}
	if n := worshipCalls.Load(); n != 0 {
		t.Fatalf("次数用完不应发送膜拜请求, got %d 次", n)
	}
}

// TestSaUnionWorshipRoutine_UsesSectTownSession 仙盟城镇会话可用时，面板与膜拜
// 都走城镇会话；主服会话不应再收到膜拜写请求。
func TestSaUnionWorshipRoutine_UsesSectTownSession(t *testing.T) {
	var townWorshipCalls atomic.Int32
	town := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, saWorshipPanelPayload(2, 0, 3)))
		case protocol.ActionIDSaUnionWorship:
			townWorshipCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorship, []byte{protocol.SaUnionWorshipResultSuccess, 0, 0}))
		}
	})
	defer town.Close()
	// 模拟真实子会话：生命周期绑定在传入 ctx 上，ctx 取消即关闭。
	// 若例行任务把建会话用的短期 ctx 提前 cancel，这里会立刻关闭，
	// 面板请求将返回 "session is closed"。
	stubSaUnionWorshipTown(t, func(ctx context.Context, _ *client.RoleSession) (*client.RoleSession, error) {
		go func() {
			<-ctx.Done()
			town.Close()
		}()
		return town, nil
	})

	var mainWorshipCalls atomic.Int32
	sess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
		case protocol.ActionIDSaUnionWorship:
			mainWorshipCalls.Add(1)
		}
	})
	defer sess.Close()

	if err := NewSaUnionWorshipRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("城镇会话膜拜成功不应报错: %v", err)
	}
	if n := townWorshipCalls.Load(); n != 1 {
		t.Fatalf("应通过仙盟城镇会话膜拜 1 次, got %d", n)
	}
	if n := mainWorshipCalls.Load(); n != 0 {
		t.Fatalf("主服会话不应发送膜拜请求, got %d", n)
	}
}

// TestSaUnionWorshipRoutine_ActivityClosedUsesMainSessionForMembership 验证仙盟城镇
// 面板总次数为 0 时，413/4 圣盟成员查询走主服会话而非城镇会话（避免城镇服 8s 超时）。
func TestSaUnionWorshipRoutine_ActivityClosedUsesMainSessionForMembership(t *testing.T) {
	var townMembershipCalls, mainMembershipCalls atomic.Int32
	town := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionWorshipPanel:
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
		case protocol.ActionIDSaUnionPlayerInfo:
			townMembershipCalls.Add(1)
			// 模拟城镇服不响应 413/4
		}
	})
	defer town.Close()

	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return town, nil
	})

	mainSess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionPlayerInfo:
			mainMembershipCalls.Add(1)
			w := protocol.NewWriter()
			w.WriteInt32(0)
			w.WriteString("")
			w.WriteInt16(0)
			w.WriteInt16(0)
			w.WriteInt16(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(
				protocol.ActionIDSaUnionPlayerInfo, w.Bytes()))
		}
	})
	defer mainSess.Close()

	err := NewSaUnionWorshipRoutine().Execute(context.Background(), mainSess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("应返回 CooldownError, got %v", err)
	}
	if d := time.Until(cd.Until); d < 11*time.Hour || d > 13*time.Hour {
		t.Fatalf("未加入圣盟应冷却约 12 小时, got %v", d)
	}
	if townMembershipCalls.Load() != 0 {
		t.Fatalf("413/4 不应发往仙盟城镇会话, got %d", townMembershipCalls.Load())
	}
	if mainMembershipCalls.Load() != 1 {
		t.Fatalf("413/4 应通过主服会话查询 1 次, got %d", mainMembershipCalls.Load())
	}
}

// TestSaUnionWorshipRoutine_MembershipProbeMutedAfterDrop 回归验证：
// 主服 413/4 探测无回包后，6 小时内同角色再次遇到全 0 面板时跳过 413/4，不再重复超时。
func TestSaUnionWorshipRoutine_MembershipProbeMutedAfterDrop(t *testing.T) {
	var mainProbeCalls atomic.Int32
	stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		town := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
			if pkt.ActionID == protocol.ActionIDSaUnionWorshipPanel {
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
			}
		})
		t.Cleanup(town.Close)
		return town, nil
	})

	mainSess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		if pkt.ActionID == protocol.ActionIDSaUnionPlayerInfo {
			mainProbeCalls.Add(1)
			// 模拟主服静默丢弃 413/4
		}
	})
	defer mainSess.Close()
	t.Cleanup(func() { saUnionMembershipProbeMuted.Delete(mainSess.RoleID()) })

	ctx := kit.WithTimeoutOverride(context.Background(), 50*time.Millisecond)
	for i := 0; i < 2; i++ {
		err := NewSaUnionWorshipRoutine().Execute(ctx, mainSess, nil)
		var cd *scheduler.CooldownError
		if !errors.As(err, &cd) {
			t.Fatalf("round %d: 期望 CooldownError, got %v", i, err)
		}
	}
	if got := mainProbeCalls.Load(); got != 1 {
		t.Fatalf("413/4 首次无回包后应缓存静默，仅探测 1 次, got %d", got)
	}
}

// TestSaUnionWorshipRoutine_UsesSectMainInfoAllianceAvoids413Drop 验证仙盟城镇面板全 0 时，
// 优先在已打开的城镇会话上查询 572/1 (SectMainInfo.AllianceID) 并缓存，彻底不发会静默丢包的主服 413/4。
func TestSaUnionWorshipRoutine_UsesSectMainInfoAllianceAvoids413Drop(t *testing.T) {
	buildSectMainInfoPayload := func(sectID, allianceID int32) []byte {
		w := protocol.NewWriter()
		w.WriteUint8(0)       // result=0
		w.WriteInt32(sectID)  // self_sect_id
		w.WriteInt32(1)       // self_job_id
		w.WriteString("烟雨阁") // sect_name
		w.WriteInt32(10)      // sect_level
		w.WriteInt32(0).WriteInt32(0).WriteInt32(0) // exp, salary, pos_id
		w.WriteString("").WriteString("")           // stunt, purpose
		w.WriteInt32(0).WriteInt32(0)               // create_ts, leader_app_id
		w.WriteString("").WriteString("")           // leader_name, creater_name
		for i := 0; i < 6; i++ {
			w.WriteInt32(0)
		}
		w.WriteUint16(0)         // top players count = 0
		w.WriteInt32(allianceID) // alliance_id
		w.WriteInt32(1)          // sect_scene
		return w.Bytes()
	}

	for _, tc := range []struct {
		name       string
		allianceID int32
		wantMin    time.Duration
		wantMax    time.Duration
	}{
		{name: "已加入圣盟活动未开放6h", allianceID: 12, wantMin: 5 * time.Hour, wantMax: 7 * time.Hour},
		{name: "未加入圣盟12h", allianceID: 0, wantMin: 11 * time.Hour, wantMax: 13 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var main413Calls, town572Calls atomic.Int32
			stubSaUnionWorshipTown(t, func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
				town := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
					switch pkt.ActionID {
					case protocol.ActionIDSaUnionWorshipPanel:
						_ = protocol.WritePacket(conn, protocol.NewPacket(
							protocol.ActionIDSaUnionWorshipPanel, make([]byte, 44)))
					case 0x023C0001:
						town572Calls.Add(1)
						_ = protocol.WritePacket(conn, protocol.NewPacket(0x023C0001, buildSectMainInfoPayload(20, tc.allianceID)))
					}
				})
				saUnionTownSectID.Store(town, int32(20))
				t.Cleanup(func() {
					saUnionTownSectID.Delete(town)
					town.Close()
				})
				return town, nil
			})

			mainSess := newSocialOpenMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
				if pkt.ActionID == protocol.ActionIDSaUnionPlayerInfo {
					main413Calls.Add(1)
				}
			})
			defer mainSess.Close()
			sectAllianceCache.Delete(mainSess.RoleID())
			t.Cleanup(func() { sectAllianceCache.Delete(mainSess.RoleID()) })

			err := NewSaUnionWorshipRoutine().Execute(context.Background(), mainSess, nil)
			var cd *scheduler.CooldownError
			if !errors.As(err, &cd) {
				t.Fatalf("期望 CooldownError, got %v", err)
			}
			if d := time.Until(cd.Until); d < tc.wantMin || d > tc.wantMax {
				t.Fatalf("冷却时间 = %v, want [%v, %v]", d, tc.wantMin, tc.wantMax)
			}
			if town572Calls.Load() != 1 {
				t.Fatalf("应通过城镇会话查询 572/1 一次，实际 %d 次", town572Calls.Load())
			}
			if main413Calls.Load() != 0 {
				t.Fatalf("不应再向主服发 413/4，实际 %d 次", main413Calls.Load())
			}
		})
	}
}
