package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultXindongCaptchaBaseURL = "https://www.xd.com/security/captcha/"
	defaultXindongLoginSvcURL    = "https://www.xd.com/users/loginService"
	xindongLoginSessionTTL       = 10 * time.Minute
	xindongMaxPendingSessions    = 32
)

var xdMsgRegex = regexp.MustCompile(`"message"\s*:\s*"([^"]+)"`)

type xindongLoginSession struct {
	client     *http.Client
	identifier string
	createdAt  time.Time
}

// XindongLoginManager 管理心动通行证交互式登录会话（获取官方图形验证码 -> 由用户亲自输入 -> 换取 A1/A2 Cookie）。
// 彻底取代外部 python3 scripts/browser_login.py 依赖，且严禁任何自动破解/绕过验证码行为。
type XindongLoginManager struct {
	mu             sync.Mutex
	sessions       map[string]*xindongLoginSession
	captchaBaseURL string
	loginSvcURL    string
	transport      http.RoundTripper
}

// NewXindongLoginManager 创建心动交互式登录管理器。
func NewXindongLoginManager() *XindongLoginManager {
	return &XindongLoginManager{
		sessions:       make(map[string]*xindongLoginSession),
		captchaBaseURL: defaultXindongCaptchaBaseURL,
		loginSvcURL:    defaultXindongLoginSvcURL,
		transport: &http.Transport{
			Proxy: nil, // 直连心动服务器，避免受本机代理干扰
		},
	}
}

// StartCaptcha 创建新的交互式登录会话并拉取心动官方图形验证码图片。
func (m *XindongLoginManager) StartCaptcha(ctx context.Context) (sessionID, contentType string, imageBytes []byte, err error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return "", "", nil, fmt.Errorf("xindong-login: create cookie jar: %w", err)
	}
	client := &http.Client{
		Transport: m.transport,
		Jar:       jar,
		Timeout:   15 * time.Second,
	}

	ident := randomHex(8)
	captchaURL := m.captchaBaseURL + ident
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, captchaURL, nil)
	if err != nil {
		return "", "", nil, fmt.Errorf("xindong-login: build captcha request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.xd.com/users/login")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", nil, fmt.Errorf("xindong-login: fetch captcha failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", nil, fmt.Errorf("xindong-login: captcha http status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", "", nil, fmt.Errorf("xindong-login: read captcha body: %w", err)
	}
	if len(data) == 0 {
		return "", "", nil, fmt.Errorf("xindong-login: empty captcha image")
	}

	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = http.DetectContentType(data)
	}

	sid := randomHex(16)
	m.mu.Lock()
	m.pruneExpiredLocked(time.Now())
	if len(m.sessions) >= xindongMaxPendingSessions {
		var oldestID string
		var oldestTime time.Time
		for id, st := range m.sessions {
			if oldestID == "" || st.createdAt.Before(oldestTime) {
				oldestID = id
				oldestTime = st.createdAt
			}
		}
		if oldestID != "" {
			delete(m.sessions, oldestID)
		}
	}
	m.sessions[sid] = &xindongLoginSession{
		client:     client,
		identifier: ident,
		createdAt:  time.Now(),
	}
	m.mu.Unlock()

	return sid, ct, data, nil
}

// SubmitLogin 使用用户亲手输入的账号、密码与图形验证码向心动认证接口换取完整 A1/A2 Cookie。
func (m *XindongLoginManager) SubmitLogin(ctx context.Context, sessionID, username, password, captcha string) (string, error) {
	sessionID = strings.TrimSpace(sessionID)
	username = strings.TrimSpace(username)
	captcha = strings.TrimSpace(captcha)
	if sessionID == "" {
		return "", fmt.Errorf("登录会话已失效，请重新获取验证码")
	}
	if username == "" || password == "" || captcha == "" {
		return "", fmt.Errorf("用户名、密码与验证码均不能为空")
	}

	m.mu.Lock()
	m.pruneExpiredLocked(time.Now())
	sess, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if !ok || sess == nil {
		return "", fmt.Errorf("验证码会话不存在或已过期，请点击刷新验证码")
	}

	u, err := url.Parse(m.loginSvcURL)
	if err != nil {
		return "", fmt.Errorf("xindong-login: invalid login service url: %w", err)
	}
	q := u.Query()
	q.Set("data[User][username]", username)
	q.Set("data[User][password]", password)
	q.Set("data[User][remember_me]", "true")
	q.Set("data[User][site]", "xd")
	q.Set("app", "sxd")
	q.Set("captcha", captcha)
	q.Set("captcha_identifier", sess.identifier)
	q.Set("callback", "jQuery1102_"+randomHex(4))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("xindong-login: build login request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.xd.com/users/login")

	resp, err := sess.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("连接心动认证服务器失败: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", fmt.Errorf("读取心动认证响应失败: %w", err)
	}
	body := string(bodyBytes)

	if strings.Contains(body, `"user":-1`) {
		if matches := xdMsgRegex.FindStringSubmatch(body); len(matches) == 2 && matches[1] != "" {
			return "", fmt.Errorf("心动平台提示: %s", matches[1])
		}
		return "", fmt.Errorf("登录失败：验证码错误或账号密码不匹配")
	}

	if !strings.Contains(body, `"id":`) && !strings.Contains(body, `"username":`) {
		preview := body
		if len(preview) > 120 {
			preview = preview[:120]
		}
		return "", fmt.Errorf("未能识别心动登录响应: %s", preview)
	}

	cookieStr := collectXindongCookies(sess.client.Jar, u)
	if !strings.Contains(cookieStr, "A1=") {
		return "", fmt.Errorf("登录响应成功但未捕获到核心 A1 通行证 Cookie")
	}
	return cookieStr, nil
}

func (m *XindongLoginManager) pruneExpiredLocked(now time.Time) {
	for id, st := range m.sessions {
		if now.Sub(st.createdAt) > xindongLoginSessionTTL {
			delete(m.sessions, id)
		}
	}
}

func collectXindongCookies(jar http.CookieJar, targetURL *url.URL) string {
	if jar == nil {
		return ""
	}
	seen := make(map[string]string)
	order := make([]string, 0, 8)
	checkURLs := []*url.URL{targetURL}
	for _, raw := range []string{"https://www.xd.com/", "https://sxd.xd.com/"} {
		if parsed, err := url.Parse(raw); err == nil {
			checkURLs = append(checkURLs, parsed)
		}
	}
	for _, u := range checkURLs {
		if u == nil {
			continue
		}
		for _, c := range jar.Cookies(u) {
			if c.Name == "" || c.Value == "" {
				continue
			}
			if _, exists := seen[c.Name]; !exists {
				order = append(order, c.Name)
			}
			seen[c.Name] = c.Value
		}
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+"="+seen[k])
	}
	return strings.Join(parts, "; ")
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
