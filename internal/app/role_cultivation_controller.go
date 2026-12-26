package app

import (
	"context"
	"fmt"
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
	case 1:
		return "武器"
	case 2:
		return "魂器"
	case 3:
		return "护符"
	case 4:
		return "战靴"
	case 5:
		return "战甲"
	case 6:
		return "头盔"
	default:
		return fmt.Sprintf("部位 %d", gridID)
	}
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
	// 一、装备与器物 (equip): 常规装备+封灵、橙装、神兵/圣器+护甲淬炼、符印
	// ═══════════════════════════════════════════════════════════════

	// 1. 常规装备 (2/52) + 封灵灵件 (34/4)
	modules = append(modules, c.collectEquipmentAndSealSoul(ctx, sess, targetPRID))

	// 2. 橙装 (144/0)
	modules = append(modules, c.collectOrangeEquipment(ctx, sess, targetPRID))

	// 3. 神兵 / 圣器 (280/0) + 护甲淬炼 (512/0)
	modules = append(modules, c.collectSantWeaponAndArmorRefine(ctx, sess, targetPRID, detailSnap.ArtifactLevel, detailSnap.ArtifactStage))

	// 4. 符印 (72/0)
	modules = append(modules, c.collectSigil(ctx, sess))

	// ═══════════════════════════════════════════════════════════════
	// 二、内修与潜能 (inner): 五行+五行盘、血脉、金丹、命格、渡劫、丹药
	// ═══════════════════════════════════════════════════════════════

	// 5. 五行之灵 (168/1) + 五行盘 (532/0)
	modules = append(modules, c.collectFiveElements(ctx, sess, targetPRID, targetGameRoleID))

	// 6. 血脉 / 血魄 (116/0 + 116/23)
	modules = append(modules, c.collectBloodline(ctx, sess, targetGameRoleID))

	// 7. 金丹 (139/0 + 139/9)
	modules = append(modules, c.collectGoldenDan(ctx, sess, targetPRID, targetGameRoleID, detailSnap.Partners))

	// 8. 命格 (22/6)
	modules = append(modules, c.collectFateList(ctx, sess, targetPRID))

	// 9. 渡劫 / 境界 (37/0)
	modules = append(modules, c.collectDujie(ctx, sess, targetPRID))

	// 10. 丹药服用进度 (2/30)
	modules = append(modules, c.collectElixirRecord(ctx, sess, targetPRID))

	// ═══════════════════════════════════════════════════════════════
	// 三、进阶与形态 (advanced): 伙伴升阶/觉醒、仙魂/觉醒元神、特效/轮回技能
	// ═══════════════════════════════════════════════════════════════

	// 11. 伙伴升阶 & 觉醒 (152/0 + 199/30)
	modules = append(modules, c.collectUpgradeAndAwake(ctx, sess, targetPRID, targetGameRoleID))

	// 12. 仙魂 / 觉醒元神 (322/2 + 839/1)
	modules = append(modules, c.collectPartnerSoulAndAwakeSoul(ctx, sess, targetPRID))

	// 13. 特效 / 轮回技能 (275/0)
	modules = append(modules, c.collectSpecialEffect(ctx, sess))

	// ═══════════════════════════════════════════════════════════════
	// 四、主角专属 (main_exclusive): 仅选中主角时拉取并展示
	// ═══════════════════════════════════════════════════════════════
	if isMain {
		modules = append(modules, c.collectMainRoleSaint(ctx, sess))
		modules = append(modules, c.collectMainRoleFaXiang(ctx, sess))
		modules = append(modules, c.collectXiuZhenRealm(detailSnap))
		modules = append(modules, c.collectDestinySword(ctx, sess, targetPRID))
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

	modules := []web.CultivationModuleCard{
		c.collectDragonBallAndPet(ctx, sess, ps.PlayerID),
		c.collectMagicWeapon(ctx, sess),
		c.collectMounts(ctx, sess),
		c.collectResearchAndMagicArray(ctx, sess, ps.PlayerID),
		c.collectTactics(ctx, sess),
		c.collectGongfa(ctx, sess),
		c.collectEudemonsAndGems(ctx, sess),
		c.collectSoulAbyss(ctx, sess),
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

func (c *RoleDetailController) collectEquipmentAndSealSoul(ctx context.Context, sess *client.RoleSession, playerRoleID int32) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildRoleEquipListPacket(playerRoleID), protocol.ActionIDRoleEquipList)
	if !ok {
		return notOpenCard("equipment", "常规装备与封灵", "equip", "2/52 装备列表暂无回包")
	}
	equips, err := protocol.ParseRoleEquipListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("equipment", "常规装备与封灵", "equip", "装备数据解析失败")
	}
	// 同步尝试查封灵灵件 (34/4)
	sealMap := make(map[int32]protocol.SealSoulEquipItem)
	totalSouls := 0
	if sResp, sOK := c.callReadOnly(ctx, sess, protocol.BuildRoleSealSoulPacket(playerRoleID), protocol.ActionIDRoleSealSoulList); sOK {
		if sInfo, sErr := protocol.ParseRoleSealSoulResponse(sResp.Payload); sErr == nil && sInfo != nil {
			for _, si := range sInfo.Items {
				sealMap[si.PlayerItemID] = si
				totalSouls += si.SoulCount
			}
		}
	}

	sort.Slice(equips, func(i, j int) bool { return equips[i].GridID < equips[j].GridID })
	var items []web.CultivationItem
	maxUp, maxGold, maxJewel := int32(0), int32(0), uint8(0)
	for _, eq := range equips {
		if eq.UpgradeLevel > maxUp {
			maxUp = eq.UpgradeLevel
		}
		if eq.GoldID > maxGold {
			maxGold = eq.GoldID
		}
		if eq.JewelLv > maxJewel {
			maxJewel = eq.JewelLv
		}
		name, qual := c.itemName(eq.ItemID)
		var parts []string
		if eq.UpgradeLevel > 0 {
			parts = append(parts, fmt.Sprintf("强化 +%d", eq.UpgradeLevel))
		}
		if eq.GoldID > 0 {
			parts = append(parts, fmt.Sprintf("镀金 %d", eq.GoldID))
		}
		if eq.JewelLv > 0 {
			if eq.JewelUpgradeLevel > 0 {
				parts = append(parts, fmt.Sprintf("魔石 %d级/%d阶", eq.JewelLv, eq.JewelUpgradeLevel))
			} else {
				parts = append(parts, fmt.Sprintf("魔石 %d级", eq.JewelLv))
			}
		}
		if eq.GodEquipLv > 0 {
			parts = append(parts, fmt.Sprintf("神装 %d阶", eq.GodEquipLv))
		}
		if eq.ExtremeUpgradeLevel > 0 {
			parts = append(parts, fmt.Sprintf("极限 +%d", eq.ExtremeUpgradeLevel))
		}
		if eq.OpenLightFirstAttack > 0 {
			parts = append(parts, fmt.Sprintf("开光先攻 +%d", eq.OpenLightFirstAttack))
		}
		if si, ok := sealMap[eq.PlayerItemID]; ok && si.SoulCount > 0 {
			var snames []string
			for _, sid := range si.SoulIDs {
				if len(snames) < 3 {
					snames = append(snames, c.soulName(sid))
				}
			}
			parts = append(parts, fmt.Sprintf("封灵: %s", strings.Join(snames, " / ")))
		}
		items = append(items, web.CultivationItem{
			Title:    name,
			Subtitle: equipSlotName(eq.GridID),
			Badge:    fmt.Sprintf("+%d", eq.UpgradeLevel),
			Detail:   strings.Join(parts, " · "),
			Quality:  qual,
		})
	}
	return web.CultivationModuleCard{
		Key:     "equipment",
		Name:    "常规装备与封灵",
		Group:   "equip",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 件在身", len(equips)),
		Summary: fmt.Sprintf("已穿戴 %d 件装备，最高强化 +%d，镀金最高 %d，魔石最高 %d 级", len(equips), maxUp, maxGold, maxJewel),
		Metrics: []web.CultivationMetric{
			{Label: "已穿戴", Value: fmt.Sprintf("%d/6 件", len(equips)), Tone: "ok"},
			{Label: "最高强化", Value: fmt.Sprintf("+%d", maxUp), Tone: "accent"},
			{Label: "最高镀金", Value: fmt.Sprintf("%d 阶", maxGold)},
			{Label: "最高魔石", Value: fmt.Sprintf("%d 级", maxJewel)},
			{Label: "封灵灵件", Value: fmt.Sprintf("%d 颗", totalSouls)},
		},
		Items: items,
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
	for _, eq := range worn {
		totalStar += eq.StarLevel
		name, qual := c.itemName(eq.OrangeEquipID)
		if qual < 5 {
			qual = 5
		}
		var washParts []string
		for _, wa := range eq.WashAttrs {
			if wa.Value > 0 {
				washParts = append(washParts, fmt.Sprintf("属性#%d +%d", wa.AttrID, wa.Value))
			}
		}
		detail := fmt.Sprintf("槽位 #%d · %d 星", eq.GridID, eq.StarLevel)
		if len(washParts) > 0 {
			detail += " · 洗练: " + strings.Join(washParts, ", ")
		}
		items = append(items, web.CultivationItem{
			Title:    name,
			Subtitle: fmt.Sprintf("槽位 %d", eq.GridID),
			Badge:    fmt.Sprintf("%d 星", eq.StarLevel),
			Detail:   detail,
			Quality:  qual,
			Tone:     "warn",
		})
	}
	summary := fmt.Sprintf("当前角色佩戴 %d 件橙装（总星级 %d），背包闲置 %d 件，橙装碎片 %d", len(worn), totalStar, packCnt, panel.OrangeScrapNum)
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
			{Label: "佩戴总星级", Value: fmt.Sprintf("%d 星", totalStar), Tone: "accent"},
			{Label: "橙装碎片", Value: fmt.Sprintf("%d", panel.OrangeScrapNum)},
			{Label: "洗练灵晶", Value: fmt.Sprintf("%d", panel.LingJingNum)},
		},
		Items: items,
	}
}

