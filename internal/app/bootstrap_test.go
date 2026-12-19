package app

import "testing"

func TestApplyCanaryPolicy(t *testing.T) {
	enabled := map[string]bool{
		"new_routine": true,
		"stable":      true,
	}
	ApplyCanaryPolicy(enabled, []string{"new_routine"}, false)
	if enabled["new_routine"] {
		t.Fatal("非灰度角色不应运行 canary_routines 中的玩法")
	}
	if !enabled["stable"] {
		t.Fatal("非灰度玩法不应受影响")
	}

	canaryEnabled := map[string]bool{
		"new_routine": true,
		"stable":      true,
	}
	ApplyCanaryPolicy(canaryEnabled, []string{"new_routine"}, true)
	if !canaryEnabled["new_routine"] {
		t.Fatal("灰度角色应继续运行灰度玩法")
	}

	unrestricted := map[string]bool{"new_routine": true}
	ApplyCanaryPolicy(unrestricted, nil, false)
	if !unrestricted["new_routine"] {
		t.Fatal("canary_routines 为空时不应关闭任何玩法")
	}
}
