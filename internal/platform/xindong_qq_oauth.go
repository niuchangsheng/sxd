package platform

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultXindongQQLoginURL = "https://www.xd.com/oauth/qq_login"
	defaultQQXLoginURL       = "https://xui.ptlogin2.qq.com/cgi-bin/xlogin"
	defaultQQQRShowURL       = "https://ssl.ptlogin2.qq.com/ptqrshow"
	defaultQQQRLoginURL      = "https://ssl.ptlogin2.qq.com/ptqrlogin"
	defaultQQAuthorizeURL    = "https://graph.qq.com/oauth2.0/authorize"
	defaultQQRedirectTarget  = "https://graph.qq.com/oauth2.0/login_jump"
	qqConnectAppID           = "716027609"
	qqConnectDAID            = "383"
	qqQRSessionTTL           = 5 * time.Minute
	qqQRMaxPendingSessions   = 32
	qqOAuthUserAgent         = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
)

var (
	qqPtuiCBRegex      = regexp.MustCompile(`ptuiCB\(([^)]*)\)`)
	qqSingleQuoteRegex = regexp.MustCompile(`'([^']*)'`)
	qqOpenAPIChooseRe  = regexp.MustCompile(`name=["']api_choose["'][^>]*value=["'](\d+)["']`)
	qqJSRedirectRe     = regexp.MustCompile(`(?:(?:window|top|parent)\.)?location(?:\.href|\.replace)?\s*(?:=|\()\s*["'](https?:\\?/\\?/[^"']+xd\.com\\?/oauth\\?/qq_callback[^"']+)["']`)
	qqMetaRefreshRe    = regexp.MustCompile(`(?i)url=([^"'\s>]+xd\.com/oauth/qq_callback[^"'\s>]*)`)
	qqXLoginVersionRe  = regexp.MustCompile(`version:"(\d{8,14})"`)
)

// QQQRChallenge 表示一次新建的 QQ 互联官方扫码登录会话。
type QQQRChallenge struct {
	SessionID      string `json:"session_id"`
	QRImageDataURL string `json:"qr_image_data_url"`
	ExpiresInSec   int    `json:"expires_in_sec"`
}

// QQQRPollResult 表示单次轮询 QQ 扫码登录的结果。
type QQQRPollResult struct {
	// Status: "waiting" | "scanned" | "authorized" | "expired" | "rejected"
	Status     string
	Message    string
	QQNickname string
	Cookie     string // 仅在 Status == "authorized" 时填充 "A1=...; A2=..."
}

type qqQRSession struct {
	client       *http.Client
	jar          *cookiejar.Jar
	showURL      string
	responseType string
	clientID     string
	redirectURI  string
	scope        string
	state        string
	openAPI      string
	loginSig     string
	jsVer        string
	qrsig        string
	createdAt    time.Time
}

// XindongQQLoginManager 管理心动平台「QQ 快捷登录 (QQ 互联 OAuth 2.0 扫码)」的纯 Go 会话。
// 每次扫码使用完全隔离的一次性 http.CookieJar，绝不依赖本机浏览器或 Python，且严禁绕过任何安全验证。
type XindongQQLoginManager struct {
	mu           sync.Mutex
	sessions     map[string]*qqQRSession
	xdQQLoginURL string
	qqXLoginURL  string
	qqQRShowURL  string
	qqQRLoginURL string
	qqAuthURL    string
	xdCookieHost string
	transport    http.RoundTripper
}

// NewXindongQQLoginManager 创建心动 QQ 互联扫码登录管理器。
func NewXindongQQLoginManager() *XindongQQLoginManager {
	return &XindongQQLoginManager{
		sessions:     make(map[string]*qqQRSession),
		xdQQLoginURL: defaultXindongQQLoginURL,
		qqXLoginURL:  defaultQQXLoginURL,
		qqQRShowURL:  defaultQQQRShowURL,
		qqQRLoginURL: defaultQQQRLoginURL,
		qqAuthURL:    defaultQQAuthorizeURL,
		xdCookieHost: "https://www.xd.com/",
		transport: &http.Transport{
			Proxy: nil, // 直连心动与 QQ 互联，避免本机代理干扰
		},
	}
}

