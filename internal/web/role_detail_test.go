package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubRoleInspector struct {
	detail      *RoleDetailSnapshot
	resources   *RoleResourcesSnapshot
	lastPRID    int32
	lastRefresh bool
	err         error
}

func (s *stubRoleInspector) GetRoleDetail(_ context.Context, roleID string, playerRoleID int32, forceRefresh bool) (*RoleDetailSnapshot, error) {
	s.lastPRID = playerRoleID
	s.lastRefresh = forceRefresh
	if s.err != nil {
		return nil, s.err
	}
	cp := *s.detail
	cp.RoleID = roleID
	return &cp, nil
}

func (s *stubRoleInspector) GetRoleResources(_ context.Context, roleID string, forceRefresh bool) (*RoleResourcesSnapshot, error) {
	s.lastRefresh = forceRefresh
	if s.err != nil {
		return nil, s.err
	}
	cp := *s.resources
	cp.RoleID = roleID
	return &cp, nil
}

func TestRoleDetailAndResourcesRoutes(t *testing.T) {
	srv := NewServer("127.0.0.1", 0, nil, NewLogBuffer(16), "test")
	stub := &stubRoleInspector{
		detail: &RoleDetailSnapshot{
			CharacterName: "测试主角.s0",
			PartnerName:   "测试主角.s0",
			JobName:       "剑灵",
			Level:         185,
			Stunt:         &RoleStuntInfo{ID: 1, Name: "御剑术", Description: "单体绝技攻击"},
			SuperNaturals: []RoleSuperNaturalInfo{{ID: 79, Name: "治疗", Description: "回血"}},
			Categories:    []RoleAttrCategoryGroup{{ID: 1, Name: "基础属性"}},
		},
		resources: &RoleResourcesSnapshot{
			CharacterName: "测试主角.s0",
			TotalCount:    2,
			OpenCount:     1,
			OwnedCount:    1,
			Items: []RoleResourceItem{
				{ItemID: 347, Name: "黄玉牌", Type: 1, Quantity: 88, IsFunOpen: true},
			},
		},
	}
	srv.SetRoleInspector(stub)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/roles/{roleID}/detail", srv.handleRoleDetailGet)
	mux.HandleFunc("GET /api/v1/roles/{roleID}/resources", srv.handleRoleResourcesGet)

	// 1. Detail with explicit player_role_id
	req := httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/detail?player_role_id=1002&refresh=1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if stub.lastPRID != 1002 || !stub.lastRefresh {
		t.Fatalf("expected player_role_id=1002 refresh=true, got prid=%d refresh=%v", stub.lastPRID, stub.lastRefresh)
	}
	var detailGot RoleDetailSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &detailGot); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detailGot.RoleID != "s0-test" || detailGot.Stunt == nil || detailGot.Stunt.Name != "御剑术" {
		t.Fatalf("unexpected detail: %+v", detailGot)
	}

	// 2. Invalid player_role_id -> 400
	reqBad := httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/detail?player_role_id=abc", nil)
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad player_role_id, got %d", recBad.Code)
	}

	// 3. Resources
	reqRes := httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/resources", nil)
	recRes := httptest.NewRecorder()
	mux.ServeHTTP(recRes, reqRes)
	if recRes.Code != http.StatusOK {
		t.Fatalf("resources status = %d, body = %s", recRes.Code, recRes.Body.String())
	}
	var resGot RoleResourcesSnapshot
	if err := json.Unmarshal(recRes.Body.Bytes(), &resGot); err != nil {
		t.Fatalf("decode resources: %v", err)
	}
	if resGot.RoleID != "s0-test" || len(resGot.Items) != 1 || resGot.Items[0].ItemID != 347 {
		t.Fatalf("unexpected resources: %+v", resGot)
	}

	// 4. Offline error -> 503
	stub.err = ErrInspectorNotConnected
	recOff := httptest.NewRecorder()
	mux.ServeHTTP(recOff, httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/resources", nil))
	if recOff.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for offline role, got %d", recOff.Code)
	}
}

type stubRoleInspectorWithHistory struct {
	stubRoleInspector
	records []RoleDetailHistoryRecord
	deleted []string
}

func (s *stubRoleInspectorWithHistory) ListRoleDetailSnapshots(roleID string) ([]RoleDetailHistoryRecord, error) {
	return s.records, nil
}

func (s *stubRoleInspectorWithHistory) CreateRoleDetailSnapshot(_ context.Context, roleID string, playerRoleID int32, label string, forceRefresh bool) (*RoleDetailHistoryRecord, error) {
	s.lastPRID = playerRoleID
	s.lastRefresh = forceRefresh
	rec := RoleDetailHistoryRecord{
		ID:         "snap-1",
		RoleID:     roleID,
		Label:      label,
		Kind:       "manual",
		CapturedAt: "2026-12-21T23:30:00+08:00",
		Snapshot:   s.detail,
	}
	s.records = append([]RoleDetailHistoryRecord{rec}, s.records...)
	return &rec, nil
}

func (s *stubRoleInspectorWithHistory) DeleteRoleDetailSnapshot(roleID, snapshotID string) error {
	s.deleted = append(s.deleted, roleID+":"+snapshotID)
	return nil
}

func TestRoleDetailHistoryRoutes(t *testing.T) {
	srv := NewServer("127.0.0.1", 0, nil, NewLogBuffer(16), "test")
	stub := &stubRoleInspectorWithHistory{
		stubRoleInspector: stubRoleInspector{
			detail: &RoleDetailSnapshot{CharacterName: "测试主角.s0", Level: 185},
		},
	}
	srv.SetRoleInspector(stub)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/roles/{roleID}/detail/snapshots", srv.handleRoleDetailSnapshotsList)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/detail/snapshots", srv.handleRoleDetailSnapshotCreate)
	mux.HandleFunc("DELETE /api/v1/roles/{roleID}/detail/snapshots/{snapshotID}", srv.handleRoleDetailSnapshotDelete)

	// Create
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/detail/snapshots", strings.NewReader(`{"label":"换装备前","refresh":true}`))
	recCreate := httptest.NewRecorder()
	mux.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", recCreate.Code, recCreate.Body.String())
	}
	if !stub.lastRefresh {
		t.Fatalf("expected refresh=true")
	}

	// List
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/detail/snapshots", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list status = %d", recList.Code)
	}
	var list []RoleDetailHistoryRecord
	if err := json.Unmarshal(recList.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Label != "换装备前" {
		t.Fatalf("unexpected list: %+v err=%v", list, err)
	}

	// Delete
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, httptest.NewRequest(http.MethodDelete, "/api/v1/roles/s0-test/detail/snapshots/snap-1", nil))
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete status = %d", recDel.Code)
	}
	if len(stub.deleted) != 1 || stub.deleted[0] != "s0-test:snap-1" {
		t.Fatalf("unexpected deleted: %+v", stub.deleted)
	}
}
