package protocol

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// 角色列表与新版详细属性协议 (Mod_Role_Base, Module 5)。
//
// 依据 2026 官方 Main.swf (Mod_Role_Base / RoleMsgData / RoleDetailInfoNewView / Tool2DataRole):
//   - 5/2  (0x00050002) get_role_list:              request=[Int player_id]
//     response=[Int main_player_role_id, Int eq_id, Int player_id, Int sport_ranking, Int listener_count,
//     Int flower_count, Int fame, String faction_name, String max_nickname, Int max_flower_count,
//     Byte pet_lv, Byte pet_stage, Byte sigil_id, Short become_immortal_lv, Short link_soul_count,
//     Array role_list (每项 55 字段)]
//   - 5/14 (0x0005000E) get_all_role_list:          request=[]
//     response=[[Int player_role_id, Int role_id]]
//   - 5/20 (0x00050014) get_role_war_attribute_new: request=[String server_name, Int player_role_id]
//     response=[Int role_id, Int role_job_id, Int role_level, Int stunt_id, Int artifact_level, UByte is_pass,
//     [Short wear_on_supernatural_id], UByte furnace_partner_type, Int suit_equip_id, Int head_portrait_id,
//     [[Int attr_id, Long total_val, Long base_val]]]
//
// 所有请求均走主服连接 (SOCKETCOMMON = 0)，只读查询，严守 0 元宝红线。
const (
	ActionIDRoleGetRoleList    uint32 = 0x00050002 // Mod 5, Act 2
	ActionIDRoleGetAllRoleList uint32 = 0x0005000E // Mod 5, Act 14
	ActionIDRoleGetWarAttrNew  uint32 = 0x00050014 // Mod 5, Act 20
)

// Mod_Role_Base 角色布阵与布尔标记常量。
const (
	RoleDeployActive  uint8 = 0 // Mod_Role_Base.DEPLOY
	RoleDeployIdle    uint8 = 1 // Mod_Role_Base.NODEPLOY
	RoleDeployReplace uint8 = 2 // Mod_Role_Base.REPLACE
	RoleFlagYes       uint8 = 3 // Mod_Role_Base.YES
	RoleFlagNo        uint8 = 4 // Mod_Role_Base.NO
)

// roleListEntryTailFixedBytes 为 Mod 5/2 单个角色条目第 21..50 号定长字段总字节数（经 Main.swf 核验 = 84B）。
const roleListEntryTailFixedBytes = 84

// RoleListEntry 表示 Mod 5/2 role_list 中的单个角色/伙伴摘要信息。
type RoleListEntry struct {
	Name                  string
	RoleID                int32
	PlayerRoleID          int32
	Exp                   int64
	ExpMax                int64
	Level                 int16
	JobID                 int8
	RoleStuntID           int16
	Health                int64
	MaxHealth             int64
	WuLi                  int32
	JueJi                 int32
	FaShu                 int32
	FatePower             int32
	IsDeploy              uint8
	HasExclArti           bool
	WearOnSuperNaturalIDs []int16
	GoldenDanID           int16
	SuitEquipID           int16
}

// RoleListResponse 表示 Mod 5/2 (get_role_list) 回包的完整结构。
type RoleListResponse struct {
	MainPlayerRoleID    int32
	EqID                int32
	PlayerID            int32
	SportRanking        int32
	ListenerCount       int32
	FlowerCount         int32
	Fame                int32
	FactionName         string
	MaxNickname         string
	MaxFlowerCount      int32
	PetAnimalLevel      int8
	PetAnimalStage      int8
	SigilID             int8
	BecomeImmortalLevel int16
	LinkSoulRoleCount   int16
	Roles               []RoleListEntry
}

// RoleAllListEntry 表示 Mod 5/14 (get_all_role_list) 回包中的单条角色索引。
type RoleAllListEntry struct {
	PlayerRoleID int32
	RoleID       int32
}

// RoleWarAttrEntry 表示 Mod 5/20 attr_list 中的单项战斗属性总值与基础值。
type RoleWarAttrEntry struct {
	AttrID   int32
	TotalVal int64
	BaseVal  int64
}

