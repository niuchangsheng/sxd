//go:build probe

// 目标: 只读盘点命格背包 (22/4 get_bag_list)，列出每件命格的类型/等级/格子，
// 并按 类型+等级 归组，用于判断背包 20/20 已满时是否存在可合并的重复命格。
//
// 背景: 命格背包满导致免费猎命无法领取临时命格（22/2 返回 BAG_FULL），
// 用户选择“先只读盘点”。本探针不发送任何写操作（不合并、不丢弃、不购买格子）。
//
// 运行（先停服）:
//
//	SXD_CONFIG=configs/niuchangsheng.yaml SXD_PROBE_ROLE_INDEX=1 \
//	  go run -tags=probe test/probes/probe_fate_bag_inventory_live.go
package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/platform"
	"sxd-pie-ng/internal/protocol"
)

const actionFateGetBagList uint32 = 0x00160004 // 22/4 get_bag_list

type fateTypeInfo struct {
	name    string
	quality int
}

type bagEntry struct {
	ID    int32
	Level int16
	Qual  uint8
	Grid  int32
	E1    int32
	E2    int32
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)
	cfgPath := os.Getenv("SXD_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/niuchangsheng.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("加载配置失败", "err", err)
		return
	}
	acc := cfg.Accounts[0]
	idx := 0
	if v := os.Getenv("SXD_PROBE_ROLE_INDEX"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n >= 0 && n < len(acc.Roles) {
			idx = n
		}
	}
	role := acc.Roles[idx]

	names := loadFateTypes()

	tc := platform.NewTicketCache(90 * time.Minute)
	auth, err := platform.NewXindongAuthenticator()
	if err != nil {
		slog.Error("创建认证器失败", "err", err)
		return
	}
	auth.SetCookie(acc.Cookie)
	tc.RegisterAuthenticator(auth)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	tc.Invalidate(acc.Platform, acc.Username, role.ServerID)
	ticket, err := tc.GetOrFetch(ctx, acc.Platform, acc.Username, acc.Password, role.ServerID)
	if err != nil {
		slog.Error("换票失败", "err", err)
		return
	}
	roleCfg := client.SessionConfig{
		RoleID:               fmt.Sprintf("%s-%s", role.ServerID, role.RoleName),
		RoleName:             role.RoleName,
		Username:             acc.Username,
		ServerAddr:           ticket.GatewayURL,
		ServerID:             role.ServerID,
		Platform:             acc.Platform,
		Authenticator:        client.DefaultAuthenticator,
		MaxReconnectAttempts: 1,
	}
	client.ApplyTicket(&roleCfg, ticket)
	sess := client.NewRoleSession(roleCfg)
	if err := sess.Start(ctx); err != nil {
		slog.Error("启动会话失败", "err", err)
		return
	}
	defer sess.Close()
	deadline := time.Now().Add(30 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		slog.Error("会话未激活", "state", sess.State())
		return
	}
	slog.Info("会话已激活", "role_id", roleCfg.RoleID, "stamina", sess.GetBaseStamina())

	pkt := protocol.NewPacketWithExplicitPrevAct(actionFateGetBagList, nil, sess.LastRxActionID())
	c, cc := context.WithTimeout(ctx, 8*time.Second)
	resp, callErr := sess.Call(c, pkt, actionFateGetBagList)
	cc()
	if callErr != nil || resp == nil {
		slog.Error("22/4 无回包", "err", callErr)
		return
	}
	payload := protocol.DecompressPayloadIfNeeded(resp.Payload)
	slog.Info("22/4 回包", "len", len(payload), "hex", hex.EncodeToString(payload))

	entries, used, pErr := parseBagEntries(payload)
	if pErr != nil {
		slog.Warn("启发式解析失败，仅保留原始 hex", "err", pErr, "bytes_used", used)
		return
	}
	slog.Info("命格背包条目", "count", len(entries))
	groups := map[string][]bagEntry{}
	for _, e := range entries {
		info, ok := names[e.ID]
		name := fmt.Sprintf("未知(%d)", e.ID)
		if ok {
			name = info.name
		}
		slog.Info("命格", "grid", e.Grid, "type_id", e.ID, "name", name,
			"level", e.Level, "quality", e.Qual, "e1", e.E1, "e2", e.E2)
		key := fmt.Sprintf("%s/Lv%d", name, e.Level)
		groups[key] = append(groups[key], e)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if n := len(groups[k]); n > 1 {
			slog.Warn("重复命格（可考虑合并）", "group", k, "count", n)
		}
	}
}

func loadFateTypes() map[int32]fateTypeInfo {
	out := make(map[int32]fateTypeInfo)
	db, err := sql.Open("sqlite", "file:data/gamedata.db?mode=ro")
	if err != nil {
		slog.Warn("打开 gamedata.db 失败，无法解析命格名称", "err", err)
		return out
	}
	defer db.Close()
	rows, err := db.Query("SELECT id, sxdname, Quality FROM fatetype")
	if err != nil {
		slog.Warn("查询 fatetype 失败", "err", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int32
		var name sql.NullString
		var q sql.NullInt64
		if err := rows.Scan(&id, &name, &q); err != nil {
			continue
		}
		out[id] = fateTypeInfo{name: name.String, quality: int(q.Int64)}
	}
	slog.Info("加载命格类型字典", "count", len(out))
	return out
}

// parseBagEntries 按官方 schema 启发式解析：
// Uint16 count，随后每项 [Int32 id][Int16 level][Uint8 quality][Int32 grid]
// [Int32 e1][Uint8 b][Int32 e2][Uint8 b2][Uint16 n][Int16×n][Int32][Int32]。
func parseBagEntries(payload []byte) ([]bagEntry, int, error) {
	r := protocol.NewReader(payload)
	count, err := r.ReadUint16()
	if err != nil {
		return nil, 0, fmt.Errorf("读取条目数失败: %w", err)
	}
	if count > 200 {
		return nil, 0, fmt.Errorf("条目数异常: %d", count)
	}
	var out []bagEntry
	for i := 0; i < int(count); i++ {
		var e bagEntry
		if e.ID, err = r.ReadInt32(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 id: %w", i+1, err)
		}
		if e.Level, err = r.ReadInt16(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 level: %w", i+1, err)
		}
		if e.Qual, err = r.ReadUint8(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 quality: %w", i+1, err)
		}
		if e.Grid, err = r.ReadInt32(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 grid: %w", i+1, err)
		}
		if e.E1, err = r.ReadInt32(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 e1: %w", i+1, err)
		}
		if _, err = r.ReadUint8(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 b: %w", i+1, err)
		}
		if e.E2, err = r.ReadInt32(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 e2: %w", i+1, err)
		}
		if _, err = r.ReadUint8(); err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 b2: %w", i+1, err)
		}
		n, err := r.ReadUint16()
		if err != nil {
			return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 stats 数: %w", i+1, err)
		}
		for j := 0; j < int(n); j++ {
			if _, err = r.ReadInt16(); err != nil {
				return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 stat[%d]: %w", i+1, j, err)
			}
		}
		for k := 0; k < 2; k++ {
			if _, err = r.ReadInt32(); err != nil {
				return out, len(payload) - r.Remaining(), fmt.Errorf("第 %d 项 tail%d: %w", i+1, k, err)
			}
		}
		out = append(out, e)
	}
	return out, len(payload) - r.Remaining(), nil
}

func int32Bytes(v int32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	return b[:]
}