package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const (
	// 1. 神仙联赛 (Mod_ImmortalLeague_Base, Module 716 = 0x02CC, 主服)
	ActionIDImmortalLeaguePanel       uint32 = 0x02CC0000 // 716/0 main_panel
	ActionIDImmortalLeagueApply       uint32 = 0x02CC0002 // 716/2 apply
	ActionIDImmortalLeagueDailyReward uint32 = 0x02CC0005 // 716/5 get_daily_reward
	ImmortalLeagueSuccess             uint8  = 0

	// 2. 纪元联赛 (Mod_EraImmortalLeague_Base, Module 888 = 0x0378, 主服)
	ActionIDEraImmortalLeaguePanel       uint32 = 0x03780000 // 888/0 main_panel
	ActionIDEraImmortalLeagueApply       uint32 = 0x03780002 // 888/2 apply
	ActionIDEraImmortalLeagueDailyReward uint32 = 0x03780005 // 888/5 get_daily_reward
	EraImmortalLeagueSuccess             uint8  = 0

	// 3. 纪元竞技场 (Mod_EraSuperSport_Base, Module 876 = 0x036C, 主服)
	ActionIDEraSuperSportIsOpen    uint32 = 0x036C0000 // 876/0 is_func_open
	ActionIDEraSuperSportMainPanel uint32 = 0x036C0001 // 876/1 main_panel
	ActionIDEraSuperSportFight     uint32 = 0x036C0002 // 876/2 fight
	ActionIDEraSuperSportShowPanel uint32 = 0x036C0005 // 876/5 show_panel
	ActionIDEraSuperSportLikeTop3  uint32 = 0x036C000A // 876/10 like_top3_player
	EraSuperSportSuccess           uint8  = 0

	// 4. 龙阵挑战 (Mod_DragonChallenge_Base, Module 389 = 0x0185, 主服)
	ActionIDDragonChallengeInfo     uint32 = 0x01850000 // 389/0 get_dragon_challenge_info
	ActionIDDragonChallengePractice uint32 = 0x01850003 // 389/3 practice_mission (一键扫荡)
	DragonChallengeSuccess          uint8  = 0

	// 5. 功法领地 (Mod_Gongfa_Base, Module 657 = 0x0291, 主服)
	ActionIDGongfaMainPanel      uint32 = 0x02910001 // 657/1 main_panel
	ActionIDGongfaFriendList     uint32 = 0x02910005 // 657/5 friend_list
	ActionIDGongfaZanFriend      uint32 = 0x02910007 // 657/7 zan_friend
	ActionIDGongfaMilestoneAward uint32 = 0x02910008 // 657/8 get_milestone_award
	GongfaSuccess                uint8  = 0

	// 6. 天书密卷 (Mod_SecretScroll_Base, Module 596 = 0x0254, 主服)
	ActionIDSecretScrollFa         uint32 = 0x02540003 // 596/3 scroll_fa
	ActionIDSecretScrollLevelAward uint32 = 0x02540007 // 596/7 get_level_award
	SecretScrollSuccess            uint8  = 0

	// 7. 伙伴雇佣 (Mod_StHirePartner_Base, Module 329 = 0x0149, 主服)
	ActionIDStHirePartnerInfo  uint32 = 0x01490000 // 329/0 get_info
	ActionIDStHirePartnerAward uint32 = 0x01490004 // 329/4 get_award
	StHirePartnerSuccess       uint8  = 12

	// 8. 仙弈道争外围领奖 (Mod_XianYiDaoZhengOutside_Base, Module 893 = 0x037D, 主服)
	ActionIDDaoZhengGetStep          uint32 = 0x037D0000 // 893/0 get_step
	ActionIDDaoZhengMainPanel        uint32 = 0x037D0001 // 893/1 main_panel
	ActionIDDaoZhengLevelAward       uint32 = 0x037D0002 // 893/2 get_level_award
	ActionIDDaoZhengJingJieAward     uint32 = 0x037D0003 // 893/3 get_jing_jie_award
	ActionIDDaoZhengWeekAward        uint32 = 0x037D0004 // 893/4 get_week_award
	ActionIDDaoZhengGuidePanel       uint32 = 0x037D0005 // 893/5 guide_panel
	ActionIDDaoZhengGuideMissionAw   uint32 = 0x037D0006 // 893/6 guide_get_mission_award
	ActionIDDaoZhengGuideChapterAw   uint32 = 0x037D0007 // 893/7 guide_get_chapter_award
	ActionIDDaoZhengChallengePanel   uint32 = 0x037D000B // 893/11 challenge_panel
	ActionIDDaoZhengChallengeAward   uint32 = 0x037D000C // 893/12 challenge_get_award
	ActionIDDaoZhengCollectionPanel  uint32 = 0x037D000E // 893/14 collection_award_panel
	ActionIDDaoZhengCollectionAward  uint32 = 0x037D000F // 893/15 collection_get_award
	DaoZhengSuccess                  uint8  = 5
)

