package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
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
