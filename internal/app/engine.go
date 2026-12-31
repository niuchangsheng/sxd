package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/internal/assets"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/logging"
	"sxd-pie-ng/internal/paths"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/qa"
	"sxd-pie-ng/internal/scheduler"
	"sxd-pie-ng/internal/web"
)

// Options 定义可嵌入引擎的启动配置。
type Options struct {
	// ConfigPath 配置文件路径（当 Config 为 nil 时从此加载）
	ConfigPath string
	// Config 直接传入的内存配置（若非 nil 则优先使用，不从磁盘读取）
	Config *config.Config
	// Paths 跨平台目录集合；若任一字段非空则在启动时生效并自动建目录
	Paths paths.AppPaths
	// ExtractAssets 是否在加载字典/题库前自动释放内嵌静态数据资产至 DataDir
	ExtractAssets bool
	// Version 展示给健康检查与控制台的版本号
	Version string
	// Debug 开启调试日志级别
	Debug bool
	// SetupSlog 是否将复合日志处理器注册为进程全局 slog.Default()
	SetupSlog bool
	// EnableFileLog 可选覆盖是否启用本地文件日志（nil 遵循 cfg.Log.IsEnabled()）
	EnableFileLog *bool
	// LogBufferSize Web 环形内存日志缓冲容量（默认 500）
	LogBufferSize int
	// ListenPort 可选监听端口覆盖（例如设为 0 让 OS 分配空闲回环端口，适合桌面/移动端嵌入式模式）
	ListenPort *int
	// HostOverride 可选监听地址覆盖（例如嵌入式模式强制 "127.0.0.1"）
	HostOverride string
	// APITokenOverride 可选一次性 Bearer Token 覆盖（不写回配置文件）
	APITokenOverride string
	// NodeNameOverride 可选节点名称覆盖
	NodeNameOverride string
}

// Engine 封装神仙道助手完整运行时（配置、字典、题库、会话舰队、调度器与 /api/v1 控制面）。
// 可供 CLI (cmd/server)、桌面壳 (Wails) 及 Android (gomobile) 统一复用。
type Engine struct {
	opts Options

	mu        sync.RWMutex
	started   bool
	stopped   bool
	runCtx    context.Context
	runCancel context.CancelFunc
	bgWg      sync.WaitGroup

	cfg        *config.Config
	configPath string
	nodeName   string

	logBuf    *web.LogBuffer
	multiH    *MultiHandler
	logCloser io.Closer
	dictRepo  dictionary.Repository
	qaEngine  qa.Engine

	sessions          *SessionManager
	dispatcher        *scheduler.Dispatcher
	routineStateStore *scheduler.DailyStateStore
	routineMgr        *RoutineManager
	cfgCtrl           *ConfigController
	webServer         *web.Server
}

// NewEngine 创建尚未启动的引擎实例。
func NewEngine(opts Options) *Engine {
	if opts.Version == "" {
		opts.Version = "dev"
	}
	if opts.LogBufferSize <= 0 {
		opts.LogBufferSize = 500
	}
	return &Engine{opts: opts}
}

