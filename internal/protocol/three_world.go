// 本文件实现三界修炼跨服登录 (Mod_ThreeWorld_Base 529) 与人界修炼自动修炼优先级
// (Mod_HumanWorld_Base 531) 协议封包解析、28 座官方城镇五行产出静态表与最优 Top 3 排序器。
//
// 协议定义均直接反编译自官方 Main.swf (Mod_ThreeWorld_Base / ThreeWorldData /
// Mod_HumanWorld_Base / HumanWorldData / HumanWorldMapInfo / HumanWorldTypeData)
// 及 human_world/human_world_auto_practice.swf (McHumanWorldAutoPractice)。
//
// 严守 0 元宝红线：本文件不提供任何加速 (531/15) 或元宝消费封包构造方法。
package protocol

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Mod_ThreeWorld_Base (529 / 0x0211) 扩展动作 ID。
const (
	ActionIDThreeWorldGetLoginInfo uint32 = 0x02110002 // 529/2 get_login_info (主服)
	ActionIDThreeWorldLogin        uint32 = 0x02110003 // 529/3 login (三界跨服)
	ActionIDThreeWorldNotifyStatus uint32 = 0x02110005 // 529/5 notify_status
)

// Mod_HumanWorld_Base (531 / 0x0213) 自动修炼扩展动作 ID。
const (
	ActionIDHumanWorldAutoPracticePanel uint32 = 0x0213001B // 531/27 auto_practice_panel (三界跨服)
	ActionIDHumanWorldSetAutoPractice   uint32 = 0x0213001C // 531/28 set_auto_practice (三界跨服)
	ActionIDHumanWorldAutoPracticeInfo  uint32 = 0x0213001D // 531/29 auto_practice_info (主服)
	ActionIDHumanWorldAutoPractice      uint32 = 0x0213001E // 531/30 auto_practice (三界跨服)
)

// Mod_HumanWorld_Base (531) 常用结果码。
const (
	HumanWorldSuccess       uint8 = 0
	HumanWorldFailed        uint8 = 1
	HumanWorldRoomFull      uint8 = 2
	HumanWorldEnterTomorrow uint8 = 3
	HumanWorldInThisRoom    uint8 = 4
	HumanWorldNotInRoom     uint8 = 6
	HumanWorldNoIngot       uint8 = 8
	HumanWorldNotRoom       uint8 = 9
	HumanWorldMaxRefine     uint8 = 10
	HumanWorldTownLock      uint8 = 34
	HumanWorldAllRoomFull   uint8 = 35
)

// Result 返回 529/1 的结果码（0 = SUCCESS）。
func (s *ThreeWorldStatus) Result() uint8 {
	if s == nil {
		return ThreeWorldFailed
	}
	return s.State
}

// Status 返回 529/1 的三界运行状态（2=CLOSE, 3=RESET, 4=IDLE, 5=PRACTICE, 6=COMPLETE, 7=WAIT, 8=OPEN）。
func (s *ThreeWorldStatus) Status() uint8 {
	if s == nil {
		return ThreeWorldClose
	}
	return s.Sub
}

// FieldID 返回 529/1 的跨服战区/场次 ID（供 529/2 get_login_info 使用）。
func (s *ThreeWorldStatus) FieldID() int32 {
	if s == nil {
		return 0
	}
	return s.V1
}

// NextTime 返回 529/1 的阶段切换时间戳（WAIT 状态为下次开放时间，OPEN/IDLE 等状态为赛季重置时间）。
func (s *ThreeWorldStatus) NextTime() int32 {
	if s == nil {
		return 0
	}
	return s.V2
}

// NextRefine 返回 529/1 的当前修炼炼化完成时间戳。
func (s *ThreeWorldStatus) NextRefine() int32 {
	if s == nil {
		return 0
	}
	return s.V3
}

