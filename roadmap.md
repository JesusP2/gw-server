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
- `[x]` Game-server parity validated across lifecycle/gameplay/replay regression packs.

---

## Phase 0: Freeze Baseline

- `[x]` Tag current stack commit as baseline for protocol work.
- `[x]` Copy and archive current DB snapshot (`auth/godswar.db`).
- `[x]` Create `captures/baseline_20260216/` and copy:
- `[x]` `capture_20260216_115942.gwpk`
- `[x]` `raw_20260216_115942.gwraw`
- `[x]` `proxy_20260216_115942.log`
- `[x]` Add a short baseline note describing what gameplay actions are present.

## Phase 1: Protocol Truth Pipeline

- `[x]` Add proxy offline exporter for structured JSON from `.gwpk`.
- `[x]` Add proxy offline exporter for structured JSON from `.gwraw`.
- `[x]` Include fields: timestamp, conn type, direction, msg type, route id, size.
- `[x]` Add a timeline reducer that groups packets into gameplay events.
- `[x]` Produce a generated protocol catalog in `common` with confidence tags.
- `[x]` Add golden tests validating exporter output for the baseline capture.

## Phase 2: Shared Protocol Consolidation

- `[x]` Move route-aware parser logic into `common/gwproto`.
- `[x]` Keep one shared packet struct shape across apps.
- `[x]` Centralize message constants and names in shared code.
- `[x]` Add shared binary helpers for:
- `[x]` fixed-size C strings
- `[x]` UTF-16LE blocks
- `[x]` templated packet patching
- `[x]` Add tests for fragmented stream decode and resync behavior.

## Phase 3: Proxy Hardening (Tooling Layer)

- `[x]` Persist `route_id` inside `.gwpk` records (not only in logs).
- `[x]` Keep `.gwraw` capture always enabled in remote mode.
- `[x]` Add summary metrics:
- `[x]` unknown message rates
- `[x]` direction throughput
- `[x]` resync drops
- `[x]` Add `-analyze` command for one-shot session reports.
- `[x]` Reduce noisy rekey logging behind a debug flag.

## Phase 4: Database Schema Expansion

- `[x]` Add migrations for account/character gameplay state:
- `[x]` `characters`
- `[x]` `character_stats`
- `[x]` `character_position`
- `[x]` `inventory_items`
- `[x]` `equipment_slots`
- `[x]` `skills`
- `[x]` `quest_states`
- `[x]` `kill_counters`
- `[x]` `hotbar`
- `[x]` `cooldowns`
- `[x]` Add migration tests (fresh DB and upgrade path).
- `[x]` Add indexes for account, character, quest, and inventory lookups.
- `[x]` Document schema ownership boundaries between auth/game.

## Phase 5: Auth Contract Completion

- `[x]` Keep server list and redirect flow stable across multi-server configs.
- `[x]` Confirm session semantics:
- `[x]` issue
- `[x]` expire
- `[x]` consume
- `[x]` reject reuse
- `[x]` Add auth integration tests:
- `[x]` valid login
- `[x]` invalid credentials
- `[x]` expired token
- `[x]` concurrent account logins
- `[x]` stale session cleanup

## Phase 6: Game-Server State Machine Refactor

- `[x]` Split handler into explicit phases:
- `[x]` login
- `[x]` character path
- `[x]` world bootstrap
- `[x]` world loop
- `[x]` Represent connection state with a typed struct.
- `[x]` Add transition guards and clear failure reasons.
- `[x]` Add phase-level tests with deterministic packet scripts.

## Phase 7: Character Lifecycle End-to-End

- `[x]` Implement no-character path:
- `[x]` show create flow
- `[x]` accept `0x2713`
- `[x]` persist new character
- `[x]` reply `0x27B4`
- `[x]` Implement existing-character path:
- `[x]` load from DB
- `[x]` selection/start flow (`0x2714`, `0x2716`)
- `[x]` world entry data from DB, not static capture clones.
- `[x]` Add tests for both account types in a single run.

## Phase 8: World Bootstrap Parity

