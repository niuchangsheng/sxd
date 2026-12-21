// 本文件实现三界修炼常驻跨服连接 (Mod_ThreeWorld_Base 529/2 get_login_info + 529/3 login)。
//
// 官方客户端 (ThreeWorldController.checkLogin / login) 会按 field_id 维持单条三界跨服
// TCP 连接：若已连接则直接复用，未连接时再通过主服 529/2(field_id) 申请一次性凭据并在
// 独立连接上完成 529/3 login。线上实测表明，三界跨服连接断开会被服务端立即移出修炼房并
// 中止当前炼化，因此必须复用并保持该连接直至角色暂停、离线或主服换代。
package client

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"sxd-pie-ng/internal/protocol"
)

// closeThreeWorldSession 安全卸载并关闭当前挂载的三界跨服子会话（锁外执行 Close）。
func (s *RoleSession) closeThreeWorldSession() {
	s.twMu.Lock()
	tw := s.twSession
	s.twSession = nil
	s.twFieldID = 0
	s.twParentGen = 0
	s.twMu.Unlock()
	if tw != nil {
		tw.Close()
	}
}

// dropStaleThreeWorldSession 在主服会话重新建立新一代连接后清理旧代数的三界跨服连接。
func (s *RoleSession) dropStaleThreeWorldSession() {
	s.twMu.Lock()
	var stale *RoleSession
	if s.twSession != nil && s.twParentGen != s.ConnectionGeneration() {
		stale = s.twSession
		s.twSession = nil
		s.twFieldID = 0
		s.twParentGen = 0
	}
	s.twMu.Unlock()
	if stale != nil {
		stale.Close()
	}
}

// FetchThreeWorldLoginInfo 通过主服会话申请指定战区 (field_id) 的三界跨服登录凭据 (529/2)。
func (s *RoleSession) FetchThreeWorldLoginInfo(ctx context.Context, fieldID int32) (*protocol.ThreeWorldLoginInfo, error) {
	if s == nil || s.State() != StateActive {
		return nil, ErrNotConnected
	}
	if fieldID <= 0 {
		return nil, fmt.Errorf("client: 无效的三界战区 field_id=%d", fieldID)
	}
	cCtx, cancel := context.WithTimeout(ctx, s.callTimeout(8*time.Second, 300*time.Millisecond))
	defer cancel()

	pkt := protocol.BuildThreeWorldGetLoginInfoPacket(fieldID)
	resp, err := s.Call(cCtx, pkt, protocol.ActionIDThreeWorldGetLoginInfo)
	if err != nil {
		return nil, fmt.Errorf("client: 申请三界跨服凭据失败: %w", err)
	}
	if resp == nil || len(resp.Payload) == 0 {
		return nil, fmt.Errorf("client: 三界跨服凭据回包为空")
	}
	info, err := protocol.ParseThreeWorldGetLoginInfo(resp.Payload)
	if err != nil {
		return nil, fmt.Errorf("client: 解析三界跨服凭据失败: %w", err)
	}
	if info.Result != protocol.ThreeWorldSuccess {
		return nil, fmt.Errorf("client: 三界跨服凭据被拒绝: result=%d (%s)",
			info.Result, protocol.ThreeWorldResultText(info.Result))
	}
	if strings.TrimSpace(info.Host) == "" || info.Port <= 0 ||
		strings.TrimSpace(info.ServerName) == "" || strings.TrimSpace(info.PassCode) == "" {
		return nil, fmt.Errorf("client: 三界跨服凭据不完整 (host=%q port=%q server=%q)",
			info.Host, info.PortStr, info.ServerName)
	}
	return info, nil
}

