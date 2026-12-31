package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed static
var staticFS embed.FS

// StaticFS 返回去除了 static/ 前缀的嵌入式前端 SPA 静态文件系统，供 Web 控制台与桌面端壳层共享。
func StaticFS() (fs.FS, error) {
	return fs.Sub(staticFS, "static")
}

// ConnectionHealth 角色连接的运行时健康度观测指标。
type ConnectionHealth struct {
	ConnGeneration        uint64 `json:"conn_generation"`
	ConnAgeSec            int64  `json:"conn_age_sec"`
	LastRxAgeSec          int64  `json:"last_rx_age_sec"`
	PassiveDisconnects    uint64 `json:"passive_disconnects"`
	IntentionalReconnects uint64 `json:"intentional_reconnects"`
	HandshakeFailures     uint64 `json:"handshake_failures"`
	StaleProbeTriggers    uint64 `json:"stale_probe_triggers"`
	CrossSessionActive    bool   `json:"cross_session_active"`
	PlayerStateSynced     bool   `json:"player_state_synced"`
	ContextSwitches       int    `json:"context_switches"`
	ControlPlaneCalls     int    `json:"control_plane_calls"`
	QuarantinedRoutines   int    `json:"quarantined_routines"`
	LastDisconnectReason  string `json:"last_disconnect_reason,omitempty"`
}

// RoutineHealth 单个例程在共享会话上的健康度与隔离状态。
type RoutineHealth struct {
	RoutineID        string `json:"routine_id"`
	SilentDrops      int    `json:"silent_drops"`
	ContextResets    int    `json:"context_resets"`
	ControlCalls     int    `json:"control_calls"`
	LastSilentDrop   string `json:"last_silent_drop,omitempty"`
	QuarantinedUntil string `json:"quarantined_until,omitempty"`
	QuarantineReason string `json:"quarantine_reason,omitempty"`
}

// RoleAssets 角色核心实时资产快照（供多节点聚合仪表盘展示）。
type RoleAssets struct {
	PlayerID        int32  `json:"player_id,omitempty"`
	Level           int    `json:"level"`
	VIP             int    `json:"vip"`
	Coins           int64  `json:"coins"`
	Ingots          int64  `json:"ingots"`
	Health          int64  `json:"health,omitempty"`
	MaxHealth       int64  `json:"max_health,omitempty"`
	DetailHealth    int64  `json:"detail_health,omitempty"`
	CombatPower     int64  `json:"combat_power,omitempty"`
	Stamina         int    `json:"stamina"`
	MaxStamina      int    `json:"max_stamina"`
	ExtraStamina    int    `json:"extra_stamina,omitempty"`
	Experience      int64  `json:"experience"`
	MaxExperience   int64  `json:"max_experience"`
	BagCapacity     int    `json:"bag_capacity,omitempty"`
	BagUsed         int    `json:"bag_used,omitempty"`
	BagTotal        int    `json:"bag_total,omitempty"`
	TownID          int    `json:"town_id"`
	TownMapID       int    `json:"town_map_id,omitempty"`
	TownName        string `json:"town_name,omitempty"`
	StateSource     int64  `json:"state_source,omitempty"`
	IsPracticing    bool   `json:"is_practicing,omitempty"`
	IngotDeltaToday int64  `json:"ingot_delta_today"`
}

// RoleInfo 角色状态展示结构体。
type RoleInfo struct {
	RoleID        string            `json:"role_id"`
	RoleName      string            `json:"role_name"`
	CharacterName string            `json:"character_name,omitempty"`
	ServerID      string            `json:"server_id"`
	Platform      string            `json:"platform,omitempty"`
	AccountIndex  int               `json:"account_index"`
	State         string            `json:"state"`
	Assets        *RoleAssets       `json:"assets,omitempty"`
	Health        *ConnectionHealth `json:"health,omitempty"`
	RoutineHealth []RoutineHealth   `json:"routine_health,omitempty"`
}

// RoleProvider 角色信息提供器接口。
type RoleProvider interface {
	ListRoles() []RoleInfo
}

// RoleController 角色控制接口（主动重连、停止/恢复挂机等写操作）。
type RoleController interface {
	ReconnectRole(roleID string) error
	PauseRole(roleID string) error
	ResumeRole(roleID string) error
	PauseAllRoles() int
	ResumeAllRoles() int
}

// RoutineProgressItem 表示单条结构化执行明细（如单个副本扫荡、主线任务节点或商店商品）。
type RoutineProgressItem struct {
	Key    string `json:"key,omitempty"`
	Label  string `json:"label"`
	Status string `json:"status"` // done | pending | running | skipped | blocked | failed
	Detail string `json:"detail,omitempty"`
}

