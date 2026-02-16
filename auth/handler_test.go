package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"godswar-auth/store"
)

type authTestClient struct {
	conn       net.Conn
	sendCipher *Cipher
	recvCipher *Cipher
	reader     *PacketReader
}

func newAuthTestClient(t *testing.T, conn net.Conn) *authTestClient {
	t.Helper()
	return &authTestClient{
		conn:       conn,
		sendCipher: NewClientCipher(),
		recvCipher: NewClientCipher(),
		reader:     &PacketReader{},
	}
}

func (c *authTestClient) sendPacket(t *testing.T, msgType uint16, payload []byte) {
	t.Helper()
	raw := BuildPacket(msgType, payload)
	c.sendCipher.DecryptClient(raw)
	if _, err := c.conn.Write(raw); err != nil {
		t.Fatalf("send packet 0x%04X: %v", msgType, err)
	}
}

func (c *authTestClient) recvPacket(t *testing.T) *Packet {
	t.Helper()
	buf := make([]byte, 4096)
	for {
		if pkt, ok := c.reader.Next(); ok {
			return pkt
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := c.conn.Read(buf)
		if err != nil {
			t.Fatalf("recv packet: %v", err)
		}
		chunk := append([]byte(nil), buf[:n]...)
		c.recvCipher.DecryptClient(chunk)
		c.reader.Write(chunk)
	}
}

func newAuthTestStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "auth_handler_test.db")
	st, err := store.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() {
		_ = st.Close()
	})
	return st
}

func TestAuthHandlerFullHandshake(t *testing.T) {
	st := newAuthTestStore(t)
	sessions := NewSessionManager()

	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &AuthHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		sessions:   sessions,
		serverList: []ServerEntry{
			{Name: "Origin", ID: 1},
			{Name: "Olympus", ID: 2},
		},
		gameHost: "127.1.1.110",
		gamePort: 13333,
	}

	done := make(chan error, 1)
	go func() {
		done <- h.Handle()
	}()

	client := newAuthTestClient(t, clientConn)

	client.sendPacket(t, MsgAuthLoginReq, make([]byte, 136))

	pkt := client.recvPacket(t)
	if pkt.MsgType != MsgAuthAck {
		t.Fatalf("expected AUTH_ACK, got 0x%04X", pkt.MsgType)
	}
	if got := binary.LittleEndian.Uint32(pkt.Payload); got != 1 {
		t.Fatalf("AUTH_ACK status: got %d want 1", got)
	}

	pkt = client.recvPacket(t)
	if pkt.MsgType != MsgAuthServerName || testTrimNullString(pkt.Payload[:32]) != "Origin" {
		t.Fatalf("expected first server name Origin, got type=0x%04X name=%q", pkt.MsgType, testTrimNullString(pkt.Payload[:32]))
	}
	pkt = client.recvPacket(t)
	if pkt.MsgType != MsgAuthServerName || testTrimNullString(pkt.Payload[:32]) != "Olympus" {
		t.Fatalf("expected second server name Olympus, got type=0x%04X name=%q", pkt.MsgType, testTrimNullString(pkt.Payload[:32]))
	}

	loginData := make([]byte, 44)
	copy(loginData, "lotuz")
	client.sendPacket(t, MsgAuthLoginData, loginData)
	pkt = client.recvPacket(t)
	if pkt.MsgType != MsgAuthServerInfo || testTrimNullString(pkt.Payload[32:64]) != "Origin" {
		t.Fatalf("expected first SERVER_INFO Origin, got 0x%04X name=%q", pkt.MsgType, testTrimNullString(pkt.Payload[32:64]))
	}

	client.sendPacket(t, MsgAuthLoginData, loginData)
	pkt = client.recvPacket(t)
	if pkt.MsgType != MsgAuthServerInfo || testTrimNullString(pkt.Payload[32:64]) != "Olympus" {
		t.Fatalf("expected second SERVER_INFO Olympus, got 0x%04X name=%q", pkt.MsgType, testTrimNullString(pkt.Payload[32:64]))
	}

	sessionReq := make([]byte, 92)
	copy(sessionReq, "lotuz")
	client.sendPacket(t, MsgAuthSessionReq, sessionReq)

	pkt = client.recvPacket(t)
	if pkt.MsgType != MsgAuthGameRedirect {
		t.Fatalf("expected GAME_REDIRECT, got 0x%04X", pkt.MsgType)
	}
	if got := testTrimNullString(pkt.Payload[1:33]); got != "127.1.1.110" {
		t.Fatalf("redirect host: got %q want 127.1.1.110", got)
	}
	if got := binary.LittleEndian.Uint32(pkt.Payload[0x24:0x28]); got != 13333 {
		t.Fatalf("redirect port: got %d want 13333", got)
	}
	token := testTrimNullString(pkt.Payload[0x29:])
	if token == "" {
		t.Fatalf("redirect token must be non-empty")
	}

	clientConn.Close()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("handler error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handler did not finish after client close")
	}

	acc, err := st.GetAccountByUsername(context.Background(), "lotuz")
	if err != nil {
		t.Fatalf("GetAccountByUsername: %v", err)
	}
	if acc == nil || acc.ID == 0 {
		t.Fatalf("expected auto-created account for lotuz")
	}
}

