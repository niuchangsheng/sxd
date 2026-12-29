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
	flightKey := fmt.Sprintf("%s:%d", roleID, requestedPlayerRoleID)
	return c.cultivationFlight.do(ctx, flightKey, func(runCtx context.Context) (*web.RoleCultivationSnapshot, error) {
		return c.fetchRoleCultivationLive(runCtx, roleID, requestedPlayerRoleID, forceRefresh)
	})
}

func (c *RoleDetailController) fetchRoleCultivationLive(ctx context.Context, roleID string, requestedPlayerRoleID int32, forceRefresh bool) (*web.RoleCultivationSnapshot, error) {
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
	modules = append(modules, c.collectRoleArtifact(ctx, sess, targetPRID, isMain))
	modules = append(modules, c.collectMagicArms(ctx, sess, targetPRID, detailSnap.JobName))
	modules = append(modules, c.collectAmagicEquip(ctx, sess, targetPRID))

	// ═══════════════════════════════════════════════════════════════
	// 二、内修与灵宝 (inner · 100% 纯单角色): 五行之灵、血脉、金丹、法宝/御宝、命格、渡劫、丹药
	// ═══════════════════════════════════════════════════════════════
	modules = append(modules, c.collectFiveElementsRoleOnly(ctx, sess, targetPRID, targetGameRoleID, isMain))
	modules = append(modules, c.collectBloodlineRoleOnly(ctx, sess, targetPRID, targetGameRoleID, isMain))
	if isMain {
		modules = append(modules, c.collectBecomeImmortalMainRole(ctx, sess, detailSnap))
		modules = append(modules, c.collectXiuZhenMainRole(ctx, sess))
	} else {
		modules = append(modules, c.collectGoldenDanRoleOnly(ctx, sess, targetPRID, targetGameRoleID))
	}
	modules = append(modules, c.collectMagicWeaponRoleOnly(ctx, sess, targetPRID))
	modules = append(modules, c.collectHorseSkill(ctx, sess, targetPRID, isMain))
	modules = append(modules, c.collectMiracleFighters(ctx, sess, targetPRID))
	modules = append(modules, c.collectFateList(ctx, sess, targetPRID))
	modules = append(modules, c.collectDujie(ctx, sess, targetPRID))
	modules = append(modules, c.collectElixirRecord(ctx, sess, targetPRID))

	// ═══════════════════════════════════════════════════════════════
	// 三、进阶 (advanced · 仅伙伴): 伙伴飞升（成仙/成神/成圣/天罡/法相）
	// ═══════════════════════════════════════════════════════════════
	if !isMain {
		modules = append(modules, c.collectPartnerAscend(ctx, sess, targetPRID, targetGameRoleID, detailSnap))
	}

	// ═══════════════════════════════════════════════════════════════
	// 四、主角专属 (main_exclusive): 仅选中主角时拉取并展示
	// ═══════════════════════════════════════════════════════════════
	if isMain {
		modules = append(modules, c.collectMainRoleSaint(ctx, sess))
		modules = append(modules, c.collectMainRoleFaXiang(ctx, sess))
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
	flightKey := roleID
	return c.teamFlight.do(ctx, flightKey, func(runCtx context.Context) (*web.RoleTeamSystemsSnapshot, error) {
		return c.fetchRoleTeamSystemsLive(runCtx, roleID, forceRefresh)
	})
}

func (c *RoleDetailController) fetchRoleTeamSystemsLive(ctx context.Context, roleID string, forceRefresh bool) (*web.RoleTeamSystemsSnapshot, error) {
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
		c.collectFiveElementsDiskTeam(ctx, sess, charName, partners),
		c.collectTianShuTeam(ctx, sess),
		c.collectAwakeTeam(ctx, sess),
		c.collectPartnerSoulTeam(ctx, sess),
		c.collectArmorRefineTeam(ctx, sess, charName, partners),
		c.collectTactics(ctx, sess),
		c.collectGongfa(ctx, sess),
		c.collectLinkFateTeam(ctx, sess, charName, partners),
		c.collectEudemonsAndGems(ctx, sess),

		// B. 队伍穿戴分配 (team_assign): 横向查看全队谁佩戴了什么资源
		c.collectJuYuanTeamAssign(ctx, sess, partners),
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
			Title:     name,
			Subtitle:  equipSlotName(eq.GridID),
			Badge:     fmt.Sprintf("+%d", eq.UpgradeLevel),
			BaseAttrs: parts,
			Quality:   qual,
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
			{Text: fmt.Sprintf("共鸣强化 Lv.%d (%.2f×)", resInfo.UpgradeLevel, float64(upPct)/100.0)},
			{Text: fmt.Sprintf("共鸣突破 %d 阶 (%.2f×)", resInfo.TopLevel, float64(topPct)/100.0)},
			{Text: fmt.Sprintf("灵石 %d · 高级 %d", resInfo.LingShiNum, resInfo.HighLingShiNum)},
			{Text: fmt.Sprintf("灵晶 %d", resInfo.LingJingNum)},
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title: "封灵共鸣",
			Badge: fmt.Sprintf("综合 %d%% (%.2f×)", combPct, float64(combPct)/100.0),
			Pills: resPills,
		})
	} else if sInfo.ResonanceValue > 0 {
		pct := sInfo.ResonanceValue / 100
		resonanceMetricVal = fmt.Sprintf("%d%%", pct)
		subSections = append(subSections, web.CultivationSubSection{
			Title: "封灵共鸣",
			Badge: fmt.Sprintf("综合 %d%%", pct),
			Pills: []web.CultivationAttrPill{
				{Text: fmt.Sprintf("当前共鸣倍率 %d%% (共鸣值 %d)", pct, sInfo.ResonanceValue)},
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
			text := fmt.Sprintf("%s%s (%d/6)", def.Name, lvTag, cnt)
			if len(bonusParts) > 0 {
				text += " · " + strings.Join(bonusParts, "、")
			}
			activeEssencePills = append(activeEssencePills, web.CultivationAttrPill{
				Text:  text,
				IsMax: cnt >= 6,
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
		Title: "已激活精魄状态",
		Badge: fmt.Sprintf("已激活 %d/9", activatedEssences),
		Pills: essencePills,
	})

	// 色阶分布汇总（按高阶到低阶：红 / 橙 / 金 / 紫 / 蓝 / 绿 / 白）
	colorOrder := []struct{ key, label string }{
		{"red", "红"}, {"orange", "橙"}, {"gold", "金"},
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

	_ = resonanceMetricVal
	metrics := []web.CultivationMetric{
		{Label: "载体装备", Value: carrierName},
		{Label: "属性色阶分布", Value: distText, Tone: "accent"},
	}

	return web.CultivationModuleCard{
		Key:         "seal_soul",
		Name:        "封灵",
		Group:       "equip",
		Status:      "ok",
		Badge:       fmt.Sprintf("%d 颗 · %d 条属性", len(souls), totalAttrLines),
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
	_ = packCnt
	summary := ""
	if len(worn) == 0 {
		summary = fmt.Sprintf("当前角色尚未佩戴橙装（全号橙装 %d 件）", len(panel.Equipments))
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
			{Label: "总品阶", Value: fmt.Sprintf("%d 阶", totalStar), Tone: "accent"},
			{Label: "精魄激活", Value: fmt.Sprintf("%d / %d", activatedSpirit, len(worn)), Tone: func() string {
				if len(worn) > 0 && activatedSpirit == len(worn) {
					return "ok"
				}
				return "muted"
			}()},
			{Label: "碎片 / 灵晶", Value: fmt.Sprintf("%d / %d", panel.OrangeScrapNum, panel.LingJingNum)},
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
		return notOpenCard("fate", "命格与命途", "inner", "22/6 命格列表未开放或无回包")
	}
	info, err := protocol.ParseRoleFateListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("fate", "命格与命途", "inner", "命格数据解析失败")
	}

	sort.Slice(info.Fates, func(i, j int) bool {
		if info.Fates[i].Level != info.Fates[j].Level {
			return info.Fates[i].Level > info.Fates[j].Level
		}
		if info.Fates[i].TopLevel != info.Fates[j].TopLevel {
			return info.Fates[i].TopLevel > info.Fates[j].TopLevel
		}
		return info.Fates[i].Exp > info.Fates[j].Exp
	})

	var items []web.CultivationItem
	var maxLv, maxTopLv uint8
	breakthroughCount := 0
	for idx, f := range info.Fates {
		if f.Level > maxLv {
			maxLv = f.Level
		}
		if f.TopLevel > 0 {
			breakthroughCount++
			if f.TopLevel > maxTopLv {
				maxTopLv = f.TopLevel
			}
		}
		fname, qual := c.fateMeta(f.FateID)
		if staticMeta, okS := protocol.FateStaticCatalog[f.FateID]; okS && staticMeta.Name != "" {
			if fname == "" || strings.HasPrefix(fname, "命格 #") {
				fname = staticMeta.Name
			}
			if qual == 0 && staticMeta.Quality > 0 {
				qual = int(staticMeta.Quality)
			}
		}
		baseAttr, breakAttr := protocol.FormatFateAttrSummary(f.FateID, f.Level, f.TopLevel)
		var baseAttrs []string
		if baseAttr != "" {
			baseAttrs = append(baseAttrs, baseAttr)
		}
		var attrPills []web.CultivationAttrPill
		if breakAttr != "" {
			attrPills = append(attrPills, web.CultivationAttrPill{
				Text:       breakAttr,
				ColorLabel: "突破",
				IsMax:      f.TopLevel >= 5,
			})
		}
		badge := fmt.Sprintf("Lv.%d", f.Level)
		if f.TopLevel > 0 {
			badge = fmt.Sprintf("Lv.%d · 突破%d", f.Level, f.TopLevel)
		}
		items = append(items, web.CultivationItem{
			Title:              fname,
			Subtitle:           fmt.Sprintf("槽位 #%d · 经验 %s", idx+1, formatCompactNumber(int64(f.Exp))),
			Badge:              badge,
			BaseAttrsLabel:     "命格属性",
			BaseAttrs:          baseAttrs,
			AttrPillsLabel:     "命格突破",
			AttrPills:          attrPills,
			AttrPillsEmptyHint: "未突破",
			Quality:            qual,
		})
	}

	// 查询 822/0 命途主面板（获取当前角色命途槽位等级、命途属性、命途生效百分比）
	var subSections []web.CultivationSubSection
	fateRoadMetricVal := "未开启"
	fateRoadEffectHint := ""
	if frResp, frOK := c.callReadOnly(ctx, sess, protocol.BuildFateRoadMainInfoPacket(), protocol.ActionIDFateRoadMainInfo); frOK {
		if theories, frErr := protocol.ParseFateRoadMainInfoResponse(frResp.Payload); frErr == nil {
			for _, th := range theories {
				if th.PlayerRoleID != playerRoleID {
					continue
				}
				unlocked := 0
				maxStep, maxGridLv := int32(0), int32(0)
				maxPct := 0
				for _, g := range th.Grids {
					if !g.IsUnlock {
						continue
					}
					unlocked++
					if g.Step > maxStep || (g.Step == maxStep && g.Level > maxGridLv) {
						maxStep = g.Step
						maxGridLv = g.Level
					}
					meta, okM := protocol.FateRoadGridLevelCatalog[[3]int32{g.GridID, g.Step, g.Level}]
					pct := 0
					var gridAttrs []string
					if okM {
						pct = int(math.Round(meta.FateEffectRatio * 100.0))
						if pct > maxPct {
							maxPct = pct
						}
						for _, a := range meta.Attrs {
							gridAttrs = append(gridAttrs, protocol.FormatFateRoadAttr(a))
						}
					}
					fateLabel := "未镶嵌命格"
					if g.HasFate {
						fn, _ := c.fateMeta(g.FateID)
						if sm, okS := protocol.FateStaticCatalog[g.FateID]; okS && sm.Name != "" {
							fn = sm.Name
						}
						fateLabel = fmt.Sprintf("镶嵌：%s Lv.%d", fn, g.FateLevel)
						if g.FateTopLv > 0 {
							fateLabel += fmt.Sprintf("（突破%d）", g.FateTopLv)
						}
					}
					var pills []web.CultivationAttrPill
					pills = append(pills, web.CultivationAttrPill{
						Text: fmt.Sprintf("命途生效 %d%%", pct),
						Color: func() string {
							if pct <= 0 {
								return "muted"
							}
							return ""
						}(),
						IsMax: pct >= 100,
					})
					for _, aText := range gridAttrs {
						pills = append(pills, web.CultivationAttrPill{
							Text: aText,
						})
					}
					subSections = append(subSections, web.CultivationSubSection{
						Title:   fmt.Sprintf("命途槽 #%d · %d阶%d级", g.GridID, g.Step, g.Level),
						Badge:   fmt.Sprintf("生效 %d%%", pct),
						Summary: fateLabel,
						Pills:   pills,
					})
				}
				if unlocked > 0 {
					fateRoadMetricVal = fmt.Sprintf("%d 槽 · 最高 %d阶%d级", unlocked, maxStep, maxGridLv)
					fateRoadEffectHint = fmt.Sprintf("最高命途生效 %d%%", maxPct)
				} else {
					fateRoadMetricVal = "未解锁槽位"
				}
				break
			}
		}
	}

	breakMetric := "未突破"
	if breakthroughCount > 0 {
		breakMetric = fmt.Sprintf("%d 颗 (最高%d阶)", breakthroughCount, maxTopLv)
	}
	summary := fmt.Sprintf("已装备 %d/%d 颗命格（最高 Lv.%d/%d，突破 %d 颗），命格战力 %s", len(info.Fates), info.CanWearNumber, maxLv, info.MaxLevel, breakthroughCount, formatCompactNumber(int64(info.FatePower)))
	if fateRoadMetricVal != "未开启" {
		summary += " · 命途 " + fateRoadMetricVal
		if fateRoadEffectHint != "" {
			summary += "（" + fateRoadEffectHint + "）"
		}
	}

	_ = summary
	return web.CultivationModuleCard{
		Key:    "fate",
		Name:   "命格与命途",
		Group:  "inner",
		Status: "ok",
		Badge:  fmt.Sprintf("%d/%d 槽", len(info.Fates), info.CanWearNumber),
		Metrics: []web.CultivationMetric{
			{Label: "已装备槽位", Value: fmt.Sprintf("%d / %d", len(info.Fates), info.CanWearNumber), Tone: "ok"},
			{Label: "命格战力", Value: formatCompactNumber(int64(info.FatePower)), Tone: "accent"},
			{Label: "命格突破", Value: breakMetric, Tone: "warn"},
			{Label: "命途状态", Value: fateRoadMetricVal, Hint: fateRoadEffectHint},
		},
		SubSections: subSections,
		Items:       items,
	}
}

func (c *RoleDetailController) collectDujie(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleDujieInfoPacket(playerRoleID), protocol.ActionIDRoleDujieInfo)
	if !ok {
		return notOpenCard("dujie", "渡劫", "inner", "37/0 渡劫面板未开放或无回包")
	}
	dj, err := protocol.ParseRoleDujieInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("dujie", "渡劫", "inner", "渡劫数据解析失败")
	}
	curName := protocol.FormatDujieRealm(dj.NowState, dj.NowStateLevel)
	metrics := []web.CultivationMetric{
		{Label: "当前境界", Value: curName, Tone: "accent"},
	}
	if dj.NextState > 0 {
		nextName := protocol.FormatDujieRealm(dj.NextState, dj.NextStateLevel)
		metrics = append(metrics,
			web.CultivationMetric{Label: "下一境界", Value: nextName, Tone: "ok"},
			web.CultivationMetric{Label: "境界点进度", Value: fmt.Sprintf("%d / %d", dj.RoleStatePoint, dj.NeedStatePoint)},
		)
	}
	metrics = append(metrics, web.CultivationMetric{Label: "账号境界点", Value: fmt.Sprintf("%d", dj.PlayerStatePoint)})
	return web.CultivationModuleCard{
		Key:     "dujie",
		Name:    "渡劫",
		Group:   "inner",
		Status:  "ok",
		Badge:   curName,
		Metrics: metrics,
	}
}

func (c *RoleDetailController) collectElixirRecord(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleElixirRecordPacket(playerRoleID), protocol.ActionIDRoleElixirRecord)
	if !ok {
		return notOpenCard("elixir", "丹药", "inner", "2/30 丹药记录无回包")
	}
	rec, err := protocol.ParseRoleElixirRecordResponse(resp.Payload)
	if err != nil {
		return notOpenCard("elixir", "丹药", "inner", "丹药数据解析失败")
	}

	// 可选拉取 347/0 丹魂与克敌技能状态
	var soulInfo *protocol.ElixirSoulRoleInfo
	if sResp, sOK := c.callReadOnly(ctx, sess, protocol.BuildElixirSoulRoleDetailPacket(playerRoleID), protocol.ActionIDElixirSoulRoleInfo); sOK {
		if si, sErr := protocol.ParseElixirSoulRoleDetailResponse(sResp.Payload); sErr == nil && si != nil && si.Result == 0 {
			soulInfo = si
		}
	}

	type catStats struct {
		name         string
		eaten        int32
		maxCap       int32
		elixirAttr   int32
		soulAttr     int32
		soulPctTotal int32
		fuseAttr     int32
	}
	cats := map[int32]*catStats{
		protocol.ElixirTypeWuLi:  {name: "武力"},
		protocol.ElixirTypeJueJi: {name: "绝技"},
		protocol.ElixirTypeFaShu: {name: "法术"},
	}

	// 按 类别(武力/绝技/法术) -> 品级(1..9品) 排序
	rows := append([]protocol.ElixirRecordRow(nil), rec.Records...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Type != rows[j].Type {
			return rows[i].Type < rows[j].Type
		}
		gi := protocol.ElixirSoulByItemID[rows[i].ItemID].Grade
		gj := protocol.ElixirSoulByItemID[rows[j].ItemID].Grade
		if gi != gj {
			return gi < gj
		}
		return rows[i].ItemID < rows[j].ItemID
	})

	var totalEaten, totalCap int32
	var items []web.CultivationItem

	for _, r := range rows {
		cat := r.Type
		meta, hasMeta := protocol.ElixirSoulByItemID[r.ItemID]
		if cat == 0 && hasMeta {
			cat = meta.Category
		}
		cs := cats[cat]
		var rowAttr int32
		for k := int32(0); k < r.EatenCount; k++ {
			add := r.AttrValue - 5*k
			if add < 5 {
				add = 5
			}
			rowAttr += add
		}
		maxCap := r.AttrValue / 5
		if maxCap <= 0 && hasMeta {
			maxCap = meta.Grade + 1
		}
		// 单品融合加成（逐颗累加 ElixirFuseType.getLeveAttr）
		var rowFuse int32
		for _, f := range r.Fuses {
			rowFuse += protocol.ElixirFuseAttrForLevel(r.ItemID, f.FuseLv)
		}
		// 单品丹魂激活与加成
		soulActive := false
		var rowSoulPct int32
		if hasMeta && soulInfo != nil && soulInfo.ActivatedSouls[meta.SoulID] {
			soulActive = true
			rowSoulPct = meta.AttrPlusPercent
		}
		rowSoulAttr := int32(math.Round(float64(rowAttr) * float64(rowSoulPct) / 100.0))

		totalEaten += r.EatenCount
		totalCap += maxCap
		if cs != nil {
			cs.eaten += r.EatenCount
			cs.maxCap += maxCap
			cs.elixirAttr += rowAttr
			cs.soulAttr += rowSoulAttr
			cs.soulPctTotal += rowSoulPct
			cs.fuseAttr += rowFuse
		}

		name, qual := c.itemName(r.ItemID)
		if name == "" || strings.HasPrefix(name, "物品 #") {
			if hasMeta {
				name = strings.TrimSuffix(meta.Name, "魂")
			}
		}
		attrName := "属性"
		if cs != nil {
			attrName = cs.name
		}
		badge := fmt.Sprintf("%d/%d 颗", r.EatenCount, maxCap)
		if maxCap <= 0 {
			badge = fmt.Sprintf("已服 %d 颗", r.EatenCount)
		}
		baseAttrs := []string{
			fmt.Sprintf("已服 %d / %d 颗", r.EatenCount, maxCap),
			fmt.Sprintf("丹药加成 %s +%d", attrName, rowAttr),
		}
		var pills []web.CultivationAttrPill
		if soulActive {
			sText := fmt.Sprintf("丹魂 +%d%%（%s +%d）", rowSoulPct, attrName, rowSoulAttr)
			if rowSoulAttr == 0 {
				sText = fmt.Sprintf("丹魂 +%d%%（同系%s丹生效）", rowSoulPct, attrName)
			}
			pills = append(pills, web.CultivationAttrPill{
				Text:       sText,
				ColorLabel: "丹魂",
			})
		} else if hasMeta {
			pills = append(pills, web.CultivationAttrPill{
				Text:       fmt.Sprintf("丹魂未激活（激活可 +%d%%）", meta.AttrPlusPercent),
				Color:      "muted",
				ColorLabel: "丹魂",
			})
		}
		if rowFuse > 0 {
			pills = append(pills, web.CultivationAttrPill{
				Text:       fmt.Sprintf("融合加成 %s +%d", attrName, rowFuse),
				ColorLabel: "融合",
			})
		} else if r.NowMaxFuseLv > 0 {
			pills = append(pills, web.CultivationAttrPill{
				Text:       fmt.Sprintf("融合 +0（上限 Lv.%d）", r.NowMaxFuseLv),
				Color:      "muted",
				ColorLabel: "融合",
			})
		}

		tone := "ok"
		if r.EatenCount <= 0 {
			tone = "muted"
		} else if maxCap > 0 && r.EatenCount >= maxCap {
			tone = "accent"
		}
		items = append(items, web.CultivationItem{
			Title:              name,
			Subtitle:           fmt.Sprintf("%s丹 · %d品", attrName, meta.Grade),
			Badge:              badge,
			BaseAttrsLabel:     "服用与基础加成",
			BaseAttrs:          baseAttrs,
			AttrPillsLabel:     "丹魂与融合加成",
			AttrPills:          pills,
			AttrPillsEmptyHint: "暂无额外加成",
			Quality:            qual,
			Tone:               tone,
		})
	}

	// 使用服务端权威的融合总加成（rec.FuseAddStrength/Agile/Intellect）校正汇总
	if rec.FuseAddStrength > 0 {
		cats[protocol.ElixirTypeWuLi].fuseAttr = rec.FuseAddStrength
	}
	if rec.FuseAddAgile > 0 {
		cats[protocol.ElixirTypeJueJi].fuseAttr = rec.FuseAddAgile
	}
	if rec.FuseAddIntellect > 0 {
		cats[protocol.ElixirTypeFaShu].fuseAttr = rec.FuseAddIntellect
	}

	pctOf := func(c *catStats) string {
		if c == nil || c.maxCap <= 0 {
			return "0%"
		}
		return fmt.Sprintf("%d%% (%d/%d)", int(math.Round(float64(c.eaten)*100.0/float64(c.maxCap))), c.eaten, c.maxCap)
	}

	var subSections []web.CultivationSubSection
	// 三围总加成拆解（丹药加成 + 融合加成 + 丹魂加成）
	var totalPills []web.CultivationAttrPill
	for _, cid := range []int32{protocol.ElixirTypeWuLi, protocol.ElixirTypeJueJi, protocol.ElixirTypeFaShu} {
		cs := cats[cid]
		// 注意：游戏内「丹魂加成」按同系全部已激活丹魂百分比之和作用在同系丹药总加成上，
		// 同步展示精确按系累计的丹魂总加成。
		catSoulTotal := int32(math.Round(float64(cs.elixirAttr) * float64(cs.soulPctTotal) / 100.0))
		grand := cs.elixirAttr + cs.fuseAttr + catSoulTotal
		totalPills = append(totalPills, web.CultivationAttrPill{
			Text:    fmt.Sprintf("%s总加成 +%d", cs.name, grand),
			SubText: fmt.Sprintf("丹药 +%d · 融合 +%d · 丹魂 +%d", cs.elixirAttr, cs.fuseAttr, catSoulTotal),
			Hint:    fmt.Sprintf("%s丹魂累计 +%d%%（丹药基础 +%d × %d%% = +%d）", cs.name, cs.soulPctTotal, cs.elixirAttr, cs.soulPctTotal, catSoulTotal),
		})
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title:  "三围总加成",
		Layout: "tiles",
		Pills:  totalPills,
	})

	// 克敌技能
	kediBadge := "未激活"
	var kediPills []web.CultivationAttrPill
	if soulInfo != nil && soulInfo.SkillLevel > 0 {
		if sk, okS := protocol.ElixirKeDiSkills[soulInfo.SkillLevel]; okS {
			kediBadge = sk.Name
			kediPills = append(kediPills, web.CultivationAttrPill{
				Text:  sk.Desc,
				IsMax: soulInfo.SkillLevel >= 5,
			})
		} else {
			kediBadge = fmt.Sprintf("克敌 %d 阶", soulInfo.SkillLevel)
			kediPills = append(kediPills, web.CultivationAttrPill{Text: kediBadge})
		}
	} else {
		kediPills = append(kediPills, web.CultivationAttrPill{
			Text:  "克敌技能未激活（激活高阶丹魂可解锁克敌一阶~五阶）",
			Color: "muted",
		})
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title: "克敌技能",
		Badge: kediBadge,
		Pills: kediPills,
	})

	wl := cats[protocol.ElixirTypeWuLi]
	jj := cats[protocol.ElixirTypeJueJi]
	fs := cats[protocol.ElixirTypeFaShu]
	overallPct := 0
	if totalCap > 0 {
		overallPct = int(math.Round(float64(totalEaten) * 100.0 / float64(totalCap)))
	}

	return web.CultivationModuleCard{
		Key:    "elixir",
		Name:   "丹药",
		Group:  "inner",
		Status: "ok",
		Badge:  fmt.Sprintf("%d%% (%d/%d)", overallPct, totalEaten, totalCap),
		Metrics: []web.CultivationMetric{
			{Label: "武力丹进度", Value: pctOf(wl), Tone: "accent"},
			{Label: "绝技丹进度", Value: pctOf(jj), Tone: "ok"},
			{Label: "法术丹进度", Value: pctOf(fs), Tone: "warn"},
		},
		SubSections: subSections,
		Items:       items,
	}
}

