package app

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

// AnniversarySignInController 实现 web.AnniversarySignInController，提供单角色周年签到查询、
// 累签伙伴碎片选定、4 档自选奖励设置与确认开启功能（严守 0 元宝红线，绝不调用补签）。
type AnniversarySignInController struct {
	sessions *SessionManager
	dictRepo dictionary.Repository
	routines *RoutineManager
}

// NewAnniversarySignInController 创建周年签到控制器。
func NewAnniversarySignInController(sessions *SessionManager, dictRepo dictionary.Repository, routines *RoutineManager) *AnniversarySignInController {
	return &AnniversarySignInController{
		sessions: sessions,
		dictRepo: dictRepo,
		routines: routines,
	}
}

func (c *AnniversarySignInController) lookupSession(roleID string) (*client.RoleSession, error) {
	if c.sessions == nil {
		return nil, web.ErrAnniversaryNotConnected
	}
	sess, ok := c.sessions.GetSession(roleID)
	if !ok || sess == nil {
		return nil, web.ErrAnniversaryRoleNotFound
	}
	if sess.State() != client.StateActive {
		return nil, web.ErrAnniversaryNotConnected
	}
	return sess, nil
}

func (c *AnniversarySignInController) itemMeta(id int32) (name, desc string) {
	if id <= 0 {
		return "", ""
	}
	if c.dictRepo != nil {
		if meta, err := c.dictRepo.GetItem(int(id)); err == nil && meta != nil && meta.Name != "" {
			return meta.Name, meta.Description
		}
	}
	return fmt.Sprintf("道具#%d", id), ""
}

func (c *AnniversarySignInController) fetchInfo(ctx context.Context, sess *client.RoleSession) (*protocol.NewYearSignInInfo, error) {
	callCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	resp, err := sess.Call(callCtx, protocol.BuildNewYearSignInInfoPacket(), protocol.ActionIDNewYearSignInInfo)
	if err != nil {
		return nil, err
	}
	return protocol.ParseNewYearSignInInfo(resp.Payload)
}

func (c *AnniversarySignInController) fetchTierCandidates(ctx context.Context, sess *client.RoleSession, awardType int8) ([]protocol.NewYearSignInCandidate, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := sess.Call(callCtx, protocol.BuildNewYearSignInGetAwardPacket(awardType), protocol.ActionIDNewYearSignInGetAward)
	if err != nil {
		return nil, err
	}
	return protocol.ParseNewYearSignInCandidates(resp.Payload)
}

