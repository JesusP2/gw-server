package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"godswar-common/gwdb"
	_ "modernc.org/sqlite"
)

// SQLiteStore uses the same SQLite DB file as the auth server.
type SQLiteStore struct {
	db *sql.DB
}

func NewSQLiteStore(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set WAL mode: %w", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set busy_timeout: %w", err)
	}
	if err := gwdb.EnsureSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("ensure schema: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) ConsumeSession(ctx context.Context, token string, username string) (*Session, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	row := tx.QueryRowContext(ctx,
		`SELECT token, account_id, username, expires_at, consumed_at
		 FROM sessions WHERE token = ?`, token)

	sess := &Session{}
	var consumedAt sql.NullTime
	if err := row.Scan(&sess.Token, &sess.AccountID, &sess.Username, &sess.ExpiresAt, &consumedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("select session: %w", err)
	}

	if username != "" && sess.Username != username {
		return nil, false, nil
	}
	if consumedAt.Valid {
		sess.ConsumedAt = consumedAt.Time
		return nil, false, nil
	}
	if time.Now().After(sess.ExpiresAt) {
		return nil, false, nil
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE sessions
		 SET consumed_at = ?
		 WHERE token = ? AND consumed_at IS NULL`,
		time.Now(), token)
	if err != nil {
		return nil, false, fmt.Errorf("consume session: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, false, fmt.Errorf("consume rows affected: %w", err)
	}
	if n != 1 {
		return nil, false, nil
	}

	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit session consume: %w", err)
	}
	return sess, true, nil
}

func (s *SQLiteStore) InsertSession(ctx context.Context, token string, accountID int64, username string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, account_id, username, expires_at, consumed_at, created_at)
		 VALUES (?, ?, ?, ?, NULL, CURRENT_TIMESTAMP)
		 ON CONFLICT(token) DO UPDATE SET
		   account_id = excluded.account_id,
		   username = excluded.username,
		   expires_at = excluded.expires_at,
		   consumed_at = NULL,
		   created_at = CURRENT_TIMESTAMP`,
		token, accountID, username, expiresAt)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateCharacter(ctx context.Context, accountID int64, name string, class int, faction int) (*Character, error) {
	if class < 0 {
		class = 0
	}
	if class > 3 {
		class = 3
	}
	if faction < 0 {
		faction = 0
	}
	if faction > 1 {
		faction = 1
	}

	now := time.Now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO characters (account_id, name, class, faction, level, map_id, x, y, z, created_at)
		 VALUES (?, ?, ?, ?, 1, 0, 0, 0, 0, ?)`,
		accountID, name, class, faction, now)
	if err != nil {
		if isUniqueConstraint(err) {
			return nil, fmt.Errorf("character name already exists: %w", err)
		}
		return nil, fmt.Errorf("insert character: %w", err)
	}

	id, _ := res.LastInsertId()
	if _, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO character_stats(character_id, level)
		 VALUES(?, 1)`,
		id); err != nil {
		return nil, fmt.Errorf("seed character_stats: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO character_position(character_id, map_id, x, y, z)
		 VALUES(?, 0, 0, 0, 0)`,
		id); err != nil {
		return nil, fmt.Errorf("seed character_position: %w", err)
	}
	return &Character{
		ID:        id,
		AccountID: accountID,
		Name:      name,
		Class:     class,
		Faction:   faction,
		Level:     1,
		MapID:     0,
		X:         0,
		Y:         0,
		Z:         0,
		CreatedAt: now,
	}, nil
}

func (s *SQLiteStore) GetCharacterByAccountAndName(ctx context.Context, accountID int64, name string) (*Character, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT c.id, c.account_id, c.name, c.class, c.faction, c.level,
		        COALESCE(p.map_id, c.map_id), COALESCE(p.x, c.x), COALESCE(p.y, c.y), COALESCE(p.z, c.z),
		        c.created_at
		 FROM characters c
		 LEFT JOIN character_position p ON p.character_id = c.id
		 WHERE c.account_id = ? AND c.name = ?
		 ORDER BY c.id DESC
		 LIMIT 1`,
		accountID, name)

	c := &Character{}
	if err := row.Scan(&c.ID, &c.AccountID, &c.Name, &c.Class, &c.Faction,
		&c.Level, &c.MapID, &c.X, &c.Y, &c.Z, &c.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get character account=%d name=%q: %w", accountID, name, err)
	}
	return c, nil
}

