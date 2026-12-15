// Package config_test 验证 YAML 配置加载、环境变量替换与校验机制。
//
// @author Ateng
// @since 2026-10-08
package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"sxd-pie-ng/internal/config"
)

func TestConfig_LoadExample(t *testing.T) {
	// 设置测试环境变量
	_ = os.Setenv("PLATFORM_PASSWORD", "secret123456")
	defer os.Unsetenv("PLATFORM_PASSWORD")

	examplePath := filepath.Join("..", "..", "configs", "config.example.yaml")
	cfg, err := config.Load(examplePath)
	if err != nil {
		t.Fatalf("Load example config failed: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Port)
	}
	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("expected host 127.0.0.1, got %s", cfg.Server.Host)
	}

	if len(cfg.Accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(cfg.Accounts))
	}
	acc := cfg.Accounts[0]
	if acc.Platform != "xindong" {
		t.Errorf("expected platform xindong, got %s", acc.Platform)
	}
	if acc.Password != "secret123456" {
		t.Errorf("expected password to be expanded from env, got %s", acc.Password)
	}
	if len(acc.Roles) != 2 {
		t.Fatalf("expected 2 roles, got %d", len(acc.Roles))
	}
	if acc.Roles[0].ServerID != "s0" || acc.Roles[1].ServerID != "s1" {
		t.Errorf("unexpected role server ids: %s / %s", acc.Roles[0].ServerID, acc.Roles[1].ServerID)
	}

	if cfg.Scheduler.Jitter.MinSeconds != 1.0 || cfg.Scheduler.Jitter.MaxSeconds != 3.0 {
		t.Errorf("unexpected jitter bounds: %v - %v", cfg.Scheduler.Jitter.MinSeconds, cfg.Scheduler.Jitter.MaxSeconds)
	}
	if !cfg.Scheduler.Routines["herb_garden"] {
		t.Errorf("expected herb_garden to be enabled")
	}

	// 验证魔王试炼配置
	if !cfg.Scheduler.Routines["beelzebub_trials"] {
		t.Errorf("expected beelzebub_trials to be enabled")
	}
	if cfg.Scheduler.BeelzebubTrials.MinLevel != 0 || !cfg.Scheduler.BeelzebubTrials.AutoMoralAward {
		t.Errorf("unexpected beelzebub_trials config: %+v", cfg.Scheduler.BeelzebubTrials)
	}

	// 验证六道轮回配置
	if !cfg.Scheduler.Routines["six_realms"] {
		t.Errorf("expected six_realms to be enabled")
	}
	if !cfg.Scheduler.SixRealms.AutoReset || !cfg.Scheduler.SixRealms.AutoSellBlue || !cfg.Scheduler.SixRealms.AutoSellPurple {
		t.Errorf("unexpected six_realms config: %+v", cfg.Scheduler.SixRealms)
	}

	// 验证结缘宝箱每批最多10个配置
	if cfg.Scheduler.JieYuanBox.MaxBatchSize != 10 {
		t.Errorf("expected jieyuan_box max_batch_size to be 10, got %d", cfg.Scheduler.JieYuanBox.MaxBatchSize)
	}

	// 验证天帝宝库三档大奖配置
	awards := cfg.Scheduler.TreasureHouse.ResolveSelections()
	if len(awards) != 3 {
		t.Fatalf("expected 3 awards, got %d", len(awards))
	}
	if awards[0].ItemID != 50 || awards[1].ItemID != 25 || awards[2].ItemID != 42 {
		t.Errorf("unexpected treasure awards: %+v", awards)
	}

	// 验证副本扫荡配置: 仅保留精英扫荡 sweep_elite, 开启 sell_swept_items
	if !cfg.Scheduler.Dungeon.Sweep.Enabled {
		t.Errorf("expected dungeon.sweep to be enabled")
	}
	if !cfg.Scheduler.Dungeon.Sweep.SellSweptItems {
		t.Errorf("expected dungeon.sweep.sell_swept_items to be true")
	}
	if cfg.Scheduler.Dungeon.QuestCycle.MaxReplenishStamina != 200 {
		t.Errorf("expected quest_cycle.max_replenish_stamina to be 200, got %d", cfg.Scheduler.Dungeon.QuestCycle.MaxReplenishStamina)
	}
	pipeline := cfg.Scheduler.Dungeon.Sweep.Pipeline
	if len(pipeline) != 1 || pipeline[0] != "sweep_elite" {
		t.Errorf("expected sweep pipeline to be [sweep_elite], got %v", pipeline)
	}
}

