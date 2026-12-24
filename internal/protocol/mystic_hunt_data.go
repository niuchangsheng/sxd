// Package protocol 提供仙幽猎境 (Mod_MysticCapture_Base, Module 762) 静态魂灵与葫芦元数据表。
//
// 数据来源：官方客户端 Main.swf -> com.assist.server.source.MysticCaptureTypeData。
package protocol

import "fmt"

// 仙幽猎境捕获度与四种常规葫芦道具常量。
const (
	// MysticMaxRareFitness 稀有魂灵 (is_xiyou=1) 所需目标捕获度 (MysticCaptureData.MAX_RARE_FITNESS)。
	MysticMaxRareFitness int32 = 60

	// ItemIDMysticGourdDuanHun 锻魂宝葫 (+4 捕获度；每天 0 点补充 2 个，最多持有 4 个)。
	ItemIDMysticGourdDuanHun int32 = 9765
	// ItemIDMysticGourdLianPo 炼魄珍葫 (+8 捕获度)。
	ItemIDMysticGourdLianPo int32 = 9766
	// ItemIDMysticGourdYouMing 幽冥灵葫 (+12 捕获度)。
	ItemIDMysticGourdYouMing int32 = 9767
	// ItemIDMysticGourdHuangQuan 黄泉仙葫 (+30 捕获度)。
	ItemIDMysticGourdHuangQuan int32 = 9768
	// ItemIDMysticGourdNovice 赐福神葫 (新手猎境专用，日常捕获不使用)。
	ItemIDMysticGourdNovice int32 = 9769
)

// MysticGourdMeta 描述仙幽猎境单种葫芦的静态参数。
type MysticGourdMeta struct {
	ItemID     int32  // 道具 ID
	Name       string // 中文名
	AddFitness int32  // 基础增加捕获度
}

// MysticRegularGourds 四种常规捕获葫芦（按低阶到高阶排序）。
var MysticRegularGourds = []MysticGourdMeta{
	{ItemID: ItemIDMysticGourdDuanHun, Name: "锻魂宝葫", AddFitness: 4},
	{ItemID: ItemIDMysticGourdLianPo, Name: "炼魄珍葫", AddFitness: 8},
	{ItemID: ItemIDMysticGourdYouMing, Name: "幽冥灵葫", AddFitness: 12},
	{ItemID: ItemIDMysticGourdHuangQuan, Name: "黄泉仙葫", AddFitness: 30},
}

// MysticGourdName 返回葫芦道具的中文名称。
func MysticGourdName(itemID int32) string {
	for _, g := range MysticRegularGourds {
		if g.ItemID == itemID {
			return g.Name
		}
	}
	if itemID == ItemIDMysticGourdNovice {
		return "赐福神葫"
	}
	return fmt.Sprintf("葫芦#%d", itemID)
}

// MysticSoulMeta 描述单种魂灵的星级与普通目标捕获度。
type MysticSoulMeta struct {
	ID       int32  // soul_type_id
	Name     string // 中文名
	StarID   int32  // 星级 (1/2/3)
	WuXingID int32  // 五行属性 ID
	Fitness  int32  // 普通目标捕获度 (1★=8, 2★=16, 3★=30)
}

