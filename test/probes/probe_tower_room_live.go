//go:build probe

// 目标协议: Mod_ServerTower_Base (Module 341) 全网伏魔塔实机探针
// 运行命令: SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=0 go run -tags=probe test/probes/probe_tower_room_live.go
// 可选执行: TOWER_ROOM_EXECUTE=1 直接运行生产例程 social.NewTowerRoomRoutine() 并打印返回错误与资产变化
// 预期表现: 默认只读 341/0 get_open_flag、341/1 open_panel、341/9 helper_role_list、341/2 close_panel；
//
//	TOWER_ROOM_EXECUTE=1 执行完整自动挑战流程（不消耗元宝，结束主动退队与关面板）。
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
	"sxd-pie-ng/internal/routines/social"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("加载配置失败", "path", cfgPath, "err", err)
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

	ticketCache := platform.NewTicketCache(90 * time.Minute)
	xdAuth, err := platform.NewXindongAuthenticator()
	if err != nil {
		slog.Error("创建认证器失败", "err", err)
		return
	}
	xdAuth.SetCookie(acc.Cookie)
	ticketCache.RegisterAuthenticator(xdAuth)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	ticket, err := ticketCache.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, role.ServerID)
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

	deadline := time.Now().Add(15 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		slog.Error("会话未能在时限内激活", "state", sess.State())
		return
	}
	before := sess.GetPlayerState()
	slog.Info("会话已激活", "role_id", sess.RoleID(), "level", before.Level,
		"ingots", before.Ingots, "coins", before.Coins)

	if os.Getenv("TOWER_ROOM_EXECUTE") == "1" {
		rt := social.NewTowerRoomRoutine()
		runErr := rt.Execute(ctx, sess, nil)
		after := sess.GetPlayerState()
		slog.Info("例程执行完成", "role_id", sess.RoleID(), "err", runErr,
			"coins_delta", after.Coins-before.Coins, "ingots_delta", after.Ingots-before.Ingots)
		return
	}

	call := func(pkt *protocol.Packet, d time.Duration) *protocol.Packet {
		cCtx, cancel := context.WithTimeout(ctx, d)
		defer cancel()
		resp, err := sess.Call(cCtx, pkt, pkt.ActionID)
		if err != nil {
			slog.Warn("请求无应答", "action", fmt.Sprintf("0x%08X", pkt.ActionID), "err", err)
			return nil
		}
		return resp
	}

	if resp := call(protocol.BuildTowerRoomOpenFlagPacket(), 8*time.Second); resp != nil {
		flag, err := protocol.ParseTowerRoomOpenFlag(resp.Payload)
		slog.Info("341/0 get_open_flag", "flag", flag, "text", protocol.TowerRoomResultText(flag), "err", err)
	}
	if resp := call(protocol.BuildTowerRoomOpenPacket(sess.LastActionID()), 8*time.Second); resp != nil {
		panel, err := protocol.ParseTowerRoomPanel(resp.Payload)
		slog.Info("341/1 open_panel", "panel", fmt.Sprintf("%+v", panel), "hex", hex.EncodeToString(resp.Payload), "err", err)
	}
	if resp := call(protocol.BuildTowerRoomHelperRolesPacket(), 8*time.Second); resp != nil {
		roles, err := protocol.ParseTowerRoomHelperRoles(resp.Payload)
		slog.Info("341/9 helper_role_list", "roles", fmt.Sprintf("%+v", roles), "err", err)
	}
	if resp := call(protocol.BuildTowerRoomClosePacket(), 8*time.Second); resp != nil {
		slog.Info("341/2 close_panel", "hex", hex.EncodeToString(resp.Payload))
	}
	slog.Info("只读模式结束 (设置 TOWER_ROOM_EXECUTE=1 可执行完整例程)")
}
