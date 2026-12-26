package app

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/protocol"
	"sxd-pie-ng/internal/web"
)

const cultivationCallTimeout = 2200 * time.Millisecond

func (c *RoleDetailController) callReadOnly(ctx context.Context, sess *client.RoleSession, pkt *protocol.Packet, expectAct uint32) (*protocol.Packet, bool) {
	if ctx.Err() != nil || sess == nil {
		return nil, false
	}
	qCtx, cancel := context.WithTimeout(ctx, cultivationCallTimeout)
	defer cancel()
	resp, err := sess.Call(qCtx, pkt, expectAct)
	if err != nil || resp == nil {
		return nil, false
	}
	return resp, true
}

func (c *RoleDetailController) itemName(id int32) (string, int) {
	if id <= 0 {
		return "", 0
	}
	if c.dictRepo != nil {
		if it, err := c.dictRepo.GetItem(int(id)); err == nil && it != nil && it.Name != "" {
			return it.Name, it.Quality
		}
	}
	return fmt.Sprintf("道具 #%d", id), 0
}

func (c *RoleDetailController) roleTypeName(roleID int32) string {
	if roleID <= 0 {
		return ""
	}
	if c.dictRepo != nil {
		if rt, err := c.dictRepo.GetRoleType(int(roleID)); err == nil && rt != nil && rt.Name != "" {
			return rt.Name
		}
	}
	return fmt.Sprintf("伙伴 #%d", roleID)
}

func (c *RoleDetailController) fateMeta(fateID int16) (string, int) {
	if c.dictRepo != nil {
		if lk, ok := c.dictRepo.(dictionary.CultivationLookup); ok {
			if m, err := lk.GetFateMeta(int(fateID)); err == nil && m != nil && m.Name != "" {
				return m.Name, m.Quality
			}
		}
	}
	return fmt.Sprintf("命格 #%d", fateID), 0
}

func (c *RoleDetailController) dragonBallMeta(id int16) (string, int) {
	if c.dictRepo != nil {
		if lk, ok := c.dictRepo.(dictionary.CultivationLookup); ok {
			if m, err := lk.GetDragonBallMeta(int(id)); err == nil && m != nil && m.Name != "" {
				return m.Name, m.Quality
			}
		}
	}
	return fmt.Sprintf("龙珠 #%d", id), 0
}

func (c *RoleDetailController) fiveElementMeta(id int32) (string, int, int) {
	if c.dictRepo != nil {
		if lk, ok := c.dictRepo.(dictionary.CultivationLookup); ok {
			if m, err := lk.GetFiveElementEquipMeta(int(id)); err == nil && m != nil && m.Name != "" {
				return m.Name, m.PropertyID, m.Quality
			}
		}
	}
	return fmt.Sprintf("五行之灵 #%d", id), 0, 0
}

func (c *RoleDetailController) soulName(id int32) string {
	if c.dictRepo != nil {
		if lk, ok := c.dictRepo.(dictionary.CultivationLookup); ok {
			if n, err := lk.GetSoulName(int(id)); err == nil && n != "" {
				return n
			}
		}
	}
	return fmt.Sprintf("灵件 #%d", id)
}

func notOpenCard(key, name, group, note string) web.CultivationModuleCard {
	return web.CultivationModuleCard{
		Key:     key,
		Name:    name,
		Group:   group,
		Status:  "not_open",
		Badge:   "未开放",
		Summary: "当前角色暂未开放或暂无数据",
		Note:    note,
	}
}

func formatCompactNumber(v int64) string {
	if v >= 100000000 {
		return fmt.Sprintf("%.2f亿", float64(v)/1e8)
	}
	if v >= 10000 {
		return fmt.Sprintf("%.1f万", float64(v)/1e4)
	}
	return fmt.Sprintf("%d", v)
}

func equipSlotName(gridID int32) string {
	switch gridID {
	case 201, 6:
		return "头盔"
	case 202, 1:
		return "武器"
	case 203, 2:
		return "魂器"
	case 204, 5:
		return "战甲"
	case 205, 3:
		return "护符"
	case 206, 4:
		return "战靴"
	default:
		return fmt.Sprintf("部位 %d", gridID)
	}
}

func warAttrName(attrID int32) string {
	if def, ok := protocol.WarAttrCatalog[attrID]; ok && def.Name != "" {
		return def.Name
	}
	return fmt.Sprintf("属性#%d", attrID)
}

// GetRoleCultivation 拉取单角色（主角或指定伙伴）全量养成状态快照（第一/二梯队 + 主角专属），支持 1 天本地缓存。
func (c *RoleDetailController) GetRoleCultivation(ctx context.Context, roleID string, requestedPlayerRoleID int32, forceRefresh bool) (*web.RoleCultivationSnapshot, error) {
	if !forceRefresh && c.cache != nil {
		if cached, ok := c.cache.GetCultivation(roleID, requestedPlayerRoleID); ok {
			return cached, nil
		}
	}
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}
	// 先确保有角色/伙伴摘要上下文（优先走 detail 缓存，避免重复刷 5/2 + 5/20）
	detailSnap, err := c.GetRoleDetail(ctx, roleID, requestedPlayerRoleID, false)
	if err != nil {
		return nil, err
	}
	ps := sess.GetPlayerState()
	targetPRID := detailSnap.SelectedPlayerRoleID
	targetGameRoleID := detailSnap.GameRoleID
	isMain := detailSnap.IsMainRole

	var modules []web.CultivationModuleCard

	// ═══════════════════════════════════════════════════════════════
	// 一、装备与器物 (equip · 100% 纯单角色): 常规装备、封灵、橙装、神兵与神器
	// ═══════════════════════════════════════════════════════════════
	modules = append(modules, c.collectEquipment(ctx, sess, targetPRID))
	modules = append(modules, c.collectSealSoul(ctx, sess, targetPRID))
	modules = append(modules, c.collectOrangeEquipment(ctx, sess, targetPRID))
	modules = append(modules, c.collectSantWeaponRoleOnly(ctx, sess, targetPRID, targetGameRoleID, detailSnap.ArtifactLevel, detailSnap.ArtifactStage))

	// ═══════════════════════════════════════════════════════════════
	// 二、内修与灵宝 (inner · 100% 纯单角色): 五行之灵、血脉、金丹、法宝/御宝、命格、渡劫、丹药
	// ═══════════════════════════════════════════════════════════════
	modules = append(modules, c.collectFiveElementsRoleOnly(ctx, sess, targetPRID))
	modules = append(modules, c.collectBloodlineRoleOnly(ctx, sess, targetPRID, targetGameRoleID))
	modules = append(modules, c.collectGoldenDanRoleOnly(ctx, sess, targetPRID, targetGameRoleID))
	modules = append(modules, c.collectMagicWeaponRoleOnly(ctx, sess, targetPRID))
	modules = append(modules, c.collectFateList(ctx, sess, targetPRID))
	modules = append(modules, c.collectDujie(ctx, sess, targetPRID))
	modules = append(modules, c.collectElixirRecord(ctx, sess, targetPRID))

	// ═══════════════════════════════════════════════════════════════
	// 三、进阶与元神 (advanced · 100% 纯单角色): 伙伴升阶/觉醒、觉醒元神
	// ═══════════════════════════════════════════════════════════════
	modules = append(modules, c.collectUpgradeAndAwake(ctx, sess, targetPRID, targetGameRoleID))
	modules = append(modules, c.collectAwakeSoulRoleOnly(ctx, sess, targetPRID))

	// ═══════════════════════════════════════════════════════════════
	// 四、主角专属 (main_exclusive): 仅选中主角时拉取并展示
	// ═══════════════════════════════════════════════════════════════
	if isMain {
		modules = append(modules, c.collectMainRoleSaint(ctx, sess))
		modules = append(modules, c.collectMainRoleFaXiang(ctx, sess))
		modules = append(modules, c.collectXiuZhenRealm(detailSnap))
		modules = append(modules, c.collectMainRoleRebirth(ctx, sess))
	}

	snap := &web.RoleCultivationSnapshot{
		RoleID:               roleID,
		CharacterName:        detailSnap.CharacterName,
		PlayerID:             ps.PlayerID,
		MainPlayerRoleID:     detailSnap.MainPlayerRoleID,
		SelectedPlayerRoleID: targetPRID,
		IsMainRole:           isMain,
		PartnerName:          detailSnap.PartnerName,
		GameRoleID:           targetGameRoleID,
		JobName:              detailSnap.JobName,
		Level:                detailSnap.Level,
		Partners:             detailSnap.Partners,
		Modules:              modules,
		SyncedAt:             time.Now().Format(time.RFC3339),
	}
	if c.cache != nil {
		c.cache.PutCultivation(roleID, requestedPlayerRoleID, snap)
	}
	return snap, nil
}

// GetRoleTeamSystems 拉取账号全队共享养成系统快照（龙珠/神龙、法宝、坐骑、奇术/阵法、兵法、功法、山海幻兽、灵结之渊）。
func (c *RoleDetailController) GetRoleTeamSystems(ctx context.Context, roleID string, forceRefresh bool) (*web.RoleTeamSystemsSnapshot, error) {
	if !forceRefresh && c.cache != nil {
		if cached, ok := c.cache.GetTeamSystems(roleID); ok {
			return cached, nil
		}
	}
	sess, err := c.lookupActiveSession(roleID)
	if err != nil {
		return nil, err
	}
	ps := sess.GetPlayerState()
	charName := ps.OriginNickName
	if charName == "" {
		charName = roleID
	}

	// 拉取伙伴名称表供穿戴分配总览使用（优先走 24h 缓存，0 额外开销）
	var partners []web.RolePartnerSummary
	if detailSnap, dErr := c.GetRoleDetail(ctx, roleID, 0, false); dErr == nil && detailSnap != nil {
		partners = detailSnap.Partners
	}
	mainPRID := ps.MainPlayerRoleID
	if mainPRID <= 0 {
		for _, p := range partners {
			if p.IsMain {
				mainPRID = p.PlayerRoleID
				break
			}
		}
	}

	modules := []web.CultivationModuleCard{
		// A. 全队共享养成 (team_shared): 账号级生效，不随切换伙伴改变
		c.collectDragonBallAndPet(ctx, sess, ps.PlayerID),
		c.collectResearchAndMagicArray(ctx, sess, ps.PlayerID),
		c.collectFiveElementsDiskTeam(ctx, sess),
		c.collectArmorRefineTeam(ctx, sess),
		c.collectTactics(ctx, sess),
		c.collectGongfa(ctx, sess),
		c.collectMounts(ctx, sess),
		c.collectEudemonsAndGems(ctx, sess),
		c.collectSpecialEffectTeam(ctx, sess),

		// B. 队伍穿戴分配 (team_assign): 横向查看全队谁佩戴了什么资源
		c.collectBloodlineTeamAssign(ctx, sess, partners),
		c.collectGoldenDanTeamAssign(ctx, sess, partners),
		c.collectMagicWeapon(ctx, sess, mainPRID, charName),
		c.collectSoulAbyss(ctx, sess),
		c.collectDestinySwordTeam(ctx, sess, mainPRID),
	}

	snap := &web.RoleTeamSystemsSnapshot{
		RoleID:        roleID,
		CharacterName: charName,
		PlayerID:      ps.PlayerID,
		Level:         int32(ps.Level),
		Modules:       modules,
		SyncedAt:      time.Now().Format(time.RFC3339),
	}
	if c.cache != nil {
		c.cache.PutTeamSystems(roleID, snap)
	}
	return snap, nil
}

// ── 单角色各子系统采集实现 ────────────────────────────────────────────────

func (c *RoleDetailController) collectEquipment(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleEquipListPacket(playerRoleID), protocol.ActionIDRoleEquipList)
	if !ok {
		return notOpenCard("equipment", "常规装备", "equip", "2/52 装备列表暂无回包")
	}
	equips, err := protocol.ParseRoleEquipListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("equipment", "常规装备", "equip", "装备数据解析失败")
	}

	sort.Slice(equips, func(i, j int) bool { return equips[i].GridID < equips[j].GridID })
	var items []web.CultivationItem
	maxUp, maxGoldID := int32(0), int32(0)
	maxJewel, minCuiMo, maxCuiMo := uint8(0), uint8(255), uint8(0)
	minGodEquip, maxGodEquip := uint8(255), uint8(0)
	cuiMoCount, godEquipCount := 0, 0
	maxGoldName := "未镀金"
	for _, eq := range equips {
		if eq.UpgradeLevel > maxUp {
			maxUp = eq.UpgradeLevel
		}
		if eq.GoldID > maxGoldID {
			maxGoldID = eq.GoldID
			maxGoldName, _ = c.itemName(eq.GoldID)
		}
		if eq.JewelLv > maxJewel {
			maxJewel = eq.JewelLv
		}
		if eq.JewelUpgradeLevel > 0 {
			cuiMoCount++
			if eq.JewelUpgradeLevel > maxCuiMo {
				maxCuiMo = eq.JewelUpgradeLevel
			}
			if eq.JewelUpgradeLevel < minCuiMo {
				minCuiMo = eq.JewelUpgradeLevel
			}
		}
		if eq.GodEquipLv > 0 {
			godEquipCount++
			if eq.GodEquipLv > maxGodEquip {
				maxGodEquip = eq.GodEquipLv
			}
			if eq.GodEquipLv < minGodEquip {
				minGodEquip = eq.GodEquipLv
			}
		}
		name, qual := c.itemName(eq.ItemID)
		var parts []string
		if eq.UpgradeLevel > 0 {
			parts = append(parts, fmt.Sprintf("强化 +%d", eq.UpgradeLevel))
		}
		if eq.GoldID > 0 {
			gName, _ := c.itemName(eq.GoldID)
			parts = append(parts, fmt.Sprintf("镀金: %s", gName))
		}
		if eq.JewelLv > 0 {
			parts = append(parts, fmt.Sprintf("附魔 %d级魔石", eq.JewelLv))
		}
		if eq.JewelUpgradeLevel > 0 {
			// 官方 mc_jewel_upgrade.swf 规则：生效淬魔阶段不超过当前装备的魔石等级。
			if eq.JewelLv > 0 && eq.JewelLv < eq.JewelUpgradeLevel {
				parts = append(parts, fmt.Sprintf("淬魔 %s(生效%s)",
					formatCuiMoStage(eq.JewelUpgradeLevel), formatCuiMoStage(eq.JewelLv)))
			} else {
				parts = append(parts, fmt.Sprintf("淬魔 %s", formatCuiMoStage(eq.JewelUpgradeLevel)))
			}
		} else if eq.JewelLv > 0 {
			parts = append(parts, "未淬魔")
		}
		if eq.GodEquipLv > 0 {
			if eq.GodEquipPercent > 0 {
				parts = append(parts, fmt.Sprintf("神装 %s(炼魂+%d%%)",
					formatGodEquipLevel(eq.GodEquipLv), eq.GodEquipPercent))
			} else {
				parts = append(parts, fmt.Sprintf("神装 %s", formatGodEquipLevel(eq.GodEquipLv)))
			}
		}
		if eq.ExtremeUpgradeLevel > 0 {
			parts = append(parts, fmt.Sprintf("极限 +%d", eq.ExtremeUpgradeLevel))
		}
		if eq.OpenLightFirstAttack > 0 {
			parts = append(parts, fmt.Sprintf("开光先攻 +%d", eq.OpenLightFirstAttack))
		}
		items = append(items, web.CultivationItem{
			Title:    name,
			Subtitle: equipSlotName(eq.GridID),
			Badge:    fmt.Sprintf("+%d", eq.UpgradeLevel),
			Detail:   strings.Join(parts, " · "),
			Quality:  qual,
		})
	}

	jewelMetric := "未附魔"
	if maxJewel > 0 {
		jewelMetric = fmt.Sprintf("最高 %d 级", maxJewel)
	}
	cuiMoMetric := "未淬魔"
	if maxCuiMo > 0 {
		if len(equips) > 0 && cuiMoCount == len(equips) {
			if minCuiMo == maxCuiMo {
				cuiMoMetric = formatCuiMoStage(maxCuiMo)
			} else {
				cuiMoMetric = fmt.Sprintf("%s~%s", formatCuiMoStage(minCuiMo), formatCuiMoStage(maxCuiMo))
			}
		} else {
			cuiMoMetric = fmt.Sprintf("最高 %s (%d/%d)", formatCuiMoStage(maxCuiMo), cuiMoCount, len(equips))
		}
	}
	godEquipMetric := "未激活"
	if maxGodEquip > 0 {
		if len(equips) > 0 && godEquipCount == len(equips) {
			if minGodEquip == maxGodEquip {
				godEquipMetric = formatGodEquipLevel(maxGodEquip)
			} else {
				godEquipMetric = fmt.Sprintf("%s~%s", formatGodEquipLevel(minGodEquip), formatGodEquipLevel(maxGodEquip))
			}
		} else {
			godEquipMetric = fmt.Sprintf("最高 %s (%d/%d)", formatGodEquipLevel(maxGodEquip), godEquipCount, len(equips))
		}
	}

	metrics := []web.CultivationMetric{
		{Label: "已穿戴", Value: fmt.Sprintf("%d/6 件", len(equips)), Tone: "ok"},
		{Label: "最高强化", Value: fmt.Sprintf("+%d", maxUp), Tone: "accent"},
		{Label: "最高镀金", Value: maxGoldName},
		{Label: "附魔魔石", Value: jewelMetric},
		{Label: "淬魔等级", Value: cuiMoMetric, Tone: "accent"},
		{Label: "神装等级", Value: godEquipMetric, Tone: "accent"},
	}
	return web.CultivationModuleCard{
		Key:     "equipment",
		Name:    "常规装备",
		Group:   "equip",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 件在身", len(equips)),
		Summary: fmt.Sprintf("已穿戴 %d 件装备 · 最高强化 +%d · 镀金 %s · 魔石 %s · 淬魔 %s · 神装 %s", len(equips), maxUp, maxGoldName, jewelMetric, cuiMoMetric, godEquipMetric),
		Metrics: metrics,
		Items:   items,
	}
}

