package app

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

var twCtrlCSTLoc = time.FixedZone("CST", 8*3600)

// ThreeWorldController 实现 web.ThreeWorldController，支持前端抽屉实时查看
// 三界修炼 529/1 + 531/12 + 531/27 城镇解锁与五行总和，并一键同步 531/28 自动修炼 3 优先级。
// 严守 0 元宝红线（绝不暴露或调用 531/15 加速）。
type ThreeWorldController struct {
	sessions *SessionManager
	routines *RoutineManager
}

// NewThreeWorldController 构造三界修炼控制器。
func NewThreeWorldController(sessions *SessionManager, routines *RoutineManager) *ThreeWorldController {
	return &ThreeWorldController{
		sessions: sessions,
		routines: routines,
	}
}

func (c *ThreeWorldController) lookupSession(roleID string) (*client.RoleSession, error) {
	if c == nil || c.sessions == nil {
		return nil, web.ErrThreeWorldNotConnected
	}
	sess, ok := c.sessions.GetSession(roleID)
	if !ok || sess == nil {
		return nil, web.ErrThreeWorldRoleNotFound
	}
	if sess.State() != client.StateActive {
		return nil, web.ErrThreeWorldNotConnected
	}
	return sess, nil
}

func buildStaticThreeWorldCatalog() []web.ThreeWorldTownDTO {
	all := protocol.AllThreeWorldTowns()
	out := make([]web.ThreeWorldTownDTO, 0, len(all))
	for _, m := range all {
		out = append(out, web.ThreeWorldTownDTO{
			TownID:       m.ID,
			Name:         m.Name,
			TierName:     m.TierName(),
			TownType:     m.TownType,
			RoomNum:      m.RoomNum,
			RoomLimit:    m.RoomLimit,
			Capacity:     m.Capacity(),
			Jin:          m.Jin,
			Mu:           m.Mu,
			Shui:         m.Shui,
			Huo:          m.Huo,
			Tu:           m.Tu,
			ElementSum:   m.ElementSum(),
			ElementsText: m.FormatElements(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ElementSum != out[j].ElementSum {
			return out[i].ElementSum > out[j].ElementSum
		}
		if out[i].Capacity != out[j].Capacity {
			return out[i].Capacity > out[j].Capacity
		}
		return out[i].TownID < out[j].TownID
	})
	return out
}

func formatTWUnix(ts int32) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(int64(ts), 0).In(twCtrlCSTLoc).Format("2006-01-02 15:04")
}

func isThreeWorldPlayable(st *protocol.ThreeWorldStatus) bool {
	if st == nil || st.Result() != protocol.ThreeWorldSuccess {
		return false
	}
	switch st.Status() {
	case protocol.ThreeWorldIdle, protocol.ThreeWorldPractice, protocol.ThreeWorldComplete, protocol.ThreeWorldOpen:
		return st.FieldID() > 0
	default:
		return false
	}
}

func enrichThreeWorldTowns(raw []protocol.ThreeWorldAutoTown, preferElem string) ([]web.ThreeWorldTownDTO, []int32, []int32) {
	curTriple := protocol.ExtractCurrentThreeWorldPriorities(raw)
	recList := protocol.ComputeBestThreeWorldPriorities(raw, preferElem)
	recRank := make(map[int32]int, len(recList))
	for i, tid := range recList {
		recRank[tid] = i + 1
	}

	dtos := make([]web.ThreeWorldTownDTO, 0, len(raw))
	for _, t := range raw {
		meta, ok := protocol.LookupThreeWorldTown(t.TownID)
		if !ok {
			meta = protocol.ThreeWorldTownMeta{
				ID:   t.TownID,
				Name: protocol.ThreeWorldTownName(t.TownID),
			}
		}
		dtos = append(dtos, web.ThreeWorldTownDTO{
			TownID:          t.TownID,
			Name:            meta.Name,
			TierName:        meta.TierName(),
			TownType:        meta.TownType,
			RoomNum:         meta.RoomNum,
			RoomLimit:       meta.RoomLimit,
			Capacity:        meta.Capacity(),
			Jin:             meta.Jin,
			Mu:              meta.Mu,
			Shui:            meta.Shui,
			Huo:             meta.Huo,
			Tu:              meta.Tu,
			ElementSum:      meta.ElementSum(),
			ElementsText:    meta.FormatElements(),
			IsUnlock:        t.IsUnlock,
			Seq:             t.Seq,
			RecommendedRank: recRank[t.TownID],
		})
	}
	// 前端展示按「已解锁优先 → 五行总数和降序 → 容量降序 → town_id 升序」排列，方便一眼挑出高产区
	elem := protocol.NormalizeThreeWorldElement(preferElem)
	sort.Slice(dtos, func(i, j int) bool {
		if dtos[i].IsUnlock != dtos[j].IsUnlock {
			return dtos[i].IsUnlock
		}
		if dtos[i].ElementSum != dtos[j].ElementSum {
			return dtos[i].ElementSum > dtos[j].ElementSum
		}
		if elem != "" {
			mi, _ := protocol.LookupThreeWorldTown(dtos[i].TownID)
			mj, _ := protocol.LookupThreeWorldTown(dtos[j].TownID)
			if yi, yj := mi.ElementYield(elem), mj.ElementYield(elem); yi != yj {
				return yi > yj
			}
		}
		if dtos[i].Capacity != dtos[j].Capacity {
			return dtos[i].Capacity > dtos[j].Capacity
		}
		return dtos[i].TownID < dtos[j].TownID
	})

	curSlice := []int32{curTriple[0], curTriple[1], curTriple[2]}
	recTriple := protocol.NormalizePriorityTriple(recList)
	recSlice := []int32{recTriple[0], recTriple[1], recTriple[2]}
	return dtos, curSlice, recSlice
}

func (c *ThreeWorldController) fetchMainStatusAndPractice(ctx context.Context, sess *client.RoleSession) (*protocol.ThreeWorldStatus, *protocol.HumanWorldPracticeInfo, error) {
	c1, cancel1 := context.WithTimeout(ctx, 6*time.Second)
	statusResp, err := sess.Call(c1, protocol.BuildThreeWorldStatusPacket(), protocol.ActionIDThreeWorldStatus)
	cancel1()
	if err != nil {
		return nil, nil, fmt.Errorf("查询三界状态(529/1)失败: %w", err)
	}
	st, err := protocol.ParseThreeWorldStatus(statusResp.Payload)
	if err != nil {
		return nil, nil, err
	}

	var pInfo *protocol.HumanWorldPracticeInfo
	c2, cancel2 := context.WithTimeout(ctx, 6*time.Second)
	pResp, pErr := sess.Call(c2, protocol.BuildHumanWorldPracticePacket(), protocol.ActionIDHumanWorldPractice)
	cancel2()
	if pErr == nil && pResp != nil {
		if parsed, parseErr := protocol.ParseHumanWorldPracticeInfo(pResp.Payload); parseErr == nil && parsed.Result == protocol.HumanWorldSuccess {
			pInfo = parsed
		}
	}
	return st, pInfo, nil
}

func (c *ThreeWorldController) fetchAutoPanel(ctx context.Context, twSess *client.RoleSession) ([]protocol.ThreeWorldAutoTown, error) {
	cCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	resp, err := twSess.Call(cCtx, protocol.BuildHumanWorldAutoPracticePanelPacket(), protocol.ActionIDHumanWorldAutoPracticePanel)
	if err != nil {
		return nil, fmt.Errorf("查询自动修炼面板(531/27)失败: %w", err)
	}
	code, towns, err := protocol.ParseHumanWorldAutoPracticePanel(resp.Payload)
	if err != nil {
		return nil, err
	}
	if code != protocol.HumanWorldSuccess {
		return nil, fmt.Errorf("自动修炼面板返回 %s (%d)", protocol.HumanWorldResultText(code), code)
	}
	return towns, nil
}

func (c *ThreeWorldController) assembleSnapshot(
	sess *client.RoleSession,
	roleID string,
	funcOpen bool,
	st *protocol.ThreeWorldStatus,
	pInfo *protocol.HumanWorldPracticeInfo,
	rawTowns []protocol.ThreeWorldAutoTown,
	preferElem string,
) *web.ThreeWorldSnapshot {
	snap := &web.ThreeWorldSnapshot{
		RoleID:                roleID,
		CharacterName:         sess.RoleName(),
		FunctionOpen:          funcOpen,
		CurrentPriorities:     []int32{0, 0, 0},
		RecommendedPriorities: []int32{0, 0, 0},
		Towns:                 []web.ThreeWorldTownDTO{},
		Catalog:               buildStaticThreeWorldCatalog(),
		SyncedAt:              time.Now().In(twCtrlCSTLoc).Format("15:04:05"),
	}
	if !funcOpen {
		snap.StatusText = "功能未开放"
		return snap
	}
	if st != nil {
		snap.Status = st.Status()
		snap.StatusText = protocol.ThreeWorldStatusText(st.Status())
		snap.FieldID = st.FieldID()
		snap.NextTime = st.NextTime()
		snap.NextTimeText = formatTWUnix(st.NextTime())
		snap.NextRefine = st.NextRefine()
		snap.NextRefineText = formatTWUnix(st.NextRefine())
		snap.Open = isThreeWorldPlayable(st)
	}
	if pInfo != nil {
		snap.CurrentTownID = pInfo.TownID
		if pInfo.TownID > 0 {
			snap.CurrentTownName = protocol.ThreeWorldTownName(pInfo.TownID)
		}
		snap.CurrentRoomID = pInfo.RoomID
		snap.RefineTimes = pInfo.RefineTimes
		snap.RefineMax = pInfo.RefineMax
		snap.WeekNum = pInfo.WeekNum
		snap.WeekMax = pInfo.WeekMax
	}
	if len(rawTowns) > 0 {
		dtos, cur, rec := enrichThreeWorldTowns(rawTowns, preferElem)
		snap.Towns = dtos
		snap.CurrentPriorities = cur
		snap.RecommendedPriorities = rec
	}
	return snap
}

// GetThreeWorld 实时拉取指定角色的三界修炼状态与 531/27 本季刷出区域列表。
func (c *ThreeWorldController) GetThreeWorld(ctx context.Context, roleID string, preferElem string) (*web.ThreeWorldSnapshot, error) {
	sess, err := c.lookupSession(roleID)
	if err != nil {
		return nil, err
	}
	open, fErr := sess.IsFunctionOpen(ctx, protocol.FunctionIDThreeWorld)
	if fErr != nil {
		return nil, fmt.Errorf("查询三界修炼开放状态失败: %w", fErr)
	}
	if !open {
		return c.assembleSnapshot(sess, roleID, false, nil, nil, nil, preferElem), nil
	}

	st, pInfo, err := c.fetchMainStatusAndPractice(ctx, sess)
	if err != nil {
		return nil, err
	}

	var rawTowns []protocol.ThreeWorldAutoTown
	if isThreeWorldPlayable(st) {
		twSess, twErr := sess.EnsureThreeWorldSession(ctx, st.FieldID())
		if twErr != nil {
			slog.Warn("控制台查询三界跨服面板失败，返回主服状态", "role_id", roleID, "field_id", st.FieldID(), "err", twErr)
		} else {
			if towns, pErr := c.fetchAutoPanel(ctx, twSess); pErr != nil {
				slog.Warn("控制台查询 531/27 失败", "role_id", roleID, "err", pErr)
			} else {
				rawTowns = towns
			}
		}
	}
	return c.assembleSnapshot(sess, roleID, true, st, pInfo, rawTowns, preferElem), nil
}

// SetThreeWorldAutoPractice 在三界跨服会话上立即同步 3 档自动修炼优先级 (531/28)。
func (c *ThreeWorldController) SetThreeWorldAutoPractice(ctx context.Context, roleID string, req web.ThreeWorldSaveRequest) (*web.ThreeWorldActionResult, error) {
	sess, err := c.lookupSession(roleID)
	if err != nil {
		return nil, err
	}
	open, fErr := sess.IsFunctionOpen(ctx, protocol.FunctionIDThreeWorld)
	if fErr != nil {
		return nil, fmt.Errorf("查询三界修炼开放状态失败: %w", fErr)
	}
	if !open {
		return nil, web.ErrThreeWorldNotOpen
	}

	st, pInfo, err := c.fetchMainStatusAndPractice(ctx, sess)
	if err != nil {
		return nil, err
	}
	if !isThreeWorldPlayable(st) {
		return nil, fmt.Errorf("%w（当前状态：%s）", web.ErrThreeWorldNotOpen, protocol.ThreeWorldStatusText(st.Status()))
	}

	twSess, err := sess.EnsureThreeWorldSession(ctx, st.FieldID())
	if err != nil {
		return nil, fmt.Errorf("连接三界跨服失败: %w", err)
	}

	towns, err := c.fetchAutoPanel(ctx, twSess)
	if err != nil {
		return nil, err
	}
	if len(towns) == 0 {
		return nil, fmt.Errorf("服务端未返回本季可配置城镇列表")
	}

	preferElem := protocol.NormalizeThreeWorldElement(req.PreferElement)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "auto"
	}

	var desired [3]int32
	switch mode {
	case "auto", "max_elements":
		desired = protocol.NormalizePriorityTriple(protocol.ComputeBestThreeWorldPriorities(towns, preferElem))
	case "manual":
		spawnedSet := make(map[int32]struct{}, len(towns))
		for _, t := range towns {
			spawnedSet[t.TownID] = struct{}{}
		}
		valid := make([]int32, 0, 3)
		for _, tid := range req.TownIDs {
			if tid <= 0 {
				continue
			}
			if _, ok := spawnedSet[tid]; !ok {
				return nil, fmt.Errorf("城镇 %s (#%d) 不在本季三界修炼刷出列表中", protocol.ThreeWorldTownName(tid), tid)
			}
			valid = append(valid, tid)
		}
		desired = protocol.NormalizePriorityTriple(valid)
	default:
		return nil, fmt.Errorf("不支持的模式 %q（仅支持 auto / manual）", req.Mode)
	}

	setCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	setResp, setErr := twSess.Call(setCtx, protocol.BuildHumanWorldSetAutoPracticePacket(desired[:]), protocol.ActionIDHumanWorldSetAutoPractice)
	cancel()
	if setErr != nil {
		return nil, fmt.Errorf("提交三界自动修炼优先级(531/28)失败: %w", setErr)
	}
	code, pErr := protocol.ParseActionFirstByte(setResp.Payload, "设置自动修炼优先级")
	if pErr != nil {
		return nil, pErr
	}
	if code != protocol.HumanWorldSuccess {
		return nil, fmt.Errorf("保存三界自动修炼优先级失败：%s (%d)", protocol.HumanWorldResultText(code), code)
	}

	// 复查一次 531/27 确认服务端已持久化最新 3 档
	freshTowns, freshErr := c.fetchAutoPanel(ctx, twSess)
	if freshErr != nil {
		freshTowns = towns
		seqByTown := map[int32]int32{}
		for i, tid := range desired {
			if tid > 0 {
				seqByTown[tid] = int32(i + 1)
			}
		}
		for i := range freshTowns {
			freshTowns[i].Seq = seqByTown[freshTowns[i].TownID]
		}
	}

	names := make([]string, 0, 3)
	for i, tid := range desired {
		if tid > 0 {
			if m, ok := protocol.LookupThreeWorldTown(tid); ok {
				names = append(names, fmt.Sprintf("#%d %s(总%d)", i+1, m.Name, m.ElementSum()))
			} else {
				names = append(names, fmt.Sprintf("#%d 城镇#%d", i+1, tid))
			}
		}
	}
	summary := strings.Join(names, " > ")
	if summary == "" {
		summary = "已清空"
	}
	slog.Info("控制台已同步三界自动修炼 3 优先级", "role_id", roleID, "mode", mode, "priorities", summary)

	// 若前端要求立即执行或角色当前空闲/可结算，顺带唤醒 three_world 例程
	if c.routines != nil && (req.TriggerNow || st.Status() == protocol.ThreeWorldIdle || st.Status() == protocol.ThreeWorldComplete) {
		_ = c.routines.TriggerRoutine(roleID, "three_world")
	}

	snap := c.assembleSnapshot(sess, roleID, true, st, pInfo, freshTowns, preferElem)
	return &web.ThreeWorldActionResult{
		OK:       true,
		Message:  fmt.Sprintf("已同步游戏内 3 优先级：%s", summary),
		Snapshot: snap,
	}, nil
}
