// Package daily 提供签到、邮件、在线奖励、绑定奖励与日常维护类玩法。
//
// 本文件实现「免费猎命」与「购买命宫碎片」两项每日活跃度来源：
//   - 任务 4 免费猎命：在猎命师列表中逐个尝试指定，成功后 +5 活跃度；
//   - 任务 56 购买命宫碎片：用铜钱兑换 1 次命宫碎片，成功后 +5 活跃度。
//
// 两个动作都不消耗元宝；猎命指定只消耗免费次数，命宫碎片兑换只消耗铜钱。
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

// 每日活跃度任务编号 (对齐官方 AssistantTypeData.objFunc["1"])。
const (
	// DailyTaskFreeFate 免费猎命
	DailyTaskFreeFate int32 = 4
	// DailyTaskBuyMingGongScrap 每日购买命宫碎片
	DailyTaskBuyMingGongScrap int32 = 56
)

// NewFateHuntRoutine 构造免费猎命与命宫碎片兑换任务。
//
// 先读取每日活跃度面板确认对应任务尚未完成，再执行对应动作，
// 避免在任务已满时白白消耗免费次数或铜钱。
// fateHuntCallTimeout 猎命单次协议调用超时（包级变量以便单测缩短超时模拟无回包）。
var fateHuntCallTimeout = 6 * time.Second

func NewFateHuntRoutine() scheduler.ActivityRoutine {
	callTimeout := fateHuntCallTimeout
	return scheduler.NewBaseRoutine(
		"fate_hunt",
		"daily",
		scheduler.ScheduleCron,
		// 活跃度补分任务本身调用很少，提升到高优先级可确保每轮调度尽早执行，
		// 避免在长任务队列中被挤到末尾。
		scheduler.PriorityHigh,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}

			actCtx, actCancel := context.WithTimeout(ctx, callTimeout)
			actResp, err := session.Call(actCtx, protocol.BuildGameAssistantInfoPacket(), protocol.ActionIDGameAssistantInfo)
			actCancel()
			if err != nil || actResp == nil {
				slog.Info("查询每日活跃度失败，跳过猎命任务", "role_id", session.RoleID(), "err", err)
				return nil
			}
			panel, err := protocol.ParseGameAssistantInfo(actResp.Payload)
			if err != nil {
				return err
			}

			if panel.RemainingTimesFor(DailyTaskBuyMingGongScrap) > 0 {
				runMingGongScrapExchange(ctx, session, callTimeout)
			} else {
				slog.Info("命宫碎片购买活跃度已完成，跳过", "role_id", session.RoleID())
			}

			if panel.RemainingTimesFor(DailyTaskFreeFate) > 0 {
				return runFreeFateAppoint(ctx, session, callTimeout)
			}
			slog.Info("免费猎命活跃度已完成，跳过", "role_id", session.RoleID())
			return nil
		},
	)
}

// fateBagFullResult 判断结果码是否为「命格背包/格子不足」。
func fateBagFullResult(code uint8) bool {
	switch code {
	case protocol.FateHuntResultBagFull,
		protocol.FateHuntResultNoEnoughBags,
		protocol.FateHuntResultFatePackFull:
		return true
	default:
		return false
	}
}

// runFreeFateAppoint 查询猎命师列表并逐个尝试免费指定。
//
// 线上只有当前已解锁的猎命师可被指定，其余编号返回 INVALID_FATE_NPC_ID(12)；
// 因此按列表顺序尝试，直到出现 SUCCESS 或遇到次数/资源类失败为止。
//
// 临时命格背包：猎命产出先进入临时背包（22/1 get_temp_fate 可见），必须用
// 22/2 pickup_fate 领取才会进入命格背包。旧实现猎命成功后不领取，临时背包
// 累积满后 appoint 一律返回 FULL_TEMP_BAG(13)——2026-11-29 日志中 12 天内
// 出现 11 次，导致每日免费猎命长期拿不到奖励。现在：
//   - 猎命前先清空临时背包；
//   - 成功产出后立即领取本次临时命格；
//   - 命格背包已满（1/30/33）无法领取时，按 2 小时冷却退避并明确上报。
// fatePickupDropMutedUntil 按角色记录 22/2 批量领取临时命格静默丢包的退避截止时间。
// 2026-12-02 矩阵实测（docs/research/silent-drop-after-daily-usage.md）表明服务端对全有效 ID
// 列表会稳定静默丢弃 22/2；按角色缓存 6 小时，避免每轮在临时背包未满时仍空等 6 秒超时。
var fatePickupDropMutedUntil sync.Map // roleID -> time.Time

