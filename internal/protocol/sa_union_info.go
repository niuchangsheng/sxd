// Package protocol 提供圣盟信息查询协议 (Mod_SaUnion_Base, Module 413)。
//
// 依据官方 Main.swf 反编译 com.protocols.Mod_SaUnion_Base：
//
//	get_player_sa_union_info 413/4 request=[] response=[
//	  Int sa_union_id, String name, Short level, Short rank, Short member_count,
//	  Int exp, Int cur_week_exp, String notice, Int×4 badge, [member...]]
//
// 本文件只解析判定「角色是否已加入圣盟」所需的前 5 个字段，供 419
// 圣盟膜拜判断玩法是否可能可用（未加入圣盟时面板恒为全 0）。
package protocol

import "fmt"

const (
	// ActionIDSaUnionPlayerInfo 玩家圣盟信息 (413/4 -> 0x019D0004)
	ActionIDSaUnionPlayerInfo uint32 = 0x019D0004
)

// SaUnionPlayerInfo 圣盟基本信息（仅判定可用性与诊断）。
type SaUnionPlayerInfo struct {
	SaUnionID   int32
	Name        string
	Level       int16
	Rank        int16
	MemberCount int16
}

// BuildSaUnionPlayerInfoPacket 构造玩家圣盟信息查询封包。
//
// 与 419/1 面板相同，线上对空载荷较敏感：携带 4 字节 PrevAct 作为场景锚点。
func BuildSaUnionPlayerInfoPacket(prevAct uint32) *Packet {
	w := NewWriter()
	w.WriteUint32(prevAct)
	pkt := NewPacket(ActionIDSaUnionPlayerInfo, w.Bytes())
	pkt.HasPrevAct = true
	return pkt
}

// ParseSaUnionPlayerInfo 解析 413/4 回包的前 5 个字段。
func ParseSaUnionPlayerInfo(payload []byte) (*SaUnionPlayerInfo, error) {
	p := DecompressPayloadIfNeeded(payload)
	if len(p) < 4 {
		return nil, fmt.Errorf("圣盟信息回包长度异常: %d", len(p))
	}
	r := NewReader(p)
	info := &SaUnionPlayerInfo{}
	var err error
	if info.SaUnionID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("圣盟信息 sa_union_id: %v", err)
	}
	if info.Name, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("圣盟信息 name: %v", err)
	}
	if info.Level, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("圣盟信息 level: %v", err)
	}
	if info.Rank, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("圣盟信息 rank: %v", err)
	}
	if info.MemberCount, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("圣盟信息 member_count: %v", err)
	}
	return info, nil
}