func (c *RoleDetailController) collectSantWeaponAndArmorRefine(ctx context.Context, sess *client.RoleSession, playerRoleID int32, artifactLv, artifactStage int32) web.CultivationModuleCard {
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
					metrics = append(metrics, web.CultivationMetric{
						Label: "圣器/神兵", Value: fmt.Sprintf("Lv.%d (%d 件)", r.Level, len(r.Weapons)), Tone: "ok",
					})
					for idx, w := range r.Weapons {
						items = append(items, web.CultivationItem{
							Title:   fmt.Sprintf("神兵 #%d", idx+1),
							Badge:   fmt.Sprintf("Lv.%d", w.Level),
							Detail:  fmt.Sprintf("圣器 ID %d · 灵彩等级 %d", w.ItemID, w.LingCai),
							Quality: 5,
						})
					}
					break
				}
			}
			metrics = append(metrics, web.CultivationMetric{Label: "玄铁/精华", Value: fmt.Sprintf("%d / %d", panel.XuanTie, panel.JingHua)})
		}
	}

	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildArmorRefineInfoPacket(), protocol.ActionIDArmorRefineInfo); ok {
		if ar, err := protocol.ParseArmorRefineInfoResponse(resp.Payload); err == nil && ar != nil {
			anyOK = true
			roleRefineLv := ar.RoleLevels[playerRoleID]
			metrics = append(metrics, web.CultivationMetric{
				Label: "护甲淬炼", Value: fmt.Sprintf("总 Lv.%d (本角色 %d 阶)", ar.Level, roleRefineLv),
			})
			metrics = append(metrics, web.CultivationMetric{
				Label: "淬炼石", Value: fmt.Sprintf("%d / %d", ar.RefineStoneNum, ar.NeedRefineStoneNum),
			})
		}
	}

	if !anyOK {
		return notOpenCard("sant_weapon_refine", "神兵与护甲淬炼", "equip", "神兵与护甲淬炼暂未开放")
	}
	return web.CultivationModuleCard{
		Key:     "sant_weapon_refine",
		Name:    "神兵与护甲淬炼",
		Group:   "equip",
		Status:  "ok",
		Badge:   fmt.Sprintf("神器 %d 阶", artifactStage),
		Summary: fmt.Sprintf("神器 %d 阶 %d 级，已同步圣器/神兵与护甲淬炼进度", artifactStage, artifactLv),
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
	var maxLv uint8
	var items []web.CultivationItem
	for _, st := range info.Stunts {
		if st.IsActivate > 0 {
			activated++
			if st.Level > maxLv {
				maxLv = st.Level
			}
			badge := fmt.Sprintf("Lv.%d", st.Level)
			tone := "ok"
			if st.StuntID == info.CurStuntID {
				badge = fmt.Sprintf("佩戴中 · Lv.%d", st.Level)
				tone = "accent"
			}
			items = append(items, web.CultivationItem{
				Title: fmt.Sprintf("符印 #%d", st.StuntID),
				Badge: badge,
				Tone:  tone,
			})
		}
	}
	return web.CultivationModuleCard{
		Key:     "sigil",
		Name:    "符印",
		Group:   "equip",
		Status:  "ok",
		Badge:   fmt.Sprintf("已激活 %d 个", activated),
		Summary: fmt.Sprintf("已激活 %d/%d 个符印，当前使用符印 #%d（最高 Lv.%d）", activated, len(info.Stunts), info.CurStuntID, maxLv),
		Metrics: []web.CultivationMetric{
			{Label: "已激活符印", Value: fmt.Sprintf("%d/%d", activated, len(info.Stunts)), Tone: "ok"},
			{Label: "当前佩戴", Value: fmt.Sprintf("#%d", info.CurStuntID), Tone: "accent"},
			{Label: "最高等级", Value: fmt.Sprintf("Lv.%d", maxLv)},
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
			sub := fmt.Sprintf("槽位 %d", eq.Pos)
			if propID > 0 {
				sub = protocol.FiveElementName(propID) + "系 · " + sub
			}
			items = append(items, web.CultivationItem{
				Title:    name,
				Subtitle: sub,
				Badge:    fmt.Sprintf("Lv.%d", eq.Level),
				Detail:   fmt.Sprintf("经验 %d", eq.Exp),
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

func (c *RoleDetailController) collectBloodline(ctx context.Context, sess *client.RoleSession, gameRoleID int32) web.CultivationModuleCard {
	var panel *protocol.BloodlinePanel
	if resp, ok := c.callReadOnly(ctx, sess, protocol.BuildBloodlineInfoPacket(sess.LastActionID()), 0x00740000); ok {
		if parsed, err := protocol.ParseBloodlineInfoResponse(resp.Payload); err == nil {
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

	var metrics []web.CultivationMetric
	var items []web.CultivationItem
	maxLv := int32(0)
	if roleBloodLv >= 0 {
		metrics = append(metrics, web.CultivationMetric{
			Label: "当前角色血脉", Value: fmt.Sprintf("Lv.%d", roleBloodLv), Tone: "accent",
		})
	}
	if panel != nil {
		for _, bl := range panel.Bloodlines {
			if bl.Level > maxLv {
				maxLv = bl.Level
			}
			items = append(items, web.CultivationItem{
				Title:    fmt.Sprintf("血脉 #%d", bl.ID),
				Subtitle: fmt.Sprintf("主角等级 %d", bl.MainRoleLevel),
				Badge:    fmt.Sprintf("Lv.%d", bl.Level),
				Detail:   fmt.Sprintf("当前血脉经验 %d", bl.Exp),
				Tone:     "ok",
			})
		}
		metrics = append(metrics,
			web.CultivationMetric{Label: "已激活血脉", Value: fmt.Sprintf("%d 条", len(panel.Bloodlines)), Tone: "ok"},
			web.CultivationMetric{Label: "最高血脉等级", Value: fmt.Sprintf("Lv.%d", maxLv)},
		)
	}
	badge := fmt.Sprintf("最高 Lv.%d", maxLv)
	if roleBloodLv >= 0 {
		badge = fmt.Sprintf("Lv.%d", roleBloodLv)
	}
	return web.CultivationModuleCard{
		Key:     "bloodline",
		Name:    "血脉与血魄",
		Group:   "inner",
		Status:  "ok",
		Badge:   badge,
		Summary: fmt.Sprintf("已激活 %d 条血脉，最高 Lv.%d", len(items), maxLv),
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
		items = append(items, web.CultivationItem{
			Title:    fmt.Sprintf("金丹 #%d", d.DanID),
			Subtitle: wearer,
			Badge:    fmt.Sprintf("%d 阶", d.Height),
			Detail:   fmt.Sprintf("金丹品阶 %d · 实例 #%d", d.Height, d.PlayerDanID),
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
		{Label: "最高品阶", Value: fmt.Sprintf("%d 阶", maxHeight), Tone: "accent"},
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
		Summary: fmt.Sprintf("当前角色佩戴 %d 颗金丹，全号共有 %d 颗（最高 %d 阶）", len(worn), len(dans), maxHeight),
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
	for _, f := range info.Fates {
		if f.Level > maxLv {
			maxLv = f.Level
		}
		fname, qual := c.fateMeta(f.FateID)
		items = append(items, web.CultivationItem{
			Title:    fname,
			Subtitle: fmt.Sprintf("槽位 %d", f.Position),
			Badge:    fmt.Sprintf("Lv.%d", f.Level),
			Detail:   fmt.Sprintf("经验 %d", f.Exp),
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
	var items []web.CultivationItem
	for _, r := range rec.Records {
		totalEaten += r.EatenCount
		totalAttr += r.AttrValue
		if r.EatenCount <= 0 && r.AttrValue <= 0 {
			continue
		}
		eatenKinds++
		name, qual := c.itemName(r.ItemID)
		detail := fmt.Sprintf("已服用 %d 颗 · 累计属性 +%d", r.EatenCount, r.AttrValue)
		if r.NowMaxFuseLv > 0 {
			detail += fmt.Sprintf(" · 融合上限 Lv.%d", r.NowMaxFuseLv)
		}
		items = append(items, web.CultivationItem{
			Title:   name,
			Badge:   fmt.Sprintf("已服 %d 颗", r.EatenCount),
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
			{Label: "累计服用", Value: fmt.Sprintf("%d 颗 (%d 种)", totalEaten, eatenKinds), Tone: "ok"},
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
	for _, e := range info.Infos {
		totalLv += int32(e.Level)
		items = append(items, web.CultivationItem{
			Title: fmt.Sprintf("特效分支 #%d", e.Type),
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
	return web.CultivationModuleCard{
		Key:     "main_faxiang",
		Name:    "主角法相",
		Group:   "main_exclusive",
		Status:  "ok",
		Badge:   side,
		Summary: fmt.Sprintf("当前法相：%s · 佛侧加成 +%d / 魔侧加成 +%d", side, info.FoAttrAdd, info.MoAttrAdd),
		Metrics: []web.CultivationMetric{
			{Label: "当前侧向", Value: side, Tone: "accent"},
			{Label: "佛相属性加成", Value: fmt.Sprintf("+%d", info.FoAttrAdd), Tone: "ok"},
			{Label: "魔相属性加成", Value: fmt.Sprintf("+%d", info.MoAttrAdd)},
		},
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
				items = append(items, web.CultivationItem{
					Title:   name,
					Badge:   fmt.Sprintf("Lv.%d", b.Level),
					Detail:  fmt.Sprintf("品阶 %d · 经验 %d", b.Grade, b.Exp),
					Quality: qual,
				})
			}
		}
	}
	if !anyOK {
		return notOpenCard("dragonball", "龙珠与神龙", "team", "龙珠与神龙未开放")
	}
	return web.CultivationModuleCard{
		Key:     "dragonball",
		Name:    "龙珠与神龙",
		Group:   "team",
		Status:  "ok",
		Badge:   fmt.Sprintf("%d 颗龙珠", totalBalls),
		Summary: strings.Join(summaryParts, " · "),
		Metrics: metrics,
		Items:   items,
	}
}

func (c *RoleDetailController) collectMagicWeapon(ctx context.Context, sess *client.RoleSession) web.CultivationModuleCard {
	resp, ok := c.callReadOnly(ctx, sess, protocol.BuildMagicWeaponInfoPacket(), protocol.ActionIDMagicWeaponInfo)
	if !ok {
		return notOpenCard("magic_weapon", "法宝与灵宝", "team", "273/0 法宝面板未开放")
	}
	p, err := protocol.ParseMagicWeaponInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("magic_weapon", "法宝与灵宝", "team", "法宝数据解析失败")
	}
	var items []web.CultivationItem
	for idx, rw := range p.RoleWeapons {
		if idx >= 10 {
			break
		}
		name, qual := c.itemName(rw.WeaponID)
		items = append(items, web.CultivationItem{
			Title:    name,
			Subtitle: fmt.Sprintf("角色 #%d", rw.PlayerRoleID),
			Badge:    fmt.Sprintf("Lv.%d", rw.WeaponLevel),
			Detail:   fmt.Sprintf("御宝数 %d", rw.YuBaoCount),
			Quality:  qual,
		})
	}
	return web.CultivationModuleCard{
		Key:     "magic_weapon",
		Name:    "法宝与灵宝",
		Group:   "team",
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
		return notOpenCard("mount", "坐骑", "team", "84/1 坐骑面板未开放")
	}
	ml, err := protocol.ParsePlayerMountListResponse(resp.Payload)
	if err != nil {
		return notOpenCard("mount", "坐骑", "team", "坐骑数据解析失败")
	}
	var items []web.CultivationItem
	for idx, m := range ml.Mounts {
		if idx >= 12 {
			break
		}
		name, qual := c.itemName(m.MountID)
		items = append(items, web.CultivationItem{
			Title:   name,
			Badge:   fmt.Sprintf("幻化 %d", len(m.CanChangeIDs)),
			Detail:  fmt.Sprintf("坐骑 ID %d", m.MountID),
			Quality: qual,
		})
	}
	return web.CultivationModuleCard{
		Key:     "mount",
		Name:    "坐骑",
		Group:   "team",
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
				metrics = append(metrics, web.CultivationMetric{Label: "奇术加成条目", Value: fmt.Sprintf("%d 项", len(list)), Tone: "ok"})
				summaryParts = append(summaryParts, fmt.Sprintf("奇术 %d 项生效", len(list)))
				for idx, r := range list {
					if idx >= 10 {
						break
					}
					items = append(items, web.CultivationItem{
						Title: fmt.Sprintf("奇术 #%d", r.ResearchID),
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
		return notOpenCard("research_array", "奇术与法阵", "team", "奇术与法阵暂未开放")
	}
	return web.CultivationModuleCard{
		Key:     "research_array",
		Name:    "奇术与法阵",
		Group:   "team",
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
		return notOpenCard("tactics", "兵法", "team", "299/0 兵法面板未开放")
	}
	p, err := protocol.ParseTacticsInfoResponse(resp.Payload)
	if err != nil {
		return notOpenCard("tactics", "兵法", "team", "兵法解析失败")
	}
	return web.CultivationModuleCard{
		Key:     "tactics",
		Name:    "兵法",
		Group:   "team",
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
		return notOpenCard("gongfa", "功法", "team", "657/1 功法面板未开放")
	}
	p, err := protocol.ParseGongfaMainPanelResponse(resp.Payload)
	if err != nil {
		return notOpenCard("gongfa", "功法", "team", "功法数据解析失败")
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
			items = append(items, web.CultivationItem{
				Title: fmt.Sprintf("功法 #%d", g.ID),
				Badge: fmt.Sprintf("%d 阶 Lv.%d", g.Grade, g.Level),
				Tone:  "ok",
			})
		}
	}
	return web.CultivationModuleCard{
		Key:     "gongfa",
		Name:    "功法",
		Group:   "team",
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
				web.CultivationMetric{Label: "宝石最高阶", Value: fmt.Sprintf("%d 阶", ep.StoneMaxLevel), Tone: "ok"},
			)
			summaryParts = append(summaryParts, fmt.Sprintf("经脉 %d/%d 激活 · 最高 %d 阶宝石", activeMeridians, len(ep.Meridians), ep.StoneMaxLevel))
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
		return notOpenCard("eudemons", "山海幻兽与宝石", "team", "693/0 山海幻兽未开放")
	}
	return web.CultivationModuleCard{
		Key:     "eudemons",
		Name:    "山海幻兽与宝石",
		Group:   "team",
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
		return notOpenCard("soul_abyss", "灵结之渊", "team", "615/0 灵结之渊未开放（需 215 级成圣）")
	}
	p, err := protocol.ParseSoulAbyssPanelResponse(resp.Payload)
	if err != nil {
		return notOpenCard("soul_abyss", "灵结之渊", "team", "灵结之渊解析失败")
	}
	var items []web.CultivationItem
	for _, s := range p.Souls {
		var boundNames []string
		for _, r := range s.Roles {
			boundNames = append(boundNames, c.roleTypeName(r.RoleID))
		}
		detail := "未绑定伙伴"
		if len(boundNames) > 0 {
			detail = "绑定：" + strings.Join(boundNames, " ↔ ")
		}
		if s.SoulSkillID > 0 {
			detail += fmt.Sprintf(" · 技能 #%d", s.SoulSkillID)
		}
		items = append(items, web.CultivationItem{
			Title:  fmt.Sprintf("灵契 #%d", s.SoulType),
			Badge:  fmt.Sprintf("Lv.%d", s.SoulLevel),
			Detail: detail,
			Tone:   "accent",
		})
	}
	return web.CultivationModuleCard{
		Key:     "soul_abyss",
		Name:    "灵结之渊",
		Group:   "team",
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
