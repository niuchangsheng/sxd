//go:build probe

// 目标: 二分定位「混合业务流量把服务端会话上下文用坏」的污染源。
//
// 背景: probe_context_reset_live 已证明——纯 0/6 老化 3 分钟不丢包；多模块
// 只读面板 + 96/0 的混合流量约 61s 后，无量劫海 853/2 与飞升 357/0 会被
// 静默丢弃，而同一时刻 0/6 正常。enter_town 无法恢复，只有新会话可以。
//
// 本探针对比不同流量形态，判断污染源是「96/0 控制请求」「跨模块切换」
// 还是「总请求量」：
//   - zero_six     : 只发 0/6（负对照）
//   - stc_only     : 只发 96/0 跨服凭据申请
//   - stc_once     : 开局发一次 96/0，其后只发 0/6
//   - panels_only  : 12 个模块只读面板轮换，不发 96/0
//   - same_module  : 反复发同一个模块面板（请求量对照）
//   - grouped      : 同样 12 个模块，但每个模块连续发 5 次再切换（分组对照）
//   - mix          : 生产混合（面板轮换 + 每 6 次一次 96/0，正对照）
//
// 目标请求默认无量劫海 853/2（已在完整混合下稳定复现 61s 丢包）。
//
// 运行（只读，不进入战斗、不领取奖励、不消耗元宝）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml TMPDIR=/home/tongchen/gotmp \
//	  go run -tags=probe test/probes/probe_context_polluter_bisect_live.go \
//	  -variant stc_only -server-id s1 -max-age 120s
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/protocol"
)

type panel struct {
	name  string
	build func(*client.RoleSession) *protocol.Packet
}

func panels() []panel {
	return []panel{
		{"email_info", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildEmailGetInfoPacket(s.LastActionID())
		}},
		{"find_immortal_panel", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildFindImmortalOpenPacket(s.LastActionID())
		}},
		{"treasure_house_info", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildTreasureHouseInfoPacket(s.LastActionID())
		}},
		{"master_practice_panel", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildMasterPracticePanelPacket(s.LastActionID())
		}},
		{"qimen_array_info", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildQiMenArrayInfoPacket(s.LastActionID())
		}},
		{"era_travel_state", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildEraTravelGetStatePacket(s.LastActionID())
		}},
		{"lingdao_status", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildLingDaoGetStatusPacket(s.LastActionID())
		}},
		{"huanshou_panel", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildHuanshouPanelPacket(s.LastActionID())
		}},
		{"wufa_field_info", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildWuFaFieldInfoPacket(s.LastActionID())
		}},
		{"refine_pool_panel", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildRefinePoolPanelPacket(s.LastActionID())
		}},
		{"sa_union_panel", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildSaUnionWorshipPanelPacketWithPrev(s.LastActionID())
		}},
		{"caravan_detail", func(s *client.RoleSession) *protocol.Packet {
			return protocol.BuildCaravanGetDetailPacket(s.LastActionID())
		}},
	}
}

// trafficCase 返回第 idx 次 tick 要发送的请求。
type trafficCase struct {
	name string
	next func(idx int, s *client.RoleSession) (string, *protocol.Packet)
}

