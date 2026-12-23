package web

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEventsSSELogsFilter(t *testing.T) {
	logBuf := NewLogBuffer(64)
	srv := NewServer("127.0.0.1", 0, nil, logBuf, "test")
	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	baseURL := fmt.Sprintf("http://%s", srv.Addr())

	emitLog := func(msg string) {
		r := slog.NewRecord(time.Now(), slog.LevelInfo, msg, 0)
		r.AddAttrs(slog.String("role_id", "s0"))
		_ = logBuf.Handle(context.Background(), r)
	}

	// 1) ?logs=0 应跳过逐条 log 帧，同时实时保留 0 元宝告警 (ingot_alert)
	t.Run("logs=0 skips log events and keeps ingot_alert", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/events?logs=0", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET /api/v1/events?logs=0: %v", err)
		}
		defer resp.Body.Close()

		seen := make(chan string, 16)
		go func() {
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "event: ") {
					seen <- strings.TrimPrefix(line, "event: ")
				}
			}
		}()

		select {
		case ev := <-seen:
			if ev != "hello" {
				t.Fatalf("first event = %q, want hello", ev)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for hello")
		}

		// 先发普通日志，再发元宝负变动告警
		emitLog("noisy routine tick log")
		srv.IngotAudit().Record("s0", 1000, 990)

		deadline := time.After(2 * time.Second)
		gotAlert := false
		for !gotAlert {
			select {
			case ev := <-seen:
				if ev == "log" {
					t.Fatalf("unexpected log event delivered when logs=0")
				}
				if ev == "ingot_alert" {
					gotAlert = true
				}
			case <-deadline:
				t.Fatal("timed out waiting for ingot_alert")
			}
		}
	})

	// 2) 默认 /api/v1/events 仍正常推送 log 事件（供「实时日志」页签使用）
	t.Run("default stream delivers log events", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/events", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET /api/v1/events: %v", err)
		}
		defer resp.Body.Close()

		seen := make(chan string, 16)
		go func() {
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "event: ") {
					seen <- strings.TrimPrefix(line, "event: ")
				}
			}
		}()

		select {
		case ev := <-seen:
			if ev != "hello" {
				t.Fatalf("first event = %q, want hello", ev)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for hello")
		}

		emitLog("visible on log tab")

		select {
		case ev := <-seen:
			if ev != "log" {
				t.Fatalf("got event %q, want log", ev)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for log event")
		}
	})
}
