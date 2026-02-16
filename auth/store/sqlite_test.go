package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func newTestSQLiteStore(t *testing.T) *SQLiteStore {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "auth_test.db")
	s, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() {
		_ = s.Close()
	})
	return s
}

func TestAccountLifecycle(t *testing.T) {
	s := newTestSQLiteStore(t)
	ctx := context.Background()

	got, err := s.GetAccountByUsername(ctx, "lotuz")
	if err != nil {
		t.Fatalf("GetAccountByUsername (missing): %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil account for missing user, got %+v", got)
	}

	created, err := s.CreateAccount(ctx, "lotuz", "hash123")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if created.ID == 0 {
		t.Fatalf("expected non-zero account id")
	}

	got, err = s.GetAccountByUsername(ctx, "lotuz")
	if err != nil {
		t.Fatalf("GetAccountByUsername: %v", err)
	}
	if got == nil {
		t.Fatalf("expected account")
	}
	if got.Username != "lotuz" || got.PasswordHash != "hash123" {
		t.Fatalf("unexpected account values: %+v", got)
	}

	if err := s.UpdateLastLogin(ctx, created.ID); err != nil {
		t.Fatalf("UpdateLastLogin: %v", err)
	}
	got, err = s.GetAccountByUsername(ctx, "lotuz")
	if err != nil {
		t.Fatalf("GetAccountByUsername after UpdateLastLogin: %v", err)
	}
	if got.LastLogin.IsZero() {
		t.Fatalf("expected non-zero LastLogin after update")
	}
}

func TestCreateAccountDuplicate(t *testing.T) {
	s := newTestSQLiteStore(t)
	ctx := context.Background()

	if _, err := s.CreateAccount(ctx, "dup", "a"); err != nil {
		t.Fatalf("initial CreateAccount: %v", err)
	}
	if _, err := s.CreateAccount(ctx, "dup", "b"); err == nil {
		t.Fatalf("expected duplicate username error")
	}
}

