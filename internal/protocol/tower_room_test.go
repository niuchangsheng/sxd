package protocol_test

import (
	"encoding/binary"
	"encoding/hex"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

// 抓包样本 (2026-11-10, qq s0): 341/4 创建房间请求载荷 = 前一个动作 0x01550001。
func TestBuildTowerRoomCreatePacket(t *testing.T) {
	pkt := protocol.BuildTowerRoomCreatePacket(protocol.ActionIDTowerRoomOpen)
	if pkt.ActionID != protocol.ActionIDTowerRoomCreate {
		t.Fatalf("ActionID = 0x%08X, 期望 0x%08X", pkt.ActionID, protocol.ActionIDTowerRoomCreate)
	}
	if !pkt.HasPrevAct || pkt.EffectivePrevActMode() != protocol.PrevActAutoBusiness {
		t.Fatal("HasPrevAct/PrevActAutoBusiness 应置位")
	}
	want := "01550001"
	if got := hex.EncodeToString(pkt.Payload); got != want {
		t.Fatalf("Payload = %s, 期望 %s", got, want)
	}
}

// 抓包样本: 341/12 进入伏魔塔请求载荷 = 0x01550004 (创建房间动作)。
func TestBuildTowerRoomUnsealPacket(t *testing.T) {
	pkt := protocol.BuildTowerRoomUnsealPacket(protocol.ActionIDTowerRoomCreate)
	if pkt.ActionID != protocol.ActionIDTowerRoomEnterTower {
		t.Fatalf("ActionID = 0x%08X, 期望 0x%08X", pkt.ActionID, protocol.ActionIDTowerRoomEnterTower)
	}
	if got := hex.EncodeToString(pkt.Payload); got != "01550004" {
		t.Fatalf("Payload = %s, 期望 01550004", got)
	}
}

// 抓包样本: 341/13 开始当前层挑战请求载荷 = 0x0155000C (进入伏魔塔动作)。
func TestBuildTowerRoomNextPacket(t *testing.T) {
	pkt := protocol.BuildTowerRoomNextPacket(protocol.ActionIDTowerRoomUnseal)
	if pkt.ActionID != protocol.ActionIDTowerRoomStartChallenge {
		t.Fatalf("ActionID = 0x%08X, 期望 0x%08X", pkt.ActionID, protocol.ActionIDTowerRoomStartChallenge)
	}
	if got := hex.EncodeToString(pkt.Payload); got != "0155000c" {
		t.Fatalf("Payload = %s, 期望 0155000c", got)
	}
}

func TestBuildTowerRoomAuxiliaryPackets(t *testing.T) {
	if p := protocol.BuildTowerRoomOpenFlagPacket(); p.ActionID != protocol.ActionIDTowerRoomOpenFlag || len(p.Payload) != 0 {
		t.Fatalf("OpenFlag packet = %+v", p)
	}
	if p := protocol.BuildTowerRoomClosePacket(); p.ActionID != protocol.ActionIDTowerRoomClose || len(p.Payload) != 0 {
		t.Fatalf("Close packet = %+v", p)
	}
	if p := protocol.BuildTowerRoomLeaveTeamPacket(); p.ActionID != protocol.ActionIDTowerRoomLeave || len(p.Payload) != 0 {
		t.Fatalf("Leave packet = %+v", p)
	}
	if p := protocol.BuildTowerRoomQuitTeamPacket(); p.ActionID != protocol.ActionIDTowerRoomQuitTeam || len(p.Payload) != 0 {
		t.Fatalf("Quit packet = %+v", p)
	}
	if p := protocol.BuildTowerRoomHelperRolesPacket(); p.ActionID != protocol.ActionIDTowerRoomHelperRoles || len(p.Payload) != 0 {
		t.Fatalf("HelperRoles packet = %+v", p)
	}
	p := protocol.BuildTowerRoomChooseRolePacket(884192)
	if p.ActionID != protocol.ActionIDTowerRoomChooseRole || len(p.Payload) != 4 {
		t.Fatalf("ChooseRole packet = %+v", p)
	}
	if got := int32(binary.BigEndian.Uint32(p.Payload)); got != 884192 {
		t.Fatalf("ChooseRole playerRoleID = %d, want 884192", got)
	}
}

func TestParseTowerRoomOpenFlag(t *testing.T) {
	flag, err := protocol.ParseTowerRoomOpenFlag([]byte{protocol.TowerRoomFlagOpen})
	if err != nil || flag != protocol.TowerRoomFlagOpen {
		t.Fatalf("flag=%d err=%v, want 2", flag, err)
	}
	if _, err := protocol.ParseTowerRoomOpenFlag(nil); err == nil {
		t.Fatal("empty payload should fail")
	}
}

// 实机样本 (2026-12-15, s0-niuchangsheng & s1-niuchangsheng): 341/1 open_panel 解析。
func TestParseTowerRoomPanel_LiveSamples(t *testing.T) {
	// s0 实机样本: score=1000, reward_times=10, box_times=7, 1 open team
	rawS0, _ := hex.DecodeString("04000003e80a07000100001f570012e5b785e5b3b0e381aee4b8b4e6b19fe4bb99000273300006766572796364012c01000e")
	panel, err := protocol.ParseTowerRoomPanel(rawS0)
	if err != nil {
		t.Fatalf("ParseTowerRoomPanel(s0): %v", err)
	}
	if panel.Result != protocol.TowerRoomResultSuccess || panel.Score != 1000 || panel.RewardTimes != 10 || panel.BoxTimes != 7 {
		t.Fatalf("panel = %+v, want result=4 score=1000 reward=10 box=7", panel)
	}
	if len(panel.Teams) != 1 || panel.Teams[0].TeamID != 0x1f57 || panel.Teams[0].LeaderLevel != 300 || panel.Teams[0].MemberCount != 1 {
		t.Fatalf("teams = %+v", panel.Teams)
	}

	// s1 实机样本: score=0, reward_times=0, box_times=0, 0 teams
	rawS1, _ := hex.DecodeString("040000000000000000")
	panelS1, err := protocol.ParseTowerRoomPanel(rawS1)
	if err != nil {
		t.Fatalf("ParseTowerRoomPanel(s1): %v", err)
	}
	if panelS1.Result != protocol.TowerRoomResultSuccess || panelS1.Score != 0 || panelS1.RewardTimes != 0 || panelS1.BoxTimes != 0 || len(panelS1.Teams) != 0 {
		t.Fatalf("panelS1 = %+v", panelS1)
	}

	// 错误码短回包
	panelErr, err := protocol.ParseTowerRoomPanel([]byte{protocol.TowerRoomResultFailed})
	if err != nil || panelErr.Result != protocol.TowerRoomResultFailed {
		t.Fatalf("panelErr = %+v err=%v", panelErr, err)
	}
}

func TestParseTowerRoomCreateResult(t *testing.T) {
	// 最小 5 字节兼容测试
	payload := []byte{0x04, 0x00, 0x00, 0x07, 0xd1}
	res, err := protocol.ParseTowerRoomCreateResult(payload)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if res.Result != protocol.TowerRoomResultSuccess || res.RoomID != 2001 || res.HasMemberSnapshot {
		t.Fatalf("res = %+v", res)
	}

	// s0 实机样本: partner=0x0326 (806 圣宇文拓)
	rawS0, _ := hex.DecodeString("0400001f72010001010001a0ec0006e98181e4b880000273300006766572796364012c00cc0326000000000400")
	resS0, err := protocol.ParseTowerRoomCreateResult(rawS0)
	if err != nil {
		t.Fatalf("ParseTowerRoomCreateResult(s0): %v", err)
	}
	if resS0.Result != 4 || resS0.RoomID != 0x1f72 || !resS0.HasMemberSnapshot || resS0.PartnerRoleID != 0x0326 {
		t.Fatalf("resS0 = %+v", resS0)
	}

	// s1 实机样本: partner=0 (未选择助战伙伴)
	rawS1, _ := hex.DecodeString("04000002a9010001010005adc4000ce69bb9e6a48de5a78b2e733100037330340006766572796364008e00640000000000000000")
	resS1, err := protocol.ParseTowerRoomCreateResult(rawS1)
	if err != nil {
		t.Fatalf("ParseTowerRoomCreateResult(s1): %v", err)
	}
	if resS1.Result != 4 || resS1.RoomID != 0x02a9 || !resS1.HasMemberSnapshot || resS1.PartnerRoleID != 0 {
		t.Fatalf("resS1 = %+v", resS1)
	}
}

func TestParseTowerRoomCreateResult_Truncated(t *testing.T) {
	if _, err := protocol.ParseTowerRoomCreateResult([]byte{0x04, 0x00}); err == nil {
		t.Fatal("期望截断载荷报错")
	}
}

func TestParseTowerRoomHelperRoles_LiveSample(t *testing.T) {
	// s1 实机样本: 3 个助战伙伴 (玲珑 lvl118 DEPLOY, 仙猪八戒 lvl142 REPLACE, 神张麻子 lvl142 REPLACE)
	raw, _ := hex.DecodeString("0003000d7fc30151007614000d7df2004d008e16000d7de0009d008e16")
	roles, err := protocol.ParseTowerRoomHelperRoles(raw)
	if err != nil {
		t.Fatalf("ParseTowerRoomHelperRoles: %v", err)
	}
	if len(roles) != 3 {
		t.Fatalf("len = %d, want 3", len(roles))
	}
	if roles[0].PlayerRoleID != 0x000d7fc3 || roles[0].RoleID != 337 || roles[0].Level != 118 || roles[0].Status != protocol.TowerRoomRoleStatusDeploy {
		t.Fatalf("roles[0] = %+v", roles[0])
	}
	if roles[2].PlayerRoleID != 0x000d7de0 || roles[2].RoleID != 157 || roles[2].Level != 142 || roles[2].Status != protocol.TowerRoomRoleStatusReplace {
		t.Fatalf("roles[2] = %+v", roles[2])
	}
}

func TestParseTowerRoomWarResult(t *testing.T) {
	// 胜利样本: cnt=1, b0=3, winner=8042 (0x1f6a), next_floor=2
	winPayload := []byte{0x00, 0x01, 0x03, 0x00, 0x00, 0x1f, 0x6a, 0x00, 0x02}
	win, err := protocol.ParseTowerRoomWarResult(winPayload)
	if err != nil {
		t.Fatalf("ParseTowerRoomWarResult(win): %v", err)
	}
	if win.BattleCount != 1 || win.WinnerID != 8042 || win.NextFloor != 2 {
		t.Fatalf("win = %+v", win)
	}

	// 战败样本: cnt=1, b0=3, winner=-1 (0xffffffff), next_floor=1
	lossPayload := []byte{0x00, 0x01, 0x03, 0xff, 0xff, 0xff, 0xff, 0x00, 0x01}
	loss, err := protocol.ParseTowerRoomWarResult(lossPayload)
	if err != nil {
		t.Fatalf("ParseTowerRoomWarResult(loss): %v", err)
	}
	if loss.WinnerID != -1 || loss.NextFloor != 1 {
		t.Fatalf("loss = %+v", loss)
	}

	// 第 10 层通关样本: next_floor=0
	clearPayload := []byte{0x00, 0x01, 0x03, 0x00, 0x00, 0x1f, 0x6a, 0x00, 0x00}
	cl, err := protocol.ParseTowerRoomWarResult(clearPayload)
	if err != nil || cl.NextFloor != 0 || cl.WinnerID != 8042 {
		t.Fatalf("clear = %+v err=%v", cl, err)
	}

	if _, err := protocol.ParseTowerRoomWarResult([]byte{0x00, 0x01}); err == nil {
		t.Fatal("short payload should fail")
	}
}
