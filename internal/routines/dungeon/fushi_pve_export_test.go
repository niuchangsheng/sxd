package dungeon

import "time"

// SetFuShiPveTimingForTest 允许单元测试压缩波次/冷却等待并注入时钟。
func SetFuShiPveTimingForTest(waveGap, fallbackCD time.Duration, nowFn func() time.Time) {
	fushiPveWaveGap = waveGap
	fushiPveFallbackCDWait = fallbackCD
	if nowFn != nil {
		fushiPveNowFunc = nowFn
	}
}

// ResetFuShiPveTimingForTest 恢复符灵秘境例程默认节奏与时钟。
func ResetFuShiPveTimingForTest() {
	fushiPveWaveGap = 600 * time.Millisecond
	fushiPveFallbackCDWait = 3 * time.Second
	fushiPveNowFunc = time.Now
}
