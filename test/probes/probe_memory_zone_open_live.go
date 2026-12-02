//go:build probe

// 目标: 在干净会话上验证「回忆之境」对当前角色是否真的未开放。
//
// 背景: 例程按数据字典 functions.id=216 open_level=405 做了等级门槛，s0(300)/
// s1(122) 都被直接跳过（日志：角色等级未达玩法主体开放门槛 required_level=405）。
// 但 open_level 的语义未必是玩家等级；本探针直接发 0/69 check_function_open(216)
// 与 526/1 主面板，以服务端真实回包判断功能是否开放。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_memory_zone_open_live.go
//
// 只读，不消耗任何次数/元宝。
package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/protocol"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/niuchangsheng.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("加载配置失败", "err", err)
		return
	}
	acc := cfg.Accounts[0]
	idx := 0
	if v := os.Getenv("SXD_PROBE_ROLE_INDEX"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n >= 0 && n < len(acc.Roles) {
			idx = n
		}
	}
	role := acc.Roles[idx]

	tc := platform.NewTicketCache(90 * time.Minute)
	auth, err := platform.NewXindongAuthenticator()
	if err != nil {
		slog.Error("创建认证器失败", "err", err)
		return
	}
	auth.SetCookie(acc.Cookie)
	tc.RegisterAuthenticator(auth)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	tc.Invalidate(acc.Platform, acc.Username, role.ServerID)
	ticket, err := tc.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, role.ServerID)
	if err != nil {
		slog.Error("换票失败", "err", err)
		return
	}
	roleCfg := client.SessionConfig{
		RoleID:               fmt.Sprintf("%s-%s", role.ServerID, role.RoleName),
		RoleName:             role.RoleName,
		Username:             acc.Username,
		ServerAddr:           ticket.GatewayURL,
		ServerID:             role.ServerID,
		Platform:             acc.Platform,
		Authenticator:        client.DefaultAuthenticator,
		MaxReconnectAttempts: 1,
	}
	client.ApplyTicket(&roleCfg, ticket)
	sess := client.NewRoleSession(roleCfg)
	if err := sess.Start(ctx); err != nil {
		slog.Error("启动会话失败", "err", err)
		return
	}
	defer sess.Close()
	deadline := time.Now().Add(30 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		slog.Error("会话未激活", "state", sess.State())
		return
	}
	slog.Info("会话已激活", "role_id", roleCfg.RoleID, "level", sess.GetPlayerState().Level)

	call := func(name string, pkt *protocol.Packet, act uint32, timeout time.Duration) *protocol.Packet {
		c, cc := context.WithTimeout(ctx, timeout)
		resp, e := sess.Call(c, pkt, act)
		cc()
		if e != nil || resp == nil {
			slog.Warn("无回包", "step", name, "err", e)
			return nil
		}
		slog.Info("回包", "step", name, "len", len(resp.Payload), "hex", hex.EncodeToString(resp.Payload))
		return resp
	}

	// 0/69 功能开放探测（对齐例程的中间件行为）
	if r := call("0/69-func216", protocol.BuildCheckFunctionOpenPacket(protocol.FunctionIDMemoryZone, 0),
		protocol.ActionIDPlayerCheckFunctionOpen, 6*time.Second); r != nil {
		if open, pErr := protocol.ParseCheckFunctionOpenResponse(r.Payload); pErr == nil {
			slog.Info("功能开放状态", "function_id", protocol.FunctionIDMemoryZone, "open", open)
		}
	}

	// 526/1 主面板：真正的开放判据
	call("526/1-main", protocol.BuildMemoryZoneMainPanelPacket(), protocol.ActionIDMemoryZoneMainPanel, 8*time.Second)
}