// collectPartnerAscend 展示伙伴「伙伴飞升」（仅选择伙伴时展示，主角不展示）：
// 成仙（103/0 earch_goblin_level + roletype.Type）、成神（103/0 to_god_level + roletype.Type）、
// 成圣（103/8 部位与技能 + roletype.Type）、天罡进展（103/0 tian_gang_level）、
// 法相信息（403/0 佛/魔状态、佛灯、魔气与属性）。
// collectHorseSkill 展示单角色「灵蕴」（338/0 + 338/3）：
// 等级、灵蕴加成（武力/绝技/法术/先攻）、技能等级、灵蕴坐骑（1~5星一阶/二阶/极限）、灵蕴技能；
// 主角页额外展示全队加成（team_addon_list + 坐骑总星级加成百分比）。
// collectRoleArtifact 展示单角色「神器」（380/0 Mod_Artifact_Base.get_artifact_info）：
// 装备详情（每件神器的名字、品阶、属性）、主角激活的绝技、伙伴激活的神通。
func (c *RoleDetailController) collectRoleArtifact(ctx context.Context, sess *client.RoleSession, playerRoleID int32, isMain bool) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildArtifactGetInfoPacket(), protocol.ActionIDArtifactGetInfo)
	if !ok {
		return notOpenCard("artifact", "神器", "equip", "380/0 神器面板未开放或无回包")
	}
	info, err := protocol.ParseArtifactGetInfoResponse(resp.Payload)
	if err != nil || info == nil {
		return notOpenCard("artifact", "神器", "equip", "神器数据解析失败")
	}

	var roleEntry *protocol.ArtifactRoleEntry
	for i := range info.Roles {
		if info.Roles[i].PlayerRoleID == playerRoleID {
			e := info.Roles[i]
			roleEntry = &e
			break
		}
	}

	var equipped []protocol.ArtifactItemEntry
	for _, a := range info.Artifacts {
		if a.PlayerRoleID == playerRoleID {
			equipped = append(equipped, a)
		}
	}

	if roleEntry == nil && len(equipped) == 0 {
		return notOpenCard("artifact", "神器", "equip", "当前角色暂未装备神器")
	}

	sort.Slice(equipped, func(i, j int) bool {
		gi := protocol.ArtifactBaseByID[equipped[i].ArtifactID].Grid
		gj := protocol.ArtifactBaseByID[equipped[j].ArtifactID].Grid
		if gi != gj {
			return gi < gj
		}
		return equipped[i].ArtifactID < equipped[j].ArtifactID
	})

	minLevel := int32(0)
	var items []web.CultivationItem
	for _, a := range equipped {
		if minLevel == 0 || a.Level < minLevel {
			minLevel = a.Level
		}
		baseMeta := protocol.ArtifactBaseByID[a.ArtifactID]
		name := baseMeta.Name
		if name == "" && a.ItemID > 0 {
			name, _ = c.itemName(a.ItemID)
		}
		if name == "" {
			name = fmt.Sprintf("神器 #%d", a.ArtifactID)
		}
		grade := protocol.ArtifactGradeName(a.Level)
		attrs := protocol.FormatArtifactActiveAttrs(a.ArtifactID, a.Level)

		tone := "warn"
		if a.Level >= 5 {
			tone = "accent"
		} else if a.Level >= 3 {
			tone = "ok"
		}
		items = append(items, web.CultivationItem{
			Title:          name,
			Badge:          grade,
			BaseAttrsLabel: "神器属性",
			BaseAttrs:      attrs,
			Tone:           tone,
		})
	}

	var subSections []web.CultivationSubSection
	skillLv := int32(0)
	if roleEntry != nil {
		skillLv = roleEntry.SkillLevel
	}

	activeSkillCount := 0
	if isMain && roleEntry != nil {
		var skPills []web.CultivationAttrPill
		for _, sk := range roleEntry.SkillList {
			if sk.IsActive <= 0 {
				continue
			}
			activeSkillCount++
			meta, okM := protocol.ArtifactMainStuntsByID[sk.SkillID]
			skName := meta.Name
			if !okM || skName == "" {
				skName = fmt.Sprintf("绝技 #%d", sk.SkillID)
			}
			badge := ""
			if sk.IsUse > 0 {
				badge = "当前启用"
			}
			skPills = append(skPills, web.CultivationAttrPill{
				Text:      skName,
				Badge:     badge,
				Highlight: sk.IsUse > 0,
				Hint:      meta.Desc,
			})
		}
		if len(skPills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "已激活绝技",
				Badge: fmt.Sprintf("%d 项 · %d 阶", len(skPills), skillLv),
				Pills: skPills,
			})
		}
	} else if !isMain && roleEntry != nil {
		var snPills []web.CultivationAttrPill
		for _, sn := range roleEntry.SupernaturalList {
			if sn.IsActive <= 0 {
				continue
			}
			activeSkillCount++
			meta, okM := protocol.SuperNaturalByID[sn.SupernaturalID]
			snName := meta.Name
			if !okM || snName == "" {
				if tn := protocol.SuperNaturalTypeNameByID[sn.SupernaturalTypeID]; tn != "" {
					snName = tn
				} else {
					snName = fmt.Sprintf("神通 #%d", sn.SupernaturalID)
				}
			}
			inUse := sn.IsUse > 0 || (sn.UsePlayerRoleID > 0 && sn.UsePlayerRoleID == playerRoleID)
			badge := ""
			if inUse {
				badge = "当前使用"
			}
			snPills = append(snPills, web.CultivationAttrPill{
				Text:      snName,
				Badge:     badge,
				Highlight: inUse,
				Hint:      meta.Desc,
			})
		}
		if len(snPills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "已激活神通",
				Badge: fmt.Sprintf("%d 项 · %d 级", len(snPills), skillLv),
				Pills: snPills,
			})
		}
	}

	minGradeText := "未集齐"
	if len(equipped) >= 6 && minLevel > 0 {
		minGradeText = protocol.ArtifactGradeName(minLevel)
	} else if minLevel > 0 {
		minGradeText = protocol.ArtifactGradeName(minLevel)
	}

	var metrics []web.CultivationMetric
	if isMain {
		metrics = []web.CultivationMetric{
			{Label: "已佩戴神器", Value: fmt.Sprintf("%d / 6 件", len(equipped)), Tone: func() string {
				if len(equipped) >= 6 {
					return "ok"
				}
				return "accent"
			}()},
			{Label: "最低品阶", Value: minGradeText, Tone: "accent"},
			{Label: "已激活绝技", Value: fmt.Sprintf("%d 项", activeSkillCount), Tone: "ok"},
			{Label: "绝技等级", Value: fmt.Sprintf("%d 阶", skillLv), Tone: "warn"},
		}
	} else {
		metrics = []web.CultivationMetric{
			{Label: "已佩戴神器", Value: fmt.Sprintf("%d / 6 件", len(equipped)), Tone: func() string {
				if len(equipped) >= 6 {
					return "ok"
				}
				return "accent"
			}()},
			{Label: "最低品阶", Value: minGradeText, Tone: "accent"},
			{Label: "已激活神通", Value: fmt.Sprintf("%d 项", activeSkillCount), Tone: "ok"},
			{Label: "神通等级", Value: fmt.Sprintf("%d 级", skillLv), Tone: "warn"},
		}
	}

	badge := fmt.Sprintf("佩戴 %d/6 件", len(equipped))
	if len(equipped) >= 6 && minLevel > 0 {
		badge = fmt.Sprintf("佩戴 6/6 · %s", protocol.ArtifactGradeName(minLevel))
	}

	return web.CultivationModuleCard{
		Key:         "artifact",
		Name:        "神器",
		Group:       "equip",
		Status:      "ok",
		Badge:       badge,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
	}
}

func (c *RoleDetailController) collectHorseSkill(ctx context.Context, sess *client.RoleSession, playerRoleID int32, isMain bool) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildHorseSkillRoleListPacket(), protocol.ActionIDHorseSkillRoleList)
	if !ok {
		return notOpenCard("horse_skill", "灵蕴", "inner", "338/0 坐骑灵蕴暂未开放或无回包")
	}
	rl, err := protocol.ParseHorseSkillRoleListResponse(resp.Payload)
	if err != nil || rl == nil {
		return notOpenCard("horse_skill", "灵蕴", "inner", "灵蕴数据解析失败")
	}

	var roleEntry *protocol.HorseSkillRoleEntry
	for i := range rl.Roles {
		if rl.Roles[i].PlayerRoleID == playerRoleID {
			e := rl.Roles[i]
			roleEntry = &e
			break
		}
	}
	if roleEntry == nil || roleEntry.HorseStoneID <= 0 {
		// 主角即使未装备灵蕴石，若存在全队加成仍可展示
		if isMain && len(rl.TeamAddons) > 0 {
			var teamPills []web.CultivationAttrPill
			for _, ad := range rl.TeamAddons {
				if ad.Value <= 0 {
					continue
				}
				hint := "所有阵上角色生效"
				if rl.TotalStarCountAddPercent > 0 {
					starBonus := int32(math.Ceil(float64(ad.Value) * float64(rl.TotalStarCountAddPercent) / float64(100+rl.TotalStarCountAddPercent)))
					hint = fmt.Sprintf("所有阵上角色生效（含星级加成 +%d）", starBonus)
				}
				teamPills = append(teamPills, web.CultivationAttrPill{
					Text: fmt.Sprintf("%s +%d", protocol.HorseSkillWarAttrName(ad.WarAttrTypeID), ad.Value),
					Hint: hint,
				})
			}
			return web.CultivationModuleCard{
				Key:    "horse_skill",
				Name:   "灵蕴",
				Group:  "inner",
				Status: "ok",
				Badge:  "未装备灵蕴",
				Metrics: []web.CultivationMetric{
					{Label: "灵蕴等级", Value: "未装备", Tone: "muted"},
					{Label: "坐骑总星级", Value: fmt.Sprintf("%d 星", rl.TotalStarCount), Tone: "accent"},
				},
				SubSections: []web.CultivationSubSection{
					{
						Title: "全队加成",
						Badge: fmt.Sprintf("总星级 %d星 · +%d%%", rl.TotalStarCount, rl.TotalStarCountAddPercent),
						Pills: teamPills,
					},
				},
			}
		}
		return notOpenCard("horse_skill", "灵蕴", "inner", "当前角色暂未装备灵蕴")
	}

	stoneID := roleEntry.HorseStoneID
	stoneLv := roleEntry.HorseStoneLevel

	var upInfo *protocol.HorseSkillUpLevelInfoResponse
	if uResp, uOK := c.callReadOnly(ctx, sess, protocol.BuildHorseSkillUpLevelInfoPacket(stoneID), protocol.ActionIDHorseSkillUpLevelInfo); uOK {
		if ui, uErr := protocol.ParseHorseSkillUpLevelInfoResponse(uResp.Payload); uErr == nil && ui != nil {
			upInfo = ui
			if ui.HorseStoneLevel > 0 {
				stoneLv = ui.HorseStoneLevel
			}
		}
	}

	inAdvance := upInfo != nil && len(upInfo.AdvanceItemList) > 0
	lv1, lv2, limitStars := protocol.HorseSkillLevelSummary(stoneLv, inAdvance)
	skillLvText := fmt.Sprintf("一阶 Lv.%d", lv1)
	if lv2 > 0 {
		skillLvText = fmt.Sprintf("一阶 Lv.%d · 二阶 Lv.%d", lv1, lv2)
	}
	if limitStars > 0 {
		skillLvText = fmt.Sprintf("Lv.%d · 极限 1~%d星 Lv.6", lv2, limitStars)
	}

	lvHint := ""
	if stoneLv >= protocol.MaxHorseSkillStoneLevel {
		lvHint = "灵蕴已满级"
	} else if upInfo != nil && upInfo.UpLevelNeedExp > 0 {
		lvHint = fmt.Sprintf("经验 %d / %d", upInfo.NowExp, upInfo.UpLevelNeedExp)
	}

	// 1. 灵蕴加成（HorseSkillType.Stones[stoneLv]）
	var subSections []web.CultivationSubSection
	if stMeta, okS := protocol.HorseSkillStonesByLevel[stoneLv]; okS {
		var bonusPills []web.CultivationAttrPill
		if stMeta.Strength > 0 {
			bonusPills = append(bonusPills, web.CultivationAttrPill{Text: fmt.Sprintf("武力 +%d", stMeta.Strength)})
		}
		if stMeta.Agile > 0 {
			bonusPills = append(bonusPills, web.CultivationAttrPill{Text: fmt.Sprintf("绝技 +%d", stMeta.Agile)})
		}
		if stMeta.Intellect > 0 {
			bonusPills = append(bonusPills, web.CultivationAttrPill{Text: fmt.Sprintf("法术 +%d", stMeta.Intellect)})
		}
		if stMeta.FirstAttack > 0 {
			bonusPills = append(bonusPills, web.CultivationAttrPill{Text: fmt.Sprintf("先攻 +%d", stMeta.FirstAttack)})
		}
		if len(bonusPills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "灵蕴加成",
				Pills: bonusPills,
			})
		}
	}

	// 2. 主角页显示全队加成（338/0 team_addon_list）
	if isMain && len(rl.TeamAddons) > 0 {
		var teamPills []web.CultivationAttrPill
		for _, ad := range rl.TeamAddons {
			if ad.Value <= 0 {
				continue
			}
			hint := "所有阵上角色生效"
			if rl.TotalStarCountAddPercent > 0 {
				starBonus := int32(math.Ceil(float64(ad.Value) * float64(rl.TotalStarCountAddPercent) / float64(100+rl.TotalStarCountAddPercent)))
				hint = fmt.Sprintf("所有阵上角色生效（含星级加成 +%d）", starBonus)
			}
			teamPills = append(teamPills, web.CultivationAttrPill{
				Text: fmt.Sprintf("%s +%d", protocol.HorseSkillWarAttrName(ad.WarAttrTypeID), ad.Value),
				Hint: hint,
			})
		}
		if len(teamPills) > 0 {
			teamBadge := ""
			if rl.TotalStarCount > 0 {
				teamBadge = fmt.Sprintf("坐骑总星级 %d星 · 额外 +%d%%", rl.TotalStarCount, rl.TotalStarCountAddPercent)
			}
			subSections = append(subSections, web.CultivationSubSection{
				Title: "全队加成",
				Badge: teamBadge,
				Pills: teamPills,
			})
		}
	}

	// 3. 灵蕴坐骑 & 灵蕴技能（按 1~5 星槽位整齐展示）
	mountCount := 0
	skillCount := 0
	var items []web.CultivationItem

	formatHorseSkillPill := func(prefix string, skillID int32) web.CultivationAttrPill {
		if meta, okM := protocol.HorseSkillsByID[skillID]; okM {
			return web.CultivationAttrPill{
				Text:  fmt.Sprintf("%s · %s Lv.%d", prefix, meta.Name, meta.SkillLevel),
				IsMax: meta.SkillLevel >= 6,
				Hint:  meta.Desc,
			}
		}
		return web.CultivationAttrPill{
			Text: fmt.Sprintf("%s · 技能 #%d", prefix, skillID),
		}
	}

	if upInfo != nil && len(upInfo.HorseList) > 0 {
		slots := append([]protocol.HorseSkillStarSlot(nil), upInfo.HorseList...)
		sort.Slice(slots, func(i, j int) bool {
			return slots[i].Star < slots[j].Star
		})
		for _, sl := range slots {
			var mounts []string
			if sl.HorseItemID > 0 {
				mountCount++
				nm, _ := c.itemName(sl.HorseItemID)
				mounts = append(mounts, "一阶："+nm)
			} else {
				mounts = append(mounts, "一阶：未装配")
			}
			advNeedLv := int8(20 + (sl.Star-1)*5)
			if sl.HorseItemID2 > 0 {
				mountCount++
				nm, _ := c.itemName(sl.HorseItemID2)
				mounts = append(mounts, "二阶："+nm)
			} else if stoneLv >= advNeedLv {
				mounts = append(mounts, "二阶：未装配")
			}
			limNeedLv := int8(45 + (sl.Star-1)*5)
			if sl.HorseItemIDForLimit > 0 {
				mountCount++
				nm, _ := c.itemName(sl.HorseItemIDForLimit)
				mounts = append(mounts, "极限："+nm)
			} else if stoneLv >= limNeedLv {
				mounts = append(mounts, "极限：未装配")
			}

			var skPills []web.CultivationAttrPill
			if sl.SkillID > 0 {
				pill := formatHorseSkillPill("一阶", sl.SkillID)
				if sl.HorseItemID > 0 {
					skillCount++
				} else {
					pill.Text += "（未装坐骑）"
					pill.Color = "muted"
				}
				skPills = append(skPills, pill)
			}
			if sl.SkillID2 > 0 {
				pill := formatHorseSkillPill("二阶", sl.SkillID2)
				if sl.HorseItemID2 > 0 {
					skillCount++
				} else {
					pill.Text += "（未装坐骑）"
					pill.Color = "muted"
				}
				skPills = append(skPills, pill)
			}

			badge := "未装配"
			tone := "muted"
			if sl.HorseItemIDForLimit > 0 {
				badge = "极限 Lv.6"
				tone = "accent"
			} else if len(skPills) > 0 {
				badge = fmt.Sprintf("%d 技能生效", len(skPills))
				tone = "ok"
			} else if sl.HorseItemID > 0 {
				badge = "已装备坐骑"
				tone = "warn"
			}

			items = append(items, web.CultivationItem{
				Title:              fmt.Sprintf("%d星灵蕴槽", sl.Star),
				Badge:              badge,
				BaseAttrsLabel:     "灵蕴坐骑",
				BaseAttrs:          mounts,
				AttrPillsLabel:     "灵蕴技能",
				AttrPills:          skPills,
				AttrPillsEmptyHint: "暂未激活灵蕴技能",
				Tone:               tone,
			})
		}
	} else {
		// 回退：若 338/3 无回包，直接展示 338/0 返回的技能列表
		var skPills []web.CultivationAttrPill
		for _, sb := range roleEntry.Skills1 {
			if sb.SkillID > 0 {
				skillCount++
				skPills = append(skPills, formatHorseSkillPill("一阶", sb.SkillID))
			}
		}
		for _, sb := range roleEntry.Skills2 {
			if sb.SkillID > 0 {
				skillCount++
				skPills = append(skPills, formatHorseSkillPill("二阶", sb.SkillID))
			}
		}
		if len(skPills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "灵蕴技能",
				Badge: fmt.Sprintf("%d 个", len(skPills)),
				Pills: skPills,
			})
		}
	}

	metrics := []web.CultivationMetric{
		{Label: "灵蕴等级", Value: fmt.Sprintf("Lv.%d", stoneLv), Hint: lvHint, Tone: "accent"},
		{Label: "技能等级", Value: skillLvText, Tone: "ok"},
		{Label: "灵蕴坐骑", Value: fmt.Sprintf("%d 只", mountCount)},
		{Label: "灵蕴技能", Value: fmt.Sprintf("%d 个", skillCount), Tone: "warn"},
	}

	return web.CultivationModuleCard{
		Key:         "horse_skill",
		Name:        "灵蕴",
		Group:       "inner",
		Status:      "ok",
		Badge:       fmt.Sprintf("Lv.%d", stoneLv),
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
	}
}