// ThreeWorldStatusText 返回 529/1 status 字段的中文描述。
func ThreeWorldStatusText(status uint8) string {
	switch status {
	case ThreeWorldClose:
		return "已关闭"
	case ThreeWorldReset:
		return "赛季重置中"
	case ThreeWorldIdle:
		return "空闲待修炼"
	case ThreeWorldPractice:
		return "修炼中"
	case ThreeWorldComplete:
		return "修炼完成待结算"
	case ThreeWorldWait:
		return "等待开放"
	case ThreeWorldOpen:
		return "已开放"
	default:
		return fmt.Sprintf("状态(%d)", status)
	}
}

// HumanWorldResultText 返回 Mod_HumanWorld_Base (531) 结果码的中文描述。
func HumanWorldResultText(code uint8) string {
	switch code {
	case HumanWorldSuccess:
		return "成功"
	case HumanWorldFailed:
		return "失败"
	case HumanWorldRoomFull:
		return "房间已满"
	case HumanWorldEnterTomorrow:
		return "需明日进入"
	case HumanWorldInThisRoom:
		return "已在该房间中"
	case HumanWorldNotInRoom:
		return "不在修炼房间中"
	case HumanWorldNoIngot:
		return "元宝不足"
	case HumanWorldNotRoom:
		return "房间不存在"
	case HumanWorldMaxRefine:
		return "炼化次数已达上限"
	case HumanWorldTownLock:
		return "区域尚未解锁"
	case HumanWorldAllRoomFull:
		return "全部房间已满"
	default:
		return fmt.Sprintf("结果码(%d)", code)
	}
}

// ThreeWorldLoginInfo 表示 529/2 get_login_info 返回的三界跨服连接凭据。
type ThreeWorldLoginInfo struct {
	Result     uint8
	Host       string
	PortStr    string
	Port       int
	ServerName string
	Node       string
	Time       int32
	PassCode   string
}

// BuildThreeWorldGetLoginInfoPacket 构造 529/2 get_login_info 封包。
func BuildThreeWorldGetLoginInfoPacket(fieldID int32) *Packet {
	w := NewWriter().WriteInt32(fieldID)
	return NewPacket(ActionIDThreeWorldGetLoginInfo, w.Bytes())
}

// ParseThreeWorldGetLoginInfo 解析 529/2 回包：
// [UByte result, String host, String port, String server_name, String node, Int32 time, String pass_code]。
func ParseThreeWorldGetLoginInfo(payload []byte) (*ThreeWorldLoginInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &ThreeWorldLoginInfo{}
	var err error
	if info.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("三界登录凭据结果码读取失败: %w", err)
	}
	if info.Result != ThreeWorldSuccess {
		return info, nil
	}
	if info.Host, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("三界登录凭据 host 读取失败: %w", err)
	}
	if info.PortStr, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("三界登录凭据 port 读取失败: %w", err)
	}
	if p, pErr := strconv.Atoi(strings.TrimSpace(info.PortStr)); pErr == nil && p > 0 {
		info.Port = p
	}
	if info.ServerName, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("三界登录凭据 server_name 读取失败: %w", err)
	}
	if info.Node, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("三界登录凭据 node 读取失败: %w", err)
	}
	if info.Time, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("三界登录凭据 time 读取失败: %w", err)
	}
	if info.PassCode, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("三界登录凭据 pass_code 读取失败: %w", err)
	}
	return info, nil
}

// ThreeWorldLoginRequest 表示 529/3 login 请求参数。
type ThreeWorldLoginRequest struct {
	ServerName string
	PlayerID   int32
	Node       string
	Time       int32
	PassCode   string
}

// ThreeWorldLoginResult 表示 529/3 login 回包结果。
type ThreeWorldLoginResult struct {
	Result     uint8
	RegID      int32
	ServerTime int32
	IsFirst    int32
	PKStep     int32
}

