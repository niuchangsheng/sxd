package social

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/scheduler"
)

func devilPanel(weekStone, weekStone2 int32, souls []protocol.DevilSoul) protocol.DevilMatchPanel {
	return protocol.DevilMatchPanel{
		Result:       protocol.DevilResultSuccess,
		LevelSection: 6,
		// 默认给足屠魔令，避免“屠魔令为 0 直接跳过”的卫语句掩盖各用例的分支。
		TumoLingNum:   3,
		Souls:         souls,
		WeekStone:     weekStone,
		WeekStoneMax:  20,
		WeekStone2:    weekStone2,
		WeekStone2Max: 20,
	}
}

// TestDevilExpeditionRoutine_SkipsWhenAllMaterialsCapped 验证三类材料达上限时
// 不再触发任何 start_expedition_single。
func TestDevilExpeditionRoutine_SkipsWhenAllMaterialsCapped(t *testing.T) {
	var startCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(devilPanel(
				20, 20, []protocol.DevilSoul{
					{RoleID: 486, WeekSoul: 20, WeekMaxSoul: 20},
					{RoleID: 487, WeekSoul: 20, WeekMaxSoul: 20},
					{RoleID: 488, WeekSoul: 20, WeekMaxSoul: 20},
				})))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("材料达上限时不得开始远征, start calls = %d", startCalls.Load())
	}
}

// TestDevilExpeditionRoutine_NotEnoughTumoling 验证屠魔令不足时跳过三类伙伴。
func TestDevilExpeditionRoutine_NotEnoughTumoling(t *testing.T) {
	var startCalls, enterCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(devilPanel(
				0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultNotEnoughItem}))
		case protocol.ActionIDDevilEnterTown:
			enterCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	if startCalls.Load() != 3 {
		t.Fatalf("三类伙伴各尝试一次, start calls = %d", startCalls.Load())
	}
	if enterCalls.Load() != 0 {
		t.Fatalf("屠魔令不足时不得进入关卡, enter calls = %d", enterCalls.Load())
	}
}

// TestDevilExpeditionRoutine_ZeroTumolingSkipsWithoutRequest 验证面板显示
// 屠魔令为 0 时直接进入冷却，不再发送必然被服务端静默丢弃的 start 请求
// （2026-11-15 线上实测：tumoling=0 时 429/63 无任何回包）。
func TestDevilExpeditionRoutine_ZeroTumolingSkipsWithoutRequest(t *testing.T) {
	var startCalls atomic.Int32
	panel := devilPanel(0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})
	panel.TumoLingNum = 0
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("屠魔令为 0 应返回 CooldownError, 实际: %v", err)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("屠魔令为 0 时不得发送 start 请求, start calls = %d", startCalls.Load())
	}
}

// TestDevilExpeditionRoutine_YinYangFightsUntilFailed 验证双生伙伴：
// 进入关卡后按 移动→战斗 循环，直到战斗返回失败，并退出远征。
func TestDevilExpeditionRoutine_YinYangFightsUntilFailed(t *testing.T) {
	var startCalls, enterCalls, fightCalls, quitCalls, moveCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(devilPanel(
				0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			typeID := pkt.Payload[0]
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			if typeID == protocol.DevilMissionYinYang {
				// 模拟服务端推送 notify_enter_mission [Int 6][Int 144][Int 1]。
				w := protocol.NewWriter()
				w.WriteInt32(6).WriteInt32(144).WriteInt32(1)
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
			}
		case protocol.ActionIDDevilEnterTown:
			enterCalls.Add(1)
			w := protocol.NewWriter().WriteUint8(protocol.DevilResultSuccess).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetPlayers:
			w := protocol.NewWriter().WriteUint16(0)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetMissionDataM6:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionYinYang, protocol.DevilResultSuccess,
				[]int32{2, 1},
				[]protocol.DevilRefine{{Got: 0, CurrentBout: 0, NeedBout: 2, Week: 0, WeekMax: 20}}))
		case protocol.ActionIDDevilGetMissionDataM5, protocol.ActionIDDevilGetMissionDataM7:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionMonsterGod, protocol.DevilResultSuccess, nil, nil))
		case protocol.ActionIDDevilMoveTo:
			moveCalls.Add(1) // 无回包
		case protocol.ActionIDDevilFightMonsterM6:
			n := fightCalls.Add(1)
			result := protocol.DevilResultSuccess
			if n >= 3 {
				result = protocol.DevilResultFailed
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{result}))
		case protocol.ActionIDDevilQuit:
			quitCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilRejectBuyBox, protocol.ActionIDDevilCloseMatchPanel,
			protocol.ActionIDDevilGetSkipWarInfo, protocol.ActionIDDevilGetDeployInfo,
			protocol.ActionIDDevilGetTeamStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	if enterCalls.Load() != 1 {
		t.Fatalf("仅双生伙伴应进入关卡, enter calls = %d", enterCalls.Load())
	}
	// 队伍 1 连续成功 2 场后失败，切换队伍 2 再失败，共 4 场。
	if fightCalls.Load() != 4 {
		t.Fatalf("两个队伍均失败后应停止, fight calls = %d", fightCalls.Load())
	}
	if moveCalls.Load() != 4 {
		t.Fatalf("每次战斗前应移动, move calls = %d", moveCalls.Load())
	}
	if quitCalls.Load() == 0 {
		t.Fatal("结束该伙伴挑战后应退出远征")
	}
}