// formatGodEquipLevel 按官方 ItemInfo::godEquipTip & super_upgrade2.swf SuperUpgrade.as
// 规则将原始神装等级换算为「X阶Y级」：tier = ceil(lv/10), sub = lv%10==0 ? 10 : lv%10。
// 例：1 -> "1阶1级"，10 -> "1阶10级"，11 -> "2阶1级"，60 -> "6阶10级"。
func formatGodEquipLevel(lv uint8) string {
	if lv == 0 {
		return "未激活"
	}
	tier := int(lv-1)/10 + 1
	sub := int(lv-1)%10 + 1
	return fmt.Sprintf("%d阶%d级", tier, sub)
}

var cuiMoStageNames = [...]string{
	"", "一阶", "二阶", "三阶", "四阶", "五阶", "六阶", "七阶", "八阶", "九阶", "十阶",
}

// formatCuiMoStage 按官方 super_upgrade2.swf SuperUpgrade.stageArr 格式化淬魔阶数。
func formatCuiMoStage(lv uint8) string {
	if lv == 0 {
		return "未淬魔"
	}
	if int(lv) < len(cuiMoStageNames) {
		return cuiMoStageNames[lv]
	}
	return fmt.Sprintf("%d阶", lv)
}

func formatSealSoulFloat(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	s = strings.TrimSuffix(s, ".0")
	return s
}

// formatSealSoulAttr 严格对齐 Main.swf SealSoulController.renderLocationList + SoulType.warValueChange。
func formatSealSoulAttr(attrID, rawVal int32, addition int16) string {
	warID := protocol.SealSoulAttrToWarAttr[attrID]
	meta, ok := protocol.SealSoulWarAttrMeta[warID]
	name := meta.Name
	if !ok || name == "" {
		if warID > 0 {
			name = warAttrName(warID)
		} else {
			name = fmt.Sprintf("属性 #%d", attrID)
		}
	}
	val := float64(rawVal) / 1000.0
	var baseStr, extraStr string
	switch meta.IsPercentage {
	case 1:
		baseInt := int(val * 10.0)
		baseStr = fmt.Sprintf("+%d", baseInt)
		if addition > 0 {
			extra := int(math.Ceil(float64(baseInt) * float64(addition) / 100.0))
			if extra > 0 {
				extraStr = fmt.Sprintf("+%d", extra)
			}
		}
	case 2:
		baseStr = fmt.Sprintf("+%s%%", formatSealSoulFloat(val))
		if addition > 0 {
			addBase := int(val * 10.0)
			extra := int(math.Ceil(float64(addBase) * float64(addition) / 100.0))
			if extra > 0 {
				extraStr = fmt.Sprintf("+%s%%", formatSealSoulFloat(float64(extra)/10.0))
			}
		}
	default:
		baseInt := int(val)
		baseStr = fmt.Sprintf("+%d", baseInt)
		if addition > 0 {
			extra := int(math.Ceil(float64(baseInt) * float64(addition) / 100.0))
			if extra > 0 {
				extraStr = fmt.Sprintf("+%d", extra)
			}
		}
	}
	if extraStr != "" {
		return fmt.Sprintf("%s %s (%s)", name, baseStr, extraStr)
	}
	return fmt.Sprintf("%s %s", name, baseStr)
}

func (c *RoleDetailController) collectSealSoul(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	sResp, sOK := c.callReadOnly(ctx, sess, protocol.BuildRoleSealSoulPacket(playerRoleID), protocol.ActionIDRoleSealSoulList)
	if !sOK {
		return notOpenCard("seal_soul", "封灵", "equip", "34/4 封灵面板未开放或无回包")
	}
	sInfo, err := protocol.ParseRoleSealSoulResponse(sResp.Payload)
	if err != nil || sInfo == nil {
		return notOpenCard("seal_soul", "封灵", "equip", "封灵数据解析失败")
	}
	if sInfo.PlayerItemID <= 0 && len(sInfo.Souls) == 0 {
		return notOpenCard("seal_soul", "封灵", "equip", "当前角色尚未镶嵌封灵灵件")
	}

	carrierName := "当前灵器"
	if sInfo.ItemID > 0 {
		carrierName, _ = c.itemName(sInfo.ItemID)
	}

	// 可选只读查询 34/30 共鸣强化/突破与灵石库存
	var resInfo *protocol.SealSoulResonanceInfo
	if sInfo.PlayerItemID > 0 {
		if rResp, rOK := c.callReadOnly(ctx, sess, protocol.BuildSealSoulResonanceInfoPacket(sInfo.PlayerItemID), protocol.ActionIDSealSoulResonanceInfo); rOK {
			if parsed, rErr := protocol.ParseSealSoulResonanceInfoResponse(rResp.Payload); rErr == nil {
				resInfo = parsed
			}
		}
	}

	souls := append([]protocol.SealSoulEntry(nil), sInfo.Souls...)
	sort.Slice(souls, func(i, j int) bool {
		if souls[i].PackLocation != souls[j].PackLocation {
			return souls[i].PackLocation < souls[j].PackLocation
		}
		return souls[i].SoulID < souls[j].SoulID
	})

	totalAttrLines := 0
	// 按官方 seal_soul.swf addBlessList：统计所有灵件上金色及以上 (QualityIdx >= 3) 属性出现次数，用于精魄激活判定。
	goldCountByWarAttr := make(map[int32]int)
	colorCounts := make(map[string]int)
	var items []web.CultivationItem
	for idx, s := range souls {
		sName := c.soulName(s.SoulID)
		attrChips := make([]string, 0, len(s.Attrs))
		attrPills := make([]web.CultivationAttrPill, 0, len(s.Attrs))
		for _, a := range s.Attrs {
			txt := formatSealSoulAttr(a.AttrID, a.Value, s.Addition)
			cInfo := protocol.SealSoulAttrColor(a.AttrID, s.SoulID, a.Value)
			colorCounts[cInfo.ColorKey]++
			if cInfo.QualityIdx >= 3 {
				warID := protocol.SealSoulAttrToWarAttr[a.AttrID]
				if warID == 0 {
					warID = a.AttrID
				}
				goldCountByWarAttr[warID]++
			}
			attrChips = append(attrChips, txt)
			attrPills = append(attrPills, web.CultivationAttrPill{
				Text:       txt,
				Color:      cInfo.ColorKey,
				ColorLabel: cInfo.ColorLabel,
				IsMax:      cInfo.IsMax,
			})
		}
		totalAttrLines += len(attrChips)

		slotNo := s.PackLocation
		if slotNo <= 0 {
			slotNo = int32(idx + 1)
		}
		sub := fmt.Sprintf("槽位 #%d", slotNo)
		if s.OpenKey > 0 {
			sub += fmt.Sprintf(" · %d 孔", s.OpenKey)
		}
		badge := fmt.Sprintf("%d 条属性", len(attrChips))
		tone := "ok"
		soulQ := protocol.SealSoulQuality(s.SoulID) // 1蓝 2紫 3金 4橙
		qual := soulQ + 1                           // 对应前端 qualityAccent 2蓝 3紫 4金 5橙
		if s.Addition > 0 {
			if s.MaxAddition > 0 {
				badge = fmt.Sprintf("加成 +%d%% / %d%%", s.Addition, s.MaxAddition)
			} else {
				badge = fmt.Sprintf("加成 +%d%%", s.Addition)
			}
			tone = "accent"
		}
		items = append(items, web.CultivationItem{
			Title:     sName,
			Subtitle:  sub,
			Badge:     badge,
			Detail:    strings.Join(attrChips, " · "),
			Attrs:     attrChips,
			AttrPills: attrPills,
			Tone:      tone,
			Quality:   qual,
		})
	}

	// 1. 封灵共鸣详情子区（对齐 34/4 resonance_value + 34/30 resonance_info + seal_soul_resonance.swf）
	var subSections []web.CultivationSubSection
	resonanceMetricVal := "未激活"
	if resInfo != nil && (resInfo.UpgradeLevel > 0 || resInfo.TopLevel > 0 || sInfo.ResonanceValue > 0) {
		upPct, topPct, combPct := protocol.SealSoulResonanceRates(resInfo.UpgradeLevel, resInfo.TopLevel)
		if sInfo.ResonanceValue >= 10000 {
			// 服务端 34/4 下发 resonance_value 单位为 0.01%（如 44500 -> 445%），优先以服务端实值为准
			combPct = sInfo.ResonanceValue / 100
		}
		resonanceMetricVal = fmt.Sprintf("Lv.%d · %d阶 · %d%%", resInfo.UpgradeLevel, resInfo.TopLevel, combPct)
		resPills := []web.CultivationAttrPill{
			{
				Text:       fmt.Sprintf("综合共鸣倍率 %d%% (%.2f×)", combPct, float64(combPct)/100.0),
				Color:      "orange",
				ColorLabel: "橙",
			},
			{
				Text:       fmt.Sprintf("共鸣强化 Lv.%d (%.2f×)", resInfo.UpgradeLevel, float64(upPct)/100.0),
				Color:      "gold",
				ColorLabel: "金",
			},
			{
				Text:       fmt.Sprintf("共鸣突破 %d 阶 (%.2f×)", resInfo.TopLevel, float64(topPct)/100.0),
				Color:      "purple",
				ColorLabel: "紫",
			},
			{
				Text:       fmt.Sprintf("灵石 %d · 高级灵石 %d · 灵晶 %d", resInfo.LingShiNum, resInfo.HighLingShiNum, resInfo.LingJingNum),
				Color:      "blue",
				ColorLabel: "蓝",
			},
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "封灵共鸣",
			Badge:   fmt.Sprintf("综合 %d%%", combPct),
			Summary: "综合加成 = 共鸣强化倍率 × 共鸣突破倍率（额外强化灵件属性）",
			Pills:   resPills,
		})
	} else if sInfo.ResonanceValue > 0 {
		pct := sInfo.ResonanceValue / 100
		resonanceMetricVal = fmt.Sprintf("%d%%", pct)
		subSections = append(subSections, web.CultivationSubSection{
			Title: "封灵共鸣",
			Badge: fmt.Sprintf("综合 %d%%", pct),
			Pills: []web.CultivationAttrPill{
				{Text: fmt.Sprintf("当前共鸣倍率 %d%% (共鸣值 %d)", pct, sInfo.ResonanceValue), Color: "gold", ColorLabel: "金"},
			},
		})
	}

	// 2. 已激活精魄状态子区（对齐 34/4 player_nine_regions_info + seal_soul.swf addBlessList/renderBlessList2）
	regionLvMap := make(map[uint8]uint8, len(sInfo.NineRegions))
	for _, nr := range sInfo.NineRegions {
		if nr.Level > regionLvMap[nr.RegionID] {
			regionLvMap[nr.RegionID] = nr.Level
		}
	}
	activatedEssences := 0
	var activeEssencePills []web.CultivationAttrPill
	var inactiveEssencePills []web.CultivationAttrPill
	for _, def := range protocol.NineRegionEssenceDefs {
		lv := regionLvMap[def.RegionID]
		cnt := goldCountByWarAttr[def.WarAttrID]
		if cnt > 6 {
			cnt = 6
		}
		lvTag := ""
		if lv > 0 {
			lvTag = fmt.Sprintf(" Lv.%d", lv)
		}
		if bonus, ok := protocol.LookupNineRegionEssenceBonus(def.RegionID, lv, cnt); ok {
			activatedEssences++
			var bonusParts []string
			if b1 := protocol.FormatNineRegionWarAttrBonus(bonus.WarAttr1, bonus.Val1); b1 != "" {
				bonusParts = append(bonusParts, b1)
			}
			if b2 := protocol.FormatNineRegionWarAttrBonus(bonus.WarAttr2, bonus.Val2); b2 != "" {
				bonusParts = append(bonusParts, b2)
			}
			colorKey, colorLbl := "gold", "金"
			if cnt >= 6 {
				colorKey, colorLbl = "orange", "橙"
			} else if cnt >= 5 {
				colorKey, colorLbl = "red", "红"
			}
			text := fmt.Sprintf("%s%s (%d/6)", def.Name, lvTag, cnt)
			if len(bonusParts) > 0 {
				text += " · " + strings.Join(bonusParts, "、")
			}
			activeEssencePills = append(activeEssencePills, web.CultivationAttrPill{
				Text:       text,
				Color:      colorKey,
				ColorLabel: colorLbl,
				IsMax:      cnt >= 6,
			})
		} else if cnt > 0 || lv > 0 {
			inactiveEssencePills = append(inactiveEssencePills, web.CultivationAttrPill{
				Text:  fmt.Sprintf("%s%s (%d/6 未激活)", def.Name, lvTag, cnt),
				Color: "muted",
			})
		}
	}
	essencePills := append(activeEssencePills, inactiveEssencePills...)
	if len(essencePills) == 0 {
		essencePills = append(essencePills, web.CultivationAttrPill{
			Text:  "暂无已激活精魄（需至少 3 条金色及以上同属性）",
			Color: "muted",
		})
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title:   "已激活精魄状态",
		Badge:   fmt.Sprintf("已激活 %d/9", activatedEssences),
		Summary: "同属性达到 3/4/5/6 条金色及以上洗练属性即可激活对应九界精魄加成",
		Pills:   essencePills,
	})

	// 色阶分布汇总（按高阶到低阶：橙 / 红 / 金 / 紫 / 蓝 / 绿 / 白）
	colorOrder := []struct{ key, label string }{
		{"orange", "橙"}, {"red", "红"}, {"gold", "金"},
		{"purple", "紫"}, {"blue", "蓝"}, {"green", "绿"}, {"white", "白"},
	}
	var distParts []string
	for _, co := range colorOrder {
		if n := colorCounts[co.key]; n > 0 {
			distParts = append(distParts, fmt.Sprintf("%s%d", co.label, n))
		}
	}
	distText := strings.Join(distParts, " · ")
	if distText == "" {
		distText = "无"
	}

	metrics := []web.CultivationMetric{
		{Label: "载体装备", Value: carrierName},
		{Label: "已镶嵌灵件", Value: fmt.Sprintf("%d 颗 (%d 条属性)", len(souls), totalAttrLines), Tone: "ok"},
		{Label: "封灵共鸣", Value: resonanceMetricVal, Tone: "accent"},
		{Label: "已激活精魄", Value: fmt.Sprintf("%d/9 个", activatedEssences), Tone: func() string {
			if activatedEssences > 0 {
				return "ok"
			}
			return "muted"
		}()},
		{Label: "属性色阶分布", Value: distText},
	}
	if resInfo != nil {
		metrics = append(metrics, web.CultivationMetric{
			Label: "灵石 / 高级 / 灵晶",
			Value: fmt.Sprintf("%d / %d / %d", resInfo.LingShiNum, resInfo.HighLingShiNum, resInfo.LingJingNum),
		})
	}

	summary := fmt.Sprintf("载体 %s · %d 颗灵件 (%d 条属性: %s) · 共鸣 %s · 已激活精魄 %d/9",
		carrierName, len(souls), totalAttrLines, distText, resonanceMetricVal, activatedEssences)

	return web.CultivationModuleCard{
		Key:         "seal_soul",
		Name:        "封灵",
		Group:       "equip",
		Status:      "ok",
		Badge:       fmt.Sprintf("%d 颗 · 共鸣 %s", len(souls), resonanceMetricVal),
		Summary:     summary,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
	}
}

