package social

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

// NewSectBlessLandRoutine 构造「宗门福地免费领奖」例程 (Mod_SectBlessLand_Base, Module 870, 仙盟城镇会话, 0 元宝)。
// 复用 OpenSectTownSession + FetchSectTownCredentials，查询宗门福地神树等级并自动领取未领的免费等级奖励 (870/3→870/4)。
func NewSectBlessLandRoutine() scheduler.ActivityRoutine {
	const townTimeout = 25 * time.Second
	const callTimeout = 5 * time.Second
	return scheduler.NewBaseRoutine(
		"sect_bless_land",
		"social",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -5),
		24*time.Hour,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if until, cached := stUnionNoFactionRecheckAt(session); cached {
				scheduler.ReportNotOpen(ctx, fmt.Sprintf("未加入宗门/仙盟（缓存至 %s）", until.Format("15:04")))
				return nil
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}
			roleID := session.RoleID()

			townCtx, townCancel := context.WithTimeout(ctx, townTimeout)
			defer townCancel()
			town, err := session.OpenSectTownSession(townCtx)
			if err != nil || town == nil {
				scheduler.ReportNotOpen(ctx, "宗门城镇会话暂不可用")
				return nil
			}
			defer town.Close()

			cred, err := session.FetchSectTownCredentials(townCtx)
			if err != nil {
				scheduler.ReportNotOpen(ctx, "未获取到宗门凭据")
				return nil
			}
			sectID := cred.LocalSectID
			if sectID <= 0 {
				sectID = cred.SectID
			}
			if sectID <= 0 {
				scheduler.ReportNotOpen(ctx, "尚未加入宗门")
				return nil
			}

			// 1. 查询活动阶段
			sCtx, sCancel := context.WithTimeout(ctx, callTimeout)
			stepResp, sErr := town.Call(sCtx, protocol.BuildSectBlessLandGetStepPacket(), protocol.ActionIDSectBlessLandGetStep)
			sCancel()
			if sErr != nil || stepResp == nil {
				scheduler.ReportNotOpen(ctx, "宗门福地暂未开放")
				return nil
			}

			// 2. 查询并领取神树等级免费奖 (870/3 -> 870/4)
			aCtx, aCancel := context.WithTimeout(ctx, callTimeout)
			pResp, pErr := town.Call(aCtx, protocol.BuildSectBlessLandTreeAwardPanelPacket(sectID), protocol.ActionIDSectBlessLandTreeAwardPanel)
			aCancel()
			if pErr != nil || pResp == nil {
				scheduler.ReportCompleted(ctx, "已巡检宗门福地（神树领奖面板无响应）")
				return nil
			}
			awards, parseErr := protocol.ParseSectBlessLandTreeAwards(pResp.Payload)
			if parseErr != nil || awards.Result != protocol.SectBlessLandSuccess {
				scheduler.ReportCompleted(ctx, "宗门福地当前阶段暂无可领神树奖励")
				return nil
			}

			claimed := 0
			for lv := int32(1); lv <= awards.NowLevel && lv <= 30; lv++ {
				if awards.Claimed[lv] {
					continue
				}
				cCtx, cCancel := context.WithTimeout(ctx, callTimeout)
				gResp, gErr := town.Call(cCtx, protocol.BuildSectBlessLandGetTreeAwardPacket(sectID, lv), protocol.ActionIDSectBlessLandGetTreeAward)
				cCancel()
				if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.SectBlessLandSuccess {
					claimed++
					slog.Info("宗门福地神树等级免费奖领取成功", "role_id", roleID, "sect_id", sectID, "tree_level", lv)
				}
				time.Sleep(120 * time.Millisecond)
			}

			if claimed > 0 {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("宗门福地神树 Lv.%d：已领取免费等级奖 ×%d", awards.NowLevel, claimed))
			} else {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("宗门福地神树 Lv.%d：免费等级奖已全部领完", awards.NowLevel))
			}
			return nil
		},
	)
}