func TestConfig_ValidationDefaults(t *testing.T) {
	// 测试默认值补齐
	minimalYaml := `
server:
  port: 9090
`
	tmpFile := filepath.Join(t.TempDir(), "test_config.yaml")
	if err := os.WriteFile(tmpFile, []byte(minimalYaml), 0644); err != nil {
		t.Fatalf("write tmpFile failed: %v", err)
	}

	cfg, err := config.Load(tmpFile)
	if err != nil {
		t.Fatalf("Load minimal config failed: %v", err)
	}

	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("expected default host 127.0.0.1, got %s", cfg.Server.Host)
	}
	if cfg.Scheduler.Jitter.MinSeconds != 1.0 || cfg.Scheduler.Jitter.MaxSeconds != 3.0 {
		t.Errorf("expected default jitter [1.0, 3.0], got [%v, %v]",
			cfg.Scheduler.Jitter.MinSeconds, cfg.Scheduler.Jitter.MaxSeconds)
	}
}

// TestConfig_FactionWheelSellSwitch 验证帮派转盘低阶丹药卷轴出售开关的
// “未配置 = 沿用默认开启 / 显式 false = 关闭”语义 (指针字段)。
func TestConfig_FactionWheelSellSwitch(t *testing.T) {
	cases := []struct {
		name    string
		block   string
		wantNil bool
		want    bool
	}{
		{name: "未配置", block: "", wantNil: true},
		{name: "显式开启", block: "  faction_lucky_wheel:\n    sell_low_pill_scrolls: true\n", want: true},
		{name: "显式关闭", block: "  faction_lucky_wheel:\n    sell_low_pill_scrolls: false\n", want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			yaml := "server:\n  port: 9090\n"
			if c.block != "" {
				yaml += "scheduler:\n" + c.block
			}
			path := filepath.Join(t.TempDir(), "cfg.yaml")
			if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatalf("Load failed: %v", err)
			}
			got := cfg.Scheduler.FactionWheel.SellLowPillScrolls
			if c.wantNil {
				if got != nil {
					t.Fatalf("未配置时指针应为 nil, 实际 %v", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("显式配置后指针不应为 nil")
			}
			if *got != c.want {
				t.Fatalf("sell_low_pill_scrolls = %v, want %v", *got, c.want)
			}
		})
	}
}

func TestConfig_LoadConfigExampleYaml(t *testing.T) {
	configPath := filepath.Join("..", "..", "configs", "config.example.yaml")
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load configs/config.example.yaml failed: %v", err)
	}

	if !cfg.Scheduler.Routines["beelzebub_trials"] {
		t.Errorf("expected beelzebub_trials routine to be enabled in configs/config.example.yaml")
	}
	if cfg.Scheduler.BeelzebubTrials.MinLevel != 0 {
		t.Errorf("expected min_level 0, got %d", cfg.Scheduler.BeelzebubTrials.MinLevel)
	}
	if !cfg.Scheduler.BeelzebubTrials.AutoMoralAward {
		t.Errorf("expected auto_moral_award to be true")
	}
}

