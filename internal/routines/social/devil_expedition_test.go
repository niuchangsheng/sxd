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
