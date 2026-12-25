package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

const treasureFreeTimeout = 5 * time.Second

// NewTreasureFreeClaimsRoutine 构造「神兵祝福与先天至宝免费领奖」例程：
//  1. 神兵祝福免费礼 (Mod_MagicArms_Base 131/12→13)：仅对 is_reach==1 && is_get==0 发送 type=0 免费档（绝不触碰 type=1 元宝折扣档）
//  2. 先天至宝灵根积分奖 (Mod_NaturalTreasure_Base 585/3→4)：领取所有已达标且未领取的免费积分档
func NewTreasureFreeClaimsRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"treasure_free_claims",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -2),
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
			var notes []string

			// 1. 神兵祝福免费礼包 (Mod 131/12 -> 131/13 type=0)
			mCtx, mCancel := context.WithTimeout(ctx, treasureFreeTimeout)
			mResp, err := session.Call(mCtx, protocol.BuildMagicArmsBlessInfoPacket(), protocol.ActionIDMagicArmsBlessInfo)
			mCancel()
			if err == nil && mResp != nil {
				if entries, pErr := protocol.ParseMagicArmsBlessInfo(mResp.Payload); pErr == nil {
					claimedArms := 0
					for _, e := range entries {
						if e.IsReach != 1 || e.IsGet != 0 {
							continue
						}
						pkt, bErr := protocol.BuildMagicArmsFreeBlessGiftPacket(e.MagicArmsID)
						if bErr != nil {
							continue
						}
						cCtx, cCancel := context.WithTimeout(ctx, treasureFreeTimeout)
						gResp, gErr := session.Call(cCtx, pkt, protocol.ActionIDMagicArmsBlessGift)
						cCancel()
						if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.MagicArmsResultSuccess {
							claimedArms++
							slog.Info("神兵祝福免费礼领取成功", "role_id", roleID, "magic_arms_id", e.MagicArmsID)
						}
						time.Sleep(120 * time.Millisecond)
					}
					if claimedArms > 0 {
						notes = append(notes, fmt.Sprintf("神兵祝福免费礼×%d", claimedArms))
					}
				}
			}

			// 2. 先天至宝积分奖励 (Mod 585/3 -> 585/4)
			nCtx, nCancel := context.WithTimeout(ctx, treasureFreeTimeout)
			nResp, err := session.Call(nCtx, protocol.BuildNaturalTreasureScoreInfoPacket(), protocol.ActionIDNaturalTreasureScoreInfo)
			nCancel()
			if err == nil && nResp != nil {
				if info, pErr := protocol.ParseNaturalTreasureScoreInfo(nResp.Payload); pErr == nil {
					claimedNT := 0
					for _, tier := range protocol.NaturalTreasureScoreTiers {
						if info.CurScore < tier.NeedScore || info.Gained[tier.ID] {
							continue
						}
						pkt, bErr := protocol.BuildNaturalTreasureScoreGainPacket(tier.ID)
						if bErr != nil {
							continue
						}
						cCtx, cCancel := context.WithTimeout(ctx, treasureFreeTimeout)
						gResp, gErr := session.Call(cCtx, pkt, protocol.ActionIDNaturalTreasureScoreGain)
						cCancel()
						if gErr == nil && gResp != nil && len(gResp.Payload) >= 1 && gResp.Payload[0] == protocol.NaturalTreasureResultSuccess {
							claimedNT++
							slog.Info("先天至宝积分免费奖领取成功", "role_id", roleID, "tier_id", tier.ID, "score", info.CurScore)
						}
						time.Sleep(120 * time.Millisecond)
					}
					if claimedNT > 0 {
						notes = append(notes, fmt.Sprintf("先天至宝免费奖×%d", claimedNT))
					}
				}
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "已领取："+strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "神兵祝福免费礼与先天至宝积分奖暂无待领档位")
			}
			return nil
		},
	)
}
