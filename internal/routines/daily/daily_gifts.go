// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现 3 项独立的每日免费领取例程：
//   - camp_salary: 每日阵营俸禄 (Mod_Player_Base, Module 0 Act 20)
//   - seal_soul_stone: 封灵每日灵石 (Mod_SealSoul_Base, Module 34 Act 18, use_type=0 免费)
//   - pc_client_gift: PC 微端礼包 (Mod_Player_Base, Module 0 Act 55/56)
package daily

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// clientGiftBlocked 记录 PC 微端礼包探测被静默丢弃或非微端拒绝后的退避时间。
var clientGiftBlocked sync.Map // *client.RoleSession -> time.Time

// giftStatus 返回 PC 微端礼包的有效状态。
//
// 官方 PlayerData.pc_client_gift_info：首字节是礼包类型，2=月度礼包，
// 此时真实状态在第三个字段 (month_status)；否则首字节就是状态。
func giftStatus(info *protocol.ClientGiftInfo) uint8 {
	if info.Status == 2 {
		return info.MonthStatus
	}
	return info.Status
}

// NewCampSalaryRoutine 构造「每日阵营俸禄」例程 (Mod 0 Act 20, 0 元宝)。
func NewCampSalaryRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"camp_salary",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			caller := kit.NewCaller(ctx, session, 5*time.Second)
			resp, err := caller.Call(protocol.BuildCampSalaryPacket(), protocol.ActionIDPlayerCampSalary)
			if err != nil || resp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("领取每日俸禄无回包", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "每日俸禄无回包")
			}
			result, coin, pErr := protocol.ParseCampSalaryResult(resp.Payload)
			if pErr != nil {
				slog.Warn("解析每日俸禄回包失败", "role_id", session.RoleID(), "err", pErr)
				return nil
			}
			switch result {
			case protocol.PlayerCampSalarySuccess:
				slog.Info("每日俸禄领取成功", "role_id", session.RoleID(), "coin", coin)
			case protocol.PlayerCampSalaryAlreadyGet:
				slog.Info("每日俸禄今日已领取", "role_id", session.RoleID())
			case protocol.PlayerCampSalaryNotJoinCamp:
				slog.Info("未加入阵营，跳过每日俸禄", "role_id", session.RoleID())
			case protocol.PlayerCampSalaryPackFull:
				return scheduler.ErrBagFull
			default:
				slog.Info("每日俸禄未领取", "role_id", session.RoleID(), "result", result)
			}
			return nil
		},
	)
}

// NewSealSoulStoneRoutine 构造「封灵每日灵石」例程 (Mod 34 Act 18, use_type=0 免费档, 0 元宝)。
func NewSealSoulStoneRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"seal_soul_stone",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			caller := kit.NewCaller(ctx, session, 5*time.Second)
			resp, err := caller.Call(protocol.BuildSealSoulDayStonePacket(0), protocol.ActionIDSealSoulDayStone)
			if err != nil || resp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("领取每日灵石无回包", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "封灵每日灵石无回包")
			}
			state, count, pErr := protocol.ParseSealSoulDayStoneResult(resp.Payload)
			if pErr != nil {
				slog.Warn("解析每日灵石回包失败", "role_id", session.RoleID(), "err", pErr)
				return nil
			}
			switch state {
			case protocol.SealSoulDayStoneSuccess:
				slog.Info("每日灵石领取成功", "role_id", session.RoleID(), "count", count)
			case protocol.SealSoulDayStoneFail:
				slog.Info("每日灵石领取失败或今日已领取", "role_id", session.RoleID())
			case protocol.SealSoulDayStoneNoVIP:
				slog.Info("每日灵石需要更高 VIP，跳过", "role_id", session.RoleID())
			case protocol.SealSoulDayStoneNoIngot:
				slog.Info("每日灵石元宝档不可用，仅使用免费档", "role_id", session.RoleID())
			default:
				slog.Info("每日灵石未领取", "role_id", session.RoleID(), "state", state)
			}
			return nil
		},
	)
}

// NewPCClientGiftRoutine 构造「PC 微端礼包」例程 (Mod 0 Act 55/56, 0 元宝)。
func NewPCClientGiftRoutine() scheduler.ActivityRoutine {
	return scheduler.NewBaseRoutine(
		"pc_client_gift",
		"daily",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			if until, ok := clientGiftBlocked.Load(session); ok {
				if t, _ := until.(time.Time); time.Now().Before(t) {
					slog.Debug("PC 微端礼包近期无回包，退避期间跳过", "role_id", session.RoleID())
					return nil
				}
			}
			caller := kit.NewCaller(ctx, session, 5*time.Second)
			resp, err := caller.Call(protocol.BuildClientGiftInfoPacket(), protocol.ActionIDPlayerClientGiftInfo)
			if err != nil || resp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				clientGiftBlocked.Store(session, time.Now().Add(6*time.Hour))
				slog.Info("查询 PC 微端礼包无回包，暂停探测 6 小时", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "PC 微端礼包无回包")
			}
			info, pErr := protocol.ParseClientGiftInfoResult(resp.Payload)
			if pErr != nil {
				slog.Warn("解析 PC 微端礼包失败", "role_id", session.RoleID(), "err", pErr)
				return nil
			}
			if giftStatus(info) == 0 {
				slog.Info("PC 微端礼包未就绪", "role_id", session.RoleID(),
					"type", info.Status, "month_status", info.MonthStatus)
				return nil
			}
			rResp, rErr := caller.Call(protocol.BuildClientGiftReceivePacket(), protocol.ActionIDPlayerReceiveClientGift)
			if rErr != nil || rResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("领取 PC 微端礼包无回包", "role_id", session.RoleID(), "err", rErr)
				return nil
			}
			result, rpErr := protocol.ParseClientGiftReceiveResult(rResp.Payload)
			if rpErr != nil {
				slog.Warn("解析 PC 微端礼包领取回包失败", "role_id", session.RoleID(), "err", rpErr)
				return nil
			}
			switch result {
			case protocol.PlayerClientGiftSuccess:
				slog.Info("PC 微端礼包领取成功", "role_id", session.RoleID())
			case protocol.PlayerClientGiftBagFull:
				return scheduler.ErrBagFull
			default:
				clientGiftBlocked.Store(session, time.Now().Add(6*time.Hour))
				slog.Info("PC 微端礼包被服务端拒绝，暂停 6 小时",
					"role_id", session.RoleID(), "result", result)
			}
			return nil
		},
	)
}
