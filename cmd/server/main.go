// Package main 提供神仙道助手服务端主入口与运行时生命周期管理。
//
// 本入口保持向后兼容的 CLI 参数与行为，核心运行时委托给可嵌入引擎 pkg/engine。
//
// @author Ateng
// @since 2026-10-08
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/pkg/engine"
)

var (
	// Version 编译期注入的版本号
	Version = "dev"
	// Commit 编译期注入的 Git Commit 散列
	Commit = "none"
	// Date 编译期注入的构建日期
	Date = "unknown"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, os.Args[1:]); err != nil {
		slog.Error("服务异常退出", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("sxd-pie-ng", flag.ContinueOnError)
	versionFlag := fs.Bool("v", false, "打印版本信息并退出")
	configPath := fs.String("config", "configs/config.yaml", "配置文件路径")
	browserLoginFlag := fs.Bool("browser-login", false, "启动前弹出浏览器交互登录以自动捕获/更新 Cookie")
	debugFlag := fs.Bool("debug", false, "是否开启Debug日志输出 (默认关闭，屏幕仅输出业务Info及以上日志)")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *versionFlag {
		fmt.Printf("sxd-pie-ng version %s (commit: %s, built: %s)\n", Version, Commit, Date)
		return nil
	}

	targetConfig := *configPath
	if _, err := os.Stat(targetConfig); os.IsNotExist(err) && targetConfig == "configs/config.yaml" {
		targetConfig = "configs/config.example.yaml"
	}

	if *browserLoginFlag {
		if err := runBrowserLogin(ctx, targetConfig); err != nil {
			slog.Error("浏览器辅助登录未完成", "error", err)
		}
	}

	// 单二进制部署至无 data/ 目录的环境时自动释放内嵌静态资产；仓库开发态保持目录整洁。
	_, dictErr := dictionary.ResolveDatabasePath("")
	eng := engine.New(engine.Options{
		ConfigPath:    targetConfig,
		ExtractAssets: dictErr != nil,
		Version:       Version,
		Debug:         *debugFlag,
		SetupSlog:     true,
	})
	if err := eng.Start(ctx); err != nil {
		return err
	}

	slog.Info("服务就绪，等待运行信号 (按 Ctrl+C 退出)")
	<-ctx.Done()

	slog.Info("收到停机信号，正在优雅关闭服务...")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()

	return eng.Stop(shutdownCtx)
}

func runBrowserLogin(ctx context.Context, configPath string) error {
	slog.Info("正在拉起浏览器交互式登录助手以获取/刷新 Cookie...", "config", configPath)
	scriptPaths := []string{
		"scripts/browser_login.py",
		"../scripts/browser_login.py",
	}
	scriptPath := ""
	for _, p := range scriptPaths {
		if _, err := os.Stat(p); err == nil {
			scriptPath = p
			break
		}
	}
	if scriptPath == "" {
		return fmt.Errorf("未找到交互登录脚本 scripts/browser_login.py")
	}

	cmd := exec.CommandContext(ctx, "python3", scriptPath, "--config", configPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
