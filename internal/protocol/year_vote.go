// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「年度票选 · 人气伙伴」协议 (Mod_YearVote_Base, Module 725 / 0x02D5)。
// 依据官方 Main.swf (com.protocols.Mod_YearVote_Base / com.datas.year_vote.YearVoteData /
// com.assist.server.source.YearVoteTypeData) 反汇编：
//   - 走主服连接 (SOCKETCOMMON = 0)；
//   - main_panel             Act 1 -> 0x02D50001  查询年度票选总览面板
//   - partner_vote_panel     Act 3 -> 0x02D50003  查询人气伙伴投票面板（每日免费剩余票数、累计投票数、候选伙伴列表、已领累计档位）
//   - partner_vote           Act 4 -> 0x02D50004  [Int32 role_id] 消耗 1 票为指定人气伙伴投票（0 元宝）
//   - get_partner_vote_award Act 5 -> 0x02D50005  [Int32 award_id] 领取人气伙伴累计投票档位奖励（4/8/12/16/20 票，0 元宝）
// 严守 0 元宝红线：绝不调用 buy_double_votes (Act 13) 或 player_vote_apply (Act 12)。
package protocol

import "fmt"

const (
	// ModuleYearVote 年度票选模块编号 (0x02D5)
	ModuleYearVote uint16 = 725

	// ActionIDYearVoteMainPanel 年度票选总览面板 (725/1 -> 0x02D50001)
	ActionIDYearVoteMainPanel uint32 = 0x02D50001
	// ActionIDYearVotePartnerVotePanel 人气伙伴投票面板 (725/3 -> 0x02D50003)
	ActionIDYearVotePartnerVotePanel uint32 = 0x02D50003
	// ActionIDYearVotePartnerVote 为指定人气伙伴投票 (725/4 -> 0x02D50004)
	ActionIDYearVotePartnerVote uint32 = 0x02D50004
	// ActionIDYearVoteGetPartnerVoteAward 领取人气伙伴累计投票档位奖励 (725/5 -> 0x02D50005)
	ActionIDYearVoteGetPartnerVoteAward uint32 = 0x02D50005
)

// Mod_YearVote_Base 官方返回结果码常量。
const (
	YearVoteResultSuccess         uint8 = 0  // SUCCESS
	YearVoteResultFailed          uint8 = 1  // FAILED
	YearVoteResultStepError       uint8 = 2  // STEP_ERROR（活动未开放或阶段不符）
	YearVoteResultInvalidRole     uint8 = 3  // INVALID_ROLE（非法伙伴）
	YearVoteResultNoVoteTimes     uint8 = 4  // NO_VOTE_TIMES（今日投票次数不足）
	YearVoteResultLessVoteTimes   uint8 = 5  // LESS_VOTE_TIMES（累计投票次数不足）
	YearVoteResultIsGot           uint8 = 6  // IS_GOT（奖励已领取）
	YearVoteResultItemPackFull    uint8 = 7  // ITEM_PACK_FULL（背包已满）
	YearVoteResultCantVote        uint8 = 8  // CANT_VOTE（当前不可投票）
	YearVoteResultIsSet           uint8 = 9  // IS_SET
	YearVoteResultIsApplied       uint8 = 10 // IS_APPLIED
	YearVoteResultLessChargeIngot uint8 = 11 // LESS_CHARGE_INGOT
	YearVoteResultNoIngot         uint8 = 12 // NO_INGOT
	YearVoteResultNotApply        uint8 = 13 // NOT_APPLY
)