// TestDevilExpeditionRoutine_SkipsCappedSoul 验证魔灵全部达上限时跳过魔神伙伴。
func TestDevilExpeditionRoutine_SkipsCappedSoul(t *testing.T) {
	var startPayloads []byte
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(devilPanel(
				0, 0, []protocol.DevilSoul{{RoleID: 486, WeekSoul: 20, WeekMaxSoul: 20}})))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startPayloads = append(startPayloads, pkt.Payload[0])
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultNotEnoughItem}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	for _, p := range startPayloads {
		if p == protocol.DevilMissionMonsterGod {
			t.Fatalf("魔灵达上限时不应触发魔神伙伴: %v", startPayloads)
		}
	}
	if len(startPayloads) != 2 {
		t.Fatalf("应仅尝试双生与隐仙, start payloads = %v", startPayloads)
	}
}

func TestDevilMaterialCapped(t *testing.T) {
	if capped, _ := devilMaterialCapped(&protocol.DevilMatchPanel{WeekStone: 20, WeekStoneMax: 20}, protocol.DevilMissionYinYang); !capped {
		t.Fatal("阴阳石 20/20 应判定达上限")
	}
	if capped, _ := devilMaterialCapped(&protocol.DevilMatchPanel{WeekStone: 10, WeekStoneMax: 20}, protocol.DevilMissionYinYang); capped {
		t.Fatal("阴阳石 10/20 不应判定达上限")
	}
	if capped, _ := devilMaterialCapped(&protocol.DevilMatchPanel{
		Souls: []protocol.DevilSoul{{WeekSoul: 20, WeekMaxSoul: 20}, {WeekSoul: 19, WeekMaxSoul: 20}},
	}, protocol.DevilMissionMonsterGod); capped {
		t.Fatal("仍有魔灵未达上限时不应跳过魔神")
	}
	if !devilRefinesCapped([]protocol.DevilRefine{{Week: 20, WeekMax: 20}}) {
		t.Fatal("炼化 20/20 应判定达上限")
	}
}

// TestDevilExpeditionRoutine_StopsAfterConsecutiveTeamFailures 验证连续 3 个队伍
// 战斗失败后结束该关卡，而不是把整张队伍列表逐个打一遍。
func TestDevilExpeditionRoutine_StopsAfterConsecutiveTeamFailures(t *testing.T) {
	var fightCalls, quitCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(devilPanel(
				0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})))
		case protocol.ActionIDDevilStartExpeditionSingle:
			typeID := pkt.Payload[0]
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			if typeID == protocol.DevilMissionYinYang {
				w := protocol.NewWriter()
				w.WriteInt32(6).WriteInt32(144).WriteInt32(1)
				_ = protocol.WritePacket(conn, protocol.NewPacket(
					protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
			}
		case protocol.ActionIDDevilEnterTown:
			w := protocol.NewWriter().WriteUint8(protocol.DevilResultSuccess).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetPlayers:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, protocol.NewWriter().WriteUint16(0).Bytes()))
		case protocol.ActionIDDevilGetMissionDataM6:
			// 5 个怪物队伍，全部战斗失败。
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionYinYang, protocol.DevilResultSuccess,
				[]int32{1, 2, 3, 4, 5},
				[]protocol.DevilRefine{{Got: 0, CurrentBout: 0, NeedBout: 2, Week: 0, WeekMax: 20}}))
		case protocol.ActionIDDevilGetMissionDataM5, protocol.ActionIDDevilGetMissionDataM7:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionMonsterGod, protocol.DevilResultSuccess, nil, nil))
		case protocol.ActionIDDevilMoveTo:
			// 单向通知，不回包。
		case protocol.ActionIDDevilFightMonsterM6:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultFailed}))
		case protocol.ActionIDDevilQuit:
			quitCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilRejectBuyBox, protocol.ActionIDDevilCloseMatchPanel,
			protocol.ActionIDDevilGetSkipWarInfo, protocol.ActionIDDevilGetDeployInfo,
			protocol.ActionIDDevilGetTeamStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	if got := fightCalls.Load(); got != 3 {
		t.Fatalf("连续 3 个队伍失败后应停止, fight calls = %d", got)
	}
	if quitCalls.Load() == 0 {
		t.Fatal("结束该伙伴挑战后应退出远征")
	}
}

