package main

import (
	"context"
	"encoding/binary"
	"net"
	"path/filepath"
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
