package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubJewelController struct {
	snap *RoleJewelSnapshot
}

func (s *stubJewelController) GetRoleJewel(_ context.Context, roleID string) (*RoleJewelSnapshot, error) {
	if roleID == "missing" {
		return nil, ErrBagRoleNotFound
	}
	return s.snap, nil
}

func (s *stubJewelController) MakeRoleJewel(_ context.Context, roleID string, req JewelMakeRequest) (*JewelMakeResult, error) {
	if roleID == "missing" {
		return nil, ErrBagRoleNotFound
	}
	return &JewelMakeResult{
		OK:        true,
		Mode:      req.Mode,
		TotalMade: 5,
		EstCoins:  1000000,
		Message:   "魔石合成完成",
		Snapshot:  s.snap,
	}, nil
}

func TestJewelEndpoints(t *testing.T) {
	snap := &RoleJewelSnapshot{
		RoleID:     "s0-test",
		Coins:      600000000,
		JewelScrap: 4000,
		FreeTimes:  2,
		Levels: []JewelLevelInfo{
			{Level: 1, ItemID: 3051, Name: "一级魔石", Count: 30, MaxSingleMake: 400},
		},
	}
	srv := NewServer("127.0.0.1", 0, nil, nil, "test")
	srv.SetJewelController(&stubJewelController{snap: snap})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/roles/{roleID}/jewel", srv.handleRoleJewelGet)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/jewel/make", srv.handleRoleJewelMake)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/jewel", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET jewel expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	body, _ := json.Marshal(JewelMakeRequest{Mode: "cascade", ToLevel: 5, MaxCoins: 5000000})
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/jewel/make", bytes.NewReader(body)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST jewel make expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var out JewelMakeResult
	if err := json.Unmarshal(rec2.Body.Bytes(), &out); err != nil || !out.OK || out.TotalMade != 5 {
		t.Fatalf("unexpected make result: %+v err=%v", out, err)
	}
}