// TestDevilExpeditionRoutine_InsufficientBagTumoling 验证开始前用 2/107 查询
// 背包屠魔令数量，少于 10 个时直接冷却，不发送必然被静默丢弃的 429/63。
func TestDevilExpeditionRoutine_InsufficientBagTumoling(t *testing.T) {
	var startCalls atomic.Int32
	sess := newSocialMockSessionWithItemNum(t, 9, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(devilPanel(
				0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("屠魔令不足应返回 CooldownError, got %v", err)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("屠魔令不足时不得发送 start 请求, start calls = %d", startCalls.Load())
	}
}

// devilMonsterGodSession 构造只走「魔神伙伴」的 mock：面板三只魔神、战斗恒成功。
// refines 由调用方提供，便于覆盖周上限分支。
func devilMonsterGodSession(
	t *testing.T,
	refines []protocol.DevilRefine,
	onFight func(teamID int32),
) *client.RoleSession {
	t.Helper()
	souls := make([]protocol.DevilSoul, 0, len(refines))
	for _, r := range refines {
		souls = append(souls, protocol.DevilSoul{RoleID: r.RoleID, WeekSoul: r.Week, WeekMaxSoul: r.WeekMax})
	}
	return newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(
				devilPanel(0, 0, souls)))
		case protocol.ActionIDDevilStartExpeditionSingle:
			if pkt.Payload[0] != protocol.DevilMissionMonsterGod {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultNotEnoughItem}))
				return
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			w := protocol.NewWriter()
			w.WriteInt32(5).WriteInt32(1).WriteInt32(1) // mission=5, town=1
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
		case protocol.ActionIDDevilEnterTown:
			w := protocol.NewWriter().WriteUint8(protocol.DevilResultSuccess).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetPlayers:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, protocol.NewWriter().WriteUint16(0).Bytes()))
		case protocol.ActionIDDevilGetMissionDataM5:
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionMonsterGod, protocol.DevilResultSuccess,
				[]int32{3, 2, 1}, refines))
		case protocol.ActionIDDevilMoveTo:
			// 官方无回包
		case protocol.ActionIDDevilFightMonsterM5:
			teamID := int32(binary.BigEndian.Uint32(pkt.Payload[:4]))
			if onFight != nil {
				onFight(teamID)
			}
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilRejectBuyBox, protocol.ActionIDDevilCloseMatchPanel,
			protocol.ActionIDDevilGetSkipWarInfo, protocol.ActionIDDevilGetDeployInfo,
			protocol.ActionIDDevilGetTeamStatus, protocol.ActionIDDevilQuit:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
}