func (c *RoleDetailController) collectPartnerAscend(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32, detail *web.RoleDetailSnapshot) web.CultivationModuleCard {
	var fpEntry *protocol.FurnacePartnerEntry
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFurnacePartnerInfoPacket(), protocol.ActionIDFurnacePartnerInfo); ok {
		if list, err := protocol.ParseFurnacePartnerInfoResponse(resp.Payload); err == nil {
			for i := range list {
				if list[i].PlayerRoleID == playerRoleID {
					e := list[i]
					fpEntry = &e
					break
				}
			}
		}
	}

	var sageEntry *protocol.PartnerSageRoleEntry
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerSageInfoPacket(), protocol.ActionIDPartnerSageInfo); ok {
		if info, err := protocol.ParsePartnerSageInfoResponse(resp.Payload); err == nil && info != nil {
			for i := range info.Roles {
				if info.Roles[i].PlayerRoleID == playerRoleID {
					e := info.Roles[i]
					sageEntry = &e
					break
				}
			}
		}
	}

	var fxEntry *protocol.PartnerFaXiangRoleEntry
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerFaXiangInfoPacket(), protocol.ActionIDPartnerFaXiangInfo); ok {
		if info, err := protocol.ParsePartnerFaXiangInfoResponse(resp.Payload); err == nil && info != nil {
			for i := range info.Roles {
				if info.Roles[i].PlayerRoleID == playerRoleID {
					e := info.Roles[i]
					fxEntry = &e
					break
				}
			}
		}
	}

	// 读取官方字典 roletype.Type（1=仙, 3=神, 4/7/8=圣, 5=佛, 6=魔）校正先天高阶/成就伙伴阶位
	roleTypeCode := 0
	if c.dictRepo != nil && gameRoleID > 0 {
		if rt, err := c.dictRepo.GetRoleType(int(gameRoleID)); err == nil && rt != nil {
			roleTypeCode = rt.Type
		}
	}
	isTypeImmortal := roleTypeCode == 1 || roleTypeCode == 3 || roleTypeCode == 4 || roleTypeCode == 5 || roleTypeCode == 6 || roleTypeCode == 7 || roleTypeCode == 8
	isTypeGod := roleTypeCode == 3 || roleTypeCode == 4 || roleTypeCode == 5 || roleTypeCode == 6 || roleTypeCode == 7 || roleTypeCode == 8
	isTypeSage := roleTypeCode == 4 || roleTypeCode == 5 || roleTypeCode == 6 || roleTypeCode == 7 || roleTypeCode == 8
	isTypeFo := roleTypeCode == 5
	isTypeMo := roleTypeCode == 6

	if fpEntry == nil && sageEntry == nil && fxEntry == nil && !isTypeImmortal {
		return notOpenCard("partner_ascend", "伙伴飞升", "advanced", "该伙伴暂未开启飞升系统")
	}

	// 1. 成仙进展
	immortalVal := "未开启"
	immortalTone := "muted"
	immortalHint := ""
	if fpEntry != nil && fpEntry.EarchGoblinLevel >= protocol.MaxPartnerEarchGoblinLevel {
		immortalVal = fmt.Sprintf("已成仙 (%d/30)", fpEntry.EarchGoblinLevel)
		immortalTone = "ok"
		immortalHint = fmt.Sprintf("成仙修炼进度 %d / 30 级", fpEntry.EarchGoblinLevel)
	} else if fpEntry != nil && fpEntry.EarchGoblinLevel > 0 {
		immortalVal = fmt.Sprintf("进行中 (%d/30)", fpEntry.EarchGoblinLevel)
		immortalTone = "accent"
		immortalHint = fmt.Sprintf("成仙修炼进度 %d / 30 级", fpEntry.EarchGoblinLevel)
	} else if isTypeImmortal || (sageEntry != nil && sageEntry.IsSaged()) || fxEntry != nil {
		immortalVal = "已成仙"
		immortalTone = "ok"
	}

	// 2. 成神进展
	godVal := "未开启"
	godTone := "muted"
	godHint := ""
	if fpEntry != nil && fpEntry.ToGodLevel >= 60 {
		godVal = "已成神 (30/30)"
		godTone = "ok"
		godHint = "成神修炼已满级 (30 / 30 级)"
	} else if fpEntry != nil && fpEntry.ToGodLevel > 30 {
		cur := fpEntry.ToGodLevel - 30
		godVal = fmt.Sprintf("进行中 (%d/30)", cur)
		godTone = "accent"
		godHint = fmt.Sprintf("成神修炼进度 %d / 30 级", cur)
	} else if fpEntry != nil && fpEntry.ToGodLevel >= 30 {
		godVal = fmt.Sprintf("已成神 (%d/30)", fpEntry.ToGodLevel)
		godTone = "ok"
	} else if fpEntry != nil && fpEntry.ToGodLevel > 0 {
		godVal = fmt.Sprintf("进行中 (%d/30)", fpEntry.ToGodLevel)
		godTone = "accent"
	} else if isTypeGod || (sageEntry != nil && sageEntry.IsSaged()) || fxEntry != nil {
		godVal = "已成神"
		godTone = "ok"
	} else if fpEntry != nil && fpEntry.IsCanToGod == protocol.FurnacePartnerFlagYes {
		godVal = "可成神 (0/30)"
		godTone = "warn"
	}

	// 3. 成圣进展
	sageVal := "未开启"
	sageTone := "muted"
	var subSections []web.CultivationSubSection
	if sageEntry != nil {
		positions := append([]protocol.PartnerSagePosition(nil), sageEntry.Positions...)
		sort.Slice(positions, func(i, j int) bool {
			return positions[i].PositionID < positions[j].PositionID
		})
		activePos := 0
		totalPos := len(positions)
		totalLv := 0
		var posPills []web.CultivationAttrPill
		for _, pos := range positions {
			pName := protocol.PartnerSagePositionNames[pos.PositionID]
			if pName == "" {
				pName = fmt.Sprintf("部位#%d", pos.PositionID)
			}
			totalLv += int(pos.Level)
			isMax := pos.Level > 0 && pos.NextNeedStone == 0 && pos.NextNeedYuPai == 0
			if pos.Level > 0 {
				activePos++
				posPills = append(posPills, web.CultivationAttrPill{
					Text:  fmt.Sprintf("%s Lv.%d", pName, pos.Level),
					IsMax: isMax,
					Hint:  fmt.Sprintf("下级需圣石 %d / 黄玉牌 %d", pos.NextNeedStone, pos.NextNeedYuPai),
				})
			} else {
				posPills = append(posPills, web.CultivationAttrPill{
					Text:  fmt.Sprintf("%s 未激活", pName),
					Color: "muted",
					Hint:  fmt.Sprintf("激活需圣石 %d / 黄玉牌 %d", pos.NextNeedStone, pos.NextNeedYuPai),
				})
			}
		}
		if sageEntry.IsSaged() {
			sageVal = fmt.Sprintf("已成圣 (%d/%d 部位)", activePos, totalPos)
			sageTone = "ok"
		} else if activePos > 0 {
			sageVal = fmt.Sprintf("进行中 (%d/%d 部位)", activePos, totalPos)
			sageTone = "accent"
		} else {
			sageVal = fmt.Sprintf("可成圣 (0/%d 部位)", totalPos)
			sageTone = "warn"
		}
		if len(posPills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "成圣部位进展",
				Badge: fmt.Sprintf("总等级 Lv.%d", totalLv),
				Pills: posPills,
			})
		}
		if len(sageEntry.SkillIDs) > 0 {
			var skPills []web.CultivationAttrPill
			for _, sid := range sageEntry.SkillIDs {
				if meta, ok := protocol.PartnerSageSkillsByID[sid]; ok {
					skPills = append(skPills, web.CultivationAttrPill{
						Text: meta.Name,
						Hint: meta.Desc,
					})
				} else {
					skPills = append(skPills, web.CultivationAttrPill{
						Text: fmt.Sprintf("成圣技能 #%d", sid),
					})
				}
			}
			subSections = append(subSections, web.CultivationSubSection{
				Title: "成圣解锁技能",
				Badge: fmt.Sprintf("%d 项", len(skPills)),
				Pills: skPills,
			})
		}
	} else if isTypeSage || fxEntry != nil {
		sageVal = "已成圣"
		sageTone = "ok"
	} else if fpEntry != nil && fpEntry.IsCanToSage == protocol.FurnacePartnerFlagYes {
		sageVal = "可成圣"
		sageTone = "warn"
	}

	// 4. 天罡进展
	tgVal := "未开启"
	tgTone := "muted"
	tgHint := ""
	tgLv := int16(0)
	if fpEntry != nil && fpEntry.TianGangLevel > 0 {
		tgLv = fpEntry.TianGangLevel
	} else if detail != nil && detail.ArtifactLevel > 0 {
		tgLv = int16(detail.ArtifactLevel)
	}
	if tgLv > 0 {
		tgVal = protocol.FormatTianGangLevel(tgLv)
		if tgLv >= protocol.MaxPartnerTianGangLevel {
			tgTone = "ok"
			tgHint = fmt.Sprintf("天罡已满级 (%d / %d 级)", tgLv, protocol.MaxPartnerTianGangLevel)
		} else {
			tgTone = "accent"
			tgHint = fmt.Sprintf("天罡当前 %d / %d 级", tgLv, protocol.MaxPartnerTianGangLevel)
		}
	} else if fpEntry != nil && fpEntry.IsOpenTianGang == protocol.FurnacePartnerFlagYes {
		tgVal = "已开启 (0级)"
		tgTone = "warn"
	}

	// 5. 法相信息
	fxVal := "暂未开放"
	var fxItems []web.CultivationItem
	fxTone := "muted"
	if fxEntry != nil {
		meta, hasMeta := protocol.PartnerFaXiangRolesByInitID[fxEntry.InitRoleID]
		foSteps := protocol.PartnerFaXiangFoSteps
		moSteps := protocol.PartnerFaXiangMoSteps
		if hasMeta && meta.IsNewRoleType {
			foSteps = protocol.PartnerFaXiangFoOldSteps
			moSteps = protocol.PartnerFaXiangMoOldSteps
		}
		maxFo := int8(len(foSteps))
		maxMo := int8(len(moSteps))

		statusLabel := "未启用"
		switch fxEntry.CurStatus {
		case protocol.PartnerFaXiangStatusFo:
			statusLabel = "佛相"
			fxTone = "ok"
		case protocol.PartnerFaXiangStatusMo:
			statusLabel = "魔相"
			fxTone = "accent"
		default:
			if fxEntry.FoLightNum > 0 || fxEntry.MoGasNum > 0 {
				statusLabel = "修习中"
				fxTone = "warn"
			}
		}
		if fxEntry.IsBecomeFo > 0 && fxEntry.IsBecomeMo > 0 {
			fxVal = statusLabel + " (佛魔双成)"
		} else if fxEntry.IsBecomeFo > 0 {
			fxVal = statusLabel + " (已成佛)"
		} else if fxEntry.IsBecomeMo > 0 {
			fxVal = statusLabel + " (已成魔)"
		} else {
			fxVal = statusLabel
		}

		// 佛相 / 魔相并排双卡：每张卡内置对应已解锁的成佛/成魔加成与佛灯/魔气属性
		foTitle := "佛相 · 未成佛"
		foTone := "muted"
		if fxEntry.IsBecomeFo > 0 {
			foTitle = "佛相 · 已成佛"
			foTone = "ok"
			if fxEntry.CurStatus == protocol.PartnerFaXiangStatusFo {
				foTitle += "（当前启用）"
			}
		} else if fxEntry.FoLightNum > 0 {
			foTone = "warn"
		}
		var foAttrs []string
		if hasMeta && fxEntry.IsBecomeFo > 0 {
			if fs := protocol.FormatFaXiangFormAttr(meta.FoAttrID, meta.FoAttrValue); fs != "" {
				foAttrs = append(foAttrs, "成佛 · "+fs)
			}
		}
		for _, st := range foSteps {
			if fxEntry.FoLightNum >= st.Seq {
				foAttrs = append(foAttrs, protocol.FormatFaXiangStepAttr(st.AttrID, st.AttrValue))
			}
		}
		foItem := web.CultivationItem{
			Title:          foTitle,
			Badge:          fmt.Sprintf("佛灯 %d/%d", fxEntry.FoLightNum, maxFo),
			BaseAttrsLabel: "已解锁属性",
			BaseAttrs:      foAttrs,
			Tone:           foTone,
		}
		if len(foAttrs) == 0 {
			foItem.BaseAttrsLabel = ""
			foItem.Detail = "暂未解锁佛灯属性"
		}

		moTitle := "魔相 · 未成魔"
		moTone := "muted"
		if fxEntry.IsBecomeMo > 0 {
			moTitle = "魔相 · 已成魔"
			moTone = "accent"
			if fxEntry.CurStatus == protocol.PartnerFaXiangStatusMo {
				moTitle += "（当前启用）"
			}
		} else if fxEntry.MoGasNum > 0 {
			moTone = "warn"
		}
		var moAttrs []string
		if hasMeta && fxEntry.IsBecomeMo > 0 {
			if ms := protocol.FormatFaXiangFormAttr(meta.MoAttrID, meta.MoAttrValue); ms != "" {
				moAttrs = append(moAttrs, "成魔 · "+ms)
			}
		}
		for _, st := range moSteps {
			if fxEntry.MoGasNum >= st.Seq {
				moAttrs = append(moAttrs, protocol.FormatFaXiangStepAttr(st.AttrID, st.AttrValue))
			}
		}
		moItem := web.CultivationItem{
			Title:          moTitle,
			Badge:          fmt.Sprintf("魔气 %d/%d", fxEntry.MoGasNum, maxMo),
			BaseAttrsLabel: "已解锁属性",
			BaseAttrs:      moAttrs,
			Tone:           moTone,
		}
		if len(moAttrs) == 0 {
			moItem.BaseAttrsLabel = ""
			moItem.Detail = "暂未解锁魔气属性"
		}
		fxItems = []web.CultivationItem{foItem, moItem}
	} else if isTypeFo {
		fxVal = "佛相 (已成佛)"
		fxTone = "ok"
	} else if isTypeMo {
		fxVal = "魔相 (已成魔)"
		fxTone = "accent"
	}

	// 顶部徽章取当前最高飞升阶位
	badge := "已同步"
	switch {
	case (fxEntry != nil && fxEntry.CurStatus == protocol.PartnerFaXiangStatusFo) || isTypeFo:
		badge = "佛相"
	case (fxEntry != nil && fxEntry.CurStatus == protocol.PartnerFaXiangStatusMo) || isTypeMo:
		badge = "魔相"
	case (sageEntry != nil && sageEntry.IsSaged()) || isTypeSage:
		badge = "已成圣"
	case godTone == "ok":
		badge = "已成神"
	case immortalTone == "ok":
		badge = "已成仙"
	case tgLv > 0:
		badge = "天罡 " + tgVal
	}

	metrics := []web.CultivationMetric{
		{Label: "成仙", Value: immortalVal, Hint: immortalHint, Tone: immortalTone},
		{Label: "成神", Value: godVal, Hint: godHint, Tone: godTone},
		{Label: "成圣", Value: sageVal, Tone: sageTone},
		{Label: "天罡", Value: tgVal, Hint: tgHint, Tone: tgTone},
		{Label: "法相", Value: fxVal, Tone: fxTone},
	}

	return web.CultivationModuleCard{
		Key:         "partner_ascend",
		Name:        "伙伴飞升",
		Group:       "advanced",
		Status:      "ok",
		Badge:       badge,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       fxItems,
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
	_ = summaryParts
	return web.CultivationModuleCard{
		Key:     "upgrade_awake",
		Name:    "伙伴升阶与觉醒",
		Group:   "advanced",
		Status:  "ok",
		Badge:   "已同步",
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
		Key:    "main_saint",
		Name:   "主角成圣",
		Group:  "main_exclusive",
		Status: "ok",
		Badge:  badge,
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
	_ = summaryParts
	return web.CultivationModuleCard{
		Key:     "main_faxiang",
		Name:    "主角法相",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   side,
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
		Key:    "main_rebirth",
		Name:   "主角转生与轮回",
		Group:  "main_exclusive",
		Status: "ok",
		Badge:  badge,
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

	var panel *protocol.DragonBallPanel
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildDragonBallListPacket(sess.LastActionID()), 0x006F0003); ok {
		if parsed, err := protocol.ParseDragonBallListResponse(resp.Payload); err == nil && parsed != nil {
			anyOK = true
			panel = parsed
			totalBalls = len(panel.Balls)
		}
	}

	if !anyOK {
		return notOpenCard("dragonball", "龙珠与神龙", "team_shared", "龙珠与神龙未开放")
	}

	// 官方 McDragonBallPanel.createGrids 规则（npMaxGrid=16，每回合 2 颗龙珠）：
	// 第 round 回合（1..8）对应上排槽位 position=round（1..8）与下排槽位 position=round+8（9..16）；
	// 槽位编号 > panel.UnlockGrid 表示未解封。
	ballByPos := make(map[int]protocol.DragonBall, 16)
	unlockGrid := 0
	if panel != nil {
		unlockGrid = int(panel.UnlockGrid)
		for _, b := range panel.Balls {
			pos := int(b.Position)
			if pos >= 1 && pos <= 16 {
				ballByPos[pos] = b
			}
		}
	}

	formatBallLine := func(slotLabel string, b protocol.DragonBall) string {
		meta, hasMeta := protocol.DragonBallsByID[int32(b.ItemID)]
		name := meta.Name
		if !hasMeta || name == "" {
			name, _ = c.dragonBallMeta(b.ItemID)
		}
		if name == "" {
			name = fmt.Sprintf("龙珠 #%d", b.ItemID)
		}
		lv := int(b.Level)
		if lv <= 0 {
			lv = 1
		}
		line := fmt.Sprintf("%s：%s Lv.%d", slotLabel, name, lv)
		if b.Grade > 0 {
			line += fmt.Sprintf("（%d阶）", b.Grade)
		}
		if skill := protocol.DragonBallSkillDesc(int32(b.ItemID), lv); skill != "" {
			line += " — " + skill
		}
		return line
	}

	equippedCount := 0
	for round := 1; round <= 8; round++ {
		var lines []string
		roundEquipped := 0
		lockedSlots := 0

		for idx, pos := range []int{round, round + 8} {
			slotLabel := "龙珠一"
			if idx == 1 {
				slotLabel = "龙珠二"
			}
			if b, ok := ballByPos[pos]; ok {
				roundEquipped++
				equippedCount++
				lines = append(lines, formatBallLine(slotLabel, b))
			} else if unlockGrid > 0 && pos > unlockGrid {
				lockedSlots++
				lines = append(lines, slotLabel+"：未解封")
			} else if panel == nil {
				lockedSlots++
				lines = append(lines, slotLabel+"：未解封")
			} else {
				lines = append(lines, slotLabel+"：空槽（未装备）")
			}
		}

		badge := fmt.Sprintf("%d/2 已装", roundEquipped)
		tone := ""
		if roundEquipped == 2 {
			badge = "双珠已装"
			tone = "ok"
		} else if lockedSlots == 2 {
			badge = "双槽未解封"
			tone = "muted"
		} else if lockedSlots == 1 && roundEquipped == 1 {
			badge = "1 装 · 1 未解封"
			tone = "accent"
		} else if lockedSlots == 1 {
			badge = "1 槽未解封"
			tone = "muted"
		} else if roundEquipped == 1 {
			tone = "accent"
		}

		items = append(items, web.CultivationItem{
			Title:          fmt.Sprintf("第%d回合", round),
			Badge:          badge,
			BaseAttrsLabel: "本回合龙珠",
			BaseAttrs:      lines,
			Tone:           tone,
		})
	}

	if panel != nil {
		metrics = append(metrics,
			web.CultivationMetric{Label: "上阵龙珠", Value: fmt.Sprintf("%d / %d 槽", equippedCount, unlockGrid), Tone: "ok"},
			web.CultivationMetric{Label: "已解封槽位", Value: fmt.Sprintf("%d / 16", unlockGrid), Tone: "accent"},
			web.CultivationMetric{Label: "龙珠/神龙碎片", Value: fmt.Sprintf("%d / %d", panel.LongZhuScrap, panel.ShenLongScrap)},
		)
		summaryParts = append(summaryParts, fmt.Sprintf("8 回合已解封 %d/16 槽，已上阵 %d 颗龙珠（共拥有 %d 颗）", unlockGrid, equippedCount, totalBalls))
	}

	return web.CultivationModuleCard{
		Key:     "dragonball",
		Name:    "龙珠与神龙",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("已上阵 %d/%d 槽", equippedCount, unlockGrid),
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectMagicWeapon(ctx context.Context, sess *client.RoleSession, mainPlayerRoleID int32, mainCharName string) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicWeaponInfoPacket(), protocol.ActionIDMagicWeaponInfo)
	if !ok {
		return notOpenCard("magic_weapon", "御宝", "team_assign", "273/0 法宝面板未开放")
	}
	p, err := protocol.ParseMagicWeaponInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("magic_weapon", "御宝", "team_assign", "法宝数据解析失败")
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
		Name:    "御宝",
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

	var deployInfo *protocol.TacticsDeployInfo
	if dResp, dOK := c.callReadOnly(ctx, sess, protocol.BuildTacticsDeployInfoPacket(), protocol.ActionIDTacticsDeployInfo); dOK {
		if parsed, dErr := protocol.ParseTacticsDeployInfoResponse(dResp.Payload); dErr == nil && parsed != nil {
			deployInfo = parsed
		}
	}

	lvText := fmt.Sprintf("Lv.%d", p.Level)
	expText := fmt.Sprintf("%d / %d", p.Exp, p.NextLevelExp)
	if p.NextLevelExp <= 0 {
		lvText = fmt.Sprintf("Lv.%d（满级）", p.Level)
		expText = "已满级"
	}

	var subSections []web.CultivationSubSection
	var items []web.CultivationItem

	// 1. 兵法等级加成属性（全队 8 项基础属性，对齐 Mc_TacticsPlusTip）
	if lvMeta, ok := protocol.LookupTacticsLevelMeta(p.Level); ok {
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "兵法加成属性",
			Badge:   fmt.Sprintf("Lv.%d", p.Level),
			Summary: "对阵上所有角色生效",
			Pills: []web.CultivationAttrPill{
				{Text: fmt.Sprintf("生命 +%d", lvMeta.Health)},
				{Text: fmt.Sprintf("先攻 +%d", lvMeta.FirstAttack)},
				{Text: fmt.Sprintf("普攻 +%d", lvMeta.Attack)},
				{Text: fmt.Sprintf("普防 +%d", lvMeta.Defense)},
				{Text: fmt.Sprintf("法攻 +%d", lvMeta.MagicAttack)},
				{Text: fmt.Sprintf("法防 +%d", lvMeta.MagicDefense)},
				{Text: fmt.Sprintf("绝攻 +%d", lvMeta.StuntAttack)},
				{Text: fmt.Sprintf("绝防 +%d", lvMeta.StuntDefense)},
			},
		})
	}

	mainDeployName := "未选择"
	mainEyeText := "未设置"
	ownCount := 0
	activityCount := 0
	allAttPct := int32(0)

	if deployInfo != nil {
		allAttPct = deployInfo.AllAttAddPercent
		deployByID := make(map[int16]protocol.TacticsDeployEntry, len(deployInfo.Deploys))
		for _, d := range deployInfo.Deploys {
			deployByID[d.DeployID] = d
			if !d.IsLocked {
				ownCount++
				if dm, ok := protocol.LookupTacticsDeployMeta(d.DeployID); ok && dm.UnlockLevel == 0 {
					activityCount++
				}
			}
		}

		extraPoints := ownCount * protocol.TacticsCollectAddPoint
		seqPointLimit := protocol.TacticsBasePointLimit + ownCount*protocol.TacticsCollectAddLimit

		// 2. 阵型共鸣加成（对齐 Mc_Tactics.updateCollectAddon）
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "阵型共鸣加成",
			Badge:   fmt.Sprintf("全属性 +%d%%", allAttPct),
			Summary: fmt.Sprintf("已解锁 %d 个阵型（含活动阵法 %d 个）· 每 3 个阵型 +3%% 全属性", ownCount, activityCount),
			Pills: []web.CultivationAttrPill{
				{Text: fmt.Sprintf("已获得兵法 %d 个", ownCount)},
				{Text: fmt.Sprintf("额外阵型点数 +%d", extraPoints)},
				{Text: fmt.Sprintf("顺位点数上限 %d 点", seqPointLimit)},
				{Text: fmt.Sprintf("全属性加成 +%d%%", allAttPct), SubText: "不含生命"},
			},
		})

		formatDeployName := func(deployID int16, grade int32) string {
			name := fmt.Sprintf("阵法 #%d", deployID)
			if dm, ok := protocol.LookupTacticsDeployMeta(deployID); ok && dm.Name != "" {
				name = dm.Name
			}
			if grade > 0 {
				name += "·天"
			}
			return name
		}

		// 3. 主阵法：一手至五手属性 + 阵眼位置 + 阵眼技能
		if mainD, ok := deployByID[deployInfo.CurDeployID]; ok && deployInfo.CurDeployID > 0 {
			mainDeployName = formatDeployName(mainD.DeployID, mainD.Grade)
			mainEyeText = protocol.TacticsEyeSeqName(mainD.EyeSeq)

			adds := append([]protocol.TacticsAdditionEntry(nil), mainD.AdditionList...)
			sort.Slice(adds, func(i, j int) bool { return adds[i].Seq < adds[j].Seq })
			if len(adds) > 0 {
				handPills := make([]web.CultivationAttrPill, 0, len(adds))
				for _, ad := range adds {
					seqLabel := protocol.TacticsEyeSeqName(int8(ad.Seq))
					if int8(ad.Seq) == mainD.EyeSeq && mainD.EyeSeq > 0 {
						seqLabel += " · 阵眼"
					}
					attrStr := protocol.FormatTacticsAddon(ad.ID, ad.AddPoint)
					handPills = append(handPills, web.CultivationAttrPill{
						Text:    seqLabel,
						SubText: fmt.Sprintf("%s\n点数 %d / %d", attrStr, ad.AddPoint, seqPointLimit),
					})
				}
				subSections = append(subSections, web.CultivationSubSection{
					Title:   fmt.Sprintf("主阵法 · %s（一手至五手属性）", mainDeployName),
					Badge:   fmt.Sprintf("阵眼：%s · 剩 %d 点", mainEyeText, mainD.PointNum),
					Summary: "按出手顺位生效的阵法属性与阵眼位置",
					Pills:   handPills,
				})
			}

			// 主阵眼技能卡片
			skillBadge := "未激活"
			skillDetail := "暂无阵眼技能说明"
			skillTone := "muted"
			if sk, ok := protocol.LookupTacticsEyeSkillMeta(mainD.SkillID); ok {
				skillBadge = sk.Name
				skillDetail = sk.Description
				skillTone = "ok"
			} else if dm, ok := protocol.LookupTacticsDeployMeta(mainD.DeployID); ok && dm.SkillID > 0 {
				if sk, ok2 := protocol.LookupTacticsEyeSkillMeta(dm.SkillID); ok2 {
					skillBadge = sk.Name
					skillDetail = sk.Description
					skillTone = "ok"
				}
			}
			if mainD.Grade > 0 {
				if rw, ok := protocol.LookupTacticsRefinerySkill(mainD.DeployID, 1); ok {
					skillDetail += fmt.Sprintf("\n天品技能 · %s（已激活）：%s", rw.Name, rw.Desc)
				}
			}
			items = append(items, web.CultivationItem{
				Title:    fmt.Sprintf("主阵法 · %s", mainDeployName),
				Subtitle: fmt.Sprintf("阵眼：%s", mainEyeText),
				Badge:    skillBadge,
				Detail:   skillDetail,
				Tone:     skillTone,
			})
		}

		// 4. 辅助阵法（辅阵一 / 辅阵二）
		assists := append([]protocol.TacticsAssistDeployEntry(nil), deployInfo.Assists...)
		sort.Slice(assists, func(i, j int) bool { return assists[i].GridID < assists[j].GridID })
		for _, as := range assists {
			gridName := fmt.Sprintf("辅阵 %d", as.GridID)
			needAct := 5
			if as.GridID == 1 {
				gridName = "辅阵一"
				needAct = 5
			} else if as.GridID == 2 {
				gridName = "辅阵二"
				needAct = 10
			}
			if as.IsLocked {
				items = append(items, web.CultivationItem{
					Title:    gridName,
					Subtitle: fmt.Sprintf("活动阵法 %d / %d", activityCount, needAct),
					Badge:    "未解锁",
					Detail:   fmt.Sprintf("获得 %d 个活动阵法可开启%s", needAct, gridName),
					Tone:     "muted",
				})
				continue
			}
			if as.DeployID <= 0 {
				items = append(items, web.CultivationItem{
					Title:    gridName,
					Subtitle: "已解锁",
					Badge:    "未设置",
					Detail:   "当前未配置辅助阵法",
					Tone:     "muted",
				})
				continue
			}
			aDeployID := int16(as.DeployID)
			aName := formatDeployName(aDeployID, as.Grade)
			aEye := protocol.TacticsEyeSeqName(as.EyeSeq)
			aBadge := "辅助阵眼"
			aDetail := "暂无辅助阵眼技能说明"
			if dm, ok := protocol.LookupTacticsDeployMeta(aDeployID); ok && dm.AssistSkillID > 0 {
				if sk, ok2 := protocol.LookupTacticsEyeSkillMeta(dm.AssistSkillID); ok2 {
					aBadge = sk.Name
					aDetail = sk.Description
				}
			}
			if as.Grade > 0 {
				if rw, ok := protocol.LookupTacticsRefinerySkill(aDeployID, 2); ok {
					aDetail += fmt.Sprintf("\n天品技能 · %s（已激活）：%s", rw.Name, rw.Desc)
				}
			}
			items = append(items, web.CultivationItem{
				Title:    fmt.Sprintf("%s · %s", gridName, aName),
				Subtitle: fmt.Sprintf("阵眼：%s", aEye),
				Badge:    aBadge,
				Detail:   aDetail,
				Tone:     "accent",
			})
		}
	}

	metrics := []web.CultivationMetric{
		{Label: "兵法等级", Value: lvText, Tone: "accent"},
		{Label: "升级经验", Value: expText, Tone: "ok"},
		{Label: "主阵法", Value: mainDeployName, Tone: "ok"},
		{Label: "主阵眼位置", Value: mainEyeText, Tone: "warn"},
	}

	badge := fmt.Sprintf("Lv.%d", p.Level)
	if mainDeployName != "未选择" {
		badge = fmt.Sprintf("Lv.%d · %s", p.Level, mainDeployName)
	}
	summary := fmt.Sprintf("兵法 Lv.%d · 主阵法 %s（阵眼：%s）· 共鸣全属性 +%d%%", p.Level, mainDeployName, mainEyeText, allAttPct)
	return web.CultivationModuleCard{
		Key:         "tactics",
		Name:        "兵法",
		Group:       "team_shared",
		Status:      "ok",
		Badge:       badge,
		Summary:     summary,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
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

	stageName := protocol.GongFaTitleName(p.TitleID)

	// 按官方 GongFaData.main_panel 规则统计 4 个品阶的已获得数与总个数
	ownedByQ := make(map[uint8]int, 4)
	totalByQ := make(map[uint8]int, 4)
	totalOwned := 0
	totalMax := 0
	for _, g := range p.Entries {
		q, known := protocol.LookupGongFaQuality(g.ID)
		if !known {
			continue
		}
		totalByQ[q]++
		totalMax++
		if g.HaveFlag == 1 {
			ownedByQ[q]++
			totalOwned++
		}
	}

	qualities := []uint8{
		protocol.GongFaQualityGreatDao,
		protocol.GongFaQualityOrthodox,
		protocol.GongFaQualitySide,
		protocol.GongFaQualityNormal,
	}
	pills := make([]web.CultivationAttrPill, 0, len(qualities))
	var sumParts []string
	for _, q := range qualities {
		qName := protocol.GongFaQualityName(q)
		own := ownedByQ[q]
		tot := totalByQ[q]
		pct := 0
		if tot > 0 {
			pct = own * 100 / tot
		}
		pills = append(pills, web.CultivationAttrPill{
			Text:    fmt.Sprintf("%s功法", qName),
			SubText: fmt.Sprintf("%d / %d（%d%%）", own, tot, pct),
		})
		sumParts = append(sumParts, fmt.Sprintf("%s %d/%d", qName, own, tot))
	}

	return web.CultivationModuleCard{
		Key:     "gongfa",
		Name:    "功法",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   stageName,
		Summary: fmt.Sprintf("%s · 功法评分 %d · %s", stageName, p.Score, strings.Join(sumParts, " · ")),
		Metrics: []web.CultivationMetric{
			{Label: "功法阶段", Value: stageName, Tone: "accent"},
			{Label: "功法评分", Value: fmt.Sprintf("%d", p.Score), Tone: "ok"},
			{Label: "已收集总数", Value: fmt.Sprintf("%d / %d", totalOwned, totalMax), Tone: "warn"},
		},
		SubSections: []web.CultivationSubSection{
			{
				Title:   "各品阶功法收集",
				Badge:   fmt.Sprintf("%d / %d 本", totalOwned, totalMax),
				Summary: "大道 / 正宗 / 旁门 / 普通（已获得 / 总数）",
				Pills:   pills,
			},
		},
	}
}

