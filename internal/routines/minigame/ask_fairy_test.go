package minigame

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestAskFairyRoutine_InfoSilentDropCooldown(t *testing.T) {
	sess := newMinigameMockSession(t, func(net.Conn, *protocol.Packet) {
		// 问灵信息查询模拟服务端静默丢包：不回包。
	})
	defer sess.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	err := NewAskFairyRoutine().Execute(ctx, sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("问灵状态无回包应返回 CooldownError, 实际: %v", err)
	}
}

func TestAskFairyRoutine_FailedResultReturns6hCooldown(t *testing.T) {
	var gainCalls int
	sess := newMinigameMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDAskFairyInfo:
			_ = protocol.WritePacket(conn, protocol.BuildAskFairyInfoResultPacket(protocol.AskFairyInfo{
				HasGainAward: 1,
				MaxAskNum:    1,
				HasAskNum:    0,
				CurLevel:     1,
				LeftDay:      42,
				RandomAwards: []protocol.AskFairyRandomAward{{AwardID: 8, ItemID: 2263, ItemCount: 10}},
			}))
		case protocol.ActionIDAskFairyLevelAward:
			_ = protocol.WritePacket(conn, protocol.BuildAskFairyActionResultPacket(pkt.ActionID, protocol.AskFairyResultNotEnoughDay))
		case protocol.ActionIDAskFairyDo:
			_ = protocol.WritePacket(conn, protocol.BuildAskFairyActionResultPacket(pkt.ActionID, protocol.AskFairyResultFailed))
		case protocol.ActionIDAskFairyGain:
			gainCalls++
			_ = protocol.WritePacket(conn, protocol.BuildAskFairyActionResultPacket(pkt.ActionID, protocol.AskFairyResultSuccess))
		}
	})
	defer sess.Close()

	err := NewAskFairyRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("AskFairyResultFailed(3) 应返回 CooldownError, got %v", err)
	}
	if rem := time.Until(cd.Until); rem < 5*time.Hour+55*time.Minute || rem > 6*time.Hour+5*time.Second {
		t.Fatalf("cooldown remaining = %v, want ~6h", rem)
	}
	if gainCalls != 0 {
		t.Fatalf("问灵未成功时不应调用领奖，实际调用 %d 次", gainCalls)
	}
}
