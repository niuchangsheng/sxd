//go:build probe

// 目标: 核对无尽洞天 (Mod_EndlessExpedition_Base, Module 797) 的真实进度字段。
//
// 背景: 线上 s1 连续多次 797/23 解析为 EndlessSuccess，但 797/21 面板的 11 个
// Int 逐位不变（layer=1、values[3]=28986 等），怀疑「挑战成功」是误判或进度
// 不在这批字段里。本探针在同一会话内对比 挑战前后 的原始面板字节。
//
// 运行（先停服，避免顶掉服务端会话）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_endless_panel_live.go
//
// 会真实发起一次无尽洞天挑战（消耗一次挑战冷却，不消耗元宝）。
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
	slog.Info("会话已激活", "role_id", roleCfg.RoleID)

	call := func(pkt *protocol.Packet, act uint32, label string) *protocol.Packet {
		for attempt := 0; attempt < 2; attempt++ {
			c, cc := context.WithTimeout(ctx, 8*time.Second)
			resp, err := sess.Call(c, pkt, act)
			cc()
			if err == nil && resp != nil {
				slog.Info("回包", "label", label,
					"req_hex", hex.EncodeToString(pkt.Payload),
					"resp_hex", hex.EncodeToString(resp.Payload))
				return resp
			}
			slog.Warn("请求无回包", "label", label, "attempt", attempt+1, "err", err)
			time.Sleep(500 * time.Millisecond)
		}
		return nil
	}

	panel := func(label string) *protocol.EndlessPanel {
		resp := call(protocol.BuildEndlessPanelPacket(), protocol.ActionIDEndlessPanel, label)
		if resp == nil {
			return nil
		}
		p, pErr := protocol.ParseEndlessPanel(resp.Payload)
		if pErr != nil {
			slog.Warn("面板解析失败", "label", label, "err", pErr)
			return nil
		}
		slog.Info("面板解析", "label", label, "result", p.Result, "values", p.Values, "layer", p.Layer())
		return p
	}

	call(protocol.BuildEndlessActivityStatePacket(), protocol.ActionIDEndlessActivityState, "797/20 state")
	before := panel("797/21 before")
	call(protocol.BuildEndlessMonsterTeamInfoPacket(0), protocol.ActionIDEndlessMonsterTeamInfo, "797/22 team")
	if before == nil {
		slog.Error("挑战前面板不可用，终止")
		return
	}
	layer := before.Layer()
	fight := call(protocol.BuildEndlessChallengePacket(layer), protocol.ActionIDEndlessChallenge, "797/23 challenge")
	if fight != nil && len(fight.Payload) > 0 {
		code, _ := protocol.ParseEndlessResult(fight.Payload)
		slog.Info("挑战结果码", "first_byte", code, "text", protocol.EndlessResultText(code))
	}
	time.Sleep(2 * time.Second)
	after := panel("797/21 after")
	if before != nil && after != nil {
		slog.Info("面板前后对比",
			"before", before.Values, "after", after.Values,
			"changed", before.Values != after.Values)
	}
}