//go:build probe

// 目标: 实测服务端静默丢包机制，精确验证「缺少/错位 PrevAct(tmpBuff)」「超时回退 lastAck」
// 「0/75 无尾链心跳」「96/0 无尾链 vs 带尾链」与「多模块切换」对敏感带参请求的影响。
//
// 背景: 反编译官方 Main.swf (com:DataBase.netCall) 发现，官方客户端在 SOCKETCOMMON 上
// 除首个登录包 0/0 外，对**每一条**上行请求（含 96/0、0/22、全部空参/带参请求）都会无条件
// 追加 4 字节 tmpBuff（上一条发送包的 [Mod,Act]），且永不在收包或超时时回退 tmpBuff；
// 官方客户端也不主动发送 0/75（0/75 是服务端推送触发 0/22 server_time）。
//
// 模式 (-mode):
//   - stc_with_prev    : 发送带 4B PrevAct 的 96/0，检测是否仍污染 853/2、357/0、2/107
//   - stc_no_prev      : 对照组，发送 0B 载荷的 96/0，检测立即与 30s 后丢包及能否用新包恢复
//   - heart_0_75       : 发送 0B 载荷 0/75 与 4B 载荷 0/75，检测对 853/2、357/0 的影响
//   - wrong_prev       : 发送一条错位 PrevAct (0xDEADBEEF) 的 0/6，检测是否永久污染连接及能否恢复
//   - no_prev_read     : 发送一条无 PrevAct (0B) 的只读面板 (0/6)，检测是否永久污染连接
//   - panels_step      : 逐个发送 12 个模块只读面板，每个后立即测 853/2 与 357/0，精确定位丢包点
//   - strict_mix       : 严格按官方 Main.swf tmpBuff=lastSent 规则跑多模块混合 + 96/0 + 0/22 120s
//
// 运行命令（100% 只读，不进入战斗、不领取奖励、不消耗元宝）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml go run -tags=probe \
//	  test/probes/probe_server_drop_mechanics_live.go -mode stc_with_prev -server-id s1
package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/protocol"
)

type wireFrame struct {
	actionID   uint32
	payloadLen int
	payloadHex string
	tail       uint32
}

type spyConn struct {
	net.Conn
	mu     sync.Mutex
	frames []wireFrame
}

func (c *spyConn) Write(p []byte) (int, error) {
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
			hx := hex.EncodeToString(payload)
			if len(hx) > 40 {
				hx = hx[:40] + "..."
			}
			c.mu.Lock()
			c.frames = append(c.frames, wireFrame{
				actionID:   actionID,
				payloadLen: len(payload),
				payloadHex: hx,
				tail:       tail,
			})
			c.mu.Unlock()
		}
	}
	return n, err
}

func (c *spyConn) last() wireFrame {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.frames) == 0 {
		return wireFrame{}
	}
	return c.frames[len(c.frames)-1]
}

// strictSender 严格模拟官方 Main.swf com:DataBase.netCall 的 tmpBuff 规则：
// 每发一包就附带上一条发出包的 [Mod,Act]（使用 PrevActExplicit 绕过 RoleSession 的 MarkDirty 回退）。
type strictSender struct {
	sess     *client.RoleSession
	tmpBuff  uint32
	strict   bool // true=始终用 tmpBuff 显式发送；false=交由 RoleSession 默认行为
	timeout  time.Duration
	spy      func() *spyConn
}