// TestDevilExpeditionRoutine_MonsterGodSplitsNineFightsEvenly 验证魔神伙伴的
// 9 次挑战预算平均分给三只 boss（3/3/3），而不是全部压在排序第一的帝俊上。
func TestDevilExpeditionRoutine_MonsterGodSplitsNineFightsEvenly(t *testing.T) {
	var mu sync.Mutex
	perTeam := map[int32]int{}
	total := 0
	refines := []protocol.DevilRefine{
		{RoleID: 1, WeekMax: 20}, {RoleID: 2, WeekMax: 20}, {RoleID: 3, WeekMax: 20},
	}
	sess := devilMonsterGodSession(t, refines, func(teamID int32) {
		mu.Lock()
		perTeam[teamID]++
		total++
		mu.Unlock()
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if total != 9 {
		t.Fatalf("单轮应挑战 9 次, 实际 %d (perTeam=%v)", total, perTeam)
	}
	for _, team := range []int32{1, 2, 3} {
		if perTeam[team] != 3 {
			t.Fatalf("队伍 %d 应挑战 3 次, 实际 %d (perTeam=%v)", team, perTeam[team], perTeam)
		}
	}
}

// TestDevilExpeditionRoutine_MonsterGodSkipsCappedBoss 验证某只魔神本周魔灵
// 达 20 上限后跳过它，只打其余 boss。
func TestDevilExpeditionRoutine_MonsterGodSkipsCappedBoss(t *testing.T) {
	var mu sync.Mutex
	perTeam := map[int32]int{}
	refines := []protocol.DevilRefine{
		{RoleID: 1, Week: 20, WeekMax: 20}, // 帝俊已达上限
		{RoleID: 2, WeekMax: 20},
		{RoleID: 3, WeekMax: 20},
	}
	sess := devilMonsterGodSession(t, refines, func(teamID int32) {
		mu.Lock()
		perTeam[teamID]++
		mu.Unlock()
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if perTeam[1] != 0 {
		t.Fatalf("已达周上限的魔神不应再被挑战: %v", perTeam)
	}
	if perTeam[2] != 3 || perTeam[3] != 3 {
		t.Fatalf("其余魔神应各挑战 3 次: %v", perTeam)
	}
}

// TestDevilTeamSoulCapped 验证单只魔神的周上限判定：refines 优先，缺失时回退
// 面板 soul_arr，两者都缺省按 20 兜底。
func TestDevilTeamSoulCapped(t *testing.T) {
	data := &protocol.DevilMissionData{Refines: []protocol.DevilRefine{
		{RoleID: 7, Week: 20, WeekMax: 20},
		{RoleID: 8, Week: 19, WeekMax: 20},
	}}
	panel := &protocol.DevilMatchPanel{Souls: []protocol.DevilSoul{
		{RoleID: 9, WeekSoul: 20, WeekMaxSoul: 20},
		{RoleID: 10, WeekSoul: 0, WeekMaxSoul: 20},
	}}
	if !devilTeamSoulCapped(7, data, panel) {
		t.Fatal("refines 达上限应判定为 capped")
	}
	if devilTeamSoulCapped(8, data, panel) {
		t.Fatal("refines 未达上限不应判定为 capped")
	}
	if !devilTeamSoulCapped(9, data, panel) {
		t.Fatal("refines 无该队伍时应回退面板 soul_arr 判定")
	}
	if devilTeamSoulCapped(10, data, panel) {
		t.Fatal("面板未达上限不应判定为 capped")
	}
	if devilTeamSoulCapped(11, data, panel) {
		t.Fatal("两处都无记录时不应误判 capped")
	}
	// week_max 缺失时按 20 兜底。
	fallback := &protocol.DevilMissionData{Refines: []protocol.DevilRefine{{RoleID: 12, Week: 20}}}
	if !devilTeamSoulCapped(12, fallback, nil) {
		t.Fatal("week_max 缺失时应按 20 兜底")
	}
}

// TestDevilWithinOpenWindow 验证魔界远征活动窗口判定（周五/周六/周日开放）。
func TestDevilWithinOpenWindow(t *testing.T) {
	base := time.Date(2026, 11, 30, 1, 0, 0, 0, time.Local) // 周一
	cases := map[time.Weekday]bool{
		time.Monday: false, time.Tuesday: false, time.Wednesday: false, time.Thursday: false,
		time.Friday: true, time.Saturday: true, time.Sunday: true,
	}
	for wd, want := range cases {
		offset := (int(wd) - int(time.Monday) + 7) % 7
		day := base.AddDate(0, 0, offset)
		if got := devilWithinOpenWindow(day); got != want {
			t.Fatalf("%s: devilWithinOpenWindow=%v, want %v", day.Weekday(), got, want)
		}
	}
}

// TestDevilExpeditionRoutine_NoFastTimesStopsAfterFirstAttempt 验证 429/63 返回
// NO_FAST_TIMES(86) 时立即熔断至次日重置，不再对后续两类伙伴重复发送必然失败
// 的开始请求（2026-12-05 s0-niuchangsheng 实测三类均返回 86）。
func TestDevilExpeditionRoutine_NoFastTimesStopsAfterFirstAttempt(t *testing.T) {
	var startCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := devilPanel(0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})
			panel.TumoLingNum = 100
			panel.FastTimes = 0
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultNoFastTimes}))
		}
	})
	defer sess.Close()

	err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("快速挑战次数不足应返回 ErrAttemptsExhausted, got %v", err)
	}
	if startCalls.Load() != 1 {
		t.Fatalf("返回 86 后应停止后续伙伴请求, start calls = %d", startCalls.Load())
	}
}

// fixDevilClock 固定例程使用的当前时间，避免活动窗口分支依赖真实星期。
func fixDevilClock(t *testing.T, at time.Time) {
	t.Helper()
	old := devilNow
	devilNow = func() time.Time { return at }
	t.Cleanup(func() { devilNow = old })
}

// TestDevilExpeditionRoutine_FunctionListFalseFallsBackToActivityStatus 验证
// 0/6 功能列表没有 201 时不再直接跳过，而是在活动窗口内改由 429/1 判定。
// 2026-12-06 探针实测：s1(128 级) 0/69 返回 FALSE，但 429/1 返回 DE_OPEN。
func TestDevilExpeditionRoutine_FunctionListFalseFallsBackToActivityStatus(t *testing.T) {
	fixDevilClock(t, time.Date(2026, 12, 6, 1, 0, 0, 0, time.Local)) // 周日
	var startCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(nil))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := devilPanel(0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})
			panel.TumoLingNum = 100
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultNoFastTimes}))
		}
	})
	defer sess.Close()

	err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("功能列表缺失时应由 429/1 判定并进入业务, got %v", err)
	}
	if startCalls.Load() != 1 {
		t.Fatalf("应发出一次 start 请求, got %d", startCalls.Load())
	}
}

// TestDevilExpeditionRoutine_PanelFailedSkipsStart 验证 429/1 开放但 429/2
// 返回 FAILED(3)（s1 实测全零面板）时不再把零值误读成“屠魔令为 0”，
// 而是记录结果码并冷却，且绝不发送 start。
func TestDevilExpeditionRoutine_PanelFailedSkipsStart(t *testing.T) {
	fixDevilClock(t, time.Date(2026, 12, 6, 1, 0, 0, 0, time.Local)) // 周日
	var startCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := devilPanel(0, 0, nil)
			panel.Result = protocol.DevilResultFailed
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
		}
	})
	defer sess.Close()

	err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil)
	var cd *scheduler.CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("面板失败应返回冷却, got %v", err)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("面板失败时不得发送 start, got %d", startCalls.Load())
	}
}

