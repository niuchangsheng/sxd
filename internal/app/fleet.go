package app

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/qa"
	"sxd-pie-ng/internal/routines"
	"sxd-pie-ng/internal/routines/daily"
	"sxd-pie-ng/internal/scheduler"
	"sxd-pie-ng/internal/web"
)

// AccountCredGetter 线程安全地按账号索引查询最新凭据快照。
type AccountCredGetter func(accountIndex int) (plat, username, password, cookie string, ok bool)

// RolePlan 描述一个待启动角色的完整运行计划。
type RolePlan struct {
	AccountIndex int
	Acc          *config.AccountConfig
	Role         config.RoleConfig

	RoleID string
	Cfg    client.SessionConfig

	Eff     config.SchedulerConfig
	Factory *routines.RegistryFactory
	Enabled map[string]bool

	DictRepo dictionary.Repository

	Sess *client.RoleSession
}

// BuildRolePlans 构建启动计划：去重、解析网关、合并区服覆盖、创建玩法工厂。
// 此阶段只做纯内存计算，不发起任何网络请求。
func BuildRolePlans(
	cfg *config.Config,
	qaEngine qa.Engine,
	dictRepo dictionary.Repository,
) []*RolePlan {
	seen := make(map[string]bool)
	factories := make(map[string]*routines.RegistryFactory)
	plans := make([]*RolePlan, 0, len(cfg.Accounts))

	for i := range cfg.Accounts {
		acc := &cfg.Accounts[i]
		for _, role := range acc.Roles {
			roleID := fmt.Sprintf("%s-%s", role.ServerID, role.RoleName)
			if seen[roleID] {
				slog.Warn("检测到重复角色配置，已跳过后续条目",
					"role_id", roleID, "username", acc.Username)
				continue
			}
			seen[roleID] = true

			eff, err := cfg.EffectiveScheduler(role.ServerID)
			if err != nil {
				slog.Warn("区服覆盖配置合并失败，回退全局调度策略",
					"server_id", role.ServerID, "error", err)
				eff = cfg.Scheduler
			}

			factoryKey := strings.ToLower(role.ServerID)
			factory := factories[factoryKey]
			if factory == nil {
				factory = NewRegistryFactory(eff, qaEngine, dictRepo)
				factories[factoryKey] = factory
			}

			enabled := BuildRoutineEnabledMap(eff)
			ApplyCanaryPolicy(enabled, eff.CanaryRoutines, role.Canary)
			plans = append(plans, &RolePlan{
				AccountIndex: i,
				Acc:          acc,
				Role:         role,
				RoleID:       roleID,
				Cfg:          BuildSessionConfig(acc, role, roleID),
				Eff:          eff,
				Factory:      factory,
				Enabled:      enabled,
				DictRepo:     dictRepo,
			})
		}
	}

	activeServers := make(map[string]bool, len(plans))
	for _, p := range plans {
		activeServers[strings.ToLower(p.Role.ServerID)] = true
	}
	for serverID := range cfg.Scheduler.ServerOverrides {
		if !activeServers[strings.ToLower(serverID)] {
			slog.Warn("server_overrides 配置的区服未出现在 accounts.roles 中，该覆盖不会生效",
				"server_id", serverID)
		}
	}
	return plans
}

// BuildSessionConfig 构建单角色默认会话配置。
func BuildSessionConfig(acc *config.AccountConfig, role config.RoleConfig, roleID string) client.SessionConfig {
	return client.SessionConfig{
		RoleID:               roleID,
		RoleName:             role.RoleName,
		Username:             acc.Username,
		ServerAddr:           ResolveServerAddr(role),
		ServerID:             role.ServerID,
		Platform:             acc.Platform,
		Code:                 role.Code,
		Time:                 role.Time,
		Hash:                 role.Hash,
		Time1:                role.Time1,
		Hash1:                role.Hash1,
		Authenticator:        client.DefaultAuthenticator,
		MaxReconnectAttempts: 3,
	}
}

// FetchAllCredentials 串行换取所有角色的平台凭据并装配自愈换票回调。
func FetchAllCredentials(
	ctx context.Context,
	plans []*RolePlan,
	startup config.StartupConfig,
	ticketCache *platform.TicketCache,
	xdAuth *platform.XindongAuthenticator,
	credGetter AccountCredGetter,
) {
	minDelay, maxDelay := startup.TicketDelayRange()
	for i, plan := range plans {
		if ctx.Err() != nil {
			return
		}
		if i > 0 {
			if err := waitTicketInterval(ctx, minDelay, maxDelay); err != nil {
				return
			}
		}
		if xdAuth != nil && plan.Acc.Cookie != "" && IsXindongPlatform(plan.Acc.Platform) {
			xdAuth.SetCookie(plan.Acc.Cookie)
		}
		plan.fetchCredentials(ctx, ticketCache, xdAuth, credGetter)
	}
}

