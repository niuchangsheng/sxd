package protocol

// Code generated from Main.swf (MiracleFightersType / MiracleFighters2Type) and templet.swf (RoleStuntData).

// MiracleDoorMeta 描述奇门遁甲八门（开门~死门）每门对应的两阶战场技能。
type MiracleDoorMeta struct {
	Stage      int32  // 1..8
	DoorName   string // 开门/休门/生门/伤门/杜门/景门/惊门/死门
	Stunt1ID   int32  // 8级解锁（奇门一：聚气；奇门二：负甲）
	Stunt1Name string
	Stunt1Desc string
	Stunt2ID   int32  // 16级解锁（奇门一：破甲；奇门二：铁甲）
	Stunt2Name string
	Stunt2Desc string
}

// Miracle1LevelAttrs 奇门一累计属性加成（1..128）。
type Miracle1LevelAttrs struct {
	Health       int32
	Attack       int32
	Defense      int32
	StuntAttack  int32
	StuntDefense int32
	MagicAttack  int32
	MagicDefense int32
	FirstAttack  int32
}

// Miracle2LevelAttrs 奇门二累计属性加成（1..128）。
type Miracle2LevelAttrs struct {
	Health        int32
	Critical      int32
	Hit           int32
	BreakBlock    int32
	BreakCritical int32
	Dodge         int32
	Block         int32
}

var MiracleDoorNames = [9]string{"", "开门", "休门", "生门", "伤门", "杜门", "景门", "惊门", "死门"}

var Miracle1Doors = map[int32]MiracleDoorMeta{
	1: {Stage: 1, DoorName: "开门", Stunt1ID: 401, Stunt1Name: "聚气一阶", Stunt1Desc: "初始气势提升5点", Stunt2ID: 402, Stunt2Name: "破甲一阶", Stunt2Desc: "气势达到120时，忽视敌方20%神甲"},
	2: {Stage: 2, DoorName: "休门", Stunt1ID: 403, Stunt1Name: "聚气二阶", Stunt1Desc: "初始气势提升10点", Stunt2ID: 404, Stunt2Name: "破甲二阶", Stunt2Desc: "气势达到125时，忽视敌方25%神甲（继承低阶效果）"},
	3: {Stage: 3, DoorName: "生门", Stunt1ID: 405, Stunt1Name: "聚气三阶", Stunt1Desc: "初始气势提升15点", Stunt2ID: 411, Stunt2Name: "破甲三阶", Stunt2Desc: "气势达到130时，忽视敌方30%神甲（继承低阶效果）"},
	4: {Stage: 4, DoorName: "伤门", Stunt1ID: 406, Stunt1Name: "聚气四阶", Stunt1Desc: "初始气势提升20点", Stunt2ID: 412, Stunt2Name: "破甲四阶", Stunt2Desc: "气势达到135时，忽视敌方35%神甲（继承低阶效果）"},
	5: {Stage: 5, DoorName: "杜门", Stunt1ID: 407, Stunt1Name: "聚气五阶", Stunt1Desc: "初始气势提升25点", Stunt2ID: 413, Stunt2Name: "破甲五阶", Stunt2Desc: "气势达到140时，忽视敌方40%神甲（继承低阶效果）"},
	6: {Stage: 6, DoorName: "景门", Stunt1ID: 408, Stunt1Name: "聚气六阶", Stunt1Desc: "初始气势提升30点", Stunt2ID: 414, Stunt2Name: "破甲六阶", Stunt2Desc: "气势达到145时，忽视敌方45%神甲（继承低阶效果）"},
	7: {Stage: 7, DoorName: "惊门", Stunt1ID: 409, Stunt1Name: "聚气七阶", Stunt1Desc: "初始气势提升35点", Stunt2ID: 415, Stunt2Name: "破甲七阶", Stunt2Desc: "气势达到150时，忽视敌方50%神甲（继承低阶效果）"},
	8: {Stage: 8, DoorName: "死门", Stunt1ID: 410, Stunt1Name: "聚气八阶", Stunt1Desc: "初始气势提升40点", Stunt2ID: 416, Stunt2Name: "破甲八阶", Stunt2Desc: "气势达到155时，忽视敌方55%神甲（继承低阶效果）"},
}

