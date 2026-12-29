package app

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/paths"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

var flashTagRegexp = regexp.MustCompile(`</?(?:[a-zA-Z]+|font[^>]*)>`)

// sanitizeGameText 清洗游戏静态表中的 Flash 富文本占位符（如 [n]/[-n] 换行符、<y>/<r>/<g> 颜色标签）。
func sanitizeGameText(raw string) string {
	if raw == "" {
		return ""
	}
	cleaned := strings.ReplaceAll(raw, "[-n]", "\n")
	cleaned = strings.ReplaceAll(cleaned, "[n]", "\n")
	cleaned = flashTagRegexp.ReplaceAllString(cleaned, "")
	return strings.TrimSpace(cleaned)
}

const (
	// 终局高战区服 (如 s0) 的 Mod 5/2 角色列表在服务端计算全队 8 伙伴属性实测耗时 6~8 秒，
	// 必须给足 12 秒单包超时，避免刚到 6 秒就超时回退 5/14 触发二次等待与丢伙伴摘要。
	roleInspectorCallTimeout = 12 * time.Second
	roleListReuseTTL         = 5 * time.Minute
	inspectorFlightTimeout   = 40 * time.Second
)

type inspectorFlightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// inspectorSingleflight 对同一角色同维度的并发只读拉取做在途合并，避免多个 HTTP 请求在单条 TCP 连接上
// 重复发送 Mod 5/2 等重型查询引发 FIFO 排队放大与超时雪崩。
type inspectorSingleflight[T any] struct {
	mu    sync.Mutex
	calls map[string]*inspectorFlightCall[T]
}

