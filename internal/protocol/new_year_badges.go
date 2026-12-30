// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现官方「新年徽章」协议 (Mod_NewYearBadges_Base, Module 452 / 0x01C4)。
// 依据官方 Main.swf (com.protocols.Mod_NewYearBadges_Base / com.datas.NewYearBadgesData)
// 与 st_carnival_activity_winter/new_year_badges.swf (McNewYearBadges) 反汇编：
//   - 走主服连接 (SOCKETCOMMON = 0)，5×5 棋盘共有 3 种新年徽章（活跃度/副本/竞技场掉落）；
//   - new_year_badges_info Act 0 -> 0x01C40000  查询当前拥有徽章数、棋盘格子状态与终极大奖领取状态
//   - alight               Act 1 -> 0x01C40001  [Int8 pos_x, Int8 pos_y] 消耗对应徽章点亮格子，连成横/竖/斜排自动获资源奖励
//   - get_big_award        Act 2 -> 0x01C40002  点亮全部 25 个徽章格后免费领取终极大奖
// 全程 0 元宝消耗。
package protocol

import "fmt"

const (
	// ModuleNewYearBadges 新年徽章模块编号 (0x01C4)
	ModuleNewYearBadges uint16 = 452

	// ActionIDNewYearBadgesInfo 查询新年徽章活动面板 (452/0 -> 0x01C40000)
	ActionIDNewYearBadgesInfo uint32 = 0x01C40000
	// ActionIDNewYearBadgesAlight 点亮指定坐标徽章格 (452/1 -> 0x01C40001)
	ActionIDNewYearBadgesAlight uint32 = 0x01C40001
	// ActionIDNewYearBadgesGetBigAward 领取点亮全部徽章的终极大奖 (452/2 -> 0x01C40002)
	ActionIDNewYearBadgesGetBigAward uint32 = 0x01C40002

	// NewYearBadgesGridTypeBadge 可点亮的 5×5 徽章格子类型 (type == 0)
	NewYearBadgesGridTypeBadge int8 = 0
)

// Mod_NewYearBadges_Base 官方返回结果码常量。
const (
	NewYearBadgesResultSuccess         uint8 = 0 // SUCCESS
	NewYearBadgesResultItemPackFull    uint8 = 1 // ITEM_PACK_FULL
	NewYearBadgesResultFailed          uint8 = 2 // FAILD
	NewYearBadgesResultNoEnoughBadges  uint8 = 3 // NO_ENOUGTH_BADGES
	NewYearBadgesResultSuccessAlt      uint8 = 4 // SUCCES
)

