package minigame

import (
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestSelectPhantomGemMergePlan_SafetyAndExactness(t *testing.T) {
	// 1. 绝不触碰已镶嵌宝石 (MeridiansID > 0)，且不跨 gem_id 互吃
	gems := []protocol.PhantomGemEntry{
		{PlayerGemID: 1, GemID: 1, StepID: 1, MeridiansID: 10, Exp: 100}, // 已镶嵌
		{PlayerGemID: 2, GemID: 1, StepID: 1, MeridiansID: 0, Exp: 100},
		{PlayerGemID: 3, GemID: 1, StepID: 1, MeridiansID: 0, Exp: 100},
		{PlayerGemID: 4, GemID: 2, StepID: 1, MeridiansID: 0, Exp: 100}, // 不同种类
	}
	if plan := SelectPhantomGemMergePlan(gems, 5); plan != nil {
		t.Fatalf("expected nil when only 2 idle gems of gem_id=1 (need 300 exp), got %+v", plan)
	}

	// 2. 3 颗 1 阶红宝石 -> 1 颗升 2 阶（消耗 2 颗）
	gems = append(gems, protocol.PhantomGemEntry{PlayerGemID: 5, GemID: 1, StepID: 1, MeridiansID: 0, Exp: 100})
	plan := SelectPhantomGemMergePlan(gems, 5)
	if plan == nil {
		t.Fatal("expected merge plan for 3x step-1 red gems")
	}
	if plan.GemID != 1 || plan.FromStep != 1 || plan.ToStep != 2 || len(plan.MaterialIDs) != 2 || plan.ProvidedExp != 200 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	for _, mid := range plan.MaterialIDs {
		if mid == 1 || mid == 4 {
			t.Fatalf("must not consume equipped gem 1 or different gem 4: %+v", plan.MaterialIDs)
		}
	}

	// 3. 5 阶以上硬顶封禁（哪怕传 maxStep=10 也严禁升 6 阶）
	highGems := []protocol.PhantomGemEntry{
		{PlayerGemID: 10, GemID: 3, StepID: 5, MeridiansID: 0, Exp: 5500},
		{PlayerGemID: 11, GemID: 3, StepID: 5, MeridiansID: 0, Exp: 5500},
		{PlayerGemID: 12, GemID: 3, StepID: 5, MeridiansID: 0, Exp: 5500},
	}
	if plan := SelectPhantomGemMergePlan(highGems, 10); plan != nil {
		t.Fatalf("must NEVER merge >=5 step gems (risk of failure), got %+v", plan)
	}
}
