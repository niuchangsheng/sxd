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
}
