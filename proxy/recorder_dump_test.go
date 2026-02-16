package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConnTypeMappings(t *testing.T) {
	if got := connTypeByte("AUTH"); got != ConnAuth {
		t.Fatalf("AUTH conn type byte: got %d", got)
	}
	if got := connTypeByte("LOGIN"); got != ConnLogin {
		t.Fatalf("LOGIN conn type byte: got %d", got)
	}
	if got := connTypeByte("GAME"); got != ConnGame {
		t.Fatalf("GAME conn type byte: got %d", got)
	}
	if got := connTypeByte("X"); got != 0xFF {
		t.Fatalf("unknown conn type byte: got %d want 255", got)
	}

	if got := connTypeName(ConnAuth); got != "AUTH" {
		t.Fatalf("ConnAuth name: got %q", got)
	}
	if got := connTypeName(ConnLogin); got != "LOGIN" {
		t.Fatalf("ConnLogin name: got %q", got)
	}
	if got := connTypeName(ConnGame); got != "GAME" {
		t.Fatalf("ConnGame name: got %q", got)
	}
	if got := connTypeName(0xFF); got != "???" {
		t.Fatalf("unknown conn name: got %q want %q", got, "???")
	}
}

func TestRecorderRoundTripWithReadCapture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.gwpk")
	rec, err := NewRecorder(path)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}

	rec.Record(&Packet{MsgType: 0x0001, Payload: []byte("abc")}, true, "AUTH")
	time.Sleep(1 * time.Millisecond)
	rec.Record(&Packet{MsgType: 0x2725, RouteID: 0x0002, HasRoute: true, Payload: []byte{0x01, 0x02}}, false, "GAME")

	if err := rec.Close(); err != nil {
		t.Fatalf("rec.Close: %v", err)
	}

	records, err := readCapture(path)
	if err != nil {
		t.Fatalf("readCapture: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("records len: got %d want 2", len(records))
	}

	r1 := records[0]
	if r1.Direction != DirC2S || r1.ConnType != ConnAuth || r1.MsgType != 0x0001 {
		t.Fatalf("first record mismatch: %+v", r1)
	}
	if string(r1.Payload) != "abc" {
		t.Fatalf("first payload: got %q want %q", string(r1.Payload), "abc")
	}

	r2 := records[1]
	if r2.Direction != DirS2C || r2.ConnType != ConnGame || r2.MsgType != 0x2725 {
		t.Fatalf("second record mismatch: %+v", r2)
	}
	if !r2.HasRoute || r2.RouteID != 0x0002 {
		t.Fatalf("second route mismatch: hasRoute=%v route=0x%X", r2.HasRoute, r2.RouteID)
	}
	if len(r2.Payload) != 2 || r2.Payload[0] != 0x01 || r2.Payload[1] != 0x02 {
		t.Fatalf("second payload mismatch: %v", r2.Payload)
	}
}

func TestReadCaptureV1Compatibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture_v1.gwpk")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	defer f.Close()

	if _, err := f.Write(captureMagic[:]); err != nil {
		t.Fatalf("write magic: %v", err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatalf("write v1 version: %v", err)
	}

	// v1 header: ts + dir + conn + msg + payload_len
	var hdr [16]byte
	binary.LittleEndian.PutUint64(hdr[0:8], uint64(time.Now().UnixNano()))
	hdr[8] = DirC2S
	hdr[9] = ConnAuth
	binary.LittleEndian.PutUint16(hdr[10:12], 0x0001)
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(3))
	if _, err := f.Write(hdr[:]); err != nil {
		t.Fatalf("write v1 record header: %v", err)
	}
	if _, err := f.Write([]byte{0xAA, 0xBB, 0xCC}); err != nil {
		t.Fatalf("write v1 payload: %v", err)
	}

	records, err := readCapture(path)
	if err != nil {
		t.Fatalf("readCapture v1: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records len: got %d want 1", len(records))
	}
	if records[0].HasRoute {
		t.Fatalf("v1 record should not have route")
	}
	if records[0].RouteID != 0 {
		t.Fatalf("v1 route id: got %d want 0", records[0].RouteID)
	}
}

func TestReadCaptureBadMagic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad_magic.gwpk")
	if err := os.WriteFile(path, []byte("NOPE"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := readCapture(path); err == nil {
		t.Fatalf("expected bad magic error")
	}
}

func TestReadCaptureBadVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad_version.gwpk")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	defer f.Close()

	if _, err := f.Write(captureMagic[:]); err != nil {
		t.Fatalf("write magic: %v", err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint16(999)); err != nil {
		t.Fatalf("write version: %v", err)
	}

	if _, err := readCapture(path); err == nil {
		t.Fatalf("expected bad version error")
	}
}
