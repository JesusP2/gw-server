package store

import (
	"context"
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
