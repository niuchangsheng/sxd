package web

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// IsLoopbackHost 报告监听主机是否为本机回环地址。
// 非回环地址（例如 Tailscale IP、0.0.0.0 或局域网 IP）必须配置 APIToken 才允许启动。
func IsLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "" || h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func (s *Server) validateBindSecurity() error {
	if !IsLoopbackHost(s.host) && strings.TrimSpace(s.apiToken) == "" {
		return fmt.Errorf("web: refusing to bind non-loopback host %q without server.api_token (or SXD_API_TOKEN)", s.host)
	}
	return nil
}

func (s *Server) checkToken(r *http.Request) bool {
	s.mu.RLock()
	token := s.apiToken
	s.mu.RUnlock()
	if token == "" {
		return true
	}

	var presented string
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			presented = strings.TrimSpace(auth[7:])
		}
	}
	if presented == "" {
		presented = strings.TrimSpace(r.Header.Get("X-Auth-Token"))
	}
	if presented == "" {
		presented = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if len(presented) != len(token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), []byte(token)) == 1
}

func (s *Server) isOriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	s.mu.RLock()
	allowed := s.allowedOrigins
	s.mu.RUnlock()

	if len(allowed) == 0 {
		// 个人多节点场景：允许本地桌面壳 (wails://)、Android WebView 与本机浏览器跨域访问。
		return true
	}
	for _, item := range allowed {
		if item == "*" || strings.EqualFold(item, origin) {
			return true
		}
	}
	return false
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.isOriginAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Auth-Token, If-None-Match")
			w.Header().Set("Access-Control-Expose-Headers", "ETag")
			w.Header().Set("Access-Control-Max-Age", "86400")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		// 仅对 API 路径强制 Bearer Token 校验，静态页面 `/` 允许访问以便用户输入 Token。
		if strings.HasPrefix(r.URL.Path, "/api/") && !s.checkToken(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "unauthorized: valid Bearer token required",
			})
			return
		}

		// 对非 SSE 响应按需开启 gzip 压缩（>= 512B 才压缩，避免大体积 JSON 反复消耗移动/Wi-Fi 电量）
		if r.URL.Path != "/api/v1/events" && clientAcceptsGzip(r) {
			gzw := &gzipResponseWriter{ResponseWriter: w}
			defer gzw.Close()
			next.ServeHTTP(gzw, r)
			return
		}

		next.ServeHTTP(w, r)
	})
}