// BuildThreeWorldLoginPacket 构造 529/3 login 封包：
// [String server_name, Int32 player_id, String node, Int32 time, String pass_code]。
func BuildThreeWorldLoginPacket(req ThreeWorldLoginRequest) (*Packet, error) {
	if strings.TrimSpace(req.ServerName) == "" || strings.TrimSpace(req.PassCode) == "" {
		return nil, fmt.Errorf("三界跨服登录参数不完整 (server=%q)", req.ServerName)
	}
	w := NewWriter().
		WriteString(req.ServerName).
		WriteInt32(req.PlayerID).
		WriteString(req.Node).
		WriteInt32(req.Time).
		WriteString(req.PassCode)
	return NewPacket(ActionIDThreeWorldLogin, w.Bytes()), nil
}

// ParseThreeWorldLoginResult 解析 529/3 回包：
// [UByte result, Int32 reg_id, Int32 server_time, Int32 is_first, Int32 pk_step]。
func ParseThreeWorldLoginResult(payload []byte) (*ThreeWorldLoginResult, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &ThreeWorldLoginResult{}
	var err error
	if res.Result, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("三界跨服登录结果码读取失败: %w", err)
	}
	if res.Result != ThreeWorldSuccess {
		return res, nil
	}
	res.RegID, _ = r.ReadInt32()
	res.ServerTime, _ = r.ReadInt32()
	res.IsFirst, _ = r.ReadInt32()
	res.PKStep, _ = r.ReadInt32()
	return res, nil
}

// HumanWorldPracticeInfo 表示 531/12 practice_info 的结构化回包。
type HumanWorldPracticeInfo struct {
	Result      uint8
	TownID      int32
	RoomID      int32
	NextTime    int32
	RefineTimes int32
	RefineMax   int32
	WeekNum     int32
	WeekMax     int32
}

// ParseHumanWorldPracticeInfo 解析 531/12 回包：
// [UByte result, Int32 town_id, Int32 room_id, Int32 next_time, Int32 refine_times, Int32 refine_max, Int32 week_num, Int32 week_max]。
func ParseHumanWorldPracticeInfo(payload []byte) (*HumanWorldPracticeInfo, error) {
	res, vals, err := ParseHumanWorldPractice(payload)
	if err != nil {
		return nil, err
	}
	info := &HumanWorldPracticeInfo{Result: res}
	if len(vals) > 0 {
		info.TownID = vals[0]
	}
	if len(vals) > 1 {
		info.RoomID = vals[1]
	}
	if len(vals) > 2 {
		info.NextTime = vals[2]
	}
	if len(vals) > 3 {
		info.RefineTimes = vals[3]
	}
	if len(vals) > 4 {
		info.RefineMax = vals[4]
	}
	if len(vals) > 5 {
		info.WeekNum = vals[5]
	}
	if len(vals) > 6 {
		info.WeekMax = vals[6]
	}
	return info, nil
}

// ThreeWorldAutoTown 表示 531/27 auto_practice_panel 返回的单座本季刷出城镇状态。
type ThreeWorldAutoTown struct {
	TownID   int32
	Seq      int32 // 1/2/3 表示已选优先级，0 表示未选
	IsUnlock bool  // true 表示当前已解锁可进
}

// ThreeWorldPrioritySlot 表示 531/28 / 531/29 的单条优先级槽位 [seq, town_id]。
type ThreeWorldPrioritySlot struct {
	Seq    int32
	TownID int32
}

// BuildHumanWorldAutoPracticePanelPacket 构造 531/27 auto_practice_panel 查询封包（三界跨服）。
func BuildHumanWorldAutoPracticePanelPacket() *Packet {
	return NewPacket(ActionIDHumanWorldAutoPracticePanel, nil)
}