// NewYearBadgesResultName 返回新年徽章结果码的可读中文说明。
func NewYearBadgesResultName(code uint8) string {
	switch code {
	case NewYearBadgesResultSuccess, NewYearBadgesResultSuccessAlt:
		return "成功"
	case NewYearBadgesResultItemPackFull:
		return "背包已满"
	case NewYearBadgesResultFailed:
		return "失败/未开放"
	case NewYearBadgesResultNoEnoughBadges:
		return "徽章数量不足"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// NewYearBadgeStock 表示玩家当前持有的单种新年徽章数量 ([Int32 item_id, Int32 num])。
type NewYearBadgeStock struct {
	ItemID int32
	Num    int32
}

// NewYearBadgeGrid 表示棋盘上的单个格子或行列奖励格：
// [Int32 item_id, Int32 num, Int8 type, Int8 pos_x, Int8 pos_y, Int8 is_alight]
type NewYearBadgeGrid struct {
	ItemID   int32
	Num      int32
	Type     int8 // 0 = 5×5 徽章格；非 0 = 连线奖励格
	PosX     int8
	PosY     int8
	IsAlight bool
}

// NewYearBadgesInfo 表示 452/0 new_year_badges_info 完整面板。
type NewYearBadgesInfo struct {
	Badges       []NewYearBadgeStock
	Grids        []NewYearBadgeGrid
	BigAwardGot  bool
}

// NewYearBadgeLineAward 表示 452/1 alight 连线触发的奖励项 ([Int8 pos_x, Int8 pos_y, Int32 item_id, Int32 num])。
type NewYearBadgeLineAward struct {
	PosX   int8
	PosY   int8
	ItemID int32
	Num    int32
}

// NewYearBadgesAlightResult 表示 452/1 alight 响应。
type NewYearBadgesAlightResult struct {
	Result uint8
	Awards []NewYearBadgeLineAward
}

// BuildNewYearBadgesInfoPacket 构造查询新年徽章面板封包 (452/0)。
func BuildNewYearBadgesInfoPacket() *Packet {
	return NewPacket(ActionIDNewYearBadgesInfo, nil)
}

// BuildNewYearBadgesAlightPacket 构造点亮指定坐标格子封包 (452/1, req=[Int8 pos_x, Int8 pos_y])。
func BuildNewYearBadgesAlightPacket(posX, posY int8) *Packet {
	w := NewWriter()
	w.WriteInt8(posX)
	w.WriteInt8(posY)
	return NewPacket(ActionIDNewYearBadgesAlight, w.Bytes())
}

// BuildNewYearBadgesGetBigAwardPacket 构造领取终极大奖封包 (452/2)。
func BuildNewYearBadgesGetBigAwardPacket() *Packet {
	return NewPacket(ActionIDNewYearBadgesGetBigAward, nil)
}

// ParseNewYearBadgesInfo 解析 452/0 new_year_badges_info 响应。
func ParseNewYearBadgesInfo(payload []byte) (*NewYearBadgesInfo, error) {
	r := NewReader(payload)
	info := &NewYearBadgesInfo{}

	badgeCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read badges_list len: %v", ErrInvalidPayload, err)
	}
	info.Badges = make([]NewYearBadgeStock, 0, badgeCount)
	for i := 0; i < int(badgeCount); i++ {
		var b NewYearBadgeStock
		if b.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read badges_list[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if b.Num, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read badges_list[%d].num: %v", ErrInvalidPayload, i, err)
		}
		info.Badges = append(info.Badges, b)
	}

	gridCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read grid_list len: %v", ErrInvalidPayload, err)
	}
	info.Grids = make([]NewYearBadgeGrid, 0, gridCount)
	for i := 0; i < int(gridCount); i++ {
		var g NewYearBadgeGrid
		if g.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if g.Num, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d].num: %v", ErrInvalidPayload, i, err)
		}
		if g.Type, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d].type: %v", ErrInvalidPayload, i, err)
		}
		if g.PosX, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d].pos_x: %v", ErrInvalidPayload, i, err)
		}
		if g.PosY, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d].pos_y: %v", ErrInvalidPayload, i, err)
		}
		alight, err := r.ReadInt8()
		if err != nil {
			return nil, fmt.Errorf("%w: read grid_list[%d].is_alight: %v", ErrInvalidPayload, i, err)
		}
		g.IsAlight = alight == 1
		info.Grids = append(info.Grids, g)
	}

	bigGot, err := r.ReadInt8()
	if err != nil {
		return nil, fmt.Errorf("%w: read big_award_is_get: %v", ErrInvalidPayload, err)
	}
	info.BigAwardGot = bigGot == 1
	return info, nil
}

// ParseNewYearBadgesAlightResult 解析 452/1 alight 响应。
func ParseNewYearBadgesAlightResult(payload []byte) (*NewYearBadgesAlightResult, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("%w: read alight result: %v", ErrInvalidPayload, err)
	}
	res := &NewYearBadgesAlightResult{Result: code}
	if r.Remaining() == 0 {
		return res, nil
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("%w: read alight award_list len: %v", ErrInvalidPayload, err)
	}
	res.Awards = make([]NewYearBadgeLineAward, 0, n)
	for i := 0; i < int(n); i++ {
		var aw NewYearBadgeLineAward
		if aw.PosX, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read award[%d].pos_x: %v", ErrInvalidPayload, i, err)
		}
		if aw.PosY, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("%w: read award[%d].pos_y: %v", ErrInvalidPayload, i, err)
		}
		if aw.ItemID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read award[%d].item_id: %v", ErrInvalidPayload, i, err)
		}
		if aw.Num, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("%w: read award[%d].num: %v", ErrInvalidPayload, i, err)
		}
		res.Awards = append(res.Awards, aw)
	}
	return res, nil
}

// ParseNewYearBadgesBigAwardResult 解析 452/2 get_big_award 单字节结果码。
func ParseNewYearBadgesBigAwardResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: read get_big_award result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}