// collectLinkFateTeam 全队结缘总览（232/0 Mod_LinkFate_Base.get_link_fate_info）。
// 展示伏羲仙缘、女娲仙缘、神农仙缘、轩辕仙缘各自的结缘角色、结缘技能、缘石合计属性、缘石技能，以及装备的 5 颗缘石（等级/属性/技能）。
func (c *RoleDetailController) collectLinkFateTeam(ctx context.Context, sess *client.RoleSession, charName string, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildLinkFateInfoPacket(), protocol.ActionIDLinkFateInfo)
	if !ok {
		return notOpenCard("link_fate", "结缘", "team_shared", "232/0 结缘面板未开放")
	}
	info, err := protocol.ParseLinkFateInfoResponse(resp.Payload)
	if err != nil || info == nil {
		return notOpenCard("link_fate", "结缘", "team_shared", "结缘数据解析失败")
	}

	partnerByPRID := make(map[int32]web.RolePartnerSummary, len(partners))
	partnerByGameID := make(map[int32]web.RolePartnerSummary, len(partners))
	for _, p := range partners {
		if p.PlayerRoleID > 0 {
			partnerByPRID[p.PlayerRoleID] = p
		}
		if p.GameRoleID > 0 {
			partnerByGameID[p.GameRoleID] = p
		}
	}
	resolveRoleName := func(r protocol.LinkFateRole) string {
		if r.PlayerRoleID > 0 {
			if p, ok := partnerByPRID[r.PlayerRoleID]; ok {
				if p.IsMain && charName != "" {
					return charName
				}
				if p.Name != "" {
					return p.Name
				}
			}
		}
		if protocol.MainRoleIDs[int32(r.RoleID)] && charName != "" {
			return charName
		}
		if r.RoleID > 0 {
			if p, ok := partnerByGameID[int32(r.RoleID)]; ok {
				if p.IsMain && charName != "" {
					return charName
				}
				if p.Name != "" {
					return p.Name
				}
			}
			if nm := c.roleTypeName(int32(r.RoleID)); nm != "" {
				return nm
			}
		}
		return ""
	}

	dishByID := make(map[int8]protocol.LinkFateDish, len(info.Dishes))
	for _, d := range info.Dishes {
		dishByID[d.DishID] = d
	}

	dishOrder := []int8{
		protocol.LinkFateDishFuXi,
		protocol.LinkFateDishNvWa,
		protocol.LinkFateDishShenNong,
		protocol.LinkFateDishXuanYuan,
	}

	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	var sumParts []string
	activeDishCnt := 0

	for _, did := range dishOrder {
		dName := protocol.LinkFateDishName(did)
		dish, exists := dishByID[did]

		// 轩辕仙缘未解封特殊处理
		if did == protocol.LinkFateDishXuanYuan && info.SpecialLockFlag == protocol.LinkFateLock {
			metrics = append(metrics, web.CultivationMetric{
				Label: dName,
				Value: "未解封",
				Tone:  "muted",
			})
			items = append(items, web.CultivationItem{
				Title:    dName,
				Subtitle: "主角特有仙缘",
				Badge:    "未解封",
				Detail:   fmt.Sprintf("需消耗 1 个轩辕氏信物解封（当前持有 %d 个）", info.SpecialUnlockTokens),
				Tone:     "muted",
			})
			sumParts = append(sumParts, dName+" 未解封")
			continue
		}

		if !exists {
			dish = protocol.LinkFateDish{DishID: did}
		}

		// 1. 结缘角色
		var roleNames []string
		for _, r := range dish.Roles {
			if r.PlayerRoleID <= 0 && r.RoleID <= 0 {
				continue
			}
			if nm := resolveRoleName(r); nm != "" {
				roleNames = append(roleNames, nm)
			}
		}
		pairStr := "未结缘"
		if len(roleNames) > 0 {
			pairStr = strings.Join(roleNames, " ⇔ ")
			activeDishCnt++
		}

		// 2. 结缘技能
		mutSkill, mutOK, mutFallback := protocol.ResolveLinkFateActiveMutual(dish)
		mutLine := ""
		mutBadge := "未激活"
		mutTone := "muted"
		if mutOK {
			mutBadge = mutSkill.Name
			mutTone = "ok"
			mutLine = fmt.Sprintf("结缘技能 · %s：%s", mutSkill.Name, mutSkill.Description)
		} else if mutFallback.Name != "" {
			mutLine = fmt.Sprintf("结缘技能 · 未激活（%s可激活 %s：%s）", mutFallback.ConditionDesc, mutFallback.Name, mutFallback.Description)
		}
		if dish.AdvancedFlag > 0 {
			// 已进阶时，一阶 3 级永久激活，并可在一/二阶之间切换
			otherLevel := int16(0)
			if dish.AdvancedLevel == 0 {
				otherLevel = dish.AdvancedFlag
			}
			otherTiers := protocol.LinkFateMutualSkillsForDish(did, otherLevel)
			if len(otherTiers) > 0 {
				if otherLevel == 0 {
					mutLine += fmt.Sprintf("\n已进阶（一阶 %s 已永久解锁，当前启用二阶）", otherTiers[0].Name)
				} else {
					altDish := dish
					altDish.AdvancedLevel = otherLevel
					altName := otherTiers[len(otherTiers)-1].Name
					if altSkill, altOK, _ := protocol.ResolveLinkFateActiveMutual(altDish); altOK {
						altName = altSkill.Name
					}
					mutLine += fmt.Sprintf("\n已进阶（当前启用一阶，可切换二阶 %s）", altName)
				}
			}
		}

		// 3. 缘石技能（汇总当前装备缘石 + 进阶永久缘石；激励可叠加计数，其余去重）
		skillOrder := make([]int16, 0, 8)
		skillCounts := make(map[int16]int)
		addSkill := func(snID int16) {
			if snID <= 0 {
				return
			}
			if skillCounts[snID] == 0 {
				skillOrder = append(skillOrder, snID)
			}
			skillCounts[snID]++
		}
		for _, s := range dish.EquipStones {
			if s.PlayerStoneID > 0 {
				addSkill(s.SupernaturalID)
			}
		}
		for _, s := range dish.AdvancedStones {
			addSkill(s.SupernaturalID)
		}
		var stoneSkillParts []string
		for _, snID := range skillOrder {
			if sk, ok := protocol.LookupLinkFateSkill(snID); ok {
				if snID == protocol.LinkFateSupernaturalJiLi && skillCounts[snID] > 1 {
					stoneSkillParts = append(stoneSkillParts, fmt.Sprintf("%s×%d（%s）", sk.Name, skillCounts[snID], sk.Description))
				} else {
					stoneSkillParts = append(stoneSkillParts, fmt.Sprintf("%s（%s）", sk.Name, sk.Description))
				}
			}
		}
		skillLine := "缘石技能：暂无"
		if len(stoneSkillParts) > 0 {
			skillLine = "缘石技能：" + strings.Join(stoneSkillParts, " · ")
		}

		detail := mutLine
		if detail != "" {
			detail += "\n" + skillLine
		} else {
			detail = skillLine
		}

		// 4. 缘石属性合计（含 强力 / 激励 / 进阶永久缘石）
		totalAttrs := protocol.CalcLinkFateDishTotalAttrs(dish)
		baseAttrs := make([]string, 0, len(totalAttrs))
		for _, a := range totalAttrs {
			baseAttrs = append(baseAttrs, fmt.Sprintf("%s +%d", a.Label, a.Value))
		}
		baseLabel := "缘石属性合计"
		if len(dish.AdvancedStones) > 0 {
			baseLabel = fmt.Sprintf("缘石属性合计（含进阶永久 %d 颗）", len(dish.AdvancedStones))
		}

		// 5. 装备的 5 个缘石（名称、等级、属性、技能）
		jiliAddon := protocol.CalcLinkFateJiLiAddon(dish)
		eqStones := make([]protocol.LinkFateStone, 0, len(dish.EquipStones))
		for _, s := range dish.EquipStones {
			if s.PlayerStoneID > 0 {
				eqStones = append(eqStones, s)
			}
		}
		sort.Slice(eqStones, func(i, j int) bool {
			if eqStones[i].GridID != eqStones[j].GridID {
				return eqStones[i].GridID < eqStones[j].GridID
			}
			return eqStones[i].PlayerStoneID < eqStones[j].PlayerStoneID
		})

		stonePills := make([]web.CultivationAttrPill, 0, 5)
		for i := 0; i < 5; i++ {
			slotName := protocol.LinkFateSlotName(i)
			if i >= len(eqStones) {
				stonePills = append(stonePills, web.CultivationAttrPill{
					Text:    slotName,
					SubText: "未装备",
				})
				continue
			}
			st := eqStones[i]
			stName, _ := c.itemName(int32(st.ItemID))
			if stName == "" || strings.HasPrefix(stName, "道具 #") {
				stName = slotName
			}
			stAttrs := protocol.CalcLinkFateStoneAttrs(st, jiliAddon)
			var attrStrs []string
			for _, a := range stAttrs {
				attrStrs = append(attrStrs, fmt.Sprintf("%s +%d", a.Label, a.Value))
			}
			subLines := make([]string, 0, 2)
			if len(attrStrs) > 0 {
				subLines = append(subLines, strings.Join(attrStrs, " · "))
			}
			if st.SupernaturalID > 0 {
				if sk, ok := protocol.LookupLinkFateSkill(st.SupernaturalID); ok {
					subLines = append(subLines, fmt.Sprintf("技能：%s（%s）", sk.Name, sk.Description))
				}
			} else {
				subLines = append(subLines, "技能：无")
			}
			stonePills = append(stonePills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%s Lv.%d", stName, st.Level),
				SubText: strings.Join(subLines, "\n"),
			})
		}

		cardBadge := fmt.Sprintf("%d/5 缘石 · %s", len(eqStones), mutBadge)
		if dish.AdvancedFlag > 0 {
			cardBadge = fmt.Sprintf("已进阶 · %s", mutBadge)
		}
		metricVal := pairStr
		if mutOK {
			metricVal = fmt.Sprintf("%s（%s）", pairStr, mutSkill.Name)
		}
		metrics = append(metrics, web.CultivationMetric{
			Label: dName,
			Value: metricVal,
			Tone:  mutTone,
		})
		sumParts = append(sumParts, fmt.Sprintf("%s %s", dName, mutBadge))

		items = append(items, web.CultivationItem{
			Title:          dName,
			Subtitle:       pairStr,
			Badge:          cardBadge,
			Detail:         detail,
			BaseAttrsLabel: baseLabel,
			BaseAttrs:      baseAttrs,
			AttrPillsLabel: fmt.Sprintf("装备缘石（%d / 5）", len(eqStones)),
			AttrPills:      stonePills,
			Tone:           mutTone,
		})
	}

	return web.CultivationModuleCard{
		Key:     "link_fate",
		Name:    "结缘",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("已结缘 %d / 4", activeDishCnt),
		Summary: strings.Join(sumParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectEudemonsAndGems(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildEudemonsPanelPacket(), protocol.ActionIDEudemonsPanel)
	if !ok {
		return notOpenCard("eudemons", "山海幻兽", "team_shared", "693/0 山海幻兽未开放")
	}
	ep, err := protocol.ParseEudemonsPanelResult(resp.Payload)
	if err != nil || ep == nil || ep.Result != protocol.EudemonsResultSuccess {
		return notOpenCard("eudemons", "山海幻兽", "team_shared", "693/0 山海幻兽未开放")
	}

	// 693/1 已解锁皮肤（含对应 gem_id 的 +5% 属性加成）
	skinBonusCount := make(map[int32]int)
	if sResp, sOK := c.callReadOnly(ctx, sess, protocol.BuildEudemonsSkinsPacket(), protocol.ActionIDEudemonsSkins); sOK {
		if skins, sErr := protocol.ParseEudemonsSkinsResponse(sResp.Payload); sErr == nil {
			for _, sk := range skins {
				if sk.GemID > 0 {
					skinBonusCount[sk.GemID]++
				}
			}
		}
	}

	// 880/0 & 880/1 灵枢宝位
	var sp *protocol.EudemonsStonePanel
	stoneOpen := false
	if oResp, oOK := c.callReadOnly(ctx, sess, protocol.BuildEudemonsStoneFuncOpenPacket(), protocol.ActionIDEudemonsStoneFuncOpen); oOK {
		if opened, oErr := protocol.ParseEudemonsStoneFuncOpenResponse(oResp.Payload); oErr == nil && opened {
			stoneOpen = true
		}
	}
	if stoneOpen {
		if pResp, pOK := c.callReadOnly(ctx, sess, protocol.BuildEudemonsStonePanelPacket(), protocol.ActionIDEudemonsStonePanel); pOK {
			if parsed, pErr := protocol.ParseEudemonsStonePanelResponse(pResp.Payload); pErr == nil && parsed != nil && parsed.Result == protocol.EudemonsResultSuccess {
				sp = parsed
			}
		}
	}

	// 整理三条常规经脉（寒水 / 赤炎 / 苍翠）
	meridianByID := make(map[int32]protocol.EudemonsMeridian, len(ep.Meridians))
	for _, m := range ep.Meridians {
		meridianByID[m.ID] = m
	}

	var subSections []web.CultivationSubSection
	activeMeridians := 0
	totalInlaidGems := 0
	type gemAttrKey struct {
		attrID   int32
		attrType int32
	}
	// gemID -> attrID -> attr (保持官方 EudemonsData.attribute 按 gem_id 汇总口径)
	gemTotals := make(map[int32]map[gemAttrKey]int32)
	gemAttrOrder := make(map[int32][]gemAttrKey)
	gemCounts := make(map[int32]int)

	for _, meta := range protocol.EudemonsMeridiansMeta {
		m, exists := meridianByID[meta.ID]
		if !exists || m.IsActive == 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title:   meta.Name,
				Summary: fmt.Sprintf("未激活（需宝石总阶 %d 阶解锁，当前 %d/%d 阶）", meta.UnlockLevel, ep.StoneMaxLevel, meta.UnlockLevel),
				Badge:   "未激活",
			})
			continue
		}
		activeMeridians++
		byGrid := make(map[int32]protocol.EudemonsGemSlot, len(m.GemSlots))
		meridianStep := int32(0)
		for _, g := range m.GemSlots {
			byGrid[g.GridID] = g
			meridianStep += g.GemStep
			totalInlaidGems++
			gemCounts[g.GemID]++
			for _, a := range protocol.PhantomGemStepAttrs[[2]int32{g.GemID, g.GemStep}] {
				if gemTotals[g.GemID] == nil {
					gemTotals[g.GemID] = make(map[gemAttrKey]int32)
				}
				k := gemAttrKey{attrID: a.AttrID, attrType: a.AttrType}
				if _, seen := gemTotals[g.GemID][k]; !seen {
					gemAttrOrder[g.GemID] = append(gemAttrOrder[g.GemID], k)
				}
				gemTotals[g.GemID][k] += a.AttrVal
			}
		}

		maxGrid := meta.Grid
		if maxGrid <= 0 {
			maxGrid = 8
		}
		pills := make([]web.CultivationAttrPill, 0, maxGrid)
		for grid := int32(1); grid <= maxGrid; grid++ {
			g, ok := byGrid[grid]
			if !ok {
				pills = append(pills, web.CultivationAttrPill{
					Text:  fmt.Sprintf("%d号位 · 未镶嵌", grid),
					Color: "muted",
				})
				continue
			}
			gemName := protocol.PhantomGemNames[g.GemID]
			if gemName == "" {
				gemName = fmt.Sprintf("宝石#%d", g.GemID)
			}
			attrs := protocol.PhantomGemStepAttrs[[2]int32{g.GemID, g.GemStep}]
			attrStrs := make([]string, 0, len(attrs))
			for _, a := range attrs {
				attrStrs = append(attrStrs, protocol.FormatPhantomGemAttr(a))
			}
			subTxt := strings.Join(attrStrs, " · ")
			pills = append(pills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%d号位 · %s %d阶", grid, gemName, g.GemStep),
				SubText: subTxt,
				Hint:    fmt.Sprintf("%s %d号位：%s %d阶（%s）", meta.Name, grid, gemName, g.GemStep, subTxt),
			})
		}

		subSections = append(subSections, web.CultivationSubSection{
			Title:   meta.Name,
			Summary: fmt.Sprintf("已激活 · 已镶嵌 %d/%d 颗 · 共 %d 阶", len(m.GemSlots), maxGrid, meridianStep),
			Badge:   fmt.Sprintf("%d/%d 颗 · %d 阶", len(m.GemSlots), maxGrid, meridianStep),
			Pills:   pills,
		})
	}

	// 灵枢宝位（魄金 / 魂木 / 志水 / 神火 / 意土 5 条并排）
	totalStoneInlaid := 0
	totalStoneStep := ep.TotalStoneStep
	if sp != nil {
		totalStoneStep = sp.TotalStep
		stoneMeridianByID := make(map[int32]protocol.EudemonsStoneMeridian, len(sp.Meridians))
		for _, sm := range sp.Meridians {
			stoneMeridianByID[sm.ID] = sm
		}
		stonePills := make([]web.CultivationAttrPill, 0, len(protocol.EudemonsStoneMeridiansMeta))
		for _, smMeta := range protocol.EudemonsStoneMeridiansMeta {
			sm := stoneMeridianByID[smMeta.ID]
			slots := append([]protocol.EudemonsStoneSlot(nil), sm.StoneSlots...)
			sort.Slice(slots, func(i, j int) bool { return slots[i].GridID < slots[j].GridID })
			totalStoneInlaid += len(slots)
			if len(slots) == 0 {
				stonePills = append(stonePills, web.CultivationAttrPill{
					Text:    smMeta.Name,
					SubText: "未镶嵌灵玉",
					Color:   "muted",
				})
				continue
			}
			var lines []string
			var hints []string
			mStep := int32(0)
			for _, st := range slots {
				mStep += st.Step
				tm, ok := protocol.EudemonsStoneTypesMeta[st.StoneID]
				stName := tm.Name
				if !ok || stName == "" {
					stName = fmt.Sprintf("灵玉#%d", st.StoneID)
				}
				attrStr := fmt.Sprintf("%s +%d", protocol.WarAttributeName(tm.AttrID), st.AttrValue)
				line := fmt.Sprintf("%s %d阶 · %s", stName, st.Step, attrStr)
				hint := fmt.Sprintf("%d号位 %s %d阶：%s", st.GridID, stName, st.Step, attrStr)
				if st.SkillLevel > 0 && tm.SkillID > 0 {
					skName, skDesc := protocol.FormatEudemonsStoneSkillDesc(tm.SkillID, st.SkillLevel)
					line += fmt.Sprintf(" · %sLv.%d", skName, st.SkillLevel)
					if skDesc != "" {
						hint += fmt.Sprintf("（%sLv.%d：%s）", skName, st.SkillLevel, skDesc)
					}
				}
				lines = append(lines, line)
				hints = append(hints, hint)
			}
			stonePills = append(stonePills, web.CultivationAttrPill{
				Text:    smMeta.Name,
				Badge:   fmt.Sprintf("%d颗·%d阶", len(slots), mStep),
				SubText: strings.Join(lines, "\n"),
				Hint:    strings.Join(hints, "\n"),
			})
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "灵枢宝位",
			Summary: fmt.Sprintf("已开启 · 已镶嵌 %d 颗灵玉 · 总阶 %d 阶", totalStoneInlaid, totalStoneStep),
			Badge:   fmt.Sprintf("%d 颗 · %d 阶", totalStoneInlaid, totalStoneStep),
			Pills:   stonePills,
		})
	} else {
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "灵枢宝位",
			Summary: "未开启",
			Badge:   "未开启",
		})
	}

	// 幻兽绝技
	beastStep, beastNext := protocol.ResolveEudemonsSkillStep(ep.StoneMaxLevel, protocol.EudemonsBeastSkillSteps)
	beastByGrid := make(map[int32]int32, len(ep.BeastSkill))
	maxBeastGrid := int32(3)
	for _, pair := range ep.BeastSkill {
		itemID, gridID := pair[0], pair[1]
		if gridID > 0 {
			beastByGrid[gridID] = itemID
			if gridID > maxBeastGrid {
				maxBeastGrid = gridID
			}
		}
	}
	beastPills := make([]web.CultivationAttrPill, 0, maxBeastGrid)
	equippedBeastSpecial := 0
	for g := int32(1); g <= maxBeastGrid; g++ {
		itemID, has := beastByGrid[g]
		if !has {
			beastPills = append(beastPills, web.CultivationAttrPill{
				Text:  fmt.Sprintf("%d号位 · 未装备", g),
				Color: "muted",
			})
			continue
		}
		if itemID > 0 {
			equippedBeastSpecial++
		}
		meta, ok := protocol.EudemonsBeastSkillMeta[[2]int32{itemID, beastStep}]
		if !ok {
			meta = protocol.EudemonsBeastSkillMeta[[2]int32{itemID, 1}]
		}
		skName := meta.Name
		if skName == "" {
			if itemID == 0 {
				skName = fmt.Sprintf("幻兽普攻%d阶", beastStep)
			} else {
				skName = fmt.Sprintf("绝技#%d", itemID)
			}
		}
		pill := web.CultivationAttrPill{
			Text:    fmt.Sprintf("%d号位 · %s", g, skName),
			SubText: meta.Desc,
			Hint:    meta.Desc,
		}
		if itemID > 0 {
			pill.Highlight = true
			pill.Badge = "已装备"
		} else {
			pill.Badge = "默认"
		}
		beastPills = append(beastPills, pill)
	}
	beastSummary := fmt.Sprintf("当前 %d 阶（已满阶）", beastStep)
	if beastNext > 0 {
		beastSummary = fmt.Sprintf("当前 %d 阶 · 宝石总阶达 %d 阶升至 %d 阶（%d/%d）", beastStep, beastNext, beastStep+1, ep.StoneMaxLevel, beastNext)
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title:   "幻兽绝技",
		Summary: beastSummary,
		Badge:   fmt.Sprintf("%d 阶 · 绝技 %d/%d", beastStep, equippedBeastSpecial, maxBeastGrid),
		Pills:   beastPills,
	})

	// 幻兽被动
	passiveStep, passiveNext := protocol.ResolveEudemonsSkillStep(ep.StoneMaxLevel, protocol.EudemonsPassiveSkillSteps)
	extraPassiveUnlocked := totalStoneStep >= protocol.EudemonsStonePassiveUnlockStep
	passiveByGrid := make(map[int32]int32, len(ep.PassiveSkill))
	maxPassiveGrid := int32(4)
	for _, pair := range ep.PassiveSkill {
		itemID, gridID := pair[0], pair[1]
		if gridID > 0 {
			passiveByGrid[gridID] = itemID
			if gridID > maxPassiveGrid {
				maxPassiveGrid = gridID
			}
		}
	}
	passivePills := make([]web.CultivationAttrPill, 0, maxPassiveGrid)
	equippedPassive := 0
	for g := int32(1); g <= maxPassiveGrid; g++ {
		itemID := passiveByGrid[g]
		if itemID > 0 {
			equippedPassive++
			meta, ok := protocol.EudemonsPassiveSkillMeta[[2]int32{itemID, passiveStep}]
			if !ok {
				meta = protocol.EudemonsPassiveSkillMeta[[2]int32{itemID, 1}]
			}
			skName := meta.Name
			if skName == "" {
				skName = fmt.Sprintf("被动#%d", itemID)
			}
			passivePills = append(passivePills, web.CultivationAttrPill{
				Text:      fmt.Sprintf("%d号位 · %s", g, skName),
				SubText:   meta.Desc,
				Hint:      meta.Desc,
				Highlight: true,
				Badge:     "已装备",
			})
			continue
		}
		if g == 4 && !extraPassiveUnlocked {
			passivePills = append(passivePills, web.CultivationAttrPill{
				Text:    "4号位（额外槽） · 未解锁",
				SubText: fmt.Sprintf("需灵玉总阶 %d 阶解锁（当前 %d/%d 阶）", protocol.EudemonsStonePassiveUnlockStep, totalStoneStep, protocol.EudemonsStonePassiveUnlockStep),
				Color:   "muted",
			})
			continue
		}
		passivePills = append(passivePills, web.CultivationAttrPill{
			Text:  fmt.Sprintf("%d号位 · 未装备", g),
			Color: "muted",
		})
	}
	passiveSummary := fmt.Sprintf("当前 %d 阶（已满阶）", passiveStep)
	if passiveNext > 0 {
		passiveSummary = fmt.Sprintf("当前 %d 阶 · 宝石总阶达 %d 阶升至 %d 阶（%d/%d）", passiveStep, passiveNext, passiveStep+1, ep.StoneMaxLevel, passiveNext)
	}
	if extraPassiveUnlocked {
		passiveSummary += " · 额外被动槽已解锁"
	} else {
		passiveSummary += fmt.Sprintf(" · 额外槽灵玉 %d/%d 阶", totalStoneStep, protocol.EudemonsStonePassiveUnlockStep)
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title:   "幻兽被动",
		Summary: passiveSummary,
		Badge:   fmt.Sprintf("%d 阶 · 已装 %d 项", passiveStep, equippedPassive),
		Pills:   passivePills,
	})

	// 属性总览（常规宝石汇总 + 皮肤 +5% 增益 + 灵枢灵玉总属性/技能）
	var overviewPills []web.CultivationAttrPill
	var boostedGems []string
	var gemIDs []int32
	for gid := range gemTotals {
		gemIDs = append(gemIDs, gid)
	}
	sort.Slice(gemIDs, func(i, j int) bool { return gemIDs[i] < gemIDs[j] })
	for _, gid := range gemIDs {
		gName := protocol.PhantomGemNames[gid]
		if gName == "" {
			gName = fmt.Sprintf("宝石#%d", gid)
		}
		boostCnt := skinBonusCount[gid]
		if boostCnt > 0 {
			boostedGems = append(boostedGems, fmt.Sprintf("%s +%d%%", gName, boostCnt*5))
		}
		var attrTexts []string
		for _, k := range gemAttrOrder[gid] {
			val := protocol.ApplySkinGemBonus(gemTotals[gid][k], boostCnt)
			attrTexts = append(attrTexts, protocol.FormatPhantomGemAttr(protocol.PhantomGemAttr{
				AttrID:   k.attrID,
				AttrType: k.attrType,
				AttrVal:  val,
			}))
		}
		sub := fmt.Sprintf("%s ×%d", gName, gemCounts[gid])
		if boostCnt > 0 {
			sub += fmt.Sprintf(" · 皮肤+%d%%", boostCnt*5)
		}
		overviewPills = append(overviewPills, web.CultivationAttrPill{
			Text:    strings.Join(attrTexts, " · "),
			SubText: sub,
			Hint:    fmt.Sprintf("%s（%s）：%s", gName, sub, strings.Join(attrTexts, "，")),
		})
	}

	// 追加灵枢宝位总属性与技能
	if sp != nil {
		taList := append([]protocol.EudemonsStoneTotalAttr(nil), sp.TotalAttrList...)
		sort.Slice(taList, func(i, j int) bool { return taList[i].StoneID < taList[j].StoneID })
		for _, ta := range taList {
			if ta.TotalAttrValue <= 0 && ta.TotalSkillLevel <= 0 {
				continue
			}
			tm, ok := protocol.EudemonsStoneTypesMeta[ta.StoneID]
			stName := tm.Name
			if !ok || stName == "" {
				stName = fmt.Sprintf("灵玉#%d", ta.StoneID)
			}
			attrStr := fmt.Sprintf("%s +%d", protocol.WarAttributeName(tm.AttrID), ta.TotalAttrValue)
			sub := fmt.Sprintf("灵枢 · %s", stName)
			hint := fmt.Sprintf("灵枢 %s：%s", stName, attrStr)
			if ta.TotalSkillLevel > 0 && tm.SkillID > 0 {
				skName, skDesc := protocol.FormatEudemonsStoneSkillDesc(tm.SkillID, ta.TotalSkillLevel)
				sub += fmt.Sprintf(" · %s Lv.%d", skName, ta.TotalSkillLevel)
				if skDesc != "" {
					hint += fmt.Sprintf("\n%s Lv.%d：%s", skName, ta.TotalSkillLevel, skDesc)
				}
			}
			overviewPills = append(overviewPills, web.CultivationAttrPill{
				Text:    attrStr,
				SubText: sub,
				Hint:    hint,
			})
		}
	}

	overviewSummary := fmt.Sprintf("来自 %d 颗经脉宝石", totalInlaidGems)
	if sp != nil && totalStoneInlaid > 0 {
		overviewSummary += fmt.Sprintf(" + %d 颗灵枢灵玉", totalStoneInlaid)
	}
	if len(boostedGems) > 0 {
		overviewSummary += " · 皮肤加成：" + strings.Join(boostedGems, "、")
	}
	if len(overviewPills) == 0 {
		overviewPills = []web.CultivationAttrPill{{Text: "暂未镶嵌宝石或灵玉", Color: "muted"}}
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title:   "属性总览",
		Summary: overviewSummary,
		Badge:   fmt.Sprintf("%d 项", len(overviewPills)),
		Pills:   overviewPills,
	})

	// 灵枢共鸣效果（仅在有激活或进度时展示）
	if sp != nil && len(sp.EffectList) > 0 {
		efList := append([]protocol.EudemonsStoneEffectEntry(nil), sp.EffectList...)
		sort.Slice(efList, func(i, j int) bool { return efList[i].EffectTypeID < efList[j].EffectTypeID })
		var efPills []web.CultivationAttrPill
		activeEfCnt := 0
		for _, ef := range efList {
			cur, next := protocol.LookupEudemonsStoneEffect(ef.EffectTypeID, ef.EffectID)
			if cur == nil {
				continue
			}
			isActive := ef.Level >= cur.StoneStep
			if isActive {
				activeEfCnt++
			}
			if !isActive && ef.Level == 0 {
				continue
			}
			pill := web.CultivationAttrPill{
				Text: cur.Name,
				Hint: cur.Desc,
			}
			if isActive {
				pill.Highlight = true
				pill.SubText = cur.Desc
				pill.Badge = fmt.Sprintf("已激活·%d阶", ef.Level)
				if next != nil {
					pill.Hint += fmt.Sprintf("\n下一阶 %s：需 %d 阶（当前 %d/%d）", next.Name, next.StoneStep, ef.Level, next.StoneStep)
				}
			} else {
				pill.SubText = fmt.Sprintf("未激活 · 需对应灵玉 %d 阶（悬停查看效果）", cur.StoneStep)
				pill.Badge = fmt.Sprintf("%d/%d阶", ef.Level, cur.StoneStep)
				pill.Color = "muted"
			}
			efPills = append(efPills, pill)
		}
		if len(efPills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title:   "灵枢共鸣",
				Summary: fmt.Sprintf("已激活 %d 项灵玉共鸣效果", activeEfCnt),
				Badge:   fmt.Sprintf("%d 项激活", activeEfCnt),
				Pills:   efPills,
			})
		}
	}

	skinName := protocol.EudemonsSkinNames[ep.SkinID]
	if skinName == "" {
		skinName = fmt.Sprintf("皮肤#%d", ep.SkinID)
	}
	stoneVal := "未开启"
	stoneTone := ""
	if sp != nil {
		stoneVal = fmt.Sprintf("%d 阶（%d 颗）", totalStoneStep, totalStoneInlaid)
		stoneTone = "ok"
	}
	metrics := []web.CultivationMetric{
		{Label: "经脉激活", Value: fmt.Sprintf("%d / %d 条（%d 颗）", activeMeridians, len(protocol.EudemonsMeridiansMeta), totalInlaidGems), Tone: "accent"},
		{Label: "宝石总阶数", Value: fmt.Sprintf("%d 阶", ep.StoneMaxLevel), Tone: "ok"},
		{Label: "灵枢宝位", Value: stoneVal, Tone: stoneTone},
		{Label: "当前幻兽", Value: skinName},
	}

	badge := fmt.Sprintf("宝石 %d 阶", ep.StoneMaxLevel)
	if sp != nil {
		badge = fmt.Sprintf("宝石 %d 阶 · 灵玉 %d 阶", ep.StoneMaxLevel, totalStoneStep)
	}
	summary := fmt.Sprintf("经脉 %d/%d 激活（镶嵌 %d 颗） · 绝技 %d 阶 · 被动 %d 阶", activeMeridians, len(protocol.EudemonsMeridiansMeta), totalInlaidGems, beastStep, passiveStep)
	if sp != nil {
		summary += fmt.Sprintf(" · 灵枢灵玉 %d 颗（%d 阶）", totalStoneInlaid, totalStoneStep)
	}

	return web.CultivationModuleCard{
		Key:         "eudemons",
		Name:        "山海幻兽",
		Group:       "team_shared",
		Status:      "ok",
		Badge:       badge,
		Summary:     summary,
		Metrics:     metrics,
		SubSections: subSections,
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

// collectMagicArms 展示单角色「神兵」（131/3 Mod_MagicArms_Base.get_magic_arms_info）：
// 神兵属性（含基础值与冶炼加成）、探索进度（如 太初3阶）、冶炼加成（百分比及 6 档冶炼技能）、魂技详情。
func (c *RoleDetailController) collectMagicArms(ctx context.Context, sess *client.RoleSession, playerRoleID int32, jobName string) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicArmsGetInfoPacket(), protocol.ActionIDMagicArmsGetInfo)
	if !ok {
		return notOpenCard("magic_arms", "神兵", "equip", "131/3 神兵面板未开放或无回包")
	}
	info, err := protocol.ParseMagicArmsGetInfoResponse(resp.Payload)
	if err != nil || info == nil {
		return notOpenCard("magic_arms", "神兵", "equip", "神兵数据解析失败")
	}
	arm := info.FindByPlayerRoleID(playerRoleID)
	if arm == nil {
		return notOpenCard("magic_arms", "神兵", "equip", "当前角色暂未装备神兵")
	}

	stageMeta, hasStage := protocol.MagicArmStagesByID[arm.MagicArmsID]
	stageName := fmt.Sprintf("神兵 #%d", arm.MagicArmsID)
	armFamily := "神兵"
	if hasStage {
		if stageMeta.StageName != "" {
			stageName = stageMeta.StageName
		}
		if stageMeta.Name != "" {
			armFamily = stageMeta.Name
		}
	}

	addition := arm.Addition
	if addition < 0 {
		addition = 0
	}

	// 1. 神兵属性（严格按官方 MagicArmsEquipt.tabTo / MagicArmsUpgrade.updateMagicArmsInfo 规则）
	attackLabel := "普攻"
	if jobName == "术士" || jobName == "天师" {
		attackLabel = "法攻"
	}
	fmtAttr := func(label string, base int64, add int64) (web.CultivationAttrPill, bool) {
		if base <= 0 && add <= 0 {
			return web.CultivationAttrPill{}, false
		}
		text := fmt.Sprintf("%s +%d", label, base)
		if add > 0 {
			text = fmt.Sprintf("%s +%d (+%d)", label, base, add)
		}
		return web.CultivationAttrPill{Text: text}, true
	}
	rawAttrs := []struct {
		label string
		base  int64
		add   int64
	}{
		{"生命", arm.Health, int64(arm.HealthAddition)},
		{attackLabel, int64(arm.Attack), int64(arm.AttackAddition)},
		{"普防", int64(arm.Defense), int64(arm.DefenseAddition)},
		{"绝攻", int64(arm.StuntAttack), int64(arm.StuntAttackAddition)},
		{"绝防", int64(arm.StuntDefense), int64(arm.StuntDefenseAddition)},
		{"暴击", int64(arm.Critical) * 10, int64(protocol.MagicArmCeilDiv10(arm.CriticalAddition))},
		{"必杀", int64(arm.Kill) * 10, int64(protocol.MagicArmCeilDiv10(arm.KillAddition))},
		{"守护", int64(arm.Protect) * 10, int64(protocol.MagicArmCeilDiv10(arm.ProtectAddition))},
		{"韧性", int64(arm.BreakCritical) * 10, int64(protocol.MagicArmCeilDiv10(arm.BreakCriticalAddition))},
		{"闪避", int64(arm.Dodge) * 10, int64(protocol.MagicArmCeilDiv10(arm.DodgeAddition))},
		{"命中", int64(arm.Hit) * 10, int64(protocol.MagicArmCeilDiv10(arm.HitAddition))},
		{"挡格", int64(arm.Block) * 10, int64(protocol.MagicArmCeilDiv10(arm.BlockAddition))},
	}
	var attrPills []web.CultivationAttrPill
	for _, a := range rawAttrs {
		if pill, okP := fmtAttr(a.label, a.base, a.add); okP {
			attrPills = append(attrPills, pill)
		}
	}

	// 2. 冶炼加成技能（60% / 70% / 80% / 90% / 95% / 100%）
	unlockedSmelt := 0
	smeltPills := make([]web.CultivationAttrPill, 0, len(protocol.MagicArmSmeltSkills))
	for _, sk := range protocol.MagicArmSmeltSkills {
		unlocked := addition >= sk.NeedAddition
		stateText := fmt.Sprintf("冶炼 %d%% · 未解锁", sk.NeedAddition)
		if unlocked {
			unlockedSmelt++
			stateText = fmt.Sprintf("冶炼 %d%% · 已激活", sk.NeedAddition)
		}
		smeltPills = append(smeltPills, web.CultivationAttrPill{
			Text:    sk.BonusText,
			SubText: stateText,
			Hint:    sk.Desc,
		})
	}

	// 3. 魂技详情（按槽位 grid_id 升序，同时统计绝世/非凡/普通数量）
	sortedSkills := append([]protocol.MagicArmSoulSkillSlot(nil), arm.SoulSkills...)
	sort.Slice(sortedSkills, func(i, j int) bool {
		if sortedSkills[i].GridID != sortedSkills[j].GridID {
			return sortedSkills[i].GridID < sortedSkills[j].GridID
		}
		return sortedSkills[i].SoulSkillID < sortedSkills[j].SoulSkillID
	})
	typeCounts := map[int32]int{}
	var skillPills []web.CultivationAttrPill
	for idx, slot := range sortedSkills {
		meta, okM := protocol.MagicArmSoulSkillsByID[slot.SoulSkillID]
		skName := fmt.Sprintf("魂技 #%d", slot.SoulSkillID)
		typeName := ""
		skDesc := ""
		if okM {
			if meta.Name != "" {
				skName = meta.Name
			}
			typeName = meta.TypeName
			skDesc = meta.Desc
			typeCounts[meta.TypeID]++
		}
		title := fmt.Sprintf("%d. 【%s】", idx+1, skName)
		if typeName != "" {
			title = fmt.Sprintf("%d. 【%s】· %s", idx+1, skName, typeName)
		}
		skillPills = append(skillPills, web.CultivationAttrPill{
			Text:    title,
			SubText: skDesc,
			Hint:    fmt.Sprintf("槽位 %d · %s：%s", slot.GridID, skName, skDesc),
		})
	}

	maxGrids := protocol.MagicArmSoulSkillGridCount(arm.MagicArmsID)
	if int32(len(sortedSkills)) > maxGrids {
		maxGrids = int32(len(sortedSkills))
	}

	var typeParts []string
	for _, tid := range []int32{3, 2, 1} {
		if cnt := typeCounts[tid]; cnt > 0 {
			shortName := strings.TrimSuffix(protocol.MagicArmSoulSkillTypesByID[tid], "魂技")
			if shortName == "" {
				shortName = fmt.Sprintf("T%d", tid)
			}
			typeParts = append(typeParts, fmt.Sprintf("%s %d", shortName, cnt))
		}
	}
	skillDist := "暂未镶嵌"
	if len(typeParts) > 0 {
		skillDist = strings.Join(typeParts, " · ")
	}

	var subSections []web.CultivationSubSection
	if len(attrPills) > 0 {
		attrSummary := ""
		if addition > 0 {
			attrSummary = "括号内为冶炼加成属性"
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "神兵属性",
			Summary: attrSummary,
			Badge:   fmt.Sprintf("%s · %d 项", stageName, len(attrPills)),
			Pills:   attrPills,
		})
	}
	subSections = append(subSections, web.CultivationSubSection{
		Title: "冶炼加成",
		Badge: fmt.Sprintf("冶炼 %d%% · 已激活 %d/%d", addition, unlockedSmelt, len(protocol.MagicArmSmeltSkills)),
		Pills: smeltPills,
	})
	if len(skillPills) > 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "魂技详情",
			Summary: skillDist,
			Badge:   fmt.Sprintf("已镶嵌 %d/%d", len(skillPills), maxGrids),
			Pills:   skillPills,
		})
	} else {
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "魂技详情",
			Summary: "当前神兵暂未镶嵌魂技",
			Badge:   fmt.Sprintf("0/%d", maxGrids),
		})
	}

	smeltTone := ""
	if addition >= 100 {
		smeltTone = "ok"
	} else if addition >= 60 {
		smeltTone = "accent"
	}
	badge := stageName
	if addition > 0 {
		badge = fmt.Sprintf("%s · 冶炼 %d%%", stageName, addition)
	}
	summary := fmt.Sprintf("%s（%s），冶炼加成 %d%%，已镶嵌 %d/%d 个魂技", armFamily, stageName, addition, len(sortedSkills), maxGrids)
	if len(typeParts) > 0 {
		summary += fmt.Sprintf("（%s）", skillDist)
	}

	return web.CultivationModuleCard{
		Key:     "magic_arms",
		Name:    "神兵",
		Group:   "equip",
		Status:  "ok",
		Badge:   badge,
		Summary: summary,
		Metrics: []web.CultivationMetric{
			{Label: "探索进度", Value: stageName, Tone: "ok"},
			{Label: "冶炼加成", Value: fmt.Sprintf("%d%%", addition), Tone: smeltTone},
			{Label: "魂技槽位", Value: fmt.Sprintf("%d / %d", len(sortedSkills), maxGrids), Tone: "accent"},
			{Label: "魂技分布", Value: skillDist},
		},
		SubSections: subSections,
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
					ColorLabel: lm.TypeName,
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
			Text:  fmt.Sprintf("6件%d星圣器 (6/6)：先攻值 +%d", starSuite.ActiveStar, starSuite.ActiveFirstAtk),
			IsMax: starSuite.ActiveStar >= 6,
			Hint:  "星级套装先攻加成（满档：6件6星圣器提供 +5000 先攻）",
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
			Text:  lingSuite.ActiveLabel,
			IsMax: lingSuite.ActivePercent >= 5,
			Hint:  fmt.Sprintf("当前嵌灵：浮金 %d · 秘银 %d · 赤铜 %d（共 %d 颗）", lingSuite.FuJinCount, lingSuite.MiYinCount, lingSuite.ChiTongCount, lingSuite.TotalCount),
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
			Text:  fmt.Sprintf("36件圣器达成（总Lv.%d）：抵御等级 +%d、抵御概率 +%d", totalRoleLv, antiEffect, antiProb),
			IsMax: totalRoleLv >= 300,
			Hint:  fmt.Sprintf("全号圣器共 %d 件（需集齐 36 件激活，按本角色圣器总等级提升）", totalAccountWeapons),
		})
	} else {
		bonusPills = append(bonusPills, web.CultivationAttrPill{
			Text:       fmt.Sprintf("集齐36件圣器激活抵御 (%d/36)", totalAccountWeapons),
			Color:      "muted",
			ColorLabel: "未达",
			Hint:       "全号（所有角色已穿戴 + 圣器背包）集齐 36 件圣器后激活抵御等级与抵御概率",
		})
	}

	_ = bonusBadges
	subSections := []web.CultivationSubSection{
		{
			Title:   "属性加成",
			Summary: fmt.Sprintf("浮金 %d · 秘银 %d · 赤铜 %d · 全号圣器 %d 件", lingSuite.FuJinCount, lingSuite.MiYinCount, lingSuite.ChiTongCount, totalAccountWeapons),
			Pills:   bonusPills,
		},
	}

	metrics := []web.CultivationMetric{
		{Label: "当前佩戴", Value: fmt.Sprintf("%d 件", len(roleWeapons)), Tone: "warn"},
		{Label: "圣器总等级", Value: fmt.Sprintf("%d 级", totalRoleLv), Tone: "accent"},
		{Label: "已嵌灵材", Value: fmt.Sprintf("%d 颗", lingSuite.TotalCount), Tone: func() string {
			if lingSuite.TotalCount > 0 {
				return "ok"
			}
			return "muted"
		}()},
	}

	summary := ""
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

