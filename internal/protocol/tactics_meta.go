package protocol

import (
	"fmt"
	"math"
)

// 兵法官方静态表（提取自 Main.swf TacticsTypeData / WarAttributeType / RefineryWorkshopType）。

const (
	TacticsCollectAddPoint = 2  // 每获得 1 个兵法阵型额外增加 2 个阵型点数
	TacticsCollectAddLimit = 1  // 每获得 1 个兵法阵型提高 1 点顺位点数分配上限
	TacticsBasePointLimit  = 20 // 顺位基础点数上限
)

type TacticsLevelMeta struct {
	Level        int32
	WantExp      int32
	ArrayPoint   int32
	Health       int32
	FirstAttack  int32
	Attack       int32
	Defense      int32
	MagicAttack  int32
	MagicDefense int32
	StuntAttack  int32
	StuntDefense int32
}

type TacticsDeployMeta struct {
	ID            int16
	Name          string
	SkillID       int32
	AssistSkillID int32
	UnlockLevel   int32
}

type TacticsDeployAdditionMeta struct {
	ID       int32
	DeployID int16
	Seq      int8
	AddType  int32
	AddValue int32
	PerValue int32
}

type TacticsEyeSkillMeta struct {
	ID          int32
	Name        string
	Description string
}

type TacticsRefinerySkillMeta struct {
	DeployID  int16
	SkillType int8 // 1 = 主阵天品技能, 2 = 辅阵天品技能
	Name      string
	Desc      string
}

