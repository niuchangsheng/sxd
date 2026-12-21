package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type v1MockRoleProvider struct{ roles []RoleInfo }

func (m *v1MockRoleProvider) ListRoles() []RoleInfo { return m.roles }

type v1MockRoutineProvider struct{}

func (m *v1MockRoutineProvider) ListRoutines(string) []RoutineStatus      { return []RoutineStatus{} }
func (m *v1MockRoutineProvider) ToggleRoutine(string, string, bool) error { return nil }
func (m *v1MockRoutineProvider) ApplyPreset(string, string) error         { return nil }

type stubControl struct {
	mu          sync.Mutex
	reconnected []string
	paused      []string
	resumed     []string
	pauseAllN   int
	resumeAllN  int
	triggered   []string
	cookies     map[int]string
	savedYAML   string
	shopItems   []ShopItemInfo
}

func (c *stubControl) ReconnectRole(roleID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reconnected = append(c.reconnected, roleID)
	return nil
}

func (c *stubControl) PauseRole(roleID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paused = append(c.paused, roleID)
	return nil
}

func (c *stubControl) ResumeRole(roleID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resumed = append(c.resumed, roleID)
	return nil
}

func (c *stubControl) PauseAllRoles() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pauseAllN++
	return 2
}

func (c *stubControl) ResumeAllRoles() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resumeAllN++
	return 2
}

func (c *stubControl) TriggerRoutine(roleID, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.triggered = append(c.triggered, roleID+":"+id)
	return nil
}

func (c *stubControl) SearchShopItems(q string) ([]ShopItemInfo, error) {
	out := make([]ShopItemInfo, 0, len(c.shopItems))
	for _, it := range c.shopItems {
		if q == "" || strings.Contains(it.Name, q) {
			out = append(out, it)
		}
	}
	return out, nil
}

func (c *stubControl) GetSanitizedConfig() (*SanitizedConfig, error) {
	return &SanitizedConfig{
		NodeName: "dev-test",
		Host:     "127.0.0.1",
		Port:     8080,
		Accounts: []SanitizedAccount{{Index: 0, Platform: "xindong", Username: "u1", HasCookie: true, CookieHint: "xd_***"}},
	}, nil
}

func (c *stubControl) ValidateRawYAML(raw string) error {
	if strings.Contains(raw, "INVALID") {
		return errors.New("invalid yaml")
	}
	return nil
}

func (c *stubControl) SaveRawYAML(raw string) error {
	if err := c.ValidateRawYAML(raw); err != nil {
		return err
	}
	c.mu.Lock()
	c.savedYAML = raw
	c.mu.Unlock()
	return nil
}

func (c *stubControl) UpdateAccountCookie(idx int, cookie string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cookies == nil {
		c.cookies = make(map[int]string)
	}
	c.cookies[idx] = cookie
	return nil
}

func TestServerFailClosedNonLoopbackWithoutToken(t *testing.T) {
	srv := NewServer("0.0.0.0", 0, nil, nil, "test")
	if err := srv.Start(context.Background()); err == nil {
		_ = srv.Shutdown(context.Background())
		t.Fatal("expected non-loopback bind without api_token to fail closed")
	}
}

