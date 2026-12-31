// Package client 提供特定区服角色的独立 TCP Socket 长连接会话、登录态维护与心跳保活状态机。
//
// @author Ateng
// @since 2026-10-08
package client

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"sxd-pie-ng/internal/protocol"
)

var (
	// ErrSessionClosed 会话已主动关闭
	ErrSessionClosed = errors.New("client: session is closed")
	// ErrNotConnected 当前未处于已连接且激活状态（发包前即确认无可用连接）
	ErrNotConnected = errors.New("client: session is not active")
	// ErrConnectionLost 请求写入阶段或等待回包期间连接中断。
	// 它包装 ErrNotConnected，使上层断线判断（调度器 90 秒短重试、kit.IsAbortErr）
	// 语义保持一致；同时让调用方能区分「发包前未连接（可安全等待重连并重试）」与
	// 「已发包后断链（不可自动重发，防止非幂等业务重复执行）」。
	ErrConnectionLost = fmt.Errorf("%w: connection lost in flight", ErrNotConnected)
	// ErrAuthRejected 服务端明确拒绝登录凭据（resultCode 非成功值）。
	// 与网络闪断不同，该错误通常意味着票据失效或被顶号，需要重新换票。
	ErrAuthRejected = errors.New("client: authentication rejected by server")
	// ErrRoleSelectionRequired 服务端返回 FIRST_TIME：要求客户端选择/创建角色。
	// 自动化严禁替用户创建角色，只能等待用户在官方客户端选定角色后再登录。
	ErrRoleSelectionRequired = errors.New("client: role selection required (FIRST_TIME)")
	// ErrStaleConnection 半开僵尸连接活性探针无回包，需重新建连。
	ErrStaleConnection = errors.New("client: stale connection probe timeout")
	// ErrLoginHandshakeClosed 网关在登录握手完成前关闭了连接。
	//
	// 多见于主动重建/断线后立即重新登录、服务端旧会话尚未释放时：网关接受
	// TCP 但对 login 直接断开（而不是回错误码）。与“登录握手超时”同源，
	// 重连前应等待旧会话释放窗口，否则会连续被踢（2026-12-03 s1 实测：
	// 主动重建后连续 4 次握手被断，约 45 秒后才登录成功）。
	ErrLoginHandshakeClosed = errors.New("client: connection closed during login handshake")
)

const (
	// minCredentialRefreshInterval 两次 Web 换票之间的最小间隔。
	// 同一平台账号下的多个角色共用一次 Web 登录态，过于频繁换票会把
	// 另一角色的会话顶掉，形成「互相换票 → 互相踢下线」的活锁。
	minCredentialRefreshInterval = 2 * time.Minute
	// credentialRefreshFailureThreshold 普通断线连续失败多少次后才换票。
	// 正常 EOF 优先复用现有票据重连；只有连续失败才说明票据可能已失效。
	credentialRefreshFailureThreshold = 3
	// roleSelectionRetryInterval 服务端要求选角时的低频复查间隔。
	roleSelectionRetryInterval = 10 * time.Minute
	// sessionReleaseWait 登录握手超时后的最小等待，给网关释放旧会话留出时间。
	sessionReleaseWait = 20 * time.Second
	// sessionActiveWait 会话非激活时等待状态机自行恢复的上限。
	// 重连退避最长 5 分钟，这里只给「恢复窗口」留 60 秒；超时后由调度器
	// 按 90 秒短重试，避免单个 Routine 长时间占住角色调度队列。
	sessionActiveWait = 60 * time.Second
	// forceRebuildCoalesce 强制重建（maxAge=0）相对「任意一次主动重建」的合并窗口。
	//
	// 业务静默丢包会触发多个例程各自请求强制重建；若刚重建过（<90s），当前会话
	// 本身仍然年轻，拆掉它再登录只会撞上网关释放窗口，形成反复重连。
	// 剧情副本（quest_cycle）的强制重建由自身 3 分钟节流且需要全新 Mod 4 上下文，
	// 通过 EnsureFreshConnectionForce 绕过本窗口。
	forceRebuildCoalesce = 90 * time.Second
	// intentionalReconnectGrace 主动断开后等待网关释放旧会话的最小间隔。
	// 2026-11-28 实测：0ms 立即重拨会导致网关在 5 秒后 EOF 踢断新握手，
	// 留出 1.5 秒释放窗口即可首轮握手直接通过。
	intentionalReconnectGrace = 1500 * time.Millisecond
)

const (
	// reconnectLongBackoffAfter 连续重连失败达到该次数后进入长时间退避。
	// 服务端持续拒绝握手（风控限流、区服维护、重复登录互踢）时，
	// 每 30 秒重试只会让风控更严；达到阈值后改为每 5 分钟探测一次。
	reconnectLongBackoffAfter = 10
	// reconnectLongBackoff 长时间退避的重试间隔上限。
	reconnectLongBackoff = 5 * time.Minute
)

// AuthenticatorFunc 角色登录认证握手函数
type AuthenticatorFunc func(session *RoleSession) error

// SessionConfig 角色会话配置项
type SessionConfig struct {
	// Username 平台登录账号
	Username string
	// RoleID 角色唯一标识
	RoleID string
	// RoleName 角色显示名称
	RoleName string
	// ServerAddr 游戏区服网关 TCP 地址 (例如: 127.0.0.1:843)
	ServerAddr string
	// Token 平台认证授权票据
	Token string

	// ServerID 游戏区服标识符 (如 "fengwanyx_s813")
	ServerID string
	// Platform 所属运营平台标识 (如 "fengwan")
	Platform string
	// Code 游戏授权码
	Code string
	// Time 本服登录时间戳 (Mod_Player_Base 0x0000)
	Time int32
	// Hash 本服验签散列 (Mod_Player_Base 0x0000)
	Hash string
	// Time1 跨服登录时间戳 (Mod_StLogin_Base 0x005E 第 4 字段)
	Time1 int32
	// Hash1 跨服验签串 passCode (Mod_StLogin_Base 0x005E 第 5 字段)
	Hash1 string
	// PlayerID 主服角色数字标识 (Mod_StLogin_Base 0x005E 第 2 字段)，跨服会话需显式由主服会话继承
	PlayerID int32
	// OriginNickName 带区服后缀的官方完整角色名 (Mod_StLogin_Base 0x005E 第 3 字段，如 "曹植始.s1")
	OriginNickName string

	// Extra 平台特定的扩展入场凭据 (例如官方 10 字段所需: regdate, id_card, open_time, is_newst 等)
	Extra map[string]string

	// HeartbeatInterval 心跳定时保活间隔 (默认 15s；<0 表示显式禁用主动保活，用于跨服/圣域/宗门/聊天等子会话)
	HeartbeatInterval time.Duration
	// HeartbeatTimeout 心跳/半开连接活性探针超时时间 (默认 5s)
	HeartbeatTimeout time.Duration
	// HeartbeatActionID 心跳保活消息号 (默认 0x00000016, Mod_Player_Base.server_time；
	// 官方 Main.swf 客户端从不主动发送 0/75 heart，0/75 是服务端推送，主动发 0/75 会污染尾链)
	HeartbeatActionID uint32
	// StaleProbeInterval 主服连接空闲无任何下行包超过该时长后，发送一次无害只读探针 (0/6)
	// 检测半开僵尸 TCP 连接（默认真实连接 90s；<0 显式关闭；自定义 Dialer/mock 模式默认关闭）。
	StaleProbeInterval time.Duration

	// ReconnectInterval 重连回退重试时间间隔 (默认 2s)
	ReconnectInterval time.Duration
	// MaxReconnectAttempts 最大重连尝试次数 (0 为无限重连)
	MaxReconnectAttempts int
	// SectQueryTimeout 主服仙盟只读查询超时 (默认 5s)。
	// 角色未加入仙盟时服务端对仙盟面板查询静默无回包，必须用短超时避免占用调用方的城镇会话预算。
	SectQueryTimeout time.Duration

	// Dialer 自定义网络拨号器接口（用于单元测试 net.Pipe 注入）
	Dialer func(ctx context.Context, network, addr string) (net.Conn, error)
	// Authenticator 自定义登录握手逻辑
	Authenticator AuthenticatorFunc
	// RefreshCredentials 凭据自愈刷新回调：在网络闪断或会话重连前自动换取最新一次性 Hash 凭据
	RefreshCredentials func(ctx context.Context, cfg *SessionConfig) error
	// OnIngotChange 服务端推送元宝余额变化时触发的审计回调（0 元宝红线实时监控）。
	// 在释放内部状态锁后同步调用，回调必须非阻塞。
	OnIngotChange func(roleID string, before, after int64)
	// OnIngotSync 网关握手完成全量角色资产同步后触发的元宝余额基线回调，
	// 用于检测跨重启或离线期间发生的元宝余额变动。回调必须非阻塞。
	OnIngotSync func(roleID string, ingots int64)
}

