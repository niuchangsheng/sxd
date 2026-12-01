//go:build probe

// 目标: 在干净会话上对 22/2 做变体矩阵实验，找出服务端真正接受的线格式。
//
// 已确认: 官方抓包 22/2 = [Uint16 count][count × Int64][Uint32 PrevAct]，且
// 发出前刚完成 22/20 get_scrap_amount 与 22/31 get_ming_gong_info。我方照抄
// 顺序仍被静默丢弃（裸 Int64 则回 SUCCESS+空 gridList，无动作）。本探针按
// 变体逐个尝试并复核 22/1 是否减少，找到可用组合即停止。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_fate_pickup_matrix_live.go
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

const actionFateScrapAmount uint32 = 0x00160014 // 22/20 get_scrap_amount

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
	ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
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
	rawPrev := func(action uint32) *protocol.Packet {
		pkt := protocol.NewPacket(action, []byte{0, 0, 0, 0})
		pkt.HasPrevAct = true
		return pkt
	}
	list := func(tag string) int {
		resp := call(tag, protocol.BuildFateTempListPacket(), protocol.ActionIDFateTempList, 5*time.Second)
		if resp == nil {
			return -1
		}
		fates, pErr := protocol.ParseFateTempList(resp.Payload)
		if pErr != nil {
			return -1
		}
		ids := make([]int64, 0, len(fates))
		for _, f := range fates {
			ids = append(ids, f.TempFateID)
		}
		slog.Info("临时命格", "tag", tag, "count", len(fates), "ids", ids)
		return len(fates)
	}
	// 官方打开猎命界面的前置：262/0 MainRoleSaint.get_info → 22/30
	// get_fate_inn_upgrade_flag[playerId] → 22/0 → 22/1 → 22/20 → 22/31。
	call("262/0", rawPrev(0x01060000), 0x01060000, 5*time.Second)
	call("22/30", protocol.NewPacket(0x0016001E, int32Bytes(sess.PlayerID())), 0x0016001E, 5*time.Second)
	call("22/0", protocol.BuildFateGetNPCPacket(), protocol.ActionIDFateGetNPC, 5*time.Second)
	call("22/20", rawPrev(actionFateScrapAmount), actionFateScrapAmount, 5*time.Second)
	call("22/31", protocol.BuildFateMingGongInfoPacket(), protocol.ActionIDFateMingGongInfo, 5*time.Second)
	before := list("22/1-before")
	if before <= 0 {
		slog.Info("临时背包为空，无法测试", "count", before)
		return
	}
	// 取当前首个临时命格 ID
	resp := call("22/1-ids", protocol.BuildFateTempListPacket(), protocol.ActionIDFateTempList, 5*time.Second)
	fates, _ := protocol.ParseFateTempList(resp.Payload)
	target := fates[0].TempFateID
	slog.Info("测试目标", "temp_fate_id", target)

	array := func(prev uint32) []byte {
		w := protocol.NewWriter()
		w.WriteUint16(1)
		w.WriteInt64(target)
		if prev != 0 {
			w.WriteUint32(prev)
		}
		return w.Bytes()
	}
	try := func(name string, payload []byte, withExplicit bool, prev uint32) bool {
		var pkt *protocol.Packet
		if withExplicit {
			body := payload[:len(payload)-4]
			pkt = protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDFatePickup, body, prev)
		} else {
			pkt = protocol.NewPacket(protocol.ActionIDFatePickup, payload)
		}
		if r := call("22/2-"+name, pkt, protocol.ActionIDFatePickup, 6*time.Second); r != nil {
			if res, pErr := protocol.ParseFatePickupResult(r.Payload); pErr == nil {
				slog.Info("22/2 结果", "variant", name, "result", res.Result, "items", res.ItemIDs)
			}
		}
		if n := list("22/1-after-" + name); n >= 0 && n < before {
			slog.Info("领取成功", "variant", name, "before", before, "after", n)
			return true
		}
		return false
	}

	variants := []struct {
		name     string
		payload  []byte
		explicit bool
		prev     uint32
	}{
		{"A-u16-prev31", array(protocol.ActionIDFateMingGongInfo), true, protocol.ActionIDFateMingGongInfo},
		{"B-u16-prev20", array(actionFateScrapAmount), true, actionFateScrapAmount},
		{"C-u16-prev1", array(protocol.ActionIDFateTempList), true, protocol.ActionIDFateTempList},
		{"D-u16-noprev", array(0), false, 0},
		{"E-bare-prev31", append(int64Bytes(target), 0, 0x16, 0, 0x1f), true, protocol.ActionIDFateMingGongInfo},
	}
	// F: 原样重放抓包中的 22/2 载荷（7 个旧 ID），只看服务端是否响应该形态。
	captureHex := "0007000000003bbfc519000000003bc014f4000000003bc01558000000003bc0bf77000000003bc0c259000000003bc24967000000003bc331530016001f"
	captureBytes := make([]byte, len(captureHex)/2)
	for i := 0; i < len(captureBytes); i++ {
		var v int
		_, _ = fmt.Sscanf(captureHex[i*2:i*2+2], "%02x", &v)
		captureBytes[i] = byte(v)
	}
	if r := call("22/2-F-replay-capture", protocol.NewPacket(protocol.ActionIDFatePickup, captureBytes),
		protocol.ActionIDFatePickup, 6*time.Second); r != nil {
		if res, pErr := protocol.ParseFatePickupResult(r.Payload); pErr == nil {
			slog.Info("22/2 抓包重放结果", "result", res.Result, "items", res.ItemIDs)
		}
	}

	// P: 流水线形态——22/31 不等回包（Send），50ms 后立即发 22/2 数组+prev31。
	// 官方抓包中 22/2 先于 22/31 的回包发出（062261 vs 062291）。
	_ = sess.Send(protocol.BuildFateMingGongInfoPacket())
	time.Sleep(50 * time.Millisecond)
	if r := call("22/2-P-pipeline", protocol.NewPacket(protocol.ActionIDFatePickup,
		array(protocol.ActionIDFateMingGongInfo)), protocol.ActionIDFatePickup, 8*time.Second); r != nil {
		if res, pErr := protocol.ParseFatePickupResult(r.Payload); pErr == nil {
			slog.Info("22/2 流水线结果", "result", res.Result, "items", res.ItemIDs)
		}
	}
	if n := list("22/1-after-P"); n >= 0 && n < before {
		slog.Info("领取成功", "variant", "P-pipeline", "before", before, "after", n)
		return
	}

	// L: count=1 有效 ID，长等待 25 秒，排除服务端延迟回包。
	wL := protocol.NewWriter()
	wL.WriteUint16(1)
	wL.WriteInt64(target)
	_ = wL
	if r := call("22/2-L-longwait", protocol.NewPacket(protocol.ActionIDFatePickup, array(protocol.ActionIDFateMingGongInfo)),
		protocol.ActionIDFatePickup, 25*time.Second); r != nil {
		if res, pErr := protocol.ParseFatePickupResult(r.Payload); pErr == nil {
			slog.Info("22/2 longwait 结果", "result", res.Result, "items", res.ItemIDs)
		}
	}
	if n := list("22/1-after-L"); n >= 0 && n < before {
		slog.Info("领取成功", "variant", "L-longwait", "before", before, "after", n)
		return
	}

	// H: count=2（同一个有效 ID 两次），若仍有回包则确认 count=1 是服务端边界。
	wH := protocol.NewWriter()
	wH.WriteUint16(2)
	wH.WriteInt64(target)
	wH.WriteInt64(target)
	hPayload := append(wH.Bytes(), 0, 0x16, 0, 0x1f)
	if r := call("22/2-H-dup", protocol.NewPacket(protocol.ActionIDFatePickup, hPayload),
		protocol.ActionIDFatePickup, 6*time.Second); r != nil {
		if res, pErr := protocol.ParseFatePickupResult(r.Payload); pErr == nil {
			slog.Info("22/2 dup 结果", "result", res.Result, "items", res.ItemIDs)
		}
	}
	if n := list("22/1-after-H"); n >= 0 && n < before {
		slog.Info("领取成功", "variant", "H-dup", "before", before, "after", n)
		return
	}

	// G: count=2（有效 ID + 无效 ID），检验 count=1 是否触发服务端静默丢弃。
	wG := protocol.NewWriter()
	wG.WriteUint16(2)
	wG.WriteInt64(target)
	wG.WriteInt64(0x999999)
	gPayload := append(wG.Bytes(), 0, 0x16, 0, 0x1f)
	if r := call("22/2-G-count2", protocol.NewPacket(protocol.ActionIDFatePickup, gPayload),
		protocol.ActionIDFatePickup, 6*time.Second); r != nil {
		if res, pErr := protocol.ParseFatePickupResult(r.Payload); pErr == nil {
			slog.Info("22/2 count2 结果", "result", res.Result, "items", res.ItemIDs)
		}
	}
	if n := list("22/1-after-G"); n >= 0 && n < before {
		slog.Info("领取成功", "variant", "G-count2", "before", before, "after", n)
		return
	}

	for _, v := range variants {
		if try(v.name, v.payload, v.explicit, v.prev) {
			return
		}
	}
	slog.Info("所有 22/2 变体均未生效")
}

func int64Bytes(v int64) []byte {
	b := make([]byte, 8)
	for i := 0; i < 8; i++ {
		b[i] = byte(v >> (56 - 8*i))
	}
	return b
}

func int32Bytes(v int32) []byte {
	b := make([]byte, 4)
	b[0] = byte(v >> 24)
	b[1] = byte(v >> 16)
	b[2] = byte(v >> 8)
	b[3] = byte(v)
	return b
}
