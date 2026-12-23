// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化与反序列化。
//
// 本文件实现官方通天道场协议 (Mod_SkyPalace_Base, Module 646 / 0x0286)。
// 依据官方 Main.swf 反编译的 com.protocols.Mod_SkyPalace_Base 与 com.datas.SkyPalaceData：
//   - main_panel_info Act 1  -> 0x02860001  查询通天道场主面板（境界阶/重数、修为、成功率、鸿蒙紫气、元神恢复冷却等 32 字段）
//   - break_through   Act 2  -> 0x02860002  突破境界（消耗鸿蒙紫气，0 元宝；失败进入 recover_time 冷却）
//   - close_panel     Act 23 -> 0x02860017  关闭道场面板
//
// 安全红线：本文件故意不封装渡劫 (Act 3 begin_crossing) 与任何元宝/加速消费接口
// (Act 15 quick_recovery / Act 19 call_back_times / Act 20 supplement_tran_times)。
package protocol

import "fmt"

const (
	// ModuleSkyPalace 通天道场模块编号 (0x0286)。
	ModuleSkyPalace uint16 = 646
)

// 通天道场动作编号 (Mod_SkyPalace_Base)。
const (
	// ActionIDSkyPalaceMainPanel 查询通天道场主面板 (Action 1 -> 0x02860001)。
	ActionIDSkyPalaceMainPanel uint32 = 0x02860001
	// ActionIDSkyPalaceBreakThrough 突破境界 (Action 2 -> 0x02860002)。
	ActionIDSkyPalaceBreakThrough uint32 = 0x02860002
	// ActionIDSkyPalaceClosePanel 关闭通天道场面板 (Action 23 -> 0x02860017)。
	ActionIDSkyPalaceClosePanel uint32 = 0x02860017
)

// Mod_SkyPalace_Base 结果码常量。
const (
	SkyPalaceSuccess              uint8 = 0  // SUCCESS 突破/操作成功
	SkyPalaceFaild                uint8 = 1  // FAILD 一般失败
	SkyPalaceBreakThroughFailed   uint8 = 2  // BREAK_THROUGH_FAILD 突破失败（进入元神恢复冷却，返还一半鸿蒙紫气）
	SkyPalaceNoEnoughConsume      uint8 = 3  // NO_ENOUGTH_CONSUME 鸿蒙紫气不足
	SkyPalaceNotEnoughGodPower    uint8 = 4  // NOT_ENOUGH_GOD_POWER 神力值不足
	SkyPalaceFailed               uint8 = 5  // FAILED 失败
	SkyPalaceIsPracticing         uint8 = 6  // IS_PRACTICING 修炼中
	SkyPalaceIsNotPracticing      uint8 = 7  // IS_NOT_PRACTICING 不在修炼中
	SkyPalaceErrorPos             uint8 = 8  // ERROR_POS 位置错误
	SkyPalaceErrorType            uint8 = 9  // ERROR_TYPE 类型错误
	SkyPalaceNoEnoughMedicine     uint8 = 10 // NO_ENOUGTH_MEDICINE 丹药不足
	SkyPalaceTimesLimit           uint8 = 11 // TIMES_LIMIT 次数不足
	SkyPalaceUseMedicineTimeLimit uint8 = 12 // USE_MEDICINE_TIME_LIMIT 使用时间限制
	SkyPalaceNoEnoughExp          uint8 = 13 // NO_ENOUGTH_EXP 修为不足
	SkyPalaceNoEnoughIngot        uint8 = 14 // NO_ENOUGTH_INGOT 元宝不足
	SkyPalaceItemPackFull         uint8 = 15 // ITEM_PACK_FULL 背包满
)

