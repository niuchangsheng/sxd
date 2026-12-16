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

func setupSaUnionTowerMock(t *testing.T, handler func(net.Conn, *protocol.Packet)) *client.RoleSession {
	t.Helper()
	oldInterval := saUnionTowerFightInterval
	oldCD := saUnionTowerCDRetryDelay
	oldOpen := openSaUnionTowerSaint
	saUnionTowerFightInterval = 0
	saUnionTowerCDRetryDelay = 0

	saSess := newSocialOpenMockSession(t, handler)
	mainSess := newSocialOpenMockSession(t, nil)
	openSaUnionTowerSaint = func(context.Context, *client.RoleSession) (*client.RoleSession, error) {
		return saSess, nil
	}
	t.Cleanup(func() {
		saUnionTowerFightInterval = oldInterval
		saUnionTowerCDRetryDelay = oldCD
		openSaUnionTowerSaint = oldOpen
		saSess.Close()
		mainSess.Close()
	})
	return mainSess
}

func TestSaUnionTowerRoutine_SecretLayerTenFights(t *testing.T) {
	var secretFights, normalFights atomic.Int32
	var hasFight int32

	sess := setupSaUnionTowerMock(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionTowerInfo:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerInfoResultPacket(protocol.SaUnionTowerInfo{Level: 51}))
		case protocol.ActionIDSaUnionTowerFightPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightPanelResultPacket(protocol.SaUnionTowerFightPanel{
				SaUnionLevel: 10, MaxFightCount: 10, Level: 51, HasFightCount: hasFight,
			}))
		case protocol.ActionIDSaUnionTowerSecretPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerSecretPanelResultPacket(protocol.SaUnionTowerSecretPanel{
				SaUnionLevel: 10, MaxFightCount: 10, HasFightCount: hasFight, KillMonsterCount: 26998 + hasFight*120,
			}))
		case protocol.ActionIDSaUnionTowerFightSecret:
			secretFights.Add(1)
			hasFight++
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightResultPacket(
				protocol.ActionIDSaUnionTowerFightSecret, protocol.SaUnionTowerResultSuccess, 120))
		case protocol.ActionIDSaUnionTowerFight:
			normalFights.Add(1)
		}
	})

	err := NewSaUnionTowerRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if secretFights.Load() != 10 || normalFights.Load() != 0 {
		t.Fatalf("secret=%d normal=%d, want 10 and 0", secretFights.Load(), normalFights.Load())
	}
}

func TestSaUnionTowerRoutine_NormalLayerSwitchesToSecretOnCompleteAll(t *testing.T) {
	var normalFights, secretFights atomic.Int32
	var hasFight int32 = 8

	sess := setupSaUnionTowerMock(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionTowerInfo:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerInfoResultPacket(protocol.SaUnionTowerInfo{Level: 50}))
		case protocol.ActionIDSaUnionTowerFightPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightPanelResultPacket(protocol.SaUnionTowerFightPanel{
				SaUnionLevel: 10, MaxFightCount: 10, Level: 50, HasFightCount: hasFight, KillMonsterCount: 14900,
			}))
		case protocol.ActionIDSaUnionTowerFight:
			n := normalFights.Add(1)
			if n == 1 {
				hasFight++
				_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightResultPacket(
					protocol.ActionIDSaUnionTowerFight, protocol.SaUnionTowerResultSuccess, 100))
			} else {
				_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightResultPacket(
					protocol.ActionIDSaUnionTowerFight, protocol.SaUnionTowerResultCompleteAll, 0))
			}
		case protocol.ActionIDSaUnionTowerSecretPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerSecretPanelResultPacket(protocol.SaUnionTowerSecretPanel{
				SaUnionLevel: 10, MaxFightCount: 10, HasFightCount: hasFight,
			}))
		case protocol.ActionIDSaUnionTowerFightSecret:
			secretFights.Add(1)
			hasFight++
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightResultPacket(
				protocol.ActionIDSaUnionTowerFightSecret, protocol.SaUnionTowerResultSuccess, 95))
		}
	})

	err := NewSaUnionTowerRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if normalFights.Load() != 2 || secretFights.Load() != 1 {
		t.Fatalf("normal=%d secret=%d, want 2 and 1", normalFights.Load(), secretFights.Load())
	}
}