// RoleSession 代表与游戏服务器建立的长连接角色会话。
type RoleSession struct {
	cfg   SessionConfig
	cfgMu sync.RWMutex

	state   SessionState
	closing bool
	paused  bool
	// pauseCtx 绑定到当前「非暂停周期」（派生自 s.ctx）；Pause 时取消以立刻中断
	// 正在执行的例程、派生子会话、拨号与退避睡眠，Resume 时重新派生。
	pauseCtx    context.Context
	pauseCancel context.CancelFunc
	// pauseOpMu 串行化外部 Pause/Resume 操作，避免停止清理与并发恢复交错。
	pauseOpMu sync.Mutex
	stateMu   sync.RWMutex
	// stateCh 在每次状态迁移时关闭并替换，供 AwaitActive 无轮询地等待状态变化。
	stateCh chan struct{}
	// rebuildMu 串行化「主动重建会话」决策：同一时刻只允许一个调用方拆连接，
	// 其余调用方在锁内等待重连完成或复用刚建立的新连接。
	// 使用可取消的 ctxMutex，避免短超时调用方被一次 60 秒重建长时间阻塞。
	rebuildMu *ctxMutex
	// finalizeOnce 保证跨服子会话与底层连接的清理（含 onAfterClose）恰好执行一次。
	// 状态机自然终止（ctx 取消 / 超过最大重连次数）时 runLoop 也会调用 finalize，
	// 不能因为 Close 看到 StateClosed 提前返回就跳过清理钩子。
	finalizeOnce sync.Once

	playerState PlayerState
	playerMu    sync.RWMutex

	// transport 承载当前活跃 TCP 连接的读写、pendingCalls 与连接级生命周期；
	// 每次重连创建全新实例，从结构上隔离新旧连接。
	transport   *connTransport
	transportMu sync.RWMutex

	handlers       map[uint32][]func(*protocol.Packet)
	packetObserver func(*protocol.Packet)
	handlerMu      sync.RWMutex

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	reconnectAttempts    int
	isCustomDialer       bool
	intentionalReconnect atomic.Bool

	// 凭据自愈节流：记录最近一次 Web 换票时间、换票后连续失败次数、当前票据是否已被
	// 成功登录消费，以及最近一次连接失败原因。
	// credRefreshCallMu 串行化外部 HTTP 换票调用，防止 runLoop 与 EnsureFreshConnection 并发重复换票。
	// 同样使用可取消的 ctxMutex，避免调用方 ctx 到期后仍被 Web 登录阻塞。
	credRefreshCallMu    *ctxMutex
	credRefreshMu        sync.Mutex
	lastCredRefresh      time.Time
	failuresSinceRefresh int
	lastConnectErr       error
	ticketConsumed       bool

	// crossMu 保护常驻跨服辅助会话。
	//
	// 2026-11-25 实测：服务端每 5 分钟按墙钟扫描回收无常驻跨服辅助连接的主服会话
	// （纯主服 0/6、0/22、0/75 均仍会被回收）；常驻 login-only 的 8219/8480 连接可跨过所有扫描点。
	crossMu         sync.Mutex
	crossSession    *RoleSession
	crossParentGen  uint64
	crossTownActive atomic.Bool
	// crossBuilding 标记已有调用方正在建立常驻跨服辅助连接。
	// crossMu 只保护状态字段，不允许在持锁期间做 dial/login 等网络 I/O，
	// 否则会阻塞主服重连（suspendCrossSession）、Close 与 /api/roles 观测。
	crossBuilding bool

	// twMu 保护常驻三界跨服会话 (Mod 529/531)：实测三界跨服 TCP 断开会被服务端立刻移出修炼房间，
	// 因此对齐官方 ThreeWorldController.checkLogin 保持单条常驻连接并复用于例程与控制台查询。
	twMu        sync.Mutex
	twSession   *RoleSession
	twFieldID   int32
	twParentGen uint64

	// knownGoodTownID 缓存主服 EnterTown 返回 code=0 的有效城镇地图 ID。
	knownGoodTownID atomic.Int32

	// onBeforeClose 在 Close 关闭底层连接前执行（用于跨服城镇会话发送 95/2 leave_town）。
	onBeforeClose func()
	// onAfterClose 在 Close 释放资源后执行（用于跨服业务会话结束后恢复常驻辅助连接）。
	onAfterClose func()

	// governor 按例程治理共享会话：静默丢包归因、上下文重建/控制面调用配额与隔离。
	governor *sessionGovernor
	// contextLedger 记录最近发送动作的模块切换与 96/0 调用，用于丢包归因。
	contextLedger contextLedger

	// prevAct 集中管理当前连接的业务动作尾链 (PrevAct) 与最近收包诊断缓冲。
	prevAct         *PrevActChain
	lastSendTime    atomic.Int64
	lastRxTime      atomic.Int64
	heartAckPending atomic.Bool
	// lastIntentionalRebuild 最近一次成功主动重建（任意 maxAge）的时间戳 (UnixNano)，
	// 用于合并紧随其后的强制重建请求，避免业务丢包恢复引发重建风暴。
	lastIntentionalRebuild atomic.Int64

	// connGeneration 每次成功建立新连接后递增，供「主动重建会话」等待新连接使用。
	connGeneration atomic.Uint64
	// connSince 最近一次建立连接的时间戳 (UnixNano)，用于判断会话已存活多久。
	connSince atomic.Int64

	// 连接健康度观测计数与最近断线原因（lastDisconnectReason 受 stateMu 保护）。
	passiveDisconnects    atomic.Uint64
	intentionalReconnects atomic.Uint64
	handshakeFailures     atomic.Uint64
	staleProbeTriggers    atomic.Uint64
	lastDisconnectReason  string
	// playerStateSynced 标记本连接是否已完成一次全量角色资产同步（握手步 4）。
	// 未同步时 PlayerState 为字段零值，而不是可能误导业务判断的伪造值。
	playerStateSynced atomic.Bool

	// factionUnavailable 标记本次会话内已确认帮派模块对当前角色不可用。
	// 服务端对未加入帮派角色的帮派类请求会静默丢弃（无任何回包），
	// 由首个超时的帮派任务置位，供其余帮派玩法直接跳过，避免重复空等。
	factionUnavailable atomic.Bool
	// factionAvailable 标记本次会话内已确认帮派上下文正常（如白檀香上香
	// 返回 SUCCESS/COUNT_USED 或帮派面板正常回包），用于避免重复探测。
	factionAvailable atomic.Bool

	// functionMu 保护已开放功能列表缓存 (Mod_Player_Base.get_player_function)。
	functionMu         sync.RWMutex
	functionOpen       map[int32]bool
	functionAt         time.Time
	functionLevel      int
	functionRetryAfter time.Time

	// functionEndMu 保护已终结功能列表缓存 (Mod_FunctionEnd_Base.is_game_function_end, 127/0)。
	functionEndMu         sync.RWMutex
	functionEnd           map[int32]bool
	functionEndAt         time.Time
	functionEndLevel      int
	functionEndRetryAfter time.Time
}

// NewRoleSession 构造一个新的角色会话实例。
func NewRoleSession(cfg SessionConfig) *RoleSession {
	if cfg.HeartbeatInterval == 0 {
		cfg.HeartbeatInterval = 15 * time.Second
	}
	if cfg.HeartbeatTimeout <= 0 {
		cfg.HeartbeatTimeout = 5 * time.Second
	}
	if cfg.HeartbeatActionID == 0 {
		cfg.HeartbeatActionID = protocol.ActionIDPlayerServerTime
	}
	if cfg.ReconnectInterval <= 0 {
		cfg.ReconnectInterval = 2 * time.Second
	}
	if cfg.SectQueryTimeout <= 0 {
		cfg.SectQueryTimeout = 5 * time.Second
	}
	isCustom := cfg.Dialer != nil
	isMock := cfg.ServerAddr == "" || cfg.ServerAddr == "mock" || cfg.ServerAddr == "dry-run" || cfg.ServerAddr == "sandbox"
	if cfg.StaleProbeInterval == 0 && !isCustom && !isMock {
		cfg.StaleProbeInterval = 90 * time.Second
	}
	if cfg.Authenticator == nil {
		if !isCustom || (cfg.ServerAddr != "mock" && cfg.ServerAddr != "mock-pipe") {
			cfg.Authenticator = DefaultGatewayAuthenticator
		}
	}
	if cfg.Dialer == nil {
		if cfg.ServerAddr == "" || cfg.ServerAddr == "mock" || cfg.ServerAddr == "dry-run" || cfg.ServerAddr == "sandbox" {
			cfg.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
				c1, c2 := net.Pipe()
				go runMockGameServer(c2)
				return c1, nil
			}
		} else {
			cfg.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
				d := net.Dialer{Timeout: 5 * time.Second, KeepAlive: 45 * time.Second}
				return d.DialContext(ctx, network, addr)
			}
		}
	}

	s := &RoleSession{
		cfg:               cfg,
		isCustomDialer:    isCustom,
		state:             StateDisconnected,
		stateCh:           make(chan struct{}),
		prevAct:           NewPrevActChain(cfg.HeartbeatActionID),
		rebuildMu:         newCtxMutex(),
		credRefreshCallMu: newCtxMutex(),
		governor:          newSessionGovernor(),
		// 启动时由 main 统一换取过票据，此处给出最小换票间隔，
		// 避免首个连接抖动就立刻再登录一次 Web。
		lastCredRefresh: time.Now(),
		handlers:        make(map[uint32][]func(*protocol.Packet)),
		// 资产快照保持零值：真实值只能来自握手步 4 或服务端属性推送。
		// 早期版本填入 Level=300/巨额铜钱等伪造值，会在握手步 4 失败时让
		// 业务误以为资产已同步（等级门槛、背包容量判断都会出错）。
		playerState: PlayerState{
			Quests:          make(map[uint32]uint32),
			IsGetOnlineGift: -2, // 与客户端 PlayerData 初值一致: 尚未收到 update_player_data
		},
	}

	// 对齐官方 Main.swf com:View.afterGetPlayerInfo：
	// 0/75 (Mod_Player_Base.heart) 是服务端主动推送而非客户端主动心跳，
	// 收到 0/75 后异步回发 0/22 (Mod_Player_Base.server_time，带 4B tmpBuff)。
	if cfg.HeartbeatInterval >= 0 && cfg.HeartbeatActionID == protocol.ActionIDPlayerServerTime {
		s.RegisterHandler(protocol.ActionIDPlayerHeartbeat, func(pkt *protocol.Packet) {
			if pkt == nil || s.State() != StateActive {
				return
			}
			if !s.heartAckPending.CompareAndSwap(false, true) {
				return
			}
			go func() {
				defer s.heartAckPending.Store(false)
				if s.State() != StateActive {
					return
				}
				_ = s.Send(protocol.NewPacket(protocol.ActionIDPlayerServerTime, nil))
			}()
		})
	}

	// 注册任务列表下发协议监听器 (Module 3, Action 9)
	s.RegisterHandler(protocol.ActionIDQuestList, func(pkt *protocol.Packet) {
		if pkt == nil {
			return
		}
		items, err := protocol.ParsePlayerQuestListResponse(pkt.Payload)
		if err == nil {
			s.playerMu.Lock()
			s.playerState.Quests = make(map[uint32]uint32, len(items))
			for _, it := range items {
				s.playerState.Quests[uint32(it.QuestID)] = uint32(it.State)
			}
			s.playerMu.Unlock()
			slog.Info("收到玩家全量任务列表同步", "role_id", s.cfg.RoleID, "total_quests", len(items))
		}
	})

	// 注册城镇打坐练功通知监听器 (Module 0, Action 40)
	s.RegisterHandler(protocol.ActionIDPlayerPracticeNotify, func(pkt *protocol.Packet) {
		if pkt == nil {
			return
		}
		notify, err := protocol.ParseTownPracticeNotify(pkt.Payload)
		if err != nil {
			slog.Debug("解析城镇打坐练功通知失败", "err", err)
			return
		}
		s.playerMu.Lock()
		defer s.playerMu.Unlock()
		switch notify.NotifyType {
		case protocol.PlayerPracticeNotifyStart:
			s.playerState.IsPracticing = true
			slog.Info("收到通知: 角色已进入城镇打坐练功状态", "role_id", s.cfg.RoleID)
		case protocol.PlayerPracticeNotifyUpdate:
			s.playerState.IsPracticing = true
			s.playerState.PracticeExp = int64(notify.Exp)
			slog.Debug("收到通知: 城镇打坐练功经验更新", "role_id", s.cfg.RoleID, "exp", notify.Exp, "super_exp", notify.SuperExp)
		case protocol.PlayerPracticeNotifyFinished:
			s.playerState.IsPracticing = false
			s.playerState.PracticeExp = 0
			slog.Info("收到通知: 城镇打坐练功已正常结束结算", "role_id", s.cfg.RoleID, "gain_exp", notify.Exp)
		case protocol.PlayerPracticeNotifyCancel:
			s.playerState.IsPracticing = false
			slog.Info("收到通知: 城镇打坐练功已取消/中断", "role_id", s.cfg.RoleID)
		}
	})

	// 注册角色属性与体力更新动态通知监听器 (Module 0, Action 3)
	s.RegisterHandler(protocol.ActionIDPlayerUpdateData, func(p *protocol.Packet) {
		if p == nil {
			return
		}
		s.applyPlayerUpdateData(p.Payload)
	})

	// 注册服务端功能终结实时推送监听器 (Module 127, Action 4)
	s.RegisterHandler(protocol.ActionIDNotifyFunctionEnd, func(p *protocol.Packet) {
		if p == nil {
			return
		}
		s.applyFunctionEndNotify(p.Payload)
	})

	return s
}

