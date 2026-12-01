// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// 本文件实现猎命 (Mod_Fate_Base, Module 22 / 0x0016) 与命宫碎片兑换协议。
// 依据官方 Main.swf 反编译的 com.protocols.Mod_Fate_Base：
//
//	get_fate_npc (Act 0, 0x00160000) request=[] response=[Byte,[Byte,Byte,Byte,Byte,Short],Int]
//	appoint_fate_npc (Act 9, 0x00160009) request=[Byte] response=[UByte,Short,Byte,Long]
//	get_ming_gong_info (Act 31, 0x0016001F) request=[] response=[Int,Int,Int]
//	exchange_ming_gong_scrap (Act 34, 0x00160022) request=[Int] response=[UByte,Int]
//
// 线上实测：
//   - get_fate_npc / get_ming_gong_info 必须在载荷尾部携带 PrevAct；
//   - appoint_fate_npc 仅接受 1 字节 npc_id，追加 PrevAct 会被静默丢弃；
//   - 猎命师列表中只有当前已解锁的猎命师可指定，其余 id 返回 INVALID_FATE_NPC_ID(12)。
package protocol

import "fmt"

const (
	// ActionIDFateGetNPC 查询猎命师列表 (Module 22, Action 0 -> 0x00160000)
	ActionIDFateGetNPC uint32 = 0x00160000
	// ActionIDFateTempList 查询临时命格背包 (Module 22, Action 1 -> 0x00160001)
	ActionIDFateTempList uint32 = 0x00160001
	// ActionIDFatePickup 领取临时命格 (Module 22, Action 2 -> 0x00160002)
	ActionIDFatePickup uint32 = 0x00160002
	// ActionIDFateSellTemp 出售临时命格 (Module 22, Action 3 -> 0x00160003)
	ActionIDFateSellTemp uint32 = 0x00160003
	// ActionIDFateAppointNPC 指定猎命师 (Module 22, Action 9 -> 0x00160009)
	ActionIDFateAppointNPC uint32 = 0x00160009
	// ActionIDFateMingGongInfo 查询命宫信息 (Module 22, Action 31 -> 0x0016001F)
	ActionIDFateMingGongInfo uint32 = 0x0016001F
	// ActionIDFateExchangeMingGongScrap 购买命宫碎片 (Module 22, Action 34 -> 0x00160022)
	ActionIDFateExchangeMingGongScrap uint32 = 0x00160022
)

// 猎命业务结果码 (Mod_Fate_Base)。
const (
	// FateHuntResultSuccess 成功
	FateHuntResultSuccess uint8 = 0
	// FateHuntResultBagFull 命格背包已满
	FateHuntResultBagFull uint8 = 1
	// FateHuntResultNotEnoughCoin 铜钱不足
	FateHuntResultNotEnoughCoin uint8 = 14
	// FateHuntResultInvalidFateNPCID 猎命师编号无效/未解锁
	FateHuntResultInvalidFateNPCID uint8 = 12
	// FateHuntResultFullTempBag 猎命临时背包已满 (需先领取临时命格)
	FateHuntResultFullTempBag uint8 = 13
	// FateHuntResultNoEnoughBags 命格格子不足
	FateHuntResultNoEnoughBags uint8 = 30
	// FateHuntResultFatePackFull 命格背包已满
	FateHuntResultFatePackFull uint8 = 33
	// FateHuntResultLimitNum 兑换次数已达上限
	FateHuntResultLimitNum uint8 = 42
)

// FateHunter 表示猎命师列表中的一位猎命师。
type FateHunter struct {
	// NpcID 猎命师编号
	NpcID uint8
	// Status 状态 (1 表示当前已激活)
	Status uint8
	// CanBuyTimer 可购买次数计数
	CanBuyTimer uint8
	// MaxBuyTimes 最大购买次数
	MaxBuyTimes uint8
	// BuyPrice 购买价格
	BuyPrice int16
}

// FateHunterPanel 表示猎命师面板。
type FateHunterPanel struct {
	// FreeAppointTimes 剩余免费指定次数
	FreeAppointTimes uint8
	// Hunters 猎命师列表
	Hunters []FateHunter
	// Tail 面板尾字段 (线上固定为 100，含义未明)
	Tail int32
}

