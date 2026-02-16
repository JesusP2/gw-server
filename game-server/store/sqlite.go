package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS characters (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	account_id INTEGER NOT NULL REFERENCES accounts(id),
	name       TEXT UNIQUE NOT NULL,
	class      INTEGER NOT NULL DEFAULT 0,
	faction    INTEGER NOT NULL DEFAULT 0,
	level      INTEGER NOT NULL DEFAULT 1,
	map_id     INTEGER NOT NULL DEFAULT 0,
	x          REAL NOT NULL DEFAULT 0,
	y          REAL NOT NULL DEFAULT 0,
	z          REAL NOT NULL DEFAULT 0,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sessions (
	token       TEXT PRIMARY KEY,
	account_id  INTEGER NOT NULL,
	username    TEXT NOT NULL,
	expires_at  TIMESTAMP NOT NULL,
	consumed_at TIMESTAMP,
	created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_sessions_username ON sessions(username);
`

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
	if _, err := db.Exec(schema); err != nil {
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
		`SELECT id, account_id, name, class, faction, level, map_id, x, y, z, created_at
		 FROM characters
		 WHERE account_id = ? AND name = ?
		 ORDER BY id DESC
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
		`SELECT id, account_id, name, class, faction, level, map_id, x, y, z, created_at
		 FROM characters
		 WHERE account_id = ?
		 ORDER BY id DESC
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

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}
