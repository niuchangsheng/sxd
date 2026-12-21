package routines

// RoutineTaxonomy 描述单个例程的「空间维度（游戏入口）× 时间维度（刷新周期）」静态元数据。
type RoutineTaxonomy struct {
	// Category 空间维度：对齐神仙道真实游戏内入口（9 大游戏大区 + system 置底保活）。
	// 取值: welfare | shop | dungeon | homestead | alliance | shanhai | era | pvp | events | system
	Category string
	// Cadence 时间维度：真实触发节奏。
	// 取值: daily | loop | weekly | window | permanent
	Cadence string
	// WindowHint 简明周期或开放窗口说明（展示在卡片与详情抽屉中）。
	WindowHint string
}

// 9 个游戏入口大区 + 置底系统保活
const (
	CategoryWelfare   = "welfare"   // 日常福利与签到
	CategoryShop      = "shop"      // 商店与资源采买
	CategoryDungeon   = "dungeon"   // 主线与经典副本
	CategoryHomestead = "homestead" // 家园与养成挂机
	CategoryAlliance  = "alliance"  // 仙盟与社交
	CategoryShanhai   = "shanhai"   // 山海界与通天
	CategoryEra       = "era"       // 纪元与秘境
	CategoryPVP       = "pvp"       // 竞技与跨服战
	CategoryEvents    = "events"    // 限时活动与趣味
	CategorySystem    = "system"    // 系统保活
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
	"daily_sign_in":      {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"daily_quest":        {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"mail_collect":       {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日巡检收件"},
	"online_gift":        {Category: CategoryWelfare, Cadence: CadenceLoop, WindowHint: "在线倒计时循环领取"},
	"vip_welfare":        {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"daily_gifts":        {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"god_bless":          {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"device_bind_reward": {Category: CategoryWelfare, Cadence: CadencePermanent, WindowHint: "首绑 + 每月一次"},
	"activity_report":    {Category: CategoryWelfare, Cadence: CadenceDaily, WindowHint: "每日活跃度巡检"},
	"rebirth_land":       {Category: CategoryWelfare, Cadence: CadenceLoop, WindowHint: "挂机收益定时领取"},

	// ── 2. 商店与资源采买 (shop) ────────────────────────────────────────
	"shop":             {Category: CategoryShop, Cadence: CadenceDaily, WindowHint: "每日 / 周常商店巡检"},
	"tactics_water":    {Category: CategoryShop, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"partner_link_box": {Category: CategoryShop, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},

	// ── 3. 主线与经典副本 (dungeon) ─────────────────────────────────────
	"dungeon":          {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "体力充足即首通推图"},
	"dungeon_sweep":    {Category: CategoryDungeon, Cadence: CadenceLoop, WindowHint: "剩余自然体力循环扫荡"},
	"bag_cleanup":      {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "背包紧缺时自动腾格"},
	"six_realms":       {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"demon_tower":      {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"tower_room":       {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "每日奖励满额即停"},
	"sa_world_tower":   {Category: CategoryDungeon, Cadence: CadenceWindow, WindowHint: "活动开放期间免费挑战"},
	"zodiac_challenge": {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"spirit_trial":     {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"qimen_dunjia":     {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"beelzebub_trials": {Category: CategoryDungeon, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"fushi_pve":        {Category: CategoryDungeon, Cadence: CadencePermanent, WindowHint: "零体力逐波推进"},

	// ── 4. 家园与养成挂机 (homestead) ───────────────────────────────────
	"herb_garden":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "成熟即收 / 自动续种"},
	"pilgrimage":         {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "护送完成自动启程"},
	"crystal_mine":       {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "到期自动收矿续采"},
	"spirit_pool":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "定时喂养与淬炼收菜"},
	"refine_pot":         {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "材料满 500 自动炼制"},
	"gourd_realm":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "灵气与炼丹循环收取"},
	"rune_refine":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "默认关闭（0 元宝保护）"},
	"training_room":      {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "练功房定时续位收菜"},
	"town_practice":      {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "上线结算打坐经验"},
	"partner_practice":   {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "修炼结算与自动开启"},
	"three_world":        {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "修炼结算与自动开启"},
	"saint_practice":     {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "圣域修炼房定时收经验"},
	"expedition":         {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "远征完成自动续派"},
	"fairyland_dispatch": {Category: CategoryHomestead, Cadence: CadenceLoop, WindowHint: "宠物游历完成自动续派"},
	"courtyard_pet":      {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "消耗背包灵符召唤"},
	"nimbus_gather":      {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日 30 次免费采集"},
	"destiny_sword":      {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"dragonball_offer":   {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日铜钱普通上供"},
	"fate_hunt":          {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日免费猎命与碎片"},
	"children_daily":     {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"children_practice":  {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日 5 次炼体"},
	"levitate_perfusion": {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"xiudan":             {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"eudemons":           {Category: CategoryHomestead, Cadence: CadencePermanent, WindowHint: "材料足够自动激活经脉"},
	"partner_link":       {Category: CategoryHomestead, Cadence: CadencePermanent, WindowHint: "灵契足够自动激活"},
	"star_picture":       {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日免费占星"},
	"get_peach":          {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"pet_animal":         {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "每日铜钱培养"},
	"homestead":          {Category: CategoryHomestead, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"marry_home":         {Category: CategoryHomestead, Cadence: CadenceWindow, WindowHint: "家园活动期间可领"},

	// ── 5. 仙盟与社交 (alliance) ────────────────────────────────────────
	"guild_activities":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"st_union_ritual":     {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"sacred_alliance":     {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"sa_union_worship":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"sa_union_tower":      {Category: CategoryAlliance, Cadence: CadenceWeekly, WindowHint: "每周一重置（10 次/周）"},
	"sect_monster":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"faction_blessing":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"faction_lucky_wheel": {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "每日消耗青龙令转动"},
	"faction_lucky_star":  {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"friendship":          {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"npc_friendship":      {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"collection_booklets": {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"jieyuan_box":         {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "有普通/史诗宝箱即开"},
	"fame_blessing":       {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"void_worship":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"wangu_shenxu":        {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"server_chat_room":    {Category: CategoryAlliance, Cadence: CadenceDaily, WindowHint: "每日发一次免费表情"},

	// ── 6. 山海界与通天 (shanhai) ───────────────────────────────────────
	"tong_tian_tower":     {Category: CategoryShanhai, Cadence: CadencePermanent, WindowHint: "战力达标逐层突破"},
	"master_practice":     {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"huanshou_invade":     {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"phantom_gem_lottery": {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"duobao_mountain":     {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "每日免费次数挖掘"},
	"find_beast":          {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "每日免费寻找异兽"},
	"endless_expedition":  {Category: CategoryShanhai, Cadence: CadencePermanent, WindowHint: "按当前层持续推进"},
	"wuliang_jiehai":      {Category: CategoryShanhai, Cadence: CadencePermanent, WindowHint: "按当前关持续推进"},
	"land_contract":       {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "每日 5 次免费挑战"},
	"soul_hunt":           {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"lingdao_practice":    {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"wufa_field":          {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"faxiang_trial":       {Category: CategoryShanhai, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},

	// ── 7. 纪元与秘境 (era) ─────────────────────────────────────────────
	"era_demon_tower":       {Category: CategoryEra, Cadence: CadencePermanent, WindowHint: "只推未通关新层"},
	"era_travel":            {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"era_yanjie":            {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "每日免费推进一关"},
	"era_creation":          {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"era_treasure":          {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "免费档奖励巡检"},
	"era_lunhui_album":      {Category: CategoryEra, Cadence: CadencePermanent, WindowHint: "达成即领图录奖励"},
	"era_rebirth_attr_gift": {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "背包有时间道具即用"},
	"xiuzhen_realm_award":   {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"bailian":               {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"wuxing_tiangong":       {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"treasure_house":        {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "有钥匙自动开启"},
	"forbidden_book":        {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"ice_cave":              {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"memory_zone":           {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "每日免费回忆 1 次"},
	"cultivation_card":      {Category: CategoryEra, Cadence: CadenceDaily, WindowHint: "任务/铜钱卡包/开包"},

	// ── 8. 竞技与跨服战 (pvp) ───────────────────────────────────────────
	"arena":               {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"celestial_arena":     {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"holy_arena":          {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"sa_super_sport":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "每日最多 10 次"},
	"cross_server_ladder": {Category: CategoryPVP, Cadence: CadenceWeekly, WindowHint: "赛季/周常排位挑战"},
	"gods_and_demons":     {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "每日固定阵营战时段"},
	"caravan_hijack":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"world_boss":          {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "每日定时 BOSS 场次"},
	"abyss_clash":         {Category: CategoryPVP, Cadence: CadenceWindow, WindowHint: "活动开放日 5 次挑战"},
	"sa_dragon_area":      {Category: CategoryPVP, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"nine_regions":        {Category: CategoryPVP, Cadence: CadenceWeekly, WindowHint: "每周重置关卡挑战"},

	// ── 9. 限时活动与趣味 (events) ──────────────────────────────────────
	"lucky_star":         {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"travel_event":       {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"imperial_exam":      {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "乡试/会试/殿试开放时段"},
	"partner_guess":      {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"fishing":            {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"scratch_card":       {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"ask_fairy":          {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "每日免费问灵 1 次"},
	"golden_touch_stone": {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"find_immortal":      {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"five_blessings":     {Category: CategoryEvents, Cadence: CadenceDaily, WindowHint: "次日 00:05 重置"},
	"weekend_event":      {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "每周六～周日全天开放"},
	"devil_expedition":   {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "每周五～周日开放（周上限）"},
	"endless_box":        {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "宝箱狂欢周开放"},
	"fortune_box":        {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "奇缘宝藏开放期间"},
	"mystic_hunt":        {Category: CategoryEvents, Cadence: CadenceWindow, WindowHint: "仙幽猎境定时入口开放"},

	// ── 10. 系统保活 (system，置底) ─────────────────────────────────────
	"cross_keepalive": {Category: CategorySystem, Cadence: CadencePermanent, WindowHint: "常驻跨服保活（每 20s 巡检）"},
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
		cat = CategoryEvents
	case "system":
		cat = CategorySystem
	}
	return RoutineTaxonomy{
		Category:   cat,
		Cadence:    CadenceDaily,
		WindowHint: "次日 00:05 重置",
	}
}
