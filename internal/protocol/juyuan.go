package protocol

import (
	"fmt"
	"math"
)

// 聚元系统 (Mod 247, Act 0: Mod_Juyuan_Base.get_info) 100% 只读查询协议。
// 严格对齐 Main.swf JuYuanData + fly_ju_yuan.swf + fly_mc_equip.swf。
const (
	ActionIDJuYuanGetInfo uint32 = 0x00F70000 // 247/0

	// Mod_Juyuan_Base: TRUE=0, FALSE=1, REPLACE=2
	JuYuanFlagTrue    uint8 = 0
	JuYuanFlagFalse   uint8 = 1
	JuYuanFlagReplace uint8 = 2

	juYuanPendingHealthBonus int32 = 10000
)

// JuYuanRoleEntry 表示 247/0 role_list 中的伙伴条目。
type JuYuanRoleEntry struct {
	PlayerRoleID    int32
	RoleID          int16
	PlayerRoleLevel int16
	SuitEquipID     int16
	IsDeploy        uint8
}

// JuYuanSpiritEntry 表示 247/0 data_list 中的单枚聚元精魄。
type JuYuanSpiritEntry struct {
	ID                int32
	PlayerRoleID      int32 // >0 表示已装备到对应伙伴，0 表示未装备
	Level             int8  // 精魄阶数 1..20（一阶精魄..二十阶精魄）
	WuLiEquipCount    int32 // 本阶已激活武力元石数 (0..5)
	FaShuEquipCount   int32 // 本阶已激活法术元石数 (0..5)
	JueJiEquipCount   int32 // 本阶已激活绝技元石数 (0..5)
	WuLiPlus          int32 // 武力基础数值加成
	FaShuPlus         int32 // 法术基础数值加成
	JueJiPlus         int32 // 绝技基础数值加成
	HealthPlus        int32 // 生命原始数值加成
	CompleteFlag      uint8 // 0=TRUE(本阶已完成升阶), 1=FALSE
	VitalityLevel     int32 // 元气炼化等级 (0..15)
	HighVitalityLevel int32 // 高阶元气炼化等级 (0..15, 十三阶精魄开启)
}

// EffectiveHealthPlus 对齐 JuYuanData.parseData:
// 若三系元石均已满 5 颗且尚未点击升阶完成 (complete_flag != 0)，客户端扣除尚未生效的 10000 生命。
func (e JuYuanSpiritEntry) EffectiveHealthPlus() int32 {
	if e.WuLiEquipCount == 5 && e.FaShuEquipCount == 5 && e.JueJiEquipCount == 5 && e.CompleteFlag != JuYuanFlagTrue {
		if e.HealthPlus >= juYuanPendingHealthBonus {
			return e.HealthPlus - juYuanPendingHealthBonus
		}
		return 0
	}
	return e.HealthPlus
}

// TotalAddRate 对齐 JuYuanData.parseData:
// VitalityType.getLevelObject(vitality_level).add_rate + HighVitalityType.getLevelObject(high_vitality_level).add_rate。
func (e JuYuanSpiritEntry) TotalAddRate() int32 {
	return JuYuanVitalityAddRate(e.VitalityLevel) + JuYuanVitalityAddRate(e.HighVitalityLevel)
}

// JuYuanInfoResponse 表示 247/0 (Mod_Juyuan_Base.get_info) 回包。
type JuYuanInfoResponse struct {
	Roles      []JuYuanRoleEntry
	Spirits    []JuYuanSpiritEntry
	WuLiCount  int32 // 背包武力元气丹数
	FaShuCount int32 // 背包法术元气丹数
	JueJiCount int32 // 背包绝技元气丹数
}

// BuildJuYuanGetInfoPacket 构造 247/0 只读查询包。
func BuildJuYuanGetInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDJuYuanGetInfo, nil)
}

