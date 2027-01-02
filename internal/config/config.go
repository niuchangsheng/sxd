// Package config 提供系统配置读取、YAML 反序列化、环境变量展开与参数校验。
//
// @author Ateng
// @since 2026-10-08
package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"sxd-pie-ng/internal/protocol"
)

// Config 全局顶层配置结构体
type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Log       LogConfig       `yaml:"log"`
	Accounts  []AccountConfig `yaml:"accounts"`
	Scheduler SchedulerConfig `yaml:"scheduler"`

	// schedulerNode 保留 scheduler 段的原始 YAML 节点，用于按区服做深度合并覆盖。
	// 未经过 Load 手工构造的 Config 该字段为空，EffectiveScheduler 会自动回退。
	schedulerNode *yaml.Node
}

// LogConfig 本地文件日志配置
type LogConfig struct {
	// Enabled 是否启用本地文件日志 (默认 true)
	Enabled *bool `yaml:"enabled"`
	// Dir 日志存放目录 (默认 logs)
	Dir string `yaml:"dir"`
	// File 当前活动日志文件名 (默认 sxd.log)
	File string `yaml:"file"`
	// Level 写入文件的最低日志级别: debug/info/warn/error (默认 info)
	Level string `yaml:"level"`
	// Format 输出格式: text/json (默认 text)
	Format string `yaml:"format"`
	// MaxSizeMB 单文件大小上限 (MB，默认 10)
	MaxSizeMB int `yaml:"max_size_mb"`
	// RotateInterval 时间轮转周期，如 24h/1h；设置为 "0" 可关闭时间轮转 (默认 24h)
	RotateInterval string `yaml:"rotate_interval"`
	// MaxBackups 最多保留的历史日志文件数量 (0 表示不限制，默认 10)
	MaxBackups int `yaml:"max_backups"`
	// MaxAgeDays 历史日志最长保留天数 (0 表示不限制，默认 30)
	MaxAgeDays int `yaml:"max_age_days"`
}

// IsEnabled 报告是否启用本地文件日志。
func (c LogConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// DefaultLogConfig 返回本地文件日志的默认配置。
func DefaultLogConfig() LogConfig {
	enabled := true
	return LogConfig{
		Enabled:        &enabled,
		Dir:            "logs",
		File:           "sxd.log",
		Level:          "info",
		Format:         "text",
		MaxSizeMB:      10,
		RotateInterval: "24h",
		MaxBackups:     10,
		MaxAgeDays:     30,
	}
}

// ServerConfig Web 控制台与控制面 API 服务配置
type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	// NodeName 节点可读名称（供多节点聚合控制台展示，缺省自动从配置文件名/主机名推导）
	NodeName string `yaml:"node_name,omitempty"`
	// APIToken 远程控制面 Bearer 鉴权令牌（也可通过环境变量 SXD_API_TOKEN 注入）。
	// 当 Host 非回环地址时必须设置，否则服务端 Fail-Closed 拒绝启动。
	APIToken string `yaml:"api_token,omitempty"`
	// AllowedOrigins 可选 CORS 允许来源列表；为空时允许本机与常见跨端 WebView 来源。
	AllowedOrigins []string `yaml:"allowed_origins,omitempty"`
}

// AccountConfig 平台通行证账号配置
type AccountConfig struct {
	Platform string `yaml:"platform"`
	// LoginMethod 指定该账号在平台侧的登录方式（可选："password" | "qq" | "cookie"）。
	// 留空时由控制台按平台与账号特征自动推断（如纯数字 QQ 号在心动平台按 "qq" 快捷登录展示）。
	LoginMethod string       `yaml:"login_method,omitempty"`
	Username    string       `yaml:"username"`
	Password    string       `yaml:"password"`
	Cookie      string       `yaml:"cookie,omitempty"`
	Roles       []RoleConfig `yaml:"roles"`
}

// RoleConfig 单个游戏角色配置
type RoleConfig struct {
	ServerID  string `yaml:"server_id"`
	RoleName  string `yaml:"role_name"`
	AutoLogin bool   `yaml:"auto_login"`
	// Canary 标记该角色为灰度角色：只有灰度角色会运行 scheduler.canary_routines
	// 中列出的新/高风险玩法，避免新实现首次上线影响存量业务。
	Canary     bool   `yaml:"canary"`
	ServerAddr string `yaml:"server_addr"`
	// 本服主网关认证凭据 (Mod_Player_Base 0x0000)
	Code string `yaml:"code"`
	Time int32  `yaml:"time"`
	Hash string `yaml:"hash"`
	// 跨服网关认证凭据 (Mod_StLogin_Base 0x005E)
	Time1 int32  `yaml:"time1"`
	Hash1 string `yaml:"hash1"`
}

// SchedulerConfig 任务调度器与防封配置
type SchedulerConfig struct {
	Jitter JitterConfig `yaml:"jitter"`
	Preset string       `yaml:"preset"`
	// CurrencyMode 兼容旧字段：货币消耗模式 (未配置 allowed_currencies 时生效，永不消耗元宝):
	//   - "coin_and_daoyuan" (默认): 允许消耗铜钱与道源/道缘
	//   - "coin_only": 仅允许免费操作与铜钱消耗
	CurrencyMode string `yaml:"currency_mode"`
	// AllowedCurrencies 独立可组合货币开关列表 (全局或 server_overrides 按区服覆盖，严禁包含元宝):
	//   - "coin":        金币/铜钱
	//   - "daoyuan":     道源/道缘
	//   - "yellow_jade": 黄玉牌 (限购商城·玉牌限购等)
	// 显式配置（含空列表 []）时优先于 currency_mode；省略时自动按 currency_mode 推导。
	AllowedCurrencies []string `yaml:"allowed_currencies,omitempty"`
	CronTimes    []string        `yaml:"cron_times"`
	Routines     map[string]bool `yaml:"routines"`
	// CanaryRoutines 灰度玩法清单：仅 role.canary=true 的角色会运行这些玩法。
	// 用于新功能首次上线时把爆炸半径限制在灰度角色内。
	CanaryRoutines []string      `yaml:"canary_routines"`
	Startup        StartupConfig `yaml:"startup"`
	// ServerOverrides 按区服覆盖全局调度策略。
	// 覆盖采用 YAML 深度合并语义：标量整体替换、映射逐键合并、列表整体替换。
	// 未列出的字段继承全局配置。
	ServerOverrides map[string]*ServerOverrideConfig `yaml:"server_overrides"`

	Dungeon              DungeonConfig               `yaml:"dungeon"`
	SixRealms            SixRealmsConfig             `yaml:"six_realms"`
	Pilgrimage           PilgrimageConfig            `yaml:"pilgrimage"`
	SpiritPool           SpiritPoolConfig            `yaml:"spirit_pool"`
	BeelzebubTrials      BeelzebubTrialsConfig       `yaml:"beelzebub_trials"`
	TrainingRoom         TrainingRoomConfig          `yaml:"training_room"`
	JieYuanBox           JieYuanBoxConfig            `yaml:"jieyuan_box"`
	FactionBlessing      FactionBlessingConfig       `yaml:"faction_blessing"`
	FactionWheel         FactionWheelConfig          `yaml:"faction_lucky_wheel"`
	ServerChatRoom       ServerChatRoomConfig        `yaml:"server_chat_room"`
	TreasureHouse        TreasureHouseConfig         `yaml:"treasure_house"`
	LuckyStar            LuckyStarConfig             `yaml:"lucky_star"`
	OnlineGift           OnlineGiftConfig            `yaml:"online_gift"`
	Shop                 ShopConfig                  `yaml:"shop"`
	LegacyDaoyuanShop    *ShopConfig                 `yaml:"daoyuan_shop,omitempty"`
	LegacyDaoyuanVipShop *LegacyDaoyuanVipShopConfig `yaml:"daoyuan_vip_shop,omitempty"`
	MasterPractice       MasterPracticeConfig        `yaml:"master_practice"`
	PhantomGemLottery    PhantomGemLotteryConfig     `yaml:"phantom_gem_lottery"`
	ShuilingInvitation   ShuilingInvitationConfig    `yaml:"shuiling_invitation"`
	AnniversarySignIn    AnniversarySignInConfig     `yaml:"anniversary_sign_in,omitempty"`
	ThreeWorld           ThreeWorldConfig            `yaml:"three_world"`
	WeekendPractice      WeekendPracticeConfig       `yaml:"weekend_practice"`
	TombArtifacts        TombArtifactsConfig         `yaml:"tomb_artifacts,omitempty"`
	ZhufaExpedition      ZhufaExpeditionConfig       `yaml:"zhufa_expedition,omitempty"`
	YearVote             YearVoteConfig              `yaml:"year_vote,omitempty"`
	ClearClouds          ClearCloudsConfig           `yaml:"clear_clouds,omitempty"`
	EraSuperSport        EraSuperSportConfig         `yaml:"era_super_sport,omitempty"`
	XianYiDaoZheng       XianYiDaoZhengConfig        `yaml:"xian_yi_dao_zheng,omitempty"`
	Expert               map[string]interface{}      `yaml:"expert"`
}

