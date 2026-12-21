package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// ErrAnniversaryNotConnected 表示角色不在线，无法查询或操作周年签到。
var ErrAnniversaryNotConnected = errors.New("角色当前未在线，无法查询或操作周年签到")

// ErrAnniversaryRoleNotFound 表示角色不存在。
var ErrAnniversaryRoleNotFound = errors.New("未找到指定角色")

// ErrAnniversaryNotOpen 表示周年签到活动当前未开放。
var ErrAnniversaryNotOpen = errors.New("周年签到当前未开放")

// ErrAnniversaryAlreadyStarted 表示周年签到已锁定开启，无法再更改 4 档自选奖励。
var ErrAnniversaryAlreadyStarted = errors.New("周年签到已开启，所选奖励已锁定不可更改")

// AnniversaryAwardItemDTO 表示单条道具奖励展示信息。
type AnniversaryAwardItemDTO struct {
	ItemID  int32  `json:"item_id"`
	Name    string `json:"name"`
	ItemNum int32  `json:"item_num"`
}

// AnniversaryCandidateDTO 表示某档位的可选道具候选项。
type AnniversaryCandidateDTO struct {
	ItemID        int32  `json:"item_id"`
	Name          string `json:"name"`
	TotalAwardNum int32  `json:"total_award_num"`
	Description   string `json:"description,omitempty"`
}

// AnniversaryTierDTO 表示 4 档自选奖励中的单档完整信息（含服务端实时候选池）。
type AnniversaryTierDTO struct {
	AwardType        int8                      `json:"award_type"`
	TierName         string                    `json:"tier_name"`
	AwardTimes       int32                     `json:"award_times"`
	SelectedItemID   int32                     `json:"selected_item_id"`
	SelectedItemName string                    `json:"selected_item_name,omitempty"`
	NowAwardNum      int32                     `json:"now_award_num"`
	TotalAwardNum    int32                     `json:"total_award_num"`
	Candidates       []AnniversaryCandidateDTO `json:"candidates"`
}

// AnniversaryScrapOptionDTO 表示累签伙伴碎片候选项。
type AnniversaryScrapOptionDTO struct {
	ScrapItemID int32  `json:"scrap_item_id"`
	ItemName    string `json:"item_name"`
	RoleID      int32  `json:"role_id"`
	Num         int32  `json:"num"`
	LimitNum    int32  `json:"limit_num"`
	IsHaveRole  bool   `json:"is_have_role"`
}

// AnniversaryTotalAwardDTO 表示累签里程碑奖励条目。
type AnniversaryTotalAwardDTO struct {
	AwardTimesID int32                     `json:"award_times_id"`
	SignTimes    int32                     `json:"sign_times"`
	IsGet        bool                      `json:"is_get"`
	CanGet       bool                      `json:"can_get"`
	Awards       []AnniversaryAwardItemDTO `json:"awards"`
}

// AnniversarySignedDayDTO 表示单日已签记录。
type AnniversarySignedDayDTO struct {
	SignedInDate int32                     `json:"signed_in_date"`
	Awards       []AnniversaryAwardItemDTO `json:"awards"`
}

// AnniversarySignInSnapshot 表示单角色的周年签到实时快照（含 4 档可选奖池）。
type AnniversarySignInSnapshot struct {
	RoleID              string                      `json:"role_id"`
	CharacterName       string                      `json:"character_name,omitempty"`
	Open                bool                        `json:"open"`
	Started             bool                        `json:"started"`
	TotalSignedInCount  int                         `json:"total_signed_in_count"`
	RepairSignInCount   int                         `json:"repair_sign_in_count"`
	ChooseScrapItemID   int32                       `json:"choose_scrap_item_id"`
	ChooseScrapItemName string                      `json:"choose_scrap_item_name,omitempty"`
	NeedsScrapSelection bool                        `json:"needs_scrap_selection"`
	ScrapOptions        []AnniversaryScrapOptionDTO `json:"scrap_options"`
	Tiers               []AnniversaryTierDTO        `json:"tiers"`
	TotalAwards         []AnniversaryTotalAwardDTO  `json:"total_awards"`
	SignedInDays        []AnniversarySignedDayDTO   `json:"signed_in_days"`
	SyncedAt            string                      `json:"synced_at"`
}

// AnniversaryActionResult 表示选奖、选碎片或开启操作的结果。
type AnniversaryActionResult struct {
	OK       bool                       `json:"ok"`
	Message  string                     `json:"message"`
	Snapshot *AnniversarySignInSnapshot `json:"snapshot,omitempty"`
}

// AnniversarySignInController 定义周年签到实时查询、设置 4 档奖励与开启的控制面接口。
type AnniversarySignInController interface {
	GetAnniversarySignIn(ctx context.Context, roleID string) (*AnniversarySignInSnapshot, error)
	ChooseAnniversaryScrap(ctx context.Context, roleID string, scrapItemID int32) (*AnniversaryActionResult, error)
	SaveAnniversaryAwards(ctx context.Context, roleID string, awards map[int8]int32, start bool) (*AnniversaryActionResult, error)
}

// SetAnniversarySignInController 注册周年签到控制器。
func (s *Server) SetAnniversarySignInController(ctrl AnniversarySignInController) {
	s.mu.Lock()
	s.anniversaryCtrl = ctrl
	s.mu.Unlock()
}

func (s *Server) getAnniversarySignInController() AnniversarySignInController {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.anniversaryCtrl
}

func writeAnniversaryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrAnniversaryRoleNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrAnniversaryNotConnected):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrAnniversaryNotOpen), errors.Is(err, ErrAnniversaryAlreadyStarted):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func (s *Server) handleRoleAnniversarySignInGet(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getAnniversarySignInController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "anniversary sign-in controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	snap, err := ctrl.GetAnniversarySignIn(r.Context(), roleID)
	if err != nil {
		writeAnniversaryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRoleAnniversarySignInChooseScrap(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getAnniversarySignInController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "anniversary sign-in controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var req struct {
		ScrapItemID int32 `json:"scrap_item_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if req.ScrapItemID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "scrap_item_id must be positive"})
		return
	}
	res, err := ctrl.ChooseAnniversaryScrap(r.Context(), roleID, req.ScrapItemID)
	if err != nil {
		writeAnniversaryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRoleAnniversarySignInChooseAwards(w http.ResponseWriter, r *http.Request) {
	ctrl := s.getAnniversarySignInController()
	if ctrl == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "anniversary sign-in controller unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var req struct {
		Awards map[string]int32 `json:"awards"`
		Start  bool             `json:"start"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	awards := make(map[int8]int32, len(req.Awards))
	for k, v := range req.Awards {
		switch strings.TrimSpace(k) {
		case "1":
			awards[1] = v
		case "2":
			awards[2] = v
		case "3":
			awards[3] = v
		case "4":
			awards[4] = v
		}
	}
	res, err := ctrl.SaveAnniversaryAwards(r.Context(), roleID, awards, req.Start)
	if err != nil {
		writeAnniversaryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
