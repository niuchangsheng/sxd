package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrInspectorRoleNotFound 表示目标角色不在当前节点的托管会话中。
	ErrInspectorRoleNotFound = errors.New("未找到该角色会话")
	// ErrInspectorNotConnected 表示目标角色当前未处于在线激活状态。
	ErrInspectorNotConnected = errors.New("角色当前未在线，无法实时查询")
)

// RoleStuntInfo 描述角色当前佩戴的绝技信息（对应官方 RoleStuntData.Stunts）。
type RoleStuntInfo struct {
	ID          int32  `json:"id"`
	Name        string `json:"name"`
	ShortName   string `json:"short_name,omitempty"`
	Description string `json:"description"`
}

// RoleSuperNaturalInfo 描述角色已佩戴的神通条目（对应官方 SuperNaturalType.DataSuperNatural）。
type RoleSuperNaturalInfo struct {
	ID          int32  `json:"id"`
	Name        string `json:"name"`
	Level       int    `json:"level,omitempty"`
	Description string `json:"description"`
}

// RoleAttrItem 描述游戏内「详细属性」面板中的单项属性（总值 + 基础值 + 加成拆解 + 官方说明）。
type RoleAttrItem struct {
	AttrID    int32  `json:"attr_id"`
	Seq       int    `json:"seq"`
	Name      string `json:"name"`
	ShortName string `json:"short_name,omitempty"`
	Desc      string `json:"desc,omitempty"`
	ShowType  int    `json:"show_type"`
	AddType   int    `json:"add_type"`
	TotalVal  int64  `json:"total_val"`
	BaseVal   int64  `json:"base_val"`
	ExtraVal  int64  `json:"extra_val"`
	TotalText string `json:"total_text"`
	BaseText  string `json:"base_text"`
	ExtraText string `json:"extra_text"`
}

// RoleAttrCategoryGroup 描述游戏内「详细属性」面板的 6 大官方属性分组。
type RoleAttrCategoryGroup struct {
	ID       int            `json:"id"`
	Name     string         `json:"name"`
	Sign     string         `json:"sign"`
	ShowType int            `json:"show_type"`
	Attrs    []RoleAttrItem `json:"attrs"`
}

// RolePartnerSummary 描述 Mod 5/2 返回的本账号角色与伙伴摘要列表（用于切换查看主角/伙伴）。
type RolePartnerSummary struct {
	PlayerRoleID int32  `json:"player_role_id"`
	GameRoleID   int32  `json:"game_role_id"`
	Name         string `json:"name"`
	Level        int16  `json:"level"`
	JobID        int32  `json:"job_id"`
	JobName      string `json:"job_name"`
	IsMain       bool   `json:"is_main"`
	DeployState  string `json:"deploy_state"` // "active" | "replace" | "idle"
	WuLi         int32  `json:"wuli"`
	JueJi        int32  `json:"jueji"`
	FaShu        int32  `json:"fashu"`
	FatePower    int32  `json:"fate_power"`
}

// RoleDetailSnapshot 对应游戏内「主角详细属性页面」(Mod 5/2 + Mod 5/20) 的完整实时快照。
type RoleDetailSnapshot struct {
	RoleID               string                  `json:"role_id"`
	CharacterName        string                  `json:"character_name"`
	PlayerID             int32                   `json:"player_id"`
	MainPlayerRoleID     int32                   `json:"main_player_role_id"`
	SelectedPlayerRoleID int32                   `json:"selected_player_role_id"`
	IsMainRole           bool                    `json:"is_main_role"`
	PartnerName          string                  `json:"partner_name"`
	GameRoleID           int32                   `json:"game_role_id"`
	JobID                int32                   `json:"job_id"`
	JobName              string                  `json:"job_name"`
	Level                int32                   `json:"level"`
	VIP                  int                     `json:"vip"`
	BecomeImmortalLevel  int16                   `json:"become_immortal_level"`
	ImmortalRealmName    string                  `json:"immortal_realm_name,omitempty"`
	FactionName          string                  `json:"faction_name,omitempty"`
	SportRanking         int32                   `json:"sport_ranking"`
	Fame                 int32                   `json:"fame"`
	FlowerCount          int32                   `json:"flower_count"`
	Exp                  int64                   `json:"exp"`
	ExpMax               int64                   `json:"exp_max"`
	WuLi                 int32                   `json:"wuli"`
	JueJi                int32                   `json:"jueji"`
	FaShu                int32                   `json:"fashu"`
	FatePower            int32                   `json:"fate_power"`
	CombatPower          int64                   `json:"combat_power,omitempty"`
	ArtifactLevel        int32                   `json:"artifact_level"`
	ArtifactStage        int32                   `json:"artifact_stage"`
	IsPass               bool                    `json:"is_pass"`
	Stunt                *RoleStuntInfo          `json:"stunt,omitempty"`
	SuperNaturals        []RoleSuperNaturalInfo  `json:"supernaturals"`
	Categories           []RoleAttrCategoryGroup `json:"categories"`
	Partners             []RolePartnerSummary    `json:"partners"`
	SyncedAt             string                  `json:"synced_at"`
	FromCache            bool                    `json:"from_cache,omitempty"`
	CachedAt             string                  `json:"cached_at,omitempty"`
	ExpiresAt            string                  `json:"expires_at,omitempty"`
	CacheTTLSec          int64                   `json:"cache_ttl_sec,omitempty"`
}