func buildEmpty(act uint32) *Packet { return NewPacket(act, []byte{}) }

func buildInt32(act uint32, v int32) *Packet {
	buf := bytes.NewBuffer(make([]byte, 0, 4))
	_ = binary.Write(buf, binary.BigEndian, v)
	return NewPacket(act, buf.Bytes())
}

func readPrefixedString(r *bytes.Reader) (string, error) {
	if r.Len() < 2 {
		return "", fmt.Errorf("protocol/extra_resources: string len truncated")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return "", err
	}
	if r.Len() < int(n) {
		return "", fmt.Errorf("protocol/extra_resources: string body truncated (n=%d rem=%d)", n, r.Len())
	}
	b := make([]byte, n)
	if _, err := r.Read(b); err != nil {
		return "", err
	}
	return string(b), nil
}

// --- 1 & 2. 神仙联赛 (716) / 纪元联赛 (888) ---
func BuildImmortalLeaguePanelPacket() *Packet       { return buildEmpty(ActionIDImmortalLeaguePanel) }
func BuildImmortalLeagueApplyPacket() *Packet       { return buildEmpty(ActionIDImmortalLeagueApply) }
func BuildImmortalLeagueDailyRewardPacket() *Packet { return buildEmpty(ActionIDImmortalLeagueDailyReward) }

func BuildEraImmortalLeaguePanelPacket() *Packet       { return buildEmpty(ActionIDEraImmortalLeaguePanel) }
func BuildEraImmortalLeagueApplyPacket() *Packet       { return buildEmpty(ActionIDEraImmortalLeagueApply) }
func BuildEraImmortalLeagueDailyRewardPacket() *Packet { return buildEmpty(ActionIDEraImmortalLeagueDailyReward) }

// --- 3. 纪元竞技场 (876) ---
func BuildEraSuperSportIsOpenPacket() *Packet         { return buildEmpty(ActionIDEraSuperSportIsOpen) }
func BuildEraSuperSportMainPanelPacket() *Packet      { return buildEmpty(ActionIDEraSuperSportMainPanel) }
func BuildEraSuperSportFightPacket(rank int32) *Packet { return buildInt32(ActionIDEraSuperSportFight, rank) }
func BuildEraSuperSportShowPanelPacket() *Packet      { return buildEmpty(ActionIDEraSuperSportShowPanel) }
func BuildEraSuperSportLikeTop3Packet(rank int32) *Packet {
	return buildInt32(ActionIDEraSuperSportLikeTop3, rank)
}

type EraSuperSportOpenStatus struct {
	OpenFlag int32
	IsShow   int32
	IsFight  int32
}

func ParseEraSuperSportOpenStatus(payload []byte) (*EraSuperSportOpenStatus, error) {
	if len(payload) < 12 {
		return nil, fmt.Errorf("protocol/extra_resources: era_super_sport is_func_open short (%d)", len(payload))
	}
	r := bytes.NewReader(payload)
	out := &EraSuperSportOpenStatus{}
	_ = binary.Read(r, binary.BigEndian, &out.OpenFlag)
	_ = binary.Read(r, binary.BigEndian, &out.IsShow)
	_ = binary.Read(r, binary.BigEndian, &out.IsFight)
	return out, nil
}

type EraSuperSportOpp struct {
	OppID      int32
	Rank       int32
	PlayerID   int32
	ServerName string
	Nickname   string
	RoleID     int32
	SuitID     int32
	EraLevel   int32
}

type EraSuperSportPanel struct {
	Season       int32
	NowRound     int32
	SelfEraLevel int32
	SelfRank     int32
	Opps         []EraSuperSportOpp
	AttackNum    int32
	RestFightNum int32
}

