package daily

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const (
	weekendPracticeTimeout = 5 * time.Second
	weekendMaxPartnerLevel = 300
)

// matchesWeekendPracticeTarget 判断某伙伴是否命中用户显式配置的周末修炼目标名单（PartnerRoleIDs 或 PartnerNames）。
func matchesWeekendPracticeTarget(
	playerRoleID, roleID int32,
	cfg config.WeekendPracticeConfig,
	nameOf func(roleID int32) string,
) bool {
	for _, wantID := range cfg.PartnerRoleIDs {
		if wantID <= 0 {
			continue
		}
		if playerRoleID == wantID || roleID == wantID {
			return true
		}
	}
	if len(cfg.PartnerNames) > 0 && nameOf != nil {
		partnerName := strings.TrimSpace(nameOf(roleID))
		if partnerName != "" {
			for _, rawName := range cfg.PartnerNames {
				want := strings.TrimSpace(rawName)
				if want == "" {
					continue
				}
				if strings.EqualFold(partnerName, want) || strings.Contains(partnerName, want) {
					return true
				}
			}
		}
	}
	return false
}

// shouldStartOccupiedWeekendRoom 判断“空闲但房间内原本已有伙伴”的修炼房间是否允许直接启动。
// 当未开启兜底（EffectiveAutoFallback == false）且用户显式配置了目标名单时，
// 若房间里存在不在名单内的伙伴，则禁止启动，防止误升非目标伙伴。
func shouldStartOccupiedWeekendRoom(
	rm protocol.WeekendPracticeRoom,
	cfg config.WeekendPracticeConfig,
	nameOf func(roleID int32) string,
) bool {
	if len(rm.Roles) == 0 {
		return true
	}
	if cfg.EffectiveAutoFallback() || !cfg.HasConfiguredPartners() {
		return true
	}
	for _, rr := range rm.Roles {
		if !matchesWeekendPracticeTarget(rr.PlayerRoleID, rr.RoleID, cfg, nameOf) {
			return false
		}
	}
	return true
}

// SelectWeekendPracticeCandidate 按用户配置的伙伴优先级从空闲候选列表中挑选要放入周末修炼房间的伙伴：
//  1. 先匹配 cfg.PartnerRoleIDs（同时兼容 player_role_id 与 game role_id）；
//  2. 再匹配 cfg.PartnerNames（支持精确/子串匹配，如 "仙水灵"、"圣宇文拓"）；
//  3. 若未命中且 cfg.EffectiveAutoFallback() 为 true，自动兜底选择等级最低的未满级 (<300) 空闲伙伴。
func SelectWeekendPracticeCandidate(
	candidates []protocol.WeekendPracticeCandidate,
	cfg config.WeekendPracticeConfig,
	nameOf func(roleID int32) string,
	used map[int32]bool,
) (protocol.WeekendPracticeCandidate, bool) {
	idle := make([]protocol.WeekendPracticeCandidate, 0, len(candidates))
	for _, c := range candidates {
		if c.PlayerRoleID <= 0 || c.State != protocol.WeekendPracticeRoleIdle || used[c.PlayerRoleID] {
			continue
		}
		idle = append(idle, c)
	}
	if len(idle) == 0 {
		return protocol.WeekendPracticeCandidate{}, false
	}

	// 1. 按配置的 ID 优先级匹配 (兼容 player_role_id 与 role_id)
	for _, wantID := range cfg.PartnerRoleIDs {
		if wantID <= 0 {
			continue
		}
		for _, c := range idle {
			if c.PlayerRoleID == wantID || c.RoleID == wantID {
				return c, true
			}
		}
	}

	// 2. 按配置的伙伴名称优先级匹配
	if len(cfg.PartnerNames) > 0 && nameOf != nil {
		for _, rawName := range cfg.PartnerNames {
			want := strings.TrimSpace(rawName)
			if want == "" {
				continue
			}
			// 先精确匹配
			for _, c := range idle {
				if strings.EqualFold(strings.TrimSpace(nameOf(c.RoleID)), want) {
					return c, true
				}
			}
			// 再子串匹配（例如写 "水灵" 匹配 "仙水灵"）
			for _, c := range idle {
				if strings.Contains(nameOf(c.RoleID), want) {
					return c, true
				}
			}
		}
	}

	// 3. 兜底：若允许自动兜底，挑选等级最低的未满级空闲伙伴
	if !cfg.EffectiveAutoFallback() {
		return protocol.WeekendPracticeCandidate{}, false
	}
	nonMax := make([]protocol.WeekendPracticeCandidate, 0, len(idle))
	for _, c := range idle {
		if c.Level < weekendMaxPartnerLevel {
			nonMax = append(nonMax, c)
		}
	}
	if len(nonMax) == 0 {
		return protocol.WeekendPracticeCandidate{}, false
	}
	sort.Slice(nonMax, func(i, j int) bool {
		if nonMax[i].Level != nonMax[j].Level {
			return nonMax[i].Level < nonMax[j].Level
		}
		return nonMax[i].PlayerRoleID < nonMax[j].PlayerRoleID
	})
	return nonMax[0], true
}

