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

type CharacterStats struct {
	CharacterID  int64
	Level        int
	HP           int
	MaxHP        int
	MP           int
	MaxMP        int
	XP           int
	NextLevelXP  int
}

type SkillState struct {
	CharacterID int64
	SkillID     int
	Level       int
}

type QuestState struct {
	CharacterID int64
	QuestID     int
	State       string
	Progress    int
	Rewarded    bool
}

type InventoryItem struct {
	CharacterID  int64
	Slot         int
	ItemID       int
	Quantity     int
	UpgradeLevel int
	Bound        bool
}

type EquipmentSlot struct {
	CharacterID  int64
	Slot         int
	ItemID       int
	UpgradeLevel int
}

// Store defines persistence operations required by the game server.
type Store interface {
	// ConsumeSession validates and marks a token as consumed (single-use).
	ConsumeSession(ctx context.Context, token string, username string) (*Session, bool, error)
	// InsertSession creates or replaces a session token (used by auth + integration harness).
	InsertSession(ctx context.Context, token string, accountID int64, username string, expiresAt time.Time) error
	// CreateCharacter inserts a new character for an account.
	CreateCharacter(ctx context.Context, accountID int64, name string, class int, faction int) (*Character, error)
	// GetLatestCharacterByAccount fetches the newest character for an account.
	GetLatestCharacterByAccount(ctx context.Context, accountID int64) (*Character, error)
	// GetCharacterByAccountAndName fetches one character by account/name.
	GetCharacterByAccountAndName(ctx context.Context, accountID int64, name string) (*Character, error)
	// UpdateCharacterPosition persists map/position state.
	UpdateCharacterPosition(ctx context.Context, characterID int64, mapID int, x, y, z float32) error
	// GetCharacterStats loads mutable combat/level state.
	GetCharacterStats(ctx context.Context, characterID int64) (*CharacterStats, error)
	// SaveCharacterStats persists mutable combat/level state.
	SaveCharacterStats(ctx context.Context, stats *CharacterStats) error
	// UpsertSkill persists per-character skill level.
	UpsertSkill(ctx context.Context, skill SkillState) error
	// UpsertQuestState persists quest progression.
	UpsertQuestState(ctx context.Context, quest QuestState) error
	// UpsertInventoryItem persists item slot state.
	UpsertInventoryItem(ctx context.Context, item InventoryItem) error
	// UpsertEquipmentSlot persists equipped item slot.
	UpsertEquipmentSlot(ctx context.Context, characterID int64, slot int, itemID int, upgradeLevel int) error
	// ListEquipmentSlots returns persisted slot/item state for bootstrap sync.
	ListEquipmentSlots(ctx context.Context, characterID int64) ([]EquipmentSlot, error)
	Close() error
}
