package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// JewelLevelInfo 表示某一级魔石 (1..10) 当前在背包中的数量与单步合成信息。
type JewelLevelInfo struct {
	Level         int   `json:"level"`
	ItemID        int16 `json:"item_id"`
	Name          string `json:"name"`
	Count         int32 `json:"count"`
	MaterialID    int16 `json:"material_id"`
	MaterialNum   int32 `json:"material_num"`
	CoinPerMake   int64 `json:"coin_per_make"`
	MaxSingleMake int32 `json:"max_single_make"`
}

// RoleJewelSnapshot 表示单角色的魔石背包、碎片与福神免费次数实时快照。
type RoleJewelSnapshot struct {
	RoleID        string           `json:"role_id"`
	CharacterName string           `json:"character_name,omitempty"`
	Coins         int64            `json:"coins"`
	JewelScrap    int32            `json:"jewel_scrap"`
	FreeTimes     int32            `json:"free_times"`
	CoinPerMake   int64            `json:"coin_per_make"`
	Levels        []JewelLevelInfo `json:"levels"`
	SyncedAt      string           `json:"synced_at"`
}

// JewelMakeRequest 为手动触发魔石合成的请求体。
// mode:
//   - "single": 合成 target_level (1..10) 指定 count 个
//   - "cascade": 从低级逐级向上合成至 to_level (2..10)，可选 include_scrap 是否包含碎片->1级，受 max_coins 铜钱上限保护
type JewelMakeRequest struct {
	Mode         string `json:"mode"` // single | cascade
	TargetLevel  int    `json:"target_level,omitempty"`
	Count        int32  `json:"count,omitempty"`
	ToLevel      int    `json:"to_level,omitempty"`
	IncludeScrap bool   `json:"include_scrap,omitempty"`
	MaxCoins     int64  `json:"max_coins,omitempty"`
}

// JewelMakeStepReport 记录单个等级的实际合成结果。
type JewelMakeStepReport struct {
	Level      int   `json:"level"`
	ItemID     int16 `json:"item_id"`
	Name       string `json:"name"`
	Count      int32 `json:"count"`
	EstCoins   int64 `json:"est_coins"`
	ResultCode uint8 `json:"result_code"`
}

// JewelMakeResult 返回手动合成执行摘要与最新魔石快照。
type JewelMakeResult struct {
	OK          bool                  `json:"ok"`
	Mode        string                `json:"mode"`
	TotalMade   int32                 `json:"total_made"`
	EstCoins    int64                 `json:"est_coins"`
	Steps       []JewelMakeStepReport `json:"steps,omitempty"`
	StopReason  string                `json:"stop_reason,omitempty"`
	Message     string                `json:"message"`
	Snapshot    *RoleJewelSnapshot    `json:"snapshot,omitempty"`
}

// JewelController 定义角色魔石查询与手动合成控制面接口。
type JewelController interface {
	GetRoleJewel(ctx context.Context, roleID string) (*RoleJewelSnapshot, error)
	MakeRoleJewel(ctx context.Context, roleID string, req JewelMakeRequest) (*JewelMakeResult, error)
}

func (s *Server) SetJewelController(ctrl JewelController) {
	s.mu.Lock()
	s.jewelController = ctrl
	s.mu.Unlock()
}

func (s *Server) getJewelController() JewelController {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.jewelController
}

func (s *Server) handleRoleJewelGet(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getJewelController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "jewel controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	snap, err := ctrl.GetRoleJewel(r.Context(), roleID)
	if err != nil {
		writeBagError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRoleJewelMake(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getJewelController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "jewel controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var req JewelMakeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}
	res, err := ctrl.MakeRoleJewel(r.Context(), roleID, req)
	if err != nil {
		writeBagError(w, err, nil)
		return
	}
	if s.eventBroker != nil && res != nil && res.OK && res.TotalMade > 0 {
		s.eventBroker.Publish("jewel_updated", roleID, map[string]any{
			"mode":       res.Mode,
			"total_made": res.TotalMade,
			"est_coins":  res.EstCoins,
		})
	}
	writeJSON(w, http.StatusOK, res)
}