func TestConfig_LogDefaultsAndOverride(t *testing.T) {
	minimalYaml := `
server:
  port: 9090
`
	tmpFile := filepath.Join(t.TempDir(), "log_default.yaml")
	if err := os.WriteFile(tmpFile, []byte(minimalYaml), 0644); err != nil {
		t.Fatalf("write tmpFile failed: %v", err)
	}
	cfg, err := config.Load(tmpFile)
	if err != nil {
		t.Fatalf("Load minimal config failed: %v", err)
	}
	if !cfg.Log.IsEnabled() {
		t.Errorf("expected log.enabled default true")
	}
	if cfg.Log.Dir != "logs" || cfg.Log.File != "sxd.log" || cfg.Log.Level != "info" {
		t.Errorf("unexpected log defaults: %+v", cfg.Log)
	}
	if cfg.Log.MaxSizeMB != 10 || cfg.Log.RotateInterval != "24h" {
		t.Errorf("unexpected log rotation defaults: %+v", cfg.Log)
	}

	overrideYaml := `
server:
  port: 9090
log:
  enabled: false
  dir: /tmp/sxd-logs
  file: role.log
  level: warn
  format: json
  max_size_mb: 5
  rotate_interval: 1h
  max_backups: 3
  max_age_days: 7
`
	overrideFile := filepath.Join(t.TempDir(), "log_override.yaml")
	if err := os.WriteFile(overrideFile, []byte(overrideYaml), 0644); err != nil {
		t.Fatalf("write overrideFile failed: %v", err)
	}
	cfg, err = config.Load(overrideFile)
	if err != nil {
		t.Fatalf("Load override config failed: %v", err)
	}
	if cfg.Log.IsEnabled() {
		t.Errorf("expected log.enabled override false")
	}
	if cfg.Log.Dir != "/tmp/sxd-logs" || cfg.Log.File != "role.log" || cfg.Log.Level != "warn" || cfg.Log.Format != "json" {
		t.Errorf("unexpected log overrides: %+v", cfg.Log)
	}
	if cfg.Log.MaxSizeMB != 5 || cfg.Log.RotateInterval != "1h" || cfg.Log.MaxBackups != 3 || cfg.Log.MaxAgeDays != 7 {
		t.Errorf("unexpected log rotation overrides: %+v", cfg.Log)
	}
}

func TestConfig_InvalidFile(t *testing.T) {
	_, err := config.Load("non_existent_file.yaml")
	if err == nil {
		t.Error("expected error for non-existent file")
	}
}

func TestConfig_PilgrimageDefaultsAndOverride(t *testing.T) {
	minimalYaml := `
server:
  port: 9090
`
	tmpFile := filepath.Join(t.TempDir(), "pilgrimage_default.yaml")
	if err := os.WriteFile(tmpFile, []byte(minimalYaml), 0644); err != nil {
		t.Fatalf("write tmpFile failed: %v", err)
	}
	cfg, err := config.Load(tmpFile)
	if err != nil {
		t.Fatalf("Load minimal config failed: %v", err)
	}
	if cfg.Scheduler.Pilgrimage.AutoRob == nil || !*cfg.Scheduler.Pilgrimage.AutoRob {
		t.Errorf("expected pilgrimage.auto_rob default true")
	}
	if cfg.Scheduler.Pilgrimage.MaxRobAttempts != 5 || cfg.Scheduler.Pilgrimage.MaxProbeTargets != 8 {
		t.Errorf("unexpected pilgrimage defaults: attempts=%d probes=%d",
			cfg.Scheduler.Pilgrimage.MaxRobAttempts, cfg.Scheduler.Pilgrimage.MaxProbeTargets)
	}

	overrideYaml := `
server:
  port: 9090
scheduler:
  pilgrimage:
    auto_rob: false
    max_rob_attempts: 2
    max_probe_targets: 5
`
	overrideFile := filepath.Join(t.TempDir(), "pilgrimage_override.yaml")
	if err := os.WriteFile(overrideFile, []byte(overrideYaml), 0644); err != nil {
		t.Fatalf("write overrideFile failed: %v", err)
	}
	cfg, err = config.Load(overrideFile)
	if err != nil {
		t.Fatalf("Load override config failed: %v", err)
	}
	if cfg.Scheduler.Pilgrimage.AutoRob == nil || *cfg.Scheduler.Pilgrimage.AutoRob {
		t.Errorf("expected pilgrimage.auto_rob override false")
	}
	if cfg.Scheduler.Pilgrimage.MaxRobAttempts != 2 || cfg.Scheduler.Pilgrimage.MaxProbeTargets != 5 {
		t.Errorf("unexpected pilgrimage override: attempts=%d probes=%d",
			cfg.Scheduler.Pilgrimage.MaxRobAttempts, cfg.Scheduler.Pilgrimage.MaxProbeTargets)
	}
}