const fatePickupDropMuteTTL = 6 * time.Hour

func isFatePickupDropMuted(roleID string) bool {
	if roleID == "" {
		return false
	}
	v, ok := fatePickupDropMutedUntil.Load(roleID)
	if !ok {
		return false
	}
	until, ok := v.(time.Time)
	return ok && time.Now().Before(until)
}

func markFatePickupDropMuted(roleID string) {
	if roleID == "" {
		return
	}
	fatePickupDropMutedUntil.Store(roleID, time.Now().Add(fatePickupDropMuteTTL))
}

func clearFatePickupDropMuted(roleID string) {
	if roleID != "" {
		fatePickupDropMutedUntil.Delete(roleID)
	}
}

func runFreeFateAppoint(ctx context.Context, session *client.RoleSession, callTimeout time.Duration) error {
	open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDFateHunt)
	if fErr != nil {
		if abortErr, ok := kit.IsAbortErr(fErr); ok {
			return abortErr
		}
		slog.Info("猎命功能开放状态查询失败，跳过免费猎命", "role_id", session.RoleID(), "err", fErr)
		return nil
	}
	if !open {
		slog.Info("猎命功能未开放，跳过免费猎命", "role_id", session.RoleID(), "function_id", protocol.FunctionIDFateHunt)
		return nil
	}
	cCtx, cancel := context.WithTimeout(ctx, callTimeout)
	resp, err := session.Call(cCtx, protocol.BuildFateGetNPCPacket(), protocol.ActionIDFateGetNPC)
	cancel()
	if err != nil || resp == nil {
		slog.Info("查询猎命师列表失败，跳过免费猎命", "role_id", session.RoleID(), "err", err)
		return nil
	}
	panel, err := protocol.ParseFateHunterPanel(resp.Payload)
	if err != nil {
		slog.Warn("解析猎命师列表失败，跳过免费猎命", "role_id", session.RoleID(), "err", err)
		return nil
	}
	if len(panel.Hunters) == 0 {
		slog.Info("猎命师列表为空，跳过免费猎命", "role_id", session.RoleID())
		return nil
	}

	// 已激活的猎命师优先，其次按列表顺序。
	ordered := make([]uint8, 0, len(panel.Hunters))
	for _, hunter := range panel.Hunters {
		if hunter.Status == 1 {
			ordered = append(ordered, hunter.NpcID)
		}
	}
	for _, hunter := range panel.Hunters {
		if hunter.Status != 1 {
			ordered = append(ordered, hunter.NpcID)
		}
	}

	slog.Info("正在执行日常任务: 免费猎命",
		"role_id", session.RoleID(),
		"free_appoint_times", panel.FreeAppointTimes,
		"hunters", len(panel.Hunters))

	// 猎命前尝试清空临时命格背包，避免累积满 20 格后 appoint 返回 FULL_TEMP_BAG(13)。
	// 若 22/2 批量领取无回包但临时背包仍有空位 (count < 20)，不阻塞当日免费猎命。
	const fateTempBagMaxCapacity = 20
	pickupDropped := false
	if ok, tempCount, reason := clearTempFates(ctx, session, callTimeout); !ok {
		if reason == "领取临时命格无回包" && tempCount < fateTempBagMaxCapacity {
			pickupDropped = true
			slog.Info("临时命格领取无回包但临时背包未满，继续尝试免费猎命",
				"role_id", session.RoleID(), "temp_count", tempCount, "capacity", fateTempBagMaxCapacity)
		} else {
			slog.Warn("猎命临时命格无法清空，跳过免费猎命",
				"role_id", session.RoleID(), "temp_count", tempCount, "reason", reason)
			return scheduler.NewCooldown(6*time.Hour, "猎命临时命格无法领取（"+reason+"）")
		}
	}

	appointOnce := func(npcID uint8) (*protocol.AppointFateResult, error) {
		aCtx, aCancel := context.WithTimeout(ctx, callTimeout)
		apptResp, aErr := session.Call(aCtx, protocol.BuildFateAppointNPCPacket(npcID), protocol.ActionIDFateAppointNPC)
		aCancel()
		if aErr != nil || apptResp == nil {
			return nil, aErr
		}
		return protocol.ParseFateAppointResult(apptResp.Payload)
	}

	for _, npcID := range ordered {
		if ctx.Err() != nil {
			return nil
		}
		result, aErr := appointOnce(npcID)
		if result == nil {
			if aErr != nil {
				slog.Info("指定猎命师无回包", "role_id", session.RoleID(), "npc_id", npcID, "err", aErr)
			} else {
				slog.Warn("解析猎命结果失败", "role_id", session.RoleID(), "npc_id", npcID)
			}
			return nil
		}

		// 临时背包仍满（极端情况：清空后立刻又被占满）：清理后重试同一猎命师一次。
		if result.Result == protocol.FateHuntResultFullTempBag {
			if pickupDropped {
				slog.Warn("猎命临时背包已满且本轮领取已无回包，进入冷却",
					"role_id", session.RoleID(), "npc_id", npcID)
				return scheduler.NewCooldown(6*time.Hour, "猎命临时背包已满且领取无回包")
			}
			slog.Info("猎命临时背包已满，领取后重试当前猎命师",
				"role_id", session.RoleID(), "npc_id", npcID)
			if ok, _, reason := clearTempFates(ctx, session, callTimeout); !ok {
				return scheduler.NewCooldown(6*time.Hour, reason)
			}
			result, aErr = appointOnce(npcID)
			if result == nil {
				slog.Info("临时命格领取后重试猎命仍无有效回包",
					"role_id", session.RoleID(), "npc_id", npcID, "err", aErr)
				return nil
			}
		}

		switch result.Result {
		case protocol.FateHuntResultSuccess:
			slog.Info("免费猎命成功",
				"role_id", session.RoleID(),
				"npc_id", result.NpcID,
				"fate_id", result.FateID,
				"temp_fate_id", result.TempFateID)
			// 立即领取本次临时命格，避免临时背包累积到满（若本轮 22/2 已确认无回包则跳过重复等待）。
			if result.TempFateID != 0 && !pickupDropped {
				code, ok := pickupTempFate(ctx, session, callTimeout, result.TempFateID)
				if !ok {
					slog.Info("本次临时命格领取无回包，留待下次清理",
						"role_id", session.RoleID(), "temp_fate_id", result.TempFateID)
				} else if code == protocol.FateHuntResultSuccess {
					slog.Info("临时命格领取成功",
						"role_id", session.RoleID(), "temp_fate_id", result.TempFateID)
				} else if fateBagFullResult(code) {
					slog.Warn("命格背包已满，临时命格未能领取",
						"role_id", session.RoleID(),
						"temp_fate_id", result.TempFateID,
						"result", code, "result_text", protocol.FateResultText(code))
					return scheduler.NewCooldown(6*time.Hour, "命格背包已满，临时命格未能领取")
				} else {
					slog.Info("临时命格领取未成功",
						"role_id", session.RoleID(),
						"temp_fate_id", result.TempFateID,
						"result", code, "result_text", protocol.FateResultText(code))
				}
			}
			return nil
		case protocol.FateHuntResultInvalidFateNPCID:
			slog.Info("猎命师未解锁，尝试下一位", "role_id", session.RoleID(), "npc_id", npcID)
			continue
		case protocol.FateHuntResultNotEnoughCoin:
			slog.Info("铜钱不足，停止免费猎命", "role_id", session.RoleID(), "npc_id", npcID)
			return nil
		default:
			slog.Info("免费猎命未成功，停止",
				"role_id", session.RoleID(), "npc_id", npcID,
				"result", result.Result, "result_text", protocol.FateResultText(result.Result))
			return nil
		}
	}
	slog.Info("猎命师列表中无可指定目标", "role_id", session.RoleID())
	return nil
}

