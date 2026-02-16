package main

import (
	"encoding/binary"
	"testing"
)

func TestBuildPacket(t *testing.T) {
	payload := []byte{0xAA, 0xBB, 0xCC}
	msgType := uint16(0x2711)

	p := BuildPacket(msgType, payload)
	if got, want := len(p), HeaderSize+len(payload); got != want {
		t.Fatalf("packet len: got %d want %d", got, want)
	}
	if got := binary.LittleEndian.Uint16(p[0:2]); got != uint16(len(p)) {
		t.Fatalf("header length: got %d want %d", got, len(p))
	}
	if got := binary.LittleEndian.Uint16(p[2:4]); got != msgType {
		t.Fatalf("msg type: got 0x%04X want 0x%04X", got, msgType)
	}
	for i := range payload {
		if p[HeaderSize+i] != payload[i] {
			t.Fatalf("payload[%d]: got 0x%02X want 0x%02X", i, p[HeaderSize+i], payload[i])
		}
	}
}

func TestPacketReaderNextSinglePacket(t *testing.T) {
	pr := &PacketReader{}
	pkt := BuildPacket(0x1234, []byte{1, 2, 3, 4})

	pr.Write(pkt)
	got, ok := pr.Next()
	if !ok {
		t.Fatalf("expected complete packet")
	}
	if got.MsgType != 0x1234 {
		t.Fatalf("msg type: got 0x%04X want 0x1234", got.MsgType)
	}
	if got.Length != uint16(len(pkt)) {
		t.Fatalf("length: got %d want %d", got.Length, len(pkt))
	}
	if len(got.Payload) != 4 {
		t.Fatalf("payload len: got %d want 4", len(got.Payload))
	}
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected reader to be empty")
	}
}

func TestPacketReaderNextFragmented(t *testing.T) {
	pr := &PacketReader{}
	p1 := BuildPacket(0x1001, []byte{1, 2})
	p2 := BuildPacket(0x1002, []byte{3, 4, 5})
	stream := append(append([]byte{}, p1...), p2...)

	pr.Write(stream[:3])
	if _, ok := pr.Next(); ok {
		t.Fatalf("packet should be incomplete after first fragment")
	}

	pr.Write(stream[3:len(p1)])
	got1, ok := pr.Next()
	if !ok || got1.MsgType != 0x1001 {
		t.Fatalf("expected first packet, got ok=%v type=0x%04X", ok, got1.MsgType)
	}

	pr.Write(stream[len(p1):])
	got2, ok := pr.Next()
	if !ok || got2.MsgType != 0x1002 {
		t.Fatalf("expected second packet, got ok=%v type=0x%04X", ok, got2.MsgType)
	}
}

func TestPacketReaderRejectsInvalidLength(t *testing.T) {
	pr := &PacketReader{}

	tooSmall := []byte{0x03, 0x00, 0x00, 0x00}
	pr.Write(tooSmall)
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected invalid too-small packet length to be rejected")
	}

	pr = &PacketReader{}
	tooLarge := make([]byte, 4)
	binary.LittleEndian.PutUint16(tooLarge[0:2], MaxPacketSize+1)
	pr.Write(tooLarge)
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected invalid too-large packet length to be rejected")
	}
}