// AppointFateResult 表示指定猎命师的结算结果。
type AppointFateResult struct {
	// Result 结果码
	Result uint8
	// FateID 获得的命格编号
	FateID int16
	// NpcID 服务端确认的猎命师编号
	NpcID uint8
	// TempFateID 临时命格唯一编号
	TempFateID int64
}

// TempFate 表示临时命格背包中的一件命格 (22/1 回包条目)。
type TempFate struct {
	// TempFateID 临时命格唯一编号 (22/2 领取时使用)
	TempFateID int64
	// FateID 命格字典编号
	FateID int16
}

// FatePickupResult 表示领取临时命格的结算结果 (22/2)。
type FatePickupResult struct {
	// Result 结果码 (0=成功；1/30/33=命格背包已满)
	Result uint8
	// ItemIDs 领取后服务端返回的命格实例编号列表
	ItemIDs []int64
}

// MingGongInfo 表示命宫信息。
type MingGongInfo struct {
	// MingGong 当前命宫等级
	MingGong int32
	// Scrap 命宫碎片持有数量
	Scrap int32
	// ExchangeTimes 今日剩余兑换次数
	ExchangeTimes int32
}

// MingGongExchangeResult 表示命宫碎片购买结果。
type MingGongExchangeResult struct {
	// Result 结果码
	Result uint8
	// Scrap 交易后的命宫碎片数量
	Scrap int32
}

// BuildFateGetNPCPacket 构造猎命师列表查询封包。
//
// 官方 request 为空，但线上服务端要求尾部携带 PrevAct，因此载荷固定为 4 字节，
// 由会话层用最近一次动作号覆盖。
func BuildFateGetNPCPacket() *Packet {
	pkt := NewPacket(ActionIDFateGetNPC, []byte{0, 0, 0, 0})
	pkt.HasPrevAct = true
	return pkt
}

// BuildFateAppointNPCPacket 构造指定猎命师封包 (仅 1 字节 npc_id)。
func BuildFateAppointNPCPacket(npcID uint8) *Packet {
	return NewPacket(ActionIDFateAppointNPC, []byte{npcID})
}

// BuildFateTempListPacket 构造临时命格背包查询封包 (22/1)。
// 官方请求为空载荷；本服对 22 模块各动作的尾链要求不一致，调用方在无回包时
// 可改用 BuildFateTempListPacketRaw 的无尾链形态重试。
func BuildFateTempListPacket() *Packet {
	pkt := NewPacket(ActionIDFateTempList, []byte{0, 0, 0, 0})
	pkt.HasPrevAct = true
	return pkt
}

// BuildFateTempListPacketRaw 构造不带 PrevAct 尾链的临时命格查询 (22/1)。
func BuildFateTempListPacketRaw() *Packet {
	return NewPacket(ActionIDFateTempList, nil)
}

// BuildFatePickupIDsPacket 构造批量领取临时命格封包 (22/2)。
//
// 官方抓包 (/tmp/fate.pcapng)：
//
//	[Uint16 count][count × Int64 tempFateId][Uint32 PrevAct]
//
// PrevAct 为最近一次 22/31 get_ming_gong_info 的响应锚点 (0x0016001F)。
// 历史实现漏掉 Uint16 前缀时，服务端把 ID 高 16 位当成 count=0，返回
// SUCCESS + 空 gridList 且不领取；数组前缀但无尾链则被静默丢弃。
func BuildFatePickupIDsPacket(ids []int64, prevAct uint32) *Packet {
	w := NewWriter()
	w.WriteUint16(uint16(len(ids)))
	for _, id := range ids {
		w.WriteInt64(id)
	}
	if prevAct == 0 {
		return NewPacket(ActionIDFatePickup, w.Bytes())
	}
	return NewPacketWithExplicitPrevAct(ActionIDFatePickup, w.Bytes(), prevAct)
}

// BuildFatePickupPacket 单条领取入口；22/2 的线格式是数组，单条同样带 count 前缀。
func BuildFatePickupPacket(tempFateID int64, withPrevAct bool) *Packet {
	prev := uint32(0)
	if withPrevAct {
		prev = ActionIDFateMingGongInfo
	}
	return BuildFatePickupIDsPacket([]int64{tempFateID}, prev)
}

