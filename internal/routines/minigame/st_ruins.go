package minigame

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

const stRuinsTimeout = 5 * time.Second

// NewStRuinsRoutine 构造「仙界废墟探索与玉盘合成」例程 (Mod_StRuins_Base, Module 189, 仙界跨服, 纯 0 元宝)。
func NewStRuinsRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"st_ruins",
		"minigame",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -6),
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

			qCtx, qCancel := context.WithTimeout(ctx, stRuinsTimeout)
			infoResp, err := cross.Call(qCtx, protocol.BuildStRuinsInfoPacket(), protocol.ActionIDStRuinsInfo)
			qCancel()
			if err != nil || infoResp == nil {
				scheduler.ReportNotOpen(ctx, "仙界废墟无回包（可能未开放）")
				return nil
			}
			info, err := protocol.ParseStRuinsInfo(infoResp.Payload)
			if err != nil {
				scheduler.ReportNotOpen(ctx, "仙界废墟暂未开放")
				return nil
			}

			var notes []string
			explored := 0
			for _, node := range info.Nodes {
				if node.Pos <= 0 || node.State != 0 {
					continue
				}
				fCtx, fCancel := context.WithTimeout(ctx, stRuinsTimeout)
				fResp, fErr := cross.Call(fCtx, protocol.BuildStRuinsFindScrapPacket(node.Pos), protocol.ActionIDStRuinsFindScrap)
				fCancel()
				if fErr != nil || fResp == nil || len(fResp.Payload) < 1 {
					break
				}
				if fResp.Payload[0] != protocol.StRuinsSuccess {
					break
				}
				explored++
				slog.Info("仙界废墟免费探索成功", "role_id", roleID, "pos", node.Pos)
				time.Sleep(180 * time.Millisecond)
			}
			if explored > 0 {
				notes = append(notes, fmt.Sprintf("探索×%d", explored))
			}

			// 尝试免费合成玉盘 (189/6) 与上交玉盘领奖 (189/7)
			mCtx, mCancel := context.WithTimeout(ctx, stRuinsTimeout)
			mResp, mErr := cross.Call(mCtx, protocol.BuildStRuinsMergePacket(), protocol.ActionIDStRuinsMerge)
			mCancel()
			if mErr == nil && mResp != nil && len(mResp.Payload) >= 1 && mResp.Payload[0] == protocol.StRuinsSuccess {
				slog.Info("仙界废墟玉盘合成成功", "role_id", roleID)
				notes = append(notes, "合成玉盘")
			}

			dCtx, dCancel := context.WithTimeout(ctx, stRuinsTimeout)
			dResp, dErr := cross.Call(dCtx, protocol.BuildStRuinsDeliveryPacket(), protocol.ActionIDStRuinsDelivery)
			dCancel()
			if dErr == nil && dResp != nil && len(dResp.Payload) >= 1 && dResp.Payload[0] == protocol.StRuinsSuccess {
				slog.Info("仙界废墟玉盘上交领奖成功", "role_id", roleID)
				notes = append(notes, "上交领奖")
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "仙界废墟已完成："+strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, "仙界废墟今日探索已完成")
			}
			return nil
		},
	)
}