func (c *AnniversarySignInController) buildSnapshot(ctx context.Context, sess *client.RoleSession, roleID string, includeCandidates bool) (*web.AnniversarySignInSnapshot, error) {
	ps := sess.GetPlayerState()
	snap := &web.AnniversarySignInSnapshot{
		RoleID:        roleID,
		CharacterName: ps.OriginNickName,
		ScrapOptions:  []web.AnniversaryScrapOptionDTO{},
		Tiers:         []web.AnniversaryTierDTO{},
		TotalAwards:   []web.AnniversaryTotalAwardDTO{},
		SignedInDays:  []web.AnniversarySignedDayDTO{},
		SyncedAt:      time.Now().Format(time.RFC3339),
	}

	info, err := c.fetchInfo(ctx, sess)
	if err != nil {
		return snap, nil
	}
	if !info.IsStarted && len(info.ChooseAwardList) == 0 && len(info.TotalAwards) == 0 && len(info.ChooseScrapList) == 0 {
		return snap, nil
	}

	snap.Open = true
	snap.Started = info.IsStarted
	snap.TotalSignedInCount = int(info.TotalSignedInCount)
	snap.RepairSignInCount = int(info.RepairSignInCount)
	snap.ChooseScrapItemID = info.ChooseScrapItemID
	snap.ChooseScrapItemName, _ = c.itemMeta(info.ChooseScrapItemID)
	snap.NeedsScrapSelection = info.NeedsScrapSelection()

	for _, sc := range info.ChooseScrapList {
		name, _ := c.itemMeta(sc.ScrapItemID)
		snap.ScrapOptions = append(snap.ScrapOptions, web.AnniversaryScrapOptionDTO{
			ScrapItemID: sc.ScrapItemID,
			ItemName:    name,
			RoleID:      sc.RoleID,
			Num:         sc.Num,
			LimitNum:    sc.LimitNum,
			IsHaveRole:  sc.IsHaveRole != 0,
		})
	}

	for _, t := range protocol.NewYearSignInSelectableTiers {
		meta := protocol.NewYearSignInTierInfo(t)
		slot, _ := info.SlotByType(t)
		selName, _ := c.itemMeta(slot.AwardItemID)
		tierDTO := web.AnniversaryTierDTO{
			AwardType:        t,
			TierName:         meta.Name,
			AwardTimes:       meta.AwardTimes,
			SelectedItemID:   slot.AwardItemID,
			SelectedItemName: selName,
			NowAwardNum:      slot.NowAwardNum,
			TotalAwardNum:    slot.TotalAwardNum,
			Candidates:       []web.AnniversaryCandidateDTO{},
		}
		if includeCandidates {
			if cands, cErr := c.fetchTierCandidates(ctx, sess, t); cErr == nil {
				for _, cand := range cands {
					name, desc := c.itemMeta(cand.AwardItemID)
					tierDTO.Candidates = append(tierDTO.Candidates, web.AnniversaryCandidateDTO{
						ItemID:        cand.AwardItemID,
						Name:          name,
						TotalAwardNum: cand.TotalAwardNum,
						Description:   desc,
					})
				}
			}
		}
		snap.Tiers = append(snap.Tiers, tierDTO)
	}

	totalAwards := append([]protocol.NewYearSignInTotalAward(nil), info.TotalAwards...)
	sort.Slice(totalAwards, func(i, j int) bool { return totalAwards[i].SignTimes < totalAwards[j].SignTimes })
	for _, ta := range totalAwards {
		awDTOs := make([]web.AnniversaryAwardItemDTO, 0, len(ta.Awards))
		for _, aw := range ta.Awards {
			name, _ := c.itemMeta(aw.ItemID)
			awDTOs = append(awDTOs, web.AnniversaryAwardItemDTO{
				ItemID:  aw.ItemID,
				Name:    name,
				ItemNum: aw.ItemNum,
			})
		}
		snap.TotalAwards = append(snap.TotalAwards, web.AnniversaryTotalAwardDTO{
			AwardTimesID: ta.AwardTimesID,
			SignTimes:    ta.SignTimes,
			IsGet:        ta.IsGet != 0,
			CanGet:       ta.IsGet == 0 && int32(info.TotalSignedInCount) >= ta.SignTimes,
			Awards:       awDTOs,
		})
	}

	for _, day := range info.SignedInDays {
		awDTOs := make([]web.AnniversaryAwardItemDTO, 0, len(day.Awards))
		for _, aw := range day.Awards {
			name, _ := c.itemMeta(aw.ItemID)
			awDTOs = append(awDTOs, web.AnniversaryAwardItemDTO{
				ItemID:  aw.ItemID,
				Name:    name,
				ItemNum: aw.ItemNum,
			})
		}
		snap.SignedInDays = append(snap.SignedInDays, web.AnniversarySignedDayDTO{
			SignedInDate: day.SignedInDate,
			Awards:       awDTOs,
		})
	}
	return snap, nil
}

// GetAnniversarySignIn 查询单角色的周年签到状态与 4 档实时可选奖励池。
func (c *AnniversarySignInController) GetAnniversarySignIn(ctx context.Context, roleID string) (*web.AnniversarySignInSnapshot, error) {
	sess, err := c.lookupSession(roleID)
	if err != nil {
		return nil, err
	}
	return c.buildSnapshot(ctx, sess, roleID, true)
}

// ChooseAnniversaryScrap 选定周年签到的累签伙伴碎片 (603/8，不可逆)。
func (c *AnniversarySignInController) ChooseAnniversaryScrap(ctx context.Context, roleID string, scrapItemID int32) (*web.AnniversaryActionResult, error) {
	sess, err := c.lookupSession(roleID)
	if err != nil {
		return nil, err
	}
	info, err := c.fetchInfo(ctx, sess)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", web.ErrAnniversaryNotOpen, err)
	}
	if info.ChooseScrapItemID > 0 {
		return nil, fmt.Errorf("累签伙伴碎片已选定 (#%d)，不可更改", info.ChooseScrapItemID)
	}
	valid := false
	for _, sc := range info.ChooseScrapList {
		if sc.ScrapItemID == scrapItemID {
			valid = true
			break
		}
	}
	if !valid {
		return nil, fmt.Errorf("所选伙伴碎片 #%d 不在当前活动可选列表中", scrapItemID)
	}

	callCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	resp, err := sess.Call(callCtx, protocol.BuildNewYearSignInChooseScrapAwardPacket(scrapItemID), protocol.ActionIDNewYearSignInChooseScrapAward)
	if err != nil {
		return nil, fmt.Errorf("选定累签碎片超时或无回包: %w", err)
	}
	code, err := protocol.ParseNewYearSignInResultCode(resp.Payload)
	if err != nil {
		return nil, err
	}
	if code != protocol.NewYearSignInResultSuccess {
		return nil, fmt.Errorf("选定累签碎片失败：%s", protocol.NewYearSignInResultDesc(code))
	}
	name, _ := c.itemMeta(scrapItemID)
	slog.Info("控制台已选定周年签到累签伙伴碎片", "role_id", roleID, "scrap_item_id", scrapItemID, "name", name)

	snap, _ := c.buildSnapshot(ctx, sess, roleID, true)
	return &web.AnniversaryActionResult{
		OK:       true,
		Message:  fmt.Sprintf("已选定累签伙伴碎片：%s (#%d)", name, scrapItemID),
		Snapshot: snap,
	}, nil
}

