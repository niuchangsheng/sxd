// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// @author Ateng
// @since 2026-11-02
package client

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// crossServerMaxReconnectAttempts 临时仙界跨服城镇会话的最大建连尝试次数。
const crossServerMaxReconnectAttempts = 2

// CrossKeepaliveMinMainAge 主服连接至少存活该时长后，才恢复/建立常驻跨服辅助连接。
//
// 严格 tmpBuff 修复后，重型玩法不再以 30s 节奏拆毁主服连接；保留 25 秒冷却既避开
// 启动瞬间握手期，又能在 5 分钟墙钟扫描点前稳定拉起常驻 8219/8480 辅助连接。
const CrossKeepaliveMinMainAge = 25 * time.Second

// FetchCrossServerCredentials 通过主服会话申请仙界跨服节点登录凭据 (Mod 96 Act 0)。
//
// 官方客户端在连接仙界节点前会先调用 Mod_StcLogin_Base.get_login_info 获取
// 跨服地址、一次性时间戳与验签串，随后在独立连接上执行 Mod_StLogin_Base.login。
//
// 96/0 是主服共享会话上的控制面请求，实测单次即可显著消耗服务端业务上下文
// （docs/research/context-polluter-bisect-recon.md）。业务例程禁止直接调用本方法，
// 请使用 OpenCrossServerSession / OpenCrossServerSessionWithTimeout；本方法仅供
// 跨服保活控制面与探针使用（契约测试会静态拦截例程中的直接引用）。
func (s *RoleSession) FetchCrossServerCredentials(ctx context.Context) (*protocol.StCrossServerInfo, error) {
	return s.fetchCrossServerCredentials(ctx, s.callTimeout(8*time.Second, 300*time.Millisecond))
}

// fetchCrossServerCredentials 是控制面 96/0 的唯一实现入口。
func (s *RoleSession) fetchCrossServerCredentials(ctx context.Context, timeout time.Duration) (*protocol.StCrossServerInfo, error) {
	s.noteControlCall(ctx)
	cCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pkt := protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil)
	resp, err := s.Call(cCtx, pkt, protocol.ActionIDStcLoginGetInfo)
	if err != nil {
		return nil, fmt.Errorf("client: 申请仙界跨服凭据失败: %w", err)
	}
	if resp == nil || len(resp.Payload) == 0 {
		return nil, fmt.Errorf("client: 仙界跨服凭据回包为空")
	}
	info, err := protocol.ParseStCrossServerInfo(resp.Payload)
	if err != nil {
		return nil, fmt.Errorf("client: 解析仙界跨服凭据失败: %w", err)
	}
	if info.Host == "" || info.Port == 0 || info.ServerName == "" || info.PassCode == "" {
		return nil, fmt.Errorf("client: 仙界跨服凭据不完整 (host=%q port=%d server=%q)",
			info.Host, info.Port, info.ServerName)
	}
	return info, nil
}

// dropStaleCrossSession 在主服会话重新建立新一代连接后清理旧代数的跨服辅助连接。
func (s *RoleSession) dropStaleCrossSession() {
	s.crossMu.Lock()
	var stale *RoleSession
	if s.crossSession != nil && s.crossParentGen != s.ConnectionGeneration() {
		stale = s.crossSession
		s.crossSession = nil
		s.crossParentGen = 0
	}
	s.crossMu.Unlock()
	if stale != nil {
		stale.Close()
	}
}

// suspendCrossSession 在临时进入仙界城镇前挂起常驻辅助连接，避免同一角色双 8219 连接互踢。
func (s *RoleSession) suspendCrossSession() {
	s.crossMu.Lock()
	cs := s.crossSession
	s.crossSession = nil
	s.crossParentGen = 0
	s.crossMu.Unlock()
	if cs != nil {
		cs.Close()
	}
}