// newDevilReconnectingMockSession 构造支持 EnsureFreshConnection 重建的会话：
// 每次 Dialer 调用建立全新 net.Pipe，handler 的 gen 从 1 开始递增。
func newDevilReconnectingMockSession(
	t *testing.T,
	handler func(conn net.Conn, pkt *protocol.Packet, gen int),
) *client.RoleSession {
	t.Helper()
	var gen atomic.Int32
	var mu sync.Mutex
	var conns []net.Conn
	dial := func(context.Context, string, string) (net.Conn, error) {
		serverConn, clientConn := net.Pipe()
		curGen := int(gen.Add(1))
		mu.Lock()
		conns = append(conns, serverConn, clientConn)
		mu.Unlock()
		go func() {
			defer serverConn.Close()
			for {
				pkt, err := protocol.ReadPacket(serverConn)
				if err != nil {
					return
				}
				if pkt.ActionID == protocol.ActionIDPlayerGetFunctions {
					_ = protocol.WritePacket(serverConn, protocol.BuildPlayerFunctionsResultPacket(
						[]int32{protocol.FunctionIDDevilExpedition}))
					continue
				}
				handler(serverConn, pkt, curGen)
			}
		}()
		return clientConn, nil
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	sess := client.NewRoleSession(client.SessionConfig{
		RoleID:        "role-devil-reconnect-test",
		RoleName:      "魔界远征重建测试",
		ServerAddr:    "mock-pipe",
		Dialer:        dial,
		Authenticator: func(*client.RoleSession) error { return nil },
	})
	if err := sess.Start(context.Background()); err != nil {
		t.Fatalf("start session: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for sess.State() != client.StateActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if sess.State() != client.StateActive {
		t.Fatalf("session not active: %s", sess.State())
	}
	return sess
}

// TestDevilExpeditionRoutine_ItemNumDropReconnectsAndRetries 验证 2/107 带参
// 数量查询被老会话静默丢弃时，例程重建连接并重试，而不是直接空等 30 分钟
// （2026-12-06 01:19 s0-niuchangsheng 实测）。
func TestDevilExpeditionRoutine_ItemNumDropReconnectsAndRetries(t *testing.T) {
	fixDevilClock(t, time.Date(2026, 12, 6, 1, 0, 0, 0, time.Local)) // 周日
	var startCalls, itemQueries atomic.Int32
	sess := newDevilReconnectingMockSession(t, func(conn net.Conn, pkt *protocol.Packet, gen int) {
		switch pkt.ActionID {
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := devilPanel(0, 0, []protocol.DevilSoul{{RoleID: 486, WeekMaxSoul: 20}})
			panel.TumoLingNum = 100
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDItemGetTheItemNum:
			itemQueries.Add(1)
			if gen == 1 {
				return // 模拟老会话静默丢弃带参请求
			}
			w := protocol.NewWriter()
			w.WriteInt32(100)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilStartExpeditionSingle:
			startCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultNoFastTimes}))
		}
	})
	defer sess.Close()

	err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil)
	if !errors.Is(err, scheduler.ErrAttemptsExhausted) {
		t.Fatalf("重建后应继续执行并收到 86, got %v", err)
	}
	if itemQueries.Load() < 2 {
		t.Fatalf("应在新连接上重试 2/107, queries=%d", itemQueries.Load())
	}
	if startCalls.Load() != 1 {
		t.Fatalf("重建后应发出一次 start, got %d", startCalls.Load())
	}
}


// TestDevilSelectMissionOrder_AntiWasteDeficit 验证防浪费智能选关顺序：
// 剩余缺口 < 5 的小尾巴（如 17/20 差 3 个）自动延后至大缺口伙伴之后；
// 仅剩小尾巴时仍会正常返回以收尾。
func TestDevilSelectMissionOrder_AntiWasteDeficit(t *testing.T) {
	// 复现 2026-12-26 s0-tongchen 真实面板：阴阳石 17/20(缺3)、隐仙石 12/20(缺8)、魔神 18/60(缺42)。
	panel := &protocol.DevilMatchPanel{
		WeekStone:     17,
		WeekStoneMax:  20,
		WeekStone2:    12,
		WeekStone2Max: 20,
		Souls: []protocol.DevilSoul{
			{RoleID: 486, WeekSoul: 6, WeekMaxSoul: 20},
			{RoleID: 487, WeekSoul: 6, WeekMaxSoul: 20},
			{RoleID: 488, WeekSoul: 6, WeekMaxSoul: 20},
		},
	}
	got := devilSelectMissionOrder(panel)
	want := []uint8{
		protocol.DevilMissionMonsterGod,
		protocol.DevilMissionHermit,
		protocol.DevilMissionYinYang,
	}
	if len(got) != len(want) {
		t.Fatalf("order len=%d want=%d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order[%d]=%d want=%d (full=%v)", i, got[i], want[i], got)
		}
	}

	// 仅剩小尾巴时仍返回该伙伴完成周上限收尾。
	tailOnly := &protocol.DevilMatchPanel{
		WeekStone:     18,
		WeekStoneMax:  20,
		WeekStone2:    20,
		WeekStone2Max: 20,
		Souls: []protocol.DevilSoul{
			{RoleID: 486, WeekSoul: 20, WeekMaxSoul: 20},
		},
	}
	gotTail := devilSelectMissionOrder(tailOnly)
	if len(gotTail) != 1 || gotTail[0] != protocol.DevilMissionYinYang {
		t.Fatalf("tailOnly order=%v want=[YinYang]", gotTail)
	}
}

