//go:build probe

// 目标: 原样打印 4/1 enter_mission 的成功回包，确认首通关卡是否下发怪物编队。
//
// 背景: mission 666（古城废墟(3)）进入成功后，story_mission 在回包 [18:20] 读到
// mCnt=0，回退 gamedata Missions.monsters（1587）后 4/2 直接把连接打为
// connection reset。需要区分两种可能：
//
//	1. 服务端确实没有下发编队（特殊场景关卡，需要客户端 templet/mission 数据）；
//	2. 编队存在但偏移量不同（可据此直接修正解析，不再依赖客户端资源）。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  SXD_PROBE_MISSION_ID=666 SXD_PROBE_MAP_ID=23 \
//	  go run -tags=probe test/probes/probe_story_enter_dump_live.go
//
// 只做 4/0 → 4/1，不发送 4/2 战斗，不消耗体力、不触发连接重置。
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

const actionMissionPlotPrep uint32 = 0x00040019 // 4/25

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
	missionID := int32(666)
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

	// 与 story_mission 一致的前置链：4/0 → 4/25 → 4/1。
	c, cc := context.WithTimeout(ctx, 8*time.Second)
	secResp, secErr := sess.Call(c,
		protocol.BuildMissionGetSectionsPacket(mapID, sess.LastAckActionID()),
		protocol.ActionIDMissionGetSections)
	cc()
	if secErr != nil || secResp == nil {
		slog.Error("get_sections 失败", "err", secErr)
		return
	}
	if sections, pErr := protocol.ParseMissionGetSectionsResponse(secResp.Payload); pErr == nil {
		for _, sec := range sections {
			if int(sec.MissionID) == int(missionID) {
				slog.Info("目标关卡状态", "mission_id", missionID, "status", sec.Status)
			}
		}
	}

	prepCtx, prepCancel := context.WithTimeout(ctx, 8*time.Second)
	_, prepErr := sess.Call(prepCtx,
		protocol.NewPacketWithExplicitPrevAct(actionMissionPlotPrep, nil, sess.LastRxActionID()),
		actionMissionPlotPrep)
	prepCancel()
	if prepErr != nil {
		slog.Warn("4/25 无回包（继续）", "err", prepErr)
	}

	enterCtx, enterCancel := context.WithTimeout(ctx, 8*time.Second)
	enterResp, enterErr := sess.Call(enterCtx,
		protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDMissionPlotEnter,
			int32Bytes(missionID), sess.LastRxActionID()),
		protocol.ActionIDMissionPlotEnter)
	enterCancel()
	if enterErr != nil || enterResp == nil {
		slog.Error("enter_mission 无回包", "err", enterErr)
		return
	}
	payload := enterResp.Payload
	slog.Info("enter_mission 回包", "len", len(payload), "hex", hex.EncodeToString(payload))
	if len(payload) > 0 {
		slog.Info("首字节结果", "status", fmt.Sprintf("0x%02X", payload[0]))
	}
	if len(payload) >= 20 {
		mCnt := binary.BigEndian.Uint16(payload[18:20])
		slog.Info("按官方偏移解析怪物编队", "mcnt_at_18", mCnt, "tail_len", len(payload)-20)
		r := protocol.NewReader(payload[20:])
		for i := uint16(0); i < mCnt && r.Remaining() >= 4; i++ {
			mt, _ := r.ReadInt32()
			slog.Info("编队条目", "index", i+1, "monster_team_id", mt)
		}
	} else {
		slog.Warn("回包不足 20 字节，无法按官方偏移读取编队", "len", len(payload))
	}
}

func int32Bytes(v int32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	return b[:]
}