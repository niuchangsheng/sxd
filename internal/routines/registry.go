// Package routines 提供对齐原版辅助 30+ 自动化玩法的六大业务子域实现矩阵与统一注册工厂。
//
// @author Ateng
// @since 2026-10-08
package routines

import (
	"sxd-pie-ng/internal/config"
	"sxd-pie-ng/internal/dictionary"
	"sxd-pie-ng/internal/qa"
	"sxd-pie-ng/internal/routines/daily"
	"sxd-pie-ng/internal/routines/dungeon"
	"sxd-pie-ng/internal/routines/farming"
	"sxd-pie-ng/internal/routines/minigame"
	"sxd-pie-ng/internal/routines/pvp"
	"sxd-pie-ng/internal/routines/social"
	"sxd-pie-ng/internal/routines/system"
	"sxd-pie-ng/internal/routines/xianyi"
	"sxd-pie-ng/internal/scheduler"
)

// RoutineDefinition 暴露给控制台和配置中心的玩法元数据。
type RoutineDefinition struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Domain      string                 `json:"domain"`
	Category    string                 `json:"category,omitempty"`
	Cadence     string                 `json:"cadence,omitempty"`
	WindowHint  string                 `json:"window_hint,omitempty"`
	Schedule    scheduler.ScheduleType `json:"schedule"`
	Description string                 `json:"description"`
	DefaultOn   bool                   `json:"default_on"`
}

