package protocol

import (
	"fmt"
	"math"
)

// OrangeEquipBaseAttr 表示橙装单条自身属性（基础值 + 品阶加成）。
type OrangeEquipBaseAttr struct {
	Name  string
	Base  int32
	Bonus int32
	Total int32
}

// OrangeEquipWashAttrMeta 描述官方 OrangeEquipmentType.WashRefineAttr 精魄属性定义。
// 来源于 Main.swf com.assist.server.OrangeEquipmentType.WashRefineAttr。
type OrangeEquipWashAttrMeta struct {
	AttrID    int32
	Name      string
	IsPercent bool  // attr_type == 1：服务端按千分比/十分比整数存储，客户端展示为 value/10 + "%"
	MaxValue  int32 // 该条精魄属性官方上限值（用于色阶百分比判定）
}

// OrangeEquipWashColorInfo 表示单条橙装精魄属性的官方色阶判定结果。
// 对齐 Main.swf OrangeEquipmentInfo.getWashRefineAttrColorConfig + OrangeEquipmentType.washRefineAttrColor：
//   - 0%~19%   -> green  (绿)
//   - 20%~49%  -> blue   (蓝)
//   - 50%~64%  -> purple (紫)
//   - 65%~79%  -> red    (红)
//   - 80%~100% -> orange (橙)
type OrangeEquipWashColorInfo struct {
	ColorKey   string // "green" | "blue" | "purple" | "red" | "orange"
	ColorLabel string // "绿" | "蓝" | "紫" | "红" | "橙"
	Rate       int    // ceil(value / max_value * 100)
	IsMax      bool   // value >= max_value
}

// OrangeEquipWashAttrCatalog 收录官方全部 34 种橙装精魄属性元数据。
var OrangeEquipWashAttrCatalog = map[int32]OrangeEquipWashAttrMeta{
	1: {AttrID: 1, Name: "生命", IsPercent: false, MaxValue: 800000},
	2: {AttrID: 2, Name: "普攻", IsPercent: false, MaxValue: 360000},
	3: {AttrID: 3, Name: "普防", IsPercent: false, MaxValue: 360000},
	4: {AttrID: 4, Name: "法攻", IsPercent: false, MaxValue: 360000},
	5: {AttrID: 5, Name: "法防", IsPercent: false, MaxValue: 360000},
	6: {AttrID: 6, Name: "绝攻", IsPercent: false, MaxValue: 360000},
	7: {AttrID: 7, Name: "绝防", IsPercent: false, MaxValue: 360000},
	8: {AttrID: 8, Name: "命中等级", IsPercent: false, MaxValue: 1500},
	9: {AttrID: 9, Name: "挡格等级", IsPercent: false, MaxValue: 1500},
	10: {AttrID: 10, Name: "闪避等级", IsPercent: false, MaxValue: 1500},
	11: {AttrID: 11, Name: "暴击等级", IsPercent: false, MaxValue: 1500},
	13: {AttrID: 13, Name: "破击等级", IsPercent: false, MaxValue: 1500},
	14: {AttrID: 14, Name: "韧性等级", IsPercent: false, MaxValue: 1500},
	15: {AttrID: 15, Name: "必杀等级", IsPercent: false, MaxValue: 1500},
	16: {AttrID: 16, Name: "守护等级", IsPercent: false, MaxValue: 1500},
	24: {AttrID: 24, Name: "先攻值", IsPercent: false, MaxValue: 20000},
	26: {AttrID: 26, Name: "伤害加成", IsPercent: true, MaxValue: 600},
	27: {AttrID: 27, Name: "伤害减免", IsPercent: true, MaxValue: 600},
	28: {AttrID: 28, Name: "绝对伤害", IsPercent: false, MaxValue: 300000},
	35: {AttrID: 35, Name: "忽视神甲", IsPercent: true, MaxValue: 600},
	36: {AttrID: 36, Name: "神甲抵抗", IsPercent: true, MaxValue: 600},
	37: {AttrID: 37, Name: "绝对减伤", IsPercent: false, MaxValue: 300000},
	39: {AttrID: 39, Name: "剩余气势", IsPercent: false, MaxValue: 20},
	44: {AttrID: 44, Name: "反伤减免", IsPercent: true, MaxValue: 250},
	45: {AttrID: 45, Name: "额外生命恢复", IsPercent: true, MaxValue: 250},
	47: {AttrID: 47, Name: "气势抑制", IsPercent: false, MaxValue: 25},
	49: {AttrID: 49, Name: "回合气势恢复", IsPercent: false, MaxValue: 50},
	52: {AttrID: 52, Name: "绝技攻击加成", IsPercent: true, MaxValue: 120},
	53: {AttrID: 53, Name: "绝技防御加成", IsPercent: true, MaxValue: 120},
	54: {AttrID: 54, Name: "普通攻击加成", IsPercent: true, MaxValue: 120},
	55: {AttrID: 55, Name: "普通防御加成", IsPercent: true, MaxValue: 120},
	56: {AttrID: 56, Name: "法术攻击加成", IsPercent: true, MaxValue: 120},
	57: {AttrID: 57, Name: "法术防御加成", IsPercent: true, MaxValue: 120},
	58: {AttrID: 58, Name: "生命加成", IsPercent: true, MaxValue: 80},
}

