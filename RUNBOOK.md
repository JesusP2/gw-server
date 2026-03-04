# Local Stack Runbook

Last updated: 2026-03-03

## Service Topology

- `auth` (`:15999`): login handshake, server list, redirect token issuance.
- `game-server` (`:31333`): token consume, character lifecycle, world bootstrap, world loop/gameplay state.
- `proxy` (`:6999/:7333/:23333`): MITM capture/replay tooling (`.gwpk` + `.gwraw`, exporters, analyzers).
- Shared modules:
- `common/gwproto`: packet framing, message catalog, binary helpers.
- `common/gwdb`: SQLite schema + migrations used by auth/game.

## Game-Server Domain Modules

- `game-server/domain_character.go`: character path, no-character discovery/create flow, world bootstrap handoff.
- `game-server/domain_world.go`: world loop, heartbeat/liveness, movement/core-state emits.
- `game-server/domain_combat.go`: combat and skill-upgrade processing.
- `game-server/domain_quest.go`: quest/NPC transitions and reward path.
- `game-server/domain_inventory.go`: equipment upgrade and character sync packets.

## Standard Commands

```bash
cd my_server/stack
make test
make build
./run_local_stack.sh restart
./run_local_stack.sh stop
```

Run safely in parallel with a live official client session by keeping non-classic proxy ports:

```bash
cd my_server/stack
PROXY_AUTH_PORT=16999 PROXY_LOGIN_PORT=17333 PROXY_GAME_PORT=24333 AUTH_GAME_PORT=24333 ./run_local_stack.sh restart
```

## Script-Driven Replay Validation

1. Extract C->S packets from a capture:
```bash
cd my_server/stack/game-server
GOCACHE="$(pwd)/../.cache/go-build" go test -run TestExtractGameClientPacketsFromCapture ./...
```
2. Run regression/script replay packs:
```bash
cd my_server/stack/game-server
GOCACHE="$(pwd)/../.cache/go-build" go test -run 'TestReplayPack|TestScriptDrivenEndToEndFromCapture' ./...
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
