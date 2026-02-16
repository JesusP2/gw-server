package main

import (
	"bufio"
	"encoding/binary"
	"log"
	"os"
	"sync"
	"time"
)

// Binary capture format (.gwpk):
//
//	File header: [4]byte magic "GWPK" + uint16 version
//
// Version 1 record layout (legacy):
//   int64 timestamp_ns + uint8 direction + uint8 conn_type
//   + uint16 msg_type + uint32 payload_len + payload
//
// Version 2 record layout (current):
//   int64 timestamp_ns + uint8 direction + uint8 conn_type
//   + uint8 flags + uint8 reserved
//   + uint16 msg_type + uint16 route_id
//   + uint32 payload_len + payload
//
// flags bit 0 => route_id is set.

var captureMagic = [4]byte{'G', 'W', 'P', 'K'}
var rawCaptureMagic = [4]byte{'G', 'W', 'R', 'W'}

const captureVersion uint16 = 2
const rawCaptureVersion uint16 = 1

const captureFlagHasRoute byte = 0x01

const (
	DirC2S byte = 0
	DirS2C byte = 1
)

const (
	ConnAuth  byte = 0
	ConnLogin byte = 1
	ConnGame  byte = 2
)

var globalRecorder *Recorder
var globalRawRecorder *RawRecorder

func connTypeByte(s string) byte {
	switch s {
	case "AUTH":
		return ConnAuth
	case "LOGIN":
		return ConnLogin
	case "GAME":
		return ConnGame
	}
	return 0xFF
}

func connTypeName(b byte) string {
	switch b {
	case ConnAuth:
		return "AUTH"
	case ConnLogin:
		return "LOGIN"
	case ConnGame:
		return "GAME"
	}
	return "???"
}

// Recorder writes decoded packets to a binary capture file.
type Recorder struct {
	mu  sync.Mutex
	w   *bufio.Writer
	f   *os.File
	cnt uint64
}

func NewRecorder(path string) (*Recorder, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriterSize(f, 64*1024)

	// Write file header
	w.Write(captureMagic[:])
	binary.Write(w, binary.LittleEndian, captureVersion)

	return &Recorder{f: f, w: w}, nil
}

// Record writes a single packet record to the capture file.
func (r *Recorder) Record(pkt *Packet, isC2S bool, connType string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var hdr [20]byte
	binary.LittleEndian.PutUint64(hdr[0:8], uint64(time.Now().UnixNano()))
	if isC2S {
		hdr[8] = DirC2S
	} else {
		hdr[8] = DirS2C
	}
	hdr[9] = connTypeByte(connType)
	if pkt.HasRoute {
		hdr[10] |= captureFlagHasRoute
		binary.LittleEndian.PutUint16(hdr[14:16], pkt.RouteID)
	}
	binary.LittleEndian.PutUint16(hdr[12:14], pkt.MsgType)
	binary.LittleEndian.PutUint32(hdr[16:20], uint32(len(pkt.Payload)))

	r.w.Write(hdr[:])
	if len(pkt.Payload) > 0 {
		r.w.Write(pkt.Payload)
	}
	r.cnt++
}

// Close flushes buffered data and closes the capture file.
func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.w.Flush(); err != nil {
		return err
	}
	log.Printf("[CAPTURE] Wrote %d packets to %s", r.cnt, r.f.Name())
	return r.f.Close()
}

// RawRecorder writes encrypted TCP chunks to a binary capture file.
//
// File header: [4]byte magic "GWRW" + uint16 version
// Per record:  int64 timestamp_ns + uint8 direction + uint8 conn_type
//   - uint16 reserved + uint32 chunk_len + [chunk_len]byte chunk
type RawRecorder struct {
	mu  sync.Mutex
	w   *bufio.Writer
	f   *os.File
	cnt uint64
}

func NewRawRecorder(path string) (*RawRecorder, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriterSize(f, 64*1024)

	// Write file header
	w.Write(rawCaptureMagic[:])
	binary.Write(w, binary.LittleEndian, rawCaptureVersion)

	return &RawRecorder{f: f, w: w}, nil
}

func (r *RawRecorder) RecordChunk(chunk []byte, isC2S bool, connType string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var hdr [16]byte
	binary.LittleEndian.PutUint64(hdr[0:8], uint64(time.Now().UnixNano()))
	if isC2S {
		hdr[8] = DirC2S
	} else {
		hdr[8] = DirS2C
	}
	hdr[9] = connTypeByte(connType)
	// hdr[10:12] reserved for future flags.
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(chunk)))

	r.w.Write(hdr[:])
	if len(chunk) > 0 {
		r.w.Write(chunk)
	}
	r.cnt++
}

func (r *RawRecorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.w.Flush(); err != nil {
		return err
	}
	log.Printf("[RAW CAPTURE] Wrote %d chunks to %s", r.cnt, r.f.Name())
	return r.f.Close()
}