// NewWeekendPracticeRoutine 构造「周末修炼自动挂机收经验」例程 (Mod_WeekendPractice_Base, Module 409, 主服, 纯 0 元宝)。
// 支持通过 scheduler.weekend_practice 自由指定想挂机的伙伴列表；收取经验硬编码 NORMAL=18，绝不触发元宝多倍或解锁付费房间。
func NewWeekendPracticeRoutine(cfg config.WeekendPracticeConfig, dictRepo dictionary.Repository) scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"weekend_practice",
		"daily",
		scheduler.ScheduleLoop,
		scheduler.PhasePriority(scheduler.PhaseStandard, -3),
		2*time.Hour,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}
			roleID := session.RoleID()

			stResp, err := callWeekend(ctx, session, protocol.BuildWeekendPracticeGetStatePacket(), protocol.ActionIDWeekendPracticeGetState)
			if err != nil || stResp == nil || len(stResp.Payload) < 1 {
				scheduler.ReportNotOpen(ctx, "周末修炼面板无回包（暂未开放）")
				return scheduler.NewCooldown(2*time.Hour, "周末修炼面板暂不可用")
			}
			if stResp.Payload[0] != protocol.WeekendPracticeOpen {
				scheduler.ReportNotOpen(ctx, "周末修炼当前未开放（仅周末开启）")
				return scheduler.NewCooldownUntil(scheduler.NextDailyReset(time.Now()), "周末修炼当前未开放（仅周末开启）")
			}

			pResp, err := callWeekend(ctx, session, protocol.BuildWeekendPracticeOpenPanelPacket(), protocol.ActionIDWeekendPracticeOpenPanel)
			if err != nil || pResp == nil {
				return fmt.Errorf("查询周末修炼房间失败: %w", err)
			}
			rooms, err := protocol.ParseWeekendPracticeOpenPanel(pResp.Payload)
			if err != nil {
				return err
			}

			var notes []string
			// 1. 先免费收取所有已完成 (FINISH=4) 房间的经验（严格 NORMAL=18，0 元宝）
			claimed := 0
			for i := range rooms {
				if rooms[i].PracticeState != protocol.WeekendPracticeStateFinish {
					continue
				}
				eResp, eErr := callWeekend(ctx, session, protocol.BuildWeekendPracticeGetExpFreePacket(rooms[i].RoomID), protocol.ActionIDWeekendPracticeGetExp)
				if eErr == nil && eResp != nil && len(eResp.Payload) >= 1 && eResp.Payload[0] == protocol.WeekendPracticeSuccess {
					claimed++
					slog.Info("周末修炼免费经验领取成功", "role_id", roleID, "room_id", rooms[i].RoomID)
				}
				time.Sleep(150 * time.Millisecond)
			}
			if claimed > 0 {
				notes = append(notes, fmt.Sprintf("免费收经验×%d", claimed))
				if p2, e2 := callWeekend(ctx, session, protocol.BuildWeekendPracticeOpenPanelPacket(), protocol.ActionIDWeekendPracticeOpenPanel); e2 == nil && p2 != nil {
					if r2, pe2 := protocol.ParseWeekendPracticeOpenPanel(p2.Payload); pe2 == nil {
						rooms = r2
					}
				}
			}

			// 2. 为所有空闲房间 (NONE=2) 按用户自选伙伴优先级放入伙伴并开启修炼
			nameOf := func(gid int32) string {
				if dictRepo != nil {
					if r, rErr := dictRepo.GetRoleType(int(gid)); rErr == nil && r != nil && r.Name != "" {
						return r.Name
					}
				}
				return fmt.Sprintf("伙伴#%d", gid)
			}

			started := 0
			var candidates []protocol.WeekendPracticeCandidate
			candidatesLoaded := false
			used := make(map[int32]bool)
			for _, rm := range rooms {
				for _, rr := range rm.Roles {
					if rr.PlayerRoleID > 0 {
						used[rr.PlayerRoleID] = true
					}
				}
			}

			for _, rm := range rooms {
				if rm.PracticeState != protocol.WeekendPracticeStateNone {
					continue
				}
				// 若空闲房间原本站着非目标伙伴且未开启兜底，直接跳过，避免误升非目标伙伴
				if len(rm.Roles) > 0 && !shouldStartOccupiedWeekendRoom(rm, cfg, nameOf) {
					occupants := make([]string, 0, len(rm.Roles))
					for _, rr := range rm.Roles {
						occupants = append(occupants, nameOf(rr.RoleID))
					}
					slog.Info("周末修炼空闲房间存在非目标伙伴且未开启兜底，跳过启动",
						"role_id", roleID,
						"room_id", rm.RoomID,
						"occupants", strings.Join(occupants, ","),
					)
					continue
				}
				// 如果房间里还没有伙伴，按自选配置挑选伙伴放入
				if len(rm.Roles) == 0 {
					if !candidatesLoaded {
						candidatesLoaded = true
						rlResp, rlErr := callWeekend(ctx, session, protocol.BuildWeekendPracticeRoleListPacket(), protocol.ActionIDWeekendPracticeRoleList)
						if rlErr == nil && rlResp != nil {
							if parsed, pErr := protocol.ParseWeekendPracticeRoleList(rlResp.Payload); pErr == nil {
								candidates = parsed
							}
						}
					}
					chosen, ok := SelectWeekendPracticeCandidate(candidates, cfg, nameOf, used)
					if !ok {
						continue
					}
					sResp, sErr := callWeekend(ctx, session, protocol.BuildWeekendPracticeSelectRolePacket(rm.RoomID, chosen.PlayerRoleID), protocol.ActionIDWeekendPracticeSelect)
					if sErr != nil || sResp == nil || len(sResp.Payload) < 1 || sResp.Payload[0] != protocol.WeekendPracticeSuccess {
						continue
					}
					used[chosen.PlayerRoleID] = true
					slog.Info("周末修炼已放入自选伙伴", "role_id", roleID, "room_id", rm.RoomID, "partner", nameOf(chosen.RoleID), "level", chosen.Level)
					time.Sleep(120 * time.Millisecond)
				}

				stR, stE := callWeekend(ctx, session, protocol.BuildWeekendPracticeStartPacket(rm.RoomID), protocol.ActionIDWeekendPracticeStart)
				if stE == nil && stR != nil && len(stR.Payload) >= 1 && stR.Payload[0] == protocol.WeekendPracticeSuccess {
					started++
					slog.Info("周末修炼已启动挂机", "role_id", roleID, "room_id", rm.RoomID)
				}
				time.Sleep(150 * time.Millisecond)
			}
			if started > 0 {
				notes = append(notes, fmt.Sprintf("新开修炼×%d", started))
			}

			running := 0
			for _, rm := range rooms {
				if rm.PracticeState == protocol.WeekendPracticeStateRunning {
					running++
				}
			}
			if len(notes) > 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{Summary: strings.Join(notes, "、")})
			} else if running > 0 {
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{Summary: fmt.Sprintf("周末修炼挂机中（%d 个房间进行中）", running)})
			} else {
				scheduler.ReportCompleted(ctx, "周末修炼本周期已巡检完毕")
			}
			return nil
		},
	)
}

func callWeekend(ctx context.Context, s *client.RoleSession, pkt *protocol.Packet, respAct uint32) (*protocol.Packet, error) {
	cCtx, cancel := context.WithTimeout(ctx, weekendPracticeTimeout)
	defer cancel()
	return s.Call(cCtx, pkt, respAct)
}
