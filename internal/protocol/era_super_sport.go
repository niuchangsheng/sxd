package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// 戮仙易位台协议 (Mod_EraSuperSport_Base, Module 876 = 0x036C, 主服 Socket)。
// 严守 0 元宝红线：绝不构建或发送 buy_fight_num (876/3，每次花费 20 元宝)。
const (
	ActionIDEraSuperSportIsOpen    uint32 = 0x036C0000 // 876/0 is_func_open
	ActionIDEraSuperSportMainPanel uint32 = 0x036C0001 // 876/1 main_panel
	ActionIDEraSuperSportFight     uint32 = 0x036C0002 // 876/2 fight (req: [opp_id])
	// Action 3 (buy_fight_num) 消耗元宝，严禁实现与调用。
	ActionIDEraSuperSportFreshOpp  uint32 = 0x036C0004 // 876/4 fresh_opp (免费刷新对手，每轮最多 2 次，0 元宝)
	ActionIDEraSuperSportShowPanel uint32 = 0x036C0005 // 876/5 show_panel (展示期面板，含前3名点赞状态)
	ActionIDEraSuperSportRankList  uint32 = 0x036C0006 // 876/6 rank_list
	ActionIDEraSuperSportLikeTop3  uint32 = 0x036C000A // 876/10 like_top3_player (req: [rank 1..3])
	ActionIDEraSuperSportExitPanel uint32 = 0x036C000C // 876/12 exit_panel (关闭面板清理服务端监听)

	// 官方 Mod_EraSuperSport_Base 返回码。
	EraSuperSportSuccess        uint8 = 0  // SUCCESS
	EraSuperSportNotFightTS     uint8 = 1  // NOT_FIGHT_TS (非挑战时间)
	EraSuperSportNoFightNum     uint8 = 2  // NO_FIGHT_NUM (无挑战次数)
	EraSuperSportOppRankChange  uint8 = 3  // OPP_RANK_CHANGE (对手排名变化无法挑战，需刷新)
	EraSuperSportSelfRankChange uint8 = 4  // SELF_RANK_CHANGE (自身排名变化，需刷新)
	EraSuperSportOppAttrFailed  uint8 = 5  // OPP_ATTR_FAILED (获取对手属性失败)
	EraSuperSportIsInFight      uint8 = 6  // IS_IN_FIGHT (正在战斗中)
	EraSuperSportFailed         uint8 = 7  // FAILED
	EraSuperSportNoBuyNum       uint8 = 8  // NO_BUY_NUM
	EraSuperSportNotEnoughIngot uint8 = 9  // NOT_ENOUGH_INGOT
	EraSuperSportNoFreshNum     uint8 = 10 // NO_FRESH_NUM (无免费刷新次数)
	EraSuperSportNotShowStep    uint8 = 11 // NOT_SHOW_STEP (非展示阶段)
	EraSuperSportAlreadyLike    uint8 = 12 // ALREADY_LIKE (已点赞)
	EraSuperSportWrongID        uint8 = 13 // WRONG_ID
	EraSuperSportAlreadyExit    uint8 = 14 // ALREADY_EXIT

	// 官方 CommonEnumType 配置常量 (Main.swf CommonEnumTypeArr id=893..899)。
	EraSuperSportMaxFreeRefreshTimes int32 = 2  // era_super_sport_refresh_times: 每轮免费刷新次数
	EraSuperSportMaxFreeFightTimes   int32 = 10 // era_super_sport_fight_times: 每轮免费挑战次数
	EraSuperSportRespectMinCoins     int32 = 2  // era_super_sport_respect_down_limit: 点赞币下限
	EraSuperSportRespectMaxCoins     int32 = 10 // era_super_sport_respect_up_limit: 点赞币上限
)

// EraSuperSportResultName 返回戮仙易位台结果码的可读中文说明。
func EraSuperSportResultName(code uint8) string {
	switch code {
	case EraSuperSportSuccess:
		return "成功"
	case EraSuperSportNotFightTS:
		return "非挑战时间"
	case EraSuperSportNoFightNum:
		return "无挑战次数"
	case EraSuperSportOppRankChange:
		return "对手排名变化"
	case EraSuperSportSelfRankChange:
		return "自身排名变化"
	case EraSuperSportOppAttrFailed:
		return "获取对手属性失败"
	case EraSuperSportIsInFight:
		return "正在战斗中"
	case EraSuperSportFailed:
		return "失败"
	case EraSuperSportNoBuyNum:
		return "无可购买次数"
	case EraSuperSportNotEnoughIngot:
		return "元宝不足"
	case EraSuperSportNoFreshNum:
		return "无刷新次数"
	case EraSuperSportNotShowStep:
		return "非展示阶段"
	case EraSuperSportAlreadyLike:
		return "已点赞"
	case EraSuperSportWrongID:
		return "参数错误"
	case EraSuperSportAlreadyExit:
		return "已退出面板"
	default:
		return fmt.Sprintf("未知(%d)", code)
	}
}

