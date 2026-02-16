package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"godswar-game/store"
	_ "modernc.org/sqlite"
)

func newReplayHandlerFactory(st store.Store, script *StartupScript, idle time.Duration) func(net.Conn) *GameHandler {
	return func(serverConn net.Conn) *GameHandler {
		return &GameHandler{
			conn:       serverConn,
			recvCipher: NewClientCipher(),
			sendCipher: NewClientCipher(),
			reader:     &PacketReader{},
			store:      st,
			script:     script,
			opts:       HandlerOptions{IdleTimeout: idle},
		}
	}
}

func TestReplayPackExistingCharacterLogin(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	script := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}
	replay := ReplayScript{
		Name: "existing_character_login",
		ClientPackets: []ReplayPacket{
			{MsgType: MsgAuthGameLogin, Payload: buildGameAuthPayload(username, token)},
			{MsgType: MsgRoleSelectReq, Payload: []byte(charName + "\x00")},
			{MsgType: MsgAuthGameToken, Payload: buildGameAuthPayload(charName, token)},
		},
		StrictExpected: []uint16{MsgLoginComplete},
	}
	if _, err := RunReplayScript(newReplayHandlerFactory(st, script, 200*time.Millisecond), replay, 3*time.Second); err != nil {
		t.Fatalf("RunReplayScript existing login: %v", err)
	}
}

func TestReplayPackNewAccountCreate(t *testing.T) {
	st, username, token, _ := seedGameDB(t, false)
	script := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}
	replay := ReplayScript{
		Name: "new_account_create",
		ClientPackets: []ReplayPacket{
			{MsgType: MsgAuthGameLogin, Payload: buildGameAuthPayload(username, token)},
			{MsgType: MsgRoleCreateReq, Payload: buildRoleCreatePayload("ReplayCreate")},
			{MsgType: MsgAuthGameToken, Payload: buildGameAuthPayload("ReplayCreate", token)},
		},
		StrictExpected: []uint16{MsgAuthPlayerInfo, MsgRoleSelectTick, MsgRoleSelectText, MsgRoleCreateResp, MsgLoginComplete},
	}
	if _, err := RunReplayScript(newReplayHandlerFactory(st, script, 300*time.Millisecond), replay, 4*time.Second); err != nil {
		t.Fatalf("RunReplayScript new account create: %v", err)
	}
}

func TestReplayPackCombatSession(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	script := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}
	replay := ReplayScript{
		Name: "combat_session",
		ClientPackets: []ReplayPacket{
			{MsgType: MsgAuthGameLogin, Payload: buildGameAuthPayload(username, token)},
			{MsgType: MsgRoleSelectReq, Payload: []byte(charName + "\x00")},
			{MsgType: MsgAuthGameToken, Payload: buildGameAuthPayload(charName, token)},
			{MsgType: MsgCombatUpdate, Payload: []byte{1}},
		},
		StrictExpected:   []uint16{MsgLoginComplete, MsgCombatDamage, MsgCombatPerform, MsgCombatCluster},
		TolerantExpected: []uint16{MsgCombatDamage, MsgCombatPerform, MsgCombatCluster},
	}
	if _, err := RunReplayScript(newReplayHandlerFactory(st, script, 300*time.Millisecond), replay, 4*time.Second); err != nil {
		t.Fatalf("RunReplayScript combat session: %v", err)
	}
}

func TestReplayPackQuestUpgradeSession(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	script := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}
	questPayload := make([]byte, 5)
	binary.LittleEndian.PutUint32(questPayload[0:4], 77)
	questPayload[4] = 3
	itemPayload := make([]byte, 8)
	binary.LittleEndian.PutUint32(itemPayload[0:4], 9001)
	binary.LittleEndian.PutUint32(itemPayload[4:8], 1)
	skillPayload := make([]byte, 2)
	binary.LittleEndian.PutUint16(skillPayload[0:2], 101)

	replay := ReplayScript{
		Name: "quest_upgrade_session",
		ClientPackets: []ReplayPacket{
			{MsgType: MsgAuthGameLogin, Payload: buildGameAuthPayload(username, token)},
			{MsgType: MsgRoleSelectReq, Payload: []byte(charName + "\x00")},
			{MsgType: MsgAuthGameToken, Payload: buildGameAuthPayload(charName, token)},
			{MsgType: MsgQuestNPC, Payload: questPayload},
			{MsgType: 0x2753, Payload: itemPayload},
			{MsgType: MsgSkillUpgrade, Payload: skillPayload},
		},
		StrictExpected:   []uint16{MsgLoginComplete},
		TolerantExpected: []uint16{MsgQuestNPC, 0x2753, MsgSkillUpgrade},
	}
	if _, err := RunReplayScript(newReplayHandlerFactory(st, script, 300*time.Millisecond), replay, 4*time.Second); err != nil {
		t.Fatalf("RunReplayScript quest+upgrade session: %v", err)
	}
}

