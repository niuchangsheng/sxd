package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/routines"
	"sxd-pie-ng/internal/scheduler"
)

func TestConfigController_RedactRestoreAndUpdateCookie(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "node.yaml")
	raw := `server:
  host: "127.0.0.1"
  port: 8080
  api_token: "super-secret-token"
accounts:
  - platform: "xindong"
    username: "demo"
    password: "my-secret-password"
    cookie: "A1=old-secret-cookie; A2=xyz"
    roles:
      - server_id: "s0"
        role_name: "大号"
        hash: "secret-gateway-hash"
scheduler:
  currency_mode: "coin_and_daoyuan"
  shop:
    items: [120, 121]
`
	if err := os.WriteFile(cfgPath, []byte(raw), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	xdAuth, _ := platform.NewXindongAuthenticator()
	tc := platform.NewTicketCache(0)
	cc := NewConfigController(cfg, cfgPath, "demo-node", tc, xdAuth, nil)

	// 1. 脱敏读取绝不能泄露任何机密原文
	san, err := cc.GetSanitizedConfig()
	if err != nil {
		t.Fatalf("GetSanitizedConfig failed: %v", err)
	}
	for _, secret := range []string{"super-secret-token", "my-secret-password", "old-secret-cookie", "secret-gateway-hash"} {
		if strings.Contains(san.RawYAML, secret) {
			t.Fatalf("sanitized RawYAML leaked secret %q:\n%s", secret, san.RawYAML)
		}
	}
	if len(san.Accounts) != 1 || !san.Accounts[0].HasCookie {
		t.Fatalf("unexpected sanitized accounts: %+v", san.Accounts)
	}
	if strings.Contains(san.Accounts[0].CookieHint, "old-secret-cookie") {
		t.Fatalf("CookieHint leaked raw cookie: %q", san.Accounts[0].CookieHint)
	}

	// 2. 基于脱敏后的 YAML 修改商店列表并保存：原机密应自动无损还原
	edited := strings.Replace(san.RawYAML, "121", "131", 1)
	if err := cc.ValidateRawYAML(edited); err != nil {
		t.Fatalf("ValidateRawYAML failed: %v", err)
	}
	if err := cc.SaveRawYAML(edited); err != nil {
		t.Fatalf("SaveRawYAML failed: %v", err)
	}
	diskBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read saved yaml: %v", err)
	}
	diskText := string(diskBytes)
	for _, secret := range []string{"super-secret-token", "my-secret-password", "old-secret-cookie", "secret-gateway-hash"} {
		if !strings.Contains(diskText, secret) {
			t.Fatalf("saved yaml lost original secret %q:\n%s", secret, diskText)
		}
	}
	if !strings.Contains(diskText, "131") {
		t.Fatalf("saved yaml missing edited item 131:\n%s", diskText)
	}

	// 3. 热更新心动 Cookie：内存与磁盘同步刷新
	if err := cc.UpdateAccountCookie(0, "A1=brand-new-cookie; A2=999"); err != nil {
		t.Fatalf("UpdateAccountCookie failed: %v", err)
	}
	_, _, _, memCookie, ok := cc.AccountCredentials(0)
	if !ok || memCookie != "A1=brand-new-cookie; A2=999" {
		t.Fatalf("unexpected in-memory cookie: %q (ok=%v)", memCookie, ok)
	}
	diskAfterCookie, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(diskAfterCookie), "brand-new-cookie") {
		t.Fatalf("persisted file missing updated cookie:\n%s", string(diskAfterCookie))
	}

	// 4. 越界账号索引拒绝
	if err := cc.UpdateAccountCookie(5, "A1=foo"); err == nil {
		t.Fatal("expected error for out-of-range account index")
	}
}

