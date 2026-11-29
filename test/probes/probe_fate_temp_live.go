//go:build probe

// 目标: 验证猎命临时命格领取 (22/2 pickup_fate) 的真实线格式与副作用。
//
// 背景: 线上 appoint_fate_npc 长期返回 FULL_TEMP_BAG(13)。按官方 schema
// request=[[LongUtil]] 的数组前缀编码 (Uint16 count + Int64) 发送时服务端
// 完全不回包；按裸 Int64 发送时回包 SUCCESS，但再次查询 22/1 临时背包仍
// 是同一批临时命格。本探针逐个变体实测，确定哪条报文能真正领走临时命格。
//
// 运行（先停服，避免顶掉服务端会话）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=0 \
//	  go run -tags=probe test/probes/probe_fate_temp_live.go
//
// 只读 + 领取临时命格（不消耗元宝、不改变猎命次数）。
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

func i64Bytes(v int64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	return b[:]
}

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
		c, cc := context.WithTimeout(ctx, 8*time.Second)
		defer cc()
		resp, err := sess.Call(c, pkt, act)
		if err != nil || resp == nil {
			slog.Warn("请求无回包", "label", label, "err", err,
				"payload_hex", hex.EncodeToString(pkt.Payload))
			return nil
		}
		slog.Info("回包", "label", label,
			"req_hex", hex.EncodeToString(pkt.Payload),
			"resp_hex", hex.EncodeToString(resp.Payload))
		return resp
	}

	listTemp := func(label string) []int64 {
		resp := call(protocol.BuildFateTempListPacket(), protocol.ActionIDFateTempList, label)
		if resp == nil {
			return nil
		}
		fates, pErr := protocol.ParseFateTempList(resp.Payload)
		if pErr != nil {
			slog.Warn("解析临时命格失败", "err", pErr, "hex", hex.EncodeToString(resp.Payload))
			return nil
		}
		ids := make([]int64, 0, len(fates))
		for _, f := range fates {
			ids = append(ids, f.TempFateID)
		}
		slog.Info("临时命格列表", "label", label, "count", len(fates), "ids", ids)
		return ids
	}

	ids := listTemp("before")
	if len(ids) == 0 {
		slog.Info("临时背包为空，无需领取")
		return
	}
	target := ids[0]

	// 变体 A: 裸 Int64 + 自动 PrevAct (此前线上回 SUCCESS)
	call(protocol.NewPacketWithAutoPrevAct(protocol.ActionIDFatePickup, i64Bytes(target)),
		protocol.ActionIDFatePickup, "A bare-int64+prevAct")
	afterA := listTemp("after-A")
	if len(afterA) < len(ids) {
		slog.Info("变体 A 生效", "before", len(ids), "after", len(afterA))
		return
	}

	// 变体 B: 数组前缀 Uint16 count=1 + Int64，无尾链
	w := protocol.NewWriter()
	w.WriteUint16(1)
	w.WriteInt64(target)
	call(protocol.NewPacket(protocol.ActionIDFatePickup, w.Bytes()),
		protocol.ActionIDFatePickup, "B count+int64")
	afterB := listTemp("after-B")
	if len(afterB) < len(ids) {
		slog.Info("变体 B 生效", "before", len(ids), "after", len(afterB))
		return
	}

	// 变体 C: 数组前缀 + 自动尾链
	w2 := protocol.NewWriter()
	w2.WriteUint16(1)
	w2.WriteInt64(target)
	call(protocol.NewPacketWithAutoPrevAct(protocol.ActionIDFatePickup, w2.Bytes()),
		protocol.ActionIDFatePickup, "C count+int64+prevAct")
	afterC := listTemp("after-C")
	slog.Info("领取变体结论",
		"before", len(ids), "after_A", len(afterA), "after_B", len(afterB), "after_C", len(afterC))
}