// collectFiveElementsRoleOnly 展示当前角色的「五行」：
// 五行仙石等级、五行属性、加成属性、五行技能（不展示当前装备的五行之灵）。
func (c *RoleDetailController) collectFiveElementsRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32, isMain bool) web.CultivationModuleCard {
	var stoneLevel int32
	var props []protocol.FiveElementProp
	var nowExp, totalExp int32
	var stoneID int32
	gotBase := false

	if isMain {
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleFiveElementsPacket(playerRoleID), protocol.ActionIDRoleFiveElements); ok {
			if fe, err := protocol.ParseRoleFiveElementsResponse(resp.Payload); err == nil && fe != nil {
				gotBase = true
				stoneLevel = int32(fe.NowLevel)
				nowExp = fe.NowExp
				totalExp = fe.TotalExp
				props = fe.Props
			}
		}
	} else {
		// 伙伴查 168/7 get_player_role_five_elements_stone 定位仙石 ID、等级与基础属性
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsRoleStonePacket(), protocol.ActionIDFiveElementsRoleStone); ok {
			if stones, err := protocol.ParseFiveElementsRoleStoneResponse(resp.Payload); err == nil {
				gotBase = true
				for _, st := range stones {
					if st.PlayerRoleID == playerRoleID {
						stoneLevel = int32(st.StoneLevel)
						stoneID = st.PlayerStoneID
						props = st.Props
						break
					}
				}
			}
		}
	}

	// 可选查询 532/3 five_elements_stone_info 获取当前角色所赋属的元素系别（金/木/水/火/土），
	// 同时在 168/7 未匹配到伙伴仙石时按 gameRoleID 兜底找回 PlayerStoneID 与 StoneLevel。
	var elemPropID uint8
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsDiskStoneInfoPacket(), protocol.ActionIDFiveElementsDiskStoneInfo); ok {
		if sp, err := protocol.ParseFiveElementsDiskStoneInfoResponse(resp.Payload); err == nil && sp != nil {
			if isMain {
				elemPropID = sp.MainRolePropertyID
			} else {
				for _, st := range sp.Stones {
					if (stoneID > 0 && st.PlayerStoneID == stoneID) || (gameRoleID > 0 && st.RoleID == gameRoleID) {
						elemPropID = st.PropertyID
						if stoneID == 0 && st.PlayerStoneID > 0 {
							stoneID = st.PlayerStoneID
						}
						if stoneLevel == 0 && st.StoneLevel > 0 {
							stoneLevel = st.StoneLevel
						}
						break
					}
				}
			}
		}
	}

	// 对齐 FiveElementsPackView.get_role_five_elements：
	// 伙伴佩戴了五行仙石但 168/7 未带出属性列表时，用 168/1(0, stoneID) 拉取完整五行属性与经验。
	if !isMain && len(props) == 0 && stoneID > 0 {
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleFiveElementsWithStonePacket(0, stoneID), protocol.ActionIDRoleFiveElements); ok {
			if fe, err := protocol.ParseRoleFiveElementsResponse(resp.Payload); err == nil && fe != nil {
				gotBase = true
				if stoneLevel == 0 && fe.NowLevel > 0 {
					stoneLevel = int32(fe.NowLevel)
				}
				nowExp = fe.NowExp
				totalExp = fe.TotalExp
				props = fe.Props
			}
		}
	}
	if !isMain && !gotBase {
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleFiveElementsPacket(playerRoleID), protocol.ActionIDRoleFiveElements); ok {
			if fe, err := protocol.ParseRoleFiveElementsResponse(resp.Payload); err == nil && fe != nil {
				gotBase = true
				stoneLevel = int32(fe.NowLevel)
				nowExp = fe.NowExp
				totalExp = fe.TotalExp
				props = fe.Props
			}
		}
	}
	if !gotBase {
		return notOpenCard("five_elements", "五行", "inner", "168/1 五行系统未开放")
	}

	// 1. 五行属性 & 加成属性（来自 property_list 的 value 与 addition_value）
	var basePropPills []web.CultivationAttrPill
	var addPropPills []web.CultivationAttrPill
	sort.Slice(props, func(i, j int) bool { return props[i].Type < props[j].Type })
	for _, pr := range props {
		pName := protocol.FiveElementPropName(pr.Type)
		if pr.Value > 0 {
			basePropPills = append(basePropPills, web.CultivationAttrPill{
				Text: fmt.Sprintf("%s +%d", pName, pr.Value),
			})
		}
		if pr.Extra > 0 {
			addPropPills = append(addPropPills, web.CultivationAttrPill{
				Text: fmt.Sprintf("%s +%d", pName, pr.Extra),
			})
		}
	}

	// 补充 168/11 已激活的五行属性百分比加成阶位（金/木/水/火/土一阶/二阶）
	// 官方参数：主角传 0（FiveElementsView），伙伴仙石传 player_stone_id（FiveElementsPackView）。
	var elemBonusPills []web.CultivationAttrPill
	if isMain || stoneID > 0 {
		addTargetID := int32(0)
		if !isMain {
			addTargetID = stoneID
		}
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsAttrAdditionPacket(addTargetID), protocol.ActionIDFiveElementsAttrAddition); ok {
			if list, err := protocol.ParseFiveElementsAttrAdditionResponse(resp.Payload); err == nil {
				sort.Slice(list, func(i, j int) bool { return list[i].AdditionID < list[j].AdditionID })
				for _, e := range list {
					if !e.IsActive {
						continue
					}
					if meta, okM := protocol.FiveElementAttrAdditionCatalog[e.AdditionID]; okM {
						elemBonusPills = append(elemBonusPills, web.CultivationAttrPill{
							Text:    meta.Name,
							SubText: meta.BonusSummary,
							Hint:    fmt.Sprintf("%s（%s）· 需求 Lv.%d", meta.Name, meta.BonusSummary, meta.NeedLevel),
						})
					}
				}
			}
		}
	}

	// 2. 五行技能：主角查 168/5；伙伴按仙石等级解锁 ElementRoleSkillList
	var skillPills []web.CultivationAttrPill
	skillBadge := "未激活"
	skillMetricVal := "未激活"
	skillSummary := ""
	if isMain {
		if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsSkillStatusPacket(), protocol.ActionIDFiveElementsSkillStatus); ok {
			if sk, err := protocol.ParseFiveElementsSkillStatusResponse(resp.Payload); err == nil && sk != nil {
				sort.Slice(sk.Skills, func(i, j int) bool { return sk.Skills[i].ArtID < sk.Skills[j].ArtID })
				usedName := ""
				activeCnt := 0
				for _, s := range sk.Skills {
					meta, okM := protocol.FiveElementArtCatalog[s.ArtID]
					sName := fmt.Sprintf("五行技#%d", s.ArtID)
					desc := ""
					if okM {
						sName = meta.Name
						desc = meta.Desc
					}
					if s.IsUsed {
						usedName = sName
						activeCnt++
						skillPills = append(skillPills, web.CultivationAttrPill{
							Text:      sName,
							Badge:     "使用中",
							Highlight: true,
							Hint:      desc,
						})
					} else if s.IsActive {
						activeCnt++
						skillPills = append(skillPills, web.CultivationAttrPill{
							Text: sName,
							Hint: desc,
						})
					}
				}
				if usedName != "" {
					skillBadge = "使用：" + usedName
					skillMetricVal = usedName
					skillSummary = fmt.Sprintf("当前装备「%s」，共已激活 %d 项主角五行技能", usedName, activeCnt)
				} else if activeCnt > 0 {
					skillBadge = fmt.Sprintf("已激活 %d 项", activeCnt)
					skillMetricVal = skillBadge
					skillSummary = fmt.Sprintf("已激活 %d 项主角五行技能（当前未装备）", activeCnt)
				}
			}
		}
	} else {
		unlocked := 0
		for _, sk := range protocol.FiveElementPartnerSkills {
			if int(stoneLevel) >= sk.NeedLevel {
				unlocked++
				skillPills = append(skillPills, web.CultivationAttrPill{
					Text: fmt.Sprintf("%s（%s）", sk.Name, sk.Desc),
					Hint: fmt.Sprintf("五行仙石 Lv.%d 解锁：%s", sk.NeedLevel, sk.Desc),
				})
			} else {
				skillPills = append(skillPills, web.CultivationAttrPill{
					Text:       fmt.Sprintf("%s（需 Lv.%d）", sk.Name, sk.NeedLevel),
					Color:      "muted",
					ColorLabel: "未解锁",
					Hint:       sk.Desc,
				})
			}
		}
		skillBadge = fmt.Sprintf("%d / %d 已解锁", unlocked, len(protocol.FiveElementPartnerSkills))
		skillMetricVal = skillBadge
		skillSummary = fmt.Sprintf("五行仙石 Lv.%d 已解锁 %d/%d 项伙伴五行技能", stoneLevel, unlocked, len(protocol.FiveElementPartnerSkills))
	}

	var subSections []web.CultivationSubSection
	if len(basePropPills) > 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "五行属性",
			Badge: fmt.Sprintf("%d 项", len(basePropPills)),
			Pills: basePropPills,
		})
	}
	if len(addPropPills) > 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "加成属性",
			Badge: fmt.Sprintf("%d 项", len(addPropPills)),
			Pills: addPropPills,
		})
	} else if len(elemBonusPills) == 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "加成属性",
			Badge: "暂无",
			Pills: []web.CultivationAttrPill{{Text: "当前无额外加成属性", Color: "muted"}},
		})
	}
	if len(elemBonusPills) > 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "五行加成",
			Badge: fmt.Sprintf("%d 项", len(elemBonusPills)),
			Pills: elemBonusPills,
		})
	}
	_ = skillSummary
	_ = skillMetricVal
	if len(skillPills) > 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "五行技能",
			Badge: skillBadge,
			Pills: skillPills,
		})
	}

	stoneVal := fmt.Sprintf("Lv.%d", stoneLevel)
	if stoneLevel <= 0 && !isMain {
		stoneVal = "未佩戴"
	}
	metrics := []web.CultivationMetric{
		{Label: "五行仙石等级", Value: stoneVal, Tone: "accent"},
	}
	if elemPropID > 0 {
		metrics = append(metrics, web.CultivationMetric{
			Label: "赋属五行", Value: protocol.FiveElementName(int(elemPropID)) + "系", Tone: "warn",
		})
	}
	if isMain && totalExp > 0 {
		metrics = append(metrics, web.CultivationMetric{
			Label: "仙石经验", Value: fmt.Sprintf("%d / %d", nowExp, totalExp),
		})
	}

	return web.CultivationModuleCard{
		Key:         "five_elements",
		Name:        "五行",
		Group:       "inner",
		Status:      "ok",
		Badge:       stoneVal,
		Metrics:     metrics,
		SubSections: subSections,
	}
}

// collectBloodlineRoleOnly 展示当前角色佩戴的「血脉」完整状态：
// 等级、血脉加成（主角特有）、血脉心魂、血魄、二段变身（等级与属性/技能）、属性合计、资质分配、成长率（一阶/二阶）。
func (c *RoleDetailController) collectBloodlineRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID, gameRoleID int32, isMain bool) web.CultivationModuleCard {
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
		return notOpenCard("bloodline", "血脉", "inner", "116/0 血脉面板未开放或无回包")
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
		qualName := protocol.BloodlineQualityName(cur.Level)
		mainBuff := protocol.CalcBloodlineMainRoleBuff(cur.MainRoleLevel)
		statLines := protocol.CalcBloodlineStats(*cur)

		// 1. 顶部核心指标
		xinHunVal, xinHunTone := "未激活", "muted"
		if cur.IsActivity {
			xinHunVal, xinHunTone = "已激活", "ok"
		}
		xuePoVal, xuePoTone := "未升级", "muted"
		if cur.IsLevelActivity {
			xuePoVal, xuePoTone = "已升级", "ok"
		}
		twoStageVal, twoStageTone := "未激活", "muted"
		twoStageSkillName := ""
		twoStageSkillDesc := ""
		if sk, okS := protocol.BloodlineTwoStageSkillCatalog[cur.TwoStageSkillID]; okS {
			twoStageSkillName = sk.Name
			twoStageSkillDesc = sk.Desc
		} else if cur.TwoStageSkillID > 0 {
			twoStageSkillName = fmt.Sprintf("技能#%d", cur.TwoStageSkillID)
		}
		if tsMeta, okT := protocol.BloodlineTwoStageCatalog[cur.TwoStageLv]; okT {
			twoStageVal = tsMeta.StageLabel
			if twoStageSkillName != "" {
				twoStageVal += " · " + twoStageSkillName
			}
			twoStageTone = "warn"
		}

		_ = twoStageTone
		crystalVal := "未升级"
		crystalTone := "muted"
		if cur.ActivateThirdLater {
			crystalVal = "已升级"
			crystalTone = "ok"
		}
		metrics := []web.CultivationMetric{
			{Label: "血脉等级", Value: fmt.Sprintf("Lv.%d", cur.Level), Hint: qualName, Tone: "accent"},
			{Label: "血脉心魂", Value: xinHunVal, Tone: xinHunTone},
			{Label: "血魄", Value: xuePoVal, Tone: xuePoTone},
			{Label: "血灵结晶", Value: crystalVal, Tone: crystalTone},
		}

		var subSections []web.CultivationSubSection

		// SubSection A: 血脉加成（主角特有）
		if isMain {
			mbLv := cur.MainRoleLevel
			if mbLv <= 0 {
				mbLv = cur.Level
			}
			mb := protocol.CalcBloodlineMainRoleBuff(mbLv)
			quadTone := func(pct int) string {
				if pct <= 0 {
					return "muted"
				}
				return ""
			}
			subSections = append(subSections, web.CultivationSubSection{
				Title:   "血脉加成（主角特有）",
				Summary: "全队四象属性百分比增强",
				Pills: []web.CultivationAttrPill{
					{Text: fmt.Sprintf("青龙属性 +%d%%", mb.QingLongPct), Color: quadTone(mb.QingLongPct), IsMax: mb.QingLongPct >= 30, Hint: "Lv.10 +10%，Lv.50 再 +20%"},
					{Text: fmt.Sprintf("白虎属性 +%d%%", mb.BaiHuPct), Color: quadTone(mb.BaiHuPct), IsMax: mb.BaiHuPct >= 30, Hint: "Lv.20 +10%，Lv.60 再 +20%"},
					{Text: fmt.Sprintf("朱雀属性 +%d%%", mb.ZhuQuePct), Color: quadTone(mb.ZhuQuePct), IsMax: mb.ZhuQuePct >= 30, Hint: "Lv.30 +10%，Lv.70 再 +20%"},
					{Text: fmt.Sprintf("玄武属性 +%d%%", mb.XuanWuPct), Color: quadTone(mb.XuanWuPct), IsMax: mb.XuanWuPct >= 30, Hint: "Lv.40 +10%，Lv.80 再 +20%"},
				},
			})
		}

		// SubSection B: 二段变身（等级、属性、技能）
		if tsMeta, okT := protocol.BloodlineTwoStageCatalog[cur.TwoStageLv]; okT {
			tsPills := []web.CultivationAttrPill{
				{Text: fmt.Sprintf("血脉属性 +%d%%", tsMeta.AttrAddonPct), IsMax: cur.TwoStageLv >= 5},
				{Text: fmt.Sprintf("二段概率 %d%%", tsMeta.TransformProb), IsMax: cur.TwoStageLv >= 5},
				{Text: fmt.Sprintf("变身伤害 +%d%%", tsMeta.HurtBonusPct), IsMax: cur.TwoStageLv >= 5},
				{Text: fmt.Sprintf("变身攻击 +%d%%", tsMeta.AttackBonusPct), IsMax: cur.TwoStageLv >= 5},
			}
			tsSummary := ""
			if twoStageSkillName != "" {
				tsSummary = "技能「" + twoStageSkillName + "」"
				if twoStageSkillDesc != "" {
					tsSummary += "：" + twoStageSkillDesc
				}
			}
			subSections = append(subSections, web.CultivationSubSection{
				Title:   "二段变身",
				Badge:   twoStageVal,
				Summary: tsSummary,
				Pills:   tsPills,
			})
		} else {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "二段变身",
				Badge: "未激活",
				Pills: []web.CultivationAttrPill{{Text: "尚未激活二段变身（需血脉 Lv.50 且激活血脉心魂）", Color: "muted"}},
			})
		}

		// SubSection D: 属性合计（8项官方计算值：基础 + 主角加成 + 二段变身加成）
		if len(statLines) > 0 {
			var statPills []web.CultivationAttrPill
			for _, st := range statLines {
				txt := fmt.Sprintf("%s +%d", st.Name, st.Total)
				hint := fmt.Sprintf("%s：基础 +%d", st.Name, st.Base)
				if st.Bonus > 0 {
					txt = fmt.Sprintf("%s +%d (+%d)", st.Name, st.Base, st.Bonus)
					hint = fmt.Sprintf("%s合计 +%d（基础 +%d + 主角与二段加成 +%d）", st.Name, st.Total, st.Base, st.Bonus)
				}
				statPills = append(statPills, web.CultivationAttrPill{
					Text: txt,
					Hint: hint,
				})
			}
			subSections = append(subSections, web.CultivationSubSection{
				Title:   "属性合计",
				Badge:   fmt.Sprintf("%d 项", len(statPills)),
				Summary: fmt.Sprintf("括号内为主角血脉加成（%d%%/%d%%/%d%%/%d%%）与二段变身加成合计", mainBuff.QingLongPct, mainBuff.BaiHuPct, mainBuff.ZhuQuePct, mainBuff.XuanWuPct),
				Pills:   statPills,
			})
		}

		// Items: 资质分配 | 一阶成长率 | 二阶成长率（三卡并排，每卡四象属性竖向排版）
		totalPts := cur.QingLongPoint + cur.BaiHuPoint + cur.ZhuQuePoint + cur.XuanWuPoint
		rate1Sum := float64(cur.QingLongRate+cur.BaiHuRate+cur.ZhuQueRate+cur.XuanWuRate) / 100.0
		rate2Sum := float64(cur.QingLongRate2+cur.BaiHuRate2+cur.ZhuQueRate2+cur.XuanWuRate2) / 100.0
		items := []web.CultivationItem{
			{
				Title:    "资质分配",
				Subtitle: fmt.Sprintf("剩余 %d 点", cur.Potential),
				Badge:    fmt.Sprintf("共 %d 点", totalPts+cur.Potential),
				BaseAttrs: []string{
					fmt.Sprintf("青龙 %d", cur.QingLongPoint),
					fmt.Sprintf("白虎 %d", cur.BaiHuPoint),
					fmt.Sprintf("朱雀 %d", cur.ZhuQuePoint),
					fmt.Sprintf("玄武 %d", cur.XuanWuPoint),
				},
				Tone:    "accent",
				Quality: 4,
			},
			{
				Title:    "一阶成长率",
				Subtitle: "四象一阶成长",
				Badge:    fmt.Sprintf("合计 %.2f", rate1Sum),
				BaseAttrs: []string{
					fmt.Sprintf("青龙 %.2f", float64(cur.QingLongRate)/100.0),
					fmt.Sprintf("白虎 %.2f", float64(cur.BaiHuRate)/100.0),
					fmt.Sprintf("朱雀 %.2f", float64(cur.ZhuQueRate)/100.0),
					fmt.Sprintf("玄武 %.2f", float64(cur.XuanWuRate)/100.0),
				},
				Tone:    "ok",
				Quality: 5,
			},
			{
				Title:    "二阶成长率",
				Subtitle: "四象二阶成长",
				Badge:    fmt.Sprintf("合计 %.2f", rate2Sum),
				BaseAttrs: []string{
					fmt.Sprintf("青龙 %.2f", float64(cur.QingLongRate2)/100.0),
					fmt.Sprintf("白虎 %.2f", float64(cur.BaiHuRate2)/100.0),
					fmt.Sprintf("朱雀 %.2f", float64(cur.ZhuQueRate2)/100.0),
					fmt.Sprintf("玄武 %.2f", float64(cur.XuanWuRate2)/100.0),
				},
				Tone:    "ok",
				Quality: 5,
			},
		}

		return web.CultivationModuleCard{
			Key:         "bloodline",
			Name:        "血脉",
			Group:       "inner",
			Status:      "ok",
			Badge:       fmt.Sprintf("%s Lv.%d", qualName, cur.Level),
			Metrics:     metrics,
			SubSections: subSections,
			Items:       items,
		}
	}
	if roleBloodLv > 0 {
		qualName := protocol.BloodlineQualityName(roleBloodLv)
		return web.CultivationModuleCard{
			Key:     "bloodline",
			Name:    "血脉",
			Group:   "inner",
			Status:  "ok",
			Badge:   fmt.Sprintf("%s Lv.%d", qualName, roleBloodLv),
			Summary: fmt.Sprintf("当前角色 %s Lv.%d", qualName, roleBloodLv),
			Metrics: []web.CultivationMetric{{Label: "血脉等级", Value: fmt.Sprintf("Lv.%d", roleBloodLv), Hint: qualName, Tone: "accent"}},
		}
	}
	return web.CultivationModuleCard{
		Key:     "bloodline",
		Name:    "血脉",
		Group:   "inner",
		Status:  "ok",
		Badge:   "未佩戴",
		Summary: "当前角色暂未佩戴血脉（全队分配见「全队系统」）",
	}
}