// RoutineProgressInfo 表示玩法实时或最近一次执行进度摘要与明细。
type RoutineProgressInfo struct {
	StatusHint string                `json:"status_hint,omitempty"`
	Summary    string                `json:"summary"`
	Items      []RoutineProgressItem `json:"items,omitempty"`
	UpdatedAt  string                `json:"updated_at,omitempty"`
}

// RoleRoutineStatus 单个角色下某个玩法的运行状态 (多区服控制台展示用)。
type RoleRoutineStatus struct {
	RoleID         string               `json:"role_id"`
	ServerID       string               `json:"server_id"`
	Enabled        bool                 `json:"enabled"`
	State          string               `json:"state"`  // 兼容旧字段: "Active", "Cooling", "Disabled"
	Status         string               `json:"status"` // 标准运行态: running | not_open | ended | completed | waiting_resource | waiting_next | cooling | queued | quarantined | disabled
	Reason         string               `json:"reason,omitempty"`
	Running        bool                 `json:"running,omitempty"`
	LastRunAt      string               `json:"last_run_at,omitempty"`
	LastDurationMs int64                `json:"last_duration_ms,omitempty"`
	NextRunAt      string               `json:"next_run_at,omitempty"`
	CoolingUntil   string               `json:"cooling_until,omitempty"`
	RunCount       int                  `json:"run_count,omitempty"`
	Progress       *RoutineProgressInfo `json:"progress,omitempty"`
}

// RoutineStatus 玩法运行与配置状态。
type RoutineStatus struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	Domain         string               `json:"domain"`
	Category       string               `json:"category,omitempty"`
	Cadence        string               `json:"cadence,omitempty"`
	WindowHint     string               `json:"window_hint,omitempty"`
	Schedule       string               `json:"schedule"`
	Description    string               `json:"description"`
	Enabled        bool                 `json:"enabled"`
	State          string               `json:"state"`  // 兼容旧字段: "Active", "Cooling", "Disabled"
	Status         string               `json:"status"` // 标准运行态: running | not_open | ended | completed | waiting_resource | waiting_next | cooling | queued | quarantined | disabled
	Reason         string               `json:"reason,omitempty"`
	Running        bool                 `json:"running,omitempty"`
	LastRunAt      string               `json:"last_run_at,omitempty"`
	LastDurationMs int64                `json:"last_duration_ms,omitempty"`
	NextRunAt      string               `json:"next_run_at,omitempty"`
	CoolingUntil   string               `json:"cooling_until,omitempty"`
	RunCount       int                  `json:"run_count,omitempty"`
	Progress       *RoutineProgressInfo `json:"progress,omitempty"`
	Roles          []RoleRoutineStatus  `json:"roles,omitempty"`
}

// RoutineProvider 玩法管理器接口。
type RoutineProvider interface {
	ListRoutines(roleID string) []RoutineStatus
	ToggleRoutine(roleID, id string, enabled bool) error
	ApplyPreset(roleID, preset string) error
}

// RoutineTrigger 手动单次触发玩法与持久化开关的可选扩展接口。
type RoutineTrigger interface {
	TriggerRoutine(roleID, id string) error
}

// RoutinePersister 可选的玩法开关持久化接口。
type RoutinePersister interface {
	ToggleRoutineWithPersist(roleID, id string, enabled, persist bool) error
}

// ShopItemInfo 供 UI 商店选择器展示的道缘/VIP 商店商品元数据。
type ShopItemInfo struct {
	ID                int32  `json:"id"`
	ItemID            int32  `json:"item_id"`
	Name              string `json:"name"`
	Sign              string `json:"sign,omitempty"`
	Tab               string `json:"tab"`
	NeedVIP           int32  `json:"need_vip"`
	ItemCount         int32  `json:"item_count"`
	ItemNum           int32  `json:"item_num"`
	IsMaxLimit        bool   `json:"is_max_limit"`
	CoinPrice         int32  `json:"coin_price"`
	DaoYuanPrice      int32  `json:"daoyuan_price"`
	YellowJadePrice   int32  `json:"yellow_jade_price,omitempty"`
	HonorPrice        int32  `json:"honor_price,omitempty"`
	SixvsixScorePrice int32  `json:"sixvsix_score_price,omitempty"`
	Price             int32  `json:"price,omitempty"`
	PriceUnit         string `json:"price_unit,omitempty"`
	IngotPrice        int32  `json:"ingot_price"`
	IngotOnly         bool   `json:"ingot_only"`
	Currency          string `json:"currency"` // "coin"/"daoyuan"/"yellow_jade"/"honor"/"sixvsix_score"/"sheng_hun"/"abyss_score"/"dragon_coin"/"shanhai_stone"/"arena_exploit"/"union_contribute"/"ingot"/"free"
}