var Miracle2Doors = map[int32]MiracleDoorMeta{
	1: {Stage: 1, DoorName: "开门", Stunt1ID: 558, Stunt1Name: "负甲一阶", Stunt1Desc: "增加1片初始神甲", Stunt2ID: 559, Stunt2Name: "铁甲一阶", Stunt2Desc: "神甲达到10片时，增加自身20%神甲抵抗"},
	2: {Stage: 2, DoorName: "休门", Stunt1ID: 560, Stunt1Name: "负甲二阶", Stunt1Desc: "增加2片初始神甲", Stunt2ID: 561, Stunt2Name: "铁甲二阶", Stunt2Desc: "神甲达到12片时，增加自身25%神甲抵抗"},
	3: {Stage: 3, DoorName: "生门", Stunt1ID: 562, Stunt1Name: "负甲三阶", Stunt1Desc: "增加3片初始神甲", Stunt2ID: 563, Stunt2Name: "铁甲三阶", Stunt2Desc: "神甲达到14片时，增加自身30%神甲抵抗"},
	4: {Stage: 4, DoorName: "伤门", Stunt1ID: 564, Stunt1Name: "负甲四阶", Stunt1Desc: "增加4片初始神甲", Stunt2ID: 565, Stunt2Name: "铁甲四阶", Stunt2Desc: "神甲达到16片时，增加自身35%神甲抵抗"},
	5: {Stage: 5, DoorName: "杜门", Stunt1ID: 566, Stunt1Name: "负甲五阶", Stunt1Desc: "增加5片初始神甲", Stunt2ID: 567, Stunt2Name: "铁甲五阶", Stunt2Desc: "神甲达到18片时，增加自身40%神甲抵抗"},
	6: {Stage: 6, DoorName: "景门", Stunt1ID: 568, Stunt1Name: "负甲六阶", Stunt1Desc: "增加6片初始神甲", Stunt2ID: 569, Stunt2Name: "铁甲六阶", Stunt2Desc: "神甲达到20片时，增加自身45%神甲抵抗"},
	7: {Stage: 7, DoorName: "惊门", Stunt1ID: 570, Stunt1Name: "负甲七阶", Stunt1Desc: "增加7片初始神甲", Stunt2ID: 571, Stunt2Name: "铁甲七阶", Stunt2Desc: "神甲达到22片时，增加自身50%神甲抵抗"},
	8: {Stage: 8, DoorName: "死门", Stunt1ID: 572, Stunt1Name: "负甲八阶", Stunt1Desc: "增加8片初始神甲", Stunt2ID: 573, Stunt2Name: "铁甲八阶", Stunt2Desc: "神甲达到25片时，增加自身55%神甲抵抗"},
}

// Miracle1CumulativeAttrs 返回奇门一达到 level 级时的累计属性加成。
func Miracle1CumulativeAttrs(level int32) Miracle1LevelAttrs {
	var tot Miracle1LevelAttrs
	for _, row := range miracle1Levels {
		if row.level > level { break }
		tot.Health += row.a.Health
		tot.Attack += row.a.Attack
		tot.Defense += row.a.Defense
		tot.StuntAttack += row.a.StuntAttack
		tot.StuntDefense += row.a.StuntDefense
		tot.MagicAttack += row.a.MagicAttack
		tot.MagicDefense += row.a.MagicDefense
		tot.FirstAttack += row.a.FirstAttack
	}
	return tot
}