func TestAuthHandlerInvalidCredentials(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()
	if _, err := st.CreateAccount(ctx, "lotuz", "expected_hash"); err != nil {
		t.Fatalf("seed account: %v", err)
	}

	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()
	h := &AuthHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		sessions:   NewSessionManager(),
		serverList: []ServerEntry{{Name: "Origin", ID: 1}},
		gameHost:   "127.1.1.110",
		gamePort:   13333,
	}

	done := make(chan error, 1)
	go func() { done <- h.Handle() }()

	client := newAuthTestClient(t, clientConn)
	loginReq := make([]byte, 136)
	copy(loginReq, "wrong_hash")
	client.sendPacket(t, MsgAuthLoginReq, loginReq)

	_ = client.recvPacket(t) // AUTH_ACK
	_ = client.recvPacket(t) // AUTH_SERVER_NAME

	loginData := make([]byte, 44)
	copy(loginData, "lotuz")
	client.sendPacket(t, MsgAuthLoginData, loginData)
	clientConn.Close()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "invalid credentials") {
			t.Fatalf("expected invalid credentials error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handler did not finish")
	}
}

func TestAuthHandlerConcurrentAccountLogins(t *testing.T) {
	st := newAuthTestStore(t)
	sessions := NewSessionManager()
	serverList := []ServerEntry{{Name: "Origin", ID: 1}}

	runOnce := func(tag string) (string, error) {
		serverConn, clientConn := net.Pipe()
		h := &AuthHandler{
			conn:       serverConn,
			recvCipher: NewClientCipher(),
			sendCipher: NewClientCipher(),
			reader:     &PacketReader{},
			store:      st,
			sessions:   sessions,
			serverList: serverList,
			gameHost:   "127.1.1.110",
			gamePort:   13333,
		}
		done := make(chan error, 1)
		go func() { done <- h.Handle() }()

		client := newAuthTestClient(t, clientConn)
		client.sendPacket(t, MsgAuthLoginReq, make([]byte, 136))
		_ = client.recvPacket(t)
		_ = client.recvPacket(t)

		loginData := make([]byte, 44)
		copy(loginData, "lotuz")
		client.sendPacket(t, MsgAuthLoginData, loginData)
		_ = client.recvPacket(t) // SERVER_INFO

		sessionReq := make([]byte, 92)
		copy(sessionReq, "lotuz")
		client.sendPacket(t, MsgAuthSessionReq, sessionReq)

		redirect := client.recvPacket(t)
		if redirect.MsgType != MsgAuthGameRedirect {
			return "", fmt.Errorf("%s expected redirect, got 0x%04X", tag, redirect.MsgType)
		}
		token := testTrimNullString(redirect.Payload[0x29:])
		clientConn.Close()

		select {
		case err := <-done:
			if err != nil {
				return "", err
			}
		case <-time.After(2 * time.Second):
			return "", fmt.Errorf("%s handler timeout", tag)
		}
		return token, nil
	}

	tokenCh := make(chan string, 2)
	errCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		i := i
		go func() {
			token, err := runOnce(fmt.Sprintf("login-%d", i))
			if err != nil {
				errCh <- err
				return
			}
			tokenCh <- token
		}()
	}

	var tokens []string
	timeout := time.After(5 * time.Second)
	for len(tokens) < 2 {
		select {
		case err := <-errCh:
			t.Fatalf("concurrent login failed: %v", err)
		case tok := <-tokenCh:
			tokens = append(tokens, tok)
		case <-timeout:
			t.Fatalf("timeout waiting for concurrent login results")
		}
	}

	if tokens[0] == "" || tokens[1] == "" {
		t.Fatalf("expected non-empty tokens: %v", tokens)
	}
	if tokens[0] == tokens[1] {
		t.Fatalf("concurrent logins should issue distinct tokens, got %q", tokens[0])
	}
}

func TestAuthHandlerStaleSessionCleanup(t *testing.T) {
	st := newAuthTestStore(t)
	ctx := context.Background()
	acc, err := st.CreateAccount(ctx, "lotuz", "")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if err := st.StoreSession(ctx, "expired_tok", acc.ID, "lotuz", time.Now().Add(-5*time.Minute)); err != nil {
		t.Fatalf("StoreSession expired: %v", err)
	}

	_, err = runAuthHandshakeAndGetRedirectToken(t, st, NewSessionManager(), []ServerEntry{{Name: "Origin", ID: 1}}, "lotuz", make([]byte, 136))
	if err != nil {
		t.Fatalf("runAuthHandshakeAndGetRedirectToken: %v", err)
	}

	remaining, err := st.CleanupExpiredSessions(ctx, time.Now())
	if err != nil {
		t.Fatalf("CleanupExpiredSessions post-check: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected no stale sessions left to clean, got %d", remaining)
	}
}