// ShopCatalogProvider 商店目录查询接口。
type ShopCatalogProvider interface {
	SearchShopItems(query string) ([]ShopItemInfo, error)
}

// TreasureHouseAwardMeta 天帝宝库自选大奖字典条目（供前端展示名称与分档选择）。
type TreasureHouseAwardMeta struct {
	ID          int    `json:"id"`
	ItemID      int    `json:"item_id"`
	Name        string `json:"name"`
	ItemNum     int    `json:"item_num"`
	Quality     int    `json:"quality"` // 1=一档珍品, 2=二档上品, 3=三档凡品
	AwardType   int    `json:"award_type"`
	Sort        int    `json:"sort"`
	Description string `json:"description,omitempty"`
}

// MasterPracticeJobMeta 宗师修行可选职业元数据。
type MasterPracticeJobMeta struct {
	JobID int32  `json:"job_id"`
	Name  string `json:"name"`
}

// RoutineStrategyCatalog 第一梯队核心玩法可视化配置所需的静态字典目录。
type RoutineStrategyCatalog struct {
	TreasureHouseAwards []TreasureHouseAwardMeta `json:"treasure_house_awards"`
	MasterPracticeJobs  []MasterPracticeJobMeta  `json:"master_practice_jobs"`
}

// StrategyCatalogProvider 玩法策略静态字典查询接口。
type StrategyCatalogProvider interface {
	GetStrategyCatalog() (RoutineStrategyCatalog, error)
}

// SanitizedAccount 脱敏后的账号视图（永不暴露明文密码与完整 Cookie）。
type SanitizedAccount struct {
	Index       int      `json:"index"`
	Platform    string   `json:"platform"`
	LoginMethod string   `json:"login_method"` // "password" | "qq" | "cookie"
	Username    string   `json:"username"`
	HasCookie   bool     `json:"has_cookie"`
	CookieHint  string   `json:"cookie_hint,omitempty"`
	Roles       []string `json:"roles"`
}

// SanitizedConfig 脱敏后的节点配置快照。
type SanitizedConfig struct {
	ConfigPath string             `json:"config_path,omitempty"`
	NodeName   string             `json:"node_name"`
	Host       string             `json:"host"`
	Port       int                `json:"port"`
	Accounts   []SanitizedAccount `json:"accounts"`
	RawYAML    string             `json:"raw_yaml,omitempty"`
}

// ConfigController 控制面配置管理与心动 Cookie 热更新接口。
type ConfigController interface {
	GetSanitizedConfig() (*SanitizedConfig, error)
	ValidateRawYAML(raw string) error
	SaveRawYAML(raw string) error
	UpdateAccountCookie(accountIndex int, cookie string) error
}

// XindongCaptchaChallenge 心动图形验证码挑战数据。
type XindongCaptchaChallenge struct {
	SessionID    string `json:"session_id"`
	ImageDataURL string `json:"image_data_url"`
}

// XindongLoginController 心动通行证原生纯 Go 交互登录接口（拉取官方验证码 + 提交换取 Cookie 并热更新）。
// XindongQQQRChallenge 心动 QQ 互联扫码挑战。
type XindongQQQRChallenge struct {
	SessionID      string `json:"session_id"`
	QRImageDataURL string `json:"qr_image_data_url"`
	ExpiresInSec   int    `json:"expires_in_sec"`
}

// XindongQQQRPollResponse 心动 QQ 互联扫码状态轮询结果。
type XindongQQQRPollResponse struct {
	Status       string `json:"status"` // waiting | scanned | success | expired | rejected
	Message      string `json:"message"`
	QQNickname   string `json:"qq_nickname,omitempty"`
	AccountIndex int    `json:"account_index"`
}

type XindongLoginController interface {
	StartXindongCaptcha(ctx context.Context) (*XindongCaptchaChallenge, error)
	CompleteXindongLogin(ctx context.Context, accountIndex int, sessionID, username, password, captcha string) error
}

// XindongQQLoginController 心动 QQ 互联扫码登录控制器接口（可选扩展接口）。
type XindongQQLoginController interface {
	StartXindongQQQR(ctx context.Context) (*XindongQQQRChallenge, error)
	PollXindongQQQR(ctx context.Context, accountIndex int, sessionID string) (*XindongQQQRPollResponse, error)
}

// Server Web 控制台与 /api/v1 控制面服务。
type Server struct {
	host           string
	port           int
	nodeName       string
	apiToken       string
	allowedOrigins []string
	startedAt      time.Time
	version        string

	roleProvider     RoleProvider
	roleController   RoleController
	routineProvider  RoutineProvider
	routineTrigger   RoutineTrigger
	shopCatalog      ShopCatalogProvider
	strategyCatalog  StrategyCatalogProvider
	configController ConfigController
	xindongLogin     XindongLoginController
	bagController    BagController
	jewelController  JewelController
	roleInspector    RoleInspector
	anniversaryCtrl  AnniversarySignInController
	threeWorldCtrl      ThreeWorldController
	devilExpeditionCtrl DevilExpeditionController
	logBuffer        *LogBuffer
	eventBroker      *EventBroker
	ingotAudit       *IngotAuditLog

	server   *http.Server
	listener net.Listener
	mu       sync.RWMutex
	addr     string
}