// PhantomGemLotteryConfig 山海幻兽·多宝山普通寻宝配置 (Mod 694)。
// 支持选择四座宝山：沧溟 (1) / 玄晖 (2) / 翠青 (3) / 灵玉 (4)，默认 灵玉。
type PhantomGemLotteryConfig struct {
	// Mountain 目标宝山：沧溟 / 玄晖 / 翠青 / 灵玉（也支持拼音 cangming/xuanhui/cuiqing/lingyu 或编号 1~4），默认 "灵玉"。
	Mountain string `yaml:"mountain"`
}

// MasterPracticeConfig 宗师修行策略配置。
//
// 官方服务端要求宗师修行阵容中所有已上阵角色 (含不可下阵的主角) 都与挑战方向同 JobId。
// 主角可通过 Mod_Library_Base.use_stunt_skill (Module 85 Action 3) 切换神器绝技，
// 绝技与职业的映射来自 get_artifact_stunt_info (Module 85 Action 5)；
// 切换成功后服务端会改写主角当前 role_id/职业。PracticeOrder 指定要依次修行的职业顺序：
// 当前方向满星后，自动切到下一个职业的已激活绝技并重整阵容。
type MasterPracticeConfig struct {
	// PracticeOrder 期望修行的职业 JobId 顺序 (如 [15, 3, 1])。
	// 当前职业累计星数满后会切换到下一个职业的神器绝技继续修行。
	// 留空时默认只修行主角当前 JobId 对应的方向。
	PracticeOrder []int32 `yaml:"practice_order"`
	// MaxStarsPerJob 单方向累计星数上限 (默认 30)。
	// 服务端返回 MAX_STARS(10) 时会立即视为满星并切换到下一职业，因此该值只是本地快速判断上限。
	MaxStarsPerJob int32 `yaml:"max_stars_per_job"`
	// MaxChallengesPerDay 每日挑战次数上限 (默认 3，线上实测宗师修行每天 3 次)。
	// 用尽后必须停止挑战；继续发送会被服务端静默丢弃并表现为 context deadline exceeded。
	MaxChallengesPerDay int32 `yaml:"max_challenges_per_day"`
	// AutoNormalizeDeploy 是否自动调整宗师修行阵容：
	// 下阵异职业伙伴、上阵同职业伙伴，使整队满足服务端同职业要求 (默认 true)。
	AutoNormalizeDeploy *bool `yaml:"auto_normalize_deploy"`
	// AllowSwitchStunt 是否允许通过切换主角神器绝技来转换职业 (默认 true)。
	// 切换绝技会改变主角当前 role_id/职业，是官方支持的职业切换途径。
	AllowSwitchStunt *bool `yaml:"allow_switch_stunt"`
	// AllowStepUp 是否在挑战后自动升阶 (默认 true)。
	AllowStepUp *bool `yaml:"allow_step_up"`
	// MaxRetriesPerStar 单个星级挑战失败后的重试次数 (默认 2)。
	MaxRetriesPerStar int `yaml:"max_retries_per_star"`
	// SwitchJobOnFailure 当前职业重试耗尽仍打不过时，是否切换到其他可修行职业 (默认 true)。
	SwitchJobOnFailure *bool `yaml:"switch_job_on_failure"`
}

// StartupConfig 多区服启动编排配置。
type StartupConfig struct {
	// TicketMinIntervalSeconds 相邻两次换票之间的最小间隔 (秒)。
	// 平台 Web 登录对同一账号存在频控，多区服换票必须串行并拉开间隔。
	TicketMinIntervalSeconds *float64 `yaml:"ticket_min_interval_seconds"`
	// TicketMaxIntervalSeconds 相邻两次换票之间的最大间隔 (秒)。
	TicketMaxIntervalSeconds *float64 `yaml:"ticket_max_interval_seconds"`
}

// TicketDelayRange 返回换票间隔的上下限。未配置时默认 2~5 秒；
// 显式配置为 0 表示关闭延迟。
func (c StartupConfig) TicketDelayRange() (time.Duration, time.Duration) {
	minSec, maxSec := 2.0, 5.0
	if c.TicketMinIntervalSeconds != nil {
		minSec = *c.TicketMinIntervalSeconds
	}
	if c.TicketMaxIntervalSeconds != nil {
		maxSec = *c.TicketMaxIntervalSeconds
	}
	if minSec < 0 {
		minSec = 0
	}
	if maxSec < 0 {
		maxSec = 0
	}
	if minSec > maxSec {
		minSec, maxSec = maxSec, minSec
	}
	return time.Duration(minSec * float64(time.Second)), time.Duration(maxSec * float64(time.Second))
}

// ServerOverrideConfig 单个区服的局部策略覆盖。
//
// 该结构在 YAML 中与 scheduler 段同构（但不应再嵌套 server_overrides）：
//
//	server_overrides:
//	  s0:
//	    routines: { treasure_house: true }
//	    treasure_house: { selection_mode: auto }
//
// 为支持任意子项覆盖，这里保留原始 YAML 节点并在 EffectiveScheduler 中做深度合并。
type ServerOverrideConfig struct {
	// Routines 玩法开关覆盖，与全局 routines 逐键合并。
	Routines map[string]bool `yaml:"routines"`

	rawNode *yaml.Node
}

// UnmarshalYAML 捕获原始节点，同时解析 routines 便于配置自检。
func (o *ServerOverrideConfig) UnmarshalYAML(node *yaml.Node) error {
	type plain struct {
		Routines map[string]bool `yaml:"routines"`
	}
	var p plain
	if err := node.Decode(&p); err != nil {
		return err
	}
	o.Routines = p.Routines
	o.rawNode = cloneYAMLNode(node)
	return nil
}

// SixRealmsConfig 六道轮回挑战与灵件配置
type SixRealmsConfig struct {
	AutoReset       bool `yaml:"auto_reset"`        // 当前道通关后是否自动消耗免费次数重置 (默认 true)
	AutoSellBlue    bool `yaml:"auto_sell_blue"`    // 挑战获胜时是否自动卖出蓝色灵件 (默认 true)
	AutoSellPurple  bool `yaml:"auto_sell_purple"`  // 挑战获胜时是否自动卖出紫色灵件 (默认 false)
	MaxFloorRetries int  `yaml:"max_floor_retries"` // 每层挑战失败最大重试次数 (每层单独计算，失败达到上限后退出)
}

// BeelzebubTrialsConfig 魔王试炼自动化策略配置
type BeelzebubTrialsConfig struct {
	// PreferBossID 优先挑战的魔王编号 (0 表示自动选择最高难度魔王)
	PreferBossID int32 `yaml:"prefer_boss_id"`
	// AutoMoralAward 是否自动领取道行等级宝箱奖励 (默认 true)
	AutoMoralAward bool `yaml:"auto_moral_award"`
	// MinLevel 开启等级门槛 (默认 70 级开放魔王试炼)
	MinLevel int `yaml:"min_level"`
}

// TrainingRoomConfig 仙界练功房挂机收益维护策略配置
type TrainingRoomConfig struct {
	// AllowRobSeat 是否允许通过战斗抢夺已满员的高星席位 (默认 false，仅使用空闲席位)
	AllowRobSeat bool `yaml:"allow_rob_seat"`
	// MaxRobAttempts 单轮巡检最多发起的席位争夺次数 (默认 1)
	MaxRobAttempts int `yaml:"max_rob_attempts"`
}

// JieYuanBoxConfig 结缘宝箱配置
type JieYuanBoxConfig struct {
	// MaxBatchSize 每批最多开启数量 (每批最多10个，默认 10)
	MaxBatchSize int `yaml:"max_batch_size"`
}

// FactionBlessingConfig 帮派祭神上香配置
type FactionBlessingConfig struct {
	// OfferingID 上香供品编号 (1 白檀香免费 / 2 苏合香30元宝 / 3 天木香90元宝)
	OfferingID int32 `yaml:"offering_id"`
	// AllowCover 剩余祝福次数高于本次上香收益时是否仍允许覆盖
	AllowCover bool `yaml:"allow_cover"`
}