func TestGetCharactersByAccount(t *testing.T) {
	s := newTestSQLiteStore(t)
	ctx := context.Background()

	acc, err := s.CreateAccount(ctx, "chars", "")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO characters (account_id, name, class, faction, level, map_id, x, y, z, created_at)
		 VALUES (?, ?, 0, 1, 10, 7, 1, 2, 3, ?),
		        (?, ?, 2, 0, 20, 8, 4, 5, 6, ?)`,
		acc.ID, "Alpha", time.Now(), acc.ID, "Beta", time.Now())
	if err != nil {
		t.Fatalf("seed characters: %v", err)
	}

	chars, err := s.GetCharactersByAccount(ctx, acc.ID)
	if err != nil {
		t.Fatalf("GetCharactersByAccount: %v", err)
	}
	if len(chars) != 2 {
		t.Fatalf("characters len: got %d want 2", len(chars))
	}
	if chars[0].Name != "Alpha" || chars[1].Name != "Beta" {
		t.Fatalf("unexpected character order/names: %q, %q", chars[0].Name, chars[1].Name)
	}
}

func TestStoreSessionUpsert(t *testing.T) {
	s := newTestSQLiteStore(t)
	ctx := context.Background()

	acc1, err := s.CreateAccount(ctx, "u1", "")
	if err != nil {
		t.Fatalf("CreateAccount u1: %v", err)
	}
	acc2, err := s.CreateAccount(ctx, "u2", "")
	if err != nil {
		t.Fatalf("CreateAccount u2: %v", err)
	}

	expires1 := time.Now().Add(5 * time.Minute)
	if err := s.StoreSession(ctx, "tokenA", acc1.ID, "u1", expires1); err != nil {
		t.Fatalf("StoreSession first: %v", err)
	}

	expires2 := time.Now().Add(10 * time.Minute)
	if err := s.StoreSession(ctx, "tokenA", acc2.ID, "u2", expires2); err != nil {
		t.Fatalf("StoreSession upsert: %v", err)
	}

	var accountID int64
	var username string
	var consumedAt interface{}
	if err := s.db.QueryRowContext(ctx,
		`SELECT account_id, username, consumed_at FROM sessions WHERE token = ?`, "tokenA").
		Scan(&accountID, &username, &consumedAt); err != nil {
		t.Fatalf("query stored session: %v", err)
	}
	if accountID != acc2.ID || username != "u2" {
		t.Fatalf("upsert mismatch: account_id=%d username=%q", accountID, username)
	}
	if consumedAt != nil {
		t.Fatalf("expected consumed_at to be NULL after upsert")
	}
}

func TestCleanupExpiredSessions(t *testing.T) {
	s := newTestSQLiteStore(t)
	ctx := context.Background()

	acc, err := s.CreateAccount(ctx, "session_user", "")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if err := s.StoreSession(ctx, "tok_old", acc.ID, "session_user", time.Now().Add(-10*time.Minute)); err != nil {
		t.Fatalf("StoreSession expired: %v", err)
	}
	if err := s.StoreSession(ctx, "tok_new", acc.ID, "session_user", time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("StoreSession active: %v", err)
	}

	deleted, err := s.CleanupExpiredSessions(ctx, time.Now())
	if err != nil {
		t.Fatalf("CleanupExpiredSessions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted rows: got %d want 1", deleted)
	}

	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if count != 1 {
		t.Fatalf("remaining sessions: got %d want 1", count)
	}
}

func TestMigrationsFreshDB(t *testing.T) {
	s := newTestSQLiteStore(t)
	ctx := context.Background()

	requiredTables := []string{
		"accounts", "characters", "sessions",
		"character_stats", "character_position", "inventory_items", "equipment_slots",
		"skills", "quest_states", "kill_counters", "hotbar", "cooldowns",
		"schema_migrations",
	}

	for _, table := range requiredTables {
		var count int
		if err := s.db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).
			Scan(&count); err != nil {
			t.Fatalf("query sqlite_master table=%s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("expected table %s to exist", table)
		}
	}
}

func TestMigrationsUpgradePath(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "upgrade.db")
	legacyDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	defer legacyDB.Close()

	legacyDDL := []string{
		`CREATE TABLE accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_login TIMESTAMP
		)`,
		`CREATE TABLE characters (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL,
			name TEXT UNIQUE NOT NULL,
			class INTEGER NOT NULL DEFAULT 0,
			faction INTEGER NOT NULL DEFAULT 0,
			level INTEGER NOT NULL DEFAULT 1,
			map_id INTEGER NOT NULL DEFAULT 0,
			x REAL NOT NULL DEFAULT 0,
			y REAL NOT NULL DEFAULT 0,
			z REAL NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE sessions (
			token TEXT PRIMARY KEY,
			account_id INTEGER NOT NULL,
			username TEXT NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			consumed_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO schema_migrations(version) VALUES(1)`,
		`INSERT INTO accounts(id, username, password_hash) VALUES(1, 'legacy', '')`,
		`INSERT INTO characters(account_id, name, class, faction, level, map_id, x, y, z)
		 VALUES(1, 'LegacyHero', 2, 1, 25, 7, 1.5, 2.5, 3.5)`,
	}
	for _, stmt := range legacyDDL {
		if _, err := legacyDB.Exec(stmt); err != nil {
			t.Fatalf("legacy setup failed: %v", err)
		}
	}
	legacyDB.Close()

	s, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore upgrade: %v", err)
	}
	defer s.Close()

	ctx := context.Background()
	var statLevel int
	if err := s.db.QueryRowContext(ctx,
		`SELECT level FROM character_stats WHERE character_id=1`).
		Scan(&statLevel); err != nil {
		t.Fatalf("query character_stats backfill: %v", err)
	}
	if statLevel != 25 {
		t.Fatalf("character_stats backfill level: got %d want 25", statLevel)
	}

	var mapID int
	var x, y, z float64
	if err := s.db.QueryRowContext(ctx,
		`SELECT map_id, x, y, z FROM character_position WHERE character_id=1`).
		Scan(&mapID, &x, &y, &z); err != nil {
		t.Fatalf("query character_position backfill: %v", err)
	}
	if mapID != 7 || x != 1.5 || y != 2.5 || z != 3.5 {
		t.Fatalf("character_position backfill mismatch: map=%d pos=(%v,%v,%v)", mapID, x, y, z)
	}
}
