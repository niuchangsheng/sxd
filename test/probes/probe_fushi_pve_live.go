//go:build probe

// 目标协议: Mod_RuneStoneMission_Base (Module 324 / 0x0144) 符灵秘境探针
// 运行命令: SXD_CONFIG=configs/qq.yaml go run -tags=probe test/probes/probe_fushi_pve_live.go
// 可选执行: FUSHI_PVE_EXECUTE=1 直接运行生产例程 dungeon.NewFuShiPveRoutine() 并核验元宝 delta=0
// 预期表现: 默认只读 0/69 FunctionIDFuShiPve(176) 与 324/0 get_info；执行模式推进未通关主线/支线，元宝 delta 必须为 0。
package main

import (
	"context"
	"encoding/hex"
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
	slog.Info("角色状态", "role", role.RoleName, "player_id", before.PlayerID,
		"level", before.Level, "ingots", before.Ingots, "coins", before.Coins)

	open, fErr := sess.IsFunctionOpen(ctx, protocol.FunctionIDFuShiPve)
	slog.Info("功能开放检查", "FuShiPve(176)", open, "err", fErr)

	resp, err := sess.Call(ctx, protocol.BuildRuneStoneMissionGetInfoPacket(), protocol.ActionIDRuneStoneMissionGetInfo)
	if err != nil {
		slog.Error("324/0 get_info 调用失败", "err", err)
		return
	}
	slog.Info("324/0 get_info 原始回包", "len", len(resp.Payload), "hex", hex.EncodeToString(resp.Payload))

	info, pErr := protocol.ParseRuneStoneMissionInfo(resp.Payload)
	if pErr != nil {
		slog.Error("324/0 解析失败", "err", pErr)
		return
	}
	slog.Info("324/0 解析结果", "result", info.Result, "result_text", protocol.RuneStoneMissionResultText(info.Result),
		"floors", len(info.Floors), "pass_all", info.IsPassAll())
	for _, f := range info.Floors {
		nextID, ok := f.NextMissionID()
		slog.Info("  章节", "floor", f.Floor, "flag", f.ChallengeFlag,
			"trunk_done", f.TrunkCompleted(), "branch_seq", f.BranchCompleteSeq,
			"next_mission_id", nextID, "has_next", ok)
	}

	if os.Getenv("FUSHI_PVE_EXECUTE") == "1" {
		slog.Info("执行生产例程 dungeon.NewFuShiPveRoutine() ...")
		execErr := dungeon.NewFuShiPveRoutine().Execute(ctx, sess, nil)
		slog.Info("生产例程执行完毕", "err", execErr)
	}

	after := sess.GetPlayerState()
	slog.Info("探针结束", "ingots_before", before.Ingots, "ingots_after", after.Ingots,
		"ingots_delta", after.Ingots-before.Ingots)
}