// RoleWarAttrNewResponse 表示 Mod 5/20 (get_role_war_attribute_new) 回包。
type RoleWarAttrNewResponse struct {
	RoleID                int32
	RoleJobID             int32
	RoleLevel             int32
	StuntID               int32
	ArtifactLevel         int32
	IsPass                bool
	WearOnSuperNaturalIDs []int16
	FurnacePartnerType    uint8
	SuitEquipID           int32
	HeadPortraitID        int32
	Attrs                 []RoleWarAttrEntry
}

// BuildGetRoleListPacket 构造 Mod 5/2 (get_role_list) 请求包。
func BuildGetRoleListPacket(playerID int32) *Packet {
	w := NewWriter()
	w.WriteInt32(playerID)
	return NewPacket(ActionIDRoleGetRoleList, w.Bytes())
}

// BuildGetAllRoleListPacket 构造 Mod 5/14 (get_all_role_list) 请求包。
func BuildGetAllRoleListPacket() *Packet {
	return NewPacket(ActionIDRoleGetAllRoleList, nil)
}

// BuildGetRoleWarAttrNewPacket 构造 Mod 5/20 (get_role_war_attribute_new) 请求包。
// 查询本服自己角色/伙伴时 serverName 传空字符串 ""。
func BuildGetRoleWarAttrNewPacket(serverName string, playerRoleID int32) *Packet {
	w := NewWriter()
	w.WriteString(serverName)
	w.WriteInt32(playerRoleID)
	return NewPacket(ActionIDRoleGetWarAttrNew, w.Bytes())
}

func skipInt32Array(r *Reader) error {
	n, err := r.ReadUint16()
	if err != nil {
		return err
	}
	for i := 0; i < int(n); i++ {
		if _, err := r.ReadInt32(); err != nil {
			return err
		}
	}
	return nil
}

