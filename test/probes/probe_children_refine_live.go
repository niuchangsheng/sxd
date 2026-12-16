//go:build probe

// 目标协议: Mod_ChildrenPracticeProperty_Base (Module 343 / 0x0157) 孩子修行每日炼体 5 次探测与验证
// 运行命令:
//   只读探测: SXD_CONFIG=configs/qq.yaml go run -tags=probe test/probes/probe_children_refine_live.go
//   执行例程: SXD_CONFIG=configs/qq.yaml CHILDREN_PRACTICE_EXECUTE=1 go run -tags=probe test/probes/probe_children_refine_live.go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/daily"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/qq.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("加载配置失败", "path", cfgPath, "err", err)
		return
	}
	acc := cfg.Accounts[0]
	role := acc.Roles[0]

	tc := platform.NewTicketCache(90 * time.Minute)
	auth, err := platform.NewXindongAuthenticator()
	if err != nil {
		slog.Error("创建认证器失败", "err", err)
		return
	}
	auth.SetCookie(acc.Cookie)
	tc.RegisterAuthenticator(auth)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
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
		slog.Error("启动主服会话失败", "err", err)
		return
	}
	defer sess.Close()
	for sess.State() != client.StateActive && ctx.Err() == nil {
		time.Sleep(100 * time.Millisecond)
	}

	before := sess.GetPlayerState()
	slog.Info("角色状态", "role_id", sess.RoleID(), "player_id", sess.PlayerID(), "ingots", before.Ingots, "coins", before.Coins)

	if os.Getenv("CHILDREN_PRACTICE_EXECUTE") == "1" {
		rErr := daily.NewChildrenPracticeRoutine().Execute(ctx, sess, nil)
		slog.Info("children_practice 例程返回", "err", rErr)
	} else {
		open, fErr := sess.IsFunctionOpen(ctx, protocol.FunctionIDChildren)
		slog.Info("孩子功能门控", "function_id", protocol.FunctionIDChildren, "open", open, "err", fErr)
		c, cc := context.WithTimeout(ctx, 8*time.Second)
		resp, callErr := sess.Call(c, protocol.BuildChildrenInfoPacket(), protocol.ActionIDChildrenInfo)
		cc()
		if callErr != nil {
			slog.Warn("312/0 查询失败", "err", callErr)
		} else if panel, pErr := protocol.ParseChildrenPanel(resp.Payload); pErr != nil {
			slog.Warn("312/0 解析失败", "err", pErr)
		} else {
			slog.Info("312/0 解析完成", "result", panel.Result, "growth_gold", panel.GrowthGold, "children", panel.Children)
		}
	}

	after := sess.GetPlayerState()
	slog.Info("探针结束", "ingots_delta", after.Ingots-before.Ingots, "coins_delta", after.Coins-before.Coins)
}