// MysticSouls 官方 65 种魂灵静态配置表。
var MysticSouls = []MysticSoulMeta{
	{ID: 1, Name: "圣剑金甲", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 2, Name: "草木虬", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 3, Name: "冰宫雪魔", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 4, Name: "独角赤焱", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 5, Name: "黑廻龙", StarID: 3, WuXingID: 5, Fitness: 30},
	{ID: 6, Name: "震天金叟", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 7, Name: "碧霄娘娘", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 8, Name: "寒冰巨龙", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 9, Name: "赤焰魔灵", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 10, Name: "洪荒巨蟒", StarID: 3, WuXingID: 5, Fitness: 30},
	{ID: 11, Name: "巨刀战狂", StarID: 2, WuXingID: 1, Fitness: 16},
	{ID: 12, Name: "竹节精灵", StarID: 2, WuXingID: 2, Fitness: 16},
	{ID: 13, Name: "天池之灵", StarID: 2, WuXingID: 3, Fitness: 16},
	{ID: 14, Name: "地炎之灵", StarID: 2, WuXingID: 4, Fitness: 16},
	{ID: 15, Name: "扛鼎巨人", StarID: 2, WuXingID: 5, Fitness: 16},
	{ID: 16, Name: "炼狱尘魔", StarID: 2, WuXingID: 1, Fitness: 16},
	{ID: 17, Name: "柳叶精灵", StarID: 2, WuXingID: 2, Fitness: 16},
	{ID: 18, Name: "冰晶鸾", StarID: 2, WuXingID: 3, Fitness: 16},
	{ID: 19, Name: "赤焱烈驹", StarID: 2, WuXingID: 4, Fitness: 16},
	{ID: 20, Name: "炼狱尘魔", StarID: 2, WuXingID: 5, Fitness: 16},
	{ID: 21, Name: "金翅天将", StarID: 2, WuXingID: 1, Fitness: 16},
	{ID: 22, Name: "刺藤花妖", StarID: 2, WuXingID: 2, Fitness: 16},
	{ID: 23, Name: "独角冰凌", StarID: 2, WuXingID: 3, Fitness: 16},
	{ID: 24, Name: "炙炎巨蝎", StarID: 2, WuXingID: 4, Fitness: 16},
	{ID: 25, Name: "土行地蜥", StarID: 2, WuXingID: 5, Fitness: 16},
	{ID: 26, Name: "金卷之魂", StarID: 1, WuXingID: 1, Fitness: 8},
	{ID: 27, Name: "寒古枫", StarID: 1, WuXingID: 2, Fitness: 8},
	{ID: 28, Name: "魂眼冰王", StarID: 1, WuXingID: 3, Fitness: 8},
	{ID: 29, Name: "浴火剑灵", StarID: 1, WuXingID: 4, Fitness: 8},
	{ID: 30, Name: "土锤罗睺", StarID: 1, WuXingID: 5, Fitness: 8},
	{ID: 31, Name: "湛金剑灵", StarID: 1, WuXingID: 1, Fitness: 8},
	{ID: 32, Name: "轻舞蝶灵", StarID: 1, WuXingID: 2, Fitness: 8},
	{ID: 33, Name: "冰翼猎手", StarID: 1, WuXingID: 3, Fitness: 8},
	{ID: 34, Name: "育火通灵", StarID: 1, WuXingID: 4, Fitness: 8},
	{ID: 35, Name: "雷鸣狼", StarID: 1, WuXingID: 5, Fitness: 8},
	{ID: 36, Name: "金龙人", StarID: 1, WuXingID: 1, Fitness: 8},
	{ID: 37, Name: "木人俑", StarID: 1, WuXingID: 2, Fitness: 8},
	{ID: 38, Name: "雪域浮灵", StarID: 1, WuXingID: 3, Fitness: 8},
	{ID: 39, Name: "赤焱浮灵", StarID: 1, WuXingID: 4, Fitness: 8},
	{ID: 40, Name: "土行刚鬣", StarID: 1, WuXingID: 5, Fitness: 8},
	{ID: 41, Name: "金角龙鲤", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 42, Name: "叹妙木灵", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 43, Name: "冰霜魔使", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 44, Name: "三足金乌", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 45, Name: "石像鬼", StarID: 3, WuXingID: 5, Fitness: 30},
	{ID: 46, Name: "因陀罗", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 47, Name: "巽木幻风", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 48, Name: "冰霜雪雕", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 49, Name: "赤阳", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 50, Name: "天蚀龙", StarID: 3, WuXingID: 5, Fitness: 30},
	{ID: 51, Name: "叱金凰", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 52, Name: "花木灵", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 53, Name: "坎水", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 54, Name: "离火", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 55, Name: "土塑妖佛", StarID: 3, WuXingID: 5, Fitness: 30},
	{ID: 56, Name: "金身罗汉", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 57, Name: "药师", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 58, Name: "漩云冰翼", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 59, Name: "赤炎神羽", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 60, Name: "遗迹守卫", StarID: 3, WuXingID: 5, Fitness: 30},
	{ID: 61, Name: "金辰龙", StarID: 3, WuXingID: 1, Fitness: 30},
	{ID: 62, Name: "毒魔将", StarID: 3, WuXingID: 2, Fitness: 30},
	{ID: 63, Name: "逍遥海神", StarID: 3, WuXingID: 3, Fitness: 30},
	{ID: 64, Name: "炎魔宫使", StarID: 3, WuXingID: 4, Fitness: 30},
	{ID: 65, Name: "地藏王", StarID: 3, WuXingID: 5, Fitness: 30},
}

var mysticSoulByID = func() map[int32]MysticSoulMeta {
	m := make(map[int32]MysticSoulMeta, len(MysticSouls))
	for _, s := range MysticSouls {
		m[s.ID] = s
	}
	return m
}()

// MysticSoulByID 按 soul_type_id 查询官方魂灵元数据。
func MysticSoulByID(soulTypeID int32) (MysticSoulMeta, bool) {
	s, ok := mysticSoulByID[soulTypeID]
	return s, ok
}

// MysticSoulName 返回魂灵可读中文名。
func MysticSoulName(soulTypeID int32) string {
	if s, ok := mysticSoulByID[soulTypeID]; ok && s.Name != "" {
		return s.Name
	}
	return fmt.Sprintf("魂灵#%d", soulTypeID)
}