func ParseEraSuperSportMainPanel(payload []byte) (*EraSuperSportPanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 36 {
		return nil, fmt.Errorf("protocol/extra_resources: era_super_sport main_panel short (%d)", len(payload))
	}
	out := &EraSuperSportPanel{}
	var roundEnd, seasonEnd, zoneID, selfRoleID, selfSuitID int32
	_ = binary.Read(r, binary.BigEndian, &out.Season)
	_ = binary.Read(r, binary.BigEndian, &out.NowRound)
	_ = binary.Read(r, binary.BigEndian, &roundEnd)
	_ = binary.Read(r, binary.BigEndian, &seasonEnd)
	_ = binary.Read(r, binary.BigEndian, &zoneID)
	_ = binary.Read(r, binary.BigEndian, &out.SelfEraLevel)
	_ = binary.Read(r, binary.BigEndian, &out.SelfRank)
	_ = binary.Read(r, binary.BigEndian, &selfRoleID)
	_ = binary.Read(r, binary.BigEndian, &selfSuitID)

	// opp_list: [[opp_id(i32), rank(i32), player_id(i32), server_name(str), nickname(str), role_id(i32), suit_id(i32), era_level(i32), [[i32]]]]
	var oppN uint16
	if err := binary.Read(r, binary.BigEndian, &oppN); err != nil {
		return nil, err
	}
	out.Opps = make([]EraSuperSportOpp, 0, oppN)
	for i := 0; i < int(oppN); i++ {
		var o EraSuperSportOpp
		if err := binary.Read(r, binary.BigEndian, &o.OppID); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &o.Rank); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &o.PlayerID); err != nil {
			return nil, err
		}
		var err error
		if o.ServerName, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		if o.Nickname, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &o.RoleID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &o.SuitID)
		_ = binary.Read(r, binary.BigEndian, &o.EraLevel)
		var depN uint16
		if err := binary.Read(r, binary.BigEndian, &depN); err != nil {
			return nil, err
		}
		for j := 0; j < int(depN); j++ {
			var dr int32
			if err := binary.Read(r, binary.BigEndian, &dr); err != nil {
				return nil, err
			}
		}
		out.Opps = append(out.Opps, o)
	}

	// fight_report_list: [[i32, i32, str, str, i32, i32, i32, str, str, i32, i32, i32, i32, str, str]]
	var repN uint16
	if err := binary.Read(r, binary.BigEndian, &repN); err != nil {
		return nil, err
	}
	for i := 0; i < int(repN); i++ {
		var tmp int32
		_ = binary.Read(r, binary.BigEndian, &tmp)
		_ = binary.Read(r, binary.BigEndian, &tmp)
		if _, err := readPrefixedString(r); err != nil {
			return nil, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &tmp)
		_ = binary.Read(r, binary.BigEndian, &tmp)
		_ = binary.Read(r, binary.BigEndian, &tmp)
		if _, err := readPrefixedString(r); err != nil {
			return nil, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &tmp)
		_ = binary.Read(r, binary.BigEndian, &tmp)
		_ = binary.Read(r, binary.BigEndian, &tmp)
		_ = binary.Read(r, binary.BigEndian, &tmp)
		if _, err := readPrefixedString(r); err != nil {
			return nil, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return nil, err
		}
	}

	if r.Len() >= 8 {
		_ = binary.Read(r, binary.BigEndian, &out.AttackNum)
		_ = binary.Read(r, binary.BigEndian, &out.RestFightNum)
	}
	return out, nil
}

// --- 4. 龙阵挑战 (389) ---
type DragonChallengeMission struct {
	ID             int16
	DetailID       int16
	ChallengeTimes int16
	MaxTimes       int16
	WeekKilledNum  int32
	WeekGetNum     int32
	CanPractice    bool
}

type DragonChallengeInfo struct {
	Missions           []DragonChallengeMission
	ChallengeCoinCost  int32
	LeftChallengeTimes int32
	LeftBuyTimes       int32
	LimitBuyTimes      int32
	BuyIngotCost       int32
}

func BuildDragonChallengeInfoPacket() *Packet { return buildEmpty(ActionIDDragonChallengeInfo) }
func BuildDragonChallengePracticePacket(id int32) *Packet {
	return buildInt32(ActionIDDragonChallengePractice, id)
}

func ParseDragonChallengeInfo(payload []byte) (*DragonChallengeInfo, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/extra_resources: dragon_challenge info short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := &DragonChallengeInfo{Missions: make([]DragonChallengeMission, 0, n)}
	for i := 0; i < int(n); i++ {
		var m DragonChallengeMission
		if err := binary.Read(r, binary.BigEndian, &m.ID); err != nil {
			return nil, err
		}
		_ = binary.Read(r, binary.BigEndian, &m.DetailID)
		_ = binary.Read(r, binary.BigEndian, &m.ChallengeTimes)
		_ = binary.Read(r, binary.BigEndian, &m.MaxTimes)
		_ = binary.Read(r, binary.BigEndian, &m.WeekKilledNum)
		_ = binary.Read(r, binary.BigEndian, &m.WeekGetNum)
		var depN uint16
		if err := binary.Read(r, binary.BigEndian, &depN); err != nil {
			return nil, err
		}
		for j := 0; j < int(depN); j++ {
			var b int8
			_ = binary.Read(r, binary.BigEndian, &b)
		}
		var canP int8
		if err := binary.Read(r, binary.BigEndian, &canP); err != nil {
			return nil, err
		}
		m.CanPractice = canP != 0
		out.Missions = append(out.Missions, m)
	}
	if r.Len() >= 20 {
		_ = binary.Read(r, binary.BigEndian, &out.ChallengeCoinCost)
		_ = binary.Read(r, binary.BigEndian, &out.LeftChallengeTimes)
		_ = binary.Read(r, binary.BigEndian, &out.LeftBuyTimes)
		_ = binary.Read(r, binary.BigEndian, &out.LimitBuyTimes)
		_ = binary.Read(r, binary.BigEndian, &out.BuyIngotCost)
	}
	return out, nil
}

