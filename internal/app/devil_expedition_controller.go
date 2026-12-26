package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

const (
	devilExpTumoLingItemID int32 = 6192
	devilExpTumoLingCost   int32 = 10
)

// DevilExpeditionController 实现 web.DevilExpeditionController，100% 只读查询：
//   - 2/107 get_the_item_num(6192) 读取真实屠魔令持有数
//   - 429/1 activity_status + 429/2 open_match_panel 读取阴阳石/隐仙石/魔神魔灵的已获得与本周进度
//   - 若处于周一～周四非活动时段，自动展示最近一次采集到的面板材料快照并实时更新屠魔令个数。
type DevilExpeditionController struct {
	sessions *SessionManager
	dict     dictionary.Repository

	mu        sync.RWMutex
	lastPanel map[string]*web.DevilExpeditionSnapshot
}

// NewDevilExpeditionController 构造魔界远征只读控制器。
func NewDevilExpeditionController(sessions *SessionManager, dict dictionary.Repository) *DevilExpeditionController {
	return &DevilExpeditionController{
		sessions:  sessions,
		dict:      dict,
		lastPanel: make(map[string]*web.DevilExpeditionSnapshot),
	}
}

func (c *DevilExpeditionController) lookupSession(roleID string) (*client.RoleSession, error) {
	if c == nil || c.sessions == nil {
		return nil, web.ErrDevilExpeditionNotConnected
	}
	sess, ok := c.sessions.GetSession(roleID)
	if !ok || sess == nil {
		return nil, web.ErrDevilExpeditionRoleNotFound
	}
	if sess.State() != client.StateActive {
		return nil, web.ErrDevilExpeditionNotConnected
	}
	return sess, nil
}

func (c *DevilExpeditionController) roleName(roleID int32) string {
	if roleID <= 0 {
		return "未知魔神"
	}
	if c.dict != nil {
		if rt, err := c.dict.GetRoleType(int(roleID)); err == nil && rt != nil && rt.Name != "" {
			return rt.Name
		}
	}
	return fmt.Sprintf("魔神 #%d", roleID)
}