// RoleResourceWallet 角色基础货币与体力快照（展示在资源总览页顶部）。
type RoleResourceWallet struct {
	Level        int   `json:"level"`
	VIP          int   `json:"vip"`
	Coins        int64 `json:"coins"`
	Ingots       int64 `json:"ingots"`
	Stamina      int   `json:"stamina"`
	MaxStamina   int   `json:"max_stamina"`
	ExtraStamina int   `json:"extra_stamina"`
	StateSource  int64 `json:"state_source"`
}

// RoleResourceCategorySummary 资源总览 3 大分类统计汇总。
type RoleResourceCategorySummary struct {
	Type       int    `json:"type"`
	Name       string `json:"name"`
	TotalCount int    `json:"total_count"`
	OpenCount  int    `json:"open_count"`
	OwnedCount int    `json:"owned_count"`
}

// RoleResourceItem 对应游戏内「资源总览」(Mod 556/1) 的单项资源记录。
type RoleResourceItem struct {
	ItemID       int32  `json:"item_id"`
	Name         string `json:"name"`
	Type         int    `json:"type"`
	CategoryName string `json:"category_name"`
	Sort         int    `json:"sort"`
	Quantity     int32  `json:"quantity"`
	IsFunOpen    bool   `json:"is_fun_open"`
	UnlockHint   string `json:"unlock_hint,omitempty"`
	Quality      int    `json:"quality"`
	Description  string `json:"description,omitempty"`
}

// RoleResourcesSnapshot 对应游戏内「资源总览页面」(Mod 556/1) 的完整实时快照。
type RoleResourcesSnapshot struct {
	RoleID        string                        `json:"role_id"`
	CharacterName string                        `json:"character_name"`
	Wallet        RoleResourceWallet            `json:"wallet"`
	Categories    []RoleResourceCategorySummary `json:"categories"`
	Items         []RoleResourceItem            `json:"items"`
	TotalCount    int                           `json:"total_count"`
	OpenCount     int                           `json:"open_count"`
	OwnedCount    int                           `json:"owned_count"`
	SyncedAt      string                        `json:"synced_at"`
	FromCache     bool                          `json:"from_cache,omitempty"`
	CachedAt      string                        `json:"cached_at,omitempty"`
	ExpiresAt     string                        `json:"expires_at,omitempty"`
	CacheTTLSec   int64                         `json:"cache_ttl_sec,omitempty"`
}

// RoleDetailHistoryRecord 表示持久化存储的一条角色属性历史快照（用于成长对比）。
type RoleDetailHistoryRecord struct {
	ID         string              `json:"id"`
	RoleID     string              `json:"role_id"`
	Label      string              `json:"label"`
	Kind       string              `json:"kind"` // "auto" | "manual"
	CapturedAt string              `json:"captured_at"`
	Snapshot   *RoleDetailSnapshot `json:"snapshot"`
}