func BuildEraSuperSportIsOpenPacket() *Packet    { return buildEmpty(ActionIDEraSuperSportIsOpen) }
func BuildEraSuperSportMainPanelPacket() *Packet { return buildEmpty(ActionIDEraSuperSportMainPanel) }
func BuildEraSuperSportFightPacket(oppID int32) *Packet {
	return buildInt32(ActionIDEraSuperSportFight, oppID)
}
func BuildEraSuperSportFreshOppPacket() *Packet  { return buildEmpty(ActionIDEraSuperSportFreshOpp) }
func BuildEraSuperSportShowPanelPacket() *Packet { return buildEmpty(ActionIDEraSuperSportShowPanel) }
func BuildEraSuperSportLikeTop3Packet(rank int32) *Packet {
	return buildInt32(ActionIDEraSuperSportLikeTop3, rank)
}
func BuildEraSuperSportExitPanelPacket() *Packet { return buildEmpty(ActionIDEraSuperSportExitPanel) }

// EraSuperSportOpenStatus 对应 876/0 is_func_open 响应。
type EraSuperSportOpenStatus struct {
	OpenFlag int32
	IsShow   int32
	IsFight  int32
}

func ParseEraSuperSportOpenStatus(payload []byte) (*EraSuperSportOpenStatus, error) {
	if len(payload) < 12 {
		return nil, fmt.Errorf("protocol/era_super_sport: is_func_open short (%d)", len(payload))
	}
	r := bytes.NewReader(payload)
	out := &EraSuperSportOpenStatus{}
	_ = binary.Read(r, binary.BigEndian, &out.OpenFlag)
	_ = binary.Read(r, binary.BigEndian, &out.IsShow)
	_ = binary.Read(r, binary.BigEndian, &out.IsFight)
	return out, nil
}

// EraSuperSportOpp 对应 main_panel 中的单个可挑战对手。
type EraSuperSportOpp struct {
	OppID       int32
	Rank        int32
	PlayerID    int32
	ServerName  string
	Nickname    string
	RoleID      int32
	SuitID      int32
	EraLevel    int32
	DeployRoles []int32
}

// EraSuperSportPanel 对应 876/1 main_panel 响应。
type EraSuperSportPanel struct {
	Season           int32
	NowRound         int32
	RoundEndTS       int32
	SeasonEndTS      int32
	ZoneID           int32
	SelfEraLevel     int32
	SelfRank         int32
	SelfRoleID       int32
	SelfSuitID       int32
	Opps             []EraSuperSportOpp
	FightReportCount int
	AttackNum        int32
	RestFightNum     int32
	RestBuyFightNum  int32
	FreshOppNum      int32 // 本轮已使用免费刷新次数
	IsFightTS        bool  // 1 表示当前处于开战挑战窗口内
}

// LeftFreeRefreshNum 返回本轮剩余免费刷新对手次数 (0 元宝)。
func (p *EraSuperSportPanel) LeftFreeRefreshNum() int32 {
	if p == nil {
		return 0
	}
	left := EraSuperSportMaxFreeRefreshTimes - p.FreshOppNum
	if left < 0 {
		return 0
	}
	return left
}

