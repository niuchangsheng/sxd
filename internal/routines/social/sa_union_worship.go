// 本文件实现圣盟膜拜/圣盟祭祀灵兽 (Mod_SaUnionWorship_Base, Module 419)。
//
// 官方流程 (Main.swf 反编译对齐)：
//
//	open_panel 419/1 request=[] response=[Int×11]：
//	  left_coin_times, left_ingot_times, total_times,
//	  coin_cost, ingot_cost, coin_add_times, ingot_add_times,
//	  coin_exp, ingot_exp, coin_contribute, ingot_contribute
//	worship    419/2 request=[UByte type] response=[UByte result, [Int,Int]]
//
// 仅使用 type=0 铜钱/免费档；元宝档永久禁用。
//
// 场景：圣盟祭祀灵兽是圣盟场景写操作，客户端从仙盟城镇打开面板。主服会话上
// open_panel 恒返回全 0、worship 恒返回 FAILED(8)（2026-12-02 00:27-04:28
// 每小时实测 5 次）。与 179/11 仙盟上香一致，改为在仙盟城镇会话执行，城镇
// 会话不可用时回退主服会话（保留旧行为，避免整体失效）。
package social

import (
	"context"
	"sync"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// saUnionWorshipTownTimeout 仙盟城镇会话建立预算（含凭据查询与登录）。
const saUnionWorshipTownTimeout = 25 * time.Second

// saUnionTownSectID 记录由默认建立器创建的仙盟城镇会话对应的宗门 ID，
// 供 419/1 全 0 时直接在已建立的城镇会话上查询 572/1 (SectMainInfo.AllianceID)，
// 彻底避免向主服发送恒定静默丢包的 413/4 探测。
var saUnionTownSectID sync.Map // *client.RoleSession -> int32

type cachedAllianceEntry struct {
	sectID     int32
	allianceID int32
	expiresAt  time.Time
}

var sectAllianceCache sync.Map // roleID -> cachedAllianceEntry

const sectAllianceCacheTTL = 6 * time.Hour

func recordSectAlliance(roleID string, sectID, allianceID int32) {
	if roleID == "" {
		return
	}
	sectAllianceCache.Store(roleID, cachedAllianceEntry{
		sectID:     sectID,
		allianceID: allianceID,
		expiresAt:  time.Now().Add(sectAllianceCacheTTL),
	})
}

func cachedSectAlliance(roleID string) (sectID, allianceID int32, ok bool) {
	if roleID == "" {
		return 0, 0, false
	}
	v, exists := sectAllianceCache.Load(roleID)
	if !exists {
		return 0, 0, false
	}
	entry, valid := v.(cachedAllianceEntry)
	if !valid || time.Now().After(entry.expiresAt) {
		return 0, 0, false
	}
	return entry.sectID, entry.allianceID, true
}

// openSaUnionWorshipTownSession 建立仙盟城镇会话；单测可替换。
var openSaUnionWorshipTownSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
	cred, err := s.FetchSectTownCredentials(ctx)
	if err != nil {
		return nil, err
	}
	town, err := s.OpenSectTownSessionWithCredentials(ctx, cred)
	if err != nil {
		return nil, err
	}
	if town != nil && cred.SectID > 0 {
		saUnionTownSectID.Store(town, cred.SectID)
	}
	return town, nil
}