// SkyPalaceResultText 返回 Mod_SkyPalace_Base 结果码的可读中文说明。
func SkyPalaceResultText(code uint8) string {
	switch code {
	case SkyPalaceSuccess:
		return "成功"
	case SkyPalaceFaild:
		return "失败"
	case SkyPalaceBreakThroughFailed:
		return "突破失败（进入元神恢复冷却）"
	case SkyPalaceNoEnoughConsume:
		return "鸿蒙紫气不足"
	case SkyPalaceNotEnoughGodPower:
		return "神力值不足"
	case SkyPalaceFailed:
		return "操作失败"
	case SkyPalaceIsPracticing:
		return "修炼中"
	case SkyPalaceIsNotPracticing:
		return "不在修炼中"
	case SkyPalaceErrorPos:
		return "位置错误"
	case SkyPalaceErrorType:
		return "类型错误"
	case SkyPalaceNoEnoughMedicine:
		return "修为丹不足"
	case SkyPalaceTimesLimit:
		return "今日次数已达上限"
	case SkyPalaceUseMedicineTimeLimit:
		return "服丹时间受限"
	case SkyPalaceNoEnoughExp:
		return "修为不足"
	case SkyPalaceNoEnoughIngot:
		return "元宝不足"
	case SkyPalaceItemPackFull:
		return "背包已满"
	default:
		return fmt.Sprintf("未知结果码(%d)", code)
	}
}

// SkyPalaceMedicineEntry 通天道场面板返回的修为丹库存项。
type SkyPalaceMedicineEntry struct {
	ItemID int32
	Num    int32
}

// SkyPalacePanel 通天道场主面板响应结构 (Mod 646 / Act 1, 共 32 字段)。
type SkyPalacePanel struct {
	Stage                  int16                    // 1. 境界阶数 (1..57)
	Level                  int8                     // 2. 当前重数
	MaxLevel               int8                     // 3. 当前阶最高重数
	PracticExp             int64                    // 4. 当前修为
	MaxPracticExp          int64                    // 5. 突破/渡劫所需修为
	Speed                  int32                    // 6. 当前挂机修为速度
	NextSpeed              int32                    // 7. 下一重修为速度
	BreakTime              int32                    // 8. 距离满修为剩余秒数
	BreakProb              int32                    // 9. 当前突破成功率 (%)
	MedicineList           []SkyPalaceMedicineEntry // 10. 背包修为丹列表
	Times                  int32                    // 11. 今日已服丹次数
	MaxTimes               int32                    // 12. 今日服丹次数上限
	CanCallBackTimes       int32                    // 13. 可找回服丹次数
	CallBackNeedIngot      int32                    // 14. 找回所需元宝（只读展示，绝不消费）
	GrandTotalExp          int64                    // 15. 累计修为
	TranTimes              int32                    // 16. 传功次数
	MaxTranTimes           int32                    // 17. 传功上限
	SupplementTranTimes    int32                    // 18. 可补充传功次数
	MaxSupplementTranTimes int32                    // 19. 补充传功上限
	SupplementNeedIngot    int32                    // 20. 补充传功元宝（只读展示，绝不消费）
	RecoverTime            int32                    // 21. 突破/渡劫失败后元神恢复剩余冷却秒数 (>0 冷却中)
	RecoverConsume         int32                    // 22. 快速恢复冷却消耗（绝不调用）
	NowConsume             int32                    // 23. 当前拥有的鸿蒙紫气数量
	MedicineRate           int32                    // 24. 服丹倍率
	TranRate               int32                    // 25. 传功倍率
	IsWeekendDiscount      int8                     // 26. 是否周末折扣
	BenchmarkValue         int32                    // 27. 心境基准值
	MindsetBonus           int32                    // 28. 心境加成倍率
	MindsetBonusExp        int64                    // 29. 心境加成修为
	MindsetValue           int32                    // 30. 心境值
	MindsetAwardTimes      int32                    // 31. 心境领奖次数
	UseMedicineTimeLimit   int8                     // 32. 服丹时间限制标记
}

// BuildSkyPalaceMainPanelPacket 构造查询通天道场主面板请求 (646/1)。
func BuildSkyPalaceMainPanelPacket() *Packet {
	return NewPacket(ActionIDSkyPalaceMainPanel, nil)
}

