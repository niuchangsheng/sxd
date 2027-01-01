// 本文件实现仙盟上香与仙盟魔神挑战
// (Mod_StUnionActivity_Base 179 / Mod_StUnionTask_Base 337)。
//
// 抓包基准: /tmp/xianmeng.pcapng（2026-11-15，qq s0）。
// 魔神挑战在**仙界跨服会话**执行；上香优先跨服，无回包时回退到**仙盟城镇会话**
// 按 179/0 → 179/10 → 179/11 重试（写操作只在城镇会话被受理）。
//
//	上香: 179/10 面板 → 179/11 [offer_id=1]（铜钱档；禁止元宝档）
//	魔神: 337/0 面板 → 337/1 挑战，直到券不足/次数用完
//
// 严禁调用 337/3 buy_ticket 与任何元宝档上香。
package social

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/paths"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/routines/kit"
	"sxd-pie-ng/internal/scheduler"
)

// stUnionNoFactionUntil 记录每个角色确认「未加入仙盟」的到期时间（按 RoleID，
// 跨进程持久化）。未加入仙盟的角色（如 s1）会经历「跨服上香无回包 → 城镇会话
// 建立失败 → 337 返回 StUnionTaskNotInUnion」，单轮约 20 秒并可能伴随断链重登；
// 成员关系在数小时内不会变化，缓存 12 小时可避免每个启动批次重复探测。
var stUnionNoFactionUntil sync.Map // roleID string -> time.Time

var stUnionNoFactionLoadOnce sync.Once

// stUnionNoFactionCache 未加入仙盟的负缓存时长。
const stUnionNoFactionCache = 12 * time.Hour

// stUnionNoFactionFilePath 负缓存持久化路径（空字符串禁用，单测使用）。
var (
	defaultStUnionNoFactionFilePath = "data/runtime/st_union_no_faction.json"
	stUnionNoFactionFilePath        = defaultStUnionNoFactionFilePath
)

func resolveStUnionNoFactionFilePath() string {
	if stUnionNoFactionFilePath == defaultStUnionNoFactionFilePath {
		return paths.RuntimeFile("st_union_no_faction.json")
	}
	return stUnionNoFactionFilePath
}

func stUnionNoFactionRoleKey(session *client.RoleSession) string {
	return session.RoleID()
}

// loadStUnionNoFaction 从磁盘恢复未过期的负缓存。
func loadStUnionNoFaction() {
	if stUnionNoFactionFilePath == "" {
		return
	}
	b, err := os.ReadFile(resolveStUnionNoFactionFilePath())
	if err != nil {
		return
	}
	var raw map[string]string
	if json.Unmarshal(b, &raw) != nil {
		return
	}
	now := time.Now()
	for k, v := range raw {
		if t, e := time.Parse(time.RFC3339, v); e == nil && t.After(now) {
			stUnionNoFactionUntil.Store(k, t)
		}
	}
}

// saveStUnionNoFaction 持久化未过期的负缓存（写失败不影响业务）。
func saveStUnionNoFaction() {
	if stUnionNoFactionFilePath == "" {
		return
	}
	now := time.Now()
	out := make(map[string]string)
	stUnionNoFactionUntil.Range(func(k, v any) bool {
		t, ok := v.(time.Time)
		key, kOk := k.(string)
		if ok && kOk && t.After(now) {
			out[key] = t.Format(time.RFC3339)
		}
		return true
	})
	b, err := json.Marshal(out)
	if err != nil {
		return
	}
	noFactionPath := resolveStUnionNoFactionFilePath()
	_ = os.MkdirAll(filepath.Dir(noFactionPath), 0o755)
	_ = os.WriteFile(noFactionPath, b, 0o644)
}

// stUnionNoFactionRecheckAt 返回该角色「服务端已明确答复未加入仙盟」的缓存到期时间。
//
// 仅由 337 的 StUnionTaskNotInUnion 结果码写入（服务端权威答复），其它仙盟
// 例程只读不写：未加入仙盟时仙盟面板/城镇会话都只会静默无回包，各例程每轮
// 各自空等一次超时（s1 实测 guild_activities/sa_union_worship/sect_monster
// 每 30 分钟各探一次）。命中缓存时直接跳过，不做探测。
func stUnionNoFactionRecheckAt(session *client.RoleSession) (time.Time, bool) {
	if session == nil {
		return time.Time{}, false
	}
	stUnionNoFactionLoadOnce.Do(loadStUnionNoFaction)
	if v, ok := stUnionNoFactionUntil.Load(stUnionNoFactionRoleKey(session)); ok {
		if t, ok := v.(time.Time); ok && time.Now().Before(t) {
			return t, true
		}
	}
	return time.Time{}, false
}

