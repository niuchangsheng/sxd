// Package paths 提供跨平台统一的应用目录抽象 (DataDir / RuntimeDir / ConfigDir / LogDir)。
//
// 默认值与传统 CLI/服务器相对路径 ("data" / "data/runtime" / "configs" / "logs")
// 保持完全一致，保证现有 Linux 部署零破坏；桌面端 (macOS / Windows) 与移动端
// (Android) 可在引擎启动前通过 SetGlobal 注入各自的应用私有沙箱目录。
package paths

import (
	"os"
	"path/filepath"
	"sync"
)

// AppPaths 描述应用运行期使用的四类标准目录。
type AppPaths struct {
	// DataDir 静态只读资产目录 (gamedata.db、answers.txt、monkeyanswer.ini、scra.ini 等)。
	DataDir string
	// RuntimeDir 运行期状态持久化目录 (各玩法防重/跳过/冷却状态 JSON)。
	RuntimeDir string
	// ConfigDir 配置文件目录。
	ConfigDir string
	// LogDir 本地文件日志目录。
	LogDir string
}

// Default 返回与现有相对工作目录完全兼容的默认路径集合。
func Default() AppPaths {
	return AppPaths{
		DataDir:    "data",
		RuntimeDir: filepath.Join("data", "runtime"),
		ConfigDir:  "configs",
		LogDir:     "logs",
	}
}

// Normalize 补全空缺目录字段，返回规整后的 AppPaths。
func (p AppPaths) Normalize() AppPaths {
	def := Default()
	if p.DataDir == "" {
		p.DataDir = def.DataDir
	}
	if p.RuntimeDir == "" {
		if p.DataDir != def.DataDir {
			p.RuntimeDir = filepath.Join(p.DataDir, "runtime")
		} else {
			p.RuntimeDir = def.RuntimeDir
		}
	}
	if p.ConfigDir == "" {
		p.ConfigDir = def.ConfigDir
	}
	if p.LogDir == "" {
		p.LogDir = def.LogDir
	}
	return p
}

// EnsureDirs 创建所有非空配置目录（幂等）。
func (p AppPaths) EnsureDirs() error {
	for _, dir := range []string{p.DataDir, p.RuntimeDir, p.ConfigDir, p.LogDir} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// UserAppPaths 返回桌面端标准应用私有数据根目录下的 AppPaths。
// 若传入自定义 baseDir 则以其作为根目录；否则优先使用 os.UserConfigDir()/appName。
func UserAppPaths(appName, baseDir string) (AppPaths, error) {
	if appName == "" {
		appName = "sxd-helper"
	}
	root := baseDir
	if root == "" {
		cfgRoot, err := os.UserConfigDir()
		if err != nil {
			return Default(), err
		}
		root = filepath.Join(cfgRoot, appName)
	}
	return AppPaths{
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
		ConfigDir:  filepath.Join(root, "configs"),
		LogDir:     filepath.Join(root, "logs"),
	}, nil
}

var (
	globalMu sync.RWMutex
	global   = Default()
)

// Global 返回当前进程生效的全局应用路径集合。
func Global() AppPaths {
	globalMu.RLock()
	p := global
	globalMu.RUnlock()
	return p
}

// SetGlobal 设置当前进程生效的全局应用路径集合。
func SetGlobal(p AppPaths) {
	norm := p.Normalize()
	globalMu.Lock()
	global = norm
	globalMu.Unlock()
}

// ResetGlobal 将全局应用路径恢复为默认值（供单元测试清理）。
func ResetGlobal() {
	globalMu.Lock()
	global = Default()
	globalMu.Unlock()
}

// DataFile 返回 DataDir 下的目标文件路径。
func DataFile(name string) string {
	return filepath.Join(Global().DataDir, name)
}

// RuntimeFile 返回 RuntimeDir 下的目标文件路径。
func RuntimeFile(name string) string {
	return filepath.Join(Global().RuntimeDir, name)
}

// ConfigFile 返回 ConfigDir 下的目标文件路径。
func ConfigFile(name string) string {
	return filepath.Join(Global().ConfigDir, name)
}

// LogDir 返回当前生效的日志目录。
func LogDir() string {
	return Global().LogDir
}
