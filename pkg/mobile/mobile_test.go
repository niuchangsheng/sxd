package mobile

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"sxd-pie-ng/internal/paths"
)

func TestMobileLifecycleAndSandbox(t *testing.T) {
	defer paths.ResetGlobal()
	defer func() { _ = Stop() }()

	filesDir := filepath.Join(t.TempDir(), "files")
	cacheDir := filepath.Join(t.TempDir(), "cache")

	if IsRunning() {
		t.Fatal("expected IsRunning=false before Start")
	}

	raw, err := Start(filesDir, cacheDir, "1.0.0-android-test")
	if err != nil {
		t.Fatalf("mobile.Start failed: %v", err)
	}
	if !IsRunning() {
		t.Fatal("expected IsRunning=true after Start")
	}

	if gotTmp := os.Getenv("TMPDIR"); gotTmp != cacheDir {
		t.Fatalf("expected TMPDIR=%q, got %q", cacheDir, gotTmp)
	}
	if _, err := os.Stat(filepath.Join(filesDir, "data", "gamedata.db")); err != nil {
		t.Fatalf("expected embedded gamedata.db extracted under filesDir: %v", err)
	}
	if _, err := os.Stat(DefaultConfigPath(filesDir)); err != nil {
		t.Fatalf("expected starter local.yaml created: %v", err)
	}

	var st engineStatus
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if !st.Running || st.BaseURL == "" || len(st.Token) < 32 {
		t.Fatalf("unexpected mobile status: %+v", st)
	}

	// 验证控制面 Bearer 鉴权与 /api/v1/health 正常响应
	req, _ := http.NewRequest(http.MethodGet, st.BaseURL+"/api/v1/health", nil)
	req.Header.Set("Authorization", "Bearer "+st.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/health failed: err=%v resp=%v", err, resp)
	}
	resp.Body.Close()

	// 切网通知与幂等停机
	NotifyNetworkChanged()
	if err := Stop(); err != nil {
		t.Fatalf("mobile.Stop failed: %v", err)
	}
	if IsRunning() {
		t.Fatal("expected IsRunning=false after Stop")
	}
	if err := Stop(); err != nil {
		t.Fatalf("idempotent second Stop failed: %v", err)
	}
}