func (c *RoleDetailController) collectOrangeEquipment(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildOrangeEquipListPacket(), protocol.ActionIDOrangeEquipList)
	if !ok {
		return notOpenCard("orange_equipment", "橙装", "equip", "144/0 橙装面板未开放或无回包")
	}
	panel, err := protocol.ParseOrangeEquipListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("orange_equipment", "橙装", "equip", "橙装数据解析失败")
	}
	var worn []protocol.OrangeEquipEntry
	packCnt := 0
	for _, eq := range panel.Equipments {
		if eq.PlayerRoleID == playerRoleID {
			worn = append(worn, eq)
		} else if eq.PlayerRoleID == 0 {
			packCnt++
		}
	}
	sort.Slice(worn, func(i, j int) bool { return worn[i].GridID < worn[j].GridID })
	var items []web.CultivationItem
	var totalStar int32
	activatedSpirit := 0
	for _, eq := range worn {
		totalStar += eq.StarLevel
		name := fmt.Sprintf("橙装 #%d", eq.OrangeEquipID)
		sub := fmt.Sprintf("槽位 %d", eq.GridID)
		var baseAttrs []string
		if meta, ok := protocol.OrangeEquipCatalog[eq.OrangeEquipID]; ok {
			name = meta.Name
			slotLabel := protocol.OrangeEquipSlotNames[meta.SlotType]
			if slotLabel != "" {
				sub = fmt.Sprintf("%s · Lv.%d", slotLabel, meta.Level)
			} else if meta.Level > 0 {
				sub = fmt.Sprintf("Lv.%d", meta.Level)
			}
			for _, ba := range protocol.OrangeEquipBaseAttrs(meta, eq.StarLevel) {
				baseAttrs = append(baseAttrs, fmt.Sprintf("%s +%d", ba.Name, ba.Total))
			}
		}

		var spiritPills []web.CultivationAttrPill
		var plainAttrs []string
		plainAttrs = append(plainAttrs, baseAttrs...)
		for _, wa := range eq.WashAttrs {
			if wa.Value <= 0 {
				continue
			}
			txt := protocol.FormatOrangeEquipWashAttr(wa.AttrID, wa.Value, warAttrName(wa.AttrID))
			cInfo := protocol.OrangeEquipWashAttrColor(wa.AttrID, wa.Value)
			hint := ""
			if wm, ok := protocol.OrangeEquipWashAttrCatalog[wa.AttrID]; ok && wm.MaxValue > 0 {
				maxStr := protocol.FormatOrangeEquipWashValue(wm.MaxValue, wm.IsPercent)
				hint = fmt.Sprintf("%s色精魄 · 占比 %d%%（上限 %s）", cInfo.ColorLabel, cInfo.Rate, maxStr)
			}
			spiritPills = append(spiritPills, web.CultivationAttrPill{
				Text:       txt,
				Color:      cInfo.ColorKey,
				ColorLabel: cInfo.ColorLabel,
				IsMax:      cInfo.IsMax,
				Hint:       hint,
			})
			plainAttrs = append(plainAttrs, txt)
		}
		emptySpiritHint := ""
		if len(spiritPills) > 0 {
			activatedSpirit++
		} else if eq.StarLevel >= 10 {
			emptySpiritHint = "未激活（已满 10 阶，可激活 4 条精魄属性）"
		} else {
			emptySpiritHint = "未激活（升至 10 阶可激活）"
		}

		badge := fmt.Sprintf("%d 阶", eq.StarLevel)
		if eq.StarLevel <= 0 {
			badge = "0 阶"
		}
		items = append(items, web.CultivationItem{
			Title:              name,
			Subtitle:           sub,
			Badge:              badge,
			BaseAttrsLabel:     "装备属性",
			BaseAttrs:          baseAttrs,
			Attrs:              plainAttrs,
			AttrPillsLabel:     "精魄属性",
			AttrPills:          spiritPills,
			AttrPillsEmptyHint: emptySpiritHint,
			Quality:            5,
			Tone:               "warn",
		})
	}
	summary := fmt.Sprintf("当前角色佩戴 %d 件橙装（总品阶 %d 阶，精魄已激活 %d/%d），背包闲置 %d 件，橙装碎片 %d", len(worn), totalStar, activatedSpirit, len(worn), packCnt, panel.OrangeScrapNum)
	if len(worn) == 0 {
		summary = fmt.Sprintf("当前角色尚未佩戴橙装（全号橙装总数 %d 件，碎片 %d，灵晶 %d）", len(panel.Equipments), panel.OrangeScrapNum, panel.LingJingNum)
	}
	return web.CultivationModuleCard{
		Key:     "orange_equipment",
		Name:    "橙装",
		Group:   "equip",
		Status:  "ok",
		Badge:   fmt.Sprintf("佩戴 %d 件", len(worn)),
		Summary: summary,
		Metrics: []web.CultivationMetric{
			{Label: "当前佩戴", Value: fmt.Sprintf("%d 件", len(worn)), Tone: "warn"},
			{Label: "佩戴总品阶", Value: fmt.Sprintf("%d 阶", totalStar), Tone: "accent"},
			{Label: "精魄激活", Value: fmt.Sprintf("%d / %d", activatedSpirit, len(worn)), Tone: func() string {
				if len(worn) > 0 && activatedSpirit == len(worn) {
					return "ok"
				}
				return "muted"
			}()},
			{Label: "橙装碎片", Value: fmt.Sprintf("%d", panel.OrangeScrapNum)},
			{Label: "洗练灵晶", Value: fmt.Sprintf("%d", panel.LingJingNum)},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectSantWeaponAndArmorRefine(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID, artifactLv, artifactStage int32) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	anyOK := false

	if artifactLv > 0 || artifactStage > 0 {
		anyOK = true
		metrics = append(metrics, web.CultivationMetric{
			Label: "神器等级", Value: fmt.Sprintf("%d 阶 %d 级", artifactStage, artifactLv), Tone: "accent",
		})
	}

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSantWeaponInfoPacket(sess.LastActionID()), 0x01180000); ok {
		if panel, err := protocol.ParseSantWeaponInfoResponse(resp.Payload); err == nil && panel != nil {
			anyOK = true
			for _, r := range panel.Roles {
				if r.PlayerRoleID == playerRoleID {
					totalWLv := int32(0)
					for idx, w := range r.Weapons {
						totalWLv += w.Level
						wName := protocol.SantWeaponNames[w.ItemID]
						if wName == "" {
							wName = fmt.Sprintf("神兵 #%d", idx+1)
						}
						detail := fmt.Sprintf("%d 星 · 灵彩 %d 阶", w.StarLevel, w.LingCai)
						items = append(items, web.CultivationItem{
							Title:   wName,
							Badge:   fmt.Sprintf("Lv.%d", w.Level),
							Detail:  detail,
							Quality: 5,
						})
					}
					swVal := "0 件（未铸造）"
					if len(r.Weapons) > 0 {
						swVal = fmt.Sprintf("%d 件 · 总 Lv.%d", len(r.Weapons), totalWLv)
					}
					metrics = append(metrics, web.CultivationMetric{
						Label: "圣器/神兵", Value: swVal, Tone: "ok",
					})
					break
				}
			}
			metrics = append(metrics, web.CultivationMetric{Label: "玄铁/精华", Value: fmt.Sprintf("%d / %d", panel.XuanTie, panel.JingHua)})
		}
	}

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildArmorRefineInfoPacket(), protocol.ActionIDArmorRefineInfo); ok {
		if ar, err := protocol.ParseArmorRefineInfoResponse(resp.Payload); err == nil && ar != nil {
			anyOK = true
			roleArmorNum := ar.RoleLevels[gameRoleID]
			arVal := fmt.Sprintf("总 Lv.%d", ar.Level)
			if roleArmorNum > 0 {
				arVal = fmt.Sprintf("总 Lv.%d (本角色 %d 件)", ar.Level, roleArmorNum)
			} else if ar.ActiveStageCount > 0 {
				arVal = fmt.Sprintf("总 Lv.%d (激活 %d 阶)", ar.Level, ar.ActiveStageCount)
			}
			metrics = append(metrics, web.CultivationMetric{
				Label: "护甲淬炼", Value: arVal,
			})
			metrics = append(metrics, web.CultivationMetric{
				Label: "淬炼石", Value: fmt.Sprintf("%d / %d", ar.RefineStoneNum, ar.NeedRefineStoneNum),
			})
		}
	}

	if !anyOK {
		return notOpenCard("sant_weapon_refine", "神兵与护甲淬炼", "equip", "神兵与护甲淬炼暂未开放")
	}
	badge := fmt.Sprintf("神兵 %d 件", len(items))
	if artifactStage > 0 {
		badge = fmt.Sprintf("神器 %d 阶", artifactStage)
	}
	var sumParts []string
	for _, mt := range metrics {
		sumParts = append(sumParts, mt.Label+" "+mt.Value)
	}
	return web.CultivationModuleCard{
		Key:     "sant_weapon_refine",
		Name:    "神兵与护甲淬炼",
		Group:   "equip",
		Status:  "ok",
		Badge:   badge,
		Summary: strings.Join(sumParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectSigil(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPlayerSigilInfoPacket(), protocol.ActionIDPlayerSigilInfo)
	if !ok {
		return notOpenCard("sigil", "符印", "equip", "72/0 符印面板未开放或无回包")
	}
	info, err := protocol.ParsePlayerSigilInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("sigil", "符印", "equip", "符印解析失败")
	}
	activated := 0
	var items []web.CultivationItem
	for _, st := range info.Stunts {
		if !st.IsActivated {
			continue
		}
		activated++
		sName := protocol.SigilStuntNames[st.StuntID]
		if sName == "" {
			sName = fmt.Sprintf("符印 #%d", st.StuntID)
		}
		badge := "已激活"
		tone := "ok"
		if st.StuntID == info.CurStuntID {
			badge = "当前佩戴"
			tone = "accent"
		}
		items = append(items, web.CultivationItem{
			Title:   sName,
			Badge:   badge,
			Detail:  protocol.SigilStuntDescs[st.StuntID],
			Tone:    tone,
			Quality: 5,
		})
	}
	curName := protocol.SigilStuntNames[info.CurStuntID]
	if curName == "" {
		if info.CurStuntID > 0 {
			curName = fmt.Sprintf("符印 #%d", info.CurStuntID)
		} else {
			curName = "未佩戴"
		}
	}
	return web.CultivationModuleCard{
		Key:     "sigil",
		Name:    "符印",
		Group:   "equip",
		Status:  "ok",
		Badge:   fmt.Sprintf("已激活 %d/%d", activated, len(info.Stunts)),
		Summary: fmt.Sprintf("已激活 %d/%d 个主角符印，当前佩戴：%s", activated, len(info.Stunts), curName),
		Metrics: []web.CultivationMetric{
			{Label: "已激活符印", Value: fmt.Sprintf("%d / %d", activated, len(info.Stunts)), Tone: "ok"},
			{Label: "当前佩戴", Value: curName, Tone: "accent"},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectFiveElements(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32) web.CultivationModuleCard {
	var fe *protocol.RoleFiveElementsInfo
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleFiveElementsPacket(playerRoleID), protocol.ActionIDRoleFiveElements); ok {
		if parsed, err := protocol.ParseRoleFiveElementsResponse(resp.Payload); err == nil {
			fe = parsed
		}
	}
	var disk *protocol.FiveElementsDiskPanel
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsDiskInfoPacket(), protocol.ActionIDFiveElementsDiskInfo); ok {
		if parsed, err := protocol.ParseFiveElementsDiskResponse(resp.Payload); err == nil {
			disk = parsed
		}
	}
	if fe == nil && disk == nil {
		return notOpenCard("five_elements", "五行与五行盘", "inner", "168/1 五行之灵与 532/0 五行盘未开放")
	}

	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	badge := "已开放"
	var summaryParts []string

	if fe != nil {
		badge = fmt.Sprintf("Lv.%d", fe.NowLevel)
		summaryParts = append(summaryParts, fmt.Sprintf("五行之灵 Lv.%d（经验 %d/%d，已装备 %d 颗灵石）", fe.NowLevel, fe.NowExp, fe.TotalExp, len(fe.Equips)))
		metrics = append(metrics,
			web.CultivationMetric{Label: "五行等级", Value: fmt.Sprintf("Lv.%d", fe.NowLevel), Tone: "accent"},
			web.CultivationMetric{Label: "当前经验", Value: fmt.Sprintf("%d / %d", fe.NowExp, fe.TotalExp)},
			web.CultivationMetric{Label: "佩戴灵石", Value: fmt.Sprintf("%d 颗", len(fe.Equips)), Tone: "ok"},
		)
		for _, eq := range fe.Equips {
			name, propID, qual := c.fiveElementMeta(eq.ItemID)
			slotNum := int(eq.Pos)
			if slotNum > 100 {
				slotNum -= 100
			}
			sub := fmt.Sprintf("槽位 %d", slotNum)
			if propID > 0 {
				sub = protocol.FiveElementName(propID) + "系 · " + sub
			}
			items = append(items, web.CultivationItem{
				Title:    name,
				Subtitle: sub,
				Badge:    protocol.FiveElementName(propID) + "灵",
				Detail:   fmt.Sprintf("已装备五行灵石（部位 #%d）", slotNum),
				Quality:  qual,
			})
		}
	}
	if disk != nil && len(disk.Disks) > 0 {
		var diskSummary []string
		for _, d := range disk.Disks {
			elem := protocol.FiveElementName(int(d.PropertyID))
			diskSummary = append(diskSummary, fmt.Sprintf("%sLv.%d", elem, d.DiskLevel))
			items = append(items, web.CultivationItem{
				Title:    fmt.Sprintf("五行盘 · %s系", elem),
				Subtitle: "全队/共鸣五行盘",
				Badge:    fmt.Sprintf("Lv.%d/%d", d.DiskLevel, d.MaxLevel),
				Detail:   fmt.Sprintf("当前经验 %d", d.NowExp),
				Tone:     "accent",
			})
		}
		summaryParts = append(summaryParts, "五行盘："+strings.Join(diskSummary, " "))
	}

	return web.CultivationModuleCard{
		Key:     "five_elements",
		Name:    "五行与五行盘",
		Group:   "inner",
		Status:  "ok",
		Badge:   badge,
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectBloodline(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	var panel *protocol.BloodlineFullPanel
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBloodlineInfoPacket(sess.LastActionID()), 0x00740000); ok {
		if parsed, err := protocol.ParseBloodlinePanelFull(resp.Payload); err == nil {
			panel = parsed
		}
	}
	var roleBloodLv int32 = -1
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSimpleDetailInfoPacket(protocol.ActionIDBloodlineDetail), protocol.ActionIDBloodlineDetail); ok {
		if list, err := protocol.ParseRoleLevelListResponse(resp.Payload); err == nil {
			for _, e := range list {
				if e.RoleID == gameRoleID {
					roleBloodLv = e.Level
					break
				}
			}
		}
	}
	if panel == nil && roleBloodLv < 0 {
		return notOpenCard("bloodline", "血脉与血魄", "inner", "116/0 血脉面板未开放或无回包")
	}

	partnerNames := make(map[int32]string, len(partners))
	for _, p := range partners {
		partnerNames[p.PlayerRoleID] = p.Name
	}

	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	maxLv := int32(0)
	var curRoleEntry *protocol.BloodlineFullEntry
	if panel != nil {
		for idx := range panel.Entries {
			bl := panel.Entries[idx]
			if bl.Level > maxLv {
				maxLv = bl.Level
			}
			isCur := bl.EquipPlayerRoleID == playerRoleID
			if isCur {
				cp := bl
				curRoleEntry = &cp
			}
			wearer := "未装备"
			if bl.EquipPlayerRoleID > 0 {
				if nm, ok := partnerNames[bl.EquipPlayerRoleID]; ok && nm != "" {
					wearer = "佩戴：" + nm
				} else if rid := panel.RoleIDs[bl.EquipPlayerRoleID]; rid > 0 {
					wearer = "佩戴：" + c.roleTypeName(rid)
				} else {
					wearer = fmt.Sprintf("佩戴：角色 #%d", bl.EquipPlayerRoleID)
				}
			}
			title := fmt.Sprintf("血脉 #%d", idx+1)
			detail := fmt.Sprintf("青龙 %d · 白虎 %d · 朱雀 %d · 玄武 %d", bl.QingLongPoint, bl.BaiHuPoint, bl.ZhuQuePoint, bl.XuanWuPoint)
			if bl.TwoStageLv > 0 {
				detail += fmt.Sprintf(" · 血魄 Lv.%d", bl.TwoStageLv)
			}
			tone := "ok"
			if isCur {
				tone = "accent"
			} else if bl.EquipPlayerRoleID == 0 {
				tone = "muted"
			}
			items = append(items, web.CultivationItem{
				Title:    title,
				Subtitle: wearer,
				Badge:    fmt.Sprintf("Lv.%d", bl.Level),
				Detail:   detail,
				Tone:     tone,
				Quality:  5,
			})
		}
	}

	badge := fmt.Sprintf("最高 Lv.%d", maxLv)
	summary := fmt.Sprintf("全号共 %d 条血脉，最高 Lv.%d", len(items), maxLv)
	if curRoleEntry != nil {
		badge = fmt.Sprintf("Lv.%d", curRoleEntry.Level)
		summary = fmt.Sprintf("当前角色佩戴血脉 Lv.%d（青龙%d/白虎%d/朱雀%d/玄武%d），全号共 %d 条血脉",
			curRoleEntry.Level, curRoleEntry.QingLongPoint, curRoleEntry.BaiHuPoint, curRoleEntry.ZhuQuePoint, curRoleEntry.XuanWuPoint, len(items))
		metrics = append(metrics,
			web.CultivationMetric{Label: "当前血脉等级", Value: fmt.Sprintf("Lv.%d", curRoleEntry.Level), Tone: "accent"},
			web.CultivationMetric{Label: "四圣兽点数", Value: fmt.Sprintf("%d/%d/%d/%d", curRoleEntry.QingLongPoint, curRoleEntry.BaiHuPoint, curRoleEntry.ZhuQuePoint, curRoleEntry.XuanWuPoint)},
		)
		if curRoleEntry.TwoStageLv > 0 {
			metrics = append(metrics, web.CultivationMetric{Label: "二段血魄", Value: fmt.Sprintf("Lv.%d", curRoleEntry.TwoStageLv), Tone: "warn"})
		}
	} else if roleBloodLv >= 0 {
		badge = fmt.Sprintf("Lv.%d", roleBloodLv)
		metrics = append(metrics, web.CultivationMetric{Label: "当前角色血脉", Value: fmt.Sprintf("Lv.%d", roleBloodLv), Tone: "accent"})
	}
	metrics = append(metrics,
		web.CultivationMetric{Label: "全号血脉数", Value: fmt.Sprintf("%d 条", len(items)), Tone: "ok"},
		web.CultivationMetric{Label: "全号最高", Value: fmt.Sprintf("Lv.%d", maxLv)},
	)
	return web.CultivationModuleCard{
		Key:     "bloodline",
		Name:    "血脉与血魄",
		Group:   "inner",
		Status:  "ok",
		Badge:   badge,
		Summary: summary,
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectGoldenDan(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	var dans []protocol.GoldenDanEntry
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildGoldenDanListPacket(), protocol.ActionIDGoldenDanList); ok {
		if parsed, err := protocol.ParseGoldenDanListResponse(resp.Payload); err == nil {
			dans = parsed
		}
	}
	var roleDanLv int32 = -1
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSimpleDetailInfoPacket(protocol.ActionIDGoldenDanDetail), protocol.ActionIDGoldenDanDetail); ok {
		if list, err := protocol.ParseRoleLevelListResponse(resp.Payload); err == nil {
			for _, e := range list {
				if e.RoleID == gameRoleID {
					roleDanLv = e.Level
					break
				}
			}
		}
	}
	if len(dans) == 0 && roleDanLv < 0 {
		return notOpenCard("golden_dan", "金丹", "inner", "139/0 金丹面板未开放或暂无金丹")
	}

	partnerNames := make(map[int32]string, len(partners))
	for _, p := range partners {
		partnerNames[p.PlayerRoleID] = p.Name
	}
	var worn []protocol.GoldenDanEntry
	var items []web.CultivationItem
	var maxHeight int32
	for _, d := range dans {
		if d.Height > maxHeight {
			maxHeight = d.Height
		}
		isCurrent := d.PlayerRoleID == playerRoleID
		if isCurrent {
			worn = append(worn, d)
		}
		wearer := "背包闲置"
		if d.PlayerRoleID > 0 {
			if nm, ok := partnerNames[d.PlayerRoleID]; ok && nm != "" {
				wearer = "佩戴：" + nm
			} else {
				wearer = fmt.Sprintf("佩戴：角色 #%d", d.PlayerRoleID)
			}
		}
		tone := "muted"
		if isCurrent {
			tone = "warn"
		} else if d.PlayerRoleID > 0 {
			tone = "ok"
		}
		danName := protocol.GoldDanNames[d.DanID]
		if danName == "" {
			danName = fmt.Sprintf("金丹 %d 级", d.DanID)
		}
		stageTag := "普通"
		if d.Height > 0 {
			stageTag = fmt.Sprintf("高阶 %d", d.Height)
		}
		items = append(items, web.CultivationItem{
			Title:    danName,
			Subtitle: wearer,
			Badge:    stageTag,
			Detail:   fmt.Sprintf("%s（%s）", danName, stageTag),
			Tone:     tone,
			Quality:  5,
		})
	}
	badge := fmt.Sprintf("全号 %d 颗", len(dans))
	if len(worn) > 0 {
		badge = fmt.Sprintf("佩戴 %d 颗", len(worn))
	}
	if roleDanLv > 0 {
		badge = fmt.Sprintf("Lv.%d", roleDanLv)
	}
	metrics := []web.CultivationMetric{
		{Label: "当前佩戴", Value: fmt.Sprintf("%d 颗", len(worn)), Tone: "warn"},
		{Label: "全号金丹", Value: fmt.Sprintf("%d 颗", len(dans)), Tone: "ok"},
		
	}
	if roleDanLv > 0 {
		metrics = append([]web.CultivationMetric{{Label: "金丹等级", Value: fmt.Sprintf("Lv.%d", roleDanLv), Tone: "accent"}}, metrics...)
	}
	return web.CultivationModuleCard{
		Key:     "golden_dan",
		Name:    "金丹",
		Group:   "inner",
		Status:  "ok",
		Badge:   badge,
		Summary: fmt.Sprintf("当前角色佩戴 %d 颗金丹，全号共有 %d 颗金丹", len(worn), len(dans)),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectFateList(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleFateListPacket(playerRoleID), protocol.ActionIDRoleFateList)
	if !ok {
		return notOpenCard("fate", "命格", "inner", "22/6 命格列表未开放或无回包")
	}
	info, err := protocol.ParseRoleFateListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("fate", "命格", "inner", "命格数据解析失败")
	}
	sort.Slice(info.Fates, func(i, j int) bool { return info.Fates[i].Position < info.Fates[j].Position })
	var items []web.CultivationItem
	var maxLv uint8
	sort.Slice(info.Fates, func(i, j int) bool {
		if info.Fates[i].Level != info.Fates[j].Level {
			return info.Fates[i].Level > info.Fates[j].Level
		}
		return info.Fates[i].Exp > info.Fates[j].Exp
	})
	for idx, f := range info.Fates {
		if f.Level > maxLv {
			maxLv = f.Level
		}
		fname, qual := c.fateMeta(f.FateID)
		items = append(items, web.CultivationItem{
			Title:    fname,
			Subtitle: fmt.Sprintf("#%d", idx+1),
			Badge:    fmt.Sprintf("Lv.%d", f.Level),
			Detail:   fmt.Sprintf("经验 %s", formatCompactNumber(int64(f.Exp))),
			Quality:  qual,
		})
	}
	return web.CultivationModuleCard{
		Key:     "fate",
		Name:    "命格",
		Group:   "inner",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d/%d 槽", len(info.Fates), info.CanWearNumber),
		Summary: fmt.Sprintf("已装备 %d/%d 颗命格，命格战力 %s，最高 Lv.%d/%d", len(info.Fates), info.CanWearNumber, formatCompactNumber(int64(info.FatePower)), maxLv, info.MaxLevel),
		Metrics: []web.CultivationMetric{
			{Label: "已装备槽位", Value: fmt.Sprintf("%d / %d", len(info.Fates), info.CanWearNumber), Tone: "ok"},
			{Label: "命格战力", Value: formatCompactNumber(int64(info.FatePower)), Tone: "accent"},
			{Label: "最高等级", Value: fmt.Sprintf("Lv.%d / %d", maxLv, info.MaxLevel)},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectDujie(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleDujieInfoPacket(playerRoleID), protocol.ActionIDRoleDujieInfo)
	if !ok {
		return notOpenCard("dujie", "渡劫与境界", "inner", "37/0 渡劫面板未开放或无回包")
	}
	dj, err := protocol.ParseRoleDujieInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("dujie", "渡劫与境界", "inner", "渡劫数据解析失败")
	}
	curName := fmt.Sprintf("%s %d 阶", protocol.DujieStateName(dj.NowState), dj.NowStateLevel)
	nextName := "已达满阶"
	summary := fmt.Sprintf("当前境界 %s（已达最高渡劫境界，账号可用境界点 %d）", curName, dj.PlayerStatePoint)
	if dj.NextState > 0 {
		nextName = fmt.Sprintf("%s %d 阶", protocol.DujieStateName(dj.NextState), dj.NextStateLevel)
		summary = fmt.Sprintf("当前境界 %s → 下一境界 %s（需角色 %d 级、境界点 %d/%d）", curName, nextName, dj.NeedRoleLevel, dj.RoleStatePoint, dj.NeedStatePoint)
	}
	return web.CultivationModuleCard{
		Key:     "dujie",
		Name:    "渡劫与境界",
		Group:   "inner",
		Status:  "ok",
		Badge:   curName,
		Summary: summary,
		Metrics: []web.CultivationMetric{
			{Label: "当前境界", Value: curName, Tone: "accent"},
			{Label: "下一境界", Value: nextName, Tone: "ok"},
			{Label: "境界点进度", Value: fmt.Sprintf("%d / %d", dj.RoleStatePoint, dj.NeedStatePoint)},
			{Label: "可用境界点", Value: fmt.Sprintf("%d", dj.PlayerStatePoint)},
		},
	}
}

func (c *RoleDetailController) collectElixirRecord(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleElixirRecordPacket(playerRoleID), protocol.ActionIDRoleElixirRecord)
	if !ok {
		return notOpenCard("elixir", "丹药服用进度", "inner", "2/30 丹药记录无回包")
	}
	rec, err := protocol.ParseRoleElixirRecordResponse(resp.Payload)
	if err != nil {
		return notOpenCard("elixir", "丹药服用进度", "inner", "丹药数据解析失败")
	}
	var totalEaten, totalAttr int32
	eatenKinds := 0
	var eatenRows []protocol.ElixirRecordRow
	for _, r := range rec.Records {
		if r.EatenCount <= 0 {
			continue
		}
		eatenKinds++
		totalEaten += r.EatenCount
		eatenRows = append(eatenRows, r)
	}
	sort.Slice(eatenRows, func(i, j int) bool {
		if eatenRows[i].AttrValue != eatenRows[j].AttrValue {
			return eatenRows[i].AttrValue > eatenRows[j].AttrValue
		}
		return eatenRows[i].ItemID < eatenRows[j].ItemID
	})
	var items []web.CultivationItem
	for _, r := range eatenRows {
		var rowAttr int32
		for k := int32(0); k < r.EatenCount; k++ {
			add := r.AttrValue - 5*k
			if add < 5 {
				add = 5
			}
			rowAttr += add
		}
		totalAttr += rowAttr
		maxCap := r.AttrValue / 5
		name, qual := c.itemName(r.ItemID)
		badge := fmt.Sprintf("已服 %d 颗", r.EatenCount)
		if maxCap > 0 {
			badge = fmt.Sprintf("%d/%d 颗", r.EatenCount, maxCap)
		}
		detail := fmt.Sprintf("已服用 %d 颗 · 累计属性 +%d", r.EatenCount, rowAttr)
		if r.NowMaxFuseLv > 0 {
			detail += fmt.Sprintf(" · 融合上限 Lv.%d", r.NowMaxFuseLv)
		}
		items = append(items, web.CultivationItem{
			Title:   name,
			Badge:   badge,
			Detail:  detail,
			Quality: qual,
			Tone:    "ok",
		})
	}
	return web.CultivationModuleCard{
		Key:     "elixir",
		Name:    "丹药服用进度",
		Group:   "inner",
		Status:  "ok",
		Badge:   fmt.Sprintf("已服 %d 颗", totalEaten),
		Summary: fmt.Sprintf("已服用 %d 种共 %d 颗丹药（累计属性 +%d），丹药融合加成 武力+%d / 绝技+%d / 法术+%d", eatenKinds, totalEaten, totalAttr, rec.FuseAddStrength, rec.FuseAddAgile, rec.FuseAddIntellect),
		Metrics: []web.CultivationMetric{
			{Label: "累计服用", Value: fmt.Sprintf("%d 颗 (%d/%d 种)", totalEaten, eatenKinds, len(rec.Records)), Tone: "ok"},
			{Label: "丹药属性加成", Value: fmt.Sprintf("+%d", totalAttr), Tone: "accent"},
			{Label: "融合武/绝/法", Value: fmt.Sprintf("+%d / +%d / +%d", rec.FuseAddStrength, rec.FuseAddAgile, rec.FuseAddIntellect)},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectUpgradeAndAwake(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var summaryParts []string
	anyOK := false

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleUpgradeInfoPacket(playerRoleID), protocol.ActionIDRoleUpgradeInfo); ok {
		if up, err := protocol.ParseRoleUpgradeInfoResponse(resp.Payload); err == nil && up != nil {
			anyOK = true
			metrics = append(metrics,
				web.CultivationMetric{Label: "伙伴升阶/成圣", Value: fmt.Sprintf("%d / %d 阶段", up.ActivatedSteps, up.TotalSteps), Tone: "accent"},
				web.CultivationMetric{Label: "进阶战力", Value: formatCompactNumber(up.WarPower)},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("升阶进度 %d/%d", up.ActivatedSteps, up.TotalSteps))
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleAwakePartnersPacket(), protocol.ActionIDRoleAwakePartners); ok {
		if list, err := protocol.ParseRoleAwakePartnersResponse(resp.Payload); err == nil {
			for _, e := range list {
				if e.PlayerRoleID == playerRoleID || e.RoleID == gameRoleID {
					anyOK = true
					metrics = append(metrics,
						web.CultivationMetric{Label: "觉醒技能槽", Value: fmt.Sprintf("%d 槽 (可选 %d)", len(e.EquipGrids), e.ChooseNum), Tone: "ok"},
					)
					summaryParts = append(summaryParts, fmt.Sprintf("觉醒装配 %d 槽", len(e.EquipGrids)))
					break
				}
			}
		}
	}
	if !anyOK {
		return notOpenCard("upgrade_awake", "伙伴升阶与觉醒", "advanced", "152/0 升阶与 199/30 觉醒暂未开放")
	}
	return web.CultivationModuleCard{
		Key:     "upgrade_awake",
		Name:    "伙伴升阶与觉醒",
		Group:   "advanced",
		Status:  "ok",
		Badge:   "已同步",
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
	}
}

func (c *RoleDetailController) collectPartnerSoulAndAwakeSoul(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var summaryParts []string
	anyOK := false

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerSoulListPacket(), protocol.ActionIDPartnerSoulList); ok {
		if list, err := protocol.ParsePartnerSoulListResponse(resp.Payload); err == nil && len(list) > 0 {
			anyOK = true
			metrics = append(metrics, web.CultivationMetric{Label: "仙魂解锁伙伴", Value: fmt.Sprintf("%d 名", len(list)), Tone: "ok"})
			for _, e := range list {
				if e.PlayerRoleID == playerRoleID {
					metrics = append(metrics, web.CultivationMetric{Label: "本角色仙魂", Value: fmt.Sprintf("阶位 %d", e.Field2), Tone: "accent"})
					break
				}
			}
			summaryParts = append(summaryParts, fmt.Sprintf("仙魂已同步（%d 名伙伴）", len(list)))
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleAwakeSoulPanelPacket(), protocol.ActionIDRoleAwakeSoulPanel); ok {
		if p, err := protocol.ParseRoleAwakeSoulPanelResponse(resp.Payload); err == nil && p != nil {
			anyOK = true
			metrics = append(metrics,
				web.CultivationMetric{Label: "觉醒元神", Value: fmt.Sprintf("%d 阶 · Lv.%d", p.Advanced, p.MaxLevel), Tone: "accent"},
				web.CultivationMetric{Label: "神意 / 破元", Value: fmt.Sprintf("%d / %d", p.ShenYiNum, p.PoYuanNum)},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("觉醒元神 %d 阶 Lv.%d", p.Advanced, p.MaxLevel))
		}
	}
	if !anyOK {
		return notOpenCard("partner_soul", "仙魂与觉醒元神", "advanced", "322/2 仙魂与 839/1 觉醒元神暂未开放")
	}
	return web.CultivationModuleCard{
		Key:     "partner_soul",
		Name:    "仙魂与觉醒元神",
		Group:   "advanced",
		Status:  "ok",
		Badge:   "已开启",
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
	}
}

func (c *RoleDetailController) collectSpecialEffect(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSpecialEffectInfoPacket(), protocol.ActionIDSpecialEffectInfo)
	if !ok {
		return notOpenCard("special_effect", "特效与轮回技能", "advanced", "275/0 特效面板未开放或无回包")
	}
	info, err := protocol.ParseSpecialEffectInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("special_effect", "特效与轮回技能", "advanced", "特效数据解析失败")
	}
	var items []web.CultivationItem
	var totalLv int32
	branchNames := map[uint8]string{1: "武力特效", 2: "绝技特效", 3: "法术特效", 4: "先攻/综合特效"}
	for _, e := range info.Infos {
		totalLv += int32(e.Level)
		if e.Level <= 0 {
			continue
		}
		bName := branchNames[e.Type]
		if bName == "" {
			bName = fmt.Sprintf("特效分支 #%d", e.Type)
		}
		items = append(items, web.CultivationItem{
			Title: bName,
			Badge: fmt.Sprintf("Lv.%d", e.Level),
			Tone:  "ok",
		})
	}
	return web.CultivationModuleCard{
		Key:     "special_effect",
		Name:    "特效与轮回技能",
		Group:   "advanced",
		Status:  "ok",
		Badge:   fmt.Sprintf("总 Lv.%d", totalLv),
		Summary: fmt.Sprintf("特效分支 %d 项（总等级 %d），当前特效 #%d / 天启 #%d，圣石 %d", len(info.Infos), totalLv, info.SpecialEffect, info.SpecialEffectQ, info.SageStoneCount),
		Metrics: []web.CultivationMetric{
			{Label: "分支总等级", Value: fmt.Sprintf("Lv.%d", totalLv), Tone: "accent"},
			{Label: "当前特效", Value: fmt.Sprintf("#%d / 天启 #%d", info.SpecialEffect, info.SpecialEffectQ)},
			{Label: "圣石库存", Value: fmt.Sprintf("%d", info.SageStoneCount)},
		},
		Items: items,
	}
}

// ── 主角专属采集 ────────────────────────────────────────────────────────

func (c *RoleDetailController) collectMainRoleSaint(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMainRoleSaintInfoPacket(), protocol.ActionIDMainRoleSaintInfo)
	if !ok {
		return notOpenCard("main_saint", "主角成圣", "main_exclusive", "262/0 主角成圣面板未开放")
	}
	info, err := protocol.ParseMainRoleSaintInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("main_saint", "主角成圣", "main_exclusive", "主角成圣解析失败")
	}
	badge := "未成圣"
	tone := "muted"
	if info.IsMainRoleSaint {
		badge = "已成圣"
		tone = "ok"
	} else if info.CanBecomeSaint {
		badge = "可成圣"
		tone = "warn"
	}
	return web.CultivationModuleCard{
		Key:     "main_saint",
		Name:    "主角成圣",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   badge,
		Summary: fmt.Sprintf("状态：%s · 成圣紫气持有 %d", badge, info.ZiQiNum),
		Metrics: []web.CultivationMetric{
			{Label: "成圣状态", Value: badge, Tone: tone},
			{Label: "成圣紫气", Value: fmt.Sprintf("%d", info.ZiQiNum), Tone: "accent"},
			{Label: "条件条目", Value: fmt.Sprintf("%d 项", info.CondCount)},
		},
	}
}