func trafficCases() map[string]trafficCase {
	list := panels()
	zeroSix := func(s *client.RoleSession) *protocol.Packet {
		return protocol.BuildGetPlayerFunctionsPacket(s.LastActionID())
	}
	stc := func() *protocol.Packet {
		return protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil)
	}
	return map[string]trafficCase{
		"zero_six": {name: "zero_six", next: func(_ int, s *client.RoleSession) (string, *protocol.Packet) {
			return "get_player_functions_0_6", zeroSix(s)
		}},
		"stc_only": {name: "stc_only", next: func(_ int, _ *client.RoleSession) (string, *protocol.Packet) {
			return "stc_login_info_96_0", stc()
		}},
		"stc_once": {name: "stc_once", next: func(idx int, s *client.RoleSession) (string, *protocol.Packet) {
			if idx == 0 {
				return "stc_login_info_96_0", stc()
			}
			return "get_player_functions_0_6", zeroSix(s)
		}},
		"panels_only": {name: "panels_only", next: func(idx int, s *client.RoleSession) (string, *protocol.Packet) {
			p := list[idx%len(list)]
			return p.name, p.build(s)
		}},
		"same_module": {name: "same_module", next: func(_ int, s *client.RoleSession) (string, *protocol.Packet) {
			return "find_immortal_panel", list[1].build(s)
		}},
		"grouped": {name: "grouped", next: func(idx int, s *client.RoleSession) (string, *protocol.Packet) {
			p := list[(idx/5)%len(list)]
			return p.name, p.build(s)
		}},
		"mix": {name: "mix", next: func(idx int, s *client.RoleSession) (string, *protocol.Packet) {
			if idx%6 == 5 {
				return "stc_login_info_96_0", stc()
			}
			p := list[idx%len(list)]
			return p.name, p.build(s)
		}},
	}
}

