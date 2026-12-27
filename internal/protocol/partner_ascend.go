package protocol

import "fmt"

// 伙伴飞升（成仙/成神/成圣/天罡/法相）100% 只读查询协议。
// 严格对齐 Main.swf:
//   - 103/0  Mod_FurnacePartner_Base.get_furnace_partner_info
//   - 103/8  Mod_FurnacePartner_Base.get_player_role_sage_info
//   - 403/0  Mod_FaXiang_Base.get_fa_xiang_info
const (
	ActionIDFurnacePartnerInfo uint32 = 0x00670000 // 103/0
	ActionIDPartnerSageInfo    uint32 = 0x00670008 // 103/8
	ActionIDPartnerFaXiangInfo uint32 = 0x01930000 // 403/0

	// Mod_FurnacePartner_Base.YES = 3, NO = 4
	FurnacePartnerFlagYes uint8 = 3
	FurnacePartnerFlagNo  uint8 = 4

	// Mod_FaXiang_Base.NONE = 0, FO = 1, MO = 2
	PartnerFaXiangStatusNone uint8 = 0
	PartnerFaXiangStatusFo   uint8 = 1
	PartnerFaXiangStatusMo   uint8 = 2

	MaxPartnerEarchGoblinLevel int8  = 30
	MaxPartnerToGodLevel       int8  = 30
	MaxPartnerTianGangLevel    int16 = 160
)

// FurnacePartnerEntry 表示 103/0 (get_furnace_partner_info) 单名伙伴飞升状态。
type FurnacePartnerEntry struct {
	PlayerRoleID         int32
	RoleID               int16
	IsDeploy             uint8
	EarchGoblinLevel     int8  // 成仙进度 (0..30)
	IsAwardChallengeGame uint8
	TianGangLevel        int16 // 天罡等级 (0..160, 每10级1阶)
	TransToExclArtiID    int8
	FromTransExclArtiID  int8
	IsOpenTianGang       uint8 // 3=YES, 4=NO
	CurRoleStuntID       int16
	PlayerRoleLevel      int16
	IsGetTianGangGift    uint8
	IsCanToGod           uint8 // 3=YES, 4=NO
	ToGodLevel           int8  // 成神进度 (0..30 或 31..60)
	IsCanToSage          uint8 // 3=YES, 4=NO
	SuitEquipID          int16
}

// BuildFurnacePartnerInfoPacket 构造 103/0 只读查询包。
func BuildFurnacePartnerInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDFurnacePartnerInfo, nil)
}

// ParseFurnacePartnerInfoResponse 解析 103/0 回包:
// [[Int,Short,UByte,Byte,UByte,Short,Byte,Byte,UByte,Short,Short,UByte,UByte,Byte,UByte,Short]]
func ParseFurnacePartnerInfoResponse(payload []byte) ([]FurnacePartnerEntry, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	out := make([]FurnacePartnerEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var e FurnacePartnerEntry
		if e.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.IsDeploy, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.EarchGoblinLevel, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsAwardChallengeGame, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.TianGangLevel, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.TransToExclArtiID, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.FromTransExclArtiID, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsOpenTianGang, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.CurRoleStuntID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.PlayerRoleLevel, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		if e.IsGetTianGangGift, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.IsCanToGod, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.ToGodLevel, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsCanToSage, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.SuitEquipID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// PartnerSagePosition 表示 103/8 中单个成圣部位进展。
type PartnerSagePosition struct {
	PositionID    int8
	Level         int8
	NextNeedStone int16
	NextNeedYuPai int16
}

// PartnerSageRoleEntry 表示 103/8 中单个伙伴的成圣信息。
type PartnerSageRoleEntry struct {
	RoleID       int16
	Positions    []PartnerSagePosition
	SkillIDs     []int16
	PlayerRoleID int32
}

// IsSaged 对齐 Main.swf RoleSageRoleInfo.isSaged(): 所有部位均已激活 (level > 0)。
func (e PartnerSageRoleEntry) IsSaged() bool {
	if len(e.Positions) == 0 {
		return false
	}
	for _, p := range e.Positions {
		if p.Level <= 0 {
			return false
		}
	}
	return true
}

// PartnerSageInfoResponse 表示 103/8 (get_player_role_sage_info) 回包。
type PartnerSageInfoResponse struct {
	Roles     []PartnerSageRoleEntry
	SageStone int32
}

// BuildPartnerSageInfoPacket 构造 103/8 只读查询包。
func BuildPartnerSageInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPartnerSageInfo, nil)
}

