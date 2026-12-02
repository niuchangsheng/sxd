//go:build probe

// 目标: 只读打印回忆之境主面板的分区与每个分区的免费回溯次数/伙伴碎片，
// 用于确认「魔神伙伴/活动伙伴/活动伙伴轮」各自独立的免费次数结构。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 //	  go run -tags=probe test/probes/probe_memory_zone_panels_live.go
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
	cfg, err := config.Load("configs/niuchangsheng.yaml")
	if err != nil {
		panic(err)
	}
	acc := cfg.Accounts[0]
	idx := 0
	if v := os.Getenv("SXD_PROBE_ROLE_INDEX"); v != "" {
		if n, e := strconv.Atoi(v); e == nil {
			idx = n
		}
	}
	role := acc.Roles[idx]
	tc := platform.NewTicketCache(90 * time.Minute)
	auth, _ := platform.NewXindongAuthenticator()
	auth.SetCookie(acc.Cookie)
	tc.RegisterAuthenticator(auth)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tc.Invalidate(acc.Platform, acc.Username, role.ServerID)
	ticket, err := tc.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, role.ServerID)
	if err != nil {
		panic(err)
	}
	rc := client.SessionConfig{RoleID: role.ServerID + "-" + role.RoleName, RoleName: role.RoleName, Username: acc.Username, ServerAddr: ticket.GatewayURL, ServerID: role.ServerID, Platform: acc.Platform, Authenticator: client.DefaultAuthenticator, MaxReconnectAttempts: 1}
	client.ApplyTicket(&rc, ticket)
	sess := client.NewRoleSession(rc)
	if err := sess.Start(ctx); err != nil {
		panic(err)
	}
	defer sess.Close()
	for i := 0; i < 100 && sess.State() != client.StateActive; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		slog.Error("inactive")
		return
	}
	call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
		c, cc := context.WithTimeout(ctx, 8*time.Second)
		defer cc()
		r, e := sess.Call(c, pkt, act)
		if e != nil || r == nil {
			slog.Warn("no resp", "act", fmt.Sprintf("%x", act), "err", e)
			return nil
		}
		return r
	}
	resp := call(protocol.BuildMemoryZoneMainPanelPacket(), protocol.ActionIDMemoryZoneMainPanel)
	if resp == nil {
		return
	}
	mp, err := protocol.ParseMemoryZoneMainPanel(resp.Payload)
	fmt.Println("main result=", mp.Result, "err=", err)
	for _, cat := range mp.Categories {
		fmt.Printf("category type=%d have=%d max=%d award=%d\n", cat.Type, cat.HaveNum, cat.MaxNum, cat.GetAward)
		bp := call(protocol.BuildMemoryZoneBackPanelPacket(cat.Type), protocol.ActionIDMemoryZoneBackPanel)
		if bp == nil {
			continue
		}
		p, e := protocol.ParseMemoryZoneBackPanel(bp.Payload)
		if e != nil || p == nil {
			fmt.Println("  back parse err", e)
			continue
		}
		fmt.Printf("  back result=%d today=%d free=%d ingot_times=%d cost=%d partners=%v\n", p.Result, p.TodayBackTimes, p.DailyFreeTimes, p.DailyIngotTimes, p.CostIngot, p.Partners)
	}
}
