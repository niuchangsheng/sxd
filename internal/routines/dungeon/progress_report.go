package dungeon

import (
	"context"
	"fmt"
	"strings"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func questTypeTag(qType int) string {
	switch qType {
	case 1:
		return "[主线]"
	case 2:
		return "[支线]"
	case 4:
		return "[精英]"
	default:
		return "[任务]"
	}
}

func formatTownLabel(dictRepo dictionary.Repository, townID int) string {
	if lookup, ok := dictRepo.(dictionary.MapNameLookup); ok {
		if name := strings.TrimSpace(lookup.GetMapName(townID)); name != "" {
			return fmt.Sprintf("%s (#%d)", name, townID)
		}
	}
	return fmt.Sprintf("城镇 #%d", townID)
}

func reportQuestCycleProgress(
	ctx context.Context,
	session *client.RoleSession,
	dictRepo dictionary.Repository,
	items []protocol.PlayerQuestItem,
	delivered []string,
	failedMissions map[int]bool,
	missionsCleared int,
	activeQuestLabel string,
	statusHint string,
	stopReason string,
) {
	if ctx == nil || session == nil {
		return
	}
	playerLevel := session.GetPlayerState().Level
	var progressItems []scheduler.ProgressItem

	for i, title := range delivered {
		progressItems = append(progressItems, scheduler.ProgressItem{
			Key:    fmt.Sprintf("delivered:%d", i),
			Label:  title,
			Status: "done",
			Detail: "本轮已交付结算",
		})
	}

	sorted := append([]protocol.PlayerQuestItem(nil), items...)
	sortQuestItemsByPriority(sorted, dictRepo, false)

	var primaryQuestName string
	var primaryBlockedDetail string

	for _, it := range sorted {
		q, _ := dictRepo.GetQuest(int(it.QuestID))
		tag := "[任务]"
		title := fmt.Sprintf("Quest#%d", it.QuestID)
		missionName := ""
		needLv := 0
		mid := 0
		isTalk := false
		if q != nil {
			tag = questTypeTag(q.Type)
			if q.Title != "" {
				title = q.Title
			}
			needLv = q.Level
			mid = q.MissionID
			isTalk = q.MissionID == 0 || q.TalkQuest == 1
			if mid > 0 {
				if m, err := dictRepo.GetMission(mid); err == nil && m != nil && m.Name != "" {
					missionName = m.Name
				}
			}
		}
		label := fmt.Sprintf("%s %s", tag, title)
		if primaryQuestName == "" {
			primaryQuestName = label
		}

		st := "pending"
		detail := questStateName(it.State)
		switch it.State {
		case 2:
			st = "pending"
			detail = "目标已达成，待交付"
		case 1:
			if mid > 0 && failedMissions[mid] {
				st = "blocked"
				if missionName != "" {
					detail = fmt.Sprintf("卡关/暂未通关（%s）", missionName)
				} else {
					detail = fmt.Sprintf("卡关/暂未通关（关卡 #%d）", mid)
				}
			} else if isTalk {
				st = "running"
				detail = "剧情对话进行中"
			} else {
				st = "running"
				if missionName != "" {
					detail = fmt.Sprintf("进度 %d/%d · %s", it.CurrentCount, it.MaxCount, missionName)
				} else {
					detail = fmt.Sprintf("进度 %d/%d", it.CurrentCount, it.MaxCount)
				}
			}
		case 0:
			if needLv > 0 && needLv > playerLevel {
				st = "blocked"
				detail = fmt.Sprintf("等级不足（需 Lv.%d，当前 Lv.%d）", needLv, playerLevel)
			} else {
				st = "pending"
				detail = "可接取"
			}
		case -1, 3:
			st = "blocked"
			if needLv > 0 {
				detail = fmt.Sprintf("等级不足（需 Lv.%d，当前 Lv.%d）", needLv, playerLevel)
			} else {
				detail = "等级未达开放要求"
			}
		}
		if st == "blocked" && primaryBlockedDetail == "" {
			primaryBlockedDetail = fmt.Sprintf("%s（%s）", label, detail)
		}

		progressItems = append(progressItems, scheduler.ProgressItem{
			Key:    fmt.Sprintf("quest:%d", it.QuestID),
			Label:  label,
			Status: st,
			Detail: detail,
		})
	}

	summary := ""
	switch {
	case activeQuestLabel != "":
		if missionsCleared > 0 {
			summary = fmt.Sprintf("本轮已通关 %d 关，正在推进 %s", missionsCleared, activeQuestLabel)
		} else {
			summary = fmt.Sprintf("正在推进 %s", activeQuestLabel)
		}
	case stopReason != "":
		if missionsCleared > 0 || len(delivered) > 0 {
			summary = fmt.Sprintf("%s（本轮通关 %d 关，交付 %d 任务）", stopReason, missionsCleared, len(delivered))
		} else if primaryBlockedDetail != "" {
			summary = fmt.Sprintf("%s · %s", stopReason, primaryBlockedDetail)
		} else {
			summary = stopReason
		}
	case missionsCleared > 0 || len(delivered) > 0:
		if primaryQuestName != "" {
			summary = fmt.Sprintf("本轮通关 %d 关、交付 %d 任务 · 当前进度：%s", missionsCleared, len(delivered), primaryQuestName)
		} else {
			summary = fmt.Sprintf("本轮通关 %d 关、交付 %d 任务", missionsCleared, len(delivered))
		}
	case primaryBlockedDetail != "":
		summary = fmt.Sprintf("当前卡点：%s", primaryBlockedDetail)
	case primaryQuestName != "":
		summary = fmt.Sprintf("当前进度：%s（暂无可推进步骤）", primaryQuestName)
	default:
		summary = "当前无待推进主线/支线任务"
	}

	scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
		StatusHint: statusHint,
		Summary:    summary,
		Items:      progressItems,
	})
}

