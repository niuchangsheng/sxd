//go:build probe

// 目标: 线上验证 PrevAct Builder 迁移后的真实发包尾链。
//
// 对每个只读面板请求，Builder 传入哨兵值 0xDEADBEEF：
//   - 迁移为发送时填充 (NewPacketWithAutoPrevActTail) 的 Builder：实际写出帧的
//     尾 4 字节必须等于发送前的会话业务锚点，而不是哨兵；
//   - 显式锚点 (NewPacketWithExplicitPrevActTail) 的 Builder：尾 4 字节必须
//     原样保留哨兵。
//
// 探针在自定义 Dialer 上包一层 tapConn，直接解析客户端写出的原始帧，
// 因此校验不依赖服务端是否回包（功能未开放/未加入仙盟也会静默丢包）。
//
// 运行命令（ncs / qq）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml TMPDIR=/home/tongchen/gotmp \
//	  go run -tags=probe test/probes/probe_prevact_builder_live.go
//	SXD_CONFIG=configs/qq.yaml TMPDIR=/home/tongchen/gotmp \
//	  go run -tags=probe test/probes/probe_prevact_builder_live.go
//
// 只读请求，不进入战斗、不领取奖励、不消耗元宝。
//
// 实测结果 (2026-12-06):
//   - ncs s0 (niuchangsheng/遁一): 23/23 尾链匹配, 15 应答 / 8 未开放丢包
//   - ncs s1 (niuchangsheng/曹植始.s1): 23/23 尾链匹配, 18 应答 / 5 未开放丢包
//   - qq s0 (tongchen/同尘): 23/23 尾链匹配, 18 应答 / 5 未开放丢包
//
// 未开放模块的静默丢包不影响校验：探针直接读取写出的原始帧尾链。
package main

import (
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/protocol"
)

const (
	sentinelPrevAct uint32 = 0xDEADBEEF
	requestTimeout         = 2500 * time.Millisecond
)

type sentFrame struct {
	seq       int64
	actionID  uint32
	tail      uint32
	payloadLn int
}

// tapConn 记录客户端写出的每一帧（protocol.WritePacket 每次 Write 恰好一帧）。
type tapConn struct {
	net.Conn
	mu     sync.Mutex
	frames []sentFrame
}

func (c *tapConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if len(p) >= protocol.HeaderSize {
		bodyLen := binary.BigEndian.Uint32(p[0:4])
		actionID := binary.BigEndian.Uint32(p[4:8])
		if int(bodyLen) >= protocol.ActionIDSize && int(bodyLen) <= len(p)-4 {
			payload := p[protocol.HeaderSize : 4+int(bodyLen)]
			var tail uint32
			if len(payload) >= 4 {
				tail = binary.BigEndian.Uint32(payload[len(payload)-4:])
			}
			c.mu.Lock()
			c.frames = append(c.frames, sentFrame{
				seq:       int64(len(c.frames) + 1),
				actionID:  actionID,
				tail:      tail,
				payloadLn: len(payload),
			})
			c.mu.Unlock()
		}
	}
	return n, err
}

func (c *tapConn) mark() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return int64(len(c.frames))
}

// lastFrameSince 返回 seq 之后、指定 ActionID 的最后一帧。
func (c *tapConn) lastFrameSince(mark int64, actionID uint32) (sentFrame, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var got sentFrame
	found := false
	for _, f := range c.frames[mark:] {
		if f.actionID == actionID {
			got, found = f, true
		}
	}
	return got, found
}

type tapHolder struct {
	mu sync.Mutex
	c  *tapConn
}

func (h *tapHolder) set(c *tapConn) {
	h.mu.Lock()
	h.c = c
	h.mu.Unlock()
}

func (h *tapHolder) get() *tapConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.c
}

type probeCase struct {
	name     string
	explicit bool
	build    func(prev uint32) *protocol.Packet
}

