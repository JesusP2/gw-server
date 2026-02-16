package main

import (
	"encoding/binary"
	"testing"
)

func testTrimNullString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func TestBuildAuthAck(t *testing.T) {
	p := BuildAuthAck(1)
	if got := binary.LittleEndian.Uint16(p[2:4]); got != MsgAuthAck {
		t.Fatalf("msg type: got 0x%04X want 0x%04X", got, MsgAuthAck)
	}
	if got := binary.LittleEndian.Uint32(p[4:8]); got != 1 {
		t.Fatalf("status: got %d want 1", got)
	}
}

func TestBuildServerNameLayout(t *testing.T) {
	p := BuildServerName("Olympus", 7)
	if got := binary.LittleEndian.Uint16(p[2:4]); got != MsgAuthServerName {
		t.Fatalf("msg type: got 0x%04X want 0x%04X", got, MsgAuthServerName)
	}
	payload := p[4:]
	if got := testTrimNullString(payload[:32]); got != "Olympus" {
		t.Fatalf("name: got %q want %q", got, "Olympus")
	}
	if got := payload[36]; got != 7 {
		t.Fatalf("server id: got %d want 7", got)
	}
	if got := payload[37]; got != 0x01 {
		t.Fatalf("online flag: got 0x%02X want 0x01", got)
	}
	if got := payload[42]; got != 0x01 {
		t.Fatalf("extra flag: got 0x%02X want 0x01", got)
	}
}

func TestBuildServerInfoLayout(t *testing.T) {
	p := BuildServerInfo("Tartarus", 3)
	if got := binary.LittleEndian.Uint16(p[2:4]); got != MsgAuthServerInfo {
		t.Fatalf("msg type: got 0x%04X want 0x%04X", got, MsgAuthServerInfo)
	}
	payload := p[4:]
	if len(payload) != 80 {
		t.Fatalf("payload len: got %d want 80", len(payload))
	}
	if got := testTrimNullString(payload[32:64]); got != "Tartarus" {
		t.Fatalf("name: got %q want %q", got, "Tartarus")
	}
	if got := payload[68]; got != 3 {
		t.Fatalf("server id: got %d want 3", got)
	}
	if got := payload[76]; got != 0x01 {
		t.Fatalf("status[76]: got 0x%02X want 0x01", got)
	}
	if got := payload[78]; got != 0x01 {
		t.Fatalf("status[78]: got 0x%02X want 0x01", got)
	}
	if got := payload[79]; got != 0x01 {
		t.Fatalf("status[79]: got 0x%02X want 0x01", got)
	}
}

func TestBuildGameRedirectLayout(t *testing.T) {
	p := BuildGameRedirect("127.1.1.110", 13333, "abcTOKEN123")
	if got := binary.LittleEndian.Uint16(p[2:4]); got != MsgAuthGameRedirect {
		t.Fatalf("msg type: got 0x%04X want 0x%04X", got, MsgAuthGameRedirect)
	}
	payload := p[4:]
	if len(payload) != 67 {
		t.Fatalf("payload len: got %d want 67", len(payload))
	}
	if got := payload[0]; got != 0x01 {
		t.Fatalf("status: got 0x%02X want 0x01", got)
	}
	if got := testTrimNullString(payload[1:33]); got != "127.1.1.110" {
		t.Fatalf("ip: got %q want %q", got, "127.1.1.110")
	}
	if got := binary.LittleEndian.Uint32(payload[0x24:0x28]); got != 13333 {
		t.Fatalf("port: got %d want 13333", got)
	}
	if got := testTrimNullString(payload[0x29:]); got != "abcTOKEN123" {
		t.Fatalf("token: got %q want %q", got, "abcTOKEN123")
	}
}

func TestExtractUsername(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want string
	}{
		{name: "null terminated", in: []byte("lotuz\x00junk"), want: "lotuz"},
		{name: "no null but >32 bytes", in: []byte("123456789012345678901234567890123456"), want: "12345678901234567890123456789012"},
		{name: "short no null", in: []byte("abc"), want: "abc"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractUsername(tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestExtractLoginCredential(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want string
	}{
		{name: "fixed c-string", in: []byte("hash123\x00\x00"), want: "hash123"},
		{name: "printable token in body", in: []byte{0, 0, 0, 'a', 'b', 'c', '1', '2', '3', 0}, want: "abc123"},
		{name: "none", in: make([]byte, 16), want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractLoginCredential(tc.in); got != tc.want {
				t.Fatalf("ExtractLoginCredential: got %q want %q", got, tc.want)
			}
		})
	}
}