var tacticsLevelMetaMap = map[int32]TacticsLevelMeta{
	1:   {Level: 1, WantExp: 1500, ArrayPoint: 1, Health: 500, FirstAttack: 50, Attack: 200, Defense: 200, MagicAttack: 180, MagicDefense: 120, StuntAttack: 180, StuntDefense: 180},
	2:   {Level: 2, WantExp: 3000, ArrayPoint: 2, Health: 800, FirstAttack: 70, Attack: 300, Defense: 300, MagicAttack: 270, MagicDefense: 180, StuntAttack: 270, StuntDefense: 270},
	3:   {Level: 3, WantExp: 4500, ArrayPoint: 3, Health: 1100, FirstAttack: 90, Attack: 400, Defense: 400, MagicAttack: 360, MagicDefense: 240, StuntAttack: 360, StuntDefense: 360},
	4:   {Level: 4, WantExp: 6000, ArrayPoint: 4, Health: 1400, FirstAttack: 110, Attack: 500, Defense: 500, MagicAttack: 450, MagicDefense: 300, StuntAttack: 450, StuntDefense: 450},
	5:   {Level: 5, WantExp: 8000, ArrayPoint: 5, Health: 1700, FirstAttack: 130, Attack: 600, Defense: 600, MagicAttack: 540, MagicDefense: 360, StuntAttack: 540, StuntDefense: 540},
	6:   {Level: 6, WantExp: 10000, ArrayPoint: 6, Health: 2000, FirstAttack: 150, Attack: 700, Defense: 700, MagicAttack: 630, MagicDefense: 420, StuntAttack: 630, StuntDefense: 630},
	7:   {Level: 7, WantExp: 12000, ArrayPoint: 7, Health: 2300, FirstAttack: 170, Attack: 800, Defense: 800, MagicAttack: 720, MagicDefense: 480, StuntAttack: 720, StuntDefense: 720},
	8:   {Level: 8, WantExp: 14000, ArrayPoint: 8, Health: 2600, FirstAttack: 190, Attack: 900, Defense: 900, MagicAttack: 810, MagicDefense: 540, StuntAttack: 810, StuntDefense: 810},
	9:   {Level: 9, WantExp: 16000, ArrayPoint: 9, Health: 2900, FirstAttack: 210, Attack: 1000, Defense: 1000, MagicAttack: 900, MagicDefense: 600, StuntAttack: 900, StuntDefense: 900},
	10:  {Level: 10, WantExp: 18000, ArrayPoint: 10, Health: 3200, FirstAttack: 230, Attack: 1100, Defense: 1100, MagicAttack: 990, MagicDefense: 660, StuntAttack: 990, StuntDefense: 990},
	11:  {Level: 11, WantExp: 20000, ArrayPoint: 11, Health: 3500, FirstAttack: 250, Attack: 1200, Defense: 1200, MagicAttack: 1080, MagicDefense: 720, StuntAttack: 1080, StuntDefense: 1080},
	12:  {Level: 12, WantExp: 23000, ArrayPoint: 12, Health: 3800, FirstAttack: 270, Attack: 1300, Defense: 1300, MagicAttack: 1170, MagicDefense: 780, StuntAttack: 1170, StuntDefense: 1170},
	13:  {Level: 13, WantExp: 26000, ArrayPoint: 13, Health: 4100, FirstAttack: 290, Attack: 1400, Defense: 1400, MagicAttack: 1260, MagicDefense: 840, StuntAttack: 1260, StuntDefense: 1260},
	14:  {Level: 14, WantExp: 29000, ArrayPoint: 14, Health: 4400, FirstAttack: 310, Attack: 1500, Defense: 1500, MagicAttack: 1350, MagicDefense: 900, StuntAttack: 1350, StuntDefense: 1350},
	15:  {Level: 15, WantExp: 32000, ArrayPoint: 15, Health: 4700, FirstAttack: 330, Attack: 1600, Defense: 1600, MagicAttack: 1440, MagicDefense: 960, StuntAttack: 1440, StuntDefense: 1440},
	16:  {Level: 16, WantExp: 35000, ArrayPoint: 16, Health: 5000, FirstAttack: 350, Attack: 1700, Defense: 1700, MagicAttack: 1530, MagicDefense: 1020, StuntAttack: 1530, StuntDefense: 1530},
	17:  {Level: 17, WantExp: 40000, ArrayPoint: 17, Health: 5300, FirstAttack: 370, Attack: 1800, Defense: 1800, MagicAttack: 1620, MagicDefense: 1080, StuntAttack: 1620, StuntDefense: 1620},
	18:  {Level: 18, WantExp: 45000, ArrayPoint: 18, Health: 5600, FirstAttack: 390, Attack: 1900, Defense: 1900, MagicAttack: 1710, MagicDefense: 1140, StuntAttack: 1710, StuntDefense: 1710},
	19:  {Level: 19, WantExp: 50000, ArrayPoint: 19, Health: 5900, FirstAttack: 410, Attack: 2000, Defense: 2000, MagicAttack: 1800, MagicDefense: 1200, StuntAttack: 1800, StuntDefense: 1800},
	20:  {Level: 20, WantExp: 55000, ArrayPoint: 20, Health: 6200, FirstAttack: 430, Attack: 2100, Defense: 2100, MagicAttack: 1890, MagicDefense: 1260, StuntAttack: 1890, StuntDefense: 1890},
	21:  {Level: 21, WantExp: 60000, ArrayPoint: 21, Health: 6500, FirstAttack: 450, Attack: 2200, Defense: 2200, MagicAttack: 1980, MagicDefense: 1320, StuntAttack: 1980, StuntDefense: 1980},
	22:  {Level: 22, WantExp: 65000, ArrayPoint: 22, Health: 6800, FirstAttack: 470, Attack: 2300, Defense: 2300, MagicAttack: 2070, MagicDefense: 1380, StuntAttack: 2070, StuntDefense: 2070},
	23:  {Level: 23, WantExp: 70000, ArrayPoint: 23, Health: 7100, FirstAttack: 490, Attack: 2400, Defense: 2400, MagicAttack: 2160, MagicDefense: 1440, StuntAttack: 2160, StuntDefense: 2160},
	24:  {Level: 24, WantExp: 75000, ArrayPoint: 24, Health: 7400, FirstAttack: 510, Attack: 2500, Defense: 2500, MagicAttack: 2250, MagicDefense: 1500, StuntAttack: 2250, StuntDefense: 2250},
	25:  {Level: 25, WantExp: 80000, ArrayPoint: 25, Health: 7700, FirstAttack: 530, Attack: 2600, Defense: 2600, MagicAttack: 2340, MagicDefense: 1560, StuntAttack: 2340, StuntDefense: 2340},
	26:  {Level: 26, WantExp: 88000, ArrayPoint: 26, Health: 8000, FirstAttack: 550, Attack: 2700, Defense: 2700, MagicAttack: 2430, MagicDefense: 1620, StuntAttack: 2430, StuntDefense: 2430},
	27:  {Level: 27, WantExp: 96000, ArrayPoint: 27, Health: 8300, FirstAttack: 570, Attack: 2800, Defense: 2800, MagicAttack: 2520, MagicDefense: 1680, StuntAttack: 2520, StuntDefense: 2520},
	28:  {Level: 28, WantExp: 104000, ArrayPoint: 28, Health: 8600, FirstAttack: 590, Attack: 2900, Defense: 2900, MagicAttack: 2610, MagicDefense: 1740, StuntAttack: 2610, StuntDefense: 2610},
	29:  {Level: 29, WantExp: 112000, ArrayPoint: 29, Health: 8900, FirstAttack: 610, Attack: 3000, Defense: 3000, MagicAttack: 2700, MagicDefense: 1800, StuntAttack: 2700, StuntDefense: 2700},
	30:  {Level: 30, WantExp: 120000, ArrayPoint: 30, Health: 9200, FirstAttack: 630, Attack: 3100, Defense: 3100, MagicAttack: 2790, MagicDefense: 1860, StuntAttack: 2790, StuntDefense: 2790},
	31:  {Level: 31, WantExp: 128000, ArrayPoint: 31, Health: 9500, FirstAttack: 650, Attack: 3200, Defense: 3200, MagicAttack: 2880, MagicDefense: 1920, StuntAttack: 2880, StuntDefense: 2880},
	32:  {Level: 32, WantExp: 136000, ArrayPoint: 32, Health: 9800, FirstAttack: 670, Attack: 3300, Defense: 3300, MagicAttack: 2970, MagicDefense: 1980, StuntAttack: 2970, StuntDefense: 2970},
	33:  {Level: 33, WantExp: 144000, ArrayPoint: 33, Health: 10100, FirstAttack: 690, Attack: 3400, Defense: 3400, MagicAttack: 3060, MagicDefense: 2040, StuntAttack: 3060, StuntDefense: 3060},
	34:  {Level: 34, WantExp: 152000, ArrayPoint: 34, Health: 10400, FirstAttack: 710, Attack: 3500, Defense: 3500, MagicAttack: 3150, MagicDefense: 2100, StuntAttack: 3150, StuntDefense: 3150},
	35:  {Level: 35, WantExp: 160000, ArrayPoint: 35, Health: 10700, FirstAttack: 730, Attack: 3600, Defense: 3600, MagicAttack: 3240, MagicDefense: 2160, StuntAttack: 3240, StuntDefense: 3240},
	36:  {Level: 36, WantExp: 168000, ArrayPoint: 36, Health: 11000, FirstAttack: 750, Attack: 3700, Defense: 3700, MagicAttack: 3330, MagicDefense: 2220, StuntAttack: 3330, StuntDefense: 3330},
	37:  {Level: 37, WantExp: 176000, ArrayPoint: 37, Health: 11300, FirstAttack: 770, Attack: 3800, Defense: 3800, MagicAttack: 3420, MagicDefense: 2280, StuntAttack: 3420, StuntDefense: 3420},
	38:  {Level: 38, WantExp: 184000, ArrayPoint: 38, Health: 11600, FirstAttack: 790, Attack: 3900, Defense: 3900, MagicAttack: 3510, MagicDefense: 2340, StuntAttack: 3510, StuntDefense: 3510},
	39:  {Level: 39, WantExp: 192000, ArrayPoint: 39, Health: 11900, FirstAttack: 810, Attack: 4000, Defense: 4000, MagicAttack: 3600, MagicDefense: 2400, StuntAttack: 3600, StuntDefense: 3600},
	40:  {Level: 40, WantExp: 200000, ArrayPoint: 40, Health: 12200, FirstAttack: 830, Attack: 4100, Defense: 4100, MagicAttack: 3690, MagicDefense: 2460, StuntAttack: 3690, StuntDefense: 3690},
	41:  {Level: 41, WantExp: 210000, ArrayPoint: 41, Health: 12500, FirstAttack: 850, Attack: 4200, Defense: 4200, MagicAttack: 3780, MagicDefense: 2520, StuntAttack: 3780, StuntDefense: 3780},
	42:  {Level: 42, WantExp: 220000, ArrayPoint: 42, Health: 12800, FirstAttack: 870, Attack: 4300, Defense: 4300, MagicAttack: 3870, MagicDefense: 2580, StuntAttack: 3870, StuntDefense: 3870},
	43:  {Level: 43, WantExp: 230000, ArrayPoint: 43, Health: 13100, FirstAttack: 890, Attack: 4400, Defense: 4400, MagicAttack: 3960, MagicDefense: 2640, StuntAttack: 3960, StuntDefense: 3960},
	44:  {Level: 44, WantExp: 240000, ArrayPoint: 44, Health: 13400, FirstAttack: 910, Attack: 4500, Defense: 4500, MagicAttack: 4050, MagicDefense: 2700, StuntAttack: 4050, StuntDefense: 4050},
	45:  {Level: 45, WantExp: 250000, ArrayPoint: 45, Health: 13700, FirstAttack: 930, Attack: 4600, Defense: 4600, MagicAttack: 4140, MagicDefense: 2760, StuntAttack: 4140, StuntDefense: 4140},
	46:  {Level: 46, WantExp: 260000, ArrayPoint: 46, Health: 14000, FirstAttack: 950, Attack: 4700, Defense: 4700, MagicAttack: 4230, MagicDefense: 2820, StuntAttack: 4230, StuntDefense: 4230},
	47:  {Level: 47, WantExp: 270000, ArrayPoint: 47, Health: 14300, FirstAttack: 970, Attack: 4800, Defense: 4800, MagicAttack: 4320, MagicDefense: 2880, StuntAttack: 4320, StuntDefense: 4320},
	48:  {Level: 48, WantExp: 280000, ArrayPoint: 48, Health: 14600, FirstAttack: 990, Attack: 4900, Defense: 4900, MagicAttack: 4410, MagicDefense: 2940, StuntAttack: 4410, StuntDefense: 4410},
	49:  {Level: 49, WantExp: 290000, ArrayPoint: 49, Health: 14900, FirstAttack: 1010, Attack: 5000, Defense: 5000, MagicAttack: 4500, MagicDefense: 3000, StuntAttack: 4500, StuntDefense: 4500},
	50:  {Level: 50, WantExp: 300000, ArrayPoint: 50, Health: 15200, FirstAttack: 1030, Attack: 5100, Defense: 5100, MagicAttack: 4590, MagicDefense: 3060, StuntAttack: 4590, StuntDefense: 4590},
	51:  {Level: 51, WantExp: 310000, ArrayPoint: 51, Health: 15500, FirstAttack: 1050, Attack: 5200, Defense: 5200, MagicAttack: 4680, MagicDefense: 3120, StuntAttack: 4680, StuntDefense: 4680},
	52:  {Level: 52, WantExp: 320000, ArrayPoint: 52, Health: 15800, FirstAttack: 1070, Attack: 5300, Defense: 5300, MagicAttack: 4770, MagicDefense: 3180, StuntAttack: 4770, StuntDefense: 4770},
	53:  {Level: 53, WantExp: 330000, ArrayPoint: 53, Health: 16100, FirstAttack: 1090, Attack: 5400, Defense: 5400, MagicAttack: 4860, MagicDefense: 3240, StuntAttack: 4860, StuntDefense: 4860},
	54:  {Level: 54, WantExp: 340000, ArrayPoint: 54, Health: 16400, FirstAttack: 1110, Attack: 5500, Defense: 5500, MagicAttack: 4950, MagicDefense: 3300, StuntAttack: 4950, StuntDefense: 4950},
	55:  {Level: 55, WantExp: 350000, ArrayPoint: 55, Health: 16700, FirstAttack: 1130, Attack: 5600, Defense: 5600, MagicAttack: 5040, MagicDefense: 3360, StuntAttack: 5040, StuntDefense: 5040},
	56:  {Level: 56, WantExp: 360000, ArrayPoint: 56, Health: 17000, FirstAttack: 1150, Attack: 5700, Defense: 5700, MagicAttack: 5130, MagicDefense: 3420, StuntAttack: 5130, StuntDefense: 5130},
	57:  {Level: 57, WantExp: 370000, ArrayPoint: 57, Health: 17300, FirstAttack: 1170, Attack: 5800, Defense: 5800, MagicAttack: 5220, MagicDefense: 3480, StuntAttack: 5220, StuntDefense: 5220},
	58:  {Level: 58, WantExp: 380000, ArrayPoint: 58, Health: 17600, FirstAttack: 1190, Attack: 5900, Defense: 5900, MagicAttack: 5310, MagicDefense: 3540, StuntAttack: 5310, StuntDefense: 5310},
	59:  {Level: 59, WantExp: 390000, ArrayPoint: 59, Health: 17900, FirstAttack: 1210, Attack: 6000, Defense: 6000, MagicAttack: 5400, MagicDefense: 3600, StuntAttack: 5400, StuntDefense: 5400},
	60:  {Level: 60, WantExp: 400000, ArrayPoint: 60, Health: 18200, FirstAttack: 1230, Attack: 6100, Defense: 6100, MagicAttack: 5490, MagicDefense: 3660, StuntAttack: 5490, StuntDefense: 5490},
	61:  {Level: 61, WantExp: 410000, ArrayPoint: 61, Health: 18500, FirstAttack: 1250, Attack: 6200, Defense: 6200, MagicAttack: 5580, MagicDefense: 3720, StuntAttack: 5580, StuntDefense: 5580},
	62:  {Level: 62, WantExp: 420000, ArrayPoint: 62, Health: 18800, FirstAttack: 1270, Attack: 6300, Defense: 6300, MagicAttack: 5670, MagicDefense: 3780, StuntAttack: 5670, StuntDefense: 5670},
	63:  {Level: 63, WantExp: 430000, ArrayPoint: 63, Health: 19100, FirstAttack: 1290, Attack: 6400, Defense: 6400, MagicAttack: 5760, MagicDefense: 3840, StuntAttack: 5760, StuntDefense: 5760},
	64:  {Level: 64, WantExp: 440000, ArrayPoint: 64, Health: 19400, FirstAttack: 1310, Attack: 6500, Defense: 6500, MagicAttack: 5850, MagicDefense: 3900, StuntAttack: 5850, StuntDefense: 5850},
	65:  {Level: 65, WantExp: 450000, ArrayPoint: 65, Health: 19700, FirstAttack: 1330, Attack: 6600, Defense: 6600, MagicAttack: 5940, MagicDefense: 3960, StuntAttack: 5940, StuntDefense: 5940},
	66:  {Level: 66, WantExp: 460000, ArrayPoint: 66, Health: 20000, FirstAttack: 1350, Attack: 6700, Defense: 6700, MagicAttack: 6030, MagicDefense: 4020, StuntAttack: 6030, StuntDefense: 6030},
	67:  {Level: 67, WantExp: 470000, ArrayPoint: 67, Health: 20300, FirstAttack: 1370, Attack: 6800, Defense: 6800, MagicAttack: 6120, MagicDefense: 4080, StuntAttack: 6120, StuntDefense: 6120},
	68:  {Level: 68, WantExp: 480000, ArrayPoint: 68, Health: 20600, FirstAttack: 1390, Attack: 6900, Defense: 6900, MagicAttack: 6210, MagicDefense: 4140, StuntAttack: 6210, StuntDefense: 6210},
	69:  {Level: 69, WantExp: 490000, ArrayPoint: 69, Health: 20900, FirstAttack: 1410, Attack: 7000, Defense: 7000, MagicAttack: 6300, MagicDefense: 4200, StuntAttack: 6300, StuntDefense: 6300},
	70:  {Level: 70, WantExp: 500000, ArrayPoint: 70, Health: 21200, FirstAttack: 1430, Attack: 7100, Defense: 7100, MagicAttack: 6390, MagicDefense: 4260, StuntAttack: 6390, StuntDefense: 6390},
	71:  {Level: 71, WantExp: 510000, ArrayPoint: 71, Health: 21500, FirstAttack: 1450, Attack: 7200, Defense: 7200, MagicAttack: 6480, MagicDefense: 4320, StuntAttack: 6480, StuntDefense: 6480},
	72:  {Level: 72, WantExp: 520000, ArrayPoint: 72, Health: 21800, FirstAttack: 1470, Attack: 7300, Defense: 7300, MagicAttack: 6570, MagicDefense: 4380, StuntAttack: 6570, StuntDefense: 6570},
	73:  {Level: 73, WantExp: 530000, ArrayPoint: 73, Health: 22100, FirstAttack: 1490, Attack: 7400, Defense: 7400, MagicAttack: 6660, MagicDefense: 4440, StuntAttack: 6660, StuntDefense: 6660},
	74:  {Level: 74, WantExp: 540000, ArrayPoint: 74, Health: 22400, FirstAttack: 1510, Attack: 7500, Defense: 7500, MagicAttack: 6750, MagicDefense: 4500, StuntAttack: 6750, StuntDefense: 6750},
	75:  {Level: 75, WantExp: 550000, ArrayPoint: 75, Health: 22700, FirstAttack: 1530, Attack: 7600, Defense: 7600, MagicAttack: 6840, MagicDefense: 4560, StuntAttack: 6840, StuntDefense: 6840},
	76:  {Level: 76, WantExp: 560000, ArrayPoint: 76, Health: 23000, FirstAttack: 1550, Attack: 7700, Defense: 7700, MagicAttack: 6930, MagicDefense: 4620, StuntAttack: 6930, StuntDefense: 6930},
	77:  {Level: 77, WantExp: 570000, ArrayPoint: 77, Health: 23300, FirstAttack: 1570, Attack: 7800, Defense: 7800, MagicAttack: 7020, MagicDefense: 4680, StuntAttack: 7020, StuntDefense: 7020},
	78:  {Level: 78, WantExp: 580000, ArrayPoint: 78, Health: 23600, FirstAttack: 1590, Attack: 7900, Defense: 7900, MagicAttack: 7110, MagicDefense: 4740, StuntAttack: 7110, StuntDefense: 7110},
	79:  {Level: 79, WantExp: 590000, ArrayPoint: 79, Health: 23900, FirstAttack: 1610, Attack: 8000, Defense: 8000, MagicAttack: 7200, MagicDefense: 4800, StuntAttack: 7200, StuntDefense: 7200},
	80:  {Level: 80, WantExp: 600000, ArrayPoint: 80, Health: 24200, FirstAttack: 1630, Attack: 8100, Defense: 8100, MagicAttack: 7290, MagicDefense: 4860, StuntAttack: 7290, StuntDefense: 7290},
	81:  {Level: 81, WantExp: 615000, ArrayPoint: 81, Health: 24500, FirstAttack: 1650, Attack: 8200, Defense: 8200, MagicAttack: 7380, MagicDefense: 4920, StuntAttack: 7380, StuntDefense: 7380},
	82:  {Level: 82, WantExp: 630000, ArrayPoint: 82, Health: 24800, FirstAttack: 1670, Attack: 8300, Defense: 8300, MagicAttack: 7470, MagicDefense: 4980, StuntAttack: 7470, StuntDefense: 7470},
	83:  {Level: 83, WantExp: 645000, ArrayPoint: 83, Health: 25100, FirstAttack: 1690, Attack: 8400, Defense: 8400, MagicAttack: 7560, MagicDefense: 5040, StuntAttack: 7560, StuntDefense: 7560},
	84:  {Level: 84, WantExp: 660000, ArrayPoint: 84, Health: 25400, FirstAttack: 1710, Attack: 8500, Defense: 8500, MagicAttack: 7650, MagicDefense: 5100, StuntAttack: 7650, StuntDefense: 7650},
	85:  {Level: 85, WantExp: 675000, ArrayPoint: 85, Health: 25700, FirstAttack: 1730, Attack: 8600, Defense: 8600, MagicAttack: 7740, MagicDefense: 5160, StuntAttack: 7740, StuntDefense: 7740},
	86:  {Level: 86, WantExp: 690000, ArrayPoint: 86, Health: 26000, FirstAttack: 1750, Attack: 8700, Defense: 8700, MagicAttack: 7830, MagicDefense: 5220, StuntAttack: 7830, StuntDefense: 7830},
	87:  {Level: 87, WantExp: 705000, ArrayPoint: 87, Health: 26300, FirstAttack: 1770, Attack: 8800, Defense: 8800, MagicAttack: 7920, MagicDefense: 5280, StuntAttack: 7920, StuntDefense: 7920},
	88:  {Level: 88, WantExp: 720000, ArrayPoint: 88, Health: 26600, FirstAttack: 1790, Attack: 8900, Defense: 8900, MagicAttack: 8010, MagicDefense: 5340, StuntAttack: 8010, StuntDefense: 8010},
	89:  {Level: 89, WantExp: 735000, ArrayPoint: 89, Health: 26900, FirstAttack: 1810, Attack: 9000, Defense: 9000, MagicAttack: 8100, MagicDefense: 5400, StuntAttack: 8100, StuntDefense: 8100},
	90:  {Level: 90, WantExp: 750000, ArrayPoint: 90, Health: 27200, FirstAttack: 1830, Attack: 9100, Defense: 9100, MagicAttack: 8190, MagicDefense: 5460, StuntAttack: 8190, StuntDefense: 8190},
	91:  {Level: 91, WantExp: 765000, ArrayPoint: 91, Health: 27500, FirstAttack: 1850, Attack: 9200, Defense: 9200, MagicAttack: 8280, MagicDefense: 5520, StuntAttack: 8280, StuntDefense: 8280},
	92:  {Level: 92, WantExp: 780000, ArrayPoint: 92, Health: 27800, FirstAttack: 1870, Attack: 9300, Defense: 9300, MagicAttack: 8370, MagicDefense: 5580, StuntAttack: 8370, StuntDefense: 8370},
	93:  {Level: 93, WantExp: 795000, ArrayPoint: 93, Health: 28100, FirstAttack: 1890, Attack: 9400, Defense: 9400, MagicAttack: 8460, MagicDefense: 5640, StuntAttack: 8460, StuntDefense: 8460},
	94:  {Level: 94, WantExp: 810000, ArrayPoint: 94, Health: 28400, FirstAttack: 1910, Attack: 9500, Defense: 9500, MagicAttack: 8550, MagicDefense: 5700, StuntAttack: 8550, StuntDefense: 8550},
	95:  {Level: 95, WantExp: 825000, ArrayPoint: 95, Health: 28700, FirstAttack: 1930, Attack: 9600, Defense: 9600, MagicAttack: 8640, MagicDefense: 5760, StuntAttack: 8640, StuntDefense: 8640},
	96:  {Level: 96, WantExp: 840000, ArrayPoint: 96, Health: 29000, FirstAttack: 1950, Attack: 9700, Defense: 9700, MagicAttack: 8730, MagicDefense: 5820, StuntAttack: 8730, StuntDefense: 8730},
	97:  {Level: 97, WantExp: 855000, ArrayPoint: 97, Health: 29300, FirstAttack: 1970, Attack: 9800, Defense: 9800, MagicAttack: 8820, MagicDefense: 5880, StuntAttack: 8820, StuntDefense: 8820},
	98:  {Level: 98, WantExp: 870000, ArrayPoint: 98, Health: 29600, FirstAttack: 1990, Attack: 9900, Defense: 9900, MagicAttack: 8910, MagicDefense: 5940, StuntAttack: 8910, StuntDefense: 8910},
	99:  {Level: 99, WantExp: 885000, ArrayPoint: 99, Health: 29900, FirstAttack: 2010, Attack: 10000, Defense: 10000, MagicAttack: 9000, MagicDefense: 6000, StuntAttack: 9000, StuntDefense: 9000},
	100: {Level: 100, WantExp: 900000, ArrayPoint: 100, Health: 30200, FirstAttack: 2030, Attack: 10100, Defense: 10100, MagicAttack: 9090, MagicDefense: 6060, StuntAttack: 9090, StuntDefense: 9090},
	101: {Level: 101, WantExp: 920000, ArrayPoint: 101, Health: 30500, FirstAttack: 2050, Attack: 10200, Defense: 10200, MagicAttack: 9180, MagicDefense: 6120, StuntAttack: 9180, StuntDefense: 9180},
	102: {Level: 102, WantExp: 940000, ArrayPoint: 102, Health: 30800, FirstAttack: 2070, Attack: 10300, Defense: 10300, MagicAttack: 9270, MagicDefense: 6180, StuntAttack: 9270, StuntDefense: 9270},
	103: {Level: 103, WantExp: 960000, ArrayPoint: 103, Health: 31100, FirstAttack: 2090, Attack: 10400, Defense: 10400, MagicAttack: 9360, MagicDefense: 6240, StuntAttack: 9360, StuntDefense: 9360},
	104: {Level: 104, WantExp: 980000, ArrayPoint: 104, Health: 31400, FirstAttack: 2110, Attack: 10500, Defense: 10500, MagicAttack: 9450, MagicDefense: 6300, StuntAttack: 9450, StuntDefense: 9450},
	105: {Level: 105, WantExp: 1000000, ArrayPoint: 105, Health: 31700, FirstAttack: 2130, Attack: 10600, Defense: 10600, MagicAttack: 9540, MagicDefense: 6360, StuntAttack: 9540, StuntDefense: 9540},
	106: {Level: 106, WantExp: 1020000, ArrayPoint: 106, Health: 32000, FirstAttack: 2150, Attack: 10700, Defense: 10700, MagicAttack: 9630, MagicDefense: 6420, StuntAttack: 9630, StuntDefense: 9630},
	107: {Level: 107, WantExp: 1040000, ArrayPoint: 107, Health: 32300, FirstAttack: 2170, Attack: 10800, Defense: 10800, MagicAttack: 9720, MagicDefense: 6480, StuntAttack: 9720, StuntDefense: 9720},
	108: {Level: 108, WantExp: 1060000, ArrayPoint: 108, Health: 32600, FirstAttack: 2190, Attack: 10900, Defense: 10900, MagicAttack: 9810, MagicDefense: 6540, StuntAttack: 9810, StuntDefense: 9810},
	109: {Level: 109, WantExp: 1080000, ArrayPoint: 109, Health: 32900, FirstAttack: 2210, Attack: 11000, Defense: 11000, MagicAttack: 9900, MagicDefense: 6600, StuntAttack: 9900, StuntDefense: 9900},
	110: {Level: 110, WantExp: 1100000, ArrayPoint: 110, Health: 33200, FirstAttack: 2230, Attack: 11100, Defense: 11100, MagicAttack: 9990, MagicDefense: 6660, StuntAttack: 9990, StuntDefense: 9990},
	111: {Level: 111, WantExp: 1120000, ArrayPoint: 111, Health: 33500, FirstAttack: 2250, Attack: 11200, Defense: 11200, MagicAttack: 10080, MagicDefense: 6720, StuntAttack: 10080, StuntDefense: 10080},
	112: {Level: 112, WantExp: 1140000, ArrayPoint: 112, Health: 33800, FirstAttack: 2270, Attack: 11300, Defense: 11300, MagicAttack: 10170, MagicDefense: 6780, StuntAttack: 10170, StuntDefense: 10170},
	113: {Level: 113, WantExp: 1160000, ArrayPoint: 113, Health: 34100, FirstAttack: 2290, Attack: 11400, Defense: 11400, MagicAttack: 10260, MagicDefense: 6840, StuntAttack: 10260, StuntDefense: 10260},
	114: {Level: 114, WantExp: 1180000, ArrayPoint: 114, Health: 34400, FirstAttack: 2310, Attack: 11500, Defense: 11500, MagicAttack: 10350, MagicDefense: 6900, StuntAttack: 10350, StuntDefense: 10350},
	115: {Level: 115, WantExp: 1200000, ArrayPoint: 115, Health: 34700, FirstAttack: 2330, Attack: 11600, Defense: 11600, MagicAttack: 10440, MagicDefense: 6960, StuntAttack: 10440, StuntDefense: 10440},
	116: {Level: 116, WantExp: 1220000, ArrayPoint: 116, Health: 35000, FirstAttack: 2350, Attack: 11700, Defense: 11700, MagicAttack: 10530, MagicDefense: 7020, StuntAttack: 10530, StuntDefense: 10530},
	117: {Level: 117, WantExp: 1240000, ArrayPoint: 117, Health: 35300, FirstAttack: 2370, Attack: 11800, Defense: 11800, MagicAttack: 10620, MagicDefense: 7080, StuntAttack: 10620, StuntDefense: 10620},
	118: {Level: 118, WantExp: 1260000, ArrayPoint: 118, Health: 35600, FirstAttack: 2390, Attack: 11900, Defense: 11900, MagicAttack: 10710, MagicDefense: 7140, StuntAttack: 10710, StuntDefense: 10710},
	119: {Level: 119, WantExp: 1280000, ArrayPoint: 119, Health: 35900, FirstAttack: 2410, Attack: 12000, Defense: 12000, MagicAttack: 10800, MagicDefense: 7200, StuntAttack: 10800, StuntDefense: 10800},
	120: {Level: 120, WantExp: 0, ArrayPoint: 120, Health: 36200, FirstAttack: 2430, Attack: 12100, Defense: 12100, MagicAttack: 10890, MagicDefense: 7260, StuntAttack: 10890, StuntDefense: 10890},
}

