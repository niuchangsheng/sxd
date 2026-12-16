//go:build probe

// 目标协议: 圣盟祭祀 (Mod_SaUnionWorship_Base 419, 圣域跨服) 与 仙盟上香 (Mod_StUnionActivity_Base 179, 仙界跨服) 实机探针
// 运行命令: SXD_CONFIG=configs/qq.yaml go run -tags=probe test/probes/probe_union_ritual_live.go
// 可选执行: UNION_RITUAL_EXECUTE=1 依次执行生产例程 social.NewSaUnionWorshipRoutine() 与 social.NewStUnionRitualRoutine() 并二次复查幂等性
// 预期表现: 默认只读；执行模式仅使用铜钱档祭祀/白檀香上香，元宝 delta 必须为 0。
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
		slog.Error("启动主服会话失败", "err", err)
		return
	}
	defer sess.Close()
	deadline := time.Now().Add(15 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	before := sess.GetPlayerState()
	slog.Info("初始资产", "role", role.RoleName, "ingots", before.Ingots, "coins", before.Coins)

	inspect := func(tag string) {
		saCtx, saCancel := context.WithTimeout(ctx, 20*time.Second)
		if sa, err := sess.OpenSaintAreaSession(saCtx); err == nil {
			c1, cancel1 := context.WithTimeout(saCtx, 8*time.Second)
			if r, e := sa.Call(c1, protocol.BuildSaUnionWorshipPanelPacket(), protocol.ActionIDSaUnionWorshipPanel); e == nil {
				if p, pe := protocol.ParseSaUnionWorshipPanelInfo(r.Payload); pe == nil {
					slog.Info("只读快照 圣盟祭祀 419/1", "tag", tag,
						"left_coin", p.LeftCoinTimes, "left_ingot", p.LeftIngotTimes,
						"total_times", p.TotalTimes, "coin_cost", p.CoinCost)
				}
			}
			cancel1()
			sa.Close()
		}
		saCancel()

		stCtx, stCancel := context.WithTimeout(ctx, 20*time.Second)
		if st, err := sess.OpenCrossServerSession(stCtx); err == nil {
			c2, cancel2 := context.WithTimeout(stCtx, 8*time.Second)
			if r, e := st.Call(c2, protocol.BuildStUnionGodInfoPacket(), protocol.ActionIDStUnionGodInfo); e == nil {
				if g, ge := protocol.ParseStUnionGodInfo(r.Payload); ge == nil {
					slog.Info("只读快照 仙盟上香 179/10", "tag", tag,
						"god_level", g.GodLevel(), "god_exp", g.Exp,
						"incense_count", g.IncenseCount(), "total_count", g.TotalCount(),
						"remaining", g.RemainingCount(), "records", len(g.Records))
				}
			}
			cancel2()
			st.Close()
		}
		stCancel()
	}

	inspect("before")

	if os.Getenv("UNION_RITUAL_EXECUTE") == "1" {
		slog.Info("=== 第 1 轮执行: 圣盟祭祀 (sa_union_worship) ===")
		err1 := social.NewSaUnionWorshipRoutine().Execute(ctx, sess, nil)
		slog.Info("sa_union_worship 第 1 轮结果", "err", err1)

		slog.Info("=== 第 1 轮执行: 仙盟上香+魔神 (st_union_ritual) ===")
		err2 := social.NewStUnionRitualRoutine(social.StUnionRitualConfig{CoinOnly: true}).Execute(ctx, sess, nil)
		slog.Info("st_union_ritual 第 1 轮结果", "err", err2)

		inspect("after_run1")

		slog.Info("=== 第 2 轮幂等验证: 圣盟祭祀 (sa_union_worship) ===")
		err3 := social.NewSaUnionWorshipRoutine().Execute(ctx, sess, nil)
		slog.Info("sa_union_worship 第 2 轮结果", "err", err3)

		slog.Info("=== 第 2 轮幂等验证: 仙盟上香+魔神 (st_union_ritual) ===")
		err4 := social.NewStUnionRitualRoutine(social.StUnionRitualConfig{CoinOnly: true}).Execute(ctx, sess, nil)
		slog.Info("st_union_ritual 第 2 轮结果", "err", err4)
	}

	after := sess.GetPlayerState()
	slog.Info("探针结束",
		"ingots_before", before.Ingots, "ingots_after", after.Ingots, "ingots_delta", after.Ingots-before.Ingots,
		"coins_before", before.Coins, "coins_after", after.Coins, "coins_delta", after.Coins-before.Coins)
}