// Start 初始化资源并启动所有角色会话、调度器与 /api/v1 Web 控制面服务。
func (e *Engine) Start(parentCtx context.Context) error {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return fmt.Errorf("engine: already started")
	}
	e.started = true
	e.stopped = false
	e.mu.Unlock()

	// 1. 应用跨平台路径并按需释放内嵌静态资产
	hasCustomPaths := e.opts.Paths != (paths.AppPaths{})
	if hasCustomPaths {
		paths.SetGlobal(e.opts.Paths)
		if err := paths.Global().EnsureDirs(); err != nil {
			return fmt.Errorf("engine: ensure dirs failed: %w", err)
		}
	}
	if e.opts.ExtractAssets {
		if err := assets.EnsureExtracted(paths.Global().DataDir); err != nil {
			return fmt.Errorf("engine: extract embedded assets failed: %w", err)
		}
	}

	// 2. 初始化复合日志处理器与内存环形缓冲
	logLevel := slog.LevelInfo
	if e.opts.Debug {
		logLevel = slog.LevelDebug
	}
	logBuf := web.NewLogBuffer(e.opts.LogBufferSize)
	if e.opts.Debug {
		logBuf.SetMinLevel(slog.LevelDebug)
	}
	stdoutHandler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel})
	multiH := NewMultiHandler(stdoutHandler, logBuf)
	if e.opts.SetupSlog {
		slog.SetDefault(slog.New(multiH))
	}

	// 3. 加载配置
	cfg := e.opts.Config
	cfgPath := e.opts.ConfigPath
	if cfg == nil {
		if cfgPath == "" {
			cfgPath = "configs/config.yaml"
		}
		slog.Info("正在加载系统配置...", "file", cfgPath)
		loaded, err := config.Load(cfgPath)
		if err != nil {
			return fmt.Errorf("加载配置失败: %w", err)
		}
		cfg = loaded
	}

	// 尽早校验非回环地址 Fail-Closed 安全策略，避免无令牌时白费平台换票请求
	bindHost := cfg.Server.Host
	if strings.TrimSpace(e.opts.HostOverride) != "" {
		bindHost = strings.TrimSpace(e.opts.HostOverride)
	}
	if bindHost == "" {
		bindHost = "127.0.0.1"
	}
	apiToken := cfg.Server.APIToken
	if strings.TrimSpace(e.opts.APITokenOverride) != "" {
		apiToken = strings.TrimSpace(e.opts.APITokenOverride)
	}
	if !web.IsLoopbackHost(bindHost) && strings.TrimSpace(apiToken) == "" {
		return fmt.Errorf("web: refusing to bind non-loopback host %q without server.api_token (or SXD_API_TOKEN)", bindHost)
	}

	// 4. 按配置挂载本地轮转文件日志
	var logCloser io.Closer
	enableFileLog := cfg.Log.IsEnabled()
	if e.opts.EnableFileLog != nil {
		enableFileLog = *e.opts.EnableFileLog
	}
	if enableFileLog {
		fileLevel := logging.ParseLevel(cfg.Log.Level)
		if e.opts.Debug {
			fileLevel = slog.LevelDebug
		}
		rotateInterval, rotErr := time.ParseDuration(cfg.Log.RotateInterval)
		if rotErr != nil {
			slog.Warn("日志轮转周期配置无效，已回退为关闭时间轮转", "value", cfg.Log.RotateInterval, "error", rotErr)
			rotateInterval = 0
		}
		logDir := cfg.Log.Dir
		if hasCustomPaths && (logDir == "" || logDir == "logs") {
			logDir = paths.LogDir()
		}
		fileHandler, closer, fErr := logging.NewFileHandler(logging.Config{
			Dir:            logDir,
			FileName:       cfg.Log.File,
			Level:          fileLevel,
			MaxSizeBytes:   int64(cfg.Log.MaxSizeMB) * 1024 * 1024,
			RotateInterval: rotateInterval,
			MaxBackups:     cfg.Log.MaxBackups,
			MaxAge:         time.Duration(cfg.Log.MaxAgeDays) * 24 * time.Hour,
			JSON:           strings.EqualFold(cfg.Log.Format, "json"),
		})
		if fErr != nil {
			slog.Warn("本地文件日志初始化失败，将继续仅输出到控制台", "error", fErr)
		} else {
			multiH.AddHandler(fileHandler)
			if e.opts.SetupSlog {
				slog.SetDefault(slog.New(multiH))
			}
			logCloser = closer
			slog.Info("已启用本地文件日志",
				"dir", logDir,
				"file", cfg.Log.File,
				"level", fileLevel.String(),
				"max_size_mb", cfg.Log.MaxSizeMB,
				"rotate_interval", cfg.Log.RotateInterval,
			)
		}
	}

	// 5. 加载数据字典与问答题库
	dictRepo, err := dictionary.NewRepository("")
	if err != nil {
		slog.Warn("未检测到本地游戏数据字典，部分元数据查询将降级", "error", err)
	} else {
		dictionary.SetDefault(dictRepo)
		slog.Info("已成功挂载官方游戏数据字典 gamedata.db")
	}

	qaEngine, err := qa.NewEngine("")
	if err != nil {
		slog.Warn("未检测到本地问答题库，仙履答题将以默认模式运行", "error", err)
	} else {
		slog.Info("已成功加载智能题库问答引擎", "total_questions", qaEngine.Size())
	}

	// 6. 装配核心运行时组件与 /api/v1 控制面
	nodeName := deriveNodeName(cfg.Server.NodeName, cfgPath)
	if strings.TrimSpace(e.opts.NodeNameOverride) != "" {
		nodeName = strings.TrimSpace(e.opts.NodeNameOverride)
	}
	sessionMgr := NewSessionManager()
	dispatcher := scheduler.NewDispatcher()
	routineStateStore := scheduler.NewDailyStateStore(paths.RuntimeFile(routineStateFileName(nodeName)))
	dispatcher.SetStateStore(routineStateStore)

	ticketCache := platform.NewTicketCache(90 * time.Minute)
	ticketCache.SetMinAccountLoginInterval(3 * time.Second)
	if fwAuth, fwErr := platform.NewFengwanAuthenticator(); fwErr == nil {
		ticketCache.RegisterAuthenticator(fwAuth)
	}
	xdAuth, xdErr := platform.NewXindongAuthenticator()
	if xdErr == nil {
		ticketCache.RegisterAuthenticator(xdAuth)
	}

	listenPort := cfg.Server.Port
	if e.opts.ListenPort != nil {
		listenPort = *e.opts.ListenPort
	}
	webServer := web.NewServer(bindHost, listenPort, sessionMgr, logBuf, e.opts.Version)
	webServer.SetNodeName(nodeName)
	webServer.SetAPIToken(apiToken)
	webServer.SetAllowedOrigins(cfg.Server.AllowedOrigins)
	sessionMgr.SetDictionary(dictRepo)
	webServer.SetRoleController(sessionMgr)
	webServer.SetBagController(NewBagController(sessionMgr, dictRepo))
	webServer.SetJewelController(NewJewelController(sessionMgr))
	detailCtrl := NewRoleDetailControllerWithCache(sessionMgr, dictRepo, paths.RuntimeFile(roleInspectorCacheFileName(nodeName)), DefaultRoleInspectorCacheTTL)
	sessionMgr.SetDetailHealthLookup(detailCtrl.CachedMainRoleHealth)
	webServer.SetRoleInspector(detailCtrl)
	webServer.SetShopCatalog(NewShopCatalog(dictRepo))
	webServer.SetStrategyCatalog(NewStrategyCatalog(dictRepo))

	cfgCtrl := NewConfigController(cfg, cfgPath, nodeName, ticketCache, xdAuth, sessionMgr)
	webServer.SetConfigController(cfgCtrl)
	webServer.SetXindongLoginController(cfgCtrl)

	runCtx, runCancel := context.WithCancel(parentCtx)
	cfgCtrl.BindRuntime(runCtx, &e.bgWg)

	// 阶段一：纯内存构建启动计划，并挂载 0 元宝红线持久化审计回调
	plans := BuildRolePlans(cfg, qaEngine, dictRepo)
	ingotAudit := webServer.IngotAudit()
	ingotAuditPath := paths.RuntimeFile(ingotAuditFileName(nodeName))
	if err := ingotAudit.EnablePersistence(ingotAuditPath); err != nil {
		slog.Warn("加载元宝红线审计持久化流水失败，将以空状态继续记录", "path", ingotAuditPath, "error", err)
	}
	for _, p := range plans {
		p.Cfg.OnIngotChange = func(roleID string, before, after int64) {
			ingotAudit.Record(roleID, before, after)
		}
		p.Cfg.OnIngotSync = func(roleID string, ingots int64) {
			ingotAudit.ObserveBalance(roleID, ingots)
		}
	}
	slog.Info("已生成多区服启动计划", "role_count", len(plans))

	// 阶段二：串行换票
	FetchAllCredentials(runCtx, plans, cfg.Scheduler.Startup, ticketCache, xdAuth, cfgCtrl.AccountCredentials)

	// 阶段三：装配会话与独立调度器
	routineMgr := NewRoutineManager(BuildRoutineEnabledMap(cfg.Scheduler))
	routineMgr.SetConfigPath(cfgPath)
	webServer.SetRoutineProvider(routineMgr)
	webServer.SetRoutineTrigger(routineMgr)
	webServer.SetAnniversarySignInController(NewAnniversarySignInController(sessionMgr, dictRepo, routineMgr))
	webServer.SetThreeWorldController(NewThreeWorldController(sessionMgr, routineMgr))
	webServer.SetDevilExpeditionController(NewDevilExpeditionController(sessionMgr, dictRepo))

	startable := RegisterPlans(plans, sessionMgr, dispatcher, routineMgr)
	routineMgr.SetInitialConfig(cfg)
	cfgCtrl.SetOnConfigSaved(func(nextCfg *config.Config) {
		routineMgr.ReloadConfig(nextCfg, qaEngine, dictRepo)
	})

	e.mu.Lock()
	e.runCtx = runCtx
	e.runCancel = runCancel
	e.cfg = cfg
	e.configPath = cfgPath
	e.nodeName = nodeName
	e.logBuf = logBuf
	e.multiH = multiH
	e.logCloser = logCloser
	e.dictRepo = dictRepo
	e.qaEngine = qaEngine
	e.sessions = sessionMgr
	e.dispatcher = dispatcher
	e.routineStateStore = routineStateStore
	e.routineMgr = routineMgr
	e.cfgCtrl = cfgCtrl
	e.webServer = webServer
	e.mu.Unlock()

	// 先完成登录与登录后置任务，再启动调度器
	StartPlans(runCtx, startable)
	dispatcher.StartAll(runCtx)

	cronTimesByRole := make(map[string][]string, len(plans))
	for _, p := range plans {
		cronTimesByRole[p.RoleID] = p.Eff.CronTimes
	}
	e.bgWg.Add(1)
	go func() {
		defer e.bgWg.Done()
		RunCronTicker(runCtx, dispatcher, cronTimesByRole)
	}()

	if err := webServer.Start(runCtx); err != nil {
		_ = e.Stop(context.Background())
		return fmt.Errorf("启动 Web 控制台失败: %w", err)
	}

	return nil
}