func (c *RoleDetailController) collectMainRoleFaXiang(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFaxiangGetPanelInfoPacket(), protocol.ActionIDFaxiangGetPanelInfo)
	if !ok {
		return notOpenCard("main_faxiang", "主角法相", "main_exclusive", "518/0 主角法相未开放")
	}
	info, err := protocol.ParseFaxiangPanelInfo(resp.Payload)
	if err != nil || info.FunctionOpenFlag <= 0 {
		return notOpenCard("main_faxiang", "主角法相", "main_exclusive", "法相功能尚未开放")
	}
	side := "未选择"
	switch info.MainRoleFaxiangType {
	case 1:
		side = "佛相"
	case 2:
		side = "魔相"
	}
	metrics := []web.CultivationMetric{
		{Label: "当前侧向", Value: side, Tone: "accent"},
	}
	summaryParts := []string{"当前法相：" + side}
	if foResp, foOK := c.callReadOnly(ctx, sess, protocol.BuildFaxiangExtraFoInfoPacket(), protocol.ActionIDFaxiangExtraFoInfo); foOK {
		if fo, fErr := protocol.ParseFaxiangExtraFoInfo(foResp.Payload); fErr == nil && fo != nil {
			metrics = append(metrics, web.CultivationMetric{Label: "造物佛手", Value: fmt.Sprintf("Lv.%d", fo.Level), Tone: "ok"})
			summaryParts = append(summaryParts, fmt.Sprintf("造物佛手 Lv.%d", fo.Level))
		}
	}
	if moResp, moOK := c.callReadOnly(ctx, sess, protocol.BuildFaxiangExtraMoInfoPacket(), protocol.ActionIDFaxiangExtraMoInfo); moOK {
		if mo, mErr := protocol.ParseFaxiangExtraMoInfo(moResp.Payload); mErr == nil && mo != nil {
			metrics = append(metrics, web.CultivationMetric{Label: "守护魔兽", Value: fmt.Sprintf("Lv.%d", mo.Level)})
			summaryParts = append(summaryParts, fmt.Sprintf("守护魔兽 Lv.%d", mo.Level))
		}
	}
	return web.CultivationModuleCard{
		Key:     "main_faxiang",
		Name:    "主角法相",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   side,
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
	}
}

