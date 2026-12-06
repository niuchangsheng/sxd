//go:build probe

// 目标: 验证「老会话静默丢包」能否用 enter_town（1/0）重置业务上下文，
// 从而避免整条共享 TCP 链路重建。
//
// 背景: 无量劫海/飞升等带参请求在会话老化后会被服务端静默丢弃，同请求在
// 重建连接后立即恢复。当前例程用 EnsureFreshConnection 拆整条共享连接；
// 本探针比较三种恢复手段：
//  1. 不重置直接重试（判断是否瞬时抖动）
//  2. ReturnToTown / enter_town（场景复位，不重放登录握手）
//  3. EnsureFreshConnectionForce（重建 TCP，作为正对照）
//
// 同时在第 2 步之后用 0/6 只读请求确认链路本身仍然健康。
//
// 运行命令（只读，不进入战斗、不领取奖励、不消耗元宝）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml TMPDIR=/home/tongchen/gotmp \
//	  go run -tags=probe test/probes/probe_context_reset_live.go -target levitate
//	SXD_CONFIG=configs/niuchangsheng.yaml TMPDIR=/home/tongchen/gotmp \
//	  go run -tags=probe test/probes/probe_context_reset_live.go -target wuliang -server-id s1
//
// -target: levitate (357/0 信息面板) | wuliang (853/2 章节面板)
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

type probeTarget struct {
	name  string
	build func() *protocol.Packet
}

func targetCandidates(kind string) []probeTarget {
	switch kind {
	case "levitate":
		return []probeTarget{
			{"levitate_357_0_type_role", func() *protocol.Packet {
				return protocol.BuildLevitateInfoPacket(protocol.LevitateTypeRole)
			}},
			{"levitate_357_0_type_main", func() *protocol.Packet {
				return protocol.BuildLevitateInfoPacket(protocol.LevitateTypeMainRole)
			}},
		}
	case "wuliang":
		return []probeTarget{
			{"wuliang_853_2_ch1", func() *protocol.Packet {
				return protocol.BuildEraInfiniteChapterPacket(1)
			}},
			{"wuliang_853_2_ch2", func() *protocol.Packet {
				return protocol.BuildEraInfiniteChapterPacket(2)
			}},
		}
	default:
		return nil
	}
}

type mixRequest struct {
	name  string
	build func(*client.RoleSession) *protocol.Packet
}

