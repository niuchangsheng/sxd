// Package config_test 验证按区服覆盖调度策略的深度合并语义。
//
// @author Ateng
// @since 2026-11-06
package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"sxd-pie-ng/internal/config"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config failed: %v", err)
	}
	return path
}

func TestEffectiveScheduler_MergesRoutinesAndStrategyPerServer(t *testing.T) {
	path := writeTempConfig(t, `
server:
  port: 9090
scheduler:
  routines:
    herb_garden: true
    arena: false
  treasure_house:
    selection_mode: rarity
    max_draw_times: 10
  server_overrides:
    s0:
      routines:
        arena: true
        treasure_house: true
      treasure_house:
        selection_mode: auto
    s1:
      treasure_house:
        selection_mode: explicit
        award_ids: [4, 21, 33]
`)

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s0) failed: %v", err)
	}
	if !s0.Routines["arena"] {
		t.Error("expected s0 arena override true")
	}
	if !s0.Routines["treasure_house"] {
		t.Error("expected s0 treasure_house override true")
	}
	if !s0.Routines["herb_garden"] {
		t.Error("expected s0 to inherit global herb_garden true")
	}
	if s0.TreasureHouse.SelectionMode != "auto" {
		t.Errorf("expected s0 selection_mode auto, got %q", s0.TreasureHouse.SelectionMode)
	}
	if s0.TreasureHouse.MaxDrawTimes != 10 {
		t.Errorf("expected s0 to inherit max_draw_times 10, got %d", s0.TreasureHouse.MaxDrawTimes)
	}

	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s1) failed: %v", err)
	}
	if s1.Routines["arena"] {
		t.Error("expected s1 arena to inherit global false")
	}
	if s1.TreasureHouse.SelectionMode != "explicit" {
		t.Errorf("expected s1 selection_mode explicit, got %q", s1.TreasureHouse.SelectionMode)
	}
	awards := s1.TreasureHouse.ResolveSelections()
	if len(awards) != 3 || awards[0].ItemID != 4 || awards[1].ItemID != 21 || awards[2].ItemID != 33 {
		t.Errorf("unexpected s1 award selections: %+v", awards)
	}

	// 全局配置不得被区服覆盖污染。
	if cfg.Scheduler.Routines["arena"] {
		t.Error("global arena must stay false after computing server overrides")
	}
	if cfg.Scheduler.TreasureHouse.SelectionMode != "rarity" {
		t.Errorf("global selection_mode must stay rarity, got %q", cfg.Scheduler.TreasureHouse.SelectionMode)
	}
}

func TestEffectiveScheduler_DeepMergesNestedConfigAndReplacesLists(t *testing.T) {
	path := writeTempConfig(t, `
server:
  port: 9090
scheduler:
  dungeon:
    sweep:
      enabled: true
      pipeline: ["sweep_elite"]
      prefer_practice_quickly: false
  server_overrides:
    s0:
      dungeon:
        sweep:
          pipeline: ["sweep_elite", "quest_cycle"]
          prefer_practice_quickly: true
`)

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler failed: %v", err)
	}

	if !s0.Dungeon.Sweep.Enabled {
		t.Error("expected nested enabled to be inherited")
	}
	if !s0.Dungeon.Sweep.PreferPracticeQuickly {
		t.Error("expected nested prefer_practice_quickly override to be applied")
	}
	pipeline := s0.Dungeon.Sweep.Pipeline
	if len(pipeline) != 2 || pipeline[0] != "sweep_elite" || pipeline[1] != "quest_cycle" {
		t.Errorf("expected pipeline to be replaced wholesale, got %v", pipeline)
	}
	if cfg.Scheduler.Dungeon.Sweep.PreferPracticeQuickly {
		t.Error("global prefer_practice_quickly must not be mutated")
	}
}