func (g *inspectorSingleflight[T]) do(ctx context.Context, key string, fn func(context.Context) (T, error)) (T, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*inspectorFlightCall[T])
	}
	if existing, ok := g.calls[key]; ok {
		g.mu.Unlock()
		select {
		case <-existing.done:
			return existing.val, existing.err
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
	call := &inspectorFlightCall[T]{done: make(chan struct{})}
	g.calls[key] = call
	g.mu.Unlock()

	go func() {
		runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), inspectorFlightTimeout)
		defer cancel()
		call.val, call.err = fn(runCtx)
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(call.done)
	}()

	select {
	case <-call.done:
		return call.val, call.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

type cachedRoleListEntry struct {
	list      *protocol.RoleListResponse
	expiresAt time.Time
}

// RoleDetailController 实现 web.RoleInspector：提供主角详细属性（Mod 5/2 + 5/20）与资源总览（Mod 556/1）的纯只读实时查询。
type RoleDetailController struct {
	sessions          *SessionManager
	dictRepo          dictionary.Repository
	cache             *roleInspectorCache
	history           *roleDetailHistoryStore
	roleListMu        sync.RWMutex
	roleListCache     map[string]cachedRoleListEntry
	roleListFlight    inspectorSingleflight[*protocol.RoleListResponse]
	detailFlight      inspectorSingleflight[*web.RoleDetailSnapshot]
	cultivationFlight inspectorSingleflight[*web.RoleCultivationSnapshot]
	teamFlight        inspectorSingleflight[*web.RoleTeamSystemsSnapshot]
}

func (c *RoleDetailController) getFreshRoleList(roleID string) *protocol.RoleListResponse {
	c.roleListMu.RLock()
	defer c.roleListMu.RUnlock()
	if c.roleListCache == nil {
		return nil
	}
	e, ok := c.roleListCache[roleID]
	if !ok || e.list == nil || time.Now().After(e.expiresAt) {
		return nil
	}
	return e.list
}

func (c *RoleDetailController) putFreshRoleList(roleID string, list *protocol.RoleListResponse) {
	if list == nil {
		return
	}
	c.roleListMu.Lock()
	defer c.roleListMu.Unlock()
	if c.roleListCache == nil {
		c.roleListCache = make(map[string]cachedRoleListEntry)
	}
	c.roleListCache[roleID] = cachedRoleListEntry{
		list:      list,
		expiresAt: time.Now().Add(roleListReuseTTL),
	}
}

func (c *RoleDetailController) getOrFetchRoleList(
	ctx context.Context,
	roleID string,
	forceRefresh bool,
	fetcher func(context.Context) (*protocol.RoleListResponse, error),
) (*protocol.RoleListResponse, int64, error) {
	if !forceRefresh {
		if cached := c.getFreshRoleList(roleID); cached != nil {
			return cached, 0, nil
		}
	}
	t0 := time.Now()
	list, err := c.roleListFlight.do(ctx, roleID, func(runCtx context.Context) (*protocol.RoleListResponse, error) {
		if !forceRefresh {
			if cached := c.getFreshRoleList(roleID); cached != nil {
				return cached, nil
			}
		}
		got, fetchErr := fetcher(runCtx)
		if fetchErr != nil {
			return nil, fetchErr
		}
		if got != nil {
			c.putFreshRoleList(roleID, got)
		}
		return got, nil
	})
	return list, time.Since(t0).Milliseconds(), err
}

// NewRoleDetailController 创建角色详细属性与资源总览查询控制器（默认启用 1 天本地磁盘缓存）。
func NewRoleDetailController(sessions *SessionManager, dictRepo dictionary.Repository) *RoleDetailController {
	return NewRoleDetailControllerWithCache(
		sessions,
		dictRepo,
		paths.RuntimeFile("role_inspector_cache.json"),
		DefaultRoleInspectorCacheTTL,
	)
}

// NewRoleDetailControllerWithCache 创建可自定义缓存路径与过期时间的查询控制器。
func NewRoleDetailControllerWithCache(
	sessions *SessionManager,
	dictRepo dictionary.Repository,
	cachePath string,
	cacheTTL time.Duration,
) *RoleDetailController {
	return &RoleDetailController{
		sessions: sessions,
		dictRepo: dictRepo,
		cache:    newRoleInspectorCache(cachePath, cacheTTL),
		history:  newRoleDetailHistoryStore(roleDetailHistoryPathFromCache(cachePath)),
	}
}

func (c *RoleDetailController) lookupActiveSession(roleID string) (*client.RoleSession, error) {
	if c.sessions == nil {
		return nil, fmt.Errorf("%w: %s", web.ErrInspectorRoleNotFound, roleID)
	}
	sess, ok := c.sessions.GetSession(roleID)
	if !ok || sess == nil {
		return nil, fmt.Errorf("%w: %s", web.ErrInspectorRoleNotFound, roleID)
	}
	if sess.State() != client.StateActive {
		return nil, fmt.Errorf("%w (%s 当前状态: %s)", web.ErrInspectorNotConnected, roleID, sess.State().String())
	}
	return sess, nil
}

// GetRoleDetail 实时拉取角色列表 (Mod 5/2) 与新版战斗详细属性 (Mod 5/20)，返回与游戏内「详细属性」完全对应的快照。
// 当 requestedPlayerRoleID == 0 时默认查询主角；也可传入伙伴 player_role_id 切换查看伙伴详细属性。
func (c *RoleDetailController) GetRoleDetail(ctx context.Context, roleID string, requestedPlayerRoleID int32, forceRefresh bool) (*web.RoleDetailSnapshot, error) {
	if !forceRefresh && c.cache != nil {
		if cached, ok := c.cache.GetDetail(roleID, requestedPlayerRoleID); ok {
			if c.history != nil && cached.IsMainRole {
				c.history.EnsureDailyAuto(roleID, cached)
			}
			return cached, nil
		}
	}
	flightKey := fmt.Sprintf("%s:%d", roleID, requestedPlayerRoleID)
	return c.detailFlight.do(ctx, flightKey, func(runCtx context.Context) (*web.RoleDetailSnapshot, error) {
		return c.fetchRoleDetailLive(runCtx, roleID, requestedPlayerRoleID, forceRefresh)
	})
}

func (c *RoleDetailController) fetchRoleDetailLive(ctx context.Context, roleID string, requestedPlayerRoleID int32, forceRefresh bool) (*web.RoleDetailSnapshot, error) {
	if !forceRefresh && c.cache != nil {
		if cached, ok := c.cache.GetDetail(roleID, requestedPlayerRoleID); ok {
			if c.history != nil && cached.IsMainRole {
				c.history.EnsureDailyAuto(roleID, cached)
			}
			return cached, nil
		}
	}
	startAt := time.Now()
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}
	ps := sess.GetPlayerState()

	// 1. 拉取角色与伙伴摘要列表 (Mod 5/2)：
	//    通过按 roleID 维度的 roleListFlight 合并并发 Mod 5/2（例如前端缓存过期时 /detail?player_role_id=0
	//    与 /cultivation?player_role_id=101 同毫秒并发），并复用 5 分钟内的内存 roleList。
	var roleList *protocol.RoleListResponse
	var mod52Ms int64
	if ps.PlayerID > 0 {
		var callErr error
		roleList, mod52Ms, callErr = c.getOrFetchRoleList(ctx, roleID, forceRefresh, func(runCtx context.Context) (*protocol.RoleListResponse, error) {
			qCtx, cancel := context.WithTimeout(runCtx, roleInspectorCallTimeout)
			defer cancel()
			resp, err := sess.Call(qCtx, protocol.BuildGetRoleListPacket(ps.PlayerID), protocol.ActionIDRoleGetRoleList)
			if err != nil {
				return nil, err
			}
			if resp == nil {
				return nil, nil
			}
			parsed, parseErr := protocol.ParseRoleListResponse(resp.Payload)
			if parseErr != nil {
				slog.Warn("解析角色列表失败 (Mod 5/2)", "role_id", roleID, "payload_len", len(resp.Payload), "error", parseErr)
				return nil, parseErr
			}
			return parsed, nil
		})
		if callErr != nil {
			slog.Warn("查询角色列表失败 (Mod 5/2)", "role_id", roleID, "player_id", ps.PlayerID, "elapsed_ms", mod52Ms, "error", callErr)
		}
	}

	// 若 Mod 5/2 未返回角色列表，兜底调用 Mod 5/14 (get_all_role_list) 获取主角 player_role_id
	var fallbackMainPRID int32
	if roleList == nil || (roleList.MainPlayerRoleID == 0 && len(roleList.Roles) == 0) {
		qCtx, cancel := context.WithTimeout(ctx, roleInspectorCallTimeout)
		resp, callErr := sess.Call(qCtx, protocol.BuildGetAllRoleListPacket(), protocol.ActionIDRoleGetAllRoleList)
		cancel()
		if callErr == nil && resp != nil {
			if allRoles, parseErr := protocol.ParseAllRoleListResponse(resp.Payload); parseErr == nil && len(allRoles) > 0 {
				for _, r := range allRoles {
					if protocol.MainRoleIDs[r.RoleID] {
						fallbackMainPRID = r.PlayerRoleID
						break
					}
				}
				if fallbackMainPRID == 0 {
					fallbackMainPRID = allRoles[0].PlayerRoleID
				}
			}
		}
	}

	if fallbackMainPRID == 0 && ps.MainPlayerRoleID > 0 {
		fallbackMainPRID = ps.MainPlayerRoleID
	}
	mainPRID := resolveMainPlayerRoleID(roleList, fallbackMainPRID)
	targetPRID := requestedPlayerRoleID
	if targetPRID <= 0 {
		targetPRID = mainPRID
	}
	if targetPRID <= 0 {
		return nil, fmt.Errorf("未能定位主角 player_role_id，请稍后重试")
	}

	// 2. 拉取新版详细属性 (Mod 5/20 get_role_war_attribute_new)
	wCtx, wCancel := context.WithTimeout(ctx, roleInspectorCallTimeout)
	serverName := ps.FullServerName
	warResp, err := sess.Call(wCtx, protocol.BuildGetRoleWarAttrNewPacket(serverName, targetPRID), protocol.ActionIDRoleGetWarAttrNew)
	wCancel()
	if err != nil {
		return nil, fmt.Errorf("查询角色详细属性失败: %w", err)
	}
	if warResp == nil {
		return nil, fmt.Errorf("查询角色详细属性返回空响应")
	}
	warAttr, err := protocol.ParseRoleWarAttrNewResponse(warResp.Payload)
	if err != nil {
		return nil, fmt.Errorf("解析角色详细属性失败: %w", err)
	}

	if ps.CombatPower <= 0 && (targetPRID == mainPRID || protocol.MainRoleIDs[warAttr.RoleID]) {
		gaCtx, gaCancel := context.WithTimeout(ctx, 4*time.Second)
		if gaResp, gaErr := sess.Call(gaCtx, protocol.BuildGameAssistantInfoPacket(), protocol.ActionIDGameAssistantInfo); gaErr == nil && gaResp != nil {
			if ga, pErr := protocol.ParseGameAssistantInfo(gaResp.Payload); pErr == nil && ga != nil && ga.CombatPower > 0 {
				ps.CombatPower = ga.CombatPower
			}
		}
		gaCancel()
	}
	snap := buildRoleDetailSnapshot(roleID, ps, roleList, warAttr, mainPRID, targetPRID)
	if c.cache != nil {
		c.cache.PutDetail(roleID, requestedPlayerRoleID, snap)
	}
	if c.history != nil && snap.IsMainRole {
		c.history.EnsureDailyAuto(roleID, snap)
	}
	if totalMs := time.Since(startAt).Milliseconds(); totalMs >= 2000 {
		slog.Info("角色详细属性实时拉取完成",
			"role_id", roleID,
			"player_role_id", targetPRID,
			"force_refresh", forceRefresh,
			"mod5_2_ms", mod52Ms,
			"total_ms", totalMs,
		)
	}
	return snap, nil
}

