// Package dictionary 提供基于官方 SWF 构建的 data/gamedata.db 静态数据字典只读仓储。
//
// @author Ateng
// @since 2026-10-08
package dictionary

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"sxd-pie-ng/internal/paths"
)

var (
	// ErrNotFound 表示指定的字典数据记录未找到。
	ErrNotFound = errors.New("dictionary: entity not found")
)

// Repository 定义游戏数据字典查询仓储接口。
type Repository interface {
	GetItem(id int) (*Item, error)
	GetNPC(id int) (*NPC, error)
	// GetTownNPCIDByNPCID 按静态 NPC 编号 (NPCposition.npcid) 解析城镇 NPC 行号
	// (NPCposition.id)，即客户端 npc_info_by_npcid 请求所需的 townNPCId。
	GetTownNPCIDByNPCID(npcID int) (int, error)
	GetRoleType(id int) (*RoleType, error)
	GetMission(id int) (*Mission, error)
	GetHighestMission(sweepElite bool) (*Mission, error)
	GetHighestMissionByLevel(level int, sweepElite bool) (*Mission, error)
	GetHighestMissionByType(missionType int) (*Mission, error)
	GetHighestMissionByTypeAndLevel(level int, missionType int) (*Mission, error)
	// GetEliteMissionTowns 返回数据字典中所有存在精英副本 (MissionType=1) 的城镇/地图 ID，
	// 按该城镇内精英关卡的最低解锁值升序排列。
	GetEliteMissionTowns() ([]int, error)
	// GetEliteMissionIDs 返回所有精英副本关卡 ID (MissionType=1)，按 ID 升序。
	GetEliteMissionIDs() ([]int, error)
	GetQuestMissions(questType int, playerLevel int) ([]int, error)
	GetQuest(id int) (*Quest, error)
	GetTownNPCs(townID int) ([]int, error)
	GetQuestNPCs() (map[int]bool, error)
	GetWishpoolAward(id int) (*WishpoolAward, error)
	GetWishpoolAwards() (map[int]*WishpoolAward, error)
	GetNPCQuestAnswer(id int) (*NPCQuestAnswer, error)
	GetBeelzebubBoss(id int32) (*BeelzebubBoss, error)
	GetFaxiangPrayAward(id int32) (*FaxiangPrayAward, error)
	GetDaoyuanShopItem(id int32) (*DaoyuanShopItem, error)
	SearchItems(keyword string) ([]*Item, error)
	Close() error
}

// DaoyuanShopLister 提供道缘/VIP 商店全量商品列表查询能力，供控制面 UI 搜索与可视化配置使用。
type DaoyuanShopLister interface {
	ListDaoyuanShopItems() ([]*DaoyuanShopItem, error)
}

// WishpoolAward 表示天帝宝库/许愿池大奖条目元数据 (来源 TreasureHouseTypeData.objHouseAward)。
type WishpoolAward struct {
	ID          int    // 奖项条目 ID (1..51)
	ItemID      int    // 关联道具 ID
	ItemName    string // 道具名称
	ItemNum     int    // 奖励数量
	Description string // 描述
	Quality     int    // 档位品质: 1=珍品, 2=上品, 3=凡品
	Sort        int    // 官方展示排序 (越小越靠前)
	AwardType   int    // 奖励类型 (1=普通, 2=特殊)
	FuncID      int    // 关联功能编号 (FunctionTypeData)
}

var (
	defaultMu   sync.RWMutex
	defaultRepo Repository
	defaultOnce sync.Once
)

// SetDefault 注册进程级共享静态数据字典实例（供 protocol / routines 统一查询）。
func SetDefault(repo Repository) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultRepo = repo
}

// Default 返回进程级共享静态数据字典实例；若尚未显式注册，则懒加载 data/gamedata.db。
func Default() Repository {
	defaultMu.RLock()
	r := defaultRepo
	defaultMu.RUnlock()
	if r != nil {
		return r
	}
	defaultOnce.Do(func() {
		if repo, err := NewRepository(""); err == nil {
			defaultMu.Lock()
			if defaultRepo == nil {
				defaultRepo = repo
			} else {
				_ = repo.Close()
			}
			defaultMu.Unlock()
		}
	})
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultRepo
}