// ParseFateTempList 解析临时命格背包回包 (22/1)。
// 官方线格式: Uint16 count, 随后 count × [Int64 tempFateId][Int16 fateId]。
func ParseFateTempList(payload []byte) ([]TempFate, error) {
	r := NewReader(payload)
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("临时命格数量读取失败: %w", err)
	}
	out := make([]TempFate, 0, n)
	for i := 0; i < int(n); i++ {
		var tf TempFate
		if tf.TempFateID, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("临时命格[%d]编号读取失败: %w", i, err)
		}
		if tf.FateID, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("临时命格[%d]命格编号读取失败: %w", i, err)
		}
		out = append(out, tf)
	}
	return out, nil
}

// ParseFatePickupResult 解析领取临时命格回包 (22/2)。
// 官方线格式: Uint8 result, 可选 [Uint16 count + count × Int64 命格实例编号]。
func ParseFatePickupResult(payload []byte) (*FatePickupResult, error) {
	r := NewReader(payload)
	res := &FatePickupResult{}
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("领取临时命格结果码读取失败: %w", err)
	}
	if r.Remaining() >= 2 {
		n, cErr := r.ReadUint16()
		if cErr != nil {
			return nil, fmt.Errorf("领取临时命格实例数量读取失败: %w", cErr)
		}
		for i := 0; i < int(n); i++ {
			id, idErr := r.ReadInt64()
			if idErr != nil {
				return nil, fmt.Errorf("领取临时命格实例[%d]读取失败: %w", i, idErr)
			}
			res.ItemIDs = append(res.ItemIDs, id)
		}
	}
	return res, nil
}

// BuildFateMingGongInfoPacket 构造命宫信息查询封包 (需携带 PrevAct)。
func BuildFateMingGongInfoPacket() *Packet {
	pkt := NewPacket(ActionIDFateMingGongInfo, []byte{0, 0, 0, 0})
	pkt.HasPrevAct = true
	return pkt
}

// BuildFateExchangeMingGongScrapPacket 构造购买命宫碎片封包。
func BuildFateExchangeMingGongScrapPacket(num int32) *Packet {
	w := NewWriter()
	w.WriteInt32(num)
	return NewPacket(ActionIDFateExchangeMingGongScrap, w.Bytes())
}

// ParseFateHunterPanel 解析猎命师列表回包。
func ParseFateHunterPanel(payload []byte) (*FateHunterPanel, error) {
	r := NewReader(payload)
	free, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("猎命师免费次数读取失败: %w", err)
	}
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("猎命师数量读取失败: %w", err)
	}
	panel := &FateHunterPanel{
		FreeAppointTimes: free,
		Hunters:          make([]FateHunter, 0, n),
	}
	for i := 0; i < int(n); i++ {
		var hunter FateHunter
		if hunter.NpcID, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("猎命师[%d]编号读取失败: %w", i, err)
		}
		if hunter.Status, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("猎命师[%d]状态读取失败: %w", i, err)
		}
		if hunter.CanBuyTimer, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("猎命师[%d]可购买计数读取失败: %w", i, err)
		}
		if hunter.MaxBuyTimes, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("猎命师[%d]最大购买次数读取失败: %w", i, err)
		}
		if hunter.BuyPrice, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("猎命师[%d]价格读取失败: %w", i, err)
		}
		panel.Hunters = append(panel.Hunters, hunter)
	}
	if panel.Tail, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("猎命师面板尾字段读取失败: %w", err)
	}
	return panel, nil
}

// ParseFateAppointResult 解析指定猎命师回包。
func ParseFateAppointResult(payload []byte) (*AppointFateResult, error) {
	r := NewReader(payload)
	var res AppointFateResult
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("猎命结果码读取失败: %w", err)
	}
	if res.FateID, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("猎命命格编号读取失败: %w", err)
	}
	if res.NpcID, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("猎命师编号读取失败: %w", err)
	}
	if res.TempFateID, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("临时命格编号读取失败: %w", err)
	}
	return &res, nil
}

// ParseFateMingGongInfo 解析命宫信息回包。
func ParseFateMingGongInfo(payload []byte) (*MingGongInfo, error) {
	r := NewReader(payload)
	var info MingGongInfo
	var err error
	if info.MingGong, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("命宫等级读取失败: %w", err)
	}
	if info.Scrap, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("命宫碎片数量读取失败: %w", err)
	}
	if info.ExchangeTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("命宫碎片兑换次数读取失败: %w", err)
	}
	return &info, nil
}