// ParseRoleListResponse 解析 Mod 5/2 (get_role_list) 回包。
func ParseRoleListResponse(payload []byte) (*RoleListResponse, error) {
	r := NewReader(payload)
	res := &RoleListResponse{}
	var err error

	if res.MainPlayerRoleID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read main_player_role_id: %w", err)
	}
	if res.EqID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read eq_id: %w", err)
	}
	if res.PlayerID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read player_id: %w", err)
	}
	if res.SportRanking, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read sport_ranking: %w", err)
	}
	if res.ListenerCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read listener_count: %w", err)
	}
	if res.FlowerCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read flower_count: %w", err)
	}
	if res.Fame, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read fame: %w", err)
	}
	if res.FactionName, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("role_list: read faction_name: %w", err)
	}
	if res.MaxNickname, err = r.ReadString(); err != nil {
		return nil, fmt.Errorf("role_list: read max_nickname: %w", err)
	}
	if res.MaxFlowerCount, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("role_list: read max_flower_count: %w", err)
	}
	if res.PetAnimalLevel, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("role_list: read pet_lv: %w", err)
	}
	if res.PetAnimalStage, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("role_list: read pet_stage: %w", err)
	}
	if res.SigilID, err = r.ReadInt8(); err != nil {
		return nil, fmt.Errorf("role_list: read sigil_id: %w", err)
	}
	if res.BecomeImmortalLevel, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("role_list: read become_immortal_level: %w", err)
	}
	if res.LinkSoulRoleCount, err = r.ReadInt16(); err != nil {
		return nil, fmt.Errorf("role_list: read link_soul_role_count: %w", err)
	}

	roleCount, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("role_list: read role_list len: %w", err)
	}
	res.Roles = make([]RoleListEntry, 0, roleCount)
	for i := 0; i < int(roleCount); i++ {
		var entry RoleListEntry
		if entry.Name, err = r.ReadString(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read name: %w", i, err)
		}
		if entry.RoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read role_id: %w", i, err)
		}
		if entry.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read player_role_id: %w", i, err)
		}
		if entry.Exp, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read exp: %w", i, err)
		}
		if entry.ExpMax, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read exp_max: %w", i, err)
		}
		if entry.Level, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read level: %w", i, err)
		}
		if entry.JobID, err = r.ReadInt8(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read job_id: %w", i, err)
		}
		if entry.RoleStuntID, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read role_stunt_id: %w", i, err)
		}
		if entry.Health, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read health: %w", i, err)
		}
		if entry.MaxHealth, err = r.ReadInt64(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read max_health: %w", i, err)
		}
		if entry.WuLi, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read wuli: %w", i, err)
		}
		if entry.JueJi, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read jueji: %w", i, err)
		}
		if entry.FaShu, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read fashu: %w", i, err)
		}
		if entry.FatePower, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read fate_power: %w", i, err)
		}
		if entry.IsDeploy, err = r.ReadUint8(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read is_deploy: %w", i, err)
		}
		if err = skipInt32Array(r); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip to_trans_list: %w", i, err)
		}
		if err = skipInt32Array(r); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip be_trans_list: %w", i, err)
		}
		hasExcl, err := r.ReadUint8()
		if err != nil {
			return nil, fmt.Errorf("role_list[%d]: read has_excl_arti: %w", i, err)
		}
		entry.HasExclArti = hasExcl == RoleFlagYes

		snCount, err := r.ReadUint16()
		if err != nil {
			return nil, fmt.Errorf("role_list[%d]: read wear_on_supernatural_list len: %w", i, err)
		}
		entry.WearOnSuperNaturalIDs = make([]int16, 0, snCount)
		for j := 0; j < int(snCount); j++ {
			snID, err := r.ReadInt16()
			if err != nil {
				return nil, fmt.Errorf("role_list[%d]: read supernatural[%d]: %w", i, j, err)
			}
			entry.WearOnSuperNaturalIDs = append(entry.WearOnSuperNaturalIDs, snID)
		}

		if entry.GoldenDanID, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read golden_dan_id: %w", i, err)
		}
		if entry.SuitEquipID, err = r.ReadInt16(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: read suit_equip_id: %w", i, err)
		}
		// 跳过字段 21..50（84 字节定长），再跳过字段 51/52 两个 Int32 数组与 53/54 两个 Int32
		if _, err = r.ReadBytes(roleListEntryTailFixedBytes); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip fixed tail: %w", i, err)
		}
		if err = skipInt32Array(r); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip tail array 1: %w", i, err)
		}
		if err = skipInt32Array(r); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip tail array 2: %w", i, err)
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip tail int 1: %w", i, err)
		}
		if _, err = r.ReadInt32(); err != nil {
			return nil, fmt.Errorf("role_list[%d]: skip tail int 2: %w", i, err)
		}
		res.Roles = append(res.Roles, entry)
	}
	return res, nil
}

// ParseAllRoleListResponse 解析 Mod 5/14 (get_all_role_list) 回包。
func ParseAllRoleListResponse(payload []byte) ([]RoleAllListEntry, error) {
	r := NewReader(payload)
	n, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("all_role_list: read len: %w", err)
	}
	out := make([]RoleAllListEntry, 0, n)
	for i := 0; i < int(n); i++ {
		prid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("all_role_list[%d]: read player_role_id: %w", i, err)
		}
		rid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("all_role_list[%d]: read role_id: %w", i, err)
		}
		out = append(out, RoleAllListEntry{PlayerRoleID: prid, RoleID: rid})
	}
	return out, nil
}

