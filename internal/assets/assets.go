// Package assets 负责将内嵌静态游戏数据与题库资产按 SHA-256 校验安全释放至本地目录。
package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	gamedata "sxd-pie-ng/data"
)

const manifestFileName = ".sxd-assets-manifest.json"

type assetEntry struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type assetManifest struct {
	Files map[string]assetEntry `json:"files"`
}

// EnsureExtracted 确保所有内嵌静态资产均已释放至 dataDir 且与当前二进制版本一致。
// 若目标目录已存在同版本且文件大小匹配的资产，则零写入快速返回。
func EnsureExtracted(dataDir string) error {
	if dataDir == "" {
		return fmt.Errorf("assets: dataDir is empty")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("assets: create dataDir %s: %w", dataDir, err)
	}

	existing := loadManifest(filepath.Join(dataDir, manifestFileName))
	next := assetManifest{Files: make(map[string]assetEntry, len(gamedata.AssetNames))}
	dirty := false

	for _, name := range gamedata.AssetNames {
		raw, err := fs.ReadFile(gamedata.FS, name)
		if err != nil {
			return fmt.Errorf("assets: read embedded %s: %w", name, err)
		}
		sum := sha256.Sum256(raw)
		sumHex := hex.EncodeToString(sum[:])
		entry := assetEntry{SHA256: sumHex, Size: int64(len(raw))}
		next.Files[name] = entry

		dst := filepath.Join(dataDir, name)
		if prev, ok := existing.Files[name]; ok && prev == entry {
			if fi, statErr := os.Stat(dst); statErr == nil && fi.Size() == entry.Size {
				continue
			}
		}

		// 若磁盘上已存在完全同内容的只读资产（例如开发仓库 data/），跳过覆写。
		if onDisk, rErr := os.ReadFile(dst); rErr == nil && int64(len(onDisk)) == entry.Size {
			diskSum := sha256.Sum256(onDisk)
			if hex.EncodeToString(diskSum[:]) == sumHex {
				dirty = true
				continue
			}
		}

		if err := writeAtomic(dst, raw); err != nil {
			return fmt.Errorf("assets: extract %s: %w", name, err)
		}
		dirty = true
	}

	if dirty || len(existing.Files) != len(next.Files) {
		if b, err := json.MarshalIndent(next, "", "  "); err == nil {
			_ = writeAtomic(filepath.Join(dataDir, manifestFileName), b)
		}
	}
	return nil
}

func loadManifest(path string) assetManifest {
	b, err := os.ReadFile(path)
	if err != nil {
		return assetManifest{}
	}
	var m assetManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return assetManifest{}
	}
	return m
}

func writeAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".sxd-asset-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
