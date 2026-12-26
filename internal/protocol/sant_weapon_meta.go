// Code generated from official Main.swf & sant_weapon_NewUI.swf static tables.
package protocol

import (
	"fmt"
	"math"
)

// SantWeaponMeta 描述单件圣器基础元数据（来自 SantWeaponTypeData.santWeaponList + santWeaponPartList）。
type SantWeaponMeta struct {
	ID       int32
	Name     string
	PartID   int
	PartName string
	PartSeq  int // 1=法冠 2=武器 3=法袍 4=护符 5=战靴 6=魂器
}

// SantWeaponLevelMeta 描述某圣器在特定等级（1~50，一阶1级~十阶5级）的基础属性。
type SantWeaponLevelMeta struct {
	Name          string
	Hit           int32
	Block         int32
	PofangEffect  int32
	Critical      int32
	BreakCritical int32
	Protect       int32
	Dodge         int32
	Health        int32
	BreakBlock    int32
	FirstAttack   int32
	PofangProb    int32
	Kill          int32
}

// SantWeaponAttr 表示圣器单条属性（基础值 + 星级百分比加成）。
type SantWeaponAttr struct {
	Name      string
	Base      int32
	StarBonus int32
	Total     int32
}

// LingCaiMeta 描述一颗嵌灵灵材元数据（来自 Main.swf LingCaiType.LingCai + SantWeaponData.getAttrString）。
type LingCaiMeta struct {
	ID         int32
	Name       string
	TypeID     int    // 1=赤铜 2=秘银 3=浮金
	TypeName   string // "赤铜" | "秘银" | "浮金"
	TypeSign   string // "chitong" | "miyin" | "fujin"
	AttrType   int32
	AttrName   string
	DisplayVal int32 // 已按官方 SantWeaponData.getAttrString 规则处理（12项等级/概率类 ×10）
}

// SantWeaponStarSuiteStatus 表示角色 6 件圣器星级先攻套装加成状态（SantWeaponUtil.getFirstAttack）。
type SantWeaponStarSuiteStatus struct {
	ActiveStar     int   // 当前生效的最高星级档（0 表示未满 6 件 1 星）
	ActiveFirstAtk int32 // 当前生效先攻值加成（500/1200/2000/3000/4000/5000）
	NextStar       int   // 下一未达成档星级（已满 6 星则为 0）
	NextCount      int   // 满足 NextStar 的圣器件数（0..6）
	NextFirstAtk   int32 // 下一档先攻值加成
}

// SantWeaponLingCaiSuiteStatus 表示角色嵌灵灵材全属性百分比加成状态（McWeaponMount.updateFirstAttack）。
type SantWeaponLingCaiSuiteStatus struct {
	TotalCount    int // 总嵌灵颗数
	ChiTongCount  int // 赤铜颗数
	MiYinCount    int // 秘银颗数
	FuJinCount    int // 浮金颗数
	ChiTongPlus   int // 赤铜以上（赤铜+秘银+浮金）
	MiYinPlus     int // 秘银以上（秘银+浮金）
	FuJinPlus     int // 浮金以上（浮金）
	ActivePercent int // 当前生效全属性加成百分比：0 / 1 / 3 / 5
	ActiveLabel   string
	NextLabel     string
	NextPercent   int
	NextCount     int
	NextNeed      int
}

var SantWeaponCatalog = map[int32]SantWeaponMeta{
	1: {ID: 1, Name: "圣法冠", PartID: 4, PartName: "法冠", PartSeq: 1},
	2: {ID: 2, Name: "圣剑", PartID: 2, PartName: "武器", PartSeq: 2},
	3: {ID: 3, Name: "圣弓", PartID: 2, PartName: "武器", PartSeq: 2},
	4: {ID: 4, Name: "圣拳套", PartID: 2, PartName: "武器", PartSeq: 2},
	5: {ID: 5, Name: "圣戟", PartID: 2, PartName: "武器", PartSeq: 2},
	6: {ID: 6, Name: "圣法杖", PartID: 2, PartName: "武器", PartSeq: 2},
	7: {ID: 7, Name: "圣战魂", PartID: 1, PartName: "魂器", PartSeq: 6},
	8: {ID: 8, Name: "圣元神", PartID: 1, PartName: "魂器", PartSeq: 6},
	9: {ID: 9, Name: "圣护符", PartID: 3, PartName: "护符", PartSeq: 4},
	10: {ID: 10, Name: "圣法袍", PartID: 5, PartName: "法袍", PartSeq: 3},
	11: {ID: 11, Name: "圣战靴", PartID: 6, PartName: "战靴", PartSeq: 5},
	12: {ID: 12, Name: "圣笔", PartID: 2, PartName: "武器", PartSeq: 2},
}