// TestDevilExpeditionRoutine_PostFightRefreshErrorContinues 验证单次战后刷新异常
// 不会立刻 break 丢弃剩余场次（修复 2026-12-25 00:07:33 线上只打 3 场误退问题）。
func TestDevilExpeditionRoutine_PostFightRefreshErrorContinues(t *testing.T) {
	var fightCalls, dataCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := devilPanel(0, 20, []protocol.DevilSoul{{RoleID: 486, WeekSoul: 20, WeekMaxSoul: 20}})
			panel.TumoLingNum = 30
			panel.FastTimes = 2
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilStartExpeditionSingle:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			w := protocol.NewWriter().WriteInt32(6).WriteInt32(144).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
		case protocol.ActionIDDevilEnterTown:
			w := protocol.NewWriter().WriteUint8(protocol.DevilResultSuccess).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetPlayers:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, protocol.NewWriter().WriteUint16(0).Bytes()))
		case protocol.ActionIDDevilGetMissionDataM6:
			n := dataCalls.Add(1)
			if n == 2 {
				// 第一次战后刷新返回空残包，模拟单次刷新失败。
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
				return
			}
			week := int32(0)
			if n >= 4 {
				week = 20 // 第 3 场战后达周上限正常收尾
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionYinYang, protocol.DevilResultSuccess,
				[]int32{1},
				[]protocol.DevilRefine{{Got: week, CurrentBout: 2, NeedBout: 2, Week: week, WeekMax: 20}}))
		case protocol.ActionIDDevilFightMonsterM6:
			fightCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilMoveTo:
			// 无回包
		case protocol.ActionIDDevilQuit, protocol.ActionIDDevilRejectBuyBox,
			protocol.ActionIDDevilCloseMatchPanel, protocol.ActionIDDevilGetSkipWarInfo,
			protocol.ActionIDDevilGetDeployInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	if fightCalls.Load() != 3 {
		t.Fatalf("单次刷新异常后应继续打满 3 场而非在第 1 场中断, got fights=%d", fightCalls.Load())
	}
}

