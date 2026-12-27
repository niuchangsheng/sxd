package protocol

import "fmt"

// ActionIDDragonBallLongPanPanel 查询龙珠副盘（龙盘，8 回合每回合第 2 颗龙珠槽位）111/32。
const ActionIDDragonBallLongPanPanel uint32 = 0x006F0020

// DragonBallLongPanGrid 表示 111/32 long_pan_grid_list 中单个龙盘槽位（对应第 1..8 回合第 2 颗龙珠）。
type DragonBallLongPanGrid struct {
	GridID   int32
	IsUnlock int32
	Ball     *DragonBall // nil 表示该槽未装备龙珠
	IsActive int32
}

// DragonBallLongPanResp 表示 111/32 long_pan_panel 响应。
type DragonBallLongPanResp struct {
	Result             uint8
	Grids              []DragonBallLongPanGrid
	CanEquipNum        int32
	UseXingGuangDian   int32
	XingGuangDianLimit int32
}

// BuildDragonBallLongPanPacket 构造 111/32 (Mod_Dragonball_Base.long_pan_panel) 只读查询包。
func BuildDragonBallLongPanPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDDragonBallLongPanPanel, nil)
}

// ParseDragonBallLongPanResponse 解析 111/32 long_pan_panel 响应。
// Wire: [UByte(result),
//        [[Int(grid_id), Int(is_unlock),
//          [[Int(player_dragonball_id), Short(dragonball_id), Byte(level), Byte(read_level),
//            Int(exp), Byte×4(merge counts), Int(is_locked), Int(grade)]],
//          Int(is_active)]],
//        Int(can_equip_num), Int(use_xing_guang_dian), Int(xing_guang_dian_limit)]
func ParseDragonBallLongPanResponse(payload []byte) (*DragonBallLongPanResp, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	out := &DragonBallLongPanResp{}
	var err error
	if out.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("dragonball 111/32 result: %w", err)
	}
	if r.Remaining() < 2 {
		return out, nil
	}
	gLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("dragonball 111/32 grids len: %w", err)
	}
	out.Grids = make([]DragonBallLongPanGrid, 0, gLen)
	for i := 0; i < int(gLen); i++ {
		var g DragonBallLongPanGrid
		if g.GridID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("dragonball 111/32 grid[%d] grid_id: %w", i, err)
		}
		if g.IsUnlock, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("dragonball 111/32 grid[%d] is_unlock: %w", i, err)
		}
		bLen, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball len: %w", i, err)
		}
		for bi := 0; bi < int(bLen); bi++ {
			pid, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball pid: %w", i, err)
			}
			dbID, err := r.ReadInt16()
			if err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball id: %w", i, err)
			}
			lv, err := r.ReadUint8()
			if err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball lv: %w", i, err)
			}
			readLv, err := r.ReadUint8()
			if err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball read_lv: %w", i, err)
			}
			exp, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball exp: %w", i, err)
			}
			if _, err := r.ReadBytes(4); err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball merge: %w", i, err)
			}
			if _, err := r.ReadInt32(); err != nil { // is_locked
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball locked: %w", i, err)
			}
			grade, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("dragonball 111/32 grid[%d] ball grade: %w", i, err)
			}
			if bi == 0 && dbID > 0 {
				g.Ball = &DragonBall{
					PlayerDragonBallID: pid,
					ItemID:             dbID,
					Level:              lv,
					ReadLevel:          readLv,
					Exp:                exp,
					Grade:              grade,
					Position:           int16(g.GridID),
				}
			}
		}
		if g.IsActive, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("dragonball 111/32 grid[%d] is_active: %w", i, err)
		}
		out.Grids = append(out.Grids, g)
	}
	if r.Remaining() >= 12 {
		out.CanEquipNum, _ = r.ReadInt32()
		out.UseXingGuangDian, _ = r.ReadInt32()
		out.XingGuangDianLimit, _ = r.ReadInt32()
	}
	return out, nil
}