type sweepProgressTracker struct {
	items        []scheduler.ProgressItem
	indexByKey   map[string]int
	sweptTowns   int
	clearedTowns int
	globalSwept  int
	totalTowns   int
}

func newSweepProgressTracker() *sweepProgressTracker {
	return &sweepProgressTracker{
		indexByKey: make(map[string]int),
	}
}

func (t *sweepProgressTracker) initTowns(dictRepo dictionary.Repository, towns []int) {
	for _, tid := range towns {
		if tid == 5 || tid == 55 {
			continue
		}
		key := fmt.Sprintf("town:%d", tid)
		if _, exists := t.indexByKey[key]; exists {
			continue
		}
		t.indexByKey[key] = len(t.items)
		t.items = append(t.items, scheduler.ProgressItem{
			Key:    key,
			Label:  fmt.Sprintf("英雄副本 · %s", formatTownLabel(dictRepo, tid)),
			Status: "pending",
			Detail: "等待扫描",
		})
		t.totalTowns++
	}
}

func (t *sweepProgressTracker) setTown(dictRepo dictionary.Repository, townID int, status, detail string) {
	key := fmt.Sprintf("town:%d", townID)
	idx, ok := t.indexByKey[key]
	if !ok {
		idx = len(t.items)
		t.indexByKey[key] = idx
		t.items = append(t.items, scheduler.ProgressItem{
			Key:   key,
			Label: fmt.Sprintf("英雄副本 · %s", formatTownLabel(dictRepo, townID)),
		})
		t.totalTowns++
	}
	t.items[idx].Status = status
	t.items[idx].Detail = detail
}

func (t *sweepProgressTracker) markPendingTowns(status, detail string) {
	for i := range t.items {
		if strings.HasPrefix(t.items[i].Key, "town:") && (t.items[i].Status == "pending" || t.items[i].Status == "running") {
			t.items[i].Status = status
			t.items[i].Detail = detail
		}
	}
}

func (t *sweepProgressTracker) setGlobal(dungeonID int, label, status, detail string) {
	key := fmt.Sprintf("elite:%d", dungeonID)
	idx, ok := t.indexByKey[key]
	if !ok {
		idx = len(t.items)
		t.indexByKey[key] = idx
		t.items = append(t.items, scheduler.ProgressItem{
			Key:   key,
			Label: label,
		})
	}
	t.items[idx].Status = status
	t.items[idx].Detail = detail
}

func (t *sweepProgressTracker) pendingCount() int {
	n := 0
	for _, it := range t.items {
		if it.Status == "pending" || it.Status == "blocked" {
			n++
		}
	}
	return n
}

func (t *sweepProgressTracker) report(ctx context.Context, statusHint, summary string) {
	itemsCopy := make([]scheduler.ProgressItem, len(t.items))
	copy(itemsCopy, t.items)
	scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
		StatusHint: statusHint,
		Summary:    summary,
		Items:      itemsCopy,
	})
}
