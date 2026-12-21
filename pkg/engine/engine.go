// Package engine 提供面向 CLI、桌面端 (Wails) 与移动端 (Android gomobile) 的可嵌入神仙道核心引擎门面。
package engine

import (
	"context"

	"sxd-pie-ng/internal/app"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/paths"
)

// Paths 描述跨平台应用数据、运行时状态、配置与日志目录集合。
type Paths = paths.AppPaths

// UserAppPaths 按平台标准规范解析跨平台应用数据目录。
func UserAppPaths(appName, baseDir string) (Paths, error) {
	return paths.UserAppPaths(appName, baseDir)
}

// Options 配置嵌入式核心引擎启动参数。
type Options struct {
	ConfigPath       string
	Config           *config.Config
	Paths            Paths
	ExtractAssets    bool
	Version          string
	Debug            bool
	SetupSlog        bool
	EnableFileLog    *bool
	LogBufferSize    int
	ListenPort       *int
	HostOverride     string
	APITokenOverride string
	NodeNameOverride string
}

// Engine 可嵌入的神仙道助手核心引擎实例。
type Engine struct {
	inner *app.Engine
}

// New 创建嵌入式核心引擎实例。
func New(opts Options) *Engine {
	return &Engine{
		inner: app.NewEngine(app.Options{
			ConfigPath:       opts.ConfigPath,
			Config:           opts.Config,
			Paths:            opts.Paths,
			ExtractAssets:    opts.ExtractAssets,
			Version:          opts.Version,
			Debug:            opts.Debug,
			SetupSlog:        opts.SetupSlog,
			EnableFileLog:    opts.EnableFileLog,
			LogBufferSize:    opts.LogBufferSize,
			ListenPort:       opts.ListenPort,
			HostOverride:     opts.HostOverride,
			APITokenOverride: opts.APITokenOverride,
			NodeNameOverride: opts.NodeNameOverride,
		}),
	}
}

// Start 启动角色会话舰队、调度器与 /api/v1 控制面 HTTP 服务。
func (e *Engine) Start(ctx context.Context) error {
	return e.inner.Start(ctx)
}

// Stop 优雅关闭控制面、调度器、所有角色连接及本地资源。
func (e *Engine) Stop(ctx context.Context) error {
	return e.inner.Stop(ctx)
}

// Addr 返回本地 HTTP 控制面实际监听地址（如 127.0.0.1:8080）。
func (e *Engine) Addr() string {
	return e.inner.Addr()
}

// NotifyNetworkChanged 通知底层网络环境变化（用于移动端切网或桌面端休眠唤醒）。
func (e *Engine) NotifyNetworkChanged() {
	e.inner.NotifyNetworkChanged()
}

// UpdateAccountCookie 热更新指定账号的心动 Cookie 并触发凭据刷新重连。
func (e *Engine) UpdateAccountCookie(accountIndex int, cookie string) error {
	return e.inner.UpdateAccountCookie(accountIndex, cookie)
}

// TriggerRoutine 手动单次立即触发指定角色上的玩法。
func (e *Engine) TriggerRoutine(roleID, id string) error {
	return e.inner.TriggerRoutine(roleID, id)
}

// ReconnectRole 主动触发指定角色会话重连。
func (e *Engine) ReconnectRole(roleID string) error {
	return e.inner.ReconnectRole(roleID)
}

// PauseRole 主动停止指定角色挂机并断开游戏连接。
func (e *Engine) PauseRole(roleID string) error {
	return e.inner.PauseRole(roleID)
}

// ResumeRole 恢复指定角色挂机并重新上线。
func (e *Engine) ResumeRole(roleID string) error {
	return e.inner.ResumeRole(roleID)
}

// PauseAllRoles 停止当前引擎内所有角色挂机。
func (e *Engine) PauseAllRoles() int {
	return e.inner.PauseAllRoles()
}

// ResumeAllRoles 恢复当前引擎内所有已暂停角色挂机。
func (e *Engine) ResumeAllRoles() int {
	return e.inner.ResumeAllRoles()
}