// snapshotConfig 在读锁下返回当前会话配置的安全副本（含 Extra 深拷贝），
// 防止与 RefreshCredentials 并发读写引发数据竞争或 map 读写 panic。
func (s *RoleSession) snapshotConfig() SessionConfig {
	s.cfgMu.RLock()
	cfg := s.cfg
	if s.cfg.Extra != nil {
		extra := make(map[string]string, len(s.cfg.Extra))
		for k, v := range s.cfg.Extra {
			extra[k] = v
		}
		cfg.Extra = extra
	}
	s.cfgMu.RUnlock()
	return cfg
}

// runRefreshCredentials 串行执行平台换票回调并将更新后的凭据原子写回 s.cfg。
func (s *RoleSession) runRefreshCredentials(ctx context.Context) error {
	s.cfgMu.RLock()
	fn := s.cfg.RefreshCredentials
	s.cfgMu.RUnlock()
	if fn == nil {
		return nil
	}
	cfgCopy := s.snapshotConfig()
	if err := fn(ctx, &cfgCopy); err != nil {
		return err
	}
	// 注意：这里按字段回写而不是整体赋值 s.cfg = cfgCopy。RoleID/RoleName/Dialer
	// 等静态字段可能被其它 goroutine 无锁读取，整体写入会与这些读产生数据竞争。
	// 新增可刷新凭据字段时必须同步加入下面的清单。
	s.cfgMu.Lock()
	s.cfg.ServerAddr = cfgCopy.ServerAddr
	s.cfg.ServerID = cfgCopy.ServerID
	s.cfg.Platform = cfgCopy.Platform
	s.cfg.Username = cfgCopy.Username
	s.cfg.Token = cfgCopy.Token
	s.cfg.Code = cfgCopy.Code
	s.cfg.Time = cfgCopy.Time
	s.cfg.Hash = cfgCopy.Hash
	s.cfg.Time1 = cfgCopy.Time1
	s.cfg.Hash1 = cfgCopy.Hash1
	if cfgCopy.Extra != nil {
		extra := make(map[string]string, len(cfgCopy.Extra))
		for k, v := range cfgCopy.Extra {
			extra[k] = v
		}
		s.cfg.Extra = extra
	} else {
		s.cfg.Extra = nil
	}
	s.cfgMu.Unlock()
	return nil
}

// currentTransport 返回当前代 TCP 传输对象；尚未建连或已关闭时返回 nil。
func (s *RoleSession) currentTransport() *connTransport {
	s.transportMu.RLock()
	t := s.transport
	s.transportMu.RUnlock()
	return t
}

// currentConnCtx 返回当前 TCP 连接绑定的上下文；尚未建连时返回 nil。
func (s *RoleSession) currentConnCtx() context.Context {
	if t := s.currentTransport(); t != nil {
		return t.ctx
	}
	return nil
}

// registerPendingCall 在当前可写代连接上登记一个回包等待通道，并返回所绑定的 transport。
func (s *RoleSession) registerPendingCall(actionID uint32) (*connTransport, chan *protocol.Packet, func(), context.Context, error) {
	t, err := s.activeTransportForWrite()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ch, cleanup, ok := t.registerPending(actionID)
	if !ok {
		if s.State() == StateClosed {
			return nil, nil, nil, nil, ErrSessionClosed
		}
		return nil, nil, nil, nil, ErrNotConnected
	}
	return t, ch, cleanup, t.ctx, nil
}

// State 获取会话当前所处状态。
func (s *RoleSession) State() SessionState {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.state
}

func (s *RoleSession) setState(newState SessionState) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	// 一旦进入关闭流程或已关闭，禁止状态机把状态回退为 Active/Reconnecting。
	if s.state == StateClosed || (s.closing && newState != StateClosed) {
		return
	}
	// 用户主动停止挂机期间，禁止状态机将状态回退为 Connecting/Authenticating/Active/Reconnecting。
	if s.paused && newState != StateClosed && newState != StatePaused {
		return
	}
	if s.state != newState {
		s.state = newState
		if s.stateCh != nil {
			close(s.stateCh)
		}
		s.stateCh = make(chan struct{})
		slog.Debug("角色会话状态变更",
			"role_id", s.cfg.RoleID,
			"role_name", s.cfg.RoleName,
			"state", newState.String(),
		)
	}
}

// AwaitActive 阻塞等待会话回到 StateActive 激活态。
//
// 会话处于 Connecting/Authenticating/Reconnecting 时连接暂不可用但状态机正在
// 自行恢复；业务调用方应等待状态迁移，而不是把「重连中」当成「未连接」失败，
// 否则会在每次断线恢复窗口产生大量 "session is not active" 空转。
// 会话关闭返回 ErrSessionClosed，ctx 到期返回 ctx.Err()。
func (s *RoleSession) AwaitActive(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		s.stateMu.RLock()
		st, ch := s.state, s.stateCh
		s.stateMu.RUnlock()
		switch st {
		case StateActive:
			return nil
		case StateClosed:
			return ErrSessionClosed
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
}

// RegisterHandler 注册特定 Action ID 的消息处理器回调。
//
// 回调在读循环 goroutine 上同步执行：禁止阻塞（会拖慢全部下行回包）且
// 禁止在回调内调用 Close（会等待读循环退出，造成自锁）。回调 panic 会被
// 捕获并记录，不会终止进程。
func (s *RoleSession) RegisterHandler(actionID uint32, handler func(*protocol.Packet)) {
	s.handlerMu.Lock()
	defer s.handlerMu.Unlock()
	if s.handlers == nil {
		s.handlers = make(map[uint32][]func(*protocol.Packet))
	}
	s.handlers[actionID] = append(s.handlers[actionID], handler)
}

// SetPacketObserver 注册全量入站报文观察器，用于探针与故障诊断时记录服务端所有下发动作。
// 观察器在报文分发给业务挂起调用与注册处理器之前同步执行：回调内请勿阻塞，
// 也不要调用 Close（读写循环同一 goroutine，会自锁）。
func (s *RoleSession) SetPacketObserver(fn func(*protocol.Packet)) {
	s.handlerMu.Lock()
	defer s.handlerMu.Unlock()
	s.packetObserver = fn
}

// serverAddr 返回当前配置的网关地址（读锁保护，允许运行期换票更新）。
func (s *RoleSession) serverAddr() string {
	s.cfgMu.RLock()
	addr := s.cfg.ServerAddr
	s.cfgMu.RUnlock()
	return addr
}

func (s *RoleSession) isMockAddr() bool {
	addr := s.serverAddr()
	return addr == "" || addr == "mock" || addr == "mock-pipe" || addr == "dry-run" || addr == "sandbox"
}

// callTimeout 根据当前会话模式返回业务超时（离线 mock/沙箱使用更短超时）。
func (s *RoleSession) callTimeout(prod, mock time.Duration) time.Duration {
	if s.isMockAddr() {
		return mock
	}
	return prod
}

// defaultCallTimeout 调用方未携带 deadline 时的兜底等待上限。
//
// 服务端对不满足条件/场景不符的请求会静默丢弃。若某个协议封装直接透传 Routine
// 的调度上下文 (无 deadline)，Call 将永久阻塞，冻结该角色的整个调度协程
// (2026-11-10 叶公好龙卡死事故)。业务侧仍应显式设置更短的超时，这里仅作
// 最后一道防线，避免一次漏设超时拖垮全部玩法。
var defaultCallTimeout = 30 * time.Second

// CallWithPrevActResync 发送请求；若因瞬时丢包触发单次超时（且父上下文未取消），
// 在保持严格单调 tmpBuff=lastSent 的前提下自动重试一次，绝不再回填可能为服务端推送的
// lastRx 或过期 lastAck 作为 PrevActExplicit（实测会永久污染整条 TCP 连接）。
func (s *RoleSession) CallWithPrevActResync(parent context.Context, timeout time.Duration, req *protocol.Packet, respActionID uint32) (*protocol.Packet, error) {
	c1, cancel1 := context.WithTimeout(parent, timeout)
	resp, err := s.callInternal(c1, req, respActionID, false)
	cancel1()
	if err == nil {
		return resp, nil
	}
	// 仅在单次请求超时（疑似服务端瞬时丢包）且上层上下文未取消时重试；
	// 断线、会话关闭或父上下文取消直接返回，绝不无意义重试。
	if !errors.Is(err, context.DeadlineExceeded) || parent.Err() != nil {
		return nil, err
	}
	if req == nil || req.EffectivePrevActMode() == protocol.PrevActExplicit || !s.prevAct.HasAnchor() {
		// 不走重试分支时，将本次逻辑超时记账一次（避免漏记）。
		role := routineID(parent)
		var act uint32
		if req != nil {
			act = req.ActionID
		}
		quarantined, newlyQuarantined := s.governor.noteSilentDrop(role, time.Now())
		s.logGovernorDrop(role, act, quarantined, newlyQuarantined)
		return nil, err
	}
	lastSent := s.LastActionID()
	c2, cancel2 := context.WithTimeout(parent, timeout)
	defer cancel2()
	// 重试失败时由 callInternal 统一记账一次，避免单次逻辑调用被 governor 双倍扣分。
	resp, retryErr := s.callInternal(c2, req, respActionID, true)
	slog.Info("请求超时后单次安全重试", "role_id", s.RoleID(),
		"action", fmt.Sprintf("0x%08X", req.ActionID),
		"wire_tail", fmt.Sprintf("0x%08X", lastSent),
		"recent_rx", fmt.Sprintf("%X", s.RecentRxActions()),
		"ok", retryErr == nil, "err", retryErr)
	if retryErr != nil {
		return nil, retryErr
	}
	return resp, nil
}

// RecentRxActions 返回最近收到的包 ActionID（按时间先后，最新的在最后）。
func (s *RoleSession) RecentRxActions() []uint32 {
	return s.prevAct.RecentRx()
}

// Call 发送指定请求封包并同步等待特定 ActionID 的对端回包。
func (s *RoleSession) Call(ctx context.Context, req *protocol.Packet, respActionID uint32) (*protocol.Packet, error) {
	return s.callInternal(ctx, req, respActionID, true)
}

func (s *RoleSession) callInternal(ctx context.Context, req *protocol.Packet, respActionID uint32, recordGovernorDrop bool) (*protocol.Packet, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// 上游已取消/到期时不要再挂号发包：既没有意义，也会在连接上留下一个
	// 服务端会处理、但本地已无等待者的请求。
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, fmt.Errorf("client: cannot call with nil request packet")
	}
	// 兜底超时: 调用方漏设 deadline 时也要能返回，绝不无限等待。
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		callCtx, cancel := context.WithTimeout(ctx, defaultCallTimeout)
		defer cancel()
		ctx = callCtx
	}

	t, ch, cleanup, connCtx, err := s.registerPendingCall(respActionID)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	// 严格在同一个 connTransport 代上发包，杜绝挂号与发包跨代错配。
	// 写超时取调用方 deadline 与 10s 写超时的较小者，避免 1s 业务超时却
	// 阻塞在 Write 上最长 10s。
	if err := s.sendOnTransport(ctx, t, req); err != nil {
		return nil, err
	}

	var sessionDone <-chan struct{}
	if s.ctx != nil {
		sessionDone = s.ctx.Done()
	}
	var connDone <-chan struct{}
	if connCtx != nil {
		connDone = connCtx.Done()
	}

	select {
	case <-ctx.Done():
		// 带参请求超时通常意味着服务端静默丢弃：客户端锚点已前进而服务端链
		// 未前进。标记失步，下一次带参请求回退到 lastAckActionID，避免连环丢包。
		if s.prevAct.UsesBusinessChain(req) {
			s.prevAct.MarkDirty()
		}
		// 只有真正的 deadline 超时才算静默丢包；调用方主动取消不计入例程配额。
		if recordGovernorDrop && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			role := routineID(ctx)
			quarantined, newlyQuarantined := s.governor.noteSilentDrop(role, time.Now())
			s.logGovernorDrop(role, req.ActionID, quarantined, newlyQuarantined)
		}
		return nil, ctx.Err()
	case <-sessionDone:
		return nil, ErrSessionClosed
	case <-connDone:
		if s.State() == StateClosed {
			return nil, ErrSessionClosed
		}
		return nil, ErrConnectionLost
	case p, ok := <-ch:
		if !ok || p == nil {
			if s.State() == StateClosed {
				return nil, ErrSessionClosed
			}
			return nil, ErrConnectionLost
		}
		s.governor.noteSuccess(routineID(ctx))
		if p.ActionID == protocol.ActionIDItemGetPackList {
			if pack, pErr := protocol.ParsePackItemListResponse(p.Payload); pErr == nil && pack != nil && pack.PackCapacity > 0 {
				total := int(pack.PackCapacity)
				used := len(pack.PackItems)
				free := total - used
				if free < 0 {
					free = 0
				}
				s.UpdatePlayerState(func(ps *PlayerState) {
					ps.BagTotal = total
					ps.BagUsed = used
					ps.BagCapacity = free
				})
			}
		}
		if p.ActionID == protocol.ActionIDGameAssistantInfo {
			if ga, gErr := protocol.ParseGameAssistantInfo(p.Payload); gErr == nil && ga != nil && ga.CombatPower > 0 {
				s.UpdatePlayerState(func(ps *PlayerState) {
					ps.CombatPower = ga.CombatPower
				})
			}
		}
		return p, nil
	}
}

