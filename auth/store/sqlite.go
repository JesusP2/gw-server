package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"godswar-common/gwdb"
	_ "modernc.org/sqlite"
)

// SQLiteStore implements Store using SQLite via modernc.org/sqlite (pure Go).
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore opens (or creates) a SQLite database at the given path
// and ensures the schema is up to date.
func NewSQLiteStore(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}

	// Enable WAL mode for better concurrent read performance.
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set WAL mode: %w", err)
	}

	if err := gwdb.EnsureSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("ensure schema: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) GetAccountByUsername(ctx context.Context, username string) (*Account, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at, last_login FROM accounts WHERE username = ?`,
		username)

	a := &Account{}
	var lastLogin sql.NullTime
	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt, &lastLogin)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get account %q: %w", username, err)
	}
	if lastLogin.Valid {
		a.LastLogin = lastLogin.Time
	}
	return a, nil
}

func (s *SQLiteStore) CreateAccount(ctx context.Context, username, passwordHash string) (*Account, error) {
	now := time.Now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO accounts (username, password_hash, created_at) VALUES (?, ?, ?)`,
		username, passwordHash, now)
	if err != nil {
		return nil, fmt.Errorf("create account %q: %w", username, err)
	}
	id, _ := res.LastInsertId()
	return &Account{
		ID:           id,
		Username:     username,
		PasswordHash: passwordHash,
		CreatedAt:    now,
	}, nil
}

func (s *SQLiteStore) UpdateLastLogin(ctx context.Context, accountID int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE accounts SET last_login = ? WHERE id = ?`,
		time.Now(), accountID)
	if err != nil {
		return fmt.Errorf("update last_login for %d: %w", accountID, err)
	}
	return nil
}

func (s *SQLiteStore) GetCharactersByAccount(ctx context.Context, accountID int64) ([]*Character, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, account_id, name, class, faction, level, map_id, x, y, z, created_at
		 FROM characters WHERE account_id = ? ORDER BY id`,
		accountID)
	if err != nil {
		return nil, fmt.Errorf("get characters for account %d: %w", accountID, err)
	}
	defer rows.Close()

	var chars []*Character
	for rows.Next() {
		c := &Character{}
		if err := rows.Scan(&c.ID, &c.AccountID, &c.Name, &c.Class, &c.Faction,
			&c.Level, &c.MapID, &c.X, &c.Y, &c.Z, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan character: %w", err)
		}
		chars = append(chars, c)
	}
	return chars, rows.Err()
}

func (s *SQLiteStore) StoreSession(ctx context.Context, token string, accountID int64, username string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, account_id, username, expires_at, consumed_at, created_at)
		 VALUES (?, ?, ?, ?, NULL, ?)
		 ON CONFLICT(token) DO UPDATE SET
		   account_id = excluded.account_id,
		   username = excluded.username,
		   expires_at = excluded.expires_at,
		   consumed_at = NULL,
		   created_at = excluded.created_at`,
		token, accountID, username, expiresAt, time.Now())
	if err != nil {
		return fmt.Errorf("store session token for account %d: %w", accountID, err)
	}
	return nil
}

func (s *SQLiteStore) CleanupExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at < ?`,
		now)
	if err != nil {
		return 0, fmt.Errorf("cleanup expired sessions: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("cleanup rows affected: %w", err)
	}
	return rows, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}