func ParseEraSuperSportMainPanel(payload []byte) (*EraSuperSportPanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 36 {
		return nil, fmt.Errorf("protocol/era_super_sport: main_panel short (%d)", len(payload))
	}
	out := &EraSuperSportPanel{}
	_ = binary.Read(r, binary.BigEndian, &out.Season)
	_ = binary.Read(r, binary.BigEndian, &out.NowRound)
	_ = binary.Read(r, binary.BigEndian, &out.RoundEndTS)
	_ = binary.Read(r, binary.BigEndian, &out.SeasonEndTS)
	_ = binary.Read(r, binary.BigEndian, &out.ZoneID)
	_ = binary.Read(r, binary.BigEndian, &out.SelfEraLevel)
	_ = binary.Read(r, binary.BigEndian, &out.SelfRank)
	_ = binary.Read(r, binary.BigEndian, &out.SelfRoleID)
	_ = binary.Read(r, binary.BigEndian, &out.SelfSuitID)

	// opp_list: [[opp_id(i32), rank(i32), player_id(i32), server_name(str), nickname(str), role_id(i32), suit_id(i32), era_level(i32), [[role_id(i32)]]]]
	var oppN uint16
	if err := binary.Read(r, binary.BigEndian, &oppN); err != nil {
		return nil, fmt.Errorf("protocol/era_super_sport: main_panel opp count: %w", err)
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
		if err := binary.Read(r, binary.BigEndian, &o.SuitID); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &o.EraLevel); err != nil {
			return nil, err
		}
		var depN uint16
		if err := binary.Read(r, binary.BigEndian, &depN); err != nil {
			return nil, err
		}
		if depN > 0 {
			o.DeployRoles = make([]int32, 0, depN)
			for j := 0; j < int(depN); j++ {
				var dr int32
				if err := binary.Read(r, binary.BigEndian, &dr); err != nil {
					return nil, err
				}
				o.DeployRoles = append(o.DeployRoles, dr)
			}
		}
		out.Opps = append(out.Opps, o)
	}

	repCount, err := skipEraSuperSportFightReports(r)
	if err != nil {
		return nil, fmt.Errorf("protocol/era_super_sport: main_panel fight reports: %w", err)
	}
	out.FightReportCount = repCount

	if r.Len() >= 8 {
		_ = binary.Read(r, binary.BigEndian, &out.AttackNum)
		_ = binary.Read(r, binary.BigEndian, &out.RestFightNum)
	}
	if r.Len() >= 12 {
		var isFightTS int32
		_ = binary.Read(r, binary.BigEndian, &out.RestBuyFightNum)
		_ = binary.Read(r, binary.BigEndian, &out.FreshOppNum)
		_ = binary.Read(r, binary.BigEndian, &isFightTS)
		out.IsFightTS = isFightTS == 1
	} else {
		// 兼容旧单测短回包（未带尾部 3 个字段时默认按允许挑战处理）。
		out.IsFightTS = true
	}
	return out, nil
}

// EraSuperSportTopPlayer 对应 876/5 show_panel 中的前三名展示角色。
type EraSuperSportTopPlayer struct {
	Rank        int32
	PlayerID    int32
	ServerName  string
	Nickname    string
	RoleID      int32
	SuitID      int32
	EraLevel    int32
	DeployRoles []int32
	LikeNum     int32
	IsLiked     bool
}

// EraSuperSportShowPanel 对应 876/5 show_panel 响应。
type EraSuperSportShowPanel struct {
	Season           int32
	NowRound         int32
	ZoneID           int32
	SelfEraLevel     int32
	SelfRank         int32
	SelfRoleID       int32
	SelfSuitID       int32
	TopPlayers       []EraSuperSportTopPlayer
	FightReportCount int
}

func ParseEraSuperSportShowPanel(payload []byte) (*EraSuperSportShowPanel, error) {
	r := bytes.NewReader(payload)
	if r.Len() < 28 {
		return nil, fmt.Errorf("protocol/era_super_sport: show_panel short (%d)", len(payload))
	}
	out := &EraSuperSportShowPanel{}
	_ = binary.Read(r, binary.BigEndian, &out.Season)
	_ = binary.Read(r, binary.BigEndian, &out.NowRound)
	_ = binary.Read(r, binary.BigEndian, &out.ZoneID)
	_ = binary.Read(r, binary.BigEndian, &out.SelfEraLevel)
	_ = binary.Read(r, binary.BigEndian, &out.SelfRank)
	_ = binary.Read(r, binary.BigEndian, &out.SelfRoleID)
	_ = binary.Read(r, binary.BigEndian, &out.SelfSuitID)

	// top3 opp_list: [[rank(i32), player_id(i32), server_name(str), nickname(str), role_id(i32), suit_id(i32), era_level(i32), [[role_id(i32)]], like_num(i32), is_like(i32)]]
	var topN uint16
	if err := binary.Read(r, binary.BigEndian, &topN); err != nil {
		return nil, fmt.Errorf("protocol/era_super_sport: show_panel top count: %w", err)
	}
	out.TopPlayers = make([]EraSuperSportTopPlayer, 0, topN)
	for i := 0; i < int(topN); i++ {
		var p EraSuperSportTopPlayer
		if err := binary.Read(r, binary.BigEndian, &p.Rank); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &p.PlayerID); err != nil {
			return nil, err
		}
		var err error
		if p.ServerName, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		if p.Nickname, err = readPrefixedString(r); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &p.RoleID); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &p.SuitID); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &p.EraLevel); err != nil {
			return nil, err
		}
		var depN uint16
		if err := binary.Read(r, binary.BigEndian, &depN); err != nil {
			return nil, err
		}
		if depN > 0 {
			p.DeployRoles = make([]int32, 0, depN)
			for j := 0; j < int(depN); j++ {
				var dr int32
				if err := binary.Read(r, binary.BigEndian, &dr); err != nil {
					return nil, err
				}
				p.DeployRoles = append(p.DeployRoles, dr)
			}
		}
		var isLike int32
		if err := binary.Read(r, binary.BigEndian, &p.LikeNum); err != nil {
			return nil, err
		}
		if err := binary.Read(r, binary.BigEndian, &isLike); err != nil {
			return nil, err
		}
		p.IsLiked = isLike == 1
		out.TopPlayers = append(out.TopPlayers, p)
	}

	repCount, err := skipEraSuperSportFightReports(r)
	if err != nil {
		return nil, fmt.Errorf("protocol/era_super_sport: show_panel fight reports: %w", err)
	}
	out.FightReportCount = repCount
	return out, nil
}