// clearTempFates 领取临时命格背包中的全部临时命格，返回是否已清空。
//
// 临时命格必须先领取进命格背包（22/2）；命格背包已满时领取会返回
// 1/30/33，此时无法通过重试解决，需要玩家或其它玩法先整理命格背包。
func clearTempFates(ctx context.Context, session *client.RoleSession, callTimeout time.Duration) (bool, int, string) {
	fates, ok := fetchTempFates(ctx, session, callTimeout)
	if !ok {
		// 临时背包查询无回包：不阻塞猎命（服务端可能对该查询静默丢弃），
		// 交给 appoint 的结果码判断是否需要清理。
		slog.Info("临时命格列表无回包，跳过清理", "role_id", session.RoleID())
		return true, 0, ""
	}
	if len(fates) == 0 {
		return true, 0, ""
	}
	ids := make([]int64, 0, len(fates))
	fateIDs := make([]int16, 0, len(fates))
	for _, tf := range fates {
		ids = append(ids, tf.TempFateID)
		fateIDs = append(fateIDs, tf.FateID)
	}
	slog.Info("临时命格背包有待领取命格",
		"role_id", session.RoleID(), "count", len(fates), "fate_ids", fateIDs)
	if isFatePickupDropMuted(session.RoleID()) {
		slog.Info("临时命格批量领取近期无回包，6 小时缓存期内跳过 22/2",
			"role_id", session.RoleID(), "count", len(ids))
		return false, len(fates), "领取临时命格无回包"
	}
	// 官方抓包 (/tmp/fate.pcapng)：22/2 是批量数组形态，客户端一次领取全部
	// 临时命格，回包 [UByte msg][Uint16 count][count × Int64 入库实例]。
	res, ok := pickupTempFates(ctx, session, callTimeout, ids)
	if !ok {
		markFatePickupDropMuted(session.RoleID())
		slog.Info("批量领取临时命格无回包，6 小时内跳过 22/2 并留待下次清理",
			"role_id", session.RoleID(), "count", len(ids))
		return false, len(fates), "领取临时命格无回包"
	}
	clearFatePickupDropMuted(session.RoleID())
	switch {
	case res.Result == protocol.FateHuntResultSuccess:
		slog.Info("临时命格批量领取回包",
			"role_id", session.RoleID(), "requested", len(ids), "received", len(res.ItemIDs))
	case fateBagFullResult(res.Result):
		slog.Warn("命格背包已满，无法领取临时命格",
			"role_id", session.RoleID(), "count", len(ids),
			"result", res.Result, "result_text", protocol.FateResultText(res.Result))
		return false, len(fates), "命格背包已满"
	default:
		slog.Info("领取临时命格未成功",
			"role_id", session.RoleID(), "count", len(ids),
			"result", res.Result, "result_text", protocol.FateResultText(res.Result))
		return false, len(fates), "领取临时命格被拒绝"
	}

	// 领取回包 SUCCESS 不代表命格已入库：命格背包无空位时服务端仍返回
	// SUCCESS 且 grid 列表为空，临时背包条目原样保留（2026-11-29 16:10 探针
	// probe_fate_temp_live 实机：20 个临时命格逐个"领取成功"后列表不变）。
	// 必须复核一次，否则会每个周期空发几十条领取请求。
	after, ok := fetchTempFates(ctx, session, callTimeout)
	if ok && len(after) >= len(fates) {
		// 同上：命格背包未必已满（2026-12-01 实测 5/20），此处是 22/2 未生效。
		slog.Warn("临时命格领取未生效（服务端成功但临时背包未减少）",
			"role_id", session.RoleID(), "before", len(fates), "after", len(after))
		return false, len(after), "临时命格领取未生效"
	}
	return true, 0, ""
}