type sqliteRepository struct {
	db *sql.DB
	mu sync.RWMutex

	cacheMu          sync.RWMutex
	wishpoolCache    map[int]*WishpoolAward
	npcQuestCache    map[int]*NPCQuestAnswer
	beelzebubCache   map[int32]*BeelzebubBoss
	faxiangPrayCache map[int32]*FaxiangPrayAward
	daoyuanShopCache map[int32]*DaoyuanShopItem
}

// ResolveDatabasePath 智能探测 gamedata.db 数据库物理路径。
func ResolveDatabasePath(customPath string) (string, error) {
	if customPath != "" {
		if _, err := os.Stat(customPath); err == nil {
			return customPath, nil
		}
		return "", fmt.Errorf("dictionary: 指定的数据库文件不存在: %s", customPath)
	}

	candidates := []string{
		paths.DataFile("gamedata.db"),
		filepath.Join("data", "gamedata.db"),
		filepath.Join("..", "data", "gamedata.db"),
		filepath.Join("..", "..", "data", "gamedata.db"),
		filepath.Join("..", "..", "..", "data", "gamedata.db"),
	}

	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}

	return "", errors.New("dictionary: 未找到 gamedata.db 数据库文件，请确认已放置在 data/ 目录或运行 scripts/rebuild_dict.py 生成")
}

// NewRepository 创建并初始化 SQLite 数据字典仓储。
func NewRepository(dbPath string) (Repository, error) {
	actualPath, err := ResolveDatabasePath(dbPath)
	if err != nil {
		return nil, err
	}

	// 1. 构建只读不可变挂载连接串（免 WAL/SHM 锁文件，适配 Android/只读沙箱目录）
	dsn := fmt.Sprintf("file:%s?mode=ro&immutable=1&cache=shared", filepath.ToSlash(actualPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("dictionary: 打开 SQLite 失败: %w", err)
	}

	// 2. 验证连接连通性
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("dictionary: 连接 SQLite 失败: %w", err)
	}

	return &sqliteRepository{db: db}, nil
}

func (r *sqliteRepository) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db != nil {
		err := r.db.Close()
		r.db = nil
		return err
	}
	return nil
}

func (r *sqliteRepository) GetItem(id int) (*Item, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	query := `SELECT id, sxdname, type_id, description, quality, require_level, price, ingot FROM item WHERE id = ? LIMIT 1`
	row := r.db.QueryRow(query, id)

	var it Item
	var name sql.NullString
	var desc sql.NullString
	err := row.Scan(&it.ID, &name, &it.TypeID, &desc, &it.Quality, &it.RequireLevel, &it.Price, &it.Ingot)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询道具失败: %w", err)
	}
	it.Name = strings.TrimSpace(name.String)
	it.Description = desc.String
	return &it, nil
}

func (r *sqliteRepository) GetNPC(id int) (*NPC, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	query := `SELECT id, townid, npcid, npcname, npcx, npcy FROM NPCposition WHERE id = ? OR npcid = ? LIMIT 1`
	row := r.db.QueryRow(query, id, id)

	var n NPC
	var name sql.NullString
	err := row.Scan(&n.ID, &n.TownID, &n.NPCID, &name, &n.CoordX, &n.CoordY)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询 NPC 失败: %w", err)
	}
	n.Name = strings.TrimSpace(name.String)
	return &n, nil
}

// GetTownNPCIDByNPCID 按静态 NPC 编号解析城镇 NPC 行号。
//
// NPCposition 同时含行号 id 与静态编号 npcid，二者取值空间重叠（例如行号 107
// 是李香怡、静态编号 107 是阴阳王）。客户端 npc_info_by_npcid 传的是行号，
// 因此不能用 GetNPC 的 `id OR npcid` 模糊查询。
func (r *sqliteRepository) GetTownNPCIDByNPCID(npcID int) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var townNPCID int
	err := r.db.QueryRow(`SELECT id FROM NPCposition WHERE npcid = ? ORDER BY id ASC LIMIT 1`, npcID).Scan(&townNPCID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("dictionary: 查询城镇 NPC 失败: %w", err)
	}
	return townNPCID, nil
}

