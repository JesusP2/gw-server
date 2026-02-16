# Schema Ownership Boundaries

This stack uses one shared SQLite file, but ownership is split by service.

## Auth owns

- `accounts`
- `sessions` (issue/renew/cleanup during auth handshake)
- account-facing lookups of `characters` for server-list/login context

## Game server owns

- gameplay state writes for character lifecycle and world simulation:
- `characters`
- `character_stats`
- `character_position`
- `inventory_items`
- `equipment_slots`
- `skills`
- `quest_states`
- `kill_counters`
- `hotbar`
- `cooldowns`

## Shared contract

- Auth creates session tokens and persists them in `sessions`.
- Game server consumes session tokens exactly once (`consumed_at` set on success).
- Auth does not mutate gameplay tables except read-only checks for login UX.
- Game server does not mutate account credentials.

## Migration authority

- Canonical schema/migrations are defined in `common/gwdb/schema.go`.
- Both auth and game call the same migration entrypoint at startup to keep DB shape aligned.