// stUnionIncenseOfferID 上香档位（1 为白色最底档：铜钱/免费；2、3 为元宝档，禁止）。
const stUnionIncenseOfferID int32 = 1

// stUnionIncenseDropKey 上香静默丢包的独立计数键：与魔神挑战分开统计，
// 避免 337 的成功把上香计数清零，也避免上香失败拖累 337 的退避。
const stUnionIncenseDropKey = "st_union_incense"

// maxStUnionIncenseSectTownTries 跨服无回包后，改用仙盟城镇会话兜底探测的最大次数。
// 2026-11-16 16:42 实测城镇会话连 179/10 也收不到回包，故只保留最初两次探测。
const maxStUnionIncenseSectTownTries = 2

// maxStUnionGodFights 单轮最多魔神挑战次数（每周 3 次）。
const maxStUnionGodFights = 3

// maxStUnionTicketBuys 单轮最多购买挑战券次数（用户确认首次用道源购买）。
const maxStUnionTicketBuys = 2

// stUnionTicketBuyDisabled 一旦检测到购买消耗元宝，本进程内不再自动购买。
var stUnionTicketBuyDisabled atomic.Bool

// stUnionTicketStatePath 记录「买了挑战券仍然提示次数已用完」的日期，
// 跨进程持久化（与 server_chat_room_state.json 同样的做法），避免每次
// 重启后又白买一张券。
var (
	defaultStUnionTicketStatePath = "data/runtime/st_union_ticket_state.json"
	stUnionTicketStatePath        = defaultStUnionTicketStatePath
)

func resolveStUnionTicketStatePath() string {
	if stUnionTicketStatePath == defaultStUnionTicketStatePath {
		return paths.RuntimeFile("st_union_ticket_state.json")
	}
	return stUnionTicketStatePath
}

// stUnionTicketIneffectiveDay 内存缓存，文件不可用时的兜底。
var stUnionTicketIneffectiveDay atomic.Value // string

func stUnionTicketIneffective(today string) bool {
	if v, _ := stUnionTicketIneffectiveDay.Load().(string); v == today {
		return true
	}
	b, err := os.ReadFile(resolveStUnionTicketStatePath())
	if err != nil {
		return false
	}
	var st struct {
		IneffectiveDate string `json:"ineffective_date"`
	}
	if json.Unmarshal(b, &st) != nil {
		return false
	}
	return st.IneffectiveDate == today
}

func markStUnionTicketIneffective(today string) {
	stUnionTicketIneffectiveDay.Store(today)
	ticketPath := resolveStUnionTicketStatePath()
	_ = os.MkdirAll(filepath.Dir(ticketPath), 0o755)
	b, _ := json.Marshal(map[string]string{"ineffective_date": today})
	if err := os.WriteFile(ticketPath, b, 0o644); err != nil {
		slog.Info("写入仙盟挑战券状态失败", "path", ticketPath, "err", err)
	}
}

// openStUnionSession 建立仙界跨服会话；单测可替换为复用 mock 会话。
var openStUnionSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
	return s.OpenCrossServerSession(ctx)
}

// openStUnionSectSession 建立仙盟城镇会话；179/11 上香是仙盟场景写操作，
// 客户端从仙盟城镇进入，仙界跨服会话上会被服务端静默丢弃（179/0、179/10
// 只读面板在跨服会话可用，容易误判链路正常）。单测可替换。
var openStUnionSectSession = func(ctx context.Context, s *client.RoleSession) (*client.RoleSession, error) {
	return s.OpenSectTownSession(ctx)
}