// productionMix 模拟自动化启动窗口内的多模块只读业务流量，用于把 PrevAct 链
// 推进到与线上相同的混合状态。全部为只读面板/查询，不含写操作。
func productionMix() []mixRequest {
	return []mixRequest{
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

func main() {
	targetName := flag.String("target", "levitate", "目标: levitate | wuliang")
	useMix := flag.Bool("mix", true, "老化期间模拟生产多模块只读业务流量")
	serverID := flag.String("server-id", "", "目标区服 ID (留空取配置文件首个角色)")
	roleName := flag.String("role", "", "目标角色名 (留空取该区服首个角色)")
	maxAge := flag.Duration("max-age", 4*time.Minute, "最长老化时间")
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

	ctx, cancel := context.WithTimeout(context.Background(), *maxAge+180*time.Second)
	defer cancel()

	tc := platform.NewTicketCache(90 * time.Minute)
	auth, err := platform.NewXindongAuthenticator()
	if err != nil {
		slog.Error("创建认证器失败", "err", err)
		return
	}
	auth.SetCookie(acc.Cookie)
	tc.RegisterAuthenticator(auth)
	tc.Invalidate(acc.Platform, acc.Username, role.ServerID)
	ticket, err := tc.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, role.ServerID)
	if err != nil {
		slog.Error("换票失败", "err", err)
		return
	}

	rc := client.SessionConfig{
		RoleID:        fmt.Sprintf("%s-%s", role.ServerID, role.RoleName),
		RoleName:      role.RoleName,
		Username:      acc.Username,
		ServerAddr:    ticket.GatewayURL,
		ServerID:      role.ServerID,
		Platform:      acc.Platform,
		Authenticator: client.DefaultAuthenticator,
		// 自动化任务刚停止时网关可能仍在释放旧会话：给握手重试留出窗口。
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
	slog.Info("会话已激活", "config", cfgPath, "role", rc.RoleID,
		"player_id", ps.PlayerID, "town_id", ps.TownID, "town_map_id", ps.TownMapID)

	candidates := targetCandidates(*targetName)
	if len(candidates) == 0 {
		slog.Error("未知 target", "target", *targetName)
		return
	}

	call := func(pkt *protocol.Packet, timeout time.Duration) (*protocol.Packet, error) {
		c, ccancel := context.WithTimeout(ctx, timeout)
		defer ccancel()
		return sess.Call(c, pkt, pkt.ActionID)
	}
	isDrop := func(resp *protocol.Packet, err error) bool {
		return resp == nil && errors.Is(err, context.DeadlineExceeded)
	}

	// 1. 新会话基线上找到一个能响应的目标请求；连新会话都不回包说明模块不可用。
	var target probeTarget
	var baselineResp *protocol.Packet
	for _, cand := range candidates {
		resp, err := call(cand.build(), 5*time.Second)
		if resp != nil && err == nil {
			target, baselineResp = cand, resp
			break
		}
		slog.Warn("新会话基线无回包，尝试下一个目标变体",
			"target", cand.name, "err", err)
	}
	if target.build == nil {
		slog.Error("目标请求在新会话上均无回包，模块可能未开放，探针中止",
			"kind", *targetName)
		return
	}
	slog.Info("新会话基线可用", "target", target.name,
		"payload_len", len(baselineResp.Payload),
		"payload_head", fmt.Sprintf("%X", baselineResp.Payload[:min(8, len(baselineResp.Payload))]))

	// 2. 老化会话：期间每 10 秒发一次 0/6，并按 4 秒节奏轮换多模块只读业务
	//    （含周期性 96/0 跨服凭据申请），复现生产链路的混合 PrevAct 状态。
	checkpoints := []time.Duration{30 * time.Second, 60 * time.Second, 90 * time.Second, 120 * time.Second, 180 * time.Second, 240 * time.Second}
	mix := productionMix()
	mixIdx := 0
	lastFiller := time.Now()
	lastMix := time.Now()
	for _, cp := range checkpoints {
		if cp > *maxAge {
			break
		}
		for time.Since(sess.ConnectionSince()) < cp {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(2 * time.Second)
			if *useMix && time.Since(lastMix) >= 4*time.Second {
				lastMix = time.Now()
				var pkt *protocol.Packet
				var name string
				// 每 6 次混入一次 96/0，模拟常驻跨服保活的凭据申请。
				if mixIdx%6 == 5 {
					name = "stc_login_info_96_0"
					pkt = protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil)
				} else {
					m := mix[mixIdx%len(mix)]
					name = m.name
					pkt = m.build(sess)
				}
				mixIdx++
				if pkt != nil {
					resp, err := call(pkt, 2500*time.Millisecond)
					if isDrop(resp, err) {
						slog.Info("业务混合请求无回包", "name", name,
							"age", time.Since(sess.ConnectionSince()).Round(time.Second))
					}
				}
			}
			if time.Since(lastFiller) >= 10*time.Second {
				lastFiller = time.Now()
				pkt := protocol.BuildGetPlayerFunctionsPacket(sess.LastBusinessActionID())
				resp, err := call(pkt, 3*time.Second)
				if isDrop(resp, err) {
					slog.Warn("老化期间 0/6 只读请求也丢包", "age", time.Since(sess.ConnectionSince()).Round(time.Second))
				}
			}
		}

		age := time.Since(sess.ConnectionSince())
		resp, err := call(target.build(), 5*time.Second)
		if resp != nil && err == nil {
			slog.Info("目标请求正常", "target", target.name,
				"age", age.Round(time.Second), "payload_len", len(resp.Payload))
			continue
		}
		if !isDrop(resp, err) {
			slog.Error("目标请求非静默丢包错误，探针中止", "target", target.name,
				"age", age.Round(time.Second), "err", err)
			return
		}

		// 3. 静默丢包出现：先确认链路是否仍健康。
		slog.Warn("目标请求静默丢包", "target", target.name, "age", age.Round(time.Second))
		linkResp, linkErr := call(protocol.BuildGetPlayerFunctionsPacket(sess.LastBusinessActionID()), 3*time.Second)
		linkOK := linkResp != nil && linkErr == nil
		slog.Info("丢包后的链路健康检查", "link_ok", linkOK,
			"last_business", fmt.Sprintf("0x%08X", sess.LastBusinessActionID()),
			"last_rx", fmt.Sprintf("0x%08X", sess.LastRxActionID()))

		// 4. 对照 A：不重置直接重试。
		retryResp, retryErr := call(target.build(), 4*time.Second)
		if retryResp != nil && retryErr == nil {
			slog.Info("A) 不重置直接重试成功（瞬时抖动）", "target", target.name)
			continue
		}
		if !isDrop(retryResp, retryErr) {
			slog.Warn("A) 不重置重试返回非丢包错误", "err", retryErr)
		} else {
			slog.Info("A) 不重置重试仍然丢包", "target", target.name)
		}

		// 5. 对照 B：enter_town 场景复位后重试。
		townOK := sess.ReturnToTown(ctx, 5*time.Second)
		slog.Info("B) enter_town 复位结果", "ok", townOK,
			"last_business", fmt.Sprintf("0x%08X", sess.LastBusinessActionID()),
			"last_ack", fmt.Sprintf("0x%08X", sess.LastAckActionID()))
		townRetry, townErr := call(target.build(), 4*time.Second)
		if townRetry != nil && townErr == nil {
			slog.Info("B) enter_town 复位后重试成功 => 可用场景复位替代 TCP 重建",
				"target", target.name)
			return
		}
		if !isDrop(townRetry, townErr) {
			slog.Warn("B) enter_town 后重试返回非丢包错误", "err", townErr)
		} else {
			slog.Info("B) enter_town 后重试仍然丢包", "target", target.name)
		}

		// 6. 对照 C：重建 TCP 后重试（正对照，证明请求本身有效）。
		slog.Info("C) 强制重建连接后重试", "target", target.name)
		if fErr := sess.EnsureFreshConnectionForce(ctx); fErr != nil {
			slog.Error("强制重建失败", "err", fErr)
			return
		}
		freshResp, freshErr := call(target.build(), 5*time.Second)
		slog.Info("C) 重建后重试结果", "ok", freshResp != nil && freshErr == nil,
			"target", target.name, "err", freshErr)
		return
	}

	slog.Info("探针结束：直到最大老化时间仍未复现静默丢包",
		"target", target.name, "max_age", *maxAge)
}
