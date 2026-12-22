package app

import (
	"fmt"
	"sort"

	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

// StrategyCatalog 提供天帝宝库奖池条目、宗师修行职业等静态字典，供前端玩法详情抽屉可视化配置。
type StrategyCatalog struct {
	repo dictionary.Repository
}

// NewStrategyCatalog 创建玩法策略静态字典提供器。
func NewStrategyCatalog(repo dictionary.Repository) *StrategyCatalog {
	return &StrategyCatalog{repo: repo}
}

// masterPracticePrimaryJobIDs 宗师修行主职业顺序（与游戏内职业切页对齐）。
var masterPracticePrimaryJobIDs = []int32{15, 3, 2, 1, 5, 6}

// GetStrategyCatalog 返回天帝宝库全部可选条目与宗师修行职业列表。
func (c *StrategyCatalog) GetStrategyCatalog() (web.RoutineStrategyCatalog, error) {
	out := web.RoutineStrategyCatalog{
		TreasureHouseAwards: []web.TreasureHouseAwardMeta{},
		MasterPracticeJobs:  make([]web.MasterPracticeJobMeta, 0, len(masterPracticePrimaryJobIDs)),
	}
	for _, jid := range masterPracticePrimaryJobIDs {
		out.MasterPracticeJobs = append(out.MasterPracticeJobs, web.MasterPracticeJobMeta{
			JobID: jid,
			Name:  protocol.LookupRoleJobName(jid),
		})
	}

	if c == nil || c.repo == nil {
		return out, nil
	}

	awards, err := c.repo.GetWishpoolAwards()
	if err != nil {
		return out, fmt.Errorf("查询天帝宝库奖池字典失败: %w", err)
	}
	list := make([]web.TreasureHouseAwardMeta, 0, len(awards))
	for _, a := range awards {
		if a == nil || a.ID <= 0 {
			continue
		}
		name := a.ItemName
		if name == "" && a.ItemID > 0 {
			if item, iErr := c.repo.GetItem(a.ItemID); iErr == nil && item != nil && item.Name != "" {
				name = item.Name
			}
		}
		if name == "" {
			name = fmt.Sprintf("条目#%d", a.ID)
		}
		list = append(list, web.TreasureHouseAwardMeta{
			ID:          a.ID,
			ItemID:      a.ItemID,
			Name:        name,
			ItemNum:     a.ItemNum,
			Quality:     a.Quality,
			AwardType:   a.AwardType,
			Sort:        a.Sort,
			Description: a.Description,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Quality != list[j].Quality {
			return list[i].Quality < list[j].Quality
		}
		if list[i].AwardType != list[j].AwardType {
			return list[i].AwardType < list[j].AwardType
		}
		if list[i].Sort != list[j].Sort {
			return list[i].Sort < list[j].Sort
		}
		return list[i].ID < list[j].ID
	})
	out.TreasureHouseAwards = list
	return out, nil
}
