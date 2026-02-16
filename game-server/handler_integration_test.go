package main

import (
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
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))

	_ = client.recvPacket(t, 2*time.Second) // post bootstrap packet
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
	client.sendPacket(t, MsgRoleSelectReq, buildRoleSelectPayload(username, "SecondSlot"))
	// 0x2716 may carry account username, not selected character name.
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(username, token))

	_ = client.recvPacket(t, 2*time.Second) // post bootstrap packet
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
	_ = client.recvPacket(t, 2*time.Second) // post bootstrap packet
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
		if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgLoginComplete {
			t.Fatalf("expected login complete, got 0x%04X", pkt.MsgType)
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
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = client.recvPacket(t, 2*time.Second) // post bootstrap packet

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
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	if pkt := client.recvPacket(t, 2*time.Second); pkt.MsgType != MsgLoginComplete {
		t.Fatalf("expected login complete, got 0x%04X", pkt.MsgType)
	}

	for i := 0; i < 3; i++ {
		client.sendPacket(t, MsgHeartbeatTick, nil)
		if got := client.recvPacket(t, 2*time.Second).MsgType; got != MsgCoreStateA {
			t.Fatalf("heartbeat %d expected 0x2720, got 0x%04X", i, got)
		}
		if got := client.recvPacket(t, 2*time.Second).MsgType; got != MsgCoreStateB {
			t.Fatalf("heartbeat %d expected 0x2721, got 0x%04X", i, got)
		}
		if got := client.recvPacket(t, 2*time.Second).MsgType; got != MsgCoreStateC {
			t.Fatalf("heartbeat %d expected 0x2729, got 0x%04X", i, got)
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

func TestGameHandlerBootstrapWorldPositionPersistsFromFullData(t *testing.T) {
	st, username, token, charName := seedGameDB(t, true)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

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
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = client.recvPacket(t, 2*time.Second) // 0x2723
	_ = client.recvPacket(t, 2*time.Second) // 0x2715
	clientConn.Close()
	<-done

	ch, err := st.GetCharacterByAccountAndName(context.Background(), 1, charName)
	if err != nil {
		t.Fatalf("GetCharacterByAccountAndName: %v", err)
	}
	if ch == nil {
		t.Fatalf("expected character")
	}
	if ch.MapID != 1112 || ch.X != 15.5 || ch.Y != -42.25 || ch.Z != 3.0 {
		t.Fatalf("bootstrap world mismatch: got map=%d pos=(%v,%v,%v)",
			ch.MapID, ch.X, ch.Y, ch.Z)
	}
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
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = client.recvPacket(t, 2*time.Second)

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
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &GameHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		script: &StartupScript{
			PreToken: []scriptedPacket{
				{MsgType: 0x2876, Payload: []byte{1, 2, 3}},
				{MsgType: MsgAuthPlayerInfo, Payload: make([]byte, 184)},
			},
			PostToken: []scriptedPacket{
				{MsgType: MsgPlayerFullData, Payload: make([]byte, 40)},
				{MsgType: MsgLoginComplete, Payload: []byte{}},
			},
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
	gotPre1 := client.recvPacket(t, 2*time.Second).MsgType
	gotPre2 := client.recvPacket(t, 2*time.Second).MsgType
	if gotPre1 != 0x2876 || gotPre2 != MsgAuthPlayerInfo {
		t.Fatalf("pre sequence mismatch: got [0x%04X 0x%04X]", gotPre1, gotPre2)
	}

	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))

	gotPost1 := client.recvPacket(t, 2*time.Second).MsgType
	gotPost2 := client.recvPacket(t, 2*time.Second).MsgType
	if gotPost1 != MsgPlayerFullData || gotPost2 != MsgLoginComplete {
		t.Fatalf("post sequence mismatch: got [0x%04X 0x%04X]", gotPost1, gotPost2)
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
	client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
	client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
	_ = client.recvPacket(t, 2*time.Second) // login complete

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
		client.sendPacket(t, MsgRoleSelectReq, []byte(charName+"\x00"))
		client.sendPacket(t, MsgAuthGameToken, buildGameAuthPayload(charName, token))
		for range post {
			_ = client.recvPacket(t, 2*time.Second)
		}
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