func (r *sqliteRepository) GetRoleType(id int) (*RoleType, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	query := `SELECT id, sxdname, JobId, Type, Fame, StuntId, Gender FROM roletype WHERE id = ? LIMIT 1`
	row := r.db.QueryRow(query, id)

	var role RoleType
	var name sql.NullString
	err := row.Scan(&role.ID, &name, &role.JobID, &role.Type, &role.Fame, &role.StuntID, &role.Gender)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询角色类型失败: %w", err)
	}
	role.Name = strings.TrimSpace(name.String)
	return &role, nil
}

func (r *sqliteRepository) SearchItems(keyword string) ([]*Item, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" {
		return []*Item{}, nil
	}

	query := `SELECT id, sxdname, type_id, description, quality, require_level, price, ingot FROM item WHERE sxdname LIKE ? LIMIT 50`
	rows, err := r.db.Query(query, "%"+trimmed+"%")
	if err != nil {
		return nil, fmt.Errorf("dictionary: 搜索道具失败: %w", err)
	}
	defer rows.Close()

	items := make([]*Item, 0)
	for rows.Next() {
		var it Item
		var name sql.NullString
		var desc sql.NullString
		if err := rows.Scan(&it.ID, &name, &it.TypeID, &desc, &it.Quality, &it.RequireLevel, &it.Price, &it.Ingot); err != nil {
			return nil, fmt.Errorf("dictionary: 扫描道具数据失败: %w", err)
		}
		it.Name = strings.TrimSpace(name.String)
		it.Description = desc.String
		items = append(items, &it)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dictionary: 读取道具结果集失败: %w", err)
	}

	return items, nil
}

func (r *sqliteRepository) GetMission(id int) (*Mission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	query := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters FROM Missions WHERE MissionsId = ? LIMIT 1`
	row := r.db.QueryRow(query, id)

	var m Mission
	var name sql.NullString
	var monsters sql.NullString
	var isBoss int
	err := row.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询副本关卡失败: %w", err)
	}
	m.Name = strings.TrimSpace(name.String)
	m.Monsters = monsters.String
	m.IsBoss = isBoss == 1
	return &m, nil
}

func (r *sqliteRepository) GetHighestMission(sweepElite bool) (*Mission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	query := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters FROM Missions WHERE (? OR MissionType = 0) ORDER BY MissionsId DESC LIMIT 1`
	row := r.db.QueryRow(query, sweepElite)

	var m Mission
	var name sql.NullString
	var monsters sql.NullString
	var isBoss int
	err := row.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询最高等级副本关卡失败: %w", err)
	}
	m.Name = strings.TrimSpace(name.String)
	m.Monsters = monsters.String
	m.IsBoss = isBoss == 1
	return &m, nil
}

func (r *sqliteRepository) GetHighestMissionByLevel(level int, sweepElite bool) (*Mission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if level <= 0 {
		level = 1
	}
	maxLock := level*100 + 1000
	var questLock sql.NullInt64
	qRow := r.db.QueryRow("SELECT max(Lock) FROM Quests WHERE Level <= ? AND Lock < 90000 AND Type = 1 AND Level >= 10", level)
	if qErr := qRow.Scan(&questLock); qErr == nil && questLock.Valid && questLock.Int64 > 0 {
		maxLock = int(questLock.Int64)
	}
	if level <= 1 {
		maxLock = 1020 // 确保初级新手角色至少可以锁定小竹林新手关
	}

	query := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters 
              FROM Missions 
              WHERE MissionLock <= ? AND (? OR MissionType = 0) 
              ORDER BY MissionLock DESC, MissionsId DESC 
              LIMIT 1`
	row := r.db.QueryRow(query, maxLock, sweepElite)

	var m Mission
	var name sql.NullString
	var monsters sql.NullString
	var isBoss int
	err := row.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// 若未查到，降级返回全局最低第一关
			fallbackQuery := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters 
                              FROM Missions 
                              WHERE (? OR MissionType = 0) 
                              ORDER BY MissionLock ASC, MissionsId ASC 
                              LIMIT 1`
			fbRow := r.db.QueryRow(fallbackQuery, sweepElite)
			if fbErr := fbRow.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters); fbErr != nil {
				return nil, ErrNotFound
			}
			m.Name = strings.TrimSpace(name.String)
			m.Monsters = monsters.String
			m.IsBoss = isBoss == 1
			return &m, nil
		}
		return nil, fmt.Errorf("dictionary: 按等级查询最高副本关卡失败: %w", err)
	}
	m.Name = strings.TrimSpace(name.String)
	m.Monsters = monsters.String
	m.IsBoss = isBoss == 1
	return &m, nil
}