var tacticsDeployMetaMap = map[int16]TacticsDeployMeta{
	1:  {ID: 1, Name: "自由阵", SkillID: 1, AssistSkillID: 0, UnlockLevel: 1},
	2:  {ID: 2, Name: "七星阵", SkillID: 6, AssistSkillID: 0, UnlockLevel: 15},
	3:  {ID: 3, Name: "天罡阵", SkillID: 11, AssistSkillID: 0, UnlockLevel: 35},
	4:  {ID: 4, Name: "北斗阵", SkillID: 16, AssistSkillID: 0, UnlockLevel: 60},
	5:  {ID: 5, Name: "天门阵", SkillID: 21, AssistSkillID: 0, UnlockLevel: 90},
	6:  {ID: 6, Name: "万仙阵", SkillID: 26, AssistSkillID: 1001, UnlockLevel: 0},
	7:  {ID: 7, Name: "诛仙阵", SkillID: 31, AssistSkillID: 1002, UnlockLevel: 0},
	8:  {ID: 8, Name: "九曲阵", SkillID: 36, AssistSkillID: 1003, UnlockLevel: 0},
	9:  {ID: 9, Name: "血河阵", SkillID: 41, AssistSkillID: 1004, UnlockLevel: 0},
	10: {ID: 10, Name: "星斗阵", SkillID: 46, AssistSkillID: 1005, UnlockLevel: 0},
	11: {ID: 11, Name: "河洛阵", SkillID: 51, AssistSkillID: 1006, UnlockLevel: 0},
	12: {ID: 12, Name: "撒星阵", SkillID: 56, AssistSkillID: 1007, UnlockLevel: 0},
	13: {ID: 13, Name: "却月阵", SkillID: 61, AssistSkillID: 1008, UnlockLevel: 0},
	14: {ID: 14, Name: "寒冰阵", SkillID: 66, AssistSkillID: 1009, UnlockLevel: 0},
	15: {ID: 15, Name: "冲轭阵", SkillID: 71, AssistSkillID: 1010, UnlockLevel: 0},
	16: {ID: 16, Name: "锋矢阵", SkillID: 76, AssistSkillID: 1011, UnlockLevel: 0},
	17: {ID: 17, Name: "落星阵", SkillID: 81, AssistSkillID: 1012, UnlockLevel: 0},
	18: {ID: 18, Name: "偃月阵", SkillID: 86, AssistSkillID: 1013, UnlockLevel: 0},
}