func TestAuthHandlerSessionReqBeforeLoginData(t *testing.T) {
	st := newAuthTestStore(t)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &AuthHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		sessions:   NewSessionManager(),
		serverList: []ServerEntry{{Name: "Origin", ID: 1}},
		gameHost:   "127.1.1.110",
		gamePort:   13333,
	}

	done := make(chan error, 1)
	go func() { done <- h.Handle() }()

	client := newAuthTestClient(t, clientConn)
	client.sendPacket(t, MsgAuthLoginReq, make([]byte, 136))
	_ = client.recvPacket(t) // AUTH_ACK
	_ = client.recvPacket(t) // AUTH_SERVER_NAME

	sessionReq := make([]byte, 92)
	copy(sessionReq, "lotuz")
	client.sendPacket(t, MsgAuthSessionReq, sessionReq)
	clientConn.Close()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "SESSION_REQ before LOGIN_DATA") {
			t.Fatalf("expected guarded SESSION_REQ error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handler did not finish")
	}
}

func TestAuthHandlerPostRedirectSessionReqResend(t *testing.T) {
	st := newAuthTestStore(t)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	h := &AuthHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		sessions:   NewSessionManager(),
		serverList: []ServerEntry{{Name: "Origin", ID: 1}},
		gameHost:   "127.1.1.110",
		gamePort:   13333,
	}

	done := make(chan error, 1)
	go func() { done <- h.Handle() }()

	client := newAuthTestClient(t, clientConn)
	client.sendPacket(t, MsgAuthLoginReq, make([]byte, 136))
	_ = client.recvPacket(t) // AUTH_ACK
	_ = client.recvPacket(t) // AUTH_SERVER_NAME

	loginData := make([]byte, 44)
	copy(loginData, "lotuz")
	client.sendPacket(t, MsgAuthLoginData, loginData)
	_ = client.recvPacket(t) // AUTH_SERVER_INFO

	sessionReq := make([]byte, 92)
	copy(sessionReq, "lotuz")
	client.sendPacket(t, MsgAuthSessionReq, sessionReq)

	first := client.recvPacket(t)
	if first.MsgType != MsgAuthGameRedirect {
		t.Fatalf("expected first redirect, got 0x%04X", first.MsgType)
	}
	tokenA := testTrimNullString(first.Payload[0x29:])
	if tokenA == "" {
		t.Fatalf("first redirect token is empty")
	}

	client.sendPacket(t, MsgAuthSessionReq, sessionReq)
	second := client.recvPacket(t)
	if second.MsgType != MsgAuthGameRedirect {
		t.Fatalf("expected second redirect, got 0x%04X", second.MsgType)
	}
	tokenB := testTrimNullString(second.Payload[0x29:])
	if tokenA != tokenB {
		t.Fatalf("expected same token on resend, got %q vs %q", tokenA, tokenB)
	}

	clientConn.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("handler error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handler did not finish")
	}
}

func runAuthHandshakeAndGetRedirectToken(
	t *testing.T,
	st *store.SQLiteStore,
	sessions *SessionManager,
	serverList []ServerEntry,
	username string,
	loginReqPayload []byte,
) (string, error) {
	t.Helper()

	serverConn, clientConn := net.Pipe()
	h := &AuthHandler{
		conn:       serverConn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      st,
		sessions:   sessions,
		serverList: serverList,
		gameHost:   "127.1.1.110",
		gamePort:   13333,
	}

	done := make(chan error, 1)
	go func() { done <- h.Handle() }()

	client := newAuthTestClient(t, clientConn)
	client.sendPacket(t, MsgAuthLoginReq, loginReqPayload)
	_ = client.recvPacket(t) // AUTH_ACK
	for range serverList {
		_ = client.recvPacket(t) // AUTH_SERVER_NAME
	}

	loginData := make([]byte, 44)
	copy(loginData, username)
	client.sendPacket(t, MsgAuthLoginData, loginData)
	for range serverList {
		_ = client.recvPacket(t) // AUTH_SERVER_INFO
	}

	sessionReq := make([]byte, 92)
	copy(sessionReq, username)
	client.sendPacket(t, MsgAuthSessionReq, sessionReq)

	redirect := client.recvPacket(t)
	if redirect.MsgType != MsgAuthGameRedirect {
		clientConn.Close()
		return "", fmt.Errorf("expected redirect, got 0x%04X", redirect.MsgType)
	}
	token := testTrimNullString(redirect.Payload[0x29:])
	clientConn.Close()

	select {
	case err := <-done:
		if err != nil {
			return "", err
		}
	case <-time.After(2 * time.Second):
		return "", fmt.Errorf("handler timeout")
	}
	return token, nil
}
