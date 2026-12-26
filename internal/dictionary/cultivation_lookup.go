package dictionary

import "database/sql"

// FateMeta 表示命格基础字典项（来源 gamedata.db fatetype 表）。
type FateMeta struct {
	ID      int
	Name    string
	Quality int
}

// DragonBallMeta 表示龙珠基础字典项（来源 gamedata.db DragonBall 表）。
type DragonBallMeta struct {
	ID      int
	Name    string
	Quality int
	Star    int
}

// FiveElementEquipMeta 表示五行之灵字典项（来源 gamedata.db FiveElementsEquip 表）。
type FiveElementEquipMeta struct {
	ID         int
	Name       string
	PropertyID int // 1=金 2=木 3=水 4=火 5=土
	Quality    int
}

// CultivationLookup 为角色养成与全队系统展示提供的可选字典查询接口。
type CultivationLookup interface {
	GetFateMeta(id int) (*FateMeta, error)
	GetDragonBallMeta(id int) (*DragonBallMeta, error)
	GetFiveElementEquipMeta(id int) (*FiveElementEquipMeta, error)
	GetSoulName(id int) (string, error)
}

func (r *sqliteRepository) GetFateMeta(id int) (*FateMeta, error) {
	if r == nil || r.db == nil || id <= 0 {
		return nil, sql.ErrNoRows
	}
	var m FateMeta
	err := r.db.QueryRow(`SELECT id, sxdname, COALESCE(Quality, 0) FROM fatetype WHERE id = ?`, id).
		Scan(&m.ID, &m.Name, &m.Quality)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *sqliteRepository) GetDragonBallMeta(id int) (*DragonBallMeta, error) {
	if r == nil || r.db == nil || id <= 0 {
		return nil, sql.ErrNoRows
	}
	var m DragonBallMeta
	err := r.db.QueryRow(`SELECT id, sxdname, COALESCE(quality_id, 0), COALESCE(star, 0) FROM DragonBall WHERE id = ?`, id).
		Scan(&m.ID, &m.Name, &m.Quality, &m.Star)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *sqliteRepository) GetFiveElementEquipMeta(id int) (*FiveElementEquipMeta, error) {
	if r == nil || r.db == nil || id <= 0 {
		return nil, sql.ErrNoRows
	}
	var m FiveElementEquipMeta
	err := r.db.QueryRow(`SELECT id, sxdname, COALESCE(property_id, 0), COALESCE(quality, 0) FROM FiveElementsEquip WHERE id = ?`, id).
		Scan(&m.ID, &m.Name, &m.PropertyID, &m.Quality)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *sqliteRepository) GetSoulName(id int) (string, error) {
	if r == nil || r.db == nil || id <= 0 {
		return "", sql.ErrNoRows
	}
	var name string
	if err := r.db.QueryRow(`SELECT sxdname FROM soulList WHERE id = ?`, id).Scan(&name); err != nil {
		return "", err
	}
	return name, nil
}