// Stop 优雅关闭控制面、调度器、所有角色会话及本地资源（幂等）。
func (e *Engine) Stop(ctx context.Context) error {
	e.mu.Lock()
	if !e.started || e.stopped {
		e.mu.Unlock()
		return nil
	}
	e.stopped = true
	runCancel := e.runCancel
	webServer := e.webServer
	dispatcher := e.dispatcher
	routineStateStore := e.routineStateStore
	sessions := e.sessions
	dictRepo := e.dictRepo
	logCloser := e.logCloser
	e.mu.Unlock()

	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}

	if runCancel != nil {
		runCancel()
	}
	if webServer != nil {
		if audit := webServer.IngotAudit(); audit != nil {
			if err := audit.Flush(); err != nil {
				slog.Warn("保存元宝红线审计流水失败", "error", err)
			}
		}
		_ = webServer.Shutdown(ctx)
	}
	if dispatcher != nil {
		dispatcher.StopAll()
	}
	if routineStateStore != nil {
		if err := routineStateStore.Close(); err != nil {
			slog.Warn("保存玩法当日运行状态失败", "error", err)
		}
	}
	if sessions != nil {
		sessions.CloseAll()
	}
	e.bgWg.Wait()

	if dictRepo != nil {
		_ = dictRepo.Close()
	}

	slog.Info("神仙道助手已安全退出")
	if logCloser != nil {
		_ = logCloser.Close()
	}
	return nil
}