// NewServer 创建新的 Web 控制台与控制面服务实例。
func NewServer(
	host string,
	port int,
	roleProvider RoleProvider,
	logBuffer *LogBuffer,
	version string,
) *Server {
	if host == "" {
		host = "127.0.0.1"
	}
	if logBuffer == nil {
		logBuffer = NewLogBuffer(500)
	}
	if version == "" {
		version = "dev"
	}

	broker := NewEventBroker()
	audit := NewIngotAuditLog(defaultIngotAuditMaxRecords, broker)
	logBuffer.SetOnAppend(func(entry LogEntry) {
		broker.Publish("log", entry.RoleID, entry)
	})

	return &Server{
		host:         host,
		port:         port,
		nodeName:     "sxd-node",
		startedAt:    time.Now(),
		roleProvider: roleProvider,
		logBuffer:    logBuffer,
		eventBroker:  broker,
		ingotAudit:   audit,
		version:      version,
	}
}

// Addr 返回服务器绑定的实际网络监听地址。
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.addr
}

// EventBroker 返回当前服务绑定的实时事件总线。
func (s *Server) EventBroker() *EventBroker {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.eventBroker
}

// IngotAudit 返回当前服务绑定的元宝红线审计记录器。
func (s *Server) IngotAudit() *IngotAuditLog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ingotAudit
}

// SetNodeName 设置节点展示名称。
func (s *Server) SetNodeName(name string) {
	if strings.TrimSpace(name) == "" {
		return
	}
	s.mu.Lock()
	s.nodeName = strings.TrimSpace(name)
	s.mu.Unlock()
}

// SetAPIToken 设置控制面鉴权令牌。
func (s *Server) SetAPIToken(token string) {
	s.mu.Lock()
	s.apiToken = strings.TrimSpace(token)
	s.mu.Unlock()
}

// SetAllowedOrigins 设置 CORS 允许来源列表。
func (s *Server) SetAllowedOrigins(origins []string) {
	s.mu.Lock()
	s.allowedOrigins = append([]string(nil), origins...)
	s.mu.Unlock()
}

// SetRoutineProvider 动态注入玩法管理器。
func (s *Server) SetRoutineProvider(p RoutineProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routineProvider = p
}

// SetRoleController 动态注入角色控制器（重连等）。
func (s *Server) SetRoleController(c RoleController) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roleController = c
}

// SetRoutineTrigger 动态注入单玩法手动触发器。
func (s *Server) SetRoutineTrigger(t RoutineTrigger) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routineTrigger = t
}

// SetShopCatalog 动态注入商店商品字典提供器。
func (s *Server) SetShopCatalog(p ShopCatalogProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shopCatalog = p
}

// SetStrategyCatalog 动态注入核心玩法策略字典提供器（天帝宝库奖池、宗师修行职业等）。
func (s *Server) SetStrategyCatalog(p StrategyCatalogProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.strategyCatalog = p
}

// SetConfigController 动态注入配置与心动 Cookie 控制器。
func (s *Server) SetConfigController(c ConfigController) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configController = c
}

// SetXindongLoginController 动态注入心动原生交互式登录控制器。
func (s *Server) SetXindongLoginController(c XindongLoginController) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.xindongLogin = c
}