// ListRoleDetailSnapshots 返回指定角色的所有历史属性快照（按时间倒序）。
func (c *RoleDetailController) ListRoleDetailSnapshots(roleID string) ([]web.RoleDetailHistoryRecord, error) {
	if strings.TrimSpace(roleID) == "" {
		return nil, fmt.Errorf("%w: empty role_id", web.ErrInspectorRoleNotFound)
	}
	if c.history == nil {
		return []web.RoleDetailHistoryRecord{}, nil
	}
	list := c.history.List(roleID)
	if len(list) == 0 && c.cache != nil {
		if cached, ok := c.cache.GetDetail(roleID, 0); ok && cached.IsMainRole {
			c.history.EnsureDailyAuto(roleID, cached)
			list = c.history.List(roleID)
		}
	}
	return list, nil
}

// CreateRoleDetailSnapshot 采集并持久化一条手动命名的角色详细属性快照。
func (c *RoleDetailController) CreateRoleDetailSnapshot(
	ctx context.Context,
	roleID string,
	playerRoleID int32,
	label string,
	forceRefresh bool,
) (*web.RoleDetailHistoryRecord, error) {
	snap, err := c.GetRoleDetail(ctx, roleID, playerRoleID, forceRefresh)
	if err != nil {
		return nil, err
	}
	if c.history == nil {
		return nil, fmt.Errorf("role detail history store unavailable")
	}
	rec := c.history.SaveManual(roleID, label, snap)
	if rec == nil {
		return nil, fmt.Errorf("failed to save snapshot")
	}
	return rec, nil
}