// collectBecomeImmortalMainRole 展示主角「百炼成仙」（替代金丹，伙伴无此系统）：
// 境界（如「凌霄上仙5星」）、属性加成（134/0 + 134/8）、炼魂法则（746/1：几重及几层、法则总提升）。
func (c *RoleDetailController) collectBecomeImmortalMainRole(ctx context.Context, sess *client.RoleSession, detail *web.RoleDetailSnapshot) web.CultivationModuleCard {
	level := int32(0)
	if detail != nil && detail.BecomeImmortalLevel > 0 {
		level = int32(detail.BecomeImmortalLevel)
	}
	var biData *protocol.BecomeImmortalData
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBecomeImmortalDataPacket(), protocol.ActionIDBecomeImmortalData); ok {
		if d, err := protocol.ParseBecomeImmortalDataResponse(resp.Payload); err == nil && d != nil {
			biData = d
			if d.Level > 0 {
				level = d.Level
			}
		}
	}
	var threeWay *protocol.BecomeImmortal3Way
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBecomeImmortal3WayPacket(), protocol.ActionIDBecomeImmortal3Way); ok {
		if tw, err := protocol.ParseBecomeImmortal3WayResponse(resp.Payload); err == nil && tw != nil {
			threeWay = tw
		}
	}

	var law *protocol.PracticeSoulLawInfo
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPracticeSoulLawMainPacket(), protocol.ActionIDPracticeSoulLawMain); ok {
		if lw, err := protocol.ParsePracticeSoulLawResponse(resp.Payload); err == nil && lw != nil && lw.Result == 0 {
			law = lw
		}
	}

	if level <= 0 && law == nil {
		return notOpenCard("become_immortal", "百炼成仙", "inner", "134/0 百炼成仙暂未开启")
	}

	realmTitle := protocol.FormatBecomeImmortalTitle(level)

	// 1. 属性加成（优先使用 134/8 实测三维加成，补充静态阶位基准）
	var attrPills []web.CultivationAttrPill
	var strAdd, agiAdd, intAdd int32
	if threeWay != nil && (threeWay.Strength > 0 || threeWay.Agile > 0 || threeWay.Intellect > 0) {
		strAdd, agiAdd, intAdd = threeWay.Strength, threeWay.Agile, threeWay.Intellect
	} else if meta, okM := protocol.BecomeImmortalCatalog[level]; okM {
		strAdd, agiAdd, intAdd = meta.Strength, meta.Agile, meta.Intellect
	}
	if strAdd > 0 {
		attrPills = append(attrPills, web.CultivationAttrPill{Text: fmt.Sprintf("武力 +%d", strAdd)})
	}
	if agiAdd > 0 {
		attrPills = append(attrPills, web.CultivationAttrPill{Text: fmt.Sprintf("绝技 +%d", agiAdd)})
	}
	if intAdd > 0 {
		attrPills = append(attrPills, web.CultivationAttrPill{Text: fmt.Sprintf("法术 +%d", intAdd)})
	}
	if biData != nil && biData.Exp > 0 {
		if meta, okM := protocol.BecomeImmortalCatalog[level]; okM && meta.Limit > 0 && biData.NextLevel > 0 {
			attrPills = append(attrPills, web.CultivationAttrPill{Text: fmt.Sprintf("灵气进度 %d / %d", biData.Exp, meta.Limit)})
		}
	}

	var subSections []web.CultivationSubSection
	if len(attrPills) > 0 {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "境界属性加成",
			Pills: attrPills,
		})
	}

	// 2. 炼魂法则（746/1）
	lawMetricVal := "未开启"
	if law != nil {
		lawMetricVal = fmt.Sprintf("%d重 %d层", law.Heights, law.Levels)
		lawPills := []web.CultivationAttrPill{
			{Text: fmt.Sprintf("法则总提升 +%d%%", law.TotalAttribute), IsMax: law.TotalAttribute >= 220},
		}
		if law.TotalSuppress > 0 {
			lawPills = append(lawPills, web.CultivationAttrPill{Text: fmt.Sprintf("法则压制 +%.1f%%", float64(law.TotalSuppress)/10.0)})
		}
		if law.TotalResist > 0 {
			lawPills = append(lawPills, web.CultivationAttrPill{Text: fmt.Sprintf("法则抵抗 +%.1f%%", float64(law.TotalResist)/10.0)})
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title: "炼魂法则",
			Pills: lawPills,
		})
	}

	metrics := []web.CultivationMetric{
		{Label: "成仙境界", Value: realmTitle, Tone: "accent"},
		{Label: "炼魂法则", Value: lawMetricVal, Hint: func() string {
			if law != nil {
				return fmt.Sprintf("总提升 +%d%%", law.TotalAttribute)
			}
			return ""
		}(), Tone: "ok"},
	}

	return web.CultivationModuleCard{
		Key:         "become_immortal",
		Name:        "百炼成仙",
		Group:       "inner",
		Status:      "ok",
		Badge:       realmTitle,
		Metrics:     metrics,
		SubSections: subSections,
	}
}

// collectXiuZhenMainRole 独立展示主角「修真境界」（552/1 + 552/4）：
// 当前修真阶段、修真魂魄进度与下阶目标、修真之力 4 项加成。
func (c *RoleDetailController) collectXiuZhenMainRole(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	var xiuZhen *protocol.XiuZhenMainPanel
	var xiuZhenStep int32
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildXiuZhenGetStepPacket(), protocol.ActionIDXiuZhenGetStep); ok {
		if st, err := protocol.ParseXiuZhenGetStepResponse(resp.Payload); err == nil && st > 0 {
			xiuZhenStep = st
		}
	}
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildXiuZhenMainPanelPacket(), protocol.ActionIDXiuZhenMainPanel); ok {
		if xz, err := protocol.ParseXiuZhenMainPanelResponse(resp.Payload); err == nil && xz != nil && xz.Result == 0 {
			xiuZhen = xz
			if xiuZhenStep <= 0 && xz.CurStepID > 0 {
				xiuZhenStep = xz.CurStepID
			}
		}
	}
	if xiuZhen == nil && xiuZhenStep <= 0 {
		return notOpenCard("xiuzhen_realm", "修真境界", "inner", "552/1 修真境界暂未开启")
	}

	pts := int32(0)
	if xiuZhen != nil {
		pts = xiuZhen.Points
	}
	curStep, nextNeed, nextName := protocol.XiuZhenStepByPoints(xiuZhenStep, pts)
	xzStageVal := "凡人"
	if curStep != nil {
		xzStageVal = curStep.Name
	}
	xzSoulVal := fmt.Sprintf("%d", pts)
	if nextNeed > 0 {
		xzSoulVal = fmt.Sprintf("%d / %d", pts, nextNeed)
	}

	metrics := []web.CultivationMetric{
		{Label: "修真阶段", Value: xzStageVal, Tone: "accent"},
		{Label: "修真魂魄", Value: xzSoulVal, Tone: "ok"},
	}
	if nextName != "" && nextNeed > 0 {
		metrics = append(metrics, web.CultivationMetric{Label: "下一阶段", Value: nextName, Tone: "warn"})
	}

	var subSections []web.CultivationSubSection
	if curStep != nil {
		subSections = append(subSections, web.CultivationSubSection{
			Title: "修真之力",
			Pills: []web.CultivationAttrPill{
				{Text: fmt.Sprintf("阶位赛主角攻防 +%d%%", curStep.EffectRate1)},
				{Text: fmt.Sprintf("副本战斗全属性 +%d%%", curStep.EffectRate2)},
				{Text: fmt.Sprintf("小型赛事队伍生命 +%d%%", curStep.EffectRate3)},
				{Text: fmt.Sprintf("巅峰赛事队伍先攻 +%d%%", curStep.EffectRate4)},
			},
		})
	}

	return web.CultivationModuleCard{
		Key:         "xiuzhen_realm",
		Name:        "修真境界",
		Group:       "inner",
		Status:      "ok",
		Badge:       xzStageVal,
		Metrics:     metrics,
		SubSections: subSections,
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
	_ = summaryNames
	var extraItems []web.CultivationItem
	if len(items) > 1 {
		extraItems = items
	}
	return web.CultivationModuleCard{
		Key:    "golden_dan",
		Name:   "金丹",
		Group:  "inner",
		Status: "ok",
		Badge:  badge,
		Metrics: []web.CultivationMetric{
			{Label: "佩戴金丹", Value: items[0].Title, Tone: "accent"},
			{Label: "品阶", Value: items[0].Badge, Tone: "warn"},
		},
		Items: extraItems,
	}
}

// collectMagicWeaponRoleOnly 展示当前角色「御宝」完整状态（273/0 + 273/26）：
// 御宝等级、主法宝（法宝技能、法宝属性、灌魔属性颜色区分）、副法宝一、副法宝二、
// 灵觉法宝、法宝共鸣等级、融合石等级（副法宝一/二属性与技能生效状态）。
func (c *RoleDetailController) collectMagicWeaponRoleOnly(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicWeaponInfoPacket(), protocol.ActionIDMagicWeaponInfo)
	if !ok {
		return notOpenCard("role_magic_weapon", "御宝", "inner", "273/0 御宝面板未开放")
	}
	p, err := protocol.ParseMagicWeaponInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("role_magic_weapon", "御宝", "inner", "御宝数据解析失败")
	}

	var globalResonanceLv int32
	if rResp, rOK := c.callReadOnly(ctx, sess, protocol.BuildMagicWeaponResonancePacket(), protocol.ActionIDMagicWeaponResonance); rOK {
		if rInfo, rErr := protocol.ParseMagicWeaponResonanceResponse(rResp.Payload); rErr == nil && rInfo != nil {
			globalResonanceLv = rInfo.ResonanceLevel
		}
	}

	weaponDisplayName := func(wid int32) string {
		if meta, okM := protocol.MagicWeaponCatalog[wid]; okM && meta.Name != "" {
			return meta.Name
		}
		if nm := protocol.MagicWeaponNames[wid]; nm != "" {
			return nm
		}
		return fmt.Sprintf("法宝 #%d", wid)
	}

	for _, rw := range p.RoleWeapons {
		if rw.PlayerRoleID != playerRoleID {
			continue
		}

		var mainSlot, sub1Slot, sub2Slot *protocol.MagicWeaponSlotDetail
		sortedWeapons := append([]protocol.MagicWeaponSlotDetail(nil), rw.Weapons...)
		sort.Slice(sortedWeapons, func(i, j int) bool { return sortedWeapons[i].SlotType < sortedWeapons[j].SlotType })
		for idx := range sortedWeapons {
			w := &sortedWeapons[idx]
			if w.WeaponID <= 0 {
				continue
			}
			switch w.SlotType {
			case 1:
				mainSlot = w
			case 2:
				sub1Slot = w
			case 3:
				sub2Slot = w
			default:
				if mainSlot == nil {
					mainSlot = w
				} else if sub1Slot == nil {
					sub1Slot = w
				} else if sub2Slot == nil {
					sub2Slot = w
				}
			}
		}

		mainSkillLv := protocol.MagicWeaponMainSkillLevel(rw.MagicLevel)
		sub1AttrPct, sub1SkillLv, sub2AttrPct, sub2SkillLv := protocol.MagicWeaponDeputyEffectsByStoneLevel(rw.StoneLevel)

		resonanceLv := globalResonanceLv
		for _, lj := range rw.LingJueWeapons {
			if lj.ResonanceLevel > resonanceLv {
				resonanceLv = lj.ResonanceLevel
			}
		}
		resonanceText := protocol.FormatMagicWeaponResonanceLevel(resonanceLv)

		buildWeaponCard := func(slotTitle string, w *protocol.MagicWeaponSlotDetail, skillLv, attrScalePct int32, tone string) web.CultivationItem {
			if w == nil || w.WeaponID <= 0 {
				return web.CultivationItem{
					Title:    slotTitle + " · 未装配",
					Subtitle: "当前槽位尚未装配法宝",
					Badge:    "未装配",
					Tone:     "muted",
					Quality:  1,
				}
			}
			wName := weaponDisplayName(w.WeaponID)
			baseAttrs := protocol.MagicWeaponBaseAttrLines(w.WeaponID, attrScalePct)
			if len(baseAttrs) == 0 {
				baseAttrs = []string{"暂无基础属性"}
			}
			skillDesc := "未激活技能"
			skillName := "未激活"
			if skillLv > 0 {
				if sk, okS := protocol.MagicWeaponSkillCatalog[[2]int32{w.WeaponID, skillLv}]; okS {
					skillName = sk.Name
					skillDesc = fmt.Sprintf("%s：%s", sk.Name, sk.Desc)
				} else {
					skillName = fmt.Sprintf("%d阶技能", skillLv)
					skillDesc = skillName
				}
			}
			var guanMoPills []web.CultivationAttrPill
			for _, attr := range w.Attrs {
				if attr.AttrID <= 0 {
					continue
				}
				aName := protocol.WarAttributeName(attr.AttrID)
				guanMoPills = append(guanMoPills, web.CultivationAttrPill{
					Text: fmt.Sprintf("%s +%d", aName, attr.AttrValue),
				})
			}
			sub := slotTitle
			if attrScalePct > 0 && attrScalePct < 100 {
				sub = fmt.Sprintf("%s · 属性 %d%%", slotTitle, attrScalePct)
			}
			badge := "无技能"
			if skillLv > 0 {
				badge = skillName
			}
			return web.CultivationItem{
				Title:              wName,
				Subtitle:           sub,
				Badge:              badge,
				Detail:             skillDesc,
				BaseAttrsLabel:     "法宝属性",
				BaseAttrs:          baseAttrs,
				AttrPillsLabel:     "灌魔属性",
				AttrPills:          guanMoPills,
				AttrPillsEmptyHint: "暂无灌魔属性",
				Tone:               tone,
				Quality:            5,
			}
		}

		var activeLingJue []protocol.MagicWeaponLingJueDetail
		for _, lj := range rw.LingJueWeapons {
			if lj.WeaponID > 0 {
				activeLingJue = append(activeLingJue, lj)
			}
		}

		var lingJueItem web.CultivationItem
		if len(activeLingJue) == 0 {
			lingJueItem = web.CultivationItem{
				Title:    "灵觉法宝 · 未装配",
				Subtitle: "当前槽位尚未装配灵觉法宝",
				Badge:    "未装配",
				Tone:     "muted",
				Quality:  1,
			}
		} else if len(activeLingJue) == 1 {
			lj := activeLingJue[0]
			wName := weaponDisplayName(lj.WeaponID)
			sub := "灵觉法宝"
			if meta, okM := protocol.MagicWeaponCatalog[lj.WeaponID]; okM {
				if rn := protocol.MagicWeaponResonanceTypeNames[meta.ResonanceType]; rn != "" {
					sub = "灵觉法宝 · " + rn
				}
			}
			badge := "已装配"
			if lj.ResonanceLevel > 0 {
				badge = "共鸣 " + protocol.FormatMagicWeaponResonanceLevel(lj.ResonanceLevel)
			}
			baseAttrs := protocol.MagicWeaponBaseAttrLines(lj.WeaponID, 100)
			lingJueItem = web.CultivationItem{
				Title:          wName,
				Subtitle:       sub,
				Badge:          badge,
				BaseAttrsLabel: "法宝属性",
				BaseAttrs:      baseAttrs,
				Tone:           "accent",
				Quality:        5,
			}
		} else {
			var lines []string
			for _, lj := range activeLingJue {
				wName := weaponDisplayName(lj.WeaponID)
				resType := ""
				if meta, okM := protocol.MagicWeaponCatalog[lj.WeaponID]; okM {
					if rn := protocol.MagicWeaponResonanceTypeNames[meta.ResonanceType]; rn != "" {
						resType = rn
					}
				}
				txt := wName
				if resType != "" {
					txt = fmt.Sprintf("%s（%s）", wName, resType)
				}
				if lj.ResonanceLevel > 0 {
					txt = fmt.Sprintf("%s · 共鸣 %s", txt, protocol.FormatMagicWeaponResonanceLevel(lj.ResonanceLevel))
				}
				lines = append(lines, txt)
			}
			lingJueItem = web.CultivationItem{
				Title:          "灵觉法宝",
				Subtitle:       "已装配灵觉法宝",
				Badge:          fmt.Sprintf("%d 件", len(activeLingJue)),
				BaseAttrsLabel: "已装配列表",
				BaseAttrs:      lines,
				Tone:           "accent",
				Quality:        5,
			}
		}

		items := []web.CultivationItem{
			buildWeaponCard("主法宝", mainSlot, mainSkillLv, 100, "accent"),
			buildWeaponCard("副法宝一", sub1Slot, sub1SkillLv, sub1AttrPct, "ok"),
			buildWeaponCard("副法宝二", sub2Slot, sub2SkillLv, sub2AttrPct, "warn"),
			lingJueItem,
		}

		var resonancePills []web.CultivationAttrPill
		if resonanceLv > 0 {
			for _, ra := range protocol.MagicWeaponResonanceAttrs[resonanceLv] {
				if ra.Value <= 0 {
					continue
				}
				aName := protocol.WarAttributeName(ra.AttrType)
				var valText string
				if ra.Rate > 1 {
					valText = fmt.Sprintf("%s +%.2f%%", aName, float64(ra.Value)*100.0/float64(ra.Rate))
				} else {
					valText = fmt.Sprintf("%s +%d", aName, ra.Value)
				}
				resonancePills = append(resonancePills, web.CultivationAttrPill{
					Text: valText,
				})
			}
		}

		fmtSkillTier := func(lv int32) string {
			if lv <= 0 {
				return "未激活"
			}
			return fmt.Sprintf("%d阶", lv)
		}
		stoneBadge := "未激活"
		if rw.StoneLevel > 0 {
			stoneBadge = fmt.Sprintf("Lv.%d", rw.StoneLevel)
		}
		stonePills := []web.CultivationAttrPill{
			{Text: fmt.Sprintf("副法宝一属性 %d%%", sub1AttrPct), Color: func() string {
				if sub1AttrPct <= 0 {
					return "muted"
				}
				return ""
			}(), IsMax: sub1AttrPct >= 100},
			{Text: fmt.Sprintf("副法宝一技能 %s", fmtSkillTier(sub1SkillLv)), Color: func() string {
				if sub1SkillLv <= 0 {
					return "muted"
				}
				return ""
			}(), IsMax: sub1SkillLv >= 5},
			{Text: fmt.Sprintf("副法宝二属性 %d%%", sub2AttrPct), Color: func() string {
				if sub2AttrPct <= 0 {
					return "muted"
				}
				return ""
			}(), IsMax: sub2AttrPct >= 100},
			{Text: fmt.Sprintf("副法宝二技能 %s", fmtSkillTier(sub2SkillLv)), Color: func() string {
				if sub2SkillLv <= 0 {
					return "muted"
				}
				return ""
			}(), IsMax: sub2SkillLv >= 5},
		}

		subSections := []web.CultivationSubSection{
			{
				Title: "融合石效果",
				Pills: stonePills,
			},
		}
		if resonanceLv > 0 && len(resonancePills) > 0 {
			subSections = append(subSections, web.CultivationSubSection{
				Title: "法宝共鸣属性",
				Pills: resonancePills,
			})
		}

		metrics := []web.CultivationMetric{
			{Label: "御宝等级", Value: fmt.Sprintf("Lv.%d", rw.MagicLevel), Hint: func() string {
				if rw.LevelAddition > 0 {
					return fmt.Sprintf("属性加成 +%d%%", rw.LevelAddition)
				}
				return ""
			}(), Tone: "accent"},
			{Label: "融合石等级", Value: stoneBadge, Tone: "ok"},
			{Label: "法宝共鸣", Value: resonanceText, Tone: "warn"},
			{Label: "灵觉法宝", Value: fmt.Sprintf("%d 件", len(activeLingJue))},
		}

		return web.CultivationModuleCard{
			Key:         "role_magic_weapon",
			Name:        "御宝",
			Group:       "inner",
			Status:      "ok",
			Badge:       fmt.Sprintf("Lv.%d", rw.MagicLevel),
			Metrics:     metrics,
			SubSections: subSections,
			Items:       items,
		}
	}
	return web.CultivationModuleCard{
		Key:     "role_magic_weapon",
		Name:    "御宝",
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
	_ = summaryParts
	return web.CultivationModuleCard{
		Key:     "awake_soul",
		Name:    "仙魂与觉醒元神",
		Group:   "advanced",
		Status:  "ok",
		Badge:   "已开启",
		Metrics: metrics,
	}
}

// collectMiracleFighters 展示单角色「奇门遁甲」（251/0 奇门一 + 392/0 奇门二）：
// 以左右并排双卡精简展示奇门一（聚气/破甲）与奇门二（负甲/铁甲）的门阶与技能状态，无重复信息。
func (c *RoleDetailController) collectMiracleFighters(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	var e1, e2 *protocol.MiracleFighterDanEntry
	if resp1, ok1 := c.callReadOnly(ctx, sess, protocol.BuildMiracleFightersInfoPacket(protocol.ActionIDMiracleFightersInfo), protocol.ActionIDMiracleFightersInfo); ok1 {
		if p1, err := protocol.ParseMiracleFighters1Panel(resp1.Payload); err == nil && p1 != nil {
			e1 = p1.FindByPlayerRoleID(playerRoleID)
		}
	}
	if resp2, ok2 := c.callReadOnly(ctx, sess, protocol.BuildMiracleFightersInfoPacket(protocol.ActionIDMiracleFightersTwoInfo), protocol.ActionIDMiracleFightersTwoInfo); ok2 {
		if p2, err := protocol.ParseMiracleFighters2Panel(resp2.Payload); err == nil && p2 != nil {
			e2 = p2.FindByPlayerRoleID(playerRoleID)
		}
	}
	if e1 == nil && e2 == nil {
		return notOpenCard("miracle_fighters", "奇门遁甲", "inner", "当前角色暂未佩戴奇门遁甲")
	}

	buildItem := func(tier int, title string, entry *protocol.MiracleFighterDanEntry, s1Base, s2Base string) (item web.CultivationItem, lvTag string) {
		if entry == nil {
			return web.CultivationItem{
				Title:  title,
				Badge:  "未佩戴",
				Detail: "暂未佩戴" + title,
				Tone:   "muted",
			}, ""
		}
		st := protocol.ResolveMiracleStatus(tier, entry.MiracleLevel)
		s1Line := s1Base + "：未解锁（8级解锁）"
		if st.Stunt1Name != "" {
			s1Line = fmt.Sprintf("%s：%s", st.Stunt1Name, st.Stunt1Desc)
		}
		s2Line := s2Base + "：未解锁（16级解锁）"
		if st.Stunt2Name != "" {
			s2Line = fmt.Sprintf("%s：%s", st.Stunt2Name, st.Stunt2Desc)
		}
		subBadge := fmt.Sprintf("Lv.%d/128", entry.MiracleLevel)
		if st.DoorName != "" {
			subBadge = fmt.Sprintf("%s %d/16 · Lv.%d/128", st.DoorName, st.SubLevel, entry.MiracleLevel)
		}
		tone := "accent"
		if entry.MiracleLevel >= 128 {
			tone = "ok"
		}
		return web.CultivationItem{
			Title:     title,
			Badge:     subBadge,
			BaseAttrs: []string{s1Line, s2Line},
			Tone:      tone,
		}, fmt.Sprintf("Lv.%d", entry.MiracleLevel)
	}

	it1, lv1 := buildItem(1, "奇门一", e1, "聚气", "破甲")
	it2, lv2 := buildItem(2, "奇门二", e2, "负甲", "铁甲")

	var badgeParts []string
	if lv1 != "" {
		badgeParts = append(badgeParts, "一 "+lv1)
	}
	if lv2 != "" {
		badgeParts = append(badgeParts, "二 "+lv2)
	}
	badge := strings.Join(badgeParts, " · ")
	if e1 != nil && e2 != nil && e1.MiracleLevel >= 128 && e2.MiracleLevel >= 128 {
		badge = "双满级 Lv.128"
	}

	return web.CultivationModuleCard{
		Key:    "miracle_fighters",
		Name:   "奇门遁甲",
		Group:  "inner",
		Status: "ok",
		Badge:  badge,
		Items:  []web.CultivationItem{it1, it2},
	}
}

// collectTianShuTeam 全队共享养成「天书」（243/0 Mod_TianShu_Base.get_info）：
// 展示天书、仓颉书、佛像之书、魔像之书的当前等级与开放/激活状态。
func (c *RoleDetailController) collectTianShuTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildTianShuGetInfoPacket(), protocol.ActionIDTianShuGetInfo)
	if !ok {
		return notOpenCard("tian_shu", "天书", "team_shared", "243/0 天书面板未开放或无回包")
	}
	info, err := protocol.ParseTianShuGetInfoResponse(resp.Payload)
	if err != nil || info == nil || len(info.Books) == 0 {
		return notOpenCard("tian_shu", "天书", "team_shared", "天书数据解析失败或暂未开放")
	}

	metrics := make([]web.CultivationMetric, 0, len(protocol.TianShuBooksOrdered))
	pills := make([]web.CultivationAttrPill, 0, len(protocol.TianShuBooksOrdered))
	var badgeParts []string
	var summaryParts []string
	activeCount := 0

	for _, meta := range protocol.TianShuBooksOrdered {
		book := info.FindByTypeID(meta.TypeID)
		if book == nil {
			metrics = append(metrics, web.CultivationMetric{Label: meta.Name, Value: "未开放"})
			pills = append(pills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%s · 未开放", meta.Name),
				SubText: fmt.Sprintf("上限 Lv.%d", meta.MaxLevel),
			})
			continue
		}

		isOpen := book.IsOpen > 0 || book.ActiveFlag > 0 || book.Level > 0
		isActive := book.ActiveFlag > 0 || book.Level > 0
		capLv := meta.MaxLevel
		if book.NowMaxLevel > capLv {
			capLv = book.NowMaxLevel
		}

		valText := "未激活"
		tone := ""
		statusText := "未激活"
		if !isOpen {
			valText = "未开放"
			statusText = "未开放"
		} else if isActive {
			activeCount++
			valText = fmt.Sprintf("Lv.%d", book.Level)
			if int32(book.Level) >= capLv && capLv > 0 {
				tone = "ok"
				statusText = fmt.Sprintf("已满级（上限 Lv.%d）", capLv)
			} else {
				tone = "accent"
				if book.NowMaxLevel > 0 && book.NowMaxLevel < meta.MaxLevel {
					statusText = fmt.Sprintf("当前上限 Lv.%d · 满级 Lv.%d", book.NowMaxLevel, meta.MaxLevel)
				} else {
					statusText = fmt.Sprintf("上限 Lv.%d", capLv)
				}
			}
		}

		if book.StatueLevel > 0 {
			statusText += fmt.Sprintf(" · 雕像 Lv.%d", book.StatueLevel)
		}

		metrics = append(metrics, web.CultivationMetric{
			Label: meta.Name,
			Value: valText,
			Tone:  tone,
		})
		pills = append(pills, web.CultivationAttrPill{
			Text:    fmt.Sprintf("%s %s", meta.Name, valText),
			SubText: statusText,
		})
		badgeParts = append(badgeParts, fmt.Sprintf("%s %s", meta.Name, valText))
		summaryParts = append(summaryParts, fmt.Sprintf("%s %s", meta.Name, valText))
	}

	badge := fmt.Sprintf("已激活 %d/4 本", activeCount)
	if len(badgeParts) > 0 && activeCount > 0 {
		badge = strings.Join(badgeParts, " · ")
	}

	return web.CultivationModuleCard{
		Key:     "tian_shu",
		Name:    "天书",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   badge,
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		SubSections: []web.CultivationSubSection{
			{
				Title: "四书等级详情",
				Badge: fmt.Sprintf("已激活 %d / %d", activeCount, len(protocol.TianShuBooksOrdered)),
				Pills: pills,
			},
		},
	}
}

