package assets

import (
	"os"
	"path/filepath"
	"testing"

	gamedata "sxd-pie-ng/data"
)

func TestEnsureExtractedIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureExtracted(dir); err != nil {
		t.Fatalf("first EnsureExtracted: %v", err)
	}
	for _, name := range gamedata.AssetNames {
		fi, err := os.Stat(filepath.Join(dir, name))
		if err != nil || fi.Size() == 0 {
			t.Fatalf("expected extracted file %s, err=%v", name, err)
		}
	}

	// 记录 mtime，二次调用不应重写已存在的相同文件。
	dbPath := filepath.Join(dir, "gamedata.db")
	before, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat db: %v", err)
	}
	if err := EnsureExtracted(dir); err != nil {
		t.Fatalf("second EnsureExtracted: %v", err)
	}
	after, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat db after: %v", err)
	}
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("expected idempotent skip, mtime changed %v -> %v", before.ModTime(), after.ModTime())
	}
}
