package store

import (
	"context"
	"time"
)

// Account represents a player account.
type Account struct {
	ID           int64
	Username     string
	PasswordHash string
	CreatedAt    time.Time
	LastLogin    time.Time
}

// Character represents a player character on an account.
type Character struct {
	ID        int64
	AccountID int64
	Name      string
	Class     int // 0=Warrior, 1=Champion, 2=Mage, 3=Priest
	Faction   int // 0=Sparta, 1=Athens
	Level     int
	MapID     int
	X, Y, Z   float32
	CreatedAt time.Time
}

// Store defines the persistence interface for the auth server.
// Implementations can use SQLite, Postgres, MySQL, or in-memory storage.
type Store interface {
	// GetAccountByUsername looks up an account by username. Returns nil if not found.
	GetAccountByUsername(ctx context.Context, username string) (*Account, error)

	// CreateAccount creates a new account and returns it with its generated ID.
	CreateAccount(ctx context.Context, username, passwordHash string) (*Account, error)

	// UpdateLastLogin updates the last_login timestamp for an account.
	UpdateLastLogin(ctx context.Context, accountID int64) error

	// GetCharactersByAccount returns all characters for the given account.
	GetCharactersByAccount(ctx context.Context, accountID int64) ([]*Character, error)

	// StoreSession persists a generated auth token for use by the game server.
	StoreSession(ctx context.Context, token string, accountID int64, username string, expiresAt time.Time) error

	// CleanupExpiredSessions deletes old sessions and returns rows removed.
	CleanupExpiredSessions(ctx context.Context, now time.Time) (int64, error)

	// Close releases any resources held by the store.
	Close() error
}
