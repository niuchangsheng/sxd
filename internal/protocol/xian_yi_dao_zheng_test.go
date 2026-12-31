package protocol

import (
	"encoding/hex"
	"testing"
)

func TestXianYiDaoZhengProtocolsAndData(t *testing.T) {
	// Static data integrity
	if len(XianYiChampions) != 153 || len(XianYiBonds) != 12 || len(XianYiEquips) != 56 || len(XianYiEnvs) != 22 || len(XianYiStrategies) != 95 || len(XianYiSkillBookNodes) != 54 {
		t.Fatalf("unexpected data table sizes: champs=%d bonds=%d equips=%d envs=%d strats=%d nodes=%d",
			len(XianYiChampions), len(XianYiBonds), len(XianYiEquips), len(XianYiEnvs), len(XianYiStrategies), len(XianYiSkillBookNodes))
	}
	if eq, ok := XianYiFindCraftResult(11088, 11088); !ok || eq.ID != 11093 {
		t.Fatalf("expected 11088+11088 -> 11093 南明离火剑, got %+v ok=%v", eq, ok)
	}
	if eq, ok := XianYiFindCraftResult(11123, 11124); !ok || eq.ID != 11298 {
		t.Fatalf("expected 11123+11124 -> 11298 神仙冠冕, got %+v ok=%v", eq, ok)
	}

	// Mod 893: skill_book_panel
	w := NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(1)
	w.WriteUint16(2)
	w.WriteInt32(1)
	w.WriteInt32(2)
	w.WriteInt32(40)
	w.WriteInt32(60)
	sb, err := ParseDaoZhengSkillBookPanel(w.Bytes())
	if err != nil || !sb.ActiveNodes[1] || !sb.ActiveNodes[2] || sb.CommonItemNum != 40 || sb.SeasonItemNum != 60 {
		t.Fatalf("ParseDaoZhengSkillBookPanel failed: %+v err=%v", sb, err)
	}

	// Mod 893: challenge_panel
	w = NewWriter()
	w.WriteInt32(1799000000)
	w.WriteUint16(1)
	w.WriteInt32(1)
	w.WriteInt32(1)
	w.WriteUint16(1)
	w.WriteInt32(1)
	w.WriteInt32(10)
	w.WriteInt32(0)
	cp, err := ParseDaoZhengChallengePanel(w.Bytes())
	if err != nil || len(cp.Missions) != 1 || cp.Missions[0].MissionID != 1 || cp.Missions[0].IsGet {
		t.Fatalf("ParseDaoZhengChallengePanel failed: %+v err=%v", cp, err)
	}

	// Mod 893: collection_panel
	w = NewWriter()
	w.WriteUint16(1)
	w.WriteInt32(7)
	w.WriteUint16(2)
	w.WriteInt32(1)
	w.WriteInt32(3)
	w.WriteInt32(1)
	ci, err := ParseDaoZhengCollectionInfo(w.Bytes())
	if err != nil || !ci.StrategyIDs[7] || !ci.EnvIDs[3] || !ci.IsRedDot {
		t.Fatalf("ParseDaoZhengCollectionInfo failed: %+v err=%v", ci, err)
	}

	// Mod 892: main_panel_info (all 33 fields)
	w = NewWriter()
	w.WriteUint8(XianYiStatusPrepare)
	w.WriteInt32(15) // max_diff
	w.WriteInt32(15) // new_diff
	w.WriteInt8(2)   // stage
	w.WriteInt8(6)   // round
	w.WriteUint16(0) // round_info
	w.WriteInt32(88) // hp
	w.WriteInt32(100)
	w.WriteInt32(52) // coin
	w.WriteInt8(7)   // game_level
	w.WriteInt32(16) // game_exp
	w.WriteInt8(7)   // pop_max
	w.WriteInt8(5)   // win_streak
	w.WriteInt32(3)  // env_id
	w.WriteUint16(1)
	w.WriteInt32(1) // strategy_ids[0].id
	w.WriteInt32(0) // strategy_ids[0].extra
	w.WriteUint16(1)
	w.WriteInt32(101)   // player_yi_zi_id
	w.WriteInt32(11141) // yi_zi_id
	w.WriteInt8(2)      // star
	w.WriteInt8(XianYiZoneFront)
	w.WriteInt8(1)   // pos
	w.WriteUint16(1) // equips
	w.WriteInt32(501)
	w.WriteInt32(11093)
	w.WriteInt32(1)
	w.WriteInt32(0)  // exp
	w.WriteInt8(0)   // r398-01 extra byte
	w.WriteInt32(0)  // r398-01 extra int
	w.WriteUint16(1) // bag
	w.WriteInt32(502)
	w.WriteInt32(11088)
	w.WriteUint16(1) // chests
	w.WriteInt32(901)
	w.WriteInt32(11295)
	w.WriteInt32(1)
	w.WriteUint16(1)
	w.WriteInt32(11088)
	w.WriteInt32(1)
	w.WriteInt32(0)
	w.WriteUint16(0) // strategy_choices
	w.WriteUint16(0) // monster_preview
	w.WriteInt32(3)  // dismantle
	w.WriteInt32(1)  // reforge
	w.WriteInt32(0)  // last_hp_delta
	w.WriteInt32(0)  // last_remain_monster
	w.WriteUint16(0) // round_start_strategy_awards
	w.WriteUint16(0) // ci_zhuis
	w.WriteInt32(120)
	w.WriteInt8(9)   // bench_usable_num
	w.WriteUint16(0) // special_pattern
	w.WriteInt32(4)
	w.WriteInt32(2)
	w.WriteInt8(1)
	w.WriteInt32(15)
	mp, err := ParseXianYiMainPanel(w.Bytes())
	if err != nil {
		t.Fatalf("ParseXianYiMainPanel err: %v", err)
	}
	if mp.GameStatus != XianYiStatusPrepare || mp.Coin != 52 || mp.HP != 88 || len(mp.Units) != 1 || mp.Units[0].Star != 2 || len(mp.Bag) != 1 || len(mp.Chests) != 1 || mp.JingJie != 15 {
		t.Fatalf("unexpected main panel: %+v", mp)
	}

	// Mod 892: shop_info
	w = NewWriter()
	w.WriteUint8(XianYiSuccess)
	w.WriteUint16(2)
	w.WriteInt8(1)
	w.WriteInt32(11141)
	w.WriteInt8(2)
	w.WriteInt32(0)
	w.WriteInt8(0)
	w.WriteInt8(1)
	sh, err := ParseXianYiShopInfo(w.Bytes())
	if err != nil || sh.Result != XianYiSuccess || len(sh.Slots) != 2 || sh.FreeRefresh != 1 {
		t.Fatalf("ParseXianYiShopInfo failed: %+v err=%v", sh, err)
	}
}