var tacticsDeployAdditionMetaMap = map[int32]TacticsDeployAdditionMeta{
	1:  {ID: 1, DeployID: 1, Seq: 1, AddType: 27, AddValue: 5, PerValue: 5},
	2:  {ID: 2, DeployID: 1, Seq: 2, AddType: 26, AddValue: 5, PerValue: 5},
	3:  {ID: 3, DeployID: 1, Seq: 3, AddType: 26, AddValue: 5, PerValue: 5},
	4:  {ID: 4, DeployID: 1, Seq: 4, AddType: 24, AddValue: 2000, PerValue: 1500},
	5:  {ID: 5, DeployID: 1, Seq: 5, AddType: 27, AddValue: 5, PerValue: 5},
	6:  {ID: 6, DeployID: 2, Seq: 1, AddType: 27, AddValue: 15, PerValue: 5},
	7:  {ID: 7, DeployID: 2, Seq: 2, AddType: 27, AddValue: 15, PerValue: 5},
	8:  {ID: 8, DeployID: 2, Seq: 3, AddType: 27, AddValue: 15, PerValue: 5},
	9:  {ID: 9, DeployID: 2, Seq: 4, AddType: 26, AddValue: -10, PerValue: 5},
	10: {ID: 10, DeployID: 2, Seq: 5, AddType: 26, AddValue: -10, PerValue: 5},
	11: {ID: 11, DeployID: 3, Seq: 1, AddType: 24, AddValue: 2000, PerValue: 1500},
	12: {ID: 12, DeployID: 3, Seq: 2, AddType: 24, AddValue: 2000, PerValue: 1500},
	13: {ID: 13, DeployID: 3, Seq: 3, AddType: 24, AddValue: 2000, PerValue: 1500},
	14: {ID: 14, DeployID: 3, Seq: 4, AddType: 24, AddValue: 2000, PerValue: 1500},
	15: {ID: 15, DeployID: 3, Seq: 5, AddType: 24, AddValue: 2000, PerValue: 1500},
	16: {ID: 16, DeployID: 4, Seq: 1, AddType: 26, AddValue: 15, PerValue: 5},
	17: {ID: 17, DeployID: 4, Seq: 2, AddType: 27, AddValue: -10, PerValue: 5},
	18: {ID: 18, DeployID: 4, Seq: 3, AddType: 26, AddValue: 15, PerValue: 5},
	19: {ID: 19, DeployID: 4, Seq: 4, AddType: 26, AddValue: 15, PerValue: 5},
	20: {ID: 20, DeployID: 4, Seq: 5, AddType: 27, AddValue: -10, PerValue: 5},
	21: {ID: 21, DeployID: 5, Seq: 1, AddType: 1, AddValue: 10, PerValue: 10},
	22: {ID: 22, DeployID: 5, Seq: 2, AddType: 1, AddValue: 10, PerValue: 10},
	23: {ID: 23, DeployID: 5, Seq: 3, AddType: 1, AddValue: 10, PerValue: 10},
	24: {ID: 24, DeployID: 5, Seq: 4, AddType: 1, AddValue: 10, PerValue: 10},
	25: {ID: 25, DeployID: 5, Seq: 5, AddType: 1, AddValue: 10, PerValue: 10},
	26: {ID: 26, DeployID: 6, Seq: 1, AddType: 1, AddValue: 10, PerValue: 10},
	27: {ID: 27, DeployID: 6, Seq: 2, AddType: 31, AddValue: 5, PerValue: 5},
	28: {ID: 28, DeployID: 6, Seq: 3, AddType: 30, AddValue: 5, PerValue: 5},
	29: {ID: 29, DeployID: 6, Seq: 4, AddType: 33, AddValue: 5, PerValue: 5},
	30: {ID: 30, DeployID: 6, Seq: 5, AddType: 34, AddValue: 5, PerValue: 5},
	31: {ID: 31, DeployID: 7, Seq: 1, AddType: 8, AddValue: 10, PerValue: 5},
	32: {ID: 32, DeployID: 7, Seq: 2, AddType: 10, AddValue: 10, PerValue: 5},
	33: {ID: 33, DeployID: 7, Seq: 3, AddType: 13, AddValue: 10, PerValue: 5},
	34: {ID: 34, DeployID: 7, Seq: 4, AddType: 1, AddValue: 10, PerValue: 10},
	35: {ID: 35, DeployID: 7, Seq: 5, AddType: 16, AddValue: 10, PerValue: 5},
	36: {ID: 36, DeployID: 8, Seq: 1, AddType: 14, AddValue: 15, PerValue: 5},
	37: {ID: 37, DeployID: 8, Seq: 2, AddType: 9, AddValue: 15, PerValue: 5},
	38: {ID: 38, DeployID: 8, Seq: 3, AddType: 16, AddValue: 15, PerValue: 5},
	39: {ID: 39, DeployID: 8, Seq: 4, AddType: 10, AddValue: 15, PerValue: 5},
	40: {ID: 40, DeployID: 8, Seq: 5, AddType: 1, AddValue: 15, PerValue: 10},
	41: {ID: 41, DeployID: 9, Seq: 1, AddType: 11, AddValue: 15, PerValue: 5},
	42: {ID: 42, DeployID: 9, Seq: 2, AddType: 8, AddValue: 15, PerValue: 5},
	43: {ID: 43, DeployID: 9, Seq: 3, AddType: 1, AddValue: 15, PerValue: 10},
	44: {ID: 44, DeployID: 9, Seq: 4, AddType: 15, AddValue: 10, PerValue: 3},
	45: {ID: 45, DeployID: 9, Seq: 5, AddType: 1, AddValue: 15, PerValue: 10},
	46: {ID: 46, DeployID: 10, Seq: 1, AddType: 30, AddValue: 5, PerValue: 5},
	47: {ID: 47, DeployID: 10, Seq: 2, AddType: 15, AddValue: 10, PerValue: 3},
	48: {ID: 48, DeployID: 10, Seq: 3, AddType: 34, AddValue: 5, PerValue: 5},
	49: {ID: 49, DeployID: 10, Seq: 4, AddType: 1, AddValue: 15, PerValue: 10},
	50: {ID: 50, DeployID: 10, Seq: 5, AddType: 8, AddValue: 15, PerValue: 5},
	51: {ID: 51, DeployID: 11, Seq: 1, AddType: 13, AddValue: 15, PerValue: 5},
	52: {ID: 52, DeployID: 11, Seq: 2, AddType: 1, AddValue: 15, PerValue: 10},
	53: {ID: 53, DeployID: 11, Seq: 3, AddType: 11, AddValue: 15, PerValue: 5},
	54: {ID: 54, DeployID: 11, Seq: 4, AddType: 9, AddValue: 15, PerValue: 5},
	55: {ID: 55, DeployID: 11, Seq: 5, AddType: 10, AddValue: 15, PerValue: 5},
	56: {ID: 56, DeployID: 12, Seq: 1, AddType: 8, AddValue: 15, PerValue: 5},
	57: {ID: 57, DeployID: 12, Seq: 2, AddType: 15, AddValue: 15, PerValue: 3},
	58: {ID: 58, DeployID: 12, Seq: 3, AddType: 9, AddValue: 15, PerValue: 5},
	59: {ID: 59, DeployID: 12, Seq: 4, AddType: 14, AddValue: 15, PerValue: 5},
	60: {ID: 60, DeployID: 12, Seq: 5, AddType: 1, AddValue: 15, PerValue: 10},
	61: {ID: 61, DeployID: 13, Seq: 1, AddType: 1, AddValue: 15, PerValue: 10},
	62: {ID: 62, DeployID: 13, Seq: 2, AddType: 13, AddValue: 15, PerValue: 5},
	63: {ID: 63, DeployID: 13, Seq: 3, AddType: 10, AddValue: 15, PerValue: 5},
	64: {ID: 64, DeployID: 13, Seq: 4, AddType: 15, AddValue: 15, PerValue: 3},
	65: {ID: 65, DeployID: 13, Seq: 5, AddType: 9, AddValue: 15, PerValue: 5},
	66: {ID: 66, DeployID: 14, Seq: 1, AddType: 9, AddValue: 15, PerValue: 5},
	67: {ID: 67, DeployID: 14, Seq: 2, AddType: 1, AddValue: 15, PerValue: 10},
	68: {ID: 68, DeployID: 14, Seq: 3, AddType: 1, AddValue: 15, PerValue: 10},
	69: {ID: 69, DeployID: 14, Seq: 4, AddType: 8, AddValue: 15, PerValue: 5},
	70: {ID: 70, DeployID: 14, Seq: 5, AddType: 11, AddValue: 15, PerValue: 5},
	71: {ID: 71, DeployID: 15, Seq: 1, AddType: 1, AddValue: 15, PerValue: 10},
	72: {ID: 72, DeployID: 15, Seq: 2, AddType: 10, AddValue: 15, PerValue: 5},
	73: {ID: 73, DeployID: 15, Seq: 3, AddType: 16, AddValue: 15, PerValue: 5},
	74: {ID: 74, DeployID: 15, Seq: 4, AddType: 15, AddValue: 15, PerValue: 3},
	75: {ID: 75, DeployID: 15, Seq: 5, AddType: 9, AddValue: 15, PerValue: 5},
	76: {ID: 76, DeployID: 16, Seq: 1, AddType: 13, AddValue: 15, PerValue: 5},
	77: {ID: 77, DeployID: 16, Seq: 2, AddType: 15, AddValue: 15, PerValue: 3},
	78: {ID: 78, DeployID: 16, Seq: 3, AddType: 11, AddValue: 15, PerValue: 5},
	79: {ID: 79, DeployID: 16, Seq: 4, AddType: 1, AddValue: 15, PerValue: 10},
	80: {ID: 80, DeployID: 16, Seq: 5, AddType: 15, AddValue: 15, PerValue: 3},
	81: {ID: 81, DeployID: 17, Seq: 1, AddType: 16, AddValue: 15, PerValue: 5},
	82: {ID: 82, DeployID: 17, Seq: 2, AddType: 34, AddValue: 10, PerValue: 5},
	83: {ID: 83, DeployID: 17, Seq: 3, AddType: 33, AddValue: 10, PerValue: 5},
	84: {ID: 84, DeployID: 17, Seq: 4, AddType: 1, AddValue: 15, PerValue: 10},
	85: {ID: 85, DeployID: 17, Seq: 5, AddType: 15, AddValue: 15, PerValue: 3},
	86: {ID: 86, DeployID: 18, Seq: 1, AddType: 31, AddValue: 10, PerValue: 5},
	87: {ID: 87, DeployID: 18, Seq: 2, AddType: 30, AddValue: 10, PerValue: 5},
	88: {ID: 88, DeployID: 18, Seq: 3, AddType: 11, AddValue: 15, PerValue: 5},
	89: {ID: 89, DeployID: 18, Seq: 4, AddType: 15, AddValue: 15, PerValue: 3},
	90: {ID: 90, DeployID: 18, Seq: 5, AddType: 1, AddValue: 15, PerValue: 10},
}

