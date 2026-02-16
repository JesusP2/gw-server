package store

import (
	"context"
	"time"
)

// Session is a persisted auth token record shared between auth and game servers.
type Session struct {
	Token      string
	AccountID  int64
	Username   string
	ExpiresAt  time.Time
	ConsumedAt time.Time
}

// Character represents a character row stored in the shared auth DB.
type Character struct {
	ID        int64
	AccountID int64
	Name      string
	Class     int
	Faction   int
	Level     int
	MapID     int
	X, Y, Z   float32
	CreatedAt time.Time
}

// Store defines persistence operations required by the game server.
type Store interface {
	// ConsumeSession validates and marks a token as consumed (single-use).
	ConsumeSession(ctx context.Context, token string, username string) (*Session, bool, error)
	// CreateCharacter inserts a new character for an account.
	CreateCharacter(ctx context.Context, accountID int64, name string, class int, faction int) (*Character, error)
	// GetLatestCharacterByAccount fetches the newest character for an account.
	GetLatestCharacterByAccount(ctx context.Context, accountID int64) (*Character, error)
	// GetCharacterByAccountAndName fetches one character by account/name.
	GetCharacterByAccountAndName(ctx context.Context, accountID int64, name string) (*Character, error)
	Close() error
}