var santWeaponLevels = map[int32]map[int32]SantWeaponLevelMeta{
	1: {
		1: {Name: "一阶1级", Hit: 60, Block: 60},
		2: {Name: "一阶2级", Hit: 65, Block: 65},
		3: {Name: "一阶3级", Hit: 70, Block: 70},
		4: {Name: "一阶4级", Hit: 75, Block: 75},
		5: {Name: "一阶5级", Hit: 80, Block: 80},
		6: {Name: "二阶1级", Hit: 100, Block: 100},
		7: {Name: "二阶2级", Hit: 105, Block: 105},
		8: {Name: "二阶3级", Hit: 110, Block: 110},
		9: {Name: "二阶4级", Hit: 115, Block: 115},
		10: {Name: "二阶5级", Hit: 120, Block: 120},
		11: {Name: "三阶1级", Hit: 140, Block: 140},
		12: {Name: "三阶2级", Hit: 145, Block: 145},
		13: {Name: "三阶3级", Hit: 150, Block: 150},
		14: {Name: "三阶4级", Hit: 155, Block: 155},
		15: {Name: "三阶5级", Hit: 160, Block: 160},
		16: {Name: "四阶1级", Hit: 180, Block: 180},
		17: {Name: "四阶2级", Hit: 185, Block: 185},
		18: {Name: "四阶3级", Hit: 190, Block: 190},
		19: {Name: "四阶4级", Hit: 195, Block: 195},
		20: {Name: "四阶5级", Hit: 200, Block: 200},
		21: {Name: "五阶1级", Hit: 230, Block: 230},
		22: {Name: "五阶2级", Hit: 235, Block: 235},
		23: {Name: "五阶3级", Hit: 240, Block: 240},
		24: {Name: "五阶4级", Hit: 245, Block: 245},
		25: {Name: "五阶5级", Hit: 250, Block: 250},
		26: {Name: "六阶1级", Hit: 280, Block: 280},
		27: {Name: "六阶2级", Hit: 285, Block: 285},
		28: {Name: "六阶3级", Hit: 290, Block: 290},
		29: {Name: "六阶4级", Hit: 295, Block: 295},
		30: {Name: "六阶5级", Hit: 300, Block: 300},
		31: {Name: "七阶1级", Hit: 330, Block: 330},
		32: {Name: "七阶2级", Hit: 335, Block: 335},
		33: {Name: "七阶3级", Hit: 340, Block: 340},
		34: {Name: "七阶4级", Hit: 345, Block: 345},
		35: {Name: "七阶5级", Hit: 350, Block: 350},
		36: {Name: "八阶1级", Hit: 380, Block: 380},
		37: {Name: "八阶2级", Hit: 385, Block: 385},
		38: {Name: "八阶3级", Hit: 390, Block: 390},
		39: {Name: "八阶4级", Hit: 395, Block: 395},
		40: {Name: "八阶5级", Hit: 400, Block: 400},
		41: {Name: "九阶1级", Hit: 430, Block: 430},
		42: {Name: "九阶2级", Hit: 435, Block: 435},
		43: {Name: "九阶3级", Hit: 440, Block: 440},
		44: {Name: "九阶4级", Hit: 445, Block: 445},
		45: {Name: "九阶5级", Hit: 450, Block: 450},
		46: {Name: "十阶1级", Hit: 480, Block: 480},
		47: {Name: "十阶2级", Hit: 485, Block: 485},
		48: {Name: "十阶3级", Hit: 490, Block: 490},
		49: {Name: "十阶4级", Hit: 495, Block: 495},
		50: {Name: "十阶5级", Hit: 500, Block: 500},
	},
	2: {
		1: {Name: "一阶1级", PofangEffect: 30, Critical: 60},
		2: {Name: "一阶2级", PofangEffect: 32, Critical: 65},
		3: {Name: "一阶3级", PofangEffect: 34, Critical: 70},
		4: {Name: "一阶4级", PofangEffect: 36, Critical: 75},
		5: {Name: "一阶5级", PofangEffect: 38, Critical: 80},
		6: {Name: "二阶1级", PofangEffect: 43, Critical: 100},
		7: {Name: "二阶2级", PofangEffect: 45, Critical: 105},
		8: {Name: "二阶3级", PofangEffect: 47, Critical: 110},
		9: {Name: "二阶4级", PofangEffect: 49, Critical: 115},
		10: {Name: "二阶5级", PofangEffect: 51, Critical: 120},
		11: {Name: "三阶1级", PofangEffect: 56, Critical: 140},
		12: {Name: "三阶2级", PofangEffect: 58, Critical: 145},
		13: {Name: "三阶3级", PofangEffect: 60, Critical: 150},
		14: {Name: "三阶4级", PofangEffect: 62, Critical: 155},
		15: {Name: "三阶5级", PofangEffect: 64, Critical: 160},
		16: {Name: "四阶1级", PofangEffect: 69, Critical: 180},
		17: {Name: "四阶2级", PofangEffect: 71, Critical: 185},
		18: {Name: "四阶3级", PofangEffect: 73, Critical: 190},
		19: {Name: "四阶4级", PofangEffect: 75, Critical: 195},
		20: {Name: "四阶5级", PofangEffect: 77, Critical: 200},
		21: {Name: "五阶1级", PofangEffect: 82, Critical: 230},
		22: {Name: "五阶2级", PofangEffect: 84, Critical: 235},
		23: {Name: "五阶3级", PofangEffect: 86, Critical: 240},
		24: {Name: "五阶4级", PofangEffect: 88, Critical: 245},
		25: {Name: "五阶5级", PofangEffect: 90, Critical: 250},
		26: {Name: "六阶1级", PofangEffect: 100, Critical: 280},
		27: {Name: "六阶2级", PofangEffect: 102, Critical: 285},
		28: {Name: "六阶3级", PofangEffect: 104, Critical: 290},
		29: {Name: "六阶4级", PofangEffect: 106, Critical: 295},
		30: {Name: "六阶5级", PofangEffect: 108, Critical: 300},
		31: {Name: "七阶1级", PofangEffect: 118, Critical: 330},
		32: {Name: "七阶2级", PofangEffect: 120, Critical: 335},
		33: {Name: "七阶3级", PofangEffect: 122, Critical: 340},
		34: {Name: "七阶4级", PofangEffect: 124, Critical: 345},
		35: {Name: "七阶5级", PofangEffect: 126, Critical: 350},
		36: {Name: "八阶1级", PofangEffect: 136, Critical: 380},
		37: {Name: "八阶2级", PofangEffect: 138, Critical: 385},
		38: {Name: "八阶3级", PofangEffect: 140, Critical: 390},
		39: {Name: "八阶4级", PofangEffect: 142, Critical: 395},
		40: {Name: "八阶5级", PofangEffect: 144, Critical: 400},
		41: {Name: "九阶1级", PofangEffect: 154, Critical: 430},
		42: {Name: "九阶2级", PofangEffect: 156, Critical: 435},
		43: {Name: "九阶3级", PofangEffect: 158, Critical: 440},
		44: {Name: "九阶4级", PofangEffect: 160, Critical: 445},
		45: {Name: "九阶5级", PofangEffect: 162, Critical: 450},
		46: {Name: "十阶1级", PofangEffect: 172, Critical: 480},
		47: {Name: "十阶2级", PofangEffect: 174, Critical: 485},
		48: {Name: "十阶3级", PofangEffect: 176, Critical: 490},
		49: {Name: "十阶4级", PofangEffect: 178, Critical: 495},
		50: {Name: "十阶5级", PofangEffect: 180, Critical: 500},
	},
	3: {
		1: {Name: "一阶1级", PofangEffect: 30, Critical: 60},
		2: {Name: "一阶2级", PofangEffect: 32, Critical: 65},
		3: {Name: "一阶3级", PofangEffect: 34, Critical: 70},
		4: {Name: "一阶4级", PofangEffect: 36, Critical: 75},
		5: {Name: "一阶5级", PofangEffect: 38, Critical: 80},
		6: {Name: "二阶1级", PofangEffect: 43, Critical: 100},
		7: {Name: "二阶2级", PofangEffect: 45, Critical: 105},
		8: {Name: "二阶3级", PofangEffect: 47, Critical: 110},
		9: {Name: "二阶4级", PofangEffect: 49, Critical: 115},
		10: {Name: "二阶5级", PofangEffect: 51, Critical: 120},
		11: {Name: "三阶1级", PofangEffect: 56, Critical: 140},
		12: {Name: "三阶2级", PofangEffect: 58, Critical: 145},
		13: {Name: "三阶3级", PofangEffect: 60, Critical: 150},
		14: {Name: "三阶4级", PofangEffect: 62, Critical: 155},
		15: {Name: "三阶5级", PofangEffect: 64, Critical: 160},
		16: {Name: "四阶1级", PofangEffect: 69, Critical: 180},
		17: {Name: "四阶2级", PofangEffect: 71, Critical: 185},
		18: {Name: "四阶3级", PofangEffect: 73, Critical: 190},
		19: {Name: "四阶4级", PofangEffect: 75, Critical: 195},
		20: {Name: "四阶5级", PofangEffect: 77, Critical: 200},
		21: {Name: "五阶1级", PofangEffect: 82, Critical: 230},
		22: {Name: "五阶2级", PofangEffect: 84, Critical: 235},
		23: {Name: "五阶3级", PofangEffect: 86, Critical: 240},
		24: {Name: "五阶4级", PofangEffect: 88, Critical: 245},
		25: {Name: "五阶5级", PofangEffect: 90, Critical: 250},
		26: {Name: "六阶1级", PofangEffect: 100, Critical: 280},
		27: {Name: "六阶2级", PofangEffect: 102, Critical: 285},
		28: {Name: "六阶3级", PofangEffect: 104, Critical: 290},
		29: {Name: "六阶4级", PofangEffect: 106, Critical: 295},
		30: {Name: "六阶5级", PofangEffect: 108, Critical: 300},
		31: {Name: "七阶1级", PofangEffect: 118, Critical: 330},
		32: {Name: "七阶2级", PofangEffect: 120, Critical: 335},
		33: {Name: "七阶3级", PofangEffect: 122, Critical: 340},
		34: {Name: "七阶4级", PofangEffect: 124, Critical: 345},
		35: {Name: "七阶5级", PofangEffect: 126, Critical: 350},
		36: {Name: "八阶1级", PofangEffect: 136, Critical: 380},
		37: {Name: "八阶2级", PofangEffect: 138, Critical: 385},
		38: {Name: "八阶3级", PofangEffect: 140, Critical: 390},
		39: {Name: "八阶4级", PofangEffect: 142, Critical: 395},
		40: {Name: "八阶5级", PofangEffect: 144, Critical: 400},
		41: {Name: "九阶1级", PofangEffect: 154, Critical: 430},
		42: {Name: "九阶2级", PofangEffect: 156, Critical: 435},
		43: {Name: "九阶3级", PofangEffect: 158, Critical: 440},
		44: {Name: "九阶4级", PofangEffect: 160, Critical: 445},
		45: {Name: "九阶5级", PofangEffect: 162, Critical: 450},
		46: {Name: "十阶1级", PofangEffect: 172, Critical: 480},
		47: {Name: "十阶2级", PofangEffect: 174, Critical: 485},
		48: {Name: "十阶3级", PofangEffect: 176, Critical: 490},
		49: {Name: "十阶4级", PofangEffect: 178, Critical: 495},
		50: {Name: "十阶5级", PofangEffect: 180, Critical: 500},
	},
	4: {
		1: {Name: "一阶1级", PofangEffect: 30, Critical: 60},
		2: {Name: "一阶2级", PofangEffect: 32, Critical: 65},
		3: {Name: "一阶3级", PofangEffect: 34, Critical: 70},
		4: {Name: "一阶4级", PofangEffect: 36, Critical: 75},
		5: {Name: "一阶5级", PofangEffect: 38, Critical: 80},
		6: {Name: "二阶1级", PofangEffect: 43, Critical: 100},
		7: {Name: "二阶2级", PofangEffect: 45, Critical: 105},
		8: {Name: "二阶3级", PofangEffect: 47, Critical: 110},
		9: {Name: "二阶4级", PofangEffect: 49, Critical: 115},
		10: {Name: "二阶5级", PofangEffect: 51, Critical: 120},
		11: {Name: "三阶1级", PofangEffect: 56, Critical: 140},
		12: {Name: "三阶2级", PofangEffect: 58, Critical: 145},
		13: {Name: "三阶3级", PofangEffect: 60, Critical: 150},
		14: {Name: "三阶4级", PofangEffect: 62, Critical: 155},
		15: {Name: "三阶5级", PofangEffect: 64, Critical: 160},
		16: {Name: "四阶1级", PofangEffect: 69, Critical: 180},
		17: {Name: "四阶2级", PofangEffect: 71, Critical: 185},
		18: {Name: "四阶3级", PofangEffect: 73, Critical: 190},
		19: {Name: "四阶4级", PofangEffect: 75, Critical: 195},
		20: {Name: "四阶5级", PofangEffect: 77, Critical: 200},
		21: {Name: "五阶1级", PofangEffect: 82, Critical: 230},
		22: {Name: "五阶2级", PofangEffect: 84, Critical: 235},
		23: {Name: "五阶3级", PofangEffect: 86, Critical: 240},
		24: {Name: "五阶4级", PofangEffect: 88, Critical: 245},
		25: {Name: "五阶5级", PofangEffect: 90, Critical: 250},
		26: {Name: "六阶1级", PofangEffect: 100, Critical: 280},
		27: {Name: "六阶2级", PofangEffect: 102, Critical: 285},
		28: {Name: "六阶3级", PofangEffect: 104, Critical: 290},
		29: {Name: "六阶4级", PofangEffect: 106, Critical: 295},
		30: {Name: "六阶5级", PofangEffect: 108, Critical: 300},
		31: {Name: "七阶1级", PofangEffect: 118, Critical: 330},
		32: {Name: "七阶2级", PofangEffect: 120, Critical: 335},
		33: {Name: "七阶3级", PofangEffect: 122, Critical: 340},
		34: {Name: "七阶4级", PofangEffect: 124, Critical: 345},
		35: {Name: "七阶5级", PofangEffect: 126, Critical: 350},
		36: {Name: "八阶1级", PofangEffect: 136, Critical: 380},
		37: {Name: "八阶2级", PofangEffect: 138, Critical: 385},
		38: {Name: "八阶3级", PofangEffect: 140, Critical: 390},
		39: {Name: "八阶4级", PofangEffect: 142, Critical: 395},
		40: {Name: "八阶5级", PofangEffect: 144, Critical: 400},
		41: {Name: "九阶1级", PofangEffect: 154, Critical: 430},
		42: {Name: "九阶2级", PofangEffect: 156, Critical: 435},
		43: {Name: "九阶3级", PofangEffect: 158, Critical: 440},
		44: {Name: "九阶4级", PofangEffect: 160, Critical: 445},
		45: {Name: "九阶5级", PofangEffect: 162, Critical: 450},
		46: {Name: "十阶1级", PofangEffect: 172, Critical: 480},
		47: {Name: "十阶2级", PofangEffect: 174, Critical: 485},
		48: {Name: "十阶3级", PofangEffect: 176, Critical: 490},
		49: {Name: "十阶4级", PofangEffect: 178, Critical: 495},
		50: {Name: "十阶5级", PofangEffect: 180, Critical: 500},
	},
	5: {
		1: {Name: "一阶1级", PofangEffect: 30, Critical: 60},
		2: {Name: "一阶2级", PofangEffect: 32, Critical: 65},
		3: {Name: "一阶3级", PofangEffect: 34, Critical: 70},
		4: {Name: "一阶4级", PofangEffect: 36, Critical: 75},
		5: {Name: "一阶5级", PofangEffect: 38, Critical: 80},
		6: {Name: "二阶1级", PofangEffect: 43, Critical: 100},
		7: {Name: "二阶2级", PofangEffect: 45, Critical: 105},
		8: {Name: "二阶3级", PofangEffect: 47, Critical: 110},
		9: {Name: "二阶4级", PofangEffect: 49, Critical: 115},
		10: {Name: "二阶5级", PofangEffect: 51, Critical: 120},
		11: {Name: "三阶1级", PofangEffect: 56, Critical: 140},
		12: {Name: "三阶2级", PofangEffect: 58, Critical: 145},
		13: {Name: "三阶3级", PofangEffect: 60, Critical: 150},
		14: {Name: "三阶4级", PofangEffect: 62, Critical: 155},
		15: {Name: "三阶5级", PofangEffect: 64, Critical: 160},
		16: {Name: "四阶1级", PofangEffect: 69, Critical: 180},
		17: {Name: "四阶2级", PofangEffect: 71, Critical: 185},
		18: {Name: "四阶3级", PofangEffect: 73, Critical: 190},
		19: {Name: "四阶4级", PofangEffect: 75, Critical: 195},
		20: {Name: "四阶5级", PofangEffect: 77, Critical: 200},
		21: {Name: "五阶1级", PofangEffect: 82, Critical: 230},
		22: {Name: "五阶2级", PofangEffect: 84, Critical: 235},
		23: {Name: "五阶3级", PofangEffect: 86, Critical: 240},
		24: {Name: "五阶4级", PofangEffect: 88, Critical: 245},
		25: {Name: "五阶5级", PofangEffect: 90, Critical: 250},
		26: {Name: "六阶1级", PofangEffect: 100, Critical: 280},
		27: {Name: "六阶2级", PofangEffect: 102, Critical: 285},
		28: {Name: "六阶3级", PofangEffect: 104, Critical: 290},
		29: {Name: "六阶4级", PofangEffect: 106, Critical: 295},
		30: {Name: "六阶5级", PofangEffect: 108, Critical: 300},
		31: {Name: "七阶1级", PofangEffect: 118, Critical: 330},
		32: {Name: "七阶2级", PofangEffect: 120, Critical: 335},
		33: {Name: "七阶3级", PofangEffect: 122, Critical: 340},
		34: {Name: "七阶4级", PofangEffect: 124, Critical: 345},
		35: {Name: "七阶5级", PofangEffect: 126, Critical: 350},
		36: {Name: "八阶1级", PofangEffect: 136, Critical: 380},
		37: {Name: "八阶2级", PofangEffect: 138, Critical: 385},
		38: {Name: "八阶3级", PofangEffect: 140, Critical: 390},
		39: {Name: "八阶4级", PofangEffect: 142, Critical: 395},
		40: {Name: "八阶5级", PofangEffect: 144, Critical: 400},
		41: {Name: "九阶1级", PofangEffect: 154, Critical: 430},
		42: {Name: "九阶2级", PofangEffect: 156, Critical: 435},
		43: {Name: "九阶3级", PofangEffect: 158, Critical: 440},
		44: {Name: "九阶4级", PofangEffect: 160, Critical: 445},
		45: {Name: "九阶5级", PofangEffect: 162, Critical: 450},
		46: {Name: "十阶1级", PofangEffect: 172, Critical: 480},
		47: {Name: "十阶2级", PofangEffect: 174, Critical: 485},
		48: {Name: "十阶3级", PofangEffect: 176, Critical: 490},
		49: {Name: "十阶4级", PofangEffect: 178, Critical: 495},
		50: {Name: "十阶5级", PofangEffect: 180, Critical: 500},
	},
	6: {
		1: {Name: "一阶1级", PofangEffect: 30, Critical: 60},
		2: {Name: "一阶2级", PofangEffect: 32, Critical: 65},
		3: {Name: "一阶3级", PofangEffect: 34, Critical: 70},
		4: {Name: "一阶4级", PofangEffect: 36, Critical: 75},
		5: {Name: "一阶5级", PofangEffect: 38, Critical: 80},
		6: {Name: "二阶1级", PofangEffect: 43, Critical: 100},
		7: {Name: "二阶2级", PofangEffect: 45, Critical: 105},
		8: {Name: "二阶3级", PofangEffect: 47, Critical: 110},
		9: {Name: "二阶4级", PofangEffect: 49, Critical: 115},
		10: {Name: "二阶5级", PofangEffect: 51, Critical: 120},
		11: {Name: "三阶1级", PofangEffect: 56, Critical: 140},
		12: {Name: "三阶2级", PofangEffect: 58, Critical: 145},
		13: {Name: "三阶3级", PofangEffect: 60, Critical: 150},
		14: {Name: "三阶4级", PofangEffect: 62, Critical: 155},
		15: {Name: "三阶5级", PofangEffect: 64, Critical: 160},
		16: {Name: "四阶1级", PofangEffect: 69, Critical: 180},
		17: {Name: "四阶2级", PofangEffect: 71, Critical: 185},
		18: {Name: "四阶3级", PofangEffect: 73, Critical: 190},
		19: {Name: "四阶4级", PofangEffect: 75, Critical: 195},
		20: {Name: "四阶5级", PofangEffect: 77, Critical: 200},
		21: {Name: "五阶1级", PofangEffect: 82, Critical: 230},
		22: {Name: "五阶2级", PofangEffect: 84, Critical: 235},
		23: {Name: "五阶3级", PofangEffect: 86, Critical: 240},
		24: {Name: "五阶4级", PofangEffect: 88, Critical: 245},
		25: {Name: "五阶5级", PofangEffect: 90, Critical: 250},
		26: {Name: "六阶1级", PofangEffect: 100, Critical: 280},
		27: {Name: "六阶2级", PofangEffect: 102, Critical: 285},
		28: {Name: "六阶3级", PofangEffect: 104, Critical: 290},
		29: {Name: "六阶4级", PofangEffect: 106, Critical: 295},
		30: {Name: "六阶5级", PofangEffect: 108, Critical: 300},
		31: {Name: "七阶1级", PofangEffect: 118, Critical: 330},
		32: {Name: "七阶2级", PofangEffect: 120, Critical: 335},
		33: {Name: "七阶3级", PofangEffect: 122, Critical: 340},
		34: {Name: "七阶4级", PofangEffect: 124, Critical: 345},
		35: {Name: "七阶5级", PofangEffect: 126, Critical: 350},
		36: {Name: "八阶1级", PofangEffect: 136, Critical: 380},
		37: {Name: "八阶2级", PofangEffect: 138, Critical: 385},
		38: {Name: "八阶3级", PofangEffect: 140, Critical: 390},
		39: {Name: "八阶4级", PofangEffect: 142, Critical: 395},
		40: {Name: "八阶5级", PofangEffect: 144, Critical: 400},
		41: {Name: "九阶1级", PofangEffect: 154, Critical: 430},
		42: {Name: "九阶2级", PofangEffect: 156, Critical: 435},
		43: {Name: "九阶3级", PofangEffect: 158, Critical: 440},
		44: {Name: "九阶4级", PofangEffect: 160, Critical: 445},
		45: {Name: "九阶5级", PofangEffect: 162, Critical: 450},
		46: {Name: "十阶1级", PofangEffect: 172, Critical: 480},
		47: {Name: "十阶2级", PofangEffect: 174, Critical: 485},
		48: {Name: "十阶3级", PofangEffect: 176, Critical: 490},
		49: {Name: "十阶4级", PofangEffect: 178, Critical: 495},
		50: {Name: "十阶5级", PofangEffect: 180, Critical: 500},
	},
	7: {
		1: {Name: "一阶1级", PofangProb: 30, Kill: 50},
		2: {Name: "一阶2级", PofangProb: 32, Kill: 55},
		3: {Name: "一阶3级", PofangProb: 34, Kill: 60},
		4: {Name: "一阶4级", PofangProb: 36, Kill: 65},
		5: {Name: "一阶5级", PofangProb: 38, Kill: 70},
		6: {Name: "二阶1级", PofangProb: 43, Kill: 80},
		7: {Name: "二阶2级", PofangProb: 45, Kill: 85},
		8: {Name: "二阶3级", PofangProb: 47, Kill: 90},
		9: {Name: "二阶4级", PofangProb: 49, Kill: 95},
		10: {Name: "二阶5级", PofangProb: 51, Kill: 100},
		11: {Name: "三阶1级", PofangProb: 56, Kill: 110},
		12: {Name: "三阶2级", PofangProb: 58, Kill: 115},
		13: {Name: "三阶3级", PofangProb: 60, Kill: 120},
		14: {Name: "三阶4级", PofangProb: 62, Kill: 125},
		15: {Name: "三阶5级", PofangProb: 64, Kill: 130},
		16: {Name: "四阶1级", PofangProb: 69, Kill: 140},
		17: {Name: "四阶2级", PofangProb: 71, Kill: 145},
		18: {Name: "四阶3级", PofangProb: 73, Kill: 150},
		19: {Name: "四阶4级", PofangProb: 75, Kill: 155},
		20: {Name: "四阶5级", PofangProb: 77, Kill: 160},
		21: {Name: "五阶1级", PofangProb: 82, Kill: 180},
		22: {Name: "五阶2级", PofangProb: 84, Kill: 185},
		23: {Name: "五阶3级", PofangProb: 86, Kill: 190},
		24: {Name: "五阶4级", PofangProb: 88, Kill: 195},
		25: {Name: "五阶5级", PofangProb: 90, Kill: 200},
		26: {Name: "六阶1级", PofangProb: 100, Kill: 220},
		27: {Name: "六阶2级", PofangProb: 102, Kill: 225},
		28: {Name: "六阶3级", PofangProb: 104, Kill: 230},
		29: {Name: "六阶4级", PofangProb: 106, Kill: 235},
		30: {Name: "六阶5级", PofangProb: 108, Kill: 240},
		31: {Name: "七阶1级", PofangProb: 118, Kill: 260},
		32: {Name: "七阶2级", PofangProb: 120, Kill: 265},
		33: {Name: "七阶3级", PofangProb: 122, Kill: 270},
		34: {Name: "七阶4级", PofangProb: 124, Kill: 275},
		35: {Name: "七阶5级", PofangProb: 126, Kill: 280},
		36: {Name: "八阶1级", PofangProb: 136, Kill: 300},
		37: {Name: "八阶2级", PofangProb: 138, Kill: 305},
		38: {Name: "八阶3级", PofangProb: 140, Kill: 310},
		39: {Name: "八阶4级", PofangProb: 142, Kill: 315},
		40: {Name: "八阶5级", PofangProb: 144, Kill: 320},
		41: {Name: "九阶1级", PofangProb: 154, Kill: 340},
		42: {Name: "九阶2级", PofangProb: 156, Kill: 345},
		43: {Name: "九阶3级", PofangProb: 158, Kill: 350},
		44: {Name: "九阶4级", PofangProb: 160, Kill: 355},
		45: {Name: "九阶5级", PofangProb: 162, Kill: 360},
		46: {Name: "十阶1级", PofangProb: 172, Kill: 380},
		47: {Name: "十阶2级", PofangProb: 174, Kill: 385},
		48: {Name: "十阶3级", PofangProb: 176, Kill: 390},
		49: {Name: "十阶4级", PofangProb: 178, Kill: 395},
		50: {Name: "十阶5级", PofangProb: 180, Kill: 400},
	},
	8: {
		1: {Name: "一阶1级", PofangProb: 30, Kill: 50},
		2: {Name: "一阶2级", PofangProb: 32, Kill: 55},
		3: {Name: "一阶3级", PofangProb: 34, Kill: 60},
		4: {Name: "一阶4级", PofangProb: 36, Kill: 65},
		5: {Name: "一阶5级", PofangProb: 38, Kill: 70},
		6: {Name: "二阶1级", PofangProb: 43, Kill: 80},
		7: {Name: "二阶2级", PofangProb: 45, Kill: 85},
		8: {Name: "二阶3级", PofangProb: 47, Kill: 90},
		9: {Name: "二阶4级", PofangProb: 49, Kill: 95},
		10: {Name: "二阶5级", PofangProb: 51, Kill: 100},
		11: {Name: "三阶1级", PofangProb: 56, Kill: 110},
		12: {Name: "三阶2级", PofangProb: 58, Kill: 115},
		13: {Name: "三阶3级", PofangProb: 60, Kill: 120},
		14: {Name: "三阶4级", PofangProb: 62, Kill: 125},
		15: {Name: "三阶5级", PofangProb: 64, Kill: 130},
		16: {Name: "四阶1级", PofangProb: 69, Kill: 140},
		17: {Name: "四阶2级", PofangProb: 71, Kill: 145},
		18: {Name: "四阶3级", PofangProb: 73, Kill: 150},
		19: {Name: "四阶4级", PofangProb: 75, Kill: 155},
		20: {Name: "四阶5级", PofangProb: 77, Kill: 160},
		21: {Name: "五阶1级", PofangProb: 82, Kill: 180},
		22: {Name: "五阶2级", PofangProb: 84, Kill: 185},
		23: {Name: "五阶3级", PofangProb: 86, Kill: 190},
		24: {Name: "五阶4级", PofangProb: 88, Kill: 195},
		25: {Name: "五阶5级", PofangProb: 90, Kill: 200},
		26: {Name: "六阶1级", PofangProb: 100, Kill: 220},
		27: {Name: "六阶2级", PofangProb: 102, Kill: 225},
		28: {Name: "六阶3级", PofangProb: 104, Kill: 230},
		29: {Name: "六阶4级", PofangProb: 106, Kill: 235},
		30: {Name: "六阶5级", PofangProb: 108, Kill: 240},
		31: {Name: "七阶1级", PofangProb: 118, Kill: 260},
		32: {Name: "七阶2级", PofangProb: 120, Kill: 265},
		33: {Name: "七阶3级", PofangProb: 122, Kill: 270},
		34: {Name: "七阶4级", PofangProb: 124, Kill: 275},
		35: {Name: "七阶5级", PofangProb: 126, Kill: 280},
		36: {Name: "八阶1级", PofangProb: 136, Kill: 300},
		37: {Name: "八阶2级", PofangProb: 138, Kill: 305},
		38: {Name: "八阶3级", PofangProb: 140, Kill: 310},
		39: {Name: "八阶4级", PofangProb: 142, Kill: 315},
		40: {Name: "八阶5级", PofangProb: 144, Kill: 320},
		41: {Name: "九阶1级", PofangProb: 154, Kill: 340},
		42: {Name: "九阶2级", PofangProb: 156, Kill: 345},
		43: {Name: "九阶3级", PofangProb: 158, Kill: 350},
		44: {Name: "九阶4级", PofangProb: 160, Kill: 355},
		45: {Name: "九阶5级", PofangProb: 162, Kill: 360},
		46: {Name: "十阶1级", PofangProb: 172, Kill: 380},
		47: {Name: "十阶2级", PofangProb: 174, Kill: 385},
		48: {Name: "十阶3级", PofangProb: 176, Kill: 390},
		49: {Name: "十阶4级", PofangProb: 178, Kill: 395},
		50: {Name: "十阶5级", PofangProb: 180, Kill: 400},
	},
	9: {
		1: {Name: "一阶1级", Dodge: 60, Health: 11000},
		2: {Name: "一阶2级", Dodge: 65, Health: 13000},
		3: {Name: "一阶3级", Dodge: 70, Health: 15000},
		4: {Name: "一阶4级", Dodge: 75, Health: 17000},
		5: {Name: "一阶5级", Dodge: 80, Health: 19000},
		6: {Name: "二阶1级", Dodge: 100, Health: 22000},
		7: {Name: "二阶2级", Dodge: 105, Health: 24000},
		8: {Name: "二阶3级", Dodge: 110, Health: 26000},
		9: {Name: "二阶4级", Dodge: 115, Health: 28000},
		10: {Name: "二阶5级", Dodge: 120, Health: 30000},
		11: {Name: "三阶1级", Dodge: 140, Health: 33000},
		12: {Name: "三阶2级", Dodge: 145, Health: 35000},
		13: {Name: "三阶3级", Dodge: 150, Health: 37000},
		14: {Name: "三阶4级", Dodge: 155, Health: 39000},
		15: {Name: "三阶5级", Dodge: 160, Health: 41000},
		16: {Name: "四阶1级", Dodge: 180, Health: 44000},
		17: {Name: "四阶2级", Dodge: 185, Health: 46000},
		18: {Name: "四阶3级", Dodge: 190, Health: 48000},
		19: {Name: "四阶4级", Dodge: 195, Health: 50000},
		20: {Name: "四阶5级", Dodge: 200, Health: 52000},
		21: {Name: "五阶1级", Dodge: 230, Health: 57000},
		22: {Name: "五阶2级", Dodge: 235, Health: 59000},
		23: {Name: "五阶3级", Dodge: 240, Health: 61000},
		24: {Name: "五阶4级", Dodge: 245, Health: 63000},
		25: {Name: "五阶5级", Dodge: 250, Health: 65000},
		26: {Name: "六阶1级", Dodge: 280, Health: 70000},
		27: {Name: "六阶2级", Dodge: 285, Health: 72000},
		28: {Name: "六阶3级", Dodge: 290, Health: 74000},
		29: {Name: "六阶4级", Dodge: 295, Health: 76000},
		30: {Name: "六阶5级", Dodge: 300, Health: 78000},
		31: {Name: "七阶1级", Dodge: 330, Health: 83000},
		32: {Name: "七阶2级", Dodge: 335, Health: 85000},
		33: {Name: "七阶3级", Dodge: 340, Health: 87000},
		34: {Name: "七阶4级", Dodge: 345, Health: 89000},
		35: {Name: "七阶5级", Dodge: 350, Health: 91000},
		36: {Name: "八阶1级", Dodge: 380, Health: 96000},
		37: {Name: "八阶2级", Dodge: 385, Health: 98000},
		38: {Name: "八阶3级", Dodge: 390, Health: 100000},
		39: {Name: "八阶4级", Dodge: 395, Health: 102000},
		40: {Name: "八阶5级", Dodge: 400, Health: 104000},
		41: {Name: "九阶1级", Dodge: 430, Health: 109000},
		42: {Name: "九阶2级", Dodge: 435, Health: 111000},
		43: {Name: "九阶3级", Dodge: 440, Health: 113000},
		44: {Name: "九阶4级", Dodge: 445, Health: 115000},
		45: {Name: "九阶5级", Dodge: 450, Health: 117000},
		46: {Name: "十阶1级", Dodge: 480, Health: 122000},
		47: {Name: "十阶2级", Dodge: 485, Health: 124000},
		48: {Name: "十阶3级", Dodge: 490, Health: 126000},
		49: {Name: "十阶4级", Dodge: 495, Health: 128000},
		50: {Name: "十阶5级", Dodge: 500, Health: 130000},
	},
	10: {
		1: {Name: "一阶1级", BreakCritical: 60, Protect: 50},
		2: {Name: "一阶2级", BreakCritical: 65, Protect: 55},
		3: {Name: "一阶3级", BreakCritical: 70, Protect: 60},
		4: {Name: "一阶4级", BreakCritical: 75, Protect: 65},
		5: {Name: "一阶5级", BreakCritical: 80, Protect: 70},
		6: {Name: "二阶1级", BreakCritical: 100, Protect: 80},
		7: {Name: "二阶2级", BreakCritical: 105, Protect: 85},
		8: {Name: "二阶3级", BreakCritical: 110, Protect: 90},
		9: {Name: "二阶4级", BreakCritical: 115, Protect: 95},
		10: {Name: "二阶5级", BreakCritical: 120, Protect: 100},
		11: {Name: "三阶1级", BreakCritical: 140, Protect: 110},
		12: {Name: "三阶2级", BreakCritical: 145, Protect: 115},
		13: {Name: "三阶3级", BreakCritical: 150, Protect: 120},
		14: {Name: "三阶4级", BreakCritical: 155, Protect: 125},
		15: {Name: "三阶5级", BreakCritical: 160, Protect: 130},
		16: {Name: "四阶1级", BreakCritical: 180, Protect: 140},
		17: {Name: "四阶2级", BreakCritical: 185, Protect: 145},
		18: {Name: "四阶3级", BreakCritical: 190, Protect: 150},
		19: {Name: "四阶4级", BreakCritical: 195, Protect: 155},
		20: {Name: "四阶5级", BreakCritical: 200, Protect: 160},
		21: {Name: "五阶1级", BreakCritical: 230, Protect: 180},
		22: {Name: "五阶2级", BreakCritical: 235, Protect: 185},
		23: {Name: "五阶3级", BreakCritical: 240, Protect: 190},
		24: {Name: "五阶4级", BreakCritical: 245, Protect: 195},
		25: {Name: "五阶5级", BreakCritical: 250, Protect: 200},
		26: {Name: "六阶1级", BreakCritical: 280, Protect: 220},
		27: {Name: "六阶2级", BreakCritical: 285, Protect: 225},
		28: {Name: "六阶3级", BreakCritical: 290, Protect: 230},
		29: {Name: "六阶4级", BreakCritical: 295, Protect: 235},
		30: {Name: "六阶5级", BreakCritical: 300, Protect: 240},
		31: {Name: "七阶1级", BreakCritical: 330, Protect: 260},
		32: {Name: "七阶2级", BreakCritical: 335, Protect: 265},
		33: {Name: "七阶3级", BreakCritical: 340, Protect: 270},
		34: {Name: "七阶4级", BreakCritical: 345, Protect: 275},
		35: {Name: "七阶5级", BreakCritical: 350, Protect: 280},
		36: {Name: "八阶1级", BreakCritical: 380, Protect: 300},
		37: {Name: "八阶2级", BreakCritical: 385, Protect: 305},
		38: {Name: "八阶3级", BreakCritical: 390, Protect: 310},
		39: {Name: "八阶4级", BreakCritical: 395, Protect: 315},
		40: {Name: "八阶5级", BreakCritical: 400, Protect: 320},
		41: {Name: "九阶1级", BreakCritical: 430, Protect: 340},
		42: {Name: "九阶2级", BreakCritical: 435, Protect: 345},
		43: {Name: "九阶3级", BreakCritical: 440, Protect: 350},
		44: {Name: "九阶4级", BreakCritical: 445, Protect: 355},
		45: {Name: "九阶5级", BreakCritical: 450, Protect: 360},
		46: {Name: "十阶1级", BreakCritical: 480, Protect: 380},
		47: {Name: "十阶2级", BreakCritical: 485, Protect: 385},
		48: {Name: "十阶3级", BreakCritical: 490, Protect: 390},
		49: {Name: "十阶4级", BreakCritical: 495, Protect: 395},
		50: {Name: "十阶5级", BreakCritical: 500, Protect: 400},
	},
	11: {
		1: {Name: "一阶1级", BreakBlock: 60, FirstAttack: 1000},
		2: {Name: "一阶2级", BreakBlock: 65, FirstAttack: 1100},
		3: {Name: "一阶3级", BreakBlock: 70, FirstAttack: 1200},
		4: {Name: "一阶4级", BreakBlock: 75, FirstAttack: 1300},
		5: {Name: "一阶5级", BreakBlock: 80, FirstAttack: 1400},
		6: {Name: "二阶1级", BreakBlock: 100, FirstAttack: 1600},
		7: {Name: "二阶2级", BreakBlock: 105, FirstAttack: 1700},
		8: {Name: "二阶3级", BreakBlock: 110, FirstAttack: 1800},
		9: {Name: "二阶4级", BreakBlock: 115, FirstAttack: 1900},
		10: {Name: "二阶5级", BreakBlock: 120, FirstAttack: 2000},
		11: {Name: "三阶1级", BreakBlock: 140, FirstAttack: 2200},
		12: {Name: "三阶2级", BreakBlock: 145, FirstAttack: 2300},
		13: {Name: "三阶3级", BreakBlock: 150, FirstAttack: 2400},
		14: {Name: "三阶4级", BreakBlock: 155, FirstAttack: 2500},
		15: {Name: "三阶5级", BreakBlock: 160, FirstAttack: 2600},
		16: {Name: "四阶1级", BreakBlock: 180, FirstAttack: 2800},
		17: {Name: "四阶2级", BreakBlock: 185, FirstAttack: 2900},
		18: {Name: "四阶3级", BreakBlock: 190, FirstAttack: 3000},
		19: {Name: "四阶4级", BreakBlock: 195, FirstAttack: 3100},
		20: {Name: "四阶5级", BreakBlock: 200, FirstAttack: 3200},
		21: {Name: "五阶1级", BreakBlock: 230, FirstAttack: 3600},
		22: {Name: "五阶2级", BreakBlock: 235, FirstAttack: 3700},
		23: {Name: "五阶3级", BreakBlock: 240, FirstAttack: 3800},
		24: {Name: "五阶4级", BreakBlock: 245, FirstAttack: 3900},
		25: {Name: "五阶5级", BreakBlock: 250, FirstAttack: 4000},
		26: {Name: "六阶1级", BreakBlock: 280, FirstAttack: 4400},
		27: {Name: "六阶2级", BreakBlock: 285, FirstAttack: 4500},
		28: {Name: "六阶3级", BreakBlock: 290, FirstAttack: 4600},
		29: {Name: "六阶4级", BreakBlock: 295, FirstAttack: 4700},
		30: {Name: "六阶5级", BreakBlock: 300, FirstAttack: 4800},
		31: {Name: "七阶1级", BreakBlock: 330, FirstAttack: 5200},
		32: {Name: "七阶2级", BreakBlock: 335, FirstAttack: 5300},
		33: {Name: "七阶3级", BreakBlock: 340, FirstAttack: 5400},
		34: {Name: "七阶4级", BreakBlock: 345, FirstAttack: 5500},
		35: {Name: "七阶5级", BreakBlock: 350, FirstAttack: 5600},
		36: {Name: "八阶1级", BreakBlock: 380, FirstAttack: 6000},
		37: {Name: "八阶2级", BreakBlock: 385, FirstAttack: 6100},
		38: {Name: "八阶3级", BreakBlock: 390, FirstAttack: 6200},
		39: {Name: "八阶4级", BreakBlock: 395, FirstAttack: 6300},
		40: {Name: "八阶5级", BreakBlock: 400, FirstAttack: 6400},
		41: {Name: "九阶1级", BreakBlock: 430, FirstAttack: 6800},
		42: {Name: "九阶2级", BreakBlock: 435, FirstAttack: 6900},
		43: {Name: "九阶3级", BreakBlock: 440, FirstAttack: 7000},
		44: {Name: "九阶4级", BreakBlock: 445, FirstAttack: 7100},
		45: {Name: "九阶5级", BreakBlock: 450, FirstAttack: 7200},
		46: {Name: "十阶1级", BreakBlock: 480, FirstAttack: 7600},
		47: {Name: "十阶2级", BreakBlock: 485, FirstAttack: 7700},
		48: {Name: "十阶3级", BreakBlock: 490, FirstAttack: 7800},
		49: {Name: "十阶4级", BreakBlock: 495, FirstAttack: 7900},
		50: {Name: "十阶5级", BreakBlock: 500, FirstAttack: 8000},
	},
	12: {
		1: {Name: "一阶1级", PofangEffect: 30, Critical: 60},
		2: {Name: "一阶2级", PofangEffect: 30, Critical: 70},
		3: {Name: "一阶3级", PofangEffect: 30, Critical: 70},
		4: {Name: "一阶4级", PofangEffect: 40, Critical: 80},
		5: {Name: "一阶5级", PofangEffect: 40, Critical: 80},
		6: {Name: "二阶1级", PofangEffect: 40, Critical: 100},
		7: {Name: "二阶2级", PofangEffect: 50, Critical: 110},
		8: {Name: "二阶3级", PofangEffect: 50, Critical: 110},
		9: {Name: "二阶4级", PofangEffect: 50, Critical: 120},
		10: {Name: "二阶5级", PofangEffect: 50, Critical: 120},
		11: {Name: "三阶1级", PofangEffect: 60, Critical: 140},
		12: {Name: "三阶2级", PofangEffect: 60, Critical: 150},
		13: {Name: "三阶3级", PofangEffect: 60, Critical: 150},
		14: {Name: "三阶4级", PofangEffect: 60, Critical: 160},
		15: {Name: "三阶5级", PofangEffect: 60, Critical: 160},
		16: {Name: "四阶1级", PofangEffect: 70, Critical: 180},
		17: {Name: "四阶2级", PofangEffect: 70, Critical: 190},
		18: {Name: "四阶3级", PofangEffect: 70, Critical: 190},
		19: {Name: "四阶4级", PofangEffect: 80, Critical: 200},
		20: {Name: "四阶5级", PofangEffect: 80, Critical: 200},
		21: {Name: "五阶1级", PofangEffect: 80, Critical: 230},
		22: {Name: "五阶2级", PofangEffect: 80, Critical: 240},
		23: {Name: "五阶3级", PofangEffect: 90, Critical: 240},
		24: {Name: "五阶4级", PofangEffect: 90, Critical: 250},
		25: {Name: "五阶5级", PofangEffect: 90, Critical: 250},
		26: {Name: "六阶1级", PofangEffect: 100, Critical: 280},
		27: {Name: "六阶2级", PofangEffect: 100, Critical: 290},
		28: {Name: "六阶3级", PofangEffect: 100, Critical: 290},
		29: {Name: "六阶4级", PofangEffect: 110, Critical: 300},
		30: {Name: "六阶5级", PofangEffect: 110, Critical: 300},
		31: {Name: "七阶1级", PofangEffect: 120, Critical: 330},
		32: {Name: "七阶2级", PofangEffect: 120, Critical: 340},
		33: {Name: "七阶3级", PofangEffect: 120, Critical: 340},
		34: {Name: "七阶4级", PofangEffect: 120, Critical: 350},
		35: {Name: "七阶5级", PofangEffect: 130, Critical: 350},
		36: {Name: "八阶1级", PofangEffect: 140, Critical: 380},
		37: {Name: "八阶2级", PofangEffect: 140, Critical: 390},
		38: {Name: "八阶3级", PofangEffect: 140, Critical: 390},
		39: {Name: "八阶4级", PofangEffect: 140, Critical: 400},
		40: {Name: "八阶5级", PofangEffect: 140, Critical: 400},
		41: {Name: "九阶1级", PofangEffect: 150, Critical: 430},
		42: {Name: "九阶2级", PofangEffect: 160, Critical: 440},
		43: {Name: "九阶3级", PofangEffect: 160, Critical: 440},
		44: {Name: "九阶4级", PofangEffect: 160, Critical: 450},
		45: {Name: "九阶5级", PofangEffect: 160, Critical: 450},
		46: {Name: "十阶1级", PofangEffect: 170, Critical: 480},
		47: {Name: "十阶2级", PofangEffect: 170, Critical: 490},
		48: {Name: "十阶3级", PofangEffect: 180, Critical: 490},
		49: {Name: "十阶4级", PofangEffect: 180, Critical: 500},
		50: {Name: "十阶5级", PofangEffect: 180, Critical: 500},
	},
}

