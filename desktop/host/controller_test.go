package host

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sxd-pie-ng/pkg/webui"
)

type fakeAutostart struct {
	enabled bool
}

func (f *fakeAutostart) IsEnabled() (bool, error) { return f.enabled, nil }
func (f *fakeAutostart) Enable() error            { f.enabled = true; return nil }
func (f *fakeAutostart) Disable() error           { f.enabled = false; return nil }

func TestResolveDesktopPaths_PortableMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "portable.flag"), []byte(""), 0o644); err != nil {
		t.Fatalf("write portable.flag: %v", err)
	}
	paths, portable, err := ResolveDesktopPaths(dir)
	if err != nil {
		t.Fatalf("ResolveDesktopPaths failed: %v", err)
	}
	if !portable {
		t.Fatal("expected portable=true when portable.flag exists")
	}
	if !strings.HasPrefix(paths.ConfigDir, filepath.Join(dir, "portable_data")) {
		t.Fatalf("expected portable_data prefix, got %s", paths.ConfigDir)
	}
}

func TestHostController_LifecycleAutostartAndSPA(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "portable.flag"), []byte(""), 0o644); err != nil {
		t.Fatalf("write portable.flag: %v", err)
	}
	paths, portable, err := ResolveDesktopPaths(dir)
	if err != nil {
		t.Fatalf("ResolveDesktopPaths: %v", err)
	}
	host, err := NewHostController("v3-test", paths, portable)
	if err != nil {
		t.Fatalf("NewHostController: %v", err)
	}
	auto := &fakeAutostart{}
	host.SetAutostartAdapter(auto)

	staticFS, err := webui.StaticFS()
	if err != nil {
		t.Fatalf("webui.StaticFS: %v", err)
	}
	srv := httptest.NewServer(host.Handler(staticFS))
	defer srv.Close()

	// 1. 验证内嵌 SPA 首页可访问
	resp, err := http.Get(srv.URL + "/")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / failed: err=%v status=%v", err, resp)
	}
	resp.Body.Close()

	// 2. 初始本机引擎为关闭态（远程为主、本机按需启停）
	resp, err = http.Get(srv.URL + "/desktop/api/info")
	if err != nil {
		t.Fatalf("GET /desktop/api/info: %v", err)
	}
	var info DesktopInfo
	_ = json.NewDecoder(resp.Body).Decode(&info)
	resp.Body.Close()
	if info.LocalEngine.Running || !info.Portable || !info.AutostartSupported {
		t.Fatalf("unexpected initial desktop info: %+v", info)
	}

	// 3. 启动本机辅助引擎并校验返回随机 Bearer Token 与实际连通性
	resp, err = http.Post(srv.URL+"/desktop/api/local-engine/start", "application/json", nil)
	if err != nil {
		t.Fatalf("POST start engine: %v", err)
	}
	var st LocalEngineStatus
	_ = json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !st.Running || st.BaseURL == "" || len(st.Token) < 32 {
		t.Fatalf("unexpected started local engine status (%d): %+v", resp.StatusCode, st)
	}

	// 用返回的 Bearer Token 实测访问本机引擎 /api/v1/health
	req, _ := http.NewRequest(http.MethodGet, st.BaseURL+"/api/v1/health", nil)
	req.Header.Set("Authorization", "Bearer "+st.Token)
	hResp, err := http.DefaultClient.Do(req)
	if err != nil || hResp.StatusCode != http.StatusOK {
		t.Fatalf("local engine /api/v1/health failed: err=%v resp=%v", err, hResp)
	}
	hResp.Body.Close()

	// 4. 开启开机自启
	resp, err = http.Post(srv.URL+"/desktop/api/autostart", "application/json", bytes.NewBufferString(`{"enabled":true}`))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST autostart failed: err=%v", err)
	}
	resp.Body.Close()
	if !auto.enabled {
		t.Fatal("expected autostart adapter enabled")
	}

	// 5. 停止本机辅助引擎
	resp, err = http.Post(srv.URL+"/desktop/api/local-engine/stop", "application/json", nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST stop engine failed: err=%v", err)
	}
	resp.Body.Close()
	if host.IsLocalEngineRunning() {
		t.Fatal("expected local engine stopped")
	}
}