func (r *sqliteRepository) GetHighestMissionByType(missionType int) (*Mission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	query := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters 
              FROM Missions 
              WHERE MissionType = ? 
              ORDER BY MissionsId DESC 
              LIMIT 1`
	row := r.db.QueryRow(query, missionType)

	var m Mission
	var name sql.NullString
	var monsters sql.NullString
	var isBoss int
	err := row.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询指定类型最高副本关卡失败: %w", err)
	}
	m.Name = strings.TrimSpace(name.String)
	m.Monsters = monsters.String
	m.IsBoss = isBoss == 1
	return &m, nil
}

func (r *sqliteRepository) GetHighestMissionByTypeAndLevel(level int, missionType int) (*Mission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if level <= 0 {
		level = 1
	}
	maxLock := level*100 + 1000
	var questLock sql.NullInt64
	qRow := r.db.QueryRow("SELECT max(Lock) FROM Quests WHERE Level <= ? AND Lock < 90000 AND Type = 1 AND Level >= 10", level)
	if qErr := qRow.Scan(&questLock); qErr == nil && questLock.Valid && questLock.Int64 > 0 {
		maxLock = int(questLock.Int64)
	}
	if level <= 1 {
		maxLock = 1020
	}

	query := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters 
              FROM Missions 
              WHERE MissionLock <= ? AND MissionType = ? 
              ORDER BY MissionLock DESC, MissionsId DESC 
              LIMIT 1`
	row := r.db.QueryRow(query, maxLock, missionType)

	var m Mission
	var name sql.NullString
	var monsters sql.NullString
	var isBoss int
	err := row.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// 若未查到，降级返回该类型全局最低第一关
			fallbackQuery := `SELECT MissionsId, SectionId, MissionLock, MissionPower, map, mapkey, MissionName, MissionType, isBossMission, monsters 
                              FROM Missions 
                              WHERE MissionType = ? 
                              ORDER BY MissionLock ASC, MissionsId ASC 
                              LIMIT 1`
			fbRow := r.db.QueryRow(fallbackQuery, missionType)
			if fbErr := fbRow.Scan(&m.ID, &m.SectionID, &m.MissionLock, &m.Power, &m.MapID, &m.MapKey, &name, &m.Type, &isBoss, &monsters); fbErr != nil {
				return nil, ErrNotFound
			}
			m.Name = strings.TrimSpace(name.String)
			m.Monsters = monsters.String
			m.IsBoss = isBoss == 1
			return &m, nil
		}
		return nil, fmt.Errorf("dictionary: 按等级与类型查询最高副本关卡失败: %w", err)
	}
	m.Name = strings.TrimSpace(name.String)
	m.Monsters = monsters.String
	m.IsBoss = isBoss == 1
	return &m, nil
}