func skipEraSuperSportFightReports(r *bytes.Reader) (int, error) {
	// fight_report_list: [[war_report_id(i32), attack_player_id(i32), attack_server_name(str), attack_nickname(str),
	//   attack_old_rank(i32), attack_new_rank(i32), defense_player_id(i32), defense_server_name(str), defense_nickname(str),
	//   defense_old_rank(i32), defense_new_rank(i32), is_attack_win(i32), record_ts(i32), node(str), version(str)]]
	var repN uint16
	if err := binary.Read(r, binary.BigEndian, &repN); err != nil {
		return 0, err
	}
	for i := 0; i < int(repN); i++ {
		var tmp int32
		if err := binary.Read(r, binary.BigEndian, &tmp); err != nil {
			return 0, err
		}
		if err := binary.Read(r, binary.BigEndian, &tmp); err != nil {
			return 0, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return 0, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return 0, err
		}
		for k := 0; k < 3; k++ {
			if err := binary.Read(r, binary.BigEndian, &tmp); err != nil {
				return 0, err
			}
		}
		if _, err := readPrefixedString(r); err != nil {
			return 0, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return 0, err
		}
		for k := 0; k < 4; k++ {
			if err := binary.Read(r, binary.BigEndian, &tmp); err != nil {
				return 0, err
			}
		}
		if _, err := readPrefixedString(r); err != nil {
			return 0, err
		}
		if _, err := readPrefixedString(r); err != nil {
			return 0, err
		}
	}
	return int(repN), nil
}

// EraSuperSportFightResult 对应 876/2 fight 响应：
// [UByte result, war_report(...), Int32 is_win, Int32 rank]。
type EraSuperSportFightResult struct {
	Result     uint8
	HasOutcome bool
	IsWin      bool
	NewRank    int32
}

func ParseEraSuperSportFightResult(payload []byte) (*EraSuperSportFightResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/era_super_sport: fight empty payload")
	}
	out := &EraSuperSportFightResult{Result: payload[0]}
	// 官方 schema 在战报数组之后固定尾随两个 Int32: is_win(0/1) 和 rank(>=0)。
	if out.Result == EraSuperSportSuccess && len(payload) >= 9 {
		tail := payload[len(payload)-8:]
		isWin := int32(binary.BigEndian.Uint32(tail[0:4]))
		newRank := int32(binary.BigEndian.Uint32(tail[4:8]))
		if (isWin == 0 || isWin == 1) && newRank >= 0 {
			out.HasOutcome = true
			out.IsWin = isWin == 1
			out.NewRank = newRank
		}
	}
	return out, nil
}

// EraSuperSportLikeAward 对应 876/10 like_top3_player 返回的单条奖励。
type EraSuperSportLikeAward struct {
	ItemID  int32
	ItemNum int32
}

// EraSuperSportLikeResult 对应 876/10 like_top3_player 响应。
type EraSuperSportLikeResult struct {
	Result uint8
	Awards []EraSuperSportLikeAward
}

func ParseEraSuperSportLikeResult(payload []byte) (*EraSuperSportLikeResult, error) {
	if len(payload) < 1 {
		return nil, fmt.Errorf("protocol/era_super_sport: like_top3_player empty payload")
	}
	r := bytes.NewReader(payload)
	out := &EraSuperSportLikeResult{}
	_ = binary.Read(r, binary.BigEndian, &out.Result)
	if r.Len() >= 2 {
		var n uint16
		if err := binary.Read(r, binary.BigEndian, &n); err == nil && n > 0 {
			out.Awards = make([]EraSuperSportLikeAward, 0, n)
			for i := 0; i < int(n); i++ {
				var a EraSuperSportLikeAward
				if err := binary.Read(r, binary.BigEndian, &a.ItemID); err != nil {
					break
				}
				if err := binary.Read(r, binary.BigEndian, &a.ItemNum); err != nil {
					break
				}
				out.Awards = append(out.Awards, a)
			}
		}
	}
	return out, nil
}