// ParseHumanWorldAutoPracticePanel 解析 531/27 回包：
// [UByte result, UInt16 count, [Int32 town_id, Int32 seq, Int32 is_unlock]...]。
func ParseHumanWorldAutoPracticePanel(payload []byte) (uint8, []ThreeWorldAutoTown, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return 0, nil, fmt.Errorf("人界自动修炼面板结果码读取失败: %w", err)
	}
	if res != HumanWorldSuccess {
		return res, nil, nil
	}
	count, err := r.ReadUint16()
	if err != nil {
		return res, nil, fmt.Errorf("人界自动修炼面板城镇数读取失败: %w", err)
	}
	towns := make([]ThreeWorldAutoTown, 0, count)
	for i := 0; i < int(count); i++ {
		townID, e1 := r.ReadInt32()
		seq, e2 := r.ReadInt32()
		unlock, e3 := r.ReadInt32()
		if e1 != nil || e2 != nil || e3 != nil {
			return res, towns, fmt.Errorf("人界自动修炼面板第 %d 项读取截断", i)
		}
		towns = append(towns, ThreeWorldAutoTown{
			TownID:   townID,
			Seq:      seq,
			IsUnlock: unlock == 1,
		})
	}
	sort.Slice(towns, func(i, j int) bool {
		return towns[i].TownID < towns[j].TownID
	})
	return res, towns, nil
}

// NormalizePriorityTriple 将任意城镇 ID 列表去重归一化为固定 3 槽 [seq1, seq2, seq3]（空位补 0）。
func NormalizePriorityTriple(townIDs []int32) [3]int32 {
	var out [3]int32
	seen := make(map[int32]struct{}, 3)
	idx := 0
	for _, id := range townIDs {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out[idx] = id
		idx++
		if idx >= 3 {
			break
		}
	}
	return out
}

// BuildHumanWorldSetAutoPracticePacket 构造 531/28 set_auto_practice 封包（三界跨服）。
// 对齐官方 McHumanWorldAutoPractice.selectAutoList：始终发送 3 项 [[1, t1], [2, t2], [3, t3]]。
func BuildHumanWorldSetAutoPracticePacket(townIDs []int32) *Packet {
	triple := NormalizePriorityTriple(townIDs)
	w := NewWriter().WriteUint16(3)
	for seq := int32(1); seq <= 3; seq++ {
		w.WriteInt32(seq).WriteInt32(triple[seq-1])
	}
	return NewPacket(ActionIDHumanWorldSetAutoPractice, w.Bytes())
}

// BuildHumanWorldAutoPracticeInfoPacket 构造 531/29 auto_practice_info 查询封包（主服）。
func BuildHumanWorldAutoPracticeInfoPacket() *Packet {
	return NewPacket(ActionIDHumanWorldAutoPracticeInfo, nil)
}

// ParseHumanWorldAutoPracticeInfo 解析 531/29 回包：
// [UByte result, UInt16 count, [Int32 seq, Int32 town_id]...]。
func ParseHumanWorldAutoPracticeInfo(payload []byte) (uint8, []ThreeWorldPrioritySlot, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res, err := r.ReadUint8()
	if err != nil {
		return 0, nil, fmt.Errorf("人界自动修炼配置结果码读取失败: %w", err)
	}
	if res != HumanWorldSuccess {
		return res, nil, nil
	}
	count, err := r.ReadUint16()
	if err != nil {
		return res, nil, fmt.Errorf("人界自动修炼配置条数读取失败: %w", err)
	}
	slots := make([]ThreeWorldPrioritySlot, 0, count)
	for i := 0; i < int(count); i++ {
		seq, e1 := r.ReadInt32()
		townID, e2 := r.ReadInt32()
		if e1 != nil || e2 != nil {
			return res, slots, fmt.Errorf("人界自动修炼配置第 %d 项读取截断", i)
		}
		if townID > 0 {
			slots = append(slots, ThreeWorldPrioritySlot{Seq: seq, TownID: townID})
		}
	}
	sort.Slice(slots, func(i, j int) bool {
		return slots[i].Seq < slots[j].Seq
	})
	return res, slots, nil
}