// DeleteRoleDetailSnapshot 删除指定角色的历史属性快照。
func (c *RoleDetailController) DeleteRoleDetailSnapshot(roleID, snapshotID string) error {
	if c.history == nil || !c.history.Delete(roleID, snapshotID) {
		return fmt.Errorf("%w: snapshot %s", web.ErrInspectorRoleNotFound, snapshotID)
	}
	return nil
}

func resolveMainPlayerRoleID(roleList *protocol.RoleListResponse, fallback int32) int32 {
	if roleList != nil {
		if roleList.MainPlayerRoleID > 0 {
			return roleList.MainPlayerRoleID
		}
		for _, r := range roleList.Roles {
			if protocol.MainRoleIDs[r.RoleID] {
				return r.PlayerRoleID
			}
		}
		if len(roleList.Roles) > 0 {
			return roleList.Roles[0].PlayerRoleID
		}
	}
	return fallback
}

func deployStateString(code uint8) string {
	switch code {
	case protocol.RoleDeployActive:
		return "active"
	case protocol.RoleDeployReplace:
		return "replace"
	default:
		return "idle"
	}
}

func deploySortRank(state string, isMain bool) int {
	if isMain {
		return 0
	}
	switch state {
	case "active":
		return 1
	case "replace":
		return 2
	default:
		return 3
	}
}