// Start 启动独立 Goroutine 驱动的网络状态机会话。
func (s *RoleSession) Start(parentCtx context.Context) error {
	s.stateMu.Lock()
	if s.state != StateDisconnected && s.state != StatePaused {
		s.stateMu.Unlock()
		return fmt.Errorf("client: cannot start session in state %s", s.state)
	}
	s.ctx, s.cancel = context.WithCancel(parentCtx)
	if !s.paused {
		s.pauseCtx, s.pauseCancel = context.WithCancel(s.ctx)
	}
	// 在锁内登记 WaitGroup：与 Close 的 stateMu 临界区互斥，避免 Add 与
	// wg.Wait 并发（Go 不允许 Wait 与计数为 0 时的 Add 并发）。
	s.wg.Add(1)
	s.stateMu.Unlock()

	go s.runLoop()

	return nil
}

// IsPaused 返回该角色会话当前是否处于用户主动停止挂机状态。
func (s *RoleSession) IsPaused() bool {
	if s == nil {
		return false
	}
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.paused || s.state == StatePaused
}

// pauseContext 返回当前非暂停周期的上下文（供内部建连与跨服保活使用）。
func (s *RoleSession) pauseContext() context.Context {
	s.stateMu.RLock()
	pCtx := s.pauseCtx
	sCtx := s.ctx
	s.stateMu.RUnlock()
	if pCtx != nil {
		return pCtx
	}
	if sCtx != nil {
		return sCtx
	}
	return context.Background()
}

