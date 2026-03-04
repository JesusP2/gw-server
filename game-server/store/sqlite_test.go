package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "game_store.db")
	s, err := NewSQLiteStore(path)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() {
		_ = s.Close()
	})
	return s
}

func ensureAccountsTable(t *testing.T, s *SQLiteStore) {
	t.Helper()
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS accounts (id INTEGER PRIMARY KEY, username TEXT)`); err != nil {
		t.Fatalf("create accounts table: %v", err)
	}
}

func seedAccount(t *testing.T, s *SQLiteStore, id int64, username string) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO accounts (id, username) VALUES (?, ?)`, id, username); err != nil {
		t.Fatalf("seed account: %v", err)
	}
}

func TestConsumeSessionLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ensureAccountsTable(t, s)
	seedAccount(t, s, 1, "lotuz")

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, account_id, username, expires_at, consumed_at, created_at)
		 VALUES (?, ?, ?, ?, NULL, ?)`,
		"tok1", 1, "lotuz", time.Now().Add(5*time.Minute), time.Now())
	if err != nil {
		t.Fatalf("seed session: %v", err)
	}

	sess, ok, err := s.ConsumeSession(ctx, "tok1", "lotuz")
	if err != nil {
		t.Fatalf("ConsumeSession first: %v", err)
	}
	if !ok || sess == nil {
		t.Fatalf("expected session consumption success")
	}
	if sess.AccountID != 1 || sess.Username != "lotuz" {
		t.Fatalf("session mismatch: %+v", sess)
	}

	sess, ok, err = s.ConsumeSession(ctx, "tok1", "lotuz")
	if err != nil {
		t.Fatalf("ConsumeSession second: %v", err)
	}
	if ok || sess != nil {
		t.Fatalf("token should be single-use")
	}
}

func TestConsumeSessionRejectsMismatchAndExpiry(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ensureAccountsTable(t, s)
	seedAccount(t, s, 2, "other")

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, account_id, username, expires_at, consumed_at, created_at)
		 VALUES (?, ?, ?, ?, NULL, ?)`,
		"tok_user", 2, "other", time.Now().Add(5*time.Minute), time.Now())
	if err != nil {
		t.Fatalf("seed session tok_user: %v", err)
	}
	if sess, ok, err := s.ConsumeSession(ctx, "tok_user", "wrong"); err != nil || ok || sess != nil {
		t.Fatalf("expected username mismatch rejection, got sess=%v ok=%v err=%v", sess, ok, err)
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, account_id, username, expires_at, consumed_at, created_at)
		 VALUES (?, ?, ?, ?, NULL, ?)`,
		"tok_expired", 2, "other", time.Now().Add(-1*time.Minute), time.Now())
	if err != nil {
		t.Fatalf("seed session tok_expired: %v", err)
	}
	if sess, ok, err := s.ConsumeSession(ctx, "tok_expired", "other"); err != nil || ok || sess != nil {
		t.Fatalf("expected expired rejection, got sess=%v ok=%v err=%v", sess, ok, err)
	}
}

func TestCreateCharacterAndLookups(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ensureAccountsTable(t, s)
	seedAccount(t, s, 7, "heroacc")

	c1, err := s.CreateCharacter(ctx, 7, "HeroOne", 99, 99)
	if err != nil {
		t.Fatalf("CreateCharacter c1: %v", err)
	}
	if c1.Class != 3 || c1.Faction != 1 {
		t.Fatalf("class/faction should clamp to max, got class=%d faction=%d", c1.Class, c1.Faction)
	}

	if _, err := s.CreateCharacter(ctx, 7, "HeroOne", 1, 0); err == nil {
		t.Fatalf("expected duplicate name error")
	}

	c2, err := s.CreateCharacter(ctx, 7, "HeroTwo", -5, -7)
	if err != nil {
		t.Fatalf("CreateCharacter c2: %v", err)
	}
	if c2.Class != 0 || c2.Faction != 0 {
		t.Fatalf("class/faction should clamp to min, got class=%d faction=%d", c2.Class, c2.Faction)
	}

	gotByName, err := s.GetCharacterByAccountAndName(ctx, 7, "HeroOne")
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if gotByName == nil || gotByName.Name != "HeroOne" {
		t.Fatalf("unexpected GetCharacterByAccountAndName result: %+v", gotByName)
	}

	latest, err := s.GetLatestCharacterByAccount(ctx, 7)
	if err != nil {
		t.Fatalf("GetLatestCharacterByAccount: %v", err)
	}
	if latest == nil || latest.Name != "HeroTwo" {
		t.Fatalf("latest character mismatch: %+v", latest)
	}

	missing, err := s.GetCharacterByAccountAndName(ctx, 7, "Missing")
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName missing: %v", err)
	}
	if missing != nil {
		t.Fatalf("expected nil for missing character, got %+v", missing)
	}
}

func TestCharacterPositionAndStatsPersistence(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ensureAccountsTable(t, s)
	seedAccount(t, s, 42, "stateful")

	ch, err := s.CreateCharacter(ctx, 42, "Walker", 1, 1)
	if err != nil {
		t.Fatalf("CreateCharacter: %v", err)
	}

	if err := s.UpdateCharacterPosition(ctx, ch.ID, 9, 11.5, 22.5, 33.5); err != nil {
		t.Fatalf("UpdateCharacterPosition: %v", err)
	}

	got, err := s.GetCharacterByAccountAndName(ctx, 42, "Walker")
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if got == nil {
		t.Fatalf("expected character")
	}
	if got.MapID != 9 || got.X != 11.5 || got.Y != 22.5 || got.Z != 33.5 {
		t.Fatalf("position mismatch: map=%d xyz=(%v,%v,%v)", got.MapID, got.X, got.Y, got.Z)
	}

	stats, err := s.GetCharacterStats(ctx, ch.ID)
	if err != nil {
		t.Fatalf("GetCharacterStats: %v", err)
	}
	stats.Level = 12
	stats.XP = 77
	if err := s.SaveCharacterStats(ctx, stats); err != nil {
		t.Fatalf("SaveCharacterStats: %v", err)
	}

	stats2, err := s.GetCharacterStats(ctx, ch.ID)
	if err != nil {
		t.Fatalf("GetCharacterStats second: %v", err)
	}
	if stats2.Level != 12 || stats2.XP != 77 {
		t.Fatalf("stats mismatch: %+v", stats2)
	}
}

func TestGameplayStateUpserts(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	ensureAccountsTable(t, s)
	seedAccount(t, s, 5, "gameplay")

	ch, err := s.CreateCharacter(ctx, 5, "Upserter", 0, 0)
	if err != nil {
		t.Fatalf("CreateCharacter: %v", err)
	}

	if err := s.UpsertSkill(ctx, SkillState{CharacterID: ch.ID, SkillID: 101, Level: 2}); err != nil {
		t.Fatalf("UpsertSkill: %v", err)
	}
	if err := s.UpsertQuestState(ctx, QuestState{CharacterID: ch.ID, QuestID: 77, State: "active", Progress: 3, Rewarded: true}); err != nil {
		t.Fatalf("UpsertQuestState: %v", err)
	}
	if err := s.UpsertInventoryItem(ctx, InventoryItem{CharacterID: ch.ID, Slot: 4, ItemID: 9001, Quantity: 2, UpgradeLevel: 3, Bound: true}); err != nil {
		t.Fatalf("UpsertInventoryItem: %v", err)
	}
	if err := s.UpsertEquipmentSlot(ctx, ch.ID, 2, 9001, 3); err != nil {
		t.Fatalf("UpsertEquipmentSlot: %v", err)
	}

	var skillLevel int
	if err := s.db.QueryRowContext(ctx,
		`SELECT level FROM skills WHERE character_id=? AND skill_id=?`, ch.ID, 101).
		Scan(&skillLevel); err != nil {
		t.Fatalf("query skill: %v", err)
	}
	if skillLevel != 2 {
		t.Fatalf("skill level: got %d want 2", skillLevel)
	}

	var questState string
	var questProgress int
	var rewarded int
	if err := s.db.QueryRowContext(ctx,
		`SELECT state, progress, rewarded FROM quest_states WHERE character_id=? AND quest_id=?`, ch.ID, 77).
		Scan(&questState, &questProgress, &rewarded); err != nil {
		t.Fatalf("query quest: %v", err)
	}
	if questState != "active" || questProgress != 3 || rewarded != 1 {
		t.Fatalf("quest state mismatch: state=%q progress=%d rewarded=%d", questState, questProgress, rewarded)
	}

	var invItemID, invQty, invUpgrade, invBound int
	if err := s.db.QueryRowContext(ctx,
		`SELECT item_id, quantity, upgrade_level, bound FROM inventory_items WHERE character_id=? AND slot=?`, ch.ID, 4).
		Scan(&invItemID, &invQty, &invUpgrade, &invBound); err != nil {
		t.Fatalf("query inventory: %v", err)
	}
	if invItemID != 9001 || invQty != 2 || invUpgrade != 3 || invBound != 1 {
		t.Fatalf("inventory mismatch: item=%d qty=%d up=%d bound=%d", invItemID, invQty, invUpgrade, invBound)
	}

	var equipItemID, equipUpgrade int
	if err := s.db.QueryRowContext(ctx,
		`SELECT item_id, upgrade_level FROM equipment_slots WHERE character_id=? AND slot=?`, ch.ID, 2).
		Scan(&equipItemID, &equipUpgrade); err != nil {
		t.Fatalf("query equipment: %v", err)
	}
	if equipItemID != 9001 || equipUpgrade != 3 {
		t.Fatalf("equipment mismatch: item=%d up=%d", equipItemID, equipUpgrade)
	}

	slots, err := s.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	if len(slots) != 1 {
		t.Fatalf("expected one equipment slot row, got %d", len(slots))
	}
	if slots[0].Slot != 2 || slots[0].ItemID != 9001 || slots[0].UpgradeLevel != 3 {
		t.Fatalf("equipment slot row mismatch: %+v", slots[0])
	}
}

func TestIsUniqueConstraint(t *testing.T) {
	if isUniqueConstraint(nil) {
		t.Fatalf("nil error should not be unique constraint")
	}
	if !isUniqueConstraint(assertErr("UNIQUE constraint failed: characters.name")) {
		t.Fatalf("expected unique constraint detection")
	}
	if isUniqueConstraint(assertErr("some other sqlite error")) {
		t.Fatalf("unexpected unique constraint detection")
	}
}

type assertErr string

func (e assertErr) Error() string { return string(e) }