// FactionWheelConfig 帮派转盘自动化配置
type FactionWheelConfig struct {
	// SellLowPillScrolls 抽到 1-5 品丹药制作卷时自动卖出。
	// 使用指针以区分“未配置”(沿用默认开启) 与显式 false。
	SellLowPillScrolls *bool `yaml:"sell_low_pill_scrolls"`
}

// ServerChatRoomConfig 全网聊天室每日发言配置。
type ServerChatRoomConfig struct {
	// EipNum 表情包编号 (默认 "1")。
	EipNum string `yaml:"eip_num"`
	// EipIndex 表情编号 (默认 "16")。
	EipIndex string `yaml:"eip_index"`
	// Message 随表情附带的文本 (默认空)。
	Message string `yaml:"message"`
	// RoomID 指定聊天室房间编号；0 表示使用列表首个房间。
	RoomID int8 `yaml:"room_id"`
}

// LuckyStarConfig 个人吉星高照自动化策略配置
type LuckyStarConfig struct {
	// MaxRerollsPerRoll 每次投掷最多逆天改运次数 (默认 9)
	MaxRerollsPerRoll int `yaml:"max_rerolls_per_roll"`
}

// OnlineGiftConfig 在线礼包与功能终结礼包策略配置
type OnlineGiftConfig struct {
	// ClaimFunctionEndGifts 是否领取功能终结礼包 (默认 true)。
	// 功能终结礼包指吉星高照、喜从天降 (龙鱼仙令/境界点)、灵脉、拜关公、聚灵等
	// 玩法达到等级上限终结后转为每日领取的补偿礼包。
	ClaimFunctionEndGifts *bool `yaml:"claim_function_end_gifts"`
	// MaxClaimsPerGift 单个终结礼包连续领取次数上限 (默认 20)。
	MaxClaimsPerGift int `yaml:"max_claims_per_gift"`
}

// TombArtifactsConfig 诸法器冢每日免费抽卡配置 (scheduler.tomb_artifacts, Mod 801)。
type TombArtifactsConfig struct {
	// DrawType 目标卡池："xun_qi"(寻器, 默认) 或 "zhao_ling"(招灵)。仅消耗每日免费次数，0 元宝。
	DrawType string `yaml:"draw_type,omitempty"`
}

// ZhufaExpeditionConfig 诸法洞天挑战配置 (scheduler.zhufa_expedition, Mod 797 Actions 1..14)。
type ZhufaExpeditionConfig struct {
	// Mode 挑战方式："auto"(默认：可斩杀则斩杀，否则正常挑战) / "quick_only"(仅斩杀) / "challenge_only"(仅正常挑战)。
	Mode string `yaml:"mode,omitempty"`
	// ClaimChest 是否尝试领取关卡宝箱 (默认 true，体力不足自动跳过，0 元宝)。
	ClaimChest *bool `yaml:"claim_chest,omitempty"`
}

// YearVoteConfig 年度票选·人气伙伴自动投票配置 (scheduler.year_vote, Mod 725)。
type YearVoteConfig struct {
	// PartnerName 目标人气伙伴名称（默认 "玲珑"，支持匹配玲珑及其飞升形态，0 元宝）。
	PartnerName string `yaml:"partner_name,omitempty"`
	// PartnerRoleID 可选显式指定候选伙伴 role_id（>0 时优先于 partner_name）。
	PartnerRoleID int32 `yaml:"partner_role_id,omitempty"`
}

// ClearCloudsConfig 拨云见日探云大奖优先级配置 (scheduler.clear_clouds, Mod 608)。
type ClearCloudsConfig struct {
	// BigAwardIDs 优先选择的探云大奖 ID 列表（留空则自动优先当前层最高解锁限量大奖，0 元宝）。
	BigAwardIDs []int32 `yaml:"big_award_ids,omitempty"`
}

// EraSuperSportConfig 戮仙易位台自动化配置 (scheduler.era_super_sport, Mod 876, 0 元宝)。
type EraSuperSportConfig struct {
	// Strategy 选对手策略："balanced"（默认稳中冲榜）/ "safe"（稳健保胜）/ "climb"（激进冲榜）。
	Strategy string `yaml:"strategy,omitempty"`
	// UseFreeRefresh 是否在无合适对手时使用每轮免费刷新次数 (最多 2 次，0 元宝)。默认 true。
	UseFreeRefresh *bool `yaml:"use_free_refresh,omitempty"`
}

// XianYiDaoZhengConfig 仙弈道争自走棋全闭环自动化配置 (scheduler.xian_yi_dao_zheng, Mod 892/893, 0 元宝)。
type XianYiDaoZhengConfig struct {
	// Mode 目标策略："auto"（默认：周分+冲境+成就/图鉴综合最大化）/ "farm_week"（稳刷周积分）/ "climb"（冲最高难度升境）/ "achievement"（定向收割天缘与图鉴成就）。
	Mode string `yaml:"mode,omitempty"`
	// MaxGamesPerRun 单次调度切片最多连打局数（默认 6；配合最低优先级 PhaseIdle、局间已就绪让路与零点避让窗，避免频繁来回切换）。
	MaxGamesPerRun int `yaml:"max_games_per_run,omitempty"`
	// TargetWeekScore 目标周积分上限（默认 10000）。
	TargetWeekScore int `yaml:"target_week_score,omitempty"`
	// PlayEndless 通关第 3 阶段后是否进入第 4 阶段无尽模式（默认 false 直接结算）。
	PlayEndless bool `yaml:"play_endless,omitempty"`
	// ContinueAfterWeekCap 周积分满 10000 后是否继续按冷却循环连打，加速冲外围等级 Lv.100、点满 54 秘籍节点、爬境界与收割成就（默认 false，开启后自动刷至满级满秘籍）。
	ContinueAfterWeekCap bool `yaml:"continue_after_week_cap,omitempty"`
	// CooldownMinutes 续打轮次之间的冷却间隔分钟数（未满级/未满秘籍默认 5 分钟，最小 1）。
	CooldownMinutes int `yaml:"cooldown_minutes,omitempty"`
	// Priority 调度优先级：支持 "idle"(1,默认空闲填充) / "low"(10) / "normal"(50) / "high"(100,集中冲榜) / "core"(300) 或 1~490 数字字符串。
	Priority string `yaml:"priority,omitempty"`
}

// ShuilingInvitationConfig 水灵邀约赠礼策略配置 (scheduler.shuiling_invitation, Mod 676)。
// 严守 0 元宝红线；支持自由配置任意非元宝可赠道具 ID 列表（按顺序优先消耗），默认留空仅观察不消耗。
type ShuilingInvitationConfig struct {
	// Items 允许赠送的好感道具 ID 列表（按配置顺序优先赠送；留空 [] 表示仅查询面板不赠礼）。
	// 常见非元宝可赠道具：1747(铜钱)、347(黄玉牌)、5323(育灵丹)、2397(鸿蒙紫气)、4099(真元)、
	// 2471(高级灵石)、3783(灵珠)、4649(大灵力符)、4519(驯养令)、1740(境界点)、1743(仙令) 等。
	Items []int32 `yaml:"items,omitempty"`
	// MaxFavorability 好感度目标上限（默认 800，4 阶满好感；达到后自动停止赠送）。
	MaxFavorability int32 `yaml:"max_favorability,omitempty"`
	// ReserveCount 通用最低保留数量（默认 0；单次赠送后余量低于保留线则跳过并顺延下一道具）。
	ReserveCount int64 `yaml:"reserve_count,omitempty"`
	// ItemReserves 按道具 ID 单独指定的最低保留数量（优先级高于 ReserveCount）。
	ItemReserves map[int32]int64 `yaml:"item_reserves,omitempty"`

	// AllowYellowJade 兼容旧版单开关配置：仅当 Items 未显式配置 (nil) 且本开关为 true 时等效于 items: [347]。
	AllowYellowJade *bool `yaml:"allow_yellow_jade,omitempty"`
	// ReserveYellowJade 兼容旧版黄玉牌保留线：当 ItemReserves[347] 未配置时作为黄玉牌的保留数量。
	ReserveYellowJade int64 `yaml:"reserve_yellow_jade,omitempty"`
}