func TestExtractGameClientPacketsFromCapture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay_extract.gwpk")
	records := []captureRecord{
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameLogin, Payload: []byte{1}},
		{Direction: dirS2C, ConnType: connGame, MsgType: MsgAuthPlayerInfo, Payload: []byte{2}},
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameToken, Payload: []byte{3}},
	}
	writeCaptureFile(t, path, records)

	packets, err := ExtractGameClientPacketsFromCapture(path, true)
	if err != nil {
		t.Fatalf("ExtractGameClientPacketsFromCapture: %v", err)
	}
	if len(packets) != 2 {
		t.Fatalf("expected 2 C->S game packets, got %d", len(packets))
	}
	if packets[0].MsgType != MsgAuthGameLogin || packets[1].MsgType != MsgAuthGameToken {
		t.Fatalf("unexpected extracted packet types: 0x%04X 0x%04X", packets[0].MsgType, packets[1].MsgType)
	}
}

func TestScriptDrivenEndToEndFromCapture(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	script := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}

	path := filepath.Join(t.TempDir(), "scripted_e2e.gwpk")
	writeCaptureFile(t, path, []captureRecord{
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameLogin, Payload: buildGameAuthPayload(username, token)},
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgRoleSelectReq, Payload: []byte(charName + "\x00")},
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameToken, Payload: buildGameAuthPayload(charName, token)},
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgHeartbeatTick, Payload: nil},
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgCombatUpdate, Payload: []byte{2}},
	})

	clientPackets, err := ExtractGameClientPacketsFromCapture(path, true)
	if err != nil {
		t.Fatalf("ExtractGameClientPacketsFromCapture scripted e2e: %v", err)
	}

	replay := ReplayScript{
		Name:             "scripted_capture_e2e",
		ClientPackets:    clientPackets,
		StrictExpected:   []uint16{MsgLoginComplete},
		TolerantExpected: []uint16{MsgCoreStateA, MsgCombatDamage, MsgCombatPerform, MsgCombatCluster},
	}
	if _, err := RunReplayScript(newReplayHandlerFactory(st, script, 2*time.Second), replay, 5*time.Second); err != nil {
		t.Fatalf("RunReplayScript scripted e2e: %v", err)
	}
}

func TestReplayPackHeartbeatSoak30MinEquivalent(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	script := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}

	const heartbeatCount = (30 * 60) / 2 // 2-second heartbeat cadence over 30 minutes.
	clientPackets := make([]ReplayPacket, 0, 3+heartbeatCount)
	clientPackets = append(clientPackets,
		ReplayPacket{MsgType: MsgAuthGameLogin, Payload: buildGameAuthPayload(username, token)},
		ReplayPacket{MsgType: MsgRoleSelectReq, Payload: []byte(charName + "\x00")},
		ReplayPacket{MsgType: MsgAuthGameToken, Payload: buildGameAuthPayload(charName, token)},
	)
	for i := 0; i < heartbeatCount; i++ {
		clientPackets = append(clientPackets, ReplayPacket{MsgType: MsgHeartbeatTick, Payload: nil})
	}

	replay := ReplayScript{
		Name:             "heartbeat_soak_30m_equivalent",
		ClientPackets:    clientPackets,
		StrictExpected:   []uint16{MsgLoginComplete},
		TolerantExpected: []uint16{MsgCoreStateA, MsgCoreStateB, MsgCoreStateC},
		StepDelay:        time.Millisecond,
	}
	res, err := RunReplayScript(newReplayHandlerFactory(st, script, 3*time.Second), replay, 12*time.Second)
	if err != nil {
		t.Fatalf("RunReplayScript heartbeat soak: %v", err)
	}

	for _, msgType := range []uint16{MsgCoreStateA, MsgCoreStateB, MsgCoreStateC} {
		if got := countObservedType(res.ObservedTypes, msgType); got < heartbeatCount {
			t.Fatalf("expected at least %d packets of type 0x%04X, got %d", heartbeatCount, msgType, got)
		}
	}
}