// TestDevilExpeditionRoutine_NormalPathZeroIngotFallback 验证 fast_times=0 且道缘充足时
// 自动走 0 元宝普通替身通道（429/5 + 2×429/64 → M1 → M2 → M3 → M6 炼化），
// 且严禁调用可能消耗元宝的 429/54 get_clue；通关补票后下一伙伴无缝切回 429/63 速通通道。
func TestDevilExpeditionRoutine_NormalPathZeroIngotFallback(t *testing.T) {
	var createCalls, startNormalCalls, fastSingleCalls atomic.Int32
	var m1Fights, m2Doors, m3Fights, m6Fights, m7Fights atomic.Int32
	var subPositions []int32
	var nextTypes []uint8
	var mu sync.Mutex
	var panelRefreshed atomic.Bool

	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := protocol.DevilMatchPanel{
				Result:        protocol.DevilResultSuccess,
				IsComplete:    1, // 本周 Boss 已击杀，M3 通关后直通炼化
				LevelSection:  6,
				TumoLingNum:   100,
				Souls:         []protocol.DevilSoul{{RoleID: 486, WeekSoul: 20, WeekMaxSoul: 20}},
				WeekStone:     0,
				WeekStoneMax:  20,
				WeekStone2:    5,
				WeekStone2Max: 20,
				FastTimes:     0,
			}
			if panelRefreshed.Load() {
				// 第一轮普通通关后获得速通券，下一轮（隐仙）自动走 0 道缘速通通道。
				panel.WeekStone = 20
				panel.FastTimes = 1
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilCreateTeam:
			createCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilCallSubstitute:
			pos := int32(binary.BigEndian.Uint32(pkt.Payload[:4]))
			mu.Lock()
			subPositions = append(subPositions, pos)
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilStartExpedition:
			startNormalCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			w := protocol.NewWriter().WriteInt32(1).WriteInt32(141).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
		case protocol.ActionIDDevilStartExpeditionSingle:
			fastSingleCalls.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			w := protocol.NewWriter().WriteInt32(7).WriteInt32(145).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
		case protocol.ActionIDDevilEnterTown:
			w := protocol.NewWriter().WriteUint8(protocol.DevilResultSuccess).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetPlayers:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, protocol.NewWriter().WriteUint16(0).Bytes()))
		case protocol.ActionIDDevilGetMissionDataM1:
			d := protocol.DevilMissionM1Data{
				Result:     protocol.DevilResultSuccess,
				TeamIDs:    []int32{1},
				KillNum:    m1Fights.Load(),
				MaxKillNum: 1,
			}
			if d.KillNum >= 1 {
				d.Boxes = []protocol.DevilBox{{BoxID: 1, PlayerID: 0}}
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionM1ResultPacket(d))
		case protocol.ActionIDDevilFightMonsterM1:
			m1Fights.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilGetMissionDataM2:
			area := int32(1)
			var boxes []protocol.DevilBox
			if m2Doors.Load() >= 1 {
				area = 4
				boxes = []protocol.DevilBox{{BoxID: 1, PlayerID: 0}}
			}
			d := protocol.DevilMissionM2Data{
				Result:  protocol.DevilResultSuccess,
				Members: []protocol.DevilMember{{PlayerID: 1, IsLeader: 1, MissionID: 2, AreaID: area}},
				Areas: []protocol.DevilAreaM2{{
					AreaID: 1,
					Doors: []protocol.DevilDoorM2{
						{DoorID: 101, IsReal: 0},
						{DoorID: 102, IsReal: 1},
					},
				}},
				Boxes: boxes,
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionM2ResultPacket(d))
		case protocol.ActionIDDevilEnterDoorM2:
			doorID := int32(binary.BigEndian.Uint32(pkt.Payload[:4]))
			if doorID != 102 {
				t.Errorf("M2 应优先选择 is_real=1 的门 102, got %d", doorID)
			}
			m2Doors.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilGetMissionDataM3:
			d := protocol.DevilMissionM3Data{
				Result:       protocol.DevilResultSuccess,
				TeamIDs:      []int32{1, 2},
				Inscriptions: []protocol.DevilInscriptionM3{{TeamID: 2, IsHide: 0}},
			}
			if m3Fights.Load() >= 1 {
				d.Boxes = []protocol.DevilBox{{BoxID: 1, PlayerID: 0}}
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionM3ResultPacket(d))
		case protocol.ActionIDDevilFightMonsterM3:
			teamID := int32(binary.BigEndian.Uint32(pkt.Payload[:4]))
			if teamID != 2 {
				t.Errorf("M3 应优先按符文序列挑战队伍 2, got %d", teamID)
			}
			m3Fights.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilEnterNextMission:
			nt := pkt.Payload[0]
			mu.Lock()
			nextTypes = append(nextTypes, nt)
			step := len(nextTypes)
			mu.Unlock()
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			var mid, tid int32
			switch step {
			case 1:
				mid, tid = 2, 142
			case 2:
				mid, tid = 3, 143
			default:
				mid, tid = 6, 144
			}
			w := protocol.NewWriter().WriteInt32(mid).WriteInt32(tid).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
		case protocol.ActionIDDevilGetMissionDataM6:
			week := int32(0)
			if m6Fights.Load() >= 1 {
				week = 20
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionYinYang, protocol.DevilResultSuccess,
				[]int32{1}, []protocol.DevilRefine{{Got: week, Week: week, WeekMax: 20}}))
		case protocol.ActionIDDevilFightMonsterM6:
			m6Fights.Add(1)
			panelRefreshed.Store(true)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case protocol.ActionIDDevilGetMissionDataM7:
			week := int32(5)
			if m7Fights.Load() >= 1 {
				week = 20
			}
			_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
				protocol.DevilMissionHermit, protocol.DevilResultSuccess,
				[]int32{1}, []protocol.DevilRefine{{Got: week, Week: week, WeekMax: 20}}))
		case protocol.ActionIDDevilFightMonsterM7:
			m7Fights.Add(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		case 0x01AD0036: // get_clue (429/54) - 严禁调用（可能耗元宝）
			t.Errorf("严禁调用可能消耗元宝的 get_clue (429/54)")
		case protocol.ActionIDDevilMoveTo:
			// 无回包
		case protocol.ActionIDDevilGetBoxM1, protocol.ActionIDDevilGetBoxM2, protocol.ActionIDDevilGetBoxM3,
			protocol.ActionIDDevilQuit, protocol.ActionIDDevilRejectBuyBox,
			protocol.ActionIDDevilCloseMatchPanel, protocol.ActionIDDevilGetSkipWarInfo,
			protocol.ActionIDDevilGetDeployInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	// 道缘 >= 400 允许启动普通替身通道
	sess.UpdatePlayerState(func(ps *client.PlayerState) { ps.DaoYuan = 1200 })

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition normal fallback: %v", err)
	}
	if createCalls.Load() != 1 || startNormalCalls.Load() != 1 {
		t.Fatalf("应走一次普通建房出征: create=%d start=%d", createCalls.Load(), startNormalCalls.Load())
	}
	if len(subPositions) != 2 || subPositions[0] != 2 || subPositions[1] != 3 {
		t.Fatalf("应依次召唤 pos=2,3 替身, got %v", subPositions)
	}
	if m1Fights.Load() != 1 || m2Doors.Load() != 1 || m3Fights.Load() != 1 || m6Fights.Load() != 1 {
		t.Fatalf("普通链路各关执行不全: m1=%d m2=%d m3=%d m6=%d",
			m1Fights.Load(), m2Doors.Load(), m3Fights.Load(), m6Fights.Load())
	}
	if len(nextTypes) != 3 || nextTypes[0] != protocol.DevilMissionNext ||
		nextTypes[1] != protocol.DevilMissionNext || nextTypes[2] != protocol.DevilMissionYinYang {
		t.Fatalf("传送门参数不符: %v", nextTypes)
	}
	if fastSingleCalls.Load() != 1 || m7Fights.Load() != 1 {
		t.Fatalf("第一轮补票后隐仙应无缝切回 429/63 速通通道: fast=%d m7=%d",
			fastSingleCalls.Load(), m7Fights.Load())
	}
}

