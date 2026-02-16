# GodsWar Local Stack Roadmap

Last updated: 2026-02-16
Scope: `auth`, `game-server`, `proxy`, shared `common`, and stack scripts.

## Objectives

- Build a stable local stack that supports full character lifecycle and core gameplay.
- Use captured traffic as protocol truth while moving to DB-backed server authority.
- Keep reverse-engineering velocity high without regressing the currently working flow.

## Status Legend

- `[ ]` Not started
- `[~]` In progress
- `[x]` Done
- `[!]` Blocked

## Current Baseline

- `[x]` Remote capture pipeline records both decoded (`.gwpk`) and raw (`.gwraw`) data.
- `[x]` Proxy parser handles route-prefixed server frames.
- `[x]` High-fidelity capture exists with near-lossless decoded coverage.
- `[~]` Game-server parity is partial (login/world works; full systems still incomplete).

---

## Phase 0: Freeze Baseline

- `[ ]` Tag current stack commit as baseline for protocol work.
- `[ ]` Copy and archive current DB snapshot (`auth/godswar.db`).
- `[ ]` Create `captures/baseline_20260216/` and copy:
- `[ ]` `capture_20260216_115942.gwpk`
- `[ ]` `raw_20260216_115942.gwraw`
- `[ ]` `proxy_20260216_115942.log`
- `[ ]` Add a short baseline note describing what gameplay actions are present.

## Phase 1: Protocol Truth Pipeline

- `[ ]` Add proxy offline exporter for structured JSON from `.gwpk`.
- `[ ]` Add proxy offline exporter for structured JSON from `.gwraw`.
- `[ ]` Include fields: timestamp, conn type, direction, msg type, route id, size.
- `[ ]` Add a timeline reducer that groups packets into gameplay events.
- `[ ]` Produce a generated protocol catalog in `common` with confidence tags.
- `[ ]` Add golden tests validating exporter output for the baseline capture.

## Phase 2: Shared Protocol Consolidation

- `[ ]` Move route-aware parser logic into `common/gwproto`.
- `[ ]` Keep one shared packet struct shape across apps.
- `[ ]` Centralize message constants and names in shared code.
- `[ ]` Add shared binary helpers for:
- `[ ]` fixed-size C strings
- `[ ]` UTF-16LE blocks
- `[ ]` templated packet patching
- `[ ]` Add tests for fragmented stream decode and resync behavior.

## Phase 3: Proxy Hardening (Tooling Layer)

- `[ ]` Persist `route_id` inside `.gwpk` records (not only in logs).
- `[ ]` Keep `.gwraw` capture always enabled in remote mode.
- `[ ]` Add summary metrics:
- `[ ]` unknown message rates
- `[ ]` direction throughput
- `[ ]` resync drops
- `[ ]` Add `-analyze` command for one-shot session reports.
- `[ ]` Reduce noisy rekey logging behind a debug flag.

## Phase 4: Database Schema Expansion

- `[ ]` Add migrations for account/character gameplay state:
- `[ ]` `characters`
- `[ ]` `character_stats`
- `[ ]` `character_position`
- `[ ]` `inventory_items`
- `[ ]` `equipment_slots`
- `[ ]` `skills`
- `[ ]` `quest_states`
- `[ ]` `kill_counters`
- `[ ]` `hotbar`
- `[ ]` `cooldowns`
- `[ ]` Add migration tests (fresh DB and upgrade path).
- `[ ]` Add indexes for account, character, quest, and inventory lookups.
- `[ ]` Document schema ownership boundaries between auth/game.

## Phase 5: Auth Contract Completion

- `[ ]` Keep server list and redirect flow stable across multi-server configs.
- `[ ]` Confirm session semantics:
- `[ ]` issue
- `[ ]` expire
- `[ ]` consume
- `[ ]` reject reuse
- `[ ]` Add auth integration tests:
- `[ ]` valid login
- `[ ]` invalid credentials
- `[ ]` expired token
- `[ ]` concurrent account logins
- `[ ]` stale session cleanup

## Phase 6: Game-Server State Machine Refactor

- `[ ]` Split handler into explicit phases:
- `[ ]` login
- `[ ]` character path
- `[ ]` world bootstrap
- `[ ]` world loop
- `[ ]` Represent connection state with a typed struct.
- `[ ]` Add transition guards and clear failure reasons.
- `[ ]` Add phase-level tests with deterministic packet scripts.

## Phase 7: Character Lifecycle End-to-End