// StartQR 发起一次心动 QQ 互联扫码会话，返回官方 PNG 二维码（Base64 Data URL）。
func (m *XindongQQLoginManager) StartQR(ctx context.Context) (*QQQRChallenge, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: create cookie jar: %w", err)
	}
	client := &http.Client{
		Transport: m.transport,
		Jar:       jar,
		Timeout:   15 * time.Second,
	}

	// Step 1: 访问 www.xd.com/oauth/qq_login -> 自动跳转至 graph.qq.com/oauth2.0/show?...
	req1, err := http.NewRequestWithContext(ctx, http.MethodGet, m.xdQQLoginURL, nil)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: build oauth start request: %w", err)
	}
	req1.Header.Set("User-Agent", qqOAuthUserAgent)
	req1.Header.Set("Referer", "https://www.xd.com/users/login")

	resp1, err := client.Do(req1)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: oauth start failed: %w", err)
	}
	showHTMLBytes, readErr := io.ReadAll(io.LimitReader(resp1.Body, 512*1024))
	resp1.Body.Close()
	if readErr != nil {
		return nil, fmt.Errorf("xindong-qq: read oauth show page: %w", readErr)
	}
	if resp1.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("xindong-qq: oauth show http status %d", resp1.StatusCode)
	}

	finalURL := resp1.Request.URL
	q := finalURL.Query()
	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")
	state := q.Get("state")
	scope := q.Get("scope")
	responseType := q.Get("response_type")
	if responseType == "" {
		responseType = "code"
	}
	if clientID == "" || redirectURI == "" {
		return nil, fmt.Errorf("xindong-qq: missing client_id or redirect_uri in %s", finalURL.String())
	}

	openAPI := "1010"
	if matches := qqOpenAPIChooseRe.FindAllStringSubmatch(string(showHTMLBytes), -1); len(matches) > 0 {
		ids := make([]string, 0, len(matches))
		for _, mm := range matches {
			if len(mm) > 1 && mm[1] != "" {
				ids = append(ids, mm[1])
			}
		}
		if len(ids) > 0 {
			openAPI = strings.Join(ids, "_")
		}
	}

	// Step 2: 访问 ptlogin xlogin 初始化 pt_login_sig Cookie
	xloginU, err := url.Parse(m.qqXLoginURL)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: parse xlogin url: %w", err)
	}
	xq := xloginU.Query()
	xq.Set("appid", qqConnectAppID)
	xq.Set("daid", qqConnectDAID)
	xq.Set("style", "33")
	xq.Set("login_text", "登录")
	xq.Set("hide_title_bar", "1")
	xq.Set("hide_border", "1")
	xq.Set("target", "self")
	xq.Set("s_url", defaultQQRedirectTarget)
	xq.Set("pt_3rd_aid", clientID)
	xloginU.RawQuery = xq.Encode()

	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, xloginU.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: build xlogin request: %w", err)
	}
	req2.Header.Set("User-Agent", qqOAuthUserAgent)
	req2.Header.Set("Referer", finalURL.String())

	resp2, err := client.Do(req2)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: xlogin failed: %w", err)
	}
	xloginBody, _ := io.ReadAll(io.LimitReader(resp2.Body, 256*1024))
	resp2.Body.Close()
	jsVer := "202611101637"
	if vm := qqXLoginVersionRe.FindSubmatch(xloginBody); len(vm) > 1 {
		jsVer = string(vm[1])
	}

	// Step 3: 拉取官方 QQ 登录二维码 PNG 与 qrsig Cookie
	qrU, err := url.Parse(m.qqQRShowURL)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: parse qrshow url: %w", err)
	}
	qq := qrU.Query()
	qq.Set("appid", qqConnectAppID)
	qq.Set("e", "2")
	qq.Set("l", "M")
	qq.Set("s", "3")
	qq.Set("d", "72")
	qq.Set("v", "4")
	qq.Set("t", fmt.Sprintf("0.%d", time.Now().UnixNano()%1000000000))
	qq.Set("daid", qqConnectDAID)
	qq.Set("pt_3rd_aid", clientID)
	qrU.RawQuery = qq.Encode()

	req3, err := http.NewRequestWithContext(ctx, http.MethodGet, qrU.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: build qrshow request: %w", err)
	}
	req3.Header.Set("User-Agent", qqOAuthUserAgent)
	req3.Header.Set("Referer", xloginU.String())

	resp3, err := client.Do(req3)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: fetch qr image failed: %w", err)
	}
	qrBytes, err := io.ReadAll(io.LimitReader(resp3.Body, 512*1024))
	resp3.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: read qr image: %w", err)
	}
	if resp3.StatusCode != http.StatusOK || len(qrBytes) == 0 {
		return nil, fmt.Errorf("xindong-qq: unexpected qr response status=%d bytes=%d", resp3.StatusCode, len(qrBytes))
	}

	loginSig := findCookieValue(jar, xloginU, "pt_login_sig")
	qrsig := findCookieValue(jar, qrU, "qrsig")
	if qrsig == "" {
		return nil, fmt.Errorf("xindong-qq: missing qrsig cookie from ptqrshow")
	}

	ct := strings.TrimSpace(resp3.Header.Get("Content-Type"))
	if ct == "" || !strings.HasPrefix(ct, "image/") {
		ct = http.DetectContentType(qrBytes)
	}
	if !strings.HasPrefix(ct, "image/") {
		ct = "image/png"
	}

	sid := randomHex(16)
	m.mu.Lock()
	m.pruneExpiredLocked(time.Now())
	if len(m.sessions) >= qqQRMaxPendingSessions {
		var oldestID string
		var oldestAt time.Time
		for id, st := range m.sessions {
			if oldestID == "" || st.createdAt.Before(oldestAt) {
				oldestID = id
				oldestAt = st.createdAt
			}
		}
		if oldestID != "" {
			delete(m.sessions, oldestID)
		}
	}
	m.sessions[sid] = &qqQRSession{
		client:       client,
		jar:          jar,
		showURL:      finalURL.String(),
		responseType: responseType,
		clientID:     clientID,
		redirectURI:  redirectURI,
		scope:        scope,
		state:        state,
		openAPI:      openAPI,
		loginSig:     loginSig,
		jsVer:        jsVer,
		qrsig:        qrsig,
		createdAt:    time.Now(),
	}
	m.mu.Unlock()

	return &QQQRChallenge{
		SessionID:      sid,
		QRImageDataURL: "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(qrBytes),
		ExpiresInSec:   120,
	}, nil
}

