package app

import (
	"os"
	"path/filepath"
	"testing"

	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/routines"
	"sxd-pie-ng/internal/scheduler"
	"sxd-pie-ng/internal/web"
)

func newTestRoleScheduler(t *testing.T, roleID string) *scheduler.RoleScheduler {
	t.Helper()
	return scheduler.NewRoleScheduler(roleID, nil, scheduler.NewJitter(scheduler.JitterConfig{}))
}

func TestRoutineManager_PerRoleToggleIsolation(t *testing.T) {
	factory := routines.NewRegistryFactory(nil, nil)
	s0 := newTestRoleScheduler(t, "s0-遁一")
	s1 := newTestRoleScheduler(t, "s1-小号")

	enabled0 := map[string]bool{"treasure_house": true, "arena": false}
	enabled1 := map[string]bool{"treasure_house": false, "arena": false}
	factory.RegisterAll(s0, enabled0)
	factory.RegisterAll(s1, enabled1)

	rm := NewRoutineManager(map[string]bool{"treasure_house": true})
	rm.RegisterRole("s0-遁一", "s0", s0, enabled0, factory)
	rm.RegisterRole("s1-小号", "s1", s1, enabled1, factory)

	agg := findRoutine(t, rm.ListRoutines(""), "treasure_house")
	if !agg.Enabled {
		t.Error("expected aggregate treasure_house enabled because s0 has it on")
	}
	if len(agg.Roles) != 2 {
		t.Fatalf("expected 2 role details, got %d", len(agg.Roles))
	}

	if err := rm.ToggleRoutine("s1-小号", "treasure_house", true); err != nil {
		t.Fatalf("toggle s1 failed: %v", err)
	}
	agg = findRoutine(t, rm.ListRoutines(""), "treasure_house")
	for _, r := range agg.Roles {
		if !r.Enabled {
			t.Errorf("expected role %s enabled after toggling s1", r.RoleID)
		}
	}

	if err := rm.ToggleRoutine("", "arena", true); err != nil {
		t.Fatalf("global toggle failed: %v", err)
	}
	for _, roleID := range []string{"s0-遁一", "s1-小号"} {
		arena := findRoutine(t, rm.ListRoutines(roleID), "arena")
		if !arena.Enabled {
			t.Errorf("expected arena enabled for %s after global toggle", roleID)
		}
	}
}

func TestRoutineManager_RoleQueryAndUnknownRole(t *testing.T) {
	factory := routines.NewRegistryFactory(nil, nil)
	s0 := newTestRoleScheduler(t, "s0-遁一")
	rm := NewRoutineManager(nil)
	rm.RegisterRole("s0-遁一", "s0", s0, map[string]bool{"herb_garden": true}, factory)

	list := rm.ListRoutines("s0-遁一")
	herb := findRoutine(t, list, "herb_garden")
	if !herb.Enabled {
		t.Error("expected herb_garden enabled for s0")
	}
	if len(herb.Roles) != 0 {
		t.Error("role-specific query should not include aggregate Roles detail")
	}
	if got := rm.ListRoutines("missing-role"); len(got) != 0 {
		t.Errorf("expected empty list for unknown role, got %d entries", len(got))
	}
	if err := rm.ToggleRoutine("missing-role", "herb_garden", true); err == nil {
		t.Error("expected error when toggling unknown role")
	}
}

func TestRoutineManager_EnableRegistersRoutineAtRuntime(t *testing.T) {
	factory := routines.NewRegistryFactory(nil, nil)
	sched := newTestRoleScheduler(t, "s0-遁一")
	enabled := map[string]bool{"herb_garden": true, "arena": false}
	factory.RegisterAll(sched, enabled)

	rm := NewRoutineManager(enabled)
	rm.RegisterRole("s0-遁一", "s0", sched, enabled, factory)

	if _, _, _, found := sched.GetRoutineState("arena"); found {
		t.Fatal("arena should not be registered while disabled at startup")
	}
	if err := rm.ToggleRoutine("s0-遁一", "arena", true); err != nil {
		t.Fatalf("toggle arena failed: %v", err)
	}
	if _, _, _, found := sched.GetRoutineState("arena"); !found {
		t.Fatal("expected arena to be registered dynamically after enabling")
	}
}

func TestRoutineManager_TriggerAndPersist(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "test.yaml")
	yamlContent := `
server:
  host: "127.0.0.1"
  port: 8080
accounts:
  - platform: "xindong"
    username: "u1"
    roles:
      - server_id: "s0"
        role_name: "大号"
scheduler:
  routines:
    herb_garden: true
    arena: false
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}

	factory := routines.NewRegistryFactory(nil, nil)
	sched := newTestRoleScheduler(t, "s0-大号")
	enabled := map[string]bool{"herb_garden": true, "arena": false}
	factory.RegisterAll(sched, enabled)

	rm := NewRoutineManager(enabled)
	rm.SetConfigPath(cfgPath)
	rm.RegisterRole("s0-大号", "s0", sched, enabled, factory)

	// 启用玩法触发成功
	if err := rm.TriggerRoutine("s0-大号", "herb_garden"); err != nil {
		t.Fatalf("TriggerRoutine(herb_garden) failed: %v", err)
	}
	// 未启用玩法触发返回明确错误
	if err := rm.TriggerRoutine("s0-大号", "arena"); err == nil {
		t.Fatal("expected error triggering disabled routine arena")
	}

	// 持久化开启 arena 写入 server_overrides.s0.routines.arena
	if err := rm.ToggleRoutineWithPersist("s0-大号", "arena", true, true); err != nil {
		t.Fatalf("ToggleRoutineWithPersist failed: %v", err)
	}
	reloaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("reload config failed: %v", err)
	}
	eff, err := reloaded.EffectiveScheduler("s0")
	if err != nil {
		t.Fatalf("EffectiveScheduler failed: %v", err)
	}
	if !eff.Routines["arena"] {
		t.Fatalf("expected persisted s0 arena=true, got false")
	}
}

func TestRoutineManager_ApplyPresetPerRole(t *testing.T) {
	factory := routines.NewRegistryFactory(nil, nil)
	s0 := newTestRoleScheduler(t, "s0-遁一")
	s1 := newTestRoleScheduler(t, "s1-小号")
	rm := NewRoutineManager(nil)
	rm.RegisterRole("s0-遁一", "s0", s0, map[string]bool{"arena": false}, factory)
	rm.RegisterRole("s1-小号", "s1", s1, map[string]bool{"arena": false}, factory)

	if err := rm.ApplyPreset("s0-遁一", "all"); err != nil {
		t.Fatalf("apply preset s0 failed: %v", err)
	}
	if !findRoutine(t, rm.ListRoutines("s0-遁一"), "arena").Enabled {
		t.Error("expected all routines enabled for s0")
	}
	if findRoutine(t, rm.ListRoutines("s1-小号"), "arena").Enabled {
		t.Error("expected s1 untouched by role-specific preset")
	}

	if err := rm.ApplyPreset("", "none"); err != nil {
		t.Fatalf("apply global preset failed: %v", err)
	}
	if findRoutine(t, rm.ListRoutines("s0-遁一"), "arena").Enabled {
		t.Error("expected arena disabled after global none preset")
	}
	if err := rm.ApplyPreset("", "bogus"); err == nil {
		t.Error("expected error for unknown preset")
	}
}

func findRoutine(t *testing.T, list []web.RoutineStatus, id string) web.RoutineStatus {
	t.Helper()
	for _, r := range list {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("routine %q not found in list", id)
	return web.RoutineStatus{}
}