// Start 启动 Web 控制台与 /api/v1 控制面 HTTP 监听。
func (s *Server) Start(ctx context.Context) error {
	if err := s.validateBindSecurity(); err != nil {
		return err
	}

	mux := http.NewServeMux()

	// 1. 挂载静态前端资源
	subFS, err := fs.Sub(staticFS, "static")
	if err != nil {
		return fmt.Errorf("web: failed to load embedded static fs: %w", err)
	}
	fileServer := http.FileServer(http.FS(subFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
		} else if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, r)
	})

	// 2. 兼容保留旧版 /api/* 路由
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/roles", s.handleRoles)
	mux.HandleFunc("/api/logs", s.handleLogs)
	mux.HandleFunc("/api/routines", s.handleRoutines)

	// 3. 挂载新版 /api/v1/* 控制面路由
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/snapshot", s.handleSnapshot)
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)
	mux.HandleFunc("GET /api/v1/roles", s.handleRoles)
	mux.HandleFunc("POST /api/v1/roles/pause-all", s.handleRolesPauseAll)
	mux.HandleFunc("POST /api/v1/roles/resume-all", s.handleRolesResumeAll)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/reconnect", s.handleRoleReconnect)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/pause", s.handleRolePause)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/resume", s.handleRoleResume)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/refresh", s.handleRoleRefresh)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/bag", s.handleRoleBagGet)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/use", s.handleRoleBagUse)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/open-all-gifts", s.handleRoleBagOpenAllGifts)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/sell", s.handleRoleBagSell)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/jewel", s.handleRoleJewelGet)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/jewel/make", s.handleRoleJewelMake)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/detail", s.handleRoleDetailGet)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/detail/snapshots", s.handleRoleDetailSnapshotsList)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/detail/snapshots", s.handleRoleDetailSnapshotCreate)
	mux.HandleFunc("DELETE /api/v1/roles/{roleID}/detail/snapshots/{snapshotID}", s.handleRoleDetailSnapshotDelete)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/resources", s.handleRoleResourcesGet)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/cultivation", s.handleRoleCultivationGet)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/team-systems", s.handleRoleTeamSystemsGet)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/anniversary-signin", s.handleRoleAnniversarySignInGet)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/anniversary-signin/choose-scrap", s.handleRoleAnniversarySignInChooseScrap)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/anniversary-signin/choose-awards", s.handleRoleAnniversarySignInChooseAwards)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/three-world", s.handleRoleThreeWorldGet)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/three-world/auto-practice", s.handleRoleThreeWorldSetAutoPractice)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/devil-expedition", s.handleRoleDevilExpeditionGet)
	mux.HandleFunc("GET /api/v1/routines", s.handleRoutines)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/routines/{id}/toggle", s.handleRoutineToggleV1)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/routines/{id}/trigger", s.handleRoutineTriggerV1)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/routines/preset", s.handleRoutinePresetV1)
	mux.HandleFunc("GET /api/v1/dict/shop-items", s.handleShopItems)
	mux.HandleFunc("GET /api/v1/dict/strategy-catalog", s.handleStrategyCatalog)
	mux.HandleFunc("GET /api/v1/config", s.handleConfigGet)
	mux.HandleFunc("PUT /api/v1/config", s.handleConfigPut)
	mux.HandleFunc("POST /api/v1/config/validate", s.handleConfigValidate)
	mux.HandleFunc("POST /api/v1/accounts/{index}/cookie", s.handleAccountCookie)
	mux.HandleFunc("POST /api/v1/auth/xindong/captcha", s.handleXindongCaptcha)
	mux.HandleFunc("POST /api/v1/auth/xindong/login", s.handleXindongLogin)
	mux.HandleFunc("POST /api/v1/auth/xindong/qq/start", s.handleXindongQQStart)
	mux.HandleFunc("POST /api/v1/auth/xindong/qq/poll", s.handleXindongQQPoll)
	mux.HandleFunc("GET /api/v1/logs", s.handleLogs)
	mux.HandleFunc("GET /api/v1/audit/ingots", s.handleIngotAudit)

	listenAddr := fmt.Sprintf("%s:%d", s.host, s.port)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("web: failed to listen on %s: %w", listenAddr, err)
	}

	s.mu.Lock()
	s.listener = ln
	s.addr = ln.Addr().String()
	s.server = &http.Server{
		Handler:      s.withMiddleware(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}
	authEnabled := s.apiToken != ""
	nodeName := s.nodeName
	s.mu.Unlock()

	slog.Info("Web 控制台与控制面 API 已启动",
		"url", fmt.Sprintf("http://%s", s.addr),
		"node_name", nodeName,
		"auth_required", authEnabled,
	)

	go func() {
		if err := s.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Web 控制台服务异常", "error", err)
		}
	}()

	return nil
}

// Shutdown 优雅关闭 Web 控制台 HTTP 服务。
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	srv := s.server
	s.mu.Unlock()

	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func (s *Server) buildRolesLocked(rp RoleProvider, audit *IngotAuditLog) []RoleInfo {
	var roles []RoleInfo
	if rp != nil {
		roles = rp.ListRoles()
	}
	if roles == nil {
		roles = []RoleInfo{}
	}
	if audit != nil {
		for i := range roles {
			if roles[i].Assets != nil {
				roles[i].Assets.IngotDeltaToday = audit.TodayDelta(roles[i].RoleID)
			}
		}
	}
	return roles
}

