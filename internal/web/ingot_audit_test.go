package web

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestIngotAuditLog_PersistenceRoundTripAndCrossDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime", "ingot_audit_dev-qq.json")
	day1 := time.Date(2026, 12, 31, 12, 0, 0, 0, time.Local)

	a1 := NewIngotAuditLog(100, nil)
	a1.nowFn = func() time.Time { return day1 }
	if err := a1.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence initial: %v", err)
	}

	rec1 := a1.Record("s0-tongchen", 11720, 29828)
	if rec1.Delta != 18108 || rec1.Alert || rec1.Source != "realtime" {
		t.Fatalf("unexpected rec1: %+v", rec1)
	}
	rec2 := a1.Record("s0-tongchen", 29828, 29328)
	if rec2.Delta != -500 || !rec2.Alert {
		t.Fatalf("unexpected rec2: %+v", rec2)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected persisted file at %s: %v", path, err)
	}

	// 同日重启恢复
	a2 := NewIngotAuditLog(100, nil)
	a2.nowFn = func() time.Time { return day1.Add(30 * time.Minute) }
	if err := a2.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence reload same day: %v", err)
	}
	sum := a2.Summary()
	if sum.AlertCount != 1 {
		t.Fatalf("AlertCount = %d, want 1", sum.AlertCount)
	}
	if sum.TodayDelta["s0-tongchen"] != 17608 {
		t.Fatalf("TodayDelta = %d, want 17608", sum.TodayDelta["s0-tongchen"])
	}
	if len(sum.Records) != 2 {
		t.Fatalf("len(Records) = %d, want 2", len(sum.Records))
	}
	bal, ok := a2.LastBalance("s0-tongchen")
	if !ok || bal.Ingots != 29328 {
		t.Fatalf("LastBalance = (%+v, %v), want ingots=29328", bal, ok)
	}

	// 跨日重启恢复：TodayDelta 归零，但历史流水、告警计数与余额基线保留
	day2 := day1.Add(24 * time.Hour)
	a3 := NewIngotAuditLog(100, nil)
	a3.nowFn = func() time.Time { return day2 }
	if err := a3.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence reload next day: %v", err)
	}
	sum2 := a3.Summary()
	if sum2.TodayDate != day2.Format("2006-01-02") {
		t.Fatalf("TodayDate = %q, want %q", sum2.TodayDate, day2.Format("2006-01-02"))
	}
	if sum2.TodayDelta["s0-tongchen"] != 0 {
		t.Fatalf("next-day TodayDelta = %d, want 0", sum2.TodayDelta["s0-tongchen"])
	}
	if sum2.AlertCount != 1 || len(sum2.Records) != 2 {
		t.Fatalf("expected historical records and alert count preserved, got %+v", sum2)
	}
	bal2, ok := a3.LastBalance("s0-tongchen")
	if !ok || bal2.Ingots != 29328 {
		t.Fatalf("next-day LastBalance = (%+v, %v), want 29328", bal2, ok)
	}
}

