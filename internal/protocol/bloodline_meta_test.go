package protocol

import "testing"

func TestBloodlineMetaAndStats(t *testing.T) {
	buff80 := CalcBloodlineMainRoleBuff(80)
	if buff80.QingLongPct != 30 || buff80.BaiHuPct != 30 || buff80.ZhuQuePct != 30 || buff80.XuanWuPct != 30 {
		t.Fatalf("expected 30%% all quads at lv80, got %+v", buff80)
	}
	buff35 := CalcBloodlineMainRoleBuff(35)
	if buff35.QingLongPct != 10 || buff35.BaiHuPct != 10 || buff35.ZhuQuePct != 10 || buff35.XuanWuPct != 0 {
		t.Fatalf("unexpected buff at lv35: %+v", buff35)
	}
	if got := BloodlineQualityName(80); got != "天尊血脉" {
		t.Fatalf("expected 天尊血脉, got %q", got)
	}
	if got := BloodlineTwoStageSkillCatalog[451].Name; got != "追击" {
		t.Fatalf("expected 追击, got %q", got)
	}
	stats := CalcBloodlineStats(BloodlineFullEntry{
		Level:         80,
		MainRoleLevel: 80,
		TwoStageLv:    5,
		QingLongPoint: 100,
		QingLongRate:  180,
		QingLongRate2: 20,
	})
	if len(stats) != 2 {
		t.Fatalf("expected 2 stats (生命, 普防), got %+v", stats)
	}
	if stats[0].Name != "生命" || stats[0].Base != 16000 || stats[0].Bonus != 8000 || stats[0].Total != 24000 {
		t.Fatalf("unexpected hp stat: %+v", stats[0])
	}
}