// EnsureCrossSessionAlive 确保当前主服会话常驻一条仙界跨服辅助连接 (login-only + enter_st_channel)。
//
// 2026-11-25 抓包 (/tmp/daily.pcapng) 与 A/B 对照探针实测结论：
//   - 服务端每 5 分钟按墙钟扫描回收无跨服辅助连接的主服会话（纯主服 0/6、0/22、0/75
//     均在扫描点收到 EOF）；
//   - 对齐原版 Main.swf (View.as:16639 chatConnect)：登录 8219/8480 并加入仙界频道 (6/12)，
//     不调用 95/0 enter_town，既让主服持续免于 5 分钟扫描回收，又不改变主服城镇场景上下文；
//   - 当临时跨服城镇玩法正在执行 (crossTownActive) 时跳过，玩法退出时自动恢复。
func (s *RoleSession) EnsureCrossSessionAlive(ctx context.Context) error {
	if s == nil || s.State() != StateActive {
		return ErrNotConnected
	}
	if s.crossTownActive.Load() {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if routineID(ctx) == "unknown" {
		ctx = WithRoutineID(ctx, "cross_keepalive")
	}

	curGen := s.ConnectionGeneration()

	// 第一阶段：锁内只做状态判断与旧会话摘除，绝不做网络 I/O。
	s.crossMu.Lock()
	if s.crossTownActive.Load() {
		s.crossMu.Unlock()
		return nil
	}
	if s.crossSession != nil {
		if s.crossSession.State() == StateActive && s.crossParentGen == curGen {
			s.crossMu.Unlock()
			return nil
		}
		old := s.crossSession
		s.crossSession = nil
		s.crossParentGen = 0
		s.crossMu.Unlock()
		// 子会话 Close 会等待其自身状态机，必须在锁外执行。
		old.Close()
		s.crossMu.Lock()
	}
	if s.crossBuilding {
		// 另一调用方正在建连，完成后会提交；本次直接复用其结果。
		s.crossMu.Unlock()
		return nil
	}
	s.crossBuilding = true
	s.crossMu.Unlock()

	// 无论建连成功失败都要清除 building 标记。
	defer func() {
		s.crossMu.Lock()
		s.crossBuilding = false
		s.crossMu.Unlock()
	}()

	// 第二阶段：无锁建连（dial + 登录最长约 30s），不阻塞主服重连/关闭/观测。
	life := s.pauseContext()
	if life == nil {
		life = ctx
	}
	cred, err := s.FetchCrossServerCredentials(ctx)
	if err != nil {
		return fmt.Errorf("client: 申请常驻跨服凭据失败: %w", err)
	}
	cross, err := s.openCrossServerKeepaliveSession(life, ctx, cred)
	if err != nil {
		return fmt.Errorf("client: 建立常驻跨服会话失败: %w", err)
	}

	// 第三阶段：提交前重新校验代际与场景，建连期间主服可能已关闭/换代/进入跨服城镇。
	s.crossMu.Lock()
	discard := s.State() != StateActive ||
		s.ConnectionGeneration() != curGen ||
		s.crossTownActive.Load()
	if !discard && s.crossSession != nil && s.crossSession.State() == StateActive && s.crossParentGen == curGen {
		// 已有其它路径提交了同代常驻连接（防御性兜底）。
		discard = true
	}
	if !discard {
		s.crossSession = cross
		s.crossParentGen = curGen
	}
	s.crossMu.Unlock()

	if discard {
		cross.Close()
		return ErrNotConnected
	}
	slog.Info("跨服辅助会话已常驻",
		"role_id", s.cfg.RoleID, "cross_role_id", cross.RoleID())
	return nil
}

// KeepaliveBusinessRead 发送一次无害的业务读 (0/6 功能列表)。
func (s *RoleSession) KeepaliveBusinessRead(ctx context.Context) error {
	if s == nil || s.State() != StateActive {
		return ErrNotConnected
	}
	c, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	resp, err := s.Call(c, protocol.BuildGetPlayerFunctionsPacket(s.LastBusinessActionID()), protocol.ActionIDPlayerGetFunctions)
	if err != nil {
		return err
	}
	if resp == nil {
		return fmt.Errorf("client: 保活读无回包")
	}
	return nil
}

// HasCrossSession 返回当前是否存在激活中的常驻跨服辅助会话（诊断与单测用）。
func (s *RoleSession) HasCrossSession() bool {
	s.crossMu.Lock()
	defer s.crossMu.Unlock()
	return s.crossSession != nil && s.crossSession.State() != StateClosed
}

// OpenCrossServerSession 拉取仙界跨服凭据并建立已进入仙界城镇的独立会话。
//
// 返回的会话仅在调用方使用期间有效，调用方负责在结束后调用 Close；
// Close 时会自动发送 95/2 leave_town 清除跨服城镇状态，并在后台恢复常驻辅助连接。
func (s *RoleSession) OpenCrossServerSession(ctx context.Context) (*RoleSession, error) {
	return s.OpenCrossServerSessionWithTimeout(ctx, s.callTimeout(8*time.Second, 300*time.Millisecond))
}

// OpenCrossServerSessionWithTimeout 申请 96/0 凭据并建立跨服会话。
//
// credentialTimeout 只约束控制面 96/0 的等待时间（业务例程可传 2~3 秒快速失败），
// 会话登录/进城的超时仍由 ctx 决定。这是业务例程打开跨服会话的统一入口：
// 例程不应再直接调用 FetchCrossServerCredentials。
func (s *RoleSession) OpenCrossServerSessionWithTimeout(ctx context.Context, credentialTimeout time.Duration) (*RoleSession, error) {
	cred, err := s.fetchCrossServerCredentials(ctx, credentialTimeout)
	if err != nil {
		return nil, err
	}
	return s.OpenCrossServerSessionWithInfo(ctx, cred)
}

// OpenCrossServerSessionWithInfo 使用已获取的仙界跨服凭据建立已进城的独立会话。
func (s *RoleSession) OpenCrossServerSessionWithInfo(ctx context.Context, cred *protocol.StCrossServerInfo) (*RoleSession, error) {
	s.crossTownActive.Store(true)
	s.suspendCrossSession()

	cross, err := s.openCrossServerSession(ctx, ctx, cred, true)
	if err != nil {
		s.crossTownActive.Store(false)
		s.restoreCrossKeepalive()
		return nil, err
	}
	cross.onBeforeClose = func() {
		// 线上跨服 RTT 约 30ms；服务端多数场景不对 95/2 回复确认，
		// 400ms 既足以接住正常回包，又避免每次跨服收尾固定空等 2 秒。
		leaveTimeout := 400 * time.Millisecond
		if s.isCustomDialer {
			leaveTimeout = 50 * time.Millisecond
		}
		lCtx, cancel := context.WithTimeout(context.Background(), leaveTimeout)
		defer cancel()
		resp, lErr := cross.Call(lCtx, protocol.BuildStTownLeavePacket(), protocol.ActionIDStTownLeave)
		if lErr == nil && resp != nil {
			if code, pErr := protocol.ParseStTownLeaveResult(resp.Payload); pErr == nil && code != protocol.StTownResultTrue && code != protocol.StTownResultSuccess {
				slog.Debug("离开仙界城镇返回非成功码", "role_id", cross.RoleID(), "code", code)
			}
		} else if lErr != nil {
			slog.Debug("离开仙界城镇通知未收到确认", "role_id", cross.RoleID(), "err", lErr)
		}
	}
	cross.onAfterClose = func() {
		s.crossTownActive.Store(false)
		s.restoreCrossKeepalive()
	}
	// 子会话可能在 openChildSession 返回到这里之间已经自然终止；此时 runLoop
	// 的 finalize 已经执行过，但当时 onAfterClose 还是 nil。显式补一次清理，
	// 避免 crossTownActive 永久卡在 true。
	if cross.State() == StateClosed {
		cross.onAfterClose()
	}
	return cross, nil
}

// restoreCrossKeepalive 在临时跨服城镇会话关闭后同步恢复常驻跨服辅助连接（带短超时上限）。
// 同步执行可避免后台野协程与主调度器的下一个业务任务并发向主服发 96/0 破坏 PrevAct 链。
func (s *RoleSession) restoreCrossKeepalive() {
	if s == nil || s.isCustomDialer || s.State() != StateActive || s.ctx == nil {
		return
	}
	// 主服刚重建时先不恢复辅助连接：避免紧随其后的重型玩法重建主服时，
	// 又要在网关释放窗口内等待旧辅助会话（20~75s 握手被断）。
	// 周期巡检会在主服达到最小年龄后自动恢复。
	if since := s.ConnectionSince(); !since.IsZero() && time.Since(since) < CrossKeepaliveMinMainAge {
		slog.Debug("主服连接仍年轻，暂缓恢复常驻跨服辅助连接",
			"role_id", s.RoleID(), "conn_age", time.Since(since).Round(time.Second))
		return
	}
	rCtx, cancel := context.WithTimeout(WithRoutineID(s.pauseContext(), "cross_keepalive"), 8*time.Second)
	defer cancel()
	if err := s.EnsureCrossSessionAlive(rCtx); err != nil && s.ctx.Err() == nil {
		slog.Debug("跨服业务结束后恢复常驻辅助连接未成功，交由保活例程重试",
			"role_id", s.RoleID(), "err", err)
	}
}

// openCrossServerKeepaliveSession 建立仅完成登录与频道加入、不进入仙界城镇的常驻跨服连接。
func (s *RoleSession) openCrossServerKeepaliveSession(lifeCtx, waitCtx context.Context, cred *protocol.StCrossServerInfo) (*RoleSession, error) {
	return s.openCrossServerSession(lifeCtx, waitCtx, cred, false)
}

func (s *RoleSession) openCrossServerSession(lifeCtx, waitCtx context.Context, cred *protocol.StCrossServerInfo, enterTown bool) (*RoleSession, error) {
	if cred == nil {
		return nil, fmt.Errorf("client: 仙界跨服凭据为空")
	}

	var credMu sync.Mutex
	curCred := *cred

	cfg := s.snapshotConfig()
	cfg.RoleID = cfg.RoleID + "-st"
	cfg.ServerAddr = net.JoinHostPort(curCred.Host, strconv.Itoa(int(curCred.Port)))
	cfg.ServerID = curCred.ServerName
	cfg.Time1 = curCred.Time
	cfg.Hash1 = curCred.PassCode
	cfg.Hash = ""  // 强制走跨服分支
	cfg.Token = "" // 跨服登录不使用平台票据
	// 跨服子会话不发送主服 0/22 保活与 0/6 活性探针（跨服节点无 Mod_Player_Base 处理器，
	// 主服探针超时会误杀健康的常驻跨服辅助连接）。
	cfg.HeartbeatInterval = -1
	cfg.StaleProbeInterval = -1
	cfg.PlayerID = s.PlayerID()
	cfg.OriginNickName = s.OriginNickName()
	if enterTown {
		cfg.MaxReconnectAttempts = crossServerMaxReconnectAttempts
		cfg.RefreshCredentials = nil
	} else {
		// 常驻辅助连接随主会话无限自愈：8219 偶发 EOF 后自动向主服换取新一次性 PassCode。
		// 若主服此时存在在途业务请求 (hasPendingCalls)，跳过本次后台换票，避免 96/0 并发打断主服 PrevAct 链，
		// 交由主调度空隙的 cross_keepalive 干净重建。
		//
		// 已知残余竞态：hasPendingCalls 与随后的 Call 不是原子操作，仍存在极窄的
		// 「检查通过 → 业务请求挂起 → 96/0 插入」窗口。彻底修复需要主服 RPC 级的
		// 业务/控制面串行门闩（且不能阻塞心跳），成本较高；当前由 cross_keepalive
		// 在调度器串行上下文中的重建作为兜底。
		cfg.MaxReconnectAttempts = 0
		cfg.RefreshCredentials = func(c context.Context, sCfg *SessionConfig) error {
			if s.State() != StateActive || s.crossTownActive.Load() || s.hasPendingCalls() {
				return ErrNotConnected
			}
			fresh, fErr := s.FetchCrossServerCredentials(c)
			if fErr != nil {
				return fErr
			}
			credMu.Lock()
			curCred = *fresh
			credMu.Unlock()
			sCfg.ServerAddr = net.JoinHostPort(fresh.Host, strconv.Itoa(int(fresh.Port)))
			sCfg.ServerID = fresh.ServerName
			sCfg.Time1 = fresh.Time
			sCfg.Hash1 = fresh.PassCode
			return nil
		}
	}

	originNickName := cfg.OriginNickName
	if originNickName == "" {
		originNickName = s.RoleName()
	}
	cfg.Authenticator = func(cs *RoleSession) error {
		aCtx, cancel := context.WithTimeout(cs.ctx, 5*time.Second)
		defer cancel()

		credMu.Lock()
		activeCred := curCred
		credMu.Unlock()

		loginPkt, err := protocol.BuildStLoginPacket(protocol.StLoginRequest{
			ServerName:     activeCred.ServerName,
			PlayerID:       cfg.PlayerID,
			OriginNickName: originNickName,
			Time:           activeCred.Time,
			PassCode:       activeCred.PassCode,
		})
		if err != nil {
			return fmt.Errorf("client: 构造仙界跨服登录封包失败: %w", err)
		}
		loginResp, err := cs.Call(aCtx, loginPkt, protocol.ActionIDStLogin)
		if err != nil {
			return fmt.Errorf("client: 仙界跨服登录失败: %w", err)
		}
		loginRes, err := protocol.ParseStLoginResult(loginResp.Payload)
		if err != nil {
			return fmt.Errorf("client: 解析仙界跨服登录回包失败: %w", err)
		}
		if loginRes.Result != 0 {
			return fmt.Errorf("%w: 仙界跨服登录被拒绝: result=%d", ErrAuthRejected, loginRes.Result)
		}
		cs.markTicketConsumed()
		cs.UpdatePlayerState(func(ps *PlayerState) {
			if loginRes.PlayerID > 0 {
				ps.PlayerID = loginRes.PlayerID
			}
			ps.OriginNickName = originNickName
		})

		if !enterTown {
			// 对齐原版 View.as:16669 chatConnectLoginBack：加入仙界聊天频道使节点维持活跃态。
			if !s.isCustomDialer {
				chCtx, chCancel := context.WithTimeout(cs.ctx, 3*time.Second)
				chResp, chErr := cs.Call(chCtx, protocol.BuildChatEnterStChannelPacket(), protocol.ActionIDChatEnterStChannel)
				chCancel()
				if chErr == nil && chResp != nil {
					if chCode, pErr := protocol.ParseChatEnterStChannelResult(chResp.Payload); pErr == nil && chCode != protocol.ChatChannelResultSuccess {
						slog.Debug("加入仙界频道返回非零状态", "role_id", cs.RoleID(), "code", chCode)
					}
				}
			}
			return nil
		}
		townResp, err := cs.Call(aCtx, protocol.BuildStTownEnterPacket(protocol.TownIDXianJie), protocol.ActionIDStTownEnter)
		if err != nil {
			return fmt.Errorf("client: 进入仙界城镇失败: %w", err)
		}
		if len(townResp.Payload) > 0 && townResp.Payload[0] != protocol.StTownResultSuccess {
			return fmt.Errorf("client: 进入仙界城镇被拒绝: result=%d", townResp.Payload[0])
		}
		return nil
	}

	slog.Info("正在建立仙界跨服会话",
		"role_id", s.cfg.RoleID,
		"cross_role_id", cfg.RoleID,
		"addr", cfg.ServerAddr,
		"server_id", curCred.ServerName,
	)

	return s.openChildSession(lifeCtx, waitCtx, "仙界跨服", cfg, 30*time.Second)
}