// collectAwakeTeam 全队共享养成「觉醒」（199/0 Mod_Awake_Base.player_skill_book_info）：
// 展示主角觉醒（觉醒、二次觉醒、觉醒继承）与护法觉醒（启灵/显圣护法、觉醒点、护法神魂）。
func (c *RoleDetailController) collectAwakeTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildAwakeSkillBookInfoPacket(), protocol.ActionIDAwakeSkillBookInfo)
	if !ok {
		return notOpenCard("awake_system", "觉醒", "team_shared", "199/0 觉醒面板未开放或无回包")
	}
	info, err := protocol.ParseAwakeSkillBookInfoResponse(resp.Payload)
	if err != nil || info == nil {
		return notOpenCard("awake_system", "觉醒", "team_shared", "觉醒数据解析失败")
	}

	resolveBook := func(b protocol.AwakeEquippedBook) (name string, qual, lv int32) {
		if meta, okM := protocol.AwakeBookMetaByItemID[int32(b.ItemID)]; okM {
			name = meta.Name
			qual = meta.QualityID
			lv = meta.RequireLevel + int32(len(b.SkillIDs))
		}
		if name == "" {
			nm, q := c.itemName(int32(b.ItemID))
			name = nm
			if qual == 0 {
				qual = int32(q)
			}
		}
		if name == "" {
			name = fmt.Sprintf("觉醒书 #%d", b.ItemID)
		}
		if lv == 0 && b.Level > 0 {
			lv = int32(b.Level)
		}
		return name, qual, lv
	}

	// 1. 主角觉醒：201..205 为前置「觉醒」（最多 5 槽），206..208 为「二次觉醒」（最多 3 槽）
	var mainBooks, secondBooks []protocol.AwakeEquippedBook
	for _, b := range info.EquipSkillBooks {
		if b.GridID >= 206 {
			secondBooks = append(secondBooks, b)
		} else {
			mainBooks = append(mainBooks, b)
		}
	}
	sort.Slice(mainBooks, func(i, j int) bool { return mainBooks[i].GridID < mainBooks[j].GridID })
	sort.Slice(secondBooks, func(i, j int) bool { return secondBooks[i].GridID < secondBooks[j].GridID })

	primaryOpen := int(info.OpenGridNumber)
	if primaryOpen > 5 {
		primaryOpen = 5
	}
	secondaryOpen := int(info.OpenGridNumber) - 5
	if secondaryOpen < 0 {
		secondaryOpen = 0
	}

	roundLabel := func(gridID int16, base int16) string {
		r := int(gridID - base + 1)
		if r >= 1 && r <= 12 {
			return fmt.Sprintf("第%d回合", r)
		}
		return fmt.Sprintf("槽位#%d", gridID)
	}

	mainPills := make([]web.CultivationAttrPill, 0, len(mainBooks))
	for _, b := range mainBooks {
		nm, _, lv := resolveBook(b)
		baseGrid := int16(201)
		if b.GridID < 100 {
			baseGrid = 1
		}
		sub := roundLabel(b.GridID, baseGrid)
		if lv > 0 {
			sub += fmt.Sprintf(" · Lv.%d", lv)
		}
		mainPills = append(mainPills, web.CultivationAttrPill{
			Text:    nm,
			SubText: sub,
		})
	}

	// 二次觉醒：固定展示 3 个二次觉醒书槽位（206/207/208，空槽显示未装备）+ 3 条额外效果（共 6 项，整齐 2×3 网格）
	secondByGrid := make(map[int16]protocol.AwakeEquippedBook, len(secondBooks))
	for _, b := range secondBooks {
		secondByGrid[b.GridID] = b
	}
	secondPills := make([]web.CultivationAttrPill, 0, 3+len(info.ExtraEffects))
	for slotIdx := 0; slotIdx < 3; slotIdx++ {
		gid := int16(206 + slotIdx)
		roundStr := fmt.Sprintf("第%d回合", 6+slotIdx)
		if b, okB := secondByGrid[gid]; okB {
			nm, _, lv := resolveBook(b)
			sub := roundStr
			if lv > 0 {
				sub += fmt.Sprintf(" · Lv.%d", lv)
			}
			secondPills = append(secondPills, web.CultivationAttrPill{
				Text:    nm,
				SubText: sub,
			})
		} else if slotIdx < secondaryOpen {
			secondPills = append(secondPills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("二次觉醒槽 %d · 未装备", slotIdx+1),
				SubText: roundStr + " · 可装备顶级或终极觉醒书",
				Color:   "muted",
			})
		} else {
			secondPills = append(secondPills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("二次觉醒槽 %d · 未解锁", slotIdx+1),
				SubText: roundStr + " · 暂未解锁",
				Color:   "muted",
			})
		}
	}
	var usedEffectName string
	var effectPills []web.CultivationAttrPill
	for _, ef := range info.ExtraEffects {
		meta, okM := protocol.AwakeExtraEffectsByID[ef.ExtraEffectID]
		eName := meta.Name
		if !okM || eName == "" {
			eName = fmt.Sprintf("额外效果#%d", ef.ExtraEffectID)
		}
		isActive := ef.IsActive == protocol.AwakeFlagYes
		isUse := ef.IsUse == protocol.AwakeFlagYes
		state := "未激活"
		efBadge := ""
		if isUse {
			usedEffectName = eName
			state = meta.Desc
			efBadge = "当前启用"
		} else if isActive {
			state = "已激活 · " + meta.Desc
		} else if meta.Desc != "" {
			state = "未激活 · " + meta.Desc
		}
		effectPills = append(effectPills, web.CultivationAttrPill{
			Text:      "额外效果 · " + eName,
			SubText:   state,
			Badge:     efBadge,
			Highlight: isUse,
		})
	}
	secondPills = append(secondPills, effectPills...)

	secondSummary := fmt.Sprintf("触发概率 %d%% · 已装 %d/%d 槽", info.TriggerProb, len(secondBooks), secondaryOpen)
	if usedEffectName != "" {
		secondSummary += " · 当前启用：" + usedEffectName
	}

	// 2. 觉醒继承（AwakeType.getInheritPower(qualityId, requireLevel)）
	inheritOpen := info.InheritStatus == protocol.AwakeResultSuccess || info.InheritOpenGridNumber > 0 || len(info.InheritSkillBooks) > 0
	inheritBooks := append([]protocol.AwakeEquippedBook(nil), info.InheritSkillBooks...)
	sort.Slice(inheritBooks, func(i, j int) bool { return inheritBooks[i].GridID < inheritBooks[j].GridID })
	inheritTotalPower := int32(0)
	inheritPills := make([]web.CultivationAttrPill, 0, len(inheritBooks))
	for idx, b := range inheritBooks {
		nm, qual, lv := resolveBook(b)
		pw := protocol.AwakeInheritPower(qual, lv)
		inheritTotalPower += pw
		sub := fmt.Sprintf("槽位 %d", idx+1)
		if lv > 0 {
			sub += fmt.Sprintf(" · Lv.%d", lv)
		}
		if pw > 0 {
			sub += fmt.Sprintf(" · 觉醒力 +%d", pw)
		}
		inheritPills = append(inheritPills, web.CultivationAttrPill{
			Text:    nm,
			SubText: sub,
		})
	}
	inheritLvMeta := protocol.ResolveAwakeInheritLevel(inheritTotalPower)
	inheritMetricVal := "未开启"
	inheritMetricTone := ""
	inheritSummary := "觉醒继承暂未开启"
	inheritBadge := "未开启"
	if inheritOpen {
		inheritMetricVal = fmt.Sprintf("Lv.%d · 觉醒力 %d", inheritLvMeta.Level, inheritTotalPower)
		inheritMetricTone = "accent"
		if inheritLvMeta.Level >= 11 {
			inheritMetricTone = "ok"
		}
		inheritBadge = fmt.Sprintf("已装 %d/%d 槽 · Lv.%d", len(inheritBooks), info.InheritOpenGridNumber, inheritLvMeta.Level)
		inheritSummary = fmt.Sprintf("觉醒力 %d · 继承觉醒数 %d · 全属性 +%d%%", inheritTotalPower, inheritLvMeta.AwakeSkillCount, inheritLvMeta.AttrAdd)
	}

	// 3. 护法觉醒（护法伙伴 + 护法觉醒技能书 + 护法神魂）
	roleByGrid := make(map[int32]string, len(info.RoleList))
	for _, rl := range info.RoleList {
		if rl.RoleID <= 0 {
			continue
		}
		rn := c.roleTypeName(rl.RoleID)
		if rn == "" {
			rn = fmt.Sprintf("伙伴#%d", rl.RoleID)
		}
		roleByGrid[rl.GridID] = rn
	}
	roleBooks := append([]protocol.AwakeEquippedBook(nil), info.RoleSkillBooks...)
	sort.Slice(roleBooks, func(i, j int) bool { return roleBooks[i].GridID < roleBooks[j].GridID })

	hufaPills := make([]web.CultivationAttrPill, 0, len(roleBooks))
	for _, b := range roleBooks {
		nm, _, lv := resolveBook(b)
		groupLabel := "护法"
		roundStr := fmt.Sprintf("槽位#%d", b.GridID)
		if b.GridID >= 1001 && b.GridID <= 1008 {
			groupLabel = "启灵护法"
			roundStr = fmt.Sprintf("第%d回合", b.GridID-1000)
		} else if b.GridID >= 1009 && b.GridID <= 1016 {
			groupLabel = "显圣护法"
			roundStr = fmt.Sprintf("第%d回合", b.GridID-1008)
		}
		sub := fmt.Sprintf("%s %s", groupLabel, roundStr)
		if rn := roleByGrid[int32(b.GridID)]; rn != "" {
			sub += " · " + rn
		}
		if lv > 0 {
			sub += fmt.Sprintf(" · Lv.%d", lv)
		}
		hufaPills = append(hufaPills, web.CultivationAttrPill{
			Text:    nm,
			SubText: sub,
		})
	}
	var hufaRoleNames []string
	seenRole := map[string]bool{}
	sortedRoles := append([]protocol.AwakeProtectorRoleEntry(nil), info.RoleList...)
	sort.Slice(sortedRoles, func(i, j int) bool { return sortedRoles[i].GridID < sortedRoles[j].GridID })
	for _, rl := range sortedRoles {
		if rl.RoleID <= 0 {
			continue
		}
		rn := c.roleTypeName(rl.RoleID)
		if rn == "" {
			rn = fmt.Sprintf("伙伴#%d", rl.RoleID)
		}
		if !seenRole[rn] {
			seenRole[rn] = true
			hufaRoleNames = append(hufaRoleNames, rn)
		}
	}

	soulAdvMeta, hasAdv := protocol.AwakeSoulAdvancedByHeight[info.SoulAdvanced]
	soulTitle := fmt.Sprintf("Lv.%d", info.SoulLevel)
	if hasAdv && soulAdvMeta.Name != "" {
		soulTitle = fmt.Sprintf("%s %d阶 · Lv.%d", soulAdvMeta.Name, info.SoulAdvanced, info.SoulLevel)
	} else if info.SoulAdvanced > 0 {
		soulTitle = fmt.Sprintf("%d阶 · Lv.%d", info.SoulAdvanced, info.SoulLevel)
	}
	var soulAttrParts []string
	for _, at := range info.SoulAddAttrs {
		if at.Value <= 0 {
			continue
		}
		aname := protocol.WarAttrNamesByID[at.AttrID]
		if aname == "" {
			aname = fmt.Sprintf("属性#%d", at.AttrID)
		}
		soulAttrParts = append(soulAttrParts, fmt.Sprintf("%s +%d", aname, at.Value))
	}

	hufaSummary := fmt.Sprintf("觉醒点 %d/%d · 神魂 %s", info.AwakePoint, info.AwakePointLimit, soulTitle)
	if len(hufaRoleNames) > 0 {
		hufaSummary += " · 护法：" + strings.Join(hufaRoleNames, " / ")
	}
	if len(soulAttrParts) > 0 {
		hufaSummary += " · " + strings.Join(soulAttrParts, " · ")
	}

	mainMetricVal := fmt.Sprintf("%d / %d 槽", len(mainBooks), primaryOpen)
	if primaryOpen == 0 {
		mainMetricVal = fmt.Sprintf("%d 本", len(mainBooks))
	}
	secondMetricVal := fmt.Sprintf("%d/%d 槽 · %d%%", len(secondBooks), secondaryOpen, info.TriggerProb)
	if usedEffectName != "" {
		secondMetricVal += " · " + usedEffectName
	}
	hufaMetricVal := fmt.Sprintf("%d 本 · 觉醒点 %d/%d", len(roleBooks), info.AwakePoint, info.AwakePointLimit)

	subSections := []web.CultivationSubSection{
		{
			Title:   "主角觉醒 · 觉醒",
			Summary: fmt.Sprintf("已装 %d / %d 槽", len(mainBooks), primaryOpen),
			Badge:   fmt.Sprintf("%d / %d 槽", len(mainBooks), primaryOpen),
			Pills:   mainPills,
		},
		{
			Title:   "主角觉醒 · 二次觉醒",
			Summary: secondSummary,
			Badge:   fmt.Sprintf("%d/%d 槽 · %d%%", len(secondBooks), secondaryOpen, info.TriggerProb),
			Pills:   secondPills,
		},
		{
			Title:   "主角觉醒 · 觉醒继承",
			Summary: inheritSummary,
			Badge:   inheritBadge,
			Pills:   inheritPills,
		},
		{
			Title:   "护法觉醒",
			Summary: hufaSummary,
			Badge:   fmt.Sprintf("已装 %d 本 · %s", len(roleBooks), soulTitle),
			Pills:   hufaPills,
		},
	}

	badge := fmt.Sprintf("主角 %d+%d 本 · 继承 Lv.%d · 护法 %d 本", len(mainBooks), len(secondBooks), inheritLvMeta.Level, len(roleBooks))
	if !inheritOpen {
		badge = fmt.Sprintf("主角 %d+%d 本 · 护法 %d 本", len(mainBooks), len(secondBooks), len(roleBooks))
	}

	return web.CultivationModuleCard{
		Key:     "awake_system",
		Name:    "觉醒",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   badge,
		Summary: fmt.Sprintf("主角觉醒 %d/%d 槽、二次觉醒 %d/%d 槽（触发 %d%%）、觉醒继承 %s、护法觉醒 %d 本（觉醒点 %d/%d）", len(mainBooks), primaryOpen, len(secondBooks), secondaryOpen, info.TriggerProb, inheritMetricVal, len(roleBooks), info.AwakePoint, info.AwakePointLimit),
		Metrics: []web.CultivationMetric{
			{Label: "主角觉醒", Value: mainMetricVal, Tone: "ok"},
			{Label: "二次觉醒", Value: secondMetricVal, Tone: "accent"},
			{Label: "觉醒继承", Value: inheritMetricVal, Tone: inheritMetricTone},
			{Label: "护法觉醒", Value: hufaMetricVal, Tone: "accent"},
		},
		SubSections: subSections,
	}
}

// collectPartnerSoulTeam 全队共享养成「附灵」（322/0 轮盘 + 322/4 符石 + 804/5 附灵卦阵）：
// 一阶轮盘 5 格并排、二阶轮盘 3 格并排，每格展示 1 位附灵伙伴及其佩戴的全部符石（等级、效果、技能），以及附灵卦阵。
func (c *RoleDetailController) collectPartnerSoulTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	var tt *protocol.PartnerSoulTurntableResp
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerSoulTurntableInfoPacket(), protocol.ActionIDPartnerSoulTurntableInfo); ok {
		if parsed, err := protocol.ParsePartnerSoulTurntableInfoResponse(resp.Payload); err == nil && parsed != nil {
			tt = parsed
		}
	}
	var runes []protocol.PartnerSoulRuneEntry
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerSoulPackageInfoPacket(), protocol.ActionIDPartnerSoulPackageInfo); ok {
		if parsed, err := protocol.ParsePartnerSoulPackageInfoResponse(resp.Payload); err == nil {
			runes = parsed
		}
	}
	var arr *protocol.PartnerSoulArrayPanelResp
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildPartnerSoulArrayPanelPacket(), protocol.ActionIDPartnerSoulArrayPanel); ok {
		if parsed, err := protocol.ParsePartnerSoulArrayPanelResponse(resp.Payload); err == nil && parsed != nil && parsed.Result == 0 {
			arr = parsed
		}
	}

	if tt == nil && arr == nil {
		return notOpenCard("partner_soul", "附灵", "team_shared", "322/0 附灵系统未开放或无回包")
	}

	runeByGrid := make(map[int32]protocol.PartnerSoulRuneEntry, len(runes))
	for _, r := range runes {
		if r.GridID > 0 && r.GridID < 100 {
			runeByGrid[r.GridID] = r
		}
	}

	formatRuneLines := func(idx int, total int, r protocol.PartnerSoulRuneEntry) (block string, hint string) {
		rm := protocol.PartnerSoulRunesByID[r.FuShiID]
		rName := rm.Name
		if rName == "" {
			rName = fmt.Sprintf("符石 #%d", r.FuShiID)
		}
		lvVal := protocol.PartnerSoulRuneLevelVals[[2]int32{r.FuShiID, r.Level}]
		eff := protocol.FormatPartnerSoulEffect(rm.AttributeID, lvVal.AttrValue, lvVal.WarValue)

		skLabel := "无技能"
		if r.SkillID > 0 {
			if sk, ok := protocol.PartnerSoulRuneSkillsByID[r.SkillID]; ok && sk.Name != "" {
				skLabel = sk.Name
				hint = fmt.Sprintf("%s Lv.%d · %s：%s", rName, r.Level, sk.Name, sk.Desc)
			} else {
				skLabel = fmt.Sprintf("技能#%d", r.SkillID)
			}
		}
		prefix := ""
		if total > 1 {
			if idx == 0 {
				prefix = "① "
			} else {
				prefix = "② "
			}
		}
		line1 := fmt.Sprintf("%s%s Lv.%d · %s", prefix, rName, r.Level, skLabel)
		if eff != "" {
			return line1 + "\n" + eff, hint
		}
		return line1, hint
	}

	slotByID := make(map[int32]protocol.PartnerSoulTurntableSlot)
	if tt != nil {
		for _, s := range tt.Slots {
			slotByID[int32(s.TurntableID)] = s
		}
	}

	buildWheelTier := func(ids []int32) (pills []web.CultivationAttrPill, equippedRoles, unlockedSlots, equippedRunes int) {
		for _, tid := range ids {
			meta := protocol.PartnerSoulTurnTablesByID[tid]
			slotName := meta.Name
			if slotName == "" {
				slotName = fmt.Sprintf("格位#%d", tid)
			}
			s, exists := slotByID[tid]
			if !exists || s.IsUnlock == 0 {
				pills = append(pills, web.CultivationAttrPill{
					Text:    slotName + " · 未解锁",
					SubText: "暂未解锁",
					Color:   "muted",
				})
				continue
			}
			unlockedSlots++
			roleName := "空槽"
			if s.RoleID > 0 {
				equippedRoles++
				if rn := c.roleTypeName(s.RoleID); rn != "" {
					roleName = rn
				} else {
					roleName = fmt.Sprintf("伙伴#%d", s.RoleID)
				}
			}

			var slotRunes []protocol.PartnerSoulRuneEntry
			if r1, ok1 := runeByGrid[meta.GridID1]; ok1 {
				slotRunes = append(slotRunes, r1)
			}
			if r2, ok2 := runeByGrid[meta.GridID2]; ok2 {
				slotRunes = append(slotRunes, r2)
			}
			var subLines []string
			var hints []string
			if len(slotRunes) > 0 {
				equippedRunes += len(slotRunes)
				for idx, r := range slotRunes {
					blk, ht := formatRuneLines(idx, len(slotRunes), r)
					subLines = append(subLines, blk)
					if ht != "" {
						hints = append(hints, ht)
					}
				}
			} else if s.RoleID > 0 {
				subLines = append(subLines, "暂未装配符石（50% 战法属性）")
			} else {
				subLines = append(subLines, "暂未附灵伙伴")
			}
			pills = append(pills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%s · %s", slotName, roleName),
				SubText: strings.Join(subLines, "\n"),
				Hint:    strings.Join(hints, "；"),
			})
		}
		return
	}

	tier1Pills, t1Roles, t1Unlocked, t1Runes := buildWheelTier([]int32{1, 2, 3, 4, 5})
	tier2Pills, t2Roles, t2Unlocked, t2Runes := buildWheelTier([]int32{6, 7, 8})
	totalRunes := t1Runes + t2Runes

	// 附灵卦阵 (804/5)
	var arrayPills []web.CultivationAttrPill
	arrUnlocked := 0
	arrRoles := 0
	arrFuJingCount := 0
	if arr != nil && len(arr.ArraySlots) > 0 {
		fjByGrid := make(map[int32][]protocol.PartnerSoulFuJingEntry)
		for _, fj := range arr.FuJings {
			if fj.GridID > 0 && fj.GridID < 100 {
				fjByGrid[fj.GridID] = append(fjByGrid[fj.GridID], fj)
			}
		}
		sortedArr := append([]protocol.PartnerSoulArraySlot(nil), arr.ArraySlots...)
		sort.Slice(sortedArr, func(i, j int) bool { return sortedArr[i].ArrayID < sortedArr[j].ArrayID })

		for _, s := range sortedArr {
			if s.IsUnlock == 0 {
				continue
			}
			arrUnlocked++
			gName := protocol.PartnerSoulArrayGridsByID[s.ArrayID]
			if gName == "" {
				gName = fmt.Sprintf("卦位#%d", s.ArrayID)
			}
			roleName := "空槽"
			if s.RoleID > 0 {
				arrRoles++
				if rn := c.roleTypeName(s.RoleID); rn != "" {
					roleName = rn
				} else {
					roleName = fmt.Sprintf("伙伴#%d", s.RoleID)
				}
			}
			fjs := fjByGrid[s.ArrayID]
			var subLines []string
			var hints []string
			if len(fjs) > 0 {
				arrFuJingCount += len(fjs)
				for _, fj := range fjs {
					fm := protocol.PartnerSoulFuJingsByID[fj.FuJingID]
					fName := fm.Name
					if fName == "" {
						fName = fmt.Sprintf("符晶 #%d", fj.FuJingID)
					}
					lvVal := protocol.PartnerSoulFuJingLevelVals[[2]int32{fj.FuJingID, fj.Level}]
					eff := protocol.FormatPartnerSoulEffect(fm.AttributeID, lvVal.AttrValue, lvVal.WarValue)
					var skNames []string
					for _, sp := range [][2]int32{{fj.SkillID1, fj.SkillLevel1}, {fj.SkillID2, fj.SkillLevel2}} {
						if sp[0] <= 0 {
							continue
						}
						if sn := protocol.PartnerSoulArraySkillsByID[sp[0]]; sn != "" {
							skNames = append(skNames, fmt.Sprintf("%s%d级", sn, sp[1]))
						}
						if sl, ok := protocol.PartnerSoulArraySkillLevels[[2]int32{sp[0], sp[1]}]; ok && sl.Describe != "" {
							hints = append(hints, sl.Describe)
						}
					}
					line1 := fmt.Sprintf("%s Lv.%d", fName, fj.Level)
					if len(skNames) > 0 {
						line1 += " · " + strings.Join(skNames, "/")
					}
					if eff != "" {
						subLines = append(subLines, line1+"\n"+eff)
					} else {
						subLines = append(subLines, line1)
					}
				}
			} else {
				subLines = append(subLines, "暂未装配符晶")
			}
			arrayPills = append(arrayPills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%s · %s", gName, roleName),
				SubText: strings.Join(subLines, "\n"),
				Hint:    strings.Join(hints, "；"),
			})
		}
	}

	arrMetricVal := "未开启"
	arrMetricTone := ""
	arrSummary := "附灵卦阵暂未开启或未解锁槽位"
	arrBadge := "未开启"
	if arrUnlocked > 0 {
		arrMetricVal = fmt.Sprintf("附灵 %d/%d · 符晶 %d", arrRoles, arrUnlocked, arrFuJingCount)
		arrMetricTone = "accent"
		arrSummary = fmt.Sprintf("已解锁 %d 卦位，附灵 %d 位伙伴，已装 %d 颗符晶", arrUnlocked, arrRoles, arrFuJingCount)
		arrBadge = fmt.Sprintf("已解 %d 格 · 符晶 %d", arrUnlocked, arrFuJingCount)
	}

	subSections := []web.CultivationSubSection{
		{
			Title:   "附灵轮盘 · 一阶轮盘",
			Summary: fmt.Sprintf("已解锁 %d/5 格 · 附灵 %d 位伙伴 · 符石 %d 颗", t1Unlocked, t1Roles, t1Runes),
			Badge:   fmt.Sprintf("%d/5 格 · %d 符石", t1Roles, t1Runes),
			Pills:   tier1Pills,
		},
		{
			Title:   "附灵轮盘 · 二阶轮盘",
			Summary: fmt.Sprintf("已解锁 %d/3 格 · 附灵 %d 位伙伴 · 符石 %d 颗", t2Unlocked, t2Roles, t2Runes),
			Badge:   fmt.Sprintf("%d/3 格 · %d 符石", t2Roles, t2Runes),
			Pills:   tier2Pills,
		},
		{
			Title:   "附灵卦阵",
			Summary: arrSummary,
			Badge:   arrBadge,
			Pills:   arrayPills,
		},
	}

	badge := fmt.Sprintf("一阶 %d/5 · 二阶 %d/3 · 卦阵 %d", t1Roles, t2Roles, arrRoles)
	return web.CultivationModuleCard{
		Key:     "partner_soul",
		Name:    "附灵",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   badge,
		Summary: fmt.Sprintf("一阶轮盘 %d/5（符石 %d）、二阶轮盘 %d/3（符石 %d）、附灵卦阵 %s", t1Roles, t1Runes, t2Roles, t2Runes, arrMetricVal),
		Metrics: []web.CultivationMetric{
			{Label: "一阶轮盘", Value: fmt.Sprintf("%d / %d 格", t1Roles, t1Unlocked), Tone: "ok"},
			{Label: "二阶轮盘", Value: fmt.Sprintf("%d / %d 格", t2Roles, t2Unlocked), Tone: "accent"},
			{Label: "已装符石", Value: fmt.Sprintf("%d 颗", totalRunes)},
			{Label: "附灵卦阵", Value: arrMetricVal, Tone: arrMetricTone},
		},
		SubSections: subSections,
	}
}

// collectFiveElementsDiskTeam 全队共享「五行圆盘」（532/0 + 532/2）：
// 展示五行当前经验、提升至下一级还需经验、已有五行精华个数、五行等级及赋属角色、潜能。
func (c *RoleDetailController) collectFiveElementsDiskTeam(ctx context.Context, sess *client.RoleSession, charName string, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsDiskInfoPacket(), protocol.ActionIDFiveElementsDiskInfo)
	if !ok {
		return notOpenCard("five_elements_plate", "五行圆盘", "team_shared", "532/0 五行圆盘未开放")
	}
	disk, err := protocol.ParseFiveElementsDiskResponse(resp.Payload)
	if err != nil || disk == nil || len(disk.Disks) == 0 {
		return notOpenCard("five_elements_plate", "五行圆盘", "team_shared", "五行圆盘暂无数据")
	}

	// 构建 game role_id -> 角色名映射（主角使用昵称）
	mainGameRoleID := int32(0)
	roleNameByGameID := make(map[int32]string, len(partners))
	for _, pt := range partners {
		if pt.IsMain && pt.GameRoleID > 0 {
			mainGameRoleID = pt.GameRoleID
		}
		if pt.GameRoleID > 0 && pt.Name != "" {
			roleNameByGameID[pt.GameRoleID] = pt.Name
		}
	}
	resolveRoleName := func(rid int32) string {
		if mainGameRoleID > 0 && rid == mainGameRoleID && charName != "" {
			return charName
		}
		if nm := roleNameByGameID[rid]; nm != "" {
			return nm
		}
		return c.roleTypeName(rid)
	}

	// 统计每系赋属角色（来自 532/0 potential_list）
	assignedRoles := make(map[uint8][]string)
	totalAssigned := 0
	for _, pot := range disk.Potentials {
		for _, rid := range pot.RoleIDs {
			if rid > 0 {
				assignedRoles[pot.PropertyID] = append(assignedRoles[pot.PropertyID], resolveRoleName(rid))
				totalAssigned++
			}
		}
	}

	// 统计每系已有五行精华个数（来自 532/0 material_list）
	essenceByProp := make(map[uint8]int32)
	var extraMaterials []web.CultivationAttrPill
	var totalEssence int32
	for _, mat := range disk.Materials {
		if pid, okP := protocol.FiveElementsEssenceItemToProp[mat.ItemID]; okP {
			essenceByProp[pid] += mat.ItemNum
			totalEssence += mat.ItemNum
		} else if mat.ItemNum > 0 {
			itemName := fmt.Sprintf("材料#%d", mat.ItemID)
			if c.dictRepo != nil {
				if it, iErr := c.dictRepo.GetItem(int(mat.ItemID)); iErr == nil && it != nil && it.Name != "" {
					itemName = it.Name
				}
			}
			extraMaterials = append(extraMaterials, web.CultivationAttrPill{
				Text: fmt.Sprintf("%s ×%d", itemName, mat.ItemNum),
			})
			totalEssence += mat.ItemNum
		}
	}

	// 按 property_id 1..5（金木水火土）排序
	slots := append([]protocol.FiveElementsDiskSlot(nil), disk.Disks...)
	sort.Slice(slots, func(i, j int) bool { return slots[i].PropertyID < slots[j].PropertyID })

	var sumParts []string
	var totalLv, totalMaxLv int32
	var totalQianNengRemain int32
	totalSkillLevels := 0
	var items []web.CultivationItem
	var essencePills []web.CultivationAttrPill

	for _, d := range slots {
		elem := protocol.FiveElementName(int(d.PropertyID))
		totalLv += int32(d.DiskLevel)
		totalMaxLv += int32(d.MaxLevel)
		sumParts = append(sumParts, fmt.Sprintf("%sLv.%d", elem, d.DiskLevel))

		// 查询 532/2 获取该系潜能点与 12 项潜能技能状态
		var detail *protocol.FiveElementsDiskDetail
		if dResp, dOK := c.callReadOnly(ctx, sess, protocol.BuildFiveElementsDiskDetailPacket(d.PropertyID), protocol.ActionIDFiveElementsDiskDetail); dOK {
			if parsed, pErr := protocol.ParseFiveElementsDiskDetailResponse(dResp.Payload); pErr == nil {
				detail = parsed
			}
		}

		needTotal, remExp, isFull := protocol.FiveElementsDiskNextLevelNeedExp(d.PropertyID, d.DiskLevel, d.MaxLevel, d.NowExp)
		baseAttrs := []string{
			fmt.Sprintf("当前经验 %d", d.NowExp),
		}
		if isFull {
			baseAttrs = append(baseAttrs, "已满级")
		} else {
			baseAttrs = append(baseAttrs, fmt.Sprintf("升至Lv.%d还需 %d（需总计 %d）", d.DiskLevel+1, remExp, needTotal))
		}
		esNum := essenceByProp[d.PropertyID]
		baseAttrs = append(baseAttrs, fmt.Sprintf("%s之精华 ×%d", elem, esNum))
		essencePills = append(essencePills, web.CultivationAttrPill{
			Text: fmt.Sprintf("%s之精华 ×%d", elem, esNum),
		})

		// 潜能胶囊：可用潜能点 + 已加点潜能技能
		var qnPills []web.CultivationAttrPill
		emptyQnHint := ""
		if detail != nil {
			totalQianNengRemain += detail.QianNengPoint
			if detail.QianNengPoint > 0 {
				qnPills = append(qnPills, web.CultivationAttrPill{
					Text:       fmt.Sprintf("可用潜能 %d 点", detail.QianNengPoint),
					ColorLabel: "可加点",
				})
			}
			for _, sk := range detail.Skills {
				if sk.SkillLevel == 0 {
					continue
				}
				totalSkillLevels += int(sk.SkillLevel)
				meta := protocol.FiveElementsDiskSkillCatalog[sk.SkillID]
				lbl, desc := protocol.FormatFiveElementsDiskSkillEffect(sk.SkillID, sk.SkillLevel)
				colLabel := fmt.Sprintf("Lv.%d/%d", sk.SkillLevel, sk.SkillMaxLevel)
				if meta.Seq > 10 {
					colLabel = "绝技"
				}
				qnPills = append(qnPills, web.CultivationAttrPill{
					Text:       lbl,
					ColorLabel: colLabel,
					IsMax:      sk.SkillMaxLevel > 0 && sk.SkillLevel >= sk.SkillMaxLevel,
					Hint:       desc,
				})
			}
			if len(qnPills) == 0 {
				emptyQnHint = "潜能 0 点（暂未分配）"
			}
		} else {
			emptyQnHint = "潜能数据暂不可用"
		}

		roles := assignedRoles[d.PropertyID]
		sub := "赋属角色：暂无"
		if len(roles) > 0 {
			sub = "赋属角色：" + strings.Join(roles, "、")
		}

		items = append(items, web.CultivationItem{
			Title:              fmt.Sprintf("%s系圆盘", elem),
			Subtitle:           sub,
			Badge:              fmt.Sprintf("Lv.%d / %d", d.DiskLevel, d.MaxLevel),
			BaseAttrsLabel:     "经验与精华",
			BaseAttrs:          baseAttrs,
			AttrPillsLabel:     "潜能",
			AttrPills:          qnPills,
			AttrPillsEmptyHint: emptyQnHint,
			Tone:               "accent",
			Quality:            4,
		})
	}
	essencePills = append(essencePills, extraMaterials...)

	subSections := []web.CultivationSubSection{
		{
			Title: "已有五行精华",
			Badge: fmt.Sprintf("共 %d 个", totalEssence),
			Pills: essencePills,
		},
	}

	return web.CultivationModuleCard{
		Key:     "five_elements_plate",
		Name:    "五行圆盘",
		Group:   "team_shared",
		Status:  "ok",
		Badge:   fmt.Sprintf("总 Lv.%d/%d", totalLv, totalMaxLv),
		Summary: fmt.Sprintf("五行圆盘：%s（精华共 %d，赋属 %d 名角色，潜能已点 %d 级 / 剩余 %d 点）", strings.Join(sumParts, " · "), totalEssence, totalAssigned, totalSkillLevels, totalQianNengRemain),
		Metrics: []web.CultivationMetric{
			{Label: "圆盘总等级", Value: fmt.Sprintf("Lv.%d / %d", totalLv, totalMaxLv), Tone: "accent"},
			{Label: "五行精华", Value: fmt.Sprintf("%d 个", totalEssence), Tone: "warn"},
			{Label: "赋属角色", Value: fmt.Sprintf("%d 名", totalAssigned), Tone: "ok"},
			{Label: "潜能状态", Value: fmt.Sprintf("已点 %d 级 · 剩 %d 点", totalSkillLevels, totalQianNengRemain), Tone: func() string {
				if totalQianNengRemain > 0 {
					return "ok"
				}
				return "muted"
			}()},
		},
		SubSections: subSections,
		Items:       items,
	}
}

