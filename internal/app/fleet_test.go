package app

import (
	"os"
	"path/filepath"
	"testing"
	"sxd-pie-ng/internal/client"
	"context"
	"sxd-pie-ng/internal/scheduler"
	"time"

	"sxd-pie-ng/internal/config"
)

func loadConfigForTest(t *testing.T, content string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config failed: %v", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	return cfg
}

func TestBuildRolePlans_AppliesPerServerOverrides(t *testing.T) {
	cfg := loadConfigForTest(t, `
server:
  port: 9090
accounts:
  - platform: "xindong"
    username: "demo"
    password: "secret"
    roles:
      - server_id: "s0"
        role_name: "大号"
        auto_login: true
      - server_id: "s1"
        role_name: "小号"
        auto_login: true
scheduler:
  routines:
    herb_garden: true
    treasure_house: false
  server_overrides:
    s0:
      routines:
        treasure_house: true
      treasure_house:
        selection_mode: auto
    s1:
      treasure_house:
        selection_mode: explicit
        award_ids: [4, 21, 33]
`)

	plans := BuildRolePlans(cfg, nil, nil)
	if len(plans) != 2 {
		t.Fatalf("expected 2 role plans, got %d", len(plans))
	}

	byServer := make(map[string]*RolePlan)
	for _, p := range plans {
		byServer[p.Role.ServerID] = p
	}

	s0 := byServer["s0"]
	if s0 == nil || !s0.Enabled["treasure_house"] {
		t.Fatal("expected s0 treasure_house enabled by override")
	}
	if !s0.Enabled["herb_garden"] {
		t.Error("expected s0 to inherit global herb_garden")
	}
	if s0.Eff.TreasureHouse.SelectionMode != "auto" {
		t.Errorf("expected s0 selection_mode auto, got %q", s0.Eff.TreasureHouse.SelectionMode)
	}

	s1 := byServer["s1"]
	if s1 == nil || s1.Enabled["treasure_house"] {
		t.Fatal("expected s1 to inherit global treasure_house disabled")
	}
	if s1.Eff.TreasureHouse.SelectionMode != "explicit" {
		t.Errorf("expected s1 selection_mode explicit, got %q", s1.Eff.TreasureHouse.SelectionMode)
	}
	if s0.Factory == s1.Factory {
		t.Error("expected different servers to use independent registry factories")
	}
	if s0.Cfg.RoleID != "s0-大号" || s1.Cfg.RoleID != "s1-小号" {
		t.Errorf("unexpected role ids: %q / %q", s0.Cfg.RoleID, s1.Cfg.RoleID)
	}
}

func TestBuildRolePlans_DeduplicatesIdenticalRoles(t *testing.T) {
	cfg := loadConfigForTest(t, `
server:
  port: 9090
accounts:
  - platform: "xindong"
    username: "demo"
    password: "secret"
    roles:
      - server_id: "s0"
        role_name: "大号"
      - server_id: "s0"
        role_name: "大号"
      - server_id: "s1"
        role_name: "小号"
`)
	plans := BuildRolePlans(cfg, nil, nil)
	if len(plans) != 2 {
		t.Fatalf("expected duplicate role to be skipped, got %d plans", len(plans))
	}
}

func TestResolveServerAddr(t *testing.T) {
	if got := ResolveServerAddr(config.RoleConfig{ServerID: "s0"}); got != "9x050.sxdweb.xd.com:8200" {
		t.Errorf("unexpected s0 gateway: %q", got)
	}
	if got := ResolveServerAddr(config.RoleConfig{ServerID: "fengwanyx_s813"}); got != "49.232.196.100:8381" {
		t.Errorf("unexpected 813 gateway: %q", got)
	}
	if got := ResolveServerAddr(config.RoleConfig{ServerID: "s9", ServerAddr: "1.2.3.4:9000"}); got != "1.2.3.4:9000" {
		t.Errorf("explicit gateway should win, got %q", got)
	}
	if got := ResolveServerAddr(config.RoleConfig{ServerID: "s9", ServerAddr: "sandbox"}); got != "sandbox" {
		t.Errorf("unknown sandbox server should stay sandbox, got %q", got)
	}
}


func TestTickCronOnce_SingleEntryTriggersAcrossDays(t *testing.T) {
	disp := scheduler.NewDispatcher()
	rs, err := disp.AddRole("s1-test", nil, scheduler.JitterConfig{})
	if err != nil {
		t.Fatalf("AddRole: %v", err)
	}
	_ = rs.Register(scheduler.NewBaseRoutine(
		"daily_sign_in", "daily", scheduler.ScheduleCron, scheduler.PriorityNormal, 24*time.Hour,
		func(ctx context.Context, _ *client.RoleSession, _ *scheduler.Jitter) error { return nil },
	))

	cronTimes := map[string][]string{"s1-test": {"00:06"}}
	lastKey := map[string]string{}
	loc := time.FixedZone("CST", 8*3600)

	day1a := time.Date(2027, 1, 1, 0, 6, 5, 0, loc)
	if n := tickCronOnce(day1a, disp, cronTimes, lastKey); n != 1 {
		t.Fatalf("day1 first tick = %d, want 1", n)
	}
	// 同分钟内第二次 tick 必须去重
	day1b := time.Date(2027, 1, 1, 0, 6, 35, 0, loc)
	if n := tickCronOnce(day1b, disp, cronTimes, lastKey); n != 0 {
		t.Fatalf("day1 duplicate tick = %d, want 0", n)
	}
	// 跨天次日 00:06 即使仅配置 1 个时间点也必须再次触发
	day2 := time.Date(2027, 1, 2, 0, 6, 5, 0, loc)
	if n := tickCronOnce(day2, disp, cronTimes, lastKey); n != 1 {
		t.Fatalf("day2 tick = %d, want 1 (cross-day dedup bug)", n)
	}
}