// SantWeaponStarAdditions 对应官方 SantWeaponTypeData.santWeaponUpgradeList (1~6星属性百分比加成)。
var SantWeaponStarAdditions = [7]int32{0, 5, 12, 20, 29, 39, 50}

// SantWeaponFirstAttackAddons 对应官方 SantWeaponUtil.FirstAttackAddon (6件1~6星圣器先攻值加成)。
var SantWeaponFirstAttackAddons = [7]int32{0, 500, 1200, 2000, 3000, 4000, 5000}

// santWeaponTotalLevelAddons 对应官方 SantWeaponTypeData.santWeaponAddonList (集齐36件圣器后总等级1~300抵御加成)。
var santWeaponTotalLevelAddons = map[int32][2]int32{
	1: {10, 10}, 2: {11, 11}, 3: {12, 12}, 4: {13, 13}, 5: {14, 14},
	6: {15, 15}, 7: {16, 16}, 8: {17, 17}, 9: {18, 18}, 10: {19, 19},
	11: {20, 20}, 12: {21, 21}, 13: {22, 22}, 14: {23, 23}, 15: {24, 24},
	16: {25, 25}, 17: {26, 26}, 18: {27, 27}, 19: {28, 28}, 20: {29, 29},
	21: {30, 30}, 22: {31, 31}, 23: {32, 32}, 24: {33, 33}, 25: {34, 34},
	26: {35, 35}, 27: {36, 36}, 28: {37, 37}, 29: {38, 38}, 30: {39, 39},
	31: {40, 40}, 32: {41, 41}, 33: {42, 42}, 34: {43, 43}, 35: {44, 44},
	36: {45, 45}, 37: {46, 46}, 38: {47, 47}, 39: {48, 48}, 40: {49, 49},
	41: {50, 50}, 42: {51, 51}, 43: {52, 52}, 44: {53, 53}, 45: {54, 54},
	46: {55, 55}, 47: {56, 56}, 48: {57, 57}, 49: {58, 58}, 50: {59, 59},
	51: {60, 60}, 52: {61, 61}, 53: {62, 62}, 54: {63, 63}, 55: {64, 64},
	56: {65, 65}, 57: {66, 66}, 58: {67, 67}, 59: {68, 68}, 60: {69, 69},
	61: {70, 70}, 62: {71, 71}, 63: {72, 72}, 64: {73, 73}, 65: {74, 74},
	66: {75, 75}, 67: {76, 76}, 68: {77, 77}, 69: {78, 78}, 70: {79, 79},
	71: {80, 80}, 72: {81, 81}, 73: {82, 82}, 74: {83, 83}, 75: {84, 84},
	76: {85, 85}, 77: {86, 86}, 78: {87, 87}, 79: {88, 88}, 80: {89, 89},
	81: {90, 90}, 82: {91, 91}, 83: {92, 92}, 84: {93, 93}, 85: {94, 94},
	86: {95, 95}, 87: {96, 96}, 88: {97, 97}, 89: {98, 98}, 90: {99, 99},
	91: {100, 100}, 92: {101, 101}, 93: {102, 102}, 94: {103, 103}, 95: {104, 104},
	96: {105, 105}, 97: {106, 106}, 98: {107, 107}, 99: {108, 108}, 100: {109, 109},
	101: {110, 110}, 102: {111, 111}, 103: {112, 112}, 104: {113, 113}, 105: {114, 114},
	106: {115, 115}, 107: {116, 116}, 108: {117, 117}, 109: {118, 118}, 110: {119, 119},
	111: {120, 120}, 112: {121, 121}, 113: {122, 122}, 114: {123, 123}, 115: {124, 124},
	116: {125, 125}, 117: {126, 126}, 118: {127, 127}, 119: {128, 128}, 120: {129, 129},
	121: {130, 130}, 122: {131, 131}, 123: {132, 132}, 124: {133, 133}, 125: {134, 134},
	126: {135, 135}, 127: {136, 136}, 128: {137, 137}, 129: {138, 138}, 130: {139, 139},
	131: {140, 140}, 132: {141, 141}, 133: {142, 142}, 134: {143, 143}, 135: {144, 144},
	136: {145, 145}, 137: {146, 146}, 138: {147, 147}, 139: {148, 148}, 140: {149, 149},
	141: {150, 150}, 142: {151, 151}, 143: {152, 152}, 144: {153, 153}, 145: {154, 154},
	146: {155, 155}, 147: {156, 156}, 148: {157, 157}, 149: {158, 158}, 150: {159, 159},
	151: {160, 160}, 152: {161, 161}, 153: {162, 162}, 154: {163, 163}, 155: {164, 164},
	156: {165, 165}, 157: {166, 166}, 158: {167, 167}, 159: {168, 168}, 160: {169, 169},
	161: {170, 170}, 162: {171, 171}, 163: {172, 172}, 164: {173, 173}, 165: {174, 174},
	166: {175, 175}, 167: {176, 176}, 168: {177, 177}, 169: {178, 178}, 170: {179, 179},
	171: {180, 180}, 172: {181, 181}, 173: {182, 182}, 174: {183, 183}, 175: {184, 184},
	176: {185, 185}, 177: {186, 186}, 178: {187, 187}, 179: {188, 188}, 180: {189, 189},
	181: {190, 190}, 182: {191, 191}, 183: {192, 192}, 184: {193, 193}, 185: {194, 194},
	186: {195, 195}, 187: {196, 196}, 188: {197, 197}, 189: {198, 198}, 190: {199, 199},
	191: {200, 200}, 192: {201, 201}, 193: {202, 202}, 194: {203, 203}, 195: {204, 204},
	196: {205, 205}, 197: {206, 206}, 198: {207, 207}, 199: {208, 208}, 200: {209, 209},
	201: {210, 210}, 202: {211, 211}, 203: {212, 212}, 204: {213, 213}, 205: {214, 214},
	206: {215, 215}, 207: {216, 216}, 208: {217, 217}, 209: {218, 218}, 210: {219, 219},
	211: {220, 220}, 212: {221, 221}, 213: {222, 222}, 214: {223, 223}, 215: {224, 224},
	216: {225, 225}, 217: {226, 226}, 218: {227, 227}, 219: {228, 228}, 220: {229, 229},
	221: {230, 230}, 222: {231, 231}, 223: {232, 232}, 224: {233, 233}, 225: {234, 234},
	226: {235, 235}, 227: {236, 236}, 228: {237, 237}, 229: {238, 238}, 230: {239, 239},
	231: {240, 240}, 232: {241, 241}, 233: {242, 242}, 234: {243, 243}, 235: {244, 244},
	236: {245, 245}, 237: {246, 246}, 238: {247, 247}, 239: {248, 248}, 240: {249, 249},
	241: {250, 250}, 242: {251, 251}, 243: {252, 252}, 244: {253, 253}, 245: {254, 254},
	246: {255, 255}, 247: {256, 256}, 248: {257, 257}, 249: {258, 258}, 250: {259, 259},
	251: {260, 260}, 252: {261, 261}, 253: {262, 262}, 254: {263, 263}, 255: {264, 264},
	256: {265, 265}, 257: {266, 266}, 258: {267, 267}, 259: {268, 268}, 260: {269, 269},
	261: {270, 270}, 262: {271, 271}, 263: {272, 272}, 264: {273, 273}, 265: {274, 274},
	266: {275, 275}, 267: {276, 276}, 268: {277, 277}, 269: {278, 278}, 270: {279, 279},
	271: {280, 280}, 272: {281, 281}, 273: {282, 282}, 274: {283, 283}, 275: {284, 284},
	276: {285, 285}, 277: {286, 286}, 278: {287, 287}, 279: {288, 288}, 280: {289, 289},
	281: {290, 290}, 282: {291, 291}, 283: {292, 292}, 284: {293, 293}, 285: {294, 294},
	286: {295, 295}, 287: {296, 296}, 288: {297, 297}, 289: {298, 298}, 290: {299, 299},
	291: {300, 300}, 292: {301, 301}, 293: {302, 302}, 294: {303, 303}, 295: {304, 304},
	296: {305, 305}, 297: {306, 306}, 298: {307, 307}, 299: {308, 308}, 300: {310, 310},
}

