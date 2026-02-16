package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"time"

	"godswar-auth/store"
)

// AuthHandler manages the auth handshake for a single client connection.
type AuthHandler struct {
	conn       net.Conn
	recvCipher *Cipher // decrypts incoming C→S
	sendCipher *Cipher // encrypts outgoing S→C
	reader     *PacketReader
	store      store.Store
	sessions   *SessionManager
	serverList []ServerEntry
	gameHost   string
	gamePort   uint16
}

// Handle runs the full auth handshake state machine.
// Returns nil on success (client was redirected to game server).
func (h *AuthHandler) Handle() error {
	h.conn.SetDeadline(time.Now().Add(30 * time.Second))

	// State 0: Wait for AUTH_LOGIN_REQ (0x0001)
	pkt, err := h.recvPacket()
	if err != nil {
		return fmt.Errorf("recv LOGIN_REQ: %w", err)
	}
	if pkt.MsgType != MsgAuthLoginReq {
		return fmt.Errorf("expected LOGIN_REQ (0x%04X), got 0x%04X", MsgAuthLoginReq, pkt.MsgType)
	}
	log.Printf("[AUTH] LOGIN_REQ from %s (%d bytes payload)", h.conn.RemoteAddr(), len(pkt.Payload))
	loginCredential := ExtractLoginCredential(pkt.Payload)
	if loginCredential != "" {
		log.Printf("[AUTH] LOGIN_REQ credential token extracted (%d bytes)", len(loginCredential))
	}
	if len(pkt.Payload) > 0 {
		dumpLen := len(pkt.Payload)
		if dumpLen > 96 {
			dumpLen = 96
		}
		log.Printf("[AUTH] LOGIN_REQ payload:\n%s", hex.Dump(pkt.Payload[:dumpLen]))
	}

	// Send AUTH_ACK (0x0003)
	if err := h.sendRaw(BuildAuthAck(1)); err != nil {
		return fmt.Errorf("send AUTH_ACK: %w", err)
	}
	log.Printf("[AUTH] Sent AUTH_ACK (status=1)")

	serverList := h.serverList
	if len(serverList) == 0 {
		serverList = []ServerEntry{
			{Name: "Origin", ID: 1},
		}
	}

	// Send AUTH_SERVER_NAME (0x2718) — one packet per entry.
	for _, srv := range serverList {
		if err := h.sendRaw(BuildServerName(srv.Name, srv.ID)); err != nil {
			return fmt.Errorf("send SERVER_NAME: %w", err)
		}
		log.Printf("[AUTH] Sent SERVER_NAME (%s, id=%d)", srv.Name, srv.ID)
	}

	// State 1: Read LOGIN_DATA / SESSION_REQ in a loop.
	// The client sends one LOGIN_DATA per server in the list, each expecting
	// a SERVER_INFO reply. After receiving all SERVER_INFOs it sends SESSION_REQ.
	var username string
	var account *store.Account
	loginDataCount := 0
	ctx := context.Background()
	if purged, err := h.store.CleanupExpiredSessions(ctx, time.Now()); err != nil {
		log.Printf("[AUTH] Warning: cleanup expired sessions failed: %v", err)
	} else if purged > 0 {
		log.Printf("[AUTH] Cleanup removed %d expired sessions", purged)
	}

	for {
		pkt, err = h.recvPacket()
		if err != nil {
			return fmt.Errorf("recv LOGIN_DATA/SESSION_REQ: %w", err)
		}

		switch pkt.MsgType {
		case MsgAuthLoginData:
			username = ExtractUsername(pkt.Payload)
			log.Printf("[AUTH] LOGIN_DATA: username=%q", username)

			// Look up or auto-create account (only on first LOGIN_DATA)
			if account == nil {
				account, err = h.store.GetAccountByUsername(ctx, username)
				if err != nil {
					return fmt.Errorf("lookup account %q: %w", username, err)
				}
				if account == nil {
					account, err = h.store.CreateAccount(ctx, username, "")
					if err != nil {
						return fmt.Errorf("create account %q: %w", username, err)
					}
					log.Printf("[AUTH] Auto-created account: %q (id=%d)", username, account.ID)
				} else {
					log.Printf("[AUTH] Found account: %q (id=%d)", username, account.ID)
				}
				if account.PasswordHash != "" && account.PasswordHash != loginCredential {
					return fmt.Errorf("invalid credentials for %q", username)
				}

				if err := h.store.UpdateLastLogin(ctx, account.ID); err != nil {
					log.Printf("[AUTH] Warning: update last_login: %v", err)
				}
			}

			// Reply with SERVER_INFO aligned by LOGIN_DATA ordinal.
			srv := serverList[0]
			if loginDataCount < len(serverList) {
				srv = serverList[loginDataCount]
			}
			loginDataCount++

			if err := h.sendRaw(BuildServerInfo(srv.Name, srv.ID)); err != nil {
				return fmt.Errorf("send SERVER_INFO: %w", err)
			}
			log.Printf("[AUTH] Sent SERVER_INFO (%s, id=%d, idx=%d)", srv.Name, srv.ID, loginDataCount)

		case MsgAuthSessionReq:
			if account == nil || username == "" {
				return fmt.Errorf("SESSION_REQ before LOGIN_DATA")
			}
			log.Printf("[AUTH] SESSION_REQ from %q", username)
			goto sessionReq

		default:
			return fmt.Errorf("expected LOGIN_DATA/SESSION_REQ, got 0x%04X", pkt.MsgType)
		}
	}
sessionReq:

	// Generate session token and send redirect
	token := h.sessions.Generate(account.ID, username)
	expiresAt := time.Now().Add(tokenExpiry)
	if err := h.store.StoreSession(ctx, token, account.ID, username, expiresAt); err != nil {
		return fmt.Errorf("persist session token: %w", err)
	}
	if err := h.sendRaw(BuildGameRedirect(h.gameHost, h.gamePort, token)); err != nil {
		return fmt.Errorf("send GAME_REDIRECT: %w", err)
	}
	log.Printf("[AUTH] Sent GAME_REDIRECT -> %s:%d (token=%s)", h.gameHost, h.gamePort, token)

	h.lingerAfterRedirect(username, token)
	return nil
}