func (c *RoleDetailController) collectXiuZhenRealm(detail *web.RoleDetailSnapshot) web.CultivationModuleCard {
	realmName := detail.ImmortalRealmName
	if realmName == "" {
		realmName = fmt.Sprintf("成仙 %d 重", detail.BecomeImmortalLevel)
	}
	return web.CultivationModuleCard{
		Key:     "xiuzhen_realm",
		Name:    "修真与成仙境界",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   realmName,
		Summary: fmt.Sprintf("主角当前修真境界：%s（成仙重数 %d · 等级 Lv.%d）", realmName, detail.BecomeImmortalLevel, detail.Level),
		Metrics: []web.CultivationMetric{
			{Label: "境界名称", Value: realmName, Tone: "accent"},
			{Label: "成仙重数", Value: fmt.Sprintf("%d 重", detail.BecomeImmortalLevel), Tone: "ok"},
		},
	}
}

func (c *RoleDetailController) collectDestinySword(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildDestinySwordPanelPacket(), protocol.ActionIDDestinySwordPanel)
	if !ok {
		return notOpenCard("destiny_sword", "飞剑与剑意", "main_exclusive", "842/1 飞剑面板未开放")
	}
	panel, err := protocol.ParseDestinySwordPanelResult(resp.Payload)
	if err != nil {
		return notOpenCard("destiny_sword", "飞剑与剑意", "main_exclusive", "飞剑解析失败")
	}
	swordCount := 0
	if sResp, sOK := c.callReadOnly(ctx, sess, protocol.BuildDestinySwordSwordPanelPacket(), protocol.ActionIDDestinySwordSwordPanel); sOK {
		if list, sErr := protocol.ParseDestinySwordSwordPanelResult(sResp.Payload); sErr == nil {
			swordCount = len(list)
		}
	}
	return web.CultivationModuleCard{
		Key:     "destiny_sword",
		Name:    "飞剑与剑意",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 把飞剑", swordCount),
		Summary: fmt.Sprintf("已拥有飞剑 %d 把，覆盖 %d 名角色，打造材料 %d，剑意碎片 %d", swordCount, len(panel.Roles), panel.ItemNum, panel.JianyiScrap),
		Metrics: []web.CultivationMetric{
			{Label: "拥有飞剑", Value: fmt.Sprintf("%d 把", swordCount), Tone: "accent"},
			{Label: "关联角色", Value: fmt.Sprintf("%d 名", len(panel.Roles)), Tone: "ok"},
			{Label: "打造材料", Value: fmt.Sprintf("%d", panel.ItemNum)},
			{Label: "剑意碎片", Value: fmt.Sprintf("%d", panel.JianyiScrap)},
		},
	}
}

func (c *RoleDetailController) collectMainRoleRebirth(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMainRoleRebirthPanelPacket(), protocol.ActionIDMainRoleRebirthPanel)
	if !ok {
		return notOpenCard("main_rebirth", "主角转生与轮回", "main_exclusive", "456/1 主角转生面板未开放")
	}
	p, err := protocol.ParseMainRoleRebirthPanelResponse(resp.Payload)
	if err != nil {
		return notOpenCard("main_rebirth", "主角转生与轮回", "main_exclusive", "转生数据解析失败")
	}
	badge := fmt.Sprintf("第 %d 阶", p.NowStep)
	if p.CanBreak {
		badge += " · 可突破"
	}
	return web.CultivationModuleCard{
		Key:     "main_rebirth",
		Name:    "主角转生与轮回",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   badge,
		Summary: fmt.Sprintf("当前转生第 %d 阶（状态 %d），注灵 %d 次，轮回石 %d", p.NowStep, p.NowState, p.ZhulingNum, p.StoneNum),
		Metrics: []web.CultivationMetric{
			{Label: "当前阶位", Value: fmt.Sprintf("第 %d 阶", p.NowStep), Tone: "accent"},
			{Label: "注灵进度", Value: fmt.Sprintf("%d 次", p.ZhulingNum)},
			{Label: "轮回石", Value: fmt.Sprintf("%d", p.StoneNum)},
		},
	}
}

// ── 全队共享系统采集 ────────────────────────────────────────────────────

