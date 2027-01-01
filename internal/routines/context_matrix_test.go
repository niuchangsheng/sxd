package routines

import (
	"context"
	"fmt"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/routines/kit"
)

// crossSessionRoutines 合法地通过 OpenCrossServerSession 申请一次 96/0 控制面
// 凭据；它们的预算断言单独处理，不参与主服业务例程的 0 控制面调用约束。
var crossSessionRoutines = map[string]bool{
	"training_room":       true,
	"celestial_arena":     true,
	"pilgrimage":          true,
	"crystal_mine":        true,
	"cross_server_ladder": true,
	"abyss_clash":         true,
	"marry_home":          true,
	"st_union_incense":    true,
	"st_union_god":        true,
	"st_union_war":        true,
	"cross_server_war":    true,
	"shanhai_relic":       true,
	"st_ruins":            true,
	"st_pet_all_star":     true,
}

// TestRoutineContextBudgetMatrix 在带「上下文预算」模型的 Mock 服务端上逐个
// 执行例程，确保主服业务例程不会：
//   - 私自申请 96/0 控制面调用（依赖 step 1 的能力隔离）；
//   - 在一次执行中跨模块切换过多（依赖调度上下文分组/单模块流量）。
//
// 该测试是「坏实现影响存量业务」的 CI 闸门：新增功能如果引入控制面请求或
// 大量跨模块切换，会在这里暴露，而不是线上污染共享会话。
//
// 泛化 Mock 无法覆盖全部业务回包，例程自身报错不作为失败；只统计预算消耗。
func TestRoutineContextBudgetMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("context budget matrix 在 -short 模式跳过")
	}
	factory := NewRegistryFactory(nil, nil)
	const maxSwitches = 15

	var results []routineBudgetResult
	var violations []string

	for _, def := range GetAllDefinitions() {
		def := def
		res := executeRoutineBudget(t, factory, def.ID, maxSwitches)
		results = append(results, res)
		if len(res.tmpBuffViolations) > 0 {
			violations = append(violations, fmt.Sprintf(
				"%s: 触发严格 tmpBuff 违规 (%s)", def.ID, joinLines(res.tmpBuffViolations)))
		}
		if crossSessionRoutines[def.ID] {
			continue // 允许一次 96/0；跨服子会话流量不计入主服预算断言
		}
		if res.controls > 0 {
			violations = append(violations, fmt.Sprintf(
				"%s: 主服业务例程发起 %d 次 96/0 控制面调用", def.ID, res.controls))
		}
		if res.switches >= maxSwitches {
			violations = append(violations, fmt.Sprintf(
				"%s: 单轮执行跨模块切换 %d 次（上限 %d）", def.ID, res.switches, maxSwitches))
		}
	}

	for _, r := range results {
		t.Logf("%-28s switches=%-3d controls=%-2d tmpbuff_err=%-2d poisoned=%v panicked=%v",
			r.id, r.switches, r.controls, len(r.tmpBuffViolations), r.poisoned, r.panicked)
	}
	if len(violations) > 0 {
		t.Fatalf("例程上下文预算或严格 tmpBuff 契约越界（可能污染共享会话）：\n  %s",
			joinLines(violations))
	}
}

type routineBudgetResult struct {
	id                string
	switches          int
	controls          int
	tmpBuffViolations []string
	poisoned          bool
	panicked          bool
}

func executeRoutineBudget(t *testing.T, factory *RegistryFactory, id string, maxSwitches int) (res routineBudgetResult) {
	t.Helper()
	res.id = id
	defer func() {
		if r := recover(); r != nil {
			res.panicked = true
		}
	}()

	rt := factory.CreateRoutine(id)
	if rt == nil {
		return res
	}

	budget := &client.MockContextBudget{
		MaxContextSwitches: maxSwitches,
		MaxControlCalls:    2,
		StrictTmpBuff:      true,
	}
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:            "matrix-" + id,
		ServerAddr:        "sandbox",
		HeartbeatInterval: time.Hour,
		Dialer:            client.MockDialerWithBudget(budget),
	})
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	defer lifeCancel()
	if err := sess.Start(lifeCtx); err != nil {
		return res
	}
	defer sess.Close()

	activeCtx, activeCancel := context.WithTimeout(lifeCtx, 3*time.Second)
	activeErr := sess.AwaitActive(activeCtx)
	activeCancel()
	if activeErr != nil {
		return res
	}

	runCtx, runCancel := context.WithTimeout(
		kit.WithTimeoutOverride(lifeCtx, 80*time.Millisecond), 800*time.Millisecond)
	_ = rt.Execute(runCtx, sess, nil)
	runCancel()

	res.switches, res.controls = budgetCounts(budget)
	res.tmpBuffViolations = budget.TmpBuffViolations()
	res.poisoned = budgetPoisoned(budget)
	return res
}

func budgetCounts(b *client.MockContextBudget) (int, int) {
	// MockContextBudget 的 counts/poisonedState 未导出；这里通过等价接口读取：
	// 通过执行结果无法直接访问，故使用导出方法（见 client.MockContextBudget）。
	return b.Counts()
}

func budgetPoisoned(b *client.MockContextBudget) bool {
	return b.Poisoned()
}

func joinLines(lines []string) string {
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\n  "
		}
		out += line
	}
	return out
}
