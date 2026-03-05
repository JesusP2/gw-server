# GodsWar Origin - Local Server Stack

Go workspace (`go.work`) with four modules: `auth`, `game-server`, `proxy`, and `common`.

## Service Topology

- `auth` (`:15999`): login handshake, server list, redirect token issuance.
- `game-server` (`:31333`): token consume, character lifecycle, world bootstrap, world loop/gameplay state.
  - Imports NPC/mob spawns and map data from client files at startup (`store/world_static.go`).
- `proxy` (`:6999/:7333/:23333`): MITM capture/replay tooling (`.gwpk` + `.gwraw`, exporters, analyzers).
- Shared modules:
  - `common/gwproto`: packet framing, message catalog, binary helpers.
  - `common/gwproto/schema`: typed decode/encode for wire structs (character sync, equipment, NPC entities, movement, core state, entity attrs).
  - `common/gwcipher`: dual-table XOR stream cipher (client + server variants).
  - `common/gwdb`: SQLite schema + migrations used by auth/game.

## Game-Server Handler Split

- `handler_auth.go`: token validation and session consumption.
- `handler_bootstrap.go`: full-data bootstrap sequence (equipment, stats, NPC spawns, map view).
- `handler_core.go`: heartbeat, movement, core-state, entity-attr dispatch.
- `handler_io.go`: low-level packet read/write helpers.
- `handler_nochar_legacy.go`: no-character discovery/create flow and AUTH_PLAYER_INFO.

## Game-Server Domain Modules

- `domain_character.go`: character path, no-character discovery/create flow, world bootstrap handoff.
- `domain_world.go`: world loop, heartbeat/liveness, movement/core-state emits, NPC/mob spawning.
- `domain_combat.go`: combat and skill-upgrade processing.
- `domain_quest.go`: quest/NPC transitions and reward path.
- `domain_inventory.go`: equipment upgrade and character sync packets.

## Standard Commands

```bash
cd my_server/stack

# Run all tests (uses go.work workspace)
go test ./auth/... ./common/... ./game-server/... ./proxy/...

# Build all modules
go build ./auth/... ./common/... ./game-server/... ./proxy/...

# Stack management
./run_local_stack.sh start
./run_local_stack.sh stop
./run_local_stack.sh restart
./run_local_stack.sh status
./run_local_stack.sh logs [auth|game|proxy|all]
```

Run safely in parallel with a live official client session by keeping non-classic proxy ports:

```bash
cd my_server/stack
PROXY_AUTH_PORT=16999 PROXY_LOGIN_PORT=17333 PROXY_GAME_PORT=24333 AUTH_GAME_PORT=24333 ./run_local_stack.sh restart
```

## Remote Proxy Capture

Capture live traffic from the official server without running auth/game locally:

```bash
cd my_server/stack
./run_remote_proxy_capture.sh start   # proxy only, pointed at gnet.sush1.xyz
./run_remote_proxy_capture.sh stop
./run_remote_proxy_capture.sh status
./run_remote_proxy_capture.sh logs
```

## Script-Driven Replay Validation

1. Extract C->S packets from a capture:
```bash
cd my_server/stack/game-server
go test -run TestExtractGameClientPacketsFromCapture ./...
```
2. Run regression/script replay packs:
```bash
cd my_server/stack/game-server
go test -run 'TestReplayPack|TestScriptDrivenEndToEndFromCapture' ./...
```

## Capture Tooling Quick Reference

```bash
cd my_server/stack/proxy
go run . -dump ../captures/baseline_20260216/capture_20260216_115942.gwpk
go run . -export-json ../captures/baseline_20260216/capture_20260216_115942.gwpk
go run . -timeline ../captures/baseline_20260216/capture_20260216_115942.gwpk
go run . -catalog ../captures/baseline_20260216/capture_20260216_115942.gwpk
go run . -analyze ../captures/baseline_20260216/capture_20260216_115942.gwpk
```