var tacticsEyeSkillMetaMap = map[int32]TacticsEyeSkillMeta{
	1:    {ID: 1, Name: "威慑1级", Description: "阵眼角色在场时，敌方最初相同出手顺位角色三攻与三防下降5%"},
	2:    {ID: 2, Name: "威慑2级", Description: "阵眼角色在场时，敌方最初相同出手顺位角色三攻与三防下降10%"},
	3:    {ID: 3, Name: "威慑3级", Description: "阵眼角色在场时，敌方最初相同出手顺位角色三攻与三防下降15%"},
	4:    {ID: 4, Name: "威慑4级", Description: "阵眼角色在场时，敌方最初相同出手顺位角色三攻与三防下降20%"},
	5:    {ID: 5, Name: "威慑5级", Description: "阵眼角色在场时，敌方最初相同出手顺位角色三攻与三防下降25%"},
	6:    {ID: 6, Name: "龙回1级", Description: "阵眼角色被攻击时，减免5%伤害并将这部分伤害转移至敌方相同出手顺位的角色"},
	7:    {ID: 7, Name: "龙回2级", Description: "阵眼角色被攻击时，减免10%伤害并将这部分伤害转移至敌方相同出手顺位的角色"},
	8:    {ID: 8, Name: "龙回3级", Description: "阵眼角色被攻击时，减免15%伤害并将这部分伤害转移至敌方相同出手顺位的角色"},
	9:    {ID: 9, Name: "龙回4级", Description: "阵眼角色被攻击时，减免20%伤害并将这部分伤害转移至敌方相同出手顺位的角色"},
	10:   {ID: 10, Name: "龙回5级", Description: "阵眼角色被攻击时，减免25%伤害并将这部分伤害转移至敌方相同出手顺位的角色"},
	11:   {ID: 11, Name: "凝神1级", Description: "阵眼角色在场时，己方所有玩家优先攻击该出手顺位敌人，并造成10%额外伤害"},
	12:   {ID: 12, Name: "凝神2级", Description: "阵眼角色在场时，己方所有玩家优先攻击该出手顺位敌人，并造成15%额外伤害"},
	13:   {ID: 13, Name: "凝神3级", Description: "阵眼角色在场时，己方所有玩家优先攻击该出手顺位敌人，并造成20%额外伤害"},
	14:   {ID: 14, Name: "凝神4级", Description: "阵眼角色在场时，己方所有玩家优先攻击该出手顺位敌人，并造成25%额外伤害"},
	15:   {ID: 15, Name: "凝神5级", Description: "阵眼角色在场时，己方所有玩家优先攻击该出手顺位敌人，并造成30%额外伤害"},
	16:   {ID: 16, Name: "气旋1级", Description: "阵眼角色释放绝技时，额外获得5点剩余气势，并封印敌方相同出手顺位角色一回合"},
	17:   {ID: 17, Name: "气旋2级", Description: "阵眼角色释放绝技时，额外获得10点剩余气势，并封印敌方相同出手顺位角色一回合"},
	18:   {ID: 18, Name: "气旋3级", Description: "阵眼角色释放绝技时，额外获得15点剩余气势，并封印敌方相同出手顺位角色一回合"},
	19:   {ID: 19, Name: "气旋4级", Description: "阵眼角色释放绝技时，额外获得20点剩余气势，并封印敌方相同出手顺位角色一回合"},
	20:   {ID: 20, Name: "气旋5级", Description: "阵眼角色释放绝技时，额外获得25点剩余气势，并封印敌方相同出手顺位角色一回合"},
	21:   {ID: 21, Name: "无量1级", Description: "阵眼角色增加20%的生命上限，降低敌方相同顺位角色20%的生命上限"},
	22:   {ID: 22, Name: "无量2级", Description: "阵眼角色增加25%的生命上限，降低敌方相同顺位角色25%的生命上限"},
	23:   {ID: 23, Name: "无量3级", Description: "阵眼角色增加30%的生命上限，降低敌方相同顺位角色30%的生命上限"},
	24:   {ID: 24, Name: "无量4级", Description: "阵眼角色增加35%的生命上限，降低敌方相同顺位角色35%的生命上限"},
	25:   {ID: 25, Name: "无量5级", Description: "阵眼角色增加40%的生命上限，降低敌方相同顺位角色40%的生命上限"},
	26:   {ID: 26, Name: "天酬1级", Description: "阵眼角色被敌方相同出手顺位角色攻击时受到伤害减半，且释放绝技时为己方横排免疫晕眩、中毒并提升20%的抵御概率与抵御等级2回合"},
	27:   {ID: 27, Name: "天酬2级", Description: "阵眼角色被敌方相同出手顺位角色攻击时受到伤害减半，且释放绝技时为己方横排免疫晕眩、中毒并提升30%的抵御概率与抵御等级2回合"},
	28:   {ID: 28, Name: "天酬3级", Description: "阵眼角色被敌方相同出手顺位角色攻击时受到伤害减半，且释放绝技时为己方横排免疫晕眩、中毒并提升40%的抵御概率与抵御等级2回合"},
	29:   {ID: 29, Name: "天酬4级", Description: "阵眼角色被敌方相同出手顺位角色攻击时受到伤害减半，且释放绝技时为己方横排免疫晕眩、中毒并提升50%的抵御概率与抵御等级2回合"},
	30:   {ID: 30, Name: "天酬5级", Description: "阵眼角色被敌方相同出手顺位角色攻击时受到伤害减半，且释放绝技时为己方横排免疫晕眩、中毒并提升60%的抵御概率与抵御等级2回合"},
	31:   {ID: 31, Name: "天魄1级", Description: "每回合偷取敌方相同顺位角色4%全属性（生命除外），可叠加，单次偷取不超过自身属性的10%；若先于敌方最初相同顺位角色阵亡，可50%血量复活一次"},
	32:   {ID: 32, Name: "天魄2级", Description: "每回合偷取敌方相同顺位角色5%全属性（生命除外），可叠加，单次偷取不超过自身属性的10%；若先于敌方最初相同顺位角色阵亡，可60%血量复活一次"},
	33:   {ID: 33, Name: "天魄3级", Description: "每回合偷取敌方相同顺位角色6%全属性（生命除外），可叠加，单次偷取不超过自身属性的10%；若先于敌方最初相同顺位角色阵亡，可70%血量复活一次"},
	34:   {ID: 34, Name: "天魄4级", Description: "每回合偷取敌方相同顺位角色7%全属性（生命除外），可叠加，单次偷取不超过自身属性的10%；若先于敌方最初相同顺位角色阵亡，可80%血量复活一次"},
	35:   {ID: 35, Name: "天魄5级", Description: "每回合偷取敌方相同顺位角色8%全属性（生命除外），可叠加，单次偷取不超过自身属性的10%；若先于敌方最初相同顺位角色阵亡，可100%血量复活一次"},
	36:   {ID: 36, Name: "龙威1级", Description: "战斗开始时，己方全体非阵眼角色永久获得阵眼角色10%的血量上限加成并抵御一次绝技攻击；阵眼角色受到敌方相同顺位角色攻击时，可清除己方随机一个目标的晕眩状态"},
	37:   {ID: 37, Name: "龙威2级", Description: "战斗开始时，己方全体非阵眼角色永久获得阵眼角色12%的血量上限加成并抵御一次绝技攻击；阵眼角色受到敌方相同顺位角色攻击时，可清除己方随机一个目标的晕眩状态"},
	38:   {ID: 38, Name: "龙威3级", Description: "战斗开始时，己方全体非阵眼角色永久获得阵眼角色15%的血量上限加成并抵御一次绝技攻击；阵眼角色受到敌方相同顺位角色攻击时，可清除己方随机一个目标的晕眩状态"},
	39:   {ID: 39, Name: "龙威4级", Description: "战斗开始时，己方全体非阵眼角色永久获得阵眼角色17%的血量上限加成并抵御一次绝技攻击；阵眼角色受到敌方相同顺位角色攻击时，可清除己方随机一个目标的晕眩状态"},
	40:   {ID: 40, Name: "龙威5级", Description: "战斗开始时，己方全体非阵眼角色永久获得阵眼角色20%的血量上限加成并抵御一次绝技攻击；阵眼角色受到敌方相同顺位角色攻击时，可清除己方随机一个目标的晕眩状态"},
	41:   {ID: 41, Name: "喋血1级", Description: "阵眼角色可获得其余角色当前剩余总血量8%的绝对减伤和其余角色当前损失总血量8%的绝对伤害；非阵眼角色阵亡时，可将其全属性的7%加成至阵眼角色"},
	42:   {ID: 42, Name: "喋血2级", Description: "阵眼角色可获得其余角色当前剩余总血量9%的绝对减伤和其余角色当前损失总血量9%的绝对伤害；非阵眼角色阵亡时，可将其全属性的9%加成至阵眼角色"},
	43:   {ID: 43, Name: "喋血3级", Description: "阵眼角色可获得其余角色当前剩余总血量10%的绝对减伤和其余角色当前损失总血量10%的绝对伤害；非阵眼角色阵亡时，可将其全属性的11%加成至阵眼角色"},
	44:   {ID: 44, Name: "喋血4级", Description: "阵眼角色可获得其余角色当前剩余总血量11%的绝对减伤和其余角色当前损失总血量11%的绝对伤害；非阵眼角色阵亡时，可将其全属性的13%加成至阵眼角色"},
	45:   {ID: 45, Name: "喋血5级", Description: "阵眼角色可获得其余角色当前剩余总血量12%的绝对减伤和其余角色当前损失总血量12%的绝对伤害；非阵眼角色阵亡时，可将其全属性的15%加成至阵眼角色"},
	46:   {ID: 46, Name: "星门1级", Description: "入场降低阵眼相同顺位敌方角色25%的阵眼角色全属性，且敌方相同顺位被攻击时，永久偷取其3%的攻击与防御加成至阵眼角色"},
	47:   {ID: 47, Name: "星门2级", Description: "入场降低阵眼相同顺位敌方角色30%的阵眼角色全属性，且敌方相同顺位被攻击时，永久偷取其3.5%的攻击与防御加成至阵眼角色"},
	48:   {ID: 48, Name: "星门3级", Description: "入场降低阵眼相同顺位敌方角色35%的阵眼角色全属性，且敌方相同顺位被攻击时，永久偷取其4%的攻击与防御加成至阵眼角色"},
	49:   {ID: 49, Name: "星门4级", Description: "入场降低阵眼相同顺位敌方角色40%的阵眼角色全属性，且敌方相同顺位被攻击时，永久偷取其4.5%的攻击与防御加成至阵眼角色"},
	50:   {ID: 50, Name: "星门5级", Description: "入场降低阵眼相同顺位敌方角色45%的阵眼角色全属性，且敌方相同顺位被攻击时，永久偷取其5%的攻击与防御加成至阵眼角色"},
	51:   {ID: 51, Name: "魔方1级", Description: "奇数回合，阵眼及横排角色无视绝技封印，且绝技攻击阵眼同顺位的敌方时，永久增加自身8%攻击力；偶数回合，阵眼及纵排角色无视神通封印，回合结束时扣除敌方血量上限最高者（己方阵眼剩余血量百分比*0.3）血量上限"},
	52:   {ID: 52, Name: "魔方2级", Description: "奇数回合，阵眼及横排角色无视绝技封印，且绝技攻击阵眼同顺位的敌方时，永久增加自身9%攻击力；偶数回合，阵眼及纵排角色无视神通封印，回合结束时扣除敌方血量上限最高者（己方阵眼剩余血量百分比*0.35）血量上限"},
	53:   {ID: 53, Name: "魔方3级", Description: "奇数回合，阵眼及横排角色无视绝技封印，且绝技攻击阵眼同顺位的敌方时，永久增加自身10%攻击力；偶数回合，阵眼及纵排角色无视神通封印，回合结束时扣除敌方血量上限最高者（己方阵眼剩余血量百分比*0.4）血量上限"},
	54:   {ID: 54, Name: "魔方4级", Description: "奇数回合，阵眼及横排角色无视绝技封印，且绝技攻击阵眼同顺位的敌方时，永久增加自身11%攻击力；偶数回合，阵眼及纵排角色无视神通封印，回合结束时扣除敌方血量上限最高者（己方阵眼剩余血量百分比*0.45）血量上限"},
	55:   {ID: 55, Name: "魔方5级", Description: "奇数回合，阵眼及横排角色无视绝技封印，且绝技攻击阵眼同顺位的敌方时，永久增加自身12%攻击力；偶数回合，阵眼及纵排角色无视神通封印，回合结束时扣除敌方血量上限最高者（己方阵眼剩余血量百分比*0.5）血量上限"},
	56:   {ID: 56, Name: "御法1级", Description: "阵眼角色前3回合免疫绝技、神通、特技封印，第4回合开始每次击杀任意目标（含复活）即获得以上免疫效果，持续至当前回合结束；己方攻击时，若命中目标数≤3，附加己方阵眼三攻20%的绝对伤害，若命中目标数＞3，自身与阵眼角色提升命中目标数*1%攻击力"},
	57:   {ID: 57, Name: "御法2级", Description: "阵眼角色前3回合免疫绝技、神通、特技封印，第4回合开始每次击杀任意目标（含复活）即获得以上免疫效果，持续至当前回合结束；己方攻击时，若命中目标数≤3，附加己方阵眼三攻25%的绝对伤害，若命中目标数＞3，自身与阵眼角色提升命中目标数*1%攻击力"},
	58:   {ID: 58, Name: "御法3级", Description: "阵眼角色前3回合免疫绝技、神通、特技封印，第4回合开始每次击杀任意目标（含复活）即获得以上免疫效果，持续至当前回合结束；己方攻击时，若命中目标数≤3，附加己方阵眼三攻30%的绝对伤害，若命中目标数＞3，自身与阵眼角色提升命中目标数*1%攻击力"},
	59:   {ID: 59, Name: "御法4级", Description: "阵眼角色前3回合免疫绝技、神通、特技封印，第4回合开始每次击杀任意目标（含复活）即获得以上免疫效果，持续至当前回合结束；己方攻击时，若命中目标数≤3，附加己方阵眼三攻35%的绝对伤害，若命中目标数＞3，自身与阵眼角色提升命中目标数*1%攻击力"},
	60:   {ID: 60, Name: "御法5级", Description: "阵眼角色前3回合免疫绝技、神通、特技封印，第4回合开始每次击杀任意目标（含复活）即获得以上免疫效果，持续至当前回合结束；己方攻击时，若命中目标数≤3，附加己方阵眼三攻40%的绝对伤害，若命中目标数＞3，自身与阵眼角色提升命中目标数*1%攻击力"},
	61:   {ID: 61, Name: "止戈1级", Description: "阵眼角色每场战斗可满血复活1次(优先判断)，每回合首次复活可使击杀者本回合无法继续攻击（中断此次连击），同时清除自身横纵范围绝技、神通、特技封印状态，阵眼在场时己方其余角色受到绝对伤害减免45%；己方每次绝技攻击为攻击最低和防御最低者分别永久提升6%三攻和三防，阵眼角色若不在内则永久提升5%攻防"},
	62:   {ID: 62, Name: "止戈2级", Description: "阵眼角色每场战斗可满血复活1次(优先判断)，每回合首次复活可使击杀者本回合无法继续攻击（中断此次连击），同时清除自身横纵范围绝技、神通、特技封印状态，阵眼在场时己方其余角色受到绝对伤害减免45%；己方每次绝技攻击为攻击最低和防御最低者分别永久提升7%三攻和三防，阵眼角色若不在内则永久提升5%攻防"},
	63:   {ID: 63, Name: "止戈3级", Description: "阵眼角色每场战斗可满血复活1次(优先判断)，每回合首次复活可使击杀者本回合无法继续攻击（中断此次连击），同时清除自身横纵范围绝技、神通、特技封印状态，阵眼在场时己方其余角色受到绝对伤害减免45%；己方每次绝技攻击为攻击最低和防御最低者分别永久提升8%三攻和三防，阵眼角色若不在内则永久提升5%攻防"},
	64:   {ID: 64, Name: "止戈4级", Description: "阵眼角色每场战斗可满血复活1次(优先判断)，每回合首次复活可使击杀者本回合无法继续攻击（中断此次连击），同时清除自身横纵范围绝技、神通、特技封印状态，阵眼在场时己方其余角色受到绝对伤害减免45%；己方每次绝技攻击为攻击最低和防御最低者分别永久提升9%三攻和三防，阵眼角色若不在内则永久提升5%攻防"},
	65:   {ID: 65, Name: "止戈5级", Description: "阵眼角色每场战斗可满血复活1次(优先判断)，每回合首次复活可使击杀者本回合无法继续攻击（中断此次连击），同时清除自身横纵范围绝技、神通、特技封印状态，阵眼在场时己方其余角色受到绝对伤害减免45%；己方每次绝技攻击为攻击最低和防御最低者分别永久提升10%三攻和三防，阵眼角色若不在内则永久提升5%攻防"},
	66:   {ID: 66, Name: "冰封1级", Description: "阵眼角色获得冰封状态：每回合出手前清除自身晕眩、嘲讽、绝技封印、特技封印，偶数回合开始额外随机增加1名己方角色(非幻象)获得冰封状态，阵眼离场后冰封状态仍生效但不再增加人数。冰封状态角色每回合首次攻击永久提升自身及横纵角色8%攻防与5%概率属性"},
	67:   {ID: 67, Name: "冰封2级", Description: "阵眼角色获得冰封状态：每回合出手前清除自身晕眩、嘲讽、绝技封印、特技封印，偶数回合开始额外随机增加1名己方角色(非幻象)获得冰封状态，阵眼离场后冰封状态仍生效但不再增加人数。冰封状态角色每回合首次攻击永久提升自身及横纵角色9%攻防与5%概率属性"},
	68:   {ID: 68, Name: "冰封3级", Description: "阵眼角色获得冰封状态：每回合出手前清除自身晕眩、嘲讽、绝技封印、特技封印，偶数回合开始额外随机增加1名己方角色(非幻象)获得冰封状态，阵眼离场后冰封状态仍生效但不再增加人数。冰封状态角色每回合首次攻击永久提升自身及横纵角色10%攻防与5%概率属性"},
	69:   {ID: 69, Name: "冰封4级", Description: "阵眼角色获得冰封状态：每回合出手前清除自身晕眩、嘲讽、绝技封印、特技封印，偶数回合开始额外随机增加1名己方角色(非幻象)获得冰封状态，阵眼离场后冰封状态仍生效但不再增加人数。冰封状态角色每回合首次攻击永久提升自身及横纵角色11%攻防与5%概率属性"},
	70:   {ID: 70, Name: "冰封5级", Description: "阵眼角色获得冰封状态：每回合出手前清除自身晕眩、嘲讽、绝技封印、特技封印，偶数回合开始额外随机增加1名己方角色(非幻象)获得冰封状态，阵眼离场后冰封状态仍生效但不再增加人数。冰封状态角色每回合首次攻击永久提升自身及横纵角色12%攻防与5%概率属性"},
	71:   {ID: 71, Name: "衡轭1级", Description: "阵眼角色受到伤害超出自身剩余血量部分全部免疫并累积，每回合结束时，己方每存活1个角色(含幻象)永久提升全体2%攻防与血量上限并减少6%累积伤害；偶数回合结束时己方全体分摊已累积伤害，分摊伤害不再免疫和累积。阵眼角色阵亡(含复活)立即分摊累积伤害。触发伤害分摊时，清除己方全体神通与特技封印。阵眼角色前5回合不会被斩杀"},
	72:   {ID: 72, Name: "衡轭2级", Description: "阵眼角色受到伤害超出自身剩余血量部分全部免疫并累积，每回合结束时，己方每存活1个角色(含幻象)永久提升全体2%攻防与血量上限并减少7%累积伤害；偶数回合结束时己方全体分摊已累积伤害，分摊伤害不再免疫和累积。阵眼角色阵亡(含复活)立即分摊累积伤害。触发伤害分摊时，清除己方全体神通与特技封印。阵眼角色前5回合不会被斩杀"},
	73:   {ID: 73, Name: "衡轭3级", Description: "阵眼角色受到伤害超出自身剩余血量部分全部免疫并累积，每回合结束时，己方每存活1个角色(含幻象)永久提升全体2%攻防与血量上限并减少8%累积伤害；偶数回合结束时己方全体分摊已累积伤害，分摊伤害不再免疫和累积。阵眼角色阵亡(含复活)立即分摊累积伤害。触发伤害分摊时，清除己方全体神通与特技封印。阵眼角色前5回合不会被斩杀"},
	74:   {ID: 74, Name: "衡轭4级", Description: "阵眼角色受到伤害超出自身剩余血量部分全部免疫并累积，每回合结束时，己方每存活1个角色(含幻象)永久提升全体2%攻防与血量上限并减少9%累积伤害；偶数回合结束时己方全体分摊已累积伤害，分摊伤害不再免疫和累积。阵眼角色阵亡(含复活)立即分摊累积伤害。触发伤害分摊时，清除己方全体神通与特技封印。阵眼角色前5回合不会被斩杀"},
	75:   {ID: 75, Name: "衡轭5级", Description: "阵眼角色受到伤害超出自身剩余血量部分全部免疫并累积，每回合结束时，己方每存活1个角色(含幻象)永久提升全体2%攻防与血量上限并减少10%累积伤害；偶数回合结束时己方全体分摊已累积伤害，分摊伤害不再免疫和累积。阵眼角色阵亡(含复活)立即分摊累积伤害。触发伤害分摊时，清除己方全体神通与特技封印。阵眼角色前5回合不会被斩杀"},
	76:   {ID: 76, Name: "战斥1级", Description: "阵眼角色攻击命中时可对随机1个目标附加1支箭矢，非阵眼角色攻击附带箭矢的目标，有10%概率额外附加1支(每次出手最多附加1次)。受到的第2支箭矢封印特技1回合；第4支封印神通1回合；第6支封印法宝1回合；达到7支后箭矢不再增加，并封印阵眼技能(锋矢阵除外）。敌方复活后箭矢减少至1支；奇数回合结束时，敌方各减少2支箭矢；每减少1支可为阵眼方全体永久提升0.2%全属性(不含血量)"},
	77:   {ID: 77, Name: "战斥2级", Description: "阵眼角色攻击命中时可对随机1个目标附加1支箭矢，非阵眼角色攻击附带箭矢的目标，有10%概率额外附加1支(每次出手最多附加1次)。受到的第2支箭矢封印特技1回合；第4支封印神通1回合；第6支封印法宝1回合；达到7支后箭矢不再增加，并封印阵眼技能(锋矢阵除外）。敌方复活后箭矢减少至1支；奇数回合结束时，敌方各减少2支箭矢；每减少1支可为阵眼方全体永久提升0.4%全属性(不含血量)"},
	78:   {ID: 78, Name: "战斥3级", Description: "阵眼角色攻击命中时可对随机1个目标附加1支箭矢，非阵眼角色攻击附带箭矢的目标，有10%概率额外附加1支(每次出手最多附加1次)。受到的第2支箭矢封印特技1回合；第4支封印神通1回合；第6支封印法宝1回合；达到7支后箭矢不再增加，并封印阵眼技能(锋矢阵除外）。敌方复活后箭矢减少至1支；奇数回合结束时，敌方各减少2支箭矢；每减少1支可为阵眼方全体永久提升0.6%全属性(不含血量)"},
	79:   {ID: 79, Name: "战斥4级", Description: "阵眼角色攻击命中时可对随机1个目标附加1支箭矢，非阵眼角色攻击附带箭矢的目标，有10%概率额外附加1支(每次出手最多附加1次)。受到的第2支箭矢封印特技1回合；第4支封印神通1回合；第6支封印法宝1回合；达到7支后箭矢不再增加，并封印阵眼技能(锋矢阵除外）。敌方复活后箭矢减少至1支；奇数回合结束时，敌方各减少2支箭矢；每减少1支可为阵眼方全体永久提升0.8%全属性(不含血量)"},
	80:   {ID: 80, Name: "战斥5级", Description: "阵眼角色攻击命中时可对随机1个目标附加1支箭矢，非阵眼角色攻击附带箭矢的目标，有10%概率额外附加1支(每次出手最多附加1次)。受到的第2支箭矢封印特技1回合；第4支封印神通1回合；第6支封印法宝1回合；达到7支后箭矢不再增加，并封印阵眼技能(锋矢阵除外）。敌方复活后箭矢减少至1支；奇数回合结束时，敌方各减少2支箭矢；每减少1支可为阵眼方全体永久提升1%全属性(不含血量)"},
	81:   {ID: 81, Name: "星爆1级", Description: "进入战斗开始持续3回合，阵眼角色受到对方相同顺位的角色造成的绝技及普攻伤害降低为1点，非阵眼角色受到对方相同顺位的角色造成伤害降低20%，战斗第4回合开始持续3回合，阵眼角色获得属性提升效果增加50%，非阵眼角色每次出手提升1%全属性（含生命上限）对方场上每有一个角色阵亡离场，当前触发的效果可延长1回合"},
	82:   {ID: 82, Name: "星爆2级", Description: "进入战斗开始持续3回合，阵眼角色受到对方相同顺位的角色造成的绝技及普攻伤害降低为1点，非阵眼角色受到对方相同顺位的角色造成伤害降低40%，战斗第4回合开始持续3回合，阵眼角色获得属性提升效果增加50%，非阵眼角色每次出手提升1%全属性（含生命上限）对方场上每有一个角色阵亡离场，当前触发的效果可延长1回合"},
	83:   {ID: 83, Name: "星爆3级", Description: "进入战斗开始持续3回合，阵眼角色受到对方相同顺位的角色造成的绝技及普攻伤害降低为1点，非阵眼角色受到对方相同顺位的角色造成伤害降低60%，战斗第4回合开始持续3回合，阵眼角色获得属性提升效果增加50%，非阵眼角色每次出手提升1%全属性（含生命上限）对方场上每有一个角色阵亡离场，当前触发的效果可延长1回合"},
	84:   {ID: 84, Name: "星爆4级", Description: "进入战斗开始持续3回合，阵眼角色受到对方相同顺位的角色造成的绝技及普攻伤害降低为1点，非阵眼角色受到对方相同顺位的角色造成伤害降低80%，战斗第4回合开始持续3回合，阵眼角色获得属性提升效果增加50%，非阵眼角色每次出手提升1%全属性（含生命上限）对方场上每有一个角色阵亡离场，当前触发的效果可延长1回合"},
	85:   {ID: 85, Name: "星爆5级", Description: "进入战斗开始持续3回合，阵眼角色受到对方相同顺位的角色造成的绝技及普攻伤害降低为1点，非阵眼角色受到对方相同顺位的角色造成伤害降低90%，战斗第4回合开始持续3回合，阵眼角色获得属性提升效果增加50%，非阵眼角色每次出手提升1%全属性（含生命上限）对方场上每有一个角色阵亡离场，当前触发的效果可延长1回合"},
	86:   {ID: 86, Name: "破军1级", Description: "阵眼角色每回合开始时获得3层军势，非阵眼角色获得1层军势（上限10层）。所有角色回合首次出手不消耗军势，之后每次出手后降低1层军势。根据军势层数叠加获得额外效果，1层及以上：出手提升1%全属性（含生命）；2层及以上：攻击附加己方非幻象角色三攻之和3%的绝对伤害；4层及以上：回合首次出手额外降低自身3军势提升50%最终伤害并连击1次；6层及以上免疫晕眩、混乱、催眠、化形、绝技封印"},
	87:   {ID: 87, Name: "破军2级", Description: "阵眼角色每回合开始时获得3层军势，非阵眼角色获得1层军势（上限10层）。所有角色回合首次出手不消耗军势，之后每次出手后降低1层军势。根据军势层数叠加获得额外效果，1层及以上：出手提升1%全属性（含生命）；2层及以上：攻击附加己方非幻象角色三攻之和5%的绝对伤害；4层及以上：回合首次出手额外降低自身3军势提升50%最终伤害并连击1次；6层及以上免疫晕眩、混乱、催眠、化形、绝技封印"},
	88:   {ID: 88, Name: "破军3级", Description: "阵眼角色每回合开始时获得3层军势，非阵眼角色获得1层军势（上限10层）。所有角色回合首次出手不消耗军势，之后每次出手后降低1层军势。根据军势层数叠加获得额外效果，1层及以上：出手提升1%全属性（含生命）；2层及以上：攻击附加己方非幻象角色三攻之和7%的绝对伤害；4层及以上：回合首次出手额外降低自身3军势提升50%最终伤害并连击1次；6层及以上免疫晕眩、混乱、催眠、化形、绝技封印"},
	89:   {ID: 89, Name: "破军4级", Description: "阵眼角色每回合开始时获得3层军势，非阵眼角色获得1层军势（上限10层）。所有角色回合首次出手不消耗军势，之后每次出手后降低1层军势。根据军势层数叠加获得额外效果，1层及以上：出手提升1%全属性（含生命）；2层及以上：攻击附加己方非幻象角色三攻之和9%的绝对伤害；4层及以上：回合首次出手额外降低自身3军势提升50%最终伤害并连击1次；6层及以上免疫晕眩、混乱、催眠、化形、绝技封印"},
	90:   {ID: 90, Name: "破军5级", Description: "阵眼角色每回合开始时获得3层军势，非阵眼角色获得1层军势（上限10层）。所有角色回合首次出手不消耗军势，之后每次出手后降低1层军势。根据军势层数叠加获得额外效果，1层及以上：出手提升1%全属性（含生命）；2层及以上：攻击附加己方非幻象角色三攻之和12%的绝对伤害；4层及以上：回合首次出手额外降低自身3军势提升50%最终伤害并连击1次；6层及以上免疫晕眩、混乱、催眠、化形、绝技封印"},
	1001: {ID: 1001, Name: "天障", Description: "阵眼角色被敌方相同出手顺位角色攻击时受到伤害减半，且释放绝技时为己方横排免疫晕眩、中毒并提升自身15%抵御概率与抵御等级2回合"},
	1002: {ID: 1002, Name: "天诛", Description: "阵眼角色每回合偷取敌方相同顺位角色4%全属性（生命除外），每次不超过自身属性的10%；若优先于敌方最初相同顺位角色阵亡，可50%血量复活1次"},
	1003: {ID: 1003, Name: "曲流", Description: "战斗开始时，阵眼横排其他角色永久获得副阵眼角色10%的血量上限加成，并抵御1次绝技攻击"},
	1004: {ID: 1004, Name: "摄魂", Description: "阵眼角色获得其他角色当前剩余总血量10%的绝对减伤；阵眼角色阵亡时，可将其2%的全属性加成至所有其他存活角色"},
	1005: {ID: 1005, Name: "锁元", Description: "入场降低阵眼相同顺位敌方角色20%的三攻；敌方相同顺位角色每回合首次被攻击时，永久偷取其2%的三防（每次加成不超过自身4%）"},
	1006: {ID: 1006, Name: "幻转", Description: "奇数回合，阵眼角色无视绝技封印，且每回合首次攻击敌方阵眼同顺位角色时，永久提升6%攻击力；偶数回合，阵眼角色无视神通封印，回合结束扣除敌方血量上限最高者（自己剩余血量百分比*0.25）血量上限"},
	1007: {ID: 1007, Name: "破界", Description: "阵眼角色第1回合免疫自身绝技、神通、特技封印，第2回合开始每次击杀任意目标（含复活）即获得以上免疫效果，持续至当前回合结束；阵眼角色攻击命中数≤3时，附加三攻15%的绝对伤害；若命中数＞3，提升阵眼角色命中数*0.5%的攻击力"},
	1008: {ID: 1008, Name: "回生", Description: "阵眼角色每场战斗可满血复活1次，每回合首次复活时清除横纵范围角色的绝技封印状态，阵眼角色每回合首次绝技攻击为攻击最低者与防御最低者分别永久提升5%三攻与三防，阵眼角色不在内时则永久提升3%"},
	1009: {ID: 1009, Name: "霜刻", Description: "阵眼角色偶数回合获得霜刻效果，霜刻状态下出手前清除自身晕眩、嘲讽、绝技封印、特技封印，回合首次攻击提升自身以及横纵角色8%攻防与8%概率属性"},
	1010: {ID: 1010, Name: "共损", Description: "阵眼角色受到伤害85%将被免疫并累积。每回合结束时己方全体分摊已累积伤害，每存活1名角色减少5%累积伤害并按比例平分，分摊伤害不再免疫"},
	1011: {ID: 1011, Name: "裂锋", Description: "阵眼角色每回合首次攻击命中时可对随机1个目标附加1支箭矢，非阵眼攻击附带箭矢的目标有10%概率额外附加1支（每次出手最多附加1次）。受到的第2支箭矢封印特技1回合；第3支封印神通1回合；第4支封印法宝1回合；添加4支后清空箭矢。每添加1支箭矢，阵眼角色提升2%全属性（不含血量）"},
	1012: {ID: 1012, Name: "连星", Description: "进入战斗前2回合，阵眼角色受到对方相同顺位的角色造成的绝技及普攻伤害降低为1点，非阵眼角色受到对方相同顺位的角色造成伤害降低90%，战斗第3回合开始持续2回合，阵眼角色获得属性提升效果增加30%，非阵眼角色每次出手提升1%全属性（含生命上限）"},
	1013: {ID: 1013, Name: "蓄势", Description: "阵眼角色每回合开始时获得3层军势（上限10层），回合首次出手不消耗军势，之后每次出手后降低1层军势。根据军势层数叠加获得额外效果，1层及以上：出手提升1%全属性（含生命）；2层及以上：攻击附加己方非幻象角色三攻之和8%的绝对伤害；4层及以上：回合首次出手降低自身3军势连击1次；6层及以上免疫晕眩、混乱、催眠、化形、绝技封印"},
}

