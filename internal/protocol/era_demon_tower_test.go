package protocol_test

import (
	"encoding/binary"
	"encoding/hex"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

func TestBuildEraDemonTowerPackets(t *testing.T) {
	if p := protocol.BuildEraDemonTowerBaseInfoPacket(); p.ActionID != protocol.ActionIDEraDemonTowerBaseInfo || len(p.Payload) != 0 {
		t.Fatalf("base_info = %+v", p)
	}
	if p := protocol.BuildEraDemonTowerPanelPacket(); p.ActionID != protocol.ActionIDEraDemonTowerPanel || len(p.Payload) != 0 {
		t.Fatalf("panel = %+v", p)
	}
	if p := protocol.BuildEraDemonTowerRankPacket(); p.ActionID != protocol.ActionIDEraDemonTowerRank || len(p.Payload) != 0 {
		t.Fatalf("rank = %+v", p)
	}
	pm := protocol.BuildEraDemonTowerMonsterTeamPacket(31)
	if pm.ActionID != protocol.ActionIDEraDemonTowerMonsterTeam || len(pm.Payload) != 4 || int32(binary.BigEndian.Uint32(pm.Payload)) != 31 {
		t.Fatalf("monster_team = %+v", pm)
	}
	pc := protocol.BuildEraDemonTowerChallengePacket(31)
	if pc.ActionID != protocol.ActionIDEraDemonTowerChallenge || len(pc.Payload) != 4 || int32(binary.BigEndian.Uint32(pc.Payload)) != 31 {
		t.Fatalf("challenge = %+v", pc)
	}
}

// 实机样本 (2026-12-15, qq s0-tongchen): 886/0 panel_info (Step 2, 10 层 21..30, tickets=20)。
func TestParseEraDemonTowerPanel_LiveSampleQQ(t *testing.T) {
	raw, err := hex.DecodeString("000000000000000002001bb944000000020000000a00000020000000000000004c0004000000050000000a00000032000000100000000a0000003200000003000000140000006b00000004000000140000001c000a00000018000000020000001a0000000200000016000000030000001c000000050000001d000000040000001b0000000300000017000000030000001e0000000200000019000000020000001500000006000000000000001400000af30000000000000004000000c80000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	p, err := protocol.ParseEraDemonTowerPanelResult(raw)
	if err != nil {
		t.Fatalf("ParseEraDemonTowerPanelResult: %v", err)
	}
	if p.Result != 0 || p.Season != 2 || p.NowStep != 2 || p.NowFinishLayer != 10 || p.NowTotalRound != 32 || p.Rank != 76 {
		t.Fatalf("panel header = %+v", p)
	}
	if len(p.StepList) != 4 || len(p.LayerList) != 10 {
		t.Fatalf("steps=%d layers=%d, want 4/10", len(p.StepList), len(p.LayerList))
	}
	if p.NowTicketNum != 20 || p.RaceStep != 2803 || p.Extra != [4]int32{4, 200, 0, 1} {
		t.Fatalf("panel tail: ticket=%d race=%d extra=%v", p.NowTicketNum, p.RaceStep, p.Extra)
	}
	if got := p.NextUnclearedLayerID(); got != 31 {
		t.Fatalf("NextUnclearedLayerID() = %d, want 31", got)
	}
}

func TestEraDemonTowerPanel_NextUnclearedLayerID_EmptyLayers(t *testing.T) {
	if got := (&protocol.EraDemonTowerPanel{NowStep: 1}).NextUnclearedLayerID(); got != 1 {
		t.Fatalf("step 1 empty = %d, want 1", got)
	}
	if got := (&protocol.EraDemonTowerPanel{NowStep: 2}).NextUnclearedLayerID(); got != 21 {
		t.Fatalf("step 2 empty = %d, want 21", got)
	}
	if got := (&protocol.EraDemonTowerPanel{NowStep: 3}).NextUnclearedLayerID(); got != 41 {
		t.Fatalf("step 3 empty = %d, want 41", got)
	}
}

func TestParseEraDemonTowerChallengeResult(t *testing.T) {
	// 实机胜利样本头: result=0, cnt=1, b0=3, winner=234797 (0x0003952d)
	winHex, _ := hex.DecodeString("000001030003952d0002")
	win, err := protocol.ParseEraDemonTowerChallengeResult(winHex)
	if err != nil || !win.Won() || !win.HasWarReport || win.WinnerID != 234797 {
		t.Fatalf("win = %+v err=%v", win, err)
	}

	// 战报败北样本: result=0 但 winner=-1
	lossHex, _ := hex.DecodeString("00000103ffffffff0002")
	loss, err := protocol.ParseEraDemonTowerChallengeResult(lossHex)
	if err != nil || loss.Won() || loss.WinnerID != -1 {
		t.Fatalf("loss = %+v err=%v", loss, err)
	}

	// LAYER_ERROR(5) 实机样本: 0500000000
	layerErrHex, _ := hex.DecodeString("0500000000")
	le, err := protocol.ParseEraDemonTowerChallengeResult(layerErrHex)
	if err != nil || le.Result != protocol.EraDemonTowerResultLayerError || le.Won() {
		t.Fatalf("layerErr = %+v err=%v", le, err)
	}
}

func TestParseEraDemonTowerMonsterTeamAndBaseInfo(t *testing.T) {
	if open, err := protocol.ParseEraDemonTowerBaseInfoResult([]byte{1}); err != nil || !open {
		t.Fatalf("base_info(1) open=%v err=%v", open, err)
	}
	if open, err := protocol.ParseEraDemonTowerBaseInfoResult([]byte{0}); err != nil || open {
		t.Fatalf("base_info(0) open=%v err=%v", open, err)
	}
	// 实机样本: layer=31 -> result=0, team_id=42 (0x2a)
	mtOK, _ := hex.DecodeString("000000002a0000")
	if res, tid, err := protocol.ParseEraDemonTowerMonsterTeamResult(mtOK); err != nil || res != 0 || tid != 42 {
		t.Fatalf("monster_team ok: res=%d tid=%d err=%v", res, tid, err)
	}
	// 实机样本: layer=41 -> result=5
	mtErr, _ := hex.DecodeString("05000000000000")
	if res, tid, err := protocol.ParseEraDemonTowerMonsterTeamResult(mtErr); err != nil || res != protocol.EraDemonTowerResultLayerError || tid != 0 {
		t.Fatalf("monster_team err: res=%d tid=%d err=%v", res, tid, err)
	}
}