// EffectiveShuilingItems 返回生效的水灵赠礼道具清单（去重、保序、过滤非法 ID）。
// 若显式配置了 items（包括空列表 []），严格以 items 为准；仅在 items==nil 且旧版 allow_yellow_jade=true 时兼容回退为 [347]。
func (sc SchedulerConfig) EffectiveShuilingItems() []int32 {
	if sc.ShuilingInvitation.Items != nil {
		out := make([]int32, 0, len(sc.ShuilingInvitation.Items))
		seen := make(map[int32]struct{}, len(sc.ShuilingInvitation.Items))
		for _, id := range sc.ShuilingInvitation.Items {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
		return out
	}
	if sc.ShuilingInvitation.AllowYellowJade != nil && *sc.ShuilingInvitation.AllowYellowJade {
		return []int32{347}
	}
	return nil
}

// EffectiveShuilingItemReserves 返回合并旧版 reserve_yellow_jade 后的按道具保留线映射副本。
func (sc SchedulerConfig) EffectiveShuilingItemReserves() map[int32]int64 {
	var out map[int32]int64
	if len(sc.ShuilingInvitation.ItemReserves) > 0 {
		out = make(map[int32]int64, len(sc.ShuilingInvitation.ItemReserves)+1)
		for id, v := range sc.ShuilingInvitation.ItemReserves {
			if id > 0 && v >= 0 {
				out[id] = v
			}
		}
	}
	if sc.ShuilingInvitation.ReserveYellowJade > 0 {
		if out == nil {
			out = make(map[int32]int64, 1)
		}
		if _, exists := out[347]; !exists {
			out[347] = sc.ShuilingInvitation.ReserveYellowJade
		}
	}
	return out
}

// AllowShuilingYellowJade 返回水灵邀约当前是否允许赠送黄玉牌 (347)（兼容旧调用方）。
func (sc SchedulerConfig) AllowShuilingYellowJade() bool {
	for _, id := range sc.EffectiveShuilingItems() {
		if id == 347 {
			return true
		}
	}
	return false
}


// AnniversarySignInConfig 周年签到 / 新年签到策略配置 (scheduler.anniversary_sign_in, Mod 603)。
// 严守 0 元宝红线（绝不调用元宝补签）；防误锁默认 auto_start=false，需用户手动确认或显式开启。
type AnniversarySignInConfig struct {
	// AutoStart 当尚未开启签到时，是否允许按下方 4 档配置自动调用 603/3×4 + 603/4 锁定开启（默认 false 防误锁）。
	AutoStart bool `yaml:"auto_start,omitempty"`
	// ScrapItemID 可选：累签伙伴碎片 item_id（0 表示不自动选碎片，须在前端抽屉手动选定）。
	ScrapItemID int32 `yaml:"scrap_item_id,omitempty"`
	// Tier1ItemID 第 1 档「顶级奖励 (5 次)」自选道具 ID。
	Tier1ItemID int32 `yaml:"tier1_item_id,omitempty"`
	// Tier2ItemID 第 2 档「高级奖励 (10 次)」自选道具 ID。
	Tier2ItemID int32 `yaml:"tier2_item_id,omitempty"`
	// Tier3ItemID 第 3 档「中级奖励 (15 次)」自选道具 ID。
	Tier3ItemID int32 `yaml:"tier3_item_id,omitempty"`
	// Tier4ItemID 第 4 档「初级奖励 (20 次)」自选道具 ID。
	Tier4ItemID int32 `yaml:"tier4_item_id,omitempty"`
}

// TierItemID 返回指定档位 (1~4) 配置的道具 ID。
func (c AnniversarySignInConfig) TierItemID(awardType int8) int32 {
	switch awardType {
	case 1:
		return c.Tier1ItemID
	case 2:
		return c.Tier2ItemID
	case 3:
		return c.Tier3ItemID
	case 4:
		return c.Tier4ItemID
	default:
		return 0
	}
}

// 三界修炼自动修炼优先级策略常量。
const (
	ThreeWorldModeMaxElements = "max_elements" // 自动按五行总数和最高动态重排 Top 3（默认）
	ThreeWorldModeManual      = "manual"       // 按 manual_towns 固定 3 档同步
	ThreeWorldModeOff         = "off"          // 不修改游戏内已保存的自动修炼优先级
)

// WeekendPracticeConfig 周末修炼自动挂机选伙伴策略配置 (scheduler.weekend_practice, Mod 409)。
type WeekendPracticeConfig struct {
	// PartnerNames 优先挂机的伙伴名称列表（按配置顺序，支持精确或子串匹配，如 ["仙水灵", "圣宇文拓"]）。
	PartnerNames []string `yaml:"partner_names,omitempty"`
	// PartnerRoleIDs 优先挂机的伙伴 ID 列表（兼容 player_role_id 与 game role_id，优先级高于 PartnerNames）。
	PartnerRoleIDs []int32 `yaml:"partner_role_ids,omitempty"`
	// AutoFallback 当指定伙伴不在空闲列表、已满级或有多余空房时，是否自动兜底选择等级最低的未满级空闲伙伴。
	// 若未显式配置：显式指定了 PartnerNames / PartnerRoleIDs 时默认 false（避免误升非目标伙伴）；未指定任何伙伴时默认 true。
	AutoFallback *bool `yaml:"auto_fallback,omitempty"`
}

// HasConfiguredPartners 返回是否显式配置了目标修炼伙伴（PartnerNames 或 PartnerRoleIDs 任一有效）。
func (c WeekendPracticeConfig) HasConfiguredPartners() bool {
	for _, id := range c.PartnerRoleIDs {
		if id > 0 {
			return true
		}
	}
	for _, name := range c.PartnerNames {
		if strings.TrimSpace(name) != "" {
			return true
		}
	}
	return false
}

// EffectiveAutoFallback 返回周末修炼是否开启兜底自动选未满级空闲伙伴：
//   - 若显式配置了 AutoFallback，则严格以配置为准；
//   - 若未显式配置：已配置目标伙伴时默认 false，未配置任何目标伙伴时默认 true。
func (c WeekendPracticeConfig) EffectiveAutoFallback() bool {
	if c.AutoFallback != nil {
		return *c.AutoFallback
	}
	return !c.HasConfiguredPartners()
}

// ThreeWorldConfig 三界修炼 / 人界自动修炼策略配置 (scheduler.three_world, Mod 529/531)。
// 严守 0 元宝红线（绝不调用 531/15 元宝加速）。
type ThreeWorldConfig struct {
	// AutoPriorityMode 自动修炼 3 优先级管理模式：
	//   - "max_elements"（默认）：每次调度/跨日新区域解锁时自动选出五行总数和最高的 3 座已解锁城镇并同步 531/28；
	//   - "manual"：使用 ManualTowns 指定的 1~3 座城镇顺序同步 531/28；
	//   - "off"：保持游戏内原有优先级配置不做改动。
	AutoPriorityMode string `yaml:"auto_priority_mode,omitempty"`
	// PreferElement 可选：五行总数和相同时优先偏向的单一元素（"" / "jin" / "mu" / "shui" / "huo" / "tu"）。
	PreferElement string `yaml:"prefer_element,omitempty"`
	// ManualTowns 当 auto_priority_mode="manual" 时使用的城镇 ID 优先级列表（最多 3 项，按 1/2/3 顺位）。
	ManualTowns []int32 `yaml:"manual_towns,omitempty"`
	// FallbackWhenFull 当 3 档优先城镇全部满房 (ROOM_FULL) 时，是否自动顺延尝试其余已解锁城镇中五行总和最高者（默认 true）。
	FallbackWhenFull *bool `yaml:"fallback_when_full,omitempty"`
}

// NormalizeThreeWorldMode 规范化三界修炼优先级模式。
func NormalizeThreeWorldMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ThreeWorldModeMaxElements:
		return ThreeWorldModeMaxElements, true
	case ThreeWorldModeManual:
		return ThreeWorldModeManual, true
	case ThreeWorldModeOff:
		return ThreeWorldModeOff, true
	default:
		return "", false
	}
}

// EffectiveMode 返回归一化后的三界自动修炼优先级模式。
func (c ThreeWorldConfig) EffectiveMode() string {
	if m, ok := NormalizeThreeWorldMode(c.AutoPriorityMode); ok {
		return m
	}
	return ThreeWorldModeMaxElements
}

// EffectivePreferElement 返回归一化后的五行偏向元素（"" 或 jin/mu/shui/huo/tu）。
func (c ThreeWorldConfig) EffectivePreferElement() string {
	return protocol.NormalizeThreeWorldElement(c.PreferElement)
}

// EffectiveFallbackWhenFull 返回 3 档满房时是否允许顺延尝试其他已解锁城镇（默认 true）。
func (c ThreeWorldConfig) EffectiveFallbackWhenFull() bool {
	if c.FallbackWhenFull == nil {
		return true
	}
	return *c.FallbackWhenFull
}