var tacticsWarAttrNames = map[int32]string{
	1:  "生命",
	8:  "命中等级",
	9:  "挡格等级",
	10: "闪避等级",
	11: "暴击等级",
	13: "破击等级",
	14: "韧性等级",
	15: "必杀等级",
	16: "守护等级",
	24: "先攻值",
	26: "伤害加成",
	27: "伤害减免",
	30: "破防等级",
	31: "破防概率",
	33: "抵御概率",
	34: "抵御等级",
}

var tacticsRefinerySkills = []TacticsRefinerySkillMeta{
	{DeployID: 9, SkillType: 1, Name: "喋血·天", Desc: "己方每个非阵眼非幻象角色阵亡时（含复活）阵眼角色获得的绝对减伤和绝对伤害提升100%（至多叠加3次），阵眼角色击杀任意敌方非幻象目标后重置"},
	{DeployID: 9, SkillType: 2, Name: "摄魂·天", Desc: "非阵眼角色阵亡时，清除阵眼角色的绝技、特技、神通、法宝封印并将其12%全属性（含血量）加成至阵眼角色（最大不超过该角色24%）"},
}

func LookupTacticsLevelMeta(level int32) (TacticsLevelMeta, bool) {
	m, ok := tacticsLevelMetaMap[level]
	return m, ok
}