// YearVoteResultName 返回年度票选结果码的可读中文说明。
func YearVoteResultName(code uint8) string {
	switch code {
	case YearVoteResultSuccess:
		return "成功"
	case YearVoteResultFailed:
		return "失败"
	case YearVoteResultStepError:
		return "活动阶段错误/未开放"
	case YearVoteResultInvalidRole:
		return "非法伙伴"
	case YearVoteResultNoVoteTimes:
		return "今日投票次数不足"
	case YearVoteResultLessVoteTimes:
		return "累计投票次数不足"
	case YearVoteResultIsGot:
		return "已领取"
	case YearVoteResultItemPackFull:
		return "背包已满"
	case YearVoteResultCantVote:
		return "当前不可投票"
	case YearVoteResultIsSet:
		return "已设置"
	case YearVoteResultIsApplied:
		return "已报名"
	case YearVoteResultLessChargeIngot:
		return "今日充值元宝不足"
	case YearVoteResultNoIngot:
		return "元宝不足"
	case YearVoteResultNotApply:
		return "未报名"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// YearVotePartnerAwardTier 描述人气伙伴累计投票档位奖励（来自官方 YearVoteTypeData.ArrPartnerAwards）。
type YearVotePartnerAwardTier struct {
	ID        int32
	VoteTimes int32
	ItemID    int32
	ItemName  string
	ItemNum   int32
}

// YearVotePartnerAwards 官方人气伙伴累计投票奖励档位清单（4 / 8 / 12 / 16 / 20 票）。
var YearVotePartnerAwards = []YearVotePartnerAwardTier{
	{ID: 1, VoteTimes: 4, ItemID: 6499, ItemName: "星石", ItemNum: 2},
	{ID: 2, VoteTimes: 8, ItemID: 9757, ItemName: "伙伴驻颜丹", ItemNum: 1},
	{ID: 3, VoteTimes: 12, ItemID: 9417, ItemName: "仙砂", ItemNum: 50000},
	{ID: 4, VoteTimes: 16, ItemID: 7697, ItemName: "修为资源自选包", ItemNum: 10},
	{ID: 5, VoteTimes: 20, ItemID: 8743, ItemName: "突破石", ItemNum: 1},
}

// YearVotePartnerEntry 表示人气伙伴候选条目 ([Int role_id, Int rank, Int lead_flag, Int vote_num])。
type YearVotePartnerEntry struct {
	RoleID   int32
	Rank     int32
	LeadFlag int32
	VoteNum  int32
}

// YearVotePartnerPanel 表示 725/3 partner_vote_panel 响应。
type YearVotePartnerPanel struct {
	Result          uint8
	LeftVoteTimes   int32
	TotalVoteTimes  int32
	Partners        []YearVotePartnerEntry
	ClaimedAwardIDs []int32
}

// BuildYearVoteMainPanelPacket 构造查询年度票选总览面板封包 (725/1)。
func BuildYearVoteMainPanelPacket() *Packet {
	return NewPacket(ActionIDYearVoteMainPanel, nil)
}

// BuildYearVotePartnerVotePanelPacket 构造查询人气伙伴投票面板封包 (725/3)。
func BuildYearVotePartnerVotePanelPacket() *Packet {
	return NewPacket(ActionIDYearVotePartnerVotePanel, nil)
}

// BuildYearVotePartnerVotePacket 构造人气伙伴投票封包 (725/4, req=[Int32 role_id])。
func BuildYearVotePartnerVotePacket(roleID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(roleID)
	return NewPacket(ActionIDYearVotePartnerVote, w.Bytes())
}

// BuildYearVoteGetPartnerVoteAwardPacket 构造领取人气伙伴累计投票奖励封包 (725/5, req=[Int32 award_id])。
func BuildYearVoteGetPartnerVoteAwardPacket(awardID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(awardID)
	return NewPacket(ActionIDYearVoteGetPartnerVoteAward, w.Bytes())
}

// ParseYearVotePartnerVotePanel 解析 725/3 partner_vote_panel 响应：
// [UByte result, Int32 left_vote_times, Int32 total_vote_times,
//  Array([Int32 role_id, Int32 rank, Int32 lead_flag, Int32 vote_num]),
//  Array([Int32 award_id])]
func ParseYearVotePartnerVotePanel(payload []byte) (*YearVotePartnerPanel, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read year_vote partner panel result: %v", ErrInvalidPayload, err)
	}
	panel := &YearVotePartnerPanel{Result: code}
	if code != YearVoteResultSuccess && r.Remaining() == 0 {
		return panel, nil
	}
	if panel.LeftVoteTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read left_vote_times: %v", ErrInvalidPayload, err)
	}
	if panel.TotalVoteTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("%w: read total_vote_times: %v", ErrInvalidPayload, err)
	}

	partnerCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read partner_list len: %v", ErrInvalidPayload, err)
	}
	panel.Partners = make([]YearVotePartnerEntry, 0, partnerCount)
	for i := 0; i < int(partnerCount); i++ {
		var entry YearVotePartnerEntry
		if entry.RoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read partner_list[%d].role_id: %v", ErrInvalidPayload, i, err)
		}
		if entry.Rank, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read partner_list[%d].rank: %v", ErrInvalidPayload, i, err)
		}
		if entry.LeadFlag, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read partner_list[%d].lead_flag: %v", ErrInvalidPayload, i, err)
		}
		if entry.VoteNum, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read partner_list[%d].vote_num: %v", ErrInvalidPayload, i, err)
		}
		panel.Partners = append(panel.Partners, entry)
	}

	awardCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read get_award_list len: %v", ErrInvalidPayload, err)
	}
	panel.ClaimedAwardIDs = make([]int32, 0, awardCount)
	for i := 0; i < int(awardCount); i++ {
		awardID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: read get_award_list[%d]: %v", ErrInvalidPayload, i, err)
		}
		panel.ClaimedAwardIDs = append(panel.ClaimedAwardIDs, awardID)
	}
	return panel, nil
}

// ParseYearVoteResult 解析 725/4 partner_vote 与 725/5 get_partner_vote_award 的单字节结果码。
func ParseYearVoteResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read year_vote result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
