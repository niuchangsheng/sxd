// Code generated from official Main.swf BecomeImmortalType, PracticesoulLawTypeData & XiuZhenRealmTypeData.
package protocol

import "fmt"

const (
	ActionIDBecomeImmortalData   uint32 = 0x00860000 // 134/0 get_become_immortal_data
	ActionIDBecomeImmortal3Way   uint32 = 0x00860008 // 134/8 get_player_3_way
	ActionIDPracticeSoulLawMain  uint32 = 0x02EA0001 // 746/1 get_player_panel_info
	ActionIDPracticeSoulLawDan   uint32 = 0x02EA0002 // 746/2 get_golden_dan_panel_info
	ActionIDXiuZhenMainPanel     uint32 = 0x02280001 // 552/1 main_panel
	ActionIDXiuZhenGetStep       uint32 = 0x02280004 // 552/4 get_step
)

// BecomeImmortalLevelMeta 百炼成仙境界阶位元数据（来自 BecomeImmortalType.Immortals）。
type BecomeImmortalLevelMeta struct {
	Level     int32
	Name      string
	Star      int32
	Strength  int32 // 基础武力加成
	Agile     int32 // 基础绝技加成
	Intellect int32 // 基础法术加成
	BuffID    int32
	Limit     int32
}

// XiuZhenStepMeta 修真境界阶段元数据（来自 XiuZhenRealmTypeData.stepList）。
type XiuZhenStepMeta struct {
	ID          int32
	Name        string
	NeedPoints  int32
	EffectRate1 int32 // 阶位赛中主角攻防提升 %
	EffectRate2 int32 // 副本战斗中全属性提升 %
	EffectRate3 int32 // 小型赛事队伍生命提升 %
	EffectRate4 int32 // 巅峰赛事队伍先攻提升 %
}

