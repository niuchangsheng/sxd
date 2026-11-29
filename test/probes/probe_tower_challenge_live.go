//go:build probe

// 目标: 在干净新会话上复现六道轮回 (32/2 start_challenge) 挑战，
// 区分「会话年龄导致服务端静默丢弃」与「协议/前置条件问题」。
//
// 背景: 批次内六道轮回运行时（会话已 5~10 分钟）0/41(type=19) 与 32/2
// 均被静默丢弃；但 18:13 探针在 1 秒新会话上 0/41 各类型均正常回包。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_tower_challenge_live.go
//
// 会真实发起一次爬塔挑战（消耗一次挑战机会，不消耗元宝）。
package main

import (
	"context"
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
	slog.Info("会话已激活", "role_id", roleCfg.RoleID,
		"conn_age", time.Since(sess.ConnectionSince()).Round(time.Millisecond))

	info, err := sess.GetTowerInfo(ctx)
	if err != nil || info == nil {
		slog.Error("获取塔信息失败", "err", err)
		return
	}
	slog.Info("塔信息", "layer", info.Layer, "sequence_war", info.SequenceWar,
		"sequence_max", info.SequenceMax, "bag_num", info.BagNum, "reset_num", info.ResetNum)

	floor := info.SequenceWar
	if floor <= 0 {
		floor = 1
	}
	// 对齐官方 checkWarCdTime(Tower) 前置。
	c, cc := context.WithTimeout(ctx, 6*time.Second)
	cdResp, cdErr := sess.Call(c,
		protocol.BuildPlayerGetWarCdTimePacket(protocol.WarCdTypeTower, 0),
		protocol.ActionIDPlayerGetWarCdTime)
	cc()
	if cdErr == nil && cdResp != nil {
		cd, _ := protocol.ParsePlayerGetWarCdTimeResult(cdResp.Payload)
		slog.Info("Tower 战斗冷却", "cd_seconds", cd)
	} else {
		slog.Warn("Tower 战斗冷却无回包", "err", cdErr)
	}

	res, chErr := sess.ChallengeTower(ctx, uint8(floor), true, false)
	if chErr != nil || res == nil {
		slog.Warn("爬塔挑战失败", "floor", floor, "err", chErr)
		return
	}
	slog.Info("爬塔回包", "floor", floor,
		"result", res.Result, "is_pass", res.IsPass)
	if after, aErr := sess.GetTowerInfo(ctx); aErr == nil && after != nil {
		slog.Info("挑战后塔信息", "layer", after.Layer,
			"sequence_war", after.SequenceWar, "sequence_max", after.SequenceMax,
			"advanced", after.SequenceWar != info.SequenceWar)
	}
}
