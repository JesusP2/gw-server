# Test Matrix (Auth, Proxy, Game Server)

Last updated: 2026-02-16

## Full Matrix

```bash
cd my_server/stack
make test
```

Equivalent direct command:

```bash
cd my_server/stack
GOCACHE="$(pwd)/.cache/go-build" go test ./auth/... ./common/... ./game-server/... ./proxy/...
```

## Focused Suites

### Auth

- Handshake integration:
- `TestAuthHandlerFullHandshake`
- `TestAuthHandlerConcurrentAccountLogins`
- `TestAuthHandlerSessionReqBeforeLoginData`
- `TestAuthHandlerPostRedirectSessionReqResend`
- Credential/session errors:
- `TestAuthHandlerInvalidCredentials`
- `TestAuthHandlerStaleSessionCleanup`
- Store lifecycle/migration:
- `auth/store/sqlite_test.go` (accounts, sessions, schema upgrade path)

### Proxy

- Parser/route handling:
- `TestPacketReaderFragmentedAndMultiple`
- `TestPacketReaderRoutePrefixed`
- `TestPacketReaderResyncDropsGarbage`
- Capture decode/raw parity:
- `TestRecorderRoundTripWithReadCapture`
- `TestRawDecodedParitySinglePacket`
- Dump/export/analyze tooling:
- `TestDumpCaptureToolingOutput`
- `TestDumpRawCaptureToolingOutput`
- `proxy/export_test.go` (JSON export, timeline, catalog, baseline golden)

### Game Server

- Phase/lifecycle integration:
- `TestConnectionPhaseTransitionGuards`
- `TestGameHandlerBothAccountTypesSingleRun`
- `TestGameHandlerIdleTimeout`
- Startup/bootstrap parity:
- `TestStartupSequenceSnapshotShape`
- `TestHeartbeatStartupCadenceAfterLoginComplete`
- Gameplay persistence:
- `TestGameplayHandlersCombatSkillQuestEquipmentAndSync`
- `TestRelogPreservesPositionEquipmentAndQuestProgress`
- Replay/regression:
- `TestReplayPackExistingCharacterLogin`
- `TestReplayPackNewAccountCreate`
- `TestReplayPackCombatSession`
- `TestReplayPackQuestUpgradeSession`
- `TestScriptDrivenEndToEndFromCapture`
- `TestReplayPackHeartbeatSoak30MinEquivalent`

## Baseline Capture Checks

- Proxy golden test:
- `proxy/TestBaselineExportGolden`
- Replay extraction smoke:
- `game-server/TestExtractGameClientPacketsFromCapture`