func validateThreeWorldConfig(prefix string, c ThreeWorldConfig) error {
	if _, ok := NormalizeThreeWorldMode(c.AutoPriorityMode); !ok {
		return fmt.Errorf("config: invalid %s.auto_priority_mode %q (支持: %s / %s / %s)",
			prefix, c.AutoPriorityMode, ThreeWorldModeMaxElements, ThreeWorldModeManual, ThreeWorldModeOff)
	}
	if strings.TrimSpace(c.PreferElement) != "" && protocol.NormalizeThreeWorldElement(c.PreferElement) == "" {
		return fmt.Errorf("config: invalid %s.prefer_element %q (支持: jin / mu / shui / huo / tu)",
			prefix, c.PreferElement)
	}
	return nil
}

// ShopConfig 通用商店自动购买配置 (scheduler.shop)。
// 运行时遍历角色有权限的全部商店页签，按统一 Items 清单叠加 currency_mode 与 0 元宝红线过滤，按库存全量购买。
type ShopConfig struct {
	// Items 统一目标道具 ID 列表（不分商店），按配置顺序优先购买。
	// 未配置 (nil) 时默认 [7089, 6192, 7298] (天魂自选包/屠魔令/神甲晶石)；
	// 显式配置 [] 表示不购买任何商品。
	Items []int32 `yaml:"items"`
}

// LegacyDaoyuanVipShopConfig 兼容旧版 scheduler.daoyuan_vip_shop (vip5_items/vip8_items) 配置结构。
type LegacyDaoyuanVipShopConfig struct {
	VIP5Items []int32 `yaml:"vip5_items"`
	VIP8Items []int32 `yaml:"vip8_items"`
}

// PilgrimageConfig 西天取经护送与打劫策略配置。
type PilgrimageConfig struct {
	// AutoRob 是否在取经巡检后自动打劫其他玩家队伍 (默认 true)
	AutoRob *bool `yaml:"auto_rob"`
	// MaxRobAttempts 单轮最多尝试打劫次数 (1-5，默认 5)
	MaxRobAttempts int `yaml:"max_rob_attempts"`
	// MaxProbeTargets 单轮最多探测的目标队伍数量 (1-50，默认 8)
	MaxProbeTargets int `yaml:"max_probe_targets"`
	// ForceSaintArea 圣域取经回退策略 (默认不配置，即自动判定):
	//   - 不配置: 自动。圣域功能已开放的角色只走圣域，圣域关闭/维护时跳过本轮；
	//     圣域功能未开放的角色回退仙界跨服/主服取经。
	//   - true: 固定圣域，圣域不可用时跳过本轮，绝不回退。
	//   - false: 总是允许回退仙界跨服/主服取经。
	ForceSaintArea *bool `yaml:"force_saint_area"`
}

// SpiritPoolConfig 粗铁淬炼池策略配置。
type SpiritPoolConfig struct {
	// RefineTarget 一键操作产出目标: xuantie=玄铁 (默认) / lingcai=灵材。
	// 两种目标均固定使用铜钱消耗, 永不消耗元宝。
	RefineTarget string `yaml:"refine_target"`
}

// TreasureAwardConfig 天帝宝库自选大奖条目
type TreasureAwardConfig struct {
	Tier   int32 `yaml:"tier"`
	ItemID int32 `yaml:"item_id"`
}

// TreasureHouseConfig 天帝宝库配置
type TreasureHouseConfig struct {
	// SelectionMode 非交互模式选奖策略:
	//   auto     - 采集账号养成进度 (法阵/龙珠/血脉/藏经阁/丹魂/圣器/兵法/混沌/幻兽) 动态计算需求分
	//   rarity   - 按道具稀有度/价值序 (默认)
	//   explicit - 使用下方指定奖励
	SelectionMode string `yaml:"selection_mode"`
	// PreferAwards 优先奖励条目 ID 列表 (按顺序匹配当前开放候选，命中即选)
	PreferAwards []int32 `yaml:"prefer_awards"`
	// Interactive 是否开启终端交互式输入自选大奖
	Interactive bool `yaml:"interactive"`
	// Awards 三档自选大奖列表
	Awards []TreasureAwardConfig `yaml:"awards"`
	// AwardIDs 简易道具ID列表，如 [50, 25, 42] 对应一、二、三档
	AwardIDs []int32 `yaml:"award_ids"`
	// 分档直接指定大奖道具ID
	Tier1ItemID int32 `yaml:"tier1_item_id"`
	Tier2ItemID int32 `yaml:"tier2_item_id"`
	Tier3ItemID int32 `yaml:"tier3_item_id"`
	// MaxDrawTimes 单次运行最大抽奖次数 (默认 10)
	MaxDrawTimes int `yaml:"max_draw_times"`
}

// ResolveSelections 解析为三档自选大奖模型
func (c TreasureHouseConfig) ResolveSelections() []protocol.TreasureAwardSelect {
	defaults := []protocol.TreasureAwardSelect{
		{TierID: 1, ItemID: 50},
		{TierID: 2, ItemID: 25},
		{TierID: 3, ItemID: 42},
	}
	if len(c.Awards) >= 3 {
		return []protocol.TreasureAwardSelect{
			{TierID: 1, ItemID: c.Awards[0].ItemID},
			{TierID: 2, ItemID: c.Awards[1].ItemID},
			{TierID: 3, ItemID: c.Awards[2].ItemID},
		}
	}
	if len(c.AwardIDs) >= 3 {
		return []protocol.TreasureAwardSelect{
			{TierID: 1, ItemID: c.AwardIDs[0]},
			{TierID: 2, ItemID: c.AwardIDs[1]},
			{TierID: 3, ItemID: c.AwardIDs[2]},
		}
	}
	if c.Tier1ItemID > 0 || c.Tier2ItemID > 0 || c.Tier3ItemID > 0 {
		t1 := c.Tier1ItemID
		if t1 <= 0 {
			t1 = 50
		}
		t2 := c.Tier2ItemID
		if t2 <= 0 {
			t2 = 25
		}
		t3 := c.Tier3ItemID
		if t3 <= 0 {
			t3 = 42
		}
		return []protocol.TreasureAwardSelect{
			{TierID: 1, ItemID: t1},
			{TierID: 2, ItemID: t2},
			{TierID: 3, ItemID: t3},
		}
	}
	return defaults
}

// QuestCycleConfig 剧情推图任务闭环配置
type QuestCycleConfig struct {
	Enabled              bool `yaml:"enabled"`
	AutoReplenishStamina bool `yaml:"auto_replenish_stamina"` // 自动吃药补充体力 (仅作用于推图)
	MaxReplenishStamina  int  `yaml:"max_replenish_stamina"`  // 单次推图最大补充体力上限 (点数，仅作用于推图；包子5/粽子10/茶叶蛋50)
	MaxReplenishTimes    int  `yaml:"max_replenish_times"`    // 兼容旧配置：单次推图最大自愈补充次数 (仅作用于推图)
}

// DungeonSweepFeatureConfig 副本关卡扫荡配置
type DungeonSweepFeatureConfig struct {
	Enabled               bool     `yaml:"enabled"`
	Pipeline              []string `yaml:"pipeline"`                // 扫荡优先级流水线: "quest_cycle" / "sweep_elite"
	PreferPracticeQuickly bool     `yaml:"prefer_practice_quickly"` // 优先使用英雄副本秒完成协议
	SellSweptItems        bool     `yaml:"sell_swept_items"`        // 扫荡精英副本后是否自动卖掉扫荡物
	AutoSellSweptItems    bool     `yaml:"auto_sell_swept_items"`   // 扫荡精英副本后是否自动卖掉扫荡物 (兼容别名)
	GlobalElite           bool     `yaml:"global_elite"`            // 全局扫荡所有精英副本 (无需进城)
}

// DungeonConfig 副本与推图自动化策略配置
type DungeonConfig struct {
	// 功能一: 剧情推图 (循环接任务/做任务/交任务直至无任务可做)
	QuestCycle QuestCycleConfig `yaml:"quest_cycle"`
	// 功能二: 关卡扫荡 (扫荡精英副本)
	Sweep DungeonSweepFeatureConfig `yaml:"sweep"`

	// 向下兼容既有顶层扁平配置字段
	Pipeline              []string `yaml:"pipeline"`
	PreferPracticeQuickly bool     `yaml:"prefer_practice_quickly"`
	AutoReplenishStamina  bool     `yaml:"auto_replenish_stamina"`
	MaxReplenishStamina   int      `yaml:"max_replenish_stamina"`
	MaxReplenishTimes     int      `yaml:"max_replenish_times"`
	SellSweptItems        bool     `yaml:"sell_swept_items"`
	AutoSellSweptItems    bool     `yaml:"auto_sell_swept_items"`
}

