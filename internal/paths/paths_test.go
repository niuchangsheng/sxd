package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobalPathsDefaultAndOverride(t *testing.T) {
	t.Cleanup(ResetGlobal)

	def := Global()
	if def.DataDir != "data" || def.RuntimeDir != filepath.Join("data", "runtime") || def.ConfigDir != "configs" || def.LogDir != "logs" {
		t.Fatalf("unexpected default paths: %+v", def)
	}

	tmp := t.TempDir()
	p, err := UserAppPaths("sxd-helper", tmp)
	if err != nil {
		t.Fatalf("UserAppPaths: %v", err)
	}
	SetGlobal(p)

	if got := DataFile("gamedata.db"); got != filepath.Join(tmp, "data", "gamedata.db") {
		t.Fatalf("DataFile = %q", got)
	}
	if got := RuntimeFile("jieyuan_skip_state.json"); got != filepath.Join(tmp, "runtime", "jieyuan_skip_state.json") {
		t.Fatalf("RuntimeFile = %q", got)
	}
	if got := LogDir(); got != filepath.Join(tmp, "logs") {
		t.Fatalf("LogDir = %q", got)
	}

	if err := Global().EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	for _, d := range []string{p.DataDir, p.RuntimeDir, p.ConfigDir, p.LogDir} {
		fi, err := os.Stat(d)
		if err != nil || !fi.IsDir() {
			t.Fatalf("expected dir %q to exist, err=%v", d, err)
		}
	}
}
