//go:build probe

// 目标: 验证 22/2 pickup_fate 的正确线格式，让临时命格真正入库。
//
// 背景: 官方 schema 为 request=[[Long]]（Uint16 count + Int64），但历史实测
// 「数组形态无回包、裸 Int64 回 SUCCESS 却无效果」。盘点显示命格背包实际只有
// 5/20（容量 20），并非背包已满；裸 Int64 的前 2 字节会被服务端当作数组 count
// （常见 ID 高 16 位为 0 → 空数组 → SUCCESS 无动作），因此本探针逐变体实测：
//
//	A: [Uint16 1][Int64 id]，无 PrevAct
//	B: [Uint16 1][Int64 id] + 显式 PrevAct=22/1
//
// 每个变体后重新 22/1 查询，判断临时命格是否真的减少。
//
// 运行（建议先停服，避免顶掉服务端会话）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_fate_pickup_verify_live.go
//
// 只领取临时命格（不消耗元宝、不改变猎命次数）。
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
	slog.Info("会话已激活", "role_id", roleCfg.RoleID)

	list := func(tag string) []protocol.TempFate {
		for _, raw := range []bool{false, true} {
			pkt := protocol.BuildFateTempListPacket()
			if raw {
				pkt = protocol.BuildFateTempListPacketRaw()
			}
			c, cc := context.WithTimeout(ctx, 6*time.Second)
			resp, e := sess.Call(c, pkt, protocol.ActionIDFateTempList)
			cc()
			if e != nil || resp == nil {
				continue
			}
			fates, pErr := protocol.ParseFateTempList(resp.Payload)
			if pErr != nil {
				slog.Warn("22/1 解析失败", "tag", tag, "err", pErr)
				continue
			}
			ids := make([]int64, 0, len(fates))
			for _, f := range fates {
				ids = append(ids, f.TempFateID)
			}
			slog.Info("22/1 临时命格", "tag", tag, "count", len(fates), "ids", ids)
			return fates
		}
		slog.Warn("22/1 无回包", "tag", tag)
		return nil
	}

	before := list("before")
	if len(before) == 0 {
		slog.Info("临时命格背包为空，无需领取")
		return
	}
	target := before[0].TempFateID
	slog.Info("尝试领取", "temp_fate_id", target)

	tryVariant := func(name string, pkt *protocol.Packet) bool {
		c, cc := context.WithTimeout(ctx, 6*time.Second)
		resp, e := sess.Call(c, pkt, protocol.ActionIDFatePickup)
		cc()
		if e != nil || resp == nil {
			slog.Warn("领取变体无回包", "variant", name, "err", e)
			return false
		}
		slog.Info("领取变体回包", "variant", name, "len", len(resp.Payload))
		time.Sleep(300 * time.Millisecond)
		after := list("after-" + name)
		if len(after) < len(before) {
			slog.Info("领取成功：临时命格已减少", "variant", name,
				"before", len(before), "after", len(after))
			return true
		}
		slog.Info("领取未生效：临时命格数量未变", "variant", name,
			"before", len(before), "after", len(after))
		return false
	}

	// E: [Uint8 count][Int64]（服务端可能按 1 字节读数组长度）
	wE := protocol.NewWriter()
	wE.WriteUint8(1)
	wE.WriteInt64(target)
	if tryVariant("E-u8-count", protocol.NewPacket(protocol.ActionIDFatePickup, wE.Bytes())) {
		return
	}

	// D: [Int32 count][Int64]（若服务端按 4 字节读数组长度，Uint16 前缀会被放大成天量元素）
	wD := protocol.NewWriter()
	wD.WriteInt32(1)
	wD.WriteInt64(target)
	if tryVariant("D-i32-count", protocol.NewPacket(protocol.ActionIDFatePickup, wD.Bytes())) {
		return
	}

	// D2: [Int32 count][Int64] + 显式 PrevAct=22/1
	if tryVariant("D2-i32-count-prev",
		protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDFatePickup, wD.Bytes(), protocol.ActionIDFateTempList)) {
		return
	}

	// C: 裸 Int64（对照）
	w2 := protocol.NewWriter()
	w2.WriteInt64(target)
	_ = tryVariant("C-bare-i64", protocol.NewPacket(protocol.ActionIDFatePickup, w2.Bytes()))

	// F: 先建立猎命师上下文 (22/0)，再按 Int32 数组领取
	c0, cc0 := context.WithTimeout(ctx, 6*time.Second)
	r0, e0 := sess.Call(c0, protocol.BuildFateGetNPCPacket(), protocol.ActionIDFateGetNPC)
	cc0()
	if e0 != nil || r0 == nil {
		slog.Warn("22/0 无回包", "err", e0)
	} else {
		slog.Info("22/0 回包", "len", len(r0.Payload))
		_ = tryVariant("F-after-getnpc", protocol.NewPacket(protocol.ActionIDFatePickup, wD.Bytes()))
	}
}