// EnsureThreeWorldSession 确保当前角色存在一条活跃的三界跨服连接 (529/2 + 529/3) 并返回复用句柄。
//
// 调用方【不要】关闭返回的 *RoleSession：三界修炼需维持该跨服 TCP 连接存活，
// 否则服务端会立即终止修炼并移出房间；该连接会随主服会话暂停、重连换代或退出自动释放。
func (s *RoleSession) EnsureThreeWorldSession(ctx context.Context, fieldID int32) (*RoleSession, error) {
	if s == nil || s.State() != StateActive {
		return nil, ErrNotConnected
	}
	if fieldID <= 0 {
		return nil, fmt.Errorf("client: 无效的三界战区 field_id=%d", fieldID)
	}

	curGen := s.ConnectionGeneration()
	s.twMu.Lock()
	if s.twSession != nil {
		if s.twSession.State() == StateActive && s.twFieldID == fieldID && s.twParentGen == curGen {
			tw := s.twSession
			s.twMu.Unlock()
			return tw, nil
		}
		stale := s.twSession
		s.twSession = nil
		s.twFieldID = 0
		s.twParentGen = 0
		s.twMu.Unlock()
		stale.Close()
	} else {
		s.twMu.Unlock()
	}

	info, err := s.FetchThreeWorldLoginInfo(ctx, fieldID)
	if err != nil {
		return nil, err
	}

	lifeCtx := s.pauseContext()
	if lifeCtx == nil {
		lifeCtx = ctx
	}
	tw, err := s.openThreeWorldSession(lifeCtx, ctx, info)
	if err != nil {
		return nil, err
	}

	s.twMu.Lock()
	if s.State() != StateActive || s.ConnectionGeneration() != curGen {
		s.twMu.Unlock()
		tw.Close()
		return nil, ErrNotConnected
	}
	if s.twSession != nil && s.twSession.State() == StateActive && s.twFieldID == fieldID && s.twParentGen == curGen {
		existing := s.twSession
		s.twMu.Unlock()
		tw.Close()
		return existing, nil
	}
	old := s.twSession
	s.twSession = tw
	s.twFieldID = fieldID
	s.twParentGen = curGen
	s.twMu.Unlock()
	if old != nil {
		old.Close()
	}

	slog.Info("三界跨服常驻会话已建立",
		"role_id", s.cfg.RoleID, "tw_role_id", tw.RoleID(), "field_id", fieldID)
	return tw, nil
}

// OpenThreeWorldSession 申请三界跨服凭据 (529/2) 并建立独立的临时三界跨服会话（需调用方自行 Close）。
func (s *RoleSession) OpenThreeWorldSession(ctx context.Context, fieldID int32) (*RoleSession, error) {
	info, err := s.FetchThreeWorldLoginInfo(ctx, fieldID)
	if err != nil {
		return nil, err
	}
	return s.openThreeWorldSession(ctx, ctx, info)
}

func (s *RoleSession) openThreeWorldSession(lifeCtx, waitCtx context.Context, info *protocol.ThreeWorldLoginInfo) (*RoleSession, error) {
	if s == nil || s.State() != StateActive {
		return nil, ErrNotConnected
	}
	if info == nil {
		return nil, fmt.Errorf("client: 三界跨服凭据为空")
	}

	cfg := s.snapshotConfig()
	cfg.RoleID = cfg.RoleID + "-tw"
	cfg.ServerAddr = net.JoinHostPort(strings.TrimSpace(info.Host), strconv.Itoa(info.Port))
	cfg.ServerID = info.ServerName
	cfg.Hash = ""
	cfg.Token = ""
	cfg.HeartbeatInterval = -1
	cfg.StaleProbeInterval = -1
	cfg.MaxReconnectAttempts = 1
	cfg.RefreshCredentials = nil
	cfg.PlayerID = s.PlayerID()
	cfg.OriginNickName = s.OriginNickName()

	credCopy := *info
	cfg.Authenticator = func(cs *RoleSession) error {
		aCtx, cancel := context.WithTimeout(cs.ctx, 6*time.Second)
		defer cancel()

		loginPkt, err := protocol.BuildThreeWorldLoginPacket(protocol.ThreeWorldLoginRequest{
			ServerName: credCopy.ServerName,
			PlayerID:   cfg.PlayerID,
			Node:       credCopy.Node,
			Time:       credCopy.Time,
			PassCode:   credCopy.PassCode,
		})
		if err != nil {
			return fmt.Errorf("client: 构造三界跨服登录封包失败: %w", err)
		}
		resp, err := cs.Call(aCtx, loginPkt, protocol.ActionIDThreeWorldLogin)
		if err != nil {
			return fmt.Errorf("client: 三界跨服登录失败: %w", err)
		}
		res, err := protocol.ParseThreeWorldLoginResult(resp.Payload)
		if err != nil {
			return fmt.Errorf("client: 解析三界跨服登录回包失败: %w", err)
		}
		if res.Result != protocol.ThreeWorldSuccess {
			return fmt.Errorf("%w: 三界跨服登录被拒绝: result=%d", ErrAuthRejected, res.Result)
		}
		cs.markTicketConsumed()
		return nil
	}

	slog.Debug("正在建立三界跨服会话",
		"role_id", s.cfg.RoleID,
		"tw_role_id", cfg.RoleID,
		"addr", cfg.ServerAddr,
		"server_name", credCopy.ServerName,
		"node", credCopy.Node,
	)

	return s.openChildSession(lifeCtx, waitCtx, "三界跨服", cfg, 15*time.Second)
}