// GetAllDefinitions 返回系统支持的全部 30+ 自动化玩法的元数据清单。
func GetAllDefinitions() []RoutineDefinition {
	defs := []RoutineDefinition{
		// 1. Daily 领域 (5)
		{ID: "daily_sign_in", Name: "每日签到", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "阶段性 45 天签到活动与连签/累签奖励领取 (与周年签到互补)", DefaultOn: true},
		{ID: "daily_quest", Name: "每日日常小助手", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "自动完成小助手日常活跃度与常规跑环", DefaultOn: true},
		{ID: "mail_collect", Name: "邮件一键收取", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "自动一键领取系统邮箱附件 (Mod 345, 好友来信由独立任务领取)", DefaultOn: true},
		{ID: "online_gift", Name: "在线时长礼包", Domain: "daily", Schedule: scheduler.ScheduleLoop, Description: "按在线倒计时循环领取在线成长礼包 (Mod 0/30-31, 活动未开放自动冷却)", DefaultOn: true},
		{ID: "function_end_gift", Name: "功能终结礼包", Domain: "daily", Schedule: scheduler.ScheduleLoop, Description: "循环巡检吉星高照/喜从天降/灵脉/拜关公/聚灵等功能终结补偿礼包 (Mod 127, 0 元宝)", DefaultOn: true},
		{ID: "system_awards", Name: "系统活动奖励箱", Domain: "daily", Schedule: scheduler.ScheduleLoop, Description: "循环巡检系统/活动奖励列表 (Mod 2/6→2/29：帮派终结/封印妖魔/回忆之镜等) 并逐项领取 (0 元宝)", DefaultOn: true},
		{ID: "nimbus_gather", Name: "每日灵脉采集", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日 30 次木葫芦采集灵脉 (免费；面板无回包视为未开放/已终结，连续 3 次挂起 6 小时)", DefaultOn: true},
		{ID: "vip_welfare", Name: "VIP每日礼包", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "自动领取当前 VIP 等级及以下全部免费每日礼包 (不触碰付费档)", DefaultOn: true},
		{ID: "god_bless", Name: "跨服天神赐福", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "自动领用跨服天神赐福增益点数", DefaultOn: true},
		{ID: "partner_practice", Name: "幻境修炼", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "开始/结算幻境修炼免费收益 (不加速、不雇佣)", DefaultOn: true},
		{ID: "fairyland_dispatch", Name: "宠物仙域游历", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "免费派遣宠物游历并领取任务奖励 (不买礼包)", DefaultOn: true},
		{ID: "three_world", Name: "三界修炼", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "人界修炼自动重排五行总和最高 3 优先级、跨服进房与结算 (0 元宝，不使用加速)", DefaultOn: true},
		{ID: "expedition", Name: "仙界远征任务", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "派遣 5 条远征任务 (免费, 不消耗元宝)", DefaultOn: true},
		{ID: "courtyard_pet", Name: "宠物灵符召唤", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "循环 call(NORMAL) 消耗全部灵符召唤宠物 (不消耗元宝)", DefaultOn: true},
		{ID: "weekend_carnival", Name: "周末狂欢礼", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "周末开放期免费领取周末狂欢礼各档位奖励 (Mod 637, 不消耗元宝)", DefaultOn: true},
		{ID: "weekend_fruit_machine", Name: "周末水果机", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "周末开放期消耗全部免费次数抽取周末水果机 (Mod 242, 不消耗元宝)", DefaultOn: true},
		{ID: "weekend_practice", Name: "周末修炼自动挂机", Domain: "daily", Schedule: scheduler.ScheduleLoop, Description: "周末修炼 (Mod 409) 支持自选挂机伙伴优先级，自动免费开练与免费收经验 (硬编码 NORMAL 档、0 元宝、不解锁付费房)", DefaultOn: true},
		{ID: "shop", Name: "商店自动购买", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "遍历全部 12 座可访问商店 (道缘/VIP、限购商城、云游、琳琅阁、圣域竞技场、界渊、无尽龙域、山海、荣誉、仙盟功勋、群盟会、仙盟/圣盟商店)，按统一清单与独立货币组合自动购买 (永不消耗元宝)", DefaultOn: true},
		{ID: "shuiling_invitation", Name: "水灵邀约赠礼", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "水灵邀约 (Mod 676) 按配置顺序赠送指定非元宝道具提升水灵好感度（支持多道具顺延与保留线控制，达目标好感自动停手，永不消耗元宝）", DefaultOn: true},
		{ID: "festival_messenger", Name: "节日商店领礼", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "节日使者/节日商店 (Mod 266) 节日期间自动免费领取节日神秘大礼包与已达标惊喜礼包（永不购买元宝折扣商品）", DefaultOn: true},
		{ID: "new_year_coming_cracker", Name: "辞旧迎新·点燃爆竹", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "辞旧迎新 (Mod 726) 活动期间按每日活跃度领取燃红火把、自动点燃爆竹并领取积分奖励（优先补全已揭晓多格奖励，永不消耗元宝）", DefaultOn: true},
		{ID: "year_vote", Name: "年度票选·人气伙伴", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "年度票选 (Mod 725) 活动期间每日将免费人气伙伴票数（每日 2 票）自动投给指定伙伴（默认玲珑）并领取累计投票奖励（永不消耗元宝）", DefaultOn: true},
		{ID: "new_year_badges", Name: "新年徽章", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "新年徽章 (Mod 452) 活动期间按连线优先策略自动消耗徽章点亮 5×5 棋盘，领取横/竖/斜连线奖励及全点亮终极大奖（永不消耗元宝）", DefaultOn: true},
		{ID: "clear_clouds", Name: "拨云见日", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "拨云见日 (Mod 608) 活动期间自动选定本层探云大奖、每日免费领取 600 活跃度探云令礼包（3 令）、消耗探云令探索并在中大奖后自动进下一层，同步领取累计探索额外奖励（绝不购买元宝礼包）", DefaultOn: true},
		{ID: "tomb_artifacts", Name: "诸法器冢", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "诸法器冢 (Mod 801) 每日免费寻器或招灵（仅消耗每日免费次数，可配置寻器/招灵卡池，绝不消耗寻缘诀或元宝）", DefaultOn: true},
		{ID: "glaze_pavilion", Name: "琉璃宝阁", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "琉璃宝阁 (Mod 799) 每日自动领取活跃度/达标任务琉璃积分、当期免费礼包及累计积分奖励（严守 0 元宝红线，不消耗元宝也不自动兑换商店）", DefaultOn: true},
		{ID: "anniversary_sign_in", Name: "周年签到", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "周年签到/新年签到 (Mod 603) 支持抽屉可视化选定 4 档自选奖励与累签碎片并开启，开启后每日自动免费签到并领取累签奖励（永不元宝补签）", DefaultOn: true},
		{ID: "device_bind_reward", Name: "设备绑定奖励", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "手机绑定后领取首绑200元宝与月度50元宝 (不代绑定)", DefaultOn: true},
		{ID: "town_practice", Name: "城镇打坐练功", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "上线自动结算并领取离线城镇打坐练功经验", DefaultOn: true},
		{ID: "destiny_sword", Name: "飞剑", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "自动一键淬炼飞剑剑意 (不消耗元宝)", DefaultOn: true},
		{ID: "camp_salary", Name: "每日阵营俸禄", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日领取阵营铜钱俸禄 (Mod 0/20, 0 元宝)", DefaultOn: true},
		{ID: "seal_soul_stone", Name: "封灵每日灵石", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日领取封灵免费档灵石 (Mod 34/18, use_type=0, 不消耗元宝)", DefaultOn: true},
		{ID: "pc_client_gift", Name: "PC微端礼包", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日巡检并领取 PC 微端免费礼包 (Mod 0/55-56, 非微端环境自动退避)", DefaultOn: true},
		{ID: "saint_practice", Name: "圣域修炼替身", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "圣域开启时进入免费修炼房并领取累积经验 (不消耗元宝)", DefaultOn: true},
		{ID: "dragonball_offer", Name: "神龙普通上供", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日普通上供获取活跃度与龙珠经验 (仅消耗铜钱)", DefaultOn: true},
		{ID: "fate_hunt", Name: "免费猎命与命宫碎片", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日免费指定猎命师与铜钱兑换命宫碎片 (不消耗元宝)", DefaultOn: true},
		{ID: "children_daily", Name: "孩子学习与任务", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "孩子上学与已完成任务奖励领取 (消耗培养金，不消耗元宝)", DefaultOn: false},
		{ID: "children_practice", Name: "孩子修行炼体", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "本人青年期孩子每日炼体 5 次 (消耗培养金，严禁元宝炼魂)", DefaultOn: true},
		{ID: "rebirth_land", Name: "轮回净地挂机奖励", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "免费一键领取轮回净地挂机奖励 (不消耗元宝)", DefaultOn: true},
		{ID: "era_rebirth_attr_gift", Name: "轮回净地·时间道具", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "使用纪元轮回净地时间道具加速修真境界属性 (851/4→851/5, 道具不足跳过)", DefaultOn: true},
		{ID: "era_rebirth_level_up", Name: "轮回净地·观自在突破升级", Domain: "daily", Schedule: scheduler.ScheduleLoop, Description: "轮回净地观自在自动连续升级与突破（消耗劫尘/道种/血髓，Mod 851/3，不消耗元宝）", DefaultOn: true},
		{ID: "xiuzhen_realm_award", Name: "修真境界一键礼包", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "领取修真境界主面板礼包 (552/1→552/5, 已领取等次日重置)", DefaultOn: true},
		{ID: "cross_keepalive", Name: "跨服辅助常驻保活", Domain: "system", Schedule: scheduler.ScheduleLoop, Description: "常驻登录态仙界跨服辅助连接 (94/0+6/12，不进跨服城镇)，避免主服会话被 5 分钟回收扫描踢掉", DefaultOn: true},
		{ID: "levitate_perfusion", Name: "飞升伙伴灌注经验", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "飞升页面伙伴灌注经验 (357/1, 已灌注完即停止)", DefaultOn: true},
		{ID: "activity_report", Name: "每日活跃度汇总", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "只读汇总每日/周常活跃度并输出 1200 达标缺口", DefaultOn: true},
		{ID: "tactics_water", Name: "兵法圣水购买", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "铜钱购买湛蓝圣水完成兵法活跃度 (不消耗元宝)", DefaultOn: true},
		{ID: "partner_link_box", Name: "缘魂宝箱购买", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "道缘/铜钱购买缘魂宝箱完成活跃度 (不消耗元宝)", DefaultOn: true},
		{ID: "xiudan", Name: "服用修为丹", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "通天道场服用背包内修为丹完成活跃度 (不购买、不消耗元宝)", DefaultOn: true},
		{ID: "sky_palace_break", Name: "通天道场突破", Domain: "daily", Schedule: scheduler.ScheduleLoop, Description: "通天道场修为满自动突破境界，失败按服务端冷却自动重试，不自动渡劫、不消耗元宝 (Mod 646)", DefaultOn: true},
		{ID: "magic_arms_bless", Name: "神兵祝福", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "神兵祝福 (Mod 131/12→13) 自动领取已达标神兵的免费档祝福礼包 (严禁触碰元宝折扣档)", DefaultOn: true},
		{ID: "natural_treasure", Name: "先天至宝", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "先天至宝 (Mod 585/3→4) 自动领取已达标的灵根积分免费阶段奖励 (0 元宝)", DefaultOn: true},
		{ID: "gongfa_territory", Name: "功法领地", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "功法领地 (Mod 657) 每日自动领取里程碑免费奖励并给好友免费点赞 (最多 5 次，0 元宝)", DefaultOn: true},
		{ID: "secret_scroll", Name: "天书密卷", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "天书密卷 (Mod 596) 每日自动领取已达标等级的免费奖励 (0 元宝)", DefaultOn: true},
		{ID: "partner_hire_award", Name: "伙伴雇佣收益", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "伙伴雇佣 (Mod 329) 每日自动领取伙伴被雇佣产生的免费收益 (0 元宝)", DefaultOn: true},
		{ID: "alchemy_stove", Name: "炼丹炉收丹", Domain: "farming", Schedule: scheduler.ScheduleCron, Description: "炼丹炉 (Mod 647) 自动巡检并收取已炼成的丹药 (绝不消耗元宝加速)", DefaultOn: true},
		{ID: "human_world_boss_gift", Name: "人间界Boss礼包", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "人间界 Boss 礼包 (Mod 530) 每日自动领取全部免费 Boss 礼包 (0 元宝)", DefaultOn: true},
		{ID: "common_achievement", Name: "通用成就领奖", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "通用成就 (Mod 649) 每日巡检 5 组通用成就并一键领取已达标免费奖励 (0 元宝)", DefaultOn: true},
		{ID: "memory_zone", Name: "回忆之境", Domain: "daily", Schedule: scheduler.ScheduleCron, Description: "每日免费回忆一次，优先魔神专区选择第一个未拥有伙伴 (Module 526, 不消耗元宝)", DefaultOn: true},

		// 2. Farming 领域 (6)
		{ID: "herb_garden", Name: "药园种植巡检", Domain: "farming", Schedule: scheduler.ScheduleLoop, Description: "全自动药园播种、施肥、除草与成熟采摘", DefaultOn: true},
		{ID: "pilgrimage", Name: "西天取经护送", Domain: "farming", Schedule: scheduler.ScheduleLoop, Description: "自动刷新使者启程护送，并打劫取经路上其他玩家队伍", DefaultOn: true},
		{ID: "crystal_mine", Name: "仙界矿山开采", Domain: "farming", Schedule: scheduler.ScheduleLoop, Description: "全自动仙界矿石开采与防抢夺守护", DefaultOn: true},
		{ID: "spirit_pool", Name: "粗铁淬炼池", Domain: "farming", Schedule: scheduler.ScheduleLoop, Description: "粗铁淬炼池自动一键淬炼与收益收取 (不消耗元宝)", DefaultOn: true},
		{ID: "refine_pot", Name: "灵霄宝殿炼宝炉", Domain: "farming", Schedule: scheduler.ScheduleCron, Description: "按材料数量 >=500 选择最大数量炼制 (不消耗元宝)", DefaultOn: true},
		{ID: "gourd_realm", Name: "仙葫芦收益领取", Domain: "farming", Schedule: scheduler.ScheduleLoop, Description: "仙葫芦活动 (Mod 220) 开放期内逐日领取累积铜钱与经验收益 (不消耗元宝)", DefaultOn: true},
		{ID: "partner_expedition", Name: "伙伴出征挂机", Domain: "farming", Schedule: scheduler.ScheduleLoop, Description: "伙伴出征 (Mod 462) 自动领取到期出征奖、累计积分宝箱，并自动派遣闲置伙伴挂机产出鸿蒙紫气/黄玉牌/境界点/星魂/兽魂碎片 (0 元宝)", DefaultOn: true},

		// 3. Social 领域 (5)
		{ID: "guild_activities", Name: "宗门福利与膜拜", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "经仙盟城镇会话领取宗门福利礼包 (Mod 591) 并执行宗门每日膜拜 (Mod 572, 0 元宝)", DefaultOn: true},
		{ID: "friendship", Name: "好友来信领取", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "自动已读并领取已解锁的好友来信附件奖励 (Mod 684, 不消耗元宝)", DefaultOn: true},
		{ID: "fame_blessing", Name: "拜关公上香", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "每日免费白檀香拜关公获取祝福与声望 (Mod 41, 不消耗元宝)", DefaultOn: true},
		{ID: "void_worship", Name: "仙界虚空膜拜", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "大神榜每日免费膜拜 (不消耗元宝)", DefaultOn: true},
		{ID: "sa_world_tower", Name: "全网幻魔塔", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "开放时按塔编号免费挑战 (不买次数)", DefaultOn: true},
		{ID: "devil_expedition", Name: "魔界远征", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "周五至周日单人远征：双生/魔神/隐仙，材料达上限不触发", DefaultOn: true},
		{ID: "tower_room", Name: "全网伏魔塔", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "查开放状态与面板→自动配助战→逐层挑战(1~10层)→主动退队至每日奖励/宝箱满额 (不调用元宝动作)", DefaultOn: true},
		{ID: "sa_union_worship", Name: "圣盟膜拜", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "圣盟膜拜面板铜钱/免费档 (不使用元宝档)", DefaultOn: true},
		{ID: "sa_union_tower", Name: "圣盟幻魔塔", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "每周免费挑战圣盟幻魔塔普通层/神秘层 10 次 (不买次数、不消耗元宝)", DefaultOn: true},
		{ID: "wangu_shenxu", Name: "万古神墟膜拜", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "膜拜万古神墟大神像 (对膜拜者免费, 不消耗元宝)；被膜拜累计铜钱可领取", DefaultOn: true},
		{ID: "jieyuan_box", Name: "结缘宝箱开启", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "批量开启结缘宝箱 (除了传说，其他都开)", DefaultOn: true},
		{ID: "faction_blessing", Name: "帮派祭神", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "每日帮派上香祭神，获取祝福、声望与神像灵气", DefaultOn: true},
		{ID: "faction_lucky_wheel", Name: "帮派转盘", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "消耗青龙令自动转动帮派转盘直至次数耗尽", DefaultOn: true},
		{ID: "collection_booklets", Name: "神仙收藏册", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "领取声望档位奖励并拜访好友获得声望 (不消耗元宝)", DefaultOn: true},
		{ID: "npc_friendship", Name: "NPC结交", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "结交 NPC、领取任务奖励并赠送铜钱伴手礼 (不消耗元宝)", DefaultOn: true},
		{ID: "marry_home", Name: "家园奖励", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "领取跨服家园家具批量效果与自家小蛋糕家园奖励 (Mod 210, 免费, 非活动时间自动跳过)", DefaultOn: true},
		{ID: "sect_monster", Name: "宗门灵兽喂养", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "经仙盟城镇会话免费喂养宗门灵兽 (type=0, 不消耗元宝)", DefaultOn: true},
		{ID: "sect_bless_land", Name: "宗门福地免费领奖", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "经仙盟城镇会话查询宗门福地 (Mod 870) 并自动领取已达标神树免费等级奖励 (0 元宝)", DefaultOn: true},
		{ID: "server_chat_room", Name: "全网聊天室发言", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "每天在独立聊天服发一次免费表情 (不消耗元宝)", DefaultOn: true},

		// 4. Dungeon 领域
		{ID: "dungeon", Name: "主支线与精英副本推图", Domain: "dungeon", Schedule: scheduler.ScheduleLoop, Description: "主线 > 支线 > 精英任务闭环首通推图 (优先级高于通天塔与精英扫荡)", DefaultOn: true},
		{ID: "dungeon_sweep", Name: "精英副本扫荡", Domain: "dungeon", Schedule: scheduler.ScheduleLoop, Description: "消耗剩余自然体力扫荡精英副本并自动出售装备制作卷 (优先级低于推图与通天塔)", DefaultOn: true},
		{ID: "bag_cleanup", Name: "背包清理（仅装备制作卷）", Domain: "dungeon", Schedule: scheduler.ScheduleLoop, Description: "背包空格不足时出售装备制作卷腾格位（不卖其它物品、不耗元宝）", DefaultOn: true},
		{ID: "six_realms", Name: "六道轮回挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "六道轮回塔爬塔与灵件自动熔炼分解", DefaultOn: true},
		{ID: "demon_tower", Name: "伏魔锁妖塔挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "锁妖塔日常挑战与怪物试炼通关", DefaultOn: true},
		{ID: "era_demon_tower", Name: "纪元锁妖塔挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "纪元锁妖塔自动首通爬塔挑战 (只推未通关新层，不买挑战券不耗元宝)", DefaultOn: true},
		{ID: "fushi_pve", Name: "符灵秘境挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "符灵秘境主线与支线自动逐波通关挑战 (Module 324，零体力零元宝)", DefaultOn: true},
		{ID: "training_room", Name: "仙界练功房", Domain: "dungeon", Schedule: scheduler.ScheduleLoop, Description: "仙界练功房普通/高级场挂机收益维护", DefaultOn: true},
		{ID: "zodiac_challenge", Name: "生肖挑战与金油", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "十二生肖关卡挑战与金油炼化突破", DefaultOn: true},
		{ID: "qimen_dunjia", Name: "奇门遁甲", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "奇门遁甲一/二试炼挑战与普通修炼突破 (Mod 251/392, 不消耗元宝)", DefaultOn: true},
		{ID: "link_fate_pve", Name: "缘劫之谷", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "缘劫之谷 5 重 25 关试炼自动首通与补星挑战 (Mod 233, 不消耗元宝)", DefaultOn: true},
		{ID: "forbidden_area", Name: "禁地之争", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "禁地之争普通 50 关与隐藏 10 关自动逐关挑战 (Mod 198, 不消耗元宝)", DefaultOn: true},
		{ID: "unlimit_challenge", Name: "极限挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "极限挑战每日激活属性加成、连续挑战与宝箱领取 (Mod 169, 不消耗元宝)", DefaultOn: true},
		{ID: "circle_war", Name: "轮回战场", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "轮回战场一/二 12 阶逐关挑战推进 (Mod 108, 不消耗元宝)", DefaultOn: true},
		{ID: "immortal_fantasy_pve", Name: "神仙幻境", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "神仙幻境 6 章 59 步自动推进（剧情/对话/拾取/开箱/猜拳/骰子/战斗，Mod 102, 不消耗元宝）", DefaultOn: true},
		{ID: "xian_yi_dao_zheng", Name: "仙弈道争（自走棋）", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "仙弈道争全闭环自走棋：秘籍自动加点、全外围领奖、经济利息/阵容/装备/站位 AI 决策、冲境与周积分 10000 速满 (Mod 892/893, 0 元宝)", DefaultOn: true},
		{ID: "beelzebub_trials", Name: "魔王试炼", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "自动创建队伍、招募助战镜像、挑战每日魔王试炼并领取道行奖励", DefaultOn: true},
		{ID: "tong_tian_tower", Name: "通天塔", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "自动逐层挑战通天塔并按需突破重天 (不消耗元宝)", DefaultOn: true},
		{ID: "sa_dragon_area", Name: "圣域无尽龙域", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "圣域龙域战场免费一键扫荡与逐层挑战 (Module 362, 不消耗元宝)", DefaultOn: true},
		{ID: "dragon_challenge", Name: "龙阵挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "龙阵挑战副本 (Mod 389) 每周 5 次免费挑战机会（单副本每周最多 3 次），自动对已达成扫荡条件的最高阶关卡一键扫荡 (严禁元宝买次数)", DefaultOn: true},
		{ID: "uproar_heaven", Name: "大闹天宫推关领奖", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "大闹天宫 (Mod 78) 自动免费推进未通关宫殿并领取已通关宫殿奖励 (0 元宝)", DefaultOn: true},
		{ID: "nine_regions", Name: "九空无界挑战", Domain: "dungeon", Schedule: scheduler.ScheduleCron, Description: "自动创建队伍/选择助战并挑战九空无界关卡 (不消耗元宝)", DefaultOn: true},

		// 5. PVP 领域 (6)
		{ID: "arena", Name: "本服竞技场", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "本服竞技场自动寻找适宜对手挑战与排名领奖", DefaultOn: true},
		{ID: "celestial_arena", Name: "仙界竞技场", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "仙界竞技场积分赛自动挑战与最弱对手筛选", DefaultOn: true},
		{ID: "holy_arena", Name: "圣域擂台赛", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "圣域擂台赛抢占擂台席位与最弱对手 (Module 298, 不消耗元宝)", DefaultOn: true},
		{ID: "sa_super_sport", Name: "圣域竞技场", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "圣域竞技场每日挑战 (Module 384, 最多 10 次, 不消耗元宝)", DefaultOn: true},
		{ID: "gods_and_demons", Name: "神魔大战阵营", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "神魔大战阵营对抗定时参战", DefaultOn: true},
		{ID: "caravan_hijack", Name: "阵营劫镖拦截", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "阵营商队巡查截击与声望抢夺", DefaultOn: true},
		{ID: "world_boss", Name: "世界Boss争夺", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "擎天木/赤炎兽Boss定时准点参战与伤害鼓舞", DefaultOn: true},
		{ID: "cross_server_ladder", Name: "跨服天梯排位", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "跨服天梯自动匹配竞技与段位宝箱领用", DefaultOn: true},
		{ID: "abyss_clash", Name: "界渊之战", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "界渊之战三个Boss共5次挑战 (Module 818, 不消耗元宝)", DefaultOn: true},
		{ID: "world_faction_war", Name: "天下第一帮派战", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "主服天下第一帮派战 (Mod 49) 报名期免费报名并领取保底奖励 (0 元宝)", DefaultOn: true},
		{ID: "st_union_war", Name: "仙盟战报名", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "仙界跨服仙盟战 (Mod 181) 报名期自动免费报名 (0 元宝)", DefaultOn: true},
		{ID: "sa_union_war", Name: "圣盟战自动报名", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "圣域跨服圣盟战 (Mod 423) 自动开启自动报名并在报名期免费报名 (0 元宝)", DefaultOn: true},
		{ID: "cross_server_war", Name: "跨服仙界战报名", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "仙界跨服仙界战 (Mod 507) 报名期自动免费报名 (0 元宝)", DefaultOn: true},
		{ID: "shanhai_relic", Name: "山海遗迹每日领奖", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "仙界跨服山海遗迹 (Mod 467) 活动开放期自动领取每日免费宝库奖励 (0 元宝)", DefaultOn: true},
		{ID: "immortal_league", Name: "神仙联赛", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "神仙联赛 (Mod 716) 自动领取每日俸禄奖励并在报名期免费报名 (0 元宝)", DefaultOn: true},
		{ID: "era_league", Name: "纪元联赛", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "纪元联赛 (Mod 888) 自动领取每日俸禄奖励并在报名期免费报名 (0 元宝)", DefaultOn: true},
		{ID: "era_super_sport", Name: "戮仙易位台", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "戮仙易位台 (Mod 876)：每周四10:00~周五22:00智能选对手打完每轮10次免费挑战与2次免费刷新，展示期自动给前3名免费点赞领纪元币 (严禁购买次数、0 元宝)", DefaultOn: true},
		{ID: "sa_trials_claims", Name: "圣域秘境探宝领奖", Domain: "pvp", Schedule: scheduler.ScheduleCron, Description: "圣域秘境探宝 (Mod 511) 自动免费开启已解锁宝箱并领取阶段奖 (严禁元宝重置)", DefaultOn: true},
		{ID: "season_emperor_field", Name: "纪元仙帝秘境挂机", Domain: "pvp", Schedule: scheduler.ScheduleLoop, Description: "纪元仙帝秘境 (Mod 824) 自动收取挂机收益、申请最高级开放秘境修炼与榜首免费赐福 (0 元宝)", DefaultOn: true},

		// 6. Minigame 领域 (7)
		{ID: "lucky_star", Name: "吉星高照", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "个人吉星高照摇骰子、免费逆天改运与奖励领取", DefaultOn: true},
		{ID: "faction_lucky_star", Name: "帮派吉星高照", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "帮派吉星高照扔骰子与高分奖励获取", DefaultOn: true},
		{ID: "travel_event", Name: "仙旅奇缘事件抉择", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "自动拉取仙旅奇缘事件并依据题库收益权重选择最优分支", DefaultOn: true},
		{ID: "imperial_exam", Name: "金榜题名会试", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "金榜题名乡试会试殿试自动化智能答题", DefaultOn: true},
		{ID: "partner_guess", Name: "伙伴猜猜看", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "季节狂欢节·伙伴特征自动比对竞猜 (限时活动)", DefaultOn: true},
		{ID: "fishing", Name: "自动钓鱼命格", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "自动水域钓鱼与猎命命格吞噬融合", DefaultOn: true},
		{ID: "scratch_card", Name: "幸运刮刮卡", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "日常免费刮刮卡福利抽取", DefaultOn: true},
		{ID: "ask_fairy", Name: "每日问灵", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "每日免费问灵一次，随机奖励优先选元宝，不消耗元宝", DefaultOn: true},
		{ID: "golden_touch_stone", Name: "点金石", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "点化金石获取经验/幸运值 (不消耗元宝)", DefaultOn: true},
		{ID: "forbidden_book", Name: "禁地之书", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "自动探索禁地之书，免费次数用尽后仅用铜钱兑换", DefaultOn: true},
		{ID: "ice_cave", Name: "冰窟探宝", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "冰窟探宝 (Mod 393) 自动消耗免费活跃度铁锤，通过 0-1 BFS 寻路绕开铁块破冰通关，并自动用金币兑换冰窟探宝礼包（绝不购买元宝铁锤）", DefaultOn: true},
		{ID: "lingdao_practice", Name: "悟法领域战令领奖", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "悟法领域战斗通行证 (Mod 711) 一键领取免费战令奖励 (原灵道初解)", DefaultOn: true},
		{ID: "huanshou_invade", Name: "山海幻兽入侵", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "山海幻兽入侵副本推图与极速扫荡", DefaultOn: true},
		{ID: "wufa_field", Name: "悟法领域感悟", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "悟法领域属性加成与秘籍感悟抽卡", DefaultOn: true},
		{ID: "master_practice", Name: "宗师修行试炼", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "宗师修行心法挑战与境界突破", DefaultOn: true},
		{ID: "treasure_house", Name: "天帝宝库自选", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "天帝宝库自选大奖与钥匙抽奖开启", DefaultOn: true},
		{ID: "find_immortal", Name: "喜从天降画龙鱼", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "喜从天降免费龙鱼令召唤与奖励领取 (不消耗元宝)", DefaultOn: true},
		{ID: "five_blessings", Name: "五福临门", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "五福临门每日免费祈福与奖励领取 (不消耗元宝)", DefaultOn: true},
		{ID: "find_beast", Name: "寻找异兽", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "每日使用免费次数寻找异兽并领取奖励 (不消耗元宝)", DefaultOn: true},
		{ID: "duobao_mountain", Name: "神秘宝藏挖掘", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "每日使用免费次数挖掘神秘宝藏 (Module 740, 不消耗元宝)", DefaultOn: true},
		{ID: "phantom_gem_lottery", Name: "多宝山普通寻宝", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "山海幻兽·多宝山普通寻宝，支持沧溟/玄晖/翠青/灵玉(默认灵玉)，仅消耗道源", DefaultOn: true},
		{ID: "phantom_gem_merge", Name: "幻兽宝石安全自动合成", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "仅合并背包中未镶嵌的同类低阶幻兽宝石，严格封顶 5 阶 (100% 必成功、0 铜钱、0 元宝、绝不碰已镶嵌宝石)", DefaultOn: true},
		{ID: "st_ruins", Name: "仙界废墟探索与合成", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "仙界跨服仙界废墟 (Mod 189) 每日免费探索找碎片、合成玉盘并上交领奖 (纯 0 元宝)", DefaultOn: true},
		{ID: "eudemons", Name: "幻兽经脉", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "自动激活幻兽经脉并维护幻兽面板 (不消耗元宝)", DefaultOn: true},
		{ID: "partner_link", Name: "灵结", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "自动激活灵结 (仅消耗伙伴灵契，不消耗元宝)", DefaultOn: true},
		{ID: "star_picture", Name: "法力星图占星", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "每日消耗免费次数占星 (free 用尽即停止，不消耗元宝)", DefaultOn: true},
		{ID: "era_yanjie", Name: "纪元湮劫战斗", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "纪元湮劫每日推进一关战斗 (免费, 不加体力/元宝)", DefaultOn: true},
		{ID: "bailian", Name: "百炼乾坤一/二", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "百炼乾坤一 (272) 与二 (320)：可扫荡时一键扫荡，不可扫荡或未满百层时逐层挑战推进 (不消耗元宝)", DefaultOn: true},
		{ID: "era_creation", Name: "纪元造化秘境", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "先探索再挑战事件并领取战斗奖励 (不消耗元宝)", DefaultOn: true},
		{ID: "endless_expedition", Name: "无尽洞天", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "按当前层挑战，层数推进后继续；不买通行证/奖励", DefaultOn: true},
		{ID: "zhufa_expedition", Name: "诸法洞天挑战", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "诸法洞天/远征洞天 (Mod 797 Actions 1-14) 支持优先斩杀或正常挑战闯关，并自动领取关卡宝箱与进度首通奖励（0 元宝）", DefaultOn: true},
		{ID: "era_lunhui_album", Name: "轮回图录奖励", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "纪元秘藏轮回图录 5 个页签的未领取任务奖励", DefaultOn: true},
		{ID: "st_union_incense", Name: "仙盟上香", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "跨服仙盟神像白檀香上香 (Mod 179, 仅铜钱档, 0 元宝)", DefaultOn: true},
		{ID: "st_union_god", Name: "仙盟魔神挑战", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "跨服仙盟魔神免费挑战 (Mod 337, 不消耗元宝买券)", DefaultOn: true},
		{ID: "land_contract", Name: "灵契之地挑战", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "每日 5 次挑战，不购买次数", DefaultOn: true},
		{ID: "wuliang_jiehai", Name: "无量劫海（归墟）", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "按 now_level 逐关挑战归墟 1/2/3/极境，不消耗元宝", DefaultOn: true},
		{ID: "endless_box", Name: "无尽宝箱（宝箱狂欢周）", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "仅在宝箱狂欢周开启，开箱并领取奖励；不买箱子", DefaultOn: true},
		{ID: "fortune_box", Name: "奇缘宝藏", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "开放时免费开启宝箱 (不买每日礼包)", DefaultOn: true},
		{ID: "faxiang_trial", Name: "法相试炼(造物佛手/守护魔兽)", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "造物佛手领奖+道缘炼化、守护魔兽免费挑战 (不消耗元宝/不买次数)", DefaultOn: true},
		{ID: "wuxing_tiangong", Name: "五行天宫", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "一键挑战五行天宫，失败关卡按特殊阵容单独重试 (不消耗元宝)", DefaultOn: true},
		{ID: "cultivation_card", Name: "神仙卡牌收藏集", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "觅寻仙踪任务、铜钱卡包商城与叩寻仙踪开包 (不消耗元宝)", DefaultOn: true},
		{ID: "era_treasure", Name: "纪元秘藏", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "一键领取纪元秘藏免费档奖励 (Mod 848, 轮回图录由独立任务领取, 不消耗元宝)", DefaultOn: true},
		{ID: "mystic_hunt", Name: "仙幽猎境", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "每日进入仙幽猎境并按未拥有>高星、优先消耗锻魂宝葫自动捕获魂灵，严格零浪费精确匹配且暂离不退场 (Module 762, 0 元宝)", DefaultOn: true},
		{ID: "my_soul_book", Name: "仙幽魂灵图鉴领奖", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "仙幽魂灵图鉴 (Mod 790) 自动领取首次捕获魂灵奖励与阶段累计收集奖励，与仙幽猎境闭环联动 (0 元宝)", DefaultOn: true},
		{ID: "st_pet_all_star", Name: "宠物全明星PVE悬赏", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "仙界跨服宠物全明星 PVE (Mod 289) 自动领取已完成悬赏奖并派最高品质空闲宠物做悬赏 (0 元宝)", DefaultOn: true},
		{ID: "soul_hunt", Name: "灵域猎妖", Domain: "social", Schedule: scheduler.ScheduleCron, Description: "灵域猎场免费挑战、领取挑战奖励、化身赋能批量升级属性点与领取灵域福赠奖励", DefaultOn: true},
		{ID: "get_peach", Name: "摘仙桃", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "摘取已召唤仙桃并用免费/铜钱次数召唤 (不消耗元宝)", DefaultOn: true},
		{ID: "pet_animal", Name: "叶公好龙普通培养", Domain: "minigame", Schedule: scheduler.ScheduleCron, Description: "每日叶公好龙铜钱普通培养 + 满经验自动进化升阶 (不使用元宝培养)", DefaultOn: true},
	}
	for i := range defs {
		tax := LookupTaxonomy(defs[i].ID, defs[i].Domain)
		defs[i].Category = tax.Category
		defs[i].Cadence = tax.Cadence
		defs[i].WindowHint = tax.WindowHint
	}
	return defs
}

// RegistryFactory 构建并注册所有玩法的统一工厂。
type RegistryFactory struct {
	qaEngine             qa.Engine
	dictRepo             dictionary.Repository
	dungeonCfg           dungeon.SweepConfig
	sixRealmsCfg         dungeon.SixRealmsConfig
	beelzebubCfg         dungeon.BeelzebubTrialsConfig
	trainingCfg          dungeon.TrainingRoomConfig
	jieyuanCfg           social.JieYuanBoxConfig
	blessingCfg          social.FactionBlessingConfig
	factionWheelCfg      social.FactionLuckyWheelConfig
	chatRoomCfg          social.ServerChatRoomConfig
	treasureCfg          minigame.TreasureHouseConfig
	luckyCfg             minigame.LuckyStarConfig
	masterPracticeCfg    minigame.MasterPracticeConfig
	phantomGemLotteryCfg minigame.PhantomGemLotteryConfig
	pilgrimageCfg        farming.PilgrimageConfig
	spiritPoolCfg        farming.SpiritPoolConfig
	onlineGiftCfg        daily.OnlineGiftConfig
	shopCfg              daily.ShopConfig
	shuilingCfg          daily.ShuilingInvitationConfig
	anniversarySignInCfg daily.AnniversarySignInConfig
	threeWorldCfg        config.ThreeWorldConfig
	weekendPracticeCfg   config.WeekendPracticeConfig
	tombArtifactsCfg     daily.TombArtifactsConfig
	zhufaExpeditionCfg   social.ZhufaExpeditionConfig
	yearVoteCfg          daily.YearVoteConfig
	clearCloudsCfg       daily.ClearCloudsConfig
	eraSuperSportCfg     pvp.EraSuperSportConfig
	xianYiCfg            config.XianYiDaoZhengConfig
	coinOnly             bool
}

// NewRegistryFactory 创建注册工厂实例。
func NewRegistryFactory(qaEngine qa.Engine, dictRepo dictionary.Repository) *RegistryFactory {
	cfg := dungeon.DefaultSweepConfig()
	cfg.PreferPracticeQuickly = true
	return &RegistryFactory{
		qaEngine:             qaEngine,
		dictRepo:             dictRepo,
		dungeonCfg:           cfg,
		sixRealmsCfg:         dungeon.DefaultSixRealmsConfig(),
		beelzebubCfg:         dungeon.DefaultBeelzebubTrialsConfig(),
		trainingCfg:          dungeon.DefaultTrainingRoomConfig(),
		jieyuanCfg:           social.DefaultJieYuanBoxConfig(),
		blessingCfg:          social.DefaultFactionBlessingConfig(),
		factionWheelCfg:      social.DefaultFactionLuckyWheelConfig(),
		chatRoomCfg:          social.DefaultServerChatRoomConfig(),
		treasureCfg:          minigame.DefaultTreasureHouseConfig(),
		luckyCfg:             minigame.DefaultLuckyStarConfig(),
		masterPracticeCfg:    minigame.DefaultMasterPracticeConfig(),
		phantomGemLotteryCfg: minigame.DefaultPhantomGemLotteryConfig(),
		pilgrimageCfg:        farming.DefaultPilgrimageConfig(),
		spiritPoolCfg:        farming.DefaultSpiritPoolConfig(),
		onlineGiftCfg:        daily.DefaultOnlineGiftConfig(),
		shopCfg: func() daily.ShopConfig {
			c := daily.DefaultShopConfig()
			c.DictRepo = dictRepo
			return c
		}(),
		shuilingCfg: func() daily.ShuilingInvitationConfig {
			c := daily.DefaultShuilingInvitationConfig()
			c.DictRepo = dictRepo
			return c
		}(),
	}
}

// SetDungeonConfig 设置副本自动化策略配置。
func (f *RegistryFactory) SetDungeonConfig(cfg dungeon.SweepConfig) {
	f.dungeonCfg = cfg
}

// SetSixRealmsConfig 设置六道轮回自动化策略配置。
func (f *RegistryFactory) SetSixRealmsConfig(cfg dungeon.SixRealmsConfig) {
	f.sixRealmsCfg = cfg
}

// SetBeelzebubTrialsConfig 设置魔王试炼策略配置。
func (f *RegistryFactory) SetBeelzebubTrialsConfig(cfg dungeon.BeelzebubTrialsConfig) {
	f.beelzebubCfg = cfg
}

// SetTrainingRoomConfig 设置仙界练功房挂机收益维护策略配置。
func (f *RegistryFactory) SetTrainingRoomConfig(cfg dungeon.TrainingRoomConfig) {
	f.trainingCfg = cfg
}

// SetJieYuanBoxConfig 设置结缘宝箱策略配置。
func (f *RegistryFactory) SetJieYuanBoxConfig(cfg social.JieYuanBoxConfig) {
	f.jieyuanCfg = cfg
}

// SetFactionBlessingConfig 设置帮派祭神上香策略配置。
func (f *RegistryFactory) SetFactionBlessingConfig(cfg social.FactionBlessingConfig) {
	f.blessingCfg = cfg
}

// SetFactionLuckyWheelConfig 设置帮派转盘策略配置。
func (f *RegistryFactory) SetFactionLuckyWheelConfig(cfg social.FactionLuckyWheelConfig) {
	f.factionWheelCfg = cfg
}

// SetServerChatRoomConfig 设置全网聊天室发言配置。
func (f *RegistryFactory) SetServerChatRoomConfig(cfg social.ServerChatRoomConfig) {
	f.chatRoomCfg = cfg
}

// SetTreasureHouseConfig 设置天帝宝库自选大奖与抽奖策略配置。
func (f *RegistryFactory) SetTreasureHouseConfig(cfg minigame.TreasureHouseConfig) {
	if cfg.DictRepo == nil {
		cfg.DictRepo = f.dictRepo
	}
	f.treasureCfg = cfg
}

// SetLuckyStarConfig 设置个人吉星高照自动化策略配置。
func (f *RegistryFactory) SetLuckyStarConfig(cfg minigame.LuckyStarConfig) {
	f.luckyCfg = cfg
}

// SetMasterPracticeConfig 设置宗师修行方向顺序与阵容整理策略。
func (f *RegistryFactory) SetMasterPracticeConfig(cfg minigame.MasterPracticeConfig) {
	if cfg.DictRepo == nil {
		cfg.DictRepo = f.dictRepo
	}
	f.masterPracticeCfg = cfg
}

// SetPhantomGemLotteryConfig 设置山海幻兽·多宝山普通寻宝目标宝山配置。
func (f *RegistryFactory) SetPhantomGemLotteryConfig(cfg minigame.PhantomGemLotteryConfig) {
	f.phantomGemLotteryCfg = cfg
}

// SetOnlineGiftConfig 设置在线礼包与功能终结礼包策略配置。
func (f *RegistryFactory) SetOnlineGiftConfig(cfg daily.OnlineGiftConfig) {
	f.onlineGiftCfg = cfg
}

// SetShuilingInvitationConfig 设置水灵邀约赠礼策略配置。
func (f *RegistryFactory) SetShuilingInvitationConfig(cfg daily.ShuilingInvitationConfig) {
	if cfg.DictRepo == nil {
		cfg.DictRepo = f.dictRepo
	}
	f.shuilingCfg = cfg
}

// SetAnniversarySignInConfig 设置周年签到策略配置。
func (f *RegistryFactory) SetAnniversarySignInConfig(cfg daily.AnniversarySignInConfig) {
	if cfg.DictRepo == nil {
		cfg.DictRepo = f.dictRepo
	}
	f.anniversarySignInCfg = cfg
}

// SetThreeWorldConfig 设置三界修炼自动修炼 3 优先级策略配置。
func (f *RegistryFactory) SetThreeWorldConfig(cfg config.ThreeWorldConfig) {
	f.threeWorldCfg = cfg
}

// SetWeekendPracticeConfig 设置周末修炼自选伙伴配置。
func (f *RegistryFactory) SetWeekendPracticeConfig(cfg config.WeekendPracticeConfig) {
	f.weekendPracticeCfg = cfg
}

// SetTombArtifactsConfig 设置诸法器冢每日免费寻器/招灵策略配置 (Mod 801)。
func (f *RegistryFactory) SetTombArtifactsConfig(cfg daily.TombArtifactsConfig) {
	f.tombArtifactsCfg = cfg
}

// SetYearVoteConfig 设置年度票选·人气伙伴投票目标配置 (Mod 725)。
func (f *RegistryFactory) SetYearVoteConfig(cfg daily.YearVoteConfig) {
	if cfg.DictRepo == nil {
		cfg.DictRepo = f.dictRepo
	}
	f.yearVoteCfg = cfg
}

// SetClearCloudsConfig 设置拨云见日探云大奖自选优先级配置 (Mod 608)。
func (f *RegistryFactory) SetClearCloudsConfig(cfg daily.ClearCloudsConfig) {
	f.clearCloudsCfg = cfg
}

// SetEraSuperSportConfig 设置戮仙易位台挑战与免费刷新策略配置 (Mod 876)。
func (f *RegistryFactory) SetEraSuperSportConfig(cfg pvp.EraSuperSportConfig) {
	f.eraSuperSportCfg = cfg
}

// SetXianYiDaoZhengConfig 设置仙弈道争自走棋自动化配置 (Mod 892/893)。
func (f *RegistryFactory) SetXianYiDaoZhengConfig(cfg config.XianYiDaoZhengConfig) {
	f.xianYiCfg = cfg
}

// SetZhufaExpeditionConfig 设置诸法洞天挑战策略配置 (Mod 797)。
func (f *RegistryFactory) SetZhufaExpeditionConfig(cfg social.ZhufaExpeditionConfig) {
	f.zhufaExpeditionCfg = cfg
}

// SetShopConfig 设置通用商店自动购买配置。
func (f *RegistryFactory) SetShopConfig(cfg daily.ShopConfig) {
	if cfg.DictRepo == nil {
		cfg.DictRepo = f.dictRepo
	}
	f.shopCfg = cfg
}

// SetAllowDaoYuan 设置是否允许玩法消耗道源/道缘 (false 等价于 coin_only 仅花铜钱模式)。
func (f *RegistryFactory) SetAllowDaoYuan(allow bool) {
	f.coinOnly = !allow
}

// SetPilgrimageConfig 设置西天取经护送与打劫策略配置。
func (f *RegistryFactory) SetPilgrimageConfig(cfg farming.PilgrimageConfig) {
	f.pilgrimageCfg = cfg
}

// SpiritPoolConfig 返回当前粗铁淬炼池配置。
func (f *RegistryFactory) SpiritPoolConfig() farming.SpiritPoolConfig {
	return f.spiritPoolCfg
}

// SetSpiritPoolConfig 设置粗铁淬炼池产出目标配置 (玄铁/灵材)。
func (f *RegistryFactory) SetSpiritPoolConfig(cfg farming.SpiritPoolConfig) {
	f.spiritPoolCfg = cfg
}

// RegisterAll 根据配置开关，向角色调度器装配全量活动玩法。
func (f *RegistryFactory) RegisterAll(sched *scheduler.RoleScheduler, enabledMap map[string]bool) int {
	defs := GetAllDefinitions()
	count := 0

	for _, d := range defs {
		// 若显式配置了则遵从配置；若未配置则按 DefaultOn 预设
		enabled, ok := enabledMap[d.ID]
		if !ok {
			enabled = d.DefaultOn
		}

		if !enabled {
			continue
		}

		rt := f.createRoutine(d.ID)
		if rt != nil {
			if err := sched.Register(rt); err == nil {
				count++
			}
		}
	}
	return count
}

// CreateRoutine 按玩法 ID 实例化单个 Routine。
// 供控制台在运行时首次开启某个启动时未注册的玩法时补装配。
func (f *RegistryFactory) CreateRoutine(id string) scheduler.ActivityRoutine {
	return f.createRoutine(id)
}

func (f *RegistryFactory) createRoutine(id string) scheduler.ActivityRoutine {
	// 动态路由实例化具体领域 Routine
	switch id {
	// 1. Daily
	case "daily_sign_in":
		return daily.NewSignInRoutine()
	case "daily_quest":
		return daily.NewDailyQuestRoutine()
	case "mail_collect":
		return daily.NewMailCollectRoutine()
	case "online_gift":
		return daily.NewOnlineGiftRoutine()
	case "function_end_gift":
		return daily.NewFunctionEndGiftRoutine(f.onlineGiftCfg)
	case "system_awards":
		return daily.NewSystemAwardsRoutine()
	case "vip_welfare":
		return daily.NewVIPWelfareRoutine()
	case "god_bless":
		return daily.NewGodBlessRoutine()
	case "courtyard_pet":
		return daily.NewCourtyardPetRoutine()
	case "weekend_carnival":
		return daily.NewWeekendCarnivalRoutine()
	case "weekend_fruit_machine":
		return daily.NewWeekendFruitMachineRoutine()
	case "weekend_practice":
		return daily.NewWeekendPracticeRoutine(f.weekendPracticeCfg, f.dictRepo)
	case "partner_practice":
		return daily.NewPartnerPracticeRoutine()
	case "expedition":
		return daily.NewExpeditionRoutine()
	case "fairyland_dispatch":
		return daily.NewFairylandDispatchRoutine()
	case "three_world":
		return daily.NewThreeWorldRoutineWithConfig(f.threeWorldCfg)
	case "shop":
		cfg := f.shopCfg
		if cfg.AllowCoin == nil && cfg.AllowDaoYuan == nil && cfg.AllowYellowJade == nil && cfg.AllowHonor == nil && cfg.AllowSixvsixScore == nil && cfg.AllowShengHun == nil && cfg.AllowAbyssScore == nil && cfg.AllowDragonCoin == nil && cfg.AllowShanhaiStone == nil && cfg.AllowArenaExploit == nil && cfg.AllowUnionContribute == nil {
			cfg.CoinOnly = cfg.CoinOnly || f.coinOnly
		}
		return daily.NewShopRoutine(cfg)
	case "device_bind_reward":
		return daily.NewDeviceBindRewardRoutine()
	case "town_practice":
		return daily.NewTownPracticeRoutine()
	case "destiny_sword":
		return daily.NewDestinySwordRoutine()
	case "camp_salary":
		return daily.NewCampSalaryRoutine()
	case "seal_soul_stone":
		return daily.NewSealSoulStoneRoutine()
	case "pc_client_gift":
		return daily.NewPCClientGiftRoutine()
	case "nimbus_gather":
		return daily.NewNimbusGatherRoutine()
	case "saint_practice":
		return daily.NewSaintPracticeRoutine()
	case "dragonball_offer":
		return daily.NewDragonballOfferRoutine()
	case "fate_hunt":
		return daily.NewFateHuntRoutine()
	case "children_daily":
		return daily.NewChildrenDailyRoutine()
	case "children_practice":
		return daily.NewChildrenPracticeRoutine()
	case "rebirth_land":
		return daily.NewRebirthLandRoutine()
	case "era_rebirth_attr_gift":
		return daily.NewEraRebirthAttrGiftRoutine()
	case "era_rebirth_level_up":
		return daily.NewEraRebirthLevelUpRoutine()
	case "xiuzhen_realm_award":
		return daily.NewXiuZhenRealmAwardRoutine()
	case "cross_keepalive":
		return system.NewCrossKeepaliveRoutine()
	case "levitate_perfusion":
		return daily.NewLevitatePerfusionRoutine()
	case "activity_report":
		return daily.NewDailyActivityReportRoutine()
	case "tactics_water":
		return daily.NewTacticsWaterRoutine()
	case "partner_link_box":
		return daily.NewPartnerLinkBoxRoutine(daily.PartnerLinkBoxConfig{CoinOnly: f.coinOnly})
	case "xiudan":
		return daily.NewXiuDanRoutine()
	case "sky_palace_break":
		return daily.NewSkyPalaceBreakRoutine()
	case "magic_arms_bless":
		return daily.NewMagicArmsBlessRoutine()
	case "natural_treasure":
		return daily.NewNaturalTreasureRoutine()
	case "gongfa_territory":
		return daily.NewGongfaTerritoryRoutine()
	case "secret_scroll":
		return daily.NewSecretScrollRoutine()
	case "partner_hire_award":
		return daily.NewPartnerHireAwardRoutine()
	case "alchemy_stove":
		return farming.NewAlchemyStoveRoutine()
	case "human_world_boss_gift":
		return daily.NewHumanWorldBossGiftRoutine()
	case "common_achievement":
		return daily.NewCommonAchievementRoutine()
	case "memory_zone":
		return daily.NewMemoryZoneRoutine()
	case "shuiling_invitation":
		cfg := f.shuilingCfg
		if cfg.DictRepo == nil {
			cfg.DictRepo = f.dictRepo
		}
		return daily.NewShuilingInvitationRoutine(cfg)
	case "festival_messenger":
		return daily.NewFestivalMessengerRoutine()
	case "new_year_coming_cracker":
		return daily.NewNewYearComingCrackerRoutine()
	case "year_vote":
		cfg := f.yearVoteCfg
		if cfg.DictRepo == nil {
			cfg.DictRepo = f.dictRepo
		}
		return daily.NewYearVoteRoutine(cfg)
	case "tomb_artifacts":
		return daily.NewTombArtifactsRoutine(f.tombArtifactsCfg)
	case "glaze_pavilion":
		return daily.NewGlazePavilionRoutine()
	case "new_year_badges":
		return daily.NewNewYearBadgesRoutine()
	case "clear_clouds":
		return daily.NewClearCloudsRoutine(f.clearCloudsCfg)
	case "anniversary_sign_in":
		cfg := f.anniversarySignInCfg
		if cfg.DictRepo == nil {
			cfg.DictRepo = f.dictRepo
		}
		return daily.NewAnniversarySignInRoutine(cfg)

	// 2. Farming
	case "herb_garden":
		return farming.NewHerbGardenRoutine()
	case "pilgrimage":
		return farming.NewPilgrimageRoutine(f.pilgrimageCfg)
	case "crystal_mine":
		return farming.NewCrystalMineRoutine()
	case "refine_pot":
		return farming.NewRefinePotRoutine()
	case "spirit_pool":
		return farming.NewSpiritPoolRoutine(f.spiritPoolCfg)
	case "gourd_realm":
		return farming.NewGourdRealmRoutine(f.dictRepo)
	case "partner_expedition":
		return farming.NewPartnerExpeditionRoutine()

	// 3. Social
	case "guild_activities":
		return social.NewGuildActivitiesRoutine()
	case "friendship":
		return social.NewFriendshipRoutine()
	case "sa_union_worship":
		return social.NewSaUnionWorshipRoutine()
	case "sa_union_tower":
		return social.NewSaUnionTowerRoutine()
	case "wangu_shenxu":
		return social.NewWanguShenxuRoutine()
	case "sa_world_tower":
		return social.NewSaWorldTowerRoutine()
	case "devil_expedition":
		return social.NewDevilExpeditionRoutine()
	case "tower_room":
		return social.NewTowerRoomRoutine()
	case "void_worship":
		return social.NewVoidWorshipRoutine()
	case "fame_blessing":
		return social.NewFameBlessingRoutine()
	case "jieyuan_box":
		return social.NewJieYuanBoxRoutine(f.jieyuanCfg)
	case "faction_blessing":
		return social.NewFactionBlessingRoutine(f.blessingCfg)
	case "faction_lucky_wheel":
		return social.NewFactionLuckyWheelRoutine(f.factionWheelCfg)
	case "collection_booklets":
		return social.NewCollectionBookletsRoutine()
	case "npc_friendship":
		return social.NewNpcFriendshipRoutine()
	case "marry_home":
		return social.NewMarryHomeRoutine()
	case "sect_monster":
		return social.NewSectMonsterRoutine()
	case "sect_bless_land":
		return social.NewSectBlessLandRoutine()
	case "server_chat_room":
		return social.NewServerChatRoomRoutine(f.chatRoomCfg)

	// 4. Dungeon
	case "dungeon":
		return dungeon.NewQuestPushRoutine(f.dictRepo, f.dungeonCfg)
	case "dungeon_sweep":
		return dungeon.NewEliteSweepRoutine(f.dictRepo, f.dungeonCfg)
	case "bag_cleanup":
		return dungeon.NewBagCleanupRoutine(f.dictRepo)
	case "six_realms":
		return dungeon.NewSixRealmsRoutine(f.sixRealmsCfg)
	case "demon_tower":
		return dungeon.NewDemonTowerRoutine()
	case "era_demon_tower":
		return dungeon.NewEraDemonTowerRoutine()
	case "fushi_pve":
		return dungeon.NewFuShiPveRoutine()
	case "link_fate_pve":
		return dungeon.NewLinkFatePveRoutine()
	case "forbidden_area":
		return dungeon.NewForbiddenAreaRoutine()
	case "unlimit_challenge":
		return dungeon.NewUnlimitChallengeRoutine()
	case "circle_war":
		return dungeon.NewCircleWarRoutine()
	case "immortal_fantasy_pve":
		return dungeon.NewImmortalFantasyPveRoutine()
	case "xian_yi_dao_zheng":
		return xianyi.NewXianYiDaoZhengRoutine(f.xianYiCfg)
	case "training_room":
		return dungeon.NewTrainingRoomRoutine(f.trainingCfg)
	case "zodiac_challenge":
		return dungeon.NewZodiacRoutine()
	case "qimen_dunjia":
		return dungeon.NewQiMenRoutine()
	case "beelzebub_trials":
		return dungeon.NewBeelzebubTrialsRoutine(f.beelzebubCfg)
	case "tong_tian_tower":
		return dungeon.NewTongTianTowerRoutine()
	case "sa_dragon_area":
		return dungeon.NewSaDragonAreaRoutine()
	case "dragon_challenge":
		return dungeon.NewDragonChallengeRoutine()
	case "uproar_heaven":
		return dungeon.NewUproarHeavenRoutine()
	case "nine_regions":
		return dungeon.NewNineRegionsRoutine()

	// 5. PVP
	case "arena":
		return pvp.NewArenaRoutine()
	case "celestial_arena":
		return pvp.NewCelestialArenaRoutine()
	case "holy_arena":
		return pvp.NewHolyArenaRoutine()
	case "sa_super_sport":
		return pvp.NewSaSuperSportRoutine()
	case "gods_and_demons":
		return pvp.NewGodsAndDemonsRoutine()
	case "caravan_hijack":
		return pvp.NewCaravanHijackRoutine()
	case "world_boss":
		return pvp.NewWorldBossRoutine()
	case "cross_server_ladder":
		return pvp.NewCrossServerLadderRoutine()
	case "abyss_clash":
		return pvp.NewAbyssClashRoutine()
	case "world_faction_war":
		return pvp.NewWorldFactionWarRoutine()
	case "st_union_war":
		return pvp.NewStUnionWarRoutine()
	case "sa_union_war":
		return pvp.NewSaUnionWarRoutine()
	case "cross_server_war":
		return pvp.NewCrossServerWarRoutine()
	case "shanhai_relic":
		return pvp.NewShanhaiRelicRoutine()
	case "immortal_league":
		return pvp.NewImmortalLeagueRoutine()
	case "era_league":
		return pvp.NewEraLeagueRoutine()
	case "era_super_sport":
		return pvp.NewEraSuperSportRoutine(f.eraSuperSportCfg)
	case "sa_trials_claims":
		return pvp.NewSaTrialsClaimsRoutine()
	case "season_emperor_field":
		return pvp.NewSeasonEmperorFieldRoutine()

	// 6. Minigame
	case "lucky_star":
		return minigame.NewLuckyStarRoutine(f.luckyCfg)
	case "faction_lucky_star":
		return minigame.NewFactionLuckyStarRoutine()
	case "travel_event", "immortal_fantasy":
		return minigame.NewTravelEventRoutine(f.qaEngine)
	case "imperial_exam":
		return minigame.NewImperialExamRoutine(f.qaEngine)
	case "partner_guess":
		return minigame.NewPartnerGuessRoutine()
	case "fishing":
		return minigame.NewFishingRoutine()
	case "scratch_card":
		return minigame.NewScratchCardRoutine()
	case "ask_fairy":
		return minigame.NewAskFairyRoutine()
	case "golden_touch_stone":
		return minigame.NewGoldenTouchStoneRoutine()
	case "forbidden_book":
		return minigame.NewForbiddenBookRoutine()
	case "ice_cave":
		return minigame.NewIceCaveRoutine()
	case "lingdao_practice":
		return minigame.NewLingDaoRoutine()
	case "huanshou_invade":
		return minigame.NewHuanshouRoutine()
	case "wufa_field":
		return minigame.NewWuFaRoutine()
	case "master_practice":
		cfg := f.masterPracticeCfg
		if cfg.DictRepo == nil {
			cfg.DictRepo = f.dictRepo
		}
		return minigame.NewMasterPracticeRoutine(cfg)
	case "treasure_house":
		cfg := f.treasureCfg
		if cfg.DictRepo == nil {
			cfg.DictRepo = f.dictRepo
		}
		return minigame.NewTreasureHouseRoutine(cfg)
	case "find_immortal":
		return minigame.NewFindImmortalRoutine()
	case "five_blessings":
		return minigame.NewFiveBlessingsRoutine()
	case "find_beast":
		return minigame.NewFindBeastRoutine()
	case "duobao_mountain":
		return minigame.NewDuobaoMountainRoutine()
	case "phantom_gem_lottery":
		cfg := f.phantomGemLotteryCfg
		cfg.CoinOnly = cfg.CoinOnly || f.coinOnly
		return minigame.NewPhantomGemLotteryRoutine(cfg)
	case "phantom_gem_merge":
		return minigame.NewPhantomGemMergeRoutine()
	case "st_ruins":
		return minigame.NewStRuinsRoutine()
	case "eudemons":
		return minigame.NewEudemonsRoutine()
	case "partner_link":
		return minigame.NewPartnerLinkRoutine()
	case "star_picture":
		return minigame.NewStarPictureRoutine()
	case "era_yanjie":
		return minigame.NewEraYanjieRoutine()
	case "bailian":
		return minigame.NewBaiLianRoutine()
	case "endless_expedition":
		return social.NewEndlessExpeditionRoutine()
	case "zhufa_expedition":
		return social.NewZhufaExpeditionRoutine(f.zhufaExpeditionCfg)
	case "era_lunhui_album":
		return social.NewEraLunHuiAlbumRoutine()
	case "st_union_incense":
		return social.NewStUnionIncenseRoutine()
	case "st_union_god":
		return social.NewStUnionGodRoutine(social.StUnionRitualConfig{CoinOnly: f.coinOnly})
	case "land_contract":
		return social.NewLandContractRoutine()
	case "wuliang_jiehai":
		return social.NewWuliangJieHaiRoutine()
	case "endless_box":
		return social.NewEndlessBoxRoutine()
	case "era_creation":
		return minigame.NewEraCreationRoutine()
	case "cultivation_card":
		return minigame.NewCultivationCardRoutine()
	case "wuxing_tiangong":
		return minigame.NewWuxingTiangongRoutine()
	case "faxiang_trial":
		return minigame.NewFaxiangRoutine(minigame.FaxiangConfig{CoinOnly: f.coinOnly})
	case "fortune_box":
		return minigame.NewFortuneBoxRoutine()
	case "era_treasure":
		return minigame.NewEraTreasureRoutine()
	case "soul_hunt":
		return social.NewSoulHuntRoutine()
	case "mystic_hunt":
		return minigame.NewMysticHuntRoutine()
	case "my_soul_book":
		return minigame.NewMySoulBookRoutine()
	case "st_pet_all_star":
		return minigame.NewStPetAllStarRoutine()
	case "get_peach":
		return minigame.NewGetPeachRoutine()
	case "pet_animal":
		return minigame.NewPetAnimalRoutine()

	default:
		return nil
	}
}