// ParsePartnerSageInfoResponse 解析 103/8 回包:
// [[Short role_id, [[Byte position_id, Byte level, Short next_need_stone, Short next_need_yu_pai]], [[Short skill_id]], Int player_role_id], Int sage_stone]
func ParsePartnerSageInfoResponse(payload []byte) (*PartnerSageInfoResponse, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res := &PartnerSageInfoResponse{
		Roles: make([]PartnerSageRoleEntry, 0, cnt),
	}
	for i := 0; i < int(cnt); i++ {
		var entry PartnerSageRoleEntry
		if entry.RoleID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		posCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		entry.Positions = make([]PartnerSagePosition, 0, posCnt)
		for j := 0; j < int(posCnt); j++ {
			var pos PartnerSagePosition
			if pos.PositionID, err = r.ReadInt8(); err != nil {
				return nil, err
			}
			if pos.Level, err = r.ReadInt8(); err != nil {
				return nil, err
			}
			if pos.NextNeedStone, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			if pos.NextNeedYuPai, err = r.ReadInt16(); err != nil {
				return nil, err
			}
			entry.Positions = append(entry.Positions, pos)
		}
		skCnt, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		entry.SkillIDs = make([]int16, 0, skCnt)
		for j := 0; j < int(skCnt); j++ {
			sid, err := r.ReadInt16()
			if err != nil {
				return nil, err
			}
			entry.SkillIDs = append(entry.SkillIDs, sid)
		}
		if entry.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.Roles = append(res.Roles, entry)
	}
	if res.SageStone, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return res, nil
}

// PartnerFaXiangRoleEntry 表示 403/0 (get_fa_xiang_info) 单名伙伴法相状态。
type PartnerFaXiangRoleEntry struct {
	PlayerRoleID    int32
	RoleID          int32
	PlayerRoleLevel int32
	SuitEquipID     int32
	IsDeploy        int8
	FoLightNum      int8  // 佛灯已点亮数量
	TaskFinishNum   int64 // 当前佛灯任务进度
	MoGasNum        int8  // 魔气已炼化数量
	IsBecomeFo      int8  // 1=已成佛
	IsBecomeMo      int8  // 1=已成魔
	CurStatus       uint8 // 0=无, 1=佛相, 2=魔相
	InitRoleID      int32
	IsLunHui        int8
	IsRuShi         int8
	IsTianQi        int8
	MinSanWei       int32
}

// PartnerFaXiangInfoResponse 表示 403/0 回包。
type PartnerFaXiangInfoResponse struct {
	ZiQiNum            int32
	PaiNum             int32
	SheLiZiNum         int32
	Roles              []PartnerFaXiangRoleEntry
	LunHuiShiNum       int32
	ZhuanShuSheLiZiNum int32
}

// BuildPartnerFaXiangInfoPacket 构造 403/0 只读查询包。
func BuildPartnerFaXiangInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDPartnerFaXiangInfo, nil)
}

// ParsePartnerFaXiangInfoResponse 解析 403/0 回包:
// [Int ziqi_num, Int pai_num, Int shelizi_num, [[Int,Int,Int,Int,Byte,Byte,Long,Byte,Byte,Byte,UByte,Int,Byte,Byte,Byte,Int]], Int lun_hui_shi_num, Int zhuan_shu_shelizi_num]
func ParsePartnerFaXiangInfoResponse(payload []byte) (*PartnerFaXiangInfoResponse, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	res := &PartnerFaXiangInfoResponse{}
	var err error
	if res.ZiQiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.PaiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.SheLiZiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	cnt, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	res.Roles = make([]PartnerFaXiangRoleEntry, 0, cnt)
	for i := 0; i < int(cnt); i++ {
		var e PartnerFaXiangRoleEntry
		if e.PlayerRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.RoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.PlayerRoleLevel, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.SuitEquipID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.IsDeploy, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.FoLightNum, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.TaskFinishNum, err = r.ReadInt64(); err != nil {
			return nil, err
		}
		if e.MoGasNum, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsBecomeFo, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsBecomeMo, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.CurStatus, err = r.ReadUint8(); err != nil {
			return nil, err
		}
		if e.InitRoleID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if e.IsLunHui, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsRuShi, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.IsTianQi, err = r.ReadInt8(); err != nil {
			return nil, err
		}
		if e.MinSanWei, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		res.Roles = append(res.Roles, e)
	}
	if res.LunHuiShiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	if res.ZhuanShuSheLiZiNum, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	return res, nil
}

// FormatTianGangLevel 将天罡等级 (1..160) 格式化为游戏内「X阶Y级」（对齐 FurnacePartnerData: ceil(lv/10)）。
func FormatTianGangLevel(lv int16) string {
	if lv <= 0 {
		return "未开启"
	}
	stage := (lv-1)/10 + 1
	sub := (lv-1)%10 + 1
	return fmt.Sprintf("%d阶%d级", stage, sub)
}

// FormatFaXiangStepAttr 格式化单条佛灯/魔气解锁属性。
func FormatFaXiangStepAttr(attrID, attrVal int32) string {
	name := FaXiangWarAttrName[attrID]
	if name == "" {
		name = fmt.Sprintf("属性#%d", attrID)
	}
	if FaXiangPercentAttrIDs[attrID] {
		return fmt.Sprintf("%s +%d%%", name, attrVal)
	}
	return fmt.Sprintf("%s +%d", name, attrVal)
}

// FormatFaXiangFormAttr 格式化成佛/成魔本体百分比属性加成。
func FormatFaXiangFormAttr(attrID, attrVal int32) string {
	if attrID <= 0 || attrVal <= 0 {
		return ""
	}
	name := FaXiangWarAttrName[attrID]
	if name == "" {
		name = fmt.Sprintf("属性#%d", attrID)
	}
	return fmt.Sprintf("%s +%d%%", name, attrVal)
}
