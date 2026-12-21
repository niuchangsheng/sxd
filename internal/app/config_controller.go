package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/web"
)

const redactedPlaceholder = "***REDACTED***"

var sensitiveYAMLKeys = map[string]bool{
	"password":  true,
	"cookie":    true,
	"api_token": true,
	"hash":      true,
	"hash1":     true,
}

// ConfigController 实现控制面配置脱敏读取、YAML 校验保存以及心动 Cookie 热更新（web.ConfigController）。
type ConfigController struct {
	mu          sync.RWMutex
	cfg         *config.Config
	configPath  string
	nodeName    string
	ticketCache *platform.TicketCache
	xdAuth      *platform.XindongAuthenticator
	sessions    *SessionManager
	xdLoginMgr  *platform.XindongLoginManager
	qqLoginMgr  *platform.XindongQQLoginManager

	runCtx        context.Context
	bgWg          *sync.WaitGroup
	onConfigSaved func(*config.Config)
}

// NewConfigController 创建配置与凭据热更新控制器。
func NewConfigController(
	cfg *config.Config,
	configPath string,
	nodeName string,
	ticketCache *platform.TicketCache,
	xdAuth *platform.XindongAuthenticator,
	sessions *SessionManager,
) *ConfigController {
	return &ConfigController{
		cfg:         cfg,
		configPath:  configPath,
		nodeName:    nodeName,
		ticketCache: ticketCache,
		xdAuth:      xdAuth,
		sessions:    sessions,
		xdLoginMgr:  platform.NewXindongLoginManager(),
		qqLoginMgr:  platform.NewXindongQQLoginManager(),
	}
}

// BindRuntime 绑定引擎运行期上下文与后台协程 WaitGroup，供热更新 Cookie 后触发异步换票重连。
func (c *ConfigController) BindRuntime(ctx context.Context, wg *sync.WaitGroup) {
	c.mu.Lock()
	c.runCtx = ctx
	c.bgWg = wg
	c.mu.Unlock()
}

// SetOnConfigSaved 注册 YAML 保存成功后的热重载回调（用于实时更新运行中调度器与商店策略）。
func (c *ConfigController) SetOnConfigSaved(fn func(*config.Config)) {
	c.mu.Lock()
	c.onConfigSaved = fn
	c.mu.Unlock()
}

// AccountCredentials 线程安全地读取指定账号的最新平台与凭据快照（供自愈换票回调读取热更新 Cookie）。
func (c *ConfigController) AccountCredentials(accountIndex int) (plat, username, password, cookie string, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.cfg == nil || accountIndex < 0 || accountIndex >= len(c.cfg.Accounts) {
		return "", "", "", "", false
	}
	acc := c.cfg.Accounts[accountIndex]
	return acc.Platform, acc.Username, acc.Password, acc.Cookie, true
}

// GetSanitizedConfig 返回脱敏后的节点配置快照（永不暴露明文密码、Cookie、API Token 或网关 Hash）。
func (c *ConfigController) GetSanitizedConfig() (*web.SanitizedConfig, error) {
	c.mu.RLock()
	cfg := c.cfg
	cfgPath := c.configPath
	nodeName := c.nodeName
	if cfg == nil {
		c.mu.RUnlock()
		return nil, fmt.Errorf("config not loaded")
	}

	accounts := make([]web.SanitizedAccount, 0, len(cfg.Accounts))
	for i, acc := range cfg.Accounts {
		trimmedCookie := strings.TrimSpace(acc.Cookie)
		roleIDs := make([]string, 0, len(acc.Roles))
		for _, r := range acc.Roles {
			roleIDs = append(roleIDs, fmt.Sprintf("%s-%s", r.ServerID, r.RoleName))
		}
		hint := ""
		if trimmedCookie != "" {
			hint = fmt.Sprintf("已配置 (%d 字节)", len(trimmedCookie))
		}
		accounts = append(accounts, web.SanitizedAccount{
			Index:       i,
			Platform:    acc.Platform,
			LoginMethod: inferAccountLoginMethod(acc, nodeName, cfgPath),
			Username:    acc.Username,
			HasCookie:   trimmedCookie != "",
			CookieHint:  hint,
			Roles:       roleIDs,
		})
	}
	host := cfg.Server.Host
	port := cfg.Server.Port
	var rawSource []byte
	var readErr error
	if cfgPath != "" {
		rawSource, readErr = os.ReadFile(cfgPath)
	} else {
		rawSource, readErr = yaml.Marshal(cfg)
	}
	c.mu.RUnlock()

	rawRedacted := ""
	if readErr == nil && len(rawSource) > 0 {
		redacted, err := RedactYAMLSecrets(rawSource)
		if err != nil {
			return nil, fmt.Errorf("脱敏配置文本失败: %w", err)
		}
		rawRedacted = redacted
	}

	return &web.SanitizedConfig{
		ConfigPath: cfgPath,
		NodeName:   nodeName,
		Host:       host,
		Port:       port,
		Accounts:   accounts,
		RawYAML:    rawRedacted,
	}, nil
}