func buildRoleDetailSnapshot(
	roleID string,
	ps client.PlayerState,
	roleList *protocol.RoleListResponse,
	warAttr *protocol.RoleWarAttrNewResponse,
	mainPRID int32,
	targetPRID int32,
) *web.RoleDetailSnapshot {
	charName := strings.TrimSpace(ps.OriginNickName)
	snap := &web.RoleDetailSnapshot{
		RoleID:               roleID,
		CharacterName:        charName,
		PlayerID:             ps.PlayerID,
		MainPlayerRoleID:     mainPRID,
		SelectedPlayerRoleID: targetPRID,
		IsMainRole:           targetPRID == mainPRID || protocol.MainRoleIDs[warAttr.RoleID],
		GameRoleID:           warAttr.RoleID,
		JobID:                warAttr.RoleJobID,
		JobName:              protocol.LookupRoleJobName(warAttr.RoleJobID),
		Level:                warAttr.RoleLevel,
		VIP:                  ps.VIP,
		ArtifactLevel:        warAttr.ArtifactLevel,
		IsPass:               warAttr.IsPass,
		SuperNaturals:        []web.RoleSuperNaturalInfo{},
		Partners:             []web.RolePartnerSummary{},
		SyncedAt:             time.Now().Format(time.RFC3339),
	}
	if warAttr.ArtifactLevel > 0 {
		snap.ArtifactStage = (warAttr.ArtifactLevel + 9) / 10
	}
	if snap.Level <= 0 && ps.Level > 0 {
		snap.Level = int32(ps.Level)
	}

	var matchedRole *protocol.RoleListEntry
	if roleList != nil {
		if roleList.PlayerID > 0 {
			snap.PlayerID = roleList.PlayerID
		}
		snap.FactionName = strings.TrimSpace(roleList.FactionName)
		snap.SportRanking = roleList.SportRanking
		snap.Fame = roleList.Fame
		snap.FlowerCount = roleList.FlowerCount
		snap.BecomeImmortalLevel = roleList.BecomeImmortalLevel
		snap.ImmortalRealmName = protocol.LookupImmortalRealmName(roleList.BecomeImmortalLevel)

		partners := make([]web.RolePartnerSummary, 0, len(roleList.Roles))
		for i := range roleList.Roles {
			r := &roleList.Roles[i]
			isMain := r.PlayerRoleID == mainPRID || protocol.MainRoleIDs[r.RoleID]
			displayName := strings.TrimSpace(r.Name)
			if displayName == "" && isMain {
				displayName = charName
			}
			ds := deployStateString(r.IsDeploy)
			partners = append(partners, web.RolePartnerSummary{
				PlayerRoleID: r.PlayerRoleID,
				GameRoleID:   r.RoleID,
				Name:         displayName,
				Level:        r.Level,
				JobID:        int32(r.JobID),
				JobName:      protocol.LookupRoleJobName(int32(r.JobID)),
				IsMain:       isMain,
				DeployState:  ds,
				WuLi:         r.WuLi,
				JueJi:        r.JueJi,
				FaShu:        r.FaShu,
				FatePower:    r.FatePower,
			})
			if r.PlayerRoleID == targetPRID {
				matchedRole = r
			}
		}
		sort.SliceStable(partners, func(i, j int) bool {
			ri := deploySortRank(partners[i].DeployState, partners[i].IsMain)
			rj := deploySortRank(partners[j].DeployState, partners[j].IsMain)
			if ri != rj {
				return ri < rj
			}
			if partners[i].Level != partners[j].Level {
				return partners[i].Level > partners[j].Level
			}
			return partners[i].PlayerRoleID < partners[j].PlayerRoleID
		})
		snap.Partners = partners
	}

	if snap.IsMainRole && ps.CombatPower > 0 {
		snap.CombatPower = ps.CombatPower
	}
	if matchedRole != nil {
		snap.PartnerName = strings.TrimSpace(matchedRole.Name)
		snap.Exp = matchedRole.Exp
		snap.ExpMax = matchedRole.ExpMax
		snap.WuLi = matchedRole.WuLi
		snap.JueJi = matchedRole.JueJi
		snap.FaShu = matchedRole.FaShu
		snap.FatePower = matchedRole.FatePower
		if snap.JobID == 0 && matchedRole.JobID > 0 {
			snap.JobID = int32(matchedRole.JobID)
			snap.JobName = protocol.LookupRoleJobName(snap.JobID)
		}
		if snap.Level == 0 && matchedRole.Level > 0 {
			snap.Level = int32(matchedRole.Level)
		}
	}
	if snap.PartnerName == "" {
		if snap.IsMainRole && charName != "" {
			snap.PartnerName = charName
		} else {
			snap.PartnerName = fmt.Sprintf("角色 #%d", targetPRID)
		}
	}
	if snap.CharacterName == "" && snap.IsMainRole {
		snap.CharacterName = snap.PartnerName
	}

	// 解析绝技 (Stunt)
	stuntID := warAttr.StuntID
	if stuntID <= 0 && matchedRole != nil && matchedRole.RoleStuntID > 0 {
		stuntID = int32(matchedRole.RoleStuntID)
	}
	if stuntID > 0 {
		if def, ok := protocol.RoleStuntCatalog[stuntID]; ok {
			snap.Stunt = &web.RoleStuntInfo{
				ID:          stuntID,
				Name:        def.Name,
				ShortName:   def.ShortName,
				Description: sanitizeGameText(def.Description),
			}
		} else {
			snap.Stunt = &web.RoleStuntInfo{
				ID:   stuntID,
				Name: fmt.Sprintf("绝技 #%d", stuntID),
			}
		}
	}

	// 解析已佩戴神通列表 (SuperNaturals)
	snIDs := warAttr.WearOnSuperNaturalIDs
	if len(snIDs) == 0 && matchedRole != nil && len(matchedRole.WearOnSuperNaturalIDs) > 0 {
		snIDs = matchedRole.WearOnSuperNaturalIDs
	}
	seenSN := make(map[int32]bool, len(snIDs))
	for _, rawID := range snIDs {
		snID := int32(rawID)
		if snID <= 0 || seenSN[snID] {
			continue
		}
		seenSN[snID] = true
		if def, ok := protocol.SuperNaturalCatalog[snID]; ok {
			snap.SuperNaturals = append(snap.SuperNaturals, web.RoleSuperNaturalInfo{
				ID:          snID,
				Name:        def.Name,
				Level:       def.Level,
				Description: sanitizeGameText(def.Description),
			})
		} else {
			snap.SuperNaturals = append(snap.SuperNaturals, web.RoleSuperNaturalInfo{
				ID:   snID,
				Name: fmt.Sprintf("神通 #%d", snID),
			})
		}
	}

	// 构建官方 6 大属性分组（严格对齐 RoleAttrType.AttrCateLogArr 与 AttrShowData 顺序）
	snap.Categories = buildAttrCategories(warAttr.Attrs)
	return snap
}

