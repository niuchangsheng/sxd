package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateAccountCookieInFilePreservesComments(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "test.yaml")
	src := `# 顶部注释应保留
server:
  host: 127.0.0.1
  port: 8080
accounts:
  - platform: xindong
    username: tester
    password: secret
    cookie: "old=1"
    roles:
      - server_id: s0
        role_name: hero
        auto_login: true
scheduler:
  preset: all
`
	if err := os.WriteFile(cfgPath, []byte(src), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := UpdateAccountCookieInFile(cfgPath, 0, "xd_sid=fresh; uid=999"); err != nil {
		t.Fatalf("UpdateAccountCookieInFile: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.Contains(string(raw), "# 顶部注释应保留") {
		t.Fatalf("expected comment preserved, got:\n%s", string(raw))
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Accounts[0].Cookie; got != "xd_sid=fresh; uid=999" {
		t.Fatalf("cookie = %q, want %q", got, "xd_sid=fresh; uid=999")
	}
}

func TestUpdateRoutineToggleInFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "test.yaml")
	src := `server:
  host: 127.0.0.1
  port: 8080
accounts:
  - platform: xindong
    username: tester
    roles:
      - server_id: s0
        role_name: hero
        auto_login: true
scheduler:
  preset: all
`
	if err := os.WriteFile(cfgPath, []byte(src), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := UpdateRoutineToggleInFile(cfgPath, "s0", "shop", false); err != nil {
		t.Fatalf("UpdateRoutineToggleInFile: %v", err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	eff, err := cfg.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler: %v", err)
	}
	if v, ok := eff.Routines["shop"]; !ok || v {
		t.Fatalf("expected s0 shop=false, got ok=%v v=%v", ok, v)
	}
}

func TestLoadAPITokenFromEnv(t *testing.T) {
	t.Setenv("SXD_API_TOKEN", "env-secret-token")
	cfg, err := LoadBytes([]byte("server:\n  host: 127.0.0.1\n  port: 8080\n"))
	if err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}
	if cfg.Server.APIToken != "env-secret-token" {
		t.Fatalf("APIToken = %q, want env-secret-token", cfg.Server.APIToken)
	}
}