// ParseJuYuanGetInfoResponse 解析 247/0 回包:
// [[[Int,Short,Short,Short,UByte]], [[Int,Int,Byte,Int,Int,Int,Int,Int,Int,Int,UByte,Int,Int]], Int, Int, Int]
func ParseJuYuanGetInfoResponse(payload []byte) (*JuYuanInfoResponse, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &JuYuanInfoResponse{}

	roleCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.Roles = make([]JuYuanRoleEntry, 0, roleCnt)
	for i := 0; i < int(roleCnt); i++ {
		var role JuYuanRoleEntry
		if role.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if role.RoleID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if role.PlayerRoleLevel, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if role.SuitEquipID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if role.IsDeploy, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		res.Roles = append(res.Roles, role)
	}

	spCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.Spirits = make([]JuYuanSpiritEntry, 0, spCnt)
	for i := 0; i < int(spCnt); i++ {
		var sp JuYuanSpiritEntry
		if sp.ID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.Level, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if sp.WuLiEquipCount, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.FaShuEquipCount, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.JueJiEquipCount, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.WuLiPlus, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.FaShuPlus, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.JueJiPlus, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.HealthPlus, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.CompleteFlag, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if sp.VitalityLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if sp.HighVitalityLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.Spirits = append(res.Spirits, sp)
	}

	if res.WuLiCount, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.FaShuCount, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.JueJiCount, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return res, nil
}

// JuYuanVitalityAddRate 对齐 Main.swf VitalityType.LevelArr 与 HighVitalityType.LevelArr（两者完全一致，Lv.1..15）。
var juYuanVitalityRates = []int32{
	0,  // placeholder index 0
	0,  // Lv.1
	2,  // Lv.2
	4,  // Lv.3
	6,  // Lv.4
	8,  // Lv.5
	10, // Lv.6
	14, // Lv.7
	18, // Lv.8
	22, // Lv.9
	26, // Lv.10
	30, // Lv.11
	35, // Lv.12
	40, // Lv.13
	45, // Lv.14
	50, // Lv.15
}

func JuYuanVitalityAddRate(lv int32) int32 {
	if lv <= 0 {
		return 0
	}
	if int(lv) >= len(juYuanVitalityRates) {
		return juYuanVitalityRates[len(juYuanVitalityRates)-1]
	}
	return juYuanVitalityRates[lv]
}

// JuYuanStageName 对齐 fly_ju_yuan.swf FlyJuYuanLang.DetailInfoLevel1..20。
var juYuanStageNames = []string{
	"",
	"一阶精魄", "二阶精魄", "三阶精魄", "四阶精魄", "五阶精魄",
	"六阶精魄", "七阶精魄", "八阶精魄", "九阶精魄", "十阶精魄",
	"十一阶精魄", "十二阶精魄", "十三阶精魄", "十四阶精魄", "十五阶精魄",
	"十六阶精魄", "十七阶精魄", "十八阶精魄", "十九阶精魄", "二十阶精魄",
}

func JuYuanStageName(level int8) string {
	if level >= 1 && int(level) < len(juYuanStageNames) {
		return juYuanStageNames[level]
	}
	if level <= 0 {
		return "未激活精魄"
	}
	return fmt.Sprintf("%d阶精魄", level)
}

// JuYuanVitalityExtra 对齐 fly_mc_equip.swf: Math.ceil(base * rate / 100)。
func JuYuanVitalityExtra(base, rate int32) int32 {
	if base <= 0 || rate <= 0 {
		return 0
	}
	return int32(math.Ceil(float64(base) * float64(rate) / 100.0))
}

// FormatJuYuanBonus 格式化单条聚元属性加成，对齐游戏内「武力 +260 (+130)」格式。
func FormatJuYuanBonus(label string, base, rate int32) string {
	if extra := JuYuanVitalityExtra(base, rate); extra > 0 {
		return fmt.Sprintf("%s +%d (+%d)", label, base, extra)
	}
	return fmt.Sprintf("%s +%d", label, base)
}