func (s *Server) buildHealthPayload(roles []RoleInfo, nodeName, version string, authReq bool, started time.Time, audit *IngotAuditLog) map[string]any {
	total := len(roles)
	online, paused := 0, 0
	for _, role := range roles {
		if strings.EqualFold(role.State, "Active") {
			online++
		} else if strings.EqualFold(role.State, "Paused") {
			paused++
		}
	}
	alerts := 0
	if audit != nil {
		alerts = audit.AlertCount()
	}
	return map[string]any{
		"status":            "ok",
		"version":           version,
		"node_name":         nodeName,
		"started_at":        started.Format(time.RFC3339),
		"uptime_sec":        int64(time.Since(started).Seconds()),
		"time":              time.Now().Format(time.RFC3339),
		"roles_total":       total,
		"roles_online":      online,
		"roles_paused":      paused,
		"ingot_alert_count": alerts,
		"auth_required":     authReq,
	}
}

func (s *Server) buildIngotAuditPayload(audit *IngotAuditLog) IngotAuditSummary {
	if audit == nil {
		return IngotAuditSummary{
			TodayDate:  time.Now().Format("2006-01-02"),
			TodayDelta: map[string]int64{},
			Records:    []IngotRecord{},
		}
	}
	return audit.Summary()
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	nodeName := s.nodeName
	authReq := s.apiToken != ""
	rp := s.roleProvider
	audit := s.ingotAudit
	started := s.startedAt
	version := s.version
	s.mu.RUnlock()

	roles := s.buildRolesLocked(rp, nil)
	writeJSON(w, http.StatusOK, s.buildHealthPayload(roles, nodeName, version, authReq, started, audit))
}

// handleSnapshot 将 health + roles (+ 可选 ingot_audit) 合并为单次 HTTP 往返，
// 降低前台轮询期间的网络请求次数与无线电唤醒频次。
func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	nodeName := s.nodeName
	authReq := s.apiToken != ""
	rp := s.roleProvider
	audit := s.ingotAudit
	started := s.startedAt
	version := s.version
	s.mu.RUnlock()

	roles := s.buildRolesLocked(rp, audit)
	payload := map[string]any{
		"health": s.buildHealthPayload(roles, nodeName, version, authReq, started, audit),
		"roles":  roles,
	}
	inc := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("include_audit")))
	if inc == "1" || inc == "true" {
		payload["ingot_audit"] = s.buildIngotAuditPayload(audit)
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleRoles(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	rp := s.roleProvider
	audit := s.ingotAudit
	s.mu.RUnlock()

	writeJSON(w, http.StatusOK, s.buildRolesLocked(rp, audit))
}

func (s *Server) handleRoleReconnect(w http.ResponseWriter, r *http.Request) {
	roleID := r.PathValue("roleID")
	s.mu.RLock()
	rc := s.roleController
	broker := s.eventBroker
	s.mu.RUnlock()

	if rc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role controller unavailable"})
		return
	}
	if err := rc.ReconnectRole(roleID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("role_reconnect", roleID, map[string]string{"role_id": roleID})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role_id": roleID})
}

func (s *Server) handleRolePause(w http.ResponseWriter, r *http.Request) {
	roleID := r.PathValue("roleID")
	s.mu.RLock()
	rc := s.roleController
	broker := s.eventBroker
	s.mu.RUnlock()

	if rc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role controller unavailable"})
		return
	}
	if err := rc.PauseRole(roleID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("role_paused", roleID, map[string]string{"role_id": roleID})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role_id": roleID, "state": "Paused"})
}

func (s *Server) handleRoleResume(w http.ResponseWriter, r *http.Request) {
	roleID := r.PathValue("roleID")
	s.mu.RLock()
	rc := s.roleController
	broker := s.eventBroker
	s.mu.RUnlock()

	if rc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role controller unavailable"})
		return
	}
	if err := rc.ResumeRole(roleID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("role_resumed", roleID, map[string]string{"role_id": roleID})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role_id": roleID, "state": "Reconnecting"})
}

func (s *Server) handleRolesPauseAll(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	rc := s.roleController
	broker := s.eventBroker
	s.mu.RUnlock()

	if rc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role controller unavailable"})
		return
	}
	count := rc.PauseAllRoles()
	if broker != nil {
		broker.Publish("role_paused", "", map[string]any{"scope": "all", "count": count})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "count": count})
}

func (s *Server) handleRolesResumeAll(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	rc := s.roleController
	broker := s.eventBroker
	s.mu.RUnlock()

	if rc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role controller unavailable"})
		return
	}
	count := rc.ResumeAllRoles()
	if broker != nil {
		broker.Publish("role_resumed", "", map[string]any{"scope": "all", "count": count})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "count": count})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	roleID := q.Get("role")
	level := q.Get("level")
	search := q.Get("q")
	limit := 0
	if rawLim := q.Get("limit"); rawLim != "" {
		if n, err := strconv.Atoi(rawLim); err == nil && n > 0 {
			limit = n
		}
	}
	if roleID == "" && level == "" && search == "" && limit == 0 {
		writeJSON(w, http.StatusOK, s.logBuffer.GetLogs())
		return
	}
	writeJSON(w, http.StatusOK, s.logBuffer.QueryLogs(roleID, level, search, limit))
}