func buildAttrCategories(rawAttrs []protocol.RoleWarAttrEntry) []web.RoleAttrCategoryGroup {
	byID := make(map[int32]protocol.RoleWarAttrEntry, len(rawAttrs))
	for _, a := range rawAttrs {
		byID[a.AttrID] = a
	}

	used := make(map[int32]bool, len(protocol.RoleAttrShowCatalog))
	groupIdx := make(map[int]int, len(protocol.RoleAttrCategories))
	categories := make([]web.RoleAttrCategoryGroup, 0, len(protocol.RoleAttrCategories))
	for i, cat := range protocol.RoleAttrCategories {
		groupIdx[cat.ID] = i
		categories = append(categories, web.RoleAttrCategoryGroup{
			ID:       cat.ID,
			Name:     cat.Name,
			Sign:     cat.Sign,
			ShowType: cat.ShowType,
			Attrs:    []web.RoleAttrItem{},
		})
	}

	for _, show := range protocol.RoleAttrShowCatalog {
		idx, ok := groupIdx[show.CategoryID]
		if !ok {
			continue
		}
		used[show.AttrID] = true
		entry := byID[show.AttrID]
		warDef := protocol.WarAttrCatalog[show.AttrID]
		extra := entry.TotalVal - entry.BaseVal
		addType := warDef.AddType
		if addType == 0 {
			addType = 1
		}
		categories[idx].Attrs = append(categories[idx].Attrs, web.RoleAttrItem{
			AttrID:    show.AttrID,
			Seq:       show.Seq,
			Name:      show.Name,
			ShortName: warDef.ShortName,
			Desc:      sanitizeGameText(warDef.Desc),
			ShowType:  show.ShowType,
			AddType:   addType,
			TotalVal:  entry.TotalVal,
			BaseVal:   entry.BaseVal,
			ExtraVal:  extra,
			TotalText: protocol.FormatWarAttrValue(show.AttrID, entry.TotalVal),
			BaseText:  protocol.FormatWarAttrValue(show.AttrID, entry.BaseVal),
			ExtraText: protocol.FormatWarAttrDelta(show.AttrID, extra),
		})
	}

	// 若服务端下发了不在 49 项标准表中的非零扩展战斗属性，归入第 6 组「额外属性」末尾，避免丢失真实属性
	extraCatIdx, hasExtraCat := groupIdx[6]
	if hasExtraCat {
		var extraIDs []int32
		for aid, entry := range byID {
			if used[aid] || (entry.TotalVal == 0 && entry.BaseVal == 0) {
				continue
			}
			extraIDs = append(extraIDs, aid)
		}
		sort.Slice(extraIDs, func(i, j int) bool { return extraIDs[i] < extraIDs[j] })
		seq := 100
		for _, aid := range extraIDs {
			entry := byID[aid]
			warDef, hasDef := protocol.WarAttrCatalog[aid]
			name := fmt.Sprintf("属性 #%d", aid)
			addType := 1
			showType := 1
			if hasDef {
				if warDef.Name != "" {
					name = warDef.Name
				}
				if warDef.AddType > 0 {
					addType = warDef.AddType
				}
				if addType == 2 {
					showType = 3
				}
			}
			extra := entry.TotalVal - entry.BaseVal
			seq++
			categories[extraCatIdx].Attrs = append(categories[extraCatIdx].Attrs, web.RoleAttrItem{
				AttrID:    aid,
				Seq:       seq,
				Name:      name,
				ShortName: warDef.ShortName,
				Desc:      sanitizeGameText(warDef.Desc),
				ShowType:  showType,
				AddType:   addType,
				TotalVal:  entry.TotalVal,
				BaseVal:   entry.BaseVal,
				ExtraVal:  extra,
				TotalText: protocol.FormatWarAttrValue(aid, entry.TotalVal),
				BaseText:  protocol.FormatWarAttrValue(aid, entry.BaseVal),
				ExtraText: protocol.FormatWarAttrDelta(aid, extra),
			})
		}
	}

	return categories
}