var miracle1Levels = []struct{ level int32; a Miracle1LevelAttrs }{
	{1, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{2, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{3, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{4, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{5, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{6, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{7, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{9, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{10, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{11, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{12, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{13, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{14, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{15, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{17, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{18, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{19, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{20, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{21, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{22, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{23, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{25, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{26, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{27, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{28, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{29, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{30, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{31, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{33, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{34, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{35, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{36, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{37, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{38, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{39, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{41, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{42, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{43, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{44, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{45, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{46, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{47, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{49, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{50, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{51, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{52, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{53, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{54, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{55, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{57, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{58, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{59, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{60, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{61, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{62, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{63, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{65, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{66, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{67, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{68, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{69, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{70, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{71, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{73, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{74, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{75, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{76, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{77, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{78, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{79, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{81, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{82, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{83, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{84, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{85, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{86, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{87, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{89, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{90, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{91, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{92, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{93, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{94, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{95, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{97, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{98, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{99, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{100, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{101, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{102, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{103, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{105, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{106, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{107, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{108, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{109, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{110, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{111, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{113, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
	{114, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{115, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{116, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{117, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{118, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{119, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{121, Miracle1LevelAttrs{0, 500, 0, 0, 0, 0, 0, 0}},
	{122, Miracle1LevelAttrs{0, 0, 500, 0, 0, 0, 0, 0}},
	{123, Miracle1LevelAttrs{0, 0, 0, 0, 0, 300, 0, 0}},
	{124, Miracle1LevelAttrs{0, 0, 0, 0, 400, 0, 0, 0}},
	{125, Miracle1LevelAttrs{0, 0, 0, 0, 0, 0, 300, 0}},
	{126, Miracle1LevelAttrs{0, 0, 0, 400, 0, 0, 0, 0}},
	{127, Miracle1LevelAttrs{2000, 0, 0, 0, 0, 0, 0, 0}},
}

// Miracle2CumulativeAttrs 返回奇门二达到 level 级时的累计属性加成。
func Miracle2CumulativeAttrs(level int32) Miracle2LevelAttrs {
	var tot Miracle2LevelAttrs
	for _, row := range miracle2Levels {
		if row.level > level { break }
		tot.Health += row.a.Health
		tot.Critical += row.a.Critical
		tot.Hit += row.a.Hit
		tot.BreakBlock += row.a.BreakBlock
		tot.BreakCritical += row.a.BreakCritical
		tot.Dodge += row.a.Dodge
		tot.Block += row.a.Block
	}
	return tot
}

var miracle2Levels = []struct{ level int32; a Miracle2LevelAttrs }{
	{1, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{2, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{3, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{4, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{5, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{6, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{7, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{9, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{10, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{11, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{12, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{13, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{14, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{15, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{17, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{18, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{19, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{20, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{21, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{22, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{23, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{25, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{26, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{27, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{28, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{29, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{30, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{31, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{33, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{34, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{35, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{36, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{37, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{38, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{39, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{41, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{42, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{43, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{44, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{45, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{46, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{47, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{49, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{50, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{51, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{52, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{53, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{54, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{55, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{57, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{58, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{59, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{60, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{61, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{62, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{63, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{65, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{66, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{67, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{68, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{69, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{70, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{71, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{73, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{74, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{75, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{76, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{77, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{78, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{79, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{81, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{82, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{83, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{84, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{85, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{86, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{87, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{89, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{90, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{91, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{92, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{93, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{94, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{95, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{97, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{98, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{99, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{100, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{101, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{102, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{103, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{105, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{106, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{107, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{108, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{109, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{110, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{111, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{113, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{114, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
	{115, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{116, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{117, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{118, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{119, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{121, Miracle2LevelAttrs{0, 0, 0, 0, 0, 0, 15}},
	{122, Miracle2LevelAttrs{0, 0, 0, 0, 0, 15, 0}},
	{123, Miracle2LevelAttrs{0, 0, 15, 0, 0, 0, 0}},
	{124, Miracle2LevelAttrs{1500, 0, 0, 0, 0, 0, 0}},
	{125, Miracle2LevelAttrs{0, 0, 0, 15, 0, 0, 0}},
	{126, Miracle2LevelAttrs{0, 0, 0, 0, 15, 0, 0}},
	{127, Miracle2LevelAttrs{0, 15, 0, 0, 0, 0, 0}},
}
