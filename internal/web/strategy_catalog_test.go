package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubStrategyCatalog struct {
	cat RoutineStrategyCatalog
}

func (s stubStrategyCatalog) GetStrategyCatalog() (RoutineStrategyCatalog, error) {
	return s.cat, nil
}

func TestHandleStrategyCatalog(t *testing.T) {
	srv := NewServer("127.0.0.1", 0, nil, nil, "")
	srv.SetStrategyCatalog(stubStrategyCatalog{
		cat: RoutineStrategyCatalog{
			TreasureHouseAwards: []TreasureHouseAwardMeta{
				{ID: 50, ItemID: 9085, Name: "幻兽宝石随机包", ItemNum: 2, Quality: 1, AwardType: 1, Sort: 15},
			},
			MasterPracticeJobs: []MasterPracticeJobMeta{
				{JobID: 15, Name: "天师"},
			},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dict/strategy-catalog", nil)
	rec := httptest.NewRecorder()
	srv.handleStrategyCatalog(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got RoutineStrategyCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(got.TreasureHouseAwards) != 1 || got.TreasureHouseAwards[0].ID != 50 {
		t.Fatalf("unexpected awards: %+v", got.TreasureHouseAwards)
	}
	if len(got.MasterPracticeJobs) != 1 || got.MasterPracticeJobs[0].JobID != 15 {
		t.Fatalf("unexpected jobs: %+v", got.MasterPracticeJobs)
	}
}
