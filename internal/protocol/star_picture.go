// Package protocol 提供法力星图 (Mod_StarPicture_Base, Module 485) 协议编解码。
//
// 依据官方 Main.swf com.protocols.Mod_StarPicture_Base：
//   - 485/0 get_info    req=[]  resp=[6×Int32, [[Short,Int32,Int32,Short]] award_list, 4×Byte]
//   - 485/1 divination  req=[]  resp=[UByte result]
//   - 485/5 gain_award  req=[]  resp=[UByte result, [[Int32 item_id, Int32 item_count]]]
//
// @author Ateng
// @since 2026-11-07
package protocol

import (
	"fmt"
)

// 法力星图业务结果码 (对齐官方 Mod_StarPicture_Base)。
const (
	StarPictureResultSuccess         uint8 = 0 // SUCCEED 成功
	StarPictureResultNotEnoughCount  uint8 = 1 // NOT_ENOUGH_COUNT 次数不足
	StarPictureResultNotEnoughIngot  uint8 = 2 // NOT_ENOUGH_INGOT 元宝不足
	StarPictureResultFailed          uint8 = 3 // FAILED 失败
	StarPictureResultHasLocked       uint8 = 4 // HAS_LOCKED 已锁定
	StarPictureResultHasNotLocked    uint8 = 5 // HAS_NOT_LOCKED 未锁定
	StarPictureResultNotEnoughDaoyun uint8 = 6 // NOT_ENOUGH_DAO_YUAN 道缘不足
	StarPictureResultPackFull        uint8 = 7 // PACK_FULL 背包已满
	StarPictureResultNotEnoughChip   uint8 = 8 // NOT_ENOUGH_CHIP 碎片不足
	StarPictureResultHasMagicArray   uint8 = 9 // HAS_MAGIC_ARRAR 已激活法阵
)

// StarPictureAward 面板中待领取的单格占星奖励。
type StarPictureAward struct {
	ID        int16
	ItemID    int32
	ItemCount int32
	IsLocked  int16
}

// StarPictureGainAwardItem 485/5 gain_award 返回的已领取奖励项。
type StarPictureGainAwardItem struct {
	ItemID    int32
	ItemCount int32
}

// StarPictureInfo 代表法力星图面板状态。
type StarPictureInfo struct {
	// HasDivination 已占星次数
	HasDivination int32
	// FreeDivination 当日免费占星总额度（工作日=1，周末/幸运日=2，占星后不递减）
	FreeDivination int32
	// IngotDivination 剩余元宝占星次数 (自动化永不使用)
	IngotDivination int32
	// ChipCount 星图碎片数量
	ChipCount int32
	// ResetCount 剩余重置次数
	ResetCount int32
	// CurDeployLevel 当前阵位等级
	CurDeployLevel int32
	// Awards 当前占星产出、尚未调用 485/5 gain_award 领取的奖励列表
	Awards []StarPictureAward
}

// BuildStarPictureInfoPacket 构造查询法力星图面板封包 (Module 485, Action 0)。
//
// 官方 Mod_StarPicture_Base.get_info 为空载荷请求，不携带 PrevAct（保留参数签名兼容旧调用方）。
func BuildStarPictureInfoPacket(_ uint32) (*Packet, error) {
	return NewPacket(ActionIDStarPictureInfo, nil), nil
}

// ParseStarPictureInfoResult 解析法力星图面板回包 (485/0)。
func ParseStarPictureInfoResult(payload []byte) (*StarPictureInfo, error) {
	if len(payload) < 24 {
		return nil, fmt.Errorf("%w: payload too short for star picture info (%dB)", ErrInvalidPayload, len(payload))
	}
	r := NewReader(payload)
	fields := make([]int32, 6)
	for i := range fields {
		v, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("%w: failed to read star picture field #%d: %v", ErrInvalidPayload, i, err)
		}
		fields[i] = v
	}
	out := &StarPictureInfo{
		HasDivination:   fields[0],
		FreeDivination:  fields[1],
		IngotDivination: fields[2],
		ChipCount:       fields[3],
		ResetCount:      fields[4],
		CurDeployLevel:  fields[5],
	}
	if r.Remaining() >= 2 {
		cnt, err := r.ReadUint16()
		if err == nil && cnt > 0 {
			awards := make([]StarPictureAward, 0, cnt)
			for i := 0; i < int(cnt); i++ {
				id, e1 := r.ReadInt16()
				itemID, e2 := r.ReadInt32()
				itemCnt, e3 := r.ReadInt32()
				locked, e4 := r.ReadInt16()
				if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
					break
				}
				awards = append(awards, StarPictureAward{
					ID:        id,
					ItemID:    itemID,
					ItemCount: itemCnt,
					IsLocked:  locked,
				})
			}
			out.Awards = awards
		}
	}
	return out, nil
}

// BuildStarPictureInfoResultPacket 构造法力星图面板回包 (测试与 Mock 服务端使用)。
func BuildStarPictureInfoResultPacket(info StarPictureInfo) *Packet {
	w := NewWriter()
	w.WriteInt32(info.HasDivination)
	w.WriteInt32(info.FreeDivination)
	w.WriteInt32(info.IngotDivination)
	w.WriteInt32(info.ChipCount)
	w.WriteInt32(info.ResetCount)
	w.WriteInt32(info.CurDeployLevel)
	w.WriteUint16(uint16(len(info.Awards)))
	for _, a := range info.Awards {
		w.WriteInt16(a.ID)
		w.WriteInt32(a.ItemID)
		w.WriteInt32(a.ItemCount)
		w.WriteInt16(a.IsLocked)
	}
	w.WriteBytes([]byte{0, 0, 0, 0}) // 尾部标记
	return NewPacket(ActionIDStarPictureInfo, w.Bytes())
}

// BuildStarPictureDivinationPacket 构造免费占星请求封包 (Module 485, Action 1，空载荷)。
func BuildStarPictureDivinationPacket(_ uint32) (*Packet, error) {
	return NewPacket(ActionIDStarPictureDivination, nil), nil
}

// ParseStarPictureDivinationResult 解析占星结果码 (485/1)。
func ParseStarPictureDivinationResult(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("%w: failed to read divination result: %v", ErrInvalidPayload, err)
	}
	return code, nil
}

// BuildStarPictureGainAwardPacket 构造领取法力星图占星奖励请求封包 (Module 485, Action 5，空载荷)。
func BuildStarPictureGainAwardPacket() *Packet {
	return NewPacket(ActionIDStarPictureGainAward, nil)
}

// ParseStarPictureGainAwardResult 解析领取占星奖励回包 (485/5)。
func ParseStarPictureGainAwardResult(payload []byte) (uint8, []StarPictureGainAwardItem, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, nil, fmt.Errorf("%w: failed to read gain_award result: %v", ErrInvalidPayload, err)
	}
	var items []StarPictureGainAwardItem
	if r.Remaining() >= 2 {
		cnt, err := r.ReadUint16()
		if err == nil && cnt > 0 {
			items = make([]StarPictureGainAwardItem, 0, cnt)
			for i := 0; i < int(cnt); i++ {
				iid, e1 := r.ReadInt32()
				num, e2 := r.ReadInt32()
				if e1 != nil || e2 != nil {
					break
				}
				items = append(items, StarPictureGainAwardItem{ItemID: iid, ItemCount: num})
			}
		}
	}
	return code, items, nil
}
