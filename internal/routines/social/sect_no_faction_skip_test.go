package social

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

// TestSectRoutines_SkipWhenNoFactionCached 验证「未加入仙盟」负缓存（由 337 的
// StUnionTaskNotInUnion 写入）被所有仙盟例程共享：命中缓存时不得再发起任何
// 仙盟探测（否则未加入仙盟的角色每轮都要为每个例程空等一次面板超时）。
func TestSectRoutines_SkipWhenNoFactionCached(t *testing.T) {
	oldPath := stUnionNoFactionFilePath
	stUnionNoFactionFilePath = ""
	var packets atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		packets.Add(1)
	})
	defer sess.Close()
	key := sess.RoleID()
	stUnionNoFactionUntil.Store(key, time.Now().Add(time.Hour))
	t.Cleanup(func() {
		stUnionNoFactionUntil.Delete(key)
		stUnionNoFactionFilePath = oldPath
	})

	routines := []scheduler.ActivityRoutine{
		NewStUnionRitualRoutine(),
		NewGuildActivitiesRoutine(),
		NewSaUnionWorshipRoutine(),
		NewSectMonsterRoutine(),
	}
	for _, r := range routines {
		err := r.Execute(context.Background(), sess, nil)
		if !errors.Is(err, scheduler.ErrConditionNotMet) {
			t.Fatalf("%s: err = %v, want ErrConditionNotMet", r.Name(), err)
		}
	}
	if n := packets.Load(); n != 0 {
		t.Fatalf("缓存期内不应发送任何协议, got %d 个请求", n)
	}
}