// BuildSkyPalaceBreakThroughPacket 构造通天道场突破境界请求 (646/2)。
func BuildSkyPalaceBreakThroughPacket() *Packet {
	return NewPacket(ActionIDSkyPalaceBreakThrough, nil)
}

// BuildSkyPalaceClosePanelPacket 构造关闭通天道场面板请求 (646/23)。
func BuildSkyPalaceClosePanelPacket() *Packet {
	return NewPacket(ActionIDSkyPalaceClosePanel, nil)
}

// ParseSkyPalaceMainPanel 解析通天道场主面板回包 (646/1)。
func ParseSkyPalaceMainPanel(payload []byte) (*SkyPalacePanel, error) {
	r := NewReader(payload)
	p := &SkyPalacePanel{}
	var err error

	if p.Stage, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: stage: %w", err)
	}
	if p.Level, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: level: %w", err)
	}
	if p.MaxLevel, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: max_level: %w", err)
	}
	if p.PracticExp, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: practic_exp: %w", err)
	}
	if p.MaxPracticExp, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: max_practic_exp: %w", err)
	}
	if p.Speed, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: speed: %w", err)
	}
	if p.NextSpeed, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: next_speed: %w", err)
	}
	if p.BreakTime, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: break_time: %w", err)
	}
	if p.BreakProb, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: break_prob: %w", err)
	}

	medCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("sky_palace panel: medicine_list count: %w", err)
	}
	if medCount > 0 {
		p.MedicineList = make([]SkyPalaceMedicineEntry, 0, medCount)
		for i := 0; i < int(medCount); i++ {
			itemID, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("sky_palace panel: medicine[%d].item_id: %w", i, err)
			}
			num, err := r.ReadInt32()
			if err != nil {
				return nil, fmt.Errorf("sky_palace panel: medicine[%d].num: %w", i, err)
			}
			p.MedicineList = append(p.MedicineList, SkyPalaceMedicineEntry{
				ItemID: itemID,
				Num:    num,
			})
		}
	}

	if p.Times, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: times: %w", err)
	}
	if p.MaxTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: max_times: %w", err)
	}
	if p.CanCallBackTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: can_call_back_times: %w", err)
	}
	if p.CallBackNeedIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: call_back_need_ingot: %w", err)
	}
	if p.GrandTotalExp, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: grand_total_exp: %w", err)
	}
	if p.TranTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: tran_times: %w", err)
	}
	if p.MaxTranTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: max_tran_times: %w", err)
	}
	if p.SupplementTranTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: supplement_tran_times: %w", err)
	}
	if p.MaxSupplementTranTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: max_supplement_tran_times: %w", err)
	}
	if p.SupplementNeedIngot, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: supplement_need_ingot: %w", err)
	}
	if p.RecoverTime, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: recover_time: %w", err)
	}
	if p.RecoverConsume, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: recover_consume: %w", err)
	}
	if p.NowConsume, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: now_consume: %w", err)
	}
	if p.MedicineRate, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: medicine_rate: %w", err)
	}
	if p.TranRate, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: tran_rate: %w", err)
	}
	if p.IsWeekendDiscount, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: is_weekend_discount: %w", err)
	}
	if p.BenchmarkValue, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: benchmark_value: %w", err)
	}
	if p.MindsetBonus, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: mindset_bonus: %w", err)
	}
	if p.MindsetBonusExp, err = r.ReadInt64(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: mindset_bonus_exp: %w", err)
	}
	if p.MindsetValue, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: mindset_value: %w", err)
	}
	if p.MindsetAwardTimes, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: mindset_award_times: %w", err)
	}
	if p.UseMedicineTimeLimit, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("sky_palace panel: use_medicine_time_limit: %w", err)
	}

	return p, nil
}

// ParseSkyPalaceActionCode 解析通天道场单字节结果码回包 (646/2 break_through、646/23 close_panel)。
func ParseSkyPalaceActionCode(payload []byte) (uint8, error) {
	r := NewReader(payload)
	code, err := r.ReadUint8()
	if err != nil {
		return 0, fmt.Errorf("sky_palace action code: %w", err)
	}
	return code, nil
}
