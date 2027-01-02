package pvp

import (
	"testing"
	"time"

	"sxd-pie-ng/internal/protocol"
)

func TestNextWorldBossWakeTime(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2027, 1, 2, 14, 0, 0, 0, loc)

	t.Run("all finished triggers next-day sleep", func(t *testing.T) {
		bosses := []protocol.WorldBossEntry{
			{BossID: 1, State: protocol.WorldBossStateOver, StartTime: 10 * 3600},
			{BossID: 2, State: protocol.WorldBossStateKilled, StartTime: 12 * 3600},
		}
		wake, allDone := nextWorldBossWakeTime(bosses, now)
		if !allDone || !wake.IsZero() {
			t.Fatalf("expected allDone=true wake=zero, got allDone=%v wake=%v", allDone, wake)
		}
	})

	t.Run("sec-of-day StartTime wakes 30s early", func(t *testing.T) {
		bosses := []protocol.WorldBossEntry{
			{BossID: 1, State: protocol.WorldBossStateOver, StartTime: 10 * 3600},
			{BossID: 2, State: protocol.WorldBossStateWillOpen, StartTime: 15*3600 + 50*60}, // 15:50:00
			{BossID: 3, State: protocol.WorldBossStateWillOpen, StartTime: 21 * 3600},
		}
		wake, allDone := nextWorldBossWakeTime(bosses, now)
		want := time.Date(2027, 1, 2, 15, 49, 30, 0, loc)
		if allDone || !wake.Equal(want) {
			t.Fatalf("got wake=%v allDone=%v, want wake=%v allDone=false", wake, allDone, want)
		}
	})

	t.Run("unix timestamp StartTime clamped to 6h max", func(t *testing.T) {
		later := now.Add(8 * time.Hour)
		bosses := []protocol.WorldBossEntry{
			{BossID: 3, State: protocol.WorldBossStateWillOpen, StartTime: int32(later.Unix())},
		}
		wake, allDone := nextWorldBossWakeTime(bosses, now)
		want := now.Add(6 * time.Hour)
		if allDone || !wake.Equal(want) {
			t.Fatalf("got wake=%v allDone=%v, want wake=%v allDone=false", wake, allDone, want)
		}
	})

	t.Run("imminent boss clamped to 1m min", func(t *testing.T) {
		soon := now.Add(40 * time.Second)
		bosses := []protocol.WorldBossEntry{
			{BossID: 3, State: protocol.WorldBossStateWillOpen, StartTime: int32(soon.Unix())},
		}
		wake, allDone := nextWorldBossWakeTime(bosses, now)
		want := now.Add(time.Minute)
		if allDone || !wake.Equal(want) {
			t.Fatalf("got wake=%v allDone=%v, want wake=%v allDone=false", wake, allDone, want)
		}
	})
}

func TestWorldBossRoutine_Interval(t *testing.T) {
	if got := NewWorldBossRoutine().Interval(); got != 30*time.Minute {
		t.Fatalf("world_boss interval = %v, want 30m", got)
	}
}