// TestDevilExpeditionRoutine_AllPostFightRefreshFailStillCompletes9Fights 验证即使
// 全部 9 场战后刷新都失败/丢包，只要战斗本身持续成功，就不会中途退出，保证花了 10 个
// 屠魔令一定打满 9 场；若连续刷新失败的同时战斗也失败，则及时收尾退出。
func TestDevilExpeditionRoutine_AllPostFightRefreshFailStillCompletes9Fights(t *testing.T) {
	var fightCalls, dataCalls atomic.Int32
	sess := newSocialMockSession(t, func(conn net.Conn, pkt *protocol.Packet) {
		switch pkt.ActionID {
		case protocol.ActionIDPlayerGetFunctions:
			_ = protocol.WritePacket(conn, protocol.BuildPlayerFunctionsResultPacket(
				[]int32{protocol.FunctionIDDevilExpedition}))
		case protocol.ActionIDDevilActivityStatus:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilActivityOpen}))
		case protocol.ActionIDDevilMatchPanel:
			panel := devilPanel(0, 20, []protocol.DevilSoul{{RoleID: 486, WeekSoul: 20, WeekMaxSoul: 20}})
			panel.TumoLingNum = 30
			panel.FastTimes = 2
			_ = protocol.WritePacket(conn, protocol.BuildDevilMatchPanelResultPacket(panel))
		case protocol.ActionIDDevilStartExpeditionSingle:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			w := protocol.NewWriter().WriteInt32(6).WriteInt32(144).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(protocol.ActionIDDevilNotifyEnterMission, w.Bytes()))
		case protocol.ActionIDDevilEnterTown:
			w := protocol.NewWriter().WriteUint8(protocol.DevilResultSuccess).WriteInt32(1)
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, w.Bytes()))
		case protocol.ActionIDDevilGetPlayers:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, protocol.NewWriter().WriteUint16(0).Bytes()))
		case protocol.ActionIDDevilGetMissionDataM6:
			n := dataCalls.Add(1)
			if n == 1 {
				// 首次入场查询正常返回双队伍
				_ = protocol.WritePacket(conn, protocol.BuildDevilMissionDataResultPacket(
					protocol.DevilMissionYinYang, protocol.DevilResultSuccess,
					[]int32{1, 2},
					[]protocol.DevilRefine{{Got: 0, CurrentBout: 0, NeedBout: 2, Week: 0, WeekMax: 20}}))
				return
			}
			// 之后全部 9 场战后刷新均返回残包模拟持续丢包/解析失败
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, nil))
		case protocol.ActionIDDevilFightMonsterM6:
			c := fightCalls.Add(1)
			if c <= 9 {
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
			} else {
				// 第 10 次战斗失败（此时已连续刷新失败 >= 2 且战斗也失败，应立刻收尾不再切队重试）
				_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultFailed}))
			}
		case protocol.ActionIDDevilMoveTo:
			// 无回包
		case protocol.ActionIDDevilQuit, protocol.ActionIDDevilRejectBuyBox,
			protocol.ActionIDDevilCloseMatchPanel, protocol.ActionIDDevilGetSkipWarInfo,
			protocol.ActionIDDevilGetDeployInfo:
			_ = protocol.WritePacket(conn, protocol.NewPacket(pkt.ActionID, []byte{protocol.DevilResultSuccess}))
		}
	})
	defer sess.Close()

	if err := NewDevilExpeditionRoutine().Execute(context.Background(), sess, nil); err != nil {
		t.Fatalf("devil expedition: %v", err)
	}
	// 应打满 9 场成功 + 第 10 场失败后在连续刷新失败状态下直接收尾（共 10 次战斗请求，不因前 3 次刷新失败提前退出）。
	if fightCalls.Load() != 10 {
		t.Fatalf("全部战后刷新失败时应打满 9 场并在第 10 场失败时立刻退出, got fightCalls=%d", fightCalls.Load())
	}
}
