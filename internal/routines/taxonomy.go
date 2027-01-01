package routines

// RoutineTaxonomy 描述单个例程的「空间维度（游戏入口）× 时间维度（刷新周期）」静态元数据。
type RoutineTaxonomy struct {
	// Category 空间维度：对齐神仙道真实游戏内入口（11 大游戏大区 + system 置底维护保活）。
	// 取值: welfare | shop | dungeon | homestead | growth | alliance | shanhai | era | pvp | minigame | events | system
	Category string
	// Cadence 时间维度：真实触发节奏。
	// 取值: daily | loop | weekly | window | permanent
	Cadence string
	// WindowHint 简明周期或开放窗口说明（展示在卡片与详情抽屉中）。
	WindowHint string
}

// 11 个游戏入口大区 + 置底系统维护与保活
const (
	CategoryWelfare   = "welfare"   // 日常福利与签到
	CategoryShop      = "shop"      // 商店与资源采买
	CategoryDungeon   = "dungeon"   // 主线与经典副本
	CategoryHomestead = "homestead" // 家园与资源挂机
	CategoryGrowth    = "growth"    // 角色与伙伴养成
	CategoryAlliance  = "alliance"  // 仙盟与社交
	CategoryShanhai   = "shanhai"   // 山海界与通天
	CategoryEra       = "era"       // 纪元与秘境
	CategoryPVP       = "pvp"       // 竞技与跨服战
	CategoryMinigame  = "minigame"  // 每日趣味与小游戏
	CategoryEvents    = "events"    // 限时与节日活动
	CategorySystem    = "system"    // 系统维护与保活
)

// 5 种刷新周期
const (
	CadenceDaily     = "daily"     // 每日一次
	CadenceLoop      = "loop"      // 循环收菜
	CadenceWeekly    = "weekly"    // 每周一次
	CadenceWindow    = "window"    // 限时窗口
	CadencePermanent = "permanent" // 常驻/推进
)