func TestParseXianYiMainPanelLiveR398(t *testing.T) {
	raw, err := hex.DecodeString("0200000001000000010101001e010000000100010000000200010000000300010000000400010000000500010000000600010000000700010000000800010000000900010000000a00020000000100020000000200020000000300020000000400020000000500020000000600020000000700020000000800020000000900020000000a00030000000100030000000200030000000300030000000400030000000500030000000600030000000700030000000800030000000900030000000a00000000640000006400000008010000000001000000000700000004000053ef00002b890100020000000000000000000000000053ee00002b850100010000000000000000000000000053f100002be10100040000000000000000000000000053f000002b95010003000000000000000000000000020000489800002b510000489900002b5100020000000000002b39000000010000000000000000000000002b380000000100000000000000000005000078d1000000010000000100000000000078d1000000010000000100000000000078d1000000010000000100000000000078d1000000010000000100000000000078d100000001000000010000000000000003000000010000000000000000000100002b3c000000050000000000080900000000000000000000010000000100000064")
	if err != nil {
		t.Fatal(err)
	}
	mp, err := ParseXianYiMainPanel(raw)
	if err != nil {
		t.Fatalf("ParseXianYiMainPanel live r398 failed: %v", err)
	}
	if mp.GameStatus != XianYiStatusPrepare || mp.HP != 100 || mp.Coin != 8 || mp.EnvID != 7 || len(mp.Units) != 4 || len(mp.Bag) != 2 || len(mp.Chests) != 2 || mp.JingJie != 1 {
		t.Fatalf("unexpected live r398 main panel: %+v", mp)
	}
}

func TestParseXianYiDifficultyInfoTotalStar(t *testing.T) {
	cases := []struct {
		star    int32
		wantMax int32
	}{
		{0, 1},
		{2, 1},
		{3, 2},
		{6, 3},
		{9, 4},
	}
	for _, tc := range cases {
		w := NewWriter()
		w.WriteInt32(tc.star)
		diffs, err := ParseXianYiDifficultyInfo(w.Bytes())
		if err != nil || len(diffs) != int(tc.wantMax) || diffs[len(diffs)-1] != tc.wantMax {
			t.Fatalf("star=%d: got diffs=%v err=%v, want 1..%d", tc.star, diffs, err, tc.wantMax)
		}
	}
}