// SaveAnniversaryAwards 设置 4 档自选奖励 (603/3 × 4)，若 start=true 则在全部 4 档设置成功后调用 603/4 开启签到并触发今日签到。
func (c *AnniversarySignInController) SaveAnniversaryAwards(ctx context.Context, roleID string, awards map[int8]int32, start bool) (*web.AnniversaryActionResult, error) {
	sess, err := c.lookupSession(roleID)
	if err != nil {
		return nil, err
	}
	info, err := c.fetchInfo(ctx, sess)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", web.ErrAnniversaryNotOpen, err)
	}
	if info.IsStarted {
		return nil, web.ErrAnniversaryAlreadyStarted
	}
	if start && info.NeedsScrapSelection() {
		return nil, fmt.Errorf("请先选定累签伙伴碎片后再开启周年签到")
	}

	// 依次设置传入的档位（最多 4 档：1=顶级, 2=高级, 3=中级, 4=初级）
	setCount := 0
	for _, t := range protocol.NewYearSignInSelectableTiers {
		wantID := awards[t]
		if wantID <= 0 {
			if slot, ok := info.SlotByType(t); ok && slot.AwardItemID > 0 {
				wantID = slot.AwardItemID
			}
		}
		if wantID <= 0 {
			if start {
				meta := protocol.NewYearSignInTierInfo(t)
				return nil, fmt.Errorf("开启前必须设置全部 4 档奖励（缺少 %s）", meta.Name)
			}
			continue
		}

		// 若与服务端当前已选相同，跳过重复设置
		if slot, ok := info.SlotByType(t); ok && slot.AwardItemID == wantID {
			continue
		}

		// 校验所选 item_id 命中服务端实时候选池
		cands, cErr := c.fetchTierCandidates(ctx, sess, t)
		if cErr != nil {
			return nil, fmt.Errorf("查询档位 %d 可选池失败: %w", t, cErr)
		}
		inPool := false
		for _, cand := range cands {
			if cand.AwardItemID == wantID {
				inPool = true
				break
			}
		}
		if !inPool {
			meta := protocol.NewYearSignInTierInfo(t)
			return nil, fmt.Errorf("%s 所选道具 #%d 不在服务端当前可选列表中", meta.Name, wantID)
		}

		callCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		resp, callErr := sess.Call(callCtx, protocol.BuildNewYearSignInChooseAwardPacket(t, wantID), protocol.ActionIDNewYearSignInChooseAward)
		cancel()
		if callErr != nil {
			return nil, fmt.Errorf("设置档位 %d 奖励失败: %w", t, callErr)
		}
		code, pErr := protocol.ParseNewYearSignInResultCode(resp.Payload)
		if pErr != nil {
			return nil, pErr
		}
		if code != protocol.NewYearSignInResultSuccess {
			meta := protocol.NewYearSignInTierInfo(t)
			return nil, fmt.Errorf("设置 %s 失败：%s", meta.Name, protocol.NewYearSignInResultDesc(code))
		}
		setCount++
		name, _ := c.itemMeta(wantID)
		slog.Info("控制台已设置周年签到档位奖励", "role_id", roleID, "tier", t, "item_id", wantID, "name", name)
	}

	msg := fmt.Sprintf("已保存 %d 个档位的自选奖励（开启前仍可随时修改）", setCount)
	if setCount == 0 && !start {
		msg = "所选奖励与当前设置一致，无需重复保存"
	}

	if start {
		callCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		resp, callErr := sess.Call(callCtx, protocol.BuildNewYearSignInStartPacket(), protocol.ActionIDNewYearSignInStart)
		cancel()
		if callErr != nil {
			return nil, fmt.Errorf("开启周年签到请求失败: %w", callErr)
		}
		code, pErr := protocol.ParseNewYearSignInResultCode(resp.Payload)
		if pErr != nil {
			return nil, pErr
		}
		if code != protocol.NewYearSignInResultSuccess {
			return nil, fmt.Errorf("开启周年签到失败：%s", protocol.NewYearSignInResultDesc(code))
		}
		slog.Info("控制台已确认锁定 4 档并开启周年签到", "role_id", roleID)
		msg = "已锁定 4 档自选奖励并开启周年签到，已触发今日自动签到"

		// 立即唤醒 anniversary_sign_in 例程完成今日首次签到与累签领奖
		if c.routines != nil {
			_ = c.routines.TriggerRoutine(roleID, "anniversary_sign_in")
		}
	}

	snap, _ := c.buildSnapshot(ctx, sess, roleID, !start)
	return &web.AnniversaryActionResult{
		OK:       true,
		Message:  msg,
		Snapshot: snap,
	}, nil
}
