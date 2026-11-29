package dungeon

import (
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
)

// TestStoryMissionBreaker_HoldAfterStrikes 验证同一关卡连续 3 次在途断链后
// 进入 6 小时暂停，成功受理后计数清零。
func TestStoryMissionBreaker_HoldAfterStrikes(t *testing.T) {
	b := &storyMissionBreaker{
		strikes: make(map[string]int),
		holds:   make(map[string]time.Time),
	}
	sess := client.NewRoleSession(client.SessionConfig{RoleID: "s1-test", ServerAddr: "mock"})
	key := storyMissionGuardKey(sess, 663)

	if _, held := b.holdUntil(key); held {
		t.Fatal("初始不应处于暂停")
	}
	for i := 1; i <= 2; i++ {
		if until := b.noteDisconnect(key); !until.IsZero() {
			t.Fatalf("第 %d 次断链不应触发暂停", i)
		}
	}
	until := b.noteDisconnect(key)
	if until.IsZero() {
		t.Fatal("第 3 次断链应触发暂停")
	}
	if got, held := b.holdUntil(key); !held || !got.Equal(until) {
		t.Fatalf("暂停截止时间不匹配: held=%v got=%v want=%v", held, got, until)
	}

	// 暂停到期后自动恢复。
	b.mu.Lock()
	b.holds[key] = time.Now().Add(-time.Second)
	b.mu.Unlock()
	if _, held := b.holdUntil(key); held {
		t.Fatal("暂停到期后不应再拦截")
	}

	// 成功受理会清零计数：reset 后需重新累计满 3 次才暂停。
	b.noteDisconnect(key)
	b.noteDisconnect(key)
	b.reset(key)
	b.noteDisconnect(key)
	b.noteDisconnect(key)
	if until := b.noteDisconnect(key); until.IsZero() {
		t.Fatal("reset 后应重新累计满 3 次才触发暂停")
	}
}