// stUnionSelfNames 返回用于匹配 179/10 记录的本角色显示名。
//
// 179/10 记录里的数字 ID 与会话 PlayerID 可能不是同一命名空间，故同时用
// 登录同步的官方昵称（可能带 .sN 后缀）与配置角色名兜底。
func stUnionSelfNames(session *client.RoleSession) []string {
	names := []string{session.RoleName(), session.OriginNickName()}
	out := names[:0]
	for _, n := range names {
		if n == "" {
			continue
		}
		out = append(out, trimServerSuffix(n))
	}
	return out
}

// trimServerSuffix 去掉官方昵称的 ".sN" 区服后缀（如 "曹植始.s1" → "曹植始"）。
func trimServerSuffix(name string) string {
	i := strings.LastIndex(name, ".s")
	if i <= 0 || i+2 >= len(name) {
		return name
	}
	for _, r := range name[i+2:] {
		if r < '0' || r > '9' {
			return name
		}
	}
	return name[:i]
}

// logStUnionGodPanel 解析并打印 179/10 神像面板，返回「今日剩余次数 / 今日是否已上香 / 面板是否可读」。
//
// 优先采用服务端权威计数字段 total_count - incense_count (Main.swf::StUnionActivityController.getStUnionGodInfoData)；
// 仅当 total_count == 0 (兼容旧 mock) 时回退按历史记录匹配本角色名/ID。
func logStUnionGodPanel(scope string, session *client.RoleSession, resp *protocol.Packet) (remaining int, offered, known bool) {
	if resp == nil {
		return 0, false, false
	}
	head := resp.Payload
	if len(head) > 400 {
		head = head[:400]
	}
	slog.Info("仙盟神像面板", "scope", scope, "role_id", session.RoleID(),
		"len", len(resp.Payload), "hex", hex.EncodeToString(head))
	info, err := protocol.ParseStUnionGodInfo(resp.Payload)
	if err != nil {
		slog.Info("仙盟神像面板解析失败", "scope", scope, "role_id", session.RoleID(), "err", err)
		return 0, false, false
	}
	if info.HasCountInfo() {
		remaining = info.RemainingCount()
		offered = remaining <= 0
	} else {
		offered = info.OfferedToday(session.PlayerID(), stUnionSelfNames(session), time.Now())
		if !offered {
			remaining = 1
		}
	}
	var lastTime int64
	for _, rec := range info.Records {
		if rec.Time > lastTime {
			lastTime = rec.Time
		}
	}
	slog.Info("仙盟神像面板记录", "scope", scope, "role_id", session.RoleID(),
		"player_id", session.PlayerID(),
		"god_level", info.GodLevel(), "god_exp", info.Exp,
		"incense_count", info.IncenseCount(), "total_count", info.TotalCount(),
		"remaining", remaining,
		"records", len(info.Records), "offered_today", offered,
		"last_record_at", time.Unix(lastTime, 0).Format(time.DateTime))
	return remaining, offered, true
}

// tryStUnionIncenseOnSectSession 在仙盟城镇会话上按 179/0 → 179/10 → 179/11
// 重试上香，返回 179/11 回包；offered=true 表示 179/10 面板证明今日已上香，
// 此时不再发 179/11（服务端会对重复上香静默丢包）。
//
// 179/10 只读面板在仙界跨服会话可用，但上香是仙盟场景写操作：跨服会话上服务端
// 会静默丢弃 179/11（2026-11-16 00:21 起多次实测，均在上香前刚成功拉过 179/10）。
// 仙盟城镇会话（8252）才是官方客户端打开神像面板/点击上香的会话，故作为兜底。
// 仅在上一步拿到回包后才发下一步，避免 PrevAct 链路令牌错位。
func tryStUnionIncenseOnSectSession(ctx context.Context, session *client.RoleSession,
	timeout time.Duration) (resp *protocol.Packet, offered bool) {
	sect, err := openStUnionSectSession(ctx, session)
	if err != nil {
		slog.Info("仙盟城镇会话建立失败，跳过城镇会话上香", "role_id", session.RoleID(), "err", err)
		return nil, false
	}
	if sect != session {
		defer sect.Close()
	}
	sectCaller := kit.NewCaller(ctx, sect, timeout)
	call := func(pkt *protocol.Packet, act uint32) *protocol.Packet {
		resp, err := sectCaller.CallResync(pkt, act)
		if err != nil {
			slog.Info("仙盟城镇会话无回包", "role_id", session.RoleID(),
				"action", fmt.Sprintf("0x%08X", act), "err", err)
			return nil
		}
		return resp
	}
	if call(protocol.BuildStUnionTreeInfoPacket(), protocol.ActionIDStUnionTreeInfo) == nil {
		return nil, false
	}
	godResp := call(protocol.BuildStUnionGodInfoPacket(), protocol.ActionIDStUnionGodInfo)
	if godResp == nil {
		return nil, false
	}
	if _, offered, _ := logStUnionGodPanel("sect_town", session, godResp); offered {
		return nil, true
	}
	return call(protocol.BuildStUnionIncensePacket(stUnionIncenseOfferID),
		protocol.ActionIDStUnionGodIncense), false
}