func waitTicketInterval(ctx context.Context, minDelay, maxDelay time.Duration) error {
	if maxDelay <= 0 {
		return nil
	}
	delay := minDelay
	if maxDelay > minDelay {
		delay += time.Duration(rand.Int63n(int64(maxDelay-minDelay) + 1))
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (p *RolePlan) fetchCredentials(
	ctx context.Context,
	ticketCache *platform.TicketCache,
	xdAuth *platform.XindongAuthenticator,
	credGetter AccountCredGetter,
) {
	acc := p.Acc

	// 主通道：全自治 Web 登录换取最新双轨凭据。
	if p.Role.AutoLogin && acc.Platform != "" && (acc.Cookie != "" || (acc.Username != "" && acc.Password != "")) {
		slog.Info("正在通过全自治 Web 驱动自动换取平台最新凭据...",
			"platform", acc.Platform, "username", acc.Username, "server", p.Role.ServerID)
		ticket, err := ticketCache.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, p.Role.ServerID)
		if err != nil {
			slog.Warn("原生平台换票未成功，尝试备用降级通道",
				"role_id", p.RoleID, "server_id", p.Role.ServerID, "error", err)
		} else {
			client.ApplyTicket(&p.Cfg, ticket)
			if ticket.GatewayURL != "" {
				p.Cfg.ServerAddr = ticket.GatewayURL
			}
			slog.Info("已成功全自动换取最新双轨凭据并直注会话",
				"role_id", p.RoleID, "server_id", p.Cfg.ServerID,
				"role_name", p.Role.RoleName, "ticket_role_name", ticket.RoleName,
				"server_addr", p.Cfg.ServerAddr)
		}
	}

	// 备用降级通道：仅当主服 Hash 缺失时，才尝试从外部 user.ini 摄取。
	if p.Cfg.Hash == "" {
		if ticket, err := platform.LoadTicketFromIni("", p.Role.RoleName); err == nil {
			client.ApplyTicket(&p.Cfg, ticket)
			slog.Info("已通过备用 Ticket Ingress 成功摄取本地凭据",
				"role_id", p.RoleID, "role_name", p.Role.RoleName, "server_id", p.Cfg.ServerID)
		}
	}

	// 自愈凭据刷新管道：支持账号密码登录及纯 Cookie 心动登录（包含运行时 Cookie 热更新）。
	if acc.Platform != "" && (acc.Cookie != "" || (acc.Username != "" && acc.Password != "") || IsXindongPlatform(acc.Platform)) {
		accIdx := p.AccountIndex
		fallbackPlat := acc.Platform
		fallbackUser := acc.Username
		fallbackPass := acc.Password
		sID := p.Role.ServerID
		roleID := p.RoleID
		p.Cfg.MaxReconnectAttempts = 0
		p.Cfg.RefreshCredentials = func(c context.Context, sCfg *client.SessionConfig) error {
			pName, uName, pWord, latestCookie := fallbackPlat, fallbackUser, fallbackPass, ""
			if credGetter != nil {
				if gp, gu, gpw, gc, ok := credGetter(accIdx); ok {
					pName, uName, pWord, latestCookie = gp, gu, gpw, gc
				}
			}
			if xdAuth != nil && IsXindongPlatform(pName) && latestCookie != "" {
				xdAuth.SetCookie(latestCookie)
			}
			ticketCache.Invalidate(pName, uName, sID)
			freshTicket, err := ticketCache.GetOrFetch(c, pName, uName, pWord, sID)
			if err != nil {
				slog.Warn("自愈换票失败", "role_id", roleID, "server_id", sID, "error", err)
				return err
			}
			client.ApplyTicket(sCfg, freshTicket)
			if freshTicket.GatewayURL != "" {
				sCfg.ServerAddr = freshTicket.GatewayURL
			}
			return nil
		}
	}
}

// RegisterPlans 装配会话、调度器与玩法矩阵，并返回可自动登录的计划。
func RegisterPlans(
	plans []*RolePlan,
	mgr *SessionManager,
	dispatcher *scheduler.Dispatcher,
	routineMgr *RoutineManager,
) []*RolePlan {
	startable := make([]*RolePlan, 0, len(plans))

	for _, p := range plans {
		sess := client.NewRoleSession(p.Cfg)
		p.Sess = sess

		jitterCfg := scheduler.JitterConfig{
			MinDuration: time.Duration(p.Eff.Jitter.MinSeconds * float64(time.Second)),
			MaxDuration: time.Duration(p.Eff.Jitter.MaxSeconds * float64(time.Second)),
		}
		roleSched, err := dispatcher.AddRole(p.RoleID, sess, jitterCfg)
		if err != nil {
			slog.Error("注册角色调度器失败，已跳过该角色",
				"role_id", p.RoleID, "server_id", p.Role.ServerID, "error", err)
			continue
		}
		mgr.Add(sess, web.RoleInfo{
			RoleID:       p.RoleID,
			RoleName:     p.Role.RoleName,
			ServerID:     p.Cfg.ServerID,
			Platform:     p.Acc.Platform,
			AccountIndex: p.AccountIndex,
			State:        sess.State().String(),
		}, p.Role.AutoLogin)

		regCount := p.Factory.RegisterAll(roleSched, p.Enabled)
		restoredCount := dispatcher.RestoreRoleState(p.RoleID)
		slog.Info("已为角色装配自动化玩法矩阵",
			"role_id", p.RoleID, "server_id", p.Role.ServerID,
			"registered_count", regCount, "restored_daily_states", restoredCount)
		routineMgr.RegisterRole(p.RoleID, p.Role.ServerID, roleSched, p.Enabled, p.Factory)

		if !p.Role.AutoLogin {
			continue
		}
		if p.Cfg.Hash == "" && p.Cfg.Hash1 == "" && p.Cfg.ServerAddr != "sandbox" {
			slog.Error("角色缺失有效网关认证票据 (Hash 为空)，已跳过自动连接",
				"role_id", p.RoleID, "server_id", p.Role.ServerID)
			continue
		}
		startable = append(startable, p)
	}
	return startable
}

// StartPlans 并发启动已就绪的角色会话。
func StartPlans(ctx context.Context, plans []*RolePlan) {
	var wg sync.WaitGroup
	for _, p := range plans {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.Sess.Start(ctx); err != nil {
				slog.Error("启动角色会话失败",
					"role_id", p.RoleID, "server_id", p.Role.ServerID, "error", err)
				return
			}
			slog.Info("角色会话启动中",
				"role_id", p.RoleID, "server_id", p.Role.ServerID, "server_addr", p.Cfg.ServerAddr)
			if p.Enabled["rebirth_land"] {
				daily.RunRebirthAltarOnLogin(ctx, p.Sess)
			}
		}()
	}
	wg.Wait()
}