// ValidateRawYAML 校验原始 YAML 文本是否合法（自动将未改动的脱敏占位符还原后再验证）。
func (c *ConfigController) ValidateRawYAML(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("YAML 内容不能为空")
	}
	merged, err := c.mergeWithCurrentSecrets([]byte(raw))
	if err != nil {
		return err
	}
	_, err = config.LoadBytes(merged)
	return err
}

// SaveRawYAML 校验、原子写回 YAML 配置文件，并热重载调度配置到运行中角色（未改动的脱敏占位符自动保留原磁盘机密，权限 0600）。
func (c *ConfigController) SaveRawYAML(raw string) error {
	c.mu.RLock()
	cfgPath := c.configPath
	c.mu.RUnlock()
	if cfgPath == "" {
		return fmt.Errorf("当前节点运行于纯内存配置模式，无法保存配置文件")
	}
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("YAML 内容不能为空")
	}

	merged, err := c.mergeWithCurrentSecrets([]byte(raw))
	if err != nil {
		return err
	}
	nextCfg, err := config.LoadBytes(merged)
	if err != nil {
		return err
	}
	if err := config.SaveRawYAMLAtomic(cfgPath, merged); err != nil {
		return err
	}

	c.mu.Lock()
	c.cfg = nextCfg
	cb := c.onConfigSaved
	c.mu.Unlock()

	if cb != nil {
		cb(nextCfg)
	}
	return nil
}

// UpdateAccountCookie 热更新指定账号的 Cookie（落盘至 YAML、刷新心动认证器、作废旧票并触发重连）。
func (c *ConfigController) UpdateAccountCookie(accountIndex int, cookie string) error {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return fmt.Errorf("cookie 不能为空")
	}

	c.mu.Lock()
	if c.cfg == nil || accountIndex < 0 || accountIndex >= len(c.cfg.Accounts) {
		total := 0
		if c.cfg != nil {
			total = len(c.cfg.Accounts)
		}
		c.mu.Unlock()
		return fmt.Errorf("账号索引 %d 越界 (共 %d 个账号)", accountIndex, total)
	}

	c.cfg.Accounts[accountIndex].Cookie = cookie
	accPlat := c.cfg.Accounts[accountIndex].Platform
	accUser := c.cfg.Accounts[accountIndex].Username
	serverIDs := make([]string, 0, len(c.cfg.Accounts[accountIndex].Roles))
	for _, r := range c.cfg.Accounts[accountIndex].Roles {
		serverIDs = append(serverIDs, r.ServerID)
	}
	cfgPath := c.configPath
	xdAuth := c.xdAuth
	ticketCache := c.ticketCache
	sessions := c.sessions
	runCtx := c.runCtx
	bgWg := c.bgWg
	c.mu.Unlock()

	if cfgPath != "" {
		if err := config.UpdateAccountCookieInFile(cfgPath, accountIndex, cookie); err != nil {
			return fmt.Errorf("持久化 Cookie 失败: %w", err)
		}
	}

	if xdAuth != nil && IsXindongPlatform(accPlat) {
		xdAuth.SetCookie(cookie)
	}
	if ticketCache != nil {
		for _, sid := range serverIDs {
			ticketCache.Invalidate(accPlat, accUser, sid)
		}
	}

	slog.Info("已更新账号会话 Cookie，准备作废旧票并重建角色连接",
		"account_index", accountIndex,
		"platform", accPlat,
		"username", accUser,
		"cookie_bytes", len(cookie),
	)

	if sessions != nil && runCtx != nil && runCtx.Err() == nil {
		targets := sessions.accountSessionsSnapshot(accountIndex)
		if len(targets) > 0 {
			if bgWg != nil {
				bgWg.Add(1)
			}
			go func() {
				if bgWg != nil {
					defer bgWg.Done()
				}
				c.refreshAndReconnectTargets(runCtx, targets)
			}()
		}
	}

	return nil
}