// ParseRoleWarAttrNewResponse 解析 Mod 5/20 (get_role_war_attribute_new) 回包。
func ParseRoleWarAttrNewResponse(payload []byte) (*RoleWarAttrNewResponse, error) {
	r := NewReader(payload)
	res := &RoleWarAttrNewResponse{}
	var err error

	if res.RoleID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read role_id: %w", err)
	}
	if res.RoleJobID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read role_job_id: %w", err)
	}
	if res.RoleLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read role_level: %w", err)
	}
	if res.StuntID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read stunt_id: %w", err)
	}
	if res.ArtifactLevel, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read artifact_level: %w", err)
	}
	isPass, err := r.ReadUint8()
	if err != nil {
		return nil, fmt.Errorf("war_attr_new: read is_pass: %w", err)
	}
	res.IsPass = isPass == RoleFlagYes

	snLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("war_attr_new: read supernatural len: %w", err)
	}
	res.WearOnSuperNaturalIDs = make([]int16, 0, snLen)
	for i := 0; i < int(snLen); i++ {
		snID, err := r.ReadInt16()
		if err != nil {
			return nil, fmt.Errorf("war_attr_new: read supernatural[%d]: %w", i, err)
		}
		res.WearOnSuperNaturalIDs = append(res.WearOnSuperNaturalIDs, snID)
	}

	if res.FurnacePartnerType, err = r.ReadUint8(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read furnace_partner_type: %w", err)
	}
	if res.SuitEquipID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read suit_equip_id: %w", err)
	}
	if res.HeadPortraitID, err = r.ReadInt32(); err != nil {
		return nil, fmt.Errorf("war_attr_new: read head_portrait_id: %w", err)
	}

	attrLen, err := r.ReadUint16()
	if err != nil {
		return nil, fmt.Errorf("war_attr_new: read attr_list len: %w", err)
	}
	res.Attrs = make([]RoleWarAttrEntry, 0, attrLen)
	for i := 0; i < int(attrLen); i++ {
		aid, err := r.ReadInt32()
		if err != nil {
			return nil, fmt.Errorf("war_attr_new: read attr[%d].attr_id: %w", i, err)
		}
		totalVal, err := r.ReadInt64()
		if err != nil {
			return nil, fmt.Errorf("war_attr_new: read attr[%d].total_val: %w", i, err)
		}
		baseVal, err := r.ReadInt64()
		if err != nil {
			return nil, fmt.Errorf("war_attr_new: read attr[%d].base_val: %w", i, err)
		}
		res.Attrs = append(res.Attrs, RoleWarAttrEntry{
			AttrID:   aid,
			TotalVal: totalVal,
			BaseVal:  baseVal,
		})
	}
	return res, nil
}

// FormatWarAttrValue 按照官方 Tool2DataRole.handleWarAttrValue 格式化战斗属性数值：
//   - AddType == 2（万分比属性）：raw / 10000 * 100 并保留最多 2 位小数 + "%"（如 2500 -> "25%", 125 -> "1.25%"）
//   - SpecialDiv10（命中/暴击/闪避/挡格/破击/韧性/必杀/守护/破防/抵御 12 项）：Math.round(raw / 10)
//   - 其余整型属性：直接输出整数
func FormatWarAttrValue(attrID int32, raw int64) string {
	def, ok := WarAttrCatalog[attrID]
	if ok && def.AddType == 2 {
		pct := float64(raw) / 100.0
		s := fmt.Sprintf("%.2f", pct)
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
		if s == "" || s == "-0" {
			s = "0"
		}
		return s + "%"
	}
	if ok && def.SpecialDiv10 {
		rounded := int64(math.Round(float64(raw) / 10.0))
		return strconv.FormatInt(rounded, 10)
	}
	return strconv.FormatInt(raw, 10)
}

// FormatWarAttrDelta 格式化加成差值（extra = total - base），正数带 "+" 前缀，0 返回 "0"。
func FormatWarAttrDelta(attrID int32, raw int64) string {
	txt := FormatWarAttrValue(attrID, raw)
	if raw > 0 && !strings.HasPrefix(txt, "+") && txt != "0" && txt != "0%" {
		return "+" + txt
	}
	return txt
}

// LookupRoleJobName 按职业 ID 获取官方职业名称。
func LookupRoleJobName(jobID int32) string {
	if name, ok := RoleJobNames[jobID]; ok && name != "" {
		return name
	}
	return fmt.Sprintf("职业#%d", jobID)
}

// LookupImmortalRealmName 按成仙重数获取官方仙阶称谓（0 表示未成仙）。
func LookupImmortalRealmName(level int16) string {
	if level <= 0 {
		return ""
	}
	if name, ok := ImmortalRealmNames[level]; ok && name != "" {
		return name
	}
	return fmt.Sprintf("仙阶%d重", level)
}
