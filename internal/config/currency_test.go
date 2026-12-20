package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowedCurrencies_ComposableAndOverride(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "test.yaml")
	content := `
scheduler:
  allowed_currencies: [coin, yellow_jade]
  server_overrides:
    s0:
      allowed_currencies: [coin, daoyuan, yellow_jade]
    s1:
      allowed_currencies: [yellow_jade]
    s2:
      allowed_currencies: []
accounts: []
`
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if !cfg.Scheduler.AllowCoin() || cfg.Scheduler.AllowDaoYuan() || !cfg.Scheduler.AllowYellowJade() {
		t.Fatalf("global currencies mismatch: %v", cfg.Scheduler.EffectiveCurrencies())
	}

	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatal(err)
	}
	if !s0.AllowCoin() || !s0.AllowDaoYuan() || !s0.AllowYellowJade() {
		t.Fatalf("s0 currencies mismatch: %v", s0.EffectiveCurrencies())
	}

	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatal(err)
	}
	if s1.AllowCoin() || s1.AllowDaoYuan() || !s1.AllowYellowJade() {
		t.Fatalf("s1 currencies mismatch: %v", s1.EffectiveCurrencies())
	}

	s2, err := cfg.EffectiveScheduler("s2")
	if err != nil {
		t.Fatal(err)
	}
	if s2.AllowCoin() || s2.AllowDaoYuan() || s2.AllowYellowJade() {
		t.Fatalf("s2 empty currencies should disallow all, got %v", s2.EffectiveCurrencies())
	}
}

func TestAllowedCurrencies_RejectsIngotRedline(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "ingot.yaml")
	if err := os.WriteFile(p, []byte("scheduler:\n  allowed_currencies: [coin, ingot]\naccounts: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), "元宝") {
		t.Fatalf("expected 0-ingot redline rejection, got err=%v", err)
	}
}

func TestAllowedCurrencies_LegacyFallback(t *testing.T) {
	sc1 := SchedulerConfig{CurrencyMode: CurrencyModeCoinOnly}
	if !sc1.AllowCoin() || sc1.AllowDaoYuan() || sc1.AllowYellowJade() {
		t.Fatalf("legacy coin_only mismatch: %v", sc1.EffectiveCurrencies())
	}
	sc2 := SchedulerConfig{CurrencyMode: CurrencyModeCoinAndDaoYuan}
	if !sc2.AllowCoin() || !sc2.AllowDaoYuan() || sc2.AllowYellowJade() {
		t.Fatalf("legacy coin_and_daoyuan mismatch: %v", sc2.EffectiveCurrencies())
	}
}

func TestAllowedCurrencies_HonorAndSixvsixScore(t *testing.T) {
	// 默认不开启功勋与群盟会积分
	def := SchedulerConfig{}
	if def.AllowHonor() || def.AllowSixvsixScore() {
		t.Fatalf("honor and sixvsix_score should default to false")
	}

	// 支持中英文别名组合 + 区服覆盖完整 YAML 装载测试
	tmp := t.TempDir()
	p := filepath.Join(tmp, "union_shops.yaml")
	content := `
scheduler:
  allowed_currencies: [金币, 功勋]
  server_overrides:
    s0:
      allowed_currencies: [功勋, 群盟会积分]
    s1:
      allowed_currencies: [coin]
accounts: []
`
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if !cfg.Scheduler.AllowCoin() || cfg.Scheduler.AllowDaoYuan() || cfg.Scheduler.AllowYellowJade() || !cfg.Scheduler.AllowHonor() || cfg.Scheduler.AllowSixvsixScore() {
		t.Fatalf("global currencies mismatch: %v", cfg.Scheduler.EffectiveCurrencies())
	}

	s0, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatal(err)
	}
	if s0.AllowCoin() || !s0.AllowHonor() || !s0.AllowSixvsixScore() {
		t.Fatalf("s0 override failed: %v", s0.EffectiveCurrencies())
	}

	s1, err := cfg.EffectiveScheduler("s1")
	if err != nil {
		t.Fatal(err)
	}
	if !s1.AllowCoin() || s1.AllowHonor() || s1.AllowSixvsixScore() {
		t.Fatalf("s1 override failed: %v", s1.EffectiveCurrencies())
	}
}

func TestAllowedCurrencies_AllElevenNonIngotCurrencies(t *testing.T) {
	def := SchedulerConfig{}
	if def.AllowShengHun() || def.AllowAbyssScore() || def.AllowDragonCoin() ||
		def.AllowShanhaiStone() || def.AllowArenaExploit() || def.AllowUnionContribute() {
		t.Fatalf("new shop currencies should default to false")
	}
	sc := SchedulerConfig{
		AllowedCurrencies: []string{"圣魂", "界渊积分", "龙域币", "山海石", "仙界荣誉", "仙盟贡献"},
	}
	if !sc.AllowShengHun() || !sc.AllowAbyssScore() || !sc.AllowDragonCoin() ||
		!sc.AllowShanhaiStone() || !sc.AllowArenaExploit() || !sc.AllowUnionContribute() ||
		sc.AllowCoin() || sc.AllowDaoYuan() {
		t.Fatalf("unexpected 6 new currency flags: %v", sc.EffectiveCurrencies())
	}
}