func TestServerV1AuthCORSControlAndSSE(t *testing.T) {
	logBuf := NewLogBuffer(100)
	roles := &v1MockRoleProvider{
		roles: []RoleInfo{{
			RoleID:       "s0-hero",
			RoleName:     "hero",
			ServerID:     "s0",
			Platform:     "xindong",
			AccountIndex: 0,
			State:        "Active",
			Assets:       &RoleAssets{Level: 300, VIP: 8, Coins: 1000000, Ingots: 58000, Stamina: 50},
		}},
	}
	ctrl := &stubControl{
		shopItems: []ShopItemInfo{
			{ID: 47, ItemID: 7089, Name: "天魂", Tab: "VIP5", NeedVIP: 5, DaoYuanPrice: 20, Currency: "daoyuan"},
			{ID: 12, ItemID: 2471, Name: "高级灵石", Tab: "普通", IngotPrice: 3, IngotOnly: true, Currency: "ingot"},
		},
	}

	srv := NewServer("127.0.0.1", 0, roles, logBuf, "1.0-test")
	srv.SetNodeName("dev-niuchangsheng")
	srv.SetAPIToken("super-secret-token")
	srv.SetRoleController(ctrl)
	srv.SetRoutineTrigger(ctrl)
	srv.SetShopCatalog(ctrl)
	srv.SetConfigController(ctrl)
	srv.SetRoutineProvider(&v1MockRoutineProvider{})

	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	base := "http://" + srv.Addr()
	hc := &http.Client{Timeout: 5 * time.Second}

	// 1. 无 Token 请求必须返回 401
	resp, err := hc.Get(base + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET health without token: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status without token = %d, want 401", resp.StatusCode)
	}

	// 2. OPTIONS CORS 预检放行
	reqOpt, _ := http.NewRequest(http.MethodOptions, base+"/api/v1/roles", nil)
	reqOpt.Header.Set("Origin", "wails://wails")
	respOpt, err := hc.Do(reqOpt)
	if err != nil {
		t.Fatalf("OPTIONS: %v", err)
	}
	_ = respOpt.Body.Close()
	if respOpt.StatusCode != http.StatusNoContent || respOpt.Header.Get("Access-Control-Allow-Origin") != "wails://wails" {
		t.Fatalf("unexpected CORS preflight status=%d origin=%q", respOpt.StatusCode, respOpt.Header.Get("Access-Control-Allow-Origin"))
	}

	doAuth := func(method, path string, body any) *http.Response {
		t.Helper()
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, base+path, rdr)
		req.Header.Set("Authorization", "Bearer super-secret-token")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := hc.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return res
	}

	// 3. 启动 SSE 订阅，验证实时收到 log 与 ingot_alert 事件
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, base+"/api/v1/events?token=super-secret-token", nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer sseResp.Body.Close()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d", sseResp.StatusCode)
	}

	seenEvents := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				seenEvents <- strings.TrimPrefix(line, "event: ")
			}
		}
	}()

	// 等待 hello 事件后触发一条元宝负变动和一条带敏感字段的日志
	if ev := <-seenEvents; ev != "hello" {
		t.Fatalf("first SSE event = %q, want hello", ev)
	}
	srv.IngotAudit().Record("s0-hero", 58000, 57900)
	_ = logBuf.Handle(context.Background(), func() slog.Record {
		r := slog.NewRecord(time.Now(), slog.LevelWarn, "登录刷新", 0)
		r.AddAttrs(slog.String("role_id", "s0-hero"), slog.String("cookie", "topsecret"))
		return r
	}())

	gotAlert, gotLog := false, false
	deadline := time.After(2 * time.Second)
	for !(gotAlert && gotLog) {
		select {
		case ev := <-seenEvents:
			if ev == "ingot_alert" {
				gotAlert = true
			}
			if ev == "log" {
				gotLog = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for SSE events: gotAlert=%v gotLog=%v", gotAlert, gotLog)
		}
	}

	// 4. 校验 /api/v1/health 与 /api/v1/audit/ingots 与 /api/v1/roles
	res := doAuth(http.MethodGet, "/api/v1/health", nil)
	var health map[string]any
	_ = json.NewDecoder(res.Body).Decode(&health)
	_ = res.Body.Close()
	if health["node_name"] != "dev-niuchangsheng" || int(health["ingot_alert_count"].(float64)) != 1 {
		t.Fatalf("unexpected health: %+v", health)
	}

	res = doAuth(http.MethodGet, "/api/v1/roles", nil)
	var roleList []RoleInfo
	_ = json.NewDecoder(res.Body).Decode(&roleList)
	_ = res.Body.Close()
	if len(roleList) != 1 || roleList[0].Assets == nil || roleList[0].Assets.IngotDeltaToday != -100 {
		t.Fatalf("unexpected roles: %+v", roleList)
	}

	// 5. 校验日志检索脱敏
	res = doAuth(http.MethodGet, "/api/v1/logs?role=s0-hero&level=WARN&q=登录", nil)
	var logs []LogEntry
	_ = json.NewDecoder(res.Body).Decode(&logs)
	_ = res.Body.Close()
	if len(logs) != 1 || strings.Contains(logs[0].Attrs["cookie"], "topsecret") {
		t.Fatalf("unexpected filtered/redacted logs: %+v", logs)
	}

	// 6. 校验商店搜索、角色重连、手动触发、Cookie 热更新
	res = doAuth(http.MethodGet, "/api/v1/dict/shop-items?q=天魂", nil)
	var shopList []ShopItemInfo
	_ = json.NewDecoder(res.Body).Decode(&shopList)
	_ = res.Body.Close()
	if len(shopList) != 1 || shopList[0].ItemID != 7089 {
		t.Fatalf("unexpected shop items: %+v", shopList)
	}

	res = doAuth(http.MethodPost, "/api/v1/roles/s0-hero/reconnect", nil)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("reconnect status = %d", res.StatusCode)
	}

	res = doAuth(http.MethodPost, "/api/v1/roles/s0-hero/pause", nil)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("pause status = %d", res.StatusCode)
	}

	res = doAuth(http.MethodPost, "/api/v1/roles/s0-hero/resume", nil)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("resume status = %d", res.StatusCode)
	}

	res = doAuth(http.MethodPost, "/api/v1/roles/pause-all", nil)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("pause-all status = %d", res.StatusCode)
	}

	res = doAuth(http.MethodPost, "/api/v1/roles/resume-all", nil)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("resume-all status = %d", res.StatusCode)
	}

	res = doAuth(http.MethodPost, "/api/v1/roles/s0-hero/routines/shop/trigger", nil)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("trigger status = %d", res.StatusCode)
	}

	res = doAuth(http.MethodPost, "/api/v1/accounts/0/cookie", map[string]string{"cookie": "xd_sid=new123"})
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cookie status = %d", res.StatusCode)
	}

	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	if len(ctrl.reconnected) != 1 || ctrl.reconnected[0] != "s0-hero" {
		t.Fatalf("reconnected = %v", ctrl.reconnected)
	}
	if len(ctrl.paused) != 1 || ctrl.paused[0] != "s0-hero" {
		t.Fatalf("paused = %v", ctrl.paused)
	}
	if len(ctrl.resumed) != 1 || ctrl.resumed[0] != "s0-hero" {
		t.Fatalf("resumed = %v", ctrl.resumed)
	}
	if ctrl.pauseAllN != 1 || ctrl.resumeAllN != 1 {
		t.Fatalf("pauseAllN=%d resumeAllN=%d", ctrl.pauseAllN, ctrl.resumeAllN)
	}
	if len(ctrl.triggered) != 1 || ctrl.triggered[0] != "s0-hero:shop" {
		t.Fatalf("triggered = %v", ctrl.triggered)
	}
	if got := ctrl.cookies[0]; got != "xd_sid=new123" {
		t.Fatalf("cookie = %q", got)
	}
	_ = fmt.Sprint(base)
}
