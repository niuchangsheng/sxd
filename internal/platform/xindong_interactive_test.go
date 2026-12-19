package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestXindongLoginManager_CaptchaAndSubmitSuccess(t *testing.T) {
	var seenIdent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/captcha/") {
			seenIdent = strings.TrimPrefix(r.URL.Path, "/captcha/")
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("fake-jpeg-bytes"))
			return
		}
		if r.URL.Path == "/loginService" {
			q := r.URL.Query()
			if q.Get("captcha_identifier") != seenIdent || q.Get("captcha") != "ABCD" {
				_, _ = w.Write([]byte(`jQuery({"user":-1,"message":"验证码错误"})`))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "A1", Value: "token-a1", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "A2", Value: "token-a2", Path: "/"})
			_, _ = w.Write([]byte(`jQuery({"id":12345,"username":"demo"})`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	mgr := NewXindongLoginManager()
	mgr.captchaBaseURL = srv.URL + "/captcha/"
	mgr.loginSvcURL = srv.URL + "/loginService"
	mgr.transport = srv.Client().Transport

	sid, ct, img, err := mgr.StartCaptcha(context.Background())
	if err != nil {
		t.Fatalf("StartCaptcha failed: %v", err)
	}
	if sid == "" || ct != "image/jpeg" || string(img) != "fake-jpeg-bytes" {
		t.Fatalf("unexpected captcha response: sid=%q ct=%q len=%d", sid, ct, len(img))
	}

	cookie, err := mgr.SubmitLogin(context.Background(), sid, "demo", "secret", "ABCD")
	if err != nil {
		t.Fatalf("SubmitLogin failed: %v", err)
	}
	if !strings.Contains(cookie, "A1=token-a1") || !strings.Contains(cookie, "A2=token-a2") {
		t.Fatalf("expected A1 and A2 cookies, got %q", cookie)
	}

	// 会话消费后不可重放
	if _, err := mgr.SubmitLogin(context.Background(), sid, "demo", "secret", "ABCD"); err == nil {
		t.Fatal("expected consumed login session to be rejected")
	}
}