var routineTaxonomyMap = map[string]RoutineTaxonomy{
	// ── 1. 日常福利与签到 (welfare) ─────────────────────────────────────
	"daily_sign_in":       {Category: CategoryWelfare, Cadence: CadenceWindow, WindowHint: "阶段性 45 天签到活动期"},
	"anniversary_sign_in": {Category: CategoryWelfare, Cadence: CadenceWindow, WindowHint: "周年庆每日免费签到（开启前需设 4 档奖励）"},
	"daily_quest":         {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"mail_collect":        {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日巡检收件"},
	"online_gift":         {Category: CategoryWelfare, Cadence: CadenceLoop, WindowHint: "在线时长倒计时循环领取（未开放自动冷却）"},
	"function_end_gift":   {Category: CategoryWelfare, Cadence: CadenceLoop, WindowHint: "每 30 分钟巡检功能终结补偿礼包"},
	"system_awards":       {Category: CategoryWelfare, Cadence: CadenceLoop, WindowHint: "每 30 分钟巡检系统/活动奖励箱 (Mod 2/6→2/29)"},
	"vip_welfare":         {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置（VIP 免费每日礼包）"},
	"camp_salary":         {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置（阵营每日铜钱俸禄）"},
	"pc_client_gift":      {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日巡检 PC 微端礼包（非微端环境自动退避）"},
	"god_bless":           {Category: CategoryWelfare, Cadence: CadencePermanent, WindowHint: "≤260 级一次性领奖"},
	"device_bind_reward":  {Category: CategoryWelfare, Cadence: CadencePermanent, WindowHint: "首绑 + 每月一次"},
	"activity_report":     {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日活跃度巡检"},
	"gongfa_territory":      {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日领里程碑奖 + 好友免费点赞"},
	"secret_scroll":         {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日领取天书密卷免费等级奖励"},
	"partner_hire_award":    {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日领取伙伴被雇佣收益"},
	"alchemy_stove":         {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "巡检炼丹炉并收取已炼成丹药"},
	"human_world_boss_gift": {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日领取人间界 Boss 免费礼包"},
	"common_achievement":    {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "巡检 5 组通用成就并一键领奖"},

	// ── 2. 商店与资源采买 (shop) ────────────────────────────────────────
	"shop": {Category: CategoryShop, Cadence: CadenceDaily, WindowHint: "12 座统一商店每日/周常巡检"},

	// ── 3. 主线与经典副本 (dungeon) ─────────────────────────────────────
	"dungeon":          {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "体力充足即首通推图"},
	"dungeon_sweep":    {Category: CategoryDungeon, Cadence: CadenceLoop, WindowHint: "剩余自然体力循环扫荡"},
	"six_realms":       {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"demon_tower":      {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"tower_room":       {Category: CategoryDungeon, Cadence: CadenceWindow, WindowHint: "每日 14:00～23:59 开放"},
	"sa_world_tower":   {Category: CategoryDungeon, Cadence: CadenceWindow, WindowHint: "活动开放期间免费挑战"},
	"zodiac_challenge": {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"qimen_dunjia":     {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"beelzebub_trials": {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"fushi_pve":        {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "零体力逐波推进"},
	"link_fate_pve":        {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "5重25关缘劫试炼自动首通与补星推进"},
	"forbidden_area":       {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "50关普通与10关隐藏禁地逐关推进"},
	"unlimit_challenge":    {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置，自动激活加成与领宝箱"},
	"circle_war":           {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "轮回战场一/二逐关挑战至满级全通"},
	"immortal_fantasy_pve": {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "6章59步剧情/交互/猜拳/骰子/战斗推进"},
	"sa_dragon_area":   {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "圣域开放期每日扫荡/爬塔"},
	"nine_regions":     {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"master_practice":  {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "每日 3 次职业试炼挑战"},
	"bailian":          {Category: CategoryDungeon, Cadence: CadenceWeekly, WindowHint: "每周一重置一键扫荡（平时推新层）"},
	"wuxing_tiangong":  {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"dragon_challenge": {Category: CategoryDungeon, Cadence: CadenceWeekly, WindowHint: "每周 5 次免费一键扫荡（单副本每周最多 3 次）"},
	"uproar_heaven":    {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "大闹天宫免费推进与宫殿领奖"},

	// ── 4. 家园与资源挂机 (homestead) ───────────────────────────────────
	"herb_garden":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "成熟即收 / 自动续种"},
	"pilgrimage":         {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "护送完成自动启程"},
	"crystal_mine":       {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "到期自动收矿续采"},
	"spirit_pool":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "定时一键淬炼与收菜"},
	"refine_pot":         {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "材料满 500 自动炼制"},
	"training_room":      {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "练功房定时续位收菜"},
	"partner_practice":   {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "修炼结算与自动开启"},
	"three_world":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "五行优先级自动重排与修炼结算"},
	"saint_practice":     {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "圣域开放期修炼房定时收经验"},
	"expedition":         {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "远征完成自动续派"},
	"fairyland_dispatch": {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "宠物游历完成自动续派"},
	"courtyard_pet":      {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "消耗背包灵符召唤"},
	"marry_home":         {Category: CategoryHomestead, Cadence: CadenceWindow, WindowHint: "家具效果 + 家园活动期间小蛋糕"},
	"children_daily":     {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"children_practice":  {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日 5 次炼体"},
	"partner_expedition": {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "每 30 分钟巡检伙伴出征到期领奖、积分箱与自动派驻"},
	"weekend_practice":   {Category: CategoryHomestead, Cadence: CadenceWindow, WindowHint: "周末开放 · 每 30 分钟巡检，支持自选伙伴免费挂机收经验"},
	"st_pet_all_star":    {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "宠物全明星 PVE 悬赏领奖与自动派遣"},

	// ── 5. 角色与伙伴养成 (growth) ──────────────────────────────────────
	"town_practice":       {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "上线结算打坐经验"},
	"nimbus_gather":       {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日 30 次免费采集"},
	"destiny_sword":       {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"dragonball_offer":    {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日铜钱普通上供"},
	"fate_hunt":           {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日免费猎命与碎片"},
	"fishing":             {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日钓鱼与命格融合"},
	"levitate_perfusion":  {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"partner_link":        {Category: CategoryGrowth, Cadence: CadencePermanent, WindowHint: "灵契足够自动激活"},
	"partner_link_box":    {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "天缘录每日购买缘魂宝箱"},
	"seal_soul_stone":     {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置（封灵每日免费灵石）"},
	"tactics_water":       {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "兵法每日购买湛蓝圣水"},
	"star_picture":        {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日免费占星"},
	"faxiang_trial":       {Category: CategoryGrowth, Cadence: CadenceLoop, WindowHint: "佛手定时炼化 + 守护魔兽冷却挑战"},
	"get_peach":           {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"pet_animal":          {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "每日铜钱培养"},
	"find_beast":          {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "异兽系统每日免费寻找"},
	"shuiling_invitation": {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "水灵邀约每日赠礼（道具可配置）"},
	"magic_arms_bless":     {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "神兵祝福免费档里程碑领奖"},
	"natural_treasure":     {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "先天至宝灵根积分免费阶段领奖"},
	"wufa_field":          {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"lingdao_practice":    {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "悟法领域战令免费领奖"},
	"xiuzhen_realm_award": {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"memory_zone":         {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "回忆之境每日免费回忆 1 次"},
	"forbidden_book":      {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "禁地之书免费/铜钱探索"},

	// ── 6. 仙盟与社交 (alliance) ────────────────────────────────────────
	"guild_activities":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"st_union_incense":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "每日白檀香铜钱档上香（0 元宝）"},
	"st_union_god":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "每日跨服仙盟魔神免费挑战（0 元宝）"},
	"sa_union_worship":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"sa_union_tower":      {Category: CategoryAlliance, Cadence: CadenceWeekly, WindowHint: "每周一重置（10 次/周）"},
	"sect_monster":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"faction_blessing":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"faction_lucky_wheel": {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "每日消耗青龙令转动"},
	"faction_lucky_star":  {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"friendship":          {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"npc_friendship":      {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"collection_booklets": {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"jieyuan_box":         {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "有普通/史诗结缘宝箱即开"},
	"fame_blessing":       {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"void_worship":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"wangu_shenxu":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"server_chat_room":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "每日发一次免费表情"},
	"sect_bless_land": {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "宗门福地神树免费等级领奖"},

	// ── 7. 山海界与通天 (shanhai) ───────────────────────────────────────
	"tong_tian_tower":     {Category: CategoryShanhai, Cadence: CadencePermanent, WindowHint: "战力达标逐层突破"},
	"xiudan":              {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "通天道场每日服用修为丹"},
	"sky_palace_break":     {Category: CategoryShanhai, Cadence: CadenceLoop, WindowHint: "修为满自动突破，失败按冷却重试（不渡劫）"},
	"phantom_gem_merge": {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "闲置同类幻兽宝石安全升阶，硬顶 5 阶 100% 成功"},
	"huanshou_invade":     {Category: CategoryShanhai, Cadence: CadencePermanent, WindowHint: "3章60轮永久通关进度，全通自动终结"},
	"eudemons":            {Category: CategoryShanhai, Cadence: CadencePermanent, WindowHint: "山海幻兽经脉材料足够自动激活"},
	"phantom_gem_lottery": {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"duobao_mountain":     {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "每日免费次数挖掘"},
	"shanhai_relic":       {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "山海遗迹开放期每日免费宝库领奖"},

	// ── 8. 纪元与秘境 (era) ─────────────────────────────────────────────
	"era_demon_tower":       {Category: CategoryEra, Cadence: CadencePermanent, WindowHint: "只推未通关新层"},
	"era_yanjie":            {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "每日免费推进一关"},
	"wuliang_jiehai":        {Category: CategoryEra, Cadence: CadencePermanent, WindowHint: "纪元归墟按当前关持续推进"},
	"era_creation":          {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"era_treasure":          {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "免费档奖励巡检"},
	"era_lunhui_album":      {Category: CategoryEra, Cadence: CadencePermanent, WindowHint: "达成即领图录奖励"},
	"rebirth_land":          {Category: CategoryEra, Cadence: CadenceLoop, WindowHint: "纪元轮回净地挂机定时领取"},
	"era_rebirth_attr_gift": {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "背包有时间道具即用"},
	"era_rebirth_level_up":  {Category: CategoryEra, Cadence: CadenceLoop, WindowHint: "劫尘/道种/血髓充足时自动突破升级（0元宝）"},
	"xian_yi_dao_zheng":     {Category: CategoryEra, Cadence: CadenceLoop, WindowHint: "自走棋循环冲境/刷秘籍、满周分10000与全成就图鉴领奖（0元宝）"},
	"endless_expedition":    {Category: CategoryEra, Cadence: CadencePermanent, WindowHint: "无尽洞天按当前层持续推进"},
	"zhufa_expedition":      {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "诸法洞天（远征洞天）支持斩杀或正常挑战闯关"},
	"tomb_artifacts":        {Category: CategoryGrowth, Cadence: CadenceDaily, WindowHint: "240级万法界诸法器冢每日免费寻器或招灵"},
	"glaze_pavilion":        {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "240级万法界琉璃宝阁每日任务领积分、免费礼包与积分奖励"},
	"land_contract":         {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "每日 5 次免费挑战"},
	"soul_hunt":             {Category: CategoryEra, Cadence: CadenceWindow, WindowHint: "灵域猎妖开放期间自动挑战、领挑战奖、化身赋能升级与领灵域福赠"},
	"era_super_sport":      {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "每周四 10:00～周五 22:00 免费挑战+刷新，展示期前 3 名点赞"},
	"era_league":           {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "纪元联赛每日免费领奖与报名期自动报名"},
	"season_emperor_field": {Category: CategoryEra, Cadence: CadenceLoop, WindowHint: "每小时巡检纪元仙帝秘境挂机收菜与申请修炼"},
	"st_ruins":             {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "仙界废墟免费探索、玉盘合成与上交领奖"},
	"sa_trials_claims":     {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "圣域秘境探宝免费开箱与阶段领奖"},

	// ── 9. 竞技与跨服战 (pvp) ───────────────────────────────────────────
	"arena":               {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"celestial_arena":     {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "积分赛开放阶段每日挑战"},
	"holy_arena":          {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "圣域开放期每日抢席位"},
	"sa_super_sport":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "圣域开放期每日最多 10 次"},
	"cross_server_ladder": {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "跨服 PK 赛季开放期每日匹配"},
	"gods_and_demons":     {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "每日固定阵营战时段"},
	"caravan_hijack":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"world_boss":          {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "每日定时 BOSS 场次"},
	"abyss_clash":         {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "活动开放日 5 次挑战"},
	"world_faction_war": {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "天下第一帮派战免费报名与保底领奖"},
	"st_union_war":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "仙界跨服仙盟战报名期免费报名"},
	"sa_union_war":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "圣域圣盟战开启自动报名与免费报名"},
	"cross_server_war":  {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "仙界跨服仙界战报名期免费报名"},
	"immortal_league":   {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "神仙联赛每日免费领奖与报名期自动报名"},

	// ── 10. 每日趣味与小游戏 (minigame) ─────────────────────────────────
	"lucky_star":         {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"travel_event":       {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"scratch_card":       {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"ask_fairy":          {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "每日免费问灵 1 次"},
	"golden_touch_stone": {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"find_immortal":      {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"five_blessings":     {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"treasure_house":     {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "天帝宝库有钥匙自动开启"},
	"cultivation_card":   {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "任务/铜钱卡包/开包"},
	"my_soul_book":       {Category: CategoryMinigame, Cadence: CadenceDaily, WindowHint: "领取仙幽魂灵首次捕获与阶段收集图鉴奖励"},

	// ── 11. 限时与节日活动 (events) ─────────────────────────────────────
	"weekend_carnival":        {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "每周六～周日开放免费狂欢礼领取"},
	"weekend_fruit_machine":   {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "每周六～周日开放免费水果机抽奖"},
	"festival_messenger":      {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "传统节日当天免费领取节日礼包"},
	"new_year_coming_cracker": {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "辞旧迎新活动期间按活跃度领燃红火把、点燃爆竹并领积分奖励"},
	"year_vote":               {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "年度票选活动期间每日免费投人气伙伴（默认玲珑）并领累计投票奖励"},
	"new_year_badges":         {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "新年徽章活动期间按连线优先自动点亮 5×5 徽章格并领终极大奖"},
	"clear_clouds":            {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "拨云见日活动期间选探云大奖、领600活跃探云令并自动拨云探索"},
	"ice_cave":                {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "冰窟探宝活动期间免费铁锤绕铁块破冰通关并用金币兑换礼包"},
	"gourd_realm":             {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "仙葫芦活动开放期逐日领收益"},
	"imperial_exam":           {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "乡试/会试/殿试开放时段"},
	"partner_guess":           {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "季节狂欢节开放期"},
	"devil_expedition":        {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "每周五～周日开放（周上限）"},
	"endless_box":             {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "宝箱狂欢周开放"},
	"fortune_box":             {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "奇缘宝藏开放期间"},
	"mystic_hunt":             {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "开放时段自动进入并按最优葫芦捕获魂灵"},

	// ── 11. 系统维护与保活 (system，置底) ───────────────────────────────
	"cross_keepalive": {Category: CategorySystem, Cadence: CadencePermanent, WindowHint: "常驻跨服保活（每 20s 巡检）"},
	"bag_cleanup":     {Category: CategorySystem, Cadence: CadencePermanent, WindowHint: "背包紧缺时自动腾格"},
}

// LookupTaxonomy 返回指定例程 ID 的双维度分类元数据；未登记时根据旧 Domain 提供安全兜底。
func LookupTaxonomy(id, legacyDomain string) RoutineTaxonomy {
	if t, ok := routineTaxonomyMap[id]; ok {
		return t
	}
	cat := CategoryWelfare
	switch legacyDomain {
	case "dungeon":
		cat = CategoryDungeon
	case "farming":
		cat = CategoryHomestead
	case "social":
		cat = CategoryAlliance
	case "pvp":
		cat = CategoryPVP
	case "minigame":
		cat = CategoryMinigame
	case "system":
		cat = CategorySystem
	}
	return RoutineTaxonomy{
		Category:   cat,
		Cadence:    CadenceDaily,
		WindowHint: "次日 00:05 重置",
	}
}