func TestSaUnionTowerRoutine_ExhaustedSkipsFight(t *testing.T) {
	var fights atomic.Int32
	sess := setupSaUnionTowerMock(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionTowerInfo:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerInfoResultPacket(protocol.SaUnionTowerInfo{Level: 51}))
		case protocol.ActionIDSaUnionTowerFightPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightPanelResultPacket(protocol.SaUnionTowerFightPanel{
				SaUnionLevel: 10, MaxFightCount: 10, Level: 51, HasFightCount: 10,
			}))
		case protocol.ActionIDSaUnionTowerSecretPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerSecretPanelResultPacket(protocol.SaUnionTowerSecretPanel{
				SaUnionLevel: 10, MaxFightCount: 10, HasFightCount: 10,
			}))
		case protocol.ActionIDSaUnionTowerFight, protocol.ActionIDSaUnionTowerFightSecret:
			fights.Add(1)
		}
	})

	err := NewSaUnionTowerRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("err = %v, want ErrAttemptsExhausted", err)
	}
	if fights.Load() != 0 {
		t.Fatalf("expected 0 fights, got %d", fights.Load())
	}
}

func TestSaUnionTowerRoutine_NotBuiltCooldown(t *testing.T) {
	var panelCalls atomic.Int32
	sess := setupSaUnionTowerMock(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionTowerInfo:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerInfoResultPacket(protocol.SaUnionTowerInfo{Level: 0}))
		case protocol.ActionIDSaUnionTowerFightPanel:
			panelCalls.Add(1)
		}
	})

	err := NewSaUnionTowerRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("err = %v, want CooldownError", err)
	}
	if panelCalls.Load() != 0 {
		t.Fatalf("expected 0 panel calls, got %d", panelCalls.Load())
	}
}

func TestSaUnionTowerRoutine_CDTimeAndJoinToday(t *testing.T) {
	sess := setupSaUnionTowerMock(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionTowerInfo:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerInfoResultPacket(protocol.SaUnionTowerInfo{Level: 51}))
		case protocol.ActionIDSaUnionTowerFightPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightPanelResultPacket(protocol.SaUnionTowerFightPanel{
				SaUnionLevel: 10, MaxFightCount: 10, Level: 51, HasFightCount: 0,
			}))
		case protocol.ActionIDSaUnionTowerSecretPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerSecretPanelResultPacket(protocol.SaUnionTowerSecretPanel{
				SaUnionLevel: 10, MaxFightCount: 10, HasFightCount: 0,
			}))
		case protocol.ActionIDSaUnionTowerFightSecret:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightResultPacket(
				protocol.ActionIDSaUnionTowerFightSecret, protocol.SaUnionTowerResultCDTime, 0))
		}
	})
	var cd *scheduler.CooldownError
	if err := NewSaUnionTowerRoutine().Execute(context.Background(), sess, nil); !errors.As(err, &cd) {
		t.Fatalf("CD err = %v, want CooldownError", err)
	}

	sess2 := setupSaUnionTowerMock(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDSaUnionTowerInfo:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerInfoResultPacket(protocol.SaUnionTowerInfo{Level: 51}))
		case protocol.ActionIDSaUnionTowerFightPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightPanelResultPacket(protocol.SaUnionTowerFightPanel{
				SaUnionLevel: 10, MaxFightCount: 10, Level: 51, HasFightCount: 0,
			}))
		case protocol.ActionIDSaUnionTowerSecretPanel:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerSecretPanelResultPacket(protocol.SaUnionTowerSecretPanel{
				SaUnionLevel: 10, MaxFightCount: 10, HasFightCount: 0,
			}))
		case protocol.ActionIDSaUnionTowerFightSecret:
			_ = protocol.WritePacket(conn, protocol.BuildSaUnionTowerFightResultPacket(
				protocol.ActionIDSaUnionTowerFightSecret, protocol.SaUnionTowerResultJoinToday, 0))
		}
	})
	if err := NewSaUnionTowerRoutine().Execute(context.Background(), sess2, nil); !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("JoinToday err = %v, want ErrAttemptsExhausted", err)
	}
}
