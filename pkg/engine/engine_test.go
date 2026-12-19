package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sxd-pie-ng/internal/paths"
	"sxd-pie-ng/internal/web"
	"sxd-pie-ng/pkg/engine"
)

func TestEmbeddedEngine_LifecycleAndControlPlaneV1(t *testing.T) {
	defer paths.ResetGlobal()

	baseDir := t.TempDir()
	appPaths, err := engine.UserAppPaths("sxd-test", baseDir)
	if err != nil {
		t.Fatalf("UserAppPaths failed: %v", err)
	}
	if err := appPaths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs failed: %v", err)
	}

	cfgPath := filepath.Join(appPaths.ConfigDir, "niuchangsheng.yaml")
	token := "unit-test-bearer-token"
	cfgYAML := fmt.Sprintf(`server:
  host: "127.0.0.1"
  port: 0
  node_name: "dev-test-node"
  api_token: %q

log:
  enabled: true
  dir: "logs"
  file: "engine.log"
  rotate_interval: "0"

accounts:
  - platform: "xindong"
    username: "tester"
    password: "top-secret-password"
    cookie: "A1=secret-initial-cookie"
    roles:
      - server_id: "s0"
        role_name: "牛长生"
        auto_login: false

scheduler:
  routines:
    herb_garden: true
    shop: true
  shop:
    items: [120, 121]
`, token)
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("write cfg: %v", err)
	}

	ephemeralPort := 0
	eng := engine.New(engine.Options{
		ListenPort:    &ephemeralPort,
		ConfigPath:    cfgPath,
		Paths:         appPaths,
		ExtractAssets: true,
		Version:       "test-v1",
		SetupSlog:     false,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := eng.Start(ctx); err != nil {
		t.Fatalf("eng.Start failed: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer stopCancel()
		if err := eng.Stop(stopCtx); err != nil {
			t.Errorf("eng.Stop failed: %v", err)
		}
	}()

	baseURL := "http://" + eng.Addr()
	httpClient := &http.Client{Timeout: 5 * time.Second}

	// 1. 验证内嵌静态资产已释放到沙箱 DataDir
	if _, err := os.Stat(filepath.Join(appPaths.DataDir, "gamedata.db")); err != nil {
		t.Fatalf("expected embedded gamedata.db extracted to sandbox DataDir: %v", err)
	}

	// 2. 未携带 Bearer Token 访问 /api/v1/health 应返回 401
	resp, err := httpClient.Get(baseURL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET health without token: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	doAuthReq := func(method, path string, body any) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, baseURL+path, r)
		if err != nil {
			t.Fatalf("NewRequest %s %s: %v", method, path, err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := httpClient.Do(req)
		if err != nil {
			t.Fatalf("Do %s %s: %v", method, path, err)
		}
		return res
	}

	// 3. 携带 Token 获取 /api/v1/health
	res := doAuthReq(http.MethodGet, "/api/v1/health", nil)
	var health map[string]any
	_ = json.NewDecoder(res.Body).Decode(&health)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || health["node_name"] != "dev-test-node" || health["version"] != "test-v1" {
		t.Fatalf("unexpected health response (%d): %+v", res.StatusCode, health)
	}

	// 4. 商店商品字典搜索（从内嵌释放的 gamedata.db 读取）
	res = doAuthReq(http.MethodGet, "/api/v1/dict/shop-items?q=%E5%A4%A9%E9%AD%82", nil)
	var shopItems []web.ShopItemInfo
	_ = json.NewDecoder(res.Body).Decode(&shopItems)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || len(shopItems) == 0 {
		t.Fatalf("expected shop items matching 天魂, status=%d count=%d", res.StatusCode, len(shopItems))
	}

	// 5. 获取脱敏配置：严禁泄露明文密码/Cookie/APIToken
	res = doAuthReq(http.MethodGet, "/api/v1/config", nil)
	var sanCfg web.SanitizedConfig
	_ = json.NewDecoder(res.Body).Decode(&sanCfg)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/config status=%d", res.StatusCode)
	}
	for _, secret := range []string{"top-secret-password", "secret-initial-cookie", token} {
		if strings.Contains(sanCfg.RawYAML, secret) {
			t.Fatalf("GET /api/v1/config leaked secret %q", secret)
		}
	}

	// 6. 热更新心动 Cookie
	res = doAuthReq(http.MethodPost, "/api/v1/accounts/0/cookie", map[string]string{
		"cookie": "A1=hot-updated-cookie",
	})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/accounts/0/cookie status=%d", res.StatusCode)
	}
	diskCfg, err := os.ReadFile(cfgPath)
	if err != nil || !strings.Contains(string(diskCfg), "hot-updated-cookie") {
		t.Fatalf("expected updated cookie persisted to %s, err=%v", cfgPath, err)
	}

	// 7. 0 元宝红线审计接口可正常返回
	res = doAuthReq(http.MethodGet, "/api/v1/audit/ingots", nil)
	var audit web.IngotAuditSummary
	_ = json.NewDecoder(res.Body).Decode(&audit)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || audit.AlertCount != 0 {
		t.Fatalf("unexpected ingot audit (%d): %+v", res.StatusCode, audit)
	}

	// 8. 验证文件日志落盘到沙箱 LogDir 而非当前工作目录
	if _, err := os.Stat(filepath.Join(appPaths.LogDir, "engine.log")); err != nil {
		t.Fatalf("expected log file in sandbox LogDir: %v", err)
	}
}

func TestEmbeddedEngine_FailClosedNonLoopbackWithoutToken(t *testing.T) {
	defer paths.ResetGlobal()
	cfgPath := filepath.Join(t.TempDir(), "unsafe.yaml")
	unsafeYAML := `server:
  host: "0.0.0.0"
  port: 0
log:
  enabled: false
`
	if err := os.WriteFile(cfgPath, []byte(unsafeYAML), 0o600); err != nil {
		t.Fatalf("write cfg: %v", err)
	}
	eng := engine.New(engine.Options{
		ConfigPath: cfgPath,
		SetupSlog:  false,
	})
	if err := eng.Start(context.Background()); err == nil {
		_ = eng.Stop(context.Background())
		t.Fatal("expected Fail-Closed error when binding 0.0.0.0 without api_token")
	}
}