- `[x]` Make startup packet order deterministic and validated.
- `[x]` Patch dynamic values from DB in:
- `[x]` `0x2712`
- `[x]` `0x2723`
- `[x]` map/entity bootstrap payloads
- `[x]` Validate heartbeat startup cadence after `0x2715`.
- `[x]` Add snapshot tests for startup sequence shape.

## Phase 9: World Loop Stability

- `[x]` Handle liveness packets (`0x271F`, `0x2848`) robustly.
- `[x]` Persist movement updates from `0x27D2`.
- `[x]` Emit core state updates (`0x2720`, `0x2721`, `0x2729`) from local state.
- `[x]` Ensure reconnect path restores previous character state.
- `[x]` Add idle timeout and disconnect behavior tests.

## Phase 10: Gameplay Systems Implementation

- `[x]` Combat path:
- `[x]` process `0x272A`
- `[x]` produce `0x273D`, `0x273E`, `0x273F`
- `[x]` apply HP/XP/level updates
- `[x]` Skill upgrades:
- `[x]` process `0x2741`
- `[x]` validate costs and prerequisites
- `[x]` persist skill state
- `[x]` Quest/NPC:
- `[x]` process `0x2742`
- `[x]` quest transition and rewards
- `[x]` Equipment/item upgrade flow:
- `[x]` process `0x2753`, `0x2754`, `0x277D`, `0x277E`, `0x2782`, `0x2785`
- `[x]` persist outcomes and emit client-consistent updates
- `[x]` Character sync:
- `[x]` consume and emit `0x2744` correctly

## Phase 11: Replay Harness and Regression

- `[x]` Build replay runner that feeds captured C->S scripts to local stack.
- `[x]` Add checkpoint assertions for required S->C packets.
- `[x]` Separate strict checks from tolerant checks:
- `[x]` strict packet order for handshake/bootstrap
- `[x]` tolerant fields for IDs/timestamps/randoms
- `[x]` Add regression packs for:
- `[x]` new account + create
- `[x]` existing character login
- `[x]` combat session
- `[x]` quest + upgrade session

## Phase 12: Test Matrix and CI

- `[x]` Expand proxy tests:
- `[x]` decode
- `[x]` route parsing
- `[x]` raw/decoded parity
- `[x]` dump tooling
- `[x]` Expand auth tests:
- `[x]` session lifecycle
- `[x]` multi-server flow
- `[x]` error paths
- `[x]` Expand game-server tests:
- `[x]` phase transitions
- `[x]` lifecycle
- `[x]` gameplay handlers
- `[x]` Add end-to-end stack tests driven by scripts.

## Phase 13: Simplification Refactor

- `[x]` Remove temporary/legacy debug flags no longer required.
- `[x]` Break game logic into domain modules:
- `[x]` character
- `[x]` combat
- `[x]` quest
- `[x]` inventory
- `[x]` world
- `[x]` Deduplicate packet templates and patchers.
- `[x]` Minimize cross-module hidden coupling.
- `[x]` Update runbooks with final architecture.

## Phase 14: Definition of Done

- `[x]` New account can create character and enter world consistently.
- `[x]` Existing account loads persistent character correctly.
- `[x]` No crash paths tied to account state permutations.
- `[x]` Core gameplay loop works for 30+ minutes locally.
- `[x]` Relog preserves level, position, equipment, and quest progress.
- `[x]` Replay and CI tests pass on baseline and regression captures.

---

## Recommended Execution Order

- `[x]` Phase 0
- `[x]` Phase 1
- `[x]` Phase 2
- `[x]` Phase 3
- `[x]` Phase 4
- `[x]` Phase 5
- `[x]` Phase 6
- `[x]` Phase 7
- `[x]` Phase 8
- `[x]` Phase 9
- `[x]` Phase 10
- `[x]` Phase 11
- `[x]` Phase 12
- `[x]` Phase 13
- `[x]` Phase 14

## Notes

