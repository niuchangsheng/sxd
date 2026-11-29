// Package dungeon 提供副本推图、主线任务循环、精英扫荡、六道轮回、伏魔塔等关卡挑战自动化。
//
// 本文件实现六道轮回塔 (Mod_Tower_Base, Module 32) 自动爬塔与扫荡。
package dungeon

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// towerFreshSessionAge 六道轮回挑战要求的会话年龄窗口。
//
// 2026-11-29 探针 (probe_tower_challenge_live)：1.7 秒新会话上 32/2 成功并
// 推进 sequence_war 0→1；批次内 5~10 分钟的老会话上 0/41(type=19) 与 32/2
// 均被服务端静默丢弃。挑战前按 30 秒窗口重建。
const towerFreshSessionAge = 30 * time.Second

// towerFloorsPerLayer 每一道的固定层数（原始 sequence_war 达到该值即本道全通）。
const towerFloorsPerLayer = 25

// towerWarCDQueryTimeout 六道轮回战斗冷却查询超时 (只读诊断；变量形式便于单测缩短)。
var towerWarCDQueryTimeout = 4 * time.Second

// TowerWarCDQueryTimeoutForTest 返回当前冷却查询超时（仅供单测读取）。
func TowerWarCDQueryTimeoutForTest() time.Duration { return towerWarCDQueryTimeout }

// SetTowerWarCDQueryTimeoutForTest 调整冷却查询超时（仅供单测缩短等待）。
func SetTowerWarCDQueryTimeoutForTest(d time.Duration) { towerWarCDQueryTimeout = d }

// maxTowerWarCDWait 可原地等待的战斗冷却上限；超过则结束本轮由调度器冷却唤醒。
const maxTowerWarCDWait = 15 * time.Second

// waitTowerWarCD 对齐官方 TowerView.start_challenge 前置的
// toolbar.checkWarCdTime(WarCdTimeType.Tower)：冷却未结束时官方客户端不会发包，
// 本服对冷却期内的 32/2 直接静默丢弃（2026-11-29 s1 连续 3 次无回包）。
// 返回 false 表示冷却过长或上下文取消，应结束本轮。
func waitTowerWarCD(ctx context.Context, session *client.RoleSession) bool {
	query := func() (int32, bool) {
		// 与其它只读探测一致：首包被静默丢弃时换重同步锚点在同一代连接重试一次。
		resp, err := session.CallWithPrevActResync(ctx, towerWarCDQueryTimeout,
			protocol.BuildPlayerGetWarCdTimePacket(protocol.WarCdTypeTower, 0),
			protocol.ActionIDPlayerGetWarCdTime)
		if err != nil || resp == nil {
			return 0, false
		}
		cd, pErr := protocol.ParsePlayerGetWarCdTimeResult(resp.Payload)
		if pErr != nil {
			return 0, false
		}
		return cd, true
	}

	cd, ok := query()
	if !ok {
		// 官方 TowerView.start_challenge 只有在 checkWarCdTime 回调成功后才发包；
		// 冷却未确认时盲发 32/2 会被服务端静默丢弃（2026-11-29 s1 连续实测），
		// 这里与官方流程对齐：查询无响应即结束本轮，不空发挑战。
		slog.Info("六道轮回战斗冷却查询无回包，按官方流程结束本轮（不盲发挑战）",
			"role_id", session.RoleID())
		return false
	}
	if cd <= 0 {
		return true
	}
	wait := time.Duration(cd)*time.Second + 300*time.Millisecond
	if wait > maxTowerWarCDWait {
		slog.Info("六道轮回战斗冷却较长，结束本轮",
			"role_id", session.RoleID(), "cd_seconds", cd)
		return false
	}
	slog.Info("六道轮回等待战斗冷却", "role_id", session.RoleID(), "cd_seconds", cd)
	if !kit.Sleep(ctx, wait) {
		return false
	}
	if remain, ok := query(); ok && remain > 0 {
		slog.Info("六道轮回战斗冷却仍未结束，结束本轮",
			"role_id", session.RoleID(), "cd_seconds", remain)
		return false
	}
	return true
}

