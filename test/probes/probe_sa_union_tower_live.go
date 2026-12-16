//go:build probe

// 目标协议: Mod_SaUnionTower_Base (Module 443 / 0x01BB) 圣盟幻魔塔每周 10 次探测与实机验证
// 运行命令:
//   只读探测: SXD_CONFIG=configs/qq.yaml go run -tags=probe test/probes/probe_sa_union_tower_live.go
//   实机执行: SXD_CONFIG=configs/qq.yaml SA_UNION_TOWER_EXECUTE=1 go run -tags=probe test/probes/probe_sa_union_tower_live.go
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
	"sxd-pie-ng/internal/routines/social"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/qq.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("加载配置失败", "err", err)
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

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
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

	if os.Getenv("SA_UNION_TOWER_EXECUTE") == "1" {
		rt := social.NewSaUnionTowerRoutine()
		err1 := rt.Execute(ctx, sess, nil)
		slog.Info("第 1 轮 sa_union_tower 执行完成", "err", err1)
		err2 := rt.Execute(ctx, sess, nil)
		slog.Info("第 2 轮 sa_union_tower 幂等复验完成", "err", err2)
	} else {
		saSess, sErr := sess.OpenSaintAreaSession(ctx)
		if sErr != nil {
			slog.Error("打开圣域子会话失败", "err", sErr)
			return
		}
		defer saSess.Close()
		c1, cc1 := context.WithTimeout(ctx, 8*time.Second)
		r0, e0 := saSess.Call(c1, protocol.BuildSaUnionTowerInfoPacket(), protocol.ActionIDSaUnionTowerInfo)
		cc1()
		if e0 == nil {
			if info, pe := protocol.ParseSaUnionTowerInfo(r0.Payload); pe == nil {
				slog.Info("443/0 建造状态", "built", info.IsBuilt(), "level", info.Level)
			}
		}
		c2, cc2 := context.WithTimeout(ctx, 8*time.Second)
		r1, e1 := saSess.Call(c2, protocol.BuildSaUnionTowerFightPanelPacket(), protocol.ActionIDSaUnionTowerFightPanel)
		cc2()
		if e1 == nil {
			if fp, pe := protocol.ParseSaUnionTowerFightPanel(r1.Payload); pe == nil {
				slog.Info("443/1 普通面板", "union_lv", fp.SaUnionLevel, "level", fp.Level, "complete", fp.IsTowerComplete(), "has_fight", fp.HasFightCount, "max_fight", fp.MaxFightCount, "remaining", fp.RemainingCount())
			}
		}
		c3, cc3 := context.WithTimeout(ctx, 8*time.Second)
		r6, e6 := saSess.Call(c3, protocol.BuildSaUnionTowerSecretPanelPacket(), protocol.ActionIDSaUnionTowerSecretPanel)
		cc3()
		if e6 == nil {
			if sp, pe := protocol.ParseSaUnionTowerSecretPanel(r6.Payload); pe == nil {
				slog.Info("443/6 神秘面板", "union_lv", sp.SaUnionLevel, "has_fight", sp.HasFightCount, "max_fight", sp.MaxFightCount, "remaining", sp.RemainingCount(), "union_kills", sp.KillMonsterCount, "player_kills", sp.PlayerKillMonsterCount)
			}
		}
	}

	after := sess.GetPlayerState()
	slog.Info("探针结束", "ingots_delta", after.Ingots-before.Ingots, "coins_delta", after.Coins-before.Coins)
}
