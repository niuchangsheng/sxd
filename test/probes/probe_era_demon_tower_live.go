//go:build probe

// 目标协议: Mod_EraRepressDemonTower_Base (Module 886 / 0x0376) 纪元锁妖塔探针
// 运行命令: SXD_CONFIG=configs/qq.yaml go run -tags=probe test/probes/probe_era_demon_tower_live.go
// 可选执行: ERA_DEMON_TOWER_EXECUTE=1 直接运行生产例程 dungeon.NewEraDemonTowerRoutine() 并打印资产变化
// 预期表现: 默认只读 886/8 get_base_info 与 886/0 panel_info；执行模式只推未通关新层，元宝 delta 必须为 0。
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
	"sxd-pie-ng/internal/routines/dungeon"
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

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
		slog.Error("启动会话失败", "err", err)
		return
	}
	defer sess.Close()
	deadline := time.Now().Add(15 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		slog.Error("会话未激活", "state", sess.State())
		return
	}
	before := sess.GetPlayerState()
	ticketsBefore, _ := sess.GetItemNum(ctx, 10837)
	slog.Info("会话已激活", "role_id", sess.RoleID(), "level", before.Level,
		"coins", before.Coins, "ingots", before.Ingots, "era_tickets_10837", ticketsBefore)

	if os.Getenv("ERA_DEMON_TOWER_EXECUTE") == "1" {
		runErr := dungeon.NewEraDemonTowerRoutine().Execute(ctx, sess, nil)
		after := sess.GetPlayerState()
		ticketsAfter, _ := sess.GetItemNum(ctx, 10837)
		slog.Info("纪元锁妖塔例程执行完成", "role_id", sess.RoleID(), "err", runErr,
			"coins_delta", after.Coins-before.Coins,
			"ingots_delta", after.Ingots-before.Ingots,
			"era_tickets_delta", ticketsAfter-ticketsBefore)
		return
	}

	cCtx, cc := context.WithTimeout(ctx, 8*time.Second)
	baseResp, baseErr := sess.Call(cCtx, protocol.BuildEraDemonTowerBaseInfoPacket(), protocol.ActionIDEraDemonTowerBaseInfo)
	cc()
	if baseErr == nil && baseResp != nil {
		inSeason, err := protocol.ParseEraDemonTowerBaseInfoResult(baseResp.Payload)
		slog.Info("886/8 get_base_info", "in_season", inSeason, "err", err)
	}

	pCtx, pc := context.WithTimeout(ctx, 8*time.Second)
	panelResp, panelErr := sess.Call(pCtx, protocol.BuildEraDemonTowerPanelPacket(), protocol.ActionIDEraDemonTowerPanel)
	pc()
	if panelErr == nil && panelResp != nil {
		panel, err := protocol.ParseEraDemonTowerPanelResult(panelResp.Payload)
		if err == nil {
			slog.Info("886/0 panel_info", "result", panel.Result, "season", panel.Season,
				"now_step", panel.NowStep, "finish_layer", panel.NowFinishLayer,
				"total_round", panel.NowTotalRound, "rank", panel.Rank,
				"tickets", panel.NowTicketNum, "next_layer_left_time", panel.NextLayerLeftTime,
				"next_uncleared_layer", panel.NextUnclearedLayerID(), "layers", len(panel.LayerList))
		} else {
			slog.Warn("panel parse err", "err", err)
		}
	}
	slog.Info("只读模式结束 (设置 ERA_DEMON_TOWER_EXECUTE=1 可执行完整生产例程)")
}