// PollQR 查询 QQ 扫码状态；一旦扫码确认成功，自动完成 QQ 互联 OAuth 授权并提取心动 A1/A2 Cookie。
func (m *XindongQQLoginManager) PollQR(ctx context.Context, sessionID string) (*QQQRPollResult, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, fmt.Errorf("扫码会话无效，请重新获取二维码")
	}

	m.mu.Lock()
	m.pruneExpiredLocked(time.Now())
	sess, ok := m.sessions[sessionID]
	m.mu.Unlock()
	if !ok || sess == nil {
		return &QQQRPollResult{
			Status:  "expired",
			Message: "二维码会话已过期，请点击刷新二维码",
		}, nil
	}

	pollU, err := url.Parse(m.qqQRLoginURL)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: parse ptqrlogin url: %w", err)
	}
	pq := pollU.Query()
	pq.Set("u1", defaultQQRedirectTarget)
	pq.Set("ptqrtoken", strconv.Itoa(qqHash33(sess.qrsig)))
	pq.Set("ptredirect", "0")
	pq.Set("h", "1")
	pq.Set("t", "1")
	pq.Set("g", "1")
	pq.Set("from_ui", "1")
	pq.Set("ptlang", "2052")
	pq.Set("action", fmt.Sprintf("0-0-%d", time.Now().UnixMilli()))
	jsVer := sess.jsVer
	if jsVer == "" {
		jsVer = "202611101637"
	}
	pq.Set("js_ver", jsVer)
	pq.Set("js_type", "1")
	pq.Set("login_sig", sess.loginSig)
	pq.Set("pt_uistyle", "40")
	pq.Set("aid", qqConnectAppID)
	pq.Set("daid", qqConnectDAID)
	pq.Set("pt_3rd_aid", sess.clientID)
	pollU.RawQuery = pq.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollU.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: build poll request: %w", err)
	}
	req.Header.Set("User-Agent", qqOAuthUserAgent)
	req.Header.Set("Referer", "https://xui.ptlogin2.qq.com/")

	resp, err := sess.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: poll failed: %w", err)
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("xindong-qq: read poll body: %w", err)
	}

	code, checkSigURL, msg, nickname, okParse := parsePtuiCB(string(bodyBytes))
	if !okParse {
		return nil, fmt.Errorf("xindong-qq: 无法解析 QQ 扫码状态响应")
	}

	switch code {
	case "66":
		return &QQQRPollResult{Status: "waiting", Message: "请打开手机 QQ 扫描二维码"}, nil
	case "67":
		return &QQQRPollResult{Status: "scanned", Message: "已扫码，请在手机 QQ 上点击「确认登录」"}, nil
	case "65":
		m.deleteSession(sessionID)
		return &QQQRPollResult{Status: "expired", Message: "二维码已失效，请点击刷新"}, nil
	case "68":
		m.deleteSession(sessionID)
		return &QQQRPollResult{Status: "rejected", Message: "已在手机 QQ 取消本次登录"}, nil
	case "0":
		m.deleteSession(sessionID)
		cookieStr, err := m.exchangeOAuthForXindongCookie(ctx, sess, checkSigURL)
		if err != nil {
			return nil, err
		}
		return &QQQRPollResult{
			Status:     "authorized",
			Message:    "QQ 快捷授权成功",
			QQNickname: nickname,
			Cookie:     cookieStr,
		}, nil
	default:
		if msg == "" {
			msg = fmt.Sprintf("QQ 登录返回状态码 %s", code)
		}
		return &QQQRPollResult{Status: "waiting", Message: msg}, nil
	}
}

