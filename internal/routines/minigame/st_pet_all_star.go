package minigame

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const petAllStarTimeout = 5 * time.Second

// NewStPetAllStarRoutine 构造「宠物全明星 PVE 悬赏」例程 (Mod_StPetAllStar_Base, Module 289, 仙界跨服, 纯 0 元宝)。
// 在 PVE 开放期间自动领取已完成悬赏奖励 (289/6) 并挑选最高品质空闲宠物接取免费悬赏 (289/5)。
func NewStPetAllStarRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"st_pet_all_star",
		"minigame",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -7),
		24*time.Hour,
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

			cross, err := session.OpenCrossServerSession(ctx)
			if err != nil || cross == nil {
				scheduler.ReportNotOpen(ctx, "仙界跨服会话暂不可用")
				return nil
			}
			defer cross.Close()

			sCtx, sCancel := context.WithTimeout(ctx, petAllStarTimeout)
			stResp, err := cross.Call(sCtx, protocol.BuildStPetAllStarStatusPacket(), protocol.ActionIDStPetAllStarStatus)
			sCancel()
			if err != nil || stResp == nil || len(stResp.Payload) < 1 || stResp.Payload[0] != protocol.StPetAllStarStatusPVE {
				scheduler.ReportNotOpen(ctx, "宠物全明星 PVE 当前未开放")
				return nil
			}

			var notes []string
			// 1. 先尝试领取已完成悬赏奖励 (289/6)
			aCtx, aCancel := context.WithTimeout(ctx, petAllStarTimeout)
			aResp, aErr := cross.Call(aCtx, protocol.BuildStPetAllStarGetAwardPacket(), protocol.ActionIDStPetAllStarGetAward)
			aCancel()
			if aErr == nil && aResp != nil && len(aResp.Payload) >= 1 && aResp.Payload[0] == protocol.StPetAllStarSuccess {
				slog.Info("宠物全明星PVE悬赏奖励领取成功", "role_id", roleID)
				notes = append(notes, "领PVE悬赏奖")
			}

			// 2. 拉取空闲宠物列表，挑选最高品质+最高等级的未锁定宠物接取免费悬赏 (289/5)
			pCtx, pCancel := context.WithTimeout(ctx, petAllStarTimeout)
			pResp, pErr := cross.Call(pCtx, protocol.BuildStPetAllStarPvePetsPacket(), protocol.ActionIDStPetAllStarPvePets)
			pCancel()
			if pErr == nil && pResp != nil {
				if pets, parseErr := protocol.ParseStPetAllStarPvePets(pResp.Payload); parseErr == nil {
					var freePets []protocol.StPetAllStarPvePet
					for _, pt := range pets {
						if pt.PetID > 0 && pt.LockFlag == 0 {
							freePets = append(freePets, pt)
						}
					}
					sort.Slice(freePets, func(i, j int) bool {
						if freePets[i].Quality != freePets[j].Quality {
							return freePets[i].Quality > freePets[j].Quality
						}
						return freePets[i].Level > freePets[j].Level
					})
					if len(freePets) > 0 {
						take := len(freePets)
						if take > 3 {
							take = 3
						}
						ids := make([]int16, 0, take)
						for i := 0; i < take; i++ {
							ids = append(ids, int16(freePets[i].PetID))
						}
						if pkt, bErr := protocol.BuildStPetAllStarAcceptQuestPacket(ids); bErr == nil {
							qCtx, qCancel := context.WithTimeout(ctx, petAllStarTimeout)
							qResp, qErr := cross.Call(qCtx, pkt, protocol.ActionIDStPetAllStarAcceptQuest)
							qCancel()
							if qErr == nil && qResp != nil && len(qResp.Payload) >= 1 && qResp.Payload[0] == protocol.StPetAllStarSuccess {
								slog.Info("宠物全明星PVE悬赏接取成功", "role_id", roleID, "pets", len(ids))
								notes = append(notes, fmt.Sprintf("派出%d只宠物做悬赏", len(ids)))
							}
						}
					}
				}
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "宠物全明星PVE："+strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "宠物全明星PVE已巡检完毕")
			}
			return nil
		},
	)
}