// GetRoleResources 实时调用 Mod 556/1 (get_panel_info) 拉取角色资源总览，并与官方 317 项目录及 gamedata.db 道具词典合并。
func (c *RoleDetailController) GetRoleResources(ctx context.Context, roleID string, forceRefresh bool) (*web.RoleResourcesSnapshot, error) {
	if !forceRefresh && c.cache != nil {
		if cached, ok := c.cache.GetResources(roleID); ok {
			return cached, nil
		}
	}
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}

	qCtx, cancel := context.WithTimeout(ctx, roleInspectorCallTimeout)
	defer cancel()

	resp, err := sess.Call(qCtx, protocol.BuildResourceShowPanelPacket(), protocol.ActionIDResourceShowPanel)
	if err != nil {
		return nil, fmt.Errorf("查询资源总览失败: %w", err)
	}
	if resp == nil {
		return nil, fmt.Errorf("查询资源总览返回空响应")
	}
	rows, err := protocol.ParseResourceShowPanelResponse(resp.Payload)
	if err != nil {
		return nil, fmt.Errorf("解析资源总览失败: %w", err)
	}

	snap := c.buildRoleResourcesSnapshot(roleID, sess.GetPlayerState(), rows)
	if c.cache != nil {
		c.cache.PutResources(roleID, snap)
	}
	return snap, nil
}