func TestConfigController_SaveRawYAMLHotReloadsShopOnlyForChangedServer(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "hotreload.yaml")
	origYAML := `server:
  host: "127.0.0.1"
  port: 8080
  api_token: "super-secret-token"
scheduler:
  routines:
    shop: true
  shop:
    items: [7089, 6192]
  server_overrides:
    s0:
      currency_mode: "coin_and_daoyuan"
    s1:
      currency_mode: "coin_only"
      allowed_currencies: [coin]
      shop:
        items: [2471, 4099]
accounts:
  - platform: xindong
    username: "user1"
    cookie: "A1=abc; A2=def"
    roles:
      - server_id: s0
        role_name: "r0"
      - server_id: s1
        role_name: "r1"
`
	if err := os.WriteFile(cfgPath, []byte(origYAML), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	s0 := scheduler.NewRoleScheduler("s0-r0", nil, scheduler.NewJitter(scheduler.JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	s1 := scheduler.NewRoleScheduler("s1-r1", nil, scheduler.NewJitter(scheduler.JitterConfig{MinDuration: time.Millisecond, MaxDuration: 2 * time.Millisecond}))
	coolingShop := func() scheduler.ActivityRoutine {
		return scheduler.NewBaseRoutine("shop", "daily", scheduler.ScheduleCron, scheduler.PriorityNormal, 0, func(ctx context.Context, _ *client.RoleSession, _ *scheduler.Jitter) error {
			return scheduler.NewCooldownUntil(time.Now().Add(12*time.Hour), "cooling")
		})
	}
	_ = s0.Register(coolingShop())
	_ = s1.Register(coolingShop())

	// 让 s0/s1 先各自进入 12 小时冷却态
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = s0.Start(ctx)
	_ = s1.Start(ctx)
	defer s0.Stop()
	defer s1.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a, _ := s0.GetRoutineSnapshot("shop")
		b, _ := s1.GetRoutineSnapshot("shop")
		if a.RunCount > 0 && b.RunCount > 0 && !a.NextRunAt.IsZero() && !b.NextRunAt.IsZero() {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	// 停止调度循环，以便精确检查 ReloadConfig 对 nextRun / coolingUntil 的变更（不触发真实网络）
	s0.Stop()
	s1.Stop()

	rm := NewRoutineManager(BuildRoutineEnabledMap(cfg.Scheduler))
	rm.RegisterRole("s0-r0", "s0", s0, map[string]bool{"shop": true}, routines.NewRegistryFactory(nil, nil))
	rm.RegisterRole("s1-r1", "s1", s1, map[string]bool{"shop": true}, routines.NewRegistryFactory(nil, nil))
	rm.SetInitialConfig(cfg)

	cc := NewConfigController(cfg, cfgPath, "demo", platform.NewTicketCache(time.Hour), nil, nil)
	cc.SetOnConfigSaved(func(nextCfg *config.Config) {
		rm.ReloadConfig(nextCfg, nil, nil)
	})

	san, err := cc.GetSanitizedConfig()
	if err != nil {
		t.Fatalf("GetSanitizedConfig: %v", err)
	}
	// 仅在 s1 的 shop.items 中追加 7879, 8340
	edited := strings.Replace(san.RawYAML, "items: [2471, 4099]", "items: [2471, 4099, 7879, 8340]", 1)
	if err := cc.SaveRawYAML(edited); err != nil {
		t.Fatalf("SaveRawYAML: %v", err)
	}

	// s1 商店配置变更 -> nextRun 立即重置为当前时间左右（解除 12 小时冷却）
	_, s1Next, _, ok1 := s1.GetRoutineState("shop")
	if !ok1 || time.Until(s1Next) > 5*time.Second {
		t.Fatalf("expected s1 shop cooldown reset immediately, got nextRun=%v (ok=%v)", s1Next, ok1)
	}
	// s0 商店配置未变 -> 仍保持约 12 小时冷却
	_, s0Next, _, ok0 := s0.GetRoutineState("shop")
	if !ok0 || time.Until(s0Next) < time.Hour {
		t.Fatalf("expected s0 shop to remain cooling, got nextRun=%v (ok=%v)", s0Next, ok0)
	}
}
