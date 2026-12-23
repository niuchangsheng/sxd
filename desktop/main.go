// Package main 提供神仙道助手 macOS / Windows 桌面端壳层（基于 Wails v3）。
// 默认以远程遥控 dev / NAS 节点为主，并支持按需启停本机辅助挂机引擎、系统托盘常驻、
// 关窗隐藏至托盘、开机自启以及系统休眠唤醒自动刷新网络连接。
package main

import (
	"context"
	_ "embed"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"sxd-pie-ng-desktop/host"
	"sxd-pie-ng/pkg/webui"
)

var (
	// Version 编译期注入的版本号
	Version = "dev"
)

//go:embed assets/appicon.png
var appIconPNG []byte

//go:embed assets/trayicon.png
var trayIconPNG []byte

func main() {
	// 前台/待机功耗收敛：桌面控制壳主要承载远控与少量轻量协程，限制 OS 线程数并适度放宽 GC 周期减少空闲唤醒
	if runtime.NumCPU() > 2 {
		runtime.GOMAXPROCS(2)
	}
	debug.SetGCPercent(200)

	appPaths, portable, err := host.ResolveDesktopPaths("")
	if err != nil {
		slog.Error("解析桌面应用目录失败", "error", err)
		os.Exit(1)
	}
	ctrl, err := host.NewHostController(Version, appPaths, portable)
	if err != nil {
		slog.Error("初始化桌面宿主控制器失败", "error", err)
		os.Exit(1)
	}

	staticFS, err := webui.StaticFS()
	if err != nil {
		slog.Error("加载嵌入式前端 SPA 失败", "error", err)
		os.Exit(1)
	}

	var quitting atomic.Bool
	var mainWindow *application.WebviewWindow
	var windowVisible atomic.Bool
	windowVisible.Store(true)
	var windowFocused atomic.Bool
	windowFocused.Store(true)
	notifyWebVisibility := func(visible bool) {
		prev := windowVisible.Swap(visible)
		if prev == visible || mainWindow == nil {
			return
		}
		if visible {
			mainWindow.ExecJS(`window.dispatchEvent(new CustomEvent('sxd-host-visibility',{detail:{visible:true}}))`)
		} else {
			mainWindow.ExecJS(`window.dispatchEvent(new CustomEvent('sxd-host-visibility',{detail:{visible:false}}))`)
		}
	}
	notifyWebFocus := func(focused bool) {
		prev := windowFocused.Swap(focused)
		if prev == focused || mainWindow == nil {
			return
		}
		if focused {
			mainWindow.ExecJS(`window.dispatchEvent(new CustomEvent('sxd-host-focus',{detail:{focused:true}}))`)
		} else {
			mainWindow.ExecJS(`window.dispatchEvent(new CustomEvent('sxd-host-focus',{detail:{focused:false}}))`)
		}
	}
	showMainWindow := func() {
		if mainWindow != nil {
			mainWindow.Show()
			mainWindow.Focus()
			notifyWebVisibility(true)
			notifyWebFocus(true)
		}
	}

	app := application.New(application.Options{
		Name:        "神仙道助手",
		Description: "神仙道跨平台自动化多节点控制台 (sxd-pie-ng)",
		Icon:        appIconPNG,
		Assets: application.AssetOptions{
			Handler:        ctrl.Handler(staticFS),
			DisableLogging: true,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.niuchangsheng.sxd-helper",
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				showMainWindow()
			},
		},
		OnShutdown: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = ctrl.StopLocalEngine(ctx)
		},
	})

	ctrl.SetAutostartAdapter(app.Autostart)

	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "神仙道助手 · sxd-pie-ng",
		Width:            1280,
		Height:           840,
		MinWidth:         390,
		MinHeight:        680,
		BackgroundType:   application.BackgroundTypeSolid,
		BackgroundColour: application.RGBA{Red: 246, Green: 245, Blue: 241, Alpha: 255},
		URL:              "/",
	})

	// 关闭主窗口时隐藏至系统托盘，并通知前端暂停轮询/SSE/动画以降低待机能耗
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		e.Cancel()
		notifyWebFocus(false)
		notifyWebVisibility(false)
		mainWindow.Hide()
	})
	mainWindow.OnWindowEvent(events.Common.WindowHide, func(_ *application.WindowEvent) {
		notifyWebFocus(false)
		notifyWebVisibility(false)
	})
	mainWindow.OnWindowEvent(events.Common.WindowMinimise, func(_ *application.WindowEvent) {
		notifyWebFocus(false)
		notifyWebVisibility(false)
	})
	mainWindow.OnWindowEvent(events.Common.WindowShow, func(_ *application.WindowEvent) {
		notifyWebVisibility(true)
	})
	mainWindow.OnWindowEvent(events.Common.WindowUnMinimise, func(_ *application.WindowEvent) {
		notifyWebVisibility(true)
	})
	mainWindow.OnWindowEvent(events.Common.WindowFocus, func(_ *application.WindowEvent) {
		if mainWindow != nil && mainWindow.IsVisible() {
			notifyWebVisibility(true)
			notifyWebFocus(true)
		}
	})
	mainWindow.OnWindowEvent(events.Common.WindowLostFocus, func(_ *application.WindowEvent) {
		notifyWebFocus(false)
	})

	// macOS 点击 Dock 图标重新唤起主窗口 / Cmd+H 隐藏与前后台焦点切换时同步省电状态
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(_ *application.ApplicationEvent) {
		showMainWindow()
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidHide, func(_ *application.ApplicationEvent) {
		notifyWebFocus(false)
		notifyWebVisibility(false)
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidUnhide, func(_ *application.ApplicationEvent) {
		if mainWindow != nil && mainWindow.IsVisible() {
			notifyWebVisibility(true)
		}
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidResignActive, func(_ *application.ApplicationEvent) {
		notifyWebFocus(false)
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidBecomeActive, func(_ *application.ApplicationEvent) {
		if mainWindow != nil && mainWindow.IsVisible() {
			notifyWebVisibility(true)
			notifyWebFocus(true)
		}
	})

	// 系统休眠前暂停前端活跃连接；唤醒后恢复前端并通知本机引擎主动刷新半开 TCP 连接
	app.Event.OnApplicationEvent(events.Common.SystemWillSleep, func(_ *application.ApplicationEvent) {
		notifyWebVisibility(false)
	})
	app.Event.OnApplicationEvent(events.Common.SystemDidWake, func(_ *application.ApplicationEvent) {
		ctrl.NotifyNetworkChanged()
		if mainWindow != nil && mainWindow.IsVisible() {
			notifyWebVisibility(true)
		}
	})
	app.Event.OnApplicationEvent(events.Common.NetworkChanged, func(_ *application.ApplicationEvent) {
		ctrl.NotifyNetworkChanged()
	})

	// 系统托盘（macOS 菜单栏 / Windows 托盘区）
	tray := app.SystemTray.New()
	// 使用神仙道官方彩色小助手图标，避免 macOS SetTemplateIcon 将彩色位图抹成纯黑方块
	tray.SetIcon(trayIconPNG)
	tray.SetTooltip("神仙道助手 (sxd-pie-ng)")

	trayMenu := app.NewMenu()
	trayMenu.Add("显示主窗口").OnClick(func(_ *application.Context) {
		showMainWindow()
	})
	toggleEngineItem := trayMenu.Add("启动本机辅助引擎")
	toggleEngineItem.OnClick(func(_ *application.Context) {
		go func() {
			if ctrl.IsLocalEngineRunning() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = ctrl.StopLocalEngine(ctx)
			} else {
				if _, startErr := ctrl.StartLocalEngine(); startErr != nil {
					slog.Error("通过托盘启动本机引擎失败", "error", startErr)
				}
			}
		}()
	})
	ctrl.SetOnEngineStateChange(func(running bool) {
		if running {
			toggleEngineItem.SetLabel("停止本机辅助引擎")
		} else {
			toggleEngineItem.SetLabel("启动本机辅助引擎")
		}
	})
	trayMenu.Add("打开本地配置目录").OnClick(func(_ *application.Context) {
		_ = ctrl.OpenDataDir()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("退出神仙道助手").OnClick(func(_ *application.Context) {
		quitting.Store(true)
		app.Quit()
	})
	tray.SetMenu(trayMenu)
	tray.OnClick(func() {
		showMainWindow()
	})

	if err := app.Run(); err != nil {
		slog.Error("桌面应用异常退出", "error", err)
		os.Exit(1)
	}
}