// NewSaUnionWorshipRoutine 构造圣盟膜拜任务。
func NewSaUnionWorshipRoutine() scheduler.ActivityRoutine {
	const callTimeout = 8 * time.Second
	return scheduler.NewBaseRoutine(
		"sa_union_worship",
		"social",
		scheduler.ScheduleCron,
		scheduler.PriorityNormal,
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if until, cached := stUnionNoFactionRecheckAt(session); cached {
				slog.Info("账号未加入仙盟（服务端已确认，缓存期内跳过圣盟膜拜）",
					"role_id", session.RoleID(), "retry_at", until.Format(time.RFC3339))
				return scheduler.ErrConditionNotMet
			}
			if jitter != nil {
				_ = jitter.Wait(ctx)
			}
			open, fErr := session.IsFunctionOpen(ctx, protocol.FunctionIDFaction)
			if fErr != nil {
				if abortErr, ok := kit.IsAbortErr(fErr); ok {
					return abortErr
				}
				slog.Info("仙盟功能开放状态查询失败，稍后重试", "role_id", session.RoleID(), "err", fErr)
				return scheduler.NewCooldown(10*time.Minute, "仙盟功能开放状态查询失败")
			}
			if !open {
				slog.Info("仙盟功能未开放，跳过圣盟膜拜",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDFaction)
				return scheduler.ErrConditionNotMet
			}

			// 注意：仙盟城镇会话的**生命周期**绑定在传入 ctx 上，ctx 一旦取消
			// 子会话立即关闭，因此超时 ctx 必须覆盖整轮任务（不能建完就 cancel，
			// 2026-12-02 04:47 实测：面板请求直接返回 "session is closed"）。
			townCtx, townCancel := context.WithTimeout(ctx, saUnionWorshipTownTimeout)
			defer townCancel()
			target, town, townErr := openSaUnionWorshipSession(townCtx, session)
			if town != nil {
				defer func() {
					saUnionTownSectID.Delete(town)
					town.Close()
				}()
			}
			usingTown := town != nil
			if townErr != nil {
				slog.Info("圣盟膜拜仙盟城镇会话不可用，回退主服会话",
					"role_id", session.RoleID(), "err", townErr)
			} else {
				slog.Info("圣盟膜拜使用仙盟城镇会话", "role_id", target.RoleID())
			}

			caller := kit.NewCaller(ctx, target, callTimeout)
			call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
				resp, err := caller.Call(pkt, act)
				if err != nil {
					slog.Info("圣盟膜拜协议无回包", "role_id", session.RoleID(),
						"action", act, "session", sessionKind(usingTown), "err", err)
					return nil
				}
				return resp
			}

			panelResp := call(protocol.BuildSaUnionWorshipPanelPacketWithPrev(target.LastActionID()),
				protocol.ActionIDSaUnionWorshipPanel)
			if panelResp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "圣盟膜拜面板无回包")
			}
			vals, vErr := protocol.ParseSaUnionWorshipPanel(panelResp.Payload)
			if vErr != nil {
				slog.Warn("解析圣盟膜拜面板失败", "role_id", session.RoleID(),
					"session", sessionKind(usingTown), "err", vErr)
				return scheduler.NewCooldown(30*time.Minute, "圣盟膜拜面板解析失败")
			}
			slog.Info("圣盟膜拜面板", "role_id", session.RoleID(),
				"session", sessionKind(usingTown),
				"payload_len", len(panelResp.Payload), "values", vals)
			// 面板字段顺序与客户端 SaUnionWorshipData.open_panel 一致：
			// [0]=铜钱剩余次数, [1]=元宝剩余次数, [2]=总次数。
			// 总次数为 0 说明当前场景下活动未开放（主服会话恒为 0），
			// 不再发送必然失败的膜拜写请求。
			if len(vals) >= 3 {
				if vals[2] <= 0 {
					// 面板总次数为 0 时区分「未加入圣盟 (12h)」与「已入盟但活动未开放 (6h)」。
					// 优先复用仙盟主页 572/1 (SectMainInfo.AllianceID) 的缓存或在已建立的仙盟城镇会话
					// 上直接查询 572/1（30ms 回包），彻底替代主服上恒定静默丢包的 413/4 探测。
					allianceKnown := false
					var allianceID int32
					if _, cachedAlliance, ok := cachedSectAlliance(session.RoleID()); ok {
						allianceKnown = true
						allianceID = cachedAlliance
					} else if usingTown {
						if v, ok := saUnionTownSectID.Load(town); ok {
							if sectID, ok := v.(int32); ok && sectID > 0 {
								if mResp := call(protocol.BuildSectMainInfoPacket(sectID), 0x023C0001); mResp != nil {
									if mainInfo, mErr := protocol.ParseSectMainInfoResult(mResp.Payload); mErr == nil && mainInfo.Result == 0 {
										allianceKnown = true
										allianceID = mainInfo.AllianceID
										recordSectAlliance(session.RoleID(), mainInfo.SelfSectID, mainInfo.AllianceID)
									}
								}
							}
						}
					}
					if allianceKnown {
						if allianceID <= 0 {
							slog.Info("仙盟主页确认未加入圣盟，圣盟膜拜不可用，12 小时后复查",
								"role_id", session.RoleID(), "session", sessionKind(usingTown))
							return scheduler.NewCooldown(12*time.Hour, "未加入圣盟")
						}
						slog.Info("已加入圣盟但当前圣盟膜拜活动未开放（面板总次数为 0），6 小时后重试",
							"role_id", session.RoleID(), "session", sessionKind(usingTown), "alliance_id", allianceID)
						return scheduler.NewCooldown(6*time.Hour, "圣盟膜拜活动未开放")
					}
					// 兜底：无仙盟城镇主页信息时才退回 3s 短超时 413/4 探测（失败即静默 6 小时）。
					if !isSaUnionMembershipProbeMuted(session.RoleID()) {
						mainCaller := kit.NewCaller(ctx, session, 3*time.Second)
						mainCall := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
							resp, err := mainCaller.Call(pkt, act)
							if err != nil {
								markSaUnionMembershipProbeMuted(session.RoleID())
								slog.Info("圣盟膜拜成员探测无回包，6 小时内跳过 413/4 探测",
									"role_id", session.RoleID(), "action", act, "session", "main", "err", err)
								return nil
							}
							return resp
						}
						if info := querySaUnionMembership(session, mainCall); info != nil {
							slog.Info("圣盟信息", "role_id", session.RoleID(),
								"sa_union_id", info.SaUnionID, "name", info.Name,
								"level", info.Level, "member_count", info.MemberCount)
							if info.SaUnionID <= 0 {
								slog.Info("当前角色未加入圣盟，圣盟膜拜不可用，12 小时后复查",
									"role_id", session.RoleID(), "session", sessionKind(usingTown))
								return scheduler.NewCooldown(12*time.Hour, "未加入圣盟")
							}
						}
					}
					slog.Info("圣盟膜拜活动未开放（面板总次数为 0），6 小时后重试",
						"role_id", session.RoleID(), "session", sessionKind(usingTown))
					return scheduler.NewCooldown(6*time.Hour, "圣盟膜拜活动未开放")
				}
				if vals[0] <= 0 {
					slog.Info("圣盟膜拜铜钱次数已用完，等待次日刷新",
						"role_id", session.RoleID(), "session", sessionKind(usingTown))
					return nil
				}
			}

			// 写操作：主服会话需先复位城镇；仙盟城镇会话本身已在城镇内。
			if !usingTown && !target.ReturnToTown(ctx, 5*time.Second) {
				slog.Info("圣盟膜拜前返回城镇失败，继续尝试", "role_id", session.RoleID())
			}
			resp := call(protocol.BuildSaUnionWorshipPacket(protocol.SaUnionWorshipUseCoin),
				protocol.ActionIDSaUnionWorship)
			if resp == nil && caller.AbortErr() == nil && !usingTown {
				// 主服老会话静默丢包时按需重建一次。
				if since := target.ConnectionSince(); !since.IsZero() && time.Since(since) > client.HealthySessionAge {
					if err := target.EnsureFreshConnection(ctx, client.HealthySessionAge); err != nil {
						return err
					}
					_ = call(protocol.BuildSaUnionWorshipPanelPacketWithPrev(target.LastActionID()),
						protocol.ActionIDSaUnionWorshipPanel)
					_ = target.ReturnToTown(ctx, 5*time.Second)
					resp = call(protocol.BuildSaUnionWorshipPacket(protocol.SaUnionWorshipUseCoin),
						protocol.ActionIDSaUnionWorship)
				}
			}
			if resp == nil {
				if abort := caller.AbortErr(); abort != nil {
					return abort
				}
				return scheduler.NewCooldown(30*time.Minute, "圣盟膜拜无回包")
			}
			code, err := protocol.ParseSaUnionWorshipResult(resp.Payload)
			if err != nil {
				slog.Warn("解析圣盟膜拜回包失败", "role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "圣盟膜拜回包解析失败")
			}
			switch code {
			case protocol.SaUnionWorshipResultSuccess:
				scheduler.ResetSilentDropsCtx(ctx, session, "sa_union_worship")
				slog.Info("圣盟膜拜成功", "role_id", session.RoleID(),
					"session", sessionKind(usingTown),
					"payload_hex", hex.EncodeToString(resp.Payload))
			case protocol.SaUnionWorshipResultPackFull:
				return scheduler.ErrBagFull
			case protocol.SaUnionWorshipResultJoinToday, protocol.SaUnionWorshipResultIsVoted,
				protocol.SaUnionWorshipResultNoTime:
				scheduler.ResetSilentDropsCtx(ctx, session, "sa_union_worship")
				slog.Info("圣盟膜拜今日已完成", "role_id", session.RoleID(),
					"session", sessionKind(usingTown),
					"result", code, "result_text", protocol.SaUnionWorshipResultText(code))
			default:
				// 有明确结果码说明请求已被受理，属业务失败（如当前无可膜拜目标），
				// 不能计入静默丢包退避。主服会话恒返回 FAILED(8)，已由面板总次数
				// 为 0 的场景判断提前拦截；到这里说明城镇会话也拒绝，放缓重试。
				slog.Info("圣盟膜拜未成功，稍后重试", "role_id", session.RoleID(),
					"session", sessionKind(usingTown),
					"result", code, "result_text", protocol.SaUnionWorshipResultText(code))
				return scheduler.NewCooldown(6*time.Hour, "圣盟膜拜业务失败")
			}
			return nil
		},
	)
}