func (c *RoleDetailController) buildRoleResourcesSnapshot(
	roleID string,
	ps client.PlayerState,
	rows []protocol.ResourceShowEntry,
) *web.RoleResourcesSnapshot {
	catNameByType := make(map[int]string, len(protocol.ResourceShowCategories))
	catSummaryMap := make(map[int]*web.RoleResourceCategorySummary, len(protocol.ResourceShowCategories))
	categories := make([]web.RoleResourceCategorySummary, 0, len(protocol.ResourceShowCategories))
	for _, cat := range protocol.ResourceShowCategories {
		catNameByType[cat.Type] = cat.Name
		categories = append(categories, web.RoleResourceCategorySummary{
			Type: cat.Type,
			Name: cat.Name,
		})
	}
	for i := range categories {
		catSummaryMap[categories[i].Type] = &categories[i]
	}

	liveByID := make(map[int32]protocol.ResourceShowEntry, len(rows))
	for _, row := range rows {
		liveByID[row.ItemID] = row
	}

	items := make([]web.RoleResourceItem, 0, len(rows))
	seen := make(map[int32]bool, len(rows))

	addItem := func(itemID int32, qty int32, isOpen bool, resType int, sortOrder int, unlockHint string) {
		if resType < 1 || resType > 3 {
			resType = 1
		}
		catName := catNameByType[resType]
		name := fmt.Sprintf("道具 #%d", itemID)
		quality := 0
		desc := ""
		if c.dictRepo != nil {
			if dItem, err := c.dictRepo.GetItem(int(itemID)); err == nil && dItem != nil {
				if strings.TrimSpace(dItem.Name) != "" {
					name = strings.TrimSpace(dItem.Name)
				}
				quality = dItem.Quality
				desc = sanitizeGameText(dItem.Description)
			}
		}
		items = append(items, web.RoleResourceItem{
			ItemID:       itemID,
			Name:         name,
			Type:         resType,
			CategoryName: catName,
			Sort:         sortOrder,
			Quantity:     qty,
			IsFunOpen:    isOpen,
			UnlockHint:   sanitizeGameText(unlockHint),
			Quality:      quality,
			Description:  desc,
		})
		if summary := catSummaryMap[resType]; summary != nil {
			summary.TotalCount++
			if isOpen {
				summary.OpenCount++
			}
			if qty > 0 {
				summary.OwnedCount++
			}
		}
	}

	// 严格按服务端实际返回条目生成（与游戏内 ResourceShowData.parseResourceList 一致），并用静态目录补齐分类/排序/开启提示
	for _, row := range rows {
		if seen[row.ItemID] {
			continue
		}
		seen[row.ItemID] = true
		if cat, ok := protocol.ResourceShowCatalogByItemID[row.ItemID]; ok {
			addItem(row.ItemID, row.ItemNum, row.IsFunOpen, cat.Type, cat.Sort, cat.UnlockHint)
		} else {
			addItem(row.ItemID, row.ItemNum, row.IsFunOpen, 1, 9999, "")
		}
	}

	// 严格对齐官方 ResourceShowData.sortResourceList：已开放优先，再按官方 sort 升序
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsFunOpen != items[j].IsFunOpen {
			return items[i].IsFunOpen
		}
		if items[i].Type != items[j].Type {
			return items[i].Type < items[j].Type
		}
		if items[i].Sort != items[j].Sort {
			return items[i].Sort < items[j].Sort
		}
		return items[i].ItemID < items[j].ItemID
	})

	openCount := 0
	ownedCount := 0
	for _, it := range items {
		if it.IsFunOpen {
			openCount++
		}
		if it.Quantity > 0 {
			ownedCount++
		}
	}

	return &web.RoleResourcesSnapshot{
		RoleID:        roleID,
		CharacterName: strings.TrimSpace(ps.OriginNickName),
		Wallet: web.RoleResourceWallet{
			Level:        ps.Level,
			VIP:          ps.VIP,
			Coins:        ps.Coins,
			Ingots:       ps.Ingots,
			Stamina:      ps.Stamina,
			MaxStamina:   ps.MaxStamina,
			ExtraStamina: ps.ExtraStamina,
			StateSource:  ps.StateSource,
		},
		Categories: categories,
		Items:      items,
		TotalCount: len(items),
		OpenCount:  openCount,
		OwnedCount: ownedCount,
		SyncedAt:   time.Now().Format(time.RFC3339),
	}
}

// CachedMainRoleHealth 从 1 天本地缓存中 O(1) 读取主角详细属性里的真实生命值 (基础属性 attr_id=1)。
// 未命中或已过期返回 0，不触发任何网络请求。
func (c *RoleDetailController) CachedMainRoleHealth(roleID string) int64 {
	if c == nil || c.cache == nil {
		return 0
	}
	snap, ok := c.cache.GetDetail(roleID, 0)
	if !ok || snap == nil {
		return 0
	}
	for _, cat := range snap.Categories {
		for _, attr := range cat.Attrs {
			if attr.AttrID == 1 && attr.TotalVal > 0 {
				return attr.TotalVal
			}
		}
	}
	return 0
}
