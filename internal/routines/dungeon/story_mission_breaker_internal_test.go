package dungeon

import (
	"context"
	"errors"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
)

// TestStoryMissionBreaker_HoldAfterStrikes 验证同一关卡连续 3 次在途断链后
// 进入 6 小时暂停，成功受理后计数清零。
func disableStoryHoldFile(t *testing.T) {
	t.Helper()
	old := storyMissionHoldFile
	storyMissionHoldFile = ""
	t.Cleanup(func() { storyMissionHoldFile = old })
}

func TestStoryMissionBreaker_HoldAfterStrikes(t *testing.T) {
	disableStoryHoldFile(t)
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
		if until := b.noteFailure(key); !until.IsZero() {
			t.Fatalf("第 %d 次断链不应触发暂停", i)
		}
	}
	until := b.noteFailure(key)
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
	b.noteFailure(key)
	b.noteFailure(key)
	b.reset(key)
	b.noteFailure(key)
	b.noteFailure(key)
	if until := b.noteFailure(key); until.IsZero() {
		t.Fatal("reset 后应重新累计满 3 次才触发暂停")
	}
}

// TestStoryMissionSweepPath_CountsStrikesAndPauses 验证 Mod 25 扫荡链路
// （状态查询/发起/加速）的网络超时同样计入失败熔断：连续 3 次后进入 6 小时
// 暂停，且暂停窗口内 practiceMission 直接短路返回，不再发起任何请求。
func TestStoryMissionSweepPath_CountsStrikesAndPauses(t *testing.T) {
	disableStoryHoldFile(t)
	sess := client.NewRoleSession(client.SessionConfig{RoleID: "s1-sweep-strike", ServerAddr: "mock"})
	key := storyMissionGuardKey(sess, 664)
	t.Cleanup(func() {
		storyMissionGuard.mu.Lock()
		delete(storyMissionGuard.strikes, key)
		delete(storyMissionGuard.holds, key)
		storyMissionGuard.mu.Unlock()
	})

	for i := 1; i <= 2; i++ {
		noteStoryMissionNetworkFailure(sess, 664, "quick")
		if _, held := storyMissionGuard.holdUntil(key); held {
			t.Fatalf("第 %d 次扫荡超时不应触发暂停", i)
		}
	}
	noteStoryMissionNetworkFailure(sess, 664, "quick")
	if _, held := storyMissionGuard.holdUntil(key); !held {
		t.Fatal("第 3 次扫荡超时应触发 6 小时暂停")
	}

	checkedStamina := false
	ensureStamina := func() bool {
		checkedStamina = true
		return true
	}
	if _, _, err := practiceMission(context.Background(), sess, 664, 1, ensureStamina, nil, nil, nil); !errors.Is(err, errStoryMissionPaused) {
		t.Fatalf("暂停窗口内 practiceMission 应返回 errStoryMissionPaused，得到 %v", err)
	}
	if checkedStamina {
		t.Fatal("暂停窗口内不应继续检查/恢复体力")
	}
}

// TestStoryMissionBreaker_PauseNow 验证字典回退编队踢线可立即暂停关卡：
// pauseNow 写入 6 小时暂停并清零已有计数，不依赖累计 3 次。
func TestStoryMissionBreaker_PauseNow(t *testing.T) {
	disableStoryHoldFile(t)
	b := &storyMissionBreaker{
		strikes: make(map[string]int),
		holds:   make(map[string]time.Time),
	}
	key := "s1-pause-now|666"
	b.noteFailure(key)
	b.noteFailure(key)

	until := b.pauseNow(key)
	if until.IsZero() {
		t.Fatal("pauseNow 应返回暂停截止时间")
	}
	if got, held := b.holdUntil(key); !held || !got.Equal(until) {
		t.Fatalf("pauseNow 后应立即处于暂停: held=%v got=%v want=%v", held, got, until)
	}
	if next := b.noteFailure(key); !next.IsZero() {
		t.Fatal("pauseNow 应清零计数，单次失败不应再次熔断")
	}
}

// TestDictionaryFallbackUntrusted 验证「服务端未下发编队 + (Boss 或 map>=23)」
// 才跳过字典回退：576(map21, 普通关) 字典编队可用；666/695(新章节)、
// 696(map24, 普通关)、688/691(Boss) 的字典编队会断链。
func TestDictionaryFallbackUntrusted(t *testing.T) {
	cases := []struct {
		boss   bool
		mapID  int
		teams  int
		expect bool
	}{
		{true, 24, 0, true},   // Boss 关且未下发编队：不可信
		{true, 24, 3, false},  // 服务端已下发编队：使用服务端编队
		{false, 21, 0, false}, // 旧章节普通关：沿用字典回退（576 实测可用）
		{false, 24, 0, true},  // 新章节普通关：字典滞后，不可信（696 实测断链）
		{false, 24, 3, false}, // 新章节但服务端已下发编队：正常战斗
	}
	for _, c := range cases {
		if got := dictionaryFallbackUntrusted(c.boss, c.mapID, c.teams); got != c.expect {
			t.Fatalf("boss=%v map=%d teams=%d: got %v, want %v", c.boss, c.mapID, c.teams, got, c.expect)
		}
	}
}
