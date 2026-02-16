package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeCaptureFile(t *testing.T, path string, records []captureRecord) {
	t.Helper()

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create capture: %v", err)
	}
	defer f.Close()

	if _, err := f.Write(captureMagic[:]); err != nil {
		t.Fatalf("write magic: %v", err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint16(captureVersion)); err != nil {
		t.Fatalf("write version: %v", err)
	}

	now := time.Now().UnixNano()
	for i, rec := range records {
		switch captureVersion {
		case 1:
			var hdr [16]byte
			binary.LittleEndian.PutUint64(hdr[0:8], uint64(now+int64(i)))
			hdr[8] = rec.Direction
			hdr[9] = rec.ConnType
			binary.LittleEndian.PutUint16(hdr[10:12], rec.MsgType)
			binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(rec.Payload)))
			if _, err := f.Write(hdr[:]); err != nil {
				t.Fatalf("write v1 record header: %v", err)
			}
		case 2:
			var hdr [20]byte
			binary.LittleEndian.PutUint64(hdr[0:8], uint64(now+int64(i)))
			hdr[8] = rec.Direction
			hdr[9] = rec.ConnType
			// hdr[10:12] flags/reserved
			binary.LittleEndian.PutUint16(hdr[12:14], rec.MsgType)
			// hdr[14:16] route id defaults to 0 in these unit fixtures.
			binary.LittleEndian.PutUint32(hdr[16:20], uint32(len(rec.Payload)))
			if _, err := f.Write(hdr[:]); err != nil {
				t.Fatalf("write v2 record header: %v", err)
			}
		default:
			t.Fatalf("unsupported captureVersion=%d", captureVersion)
		}
		if len(rec.Payload) > 0 {
			if _, err := f.Write(rec.Payload); err != nil {
				t.Fatalf("write record payload: %v", err)
			}
		}
	}
}

func TestLoadStartupScript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "startup.gwpk")
	records := []captureRecord{
		// Unrelated record before startup.
		{Direction: dirS2C, ConnType: 0, MsgType: 0x0003, Payload: []byte{1}},
		// Startup begin.
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameLogin, Payload: []byte("login")},
		{Direction: dirS2C, ConnType: connGame, MsgType: 0x2876, Payload: []byte{0xAA}},
		{Direction: dirS2C, ConnType: connGame, MsgType: MsgAuthPlayerInfo, Payload: []byte{0xBB}},
		// Boundary.
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameToken, Payload: []byte("token")},
		// Post token packets.
		{Direction: dirS2C, ConnType: connGame, MsgType: MsgPlayerFullData, Payload: []byte{0xCC}},
		{Direction: dirS2C, ConnType: connGame, MsgType: MsgLoginComplete, Payload: []byte{0xDD}},
		// One final S->C burst after LOGIN_COMPLETE should still be included.
		{Direction: dirS2C, ConnType: connGame, MsgType: 0x27FD, Payload: []byte{0xEE}},
		// First client packet after LOGIN_COMPLETE stops extraction.
		{Direction: dirC2S, ConnType: connGame, MsgType: MsgHeartbeatTick, Payload: nil},
		// Should be ignored after first post-login client packet.
		{Direction: dirS2C, ConnType: connGame, MsgType: 0x2720, Payload: []byte{0xFA}},
	}
	writeCaptureFile(t, path, records)

	script, err := LoadStartupScript(path)
	if err != nil {
		t.Fatalf("LoadStartupScript: %v", err)
	}
	if len(script.PreToken) != 2 {
		t.Fatalf("pre-token packets: got %d want 2", len(script.PreToken))
	}
	if len(script.PostToken) != 3 {
		t.Fatalf("post-token packets: got %d want 3", len(script.PostToken))
	}
	if script.PreToken[0].MsgType != 0x2876 || script.PreToken[1].MsgType != MsgAuthPlayerInfo {
		t.Fatalf("unexpected pre-token packet types: 0x%04X 0x%04X", script.PreToken[0].MsgType, script.PreToken[1].MsgType)
	}
	if script.PostToken[1].MsgType != MsgLoginComplete {
		t.Fatalf("expected LOGIN_COMPLETE at end of post token sequence")
	}
	if script.PostToken[2].MsgType != 0x27FD {
		t.Fatalf("expected final post-login S->C packet before boundary, got 0x%04X", script.PostToken[2].MsgType)
	}
}

func TestLoadStartupScriptErrors(t *testing.T) {
	t.Run("missing 0x2710", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing_2710.gwpk")
		writeCaptureFile(t, path, []captureRecord{
			{Direction: dirS2C, ConnType: connGame, MsgType: 0x2876, Payload: []byte{1}},
		})
		if _, err := LoadStartupScript(path); err == nil {
			t.Fatalf("expected missing 0x2710 error")
		}
	})

	t.Run("missing 0x2716 boundary", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing_2716.gwpk")
		writeCaptureFile(t, path, []captureRecord{
			{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameLogin, Payload: []byte{1}},
			{Direction: dirS2C, ConnType: connGame, MsgType: 0x2876, Payload: []byte{2}},
		})
		if _, err := LoadStartupScript(path); err == nil {
			t.Fatalf("expected missing 0x2716 error")
		}
	})

	t.Run("no startup S->C packets", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "no_s2c.gwpk")
		writeCaptureFile(t, path, []captureRecord{
			{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameLogin, Payload: []byte{1}},
			{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameToken, Payload: []byte{2}},
		})
		if _, err := LoadStartupScript(path); err == nil {
			t.Fatalf("expected no startup S->C packets error")
		}
	})

	t.Run("missing 0x2715 after 0x2716", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing_2715.gwpk")
		writeCaptureFile(t, path, []captureRecord{
			{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameLogin, Payload: []byte{1}},
			{Direction: dirC2S, ConnType: connGame, MsgType: MsgAuthGameToken, Payload: []byte{2}},
			{Direction: dirS2C, ConnType: connGame, MsgType: MsgPlayerFullData, Payload: []byte{3}},
			{Direction: dirC2S, ConnType: connGame, MsgType: MsgHeartbeatTick, Payload: nil},
		})
		if _, err := LoadStartupScript(path); err == nil {
			t.Fatalf("expected missing 0x2715 error")
		}
	})
}

func TestReadCaptureInvalidHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.gwpk")
	if err := os.WriteFile(path, []byte("NOPE"), 0o644); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := readCapture(path); err == nil {
		t.Fatalf("expected readCapture error for bad header")
	}
}

func TestLoadStartupScriptSessionCaptureIncludesEntityBootstrap(t *testing.T) {
	path := filepath.Clean("../captures/session1.gwpk")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("session capture not found: %v", err)
	}

	script, err := LoadStartupScript(path)
	if err != nil {
		t.Fatalf("LoadStartupScript session capture: %v", err)
	}

	hasType := func(packets []scriptedPacket, msgType uint16) bool {
		for _, pkt := range packets {
			if pkt.MsgType == msgType {
				return true
			}
		}
		return false
	}

	if !hasType(script.PostToken, MsgPlayerFullData) {
		t.Fatalf("expected MsgPlayerFullData in post-token startup script")
	}
	if !hasType(script.PostToken, 0x2859) {
		t.Fatalf("expected 0x2859 map bootstrap in post-token startup script")
	}
	if !hasType(script.PostToken, 0x2731) {
		t.Fatalf("expected 0x2731 entity bootstrap in post-token startup script")
	}
	if !hasType(script.PostToken, MsgLoginComplete) {
		t.Fatalf("expected MsgLoginComplete in post-token startup script")
	}
}