// ActiveContext 返回同时绑定到父上下文与当前非暂停周期的派生上下文。
// 一旦调用 Pause() 或 Close()，该上下文立即取消，从而第一时间中断正在执行的例程及其派生子会话。
func (s *RoleSession) ActiveContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	if s == nil {
		return ctx, cancel
	}
	s.stateMu.RLock()
	pCtx := s.pauseCtx
	stopped := s.paused || s.state == StatePaused || s.state == StateClosed || s.closing
	s.stateMu.RUnlock()
	if stopped {
		cancel()
		return ctx, cancel
	}
	if pCtx == nil {
		return ctx, cancel
	}
	stop := context.AfterFunc(pCtx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// Pause 主动停止该角色挂机：立即断开主服与跨服辅助连接、中断正在执行的例程，
// 并暂停所有自动重连与调度，避免顶掉用户手动登录的游戏客户端。
// 与 Close 不同，Pause 是可逆的，调用 Resume 后会自动换票并恢复挂机。
func (s *RoleSession) Pause() {
	if s == nil {
		return
	}
	s.pauseOpMu.Lock()
	defer s.pauseOpMu.Unlock()

	s.stateMu.Lock()
	if s.state == StateClosed || s.closing {
		s.stateMu.Unlock()
		return
	}
	wasPaused := s.paused
	s.paused = true
	pCancel := s.pauseCancel
	s.pauseCancel = nil
	if s.state != StatePaused {
		s.state = StatePaused
		if s.stateCh != nil {
			close(s.stateCh)
		}
		s.stateCh = make(chan struct{})
	}
	s.stateMu.Unlock()

	if pCancel != nil {
		pCancel()
	}
	s.suspendCrossSession()
	s.closeCurrentConn()
	s.intentionalReconnect.Store(false)

	if !wasPaused {
		slog.Info("已停止角色挂机并断开游戏连接", "role_id", s.cfg.RoleID, "role_name", s.cfg.RoleName)
	}
}

// Resume 恢复处于停止挂机状态的角色会话，唤醒状态机重新换票并上线挂机。
func (s *RoleSession) Resume() {
	if s == nil {
		return
	}
	s.pauseOpMu.Lock()
	defer s.pauseOpMu.Unlock()

	s.stateMu.Lock()
	if s.state == StateClosed || s.closing || !s.paused {
		s.stateMu.Unlock()
		return
	}
	s.paused = false
	if s.ctx != nil {
		s.pauseCtx, s.pauseCancel = context.WithCancel(s.ctx)
		s.state = StateReconnecting
	} else {
		s.state = StateDisconnected
	}
	if s.stateCh != nil {
		close(s.stateCh)
	}
	s.stateCh = make(chan struct{})
	s.stateMu.Unlock()

	slog.Info("已恢复角色挂机，正在重新登录游戏服务器", "role_id", s.cfg.RoleID, "role_name", s.cfg.RoleName)
}

func (s *RoleSession) waitWhilePaused() (context.Context, bool, bool) {
	waited := false
	for {
		s.stateMu.Lock()
		if s.state == StateClosed || s.closing || s.ctx.Err() != nil {
			s.stateMu.Unlock()
			s.setState(StateClosed)
			return nil, waited, false
		}
		if !s.paused {
			if s.pauseCtx == nil || s.pauseCtx.Err() != nil {
				s.pauseCtx, s.pauseCancel = context.WithCancel(s.ctx)
			}
			attemptCtx := s.pauseCtx
			s.stateMu.Unlock()
			return attemptCtx, waited, true
		}
		waited = true
		if s.state != StatePaused {
			s.state = StatePaused
			if s.stateCh != nil {
				close(s.stateCh)
			}
			s.stateCh = make(chan struct{})
		}
		ch := s.stateCh
		s.stateMu.Unlock()

		s.suspendCrossSession()
		s.closeCurrentConn()

		select {
		case <-s.ctx.Done():
			s.setState(StateClosed)
			return nil, waited, false
		case <-ch:
		}
	}
}

// Close 主动关闭角色会话并释放全部资源。
func (s *RoleSession) Close() {
	s.stateMu.Lock()
	if s.closing {
		s.stateMu.Unlock()
		return
	}
	s.closing = true
	wasActive := s.state == StateActive
	alreadyClosed := s.state == StateClosed
	s.stateMu.Unlock()

	// 在仍处于 Active、底层连接与读循环均未关闭时执行 onBeforeClose
	// （例如跨服城镇会话发送 95/2 leave_town 通知服务端离城）。
	// 状态机已自然终止时连接早已不可写，跳过离城通知，但仍要执行下方 finalize。
	if wasActive && !alreadyClosed && s.onBeforeClose != nil {
		s.onBeforeClose()
	}

	var pCancel context.CancelFunc
	if !alreadyClosed {
		s.stateMu.Lock()
		s.state = StateClosed
		pCancel = s.pauseCancel
		s.pauseCancel = nil
		// 唤醒所有 AwaitActive 等待者：会话关闭必须立即返回，而不是等到 ctx 到期。
		if s.stateCh != nil {
			close(s.stateCh)
		}
		s.stateCh = make(chan struct{})
		s.stateMu.Unlock()
	}

	if pCancel != nil {
		pCancel()
	}
	if s.cancel != nil {
		s.cancel()
	}

	// 即使状态机已经自行进入 StateClosed，也必须执行幂等清理。否则跨服城镇
	// 子会话的 onAfterClose 会被跳过，父会话 crossTownActive 永久保持 true，
	// 常驻跨服保活将被永久抑制，主服会再次落入每 5 分钟被服务端墙钟回收的循环。
	s.finalize()
	s.wg.Wait()
}

// finalize 幂等地释放本会话拥有的跨服子会话与底层连接，并执行 onAfterClose 清理钩子。
//
// 不能只在 Close 中执行：runLoop 在 ctx 取消或超过最大重连次数时会自行返回，
// 此时外部可能仍会调用 Close，但状态已经是 StateClosed。若清理只挂在 Close 的
// 正常路径上，onAfterClose（跨服城镇结束后恢复常驻跨服保活）就会丢失。
func (s *RoleSession) finalize() {
	s.finalizeOnce.Do(func() {
		s.crossMu.Lock()
		cs := s.crossSession
		s.crossSession = nil
		s.crossParentGen = 0
		s.crossMu.Unlock()
		if cs != nil {
			// 必须在 crossMu 之外关闭：子会话 Close 会等待其自身状态机，
			// 期间不应阻塞父会话的跨服会话查询与重建。
			cs.Close()
		}
		s.closeThreeWorldSession()

		s.closeCurrentConn()
		slog.Info("角色会话已安全关闭", "role_id", s.cfg.RoleID, "role_name", s.cfg.RoleName)

		if s.onAfterClose != nil {
			s.onAfterClose()
		}
	})
}

// MarkFactionFeatureUnavailable 标记本次会话内帮派模块对当前角色不可用。
// 触发条件为帮派类只读请求静默无回包（典型原因：角色未加入帮派）。
func (s *RoleSession) MarkFactionFeatureUnavailable() {
	s.factionUnavailable.Store(true)
}

// IsFactionFeatureUnavailable 返回本次会话内是否已确认帮派模块不可用。
func (s *RoleSession) IsFactionFeatureUnavailable() bool {
	return s.factionUnavailable.Load()
}

// MarkFactionFeatureAvailable 标记本次会话内已确认帮派上下文正常。
func (s *RoleSession) MarkFactionFeatureAvailable() {
	s.factionAvailable.Store(true)
}

// IsFactionFeatureAvailable 返回本次会话内是否已确认帮派上下文正常。
func (s *RoleSession) IsFactionFeatureAvailable() bool {
	return s.factionAvailable.Load()
}

// LastActionID 获取最后一次向对端发送的协议 ActionID（含心跳）。
//
// 仅供存量「构造时显式锚点」的 Builder 使用（部分模块历史上以心跳动作作为
// 合法 PrevAct）。新代码请使用 PrevActAutoBusiness 由会话层在发送时填充；
// 需要纯业务锚点时使用 LastBusinessActionID。
func (s *RoleSession) LastActionID() uint32 {
	return s.prevAct.LastSent()
}

// LastBusinessActionID 获取最后一次发送的业务动作 ActionID（不含心跳 0/75）。
// 业务请求的 PrevAct 尾链应使用该值：心跳不参与服务端的业务尾链校验。
func (s *RoleSession) LastBusinessActionID() uint32 {
	return s.prevAct.LastBusiness()
}

// ConnectionGeneration 返回当前连接代数；每建立一条新连接递增。
// 主动 ReconnectNow 后可等待该值增长以确认新会话已建立。
func (s *RoleSession) ConnectionGeneration() uint64 {
	return s.connGeneration.Load()
}

// LastRxTime 返回最近一次从网关收到数据包的时间；尚未收包时返回零值。
func (s *RoleSession) LastRxTime() time.Time {
	ns := s.lastRxTime.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

func (s *RoleSession) hasPendingCalls() bool {
	if t := s.currentTransport(); t != nil {
		return t.hasPending()
	}
	return false
}

// ConnectionSince 返回当前连接建立的时间；尚未连接时返回零值。
func (s *RoleSession) ConnectionSince() time.Time {
	ns := s.connSince.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// HealthySessionAge 是重型玩法建议使用的会话健康窗口。
//
// 2026-11-24 对 11 小时日志做的相关性分析：同一批无量劫海请求在会话年龄
// 中位数 6 秒时全部成功，而在会话年龄中位数 250 秒（>4 分钟）时会被服务端
// 静默丢弃或直接断开连接。取 3 分钟留出安全余量。
const HealthySessionAge = 3 * time.Minute

// EnsureFreshConnection 确保当前会话年龄不超过 maxAge。
//
// 若已超过健康窗口，主动重建连接并等待新一代连接进入 Active：重型玩法
// （无量劫海/飞升灌注/魔界远征等）在旧会话上会被服务端丢弃甚至断链，
// 在登录后的早期窗口内才能稳定完成。
//
// maxAge == 0 表示强制重建（调用方需要全新的服务端会话上下文，例如剧情副本
// 单场战斗后 Mod 4 上下文失效）。距上一次任意主动重建不足 forceRebuildCoalesce
// （90 秒）的强制请求会被合并——刚重建过的会话仍然年轻，连续拆除只会撞上
// 网关释放窗口。确实必须立即换上下文的剧情副本使用 EnsureFreshConnectionForce。
//
// 会话正在重连/认证时先等待状态机恢复（最多 sessionActiveWait），而不是立即
// 返回「未连接」；只有会话已关闭或等待超时才返回错误，交由调度器 90 秒重试。
func (s *RoleSession) EnsureFreshConnection(ctx context.Context, maxAge time.Duration) error {
	return s.ensureFreshConnection(ctx, maxAge, false)
}

// EnsureFreshConnectionForce 强制重建且绕过 forceRebuildCoalesce 合并窗口。
//
// 仅用于确实需要全新服务端上下文、且自身已有节流的路径（当前为剧情副本
// quest_cycle：单场战斗后 Mod 4 上下文失效，自身按 3 分钟节流）。
func (s *RoleSession) EnsureFreshConnectionForce(ctx context.Context) error {
	return s.ensureFreshConnection(ctx, 0, true)
}

func (s *RoleSession) ensureFreshConnection(ctx context.Context, maxAge time.Duration, bypassForceCoalesce bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if maxAge < 0 {
		maxAge = HealthySessionAge
	}
	if s.State() == StateClosed {
		return ErrSessionClosed
	}

	// 串行化重建决策：并发调用方排队，后进入者会看到刚重建好的新连接。
	// 使用可取消的锁：等待期间调用方 ctx 到期应立即返回，而不是排在
	// 另一次最长 60 秒的重建后面。
	if err := s.rebuildMu.Lock(ctx); err != nil {
		return err
	}
	defer s.rebuildMu.Unlock()

	// 状态机正在自行恢复时先等它完成，不把「重连中」暴露成未连接。
	if st := s.State(); st != StateActive {
		if !st.IsRecovering() {
			return ErrNotConnected
		}
		waitCtx, waitCancel := context.WithTimeout(ctx, sessionActiveWait)
		waitErr := s.AwaitActive(waitCtx)
		waitCancel()
		if waitErr != nil {
			if errors.Is(waitErr, context.DeadlineExceeded) && ctx.Err() == nil {
				return ErrNotConnected
			}
			return waitErr
		}
	}

	since := s.ConnectionSince()
	age := time.Duration(0)
	if !since.IsZero() {
		age = time.Since(since)
	}
	if maxAge == 0 {
		// 强制重建合并窗口：距任意一次主动重建不足 90 秒时直接复用。
		// 业务静默丢包会触发多个例程各自请求强制重建；刚重建过的会话仍然
		// 年轻，拆掉再登录只会撞上网关释放窗口，形成反复重连。
		if !bypassForceCoalesce {
			if last := s.lastIntentionalRebuild.Load(); last != 0 {
				if time.Since(time.Unix(0, last)) < forceRebuildCoalesce {
					return nil
				}
			}
		}
	} else if age <= maxAge {
		return nil
	}

	slog.Info("会话已超过健康窗口，主动重建后再执行重型玩法",
		"role_id", s.cfg.RoleID,
		"age", age.Round(time.Second),
		"max_age", maxAge,
	)
	genBeforeRefresh := s.ConnectionGeneration()
	// 主动重建前先换票：旧票据在服务端释放旧会话前往往无法立刻重新登录，
	// 实测会连续 3 次握手超时、约 80 秒后才由自愈管道换票成功。
	if s.refreshCredentials(ctx) {
		slog.Info("重建会话前已换取新凭据", "role_id", s.cfg.RoleID)
	}

	// 若换票期间底层已自然断线并进入新一代连接，直接等待该新连接激活，避免误拆刚建好的连接。
	if s.ConnectionGeneration() > genBeforeRefresh {
		waitCtx, waitCancel := context.WithTimeout(ctx, sessionActiveWait)
		waitErr := s.AwaitActive(waitCtx)
		waitCancel()
		if waitErr != nil {
			if errors.Is(waitErr, context.DeadlineExceeded) && ctx.Err() == nil {
				return ErrNotConnected
			}
			return waitErr
		}
		// 记录任意一次主动重建的完成时刻，供后续强制重建合并。
		s.noteContextReset(ctx)
		s.lastIntentionalRebuild.Store(time.Now().UnixNano())
		return nil
	}

	// 换票期间旧连接可能已自然断线（EOF），自愈管道正在拨号/握手；此时
	// 再 ReconnectNow 会取消正在握手的新连接，报 "connection closed during
	// login handshake: client: session is not active"（2026-11-30 12:26
	// 实测：换票后 3 次握手失败约 26 秒）。连接代际只有在 Active 后才递增，
	// 上面的代际判断覆盖不到握手中的连接，这里按状态机再兜底一次。
	if st := s.State(); st != StateActive {
		if !st.IsRecovering() {
			return ErrNotConnected
		}
		waitCtx, waitCancel := context.WithTimeout(ctx, sessionActiveWait)
		waitErr := s.AwaitActive(waitCtx)
		waitCancel()
		if waitErr != nil {
			if errors.Is(waitErr, context.DeadlineExceeded) && ctx.Err() == nil {
				return ErrNotConnected
			}
			return waitErr
		}
		// 记录任意一次主动重建的完成时刻，供后续强制重建合并。
		s.noteContextReset(ctx)
		s.lastIntentionalRebuild.Store(time.Now().UnixNano())
		return nil
	}

	// 先断开常驻跨服辅助连接再拆主服 TCP，让网关更早释放旧会话槽位。
	s.suspendCrossSession()
	gen := s.ConnectionGeneration()
	s.ReconnectNow()

	waitCtx, waitCancel := context.WithTimeout(ctx, sessionActiveWait)
	defer waitCancel()
	for {
		s.stateMu.RLock()
		st, ch := s.state, s.stateCh
		s.stateMu.RUnlock()

		if s.ConnectionGeneration() > gen && st == StateActive {
			// 以「重建完成」时刻为准合并紧随其后的强制重建请求。
			s.noteContextReset(ctx)
			s.lastIntentionalRebuild.Store(time.Now().UnixNano())
			return nil
		}
		if st == StateClosed {
			return ErrSessionClosed
		}
		select {
		case <-waitCtx.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrNotConnected
		case <-ch:
		}
	}
}

// refreshCredentials 在主动重建会话前换取新的平台凭据，返回是否执行了换票。
//
// 使用 credRefreshCallMu 与 runLoop 串行化外部换票调用，避免并发重复 Web 登录。
func (s *RoleSession) refreshCredentials(ctx context.Context) bool {
	s.cfgMu.RLock()
	hasRefresher := s.cfg.RefreshCredentials != nil
	s.cfgMu.RUnlock()
	if !hasRefresher {
		return false
	}

	if err := s.credRefreshCallMu.Lock(ctx); err != nil {
		return false
	}
	defer s.credRefreshCallMu.Unlock()

	// 主动重建时若当前票据已被登录消费 (ticketConsumed)，必须立即换取新票；
	// 尚未消费的新票据保留 10 秒防抖，避免同一次重建流程里重复登录。
	s.credRefreshMu.Lock()
	recent := !s.ticketConsumed && time.Since(s.lastCredRefresh) < 10*time.Second
	s.credRefreshMu.Unlock()
	if recent {
		return false
	}
	if err := s.runRefreshCredentials(ctx); err != nil {
		slog.Warn("重建会话前换票未成功，继续使用现有凭据", "role_id", s.cfg.RoleID, "error", err)
		return false
	}
	s.markCredentialRefreshed()
	return true
}

// SetLastActionID 手动设置最后一次向对端发送的协议 ActionID。
func (s *RoleSession) SetLastActionID(actionID uint32) {
	s.prevAct.SetManualLastSent(actionID)
}

// LastRxActionID 获取最后一次收到的网关包 ActionID（含推送与心跳回包）。
// 仅用于诊断；业务 PrevAct 链应使用 LastBusinessActionID。
func (s *RoleSession) LastRxActionID() uint32 {
	return s.prevAct.LastRx()
}

// RecentRxActionIDs 返回最近收到的网关包 ActionID 环形缓冲（按时间先后，最新在末尾）。
// 仅用于断链诊断：探针可在 EOF 时倒查服务端断链前最后送达的推送/回包。
func (s *RoleSession) RecentRxActionIDs() []uint32 {
	return s.prevAct.RecentRx()
}

// LastAckActionID 获取最后一次收到服务端回包的业务 ActionID。
// 用于需要与服务端 PrevAct 链严格对齐的协议锚点。
func (s *RoleSession) LastAckActionID() uint32 {
	return s.prevAct.LastAck()
}

// activeTransportForWrite 校验会话状态并返回当前可写入的传输实例。
// 仅允许 Active（业务发包）和 Authenticating（握手发包）状态写入。
func (s *RoleSession) activeTransportForWrite() (*connTransport, error) {
	st := s.State()
	if st == StateClosed {
		return nil, ErrSessionClosed
	}
	if st != StateActive && st != StateAuthenticating {
		return nil, ErrNotConnected
	}
	t := s.currentTransport()
	if t == nil {
		return nil, ErrNotConnected
	}
	return t, nil
}

// Send 向对端发送一个未压缩协议封包（按封包的 PrevActMode 填充尾链）。
func (s *RoleSession) Send(p *protocol.Packet) error {
	if p == nil {
		return fmt.Errorf("client: cannot send nil packet")
	}
	t, err := s.activeTransportForWrite()
	if err != nil {
		return err
	}
	return s.sendOnTransport(context.Background(), t, p)
}

// sendOnTransport 在一代固定连接上完成 PrevAct 填充与写入。
// ctx 只约束本次写操作的截止时间（取 ctx deadline 与 10s 写超时的较小者）。
func (s *RoleSession) sendOnTransport(ctx context.Context, t *connTransport, p *protocol.Packet) error {
	var stamped *protocol.Packet
	if err := t.writeLocked(ctx, func(conn net.Conn) error {
		stamped = s.prevAct.StampPayload(p)
		if err := protocol.WritePacket(conn, stamped); err != nil {
			return err
		}
		if stamped != nil {
			s.lastSendTime.Store(time.Now().UnixNano())
			s.prevAct.RecordSent(stamped.ActionID)
			s.contextLedger.record(routineID(ctx), stamped.ActionID)
		}
		return nil
	}); err != nil {
		return err
	}
	if stamped != nil {
		slog.Debug("发送网关请求", "role_id", s.cfg.RoleID, "action_id", fmt.Sprintf("0x%08X (Mod %d, Act %d)", stamped.ActionID, stamped.ActionID>>16, stamped.ActionID&0xFFFF), "payload_hex", hex.EncodeToString(stamped.Payload))
	}
	return nil
}

// SendVerbatim 发送已按线格式编码好的业务封包：不追加或覆盖 PrevAct 尾链，
// 但仍按普通业务动作推进尾链状态与 lastSendTime。
//
// 少数官方动作的末 4 字节是业务参数而非 PrevAct（如剧情副本 4/24 的
// 0x02F80001），不能用常规 Send 的自动尾链填充。
func (s *RoleSession) SendVerbatim(p *protocol.Packet) error {
	if p == nil {
		return fmt.Errorf("client: cannot send nil packet")
	}
	t, err := s.activeTransportForWrite()
	if err != nil {
		return err
	}
	if err := t.writeLocked(context.Background(), func(conn net.Conn) error {
		if err := protocol.WritePacket(conn, p); err != nil {
			return err
		}
		if p != nil {
			s.lastSendTime.Store(time.Now().UnixNano())
			s.prevAct.RecordSent(p.ActionID)
			s.contextLedger.record("unknown", p.ActionID)
		}
		return nil
	}); err != nil {
		return err
	}
	if p != nil {
		slog.Debug("发送网关请求(verbatim)", "role_id", s.cfg.RoleID,
			"action_id", fmt.Sprintf("0x%08X", p.ActionID),
			"payload_hex", hex.EncodeToString(p.Payload))
	}
	return nil
}

// SendCompressed 向对端发送经 zlib 压缩的协议封包。
//
// 压缩帧的末 4 字节不是 PrevAct，会话层无法填充/校验尾链；因此它只推进
// 发送时间与 lastSent，不推进 lastBusiness（避免把无尾链语义的帧当成业务锚点）。
// 仅用于非业务尾链帧；业务请求请使用 Send / Call。
func (s *RoleSession) SendCompressed(p *protocol.Packet) error {
	if p == nil {
		return fmt.Errorf("client: cannot send nil packet")
	}
	t, err := s.activeTransportForWrite()
	if err != nil {
		return err
	}
	return t.writeLocked(context.Background(), func(conn net.Conn) error {
		if err := protocol.WriteCompressedPacket(conn, p); err != nil {
			return err
		}
		s.lastSendTime.Store(time.Now().UnixNano())
		s.prevAct.RecordSentUnstamped(p.ActionID)
		s.contextLedger.record("unknown", p.ActionID)
		return nil
	})
}

// SendRaw 向对端直接写入原始字节切片 (并发安全加锁)。
//
// 调用方自行负责线格式与 PrevAct；会话层只推进发送时间与 lastSent，
// 不把它当作业务锚点（避免无尾链/自定义尾链帧污染后续自动 PrevAct）。
func (s *RoleSession) SendRaw(data []byte) error {
	t, err := s.activeTransportForWrite()
	if err != nil {
		return err
	}
	return t.writeLocked(context.Background(), func(conn net.Conn) error {
		if _, err := conn.Write(data); err != nil {
			return err
		}
		s.lastSendTime.Store(time.Now().UnixNano())
		if len(data) >= 8 {
			actID := binary.BigEndian.Uint32(data[4:8])
			s.prevAct.RecordSentUnstamped(actID)
			s.contextLedger.record("unknown", actID)
		}
		return nil
	})
}

// closeCurrentConn 关闭并摘除当前代连接，返回是否确实关闭了一条活动连接。
// 返回值用于 ReconnectNow 判断是否应置位「主动重建」标记：没有连接可关时
// 置位会留下残留标记，污染后续真实被动断线的分类。
func (s *RoleSession) closeCurrentConn() bool {
	s.transportMu.Lock()
	t := s.transport
	s.transport = nil
	s.transportMu.Unlock()
	if t != nil {
		t.close()
		return true
	}
	return false
}

// ReconnectNow 主动断开当前连接，触发状态机按原配置重新登录。
//
// 用途：服务端会话上下文被污染后（例如 852/16 被丢弃），后续 Mod 4 请求会
// 持续被静默丢弃，客户端无法在同一连接内恢复；重连可获取全新的会话上下文。
// 重连由 runLoop 自行完成（含凭据自愈），调用方只需等待会话重新激活。
func (s *RoleSession) ReconnectNow() {
	if st := s.State(); st == StateClosed || st == StatePaused {
		return
	}
	// 先置位再关连接：读循环可能在 closeCurrentConn 返回前就报告错误，
	// 必须让它看到 intentional 标记，才会走「主动重建」而非失败退避路径。
	s.intentionalReconnect.Store(true)
	if !s.closeCurrentConn() {
		// 当前处于重连退避/握手阶段，没有连接可拆。立即清除标记，否则它会
		// 残留到下一次真实被动断线，把后者误判为主动重建（清零退避计数、
		// 不计被动断线、额外等待释放窗口）。
		s.intentionalReconnect.Store(false)
		return
	}
	slog.Info("主动断开连接以重建服务端会话上下文", "role_id", s.cfg.RoleID)
	s.intentionalReconnects.Add(1)
}

// NotifyNetworkChanged 通知底层网络环境发生切换（如 Android Wi-Fi/5G 切换或 macOS 休眠唤醒）。
// 当会话处于活跃态且连接已存活超过 5 秒时，主动触发优雅重连，避免半开 TCP 僵死。
func (s *RoleSession) NotifyNetworkChanged() {
	if s == nil || s.State() != StateActive {
		return
	}
	if since := s.ConnectionSince(); !since.IsZero() && time.Since(since) < 5*time.Second {
		return
	}
	slog.Info("收到网络环境变化通知，触发主动重连以刷新会话", "role_id", s.RoleID())
	s.ReconnectNow()
}

// ForceCredentialRefresh 绕过冷却窗口立即执行一次动态凭据刷新（用于外部热更新心动 Cookie）。
// 调用成功后会重置换票退避计数；由调用方决定随后执行 Start 或 ReconnectNow。
func (s *RoleSession) ForceCredentialRefresh(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.cfgMu.RLock()
	hasRefresher := s.cfg.RefreshCredentials != nil
	s.cfgMu.RUnlock()
	if !hasRefresher {
		return nil
	}
	if err := s.credRefreshCallMu.Lock(ctx); err != nil {
		return err
	}
	err := s.runRefreshCredentials(ctx)
	if err == nil {
		s.markCredentialRefreshed()
	}
	s.credRefreshCallMu.Unlock()
	return err
}

func (s *RoleSession) runLoop() {
	defer s.wg.Done()
	// 无论从 ctx 取消、超过最大重连次数还是其它路径退出状态机，都必须执行
	// 幂等清理：跨服子会话关闭与 onAfterClose（恢复常驻跨服保活）不能被跳过。
	defer s.finalize()

	for {
		select {
		case <-s.ctx.Done():
			s.setState(StateClosed)
			return
		default:
		}

		attemptCtx, resumedFromPause, ok := s.waitWhilePaused()
		if !ok {
			return
		}
		if resumedFromPause {
			s.reconnectAttempts = 0
		}

		// 1. 若处于重连状态且配置了自愈回调，按需换取最新平台动态凭据。
		// 注意：普通 EOF 不应每次重连都重新 Web 登录——同一平台账号下多个角色
		// 共用一次登录态，频繁换票会把另一角色顶下线（2026-11-21 s0/s1 实测：
		// 一个角色的换票循环把另一个角色的握手持续顶掉，resultCode=2）。
		s.cfgMu.RLock()
		hasRefresher := s.cfg.RefreshCredentials != nil
		s.cfgMu.RUnlock()
		if s.State() == StateReconnecting && hasRefresher && s.shouldRefreshCredentials() {
			if err := s.credRefreshCallMu.Lock(attemptCtx); err != nil {
				if s.ctx.Err() != nil {
					// 会话 ctx 已取消：停机流程，直接结束状态机协程。
					s.setState(StateClosed)
					return
				}
				// 被用户 Pause 中断，回到循环顶部停泊。
				continue
			}
			if attemptCtx.Err() == nil && s.shouldRefreshCredentials() {
				slog.Info("正在通过自愈管道重新换取最新平台动态凭据...", "role_id", s.cfg.RoleID)
				if rErr := s.runRefreshCredentials(attemptCtx); rErr != nil {
					if attemptCtx.Err() == nil {
						slog.Warn("凭据自愈换票未成功", "role_id", s.cfg.RoleID, "error", rErr)
					}
				} else {
					s.markCredentialRefreshed()
					cfgNow := s.snapshotConfig()
					slog.Info("凭据自愈换票成功，已装载新动态凭据", "role_id", s.cfg.RoleID, "server_addr", cfgNow.ServerAddr)
				}
			}
			s.credRefreshCallMu.Unlock()
			if attemptCtx.Err() != nil {
				continue
			}
		}

		if s.State() != StateReconnecting {
			s.setState(StateConnecting)
		}
		// 同一角色的常驻跨服辅助连接在线时，网关会拒绝新的主服登录
		// （实测连续握手超时约 75 秒）。每次重连前先断开辅助连接，
		// 新连接激活后由 cross_keepalive 或 EnsureFreshConnection 重新建立。
		s.suspendCrossSession()
		if attemptCtx.Err() != nil {
			continue
		}
		cfgSnap := s.snapshotConfig()
		conn, err := cfgSnap.Dialer(attemptCtx, "tcp", cfgSnap.ServerAddr)
		if err != nil {
			if attemptCtx.Err() != nil && s.ctx.Err() == nil {
				continue
			}
			if !s.handleConnectFailure(attemptCtx, err) {
				return
			}
			continue
		}

		s.stateMu.RLock()
		isClosingOrClosed := s.state == StateClosed || s.closing
		isPaused := s.paused
		s.stateMu.RUnlock()
		if isClosingOrClosed {
			_ = conn.Close()
			return
		}
		if isPaused || attemptCtx.Err() != nil {
			_ = conn.Close()
			continue
		}

		t := newConnTransport(attemptCtx, conn, s.cfg.RoleID)

		// 先切换到 Authenticating 再暴露新 transport，确保 Send() 不会在 Connecting/Reconnecting
		// 态看到新连接。
		s.setState(StateAuthenticating)

		nowNano := time.Now().UnixNano()
		s.transportMu.Lock()
		s.transport = t
		s.connGeneration.Add(1)
		s.connSince.Store(nowNano)
		s.lastRxTime.Store(nowNano)
		// 新连接的 PrevAct 链在服务端从零开始，必须清掉上一条连接的全部锚点状态。
		s.prevAct.Reset()
		// 全量资产同步标志按连接计算：新连接握手步 4 成功前保持 false。
		s.playerStateSynced.Store(false)
		s.transportMu.Unlock()
		// 新连接建立后立即解除 0/6 与 127/0 失败退避，保留已缓存的开放/终结状态（二者均单调递增）。
		s.functionMu.Lock()
		s.functionRetryAfter = time.Time{}
		s.functionMu.Unlock()
		s.functionEndMu.Lock()
		s.functionEndRetryAfter = time.Time{}
		s.functionEndMu.Unlock()

		// 2. 启动本代连接的读循环
		t.startReadLoop(func(pkt *protocol.Packet) {
			s.lastRxTime.Store(time.Now().UnixNano())
			s.prevAct.RecordRx(pkt.ActionID)
			s.dispatchPacket(t, pkt)
		})

		// 3. 执行认证握手
		if cfgSnap.Authenticator != nil {
			if err := cfgSnap.Authenticator(s); err != nil {
				s.closeTransport(t)
				t.waitReadDone()
				if attemptCtx.Err() != nil && s.ctx.Err() == nil {
					// 认证期间被用户 Pause 中断，直接回到停泊态，不计入握手失败或退避。
					continue
				}
				slog.Info("角色身份认证失败", "role_id", s.cfg.RoleID, "error", err)
				if s.intentionalReconnect.Swap(false) {
					s.reconnectAttempts = 0
					s.setState(StateReconnecting)
					// 与 runActiveSession 的主动重建路径保持一致：网关需要时间
					// 释放旧会话，立即重拨会被 5 秒后的 EOF 踢断新握手。
					if !s.waitIntentionalReconnectGrace(attemptCtx) {
						return
					}
					continue
				}
				s.handshakeFailures.Add(1)
				s.recordDisconnectReason(err)
				if !s.handleConnectFailure(attemptCtx, err) {
					return
				}
				continue
			}
		}

		// 激活前最后校验：避免握手刚完成瞬间已被 Pause 或 Close 仍错切入 StateActive。
		s.stateMu.RLock()
		closedBeforeActive := s.state == StateClosed || s.closing || s.ctx.Err() != nil
		pausedBeforeActive := s.paused || attemptCtx.Err() != nil
		s.stateMu.RUnlock()
		if closedBeforeActive || pausedBeforeActive {
			s.closeTransport(t)
			t.waitReadDone()
			if closedBeforeActive {
				s.setState(StateClosed)
				return
			}
			continue
		}

		// 4. 激活会话状态
		s.markTicketConsumed()
		s.setState(StateActive)
		// 无论此前是否残留主动重建标记，新连接已经激活，标记的使命结束。
		// 保留到下一次被动断线会把后者误判为主动重建。
		s.intentionalReconnect.Store(false)
		s.dropStaleCrossSession()
		s.dropStaleThreeWorldSession()

		// 5. 运行激活态心跳保活与异常等待
		if !s.runActiveSession(attemptCtx, t) {
			return
		}
	}
}

func (s *RoleSession) closeTransport(t *connTransport) {
	s.transportMu.Lock()
	if s.transport == t {
		s.transport = nil
	}
	s.transportMu.Unlock()
	if t != nil {
		t.close()
	}
}

// reconnectWait 在指数退避基础上，针对「登录握手超时」给出更长的等待。
//
// 网关在旧会话未释放时仍会接受 TCP 连接，但对 login 请求 15 秒内不回包；
// 2026-11-22 实测断线后立即重连会连续触发 3~4 次握手超时（每次 15 秒），
// 既拖慢恢复又增加登录频次。这里对握手超时至少等待 sessionReleaseWait，
// 让服务端先释放旧会话，再发起下一次登录。
func reconnectWait(err error, attempt int, base time.Duration) time.Duration {
	wait := nextReconnectDelay(attempt, base)
	// 握手超时与“握手被网关断开”都说明旧会话仍未释放：至少等一个释放窗口
	// 再重拨，避免在服务端拒绝窗口内反复登录（每次都被立即断开）。
	releaseNeeded := errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrLoginHandshakeClosed)
	if releaseNeeded && wait < sessionReleaseWait {
		wait = sessionReleaseWait
	}
	return wait
}

// nextReconnectDelay 计算第 attempt 次连续重连失败后的等待时长。
//
// base 为配置的 ReconnectInterval；前置指数退避（×1/2/4/8/16），
// 常规上限 30 秒；连续失败达到 reconnectLongBackoffAfter 次后上限放宽到 5 分钟。
func nextReconnectDelay(attempt int, base time.Duration) time.Duration {
	if base <= 0 {
		base = 2 * time.Second
	}
	if attempt < 1 {
		attempt = 1
	}
	if attempt >= reconnectLongBackoffAfter {
		return reconnectLongBackoff
	}
	multiplier := 1
	if attempt > 1 {
		multiplier = 1 << min(attempt-1, 4)
	}
	wait := base * time.Duration(multiplier)
	if wait > 30*time.Second {
		wait = 30 * time.Second
	}
	return wait
}

const consumedTicketRefreshCooldown = 15 * time.Second

// shouldRefreshCredentials 判断本次重连前是否需要重新向平台换票。
//
//   - 服务端要求选角：不换票；
//   - 当前一次性网关票据已被成功登录消费过 (ticketConsumed)：经短防抖 (15s) 后立即换票，
//     避免复用已消费票据连续触发 2~3 次 15 秒握手超时（约 75 秒断线空窗）；
//   - 未消费过的票据：受 minCredentialRefreshInterval 与连续失败阈值保护。
func (s *RoleSession) shouldRefreshCredentials() bool {
	s.credRefreshMu.Lock()
	since := time.Since(s.lastCredRefresh)
	failures := s.failuresSinceRefresh
	lastErr := s.lastConnectErr
	consumed := s.ticketConsumed
	s.credRefreshMu.Unlock()

	// 服务端要求选角：短时间内不重复换票；但满 10 分钟低频复查周期后，
	// 此前 0/0 返回 FIRST_TIME 时已消费掉一次性 Hash 票据，此时需换新票避免
	// 每次复查必多触发一次 ErrLoginHandshakeClosed 死连接拨号。
	if errors.Is(lastErr, ErrRoleSelectionRequired) {
		return since >= roleSelectionRetryInterval
	}
	if consumed && since >= consumedTicketRefreshCooldown {
		return true
	}
	// 登录握手阶段已被网关主动踢断（如先前的 0/0 超时导致服务端已消费该一次性票据，
	// 后续重连在 5s 内反复收到 ErrLoginHandshakeClosed），累计失败 >= 2 且超过 15s
	// 短防抖后立即换取新票，避免在 2 分钟保护期内持续复用失效票据。
	if failures >= 2 && errors.Is(lastErr, ErrLoginHandshakeClosed) && since >= consumedTicketRefreshCooldown {
		return true
	}
	if since < minCredentialRefreshInterval {
		return false
	}
	if errors.Is(lastErr, ErrAuthRejected) {
		return true
	}
	return failures >= credentialRefreshFailureThreshold
}

// markTicketConsumed 标记当前一次性登录票据已被网关认证消费。
func (s *RoleSession) markTicketConsumed() {
	s.credRefreshMu.Lock()
	s.ticketConsumed = true
	s.credRefreshMu.Unlock()
}

// markCredentialRefreshed 记录一次成功的 Web 换票。
func (s *RoleSession) markCredentialRefreshed() {
	s.credRefreshMu.Lock()
	s.lastCredRefresh = time.Now()
	s.failuresSinceRefresh = 0
	s.lastConnectErr = nil
	s.ticketConsumed = false
	s.credRefreshMu.Unlock()
}

// noteConnectFailure 记录连接失败原因，供换票节流策略判断。
func (s *RoleSession) noteConnectFailure(err error) {
	s.credRefreshMu.Lock()
	s.failuresSinceRefresh++
	s.lastConnectErr = err
	s.credRefreshMu.Unlock()
}

func (s *RoleSession) handleConnectFailure(attemptCtx context.Context, err error) bool {
	select {
	case <-s.ctx.Done():
		s.setState(StateClosed)
		return false
	default:
	}

	s.reconnectAttempts++
	s.noteConnectFailure(err)
	serverAddr := s.serverAddr()
	if s.cfg.MaxReconnectAttempts > 0 && s.reconnectAttempts >= s.cfg.MaxReconnectAttempts {
		slog.Error("超过最大重连尝试次数，会话终止",
			"role_id", s.cfg.RoleID,
			"server_addr", serverAddr,
			"attempts", s.reconnectAttempts,
			"error", err,
		)
		s.setState(StateClosed)
		return false
	}

	s.setState(StateReconnecting)

	// 计算指数退避等待时间：从 ReconnectInterval 开始递增。
	// 前 10 次重试上限 30 秒（网关短暂抖动/跨服切换常见）；
	// 连续 10 次以上仍失败时说明不是瞬时故障（例如服务端持续拒绝握手、
	// 风控限流），把上限拉到 5 分钟，避免每 30 秒反复登录触发更强风控。
	waitDuration := reconnectWait(err, s.reconnectAttempts, s.cfg.ReconnectInterval)
	// 服务端要求选择/创建角色：这是需要用户人工处理的状态，30 秒重试毫无意义，
	// 固定按 10 分钟低频复查（用户可能在官方客户端选好角色后自动恢复）。
	if errors.Is(err, ErrRoleSelectionRequired) {
		waitDuration = roleSelectionRetryInterval
		slog.Warn("服务端要求选择/创建角色，自动化不会创建角色；请在官方客户端选定角色后等待自动重连",
			"role_id", s.cfg.RoleID,
			"server_addr", serverAddr,
			"retry_in", waitDuration,
		)
	}

	slog.Info("网络连接中断，等待重连",
		"role_id", s.cfg.RoleID,
		"server_addr", serverAddr,
		"attempts", s.reconnectAttempts,
		"retry_in", waitDuration,
		"error", err,
	)

	timer := time.NewTimer(waitDuration)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		s.setState(StateClosed)
		return false
	case <-attemptCtx.Done():
		// 退避期间收到 Pause，立刻退出等待并返回顶部停泊。
		return true
	case <-timer.C:
		return true
	}
}

func (s *RoleSession) runActiveSession(attemptCtx context.Context, t *connTransport) bool {
	var tickCh <-chan time.Time
	if s.cfg.HeartbeatInterval > 0 {
		ticker := time.NewTicker(s.cfg.HeartbeatInterval)
		defer ticker.Stop()
		tickCh = ticker.C
	}

	// 连接若能持续稳定超过 10 秒（避开网关 5s 未鉴权断链熔断期），重置重连计数
	stableTimer := time.NewTimer(10 * time.Second)
	defer stableTimer.Stop()

	for {
		select {
		case <-s.ctx.Done():
			s.closeTransport(t)
			// 这里不能 waitReadDone：若 Close 是由读循环上的包回调（handler /
			// packetObserver）触发的，读循环正阻塞在该回调里，等待它会自锁
			// （Close → wg.Wait → runLoop → waitReadDone → 读循环 → Close）。
			// 会话正在销毁，无需保证旧读循环先于新连接退出；连接关闭后读循环
			// 最迟在回调返回时自行退出。
			s.setState(StateClosed)
			return false

		case <-attemptCtx.Done():
			s.closeTransport(t)
			if s.ctx.Err() != nil {
				s.setState(StateClosed)
				return false
			}
			t.waitReadDone()
			s.suspendCrossSession()
			return true

		case <-stableTimer.C:
			// 连接已稳定存活，重置异常重试计数
			s.reconnectAttempts = 0
			s.credRefreshMu.Lock()
			s.failuresSinceRefresh = 0
			s.lastConnectErr = nil
			s.credRefreshMu.Unlock()

		case err := <-t.readErrCh:
			s.closeTransport(t)
			t.waitReadDone()
			if attemptCtx.Err() != nil && s.ctx.Err() == nil {
				s.suspendCrossSession()
				return true
			}
			slog.Info("网络读取循环退出", "role_id", s.cfg.RoleID, "error", err)
			// 主动重建（ReconnectNow / EnsureFreshConnection）不计入失败计数并清零旧计数；
			// 真实网关留出短暂释放窗口，避免 0ms 立即重拨撞上旧会话未释放而被 EOF。
			if s.intentionalReconnect.Swap(false) {
				s.reconnectAttempts = 0
				s.setState(StateReconnecting)
				return s.waitIntentionalReconnectGrace(attemptCtx)
			}
			s.passiveDisconnects.Add(1)
			s.recordDisconnectReason(err)
			return s.handleConnectFailure(attemptCtx, err)

		case <-tickCh:
			// 半开僵尸连接检测：空闲期长时间未收到任何下行包且无在途业务请求时，
			// 发送一次无害必回包只读探针 (0/6)，超时即判定半开连接并立即触发重连。
			if s.cfg.StaleProbeInterval > 0 && !t.hasPending() {
				if lastRx := s.LastRxTime(); !lastRx.IsZero() && time.Since(lastRx) >= s.cfg.StaleProbeInterval {
					probeCtx, probeCancel := context.WithTimeout(attemptCtx, s.cfg.HeartbeatTimeout)
					_, probeErr := s.Call(
						probeCtx,
						protocol.BuildGetPlayerFunctionsPacket(s.LastBusinessActionID()),
						protocol.ActionIDPlayerGetFunctions,
					)
					probeCancel()
					if probeErr != nil {
						s.closeTransport(t)
						t.waitReadDone()
						if attemptCtx.Err() != nil && s.ctx.Err() == nil {
							s.suspendCrossSession()
							return true
						}
						slog.Warn("半开连接活性探针无回包，主动断开重连",
							"role_id", s.cfg.RoleID,
							"idle_rx", time.Since(lastRx).Round(time.Second),
							"error", probeErr,
						)
						if s.intentionalReconnect.Swap(false) {
							s.reconnectAttempts = 0
							s.setState(StateReconnecting)
							return s.waitIntentionalReconnectGrace(attemptCtx)
						}
						s.staleProbeTriggers.Add(1)
						s.passiveDisconnects.Add(1)
						s.recordDisconnectReason(ErrStaleConnection)
						// 传入 ErrStaleConnection 而非原始 context.DeadlineExceeded，
						// 避免被 reconnectWait 误判为「登录握手超时」而强等 20s。
						return s.handleConnectFailure(attemptCtx, ErrStaleConnection)
					}
					continue
				}
			}

			// 仅在真实空闲期（距上次发包超过心跳间隔）才发送保活包（默认 0/22 server_time + 4B tmpBuff）：
			//   - 常规业务请求 (< HeartbeatInterval) 期间不会插入保活包；
			//   - 0/22 为官方正常只读协议，既刷新 lastRxTime 又严格推进 tmpBuff，不污染连接；
			//   - 若遇到长超时静默丢包 (> HeartbeatInterval)，仍允许发送保活包，避免连接被中间件/网关回收。
			lastSend := time.Unix(0, s.lastSendTime.Load())
			if time.Since(lastSend) < s.cfg.HeartbeatInterval {
				continue
			}

			heartbeat := protocol.NewPacket(s.cfg.HeartbeatActionID, nil)
			if err := s.Send(heartbeat); err != nil {
				s.closeTransport(t)
				t.waitReadDone()
				if attemptCtx.Err() != nil && s.ctx.Err() == nil {
					s.suspendCrossSession()
					return true
				}
				slog.Warn("发送心跳失败", "role_id", s.cfg.RoleID, "error", err)
				if s.intentionalReconnect.Swap(false) {
					s.reconnectAttempts = 0
					s.setState(StateReconnecting)
					return s.waitIntentionalReconnectGrace(attemptCtx)
				}
				s.passiveDisconnects.Add(1)
				s.recordDisconnectReason(err)
				return s.handleConnectFailure(attemptCtx, err)
			}
		}
	}
}

func (s *RoleSession) waitIntentionalReconnectGrace(attemptCtx context.Context) bool {
	if s.isCustomDialer || intentionalReconnectGrace <= 0 {
		return true
	}
	timer := time.NewTimer(intentionalReconnectGrace)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		s.setState(StateClosed)
		return false
	case <-attemptCtx.Done():
		return true
	case <-timer.C:
		return true
	}
}