func countObservedType(observed []uint16, msgType uint16) int {
	count := 0
	for _, got := range observed {
		if got == msgType {
			count++
		}
	}
	return count
}

func seedReplayStoreWithCredentials(t *testing.T, username, token, characterName string) store.Store {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "baseline_replay.db")
	st, err := store.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	if _, err := rawDB.Exec(`INSERT INTO accounts(id, username, password_hash) VALUES(1, ?, '')`, username); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if err := st.InsertSession(context.Background(), token, 1, username, time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	if _, err := st.CreateCharacter(context.Background(), 1, characterName, 1, 0); err != nil {
		t.Fatalf("create character: %v", err)
	}
	return st
}

func TestReplayPackBaselineCaptureSmoke(t *testing.T) {
	baseCapture := filepath.Clean("../captures/baseline_20260216/capture_20260216_115942.gwpk")
	if _, err := os.Stat(baseCapture); err != nil {
		t.Skipf("baseline capture not found: %v", err)
	}

	clientPackets, err := ExtractGameClientPacketsFromCapture(baseCapture, true)
	if err != nil {
		t.Fatalf("ExtractGameClientPacketsFromCapture baseline: %v", err)
	}
	if len(clientPackets) < 3 {
		t.Fatalf("baseline capture has too few C->S packets for replay: %d", len(clientPackets))
	}
	if len(clientPackets) > 240 {
		clientPackets = clientPackets[:240]
	}

	// Build a deterministic handshake subset where 0x2710 and 0x2716 carry
	// the same token (required by local handler contract).
	var (
		loginIdx, tokenIdx = -1, -1
		selectIdx          = -1
		username           string
		token              string
		characterName      string
	)
	for i := range clientPackets {
		if clientPackets[i].MsgType != MsgAuthGameLogin {
			continue
		}
		loginUser, loginToken, _, err := parseGameAuthPayload(clientPackets[i].Payload)
		if err != nil {
			continue
		}
		for j := i + 1; j < len(clientPackets); j++ {
			msg := clientPackets[j]
			if msg.MsgType == MsgAuthGameLogin {
				break
			}
			if msg.MsgType != MsgAuthGameToken {
				continue
			}
			gameUser, gameToken, _, err := parseGameAuthPayload(msg.Payload)
			if err != nil || gameToken != loginToken {
				continue
			}
			loginIdx = i
			tokenIdx = j
			username = loginUser
			token = loginToken
			characterName = gameUser
			break
		}
		if loginIdx >= 0 {
			break
		}
	}
	if loginIdx < 0 || tokenIdx < 0 {
		t.Fatalf("failed to derive baseline handshake subset with matching token")
	}
	for i := loginIdx + 1; i < tokenIdx; i++ {
		if clientPackets[i].MsgType == MsgRoleSelectReq {
			selectIdx = i
			if name := trimNullString(clientPackets[i].Payload[:minInt(len(clientPackets[i].Payload), 32)]); name != "" {
				characterName = name
			}
			break
		}
	}
	if characterName == "" {
		characterName = username
	}

	handshake := []ReplayPacket{clientPackets[loginIdx]}
	if selectIdx >= 0 {
		handshake = append(handshake, clientPackets[selectIdx])
	}
	handshake = append(handshake, clientPackets[tokenIdx])
	clientPackets = handshake

	st := seedReplayStoreWithCredentials(t, username, token, characterName)
	startup := &StartupScript{
		PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
	}
	replay := ReplayScript{
		Name:           "baseline_capture_smoke",
		ClientPackets:  clientPackets,
		StrictExpected: []uint16{MsgLoginComplete},
	}
	if _, err := RunReplayScript(newReplayHandlerFactory(st, startup, 3*time.Second), replay, 15*time.Second); err != nil {
		t.Fatalf("RunReplayScript baseline smoke: %v", err)
	}
}
