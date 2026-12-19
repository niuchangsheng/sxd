package platform

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestQQOAuthHelpers(t *testing.T) {
	if got := qqHash33("abc"); got <= 0 {
		t.Fatalf("unexpected qqHash33: %d", got)
	}
	if got := qqGTK("test_pskey"); got <= 0 {
		t.Fatalf("unexpected qqGTK: %d", got)
	}
	code, jump, msg, nick, ok := parsePtuiCB("ptuiCB('0','0','https://ptlogin2.graph.qq.com/check_sig?foo=1','0','登录成功！','同尘')")
	if !ok || code != "0" || jump != "https://ptlogin2.graph.qq.com/check_sig?foo=1" || msg != "登录成功！" || nick != "同尘" {
		t.Fatalf("unexpected parsePtuiCB result: ok=%v code=%q jump=%q msg=%q nick=%q", ok, code, jump, msg, nick)
	}
}

func TestXindongQQLoginManager_FullQRToCookieFlow(t *testing.T) {
	var pollStep atomic.Int32
	var srv *httptest.Server

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/qq_login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A1", Value: "init_a1", Path: "/"})
		http.Redirect(w, r, srv.URL+"/oauth2.0/show?which=Login&response_type=code&client_id=101413526&redirect_uri="+srv.URL+"/oauth/qq_callback&state=state123&scope=get_user_info", http.StatusFound)
	})
	mux.HandleFunc("/oauth2.0/show", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<input name="api_choose" value="1010" checked />`))
	})
	mux.HandleFunc("/cgi-bin/xlogin", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "pt_login_sig", Value: "sig_xyz", Path: "/"})
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/ptqrshow", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "qrsig", Value: "qrsig_abc", Path: "/"})
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	})
	mux.HandleFunc("/ptqrlogin", func(w http.ResponseWriter, r *http.Request) {
		step := pollStep.Add(1)
		switch step {
		case 1:
			_, _ = w.Write([]byte(`ptuiCB('66','0','','0','二维码未失效。','')`))
		case 2:
			_, _ = w.Write([]byte(`ptuiCB('67','0','','0','二维码认证中。','')`))
		default:
			_, _ = fmt.Fprintf(w, `ptuiCB('0','0','%s/check_sig?ok=1','0','登录成功！','测试QQ')`, srv.URL)
		}
	})
	mux.HandleFunc("/check_sig", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "p_skey", Value: "mock_pskey_999", Path: "/"})
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/oauth2.0/authorize", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST authorize, got %s", r.Method)
		}
		_ = r.ParseForm()
		if r.FormValue("client_id") != "101413526" || r.FormValue("openapi") != "1010" || r.FormValue("state") != "state123" {
			t.Errorf("unexpected authorize form: %v", r.Form)
		}
		http.Redirect(w, r, srv.URL+"/oauth/qq_callback?code=authcode999&state=state123", http.StatusFound)
	})
	mux.HandleFunc("/oauth/qq_callback", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A1", Value: "final_a1_val", Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "A2", Value: "final_a2_val", Path: "/"})
		_, _ = w.Write([]byte("<html>login ok</html>"))
	})

	srv = httptest.NewServer(mux)
	defer srv.Close()

	mgr := NewXindongQQLoginManager()
	mgr.xdQQLoginURL = srv.URL + "/oauth/qq_login"
	mgr.qqXLoginURL = srv.URL + "/cgi-bin/xlogin"
	mgr.qqQRShowURL = srv.URL + "/ptqrshow"
	mgr.qqQRLoginURL = srv.URL + "/ptqrlogin"
	mgr.qqAuthURL = srv.URL + "/oauth2.0/authorize"
	mgr.xdCookieHost = srv.URL + "/"
	mgr.transport = srv.Client().Transport

	ctx := context.Background()
	ch, err := mgr.StartQR(ctx)
	if err != nil {
		t.Fatalf("StartQR failed: %v", err)
	}
	if ch.SessionID == "" || !strings.HasPrefix(ch.QRImageDataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected QR challenge: %+v", ch)
	}

	r1, err := mgr.PollQR(ctx, ch.SessionID)
	if err != nil || r1.Status != "waiting" {
		t.Fatalf("poll #1 expected waiting, got %+v err=%v", r1, err)
	}
	r2, err := mgr.PollQR(ctx, ch.SessionID)
	if err != nil || r2.Status != "scanned" {
		t.Fatalf("poll #2 expected scanned, got %+v err=%v", r2, err)
	}
	r3, err := mgr.PollQR(ctx, ch.SessionID)
	if err != nil || r3.Status != "authorized" {
		t.Fatalf("poll #3 expected authorized, got %+v err=%v", r3, err)
	}
	if r3.QQNickname != "测试QQ" {
		t.Fatalf("expected nickname 测试QQ, got %q", r3.QQNickname)
	}
	if r3.Cookie != "A1=final_a1_val; A2=final_a2_val" {
		t.Fatalf("unexpected extracted cookie: %q", r3.Cookie)
	}
}
