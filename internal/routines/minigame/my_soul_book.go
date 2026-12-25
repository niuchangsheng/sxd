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

const mySoulBookTimeout = 5 * time.Second

// NewMySoulBookRoutine 构造「仙幽魂灵图鉴领奖」例程 (Mod_MySoulBook_Base, Module 790, 主服, 纯 0 元宝)。
// 与 mystic_hunt (仙幽猎境) 形成闭环：自动领取首次捕获魂灵图鉴奖励 (790/2) 与阶段累计收集奖励 (790/3)。
func NewMySoulBookRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"my_soul_book",
		"minigame",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseStandard, -9),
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

			pCtx, pCancel := context.WithTimeout(ctx, mySoulBookTimeout)
			pResp, err := session.Call(pCtx, protocol.BuildMySoulBookPanelPacket(), protocol.ActionIDMySoulBookPanel)
			pCancel()
			if err != nil || pResp == nil {
				scheduler.ReportNotOpen(ctx, "仙幽魂灵图鉴面板无回包（暂未开放）")
				return nil
			}
			panel, err := protocol.ParseMySoulBookPanel(pResp.Payload)
			if err != nil {
				scheduler.ReportNotOpen(ctx, "仙幽魂灵图鉴暂未开放")
				return nil
			}

			var notes []string
			// 1. 领取魂灵首次捕获/图鉴奖励 (790/2)
			capClaimed := 0
			for _, s := range panel.Souls {
				if s.HuntSoulID <= 0 || s.IsHaveAward == 0 {
					continue
				}
				cCtx, cCancel := context.WithTimeout(ctx, mySoulBookTimeout)
				cResp, cErr := session.Call(cCtx, protocol.BuildMySoulBookCaptureAwardPacket(s.HuntSoulID), protocol.ActionIDMySoulBookCaptureAward)
				cCancel()
				if cErr == nil && cResp != nil && len(cResp.Payload) >= 1 && cResp.Payload[0] == protocol.MySoulBookSuccess {
					capClaimed++
					slog.Info("仙幽魂灵图鉴捕获奖励领取成功", "role_id", roleID, "hunt_soul_id", s.HuntSoulID)
				}
				time.Sleep(120 * time.Millisecond)
			}
			if capClaimed > 0 {
				notes = append(notes, fmt.Sprintf("图鉴首捕奖×%d", capClaimed))
			}

			// 2. 循环领取阶段累计收集奖励 (790/3)
			stepClaimed := 0
			for i := 0; i < 20; i++ {
				sCtx, sCancel := context.WithTimeout(ctx, mySoulBookTimeout)
				sResp, sErr := session.Call(sCtx, protocol.BuildMySoulBookStepAwardPacket(), protocol.ActionIDMySoulBookStepAward)
				sCancel()
				if sErr != nil || sResp == nil || len(sResp.Payload) < 1 || sResp.Payload[0] != protocol.MySoulBookSuccess {
					break
				}
				stepClaimed++
				slog.Info("仙幽魂灵图鉴阶段收集奖励领取成功", "role_id", roleID, "step_value", panel.StepValue)
				time.Sleep(120 * time.Millisecond)
			}
			if stepClaimed > 0 {
				notes = append(notes, fmt.Sprintf("阶段收集奖×%d", stepClaimed))
			}

			if len(notes) > 0 {
				scheduler.ReportCompleted(ctx, "仙幽魂灵图鉴已领取："+strings.Join(notes, "、"))
			} else {
				scheduler.ReportCompleted(ctx, fmt.Sprintf("仙幽魂灵图鉴暂无待领奖励（当前收集值 %d）", panel.StepValue))
			}
			return nil
		},
	)
}
