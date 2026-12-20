package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"sxd-pie-ng/internal/config"
)

type qrNodeEntry struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	Token string `json:"token"`
}

type qrNodeBundle struct {
	Type  string        `json:"t"`
	Ver   int           `json:"v"`
	Nodes []qrNodeEntry `json:"nodes"`
}

func buildSingleNodeURI(n qrNodeEntry) string {
	q := url.Values{}
	q.Set("v", "1")
	q.Set("label", n.Label)
	q.Set("url", n.URL)
	if n.Token != "" {
		q.Set("token", n.Token)
	}
	return "sxd://node?" + q.Encode()
}

func buildBundleJSON(nodes []qrNodeEntry) (string, error) {
	b, err := json.Marshal(qrNodeBundle{
		Type:  "sxd-nodes",
		Ver:   1,
		Nodes: nodes,
	})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

var unsafeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func safeFileStem(name string) string {
	stem := unsafeFilenameRe.ReplaceAllString(strings.TrimSpace(name), "-")
	stem = strings.Trim(stem, "-.")
	if stem == "" {
		return "node"
	}
	return stem
}

type generatedQR struct {
	Title    string
	Subtitle string
	Filename string
	PNG      []byte
	ASCII    string
}

func generateArtifacts(host, scheme, outDir string, cfgPaths []string) ([]generatedQR, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, fmt.Errorf("必须指定 --host（如公网 IP 或 Tailscale 地址）")
	}
	scheme = strings.TrimSpace(scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("--scheme 仅支持 http 或 https")
	}
	if len(cfgPaths) == 0 {
		return nil, fmt.Errorf("请至少传入一个节点 YAML 配置文件路径")
	}

	nodes := make([]qrNodeEntry, 0, len(cfgPaths))
	for _, p := range cfgPaths {
		cfg, err := config.Load(p)
		if err != nil {
			return nil, fmt.Errorf("读取配置 %s 失败: %w", p, err)
		}
		port := cfg.Server.Port
		if port <= 0 {
			port = 8080
		}
		label := strings.TrimSpace(cfg.Server.NodeName)
		if label == "" {
			label = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		}
		nodes = append(nodes, qrNodeEntry{
			Label: label,
			URL:   fmt.Sprintf("%s://%s:%d", scheme, host, port),
			Token: strings.TrimSpace(cfg.Server.APIToken),
		})
	}

	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建输出目录失败: %w", err)
	}
	_ = os.Chmod(outDir, 0o700)

	var items []generatedQR
	for _, n := range nodes {
		payload := buildSingleNodeURI(n)
		qr, err := qrcode.New(payload, qrcode.Medium)
		if err != nil {
			return nil, fmt.Errorf("生成 %s 二维码失败: %w", n.Label, err)
		}
		pngBytes, err := qr.PNG(512)
		if err != nil {
			return nil, fmt.Errorf("编码 %s PNG 失败: %w", n.Label, err)
		}
		fname := safeFileStem(n.Label) + ".png"
		if err := os.WriteFile(filepath.Join(outDir, fname), pngBytes, 0o600); err != nil {
			return nil, err
		}
		items = append(items, generatedQR{
			Title:    n.Label,
			Subtitle: n.URL,
			Filename: fname,
			PNG:      pngBytes,
			ASCII:    qr.ToSmallString(false),
		})
	}

	if len(nodes) > 1 {
		bundlePayload, err := buildBundleJSON(nodes)
		if err != nil {
			return nil, err
		}
		qr, err := qrcode.New(bundlePayload, qrcode.Medium)
		if err != nil {
			return nil, fmt.Errorf("生成合并二维码失败: %w", err)
		}
		pngBytes, err := qr.PNG(640)
		if err != nil {
			return nil, fmt.Errorf("编码合并 PNG 失败: %w", err)
		}
		fname := "all-nodes.png"
		if err := os.WriteFile(filepath.Join(outDir, fname), pngBytes, 0o600); err != nil {
			return nil, err
		}
		names := make([]string, 0, len(nodes))
		for _, n := range nodes {
			names = append(names, n.Label)
		}
		items = append([]generatedQR{{
			Title:    fmt.Sprintf("全部节点合并码（扫一次导入 %d 个节点）", len(nodes)),
			Subtitle: strings.Join(names, " + "),
			Filename: fname,
			PNG:      pngBytes,
			ASCII:    qr.ToSmallString(false),
		}}, items...)
	}

	var txt strings.Builder
	txt.WriteString("=========================================================\n")
	txt.WriteString(" 神仙道助手 · 手机扫码添加节点二维码（内含访问令牌，请勿外泄）\n")
	txt.WriteString(" 用法：打开 Android 端「节点与设置 → 扫码添加节点」直接扫描下方二维码\n")
	txt.WriteString("=========================================================\n\n")
	for _, it := range items {
		txt.WriteString(fmt.Sprintf("【%s】 %s  (%s)\n", it.Title, it.Subtitle, it.Filename))
		txt.WriteString(it.ASCII)
		txt.WriteString("\n")
	}
	if err := os.WriteFile(filepath.Join(outDir, "nodes-qr.txt"), []byte(txt.String()), 0o600); err != nil {
		return nil, err
	}

	var h strings.Builder
	h.WriteString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>神仙道助手 · 节点扫码导入</title><style>body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#f5f6f8;color:#111827;margin:0;padding:24px}.wrap{max-width:960px;margin:0 auto}h1{font-size:20px;margin:0 0 8px}.note{font-size:13px;color:#4b5563;margin:0 0 20px}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:16px}.card{background:#fff;border:1px solid #e5e7eb;border-radius:14px;padding:18px;text-align:center;box-shadow:0 1px 2px rgba(0,0,0,.04)}.card h2{font-size:15px;margin:0 0 4px}.card .sub{font-size:12px;color:#6b7280;font-family:ui-monospace,monospace;margin-bottom:12px;word-break:break-all}.card img{width:260px;height:260px;max-width:100%;image-rendering:pixelated;border:1px solid #f3f4f6;border-radius:8px}.card .file{margin-top:8px;font-size:11px;color:#9ca3af;font-family:ui-monospace,monospace}</style></head><body><div class="wrap"><h1>神仙道助手 · 手机扫码添加节点</h1><p class="note">打开 Android 客户端「节点与设置 → 扫码添加节点」（或从相册识别对应 PNG）即可自动配置节点地址与 Bearer Token。二维码包含访问令牌，请勿发给他人。</p><div class="grid">`)
	for _, it := range items {
		b64 := base64.StdEncoding.EncodeToString(it.PNG)
		h.WriteString(fmt.Sprintf(
			`<div class="card"><h2>%s</h2><div class="sub">%s</div><img src="data:image/png;base64,%s" alt="%s"><div class="file">%s</div></div>`,
			html.EscapeString(it.Title),
			html.EscapeString(it.Subtitle),
			b64,
			html.EscapeString(it.Title),
			html.EscapeString(it.Filename),
		))
	}
	h.WriteString(`</div></div></body></html>`)
	if err := os.WriteFile(filepath.Join(outDir, "nodes-qr.html"), []byte(h.String()), 0o600); err != nil {
		return nil, err
	}

	return items, nil
}

func main() {
	host := flag.String("host", "", "对外可访问的节点主机或公网/Tailscale IP（如 47.114.34.49）")
	scheme := flag.String("scheme", "http", "访问协议 (http 或 https)")
	outDir := flag.String("out", "data/node-qr", "二维码输出目录（权限 0700）")
	flag.Parse()

	items, err := generateArtifacts(*host, *scheme, *outDir, flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "nodeqr: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("已在 %s 生成 %d 张节点二维码（权限 0600，未打印明文 Token）：\n", *outDir, len(items))
	for _, it := range items {
		fmt.Printf("  - %-24s | %s (%s, %d bytes)\n", it.Filename, it.Title, it.Subtitle, len(it.PNG))
	}
	fmt.Printf("  - %-24s | 终端扫码文本（可直接 cat 查看）\n", "nodes-qr.txt")
	fmt.Printf("  - %-24s | 浏览器扫码合集页面\n", "nodes-qr.html")
}