// LingCaiCatalog 收录官方全部 57 种圣器嵌灵灵材元数据。
var LingCaiCatalog = map[int32]LingCaiMeta{
	2: {ID: 2, Name: "生命赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 1, AttrName: "生命", DisplayVal: 10000},
	3: {ID: 3, Name: "普攻赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 2, AttrName: "普攻", DisplayVal: 5000},
	4: {ID: 4, Name: "绝攻赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 6, AttrName: "绝攻", DisplayVal: 5000},
	5: {ID: 5, Name: "普防赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 3, AttrName: "普防", DisplayVal: 5000},
	6: {ID: 6, Name: "绝防赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 7, AttrName: "绝防", DisplayVal: 5000},
	7: {ID: 7, Name: "法攻赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 4, AttrName: "法攻", DisplayVal: 5000},
	8: {ID: 8, Name: "法防赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 5, AttrName: "法防", DisplayVal: 5000},
	9: {ID: 9, Name: "暴击赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 11, AttrName: "暴击等级", DisplayVal: 200},
	10: {ID: 10, Name: "韧性赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 14, AttrName: "韧性等级", DisplayVal: 200},
	11: {ID: 11, Name: "命中赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 8, AttrName: "命中等级", DisplayVal: 200},
	12: {ID: 12, Name: "闪避赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 10, AttrName: "闪避等级", DisplayVal: 200},
	13: {ID: 13, Name: "挡格赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 9, AttrName: "挡格等级", DisplayVal: 200},
	14: {ID: 14, Name: "破击赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 13, AttrName: "破击等级", DisplayVal: 200},
	15: {ID: 15, Name: "必杀赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 15, AttrName: "必杀等级", DisplayVal: 200},
	16: {ID: 16, Name: "守护赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 16, AttrName: "守护等级", DisplayVal: 200},
	17: {ID: 17, Name: "穿透赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 30, AttrName: "破防等级", DisplayVal: 60},
	18: {ID: 18, Name: "透率赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 31, AttrName: "破防概率", DisplayVal: 60},
	19: {ID: 19, Name: "抵抗赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 34, AttrName: "抵御等级", DisplayVal: 60},
	20: {ID: 20, Name: "抗率赤铜", TypeID: 1, TypeName: "赤铜", TypeSign: "chitong", AttrType: 33, AttrName: "抵御概率", DisplayVal: 60},
	21: {ID: 21, Name: "生命秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 1, AttrName: "生命", DisplayVal: 20000},
	22: {ID: 22, Name: "普攻秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 2, AttrName: "普攻", DisplayVal: 10000},
	23: {ID: 23, Name: "绝攻秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 6, AttrName: "绝攻", DisplayVal: 10000},
	24: {ID: 24, Name: "普防秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 3, AttrName: "普防", DisplayVal: 10000},
	25: {ID: 25, Name: "绝防秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 7, AttrName: "绝防", DisplayVal: 10000},
	26: {ID: 26, Name: "法攻秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 4, AttrName: "法攻", DisplayVal: 10000},
	27: {ID: 27, Name: "法防秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 5, AttrName: "法防", DisplayVal: 10000},
	28: {ID: 28, Name: "暴击秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 11, AttrName: "暴击等级", DisplayVal: 400},
	29: {ID: 29, Name: "韧性秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 14, AttrName: "韧性等级", DisplayVal: 400},
	30: {ID: 30, Name: "命中秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 8, AttrName: "命中等级", DisplayVal: 400},
	31: {ID: 31, Name: "闪避秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 10, AttrName: "闪避等级", DisplayVal: 400},
	32: {ID: 32, Name: "挡格秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 9, AttrName: "挡格等级", DisplayVal: 400},
	33: {ID: 33, Name: "破击秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 13, AttrName: "破击等级", DisplayVal: 400},
	34: {ID: 34, Name: "必杀秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 15, AttrName: "必杀等级", DisplayVal: 400},
	35: {ID: 35, Name: "守护秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 16, AttrName: "守护等级", DisplayVal: 400},
	36: {ID: 36, Name: "穿透秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 30, AttrName: "破防等级", DisplayVal: 130},
	37: {ID: 37, Name: "透率秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 31, AttrName: "破防概率", DisplayVal: 130},
	38: {ID: 38, Name: "抵抗秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 34, AttrName: "抵御等级", DisplayVal: 130},
	39: {ID: 39, Name: "抗率秘银", TypeID: 2, TypeName: "秘银", TypeSign: "miyin", AttrType: 33, AttrName: "抵御概率", DisplayVal: 130},
	40: {ID: 40, Name: "生命浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 1, AttrName: "生命", DisplayVal: 30000},
	41: {ID: 41, Name: "普攻浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 2, AttrName: "普攻", DisplayVal: 15000},
	42: {ID: 42, Name: "绝攻浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 6, AttrName: "绝攻", DisplayVal: 15000},
	43: {ID: 43, Name: "普防浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 3, AttrName: "普防", DisplayVal: 15000},
	44: {ID: 44, Name: "绝防浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 7, AttrName: "绝防", DisplayVal: 15000},
	45: {ID: 45, Name: "法攻浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 4, AttrName: "法攻", DisplayVal: 15000},
	46: {ID: 46, Name: "法防浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 5, AttrName: "法防", DisplayVal: 15000},
	47: {ID: 47, Name: "暴击浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 11, AttrName: "暴击等级", DisplayVal: 600},
	48: {ID: 48, Name: "韧性浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 14, AttrName: "韧性等级", DisplayVal: 600},
	49: {ID: 49, Name: "命中浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 8, AttrName: "命中等级", DisplayVal: 600},
	50: {ID: 50, Name: "闪避浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 10, AttrName: "闪避等级", DisplayVal: 600},
	51: {ID: 51, Name: "挡格浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 9, AttrName: "挡格等级", DisplayVal: 600},
	52: {ID: 52, Name: "破击浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 13, AttrName: "破击等级", DisplayVal: 600},
	53: {ID: 53, Name: "必杀浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 15, AttrName: "必杀等级", DisplayVal: 600},
	54: {ID: 54, Name: "守护浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 16, AttrName: "守护等级", DisplayVal: 600},
	55: {ID: 55, Name: "穿透浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 30, AttrName: "破防等级", DisplayVal: 200},
	56: {ID: 56, Name: "透率浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 31, AttrName: "破防概率", DisplayVal: 200},
	57: {ID: 57, Name: "抵抗浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 34, AttrName: "抵御等级", DisplayVal: 200},
	58: {ID: 58, Name: "抗率浮金", TypeID: 3, TypeName: "浮金", TypeSign: "fujin", AttrType: 33, AttrName: "抵御概率", DisplayVal: 200},
}

// SantWeaponStarAddition 返回圣器星级（1~6星）对应的基础属性百分比加成。
func SantWeaponStarAddition(starLevel int32) int32 {
	if starLevel <= 0 {
		return 0
	}
	if starLevel > 6 {
		starLevel = 6
	}
	return SantWeaponStarAdditions[starLevel]
}

// SantWeaponLevelName 返回圣器等级中文名（如 50 -> "十阶5级"），回退按每 5 级一阶推导。
func SantWeaponLevelName(weaponID, level int32) string {
	if lvMap, ok := santWeaponLevels[weaponID]; ok {
		if lvMeta, ok2 := lvMap[level]; ok2 && lvMeta.Name != "" {
			return lvMeta.Name
		}
	}
	if level <= 0 {
		return "0 级"
	}
	stageNames := []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
	stage := int((level-1)/5) + 1
	sub := int((level-1)%5) + 1
	if stage >= 1 && stage < len(stageNames) {
		return fmt.Sprintf("%s阶%d级", stageNames[stage], sub)
	}
	return fmt.Sprintf("%d阶%d级", stage, sub)
}

// SantWeaponLevelAttrs 按官方 SantWeaponUtil.getAttrStr 计算圣器基础属性与星级加成属性：
// starBonus = ceil(addition * 0.01 * base)。
func SantWeaponLevelAttrs(weaponID, level, starLevel int32) (string, []SantWeaponAttr) {
	lvName := SantWeaponLevelName(weaponID, level)
	lvMap, ok := santWeaponLevels[weaponID]
	if !ok {
		return lvName, nil
	}
	lvMeta, ok := lvMap[level]
	if !ok {
		return lvName, nil
	}
	addition := SantWeaponStarAddition(starLevel)
	defs := []struct {
		name string
		val  int32
	}{
		{"生命", lvMeta.Health},
		{"先攻", lvMeta.FirstAttack},
		{"命中", lvMeta.Hit},
		{"挡格", lvMeta.Block},
		{"暴击", lvMeta.Critical},
		{"韧性", lvMeta.BreakCritical},
		{"闪避", lvMeta.Dodge},
		{"破击", lvMeta.BreakBlock},
		{"必杀", lvMeta.Kill},
		{"守护", lvMeta.Protect},
		{"破防等级", lvMeta.PofangEffect},
		{"破防概率", lvMeta.PofangProb},
	}
	var out []SantWeaponAttr
	for _, d := range defs {
		if d.val <= 0 {
			continue
		}
		var bonus int32
		if addition > 0 {
			bonus = int32(math.Ceil(float64(addition) * 0.01 * float64(d.val)))
		}
		out = append(out, SantWeaponAttr{
			Name:      d.name,
			Base:      d.val,
			StarBonus: bonus,
			Total:     d.val + bonus,
		})
	}
	return lvName, out
}

// EvalSantWeaponStarSuite 按官方 SantWeaponUtil.getFirstAttack 计算角色 6 件圣器星级先攻套装加成。
func EvalSantWeaponStarSuite(weapons []SantWeapon) SantWeaponStarSuiteStatus {
	var st SantWeaponStarSuiteStatus
	for star := 6; star >= 1; star-- {
		cnt := 0
		for _, w := range weapons {
			if int(w.StarLevel) >= star {
				cnt++
			}
		}
		if cnt >= 6 {
			st.ActiveStar = star
			st.ActiveFirstAtk = SantWeaponFirstAttackAddons[star]
			break
		}
	}
	if st.ActiveStar < 6 {
		next := st.ActiveStar + 1
		cnt := 0
		for _, w := range weapons {
			if int(w.StarLevel) >= next {
				cnt++
			}
		}
		st.NextStar = next
		st.NextCount = cnt
		st.NextFirstAtk = SantWeaponFirstAttackAddons[next]
	}
	return st
}

// EvalSantWeaponLingCaiSuite 按官方 McWeaponMount.updateFirstAttack 计算角色嵌灵灵材全属性加成：
//   - 9 件赤铜以上 -> 全属性 +1%
//   - 12 件秘银以上 -> 全属性 +3%
//   - 15 件浮金以上 -> 全属性 +5%
func EvalSantWeaponLingCaiSuite(weapons []SantWeapon) SantWeaponLingCaiSuiteStatus {
	var st SantWeaponLingCaiSuiteStatus
	for _, w := range weapons {
		for _, lc := range w.LingCais {
			meta, ok := LingCaiCatalog[lc.LingCaiID]
			if !ok {
				continue
			}
			st.TotalCount++
			switch meta.TypeSign {
			case "chitong":
				st.ChiTongCount++
				st.ChiTongPlus++
			case "miyin":
				st.MiYinCount++
				st.ChiTongPlus++
				st.MiYinPlus++
			case "fujin":
				st.FuJinCount++
				st.ChiTongPlus++
				st.MiYinPlus++
				st.FuJinPlus++
			}
		}
	}
	switch {
	case st.FuJinPlus >= 15:
		st.ActivePercent = 5
		st.ActiveLabel = "15件浮金以上灵材 (15/15)：全属性 +5%"
	case st.MiYinPlus >= 12:
		st.ActivePercent = 3
		st.ActiveLabel = "12件秘银以上灵材 (12/12)：全属性 +3%"
		st.NextLabel = "浮金以上灵材"
		st.NextPercent = 5
		st.NextCount = st.FuJinPlus
		st.NextNeed = 15
	case st.ChiTongPlus >= 9:
		st.ActivePercent = 1
		st.ActiveLabel = "9件赤铜以上灵材 (9/9)：全属性 +1%"
		st.NextLabel = "秘银以上灵材"
		st.NextPercent = 3
		st.NextCount = st.MiYinPlus
		st.NextNeed = 12
	default:
		st.NextLabel = "赤铜以上灵材"
		st.NextPercent = 1
		st.NextCount = st.ChiTongPlus
		st.NextNeed = 9
	}
	return st
}

// SantWeaponTotalLevelAddon 返回集齐 36 件圣器后，当前角色穿戴圣器总等级对应的抵御等级与抵御概率加成。
func SantWeaponTotalLevelAddon(totalRoleLevel int32) (antiEffect, antiProb int32) {
	if totalRoleLevel <= 0 {
		return 0, 0
	}
	if totalRoleLevel > 300 {
		totalRoleLevel = 300
	}
	v := santWeaponTotalLevelAddons[totalRoleLevel]
	return v[0], v[1]
}
