//go:build probe

// 目标: 验证剧情扫荡 25/3（加速）在补发 4/25 场景准备后是否能稳定回包。
//
// 背景: 官方抓包 (/tmp/story_repeat.pcapng) 的扫荡序列为
// 4/0 → 4/25 → 25/0 → 25/1 → 25/3；例程历史漏发 4/25，线上 25/1 受理但
// 25/3 几乎全部静默丢弃（2026-11-30 s1 实测 14 次仅 2 次成功）。本探针按
// 官方序列执行一次扫荡，打印 25/0/1/3 的回包与载荷，判断 4/25 前置是否修复。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  SXD_PROBE_MISSION_ID=664 SXD_PROBE_MAP_ID=23 \
//	  go run -tags=probe test/probes/probe_story_sweep_order_live.go
//
// 会真实执行一次扫荡（消耗 5 体力，可能推进任务击杀计数）。
package main

import (
	"context"
	"encoding/binary"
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
	mapID := int32(23)
	missionID := int32(664)
	if v := os.Getenv("SXD_PROBE_MAP_ID"); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			mapID = int32(n)
		}
	}
	if v := os.Getenv("SXD_PROBE_MISSION_ID"); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			missionID = int32(n)
		}
	}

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
	slog.Info("会话已激活", "role_id", roleCfg.RoleID, "stamina", sess.GetBaseStamina())

	call := func(pkt *protocol.Packet, act uint32, timeout time.Duration) *protocol.Packet {
		c, cc := context.WithTimeout(ctx, timeout)
		defer cc()
		resp, e := sess.Call(c, pkt, act)
		if e != nil || resp == nil {
			slog.Warn("请求无回包", "action", fmt.Sprintf("0x%08X", act), "err", e)
			return nil
		}
		slog.Info("回包", "action", fmt.Sprintf("0x%08X", act),
			"len", len(resp.Payload), "hex", hex.EncodeToString(resp.Payload))
		return resp
	}

	// 0. 章节列表（官方 4/0）
	e := sess.Send(protocol.BuildMissionGetSectionsPacket(mapID, sess.LastAckActionID()))
	if e != nil {
		slog.Error("4/0 发送失败", "err", e)
		return
	}
	time.Sleep(300 * time.Millisecond)

	// 1. 4/25 场景准备（官方抓包中进入扫荡界面前会连发两次）
	call(protocol.BuildMissionPlotPrepPacket(), protocol.ActionIDMissionPlotPrep, 4*time.Second)
	time.Sleep(1500 * time.Millisecond)
	call(protocol.BuildMissionPlotPrepPacket(), protocol.ActionIDMissionPlotPrep, 4*time.Second)

	// 2. 25/0 状态查询
	statusPkt, sErr := protocol.BuildPracticeGetStatusPacket(missionID, sess.LastBusinessActionID())
	if sErr != nil {
		slog.Error("构造 25/0 失败", "err", sErr)
		return
	}
	call(statusPkt, protocol.ActionIDPracticeGetStatus, 6*time.Second)

	// 官方 25/0 回包到 25/1 之间约 2.28s（可配置），先验证这个间隔是否必要。
	if ms := envInt("SXD_PROBE_START_DELAY_MS", 2300); ms > 0 {
		slog.Info("等待后再发 25/1", "delay_ms", ms)
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}

	// 3. 25/1 开始扫荡（count/autoSale 可配置，用于对照官方抓包）
	practiceCount := int16(envInt("SXD_PROBE_PRACTICE_COUNT", 1))
	autoSale := int8(envInt("SXD_PROBE_AUTOSALE", 1))
	w := protocol.NewWriter()
	w.WriteInt32(missionID)
	w.WriteInt16(practiceCount)
	w.WriteInt8(autoSale)
	w.WriteUint32(protocol.ActionIDPracticeGetStatus)
	slog.Info("25/1 请求参数", "count", practiceCount, "auto_sale", autoSale)
	startPkt := protocol.NewPacket(protocol.ActionIDPracticeStart, w.Bytes())
	if resp := call(startPkt, protocol.ActionIDPracticeStart, 6*time.Second); resp == nil {
		slog.Error("25/1 无回包，停止")
		return
	}
	slog.Info("25/1 后体力状态", "base_stamina", sess.GetBaseStamina(), "total_stamina", sess.GetStamina())

	// 官方 25/1 回包到 25/3 之间约 12.7ms；给服务端留出处理窗口（可配置）。
	if ms := envInt("SXD_PROBE_QUICK_DELAY_MS", 12); ms > 0 {
		slog.Info("等待后再发 25/3", "delay_ms", ms)
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}

	// 4. 25/3 加速完成（核心观测点）
	q := protocol.NewWriter()
	q.WriteInt16(0)
	q.WriteUint32(protocol.ActionIDPracticeStart)
	quickPkt := protocol.NewPacket(protocol.ActionIDPracticeQuickly, q.Bytes())
	if resp := call(quickPkt, protocol.ActionIDPracticeQuickly, 8*time.Second); resp != nil {
		slog.Info("25/3 加速回包成功（4/25 前置生效）", "payload_hex", hex.EncodeToString(resp.Payload))
	} else {
		slog.Error("25/3 加速仍无回包（4/25 前置不足或另有竞态）")
	}
	slog.Info("25/3 后体力状态", "base_stamina", sess.GetBaseStamina(), "total_stamina", sess.GetStamina())
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			return n
		}
	}
	return def
}

func int32Bytes(v int32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	return b[:]
}