func (c *ConfigController) refreshAndReconnectTargets(runCtx context.Context, targets []*managedSession) {
	for _, ent := range targets {
		if runCtx.Err() != nil {
			return
		}
		if ent == nil || ent.sess == nil {
			continue
		}
		st := ent.sess.State()
		if st == client.StateClosed {
			continue
		}
		if st == client.StateDisconnected && !ent.autoLogin {
			continue
		}

		refreshCtx, cancel := context.WithTimeout(runCtx, 25*time.Second)
		err := ent.sess.ForceCredentialRefresh(refreshCtx)
		cancel()
		if err != nil {
			slog.Warn("Cookie 热更新后换票失败，将由会话状态机继续重试",
				"role_id", ent.info.RoleID, "error", err)
		}

		if ent.sess.IsPaused() {
			slog.Info("Cookie 热更新已刷新凭据，但角色处于停止挂机状态，保持暂停待手动恢复",
				"role_id", ent.info.RoleID)
			continue
		}
		if ent.sess.State() == client.StateDisconnected {
			if ent.autoLogin {
				if startErr := ent.sess.Start(runCtx); startErr != nil {
					slog.Warn("Cookie 热更新后拉起角色会话失败",
						"role_id", ent.info.RoleID, "error", startErr)
				} else {
					slog.Info("Cookie 热更新后已拉起角色会话", "role_id", ent.info.RoleID)
				}
			}
			continue
		}
		ent.sess.ReconnectNow()
	}
}

func (c *ConfigController) mergeWithCurrentSecrets(incoming []byte) ([]byte, error) {
	c.mu.RLock()
	cfgPath := c.configPath
	cfg := c.cfg
	c.mu.RUnlock()

	var original []byte
	if cfgPath != "" {
		if b, err := os.ReadFile(cfgPath); err == nil {
			original = b
		}
	} else if cfg != nil {
		if b, err := yaml.Marshal(cfg); err == nil {
			original = b
		}
	}
	return RestoreRedactedYAMLSecrets(incoming, original)
}

// RedactYAMLSecrets 将 YAML AST 中的敏感字段值（password/cookie/api_token/hash/hash1）脱敏替换为占位符。
func RedactYAMLSecrets(raw []byte) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	if doc.Kind == 0 {
		return "", nil
	}
	redactNode(&doc)
	out, err := encodeYAMLDoc(&doc)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// RestoreRedactedYAMLSecrets 将用户编辑后的 YAML 中保留的脱敏占位符按原路径安全还原为磁盘真实机密。
func RestoreRedactedYAMLSecrets(incoming, original []byte) ([]byte, error) {
	var inDoc yaml.Node
	if err := yaml.Unmarshal(incoming, &inDoc); err != nil {
		return nil, fmt.Errorf("YAML 语法解析失败: %w", err)
	}
	if inDoc.Kind == 0 {
		return incoming, nil
	}

	origSecrets := make(map[string]string)
	if len(original) > 0 {
		var origDoc yaml.Node
		if err := yaml.Unmarshal(original, &origDoc); err == nil {
			collectSecretScalars(&origDoc, "", origSecrets)
		}
	}

	if err := restoreSecretScalars(&inDoc, "", origSecrets); err != nil {
		return nil, err
	}
	return encodeYAMLDoc(&inDoc)
}

func redactNode(n *yaml.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, child := range n.Content {
			redactNode(child)
		}
	case yaml.SequenceNode:
		for _, child := range n.Content {
			redactNode(child)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			v := n.Content[i+1]
			if sensitiveYAMLKeys[strings.ToLower(k.Value)] && v.Kind == yaml.ScalarNode && strings.TrimSpace(v.Value) != "" {
				v.Value = redactedPlaceholder
				v.Tag = "!!str"
				v.Style = yaml.DoubleQuotedStyle
				continue
			}
			redactNode(v)
		}
	}
}

func collectSecretScalars(n *yaml.Node, prefix string, out map[string]string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, child := range n.Content {
			collectSecretScalars(child, prefix, out)
		}
	case yaml.SequenceNode:
		for idx, child := range n.Content {
			collectSecretScalars(child, prefix+"["+strconv.Itoa(idx)+"]", out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			v := n.Content[i+1]
			keyLower := strings.ToLower(k.Value)
			path := k.Value
			if prefix != "" {
				path = prefix + "." + k.Value
			}
			if sensitiveYAMLKeys[keyLower] && v.Kind == yaml.ScalarNode {
				out[path] = v.Value
				continue
			}
			collectSecretScalars(v, path, out)
		}
	}
}

