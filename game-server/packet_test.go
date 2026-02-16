package main

import (
	"encoding/binary"
	"testing"
)

func TestBuildPacketAndPacketReader(t *testing.T) {
	msgType := uint16(0x2723)
	payload := []byte{0x10, 0x20, 0x30}
	raw := BuildPacket(msgType, payload)

	if got := binary.LittleEndian.Uint16(raw[0:2]); got != uint16(len(raw)) {
		t.Fatalf("length header: got %d want %d", got, len(raw))
	}
	if got := binary.LittleEndian.Uint16(raw[2:4]); got != msgType {
		t.Fatalf("msg type: got 0x%04X want 0x%04X", got, msgType)
	}

	pr := &PacketReader{}
	pr.Write(raw[:2])
	if _, ok := pr.Next(); ok {
		t.Fatalf("packet should be incomplete")
	}
	pr.Write(raw[2:])
	pkt, ok := pr.Next()
	if !ok {
		t.Fatalf("expected packet")
	}
	if pkt.MsgType != msgType || pkt.Length != uint16(len(raw)) {
		t.Fatalf("decoded packet mismatch: %+v", pkt)
	}
	if len(pkt.Payload) != len(payload) {
		t.Fatalf("payload len: got %d want %d", len(pkt.Payload), len(payload))
	}
}

func TestPacketReaderRejectsInvalidLength(t *testing.T) {
	pr := &PacketReader{}
	pr.Write([]byte{0x03, 0x00, 0x00, 0x00}) // length < HeaderSize
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected invalid length rejection")
	}

	pr = &PacketReader{}
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint16(buf[0:2], MaxPacketSize+1)
	pr.Write(buf)
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected invalid length rejection")
	}
}

func TestPacketNameKnownUnknown(t *testing.T) {
	p := &Packet{MsgType: MsgAuthGameLogin}
	if got := p.Name(); got != "AUTH_GAME_LOGIN" {
		t.Fatalf("known name: got %q", got)
	}
	p.MsgType = 0xFFFF
	if got := p.Name(); got != "UNKNOWN_FFFF" {
		t.Fatalf("unknown name: got %q", got)
	}
}
