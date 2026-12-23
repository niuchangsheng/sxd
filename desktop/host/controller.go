// Package host 提供桌面端宿主控制器（便携目录解析、可选本机辅助引擎、开机自启与 /desktop/api/* 路由）。
package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/pkg/engine"
)

const starterLocalConfigYAML = `# 神仙道助手 — 桌面端本机辅助挂机配置
# 提示：桌面端默认以远程遥控 dev / NAS 为主；仅在手动启动「本机引擎」时使用本配置。
# 请在界面「配置与商店 -> 账号与心动 Cookie」或「专家 YAML」中填入角色与 Cookie 后开启 auto_login。

server:
  host: "127.0.0.1"
  port: 0
  node_name: "本机引擎"

log:
  enabled: true
  dir: "logs"
  file: "sxd-local.log"
  level: "info"
  rotate_interval: "24h"
  max_size_mb: 10
  max_backups: 5

accounts:
  - platform: "xindong"
    username: ""
    password: ""
    cookie: ""
    roles:
      - server_id: "s0"
        role_name: "默认角色"
        auto_login: false

scheduler:
  preset: "recommended"
  currency_mode: "coin_and_daoyuan"
  jitter:
    min_seconds: 1.0
    max_seconds: 2.5
  shop:
    items: [7089, 6192, 7298]
`

// AutostartAdapter 抽象操作系统开机自启能力（生产环境由 Wails v3 AutostartManager 提供）。
type AutostartAdapter interface {
	IsEnabled() (bool, error)
	Enable() error
	Disable() error
}

