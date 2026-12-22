package app

import (
	"testing"

	"sxd-pie-ng/internal/dictionary"
)

func TestStrategyCatalog_BasicAndSorting(t *testing.T) {
	// nil repo 仍应返回 6 个主职业且不报错
	emptyCat, err := NewStrategyCatalog(nil).GetStrategyCatalog()
	if err != nil {
		t.Fatalf("nil repo catalog error: %v", err)
	}
	if len(emptyCat.MasterPracticeJobs) != 6 {
		t.Fatalf("expected 6 master practice jobs, got %d", len(emptyCat.MasterPracticeJobs))
	}
	if emptyCat.MasterPracticeJobs[0].JobID != 15 || emptyCat.MasterPracticeJobs[0].Name != "天师" {
		t.Fatalf("unexpected first job: %+v", emptyCat.MasterPracticeJobs[0])
	}

	// 若本机存在 gamedata.db，验证天帝宝库奖池解析与按档位排序
	if dbPath, err := dictionary.ResolveDatabasePath(""); err == nil {
		repo, rErr := dictionary.NewRepository(dbPath)
		if rErr == nil {
			defer repo.Close()
			cat, err := NewStrategyCatalog(repo).GetStrategyCatalog()
			if err != nil {
				t.Fatalf("GetStrategyCatalog failed: %v", err)
			}
			if len(cat.TreasureHouseAwards) < 40 {
				t.Fatalf("expected >= 40 treasure house awards, got %d", len(cat.TreasureHouseAwards))
			}
			for i := 1; i < len(cat.TreasureHouseAwards); i++ {
				if cat.TreasureHouseAwards[i].Quality < cat.TreasureHouseAwards[i-1].Quality {
					t.Fatalf("awards not sorted by quality at %d", i)
				}
			}
		}
	}
}