// JitterConfig 抖动上下限配置 (秒)
type JitterConfig struct {
	MinSeconds float64 `yaml:"min_seconds"`
	MaxSeconds float64 `yaml:"max_seconds"`
}

var envVarRegex = regexp.MustCompile(`\$\{([A-Za-z0-9_]+)(:-([^}]*))?\}`)

func expandEnv(content string) string {
	return envVarRegex.ReplaceAllStringFunc(content, func(match string) string {
		submatches := envVarRegex.FindStringSubmatch(match)
		if len(submatches) >= 2 {
			varName := submatches[1]
			val := os.Getenv(varName)
			if val != "" {
				return val
			}
			if len(submatches) >= 4 && submatches[2] != "" {
				return submatches[3]
			}
		}
		return match
	})
}

// Load 从指定路径加载并解析 YAML 配置文件，自动展开环境变量并填充默认值。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: failed to read file: %w", err)
	}
	return LoadBytes(data)
}

// LoadBytes 从原始 YAML 字节流解析并校验完整配置（支持环境变量展开与默认值填充）。
func LoadBytes(data []byte) (*Config, error) {
	expanded := expandEnv(string(data))

	// 预先填充日志默认值，使配置文件中缺省字段保持默认、显式零值仍可生效。
	cfg := Config{Log: DefaultLogConfig()}
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("config: failed to parse YAML: %w", err)
	}

	// 保留 scheduler 原始节点：区服覆盖必须基于“配置原文”合并后再套默认值，
	// 否则默认值会掩盖按区服显式设置的零值 (例如 max_* 计算字段)。
	var rawDoc struct {
		Scheduler yaml.Node `yaml:"scheduler"`
	}
	if err := yaml.Unmarshal([]byte(expanded), &rawDoc); err != nil {
		return nil, fmt.Errorf("config: failed to parse scheduler node: %w", err)
	}
	if rawDoc.Scheduler.Kind != 0 {
		cfg.schedulerNode = cloneYAMLNode(&rawDoc.Scheduler)
	}

	// 补齐并校验默认值
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Server.Port <= 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.APIToken == "" {
		if envTok := strings.TrimSpace(os.Getenv("SXD_API_TOKEN")); envTok != "" {
			cfg.Server.APIToken = envTok
		}
	}

	applySchedulerDefaults(&cfg.Scheduler)
	if _, ok := protocol.ParsePhantomGemMountain(cfg.Scheduler.PhantomGemLottery.Mountain); !ok {
		return nil, fmt.Errorf("config: invalid scheduler.phantom_gem_lottery.mountain %q (支持: 沧溟/玄晖/翠青/灵玉)",
			cfg.Scheduler.PhantomGemLottery.Mountain)
	}
	if _, ok := NormalizeCurrencyMode(cfg.Scheduler.CurrencyMode); !ok {
		return nil, fmt.Errorf("config: invalid scheduler.currency_mode %q (支持: %s / %s)",
			cfg.Scheduler.CurrencyMode, CurrencyModeCoinOnly, CurrencyModeCoinAndDaoYuan)
	}
	if cfg.Scheduler.AllowedCurrencies != nil {
		norm, err := NormalizeAllowedCurrencies(cfg.Scheduler.AllowedCurrencies)
		if err != nil {
			return nil, fmt.Errorf("config: invalid scheduler.allowed_currencies: %w", err)
		}
		cfg.Scheduler.AllowedCurrencies = norm
	}
	if err := validateShopConfig("scheduler.shop", cfg.Scheduler.Shop); err != nil {
		return nil, err
	}
	if err := validateThreeWorldConfig("scheduler.three_world", cfg.Scheduler.ThreeWorld); err != nil {
		return nil, err
	}

	// 预校验所有区服覆盖，避免运行期才发现覆盖节点非法。
	for serverID := range cfg.Scheduler.ServerOverrides {
		eff, err := cfg.EffectiveScheduler(serverID)
		if err != nil {
			return nil, fmt.Errorf("config: invalid server_overrides[%s]: %w", serverID, err)
		}
		if _, ok := protocol.ParsePhantomGemMountain(eff.PhantomGemLottery.Mountain); !ok {
			return nil, fmt.Errorf("config: invalid server_overrides[%s].phantom_gem_lottery.mountain %q (支持: 沧溟/玄晖/翠青/灵玉)",
				serverID, eff.PhantomGemLottery.Mountain)
		}
		if _, ok := NormalizeCurrencyMode(eff.CurrencyMode); !ok {
			return nil, fmt.Errorf("config: invalid server_overrides[%s].currency_mode %q (支持: %s / %s)",
				serverID, eff.CurrencyMode, CurrencyModeCoinOnly, CurrencyModeCoinAndDaoYuan)
		}
		if eff.AllowedCurrencies != nil {
			if _, err := NormalizeAllowedCurrencies(eff.AllowedCurrencies); err != nil {
				return nil, fmt.Errorf("config: invalid server_overrides[%s].allowed_currencies: %w", serverID, err)
			}
		}
		if err := validateShopConfig(
			fmt.Sprintf("server_overrides[%s].shop", serverID),
			eff.Shop,
		); err != nil {
			return nil, err
		}
		if err := validateThreeWorldConfig(
			fmt.Sprintf("server_overrides[%s].three_world", serverID),
			eff.ThreeWorld,
		); err != nil {
			return nil, err
		}
	}

	if cfg.Accounts == nil {
		cfg.Accounts = []AccountConfig{}
	}

	return &cfg, nil
}

