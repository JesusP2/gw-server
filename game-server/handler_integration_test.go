package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"godswar-game/store"
	_ "modernc.org/sqlite"
)

type gameTestClient struct {
	conn       net.Conn
	sendCipher *Cipher
	recvCipher *Cipher
	reader     *PacketReader
}

func newGameTestClient(conn net.Conn) *gameTestClient {
	return &gameTestClient{
		conn:       conn,
		sendCipher: NewClientCipher(),
		recvCipher: NewClientCipher(),
		reader:     &PacketReader{},
	}
}

func (c *gameTestClient) sendPacket(t *testing.T, msgType uint16, payload []byte) {
	t.Helper()
	raw := BuildPacket(msgType, payload)
	c.sendCipher.DecryptClient(raw)
	_ = c.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.conn.Write(raw); err != nil {
		t.Fatalf("send packet 0x%04X: %v", msgType, err)
	}
}

func (c *gameTestClient) recvPacket(t *testing.T, timeout time.Duration) *Packet {
	t.Helper()
	buf := make([]byte, 4096)
	for {
		if pkt, ok := c.reader.Next(); ok {
			return pkt
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
		n, err := c.conn.Read(buf)
		if err != nil {
			t.Fatalf("recv packet: %v", err)
		}
		chunk := append([]byte(nil), buf[:n]...)
		c.recvCipher.DecryptClient(chunk)
		c.reader.Write(chunk)
	}
}

func (c *gameTestClient) recvPacketMaybe(timeout time.Duration) (*Packet, bool) {
	buf := make([]byte, 4096)
	for {
		if pkt, ok := c.reader.Next(); ok {
			return pkt, true
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
		n, err := c.conn.Read(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return nil, false
			}
			return nil, false
		}
		chunk := append([]byte(nil), buf[:n]...)
		c.recvCipher.DecryptClient(chunk)
		c.reader.Write(chunk)
	}
}

func recvBootstrapUntilLoginComplete(t *testing.T, c *gameTestClient) []*Packet {
	t.Helper()
	packets := make([]*Packet, 0, 64)
	for i := 0; i < 128; i++ {
		pkt := c.recvPacket(t, 2*time.Second)
		packets = append(packets, pkt)
		if pkt.MsgType == MsgLoginComplete {
			return packets
		}
	}
	t.Fatalf("bootstrap packet stream did not include login complete")
	return nil
}

func nthPacketByType(packets []*Packet, msgType uint16, n int) *Packet {
	if n < 1 {
		return nil
	}
	count := 0
	for _, pkt := range packets {
		if pkt.MsgType != msgType {
			continue
		}
		count++
		if count == n {
			return pkt
		}
	}
	return nil
}

func buildGameAuthPayload(username, token string) []byte {
	payload := make([]byte, 58)
	copy(payload[0:32], username)
	copy(payload[32:57], token)
	payload[57] = 0x01
	return payload
}

func buildRoleCreatePayload(name string) []byte {
	payload := make([]byte, 38)
	copy(payload[0:32], name)
	payload[32] = 1 // faction-ish
	payload[33] = 2 // class-ish
	payload = append(payload, utf16LEZ("For Sparta")...)
	return payload
}

func buildMovePayload(x, y, z float32) []byte {
	payload := make([]byte, 16)
	binary.LittleEndian.PutUint32(payload[0:4], 1)
	binary.LittleEndian.PutUint32(payload[4:8], mathFloat32Bits(x))
	binary.LittleEndian.PutUint32(payload[8:12], mathFloat32Bits(y))
	binary.LittleEndian.PutUint32(payload[12:16], mathFloat32Bits(z))
	return payload
}

func buildEquipmentSyncPayload(slot, itemID uint32) []byte {
	payload := make([]byte, 36)
	binary.LittleEndian.PutUint32(payload[4:8], 1)
	binary.LittleEndian.PutUint32(payload[12:16], slot)
	binary.LittleEndian.PutUint32(payload[16:20], itemID)
	binary.LittleEndian.PutUint32(payload[20:24], 0x4060CD75)
	return payload
}

func buildEquipmentProbePayload(slot, itemID uint32) []byte {
	payload := make([]byte, 48)
	binary.LittleEndian.PutUint32(payload[4:8], slot)
	binary.LittleEndian.PutUint32(payload[8:12], itemID)
	binary.LittleEndian.PutUint32(payload[12:16], 1)
	binary.LittleEndian.PutUint32(payload[16:20], 1)
	binary.LittleEndian.PutUint32(payload[20:24], 1)
	binary.LittleEndian.PutUint32(payload[24:28], 1)
	return payload
}

func buildEquipmentSyncHintPayload() []byte {
	payload := make([]byte, 8)
	binary.LittleEndian.PutUint32(payload[0:4], 0x36F4940E)
	binary.LittleEndian.PutUint32(payload[4:8], 1)
	return payload
}

func buildEquipmentProbeClearPayload(slot uint32) []byte {
	payload := make([]byte, 48)
	binary.LittleEndian.PutUint32(payload[4:8], slot)
	binary.LittleEndian.PutUint32(payload[8:12], ^uint32(3))
	binary.LittleEndian.PutUint32(payload[12:16], ^uint32(0))
	binary.LittleEndian.PutUint32(payload[16:20], ^uint32(0))
	binary.LittleEndian.PutUint32(payload[20:24], 0x01010101)
	// [24:28] intentionally zero to match observed live clear probe shape.
	return payload
}

func buildCharacterSyncMovePayload(fromSlot, toSlot int16) []byte {
	payload := make([]byte, 76)
	binary.LittleEndian.PutUint16(payload[6:8], uint16(fromSlot))
	binary.LittleEndian.PutUint16(payload[10:12], uint16(toSlot))
	binary.LittleEndian.PutUint32(payload[32:36], mathFloat32Bits(1))
	binary.LittleEndian.PutUint32(payload[52:56], mathFloat32Bits(1))
	binary.LittleEndian.PutUint32(payload[72:76], mathFloat32Bits(1))
	return payload
}

func buildRoleSelectPayload(accountName, characterName string) []byte {
	payload := make([]byte, 64)
	copy(payload[0:32], accountName)
	copy(payload[32:64], characterName)
	return payload
}

func seedGameDB(t *testing.T, withCharacter bool) (*store.SQLiteStore, string, string, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "game_handler_flow.db")
	st, err := store.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	defer rawDB.Close()

	username := "lotuz"
	token := "ABCDEFGHIJKLMNOPQRSTUVWXY" // exactly 25 bytes
	if _, err := rawDB.Exec(`INSERT INTO accounts(id, username, password_hash) VALUES(1, ?, '')`, username); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO sessions(token, account_id, username, expires_at, consumed_at, created_at)
		 VALUES(?, 1, ?, ?, NULL, CURRENT_TIMESTAMP)`,
		token, username, time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("insert session: %v", err)
	}

	charName := "HeroOne"
	if withCharacter {
		if _, err := st.CreateCharacter(context.Background(), 1, charName, 1, 0); err != nil {
			t.Fatalf("CreateCharacter: %v", err)
		}
	}
	return st, username, token, charName
}

func TestGameHandlerExistingCharacterPath(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 300 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))

	_ = recvBootstrapUntilLoginComplete(t, client)
	clientConn.Close()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "world-loop") {
			t.Fatalf("expected world-loop close/timeout error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("handler did not exit")
	}

	if h.state == nil || h.state.Phase != phaseWorldLoop {
		t.Fatalf("expected phaseWorldLoop, got %+v", h.state)
	}
	if h.state.SelectedCharacterName != charName {
		t.Fatalf("selected character: got %q want %q", h.state.SelectedCharacterName, charName)
	}
}

func TestGameHandlerRoleSelectUsesSecondCStringCharacterName(t *testing.T) {
	st, username, token, _ := seedGameDB(t, true)
	second, err := st.CreateCharacter(context.Background(), 1, "SecondSlot", 2, 1)
	if err != nil {
		t.Fatalf("CreateCharacter second slot: %v", err)
	}

	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 300 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, buildRoleSelectPayload(username, "SecondSlot"))
	// 0x2716 may carry account username, not selected character name.
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(username, token))

	_ = recvBootstrapUntilLoginComplete(t, client)
	clientConn.Close()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "world-loop") {
			t.Fatalf("expected world-loop close/timeout error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("handler did not exit")
	}

	if h.state.SelectedCharacterName != "SecondSlot" {
		t.Fatalf("selected character: got %q want %q", h.state.SelectedCharacterName, "SecondSlot")
	}
	if h.state.SelectedCharacterID != second.ID {
		t.Fatalf("selected character id: got %d want %d", h.state.SelectedCharacterID, second.ID)
	}
}

func TestGameHandlerNoCharacterCreatePath(t *testing.T) {
	st, username, token, _ := seedGameDB(t, false)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 300 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))

	// Consume no-character startup outputs until 0x2712 and 0x2733 are seen.
	sawPlayerInfo := false
	sawRoleText := false
	for i := 0; i < 8 && !(sawPlayerInfo && sawRoleText); i++ {
		pkt := client.recvPacket(t, 2*time.Second)
		if pkt.MsgType == MsgAuthPlayerInfo {
			sawPlayerInfo = true
		}
		if pkt.MsgType == MsgRoleSelectText {
			sawRoleText = true
		}
	}
	if !sawPlayerInfo || !sawRoleText {
		t.Fatalf("did not observe expected no-char bootstrap packets (2712=%v 2733=%v)", sawPlayerInfo, sawRoleText)
	}

	newName := "CreateMe"
	client.sendPacket(t, MsgRoleCreateReq, buildRoleCreatePayload(newName))
	resp := client.recvPacket(t, 2*time.Second)
	if resp.MsgType != MsgRoleCreateResp {
		t.Fatalf("expected 0x27B4 role create response, got 0x%04X", resp.MsgType)
	}
	if got := binary.LittleEndian.Uint32(resp.Payload[4:8]); got != 1 {
		t.Fatalf("role-create status: got %d want 1", got)
	}
	_ = client.recvPacket(t, 2*time.Second) // post-create tick

	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(newName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)
	clientConn.Close()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "world-loop") {
			t.Fatalf("expected world-loop close/timeout error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("handler did not exit")
	}

	ctx := context.Background()
	created, err := st.GetCharacterByAccountAndName(ctx, 1, newName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if created == nil {
		t.Fatalf("expected created character %q", newName)
	}
	if h.state.SelectedCharacterName != newName {
		t.Fatalf("selected character name: got %q want %q", h.state.SelectedCharacterName, newName)
	}
}

func TestGameHandlerBothAccountTypesSingleRun(t *testing.T) {
	runCase := func(withCharacter bool) {
		st, username, token, charName := seedGameDB(t, withCharacter)
		serverConn, clientConn := net.Pipe()
		defer clientConn.Close()

		h := &GameHandler{
			conn:       serverConn,
			recvCipher: NewClientCipher(),
			sendCipher: NewClientCipher(),
			reader:     &PacketReader{},
			store:      st,
			script: &StartupScript{
				PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
			},
			opts: HandlerOptions{IdleTimeout: 500 * time.Millisecond},
		}

		done := make(chan error, 1)
		go func() {
			defer serverConn.Close()
			done <- h.Handle()
		}()

		client := newGameTestClient(clientConn)
		client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))

		selectedName := charName
		if withCharacter {
			_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
			client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
		} else {
			selectedName = "DualRunCreate"
			sawRoleText := false
			for i := 0; i < 8 && !sawRoleText; i++ {
				if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType == MsgRoleSelectText {
					sawRoleText = true
				}
			}
			if !sawRoleText {
				t.Fatalf("no-character bootstrap did not emit role text")
			}
			client.sendPacket(t, MsgRoleCreateReq, buildRoleCreatePayload(selectedName))
			resp := client.recvPacket(t, 2*time.Second)
			if resp.MsgType != MsgRoleCreateResp {
				t.Fatalf("role create response type mismatch: got 0x%04X", resp.MsgType)
			}
			if got := binary.LittleEndian.Uint32(resp.Payload[4:8]); got != 1 {
				t.Fatalf("role create status mismatch: got %d want 1", got)
			}
			_ = client.recvPacket(t, 2*time.Second) // periodic role tick after create
		}

		client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(selectedName, token))
		_ = recvBootstrapUntilLoginComplete(t, client)

		clientConn.Close()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), "world-loop") {
				t.Fatalf("expected world-loop close/timeout error, got %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("handler did not exit")
		}

		if h.state == nil || h.state.SelectedCharacterName != selectedName {
			t.Fatalf("selected character mismatch: got %+v want %q", h.state, selectedName)
		}
	}

	runCase(true)
	runCase(false)
}

func TestGameHandlerMovementPersistsAndEmitsCoreState(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	client.sendPacket(t, MsgMoveUpdate, buildMovePayload(10.5, 20.5, 30.5))
	p1 := client.recvPacket(t, 2*time.Second)
	p2 := client.recvPacket(t, 2*time.Second)
	p3 := client.recvPacket(t, 2*time.Second)
	gotTypes := map[uint16]bool{p1.MsgType: true, p2.MsgType: true, p3.MsgType: true}
	if !gotTypes[MsgCoreStateA] || !gotTypes[MsgCoreStateB] || !gotTypes[MsgCoreStateC] {
		t.Fatalf("expected core state packets 0x2720/0x2721/0x2729, got: 0x%04X 0x%04X 0x%04X", p1.MsgType, p2.MsgType, p3.MsgType)
	}

	clientConn.Close()
	<-done

	ch, err := st.GetCharacterByAccountAndName(context.Background(), 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	if ch.X != 10.5 || ch.Y != 20.5 || ch.Z != 30.5 {
		t.Fatalf("movement not persisted: got (%v,%v,%v)", ch.X, ch.Y, ch.Z)
	}
}

func TestHeartbeatStartupCadenceAfterLoginComplete(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	expectedEntityID := uint32(ch.ID)

	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	for i := 0; i < 3; i++ {
		client.sendPacket(t, MsgHeartbeatTick, nil)
		pA := client.recvPacket(t, 2*time.Second)
		if got := pA.MsgType; got != MsgCoreStateA {
			t.Fatalf("heartbeat %d expected 0x2720, got 0x%04X", i, got)
		}
		if len(pA.Payload) < 4 {
			t.Fatalf("heartbeat %d 0x2720 short payload len=%d", i, len(pA.Payload))
		}
		if got := binary.LittleEndian.Uint32(pA.Payload[0:4]); got != expectedEntityID {
			t.Fatalf("heartbeat %d 0x2720 entity mismatch: got %d want %d", i, got, expectedEntityID)
		}

		pB := client.recvPacket(t, 2*time.Second)
		if got := pB.MsgType; got != MsgCoreStateB {
			t.Fatalf("heartbeat %d expected 0x2721, got 0x%04X", i, got)
		}

		pC := client.recvPacket(t, 2*time.Second)
		if got := pC.MsgType; got != MsgCoreStateC {
			t.Fatalf("heartbeat %d expected 0x2729, got 0x%04X", i, got)
		}
		if len(pC.Payload) < 4 {
			t.Fatalf("heartbeat %d 0x2729 short payload len=%d", i, len(pC.Payload))
		}
		if got := binary.LittleEndian.Uint32(pC.Payload[0:4]); got != expectedEntityID {
			t.Fatalf("heartbeat %d 0x2729 valueA mismatch: got %d want %d", i, got, expectedEntityID)
		}
	}

	clientConn.Close()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "world-loop") {
			t.Fatalf("expected world-loop close/timeout error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("handler did not exit")
	}
}

func TestGameHandlerBootstrapWorldPositionComesFromDB(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName before login: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character before login")
	}
	if err := st.UpdateCharacterPosition(ctx, ch.ID, 77, 41.25, 51.5, 61.75); err != nil {
		t.Fatalf("UpdateCharacterPosition: %v", err)
	}

	full := make([]byte, 0x40)
	binary.LittleEndian.PutUint32(full[0x30:0x34], 1112)
	binary.LittleEndian.PutUint32(full[0x34:0x38], mathFloat32Bits(15.5))
	binary.LittleEndian.PutUint32(full[0x38:0x3C], mathFloat32Bits(-42.25))
	binary.LittleEndian.PutUint32(full[0x3C:0x40], mathFloat32Bits(3.0))

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgPlayerFullData, Payload: full},
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 400 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	bootstrap := recvBootstrapUntilLoginComplete(t, client)
	fullPkt := nthPacketByType(bootstrap, MsgPlayerFullData, 1)
	if fullPkt == nil {
		t.Fatalf("expected bootstrap stream to include 0x2723 full-data packet")
	}
	if fullPkt.MsgType != MsgPlayerFullData || len(fullPkt.Payload) < 0x40 {
		t.Fatalf("expected 0x2723 full-data packet, got type=0x%04X len=%d", fullPkt.MsgType, len(fullPkt.Payload))
	}
	if gotMap := binary.LittleEndian.Uint32(fullPkt.Payload[0x30:0x34]); gotMap != 77 {
		t.Fatalf("boot full-data map mismatch: got %d want 77", gotMap)
	}
	if x := mathFloat32FromBits(binary.LittleEndian.Uint32(fullPkt.Payload[0x34:0x38])); x != 41.25 {
		t.Fatalf("boot full-data x mismatch: got %v want 41.25", x)
	}
	if y := mathFloat32FromBits(binary.LittleEndian.Uint32(fullPkt.Payload[0x38:0x3C])); y != 61.75 {
		t.Fatalf("boot full-data y mismatch: got %v want 61.75", y)
	}
	if z := mathFloat32FromBits(binary.LittleEndian.Uint32(fullPkt.Payload[0x3C:0x40])); z != 51.5 {
		t.Fatalf("boot full-data z mismatch: got %v want 51.5", z)
	}
	clientConn.Close()
	<-done

	ch, err = st.GetCharacterByAccountAndName(context.Background(), 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	if ch.MapID != 77 || ch.X != 41.25 || ch.Y != 51.5 || ch.Z != 61.75 {
		t.Fatalf("bootstrap world should stay DB-authored, got map=%d pos=(%v,%v,%v)",
			ch.MapID, ch.X, ch.Y, ch.Z)
	}
}

func TestGameHandlerBootstrapEquipmentSyncComesFromDB(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName before login: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character before login")
	}
	if err := st.UpsertEquipmentSlot(ctx, ch.ID, 2, 9001, 0); err != nil {
		t.Fatalf("UpsertEquipmentSlot: %v", err)
	}

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgEquipmentSync, Payload: buildEquipmentSyncPayload(2, 7777)},
				{MsgType: MsgEquipmentSync, Payload: buildEquipmentSyncPayload(7, 5555)},
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 400 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))

	bootstrap := recvBootstrapUntilLoginComplete(t, client)
	bySlot := map[uint32]*Packet{}
	for _, pkt := range bootstrap {
		if pkt.MsgType != MsgEquipmentSync || len(pkt.Payload) < 20 {
			continue
		}
		slot := binary.LittleEndian.Uint32(pkt.Payload[12:16])
		bySlot[slot] = pkt
	}
	slot2 := bySlot[2]
	if slot2 == nil {
		t.Fatalf("expected bootstrap stream to include slot=2 equipment sync packet")
	}
	if got := binary.LittleEndian.Uint32(slot2.Payload[16:20]); got != 9001 {
		t.Fatalf("slot=2 item mismatch: got %d want 9001", got)
	}
	slot7 := bySlot[7]
	if slot7 == nil {
		t.Fatalf("expected bootstrap stream to include slot=7 equipment sync packet")
	}
	if got := binary.LittleEndian.Uint32(slot7.Payload[16:20]); got != ^uint32(0) {
		t.Fatalf("slot=7 should use empty marker, got 0x%08X", got)
	}

	clientConn.Close()
	<-done
}

func TestGameHandlerIdleTimeout(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 150 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "idle timeout") {
			t.Fatalf("expected idle timeout error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("idle timeout test did not finish")
	}
}

func TestStartupSequenceSnapshotShape(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	expectedEntityID := uint32(ch.ID)

	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		opts:       HandlerOptions{IdleTimeout: 500 * time.Millisecond},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))

	bootstrap := recvBootstrapUntilLoginComplete(t, client)
	if len(bootstrap) < 8 {
		t.Fatalf("bootstrap packet stream too short: %d", len(bootstrap))
	}
	if bootstrap[0].MsgType != MsgPlayerFullData {
		t.Fatalf("expected first bootstrap packet 0x2723, got 0x%04X", bootstrap[0].MsgType)
	}
	if len(bootstrap[0].Payload) < 4 {
		t.Fatalf("expected 0x2723 payload >= 4 bytes, got %d", len(bootstrap[0].Payload))
	}
	if got := binary.LittleEndian.Uint32(bootstrap[0].Payload[0:4]); got != expectedEntityID {
		t.Fatalf("0x2723 entity mismatch: got %d want %d", got, expectedEntityID)
	}
	if pkt := nthPacketByType(bootstrap, MsgOpenViewMapID, 1); pkt == nil {
		t.Fatalf("expected bootstrap stream to include 0x2859")
	}
	if pkt := nthPacketByType(bootstrap, MsgNPCEntityData, 1); pkt == nil {
		t.Fatalf("expected bootstrap stream to include first 0x2731")
	} else {
		if len(pkt.Payload) < 4 {
			t.Fatalf("expected 0x2731 payload >= 4 bytes, got %d", len(pkt.Payload))
		}
		if got := binary.LittleEndian.Uint32(pkt.Payload[0:4]); got != expectedEntityID {
			t.Fatalf("0x2731 self entity mismatch: got %d want %d", got, expectedEntityID)
		}
	}
	if pkt := nthPacketByType(bootstrap, MsgNPCEntityData, 2); pkt == nil {
		t.Fatalf("expected bootstrap stream to include second 0x2731")
	}
	if pkt := nthPacketByType(bootstrap, MsgEquipmentSync, 1); pkt == nil {
		t.Fatalf("expected bootstrap stream to include 0x2748")
	}
	if pkt := nthPacketByType(bootstrap, MsgGuildRange, 1); pkt == nil {
		t.Fatalf("expected bootstrap stream to include 0x27FD")
	}
	if pkt := nthPacketByType(bootstrap, MsgUnknown27D4, 1); pkt == nil {
		t.Fatalf("expected bootstrap stream to include 0x27D4")
	}
	if bootstrap[len(bootstrap)-1].MsgType != MsgLoginComplete {
		t.Fatalf("expected bootstrap stream to end with 0x2715, got 0x%04X", bootstrap[len(bootstrap)-1].MsgType)
	}

	clientConn.Close()
	<-done
}

func TestGameplayHandlersCombatSkillQuestEquipmentAndSync(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	client.sendPacket(t, MsgCombatUpdate, []byte{4})
	c1 := client.recvPacket(t, 2*time.Second)
	c2 := client.recvPacket(t, 2*time.Second)
	c3 := client.recvPacket(t, 2*time.Second)
	gotCombat := map[uint16]bool{c1.MsgType: true, c2.MsgType: true, c3.MsgType: true}
	if !gotCombat[MsgCombatDamage] || !gotCombat[MsgCombatPerform] || !gotCombat[MsgCombatCluster] {
		t.Fatalf("combat response set mismatch: got 0x%04X 0x%04X 0x%04X", c1.MsgType, c2.MsgType, c3.MsgType)
	}

	skillPayload := make([]byte, 2)
	binary.LittleEndian.PutUint16(skillPayload, 101)
	client.sendPacket(t, MsgSkillUpgrade, skillPayload)
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgSkillUpgrade {
		t.Fatalf("skill response type mismatch: 0x%04X", pkt.MsgType)
	}

	questPayload := make([]byte, 5)
	binary.LittleEndian.PutUint32(questPayload[0:4], 77)
	questPayload[4] = 3
	client.sendPacket(t, MsgQuestNPC, questPayload)
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgQuestNPC {
		t.Fatalf("quest response type mismatch: 0x%04X", pkt.MsgType)
	}

	equipPayload := make([]byte, 8)
	binary.LittleEndian.PutUint32(equipPayload[0:4], 9001)
	binary.LittleEndian.PutUint32(equipPayload[4:8], 1)
	client.sendPacket(t, 0x2753, equipPayload)
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != 0x2753 {
		t.Fatalf("equip response type mismatch: 0x%04X", pkt.MsgType)
	}

	client.sendPacket(t, MsgCharacterSync, []byte{1, 2, 3})
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgCharacterSync {
		t.Fatalf("character sync response type mismatch: 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	stats, err := st.GetCharacterStats(ctx, ch.ID)
	if err != nil {
		t.Fatalf("GetCharacterStats: %v", err)
	}
	if stats.XP == 0 {
		t.Fatalf("expected non-zero XP after combat/quest")
	}
}

func TestRelogPreservesPositionEquipmentAndQuestProgress(t *testing.T) {
	st, username, token1, charName := seedGameDB(t, true)
	runSession := func(token string, post []scriptedPacket, act func(client *gameTestClient)) {
		serverConn, clientConn := net.Pipe()
		h := &GameHandler{
			conn:       serverConn,
			recvCipher: NewClientCipher(),
			sendCipher: NewClientCipher(),
			reader:     &PacketReader{},
			store:      st,
			script:     &StartupScript{PostToken: post},
			opts:       HandlerOptions{IdleTimeout: 2 * time.Second},
		}
		done := make(chan error, 1)
		go func() {
			defer serverConn.Close()
			done <- h.Handle()
		}()

		client := newGameTestClient(clientConn)
		client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
		_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
		client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
		client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
		_ = post
		_ = recvBootstrapUntilLoginComplete(t, client)
		act(client)
		clientConn.Close()
		<-done
	}

	// Session 1 mutates world/gameplay state.
	runSession(token1, []scriptedPacket{{MsgType: MsgLoginComplete, Payload: []byte{}}}, func(client *gameTestClient) {
		client.sendPacket(t, MsgMoveUpdate, buildMovePayload(41.25, 51.5, 61.75))
		_ = client.recvPacket(t, 2*time.Second)
		_ = client.recvPacket(t, 2*time.Second)
		_ = client.recvPacket(t, 2*time.Second)

		questPayload := make([]byte, 5)
		binary.LittleEndian.PutUint32(questPayload[0:4], 77)
		questPayload[4] = 3
		client.sendPacket(t, MsgQuestNPC, questPayload)
		_ = client.recvPacket(t, 2*time.Second)

		itemPayload := make([]byte, 8)
		binary.LittleEndian.PutUint32(itemPayload[0:4], 9001)
		binary.LittleEndian.PutUint32(itemPayload[4:8], 2)
		client.sendPacket(t, 0x2753, itemPayload)
		_ = client.recvPacket(t, 2*time.Second)

		client.sendPacket(t, MsgCombatUpdate, []byte{3})
		_ = client.recvPacket(t, 2*time.Second)
		_ = client.recvPacket(t, 2*time.Second)
		_ = client.recvPacket(t, 2*time.Second)
	})

	// Session 2 should restore state from DB.
	token2 := "ZYXWVUTSRQPONMLKJIHGFEDCB"
	if err := st.InsertSession(context.Background(), token2, 1, username, time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("InsertSession token2: %v", err)
	}

	var syncResp *Packet
	runSession(token2, []scriptedPacket{
		{MsgType: MsgPlayerFullData, Payload: make([]byte, 40)},
		{MsgType: MsgPlayerBrief, Payload: make([]byte, 0x60)},
		{MsgType: MsgLoginComplete, Payload: []byte{}},
	}, func(client *gameTestClient) {
		client.sendPacket(t, MsgCharacterSync, []byte{1})
		syncResp = client.recvPacket(t, 2*time.Second)
	})

	if syncResp == nil || syncResp.MsgType != MsgCharacterSync || len(syncResp.Payload) < 24 {
		t.Fatalf("invalid sync response: %+v", syncResp)
	}
	x := mathFloat32FromBits(binary.LittleEndian.Uint32(syncResp.Payload[12:16]))
	y := mathFloat32FromBits(binary.LittleEndian.Uint32(syncResp.Payload[16:20]))
	z := mathFloat32FromBits(binary.LittleEndian.Uint32(syncResp.Payload[20:24]))
	if x != 41.25 || y != 51.5 || z != 61.75 {
		t.Fatalf("relog sync position mismatch: got (%v,%v,%v)", x, y, z)
	}

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	if ch.X != 41.25 || ch.Y != 51.5 || ch.Z != 61.75 {
		t.Fatalf("persisted character position mismatch: (%v,%v,%v)", ch.X, ch.Y, ch.Z)
	}

	questProgress, err := st.GetQuestProgress(ctx, ch.ID, 77)
	if err != nil {
		t.Fatalf("GetQuestProgress: %v", err)
	}
	if questProgress != 3 {
		t.Fatalf("quest progress mismatch: got %d want 3", questProgress)
	}

	equipItem, err := st.GetAnyEquipmentItemID(ctx, ch.ID)
	if err != nil {
		t.Fatalf("GetAnyEquipmentItemID: %v", err)
	}
	if equipItem != 9001 {
		t.Fatalf("equipment item mismatch: got %d want 9001", equipItem)
	}
}

func TestEquipmentSyncEquipAndUnequip(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	positiveProbePayload := buildEquipmentProbePayload(2, 9001)
	client.sendPacket(t, 0x2782, positiveProbePayload)
	if pkt, ok := client.recvPacketMaybe(150 * time.Millisecond); ok {
		t.Fatalf("positive probe should not emit immediate ack, got 0x%04X", pkt.MsgType)
	}

	equipPayload := buildEquipmentSyncPayload(2, 9001)
	client.sendPacket(t, MsgEquipmentSync, equipPayload)
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("equip sync response type mismatch: 0x%04X", pkt.MsgType)
	} else {
		if len(pkt.Payload) < 36 {
			t.Fatalf("equip sync payload too short: %d", len(pkt.Payload))
		}
		if bytes.Equal(pkt.Payload[28:36], equipPayload[28:36]) {
			t.Fatalf("equip sync tail should be server-patched")
		}
		if got := binary.LittleEndian.Uint32(pkt.Payload[32:36]); got != equipmentSyncAckSessionTag {
			t.Fatalf("equip sync session tag mismatch: got 0x%08X want 0x%08X", got, equipmentSyncAckSessionTag)
		}
	}

	probePayload := buildEquipmentProbePayload(1, ^uint32(3))
	client.sendPacket(t, 0x2782, probePayload)
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDelta {
		t.Fatalf("equip probe delta response type mismatch: 0x%04X", pkt.MsgType)
	} else {
		if len(pkt.Payload) < 56 {
			t.Fatalf("equip probe delta payload too short: %d", len(pkt.Payload))
		}
		if got := binary.LittleEndian.Uint32(pkt.Payload[52:56]); got != 9001 {
			t.Fatalf("equip probe delta item mismatch: got %d want 9001", got)
		}
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDeltaAck {
		t.Fatalf("equip probe delta ack response type mismatch: 0x%04X", pkt.MsgType)
	}

	unequipPayload := buildEquipmentSyncPayload(2, ^uint32(0))
	client.sendPacket(t, MsgEquipmentSync, unequipPayload)
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("unequip sync response type mismatch: 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}

	itemID, err := st.GetAnyEquipmentItemID(ctx, ch.ID)
	if err != nil {
		t.Fatalf("GetAnyEquipmentItemID: %v", err)
	}
	if itemID != 0 {
		t.Fatalf("expected unequipped item id 0, got %d", itemID)
	}
}

func TestEquipmentSyncHintPrimedFlowEmitsDeltaBeforeSync(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	client.sendPacket(t, MsgEquipmentSyncHint, buildEquipmentSyncHintPayload())
	client.sendPacket(t, 0x2782, buildEquipmentProbePayload(1, 9001))
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(1, 9001))

	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDelta {
		t.Fatalf("expected equipment delta, got 0x%04X", pkt.MsgType)
	} else if len(pkt.Payload) < 56 {
		t.Fatalf("equipment delta payload too short: %d", len(pkt.Payload))
	} else if got := binary.LittleEndian.Uint32(pkt.Payload[52:56]); got != 9001 {
		t.Fatalf("equipment delta item mismatch: got %d want 9001", got)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDeltaAck {
		t.Fatalf("expected equipment delta ack, got 0x%04X", pkt.MsgType)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Without a new 0x27D8 hint, follow-up sync should not emit another delta burst.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(1, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("follow-up equipment sync response type mismatch: 0x%04X", pkt.MsgType)
	}
	if pkt, ok := client.recvPacketMaybe(150 * time.Millisecond); ok {
		t.Fatalf("unexpected extra packet after follow-up sync: 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	slots, err := st.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	got := map[int]int{}
	for _, slot := range slots {
		got[slot.Slot] = slot.ItemID
	}
	if got[1] != 9001 {
		t.Fatalf("expected persisted slot 1 item 9001, got %d", got[1])
	}
	if got[2] != 0 {
		t.Fatalf("expected persisted slot 2 item 0, got %d", got[2])
	}
}

func TestEquipmentProbeClearSignalClearsSlotAndEmitsZeroDelta(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	// Equip first so we have a non-zero slot state.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(1, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Clear-signal probe should force zero delta + zero-slot state.
	client.sendPacket(t, 0x2782, buildEquipmentProbeClearPayload(1))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDelta {
		t.Fatalf("expected equipment delta, got 0x%04X", pkt.MsgType)
	} else if len(pkt.Payload) < 56 {
		t.Fatalf("equipment delta payload too short: %d", len(pkt.Payload))
	} else if got := binary.LittleEndian.Uint32(pkt.Payload[52:56]); got != 0 {
		t.Fatalf("equipment delta item mismatch: got %d want 0", got)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDeltaAck {
		t.Fatalf("expected equipment delta ack, got 0x%04X", pkt.MsgType)
	}

	// Follow-up negative probe should no longer resurrect old item.
	client.sendPacket(t, 0x2782, buildEquipmentProbePayload(1, ^uint32(3)))
	if pkt, ok := client.recvPacketMaybe(150 * time.Millisecond); ok {
		t.Fatalf("unexpected packet after cleared probe fallback: 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	itemID, err := st.GetAnyEquipmentItemID(ctx, ch.ID)
	if err != nil {
		t.Fatalf("GetAnyEquipmentItemID: %v", err)
	}
	if itemID != 0 {
		t.Fatalf("expected cleared equipment item id 0, got %d", itemID)
	}
}

func TestEquipmentProbePairWithoutClientSyncStillEmitsSyntheticSyncAck(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	// Prime sync template from a regular equip sync roundtrip.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(2, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Probe pair without a client 0x2748 should still produce delta+ack+synthetic 0x2748.
	client.sendPacket(t, MsgEquipmentSyncHint, buildEquipmentSyncHintPayload())
	client.sendPacket(t, 0x2782, buildEquipmentProbePayload(1, 9001))
	client.sendPacket(t, 0x2782, buildEquipmentProbeClearPayload(2))

	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDelta {
		t.Fatalf("expected equipment delta, got 0x%04X", pkt.MsgType)
	} else if len(pkt.Payload) < 56 {
		t.Fatalf("equipment delta payload too short: %d", len(pkt.Payload))
	} else if got := binary.LittleEndian.Uint32(pkt.Payload[52:56]); got != 0 {
		t.Fatalf("equipment delta item mismatch: got %d want 0", got)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDeltaAck {
		t.Fatalf("expected equipment delta ack, got 0x%04X", pkt.MsgType)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected synthetic equipment sync ack, got 0x%04X", pkt.MsgType)
	} else {
		if len(pkt.Payload) < 20 {
			t.Fatalf("synthetic equipment sync payload too short: %d", len(pkt.Payload))
		}
		if gotSlot := binary.LittleEndian.Uint32(pkt.Payload[12:16]); gotSlot != 1 {
			t.Fatalf("synthetic equipment sync slot mismatch: got %d want 1", gotSlot)
		}
		if gotItem := binary.LittleEndian.Uint32(pkt.Payload[16:20]); gotItem != 9001 {
			t.Fatalf("synthetic equipment sync item mismatch: got %d want 9001", gotItem)
		}
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	slots, err := st.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	got := map[int]int{}
	for _, slot := range slots {
		got[slot.Slot] = slot.ItemID
	}
	if got[1] != 9001 {
		t.Fatalf("expected persisted slot 1 item 9001, got %d", got[1])
	}
	if got[2] != 0 {
		t.Fatalf("expected persisted slot 2 item 0, got %d", got[2])
	}
}

func TestEquipmentProbePairClearThenPositiveEmitsSyntheticSyncAck(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	// Prime sync template from a regular equip sync roundtrip.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(2, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Some live flows arrive as clear probe first, then positive item probe.
	client.sendPacket(t, MsgEquipmentSyncHint, buildEquipmentSyncHintPayload())
	client.sendPacket(t, 0x2782, buildEquipmentProbeClearPayload(2))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDelta {
		t.Fatalf("expected equipment delta after clear probe, got 0x%04X", pkt.MsgType)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDeltaAck {
		t.Fatalf("expected equipment delta ack after clear probe, got 0x%04X", pkt.MsgType)
	}

	client.sendPacket(t, 0x2782, buildEquipmentProbePayload(1, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected synthetic equipment sync ack after clear->positive probes, got 0x%04X", pkt.MsgType)
	} else {
		if len(pkt.Payload) < 24 {
			t.Fatalf("synthetic equipment sync payload too short: %d", len(pkt.Payload))
		}
		if gotSlot := binary.LittleEndian.Uint32(pkt.Payload[12:16]); gotSlot != 1 {
			t.Fatalf("synthetic equipment sync slot mismatch: got %d want 1", gotSlot)
		}
		if gotItem := binary.LittleEndian.Uint32(pkt.Payload[16:20]); gotItem != 9001 {
			t.Fatalf("synthetic equipment sync item mismatch: got %d want 9001", gotItem)
		}
		wantToken := deriveEquipmentSyncTokenFromHint(0x36F4940E)
		if gotToken := binary.LittleEndian.Uint32(pkt.Payload[20:24]); gotToken != wantToken {
			t.Fatalf("synthetic equipment sync token mismatch: got 0x%08X want 0x%08X", gotToken, wantToken)
		}
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	slots, err := st.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	got := map[int]int{}
	for _, slot := range slots {
		got[slot.Slot] = slot.ItemID
	}
	if got[1] != 9001 {
		t.Fatalf("expected persisted slot 1 item 9001, got %d", got[1])
	}
	if got[2] != 0 {
		t.Fatalf("expected persisted slot 2 item 0, got %d", got[2])
	}
}

func TestCharacterSyncMoveHintClearsSourceOnDirectEquipmentSync(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	// Seed source slot with an equipped item.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(7, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected first equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Real drag flows send 0x2744 with source/destination slots before inventory probes/sync.
	client.sendPacket(t, MsgCharacterSync, buildCharacterSyncMovePayload(7, 1))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgCharacterSync {
		t.Fatalf("expected character sync ack, got 0x%04X", pkt.MsgType)
	}

	// Destination sync arrives without an explicit clear probe for source slot.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(1, 9001))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected second equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}

	slots, err := st.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	got := map[int]int{}
	for _, slot := range slots {
		got[slot.Slot] = slot.ItemID
	}
	if got[1] != 9001 {
		t.Fatalf("expected persisted slot 1 item 9001, got %d", got[1])
	}
	if got[7] != 0 {
		t.Fatalf("expected source slot 7 to be cleared, got %d", got[7])
	}
}

func TestCharacterSyncMoveHintFallsBackToUniqueItemSource(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	// Seed one item in slot 16.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(16, 8040))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected seed equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Simulate a stale move hint source (0->15) while item actually sits in slot 16.
	client.sendPacket(t, MsgCharacterSync, buildCharacterSyncMovePayload(0, 15))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgCharacterSync {
		t.Fatalf("expected character sync ack, got 0x%04X", pkt.MsgType)
	}
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(15, 8040))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected move equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}

	slots, err := st.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	got := map[int]int{}
	for _, slot := range slots {
		got[slot.Slot] = slot.ItemID
	}
	if got[15] != 8040 {
		t.Fatalf("expected destination slot 15 item 8040, got %d", got[15])
	}
	if got[16] != 0 {
		t.Fatalf("expected inferred source slot 16 to be cleared, got %d", got[16])
	}
}

func TestEquipmentProbeMoveDeduplicatesDuplicateItemSlots(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PostToken: []scriptedPacket{
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
		},
		opts: HandlerOptions{IdleTimeout: 2 * time.Second},
	}

	done := make(chan error, 1)
	go func() {
		defer serverConn.Close()
		done <- h.Handle()
	}()

	client := newGameTestClient(clientConn)
	client.sendPacket(t, MsgAuthGameLogin, buildGameAuthPayload(username, token))
	_ = client.recvPacket(t, 2*time.Second) // pre-0x2716 AUTH_PLAYER_INFO
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = recvBootstrapUntilLoginComplete(t, client)

	// Create stale duplicate state (same item id in two slots), as observed in live runs.
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(14, 8040))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected first equipment sync ack, got 0x%04X", pkt.MsgType)
	}
	client.sendPacket(t, MsgEquipmentSync, buildEquipmentSyncPayload(16, 8040))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected second equipment sync ack, got 0x%04X", pkt.MsgType)
	}

	// Move item to slot 9 using the same clear+positive probe pattern from live captures.
	client.sendPacket(t, MsgCharacterSync, buildCharacterSyncMovePayload(0, 9))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgCharacterSync {
		t.Fatalf("expected character sync ack, got 0x%04X", pkt.MsgType)
	}
	client.sendPacket(t, 0x2782, buildEquipmentProbeClearPayload(0))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDelta {
		t.Fatalf("expected equipment delta after clear probe, got 0x%04X", pkt.MsgType)
	}
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentDeltaAck {
		t.Fatalf("expected equipment delta ack after clear probe, got 0x%04X", pkt.MsgType)
	}
	client.sendPacket(t, 0x2782, buildEquipmentProbePayload(9, 8040))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgEquipmentSync {
		t.Fatalf("expected synthetic equipment sync after positive probe, got 0x%04X", pkt.MsgType)
	}

	clientConn.Close()
	<-done

	ctx := context.Background()
	ch, err := st.GetCharacterByAccountAndName(ctx, 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	slots, err := st.ListEquipmentSlots(ctx, ch.ID)
	if err != nil {
		t.Fatalf("ListEquipmentSlots: %v", err)
	}
	got := map[int]int{}
	for _, slot := range slots {
		got[slot.Slot] = slot.ItemID
	}
	if got[9] != 8040 {
		t.Fatalf("expected destination slot 9 item 8040, got %d", got[9])
	}
	if got[14] != 0 {
		t.Fatalf("expected duplicate slot 14 to be cleared, got %d", got[14])
	}
	if got[16] != 0 {
		t.Fatalf("expected duplicate slot 16 to be cleared, got %d", got[16])
	}
}