// querySaUnionMembership 只读查询 413/4，用于区分「未加入圣盟」与「祭祀未开放」。
// 无回包或解析失败时返回 nil，调用方按活动未开放处理。
func querySaUnionMembership(target *client.RoleSession,
	call func(*protocol.Packet, uint32) *protocol.Packet) *protocol.SaUnionPlayerInfo {
	resp := call(protocol.BuildSaUnionPlayerInfoPacket(target.LastActionID()),
		protocol.ActionIDSaUnionPlayerInfo)
	if resp == nil {
		return nil
	}
	info, err := protocol.ParseSaUnionPlayerInfo(resp.Payload)
	if err != nil {
		slog.Info("圣盟信息解析失败", "role_id", target.RoleID(), "err", err)
		return nil
	}
	return info
}

// openSaUnionWorshipSession 选择圣盟膜拜执行会话：优先仙盟城镇会话，
// 建立失败时回退主服会话。返回值 town 非 nil 时由调用方负责 Close；
// ctx 同时作为子会话生命周期，调用方必须保证它在使用期间不被取消。
func openSaUnionWorshipSession(ctx context.Context, session *client.RoleSession) (target, town *client.RoleSession, err error) {
	town, tErr := openSaUnionWorshipTownSession(ctx, session)
	if tErr != nil {
		return session, nil, tErr
	}
	if town == nil {
		return session, nil, errors.New("client: 仙盟城镇会话为空")
	}
	return town, town, nil
}

// sessionKind 返回日志用的会话类型标签。
func sessionKind(usingTown bool) string {
	if usingTown {
		return "sect_town"
	}
	return "main"
}

var saUnionMembershipProbeMuted sync.Map // roleID -> time.Time

func isSaUnionMembershipProbeMuted(roleID string) bool {
	if roleID == "" {
		return false
	}
	v, ok := saUnionMembershipProbeMuted.Load(roleID)
	if !ok {
		return false
	}
	until, ok := v.(time.Time)
	return ok && time.Now().Before(until)
}

func markSaUnionMembershipProbeMuted(roleID string) {
	if roleID == "" {
		return
	}
	saUnionMembershipProbeMuted.Store(roleID, time.Now().Add(6*time.Hour))
}
