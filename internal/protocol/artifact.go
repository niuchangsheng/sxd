package protocol

import "fmt"

// 角色神器 (Mod 380, Act 0: Mod_Artifact_Base.get_artifact_info) 100% 只读查询协议。
// 严格对齐 Main.swf ArtifactData + MainRoleArtifactTypeData。
const (
	ActionIDArtifactGetInfo uint32 = 0x017C0000 // 380/0
)

// ArtifactSkillEntry 表示 380/0 主角神器绝技条目 [job_id, skill_id, next_skill_id, is_active, is_use]。
type ArtifactSkillEntry struct {
	JobID       int32
	SkillID     int32
	NextSkillID int32
	IsActive    int8
	IsUse       int8
}

// ArtifactSupernaturalEntry 表示 380/0 伙伴神器神通条目。
type ArtifactSupernaturalEntry struct {
	SupernaturalTypeID int32
	SupernaturalID     int32
	NextSupernaturalID int32
	IsActive           int8
	IsUse              int8
	UsePlayerRoleID    int32
	UseRoleID          int32
}

// ArtifactRoleEntry 表示 380/0 player_role_list 中单个角色条目。
type ArtifactRoleEntry struct {
	PlayerRoleID     int32
	RoleID           int32
	Level            int32
	SuitEquipID      int32
	IsDeploy         int8
	SkillLevel       int32
	SkillList        []ArtifactSkillEntry
	SupernaturalList []ArtifactSupernaturalEntry
}

// ArtifactItemEntry 表示 380/0 artifact_list 中单件神器实例。
type ArtifactItemEntry struct {
	PlayerArtifactID int32
	ArtifactID       int32
	Level            int32 // 品阶 1..5 (一品..五品)
	PlayerRoleID     int32 // >0 表示装备在该角色上
	Num              int32
	ItemID           int32
}

// ArtifactInfoResponse 表示 380/0 (get_artifact_info) 回包。
type ArtifactInfoResponse struct {
	TotalPoint      int32
	LeftPoint       int32
	ZiQiNum         int32
	StateNum        int32
	Roles           []ArtifactRoleEntry
	Artifacts       []ArtifactItemEntry
	CompleteXingXiu int32
}

// BuildArtifactGetInfoPacket 构造 380/0 只读查询包。
func BuildArtifactGetInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDArtifactGetInfo, nil)
}

// ParseArtifactGetInfoResponse 解析 380/0 回包。
func ParseArtifactGetInfoResponse(payload []byte) (*ArtifactInfoResponse, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &ArtifactInfoResponse{}
	var err error
	if res.TotalPoint, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.LeftPoint, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.ZiQiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.StateNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}

	roleCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.Roles = make([]ArtifactRoleEntry, 0, roleCnt)
	for i := 0; i < int(roleCnt); i++ {
		var re ArtifactRoleEntry
		if re.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if re.RoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if re.Level, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if re.SuitEquipID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if re.IsDeploy, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if re.SkillLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		skCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		re.SkillList = make([]ArtifactSkillEntry, 0, skCnt)
		for j := 0; j < int(skCnt); j++ {
			var sk ArtifactSkillEntry
			if sk.JobID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sk.SkillID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sk.NextSkillID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sk.IsActive, err = r.ReadInt8(); err != nil {
				return nil, err
			}
			if sk.IsUse, err = r.ReadInt8(); err != nil {
				return nil, err
			}
			re.SkillList = append(re.SkillList, sk)
		}
		snCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		re.SupernaturalList = make([]ArtifactSupernaturalEntry, 0, snCnt)
		for j := 0; j < int(snCnt); j++ {
			var sn ArtifactSupernaturalEntry
			if sn.SupernaturalTypeID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sn.SupernaturalID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sn.NextSupernaturalID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sn.IsActive, err = r.ReadInt8(); err != nil {
				return nil, err
			}
			if sn.IsUse, err = r.ReadInt8(); err != nil {
				return nil, err
			}
			if sn.UsePlayerRoleID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if sn.UseRoleID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			re.SupernaturalList = append(re.SupernaturalList, sn)
		}
		res.Roles = append(res.Roles, re)
	}

	artCnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.Artifacts = make([]ArtifactItemEntry, 0, artCnt)
	for i := 0; i < int(artCnt); i++ {
		var a ArtifactItemEntry
		if a.PlayerArtifactID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if a.ArtifactID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if a.Level, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if a.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if a.Num, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if a.ItemID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.Artifacts = append(res.Artifacts, a)
	}

	// 跳过 9 个消耗配置字段 + 读取 complete_xingxiu
	if err := skipInt32s(r, 9); err != nil {
		return nil, err
	}
	if res.CompleteXingXiu, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return res, nil
}

// ArtifactGradeName 返回神器品阶名称（一品..五品）。
func ArtifactGradeName(level int32) string {
	switch level {
	case 1:
		return "一品"
	case 2:
		return "二品"
	case 3:
		return "三品"
	case 4:
		return "四品"
	case 5:
		return "五品"
	default:
		if level <= 0 {
			return "未激活"
		}
		return fmt.Sprintf("%d品", level)
	}
}

// 对齐 Main.swf ArtifactData.propertyTime10 与 propertyMRS。
var artifactPropTime10 = map[int32]bool{
	8: true, 9: true, 10: true, 11: true,
	13: true, 14: true, 15: true, 16: true,
	30: true, 31: true, 33: true, 34: true,
}

var artifactPropMRS = map[int32]bool{
	30: true, 31: true, 33: true, 34: true,
}

func formatArtifactAttrValue(attrID, val int32, forcePct bool, isAttr3 bool) string {
	if attrID <= 0 || val <= 0 {
		return ""
	}
	name := WarAttrNamesByID[attrID]
	if name == "" {
		name = fmt.Sprintf("属性#%d", attrID)
	}
	if forcePct {
		return fmt.Sprintf("%s +%d%%", name, val)
	}
	displayVal := val
	if artifactPropTime10[attrID] {
		displayVal = val * 10
	}
	if isAttr3 && !artifactPropMRS[attrID] {
		return fmt.Sprintf("%s +%d%%", name, displayVal)
	}
	return fmt.Sprintf("%s +%d", name, displayVal)
}

// FormatArtifactActiveAttrs 按神器 ID 与品阶输出当前生效的属性列表（对齐 ArtifactData.addProperty）。
func FormatArtifactActiveAttrs(artifactID, level int32) []string {
	meta, ok := ArtifactLevelsByKey[[2]int32{artifactID, level}]
	if !ok {
		return nil
	}
	var out []string
	if s := formatArtifactAttrValue(meta.Attr1, meta.Value1, false, false); s != "" {
		out = append(out, s)
	}
	if s := formatArtifactAttrValue(meta.Attr2, meta.Value2, false, false); s != "" {
		out = append(out, s)
	}
	if level >= 3 {
		if s := formatArtifactAttrValue(meta.Attr3, meta.Value3, false, true); s != "" {
			out = append(out, s)
		}
	}
	if level >= 5 {
		if s := formatArtifactAttrValue(meta.TotalAttr1, meta.TotalValue1, true, false); s != "" {
			out = append(out, s)
		}
		if s := formatArtifactAttrValue(meta.TotalAttr2, meta.TotalValue2, true, false); s != "" {
			out = append(out, s)
		}
	}
	return out
}