func (c *RoleDetailController) collectDragonBallAndPet(ctx context.Context, sess *client.RoleSession, playerID int32) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	var summaryParts []string
	anyOK := false
	totalBalls := 0

	if playerID > 0 {
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPetAnimalInfoPacket(playerID, sess.LastActionID()), protocol.ActionIDPetAnimalInfo); ok {
			if pet, err := protocol.ParsePetAnimalInfoResult(resp.Payload); err == nil && pet != nil {
				anyOK = true
				metrics = append(metrics, web.CultivationMetric{
					Label: "神龙阶星", Value: fmt.Sprintf("%d 阶 %d 星", pet.Lv, pet.Star), Tone: "accent",
				})
				summaryParts = append(summaryParts, fmt.Sprintf("神龙 %d 阶 %d 星", pet.Lv, pet.Star))
			}
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildDragonBallListPacket(sess.LastActionID()), 0x006F0003); ok {
		if panel, err := protocol.ParseDragonBallListResponse(resp.Payload); err == nil && panel != nil {
			anyOK = true
			totalBalls = len(panel.Balls)
			sort.Slice(panel.Balls, func(i, j int) bool { return panel.Balls[i].Level > panel.Balls[j].Level })
			metrics = append(metrics,
				web.CultivationMetric{Label: "拥有龙珠", Value: fmt.Sprintf("%d 颗 (%d 槽)", len(panel.Balls), panel.UnlockGrid), Tone: "ok"},
				web.CultivationMetric{Label: "龙珠/神龙碎片", Value: fmt.Sprintf("%d / %d", panel.LongZhuScrap, panel.ShenLongScrap)},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("龙珠 %d 颗（碎片 %d）", len(panel.Balls), panel.LongZhuScrap))
			for idx, b := range panel.Balls {
				if idx >= 12 {
					break
				}
				name, qual := c.dragonBallMeta(b.ItemID)
				detail := fmt.Sprintf("经验 %s", formatCompactNumber(int64(b.Exp)))
				if b.Grade > 0 {
					detail = fmt.Sprintf("升阶 %d · %s", b.Grade, detail)
				}
				items = append(items, web.CultivationItem{
					Title:   name,
					Badge:   fmt.Sprintf("Lv.%d", b.Level),
					Detail:  detail,
					Quality: qual,
				})
			}
		}
	}
	if !anyOK {
		return notOpenCard("dragonball", "龙珠与神龙", "team_shared", "龙珠与神龙未开放")
	}
	return web.CultivationModuleCard{
		Key:     "dragonball",
		Name:    "龙珠与神龙",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 颗龙珠", totalBalls),
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectMagicWeapon(ctx context.Context, sess *client.RoleSession, mainPlayerRoleID int32, mainCharName string) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicWeaponInfoPacket(), protocol.ActionIDMagicWeaponInfo)
	if !ok {
		return notOpenCard("magic_weapon", "法宝与御宝分配", "team_assign", "273/0 法宝面板未开放")
	}
	p, err := protocol.ParseMagicWeaponInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("magic_weapon", "法宝与御宝分配", "team_assign", "法宝数据解析失败")
	}
	var items []web.CultivationItem
	for idx, rw := range p.RoleWeapons {
		if idx >= 10 {
			break
		}
		var names []string
		for _, wid := range rw.WeaponIDs {
			nm := protocol.MagicWeaponNames[wid]
			if nm == "" {
				nm = fmt.Sprintf("法宝 #%d", wid)
			}
			names = append(names, nm)
		}
		wName := strings.Join(names, " / ")
		if wName == "" {
			wName = "御宝槽位"
		}
		owner := c.roleTypeName(rw.RoleID)
		if mainPlayerRoleID > 0 && rw.PlayerRoleID == mainPlayerRoleID && mainCharName != "" {
			owner = mainCharName + "（主角）"
		} else if owner == "" {
			owner = fmt.Sprintf("角色 #%d", rw.PlayerRoleID)
		}
		detail := fmt.Sprintf("佩戴：%s · 装配 %d 件法宝", owner, len(names))
		if rw.StoneLevel > 0 {
			detail += fmt.Sprintf(" · 灵石 Lv.%d", rw.StoneLevel)
		}
		items = append(items, web.CultivationItem{
			Title:    wName,
			Subtitle: owner,
			Badge:    fmt.Sprintf("御宝 Lv.%d", rw.MagicLevel),
			Detail:   detail,
			Quality:  5,
		})
	}
	return web.CultivationModuleCard{
		Key:     "magic_weapon",
		Name:    "法宝与御宝分配",
		Group:   "team_assign",
		Status:  "ok",
		Badge:   fmt.Sprintf("佩戴 %d 件", len(p.RoleWeapons)),
		Summary: fmt.Sprintf("已佩戴法宝 %d 件，背包 %d 件，当前层数 %d，观摩符 %d", len(p.RoleWeapons), p.PackWeaponCount, p.CurFloor, p.GuanMoFuNum),
		Metrics: []web.CultivationMetric{
			{Label: "已佩戴法宝", Value: fmt.Sprintf("%d 件", len(p.RoleWeapons)), Tone: "accent"},
			{Label: "背包装备", Value: fmt.Sprintf("%d 件", p.PackWeaponCount)},
			{Label: "解锁御宝位", Value: fmt.Sprintf("%d", p.UnlockNum), Tone: "ok"},
			{Label: "观摩符", Value: fmt.Sprintf("%d", p.GuanMoFuNum)},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectMounts(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPlayerMountListPacket(), protocol.ActionIDPlayerMountList)
	if !ok {
		return notOpenCard("mount", "坐骑", "team_shared", "84/1 坐骑面板未开放")
	}
	ml, err := protocol.ParsePlayerMountListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("mount", "坐骑", "team_shared", "坐骑数据解析失败")
	}
	var items []web.CultivationItem
	for idx, m := range ml.Mounts {
		if idx >= 12 {
			break
		}
		name, qual := c.itemName(m.MountID)
		badge := "永久"
		if m.BuffTime > 0 {
			badge = "限时"
		}
		detail := ""
		if len(m.CanChangeIDs) > 0 {
			detail = fmt.Sprintf("可幻化 %d 种外观", len(m.CanChangeIDs))
		}
		items = append(items, web.CultivationItem{
			Title:   name,
			Badge:   badge,
			Detail:  detail,
			Quality: qual,
		})
	}
	return web.CultivationModuleCard{
		Key:     "mount",
		Name:    "坐骑",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 匹坐骑", len(ml.Mounts)),
		Summary: fmt.Sprintf("共拥有 %d 匹坐骑（已激活幻化外观可直接穿戴）", len(ml.Mounts)),
		Metrics: []web.CultivationMetric{
			{Label: "坐骑数量", Value: fmt.Sprintf("%d 匹", len(ml.Mounts)), Tone: "ok"},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectResearchAndMagicArray(ctx context.Context, sess *client.RoleSession, playerID int32) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	var summaryParts []string
	anyOK := false

	if playerID > 0 {
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildResearchAddListPacket(playerID), protocol.ActionIDResearchAddList); ok {
			if list, err := protocol.ParseResearchAddListResponse(resp.Payload); err == nil && len(list) > 0 {
				anyOK = true
				var active []protocol.ResearchAddEntry
				for _, r := range list {
					if r.AddValue > 0 {
						active = append(active, r)
					}
				}
				sort.Slice(active, func(i, j int) bool { return active[i].AddValue > active[j].AddValue })
				metrics = append(metrics, web.CultivationMetric{Label: "奇术加成条目", Value: fmt.Sprintf("%d / %d 项生效", len(active), len(list)), Tone: "ok"})
				summaryParts = append(summaryParts, fmt.Sprintf("奇术 %d 项生效", len(active)))
				for idx, r := range active {
					if idx >= 12 {
						break
					}
					rName := protocol.ResearchNames[r.ResearchID]
					if rName == "" {
						rName = fmt.Sprintf("奇术 #%d", r.ResearchID)
					}
					items = append(items, web.CultivationItem{
						Title: rName,
						Badge: fmt.Sprintf("+%d", r.AddValue),
						Tone:  "ok",
					})
				}
			}
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicArrayPanelPacket(sess.LastActionID()), 0x01E60001); ok {
		if ma, err := protocol.ParseMagicArrayPanelResponse(resp.Payload); err == nil && ma != nil {
			anyOK = true
			metrics = append(metrics,
				web.CultivationMetric{Label: "法阵等级", Value: fmt.Sprintf("Lv.%d", ma.Level), Tone: "accent"},
				web.CultivationMetric{Label: "法阵经验", Value: fmt.Sprintf("%d / %d", ma.Exp, ma.MaxExp)},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("法阵 Lv.%d (%d/%d)", ma.Level, ma.Exp, ma.MaxExp))
		}
	}
	if !anyOK {
		return notOpenCard("research_array", "奇术与法阵", "team_shared", "奇术与法阵暂未开放")
	}
	return web.CultivationModuleCard{
		Key:     "research_array",
		Name:    "奇术与法阵",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   "已同步",
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectTactics(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildTacticsInfoPacket(sess.LastActionID()), 0x012B0000)
	if !ok {
		return notOpenCard("tactics", "兵法", "team_shared", "299/0 兵法面板未开放")
	}
	p, err := protocol.ParseTacticsInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("tactics", "兵法", "team_shared", "兵法解析失败")
	}
	return web.CultivationModuleCard{
		Key:     "tactics",
		Name:    "兵法",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("Lv.%d", p.Level),
		Summary: fmt.Sprintf("兵法总等级 Lv.%d（当前经验 %d / %d）", p.Level, p.Exp, p.NextLevelExp),
		Metrics: []web.CultivationMetric{
			{Label: "兵法等级", Value: fmt.Sprintf("Lv.%d", p.Level), Tone: "accent"},
			{Label: "升级经验", Value: fmt.Sprintf("%d / %d", p.Exp, p.NextLevelExp), Tone: "ok"},
		},
	}
}

func (c *RoleDetailController) collectGongfa(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildGongfaMainPanelPacket(), protocol.ActionIDGongfaMainPanel)
	if !ok {
		return notOpenCard("gongfa", "功法", "team_shared", "657/1 功法面板未开放")
	}
	p, err := protocol.ParseGongfaMainPanelResponse(resp.Payload)
	if err != nil {
		return notOpenCard("gongfa", "功法", "team_shared", "功法数据解析失败")
	}
	var items []web.CultivationItem
	var totalLv int32
	activeCnt := 0
	for _, g := range p.Entries {
		if g.Level <= 0 && g.Grade <= 0 {
			continue
		}
		activeCnt++
		totalLv += g.Level
		if len(items) < 12 {
			gName := protocol.GongFaNames[g.ID]
			if gName == "" {
				gName = fmt.Sprintf("功法 #%d", g.ID)
			}
			items = append(items, web.CultivationItem{
				Title: gName,
				Badge: fmt.Sprintf("%d 阶 Lv.%d", g.Grade, g.Level),
				Tone:  "ok",
			})
		}
	}
	return web.CultivationModuleCard{
		Key:     "gongfa",
		Name:    "功法",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("已修 %d 本", activeCnt),
		Summary: fmt.Sprintf("已修炼 %d 本功法（总等级 %d，评分 %d）", activeCnt, totalLv, p.Score),
		Metrics: []web.CultivationMetric{
			{Label: "已修炼功法", Value: fmt.Sprintf("%d 本", activeCnt), Tone: "ok"},
			{Label: "功法总等级", Value: fmt.Sprintf("Lv.%d", totalLv), Tone: "accent"},
			{Label: "功法评分", Value: fmt.Sprintf("%d", p.Score)},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectEudemonsAndGems(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	var summaryParts []string
	anyOK := false

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildEudemonsPanelPacket(), protocol.ActionIDEudemonsPanel); ok {
		if ep, err := protocol.ParseEudemonsPanelResult(resp.Payload); err == nil && ep != nil {
			anyOK = true
			activeMeridians := 0
			for _, m := range ep.Meridians {
				if m.IsActive > 0 {
					activeMeridians++
				}
			}
			metrics = append(metrics,
				web.CultivationMetric{Label: "幻兽经脉", Value: fmt.Sprintf("%d / %d 条激活", activeMeridians, len(ep.Meridians)), Tone: "accent"},
				web.CultivationMetric{Label: "镶嵌宝石总阶", Value: fmt.Sprintf("%d 阶", ep.StoneMaxLevel), Tone: "ok"},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("经脉 %d/%d 激活 · 镶嵌总阶 %d", activeMeridians, len(ep.Meridians), ep.StoneMaxLevel))
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPhantomGemBagPanelPacket(), protocol.ActionIDPhantomGemBagPanel); ok {
		if gems, err := protocol.ParsePhantomGemBagPanelResponse(resp.Payload); err == nil {
			anyOK = true
			inlaid, idle := 0, 0
			stepCount := make(map[int32]int)
			for _, g := range gems {
				if g.MeridiansID > 0 {
					inlaid++
				} else {
					idle++
				}
				stepCount[g.StepID]++
			}
			metrics = append(metrics,
				web.CultivationMetric{Label: "镶嵌 / 闲置宝石", Value: fmt.Sprintf("%d / %d 颗", inlaid, idle)},
			)
			var steps []int32
			for st := range stepCount {
				steps = append(steps, st)
			}
			sort.Slice(steps, func(i, j int) bool { return steps[i] > steps[j] })
			for _, st := range steps {
				items = append(items, web.CultivationItem{
					Title: fmt.Sprintf("%d 阶幻兽宝石", st),
					Badge: fmt.Sprintf("%d 颗", stepCount[st]),
					Tone:  "ok",
				})
			}
		}
	}
	if !anyOK {
		return notOpenCard("eudemons", "山海幻兽与宝石", "team_shared", "693/0 山海幻兽未开放")
	}
	return web.CultivationModuleCard{
		Key:     "eudemons",
		Name:    "山海幻兽与宝石",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   "已开放",
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectSoulAbyss(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSoulAbyssPanelPacket(), protocol.ActionIDSoulAbyssPanel)
	if !ok {
		return notOpenCard("soul_abyss", "灵结之渊", "team_assign", "615/0 灵结之渊未开放（需 215 级成圣）")
	}
	p, err := protocol.ParseSoulAbyssPanelResponse(resp.Payload)
	if err != nil {
		return notOpenCard("soul_abyss", "灵结之渊", "team_assign", "灵结之渊解析失败")
	}
	sort.Slice(p.Souls, func(i, j int) bool { return p.Souls[i].SoulType < p.Souls[j].SoulType })
	var items []web.CultivationItem
	for _, s := range p.Souls {
		var boundNames []string
		for _, r := range s.Roles {
			if r.RoleID <= 0 {
				continue
			}
			nm := c.roleTypeName(r.RoleID)
			if nm != "" {
				boundNames = append(boundNames, nm)
			}
		}
		detail := "未绑定伙伴"
		if len(boundNames) > 0 {
			detail = "绑定：" + strings.Join(boundNames, " ↔ ")
		}
		if s.SoulSkillID > 0 {
			detail += fmt.Sprintf(" · 技能 #%d", s.SoulSkillID)
		}
		sName := protocol.SoulAbyssTypeNames[s.SoulType]
		if sName == "" {
			sName = fmt.Sprintf("灵契 #%d", s.SoulType)
		}
		tone := "accent"
		if len(boundNames) == 0 && s.SoulLevel == 0 {
			tone = "muted"
		}
		items = append(items, web.CultivationItem{
			Title:  sName,
			Badge:  fmt.Sprintf("Lv.%d", s.SoulLevel),
			Detail: detail,
			Tone:   tone,
		})
	}
	return web.CultivationModuleCard{
		Key:     "soul_abyss",
		Name:    "灵结之渊",
		Group:   "team_assign",
		Status:  "ok",
		Badge:   fmt.Sprintf("地灵 Lv.%d", p.EarthLevel),
		Summary: fmt.Sprintf("地灵总等级 Lv.%d（%d 组灵契），文书残章 %d，龙脉结晶 %d", p.EarthLevel, len(p.Souls), p.BookChapter, p.JieJing),
		Metrics: []web.CultivationMetric{
			{Label: "地灵等级", Value: fmt.Sprintf("Lv.%d", p.EarthLevel), Tone: "accent"},
			{Label: "灵契组数", Value: fmt.Sprintf("%d 组", len(p.Souls)), Tone: "ok"},
			{Label: "文书残章", Value: fmt.Sprintf("%d", p.BookChapter)},
			{Label: "龙脉结晶", Value: fmt.Sprintf("%d", p.JieJing)},
		},
		Items: items,
	}
}


// ═══════════════════════════════════════════════════════════════════════════
// 解耦后的纯单角色切片 & 全队共享 / 穿戴分配采集方法
// ═══════════════════════════════════════════════════════════════════════════

func lingCaiPillColor(typeSign string) string {
	switch typeSign {
	case "fujin":
		return "gold"
	case "miyin":
		return "blue"
	case "chitong":
		return "orange"
	default:
		return "muted"
	}
}

// collectSantWeaponRoleOnly 展示当前角色的「圣器」完整养成状态：
//   - 每件圣器的等级（如十阶5级）基础属性、星级（1~6星）百分比加成属性、嵌灵灵材属性；
//   - 属性加成汇总：6件同星圣器先攻值加成、嵌灵灵材全属性百分比加成（赤铜9/秘银12/浮金15）、36件圣器总等级抵御加成。
func (c *RoleDetailController) collectSantWeaponRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID, artifactLv, artifactStage int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSantWeaponInfoPacket(sess.LastActionID()), 0x01180000)
	if !ok {
		return notOpenCard("sant_weapon", "圣器", "equip", "280/0 圣器系统暂未开放或无回包")
	}
	panel, err := protocol.ParseSantWeaponInfoResponse(resp.Payload)
	if err != nil || panel == nil {
		return notOpenCard("sant_weapon", "圣器", "equip", "圣器数据解析失败")
	}

	totalAccountWeapons := len(panel.PackageWeapons)
	var roleWeapons []protocol.SantWeapon
	for _, r := range panel.Roles {
		totalAccountWeapons += len(r.Weapons)
		if r.PlayerRoleID == playerRoleID {
			roleWeapons = append([]protocol.SantWeapon(nil), r.Weapons...)
		}
	}

	// 按官方部位顺序排列：法冠(1) -> 武器(2) -> 法袍(3) -> 护符(4) -> 战靴(5) -> 魂器(6)
	sort.Slice(roleWeapons, func(i, j int) bool {
		mi, oki := protocol.SantWeaponCatalog[roleWeapons[i].ItemID]
		mj, okj := protocol.SantWeaponCatalog[roleWeapons[j].ItemID]
		if oki && okj && mi.PartSeq != mj.PartSeq {
			return mi.PartSeq < mj.PartSeq
		}
		return roleWeapons[i].GridID < roleWeapons[j].GridID
	})

	var totalRoleLv int32
	var items []web.CultivationItem
	for idx, w := range roleWeapons {
		totalRoleLv += w.Level
		wName := protocol.SantWeaponNames[w.ItemID]
		partName := ""
		if meta, ok := protocol.SantWeaponCatalog[w.ItemID]; ok {
			wName = meta.Name
			partName = meta.PartName
		}
		if wName == "" {
			wName = fmt.Sprintf("圣器 #%d", idx+1)
		}

		lvName, baseAttrList := protocol.SantWeaponLevelAttrs(w.ItemID, w.Level, w.StarLevel)
		addition := protocol.SantWeaponStarAddition(w.StarLevel)

		subtitle := lvName
		if partName != "" {
			subtitle = fmt.Sprintf("%s · %s", partName, lvName)
		}
		badge := "0 星"
		if w.StarLevel > 0 {
			badge = fmt.Sprintf("%d 星 (+%d%%)", w.StarLevel, addition)
		}

		baseLabel := "基础属性"
		if w.StarLevel > 0 {
			baseLabel = fmt.Sprintf("基础与%d星加成", w.StarLevel)
		}
		var baseAttrs []string
		var plainAttrs []string
		for _, a := range baseAttrList {
			txt := fmt.Sprintf("%s +%d", a.Name, a.Base)
			if a.StarBonus > 0 {
				txt = fmt.Sprintf("%s +%d (+%d)", a.Name, a.Base, a.StarBonus)
			}
			baseAttrs = append(baseAttrs, txt)
			plainAttrs = append(plainAttrs, txt)
		}

		// 嵌灵灵材明细（按孔位排序）
		lcs := append([]protocol.SantWeaponLingCai(nil), w.LingCais...)
		sort.Slice(lcs, func(i, j int) bool { return lcs[i].Position < lcs[j].Position })
		var lingPills []web.CultivationAttrPill
		for _, lc := range lcs {
			if lm, ok := protocol.LingCaiCatalog[lc.LingCaiID]; ok {
				txt := fmt.Sprintf("%s +%d", lm.AttrName, lm.DisplayVal)
				lingPills = append(lingPills, web.CultivationAttrPill{
					Text:       txt,
					Color:      lingCaiPillColor(lm.TypeSign),
					ColorLabel: lm.TypeName,
					IsMax:      lm.TypeSign == "fujin",
					Hint:       fmt.Sprintf("嵌灵孔 %d · %s（%s灵材）", lc.Position, lm.Name, lm.TypeName),
				})
				plainAttrs = append(plainAttrs, lm.TypeName+" "+txt)
			} else if lc.LingCaiID > 0 {
				txt := fmt.Sprintf("灵材 #%d", lc.LingCaiID)
				lingPills = append(lingPills, web.CultivationAttrPill{
					Text:  txt,
					Color: "muted",
					Hint:  fmt.Sprintf("嵌灵孔 %d", lc.Position),
				})
				plainAttrs = append(plainAttrs, txt)
			}
		}
		emptyLingHint := ""
		if len(lingPills) == 0 {
			emptyLingHint = "未嵌灵"
		}

		items = append(items, web.CultivationItem{
			Title:              wName,
			Subtitle:           subtitle,
			Badge:              badge,
			BaseAttrsLabel:     baseLabel,
			BaseAttrs:          baseAttrs,
			Attrs:              plainAttrs,
			AttrPillsLabel:     "嵌灵属性",
			AttrPills:          lingPills,
			AttrPillsEmptyHint: emptyLingHint,
			Quality:            5,
			Tone:               "warn",
		})
	}

	// 计算三大官方属性加成
	starSuite := protocol.EvalSantWeaponStarSuite(roleWeapons)
	lingSuite := protocol.EvalSantWeaponLingCaiSuite(roleWeapons)
	antiEffect, antiProb := int32(0), int32(0)
	if totalAccountWeapons >= 36 && totalRoleLv > 0 {
		antiEffect, antiProb = protocol.SantWeaponTotalLevelAddon(totalRoleLv)
	}

	var bonusPills []web.CultivationAttrPill
	var bonusBadges []string
	// 1. 6件同星圣器先攻值加成
	if starSuite.ActiveStar > 0 {
		bonusBadges = append(bonusBadges, fmt.Sprintf("先攻 +%d", starSuite.ActiveFirstAtk))
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       fmt.Sprintf("6件%d星圣器 (6/6)：先攻值 +%d", starSuite.ActiveStar, starSuite.ActiveFirstAtk),
			Color:      "orange",
			ColorLabel: "先攻",
			IsMax:      starSuite.ActiveStar >= 6,
			Hint:       "星级套装先攻加成（满档：6件6星圣器提供 +5000 先攻）",
		})
	}
	if starSuite.NextStar > 0 {
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       fmt.Sprintf("下一档 6件%d星圣器 (%d/6)：先攻值 +%d", starSuite.NextStar, starSuite.NextCount, starSuite.NextFirstAtk),
			Color:      "muted",
			ColorLabel: "未达",
		})
	}
	// 2. 嵌灵灵材全属性百分比加成
	if lingSuite.ActivePercent > 0 {
		bonusBadges = append(bonusBadges, fmt.Sprintf("全属性 +%d%%", lingSuite.ActivePercent))
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       lingSuite.ActiveLabel,
			Color:      "gold",
			ColorLabel: "全属性",
			IsMax:      lingSuite.ActivePercent >= 5,
			Hint:       fmt.Sprintf("当前嵌灵：浮金 %d · 秘银 %d · 赤铜 %d（共 %d 颗）", lingSuite.FuJinCount, lingSuite.MiYinCount, lingSuite.ChiTongCount, lingSuite.TotalCount),
		})
	}
	if lingSuite.NextPercent > 0 {
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       fmt.Sprintf("下一档 %d件%s (%d/%d)：全属性 +%d%%", lingSuite.NextNeed, lingSuite.NextLabel, lingSuite.NextCount, lingSuite.NextNeed, lingSuite.NextPercent),
			Color:      "muted",
			ColorLabel: "未达",
			Hint:       fmt.Sprintf("当前嵌灵：浮金 %d · 秘银 %d · 赤铜 %d（共 %d 颗）", lingSuite.FuJinCount, lingSuite.MiYinCount, lingSuite.ChiTongCount, lingSuite.TotalCount),
		})
	}
	// 3. 36件圣器总等级抵御加成
	if totalAccountWeapons >= 36 && (antiEffect > 0 || antiProb > 0) {
		bonusBadges = append(bonusBadges, fmt.Sprintf("抵御 +%d", antiEffect))
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       fmt.Sprintf("36件圣器达成（总Lv.%d）：抵御等级 +%d、抵御概率 +%d", totalRoleLv, antiEffect, antiProb),
			Color:      "purple",
			ColorLabel: "抵御",
			IsMax:      totalRoleLv >= 300,
			Hint:       fmt.Sprintf("全号圣器共 %d 件（需集齐 36 件激活，按本角色圣器总等级提升）", totalAccountWeapons),
		})
	} else {
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       fmt.Sprintf("集齐36件圣器激活抵御 (%d/36)", totalAccountWeapons),
			Color:      "muted",
			ColorLabel: "未达",
			Hint:       "全号（所有角色已穿戴 + 圣器背包）集齐 36 件圣器后激活抵御等级与抵御概率",
		})
	}

	bonusSectionBadge := "未激活"
	if len(bonusBadges) > 0 {
		bonusSectionBadge = strings.Join(bonusBadges, " · ")
	}
	subSections := []web.CultivationSubSection{
		{
			Title:   "属性加成",
			Badge:   bonusSectionBadge,
			Summary: fmt.Sprintf("本角色已嵌灵 %d 颗（浮金 %d · 秘银 %d · 赤铜 %d），全号圣器 %d 件", lingSuite.TotalCount, lingSuite.FuJinCount, lingSuite.MiYinCount, lingSuite.ChiTongCount, totalAccountWeapons),
			Pills:   bonusPills,
		},
	}

	firstAtkVal := "未激活"
	firstAtkTone := "muted"
	if starSuite.ActiveFirstAtk > 0 {
		firstAtkVal = fmt.Sprintf("+%d", starSuite.ActiveFirstAtk)
		firstAtkTone = "warn"
	}
	allAttrVal := "未激活"
	allAttrTone := "muted"
	if lingSuite.ActivePercent > 0 {
		allAttrVal = fmt.Sprintf("+%d%%", lingSuite.ActivePercent)
		allAttrTone = "ok"
	}
	metrics := []web.CultivationMetric{
		{Label: "当前佩戴", Value: fmt.Sprintf("%d 件", len(roleWeapons)), Tone: "warn"},
		{Label: "圣器总等级", Value: fmt.Sprintf("%d 级", totalRoleLv), Tone: "accent"},
		{Label: "星级先攻", Value: firstAtkVal, Tone: firstAtkTone},
		{Label: "嵌灵全属性", Value: allAttrVal, Tone: allAttrTone},
	}
	if totalAccountWeapons >= 36 && antiEffect > 0 {
		metrics = append(metrics, web.CultivationMetric{
			Label: "36件抵御", Value: fmt.Sprintf("+%d / +%d", antiEffect, antiProb), Tone: "accent",
		})
	}

	summary := fmt.Sprintf("佩戴 %d 件圣器（总 %d 级），星级先攻 %s，嵌灵全属性 %s", len(roleWeapons), totalRoleLv, firstAtkVal, allAttrVal)
	if len(roleWeapons) == 0 {
		summary = fmt.Sprintf("当前角色尚未佩戴圣器（全号圣器 %d 件，玄铁 %d，炼器精华 %d）", totalAccountWeapons, panel.XuanTie, panel.JingHua)
	}

	return web.CultivationModuleCard{
		Key:         "sant_weapon",
		Name:        "圣器",
		Group:       "equip",
		Status:      "ok",
		Badge:       fmt.Sprintf("佩戴 %d 件", len(roleWeapons)),
		Summary:     summary,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
	}
}

