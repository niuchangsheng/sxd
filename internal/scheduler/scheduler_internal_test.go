package scheduler

import (
	"testing"
	"time"
)

func TestIsSystemRoutine(t *testing.T) {
	sys := NewBaseRoutine("cross_keepalive", "system", ScheduleLoop, PriorityHigh, 20*time.Second, nil)
	biz := NewBaseRoutine("herb_garden", "farming", ScheduleLoop, PriorityNormal, 15*time.Minute, nil)
	if !isSystemRoutine(sys) {
		t.Fatal("system 域例程应识别为 system 维护任务")
	}
	if isSystemRoutine(biz) {
		t.Fatal("farming 域例程不应识别为 system 维护任务")
	}
}