- `[ ]` Implement no-character path:
- `[ ]` show create flow
- `[ ]` accept `0x2713`
- `[ ]` persist new character
- `[ ]` reply `0x27B4`
- `[ ]` Implement existing-character path:
- `[ ]` load from DB
- `[ ]` selection/start flow (`0x2714`, `0x2716`)
- `[ ]` world entry data from DB, not static capture clones.
- `[ ]` Add tests for both account types in a single run.

## Phase 8: World Bootstrap Parity

- `[ ]` Make startup packet order deterministic and validated.
- `[ ]` Patch dynamic values from DB in:
- `[ ]` `0x2712`
- `[ ]` `0x2723`
- `[ ]` map/entity bootstrap payloads
- `[ ]` Validate heartbeat startup cadence after `0x2715`.
- `[ ]` Add snapshot tests for startup sequence shape.

## Phase 9: World Loop Stability

- `[ ]` Handle liveness packets (`0x271F`, `0x2848`) robustly.
- `[ ]` Persist movement updates from `0x27D2`.
- `[ ]` Emit core state updates (`0x2720`, `0x2721`, `0x2729`) from local state.
- `[ ]` Ensure reconnect path restores previous character state.
- `[ ]` Add idle timeout and disconnect behavior tests.

## Phase 10: Gameplay Systems Implementation

- `[ ]` Combat path:
- `[ ]` process `0x272A`
- `[ ]` produce `0x273D`, `0x273E`, `0x273F`
- `[ ]` apply HP/XP/level updates
- `[ ]` Skill upgrades:
- `[ ]` process `0x2741`
- `[ ]` validate costs and prerequisites
- `[ ]` persist skill state
- `[ ]` Quest/NPC:
- `[ ]` process `0x2742`
- `[ ]` quest transition and rewards
- `[ ]` Equipment/item upgrade flow:
- `[ ]` process `0x2753`, `0x2754`, `0x277D`, `0x277E`, `0x2782`, `0x2785`
- `[ ]` persist outcomes and emit client-consistent updates
- `[ ]` Character sync:
- `[ ]` consume and emit `0x2744` correctly

## Phase 11: Replay Harness and Regression

- `[ ]` Build replay runner that feeds captured C->S scripts to local stack.
- `[ ]` Add checkpoint assertions for required S->C packets.
- `[ ]` Separate strict checks from tolerant checks:
- `[ ]` strict packet order for handshake/bootstrap
- `[ ]` tolerant fields for IDs/timestamps/randoms
- `[ ]` Add regression packs for:
- `[ ]` new account + create
- `[ ]` existing character login
- `[ ]` combat session
- `[ ]` quest + upgrade session

## Phase 12: Test Matrix and CI

- `[ ]` Expand proxy tests:
- `[ ]` decode
- `[ ]` route parsing
- `[ ]` raw/decoded parity
- `[ ]` dump tooling
- `[ ]` Expand auth tests:
- `[ ]` session lifecycle
- `[ ]` multi-server flow
- `[ ]` error paths
- `[ ]` Expand game-server tests:
- `[ ]` phase transitions
- `[ ]` lifecycle
- `[ ]` gameplay handlers
- `[ ]` Add end-to-end stack tests driven by scripts.

## Phase 13: Simplification Refactor

- `[ ]` Remove temporary/legacy debug flags no longer required.
- `[ ]` Break game logic into domain modules:
- `[ ]` character
- `[ ]` combat
- `[ ]` quest
- `[ ]` inventory
- `[ ]` world
- `[ ]` Deduplicate packet templates and patchers.
- `[ ]` Minimize cross-module hidden coupling.
- `[ ]` Update runbooks with final architecture.

## Phase 14: Definition of Done

- `[ ]` New account can create character and enter world consistently.
- `[ ]` Existing account loads persistent character correctly.
- `[ ]` No crash paths tied to account state permutations.
- `[ ]` Core gameplay loop works for 30+ minutes locally.
- `[ ]` Relog preserves level, position, equipment, and quest progress.
- `[ ]` Replay and CI tests pass on baseline and regression captures.

---

## Recommended Execution Order

- `[ ]` Phase 0
- `[ ]` Phase 1
- `[ ]` Phase 2
- `[ ]` Phase 3
- `[ ]` Phase 4
- `[ ]` Phase 5
- `[ ]` Phase 6
- `[ ]` Phase 7
- `[ ]` Phase 8
- `[ ]` Phase 9
- `[ ]` Phase 10
- `[ ]` Phase 11
- `[ ]` Phase 12
- `[ ]` Phase 13
- `[ ]` Phase 14

## Notes

- Keep captures and generated protocol artifacts versioned so protocol conclusions stay reproducible.
- Prefer adding tests with each protocol discovery, not after large batches of changes.
- When behavior is uncertain, validate against `.gwraw` first, then decoded `.gwpk`.