// collectFiveElementsRoleOnly 仅展示当前角色自己的五行之灵等级与 5 颗灵石（全队五行盘已拆至全队系统）。
func (c *RoleDetailController) collectFiveElementsRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleFiveElementsPacket(playerRoleID), protocol.ActionIDRoleFiveElements)
	if !ok {
		return notOpenCard("five_elements", "五行之灵", "inner", "168/1 五行之灵未开放")
	}
	fe, err := protocol.ParseRoleFiveElementsResponse(resp.Payload)
	if err != nil || fe == nil {
		return notOpenCard("five_elements", "五行之灵", "inner", "五行之灵数据解析失败")
	}
	var items []web.CultivationItem
	for _, eq := range fe.Equips {
		name, propID, qual := c.fiveElementMeta(eq.ItemID)
		slotNum := int(eq.Pos)
		if slotNum > 100 {
			slotNum -= 100
		}
		sub := fmt.Sprintf("槽位 %d", slotNum)
		if propID > 0 {
			sub = protocol.FiveElementName(propID) + "系 · " + sub
		}
		items = append(items, web.CultivationItem{
			Title:    name,
			Subtitle: sub,
			Badge:    protocol.FiveElementName(propID) + "灵",
			Detail:   fmt.Sprintf("已装备五行灵石（部位 #%d）", slotNum),
			Quality:  qual,
		})
	}
	return web.CultivationModuleCard{
		Key:     "five_elements",
		Name:    "五行之灵",
		Group:   "inner",
		Status:  "ok",
		Badge:   fmt.Sprintf("Lv.%d", fe.NowLevel),
		Summary: fmt.Sprintf("五行之灵 Lv.%d（经验 %d/%d，已装备 %d 颗灵石）", fe.NowLevel, fe.NowExp, fe.TotalExp, len(fe.Equips)),
		Metrics: []web.CultivationMetric{
			{Label: "五行等级", Value: fmt.Sprintf("Lv.%d", fe.NowLevel), Tone: "accent"},
			{Label: "当前经验", Value: fmt.Sprintf("%d / %d", fe.NowExp, fe.TotalExp)},
			{Label: "佩戴灵石", Value: fmt.Sprintf("%d 颗", len(fe.Equips)), Tone: "ok"},
		},
		Items: items,
	}
}

// collectBloodlineRoleOnly 仅展示当前角色自己佩戴的那一条血脉（全队分配表见全队系统）。
func (c *RoleDetailController) collectBloodlineRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32) web.CultivationModuleCard {
	var panel *protocol.BloodlineFullPanel
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBloodlineInfoPacket(sess.LastActionID()), 0x00740000); ok {
		if parsed, err := protocol.ParseBloodlinePanelFull(resp.Payload); err == nil {
			panel = parsed
		}
	}
	var roleBloodLv int32 = -1
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSimpleDetailInfoPacket(protocol.ActionIDBloodlineDetail), protocol.ActionIDBloodlineDetail); ok {
		if list, err := protocol.ParseRoleLevelListResponse(resp.Payload); err == nil {
			for _, e := range list {
				if e.RoleID == gameRoleID {
					roleBloodLv = e.Level
					break
				}
			}
		}
	}
	if panel == nil && roleBloodLv < 0 {
		return notOpenCard("bloodline", "血脉与血魄", "inner", "116/0 血脉面板未开放或无回包")
	}

	var cur *protocol.BloodlineFullEntry
	if panel != nil {
		for idx := range panel.Entries {
			if panel.Entries[idx].EquipPlayerRoleID == playerRoleID {
				cp := panel.Entries[idx]
				cur = &cp
				break
			}
		}
	}
	if cur != nil {
		metrics := []web.CultivationMetric{
			{Label: "血脉等级", Value: fmt.Sprintf("Lv.%d", cur.Level), Tone: "accent"},
			{Label: "四圣兽点数", Value: fmt.Sprintf("青龙%d / 白虎%d / 朱雀%d / 玄武%d", cur.QingLongPoint, cur.BaiHuPoint, cur.ZhuQuePoint, cur.XuanWuPoint), Tone: "ok"},
		}
		summary := fmt.Sprintf("已佩戴血脉 Lv.%d（青龙 %d · 白虎 %d · 朱雀 %d · 玄武 %d）",
			cur.Level, cur.QingLongPoint, cur.BaiHuPoint, cur.ZhuQuePoint, cur.XuanWuPoint)
		if cur.TwoStageLv > 0 {
			metrics = append(metrics, web.CultivationMetric{Label: "二段血魄", Value: fmt.Sprintf("Lv.%d", cur.TwoStageLv), Tone: "warn"})
			summary += fmt.Sprintf(" · 血魄 Lv.%d", cur.TwoStageLv)
		}
		return web.CultivationModuleCard{
			Key:     "bloodline",
			Name:    "血脉与血魄",
			Group:   "inner",
			Status:  "ok",
			Badge:   fmt.Sprintf("Lv.%d", cur.Level),
			Summary: summary,
			Metrics: metrics,
		}
	}
	if roleBloodLv > 0 {
		return web.CultivationModuleCard{
			Key:     "bloodline",
			Name:    "血脉与血魄",
			Group:   "inner",
			Status:  "ok",
			Badge:   fmt.Sprintf("Lv.%d", roleBloodLv),
			Summary: fmt.Sprintf("当前角色血脉等级 Lv.%d", roleBloodLv),
			Metrics: []web.CultivationMetric{{Label: "血脉等级", Value: fmt.Sprintf("Lv.%d", roleBloodLv), Tone: "accent"}},
		}
	}
	return web.CultivationModuleCard{
		Key:     "bloodline",
		Name:    "血脉与血魄",
		Group:   "inner",
		Status:  "ok",
		Badge:   "未佩戴",
		Summary: "当前角色暂未佩戴血脉（全队分配见「全队系统」）",
	}
}

// collectGoldenDanRoleOnly 仅展示当前角色自己佩戴的金丹（全队金丹分配表见全队系统）。
func (c *RoleDetailController) collectGoldenDanRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32) web.CultivationModuleCard {
	var dans []protocol.GoldenDanEntry
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildGoldenDanListPacket(), protocol.ActionIDGoldenDanList); ok {
		if parsed, err := protocol.ParseGoldenDanListResponse(resp.Payload); err == nil {
			dans = parsed
		}
	}
	var roleDanLv int32 = -1
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSimpleDetailInfoPacket(protocol.ActionIDGoldenDanDetail), protocol.ActionIDGoldenDanDetail); ok {
		if list, err := protocol.ParseRoleLevelListResponse(resp.Payload); err == nil {
			for _, e := range list {
				if e.RoleID == gameRoleID {
					roleDanLv = e.Level
					break
				}
			}
		}
	}
	if len(dans) == 0 && roleDanLv < 0 {
		return notOpenCard("golden_dan", "金丹", "inner", "139/0 金丹面板未开放或暂无金丹")
	}

	var items []web.CultivationItem
	var summaryNames []string
	for _, d := range dans {
		if d.PlayerRoleID != playerRoleID {
			continue
		}
		danName := protocol.GoldDanNames[d.DanID]
		if danName == "" {
			danName = fmt.Sprintf("金丹 %d 级", d.DanID)
		}
		stageTag := "普通"
		if d.Height > 0 {
			stageTag = fmt.Sprintf("高阶 %d", d.Height)
		}
		summaryNames = append(summaryNames, fmt.Sprintf("%s（%s）", danName, stageTag))
		items = append(items, web.CultivationItem{
			Title:   danName,
			Badge:   stageTag,
			Detail:  fmt.Sprintf("已佩戴 · %s（%s）", danName, stageTag),
			Tone:    "warn",
			Quality: 5,
		})
	}
	if len(items) == 0 {
		return web.CultivationModuleCard{
			Key:     "golden_dan",
			Name:    "金丹",
			Group:   "inner",
			Status:  "ok",
			Badge:   "未佩戴",
			Summary: "当前角色暂未佩戴金丹（全队金丹分配见「全队系统」）",
		}
	}
	badge := items[0].Badge
	if len(items) > 1 {
		badge = fmt.Sprintf("佩戴 %d 颗", len(items))
	}
	return web.CultivationModuleCard{
		Key:     "golden_dan",
		Name:    "金丹",
		Group:   "inner",
		Status:  "ok",
		Badge:   badge,
		Summary: "当前角色佩戴：" + strings.Join(summaryNames, "、"),
		Metrics: []web.CultivationMetric{
			{Label: "佩戴金丹", Value: items[0].Title, Tone: "accent"},
			{Label: "品阶", Value: items[0].Badge, Tone: "warn"},
		},
		Items: items,
	}
}