func (m *XindongQQLoginManager) exchangeOAuthForXindongCookie(ctx context.Context, sess *qqQRSession, checkSigURL string) (string, error) {
	if strings.TrimSpace(checkSigURL) == "" {
		return "", fmt.Errorf("xindong-qq: QQ 扫码确认成功但缺少 check_sig 跳转地址")
	}

	// Step 4: 跟随 check_sig 写入 graph.qq.com 的 p_skey / skey / uin
	reqSig, err := http.NewRequestWithContext(ctx, http.MethodGet, checkSigURL, nil)
	if err != nil {
		return "", fmt.Errorf("xindong-qq: build check_sig request: %w", err)
	}
	reqSig.Header.Set("User-Agent", qqOAuthUserAgent)
	respSig, err := sess.client.Do(reqSig)
	if err != nil {
		return "", fmt.Errorf("xindong-qq: check_sig failed: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(respSig.Body, 256*1024))
	respSig.Body.Close()

	authU, err := url.Parse(m.qqAuthURL)
	if err != nil {
		return "", fmt.Errorf("xindong-qq: parse authorize url: %w", err)
	}
	pSkey := findCookieValue(sess.jar, authU, "p_skey")
	if pSkey == "" {
		pSkey = findCookieValue(sess.jar, authU, "skey")
	}
	if pSkey == "" {
		return "", fmt.Errorf("xindong-qq: 未能从 QQ 互联会话获取到 p_skey，请重试或手工粘贴 Cookie")
	}

	// Step 5: POST https://graph.qq.com/oauth2.0/authorize 完成 OAuth 授权并跳转至 www.xd.com/oauth/qq_callback
	form := url.Values{}
	form.Set("response_type", sess.responseType)
	form.Set("client_id", sess.clientID)
	form.Set("redirect_uri", sess.redirectURI)
	form.Set("scope", sess.scope)
	form.Set("state", sess.state)
	form.Set("switch", "")
	form.Set("from_ptlogin", "1")
	form.Set("src", "1")
	form.Set("update_auth", "1")
	form.Set("openapi", sess.openAPI)
	form.Set("g_tk", strconv.Itoa(qqGTK(pSkey)))
	form.Set("auth_time", strconv.FormatInt(time.Now().UnixMilli(), 10))
	form.Set("ui", randomUUIDv4())

	reqAuth, err := http.NewRequestWithContext(ctx, http.MethodPost, m.qqAuthURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("xindong-qq: build authorize request: %w", err)
	}
	reqAuth.Header.Set("User-Agent", qqOAuthUserAgent)
	reqAuth.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	reqAuth.Header.Set("Referer", sess.showURL)
	reqAuth.Header.Set("Origin", "https://graph.qq.com")

	respAuth, err := sess.client.Do(reqAuth)
	if err != nil {
		return "", fmt.Errorf("xindong-qq: authorize submit failed: %w", err)
	}
	authBodyBytes, _ := io.ReadAll(io.LimitReader(respAuth.Body, 256*1024))
	respAuth.Body.Close()

	authBodyStr := string(authBodyBytes)
	cbURL := ""
	if mm := qqJSRedirectRe.FindStringSubmatch(authBodyStr); len(mm) > 1 {
		cbURL = strings.ReplaceAll(mm[1], `\/`, `/`)
	} else if mm := qqMetaRefreshRe.FindStringSubmatch(authBodyStr); len(mm) > 1 {
		cbURL = mm[1]
	}
	if cbURL != "" {
		cbReq, cbErr := http.NewRequestWithContext(ctx, http.MethodGet, cbURL, nil)
		if cbErr == nil {
			cbReq.Header.Set("User-Agent", qqOAuthUserAgent)
			cbReq.Header.Set("Referer", m.qqAuthURL)
			if cbResp, doErr := sess.client.Do(cbReq); doErr == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(cbResp.Body, 256*1024))
				cbResp.Body.Close()
			}
		}
	}

	// Step 6: 从隔离 CookieJar 提取 .xd.com / www.xd.com 的 A1 / A2 通行证 Cookie
	cookieMap := make(map[string]string)
	for _, rawHost := range []string{m.xdCookieHost, "https://xd.com/"} {
		if u, uErr := url.Parse(rawHost); uErr == nil {
			for _, c := range sess.jar.Cookies(u) {
				if c.Value != "" {
					cookieMap[c.Name] = c.Value
				}
			}
		}
	}
	if cookieMap["A1"] == "" || cookieMap["A2"] == "" {
		finalHost := ""
		if respAuth != nil && respAuth.Request != nil && respAuth.Request.URL != nil {
			finalHost = respAuth.Request.URL.Host + respAuth.Request.URL.Path
		}
		var names []string
		for k := range cookieMap {
			names = append(names, k)
		}
		slog.Warn("QQ 扫码 OAuth 回调未获取到完整心动 A1/A2 Cookie",
			"authorize_status", respAuth.StatusCode,
			"final_endpoint", finalHost,
			"had_js_redirect", cbURL != "",
			"cookie_names", strings.Join(names, ","),
		)
		return "", fmt.Errorf("xindong-qq: QQ 授权回调未签发完整的心动 A1/A2 Cookie (status=%d, endpoint=%s, cookies=%s)；可能该 QQ 未绑定心动通行证或需先在网页确认绑定，可改用下方「手工粘贴 Cookie」", respAuth.StatusCode, finalHost, strings.Join(names, ","))
	}

	parts := []string{
		"A1=" + cookieMap["A1"],
		"A2=" + cookieMap["A2"],
	}
	return strings.Join(parts, "; "), nil
}

