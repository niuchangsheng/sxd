package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// ErrBagSlotChanged 表示目标格位在操作前已发生变动（例如后台例程整理或新增道具）。
var ErrBagSlotChanged = errors.New("背包格位物品已变动，请确认最新背包后再试")

// ErrBagNotConnected 表示角色当前未处于在线活跃状态，无法查询或操作背包。
var ErrBagNotConnected = errors.New("角色当前未在线，无法查询或操作背包")

// ErrBagRoleNotFound 表示指定的角色不存在。
var ErrBagRoleNotFound = errors.New("未找到指定角色")

// ErrBagUnsupportedAction 表示当前操作不被允许（如尝试双击打开非礼包道具或元宝道具）。
var ErrBagUnsupportedAction = errors.New("当前操作不被允许")

// BagItemInfo 表示背包或仓库中的单格道具详情（已结合 gamedata.db 补全名称/类别/单价）。
type BagItemInfo struct {
	PlayerItemID int32  `json:"player_item_id"`
	ItemID       int32  `json:"item_id"`
	GridID       int32  `json:"grid_id"`
	Quantity     int32  `json:"quantity"`
	ItemType     int32  `json:"item_type"`
	Name         string `json:"name"`
	TypeID       int    `json:"type_id"`
	Quality      int    `json:"quality"`
	RequireLevel int    `json:"require_level"`
	Price        int    `json:"price"`
	Ingot        int    `json:"ingot"`
	Description  string `json:"description,omitempty"`
	Category       string `json:"category"` // gift | equipment | scroll | consumable | material | other
	IsGiftPack     bool   `json:"is_gift_pack"`
	OneKeyOpenable bool   `json:"one_key_openable,omitempty"`
	Sellable       bool   `json:"sellable"`
}

// RoleBagSnapshot 表示单角色的完整背包与随身仓库快照。
type RoleBagSnapshot struct {
	RoleID            string        `json:"role_id"`
	CharacterName     string        `json:"character_name,omitempty"`
	PackCapacity      int           `json:"pack_capacity"`
	PackUsed          int           `json:"pack_used"`
	PackFree          int           `json:"pack_free"`
	PackItems         []BagItemInfo `json:"pack_items"`
	WarehouseCapacity int           `json:"warehouse_capacity"`
	WarehouseItems    []BagItemInfo `json:"warehouse_items"`
	SyncedAt          string        `json:"synced_at"`
}

// BagActionResult 表示打开礼包或售卖道具的操作结果与最新背包快照。
type BagActionResult struct {
	OK         bool             `json:"ok"`
	Action     string           `json:"action"` // use_gift | sell
	GridID     int32            `json:"grid_id"`
	ItemID     int32            `json:"item_id"`
	ItemName   string           `json:"item_name"`
	ResultCode uint8            `json:"result_code"`
	Message    string           `json:"message"`
	Bag        *RoleBagSnapshot `json:"bag,omitempty"`
}

// BagBatchOpenReward 表示“一键打开礼包”获得的单项聚合道具奖励。
type BagBatchOpenReward struct {
	ItemID   int32  `json:"item_id"`
	Name     string `json:"name"`
	Quantity int32  `json:"quantity"`
}

// BagBatchOpenResult 表示调用游戏内一键打开礼包 (Mod 2/170) 的结果与最新背包快照。
type BagBatchOpenResult struct {
	OK          bool                 `json:"ok"`
	ResultCode  uint8                `json:"result_code"`
	OpenedCount int                  `json:"opened_count"`
	OpenedGifts []string             `json:"opened_gifts,omitempty"`
	Rewards     []BagBatchOpenReward `json:"rewards,omitempty"`
	Message     string               `json:"message"`
	Bag         *RoleBagSnapshot     `json:"bag,omitempty"`
}