func (st *strictSender) call(ctx context.Context, name string, pkt *protocol.Packet, to time.Duration) (bool, error) {
	if to <= 0 {
		to = st.timeout
	}
	sendPkt := pkt
	if st.strict && st.tmpBuff != 0 {
		// 若原包已有自动尾链占位（末4字节），替换为 tmpBuff；否则追加 tmpBuff
		mode := pkt.EffectivePrevActMode()
		if mode == protocol.PrevActAutoBusiness && len(pkt.Payload) >= 4 {
			args := pkt.Payload[:len(pkt.Payload)-4]
			sendPkt = protocol.NewPacketWithExplicitPrevAct(pkt.ActionID, args, st.tmpBuff)
		} else if mode == protocol.PrevActNone {
			sendPkt = protocol.NewPacketWithExplicitPrevAct(pkt.ActionID, pkt.Payload, st.tmpBuff)
		}
	}
	c, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	resp, err := st.sess.Call(c, sendPkt, sendPkt.ActionID)
	if st.strict {
		st.tmpBuff = sendPkt.ActionID
	}
	var wf wireFrame
	if sc := st.spy(); sc != nil {
		wf = sc.last()
	}
	ok := err == nil && resp != nil
	respLen := 0
	if resp != nil {
		respLen = len(resp.Payload)
	}
	slog.Info("PROBE_CALL",
		"name", name,
		"act", fmt.Sprintf("%d/%d(0x%08X)", sendPkt.ActionID>>16, sendPkt.ActionID&0xFFFF, sendPkt.ActionID),
		"wire_len", wf.payloadLen,
		"wire_tail", fmt.Sprintf("0x%08X", wf.tail),
		"ok", ok,
		"resp_len", respLen,
		"err", err,
		"sess_biz", fmt.Sprintf("0x%08X", st.sess.LastBusinessActionID()),
		"sess_ack", fmt.Sprintf("0x%08X", st.sess.LastAckActionID()),
		"sess_rx", fmt.Sprintf("0x%08X", st.sess.LastRxActionID()),
		"age", time.Since(st.sess.ConnectionSince()).Round(time.Second),
	)
	return ok, err
}

func (st *strictSender) probeSensitive(ctx context.Context, tag string) (ok853, ok357, ok2107 bool) {
	ok853, _ = st.call(ctx, tag+"_853_2", protocol.BuildEraInfiniteChapterPacket(1), 4*time.Second)
	ok357, _ = st.call(ctx, tag+"_357_0", protocol.BuildLevitateInfoPacket(protocol.LevitateTypeRole), 4*time.Second)
	// 2/107 get_item_num (item 6192 屠魔令) - 带参只读
	w := protocol.NewWriter()
	w.WriteInt32(6192)
	ok2107, _ = st.call(ctx, tag+"_2_107", protocol.NewPacketWithAutoPrevAct(protocol.ActionIDItemGetTheItemNum, w.Bytes()), 4*time.Second)
	return
}

type panelItem struct {
	name  string
	build func(*client.RoleSession) *protocol.Packet
}

