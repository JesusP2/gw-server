package gwdb

import (
	"database/sql"
	"fmt"
)

const LatestSchemaVersion = 5

type migration struct {
	version int
	steps   []string
}

var migrations = []migration{
	{
		version: 1,
		steps: []string{
			`CREATE TABLE IF NOT EXISTS accounts (
				id            INTEGER PRIMARY KEY AUTOINCREMENT,
				username      TEXT UNIQUE NOT NULL,
				password_hash TEXT NOT NULL DEFAULT '',
				created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				last_login    TIMESTAMP
			)`,
			`CREATE TABLE IF NOT EXISTS characters (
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
			)`,
			`CREATE TABLE IF NOT EXISTS sessions (
				token       TEXT PRIMARY KEY,
				account_id  INTEGER NOT NULL REFERENCES accounts(id),
				username    TEXT NOT NULL,
				expires_at  TIMESTAMP NOT NULL,
				consumed_at TIMESTAMP,
				created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at)`,
			`CREATE INDEX IF NOT EXISTS idx_sessions_username ON sessions(username)`,
			`CREATE INDEX IF NOT EXISTS idx_characters_account_id ON characters(account_id)`,
			`CREATE INDEX IF NOT EXISTS idx_characters_name ON characters(name)`,
		},
	},
	{
		version: 2,
		steps: []string{
			`CREATE TABLE IF NOT EXISTS character_stats (
				character_id   INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
				level          INTEGER NOT NULL DEFAULT 1,
				hp             INTEGER NOT NULL DEFAULT 100,
				max_hp         INTEGER NOT NULL DEFAULT 100,
				mp             INTEGER NOT NULL DEFAULT 50,
				max_mp         INTEGER NOT NULL DEFAULT 50,
				xp             INTEGER NOT NULL DEFAULT 0,
				next_level_xp  INTEGER NOT NULL DEFAULT 100,
				updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE TABLE IF NOT EXISTS character_position (
				character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
				map_id       INTEGER NOT NULL DEFAULT 0,
				x            REAL NOT NULL DEFAULT 0,
				y            REAL NOT NULL DEFAULT 0,
				z            REAL NOT NULL DEFAULT 0,
				updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE TABLE IF NOT EXISTS inventory_items (
				id            INTEGER PRIMARY KEY AUTOINCREMENT,
				character_id  INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				slot          INTEGER NOT NULL,
				item_id       INTEGER NOT NULL,
				quantity      INTEGER NOT NULL DEFAULT 1,
				upgrade_level INTEGER NOT NULL DEFAULT 0,
				bound         INTEGER NOT NULL DEFAULT 0,
				updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE(character_id, slot)
			)`,
			`CREATE TABLE IF NOT EXISTS equipment_slots (
				character_id  INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				slot          INTEGER NOT NULL,
				item_id       INTEGER NOT NULL DEFAULT 0,
				upgrade_level INTEGER NOT NULL DEFAULT 0,
				updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY(character_id, slot)
			)`,
			`CREATE TABLE IF NOT EXISTS skills (
				character_id   INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				skill_id       INTEGER NOT NULL,
				level          INTEGER NOT NULL DEFAULT 1,
				last_used_at   TIMESTAMP,
				cooldown_until TIMESTAMP,
				updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY(character_id, skill_id)
			)`,
			`CREATE TABLE IF NOT EXISTS quest_states (
				character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				quest_id     INTEGER NOT NULL,
				state        TEXT NOT NULL DEFAULT 'available',
				progress     INTEGER NOT NULL DEFAULT 0,
				rewarded     INTEGER NOT NULL DEFAULT 0,
				updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY(character_id, quest_id)
			)`,
			`CREATE TABLE IF NOT EXISTS kill_counters (
				character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				mob_id       INTEGER NOT NULL,
				kills        INTEGER NOT NULL DEFAULT 0,
				updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY(character_id, mob_id)
			)`,
			`CREATE TABLE IF NOT EXISTS hotbar (
				character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				slot         INTEGER NOT NULL,
				entry_type   TEXT NOT NULL DEFAULT '',
				entry_id     INTEGER NOT NULL DEFAULT 0,
				updated_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY(character_id, slot)
			)`,
			`CREATE TABLE IF NOT EXISTS cooldowns (
				character_id  INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
				cooldown_key  TEXT NOT NULL,
				until_ts      TIMESTAMP NOT NULL,
				updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY(character_id, cooldown_key)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_inventory_character_item ON inventory_items(character_id, item_id)`,
			`CREATE INDEX IF NOT EXISTS idx_inventory_character_slot ON inventory_items(character_id, slot)`,
			`CREATE INDEX IF NOT EXISTS idx_quest_states_character ON quest_states(character_id)`,
			`CREATE INDEX IF NOT EXISTS idx_quest_states_quest ON quest_states(quest_id)`,
			`CREATE INDEX IF NOT EXISTS idx_skills_character ON skills(character_id)`,
			`CREATE INDEX IF NOT EXISTS idx_character_position_map ON character_position(map_id)`,
			`INSERT OR IGNORE INTO character_stats(character_id, level)
			 SELECT id, CASE WHEN level < 1 THEN 1 ELSE level END FROM characters`,
			`INSERT OR IGNORE INTO character_position(character_id, map_id, x, y, z)
			 SELECT id, map_id, x, y, z FROM characters`,
		},
	},
	{
		version: 3,
		steps: []string{
			`CREATE TABLE IF NOT EXISTS world_maps (
				id                  INTEGER PRIMARY KEY AUTOINCREMENT,
				map_index           INTEGER NOT NULL UNIQUE,
				map_id              INTEGER NOT NULL DEFAULT 0,
				map_name            TEXT NOT NULL,
				monster_config_path TEXT NOT NULL DEFAULT '',
				address_path        TEXT NOT NULL DEFAULT '',
				map_mode            INTEGER NOT NULL DEFAULT 0,
				safe_area_raw       TEXT NOT NULL DEFAULT '',
				updated_at          TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE TABLE IF NOT EXISTS npc_templates (
				npc_key               TEXT PRIMARY KEY,
				display_name          TEXT NOT NULL DEFAULT '',
				sex                   INTEGER NOT NULL DEFAULT 0,
				avatar_body           INTEGER NOT NULL DEFAULT 0,
				avatar_boots          INTEGER NOT NULL DEFAULT 0,
				avatar_gloves         INTEGER NOT NULL DEFAULT 0,
				avatar_hair           INTEGER NOT NULL DEFAULT 0,
				avatar_head           INTEGER NOT NULL DEFAULT 0,
				avatar_cap            INTEGER NOT NULL DEFAULT 0,
				avatar_circle         INTEGER NOT NULL DEFAULT 0,
				avatar_leggings       INTEGER NOT NULL DEFAULT 0,
				avatar_sleeves        INTEGER NOT NULL DEFAULT 0,
				avatar_twohand        INTEGER NOT NULL DEFAULT 0,
				avatar_bow            INTEGER NOT NULL DEFAULT 0,
				avatar_mainhand       INTEGER NOT NULL DEFAULT 0,
				avatar_shield         INTEGER NOT NULL DEFAULT 0,
				avatar_assistant      INTEGER NOT NULL DEFAULT 0,
				avatar_effect_body    INTEGER NOT NULL DEFAULT 0,
				avatar_effect_weapon  INTEGER NOT NULL DEFAULT 0,
				avatar_effect_main    INTEGER NOT NULL DEFAULT 0,
				avatar_effect_assist  INTEGER NOT NULL DEFAULT 0,
				visual_range          REAL NOT NULL DEFAULT 0,
				shadow                REAL NOT NULL DEFAULT 0,
				mesh_name             TEXT NOT NULL DEFAULT '',
				texture_name          TEXT NOT NULL DEFAULT '',
				updated_at            TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE TABLE IF NOT EXISTS npc_spawns (
				id             INTEGER PRIMARY KEY AUTOINCREMENT,
				entity_id      INTEGER NOT NULL UNIQUE,
				map_id         INTEGER NOT NULL,
				map_index      INTEGER NOT NULL DEFAULT 0,
				npc_key        TEXT NOT NULL REFERENCES npc_templates(npc_key),
				spawn_name     TEXT NOT NULL DEFAULT '',
				x              REAL NOT NULL DEFAULT 0,
				y              REAL NOT NULL DEFAULT 0,
				z              REAL NOT NULL DEFAULT 0,
				respawn_sec    INTEGER NOT NULL DEFAULT 0,
				source         TEXT NOT NULL DEFAULT '',
				updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE(map_id, npc_key, x, y, z, source)
			)`,
			`CREATE TABLE IF NOT EXISTS mob_templates (
				template_key    TEXT PRIMARY KEY,
				map_index       INTEGER NOT NULL DEFAULT 0,
				map_name        TEXT NOT NULL DEFAULT '',
				display_name    TEXT NOT NULL DEFAULT '',
				file_name       TEXT NOT NULL DEFAULT '',
				texture_name    TEXT NOT NULL DEFAULT '',
				attack_type     INTEGER NOT NULL DEFAULT 0,
				visual_range    REAL NOT NULL DEFAULT 0,
				shadow          REAL NOT NULL DEFAULT 0,
				scale           REAL NOT NULL DEFAULT 1,
				updated_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE TABLE IF NOT EXISTS mob_spawns (
				id             INTEGER PRIMARY KEY AUTOINCREMENT,
				entity_id      INTEGER NOT NULL UNIQUE,
				map_id         INTEGER NOT NULL,
				map_index      INTEGER NOT NULL DEFAULT 0,
				template_key   TEXT NOT NULL REFERENCES mob_templates(template_key),
				spawn_name     TEXT NOT NULL DEFAULT '',
				x              REAL NOT NULL DEFAULT 0,
				y              REAL NOT NULL DEFAULT 0,
				z              REAL NOT NULL DEFAULT 0,
				radius         REAL NOT NULL DEFAULT 6,
				respawn_sec    INTEGER NOT NULL DEFAULT 30,
				source         TEXT NOT NULL DEFAULT '',
				updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE(map_id, template_key, x, y, z, source)
			)`,
			`CREATE TABLE IF NOT EXISTS world_static_meta (
				key        TEXT PRIMARY KEY,
				value      TEXT NOT NULL,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_world_maps_map_id ON world_maps(map_id)`,
			`CREATE INDEX IF NOT EXISTS idx_npc_spawns_map ON npc_spawns(map_id)`,
			`CREATE INDEX IF NOT EXISTS idx_npc_spawns_entity ON npc_spawns(entity_id)`,
			`CREATE INDEX IF NOT EXISTS idx_mob_spawns_map ON mob_spawns(map_id)`,
			`CREATE INDEX IF NOT EXISTS idx_mob_spawns_entity ON mob_spawns(entity_id)`,
		},
	},
	{
		version: 4,
		steps: []string{
			// Normalize legacy startup-payload map ids (for example 1112 / 0x458)
			// into static-world ids so NPC/mob map lookups stay coherent.
			`UPDATE characters
				SET map_id = 0
			  WHERE map_id >= 1000
			    AND map_id NOT IN (SELECT map_id FROM world_maps)`,
			`UPDATE character_position
				SET map_id = 0
			  WHERE map_id >= 1000
			    AND map_id NOT IN (SELECT map_id FROM world_maps)`,
		},
	},
	{
		version: 5,
		steps: []string{
			`ALTER TABLE npc_spawns ADD COLUMN heading REAL NOT NULL DEFAULT 0`,
		},
	},
}

// EnsureSchema applies the complete schema/migration set.
func EnsureSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	applied, err := loadAppliedMigrations(db)
	if err != nil {
		return err
	}

	for _, m := range migrations {
		if _, ok := applied[m.version]; ok {
			continue
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}

		for _, step := range m.steps {
			if _, err := tx.Exec(step); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %d step failed: %w", m.version, err)
			}
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version) VALUES(?)`, m.version); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}

	return nil
}

func loadAppliedMigrations(db *sql.DB) (map[int]struct{}, error) {
	rows, err := db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()

	out := map[int]struct{}{}
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		out[version] = struct{}{}
	}
	return out, rows.Err()
}