// RoleInspector 定义主角详细属性与资源总览的实时只读查询接口。
type RoleInspector interface {
	GetRoleDetail(ctx context.Context, roleID string, playerRoleID int32, forceRefresh bool) (*RoleDetailSnapshot, error)
	GetRoleResources(ctx context.Context, roleID string, forceRefresh bool) (*RoleResourcesSnapshot, error)
}

// RoleDetailHistoryController 可选扩展接口：提供角色详细属性历史快照的列表、保存与删除。
type RoleDetailHistoryController interface {
	ListRoleDetailSnapshots(roleID string) ([]RoleDetailHistoryRecord, error)
	CreateRoleDetailSnapshot(ctx context.Context, roleID string, playerRoleID int32, label string, forceRefresh bool) (*RoleDetailHistoryRecord, error)
	DeleteRoleDetailSnapshot(roleID, snapshotID string) error
}

// SetRoleInspector 注册角色详细属性与资源总览查询控制器。
func (s *Server) SetRoleInspector(insp RoleInspector) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roleInspector = insp
}

func (s *Server) getRoleInspector() RoleInspector {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.roleInspector
}

func extendInspectorWriteDeadline(w http.ResponseWriter, d time.Duration) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(d))
}

func (s *Server) handleRoleDetailGet(w http.ResponseWriter, r *http.Request) {
	extendInspectorWriteDeadline(w, 45*time.Second)
	insp := s.getRoleInspector()
	if insp == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role inspector unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var playerRoleID int32
	if raw := strings.TrimSpace(r.URL.Query().Get("player_role_id")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player_role_id"})
			return
		}
		playerRoleID = int32(parsed)
	}
	forceRefresh := isTruthyRefreshParam(r)
	snap, err := insp.GetRoleDetail(r.Context(), roleID, playerRoleID, forceRefresh)
	if err != nil {
		writeInspectorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRoleResourcesGet(w http.ResponseWriter, r *http.Request) {
	extendInspectorWriteDeadline(w, 30*time.Second)
	insp := s.getRoleInspector()
	if insp == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role inspector unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	forceRefresh := isTruthyRefreshParam(r)
	snap, err := insp.GetRoleResources(r.Context(), roleID, forceRefresh)
	if err != nil {
		writeInspectorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRoleDetailSnapshotsList(w http.ResponseWriter, r *http.Request) {
	insp := s.getRoleInspector()
	hist, ok := insp.(RoleDetailHistoryController)
	if !ok || hist == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role detail history unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	list, err := hist.ListRoleDetailSnapshots(roleID)
	if err != nil {
		writeInspectorError(w, err)
		return
	}
	if list == nil {
		list = []RoleDetailHistoryRecord{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleRoleDetailSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	extendInspectorWriteDeadline(w, 45*time.Second)
	insp := s.getRoleInspector()
	hist, ok := insp.(RoleDetailHistoryController)
	if !ok || hist == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role detail history unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	var req struct {
		Label        string `json:"label"`
		PlayerRoleID int32  `json:"player_role_id"`
		Refresh      bool   `json:"refresh"`
	}
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
	}
	if req.PlayerRoleID < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player_role_id"})
		return
	}
	rec, err := hist.CreateRoleDetailSnapshot(r.Context(), roleID, req.PlayerRoleID, req.Label, req.Refresh)
	if err != nil {
		writeInspectorError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleRoleDetailSnapshotDelete(w http.ResponseWriter, r *http.Request) {
	insp := s.getRoleInspector()
	hist, ok := insp.(RoleDetailHistoryController)
	if !ok || hist == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role detail history unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	snapID := strings.TrimSpace(r.PathValue("snapshotID"))
	if snapID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "snapshot id required"})
		return
	}
	if err := hist.DeleteRoleDetailSnapshot(roleID, snapID); err != nil {
		writeInspectorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "id": snapID})
}

func isTruthyRefreshParam(r *http.Request) bool {
	q := r.URL.Query()
	for _, key := range []string{"refresh", "force"} {
		v := strings.ToLower(strings.TrimSpace(q.Get(key)))
		if v == "1" || v == "true" || v == "yes" {
			return true
		}
	}
	return false
}

func writeInspectorError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrInspectorRoleNotFound):
		code = http.StatusNotFound
	case errors.Is(err, ErrInspectorNotConnected):
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