func (s *Server) handleIngotAudit(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	audit := s.ingotAudit
	s.mu.RUnlock()

	writeJSONWithETag(w, r, s.buildIngotAuditPayload(audit))
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}

	// 长连接 SSE 必须清除单次写超时，防止 http.Server.WriteTimeout 在 15 秒后断开流。
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	s.mu.RLock()
	broker := s.eventBroker
	nodeName := s.nodeName
	version := s.version
	s.mu.RUnlock()

	ch, unsub := broker.Subscribe(128)
	defer unsub()

	hello, _ := json.Marshal(Event{
		Type: "hello",
		Time: time.Now().Format(time.RFC3339),
		Data: map[string]string{"node_name": nodeName, "version": version},
	})
	_, _ = fmt.Fprintf(w, "event: hello\ndata: %s\n\n", hello)
	flusher.Flush()

	// 省电优化：非日志页签客户端可传 ?logs=0，服务端跳过逐条 log 帧推送，
	// 但仍实时推送 ingot_alert / routine_update / role_paused / config_saved 等控制面状态事件。
	logsParam := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("logs")))
	includeLogs := logsParam != "0" && logsParam != "false"

	heartbeat := time.NewTicker(60 * time.Second)
	defer heartbeat.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			if !includeLogs && ev.Type == "log" {
				continue
			}
			payload, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, payload)
			flusher.Flush()
		}
	}
}

func (s *Server) handleRoutines(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	rp := s.routineProvider
	broker := s.eventBroker
	s.mu.RUnlock()

	if rp == nil {
		writeJSON(w, http.StatusOK, []RoutineStatus{})
		return
	}

	if r.Method == http.MethodGet {
		routines := rp.ListRoutines(r.URL.Query().Get("role_id"))
		if routines == nil {
			routines = []RoutineStatus{}
		}
		writeJSONWithETag(w, r, routines)
		return
	}

	if r.Method == http.MethodPost {
		var req struct {
			RoleID  string `json:"role_id"`
			ID      string `json:"id"`
			Enabled *bool  `json:"enabled"`
			Preset  string `json:"preset"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
			return
		}

		if req.Preset != "" {
			if err := rp.ApplyPreset(req.RoleID, req.Preset); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		} else if req.ID != "" && req.Enabled != nil {
			if err := rp.ToggleRoutine(req.RoleID, req.ID, *req.Enabled); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		if broker != nil {
			broker.Publish("routine_update", req.RoleID, req)
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (s *Server) handleRoutineToggleV1(w http.ResponseWriter, r *http.Request) {
	roleID := r.PathValue("roleID")
	if roleID == "_all" {
		roleID = ""
	}
	id := r.PathValue("id")

	var req struct {
		Enabled *bool `json:"enabled"`
		Persist bool  `json:"persist"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload: enabled bool required"})
		return
	}

	s.mu.RLock()
	rp := s.routineProvider
	broker := s.eventBroker
	s.mu.RUnlock()

	if rp == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "routine provider unavailable"})
		return
	}

	var err error
	if persister, ok := rp.(RoutinePersister); ok && req.Persist {
		err = persister.ToggleRoutineWithPersist(roleID, id, *req.Enabled, true)
	} else {
		err = rp.ToggleRoutine(roleID, id, *req.Enabled)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("routine_update", roleID, map[string]any{
			"role_id": roleID, "id": id, "enabled": *req.Enabled, "persist": req.Persist,
		})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRoutineTriggerV1(w http.ResponseWriter, r *http.Request) {
	roleID := r.PathValue("roleID")
	id := r.PathValue("id")

	s.mu.RLock()
	rt := s.routineTrigger
	broker := s.eventBroker
	s.mu.RUnlock()

	if rt == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "routine trigger unavailable"})
		return
	}
	if err := rt.TriggerRoutine(roleID, id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("routine_triggered", roleID, map[string]string{"role_id": roleID, "id": id})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role_id": roleID, "id": id})
}