func (s *SQLiteStore) GetLatestCharacterByAccount(ctx context.Context, accountID int64) (*Character, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT c.id, c.account_id, c.name, c.class, c.faction, c.level,
		        COALESCE(p.map_id, c.map_id), COALESCE(p.x, c.x), COALESCE(p.y, c.y), COALESCE(p.z, c.z),
		        c.created_at
		 FROM characters c
		 LEFT JOIN character_position p ON p.character_id = c.id
		 WHERE c.account_id = ?
		 ORDER BY c.id DESC
		 LIMIT 1`,
		accountID)

	c := &Character{}
	if err := row.Scan(&c.ID, &c.AccountID, &c.Name, &c.Class, &c.Faction,
		&c.Level, &c.MapID, &c.X, &c.Y, &c.Z, &c.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get latest character account=%d: %w", accountID, err)
	}
	return c, nil
}

func isUniqueConstraint(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint failed")
}

func (s *SQLiteStore) UpdateCharacterPosition(ctx context.Context, characterID int64, mapID int, x, y, z float32) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE characters SET map_id = ?, x = ?, y = ?, z = ? WHERE id = ?`,
		mapID, x, y, z, characterID); err != nil {
		return fmt.Errorf("update characters position: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO character_position(character_id, map_id, x, y, z, updated_at)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(character_id) DO UPDATE SET
		   map_id = excluded.map_id,
		   x = excluded.x,
		   y = excluded.y,
		   z = excluded.z,
		   updated_at = CURRENT_TIMESTAMP`,
		characterID, mapID, x, y, z); err != nil {
		return fmt.Errorf("upsert character_position: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetCharacterStats(ctx context.Context, characterID int64) (*CharacterStats, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT character_id, level, hp, max_hp, mp, max_mp, xp, next_level_xp
		 FROM character_stats
		 WHERE character_id = ?`,
		characterID)
	stats := &CharacterStats{}
	if err := row.Scan(&stats.CharacterID, &stats.Level, &stats.HP, &stats.MaxHP,
		&stats.MP, &stats.MaxMP, &stats.XP, &stats.NextLevelXP); err != nil {
		if err == sql.ErrNoRows {
			seed := &CharacterStats{
				CharacterID: characterID,
				Level:       1,
				HP:          100,
				MaxHP:       100,
				MP:          50,
				MaxMP:       50,
				XP:          0,
				NextLevelXP: 100,
			}
			if err := s.SaveCharacterStats(ctx, seed); err != nil {
				return nil, err
			}
			return seed, nil
		}
		return nil, fmt.Errorf("get character_stats: %w", err)
	}
	return stats, nil
}

