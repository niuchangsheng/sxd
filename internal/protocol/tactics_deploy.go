package protocol

// 兵法阵型详情 (Mod_Tactics_Base, Module 299 Action 11 -> 0x012B000B get_tactics_deploy_info)。

const (
	ActionIDTacticsDeployInfo uint32 = 0x012B000B // 299/11

	TacticsFlagYes uint8 = 15 // Mod_Tactics_Base.YES (用于 is_lock: 15 表示锁定)
	TacticsFlagNo  uint8 = 16 // Mod_Tactics_Base.NO  (用于 is_lock: 16 表示已解锁)
)

type TacticsAdditionEntry struct {
	ID       int32
	Seq      int32 // 1~5 -> 一手~五手
	AddPoint int32
}

type TacticsDeployEntry struct {
	DeployID     int16
	IsLocked     bool
	EyeSeq       int8 // 1~5 -> 一手~五手, 0=未设置
	PointNum     int32
	AdditionList []TacticsAdditionEntry
	SkillID      int32
	Grade        int32 // >0 表示进阶(天)
}

type TacticsAssistDeployEntry struct {
	DeployID int32
	GridID   int32 // 1=辅阵一, 2=辅阵二
	IsLocked bool
	EyeSeq   int8 // 1~5 -> 一手~五手, 0=未设置
	Grade    int32
}

type TacticsDeployInfo struct {
	CurDeployID      int16
	Deploys          []TacticsDeployEntry
	AllAttAddPercent int32
	Assists          []TacticsAssistDeployEntry
}

// BuildTacticsDeployInfoPacket 构造 299/11 兵法阵型详情查询封包（只读）。
func BuildTacticsDeployInfoPacket() *Packet {
	return NewPacketWithAutoPrevAct(ActionIDTacticsDeployInfo, nil)
}

// ParseTacticsDeployInfoResponse 解析 299/11 兵法阵型详情回包。
func ParseTacticsDeployInfoResponse(payload []byte) (*TacticsDeployInfo, error) {
	r := NewReader(DecompressPayloadIfNeeded(payload))
	info := &TacticsDeployInfo{}
	var err error
	if info.CurDeployID, err = r.ReadInt16(); err != nil {
		return nil, err
	}
	dc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info.Deploys = make([]TacticsDeployEntry, 0, int(dc))
	for i := 0; i < int(dc); i++ {
		var d TacticsDeployEntry
		if d.DeployID, err = r.ReadInt16(); err != nil {
			return nil, err
		}
		isLock, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		d.IsLocked = isLock == TacticsFlagYes
		eyeSeq, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		d.EyeSeq = int8(eyeSeq)
		if d.PointNum, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		ac, err := r.ReadUint16()
		if err != nil {
			return nil, err
		}
		d.AdditionList = make([]TacticsAdditionEntry, 0, int(ac))
		for j := 0; j < int(ac); j++ {
			var a TacticsAdditionEntry
			if a.ID, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if a.Seq, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			if a.AddPoint, err = r.ReadInt32(); err != nil {
				return nil, err
			}
			d.AdditionList = append(d.AdditionList, a)
		}
		if d.SkillID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if d.Grade, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		info.Deploys = append(info.Deploys, d)
	}
	if info.AllAttAddPercent, err = r.ReadInt32(); err != nil {
		return nil, err
	}
	asc, err := r.ReadUint16()
	if err != nil {
		return nil, err
	}
	info.Assists = make([]TacticsAssistDeployEntry, 0, int(asc))
	for i := 0; i < int(asc); i++ {
		var as TacticsAssistDeployEntry
		if as.DeployID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		if as.GridID, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		isLock, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		as.IsLocked = isLock == TacticsFlagYes
		eyeSeq, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		as.EyeSeq = int8(eyeSeq)
		if as.Grade, err = r.ReadInt32(); err != nil {
			return nil, err
		}
		info.Assists = append(info.Assists, as)
	}
	return info, nil
}