// Addr 返回本地 HTTP 控制面实际监听地址（例如 127.0.0.1:8080）。
func (e *Engine) Addr() string {
	e.mu.RLock()
	ws := e.webServer
	e.mu.RUnlock()
	if ws == nil {
		return ""
	}
	return ws.Addr()
}

// WebServer 返回内部 HTTP 控制面服务实例。
func (e *Engine) WebServer() *web.Server {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.webServer
}

// NotifyNetworkChanged 通知所有活跃角色会话底层网络环境已切换（macOS 唤醒 / Android 切网）。
func (e *Engine) NotifyNetworkChanged() {
	e.mu.RLock()
	sm := e.sessions
	e.mu.RUnlock()
	if sm != nil {
		sm.NotifyNetworkChanged()
	}
}

// UpdateAccountCookie 热更新指定账号的心动 Cookie。
func (e *Engine) UpdateAccountCookie(accountIndex int, cookie string) error {
	e.mu.RLock()
	cc := e.cfgCtrl
	e.mu.RUnlock()
	if cc == nil {
		return fmt.Errorf("engine not started")
	}
	return cc.UpdateAccountCookie(accountIndex, cookie)
}

// TriggerRoutine 手动单次触发指定角色上的玩法。
func (e *Engine) TriggerRoutine(roleID, id string) error {
	e.mu.RLock()
	rm := e.routineMgr
	e.mu.RUnlock()
	if rm == nil {
		return fmt.Errorf("engine not started")
	}
	return rm.TriggerRoutine(roleID, id)
}

// ReconnectRole 主动触发指定角色重连。
func (e *Engine) ReconnectRole(roleID string) error {
	e.mu.RLock()
	sm := e.sessions
	e.mu.RUnlock()
	if sm == nil {
		return fmt.Errorf("engine not started")
	}
	return sm.ReconnectRole(roleID)
}

// PauseRole 主动停止指定角色挂机并断开游戏连接。
func (e *Engine) PauseRole(roleID string) error {
	e.mu.RLock()
	sm := e.sessions
	e.mu.RUnlock()
	if sm == nil {
		return fmt.Errorf("engine not started")
	}
	return sm.PauseRole(roleID)
}

// ResumeRole 恢复指定角色挂机并重新上线。
func (e *Engine) ResumeRole(roleID string) error {
	e.mu.RLock()
	sm := e.sessions
	e.mu.RUnlock()
	if sm == nil {
		return fmt.Errorf("engine not started")
	}
	return sm.ResumeRole(roleID)
}

// PauseAllRoles 停止本节点全部角色挂机。
func (e *Engine) PauseAllRoles() int {
	e.mu.RLock()
	sm := e.sessions
	e.mu.RUnlock()
	if sm == nil {
		return 0
	}
	return sm.PauseAllRoles()
}

// ResumeAllRoles 恢复本节点全部已暂停角色的挂机。
func (e *Engine) ResumeAllRoles() int {
	e.mu.RLock()
	sm := e.sessions
	e.mu.RUnlock()
	if sm == nil {
		return 0
	}
	return sm.ResumeAllRoles()
}

func deriveNodeName(explicit, configPath string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if configPath != "" {
		base := filepath.Base(configPath)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if stem != "" {
			return stem
		}
	}
	return "sxd-local"
}
