package daily

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func TestDailyGiftSplitRoutines_SilentDropCooldown(t *testing.T) {
	sess := newDailyMockSession(t, func(net.Conn, *protocol.Packet) {
		// 模拟服务端静默丢包。
	})
	defer sess.Close()

	for _, r := range []scheduler.ActivityRoutine{
		NewCampSalaryRoutine(),
		NewSealSoulStoneRoutine(),
		NewPCClientGiftRoutine(),
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		err := r.Execute(ctx, sess, nil)
		cancel()
		var cd *scheduler.CooldownError
		if !errors.As(err, &cd) {
			t.Fatalf("%s 无回包应返回 CooldownError, 实际: %v", r.Name(), err)
		}
	}
}