// fateTempListPrevActMode 记录每个会话上 22/1 临时命格列表可用的尾链形态。
var fateTempListPrevActMode sync.Map // *client.RoleSession -> bool

// fetchTempFates 拉取临时命格背包；带尾链无回包时切换无尾链形态重试一次。
func fetchTempFates(ctx context.Context, session *client.RoleSession, callTimeout time.Duration) ([]protocol.TempFate, bool) {
	withPrevAct := true
	if v, ok := fateTempListPrevActMode.Load(session); ok {
		withPrevAct = v.(bool)
	}
	call := func(usePrevAct bool) ([]protocol.TempFate, error) {
		pkt := protocol.BuildFateTempListPacket()
		if !usePrevAct {
			pkt = protocol.BuildFateTempListPacketRaw()
		}
		lCtx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		resp, err := session.Call(lCtx, pkt, protocol.ActionIDFateTempList)
		if err != nil || resp == nil {
			return nil, err
		}
		return protocol.ParseFateTempList(resp.Payload)
	}

	fates, err := call(withPrevAct)
	if err != nil && withPrevAct {
		fates, err = call(false)
		if err == nil {
			fateTempListPrevActMode.Store(session, false)
			return fates, true
		}
		return nil, false
	}
	if err != nil {
		slog.Warn("解析临时命格列表失败", "role_id", session.RoleID(), "err", err)
		return nil, false
	}
	fateTempListPrevActMode.Store(session, withPrevAct)
	return fates, true
}

