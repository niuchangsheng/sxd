package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubBagController struct {
	bag       *RoleBagSnapshot
	useResult *BagActionResult
	useErr    error
	sellErr   error
	refreshed string
}

func (s *stubBagController) GetRoleBag(_ context.Context, roleID string) (*RoleBagSnapshot, error) {
	if roleID == "missing" {
		return nil, ErrBagRoleNotFound
	}
	return s.bag, nil
}

func (s *stubBagController) UseRoleGiftItem(_ context.Context, _ string, gridID, itemID, _ int32) (*BagActionResult, error) {
	if s.useErr != nil {
		return s.useResult, s.useErr
	}
	return &BagActionResult{
		OK:         true,
		Action:     "use_gift",
		GridID:     gridID,
		ItemID:     itemID,
		ItemName:   "神秘礼包",
		ResultCode: 20,
		Message:    "已打开「神秘礼包」",
		Bag:        s.bag,
	}, nil
}

func (s *stubBagController) BatchOpenGifts(_ context.Context, roleID string) (*BagBatchOpenResult, error) {
	if roleID == "missing" {
		return nil, ErrBagRoleNotFound
	}
	return &BagBatchOpenResult{
		OK:          true,
		ResultCode:  162,
		OpenedCount: 2,
		OpenedGifts: []string{"活动礼包", "随机礼包"},
		Rewards: []BagBatchOpenReward{
			{ItemID: 1747, Name: "铜钱", Quantity: 50000},
		},
		Message: "一键打开 2 个礼包，获得 1 种道具",
		Bag:     s.bag,
	}, nil
}

func (s *stubBagController) SellRoleBagItem(_ context.Context, _ string, gridID, itemID, _ int32) (*BagActionResult, error) {
	if s.sellErr != nil {
		return &BagActionResult{Bag: s.bag}, s.sellErr
	}
	return &BagActionResult{
		OK:         true,
		Action:     "sell",
		GridID:     gridID,
		ItemID:     itemID,
		ItemName:   "逍遥法冠制作卷",
		ResultCode: 20,
		Message:    "已售出「逍遥法冠制作卷」×1",
		Bag:        s.bag,
	}, nil
}

func (s *stubBagController) RefreshRoleAttributes(_ context.Context, roleID string) error {
	s.refreshed = roleID
	return nil
}

func TestBagEndpoints_StatusCodesAndPayloads(t *testing.T) {
	snap := &RoleBagSnapshot{
		RoleID:        "s0-test",
		CharacterName: "遁一",
		PackCapacity:  60,
		PackUsed:      2,
		PackFree:      58,
		PackItems: []BagItemInfo{
			{GridID: 1, ItemID: 1001, Name: "神秘礼包", Quantity: 1, IsGiftPack: true, Category: "gift"},
			{GridID: 2, ItemID: 1002, Name: "逍遥法冠制作卷", Quantity: 3, Price: 5000, Sellable: true, Category: "scroll"},
		},
	}
	stub := &stubBagController{bag: snap}
	srv := NewServer("127.0.0.1", 0, nil, nil, "test")
	srv.SetBagController(stub)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/roles/{roleID}/bag", srv.handleRoleBagGet)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/use", srv.handleRoleBagUse)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/open-all-gifts", srv.handleRoleBagOpenAllGifts)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/sell", srv.handleRoleBagSell)
	mux.HandleFunc("POST /api/v1/roles/{roleID}/refresh", srv.handleRoleRefresh)

	// 1. GET bag -> 200
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/roles/s0-test/bag", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET bag expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var gotSnap RoleBagSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &gotSnap); err != nil || gotSnap.CharacterName != "遁一" || len(gotSnap.PackItems) != 2 {
		t.Fatalf("unexpected bag payload: %+v err=%v", gotSnap, err)
	}

	// 2. GET missing role -> 404
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/roles/missing/bag", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing role expected 404, got %d", rec.Code)
	}

	// 3. POST bag/use success -> 200
	body, _ := json.Marshal(map[string]any{"grid_id": 1, "item_id": 1001})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/bag/use", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST bag/use expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. POST bag/use non-gift -> 400
	stub.useErr = ErrBagUnsupportedAction
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/bag/use", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST bag/use non-gift expected 400, got %d", rec.Code)
	}

	// 5. POST bag/sell slot changed -> 409 with refreshed bag
	stub.sellErr = ErrBagSlotChanged
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/bag/sell", bytes.NewReader(body)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST bag/sell conflict expected 409, got %d", rec.Code)
	}
	var conflict map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil || conflict["bag"] == nil {
		t.Fatalf("expected refreshed bag on 409 conflict, got %s", rec.Body.String())
	}

	// 6. POST refresh -> 200
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/refresh", nil))
	if rec.Code != http.StatusOK || stub.refreshed != "s0-test" {
		t.Fatalf("POST refresh expected 200 & role s0-test, got %d (%q)", rec.Code, stub.refreshed)
	}
}

func TestBagOpenAllGiftsEndpoint(t *testing.T) {
	snap := &RoleBagSnapshot{
		RoleID:       "s0-test",
		PackCapacity: 60,
		PackUsed:     1,
		PackFree:     59,
		PackItems: []BagItemInfo{
			{GridID: 1, ItemID: 4291, Name: "活动礼包", Quantity: 2, IsGiftPack: true, OneKeyOpenable: true, Category: "gift"},
		},
	}
	stub := &stubBagController{bag: snap}
	srv := NewServer("127.0.0.1", 0, nil, nil, "test")
	srv.SetBagController(stub)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/roles/{roleID}/bag/open-all-gifts", srv.handleRoleBagOpenAllGifts)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/roles/s0-test/bag/open-all-gifts", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST open-all-gifts expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var res BagBatchOpenResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if !res.OK || res.ResultCode != 162 || res.OpenedCount != 2 || len(res.Rewards) != 1 {
		t.Fatalf("unexpected open-all-gifts result: %+v", res)
	}

	rec404 := httptest.NewRecorder()
	mux.ServeHTTP(rec404, httptest.NewRequest(http.MethodPost, "/api/v1/roles/missing/bag/open-all-gifts", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("POST open-all-gifts missing role expected 404, got %d", rec404.Code)
	}
}
