package web

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type stubManyRoutinesProvider struct {
	items []RoutineStatus
}

func (p *stubManyRoutinesProvider) ListRoutines(string) []RoutineStatus      { return p.items }
func (p *stubManyRoutinesProvider) ToggleRoutine(string, string, bool) error { return nil }
func (p *stubManyRoutinesProvider) ApplyPreset(string, string) error         { return nil }

func TestForegroundPowerAPI(t *testing.T) {
	roles := &v1MockRoleProvider{
		roles: []RoleInfo{
			{
				RoleID:   "s0-hero",
				RoleName: "hero",
				ServerID: "s0",
				State:    "Active",
				Assets:   &RoleAssets{Ingots: 12345, Coins: 999999, Stamina: 200, MaxStamina: 300},
			},
		},
	}
	srv := NewServer("127.0.0.1", 0, roles, NewLogBuffer(32), "1.0-power")

	// 构造 > 512 字节的 routines 负载以触发 gzip 压缩与 ETag 304 测试
	items := make([]RoutineStatus, 0, 20)
	for i := 0; i < 20; i++ {
		items = append(items, RoutineStatus{
			ID:          fmt.Sprintf("routine_%02d", i),
			Name:        fmt.Sprintf("测试玩法 %02d", i),
			Domain:      "daily",
			Category:    "welfare",
			Cadence:     "daily",
			Description: "用于验证 gzip 压缩与 If-None-Match 304 Not Modified 零流量刷新机制",
			Enabled:     true,
			State:       "Active",
			Status:      "completed",
		})
	}
	srv.SetRoutineProvider(&stubManyRoutinesProvider{items: items})

	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	base := "http://" + srv.Addr()
	// 禁用 DefaultClient 自动解压，显式验证 Content-Encoding: gzip 头部与压缩体
	rawClient := &http.Client{
		Transport: &http.Transport{DisableCompression: true},
		Timeout:   5 * time.Second,
	}

	t.Run("routines gzip and ETag 304", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, base+"/api/v1/routines", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := rawClient.Do(req)
		if err != nil {
			t.Fatalf("GET /api/v1/routines: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if ce := resp.Header.Get("Content-Encoding"); ce != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", ce)
		}
		etag := resp.Header.Get("ETag")
		if etag == "" {
			t.Fatal("expected non-empty ETag header")
		}

		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("gzip.NewReader: %v", err)
		}
		defer gr.Close()
		var decoded []RoutineStatus
		if err := json.NewDecoder(gr).Decode(&decoded); err != nil {
			t.Fatalf("decode gzipped json: %v", err)
		}
		if len(decoded) != 20 {
			t.Fatalf("decoded len = %d, want 20", len(decoded))
		}

		// 第二次携带 If-None-Match 必须命中 304 Not Modified 且返回 0 字节体
		req304, _ := http.NewRequest(http.MethodGet, base+"/api/v1/routines", nil)
		req304.Header.Set("Accept-Encoding", "gzip")
		req304.Header.Set("If-None-Match", etag)
		resp304, err := rawClient.Do(req304)
		if err != nil {
			t.Fatalf("GET 304: %v", err)
		}
		defer resp304.Body.Close()
		body304, _ := io.ReadAll(resp304.Body)
		if resp304.StatusCode != http.StatusNotModified {
			t.Fatalf("status = %d, want 304", resp304.StatusCode)
		}
		if len(body304) != 0 {
			t.Fatalf("304 body len = %d, want 0", len(body304))
		}
	})

	t.Run("snapshot aggregates health, roles and optional audit", func(t *testing.T) {
		resp, err := http.Get(base + "/api/v1/snapshot?include_audit=1")
		if err != nil {
			t.Fatalf("GET /api/v1/snapshot: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		var snap struct {
			Health     map[string]any     `json:"health"`
			Roles      []RoleInfo         `json:"roles"`
			IngotAudit *IngotAuditSummary `json:"ingot_audit"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
			t.Fatalf("decode snapshot: %v", err)
		}
		if snap.Health == nil || snap.Health["status"] != "ok" {
			t.Fatalf("unexpected health: %+v", snap.Health)
		}
		if len(snap.Roles) != 1 || snap.Roles[0].RoleID != "s0-hero" {
			t.Fatalf("unexpected roles: %+v", snap.Roles)
		}
		if snap.IngotAudit == nil {
			t.Fatal("expected ingot_audit when include_audit=1")
		}
	})

	t.Run("CORS exposes ETag and allows If-None-Match", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodOptions, base+"/api/v1/routines", nil)
		req.Header.Set("Origin", "wails://wails.localhost")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("OPTIONS: %v", err)
		}
		defer resp.Body.Close()
		if !strings.Contains(resp.Header.Get("Access-Control-Allow-Headers"), "If-None-Match") {
			t.Fatalf("missing If-None-Match in Allow-Headers: %q", resp.Header.Get("Access-Control-Allow-Headers"))
		}
		if !strings.Contains(resp.Header.Get("Access-Control-Expose-Headers"), "ETag") {
			t.Fatalf("missing ETag in Expose-Headers: %q", resp.Header.Get("Access-Control-Expose-Headers"))
		}
	})
}