func (s *RoleSession) dispatchPacket(t *connTransport, pkt *protocol.Packet) {
	if t != nil && t.deliverPending(pkt) {
		// 只有真正被服务端处理并回包的非心跳业务动作才推进确认锚点并解除失步标记。
		s.prevAct.RecordAck(pkt.ActionID)
	}

	s.handlerMu.RLock()
	observer := s.packetObserver
	var handlers []func(*protocol.Packet)
	if list := s.handlers[pkt.ActionID]; len(list) > 0 {
		handlers = make([]func(*protocol.Packet), len(list))
		copy(handlers, list)
	}
	s.handlerMu.RUnlock()

	if observer != nil {
		s.invokePacketCallback("observer", observer, pkt)
	}
	for _, h := range handlers {
		s.invokePacketCallback("handler", h, pkt)
	}
}

// invokePacketCallback 在读循环 goroutine 上隔离单个回包回调的 panic。
//
// 未隔离时，一个解析异常就会打挂整个进程（所有区服角色一起退出），违背
// 「单角色故障隔离」原则；隔离后仅记录堆栈，读循环继续处理后续回包。
func (s *RoleSession) invokePacketCallback(label string, fn func(*protocol.Packet), pkt *protocol.Packet) {
	defer func() {
		if r := recover(); r != nil {
			actionID := uint32(0)
			if pkt != nil {
				actionID = pkt.ActionID
			}
			slog.Error("网关回包回调发生 panic，已隔离",
				"role_id", s.cfg.RoleID,
				"callback", label,
				"action_id", fmt.Sprintf("0x%08X", actionID),
				"panic", r,
				"stack", string(debug.Stack()),
			)
		}
	}()
	fn(pkt)
}