// ParseFateMingGongExchangeResult 解析命宫碎片购买回包。
func ParseFateMingGongExchangeResult(payload []byte) (*MingGongExchangeResult, error) {
	r := NewReader(payload)
	var res MingGongExchangeResult
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("命宫碎片兑换结果码读取失败: %w", err)
	}
	if res.Scrap, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("命宫碎片余额读取失败: %w", err)
	}
	return &res, nil
}

// BuildFateHunterPanelResultPacket 构造猎命师面板回包，供离线 mock 与单测使用。
func BuildFateHunterPanelResultPacket(panel FateHunterPanel) *Packet {
	w := NewWriter()
	w.WriteUint8(panel.FreeAppointTimes)
	w.WriteUint16(uint16(len(panel.Hunters)))
	for _, hunter := range panel.Hunters {
		w.WriteUint8(hunter.NpcID)
		w.WriteUint8(hunter.Status)
		w.WriteUint8(hunter.CanBuyTimer)
		w.WriteUint8(hunter.MaxBuyTimes)
		w.WriteInt16(hunter.BuyPrice)
	}
	w.WriteInt32(panel.Tail)
	return NewPacket(ActionIDFateGetNPC, w.Bytes())
}

// BuildFateAppointResultPacket 构造指定猎命师回包，供离线 mock 与单测使用。
func BuildFateAppointResultPacket(res AppointFateResult) *Packet {
	w := NewWriter()
	w.WriteUint8(res.Result)
	w.WriteInt16(res.FateID)
	w.WriteUint8(res.NpcID)
	w.WriteInt64(res.TempFateID)
	return NewPacket(ActionIDFateAppointNPC, w.Bytes())
}

// BuildFateMingGongInfoResultPacket 构造命宫信息回包，供离线 mock 与单测使用。
func BuildFateMingGongInfoResultPacket(info MingGongInfo) *Packet {
	w := NewWriter()
	w.WriteInt32(info.MingGong)
	w.WriteInt32(info.Scrap)
	w.WriteInt32(info.ExchangeTimes)
	return NewPacket(ActionIDFateMingGongInfo, w.Bytes())
}

// BuildFateMingGongExchangeResultPacket 构造命宫碎片购买回包，供离线 mock 与单测使用。
func BuildFateMingGongExchangeResultPacket(res MingGongExchangeResult) *Packet {
	w := NewWriter()
	w.WriteUint8(res.Result)
	w.WriteInt32(res.Scrap)
	return NewPacket(ActionIDFateExchangeMingGongScrap, w.Bytes())
}

// BuildFateTempListResultPacket 构造临时命格背包回包，供离线 mock 与单测使用。
func BuildFateTempListResultPacket(fates []TempFate) *Packet {
	w := NewWriter()
	w.WriteUint16(uint16(len(fates)))
	for _, tf := range fates {
		w.WriteInt64(tf.TempFateID)
		w.WriteInt16(tf.FateID)
	}
	return NewPacket(ActionIDFateTempList, w.Bytes())
}

// BuildFatePickupResultPacket 构造领取临时命格回包，供离线 mock 与单测使用。
func BuildFatePickupResultPacket(res FatePickupResult) *Packet {
	w := NewWriter()
	w.WriteUint8(res.Result)
	w.WriteUint16(uint16(len(res.ItemIDs)))
	for _, id := range res.ItemIDs {
		w.WriteInt64(id)
	}
	return NewPacket(ActionIDFatePickup, w.Bytes())
}

// FateResultText 返回猎命业务结果码文本 (仅常用码)。
func FateResultText(code uint8) string {
	switch code {
	case FateHuntResultSuccess:
		return "成功"
	case FateHuntResultBagFull, FateHuntResultFatePackFull:
		return "命格背包已满"
	case FateHuntResultNoEnoughBags:
		return "命格格子不足"
	case FateHuntResultFullTempBag:
		return "临时命格背包已满"
	case FateHuntResultInvalidFateNPCID:
		return "猎命师编号无效"
	case FateHuntResultNotEnoughCoin:
		return "铜钱不足"
	case FateHuntResultLimitNum:
		return "次数已达上限"
	default:
		return "未知结果码"
	}
}
