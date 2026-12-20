package routines

import (
	"path/filepath"
	"sort"
	"testing"

	"sxd-pie-ng/internal/config"
)

// TestConfigExampleRoutinesSync 确保 configs/config.example.yaml 中的 scheduler.routines
// 与 registry.go 已注册的全部玩法保持严格一致（不漏写新玩法、不残留废弃键、默认值一致）。
func TestConfigExampleRoutinesSync(t *testing.T) {
	cfgPath := filepath.Join("..", "..", "configs", "config.example.yaml")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("加载 %s 失败: %v", cfgPath, err)
	}

	defs := GetAllDefinitions()
	defByID := make(map[string]RoutineDefinition, len(defs))
	for _, d := range defs {
		defByID[d.ID] = d
	}

	var missing []string
	var mismatch []string
	for _, d := range defs {
		v, ok := cfg.Scheduler.Routines[d.ID]
		if !ok {
			missing = append(missing, d.ID)
			continue
		}
		if v != d.DefaultOn {
			mismatch = append(mismatch, d.ID)
		}
	}

	var unknown []string
	for k := range cfg.Scheduler.Routines {
		if _, ok := defByID[k]; !ok {
			unknown = append(unknown, k)
		}
	}

	sort.Strings(missing)
	sort.Strings(unknown)
	sort.Strings(mismatch)

	if len(missing) > 0 {
		t.Errorf("configs/config.example.yaml 漏写了 %d 个已注册玩法: %v", len(missing), missing)
	}
	if len(unknown) > 0 {
		t.Errorf("configs/config.example.yaml 包含 %d 个已废弃/未注册玩法键: %v", len(unknown), unknown)
	}
	if len(mismatch) > 0 {
		t.Errorf("configs/config.example.yaml 中以下玩法开关与 registry.go DefaultOn 不一致: %v", mismatch)
	}
}
