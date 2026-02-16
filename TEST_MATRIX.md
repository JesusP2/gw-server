# Test Matrix (Auth, Proxy, Game Server)

This baseline is meant to lock behavior before simplification/refactor.

## Run Everything

```bash
cd my_server/stack/common && GOCACHE=/tmp/go-build-common go test ./... && GOCACHE=/tmp/go-build-common go build ./...
cd my_server/stack/auth && GOCACHE=/tmp/go-build-auth go test ./... && GOCACHE=/tmp/go-build-auth go build ./...
cd my_server/stack/proxy && GOCACHE=/tmp/go-build-proxy go test ./... && GOCACHE=/tmp/go-build-proxy go build ./...
cd my_server/stack/game-server && GOCACHE=/tmp/go-build-game go test ./... && GOCACHE=/tmp/go-build-game go build ./...
```

## Common (`my_server/stack/common`)

Shared primitives used by all three services.

- `gwproto`: packet framing, stream reader, safe buffer peek.
- `gwcipher`: key-table generation, client/server stream application, rekey helper.

## Auth (`my_server/stack/auth`)

### Protocol and packet layer
- `TestBuildPacket`
- `TestPacketReaderNextSinglePacket`
- `TestPacketReaderNextFragmented`
- `TestPacketReaderRejectsInvalidLength`
- `TestBuildAuthAck`
- `TestBuildServerNameLayout`
- `TestBuildServerInfoLayout`
- `TestBuildGameRedirectLayout`
- `TestExtractUsername`
- `TestParseServerListDefaults`
- `TestParseServerListDefaultPrimaryName`
- `TestParseServerListExplicit`
- `TestParseServerListErrors`
- `TestFormatServerList`

### Session and crypto
- `TestSessionManagerGenerateAndValidate`
- `TestSessionManagerValidateExpired`
- `TestRandomTokenLength`
- `TestClientCipherRoundTrip`
- `TestChangeCodeDeterministic`

### Handshake integration
- `TestAuthHandlerFullHandshake`

### SQLite store
- `TestAccountLifecycle`
- `TestCreateAccountDuplicate`
- `TestGetCharactersByAccount`
- `TestStoreSessionUpsert`

## Proxy (`my_server/stack/proxy`)

### Cipher correctness
- `TestClientKeyTable1Seeds`
- `TestClientKeyTable2Seeds`
- `TestServerKeySeeds`
- `TestDumpAllTables`
- `TestClientEncryptDecryptRoundtrip`
- `TestServerEncryptDecryptRoundtrip`
- `TestChangeCode`
- `TestStreamStateCarries`
- `TestServerStreamStateCarries`
- `TestClientServerDifferent`
- `ExampleNewClientCipher`

### Routing and packet parsing
- `TestWouldSelfLoop`
- `TestPacketName`
- `TestPacketReaderSingleAndBuffered`
- `TestPacketReaderFragmentedAndMultiple`
- `TestPacketReaderRejectsInvalidLength`

### Capture format and state handling
- `TestConnTypeMappings`
- `TestRecorderRoundTripWithReadCapture`
- `TestReadCaptureBadMagic`
- `TestReadCaptureBadVersion`
- `TestConnStateDecryptDirection`
- `TestConnStateRekeyAppliesToBothDirections`
- `TestHandleRekeyDoesNotPanicOnShortPayloads`

## Game Server (`my_server/stack/game-server`)

### Cipher and packet layer
- `TestClientCipherRoundTrip`
- `TestServerCipherRoundTrip`
- `TestChangeCodeDeterministic`
- `TestBuildPacketAndPacketReader`
- `TestPacketReaderRejectsInvalidLength`
- `TestPacketNameKnownUnknown`

### Handler parsing and patching
- `TestParseGameAuthPayload`
- `TestParseGameAuthPayloadErrors`
- `TestParseRoleCreatePayload`
- `TestParseRoleCreatePayloadErrors`
- `TestBuildRoleCreateRespPayload`
- `TestDecodeUTF16LEZ`
- `TestPatchAuthPlayerInfoPayload`
- `TestPatchPlayerPayloads`
- `TestPatchPreScriptForNoChar`
- `TestPatchPreAndPostScriptForCharacter`
- `TestBuildNoCharPayloads`
- `TestShouldDumpPayload`
- `TestClampInt`

### Startup replay extraction
- `TestLoadStartupScript`
- `TestLoadStartupScriptErrors`
- `TestReadCaptureInvalidHeader`

### SQLite store
- `TestConsumeSessionLifecycle`
- `TestConsumeSessionRejectsMismatchAndExpiry`
- `TestCreateCharacterAndLookups`
- `TestIsUniqueConstraint`

## Coverage Snapshot

- `auth`: `70.0%`
- `auth/store`: `78.7%`
- `proxy`: `37.9%`
- `game-server`: `42.3%`
- `game-server/store`: `74.0%`

## High-Value Integration Gaps (Next)

- Full game login flow over `net.Pipe`: `0x2710 -> pre-script -> 0x2716 -> post-script -> first live packet`.
- Character creation end-to-end with live SQLite assertions (create, select, reconnect).
- Heartbeat longevity test (verify no disconnect over >60s under expected keepalive cadence).
- Proxy relay integration test with local echo backend to validate bidirectional forwarding and capture output together.
- Replay compatibility tests against multiple `.gwpk` captures (different account states and maps).
