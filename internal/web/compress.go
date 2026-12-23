package web

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"strings"
	"sync"
)

const gzipMinBytes = 512

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

type gzipResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
	decided     bool
	useGzip     bool
	buf         []byte
	gz          *gzip.Writer
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.statusCode = code
	g.wroteHeader = true
	if code == http.StatusNoContent || code == http.StatusNotModified || (code >= 100 && code < 200) {
		g.decided = true
		g.useGzip = false
		g.ResponseWriter.WriteHeader(code)
	}
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.wroteHeader {
		g.statusCode = http.StatusOK
		g.wroteHeader = true
	}
	if !g.decided {
		g.buf = append(g.buf, p...)
		if len(g.buf) < gzipMinBytes {
			return len(p), nil
		}
		if err := g.decide(true); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	if g.useGzip {
		return g.gz.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	if !g.decided {
		_ = g.decide(false)
	}
	if g.useGzip && g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) decide(allowGzip bool) error {
	if g.decided {
		return nil
	}
	g.decided = true

	hdr := g.Header()
	ct := hdr.Get("Content-Type")
	if ct == "" && len(g.buf) > 0 {
		ct = http.DetectContentType(g.buf)
		hdr.Set("Content-Type", ct)
	}
	shouldGzip := allowGzip &&
		len(g.buf) >= gzipMinBytes &&
		hdr.Get("Content-Encoding") == "" &&
		isCompressibleContentType(ct)

	if shouldGzip {
		g.useGzip = true
		hdr.Del("Content-Length")
		hdr.Set("Content-Encoding", "gzip")
		hdr.Add("Vary", "Accept-Encoding")
		g.ResponseWriter.WriteHeader(g.statusCode)
		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(g.ResponseWriter)
		g.gz = gz
		if len(g.buf) > 0 {
			_, err := gz.Write(g.buf)
			g.buf = nil
			return err
		}
		return nil
	}

	g.useGzip = false
	g.ResponseWriter.WriteHeader(g.statusCode)
	if len(g.buf) > 0 {
		_, err := g.ResponseWriter.Write(g.buf)
		g.buf = nil
		return err
	}
	return nil
}

func (g *gzipResponseWriter) Close() {
	if !g.decided {
		if g.wroteHeader || len(g.buf) > 0 {
			if g.statusCode == 0 {
				g.statusCode = http.StatusOK
			}
			_ = g.decide(len(g.buf) >= gzipMinBytes)
		}
	}
	if g.gz != nil {
		_ = g.gz.Close()
		g.gz.Reset(io.Discard)
		gzipWriterPool.Put(g.gz)
		g.gz = nil
	}
}

func isCompressibleContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if strings.HasPrefix(ct, "text/event-stream") {
		return false
	}
	return strings.HasPrefix(ct, "application/json") ||
		strings.HasPrefix(ct, "text/") ||
		strings.HasPrefix(ct, "application/javascript") ||
		strings.HasPrefix(ct, "image/svg+xml")
}

func clientAcceptsGzip(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip")
}

// writeJSONWithETag 序列化 JSON 并计算弱 ETag；若客户端 If-None-Match 命中则直接返回 304 Not Modified（0 字节响应体），
// 显著降低前台轮询期间的无线电流量、JSON 解析与前端 DOM 重排能耗。
func writeJSONWithETag(w http.ResponseWriter, r *http.Request, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "encode json failed"})
		return
	}

	h := fnv.New64a()
	_, _ = h.Write(raw)
	etag := fmt.Sprintf(`W/"%x-%x"`, h.Sum64(), len(raw))

	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")

	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func etagMatches(ifNoneMatch, currentETag string) bool {
	ifNoneMatch = strings.TrimSpace(ifNoneMatch)
	if ifNoneMatch == "" {
		return false
	}
	if ifNoneMatch == "*" {
		return true
	}
	norm := func(s string) string {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
			s = strings.TrimSpace(s[2:])
		}
		return s
	}
	target := norm(currentETag)
	for _, part := range strings.Split(ifNoneMatch, ",") {
		if norm(part) == target {
			return true
		}
	}
	return false
}