func restoreSecretScalars(n *yaml.Node, prefix string, orig map[string]string) error {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, child := range n.Content {
			if err := restoreSecretScalars(child, prefix, orig); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for idx, child := range n.Content {
			if err := restoreSecretScalars(child, prefix+"["+strconv.Itoa(idx)+"]", orig); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			v := n.Content[i+1]
			keyLower := strings.ToLower(k.Value)
			path := k.Value
			if prefix != "" {
				path = prefix + "." + k.Value
			}
			if sensitiveYAMLKeys[keyLower] && v.Kind == yaml.ScalarNode && v.Value == redactedPlaceholder {
				origVal, exists := orig[path]
				if !exists {
					return fmt.Errorf("敏感字段 %s 包含未替换的脱敏占位符且无原始值可还原，请填写实际值或删除该字段", path)
				}
				v.Value = origVal
				v.Tag = "!!str"
				v.Style = yaml.DoubleQuotedStyle
				continue
			}
			if err := restoreSecretScalars(v, path, orig); err != nil {
				return err
			}
		}
	}
	return nil
}

func encodeYAMLDoc(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// StartXindongCaptcha 拉取心动官方登录图形验证码，以 Data URL 返回给跨端界面展示。
func (c *ConfigController) StartXindongCaptcha(ctx context.Context) (*web.XindongCaptchaChallenge, error) {
	sid, ct, img, err := c.xdLoginMgr.StartCaptcha(ctx)
	if err != nil {
		return nil, err
	}
	return &web.XindongCaptchaChallenge{
		SessionID:    sid,
		ImageDataURL: "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(img),
	}, nil
}

// CompleteXindongLogin 提交用户输入的账号密码与验证码换取心动 Cookie，并自动热更新至目标账号。
func (c *ConfigController) CompleteXindongLogin(ctx context.Context, accountIndex int, sessionID, username, password, captcha string) error {
	cookie, err := c.xdLoginMgr.SubmitLogin(ctx, sessionID, username, password, captcha)
	if err != nil {
		return err
	}
	return c.UpdateAccountCookie(accountIndex, cookie)
}

// StartXindongQQQR 发起一次心动 QQ 互联扫码会话。
func (c *ConfigController) StartXindongQQQR(ctx context.Context) (*web.XindongQQQRChallenge, error) {
	ch, err := c.qqLoginMgr.StartQR(ctx)
	if err != nil {
		return nil, err
	}
	return &web.XindongQQQRChallenge{
		SessionID:      ch.SessionID,
		QRImageDataURL: ch.QRImageDataURL,
		ExpiresInSec:   ch.ExpiresInSec,
	}, nil
}

// PollXindongQQQR 轮询心动 QQ 互联扫码结果；授权成功后自动写入 Cookie 并触发热重连。
func (c *ConfigController) PollXindongQQQR(ctx context.Context, accountIndex int, sessionID string) (*web.XindongQQQRPollResponse, error) {
	res, err := c.qqLoginMgr.PollQR(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if res.Status == "authorized" {
		if err := c.UpdateAccountCookie(accountIndex, res.Cookie); err != nil {
			return nil, fmt.Errorf("QQ 授权成功但更新配置失败: %w", err)
		}
		return &web.XindongQQQRPollResponse{
			Status:       "success",
			Message:      "QQ 快捷登录成功，A1/A2 Cookie 已落盘并触发热重连",
			QQNickname:   res.QQNickname,
			AccountIndex: accountIndex,
		}, nil
	}
	return &web.XindongQQQRPollResponse{
		Status:       res.Status,
		Message:      res.Message,
		QQNickname:   res.QQNickname,
		AccountIndex: accountIndex,
	}, nil
}

func inferAccountLoginMethod(acc config.AccountConfig, nodeName, cfgPath string) string {
	switch strings.ToLower(strings.TrimSpace(acc.LoginMethod)) {
	case "qq", "qq_oauth", "qq_quick":
		return "qq"
	case "password", "pwd", "xindong":
		return "password"
	case "cookie", "manual":
		return "cookie"
	}
	if !IsXindongPlatform(acc.Platform) {
		return "cookie"
	}
	u := strings.TrimSpace(acc.Username)
	if isLikelyQQNumber(u) {
		return "qq"
	}
	lowerHint := strings.ToLower(nodeName + " " + cfgPath)
	if strings.Contains(lowerHint, "qq") && strings.TrimSpace(acc.Password) == "" {
		return "qq"
	}
	return "password"
}

func isLikelyQQNumber(s string) bool {
	if len(s) < 5 || len(s) > 12 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