// GetEliteMissionIDs 返回所有精英副本关卡 ID (MissionType=1)。
func (r *sqliteRepository) GetEliteMissionIDs() ([]int, error) {
	rows, err := r.db.Query(`SELECT DISTINCT MissionsId FROM Missions WHERE MissionType = 1 ORDER BY MissionsId`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetEliteMissionTowns 返回所有存在精英副本 (MissionType=1) 的城镇/地图 ID。
// 精英副本扫荡协议 (Mod_HeroMission_Base.start_practice) 以城镇为入口，
// 因此需要按 Missions.map 去重后逐城镇下发扫荡指令。
func (r *sqliteRepository) GetEliteMissionTowns() ([]int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return nil, errors.New("dictionary: database not connected")
	}

	rows, err := r.db.Query(`SELECT map
	                         FROM Missions
	                         WHERE MissionType = 1 AND map > 0
	                         GROUP BY map
	                         ORDER BY MIN(MissionLock) ASC, map ASC`)
	if err != nil {
		return nil, fmt.Errorf("dictionary: 查询精英副本城镇列表失败: %w", err)
	}
	defer rows.Close()

	towns := make([]int, 0, 24)
	for rows.Next() {
		var townID int
		if err := rows.Scan(&townID); err != nil {
			return nil, fmt.Errorf("dictionary: 扫描精英副本城镇失败: %w", err)
		}
		towns = append(towns, townID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dictionary: 遍历精英副本城镇失败: %w", err)
	}
	return towns, nil
}

// GetQuestMissions 根据任务类型 (1=主线, 2=支线) 及角色等级获取可挑战的任务关联关卡列表。
func (r *sqliteRepository) GetQuestMissions(questType int, playerLevel int) ([]int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return nil, errors.New("dictionary: database not connected")
	}

	if playerLevel <= 0 {
		playerLevel = 1
	}

	query := `SELECT DISTINCT MissionId FROM Quests 
              WHERE Type = ? AND Level <= ? AND MissionId > 0 
              ORDER BY Lock DESC, QuestsId DESC`
	rows, err := r.db.Query(query, questType, playerLevel)
	if err != nil {
		return nil, fmt.Errorf("dictionary: 查询任务关联关卡失败: %w", err)
	}
	defer rows.Close()

	var missions []int
	for rows.Next() {
		var mid int
		if err := rows.Scan(&mid); err == nil && mid > 0 {
			missions = append(missions, mid)
		}
	}
	return missions, nil
}

// Quest 游戏剧情与日常任务元数据。
type Quest struct {
	ID             int
	Type           int // 1=主线, 2=支线, 4=精英
	Lock           int
	Level          int
	Title          string
	BeginNPCID     int
	EndNPCID       int
	AwardExp       int64
	AwardCoins     int64
	AwardItemID    int
	TalkQuest      int
	MissionID      int
	AwardItemCount int
}

// GetQuest 根据任务编号获取任务元数据详情。
func (r *sqliteRepository) GetQuest(id int) (*Quest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return nil, errors.New("dictionary: database not connected")
	}

	query := `SELECT QuestsId, Type, Lock, Level, Title, BeginNPCId, EndNPCId, 
                     AwardExperience, AwardCoins, AwardItemId, TalkQuest, MissionId, AwardItemCount 
              FROM Quests WHERE QuestsId = ? LIMIT 1`
	row := r.db.QueryRow(query, id)

	var q Quest
	var title sql.NullString
	err := row.Scan(&q.ID, &q.Type, &q.Lock, &q.Level, &title, &q.BeginNPCID, &q.EndNPCID,
		&q.AwardExp, &q.AwardCoins, &q.AwardItemID, &q.TalkQuest, &q.MissionID, &q.AwardItemCount)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("dictionary: 查询任务详情失败: %w", err)
	}
	q.Title = strings.TrimSpace(title.String)
	return &q, nil
}

// GetTownNPCs 查询指定城镇包含的所有 NPC 编号列表。
func (r *sqliteRepository) GetTownNPCs(townID int) ([]int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return nil, errors.New("dictionary: database not connected")
	}

	query := `SELECT DISTINCT npcid FROM NPCposition WHERE townid = ? ORDER BY id ASC`
	rows, err := r.db.Query(query, townID)
	if err != nil {
		return nil, fmt.Errorf("dictionary: 查询城镇 NPC 失败: %w", err)
	}
	defer rows.Close()

	var npcs []int
	for rows.Next() {
		var nid int
		if err := rows.Scan(&nid); err == nil && nid > 0 {
			npcs = append(npcs, nid)
		}
	}
	return npcs, nil
}

// GetQuestNPCs 查询所有作为任务发起者的 NPC 编号集合。
func (r *sqliteRepository) GetQuestNPCs() (map[int]bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return nil, errors.New("dictionary: database not connected")
	}

	query := `SELECT DISTINCT BeginNPCId FROM Quests WHERE BeginNPCId > 0`
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("dictionary: 查询任务 NPC 失败: %w", err)
	}
	defer rows.Close()

	res := make(map[int]bool)
	for rows.Next() {
		var nid int
		if err := rows.Scan(&nid); err == nil && nid > 0 {
			res[nid] = true
		}
	}
	return res, nil
}