// GetDevilExpedition 实时只读拉取单角色的屠魔令与阴阳石/隐仙石/魔神魔灵进度。
func (c *DevilExpeditionController) GetDevilExpedition(ctx context.Context, roleID string) (*web.DevilExpeditionSnapshot, error) {
	sess, err := c.lookupSession(roleID)
	if err != nil {
		return nil, err
	}
	qCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()

	ps := sess.GetPlayerState()
	charName := ps.OriginNickName
	if charName == "" {
		charName = roleID
	}

	snap := &web.DevilExpeditionSnapshot{
		RoleID:        roleID,
		CharacterName: charName,
		TumoLingCost:  devilExpTumoLingCost,
		YinYang:       web.DevilExpeditionMaterialDTO{Name: "阴阳石"},
		Hermit:        web.DevilExpeditionMaterialDTO{Name: "隐仙石"},
		MonsterGods:   []web.DevilExpeditionSoulDTO{},
		SyncedAt:      time.Now().Format(time.RFC3339),
	}

	callPacket := func(pkt *protocol.Packet, expectAct uint32, timeout time.Duration) (*protocol.Packet, error) {
		cCtx, cCancel := context.WithTimeout(qCtx, timeout)
		defer cCancel()
		return sess.Call(cCtx, pkt, expectAct)
	}

	// 1) 查询 429/1 活动状态（先发无参只读包以稳定 PrevAct 链）
	callTimeout := 6 * time.Second
	if resp, err := callPacket(protocol.BuildDevilActivityStatusPacket(), protocol.ActionIDDevilActivityStatus, callTimeout); err == nil && resp != nil {
		if st, pErr := protocol.ParseDevilActivityStatus(resp.Payload); pErr == nil {
			snap.ActivityOpen = st == protocol.DevilActivityOpen
		}
	}

	// 2) 查询 2/107 真实屠魔令数量 (item_id=6192)
	if num, nErr := sess.GetItemNum(qCtx, devilExpTumoLingItemID); nErr == nil {
		snap.TumoLingNum = num
		snap.TumoLingSource = "item"
	} else {
		snap.TumoLingSource = "unavailable"
	}

	// 3) 若活动开放，查询 429/2 匹配面板获取阴阳石 / 隐仙石 / 魔神魔灵，随后发 429/3 关闭面板
	if snap.ActivityOpen {
		if pResp, err := callPacket(protocol.BuildDevilMatchPanelPacket(), protocol.ActionIDDevilMatchPanel, callTimeout); err == nil && pResp != nil {
			// 礼貌关闭匹配面板，避免影响后续例程
			_, _ = callPacket(protocol.BuildDevilCloseMatchPanelPacket(), protocol.ActionIDDevilCloseMatchPanel, 2*time.Second)
			if panel, pErr := protocol.ParseDevilMatchPanel(pResp.Payload); pErr == nil && panel != nil {
				snap.PanelResult = panel.Result
				snap.PanelTumoLingNum = panel.TumoLingNum
				if snap.TumoLingSource == "unavailable" {
					snap.TumoLingNum = panel.TumoLingNum
					snap.TumoLingSource = "panel"
				}
				if panel.Result == protocol.DevilResultSuccess {
					snap.PanelOK = true
					snap.StatusText = "活动开放"
					snap.FastTimes = panel.FastTimes
					snap.LeftJoin = panel.LeftJoin
					snap.YinYang = web.DevilExpeditionMaterialDTO{
						Name:    "阴阳石",
						Total:   panel.TotalStone,
						Week:    panel.WeekStone,
						WeekMax: panel.WeekStoneMax,
						Capped:  panel.WeekStoneMax > 0 && panel.WeekStone >= panel.WeekStoneMax,
					}
					snap.Hermit = web.DevilExpeditionMaterialDTO{
						Name:    "隐仙石",
						Total:   panel.TotalStone2,
						Week:    panel.WeekStone2,
						WeekMax: panel.WeekStone2Max,
						Capped:  panel.WeekStone2Max > 0 && panel.WeekStone2 >= panel.WeekStone2Max,
					}
					souls := make([]web.DevilExpeditionSoulDTO, 0, len(panel.Souls))
					var mgTotal, mgWeek, mgWeekMax int32
					allCapped := len(panel.Souls) > 0
					for _, s := range panel.Souls {
						wMax := s.WeekMaxSoul
						if wMax <= 0 {
							wMax = 20
						}
						capped := s.WeekSoul >= wMax
						if !capped {
							allCapped = false
						}
						mgTotal += s.TotalSoul
						mgWeek += s.WeekSoul
						mgWeekMax += wMax
						souls = append(souls, web.DevilExpeditionSoulDTO{
							RoleID:   s.RoleID,
							RoleName: c.roleName(s.RoleID),
							Total:    s.TotalSoul,
							Week:     s.WeekSoul,
							WeekMax:  wMax,
							Capped:   capped,
						})
					}
					snap.MonsterGods = souls
					snap.MonsterGodTotal = mgTotal
					snap.MonsterGodWeek = mgWeek
					snap.MonsterGodWeekMax = mgWeekMax
					snap.MonsterGodCapped = allCapped

					// 缓存最新有效面板，便于非活动时段回显材料总量
					cp := *snap
					cp.MonsterGods = append([]web.DevilExpeditionSoulDTO(nil), souls...)
					c.mu.Lock()
					c.lastPanel[roleID] = &cp
					c.mu.Unlock()
				} else {
					snap.StatusText = fmt.Sprintf("暂未解锁（面板状态：%s）", protocol.DevilResultText(panel.Result))
				}
			} else {
				snap.StatusText = "魔界远征面板解析失败"
			}
		} else {
			snap.StatusText = "魔界远征面板暂未响应，请稍后重试"
		}
	} else {
		snap.StatusText = "当前非活动时段（每周五～周日开放）"
		c.mu.RLock()
		cached := c.lastPanel[roleID]
		c.mu.RUnlock()
		if cached != nil {
			snap.PanelCached = true
			snap.YinYang = cached.YinYang
			snap.Hermit = cached.Hermit
			snap.MonsterGodTotal = cached.MonsterGodTotal
			snap.MonsterGodWeek = cached.MonsterGodWeek
			snap.MonsterGodWeekMax = cached.MonsterGodWeekMax
			snap.MonsterGodCapped = cached.MonsterGodCapped
			snap.MonsterGods = append([]web.DevilExpeditionSoulDTO(nil), cached.MonsterGods...)
		}
	}

	return snap, nil
}