func TestConfig_SpiritPoolDefaultsAndOverride(t *testing.T) {
	minimalYaml := `
server:
  port: 9090
`
	tmpFile := filepath.Join(t.TempDir(), "spirit_pool_default.yaml")
	if err := os.WriteFile(tmpFile, []byte(minimalYaml), 0644); err != nil {
		t.Fatalf("write tmpFile failed: %v", err)
	}
	cfg, err := config.Load(tmpFile)
	if err != nil {
		t.Fatalf("Load minimal config failed: %v", err)
	}
	if cfg.Scheduler.SpiritPool.RefineTarget != "xuantie" {
		t.Errorf("expected spirit_pool.refine_target default xuantie, got %q",
			cfg.Scheduler.SpiritPool.RefineTarget)
	}

	overrideYaml := `
server:
  port: 9090
scheduler:
  spirit_pool:
    refine_target: "lingcai"
`
	overrideFile := filepath.Join(t.TempDir(), "spirit_pool_override.yaml")
	if err := os.WriteFile(overrideFile, []byte(overrideYaml), 0644); err != nil {
		t.Fatalf("write overrideFile failed: %v", err)
	}
	cfg, err = config.Load(overrideFile)
	if err != nil {
		t.Fatalf("Load override config failed: %v", err)
	}
	if cfg.Scheduler.SpiritPool.RefineTarget != "lingcai" {
		t.Errorf("expected spirit_pool.refine_target override lingcai, got %q",
			cfg.Scheduler.SpiritPool.RefineTarget)
	}
}

func TestConfig_ShopDefaultsOverrideAndLegacyCompat(t *testing.T) {
	minimalYaml := `
server:
  port: 9090
`
	tmpFile := filepath.Join(t.TempDir(), "shop_default.yaml")
	if err := os.WriteFile(tmpFile, []byte(minimalYaml), 0644); err != nil {
		t.Fatalf("write tmpFile failed: %v", err)
	}
	cfg, err := config.Load(tmpFile)
	if err != nil {
		t.Fatalf("Load minimal config failed: %v", err)
	}
	wantDefault := []int32{7089, 6192, 7298}
	if len(cfg.Scheduler.Shop.Items) != len(wantDefault) ||
		cfg.Scheduler.Shop.Items[0] != 7089 ||
		cfg.Scheduler.Shop.Items[1] != 6192 ||
		cfg.Scheduler.Shop.Items[2] != 7298 {
		t.Errorf("default items = %v, want %v", cfg.Scheduler.Shop.Items, wantDefault)
	}

	overrideYaml := `
server:
  port: 9090
scheduler:
  shop:
    items: [7089, 6192, 347]
`
	overrideFile := filepath.Join(t.TempDir(), "shop_override.yaml")
	if err := os.WriteFile(overrideFile, []byte(overrideYaml), 0644); err != nil {
		t.Fatalf("write overrideFile failed: %v", err)
	}
	cfg, err = config.Load(overrideFile)
	if err != nil {
		t.Fatalf("Load override config failed: %v", err)
	}
	if len(cfg.Scheduler.Shop.Items) != 3 || cfg.Scheduler.Shop.Items[2] != 347 {
		t.Errorf("override items = %v, want [7089 6192 347]", cfg.Scheduler.Shop.Items)
	}

	emptyYaml := `
server:
  port: 9090
scheduler:
  shop:
    items: []
`
	emptyFile := filepath.Join(t.TempDir(), "shop_empty.yaml")
	if err := os.WriteFile(emptyFile, []byte(emptyYaml), 0644); err != nil {
		t.Fatalf("write emptyFile failed: %v", err)
	}
	cfg, err = config.Load(emptyFile)
	if err != nil {
		t.Fatalf("Load empty config failed: %v", err)
	}
	if cfg.Scheduler.Shop.Items == nil || len(cfg.Scheduler.Shop.Items) != 0 {
		t.Errorf("explicit empty items should stay empty non-nil slice, got %#v", cfg.Scheduler.Shop.Items)
	}

	// 兼容旧版 daoyuan_vip_shop 开关和分商店清单
	legacyYaml := `
server:
  port: 9090
scheduler:
  routines:
    daoyuan_vip_shop: false
  daoyuan_vip_shop:
    vip5_items: [7089, 347]
    vip8_items: [7089, 6192]
`
	legacyFile := filepath.Join(t.TempDir(), "shop_legacy.yaml")
	if err := os.WriteFile(legacyFile, []byte(legacyYaml), 0644); err != nil {
		t.Fatalf("write legacyFile failed: %v", err)
	}
	cfg, err = config.Load(legacyFile)
	if err != nil {
		t.Fatalf("Load legacy config failed: %v", err)
	}
	if val, ok := cfg.Scheduler.Routines["shop"]; !ok || val {
		t.Errorf("legacy routine toggle should migrate to shop=false, got (%v, %v)", val, ok)
	}
	if len(cfg.Scheduler.Shop.Items) != 3 ||
		cfg.Scheduler.Shop.Items[0] != 7089 ||
		cfg.Scheduler.Shop.Items[1] != 347 ||
		cfg.Scheduler.Shop.Items[2] != 6192 {
		t.Errorf("legacy items migration = %v, want [7089 347 6192]", cfg.Scheduler.Shop.Items)
	}

	badYaml := `
server:
  port: 9090
scheduler:
  shop:
    items: [7089, 0]
`
	badFile := filepath.Join(t.TempDir(), "shop_bad.yaml")
	if err := os.WriteFile(badFile, []byte(badYaml), 0644); err != nil {
		t.Fatalf("write badFile failed: %v", err)
	}
	if _, err := config.Load(badFile); err == nil {
		t.Fatal("expected non-positive item_id to fail Load")
	}
}