func main() {
	variant := flag.String("variant", "mix", "流量形态: zero_six|stc_only|stc_once|panels_only|same_module|grouped|mix")
	targetName := flag.String("target", "wuliang", "目标: wuliang | levitate")
	serverID := flag.String("server-id", "", "目标区服 ID")
	roleName := flag.String("role", "", "目标角色名")
	maxAge := flag.Duration("max-age", 120*time.Second, "最长观测时间")
	flag.Parse()

	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/qq.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("配置加载失败", "err", err)
		return
	}
	if len(cfg.Accounts) == 0 || len(cfg.Accounts[0].Roles) == 0 {
		slog.Error("配置文件缺少账号/角色")
		return
	}
	acc := cfg.Accounts[0]
	var role *config.RoleConfig
	for i := range acc.Roles {
		r := &acc.Roles[i]
		if *serverID != "" && r.ServerID != *serverID {
			continue
		}
		if *roleName != "" && r.RoleName != *roleName {
			continue
		}
		role = r
		break
	}
	if role == nil {
		slog.Error("未找到匹配角色", "server_id", *serverID, "role", *roleName)
		return
	}

	tc := trafficCases()
	traffic, ok := tc[*variant]
	if !ok {
		slog.Error("未知 variant", "variant", *variant)
		return
	}

	var targetNameResolved string
	var targetBuild func() *protocol.Packet
	var targetCandidates []struct {
		name  string
		build func() *protocol.Packet
	}
	switch *targetName {
	case "wuliang":
		targetCandidates = []struct {
			name  string
			build func() *protocol.Packet
		}{
			{"wuliang_853_2_ch1", func() *protocol.Packet { return protocol.BuildEraInfiniteChapterPacket(1) }},
			{"wuliang_853_2_ch2", func() *protocol.Packet { return protocol.BuildEraInfiniteChapterPacket(2) }},
		}
	case "levitate":
		targetCandidates = []struct {
			name  string
			build func() *protocol.Packet
		}{
			{"levitate_357_0_type_role", func() *protocol.Packet {
				return protocol.BuildLevitateInfoPacket(protocol.LevitateTypeRole)
			}},
			{"levitate_357_0_type_main", func() *protocol.Packet {
				return protocol.BuildLevitateInfoPacket(protocol.LevitateTypeMainRole)
			}},
		}
	default:
		slog.Error("未知 target", "target", *targetName)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), *maxAge+180*time.Second)
	defer cancel()

	ticketCache := platform.NewTicketCache(90 * time.Minute)
	auth, err := platform.NewXindongAuthenticator()
	if err != nil {
		slog.Error("创建认证器失败", "err", err)
		return
	}
	auth.SetCookie(acc.Cookie)
	ticketCache.RegisterAuthenticator(auth)
	ticketCache.Invalidate(acc.Platform, acc.Username, role.ServerID)
	ticket, err := ticketCache.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, role.ServerID)
	if err != nil {
		slog.Error("换票失败", "err", err)
		return
	}

	rc := client.SessionConfig{
		RoleID:               fmt.Sprintf("%s-%s", role.ServerID, role.RoleName),
		RoleName:             role.RoleName,
		Username:             acc.Username,
		ServerAddr:           ticket.GatewayURL,
		ServerID:             role.ServerID,
		Platform:             acc.Platform,
		Authenticator:        client.DefaultAuthenticator,
		MaxReconnectAttempts: 5,
	}
	client.ApplyTicket(&rc, ticket)

	sess := client.NewRoleSession(rc)
	if err := sess.Start(ctx); err != nil {
		slog.Error("启动会话失败", "err", err)
		return
	}
	defer sess.Close()
	deadline := time.Now().Add(120 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		slog.Error("会话未激活", "state", sess.State())
		return
	}
	ps := sess.GetPlayerState()
	slog.Info("会话已激活", "config", cfgPath, "role", rc.RoleID, "variant", traffic.name,
		"player_id", ps.PlayerID, "town_id", ps.TownID, "town_map_id", ps.TownMapID)

	call := func(pkt *protocol.Packet, timeout time.Duration) (*protocol.Packet, error) {
		c, ccancel := context.WithTimeout(ctx, timeout)
		defer ccancel()
		return sess.Call(c, pkt, pkt.ActionID)
	}
	isDrop := func(resp *protocol.Packet, err error) bool {
		return resp == nil && errors.Is(err, context.DeadlineExceeded)
	}

	// 新会话基线：目标请求必须可用，否则模块不可用。
	for _, cand := range targetCandidates {
		resp, err := call(cand.build(), 5*time.Second)
		if resp != nil && err == nil {
			targetNameResolved, targetBuild = cand.name, cand.build
			break
		}
		slog.Warn("新会话基线无回包", "target", cand.name, "err", err)
	}
	if targetBuild == nil {
		slog.Error("目标请求在新会话上均无回包，模块可能未开放", "target", *targetName)
		return
	}
	slog.Info("基线可用", "variant", traffic.name, "target", targetNameResolved)

	checkpoints := []time.Duration{30 * time.Second, 60 * time.Second, 90 * time.Second, 120 * time.Second}
	lastTick := time.Now()
	tick := 0
	drops := 0
	for _, cp := range checkpoints {
		if cp > *maxAge {
			break
		}
		for time.Since(sess.ConnectionSince()) < cp {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(1500 * time.Millisecond)
			if time.Since(lastTick) >= 4*time.Second {
				lastTick = time.Now()
				name, pkt := traffic.next(tick, sess)
				tick++
				if pkt != nil {
					resp, err := call(pkt, 2500*time.Millisecond)
					if isDrop(resp, err) {
						drops++
						slog.Info("混合流量请求无回包", "variant", traffic.name,
							"req", name, "age", time.Since(sess.ConnectionSince()).Round(time.Second))
					}
				}
			}
		}

		age := time.Since(sess.ConnectionSince())
		resp, err := call(targetBuild(), 5*time.Second)
		if resp != nil && err == nil {
			slog.Info("目标请求正常", "variant", traffic.name, "target", targetNameResolved,
				"age", age.Round(time.Second), "traffic_requests", tick, "traffic_drops", drops)
			continue
		}
		if !isDrop(resp, err) {
			slog.Error("目标请求非静默丢包错误", "err", err)
			return
		}
		linkResp, linkErr := call(protocol.BuildGetPlayerFunctionsPacket(sess.LastBusinessActionID()), 3*time.Second)
		slog.Warn("目标请求静默丢包", "variant", traffic.name, "target", targetNameResolved,
			"age", age.Round(time.Second), "traffic_requests", tick, "traffic_drops", drops,
			"link_ok", linkResp != nil && linkErr == nil)
		return
	}

	slog.Info("观测结束：未复现目标丢包", "variant", traffic.name,
		"target", targetNameResolved, "max_age", *maxAge, "traffic_requests", tick, "traffic_drops", drops)
}
