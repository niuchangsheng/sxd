package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// ErrDevilExpeditionNotConnected 表示角色未在线，无法查询魔界远征状态。
var ErrDevilExpeditionNotConnected = errors.New("角色当前未在线，无法查询魔界远征状态")

// ErrDevilExpeditionRoleNotFound 表示角色不存在。
var ErrDevilExpeditionRoleNotFound = errors.New("未找到指定角色")

// DevilExpeditionMaterialDTO 表示双生（阴阳石）或隐仙（隐仙石）的已获得与本周进度。
type DevilExpeditionMaterialDTO struct {
	Name    string `json:"name"`
	Total   int32  `json:"total"`
	Week    int32  `json:"week"`
	WeekMax int32  `json:"week_max"`
	Capped  bool   `json:"capped"`
}

// DevilExpeditionSoulDTO 表示单只魔神伙伴的魔灵已获得与本周进度。
type DevilExpeditionSoulDTO struct {
	RoleID   int32  `json:"role_id"`
	RoleName string `json:"role_name"`
	Total    int32  `json:"total"`
	Week     int32  `json:"week"`
	WeekMax  int32  `json:"week_max"`
	Capped   bool   `json:"capped"`
}

// DevilExpeditionSnapshot 表示单角色的魔界远征实时快照（100% 只读）。
type DevilExpeditionSnapshot struct {
	RoleID            string                     `json:"role_id"`
	CharacterName     string                     `json:"character_name,omitempty"`
	ActivityOpen      bool                       `json:"activity_open"`
	PanelOK           bool                       `json:"panel_ok"`
	PanelCached       bool                       `json:"panel_cached,omitempty"`
	PanelResult       uint8                      `json:"panel_result"`
	StatusText        string                     `json:"status_text"`
	TumoLingNum       int32                      `json:"tumoling_num"`
	TumoLingSource    string                     `json:"tumoling_source"`
	TumoLingCost      int32                      `json:"tumoling_cost"`
	PanelTumoLingNum  int32                      `json:"panel_tumoling_num"`
	FastTimes         int32                      `json:"fast_times"`
	LeftJoin          int32                      `json:"left_join"`
	YinYang           DevilExpeditionMaterialDTO `json:"yinyang"`
	Hermit            DevilExpeditionMaterialDTO `json:"hermit"`
	MonsterGodTotal   int32                      `json:"monster_god_total"`
	MonsterGodWeek    int32                      `json:"monster_god_week"`
	MonsterGodWeekMax int32                      `json:"monster_god_week_max"`
	MonsterGodCapped  bool                       `json:"monster_god_capped"`
	MonsterGods       []DevilExpeditionSoulDTO   `json:"monster_gods"`
	SyncedAt          string                     `json:"synced_at"`
}

// DevilExpeditionController 定义魔界远征实时只读查询接口。
type DevilExpeditionController interface {
	GetDevilExpedition(ctx context.Context, roleID string) (*DevilExpeditionSnapshot, error)
}

// SetDevilExpeditionController 注册魔界远征只读控制器。
func (s *Server) SetDevilExpeditionController(ctrl DevilExpeditionController) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.devilExpeditionCtrl = ctrl
}

func (s *Server) getDevilExpeditionController() DevilExpeditionController {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.devilExpeditionCtrl
}

func (s *Server) handleRoleDevilExpeditionGet(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getDevilExpeditionController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "魔界远征控制器未就绪"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	if roleID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少角色 ID"})
		return
	}
	snap, err := ctrl.GetDevilExpedition(r.Context(), roleID)
	if err != nil {
		switch {
		case errors.Is(err, ErrDevilExpeditionRoleNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, ErrDevilExpeditionNotConnected):
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return
	}
	writeJSON(w, http.StatusOK, snap)
}