// collectArmorRefineTeam 全队神甲精炼总览（512/0 Mod_ArmorRefine_Base.armor_refine_info）。
// 展示精炼星级、阵上角色初始神甲，以及免伤 / 绝技防御 / 额外血量恢复 / 绝对伤害减免 4 项神甲效果与星阶效果。
func (c *RoleDetailController) collectArmorRefineTeam(ctx context.Context, sess *client.RoleSession, charName string, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildArmorRefineInfoPacket(), protocol.ActionIDArmorRefineInfo)
	if !ok {
		return notOpenCard("armor_refine_team", "神甲", "team_shared", "512/0 神甲系统未开放")
	}
	ar, err := protocol.ParseArmorRefineInfoResponse(resp.Payload)
	if err != nil || ar == nil {
		return notOpenCard("armor_refine_team", "神甲", "team_shared", "神甲数据解析失败")
	}

	partnerByGameRole := make(map[int32]web.RolePartnerSummary, len(partners))
	for _, p := range partners {
		if p.GameRoleID > 0 {
			partnerByGameRole[p.GameRoleID] = p
		}
	}

	// 1. 精炼星级与晶石指标
	isMaxStar := int(ar.Level) >= protocol.ArmorRefineMaxLevel
	badge := fmt.Sprintf("精炼 %d 星", ar.Level)
	starVal := fmt.Sprintf("%d 星 / %d 星", ar.Level, protocol.ArmorRefineMaxLevel)
	starTone := "accent"
	if isMaxStar {
		badge = fmt.Sprintf("%d 星 · 满星", ar.Level)
		starVal = fmt.Sprintf("%d 星（满星）", ar.Level)
		starTone = "ok"
	}
	stoneVal := fmt.Sprintf("%d / %d", ar.RefineStoneNum, ar.NeedRefineStoneNum)
	if isMaxStar || ar.NeedRefineStoneNum <= 0 {
		stoneVal = fmt.Sprintf("%d（已满星）", ar.RefineStoneNum)
	}
	stageTotal := len(ar.Stages)
	if stageTotal == 0 {
		stageTotal = 3
	}
	stageTone := "muted"
	if ar.ActiveStageCount > 0 {
		stageTone = "ok"
	}

	metrics := []web.CultivationMetric{
		{Label: "精炼星级", Value: starVal, Tone: starTone},
		{Label: "神甲晶石", Value: stoneVal},
		{Label: "星阶激活", Value: fmt.Sprintf("%d / %d 阶", ar.ActiveStageCount, stageTotal), Tone: stageTone},
	}

	// 2. 初始神甲（阵上角色初始神甲数量）
	type armorRoleRow struct {
		name     string
		armorNum uint8
		isMain   bool
		deploy   string
		roleID   int32
	}
	roleRows := make([]armorRoleRow, 0, len(ar.Roles))
	var maxArmor uint8
	for _, r := range ar.Roles {
		if r.ArmorNum > maxArmor {
			maxArmor = r.ArmorNum
		}
		isMain := protocol.MainRoleIDs[r.RoleID]
		deploy := ""
		name := ""
		if p, found := partnerByGameRole[r.RoleID]; found {
			if p.IsMain {
				isMain = true
			}
			deploy = p.DeployState
			name = p.Name
		}
		if isMain && charName != "" {
			name = charName
		}
		if name == "" {
			name = c.roleTypeName(r.RoleID)
		}
		if name == "" {
			name = fmt.Sprintf("角色 #%d", r.RoleID)
		}
		roleRows = append(roleRows, armorRoleRow{
			name:     name,
			armorNum: r.ArmorNum,
			isMain:   isMain,
			deploy:   deploy,
			roleID:   r.RoleID,
		})
	}
	deployOrder := func(s string) int {
		switch s {
		case "active":
			return 0
		case "replace":
			return 1
		default:
			return 2
		}
	}
	sort.Slice(roleRows, func(i, j int) bool {
		if roleRows[i].isMain != roleRows[j].isMain {
			return roleRows[i].isMain
		}
		di, dj := deployOrder(roleRows[i].deploy), deployOrder(roleRows[j].deploy)
		if di != dj {
			return di < dj
		}
		if roleRows[i].armorNum != roleRows[j].armorNum {
			return roleRows[i].armorNum > roleRows[j].armorNum
		}
		return roleRows[i].roleID < roleRows[j].roleID
	})

	var subSections []web.CultivationSubSection
	if len(roleRows) > 0 {
		rolePills := make([]web.CultivationAttrPill, 0, len(roleRows))
		for _, rr := range roleRows {
			rolePills = append(rolePills, web.CultivationAttrPill{
				Text: fmt.Sprintf("%s · %d 片", rr.name, rr.armorNum),
			})
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "初始神甲",
			Summary: fmt.Sprintf("阵上角色初始神甲数量 · 最高 %d 片", maxArmor),
			Badge:   fmt.Sprintf("%d 名角色", len(roleRows)),
			Pills:   rolePills,
		})
	}

	// 3. 星阶效果（一阶 / 二阶 / 三阶，若有下发则一并展示）
	if len(ar.Stages) > 0 {
		stages := append([]protocol.ArmorRefineStageEntry(nil), ar.Stages...)
		sort.Slice(stages, func(i, j int) bool { return stages[i].StageID < stages[j].StageID })
		stagePills := make([]web.CultivationAttrPill, 0, len(stages))
		for _, st := range stages {
			meta, ok := protocol.LookupArmorRefineStage(st.StageID)
			stName := fmt.Sprintf("%d阶效果", st.StageID)
			desc := ""
			if ok {
				stName = meta.Name
				desc = meta.Desc
			}
			status := "未激活"
			if st.IsActive {
				status = "已激活"
			} else if ok {
				desc = fmt.Sprintf("%s（需 %d 星 + %d 晶石）", desc, meta.RequireArmorRefineLevel, meta.RequireRefineStoneNum)
			}
			stagePills = append(stagePills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%s · %s", stName, status),
				SubText: desc,
			})
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title: "星阶效果",
			Badge: fmt.Sprintf("已激活 %d / %d 阶", ar.ActiveStageCount, len(stages)),
			Pills: stagePills,
		})
	}

	// 4. 4 项神甲属性（免伤 / 绝技防御 / 额外血量恢复 / 绝对伤害减免）
	skillByID := make(map[uint8]protocol.ArmorRefineSkillEntry, len(ar.Skills))
	for _, sk := range ar.Skills {
		skillByID[sk.SkillID] = sk
	}
	var items []web.CultivationItem
	var skillSummaries []string
	for _, skillID := range []uint8{1, 2, 3, 4} {
		sk := skillByID[skillID]
		name := protocol.ArmorRefineSkillName(skillID)
		if name == "" {
			name = fmt.Sprintf("技能 #%d", skillID)
		}
		itemBadge := "未解锁"
		subtitle := ""
		tone := "muted"
		detail := ""
		if sk.Level > 0 {
			itemBadge = fmt.Sprintf("%d / %d 级", sk.Level, protocol.ArmorRefineSkillMaxLevel)
			if int(sk.Level) >= protocol.ArmorRefineSkillMaxLevel {
				tone = "ok"
				subtitle = "已满级"
			} else {
				tone = "accent"
				var nextReq uint8
				if nextMeta, ok := protocol.LookupArmorRefineSkillLevel(skillID, sk.Level+1); ok {
					nextReq = nextMeta.RequireArmorRefineLevel
				}
				if nextReq > 0 {
					subtitle = fmt.Sprintf("下级需 %d 星", nextReq)
				}
			}
			if curMeta, ok := protocol.LookupArmorRefineSkillLevel(skillID, sk.Level); ok {
				detail = curMeta.Desc
			}
			skillSummaries = append(skillSummaries, fmt.Sprintf("%s %d级", name, sk.Level))
		} else {
			reqLv := sk.RequireArmorRefineLevel
			lv1Desc := ""
			if m1, ok := protocol.LookupArmorRefineSkillLevel(skillID, 1); ok {
				if reqLv == 0 {
					reqLv = m1.RequireArmorRefineLevel
				}
				lv1Desc = m1.Desc
			}
			if reqLv > 0 {
				subtitle = fmt.Sprintf("需 %d 星解锁", reqLv)
			}
			if lv1Desc != "" {
				detail = fmt.Sprintf("精炼至 %d 星激活：%s", reqLv, lv1Desc)
			}
			skillSummaries = append(skillSummaries, fmt.Sprintf("%s 未解锁", name))
		}
		items = append(items, web.CultivationItem{
			Title:    name,
			Subtitle: subtitle,
			Badge:    itemBadge,
			Detail:   detail,
			Tone:     tone,
		})
	}

	summary := fmt.Sprintf("精炼 %d/%d 星 · 初始神甲 %d 名角色 · %s", ar.Level, protocol.ArmorRefineMaxLevel, len(roleRows), strings.Join(skillSummaries, " · "))
	return web.CultivationModuleCard{
		Key:         "armor_refine_team",
		Name:        "神甲",
		Group:       "team_shared",
		Status:      "ok",
		Badge:       badge,
		Summary:     summary,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
	}
}

// collectSpecialEffectTeam 全账号特效与轮回技能（275/0）。
func (c *RoleDetailController) collectSpecialEffectTeam(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	card := c.collectSpecialEffect(ctx, sess)
	card.Group = "team_shared"
	return card
}

// collectBloodlineTeamAssign 全队血脉穿戴分配总览（116/0）。
// collectJuYuanTeamAssign 全队系统「聚元」（247/0 Mod_Juyuan_Base.get_info）：
// 展示每枚聚元精魄等级（如十三阶精魄）、武力/绝技/法术/生命数值加成（含元气炼化额外加成）、装备伙伴。
func (c *RoleDetailController) collectJuYuanTeamAssign(ctx context.Context, sess *client.RoleSession, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildJuYuanGetInfoPacket(), protocol.ActionIDJuYuanGetInfo)
	if !ok {
		return notOpenCard("juyuan_assign", "聚元", "team_assign", "247/0 聚元面板未开放或无回包")
	}
	info, err := protocol.ParseJuYuanGetInfoResponse(resp.Payload)
	if err != nil || info == nil {
		return notOpenCard("juyuan_assign", "聚元", "team_assign", "聚元数据解析失败")
	}
	if len(info.Spirits) == 0 {
		return notOpenCard("juyuan_assign", "聚元", "team_assign", "当前暂无聚元精魄")
	}

	partnerNames := make(map[int32]string, len(partners)+len(info.Roles))
	for _, p := range partners {
		if p.PlayerRoleID > 0 && p.Name != "" {
			partnerNames[p.PlayerRoleID] = p.Name
		}
	}
	for _, r := range info.Roles {
		if r.PlayerRoleID > 0 && partnerNames[r.PlayerRoleID] == "" && r.RoleID > 0 {
			partnerNames[r.PlayerRoleID] = c.roleTypeName(int32(r.RoleID))
		}
	}

	spirits := append([]protocol.JuYuanSpiritEntry(nil), info.Spirits...)
	sort.Slice(spirits, func(i, j int) bool {
		ei := spirits[i].PlayerRoleID > 0
		ej := spirits[j].PlayerRoleID > 0
		if ei != ej {
			return ei
		}
		if spirits[i].Level != spirits[j].Level {
			return spirits[i].Level > spirits[j].Level
		}
		return spirits[i].ID < spirits[j].ID
	})

	equippedCnt := 0
	var maxLevel int8
	var items []web.CultivationItem
	for _, sp := range spirits {
		if sp.Level > maxLevel {
			maxLevel = sp.Level
		}
		stageName := protocol.JuYuanStageName(sp.Level)
		wearer := "未装备"
		tone := "muted"
		if sp.PlayerRoleID > 0 {
			equippedCnt++
			tone = "ok"
			if nm := partnerNames[sp.PlayerRoleID]; nm != "" {
				wearer = "装备伙伴：" + nm
			} else {
				wearer = fmt.Sprintf("装备伙伴：#%d", sp.PlayerRoleID)
			}
		}

		rate := sp.TotalAddRate()
		effHP := sp.EffectiveHealthPlus()
		badge := "未装备"
		if sp.PlayerRoleID > 0 {
			badge = "已装备"
		}
		if rate > 0 {
			badge = fmt.Sprintf("元气 +%d%%", rate)
		}

		baseAttrs := []string{
			protocol.FormatJuYuanBonus("武力", sp.WuLiPlus, rate),
			protocol.FormatJuYuanBonus("绝技", sp.JueJiPlus, rate),
			protocol.FormatJuYuanBonus("法术", sp.FaShuPlus, rate),
			protocol.FormatJuYuanBonus("生命", effHP, rate),
		}

		items = append(items, web.CultivationItem{
			Title:          stageName,
			Subtitle:       wearer,
			Badge:          badge,
			BaseAttrsLabel: "数值加成",
			BaseAttrs:      baseAttrs,
			Tone:           tone,
		})
	}

	maxStageName := protocol.JuYuanStageName(maxLevel)
	metrics := []web.CultivationMetric{
		{Label: "精魄数量", Value: fmt.Sprintf("%d 枚", len(spirits)), Tone: "ok"},
		{Label: "已装备", Value: fmt.Sprintf("%d / %d", equippedCnt, len(spirits)), Tone: "accent"},
		{Label: "最高阶位", Value: maxStageName, Tone: "warn"},
	}

	return web.CultivationModuleCard{
		Key:     "juyuan_assign",
		Name:    "聚元",
		Group:   "team_assign",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 枚 · 最高 %s", len(spirits), maxStageName),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectBloodlineTeamAssign(ctx context.Context, sess *client.RoleSession, partners []web.RolePartnerSummary) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBloodlineInfoPacket(sess.LastActionID()), 0x00740000)
	if !ok {
		return notOpenCard("bloodline_assign", "血脉", "team_assign", "116/0 血脉面板未开放或无回包")
	}
	panel, err := protocol.ParseBloodlinePanelFull(resp.Payload)
	if err != nil || panel == nil {
		return notOpenCard("bloodline_assign", "血脉", "team_assign", "血脉数据解析失败")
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
		Name:    "血脉",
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
		return notOpenCard("golden_dan_assign", "金丹", "team_assign", "139/0 金丹面板未开放或暂无金丹")
	}
	dans, err := protocol.ParseGoldenDanListResponse(resp.Payload)
	if err != nil || len(dans) == 0 {
		return notOpenCard("golden_dan_assign", "金丹", "team_assign", "暂无金丹数据")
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
		Name:    "金丹",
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


// collectAmagicEquip 采集角色法器与器灵状态（名称、星级、灵阶、等级、属性、法术）及属性总览 (Mod 796)。
func (c *RoleDetailController) collectAmagicEquip(
	ctx context.Context,
	sess *client.RoleSession,
	playerRoleID int32,
) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildAmagicEquipPanelInfoPacket(), protocol.ActionIDAmagicEquipPanelInfo)
	if !ok || resp == nil {
		return notOpenCard("amagic_equip", "法器与器灵", "equip", "240级完成万法界任务开启诸法器灵系统")
	}
	panel, err := protocol.ParseAmagicEquipPanelInfo(resp.Payload)
	if err != nil {
		return notOpenCard("amagic_equip", "法器与器灵", "equip", "法器与器灵面板解析失败")
	}

	var matchedRole *protocol.AmagicEquipRoleWire
	for i := range panel.Roles {
		if panel.Roles[i].PlayerRoleID == playerRoleID {
			matchedRole = &panel.Roles[i]
			break
		}
	}
	if matchedRole == nil {
		return notOpenCard("amagic_equip", "法器与器灵", "equip", "当前角色暂无诸法器灵数据")
	}

	// 可选拉取 796/1 附魔详情，确认是否存在附魔强化技能
	var enchantInfo *protocol.AmagicEquipEnchantInfo
	if len(matchedRole.Equips) > 0 {
		if infoResp, ok := c.callReadOnly(ctx, sess, protocol.BuildAmagicEquipItemInfoPacket(playerRoleID), protocol.ActionIDAmagicEquipItemInfo); ok && infoResp != nil {
			if parsed, pErr := protocol.ParseAmagicEquipItemInfo(infoResp.Payload); pErr == nil && parsed != nil {
				enchantInfo = parsed.Enchant
			}
		}
	}

	summary := protocol.CalcAmagicEquipRoleSummary(*matchedRole, panel.TotalLevels)

	var faqiTotalLv, faqiTotalStep, qilingTotalLv, qilingTotalStep int32
	for _, tl := range panel.TotalLevels {
		switch tl.ItemType {
		case protocol.ItemTypeFaQi:
			faqiTotalLv = tl.TotalLevel
			faqiTotalStep = tl.TotalStep
		case protocol.ItemTypeQiLing:
			qilingTotalLv = tl.TotalLevel
			qilingTotalStep = tl.TotalStep
		}
	}

	// 拆分为「法器」槽位与「器灵」槽位
	var faqiEq, qilingEq *protocol.AmagicEquipWeaponWire
	for i := range matchedRole.Equips {
		eq := &matchedRole.Equips[i]
		meta, ok := protocol.LookupAmagicEquipItem(eq.ItemID)
		if !ok {
			if faqiEq == nil {
				faqiEq = eq
			} else if qilingEq == nil {
				qilingEq = eq
			}
			continue
		}
		if meta.ItemType == protocol.ItemTypeFaQi {
			faqiEq = eq
		} else if meta.ItemType == protocol.ItemTypeQiLing {
			qilingEq = eq
		}
	}

	buildSlotCard := func(slotName string, eq *protocol.AmagicEquipWeaponWire) web.CultivationItem {
		if eq == nil {
			return web.CultivationItem{
				Title:  slotName + " · 未装备",
				Badge:  "未装备",
				Tone:   "muted",
				Detail: "当前角色暂未装备" + slotName,
			}
		}
		meta, ok := protocol.LookupAmagicEquipItem(eq.ItemID)
		name := fmt.Sprintf("%s #%d", slotName, eq.ItemID)
		star := int32(0)
		if ok {
			name = meta.Name
			star = meta.Star
		}
		subtitle := fmt.Sprintf("%d星 · %d阶 · Lv.%d", star, eq.Step, eq.Level)
		if eq.EnchantLevel > 0 || eq.EnchantStage > 0 {
			subtitle += fmt.Sprintf(" · 附魔 Lv.%d(%d段)", eq.EnchantLevel, eq.EnchantStage)
		}

		// 属性：等级基础属性 + 附魔属性
		lvlAttrs := protocol.CalcAmagicEquipLevelAttrs(eq.ItemID, eq.Level)
		encAttrs := protocol.CalcAmagicEquipEnchantAttrs(eq.ItemID, eq.EnchantLevel, eq.EnchantStage)
		attrByID := make(map[int32]*protocol.AmagicEquipAttrEntry, len(lvlAttrs)+len(encAttrs))
		attrOrder := make([]int32, 0, len(lvlAttrs)+len(encAttrs))
		for _, a := range lvlAttrs {
			cp := a
			attrByID[a.AttrID] = &cp
			attrOrder = append(attrOrder, a.AttrID)
		}
		for _, a := range encAttrs {
			if cur, exists := attrByID[a.AttrID]; exists {
				cur.Value += a.Value
			} else {
				cp := a
				attrByID[a.AttrID] = &cp
				attrOrder = append(attrOrder, a.AttrID)
			}
		}
		baseAttrs := make([]string, 0, len(attrOrder))
		for _, aid := range attrOrder {
			a := attrByID[aid]
			baseAttrs = append(baseAttrs, fmt.Sprintf("%s +%s", a.Name, protocol.FormatAmagicEquipAttrValue(a.AddType, a.Value)))
		}

		// 法术：按灵阶解锁的全部法术（若已开启附魔强化则展示升级版法术）
		useUpgraded := eq.EnchantLevel > 0 || (enchantInfo != nil && enchantInfo.IsHaveEnchant)
		allSkills := protocol.CalcAmagicEquipSkills(eq.ItemID, eq.Step, useUpgraded)
		skillPills := make([]web.CultivationAttrPill, 0, len(allSkills))
		for _, sk := range allSkills {
			if !sk.Activated {
				continue
			}
			label := sk.Name
			if label == "" {
				label = fmt.Sprintf("法术 #%d", sk.SkillID)
			}
			skillPills = append(skillPills, web.CultivationAttrPill{
				Text:    fmt.Sprintf("%d阶 · %s", sk.Step, label),
				SubText: sk.Desc,
			})
		}
		if enchantInfo != nil && enchantInfo.IsHaveEnchant && enchantInfo.EnchantItemSkillID > 0 {
			if esk, ok := protocol.LookupAmagicEquipSkill(enchantInfo.EnchantItemSkillID); ok {
				skillPills = append(skillPills, web.CultivationAttrPill{
					Text:      "附魔法术 · " + esk.Name,
					SubText:   esk.Desc,
					Badge:     "附魔",
					Highlight: true,
				})
			}
		}

		return web.CultivationItem{
			Title:              slotName + " · " + name,
			Subtitle:           subtitle,
			Badge:              fmt.Sprintf("%d星 · %d阶 · Lv.%d", star, eq.Step, eq.Level),
			BaseAttrsLabel:     "属性",
			BaseAttrs:          baseAttrs,
			AttrPillsLabel:     fmt.Sprintf("法术（已解锁 %d 项）", len(skillPills)),
			AttrPills:          skillPills,
			AttrPillsEmptyHint: "暂未解锁法术",
			Tone:               "accent",
		}
	}

	items := []web.CultivationItem{
		buildSlotCard("法器", faqiEq),
		buildSlotCard("器灵", qilingEq),
	}

	equippedCount := 0
	if faqiEq != nil {
		equippedCount++
	}
	if qilingEq != nil {
		equippedCount++
	}

	resText := "未触发"
	resTone := "muted"
	if summary.IsResonance {
		resText = fmt.Sprintf("%s %d阶 (+%d%%)", summary.ResonancePrefix, summary.ResonanceStep, summary.ResonanceAddPct)
		resTone = "ok"
	}

	metrics := []web.CultivationMetric{
		{Label: "已装备", Value: fmt.Sprintf("%d / 2", equippedCount), Tone: "accent"},
		{Label: "套装共鸣", Value: resText, Tone: resTone},
		{Label: "法器总等级", Value: fmt.Sprintf("Lv.%d (+%d%%)", faqiTotalLv, summary.FaQiTotalLvAdd), Hint: fmt.Sprintf("全队法器总灵阶 %d", faqiTotalStep)},
		{Label: "器灵总等级", Value: fmt.Sprintf("Lv.%d (+%d%%)", qilingTotalLv, summary.QiLingTotalLvAdd), Hint: fmt.Sprintf("全队器灵总灵阶 %d", qilingTotalStep)},
	}

	var subSections []web.CultivationSubSection
	if len(summary.TotalAttrs) > 0 {
		attrPills := make([]web.CultivationAttrPill, 0, len(summary.TotalAttrs))
		for _, a := range summary.TotalAttrs {
			totalVal := a.Value + a.ExtraValue
			pill := web.CultivationAttrPill{
				Text: fmt.Sprintf("%s +%s", a.Name, protocol.FormatAmagicEquipAttrValue(a.AddType, totalVal)),
			}
			extraStr := protocol.FormatAmagicEquipAttrValue(a.AddType, a.ExtraValue)
			if a.ExtraValue > 0.0001 && extraStr != "0" && extraStr != "0%" {
				pill.SubText = fmt.Sprintf("基础 +%s · 加成 +%s",
					protocol.FormatAmagicEquipAttrValue(a.AddType, a.Value),
					extraStr)
			}
			attrPills = append(attrPills, pill)
		}
		overviewSummary := "当前角色已装备法器与器灵属性合计"
		if summary.IsResonance {
			overviewSummary += fmt.Sprintf("（含 %s %d阶共鸣 +%d%% 及总等级加成）", summary.ResonancePrefix, summary.ResonanceStep, summary.ResonanceAddPct)
		} else if summary.FaQiTotalLvAdd > 0 || summary.QiLingTotalLvAdd > 0 {
			overviewSummary += "（含全队总等级百分比加成）"
		}
		subSections = append(subSections, web.CultivationSubSection{
			Title:   "属性总览",
			Badge:   fmt.Sprintf("%d 项", len(attrPills)),
			Summary: overviewSummary,
			Pills:   attrPills,
		})
	}

	badge := fmt.Sprintf("%d/2 已装备", equippedCount)
	if summary.IsResonance {
		badge = fmt.Sprintf("%s共鸣 %d阶", summary.ResonancePrefix, summary.ResonanceStep)
	}
	summaryText := fmt.Sprintf("已装备 %d/2（法器与器灵），属性总览 %d 项", equippedCount, len(summary.TotalAttrs))
	if summary.IsResonance {
		summaryText = fmt.Sprintf("%s · 共鸣 %s %d阶(+%d%%)", summaryText, summary.ResonancePrefix, summary.ResonanceStep, summary.ResonanceAddPct)
	}

	return web.CultivationModuleCard{
		Key:         "amagic_equip",
		Name:        "法器与器灵",
		Group:       "equip",
		Status:      "ok",
		Badge:       badge,
		Summary:     summaryText,
		Metrics:     metrics,
		SubSections: subSections,
		Items:       items,
	}
}