func LookupTacticsDeployMeta(deployID int16) (TacticsDeployMeta, bool) {
	m, ok := tacticsDeployMetaMap[deployID]
	return m, ok
}

func LookupTacticsDeployAdditionMeta(additionID int32) (TacticsDeployAdditionMeta, bool) {
	m, ok := tacticsDeployAdditionMetaMap[additionID]
	return m, ok
}

func LookupTacticsEyeSkillMeta(skillID int32) (TacticsEyeSkillMeta, bool) {
	m, ok := tacticsEyeSkillMetaMap[skillID]
	return m, ok
}

func LookupTacticsRefinerySkill(deployID int16, skillType int8) (TacticsRefinerySkillMeta, bool) {
	for _, s := range tacticsRefinerySkills {
		if s.DeployID == deployID && s.SkillType == skillType {
			return s, true
		}
	}
	return TacticsRefinerySkillMeta{}, false
}

// TacticsEyeSeqName 返回顺位/阵眼位置名称（1~5 -> 一手~五手）。
func TacticsEyeSeqName(seq int8) string {
	switch seq {
	case 1:
		return "一手"
	case 2:
		return "二手"
	case 3:
		return "三手"
	case 4:
		return "四手"
	case 5:
		return "五手"
	default:
		return "未设置"
	}
}

