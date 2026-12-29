package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CultivationMetric 表示养成模块卡片中的单项核心指标。
type CultivationMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
	Tone  string `json:"tone,omitempty"` // "ok" | "accent" | "warn" | "muted"
}

// CultivationItem 表示养成模块卡片中的明细条目（如单件装备、单颗命格、单个五行之灵、单条灵契等）。
// CultivationAttrPill 表示带品质色阶的属性/状态胶囊（区分白/绿/蓝/紫/金/橙/红）。
type CultivationAttrPill struct {
	Text       string `json:"text"`
	SubText    string `json:"sub_text,omitempty"`    // 可选第二行拆解文案（如三围总加成的丹药/融合/丹魂拆解）
	Color      string `json:"color,omitempty"`       // "white" | "green" | "blue" | "purple" | "gold" | "orange" | "red" | "muted"
	ColorLabel string `json:"color_label,omitempty"` // "白" | "绿" | "蓝" | "紫" | "金" | "橙" | "红"
	IsMax      bool   `json:"is_max,omitempty"`      // 是否达到该品质属性满值
	Highlight  bool   `json:"highlight,omitempty"`   // 当前启用/使用中状态重点突出显示
	Badge      string `json:"badge,omitempty"`       // 右侧状态徽章（如「使用中」「当前启用」）
	Hint       string `json:"hint,omitempty"`        // 悬停说明（如精魄色阶占比与上限）
}

// CultivationSubSection 表示卡片内的结构化子区（如封灵共鸣、已激活精魄状态）。
type CultivationSubSection struct {
	Title   string                `json:"title"`
	Badge   string                `json:"badge,omitempty"`
	Summary string                `json:"summary,omitempty"`
	Layout  string                `json:"layout,omitempty"` // "" (默认子区容器) | "tiles" (无外框横向双行磁贴，与顶栏指标对齐)
	Pills   []CultivationAttrPill `json:"pills,omitempty"`
}

type CultivationItem struct {
	Title              string                `json:"title"`
	Subtitle           string                `json:"subtitle,omitempty"`
	Badge              string                `json:"badge,omitempty"`
	Detail             string                `json:"detail,omitempty"`
	BaseAttrsLabel     string                `json:"base_attrs_label,omitempty"`      // 如「装备属性」
	BaseAttrs          []string              `json:"base_attrs,omitempty"`            // 装备自身属性（与精魄/洗练属性区分开）
	Attrs              []string              `json:"attrs,omitempty"`                 // 纯文本属性胶囊（搜索与向后兼容）
	AttrPillsLabel     string                `json:"attr_pills_label,omitempty"`      // 如「精魄属性」
	AttrPills          []CultivationAttrPill `json:"attr_pills,omitempty"`            // 带颜色品质的属性胶囊（白/绿/蓝/紫/金/橙/红）
	AttrPillsEmptyHint string                `json:"attr_pills_empty_hint,omitempty"` // 精魄未激活等空状态提示
	Tone               string                `json:"tone,omitempty"`                  // "ok" | "accent" | "warn" | "muted"
	Quality            int                   `json:"quality,omitempty"`               // 1..6 品质色阶
}

// CultivationModuleCard 表示单个养成系统的标准化展示卡片。
type CultivationModuleCard struct {
	Key         string                  `json:"key"`
	Name        string                  `json:"name"`
	Group       string                  `json:"group"`  // "equip" | "inner" | "advanced" | "main_exclusive" | "team"
	Status      string                  `json:"status"` // "ok" | "not_open" | "unavailable"
	Badge       string                  `json:"badge,omitempty"`
	Summary     string                  `json:"summary"`
	Metrics     []CultivationMetric     `json:"metrics,omitempty"`
	SubSections []CultivationSubSection `json:"sub_sections,omitempty"`
	Items       []CultivationItem       `json:"items,omitempty"`
	Note        string                  `json:"note,omitempty"`
}

// RoleCultivationSnapshot 表示单角色（主角或指定伙伴）全量养成状态快照。
type RoleCultivationSnapshot struct {
	RoleID               string                  `json:"role_id"`
	CharacterName        string                  `json:"character_name"`
	PlayerID             int32                   `json:"player_id"`
	MainPlayerRoleID     int32                   `json:"main_player_role_id"`
	SelectedPlayerRoleID int32                   `json:"selected_player_role_id"`
	IsMainRole           bool                    `json:"is_main_role"`
	PartnerName          string                  `json:"partner_name"`
	GameRoleID           int32                   `json:"game_role_id"`
	JobName              string                  `json:"job_name"`
	Level                int32                   `json:"level"`
	Partners             []RolePartnerSummary    `json:"partners"`
	Modules              []CultivationModuleCard `json:"modules"`
	SyncedAt             string                  `json:"synced_at"`
	FromCache            bool                    `json:"from_cache,omitempty"`
	CachedAt             string                  `json:"cached_at,omitempty"`
	ExpiresAt            string                  `json:"expires_at,omitempty"`
	CacheTTLSec          int64                   `json:"cache_ttl_sec,omitempty"`
}

// RoleTeamSystemsSnapshot 表示账号全队共享养成系统快照。
type RoleTeamSystemsSnapshot struct {
	RoleID        string                  `json:"role_id"`
	CharacterName string                  `json:"character_name"`
	PlayerID      int32                   `json:"player_id"`
	Level         int32                   `json:"level"`
	Modules       []CultivationModuleCard `json:"modules"`
	SyncedAt      string                  `json:"synced_at"`
	FromCache     bool                    `json:"from_cache,omitempty"`
	CachedAt      string                  `json:"cached_at,omitempty"`
	ExpiresAt     string                  `json:"expires_at,omitempty"`
	CacheTTLSec   int64                   `json:"cache_ttl_sec,omitempty"`
}

// RoleCultivationInspector 可选扩展接口：提供单角色全量养成与全队共享系统只读快照。
type RoleCultivationInspector interface {
	GetRoleCultivation(ctx context.Context, roleID string, playerRoleID int32, forceRefresh bool) (*RoleCultivationSnapshot, error)
	GetRoleTeamSystems(ctx context.Context, roleID string, forceRefresh bool) (*RoleTeamSystemsSnapshot, error)
}

func (s *Server) handleRoleCultivationGet(w http.ResponseWriter, r *http.Request) {
	extendInspectorWriteDeadline(w, 45*time.Second)
	insp := s.getRoleInspector()
	cult, ok := insp.(RoleCultivationInspector)
	if !ok || cult == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "role cultivation inspector unavailable"})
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
	snap, err := cult.GetRoleCultivation(r.Context(), roleID, playerRoleID, forceRefresh)
	if err != nil {
		writeInspectorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRoleTeamSystemsGet(w http.ResponseWriter, r *http.Request) {
	extendInspectorWriteDeadline(w, 45*time.Second)
	insp := s.getRoleInspector()
	cult, ok := insp.(RoleCultivationInspector)
	if !ok || cult == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "team systems inspector unavailable"})
		return
	}
	roleID := strings.TrimSpace(r.PathValue("roleID"))
	forceRefresh := isTruthyRefreshParam(r)
	snap, err := cult.GetRoleTeamSystems(r.Context(), roleID, forceRefresh)
	if err != nil {
		writeInspectorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}