// --- 5. 功法领地 (657) ---
type GongfaFriend struct {
	ServerName string
	PlayerID   int32
	Nickname   string
	Score      int32
}

func BuildGongfaFriendListPacket() *Packet     { return buildEmpty(ActionIDGongfaFriendList) }
func BuildGongfaMilestoneAwardPacket() *Packet { return buildEmpty(ActionIDGongfaMilestoneAward) }

func BuildGongfaZanFriendPacket(serverName string, playerID int32) *Packet {
	sb := []byte(serverName)
	buf := bytes.NewBuffer(make([]byte, 0, 2+len(sb)+4))
	_ = binary.Write(buf, binary.BigEndian, uint16(len(sb)))
	buf.Write(sb)
	_ = binary.Write(buf, binary.BigEndian, playerID)
	return NewPacket(ActionIDGongfaZanFriend, buf.Bytes())
}

func ParseGongfaFriendList(payload []byte) ([]GongfaFriend, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 2 {
		return nil, fmt.Errorf("protocol/extra_resources: gongfa friend_list short")
	}
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	out := make([]GongfaFriend, 0, n)
	for i := 0; i < int(n); i++ {
		var f GongfaFriend
		var err error
		if f.ServerName, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &f.PlayerID); err != nil {
			return nil, err
		}
		var roleID, headID, rimID int32
		_ = binary.Read(r, binary.BigEndian, &roleID)
		_ = binary.Read(r, binary.BigEndian, &headID)
		_ = binary.Read(r, binary.BigEndian, &rimID)
		_ = binary.Read(r, binary.BigEndian, &f.Score)
		if f.Nickname, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// --- 6. 天书密卷 (596) ---
type SecretScrollLevelAwardHeader struct {
	Result     uint8
	CurLevel   int32
	TimesNum   int32
	ClaimedSet map[int32]bool
}

func BuildSecretScrollFaPacket() *Packet { return buildEmpty(ActionIDSecretScrollFa) }
func BuildSecretScrollGetLevelAwardPacket(level int32) *Packet {
	return buildInt32(ActionIDSecretScrollLevelAward, level)
}

func ParseSecretScrollLevelAwardHeader(payload []byte) (*SecretScrollLevelAwardHeader, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 11 {
		return nil, fmt.Errorf("protocol/extra_resources: secret_scroll header short (%d)", len(payload))
	}
	out := &SecretScrollLevelAwardHeader{ClaimedSet: make(map[int32]bool)}
	_ = binary.Read(r, binary.BigEndian, &out.Result)
	if out.Result != SecretScrollSuccess {
		return out, nil
	}
	_ = binary.Read(r, binary.BigEndian, &out.CurLevel)
	_ = binary.Read(r, binary.BigEndian, &out.TimesNum)
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	for i := 0; i < int(n); i++ {
		var lv int32
		if err := binary.Read(r, binary.BigEndian, &lv); err != nil {
			return nil, err
		}
		out.ClaimedSet[lv] = true
	}
	return out, nil
}

// --- 7. 伙伴雇佣 (329) ---
func BuildStHirePartnerInfoPacket() *Packet  { return buildEmpty(ActionIDStHirePartnerInfo) }
func BuildStHirePartnerAwardPacket() *Packet { return buildEmpty(ActionIDStHirePartnerAward) }

// --- 8. 仙弈道争外围领奖 (893) ---
type DaoZhengMainPanel struct {
	WeekScore          int32
	GetWeekAwardID     int32
	MatchLevel         int32
	GetAwardLevel      int32
	JingJieID          int32
	ClaimedJingJie     map[int32]bool
}

type DaoZhengGuidePanel struct {
	NowChapter         int32
	IsGetChapterAward  int32
	UnclaimedMissions  []int32
}

func BuildDaoZhengGetStepPacket() *Packet         { return buildEmpty(ActionIDDaoZhengGetStep) }
func BuildDaoZhengMainPanelPacket() *Packet       { return buildEmpty(ActionIDDaoZhengMainPanel) }
func BuildDaoZhengLevelAwardPacket() *Packet      { return buildEmpty(ActionIDDaoZhengLevelAward) }
func BuildDaoZhengWeekAwardPacket() *Packet       { return buildEmpty(ActionIDDaoZhengWeekAward) }
func BuildDaoZhengJingJieAwardPacket(id int32) *Packet {
	return buildInt32(ActionIDDaoZhengJingJieAward, id)
}
func BuildDaoZhengGuidePanelPacket() *Packet { return buildEmpty(ActionIDDaoZhengGuidePanel) }
func BuildDaoZhengGuideMissionAwardPacket(id int32) *Packet {
	return buildInt32(ActionIDDaoZhengGuideMissionAw, id)
}
func BuildDaoZhengGuideChapterAwardPacket(ch int32) *Packet {
	return buildInt32(ActionIDDaoZhengGuideChapterAw, ch)
}
func BuildDaoZhengChallengePanelPacket() *Packet { return buildEmpty(ActionIDDaoZhengChallengePanel) }
func BuildDaoZhengChallengeAwardPacket(id int32) *Packet {
	return buildInt32(ActionIDDaoZhengChallengeAward, id)
}
func BuildDaoZhengCollectionPanelPacket() *Packet { return buildEmpty(ActionIDDaoZhengCollectionPanel) }
func BuildDaoZhengCollectionAwardPacket(id int32) *Packet {
	return buildInt32(ActionIDDaoZhengCollectionAward, id)
}

func ParseDaoZhengMainPanel(payload []byte) (*DaoZhengMainPanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 14 {
		return nil, fmt.Errorf("protocol/extra_resources: daozheng main_panel short")
	}
	var settleTS, endTS, nowRank int32
	_ = binary.Read(r, binary.BigEndian, &settleTS)
	_ = binary.Read(r, binary.BigEndian, &endTS)
	_ = binary.Read(r, binary.BigEndian, &nowRank)
	var redN uint16
	if err := binary.Read(r, binary.BigEndian, &redN); err != nil {
		return nil, err
	}
	for i := 0; i < int(redN); i++ {
		var b uint8
		if err := binary.Read(r, binary.BigEndian, &b); err != nil {
			return nil, err
		}
	}
	out := &DaoZhengMainPanel{ClaimedJingJie: make(map[int32]bool)}
	var weekEndTS, exp, starNum int32
	if r.Len() < 32 {
		return nil, fmt.Errorf("protocol/extra_resources: daozheng main_panel body short")
	}
	_ = binary.Read(r, binary.BigEndian, &out.WeekScore)
	_ = binary.Read(r, binary.BigEndian, &weekEndTS)
	_ = binary.Read(r, binary.BigEndian, &out.GetWeekAwardID)
	_ = binary.Read(r, binary.BigEndian, &out.MatchLevel)
	_ = binary.Read(r, binary.BigEndian, &exp)
	_ = binary.Read(r, binary.BigEndian, &out.GetAwardLevel)
	_ = binary.Read(r, binary.BigEndian, &out.JingJieID)
	_ = binary.Read(r, binary.BigEndian, &starNum)
	if r.Len() >= 2 {
		var jjN uint16
		_ = binary.Read(r, binary.BigEndian, &jjN)
		for i := 0; i < int(jjN); i++ {
			var id int32
			if err := binary.Read(r, binary.BigEndian, &id); err != nil {
				break
			}
			out.ClaimedJingJie[id] = true
		}
	}
	return out, nil
}

func ParseDaoZhengGuidePanel(payload []byte) (*DaoZhengGuidePanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 10 {
		return nil, fmt.Errorf("protocol/extra_resources: daozheng guide_panel short")
	}
	out := &DaoZhengGuidePanel{}
	_ = binary.Read(r, binary.BigEndian, &out.NowChapter)
	_ = binary.Read(r, binary.BigEndian, &out.IsGetChapterAward)
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	for i := 0; i < int(n); i++ {
		var mid, val, isGet int32
		if err := binary.Read(r, binary.BigEndian, &mid); err != nil {
			break
		}
		_ = binary.Read(r, binary.BigEndian, &val)
		_ = binary.Read(r, binary.BigEndian, &isGet)
		if isGet == 0 && val > 0 {
			out.UnclaimedMissions = append(out.UnclaimedMissions, mid)
		}
	}
	return out, nil
}
