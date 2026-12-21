package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// ErrThreeWorldNotConnected 表示角色不在线，无法查询或操作三界修炼。
var ErrThreeWorldNotConnected = errors.New("角色当前未在线，无法查询或操作三界修炼")

// ErrThreeWorldRoleNotFound 表示角色不存在。
var ErrThreeWorldRoleNotFound = errors.New("未找到指定角色")

// ErrThreeWorldNotOpen 表示三界修炼当前未开放或处于等待/重置期。
var ErrThreeWorldNotOpen = errors.New("三界修炼当前未开放或暂不可操作")

// ThreeWorldTownDTO 表示单座人界修炼城镇的五行产出与实时解锁/优先级状态。
type ThreeWorldTownDTO struct {
	TownID          int32  `json:"town_id"`
	Name            string `json:"name"`
	TierName        string `json:"tier_name"`
	TownType        int    `json:"town_type"`
	RoomNum         int    `json:"room_num"`
	RoomLimit       int    `json:"room_limit"`
	Capacity        int    `json:"capacity"`
	Jin             int    `json:"jin"`
	Mu              int    `json:"mu"`
	Shui            int    `json:"shui"`
	Huo             int    `json:"huo"`
	Tu              int    `json:"tu"`
	ElementSum      int    `json:"element_sum"`
	ElementsText    string `json:"elements_text"`
	IsUnlock        bool   `json:"is_unlock"`
	Seq             int32  `json:"seq"`              // 服务端当前保存的自动修炼优先级 (1/2/3, 0=未设)
	RecommendedRank int    `json:"recommended_rank"` // 按五行总和自动推荐顺位 (1/2/3, 0=非前三)
}

// ThreeWorldSnapshot 表示单角色的三界修炼实时快照。
type ThreeWorldSnapshot struct {
	RoleID                string              `json:"role_id"`
	CharacterName         string              `json:"character_name,omitempty"`
	FunctionOpen          bool                `json:"function_open"`
	Open                  bool                `json:"open"`
	Status                uint8               `json:"status"`
	StatusText            string              `json:"status_text"`
	FieldID               int32               `json:"field_id"`
	NextTime              int32               `json:"next_time"`
	NextTimeText          string              `json:"next_time_text,omitempty"`
	NextRefine            int32               `json:"next_refine"`
	NextRefineText        string              `json:"next_refine_text,omitempty"`
	CurrentTownID         int32               `json:"current_town_id"`
	CurrentTownName       string              `json:"current_town_name,omitempty"`
	CurrentRoomID         int32               `json:"current_room_id"`
	RefineTimes           int32               `json:"refine_times"`
	RefineMax             int32               `json:"refine_max"`
	WeekNum               int32               `json:"week_num"`
	WeekMax               int32               `json:"week_max"`
	CurrentPriorities     []int32             `json:"current_priorities"`
	RecommendedPriorities []int32             `json:"recommended_priorities"`
	Towns                 []ThreeWorldTownDTO `json:"towns"`
	Catalog               []ThreeWorldTownDTO `json:"catalog"`
	SyncedAt              string              `json:"synced_at"`
}

// ThreeWorldSaveRequest 表示设置三界自动修炼 3 优先级的请求体。
type ThreeWorldSaveRequest struct {
	Mode          string  `json:"mode"`           // "auto" | "manual"
	PreferElement string  `json:"prefer_element"` // "" | "jin" | "mu" | "shui" | "huo" | "tu"
	TownIDs       []int32 `json:"town_ids"`       // manual 模式下最多 3 个 town_id
	TriggerNow    bool    `json:"trigger_now"`    // 是否顺带触发一次 three_world 例程
}

// ThreeWorldActionResult 表示同步三界自动修炼优先级的操作结果。
type ThreeWorldActionResult struct {
	OK       bool                `json:"ok"`
	Message  string              `json:"message"`
	Snapshot *ThreeWorldSnapshot `json:"snapshot,omitempty"`
}

// ThreeWorldController 定义三界修炼实时查询与 3 优先级同步的控制面接口。
type ThreeWorldController interface {
	GetThreeWorld(ctx context.Context, roleID string, preferElem string) (*ThreeWorldSnapshot, error)
	SetThreeWorldAutoPractice(ctx context.Context, roleID string, req ThreeWorldSaveRequest) (*ThreeWorldActionResult, error)
}

// SetThreeWorldController 注册三界修炼控制器。
func (s *Server) SetThreeWorldController(ctrl ThreeWorldController) {
	s.mu.Lock()
	s.threeWorldCtrl = ctrl
	s.mu.Unlock()
}

func (s *Server) getThreeWorldController() ThreeWorldController {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.threeWorldCtrl
}

func writeThreeWorldError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrThreeWorldRoleNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrThreeWorldNotConnected):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrThreeWorldNotOpen):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func (s *Server) handleRoleThreeWorldGet(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getThreeWorldController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "three-world controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	preferElem := strings.TrimSpace(r.URL.Query().Get("prefer_element"))
	snap, err := ctrl.GetThreeWorld(r.Context(), roleID, preferElem)
	if err != nil {
		writeThreeWorldError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRoleThreeWorldSetAutoPractice(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getThreeWorldController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "three-world controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var body ThreeWorldSaveRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求 JSON 格式错误"})
		return
	}
	res, err := ctrl.SetThreeWorldAutoPractice(r.Context(), roleID, body)
	if err != nil {
		writeThreeWorldError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
