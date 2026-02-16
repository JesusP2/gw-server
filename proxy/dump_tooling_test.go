package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w

	fn()

	_ = w.Close()
	os.Stdout = orig

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll stdout pipe: %v", err)
	}
	_ = r.Close()
	return string(out)
}

func TestRawDecodedParitySinglePacket(t *testing.T) {
	capturePath := filepath.Join(t.TempDir(), "session.gwpk")
	rawPath := filepath.Join(t.TempDir(), "session.gwraw")

	decodedRec, err := NewRecorder(capturePath)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}
	rawRec, err := NewRawRecorder(rawPath)
	if err != nil {
		t.Fatalf("NewRawRecorder: %v", err)
	}

	msgType := uint16(0x272A)
	payload := []byte{0x11, 0x22, 0x33, 0x44}
	pkt := &Packet{MsgType: msgType, Payload: payload}

	plaintext := BuildPacket(msgType, payload)
	encrypted := append([]byte(nil), plaintext...)
	NewClientCipher().DecryptClient(encrypted)

	decodedRec.Record(pkt, true, "GAME")
	rawRec.RecordChunk(encrypted, true, "GAME")

	if err := decodedRec.Close(); err != nil {
		t.Fatalf("decodedRec.Close: %v", err)
	}
	if err := rawRec.Close(); err != nil {
		t.Fatalf("rawRec.Close: %v", err)
	}

	decodedRecords, err := readCapture(capturePath)
	if err != nil {
		t.Fatalf("readCapture: %v", err)
	}
	rawRecords, err := readRawCapture(rawPath)
	if err != nil {
		t.Fatalf("readRawCapture: %v", err)
	}
	if len(decodedRecords) != 1 || len(rawRecords) != 1 {
		t.Fatalf("record count mismatch: decoded=%d raw=%d", len(decodedRecords), len(rawRecords))
	}

	chunk := append([]byte(nil), rawRecords[0].Chunk...)
	NewClientCipher().DecryptClient(chunk)
	reader := &PacketReader{}
	reader.Write(chunk)
	got, ok := reader.Next()
	if !ok {
		t.Fatalf("failed to decode raw chunk into packet")
	}

	want := decodedRecords[0]
	if got.MsgType != want.MsgType {
		t.Fatalf("msg type mismatch: got=0x%04X want=0x%04X", got.MsgType, want.MsgType)
	}
	if !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("payload mismatch: got=%v want=%v", got.Payload, want.Payload)
	}
}

func TestDumpCaptureToolingOutput(t *testing.T) {
	capturePath := filepath.Join(t.TempDir(), "dump.gwpk")
	rec, err := NewRecorder(capturePath)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}
	rec.Record(&Packet{MsgType: 0x2725, RouteID: 0x0002, HasRoute: true, Payload: []byte{1, 2}}, false, "GAME")
	if err := rec.Close(); err != nil {
		t.Fatalf("rec.Close: %v", err)
	}

	out := captureStdout(t, func() {
		dumpCapture(capturePath, false)
	})
	if !strings.Contains(out, "========== Summary ==========") {
		t.Fatalf("expected summary in dump output, got:\n%s", out)
	}
	if !strings.Contains(out, "route=0x0002") {
		t.Fatalf("expected route id in dump output, got:\n%s", out)
	}
}

func TestDumpRawCaptureToolingOutput(t *testing.T) {
	rawPath := filepath.Join(t.TempDir(), "dump.gwraw")
	rec, err := NewRawRecorder(rawPath)
	if err != nil {
		t.Fatalf("NewRawRecorder: %v", err)
	}
	rec.RecordChunk([]byte{0xAA, 0xBB}, true, "AUTH")
	rec.RecordChunk([]byte{0x01, 0x02, 0x03}, false, "GAME")
	if err := rec.Close(); err != nil {
		t.Fatalf("rec.Close: %v", err)
	}

	out := captureStdout(t, func() {
		dumpRawCapture(rawPath, false)
	})
	if !strings.Contains(out, "========== Raw Summary ==========") {
		t.Fatalf("expected raw summary in dump output, got:\n%s", out)
	}
	if !strings.Contains(out, "C→S") || !strings.Contains(out, "S→C") {
		t.Fatalf("expected directions in raw dump output, got:\n%s", out)
	}
}