// GetWishpoolAward 查询天帝宝库/许愿池单个自选大奖信息（带内存缓存）。
func (r *sqliteRepository) GetWishpoolAward(id int) (*WishpoolAward, error) {
	all, err := r.GetWishpoolAwards()
	if err != nil {
		return nil, err
	}
	a, ok := all[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *a
	return &cp, nil
}

// GetWishpoolAwards 查询天帝宝库/许愿池全部大奖字典映射（首次查询后缓存在内存）。
func (r *sqliteRepository) GetWishpoolAwards() (map[int]*WishpoolAward, error) {
	r.cacheMu.RLock()
	cached := r.wishpoolCache
	r.cacheMu.RUnlock()
	if cached != nil {
		out := make(map[int]*WishpoolAward, len(cached))
		for k, v := range cached {
			cp := *v
			out[k] = &cp
		}
		return out, nil
	}

	r.mu.RLock()
	if r.db == nil {
		r.mu.RUnlock()
		return nil, errors.New("dictionary: database not connected")
	}
	query := `SELECT w.id, w.sxdname, w.itemnum, IFNULL(i.sxdname, ''), IFNULL(i.description, ''),
                     w.quality, w.sort, w.award_type, w.func_id
              FROM wishpoolaward w LEFT JOIN item i ON w.sxdname = i.id ORDER BY w.id ASC`
	rows, err := r.db.Query(query)
	r.mu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("dictionary: 查询全部宝库大奖失败: %w", err)
	}
	defer rows.Close()

	res := make(map[int]*WishpoolAward)
	for rows.Next() {
		var a WishpoolAward
		if err := rows.Scan(&a.ID, &a.ItemID, &a.ItemNum, &a.ItemName, &a.Description,
			&a.Quality, &a.Sort, &a.AwardType, &a.FuncID); err == nil {
			res[a.ID] = &a
		}
	}

	r.cacheMu.Lock()
	r.wishpoolCache = res
	r.cacheMu.Unlock()

	out := make(map[int]*WishpoolAward, len(res))
	for k, v := range res {
		cp := *v
		out[k] = &cp
	}
	return out, nil
}