func TestEffectiveScheduler_CaseInsensitiveServerID(t *testing.T) {
	path := writeTempConfig(t, `
server:
  port: 9090
scheduler:
  server_overrides:
    s0:
      preset: "all"
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	eff, err := cfg.EffectiveScheduler("S0")
	if err != nil {
		t.Fatalf("EffectiveScheduler failed: %v", err)
	}
	if eff.Preset != "all" {
		t.Errorf("expected case-insensitive override to apply, got preset %q", eff.Preset)
	}
	if cfg.Scheduler.Preset != "recommended" {
		t.Errorf("global preset must stay recommended, got %q", cfg.Scheduler.Preset)
	}
}

func TestStartupTicketDelayDefaultsAndDisable(t *testing.T) {
	defPath := writeTempConfig(t, `
server:
  port: 9090
`)
	defCfg, err := config.Load(defPath)
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	minDelay, maxDelay := defCfg.Scheduler.Startup.TicketDelayRange()
	if minDelay != 2*time.Second || maxDelay != 5*time.Second {
		t.Errorf("expected default ticket delay 2s~5s, got %s~%s", minDelay, maxDelay)
	}

	offPath := writeTempConfig(t, `
server:
  port: 9090
scheduler:
  startup:
    ticket_min_interval_seconds: 0
    ticket_max_interval_seconds: 0
`)
	offCfg, err := config.Load(offPath)
	if err != nil {
		t.Fatalf("Load disable failed: %v", err)
	}
	minDelay, maxDelay = offCfg.Scheduler.Startup.TicketDelayRange()
	if minDelay != 0 || maxDelay != 0 {
		t.Errorf("expected disabled ticket delay, got %s~%s", minDelay, maxDelay)
	}
}

func TestMasterPracticeDefaultsAndPerServerOverride(t *testing.T) {
	defPath := writeTempConfig(t, `
server:
  port: 9090
`)
	cfg, err := config.Load(defPath)
	if err != nil {
		t.Fatalf("Load defaults failed: %v", err)
	}
	mp := cfg.Scheduler.MasterPractice
	if mp.MaxStarsPerJob != 30 {
		t.Errorf("expected default max_stars_per_job 30, got %d", mp.MaxStarsPerJob)
	}
	if mp.MaxChallengesPerDay != 3 {
		t.Errorf("expected default max_challenges_per_day 3, got %d", mp.MaxChallengesPerDay)
	}
	if mp.AutoNormalizeDeploy == nil || !*mp.AutoNormalizeDeploy {
		t.Error("expected auto_normalize_deploy default true")
	}
	if mp.AllowSwitchStunt == nil || !*mp.AllowSwitchStunt {
		t.Error("expected allow_switch_stunt default true")
	}
	if mp.AllowStepUp == nil || !*mp.AllowStepUp {
		t.Error("expected allow_step_up default true")
	}

	path := writeTempConfig(t, `
server:
  port: 9090
scheduler:
  master_practice:
    practice_order: [15, 3]
    max_stars_per_job: 30
  server_overrides:
    s0:
      master_practice:
        practice_order: [3, 1]
        auto_normalize_deploy: false
        allow_switch_stunt: false
`)
	cfg, err = config.Load(path)
	if err != nil {
		t.Fatalf("Load override failed: %v", err)
	}
	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s0) failed: %v", err)
	}
	if len(s0.MasterPractice.PracticeOrder) != 2 || s0.MasterPractice.PracticeOrder[0] != 3 || s0.MasterPractice.PracticeOrder[1] != 1 {
		t.Errorf("unexpected s0 practice_order: %v", s0.MasterPractice.PracticeOrder)
	}
	if s0.MasterPractice.AutoNormalizeDeploy == nil || *s0.MasterPractice.AutoNormalizeDeploy {
		t.Error("expected s0 auto_normalize_deploy false")
	}
	if s0.MasterPractice.AllowSwitchStunt == nil || *s0.MasterPractice.AllowSwitchStunt {
		t.Error("expected s0 allow_switch_stunt false")
	}
	if s0.MasterPractice.MaxStarsPerJob != 30 {
		t.Errorf("expected s0 to inherit max_stars_per_job 30, got %d", s0.MasterPractice.MaxStarsPerJob)
	}
	if len(cfg.Scheduler.MasterPractice.PracticeOrder) != 2 || cfg.Scheduler.MasterPractice.PracticeOrder[0] != 15 {
		t.Errorf("global practice_order must stay [15 3], got %v", cfg.Scheduler.MasterPractice.PracticeOrder)
	}
}

func TestLoad_InvalidServerOverrideFails(t *testing.T) {
	path := writeTempConfig(t, `
server:
  port: 9090
scheduler:
  server_overrides:
    s0:
      routines: "not-a-map"
`)
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected invalid server_overrides to fail Load")
	}
}

func TestPhantomGemLotteryDefaultsAndOverride(t *testing.T) {
	path := writeTempConfig(t, `
server:
  port: 8080
scheduler:
  routines:
    phantom_gem_lottery: true
  server_overrides:
    s0:
      phantom_gem_lottery:
        mountain: 沧溟
    s1:
      phantom_gem_lottery:
        mountain: 玄晖
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Scheduler.PhantomGemLottery.Mountain != "灵玉" {
		t.Fatalf("default mountain = %q, want 灵玉", cfg.Scheduler.PhantomGemLottery.Mountain)
	}
	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s0) failed: %v", err)
	}
	if s0.PhantomGemLottery.Mountain != "沧溟" {
		t.Fatalf("s0 mountain = %q, want 沧溟", s0.PhantomGemLottery.Mountain)
	}
	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s1) failed: %v", err)
	}
	if s1.PhantomGemLottery.Mountain != "玄晖" {
		t.Fatalf("s1 mountain = %q, want 玄晖", s1.PhantomGemLottery.Mountain)
	}

	badPath := writeTempConfig(t, `
scheduler:
  phantom_gem_lottery:
    mountain: 不存在的宝山
`)
	if _, err := config.Load(badPath); err == nil {
		t.Fatal("expected invalid mountain to fail Load")
	}
}

