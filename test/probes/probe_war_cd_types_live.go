//go:build probe

// 目标: 逐类型核对战斗冷却查询 (0/41 get_player_war_cd_time) 在本服的可用性。
//
// 背景: 六道轮回在挑战前按官方流程查询 WarCdTimeType.Tower=19，但线上该查询
// 与 32/2 挑战连续多轮均被静默丢弃。用同一会话依次查询若干已知类型，判断是
// 类型号不受支持，还是整条 0/41 通道/会话上下文问题。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_war_cd_types_live.go
//
// 纯只读，不发起任何战斗。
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
	slog.Info("会话已激活", "role_id", roleCfg.RoleID, "conn_age", time.Since(sess.ConnectionSince()).Round(time.Second))

	types := []struct {
		id   int32
		name string
	}{
		{protocol.WarCdTypeMission, "Mission(13)"},
		{protocol.WarCdTypePeach, "Peach(17)"},
		{protocol.WarCdTypeTower, "Tower(19)"},
		{protocol.WarCdTypeZodiac, "Zodiac(20)"},
		{protocol.WarCdTypeMiracleFightersPVE, "MiraclePVE(42)"},
	}
	for _, t := range types {
		pkt := protocol.BuildPlayerGetWarCdTimePacket(t.id, 0)
		c, cc := context.WithTimeout(ctx, 6*time.Second)
		resp, err := sess.Call(c, pkt, protocol.ActionIDPlayerGetWarCdTime)
		cc()
		if err != nil || resp == nil {
			slog.Warn("0/41 无回包", "type", t.name, "err", err,
				"req_hex", hex.EncodeToString(pkt.Payload))
			time.Sleep(300 * time.Millisecond)
			continue
		}
		cd, pErr := protocol.ParsePlayerGetWarCdTimeResult(resp.Payload)
		slog.Info("0/41 回包", "type", t.name, "cd_seconds", cd,
			"parse_err", pErr,
			"resp_hex", hex.EncodeToString(resp.Payload))
		time.Sleep(300 * time.Millisecond)
	}
}