func main() {
	serverID := flag.String("server-id", "", "目标区服 ID (留空取配置文件首个角色)")
	roleName := flag.String("role", "", "目标角色名 (留空取该区服首个角色)")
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

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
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

	holder := &tapHolder{}
	dialer := func(ctx context.Context, network, addr string) (net.Conn, error) {
		d := net.Dialer{Timeout: 5 * time.Second, KeepAlive: 45 * time.Second}
		conn, err := d.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		t := &tapConn{Conn: conn}
		holder.set(t)
		return t, nil
	}

	rc := client.SessionConfig{
		RoleID:               fmt.Sprintf("%s-%s", role.ServerID, role.RoleName),
		RoleName:             role.RoleName,
		Username:             acc.Username,
		ServerAddr:           ticket.GatewayURL,
		ServerID:             role.ServerID,
		Platform:             acc.Platform,
		Authenticator:        client.DefaultAuthenticator,
		MaxReconnectAttempts: 1,
		HeartbeatInterval:    time.Hour, // 排除心跳对锚点观察的干扰
		Dialer:               dialer,
	}
	client.ApplyTicket(&rc, ticket)

	sess := client.NewRoleSession(rc)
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
	ps := sess.GetPlayerState()
	slog.Info("会话已激活", "config", cfgPath, "role", rc.RoleID,
		"player_id", ps.PlayerID, "town_id", ps.TownID, "town_map_id", ps.TownMapID,
		"last_business", fmt.Sprintf("0x%08X", sess.LastBusinessActionID()))

	cases := []probeCase{
		// auto：期望发送时覆盖
		{"email_info", false, func(p uint32) *protocol.Packet { return protocol.BuildEmailGetInfoPacket(p) }},
		{"find_immortal_panel", false, func(p uint32) *protocol.Packet { return protocol.BuildFindImmortalOpenPacket(p) }},
		{"find_immortal_tokens", false, func(p uint32) *protocol.Packet { return protocol.BuildFindImmortalGetXunXianLingPacket(p) }},
		{"faction_god_info", false, func(p uint32) *protocol.Packet { return protocol.BuildFactionGodInfoPacket(p) }},
		{"faction_blessing_count", false, func(p uint32) *protocol.Packet { return protocol.BuildFactionGetBlessingCountPacket(p) }},
		{"lucky_wheel_open", false, func(p uint32) *protocol.Packet { return protocol.BuildLuckyWheelOpenPacket(p) }},
		{"rollcake_count", false, func(p uint32) *protocol.Packet { return protocol.BuildRollCakeGetCountPacket(p) }},
		{"treasure_house_info", false, func(p uint32) *protocol.Packet { return protocol.BuildTreasureHouseInfoPacket(p) }},
		{"master_practice_panel", false, func(p uint32) *protocol.Packet { return protocol.BuildMasterPracticePanelPacket(p) }},
		{"qimen_array_info", false, func(p uint32) *protocol.Packet { return protocol.BuildQiMenArrayInfoPacket(p) }},
		{"era_travel_state", false, func(p uint32) *protocol.Packet { return protocol.BuildEraTravelGetStatePacket(p) }},
		{"lingdao_status", false, func(p uint32) *protocol.Packet { return protocol.BuildLingDaoGetStatusPacket(p) }},
		{"huanshou_panel", false, func(p uint32) *protocol.Packet { return protocol.BuildHuanshouPanelPacket(p) }},
		{"wufa_field_info", false, func(p uint32) *protocol.Packet { return protocol.BuildWuFaFieldInfoPacket(p) }},
		{"refine_pool_panel", false, func(p uint32) *protocol.Packet { return protocol.BuildRefinePoolPanelPacket(p) }},
		{"sa_union_worship_panel", false, func(p uint32) *protocol.Packet {
			return protocol.BuildSaUnionWorshipPanelPacketWithPrev(p)
		}},
		{"caravan_detail", false, func(p uint32) *protocol.Packet { return protocol.BuildCaravanGetDetailPacket(p) }},

		// explicit：期望原样保留哨兵
		{"fairyland_main_panel", true, func(p uint32) *protocol.Packet {
			return protocol.BuildFairylandMainPanelWithPrevActPacket(p)
		}},
		{"era_rebirth_pool_panel", true, func(p uint32) *protocol.Packet {
			return protocol.BuildEraRebirthLandPoolPanelPrevActPacket(p)
		}},
		{"era_infinite_chapter", true, func(p uint32) *protocol.Packet {
			return protocol.BuildEraInfiniteChapterPacketWithPrev(1, p)
		}},
		{"practice_get_status", true, func(p uint32) *protocol.Packet {
			pkt, err := protocol.BuildPracticeGetStatusPacket(448, p)
			if err != nil {
				slog.Warn("构造 practice 封包失败", "err", err)
				return nil
			}
			return pkt
		}},
		{"seal_soul_get_tower_key", true, func(p uint32) *protocol.Packet {
			return protocol.BuildSealSoulGetTowerKeyPacket(p)
		}},
	}

	// enter_town 会切换场景，放最后。
	townID := ps.TownMapID
	if townID <= 0 {
		townID = ps.TownID
	}
	if townID > 0 {
		lastTown := int32(townID)
		cases = append(cases, probeCase{"enter_town", true, func(p uint32) *protocol.Packet {
			return protocol.BuildEnterTownWithPrevActPacket(lastTown, p)
		}})
	}

	dirty := false
	tailFail, noFrame, answered, dropped := 0, 0, 0, 0
	for _, c := range cases {
		if ctx.Err() != nil {
			slog.Warn("上下文到期，提前结束", "next", c.name)
			break
		}
		pkt := c.build(sentinelPrevAct)
		if pkt == nil {
			continue
		}

		expect := sentinelPrevAct
		if !c.explicit {
			expect = sess.LastBusinessActionID()
			if dirty {
				if ack := sess.LastAckActionID(); ack != 0 {
					expect = ack
				}
			}
		}

		tap := holder.get()
		var mark int64
		if tap != nil {
			mark = tap.mark()
		}

		cctx, ccancel := context.WithTimeout(ctx, requestTimeout)
		resp, callErr := sess.Call(cctx, pkt, pkt.ActionID)
		ccancel()

		outcome := "ok"
		if resp == nil || callErr != nil {
			dropped++
			outcome = "drop"
		} else {
			answered++
		}
		if callErr != nil && !errors.Is(callErr, context.DeadlineExceeded) {
			outcome = fmt.Sprintf("err=%v", callErr)
		}

		if !c.explicit {
			// 与被测 Builder 使用同一语义更新脏链预期。
			if callErr != nil && errors.Is(callErr, context.DeadlineExceeded) {
				dirty = true
			} else if callErr == nil && resp != nil {
				dirty = false
			}
		}

		frame, ok := sentFrame{}, false
		if tap != nil {
			frame, ok = tap.lastFrameSince(mark, pkt.ActionID)
		}
		if !ok {
			noFrame++
			slog.Error("未捕获到请求帧", "case", c.name,
				"action", fmt.Sprintf("0x%08X", pkt.ActionID), "outcome", outcome)
			continue
		}

		match := frame.tail == expect
		if !match {
			tailFail++
		}
		logFn := slog.Info
		if !match {
			logFn = slog.Error
		}
		logFn("PrevAct Builder 验证", "case", c.name,
			"mode", map[bool]string{true: "explicit", false: "auto"}[c.explicit],
			"action", fmt.Sprintf("0x%08X", pkt.ActionID),
			"payload_len", frame.payloadLn,
			"sentinel", fmt.Sprintf("0x%08X", sentinelPrevAct),
			"expected_tail", fmt.Sprintf("0x%08X", expect),
			"actual_tail", fmt.Sprintf("0x%08X", frame.tail),
			"match", match, "server", outcome)
	}

	slog.Info("PrevAct Builder 验证汇总",
		"config", cfgPath, "role", rc.RoleID,
		"total", len(cases), "answered", answered, "dropped", dropped,
		"tail_mismatch", tailFail, "frame_missing", noFrame)
	if tailFail > 0 || noFrame > 0 {
		os.Exit(1)
	}
}