// SixRealmsConfig 六道轮回挑战与灵件处理策略配置。
type SixRealmsConfig struct {
	AutoReset       bool `yaml:"auto_reset" json:"auto_reset"`               // 通关后是否自动消耗每日免费重置次数
	AutoSellBlue    bool `yaml:"auto_sell_blue" json:"auto_sell_blue"`       // 挑战获胜是否自动出售蓝色灵件
	AutoSellPurple  bool `yaml:"auto_sell_purple" json:"auto_sell_purple"`   // 挑战获胜是否自动出售紫色灵件
	MaxFloorRetries int  `yaml:"max_floor_retries" json:"max_floor_retries"` // 每层挑战失败最大重试次数 (每层单独计算，失败达到上限后退出)
}

// DefaultSixRealmsConfig 返回六道轮回默认策略配置。
func DefaultSixRealmsConfig() SixRealmsConfig {
	return SixRealmsConfig{
		AutoReset:       true,
		AutoSellBlue:    true,
		AutoSellPurple:  false,
		MaxFloorRetries: 3,
	}
}

// NewSixRealmsRoutine 构造六道轮回挑战与灵件分解任务。
func NewSixRealmsRoutine(cfgs ...SixRealmsConfig) scheduler.ActivityRoutine {
	cfg := DefaultSixRealmsConfig()
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}
	return scheduler.NewBaseRoutine(
		"six_realms",
		"dungeon",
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
			slog.Info("正在执行副本任务: 六道轮回爬塔与灵件自动处理", "role_id", session.RoleID())

			// 1. 获取当前六道轮回塔面板与进度信息
			info, err := session.GetTowerInfo(ctx)
			if err != nil {
				slog.Warn("获取六道轮回塔信息失败或未开放", "role_id", session.RoleID(), "err", err)
				return nil
			}

			layerName := protocol.TowerLayerName(info.Layer)
			slog.Info("六道轮回塔当前状态",
				"role_id", session.RoleID(),
				"layer", info.Layer,
				"layer_name", layerName,
				"sequence_war", info.SequenceWar,
				"sequence_max", info.SequenceMax,
				"bag_num", info.BagNum,
				"reset_num", info.ResetNum,
				"reset_ingot", info.ResetIngot,
			)

			// 2. 检查等级门槛
			minLevel := protocol.TowerLayerLevelLimit(info.Layer)
			roleLevel := session.GetPlayerState().Level
			if roleLevel > 0 && roleLevel < minLevel {
				slog.Info("未达到当前六道挑战等级门槛，跳过挑战",
					"role_id", session.RoleID(),
					"role_level", roleLevel,
					"required_level", minLevel,
					"layer", info.Layer,
				)
				return nil
			}

			// 3. 灵件背包空间：get_tower_info 的 bag_num 字段语义未确认
			// （线上实测封灵背包为空时仍返回 20，疑为容量而非占用格数）。
			// 因此不再用 bag_num>=20 预判“已满”，直接发起挑战，
			// 由服务端 start_challenge 的 FULL_BAG(6) 结果码驱动暂停。
			slog.Debug("六道轮回面板背包字段（仅诊断，不作为门禁）",
				"role_id", session.RoleID(), "bag_num", info.BagNum)

			// 4. 判断是否需要重置。
			//
			// 线上原始字段是 0 基：客户端 TowerData 里 sequenceWar = raw + 1（当前层），
			// sequenceMax = raw（今日已通关的最高层）。每道固定 25 层，raw 达到 25
			// 才是「本道全通」。旧实现用 raw >= SequenceMax 判定，导致每赢一层
			// （raw 与 max 同步 +1）就误判全通并消耗免费重置——s1 因此长期卡在
			// 第 1 层反复重置（2026-11-29 18:28 实机）。
			maxFloor := towerFloorsPerLayer
			if int(info.SequenceWar) >= maxFloor {
				// 仙·天道(12) 为最终道：全通后服务端不再允许重置（2026-11-10 用户确认，
				// 且实测重置请求被静默丢弃）。直接结束，避免每 30 分钟无意义重试。
				if info.Layer >= protocol.TowerLayerXianHeaven {
					slog.Info("六道轮回已全通最终道且无法重置，挑战完成",
						"role_id", session.RoleID(),
						"layer", info.Layer,
						"layer_name", layerName,
					)
					return nil
				}
				if cfg.AutoReset && info.ResetNum > 0 {
					slog.Info("六道轮回当前道已全通，检测到今日剩余免费重置次数，执行重置",
						"role_id", session.RoleID(),
						"reset_num", info.ResetNum,
					)
					if jitter != nil {
						_ = jitter.Wait(ctx)
					}
					resetRes, resetErr := session.ResetTowerLayer(ctx)
					if resetErr != nil {
						slog.Warn("六道轮回塔重置无回包，稍后重试", "err", resetErr)
						return scheduler.NewCooldown(30*time.Minute, "六道轮回重置无回包")
					}
					if resetRes.Result != protocol.TowerResultSuccess {
						slog.Info("六道轮回塔重置未成功",
							"role_id", session.RoleID(), "result", resetRes.Result)
						return nil
					}
					slog.Info("六道轮回塔重置成功", "role_id", session.RoleID(), "layer", resetRes.Layer)
					// 刷新最新进度
					if newInfo, nErr := session.GetTowerInfo(ctx); nErr == nil {
						info = newInfo
					} else {
						info.SequenceWar = 1
					}
					if int(info.SequenceWar) >= maxFloor {
						slog.Info("六道轮回重置后仍显示全通，结束本轮",
							"role_id", session.RoleID(),
							"sequence_war", info.SequenceWar,
							"sequence_max", maxFloor)
						return nil
					}
				} else {
					slog.Info("六道轮回当前道今日已通关且无需重置或无免费重置次数，挑战完成",
						"role_id", session.RoleID(),
						"layer", info.Layer,
						"layer_name", layerName,
					)
					return nil
				}
			}

			// 4.5 32/2 挑战在 5~10 分钟的老会话上会被服务端静默丢弃：2026-11-29
			//     探针对照（probe_tower_challenge_live）——1.7 秒新会话上挑战成功且
			//     sequence_war 0→1。仅在确有待挑战层时按 30 秒窗口刷新会话，
			//     已全通/已通关的账号不做无谓重建；重建后重读面板取最新进度。
			if err := session.EnsureFreshConnection(ctx, towerFreshSessionAge); err != nil {
				if errors.Is(err, client.ErrNotConnected) || errors.Is(err, client.ErrSessionClosed) {
					return client.ErrNotConnected
				}
				return err
			}
			if fresh, fErr := session.GetTowerInfo(ctx); fErr == nil && fresh != nil &&
				fresh.Layer > 0 {
				info = fresh
			}

			// 5. 循环推进挑战未通关层数。
			// 原始 sequence_war 是「已通关层数」，客户端待挑战层 = raw + 1。
			startFloor := int(info.SequenceWar) + 1
			if startFloor <= 0 {
				startFloor = 1
			}
			if startFloor > towerFloorsPerLayer {
				startFloor = towerFloorsPerLayer
			}

			maxRetries := cfg.MaxFloorRetries
			if maxRetries <= 0 {
				maxRetries = 3
			}

			for floor := startFloor; floor <= maxFloor; floor++ {
				floorRetries := 0
				floorWon := false

				for floorRetries < maxRetries {
					select {
					case <-ctx.Done():
						slog.Info("六道轮回挑战被外部上下文中断", "role_id", session.RoleID())
						return ctx.Err()
					default:
					}

					// 服务端连续战斗存在冷却保护 (对齐官方客户端 CommonConstant.DelayTimeToWar，需留足间隔)
					kit.Sleep(ctx, 1500*time.Millisecond)
					// 官方客户端在 start_challenge 前先查询 Tower 战斗冷却，
					// 冷却期内不发送挑战（本服会静默丢弃）。
					if !waitTowerWarCD(ctx, session) {
						return nil
					}

					slog.Info("正在挑战六道轮回塔关卡",
						"role_id", session.RoleID(),
						"layer", info.Layer,
						"layer_name", protocol.TowerLayerName(info.Layer),
						"floor", floor,
						"retry", floorRetries,
						"max_retries", maxRetries,
					)

					// 自动卖出灵件策略
					res, chErr := session.ChallengeTower(ctx, uint8(floor), cfg.AutoSellBlue, cfg.AutoSellPurple)
					if chErr != nil {
						floorRetries++
						slog.Warn("六道轮回塔挑战请求失败",
							"role_id", session.RoleID(),
							"floor", floor,
							"retry", floorRetries,
							"max_retries", maxRetries,
							"err", chErr,
						)
						if floorRetries >= maxRetries {
							slog.Warn("六道轮回当前层重试次数已达上限，终止挑战",
								"role_id", session.RoleID(),
								"floor", floor,
								"retries", floorRetries,
							)
							return nil
						}
						continue
					}

					if res.Result == protocol.TowerResultSuccess {
						// 32/2 的 result=0 只表示战斗被受理，并不等于通关：2026-11-29
						// 实机 s1 在 raw=19 时对 20~25 层连续返回 0，面板仍停在 19。
						// 以面板 sequence_war（已通关层数）是否前进来判定真实胜负。
						afterCh, chErr := session.GetTowerInfo(ctx)
						if chErr == nil && afterCh != nil && int(afterCh.SequenceWar) > int(info.SequenceWar) {
							info = afterCh
							slog.Info("六道轮回塔关卡挑战胜利",
								"role_id", session.RoleID(),
								"floor", floor,
								"sequence_war", afterCh.SequenceWar,
							)
							floorWon = true
							if floor == maxFloor {
								slog.Info("恭喜通关六道轮回当前道全部层数！",
									"role_id", session.RoleID(),
									"layer", info.Layer,
									"layer_name", protocol.TowerLayerName(info.Layer),
								)
							}
							break
						}
						floorRetries++
						afterSeq := int32(-1)
						if afterCh != nil {
							afterSeq = int32(afterCh.SequenceWar)
						}
						slog.Warn("六道轮回挑战已受理但层数未推进，按本层失败重试",
							"role_id", session.RoleID(),
							"floor", floor,
							"before_seq", info.SequenceWar,
							"after_seq", afterSeq,
							"retry", floorRetries,
							"max_retries", maxRetries,
							"err", chErr,
						)
						if floorRetries >= maxRetries {
							slog.Warn("六道轮回当前层挑战失败已达最大重试次数，终止爬塔",
								"role_id", session.RoleID(),
								"floor", floor,
								"retries", floorRetries,
							)
							return nil
						}
						continue
					}

					// 检查不可重试的硬终止条件
					if res.Result == protocol.TowerResultFullBag {
						slog.Info("灵件背包已满，终止六道轮回挑战", "role_id", session.RoleID())
						return nil
					}
					if res.Result == protocol.TowerResultFullTimes {
						slog.Info("今日六道挑战次数已达上限", "role_id", session.RoleID())
						return nil
					}
					if res.Result == protocol.TowerResultInvalidLayer {
						// 该层已通关/无效（线上全通后挑战最后一层返回 1），重试无意义。
						slog.Info("六道轮回该层已通关或无效，结束本轮",
							"role_id", session.RoleID(),
							"floor", floor,
							"sequence_war", info.SequenceWar,
							"sequence_max", maxFloor)
						return nil
					}

					// 挑战失败或者遭遇限制 (WAR_CD, 战力不足等)，每层单独计算重试次数
					floorRetries++
					slog.Warn("六道轮回关卡挑战未成功",
						"role_id", session.RoleID(),
						"floor", floor,
						"result_code", res.Result,
						"retry", floorRetries,
						"max_retries", maxRetries,
					)
					if floorRetries >= maxRetries {
						slog.Warn("六道轮回当前层挑战失败已达最大重试次数，终止爬塔",
							"role_id", session.RoleID(),
							"floor", floor,
							"retries", floorRetries,
						)
						return nil
					}
				}

				if !floorWon {
					break
				}

				if jitter != nil {
					_ = jitter.Wait(ctx)
				}
			}

			slog.Info("六道轮回爬塔任务执行完毕", "role_id", session.RoleID())
			return nil
		},
	)
}