func TestIngotAuditLog_ObserveBalanceDetectsCrossRestartDrop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ingot_audit_qq.json")
	now := time.Date(2026, 12, 31, 15, 0, 0, 0, time.Local)

	// 首次同步只落盘基线，不生成伪变动
	a1 := NewIngotAuditLog(100, nil)
	a1.nowFn = func() time.Time { return now }
	if err := a1.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence: %v", err)
	}
	if _, changed := a1.ObserveBalance("s0-tongchen", 29838); changed {
		t.Fatal("first ObserveBalance should only record baseline")
	}
	if _, changed := a1.ObserveBalance("s0-tongchen", 29838); changed {
		t.Fatal("unchanged ObserveBalance should be a no-op")
	}
	if len(a1.Summary().Records) != 0 {
		t.Fatalf("expected 0 records after baseline sync, got %d", len(a1.Summary().Records))
	}

	// 模拟重启后重连，服务端余额减少 500（离线/停机期间发生扣减）
	broker := NewEventBroker()
	ch, unsub := broker.Subscribe(8)
	defer unsub()

	a2 := NewIngotAuditLog(100, broker)
	a2.nowFn = func() time.Time { return now.Add(time.Hour) }
	if err := a2.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence reload: %v", err)
	}
	rec, changed := a2.ObserveBalance("s0-tongchen", 29338)
	if !changed {
		t.Fatal("expected ObserveBalance to detect -500 drop")
	}
	if rec.Before != 29838 || rec.After != 29338 || rec.Delta != -500 || !rec.Alert || rec.Source != "sync" {
		t.Fatalf("unexpected sync drop record: %+v", rec)
	}
	if a2.AlertCount() != 1 || a2.TodayDelta("s0-tongchen") != -500 {
		t.Fatalf("alert=%d todayDelta=%d, want 1 / -500", a2.AlertCount(), a2.TodayDelta("s0-tongchen"))
	}

	// 校验广播了 ingot_change 与 ingot_alert
	gotChange, gotAlert := false, false
	for i := 0; i < 2; i++ {
		select {
		case ev := <-ch:
			if ev.Type == "ingot_change" {
				gotChange = true
			}
			if ev.Type == "ingot_alert" {
				gotAlert = true
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for broker events: change=%v alert=%v", gotChange, gotAlert)
		}
	}
	if !gotChange || !gotAlert {
		t.Fatalf("missing events: change=%v alert=%v", gotChange, gotAlert)
	}

	// 离线期间增加元宝也应记录为非告警 sync 流水
	recGain, changed := a2.ObserveBalance("s0-tongchen", 29348)
	if !changed || recGain.Delta != 10 || recGain.Alert || recGain.Source != "sync" {
		t.Fatalf("unexpected sync gain record: %+v changed=%v", recGain, changed)
	}
}

func TestIngotAuditLog_RingTruncationAndCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ingot_audit_ring.json")

	a := NewIngotAuditLog(3, nil)
	if err := a.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence: %v", err)
	}
	for i := int64(0); i < 5; i++ {
		a.Record("r1", 100+i*10, 110+i*10)
	}

	b := NewIngotAuditLog(3, nil)
	if err := b.EnablePersistence(path); err != nil {
		t.Fatalf("reload ring: %v", err)
	}
	recs := b.Summary().Records
	if len(recs) != 3 || recs[0].After != 130 || recs[2].After != 150 {
		t.Fatalf("unexpected truncated records: %+v", recs)
	}

	// 损坏文件降级：返回错误但后续写入可自动覆盖恢复
	corruptPath := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := NewIngotAuditLog(10, nil)
	if err := c.EnablePersistence(corruptPath); err == nil {
		t.Fatal("expected error for corrupt json")
	}
	c.Record("r1", 10, 20)
	d := NewIngotAuditLog(10, nil)
	if err := d.EnablePersistence(corruptPath); err != nil {
		t.Fatalf("expected recovered file to load cleanly, got %v", err)
	}
	if len(d.Summary().Records) != 1 || d.Summary().Records[0].After != 20 {
		t.Fatalf("unexpected recovered records: %+v", d.Summary().Records)
	}
}

func TestIngotAuditLog_ConcurrentPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.json")
	a := NewIngotAuditLog(50, nil)
	if err := a.EnablePersistence(path); err != nil {
		t.Fatalf("EnablePersistence: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				a.Record("r1", int64(i*10), int64((i+1)*10))
				_ = a.Summary()
			}
		}(g)
	}
	wg.Wait()
	if err := a.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	reloaded := NewIngotAuditLog(50, nil)
	if err := reloaded.EnablePersistence(path); err != nil {
		t.Fatalf("reload after concurrent writes: %v", err)
	}
	if len(reloaded.Summary().Records) != 40 {
		t.Fatalf("len(Records) = %d, want 40", len(reloaded.Summary().Records))
	}
}
