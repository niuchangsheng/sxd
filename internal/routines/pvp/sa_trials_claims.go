package pvp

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

const saTrialsTimeout = 5 * time.Second

// NewSaTrialsClaimsRoutine 构造「圣域秘境探宝免费开箱领奖」例程 (Mod_SaTrials_Base, Module 511, 圣域连接, 0 元宝)。
// 严禁调用 reset_trials (511/1, 消耗元宝)，仅免费开启已解锁宝箱 (511/3) 与领取阶段奖 (511/6)。
func NewSaTrialsClaimsRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"sa_trials_claims",
		"pvp",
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

			saint, err := session.OpenSaintAreaSession(ctx)
			if err != nil || saint == nil {
				scheduler.ReportNotOpen(ctx, "圣域会话暂不可用")
				return nil
			}
			defer saint.Close()

			pCtx, pCancel := context.WithTimeout(ctx, saTrialsTimeout)
			pResp, err := saint.Call(pCtx, protocol.BuildSaTrialsPanelInfoPacket(), protocol.ActionIDSaTrialsPanelInfo)
			pCancel()
			if err != nil || pResp == nil || len(pResp.Payload) < 1 || pResp.Payload[0] != protocol.SaTrialsSuccess {
				scheduler.ReportNotOpen(ctx, "圣域秘境探宝暂未开放")
				return nil
			}

			var notes []string
			opened := 0
			for i := 0; i < 5; i++ {
				bCtx, bCancel := context.WithTimeout(ctx, saTrialsTimeout)
				bResp, bErr := saint.Call(bCtx, protocol.BuildSaTrialsOpenBoxPacket(), protocol.ActionIDSaTrialsOpenBox)
				bCancel()
				if bErr != nil || bResp == nil || len(bResp.Payload) < 1 || bResp.Payload[0] != protocol.SaTrialsSuccess {
					break
				}
				opened++
				slog.Info("圣域秘境探宝免费开箱成功", "role_id", roleID)
				time.Sleep(150 * time.Millisecond)
			}
			if opened > 0 {
				notes = append(notes, fmt.Sprintf("开箱×%d", opened))
			}

			sCtx, sCancel := context.WithTimeout(ctx, saTrialsTimeout)
			sResp, sErr := saint.Call(sCtx, protocol.BuildSaTrialsGainStepAwardPacket(), protocol.ActionIDSaTrialsGainStepAward)
			sCancel()
			if sErr == nil && sResp != nil && len(sResp.Payload) >= 1 && sResp.Payload[0] == protocol.SaTrialsSuccess {
				slog.Info("圣域秘境探宝阶段奖励领取成功", "role_id", roleID)
				notes = append(notes, "领阶段奖")
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "圣域秘境探宝已领取："+strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "圣域秘境探宝暂无待开宝箱或待领阶段奖")
			}
			return nil
		},
	)
}