// LocalEngineStatus 描述本机辅助引擎的实时状态。
type LocalEngineStatus struct {
	Running   bool   `json:"running"`
	Addr      string `json:"addr,omitempty"`
	BaseURL   string `json:"base_url,omitempty"`
	Token     string `json:"token,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

// DesktopInfo 返回给前端 SPA 的桌面壳环境元数据。
type DesktopInfo struct {
	Platform           string            `json:"platform"`
	Version            string            `json:"version"`
	Portable           bool              `json:"portable"`
	DataDir            string            `json:"data_dir"`
	ConfigPath         string            `json:"config_path"`
	AutostartSupported bool              `json:"autostart_supported"`
	AutostartEnabled   bool              `json:"autostart_enabled"`
	LocalEngine        LocalEngineStatus `json:"local_engine"`
}

// HostController 管理桌面端数据目录（含便携模式）、可选本机挂机引擎、开机自启与 /desktop/api/* 控制接口。
type HostController struct {
	version   string
	portable  bool
	paths     engine.Paths
	cfgPath   string
	autostart AutostartAdapter

	mu         sync.RWMutex
	eng        *engine.Engine
	engCancel  context.CancelFunc
	token      string
	lastErr    string
	onStateChg func(running bool)
}

// ResolveDesktopPaths 解析桌面端持久化目录。
// 若可执行文件同级目录存在 portable.flag，则启用便携模式（数据落盘至同级 portable_data/）；
// 否则遵循各系统标准应用数据目录（macOS Application Support / Windows AppData）。
func ResolveDesktopPaths(exeDirOverride string) (paths engine.Paths, portable bool, err error) {
	exeDir := exeDirOverride
	if exeDir == "" {
		if exe, eErr := os.Executable(); eErr == nil {
			exeDir = filepath.Dir(exe)
		}
	}
	if exeDir != "" {
		if _, statErr := os.Stat(filepath.Join(exeDir, "portable.flag")); statErr == nil {
			p, pErr := engine.UserAppPaths("sxd-helper", filepath.Join(exeDir, "portable_data"))
			return p, true, pErr
		}
	}
	p, pErr := engine.UserAppPaths("sxd-helper", "")
	return p, false, pErr
}

// NewHostController 创建桌面宿主控制器。
func NewHostController(version string, paths engine.Paths, portable bool) (*HostController, error) {
	if err := paths.EnsureDirs(); err != nil {
		return nil, fmt.Errorf("desktop: ensure app dirs failed: %w", err)
	}
	cfgPath := filepath.Join(paths.ConfigDir, "local.yaml")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if wErr := os.WriteFile(cfgPath, []byte(starterLocalConfigYAML), 0o600); wErr != nil {
			return nil, fmt.Errorf("desktop: write starter local.yaml failed: %w", wErr)
		}
	}
	return &HostController{
		version:  version,
		portable: portable,
		paths:    paths,
		cfgPath:  cfgPath,
	}, nil
}

// SetAutostartAdapter 注入开机自启适配器。
func (h *HostController) SetAutostartAdapter(a AutostartAdapter) {
	h.mu.Lock()
	h.autostart = a
	h.mu.Unlock()
}

// SetOnEngineStateChange 绑定本机引擎启停状态回调（用于同步系统托盘菜单文案）。
func (h *HostController) SetOnEngineStateChange(fn func(running bool)) {
	h.mu.Lock()
	h.onStateChg = fn
	h.mu.Unlock()
}

// Info 返回当前桌面端环境与本机引擎状态。
func (h *HostController) Info() DesktopInfo {
	h.mu.RLock()
	eng := h.eng
	tok := h.token
	lastErr := h.lastErr
	auto := h.autostart
	h.mu.RUnlock()

	st := LocalEngineStatus{LastError: lastErr}
	if eng != nil {
		if addr := eng.Addr(); addr != "" {
			st.Running = true
			st.Addr = addr
			st.BaseURL = "http://" + addr
			st.Token = tok
		}
	}

	autoSupported := false
	autoEnabled := false
	if auto != nil {
		if enabled, err := auto.IsEnabled(); err == nil {
			autoSupported = true
			autoEnabled = enabled
		}
	}

	plat := runtime.GOOS
	if plat == "darwin" {
		plat = "macos"
	}

	return DesktopInfo{
		Platform:           plat,
		Version:            h.version,
		Portable:           h.portable,
		DataDir:            filepath.Dir(h.paths.ConfigDir),
		ConfigPath:         h.cfgPath,
		AutostartSupported: autoSupported,
		AutostartEnabled:   autoEnabled,
		LocalEngine:        st,
	}
}

// IsLocalEngineRunning 报告本机辅助引擎是否正在运行。
func (h *HostController) IsLocalEngineRunning() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.eng != nil
}

// StartLocalEngine 按需启动本机辅助挂机引擎（仅绑定 127.0.0.1 随机空闲端口并生成一次性 32 字节 Bearer Token）。
func (h *HostController) StartLocalEngine() (LocalEngineStatus, error) {
	h.mu.Lock()
	if h.eng != nil {
		st := LocalEngineStatus{
			Running: true,
			Addr:    h.eng.Addr(),
			BaseURL: "http://" + h.eng.Addr(),
			Token:   h.token,
		}
		h.mu.Unlock()
		return st, nil
	}
	h.mu.Unlock()

	sessionToken := generateRandomToken(32)
	ephemeralPort := 0
	eng := engine.New(engine.Options{
		ConfigPath:       h.cfgPath,
		Paths:            h.paths,
		ExtractAssets:    true,
		Version:          h.version,
		SetupSlog:        true,
		ListenPort:       &ephemeralPort,
		HostOverride:     "127.0.0.1",
		APITokenOverride: sessionToken,
		NodeNameOverride: "本机引擎",
	})

	runCtx, cancel := context.WithCancel(context.Background())
	if err := eng.Start(runCtx); err != nil {
		cancel()
		h.setLastError(err.Error())
		return LocalEngineStatus{LastError: err.Error()}, err
	}

	h.mu.Lock()
	h.eng = eng
	h.engCancel = cancel
	h.token = sessionToken
	h.lastErr = ""
	cb := h.onStateChg
	h.mu.Unlock()

	if cb != nil {
		cb(true)
	}

	addr := eng.Addr()
	slog.Info("桌面端本机辅助引擎已启动", "addr", addr, "portable", h.portable)
	return LocalEngineStatus{
		Running: true,
		Addr:    addr,
		BaseURL: "http://" + addr,
		Token:   sessionToken,
	}, nil
}

// StopLocalEngine 优雅停止本机辅助挂机引擎（幂等）。
func (h *HostController) StopLocalEngine(ctx context.Context) error {
	h.mu.Lock()
	eng := h.eng
	cancel := h.engCancel
	h.eng = nil
	h.engCancel = nil
	h.token = ""
	cb := h.onStateChg
	h.mu.Unlock()

	if eng == nil {
		return nil
	}
	if cancel != nil {
		cancel()
	}
	if ctx == nil {
		var stopCancel context.CancelFunc
		ctx, stopCancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
	}
	err := eng.Stop(ctx)
	if cb != nil {
		cb(false)
	}
	slog.Info("桌面端本机辅助引擎已停止")
	return err
}

// NotifyNetworkChanged 在系统休眠唤醒或网络切换时通知本机引擎主动刷新连接。
func (h *HostController) NotifyNetworkChanged() {
	h.mu.RLock()
	eng := h.eng
	h.mu.RUnlock()
	if eng != nil {
		eng.NotifyNetworkChanged()
	}
}

// OpenDataDir 使用系统文件管理器打开本地配置与数据目录。
func (h *HostController) OpenDataDir() error {
	dir := filepath.Dir(h.paths.ConfigDir)
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", dir).Start()
	case "windows":
		return exec.Command("explorer", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}

// Handler 构建挂入 Wails AssetServer 的统一 HTTP 处理器（托管桌面宿主 API + 嵌入式 SPA）。
func (h *HostController) Handler(staticFS fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desktop/api/info", h.handleInfo)
	mux.HandleFunc("POST /desktop/api/local-engine/start", h.handleStartEngine)
	mux.HandleFunc("POST /desktop/api/local-engine/stop", h.handleStopEngine)
	mux.HandleFunc("POST /desktop/api/autostart", h.handleAutostart)
	mux.HandleFunc("POST /desktop/api/open-data-dir", h.handleOpenDataDir)
	if staticFS != nil {
		fileServer := http.FileServer(http.FS(staticFS))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
				w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			}
			fileServer.ServeHTTP(w, r)
		})
	}
	return mux
}

func (h *HostController) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeDesktopJSON(w, http.StatusOK, h.Info())
}

func (h *HostController) handleStartEngine(w http.ResponseWriter, _ *http.Request) {
	st, err := h.StartLocalEngine()
	if err != nil {
		writeDesktopJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "local_engine": st})
		return
	}
	writeDesktopJSON(w, http.StatusOK, st)
}

func (h *HostController) handleStopEngine(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := h.StopLocalEngine(ctx); err != nil {
		writeDesktopJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeDesktopJSON(w, http.StatusOK, LocalEngineStatus{Running: false})
}

func (h *HostController) handleAutostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDesktopJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}
	h.mu.RLock()
	auto := h.autostart
	h.mu.RUnlock()
	if auto == nil {
		writeDesktopJSON(w, http.StatusNotImplemented, map[string]string{"error": "当前环境不支持开机自启配置"})
		return
	}
	var err error
	if req.Enabled {
		err = auto.Enable()
	} else {
		err = auto.Disable()
	}
	if err != nil {
		writeDesktopJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeDesktopJSON(w, http.StatusOK, map[string]any{"status": "ok", "autostart_enabled": req.Enabled})
}

func (h *HostController) handleOpenDataDir(w http.ResponseWriter, _ *http.Request) {
	if err := h.OpenDataDir(); err != nil {
		writeDesktopJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeDesktopJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *HostController) setLastError(msg string) {
	h.mu.Lock()
	h.lastErr = msg
	h.mu.Unlock()
}

func generateRandomToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeDesktopJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}