// GetNPCQuestAnswer 查询 NPC 结交每日问答最优选项（带内存缓存）。
func (r *sqliteRepository) GetNPCQuestAnswer(id int) (*NPCQuestAnswer, error) {
	r.cacheMu.RLock()
	cached := r.npcQuestCache
	r.cacheMu.RUnlock()

	if cached == nil {
		r.mu.RLock()
		if r.db == nil {
			r.mu.RUnlock()
			return nil, errors.New("dictionary: database not connected")
		}
		rows, err := r.db.Query(`SELECT id, question, best_answer, best_award FROM NPCQuest`)
		r.mu.RUnlock()
		if err != nil {
			return nil, fmt.Errorf("dictionary: 查询 NPC 结交问答失败: %w", err)
		}
		defer rows.Close()

		m := make(map[int]*NPCQuestAnswer)
		for rows.Next() {
			var q NPCQuestAnswer
			var bestAns int
			if err := rows.Scan(&q.ID, &q.Question, &bestAns, &q.BestAward); err == nil {
				q.BestAnswer = uint8(bestAns)
				m[q.ID] = &q
			}
		}
		r.cacheMu.Lock()
		r.npcQuestCache = m
		r.cacheMu.Unlock()
		cached = m
	}

	q, ok := cached[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *q
	return &cp, nil
}

// GetBeelzebubBoss 查询魔王试炼 Boss 元数据（带内存缓存）。
func (r *sqliteRepository) GetBeelzebubBoss(id int32) (*BeelzebubBoss, error) {
	r.cacheMu.RLock()
	cached := r.beelzebubCache
	r.cacheMu.RUnlock()

	if cached == nil {
		r.mu.RLock()
		if r.db == nil {
			r.mu.RUnlock()
			return nil, errors.New("dictionary: database not connected")
		}
		rows, err := r.db.Query(`SELECT id, name, sign, level, max_times, secret FROM beelzebub_boss`)
		r.mu.RUnlock()
		if err != nil {
			return nil, fmt.Errorf("dictionary: 查询魔王试炼 Boss 表失败: %w", err)
		}
		defer rows.Close()

		m := make(map[int32]*BeelzebubBoss)
		for rows.Next() {
			var b BeelzebubBoss
			var secret int
			if err := rows.Scan(&b.ID, &b.Name, &b.Sign, &b.Level, &b.MaxTimes, &secret); err == nil {
				b.Secret = uint8(secret)
				m[b.ID] = &b
			}
		}
		r.cacheMu.Lock()
		r.beelzebubCache = m
		r.cacheMu.Unlock()
		cached = m
	}

	b, ok := cached[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *b
	return &cp, nil
}

// GetFaxiangPrayAward 查询主角法相造物佛手祈愿炼化奖励（带内存缓存）。
func (r *sqliteRepository) GetFaxiangPrayAward(id int32) (*FaxiangPrayAward, error) {
	r.cacheMu.RLock()
	cached := r.faxiangPrayCache
	r.cacheMu.RUnlock()

	if cached == nil {
		r.mu.RLock()
		if r.db == nil {
			r.mu.RUnlock()
			return nil, errors.New("dictionary: database not connected")
		}
		rows, err := r.db.Query(`SELECT id, level, item_id, item_count, cost_dao_yuan, cost_time, add_exp FROM faxiang_pray_award`)
		r.mu.RUnlock()
		if err != nil {
			return nil, fmt.Errorf("dictionary: 查询法相祈愿奖励失败: %w", err)
		}
		defer rows.Close()

		m := make(map[int32]*FaxiangPrayAward)
		for rows.Next() {
			var a FaxiangPrayAward
			if err := rows.Scan(&a.ID, &a.Level, &a.ItemID, &a.ItemCount, &a.CostDaoYuan, &a.CostTime, &a.AddExp); err == nil {
				m[a.ID] = &a
			}
		}
		r.cacheMu.Lock()
		r.faxiangPrayCache = m
		r.cacheMu.Unlock()
		cached = m
	}

	a, ok := cached[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *a
	return &cp, nil
}

// GetDaoyuanShopItem 查询道缘/精品杂货 VIP 商店商品元数据（按表主键 id，带内存缓存）。
func (r *sqliteRepository) GetDaoyuanShopItem(id int32) (*DaoyuanShopItem, error) {
	r.cacheMu.RLock()
	cached := r.daoyuanShopCache
	r.cacheMu.RUnlock()

	if cached == nil {
		r.mu.RLock()
		if r.db == nil {
			r.mu.RUnlock()
			return nil, errors.New("dictionary: database not connected")
		}
		rows, err := r.db.Query(`
			SELECT id, sign, sxdname, item_id, item_count, item_num, is_max_limit,
			       daoyuan_price, ingot_price, coin_price, need_vip, vip_item_id
			FROM daoyuanshop
		`)
		r.mu.RUnlock()
		if err != nil {
			return nil, fmt.Errorf("dictionary: 查询道缘商店表失败: %w", err)
		}
		defer rows.Close()

		m := make(map[int32]*DaoyuanShopItem)
		for rows.Next() {
			var it DaoyuanShopItem
			var isMaxLimit int
			if err := rows.Scan(
				&it.ID, &it.Sign, &it.Name, &it.ItemID, &it.ItemCount, &it.ItemNum, &isMaxLimit,
				&it.DaoYuanPrice, &it.IngotPrice, &it.CoinPrice, &it.NeedVIP, &it.VipItemID,
			); err == nil {
				it.IsMaxLimit = isMaxLimit != 0
				m[it.ID] = &it
			}
		}
		r.cacheMu.Lock()
		r.daoyuanShopCache = m
		r.cacheMu.Unlock()
		cached = m
	}

	it, ok := cached[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *it
	return &cp, nil
}

// ListDaoyuanShopItems 返回道缘/VIP 商店全部商品条目副本（按表主键 id 升序）。
func (r *sqliteRepository) ListDaoyuanShopItems() ([]*DaoyuanShopItem, error) {
	_, err := r.GetDaoyuanShopItem(-1)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	r.cacheMu.RLock()
	cached := r.daoyuanShopCache
	r.cacheMu.RUnlock()

	out := make([]*DaoyuanShopItem, 0, len(cached))
	for _, it := range cached {
		cp := *it
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// MapNameLookup 可选接口，用于从 Mapkey 表解析城镇/地图中文名称。
type MapNameLookup interface {
	GetMapName(mapID int) string
}

// GetMapName 按 mapid 查询城镇或地图中文名，未命中时返回空字符串。
func (r *sqliteRepository) GetMapName(mapID int) string {
	if mapID <= 0 {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	var name sql.NullString
	err := r.db.QueryRow(`SELECT mapname FROM Mapkey WHERE mapid = ? LIMIT 1`, mapID).Scan(&name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name.String)
}