func TestConfig_CurrencyModeDefaultsAndValidation(t *testing.T) {
	minimalFile := filepath.Join(t.TempDir(), "currency_default.yaml")
	if err := os.WriteFile(minimalFile, []byte("server:\n  port: 9090\n"), 0644); err != nil {
		t.Fatalf("write minimalFile failed: %v", err)
	}
	cfg, err := config.Load(minimalFile)
	if err != nil {
		t.Fatalf("Load minimal failed: %v", err)
	}
	if cfg.Scheduler.CurrencyMode != config.CurrencyModeCoinAndDaoYuan || !cfg.Scheduler.AllowDaoYuan() {
		t.Fatalf("default currency_mode = %q (allow=%v), want %q",
			cfg.Scheduler.CurrencyMode, cfg.Scheduler.AllowDaoYuan(), config.CurrencyModeCoinAndDaoYuan)
	}

	coinOnlyFile := filepath.Join(t.TempDir(), "currency_coin_only.yaml")
	if err := os.WriteFile(coinOnlyFile, []byte("scheduler:\n  currency_mode: coin_only\n"), 0644); err != nil {
		t.Fatalf("write coinOnlyFile failed: %v", err)
	}
	cfg, err = config.Load(coinOnlyFile)
	if err != nil {
		t.Fatalf("Load coin_only failed: %v", err)
	}
	if cfg.Scheduler.CurrencyMode != config.CurrencyModeCoinOnly || cfg.Scheduler.AllowDaoYuan() {
		t.Fatalf("coin_only currency_mode = %q (allow=%v), want coin_only/false",
			cfg.Scheduler.CurrencyMode, cfg.Scheduler.AllowDaoYuan())
	}

	badFile := filepath.Join(t.TempDir(), "currency_bad.yaml")
	if err := os.WriteFile(badFile, []byte("scheduler:\n  currency_mode: ingot_allowed\n"), 0644); err != nil {
		t.Fatalf("write badFile failed: %v", err)
	}
	if _, err := config.Load(badFile); err == nil {
		t.Fatal("expected invalid currency_mode to fail Load")
	}
}

func TestConfig_ExampleYAMLValid(t *testing.T) {
	cfg, err := config.Load(filepath.Join("..", "..", "configs", "config.example.yaml"))
	if err != nil {
		t.Fatalf("Load config.example.yaml failed: %v", err)
	}
	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s0) failed: %v", err)
	}
	if s0.CurrencyMode != config.CurrencyModeCoinAndDaoYuan || !s0.AllowDaoYuan() {
		t.Fatalf("example s0 currency_mode = %q, want coin_and_daoyuan", s0.CurrencyMode)
	}
	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s1) failed: %v", err)
	}
	if s1.CurrencyMode != config.CurrencyModeCoinOnly || s1.AllowDaoYuan() {
		t.Fatalf("example s1 currency_mode = %q, want coin_only", s1.CurrencyMode)
	}
}