func bisectPanels() []panelItem {
	return []panelItem{
		{"00_email_345_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildEmailGetInfoPacket(s.LastActionID()) }},
		{"01_find_immortal_68_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildFindImmortalOpenPacket(s.LastActionID()) }},
		{"02_treasure_house_594_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildTreasureHouseInfoPacket(s.LastActionID()) }},
		{"03_master_practice_665_1", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildMasterPracticePanelPacket(s.LastActionID()) }},
		{"04_qimen_array_485_2", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildQiMenArrayInfoPacket(s.LastActionID()) }},
		{"05_era_travel_850_1", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildEraTravelGetStatePacket(s.LastActionID()) }},
		{"06_lingdao_711_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildLingDaoGetStatusPacket(s.LastActionID()) }},
		{"07_huanshou_696_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildHuanshouPanelPacket(s.LastActionID()) }},
		{"08_wufa_658_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildWuFaFieldInfoPacket(s.LastActionID()) }},
		{"09_refine_pool_282_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildRefinePoolPanelPacket(s.LastActionID()) }},
		{"10_sa_union_337_0", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildSaUnionWorshipPanelPacketWithPrev(s.LastActionID()) }},
		{"11_caravan_314_2", func(s *client.RoleSession) *protocol.Packet { return protocol.BuildCaravanGetDetailPacket(s.LastActionID()) }},
	}
}

func main() {
	mode := flag.String("mode", "stc_with_prev", "stc_with_prev|stc_no_prev|heart_0_75|wrong_prev|no_prev_read|panels_step|strict_mix")
	serverID := flag.String("server-id", "s1", "目标区服 ID")
	strict := flag.Bool("strict", false, "严格按 Main.swf tmpBuff=lastSent 发送（禁用 MarkDirty 回退）")
	maxAge := flag.Duration("max-age", 95*time.Second, "strict_mix 最长时长")
	flag.Parse()

	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/niuchangsheng.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("配置加载失败", "err", err)
		return
	}
	acc := cfg.Accounts[0]
	var role *config.RoleConfig
	for i := range acc.Roles {
		if *serverID == "" || acc.Roles[i].ServerID == *serverID {
			role = &acc.Roles[i]
			break
		}
	}
	if role == nil {
		slog.Error("未找到匹配角色", "server_id", *serverID)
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

	if *mode == "login_diag" {
		tmpCfg := client.SessionConfig{
			Username: acc.Username,
			Platform: acc.Platform,
		}
		client.ApplyTicket(&tmpCfg, ticket)
		slog.Info("LOGIN_DIAG", "server_id", role.ServerID, "gateway", tmpCfg.ServerAddr, "time", tmpCfg.Time, "has_hash", tmpCfg.Hash != "", "extra_keys", len(tmpCfg.Extra))
		req := protocol.PlayerLoginRequest{
			Username:   tmpCfg.Username,
			Hash:       tmpCfg.Hash,
			Time:       fmt.Sprintf("%d", tmpCfg.Time),
			Platform:   tmpCfg.Platform,
			ClientType: "web",
			Stage:      "心动",
			Client:     "web",
		}
		if tmpCfg.Extra != nil {
			if rd, ok := tmpCfg.Extra["regdate"]; ok {
				if v, e := strconv.ParseInt(rd, 10, 32); e == nil {
					req.RegDate = int32(v)
				}
			}
			if ot, ok := tmpCfg.Extra["open_time"]; ok {
				if v, e := strconv.ParseInt(ot, 10, 32); e == nil {
					req.OpenTime = int32(v)
				}
			}
			if in, ok := tmpCfg.Extra["is_newst"]; ok {
				if v, e := strconv.ParseInt(in, 10, 8); e == nil {
					req.IsNewst = int8(v)
				}
			}
			if st, ok := tmpCfg.Extra["stage"]; ok && st != "" {
				req.Stage = st
			}
			if cl, ok := tmpCfg.Extra["client"]; ok && cl != "" {
				req.Client = cl
			}
			if src, ok := tmpCfg.Extra["source"]; ok {
				req.Source = src
			}
			if tmpCfg.Extra["hash_code"] != "" {
				req.IsOfficial = true
			}
		}
		pkt, err := protocol.BuildPlayerLoginPacket(req)
		if err != nil {
			slog.Error("构造登录包失败", "err", err)
			return
		}
		conn, err := net.DialTimeout("tcp", tmpCfg.ServerAddr, 5*time.Second)
		if err != nil {
			slog.Error("拨号失败", "err", err)
			return
		}
		defer conn.Close()
		t0 := time.Now()
		if err := protocol.WritePacket(conn, pkt); err != nil {
			slog.Error("写 0/0 失败", "err", err)
			return
		}
		slog.Info("仅发送 0/0（不流水线 0/72），等待回包", "payload_len", len(pkt.Payload))
		_ = conn.SetReadDeadline(time.Now().Add(12 * time.Second))
		buf := make([]byte, 4096)
		n, rErr := conn.Read(buf)
		slog.Info("首包读取结果", "elapsed", time.Since(t0).Round(time.Millisecond), "bytes", n, "hex", hex.EncodeToString(buf[:min(n, 64)]), "err", rErr)
		return
	}

	var spyMu sync.Mutex
	var curSpy *spyConn
	rc := client.SessionConfig{
		RoleID:               fmt.Sprintf("%s-%s", role.ServerID, role.RoleName),
		RoleName:             role.RoleName,
		Username:             acc.Username,
		ServerAddr:           ticket.GatewayURL,
		ServerID:             role.ServerID,
		Platform:             acc.Platform,
		Authenticator:        client.DefaultGatewayAuthenticator,
		HeartbeatInterval:    time.Hour, // 禁用自动心跳以控制变量
		StaleProbeInterval:   -1,
		MaxReconnectAttempts: 5,
		Dialer: func(dctx context.Context, network, addr string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			conn, dErr := d.DialContext(dctx, network, addr)
			if dErr != nil {
				return nil, dErr
			}
			sc := &spyConn{Conn: conn}
			spyMu.Lock()
			curSpy = sc
			spyMu.Unlock()
			return sc, nil
		},
	}
	client.ApplyTicket(&rc, ticket)

	sess := client.NewRoleSession(rc)
	if err := sess.Start(ctx); err != nil {
		slog.Error("启动会话失败", "err", err)
		return
	}
	defer sess.Close()

	waitCtx, wCancel := context.WithTimeout(ctx, 90*time.Second)
	if err := sess.AwaitActive(waitCtx); err != nil {
		wCancel()
		slog.Error("会话未激活", "err", err)
		return
	}
	wCancel()

	sender := &strictSender{
		sess:    sess,
		tmpBuff: sess.LastBusinessActionID(),
		strict:  *strict,
		timeout: 3 * time.Second,
		spy: func() *spyConn {
			spyMu.Lock()
			defer spyMu.Unlock()
			return curSpy
		},
	}
	slog.Info("=== 探针开始 ===", "mode", *mode, "strict", *strict, "role", rc.RoleID,
		"init_biz", fmt.Sprintf("0x%08X", sess.LastBusinessActionID()))

	// 基线
	ok853, ok357, ok2107 := sender.probeSensitive(ctx, "baseline")
	if !ok853 || !ok357 {
		slog.Error("基线敏感请求不可用，中止", "ok853", ok853, "ok357", ok357, "ok2107", ok2107)
		return
	}

	switch *mode {
	case "stc_with_prev":
		// 发送 5 次带 4B PrevAct 的 96/0，穿插 0/6，持续观测到 65s
		for i := 1; i <= 5; i++ {
			_, _ = sender.call(ctx, fmt.Sprintf("stc_with_prev_%d", i),
				protocol.NewPacketWithAutoPrevAct(protocol.ActionIDStcLoginGetInfo, nil), 4*time.Second)
			time.Sleep(500 * time.Millisecond)
			sender.probeSensitive(ctx, fmt.Sprintf("after_stc_%d", i))
			time.Sleep(3 * time.Second)
		}
		for cp := 35 * time.Second; cp <= 65*time.Second; cp += 30 * time.Second {
			for time.Since(sess.ConnectionSince()) < cp {
				time.Sleep(4 * time.Second)
				_, _ = sender.call(ctx, "zero_six", protocol.BuildGetPlayerFunctionsPacket(sess.LastBusinessActionID()), 3*time.Second)
			}
			sender.probeSensitive(ctx, fmt.Sprintf("cp_%ds", int(cp.Seconds())))
		}

	case "stc_no_prev":
		// 发送 1 次无 PrevAct (0B) 的 96/0
		_, _ = sender.call(ctx, "stc_no_prev_1", protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil), 4*time.Second)
		time.Sleep(500 * time.Millisecond)
		// 立即测试敏感请求
		sender.probeSensitive(ctx, "immediately_after_stc_no_prev")
		// 再发 5 次带 PrevAct 的 0/6，然后测试敏感请求（复现 stc_once）
		for i := 1; i <= 5; i++ {
			time.Sleep(4 * time.Second)
			_, _ = sender.call(ctx, fmt.Sprintf("zero_six_%d", i), protocol.BuildGetPlayerFunctionsPacket(sess.LastBusinessActionID()), 3*time.Second)
		}
		sender.probeSensitive(ctx, "after_5x_zero_six")
		// 再测试显式用上一次有效 ack / 0x00000006 / 0x00600000 重试 853/2
		for _, anc := range []uint32{0x00000006, 0x00600000, sess.LastAckActionID(), sess.LastRxActionID()} {
			_, _ = sender.call(ctx, fmt.Sprintf("retry_853_2_anc_%08X", anc),
				protocol.BuildEraInfiniteChapterPacketWithPrev(1, anc), 3*time.Second)
		}

	case "heart_0_75":
		// 先测带 4B PrevAct 的 0/75
		_, _ = sender.call(ctx, "heart_with_prev",
			protocol.NewPacketWithExplicitPrevAct(protocol.ActionHeartbeat, nil, sess.LastBusinessActionID()), 3*time.Second)
		sender.probeSensitive(ctx, "after_heart_with_prev")
		// 再测 0B 无 PrevAct 的 0/75（当前 session.go 真实行为！）
		_, _ = sender.call(ctx, "heart_no_prev", protocol.NewPacket(protocol.ActionHeartbeat, nil), 3*time.Second)
		sender.probeSensitive(ctx, "after_heart_no_prev")
		// 发一次 0/6 后再测
		_, _ = sender.call(ctx, "zero_six_after_heart", protocol.BuildGetPlayerFunctionsPacket(sess.LastBusinessActionID()), 3*time.Second)
		sender.probeSensitive(ctx, "after_heart_and_0_6")

	case "wrong_prev":
		// 发一条带错误 PrevAct (0xDEADBEEF) 的 0/6
		_, _ = sender.call(ctx, "zero_six_wrong_prev",
			protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDPlayerGetFunctions, nil, 0xDEADBEEF), 3*time.Second)
		sender.probeSensitive(ctx, "after_wrong_prev_0_6")
		// 发一条正确 PrevAct 的 0/6 后再测
		_, _ = sender.call(ctx, "zero_six_good_prev",
			protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDPlayerGetFunctions, nil, protocol.ActionIDPlayerGetFunctions), 3*time.Second)
		sender.probeSensitive(ctx, "after_recover_0_6")

	case "no_prev_read":
		// 发一条 0B 无 PrevAct 的 0/6
		_, _ = sender.call(ctx, "zero_six_no_prev",
			protocol.NewPacket(protocol.ActionIDPlayerGetFunctions, nil), 3*time.Second)
		sender.probeSensitive(ctx, "after_zero_six_no_prev")
		// 发一条带 4B PrevAct 的 0/6 后再测
		_, _ = sender.call(ctx, "zero_six_with_prev",
			protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDPlayerGetFunctions, nil, protocol.ActionIDPlayerGetFunctions), 3*time.Second)
		sender.probeSensitive(ctx, "after_zero_six_recovery")

	case "panels_step":
		for _, p := range bisectPanels() {
			ok, callErr := sender.call(ctx, p.name, p.build(sess), 2500*time.Millisecond)
			time.Sleep(400 * time.Millisecond)
			o853, o357, o2107 := sender.probeSensitive(ctx, "after_"+p.name)
			if !o853 || !o357 || !o2107 {
				slog.Warn("!!! 首次出现敏感请求丢包 !!!",
					"trigger_panel", p.name, "panel_ok", ok, "panel_err", callErr,
					"ok853", o853, "ok357", o357, "ok2107", o2107,
					"strict", *strict)
				// 测试用上一个正常回包 vs 刚发送的面板作显式锚点能否立刻恢复！
				if !*strict {
					// 如果是非 strict 模式，尝试用 p.build 的 actionID (lastBusiness) 作锚点
					_, _ = sender.call(ctx, "recover_with_lastBiz",
						protocol.BuildEraInfiniteChapterPacketWithPrev(1, sess.LastBusinessActionID()), 3*time.Second)
				}
				break
			}
			time.Sleep(500 * time.Millisecond)
		}

	case "strict_mix":
		sender.strict = true
		pList := bisectPanels()
		// 跳过已知未开放/无回包面板与否？不跳过！全部真实混发，严格维护 tmpBuff=lastSent！
		idx := 0
		for time.Since(sess.ConnectionSince()) < *maxAge && ctx.Err() == nil {
			if idx%6 == 5 {
				_, _ = sender.call(ctx, "mix_stc_96_0",
					protocol.NewPacketWithAutoPrevAct(protocol.ActionIDStcLoginGetInfo, nil), 3*time.Second)
			} else if idx%6 == 2 {
				_, _ = sender.call(ctx, "mix_server_time_0_22",
					protocol.NewPacketWithAutoPrevAct(protocol.ActionIDPlayerServerTime, nil), 3*time.Second)
			} else {
				p := pList[idx%len(pList)]
				_, _ = sender.call(ctx, "mix_"+p.name, p.build(sess), 2500*time.Millisecond)
			}
			idx++
			if idx%6 == 0 {
				o853, o357, o2107 := sender.probeSensitive(ctx, fmt.Sprintf("check_%d", idx))
				if !o853 || !o357 || !o2107 {
					slog.Warn("strict_mix 出现丢包", "idx", idx, "ok853", o853, "ok357", o357, "ok2107", o2107)
					break
				}
			}
			time.Sleep(3 * time.Second)
		}
		// 最终再测一次 1/0 enter_town 与敏感三件套
		townOK := sess.ReturnToTown(ctx, 4*time.Second)
		slog.Info("strict_mix 最终 ReturnToTown", "ok", townOK)
		sender.tmpBuff = sess.LastBusinessActionID()
		sender.probeSensitive(ctx, "final")

	case "heavy_suite":
		// 严格按照 Main.swf tmpBuff=lastSent 依次调用全部重型与高频只读协议（含 444 类原无 PrevAct 的包），
		// 验证：1) 原无 PrevAct 的包追加 4B tmpBuff 后服务端是否全部正常受理；2) 全套跑完后主会话仍零污染。
		sender.strict = true
		must := func(p *protocol.Packet, _ error) *protocol.Packet { return p }
		suite := []struct {
			name string
			pkt  *protocol.Packet
		}{
			{"0_31_online_gift", protocol.BuildOnlineGiftCurrentPacket()},
			{"127_0_func_end", protocol.BuildIsGameFunctionEndPacket()},
			{"42_0_sign_in_status", protocol.BuildSignInStatusPacket()},
			{"46_0_assistant_info", protocol.BuildGameAssistantInfoPacket()},
			{"21_0_travel_info", protocol.NewPacket(protocol.MakeActionID(21, 0), nil)},
			{"28_13_arena_times", must(protocol.BuildArenaGetTimesPacket(protocol.ArenaGetTimesRequest{}))},
			{"28_0_arena_panel", must(protocol.BuildArenaOpenPanelPacket(protocol.ArenaPanelRequest{}))},
			{"57_0_beelzebub_open_time", protocol.BuildBeelzebubTrialsGetOpenTimePacket(0)},
			{"57_20_beelzebub_check", protocol.BuildBeelzebubTrialsCheckCanChallengePacket(0)},
			{"0_69_func_216_memzone", protocol.BuildCheckFunctionOpenPacket(216, 0)},
			{"0_69_func_163_refine", protocol.BuildCheckFunctionOpenPacket(163, 0)},
			{"0_69_func_201_devil", protocol.BuildCheckFunctionOpenPacket(201, 0)},
			{"526_1_memzone_panel", protocol.BuildMemoryZoneMainPanelPacket()},
			{"526_2_memzone_back3", protocol.BuildMemoryZoneBackPanelPacket(3)},
			{"429_1_devil_status", protocol.BuildDevilActivityStatusPacket()},
			{"429_2_devil_panel", protocol.BuildDevilMatchPanelPacket()},
			{"453_10_wuxing_panel10", protocol.BuildWuxingPanel10Packet(0)},
			{"453_0_wuxing_panel", protocol.BuildWuxingPanelPacket(0)},
			{"669_1_soul_hunt_info", protocol.BuildSoulHuntMainPanelPacket()},
			{"797_20_endless_panel", protocol.BuildEndlessPanelPacket()},
			{"853_0_wuliang_season", protocol.BuildEraInfiniteSeasonPacket()},
			{"853_1_wuliang_panel", protocol.BuildEraInfinitePanelPacket()},
			{"853_2_wuliang_ch1", protocol.BuildEraInfiniteChapterPacket(1)},
			{"854_39_wuliang_deploy", protocol.BuildEraInfiniteDeployTypeSeqPacket()},
			{"357_0_levitate_role", protocol.BuildLevitateInfoPacket(protocol.LevitateTypeRole)},
			{"594_2_treasure_info", protocol.BuildTreasureHouseInfoPacket(0)},
			{"658_0_wufa_panel", protocol.BuildWuFaFieldInfoPacket(0)},
			{"293_1_saint_area_info", protocol.BuildSaintAreaLoginInfoPacket()},
			{"96_0_stc_login_info", protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil)},
			{"0_22_server_time", protocol.NewPacket(protocol.ActionIDPlayerServerTime, nil)},
		}
		for _, item := range suite {
			// 针对像 28_13 / 28_0 这种旧 builder 已经写了 4 字节 prevAct 且 PrevActMode=PrevActNone 的情况，
			// 本测试先剥离旧占位以确保测试的是「严格 args + 4B tmpBuff」
			pkt := item.pkt
			if item.name == "28_13_arena_times" || item.name == "28_0_arena_panel" {
				pkt = protocol.NewPacket(pkt.ActionID, nil)
			}
			_, _ = sender.call(ctx, item.name, pkt, 3*time.Second)
			time.Sleep(150 * time.Millisecond)
		}
		// 跑完 30 个混合玩法后立刻检测敏感三件套 + enter_town + 853/2
		sender.probeSensitive(ctx, "after_heavy_suite")
		townOK := sess.ReturnToTown(ctx, 4*time.Second)
		slog.Info("heavy_suite 最终 ReturnToTown", "ok", townOK)
		sender.tmpBuff = sess.LastBusinessActionID()
		sender.probeSensitive(ctx, "after_heavy_suite_town")

	case "strict_legacy_bare":
		// 验证过去被误认为“不能带 PrevAct”的裸载荷接口 (25/0, 35/0, 35/8, 35/9, 28/1, 21/1, 4/0, 4/24, 3/9)
		// 在严格遵守 Main.swf tmpBuff=lastSent 的干净连接上是否全部正常回包且不污染后续敏感请求！
		sender.strict = true
		ps := sess.GetPlayerState()
		townID := uint16(ps.TownMapID)
		if townID == 0 {
			townID = uint16(ps.TownID)
		}
		if townID == 0 {
			townID = 1
		}
		suite := []struct {
			name string
			pkt  *protocol.Packet
		}{
			{"25_0_practice_info", protocol.BuildPracticeGetStatusBarePacket(1)},
			{"35_0_hero_list", protocol.BuildHeroMissionListPacket(townID)},
			{"35_8_hero_special", protocol.NewPacket(protocol.ActionHeroMissionSpecialList, nil)},
			{"35_9_hero_finish", protocol.NewPacket(protocol.ActionHeroMissionFinishInfo, protocol.NewWriter().WriteInt32(1).Bytes())},
			{"28_1_arena_list", protocol.NewPacket(protocol.ActionIDArenaGetOpponents, nil)},
			{"21_1_travel_q", protocol.NewPacket(protocol.ActionIDFateGetQuestion, nil)},
			{"4_0_mission_sec", protocol.BuildMissionGetSectionsPacket(int32(townID), 0)},
			{"4_24_hire_partner", protocol.NewPacket(protocol.ActionIDMissionFightPrep, protocol.NewWriter().WriteInt32(1).Bytes())},
			{"3_9_quest_list", protocol.BuildGetPlayerQuestListPacket(0)},
		}
		for _, item := range suite {
			_, _ = sender.call(ctx, item.name, item.pkt, 3*time.Second)
			time.Sleep(150 * time.Millisecond)
		}
		sender.probeSensitive(ctx, "after_legacy_bare")

	case "cross_tmpbuff":
		// 验证跨服 _sock2 在严格 tmpBuff2 下，117/1 (带参 get_room_info) 能否带 4B tmpBuff2 成功！
		sender.strict = true
		cCtx, cCancel := context.WithTimeout(ctx, 4*time.Second)
		credPkt := protocol.NewPacketWithExplicitPrevAct(protocol.ActionIDStcLoginGetInfo, nil, sender.tmpBuff)
		credResp, cErr := sess.Call(cCtx, credPkt, protocol.ActionIDStcLoginGetInfo)
		cCancel()
		sender.tmpBuff = protocol.ActionIDStcLoginGetInfo
		if cErr != nil || credResp == nil {
			slog.Error("获取跨服凭据失败", "err", cErr)
			return
		}
		cred, pErr := protocol.ParseStCrossServerInfo(credResp.Payload)
		if pErr != nil {
			slog.Error("解析跨服凭据失败", "err", pErr)
			return
		}
		slog.Info("拿到跨服凭据", "host", cred.Host, "port", cred.Port, "server", cred.ServerName)

		var crossSpy *spyConn
		cCfg := client.SessionConfig{
			RoleID:               rc.RoleID + "-st-probe",
			RoleName:             rc.RoleName,
			Username:             rc.Username,
			ServerAddr:           net.JoinHostPort(cred.Host, strconv.Itoa(int(cred.Port))),
			ServerID:             cred.ServerName,
			Platform:             rc.Platform,
			PlayerID:             sess.PlayerID(),
			OriginNickName:       sess.OriginNickName(),
			HeartbeatInterval:    time.Hour,
			StaleProbeInterval:   -1,
			MaxReconnectAttempts: 1,
			Dialer: func(dctx context.Context, network, addr string) (net.Conn, error) {
				d := net.Dialer{Timeout: 5 * time.Second}
				conn, dErr := d.DialContext(dctx, network, addr)
				if dErr != nil {
					return nil, dErr
				}
				crossSpy = &spyConn{Conn: conn}
				return crossSpy, nil
			},
			Authenticator: func(cs *client.RoleSession) error {
				aCtx, aCancel := context.WithTimeout(ctx, 8*time.Second)
				defer aCancel()
				lp, err := protocol.BuildStLoginPacket(protocol.StLoginRequest{
					ServerName:     cred.ServerName,
					PlayerID:       sess.PlayerID(),
					OriginNickName: sess.OriginNickName(),
					Time:           cred.Time,
					PassCode:       cred.PassCode,
				})
				if err != nil {
					return err
				}
				resp, err := cs.Call(aCtx, lp, protocol.ActionIDStLogin)
				if err != nil {
					return err
				}
				res, err := protocol.ParseStLoginResult(resp.Payload)
				if err != nil || res.Result != 0 {
					return fmt.Errorf("st login failed: res=%+v err=%v", res, err)
				}
				return nil
			},
		}
		cross := client.NewRoleSession(cCfg)
		if err := cross.Start(ctx); err != nil {
			slog.Error("启动跨服失败", "err", err)
			return
		}
		defer cross.Close()
		awCtx, awCancel := context.WithTimeout(ctx, 15*time.Second)
		if err := cross.AwaitActive(awCtx); err != nil {
			awCancel()
			slog.Error("跨服未激活", "err", err)
			return
		}
		awCancel()

		csender := &strictSender{
			sess:    cross,
			tmpBuff: protocol.ActionIDStLogin, // 94/0 已发送
			strict:  true,
			timeout: 4 * time.Second,
			spy:     func() *spyConn { return crossSpy },
		}
		// 严格按 Main.swf _sock2: 95/0 enter_town(41) + tmpBuff2(94/0)
		_, _ = csender.call(ctx, "st_95_0_enter_town", protocol.BuildStTownEnterPacket(protocol.TownIDXianJie), 4*time.Second)
		// 117/8 enter_room + tmpBuff2
		_, _ = csender.call(ctx, "st_117_8_enter_room", protocol.NewPacket(protocol.ActionIDStPracticeRoomEnterRoom, nil), 4*time.Second)
		// 117/0 get_rooms + tmpBuff2
		_, _ = csender.call(ctx, "st_117_0_get_rooms", protocol.NewPacket(protocol.ActionIDStPracticeRoomGetRooms, nil), 4*time.Second)
		// 117/1 get_room_info(quality=1) + tmpBuff2 (曾被认为"禁止追加 PrevAct"!)
		_, _ = csender.call(ctx, "st_117_1_get_room_info_with_tmpbuff", protocol.BuildStPracticeRoomGetRoomInfoPacket(1), 4*time.Second)
		// 117/9 exit_room + tmpBuff2
		_, _ = csender.call(ctx, "st_117_9_exit_room", protocol.NewPacket(protocol.ActionIDStPracticeRoomExitRoom, nil), 4*time.Second)
		// 114/2 get_take_bible_info + tmpBuff2
		_, _ = csender.call(ctx, "st_114_2_take_bible_info", protocol.NewPacket(protocol.ActionIDStTakeBibleGetInfo, nil), 4*time.Second)
		// 214/0 open_st_arena + tmpBuff2
		_, _ = csender.call(ctx, "st_214_0_open_st_arena", protocol.NewPacket(protocol.ActionIDStArenaOpen, nil), 4*time.Second)
		// 95/2 leave_town + tmpBuff2
		_, _ = csender.call(ctx, "st_95_2_leave_town", protocol.BuildStTownLeavePacket(), 4*time.Second)

		// 验证主服依然 100% 健康
		sender.probeSensitive(ctx, "main_after_cross")
	}

	if err := ctx.Err(); err != nil && !errors.Is(err, context.Canceled) {
		slog.Warn("probe ctx", "err", err)
	}
	slog.Info("=== 探针结束 ===", "mode", *mode, "age", time.Since(sess.ConnectionSince()).Round(time.Second))
}