func (s *Server) handleRoutinePresetV1(w http.ResponseWriter, r *http.Request) {
	roleID := r.PathValue("roleID")
	if roleID == "_all" {
		roleID = ""
	}
	var req struct {
		Preset string `json:"preset"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Preset) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "preset is required"})
		return
	}

	s.mu.RLock()
	rp := s.routineProvider
	broker := s.eventBroker
	s.mu.RUnlock()
	if rp == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "routine provider unavailable"})
		return
	}
	if err := rp.ApplyPreset(roleID, req.Preset); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("routine_update", roleID, map[string]string{"role_id": roleID, "preset": req.Preset})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleShopItems(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	sc := s.shopCatalog
	s.mu.RUnlock()

	if sc == nil {
		writeJSON(w, http.StatusOK, []ShopItemInfo{})
		return
	}
	items, err := sc.SearchShopItems(r.URL.Query().Get("q"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if items == nil {
		items = []ShopItemInfo{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleStrategyCatalog(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	sc := s.strategyCatalog
	s.mu.RUnlock()

	if sc == nil {
		writeJSON(w, http.StatusOK, RoutineStrategyCatalog{
			TreasureHouseAwards: []TreasureHouseAwardMeta{},
			MasterPracticeJobs:  []MasterPracticeJobMeta{},
		})
		return
	}
	cat, err := sc.GetStrategyCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if cat.TreasureHouseAwards == nil {
		cat.TreasureHouseAwards = []TreasureHouseAwardMeta{}
	}
	if cat.MasterPracticeJobs == nil {
		cat.MasterPracticeJobs = []MasterPracticeJobMeta{}
	}
	writeJSON(w, http.StatusOK, cat)
}

func (s *Server) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cc := s.configController
	s.mu.RUnlock()

	if cc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "config controller unavailable"})
		return
	}
	cfg, err := cc.GetSanitizedConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleConfigValidate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		YAML string `json:"yaml"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}

	s.mu.RLock()
	cc := s.configController
	s.mu.RUnlock()
	if cc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "config controller unavailable"})
		return
	}
	if err := cc.ValidateRawYAML(req.YAML); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true})
}

func (s *Server) handleConfigPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		YAML string `json:"yaml"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.YAML) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yaml content is required"})
		return
	}

	s.mu.RLock()
	cc := s.configController
	broker := s.eventBroker
	s.mu.RUnlock()
	if cc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "config controller unavailable"})
		return
	}
	if err := cc.SaveRawYAML(req.YAML); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("config_saved", "", map[string]string{"status": "saved"})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAccountCookie(w http.ResponseWriter, r *http.Request) {
	idxStr := r.PathValue("index")
	idx, err := strconv.Atoi(idxStr)
	if err != nil || idx < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid account index"})
		return
	}

	var req struct {
		Cookie string `json:"cookie"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Cookie) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cookie is required"})
		return
	}

	s.mu.RLock()
	cc := s.configController
	broker := s.eventBroker
	s.mu.RUnlock()
	if cc == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "config controller unavailable"})
		return
	}
	if err := cc.UpdateAccountCookie(idx, strings.TrimSpace(req.Cookie)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("cookie_updated", "", map[string]int{"account_index": idx})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "account_index": idx})
}

func (s *Server) handleXindongCaptcha(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	xl := s.xindongLogin
	s.mu.RUnlock()
	if xl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "xindong login controller unavailable"})
		return
	}
	ch, err := xl.StartXindongCaptcha(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (s *Server) handleXindongLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountIndex int    `json:"account_index"`
		SessionID    string `json:"session_id"`
		Username     string `json:"username"`
		Password     string `json:"password"`
		Captcha      string `json:"captcha"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}
	s.mu.RLock()
	xl := s.xindongLogin
	broker := s.eventBroker
	s.mu.RUnlock()
	if xl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "xindong login controller unavailable"})
		return
	}
	if err := xl.CompleteXindongLogin(r.Context(), req.AccountIndex, req.SessionID, req.Username, req.Password, req.Captcha); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if broker != nil {
		broker.Publish("cookie_updated", "", map[string]int{"account_index": req.AccountIndex})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "account_index": req.AccountIndex})
}

func (s *Server) handleXindongQQStart(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	xl := s.xindongLogin
	s.mu.RUnlock()
	qql, ok := xl.(XindongQQLoginController)
	if !ok || qql == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "xindong qq login controller unavailable"})
		return
	}
	ch, err := qql.StartXindongQQQR(r.Context())
	if err != nil {
		slog.Warn("QQ 扫码初始化失败", "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (s *Server) handleXindongQQPoll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountIndex int    `json:"account_index"`
		SessionID    string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}
	s.mu.RLock()
	xl := s.xindongLogin
	broker := s.eventBroker
	s.mu.RUnlock()
	qql, ok := xl.(XindongQQLoginController)
	if !ok || qql == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "xindong qq login controller unavailable"})
		return
	}
	res, err := qql.PollXindongQQQR(r.Context(), req.AccountIndex, req.SessionID)
	if err != nil {
		slog.Warn("QQ 扫码轮询或授权换取 Cookie 失败", "account_index", req.AccountIndex, "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if res != nil && res.Status == "success" && broker != nil {
		broker.Publish("cookie_updated", "", map[string]int{"account_index": req.AccountIndex})
	}
	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}
