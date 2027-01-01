package routines

import "testing"

func TestRoutineTaxonomy_CoversAllDefinitions(t *testing.T) {
	validCategories := map[string]bool{
		CategoryWelfare:   true,
		CategoryShop:      true,
		CategoryDungeon:   true,
		CategoryHomestead: true,
		CategoryGrowth:    true,
		CategoryAlliance:  true,
		CategoryShanhai:   true,
		CategoryEra:       true,
		CategoryPVP:       true,
		CategoryMinigame:  true,
		CategoryEvents:    true,
		CategorySystem:    true,
	}
	validCadences := map[string]bool{
		CadenceDaily:     true,
		CadenceLoop:      true,
		CadenceWeekly:    true,
		CadenceWindow:    true,
		CadencePermanent: true,
	}

	defs := GetAllDefinitions()
	seen := make(map[string]bool, len(defs))
	for _, d := range defs {
		seen[d.ID] = true
		if _, explicit := routineTaxonomyMap[d.ID]; !explicit {
			t.Errorf("routine %q (%s) missing explicit entry in routineTaxonomyMap", d.ID, d.Name)
		}
		if !validCategories[d.Category] {
			t.Errorf("routine %q has invalid category %q", d.ID, d.Category)
		}
		if !validCadences[d.Cadence] {
			t.Errorf("routine %q has invalid cadence %q", d.ID, d.Cadence)
		}
		if d.WindowHint == "" {
			t.Errorf("routine %q missing WindowHint", d.ID)
		}
	}
	for id := range routineTaxonomyMap {
		if !seen[id] {
			t.Errorf("routineTaxonomyMap has orphan entry %q not in GetAllDefinitions()", id)
		}
	}

	// 已移除的空壳/重复例程不应再出现
	for _, removed := range []string{"sacred_alliance", "homestead", "rune_refine", "era_travel", "resource_claims_extra", "treasure_free_claims", "spirit_trial", "war_signup_awards", "league_daily", "daily_gifts", "weekend_event", "st_union_ritual"} {
		if seen[removed] {
			t.Errorf("removed routine %q should not exist in GetAllDefinitions()", removed)
		}
	}

	// 关键双维度校准回归断言
	want := map[string]struct{ cat, cad string }{
		"anniversary_sign_in": {CategoryWelfare, CadenceWindow},
		"bag_cleanup":         {CategorySystem, CadencePermanent},
		"gourd_realm":         {CategoryEvents, CadenceWindow},
		"cultivation_card":    {CategoryMinigame, CadenceDaily},
		"ice_cave":            {CategoryEvents, CadenceWindow},
		"wufa_field":          {CategoryGrowth, CadenceDaily},
		"lingdao_practice":    {CategoryGrowth, CadenceDaily},
		"xiuzhen_realm_award": {CategoryGrowth, CadenceDaily},
		"memory_zone":         {CategoryGrowth, CadenceDaily},
		"forbidden_book":      {CategoryGrowth, CadenceDaily},
		"fishing":             {CategoryGrowth, CadenceDaily},
		"master_practice":     {CategoryDungeon, CadenceDaily},
		"tower_room":          {CategoryDungeon, CadenceWindow},
		"bailian":             {CategoryDungeon, CadenceWeekly},
		"wuxing_tiangong":     {CategoryDungeon, CadenceDaily},
		"huanshou_invade":     {CategoryShanhai, CadencePermanent},
		"sky_palace_break":    {CategoryShanhai, CadenceLoop},
		"celestial_arena":     {CategoryPVP, CadenceWindow},
		"cross_server_ladder": {CategoryPVP, CadenceWindow},
		"endless_expedition":  {CategoryEra, CadencePermanent},
		"land_contract":       {CategoryEra, CadenceDaily},
		"soul_hunt":            {CategoryEra, CadenceWindow},
		"magic_arms_bless":     {CategoryGrowth, CadenceDaily},
		"natural_treasure":     {CategoryGrowth, CadenceDaily},
		"dragon_challenge":     {CategoryDungeon, CadenceWeekly},
		"weekend_practice":     {CategoryHomestead, CadenceWindow},
		"st_ruins":             {CategoryEra, CadenceDaily},
		"sa_trials_claims":     {CategoryEra, CadenceDaily},
		"era_super_sport":      {CategoryPVP, CadenceWindow},
		"season_emperor_field": {CategoryEra, CadenceLoop},
		"era_rebirth_level_up":  {CategoryEra, CadenceLoop},
		"xian_yi_dao_zheng":     {CategoryEra, CadenceLoop},
		"gongfa_territory":      {CategoryGrowth, CadenceDaily},
		"secret_scroll":         {CategoryGrowth, CadenceDaily},
		"partner_hire_award":    {CategoryWelfare, CadenceDaily},
		"alchemy_stove":         {CategoryHomestead, CadenceDaily},
		"human_world_boss_gift": {CategoryWelfare, CadenceDaily},
		"common_achievement":    {CategoryWelfare, CadenceDaily},
		"my_soul_book":         {CategoryMinigame, CadenceDaily},
		"lucky_star":           {CategoryMinigame, CadenceDaily},
		"weekend_carnival":     {CategoryEvents, CadenceWindow},
		"weekend_fruit_machine":{CategoryEvents, CadenceWindow},
		"function_end_gift":    {CategoryWelfare, CadenceLoop},
		"system_awards":        {CategoryWelfare, CadenceLoop},
		"camp_salary":          {CategoryWelfare, CadenceDaily},
		"seal_soul_stone":      {CategoryGrowth, CadenceDaily},
		"pc_client_gift":       {CategoryWelfare, CadenceDaily},
		"jieyuan_box":          {CategoryGrowth, CadenceDaily},
		"tomb_artifacts":       {CategoryGrowth, CadenceDaily},
		"world_faction_war":    {CategoryPVP, CadenceDaily},
		"st_union_war":         {CategoryPVP, CadenceDaily},
		"sa_union_war":         {CategoryPVP, CadenceDaily},
		"cross_server_war":     {CategoryPVP, CadenceDaily},
		"shanhai_relic":        {CategoryShanhai, CadenceDaily},
		"immortal_league":      {CategoryPVP, CadenceDaily},
		"era_league":           {CategoryEra, CadenceDaily},
		"st_union_incense":     {CategoryAlliance, CadenceDaily},
		"st_union_god":         {CategoryAlliance, CadenceDaily},
		"uproar_heaven":        {CategoryDungeon, CadenceDaily},
		"link_fate_pve":        {CategoryDungeon, CadencePermanent},
		"forbidden_area":       {CategoryDungeon, CadencePermanent},
		"unlimit_challenge":    {CategoryDungeon, CadenceDaily},
		"circle_war":           {CategoryDungeon, CadencePermanent},
		"immortal_fantasy_pve": {CategoryDungeon, CadencePermanent},
		"st_pet_all_star":      {CategoryHomestead, CadenceDaily},
	}
	for id, exp := range want {
		got, ok := routineTaxonomyMap[id]
		if !ok {
			t.Errorf("expected routine %q in routineTaxonomyMap", id)
			continue
		}
		if got.Category != exp.cat || got.Cadence != exp.cad {
			t.Errorf("routine %q taxonomy = (%s, %s), want (%s, %s)", id, got.Category, got.Cadence, exp.cat, exp.cad)
		}
	}
}