func TestDaoyuanVipShopDefaultsAndServerOverride(t *testing.T) {
	path := writeTempConfig(t, `
scheduler:
  daoyuan_vip_shop:
    vip5_items: [7089, 6192, 7298]
    vip8_items: [7089, 6192]
  server_overrides:
    s0:
      daoyuan_vip_shop:
        vip5_items: [7089, 6192]
    s1:
      daoyuan_vip_shop:
        vip8_items: []
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s0) failed: %v", err)
	}
	if len(s0.DaoyuanVipShop.VIP5Items) != 2 || s0.DaoyuanVipShop.VIP5Items[0] != 7089 || s0.DaoyuanVipShop.VIP5Items[1] != 6192 {
		t.Fatalf("s0 vip5_items = %v, want [7089 6192]", s0.DaoyuanVipShop.VIP5Items)
	}
	if len(s0.DaoyuanVipShop.VIP8Items) != 2 {
		t.Fatalf("s0 vip8_items should inherit global [7089 6192], got %v", s0.DaoyuanVipShop.VIP8Items)
	}
	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s1) failed: %v", err)
	}
	if len(s1.DaoyuanVipShop.VIP5Items) != 3 {
		t.Fatalf("s1 vip5_items should inherit global [7089 6192 7298], got %v", s1.DaoyuanVipShop.VIP5Items)
	}
	if s1.DaoyuanVipShop.VIP8Items == nil || len(s1.DaoyuanVipShop.VIP8Items) != 0 {
		t.Fatalf("s1 vip8_items should be explicitly empty, got %#v", s1.DaoyuanVipShop.VIP8Items)
	}

	badPath := writeTempConfig(t, `
scheduler:
  server_overrides:
    s1:
      daoyuan_vip_shop:
        vip8_items: [-5]
`)
	if _, err := config.Load(badPath); err == nil {
		t.Fatal("expected invalid server_overrides daoyuan_vip_shop item_id to fail Load")
	}
}

func TestCurrencyModeServerOverrides(t *testing.T) {
	path := writeTempConfig(t, `
scheduler:
  currency_mode: coin_and_daoyuan
  server_overrides:
    s0:
      currency_mode: coin_and_daoyuan
    s1:
      currency_mode: coin_only
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s0) failed: %v", err)
	}
	if s0.CurrencyMode != config.CurrencyModeCoinAndDaoYuan || !s0.AllowDaoYuan() {
		t.Fatalf("s0 currency_mode = %q (allow=%v), want coin_and_daoyuan/true", s0.CurrencyMode, s0.AllowDaoYuan())
	}
	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatalf("EffectiveScheduler(s1) failed: %v", err)
	}
	if s1.CurrencyMode != config.CurrencyModeCoinOnly || s1.AllowDaoYuan() {
		t.Fatalf("s1 currency_mode = %q (allow=%v), want coin_only/false", s1.CurrencyMode, s1.AllowDaoYuan())
	}

	badPath := writeTempConfig(t, `
scheduler:
  server_overrides:
    s1:
      currency_mode: invalid_mode
`)
	if _, err := config.Load(badPath); err == nil {
		t.Fatal("expected invalid server_overrides currency_mode to fail Load")
	}
}