// BagController 定义角色背包查询、礼包打开、道具售卖与属性主动刷新的控制面接口。
type BagController interface {
	GetRoleBag(ctx context.Context, roleID string) (*RoleBagSnapshot, error)
	UseRoleGiftItem(ctx context.Context, roleID string, gridID, itemID, playerItemID int32) (*BagActionResult, error)
	BatchOpenGifts(ctx context.Context, roleID string) (*BagBatchOpenResult, error)
	SellRoleBagItem(ctx context.Context, roleID string, gridID, itemID, playerItemID int32) (*BagActionResult, error)
	RefreshRoleAttributes(ctx context.Context, roleID string) error
}

// SetBagController 注册角色背包与属性刷新控制器。
func (s *Server) SetBagController(ctrl BagController) {
	s.mu.Lock()
	s.bagController = ctrl
	s.mu.Unlock()
}

func (s *Server) getBagController() BagController {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.bagController
}

func (s *Server) handleRoleBagGet(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getBagController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bag controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	snap, err := ctrl.GetRoleBag(r.Context(), roleID)
	if err != nil {
		writeBagError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

type bagGridActionRequest struct {
	GridID       int32 `json:"grid_id"`
	ItemID       int32 `json:"item_id"`
	PlayerItemID int32 `json:"player_item_id,omitempty"`
}

func (s *Server) handleRoleBagUse(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getBagController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bag controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var req bagGridActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}
	res, err := ctrl.UseRoleGiftItem(r.Context(), roleID, req.GridID, req.ItemID, req.PlayerItemID)
	if err != nil {
		writeBagError(w, err, res)
		return
	}
	if s.eventBroker != nil && res != nil && res.OK {
		s.eventBroker.Publish("bag_updated", roleID, map[string]any{
			"action":    res.Action,
			"item_id":   res.ItemID,
			"item_name": res.ItemName,
		})
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRoleBagOpenAllGifts(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getBagController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bag controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	res, err := ctrl.BatchOpenGifts(r.Context(), roleID)
	if err != nil {
		var bagSnap *BagActionResult
		if res != nil && res.Bag != nil {
			bagSnap = &BagActionResult{Bag: res.Bag}
		}
		writeBagError(w, err, bagSnap)
		return
	}
	if s.eventBroker != nil && res != nil && res.OK && res.OpenedCount > 0 {
		s.eventBroker.Publish("bag_updated", roleID, map[string]any{
			"action":       "batch_open_gifts",
			"opened_count": res.OpenedCount,
		})
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRoleBagSell(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getBagController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bag controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var req bagGridActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}
	res, err := ctrl.SellRoleBagItem(r.Context(), roleID, req.GridID, req.ItemID, req.PlayerItemID)
	if err != nil {
		writeBagError(w, err, res)
		return
	}
	if s.eventBroker != nil && res != nil && res.OK {
		s.eventBroker.Publish("bag_updated", roleID, map[string]any{
			"action":    res.Action,
			"item_id":   res.ItemID,
			"item_name": res.ItemName,
		})
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRoleRefresh(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getBagController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bag controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	if err := ctrl.RefreshRoleAttributes(r.Context(), roleID); err != nil {
		writeBagError(w, err, nil)
		return
	}
	if s.eventBroker != nil {
		s.eventBroker.Publish("role_refreshed", roleID, map[string]string{"role_id": roleID})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role_id": roleID})
}

func writeBagError(w http.ResponseWriter, err error, res *BagActionResult) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrBagRoleNotFound):
		code = http.StatusNotFound
	case errors.Is(err, ErrBagNotConnected):
		code = http.StatusServiceUnavailable
	case errors.Is(err, ErrBagSlotChanged):
		code = http.StatusConflict
	case errors.Is(err, ErrBagUnsupportedAction):
		code = http.StatusBadRequest
	}
	payload := map[string]any{"error": err.Error()}
	if res != nil && res.Bag != nil {
		payload["bag"] = res.Bag
	}
	writeJSON(w, code, payload)
}