// RunCronTicker 按每个角色生效的 cron_times 定点唤醒其 Cron 玩法。
func RunCronTicker(ctx context.Context, dispatcher *scheduler.Dispatcher, cronTimes map[string][]string) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	lastTriggerKey := make(map[string]string, len(cronTimes))
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			tickCronOnce(now, dispatcher, cronTimes, lastTriggerKey)
		}
	}
}

// tickCronOnce 执行一次分钟级 Cron 匹配与批量唤醒。
// 去重键包含日期 ("2006-01-02 15:04")，确保仅配置单个 cron_times 条目时跨天仍能正常触发。
func tickCronOnce(now time.Time, dispatcher *scheduler.Dispatcher, cronTimes map[string][]string, lastTriggerKey map[string]string) int {
	currentMinute := now.Format("15:04")
	currentKey := now.Format("2006-01-02 15:04")
	totalTriggered := 0
	for roleID, times := range cronTimes {
		if lastTriggerKey[roleID] == currentKey {
			continue
		}
		matched := false
		for _, t := range times {
			if currentMinute == t {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		lastTriggerKey[roleID] = currentKey
		roleSched := dispatcher.GetRole(roleID)
		if roleSched == nil {
			continue
		}
		triggered := roleSched.TriggerBatch(scheduler.ScheduleCron)
		totalTriggered += triggered
		slog.Info("触发定点日常重置批量唤醒",
			"role_id", roleID, "time", currentMinute, "triggered_count", triggered)
	}
	return totalTriggered
}

// IsXindongPlatform 判断平台标识是否属于心动平台。
func IsXindongPlatform(platformName string) bool {
	return strings.EqualFold(platformName, "xindong") || strings.EqualFold(platformName, "xd")
}
