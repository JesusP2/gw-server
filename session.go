package main

import (
	"crypto/rand"
	"sync"
	"time"
)

const (
	tokenLength = 25            // matches observed token length from capture
	tokenExpiry = 5 * time.Minute
)

// tokenChars is the character set for session tokens.
// Matches the printable ASCII range seen in captured tokens.
var tokenChars = []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%&*+=_")

type sessionEntry struct {
	AccountID int64
	Username  string
	ExpiresAt time.Time
}

// SessionManager handles creation and validation of session tokens.
type SessionManager struct {
	mu       sync.Mutex
	sessions map[string]*sessionEntry
}

func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*sessionEntry),
	}
}

// Generate creates a new session token for the given account.
func (sm *SessionManager) Generate(accountID int64, username string) string {
	token := randomToken(tokenLength)

	sm.mu.Lock()
	sm.sessions[token] = &sessionEntry{
		AccountID: accountID,
		Username:  username,
		ExpiresAt: time.Now().Add(tokenExpiry),
	}
	sm.mu.Unlock()

	return token
}

// Validate checks a token and returns the associated account info.
// Tokens are single-use: a successful validation removes the token.
func (sm *SessionManager) Validate(token string) (accountID int64, username string, ok bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	entry, exists := sm.sessions[token]
	if !exists {
		return 0, "", false
	}
	delete(sm.sessions, token)

	if time.Now().After(entry.ExpiresAt) {
		return 0, "", false
	}

	return entry.AccountID, entry.Username, true
}

func randomToken(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	for i := range b {
		b[i] = tokenChars[int(b[i])%len(tokenChars)]
	}
	return string(b)
}