// lingerAfterRedirect keeps the auth socket open briefly after redirect.
// The retail flow does not hard-close immediately, and some clients send
// one more SESSION_REQ on this socket while switching to GAME.
func (h *AuthHandler) lingerAfterRedirect(username, token string) {
	_ = h.conn.SetDeadline(time.Now().Add(10 * time.Second))
	for {
		pkt, err := h.recvPacket()
		if err != nil {
			if err == io.EOF {
				return
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return
			}
			log.Printf("[AUTH] Post-redirect read error for %q: %v", username, err)
			return
		}

		switch pkt.MsgType {
		case MsgAuthSessionReq:
			reqUser := ExtractUsername(pkt.Payload)
			if reqUser == "" {
				reqUser = username
			}
			log.Printf("[AUTH] Extra SESSION_REQ from %q, resending GAME_REDIRECT", reqUser)
			if err := h.sendRaw(BuildGameRedirect(h.gameHost, h.gamePort, token)); err != nil {
				log.Printf("[AUTH] Post-redirect resend failed for %q: %v", reqUser, err)
				return
			}
		default:
			log.Printf("[AUTH] Ignoring post-redirect packet 0x%04X (%d bytes)", pkt.MsgType, len(pkt.Payload))
		}
	}
}

// recvPacket reads raw bytes from the connection, decrypts them, and
// extracts the next complete packet.
func (h *AuthHandler) recvPacket() (*Packet, error) {
	buf := make([]byte, 4096)
	for {
		// Check if we already have a complete packet buffered
		if pkt, ok := h.reader.Next(); ok {
			return pkt, nil
		}

		n, err := h.conn.Read(buf)
		if err != nil {
			return nil, err
		}

		// Decrypt in place
		decrypted := make([]byte, n)
		copy(decrypted, buf[:n])
		h.recvCipher.DecryptClient(decrypted)

		h.reader.Write(decrypted)
	}
}

// sendRaw encrypts a plaintext packet and writes it to the connection.
func (h *AuthHandler) sendRaw(plaintext []byte) error {
	encrypted := make([]byte, len(plaintext))
	copy(encrypted, plaintext)
	h.sendCipher.DecryptClient(encrypted) // XOR symmetric: decrypt = encrypt
	_, err := h.conn.Write(encrypted)
	return err
}
