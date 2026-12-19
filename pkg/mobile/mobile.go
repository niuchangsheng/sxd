// Package mobile 提供专供 Android (gomobile bind -> sxdcore.aar) 调用的扁平化核心引擎接口。
// 所有导出函数严格仅使用 gomobile 支持的基础类型 (string / bool / error)，
// 并在启动前自动配置 Android 沙箱 TMPDIR、初始化目录与默认配置、生成一次性 32 字节 Bearer Token。
package mobile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/pkg/engine"
)

const starterMobileConfigYAML = `# 神仙道助手 — Android 本机辅助挂机配置
# 提示：手机端推荐以远程遥控 dev / NAS 为主；仅在启动「手机本机挂机服务」时使用本配置。
# 请在界面「配置与商店 -> 账号与心动 Cookie」或「专家 YAML」中填入角色与 Cookie 后开启 auto_login。

server:
  host: "127.0.0.1"
  port: 0
  node_name: "手机本机引擎"

log:
  enabled: true
  dir: "logs"
  file: "sxd-mobile.log"
  level: "info"
  rotate_interval: "24h"
  max_size_mb: 5
  max_backups: 3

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

type engineStatus struct {
	Running    bool   `json:"running"`
	Addr       string `json:"addr,omitempty"`
	BaseURL    string `json:"base_url,omitempty"`
	Token      string `json:"token,omitempty"`
	DataDir    string `json:"data_dir,omitempty"`
	ConfigPath string `json:"config_path,omitempty"`
	LastError  string `json:"last_error,omitempty"`
}

var (
	mu         sync.RWMutex
	activeEng  *engine.Engine
	engCancel  context.CancelFunc
	activeTok  string
	activeData string
	activeCfg  string
	lastErr    string
)

// DefaultConfigPath 返回指定 filesDir 下的默认本机配置文件路径。
func DefaultConfigPath(filesDir string) string {
	return filepath.Join(filesDir, "configs", "local.yaml")
}

// Start 在 Android 沙箱目录内启动嵌入式神仙道核心引擎。
//
// 参数：
//   - filesDir: Android context.filesDir 绝对路径（存放释放的 gamedata.db、配置、状态与日志）
//   - cacheDir: Android context.cacheDir 绝对路径（写入 TMPDIR，避免 SQLite 访问不可写的 /tmp）
//   - version: App 版本号字符串（可为空，默认 "android"）
//
// 返回 JSON 格式状态字符串（含实际回环监听地址 base_url 与一次性 32 字节 Bearer token）。
func Start(filesDir, cacheDir, version string) (string, error) {
	filesDir = strings.TrimSpace(filesDir)
	cacheDir = strings.TrimSpace(cacheDir)
	if filesDir == "" {
		return "", fmt.Errorf("mobile: filesDir 不能为空")
	}
	if version == "" {
		version = "android"
	}

	mu.Lock()
	if activeEng != nil {
		st := snapshotStatusLocked()
		mu.Unlock()
		return encodeStatus(st), nil
	}
	mu.Unlock()

	if cacheDir != "" {
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			setLastError(err.Error())
			return "", fmt.Errorf("mobile: create cacheDir: %w", err)
		}
		_ = os.Setenv("TMPDIR", cacheDir)
	}

	appPaths, err := engine.UserAppPaths("sxd-helper", filesDir)
	if err != nil {
		setLastError(err.Error())
		return "", fmt.Errorf("mobile: resolve paths: %w", err)
	}
	if err := appPaths.EnsureDirs(); err != nil {
		setLastError(err.Error())
		return "", fmt.Errorf("mobile: ensure dirs: %w", err)
	}

	cfgPath := DefaultConfigPath(filesDir)
	if _, statErr := os.Stat(cfgPath); os.IsNotExist(statErr) {
		if wErr := os.WriteFile(cfgPath, []byte(starterMobileConfigYAML), 0o600); wErr != nil {
			setLastError(wErr.Error())
			return "", fmt.Errorf("mobile: write starter config: %w", wErr)
		}
	}

	sessionToken := generateToken(32)
	ephemeralPort := 0
	eng := engine.New(engine.Options{
		ConfigPath:       cfgPath,
		Paths:            appPaths,
		ExtractAssets:    true,
		Version:          version,
		SetupSlog:        true,
		ListenPort:       &ephemeralPort,
		HostOverride:     "127.0.0.1",
		APITokenOverride: sessionToken,
		NodeNameOverride: "手机本机引擎",
	})

	runCtx, cancel := context.WithCancel(context.Background())
	if err := eng.Start(runCtx); err != nil {
		cancel()
		setLastError(err.Error())
		return "", fmt.Errorf("mobile: start engine: %w", err)
	}

	mu.Lock()
	activeEng = eng
	engCancel = cancel
	activeTok = sessionToken
	activeData = filesDir
	activeCfg = cfgPath
	lastErr = ""
	st := snapshotStatusLocked()
	mu.Unlock()

	slog.Info("Android 本机核心引擎已启动", "addr", st.Addr, "files_dir", filesDir)
	return encodeStatus(st), nil
}

// Stop 优雅关闭正在运行的本机核心引擎（幂等）。
func Stop() error {
	mu.Lock()
	eng := activeEng
	cancel := engCancel
	activeEng = nil
	engCancel = nil
	activeTok = ""
	mu.Unlock()

	if eng == nil {
		return nil
	}
	if cancel != nil {
		cancel()
	}
	ctx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopCancel()
	err := eng.Stop(ctx)
	slog.Info("Android 本机核心引擎已停止")
	return err
}

// IsRunning 报告本机核心引擎当前是否处于运行状态。
func IsRunning() bool {
	mu.RLock()
	defer mu.RUnlock()
	return activeEng != nil
}

// NotifyNetworkChanged 响应 Android ConnectivityManager.NetworkCallback，在 Wi-Fi/5G 切换时主动重建活跃会话。
func NotifyNetworkChanged() {
	mu.RLock()
	eng := activeEng
	mu.RUnlock()
	if eng != nil {
		eng.NotifyNetworkChanged()
	}
}

// GetStatusJSON 返回当前本机核心引擎的 JSON 状态快照。
func GetStatusJSON() string {
	mu.RLock()
	st := snapshotStatusLocked()
	mu.RUnlock()
	return encodeStatus(st)
}

func snapshotStatusLocked() engineStatus {
	st := engineStatus{
		DataDir:    activeData,
		ConfigPath: activeCfg,
		LastError:  lastErr,
	}
	if activeEng != nil {
		if addr := activeEng.Addr(); addr != "" {
			st.Running = true
			st.Addr = addr
			st.BaseURL = "http://" + addr
			st.Token = activeTok
		}
	}
	return st
}

func setLastError(msg string) {
	mu.Lock()
	lastErr = msg
	mu.Unlock()
}

func encodeStatus(st engineStatus) string {
	b, _ := json.Marshal(st)
	return string(b)
}

func generateToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