var BecomeImmortalCatalog = map[int32]BecomeImmortalLevelMeta{
	1: {Level: 1, Name: "地仙", Star: 0, Strength: 0, Agile: 0, Intellect: 0, BuffID: 0, Limit: 60},
	2: {Level: 2, Name: "地仙", Star: 1, Strength: 2, Agile: 2, Intellect: 2, BuffID: 1, Limit: 120},
	3: {Level: 3, Name: "地仙", Star: 2, Strength: 4, Agile: 4, Intellect: 4, BuffID: 1, Limit: 150},
	4: {Level: 4, Name: "地仙", Star: 3, Strength: 6, Agile: 6, Intellect: 6, BuffID: 2, Limit: 260},
	5: {Level: 5, Name: "地仙", Star: 4, Strength: 8, Agile: 8, Intellect: 8, BuffID: 2, Limit: 300},
	6: {Level: 6, Name: "地仙", Star: 5, Strength: 10, Agile: 10, Intellect: 10, BuffID: 3, Limit: 360},
	7: {Level: 7, Name: "飞仙", Star: 1, Strength: 12, Agile: 12, Intellect: 12, BuffID: 4, Limit: 450},
	8: {Level: 8, Name: "飞仙", Star: 2, Strength: 14, Agile: 14, Intellect: 14, BuffID: 5, Limit: 530},
	9: {Level: 9, Name: "飞仙", Star: 3, Strength: 16, Agile: 16, Intellect: 16, BuffID: 5, Limit: 620},
	10: {Level: 10, Name: "飞仙", Star: 4, Strength: 18, Agile: 18, Intellect: 18, BuffID: 6, Limit: 700},
	11: {Level: 11, Name: "飞仙", Star: 5, Strength: 20, Agile: 20, Intellect: 20, BuffID: 6, Limit: 780},
	12: {Level: 12, Name: "长生仙", Star: 1, Strength: 22, Agile: 22, Intellect: 22, BuffID: 7, Limit: 850},
	13: {Level: 13, Name: "长生仙", Star: 2, Strength: 24, Agile: 24, Intellect: 24, BuffID: 8, Limit: 900},
	14: {Level: 14, Name: "长生仙", Star: 3, Strength: 26, Agile: 26, Intellect: 26, BuffID: 9, Limit: 980},
	15: {Level: 15, Name: "长生仙", Star: 4, Strength: 28, Agile: 28, Intellect: 28, BuffID: 9, Limit: 1000},
	16: {Level: 16, Name: "长生仙", Star: 5, Strength: 30, Agile: 30, Intellect: 30, BuffID: 10, Limit: 1050},
	17: {Level: 17, Name: "通玄上仙", Star: 1, Strength: 32, Agile: 32, Intellect: 32, BuffID: 10, Limit: 1100},
	18: {Level: 18, Name: "通玄上仙", Star: 2, Strength: 34, Agile: 34, Intellect: 34, BuffID: 11, Limit: 1200},
	19: {Level: 19, Name: "通玄上仙", Star: 3, Strength: 36, Agile: 36, Intellect: 36, BuffID: 12, Limit: 1280},
	20: {Level: 20, Name: "通玄上仙", Star: 4, Strength: 38, Agile: 38, Intellect: 38, BuffID: 13, Limit: 1400},
	21: {Level: 21, Name: "通玄上仙", Star: 5, Strength: 40, Agile: 40, Intellect: 40, BuffID: 13, Limit: 1500},
	22: {Level: 22, Name: "大罗金仙", Star: 1, Strength: 42, Agile: 42, Intellect: 42, BuffID: 14, Limit: 1650},
	23: {Level: 23, Name: "大罗金仙", Star: 2, Strength: 44, Agile: 44, Intellect: 44, BuffID: 14, Limit: 1700},
	24: {Level: 24, Name: "大罗金仙", Star: 3, Strength: 46, Agile: 46, Intellect: 46, BuffID: 15, Limit: 1750},
	25: {Level: 25, Name: "大罗金仙", Star: 4, Strength: 48, Agile: 48, Intellect: 48, BuffID: 16, Limit: 1850},
	26: {Level: 26, Name: "大罗金仙", Star: 5, Strength: 50, Agile: 50, Intellect: 50, BuffID: 17, Limit: 1900},
	27: {Level: 27, Name: "天尊金仙", Star: 1, Strength: 52, Agile: 52, Intellect: 52, BuffID: 17, Limit: 1950},
	28: {Level: 28, Name: "天尊金仙", Star: 2, Strength: 54, Agile: 54, Intellect: 54, BuffID: 18, Limit: 2000},
	29: {Level: 29, Name: "天尊金仙", Star: 3, Strength: 56, Agile: 56, Intellect: 56, BuffID: 18, Limit: 2050},
	30: {Level: 30, Name: "天尊金仙", Star: 4, Strength: 58, Agile: 58, Intellect: 58, BuffID: 19, Limit: 2100},
	31: {Level: 31, Name: "天尊金仙", Star: 5, Strength: 60, Agile: 60, Intellect: 60, BuffID: 20, Limit: 2150},
	32: {Level: 32, Name: "化虚道仙", Star: 1, Strength: 62, Agile: 62, Intellect: 62, BuffID: 21, Limit: 2250},
	33: {Level: 33, Name: "化虚道仙", Star: 2, Strength: 64, Agile: 64, Intellect: 64, BuffID: 22, Limit: 2400},
	34: {Level: 34, Name: "化虚道仙", Star: 3, Strength: 66, Agile: 66, Intellect: 66, BuffID: 23, Limit: 2490},
	35: {Level: 35, Name: "化虚道仙", Star: 4, Strength: 68, Agile: 68, Intellect: 68, BuffID: 24, Limit: 2600},
	36: {Level: 36, Name: "化虚道仙", Star: 5, Strength: 70, Agile: 70, Intellect: 70, BuffID: 25, Limit: 2700},
	37: {Level: 37, Name: "九宫灵仙", Star: 1, Strength: 72, Agile: 72, Intellect: 72, BuffID: 26, Limit: 2800},
	38: {Level: 38, Name: "九宫灵仙", Star: 2, Strength: 74, Agile: 74, Intellect: 74, BuffID: 27, Limit: 2900},
	39: {Level: 39, Name: "九宫灵仙", Star: 3, Strength: 76, Agile: 76, Intellect: 76, BuffID: 28, Limit: 3000},
	40: {Level: 40, Name: "九宫灵仙", Star: 4, Strength: 78, Agile: 78, Intellect: 78, BuffID: 29, Limit: 3150},
	41: {Level: 41, Name: "九宫灵仙", Star: 5, Strength: 80, Agile: 80, Intellect: 80, BuffID: 30, Limit: 3300},
	42: {Level: 42, Name: "玉霄上仙", Star: 1, Strength: 82, Agile: 82, Intellect: 82, BuffID: 31, Limit: 3450},
	43: {Level: 43, Name: "玉霄上仙", Star: 2, Strength: 84, Agile: 84, Intellect: 84, BuffID: 32, Limit: 3500},
	44: {Level: 44, Name: "玉霄上仙", Star: 3, Strength: 86, Agile: 86, Intellect: 86, BuffID: 33, Limit: 3650},
	45: {Level: 45, Name: "玉霄上仙", Star: 4, Strength: 88, Agile: 88, Intellect: 88, BuffID: 34, Limit: 3720},
	46: {Level: 46, Name: "玉霄上仙", Star: 5, Strength: 90, Agile: 90, Intellect: 90, BuffID: 35, Limit: 3850},
	47: {Level: 47, Name: "凌霄上仙", Star: 1, Strength: 92, Agile: 92, Intellect: 92, BuffID: 36, Limit: 4000},
	48: {Level: 48, Name: "凌霄上仙", Star: 2, Strength: 94, Agile: 94, Intellect: 94, BuffID: 37, Limit: 4100},
	49: {Level: 49, Name: "凌霄上仙", Star: 3, Strength: 96, Agile: 96, Intellect: 96, BuffID: 38, Limit: 4200},
	50: {Level: 50, Name: "凌霄上仙", Star: 4, Strength: 98, Agile: 98, Intellect: 98, BuffID: 39, Limit: 4300},
	51: {Level: 51, Name: "凌霄上仙", Star: 5, Strength: 100, Agile: 100, Intellect: 100, BuffID: 40, Limit: 4400},
}