- Keep captures and generated protocol artifacts versioned so protocol conclusions stay reproducible.
- Prefer adding tests with each protocol discovery, not after large batches of changes.
- When behavior is uncertain, validate against `.gwraw` first, then decoded `.gwpk`.
- `run_local_stack.sh` is aligned with current game-server CLI (`-idle-timeout-sec`, no legacy replay/dump flags).

## Hotfix: 2026-02-16 Local Bootstrap Authority

- `[x]` Fix `0x2714` parsing to read selected character from the second 32-byte C string (account + character layout).
- `[x]` Change startup replay extraction boundary: include post-`0x2716` entity/bootstrap packets through `0x2715` and one final server burst, then stop at first next client packet.
- `[x]` Strengthen `0x2723`/`0x273B` patching with DB-backed character identity/state (ID, level, class/faction) while keeping capture-compatible world bootstrap data.
- `[x]` Preserve world bootstrap map/entity compatibility by reading map/coords from captured `0x2723` into local state (instead of forcing DB default map `0`).
- `[x]` Remove remote-item leakage for local starter characters: normalize level-1 `0x2723`/`0x273B` from starter template data (fallback sanitization) before DB field patching.
- `[x]` Fix post-selection crash: restore protocol-critical starter bootstrap packets (`0x2746`, `0x27FD`, `0x27D4`) and filter only replayed `0x276A` slabs in starter path.
- `[x]` Update stack default startup capture to baseline `captures/baseline_20260216/capture_20260216_115942.gwpk` (fallback to `captures/session1.gwpk`) for cleaner level-1 bootstrap.
- `[x]` Set dual-proxy-friendly default client-facing ports in `run_local_stack.sh` (`6999`, `7333`, `23333`) and align auth redirect default to `AUTH_GAME_PORT=23333`.
- `[x]` Fix phantom level-0 nameless character issue: sanitize pre-`0x2716` replay to bootstrap-only packets (`0x2876`, `0x2712`) and drop stale role-select/create replay packets (`0x2736`, `0x27B4`, etc.).
- `[x]` Fix role-create faction mapping inversion: map create-field faction to internal model so Sparta selection persists as Sparta (`0`) and Athens as Athens (`1`).
- `[x]` Implement equipment sync handling for `0x2748`: echo ack payloads and persist equip/unequip slot state (including unequip marker `0xFFFFFFFF` -> item `0`).
- `[x]` Align live world-loop sync semantics with baseline captures for equip-related client flows:
- `[x]` treat `0x2785` as one-way client notification; route `0x2782` through equip-probe response logic instead of synthetic mirror acks,
- `[x]` shape `0x2744` responses for full client requests to captured format (`0x458` header + request fields).
- `[x]` Correct equip-apply ack path to baseline behavior: `0x2748` equip requests return patched `0x2748` only; `0x27D9`/`0x27DA` confirmations are probe-driven (`0x2782`) instead of forced per-equip bursts.
- `[x]` Handle follow-up equip probe `0x2782`: return `0x27D9` + `0x27DA` using current equipped item state even when client does not send a matching `0x2748`.
- `[x]` Align equip probe dedupe with live flow: do not emit immediate `0x27D9`/`0x27DA` for positive-item `0x2782` probes; keep confirmation bursts tied to probe reconciliation.
- `[x]` Make probe fallback item selection deterministic (slot-ordered) to avoid random `0x27D9` item IDs caused by Go map iteration.
- `[x]` Add regression tests for:
- `[x]` startup extraction including `0x2859` + `0x2731` from real session capture
- `[x]` role-select parsing with account/character dual-string payload
- `[x]` captured-shape `0x2744` response generation (full + compact request forms)
- `[x]` equip sync flow verification (patched `0x2748` for equip and unequip; no forced delta burst on equip).
- `[x]` equip probe verification (`0x2782` -> `0x27D9`/`0x27DA` with equipped item fallback).
- `[x]` positive-item probe verification (`0x2782` with item > 0 emits no immediate ack; `0x2748` handles confirmation).
- `[x]` Smoke-check stack startup after patch (`./run_local_stack.sh restart`) with updated replay counts logged.