// BuildHumanWorldAutoPracticePacket 构造 531/30 auto_practice 进房封包（三界跨服）。
func BuildHumanWorldAutoPracticePacket(townID int32) *Packet {
	w := NewWriter().WriteInt32(townID)
	return NewPacket(ActionIDHumanWorldAutoPractice, w.Bytes())
}

// ThreeWorldTownMeta 表示官方 HumanWorldTypeData.townList 中的城镇五行静态属性。
type ThreeWorldTownMeta struct {
	ID        int32
	Name      string
	TownType  int // 1=普通(50人/房) 2=中级(30人/房) 3=高级(15人/房)
	RoomNum   int
	RoomLimit int
	Jin       int
	Mu        int
	Shui      int
	Huo       int
	Tu        int
}

// ElementSum 返回该城镇每轮炼化产出的五行元素总数和。
func (m ThreeWorldTownMeta) ElementSum() int {
	return m.Jin + m.Mu + m.Shui + m.Huo + m.Tu
}

// Capacity 返回该城镇总修炼房位容量（房间数 × 单房人数上限）。
func (m ThreeWorldTownMeta) Capacity() int {
	return m.RoomNum * m.RoomLimit
}

// TierName 返回区域档位中文名。
func (m ThreeWorldTownMeta) TierName() string {
	switch m.TownType {
	case 1:
		return "普通"
	case 2:
		return "中级"
	case 3:
		return "高级"
	default:
		return "未知"
	}
}

// ElementYield 返回指定单一元素的产出值（jin/mu/shui/huo/tu）。
func (m ThreeWorldTownMeta) ElementYield(elem string) int {
	switch NormalizeThreeWorldElement(elem) {
	case "jin":
		return m.Jin
	case "mu":
		return m.Mu
	case "shui":
		return m.Shui
	case "huo":
		return m.Huo
	case "tu":
		return m.Tu
	default:
		return 0
	}
}

// FormatElements 返回人类可读的五行产出串，例如 "金2 水2 (总4)"。
func (m ThreeWorldTownMeta) FormatElements() string {
	parts := make([]string, 0, 5)
	if m.Jin > 0 {
		parts = append(parts, fmt.Sprintf("金%d", m.Jin))
	}
	if m.Mu > 0 {
		parts = append(parts, fmt.Sprintf("木%d", m.Mu))
	}
	if m.Shui > 0 {
		parts = append(parts, fmt.Sprintf("水%d", m.Shui))
	}
	if m.Huo > 0 {
		parts = append(parts, fmt.Sprintf("火%d", m.Huo))
	}
	if m.Tu > 0 {
		parts = append(parts, fmt.Sprintf("土%d", m.Tu))
	}
	if len(parts) == 0 {
		return "无五行(总0)"
	}
	return fmt.Sprintf("%s (总%d)", strings.Join(parts, " "), m.ElementSum())
}

// NormalizeThreeWorldElement 规范化五行偏向配置值。
func NormalizeThreeWorldElement(elem string) string {
	switch strings.ToLower(strings.TrimSpace(elem)) {
	case "jin", "金":
		return "jin"
	case "mu", "木":
		return "mu"
	case "shui", "水":
		return "shui"
	case "huo", "火":
		return "huo"
	case "tu", "土":
		return "tu"
	default:
		return ""
	}
}