var XiuZhenStepCatalog = []XiuZhenStepMeta{
	{ID: 1, Name: "真人", NeedPoints: 300, EffectRate1: 4, EffectRate2: 3, EffectRate3: 3, EffectRate4: 1},
	{ID: 2, Name: "上仙", NeedPoints: 600, EffectRate1: 8, EffectRate2: 6, EffectRate3: 6, EffectRate4: 2},
	{ID: 3, Name: "玄仙", NeedPoints: 1000, EffectRate1: 12, EffectRate2: 9, EffectRate3: 9, EffectRate4: 3},
	{ID: 4, Name: "真仙", NeedPoints: 1600, EffectRate1: 16, EffectRate2: 12, EffectRate3: 12, EffectRate4: 4},
	{ID: 5, Name: "至仙", NeedPoints: 2200, EffectRate1: 20, EffectRate2: 15, EffectRate3: 15, EffectRate4: 5},
	{ID: 6, Name: "天君", NeedPoints: 3000, EffectRate1: 24, EffectRate2: 18, EffectRate3: 18, EffectRate4: 6},
	{ID: 7, Name: "天尊", NeedPoints: 4000, EffectRate1: 28, EffectRate2: 21, EffectRate3: 21, EffectRate4: 7},
	{ID: 8, Name: "天帝", NeedPoints: 5000, EffectRate1: 32, EffectRate2: 24, EffectRate3: 24, EffectRate4: 8},
	{ID: 9, Name: "鸿蒙", NeedPoints: 6500, EffectRate1: 36, EffectRate2: 27, EffectRate3: 27, EffectRate4: 9},
	{ID: 10, Name: "涅槃", NeedPoints: 9000, EffectRate1: 40, EffectRate2: 30, EffectRate3: 30, EffectRate4: 10},
	{ID: 11, Name: "元圣", NeedPoints: 12000, EffectRate1: 44, EffectRate2: 33, EffectRate3: 33, EffectRate4: 11},
}

// FormatBecomeImmortalTitle 将成仙等级映射为游戏内境界称谓（如「凌霄上仙5星」）。
func FormatBecomeImmortalTitle(level int32) string {
	if meta, ok := BecomeImmortalCatalog[level]; ok {
		if meta.Star > 0 {
			return fmt.Sprintf("%s%d星", meta.Name, meta.Star)
		}
		return meta.Name
	}
	if level <= 0 {
		return "未开启"
	}
	return fmt.Sprintf("百炼成仙 %d 阶", level)
}

// BecomeImmortalData 134/0 get_become_immortal_data 响应。
type BecomeImmortalData struct {
	Level      int32 // Short
	Exp        int32 // Int
	NextLevel  int32 // Short
}

func BuildBecomeImmortalDataPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDBecomeImmortalData, nil)
}

func ParseBecomeImmortalDataResponse(payload []byte) (*BecomeImmortalData, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	lv, err := r.ReadInt16()
	if err != nil {
		return nil, err
	}
	exp, err := r.ReadInt32()
	if err != nil {
		return nil, err
	}
	nxt, err := r.ReadInt16()
	if err != nil {
		return nil, err
	}
	return &BecomeImmortalData{Level: int32(lv), Exp: exp, NextLevel: int32(nxt)}, nil
}

// BecomeImmortal3Way 134/8 get_player_3_way 主角百炼成仙三维属性加成。
type BecomeImmortal3Way struct {
	Strength  int32 // 武力
	Agile     int32 // 绝技
	Intellect int32 // 法术
}

func BuildBecomeImmortal3WayPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDBecomeImmortal3Way, nil)
}

func ParseBecomeImmortal3WayResponse(payload []byte) (*BecomeImmortal3Way, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	v, err := readInt32s(r, 3)
	if err != nil {
		return nil, err
	}
	return &BecomeImmortal3Way{Strength: v[0], Agile: v[1], Intellect: v[2]}, nil
}

