// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「诸法器冢 · 每日免费寻器/招灵」(Mod_TombArtifacts_Base, Module 801 / 0x0321)：
//   - 240 级完成万法界任务后开放，支持按配置选择「寻器」(type_id=1) 或「招灵」(type_id=2)；
//   - 拉取 801/0 状态与 801/1 主面板，仅在 free_times > 0 时调用 801/2 draw(type_id, DRAW_ONE=0) 消耗每日免费次数；
//   - 每次免费抽取后立即刷新 801/1 核验最新 free_times，绝不消耗寻缘诀道具，绝不消耗元宝（永不调用 buy_res）。
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

const (
	tombArtifactsCallTimeout  = 6 * time.Second
	tombArtifactsMaxFreeDraws = 10
)

// TombArtifactsConfig 控制诸法器冢每日免费抽卡策略。
type TombArtifactsConfig struct {
	// DrawType 目标卡池："xun_qi"(寻器, 默认) 或 "zhao_ling"(招灵)。
	DrawType string
}

// ResolveTombArtifactsDrawType 将配置字符串规范化为官方 type_id (1=寻器 / 2=招灵)。
func ResolveTombArtifactsDrawType(raw string) int32 {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "zhao_ling", "zhaoling", "2", "招灵", "召灵", "器灵":
		return protocol.TombArtifactsTypeZhaoLing
	default:
		return protocol.TombArtifactsTypeXunQi
	}
}

// NewTombArtifactsRoutine 构造诸法器冢每日免费寻器/招灵例程 (Mod 801)。
func NewTombArtifactsRoutine(cfg TombArtifactsConfig) scheduler.ActivityRoutine {
	targetTypeID := ResolveTombArtifactsDrawType(cfg.DrawType)
	targetLabel := protocol.TombArtifactsTypeName(targetTypeID)

	return scheduler.NewBaseRoutine(
		"tomb_artifacts",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				if err := jitter.Wait(ctx); err != nil {
					return err
				}
			}

			caller := kit.NewCaller(ctx, session, tombArtifactsCallTimeout)

			// 1. 查询 801/0 get_state（官方语义：1=今日存在免费抽取次数 _isFree，0=今日免费次数已用完）
			if stResp, stErr := caller.Call(
				protocol.BuildTombArtifactsGetStatePacket(),
				protocol.ActionIDTombArtifactsGetState,
			); stErr != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("诸法器冢状态查询无回包，视为未开启", "role_id", session.RoleID(), "error", stErr)
				scheduler.ReportNotOpen(ctx, "诸法器冢暂未开放或无回包")
				return nil
			} else if st, pErr := protocol.ParseTombArtifactsGetState(stResp.Payload); pErr == nil {
				slog.Info("诸法器冢免费状态", "role_id", session.RoleID(), "has_free", st == 1)
			}

			fetchPanel := func() (*protocol.TombArtifactsMainPanel, error) {
				resp, err := caller.Call(
					protocol.BuildTombArtifactsMainPanelPacket(targetTypeID),
					protocol.ActionIDTombArtifactsMainPanel,
				)
				if err != nil {
					if abort := caller.AbortErr(); abort != nil {
						return nil, abort
					}
					return nil, err
				}
				return protocol.ParseTombArtifactsMainPanel(resp.Payload)
			}

			panel, err := fetchPanel()
			if err != nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Warn("诸法器冢面板查询无回包", "role_id", session.RoleID(), "type", targetLabel, "error", err)
				scheduler.ReportNotOpen(ctx, "诸法器冢面板暂未开放或无回包")
				return nil
			}

			slog.Info("诸法器冢面板",
				"role_id", session.RoleID(),
				"type", targetLabel,
				"type_id", targetTypeID,
				"free_times", panel.FreeTimes,
				"res_num", panel.ResNum,
				"draw_times", panel.DrawTimes,
			)

			var (
				drawn    int
				packFull bool
			)

			// 2. 仅消耗每日免费次数 (free_times > 0)，严守 0 元宝与 0 道具消耗红线
			for panel.FreeTimes > 0 && drawn < tombArtifactsMaxFreeDraws {
				if jitter != nil {
					if err := jitter.Wait(ctx); err != nil {
						return err
					}
				}
				dResp, dErr := caller.Call(
					protocol.BuildTombArtifactsDrawPacket(targetTypeID, protocol.TombArtifactsDrawOne),
					protocol.ActionIDTombArtifactsDraw,
				)
				if dErr != nil {
					if abort := caller.AbortErr(); abort != nil {
						return abort
					}
					slog.Warn("诸法器冢免费抽取无回包",
						"role_id", session.RoleID(), "type", targetLabel, "error", dErr)
					break
				}
				res, pErr := protocol.ParseTombArtifactsDrawResult(dResp.Payload)
				if pErr != nil {
					slog.Warn("诸法器冢免费抽取回包解析失败",
						"role_id", session.RoleID(), "type", targetLabel, "error", pErr)
					break
				}
				switch res.Result {
				case protocol.TombArtifactsResultSuccess:
					drawn++
					slog.Info("诸法器冢免费抽取成功",
						"role_id", session.RoleID(),
						"type", targetLabel,
						"awards", len(res.Awards),
					)
					// 立即刷新面板核验剩余免费次数，避免误耗寻缘诀
					updated, fErr := fetchPanel()
					if fErr != nil {
						if abort := caller.AbortErr(); abort != nil {
							return abort
						}
						panel.FreeTimes = 0
					} else {
						panel = updated
					}
				case protocol.TombArtifactsResultItemPackFull:
					packFull = true
					slog.Warn("背包已满，暂停诸法器冢免费抽取", "role_id", session.RoleID(), "type", targetLabel)
				case protocol.TombArtifactsResultFunctionNoOpen:
					scheduler.ReportNotOpen(ctx, "诸法器冢功能未开启")
					return nil
				default:
					slog.Info("诸法器冢免费抽取结束",
						"role_id", session.RoleID(),
						"type", targetLabel,
						"code", res.Result,
						"desc", protocol.TombArtifactsResultDesc(res.Result),
					)
					panel.FreeTimes = 0
				}
				if packFull {
					break
				}
			}

			items := []scheduler.ProgressItem{
				{
					Key:    "free_draw",
					Label:  fmt.Sprintf("每日免费%s", targetLabel),
					Status: "done",
					Detail: fmt.Sprintf("本次免费抽取 %d 次，剩余免费 %d 次（寻缘诀余量 %d）", drawn, panel.FreeTimes, panel.ResNum),
				},
			}
			if packFull {
				items[0].Status = "blocked"
				summary := fmt.Sprintf("诸法器冢(%s) 背包已满暂停，本次已免费抽 %d 次（余免费 %d 次）", targetLabel, drawn, panel.FreeTimes)
				scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
					StatusHint: scheduler.StatusWaitingResource,
					Summary:    summary,
					Items:      items,
				})
				return scheduler.NewCooldown(30*time.Minute, "诸法器冢免费抽取时背包已满")
			}

			summary := fmt.Sprintf("诸法器冢(%s)：本次免费抽取 %d 次，今日免费次数已用完（寻缘诀 %d）", targetLabel, drawn, panel.ResNum)
			if drawn == 0 && panel.FreeTimes == 0 {
				summary = fmt.Sprintf("诸法器冢(%s)：今日免费次数已用完（寻缘诀 %d）", targetLabel, panel.ResNum)
			}
			scheduler.ReportProgress(ctx, scheduler.RoutineProgress{
				StatusHint: scheduler.StatusCompleted,
				Summary:    summary,
				Items:      items,
			})
			return nil
		},
	)
}
