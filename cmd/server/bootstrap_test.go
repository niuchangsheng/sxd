package main

import "testing"

// TestApplyCanaryPolicy 验证灰度玩法只允许在 canary 角色上运行。
func TestApplyCanaryPolicy(t *testing.T) {
	enabled := map[string]bool{
		"new_routine": true,
		"stable":      true,
	}
	applyCanaryPolicy(enabled, []string{"new_routine"}, false)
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
	applyCanaryPolicy(canaryEnabled, []string{"new_routine"}, true)
	if !canaryEnabled["new_routine"] {
		t.Fatal("灰度角色应继续运行灰度玩法")
	}

	// 未配置灰度清单时不做任何限制。
	unrestricted := map[string]bool{"new_routine": true}
	applyCanaryPolicy(unrestricted, nil, false)
	if !unrestricted["new_routine"] {
		t.Fatal("canary_routines 为空时不应关闭任何玩法")
	}
}