// threeWorldTownCatalog 完整映射官方 Main.swf :: HumanWorldTypeData.townList (全部 28 座城镇)。
var threeWorldTownCatalog = map[int32]ThreeWorldTownMeta{
	107: {ID: 107, Name: "星月坡", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 1, Mu: 0, Shui: 1, Huo: 0, Tu: 1},
	108: {ID: 108, Name: "落日坡", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 1, Mu: 0, Shui: 0, Huo: 1, Tu: 1},
	109: {ID: 109, Name: "九龙坡", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 0, Mu: 1, Shui: 1, Huo: 2, Tu: 0},
	110: {ID: 110, Name: "紫藤林", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 1, Shui: 0, Huo: 1, Tu: 1},
	111: {ID: 111, Name: "绿松林", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 1, Shui: 1, Huo: 1, Tu: 0},
	112: {ID: 112, Name: "幽竹林", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 2, Shui: 0, Huo: 1, Tu: 1},
	113: {ID: 113, Name: "隐龙林", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 1, Mu: 2, Shui: 1, Huo: 0, Tu: 0},
	114: {ID: 114, Name: "水云涧", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 0, Shui: 1, Huo: 0, Tu: 1},
	115: {ID: 115, Name: "南风涧", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 1, Shui: 1, Huo: 0, Tu: 0},
	116: {ID: 116, Name: "天泉涧", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 2, Mu: 0, Shui: 2, Huo: 0, Tu: 0},
	117: {ID: 117, Name: "百花谷", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 1, Shui: 0, Huo: 0, Tu: 1},
	118: {ID: 118, Name: "月牙谷", TownType: 1, RoomNum: 3, RoomLimit: 50, Jin: 0, Mu: 0, Shui: 0, Huo: 1, Tu: 1},
	119: {ID: 119, Name: "万劫谷", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 0, Mu: 2, Shui: 0, Huo: 0, Tu: 2},
	120: {ID: 120, Name: "葬龙谷", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 2, Mu: 0, Shui: 0, Huo: 2, Tu: 0},
	121: {ID: 121, Name: "无量山", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 0, Mu: 1, Shui: 2, Huo: 0, Tu: 1},
	122: {ID: 122, Name: "青丘山", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 0, Mu: 0, Shui: 1, Huo: 1, Tu: 2},
	123: {ID: 123, Name: "长留山", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 2, Mu: 1, Shui: 0, Huo: 1, Tu: 0},
	124: {ID: 124, Name: "不周山", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 1, Mu: 2, Shui: 1, Huo: 0, Tu: 0},
	125: {ID: 125, Name: "帝都山", TownType: 2, RoomNum: 3, RoomLimit: 30, Jin: 1, Mu: 0, Shui: 0, Huo: 2, Tu: 1},
	126: {ID: 126, Name: "天山", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 2, Mu: 0, Shui: 2, Huo: 0, Tu: 0},
	127: {ID: 127, Name: "昆仑", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 0, Mu: 2, Shui: 0, Huo: 0, Tu: 2},
	128: {ID: 128, Name: "剑冢", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 2, Mu: 0, Shui: 0, Huo: 3, Tu: 0},
	129: {ID: 129, Name: "雷泽", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 3, Mu: 0, Shui: 2, Huo: 0, Tu: 0},
	130: {ID: 130, Name: "断魂窟", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 0, Mu: 0, Shui: 0, Huo: 3, Tu: 2},
	131: {ID: 131, Name: "囚灵塔", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 2, Mu: 2, Shui: 2, Huo: 2, Tu: 2},
	141: {ID: 141, Name: "封天陵", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 0, Mu: 3, Shui: 0, Huo: 0, Tu: 3},
	142: {ID: 142, Name: "云梦泽", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 0, Mu: 3, Shui: 3, Huo: 0, Tu: 0},
	143: {ID: 143, Name: "无神殿", TownType: 3, RoomNum: 3, RoomLimit: 15, Jin: 3, Mu: 0, Shui: 0, Huo: 3, Tu: 0},
}

// LookupThreeWorldTown 按 town_id 查询静态五行属性表。
func LookupThreeWorldTown(townID int32) (ThreeWorldTownMeta, bool) {
	m, ok := threeWorldTownCatalog[townID]
	return m, ok
}

// ThreeWorldTownName 返回城镇中文名（未知 ID 回退为 "城镇#<id>"）。
func ThreeWorldTownName(townID int32) string {
	if m, ok := threeWorldTownCatalog[townID]; ok && m.Name != "" {
		return m.Name
	}
	if townID <= 0 {
		return "未设置"
	}
	return fmt.Sprintf("城镇#%d", townID)
}

