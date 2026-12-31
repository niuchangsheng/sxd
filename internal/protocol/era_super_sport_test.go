package protocol

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func writeEraStr(buf *bytes.Buffer, s string) {
	_ = binary.Write(buf, binary.BigEndian, uint16(len(s)))
	buf.WriteString(s)
}

func TestEraSuperSportPacketsAndParsers(t *testing.T) {
	if p := BuildEraSuperSportIsOpenPacket(); p.ActionID != ActionIDEraSuperSportIsOpen || len(p.Payload) != 0 {
		t.Fatalf("unexpected is_func_open pkt: %+v", p)
	}
	if p := BuildEraSuperSportFreshOppPacket(); p.ActionID != ActionIDEraSuperSportFreshOpp || len(p.Payload) != 0 {
		t.Fatalf("unexpected fresh_opp pkt: %+v", p)
	}
	if p := BuildEraSuperSportExitPanelPacket(); p.ActionID != ActionIDEraSuperSportExitPanel || len(p.Payload) != 0 {
		t.Fatalf("unexpected exit_panel pkt: %+v", p)
	}
	if p := BuildEraSuperSportFightPacket(2); p.ActionID != ActionIDEraSuperSportFight || len(p.Payload) != 4 || binary.BigEndian.Uint32(p.Payload) != 2 {
		t.Fatalf("unexpected fight pkt: %+v", p)
	}
	if p := BuildEraSuperSportLikeTop3Packet(3); p.ActionID != ActionIDEraSuperSportLikeTop3 || len(p.Payload) != 4 || binary.BigEndian.Uint32(p.Payload) != 3 {
		t.Fatalf("unexpected like_top3 pkt: %+v", p)
	}

	// Open status
	var openBuf bytes.Buffer
	_ = binary.Write(&openBuf, binary.BigEndian, int32(1))
	_ = binary.Write(&openBuf, binary.BigEndian, int32(0))
	_ = binary.Write(&openBuf, binary.BigEndian, int32(1))
	st, err := ParseEraSuperSportOpenStatus(openBuf.Bytes())
	if err != nil || st.OpenFlag != 1 || st.IsShow != 0 || st.IsFight != 1 {
		t.Fatalf("unexpected open status: %+v err=%v", st, err)
	}

	// Main panel with 1 opp + 1 report + all 5 tail ints
	var mp bytes.Buffer
	for _, v := range []int32{4, 3, 1735912800, 1739000000, 2, 120, 410, 1001, 5} {
		_ = binary.Write(&mp, binary.BigEndian, v)
	}
	_ = binary.Write(&mp, binary.BigEndian, uint16(1))
	_ = binary.Write(&mp, binary.BigEndian, int32(2))
	_ = binary.Write(&mp, binary.BigEndian, int32(380))
	_ = binary.Write(&mp, binary.BigEndian, int32(9988))
	writeEraStr(&mp, "s5")
	writeEraStr(&mp, "剑仙测试")
	_ = binary.Write(&mp, binary.BigEndian, int32(1002))
	_ = binary.Write(&mp, binary.BigEndian, int32(0))
	_ = binary.Write(&mp, binary.BigEndian, int32(85))
	_ = binary.Write(&mp, binary.BigEndian, uint16(2))
	_ = binary.Write(&mp, binary.BigEndian, int32(337))
	_ = binary.Write(&mp, binary.BigEndian, int32(552))

	_ = binary.Write(&mp, binary.BigEndian, uint16(1))
	_ = binary.Write(&mp, binary.BigEndian, int32(777))
	_ = binary.Write(&mp, binary.BigEndian, int32(100))
	writeEraStr(&mp, "s1")
	writeEraStr(&mp, "攻方")
	_ = binary.Write(&mp, binary.BigEndian, int32(410))
	_ = binary.Write(&mp, binary.BigEndian, int32(380))
	_ = binary.Write(&mp, binary.BigEndian, int32(9988))
	writeEraStr(&mp, "s5")
	writeEraStr(&mp, "剑仙测试")
	_ = binary.Write(&mp, binary.BigEndian, int32(380))
	_ = binary.Write(&mp, binary.BigEndian, int32(410))
	_ = binary.Write(&mp, binary.BigEndian, int32(1))
	_ = binary.Write(&mp, binary.BigEndian, int32(1735610000))
	writeEraStr(&mp, "node1")
	writeEraStr(&mp, "v1")

	for _, v := range []int32{4, 6, 5, 1, 1} {
		_ = binary.Write(&mp, binary.BigEndian, v)
	}

	panel, err := ParseEraSuperSportMainPanel(mp.Bytes())
	if err != nil {
		t.Fatalf("ParseEraSuperSportMainPanel failed: %v", err)
	}
	if panel.Season != 4 || panel.NowRound != 3 || panel.SelfEraLevel != 120 || panel.SelfRank != 410 {
		t.Fatalf("panel header mismatch: %+v", panel)
	}
	if len(panel.Opps) != 1 || panel.Opps[0].OppID != 2 || panel.Opps[0].Nickname != "剑仙测试" || len(panel.Opps[0].DeployRoles) != 2 {
		t.Fatalf("panel opp mismatch: %+v", panel.Opps)
	}
	if panel.FightReportCount != 1 || panel.AttackNum != 4 || panel.RestFightNum != 6 || panel.RestBuyFightNum != 5 || panel.FreshOppNum != 1 || panel.LeftFreeRefreshNum() != 1 || !panel.IsFightTS {
		t.Fatalf("panel tail mismatch: %+v", panel)
	}

	// Show panel
	var sp bytes.Buffer
	for _, v := range []int32{4, 3, 2, 120, 410, 1001, 5} {
		_ = binary.Write(&sp, binary.BigEndian, v)
	}
	_ = binary.Write(&sp, binary.BigEndian, uint16(2))
	for _, tp := range []struct {
		rank, pid, lv, likes, liked int32
		name                        string
	}{
		{1, 501, 200, 35, 1, "榜一"},
		{2, 502, 195, 20, 0, "榜二"},
	} {
		_ = binary.Write(&sp, binary.BigEndian, tp.rank)
		_ = binary.Write(&sp, binary.BigEndian, tp.pid)
		writeEraStr(&sp, "s1")
		writeEraStr(&sp, tp.name)
		_ = binary.Write(&sp, binary.BigEndian, int32(1001))
		_ = binary.Write(&sp, binary.BigEndian, int32(0))
		_ = binary.Write(&sp, binary.BigEndian, tp.lv)
		_ = binary.Write(&sp, binary.BigEndian, uint16(0))
		_ = binary.Write(&sp, binary.BigEndian, tp.likes)
		_ = binary.Write(&sp, binary.BigEndian, tp.liked)
	}
	_ = binary.Write(&sp, binary.BigEndian, uint16(0))
	show, err := ParseEraSuperSportShowPanel(sp.Bytes())
	if err != nil {
		t.Fatalf("ParseEraSuperSportShowPanel failed: %v", err)
	}
	if len(show.TopPlayers) != 2 || !show.TopPlayers[0].IsLiked || show.TopPlayers[1].IsLiked || show.TopPlayers[1].Nickname != "榜二" {
		t.Fatalf("show top players mismatch: %+v", show.TopPlayers)
	}

	// Fight result
	var fp bytes.Buffer
	fp.WriteByte(EraSuperSportSuccess)
	fp.Write([]byte{0x00, 0x01, 0x02, 0x03})
	_ = binary.Write(&fp, binary.BigEndian, int32(1))
	_ = binary.Write(&fp, binary.BigEndian, int32(380))
	fres, err := ParseEraSuperSportFightResult(fp.Bytes())
	if err != nil || fres.Result != EraSuperSportSuccess || !fres.HasOutcome || !fres.IsWin || fres.NewRank != 380 {
		t.Fatalf("fight result mismatch: %+v err=%v", fres, err)
	}

	// Like result
	var lp bytes.Buffer
	lp.WriteByte(EraSuperSportSuccess)
	_ = binary.Write(&lp, binary.BigEndian, uint16(1))
	_ = binary.Write(&lp, binary.BigEndian, int32(9001))
	_ = binary.Write(&lp, binary.BigEndian, int32(8))
	lres, err := ParseEraSuperSportLikeResult(lp.Bytes())
	if err != nil || lres.Result != EraSuperSportSuccess || len(lres.Awards) != 1 || lres.Awards[0].ItemNum != 8 {
		t.Fatalf("like result mismatch: %+v err=%v", lres, err)
	}
}