// FormatTacticsAddon 按官方 TacticsData.getAddonValue 公式计算并格式化阵法顺位加成属性。
func FormatTacticsAddon(additionID, addPoint int32) string {
	meta, ok := tacticsDeployAdditionMetaMap[additionID]
	if !ok {
		return fmt.Sprintf("属性 #%d（+%d点）", additionID, addPoint)
	}
	val := float64(meta.AddValue) + float64(meta.PerValue)*0.1*float64(addPoint)
	label := tacticsWarAttrNames[meta.AddType]
	if label == "" {
		label = fmt.Sprintf("属性 #%d", meta.AddType)
	}
	switch meta.AddType {
	case 26: // hurt_add
		label = "造成伤害"
	case 27: // hurt_reduce
		label = "受到伤害"
		val = -val
	}
	scaled := int(math.Trunc(val*10 + math.Copysign(1e-9, val)))
	trunc := float64(scaled) / 10.0
	sign := ""
	if trunc > 0 {
		sign = "+"
	}
	var numStr string
	if scaled%10 == 0 {
		numStr = fmt.Sprintf("%s%d", sign, scaled/10)
	} else {
		numStr = fmt.Sprintf("%s%.1f", sign, trunc)
	}
	if meta.AddType != 24 {
		numStr += "%"
	}
	return fmt.Sprintf("%s %s", label, numStr)
}