// applySchedulerDefaults 为调度配置补齐默认值。
// Load 与 EffectiveScheduler 都会调用，因此必须保持幂等。
func applySchedulerDefaults(sc *SchedulerConfig) {
	if sc.Jitter.MinSeconds <= 0 {
		sc.Jitter.MinSeconds = 1.0
	}
	if sc.Jitter.MaxSeconds <= 0 {
		sc.Jitter.MaxSeconds = 3.0
	}
	if sc.Jitter.MinSeconds > sc.Jitter.MaxSeconds {
		sc.Jitter.MinSeconds, sc.Jitter.MaxSeconds =
			sc.Jitter.MaxSeconds, sc.Jitter.MinSeconds
	}

	if sc.Routines == nil {
		sc.Routines = make(map[string]bool)
	}

	if sc.Preset == "" {
		sc.Preset = "recommended"
	}
	if mode, ok := NormalizeCurrencyMode(sc.CurrencyMode); ok {
		sc.CurrencyMode = mode
	}
	if sc.AllowedCurrencies != nil {
		if norm, err := NormalizeAllowedCurrencies(sc.AllowedCurrencies); err == nil {
			sc.AllowedCurrencies = norm
		}
	}

	if len(sc.CronTimes) == 0 {
		sc.CronTimes = []string{
			"00:06", "06:02", "08:02", "12:00", "16:05", "18:01", "20:01", "22:01",
		}
	}

	if sc.Expert == nil {
		sc.Expert = make(map[string]interface{})
	}

	hasSubDungeon := sc.Dungeon.QuestCycle.Enabled ||
		sc.Dungeon.QuestCycle.MaxReplenishStamina > 0 ||
		sc.Dungeon.QuestCycle.MaxReplenishTimes > 0 ||
		sc.Dungeon.Sweep.Enabled ||
		sc.Dungeon.Sweep.SellSweptItems ||
		sc.Dungeon.Sweep.AutoSellSweptItems ||
		sc.Dungeon.SellSweptItems ||
		sc.Dungeon.AutoSellSweptItems ||
		len(sc.Dungeon.Sweep.Pipeline) > 0
	if len(sc.Dungeon.Pipeline) == 0 && !hasSubDungeon {
		sc.Dungeon.Pipeline = []string{
			"push_mainline",
			"push_side",
			"sweep_elite",
		}
	}
	if sc.Dungeon.SellSweptItems || sc.Dungeon.AutoSellSweptItems {
		sc.Dungeon.Sweep.SellSweptItems = true
	}
	// 默认启用秒完成
	if !sc.Dungeon.PreferPracticeQuickly {
		sc.Dungeon.PreferPracticeQuickly = true
	}
	if sc.Dungeon.MaxReplenishStamina <= 0 {
		if sc.Dungeon.MaxReplenishTimes > 0 {
			sc.Dungeon.MaxReplenishStamina = sc.Dungeon.MaxReplenishTimes * 10
		} else {
			sc.Dungeon.MaxReplenishStamina = 200
		}
	}
	if sc.Dungeon.QuestCycle.MaxReplenishStamina <= 0 {
		if sc.Dungeon.QuestCycle.MaxReplenishTimes > 0 {
			sc.Dungeon.QuestCycle.MaxReplenishStamina = sc.Dungeon.QuestCycle.MaxReplenishTimes * 10
		} else {
			sc.Dungeon.QuestCycle.MaxReplenishStamina = 200
		}
	}
	if sc.Dungeon.MaxReplenishTimes <= 0 {
		sc.Dungeon.MaxReplenishTimes = 10
	}
	// AutoReplenishStamina 默认为 true
	if !sc.Dungeon.AutoReplenishStamina {
		sc.Dungeon.AutoReplenishStamina = true
	}

	// Pilgrimage 默认开启自动打劫；仅使用免费次数，不会消耗元宝。
	if sc.Pilgrimage.AutoRob == nil {
		autoRob := true
		sc.Pilgrimage.AutoRob = &autoRob
	}
	if sc.Pilgrimage.MaxRobAttempts <= 0 {
		sc.Pilgrimage.MaxRobAttempts = 5
	}
	if sc.Pilgrimage.MaxRobAttempts > 5 {
		sc.Pilgrimage.MaxRobAttempts = 5
	}
	if sc.Pilgrimage.MaxProbeTargets <= 0 {
		sc.Pilgrimage.MaxProbeTargets = 8
	}
	if sc.Pilgrimage.MaxProbeTargets > 50 {
		sc.Pilgrimage.MaxProbeTargets = 50
	}

	// 粗铁淬炼池默认淬炼玄铁; 可显式指定 lingcai 提炼灵材。
	if sc.SpiritPool.RefineTarget == "" {
		sc.SpiritPool.RefineTarget = "xuantie"
	}

	// 多宝山普通寻宝默认选择灵玉宝山；支持 沧溟 / 玄晖 / 翠青 / 灵玉。
	if sc.PhantomGemLottery.Mountain == "" {
		sc.PhantomGemLottery.Mountain = "灵玉"
	}

	// 水灵邀约好感度目标默认 800（4 阶满好感上限），保留量不小于 0。
	if sc.ShuilingInvitation.MaxFavorability <= 0 {
		sc.ShuilingInvitation.MaxFavorability = 800
	}
	if sc.ShuilingInvitation.ReserveCount < 0 {
		sc.ShuilingInvitation.ReserveCount = 0
	}
	if sc.ShuilingInvitation.ReserveYellowJade < 0 {
		sc.ShuilingInvitation.ReserveYellowJade = 0
	}

	// 三界修炼自动修炼默认按五行总数和动态选 Top 3，且 3 档满房时允许顺延尝试其他已解锁高产区。
	if mode, ok := NormalizeThreeWorldMode(sc.ThreeWorld.AutoPriorityMode); ok {
		sc.ThreeWorld.AutoPriorityMode = mode
	}
	sc.ThreeWorld.PreferElement = protocol.NormalizeThreeWorldElement(sc.ThreeWorld.PreferElement)
	if sc.ThreeWorld.FallbackWhenFull == nil {
		fb := true
		sc.ThreeWorld.FallbackWhenFull = &fb
	}

	// 兼容旧版玩法开关名 daoyuan_shop / daoyuan_vip_shop -> shop。
	if _, hasShop := sc.Routines["shop"]; !hasShop {
		if v, ok := sc.Routines["daoyuan_shop"]; ok {
			sc.Routines["shop"] = v
		} else if v, ok := sc.Routines["daoyuan_vip_shop"]; ok {
			sc.Routines["shop"] = v
		}
	}

	// 通用商店统一购买清单默认 [7089, 6192, 7298] (天魂自选包/屠魔令/神甲晶石)。
	// 若未配置新版 shop.items 但存在旧版 daoyuan_shop / daoyuan_vip_shop，则自动迁移；
	// 显式配置 items: [] 保留为空切片以允许清空购买目标。
	if sc.Shop.Items == nil {
		if sc.LegacyDaoyuanShop != nil && sc.LegacyDaoyuanShop.Items != nil {
			sc.Shop.Items = append([]int32(nil), sc.LegacyDaoyuanShop.Items...)
		} else if sc.LegacyDaoyuanVipShop != nil &&
			(sc.LegacyDaoyuanVipShop.VIP5Items != nil || sc.LegacyDaoyuanVipShop.VIP8Items != nil) {
			merged := make([]int32, 0, len(sc.LegacyDaoyuanVipShop.VIP5Items)+len(sc.LegacyDaoyuanVipShop.VIP8Items))
			seen := make(map[int32]bool)
			for _, id := range append(append([]int32(nil), sc.LegacyDaoyuanVipShop.VIP5Items...), sc.LegacyDaoyuanVipShop.VIP8Items...) {
				if seen[id] {
					continue
				}
				seen[id] = true
				merged = append(merged, id)
			}
			sc.Shop.Items = merged
		} else {
			sc.Shop.Items = []int32{7089, 6192, 7298}
		}
	}

	// BeelzebubTrials 默认等级门槛 0 (由服务端资格检查自动决定)
	if sc.BeelzebubTrials.MinLevel < 0 {
		sc.BeelzebubTrials.MinLevel = 0
	}

	// 宗师修行: 单方向星数上限 30；每天最多挑战 3 次；默认自动整理阵容并允许升阶。
	if sc.MasterPractice.MaxStarsPerJob <= 0 {
		sc.MasterPractice.MaxStarsPerJob = 30
	}
	if sc.MasterPractice.MaxChallengesPerDay <= 0 {
		sc.MasterPractice.MaxChallengesPerDay = 3
	}
	if sc.MasterPractice.AutoNormalizeDeploy == nil {
		autoNormalize := true
		sc.MasterPractice.AutoNormalizeDeploy = &autoNormalize
	}
	if sc.MasterPractice.AllowSwitchStunt == nil {
		allowSwitchStunt := true
		sc.MasterPractice.AllowSwitchStunt = &allowSwitchStunt
	}
	if sc.MasterPractice.AllowStepUp == nil {
		allowStepUp := true
		sc.MasterPractice.AllowStepUp = &allowStepUp
	}
	if sc.MasterPractice.MaxRetriesPerStar <= 0 {
		sc.MasterPractice.MaxRetriesPerStar = 2
	}
	if sc.MasterPractice.SwitchJobOnFailure == nil {
		switchJob := true
		sc.MasterPractice.SwitchJobOnFailure = &switchJob
	}

	// 多区服换票默认串行间隔 2~5 秒；显式设置为 0 可关闭。
	if sc.Startup.TicketMinIntervalSeconds == nil && sc.Startup.TicketMaxIntervalSeconds == nil {
		minSec, maxSec := 2.0, 5.0
		sc.Startup.TicketMinIntervalSeconds = &minSec
		sc.Startup.TicketMaxIntervalSeconds = &maxSec
	} else if sc.Startup.TicketMinIntervalSeconds == nil {
		v := *sc.Startup.TicketMaxIntervalSeconds
		sc.Startup.TicketMinIntervalSeconds = &v
	} else if sc.Startup.TicketMaxIntervalSeconds == nil {
		v := *sc.Startup.TicketMinIntervalSeconds
		sc.Startup.TicketMaxIntervalSeconds = &v
	}
	if *sc.Startup.TicketMinIntervalSeconds < 0 {
		*sc.Startup.TicketMinIntervalSeconds = 0
	}
	if *sc.Startup.TicketMaxIntervalSeconds < 0 {
		*sc.Startup.TicketMaxIntervalSeconds = 0
	}
	if *sc.Startup.TicketMinIntervalSeconds > *sc.Startup.TicketMaxIntervalSeconds {
		*sc.Startup.TicketMinIntervalSeconds, *sc.Startup.TicketMaxIntervalSeconds =
			*sc.Startup.TicketMaxIntervalSeconds, *sc.Startup.TicketMinIntervalSeconds
	}
}

func validateShopConfig(prefix string, cfg ShopConfig) error {
	for _, id := range cfg.Items {
		if id <= 0 {
			return fmt.Errorf("config: invalid %s.items item_id %d (必须为正整数)", prefix, id)
		}
	}
	return nil
}