func (s *SQLiteStore) SaveCharacterStats(ctx context.Context, stats *CharacterStats) error {
	if stats == nil {
		return fmt.Errorf("save character_stats: nil stats")
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO character_stats(character_id, level, hp, max_hp, mp, max_mp, xp, next_level_xp, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(character_id) DO UPDATE SET
		   level = excluded.level,
		   hp = excluded.hp,
		   max_hp = excluded.max_hp,
		   mp = excluded.mp,
		   max_mp = excluded.max_mp,
		   xp = excluded.xp,
		   next_level_xp = excluded.next_level_xp,
		   updated_at = CURRENT_TIMESTAMP`,
		stats.CharacterID, stats.Level, stats.HP, stats.MaxHP,
		stats.MP, stats.MaxMP, stats.XP, stats.NextLevelXP); err != nil {
		return fmt.Errorf("upsert character_stats: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE characters SET level = ? WHERE id = ?`,
		stats.Level, stats.CharacterID); err != nil {
		return fmt.Errorf("update characters level: %w", err)
	}
	return nil
}

func (s *SQLiteStore) UpsertSkill(ctx context.Context, skill SkillState) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO skills(character_id, skill_id, level, updated_at)
		 VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(character_id, skill_id) DO UPDATE SET
		   level = excluded.level,
		   updated_at = CURRENT_TIMESTAMP`,
		skill.CharacterID, skill.SkillID, skill.Level); err != nil {
		return fmt.Errorf("upsert skill: %w", err)
	}
	return nil
}

func (s *SQLiteStore) UpsertQuestState(ctx context.Context, quest QuestState) error {
	rewarded := 0
	if quest.Rewarded {
		rewarded = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO quest_states(character_id, quest_id, state, progress, rewarded, updated_at)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(character_id, quest_id) DO UPDATE SET
		   state = excluded.state,
		   progress = excluded.progress,
		   rewarded = excluded.rewarded,
		   updated_at = CURRENT_TIMESTAMP`,
		quest.CharacterID, quest.QuestID, quest.State, quest.Progress, rewarded); err != nil {
		return fmt.Errorf("upsert quest_state: %w", err)
	}
	return nil
}

func (s *SQLiteStore) UpsertInventoryItem(ctx context.Context, item InventoryItem) error {
	bound := 0
	if item.Bound {
		bound = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO inventory_items(character_id, slot, item_id, quantity, upgrade_level, bound, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(character_id, slot) DO UPDATE SET
		   item_id = excluded.item_id,
		   quantity = excluded.quantity,
		   upgrade_level = excluded.upgrade_level,
		   bound = excluded.bound,
		   updated_at = CURRENT_TIMESTAMP`,
		item.CharacterID, item.Slot, item.ItemID, item.Quantity, item.UpgradeLevel, bound); err != nil {
		return fmt.Errorf("upsert inventory_item: %w", err)
	}
	return nil
}

func (s *SQLiteStore) UpsertEquipmentSlot(ctx context.Context, characterID int64, slot int, itemID int, upgradeLevel int) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO equipment_slots(character_id, slot, item_id, upgrade_level, updated_at)
		 VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(character_id, slot) DO UPDATE SET
		   item_id = excluded.item_id,
		   upgrade_level = excluded.upgrade_level,
		   updated_at = CURRENT_TIMESTAMP`,
		characterID, slot, itemID, upgradeLevel); err != nil {
		return fmt.Errorf("upsert equipment_slot: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListEquipmentSlots(ctx context.Context, characterID int64) ([]EquipmentSlot, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT character_id, slot, item_id, upgrade_level
		 FROM equipment_slots
		 WHERE character_id = ?
		 ORDER BY slot ASC`,
		characterID)
	if err != nil {
		return nil, fmt.Errorf("list equipment_slots: %w", err)
	}
	defer rows.Close()

	out := make([]EquipmentSlot, 0, 16)
	for rows.Next() {
		var slot EquipmentSlot
		if err := rows.Scan(&slot.CharacterID, &slot.Slot, &slot.ItemID, &slot.UpgradeLevel); err != nil {
			return nil, fmt.Errorf("scan equipment_slots: %w", err)
		}
		out = append(out, slot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate equipment_slots: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) GetQuestProgress(ctx context.Context, characterID int64, questID int) (int, error) {
	var progress int
	if err := s.db.QueryRowContext(ctx,
		`SELECT progress FROM quest_states WHERE character_id=? AND quest_id=?`,
		characterID, questID).Scan(&progress); err != nil {
		return 0, fmt.Errorf("get quest progress: %w", err)
	}
	return progress, nil
}

func (s *SQLiteStore) GetAnyEquipmentItemID(ctx context.Context, characterID int64) (int, error) {
	var itemID int
	if err := s.db.QueryRowContext(ctx,
		`SELECT item_id FROM equipment_slots WHERE character_id=? LIMIT 1`,
		characterID).Scan(&itemID); err != nil {
		return 0, fmt.Errorf("get equipment item: %w", err)
	}
	return itemID, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}