// PracticeSoulLawInfo 746/1 (主角) / 746/2 (金丹) 炼魂法则面板信息。
type PracticeSoulLawInfo struct {
	Result         uint8 // 0 == SUCCESS
	ZhenYanNum     int32
	NeiDanNum      int32
	Levels         int32 // 当前层数 (0..10)
	Heights        int32 // 当前重数 (0..10)
	LingValue      int32
	TotalSuppress  int32 // 法则总压制 (除以 10 为 %)
	TotalResist    int32 // 法则总抵抗 (除以 10 为 %)
	TotalAttribute int32 // 法则总提升 (%)
}

func BuildPracticeSoulLawMainPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPracticeSoulLawMain, nil)
}

func ParsePracticeSoulLawResponse(payload []byte) (*PracticeSoulLawInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	v, err := readInt32s(r, 8)
	if err != nil {
		return nil, err
	}
	return &PracticeSoulLawInfo{
		Result:         res,
		ZhenYanNum:     v[0],
		NeiDanNum:      v[1],
		Levels:         v[2],
		Heights:        v[3],
		LingValue:      v[4],
		TotalSuppress:  v[5],
		TotalResist:    v[6],
		TotalAttribute: v[7],
	}, nil
}

// XiuZhenMainPanel 552/1 修真境界主面板数据。
type XiuZhenMainPanel struct {
	Result     uint8 // 0 == SUCCESS
	RoleID     int32
	SuitID     int32
	Points     int32 // 当前修真魂魄
	TypePoints map[int32]int32
	CurStepID  int32 // 已解锁最高修真阶段 ID (1..11)
}

func BuildXiuZhenMainPanelPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDXiuZhenMainPanel, nil)
}

func BuildXiuZhenGetStepPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDXiuZhenGetStep, nil)
}

func ParseXiuZhenGetStepResponse(payload []byte) (int32, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return 0, err
	}
	if res != 0 {
		return 0, fmt.Errorf("552/4 result=%d", res)
	}
	return r.ReadInt32()
}

func ParseXiuZhenMainPanelResponse(payload []byte) (*XiuZhenMainPanel, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	out := &XiuZhenMainPanel{Result: res, TypePoints: make(map[int32]int32)}
	if res != 0 {
		return out, nil
	}
	if out.RoleID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.SuitID, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if out.Points, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	// cond_list: [[Int, Int]]
	cc, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	if err := skipInt32s(r, int(cc)*2); err != nil {
		return out, nil
	}
	// typeList: [[Int type_id, Int points]]
	tc, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	for i := 0; i < int(tc); i++ {
		pair, err := readInt32s(r, 2)
		if err != nil {
			break
		}
		out.TypePoints[pair[0]] = pair[1]
	}
	// stepList: [[Int step_id, Int state]]
	sc, err := r.ReadUint16()
	if err != nil {
		return out, nil
	}
	for i := 0; i < int(sc); i++ {
		pair, err := readInt32s(r, 2)
		if err != nil {
			break
		}
		// state > 0 表示已达到/已领奖阶段
		if pair[1] > 0 && pair[0] > out.CurStepID {
			out.CurStepID = pair[0]
		}
	}
	return out, nil
}

// XiuZhenStepByPoints 按修真魂魄或当前阶段 ID 解析当前修真阶段与下一阶段所需魂魄。
func XiuZhenStepByPoints(curStepID, points int32) (cur *XiuZhenStepMeta, nextNeed int32, nextName string) {
	// 服务端 curStepID 仅在魂魄点数已达该阶门槛时采信，否则按实际魂魄点数取最高达标阶段
	if curStepID > 0 {
		for i := range XiuZhenStepCatalog {
			if XiuZhenStepCatalog[i].ID == curStepID && (points <= 0 || points >= XiuZhenStepCatalog[i].NeedPoints) {
				cur = &XiuZhenStepCatalog[i]
				if i+1 < len(XiuZhenStepCatalog) {
					nextNeed = XiuZhenStepCatalog[i+1].NeedPoints
					nextName = XiuZhenStepCatalog[i+1].Name
				} else {
					nextNeed = XiuZhenStepCatalog[i].NeedPoints
				}
				return cur, nextNeed, nextName
			}
		}
	}
	for i := range XiuZhenStepCatalog {
		if points >= XiuZhenStepCatalog[i].NeedPoints {
			cur = &XiuZhenStepCatalog[i]
			if i+1 < len(XiuZhenStepCatalog) {
				nextNeed = XiuZhenStepCatalog[i+1].NeedPoints
				nextName = XiuZhenStepCatalog[i+1].Name
			} else {
				nextNeed = XiuZhenStepCatalog[i].NeedPoints
			}
		} else if cur == nil {
			nextNeed = XiuZhenStepCatalog[i].NeedPoints
			nextName = XiuZhenStepCatalog[i].Name
			break
		}
	}
	return cur, nextNeed, nextName
}
