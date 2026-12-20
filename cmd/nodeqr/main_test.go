package main

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateArtifacts(t *testing.T) {
	tmp := t.TempDir()
	cfg1 := filepath.Join(tmp, "n1.yaml")
	cfg2 := filepath.Join(tmp, "n2.yaml")

	if err := os.WriteFile(cfg1, []byte("server:\n  node_name: dev-a\n  port: 8080\n  api_token: tok-alpha-123\naccounts: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg2, []byte("server:\n  node_name: dev-b\n  port: 8081\n  api_token: tok-beta-456\naccounts: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	items, err := generateArtifacts("47.114.34.49", "http", outDir, []string{cfg1, cfg2})
	if err != nil {
		t.Fatalf("generateArtifacts failed: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 qr items (bundle + 2 nodes), got %d", len(items))
	}
	for _, fn := range []string{"all-nodes.png", "dev-a.png", "dev-b.png", "nodes-qr.txt", "nodes-qr.html"} {
		full := filepath.Join(outDir, fn)
		info, err := os.Stat(full)
		if err != nil {
			t.Fatalf("missing output %s: %v", fn, err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("expected 0600 perms for %s, got %o", fn, info.Mode().Perm())
		}
		if strings.HasSuffix(fn, ".png") {
			b, _ := os.ReadFile(full)
			if !bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G'}) {
				t.Fatalf("%s is not a valid PNG", fn)
			}
		}
	}

	uri := buildSingleNodeURI(qrNodeEntry{Label: "dev-a", URL: "http://47.114.34.49:8080", Token: "tok-alpha-123"})
	u, err := url.Parse(strings.Replace(uri, "sxd://", "https://", 1))
	if err != nil || u.Query().Get("url") != "http://47.114.34.49:8080" || u.Query().Get("token") != "tok-alpha-123" {
		t.Fatalf("unexpected uri: %s", uri)
	}
	rawBundle, err := buildBundleJSON([]qrNodeEntry{
		{Label: "dev-a", URL: "http://47.114.34.49:8080", Token: "t1"},
		{Label: "dev-b", URL: "http://47.114.34.49:8081", Token: "t2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed qrNodeBundle
	if err := json.Unmarshal([]byte(rawBundle), &parsed); err != nil || parsed.Type != "sxd-nodes" || len(parsed.Nodes) != 2 {
		t.Fatalf("unexpected bundle: %s", rawBundle)
	}
}
