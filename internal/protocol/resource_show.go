package protocol

import "fmt"

// 资源总览协议 (Mod_ResourceShow_Base, Module 556)。
//
// 依据 2026 官方 Main.swf (Mod_ResourceShow_Base / ResourceShowData / ResourceShowView / ResourceTypeData):
//   - 556/1 (0x022C0001) get_panel_info: request=[]  response=[[Int item_id, Int item_num, Int is_fun_open]]
//
// 该协议走主服连接 (SOCKETCOMMON = 0)，纯只读查询，严守 0 元宝红线。
const (
	ActionIDResourceShowPanel uint32 = 0x022C0001 // Mod 556, Act 1
)

// ResourceShowEntry 表示 Mod 556/1 返回的单项资源实时库存与功能开放状态。
type ResourceShowEntry struct {
	ItemID    int32
	ItemNum   int32
	IsFunOpen bool
}

// BuildResourceShowPanelPacket 构造 Mod 556/1 (get_panel_info) 请求包。
func BuildResourceShowPanelPacket() *Packet {
	return NewPacket(ActionIDResourceShowPanel, nil)
}

// ParseResourceShowPanelResponse 解析 Mod 556/1 (get_panel_info) 回包。
func ParseResourceShowPanelResponse(payload []byte) ([]ResourceShowEntry, error) {
	r := NewReader(payload)
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("resource_show: read len: %w", err)
	}
	out := make([]ResourceShowEntry, 0, n)
	for i := 0; i < int(n); i++ {
		itemID, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("resource_show[%d]: read item_id: %w", i, err)
		}
		itemNum, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("resource_show[%d]: read item_num: %w", i, err)
		}
		funOpen, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("resource_show[%d]: read is_fun_open: %w", i, err)
		}
		out = append(out, ResourceShowEntry{
			ItemID:    itemID,
			ItemNum:   itemNum,
			IsFunOpen: funOpen != 0,
		})
	}
	return out, nil
}
