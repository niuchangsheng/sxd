//go:build probe

// 目标: 按官方抓包顺序复现 22/2 拾取链，定位断点。
//
// 官方 (/tmp/fate.pcapng) 顺序: 22/0 get_fate_npc → 22/1 get_temp_fate
// → 22/31 get_ming_gong_info → 22/2 [Uint16 count][Int64...][PrevAct=0x0016001F]。
// 线上例程按同样顺序发送时仍无回包，需要用本探针逐步打印每一步的回包/超时，
// 判断是 22/31 锚点未建立，还是 22/2 的载荷/尾链另有要求。
//
// 运行（会顶掉服务端 s1 会话）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_fate_pickup_chain_live.go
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

	call := func(name string, pkt *protocol.Packet, act uint32, timeout time.Duration) *protocol.Packet {
		c, cc := context.WithTimeout(ctx, timeout)
		resp, e := sess.Call(c, pkt, act)
		cc()
		if e != nil || resp == nil {
			slog.Warn("无回包", "step", name, "err", e)
			return nil
		}
		slog.Info("回包", "step", name, "len", len(resp.Payload), "hex", hex.EncodeToString(resp.Payload))
		return resp
	}

	list := func(tag string) []protocol.TempFate {
		resp := call(tag, protocol.BuildFateTempListPacket(), protocol.ActionIDFateTempList, 6*time.Second)
		if resp == nil {
			resp = call(tag+"-raw", protocol.BuildFateTempListPacketRaw(), protocol.ActionIDFateTempList, 6*time.Second)
		}
		if resp == nil {
			return nil
		}
		fates, pErr := protocol.ParseFateTempList(resp.Payload)
		if pErr != nil {
			slog.Warn("解析临时命格失败", "tag", tag, "err", pErr)
			return nil
		}
		ids := make([]int64, 0, len(fates))
		for _, f := range fates {
			ids = append(ids, f.TempFateID)
		}
		slog.Info("临时命格", "tag", tag, "count", len(fates), "ids", ids)
		return fates
	}

	call("22/0", protocol.BuildFateGetNPCPacket(), protocol.ActionIDFateGetNPC, 6*time.Second)
	before := list("22/1-before")
	if len(before) == 0 {
		slog.Info("临时背包为空")
		return
	}
	if r := call("22/31", protocol.BuildFateMingGongInfoPacket(), protocol.ActionIDFateMingGongInfo, 6*time.Second); r == nil {
		slog.Warn("22/31 锚点未建立，继续尝试 22/2 观察服务端行为")
	}
	ids := []int64{before[0].TempFateID}
	if resp := call("22/2", protocol.BuildFatePickupIDsPacket(ids, protocol.ActionIDFateMingGongInfo),
		protocol.ActionIDFatePickup, 8*time.Second); resp != nil {
		if res, pErr := protocol.ParseFatePickupResult(resp.Payload); pErr == nil {
			slog.Info("22/2 结果", "result", res.Result, "items", res.ItemIDs)
		}
	}
	list("22/1-after")
}