// StUnionRitualConfig 仙盟魔神挑战策略配置。
type StUnionRitualConfig struct {
	// CoinOnly 为 true 时禁止在挑战券不足时消耗道源购买仙盟魔神挑战券；
	// 已有挑战券的魔神挑战仍正常执行。
	CoinOnly bool
}

// NewStUnionIncenseRoutine 构造「仙盟上香」例程 (Mod 179/10-11, 仅白檀香铜钱档, 0 元宝)。
func NewStUnionIncenseRoutine() scheduler.ActivityRoutine {
	const callTimeout = 10 * time.Second
	return scheduler.NewBaseRoutine(
		"st_union_incense",
		"social",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseEarlyBattle, 0),
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if until, cached := stUnionNoFactionRecheckAt(session); cached {
				slog.Info("仙盟上香：此前确认未加入仙盟，缓存期内跳过",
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
				slog.Info("仙盟功能未开放，跳过仙盟上香",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDFaction)
				return scheduler.ErrConditionNotMet
			}
			// 威望功能(145)门控 179/10 神像面板与 179/11 上香：未开放时提前跳过，彻底避免丢包。
			powerFameOpen, _ := session.IsFunctionOpen(ctx, protocol.FunctionIDPowerFame)
			if !powerFameOpen {
				slog.Info("威望功能未开放，跳过仙盟神像上香(179/10、179/11)",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDPowerFame)
				return scheduler.ErrConditionNotMet
			}

			cross, err := openStUnionSession(ctx, session)
			if err != nil {
				slog.Info("仙盟跨服会话建立失败，稍后重试",
					"role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "仙盟跨服会话不可用")
			}
			if cross != session {
				defer cross.Close()
			}
			crossCaller := kit.NewCaller(ctx, cross, callTimeout)
			call := func(pkt *protocol.Packet, act uint32, timeout ...time.Duration) *protocol.Packet {
				resp, err := crossCaller.CallResync(pkt, act, timeout...)
				if err != nil {
					slog.Info("仙盟协议无回包", "role_id", session.RoleID(),
						"action", act, "err", err)
					return nil
				}
				return resp
			}

			// 仅白檀香 offer_id=1，10 万铜钱，0 元宝。
			const maxIncensePerRun = 3
			drops := scheduler.SilentDropCountCtx(ctx, session, stUnionIncenseDropKey)
			for round := 0; round < maxIncensePerRun && ctx.Err() == nil; round++ {
				remaining, offeredToday, godKnown := logStUnionGodPanel("cross",
					session, call(protocol.BuildStUnionGodInfoPacket(), protocol.ActionIDStUnionGodInfo))
				if offeredToday {
					scheduler.ResetSilentDropsCtx(ctx, session, stUnionIncenseDropKey)
					if round == 0 {
						slog.Info("仙盟神像面板显示今日已上香，跳过 179/11",
							"role_id", session.RoleID())
					}
					break
				}
				if coins := session.GetPlayerState().Coins; coins > 0 && coins < protocol.StUnionIncenseCoinCost {
					slog.Info("铜钱不足，跳过仙盟白檀香上香", "role_id", session.RoleID(),
						"coins", coins, "need", protocol.StUnionIncenseCoinCost)
					break
				}
				if !godKnown && round == 0 {
					slog.Info("仙盟神像面板不可用，仍尝试上香", "role_id", session.RoleID())
				}
				variant := "cross"
				incenseResp := call(protocol.BuildStUnionIncensePacket(stUnionIncenseOfferID),
					protocol.ActionIDStUnionGodIncense)
				if incenseResp == nil && round == 0 && drops < maxStUnionIncenseSectTownTries {
					slog.Info("仙盟上香在跨服会话无回包，改在仙盟城镇会话重试",
						"role_id", session.RoleID(), "consecutive", drops)
					variant = "sect_town"
					var sectOffered bool
					incenseResp, sectOffered = tryStUnionIncenseOnSectSession(ctx, session, callTimeout)
					if sectOffered {
						scheduler.ResetSilentDropsCtx(ctx, session, stUnionIncenseDropKey)
						break
					}
				}
				if incenseResp == nil {
					if abort := crossCaller.AbortErr(); abort != nil {
						return abort
					}
					n := scheduler.NoteSilentDropCtx(ctx, session, stUnionIncenseDropKey)
					if n == 1 || n%24 == 0 {
						slog.Warn("仙盟上香无回包", "role_id", session.RoleID(),
							"consecutive", n, "last_variant", variant)
					}
					return scheduler.NewCooldown(30*time.Minute, "仙盟上香无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, stUnionIncenseDropKey)
				res, pErr := protocol.ParseStUnionIncenseResult(incenseResp.Payload)
				if pErr != nil {
					slog.Warn("仙盟上香回包解析失败", "role_id", session.RoleID(),
						"variant", variant, "err", pErr,
						"payload_hex", hex.EncodeToString(incenseResp.Payload))
					break
				}
				if res.Result != protocol.StUnionIncenseSuccess {
					slog.Info("仙盟上香未成功", "role_id", session.RoleID(), "variant", variant,
						"result", res.Result, "result_text", protocol.StUnionIncenseResultText(res.Result))
					break
				}
				slog.Info("仙盟上香成功", "role_id", session.RoleID(), "variant", variant,
					"offer_id", stUnionIncenseOfferID, "fame", res.A, "contribute", res.B, "ticket_num", res.C)
				if remaining <= 1 {
					break
				}
			}
			return nil
		},
	)
}

// NewStUnionGodRoutine 构造「仙盟魔神挑战」例程 (Mod 337, 跨服仙盟, 0 元宝)。
func NewStUnionGodRoutine(cfgs ...StUnionRitualConfig) scheduler.ActivityRoutine {
	const callTimeout = 10 * time.Second
	const fightTimeout = 30 * time.Second
	var cfg StUnionRitualConfig
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}
	return scheduler.NewBaseRoutine(
		"st_union_god",
		"social",
		scheduler.ScheduleCron,
		scheduler.PhasePriority(scheduler.PhaseEarlyBattle, 1),
		0,
		func(ctx context.Context, session *client.RoleSession, jitter *scheduler.Jitter) error {
			if session == nil {
				return client.ErrNotConnected
			}
			if until, cached := stUnionNoFactionRecheckAt(session); cached {
				slog.Info("仙盟魔神挑战：此前确认未加入仙盟，缓存期内跳过",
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
				slog.Info("仙盟功能未开放，跳过仙盟魔神挑战",
					"role_id", session.RoleID(), "function_id", protocol.FunctionIDFaction)
				return scheduler.ErrConditionNotMet
			}

			cross, err := openStUnionSession(ctx, session)
			if err != nil {
				slog.Info("仙盟跨服会话建立失败，稍后重试",
					"role_id", session.RoleID(), "err", err)
				return scheduler.NewCooldown(30*time.Minute, "仙盟跨服会话不可用")
			}
			if cross != session {
				defer cross.Close()
			}
			crossCaller := kit.NewCaller(ctx, cross, callTimeout)
			call := func(pkt *protocol.Packet, act uint32, timeout ...time.Duration) *protocol.Packet {
				resp, err := crossCaller.CallResync(pkt, act, timeout...)
				if err != nil {
					slog.Info("仙盟协议无回包", "role_id", session.RoleID(),
						"action", act, "err", err)
					return nil
				}
				return resp
			}

			// 仙盟魔神挑战（券不足时可用道源购买；不消耗元宝）。
			if infoResp := call(protocol.BuildStUnionTaskInfoPacket(),
				protocol.ActionIDStUnionTaskInfo); infoResp == nil {
				if abort := crossCaller.AbortErr(); abort != nil {
					return abort
				}
				slog.Info("仙盟魔神挑战面板无回包，稍后再试", "role_id", session.RoleID())
				return scheduler.HandleSilentDropCtx(ctx, session, "st_union_god", 3,
					time.Hour, "仙盟魔神挑战面板无回包")
			} else if info, iErr := protocol.ParseStUnionTaskInfo(infoResp.Payload); iErr == nil {
				slog.Info("仙盟魔神挑战面板", "role_id", session.RoleID(),
					"a", info.A, "b", info.B, "c", info.C, "d", info.D)
			}
			fights := 0
			buys := 0
			boughtThisRun := false
			today := time.Now().Format("2006-01-02")
			buyIneffectiveToday := func() bool { return stUnionTicketIneffective(today) }
			for fights < maxStUnionGodFights && ctx.Err() == nil {
				fightResp := call(protocol.BuildStUnionTaskFightPacket(),
					protocol.ActionIDStUnionTaskFight, fightTimeout)
				if fightResp == nil {
					if abort := crossCaller.AbortErr(); abort != nil {
						return abort
					}
					return scheduler.HandleSilentDropCtx(ctx, session, "st_union_god", 3,
						time.Hour, "仙盟魔神挑战无回包")
				}
				scheduler.ResetSilentDropsCtx(ctx, session, "st_union_god")
				code, fErr := protocol.ParseStUnionResult(fightResp.Payload)
				if fErr != nil {
					return scheduler.NewCooldown(10*time.Minute, "仙盟魔神挑战回包解析失败")
				}
				if code == protocol.StUnionTaskNoTicket && cfg.CoinOnly {
					slog.Info("当前区服配置为仅花铜钱 (coin_only)，跳过消耗道源购买仙盟魔神挑战券",
						"role_id", session.RoleID(), "fights", fights)
					return nil
				}
				if code == protocol.StUnionTaskNoTicket && buys < maxStUnionTicketBuys &&
					!stUnionTicketBuyDisabled.Load() && !buyIneffectiveToday() {
					before := session.GetPlayerState().Ingots
					buyResp := call(protocol.BuildStUnionTaskBuyTicketPacket(),
						protocol.ActionIDStUnionTaskBuyTicket)
					after := session.GetPlayerState().Ingots
					if buyResp == nil {
						slog.Info("仙盟购买挑战券无回包", "role_id", session.RoleID())
						return nil
					}
					buyCode, bErr := protocol.ParseStUnionResult(buyResp.Payload)
					if bErr != nil {
						return nil
					}
					slog.Info("仙盟购买挑战券", "role_id", session.RoleID(),
						"result", buyCode, "result_text", protocol.StUnionTaskResultText(buyCode),
						"ingots_before", before, "ingots_after", after)
					if buyCode != protocol.StUnionTaskSuccess {
						return nil
					}
					if before > 0 && after > 0 && after < before {
						stUnionTicketBuyDisabled.Store(true)
						slog.Error("仙盟挑战券购买消耗了元宝，已停止自动购买",
							"role_id", session.RoleID(), "ingots_before", before, "ingots_after", after)
						return nil
					}
					buys++
					boughtThisRun = true
					continue
				}
				if code != protocol.StUnionTaskSuccess {
					if code == protocol.StUnionTaskNotInUnion {
						stUnionNoFactionUntil.Store(stUnionNoFactionRoleKey(session), time.Now().Add(stUnionNoFactionCache))
						saveStUnionNoFaction()
					}
					slog.Info("仙盟魔神挑战结束", "role_id", session.RoleID(),
						"fights", fights, "result", code,
						"result_text", protocol.StUnionTaskResultText(code))
					if boughtThisRun && code == protocol.StUnionTaskTimesUsed {
						// 刚用道源买了挑战券仍然次数已用完：当天不再购买。
						markStUnionTicketIneffective(today)
						slog.Info("购买挑战券后仍次数已用完，今日不再自动购买",
							"role_id", session.RoleID())
					}
					return nil
				}
				fights++
				slog.Info("仙盟魔神挑战成功", "role_id", session.RoleID(), "fights", fights)
			}
			slog.Info("仙盟魔神挑战本轮完成", "role_id", session.RoleID(), "fights", fights)
			return nil
		},
	)
}