// OrangeEquipUpgradeAddition 返回橙装品阶（1~10 阶）对应的属性百分比加成 (OrangeEquipmentType.upgradeLevelList)。
func OrangeEquipUpgradeAddition(starLevel int32) int32 {
	if starLevel <= 0 {
		return 0
	}
	if starLevel > 10 {
		starLevel = 10
	}
	return starLevel * 10
}

// OrangeEquipFinalAttrValue 按官方 OrangeEquipmentItemInfo.addPropertys2 计算单条装备属性总值：
// total = base + ceil(base * addition * 0.01)。
func OrangeEquipFinalAttrValue(base, starLevel int32) int32 {
	if base <= 0 {
		return 0
	}
	addition := OrangeEquipUpgradeAddition(starLevel)
	if addition <= 0 {
		return base
	}
	return base + int32(math.Ceil(float64(base)*float64(addition)*0.01))
}

// OrangeEquipBaseAttrs 返回单件橙装所有非零自身属性（含品阶加成），顺序对齐官方 addPropertys2。
func OrangeEquipBaseAttrs(meta OrangeEquipMeta, starLevel int32) []OrangeEquipBaseAttr {
	defs := []struct {
		name string
		base int32
	}{
		{"生命", meta.Health},
		{"普攻", meta.Attack},
		{"普防", meta.Defense},
		{"法攻", meta.MagicAttack},
		{"绝攻", meta.StuntAttack},
		{"绝防", meta.StuntDefense},
	}
	var out []OrangeEquipBaseAttr
	for _, d := range defs {
		if d.base <= 0 {
			continue
		}
		total := OrangeEquipFinalAttrValue(d.base, starLevel)
		out = append(out, OrangeEquipBaseAttr{
			Name:  d.name,
			Base:  d.base,
			Bonus: total - d.base,
			Total: total,
		})
	}
	return out
}

// FormatOrangeEquipWashValue 按官方 McAttributeBars.update / McEquipmentAttr.showTip 规则格式化精魄数值。
// attr_type == 1 时除以 10 加 "%"（如 24 -> "2.4%", 600 -> "60%"）；attr_type == 0 直接整数展示。
func FormatOrangeEquipWashValue(value int32, isPercent bool) string {
	if !isPercent {
		return fmt.Sprintf("%d", value)
	}
	if value%10 == 0 {
		return fmt.Sprintf("%d%%", value/10)
	}
	return fmt.Sprintf("%.1f%%", float64(value)/10.0)
}

// FormatOrangeEquipWashAttr 返回带名称和 "+" 号的精魄属性展示文本（如 "生命加成 +2.4%"、"绝对伤害 +240000"）。
func FormatOrangeEquipWashAttr(attrID, value int32, fallbackName string) string {
	meta, ok := OrangeEquipWashAttrCatalog[attrID]
	if !ok {
		if fallbackName == "" {
			fallbackName = fmt.Sprintf("属性#%d", attrID)
		}
		return fmt.Sprintf("%s +%d", fallbackName, value)
	}
	return fmt.Sprintf("%s +%s", meta.Name, FormatOrangeEquipWashValue(value, meta.IsPercent))
}

// OrangeEquipWashAttrColor 按官方 OrangeEquipmentInfo.getWashRefineAttrColorConfig 判定精魄属性颜色。
func OrangeEquipWashAttrColor(attrID, value int32) OrangeEquipWashColorInfo {
	meta, ok := OrangeEquipWashAttrCatalog[attrID]
	if !ok || meta.MaxValue <= 0 || value <= 0 {
		return OrangeEquipWashColorInfo{ColorKey: "green", ColorLabel: "绿"}
	}
	rate := int(math.Ceil(float64(value) / float64(meta.MaxValue) * 100.0))
	isMax := value >= meta.MaxValue
	switch {
	case rate <= 19:
		return OrangeEquipWashColorInfo{ColorKey: "green", ColorLabel: "绿", Rate: rate, IsMax: isMax}
	case rate <= 49:
		return OrangeEquipWashColorInfo{ColorKey: "blue", ColorLabel: "蓝", Rate: rate, IsMax: isMax}
	case rate <= 64:
		return OrangeEquipWashColorInfo{ColorKey: "purple", ColorLabel: "紫", Rate: rate, IsMax: isMax}
	case rate <= 79:
		return OrangeEquipWashColorInfo{ColorKey: "red", ColorLabel: "红", Rate: rate, IsMax: isMax}
	default:
		return OrangeEquipWashColorInfo{ColorKey: "orange", ColorLabel: "橙", Rate: rate, IsMax: isMax}
	}
}