// AllThreeWorldTowns 返回按 town_id 升序排列的全部 28 座人界修炼城镇元数据拷贝。
func AllThreeWorldTowns() []ThreeWorldTownMeta {
	out := make([]ThreeWorldTownMeta, 0, len(threeWorldTownCatalog))
	for _, m := range threeWorldTownCatalog {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ExtractCurrentThreeWorldPriorities 从 531/27 面板回包提取服务端当前已保存的 1/2/3 优先级城镇 ID。
func ExtractCurrentThreeWorldPriorities(towns []ThreeWorldAutoTown) [3]int32 {
	var out [3]int32
	for _, t := range towns {
		if t.Seq >= 1 && t.Seq <= 3 && t.TownID > 0 {
			out[t.Seq-1] = t.TownID
		}
	}
	return out
}

// sortThreeWorldAutoTowns 对候选城镇按「已解锁优先 → 五行总数和降序 → 偏向元素降序 → 房位容量降序 → town_id 升序」排序。
func sortThreeWorldAutoTowns(towns []ThreeWorldAutoTown, preferElem string) []ThreeWorldAutoTown {
	elem := NormalizeThreeWorldElement(preferElem)
	cp := make([]ThreeWorldAutoTown, len(towns))
	copy(cp, towns)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].IsUnlock != cp[j].IsUnlock {
			return cp[i].IsUnlock
		}
		mi, _ := LookupThreeWorldTown(cp[i].TownID)
		mj, _ := LookupThreeWorldTown(cp[j].TownID)
		if mi.ElementSum() != mj.ElementSum() {
			return mi.ElementSum() > mj.ElementSum()
		}
		if elem != "" {
			if yi, yj := mi.ElementYield(elem), mj.ElementYield(elem); yi != yj {
				return yi > yj
			}
		}
		if mi.Capacity() != mj.Capacity() {
			return mi.Capacity() > mj.Capacity()
		}
		return cp[i].TownID < cp[j].TownID
	})
	return cp
}

// ComputeBestThreeWorldPriorities 根据 531/27 本季刷出城镇列表与解锁态，计算最优自动修炼 3 档优先级：
//   - 已解锁城镇始终优先于未解锁城镇；
//   - 同解锁态下严格按五行总数和 (金+木+水+火+土) 降序排列；
//   - 五行总数和相同时按可选 preferElem 产出降序 → 总房位容量 (room_num × room_limit) 降序 → town_id 升序；
//   - 若当前已解锁不足 3 座，自动用五行总和最高的未解锁城镇补齐第 2/3 槽，待后续解锁后自动重排上位。
func ComputeBestThreeWorldPriorities(towns []ThreeWorldAutoTown, preferElem string) []int32 {
	ranked := sortThreeWorldAutoTowns(towns, preferElem)
	out := make([]int32, 0, 3)
	seen := make(map[int32]struct{}, 3)
	for _, t := range ranked {
		if t.TownID <= 0 {
			continue
		}
		if _, dup := seen[t.TownID]; dup {
			continue
		}
		seen[t.TownID] = struct{}{}
		out = append(out, t.TownID)
		if len(out) >= 3 {
			break
		}
	}
	return out
}

// OrderedUnlockedThreeWorldTowns 返回所有当前已解锁城镇，按最优五行总和顺序排列（用于 3 档全满时的顺延兜底）。
func OrderedUnlockedThreeWorldTowns(towns []ThreeWorldAutoTown, preferElem string) []int32 {
	ranked := sortThreeWorldAutoTowns(towns, preferElem)
	out := make([]int32, 0, len(ranked))
	seen := make(map[int32]struct{}, len(ranked))
	for _, t := range ranked {
		if !t.IsUnlock || t.TownID <= 0 {
			continue
		}
		if _, dup := seen[t.TownID]; dup {
			continue
		}
		seen[t.TownID] = struct{}{}
		out = append(out, t.TownID)
	}
	return out
}