// collectMagicWeaponRoleOnly 从 273/0 透射出当前角色自己佩戴的御宝与法宝。
func (c *RoleDetailController) collectMagicWeaponRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicWeaponInfoPacket(), protocol.ActionIDMagicWeaponInfo)
	if !ok {
		return notOpenCard("role_magic_weapon", "法宝与御宝", "inner", "273/0 法宝面板未开放")
	}
	p, err := protocol.ParseMagicWeaponInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("role_magic_weapon", "法宝与御宝", "inner", "法宝数据解析失败")
	}
	for _, rw := range p.RoleWeapons {
		if rw.PlayerRoleID != playerRoleID {
			continue
		}
		var names []string
		for _, wid := range rw.WeaponIDs {
			nm := protocol.MagicWeaponNames[wid]
			if nm == "" {
				nm = fmt.Sprintf("法宝 #%d", wid)
			}
			names = append(names, nm)
		}
		metrics := []web.CultivationMetric{
			{Label: "御宝等级", Value: fmt.Sprintf("Lv.%d", rw.MagicLevel), Tone: "accent"},
			{Label: "装配法宝", Value: fmt.Sprintf("%d 件", len(names)), Tone: "ok"},
		}
		if rw.StoneLevel > 0 {
			metrics = append(metrics, web.CultivationMetric{Label: "御宝灵石", Value: fmt.Sprintf("Lv.%d", rw.StoneLevel)})
		}
		var items []web.CultivationItem
		for idx, nm := range names {
			items = append(items, web.CultivationItem{
				Title:   nm,
				Badge:   fmt.Sprintf("法宝 #%d", idx+1),
				Tone:    "accent",
				Quality: 5,
			})
		}
		summary := fmt.Sprintf("御宝 Lv.%d，已装配 %d 件法宝", rw.MagicLevel, len(names))
		if len(names) > 0 {
			summary += "：" + strings.Join(names, " / ")
		}
		if rw.StoneLevel > 0 {
			summary += fmt.Sprintf(" · 灵石 Lv.%d", rw.StoneLevel)
		}
		return web.CultivationModuleCard{
			Key:     "role_magic_weapon",
			Name:    "法宝与御宝",
			Group:   "inner",
			Status:  "ok",
			Badge:   fmt.Sprintf("御宝 Lv.%d", rw.MagicLevel),
			Summary: summary,
			Metrics: metrics,
			Items:   items,
		}
	}
	return web.CultivationModuleCard{
		Key:     "role_magic_weapon",
		Name:    "法宝与御宝",
		Group:   "inner",
		Status:  "ok",
		Badge:   "未装配",
		Summary: "当前角色暂未装配御宝（全队法宝分配见「全队系统」）",
	}
}

// collectAwakeSoulRoleOnly 仅展示本角色仙魂阶位与觉醒元神，不混入“全号 86 名伙伴”噪音。
func (c *RoleDetailController) collectAwakeSoulRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var summaryParts []string
	anyOK := false

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerSoulListPacket(), protocol.ActionIDPartnerSoulList); ok {
		if list, err := protocol.ParsePartnerSoulListResponse(resp.Payload); err == nil {
			for _, e := range list {
				if e.PlayerRoleID == playerRoleID {
					anyOK = true
					metrics = append(metrics, web.CultivationMetric{Label: "本角色仙魂", Value: fmt.Sprintf("阶位 %d", e.Field2), Tone: "accent"})
					summaryParts = append(summaryParts, fmt.Sprintf("仙魂阶位 %d", e.Field2))
					break
				}
			}
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleAwakeSoulPanelPacket(), protocol.ActionIDRoleAwakeSoulPanel); ok {
		if p, err := protocol.ParseRoleAwakeSoulPanelResponse(resp.Payload); err == nil && p != nil {
			anyOK = true
			metrics = append(metrics,
				web.CultivationMetric{Label: "觉醒元神", Value: fmt.Sprintf("%d 阶 · Lv.%d", p.Advanced, p.MaxLevel), Tone: "accent"},
				web.CultivationMetric{Label: "神意 / 破元", Value: fmt.Sprintf("%d / %d", p.ShenYiNum, p.PoYuanNum)},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("觉醒元神 %d 阶 Lv.%d", p.Advanced, p.MaxLevel))
		}
	}
	if !anyOK {
		return notOpenCard("awake_soul", "仙魂与觉醒元神", "advanced", "仙魂与觉醒元神暂未开放")
	}
	return web.CultivationModuleCard{
		Key:     "awake_soul",
		Name:    "仙魂与觉醒元神",
		Group:   "advanced",
		Status:  "ok",
		Badge:   "已开启",
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
	}
}

// collectFiveElementsDiskTeam 全队共享五行盘（532/0）。
func (c *RoleDetailController) collectFiveElementsDiskTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsDiskInfoPacket(), protocol.ActionIDFiveElementsDiskInfo)
	if !ok {
		return notOpenCard("five_elements_plate", "五行盘", "team_shared", "532/0 五行盘未开放")
	}
	disk, err := protocol.ParseFiveElementsDiskResponse(resp.Payload)
	if err != nil || disk == nil || len(disk.Disks) == 0 {
		return notOpenCard("five_elements_plate", "五行盘", "team_shared", "五行盘暂无数据")
	}
	var sumParts []string
	var totalLv int32
	var items []web.CultivationItem
	for _, d := range disk.Disks {
		elem := protocol.FiveElementName(int(d.PropertyID))
		totalLv += int32(d.DiskLevel)
		sumParts = append(sumParts, fmt.Sprintf("%sLv.%d", elem, d.DiskLevel))
		items = append(items, web.CultivationItem{
			Title:   fmt.Sprintf("%s系五行盘", elem),
			Badge:   fmt.Sprintf("Lv.%d/%d", d.DiskLevel, d.MaxLevel),
			Detail:  fmt.Sprintf("当前经验 %d", d.NowExp),
			Tone:    "accent",
			Quality: 4,
		})
	}
	return web.CultivationModuleCard{
		Key:     "five_elements_plate",
		Name:    "五行盘",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("总 Lv.%d", totalLv),
		Summary: "全队共鸣五行盘：" + strings.Join(sumParts, " · "),
		Metrics: []web.CultivationMetric{
			{Label: "五行盘总等级", Value: fmt.Sprintf("Lv.%d", totalLv), Tone: "accent"},
			{Label: "已开启元素", Value: fmt.Sprintf("%d 系", len(disk.Disks)), Tone: "ok"},
		},
		Items: items,
	}
}

// collectArmorRefineTeam 全账号护甲淬炼与玄铁/精华材料总览（512/0 + 280/0）。
func (c *RoleDetailController) collectArmorRefineTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	var metrics []web.CultivationMetric
	var sumParts []string
	anyOK := false
	badge := "已同步"

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildArmorRefineInfoPacket(), protocol.ActionIDArmorRefineInfo); ok {
		if ar, err := protocol.ParseArmorRefineInfoResponse(resp.Payload); err == nil && ar != nil {
			anyOK = true
			badge = fmt.Sprintf("总 Lv.%d", ar.Level)
			metrics = append(metrics,
				web.CultivationMetric{Label: "护甲淬炼总等级", Value: fmt.Sprintf("Lv.%d", ar.Level), Tone: "accent"},
				web.CultivationMetric{Label: "淬炼石", Value: fmt.Sprintf("%d / %d", ar.RefineStoneNum, ar.NeedRefineStoneNum)},
				web.CultivationMetric{Label: "已淬炼角色", Value: fmt.Sprintf("%d 名", len(ar.RoleLevels)), Tone: "ok"},
			)
			sumParts = append(sumParts, fmt.Sprintf("护甲淬炼总 Lv.%d（淬炼石 %d/%d）", ar.Level, ar.RefineStoneNum, ar.NeedRefineStoneNum))
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildSantWeaponInfoPacket(sess.LastActionID()), 0x01180000); ok {
		if panel, err := protocol.ParseSantWeaponInfoResponse(resp.Payload); err == nil && panel != nil {
			anyOK = true
			metrics = append(metrics, web.CultivationMetric{Label: "神兵玄铁 / 精华", Value: fmt.Sprintf("%d / %d", panel.XuanTie, panel.JingHua)})
			sumParts = append(sumParts, fmt.Sprintf("玄铁 %d · 精华 %d", panel.XuanTie, panel.JingHua))
		}
	}
	if !anyOK {
		return notOpenCard("armor_refine_team", "护甲淬炼与圣器材料", "team_shared", "512/0 护甲淬炼未开放")
	}
	return web.CultivationModuleCard{
		Key:     "armor_refine_team",
		Name:    "护甲淬炼与圣器材料",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   badge,
		Summary: strings.Join(sumParts, " · "),
		Metrics: metrics,
	}
}

// collectSpecialEffectTeam 全账号特效与轮回技能（275/0）。
func (c *RoleDetailController) collectSpecialEffectTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	card := c.collectSpecialEffect(ctx, sess)
	card.Group = "team_shared"
	return card
}

// collectBloodlineTeamAssign 全队血脉穿戴分配总览（116/0）。
func (c *RoleDetailController) collectBloodlineTeamAssign(ctx context.Context, sess *client.RoleSession, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBloodlineInfoPacket(sess.LastActionID()), 0x00740000)
	if !ok {
		return notOpenCard("bloodline_assign", "血脉分配", "team_assign", "116/0 血脉面板未开放或无回包")
	}
	panel, err := protocol.ParseBloodlinePanelFull(resp.Payload)
	if err != nil || panel == nil {
		return notOpenCard("bloodline_assign", "血脉分配", "team_assign", "血脉数据解析失败")
	}
	partnerNames := make(map[int32]string, len(partners))
	for _, p := range partners {
		partnerNames[p.PlayerRoleID] = p.Name
	}
	var items []web.CultivationItem
	var maxLv int32
	equippedCnt := 0
	for idx, bl := range panel.Entries {
		if bl.Level > maxLv {
			maxLv = bl.Level
		}
		wearer := "未装备"
		tone := "muted"
		if bl.EquipPlayerRoleID > 0 {
			equippedCnt++
			tone = "ok"
			if nm, ok := partnerNames[bl.EquipPlayerRoleID]; ok && nm != "" {
				wearer = "佩戴：" + nm
			} else if rid := panel.RoleIDs[bl.EquipPlayerRoleID]; rid > 0 {
				wearer = "佩戴：" + c.roleTypeName(rid)
			} else {
				wearer = fmt.Sprintf("佩戴：角色 #%d", bl.EquipPlayerRoleID)
			}
		}
		detail := fmt.Sprintf("青龙 %d · 白虎 %d · 朱雀 %d · 玄武 %d", bl.QingLongPoint, bl.BaiHuPoint, bl.ZhuQuePoint, bl.XuanWuPoint)
		if bl.TwoStageLv > 0 {
			detail += fmt.Sprintf(" · 血魄 Lv.%d", bl.TwoStageLv)
		}
		items = append(items, web.CultivationItem{
			Title:    fmt.Sprintf("血脉 #%d", idx+1),
			Subtitle: wearer,
			Badge:    fmt.Sprintf("Lv.%d", bl.Level),
			Detail:   detail,
			Tone:     tone,
			Quality:  5,
		})
	}
	return web.CultivationModuleCard{
		Key:     "bloodline_assign",
		Name:    "血脉分配",
		Group:   "team_assign",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 条 · 最高 Lv.%d", len(items), maxLv),
		Summary: fmt.Sprintf("全号共 %d 条血脉（已佩戴 %d 条），最高 Lv.%d", len(items), equippedCnt, maxLv),
		Metrics: []web.CultivationMetric{
			{Label: "全号血脉", Value: fmt.Sprintf("%d 条", len(items)), Tone: "ok"},
			{Label: "已佩戴", Value: fmt.Sprintf("%d 条", equippedCnt), Tone: "accent"},
			{Label: "最高等级", Value: fmt.Sprintf("Lv.%d", maxLv)},
		},
		Items: items,
	}
}

// collectGoldenDanTeamAssign 全队金丹穿戴分配总览（139/0）。
func (c *RoleDetailController) collectGoldenDanTeamAssign(ctx context.Context, sess *client.RoleSession, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildGoldenDanListPacket(), protocol.ActionIDGoldenDanList)
	if !ok {
		return notOpenCard("golden_dan_assign", "金丹分配", "team_assign", "139/0 金丹面板未开放或暂无金丹")
	}
	dans, err := protocol.ParseGoldenDanListResponse(resp.Payload)
	if err != nil || len(dans) == 0 {
		return notOpenCard("golden_dan_assign", "金丹分配", "team_assign", "暂无金丹数据")
	}
	partnerNames := make(map[int32]string, len(partners))
	for _, p := range partners {
		partnerNames[p.PlayerRoleID] = p.Name
	}
	var items []web.CultivationItem
	equippedCnt := 0
	for _, d := range dans {
		wearer := "背包闲置"
		tone := "muted"
		if d.PlayerRoleID > 0 {
			equippedCnt++
			tone = "ok"
			if nm, ok := partnerNames[d.PlayerRoleID]; ok && nm != "" {
				wearer = "佩戴：" + nm
			} else {
				wearer = fmt.Sprintf("佩戴：角色 #%d", d.PlayerRoleID)
			}
		}
		danName := protocol.GoldDanNames[d.DanID]
		if danName == "" {
			danName = fmt.Sprintf("金丹 %d 级", d.DanID)
		}
		stageTag := "普通"
		if d.Height > 0 {
			stageTag = fmt.Sprintf("高阶 %d", d.Height)
			tone = "warn"
		}
		items = append(items, web.CultivationItem{
			Title:    danName,
			Subtitle: wearer,
			Badge:    stageTag,
			Detail:   fmt.Sprintf("%s（%s）", danName, stageTag),
			Tone:     tone,
			Quality:  5,
		})
	}
	return web.CultivationModuleCard{
		Key:     "golden_dan_assign",
		Name:    "金丹分配",
		Group:   "team_assign",
		Status:  "ok",
		Badge:   fmt.Sprintf("共 %d 颗", len(dans)),
		Summary: fmt.Sprintf("全号共有 %d 颗金丹（已佩戴 %d 颗，闲置 %d 颗）", len(dans), equippedCnt, len(dans)-equippedCnt),
		Metrics: []web.CultivationMetric{
			{Label: "全号金丹", Value: fmt.Sprintf("%d 颗", len(dans)), Tone: "ok"},
			{Label: "已佩戴", Value: fmt.Sprintf("%d 颗", equippedCnt), Tone: "accent"},
			{Label: "背包闲置", Value: fmt.Sprintf("%d 颗", len(dans)-equippedCnt)},
		},
		Items: items,
	}
}

// collectDestinySwordTeam 全队飞剑与剑意（842/1）。
func (c *RoleDetailController) collectDestinySwordTeam(ctx context.Context, sess *client.RoleSession, mainPRID int32) web.CultivationModuleCard {
	card := c.collectDestinySword(ctx, sess, mainPRID)
	card.Group = "team_assign"
	return card
}
