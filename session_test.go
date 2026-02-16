package main

import (
	"strings"
	"testing"
	"time"
)

func TestSessionManagerGenerateAndValidate(t *testing.T) {
	sm := NewSessionManager()
	token := sm.Generate(42, "lotuz")

	if got := len(token); got != tokenLength {
		t.Fatalf("token length: got %d want %d", got, tokenLength)
	}
	for i := range token {
		if !strings.ContainsRune(string(tokenChars), rune(token[i])) {
			t.Fatalf("token[%d]=%q not in token charset", i, token[i])
		}
	}

	accountID, username, ok := sm.Validate(token)
	if !ok {
		t.Fatalf("expected token validation success")
	}
	if accountID != 42 || username != "lotuz" {
		t.Fatalf("validated session mismatch: account=%d username=%q", accountID, username)
	}

	if _, _, ok := sm.Validate(token); ok {
		t.Fatalf("token should be single-use")
	}
}

func TestSessionManagerValidateExpired(t *testing.T) {
	sm := NewSessionManager()
	token := "expired-token"
	sm.sessions[token] = &sessionEntry{
		AccountID: 1,
		Username:  "expired",
		ExpiresAt: time.Now().Add(-1 * time.Second),
	}

	if _, _, ok := sm.Validate(token); ok {
		t.Fatalf("expired token must fail validation")
	}
	if _, exists := sm.sessions[token]; exists {
		t.Fatalf("expired token should be removed after validation attempt")
	}
}

func TestRandomTokenLength(t *testing.T) {
	token := randomToken(64)
	if len(token) != 64 {
		t.Fatalf("token length: got %d want 64", len(token))
	}
}