const (
	// CurrencyModeCoinAndDaoYuan 允许自动消耗铜钱与道源/道缘 (默认，永不消耗元宝)。
	CurrencyModeCoinAndDaoYuan = "coin_and_daoyuan"
	// CurrencyModeCoinOnly 仅允许免费操作与铜钱消耗，禁止一切消耗道源/道缘的行为。
	CurrencyModeCoinOnly = "coin_only"

	// 独立货币开关标准标识（均遵守 0 元宝红线，永不支持 ingot/元宝）。
	CurrencyCoin            = "coin"             // 金币 / 铜钱（道缘/VIP 商店 + 云游商店铜钱档）
	CurrencyDaoYuan         = "daoyuan"          // 道源 / 道缘（道缘/VIP 商店 + 云游商店道缘档等）
	CurrencyYellowJade      = "yellow_jade"      // 黄玉牌（限购商城·玉牌限购 Mod 2/124）
	CurrencyHonor           = "honor"            // 仙盟功勋（仙盟攻城战功勋商店 Mod 224）
	CurrencySixvsixScore    = "sixvsix_score"    // 群盟会积分（仙盟群盟会商店 Mod 258）
	CurrencyShengHun        = "sheng_hun"        // 圣魂（圣域竞技场商店 Mod 384）
	CurrencyAbyssScore      = "abyss_score"      // 界渊积分（界渊之战积分商店 Mod 818）
	CurrencyDragonCoin      = "dragon_coin"      // 龙域币（无尽龙域商店 Mod 534）
	CurrencyShanhaiStone    = "shanhai_stone"    // 山海石（山海商店 Mod 467）
	CurrencyArenaExploit    = "arena_exploit"    // 仙界荣誉（仙界竞技场荣誉商店 Mod 214）
	CurrencyUnionContribute = "union_contribute" // 仙盟/圣盟贡献（仙盟商店 Mod 193 + 圣盟商店 Mod 413）
	CurrencyQizhongCanxiang = "qizhong_canxiang" // 器冢残香（器冢商店 Mod 801）
)

// NormalizeCurrencyMode 规范化兼容货币模式（大小写不敏感，空值按默认 coin_and_daoyuan）。
func NormalizeCurrencyMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", CurrencyModeCoinAndDaoYuan:
		return CurrencyModeCoinAndDaoYuan, true
	case CurrencyModeCoinOnly:
		return CurrencyModeCoinOnly, true
	default:
		return "", false
	}
}

// NormalizeCurrencyToken 规范化单个货币标识，支持常见中英文别名；显式拒绝元宝。
func NormalizeCurrencyToken(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "coin", "coins", "gold", "tongqian", "金币", "铜钱":
		return CurrencyCoin, nil
	case "daoyuan", "dao_yuan", "道源", "道缘":
		return CurrencyDaoYuan, nil
	case "yellow_jade", "yellowjade", "yupai", "yu_pai", "huangyupai", "huang_yu_pai", "黄玉牌", "玉牌":
		return CurrencyYellowJade, nil
	case "honor", "merit", "gongxun", "faction_honor", "union_honor", "功勋", "仙盟功勋":
		return CurrencyHonor, nil
	case "sixvsix_score", "sixvsix", "union_sixvsix", "qunmenghui", "qunmenghui_score", "群盟会", "群盟会积分":
		return CurrencySixvsixScore, nil
	case "sheng_hun", "shenghun", "sa_super_sport", "圣魂", "圣域竞技场":
		return CurrencyShengHun, nil
	case "abyss_score", "abyss", "jieyuan", "界渊", "界渊积分":
		return CurrencyAbyssScore, nil
	case "dragon_coin", "dragoncoin", "dragon", "longyubi", "龙域币", "无尽龙域":
		return CurrencyDragonCoin, nil
	case "shanhai_stone", "shanhai", "shanhaishi", "山海石", "山海商店":
		return CurrencyShanhaiStone, nil
	case "arena_exploit", "exploit", "st_arena", "仙界荣誉", "荣誉", "战功":
		return CurrencyArenaExploit, nil
	case "union_contribute", "contribute", "union_contrib", "gongxian", "仙盟贡献", "圣盟贡献", "贡献":
		return CurrencyUnionContribute, nil
	case "qizhong_canxiang", "qizhong", "canxiang", "tomb_artifacts", "器冢残香", "器冢商店", "残香":
		return CurrencyQizhongCanxiang, nil
	case "ingot", "yuanbao", "元宝":
		return "", fmt.Errorf("0 元宝红线：禁止在 allowed_currencies 中启用元宝 (%q)", raw)
	default:
		return "", fmt.Errorf("不支持的货币类型 %q (支持: %s / %s / %s / %s / %s / %s / %s / %s / %s / %s / %s)",
			raw, CurrencyCoin, CurrencyDaoYuan, CurrencyYellowJade, CurrencyHonor, CurrencySixvsixScore,
			CurrencyShengHun, CurrencyAbyssScore, CurrencyDragonCoin, CurrencyShanhaiStone, CurrencyArenaExploit, CurrencyUnionContribute)
	}
}

// NormalizeAllowedCurrencies 校验、规范化并去重货币组合列表。
func NormalizeAllowedCurrencies(raw []string) ([]string, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		tok, err := NormalizeCurrencyToken(item)
		if err != nil {
			return nil, err
		}
		if !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}
	return out, nil
}

// EffectiveCurrencies 返回当前调度配置实际生效的允许货币列表。
// 优先使用显式配置的 allowed_currencies（含空列表 []）；省略时自动兼容旧版 currency_mode。
func (sc SchedulerConfig) EffectiveCurrencies() []string {
	if sc.AllowedCurrencies != nil {
		norm, err := NormalizeAllowedCurrencies(sc.AllowedCurrencies)
		if err == nil {
			return norm
		}
		return []string{}
	}
	mode, ok := NormalizeCurrencyMode(sc.CurrencyMode)
	if ok && mode == CurrencyModeCoinOnly {
		return []string{CurrencyCoin}
	}
	return []string{CurrencyCoin, CurrencyDaoYuan}
}

// AllowCurrency 判断当前调度配置是否允许消耗指定标准货币。
func (sc SchedulerConfig) AllowCurrency(code string) bool {
	want, err := NormalizeCurrencyToken(code)
	if err != nil {
		return false
	}
	for _, c := range sc.EffectiveCurrencies() {
		if c == want {
			return true
		}
	}
	return false
}

// AllowCoin 返回当前调度配置是否允许消耗金币/铜钱。
func (sc SchedulerConfig) AllowCoin() bool {
	return sc.AllowCurrency(CurrencyCoin)
}

// AllowDaoYuan 返回当前调度配置是否允许消耗道源/道缘。
func (sc SchedulerConfig) AllowDaoYuan() bool {
	return sc.AllowCurrency(CurrencyDaoYuan)
}

// AllowYellowJade 返回当前调度配置是否允许消耗黄玉牌。
func (sc SchedulerConfig) AllowYellowJade() bool {
	return sc.AllowCurrency(CurrencyYellowJade)
}

// AllowHonor 返回当前调度配置是否允许消耗仙盟功勋。
func (sc SchedulerConfig) AllowHonor() bool {
	return sc.AllowCurrency(CurrencyHonor)
}

// AllowSixvsixScore 返回当前调度配置是否允许消耗群盟会积分。
func (sc SchedulerConfig) AllowSixvsixScore() bool {
	return sc.AllowCurrency(CurrencySixvsixScore)
}

// AllowShengHun 返回当前调度配置是否允许消耗圣魂（圣域竞技场商店）。
func (sc SchedulerConfig) AllowShengHun() bool {
	return sc.AllowCurrency(CurrencyShengHun)
}

// AllowAbyssScore 返回当前调度配置是否允许消耗界渊积分（界渊之战积分商店）。
func (sc SchedulerConfig) AllowAbyssScore() bool {
	return sc.AllowCurrency(CurrencyAbyssScore)
}

// AllowDragonCoin 返回当前调度配置是否允许消耗龙域币（无尽龙域商店）。
func (sc SchedulerConfig) AllowDragonCoin() bool {
	return sc.AllowCurrency(CurrencyDragonCoin)
}

// AllowShanhaiStone 返回当前调度配置是否允许消耗山海石（山海商店）。
func (sc SchedulerConfig) AllowShanhaiStone() bool {
	return sc.AllowCurrency(CurrencyShanhaiStone)
}

// AllowArenaExploit 返回当前调度配置是否允许消耗仙界荣誉（仙界竞技场荣誉商店）。
func (sc SchedulerConfig) AllowArenaExploit() bool {
	return sc.AllowCurrency(CurrencyArenaExploit)
}

// AllowUnionContribute 返回当前调度配置是否允许消耗仙盟/圣盟贡献（仙盟商店与圣盟商店）。
func (sc SchedulerConfig) AllowUnionContribute() bool {
	return sc.AllowCurrency(CurrencyUnionContribute)
}

// AllowQizhongCanxiang 返回当前调度配置是否允许消耗器冢残香（器冢商店 Mod 801）。
func (sc SchedulerConfig) AllowQizhongCanxiang() bool {
	return sc.AllowCurrency(CurrencyQizhongCanxiang)
}