// pickupTempFates 批量领取临时命格，返回回包结果与是否收到有效回包。
func pickupTempFates(ctx context.Context, session *client.RoleSession, callTimeout time.Duration, ids []int64) (*protocol.FatePickupResult, bool) {
	// 官方抓包：领取前客户端刚完成一次 22/31 get_ming_gong_info；先查询一次建立模块状态，
	// 随后发送仅含业务参数的 22/2，由会话层严格追加当前 lastSent 作为 tmpBuff 尾链。
	aCtx, aCancel := context.WithTimeout(ctx, 2*time.Second)
	_, _ = session.Call(aCtx, protocol.BuildFateMingGongInfoPacket(), protocol.ActionIDFateMingGongInfo)
	aCancel()

	pCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	resp, err := session.Call(pCtx,
		protocol.BuildFatePickupIDsPacket(ids, 0),
		protocol.ActionIDFatePickup)
	if err != nil || resp == nil {
		return nil, false
	}
	res, err := protocol.ParseFatePickupResult(resp.Payload)
	if err != nil || res == nil {
		return nil, false
	}
	return res, true
}

// pickupTempFate 领取一件临时命格，返回结果码与是否收到有效回包。
func pickupTempFate(ctx context.Context, session *client.RoleSession, callTimeout time.Duration, tempFateID int64) (uint8, bool) {
	res, ok := pickupTempFates(ctx, session, callTimeout, []int64{tempFateID})
	if !ok {
		return 0, false
	}
	return res.Result, true
}

// runMingGongScrapExchange 用铜钱兑换 1 次命宫碎片。
func runMingGongScrapExchange(ctx context.Context, session *client.RoleSession, callTimeout time.Duration) {
	iCtx, cancel := context.WithTimeout(ctx, callTimeout)
	infoResp, err := session.Call(iCtx, protocol.BuildFateMingGongInfoPacket(), protocol.ActionIDFateMingGongInfo)
	cancel()
	if err != nil || infoResp == nil {
		slog.Warn("查询命宫信息失败，跳过命宫碎片兑换", "role_id", session.RoleID(), "err", err)
		return
	}
	info, err := protocol.ParseFateMingGongInfo(infoResp.Payload)
	if err != nil {
		slog.Warn("解析命宫信息失败，跳过命宫碎片兑换", "role_id", session.RoleID(), "err", err)
		return
	}
	if info.ExchangeTimes <= 0 {
		slog.Info("命宫碎片兑换次数已用尽", "role_id", session.RoleID(), "scrap", info.Scrap)
		return
	}

	slog.Info("正在执行日常任务: 购买命宫碎片",
		"role_id", session.RoleID(),
		"ming_gong", info.MingGong,
		"scrap", info.Scrap,
		"exchange_times", info.ExchangeTimes)

	eCtx, cancel := context.WithTimeout(ctx, callTimeout)
	exResp, err := session.Call(eCtx, protocol.BuildFateExchangeMingGongScrapPacket(1), protocol.ActionIDFateExchangeMingGongScrap)
	cancel()
	if err != nil || exResp == nil {
		slog.Info("购买命宫碎片无回包", "role_id", session.RoleID(), "err", err)
		return
	}
	result, err := protocol.ParseFateMingGongExchangeResult(exResp.Payload)
	if err != nil {
		slog.Warn("解析命宫碎片购买回包失败", "role_id", session.RoleID(), "err", err)
		return
	}
	switch result.Result {
	case protocol.FateHuntResultSuccess:
		slog.Info("购买命宫碎片成功", "role_id", session.RoleID(), "scrap", result.Scrap)
	case protocol.FateHuntResultNotEnoughCoin:
		slog.Info("铜钱不足，未能购买命宫碎片", "role_id", session.RoleID(), "scrap", result.Scrap)
	case protocol.FateHuntResultLimitNum:
		slog.Info("命宫碎片兑换次数已达上限", "role_id", session.RoleID(), "scrap", result.Scrap)
	default:
		slog.Info("购买命宫碎片未成功", "role_id", session.RoleID(), "result", result.Result)
	}
}