func (m *XindongQQLoginManager) deleteSession(sessionID string) {
	m.mu.Lock()
	delete(m.sessions, sessionID)
	m.mu.Unlock()
}

func (m *XindongQQLoginManager) pruneExpiredLocked(now time.Time) {
	for id, st := range m.sessions {
		if now.Sub(st.createdAt) > qqQRSessionTTL {
			delete(m.sessions, id)
		}
	}
}

func findCookieValue(jar *cookiejar.Jar, u *url.URL, name string) string {
	if jar == nil || u == nil {
		return ""
	}
	for _, c := range jar.Cookies(u) {
		if c.Name == name && c.Value != "" {
			return c.Value
		}
	}
	return ""
}

// qqHash33 实现 QQ ptlogin 客户端同款 ptqrtoken 算法。
func qqHash33(qrsig string) int {
	e := 0
	for i := 0; i < len(qrsig); i++ {
		e += (e << 5) + int(qrsig[i])
	}
	return e & 0x7fffffff
}

// qqGTK 实现 QQ 互联 qlogin_v2.js 同款 g_tk 防 CSRF 令牌算法。
func qqGTK(pSkey string) int {
	h := 5381
	for i := 0; i < len(pSkey); i++ {
		h += (h << 5) + int(pSkey[i])
	}
	return h & 0x7fffffff
}

// parsePtuiCB 解析 ptuiCB('code','sub','url','0','msg','nickname') 响应。
func parsePtuiCB(body string) (code, jumpURL, msg, nickname string, ok bool) {
	m := qqPtuiCBRegex.FindStringSubmatch(body)
	if len(m) < 2 {
		return "", "", "", "", false
	}
	fields := qqSingleQuoteRegex.FindAllStringSubmatch(m[1], -1)
	if len(fields) < 5 {
		return "", "", "", "", false
	}
	code = strings.TrimSpace(fields[0][1])
	jumpURL = strings.TrimSpace(fields[2][1])
	msg = strings.TrimSpace(fields[4][1])
	if len(fields) >= 6 {
		nickname = strings.TrimSpace(fields[5][1])
	}
	return code, jumpURL, msg, nickname, true
}

func randomUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
